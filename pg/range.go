package pg

import (
	"fmt"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ast"
)

// ---------------------------------------------------------------------------
// Range & Multirange Functions
// ---------------------------------------------------------------------------

func RangeLower[T any](r deform.Expr[Range[T]]) deform.ScalarExpr[T] {
	return funcExpr[T]("LOWER", unwrapExpr(r))
}

func RangeUpper[T any](r deform.Expr[Range[T]]) deform.ScalarExpr[T] {
	return funcExpr[T]("UPPER", unwrapExpr(r))
}

func RangeIsEmpty(r deform.Node) deform.BoolExpr {
	return funcBool("ISEMPTY", sanitizeASTNode(r))
}

func RangeLowerInc(r deform.Node) deform.BoolExpr {
	return funcBool("LOWER_INC", sanitizeASTNode(r))
}

func RangeUpperInc(r deform.Node) deform.BoolExpr {
	return funcBool("UPPER_INC", sanitizeASTNode(r))
}

func RangeLowerInf(r deform.Node) deform.BoolExpr {
	return funcBool("LOWER_INF", sanitizeASTNode(r))
}

func RangeUpperInf(r deform.Node) deform.BoolExpr {
	return funcBool("UPPER_INF", sanitizeASTNode(r))
}

func RangeMerge[T any](r1, r2 deform.Expr[Range[T]]) deform.ScalarExpr[Range[T]] {
	return funcExpr[Range[T]]("RANGE_MERGE", unwrapExpr(r1), unwrapExpr(r2))
}

func RangeMergeMultirange[T any](mr deform.Expr[Multirange[T]]) deform.ScalarExpr[Range[T]] {
	return funcExpr[Range[T]]("RANGE_MERGE", unwrapExpr(mr))
}

func ToMultirange[T any](r deform.Expr[Range[T]]) deform.ScalarExpr[Multirange[T]] {
	return funcExpr[Multirange[T]]("MULTIRANGE", unwrapExpr(r))
}

func RangeUnnest[T any](mr deform.Expr[Multirange[T]]) deform.ScalarExpr[Range[T]] {
	return funcExpr[Range[T]]("UNNEST", unwrapExpr(mr))
}

// ---------------------------------------------------------------------------
// Range & Multirange Constructors
// ---------------------------------------------------------------------------

func validateRangeBounds(bounds string) error {
	switch bounds {
	case "[]", "[)", "(]", "()":
		return nil
	default:
		return fmt.Errorf("pg: invalid range bounds %q (must be [], [), (], or ())", bounds)
	}
}

func rangeConstructor[T any](fnName string, lo, hi ast.Node, bounds []string) deform.ScalarExpr[Range[T]] {
	if len(bounds) > 1 {
		return errorExpr[Range[T]](fmt.Errorf("pg: %s accepts at most 1 bounds argument", fnName))
	}
	var loNode, hiNode ast.Node
	if lo == nil {
		loNode = litSQLNode("NULL")
	} else {
		loNode = sanitizeASTNode(lo)
	}
	if hi == nil {
		hiNode = litSQLNode("NULL")
	} else {
		hiNode = sanitizeASTNode(hi)
	}
	args := []ast.Node{loNode, hiNode}
	if len(bounds) == 1 {
		if err := validateRangeBounds(bounds[0]); err != nil {
			return errorExpr[Range[T]](err)
		}
		args = append(args, quotedLitNode(bounds[0]))
	}
	return funcExpr[Range[T]](fnName, args...)
}

func Int4Range(lo, hi deform.Node, bounds ...string) deform.ScalarExpr[Range[int32]] {
	return rangeConstructor[int32]("INT4RANGE", lo, hi, bounds)
}

func Int4RangeEmpty() deform.ScalarExpr[Range[int32]] {
	return Cast[Range[int32]](quotedLitNode("empty"), TypeInt4Range)
}

func Int8Range(lo, hi deform.Node, bounds ...string) deform.ScalarExpr[Range[int64]] {
	return rangeConstructor[int64]("INT8RANGE", lo, hi, bounds)
}

func Int8RangeEmpty() deform.ScalarExpr[Range[int64]] {
	return Cast[Range[int64]](quotedLitNode("empty"), TypeInt8Range)
}

func NumRange(lo, hi deform.Node, bounds ...string) deform.ScalarExpr[Range[Numeric]] {
	return rangeConstructor[Numeric]("NUMRANGE", lo, hi, bounds)
}

