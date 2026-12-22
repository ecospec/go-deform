package deform

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"unique"

	"github.com/ecospec/go-deform/internal/ast"
)

// Node is a SQL AST fragment accepted by variadic clause builders such as
// GroupBy, DistinctOn, PartitionBy, SubSelect, and Exists.
type Node = ast.Node

// Expr is a SQL expression with a compile-time value type.
type Expr[V any] interface {
	Node
	exprType(V)
}

// NonNullExpr excludes NullCol[V] at compile time so Row.Get and Row.GetMap
// cannot accidentally scan nullable columns into non-nullable values.
type NonNullExpr[V any] interface {
	Expr[V]
	nonNullExpr()
}

type BoolExpr interface {
	Node
	boolNode()
}

// ColSubquery is implemented by a query projecting one column of V.
type ColSubquery[V any] interface {
	Node
	colSubqueryType(V)
}

// ScalarExpr carries the shared operators for columns and computed expressions.
type ScalarExpr[V any] struct{ node ast.Node }

func (ScalarExpr[V]) exprType(V)   {}
func (ScalarExpr[V]) nonNullExpr() {}
func (e ScalarExpr[V]) AppendSQL(w *ast.Writer) error {
	if e.node == nil {
		return errNilExpr
	}
	return e.node.AppendSQL(w)
}
func (e ScalarExpr[V]) appendOperandSQL(w *ast.Writer) error { return appendOperand(w, e.node) }
func (e ScalarExpr[V]) unwrapNode() ast.Node                 { return e.node }

type columnMeta struct {
	ident                ast.TableIdent
	handle               unique.Handle[ast.TableIdent]
	name                 string
	quotedDouble         string
	quotedBacktick       string
	sqlType              string // explicit db:"...,type:<sqltype>" annotation
	defaultPGType        string // inferred default PostgreSQL cast type from Go column type
	pk, auto, hasDefault bool
	override             ast.Node
}

func (m *columnMeta) pgCastType() string {
	if m == nil {
		return ""
	}
	if m.sqlType != "" {
		return m.sqlType
	}
	return m.defaultPGType
}

func (m *columnMeta) writeName(w *ast.Writer) {
	w.WritePreQuoted(m.name, m.quotedDouble, m.quotedBacktick)
}

func (m *columnMeta) AppendSQL(w *ast.Writer) error {
	if m == nil {
		return errUninitializedCol
	}
	if m.override != nil {
		return appendNode(w, m.override)
	}
	w.WriteColumnRefFast(m.ident, m.handle, m.name, m.quotedDouble, m.quotedBacktick)
	return nil
}

func (m *columnMeta) appendOperandSQL(w *ast.Writer) error {
	if m == nil {
		return errUninitializedCol
	}
	if m.override != nil {
		return m.appendOverrideOperandSQL(w)
	}
	w.WriteColumnRefFast(m.ident, m.handle, m.name, m.quotedDouble, m.quotedBacktick)
	return nil
}

func (m *columnMeta) appendOverrideOperandSQL(w *ast.Writer) error {
	return appendOperand(w, m.override)
}

// column holds a single pointer so Col, NullCol, and JSONCol satisfy Expr[V]
// and ast.Node as direct-interface values with zero heap allocation per call.
type column[V any] struct {
	meta *columnMeta
}

func (column[V]) exprType(V) {}
func (c column[V]) expr() ScalarExpr[V] {
	return ScalarExpr[V]{node: c.meta}
}
func (c column[V]) AppendSQL(w *ast.Writer) error        { return c.meta.AppendSQL(w) }
func (c column[V]) appendOperandSQL(w *ast.Writer) error { return c.meta.appendOperandSQL(w) }
func (c column[V]) unwrapNode() ast.Node                 { return c.meta }
func (c column[V]) orderColumn() (string, bool)          { return c.meta.orderColumn() }
func (m *columnMeta) orderColumn() (string, bool) {
	if m == nil {
		return "", false
	}
	return m.name, m.override == nil && m.name != ""
}
func (c *column[V]) setColumn(info columnMeta) {
	m := info
	c.meta = &m
}
func (c *column[V]) setColumnMetaPtr(m *columnMeta) {
	c.meta = m
}
func (c column[V]) columnMeta() *columnMeta { return c.meta }
func (c column[V]) columnInfo() columnMeta {
	if c.meta == nil {
		return columnMeta{}
	}
	return *c.meta
}
func (column[V]) inferredPGType() string { return defaultPGTypeFor[V]() }

const pgPackagePath = "github.com/ecospec/go-deform/pg"

func defaultPGTypeFor[V any]() string {
	var zero V
	return defaultPGType(zero, reflect.TypeFor[V]())
}

