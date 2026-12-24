package pg

import (
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
)

// Greatest writes GREATEST(exprs).
func Greatest[V any](exprs ...deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Call("GREATEST", build.List(exprs)))
}

// Least writes LEAST(exprs).
func Least[V any](exprs ...deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Call("LEAST", build.List(exprs)))
}

// GenRandomUUID writes GEN_RANDOM_UUID().
func GenRandomUUID() deform.ScalarExpr[UUID] {
	return deform.ExprFromNode[UUID](db.Call("GEN_RANDOM_UUID"))
}

// UUIDv4 writes UUIDV4() (PostgreSQL 18+).
func UUIDv4() deform.ScalarExpr[UUID] {
	return deform.ExprFromNode[UUID](build.Since(18, db.Call("UUIDV4")))
}

// UUIDv7 writes UUIDV7() (PostgreSQL 18+).
func UUIDv7() deform.ScalarExpr[UUID] {
	return deform.ExprFromNode[UUID](build.Since(18, db.Call("UUIDV7")))
}

// UUIDv7Shift writes UUIDV7(shift) (PostgreSQL 18+).
func UUIDv7Shift(shift deform.Expr[Interval]) deform.ScalarExpr[UUID] {
	return deform.ExprFromNode[UUID](build.Since(18, db.Call("UUIDV7", shift)))
}

// UUIDExtractTimestamp writes UUID_EXTRACT_TIMESTAMP(u) (PostgreSQL 17+).
func UUIDExtractTimestamp(u deform.Expr[UUID]) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](build.Nullable(db.Call("UUID_EXTRACT_TIMESTAMP", u)))
}

// UUIDExtractVersion writes UUID_EXTRACT_VERSION(u) (PostgreSQL 17+).
func UUIDExtractVersion(u deform.Expr[UUID]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.Nullable(db.Call("UUID_EXTRACT_VERSION", u)))
}

// ToChar writes TO_CHAR(expr, format).
func ToChar(expr deform.Node, format deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("TO_CHAR", expr, format))
}

// ToDate writes TO_DATE(text, format).
func ToDate(text, format deform.Expr[string]) deform.ScalarExpr[Date] {
	return deform.ExprFromNode[Date](db.Call("TO_DATE", text, format))
}

// ToNumber writes TO_NUMBER(text, format).
func ToNumber(text, format deform.Expr[string]) deform.ScalarExpr[Numeric] {
	return deform.ExprFromNode[Numeric](db.Call("TO_NUMBER", text, format))
}

// ToBin writes TO_BIN(n) (PostgreSQL 17+).
func ToBin[V any](n deform.Expr[V]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("TO_BIN", n))
}

// ToOct writes TO_OCT(n) (PostgreSQL 17+).
func ToOct[V any](n deform.Expr[V]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("TO_OCT", n))
}

// PGTypeOf writes PG_TYPEOF(expr).
func PGTypeOf(expr deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("PG_TYPEOF", expr))
}

// CurrentDatabase writes CURRENT_DATABASE().
func CurrentDatabase() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("CURRENT_DATABASE"))
}

// CurrentSchema writes CURRENT_SCHEMA().
func CurrentSchema() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("CURRENT_SCHEMA"))
}

// CurrentUser writes CURRENT_USER.
func CurrentUser() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Keyword("CURRENT_USER"))
}

// SessionUser writes SESSION_USER.
func SessionUser() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Keyword("SESSION_USER"))
}

// Version writes VERSION().
func Version() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("VERSION"))
}

// NumNonnulls writes NUM_NONNULLS(exprs).
func NumNonnulls(exprs ...deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("NUM_NONNULLS", build.List(exprs)))
}

// NumNulls writes NUM_NULLS(exprs).
func NumNulls(exprs ...deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("NUM_NULLS", build.List(exprs)))
}

// MergeAction writes MERGE_ACTION() for use in MERGE ... RETURNING (PostgreSQL 17+).
func MergeAction() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("MERGE_ACTION"))
}

// Encode writes ENCODE(data, format).
func Encode(data deform.Expr[[]byte], format deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("ENCODE", data, format))
}

// Decode writes DECODE(data, format).
func Decode(data, format deform.Expr[string]) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("DECODE", data, format))
}

// Convert writes CONVERT(data, srcEncoding, destEncoding).
func Convert(data deform.Expr[[]byte], srcEncoding, destEncoding deform.Expr[string]) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("CONVERT", data, srcEncoding, destEncoding))
}

// ConvertFrom writes CONVERT_FROM(data, srcEncoding).
func ConvertFrom(data deform.Expr[[]byte], srcEncoding deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("CONVERT_FROM", data, srcEncoding))
}

// ConvertTo writes CONVERT_TO(str, destEncoding).
func ConvertTo(str, destEncoding deform.Expr[string]) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("CONVERT_TO", str, destEncoding))
}

// MD5Bytes writes MD5(data).
func MD5Bytes(data deform.Expr[[]byte]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("MD5", data))
}

// SHA224 writes SHA224(data).
func SHA224(data deform.Expr[[]byte]) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("SHA224", data))
}

// SHA256 writes SHA256(data).
func SHA256(data deform.Expr[[]byte]) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("SHA256", data))
}

// SHA384 writes SHA384(data).
func SHA384(data deform.Expr[[]byte]) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("SHA384", data))
}

// SHA512 writes SHA512(data).
func SHA512(data deform.Expr[[]byte]) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("SHA512", data))
}

// CRC32 writes CRC32(data).
func CRC32(data deform.Expr[[]byte]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.Since(18, db.Call("CRC32", data)))
}

// CRC32C writes CRC32C(data) (PostgreSQL 18+).
func CRC32C(data deform.Expr[[]byte]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.Since(18, db.Call("CRC32C", data)))
}

// GetBit writes GET_BIT(data, offset).
func GetBit(data deform.Node, offset deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("GET_BIT", data, offset))
}

// SetBit writes SET_BIT(data, offset, newValue).
func SetBit[V any](data deform.Expr[V], offset, newValue deform.Node) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Call("SET_BIT", data, offset, newValue))
}

// GetByte writes GET_BYTE(data, offset).
func GetByte(data deform.Expr[[]byte], offset deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("GET_BYTE", data, offset))
}

// SetByte writes SET_BYTE(data, offset, newValue).
func SetByte(data deform.Expr[[]byte], offset, newValue deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("SET_BYTE", data, offset, newValue))
}

// BitCount writes BIT_COUNT(data).
func BitCount(data deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("BIT_COUNT", data))
}

// ReverseBytes writes REVERSE(data) on bytea (PostgreSQL 18+).
func ReverseBytes(data deform.Expr[[]byte]) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](build.Since(18, db.Call("REVERSE", data)))
}

// SubstrBytes writes SUBSTR(data, start, count).
func SubstrBytes(data deform.Expr[[]byte], start deform.Node, count ...deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Call("SUBSTR", data, start, build.List(count)))
}

// OverlayBytes writes OVERLAY(data, placing, from, count).
func OverlayBytes(data, placing deform.Expr[[]byte], from deform.Node, count ...deform.Node) deform.ScalarExpr[[]byte] {
	return deform.ExprFromNode[[]byte](db.Syntax("OVERLAY", data, db.Keyword("PLACING"), placing, db.Keyword("FROM"), from, build.List(count)))
}
