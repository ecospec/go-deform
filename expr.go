package deform

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/ecospec/go-deform/internal/ast"
)

var (
	errNilExpr              = errors.New("deform: nil expression")
	errNilClient            = errors.New("deform: nil client")
	errNilContext           = errors.New("deform: nil context")
	errUninitializedCol     = errors.New("deform: uninitialized column")
	errNULIdentifier        = errors.New("deform: identifier cannot contain NUL byte")
	errWhitespaceIdentifier = errors.New("deform: identifier cannot be blank or whitespace-only")
)

type errorNode struct{ err error }

func (n errorNode) AppendSQL(*ast.Writer) error { return n.err }

type operandNode interface {
	ast.Node
	appendOperandSQL(*ast.Writer) error
}

type nodeUnwrapper interface {
	unwrapNode() ast.Node
}

func isNilUnknown(n any) bool {
	if n == nil {
		return true
	}
	rv := reflect.ValueOf(n)
	return (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Func) && rv.IsNil()
}

// unwrapExpr validates and unwraps typed expressions at construction/plan time
// without reflection on all built-in column, scalar, aggregate, and window types.
func unwrapExpr[V any](expr Expr[V]) (ast.Node, error) {
	switch e := any(expr).(type) {
	case nil:
		return nil, errNilExpr
	case Col[V]:
		if e.meta == nil {
			return nil, errUninitializedCol
		}
		return e.meta, nil
	case *Col[V]:
		if e == nil {
			return nil, errNilExpr
		}
		if e.meta == nil {
			return nil, errUninitializedCol
		}
		return e.meta, nil
	case NullCol[V]:
		if e.meta == nil {
			return nil, errUninitializedCol
		}
		return e.meta, nil
	case *NullCol[V]:
		if e == nil {
			return nil, errNilExpr
		}
		if e.meta == nil {
			return nil, errUninitializedCol
		}
		return e.meta, nil
	case ScalarExpr[V]:
		if e.node == nil {
			return nil, errNilExpr
		}
		return e.node, nil
	case *ScalarExpr[V]:
		if e == nil || e.node == nil {
			return nil, errNilExpr
		}
		return e.node, nil
	case AggExpr[V]:
		if e.node == nil {
			return nil, errNilExpr
		}
		return e.node, nil
	case *AggExpr[V]:
		if e == nil || e.node == nil {
			return nil, errNilExpr
		}
		return e.node, nil
	case WindowFuncExpr[V]:
		if e.node == nil {
			return nil, errNilExpr
		}
		return e.node, nil
	case *WindowFuncExpr[V]:
		if e == nil || e.node == nil {
			return nil, errNilExpr
		}
		return e.node, nil
	case *ColQuery[V]:
		if e == nil || e.SelectQuery == nil {
			return nil, errNilExpr
		}
		return e, nil
	}
	if isNilUnknown(expr) {
		return nil, errNilExpr
	}
	if u, ok := any(expr).(nodeUnwrapper); ok {
		inner := u.unwrapNode()
		if inner == nil {
			return nil, errNilExpr
		}
		if cm, ok := inner.(*columnMeta); ok && cm == nil {
			return nil, errUninitializedCol
		}
		return inner, nil
	}
	return expr, nil
}

func unwrapExprNode[V any](expr Expr[V]) ast.Node {
	n, err := unwrapExpr(expr)
	if err != nil {
		return errorNode{err: err}
	}
	return n
}

func sanitizeNode(n ast.Node) ast.Node {
	if n == nil {
		return errorNode{err: errNilExpr}
	}
	switch v := n.(type) {
	case *columnMeta:
		if v == nil {
			return errorNode{err: errUninitializedCol}
		}
		return v
	case Col[int64]:
		if v.meta == nil {
			return errorNode{err: errUninitializedCol}
		}
		return v.meta
	case Col[string]:
		if v.meta == nil {
			return errorNode{err: errUninitializedCol}
		}
		return v.meta
	case Col[int]:
		if v.meta == nil {
			return errorNode{err: errUninitializedCol}
		}
		return v.meta
	case Col[bool]:
		if v.meta == nil {
			return errorNode{err: errUninitializedCol}
		}
		return v.meta
	case Col[float64]:
		if v.meta == nil {
			return errorNode{err: errUninitializedCol}
		}
		return v.meta
	case NullCol[int64]:
		if v.meta == nil {
			return errorNode{err: errUninitializedCol}
		}
		return v.meta
	case NullCol[string]:
		if v.meta == nil {
			return errorNode{err: errUninitializedCol}
		}
		return v.meta
	case *SubQuery:
		if v == nil {
			return errorNode{err: errNilExpr}
		}
		return v
	case *aliasNode:
		if v == nil {
			return errorNode{err: errNilExpr}
		}
		return v
	case *aggregateNode:
		if v == nil {
			return errorNode{err: errNilExpr}
		}
		return v
	case errorNode, staticSQL, staticBoolSQL, NoOpCond, rawNode, rawCondition,
		coalesceNode, callNode, castNode, castBoolNode, paramNode, defaultExpr, overNode, overNamedNode:
		return v
	}
	if isNilUnknown(n) {
		return errorNode{err: errNilExpr}
	}
	if u, ok := n.(nodeUnwrapper); ok {
		inner := u.unwrapNode()
		if inner == nil {
			return errorNode{err: errNilExpr}
		}
		if cm, ok := inner.(*columnMeta); ok && cm == nil {
			return errorNode{err: errUninitializedCol}
		}
		return inner
	}
	return n
}

