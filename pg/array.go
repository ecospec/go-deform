package pg

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
)

// ArrayAppend writes ARRAY_APPEND(arr, elem).
func ArrayAppend[T any](arr deform.Expr[Array[T]], elem deform.Expr[T]) deform.ScalarExpr[Array[T]] {
	return deform.ExprFromNode[Array[T]](db.Call("ARRAY_APPEND", arr, elem))
}

// ArrayCat writes ARRAY_CAT(a, b).
func ArrayCat[T any](a, b deform.Expr[Array[T]]) deform.ScalarExpr[Array[T]] {
	return deform.ExprFromNode[Array[T]](db.Call("ARRAY_CAT", a, b))
}

// ArrayDims writes ARRAY_DIMS(arr), which can be NULL for arguments that are not.
func ArrayDims(arr deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Nullable(db.Call("ARRAY_DIMS", arr)))
}

// ArrayFill writes ARRAY_FILL(val, dims, lowerBounds).
func ArrayFill[T any](val deform.Expr[T], dims deform.Node, lowerBounds ...deform.Node) deform.ScalarExpr[Array[T]] {
	return deform.ExprFromNode[Array[T]](db.Call("ARRAY_FILL", val, dims, build.List(lowerBounds)))
}

// ArrayLength writes ARRAY_LENGTH(arr, dim), which can be NULL for arguments that are not.
func ArrayLength(arr, dim deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.Nullable(db.Call("ARRAY_LENGTH", arr, dim)))
}

// ArrayLower writes ARRAY_LOWER(arr, dim), which can be NULL for arguments that are not.
func ArrayLower(arr, dim deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.Nullable(db.Call("ARRAY_LOWER", arr, dim)))
}

// ArrayNDims writes ARRAY_NDIMS(arr), which can be NULL for arguments that are not.
func ArrayNDims(arr deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.Nullable(db.Call("ARRAY_NDIMS", arr)))
}

// ArrayPosition writes ARRAY_POSITION(arr, elem, start), which can be NULL for arguments that are not.
func ArrayPosition[T any](arr deform.Expr[Array[T]], elem deform.Expr[T], start ...deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.Nullable(db.Call("ARRAY_POSITION", arr, elem, build.List(start))))
}

// ArrayPositions writes ARRAY_POSITIONS(arr, elem).
func ArrayPositions[T any](arr deform.Expr[Array[T]], elem deform.Expr[T]) deform.ScalarExpr[Array[int64]] {
	return deform.ExprFromNode[Array[int64]](db.Call("ARRAY_POSITIONS", arr, elem))
}

// ArrayPrepend writes ARRAY_PREPEND(elem, arr).
func ArrayPrepend[T any](elem deform.Expr[T], arr deform.Expr[Array[T]]) deform.ScalarExpr[Array[T]] {
	return deform.ExprFromNode[Array[T]](db.Call("ARRAY_PREPEND", elem, arr))
}

// ArrayRemove writes ARRAY_REMOVE(arr, elem).
func ArrayRemove[T any](arr deform.Expr[Array[T]], elem deform.Expr[T]) deform.ScalarExpr[Array[T]] {
	return deform.ExprFromNode[Array[T]](db.Call("ARRAY_REMOVE", arr, elem))
}

// ArrayReplace writes ARRAY_REPLACE(arr, oldElem, newElem).
func ArrayReplace[T any](arr deform.Expr[Array[T]], oldElem, newElem deform.Expr[T]) deform.ScalarExpr[Array[T]] {
	return deform.ExprFromNode[Array[T]](db.Call("ARRAY_REPLACE", arr, oldElem, newElem))
}

// ArraySample writes ARRAY_SAMPLE(arr, n).
func ArraySample[T any](arr deform.Expr[Array[T]], n deform.Node) deform.ScalarExpr[Array[T]] {
	return deform.ExprFromNode[Array[T]](db.Call("ARRAY_SAMPLE", arr, n))
}

// ArrayShuffle writes ARRAY_SHUFFLE(arr).
func ArrayShuffle[T any](arr deform.Expr[Array[T]]) deform.ScalarExpr[Array[T]] {
	return deform.ExprFromNode[Array[T]](db.Call("ARRAY_SHUFFLE", arr))
}

// ArraySort writes ARRAY_SORT(arr [, descending [, nulls_first]]) (PostgreSQL 18+).
func ArraySort[T any](arr deform.Expr[Array[T]], opts ...deform.Node) deform.ScalarExpr[Array[T]] {
	return deform.ExprFromNode[Array[T]](build.Since(18, db.Call("ARRAY_SORT", arr, build.List(opts))))
}

