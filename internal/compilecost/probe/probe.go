// Package probe declares every kind of expression and column of a new value type
// and nothing else. The second guard test lists what the compiler built for that type.
package probe

import deform "github.com/ecospec/go-deform"

// T is a value type no other package uses.
type T struct{ a, b int64 }

var (
	E  deform.ScalarExpr[T]
	C  deform.Col[T]
	N  deform.NullCol[T]
	J  deform.JSONCol[T]
	NJ deform.NullJSONCol[T]
	A  deform.AggExpr[T]
	NA deform.NullAggExpr[T]
	W  deform.WindowFuncExpr[T]
	NW deform.NullWindowFuncExpr[T]
)
