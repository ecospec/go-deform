package pg

import (
	"fmt"

	"github.com/ecospec/go-deform"
)

// PercentRank emits PERCENT_RANK() OVER (...).
func PercentRank() deform.WindowFuncExpr[float64] {
	return deform.WindowFuncFromNode[float64](funcNode("PERCENT_RANK"))
}

// CumeDist emits CUME_DIST() OVER (...).
func CumeDist() deform.WindowFuncExpr[float64] {
	return deform.WindowFuncFromNode[float64](funcNode("CUME_DIST"))
}

// Ntile emits NTILE(n) OVER (...).
func Ntile(n int) deform.WindowFuncExpr[int64] {
	if n <= 0 {
		return deform.WindowFuncFromNode[int64](errorASTNode(fmt.Errorf("pg: NTILE bucket count must be positive, got %d", n)))
	}
	return deform.WindowFuncFromNode[int64](funcNode("NTILE", valNode(n)))
}

// NtileExpr emits NTILE(expr) OVER (...).
func NtileExpr[N any](n deform.Expr[N]) deform.WindowFuncExpr[int64] {
	return deform.WindowFuncFromNode[int64](funcNode("NTILE", unwrapExpr(n)))
}

// FirstValue emits FIRST_VALUE(expr) OVER (...).
func FirstValue[V any](expr deform.Expr[V]) deform.WindowFuncExpr[V] {
	return deform.WindowFuncFromNode[V](funcNode("FIRST_VALUE", unwrapExpr(expr)))
}

// LastValue emits LAST_VALUE(expr) OVER (...).
func LastValue[V any](expr deform.Expr[V]) deform.WindowFuncExpr[V] {
	return deform.WindowFuncFromNode[V](funcNode("LAST_VALUE", unwrapExpr(expr)))
}

// NthValue emits NTH_VALUE(expr, n) OVER (...).
func NthValue[V any](expr deform.Expr[V], n int) deform.WindowFuncExpr[V] {
	if n <= 0 {
		return deform.WindowFuncFromNode[V](errorASTNode(fmt.Errorf("pg: NTH_VALUE position must be positive, got %d", n)))
	}
	return deform.WindowFuncFromNode[V](funcNode("NTH_VALUE", unwrapExpr(expr), valNode(n)))
}

// NthValueExpr emits NTH_VALUE(expr, n) OVER (...).
func NthValueExpr[V, N any](expr deform.Expr[V], n deform.Expr[N]) deform.WindowFuncExpr[V] {
	return deform.WindowFuncFromNode[V](funcNode("NTH_VALUE", unwrapExpr(expr), unwrapExpr(n)))
}

// LagDefault emits LAG(expr, offset, def) OVER (...).
func LagDefault[V any](expr deform.Expr[V], offset int, def deform.Expr[V]) deform.WindowFuncExpr[V] {
	if offset < 0 {
		return deform.WindowFuncFromNode[V](errorASTNode(fmt.Errorf("pg: LAG offset must be nonnegative, got %d", offset)))
	}
	return deform.WindowFuncFromNode[V](funcNode("LAG", unwrapExpr(expr), valNode(offset), unwrapExpr(def)))
}

// LeadDefault emits LEAD(expr, offset, def) OVER (...).
func LeadDefault[V any](expr deform.Expr[V], offset int, def deform.Expr[V]) deform.WindowFuncExpr[V] {
	if offset < 0 {
		return deform.WindowFuncFromNode[V](errorASTNode(fmt.Errorf("pg: LEAD offset must be nonnegative, got %d", offset)))
	}
	return deform.WindowFuncFromNode[V](funcNode("LEAD", unwrapExpr(expr), valNode(offset), unwrapExpr(def)))
}
