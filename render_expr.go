package deform

import (
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/ecospec/go-deform/internal/forms"
	"github.com/ecospec/go-deform/internal/ir"
)

func (r *renderer) renderNode(n *ir.Node) {
	if n == nil || r.err != nil {
		return
	}
	if n.Op() == ir.OpInvalid {
		if err, ok := n.Val().(error); ok && err != nil {
			r.err = err
		} else {
			r.fail(ErrRawArgMismatch, "invalid handle or object used as SQL expression")
		}
		return
	}
	if n.DBs() == 0 {
		r.fail(ErrUnsupportedByDialect, "expression node (op %d) has no database mark", n.Op())
		return
	}
	if n.DBs()&r.db == 0 {
		r.checkDB(n.DBs(), r.nodeLabel(n))
		return
	}
	if n.Since() != 0 && !r.checkSince(n.Since(), r.nodeLabel(n)) {
		return
	}
	if n.Place() != 0 {
		r.places &= n.Place()
	}

	// AD-04: PG $n scoped replay lookup for self-typed expressions in SELECT/GROUP BY/DISTINCT ON/ORDER BY.
	// Placeholder reuse itself happens at the single addParam chokepoint so casts (e.g. COALESCE/Comparison) stay AST-identical.
	if r.db == ir.PostgreSQL && len(r.replayFrames) > 0 && n.Op() != ir.OpSubquery {
		f := r.replayFrames[len(r.replayFrames)-1]
		if f.reused == nil && f.active == nil {
			if _, _, finish := r.tryBeginReplay(n); finish != nil {
				defer finish()
			}
		}
	}

	switch n.Op() {
	case ir.OpColumn:
		r.renderColumn(n)
	case ir.OpParam:
		r.renderParam(n, "")
	case ir.OpLiteral:
		r.writeLiteral(n.Val(), n)
	case ir.OpNull:
		r.w("NULL")
	case ir.OpDefault:
		r.w("DEFAULT")
	case ir.OpIdent:
		r.renderIdentNode(n)
	case ir.OpRaw:
		r.renderRawExpr(n)
	case ir.OpCall:
		r.renderCall(n)
	case ir.OpAlias:
		r.renderNode(n.X())
		r.w(" AS ")
		r.writeIdent(n.Name())
	case ir.OpRelation:
		r.renderRelationNode(n)
	case ir.OpSubquery:
		r.renderSubqueryNode(n)
	case ir.OpQuantified:
		r.renderQuantified(n)
	case ir.OpEq, ir.OpNeq, ir.OpGt, ir.OpGte, ir.OpLt, ir.OpLte:
		r.renderComparison(n)
	case ir.OpBetween, ir.OpNotBetween:
		r.renderBetween(n)
	case ir.OpIn, ir.OpNotIn:
		r.renderIn(n)
	case ir.OpIsNull:
		r.renderNode(n.X())
		r.w(" IS NULL")
	case ir.OpIsNotNull:
		r.renderNode(n.X())
		r.w(" IS NOT NULL")
	case ir.OpIsDistinctFrom, ir.OpIsNotDistinctFrom:
		r.renderDistinctFrom(n)
	case ir.OpLike, ir.OpNotLike, ir.OpILike, ir.OpNotILike:
		r.renderLike(n)
	case ir.OpIsTrue:
		r.renderNode(n.X())
		r.w(" IS TRUE")
	case ir.OpIsNotTrue:
		r.renderNode(n.X())
		r.w(" IS NOT TRUE")
	case ir.OpIsFalse:
		r.renderNode(n.X())
		r.w(" IS FALSE")
	case ir.OpIsNotFalse:
		r.renderNode(n.X())
		r.w(" IS NOT FALSE")
	case ir.OpAnd:
		r.renderBoolGroup(n, " AND ")
	case ir.OpOr:
		if n.NumArgs() == 0 {
			r.fail(ErrEmptyCond, "Or() requires at least one condition")
			return
		}
		r.renderBoolGroup(n, " OR ")
	case ir.OpNot:
		r.w("NOT (")
		r.renderNode(n.X())
		r.wb(')')
	case ir.OpTrue:
		r.w("1 = 1")
	case ir.OpFalse:
		r.w("1 = 0")
	case ir.OpOptional:
		if n.X() == nil {
			return
		}
		r.optCount++
		r.renderNode(n.X())
	case ir.OpExists:
		r.w("EXISTS ")
		r.renderExistsBody(n.X())
	case ir.OpNotExists:
		r.w("NOT EXISTS ")
		r.renderExistsBody(n.X())
	case ir.OpJSONContains:
		r.renderJSONContains(n)
	case ir.OpKeysetAfter:
		r.renderKeysetAfter(n)
	case ir.OpColumnsDiffer:
		r.renderColumnsDiffer(n)
	case ir.OpAdd, ir.OpSub, ir.OpMul, ir.OpDiv, ir.OpIntDiv, ir.OpMod:
		r.renderArith(n)
	case ir.OpCast:
		r.renderCast(n)
	case ir.OpReadAs:
		r.renderNode(n.X())
	case ir.OpCollate:
		r.renderNode(n.X())
		r.w(" COLLATE ")
		r.writeIdent(n.Name())
	case ir.OpByDatabase:
		r.renderByDatabase(n)
	case ir.OpTuple:
		r.renderTuple(n)
	case ir.OpCase:
		r.renderCase(n)
	case ir.OpWhen:
		r.w("WHEN ")
		r.renderNode(n.X())
		r.w(" THEN ")
		r.renderNode(n.Y())
	case ir.OpElse:
		r.w("ELSE ")
		r.renderNode(n.X())
	case ir.OpJSONPath:
		r.renderJSONPath(n)
	case ir.OpJSONSet:
		r.renderJSONSet(n)
	case ir.OpJSONRemove:
		r.renderJSONRemove(n)
	case ir.OpJSONRows:
		r.renderJSONRows(n)
	case ir.OpAggFilter, ir.OpAggDistinct, ir.OpAggOrderBy, ir.OpWithinGroup:
		r.renderAggregate(n)
	case ir.OpIgnoreNulls:
		r.renderNode(n.X())
		r.w(" IGNORE NULLS")
	case ir.OpRespectNulls:
		if r.db == ir.PostgreSQL && !r.checkSince(19, "RESPECT NULLS") {
			return
		}
		r.renderNode(n.X())
		r.w(" RESPECT NULLS")
	case ir.OpOver:
		r.renderOver(n)
	case ir.OpWindowRef:
		r.writeIdent(n.Name())
	case ir.OpWindow:
		r.renderWindowDef(n)
	case ir.OpPartitionBy:
		r.w("PARTITION BY ")
		r.renderArgList(n, ", ")
	case ir.OpOrderBy:
		r.w("ORDER BY ")
		r.renderArgList(n, ", ")
	case ir.OpFrame:
		r.renderFrame(n)
	case ir.OpBound:
		r.renderBound(n)
	case ir.OpAsc, ir.OpDesc, ir.OpNullsFirst, ir.OpNullsLast, ir.OpOrderUsing:
		r.renderOrderExpr(n)
	case ir.OpInfix:
		r.renderInfix(n)
	case ir.OpPrefix:
		r.renderPrefix(n)
	case ir.OpPostfix:
		r.renderPostfix(n)
	case ir.OpSyntax:
		r.renderSyntax(n)
	case ir.OpKeyword:
		if r.db == ir.MySQL && n.Name() == "CURRENT_TIMESTAMP" {
			r.w("CURRENT_TIMESTAMP(6)")
		} else {
			r.w(n.Name())
		}
	default:
		r.fail(ErrUnsupportedByDialect, "unsupported expression op %d", n.Op())
	}
}

func (r *renderer) nodeLabel(n *ir.Node) string {
	if n.Name() != "" {
		return n.Name()
	}
	return fmt.Sprintf("op(%d)", n.Op())
}

func (r *renderer) renderColumn(n *ir.Node) {
	if r.bareCols {
		r.writeIdent(n.Name())
		return
	}
	rel := n.Rel()
	if rel != nil {
		if r.inReturning && r.db == ir.SQLite && r.sqliteReturningRel != nil && rel.Same(r.sqliteReturningRel) && rel.Alias != "" {
			// Rewrite 22m: SQLite RETURNING rejects target alias, emit real table name.
			r.writeRelQualName(rel)
			r.wb('.')
			r.writeIdent(n.Name())
			return
		}
		if rel.ID.Kind == ir.RelExcluded && r.db == ir.MySQL && r.mysqlExcluded != nil {
			if !r.mysqlWroteExcludedAlias {
				r.w("VALUES(")
				r.writeIdent(n.Name())
				r.wb(')')
				return
			}
			r.w("_excluded.")
			r.writeIdent(n.Name())
			return
		}
		if !r.isVisible(rel) {
			r.fail(ErrNotVisible, "column %q.%q is not part of this query", r.relLabel(rel), n.Name())
			return
		}
		r.writeRelRefName(rel)
		r.wb('.')
	}
	r.writeIdent(n.Name())
}

func (r *renderer) renderParam(n *ir.Node, castType string) {
	r.addParam(n.Val(), n, castType)
}

func (r *renderer) renderIdentNode(n *ir.Node) {
	parts, ok := n.Val().([]string)
	if !ok || len(parts) == 0 {
		r.fail(ErrIdentifier, "empty identifier node")
		return
	}
	for i, p := range parts {
		if i > 0 {
			r.wb('.')
		}
		r.writeIdent(p)
	}
}

func (r *renderer) renderRawArg(arg *ir.Node) {
	if arg == nil {
		r.w("NULL")
		return
	}
	if arg.Op() == ir.OpSubquery {
		st, ok := arg.Val().(*ir.Stmt)
		if !ok || st == nil {
			r.fail(ErrShape, "empty statement in raw template")
			return
		}
		r.renderNestedQuery(st, false)
		return
	}
	r.renderNode(arg)
}

func (r *renderer) renderRawExpr(n *ir.Node) {
	tpl := n.Name()
	if err := forms.ValidateRawSyntax(r.db, tpl, false); err != nil {
		r.fail(ErrRawArgMismatch, "%v", err)
		return
	}
	parts := forms.SplitRawPlaceholders(r.db, tpl)
	argc := n.NumArgs()
	if len(parts)-1 != argc {
		r.fail(ErrRawArgMismatch, "raw SQL has %d placeholders but got %d arguments", len(parts)-1, argc)
		return
	}
	for i, part := range parts {
		r.w(part)
		if i < argc {
			r.renderRawArg(n.ArgAt(i))
		}
	}
}

func (r *renderer) renderRelationNode(n *ir.Node) {
	if rel := n.Rel(); rel != nil {
		r.writeRelQualName(rel)
		if rel.Alias != "" {
			r.w(" AS ")
			r.writeIdent(rel.Alias)
		}
		return
	}
	if rs, ok := n.Val().(*ir.RowSet); ok && rs != nil {
		r.renderRowSetSource(rs, "")
		return
	}
	r.fail(ErrDefinition, "empty relation node")
}

func (r *renderer) renderSubqueryNode(n *ir.Node) {
	st, ok := n.Val().(*ir.Stmt)
	if !ok || st == nil {
		r.fail(ErrShape, "empty subquery")
		return
	}
	r.wb('(')
	r.renderNestedQuery(st, false)
	r.wb(')')
}

func (r *renderer) renderNestedQuery(st *ir.Stmt, isLateral bool) {
	if !r.checkNestedClient(st) {
		return
	}
	savedProj := r.currentProj
	savedSetOp := r.setOpLeftCols
	savedPlan := r.plan
	savedInWrite := r.inWrite
	savedAllowGlobal := r.allowGlobal
	savedAllowEmptySet := r.allowEmptySet
	r.currentProj = nil
	r.setOpLeftCols = nil
	r.inWrite = false
	r.allowGlobal = false
	r.allowEmptySet = false
	// Push scope marker for correlation / shadowing checks (AD-06).
	parentScope := (*renderScope)(nil)
	if len(r.scopes) > 0 {
		parentScope = r.scopes[len(r.scopes)-1]
	}
	prevOuter := r.outerRels
	if parentScope != nil {
		r.outerRels = append(r.outerRels, parentScope.from...)
	}
	savedReplay := r.replayFrames
	// AD-04: Do NOT inherit outer PG $n replay frames into nested subqueries.
	r.replayFrames = nil
	savedInSub := r.inWhere
	r.inWhere = false
	savedProjInf := r.projInferred
	r.projInferred = false
	form := r.checkForm(st.Form)
	switch st.Form {
	case "SELECT":
		r.renderSelectInner(st, form, true, isLateral)
	case "UNION", "UNION ALL", "INTERSECT", "INTERSECT ALL", "EXCEPT", "EXCEPT ALL":
		r.renderSetOp(st, form)
	default:
		r.renderStmt(st)
	}
	r.replayFrames = savedReplay
	r.outerRels = prevOuter
	r.currentProj = savedProj
	r.setOpLeftCols = savedSetOp
	r.plan = savedPlan
	r.inWrite = savedInWrite
	r.allowGlobal = savedAllowGlobal
	r.allowEmptySet = savedAllowEmptySet
	r.inWhere = savedInSub
	r.projInferred = savedProjInf
}

