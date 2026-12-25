package deform

import (
	"bytes"
	"database/sql/driver"
	"encoding/json/v2"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/ecospec/go-deform/internal/ir"
)

func (r *renderer) renderInsert(s *ir.Stmt, form *ir.Form) {
	intoClause, ok := firstClause(s, "INTO")
	if !ok || len(intoClause.Rels) == 0 {
		r.fail(ErrShape, "INSERT missing target table")
		return
	}
	target := intoClause.Rels[0]
	r.checkWritableTarget(target)
	if r.err != nil {
		return
	}
	r.recordTarget(target)

	// Collect WITH CTEs from both the INSERT statement and any nested SELECT source.
	var withRels []*ir.Rel
	for _, c := range s.Clauses {
		if c.Phrase == "WITH" {
			withRels = append(withRels, c.Rels...)
		}
	}
	selectClause, hasSelect := firstClause(s, "SELECT")
	if hasSelect && len(selectClause.Stmts) > 0 && selectClause.Stmts[0] != nil {
		for _, c := range selectClause.Stmts[0].Clauses {
			if c.Phrase == "WITH" {
				withRels = append(withRels, c.Rels...)
			}
		}
	}
	hasWith := len(withRels) > 0
	var withClause ir.Clause
	if hasWith {
		withClause = ir.Clause{Phrase: "WITH", Rels: withRels}
	}
	sc := r.allocScope(false, false)
	sc.targetRel = target
	sc.from = []*ir.Rel{target}
	sc.with = withRels
	r.scopes = append(r.scopes, sc)
	defer func() { r.scopes = r.scopes[:len(r.scopes)-1] }()

	// MySQL INSERT ... WITH rewrite (#17): CTE sits before SELECT, not before INSERT.
	if hasWith && r.db != ir.MySQL {
		r.renderWithList(withRels)
	}

	if hasClause(s, "REPLACE") {
		if r.db != ir.MySQL {
			r.fail(ErrUnsupportedByDialect, "REPLACE INTO is only supported on MySQL")
			return
		}
		r.w("REPLACE")
	} else {
		r.w("INSERT")
	}
	r.renderMySQLHints(s, true)
	// Check OR IGNORE / OR REPLACE (SQLite) and IGNORE (MySQL) modifiers from Ext
	for _, c := range s.Clauses {
		if c.Phrase == "IGNORE" {
			r.checkPhrase(form, "IGNORE")
			r.w(" IGNORE")
		} else if strings.HasPrefix(c.Phrase, "OR ") {
			if r.db != ir.SQLite {
				r.fail(ErrUnsupportedByDialect, "%s is only supported on SQLite", c.Phrase)
				return
			}
			r.wb(' ')
			r.w(c.Phrase)
		}
	}
	r.w(" INTO ")
	r.writeRelQualName(target)

	hasDefaultValues := hasClause(s, "DEFAULT VALUES")
	valuesClause, hasValues := firstClause(s, "VALUES")
	hasConflict := hasClause(s, "ON CONFLICT")
	hasDupKey := hasClause(s, "ON DUPLICATE KEY UPDATE")

	// Track assigned column names to reject duplicates and unassigned SetExcluded (#26, #27).
	assignedCols := map[string]bool{}
	maybeCols := map[string]bool{}

	if hasDefaultValues {
		r.checkPhrase(form, "DEFAULT VALUES")
		if r.db == ir.MySQL {
			// Rewrite #16: MySQL syntax for all-default insert is () VALUES ().
			r.w(" () VALUES ()")
		} else {
			r.w(" DEFAULT VALUES")
		}
	} else if hasValues && len(valuesClause.Nodes) > 0 {
		rs, _ := valuesClause.Nodes[0].Val().(*ir.RowSet)
		if rs == nil {
			r.fail(ErrEmptyValues, "INSERT VALUES has no rows")
			return
		}
		if rs.Once {
			r.fail(ErrShape, "ValuesSeq can only be passed to pg.CopyFrom")
			return
		}
		if rs.Spread == ir.SpreadUnnest && r.db == ir.PostgreSQL {
			r.renderInsertFromRowSet(target, rs, hasWith, withClause, hasConflict, hasDupKey, assignedCols, maybeCols, true)
		} else if rs.Spread == ir.SpreadJSONTable && r.db == ir.MySQL {
			r.renderInsertFromRowSet(target, rs, hasWith, withClause, hasConflict, hasDupKey, assignedCols, maybeCols, false)
		} else if rs.Spread == ir.SpreadJSONEach && r.db == ir.SQLite {
			r.renderInsertFromRowSet(target, rs, hasWith, withClause, hasConflict, hasDupKey, assignedCols, maybeCols, false)
		} else {
			r.renderInsertLiteralValues(target, rs, assignedCols, maybeCols)
		}
	} else if hasSelect && len(selectClause.Stmts) > 0 {
		body := selectClause.Stmts[0]
		sets := s.Proj.Sets
		if len(sets) == 0 {
			r.fail(ErrShape, "INSERT ... SELECT requires column/source pairs via SetExpr")
			return
		}
		if err := r.checkDuplicateSets(sets, target); err != nil {
			r.err = err
			return
		}
		r.w(" (")
		for i, a := range sets {
			if i > 0 {
				r.w(", ")
			}
			r.writeIdent(a.Col.Name())
			assignedCols[a.Col.Name()] = true
			if a.Maybe {
				maybeCols[a.Col.Name()] = true
			}
		}
		r.w(") ")
		// Rewrite 22i: SQLite INSERT ... SELECT ... ON CONFLICT wraps source with WHERE 1 = 1.
		wrapSQLite := r.db == ir.SQLite && hasConflict
		if wrapSQLite {
			r.w("SELECT * FROM (")
		}
		if hasWith && r.db == ir.MySQL {
			r.renderWithList(withRels)
		}
		sc := &renderScope{nullable: map[*ir.Rel]bool{}}
		r.collectScopeFrom(body, sc)
		r.scopes = append(r.scopes, sc)
		r.w("SELECT ")
		for i, a := range sets {
			if i > 0 {
				r.w(", ")
			}
			r.renderNode(a.Src)
		}
		r.renderSelectBodyClauses(body, sc, true)
		r.scopes = r.scopes[:len(r.scopes)-1]
		if wrapSQLite {
			r.w(") AS _deform_insert WHERE 1 = 1")
		}
		r.mysqlExcludedFromSelect = true
	} else if len(s.Proj.Sets) > 0 {
		if err := r.checkDuplicateSets(s.Proj.Sets, target); err != nil {
			r.err = err
			return
		}
		r.w(" (")
		for i, a := range s.Proj.Sets {
			if i > 0 {
				r.w(", ")
			}
			r.writeIdent(a.Col.Name())
			assignedCols[a.Col.Name()] = true
			if a.Maybe {
				maybeCols[a.Col.Name()] = true
			}
		}
		r.w(")")
		if hasClause(s, "OVERRIDING SYSTEM VALUE") {
			r.w(" OVERRIDING SYSTEM VALUE")
		} else if hasClause(s, "OVERRIDING USER VALUE") {
			r.w(" OVERRIDING USER VALUE")
		}
		r.w(" VALUES (")
		for i, a := range s.Proj.Sets {
			if i > 0 {
				r.w(", ")
			}
			r.renderAssignValue(a)
		}
		r.wb(')')
	} else {
		r.fail(ErrShape, "INSERT requires Set, Rows, Select, or DefaultValues")
		return
	}
	if r.err != nil {
		return
	}

	// MySQL row alias AS _excluded for ON DUPLICATE KEY UPDATE (#7)
	if hasDupKey {
		r.checkPhrase(form, "ON DUPLICATE KEY UPDATE")
		r.mysqlExcluded = &ir.Rel{ID: ir.RelID{Kind: ir.RelExcluded, Name: "_excluded"}}
		if r.db == ir.MySQL && !r.mysqlExcludedFromSelect && r.dialect.Caps.UpsertAlias && !hasDefaultValues {
			r.w(" AS _excluded")
			r.mysqlWroteExcludedAlias = true
		}
	}

	// ON CONFLICT (PG / SQLite)
	r.renderConflictClauses(s, form, target, assignedCols, maybeCols)
	// ON DUPLICATE KEY UPDATE (MySQL)
	if hasDupKey && r.err == nil {
		r.w(" ON DUPLICATE KEY UPDATE ")
		var sets []ir.Assign
		for _, c := range s.Clauses {
			if c.Phrase == "SET" {
				sets = append(sets, c.Sets...)
			}
		}
		if len(sets) == 0 {
			r.fail(ErrEmptyUpdateSet, "ON DUPLICATE KEY UPDATE requires at least one assignment")
			return
		}
		if err := r.checkDuplicateSets(sets, target); err != nil {
			r.err = err
			return
		}
		for i, a := range sets {
			if i > 0 {
				r.w(", ")
			}
			if a.How == ir.HowExcluded {
				if !assignedCols[a.Col.Name()] || maybeCols[a.Col.Name()] {
					r.fail(ErrNotVisible, "SetExcluded(%q) requires column %q to be unconditionally assigned in INSERT", a.Col.Name(), a.Col.Name())
					return
				}
			}
			r.writeIdent(a.Col.Name())
			r.w(" = ")
			r.renderAssignValue(a)
		}
	}
	r.mysqlExcluded = nil
	r.mysqlWroteExcludedAlias = false

	// RETURNING (PG / SQLite)
	if s.Proj.Kind == ir.ProjFunc || s.Proj.Kind == ir.ProjShape {
		r.checkPhrase(form, "RETURNING")
		r.renderReturning(s, target)
	}
}

