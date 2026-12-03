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

func (m columnMeta) AppendSQL(w *ast.Writer) error {
	if m.override != nil {
		return m.override.AppendSQL(w)
	}
	w.WriteColumnRef(m.ident, m.name)
	return nil
}

func (m columnMeta) appendOperandSQL(w *ast.Writer) error {
	if m.override != nil {
		return appendOperand(w, m.override)
	}
	return m.AppendSQL(w)
}

type column[V any] struct {
	ScalarExpr[V]
	meta columnMeta
}

func (c *column[V]) setColumn(info columnMeta) {
	c.meta = info
	c.ScalarExpr = ScalarExpr[V]{node: info}
}
func (c column[V]) columnInfo() columnMeta { return c.meta }

// Col is a non-nullable column; NullCol preserves the same expression value type.
type Col[V any] struct{ column[V] }
type NullCol[V any] struct{ column[V] }

// JSONCol is a column containing a typed JSON value.
type JSONCol[T any] struct{ column[JSON[T]] }

func (NullCol[V]) nullableCol() {}
func (JSONCol[T]) nullableCol() {}

func (e ScalarExpr[V]) Eq(v V) BoolExpr             { return e.EqCol(Val(v)) }
func (e ScalarExpr[V]) Neq(v V) BoolExpr            { return e.NeqCol(Val(v)) }
func (e ScalarExpr[V]) EqCol(rhs Expr[V]) BoolExpr  { return compare(e, " = ", rhs) }
func (e ScalarExpr[V]) NeqCol(rhs Expr[V]) BoolExpr { return compare(e, " <> ", rhs) }
func (e ScalarExpr[V]) EqOpt(v *V) BoolExpr {
	if v == nil {
		return NoOpCond{}
	}
	return e.Eq(*v)
}
func (e ScalarExpr[V]) Gt(v V) BoolExpr              { return e.GtExpr(Val(v)) }
func (e ScalarExpr[V]) Gte(v V) BoolExpr             { return e.GteExpr(Val(v)) }
func (e ScalarExpr[V]) Lt(v V) BoolExpr              { return e.LtExpr(Val(v)) }
func (e ScalarExpr[V]) Lte(v V) BoolExpr             { return e.LteExpr(Val(v)) }
func (e ScalarExpr[V]) GtExpr(rhs Expr[V]) BoolExpr  { return compare(e, " > ", rhs) }
func (e ScalarExpr[V]) GteExpr(rhs Expr[V]) BoolExpr { return compare(e, " >= ", rhs) }
func (e ScalarExpr[V]) LtExpr(rhs Expr[V]) BoolExpr  { return compare(e, " < ", rhs) }
func (e ScalarExpr[V]) LteExpr(rhs Expr[V]) BoolExpr { return compare(e, " <= ", rhs) }
func (e ScalarExpr[V]) Between(lo, hi V) BoolExpr    { return e.between(lo, hi, " BETWEEN ") }
func (e ScalarExpr[V]) NotBetween(lo, hi V) BoolExpr { return e.between(lo, hi, " NOT BETWEEN ") }
func (e ScalarExpr[V]) between(lo, hi V, op string) BoolExpr {
	return boolSQL(func(w *ast.Writer) error {
		if err := appendOperand(w, e); err != nil {
			return err
		}
		w.WriteString(op)
		w.AddArg(lo)
		w.WriteString(" AND ")
		w.AddArg(hi)
		return nil
	})
}
func (e ScalarExpr[V]) IsNull() BoolExpr {
	return boolSQL(func(w *ast.Writer) error {
		if err := appendOperand(w, e); err != nil {
			return err
		}
		w.WriteString(" IS NULL")
		return nil
	})
}
func (e ScalarExpr[V]) IsNotNull() BoolExpr {
	return boolSQL(func(w *ast.Writer) error {
		if err := appendOperand(w, e); err != nil {
			return err
		}
		w.WriteString(" IS NOT NULL")
		return nil
	})
}
func (e ScalarExpr[V]) IsDistinctFrom(v V) BoolExpr    { return e.distinct(v, true) }
func (e ScalarExpr[V]) IsNotDistinctFrom(v V) BoolExpr { return e.distinct(v, false) }
func (e ScalarExpr[V]) distinct(v V, negate bool) BoolExpr {
	return boolSQL(func(w *ast.Writer) error {
		if w.Dialect().Name() == "mysql" {
			if negate {
				w.WriteString("NOT (")
			}
			if err := compare(e, " <=> ", Val(v)).AppendSQL(w); err != nil {
				return err
			}
			if negate {
				w.WriteByte(')')
			}
			return nil
		}
		op := " IS NOT DISTINCT FROM "
		if negate {
			op = " IS DISTINCT FROM "
		}
		return compare(e, op, Val(v)).AppendSQL(w)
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
		if err := appendOperand(w, e); err != nil {
			return err
		}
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
		if err := appendOperand(w, e); err != nil {
			return err
		}
		if negate {
			w.WriteString(" NOT IN (")
		} else {
			w.WriteString(" IN (")
		}
		if err := q.AppendSQL(w); err != nil {
			return err
		}
		w.WriteByte(')')
		return nil
	})
}
func (e ScalarExpr[V]) Like(pattern string) BoolExpr { return compare(e, " LIKE ", Val(pattern)) }
func (e ScalarExpr[V]) NotLike(pattern string) BoolExpr {
	return compare(e, " NOT LIKE ", Val(pattern))
}
func (e ScalarExpr[V]) ILike(pattern string) BoolExpr {
	return boolSQL(func(w *ast.Writer) error {
		if w.Dialect().SupportsILike() {
			return compare(e, " ILIKE ", Val(pattern)).AppendSQL(w)
		}
		w.WriteString("LOWER(")
		if err := e.AppendSQL(w); err != nil {
			return err
		}
		w.WriteString(") LIKE LOWER(")
		w.AddArg(pattern)
		w.WriteByte(')')
		return nil
	})
}
func (e ScalarExpr[V]) Add(v V) ScalarExpr[V]           { return e.AddExpr(Val(v)) }
func (e ScalarExpr[V]) Sub(v V) ScalarExpr[V]           { return e.SubExpr(Val(v)) }
func (e ScalarExpr[V]) Mul(v V) ScalarExpr[V]           { return e.MulExpr(Val(v)) }
func (e ScalarExpr[V]) Div(v V) ScalarExpr[V]           { return e.DivExpr(Val(v)) }
func (e ScalarExpr[V]) AddExpr(v Expr[V]) ScalarExpr[V] { return e.arithmetic(" + ", v) }
func (e ScalarExpr[V]) SubExpr(v Expr[V]) ScalarExpr[V] { return e.arithmetic(" - ", v) }
func (e ScalarExpr[V]) MulExpr(v Expr[V]) ScalarExpr[V] { return e.arithmetic(" * ", v) }
func (e ScalarExpr[V]) DivExpr(v Expr[V]) ScalarExpr[V] { return e.arithmetic(" / ", v) }
func (e ScalarExpr[V]) arithmetic(op string, rhs Expr[V]) ScalarExpr[V] {
	return ScalarExpr[V]{node: ast.NodeFunc(func(w *ast.Writer) error {
		w.WriteByte('(')
		if err := compare(e, op, rhs).AppendSQL(w); err != nil {
			return err
		}
		w.WriteByte(')')
		return nil
	})}
}

