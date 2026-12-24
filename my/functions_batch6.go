//go:build batch6

package my

// The functions in this file are not part of the first release: no use case of the catalogue names them. Each is
// taken in after its NULL rule, its place and its result type have been checked on a server. Until then write
// my.Call, my.NullCall or my.CallAgg. Build with -tags batch6 to compile them.

import (
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
)

// AddTime writes ADDTIME(t, d).
func AddTime[Res any](t deform.Operand[time.Time, Res], d string) Res {
	return t.IRWrap(ir.Seal(db.Call("ADDTIME", t, d)))
}

// AddTimeExpr writes ADDTIME(t, d), with expressions after the first operand.
func AddTimeExpr[Res any](t deform.Operand[time.Time, Res], d deform.Expr[string]) Res {
	return t.IRWrap(ir.Seal(db.Call("ADDTIME", t, d)))
}

// ASCII writes ASCII(s).
func ASCII(s deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("ASCII", s))
}

// Benchmark writes BENCHMARK(count, x).
func Benchmark(count int64, x deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("BENCHMARK", count, x))
}

// BenchmarkExpr writes BENCHMARK(count, x), with expressions after the first operand.
func BenchmarkExpr(count deform.Expr[int64], x deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("BENCHMARK", count, x))
}

// Bin writes BIN(n).
func Bin[N deform.Number](n deform.Expr[N]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("BIN", n))
}

// BinToUUID writes BIN_TO_UUID(x, swap).
func BinToUUID(x deform.Expr[[]byte], swap ...bool) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("BIN_TO_UUID", x, build.Values(swap)))
}

// BitCount writes BIT_COUNT(x).
func BitCount(x deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("BIT_COUNT", x))
}

// BitLength writes BIT_LENGTH(s).
func BitLength(s deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("BIT_LENGTH", s))
}

// Character writes CHARACTER(codes).
func Character(codes ...deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("CHARACTER", build.List(codes)))
}

// Charset writes CHARSET(x).
func Charset(x deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("CHARSET", x))
}

// Coercibility writes COERCIBILITY(x).
func Coercibility(x deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("COERCIBILITY", x))
}

// Collation writes COLLATION(x).
func Collation(x deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("COLLATION", x))
}

// Compress writes COMPRESS(x).
func Compress(x deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("COMPRESS", x))
}

// Cot writes COT(x), which can be NULL for arguments that are not.
func Cot[N deform.Number](x deform.Expr[N]) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call("COT", x)))
}

// CurrentRole writes CURRENT_ROLE().
func CurrentRole() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Never(db.Call("CURRENT_ROLE")))
}

// CurrentTime writes CURRENT_TIME(fsp).
func CurrentTime(fsp ...int) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("CURRENT_TIME", build.Fixed(fsp)))
}

// CurTime writes CURTIME(fsp).
func CurTime(fsp ...int) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("CURTIME", build.Fixed(fsp)))
}

// DayName writes DAYNAME(t).
func DayName(t deform.Expr[time.Time]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("DAYNAME", t))
}

// ExportSet writes EXPORT_SET(bits, on, off, sep).
func ExportSet[N deform.Number](bits deform.Expr[N], on, off string, sep ...string) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("EXPORT_SET", bits, on, off, build.Values(sep)))
}

// ExportSetExpr writes EXPORT_SET(bits, on, off, sep), with expressions after the first operand.
func ExportSetExpr[N deform.Number](bits deform.Expr[N], on, off deform.Expr[string], sep ...deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("EXPORT_SET", bits, on, off, build.List(sep)))
}

// FormatBytes writes FORMAT_BYTES(x).
func FormatBytes[N deform.Number](x deform.Expr[N]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("FORMAT_BYTES", x))
}

// FormatPicoTime writes FORMAT_PICO_TIME(x).
func FormatPicoTime[N deform.Number](x deform.Expr[N]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("FORMAT_PICO_TIME", x))
}

// FromBase64 writes FROM_BASE64(s), which can be NULL for arguments that are not.
func FromBase64(s deform.Expr[string]) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("FROM_BASE64", s)))
}

// FromDays writes FROM_DAYS(n).
func FromDays[N deform.Number](n deform.Expr[N]) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("FROM_DAYS", n))
}

// GeometryCollection writes GEOMETRYCOLLECTION(gs).
func GeometryCollection(gs ...deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("GEOMETRYCOLLECTION", build.List(gs)))
}