// defaultPGType names the PostgreSQL type for Go type rt; v is any value of it.
func defaultPGType(v any, rt reflect.Type) string {
	switch v.(type) {
	case int64, int:
		return "bigint"
	case int32:
		return "integer"
	case int16:
		return "smallint"
	case bool:
		return "boolean"
	case float64:
		return "double precision"
	case float32:
		return "real"
	case string:
		return "text"
	case []byte:
		return "bytea"
	case time.Time:
		return "timestamptz"
	}
	if rt.PkgPath() == pgPackagePath {
		switch rt.Name() {
		case "UUID":
			return "uuid"
		case "Date":
			return "date"
		case "Numeric":
			return "numeric"
		case "Time":
			return "time"
		case "Interval":
			return "interval"
		case "Inet":
			return "inet"
		case "CIDR":
			return "cidr"
		case "MacAddr":
			return "macaddr"
		}
	}
	switch rt.Kind() {
	case reflect.Int64, reflect.Int:
		return "bigint"
	case reflect.Int32:
		return "integer"
	case reflect.Int16:
		return "smallint"
	case reflect.Bool:
		return "boolean"
	case reflect.Float64:
		return "double precision"
	case reflect.Float32:
		return "real"
	case reflect.String:
		return "text"
	case reflect.Slice:
		if rt.Elem().Kind() == reflect.Uint8 {
			return "bytea"
		}
	}
	return ""
}

func (c column[V]) Eq(v V) BoolExpr                        { return c.expr().Eq(v) }
func (c column[V]) Neq(v V) BoolExpr                       { return c.expr().Neq(v) }
func (c column[V]) EqCol(rhs Expr[V]) BoolExpr             { return c.expr().EqCol(rhs) }
func (c column[V]) NeqCol(rhs Expr[V]) BoolExpr            { return c.expr().NeqCol(rhs) }
func (c column[V]) EqExpr(rhs Expr[V]) BoolExpr            { return c.expr().EqExpr(rhs) }
func (c column[V]) NeqExpr(rhs Expr[V]) BoolExpr           { return c.expr().NeqExpr(rhs) }
func (c column[V]) EqOpt(v *V) BoolExpr                    { return c.expr().EqOpt(v) }
func (c column[V]) Gt(v V) BoolExpr                        { return c.expr().Gt(v) }
func (c column[V]) Gte(v V) BoolExpr                       { return c.expr().Gte(v) }
func (c column[V]) Lt(v V) BoolExpr                        { return c.expr().Lt(v) }
func (c column[V]) Lte(v V) BoolExpr                       { return c.expr().Lte(v) }
func (c column[V]) GtExpr(rhs Expr[V]) BoolExpr            { return c.expr().GtExpr(rhs) }
func (c column[V]) GteExpr(rhs Expr[V]) BoolExpr           { return c.expr().GteExpr(rhs) }
func (c column[V]) LtExpr(rhs Expr[V]) BoolExpr            { return c.expr().LtExpr(rhs) }
func (c column[V]) LteExpr(rhs Expr[V]) BoolExpr           { return c.expr().LteExpr(rhs) }
func (c column[V]) Between(lo, hi V) BoolExpr              { return c.expr().Between(lo, hi) }
func (c column[V]) NotBetween(lo, hi V) BoolExpr           { return c.expr().NotBetween(lo, hi) }
func (c column[V]) BetweenExpr(lo, hi Expr[V]) BoolExpr    { return c.expr().BetweenExpr(lo, hi) }
func (c column[V]) NotBetweenExpr(lo, hi Expr[V]) BoolExpr { return c.expr().NotBetweenExpr(lo, hi) }
func (c column[V]) IsNull() BoolExpr                       { return c.expr().IsNull() }
func (c column[V]) IsNotNull() BoolExpr                    { return c.expr().IsNotNull() }
func (c column[V]) IsDistinctFrom(v V) BoolExpr            { return c.expr().IsDistinctFrom(v) }
func (c column[V]) IsNotDistinctFrom(v V) BoolExpr         { return c.expr().IsNotDistinctFrom(v) }
func (c column[V]) In(values ...V) BoolExpr                { return c.expr().In(values...) }
func (c column[V]) NotIn(values ...V) BoolExpr             { return c.expr().NotIn(values...) }
func (c column[V]) InSub(q ColSubquery[V]) BoolExpr        { return c.expr().InSub(q) }
func (c column[V]) NotInSub(q ColSubquery[V]) BoolExpr     { return c.expr().NotInSub(q) }
func (c column[V]) Like(pattern string) BoolExpr           { return c.expr().Like(pattern) }
func (c column[V]) NotLike(pattern string) BoolExpr        { return c.expr().NotLike(pattern) }
func (c column[V]) ILike(pattern string) BoolExpr          { return c.expr().ILike(pattern) }
func (c column[V]) LikeEscaped(pattern, escape string) BoolExpr {
	return c.expr().LikeEscaped(pattern, escape)
}
func (c column[V]) NotLikeEscaped(pattern, escape string) BoolExpr {
	return c.expr().NotLikeEscaped(pattern, escape)
}
func (c column[V]) ILikeEscaped(pattern, escape string) BoolExpr {
	return c.expr().ILikeEscaped(pattern, escape)
}
func (c column[V]) LikeContains(substr string) BoolExpr    { return c.expr().LikeContains(substr) }
func (c column[V]) ILikeContains(substr string) BoolExpr   { return c.expr().ILikeContains(substr) }
func (c column[V]) LikeExpr(pattern Expr[string]) BoolExpr { return c.expr().LikeExpr(pattern) }
func (c column[V]) NotLikeExpr(pattern Expr[string]) BoolExpr {
	return c.expr().NotLikeExpr(pattern)
}
func (c column[V]) ILikeExpr(pattern Expr[string]) BoolExpr { return c.expr().ILikeExpr(pattern) }
func (c column[V]) Add(v V) ScalarExpr[V]                   { return c.expr().Add(v) }
func (c column[V]) Sub(v V) ScalarExpr[V]                   { return c.expr().Sub(v) }
func (c column[V]) Mul(v V) ScalarExpr[V]                   { return c.expr().Mul(v) }
func (c column[V]) Div(v V) ScalarExpr[V]                   { return c.expr().Div(v) }
func (c column[V]) AddExpr(v Expr[V]) ScalarExpr[V]         { return c.expr().AddExpr(v) }
func (c column[V]) SubExpr(v Expr[V]) ScalarExpr[V]         { return c.expr().SubExpr(v) }
func (c column[V]) MulExpr(v Expr[V]) ScalarExpr[V]         { return c.expr().MulExpr(v) }
func (c column[V]) DivExpr(v Expr[V]) ScalarExpr[V]         { return c.expr().DivExpr(v) }
func (c column[V]) As(alias string) ScalarExpr[V]           { return c.expr().As(alias) }
func (c column[V]) Asc() OrderExpr                          { return c.expr().Asc() }
func (c column[V]) Desc() OrderExpr                         { return c.expr().Desc() }
func (c column[V]) AscNullsFirst() OrderExpr                { return c.expr().AscNullsFirst() }
func (c column[V]) DescNullsLast() OrderExpr                { return c.expr().DescNullsLast() }