func appendNode(w *ast.Writer, n ast.Node) error {
	if n == nil {
		return errNilExpr
	}
	return n.AppendSQL(w)
}

// NoOpCond is an absent condition, omitted by boolean combinators and WHERE.
type NoOpCond struct{}

func (NoOpCond) boolNode()                   {}
func (NoOpCond) AppendSQL(*ast.Writer) error { return nil }
func isNoOp(cond BoolExpr) bool {
	switch cond.(type) {
	case nil, NoOpCond, *NoOpCond:
		return true
	default:
		return false
	}
}

type staticSQL string

func (s staticSQL) AppendSQL(w *ast.Writer) error { w.WriteString(string(s)); return nil }

type staticBoolSQL string

func (staticBoolSQL) boolNode()                       {}
func (s staticBoolSQL) AppendSQL(w *ast.Writer) error { w.WriteString(string(s)); return nil }

// Raw fragments need grouping when used as operands, but interpolate verbatim.
func appendOperand(w *ast.Writer, node ast.Node) error {
	if node == nil {
		return errNilExpr
	}
	if op, ok := node.(operandNode); ok {
		return op.appendOperandSQL(w)
	}
	if op, ok := node.(ast.OperandNode); ok {
		return op.AppendOperandSQL(w)
	}
	return node.AppendSQL(w)
}

type cmpNode struct {
	lhs ast.Node
	op  string
	rhs ast.Node
}

func (*cmpNode) boolNode() {}
func (n *cmpNode) containsAggregate(d string) bool {
	return n != nil && (hasAggregateNode(n.lhs, d) || hasAggregateNode(n.rhs, d))
}
func (n *cmpNode) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	w.Check(appendOperand(w, n.lhs))
	w.WriteString(n.op)
	return appendOperand(w, n.rhs)
}

type cmpValNode struct {
	lhs ast.Node
	op  string
	val any
}

func (*cmpValNode) boolNode() {}
func (n *cmpValNode) containsAggregate(d string) bool {
	return n != nil && hasAggregateNode(n.lhs, d)
}
func (n *cmpValNode) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	w.Check(appendOperand(w, n.lhs))
	w.WriteString(n.op)
	w.AddArg(n.val)
	return nil
}

func compare(lhs ast.Node, op string, rhs ast.Node) BoolExpr {
	return &cmpNode{lhs: lhs, op: op, rhs: rhs}
}

func compareVal(lhs ast.Node, op string, val any) BoolExpr {
	return &cmpValNode{lhs: lhs, op: op, val: val}
}

type cond2Node struct {
	op   string
	a, b BoolExpr
}

func (*cond2Node) boolNode() {}
func (n *cond2Node) containsAggregate(d string) bool {
	return n != nil && (hasAggregateNode(n.a, d) || hasAggregateNode(n.b, d))
}
func (n *cond2Node) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	w.WriteByte('(')
	w.Check(appendOperand(w, n.a))
	w.WriteString(n.op)
	w.Check(appendOperand(w, n.b))
	w.WriteByte(')')
	return nil
}

type cond3Node struct {
	op      string
	a, b, c BoolExpr
}

func (*cond3Node) boolNode() {}
func (n *cond3Node) containsAggregate(d string) bool {
	return n != nil && (hasAggregateNode(n.a, d) || hasAggregateNode(n.b, d) || hasAggregateNode(n.c, d))
}
func (n *cond3Node) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	w.WriteByte('(')
	w.Check(appendOperand(w, n.a))
	w.WriteString(n.op)
	w.Check(appendOperand(w, n.b))
	w.WriteString(n.op)
	w.Check(appendOperand(w, n.c))
	w.WriteByte(')')
	return nil
}