// GTIDSubset writes GTID_SUBSET(a, b).
func GTIDSubset(a, b deform.Expr[string]) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("GTID_SUBSET", a, b))
}

// GTIDSubtract writes GTID_SUBTRACT(a, b).
func GTIDSubtract(a, b deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("GTID_SUBTRACT", a, b))
}

// ICUVersion writes ICU_VERSION().
func ICUVersion() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Never(db.Call("ICU_VERSION")))
}

// IsFreeLock writes IS_FREE_LOCK(name), which can be NULL for arguments that are not.
func IsFreeLock(name string) deform.NullScalarExpr[int64] {
	return deform.IRNullExprFromNode[int64](build.Nullable(db.Call("IS_FREE_LOCK", name)))
}

// IsIPv4 writes IS_IPV4(s).
func IsIPv4(s deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("IS_IPV4", s))
}

// IsIPv4Compat writes IS_IPV4_COMPAT(x).
func IsIPv4Compat(x deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("IS_IPV4_COMPAT", x))
}

// IsIPv4Mapped writes IS_IPV4_MAPPED(x).
func IsIPv4Mapped(x deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("IS_IPV4_MAPPED", x))
}

// IsIPv6 writes IS_IPV6(s).
func IsIPv6(s deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("IS_IPV6", s))
}

// IsUsedLock writes IS_USED_LOCK(name), which can be NULL for arguments that are not.
func IsUsedLock(name string) deform.NullScalarExpr[int64] {
	return deform.IRNullExprFromNode[int64](build.Nullable(db.Call("IS_USED_LOCK", name)))
}

// IsUUID writes IS_UUID(s).
func IsUUID(s deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("IS_UUID", s))
}

// JSONArrayInsert writes JSON_ARRAY_INSERT(doc, path, v, more).
func JSONArrayInsert(doc deform.Node, path string, v any, more ...any) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("JSON_ARRAY_INSERT", doc, path, v, build.Nodes(more...)))
}

// JSONDepth writes JSON_DEPTH(doc).
func JSONDepth(doc deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("JSON_DEPTH", doc))
}

// JSONMergePreserve writes JSON_MERGE_PRESERVE(docs).
func JSONMergePreserve(docs ...deform.Node) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("JSON_MERGE_PRESERVE", build.List(docs)))
}

// JSONPretty writes JSON_PRETTY(doc).
func JSONPretty(doc deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("JSON_PRETTY", doc))
}

// JSONReplace writes JSON_REPLACE(doc, path, v, more).
func JSONReplace(doc deform.Node, path string, v any, more ...any) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("JSON_REPLACE", doc, path, v, build.Nodes(more...)))
}

// JSONSchemaValid writes JSON_SCHEMA_VALID(schema, doc).
func JSONSchemaValid(schema string, doc deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("JSON_SCHEMA_VALID", schema, doc))
}

// JSONSchemaValidationReport writes JSON_SCHEMA_VALIDATION_REPORT(schema, doc).
func JSONSchemaValidationReport(schema string, doc deform.Node) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("JSON_SCHEMA_VALIDATION_REPORT", schema, doc))
}

// JSONSchemaValidationReportExpr writes JSON_SCHEMA_VALIDATION_REPORT(schema, doc), with expressions after the first operand.
func JSONSchemaValidationReportExpr(schema deform.Expr[string], doc deform.Node) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("JSON_SCHEMA_VALIDATION_REPORT", schema, doc))
}

// JSONSchemaValidExpr writes JSON_SCHEMA_VALID(schema, doc), with expressions after the first operand.
func JSONSchemaValidExpr(schema deform.Expr[string], doc deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("JSON_SCHEMA_VALID", schema, doc))
}

// JSONStorageFree writes JSON_STORAGE_FREE(doc).
func JSONStorageFree(doc deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("JSON_STORAGE_FREE", doc))
}

// JSONStorageSize writes JSON_STORAGE_SIZE(doc).
func JSONStorageSize(doc deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("JSON_STORAGE_SIZE", doc))
}

// LoadFile writes LOAD_FILE(s), which can be NULL for arguments that are not.
func LoadFile(s deform.Expr[string]) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("LOAD_FILE", s)))
}

// Log2 writes LOG2(x), which can be NULL for arguments that are not.
func Log2[N deform.Number](x deform.Expr[N]) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call("LOG2", x)))
}

