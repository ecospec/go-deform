package deform

import (
	"slices"
	"unique"

	"github.com/go-deform/deform/internal/ast"
)

// Expr is a SQL expression with a compile-time value type.
type Expr[V any] interface {
	ast.Node
	exprType(V)
}
type BoolExpr interface {
	ast.Node
	boolNode()
}

// ColSubquery is implemented by a query projecting one column of V.
type ColSubquery[V any] interface {
	ast.Node
	colSubqueryType(V)
}

// ScalarExpr carries the shared operators for columns and computed expressions.
type ScalarExpr[V any] struct{ node ast.Node }

func (ScalarExpr[V]) exprType(V)                             {}
func (e ScalarExpr[V]) AppendSQL(w *ast.Writer) error        { return e.node.AppendSQL(w) }
func (e ScalarExpr[V]) appendOperandSQL(w *ast.Writer) error { return appendOperand(w, e.node) }

type columnMeta struct {
	ident                ast.TableIdent
	handle               unique.Handle[ast.TableIdent]
	name                 string
	pk, auto, hasDefault bool
	override             ast.Node
}

func (m *columnMeta) AppendSQL(w *ast.Writer) error {
	if m == nil {
		return nil
	}
	if m.override != nil {
		return m.override.AppendSQL(w)
	}
	w.WriteColumnRef(m.ident, m.name)
	return nil
}

