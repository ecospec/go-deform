package my

import (
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
)

// AESDecrypt writes AES_DECRYPT(x, key), which can be NULL for arguments that are not.
func AESDecrypt(x deform.Expr[[]byte], key string) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("AES_DECRYPT", x, key)))
}

// AESDecryptExpr writes AES_DECRYPT(x, key), with expressions after the first operand, which can be NULL for arguments that are not.
func AESDecryptExpr(x deform.Expr[[]byte], key deform.Expr[string]) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("AES_DECRYPT", x, key)))
}

// AESEncrypt writes AES_ENCRYPT(x, key), which can be NULL for arguments that are not.
func AESEncrypt(x deform.Node, key string) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("AES_ENCRYPT", x, key)))
}

// AESEncryptExpr writes AES_ENCRYPT(x, key), with expressions after the first operand, which can be NULL for arguments that are not.
func AESEncryptExpr(x deform.Node, key deform.Expr[string]) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("AES_ENCRYPT", x, key)))
}

// AnyValue writes ANY_VALUE(x).
func AnyValue[T any, Res any](x deform.Operand[T, Res]) Res {
	return x.IRWrap(ir.Seal(db.Call("ANY_VALUE", x)))
}

// Avg writes AVG(x), NULL for an empty group.
func Avg[N deform.Number](x deform.Expr[N]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("AVG", x))
}

// BitAndAgg writes BIT_AND(x), never NULL.
func BitAndAgg[N deform.Number](x deform.Expr[N]) deform.AggExpr[uint64] {
	return deform.IRAggFromNode[uint64](db.Count("BIT_AND", x))
}

// BitOrAgg writes BIT_OR(x), never NULL.
func BitOrAgg[N deform.Number](x deform.Expr[N]) deform.AggExpr[uint64] {
	return deform.IRAggFromNode[uint64](db.Count("BIT_OR", x))
}

// BitXorAgg writes BIT_XOR(x), never NULL.
func BitXorAgg[N deform.Number](x deform.Expr[N]) deform.AggExpr[uint64] {
	return deform.IRAggFromNode[uint64](db.Count("BIT_XOR", x))
}

// Char writes CHAR(codes).
func Char(codes ...deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("CHAR", build.List(codes)))
}

// ConnectionID writes CONNECTION_ID().
func ConnectionID() deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.Never(db.Call("CONNECTION_ID")))
}

// Conv writes CONV(x, from, to), which can be NULL for arguments that are not.
func Conv(x deform.Node, from, to int) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("CONV", x, from, to)))
}

// ConvExpr writes CONV(x, from, to), with expressions after the first operand, which can be NULL for arguments that are not.
func ConvExpr(x deform.Node, from, to deform.Expr[int64]) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("CONV", x, from, to)))
}

// ConvertTZ writes CONVERT_TZ(t, from, to), which can be NULL for arguments that are not.
func ConvertTZ(t deform.Expr[time.Time], from, to string) deform.NullScalarExpr[time.Time] {
	return deform.IRNullExprFromNode[time.Time](build.Nullable(db.Call("CONVERT_TZ", t, from, to)))
}

// ConvertTZExpr writes CONVERT_TZ(t, from, to), with expressions after the first operand, which can be NULL for arguments that are not.
func ConvertTZExpr(t deform.Expr[time.Time], from, to deform.Expr[string]) deform.NullScalarExpr[time.Time] {
	return deform.IRNullExprFromNode[time.Time](build.Nullable(db.Call("CONVERT_TZ", t, from, to)))
}

// CRC32 writes CRC32(x).
func CRC32(x deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("CRC32", x))
}

// CurDate writes CURDATE().
func CurDate() deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](build.Never(db.Call("CURDATE")))
}

// CurrentDate writes CURRENT_DATE.
func CurrentDate() deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](build.Never(db.Keyword("CURRENT_DATE")))
}

// Database writes DATABASE(), which can be NULL for arguments that are not.
func Database() deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("DATABASE")))
}

// DateFormat writes DATE_FORMAT(t, format).
func DateFormat(t deform.Expr[time.Time], format string) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("DATE_FORMAT", t, format))
}

// DateFormatExpr writes DATE_FORMAT(t, format), with expressions after the first operand.
func DateFormatExpr(t deform.Expr[time.Time], format deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("DATE_FORMAT", t, format))
}