// MakeSet writes MAKE_SET(bits, xs).
func MakeSet[N deform.Number](bits deform.Expr[N], xs ...string) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("MAKE_SET", bits, build.Values(xs)))
}

// MakeSetExpr writes MAKE_SET(bits, xs), with expressions after the first operand.
func MakeSetExpr[N deform.Number](bits deform.Expr[N], xs ...deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("MAKE_SET", bits, build.List(xs)))
}

// MakeTime writes MAKETIME(hour, minute, second), which can be NULL for arguments that are not.
func MakeTime[N deform.Number](hour deform.Expr[N], minute, second int) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("MAKETIME", hour, minute, second)))
}

// MakeTimeExpr writes MAKETIME(hour, minute, second), with expressions after the first operand, which can be NULL for arguments that are not.
func MakeTimeExpr[N deform.Number](hour deform.Expr[N], minute, second deform.Expr[int64]) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("MAKETIME", hour, minute, second)))
}

// MBRCoveredBy writes MBRCoveredBy(a, b).
func MBRCoveredBy(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("MBRCoveredBy", a, b))
}

// MBRCovers writes MBRCovers(a, b).
func MBRCovers(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("MBRCovers", a, b))
}

// MBRDisjoint writes MBRDisjoint(a, b).
func MBRDisjoint(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("MBRDisjoint", a, b))
}

// MBREquals writes MBREquals(a, b).
func MBREquals(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("MBREquals", a, b))
}

// MBROverlaps writes MBROverlaps(a, b).
func MBROverlaps(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("MBROverlaps", a, b))
}

// MBRTouches writes MBRTouches(a, b).
func MBRTouches(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("MBRTouches", a, b))
}

// MBRWithin writes MBRWithin(a, b).
func MBRWithin(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("MBRWithin", a, b))
}

// Microsecond writes MICROSECOND(t).
func Microsecond(t deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("MICROSECOND", t))
}

// MonthName writes MONTHNAME(t).
func MonthName(t deform.Expr[time.Time]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("MONTHNAME", t))
}

// Oct writes OCT(n).
func Oct[N deform.Number](n deform.Expr[N]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("OCT", n))
}

// Ord writes ORD(s).
func Ord(s deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("ORD", s))
}

// PeriodAdd writes PERIOD_ADD(p, months).
func PeriodAdd[N deform.Number](p deform.Expr[N], months int) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("PERIOD_ADD", p, months))
}

// PeriodAddExpr writes PERIOD_ADD(p, months), with expressions after the first operand.
func PeriodAddExpr[N deform.Number](p deform.Expr[N], months deform.Expr[int64]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("PERIOD_ADD", p, months))
}

// PeriodDiff writes PERIOD_DIFF(a, b).
func PeriodDiff[N deform.Number, M deform.Number](a deform.Expr[N], b deform.Expr[M]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("PERIOD_DIFF", a, b))
}

// PSCurrentThreadID writes PS_CURRENT_THREAD_ID(), which can be NULL for arguments that are not.
func PSCurrentThreadID() deform.NullScalarExpr[int64] {
	return deform.IRNullExprFromNode[int64](build.Nullable(db.Call("PS_CURRENT_THREAD_ID")))
}

// PSThreadID writes PS_THREAD_ID(id), which can be NULL for arguments that are not.
func PSThreadID[N deform.Number](id deform.Expr[N]) deform.NullScalarExpr[int64] {
	return deform.IRNullExprFromNode[int64](build.Nullable(db.Call("PS_THREAD_ID", id)))
}

// RandomBytes writes RANDOM_BYTES(n).
func RandomBytes(n int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("RANDOM_BYTES", n))
}

// RegexpInstr writes REGEXP_INSTR(s, pattern, opts).
func RegexpInstr(s deform.Expr[string], pattern string, opts ...any) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("REGEXP_INSTR", s, pattern, build.Nodes(opts...)))
}

// RegexpInstrExpr writes REGEXP_INSTR(s, pattern, opts), with expressions after the first operand.
func RegexpInstrExpr(s, pattern deform.Expr[string], opts ...any) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("REGEXP_INSTR", s, pattern, build.Nodes(opts...)))
}

// RegexpSubstr writes REGEXP_SUBSTR(s, pattern, opts), which can be NULL for arguments that are not.
func RegexpSubstr(s deform.Expr[string], pattern string, opts ...any) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("REGEXP_SUBSTR", s, pattern, build.Nodes(opts...))))
}

