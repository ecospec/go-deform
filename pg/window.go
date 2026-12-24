package pg

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/fn"
	"github.com/ecospec/go-deform/internal/build"
)

// PercentRank writes PERCENT_RANK() OVER (...).
//
// Deprecated: use fn.PercentRank.
func PercentRank() deform.WindowFuncExpr[float64] {
	return fn.PercentRank()
}

// CumeDist writes CUME_DIST() OVER (...).
//
// Deprecated: use fn.CumeDist.
func CumeDist() deform.WindowFuncExpr[float64] {
	return fn.CumeDist()
}

// Ntile writes NTILE(n) OVER (...).
//
// Deprecated: use fn.Ntile.
func Ntile(n int) deform.WindowFuncExpr[int64] {
	return fn.Ntile(n)
}

// NtileExpr writes NTILE(expr) OVER (...).
func NtileExpr[N any](n deform.Expr[N]) deform.WindowFuncExpr[int64] {
	return deform.WindowFuncFromNode[int64](db.Window("NTILE", n))
}

// FirstValue writes FIRST_VALUE(expr) OVER (...).
//
// Deprecated: use fn.FirstValue.
func FirstValue[V any](x deform.Expr[V]) deform.NullWindowFuncExpr[V] {
	return fn.FirstValue(x)
}

// LastValue writes LAST_VALUE(expr) OVER (...).
//
// Deprecated: use fn.LastValue.
func LastValue[V any](x deform.Expr[V]) deform.NullWindowFuncExpr[V] {
	return fn.LastValue(x)
}

// NthValue writes NTH_VALUE(expr, n) OVER (...).
//
// Deprecated: use fn.NthValue.
func NthValue[V any](x deform.Expr[V], n int) deform.NullWindowFuncExpr[V] {
	return fn.NthValue(x, n)
}

// NthValueExpr writes NTH_VALUE(expr, n) OVER (...).
func NthValueExpr[V, N any](expr deform.Expr[V], n deform.Expr[N]) deform.NullWindowFuncExpr[V] {
	return deform.IRNullWindowFuncFromNode[V](build.Nullable(db.Window("NTH_VALUE", expr, n)))
}

// LagDefault writes LAG(expr, offset, def) OVER (...).
func LagDefault[V any](expr deform.Expr[V], offset int, def deform.Expr[V]) deform.NullWindowFuncExpr[V] {
	return deform.IRNullWindowFuncFromNode[V](build.Nullable(db.Window("LAG", expr, offset, def)))
}

// LeadDefault writes LEAD(expr, offset, def) OVER (...).
func LeadDefault[V any](expr deform.Expr[V], offset int, def deform.Expr[V]) deform.NullWindowFuncExpr[V] {
	return deform.IRNullWindowFuncFromNode[V](build.Nullable(db.Window("LEAD", expr, offset, def)))
}