// Col is a non-nullable column; NullCol preserves the same expression value type.
type Col[V any] struct{ column[V] }
type NullCol[V any] struct{ column[V] }

// JSONCol is a column containing a typed JSON value.
type JSONCol[T any] struct{ column[JSON[T]] }

func (Col[V]) nonNullExpr()               {}
func (JSONCol[T]) nonNullExpr()           {}
func (JSONCol[T]) inferredPGType() string { return "jsonb" }
func (NullCol[V]) nullableCol()           {}
func (JSONCol[T]) nullableCol()           {}

func (e ScalarExpr[V]) Eq(v V) BoolExpr  { return compareVal(e.node, " = ", v) }
func (e ScalarExpr[V]) Neq(v V) BoolExpr { return compareVal(e.node, " <> ", v) }
func (e ScalarExpr[V]) EqCol(rhs Expr[V]) BoolExpr {
	return compare(e.node, " = ", unwrapExprNode(rhs))
}
func (e ScalarExpr[V]) NeqCol(rhs Expr[V]) BoolExpr {
	return compare(e.node, " <> ", unwrapExprNode(rhs))
}
func (e ScalarExpr[V]) EqExpr(rhs Expr[V]) BoolExpr {
	return compare(e.node, " = ", unwrapExprNode(rhs))
}
func (e ScalarExpr[V]) NeqExpr(rhs Expr[V]) BoolExpr {
	return compare(e.node, " <> ", unwrapExprNode(rhs))
}
func (e ScalarExpr[V]) EqOpt(v *V) BoolExpr {
	if v == nil {
		return NoOpCond{}
	}
	return e.Eq(*v)
}
func (e ScalarExpr[V]) Gt(v V) BoolExpr  { return compareVal(e.node, " > ", v) }
func (e ScalarExpr[V]) Gte(v V) BoolExpr { return compareVal(e.node, " >= ", v) }
func (e ScalarExpr[V]) Lt(v V) BoolExpr  { return compareVal(e.node, " < ", v) }
func (e ScalarExpr[V]) Lte(v V) BoolExpr { return compareVal(e.node, " <= ", v) }
func (e ScalarExpr[V]) GtExpr(rhs Expr[V]) BoolExpr {
	return compare(e.node, " > ", unwrapExprNode(rhs))
}
func (e ScalarExpr[V]) GteExpr(rhs Expr[V]) BoolExpr {
	return compare(e.node, " >= ", unwrapExprNode(rhs))
}
func (e ScalarExpr[V]) LtExpr(rhs Expr[V]) BoolExpr {
	return compare(e.node, " < ", unwrapExprNode(rhs))
}
func (e ScalarExpr[V]) LteExpr(rhs Expr[V]) BoolExpr {
	return compare(e.node, " <= ", unwrapExprNode(rhs))
}
func (e ScalarExpr[V]) Between(lo, hi V) BoolExpr {
	return &betweenNode{lhs: e.node, op: " BETWEEN ", lo: lo, hi: hi}
}
func (e ScalarExpr[V]) NotBetween(lo, hi V) BoolExpr {
	return &betweenNode{lhs: e.node, op: " NOT BETWEEN ", lo: lo, hi: hi}
}
func (e ScalarExpr[V]) BetweenExpr(lo, hi Expr[V]) BoolExpr {
	return &betweenExprNode{lhs: e.node, op: " BETWEEN ", lo: unwrapExprNode(lo), hi: unwrapExprNode(hi)}
}
func (e ScalarExpr[V]) NotBetweenExpr(lo, hi Expr[V]) BoolExpr {
	return &betweenExprNode{lhs: e.node, op: " NOT BETWEEN ", lo: unwrapExprNode(lo), hi: unwrapExprNode(hi)}
}
func (e ScalarExpr[V]) IsNull() BoolExpr    { return &postfixNode{lhs: e.node, op: " IS NULL"} }
func (e ScalarExpr[V]) IsNotNull() BoolExpr { return &postfixNode{lhs: e.node, op: " IS NOT NULL"} }
func (e ScalarExpr[V]) IsDistinctFrom(v V) BoolExpr {
	return &distinctNode{lhs: e.node, val: v, negate: true}
}
func (e ScalarExpr[V]) IsNotDistinctFrom(v V) BoolExpr {
	return &distinctNode{lhs: e.node, val: v, negate: false}
}

