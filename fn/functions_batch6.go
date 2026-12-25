package fn

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
)

// Pi writes PI().
func Pi() deform.ScalarExpr[float64] { return deform.ExprFromNode[float64](build.Never(db.Call("PI"))) }

// Sign writes SIGN(x).
func Sign[T, Res any](x deform.Operand[T, Res]) Res {
	return x.IRWrap(ir.Seal(build.TypeFromArgs(db.Call("SIGN", x))))
}
