package deform

import "github.com/ecospec/go-deform/internal/ir"

// Tuple2 is a row of two values.
type Tuple2[A, B any] struct {
	V1 A
	V2 B
}

// Tuple3 is a row of three values.
type Tuple3[A, B, C any] struct {
	V1 A
	V2 B
	V3 C
}

// Tuple4 is a row of four values.
type Tuple4[A, B, C, D any] struct {
	V1 A
	V2 B
	V3 C
	V4 D
}

// Tuple5 is a row of five values.
type Tuple5[A, B, C, D, E any] struct {
	V1 A
	V2 B
	V3 C
	V4 D
	V5 E
}

// Unpack returns the values one by one.
func (t Tuple2[A, B]) Unpack() (A, B) { return t.V1, t.V2 }

// Unpack returns the values one by one.
func (t Tuple3[A, B, C]) Unpack() (A, B, C) { return t.V1, t.V2, t.V3 }

// Unpack returns the values one by one.
func (t Tuple4[A, B, C, D]) Unpack() (A, B, C, D) { return t.V1, t.V2, t.V3, t.V4 }

// Unpack returns the values one by one.
func (t Tuple5[A, B, C, D, E]) Unpack() (A, B, C, D, E) { return t.V1, t.V2, t.V3, t.V4, t.V5 }

// Tuple writes the row value (a, b).
func Tuple[A, B any](a Expr[A], b Expr[B]) TupleExpr[A, B] {
	return TupleExpr[A, B]{rowValue(ir.NodeOf(a), ir.NodeOf(b))}
}

// TupleOf3 writes the row value (a, b, c).
func TupleOf3[A, B, C any](a Expr[A], b Expr[B], c Expr[C]) TupleExpr3[A, B, C] {
	return TupleExpr3[A, B, C]{rowValue(ir.NodeOf(a), ir.NodeOf(b), ir.NodeOf(c))}
}

// TupleOf4 writes the row value (a, b, c, d).
func TupleOf4[A, B, C, D any](a Expr[A], b Expr[B], c Expr[C], d Expr[D]) TupleExpr4[A, B, C, D] {
	return TupleExpr4[A, B, C, D]{rowValue(ir.NodeOf(a), ir.NodeOf(b), ir.NodeOf(c), ir.NodeOf(d))}
}

func rowValue(ns ...*ir.Node) *ir.Node { return ir.NewNode(ir.OpTuple, ir.NullIfAnyArg, ns...) }

func rowCompare(op ir.Op, n *ir.Node, vs ...any) BoolExpr {
	ps := make([]*ir.Node, len(vs))
	for i, v := range vs {
		ps[i] = ir.Param(v)
	}
	return cond(op, n, rowValue(ps...))
}

// TupleExpr is a row value of two expressions.
type TupleExpr[A, B any] struct{ n *ir.Node }

// IRNode_wrapGoValueInVal is the bridge to the internal node.
func (t TupleExpr[A, B]) IRNode_wrapGoValueInVal() ir.OpaqueNode { return ir.Seal(t.n) }

// Eq writes t = (a, b).
func (t TupleExpr[A, B]) Eq(a A, b B) BoolExpr { return rowCompare(ir.OpEq, t.n, a, b) }

// Neq writes t <> (a, b).
func (t TupleExpr[A, B]) Neq(a A, b B) BoolExpr { return rowCompare(ir.OpNeq, t.n, a, b) }

// Gt writes t > (a, b).
func (t TupleExpr[A, B]) Gt(a A, b B) BoolExpr { return rowCompare(ir.OpGt, t.n, a, b) }

// Gte writes t >= (a, b).
func (t TupleExpr[A, B]) Gte(a A, b B) BoolExpr { return rowCompare(ir.OpGte, t.n, a, b) }

// Lt writes t < (a, b).
func (t TupleExpr[A, B]) Lt(a A, b B) BoolExpr { return rowCompare(ir.OpLt, t.n, a, b) }

// Lte writes t <= (a, b).
func (t TupleExpr[A, B]) Lte(a A, b B) BoolExpr { return rowCompare(ir.OpLte, t.n, a, b) }

// EqExpr writes t = o.
func (t TupleExpr[A, B]) EqExpr(o TupleExpr[A, B]) BoolExpr { return cond(ir.OpEq, t.n, o.n) }

// In writes t IN (rows) from a slice, or t IN (SELECT ...) from a query. On MySQL a slice is ErrOperandType when a
// component of t is an integer on the server and the values are not (ReadAs), because MySQL rounds them before it
// compares; join Eq conditions with And and Or. A value whose sign the integer cannot hold, such as -1 for BIGINT
// UNSIGNED, is ErrOperandType too. NotIn and the tuples of three and four are the same.
func (t TupleExpr[A, B]) In[SliceOrQuery interface {
	~[]Tuple2[A, B] | *SelectQuery[Tuple2[A, B]]
}](rowsOrQuery SliceOrQuery) BoolExpr {
	return inSet(ir.OpIn, t.n, rowsOrQuery)
}

// NotIn writes t NOT IN (...).
func (t TupleExpr[A, B]) NotIn[SliceOrQuery interface {
	~[]Tuple2[A, B] | *SelectQuery[Tuple2[A, B]]
}](rowsOrQuery SliceOrQuery) BoolExpr {
	return inSet(ir.OpNotIn, t.n, rowsOrQuery)
}

