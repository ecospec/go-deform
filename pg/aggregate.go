package pg

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
)

// AnyValue writes ANY_VALUE(expr) (PostgreSQL 16+).
func AnyValue[V any](expr deform.Expr[V]) deform.NullAggExpr[V] {
	return deform.IRNullAggFromNode[V](build.TypeFromArgs(db.Agg("ANY_VALUE", expr)))
}

// ArrayAgg writes ARRAY_AGG(expr).
func ArrayAgg[V any](expr deform.Expr[V]) deform.NullAggExpr[Array[V]] {
	return deform.IRNullAggFromNode[Array[V]](build.TypeFromArgs(db.Agg("ARRAY_AGG", expr)))
}

// BitAndAgg writes BIT_AND(expr).
func BitAndAgg[V any](expr deform.Expr[V]) deform.NullAggExpr[V] {
	return deform.IRNullAggFromNode[V](db.Agg("BIT_AND", expr))
}

// BitOrAgg writes BIT_OR(expr).
func BitOrAgg[V any](expr deform.Expr[V]) deform.NullAggExpr[V] {
	return deform.IRNullAggFromNode[V](db.Agg("BIT_OR", expr))
}

// BitXorAgg writes BIT_XOR(expr).
func BitXorAgg[V any](expr deform.Expr[V]) deform.NullAggExpr[V] {
	return deform.IRNullAggFromNode[V](db.Agg("BIT_XOR", expr))
}

// BoolAnd writes BOOL_AND(expr).
func BoolAnd(expr deform.Expr[bool]) deform.NullAggExpr[bool] {
	return deform.IRNullAggFromNode[bool](db.Agg("BOOL_AND", expr))
}

// BoolOr writes BOOL_OR(expr).
func BoolOr(expr deform.Expr[bool]) deform.NullAggExpr[bool] {
	return deform.IRNullAggFromNode[bool](db.Agg("BOOL_OR", expr))
}

// Every writes EVERY(expr).
func Every(expr deform.Expr[bool]) deform.NullAggExpr[bool] {
	return deform.IRNullAggFromNode[bool](db.Agg("EVERY", expr))
}

// Corr writes CORR(y, x).
func Corr[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("CORR", y, x))
}

// CovarPop writes COVAR_POP(y, x).
func CovarPop[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("COVAR_POP", y, x))
}

// CovarSamp writes COVAR_SAMP(y, x).
func CovarSamp[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("COVAR_SAMP", y, x))
}

// JSONAgg writes JSON_AGG(expr).
func JSONAgg(expr deform.Node) deform.NullAggExpr[RawJSON] {
	return deform.IRNullAggFromNode[RawJSON](build.TypeFromArgs(db.Agg("JSON_AGG", expr)))
}

// JSONAggStrict writes JSON_AGG_STRICT(expr).
func JSONAggStrict(expr deform.Node) deform.NullAggExpr[RawJSON] {
	return deform.IRNullAggFromNode[RawJSON](build.TypeFromArgs(db.Agg("JSON_AGG_STRICT", expr)))
}

// JSONBAgg writes JSONB_AGG(expr).
func JSONBAgg(expr deform.Node) deform.NullAggExpr[RawJSON] {
	return deform.IRNullAggFromNode[RawJSON](build.TypeFromArgs(db.Agg("JSONB_AGG", expr)))
}

// JSONBAggStrict writes JSONB_AGG_STRICT(expr).
func JSONBAggStrict(expr deform.Node) deform.NullAggExpr[RawJSON] {
	return deform.IRNullAggFromNode[RawJSON](build.TypeFromArgs(db.Agg("JSONB_AGG_STRICT", expr)))
}

// JSONObjectAgg writes JSON_OBJECT_AGG(key, val).
func JSONObjectAgg(key, val deform.Node) deform.NullAggExpr[RawJSON] {
	return deform.IRNullAggFromNode[RawJSON](build.TypeFromArgs(db.Agg("JSON_OBJECT_AGG", key, val)))
}