// DateDiff writes DATEDIFF(a, b).
func DateDiff(a, b deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("DATEDIFF", a, b))
}

// DayOfMonth writes DAYOFMONTH(t).
func DayOfMonth(t deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("DAYOFMONTH", t))
}

// DayOfWeek writes DAYOFWEEK(t).
func DayOfWeek(t deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("DAYOFWEEK", t))
}

// DayOfYear writes DAYOFYEAR(t).
func DayOfYear(t deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("DAYOFYEAR", t))
}

// Elt writes ELT(n, xs), which can be NULL for arguments that are not.
func Elt[N deform.Number](n deform.Expr[N], xs ...string) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("ELT", n, build.Values(xs))))
}

// EltExpr writes ELT(n, xs), with expressions after the first operand, which can be NULL for arguments that are not.
func EltExpr[N deform.Number](n deform.Expr[N], xs ...deform.Expr[string]) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("ELT", n, build.List(xs))))
}

// ExtractValue writes EXTRACTVALUE(xml, xpath).
func ExtractValue(xml deform.Expr[string], xpath string) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("EXTRACTVALUE", xml, xpath))
}

// ExtractValueExpr writes EXTRACTVALUE(xml, xpath), with expressions after the first operand.
func ExtractValueExpr(xml, xpath deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("EXTRACTVALUE", xml, xpath))
}

// FindInSet writes FIND_IN_SET(v, list).
func FindInSet(v string, list deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("FIND_IN_SET", v, list))
}

// FindInSetExpr writes FIND_IN_SET(v, list), with expressions after the first operand.
func FindInSetExpr(v, list deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("FIND_IN_SET", v, list))
}

// Format writes FORMAT(x, decimals, locale).
func Format[N deform.Number](x deform.Expr[N], decimals int, locale ...string) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("FORMAT", x, decimals, build.Values(locale)))
}

// FormatExpr writes FORMAT(x, decimals, locale), with expressions after the first operand.
func FormatExpr[N deform.Number](x deform.Expr[N], decimals deform.Expr[int64], locale ...deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("FORMAT", x, decimals, build.List(locale)))
}

// FoundRows writes FOUND_ROWS().
func FoundRows() deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.SameConn(build.Never(db.Call("FOUND_ROWS"))))
}

// FromUnixTime writes FROM_UNIXTIME(n).
func FromUnixTime[N deform.Number](n deform.Expr[N]) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("FROM_UNIXTIME", n))
}

// Hex writes HEX(x).
func Hex(x deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("HEX", x))
}

// Hour writes HOUR(t).
func Hour(t deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("HOUR", t))
}

// Inet6AToN writes INET6_ATON(s), which can be NULL for arguments that are not.
func Inet6AToN(s deform.Expr[string]) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("INET6_ATON", s)))
}

// Inet6NToA writes INET6_NTOA(x), which can be NULL for arguments that are not.
func Inet6NToA(x deform.Expr[[]byte]) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("INET6_NTOA", x)))
}

// InetAToN writes INET_ATON(s), which can be NULL for arguments that are not.
func InetAToN(s deform.Expr[string]) deform.NullScalarExpr[int64] {
	return deform.IRNullExprFromNode[int64](build.Nullable(db.Call("INET_ATON", s)))
}

// InetNToA writes INET_NTOA(n), which can be NULL for arguments that are not.
func InetNToA[N deform.Number](n deform.Expr[N]) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("INET_NTOA", n)))
}

// Instr writes INSTR(s, substr).
func Instr(s deform.Expr[string], substr string) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("INSTR", s, substr))
}

// InstrExpr writes INSTR(s, substr), with expressions after the first operand.
func InstrExpr(s, substr deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("INSTR", s, substr))
}

// IsNull writes ISNULL(x).
func IsNull(x deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ISNULL", x))
}

// JSONArray writes JSON_ARRAY(xs). A Val is bound as JSON text, CAST(? AS JSON), so true stays true.
func JSONArray(xs ...deform.Node) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("JSON_ARRAY", build.List(xs)))
}

// JSONArrayAppend writes JSON_ARRAY_APPEND(doc, path, v, more).
func JSONArrayAppend(doc deform.Node, path string, v any, more ...any) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("JSON_ARRAY_APPEND", doc, path, v, build.Nodes(more...)))
}