func (r *renderer) renderInsertLiteralValues(target *ir.Rel, rs *ir.RowSet, assignedCols, maybeCols map[string]bool) {
	var cols []*ir.Node
	rows := 0
	// Collect rows first so we know column list before emitting header.
	var allRows [][]ir.Assign
	for sets, err := range rs.Rows {
		if err != nil {
			r.fail(ErrShape, "%v", err)
			return
		}
		if rows == 0 {
			for _, a := range sets {
				if r.db == ir.SQLite && (a.How == ir.HowDefault || (a.Maybe && a.How == ir.HowDefault)) {
					r.fail(ErrUnsupportedByDialect, "SetDefault / SetOrDefault is not supported in multi-row VALUES on SQLite")
					return
				}
				cols = append(cols, a.Col)
				assignedCols[a.Col.Name()] = true
			}
		} else if len(sets) != len(cols) {
			r.fail(ErrShape, "row %d writes %d columns, expected %d", rows+1, len(sets), len(cols))
			return
		}
		for _, a := range sets {
			if a.Maybe {
				maybeCols[a.Col.Name()] = true
			}
			if r.db == ir.SQLite && a.How == ir.HowDefault {
				r.fail(ErrUnsupportedByDialect, "SetDefault / SetOrDefault is not supported in multi-row VALUES on SQLite")
				return
			}
		}
		allRows = append(allRows, sets)
		rows++
	}
	if rows == 0 {
		r.fail(ErrEmptyValues, "INSERT VALUES has no rows")
		return
	}
	if target != nil {
		if err := r.checkDuplicateSets(allRows[0], target); err != nil {
			r.err = err
			return
		}
	}
	r.w(" (")
	for i, c := range cols {
		if i > 0 {
			r.w(", ")
		}
		r.writeIdent(c.Name())
	}
	r.w(") VALUES ")
	for ri, sets := range allRows {
		if ri > 0 {
			r.w(", ")
		}
		r.wb('(')
		for j, a := range sets {
			if j > 0 {
				r.w(", ")
			}
			r.renderAssignValue(a)
		}
		r.wb(')')
	}
}

