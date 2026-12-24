package lite

import (
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
	"github.com/ecospec/go-deform/internal/sqltext"
)

// dateModifiers binds the modifiers of a date function. They are constants because SQLite gives NULL for a
// modifier it does not know, and no error.
func dateModifiers(ms []sqltext.Constant_orUseUnsafeSQL) []*ir.Node {
	nodes := make([]*ir.Node, len(ms))
	for i, m := range ms {
		nodes[i] = ir.Param(string(m))
	}
	return nodes
}

// Avg writes avg(x), NULL for an empty group.
func Avg[N deform.Number](x deform.Expr[N]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("avg", x))
}

// Changes writes changes().
func Changes() deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.SameConn(build.Never(db.Call("changes"))))
}

// Char writes char(codes).
func Char(codes ...deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("char", build.List(codes)))
}

// CurrentDate writes current_date.
func CurrentDate() deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](build.Never(db.Keyword("current_date")))
}

// CurrentTime writes current_time.
func CurrentTime() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Never(db.Keyword("current_time")))
}

// DateTime writes datetime(x, modifiers). Here and in JulianDay, StrfTime, Time and UnixEpoch a modifier is a
// constant such as "+1 day". One computed at run time goes through Call, or StrfTimeExpr, as an expression.
func DateTime(x deform.Node, modifiers ...sqltext.Constant_orUseUnsafeSQL) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("datetime", x, dateModifiers(modifiers)))
}

// Format writes format(format, args).
func Format(format string, args ...deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("format", format, build.List(args)))
}

// GroupConcat writes group_concat(x, separator), or group_concat(x) without a separator, which joins with a
// comma. It is NULL for an empty group. More than one separator is an error of ToSQL.
func GroupConcat(x deform.Node, separator ...string) deform.NullAggExpr[string] {
	return deform.IRNullAggFromNode[string](db.Agg("group_concat", x, build.Values(separator)))
}

// GroupConcatExpr writes group_concat(x, sep), with expressions after the first operand, NULL for an empty group.
func GroupConcatExpr(x deform.Node, sep deform.Expr[string]) deform.NullAggExpr[string] {
	return deform.IRNullAggFromNode[string](db.Agg("group_concat", x, sep))
}

// Hex writes hex(x).
func Hex(x deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("hex", x))
}

// Instr writes instr(s, substr).
func Instr(s deform.Expr[string], substr string) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("instr", s, substr))
}

// InstrExpr writes instr(s, substr), with expressions after the first operand.
func InstrExpr(s, substr deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("instr", s, substr))
}

// JSON writes json(x).
func JSON(x deform.Node) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("json", x))
}

// JSONArray writes json_array(xs). A Val is bound as JSON text, json(?), so true stays true.
func JSONArray(xs ...deform.Node) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("json_array", build.List(xs)))
}

// JSONArrayLength writes json_array_length(doc, path), which can be NULL for arguments that are not.
func JSONArrayLength(doc deform.Node, path ...string) deform.NullScalarExpr[int64] {
	return deform.IRNullExprFromNode[int64](build.Nullable(db.Call("json_array_length", doc, build.Values(path))))
}

// JSONGroupArray writes json_group_array(x), never NULL.
func JSONGroupArray(x deform.Node) deform.AggExpr[deform.RawJSON] {
	return deform.IRAggFromNode[deform.RawJSON](db.Count("json_group_array", x))
}

// JSONGroupObject writes json_group_object(k, v), never NULL.
func JSONGroupObject(k, v deform.Node) deform.AggExpr[deform.RawJSON] {
	return deform.IRAggFromNode[deform.RawJSON](db.Count("json_group_object", k, v))
}

// JSONInsert writes json_insert(doc, path, v, more).
func JSONInsert(doc deform.Node, path string, v any, more ...any) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("json_insert", doc, path, v, build.Nodes(more...)))
}

// JSONObject writes json_object(kvs). A value that is a Val is bound as JSON text, json(?), so true stays true; a key is
// bound as it is.
func JSONObject(kvs ...deform.Node) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("json_object", build.List(kvs)))
}

// JSONPatch writes json_patch(doc, patch).
func JSONPatch(doc, patch deform.Node) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("json_patch", doc, patch))
}

// JSONQuote writes json_quote(x).
func JSONQuote(x deform.Node) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("json_quote", x))
}

// JSONRemove writes json_remove(doc, path, more).
func JSONRemove(doc deform.Node, path string, more ...string) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("json_remove", doc, path, build.Values(more)))
}

// JSONSet writes json_set(doc, path, v, more).
func JSONSet(doc deform.Node, path string, v any, more ...any) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("json_set", doc, path, v, build.Nodes(more...)))
}

// JSONType writes json_type(doc, path), which can be NULL for arguments that are not.
func JSONType(doc deform.Node, path ...string) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("json_type", doc, build.Values(path))))
}

// JSONValid writes json_valid(x).
func JSONValid(x deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("json_valid", x))
}

// JSONB writes jsonb(x).
func JSONB(x deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("jsonb", x))
}