// ArrayToString writes ARRAY_TO_STRING(arr, sep, nullStr).
func ArrayToString(arr deform.Node, sep deform.Expr[string], nullStr ...deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("ARRAY_TO_STRING", arr, sep, build.List(nullStr)))
}

// ArrayUpper writes ARRAY_UPPER(arr, dim), which can be NULL for arguments that are not.
func ArrayUpper(arr, dim deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.Nullable(db.Call("ARRAY_UPPER", arr, dim)))
}

// Cardinality writes CARDINALITY(arr).
func Cardinality(arr deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("CARDINALITY", arr))
}

// StringToArray writes STRING_TO_ARRAY(str, sep, nullStr).
func StringToArray(str, sep deform.Expr[string], nullStr ...deform.Expr[string]) deform.ScalarExpr[Array[string]] {
	return deform.ExprFromNode[Array[string]](db.Call("STRING_TO_ARRAY", str, sep, build.List(nullStr)))
}

// TrimArray writes TRIM_ARRAY(arr, n).
func TrimArray[T any](arr deform.Expr[Array[T]], n deform.Node) deform.ScalarExpr[Array[T]] {
	return deform.ExprFromNode[Array[T]](db.Call("TRIM_ARRAY", arr, n))
}

// Unnest writes UNNEST(arr).
func Unnest[T any](arr deform.Expr[Array[T]]) deform.ScalarExpr[T] {
	return deform.ExprFromNode[T](db.CallRows("UNNEST", arr))
}

// ArrayConcat writes lhs || rhs.
func ArrayConcat[T any](lhs, rhs deform.Expr[Array[T]]) deform.ScalarExpr[Array[T]] {
	return deform.ExprFromNode[Array[T]](db.Infix("||", lhs, rhs))
}

// EqAny writes PostgreSQL `col = ANY($1::<type>[])` (or `col = ANY($1)` without type metadata).
// An empty vals slice writes FALSE to avoid SQL three-valued logic issues.
func EqAny[V any](col deform.Expr[V], vals []V) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("= ANY", col, deform.Array[V](vals))))
}

// EqAnyExpr writes PostgreSQL `col = ANY(arr)` with a PostgreSQL dialect guard.
func EqAnyExpr[V any](col deform.Expr[V], arr deform.Expr[Array[V]]) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("= ANY", col, arr)))
}

// NeqAll writes PostgreSQL `col <> ALL($1::<type>[])` (or `col <> ALL($1)` without type metadata).
// An empty vals slice writes TRUE.
func NeqAll[V any](col deform.Expr[V], vals []V) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("<> ALL", col, deform.Array[V](vals))))
}

// EqAnyArray writes lhs = ANY arr.
func EqAnyArray[V any](lhs deform.Expr[V], arr deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("= ANY", lhs, arr)))
}

// NeqAllArray writes lhs <> ALL arr.
func NeqAllArray[V any](lhs deform.Expr[V], arr deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("<> ALL", lhs, arr)))
}

// OpAnyArray writes op  ANY lhs.
func OpAnyArray(op string, lhs, arr deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix(op+" ANY", lhs, arr)))
}

// OpAllArray writes op  ALL lhs.
func OpAllArray(op string, lhs, arr deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix(op+" ALL", lhs, arr)))
}

// OpAnySub writes lhs op ANY (q), for = ANY, > ANY and the like.
func OpAnySub(op string, lhs deform.Node, q deform.AnyQuery) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix(op+" ANY", lhs, q))
}

// OpAllSub writes lhs op ALL (q), for = ALL, > ALL and the like.
func OpAllSub(op string, lhs deform.Node, q deform.AnyQuery) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix(op+" ALL", lhs, q))
}

// ArrayAt writes arr[idx] (parenthesizing non-column array expressions as required by PostgreSQL).
func ArrayAt[T any](arr deform.Expr[Array[T]], idx deform.Node) deform.ScalarExpr[T] {
	return deform.ExprFromNode[T](build.Nullable(db.Syntax("SUBSCRIPT", arr, idx)))
}

// ArraySlice writes arr[lo:hi]. Either lo or hi may be nil to omit that bound (arr[:hi] / arr[lo:] / arr[:]).
func ArraySlice[T any](arr deform.Expr[Array[T]], lo, hi deform.Node) deform.ScalarExpr[Array[T]] {
	return deform.ExprFromNode[Array[T]](db.Syntax("SUBSCRIPT", arr, lo, db.Keyword(":"), hi))
}

// ArrayLiteral writes PostgreSQL ARRAY[elem1, elem2, ...].
func ArrayLiteral[T any](elems ...deform.Node) deform.ScalarExpr[Array[T]] {
	return deform.ExprFromNode[Array[T]](db.Call("ARRAY", build.List(elems)))
}