func (r *renderer) renderInsertFromRowSet(target *ir.Rel, rs *ir.RowSet, hasWith bool, withClause ir.Clause, hasConflict, hasDupKey bool, assignedCols, maybeCols map[string]bool, isPG bool) {
	if r.db == ir.MySQL {
		r.mysqlExcludedFromSelect = true
	}
	// Collect first row to determine columns (renderRowSetSource re-reads; for in-memory RowSet ok).
	var cols []*ir.Node
	for sets, err := range rs.Rows {
		if err != nil {
			r.fail(ErrShape, "%v", err)
			return
		}
		for _, a := range sets {
			cols = append(cols, a.Col)
			assignedCols[a.Col.Name()] = true
			if a.Maybe {
				maybeCols[a.Col.Name()] = true
			}
		}
		break
	}
	if len(cols) == 0 {
		r.fail(ErrEmptyValues, "row source has no rows")
		return
	}
	r.w(" (")
	for i, c := range cols {
		if i > 0 {
			r.w(", ")
		}
		r.writeIdent(c.Name())
	}
	r.w(") SELECT ")
	alias := "_excluded"
	if isPG {
		alias = "_deform_u"
	} else if r.db == ir.SQLite {
		alias = "_deform_each"
	}
	for i, c := range cols {
		if i > 0 {
			r.w(", ")
		}
		r.writeIdent(alias)
		r.wb('.')
		r.writeIdent(c.Name())
	}
	r.w(" FROM ")
	r.renderRowSetSource(rs, alias)
	if r.db == ir.SQLite && hasConflict {
		r.w(" WHERE 1 = 1")
	}
	if r.db == ir.MySQL && hasDupKey {
		r.mysqlExcludedFromSelect = true
	}
}

func (r *renderer) renderConflictClauses(s *ir.Stmt, form *ir.Form, target *ir.Rel, assignedCols, maybeCols map[string]bool) {
	for i := 0; i < len(s.Clauses); i++ {
		c := s.Clauses[i]
		if c.Phrase != "ON CONFLICT" {
			continue
		}
		r.checkPhrase(form, "ON CONFLICT")
		if r.err != nil {
			return
		}
		r.w(" ON CONFLICT")
		if len(c.Objs) > 0 && c.Objs[0].Kind == ir.ObjectExclude {
			r.w(" ON CONSTRAINT ")
			r.writeIdent(c.Objs[0].Name)
		} else if len(c.Objs) > 0 || len(c.Nodes) > 0 {
			r.w(" (")
			wrote := 0
			r.bareCols = true
			for _, obj := range c.Objs {
				def := obj.Definition(r.db)
				if def == nil {
					r.fail(ErrDefinition, "conflict target %q has no definition", obj.Name)
					r.bareCols = false
					return
				}
				for _, k := range def.Keys {
					if wrote > 0 {
						r.w(", ")
					}
					r.renderNode(k)
					wrote++
				}
			}
			for _, n := range c.Nodes {
				if wrote > 0 {
					r.w(", ")
				}
				r.renderNode(n)
				wrote++
			}
			r.bareCols = false
			r.wb(')')
		}
		// Optional INDEX WHERE
		for j := i + 1; j < len(s.Clauses); j++ {
			nc := s.Clauses[j]
			if nc.Phrase == "INDEX WHERE" {
				r.w(" WHERE ")
				prevLit := r.inLitCtx
				r.inLitCtx = true // PG/SQLite partial conflict target predicate uses literals (F1)
				for k, cond := range nc.Nodes {
					if k > 0 {
						r.w(" AND ")
					}
					r.renderNode(cond)
				}
				r.inLitCtx = prevLit
			} else if nc.Phrase == "DO NOTHING" {
				r.w(" DO NOTHING")
				i = j
				break
			} else if nc.Phrase == "DO UPDATE" {
				r.w(" DO UPDATE SET ")
				var sets []ir.Assign
				for m := j + 1; m < len(s.Clauses); m++ {
					sc := s.Clauses[m]
					if sc.Phrase == "SET" {
						sets = append(sets, sc.Sets...)
						j = m
					} else {
						break
					}
				}
				if len(sets) == 0 {
					r.fail(ErrEmptyUpdateSet, "DO UPDATE requires at least one assignment")
					return
				}
				if err := r.checkDuplicateSets(sets, target); err != nil {
					r.err = err
					return
				}
				r.scopes = append(r.scopes, &renderScope{targetRel: target, nullable: map[*ir.Rel]bool{}})
				for k, a := range sets {
					if k > 0 {
						r.w(", ")
					}
					if a.How == ir.HowExcluded {
						if !assignedCols[a.Col.Name()] || maybeCols[a.Col.Name()] {
							r.fail(ErrNotVisible, "SetExcluded(%q) requires column %q to be unconditionally assigned in INSERT", a.Col.Name(), a.Col.Name())
							r.scopes = r.scopes[:len(r.scopes)-1]
							return
						}
					}
					r.writeIdent(a.Col.Name())
					r.w(" = ")
					r.renderAssignValue(a)
				}
				// Optional UPDATE WHERE
				if j+1 < len(s.Clauses) && s.Clauses[j+1].Phrase == "UPDATE WHERE" {
					j++
					r.w(" WHERE ")
					for k, cond := range s.Clauses[j].Nodes {
						if k > 0 {
							r.w(" AND ")
						}
						r.renderNode(cond)
					}
				}
				r.scopes = r.scopes[:len(r.scopes)-1]
				i = j
				break
			} else {
				break
			}
		}
	}
}

