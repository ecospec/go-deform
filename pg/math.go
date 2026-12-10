package pg

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ast"
)

func Abs[V any](x deform.Expr[V]) deform.ScalarExpr[V] {
	return funcExpr[V]("ABS", unwrapExpr(x))
}

func Cbrt[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("CBRT", unwrapExpr(x))
}

func Ceil[V any](x deform.Expr[V]) deform.ScalarExpr[V] {
	return funcExpr[V]("CEIL", unwrapExpr(x))
}

func Ceiling[V any](x deform.Expr[V]) deform.ScalarExpr[V] {
	return funcExpr[V]("CEILING", unwrapExpr(x))
}

func Degrees[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("DEGREES", unwrapExpr(x))
}

func DivFn[V any](y, x deform.Expr[V]) deform.ScalarExpr[V] {
	return funcExpr[V]("DIV", unwrapExpr(y), unwrapExpr(x))
}

func Erf[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("ERF", unwrapExpr(x))
}

func Erfc[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("ERFC", unwrapExpr(x))
}

func Exp[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("EXP", unwrapExpr(x))
}

func Factorial[V any](n deform.Expr[V]) deform.ScalarExpr[Numeric] {
	return funcExpr[Numeric]("FACTORIAL", unwrapExpr(n))
}

func Floor[V any](x deform.Expr[V]) deform.ScalarExpr[V] {
	return funcExpr[V]("FLOOR", unwrapExpr(x))
}

// Gamma emits GAMMA(x) (PostgreSQL 18+).
func Gamma[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("GAMMA", unwrapExpr(x))
}

func GCD[V any](a, b deform.Expr[V]) deform.ScalarExpr[V] {
	return funcExpr[V]("GCD", unwrapExpr(a), unwrapExpr(b))
}

func LCM[V any](a, b deform.Expr[V]) deform.ScalarExpr[V] {
	return funcExpr[V]("LCM", unwrapExpr(a), unwrapExpr(b))
}

// LGamma emits LGAMMA(x) (PostgreSQL 18+).
func LGamma[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("LGAMMA", unwrapExpr(x))
}

func Ln[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("LN", unwrapExpr(x))
}

func Log1[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("LOG", unwrapExpr(x))
}

func Log[B, X any](base deform.Expr[B], x deform.Expr[X]) deform.ScalarExpr[Numeric] {
	return funcExpr[Numeric]("LOG", unwrapExpr(base), unwrapExpr(x))
}

func Log10[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("LOG10", unwrapExpr(x))
}

func MinScale(x deform.Expr[Numeric]) deform.ScalarExpr[int64] {
	return funcExpr[int64]("MIN_SCALE", unwrapExpr(x))
}

func ModFn[V any](y, x deform.Expr[V]) deform.ScalarExpr[V] {
	return funcExpr[V]("MOD", unwrapExpr(y), unwrapExpr(x))
}

func Pi() deform.ScalarExpr[float64] {
	return funcExpr[float64]("PI")
}

func Power[A, B any](a deform.Expr[A], b deform.Expr[B]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("POWER", unwrapExpr(a), unwrapExpr(b))
}

func Radians[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("RADIANS", unwrapExpr(x))
}

func Random() deform.ScalarExpr[float64] {
	return funcExpr[float64]("RANDOM")
}

// RandomNormal emits RANDOM_NORMAL(mean, stddev) (PostgreSQL 17+).
func RandomNormal[M, S any](mean deform.Expr[M], stddev deform.Expr[S]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("RANDOM_NORMAL", unwrapExpr(mean), unwrapExpr(stddev))
}

func Round[V any](x deform.Expr[V]) deform.ScalarExpr[V] {
	return funcExpr[V]("ROUND", unwrapExpr(x))
}

func RoundScale[V, S any](x deform.Expr[V], scale deform.Expr[S]) deform.ScalarExpr[V] {
	return funcExpr[V]("ROUND", unwrapExpr(x), unwrapExpr(scale))
}

func Scale(x deform.Expr[Numeric]) deform.ScalarExpr[int64] {
	return funcExpr[int64]("SCALE", unwrapExpr(x))
}

func Setseed(seed deform.Expr[float64]) deform.ScalarExpr[any] {
	return funcExpr[any]("SETSEED", unwrapExpr(seed))
}

func Sign[V any](x deform.Expr[V]) deform.ScalarExpr[V] {
	return funcExpr[V]("SIGN", unwrapExpr(x))
}

func Sqrt[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("SQRT", unwrapExpr(x))
}

func TrimScale(x deform.Expr[Numeric]) deform.ScalarExpr[Numeric] {
	return funcExpr[Numeric]("TRIM_SCALE", unwrapExpr(x))
}

func Trunc[V any](x deform.Expr[V]) deform.ScalarExpr[V] {
	return funcExpr[V]("TRUNC", unwrapExpr(x))
}

func TruncScale[V, S any](x deform.Expr[V], scale deform.Expr[S]) deform.ScalarExpr[V] {
	return funcExpr[V]("TRUNC", unwrapExpr(x), unwrapExpr(scale))
}

func WidthBucket[V, B, C any](operand deform.Expr[V], b1, b2 deform.Expr[B], count deform.Expr[C]) deform.ScalarExpr[int64] {
	return funcExpr[int64]("WIDTH_BUCKET", unwrapExpr(operand), unwrapExpr(b1), unwrapExpr(b2), unwrapExpr(count))
}

func WidthBucketThresholds[V any](operand deform.Expr[V], thresholds ast.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("WIDTH_BUCKET", unwrapExpr(operand), sanitizeASTNode(thresholds))
}

// Trigonometric & Hyperbolic Functions

func Acos[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("ACOS", unwrapExpr(x))
}

func Acosd[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("ACOSD", unwrapExpr(x))
}

func Asin[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("ASIN", unwrapExpr(x))
}

func Asind[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("ASIND", unwrapExpr(x))
}

func Atan[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("ATAN", unwrapExpr(x))
}

func Atand[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("ATAND", unwrapExpr(x))
}

func Atan2[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("ATAN2", unwrapExpr(y), unwrapExpr(x))
}

func Atan2d[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("ATAN2D", unwrapExpr(y), unwrapExpr(x))
}

func Cos[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("COS", unwrapExpr(x))
}

func Cosd[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("COSD", unwrapExpr(x))
}

func Cot[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("COT", unwrapExpr(x))
}

func Cotd[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("COTD", unwrapExpr(x))
}

func Sin[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("SIN", unwrapExpr(x))
}

func Sind[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("SIND", unwrapExpr(x))
}

func Tan[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("TAN", unwrapExpr(x))
}

func Tand[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("TAND", unwrapExpr(x))
}

func Sinh[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("SINH", unwrapExpr(x))
}

func Cosh[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("COSH", unwrapExpr(x))
}

func Tanh[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("TANH", unwrapExpr(x))
}

func Asinh[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("ASINH", unwrapExpr(x))
}

func Acosh[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("ACOSH", unwrapExpr(x))
}

func Atanh[V any](x deform.Expr[V]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("ATANH", unwrapExpr(x))
}
