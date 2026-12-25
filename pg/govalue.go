package pg

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
)

// The functions in this file take Go values after the first operand; the Expr variant takes expressions.

// ArrayContains writes a @> v.
func ArrayContains[T any](a deform.Expr[deform.Array[T]], v []T) deform.BoolExpr {
	return deform.BoolFromNode(build.GivenLists(db.Infix("@>", a, deform.Array[T](v))))
}

// ArrayContainsExpr writes a @> b.
func ArrayContainsExpr(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(build.GivenLists(db.Infix("@>", a, b)))
}

// ArrayContained writes a <@ v.
func ArrayContained[T any](a deform.Expr[deform.Array[T]], v []T) deform.BoolExpr {
	return deform.BoolFromNode(build.GivenLists(db.Infix("<@", a, deform.Array[T](v))))
}

// ArrayContainedExpr writes a <@ b.
func ArrayContainedExpr(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(build.GivenLists(db.Infix("<@", a, b)))
}

// ArrayOverlaps writes a && v.
func ArrayOverlaps[T any](a deform.Expr[deform.Array[T]], v []T) deform.BoolExpr {
	return deform.BoolFromNode(build.GivenLists(db.Infix("&&", a, deform.Array[T](v))))
}

// ArrayOverlapsExpr writes a && b.
func ArrayOverlapsExpr(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(build.GivenLists(db.Infix("&&", a, b)))
}

// RangeContains writes r @> v.
func RangeContains[T any](r deform.Expr[Range[T]], v Range[T]) deform.BoolExpr {
	return deform.BoolFromNode(givenRanges(db.Infix("@>", r, v)))
}

// RangeContainsExpr writes r @> x.
func RangeContainsExpr(r, x deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(givenRanges(db.Infix("@>", r, x)))
}

// RangeContainedBy writes r <@ v.
func RangeContainedBy[T any](r deform.Expr[Range[T]], v Range[T]) deform.BoolExpr {
	return deform.BoolFromNode(givenRanges(db.Infix("<@", r, v)))
}

// RangeContainedByExpr writes r <@ x.
func RangeContainedByExpr(r, x deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(givenRanges(db.Infix("<@", r, x)))
}

// RangeOverlaps writes r && v.
func RangeOverlaps[T any](r deform.Expr[Range[T]], v Range[T]) deform.BoolExpr {
	return deform.BoolFromNode(givenRanges(db.Infix("&&", r, v)))
}

// RangeOverlapsExpr writes r && x.
func RangeOverlapsExpr(r, x deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(givenRanges(db.Infix("&&", r, x)))
}

// RangeContainsElem writes r @> v for one element.
func RangeContainsElem[T any](r deform.Expr[Range[T]], v T) deform.BoolExpr {
	return deform.BoolFromNode(givenRange(build.TypeFromArgs(db.Infix("@>", r, ir.Param(v)))))
}

// RangeContainsElemExpr writes r @> x for one element.
func RangeContainsElemExpr(r, x deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(givenRange(build.TypeFromArgs(db.Infix("@>", r, x))))
}

// LPad writes lpad(s, length, fill).
func LPad(s deform.Expr[string], length int, fill string) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("LPAD", s, length, fill))
}

// LPadExpr writes lpad(s, length, fill); without fill it pads with spaces.
func LPadExpr[N any](s deform.Expr[string], length deform.Expr[N], fill ...deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("LPAD", s, length, build.List(fill)))
}

// RPad writes rpad(s, length, fill).
func RPad(s deform.Expr[string], length int, fill string) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("RPAD", s, length, fill))
}

// RPadExpr writes rpad(s, length, fill); without fill it pads with spaces.
func RPadExpr[N any](s deform.Expr[string], length deform.Expr[N], fill ...deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("RPAD", s, length, build.List(fill)))
}

// Left writes left(s, n).
func Left(s deform.Expr[string], n int) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("LEFT", s, n))
}

// LeftExpr writes left(s, n).
func LeftExpr[N any](s deform.Expr[string], n deform.Expr[N]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("LEFT", s, n))
}

// Right writes right(s, n).
func Right(s deform.Expr[string], n int) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("RIGHT", s, n))
}

// RightExpr writes right(s, n).
func RightExpr[N any](s deform.Expr[string], n deform.Expr[N]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("RIGHT", s, n))
}