func (r *renderer) renderUpdate(s *ir.Stmt, form *ir.Form) {
	updClause, ok := firstClause(s, "UPDATE")
	if !ok || len(updClause.Rels) == 0 {
		r.fail(ErrShape, "UPDATE missing target table")
		return
	}
	target := updClause.Rels[0]
	r.checkWritableTarget(target)
	if r.err != nil {
		return
	}
	r.recordTarget(target)

	// Collect non-skipped assignments.
	activeSets := make([]ir.Assign, 0, len(s.Proj.Sets))
	for _, a := range s.Proj.Sets {
		if a.How == ir.HowSkip {
			continue
		}
		activeSets = append(activeSets, a)
	}
	if len(activeSets) == 0 {
		if r.allowEmptySet {
			// Signal no-op (0 statements sent) by emptying SQL? Handled by client checking EmptyUpdateSet+AllowEmptySet.
			r.w("")
			return
		}
		r.fail(ErrEmptyUpdateSet, "UPDATE has no assignments; add Set or AllowEmptySet")
		return
	}
	if err := r.checkDuplicateSets(activeSets, target); err != nil {
		r.err = err
		return
	}

	// Collect FROM / JOIN sources and extra ON conditions (rewrite 6a/6b).
	var extraRels []*ir.Rel
	var extraOn []*ir.Node
	var leftJoinRels []ir.Clause
	for _, c := range s.Clauses {
		switch {
		case c.Phrase == "FROM":
			extraRels = append(extraRels, c.Rels...)
		case c.Phrase == "JOIN":
			extraRels = append(extraRels, c.Rels...)
			extraOn = append(extraOn, c.Nodes...)
		case c.Phrase == "LEFT JOIN":
			if r.db != ir.MySQL {
				r.fail(ErrUnsupportedByDialect, "LEFT JOIN in UPDATE is only supported on MySQL")
				return
			}
			leftJoinRels = append(leftJoinRels, c)
		}
	}

	sc := r.allocScope(false, false)
	sc.targetRel = target
	sc.from = append([]*ir.Rel{target}, extraRels...)
	for _, c := range s.Clauses {
		if c.Phrase == "WITH" {
			sc.with = append(sc.with, c.Rels...)
		}
	}
	for _, lj := range leftJoinRels {
		sc.from = append(sc.from, lj.Rels...)
		for _, rel := range lj.Rels {
			sc.markNullable(rel)
		}
	}
	r.scopes = append(r.scopes, sc)
	defer func() { r.scopes = r.scopes[:len(r.scopes)-1] }()

	// WITH CTEs
	r.renderWithList(sc.with)

	r.w("UPDATE ")
	if hasClause(s, "IGNORE") {
		r.checkPhrase(form, "IGNORE")
		r.w("IGNORE ")
	}
	r.renderRel(target)
	// MySQL rewrite 6b: JOIN / FROM sources sit right after target before SET.
	if r.db == ir.MySQL {
		for _, rel := range extraRels {
			r.w(" JOIN ")
			r.renderRel(rel)
		}
		for _, lj := range leftJoinRels {
			r.w(" LEFT JOIN ")
			r.renderRel(lj.Rels[0])
			if len(lj.Nodes) > 0 {
				r.w(" ON ")
				r.renderNode(lj.Nodes[0])
			}
		}
	}

	r.w(" SET ")
	for i, a := range activeSets {
		if i > 0 {
			r.w(", ")
		}
		if r.db == ir.MySQL && (len(extraRels) > 0 || len(leftJoinRels) > 0) {
			r.writeRelRefName(target)
			r.wb('.')
		}
		r.writeIdent(a.Col.Name())
		r.w(" = ")
		r.renderAssignValue(a)
	}

	// PG/SQLite rewrite 6a: FROM extraRels
	if r.db != ir.MySQL && len(extraRels) > 0 {
		r.w(" FROM ")
		for i, rel := range extraRels {
			if i > 0 {
				r.w(", ")
			}
			r.renderRel(rel)
		}
	}

	// WHERE (combining extraOn and explicit WHERE)
	hasWhere := r.renderWriteWhere(s, extraOn, target)
	if r.err != nil {
		return
	}
	if !hasWhere && !r.allowGlobal {
		r.fail(ErrUnsafeMissingWhere, "UPDATE requires a WHERE clause; add Where or AllowGlobal")
		return
	}
	if len(extraRels) > 0 && !r.allowGlobal && !r.whereReferencesRel(s, extraOn, extraRels) {
		r.fail(ErrUnsafeMissingWhere, "UPDATE source is not joined to the target table in WHERE")
		return
	}
	r.checkRequiredColumns([]*ir.Rel{target})

	if r.db == ir.MySQL {
		r.renderOrderLimitLock(s, form)
	}
	if s.Proj.Kind == ir.ProjFunc || s.Proj.Kind == ir.ProjShape {
		r.checkPhrase(form, "RETURNING")
		r.renderReturning(s, target)
	}
}