func (r *renderer) renderExistsBody(n *ir.Node) {
	if n == nil {
		r.fail(ErrShape, "empty EXISTS subquery")
		return
	}
	if n.Op() == ir.OpSubquery {
		st, ok := n.Val().(*ir.Stmt)
		if !ok || st == nil {
			r.fail(ErrShape, "empty EXISTS subquery")
			return
		}
		// Rewrite 22a: query without projection gets SELECT 1 on all databases.
		if st.Form == "SELECT" && st.Proj.Kind == ir.ProjNone {
			clone := *st
			clone.Proj = ir.Projection{Kind: ir.ProjShape, Outs: []ir.Out{{Node: ir.Literal(1)}}}
			st = &clone
		}
		r.wb('(')
		r.renderNestedQuery(st, false)
		r.wb(')')
		return
	}
	r.wb('(')
	r.renderNode(n)
	r.wb(')')
}

func (r *renderer) renderQuantified(n *ir.Node) {
	r.w(n.Name())
	r.wb(' ')
	r.renderSubqueryNode(n.X())
}

func (r *renderer) renderCall(n *ir.Node) {
	name := n.Name()
	if r.inWhere && n.Flag()&ir.FlagAggregate != 0 {
		r.fail(ErrShape, "aggregate function %s is not allowed in WHERE", name)
		return
	}
	if r.inWhere && n.Flag()&ir.FlagWindow != 0 {
		r.fail(ErrShape, "window function %s is not allowed in WHERE", name)
		return
	}
	if n.Flag()&ir.FlagAggregate != 0 {
		r.aggDepth++
		defer func() { r.aggDepth-- }()
	}
	// Cross-dialect function rewrites (Ch. 6 §2.2 15a..15d)
	switch name {
	case "CHAR_LENGTH":
		if r.db == ir.SQLite {
			name = "LENGTH"
		}
	case "GREATEST":
		if r.db == ir.SQLite {
			name = "max"
		}
	case "LEAST":
		if r.db == ir.SQLite {
			name = "min"
		}
	case "CURRENT_TIMESTAMP":
		if n.NumArgs() == 0 {
			if r.db == ir.MySQL {
				r.w("CURRENT_TIMESTAMP(6)")
			} else {
				r.w("CURRENT_TIMESTAMP")
			}
			return
		}
	case "ADD_INTERVAL":
		r.renderAddInterval(n)
		return
	case "CONCAT":
		if r.db == ir.SQLite && n.NumArgs() == 0 {
			r.fail(ErrOperandType, "CONCAT requires at least one argument")
			return
		}
	case "COUNT":
		if n.NumArgs() == 0 {
			r.w("COUNT(*)")
			return
		}
	case "PI":
		if r.db == ir.MySQL && n.NumArgs() == 0 {
			r.w("(PI() + 0E0)")
			return
		}
	case "SIGN":
		if r.db == ir.PostgreSQL && n.NumArgs() == 1 && nodeIsInt(n.X()) {
			r.w("CAST(SIGN(")
			if n.X().Op() == ir.OpParam {
				if cast := r.polyArgCast(n.X(), n); cast != "" {
					r.renderParam(n.X(), cast)
				} else {
					r.renderNode(n.X())
				}
			} else {
				r.renderNode(n.X())
			}
			r.w(") AS bigint)")
			return
		}
	case "GROUP_CONCAT":
		r.renderMySQLGroupConcat(n, false, nil)
		return
	case "JSON_OBJECTAGG":
		if r.db == ir.PostgreSQL && n.NumArgs() == 2 {
			r.w("JSON_OBJECTAGG(")
			r.renderCallArg(n.ArgAt(0), n, n.Flag()&ir.FlagTypeFromArgs != 0)
			r.w(" VALUE ")
			r.renderCallArg(n.ArgAt(1), n, n.Flag()&ir.FlagTypeFromArgs != 0)
			r.wb(')')
			return
		}
	case "ARRAY":
		if r.db == ir.PostgreSQL {
			hasStrong := false
			for i := range n.NumArgs() {
				if a := n.ArgAt(i); a != nil && a.Op() != ir.OpParam && a.Op() != ir.OpNull {
					hasStrong = true
					break
				}
			}
			r.w("ARRAY[")
			castOne := false
			for i := range n.NumArgs() {
				if i > 0 {
					r.w(", ")
				}
				a := n.ArgAt(i)
				if !hasStrong && !castOne && a != nil && a.Op() == ir.OpParam {
					if cast := r.polyArgCast(a, n); cast != "" {
						castOne = true
						r.renderParam(a, cast)
						continue
					}
				}
				r.renderNode(a)
			}
			r.wb(']')
			return
		}
	}
	// Write function name (schema-qualified identifiers checked if dotted)
	if strings.Contains(name, ".") {
		for i, part := range strings.Split(name, ".") {
			if i > 0 {
				r.wb('.')
			}
			r.w(part)
		}
	} else {
		r.w(name)
	}
	r.wb('(')
	argc := n.NumArgs()
	upperName := strings.ToUpper(name)
	typeFromArgs := n.Flag()&ir.FlagTypeFromArgs != 0 ||
		(upperName == "GREATEST" || upperName == "LEAST" || upperName == "COALESCE" || upperName == "NULLIF") ||
		(r.db == ir.PostgreSQL && (upperName == "GENERATE_SERIES" || upperName == "UNNEST"))
	firstArgPoly := r.db == ir.PostgreSQL && (upperName == "GENERATE_SUBSCRIPTS" ||
		upperName == "CARDINALITY" || upperName == "ARRAY_LENGTH" || upperName == "ARRAY_LOWER" ||
		upperName == "ARRAY_UPPER" || upperName == "ARRAY_DIMS" || upperName == "ARRAY_NDIMS" ||
		upperName == "ARRAY_TO_STRING" || upperName == "TRIM_ARRAY")
	for i := range argc {
		if i > 0 {
			r.w(", ")
		}
		r.renderCallArg(n.ArgAt(i), n, typeFromArgs || (firstArgPoly && i == 0))
	}
	r.wb(')')
}

func (r *renderer) renderCallArg(arg, parent *ir.Node, castBare bool) {
	if castBare && arg != nil && arg.Op() == ir.OpParam {
		if cast := r.polyArgCast(arg, parent); cast != "" {
			r.renderParam(arg, cast)
			return
		}
	}
	r.renderNode(arg)
}

func (r *renderer) polyArgCast(arg, parent *ir.Node) string {
	v := arg.Val()
	if v == nil {
		return ""
	}
	if nodeIsDecimal(arg) {
		if r.db == ir.PostgreSQL {
			return "numeric"
		}
		if r.db == ir.MySQL {
			if s, ok := v.(string); ok && !mysqlDecimalFits(s) {
				r.fail(ErrOperandType, "decimal %q overflows MySQL DECIMAL(65,30)", s)
			}
			return "DECIMAL(65,30)"
		}
		if r.db == ir.SQLite {
			if s, ok := v.(string); ok && !isDecimalText(s) {
				r.fail(ErrOperandType, "value %q is not a decimal number", s)
			}
			return "NUMERIC"
		}
	}
	if r.db == ir.PostgreSQL {
		return r.castTypeForGoValue(v, arg)
	}
	if r.db == ir.MySQL && strings.EqualFold(parent.Name(), "COALESCE") {
		if isIntVal(v) {
			return "SIGNED"
		}
		if isUnsignedInt(v) {
			return "UNSIGNED"
		}
	}
	if r.db == ir.SQLite && strings.EqualFold(parent.Name(), "NULLIF") {
		if s, ok := v.(string); ok && isDecimalText(s) {
			return "NUMERIC"
		}
	}
	return ""
}

func isIntVal(v any) bool {
	switch v.(type) {
	case int, int8, int16, int32, int64:
		return true
	}
	return false
}

func (r *renderer) renderAddInterval(n *ir.Node) {
	if n.NumArgs() < 3 {
		r.fail(ErrShape, "AddInterval requires timestamp, amount, and unit")
		return
	}
	base, amount, unitNode := n.ArgAt(0), n.ArgAt(1), n.ArgAt(2)
	var rawUnit string
	if unitNode != nil && unitNode.Op() == ir.OpKeyword {
		rawUnit = unitNode.Name()
	} else if unitNode != nil {
		rawUnit = fmt.Sprint(unitNode.Val())
	}
	unit := strings.ToUpper(strings.TrimSpace(rawUnit))
	switch unit {
	case "SECOND", "MINUTE", "HOUR", "DAY":
	default:
		r.fail(ErrShape, "AddInterval unsupported unit %q", rawUnit)
		return
	}
	isDateDay := unit == "DAY" && nodeIsDateCol(base, r.db)
	switch r.db {
	case ir.PostgreSQL:
		r.wb('(')
		r.renderNode(base)
		r.w(" + (")
		r.renderNode(amount)
		r.w(" * INTERVAL '1 ")
		r.w(unit)
		r.w("'))")
	case ir.MySQL:
		r.wb('(')
		r.renderNode(base)
		r.w(" + INTERVAL ")
		r.renderNode(amount)
		r.wb(' ')
		r.w(unit)
		r.wb(')')
	case ir.SQLite:
		fn := "datetime"
		if isDateDay {
			fn = "date"
		}
		r.w(fn)
		r.wb('(')
		r.renderNode(base)
		r.w(", ")
		r.renderNode(amount)
		r.w(" || ' ")
		r.w(strings.ToLower(unit))
		r.w("s')")
	}
}

func (r *renderer) renderComparison(n *ir.Node) {
	x, y := n.X(), n.Y()
	if x == nil || y == nil {
		r.fail(ErrShape, "comparison missing operand")
		return
	}
	if x.Op() == ir.OpColumn && r.inWhere {
		r.checkColumnRequired(x.Rel(), x.Name())
	}
	// Check date column time comparison (truncates to YYYY-MM-DD unless sqlite.WithPreserveTimeArg).
	if r.db == ir.SQLite && r.dialect.Types != nil {
		if rec := r.dialect.Types[reflect.TypeFor[time.Time]()]; rec != nil && rec.Encode == nil && y.Op() == ir.OpLiteral {
			if _, ok := y.Val().(time.Time); ok {
				r.fail(ErrOperandType, "time literal cannot be compared with sqlite.WithPreserveTimeArg(); bind as parameter instead")
				return
			}
		}
	}
	op := ""
	switch n.Op() {
	case ir.OpEq:
		op = "="
	case ir.OpNeq:
		op = "<>"
	case ir.OpGt:
		op = ">"
	case ir.OpGte:
		op = ">="
	case ir.OpLt:
		op = "<"
	case ir.OpLte:
		op = "<="
	}
	// Determine bare parameter CASTs (Ch. 6 #10a/#10b/#10c & Row #43 regression fix!).
	xCast, yCast := "", ""
	if r.db == ir.PostgreSQL {
		if nodeIsInt(x) && y.Op() == ir.OpParam && (nodeIsFloat(y) || nodeIsDecimal(y)) {
			// Regression fix (#43): int_col op float64/decimal must CAST param so pgx doesn't truncate 7.9 -> 7!
			yCast = r.castTypeForGoValue(y.Val(), y)
		} else if nodeIsInt(y) && x.Op() == ir.OpParam && (nodeIsFloat(x) || nodeIsDecimal(x)) {
			xCast = r.castTypeForGoValue(x.Val(), x)
		} else if x.Op() == ir.OpParam && y.Op() == ir.OpParam {
			xCast = r.castTypeForGoValue(x.Val(), x)
			yCast = r.castTypeForGoValue(y.Val(), y)
		}
	}
	if r.db == ir.MySQL {
		if x.Op() == ir.OpParam && y.Op() == ir.OpParam {
			xCast = r.castTypeForGoValue(x.Val(), x)
			yCast = r.castTypeForGoValue(y.Val(), y)
		}
		if nodeIsInt(x) && y.Op() == ir.OpParam && nodeIsDecimal(y) {
			if s, ok := y.Val().(string); ok && !mysqlDecimalFits(s) {
				r.fail(ErrOperandType, "decimal %q overflows MySQL DECIMAL(65,30)", s)
				return
			}
			yCast = "DECIMAL(65,30)"
		}
	}
	if r.db == ir.SQLite {
		// #45: HAVING SUM(x) > '500.00' or derived col < '20.00' needs CAST(? AS NUMERIC) for decimal params.
		if y.Op() == ir.OpParam && nodeIsDecimal(y) && (r.inHaving || (x.Op() == ir.OpColumn && x.Rel() != nil && x.Rel().ID.Kind == ir.RelDerived) || x.Op() == ir.OpCall) {
			if s, ok := y.Val().(string); ok && !isDecimalText(s) {
				r.fail(ErrOperandType, "value %q is not a decimal number", s)
				return
			}
			yCast = "NUMERIC"
		}
	}
	// Check date column formatting for time.Time param on y (or x).
	if nodeIsDateCol(x, r.db) && y.Op() == ir.OpParam {
		if _, ok := y.Val().(time.Time); ok {
			y = y.Clone()
			y.SetType(ir.DateType)
		}
	}
	if nodeIsDateCol(y, r.db) && x.Op() == ir.OpParam {
		if _, ok := x.Val().(time.Time); ok {
			x = x.Clone()
			x.SetType(ir.DateType)
		}
	}
	// Check enum literal/value against declared Labels.
	r.checkEnumValue(x, y)
	r.checkEnumValue(y, x)

	r.renderOperand(x, xCast)
	r.wb(' ')
	r.w(op)
	r.wb(' ')
	r.renderOperand(y, yCast)
}