type condListNode struct {
	op    string
	conds []BoolExpr
}

func (*condListNode) boolNode() {}
func (n *condListNode) containsAggregate(d string) bool {
	if n == nil {
		return false
	}
	for _, c := range n.conds {
		if hasAggregateNode(c, d) {
			return true
		}
	}
	return false
}
func (n *condListNode) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	w.WriteByte('(')
	for i, c := range n.conds {
		if i > 0 {
			w.WriteString(n.op)
		}
		w.Check(appendOperand(w, c))
	}
	w.WriteByte(')')
	return nil
}

func combineCond(op string, a, b BoolExpr) BoolExpr {
	if isNoOp(a) {
		if isNoOp(b) {
			return NoOpCond{}
		}
		return b
	}
	if isNoOp(b) {
		return a
	}
	return &cond2Node{op: op, a: a, b: b}
}

// IfPtr returns NoOpCond when ptr is nil, or fn(*ptr) otherwise, preventing
// eager nil-pointer dereference bugs common with WhereIf(p != nil, col.Gt(*p)).
func IfPtr[V any](ptr *V, fn func(V) BoolExpr) BoolExpr {
	if ptr == nil || fn == nil {
		return NoOpCond{}
	}
	return fn(*ptr)
}

func And(conds ...BoolExpr) BoolExpr { return joinConditions(" AND ", conds) }
func Or(conds ...BoolExpr) BoolExpr  { return joinConditions(" OR ", conds) }
func joinConditions(op string, conds []BoolExpr) BoolExpr {
	var c0, c1, c2 BoolExpr
	n := 0
	for _, c := range conds {
		if isNoOp(c) {
			continue
		}
		switch n {
		case 0:
			c0 = c
		case 1:
			c1 = c
		case 2:
			c2 = c
		}
		n++
	}
	switch n {
	case 0:
		return NoOpCond{}
	case 1:
		return c0
	case 2:
		return &cond2Node{op: op, a: c0, b: c1}
	case 3:
		return &cond3Node{op: op, a: c0, b: c1, c: c2}
	}
	filtered := make([]BoolExpr, 0, n)
	for _, c := range conds {
		if !isNoOp(c) {
			filtered = append(filtered, c)
		}
	}
	return &condListNode{op: op, conds: filtered}
}

type notNode struct{ cond BoolExpr }

func (*notNode) boolNode() {}
func (n *notNode) containsAggregate(d string) bool {
	return n != nil && hasAggregateNode(n.cond, d)
}
func (n *notNode) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	w.WriteString("NOT (")
	w.Check(appendNode(w, n.cond))
	w.WriteByte(')')
	return nil
}

func Not(cond BoolExpr) BoolExpr {
	if isNoOp(cond) {
		return NoOpCond{}
	}
	return &notNode{cond: cond}
}

func True() BoolExpr  { return staticBoolSQL("1 = 1") }
func False() BoolExpr { return staticBoolSQL("1 = 0") }

type argNode struct{ val any }

func (a *argNode) AppendSQL(w *ast.Writer) error {
	if a == nil {
		return errNilExpr
	}
	w.AddArg(a.val)
	return nil
}

func (a *argNode) pgParamType() string {
	if a == nil {
		return ""
	}
	return pgParamType(a.val)
}

// boundParam is a placeholder that carries no SQL type of its own.
type boundParam interface {
	ast.Node
	// pgParamType is the PostgreSQL type of the bound Go value, or "" to leave
	// the placeholder untyped.
	pgParamType() string
}

func pgParamType(v any) string {
	switch v.(type) {
	case nil:
		return ""
	case time.Time:
	case driver.Valuer, fmt.Stringer:
		// Drivers may encode these as text regardless of the underlying Go kind.
		if reflect.TypeOf(v).PkgPath() != pgPackagePath {
			return ""
		}
	}
	switch t := defaultPGType(v, reflect.TypeOf(v)); t {
	case "text", "bytea":
		// These already bind as text, which callers may read as an enum or JSON.
		return ""
	default:
		return t
	}
}

type typedParamNode struct {
	param  ast.Node
	pgType string
}

func (n typedParamNode) AppendSQL(w *ast.Writer) error {
	w.Check(n.param.AppendSQL(w))
	w.WriteString("::")
	w.WriteString(n.pgType)
	return nil
}