func (r *renderer) renderDelete(s *ir.Stmt, form *ir.Form) {
	fromClause, ok := firstClause(s, "FROM")
	if !ok || len(fromClause.Rels) == 0 {
		r.fail(ErrShape, "DELETE missing target table")
		return
	}
	target := fromClause.Rels[0]
	r.checkWritableTarget(target)
	if r.err != nil {
		return
	}
	r.recordTarget(target)

	var extraRels []*ir.Rel
	var extraOn []*ir.Node
	var leftJoinRels []ir.Clause
	for _, c := range s.Clauses {
		switch {
		case c.Phrase == "USING":
			if r.db == ir.SQLite {
				r.fail(ErrUnsupportedByDialect, "DELETE ... USING is not supported on SQLite; use Where(col.In(subquery))")
				return
			}
			extraRels = append(extraRels, c.Rels...)
		case c.Phrase == "JOIN":
			if r.db == ir.SQLite {
				r.fail(ErrUnsupportedByDialect, "DELETE ... JOIN is not supported on SQLite; use Where(col.In(subquery))")
				return
			}
			extraRels = append(extraRels, c.Rels...)
			extraOn = append(extraOn, c.Nodes...)
		case c.Phrase == "LEFT JOIN":
			if r.db != ir.MySQL {
				r.fail(ErrUnsupportedByDialect, "DELETE ... LEFT JOIN is only supported on MySQL")
				return
			}
			leftJoinRels = append(leftJoinRels, c)
		}
	}

	sc := r.allocScope(false, false)
	sc.targetRel = target
	sc.from = append([]*ir.Rel{target}, extraRels...)
	for _, c := range s.Clauses {
		if c.Phrase == "WITH" {
			sc.with = append(sc.with, c.Rels...)
		}
	}
	for _, lj := range leftJoinRels {
		sc.from = append(sc.from, lj.Rels...)
		for _, rel := range lj.Rels {
			sc.markNullable(rel)
		}
	}
	r.scopes = append(r.scopes, sc)
	defer func() { r.scopes = r.scopes[:len(r.scopes)-1] }()

	r.renderWithList(sc.with)

	r.w("DELETE ")
	if hasClause(s, "IGNORE") {
		r.checkPhrase(form, "IGNORE")
		r.w("IGNORE ")
	}
	// Rewrite 6d: MySQL multi-table DELETE requires target reference before FROM.
	if r.db == ir.MySQL && (len(extraRels) > 0 || len(leftJoinRels) > 0) {
		r.writeRelRefName(target)
		r.wb(' ')
	}
	r.w("FROM ")
	r.renderRel(target)
	if r.db == ir.PostgreSQL && len(extraRels) > 0 {
		r.w(" USING ")
		for i, rel := range extraRels {
			if i > 0 {
				r.w(", ")
			}
			r.renderRel(rel)
		}
	} else if r.db == ir.MySQL {
		for _, rel := range extraRels {
			r.w(" JOIN ")
			r.renderRel(rel)
		}
		for _, lj := range leftJoinRels {
			r.w(" LEFT JOIN ")
			r.renderRel(lj.Rels[0])
			if len(lj.Nodes) > 0 {
				r.w(" ON ")
				r.renderNode(lj.Nodes[0])
			}
		}
	}

	hasWhere := r.renderWriteWhere(s, extraOn, target)
	if r.err != nil {
		return
	}
	if !hasWhere && !r.allowGlobal {
		r.fail(ErrUnsafeMissingWhere, "DELETE requires a WHERE clause; add Where or AllowGlobal")
		return
	}
	if len(extraRels) > 0 && !r.allowGlobal && !r.whereReferencesRel(s, extraOn, extraRels) {
		r.fail(ErrUnsafeMissingWhere, "DELETE source is not joined to the target table in WHERE")
		return
	}
	r.checkRequiredColumns([]*ir.Rel{target})

	if r.db == ir.MySQL {
		r.renderOrderLimitLock(s, form)
	}
	if s.Proj.Kind == ir.ProjFunc || s.Proj.Kind == ir.ProjShape {
		r.checkPhrase(form, "RETURNING")
		r.renderReturning(s, target)
	}
}