func (r *renderer) checkEnumValue(col, val *ir.Node) {
	if col == nil || val == nil || col.Type() == nil || len(col.Type().Labels) == 0 {
		return
	}
	if val.Op() != ir.OpParam && val.Op() != ir.OpLiteral {
		return
	}
	rv := reflect.ValueOf(val.Val())
	if !rv.IsValid() || rv.Kind() != reflect.String {
		return
	}
	s := rv.String()
	for _, l := range col.Type().Labels {
		if l == s {
			return
		}
	}
	r.fail(ErrOperandType, "value %q is not a declared enum label for %s", s, col.Name())
}

func (r *renderer) renderOperand(n *ir.Node, castType string) {
	if n == nil {
		return
	}
	if n.Op() == ir.OpParam && castType != "" {
		r.renderParam(n, castType)
		return
	}
	if n.Op() == ir.OpAdd || n.Op() == ir.OpSub || n.Op() == ir.OpMul || n.Op() == ir.OpDiv || n.Op() == ir.OpMod || n.Op() == ir.OpInfix {
		r.wb('(')
		r.renderNode(n)
		r.wb(')')
		return
	}
	r.renderNode(n)
}

func (r *renderer) renderBetween(n *ir.Node) {
	x := n.ArgAt(0)
	lo := n.ArgAt(1)
	hi := n.ArgAt(2)
	if x != nil && x.Op() == ir.OpColumn && r.inWhere {
		r.checkColumnRequired(x.Rel(), x.Name())
	}
	r.renderNode(x)
	if n.Op() == ir.OpNotBetween {
		r.w(" NOT BETWEEN ")
	} else {
		r.w(" BETWEEN ")
	}
	loCast, hiCast := "", ""
	if r.db == ir.MySQL && nodeIsDecimal(lo) {
		loCast = "DECIMAL(65,30)"
	}
	if r.db == ir.MySQL && nodeIsDecimal(hi) {
		hiCast = "DECIMAL(65,30)"
	}
	r.renderOperand(lo, loCast)
	r.w(" AND ")
	r.renderOperand(hi, hiCast)
}

func (r *renderer) renderIn(n *ir.Node) {
	x := n.ArgAt(0)
	argc := n.NumArgs()
	if x != nil && r.inWhere {
		if x.Op() == ir.OpColumn {
			r.checkColumnRequired(x.Rel(), x.Name())
		} else if x.Op() == ir.OpTuple {
			for j := range x.NumArgs() {
				if c := x.ArgAt(j); c != nil && c.Op() == ir.OpColumn {
					r.checkColumnRequired(c.Rel(), c.Name())
				}
			}
		}
	}
	// Empty slice IN / NOT IN (rewrite 22b: 1 = 0 / 1 = 1 on all databases)
	if argc == 1 {
		if n.Op() == ir.OpIn {
			r.w("1 = 0")
		} else {
			r.w("1 = 1")
		}
		return
	}
	isTuple := x != nil && x.Op() == ir.OpTuple
	// Check MySQL TIME col IN ([]time.Time) -> ErrOperandType (D5-20)
	if r.db == ir.MySQL && nodeIsMySQLTimeCol(x) {
		for i := 1; i < argc; i++ {
			a := n.ArgAt(i)
			if a != nil && a.Op() == ir.OpParam {
				if _, ok := a.Val().(time.Time); ok {
					r.fail(ErrOperandType, "TIME column %q cannot be compared with time.Time in IN on MySQL; use string values like \"10:00:00\"", x.Name())
					return
				}
			}
		}
	}
	r.renderNode(x)
	if n.Op() == ir.OpNotIn {
		r.w(" NOT IN (")
	} else {
		r.w(" IN (")
	}
	if argc == 2 && n.ArgAt(1).Op() == ir.OpSubquery {
		st, _ := n.ArgAt(1).Val().(*ir.Stmt)
		r.renderNestedQuery(st, false)
	} else {
		if isTuple && r.db == ir.SQLite {
			r.w("VALUES ")
		}
		for i := 1; i < argc; i++ {
			if i > 1 {
				r.w(", ")
			}
			a := n.ArgAt(i)
			if isTuple && a != nil && a.Op() == ir.OpTuple {
				r.wb('(')
				for j := range a.NumArgs() {
					if j > 0 {
						r.w(", ")
					}
					aj := a.ArgAt(j)
					var xj *ir.Node
					if j < x.NumArgs() {
						xj = x.ArgAt(j)
					}
					if r.db == ir.MySQL && nodeIsMySQLTimeCol(xj) && aj != nil && aj.Op() == ir.OpParam {
						if _, ok := aj.Val().(time.Time); ok {
							r.fail(ErrOperandType, "TIME column %q cannot be compared with time.Time in IN on MySQL; use string values like \"10:00:00\"", xj.Name())
							return
						}
					}
					cast := ""
					if r.db == ir.MySQL && nodeIsDecimal(aj) {
						cast = "DECIMAL(65,30)"
					}
					if r.db == ir.PostgreSQL && nodeIsInt(xj) && aj != nil && aj.Op() == ir.OpParam && (nodeIsFloat(aj) || nodeIsDecimal(aj)) {
						cast = r.castTypeForGoValue(aj.Val(), aj)
					}
					r.renderOperand(aj, cast)
				}
				r.wb(')')
				continue
			}
			cast := ""
			if r.db == ir.MySQL && nodeIsDecimal(a) {
				cast = "DECIMAL(65,30)"
			}
			if r.db == ir.PostgreSQL && nodeIsInt(x) && a.Op() == ir.OpParam && (nodeIsFloat(a) || nodeIsDecimal(a)) {
				cast = r.castTypeForGoValue(a.Val(), a)
			}
			r.renderOperand(a, cast)
		}
	}
	r.wb(')')
}

func (r *renderer) renderDistinctFrom(n *ir.Node) {
	if r.db == ir.MySQL {
		if n.Op() == ir.OpIsDistinctFrom {
			r.w("NOT (")
		} else {
			r.wb('(')
		}
		r.renderNode(n.X())
		r.w(" <=> ")
		r.renderNode(n.Y())
		r.wb(')')
		return
	}
	r.renderNode(n.X())
	if n.Op() == ir.OpIsDistinctFrom {
		r.w(" IS DISTINCT FROM ")
	} else {
		r.w(" IS NOT DISTINCT FROM ")
	}
	r.renderNode(n.Y())
}

func (r *renderer) renderLike(n *ir.Node) {
	isILike := n.Op() == ir.OpILike || n.Op() == ir.OpNotILike
	if isILike && r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "ILIKE is only supported on PostgreSQL; use LOWER(...) LIKE LOWER(...) or collation")
		return
	}
	r.renderNode(n.X())
	switch n.Op() {
	case ir.OpLike:
		r.w(" LIKE ")
	case ir.OpNotLike:
		r.w(" NOT LIKE ")
	case ir.OpILike:
		r.w(" ILIKE ")
	case ir.OpNotILike:
		r.w(" NOT ILIKE ")
	}
	r.renderNode(n.Y())
	if esc := n.ArgAt(2); esc != nil {
		r.w(" ESCAPE ")
		r.renderNode(esc)
	}
}

func (r *renderer) renderBoolGroup(n *ir.Node, sep string) {
	argc := n.NumArgs()
	if argc == 0 {
		if n.Op() == ir.OpAnd {
			r.w("1 = 1")
		} else {
			r.fail(ErrEmptyCond, "Or() requires at least one condition")
		}
		return
	}
	wrote := 0
	for i := range argc {
		a := n.ArgAt(i)
		if a == nil || (a.Op() == ir.OpOptional && a.X() == nil) {
			continue
		}
		if wrote > 0 {
			r.w(sep)
		}
		needsParen := (n.Op() == ir.OpAnd && a.Op() == ir.OpOr)
		if needsParen {
			r.wb('(')
		}
		r.renderNode(a)
		if needsParen {
			r.wb(')')
		}
		wrote++
	}
	if wrote == 0 {
		if n.Op() == ir.OpAnd {
			r.w("1 = 1")
		}
	}
}

func (r *renderer) renderJSONContains(n *ir.Node) {
	if r.db == ir.SQLite {
		r.fail(ErrUnsupportedByDialect, "JSON Contains is not supported on SQLite")
		return
	}
	doc, val := n.X(), n.Y()
	if doc != nil && doc.Op() == ir.OpColumn && r.inWhere {
		r.checkColumnRequired(doc.Rel(), doc.Name())
	}
	if val != nil && val.Op() != ir.OpParam && val.Op() != ir.OpLiteral {
		r.fail(ErrOperandType, "Contains expects a Go value (not a column or path expression)")
		return
	}
	if val != nil && val.Op() == ir.OpParam {
		if _, isRaw := val.Val().(RawJSON); isRaw && len(val.Val().(RawJSON)) == 0 {
			r.fail(ErrOperandType, "RawJSON has length 0")
			return
		}
		if _, err := jsonValueMarshal(val.Val()); err != nil {
			r.fail(ErrOperandType, "Contains value cannot be encoded as JSON: %v", err)
			return
		}
	}
	if r.db == ir.PostgreSQL {
		r.renderNode(doc)
		r.w(" @> ")
		r.renderJSONValueParam(val)
		return
	}
	r.w("JSON_CONTAINS(")
	r.renderNode(doc)
	r.w(", ")
	r.renderJSONValueParam(val)
	r.wb(')')
}

func (r *renderer) renderJSONValueParam(n *ir.Node) {
	if n == nil {
		r.w("NULL")
		return
	}
	if n.Op() == ir.OpParam {
		var encoded any
		if _, isLate := n.Val().(ir.Late); isLate {
			encoded = n.Val()
		} else {
			doc, err := jsonValueMarshal(n.Val())
			if err != nil {
				r.fail(ErrOperandType, "JSON value cannot be encoded: %v", err)
				return
			}
			encoded = string(doc)
		}
		switch r.db {
		case ir.PostgreSQL:
			r.addParam(encoded, n, "jsonb")
		case ir.MySQL:
			r.addParam(encoded, n, "JSON")
		case ir.SQLite:
			r.w("json(")
			r.addParam(encoded, n, "")
			r.wb(')')
		}
		return
	}
	r.renderNode(n)
}

