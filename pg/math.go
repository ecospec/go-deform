package pg

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
)

// Abs writes ABS(x).
//
// Deprecated: use fn.Abs.
func Abs[V any](x deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](build.TypeFromArgs(db.Call("ABS", x)))
}

// Cbrt writes CBRT(x).
func Cbrt[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("CBRT", x))
}

// Ceil writes CEIL(x).
//
// Deprecated: use fn.Ceil.
func Ceil[V any](x deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](build.TypeFromArgs(db.Call("CEIL", x)))
}

// Ceiling writes CEILING(x).
func Ceiling[V any](x deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](build.TypeFromArgs(db.Call("CEILING", x)))
}

// Degrees writes DEGREES(x).
//
// Deprecated: use fn.Degrees.
func Degrees[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("DEGREES", x))
}

// DivFn writes DIV(y, x).
func DivFn[V any](y, x deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Call("DIV", y, x))
}

// Erf writes ERF(x).
func Erf[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ERF", x))
}

// Erfc writes ERFC(x).
func Erfc[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ERFC", x))
}

// Exp writes EXP(x).
//
// Deprecated: use fn.Exp.
func Exp[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("EXP", x))
}

// Factorial writes FACTORIAL(n).
func Factorial[V any](n deform.Expr[V]) deform.ScalarExpr[Numeric] {
	return deform.ExprFromNode[Numeric](db.Call("FACTORIAL", n))
}

// Floor writes FLOOR(x).
//
// Deprecated: use fn.Floor.
func Floor[V any](x deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](build.TypeFromArgs(db.Call("FLOOR", x)))
}

// Gamma writes GAMMA(x) (PostgreSQL 18+).
func Gamma[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](build.Since(18, db.Call("GAMMA", x)))
}

// GCD writes GCD(a, b).
func GCD[V any](a, b deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Call("GCD", a, b))
}

// LCM writes LCM(a, b).
func LCM[V any](a, b deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Call("LCM", a, b))
}

// LGamma writes LGAMMA(x) (PostgreSQL 18+).
func LGamma[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](build.Since(18, db.Call("LGAMMA", x)))
}

// Ln writes LN(x).
//
// Deprecated: use fn.Ln.
func Ln[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("LN", x))
}

// Log1 writes LOG(x).
func Log1[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("LOG", x))
}

// Log writes LOG(base, x).
func Log[B, X any](base deform.Expr[B], x deform.Expr[X]) deform.ScalarExpr[Numeric] {
	return deform.ExprFromNode[Numeric](db.Call("LOG", base, x))
}

// Log10 writes LOG10(x).
//
// Deprecated: use fn.Log10.
func Log10[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("LOG10", x))
}

// MinScale writes MIN_SCALE(x).
func MinScale(x deform.Expr[Numeric]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("MIN_SCALE", x))
}

// ModFn writes MOD(y, x).
func ModFn[V any](y, x deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Call("MOD", y, x))
}

// Pi writes PI().
func Pi() deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](build.Never(db.Call("PI")))
}

// Power writes POWER(a, b).
//
// Deprecated: use fn.Power.
func Power[A, B any](a deform.Expr[A], b deform.Expr[B]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("POWER", a, b))
}

// Radians writes RADIANS(x).
//
// Deprecated: use fn.Radians.
func Radians[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("RADIANS", x))
}

// Random writes RANDOM().
func Random() deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("RANDOM"))
}

// RandomNormal writes RANDOM_NORMAL(mean, stddev) (PostgreSQL 17+).
func RandomNormal[M, S any](mean deform.Expr[M], stddev deform.Expr[S]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("RANDOM_NORMAL", mean, stddev))
}

// Round writes ROUND(x).
func Round[V any](x deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](build.TypeFromArgs(db.Call("ROUND", x)))
}

// RoundScale writes ROUND(x, scale).
func RoundScale[V, S any](x deform.Expr[V], scale deform.Expr[S]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Call("ROUND", x, scale))
}