func (r *renderer) renderWriteWhere(s *ir.Stmt, extraOn []*ir.Node, target *ir.Rel) bool {
	prev := r.inWhere
	r.inWhere = true
	defer func() { r.inWhere = prev }()

	var conds []*ir.Node
	conds = append(conds, extraOn...)
	for _, c := range s.Clauses {
		if c.Phrase == "WHERE" {
			conds = append(conds, c.Nodes...)
		}
	}
	if len(conds) == 0 {
		return false
	}
	wrote := false
	for _, cond := range conds {
		if cond == nil {
			continue
		}
		if nodeIsOpt(cond) {
			r.optCount++
			continue
		}
		// Allow top-level empty IN slice or pg.EqAny empty slice (changes 0 rows, errors.go doc).
		if (cond.Op() == ir.OpIn && cond.NumArgs() == 1) ||
			(r.db == ir.PostgreSQL && cond.Op() == ir.OpInfix && cond.Name() == "= ANY" && cond.Y() != nil && cond.Y().Op() == ir.OpParam && cond.Y().EmptyValue()) {
			if !wrote {
				r.w(" WHERE ")
				wrote = true
			} else {
				r.w(" AND ")
			}
			if cond.Op() == ir.OpIn {
				r.w("1 = 0")
			} else {
				r.w("FALSE")
			}
			continue
		}
		// Allow standalone True() only when AllowGlobal() is set.
		if cond.Op() == ir.OpTrue && len(conds) == 1 && r.allowGlobal {
			if !wrote {
				r.w(" WHERE ")
				wrote = true
			}
			r.w("1 = 1")
			continue
		}
		if nodeIsEmptyCond(cond) {
			r.emptyCondCount++
			continue
		}
		if !wrote {
			r.w(" WHERE ")
			wrote = true
		} else {
			r.w(" AND ")
		}
		if cond.Op() == ir.OpOr {
			r.wb('(')
		}
		r.renderNode(cond)
		if cond.Op() == ir.OpOr {
			r.wb(')')
		}
	}
	if r.optCount > 0 {
		r.fail(ErrOptionalCond, "Opt cannot be used in a write statement; use an if statement")
		return false
	}
	if r.emptyCondCount > 0 {
		r.fail(ErrEmptyCond, "empty condition in a write statement")
		return false
	}
	return wrote
}

func (r *renderer) whereReferencesRel(s *ir.Stmt, extraOn []*ir.Node, extraRels []*ir.Rel) bool {
	if len(extraOn) > 0 {
		return true
	}
	var allNodes []*ir.Node
	for _, c := range s.Clauses {
		if c.Phrase == "WHERE" {
			allNodes = append(allNodes, c.Nodes...)
		}
	}
	for _, target := range extraRels {
		found := false
		for _, n := range allNodes {
			if nodeRefsRel(n, target) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func nodeRefsRel(n *ir.Node, rel *ir.Rel) bool {
	if n == nil || rel == nil {
		return false
	}
	if n.Op() == ir.OpColumn && n.Rel() != nil && (n.Rel().Same(rel) || n.Rel().SameDefinition(rel)) {
		return true
	}
	for i := range n.NumArgs() {
		if nodeRefsRel(n.ArgAt(i), rel) {
			return true
		}
	}
	return false
}

func (r *renderer) renderMerge(s *ir.Stmt, form *ir.Form) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "MERGE is only supported on PostgreSQL")
		return
	}
	into, ok := firstClause(s, "INTO")
	if !ok || len(into.Rels) == 0 {
		r.fail(ErrShape, "MERGE missing target table")
		return
	}
	target := into.Rels[0]
	r.recordTarget(target)
	using, ok := firstClause(s, "USING")
	if !ok || len(using.Rels) == 0 || len(using.Nodes) == 0 {
		r.fail(ErrUnsafeMissingWhere, "MERGE requires USING source ON condition")
		return
	}
	src := using.Rels[0]
	sc := &renderScope{targetRel: target, from: []*ir.Rel{target, src}, nullable: map[*ir.Rel]bool{}}
	for _, c := range s.Clauses {
		if c.Phrase == "WITH" {
			sc.with = append(sc.with, c.Rels...)
		}
	}
	r.scopes = append(r.scopes, sc)
	defer func() { r.scopes = r.scopes[:len(r.scopes)-1] }()

	r.renderWithList(sc.with)

	r.w("MERGE INTO ")
	r.renderRel(target)
	r.w(" USING ")
	r.renderRel(src)
	r.w(" ON ")
	r.renderNode(using.Nodes[0])

	for i := 0; i < len(s.Clauses); i++ {
		c := s.Clauses[i]
		switch c.Phrase {
		case "WHEN MATCHED", "WHEN MATCHED AND", "WHEN NOT MATCHED", "WHEN NOT MATCHED AND", "WHEN NOT MATCHED BY SOURCE", "WHEN NOT MATCHED BY SOURCE AND":
			r.wb(' ')
			r.w(c.Phrase)
			if len(c.Nodes) > 0 {
				r.wb(' ')
				r.renderNode(c.Nodes[0])
			}
			r.w(" THEN ")
			if i+1 < len(s.Clauses) {
				i++
				act := s.Clauses[i]
				switch act.Phrase {
				case "UPDATE SET":
					if err := r.checkDuplicateSets(act.Sets, target); err != nil {
						r.err = err
						return
					}
					r.w("UPDATE SET ")
					for j, a := range act.Sets {
						if j > 0 {
							r.w(", ")
						}
						r.writeIdent(a.Col.Name())
						r.w(" = ")
						r.renderAssignValue(a)
					}
				case "INSERT":
					if err := r.checkDuplicateSets(act.Sets, target); err != nil {
						r.err = err
						return
					}
					r.w("INSERT (")
					for j, a := range act.Sets {
						if j > 0 {
							r.w(", ")
						}
						r.writeIdent(a.Col.Name())
					}
					r.w(") VALUES (")
					for j, a := range act.Sets {
						if j > 0 {
							r.w(", ")
						}
						r.renderAssignValue(a)
					}
					r.wb(')')
				case "INSERT DEFAULT VALUES":
					r.w("INSERT DEFAULT VALUES")
				default:
					r.w(act.Phrase)
				}
			}
		}
	}
	if s.Proj.Kind == ir.ProjFunc || s.Proj.Kind == ir.ProjShape {
		r.renderReturning(s, target)
	}
}