// JSONArrayAgg writes JSON_ARRAYAGG(x), NULL for an empty group.
func JSONArrayAgg(x deform.Node) deform.NullAggExpr[deform.RawJSON] {
	return deform.IRNullAggFromNode[deform.RawJSON](db.Agg("JSON_ARRAYAGG", x))
}

// JSONContains writes JSON_CONTAINS(doc, candidate, path).
func JSONContains(doc deform.Node, candidate any, path ...string) deform.BoolExpr {
	return deform.BoolFromNode(build.GivenDocument(db.Call("JSON_CONTAINS", doc, candidate, build.Values(path))))
}

// JSONContainsPath writes JSON_CONTAINS_PATH(doc, oneOrAll, paths).
func JSONContainsPath(doc deform.Node, oneOrAll string, paths ...string) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("JSON_CONTAINS_PATH", doc, oneOrAll, build.Values(paths)))
}

// JSONExtract writes JSON_EXTRACT(doc, path, more), which can be NULL for arguments that are not.
func JSONExtract(doc deform.Node, path string, more ...string) deform.NullScalarExpr[deform.RawJSON] {
	return deform.IRNullExprFromNode[deform.RawJSON](build.Nullable(db.Call("JSON_EXTRACT", doc, path, build.Values(more))))
}

// JSONExtractExpr writes JSON_EXTRACT(doc, path, more), with expressions after the first operand, which can be NULL for arguments that are not.
func JSONExtractExpr(doc deform.Node, path deform.Expr[string], more ...deform.Expr[string]) deform.NullScalarExpr[deform.RawJSON] {
	return deform.IRNullExprFromNode[deform.RawJSON](build.Nullable(db.Call("JSON_EXTRACT", doc, path, build.List(more))))
}

// JSONInsert writes JSON_INSERT(doc, path, v, more).
func JSONInsert(doc deform.Node, path string, v any, more ...any) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("JSON_INSERT", doc, path, v, build.Nodes(more...)))
}

// JSONKeys writes JSON_KEYS(doc, path), which can be NULL for arguments that are not.
func JSONKeys(doc deform.Node, path ...string) deform.NullScalarExpr[deform.RawJSON] {
	return deform.IRNullExprFromNode[deform.RawJSON](build.Nullable(db.Call("JSON_KEYS", doc, build.Values(path))))
}

// JSONLength writes JSON_LENGTH(doc, path), which can be NULL for arguments that are not.
func JSONLength(doc deform.Node, path ...string) deform.NullScalarExpr[int64] {
	return deform.IRNullExprFromNode[int64](build.Nullable(db.Call("JSON_LENGTH", doc, build.Values(path))))
}

// JSONMergePatch writes JSON_MERGE_PATCH(docs).
func JSONMergePatch(docs ...deform.Node) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("JSON_MERGE_PATCH", build.List(docs)))
}

// JSONObject writes JSON_OBJECT(kvs). A value that is a Val is bound as JSON text, CAST(? AS JSON), so true stays true;
// a key is bound as it is.
func JSONObject(kvs ...deform.Node) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("JSON_OBJECT", build.List(kvs)))
}

// JSONObjectAgg writes JSON_OBJECTAGG(k, v), NULL for an empty group.
func JSONObjectAgg(k, v deform.Node) deform.NullAggExpr[deform.RawJSON] {
	return deform.IRNullAggFromNode[deform.RawJSON](db.Agg("JSON_OBJECTAGG", k, v))
}

// JSONOverlaps writes JSON_OVERLAPS(a, b).
func JSONOverlaps(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(build.GivenDocument(db.Call("JSON_OVERLAPS", a, b)))
}

// JSONQuote writes JSON_QUOTE(s).
func JSONQuote(s deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("JSON_QUOTE", s))
}

// JSONRemove writes JSON_REMOVE(doc, path, more).
func JSONRemove(doc deform.Node, path string, more ...string) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("JSON_REMOVE", doc, path, build.Values(more)))
}

// JSONSearch writes JSON_SEARCH(doc, oneOrAll, pattern, rest), which can be NULL for arguments that are not.
func JSONSearch(doc deform.Node, oneOrAll, pattern string, rest ...string) deform.NullScalarExpr[deform.RawJSON] {
	return deform.IRNullExprFromNode[deform.RawJSON](build.Nullable(db.Call("JSON_SEARCH", doc, oneOrAll, pattern, build.Values(rest))))
}