func (r *renderer) renderKeysetAfter(n *ir.Node) {
	// Args: orders... followed by the base64url-encoded JSON cursor string (cond.go:Keyset.After).
	argc := n.NumArgs()
	if argc < 2 {
		r.fail(ErrBadCursor, "keyset cursor missing ordering or cursor value")
		return
	}
	ordCount := argc - 1
	curNode := n.ArgAt(ordCount)
	cursorStr, ok := curNode.Val().(string)
	if !ok {
		r.fail(ErrBadCursor, "keyset cursor must be a string")
		return
	}
	if cursorStr == "" {
		r.w("1 = 1")
		return
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursorStr)
	if err != nil {
		r.fail(ErrBadCursor, "invalid keyset cursor encoding: %v", err)
		return
	}
	var rawElems []jsontext.Value
	if err := json.Unmarshal(raw, &rawElems); err != nil {
		r.fail(ErrBadCursor, "invalid keyset cursor JSON: %v", err)
		return
	}
	if len(rawElems) != ordCount {
		r.fail(ErrBadCursor, "keyset cursor has %d values, ordering has %d", len(rawElems), ordCount)
		return
	}

	cols := make([]*ir.Node, ordCount)
	descs := make([]bool, ordCount)
	nullsLast := make([]bool, ordCount)
	nullable := make([]bool, ordCount)
	vals := make([]any, ordCount)
	allAsc, allDesc, allNonNull := true, true, true
	for i := range ordCount {
		ord := n.ArgAt(i)
		desc := false
		explicitNulls := ""
		inner := ord
		for inner != nil {
			switch inner.Op() {
			case ir.OpAsc:
				inner = inner.X()
			case ir.OpDesc:
				desc = true
				inner = inner.X()
			case ir.OpNullsFirst:
				explicitNulls = "FIRST"
				inner = inner.X()
			case ir.OpNullsLast:
				explicitNulls = "LAST"
				inner = inner.X()
			default:
				goto gotCol
			}
		}
	gotCol:
		cols[i] = inner
		descs[i] = desc
		if desc {
			allAsc = false
		} else {
			allDesc = false
		}
		switch explicitNulls {
		case "LAST":
			nullsLast[i] = true
		case "FIRST":
			nullsLast[i] = false
		default:
			if r.db == ir.PostgreSQL {
				nullsLast[i] = !desc
			} else {
				nullsLast[i] = desc
			}
		}
		var v any
		if rawElems[i].Kind() != 'n' {
			switch {
			case nodeIsInt(inner):
				var iv int64
				if err := json.Unmarshal(rawElems[i], &iv); err == nil {
					v = iv
				} else {
					var uv uint64
					if err := json.Unmarshal(rawElems[i], &uv); err == nil {
						v = uv
					} else {
						r.fail(ErrBadCursor, "invalid integer cursor element %d: %v", i, err)
						return
					}
				}
			case inner != nil && inner.Kind() == ir.KindTime:
				var tm time.Time
				if err := json.Unmarshal(rawElems[i], &tm); err == nil {
					v = tm
				} else if err := json.Unmarshal(rawElems[i], &v); err != nil {
					r.fail(ErrBadCursor, "invalid time cursor element %d: %v", i, err)
					return
				}
			case inner != nil && inner.Kind() == ir.KindBytes:
				var b []byte
				if err := json.Unmarshal(rawElems[i], &b); err != nil {
					r.fail(ErrBadCursor, "invalid bytes cursor element %d: %v", i, err)
					return
				}
				v = b
			case inner != nil && inner.Kind() == ir.KindBool:
				var bv bool
				if err := json.Unmarshal(rawElems[i], &bv); err != nil {
					r.fail(ErrBadCursor, "invalid bool cursor element %d: %v", i, err)
					return
				}
				v = bv
			default:
				if err := json.Unmarshal(rawElems[i], &v); err != nil {
					r.fail(ErrBadCursor, "invalid cursor element %d: %v", i, err)
					return
				}
			}
		}
		colNullable := inner == nil || inner.Null() != ir.NullNever || (inner.Rel() != nil && r.isNullableInScope(inner.Rel())) || v == nil
		nullable[i] = colNullable
		if colNullable {
			allNonNull = false
		}
		vals[i] = v
	}

	if (r.db == ir.PostgreSQL || r.db == ir.SQLite) && allNonNull && (allAsc || allDesc) {
		r.wb('(')
		for i := range ordCount {
			if i > 0 {
				r.w(", ")
			}
			r.renderNode(cols[i])
		}
		if allAsc {
			r.w(") > (")
		} else {
			r.w(") < (")
		}
		for i := range ordCount {
			if i > 0 {
				r.w(", ")
			}
			r.addParam(vals[i], cols[i], "")
		}
		r.wb(')')
		return
	}

	// Expanded disjunction respecting ASC/DESC and NULLS FIRST/LAST per column.
	r.wb('(')
	written := 0
	for i := range ordCount {
		// If cursor value is NULL and NULLs sort LAST, nothing comes strictly after NULL for term i.
		if vals[i] == nil && nullsLast[i] {
			continue
		}
		if written > 0 {
			r.w(" OR ")
		}
		written++
		r.wb('(')
		for j := range i {
			if vals[j] == nil {
				r.renderNode(cols[j])
				r.w(" IS NULL")
			} else {
				r.renderNode(cols[j])
				r.w(" = ")
				r.addParam(vals[j], cols[j], "")
			}
			r.w(" AND ")
		}
		switch {
		case vals[i] == nil:
			// nullsLast[i] == false (NULLS FIRST): every non-NULL row comes after NULL.
			r.renderNode(cols[i])
			r.w(" IS NOT NULL")
		case nullable[i] && nullsLast[i]:
			// Non-NULL cursor with NULLS LAST: values strictly after vals[i] OR NULL.
			r.wb('(')
			r.renderNode(cols[i])
			if descs[i] {
				r.w(" < ")
			} else {
				r.w(" > ")
			}
			r.addParam(vals[i], cols[i], "")
			r.w(" OR ")
			r.renderNode(cols[i])
			r.w(" IS NULL)")
		default:
			r.renderNode(cols[i])
			if descs[i] {
				r.w(" < ")
			} else {
				r.w(" > ")
			}
			r.addParam(vals[i], cols[i], "")
		}
		r.wb(')')
	}
	if written == 0 {
		r.w("1 = 0")
	}
	r.wb(')')
}

func (r *renderer) renderColumnsDiffer(n *ir.Node) {
	a, b := n.X(), n.Y()
	if r.db == ir.MySQL {
		r.w("NOT (")
		r.renderNode(a)
		r.w(" <=> ")
		r.renderNode(b)
		r.wb(')')
		return
	}
	r.renderNode(a)
	r.w(" IS DISTINCT FROM ")
	r.renderNode(b)
}

func (r *renderer) renderArith(n *ir.Node) {
	x, y := n.X(), n.Y()
	if n.Op() == ir.OpIntDiv {
		switch r.db {
		case ir.PostgreSQL:
			if nodeIsFloat(x) || nodeIsFloat(y) {
				r.fail(ErrOperandType, "IntDiv on PostgreSQL requires integer operands")
				return
			}
			r.w("div(")
			r.renderNode(x)
			r.w(", ")
			r.renderNode(y)
			r.wb(')')
		case ir.MySQL:
			r.wb('(')
			r.renderNode(x)
			r.w(" DIV ")
			r.renderNode(y)
			r.wb(')')
		case ir.SQLite:
			if nodeIsDecimal(x) || nodeIsDecimal(y) || nodeIsFloat(x) || nodeIsFloat(y) {
				r.fail(ErrAmbiguousResult, "IntDiv on SQLite with decimal or float operands is ambiguous")
				return
			}
			r.w("CAST((")
			r.renderNode(x)
			r.w(" / ")
			r.renderNode(y)
			r.w(") AS INTEGER)")
		}
		return
	}
	op := ""
	switch n.Op() {
	case ir.OpAdd:
		op = "+"
	case ir.OpSub:
		op = "-"
	case ir.OpMul:
		op = "*"
	case ir.OpDiv:
		op = "/"
	case ir.OpMod:
		op = "%"
	}
	r.wb('(')
	// Rewrite 15g: SQLite decimal Div casts left operand to REAL.
	if n.Op() == ir.OpDiv && r.db == ir.SQLite && nodeIsDecimal(x) {
		r.w("CAST(")
		r.renderNode(x)
		r.w(" AS REAL)")
	} else if r.db == ir.MySQL && x.Op() == ir.OpParam && isIntVal(x.Val()) {
		r.renderParam(x, "SIGNED")
	} else {
		r.renderNode(x)
	}
	r.wb(' ')
	r.w(op)
	r.wb(' ')
	if r.db == ir.MySQL && y.Op() == ir.OpParam && isIntVal(y.Val()) {
		r.renderParam(y, "SIGNED")
	} else {
		r.renderNode(y)
	}
	r.wb(')')
}

func (r *renderer) renderCast(n *ir.Node) {
	t := n.Type()
	castName := r.castTargetName(t)
	if castName == "" {
		r.fail(ErrUnsupportedByDialect, "cannot determine %s CAST type", r.dialect.Name())
		return
	}
	r.w("CAST(")
	r.renderNode(n.X())
	r.w(" AS ")
	r.w(castName)
	r.wb(')')
}

func (r *renderer) castTargetName(t *ir.TypeRecord) string {
	if t == nil {
		return ""
	}
	idx := 0
	if r.db == ir.MySQL {
		idx = 1
	} else if r.db == ir.SQLite {
		idx = 2
	}
	if t.Casts[idx] != "" {
		return t.Casts[idx]
	}
	nm := t.Names[idx]
	if nm != "" {
		if r.db == ir.SQLite && strings.EqualFold(nm, "numeric") {
			return "REAL"
		}
		return stripTypeLen(nm, r.db)
	}
	if t.Go == nil {
		return ""
	}
	switch t.Go.Kind() {
	case reflect.String:
		if r.db == ir.MySQL {
			return "CHAR"
		}
		if r.db == ir.PostgreSQL {
			return "text"
		}
		return "TEXT"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if r.db == ir.MySQL {
			return "SIGNED"
		}
		if r.db == ir.PostgreSQL {
			return "bigint"
		}
		return "INTEGER"
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if r.db == ir.MySQL {
			return "UNSIGNED"
		}
		if r.db == ir.PostgreSQL {
			return "numeric"
		}
		return "INTEGER"
	case reflect.Float32, reflect.Float64:
		if r.db == ir.MySQL {
			return "DOUBLE"
		}
		if r.db == ir.PostgreSQL {
			return "double precision"
		}
		return "REAL"
	case reflect.Bool:
		if r.db == ir.PostgreSQL {
			return "boolean"
		}
		if r.db == ir.MySQL {
			return "SIGNED"
		}
		return "INTEGER"
	}
	return ""
}

func (r *renderer) renderByDatabase(n *ir.Node) {
	argc := n.NumArgs()
	for i := range argc {
		b := n.ArgAt(i)
		if b != nil && b.DBs()&r.db != 0 {
			r.renderNode(b)
			return
		}
	}
	r.fail(ErrUnsupportedByDialect, "ByDatabase has no branch for %s", r.dialect.Name())
}

func (r *renderer) renderTuple(n *ir.Node) {
	r.wb('(')
	r.renderArgList(n, ", ")
	r.wb(')')
}

func (r *renderer) renderCase(n *ir.Node) {
	r.w("CASE")
	argc := n.NumArgs()
	// When all THEN/ELSE branches are bare parameters on PostgreSQL, cast the first non-null
	// parameter branch so PostgreSQL resolves the CASE type instead of defaulting to text.
	castFirstParam := r.db == ir.PostgreSQL && !caseHasStrongBranch(n)
	for i := range argc {
		a := n.ArgAt(i)
		if a == nil {
			continue
		}
		r.wb(' ')
		if a.Op() == ir.OpWhen {
			r.w("WHEN ")
			r.renderNode(a.X())
			r.w(" THEN ")
			if castFirstParam && a.Y() != nil && a.Y().Op() == ir.OpParam {
				if cast := r.pgBareParamCast(a.Y()); cast != "" {
					r.renderParam(a.Y(), cast)
					castFirstParam = false
					continue
				}
			}
			r.renderNode(a.Y())
		} else if a.Op() == ir.OpElse {
			r.w("ELSE ")
			if castFirstParam && a.X() != nil && a.X().Op() == ir.OpParam {
				if cast := r.pgBareParamCast(a.X()); cast != "" {
					r.renderParam(a.X(), cast)
					castFirstParam = false
					continue
				}
			}
			r.renderNode(a.X())
		} else {
			r.renderNode(a)
		}
	}
	r.w(" END")
}