func (r *renderer) renderReturningHeader(s *ir.Stmt) bool {
	if rw, ok := firstClause(s, "RETURNING WITH"); ok {
		if r.db != ir.PostgreSQL {
			r.fail(ErrUnsupportedByDialect, "RETURNING WITH is only supported on PostgreSQL")
			return false
		}
		if !r.checkSince(rw.Since, "RETURNING WITH") {
			return false
		}
		identName := func(n *ir.Node) string {
			if n == nil {
				return ""
			}
			if s := n.Name(); s != "" {
				return s
			}
			if parts, ok := n.Val().([]string); ok && len(parts) > 0 {
				return parts[0]
			}
			return ""
		}
		var oldAlias, newAlias string
		if len(rw.Nodes) > 0 {
			oldAlias = identName(rw.Nodes[0])
		}
		if len(rw.Nodes) > 1 {
			newAlias = identName(rw.Nodes[1])
		}
		if oldAlias == "" && newAlias == "" {
			r.fail(ErrShape, "RETURNING WITH requires OLD or NEW alias")
			return false
		}
		r.returningOldAlias = oldAlias
		r.returningNewAlias = newAlias
		r.w(" RETURNING WITH (")
		if oldAlias != "" {
			r.w("OLD AS ")
			r.writeIdent(oldAlias)
		}
		if oldAlias != "" && newAlias != "" {
			r.w(", ")
		}
		if newAlias != "" {
			r.w("NEW AS ")
			r.writeIdent(newAlias)
		}
		r.w(") ")
		return true
	}
	r.w(" RETURNING ")
	return true
}

