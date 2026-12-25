package deform

import (
	"encoding/hex"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ecospec/go-deform/internal/ir"
)

func (r *renderer) renderSelect(s *ir.Stmt, form *ir.Form) {
	r.renderSelectInner(s, form, false, false)
}

func (r *renderer) renderSelectInner(s *ir.Stmt, form *ir.Form, isSubquery, isLateral bool) {
	sc := r.allocScope(isSubquery, isLateral)
	r.collectScopeFrom(s, sc)
	r.scopes = append(r.scopes, sc)
	defer func() { r.scopes = r.scopes[:len(r.scopes)-1] }()

	// AD-06: check CTE collisions & sibling FROM/JOIN alias collisions strictly within scope.
	r.checkScopeCollisions(sc)
	if r.err != nil {
		return
	}

	// Render WITH [RECURSIVE] CTEs.
	r.renderWithList(sc.with)

	// AD-04: collect replayable PG terms from current SELECT layer ONLY (never nested subqueries).
	var frame *replayFrame
	if r.db == ir.PostgreSQL {
		var cand []*ir.Node
		for _, c := range s.Clauses {
			if c.Phrase == "GROUP BY" || c.Phrase == "DISTINCT ON" || c.Phrase == "ORDER BY" {
				cand = append(cand, c.Nodes...)
			}
		}
		if len(cand) > 0 {
			terms := r.collectReplayTerms(cand...)
			if len(terms) > 0 {
				frame = &replayFrame{entries: make([]replayEntry, len(terms))}
				for i, t := range terms {
					frame.entries[i].term = t
				}
				r.replayFrames = append(r.replayFrames, frame)
				defer func() { r.replayFrames = r.replayFrames[:len(r.replayFrames)-1] }()
			}
		}
	}

	// Check DISTINCT + MySQL / Cursor / Nullable key (H-5 / D5-2).
	prevDistinct := r.inDistinct
	if hasClause(s, "DISTINCT") {
		r.inDistinct = true
	}
	defer func() { r.inDistinct = prevDistinct }()

	// Write SELECT [DISTINCT | DISTINCT ON (...)]
	r.w("SELECT ")
	if hasClause(s, "DISTINCT") {
		r.w("DISTINCT ")
	}
	if don, ok := firstClause(s, "DISTINCT ON"); ok {
		r.checkPhrase(form, "DISTINCT ON")
		r.w("DISTINCT ON (")
		for i, n := range don.Nodes {
			if i > 0 {
				r.w(", ")
			}
			r.renderNode(n)
		}
		r.w(") ")
	}

	// MySQL optimizer hints (single /*+ ... */ comment!).
	r.renderMySQLHints(s, false)

	// Step 1/2: plan and render projection.
	var p *selectPlan
	prevProj := r.currentProj
	switch s.Proj.Kind {
	case ir.ProjFunc:
		var err error
		p, err = planProjection(s)
		if err != nil {
			r.err = err
			return
		}
		if !isSubquery && r.plan == nil {
			r.plan = p
		}
		r.currentProj = p.cols
		if len(p.cols) == 0 {
			r.wb('1')
		}
		for i, col := range p.cols {
			if i > 0 {
				r.w(", ")
			}
			if col.Op() == ir.OpColumn && col.Rel() != nil && r.isNullableInScope(col.Rel()) {
				if i < len(p.colNullableOk) && !p.colNullableOk[i] {
					r.fail(ErrMayBeNull, "column %q.%q comes from an outer join and may be NULL; use GetPtr or Row.Nullable", r.relLabel(col.Rel()), col.Name())
					return
				}
			}
			r.renderProjExpr(col)
		}
	case ir.ProjShape:
		n := 0
		for _, o := range s.Proj.Outs {
			if o.Node == nil {
				if slices.Contains(r.cteVirtualCols, o.Name) {
					continue
				}
				r.fail(ErrShape, "field %q of Cols shape was not set; set every field, or name it in SearchDepthFirst/Cycle inside With", o.Name)
				return
			}
			if n > 0 {
				r.w(", ")
			}
			n++
			if o.Node.Op() == ir.OpAlias {
				r.renderProjExpr(o.Node)
			} else {
				r.renderProjExpr(o.Node)
				if o.Name != "" && o.Node.Name() != o.Name {
					r.w(" AS ")
					r.writeIdent(o.Name)
				}
			}
		}
		if n == 0 {
			r.wb('1')
		}
	default:
		r.wb('1')
	}
	defer func() { r.currentProj = prevProj }()

	r.renderSelectBodyClauses(s, sc, true)
	r.checkRequiredColumns(sc.from)
}

func (r *renderer) collectScopeFrom(s *ir.Stmt, sc *renderScope) {
	for _, c := range s.Clauses {
		switch {
		case c.Phrase == "WITH":
			sc.with = append(sc.with, c.Rels...)
		case c.Phrase == "FROM", c.Phrase == "FROM LATERAL":
			sc.from = append(sc.from, c.Rels...)
		case isJoinPhrase(c.Phrase):
			for _, rel := range c.Rels {
				if strings.HasPrefix(c.Phrase, "LEFT") || strings.HasPrefix(c.Phrase, "FULL") || strings.Contains(c.Phrase, " LEFT ") || strings.Contains(c.Phrase, " FULL ") {
					sc.markNullable(rel)
				}
				if strings.HasPrefix(c.Phrase, "RIGHT") || strings.HasPrefix(c.Phrase, "FULL") || strings.Contains(c.Phrase, " RIGHT ") || strings.Contains(c.Phrase, " FULL ") {
					for _, prev := range sc.from {
						sc.markNullable(prev)
					}
				}
				sc.from = append(sc.from, rel)
			}
		}
	}
}

func (r *renderer) hasAnyVisibleCTE() bool {
	for _, sc := range r.scopes {
		if len(sc.with) > 0 {
			return true
		}
	}
	return false
}