// JSONSearchExpr writes JSON_SEARCH(doc, oneOrAll, pattern, rest), with expressions after the first operand, which can be NULL for arguments that are not.
func JSONSearchExpr(doc deform.Node, oneOrAll string, pattern deform.Expr[string], rest ...string) deform.NullScalarExpr[deform.RawJSON] {
	return deform.IRNullExprFromNode[deform.RawJSON](build.Nullable(db.Call("JSON_SEARCH", doc, oneOrAll, pattern, build.Values(rest))))
}

// JSONSet writes JSON_SET(doc, path, v, more).
func JSONSet(doc deform.Node, path string, v any, more ...any) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("JSON_SET", doc, path, v, build.Nodes(more...)))
}

// JSONType writes JSON_TYPE(doc).
func JSONType(doc deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("JSON_TYPE", doc))
}

// JSONUnquote writes JSON_UNQUOTE(doc).
func JSONUnquote(doc deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("JSON_UNQUOTE", doc))
}

// JSONValid writes JSON_VALID(x).
func JSONValid(x deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("JSON_VALID", x))
}

// LastDay writes LAST_DAY(t).
func LastDay[Res any](t deform.Operand[time.Time, Res]) Res {
	return t.IRWrap(ir.Seal(db.Call("LAST_DAY", t)))
}

// Left writes LEFT(s, n).
func Left[Res any](s deform.Operand[string, Res], n int) Res {
	return s.IRWrap(ir.Seal(db.Call("LEFT", s, n)))
}

// LeftExpr writes LEFT(s, n), with expressions after the first operand.
func LeftExpr[Res any](s deform.Operand[string, Res], n deform.Expr[int64]) Res {
	return s.IRWrap(ir.Seal(db.Call("LEFT", s, n)))
}

// Length writes LENGTH(x).
func Length(x deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("LENGTH", x))
}

// Locate writes LOCATE(substr, s, pos).
func Locate(substr string, s deform.Expr[string], pos ...int) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("LOCATE", substr, s, build.Values(pos)))
}

// LocateExpr writes LOCATE(substr, s, pos), with expressions after the first operand.
func LocateExpr(substr, s deform.Expr[string], pos ...deform.Expr[int64]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("LOCATE", substr, s, build.List(pos)))
}

// Log writes LOG(x), which can be NULL for arguments that are not.
func Log[N deform.Number](x deform.Expr[N]) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call("LOG", x)))
}

// LPad writes LPAD(s, n, fill).
func LPad[Res any](s deform.Operand[string, Res], n int, fill string) Res {
	return s.IRWrap(ir.Seal(db.Call("LPAD", s, n, fill)))
}

// LPadExpr writes LPAD(s, n, fill), with expressions after the first operand.
func LPadExpr[Res any](s deform.Operand[string, Res], n deform.Expr[int64], fill deform.Expr[string]) Res {
	return s.IRWrap(ir.Seal(db.Call("LPAD", s, n, fill)))
}

// MakeDate writes MAKEDATE(year, day), which can be NULL for arguments that are not.
func MakeDate[N deform.Number](year deform.Expr[N], day int) deform.NullScalarExpr[time.Time] {
	return deform.IRNullExprFromNode[time.Time](build.Nullable(db.Call("MAKEDATE", year, day)))
}

// MakeDateExpr writes MAKEDATE(year, day), with expressions after the first operand, which can be NULL for arguments that are not.
func MakeDateExpr[N deform.Number](year deform.Expr[N], day deform.Expr[int64]) deform.NullScalarExpr[time.Time] {
	return deform.IRNullExprFromNode[time.Time](build.Nullable(db.Call("MAKEDATE", year, day)))
}

// MBRContains writes MBRContains(a, b).
func MBRContains(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("MBRContains", a, b))
}

// MBRIntersects writes MBRIntersects(a, b).
func MBRIntersects(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("MBRIntersects", a, b))
}

// MD5 writes MD5(x).
func MD5(x deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("MD5", x))
}

// Minute writes MINUTE(t).
func Minute(t deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("MINUTE", t))
}

// Month writes MONTH(t).
func Month(t deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("MONTH", t))
}

// Now writes NOW(fsp).
func Now(fsp ...int) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("NOW", build.Fixed(fsp)))
}