func (r *renderer) renderReturning(s *ir.Stmt, target *ir.Rel) {
	if r.db == ir.MySQL {
		r.fail(ErrUnsupportedByDialect, "RETURNING is not supported on MySQL")
		return
	}
	prevReturning := r.inReturning
	prevSQLiteRel := r.sqliteReturningRel
	prevOldAlias := r.returningOldAlias
	prevNewAlias := r.returningNewAlias
	r.inReturning = true
	r.sqliteReturningRel = target
	r.returningOldAlias = ""
	r.returningNewAlias = ""
	defer func() {
		r.inReturning = prevReturning
		r.sqliteReturningRel = prevSQLiteRel
		r.returningOldAlias = prevOldAlias
		r.returningNewAlias = prevNewAlias
	}()
	if s.Proj.Kind == ir.ProjShape {
		if !r.renderReturningHeader(s) {
			return
		}
		wrote := 0
		for _, o := range s.Proj.Outs {
			if o.Node == nil && o.Name == "" {
				continue
			}
			if wrote > 0 {
				r.w(", ")
			}
			wrote++
			if o.Node == nil {
				if target != nil {
					if r.db == ir.SQLite && target.Alias != "" {
						r.writeRelQualName(target)
					} else {
						r.writeRelRefName(target)
					}
					r.wb('.')
				}
				r.writeIdent(o.Name)
				continue
			}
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
		if wrote == 0 {
			r.fail(ErrShape, "ReturningAs shape has no columns")
		}
		return
	}
	p, err := planProjection(s)
	if err != nil {
		r.err = err
		return
	}
	if r.plan == nil {
		r.plan = p
	}
	if !r.renderReturningHeader(s) {
		return
	}
	for i, col := range p.cols {
		if i > 0 {
			r.w(", ")
		}
		r.renderProjExpr(col)
	}
}

func (r *renderer) renderAssignValue(a ir.Assign) {
	switch a.How {
	case ir.HowNull:
		r.w("NULL")
	case ir.HowDefault:
		r.w("DEFAULT")
	case ir.HowExcluded:
		if r.db == ir.MySQL {
			if !r.mysqlWroteExcludedAlias {
				r.w("VALUES(")
				r.writeIdent(a.Col.Name())
				r.wb(')')
			} else {
				r.w("_excluded.")
				r.writeIdent(a.Col.Name())
			}
		} else {
			r.w("excluded.")
			r.writeIdent(a.Col.Name())
		}
	case ir.HowExpr:
		r.renderNode(a.Src)
	default:
		if nodeIsDateCol(a.Col, r.db) && a.Src != nil && a.Src.Op() == ir.OpParam {
			if _, ok := a.Src.Val().(time.Time); ok {
				n := a.Src.Clone()
				n.SetType(ir.DateType)
				r.renderNode(n)
				return
			}
		}
		r.renderNode(a.Src)
	}
}

func (r *renderer) checkDuplicateSets(sets []ir.Assign, target *ir.Rel) error {
	seen := make(map[string]bool, len(sets))
	for _, a := range sets {
		if a.Col == nil {
			return &reason{
				text: fmt.Sprintf("deform: %s: column was not bound by a table or shape", r.dialect.Name()),
				is:   ErrDefinition,
			}
		}
		if a.Col.Rel() != nil && target != nil && !a.Col.Rel().SameDefinition(target) {
			return &reason{
				text: fmt.Sprintf("deform: %s: column %q.%q does not belong to target table %q", r.dialect.Name(), a.Col.Rel().ID.Name, a.Col.Name(), target.ID.Name),
				is:   ErrForeignColumn,
			}
		}
		if seen[a.Col.Name()] {
			return &reason{
				text: fmt.Sprintf("deform: %s: column %q is assigned more than once", r.dialect.Name(), a.Col.Name()),
				is:   ErrDuplicateColumn,
			}
		}
		seen[a.Col.Name()] = true
	}
	return nil
}

func (r *renderer) checkWritableTarget(target *ir.Rel) {
	if target == nil {
		r.fail(ErrDefinition, "relation was not bound by NewTable")
		return
	}
	if target.Err != nil {
		r.err = target.Err
		return
	}
	switch target.ID.Kind {
	case ir.RelDerived, ir.RelRowSource, ir.RelFuncTable, ir.RelMaterializedView:
		r.fail(ErrNotWritable, "relation %q cannot be written", target.ID.Name)
	}
}

// encodeCopyTSV encodes a RowSet into PostgreSQL COPY text format (\t, \n, \N, backslash escaping).
func encodeCopyTSV(rs *ir.RowSet) (cols []string, data []byte, err error) {
	if rs == nil {
		return nil, nil, ErrEmptyValues
	}
	defer rs.Close()
	var buf bytes.Buffer
	rowNum := 0
	for sets, rowErr := range rs.Rows {
		if rowErr != nil {
			return nil, nil, rowErr
		}
		if rowNum == 0 {
			cols = make([]string, len(sets))
			for j, a := range sets {
				if a.How == ir.HowExpr || a.How == ir.HowDefault {
					return nil, nil, &reason{text: "deform: postgresql: COPY FROM accepts plain values only (not SetExpr/SetDefault)", is: ErrShape}
				}
				cols[j] = a.Col.Name()
			}
		} else if len(sets) != len(cols) {
			return nil, nil, &reason{text: fmt.Sprintf("deform: postgresql: COPY row %d has %d columns, expected %d", rowNum+1, len(sets), len(cols)), is: ErrShape}
		}
		for j, a := range sets {
			if j > 0 {
				buf.WriteByte('\t')
			}
			if a.How == ir.HowNull || a.Src == nil || a.Src.Val() == nil {
				buf.WriteString(`\N`)
				continue
			}
			if a.How == ir.HowExpr || a.How == ir.HowDefault {
				return nil, nil, &reason{text: "deform: postgresql: COPY FROM accepts plain values only", is: ErrShape}
			}
			isJSON := (a.Col != nil && a.Col.Kind() == ir.KindJSON) || (a.Src != nil && a.Src.Kind() == ir.KindJSON)
			s, isNull, err := formatCopyText(a.Src.Val(), isJSON)
			if err != nil {
				return nil, nil, err
			}
			if isNull {
				buf.WriteString(`\N`)
				continue
			}
			writeCopyEscaped(&buf, s)
		}
		buf.WriteByte('\n')
		rowNum++
	}
	if rowNum == 0 {
		return nil, nil, ErrEmptyValues
	}
	return cols, buf.Bytes(), nil
}

func formatCopyText(v any, isJSON bool) (string, bool, error) {
	switch x := v.(type) {
	case nil:
		return "", true, nil
	case time.Time:
		return x.UTC().Format("2006-01-02 15:04:05.000000+00"), false, nil
	case []byte:
		if isJSON {
			return string(x), false, nil
		}
		return `\x` + fmt.Sprintf("%x", x), false, nil
	case bool:
		if x {
			return "t", false, nil
		}
		return "f", false, nil
	case RawJSON:
		if len(x) == 0 {
			return "", false, &reason{text: "deform: postgresql: RawJSON has length 0", is: ErrOperandType}
		}
		return string(x), false, nil
	}
	if rec := ir.RegisteredType(reflect.TypeOf(v)); rec != nil && rec.Encode != nil {
		enc, err := rec.Encode(v)
		if err != nil {
			return "", false, err
		}
		if enc == nil {
			return "", true, nil
		}
		return formatCopyText(enc, isJSON)
	}
	if dv, ok := v.(driver.Valuer); ok {
		val, err := dv.Value()
		if err != nil {
			return "", false, err
		}
		if val == nil {
			return "", true, nil
		}
		if isJSON {
			if b, ok := val.([]byte); ok {
				return string(b), false, nil
			}
		}
		return formatCopyText(val, isJSON)
	}
	if isJSON {
		b, err := json.Marshal(v)
		if err != nil {
			return "", false, err
		}
		return string(b), false, nil
	}
	return fmt.Sprint(v), false, nil
}

func writeCopyEscaped(buf *bytes.Buffer, s string) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			buf.WriteString(`\\`)
		case '\t':
			buf.WriteString(`\t`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		default:
			buf.WriteByte(s[i])
		}
	}
}