func isSimpleJSONKey(k string) bool {
	if len(k) == 0 {
		return false
	}
	for i := 0; i < len(k); i++ {
		c := k[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if i == 0 {
			if !isAlpha {
				return false
			}
		} else if !isAlpha && !isDigit {
			return false
		}
	}
	return true
}

func escapeJSONPathKey(k string) string {
	if isSimpleJSONKey(k) {
		return "." + k
	}
	var sb strings.Builder
	sb.Grow(len(k) + 4)
	sb.WriteString(`."`)
	for i := 0; i < len(k); i++ {
		switch k[i] {
		case '\\':
			sb.WriteString(`\\`)
		case '"':
			sb.WriteString(`\"`)
		case '\n':
			sb.WriteString(`\n`)
		case '\r':
			sb.WriteString(`\r`)
		case '\t':
			sb.WriteString(`\t`)
		default:
			sb.WriteByte(k[i])
		}
	}
	sb.WriteByte('"')
	return sb.String()
}

func (r *renderer) extractJSONPathSegs(pathNode *ir.Node) (segs []*ir.Node, rawPath string, ok bool) {
	if pathNode == nil || pathNode.Op() != ir.OpJSONPath {
		r.fail(ErrShape, "expected JSONPath expression")
		return nil, "", false
	}
	argc := pathNode.NumArgs()
	if argc < 2 {
		r.fail(ErrShape, "JSON path requires at least one segment")
		return nil, "", false
	}
	if argc == 2 {
		first := pathNode.ArgAt(1)
		if first != nil && first.Op() == ir.OpJSONKey && first.X() == nil && first.Flag()&ir.FlagLiteral != 0 && strings.HasPrefix(first.Name(), "$") {
			if first.Name() == "$" {
				r.fail(ErrShape, "JSON path requires at least one segment beyond root $")
				return nil, "", false
			}
			return nil, first.Name(), true
		}
	}
	segs = make([]*ir.Node, 0, argc-1)
	for i := 1; i < argc; i++ {
		seg := pathNode.ArgAt(i)
		if seg == nil {
			r.fail(ErrShape, "nil JSON path segment")
			return nil, "", false
		}
		switch seg.Op() {
		case ir.OpJSONKey, ir.OpJSONAtLast:
		case ir.OpJSONAt:
			idx, ok := jsonAtIndex(seg)
			if !ok {
				r.fail(ErrShape, "invalid JSON array index segment")
				return nil, "", false
			}
			if idx < 0 {
				r.fail(ErrOperandType, "JSON array index %d cannot be negative; use deform.AtLast()", idx)
				return nil, "", false
			}
		default:
			r.fail(ErrShape, "unknown JSON path segment op %d", seg.Op())
			return nil, "", false
		}
		segs = append(segs, seg)
	}
	return segs, "", true
}

func jsonAtIndex(seg *ir.Node) (int, bool) {
	if seg == nil || seg.Op() != ir.OpJSONAt {
		return 0, false
	}
	if x := seg.X(); x != nil {
		if i, ok := x.Val().(int); ok {
			return i, true
		}
	}
	if i, ok := seg.Val().(int); ok {
		return i, true
	}
	return 0, false
}

func (r *renderer) renderSQLJSONPathExpr(segs []*ir.Node, rawPath string, forSQLite bool) {
	if rawPath != "" {
		r.writeStringLit(rawPath)
		return
	}
	hasDyn := false
	for _, seg := range segs {
		if seg.Op() == ir.OpJSONKey && seg.X() != nil {
			hasDyn = true
			break
		}
	}
	if !hasDyn {
		var sb strings.Builder
		sb.WriteByte('$')
		for _, seg := range segs {
			switch seg.Op() {
			case ir.OpJSONKey:
				sb.WriteString(escapeJSONPathKey(seg.Name()))
			case ir.OpJSONAt:
				idx, _ := jsonAtIndex(seg)
				sb.WriteByte('[')
				sb.WriteString(strconv.Itoa(idx))
				sb.WriteByte(']')
			case ir.OpJSONAtLast:
				if forSQLite {
					sb.WriteString("[#-1]")
				} else {
					sb.WriteString("[last]")
				}
			}
		}
		r.writeStringLit(sb.String())
		return
	}
	// Dynamic KeyExpr path concatenation with quote/backslash escaping.
	if forSQLite {
		r.w("('$'")
		for _, seg := range segs {
			r.w(" || ")
			switch seg.Op() {
			case ir.OpJSONKey:
				if seg.X() != nil {
					r.w(`'."' || replace(replace(`)
					r.renderNode(seg.X())
					r.w(`, '\', '\\'), '"', '\"') || '"'`)
				} else {
					r.writeStringLit(escapeJSONPathKey(seg.Name()))
				}
			case ir.OpJSONAt:
				idx, _ := jsonAtIndex(seg)
				r.writeStringLit("[" + strconv.Itoa(idx) + "]")
			case ir.OpJSONAtLast:
				r.writeStringLit("[#-1]")
			}
		}
		r.wb(')')
		return
	}
	r.w("CONCAT('$'")
	for _, seg := range segs {
		r.w(", ")
		switch seg.Op() {
		case ir.OpJSONKey:
			if seg.X() != nil {
				r.w(`'."', REPLACE(REPLACE(`)
				r.renderNode(seg.X())
				r.writeStringLit(`\`)
				r.w(", ")
				r.writeStringLit(`\\`)
				r.w("), ")
				r.writeStringLit(`"`)
				r.w(", ")
				r.writeStringLit(`\"`)
				r.w(`), '"'`)
			} else {
				r.writeStringLit(escapeJSONPathKey(seg.Name()))
			}
		case ir.OpJSONAt:
			idx, _ := jsonAtIndex(seg)
			r.writeStringLit("[" + strconv.Itoa(idx) + "]")
		case ir.OpJSONAtLast:
			r.writeStringLit("[last]")
		}
	}
	r.wb(')')
}

func (r *renderer) renderPGJSONPathArray(segs []*ir.Node, rawPath string) bool {
	if rawPath != "" {
		// Parse simple $.a.b / $.a[0].b raw path into PG text[] elements; reject JSONPath filter expressions.
		if strings.ContainsAny(rawPath, "?*@()") {
			r.fail(ErrUnsupportedByDialect, "PostgreSQL JSONSet/JSONRemove requires segment paths (Path(\"a\", \"b\") or PathOf), not filter jsonpath %q", rawPath)
			return false
		}
		trimmed := strings.TrimPrefix(strings.TrimPrefix(rawPath, "$"), ".")
		if trimmed == "" {
			r.fail(ErrShape, "JSON path requires at least one segment")
			return false
		}
		var parts []string
		cur := strings.Builder{}
		for i := 0; i < len(trimmed); i++ {
			switch trimmed[i] {
			case '.':
				if cur.Len() > 0 {
					parts = append(parts, cur.String())
					cur.Reset()
				}
			case '[':
				if cur.Len() > 0 {
					parts = append(parts, cur.String())
					cur.Reset()
				}
				end := strings.IndexByte(trimmed[i:], ']')
				if end < 0 {
					r.fail(ErrShape, "unclosed '[' in JSON path %q", rawPath)
					return false
				}
				idxTok := trimmed[i+1 : i+end]
				if idxTok == "last" || idxTok == "#-1" {
					idxTok = "-1"
				}
				parts = append(parts, idxTok)
				i += end
			default:
				cur.WriteByte(trimmed[i])
			}
		}
		if cur.Len() > 0 {
			parts = append(parts, cur.String())
		}
		if len(parts) == 0 {
			r.fail(ErrShape, "JSON path requires at least one segment")
			return false
		}
		r.w("ARRAY[")
		for i, p := range parts {
			if i > 0 {
				r.w(", ")
			}
			r.writeStringLit(p)
		}
		r.w("]::text[]")
		return true
	}
	r.w("ARRAY[")
	for i, seg := range segs {
		if i > 0 {
			r.w(", ")
		}
		switch seg.Op() {
		case ir.OpJSONKey:
			if seg.X() != nil {
				r.renderNode(seg.X())
			} else {
				r.writeStringLit(seg.Name())
			}
		case ir.OpJSONAt:
			idx, _ := jsonAtIndex(seg)
			r.writeStringLit(strconv.Itoa(idx))
		case ir.OpJSONAtLast:
			r.writeStringLit("-1")
		}
	}
	r.w("]::text[]")
	return true
}

func (r *renderer) renderJSONPath(n *ir.Node) {
	doc := n.ArgAt(0)
	segs, rawPath, ok := r.extractJSONPathSegs(n)
	if !ok {
		return
	}
	// D5-3: SQLite $-prefixed Path[time.Time] fails in ToSQL with ErrOperandType.
	if r.db == ir.SQLite && rawPath != "" && n.Type() != nil && n.Type().Go == reflect.TypeFor[time.Time]() {
		r.fail(ErrOperandType, "SQLite JSON path %q cannot decode directly as time.Time; use Path[string]", rawPath)
		return
	}
	if r.db == ir.PostgreSQL {
		needCast := n.Kind() != ir.KindJSON && n.Kind() != ir.KindText
		castName := ""
		if needCast {
			castName = r.castTargetName(n.Type())
		}
		if castName != "" {
			r.w("CAST(")
		}
		if rawPath != "" {
			if n.Kind() == ir.KindJSON {
				r.w("jsonb_path_query_first(")
				r.renderNode(doc)
				r.w(", ")
				r.writeStringLit(rawPath)
				r.w("::jsonpath)")
			} else {
				r.w("(jsonb_path_query_first(")
				r.renderNode(doc)
				r.w(", ")
				r.writeStringLit(rawPath)
				r.w("::jsonpath) #>> '{}'::text[])")
			}
		} else {
			r.wb('(')
			r.renderNode(doc)
			for i, seg := range segs {
				if i == len(segs)-1 && n.Kind() != ir.KindJSON {
					r.w(" ->> ")
				} else {
					r.w(" -> ")
				}
				switch seg.Op() {
				case ir.OpJSONAt:
					idx, _ := jsonAtIndex(seg)
					r.w(strconv.Itoa(idx))
				case ir.OpJSONAtLast:
					r.w("-1")
				case ir.OpJSONKey:
					if seg.X() != nil {
						r.renderNode(seg.X())
					} else {
						r.writeStringLit(seg.Name())
					}
				}
			}
			r.wb(')')
		}
		if castName != "" {
			r.w(" AS ")
			r.w(castName)
			r.wb(')')
		}
		return
	}
	if r.db == ir.MySQL {
		if n.Kind() == ir.KindJSON {
			r.w("JSON_EXTRACT(")
			r.renderNode(doc)
			r.w(", ")
			r.renderSQLJSONPathExpr(segs, rawPath, false)
			r.wb(')')
			return
		}
		r.w("JSON_VALUE(")
		r.renderNode(doc)
		r.w(", ")
		r.renderSQLJSONPathExpr(segs, rawPath, false)
		if retType := r.mysqlJSONReturning(n); retType != "" {
			r.w(" RETURNING ")
			r.w(retType)
		}
		r.w(" ERROR ON ERROR)")
		return
	}
	// SQLite
	r.w("json_extract(")
	r.renderNode(doc)
	r.w(", ")
	r.renderSQLJSONPathExpr(segs, rawPath, true)
	r.wb(')')
}

func (r *renderer) mysqlJSONReturning(n *ir.Node) string {
	switch n.Kind() {
	case ir.KindNumber:
		if nodeIsFloat(n) {
			return "DOUBLE"
		}
		if nodeIsDecimal(n) {
			return "DECIMAL(65,30)"
		}
		return "SIGNED"
	case ir.KindBool:
		return "UNSIGNED"
	case ir.KindText:
		return "CHAR"
	}
	return ""
}

func (r *renderer) renderJSONSetValue(val, pathNode *ir.Node) {
	if val == nil {
		r.w("NULL")
		return
	}
	if val.Op() == ir.OpParam {
		r.renderJSONValueParam(val)
		return
	}
	valKind := val.Kind()
	if valKind == 0 && pathNode != nil {
		valKind = pathNode.Kind()
	}
	switch r.db {
	case ir.PostgreSQL:
		if valKind == ir.KindJSON {
			r.w("CAST(")
			r.renderNode(val)
			r.w(" AS jsonb)")
		} else {
			r.w("to_jsonb(")
			r.renderNode(val)
			r.wb(')')
		}
	case ir.MySQL:
		switch valKind {
		case ir.KindBool:
			r.w("IF(")
			r.renderNode(val)
			r.w(", CAST('true' AS JSON), CAST('false' AS JSON))")
		case ir.KindJSON:
			r.w("CAST(")
			r.renderNode(val)
			r.w(" AS JSON)")
		default:
			r.renderNode(val)
		}
	case ir.SQLite:
		switch valKind {
		case ir.KindBool:
			r.w("(CASE WHEN ")
			r.renderNode(val)
			r.w(" THEN json('true') ELSE json('false') END)")
		case ir.KindJSON:
			r.w("json(")
			r.renderNode(val)
			r.wb(')')
		default:
			r.renderNode(val)
		}
	}
}

func (r *renderer) renderJSONSet(n *ir.Node) {
	if n.NumArgs() < 3 {
		r.fail(ErrShape, "JSONSet requires document, path, and value")
		return
	}
	doc := n.ArgAt(0)
	pathNode := n.ArgAt(1)
	val := n.ArgAt(2)
	segs, rawPath, ok := r.extractJSONPathSegs(pathNode)
	if !ok {
		return
	}
	switch r.db {
	case ir.PostgreSQL:
		r.w("jsonb_set(")
		r.renderNode(doc)
		r.w(", ")
		if !r.renderPGJSONPathArray(segs, rawPath) {
			return
		}
		r.w(", ")
		r.renderJSONSetValue(val, pathNode)
		r.w(", true)")
	case ir.MySQL:
		r.w("JSON_SET(")
		r.renderNode(doc)
		r.w(", ")
		r.renderSQLJSONPathExpr(segs, rawPath, false)
		r.w(", ")
		r.renderJSONSetValue(val, pathNode)
		r.wb(')')
	case ir.SQLite:
		r.w("json_set(")
		r.renderNode(doc)
		r.w(", ")
		r.renderSQLJSONPathExpr(segs, rawPath, true)
		r.w(", ")
		r.renderJSONSetValue(val, pathNode)
		r.wb(')')
	}
}

func (r *renderer) renderJSONRemove(n *ir.Node) {
	argc := n.NumArgs()
	if argc < 2 {
		r.fail(ErrShape, "JSONRemove requires at least one path")
		return
	}
	doc := n.ArgAt(0)
	type parsedPath struct {
		segs []*ir.Node
		raw  string
	}
	paths := make([]parsedPath, 0, argc-1)
	for i := 1; i < argc; i++ {
		segs, rawPath, ok := r.extractJSONPathSegs(n.ArgAt(i))
		if !ok {
			return
		}
		paths = append(paths, parsedPath{segs: segs, raw: rawPath})
	}
	switch r.db {
	case ir.PostgreSQL:
		for range paths {
			r.wb('(')
		}
		r.renderNode(doc)
		for _, p := range paths {
			r.w(" #- ")
			if !r.renderPGJSONPathArray(p.segs, p.raw) {
				return
			}
			r.wb(')')
		}
	case ir.MySQL:
		r.w("JSON_REMOVE(")
		r.renderNode(doc)
		for _, p := range paths {
			r.w(", ")
			r.renderSQLJSONPathExpr(p.segs, p.raw, false)
		}
		r.wb(')')
	case ir.SQLite:
		r.w("json_remove(")
		r.renderNode(doc)
		for _, p := range paths {
			r.w(", ")
			r.renderSQLJSONPathExpr(p.segs, p.raw, true)
		}
		r.wb(')')
	}
}

func (r *renderer) renderJSONRows(n *ir.Node) {
	st, ok := n.X().Val().(*ir.Stmt)
	if !ok || st == nil {
		r.fail(ErrShape, "JSONRows requires a SELECT query")
		return
	}
	if r.db == ir.MySQL && hasClause(st, "ORDER BY") {
		r.fail(ErrUnsupportedByDialect, "JSONRows cannot contain ORDER BY on MySQL; sort the slice in Go")
		return
	}
	// Plan sub-query projection to discover selected expressions.
	subPlan, err := planProjection(st)
	if err != nil {
		r.err = err
		return
	}
	if r.db == ir.MySQL {
		for _, col := range subPlan.cols {
			if nodeIsMySQLTimeCol(col) {
				r.fail(ErrUnsupportedByDialect, "JSONRows cannot include a TIME column or expression on MySQL")
				return
			}
			if col.Type() != nil && col.Type().Go == reflect.TypeFor[string]() && nodeIsDateCol(col, r.db) {
				r.fail(ErrUnsupportedByDialect, "JSONRows cannot read a date/time column as string on MySQL")
				return
			}
		}
	}
	needsWrap := hasClause(st, "GROUP BY") || hasClause(st, "HAVING") || hasClause(st, "LIMIT") || hasClause(st, "OFFSET") || hasClause(st, "DISTINCT") || strings.Contains(string(st.Form), "UNION") || strings.Contains(string(st.Form), "INTERSECT") || strings.Contains(string(st.Form), "EXCEPT")

	r.jsonRowsDepth++
	defer func() { r.jsonRowsDepth-- }()

	switch r.db {
	case ir.PostgreSQL:
		r.w("(SELECT COALESCE(JSONB_AGG(JSONB_BUILD_ARRAY(")
	case ir.MySQL:
		r.w("(SELECT COALESCE(JSON_ARRAYAGG(JSON_ARRAY(")
	case ir.SQLite:
		r.w("(SELECT COALESCE(json_group_array(json_array(")
	}
	if needsWrap {
		for i := range subPlan.cols {
			if i > 0 {
				r.w(", ")
			}
			r.w("_deform_rows.")
			r.writeIdent(fmt.Sprintf("_c%d", i))
		}
		r.w(")), ")
		r.writeEmptyJSONArray()
		r.w(") FROM (")
		// Render inner statement with aliased columns _c0, _c1, ...
		r.renderSubqueryForJSONRows(st, subPlan)
		r.w(") AS _deform_rows)")
		return
	}
	// Direct aggregation over inner SELECT FROM/JOIN/WHERE
	savedScopes := r.scopes
	parentFrom := []*ir.Rel{}
	if len(savedScopes) > 0 {
		parentFrom = append(parentFrom, savedScopes[len(savedScopes)-1].from...)
	}
	sc := &renderScope{nullable: map[*ir.Rel]bool{}, isSubquery: true, outerRefs: parentFrom}
	r.collectScopeFrom(st, sc)
	r.scopes = append(r.scopes, sc)
	for i, col := range subPlan.cols {
		if i > 0 {
			r.w(", ")
		}
		r.renderNode(col)
	}
	r.w(")), ")
	r.writeEmptyJSONArray()
	r.wb(')')
	r.renderSelectBodyClauses(st, sc, false)
	r.scopes = savedScopes
	r.wb(')')
}

func (r *renderer) writeEmptyJSONArray() {
	switch r.db {
	case ir.PostgreSQL:
		r.w("'[]'::jsonb")
	case ir.MySQL:
		r.w("JSON_ARRAY()")
	case ir.SQLite:
		r.w("json_array()")
	}
}

func (r *renderer) renderSubqueryForJSONRows(st *ir.Stmt, subPlan *selectPlan) {
	sc := &renderScope{nullable: map[*ir.Rel]bool{}, isSubquery: true}
	r.collectScopeFrom(st, sc)
	r.scopes = append(r.scopes, sc)
	defer func() { r.scopes = r.scopes[:len(r.scopes)-1] }()
	r.w("SELECT ")
	for i, col := range subPlan.cols {
		if i > 0 {
			r.w(", ")
		}
		r.renderNode(col)
		r.w(" AS ")
		r.writeIdent(fmt.Sprintf("_c%d", i))
	}
	r.renderSelectBodyClauses(st, sc, true)
}

func (r *renderer) renderAggregate(n *ir.Node) {
	if r.inWhere {
		r.fail(ErrShape, "aggregate function is not allowed in WHERE")
		return
	}
	var distinct bool
	var orders []*ir.Node
	var withinOrders []*ir.Node
	var filters []*ir.Node

	cur := n
	for cur != nil {
		switch cur.Op() {
		case ir.OpAggDistinct:
			distinct = true
			cur = cur.X()
		case ir.OpAggOrderBy:
			if cur.NumArgs() > 1 {
				var collected []*ir.Node
				for i := 1; i < cur.NumArgs(); i++ {
					a := cur.ArgAt(i)
					if a == nil {
						continue
					}
					if a.Op() == ir.OpOrderBy {
						for j := range a.NumArgs() {
							collected = append(collected, a.ArgAt(j))
						}
					} else {
						collected = append(collected, a)
					}
				}
				orders = append(collected, orders...)
			}
			cur = cur.X()
		case ir.OpWithinGroup:
			if cur.NumArgs() > 1 {
				var collected []*ir.Node
				for i := 1; i < cur.NumArgs(); i++ {
					a := cur.ArgAt(i)
					if a == nil {
						continue
					}
					if a.Op() == ir.OpOrderBy {
						for j := range a.NumArgs() {
							collected = append(collected, a.ArgAt(j))
						}
					} else {
						collected = append(collected, a)
					}
				}
				withinOrders = append(collected, withinOrders...)
			}
			cur = cur.X()
		case ir.OpAggFilter:
			if cur.Y() != nil {
				filters = append([]*ir.Node{cur.Y()}, filters...)
			}
			cur = cur.X()
		default:
			goto unwrapped
		}
	}
unwrapped:
	if cur == nil {
		r.fail(ErrShape, "aggregate modifier has nil aggregate target")
		return
	}
	if cur.DBs() != 0 && !r.checkDB(cur.DBs(), cur.Name()) {
		return
	}
	if cur.Since() != 0 && !r.checkSince(cur.Since(), cur.Name()) {
		return
	}
	if len(withinOrders) > 0 && r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "WITHIN GROUP is only supported on PostgreSQL")
		return
	}

	var filter *ir.Node
	if len(filters) == 1 {
		filter = filters[0]
	} else if len(filters) > 1 {
		filter = ir.NewNode(ir.OpAnd, ir.NullIfAnyArg, filters...)
	}

	// MySQL GROUP_CONCAT supports DISTINCT and ORDER BY ... SEPARATOR ... natively.
	if r.db == ir.MySQL && strings.EqualFold(cur.Name(), "GROUP_CONCAT") {
		if filter != nil {
			r.fail(ErrUnsupportedByDialect, "Filter is not supported on GROUP_CONCAT on MySQL")
			return
		}
		var orderNode *ir.Node
		if len(orders) > 0 {
			orderNode = ir.NewNode(ir.OpOrderBy, ir.NullNever, orders...)
		}
		r.renderMySQLGroupConcat(cur, distinct, orderNode)
		return
	}

	if len(orders) > 0 && r.db == ir.MySQL {
		r.fail(ErrUnsupportedByDialect, "aggregate ORDER BY is only supported on GROUP_CONCAT on MySQL")
		return
	}

	fnName := cur.Name()
	upper := strings.ToUpper(fnName)
	if distinct && cur.NumArgs() == 0 {
		r.fail(ErrShape, "%s(DISTINCT) requires at least one argument", fnName)
		return
	}

	// MySQL lacks FILTER (WHERE ...): rewrite COUNT/SUM/AVG/MIN/MAX to CASE WHEN inside the aggregate.
	if filter != nil && r.db == ir.MySQL {
		switch upper {
		case "COUNT", "SUM", "AVG", "MIN", "MAX":
			r.aggDepth++
			defer func() { r.aggDepth-- }()
			r.w(upper)
			r.wb('(')
			if distinct {
				r.w("DISTINCT ")
			}
			r.w("CASE WHEN ")
			r.renderNode(filter)
			r.w(" THEN ")
			if upper == "COUNT" && cur.NumArgs() == 0 {
				r.wb('1')
			} else {
				r.renderNode(cur.X())
			}
			r.w(" END)")
			return
		default:
			r.fail(ErrUnsupportedByDialect, "Filter is not supported for aggregate %s on MySQL", fnName)
			return
		}
	}

	// Render base aggregate call with optional DISTINCT and ORDER BY inside parens.
	if !distinct && len(orders) == 0 {
		r.renderNode(cur)
	} else {
		r.aggDepth++
		r.w(fnName)
		r.wb('(')
		if distinct {
			r.w("DISTINCT ")
		}
		argc := cur.NumArgs()
		castBare := cur.Flag()&ir.FlagTypeFromArgs != 0
		if upper == "COUNT" && argc == 0 {
			r.wb('*')
		} else {
			for i := range argc {
				if i > 0 {
					r.w(", ")
				}
				r.renderCallArg(cur.ArgAt(i), cur, castBare)
			}
		}
		if len(orders) > 0 {
			r.w(" ORDER BY ")
			for i, o := range orders {
				if i > 0 {
					r.w(", ")
				}
				r.renderNode(o)
			}
		}
		r.wb(')')
		r.aggDepth--
	}

	if len(withinOrders) > 0 {
		r.w(" WITHIN GROUP (ORDER BY ")
		for i, o := range withinOrders {
			if i > 0 {
				r.w(", ")
			}
			r.renderNode(o)
		}
		r.wb(')')
	}
	if filter != nil {
		r.w(" FILTER (WHERE ")
		r.renderNode(filter)
		r.wb(')')
	}
}