// Point writes POINT(x, y).
func Point[N deform.Number, M deform.Number](x deform.Expr[N], y deform.Expr[M]) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("POINT", x, y))
}

// Quarter writes QUARTER(t).
func Quarter(t deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("QUARTER", t))
}

// Quote writes QUOTE(s).
func Quote(s deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("QUOTE", s))
}

// Rand writes RAND(seed).
func Rand(seed ...int) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("RAND", build.Values(seed)))
}

// RegexpLike writes REGEXP_LIKE(s, pattern, matchType).
func RegexpLike(s deform.Expr[string], pattern string, matchType ...string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Call("REGEXP_LIKE", s, pattern, build.Values(matchType))))
}

// RegexpLikeExpr writes REGEXP_LIKE(s, pattern, matchType), with expressions after the first operand.
func RegexpLikeExpr(s, pattern deform.Expr[string], matchType ...deform.Expr[string]) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Call("REGEXP_LIKE", s, pattern, build.List(matchType))))
}

// RegexpReplace writes REGEXP_REPLACE(s, pattern, replacement, opts).
func RegexpReplace[Res any](s deform.Operand[string, Res], pattern, replacement string, opts ...any) Res {
	return s.IRWrap(ir.Seal(db.Call("REGEXP_REPLACE", s, pattern, replacement, build.Nodes(opts...))))
}

// RegexpReplaceExpr writes REGEXP_REPLACE(s, pattern, replacement, opts), with expressions after the first operand.
func RegexpReplaceExpr[Res any](s deform.Operand[string, Res], pattern, replacement deform.Expr[string], opts ...any) Res {
	return s.IRWrap(ir.Seal(db.Call("REGEXP_REPLACE", s, pattern, replacement, build.Nodes(opts...))))
}

// Right writes RIGHT(s, n).
func Right[Res any](s deform.Operand[string, Res], n int) Res {
	return s.IRWrap(ir.Seal(db.Call("RIGHT", s, n)))
}

// RightExpr writes RIGHT(s, n), with expressions after the first operand.
func RightExpr[Res any](s deform.Operand[string, Res], n deform.Expr[int64]) Res {
	return s.IRWrap(ir.Seal(db.Call("RIGHT", s, n)))
}

// Round writes ROUND(x, decimals).
func Round[T, Res any](x deform.Operand[T, Res], decimals ...int) Res {
	return x.IRWrap(ir.Seal(build.TypeFromArgs(db.Call("ROUND", x, build.Values(decimals)))))
}

// RowCount writes ROW_COUNT().
func RowCount() deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.SameConn(build.Never(db.Call("ROW_COUNT"))))
}

// SHA2 writes SHA2(x, bits), which can be NULL for arguments that are not.
func SHA2(x deform.Node, bits int) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("SHA2", x, bits)))
}

// SHA2Expr writes SHA2(x, bits), with expressions after the first operand, which can be NULL for arguments that are not.
func SHA2Expr(x deform.Node, bits deform.Expr[int64]) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("SHA2", x, bits)))
}

// Sleep writes SLEEP(seconds).
func Sleep(seconds float64) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("SLEEP", seconds))
}

// Soundex writes SOUNDEX(s).
func Soundex(s deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("SOUNDEX", s))
}

// STAsBinary writes ST_AsBinary(g).
func STAsBinary(g deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_AsBinary", g))
}

// STAsGeoJSON writes ST_AsGeoJSON(g, opts).
func STAsGeoJSON(g deform.Node, opts ...int) deform.ScalarExpr[deform.RawJSON] {
	return deform.ExprFromNode[deform.RawJSON](db.Call("ST_AsGeoJSON", g, build.Values(opts)))
}

// STAsText writes ST_AsText(g).
func STAsText(g deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("ST_AsText", g))
}

// STBuffer writes ST_Buffer(g, d, strategies).
func STBuffer(g deform.Node, d float64, strategies ...deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_Buffer", g, d, build.List(strategies)))
}

// STBufferExpr writes ST_Buffer(g, d, strategies), with expressions after the first operand.
func STBufferExpr(g deform.Node, d deform.Expr[float64], strategies ...deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_Buffer", g, d, build.List(strategies)))
}

// STCentroid writes ST_Centroid(g), which can be NULL for arguments that are not.
func STCentroid(g deform.Node) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("ST_Centroid", g)))
}

