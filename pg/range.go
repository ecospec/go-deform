package pg

import (
	"reflect"
	"slices"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
)

// RangeLower writes LOWER(r), which can be NULL for arguments that are not.
func RangeLower[T any](r deform.Expr[Range[T]]) deform.ScalarExpr[T] {
	return deform.ExprFromNode[T](build.Nullable(db.Call("LOWER", r)))
}

// RangeUpper writes UPPER(r), which can be NULL for arguments that are not.
func RangeUpper[T any](r deform.Expr[Range[T]]) deform.ScalarExpr[T] {
	return deform.ExprFromNode[T](build.Nullable(db.Call("UPPER", r)))
}

// RangeIsEmpty writes ISEMPTY(r).
func RangeIsEmpty(r deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ISEMPTY", r))
}

// RangeLowerInc writes LOWER_INC(r).
func RangeLowerInc(r deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("LOWER_INC", r))
}

// RangeUpperInc writes UPPER_INC(r).
func RangeUpperInc(r deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("UPPER_INC", r))
}

// RangeLowerInf writes LOWER_INF(r).
func RangeLowerInf(r deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("LOWER_INF", r))
}

// RangeUpperInf writes UPPER_INF(r).
func RangeUpperInf(r deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("UPPER_INF", r))
}

// RangeMerge writes RANGE_MERGE(r1, r2).
func RangeMerge[T any](r1, r2 deform.Expr[Range[T]]) deform.ScalarExpr[Range[T]] {
	return deform.ExprFromNode[Range[T]](db.Call("RANGE_MERGE", r1, r2))
}

// RangeMergeMultirange writes RANGE_MERGE(mr).
func RangeMergeMultirange[T any](mr deform.Expr[Multirange[T]]) deform.ScalarExpr[Range[T]] {
	return deform.ExprFromNode[Range[T]](db.Call("RANGE_MERGE", mr))
}

// ToMultirange writes MULTIRANGE(r).
func ToMultirange[T any](r deform.Expr[Range[T]]) deform.ScalarExpr[Multirange[T]] {
	return multirange("MULTIRANGE", r)
}

// RangeUnnest writes UNNEST(mr).
func RangeUnnest[T any](mr deform.Expr[Multirange[T]]) deform.ScalarExpr[Range[T]] {
	return deform.ExprFromNode[Range[T]](db.CallRows("UNNEST", mr))
}

// nothing reports a range that shows without computing that it holds nothing: the zero value, which is what a filter
// field nobody filled holds, and Empty. [x,x) holds nothing either; that is a comparison of two values, and the server
// makes it.
func (r Range[T]) nothing() bool { return r.Empty || reflect.ValueOf(r).IsZero() }

// nothing reports a multirange without a range that holds something.
func (m Multirange[T]) nothing() bool {
	return !slices.ContainsFunc(m, func(r Range[T]) bool { return !r.nothing() })
}

// holdsNothing asks the Go value of an operand. A nil pointer is NULL, which matches no row under NOT either; a value
// that comes after rendering may be empty, so it counts as empty.
func holdsNothing(n *ir.Node) bool {
	v, ok := n.Val().(interface{ nothing() bool })
	if !ok {
		return n.EmptyValue()
	}
	if p := reflect.ValueOf(v); p.Kind() == reflect.Pointer && p.IsNil() {
		return false
	}
	return v.nothing()
}

// givenRanges is build.Given for an operator with a range on both sides. Every range contains the empty range and none
// overlaps it, so either the condition or its NOT is true for every row.
func givenRanges(n *ir.Node) *ir.Node {
	return build.GivenIf(!holdsNothing(n.X()) && !holdsNothing(n.Y()), n)
}

// givenRange is givenRanges for a range and one element.
func givenRange(n *ir.Node) *ir.Node { return build.GivenIf(!holdsNothing(n.X()), n) }

// castEmpty writes CAST('empty' AS typ). Val holds EmptyRange solely for holdsNothing;
// renderers must never bind OpSyntax.Val as a query parameter (bind parameters and literals only).
func castEmpty[T any](typ string) deform.ScalarExpr[Range[T]] {
	n := db.Syntax("CAST", ir.Literal("empty"), db.Keyword("AS "+typ))
	n.SetVal(EmptyRange[T]())
	return deform.ExprFromNode[Range[T]](n)
}

// multirange writes name(ranges). The result holds nothing when none of the ranges does, so also without ranges.
func multirange[T any](name string, ranges ...deform.Expr[Range[T]]) deform.ScalarExpr[Multirange[T]] {
	args := build.List(ranges)
	n := db.Call(name, args)
	if !slices.ContainsFunc(args, func(a *ir.Node) bool { return !holdsNothing(a) }) {
		n.SetVal(Multirange[T]{})
	}
	return deform.ExprFromNode[Multirange[T]](n)
}

// Int4Range writes INT4RANGE(lo, hi, bounds).
func Int4Range(lo, hi deform.Node, bounds ...string) deform.ScalarExpr[Range[int32]] {
	return deform.ExprFromNode[Range[int32]](db.Call("INT4RANGE", lo, hi, build.Values(bounds)))
}

// Int4RangeEmpty writes CAST().
func Int4RangeEmpty() deform.ScalarExpr[Range[int32]] {
	return castEmpty[int32]("int4range")
}