func (r *renderer) renderMySQLGroupConcat(n *ir.Node, distinct bool, orderNode *ir.Node) {
	var exprs []*ir.Node
	var seps []*ir.Node
	argc := n.NumArgs()
	for i := 0; i < argc; i++ {
		a := n.ArgAt(i)
		if a == nil {
			continue
		}
		if a.Op() == ir.OpOrderBy {
			orderNode = a
			continue
		}
		if a.Op() == ir.OpKeyword && a.Name() == "SEPARATOR" {
			if i+1 < argc {
				seps = append(seps, n.ArgAt(i+1))
				i++
			}
			continue
		}
		exprs = append(exprs, a)
	}
	if len(seps) > 1 {
		r.fail(ErrShape, "my.GroupConcat accepts at most one separator")
		return
	}
	r.w("GROUP_CONCAT(")
	if distinct {
		r.w("DISTINCT ")
	}
	for i, e := range exprs {
		if i > 0 {
			r.w(", ")
		}
		r.renderNode(e)
	}
	if orderNode != nil {
		r.w(" ORDER BY ")
		r.renderArgList(orderNode, ", ")
	}
	if len(seps) == 1 {
		r.w(" SEPARATOR ")
		prevLit := r.inLitCtx
		r.inLitCtx = true
		r.renderNode(seps[0])
		r.inLitCtx = prevLit
	}
	r.wb(')')
}

func (r *renderer) renderOver(n *ir.Node) {
	if r.inWhere {
		r.fail(ErrShape, "window function is not allowed in WHERE")
		return
	}
	r.renderNode(n.X())
	r.w(" OVER ")
	win := n.Y()
	if win == nil {
		r.w("()")
		return
	}
	if win.Op() == ir.OpWindowRef {
		r.writeIdent(win.Name())
		return
	}
	r.renderWindowDef(win)
}

func (r *renderer) renderWindowDef(n *ir.Node) {
	r.wb('(')
	argc := n.NumArgs()
	wrote := false
	for i := range argc {
		a := n.ArgAt(i)
		if a == nil {
			continue
		}
		if wrote {
			r.wb(' ')
		}
		r.renderNode(a)
		wrote = true
	}
	r.wb(')')
}