func NumRangeEmpty() deform.ScalarExpr[Range[Numeric]] {
	return Cast[Range[Numeric]](quotedLitNode("empty"), TypeNumRange)
}

func TSRange(lo, hi deform.Node, bounds ...string) deform.ScalarExpr[Range[time.Time]] {
	return rangeConstructor[time.Time]("TSRANGE", lo, hi, bounds)
}

func TSRangeEmpty() deform.ScalarExpr[Range[time.Time]] {
	return Cast[Range[time.Time]](quotedLitNode("empty"), TypeTSRange)
}

func TSTZRange(lo, hi deform.Node, bounds ...string) deform.ScalarExpr[Range[time.Time]] {
	return rangeConstructor[time.Time]("TSTZRANGE", lo, hi, bounds)
}

func TSTZRangeEmpty() deform.ScalarExpr[Range[time.Time]] {
	return Cast[Range[time.Time]](quotedLitNode("empty"), TypeTSTZRange)
}

func DateRange(lo, hi deform.Node, bounds ...string) deform.ScalarExpr[Range[Date]] {
	return rangeConstructor[Date]("DATERANGE", lo, hi, bounds)
}

func DateRangeEmpty() deform.ScalarExpr[Range[Date]] {
	return Cast[Range[Date]](quotedLitNode("empty"), TypeDateRange)
}

func multirangeConstructor[T any](fnName string, ranges []deform.Expr[Range[T]]) deform.ScalarExpr[Multirange[T]] {
	return funcExpr[Multirange[T]](fnName, unwrapExprs(ranges)...)
}

func Int4Multirange(ranges ...deform.Expr[Range[int32]]) deform.ScalarExpr[Multirange[int32]] {
	return multirangeConstructor("INT4MULTIRANGE", ranges)
}

func Int8Multirange(ranges ...deform.Expr[Range[int64]]) deform.ScalarExpr[Multirange[int64]] {
	return multirangeConstructor("INT8MULTIRANGE", ranges)
}

func NumMultirange(ranges ...deform.Expr[Range[Numeric]]) deform.ScalarExpr[Multirange[Numeric]] {
	return multirangeConstructor("NUMMULTIRANGE", ranges)
}

func TSMultirange(ranges ...deform.Expr[Range[time.Time]]) deform.ScalarExpr[Multirange[time.Time]] {
	return multirangeConstructor("TSMULTIRANGE", ranges)
}

func TSTZMultirange(ranges ...deform.Expr[Range[time.Time]]) deform.ScalarExpr[Multirange[time.Time]] {
	return multirangeConstructor("TSTZMULTIRANGE", ranges)
}

func DateMultirange(ranges ...deform.Expr[Range[Date]]) deform.ScalarExpr[Multirange[Date]] {
	return multirangeConstructor("DATEMULTIRANGE", ranges)
}

// ---------------------------------------------------------------------------
// Range & Multirange Operators
// ---------------------------------------------------------------------------

func RangeContainsElem(r, elem deform.Node) deform.BoolExpr {
	return boolOpExpr("@>", r, elem)
}

func RangeContains(lhs, rhs deform.Node) deform.BoolExpr {
	return boolOpExpr("@>", lhs, rhs)
}

func RangeContainedBy(lhs, rhs deform.Node) deform.BoolExpr {
	return boolOpExpr("<@", lhs, rhs)
}

func RangeOverlaps(lhs, rhs deform.Node) deform.BoolExpr {
	return boolOpExpr("&&", lhs, rhs)
}

func RangeLeftOf(lhs, rhs deform.Node) deform.BoolExpr {
	return boolOpExpr("<<", lhs, rhs)
}

func RangeRightOf(lhs, rhs deform.Node) deform.BoolExpr {
	return boolOpExpr(">>", lhs, rhs)
}

func RangeDoesNotExtendRight(lhs, rhs deform.Node) deform.BoolExpr {
	return boolOpExpr("&<", lhs, rhs)
}

func RangeDoesNotExtendLeft(lhs, rhs deform.Node) deform.BoolExpr {
	return boolOpExpr("&>", lhs, rhs)
}

func RangeAdjacent(lhs, rhs deform.Node) deform.BoolExpr {
	return boolOpExpr("-|-", lhs, rhs)
}

func RangeUnion[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return opExpr[V]("+", unwrapExpr(lhs), unwrapExpr(rhs))
}

func RangeIntersect[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return opExpr[V]("*", unwrapExpr(lhs), unwrapExpr(rhs))
}

func RangeDiff[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return opExpr[V]("-", unwrapExpr(lhs), unwrapExpr(rhs))
}