// Int8Range writes INT8RANGE(lo, hi, bounds).
func Int8Range(lo, hi deform.Node, bounds ...string) deform.ScalarExpr[Range[int64]] {
	return deform.ExprFromNode[Range[int64]](db.Call("INT8RANGE", lo, hi, build.Values(bounds)))
}

// Int8RangeEmpty writes CAST().
func Int8RangeEmpty() deform.ScalarExpr[Range[int64]] {
	return castEmpty[int64]("int8range")
}

// NumRange writes NUMRANGE(lo, hi, bounds).
func NumRange(lo, hi deform.Node, bounds ...string) deform.ScalarExpr[Range[Numeric]] {
	return deform.ExprFromNode[Range[Numeric]](db.Call("NUMRANGE", lo, hi, build.Values(bounds)))
}

// NumRangeEmpty writes CAST().
func NumRangeEmpty() deform.ScalarExpr[Range[Numeric]] {
	return castEmpty[Numeric]("numrange")
}

// TSRange writes TSRANGE(lo, hi, bounds).
func TSRange(lo, hi deform.Node, bounds ...string) deform.ScalarExpr[Range[time.Time]] {
	return deform.ExprFromNode[Range[time.Time]](db.Call("TSRANGE", lo, hi, build.Values(bounds)))
}

// TSRangeEmpty writes CAST().
func TSRangeEmpty() deform.ScalarExpr[Range[time.Time]] {
	return castEmpty[time.Time]("tsrange")
}

// TSTZRange writes TSTZRANGE(lo, hi, bounds).
func TSTZRange(lo, hi deform.Node, bounds ...string) deform.ScalarExpr[Range[time.Time]] {
	return deform.ExprFromNode[Range[time.Time]](db.Call("TSTZRANGE", lo, hi, build.Values(bounds)))
}

// TSTZRangeEmpty writes CAST().
func TSTZRangeEmpty() deform.ScalarExpr[Range[time.Time]] {
	return castEmpty[time.Time]("tstzrange")
}

// DateRange writes DATERANGE(lo, hi, bounds).
func DateRange(lo, hi deform.Node, bounds ...string) deform.ScalarExpr[Range[Date]] {
	return deform.ExprFromNode[Range[Date]](db.Call("DATERANGE", lo, hi, build.Values(bounds)))
}

// DateRangeEmpty writes CAST().
func DateRangeEmpty() deform.ScalarExpr[Range[Date]] {
	return castEmpty[Date]("daterange")
}

// Int4Multirange writes INT4MULTIRANGE(ranges).
func Int4Multirange(ranges ...deform.Expr[Range[int32]]) deform.ScalarExpr[Multirange[int32]] {
	return multirange("INT4MULTIRANGE", ranges...)
}

// Int8Multirange writes INT8MULTIRANGE(ranges).
func Int8Multirange(ranges ...deform.Expr[Range[int64]]) deform.ScalarExpr[Multirange[int64]] {
	return multirange("INT8MULTIRANGE", ranges...)
}

// NumMultirange writes NUMMULTIRANGE(ranges).
func NumMultirange(ranges ...deform.Expr[Range[Numeric]]) deform.ScalarExpr[Multirange[Numeric]] {
	return multirange("NUMMULTIRANGE", ranges...)
}

// TSMultirange writes TSMULTIRANGE(ranges).
func TSMultirange(ranges ...deform.Expr[Range[time.Time]]) deform.ScalarExpr[Multirange[time.Time]] {
	return multirange("TSMULTIRANGE", ranges...)
}

// TSTZMultirange writes TSTZMULTIRANGE(ranges).
func TSTZMultirange(ranges ...deform.Expr[Range[time.Time]]) deform.ScalarExpr[Multirange[time.Time]] {
	return multirange("TSTZMULTIRANGE", ranges...)
}

// DateMultirange writes DATEMULTIRANGE(ranges).
func DateMultirange(ranges ...deform.Expr[Range[Date]]) deform.ScalarExpr[Multirange[Date]] {
	return multirange("DATEMULTIRANGE", ranges...)
}

// RangeLeftOf writes lhs << rhs.
func RangeLeftOf(lhs, rhs deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(givenRanges(db.Infix("<<", lhs, rhs)))
}

// RangeRightOf writes lhs >> rhs.
func RangeRightOf(lhs, rhs deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(givenRanges(db.Infix(">>", lhs, rhs)))
}

// RangeDoesNotExtendRight writes lhs &< rhs.
func RangeDoesNotExtendRight(lhs, rhs deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(givenRanges(db.Infix("&<", lhs, rhs)))
}

// RangeDoesNotExtendLeft writes lhs &> rhs.
func RangeDoesNotExtendLeft(lhs, rhs deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(givenRanges(db.Infix("&>", lhs, rhs)))
}

// RangeAdjacent writes lhs -|- rhs.
func RangeAdjacent(lhs, rhs deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(givenRanges(db.Infix("-|-", lhs, rhs)))
}

// RangeUnion writes lhs + rhs.
func RangeUnion[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Infix("+", lhs, rhs))
}

// RangeIntersect writes lhs * rhs.
func RangeIntersect[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Infix("*", lhs, rhs))
}

// RangeDiff writes lhs - rhs.
func RangeDiff[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Infix("-", lhs, rhs))
}