// Repeat writes repeat(s, n).
func Repeat(s deform.Expr[string], n int) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("REPEAT", s, n))
}

// RepeatExpr writes repeat(s, n).
func RepeatExpr[N any](s deform.Expr[string], n deform.Expr[N]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("REPEAT", s, n))
}

// RegexpReplace writes regexp_replace(s, pattern, replacement, flags); without the flag g only the first match is replaced.
func RegexpReplace(s deform.Expr[string], pattern, replacement string, flags ...string) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("REGEXP_REPLACE", s, pattern, replacement, build.Values(flags)))
}

// RegexpReplaceExpr writes regexp_replace(s, pattern, replacement, opts).
func RegexpReplaceExpr(s, pattern, replacement deform.Expr[string], opts ...deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("REGEXP_REPLACE", s, pattern, replacement, build.List(opts)))
}

// StringAgg writes string_agg(x, delimiter), NULL for an empty group.
func StringAgg(x deform.Expr[string], delimiter string) deform.NullAggExpr[string] {
	return deform.IRNullAggFromNode[string](db.Agg("STRING_AGG", x, delimiter))
}

// StringAggExpr writes string_agg(x, delimiter) for text or bytea.
func StringAggExpr[V any](x, delimiter deform.Expr[V]) deform.NullAggExpr[V] {
	return deform.IRNullAggFromNode[V](db.Agg("STRING_AGG", x, delimiter))
}

// ModeAgg is mode() without its ordering.
type ModeAgg[V any] struct{ n *ir.Node }

// Mode writes mode(); WithinGroup must follow.
func Mode[V any]() ModeAgg[V] { return ModeAgg[V]{db.Agg("MODE")} }

// Filter writes FILTER (WHERE c).
func (m ModeAgg[V]) Filter(c deform.BoolExpr) ModeAgg[V] {
	return ModeAgg[V]{ir.NodeOf(deform.IRNullAggFromNode[V](m.n).Filter(c))}
}

// WithinGroup writes mode() WITHIN GROUP (ORDER BY orders).
func (m ModeAgg[V]) WithinGroup(orders ...deform.OrderExpr) deform.NullScalarExpr[V] {
	return deform.IRNullAggFromNode[V](m.n).WithinGroup(orders...)
}

// SimpleCaseBuilder is an unfinished CASE subject WHEN ....
type SimpleCaseBuilder[S, V any] struct{ args []*ir.Node }

// SimpleCase starts CASE subject.
func SimpleCase[S, V any](subject deform.Expr[S]) *SimpleCaseBuilder[S, V] {
	return &SimpleCaseBuilder[S, V]{build.Nodes(subject)}
}

func (b *SimpleCaseBuilder[S, V]) with(args ...any) *SimpleCaseBuilder[S, V] {
	return &SimpleCaseBuilder[S, V]{append(b.args[:len(b.args):len(b.args)], build.Nodes(args...)...)}
}

// When writes WHEN val THEN then.
func (b *SimpleCaseBuilder[S, V]) When(val S, then deform.Expr[V]) *SimpleCaseBuilder[S, V] {
	return b.with(db.Keyword("WHEN"), ir.Param(val), db.Keyword("THEN"), then)
}

// WhenExpr writes WHEN val THEN then.
func (b *SimpleCaseBuilder[S, V]) WhenExpr(val deform.Expr[S], then deform.Expr[V]) *SimpleCaseBuilder[S, V] {
	return b.with(db.Keyword("WHEN"), val, db.Keyword("THEN"), then)
}

// Else writes ELSE expr END.
func (b *SimpleCaseBuilder[S, V]) Else(expr deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Syntax("CASE", b.with(db.Keyword("ELSE"), expr).args))
}

// End writes END without ELSE; a row that matches no branch gives NULL, so SetExpr into a NOT NULL column is refused.
func (b *SimpleCaseBuilder[S, V]) End() deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](build.Nullable(db.Syntax("CASE", b.args)))
}

func groups(sets [][]deform.Node) []*ir.Node {
	nodes := make([]*ir.Node, len(sets))
	for i, set := range sets {
		nodes[i] = db.Call("", build.List(set))
	}
	return nodes
}

// Avg writes avg(x), NULL for an empty group.
func Avg[N deform.Number](x deform.Expr[N]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](build.TypeFromArgs(db.Agg("AVG", x)))
}