func (r *renderer) renderFrame(n *ir.Node) {
	mode := strings.ToUpper(n.Name())
	if r.db == ir.MySQL && (strings.HasPrefix(mode, "GROUPS") || strings.Contains(mode, "EXCLUDE")) {
		r.fail(ErrUnsupportedByDialect, "window frame %s is not supported on MySQL", mode)
		return
	}
	r.w(mode)
	if n.X() != nil && n.Y() != nil {
		r.w(" BETWEEN ")
		r.renderNode(n.X())
		r.w(" AND ")
		r.renderNode(n.Y())
	} else if n.X() != nil {
		r.wb(' ')
		r.renderNode(n.X())
	}
}

func (r *renderer) renderBound(n *ir.Node) {
	if n.X() != nil {
		r.renderNode(n.X())
		r.wb(' ')
	}
	r.w(n.Name())
}

func (r *renderer) renderOrderExpr(n *ir.Node) {
	if n == nil {
		return
	}
	inner := n.X()
	dir := "ASC"
	nulls := ""
	usingOp := ""
	for inner != nil {
		switch inner.Op() {
		case ir.OpAsc:
			dir = "ASC"
			inner = inner.X()
		case ir.OpDesc:
			dir = "DESC"
			inner = inner.X()
		case ir.OpNullsFirst:
			nulls = "FIRST"
			inner = inner.X()
		case ir.OpNullsLast:
			nulls = "LAST"
			inner = inner.X()
		case ir.OpOrderUsing:
			if r.db != ir.PostgreSQL {
				r.fail(ErrUnsupportedByDialect, "ORDER BY ... USING is only supported on PostgreSQL")
				return
			}
			usingOp = inner.Name()
			inner = inner.X()
		default:
			goto done
		}
	}
done:
	if n.Op() == ir.OpDesc {
		dir = "DESC"
	} else if n.Op() == ir.OpAsc {
		dir = "ASC"
	} else if n.Op() == ir.OpNullsFirst {
		nulls = "FIRST"
	} else if n.Op() == ir.OpNullsLast {
		nulls = "LAST"
	} else if n.Op() == ir.OpOrderUsing {
		if r.db != ir.PostgreSQL {
			r.fail(ErrUnsupportedByDialect, "ORDER BY ... USING is only supported on PostgreSQL")
			return
		}
		usingOp = n.Name()
	}

	// MySQL NullsFirst / NullsLast rewrite (#4): only emit IS NULL key when non-default.
	if r.db == ir.MySQL && nulls != "" {
		needsKey := (dir == "ASC" && nulls == "LAST") || (dir == "DESC" && nulls == "FIRST")
		if needsKey {
			if r.inDistinct {
				r.fail(ErrShape, "NULLS %s cannot be combined with DISTINCT on MySQL; wrap query with As and order outside", nulls)
				return
			}
			r.wb('(')
			r.renderOrderTarget(inner)
			if nulls == "LAST" {
				r.w(" IS NULL) ASC, ")
			} else {
				r.w(" IS NOT NULL) ASC, ")
			}
		}
		nulls = ""
	}
	r.renderOrderTarget(inner)
	if usingOp != "" {
		r.w(" USING ")
		r.w(usingOp)
	} else {
		r.wb(' ')
		r.w(dir)
	}
	if nulls != "" {
		r.w(" NULLS ")
		r.w(nulls)
	}
}

func (r *renderer) renderOrderTarget(n *ir.Node) {
	if n == nil {
		return
	}
	// Rewrite 8b: after set operations, match by expression against first branch's outputs.
	if r.inSetOpOrder && len(r.setOpLeftCols) > 0 {
		foundIdx := -1
		for i, out := range r.setOpLeftCols {
			if out.Node != nil && (out.Node == n || sameReplayNode(out.Node, n)) {
				foundIdx = i
				break
			}
		}
		if foundIdx < 0 {
			r.fail(ErrNotVisible, "ORDER BY expression is not in the first branch of the set operation")
			return
		}
		out := r.setOpLeftCols[foundIdx]
		dup := false
		for i, other := range r.setOpLeftCols {
			if i != foundIdx && strings.EqualFold(other.Name, out.Name) {
				dup = true
				break
			}
		}
		if out.Name == "" || dup {
			r.w(strconv.Itoa(foundIdx + 1))
			return
		}
		r.writeIdent(out.Name)
		return
	}
	// Rewrite 8a: aliased projection referenced in ORDER BY writes alias directly.
	if n.Op() == ir.OpAlias {
		r.writeIdent(n.Name())
		return
	}
	for _, p := range r.currentProj {
		if p != nil && p.Op() == ir.OpAlias && (p.X() == n || sameReplayNode(p.X(), n)) {
			r.writeIdent(p.Name())
			return
		}
	}
	r.renderNode(n)
}

func isGoIntVal(v any) bool {
	switch v.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return true
	}
	return false
}

func isGoStringSliceVal(v any) bool {
	_, ok := v.([]string)
	return ok
}

func (r *renderer) renderInfix(n *ir.Node) {
	op := n.Name()
	if r.db == ir.MySQL {
		switch strings.TrimSpace(op) {
		case "", "#", "--", "/*", "*/", ";", "||":
			r.fail(ErrOperandType, "operator %q is disallowed on MySQL", op)
			return
		}
	}
	rhs := n.Y()
	quantAny := r.db == ir.PostgreSQL && strings.HasSuffix(op, " ANY")
	quantAll := r.db == ir.PostgreSQL && strings.HasSuffix(op, " ALL")
	if (quantAny || quantAll) && rhs != nil && rhs.Op() == ir.OpParam && rhs.EmptyValue() {
		if x := n.X(); x != nil && x.Op() == ir.OpColumn && r.inWhere {
			r.checkColumnRequired(x.Rel(), x.Name())
		}
		if quantAny {
			r.w("FALSE")
		} else {
			r.w("TRUE")
		}
		return
	}
	r.wb('(')
	r.renderNode(n.X())
	r.wb(' ')
	r.w(op)
	r.wb(' ')
	if (quantAny || quantAll) && rhs != nil && rhs.Op() != ir.OpSubquery {
		r.wb('(')
		r.renderNode(rhs)
		r.w("))")
		return
	}
	if r.db == ir.PostgreSQL && rhs != nil && rhs.Op() == ir.OpParam {
		if n.Flag()&ir.FlagTypeFromArgs != 0 {
			cast := r.polyArgCast(rhs, n)
			if op == "@>" {
				if _, ok := rhs.Val().(int32); ok {
					cast = "integer"
				}
			}
			if cast != "" {
				r.renderParam(rhs, cast)
				r.wb(')')
				return
			}
		}
		switch op {
		case "->", "->>", "-":
			if isGoIntVal(rhs.Val()) {
				r.renderParam(rhs, "integer")
				r.wb(')')
				return
			}
			if op == "-" && isGoStringSliceVal(rhs.Val()) {
				r.renderParam(rhs, "text[]")
				r.wb(')')
				return
			}
		case "#>", "#>>", "#-", "?|", "?&":
			if isGoStringSliceVal(rhs.Val()) {
				r.renderParam(rhs, "text[]")
				r.wb(')')
				return
			}
		}
	}
	r.renderNode(rhs)
	r.wb(')')
}

func (r *renderer) renderPrefix(n *ir.Node) {
	r.w(n.Name())
	if !strings.HasSuffix(n.Name(), "(") {
		r.wb(' ')
	}
	r.renderCallArg(n.X(), n, r.db == ir.PostgreSQL && n.Flag()&ir.FlagTypeFromArgs != 0)
}

func (r *renderer) renderPostfix(n *ir.Node) {
	switch n.Name() {
	case "OPCLASS":
		r.renderNode(n.X())
		for i := 1; i < n.NumArgs(); i++ {
			r.wb(' ')
			a := n.ArgAt(i)
			if a != nil && a.Op() == ir.OpIdent {
				if parts, ok := a.Val().([]string); ok && len(parts) > 0 {
					for j, p := range parts {
						if j > 0 {
							r.wb('.')
						}
						r.writeIdent(p)
					}
					continue
				}
			}
			r.renderNode(a)
		}
		return
	case "PREFIX":
		r.renderNode(n.X())
		if n.NumArgs() > 1 {
			r.wb('(')
			r.renderNode(n.ArgAt(1))
			r.wb(')')
		}
		return
	case "BETWEEN SYMMETRIC", "NOT BETWEEN SYMMETRIC":
		if n.NumArgs() != 3 {
			r.fail(ErrShape, "%s requires expression, low, and high operands", n.Name())
			return
		}
		r.wb('(')
		r.renderNode(n.ArgAt(0))
		r.wb(' ')
		r.w(n.Name())
		r.wb(' ')
		r.renderNode(n.ArgAt(1))
		r.w(" AND ")
		r.renderNode(n.ArgAt(2))
		r.wb(')')
		return
	case "SIMILAR TO", "NOT SIMILAR TO":
		if n.NumArgs() < 2 {
			r.fail(ErrShape, "%s requires expression and pattern", n.Name())
			return
		}
		r.wb('(')
		r.renderNode(n.ArgAt(0))
		r.wb(' ')
		r.w(n.Name())
		r.wb(' ')
		r.renderNode(n.ArgAt(1))
		if n.NumArgs() >= 3 && n.ArgAt(2) != nil {
			r.w(" ESCAPE ")
			r.renderNode(n.ArgAt(2))
		}
		r.wb(')')
		return
	case "IS JSON":
		r.renderNode(n.X())
		neg := false
		for i := 1; i < n.NumArgs(); i++ {
			if a := n.ArgAt(i); a != nil && a.Op() == ir.OpKeyword && a.Name() == "NOT" {
				neg = true
				break
			}
		}
		if neg {
			r.w(" IS NOT JSON")
		} else {
			r.w(" IS JSON")
		}
		for i := 1; i < n.NumArgs(); i++ {
			a := n.ArgAt(i)
			if a == nil || (a.Op() == ir.OpKeyword && a.Name() == "NOT") {
				continue
			}
			r.wb(' ')
			r.renderNode(a)
		}
		return
	}
	r.renderNode(n.X())
	r.wb(' ')
	r.w(n.Name())
	for i := 1; i < n.NumArgs(); i++ {
		r.wb(' ')
		r.renderNode(n.ArgAt(i))
	}
}

func (r *renderer) renderSyntaxSpaceList(n *ir.Node) {
	argc := n.NumArgs()
	for i := range argc {
		a := n.ArgAt(i)
		if a == nil {
			continue
		}
		if i > 0 {
			r.wb(' ')
		}
		r.renderNode(a)
	}
}

func (r *renderer) renderJSONTableColumnsCall(colsCall *ir.Node, withOuterParens bool) {
	if colsCall == nil {
		return
	}
	r.w("COLUMNS")
	if withOuterParens {
		r.w(" (")
	} else {
		r.wb(' ')
	}
	argc := colsCall.NumArgs()
	for i := range argc {
		if i > 0 {
			r.w(", ")
		}
		r.renderNode(colsCall.ArgAt(i))
	}
	if withOuterParens {
		r.wb(')')
	}
}