// TupleExpr3 is a row value of three expressions.
type TupleExpr3[A, B, C any] struct{ n *ir.Node }

// IRNode_wrapGoValueInVal is the bridge to the internal node.
func (t TupleExpr3[A, B, C]) IRNode_wrapGoValueInVal() ir.OpaqueNode { return ir.Seal(t.n) }

// Eq writes t = (a, b, c).
func (t TupleExpr3[A, B, C]) Eq(a A, b B, c C) BoolExpr { return rowCompare(ir.OpEq, t.n, a, b, c) }

// Neq writes t <> (a, b, c).
func (t TupleExpr3[A, B, C]) Neq(a A, b B, c C) BoolExpr { return rowCompare(ir.OpNeq, t.n, a, b, c) }

// Gt writes t > (a, b, c).
func (t TupleExpr3[A, B, C]) Gt(a A, b B, c C) BoolExpr { return rowCompare(ir.OpGt, t.n, a, b, c) }

// Gte writes t >= (a, b, c).
func (t TupleExpr3[A, B, C]) Gte(a A, b B, c C) BoolExpr { return rowCompare(ir.OpGte, t.n, a, b, c) }

// Lt writes t < (a, b, c).
func (t TupleExpr3[A, B, C]) Lt(a A, b B, c C) BoolExpr { return rowCompare(ir.OpLt, t.n, a, b, c) }

// Lte writes t <= (a, b, c).
func (t TupleExpr3[A, B, C]) Lte(a A, b B, c C) BoolExpr { return rowCompare(ir.OpLte, t.n, a, b, c) }

// EqExpr writes t = o.
func (t TupleExpr3[A, B, C]) EqExpr(o TupleExpr3[A, B, C]) BoolExpr { return cond(ir.OpEq, t.n, o.n) }

// In writes t IN (rows) from a slice, or t IN (SELECT ...) from a query.
func (t TupleExpr3[A, B, C]) In[SliceOrQuery interface {
	~[]Tuple3[A, B, C] | *SelectQuery[Tuple3[A, B, C]]
}](rowsOrQuery SliceOrQuery) BoolExpr {
	return inSet(ir.OpIn, t.n, rowsOrQuery)
}

// NotIn writes t NOT IN (...).
func (t TupleExpr3[A, B, C]) NotIn[SliceOrQuery interface {
	~[]Tuple3[A, B, C] | *SelectQuery[Tuple3[A, B, C]]
}](rowsOrQuery SliceOrQuery) BoolExpr {
	return inSet(ir.OpNotIn, t.n, rowsOrQuery)
}

// TupleExpr4 is a row value of four expressions.
type TupleExpr4[A, B, C, D any] struct{ n *ir.Node }

// IRNode_wrapGoValueInVal is the bridge to the internal node.
func (t TupleExpr4[A, B, C, D]) IRNode_wrapGoValueInVal() ir.OpaqueNode { return ir.Seal(t.n) }

// Eq writes t = (a, b, c, d).
func (t TupleExpr4[A, B, C, D]) Eq(a A, b B, c C, d D) BoolExpr {
	return rowCompare(ir.OpEq, t.n, a, b, c, d)
}

// Neq writes t <> (a, b, c, d).
func (t TupleExpr4[A, B, C, D]) Neq(a A, b B, c C, d D) BoolExpr {
	return rowCompare(ir.OpNeq, t.n, a, b, c, d)
}

// Gt writes t > (a, b, c, d).
func (t TupleExpr4[A, B, C, D]) Gt(a A, b B, c C, d D) BoolExpr {
	return rowCompare(ir.OpGt, t.n, a, b, c, d)
}

// Gte writes t >= (a, b, c, d).
func (t TupleExpr4[A, B, C, D]) Gte(a A, b B, c C, d D) BoolExpr {
	return rowCompare(ir.OpGte, t.n, a, b, c, d)
}

// Lt writes t < (a, b, c, d).
func (t TupleExpr4[A, B, C, D]) Lt(a A, b B, c C, d D) BoolExpr {
	return rowCompare(ir.OpLt, t.n, a, b, c, d)
}

// Lte writes t <= (a, b, c, d).
func (t TupleExpr4[A, B, C, D]) Lte(a A, b B, c C, d D) BoolExpr {
	return rowCompare(ir.OpLte, t.n, a, b, c, d)
}

// EqExpr writes t = o.
func (t TupleExpr4[A, B, C, D]) EqExpr(o TupleExpr4[A, B, C, D]) BoolExpr {
	return cond(ir.OpEq, t.n, o.n)
}

// In writes t IN (rows) from a slice, or t IN (SELECT ...) from a query.
func (t TupleExpr4[A, B, C, D]) In[SliceOrQuery interface {
	~[]Tuple4[A, B, C, D] | *SelectQuery[Tuple4[A, B, C, D]]
}](rowsOrQuery SliceOrQuery) BoolExpr {
	return inSet(ir.OpIn, t.n, rowsOrQuery)
}

// NotIn writes t NOT IN (...).
func (t TupleExpr4[A, B, C, D]) NotIn[SliceOrQuery interface {
	~[]Tuple4[A, B, C, D] | *SelectQuery[Tuple4[A, B, C, D]]
}](rowsOrQuery SliceOrQuery) BoolExpr {
	return inSet(ir.OpNotIn, t.n, rowsOrQuery)
}