// typedParam casts n to its PostgreSQL type if it is a bare parameter, possibly
// aliased. PostgreSQL otherwise resolves a parameter that no operator, column or
// sibling expression gives a type as text.
func typedParam(n ast.Node) (ast.Node, bool) {
	switch v := unwrapProjectionNode(n).(type) {
	case boundParam:
		if t := v.pgParamType(); t != "" {
			return typedParamNode{param: v, pgType: t}, true
		}
	case *aliasNode:
		if v == nil {
			return n, false
		}
		if expr, ok := typedParam(v.expr); ok {
			typed := *v
			typed.expr = expr
			return &typed, true
		}
	case *derivedAliasNode:
		if v == nil {
			return n, false
		}
		if expr, ok := typedParam(v.expr); ok {
			typed := *v
			typed.expr = expr
			return &typed, true
		}
	}
	return n, false
}

// typedColumns casts the bare parameters among cols, except where the column of
// the same position in siblings already determines the type.
func typedColumns(cols, siblings []ast.Node) []ast.Node {
	var out []ast.Node
	for i, col := range cols {
		if _, ok := col.(*columnMeta); ok {
			continue
		}
		typed, ok := typedParam(col)
		if ok && i < len(siblings) {
			_, ok = typedParam(siblings[i])
		}
		if !ok {
			continue
		}
		if out == nil {
			out = slices.Clone(cols)
		}
		out[i] = typed
	}
	if out == nil {
		return cols
	}
	return out
}

func Val[V any](v V) ScalarExpr[V] {
	return ScalarExpr[V]{node: &argNode{val: v}}
}

type coalesceNode struct{ args []ast.Node }

func (c coalesceNode) containsAggregate(d string) bool {
	for _, a := range c.args {
		if hasAggregateNode(a, d) {
			return true
		}
	}
	return false
}
func (c coalesceNode) AppendSQL(w *ast.Writer) error {
	if len(c.args) == 0 {
		return fmt.Errorf("deform: COALESCE requires an expression")
	}
	return callNode{name: "COALESCE", args: c.args}.AppendSQL(w)
}

func Coalesce[V any](exprs ...Expr[V]) ScalarExpr[V] {
	nodes := make([]ast.Node, len(exprs))
	for i, e := range exprs {
		nodes[i] = unwrapExprNode(e)
	}
	return ScalarExpr[V]{node: coalesceNode{args: nodes}}
}
func CoalesceVal[V any](expr Expr[V], fallback V) ScalarExpr[V] { return Coalesce(expr, Val(fallback)) }
func NullIf[V any](lhs, rhs Expr[V]) ScalarExpr[V] {
	return ScalarExpr[V]{node: callNode{name: "NULLIF", args: []ast.Node{unwrapExprNode(lhs), unwrapExprNode(rhs)}}}
}
func CastFloat[V any](expr Expr[V]) ScalarExpr[float64] {
	return ScalarExpr[float64]{node: castNode{expr: unwrapExprNode(expr), pg: "DOUBLE PRECISION", my: "DOUBLE", sq: "REAL"}}
}
func CastInt[V any](expr Expr[V]) ScalarExpr[int64] {
	return ScalarExpr[int64]{node: castNode{expr: unwrapExprNode(expr), pg: "BIGINT", my: "SIGNED", sq: "INTEGER"}}
}
func CastText[V any](expr Expr[V]) ScalarExpr[string] {
	return ScalarExpr[string]{node: castNode{expr: unwrapExprNode(expr), pg: "TEXT", my: "CHAR", sq: "TEXT"}}
}
func CastBool[V any](expr Expr[V]) ScalarExpr[bool] {
	return ScalarExpr[bool]{node: castBoolNode{expr: unwrapExprNode(expr), kind: castBoolKindOf[V]()}}
}

type castBoolKind uint8

const (
	castBoolBoolOrText castBoolKind = iota
	castBoolInt
	castBoolFloat
	castBoolTextOnly
)

