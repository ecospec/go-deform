package deform

import "github.com/ecospec/go-deform/internal/ir"

// AggExpr is an aggregate that is never NULL, such as COUNT.
type AggExpr[T any] struct{ ScalarExpr[T] }

// Filter writes agg FILTER (WHERE c); MySQL gets CASE inside the aggregate.
func (a AggExpr[T]) Filter(c BoolExpr) AggExpr[T] {
	return AggExpr[T]{ScalarExpr[T]{aggNode(ir.OpAggFilter, a.n, c.n)}}
}

// Distinct writes agg(DISTINCT x).
func (a AggExpr[T]) Distinct() AggExpr[T] {
	return AggExpr[T]{ScalarExpr[T]{aggNode(ir.OpAggDistinct, a.n)}}
}

// OrderBy writes agg(x ORDER BY orders).
func (a AggExpr[T]) OrderBy(orders ...OrderExpr) AggExpr[T] {
	return AggExpr[T]{ScalarExpr[T]{aggNode(ir.OpAggOrderBy, prepend(a.n, ir.NodesOf(orders...))...)}}
}

// WithinGroup writes agg WITHIN GROUP (ORDER BY orders).
func (a AggExpr[T]) WithinGroup(orders ...OrderExpr) ScalarExpr[T] {
	return ScalarExpr[T]{aggNode(ir.OpWithinGroup, prepend(a.n, ir.NodesOf(orders...))...)}
}

// Over writes agg OVER (w).
func (a AggExpr[T]) Over(w WindowRef) ScalarExpr[T] { return ScalarExpr[T]{overNode(a.n, w)} }

// NullAggExpr is an aggregate that is NULL for an empty group, such as SUM.
type NullAggExpr[T any] struct{ NullScalarExpr[T] }

// Filter writes agg FILTER (WHERE c); MySQL gets CASE inside the aggregate.
func (a NullAggExpr[T]) Filter(c BoolExpr) NullAggExpr[T] {
	return NullAggExpr[T]{NullScalarExpr[T]{aggNode(ir.OpAggFilter, a.n, c.n)}}
}

// Distinct writes agg(DISTINCT x).
func (a NullAggExpr[T]) Distinct() NullAggExpr[T] {
	return NullAggExpr[T]{NullScalarExpr[T]{aggNode(ir.OpAggDistinct, a.n)}}
}

// OrderBy writes agg(x ORDER BY orders).
func (a NullAggExpr[T]) OrderBy(orders ...OrderExpr) NullAggExpr[T] {
	return NullAggExpr[T]{NullScalarExpr[T]{aggNode(ir.OpAggOrderBy, prepend(a.n, ir.NodesOf(orders...))...)}}
}

// WithinGroup writes agg WITHIN GROUP (ORDER BY orders).
func (a NullAggExpr[T]) WithinGroup(orders ...OrderExpr) NullScalarExpr[T] {
	return NullScalarExpr[T]{aggNode(ir.OpWithinGroup, prepend(a.n, ir.NodesOf(orders...))...)}
}

// Over writes agg OVER (w).
func (a NullAggExpr[T]) Over(w WindowRef) NullScalarExpr[T] {
	return NullScalarExpr[T]{overNode(a.n, w)}
}

func aggNode(op ir.Op, args ...*ir.Node) *ir.Node {
	n := ir.NewNode(op, ir.NullIfAnyArg, args...)
	n.SetFlag(ir.FlagAggregate)
	return n
}

func overNode(fn *ir.Node, w WindowRef) *ir.Node {
	n := ir.NewNode(ir.OpOver, ir.NullIfAnyArg, fn, w.window())
	n.SetFlag(ir.FlagWindow)
	return n
}

// WindowFuncExpr is a window function without its window, such as ROW_NUMBER().
type WindowFuncExpr[T any] struct{ n *ir.Node }

// Over writes fn OVER (w).
func (f WindowFuncExpr[T]) Over(w WindowRef) ScalarExpr[T] { return ScalarExpr[T]{overNode(f.n, w)} }

// NullWindowFuncExpr is a window function that can be NULL, such as LAG(x).
type NullWindowFuncExpr[T any] struct{ n *ir.Node }

// Over writes fn OVER (w).
func (f NullWindowFuncExpr[T]) Over(w WindowRef) NullScalarExpr[T] {
	return NullScalarExpr[T]{overNode(f.n, w)}
}

// IgnoreNulls writes fn IGNORE NULLS (PostgreSQL 19).
func (f NullWindowFuncExpr[T]) IgnoreNulls() NullWindowFuncExpr[T] {
	n := named(ir.OpIgnoreNulls, "IGNORE NULLS", f.n)
	n.SetDBs(ir.PostgreSQL)
	n.SetSince(19)
	return NullWindowFuncExpr[T]{n}
}

// RespectNulls writes fn RESPECT NULLS (PostgreSQL 19 and MySQL).
func (f NullWindowFuncExpr[T]) RespectNulls() NullWindowFuncExpr[T] {
	n := named(ir.OpRespectNulls, "RESPECT NULLS", f.n)
	n.SetDBs(ir.PostgreSQL | ir.MySQL)
	return NullWindowFuncExpr[T]{n}
}