type betweenNode struct {
	lhs    ast.Node
	op     string
	lo, hi any
}

func (*betweenNode) boolNode() {}
func (n *betweenNode) containsAggregate(d string) bool {
	return n != nil && hasAggregateNode(n.lhs, d)
}
func (n *betweenNode) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	w.Check(appendOperand(w, n.lhs))
	w.WriteString(n.op)
	w.AddArg(n.lo)
	w.WriteString(" AND ")
	w.AddArg(n.hi)
	return nil
}

type betweenExprNode struct {
	lhs    ast.Node
	op     string
	lo, hi ast.Node
}

func (*betweenExprNode) boolNode() {}
func (n *betweenExprNode) containsAggregate(d string) bool {
	return n != nil && (hasAggregateNode(n.lhs, d) || hasAggregateNode(n.lo, d) || hasAggregateNode(n.hi, d))
}
func (n *betweenExprNode) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	w.Check(appendOperand(w, n.lhs))
	w.WriteString(n.op)
	w.Check(appendOperand(w, n.lo))
	w.WriteString(" AND ")
	return appendOperand(w, n.hi)
}

type postfixNode struct {
	lhs ast.Node
	op  string
}

func (*postfixNode) boolNode() {}
func (n *postfixNode) containsAggregate(d string) bool {
	return n != nil && hasAggregateNode(n.lhs, d)
}
func (n *postfixNode) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	w.Check(appendOperand(w, n.lhs))
	w.WriteString(n.op)
	return nil
}

type distinctNode struct {
	lhs    ast.Node
	val    any
	negate bool
}

func (*distinctNode) boolNode() {}
func (n *distinctNode) containsAggregate(d string) bool {
	return n != nil && hasAggregateNode(n.lhs, d)
}
func (n *distinctNode) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	op, mysql := " IS NOT DISTINCT FROM ", w.Dialect().Name() == "mysql"
	if mysql {
		op = " <=> "
	} else if n.negate {
		op = " IS DISTINCT FROM "
	}
	if mysql && n.negate {
		w.WriteString("NOT (")
	}
	w.Check(appendOperand(w, n.lhs))
	w.WriteString(op)
	w.AddArg(n.val)
	if mysql && n.negate {
		w.WriteByte(')')
	}
	return nil
}