func castBoolKindOf[V any]() castBoolKind {
	var zero V
	switch any(zero).(type) {
	case bool, *bool, sql.NullBool, *sql.NullBool, sql.Null[bool], *sql.Null[bool]:
		return castBoolBoolOrText
	case int, int64, int32, int16, int8, uint, uint64, uint32, uint16, uint8,
		*int, *int64, *int32, *int16, *int8, *uint, *uint64, *uint32, *uint16, *uint8,
		sql.NullInt64, *sql.NullInt64, sql.NullInt32, *sql.NullInt32, sql.NullInt16, *sql.NullInt16, sql.NullByte, *sql.NullByte,
		sql.Null[int64], sql.Null[int], sql.Null[int32], sql.Null[int16], sql.Null[int8],
		sql.Null[uint64], sql.Null[uint], sql.Null[uint32], sql.Null[uint16], sql.Null[uint8],
		*sql.Null[int64], *sql.Null[int]:
		return castBoolInt
	case float64, float32, *float64, *float32, sql.NullFloat64, *sql.NullFloat64,
		sql.Null[float64], sql.Null[float32], *sql.Null[float64]:
		return castBoolFloat
	case string, *string, sql.NullString, *sql.NullString, sql.Null[string], *sql.Null[string]:
		return castBoolTextOnly
	}
	return classifyCastBool(reflect.TypeFor[V]())
}

func classifyCastBool(t reflect.Type) castBoolKind {
	if t == nil {
		return castBoolBoolOrText
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Bool:
		return castBoolBoolOrText
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return castBoolInt
	case reflect.Float32, reflect.Float64:
		return castBoolFloat
	case reflect.String:
		return castBoolTextOnly
	case reflect.Struct:
		// Inspect sql.Null* and sql.Null[T] wrapper structs by their value field type.
		if f, ok := t.FieldByName("Valid"); ok && f.Type.Kind() == reflect.Bool {
			if vf, ok := t.FieldByName("V"); ok {
				return classifyCastBool(vf.Type)
			}
			for i := 0; i < t.NumField(); i++ {
				sf := t.Field(i)
				if sf.Name != "Valid" {
					return classifyCastBool(sf.Type)
				}
			}
		}
	}
	return castBoolBoolOrText
}

type castBoolNode struct {
	expr ast.Node
	kind castBoolKind
}

func (c castBoolNode) containsAggregate(d string) bool { return hasAggregateNode(c.expr, d) }

func (c castBoolNode) AppendSQL(w *ast.Writer) error {
	name := ""
	if w.Dialect() != nil {
		name = w.Dialect().Name()
	}
	if c.kind == castBoolTextOnly && (name == "mysql" || name == "sqlite") {
		typ := "TEXT"
		if name == "mysql" {
			typ = "CHAR"
		}
		w.WriteString("(LOWER(CAST(")
		w.Check(appendNode(w, c.expr))
		w.WriteString(" AS ")
		w.WriteString(typ)
		w.WriteString(")) IN ('true', 't', '1', 'yes', 'y', 'on'))")
		return nil
	}
	var typ string
	switch {
	case c.kind == castBoolFloat:
		switch name {
		case "mysql":
			typ = "DOUBLE"
		case "sqlite":
			typ = "REAL"
		default:
			typ = "DOUBLE PRECISION"
		}
	case c.kind == castBoolInt || name == "mysql" || name == "sqlite":
		switch name {
		case "mysql":
			typ = "SIGNED"
		case "sqlite":
			typ = "INTEGER"
		default:
			typ = "BIGINT"
		}
	default:
		w.WriteString("CAST(")
		w.Check(appendNode(w, c.expr))
		w.WriteString(" AS BOOLEAN)")
		return nil
	}
	w.WriteString("(CAST(")
	w.Check(appendNode(w, c.expr))
	w.WriteString(" AS ")
	w.WriteString(typ)
	w.WriteString(") <> 0)")
	return nil
}

type callNode struct {
	name string
	args []ast.Node
}

func (c callNode) containsAggregate(d string) bool {
	for _, a := range c.args {
		if hasAggregateNode(a, d) {
			return true
		}
	}
	return isAggregateFuncName(c.name)
}

func (c callNode) AppendSQL(w *ast.Writer) error {
	w.WriteString(c.name)
	w.WriteByte('(')
	for i, e := range c.args {
		if i > 0 {
			w.WriteString(", ")
		}
		w.Check(appendNode(w, e))
	}
	w.WriteByte(')')
	return nil
}

type castNode struct {
	expr       ast.Node
	pg, my, sq string
}

func (c castNode) containsAggregate(d string) bool { return hasAggregateNode(c.expr, d) }

func (c castNode) AppendSQL(w *ast.Writer) error {
	w.WriteString("CAST(")
	w.Check(appendNode(w, c.expr))
	typ := c.pg
	switch w.Dialect().Name() {
	case "mysql":
		typ = c.my
	case "sqlite":
		typ = c.sq
	}
	w.WriteString(" AS ")
	w.WriteString(typ)
	w.WriteByte(')')
	return nil
}