func (m *columnMeta) appendOperandSQL(w *ast.Writer) error {
	if m == nil {
		return nil
	}
	if m.override != nil {
		return appendOperand(w, m.override)
	}
	return m.AppendSQL(w)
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
func (c column[V]) columnInfo() columnMeta {
	if c.meta == nil {
		return columnMeta{}
	}
	return *c.meta
}

func (c column[V]) Eq(v V) BoolExpr                    { return c.expr().Eq(v) }
func (c column[V]) Neq(v V) BoolExpr                   { return c.expr().Neq(v) }
func (c column[V]) EqCol(rhs Expr[V]) BoolExpr         { return c.expr().EqCol(rhs) }
func (c column[V]) NeqCol(rhs Expr[V]) BoolExpr        { return c.expr().NeqCol(rhs) }
func (c column[V]) EqOpt(v *V) BoolExpr                { return c.expr().EqOpt(v) }
func (c column[V]) Gt(v V) BoolExpr                    { return c.expr().Gt(v) }
func (c column[V]) Gte(v V) BoolExpr                   { return c.expr().Gte(v) }
func (c column[V]) Lt(v V) BoolExpr                    { return c.expr().Lt(v) }
func (c column[V]) Lte(v V) BoolExpr                   { return c.expr().Lte(v) }
func (c column[V]) GtExpr(rhs Expr[V]) BoolExpr        { return c.expr().GtExpr(rhs) }
func (c column[V]) GteExpr(rhs Expr[V]) BoolExpr       { return c.expr().GteExpr(rhs) }
func (c column[V]) LtExpr(rhs Expr[V]) BoolExpr        { return c.expr().LtExpr(rhs) }
func (c column[V]) LteExpr(rhs Expr[V]) BoolExpr       { return c.expr().LteExpr(rhs) }
func (c column[V]) Between(lo, hi V) BoolExpr          { return c.expr().Between(lo, hi) }
func (c column[V]) NotBetween(lo, hi V) BoolExpr       { return c.expr().NotBetween(lo, hi) }
func (c column[V]) IsNull() BoolExpr                   { return c.expr().IsNull() }
func (c column[V]) IsNotNull() BoolExpr                { return c.expr().IsNotNull() }
func (c column[V]) IsDistinctFrom(v V) BoolExpr        { return c.expr().IsDistinctFrom(v) }
func (c column[V]) IsNotDistinctFrom(v V) BoolExpr     { return c.expr().IsNotDistinctFrom(v) }
func (c column[V]) In(values ...V) BoolExpr            { return c.expr().In(values...) }
func (c column[V]) NotIn(values ...V) BoolExpr         { return c.expr().NotIn(values...) }
func (c column[V]) InSub(q ColSubquery[V]) BoolExpr    { return c.expr().InSub(q) }
func (c column[V]) NotInSub(q ColSubquery[V]) BoolExpr { return c.expr().NotInSub(q) }
func (c column[V]) Like(pattern string) BoolExpr       { return c.expr().Like(pattern) }
func (c column[V]) NotLike(pattern string) BoolExpr    { return c.expr().NotLike(pattern) }
func (c column[V]) ILike(pattern string) BoolExpr      { return c.expr().ILike(pattern) }
func (c column[V]) Add(v V) ScalarExpr[V]              { return c.expr().Add(v) }
func (c column[V]) Sub(v V) ScalarExpr[V]              { return c.expr().Sub(v) }
func (c column[V]) Mul(v V) ScalarExpr[V]              { return c.expr().Mul(v) }
func (c column[V]) Div(v V) ScalarExpr[V]              { return c.expr().Div(v) }
func (c column[V]) AddExpr(v Expr[V]) ScalarExpr[V]    { return c.expr().AddExpr(v) }
func (c column[V]) SubExpr(v Expr[V]) ScalarExpr[V]    { return c.expr().SubExpr(v) }
func (c column[V]) MulExpr(v Expr[V]) ScalarExpr[V]    { return c.expr().MulExpr(v) }
func (c column[V]) DivExpr(v Expr[V]) ScalarExpr[V]    { return c.expr().DivExpr(v) }
func (c column[V]) As(alias string) ScalarExpr[V]      { return c.expr().As(alias) }
func (c column[V]) Asc() OrderExpr                     { return c.expr().Asc() }
func (c column[V]) Desc() OrderExpr                    { return c.expr().Desc() }
func (c column[V]) AscNullsFirst() OrderExpr           { return c.expr().AscNullsFirst() }
func (c column[V]) DescNullsLast() OrderExpr           { return c.expr().DescNullsLast() }

// Col is a non-nullable column; NullCol preserves the same expression value type.
type Col[V any] struct{ column[V] }
type NullCol[V any] struct{ column[V] }

// JSONCol is a column containing a typed JSON value.
type JSONCol[T any] struct{ column[JSON[T]] }

func (NullCol[V]) nullableCol() {}
func (JSONCol[T]) nullableCol() {}

func (e ScalarExpr[V]) Eq(v V) BoolExpr             { return compare(e.node, " = ", Val(v).node) }
func (e ScalarExpr[V]) Neq(v V) BoolExpr            { return compare(e.node, " <> ", Val(v).node) }
func (e ScalarExpr[V]) EqCol(rhs Expr[V]) BoolExpr  { return compare(e.node, " = ", rhs) }
func (e ScalarExpr[V]) NeqCol(rhs Expr[V]) BoolExpr { return compare(e.node, " <> ", rhs) }
func (e ScalarExpr[V]) EqOpt(v *V) BoolExpr {
	if v == nil {
		return NoOpCond{}
	}
	return e.Eq(*v)
}
func (e ScalarExpr[V]) Gt(v V) BoolExpr              { return compare(e.node, " > ", Val(v).node) }
func (e ScalarExpr[V]) Gte(v V) BoolExpr             { return compare(e.node, " >= ", Val(v).node) }
func (e ScalarExpr[V]) Lt(v V) BoolExpr              { return compare(e.node, " < ", Val(v).node) }
func (e ScalarExpr[V]) Lte(v V) BoolExpr             { return compare(e.node, " <= ", Val(v).node) }
func (e ScalarExpr[V]) GtExpr(rhs Expr[V]) BoolExpr  { return compare(e.node, " > ", rhs) }
func (e ScalarExpr[V]) GteExpr(rhs Expr[V]) BoolExpr { return compare(e.node, " >= ", rhs) }
func (e ScalarExpr[V]) LtExpr(rhs Expr[V]) BoolExpr  { return compare(e.node, " < ", rhs) }
func (e ScalarExpr[V]) LteExpr(rhs Expr[V]) BoolExpr { return compare(e.node, " <= ", rhs) }
func (e ScalarExpr[V]) Between(lo, hi V) BoolExpr    { return e.between(lo, hi, " BETWEEN ") }
func (e ScalarExpr[V]) NotBetween(lo, hi V) BoolExpr { return e.between(lo, hi, " NOT BETWEEN ") }
func (e ScalarExpr[V]) between(lo, hi V, op string) BoolExpr {
	return boolSQL(func(w *ast.Writer) error {
		w.Check(appendOperand(w, e.node))
		w.WriteString(op)
		w.AddArg(lo)
		w.WriteString(" AND ")
		w.AddArg(hi)
		return nil
	})
}
func (e ScalarExpr[V]) IsNull() BoolExpr {
	return boolSQL(func(w *ast.Writer) error {
		w.Check(appendOperand(w, e.node))
		w.WriteString(" IS NULL")
		return nil
	})
}
func (e ScalarExpr[V]) IsNotNull() BoolExpr {
	return boolSQL(func(w *ast.Writer) error {
		w.Check(appendOperand(w, e.node))
		w.WriteString(" IS NOT NULL")
		return nil
	})
}
func (e ScalarExpr[V]) IsDistinctFrom(v V) BoolExpr    { return e.distinct(v, true) }
func (e ScalarExpr[V]) IsNotDistinctFrom(v V) BoolExpr { return e.distinct(v, false) }
func (e ScalarExpr[V]) distinct(v V, negate bool) BoolExpr {
	return boolSQL(func(w *ast.Writer) error {
		op, mysql := " IS NOT DISTINCT FROM ", w.Dialect().Name() == "mysql"
		if mysql {
			op = " <=> "
		} else if negate {
			op = " IS DISTINCT FROM "
		}
		if mysql && negate {
			w.WriteString("NOT (")
		}
		w.Check(appendOperand(w, e.node))
		w.WriteString(op)
		w.AddArg(v)
		if mysql && negate {
			w.WriteByte(')')
		}
		return nil
	})
}
func (e ScalarExpr[V]) In(values ...V) BoolExpr    { return e.inValues(false, values) }
func (e ScalarExpr[V]) NotIn(values ...V) BoolExpr { return e.inValues(true, values) }
func (e ScalarExpr[V]) inValues(negate bool, values []V) BoolExpr {
	if len(values) == 0 {
		if negate {
			return True()
		}
		return False()
	}
	values = slices.Clone(values)
	return boolSQL(func(w *ast.Writer) error {
		w.Check(appendOperand(w, e.node))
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
	})
}
func (e ScalarExpr[V]) InSub(q ColSubquery[V]) BoolExpr    { return e.inSub(q, false) }
func (e ScalarExpr[V]) NotInSub(q ColSubquery[V]) BoolExpr { return e.inSub(q, true) }
func (e ScalarExpr[V]) inSub(q ColSubquery[V], negate bool) BoolExpr {
	return boolSQL(func(w *ast.Writer) error {
		w.Check(appendOperand(w, e.node))
		if negate {
			w.WriteString(" NOT IN (")
		} else {
			w.WriteString(" IN (")
		}
		w.Append(q)
		w.WriteByte(')')
		return nil
	})
}
func (e ScalarExpr[V]) Like(pattern string) BoolExpr {
	return compare(e.node, " LIKE ", Val(pattern).node)
}
func (e ScalarExpr[V]) NotLike(pattern string) BoolExpr {
	return compare(e.node, " NOT LIKE ", Val(pattern).node)
}
func (e ScalarExpr[V]) ILike(pattern string) BoolExpr {
	return boolSQL(func(w *ast.Writer) error {
		if w.Dialect().SupportsILike() {
			w.Check(appendOperand(w, e.node))
			w.WriteString(" ILIKE ")
			w.AddArg(pattern)
			return nil
		}
		w.WriteString("LOWER(")
		w.Check(e.AppendSQL(w))
		w.WriteString(") LIKE LOWER(")
		w.AddArg(pattern)
		w.WriteByte(')')
		return nil
	})
}
func (e ScalarExpr[V]) Add(v V) ScalarExpr[V]           { return e.arithmetic(" + ", Val(v).node) }
func (e ScalarExpr[V]) Sub(v V) ScalarExpr[V]           { return e.arithmetic(" - ", Val(v).node) }
func (e ScalarExpr[V]) Mul(v V) ScalarExpr[V]           { return e.arithmetic(" * ", Val(v).node) }
func (e ScalarExpr[V]) Div(v V) ScalarExpr[V]           { return e.arithmetic(" / ", Val(v).node) }
func (e ScalarExpr[V]) AddExpr(v Expr[V]) ScalarExpr[V] { return e.arithmetic(" + ", v) }
func (e ScalarExpr[V]) SubExpr(v Expr[V]) ScalarExpr[V] { return e.arithmetic(" - ", v) }
func (e ScalarExpr[V]) MulExpr(v Expr[V]) ScalarExpr[V] { return e.arithmetic(" * ", v) }
func (e ScalarExpr[V]) DivExpr(v Expr[V]) ScalarExpr[V] { return e.arithmetic(" / ", v) }
func (e ScalarExpr[V]) arithmetic(op string, rhs ast.Node) ScalarExpr[V] {
	return ScalarExpr[V]{node: ast.NodeFunc(func(w *ast.Writer) error {
		w.WriteByte('(')
		writeCompare(w, e.node, op, rhs)
		w.WriteByte(')')
		return nil
	})}
}

// As assigns a projection alias, quoted by the active dialect.
func (e ScalarExpr[V]) As(alias string) ScalarExpr[V] {
	return ScalarExpr[V]{node: ast.NodeFunc(func(w *ast.Writer) error {
		w.Check(e.AppendSQL(w))
		w.WriteString(" AS ")
		w.Dialect().WriteIdent(w, alias)
		return nil
	})}
}

// OrderExpr is an expression with ordering and optional NULL placement.
type OrderExpr struct {
	expr             ast.Node
	direction, nulls string
}

func (e ScalarExpr[V]) Asc() OrderExpr  { return OrderExpr{expr: e.node, direction: " ASC"} }
func (e ScalarExpr[V]) Desc() OrderExpr { return OrderExpr{expr: e.node, direction: " DESC"} }
func (e ScalarExpr[V]) AscNullsFirst() OrderExpr {
	return OrderExpr{expr: e.node, direction: " ASC", nulls: " NULLS FIRST"}
}
func (e ScalarExpr[V]) DescNullsLast() OrderExpr {
	return OrderExpr{expr: e.node, direction: " DESC", nulls: " NULLS LAST"}
}
func (o OrderExpr) AppendSQL(w *ast.Writer) error {
	w.Append(o.expr)
	w.WriteString(o.direction)
	// MySQL's defaults already give ASC NULLS FIRST and DESC NULLS LAST.
	if w.Dialect().Name() != "mysql" {
		w.WriteString(o.nulls)
	}
	return nil
}
