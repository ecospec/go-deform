package pg

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/fn"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
)

// ASCII writes ASCII(s).
func ASCII(s deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("ASCII", s))
}

// BitLength writes BIT_LENGTH(s).
func BitLength(s deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("BIT_LENGTH", s))
}

// BTrim writes BTRIM(s, chars).
func BTrim(s deform.Expr[string], chars ...deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("BTRIM", s, build.List(chars)))
}

// Casefold writes CASEFOLD(s) (PostgreSQL 18+).
func Casefold(s deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Since(18, db.Call("CASEFOLD", s)))
}

// Chr writes CHR(code).
func Chr[N any](code deform.Expr[N]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("CHR", code))
}

// Concat writes CONCAT(args).
func Concat(args ...deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.TypeFromArgs(db.Call("CONCAT", build.List(args))))
}

// ConcatWS writes CONCAT_WS(sep, args).
//
// Deprecated: use fn.ConcatWS.
func ConcatWS(sep deform.Expr[string], args ...deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.TypeFromArgs(db.Call("CONCAT_WS", sep, build.List(args))))
}

// Format writes FORMAT(fmtStr, args).
func Format(fmtStr deform.Expr[string], args ...deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.TypeFromArgs(db.Call("FORMAT", fmtStr, build.List(args))))
}

// Initcap writes INITCAP(s).
func Initcap(s deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("INITCAP", s))
}

// Length writes LENGTH(s).
func Length(s deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("LENGTH", s))
}

// LTrim writes LTRIM(s, chars).
//
// Deprecated: use fn.LTrim.
func LTrim(s deform.Expr[string], chars ...deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("LTRIM", s, build.List(chars)))
}

// MD5 writes MD5(s).
func MD5(s deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("MD5", s))
}

// Normalize writes NORMALIZE(s [, NFC|NFD|NFKC|NFKD]).
func Normalize(s deform.Expr[string], form ...string) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("NORMALIZE", s, build.Values(form)))
}

// IsNormalized writes IS_NORMALIZED(s [, 'NFC'|'NFD'|'NFKC'|'NFKD']).
func IsNormalized(s deform.Expr[string], form ...string) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("IS_NORMALIZED", s, build.Values(form)))
}

// OctetLength writes OctetLength.
//
// Deprecated: use fn.OctetLength.
func OctetLength(s deform.Expr[string]) deform.ScalarExpr[int64] {
	return fn.OctetLength(s)
}

// Overlay writes OVERLAY(s PLACING placing FROM from [FOR count]).
func Overlay(s, placing deform.Expr[string], from deform.Node, count ...deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Syntax("OVERLAY", s, db.Keyword("PLACING"), placing, db.Keyword("FROM"), from, build.List(count)))
}

// ParseIdent writes PARSE_IDENT(s, strict).
func ParseIdent(s deform.Expr[string], strict ...deform.Expr[bool]) deform.ScalarExpr[Array[string]] {
	return deform.ExprFromNode[Array[string]](db.Call("PARSE_IDENT", s, build.List(strict)))
}

// Position writes POSITION(substr IN s).
func Position(substr, s deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Syntax("POSITION", substr, db.Keyword("IN"), s))
}

// QuoteIdent writes QUOTE_IDENT(s).
func QuoteIdent(s deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("QUOTE_IDENT", s))
}

// QuoteLiteral writes QUOTE_LITERAL(s).
func QuoteLiteral(s deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("QUOTE_LITERAL", s))
}

// QuoteNullable writes QUOTE_NULLABLE(s).
func QuoteNullable(s deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("QUOTE_NULLABLE", s))
}

// RegexpCount writes REGEXP_COUNT(s, pattern, opts).
func RegexpCount(s, pattern deform.Expr[string], opts ...deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("REGEXP_COUNT", s, pattern, build.List(opts)))
}

// RegexpInstr writes REGEXP_INSTR(s, pattern, opts).
func RegexpInstr(s, pattern deform.Expr[string], opts ...deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("REGEXP_INSTR", s, pattern, build.List(opts)))
}

// RegexpLike writes REGEXP_LIKE(s, pattern, flags).
func RegexpLike(s, pattern deform.Expr[string], flags ...deform.Expr[string]) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Call("REGEXP_LIKE", s, pattern, build.List(flags))))
}

// RegexpMatch writes REGEXP_MATCH(s, pattern, flags), which can be NULL for arguments that are not.
func RegexpMatch(s, pattern deform.Expr[string], flags ...deform.Expr[string]) deform.ScalarExpr[Array[string]] {
	return deform.ExprFromNode[Array[string]](build.Nullable(db.Call("REGEXP_MATCH", s, pattern, build.List(flags))))
}