type caseBranch[V any] struct {
	cond BoolExpr
	then ast.Node
}

// CaseBuilder is immutable: When returns an independent branch of the CASE.
type CaseBuilder[V any] struct {
	branches []caseBranch[V]
	err      error
}

type caseNode[V any] struct {
	branches  []caseBranch[V]
	otherwise ast.Node
}

func (c *caseNode[V]) AppendSQL(w *ast.Writer) error {
	if c == nil {
		return errNilExpr
	}
	typed := w.Dialect().Name() == "postgresql" && c.onlyParams()
	w.WriteString("CASE")
	for _, branch := range c.branches {
		if isNoOp(branch.cond) {
			return fmt.Errorf("deform: CASE WHEN requires a non-empty condition; use deform.True() for an unconditional branch")
		}
		w.WriteString(" WHEN ")
		w.Check(appendNode(w, branch.cond))
		w.WriteString(" THEN ")
		w.Check(appendCaseResult(w, branch.then, typed))
	}
	if c.otherwise != nil {
		w.WriteString(" ELSE ")
		w.Check(appendCaseResult(w, c.otherwise, typed))
	}
	w.WriteString(" END")
	return nil
}

func appendCaseResult(w *ast.Writer, n ast.Node, typed bool) error {
	if typed {
		n, _ = typedParam(n)
	}
	return appendNode(w, n)
}

// onlyParams reports whether no result expression gives the CASE a type.
func (c *caseNode[V]) onlyParams() bool {
	for _, branch := range c.branches {
		if _, ok := branch.then.(boundParam); !ok {
			return false
		}
	}
	if c.otherwise == nil {
		return true
	}
	_, ok := c.otherwise.(boundParam)
	return ok
}

func (c *caseNode[V]) containsAggregate(d string) bool {
	if c == nil {
		return false
	}
	for _, branch := range c.branches {
		if hasAggregateNode(branch.cond, d) || hasAggregateNode(branch.then, d) {
			return true
		}
	}
	return c.otherwise != nil && hasAggregateNode(c.otherwise, d)
}
func (c *caseNode[V]) sameOrderNode(other ast.Node) bool {
	vb, ok := other.(*caseNode[V])
	if !ok || c == nil || vb == nil || len(c.branches) != len(vb.branches) || !sameOrderNode(c.otherwise, vb.otherwise) {
		return false
	}
	for i := range c.branches {
		if !sameOrderNode(c.branches[i].cond, vb.branches[i].cond) || !sameOrderNode(c.branches[i].then, vb.branches[i].then) {
			return false
		}
	}
	return true
}

func When[V any](cond BoolExpr, then Expr[V]) *CaseBuilder[V] {
	return &CaseBuilder[V]{branches: []caseBranch[V]{{cond: cond, then: unwrapExprNode(then)}}}
}
func (b *CaseBuilder[V]) When(cond BoolExpr, then Expr[V]) *CaseBuilder[V] {
	if b == nil {
		return &CaseBuilder[V]{err: errNilExpr}
	}
	if b.err != nil {
		return &CaseBuilder[V]{err: b.err}
	}
	return &CaseBuilder[V]{branches: append(ast.CloneSlice(b.branches), caseBranch[V]{cond: cond, then: unwrapExprNode(then)})}
}
func (b *CaseBuilder[V]) Else(expr Expr[V]) ScalarExpr[V] {
	if b == nil {
		return ScalarExpr[V]{node: errorNode{err: errNilExpr}}
	}
	if b.err != nil {
		return ScalarExpr[V]{node: errorNode{err: b.err}}
	}
	n, err := unwrapExpr(expr)
	if err != nil {
		return ScalarExpr[V]{node: errorNode{err: err}}
	}
	return b.end(n)
}
func (b *CaseBuilder[V]) End() ScalarExpr[V] { return b.end(nil) }
func (b *CaseBuilder[V]) end(otherwise ast.Node) ScalarExpr[V] {
	if b == nil {
		return ScalarExpr[V]{node: errorNode{err: errNilExpr}}
	}
	if b.err != nil {
		return ScalarExpr[V]{node: errorNode{err: b.err}}
	}
	return ScalarExpr[V]{node: &caseNode[V]{branches: b.branches, otherwise: otherwise}}
}

// Raw interpolates nodes and tables, binds ordinary values, and escapes ?? as ?.
func Raw[V any](tpl string, args ...any) ScalarExpr[V] {
	return ScalarExpr[V]{node: newRawNode(tpl, args)}
}
func RawCond(tpl string, args ...any) BoolExpr {
	return rawCondition{newRawNode(tpl, args)}
}