func (r *renderer) renderSyntax(n *ir.Node) {
	switch n.Name() {
	case "":
		r.renderSyntaxSpaceList(n)
		return
	case "ADD_INTERVAL":
		r.renderAddInterval(n)
		return
	case "CASE":
		// pg.SimpleCase: CASE subject WHEN v THEN t ... [ELSE e] END
		argc := n.NumArgs()
		hasStrong := false
		if r.db == ir.PostgreSQL {
			for i := 1; i+1 < argc; i++ {
				if kw := n.ArgAt(i); kw != nil && kw.Op() == ir.OpKeyword && (kw.Name() == "THEN" || kw.Name() == "ELSE") {
					br := n.ArgAt(i + 1)
					if br != nil && br.Op() != ir.OpParam && br.Op() != ir.OpNull {
						hasStrong = true
						break
					}
				}
			}
		}
		r.w("CASE")
		castOne := false
		for i := range argc {
			a := n.ArgAt(i)
			if a == nil {
				continue
			}
			r.wb(' ')
			if r.db == ir.PostgreSQL && !hasStrong && !castOne && i > 0 {
				if prev := n.ArgAt(i - 1); prev != nil && prev.Op() == ir.OpKeyword && (prev.Name() == "THEN" || prev.Name() == "ELSE") {
					if cast := r.pgBareParamCast(a); cast != "" {
						castOne = true
						r.renderParam(a, cast)
						continue
					}
				}
			}
			r.renderNode(a)
		}
		r.w(" END")
		return
	case "SUBSCRIPT":
		argc := n.NumArgs()
		if argc < 2 {
			r.fail(ErrShape, "SUBSCRIPT requires array and index")
			return
		}
		r.wb('(')
		r.renderNode(n.ArgAt(0))
		r.w(")[")
		for i := 1; i < argc; i++ {
			a := n.ArgAt(i)
			if a == nil {
				continue
			}
			r.renderNode(a)
		}
		r.wb(']')
		return
	case "||":
		argc := n.NumArgs()
		r.wb('(')
		for i := range argc {
			if i > 0 {
				r.w(" || ")
			}
			r.renderNode(n.ArgAt(i))
		}
		r.wb(')')
		return
	case "OVERLAPS":
		if n.NumArgs() != 4 {
			r.fail(ErrShape, "OVERLAPS requires 4 arguments")
			return
		}
		renderArg := func(a *ir.Node) {
			if r.db == ir.PostgreSQL && a != nil && a.Op() == ir.OpParam {
				if cast := r.polyArgCast(a, n); cast != "" {
					r.renderParam(a, cast)
					return
				}
			}
			r.renderNode(a)
		}
		r.w("((")
		renderArg(n.ArgAt(0))
		r.w(", ")
		renderArg(n.ArgAt(1))
		r.w(") OVERLAPS (")
		renderArg(n.ArgAt(2))
		r.w(", ")
		renderArg(n.ArgAt(3))
		r.w("))")
		return
	case "INTERVAL":
		r.w("INTERVAL ")
		for i := range n.NumArgs() {
			if i > 0 {
				r.wb(' ')
			}
			r.renderNode(n.ArgAt(i))
		}
		return
	case "OVERLAY":
		r.w("OVERLAY(")
		for i := range n.NumArgs() {
			a := n.ArgAt(i)
			if a == nil {
				continue
			}
			if i > 0 {
				if i == 5 {
					r.w(" FOR ")
				} else {
					r.wb(' ')
				}
			}
			r.renderNode(a)
		}
		r.wb(')')
		return
	case "SUBSTRING":
		r.w("SUBSTRING(")
		isSimilar := n.NumArgs() >= 2 && n.ArgAt(1) != nil && n.ArgAt(1).Op() == ir.OpKeyword && n.ArgAt(1).Name() == "SIMILAR"
		for i := range n.NumArgs() {
			a := n.ArgAt(i)
			if a == nil {
				continue
			}
			if i > 0 {
				if i == 3 && isSimilar {
					r.w(" ESCAPE ")
				} else if i == 3 {
					r.w(" FOR ")
				} else {
					r.wb(' ')
				}
			}
			// Disambiguate PG SUBSTRING(text FROM int [FOR int]) vs SUBSTRING(text FROM pattern).
			if r.db == ir.PostgreSQL && !isSimilar && (i == 2 || i == 3) && a.Op() == ir.OpParam {
				if isIntVal(a.Val()) {
					r.renderParam(a, "integer")
					continue
				}
				if _, ok := a.Val().(string); ok {
					r.renderParam(a, "text")
					continue
				}
			}
			r.renderNode(a)
		}
		r.wb(')')
		return
	case "TRIM":
		r.w("TRIM(")
		wrote := false
		for i := range n.NumArgs() {
			a := n.ArgAt(i)
			if a == nil || (a.Op() == ir.OpKeyword && a.Name() == "") {
				continue
			}
			if wrote {
				r.wb(' ')
			}
			r.renderNode(a)
			wrote = true
		}
		r.wb(')')
		return
	case "NESTED PATH":
		r.w("NESTED PATH ")
		if n.X() != nil {
			r.renderNode(n.X())
		}
		if n.Y() != nil {
			r.wb(' ')
			r.renderJSONTableColumnsCall(n.Y(), true)
		}
		return
	case "MATCH":
		r.w("MATCH(")
		argc := n.NumArgs()
		againstIdx := argc
		for i := range argc {
			a := n.ArgAt(i)
			if a != nil && a.Op() == ir.OpKeyword && a.Name() == "AGAINST" {
				againstIdx = i
				break
			}
			if i > 0 {
				r.w(", ")
			}
			r.renderNode(a)
		}
		r.wb(')')
		if againstIdx < argc {
			r.w(" AGAINST (")
			if againstIdx+1 < argc {
				r.renderNode(n.ArgAt(againstIdx + 1))
			}
			for i := againstIdx + 2; i < argc; i++ {
				r.wb(' ')
				r.renderNode(n.ArgAt(i))
			}
			r.wb(')')
		}
		return
	case "PARTITION":
		if nodeContainsParam(n) {
			r.fail(ErrArgsInDDL, "DDL partition bounds cannot take bound parameters")
			return
		}
		r.w("PARTITION ")
		if n.NumArgs() >= 2 {
			r.renderNode(n.ArgAt(0))
			r.wb(' ')
			r.renderNode(n.ArgAt(1))
			r.w(" (")
			prevBare, prevLit := r.bareCols, r.inLitCtx
			r.bareCols, r.inLitCtx = true, true
			for i := 2; i < n.NumArgs(); i++ {
				if i > 2 {
					r.w(", ")
				}
				r.renderNode(n.ArgAt(i))
			}
			r.bareCols, r.inLitCtx = prevBare, prevLit
			r.wb(')')
		}
		return
	case "tokenize=":
		r.w("tokenize=")
		if n.X() != nil {
			prevLit := r.inLitCtx
			r.inLitCtx = true
			r.renderNode(n.X())
			r.inLitCtx = prevLit
		}
		return
	case "content=":
		r.w("content=")
		if n.X() != nil && n.X().Rel() != nil {
			r.writeLiteral(n.X().Rel().ID.Name, nil)
		} else if n.X() != nil {
			r.renderNode(n.X())
		}
		return
	case "content_rowid=":
		r.w("content_rowid=")
		if n.X() != nil && n.X().Op() == ir.OpColumn {
			r.writeLiteral(n.X().Name(), nil)
		} else if n.X() != nil {
			r.renderNode(n.X())
		}
		return
	case "prefix=":
		r.w("prefix=")
		var parts []string
		for i := range n.NumArgs() {
			if a := n.ArgAt(i); a != nil {
				parts = append(parts, fmt.Sprint(a.Val()))
			}
		}
		r.writeLiteral(strings.Join(parts, " "), nil)
		return
	case "JSON_TABLE":
		if r.db == ir.PostgreSQL {
			r.w("JSON_TABLE(")
			if n.NumArgs() >= 2 {
				r.renderNode(n.ArgAt(0))
				r.w(", ")
				r.renderNode(n.ArgAt(1))
			}
			var colsCall *ir.Node
			var passing []*ir.Node
			var trailing []*ir.Node
			inPassing := 0
			for i := 2; i < n.NumArgs(); i++ {
				a := n.ArgAt(i)
				if a == nil {
					continue
				}
				if a.Op() == ir.OpCall && a.Name() == "COLUMNS" {
					colsCall = a
					continue
				}
				if a.Op() == ir.OpKeyword && a.Name() == "PASSING" {
					inPassing = 4 // PASSING val AS name
				}
				if inPassing > 0 {
					passing = append(passing, a)
					inPassing--
				} else {
					trailing = append(trailing, a)
				}
			}
			for _, p := range passing {
				r.wb(' ')
				r.renderNode(p)
			}
			if colsCall != nil && colsCall.NumArgs() > 0 {
				r.wb(' ')
				r.renderJSONTableColumnsCall(colsCall, true)
			} else if r.funcTableRel != nil && len(r.funcTableRel.Outs) > 0 {
				r.w(" COLUMNS (")
				for i, o := range r.funcTableRel.Outs {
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
					sqlType := r.columnSQLType(r.funcTableRel, ir.Column{Name: o.Name, Type: o.Type, Tag: o.Tag, Nullable: o.Nullable})
					if r.err != nil {
						return
					}
					if sqlType == "" {
						sqlType = "text"
					}
					r.w(sqlType)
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
				}
				r.wb(')')
			} else {
				r.fail(ErrShape, "pg.JSONTable requires at least one column in shape or JSONTableCol")
				return
			}
			for _, tr := range trailing {
				r.wb(' ')
				r.renderNode(tr)
			}
			r.wb(')')
			return
		}
	case "XMLTABLE":
		r.w("XMLTABLE(")
		var nsNodes []*ir.Node
		var mainNodes []*ir.Node
		var colsCall *ir.Node
		argc := n.NumArgs()
		for i := 0; i < argc; i++ {
			a := n.ArgAt(i)
			if a == nil {
				continue
			}
			if a.Op() == ir.OpCall && a.Name() == "COLUMNS" {
				colsCall = a
				continue
			}
			if a.Op() == ir.OpKeyword && a.Name() == "XMLNAMESPACES" && i+3 < argc {
				nsNodes = append(nsNodes, n.ArgAt(i+1), n.ArgAt(i+2), n.ArgAt(i+3))
				i += 3
				continue
			}
			if a.Op() == ir.OpKeyword && a.Name() == "XMLNAMESPACES DEFAULT" && i+1 < argc {
				nsNodes = append(nsNodes, dbKeywordNode("DEFAULT"), n.ArgAt(i+1))
				i++
				continue
			}
			mainNodes = append(mainNodes, a)
		}
		if len(nsNodes) > 0 {
			r.w("XMLNAMESPACES(")
			wroteNS := false
			for i := 0; i < len(nsNodes); {
				if wroteNS {
					r.w(", ")
				}
				if nsNodes[i].Op() == ir.OpKeyword && nsNodes[i].Name() == "DEFAULT" && i+1 < len(nsNodes) {
					r.w("DEFAULT ")
					r.renderNode(nsNodes[i+1])
					i += 2
				} else if i+2 < len(nsNodes) {
					r.renderNode(nsNodes[i])
					r.w(" AS ")
					r.renderNode(nsNodes[i+2])
					i += 3
				} else {
					r.renderNode(nsNodes[i])
					i++
				}
				wroteNS = true
			}
			r.w("), ")
		}
		for i, m := range mainNodes {
			if i > 0 {
				r.wb(' ')
			}
			r.renderNode(m)
		}
		if colsCall != nil {
			r.wb(' ')
			r.renderJSONTableColumnsCall(colsCall, false)
		}
		r.wb(')')
		return
	case "XMLELEMENT":
		r.w("XMLELEMENT(")
		argc := n.NumArgs()
		if argc >= 2 && n.ArgAt(0) != nil && n.ArgAt(0).Op() == ir.OpKeyword && n.ArgAt(0).Name() == "NAME" {
			r.w("NAME ")
			r.renderNode(n.ArgAt(1))
			for i := 2; i < argc; i++ {
				r.w(", ")
				r.renderNode(n.ArgAt(i))
			}
		} else {
			r.renderArgList(n, ", ")
		}
		r.wb(')')
		return
	case "XMLFOREST":
		r.w("XMLFOREST(")
		r.renderArgList(n, ", ")
		r.wb(')')
		return
	case "XMLPI":
		r.w("XMLPI(NAME ")
		if n.NumArgs() > 0 {
			r.renderNode(n.ArgAt(0))
		}
		for i := 1; i < n.NumArgs(); i++ {
			r.w(", ")
			r.renderNode(n.ArgAt(i))
		}
		r.wb(')')
		return
	case "XMLROOT":
		r.w("XMLROOT(")
		if n.NumArgs() >= 2 {
			r.renderNode(n.ArgAt(0))
			r.w(", VERSION ")
			if s, ok := n.ArgAt(1).Val().(string); ok && strings.EqualFold(s, "NO VALUE") {
				r.w("NO VALUE")
			} else {
				r.renderNode(n.ArgAt(1))
			}
			if n.NumArgs() >= 3 && n.ArgAt(2) != nil {
				r.w(", STANDALONE ")
				if s, ok := n.ArgAt(2).Val().(string); ok {
					r.w(strings.ToUpper(s))
				} else {
					r.renderNode(n.ArgAt(2))
				}
			}
		}
		r.wb(')')
		return
	}
	r.w(n.Name())
	r.wb('(')
	argc := n.NumArgs()
	typeFromArgs := r.db == ir.PostgreSQL && n.Flag()&ir.FlagTypeFromArgs != 0
	for i := range argc {
		a := n.ArgAt(i)
		if i > 0 {
			if a != nil && a.Op() == ir.OpKeyword {
				r.wb(' ')
			} else if n.ArgAt(i-1) != nil && n.ArgAt(i-1).Op() == ir.OpKeyword {
				r.wb(' ')
			} else {
				r.w(", ")
			}
		}
		if typeFromArgs && a != nil && a.Op() == ir.OpParam {
			if cast := r.polyArgCast(a, n); cast != "" {
				r.renderParam(a, cast)
				continue
			}
		}
		r.renderNode(a)
	}
	r.wb(')')
}

func nodeContainsParam(n *ir.Node) bool {
	if n == nil {
		return false
	}
	if n.Op() == ir.OpParam {
		return true
	}
	for i := range n.NumArgs() {
		if nodeContainsParam(n.ArgAt(i)) {
			return true
		}
	}
	return false
}

func dbKeywordNode(word string) *ir.Node {
	n := ir.NewNode(ir.OpKeyword, ir.NullNever)
	n.SetDBs(ir.AllDatabases)
	n.SetName(word)
	return n
}

func (r *renderer) renderArgList(n *ir.Node, sep string) {
	argc := n.NumArgs()
	for i := range argc {
		if i > 0 {
			r.w(sep)
		}
		r.renderNode(n.ArgAt(i))
	}
}