// Scale writes SCALE(x).
func Scale(x deform.Expr[Numeric]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("SCALE", x))
}

// Setseed writes SETSEED(seed). The seed belongs to the connection, so it is refused on the pool. Neither COMMIT nor
// ROLLBACK removes it: the next user of the connection gets it too, unless the connection is closed.
func Setseed(seed deform.Expr[float64]) deform.ScalarExpr[any] {
	return deform.ExprFromNode[any](build.SameConn(db.Call("SETSEED", seed)))
}

// Sign writes SIGN(x).
func Sign[V any](x deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](build.TypeFromArgs(db.Call("SIGN", x)))
}

// Sqrt writes SQRT(x).
//
// Deprecated: use fn.Sqrt.
func Sqrt[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("SQRT", x))
}

// TrimScale writes TRIM_SCALE(x).
func TrimScale(x deform.Expr[Numeric]) deform.ScalarExpr[Numeric] {
	return deform.ExprFromNode[Numeric](db.Call("TRIM_SCALE", x))
}

// Trunc writes TRUNC(x).
func Trunc[V any](x deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Call("TRUNC", x))
}

// TruncScale writes TRUNC(x, scale).
func TruncScale[V, S any](x deform.Expr[V], scale deform.Expr[S]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Call("TRUNC", x, scale))
}

// WidthBucket writes WIDTH_BUCKET(operand, b1, b2, count).
func WidthBucket[V, B, C any](operand deform.Expr[V], b1, b2 deform.Expr[B], count deform.Expr[C]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("WIDTH_BUCKET", operand, b1, b2, count))
}

// WidthBucketThresholds writes WIDTH_BUCKET(operand, thresholds).
func WidthBucketThresholds[V any](operand deform.Expr[V], thresholds deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("WIDTH_BUCKET", operand, thresholds))
}

// Acos writes ACOS(x).
//
// Deprecated: use fn.Acos.
func Acos[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ACOS", x))
}

// Acosd writes ACOSD(x).
func Acosd[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ACOSD", x))
}

// Asin writes ASIN(x).
//
// Deprecated: use fn.Asin.
func Asin[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ASIN", x))
}

// Asind writes ASIND(x).
func Asind[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ASIND", x))
}

// Atan writes ATAN(x).
//
// Deprecated: use fn.Atan.
func Atan[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ATAN", x))
}

// Atand writes ATAND(x).
func Atand[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ATAND", x))
}

// Atan2 writes ATAN2(y, x).
//
// Deprecated: use fn.Atan2.
func Atan2[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ATAN2", y, x))
}

// Atan2d writes ATAN2D(y, x).
func Atan2d[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ATAN2D", y, x))
}

// Cos writes COS(x).
//
// Deprecated: use fn.Cos.
func Cos[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("COS", x))
}

// Cosd writes COSD(x).
func Cosd[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("COSD", x))
}

// Cot writes COT(x).
func Cot[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("COT", x))
}

// Cotd writes COTD(x).
func Cotd[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("COTD", x))
}

// Sin writes SIN(x).
//
// Deprecated: use fn.Sin.
func Sin[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("SIN", x))
}

// Sind writes SIND(x).
func Sind[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("SIND", x))
}

// Tan writes TAN(x).
//
// Deprecated: use fn.Tan.
func Tan[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("TAN", x))
}

// Tand writes TAND(x).
func Tand[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("TAND", x))
}

// Sinh writes SINH(x).
func Sinh[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("SINH", x))
}

// Cosh writes COSH(x).
func Cosh[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("COSH", x))
}

// Tanh writes TANH(x).
func Tanh[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("TANH", x))
}

// Asinh writes ASINH(x).
func Asinh[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ASINH", x))
}

// Acosh writes ACOSH(x).
func Acosh[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ACOSH", x))
}

// Atanh writes ATANH(x).
func Atanh[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("ATANH", x))
}