type inSmallNode[V any] struct {
	lhs    ast.Node
	negate bool
	n      uint8
	values [8]V
}

func (*inSmallNode[V]) boolNode() {}
func (n *inSmallNode[V]) containsAggregate(d string) bool {
	return n != nil && hasAggregateNode(n.lhs, d)
}
func (n *inSmallNode[V]) sameOrderNode(other ast.Node) bool {
	vb, ok := other.(*inSmallNode[V])
	if !ok || n == nil || vb == nil || n.negate != vb.negate || n.n != vb.n || !sameOrderNode(n.lhs, vb.lhs) {
		return false
	}
	for i := uint8(0); i < n.n; i++ {
		if !sameArg(n.values[i], vb.values[i]) {
			return false
		}
	}
	return true
}
func (n *inSmallNode[V]) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	return appendInValues(w, n.lhs, n.negate, n.values[:n.n])
}

type inSliceNode[V any] struct {
	lhs    ast.Node
	negate bool
	values []V
}

func (*inSliceNode[V]) boolNode() {}
func (n *inSliceNode[V]) containsAggregate(d string) bool {
	return n != nil && hasAggregateNode(n.lhs, d)
}
func (n *inSliceNode[V]) sameOrderNode(other ast.Node) bool {
	vb, ok := other.(*inSliceNode[V])
	if !ok || n == nil || vb == nil || n.negate != vb.negate || len(n.values) != len(vb.values) || !sameOrderNode(n.lhs, vb.lhs) {
		return false
	}
	for i := range n.values {
		if !sameArg(n.values[i], vb.values[i]) {
			return false
		}
	}
	return true
}
func (n *inSliceNode[V]) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	return appendInValues(w, n.lhs, n.negate, n.values)
}

func appendInValues[V any](w *ast.Writer, lhs ast.Node, negate bool, values []V) error {
	w.Check(appendOperand(w, lhs))
	if negate {
		w.WriteString(" NOT IN (")
	} else {
		w.WriteString(" IN (")
	}
	for i, v := range values {
		if i > 0 {
			w.WriteString(", ")
		}
		w.AddArg(v)
	}
	w.WriteByte(')')
	return nil
}

// In builds an IN predicate. An empty list yields False() (1 = 0).
func (e ScalarExpr[V]) In(values ...V) BoolExpr { return e.inValues(false, values) }

// NotIn builds a NOT IN predicate. Following SQL vacuous truth semantics, an
// empty list yields True() (1 = 1); chain IsNotNull() when NULL rows must be excluded.
func (e ScalarExpr[V]) NotIn(values ...V) BoolExpr { return e.inValues(true, values) }
func (e ScalarExpr[V]) inValues(negate bool, values []V) BoolExpr {
	if len(values) == 0 {
		if negate {
			return True()
		}
		return False()
	}
	if len(values) <= 8 {
		n := &inSmallNode[V]{lhs: e.node, negate: negate, n: uint8(len(values))}
		copy(n.values[:], values)
		return n
	}
	return &inSliceNode[V]{lhs: e.node, negate: negate, values: slices.Clone(values)}
}

type inSubNode struct {
	lhs    ast.Node
	negate bool
	sub    ast.Node
}

func (*inSubNode) boolNode() {}
func (n *inSubNode) containsAggregate(d string) bool {
	return n != nil && hasAggregateNode(n.lhs, d)
}
func (n *inSubNode) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	w.Check(appendOperand(w, n.lhs))
	if n.negate {
		w.WriteString(" NOT IN (")
	} else {
		w.WriteString(" IN (")
	}
	w.Check(appendNode(w, n.sub))
	w.WriteByte(')')
	return nil
}

func (e ScalarExpr[V]) InSub(q ColSubquery[V]) BoolExpr {
	return &inSubNode{lhs: e.node, sub: unwrapSubquery(q)}
}
func (e ScalarExpr[V]) NotInSub(q ColSubquery[V]) BoolExpr {
	return &inSubNode{lhs: e.node, negate: true, sub: unwrapSubquery(q)}
}
func (e ScalarExpr[V]) Like(pattern string) BoolExpr { return compareVal(e.node, " LIKE ", pattern) }
func (e ScalarExpr[V]) NotLike(pattern string) BoolExpr {
	return compareVal(e.node, " NOT LIKE ", pattern)
}
func (e ScalarExpr[V]) LikeExpr(pattern Expr[string]) BoolExpr {
	return compare(e.node, " LIKE ", unwrapExprNode(pattern))
}
func (e ScalarExpr[V]) NotLikeExpr(pattern Expr[string]) BoolExpr {
	return compare(e.node, " NOT LIKE ", unwrapExprNode(pattern))
}