// WindowRef is a WindowSpec written in place or a *WindowDef referred to by name.
type WindowRef interface{ window() *ir.Node }

// WindowSpec is the content of OVER (...).
type WindowSpec struct{ parts []*ir.Node }

// Window gives an empty window: OVER ().
func Window() WindowSpec { return WindowSpec{} }

// PartitionBy writes PARTITION BY es.
func PartitionBy(es ...Node) WindowSpec { return Window().PartitionBy(es...) }

func (w WindowSpec) window() *ir.Node { return ir.NewNode(ir.OpWindow, ir.NullNever, w.parts...) }

func (w WindowSpec) with(op ir.Op, name string, args ...*ir.Node) WindowSpec {
	return WindowSpec{append(w.parts[:len(w.parts):len(w.parts)], named(op, name, args...))}
}

// PartitionBy writes PARTITION BY es.
func (w WindowSpec) PartitionBy(es ...Node) WindowSpec {
	return w.with(ir.OpPartitionBy, "", ir.NodesOf(es...)...)
}

// OrderBy writes ORDER BY orders.
func (w WindowSpec) OrderBy(orders ...OrderExpr) WindowSpec {
	return w.with(ir.OpOrderBy, "", ir.NodesOf(orders...)...)
}

// RowsBetween writes ROWS BETWEEN start AND end.
func (w WindowSpec) RowsBetween(start, end FrameBound) WindowSpec {
	return w.with(ir.OpFrame, "ROWS", start.n, end.n)
}

// RangeBetween writes RANGE BETWEEN start AND end.
func (w WindowSpec) RangeBetween(start, end FrameBound) WindowSpec {
	return w.with(ir.OpFrame, "RANGE", start.n, end.n)
}

// GroupsBetween writes GROUPS BETWEEN start AND end.
func (w WindowSpec) GroupsBetween(start, end FrameBound) WindowSpec {
	return w.with(ir.OpFrame, "GROUPS", start.n, end.n)
}

// ExcludeCurrentRow writes EXCLUDE CURRENT ROW.
func (w WindowSpec) ExcludeCurrentRow() WindowSpec { return w.with(ir.OpFrame, "EXCLUDE CURRENT ROW") }

// ExcludeGroup writes EXCLUDE GROUP.
func (w WindowSpec) ExcludeGroup() WindowSpec { return w.with(ir.OpFrame, "EXCLUDE GROUP") }

// ExcludeTies writes EXCLUDE TIES.
func (w WindowSpec) ExcludeTies() WindowSpec { return w.with(ir.OpFrame, "EXCLUDE TIES") }

// ExcludeNoOthers writes EXCLUDE NO OTHERS.
func (w WindowSpec) ExcludeNoOthers() WindowSpec { return w.with(ir.OpFrame, "EXCLUDE NO OTHERS") }

// Inherit writes the name of base at the start of the window: OVER (base ORDER BY ...).
func (w WindowSpec) Inherit(base *WindowDef) WindowSpec { return w.with(ir.OpWindowRef, base.name) }

// WindowDef is a named window; SelectQuery.Window writes its definition.
type WindowDef struct {
	name string
	spec WindowSpec
}

// NamedWindow defines name AS (spec) for the WINDOW clause.
func NamedWindow(name string, spec WindowSpec) *WindowDef { return &WindowDef{name, spec} }

func (d *WindowDef) window() *ir.Node { return named(ir.OpWindowRef, d.name) }

// FrameBound is one end of a window frame.
type FrameBound struct{ n *ir.Node }

var (
	// CurrentRow writes CURRENT ROW.
	CurrentRow = FrameBound{named(ir.OpBound, "CURRENT ROW")}
	// UnboundedPreceding writes UNBOUNDED PRECEDING.
	UnboundedPreceding = FrameBound{named(ir.OpBound, "UNBOUNDED PRECEDING")}
	// UnboundedFollowing writes UNBOUNDED FOLLOWING.
	UnboundedFollowing = FrameBound{named(ir.OpBound, "UNBOUNDED FOLLOWING")}
)

// Preceding writes n PRECEDING.
func Preceding(n int) FrameBound { return FrameBound{named(ir.OpBound, "PRECEDING", ir.Literal(n))} }

// Following writes n FOLLOWING.
func Following(n int) FrameBound { return FrameBound{named(ir.OpBound, "FOLLOWING", ir.Literal(n))} }

// PrecedingExpr writes e PRECEDING. In a RANGE frame over a time, e is pg.MakeInterval or my.Interval; SQLite has no
// intervals, so there the sort key is lite.UnixEpoch of the column and e a number of seconds.
func PrecedingExpr(e Node) FrameBound {
	return FrameBound{named(ir.OpBound, "PRECEDING", ir.NodeOf(e))}
}

// FollowingExpr writes e FOLLOWING.
func FollowingExpr(e Node) FrameBound {
	return FrameBound{named(ir.OpBound, "FOLLOWING", ir.NodeOf(e))}
}