// checkScopeCollisions implements AD-06 scoped CTE/alias uniqueness and shadowing checks.
func (r *renderer) checkScopeCollisions(sc *renderScope) {
	// 1. Check CTE name collisions across visible WITH lists & unqualified base tables.
	var visibleCTEs map[string]*ir.Rel
	if r.hasAnyVisibleCTE() {
		visibleCTEs = map[string]*ir.Rel{}
		for _, w := range r.visibleCTEs() {
			if prev, ok := visibleCTEs[w.ID.Name]; ok && !prev.SameDefinition(w) {
				r.fail(ErrAmbiguousResult, "two CTEs named %q have different definitions; give them distinct names", w.ID.Name)
				return
			}
			visibleCTEs[w.ID.Name] = w
		}
	}
	for idx, rel := range sc.from {
		if rel == nil {
			continue
		}
		if len(visibleCTEs) > 0 && rel.ID.Kind == ir.RelTable && rel.ID.Schema == "" && (r.client == nil || r.client.schema == "") {
			if _, collides := visibleCTEs[rel.ID.Name]; collides {
				r.fail(ErrAmbiguousResult, "base table %q is shadowed by a CTE of the same name; rename the CTE", rel.ID.Name)
				return
			}
		}
		// 2. Sibling FROM/JOIN name & schema collisions within the same FROM clause.
		lbl := r.relLabel(rel)
		for j := range idx {
			prev := sc.from[j]
			if prev == nil || r.relLabel(prev) != lbl {
				continue
			}
			if rel.ID.Kind == ir.RelDerived || rel.ID.Kind == ir.RelRowSource || prev.ID.Kind == ir.RelDerived || prev.ID.Kind == ir.RelRowSource {
				if !prev.SameDefinition(rel) || rel.Alias != "" || prev.Alias != "" {
					r.fail(ErrAmbiguousResult, "two relations named %q appear in the same FROM clause; give them distinct aliases", lbl)
					return
				}
			} else if rel.Alias != "" || prev.Alias != "" {
				r.fail(ErrAmbiguousResult, "relation alias %q appears more than once in FROM; give each a distinct alias", lbl)
				return
			} else if r.dialect.SchemaMode != ir.SchemaAsPrefix {
				prevSchema, _ := r.effectiveSchema(prev)
				curSchema, _ := r.effectiveSchema(rel)
				switch {
				case prevSchema == curSchema:
					r.fail(ErrAmbiguousResult, "table %q appears more than once in FROM without distinct aliases; use deform.Alias", lbl)
					return
				case prevSchema == "" || curSchema == "":
					r.fail(ErrAmbiguousResult, "table %q appears in FROM both with and without a schema; use deform.Alias or deform.InSchema on both", lbl)
					return
				}
			}
		}
		// 3. Subquery shadowing check (skip when outer base table has explicit schema, AD-06!).
		if sc.isSubquery && len(sc.outerRefs) > 0 {
			innerLbl := r.relLabel(rel)
			for _, outer := range sc.outerRefs {
				if outer == nil || outer.ID.Schema != "" {
					continue
				}
				if r.relLabel(outer) == innerLbl && !outer.Same(rel) && (rel.ID.Kind == ir.RelDerived || rel.Alias != "") {
					r.fail(ErrAmbiguousResult, "inner relation %q shadows outer %q; give the inner relation a distinct alias", innerLbl, r.relLabel(outer))
					return
				}
			}
		}
	}
}

func stmtRefsRelDef(st *ir.Stmt, target *ir.Rel) bool {
	if st == nil || target == nil {
		return false
	}
	for _, c := range st.Clauses {
		for _, rel := range c.Rels {
			if rel != nil && rel.SameDefinition(target) {
				return true
			}
		}
		for _, n := range c.Nodes {
			if nodeRefsRelDef(n, target) {
				return true
			}
		}
		for _, sub := range c.Stmts {
			if stmtRefsRelDef(sub, target) {
				return true
			}
		}
	}
	return false
}

func nodeRefsRelDef(n *ir.Node, target *ir.Rel) bool {
	if n == nil || target == nil {
		return false
	}
	if rel := n.Rel(); rel != nil && rel.SameDefinition(target) {
		return true
	}
	if sub, ok := n.Val().(*ir.Stmt); ok && sub != nil && stmtRefsRelDef(sub, target) {
		return true
	}
	for i := range n.NumArgs() {
		if nodeRefsRelDef(n.ArgAt(i), target) {
			return true
		}
	}
	return false
}

func (r *renderer) renderWithList(ctes []*ir.Rel) {
	if len(ctes) == 0 {
		return
	}
	recursive := false
	for _, cte := range ctes {
		if cte == nil {
			continue
		}
		if cte.ID.Body != nil && stmtRefsRelDef(cte.ID.Body, cte) {
			recursive = true
			break
		}
		for _, m := range cte.Mods {
			if strings.HasPrefix(m.Phrase, "SEARCH ") || strings.HasPrefix(m.Phrase, "CYCLE") {
				recursive = true
				break
			}
		}
		if recursive {
			break
		}
	}
	if recursive {
		r.w("WITH RECURSIVE ")
	} else {
		r.w("WITH ")
	}
	for i, cte := range ctes {
		if i > 0 {
			r.w(", ")
		}
		r.renderCTE(cte)
	}
	r.wb(' ')
}

func (r *renderer) renderCTE(cte *ir.Rel) {
	if cte == nil {
		return
	}
	r.writeIdent(cte.ID.Name)
	if len(cte.Outs) > 0 && cte.ID.Rows != nil {
		r.wb('(')
		for i, o := range cte.Outs {
			if i > 0 {
				r.w(", ")
			}
			r.writeIdent(o.Name)
		}
		r.wb(')')
	}
	r.w(" AS ")
	for _, m := range cte.Mods {
		if m.Phrase == "MATERIALIZED" || m.Phrase == "NOT MATERIALIZED" {
			if r.db == ir.MySQL {
				r.fail(ErrUnsupportedByDialect, "%s CTE is not supported on MySQL", m.Phrase)
				return
			}
			r.w(m.Phrase)
			r.wb(' ')
		}
	}
	r.wb('(')
	var searchMod *ir.Modifier
	var cycleMod *ir.Modifier
	var virtualCols []string
	for i := range cte.Mods {
		m := &cte.Mods[i]
		switch m.Phrase {
		case "SEARCH DEPTH FIRST", "SEARCH BREADTH FIRST":
			if r.db != ir.PostgreSQL {
				r.fail(ErrUnsupportedByDialect, "%s is only supported on PostgreSQL", m.Phrase)
				return
			}
			if len(m.Nodes) < 2 || m.Nodes[0] == nil {
				r.fail(ErrShape, "%s requires a sequence column and at least one BY column", m.Phrase)
				return
			}
			searchMod = m
			virtualCols = append(virtualCols, m.Nodes[0].Name())
		case "CYCLE":
			if r.db != ir.PostgreSQL {
				r.fail(ErrUnsupportedByDialect, "CYCLE is only supported on PostgreSQL")
				return
			}
			if len(m.Nodes) < 3 || m.Nodes[0] == nil || m.Nodes[1] == nil {
				r.fail(ErrShape, "CYCLE requires mark, path, and at least one tracked column")
				return
			}
			cycleMod = m
			virtualCols = append(virtualCols, m.Nodes[0].Name(), m.Nodes[1].Name())
		}
	}
	if cte.ID.Body != nil {
		switch cte.ID.Body.Form {
		case "INSERT", "UPDATE", "DELETE", "MERGE":
			if r.db != ir.PostgreSQL {
				r.fail(ErrUnsupportedByDialect, "writable CTE (%s in WITH) is only supported on PostgreSQL", cte.ID.Body.Form)
				return
			}
			if len(r.scopes) > 1 {
				r.fail(ErrShape, "WITH clause containing a data-modifying statement (%s) must be at the top level", cte.ID.Body.Form)
				return
			}
		}
		prevVirtual := r.cteVirtualCols
		r.cteVirtualCols = virtualCols
		r.renderNestedQuery(cte.ID.Body, false)
		r.cteVirtualCols = prevVirtual
	} else if cte.ID.Rows != nil {
		r.renderRowSetSource(cte.ID.Rows, cte.ID.Name)
	}
	r.wb(')')
	if searchMod != nil {
		r.wb(' ')
		r.w(searchMod.Phrase)
		r.w(" BY ")
		for i, n := range searchMod.Nodes[1:] {
			if i > 0 {
				r.w(", ")
			}
			r.writeIdent(n.Name())
		}
		r.w(" SET ")
		r.writeIdent(searchMod.Nodes[0].Name())
	}
	if cycleMod != nil {
		r.w(" CYCLE ")
		for i, n := range cycleMod.Nodes[2:] {
			if i > 0 {
				r.w(", ")
			}
			r.writeIdent(n.Name())
		}
		r.w(" SET ")
		r.writeIdent(cycleMod.Nodes[0].Name())
		r.w(" USING ")
		r.writeIdent(cycleMod.Nodes[1].Name())
	}
}