type ilikeNode struct {
	lhs     ast.Node
	pattern string
}

func (*ilikeNode) boolNode() {}
func (n *ilikeNode) containsAggregate(d string) bool {
	return n != nil && hasAggregateNode(n.lhs, d)
}
func (n *ilikeNode) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	if w.Dialect().SupportsILike() {
		w.Check(appendOperand(w, n.lhs))
		w.WriteString(" ILIKE ")
		w.AddArg(n.pattern)
		return nil
	}
	w.WriteString("LOWER(")
	w.Check(appendNode(w, n.lhs))
	w.WriteString(") LIKE LOWER(")
	w.AddArg(n.pattern)
	w.WriteByte(')')
	return nil
}

type ilikeExprNode struct {
	lhs     ast.Node
	pattern ast.Node
}

func (*ilikeExprNode) boolNode() {}
func (n *ilikeExprNode) containsAggregate(d string) bool {
	return n != nil && (hasAggregateNode(n.lhs, d) || hasAggregateNode(n.pattern, d))
}
func (n *ilikeExprNode) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	if w.Dialect().SupportsILike() {
		w.Check(appendOperand(w, n.lhs))
		w.WriteString(" ILIKE ")
		return appendOperand(w, n.pattern)
	}
	w.WriteString("LOWER(")
	w.Check(appendNode(w, n.lhs))
	w.WriteString(") LIKE LOWER(")
	w.Check(appendNode(w, n.pattern))
	w.WriteByte(')')
	return nil
}

// EscapeLike escapes !, %, and _ with ! so user strings match literally when
// combined with LikeEscaped(..., "!") or ILikeEscaped(..., "!").
func EscapeLike(s string) string {
	if !strings.ContainsAny(s, "!%_") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 4)
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '!', '%', '_':
			b.WriteByte('!')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

type likeEscapedNode struct {
	lhs     ast.Node
	pattern string
	escape  string
	negate  bool
	ilike   bool
}