// RegexpSubstrExpr writes REGEXP_SUBSTR(s, pattern, opts), with expressions after the first operand, which can be NULL for arguments that are not.
func RegexpSubstrExpr(s, pattern deform.Expr[string], opts ...any) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("REGEXP_SUBSTR", s, pattern, build.Nodes(opts...))))
}

// ReleaseAllLocks writes RELEASE_ALL_LOCKS().
func ReleaseAllLocks() deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.Never(onConn(db.Call("RELEASE_ALL_LOCKS"))))
}

// Repeat writes REPEAT(s, n).
func Repeat[Res any](s deform.Operand[string, Res], n int) Res {
	return s.IRWrap(ir.Seal(db.Call("REPEAT", s, n)))
}

// RepeatExpr writes REPEAT(s, n), with expressions after the first operand.
func RepeatExpr[Res any](s deform.Operand[string, Res], n deform.Expr[int64]) Res {
	return s.IRWrap(ir.Seal(db.Call("REPEAT", s, n)))
}

// Reverse writes REVERSE(s).
func Reverse[Res any](s deform.Operand[string, Res]) Res {
	return s.IRWrap(ir.Seal(db.Call("REVERSE", s)))
}

// RolesGraphml writes ROLES_GRAPHML().
func RolesGraphml() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Never(db.Call("ROLES_GRAPHML")))
}

// RPad writes RPAD(s, n, fill).
func RPad[Res any](s deform.Operand[string, Res], n int, fill string) Res {
	return s.IRWrap(ir.Seal(db.Call("RPAD", s, n, fill)))
}

// RPadExpr writes RPAD(s, n, fill), with expressions after the first operand.
func RPadExpr[Res any](s deform.Operand[string, Res], n deform.Expr[int64], fill deform.Expr[string]) Res {
	return s.IRWrap(ir.Seal(db.Call("RPAD", s, n, fill)))
}

// Second writes SECOND(t).
func Second(t deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("SECOND", t))
}

// SecToTime writes SEC_TO_TIME(n).
func SecToTime[N deform.Number](n deform.Expr[N]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("SEC_TO_TIME", n))
}

// SHA1 writes SHA1(x).
func SHA1(x deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("SHA1", x))
}

// SourcePosWait writes SOURCE_POS_WAIT(log, pos, timeout), which can be NULL for arguments that are not.
func SourcePosWait(log string, pos int64, timeout ...int) deform.NullScalarExpr[int64] {
	return deform.IRNullExprFromNode[int64](build.Nullable(db.Call("SOURCE_POS_WAIT", log, pos, build.Values(timeout))))
}

// Space writes SPACE(n).
func Space[N deform.Number](n deform.Expr[N]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("SPACE", n))
}

// STArea writes ST_Area(g).
func STArea(g deform.Node) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ST_Area", g))
}

// StatementDigest writes STATEMENT_DIGEST(s).
func StatementDigest(s deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("STATEMENT_DIGEST", s))
}

// StatementDigestText writes STATEMENT_DIGEST_TEXT(s).
func StatementDigestText(s deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("STATEMENT_DIGEST_TEXT", s))
}

// STBufferStrategy writes ST_Buffer_Strategy(name, points).
func STBufferStrategy(name string, points ...float64) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_Buffer_Strategy", name, build.Values(points)))
}

// STConvexHull writes ST_ConvexHull(g), which can be NULL for arguments that are not.
func STConvexHull(g deform.Node) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("ST_ConvexHull", g)))
}

// STCrosses writes ST_Crosses(a, b).
func STCrosses(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ST_Crosses", a, b))
}

// STDifference writes ST_Difference(a, b).
func STDifference(a, b deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_Difference", a, b))
}

// STDimension writes ST_Dimension(g).
func STDimension(g deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("ST_Dimension", g))
}

// STDisjoint writes ST_Disjoint(a, b).
func STDisjoint(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ST_Disjoint", a, b))
}

// STEndPoint writes ST_EndPoint(g), which can be NULL for arguments that are not.
func STEndPoint(g deform.Node) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("ST_EndPoint", g)))
}

// STExteriorRing writes ST_ExteriorRing(g), which can be NULL for arguments that are not.
func STExteriorRing(g deform.Node) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("ST_ExteriorRing", g)))
}

// STFrechetDistance writes ST_FrechetDistance(a, b), which can be NULL for arguments that are not.
func STFrechetDistance(a, b deform.Node) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call("ST_FrechetDistance", a, b)))
}