func (r *renderer) renderSelectBodyClauses(s *ir.Stmt, sc *renderScope, includeOrderLimit bool) {
	form := r.dialect.Forms["SELECT"]
	for _, c := range s.Clauses {
		if c.Phrase == "FROM" || c.Phrase == "FROM LATERAL" {
			r.w(" FROM ")
			if c.Phrase == "FROM LATERAL" {
				r.w("LATERAL ")
			}
			r.renderRel(c.Rels[0])
		}
	}
	for _, c := range s.Clauses {
		if !isJoinPhrase(c.Phrase) {
			continue
		}
		if strings.HasPrefix(c.Phrase, "FULL") || strings.Contains(c.Phrase, " FULL ") {
			r.checkPhrase(form, "FULL JOIN")
		} else if strings.HasPrefix(c.Phrase, "RIGHT") || strings.Contains(c.Phrase, " RIGHT ") {
			r.checkPhrase(form, "RIGHT JOIN")
		}
		r.wb(' ')
		r.w(strings.TrimSuffix(c.Phrase, " USING"))
		r.wb(' ')
		r.renderRel(c.Rels[0])
		if len(c.Nodes) > 0 && c.Nodes[0] != nil {
			if strings.Contains(c.Phrase, "USING") || (len(c.Nodes) > 0 && c.Nodes[0].Op() == ir.OpColumn && !strings.Contains(c.Phrase, "LATERAL")) {
				r.w(" USING (")
				for i, n := range c.Nodes {
					if i > 0 {
						r.w(", ")
					}
					r.writeIdent(n.Name())
				}
				r.wb(')')
			} else {
				r.w(" ON ")
				r.renderNode(c.Nodes[0])
			}
		}
	}
	// WHERE
	r.renderCondClauses(" WHERE ", s, "WHERE")
	// GROUP BY
	hasGroupBy := false
	firstGroup := true
	for _, c := range s.Clauses {
		if c.Phrase != "GROUP BY" {
			continue
		}
		hasGroupBy = true
		for _, n := range c.Nodes {
			if firstGroup {
				r.w(" GROUP BY ")
				firstGroup = false
			} else {
				r.w(", ")
			}
			r.renderGroupByNode(n)
		}
	}
	if hasClause(s, "WITH ROLLUP") {
		r.checkPhrase(form, "WITH ROLLUP")
		r.w(" WITH ROLLUP")
	}
	_ = hasGroupBy
	// HAVING
	prevHaving := r.inHaving
	r.inHaving = true
	r.renderCondClauses(" HAVING ", s, "HAVING")
	r.inHaving = prevHaving
	// WINDOW
	firstWin := true
	for _, c := range s.Clauses {
		if c.Phrase != "WINDOW" {
			continue
		}
		for _, n := range c.Nodes {
			if firstWin {
				r.w(" WINDOW ")
				firstWin = false
			} else {
				r.w(", ")
			}
			r.writeIdent(n.Name())
			r.w(" AS ")
			r.renderWindowDef(n)
		}
	}
	if !includeOrderLimit {
		return
	}
	r.renderOrderLimitLock(s, form)
}

func (r *renderer) renderGroupByNode(n *ir.Node) {
	if n == nil {
		return
	}
	// Rewrite 8a: aliased projection referenced in GROUP BY writes 1-based ordinal position.
	for i, p := range r.currentProj {
		if p != nil && p.Op() == ir.OpAlias && (p == n || p.X() == n || sameReplayNode(p.X(), n)) {
			r.w(strconv.Itoa(i + 1))
			return
		}
	}
	r.renderNode(n)
}

func (r *renderer) renderCondClauses(head string, s *ir.Stmt, phrase string) {
	prev := r.inWhere
	if phrase == "WHERE" {
		r.inWhere = true
	}
	defer func() { r.inWhere = prev }()
	wrote := false
	for _, c := range s.Clauses {
		if c.Phrase != phrase {
			continue
		}
		for _, n := range c.Nodes {
			if n == nil {
				continue
			}
			if n.Op() == ir.OpOptional {
				if n.X() == nil {
					continue
				}
				r.optCount++
				n = n.X()
			}
			if n.Flag()&ir.FlagNothing != 0 && r.inWrite {
				r.emptyCondCount++
			}
			if !wrote {
				r.w(head)
				wrote = true
			} else {
				r.w(" AND ")
			}
			needsParen := n.Op() == ir.OpOr
			if needsParen {
				r.wb('(')
			}
			r.renderNode(n)
			if needsParen {
				r.wb(')')
			}
		}
	}
}

func (r *renderer) renderOrderLimitLock(s *ir.Stmt, form *ir.Form) {
	// ORDER BY
	firstOrd := true
	for _, c := range s.Clauses {
		if c.Phrase != "ORDER BY" {
			continue
		}
		for _, n := range c.Nodes {
			if firstOrd {
				r.w(" ORDER BY ")
				firstOrd = false
			} else {
				r.w(", ")
			}
			r.renderNode(n)
		}
	}
	// LIMIT / OFFSET / FETCH FIRST (#2 & #71 negative check)
	hasLimit := false
	var limitClause ir.Clause
	hasOffset := false
	var offsetClause ir.Clause
	for _, c := range s.Clauses {
		switch c.Phrase {
		case "LIMIT":
			hasLimit = true
			limitClause = c
		case "OFFSET":
			hasOffset = true
			offsetClause = c
		case "FETCH FIRST", "FETCH FIRST WITH TIES":
			r.checkPhrase(form, "FETCH FIRST")
			if len(c.Nodes) > 0 {
				n := c.Nodes[0]
				if r.checkNonNegativeLimit("FETCH FIRST", n) {
					r.w(" FETCH FIRST ")
					r.renderNode(n)
					if c.Phrase == "FETCH FIRST WITH TIES" {
						r.w(" ROWS WITH TIES")
					} else {
						r.w(" ROWS ONLY")
					}
				}
			}
		}
	}
	if hasLimit && len(limitClause.Nodes) > 0 {
		if r.checkNonNegativeLimit("LIMIT", limitClause.Nodes[0]) {
			r.w(" LIMIT ")
			r.renderNode(limitClause.Nodes[0])
		}
	} else if hasOffset && (r.db == ir.MySQL || r.db == ir.SQLite) {
		// Rewrite #2: OFFSET without LIMIT on MySQL/SQLite.
		if r.db == ir.MySQL {
			r.w(" LIMIT 18446744073709551615")
		} else {
			r.w(" LIMIT -1")
		}
	}
	if hasOffset && len(offsetClause.Nodes) > 0 {
		if r.checkNonNegativeLimit("OFFSET", offsetClause.Nodes[0]) {
			r.w(" OFFSET ")
			r.renderNode(offsetClause.Nodes[0])
		}
	}
	// Row locks
	for _, c := range s.Clauses {
		if isRowLockPhrase(c.Phrase) {
			r.checkPhrase(form, c.Phrase)
			if r.db == ir.MySQL {
				// #67: reject row lock on derived table in MySQL outer SELECT.
				for _, fc := range s.Clauses {
					if fc.Phrase == "FROM" && len(fc.Rels) > 0 && fc.Rels[0].ID.Kind == ir.RelDerived {
						r.fail(ErrShape, "row lock cannot be applied to a derived table on MySQL")
						return
					}
				}
			}
			r.wb(' ')
			r.w(c.Phrase)
		} else if c.Phrase == "OF" {
			r.w(" OF ")
			for i, rel := range c.Rels {
				if i > 0 {
					r.w(", ")
				}
				r.writeRelRefName(rel)
			}
		} else if c.Phrase == "SKIP LOCKED" || c.Phrase == "NOWAIT" {
			r.checkPhrase(form, c.Phrase)
			r.wb(' ')
			r.w(c.Phrase)
		}
	}
}