// JSONBGroupArray writes jsonb_group_array(x), never NULL.
func JSONBGroupArray(x deform.Node) deform.AggExpr[[]byte] {
	return deform.IRAggFromNode[[]byte](db.Count("jsonb_group_array", x))
}

// JSONBGroupObject writes jsonb_group_object(k, v), never NULL.
func JSONBGroupObject(k, v deform.Node) deform.AggExpr[[]byte] {
	return deform.IRAggFromNode[[]byte](db.Count("jsonb_group_object", k, v))
}

// JSONBRemove writes jsonb_remove(doc, path, more).
func JSONBRemove(doc deform.Node, path string, more ...string) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("jsonb_remove", doc, path, build.Values(more)))
}

// JSONBSet writes jsonb_set(doc, path, v, more).
func JSONBSet(doc deform.Node, path string, v any, more ...any) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("jsonb_set", doc, path, v, build.Nodes(more...)))
}

// JulianDay writes julianday(x, modifiers).
func JulianDay(x deform.Node, modifiers ...sqltext.Constant_orUseUnsafeSQL) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("julianday", x, dateModifiers(modifiers)))
}

// LastInsertRowID writes last_insert_rowid(). It changes with every row a statement inserts, so do not use it in an
// INSERT of several rows. After an INSERT through a view it is an earlier number, maybe of another table.
func LastInsertRowID() deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.SameConn(build.Never(db.Call("last_insert_rowid"))))
}

// Length writes length(x).
func Length(x deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("length", x))
}

// Log writes log(x), which can be NULL for arguments that are not.
func Log[N deform.Number](x deform.Expr[N]) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call("log", x)))
}

// Median writes median(x), NULL for an empty group.
func Median[N deform.Number](x deform.Expr[N]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("median", x))
}

// PercentileCont writes percentile_cont(x, fraction), NULL for an empty group.
func PercentileCont[N deform.Number](x deform.Expr[N], fraction float64) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("percentile_cont", x, fraction))
}

// PercentileContExpr writes percentile_cont(x, fraction), with expressions after the first operand, NULL for an empty group.
func PercentileContExpr[N deform.Number](x deform.Expr[N], fraction deform.Expr[float64]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("percentile_cont", x, fraction))
}

// Printf writes printf(format, args).
func Printf(format string, args ...deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("printf", format, build.List(args)))
}

// Quote writes quote(x).
func Quote(x deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("quote", x))
}

// Random writes random().
func Random() deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.Never(db.Call("random")))
}

// RandomBlob writes randomblob(n).
func RandomBlob(n int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("randomblob", n))
}

// Round writes round(x, decimals).
func Round[T, Res any](x deform.Operand[T, Res], decimals ...int) Res {
	return x.IRWrap(ir.Seal(db.Call("round", x, build.Values(decimals))))
}

// SQLiteCompileOptionUsed writes sqlite_compileoption_used(name).
func SQLiteCompileOptionUsed(name string) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("sqlite_compileoption_used", name))
}

// SQLiteVersion writes sqlite_version().
func SQLiteVersion() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Never(db.Call("sqlite_version")))
}

// StrfTime writes strftime(format, x, modifiers).
func StrfTime(format string, x deform.Node, modifiers ...sqltext.Constant_orUseUnsafeSQL) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("strftime", format, x, dateModifiers(modifiers)))
}

// StrfTimeExpr writes strftime(format, x, modifiers), with expressions after the first operand. SQLite gives NULL for a
// modifier it does not know, so check one that comes from input first.
func StrfTimeExpr(format deform.Expr[string], x deform.Node, modifiers ...deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("strftime", format, x, build.List(modifiers)))
}

// Time writes time(x, modifiers).
func Time(x deform.Node, modifiers ...sqltext.Constant_orUseUnsafeSQL) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("time", x, dateModifiers(modifiers)))
}

// TimeDiff writes timediff(a, b).
func TimeDiff(a, b deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("timediff", a, b))
}

// Total writes total(x), never NULL.
func Total[N deform.Number](x deform.Expr[N]) deform.AggExpr[float64] {
	return deform.IRAggFromNode[float64](db.Count("total", x))
}

// TotalChanges writes total_changes().
func TotalChanges() deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.SameConn(build.Never(db.Call("total_changes"))))
}

// Trunc writes trunc(x).
func Trunc[T, Res any](x deform.Operand[T, Res]) Res {
	return x.IRWrap(ir.Seal(db.Call("trunc", x)))
}

// TypeOf writes typeof(x).
func TypeOf(x deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("typeof", x))
}

// Unhex writes unhex(s), which can be NULL for arguments that are not.
func Unhex(s deform.Expr[string]) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("unhex", s)))
}

// UnixEpoch writes unixepoch(x, modifiers).
func UnixEpoch(x deform.Node, modifiers ...sqltext.Constant_orUseUnsafeSQL) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("unixepoch", x, dateModifiers(modifiers)))
}

// UUID writes uuid().
func UUID() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Never(db.Call("uuid")))
}

// ZeroBlob writes zeroblob(n).
func ZeroBlob(n int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("zeroblob", n))
}