// STGeomCollFromText writes ST_GeomCollFromText(s, srid).
func STGeomCollFromText(s deform.Expr[string], srid ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_GeomCollFromText", s, build.Values(srid)))
}

// STGeomCollFromWKB writes ST_GeomCollFromWKB(x, srid).
func STGeomCollFromWKB(x deform.Expr[[]byte], srid ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_GeomCollFromWKB", x, build.Values(srid)))
}

// STGeometryN writes ST_GeometryN(g, n), which can be NULL for arguments that are not.
func STGeometryN(g deform.Node, n int) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("ST_GeometryN", g, n)))
}

// STGeometryNExpr writes ST_GeometryN(g, n), with expressions after the first operand, which can be NULL for arguments that are not.
func STGeometryNExpr(g deform.Node, n deform.Expr[int64]) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("ST_GeometryN", g, n)))
}

// STHausdorffDistance writes ST_HausdorffDistance(a, b), which can be NULL for arguments that are not.
func STHausdorffDistance(a, b deform.Node) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call("ST_HausdorffDistance", a, b)))
}

// STInteriorRingN writes ST_InteriorRingN(g, n), which can be NULL for arguments that are not.
func STInteriorRingN(g deform.Node, n int) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("ST_InteriorRingN", g, n)))
}

// STInteriorRingNExpr writes ST_InteriorRingN(g, n), with expressions after the first operand, which can be NULL for arguments that are not.
func STInteriorRingNExpr(g deform.Node, n deform.Expr[int64]) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("ST_InteriorRingN", g, n)))
}

// STIntersection writes ST_Intersection(a, b).
func STIntersection(a, b deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_Intersection", a, b))
}

// STIntersects writes ST_Intersects(a, b).
func STIntersects(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ST_Intersects", a, b))
}

// STIsClosed writes ST_IsClosed(g).
func STIsClosed(g deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ST_IsClosed", g))
}

// STIsEmpty writes ST_IsEmpty(g).
func STIsEmpty(g deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ST_IsEmpty", g))
}

// STIsSimple writes ST_IsSimple(g).
func STIsSimple(g deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ST_IsSimple", g))
}

// STIsValid writes ST_IsValid(g).
func STIsValid(g deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ST_IsValid", g))
}

// STLatFromGeoHash writes ST_LatFromGeoHash(s).
func STLatFromGeoHash(s deform.Expr[string]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ST_LatFromGeoHash", s))
}

// STLineFromText writes ST_LineFromText(s, srid).
func STLineFromText(s deform.Expr[string], srid ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_LineFromText", s, build.Values(srid)))
}

// STLineFromWKB writes ST_LineFromWKB(x, srid).
func STLineFromWKB(x deform.Expr[[]byte], srid ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_LineFromWKB", x, build.Values(srid)))
}

// STLineInterpolatePoint writes ST_LineInterpolatePoint(g, fraction).
func STLineInterpolatePoint(g deform.Node, fraction float64) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_LineInterpolatePoint", g, fraction))
}

// STLineInterpolatePointExpr writes ST_LineInterpolatePoint(g, fraction), with expressions after the first operand.
func STLineInterpolatePointExpr(g deform.Node, fraction deform.Expr[float64]) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_LineInterpolatePoint", g, fraction))
}

// STLineInterpolatePoints writes ST_LineInterpolatePoints(g, fraction).
func STLineInterpolatePoints(g deform.Node, fraction float64) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_LineInterpolatePoints", g, fraction))
}

// STLineInterpolatePointsExpr writes ST_LineInterpolatePoints(g, fraction), with expressions after the first operand.
func STLineInterpolatePointsExpr(g deform.Node, fraction deform.Expr[float64]) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_LineInterpolatePoints", g, fraction))
}

// STLongFromGeoHash writes ST_LongFromGeoHash(s).
func STLongFromGeoHash(s deform.Expr[string]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ST_LongFromGeoHash", s))
}

// STMLineFromText writes ST_MLineFromText(s, srid).
func STMLineFromText(s deform.Expr[string], srid ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_MLineFromText", s, build.Values(srid)))
}

// STMLineFromWKB writes ST_MLineFromWKB(x, srid).
func STMLineFromWKB(x deform.Expr[[]byte], srid ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_MLineFromWKB", x, build.Values(srid)))
}

// STMPointFromText writes ST_MPointFromText(s, srid).
func STMPointFromText(s deform.Expr[string], srid ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_MPointFromText", s, build.Values(srid)))
}