func (r *renderer) checkNonNegativeLimit(label string, n *ir.Node) bool {
	if n == nil {
		return true
	}
	v := n.Val()
	if late, ok := v.(ir.Late); ok && r.hasCompileParam {
		var err error
		v, err = evalLate(late, r.compileParam)
		if err != nil {
			r.err = err
			return false
		}
	}
	switch x := v.(type) {
	case int:
		if x < 0 {
			r.fail(ErrOperandType, "%s must not be negative (got %d)", label, x)
			return false
		}
	case int64:
		if x < 0 {
			r.fail(ErrOperandType, "%s must not be negative (got %d)", label, x)
			return false
		}
	case int32:
		if x < 0 {
			r.fail(ErrOperandType, "%s must not be negative (got %d)", label, x)
			return false
		}
	}
	return true
}

func (r *renderer) renderRel(rel *ir.Rel) {
	if rel == nil {
		r.fail(ErrDefinition, "relation was not bound by NewTable")
		return
	}
	if rel.Err != nil {
		r.err = rel.Err
		return
	}
	// ONLY modifier before table name (PG)
	for _, m := range rel.Mods {
		if m.Phrase == "ONLY" {
			if r.db != ir.PostgreSQL {
				r.fail(ErrUnsupportedByDialect, "ONLY is only supported on PostgreSQL")
				return
			}
			r.w("ONLY ")
		}
	}
	switch {
	case rel.ID.Rows != nil:
		if r.inVisibleCTE(rel) {
			r.writeIdent(rel.ID.Name)
			if rel.Alias != "" {
				r.w(" AS ")
				r.writeIdent(rel.Alias)
			}
		} else {
			name := rel.ID.Name
			if rel.Alias != "" {
				name = rel.Alias
			}
			r.renderRowSetSource(rel.ID.Rows, name)
		}
	case rel.ID.Body != nil:
		if r.inVisibleCTE(rel) {
			r.writeIdent(rel.ID.Name)
			if rel.Alias != "" {
				r.w(" AS ")
				r.writeIdent(rel.Alias)
			}
		} else {
			if slices.Contains(r.renderingBodies, rel.ID.Body) {
				r.fail(ErrNotVisible, "recursive relation %q must be declared in With(...)", rel.ID.Name)
				return
			}
			r.renderingBodies = append(r.renderingBodies, rel.ID.Body)
			r.wb('(')
			r.renderNestedQuery(rel.ID.Body, false)
			r.renderingBodies = r.renderingBodies[:len(r.renderingBodies)-1]
			r.w(") AS ")
			name := rel.ID.Name
			if rel.Alias != "" {
				name = rel.Alias
			}
			r.writeIdent(name)
		}
	case rel.ID.Kind == ir.RelFuncTable:
		call := rel.ID.Call
		if len(rel.Mods) > 0 && len(rel.Mods[0].Nodes) > 0 {
			call = rel.Mods[0].Nodes[0]
		}
		isRecord := call != nil && call.Op() == ir.OpPostfix && call.Name() == "AS RECORD"
		actualCall := call
		if isRecord {
			actualCall = call.X()
		}
		if r.db == ir.MySQL && actualCall != nil && strings.EqualFold(actualCall.Name(), "JSON_TABLE") && actualCall.NumArgs() == 2 {
			r.renderMySQLJSONTableFunc(actualCall, rel.Outs)
		} else if actualCall != nil {
			prevFT := r.funcTableRel
			r.funcTableRel = rel
			r.renderNode(actualCall)
			r.funcTableRel = prevFT
		}
		alias := rel.ID.Name
		if rel.Alias != "" {
			alias = rel.Alias
		}
		if alias != "" {
			r.w(" AS ")
			r.writeIdent(alias)
		}
		if isRecord {
			if r.db != ir.PostgreSQL {
				r.fail(ErrUnsupportedByDialect, "pg.RecordTable is only supported on PostgreSQL")
				return
			}
			r.w(" (")
			for i, o := range rel.Outs {
				if i > 0 {
					r.w(", ")
				}
				r.writeIdent(o.Name)
				r.wb(' ')
				sqlType := r.columnSQLType(rel, ir.Column{Name: o.Name, Type: o.Type, Tag: o.Tag, Nullable: o.Nullable})
				if r.err != nil {
					return
				}
				r.w(sqlType)
			}
			r.wb(')')
		} else if len(rel.Outs) > 0 && actualCall != nil {
			callName := strings.ToUpper(actualCall.Name())
			if r.db == ir.PostgreSQL && callName != "JSON_TABLE" && callName != "XMLTABLE" {
				r.w(" (")
				for i, o := range rel.Outs {
					if i > 0 {
						r.w(", ")
					}
					r.writeIdent(o.Name)
				}
				r.wb(')')
			} else if r.db == ir.MySQL && actualCall.Op() == ir.OpRaw {
				r.w(" (")
				for i, o := range rel.Outs {
					if i > 0 {
						r.w(", ")
					}
					r.writeIdent(o.Name)
				}
				r.wb(')')
			}
		}
	default:
		r.recordRead(rel)
		r.writeRelQualName(rel)
		if rel.Alias != "" {
			r.w(" AS ")
			r.writeIdent(rel.Alias)
		}
	}
	// Trailing modifiers (TABLESAMPLE, FORCE INDEX, INDEXED BY, raw TableClause)
	for _, m := range rel.Mods {
		switch m.Phrase {
		case "ONLY", "MATERIALIZED", "NOT MATERIALIZED", "SEARCH DEPTH FIRST", "SEARCH BREADTH FIRST", "CYCLE":
			continue
		}
		if m.DBs != 0 && !r.checkDB(m.DBs, m.Phrase) {
			return
		}
		r.wb(' ')
		if m.Phrase != "" {
			r.w(m.Phrase)
		}
		if len(m.Objs) > 0 {
			if m.Phrase == "FORCE INDEX" || m.Phrase == "USE INDEX" || m.Phrase == "IGNORE INDEX" {
				r.w(" (")
				for i, o := range m.Objs {
					if i > 0 {
						r.w(", ")
					}
					r.writeIdent(o.Name)
				}
				r.wb(')')
			} else {
				for _, o := range m.Objs {
					r.wb(' ')
					r.writeIdent(o.Name)
				}
			}
		} else if len(m.Nodes) > 0 {
			if strings.HasPrefix(m.Phrase, "TABLESAMPLE ") {
				r.w(" (")
				r.renderNode(m.Nodes[0])
				r.wb(')')
				if len(m.Nodes) > 1 && m.Nodes[1] != nil {
					r.w(" REPEATABLE (")
					r.renderNode(m.Nodes[1])
					r.wb(')')
				}
			} else if m.Phrase == "PARTITION" {
				r.w(" (")
				for i, mn := range m.Nodes {
					if i > 0 {
						r.w(", ")
					}
					r.renderNode(mn)
				}
				r.wb(')')
			} else {
				for i, mn := range m.Nodes {
					if i > 0 {
						r.w(", ")
					}
					r.renderNode(mn)
				}
			}
		}
	}
}