func newRawNode(tpl string, args []any) rawNode {
	if len(args) == 0 {
		return rawNode{tpl: tpl}
	}
	cloned := slices.Clone(args)
	for i, arg := range cloned {
		switch v := arg.(type) {
		case *SubQuery:
			if v == nil {
				cloned[i] = errorNode{err: errNilExpr}
			}
		case TableSource:
			norm := normalizeSource(v)
			if norm == nil {
				cloned[i] = errorNode{err: errNilExpr}
			} else {
				cloned[i] = norm
			}
		case ast.Node:
			cloned[i] = sanitizeNode(v)
		}
	}
	return rawNode{tpl: tpl, args: cloned}
}

type rawCondition struct{ rawNode }

func (rawCondition) boolNode() {}

type rawNode struct {
	tpl  string
	args []any
}

func (r rawNode) containsAggregate(d string) bool { return rawHasAggregate(r.tpl, r.args, d) }

func (r rawNode) appendOperandSQL(w *ast.Writer) error {
	w.WriteByte('(')
	w.Check(r.AppendSQL(w))
	w.WriteByte(')')
	return nil
}

func (rawNode) appendArg(w *ast.Writer, rawArg any) error {
	switch arg := rawArg.(type) {
	case *SubQuery:
		if arg == nil {
			return errNilExpr
		}
		if arg.cte || strings.TrimSpace(arg.TableAST().Name) != "" {
			w.Check(arg.AppendTableSQL(w))
		} else {
			w.Append(arg)
		}
	case *aliasNode:
		w.Check(appendProjected(w, arg))
	case ast.Node:
		w.Append(arg)
	case TableSource:
		if arg == nil {
			return errNilExpr
		}
		w.Check(arg.AppendTableSQL(w))
	default:
		w.AddArg(arg)
	}
	return nil
}

func countSimpleRawPlaceholders(tpl string) int {
	count := 0
	for rem := tpl; ; {
		i := strings.IndexByte(rem, '?')
		if i < 0 {
			return count
		}
		if i+1 < len(rem) && rem[i+1] == '?' {
			rem = rem[i+2:]
			continue
		}
		count++
		rem = rem[i+1:]
	}
}

func (r rawNode) appendSimple(w *ast.Writer) error {
	if countSimpleRawPlaceholders(r.tpl) != len(r.args) {
		return ErrRawArgMismatch
	}
	argIdx := 0
	for rem := r.tpl; ; {
		i := strings.IndexByte(rem, '?')
		if i < 0 {
			if rem != "" {
				w.WriteString(rem)
			}
			return nil
		}
		if i > 0 {
			w.WriteString(rem[:i])
		}
		if i+1 < len(rem) && rem[i+1] == '?' {
			w.WriteByte('?')
			rem = rem[i+2:]
			continue
		}
		if err := r.appendArg(w, r.args[argIdx]); err != nil {
			return err
		}
		argIdx++
		rem = rem[i+1:]
	}
}

func (r rawNode) AppendSQL(w *ast.Writer) error {
	// Fast-path plain templates with zero quotes, comments, brackets, or PG dollar-quotes.
	if !strings.ContainsAny(r.tpl, "'\"`-$#/[]") {
		return r.appendSimple(w)
	}
	dialectName := ""
	if w != nil && w.Dialect() != nil {
		dialectName = w.Dialect().Name()
	}
	count := countRawPlaceholders(r.tpl, dialectName)
	if count != len(r.args) {
		return ErrRawArgMismatch
	}
	argIndex := 0
	return scanRawSQL(r.tpl, dialectName, func(seg string) {
		w.WriteString(seg)
	}, func() {
		w.WriteByte('?')
	}, func() error {
		err := r.appendArg(w, r.args[argIndex])
		argIndex++
		return err
	})
}

func isRawIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '$'
}

func matchPGDollarTag(tpl string, start int) (string, bool) {
	if start+1 >= len(tpl) || tpl[start] != '$' {
		return "", false
	}
	if tpl[start+1] == '$' {
		return "$$", true
	}
	c := tpl[start+1]
	if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_') {
		return "", false
	}
	for j := start + 2; j < len(tpl); j++ {
		b := tpl[j]
		if b == '$' {
			return tpl[start : j+1], true
		}
		if !((b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_') {
			return "", false
		}
	}
	return "", false
}