// STMPointFromWKB writes ST_MPointFromWKB(x, srid).
func STMPointFromWKB(x deform.Expr[[]byte], srid ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_MPointFromWKB", x, build.Values(srid)))
}

// STMPolyFromText writes ST_MPolyFromText(s, srid).
func STMPolyFromText(s deform.Expr[string], srid ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_MPolyFromText", s, build.Values(srid)))
}

// STMPolyFromWKB writes ST_MPolyFromWKB(x, srid).
func STMPolyFromWKB(x deform.Expr[[]byte], srid ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_MPolyFromWKB", x, build.Values(srid)))
}

// STNumGeometries writes ST_NumGeometries(g), which can be NULL for arguments that are not.
func STNumGeometries(g deform.Node) deform.NullScalarExpr[int64] {
	return deform.IRNullExprFromNode[int64](build.Nullable(db.Call("ST_NumGeometries", g)))
}

// STNumInteriorRings writes ST_NumInteriorRings(g), which can be NULL for arguments that are not.
func STNumInteriorRings(g deform.Node) deform.NullScalarExpr[int64] {
	return deform.IRNullExprFromNode[int64](build.Nullable(db.Call("ST_NumInteriorRings", g)))
}

// STNumPoints writes ST_NumPoints(g), which can be NULL for arguments that are not.
func STNumPoints(g deform.Node) deform.NullScalarExpr[int64] {
	return deform.IRNullExprFromNode[int64](build.Nullable(db.Call("ST_NumPoints", g)))
}

// STOverlaps writes ST_Overlaps(a, b).
func STOverlaps(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ST_Overlaps", a, b))
}

// STPointAtDistance writes ST_PointAtDistance(g, d).
func STPointAtDistance(g deform.Node, d float64) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_PointAtDistance", g, d))
}

// STPointAtDistanceExpr writes ST_PointAtDistance(g, d), with expressions after the first operand.
func STPointAtDistanceExpr(g deform.Node, d deform.Expr[float64]) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_PointAtDistance", g, d))
}

// STPointFromGeoHash writes ST_PointFromGeoHash(s, srid).
func STPointFromGeoHash(s deform.Expr[string], srid int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_PointFromGeoHash", s, srid))
}

// STPointFromGeoHashExpr writes ST_PointFromGeoHash(s, srid), with expressions after the first operand.
func STPointFromGeoHashExpr(s deform.Expr[string], srid deform.Expr[int64]) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_PointFromGeoHash", s, srid))
}

// STPointFromText writes ST_PointFromText(s, srid).
func STPointFromText(s deform.Expr[string], srid ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_PointFromText", s, build.Values(srid)))
}

// STPointFromWKB writes ST_PointFromWKB(x, srid).
func STPointFromWKB(x deform.Expr[[]byte], srid ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_PointFromWKB", x, build.Values(srid)))
}

// STPointN writes ST_PointN(g, n), which can be NULL for arguments that are not.
func STPointN(g deform.Node, n int) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("ST_PointN", g, n)))
}

// STPointNExpr writes ST_PointN(g, n), with expressions after the first operand, which can be NULL for arguments that are not.
func STPointNExpr(g deform.Node, n deform.Expr[int64]) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("ST_PointN", g, n)))
}

// STPolyFromText writes ST_PolyFromText(s, srid).
func STPolyFromText(s deform.Expr[string], srid ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_PolyFromText", s, build.Values(srid)))
}

// STPolyFromWKB writes ST_PolyFromWKB(x, srid).
func STPolyFromWKB(x deform.Expr[[]byte], srid ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_PolyFromWKB", x, build.Values(srid)))
}

// StrCmp writes STRCMP(a, b).
func StrCmp(a, b deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("STRCMP", a, b))
}

// STSimplify writes ST_Simplify(g, d), which can be NULL for arguments that are not.
func STSimplify(g deform.Node, d float64) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("ST_Simplify", g, d)))
}

// STSimplifyExpr writes ST_Simplify(g, d), with expressions after the first operand, which can be NULL for arguments that are not.
func STSimplifyExpr(g deform.Node, d deform.Expr[float64]) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("ST_Simplify", g, d)))
}

// STStartPoint writes ST_StartPoint(g), which can be NULL for arguments that are not.
func STStartPoint(g deform.Node) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("ST_StartPoint", g)))
}