// JSONObjectAggStrict writes JSON_OBJECT_AGG_STRICT(key, val).
func JSONObjectAggStrict(key, val deform.Node) deform.NullAggExpr[RawJSON] {
	return deform.IRNullAggFromNode[RawJSON](build.TypeFromArgs(db.Agg("JSON_OBJECT_AGG_STRICT", key, val)))
}

// JSONBObjectAgg writes JSONB_OBJECT_AGG(key, val).
func JSONBObjectAgg(key, val deform.Node) deform.NullAggExpr[RawJSON] {
	return deform.IRNullAggFromNode[RawJSON](build.TypeFromArgs(db.Agg("JSONB_OBJECT_AGG", key, val)))
}

// JSONBObjectAggStrict writes JSONB_OBJECT_AGG_STRICT(key, val).
func JSONBObjectAggStrict(key, val deform.Node) deform.NullAggExpr[RawJSON] {
	return deform.IRNullAggFromNode[RawJSON](build.TypeFromArgs(db.Agg("JSONB_OBJECT_AGG_STRICT", key, val)))
}

// JSONArrayAgg writes PostgreSQL 17 SQL/JSON JSON_ARRAYAGG(expr).
func JSONArrayAgg(expr deform.Node) deform.NullAggExpr[RawJSON] {
	return deform.IRNullAggFromNode[RawJSON](build.TypeFromArgs(db.Agg("JSON_ARRAYAGG", expr)))
}

// JSONObjectAggSQL writes PostgreSQL 17 SQL/JSON JSON_OBJECTAGG(key VALUE val).
func JSONObjectAggSQL(key, val deform.Node) deform.NullAggExpr[RawJSON] {
	return deform.IRNullAggFromNode[RawJSON](build.TypeFromArgs(db.Agg("JSON_OBJECTAGG", key, val)))
}

// RangeAgg writes RANGE_AGG(expr).
func RangeAgg[T any](expr deform.Node) deform.NullAggExpr[Multirange[T]] {
	return deform.IRNullAggFromNode[Multirange[T]](db.Agg("RANGE_AGG", expr))
}

// RangeIntersectAgg writes RANGE_INTERSECT_AGG(expr).
func RangeIntersectAgg[V any](expr deform.Expr[V]) deform.NullAggExpr[V] {
	return deform.IRNullAggFromNode[V](db.Agg("RANGE_INTERSECT_AGG", expr))
}

// RegrAvgX writes REGR_AVGX(y, x).
func RegrAvgX[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("REGR_AVGX", y, x))
}

// RegrAvgY writes REGR_AVGY(y, x).
func RegrAvgY[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("REGR_AVGY", y, x))
}

// RegrCount writes REGR_COUNT(y, x).
func RegrCount[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.AggExpr[int64] {
	return deform.IRAggFromNode[int64](db.Count("REGR_COUNT", y, x))
}

// RegrIntercept writes REGR_INTERCEPT(y, x).
func RegrIntercept[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("REGR_INTERCEPT", y, x))
}

// RegrR2 writes REGR_R2(y, x).
func RegrR2[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("REGR_R2", y, x))
}

// RegrSlope writes REGR_SLOPE(y, x).
func RegrSlope[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("REGR_SLOPE", y, x))
}

// RegrSXX writes REGR_SXX(y, x).
func RegrSXX[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("REGR_SXX", y, x))
}

// RegrSXY writes REGR_SXY(y, x).
func RegrSXY[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("REGR_SXY", y, x))
}

// RegrSYY writes REGR_SYY(y, x).
func RegrSYY[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("REGR_SYY", y, x))
}

// Stddev writes STDDEV(expr).
func Stddev[V any](expr deform.Expr[V]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("STDDEV", expr))
}

// StddevPop writes STDDEV_POP(expr).
func StddevPop[V any](expr deform.Expr[V]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("STDDEV_POP", expr))
}

