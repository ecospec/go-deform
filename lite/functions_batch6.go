//go:build batch6

package lite

// The functions in this file are not part of the first release: no use case of the catalogue names them. Each is
// taken in after its NULL rule, its place and its result type have been checked on a server. Until then write
// lite.Call, lite.NullCall or lite.CallAgg. Build with -tags batch6 to compile them.

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
)

// Acosh writes acosh(x), which can be NULL for arguments that are not.
func Acosh[N deform.Number](x deform.Expr[N]) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call("acosh", x)))
}

// Asinh writes asinh(x), which can be NULL for arguments that are not.
func Asinh[N deform.Number](x deform.Expr[N]) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call("asinh", x)))
}

// Atanh writes atanh(x), which can be NULL for arguments that are not.
func Atanh[N deform.Number](x deform.Expr[N]) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call("atanh", x)))
}

// Cosh writes cosh(x), which can be NULL for arguments that are not.
func Cosh[N deform.Number](x deform.Expr[N]) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call("cosh", x)))
}

// JSONArrayInsert writes json_array_insert(doc, path, v, more).
func JSONArrayInsert(doc deform.Node, path string, v any, more ...any) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("json_array_insert", doc, path, v, build.Nodes(more...)))
}

// JSONBArray writes jsonb_array(xs).
func JSONBArray(xs ...deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("jsonb_array", build.List(xs)))
}

// JSONBArrayInsert writes jsonb_array_insert(doc, path, v, more).
func JSONBArrayInsert(doc deform.Node, path string, v any, more ...any) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("jsonb_array_insert", doc, path, v, build.Nodes(more...)))
}

// JSONBExtract writes jsonb_extract(doc, path, more), which can be NULL for arguments that are not.
func JSONBExtract(doc deform.Node, path string, more ...string) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("jsonb_extract", doc, path, build.Values(more))))
}

// JSONBExtractExpr writes jsonb_extract(doc, path, more), with expressions after the first operand, which can be NULL for arguments that are not.
func JSONBExtractExpr(doc deform.Node, path deform.Expr[string], more ...deform.Expr[string]) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("jsonb_extract", doc, path, build.List(more))))
}

// JSONBInsert writes jsonb_insert(doc, path, v, more).
func JSONBInsert(doc deform.Node, path string, v any, more ...any) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("jsonb_insert", doc, path, v, build.Nodes(more...)))
}

// JSONBObject writes jsonb_object(kvs).
func JSONBObject(kvs ...deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("jsonb_object", build.List(kvs)))
}

// JSONBPatch writes jsonb_patch(doc, patch).
func JSONBPatch(doc, patch deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("jsonb_patch", doc, patch))
}

// JSONBReplace writes jsonb_replace(doc, path, v, more).
func JSONBReplace(doc deform.Node, path string, v any, more ...any) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("jsonb_replace", doc, path, v, build.Nodes(more...)))
}

// JSONErrorPosition writes json_error_position(x).
func JSONErrorPosition(x deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("json_error_position", x))
}

// JSONPretty writes json_pretty(doc).
func JSONPretty(doc deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("json_pretty", doc))
}

// JSONReplace writes json_replace(doc, path, v, more).
func JSONReplace(doc deform.Node, path string, v any, more ...any) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("json_replace", doc, path, v, build.Nodes(more...)))
}

// Log2 writes log2(x), which can be NULL for arguments that are not.
func Log2[N deform.Number](x deform.Expr[N]) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call("log2", x)))
}

// Percentile writes percentile(x, p), NULL for an empty group.
func Percentile[N deform.Number](x deform.Expr[N], p float64) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("percentile", x, p))
}

// PercentileDisc writes percentile_disc(x, fraction), NULL for an empty group.
func PercentileDisc[N deform.Number](x deform.Expr[N], fraction float64) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("percentile_disc", x, fraction))
}

// PercentileDiscExpr writes percentile_disc(x, fraction), with expressions after the first operand, NULL for an empty group.
func PercentileDiscExpr[N deform.Number](x deform.Expr[N], fraction deform.Expr[float64]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("percentile_disc", x, fraction))
}

// PercentileExpr writes percentile(x, p), with expressions after the first operand, NULL for an empty group.
func PercentileExpr[N deform.Number](x deform.Expr[N], p deform.Expr[float64]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("percentile", x, p))
}

// Sinh writes sinh(x), which can be NULL for arguments that are not.
func Sinh[N deform.Number](x deform.Expr[N]) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call("sinh", x)))
}

// SQLiteCompileOptionGet writes sqlite_compileoption_get(n), which can be NULL for arguments that are not.
func SQLiteCompileOptionGet(n int) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("sqlite_compileoption_get", n)))
}

// SQLiteSourceID writes sqlite_source_id().
func SQLiteSourceID() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Never(db.Call("sqlite_source_id")))
}

// Tanh writes tanh(x), which can be NULL for arguments that are not.
func Tanh[N deform.Number](x deform.Expr[N]) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call("tanh", x)))
}

// Unicode writes unicode(s).
func Unicode(s deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("unicode", s))
}

// Unistr writes unistr(s).
func Unistr(s deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("unistr", s))
}

// UnistrQuote writes unistr_quote(x).
func UnistrQuote(x deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("unistr_quote", x))
}

// UUIDBlob writes uuid_blob(x), which can be NULL for arguments that are not.
func UUIDBlob(x deform.Node) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("uuid_blob", x)))
}

// UUIDStr writes uuid_str(x), which can be NULL for arguments that are not.
func UUIDStr(x deform.Node) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("uuid_str", x)))
}