func (*likeEscapedNode) boolNode() {}
func (n *likeEscapedNode) containsAggregate(d string) bool {
	return n != nil && hasAggregateNode(n.lhs, d)
}
func (n *likeEscapedNode) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	if utf8.RuneCountInString(n.escape) != 1 || strings.IndexByte(n.escape, 0) >= 0 {
		return fmt.Errorf("deform: LIKE escape must be a single non-NUL character")
	}
	fold := n.ilike && !w.Dialect().SupportsILike()
	pattern := n.pattern
	esc := n.escape
	if fold {
		lower := strings.ToLower(esc)
		upper := strings.ToUpper(esc)
		if utf8.RuneCountInString(lower) != 1 {
			return fmt.Errorf("deform: LIKE escape cannot be folded to a single character")
		}
		// Any cased letter (e.g. 'A' or 'a') collides with its opposite-case literal under LOWER().
		if upper != lower {
			pattern = rewriteEscapedLikePattern(pattern, esc, '!')
			esc = "!"
		}
	}
	if fold {
		w.WriteString("LOWER(")
		w.Check(appendNode(w, n.lhs))
		w.WriteString(") LIKE LOWER(")
	} else {
		w.Check(appendOperand(w, n.lhs))
		switch {
		case n.ilike:
			w.WriteString(" ILIKE ")
		case n.negate:
			w.WriteString(" NOT LIKE ")
		default:
			w.WriteString(" LIKE ")
		}
	}
	w.AddArg(pattern)
	if fold {
		w.WriteByte(')')
	}
	w.WriteString(" ESCAPE '")
	switch esc {
	case "'":
		w.WriteString("''")
	case `\`:
		if w.Dialect().Name() == "mysql" {
			w.WriteString(`\\`)
		} else {
			w.WriteByte('\\')
		}
	default:
		w.WriteString(esc)
	}
	w.WriteByte('\'')
	return nil
}

func rewriteEscapedLikePattern(pattern, oldEsc string, newEsc rune) string {
	oldRune, _ := utf8.DecodeRuneInString(oldEsc)
	var b strings.Builder
	b.Grow(len(pattern) + 4)
	for i := 0; i < len(pattern); {
		r, width := utf8.DecodeRuneInString(pattern[i:])
		i += width
		if r == oldRune {
			if i >= len(pattern) {
				// Preserve trailing unpaired escape behavior.
				b.WriteRune(newEsc)
				break
			}
			nextR, nextW := utf8.DecodeRuneInString(pattern[i:])
			i += nextW
			if nextR == '%' || nextR == '_' || nextR == newEsc {
				b.WriteRune(newEsc)
			}
			b.WriteRune(nextR)
			continue
		}
		if r == newEsc {
			b.WriteRune(newEsc)
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (e ScalarExpr[V]) ILike(pattern string) BoolExpr {
	return &ilikeNode{lhs: e.node, pattern: pattern}
}
func (e ScalarExpr[V]) ILikeExpr(pattern Expr[string]) BoolExpr {
	return &ilikeExprNode{lhs: e.node, pattern: unwrapExprNode(pattern)}
}
func (e ScalarExpr[V]) LikeEscaped(pattern, escape string) BoolExpr {
	return &likeEscapedNode{lhs: e.node, pattern: pattern, escape: escape}
}
func (e ScalarExpr[V]) NotLikeEscaped(pattern, escape string) BoolExpr {
	return &likeEscapedNode{lhs: e.node, pattern: pattern, escape: escape, negate: true}
}
func (e ScalarExpr[V]) ILikeEscaped(pattern, escape string) BoolExpr {
	return &likeEscapedNode{lhs: e.node, pattern: pattern, escape: escape, ilike: true}
}
func (e ScalarExpr[V]) LikeContains(substr string) BoolExpr {
	return e.LikeEscaped("%"+EscapeLike(substr)+"%", "!")
}
func (e ScalarExpr[V]) ILikeContains(substr string) BoolExpr {
	return e.ILikeEscaped("%"+EscapeLike(substr)+"%", "!")
}

type arithNode struct {
	lhs ast.Node
	op  string
	rhs ast.Node
}

func (n *arithNode) containsAggregate(d string) bool {
	return n != nil && (hasAggregateNode(n.lhs, d) || hasAggregateNode(n.rhs, d))
}
func (n *arithNode) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	w.WriteByte('(')
	w.Check(appendOperand(w, n.lhs))
	w.WriteString(n.op)
	w.Check(appendOperand(w, n.rhs))
	w.WriteByte(')')
	return nil
}

type arithValNode struct {
	lhs ast.Node
	op  string
	val any
}

func (n *arithValNode) containsAggregate(d string) bool {
	return n != nil && hasAggregateNode(n.lhs, d)
}
func (n *arithValNode) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	w.WriteByte('(')
	w.Check(appendOperand(w, n.lhs))
	w.WriteString(n.op)
	w.AddArg(n.val)
	w.WriteByte(')')
	return nil
}

func (e ScalarExpr[V]) Add(v V) ScalarExpr[V] {
	return ScalarExpr[V]{node: &arithValNode{lhs: e.node, op: " + ", val: v}}
}
func (e ScalarExpr[V]) Sub(v V) ScalarExpr[V] {
	return ScalarExpr[V]{node: &arithValNode{lhs: e.node, op: " - ", val: v}}
}
func (e ScalarExpr[V]) Mul(v V) ScalarExpr[V] {
	return ScalarExpr[V]{node: &arithValNode{lhs: e.node, op: " * ", val: v}}
}
func (e ScalarExpr[V]) Div(v V) ScalarExpr[V] {
	return ScalarExpr[V]{node: &arithValNode{lhs: e.node, op: " / ", val: v}}
}
func (e ScalarExpr[V]) AddExpr(v Expr[V]) ScalarExpr[V] {
	return ScalarExpr[V]{node: &arithNode{lhs: e.node, op: " + ", rhs: unwrapExprNode(v)}}
}
func (e ScalarExpr[V]) SubExpr(v Expr[V]) ScalarExpr[V] {
	return ScalarExpr[V]{node: &arithNode{lhs: e.node, op: " - ", rhs: unwrapExprNode(v)}}
}
func (e ScalarExpr[V]) MulExpr(v Expr[V]) ScalarExpr[V] {
	return ScalarExpr[V]{node: &arithNode{lhs: e.node, op: " * ", rhs: unwrapExprNode(v)}}
}
func (e ScalarExpr[V]) DivExpr(v Expr[V]) ScalarExpr[V] {
	return ScalarExpr[V]{node: &arithNode{lhs: e.node, op: " / ", rhs: unwrapExprNode(v)}}
}

type aliasNode struct {
	expr           ast.Node
	alias          string
	quotedDouble   string
	quotedBacktick string
}

func (n *aliasNode) containsAggregate(d string) bool {
	return n != nil && hasAggregateNode(n.expr, d)
}

// AppendSQL emits the aliased expression alone: only a projection can declare
// the alias, which appendProjection does.
func (n *aliasNode) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	return appendNode(w, n.expr)
}
func (n *aliasNode) appendOperandSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	return appendOperand(w, n.expr)
}
func (n *aliasNode) appendName(w *ast.Writer) {
	w.WritePreQuoted(n.alias, n.quotedDouble, n.quotedBacktick)
}

// As assigns a projection alias, quoted by the active dialect. The result can be
// reused outside the projection: ORDER BY and DISTINCT ON refer to the projected
// alias, GROUP BY to its position, and other clauses repeat the expression.
func (e ScalarExpr[V]) As(alias string) ScalarExpr[V] {
	if strings.TrimSpace(alias) == "" {
		return ScalarExpr[V]{node: errorNode{err: fmt.Errorf("deform: column alias must be nonempty")}}
	}
	if strings.IndexByte(alias, 0) >= 0 {
		return ScalarExpr[V]{node: errorNode{err: errNULIdentifier}}
	}
	expr := e.node
	if inner, ok := expr.(*aliasNode); ok && inner != nil {
		expr = inner.expr // The new alias replaces the old one.
	}
	return ScalarExpr[V]{node: &aliasNode{
		expr:           expr,
		alias:          alias,
		quotedDouble:   ast.QuoteIdent('"', alias),
		quotedBacktick: ast.QuoteIdent('`', alias),
	}}
}