func countRawPlaceholders(tpl, dialectName string) int {
	count := 0
	_ = scanRawSQL(tpl, dialectName, nil, nil, func() error {
		count++
		return nil
	})
	return count
}

func scanRawSQL(tpl, dialectName string, onLit func(string), onEscapedQ func(), onPlaceholder func() error) error {
	return scanRawCodeAndLiterals(tpl, dialectName, true, onLit, onEscapedQ, onPlaceholder)
}

// scanRawCodeAndLiterals lexes SQL literals, quoted identifiers, and comments so '?'
// inside them is skipped as literal text; when emitQuoted is false, only unquoted
// SQL code tokens are emitted to onLit (used by rawHasAggregate).
func scanRawCodeAndLiterals(tpl, dialectName string, emitQuoted bool, onLit func(string), onEscapedQ func(), onPlaceholder func() error) error {
	emitLit := func(s string) {
		if onLit != nil && s != "" {
			onLit(s)
		}
	}
	litStart := 0
	pg := dialectName == "postgresql"
	mysql := dialectName == "mysql"
	sqlite := dialectName == "sqlite"
	n := len(tpl)
	i := 0
	skipSection := func(start int, advance func()) {
		if !emitQuoted {
			emitLit(tpl[litStart:start])
			if onLit != nil {
				onLit(" ")
			}
		}
		advance()
		if !emitQuoted {
			litStart = i
		}
	}
	for i < n {
		switch b := tpl[i]; b {
		case '\'':
			allowBackslash := mysql || (pg && i > 0 && (tpl[i-1] == 'E' || tpl[i-1] == 'e') && (i == 1 || !isRawIdentChar(tpl[i-2])))
			skipSection(i, func() {
				i++
				for i < n {
					if allowBackslash && tpl[i] == '\\' {
						if i+1 < n {
							i += 2
						} else {
							i = n
						}
						continue
					}
					if tpl[i] == '\'' {
						i++
						if i < n && tpl[i] == '\'' {
							i++
							continue
						}
						break
					}
					i++
				}
			})
		case '"', '`':
			q := b
			allowBackslash := mysql && q == '"'
			skipSection(i, func() {
				i++
				for i < n {
					if allowBackslash && tpl[i] == '\\' {
						if i+1 < n {
							i += 2
						} else {
							i = n
						}
						continue
					}
					if tpl[i] == q {
						i++
						if i < n && tpl[i] == q {
							i++
							continue
						}
						break
					}
					i++
				}
			})
		case '[':
			if sqlite {
				skipSection(i, func() {
					i++
					for i < n && tpl[i] != ']' {
						i++
					}
					if i < n {
						i++
					}
				})
				continue
			}
			i++
		case '-':
			if i+1 < n && tpl[i+1] == '-' {
				skipSection(i, func() {
					i += 2
					for i < n && tpl[i] != '\n' {
						i++
					}
				})
				continue
			}
			i++
		case '#':
			if mysql {
				skipSection(i, func() {
					i++
					for i < n && tpl[i] != '\n' {
						i++
					}
				})
				continue
			}
			i++
		case '/':
			if i+1 < n && tpl[i+1] == '*' {
				skipSection(i, func() {
					i += 2
					depth := 1
					for i < n && depth > 0 {
						if pg && i+1 < n && tpl[i] == '/' && tpl[i+1] == '*' {
							depth++
							i += 2
							continue
						}
						if i+1 < n && tpl[i] == '*' && tpl[i+1] == '/' {
							depth--
							i += 2
							continue
						}
						i++
					}
				})
				continue
			}
			i++
		case '$':
			if pg && (i == 0 || !isRawIdentChar(tpl[i-1])) {
				if tag, ok := matchPGDollarTag(tpl, i); ok {
					skipSection(i, func() {
						if endRel := strings.Index(tpl[i+len(tag):], tag); endRel >= 0 {
							i += len(tag) + endRel + len(tag)
						} else {
							i = n
						}
					})
					continue
				}
			}
			i++
		case '?':
			emitLit(tpl[litStart:i])
			if i+1 < n && tpl[i+1] == '?' {
				if onEscapedQ != nil {
					onEscapedQ()
				}
				i += 2
			} else {
				if err := onPlaceholder(); err != nil {
					return err
				}
				i++
			}
			litStart = i
		default:
			i++
		}
	}
	emitLit(tpl[litStart:])
	return nil
}

// with returns an edited copy of an immutable builder.
func with[T any](q *T, edit func(*T)) *T {
	clone := *q
	edit(&clone)
	return &clone
}
