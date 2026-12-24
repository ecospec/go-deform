package pg

import (
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
)

// BetweenSymmetric writes expr BETWEEN SYMMETRIC lo, hi.
func BetweenSymmetric[V any](expr deform.Expr[V], lo, hi V) deform.BoolExpr {
	return deform.BoolFromNode(db.Postfix("BETWEEN SYMMETRIC", expr, lo, hi))
}

// NotBetweenSymmetric writes expr NOT BETWEEN SYMMETRIC lo, hi.
func NotBetweenSymmetric[V any](expr deform.Expr[V], lo, hi V) deform.BoolExpr {
	return deform.BoolFromNode(db.Postfix("NOT BETWEEN SYMMETRIC", expr, lo, hi))
}

// BetweenSymmetricExpr writes expr BETWEEN SYMMETRIC lo, hi.
func BetweenSymmetricExpr[V any](expr, lo, hi deform.Expr[V]) deform.BoolExpr {
	return deform.BoolFromNode(db.Postfix("BETWEEN SYMMETRIC", expr, lo, hi))
}

// NotBetweenSymmetricExpr writes expr NOT BETWEEN SYMMETRIC lo, hi.
func NotBetweenSymmetricExpr[V any](expr, lo, hi deform.Expr[V]) deform.BoolExpr {
	return deform.BoolFromNode(db.Postfix("NOT BETWEEN SYMMETRIC", expr, lo, hi))
}

// SimilarTo writes lhs SIMILAR TO pattern.
func SimilarTo(lhs deform.Expr[string], pattern string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("SIMILAR TO", lhs, pattern)))
}

// NotSimilarTo writes lhs NOT SIMILAR TO pattern.
func NotSimilarTo(lhs deform.Expr[string], pattern string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("NOT SIMILAR TO", lhs, pattern)))
}

// SimilarToEscaped writes lhs SIMILAR TO pattern, escape.
func SimilarToEscaped(lhs deform.Expr[string], pattern, escape string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Postfix("SIMILAR TO", lhs, pattern, ir.Literal(escape))))
}

// NotSimilarToEscaped writes lhs NOT SIMILAR TO pattern, escape.
func NotSimilarToEscaped(lhs deform.Expr[string], pattern, escape string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Postfix("NOT SIMILAR TO", lhs, pattern, ir.Literal(escape))))
}

// RegexMatch writes lhs ~ pattern.
func RegexMatch(lhs deform.Expr[string], pattern string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("~", lhs, pattern)))
}

// RegexIMatch writes lhs ~* pattern.
func RegexIMatch(lhs deform.Expr[string], pattern string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("~*", lhs, pattern)))
}

// RegexNotMatch writes lhs !~ pattern.
func RegexNotMatch(lhs deform.Expr[string], pattern string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("!~", lhs, pattern)))
}

// RegexNotIMatch writes lhs !~* pattern.
func RegexNotIMatch(lhs deform.Expr[string], pattern string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("!~*", lhs, pattern)))
}

// RegexMatchExpr writes lhs ~ pattern.
func RegexMatchExpr(lhs, pattern deform.Expr[string]) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("~", lhs, pattern)))
}

// RegexIMatchExpr writes lhs ~* pattern.
func RegexIMatchExpr(lhs, pattern deform.Expr[string]) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("~*", lhs, pattern)))
}

// RegexNotMatchExpr writes lhs !~ pattern.
func RegexNotMatchExpr(lhs, pattern deform.Expr[string]) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("!~", lhs, pattern)))
}

// RegexNotIMatchExpr writes lhs !~* pattern.
func RegexNotIMatchExpr(lhs, pattern deform.Expr[string]) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("!~*", lhs, pattern)))
}

// LikeAny writes lhs LIKE ANY patterns.
func LikeAny(lhs deform.Expr[string], patterns []string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("LIKE ANY", lhs, deform.Array[string](patterns))))
}

// LikeAll writes lhs LIKE ALL patterns.
func LikeAll(lhs deform.Expr[string], patterns []string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("LIKE ALL", lhs, deform.Array[string](patterns))))
}

// ILikeAny writes lhs ILIKE ANY patterns.
func ILikeAny(lhs deform.Expr[string], patterns []string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("ILIKE ANY", lhs, deform.Array[string](patterns))))
}

// ILikeAll writes lhs ILIKE ALL patterns.
func ILikeAll(lhs deform.Expr[string], patterns []string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("ILIKE ALL", lhs, deform.Array[string](patterns))))
}

// Mod writes lhs % rhs.
func Mod[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Infix("%", lhs, rhs))
}

// Pow writes lhs ^ rhs.
func Pow[A, B any](lhs deform.Expr[A], rhs deform.Expr[B]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Infix("^", lhs, rhs))
}

// Neg writes - expr.
func Neg[V any](expr deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](build.TypeFromArgs(db.Prefix("-", expr)))
}

// SqrtOp writes |/  expr.
func SqrtOp[V any](expr deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Prefix("|/ ", expr))
}

// CbrtOp writes ||/  expr.
func CbrtOp[V any](expr deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Prefix("||/ ", expr))
}

// BitAnd writes lhs & rhs.
func BitAnd[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Infix("&", lhs, rhs))
}

// BitOr writes lhs | rhs.
func BitOr[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Infix("|", lhs, rhs))
}

// BitXor writes lhs # rhs.
func BitXor[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Infix("#", lhs, rhs))
}

// BitNot writes ~ expr.
func BitNot[V any](expr deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Prefix("~", expr))
}

// ShiftLeft writes lhs << shift.
func ShiftLeft[V, S any](lhs deform.Expr[V], shift deform.Expr[S]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Infix("<<", lhs, shift))
}

// ShiftRight writes lhs >> shift.
func ShiftRight[V, S any](lhs deform.Expr[V], shift deform.Expr[S]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Infix(">>", lhs, shift))
}

// ConcatOp writes PostgreSQL || concatenation across exprs.
func ConcatOp(exprs ...deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Syntax("||", build.List(exprs)))
}

// AtTimeZone writes expr AT TIME ZONE tz.
func AtTimeZone(expr deform.Node, tz string) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Infix("AT TIME ZONE", expr, tz))
}

// AtTimeZoneExpr writes expr AT TIME ZONE tz.
func AtTimeZoneExpr(expr deform.Node, tz deform.Expr[string]) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Infix("AT TIME ZONE", expr, tz))
}

// Overlaps writes OVERLAPS(start1, end1, start2, end2).
func Overlaps(start1, end1, start2, end2 deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Syntax("OVERLAPS", start1, end1, start2, end2))
}