// OrderExpr is an expression with ordering and optional NULL placement.
type OrderExpr struct {
	expr             ast.Node
	direction, nulls string
	usingOp          string
}

func (e ScalarExpr[V]) Asc() OrderExpr  { return OrderExpr{expr: e.node, direction: " ASC"} }
func (e ScalarExpr[V]) Desc() OrderExpr { return OrderExpr{expr: e.node, direction: " DESC"} }
func (e ScalarExpr[V]) AscNullsFirst() OrderExpr {
	return OrderExpr{expr: e.node, direction: " ASC", nulls: " NULLS FIRST"}
}
func (e ScalarExpr[V]) DescNullsLast() OrderExpr {
	return OrderExpr{expr: e.node, direction: " DESC", nulls: " NULLS LAST"}
}
func (o OrderExpr) NullsFirst() OrderExpr {
	o.nulls = " NULLS FIRST"
	return o
}
func (o OrderExpr) NullsLast() OrderExpr {
	o.nulls = " NULLS LAST"
	return o
}
func (o OrderExpr) Using(op string) OrderExpr {
	if !isValidPGOperator(op) {
		o.expr = errorNode{err: fmt.Errorf("deform: invalid ORDER BY USING operator %q", op)}
		o.usingOp = ""
		o.direction = ""
		return o
	}
	o.usingOp = op
	o.direction = ""
	return o
}
func isValidPGOperator(op string) bool {
	if op == "" || strings.Contains(op, "--") || strings.Contains(op, "/*") || strings.Contains(op, "*/") {
		return false
	}
	for i := 0; i < len(op); i++ {
		switch op[i] {
		case '+', '-', '*', '/', '<', '>', '=', '~', '!', '@', '#', '%', '^', '&', '|', '`', '?':
		default:
			return false
		}
	}
	return true
}
func (o OrderExpr) AppendSQL(w *ast.Writer) error {
	if o.expr == nil {
		return errNilExpr
	}
	if o.usingOp != "" {
		if w.Dialect().Name() != "postgresql" {
			return ErrUnsupportedByDialect
		}
		w.Check(appendNode(w, o.expr))
		w.WriteString(" USING ")
		w.WriteString(o.usingOp)
		if o.nulls != "" {
			w.WriteString(o.nulls)
		}
		return nil
	}
	if o.nulls != "" && w.Dialect().Name() == "mysql" {
		// MySQL defaults are ASC NULLS FIRST and DESC NULLS LAST.
		asc := o.direction == "" || o.direction == " ASC"
		if asc && o.nulls == " NULLS LAST" {
			w.WriteByte('(')
			w.Check(appendOperand(w, o.expr))
			w.WriteString(" IS NULL) ASC, ")
			w.Check(appendNode(w, o.expr))
			w.WriteString(" ASC")
			return nil
		}
		if !asc && o.nulls == " NULLS FIRST" {
			w.WriteByte('(')
			w.Check(appendOperand(w, o.expr))
			w.WriteString(" IS NOT NULL) ASC, ")
			w.Check(appendNode(w, o.expr))
			w.WriteString(" DESC")
			return nil
		}
		w.Check(appendNode(w, o.expr))
		w.WriteString(o.direction)
		return nil
	}
	w.Check(appendNode(w, o.expr))
	w.WriteString(o.direction)
	if o.nulls != "" {
		w.WriteString(o.nulls)
	}
	return nil
}
