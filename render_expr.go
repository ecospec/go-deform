package deform

import (
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"math"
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
	if r.db == ir.PostgreSQL && len(r.replayFrames) > 0 && n.Op() != ir.OpSubquery {
		f := r.replayFrames[len(r.replayFrames)-1]
		if f.reused == nil && f.active == nil {
			if _, _, finish := r.tryBeginReplay(n); finish != nil {
				defer finish()
			}
		}
	}

	// If currently replaying a previously numbered PG term, emit the recorded placeholder instead of allocating new $n.
	if r.db == ir.PostgreSQL && len(r.replayFrames) > 0 {
		f := r.replayFrames[len(r.replayFrames)-1]
		if f.reused != nil && (n.Op() == ir.OpParam) {
			if f.pos < len(f.reused) {
				r.writePlaceholder(f.reused[f.pos])
				f.pos++
				return
			}
			r.fail(ErrShape, "internal parameter replay overflow")
			return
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
	case ir.OpAggFilter:
		r.renderAggFilter(n)
	case ir.OpAggDistinct:
		r.renderAggDistinct(n)
	case ir.OpAggOrderBy:
		r.renderAggOrderBy(n)
	case ir.OpWithinGroup:
		r.renderWithinGroup(n)
	case ir.OpIgnoreNulls:
		r.renderNode(n.X())
		r.w(" IGNORE NULLS")
	case ir.OpRespectNulls:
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
		r.w(n.Name())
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
			if r.mysqlExcludedFromSelect {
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
			arg := n.ArgAt(i)
			if arg == nil {
				r.w("NULL")
			} else {
				r.renderNode(arg)
			}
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
	r.currentProj = nil
	r.setOpLeftCols = nil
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
	r.inWhere = savedInSub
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
	typeFromArgs := n.Flag()&ir.FlagTypeFromArgs != 0 ||
		(name == "GREATEST" || name == "LEAST" || name == "COALESCE" || name == "NULLIF")
	for i := range argc {
		if i > 0 {
			r.w(", ")
		}
		arg := n.ArgAt(i)
		if typeFromArgs && arg != nil && arg.Op() == ir.OpParam {
			cast := r.polyArgCast(arg, n)
			if cast != "" {
				r.renderParam(arg, cast)
				continue
			}
		}
		r.renderNode(arg)
	}
	r.wb(')')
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
	unit := strings.ToUpper(strings.TrimSpace(fmt.Sprint(unitNode.Val())))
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
	if x != nil && x.Op() == ir.OpColumn && r.inWhere {
		r.checkColumnRequired(x.Rel(), x.Name())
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
		for i := 1; i < argc; i++ {
			if i > 1 {
				r.w(", ")
			}
			a := n.ArgAt(i)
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
	var rawVals []any
	if err := json.Unmarshal(raw, &rawVals); err != nil {
		r.fail(ErrBadCursor, "invalid keyset cursor JSON: %v", err)
		return
	}
	if len(rawVals) != ordCount {
		r.fail(ErrBadCursor, "keyset cursor has %d values, ordering has %d", len(rawVals), ordCount)
		return
	}

	cols := make([]*ir.Node, ordCount)
	descs := make([]bool, ordCount)
	vals := make([]any, ordCount)
	allAsc, allDesc, allNonNull := true, true, true
	for i := range ordCount {
		ord := n.ArgAt(i)
		desc := false
		inner := ord
		for inner != nil {
			switch inner.Op() {
			case ir.OpAsc:
				inner = inner.X()
			case ir.OpDesc:
				desc = true
				inner = inner.X()
			case ir.OpNullsFirst, ir.OpNullsLast:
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
		if inner == nil || inner.Null() != ir.NullNever || (inner.Rel() != nil && r.isNullableInScope(inner.Rel())) || rawVals[i] == nil {
			allNonNull = false
		}
		v := rawVals[i]
		if f, ok := v.(float64); ok && nodeIsInt(inner) && !math.IsNaN(f) && !math.IsInf(f, 0) && math.Trunc(f) == f {
			v = int64(f)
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

	// Expanded disjunction: (k0 > v0) OR (k0 = v0 AND k1 > v1) OR ...
	r.wb('(')
	for i := range ordCount {
		if i > 0 {
			r.w(" OR ")
		}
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
		if vals[i] == nil {
			r.w("1 = 0")
		} else {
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
	// Check whether all THEN/ELSE branches are bare params on PG (need CAST).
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
			r.renderNode(a.Y())
		} else if a.Op() == ir.OpElse {
			r.w("ELSE ")
			r.renderNode(a.X())
		} else {
			r.renderNode(a)
		}
	}
	r.w(" END")
}

func (r *renderer) renderJSONPath(n *ir.Node) {
	doc := n.ArgAt(0)
	// Build JSON path string (e.g. "$.a[0].b")
	pathStr := "$"
	rawPath := false
	argc := n.NumArgs()
	for i := 1; i < argc; i++ {
		seg := n.ArgAt(i)
		switch seg.Op() {
		case ir.OpJSONKey:
			s := fmt.Sprint(seg.Val())
			if strings.HasPrefix(s, "$") && argc == 2 {
				pathStr = s
				rawPath = true
			} else {
				pathStr += "." + s
			}
		case ir.OpJSONAt:
			pathStr += fmt.Sprintf("[%v]", seg.Val())
		case ir.OpJSONAtLast:
			pathStr += "[last]"
		}
	}
	// D5-3: SQLite $-prefixed Path[time.Time] fails in ToSQL with ErrOperandType.
	if r.db == ir.SQLite && rawPath && n.Type() != nil && n.Type().Go == reflect.TypeFor[time.Time]() {
		r.fail(ErrOperandType, "SQLite JSON path %q cannot decode directly as time.Time; use Path[string]", pathStr)
		return
	}
	if r.db == ir.PostgreSQL {
		if rawPath {
			r.w("jsonb_path_query_first(")
			r.renderNode(doc)
			r.w(", ")
			r.writeStringLit(pathStr)
			r.w("::jsonpath)")
			return
		}
		r.renderNode(doc)
		for i := 1; i < argc; i++ {
			seg := n.ArgAt(i)
			if i == argc-1 && n.Kind() == ir.KindText {
				r.w(" ->> ")
			} else {
				r.w(" -> ")
			}
			if seg.Op() == ir.OpJSONAt {
				r.w(fmt.Sprint(seg.Val()))
			} else if seg.Op() == ir.OpJSONAtLast {
				r.w("-1")
			} else {
				r.writeStringLit(fmt.Sprint(seg.Val()))
			}
		}
		return
	}
	if r.db == ir.MySQL {
		r.w("JSON_VALUE(")
		r.renderNode(doc)
		r.w(", ")
		r.writeStringLit(pathStr)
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
	r.writeStringLit(pathStr)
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

func (r *renderer) renderJSONSet(n *ir.Node) {
	doc := n.ArgAt(0)
	val := n.ArgAt(n.NumArgs() - 1)
	pathStr := "$"
	for i := 1; i < n.NumArgs()-1; i++ {
		seg := n.ArgAt(i)
		switch seg.Op() {
		case ir.OpJSONKey:
			pathStr += "." + fmt.Sprint(seg.Val())
		case ir.OpJSONAt:
			pathStr += fmt.Sprintf("[%v]", seg.Val())
		case ir.OpJSONAtLast:
			pathStr += "[last]"
		}
	}
	switch r.db {
	case ir.PostgreSQL:
		pgPath := "{" + strings.TrimPrefix(strings.ReplaceAll(strings.TrimPrefix(pathStr, "$."), ".", ","), "$") + "}"
		r.w("jsonb_set(")
		r.renderNode(doc)
		r.w(", ")
		r.writeStringLit(pgPath)
		r.w("::text[], ")
		r.renderJSONValueParam(val)
		r.w(", true)")
	case ir.MySQL:
		r.w("JSON_SET(")
		r.renderNode(doc)
		r.w(", ")
		r.writeStringLit(pathStr)
		r.w(", ")
		r.renderJSONValueParam(val)
		r.wb(')')
	case ir.SQLite:
		r.w("json_set(")
		r.renderNode(doc)
		r.w(", ")
		r.writeStringLit(pathStr)
		r.w(", ")
		r.renderJSONValueParam(val)
		r.wb(')')
	}
}

func (r *renderer) renderJSONRemove(n *ir.Node) {
	doc := n.ArgAt(0)
	pathStr := "$"
	for i := 1; i < n.NumArgs(); i++ {
		seg := n.ArgAt(i)
		switch seg.Op() {
		case ir.OpJSONKey:
			pathStr += "." + fmt.Sprint(seg.Val())
		case ir.OpJSONAt:
			pathStr += fmt.Sprintf("[%v]", seg.Val())
		}
	}
	switch r.db {
	case ir.PostgreSQL:
		pgPath := "{" + strings.TrimPrefix(strings.ReplaceAll(strings.TrimPrefix(pathStr, "$."), ".", ","), "$") + "}"
		r.wb('(')
		r.renderNode(doc)
		r.w(" #- ")
		r.writeStringLit(pgPath)
		r.w("::text[])")
	case ir.MySQL:
		r.w("JSON_REMOVE(")
		r.renderNode(doc)
		r.w(", ")
		r.writeStringLit(pathStr)
		r.wb(')')
	case ir.SQLite:
		r.w("json_remove(")
		r.renderNode(doc)
		r.w(", ")
		r.writeStringLit(pathStr)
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

func (r *renderer) renderAggFilter(n *ir.Node) {
	agg, cond := n.X(), n.Y()
	if r.db == ir.MySQL {
		// Rewrite #3: MySQL lacks FILTER (WHERE ...), rewrite SUM/COUNT/AVG/MIN/MAX to CASE WHEN.
		fn := strings.ToUpper(agg.Name())
		switch fn {
		case "COUNT":
			r.w("COUNT(CASE WHEN ")
			r.renderNode(cond)
			r.w(" THEN ")
			if agg.NumArgs() == 0 {
				r.wb('1')
			} else {
				r.renderNode(agg.X())
			}
			r.w(" END)")
		case "SUM", "AVG", "MIN", "MAX":
			r.w(fn)
			r.w("(CASE WHEN ")
			r.renderNode(cond)
			r.w(" THEN ")
			r.renderNode(agg.X())
			r.w(" END)")
		default:
			r.fail(ErrUnsupportedByDialect, "Filter is not supported on %s for aggregate %s on MySQL", agg.Name(), fn)
		}
		return
	}
	r.renderNode(agg)
	r.w(" FILTER (WHERE ")
	r.renderNode(cond)
	r.wb(')')
}

func (r *renderer) renderAggDistinct(n *ir.Node) {
	r.w(n.Name())
	r.w("(DISTINCT ")
	r.renderArgList(n, ", ")
	r.wb(')')
}

func (r *renderer) renderAggOrderBy(n *ir.Node) {
	r.w(n.Name())
	r.wb('(')
	argc := n.NumArgs()
	firstOrder := argc
	for i := range argc {
		a := n.ArgAt(i)
		if a.Op() == ir.OpOrderBy {
			firstOrder = i
			break
		}
		if i > 0 {
			r.w(", ")
		}
		r.renderNode(a)
	}
	if firstOrder < argc {
		r.w(" ORDER BY ")
		ord := n.ArgAt(firstOrder)
		r.renderArgList(ord, ", ")
	}
	r.wb(')')
}

func (r *renderer) renderWithinGroup(n *ir.Node) {
	if r.db == ir.SQLite {
		r.fail(ErrUnsupportedByDialect, "WITHIN GROUP is not supported on SQLite")
		return
	}
	r.renderNode(n.X())
	r.w(" WITHIN GROUP (ORDER BY ")
	r.renderNode(n.Y())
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
	r.w(n.Name())
	if n.X() != nil {
		r.wb(' ')
		r.renderNode(n.X())
	}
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

func (r *renderer) renderInfix(n *ir.Node) {
	op := n.Name()
	if r.db == ir.MySQL {
		switch strings.TrimSpace(op) {
		case "", "#", "--", "/*", "*/", ";", "||":
			r.fail(ErrOperandType, "operator %q is disallowed on MySQL", op)
			return
		}
	}
	r.wb('(')
	r.renderNode(n.X())
	r.wb(' ')
	r.w(op)
	r.wb(' ')
	r.renderNode(n.Y())
	r.wb(')')
}

func (r *renderer) renderPrefix(n *ir.Node) {
	r.w(n.Name())
	if !strings.HasSuffix(n.Name(), "(") {
		r.wb(' ')
	}
	r.renderNode(n.X())
}

func (r *renderer) renderPostfix(n *ir.Node) {
	r.renderNode(n.X())
	r.wb(' ')
	r.w(n.Name())
	for i := 1; i < n.NumArgs(); i++ {
		r.wb(' ')
		r.renderNode(n.ArgAt(i))
	}
}

func (r *renderer) renderSyntax(n *ir.Node) {
	r.w(n.Name())
	r.wb('(')
	argc := n.NumArgs()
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
		r.renderNode(a)
	}
	r.wb(')')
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