// STContains writes ST_Contains(a, b).
func STContains(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ST_Contains", a, b))
}

// STDistance writes ST_Distance(a, b, unit), which can be NULL for arguments that are not.
func STDistance(a, b deform.Node, unit ...string) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call("ST_Distance", a, b, build.Values(unit))))
}

// STDistanceSphere writes ST_Distance_Sphere(a, b, radius), which can be NULL for arguments that are not.
func STDistanceSphere(a, b deform.Node, radius ...float64) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call("ST_Distance_Sphere", a, b, build.Values(radius))))
}

// STEnvelope writes ST_Envelope(g).
func STEnvelope(g deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_Envelope", g))
}

// STEquals writes ST_Equals(a, b).
func STEquals(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ST_Equals", a, b))
}

// STGeoHash writes ST_GeoHash(g, maxLength).
func STGeoHash(g deform.Node, maxLength int) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("ST_GeoHash", g, maxLength))
}

// STGeoHashExpr writes ST_GeoHash(g, maxLength), with expressions after the first operand.
func STGeoHashExpr(g deform.Node, maxLength deform.Expr[int64]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("ST_GeoHash", g, maxLength))
}

// STGeometryType writes ST_GeometryType(g).
func STGeometryType(g deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("ST_GeometryType", g))
}

// STGeomFromGeoJSON writes ST_GeomFromGeoJSON(doc, opts).
func STGeomFromGeoJSON(doc deform.Node, opts ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_GeomFromGeoJSON", doc, build.Values(opts)))
}

// STGeomFromText writes ST_GeomFromText(s, srid).
func STGeomFromText(s deform.Expr[string], srid ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_GeomFromText", s, build.Values(srid)))
}

// STGeomFromWKB writes ST_GeomFromWKB(x, srid).
func STGeomFromWKB(x deform.Expr[[]byte], srid ...int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_GeomFromWKB", x, build.Values(srid)))
}

// STLatitude writes ST_Latitude(g).
func STLatitude(g deform.Node) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ST_Latitude", g))
}

// STLength writes ST_Length(g, unit), which can be NULL for arguments that are not.
func STLength(g deform.Node, unit ...string) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call("ST_Length", g, build.Values(unit))))
}

// STLongitude writes ST_Longitude(g).
func STLongitude(g deform.Node) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ST_Longitude", g))
}

// STMakeEnvelope writes ST_MakeEnvelope(a, b).
func STMakeEnvelope(a, b deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_MakeEnvelope", a, b))
}

// STSRID writes ST_SRID(g).
func STSRID(g deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("ST_SRID", g))
}

// STTransform writes ST_Transform(g, srid).
func STTransform(g deform.Node, srid int) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_Transform", g, srid))
}

// STTransformExpr writes ST_Transform(g, srid), with expressions after the first operand.
func STTransformExpr(g deform.Node, srid deform.Expr[int64]) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("ST_Transform", g, srid))
}

// STWithin writes ST_Within(a, b).
func STWithin(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ST_Within", a, b))
}

// STX writes ST_X(g).
func STX(g deform.Node) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ST_X", g))
}

// STY writes ST_Y(g).
func STY(g deform.Node) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ST_Y", g))
}

// StddevPop writes STDDEV_POP(x), NULL for an empty group.
func StddevPop[N deform.Number](x deform.Expr[N]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("STDDEV_POP", x))
}

// StddevSamp writes STDDEV_SAMP(x), NULL for an empty group.
func StddevSamp[N deform.Number](x deform.Expr[N]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("STDDEV_SAMP", x))
}

// StrToDate writes STR_TO_DATE(s, format), which can be NULL for arguments that are not.
func StrToDate(s deform.Expr[string], format string) deform.NullScalarExpr[time.Time] {
	return deform.IRNullExprFromNode[time.Time](build.Nullable(db.Call("STR_TO_DATE", s, format)))
}

// StrToDateExpr writes STR_TO_DATE(s, format), with expressions after the first operand, which can be NULL for arguments that are not.
func StrToDateExpr(s, format deform.Expr[string]) deform.NullScalarExpr[time.Time] {
	return deform.IRNullExprFromNode[time.Time](build.Nullable(db.Call("STR_TO_DATE", s, format)))
}