func (r *renderer) renderMySQLHints(s *ir.Stmt, leadingSpace bool) {
	if r.db != ir.MySQL {
		for _, c := range s.Clauses {
			if c.Phrase == "HINT" && c.DBs != 0 && c.DBs&r.db == 0 {
				r.checkDB(c.DBs, "HINT")
				return
			}
		}
		return
	}
	var hints []string
	for _, c := range s.Clauses {
		if c.Phrase != "HINT" {
			continue
		}
		for _, n := range c.Nodes {
			if n == nil {
				continue
			}
			var h string
			switch {
			case n.Op() == ir.OpCall:
				saved := r.buf
				savedLit := r.inLitCtx
				r.buf = make([]byte, 0, 32)
				r.inLitCtx = true
				r.renderCall(n)
				h = string(r.buf)
				r.buf = saved
				r.inLitCtx = savedLit
			case n.Val() != nil:
				if str, ok := n.Val().(string); ok {
					h = str
				}
			default:
				h = n.Name()
			}
			if strings.Contains(h, "*/") {
				r.fail(ErrRawArgMismatch, "MySQL optimizer hint cannot contain */")
				return
			}
			if h != "" {
				hints = append(hints, h)
			}
		}
	}
	if len(hints) == 0 {
		return
	}
	if leadingSpace {
		r.wb(' ')
	}
	r.w("/*+ ")
	r.w(strings.Join(hints, " "))
	r.w(" */")
	if !leadingSpace {
		r.wb(' ')
	}
}