// As assigns a projection alias, quoted by the active dialect.
func (e ScalarExpr[V]) As(alias string) ScalarExpr[V] {
	return ScalarExpr[V]{node: ast.NodeFunc(func(w *ast.Writer) error {
		if err := e.AppendSQL(w); err != nil {
			return err
		}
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

func (e ScalarExpr[V]) Asc() OrderExpr  { return OrderExpr{expr: e, direction: " ASC"} }
func (e ScalarExpr[V]) Desc() OrderExpr { return OrderExpr{expr: e, direction: " DESC"} }
func (e ScalarExpr[V]) AscNullsFirst() OrderExpr {
	return OrderExpr{expr: e, direction: " ASC", nulls: " NULLS FIRST"}
}
func (e ScalarExpr[V]) DescNullsLast() OrderExpr {
	return OrderExpr{expr: e, direction: " DESC", nulls: " NULLS LAST"}
}
func (o OrderExpr) AppendSQL(w *ast.Writer) error {
	if err := o.expr.AppendSQL(w); err != nil {
		return err
	}
	w.WriteString(o.direction)
	// MySQL's defaults already give ASC NULLS FIRST and DESC NULLS LAST.
	if w.Dialect().Name() != "mysql" {
		w.WriteString(o.nulls)
	}
	return nil
}
