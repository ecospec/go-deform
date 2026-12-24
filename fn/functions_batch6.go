//go:build batch6

package fn

// The two functions in this file are not part of the first release: the databases do not agree on them. MySQL sends PI()
// with six decimals, and SIGN of a bigint is double precision on PostgreSQL. Until that is settled write
// deform.Lit(math.Pi) and fn.Call[float64]("SIGN", x). Build with -tags batch6 to compile them.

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