func (r *renderer) renderMySQLJSONTableFunc(call *ir.Node, outs []ir.Out) {
	if len(outs) == 0 {
		r.fail(ErrShape, "my.JSONTable shape has no columns")
		return
	}
	r.w("JSON_TABLE(")
	r.renderNode(call.ArgAt(0))
	r.w(", ")
	prevLit := r.inLitCtx
	r.inLitCtx = true
	r.renderNode(call.ArgAt(1))
	r.inLitCtx = prevLit
	r.w(" COLUMNS (")
	for i, o := range outs {
		if i > 0 {
			r.w(", ")
		}
		r.writeIdent(o.Name)
		opts, _ := splitTagFlags(o.Tag)
		isOrd := false
		for _, p := range opts {
			if strings.EqualFold(strings.TrimSpace(p), "ordinality") {
				isOrd = true
			}
		}
		if isOrd {
			r.w(" FOR ORDINALITY")
			continue
		}
		r.wb(' ')
		r.w(mysqlJSONTableColType(o, opts))
		r.w(" PATH ")
		jpath := o.Path
		if jpath == "" {
			if isSimpleJSONKey(o.Name) {
				jpath = "$." + o.Name
			} else {
				jpath = `$.` + `"` + strings.ReplaceAll(strings.ReplaceAll(o.Name, `\`, `\\`), `"`, `\"`) + `"`
			}
		}
		r.writeLiteral(jpath, nil)
		r.w(" ERROR ON ERROR")
	}
	r.w("))")
}

func mysqlJSONTableColType(o ir.Out, opts []string) string {
	for _, part := range opts {
		p := strings.TrimSpace(part)
		if v, ok := strings.CutPrefix(p, "mysql:"); ok && v != "" {
			return v
		}
		if v, ok := strings.CutPrefix(p, "type:"); ok && v != "" {
			return v
		}
	}
	if o.Type != nil {
		if nm := o.Type.Names[1]; nm != "" {
			return nm
		}
		if o.Type.Go != nil {
			switch o.Type.Go.Kind() {
			case reflect.String:
				return "LONGTEXT"
			case reflect.Bool:
				return "TINYINT(1)"
			case reflect.Int8, reflect.Int16:
				return "SMALLINT"
			case reflect.Int32:
				return "INT"
			case reflect.Int, reflect.Int64:
				return "BIGINT"
			case reflect.Uint8, reflect.Uint16:
				return "SMALLINT UNSIGNED"
			case reflect.Uint32:
				return "INT UNSIGNED"
			case reflect.Uint, reflect.Uint64:
				return "BIGINT UNSIGNED"
			case reflect.Float32, reflect.Float64:
				return "DOUBLE"
			}
		}
		switch o.Type.Kind {
		case ir.KindTime:
			return "DATETIME(6)"
		case ir.KindJSON:
			return "JSON"
		case ir.KindNumber:
			return "DECIMAL(65,30)"
		case ir.KindBool:
			return "TINYINT(1)"
		}
	}
	return "LONGTEXT"
}

func (r *renderer) renderSetOp(s *ir.Stmt, form *ir.Form) {
	if len(s.Clauses) == 0 || len(s.Clauses[0].Stmts) < 2 {
		r.fail(ErrShape, "set operation missing branch")
		return
	}
	left, right := s.Clauses[0].Stmts[0], s.Clauses[0].Stmts[1]
	if r.db == ir.SQLite && (s.Form == "INTERSECT ALL" || s.Form == "EXCEPT ALL") {
		r.fail(ErrUnsupportedByDialect, "%s is not supported on SQLite", s.Form)
		return
	}
	// Plan both sides and compare column count/types (exempt single-column SelectCol name mismatch, P1-07).
	var lp, rp *selectPlan
	var louts, routs []ir.Out
	if left.Proj.Kind == ir.ProjFunc {
		var err error
		lp, err = planProjection(left)
		if err != nil {
			r.err = err
			return
		}
		if r.plan == nil {
			r.plan = lp
		}
		for i, c := range lp.cols {
			nullable := i < len(lp.colNullableOk) && lp.colNullableOk[i]
			louts = append(louts, ir.Out{Name: c.Name(), Node: c, Type: c.Type(), Nullable: nullable})
		}
	} else {
		louts = left.Proj.Outs
	}
	if right.Proj.Kind == ir.ProjFunc {
		var err error
		rp, err = planProjection(right)
		if err != nil {
			r.err = err
			return
		}
		for i, c := range rp.cols {
			nullable := i < len(rp.colNullableOk) && rp.colNullableOk[i]
			routs = append(routs, ir.Out{Name: c.Name(), Node: c, Type: c.Type(), Nullable: nullable})
		}
	} else {
		routs = right.Proj.Outs
	}
	if len(louts) > 0 && len(routs) > 0 && len(louts) != len(routs) {
		r.fail(ErrShape, "set operation branches have %d and %d columns", len(louts), len(routs))
		return
	}

	leftNeedsWrap := r.db == ir.SQLite && (hasClause(left, "ORDER BY") || hasClause(left, "LIMIT"))
	rightNeedsWrap := r.db == ir.SQLite && (hasClause(right, "ORDER BY") || hasClause(right, "LIMIT") || isSetOpForm(right.Form))

	if leftNeedsWrap {
		r.w("SELECT * FROM (")
	} else if r.db != ir.SQLite && isSetOpForm(left.Form) {
		r.wb('(')
	}
	r.renderStmt(left)
	if leftNeedsWrap {
		r.w(") AS _deform_set_l")
	} else if r.db != ir.SQLite && isSetOpForm(left.Form) {
		r.wb(')')
	}
	r.wb(' ')
	r.w(string(s.Form))
	r.wb(' ')
	if rightNeedsWrap {
		r.w("SELECT * FROM (")
	} else if r.db != ir.SQLite && isSetOpForm(right.Form) {
		r.wb('(')
	}
	savedPlan := r.plan
	prevInferred := r.projInferred
	r.projInferred = true
	r.renderStmt(right)
	r.projInferred = prevInferred
	r.plan = savedPlan
	if rightNeedsWrap {
		r.w(") AS _deform_set")
	} else if r.db != ir.SQLite && isSetOpForm(right.Form) {
		r.wb(')')
	}

	prevSetOrd := r.inSetOpOrder
	prevLeftCols := r.setOpLeftCols
	r.inSetOpOrder = true
	r.setOpLeftCols = louts
	r.renderOrderLimitLock(s, form)
	r.inSetOpOrder = prevSetOrd
	r.setOpLeftCols = prevLeftCols
}

func isSetOpForm(f ir.FormID) bool {
	switch f {
	case "UNION", "UNION ALL", "INTERSECT", "INTERSECT ALL", "EXCEPT", "EXCEPT ALL":
		return true
	}
	return false
}

// buildCountStmt transforms q into Count's statement (#14, #21a, #69).
func buildCountStmt(s *ir.Stmt, c *Client) (string, []any, error) {
	if s == nil {
		return "", nil, ErrShape
	}
	for _, cl := range s.Clauses {
		if isRowLockPhrase(cl.Phrase) {
			return "", nil, &reason{text: "deform: Count cannot be used with a row lock (FOR UPDATE/SHARE)", is: ErrShape}
		}
		if cl.Phrase == "WITH" {
			for _, rel := range cl.Rels {
				if rel.ID.Body != nil && (rel.ID.Body.Form == "INSERT" || rel.ID.Body.Form == "UPDATE" || rel.ID.Body.Form == "DELETE" || rel.ID.Body.Form == "MERGE") {
					return "", nil, &reason{text: "deform: Count cannot wrap a query with a write CTE", is: ErrShape}
				}
			}
		}
	}
	// Strip ORDER BY, LIMIT, OFFSET, FETCH FIRST.
	stripped := *s
	stripped.Clauses = make([]ir.Clause, 0, len(s.Clauses))
	for _, cl := range s.Clauses {
		switch cl.Phrase {
		case "ORDER BY", "LIMIT", "OFFSET", "FETCH FIRST", "FETCH FIRST WITH TIES":
			continue
		default:
			stripped.Clauses = append(stripped.Clauses, cl)
		}
	}
	simple := !isSetOpForm(stripped.Form) &&
		!hasClause(&stripped, "DISTINCT") &&
		!hasClause(&stripped, "DISTINCT ON") &&
		!hasClause(&stripped, "GROUP BY") &&
		!hasClause(&stripped, "HAVING")
	if simple && stripped.Proj.Kind == ir.ProjFunc {
		p, err := planProjection(&stripped)
		if err != nil {
			return "", nil, err
		}
		for _, col := range p.cols {
			if col.Op() != ir.OpColumn || col.Flag()&ir.FlagRows != 0 || col.Flag()&ir.FlagAggregate != 0 {
				simple = false
				break
			}
		}
	} else if simple && stripped.Proj.Kind == ir.ProjShape {
		for _, o := range stripped.Proj.Outs {
			if o.Node != nil && (o.Node.Op() != ir.OpColumn || o.Node.Flag()&ir.FlagRows != 0 || o.Node.Flag()&ir.FlagAggregate != 0) {
				simple = false
				break
			}
		}
	}
	if c == nil {
		c, _ = s.Client.(*Client)
	}
	if c == nil {
		return "", nil, ErrNoExecutor
	}
	r := acquireRenderer(c)
	defer releaseRenderer(r)
	if simple {
		stripped.Proj = ir.Projection{Kind: ir.ProjShape, Outs: []ir.Out{{Node: ir.NewCall(ir.AllDatabases, "COUNT", ir.NullNever)}}}
		r.renderStmt(&stripped)
	} else {
		r.w("SELECT COUNT(*) FROM (")
		r.renderStmt(&stripped)
		r.w(") AS _deform_cnt")
	}
	if r.err != nil {
		return "", nil, r.err
	}
	argsCopy := make([]any, len(r.args))
	copy(argsCopy, r.args)
	return string(r.buf), argsCopy, nil
}

// buildExistsStmt renders SELECT EXISTS (...) preserving projection (or SELECT 1 when empty, 22a).
func buildExistsStmt(s *ir.Stmt, c *Client) (string, []any, error) {
	if s == nil {
		return "", nil, ErrShape
	}
	if c == nil {
		c, _ = s.Client.(*Client)
	}
	if c == nil {
		return "", nil, ErrNoExecutor
	}
	for _, cl := range s.Clauses {
		if isRowLockPhrase(cl.Phrase) {
			return "", nil, &reason{text: "deform: Exists cannot be used with a row lock (FOR UPDATE/SHARE)", is: ErrShape}
		}
	}
	target := *s
	if target.Form == "SELECT" && target.Proj.Kind == ir.ProjNone {
		target.Proj = ir.Projection{Kind: ir.ProjShape, Outs: []ir.Out{{Node: ir.Literal(1)}}}
	}
	r := acquireRenderer(c)
	defer releaseRenderer(r)
	r.w("SELECT EXISTS (")
	r.renderStmt(&target)
	r.wb(')')
	if r.err != nil {
		return "", nil, r.err
	}
	argsCopy := make([]any, len(r.args))
	copy(argsCopy, r.args)
	return string(r.buf), argsCopy, nil
}

func (r *renderer) renderRowSetSource(rs *ir.RowSet, alias string) {
	if rs == nil {
		r.fail(ErrEmptyValues, "empty RowSet")
		return
	}
	if rs.Once {
		r.fail(ErrShape, "ValuesSeq can only be passed to pg.CopyFrom")
		return
	}
	if rs.Spread == ir.SpreadList {
		r.renderListSource(rs, alias)
		return
	}
	if rs.Spread == ir.SpreadUnnest && r.db == ir.PostgreSQL {
		r.renderUnnestRows(rs, alias)
		return
	}
	if rs.Spread == ir.SpreadJSONTable && r.db == ir.MySQL {
		r.renderMySQLJSONTableRows(rs, alias)
		return
	}
	if rs.Spread == ir.SpreadJSONEach && r.db == ir.SQLite {
		r.renderSQLiteJSONEachRows(rs, alias)
		return
	}
	// Default: VALUES (...), (...)
	var cols []*ir.Node
	count := 0
	r.w("(VALUES ")
	for sets, err := range rs.Rows {
		if err != nil {
			r.fail(ErrShape, "%v", err)
			return
		}
		if count == 0 {
			for _, a := range sets {
				if a.Col == nil {
					r.fail(ErrDefinition, "VALUES column was not bound by a table or shape")
					return
				}
				if r.db == ir.SQLite && (a.How == ir.HowDefault || (a.Maybe && a.How == ir.HowDefault)) {
					r.fail(ErrUnsupportedByDialect, "DEFAULT in VALUES is not supported on SQLite")
					return
				}
				cols = append(cols, a.Col)
			}
		} else {
			r.w(", ")
		}
		if len(sets) != len(cols) {
			r.fail(ErrShape, "row %d writes %d columns, expected %d", count+1, len(sets), len(cols))
			return
		}
		if r.db == ir.MySQL {
			r.w("ROW(")
		} else {
			r.wb('(')
		}
		for j, a := range sets {
			if j > 0 {
				r.w(", ")
			}
			if r.db == ir.SQLite && a.Maybe && a.How == ir.HowDefault {
				r.fail(ErrUnsupportedByDialect, "SetOrDefault is not supported on SQLite")
				return
			}
			switch a.How {
			case ir.HowNull:
				r.w("NULL")
			case ir.HowDefault:
				if r.db == ir.SQLite {
					r.fail(ErrUnsupportedByDialect, "DEFAULT in VALUES is not supported on SQLite")
					return
				}
				r.w("DEFAULT")
			default:
				cast := ""
				if r.db == ir.PostgreSQL && count == 0 && a.Src != nil && a.Src.Op() == ir.OpParam {
					cast = r.castTypeForGoValue(a.Src.Val(), a.Src)
				} else if r.db == ir.MySQL && a.Src != nil && nodeIsDecimal(a.Src) {
					cast = "DECIMAL(65,30)"
				}
				r.renderOperand(a.Src, cast)
			}
		}
		r.wb(')')
		count++
	}
	if count == 0 {
		r.fail(ErrEmptyValues, "VALUES has no rows")
		return
	}
	r.w(") AS ")
	if alias == "" {
		alias = "_deform_v"
	}
	r.writeIdent(alias)
	r.w(" (")
	for j, c := range cols {
		if j > 0 {
			r.w(", ")
		}
		r.writeIdent(c.Name())
	}
	r.wb(')')
}

func (r *renderer) renderUnnestRows(rs *ir.RowSet, alias string) {
	var cols []*ir.Node
	var colVals [][]any
	for sets, err := range rs.Rows {
		if err != nil {
			r.fail(ErrShape, "%v", err)
			return
		}
		if len(cols) == 0 {
			cols = make([]*ir.Node, len(sets))
			colVals = make([][]any, len(sets))
			for j, a := range sets {
				if a.Col == nil {
					r.fail(ErrDefinition, "pg.UnnestRows column was not bound by a table or shape")
					return
				}
				cols[j] = a.Col
			}
		}
		for j, a := range sets {
			if a.How == ir.HowExpr || a.How == ir.HowDefault {
				r.fail(ErrShape, "pg.UnnestRows accepts plain values only")
				return
			}
			if a.How == ir.HowNull || a.Src == nil {
				colVals[j] = append(colVals[j], nil)
			} else {
				colVals[j] = append(colVals[j], r.encodeValue(a.Src.Val(), a.Src))
			}
		}
	}
	if len(cols) == 0 {
		r.fail(ErrEmptyValues, "pg.UnnestRows has no rows")
		return
	}
	r.w("UNNEST(")
	for j, c := range cols {
		if j > 0 {
			r.w(", ")
		}
		elemType := "text"
		if c.Type() != nil && c.Type().Names[0] != "" {
			elemType = stripTypeLen(c.Type().Names[0], ir.PostgreSQL)
		}
		r.addParam(Array[any](colVals[j]), c, elemType+"[]")
	}
	r.w(") AS ")
	if alias == "" {
		alias = "_deform_u"
	}
	r.writeIdent(alias)
	r.w(" (")
	for j, c := range cols {
		if j > 0 {
			r.w(", ")
		}
		r.writeIdent(c.Name())
	}
	r.wb(')')
}

func (r *renderer) renderMySQLJSONTableRows(rs *ir.RowSet, alias string) {
	var cols []*ir.Node
	var rows []map[string]any
	for sets, err := range rs.Rows {
		if err != nil {
			r.fail(ErrShape, "%v", err)
			return
		}
		if len(cols) == 0 {
			for _, a := range sets {
				if a.Col == nil {
					r.fail(ErrDefinition, "my.JSONTableRows column was not bound by a table or shape")
					return
				}
				if nodeIsMySQLTimeCol(a.Col) {
					r.fail(ErrUnsupportedByDialect, "my.JSONTableRows cannot write into TIME column %q", a.Col.Name())
					return
				}
				cols = append(cols, a.Col)
			}
		}
		m := make(map[string]any, len(sets))
		for _, a := range sets {
			if a.How == ir.HowExpr || a.How == ir.HowDefault {
				r.fail(ErrShape, "my.JSONTableRows accepts plain values only")
				return
			}
			if a.How == ir.HowNull || a.Src == nil {
				m[a.Col.Name()] = nil
			} else if tm, ok := a.Src.Val().(time.Time); ok {
				if nodeIsDateCol(a.Col, ir.MySQL) {
					m[a.Col.Name()] = tm.Format("2006-01-02")
				} else {
					m[a.Col.Name()] = r.formatMySQLJSONTime(tm)
				}
			} else if b, ok := a.Src.Val().([]byte); ok {
				if b == nil {
					m[a.Col.Name()] = nil
				} else {
					m[a.Col.Name()] = hex.EncodeToString(b)
				}
			} else {
				m[a.Col.Name()] = a.Src.Val()
			}
		}
		rows = append(rows, m)
	}
	if len(cols) == 0 {
		r.fail(ErrEmptyValues, "my.JSONTableRows has no rows")
		return
	}
	doc, err := jsonValueMarshal(rows)
	if err != nil {
		r.fail(ErrOperandType, "cannot encode my.JSONTableRows JSON: %v", err)
		return
	}
	hasBytes := false
	for _, c := range cols {
		if c.Kind() == ir.KindBytes {
			hasBytes = true
			break
		}
	}
	if alias == "" {
		alias = "_excluded"
	}
	if hasBytes {
		r.w("(SELECT ")
		for j, c := range cols {
			if j > 0 {
				r.w(", ")
			}
			if c.Kind() == ir.KindBytes {
				r.w("UNHEX(")
				r.writeIdent(c.Name())
				r.w(") AS ")
				r.writeIdent(c.Name())
			} else {
				r.writeIdent(c.Name())
			}
		}
		r.w(" FROM ")
	}
	r.w("JSON_TABLE(")
	r.addParam(string(doc), nil, "")
	r.w(", '$[*]' COLUMNS (")
	for j, c := range cols {
		if j > 0 {
			r.w(", ")
		}
		r.writeIdent(c.Name())
		r.wb(' ')
		// Rewrite 22h: widen numeric/text/time types with ERROR ON ERROR.
		switch {
		case nodeIsDateCol(c, ir.MySQL):
			r.w("DATE")
		case c.Kind() == ir.KindTime:
			r.w("DATETIME(6)")
		case nodeIsDecimal(c):
			r.w("DECIMAL(65,30)")
		case nodeIsInt(c):
			r.w("BIGINT")
		case nodeIsFloat(c):
			r.w("DOUBLE")
		case c.Kind() == ir.KindBool:
			r.w("BOOLEAN")
		default:
			r.w("LONGTEXT")
		}
		r.w(" PATH ")
		r.writeStringLit("$." + c.Name())
		r.w(" ERROR ON ERROR")
	}
	if hasBytes {
		r.w(")) AS _deform_jt) AS ")
	} else {
		r.w(")) AS ")
	}
	r.writeIdent(alias)
}

func (r *renderer) renderSQLiteJSONEachRows(rs *ir.RowSet, alias string) {
	var cols []*ir.Node
	var rows []map[string]any
	preserveTime := false
	if r.dialect.Types != nil {
		if rec := r.dialect.Types[reflect.TypeFor[time.Time]()]; rec != nil && rec.Encode == nil {
			preserveTime = true
		}
	}
	for sets, err := range rs.Rows {
		if err != nil {
			r.fail(ErrShape, "%v", err)
			return
		}
		if len(cols) == 0 {
			for _, a := range sets {
				if a.Col == nil {
					r.fail(ErrDefinition, "lite.JSONEachRows column was not bound by a table or shape")
					return
				}
				cols = append(cols, a.Col)
			}
		}
		m := make(map[string]any, len(sets))
		for _, a := range sets {
			if a.How == ir.HowExpr || a.How == ir.HowDefault {
				r.fail(ErrShape, "lite.JSONEachRows accepts plain values only")
				return
			}
			if a.How == ir.HowNull || a.Src == nil {
				m[a.Col.Name()] = nil
			} else if tm, ok := a.Src.Val().(time.Time); ok {
				if preserveTime {
					r.fail(ErrOperandType, "time.Time is not supported in lite.JSONEachRows when sqlite.WithPreserveTimeArg() is set; use Values")
					return
				}
				if nodeIsDateCol(a.Col, ir.SQLite) {
					m[a.Col.Name()] = tm.Format("2006-01-02")
				} else {
					m[a.Col.Name()] = tm.UTC().Format("2006-01-02 15:04:05.999999999")
				}
			} else if b, ok := a.Src.Val().([]byte); ok {
				if b == nil {
					m[a.Col.Name()] = nil
				} else {
					m[a.Col.Name()] = hex.EncodeToString(b)
				}
			} else {
				m[a.Col.Name()] = a.Src.Val()
			}
		}
		rows = append(rows, m)
	}
	if len(cols) == 0 {
		r.fail(ErrEmptyValues, "lite.JSONEachRows has no rows")
		return
	}
	doc, err := jsonValueMarshal(rows)
	if err != nil {
		r.fail(ErrOperandType, "cannot encode lite.JSONEachRows JSON: %v", err)
		return
	}
	r.w("(SELECT ")
	for j, c := range cols {
		if j > 0 {
			r.w(", ")
		}
		if c.Kind() == ir.KindBytes {
			r.w("unhex(json_extract(value, ")
			r.writeStringLit("$." + c.Name())
			r.w(")) AS ")
		} else {
			r.w("json_extract(value, ")
			r.writeStringLit("$." + c.Name())
			r.w(") AS ")
		}
		r.writeIdent(c.Name())
	}
	r.w(" FROM json_each(")
	r.addParam(string(doc), nil, "")
	r.w(")) AS ")
	if alias == "" {
		alias = "_deform_each"
	}
	r.writeIdent(alias)
}

func (r *renderer) renderListSource(rs *ir.RowSet, alias string) {
	var vals []any
	var sampleNode *ir.Node
	for sets, err := range rs.Rows {
		if err != nil {
			r.fail(ErrShape, "%v", err)
			return
		}
		if len(sets) == 0 || sets[0].Src == nil {
			continue
		}
		if sampleNode == nil {
			sampleNode = sets[0].Src
		}
		vals = append(vals, sets[0].Src.Val())
	}
	if len(vals) == 0 {
		r.fail(ErrEmptyValues, "List has no items")
		return
	}
	if alias == "" {
		alias = "_deform_list"
	}
	if r.db == ir.PostgreSQL {
		elemType := stripTypeLen(r.castTypeForGoValue(vals[0], sampleNode), ir.PostgreSQL)
		if elemType == "" {
			elemType = "text"
		}
		enc := make([]any, len(vals))
		for i, v := range vals {
			enc[i] = r.encodeValue(v, sampleNode)
		}
		r.w("UNNEST(")
		r.addParam(Array[any](enc), sampleNode, elemType+"[]")
		r.w(") WITH ORDINALITY AS ")
		r.writeIdent(alias)
		r.w(` ("value", "ord")`)
		return
	}
	// MySQL / SQLite JSON array encoding (with OA-1 MySQL d.Loc formatting for time.Time).
	preserveTime := false
	if r.db == ir.SQLite && r.dialect.Types != nil {
		if rec := r.dialect.Types[reflect.TypeFor[time.Time]()]; rec != nil && rec.Encode == nil {
			preserveTime = true
		}
	}
	_, isBytes := vals[0].([]byte)
	if !isBytes && sampleNode != nil && sampleNode.Kind() == ir.KindBytes {
		isBytes = true
	}
	isDecimal := nodeIsDecimal(sampleNode)
	encoded := make([]any, len(vals))
	for i, v := range vals {
		if tm, ok := v.(time.Time); ok {
			if preserveTime {
				r.fail(ErrOperandType, "time.Time is not supported in List when sqlite.WithPreserveTimeArg() is set")
				return
			}
			if r.db == ir.MySQL {
				encoded[i] = r.formatMySQLJSONTime(tm)
			} else {
				encoded[i] = tm.UTC().Format("2006-01-02 15:04:05.999999999")
			}
		} else if b, ok := v.([]byte); ok {
			if b == nil {
				encoded[i] = nil
			} else {
				encoded[i] = hex.EncodeToString(b)
			}
		} else {
			ev := r.encodeValue(v, sampleNode)
			if isDecimal {
				if s, ok := ev.(string); ok {
					if r.db == ir.MySQL && !mysqlDecimalFits(s) {
						r.fail(ErrOperandType, "decimal %q overflows MySQL DECIMAL(65,30)", s)
						return
					}
					if r.db == ir.SQLite && !isDecimalText(s) {
						r.fail(ErrOperandType, "value %q is not a decimal number", s)
						return
					}
				}
			}
			encoded[i] = ev
		}
	}
	doc, err := jsonValueMarshal(encoded)
	if err != nil {
		r.fail(ErrOperandType, "cannot encode List JSON: %v", err)
		return
	}
	if r.db == ir.MySQL {
		if isBytes {
			r.w("(SELECT ")
			r.writeIdent("ord")
			r.w(", UNHEX(")
			r.writeIdent("value")
			r.w(") AS ")
			r.writeIdent("value")
			r.w(" FROM ")
		}
		r.w("JSON_TABLE(")
		r.addParam(string(doc), nil, "")
		r.w(", '$[*]' COLUMNS (")
		r.writeIdent("ord")
		r.w(" FOR ORDINALITY, ")
		r.writeIdent("value")
		r.wb(' ')
		switch {
		case isDecimal:
			r.w("DECIMAL(65,30)")
		default:
			switch vals[0].(type) {
			case int, int8, int16, int32, int64:
				r.w("BIGINT")
			case uint, uint8, uint16, uint32, uint64:
				r.w("UNSIGNED")
			case float32, float64:
				r.w("DOUBLE")
			case bool:
				r.w("BOOLEAN")
			case time.Time:
				r.w("DATETIME(6)")
			default:
				r.w("LONGTEXT")
			}
		}
		if isBytes {
			r.w(" PATH '$' ERROR ON ERROR)) AS _deform_jt) AS ")
		} else {
			r.w(" PATH '$' ERROR ON ERROR)) AS ")
		}
		r.writeIdent(alias)
		return
	}
	r.w("(SELECT ")
	switch {
	case isBytes:
		r.w("unhex(value) AS ")
	case isDecimal:
		r.w("CAST(value AS NUMERIC) AS ")
	default:
		r.w("value AS ")
	}
	r.writeIdent("value")
	r.w(", CAST(key AS INTEGER) + 1 AS ")
	r.writeIdent("ord")
	r.w(" FROM json_each(")
	r.addParam(string(doc), nil, "")
	r.w(")) AS ")
	r.writeIdent(alias)
}
