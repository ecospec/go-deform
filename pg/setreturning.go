package pg

import (
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
)

// GenerateSeries writes GENERATE_SERIES(start, stop).
func GenerateSeries(start, stop deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.CallRows("GENERATE_SERIES", start, stop))
}

// GenerateSeriesStep writes GENERATE_SERIES(start, stop, step).
func GenerateSeriesStep(start, stop, step deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.CallRows("GENERATE_SERIES", start, stop, step))
}

// GenerateSeriesTimestamp writes GENERATE_SERIES(start, stop, step) for timestamps.
func GenerateSeriesTimestamp(start, stop deform.Expr[time.Time], step deform.Expr[Interval]) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.CallRows("GENERATE_SERIES", start, stop, step))
}

// GenerateSubscripts writes GENERATE_SUBSCRIPTS(arr, dim [, reverse]).
func GenerateSubscripts(arr, dim deform.Node, reverse ...deform.Expr[bool]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.CallRows("GENERATE_SUBSCRIPTS", arr, dim, build.List(reverse)))
}