// SubstringIndex writes SUBSTRING_INDEX(s, delim, count).
func SubstringIndex[Res any](s deform.Operand[string, Res], delim string, count int) Res {
	return s.IRWrap(ir.Seal(db.Call("SUBSTRING_INDEX", s, delim, count)))
}

// SubstringIndexExpr writes SUBSTRING_INDEX(s, delim, count), with expressions after the first operand.
func SubstringIndexExpr[Res any](s deform.Operand[string, Res], delim deform.Expr[string], count deform.Expr[int64]) Res {
	return s.IRWrap(ir.Seal(db.Call("SUBSTRING_INDEX", s, delim, count)))
}

// Time writes TIME(t).
func Time(t deform.Expr[time.Time]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("TIME", t))
}

// TimeToSec writes TIME_TO_SEC(x).
func TimeToSec(x deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("TIME_TO_SEC", x))
}

// TimeDiff writes TIMEDIFF(a, b).
func TimeDiff(a, b deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("TIMEDIFF", a, b))
}

// Timestamp writes TIMESTAMP(x), which can be NULL for arguments that are not.
func Timestamp(x deform.Node) deform.NullScalarExpr[time.Time] {
	return deform.IRNullExprFromNode[time.Time](build.Nullable(db.Call("TIMESTAMP", x)))
}

// TimestampAdd writes TIMESTAMPADD(unit, n, t).
func TimestampAdd[Res any](unit string, n int64, t deform.Operand[time.Time, Res]) Res {
	return t.IRWrap(ir.Seal(db.Call("TIMESTAMPADD", db.Keyword(unit), n, t)))
}

// TimestampAddExpr writes TIMESTAMPADD(unit, n, t), with expressions after the first operand.
func TimestampAddExpr[Res any](unit string, n deform.Expr[int64], t deform.Operand[time.Time, Res]) Res {
	return t.IRWrap(ir.Seal(db.Call("TIMESTAMPADD", db.Keyword(unit), n, t)))
}

// TimestampDiff writes TIMESTAMPDIFF(unit, a, b).
func TimestampDiff(unit string, a, b deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("TIMESTAMPDIFF", db.Keyword(unit), a, b))
}

// ToDays writes TO_DAYS(t).
func ToDays(t deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("TO_DAYS", t))
}

// Unhex writes UNHEX(s), which can be NULL for arguments that are not.
func Unhex(s deform.Expr[string]) deform.NullScalarExpr[[]byte] {
	return deform.IRNullExprFromNode[[]byte](build.Nullable(db.Call("UNHEX", s)))
}

// UnixTimestamp writes UNIX_TIMESTAMP(t).
func UnixTimestamp(t ...deform.Expr[time.Time]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("UNIX_TIMESTAMP", build.List(t)))
}

// UTCTimestamp writes UTC_TIMESTAMP(fsp).
func UTCTimestamp(fsp ...int) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("UTC_TIMESTAMP", build.Fixed(fsp)))
}

// UUID writes UUID().
func UUID() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Never(db.Call("UUID")))
}

// UUIDToBin writes UUID_TO_BIN(s, swap).
func UUIDToBin(s deform.Expr[string], swap ...bool) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("UUID_TO_BIN", s, build.Values(swap)))
}

// VarSamp writes VAR_SAMP(x), NULL for an empty group.
func VarSamp[N deform.Number](x deform.Expr[N]) deform.NullAggExpr[float64] {
	return deform.IRNullAggFromNode[float64](db.Agg("VAR_SAMP", x))
}

// WaitForExecutedGTIDSet writes WAIT_FOR_EXECUTED_GTID_SET(gtids, timeout).
func WaitForExecutedGTIDSet(gtids string, timeout ...float64) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("WAIT_FOR_EXECUTED_GTID_SET", gtids, build.Values(timeout)))
}

// Week writes WEEK(t, mode).
func Week(t deform.Expr[time.Time], mode ...int) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("WEEK", t, build.Values(mode)))
}

// Weekday writes WEEKDAY(t).
func Weekday(t deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("WEEKDAY", t))
}

// Year writes YEAR(t).
func Year(t deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("YEAR", t))
}

// YearWeek writes YEARWEEK(t, mode).
func YearWeek(t deform.Expr[time.Time], mode ...int) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("YEARWEEK", t, build.Values(mode)))
}