// STSwapXY writes ST_SwapXY(g).
func STSwapXY(g deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_SwapXY", g))
}

// STSymDifference writes ST_SymDifference(a, b).
func STSymDifference(a, b deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_SymDifference", a, b))
}

// STTouches writes ST_Touches(a, b).
func STTouches(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ST_Touches", a, b))
}

// STUnion writes ST_Union(a, b).
func STUnion(a, b deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_Union", a, b))
}

// STValidate writes ST_Validate(g), which can be NULL for arguments that are not.
func STValidate(g deform.Node) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("ST_Validate", g)))
}

// SubTime writes SUBTIME(t, d).
func SubTime[Res any](t deform.Operand[time.Time, Res], d string) Res {
	return t.IRWrap(ir.Seal(db.Call("SUBTIME", t, d)))
}

// SubTimeExpr writes SUBTIME(t, d), with expressions after the first operand.
func SubTimeExpr[Res any](t deform.Operand[time.Time, Res], d deform.Expr[string]) Res {
	return t.IRWrap(ir.Seal(db.Call("SUBTIME", t, d)))
}

// SysDate writes SYSDATE(fsp).
func SysDate(fsp ...int) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("SYSDATE", build.Fixed(fsp)))
}

// TimeFormat writes TIME_FORMAT(x, format).
func TimeFormat(x deform.Node, format string) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("TIME_FORMAT", x, format))
}

// TimeFormatExpr writes TIME_FORMAT(x, format), with expressions after the first operand.
func TimeFormatExpr(x deform.Node, format deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("TIME_FORMAT", x, format))
}

// ToBase64 writes TO_BASE64(x).
func ToBase64(x deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("TO_BASE64", x))
}

// ToSeconds writes TO_SECONDS(t).
func ToSeconds(t deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("TO_SECONDS", t))
}

// Truncate writes TRUNCATE(x, decimals).
func Truncate[T, Res any](x deform.Operand[T, Res], decimals int) Res {
	return x.IRWrap(ir.Seal(build.TypeFromArgs(db.Call("TRUNCATE", x, decimals))))
}

// TruncateExpr writes TRUNCATE(x, decimals), with expressions after the first operand.
func TruncateExpr[T, Res any](x deform.Operand[T, Res], decimals deform.Expr[int64]) Res {
	return x.IRWrap(ir.Seal(build.TypeFromArgs(db.Call("TRUNCATE", x, decimals))))
}

// Uncompress writes UNCOMPRESS(x), which can be NULL for arguments that are not.
func Uncompress(x deform.Expr[[]byte]) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("UNCOMPRESS", x)))
}

// UncompressedLength writes UNCOMPRESSED_LENGTH(x).
func UncompressedLength(x deform.Expr[[]byte]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("UNCOMPRESSED_LENGTH", x))
}

// UpdateXML writes UPDATEXML(xml, xpath, xmlNew).
func UpdateXML(xml deform.Expr[string], xpath, xmlNew string) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("UPDATEXML", xml, xpath, xmlNew))
}

// UpdateXMLExpr writes UPDATEXML(xml, xpath, xmlNew), with expressions after the first operand.
func UpdateXMLExpr(xml, xpath, xmlNew deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("UPDATEXML", xml, xpath, xmlNew))
}

// User writes USER().
func User() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Never(db.Call("USER")))
}

// UTCDate writes UTC_DATE().
func UTCDate() deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](build.Never(db.Call("UTC_DATE")))
}

// UTCTime writes UTC_TIME(fsp).
func UTCTime(fsp ...int) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("UTC_TIME", build.Fixed(fsp)))
}

// UUIDShort writes UUID_SHORT().
func UUIDShort() deform.ScalarExpr[uint64] {
	return deform.ExprFromNode[uint64](build.Never(db.Call("UUID_SHORT")))
}

// ValidatePasswordStrength writes VALIDATE_PASSWORD_STRENGTH(s).
func ValidatePasswordStrength(s deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("VALIDATE_PASSWORD_STRENGTH", s))
}

// VarPop writes VAR_POP(x), NULL for an empty group.
func VarPop[N deform.Number](x deform.Expr[N]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("VAR_POP", x))
}

// WeekOfYear writes WEEKOFYEAR(t).
func WeekOfYear(t deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("WEEKOFYEAR", t))
}

// WeightString writes WEIGHT_STRING(s).
func WeightString(s deform.Expr[string]) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("WEIGHT_STRING", s))
}