// RegexpMatches writes REGEXP_MATCHES(s, pattern, flags).
func RegexpMatches(s, pattern deform.Expr[string], flags ...deform.Expr[string]) deform.ScalarExpr[Array[string]] {
	return deform.ExprFromNode[Array[string]](db.CallRows("REGEXP_MATCHES", s, pattern, build.List(flags)))
}

// RegexpSplitToArray writes REGEXP_SPLIT_TO_ARRAY(s, pattern, flags).
func RegexpSplitToArray(s, pattern deform.Expr[string], flags ...deform.Expr[string]) deform.ScalarExpr[Array[string]] {
	return deform.ExprFromNode[Array[string]](db.Call("REGEXP_SPLIT_TO_ARRAY", s, pattern, build.List(flags)))
}

// RegexpSplitToTable writes REGEXP_SPLIT_TO_TABLE(s, pattern, flags).
func RegexpSplitToTable(s, pattern deform.Expr[string], flags ...deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.CallRows("REGEXP_SPLIT_TO_TABLE", s, pattern, build.List(flags)))
}

// RegexpSubstr writes REGEXP_SUBSTR(s, pattern, opts), which can be NULL for arguments that are not.
func RegexpSubstr(s, pattern deform.Expr[string], opts ...deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Nullable(db.Call("REGEXP_SUBSTR", s, pattern, build.List(opts))))
}

// Replace writes REPLACE(s, from, to).
//
// Deprecated: use fn.Replace.
func Replace(s, from, to deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("REPLACE", s, from, to))
}

// Reverse writes REVERSE(s).
func Reverse(s deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("REVERSE", s))
}

// RTrim writes RTRIM(s, chars).
//
// Deprecated: use fn.RTrim.
func RTrim(s deform.Expr[string], chars ...deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("RTRIM", s, build.List(chars)))
}

// SplitPart writes SPLIT_PART(s, delimiter, field).
func SplitPart[N any](s, delimiter deform.Expr[string], field deform.Expr[N]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("SPLIT_PART", s, delimiter, field))
}

// StartsWith writes STARTS_WITH(s, prefix).
func StartsWith(s, prefix deform.Expr[string]) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Call("STARTS_WITH", s, prefix)))
}

// Strpos writes STRPOS(s, substr).
func Strpos(s, substr deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("STRPOS", s, substr))
}

// Substr writes SUBSTR(s, start, count).
//
// Deprecated: use fn.Substr.
func Substr(s deform.Expr[string], start deform.Node, count ...deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("SUBSTR", s, start, build.List(count)))
}

// Substring writes SUBSTRING(s FROM start [FOR count]).
func Substring(s deform.Expr[string], start deform.Node, count ...deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Syntax("SUBSTRING", s, db.Keyword("FROM"), start, build.List(count)))
}

// SubstringPattern writes SUBSTRING(s FROM pattern).
func SubstringPattern(s, pattern deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Nullable(db.Syntax("SUBSTRING", s, db.Keyword("FROM"), pattern)))
}

// SubstringSimilar writes SUBSTRING(s SIMILAR pattern ESCAPE escape).
func SubstringSimilar(s, pattern deform.Expr[string], escape string) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Nullable(db.Syntax("SUBSTRING", s, db.Keyword("SIMILAR"), pattern, ir.Literal(escape))))
}

// ToASCII writes TO_ASCII(s, encoding).
func ToASCII(s deform.Expr[string], encoding ...deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("TO_ASCII", s, build.List(encoding)))
}

// ToHex writes TO_HEX(n).
func ToHex[V any](n deform.Expr[V]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("TO_HEX", n))
}

// Translate writes TRANSLATE(s, from, to).
func Translate(s, from, to deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("TRANSLATE", s, from, to))
}

// Trim writes TRIM([LEADING|TRAILING|BOTH] [chars] FROM expr).
// mode may be "", "LEADING", "TRAILING", or "BOTH" (case-insensitive).
// chars may be nil to trim default whitespace.
func Trim(mode string, chars deform.Expr[string], expr deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Syntax("TRIM", db.Keyword(mode), chars, db.Keyword("FROM"), expr))
}

// UnicodeAssigned writes UNICODE_ASSIGNED(s).
func UnicodeAssigned(s deform.Expr[string]) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("UNICODE_ASSIGNED", s))
}