// StddevSamp writes STDDEV_SAMP(expr).
func StddevSamp[V any](expr deform.Expr[V]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("STDDEV_SAMP", expr))
}

// VarPop writes VAR_POP(expr).
func VarPop[V any](expr deform.Expr[V]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("VAR_POP", expr))
}

// VarSamp writes VAR_SAMP(expr).
func VarSamp[V any](expr deform.Expr[V]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("VAR_SAMP", expr))
}

// Variance writes VARIANCE(expr).
func Variance[V any](expr deform.Expr[V]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("VARIANCE", expr))
}

// XMLAgg writes XMLAGG(expr).
func XMLAgg(expr deform.Expr[XML]) deform.NullAggExpr[XML] {
	return deform.IRNullAggFromNode[XML](db.Agg("XMLAGG", expr))
}

// PercentileCont writes PERCENTILE_CONT(fraction).
func PercentileCont(fraction deform.Expr[float64]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("PERCENTILE_CONT", fraction))
}

// PercentileContArray writes PERCENTILE_CONT(fractions).
func PercentileContArray(fractions deform.Expr[Array[float64]]) deform.NullAggExpr[Array[float64]] {
	return deform.IRNullAggFromNode[Array[float64]](build.TypeFromArgs(db.Agg("PERCENTILE_CONT", fractions)))
}

// PercentileDisc writes PERCENTILE_DISC(fraction).
func PercentileDisc[V any](fraction deform.Expr[float64]) deform.NullAggExpr[V] {
	return deform.IRNullAggFromNode[V](db.Agg("PERCENTILE_DISC", fraction))
}

// PercentileDiscArray writes PERCENTILE_DISC(fractions).
func PercentileDiscArray[V any](fractions deform.Expr[Array[float64]]) deform.NullAggExpr[Array[V]] {
	return deform.IRNullAggFromNode[Array[V]](build.TypeFromArgs(db.Agg("PERCENTILE_DISC", fractions)))
}

// RankWithin writes RANK(args...) for use with .WithinGroup(orders...).
func RankWithin(args ...deform.Node) deform.AggExpr[int64] {
	return deform.IRAggFromNode[int64](db.Count("RANK", build.List(args)))
}

// DenseRankWithin writes DENSE_RANK(args...) for use with .WithinGroup(orders...).
func DenseRankWithin(args ...deform.Node) deform.AggExpr[int64] {
	return deform.IRAggFromNode[int64](db.Count("DENSE_RANK", build.List(args)))
}

// PercentRankWithin writes PERCENT_RANK(args...) for use with .WithinGroup(orders...).
func PercentRankWithin(args ...deform.Node) deform.AggExpr[float64] {
	return deform.IRAggFromNode[float64](db.Count("PERCENT_RANK", build.List(args)))
}

// CumeDistWithin writes CUME_DIST(args...) for use with .WithinGroup(orders...).
func CumeDistWithin(args ...deform.Node) deform.AggExpr[float64] {
	return deform.IRAggFromNode[float64](db.Count("CUME_DIST", build.List(args)))
}

// Grouping writes GROUPING(expr1, ...) returning the bitmask of ungrouped columns.
func Grouping(exprs ...deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("GROUPING", build.List(exprs)))
}

// GroupingSets writes GROUPING SETS ((...), (...), ()) for SelectQuery.GroupBy.
func GroupingSets(sets ...[]deform.Node) deform.ScalarExpr[any] {
	return deform.ExprFromNode[any](db.Syntax("GROUPING SETS", groups(sets)))
}

// Rollup writes ROLLUP(expr1, ...) for SelectQuery.GroupBy.
func Rollup(exprs ...deform.Node) deform.ScalarExpr[any] {
	return deform.ExprFromNode[any](db.Call("ROLLUP", build.List(exprs)))
}

// Cube writes CUBE(expr1, ...) for SelectQuery.GroupBy.
func Cube(exprs ...deform.Node) deform.ScalarExpr[any] {
	return deform.ExprFromNode[any](db.Call("CUBE", build.List(exprs)))
}
