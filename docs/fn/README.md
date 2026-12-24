# fn API Reference

Import path: `github.com/ecospec/go-deform/fn`

Package fn holds the SQL functions that give the same result on PostgreSQL, MySQL and SQLite for
every input their parameter types allow. A function that only one or two databases have, or that
they compute differently, is in pg, my and lite.

## Constants and Variables

```go
var Day
var Hour
var Minute
var Second
```

## Types

```go
type Unit struct
```

## Functions and Methods

```go
func Abs[T, Res any](x Operand[T, Res]) Res
func Acos[T Number](x Expr[T]) NullScalarExpr[float64]
func AddIntervalExpr(t Expr[time.Time], n Expr[int64], u Unit) NullScalarExpr[time.Time]
func AddInterval[Res any](t Operand[time.Time, Res], n int64, u Unit) Res
func Asin[T Number](x Expr[T]) NullScalarExpr[float64]
func Atan2[Y, X Number](y Expr[Y], x Expr[X]) NullScalarExpr[float64]
func Atan[T Number](x Expr[T]) NullScalarExpr[float64]
func CallAgg[ResultType any](name string, args ...Node) NullAggExpr[ResultType]
func Call[ResultType any](name string, args ...Node) ScalarExpr[ResultType]
func Ceil[T, Res any](x Operand[T, Res]) Res
func CharLength(x Expr[string]) ScalarExpr[int64]
func CoalesceExpr[T, Res any](x Expr[T], y Operand[T, Res]) Res
func Coalesce[T any](x Expr[T], v T) ScalarExpr[T]
func Concat(x NonNullExpr[string], more ...NonNullExpr[string]) ScalarExpr[string]
func ConcatWS(sep string, x Expr[string], more ...Expr[string]) ScalarExpr[string]
func Cos[T Number](x Expr[T]) NullScalarExpr[float64]
func Count(x ...Node) AggExpr[int64]
func CumeDist() WindowFuncExpr[float64]
func CurrentTimestamp() ScalarExpr[time.Time]
func Date[Res any](t Operand[time.Time, Res]) Res
func Degrees[T Number](x Expr[T]) NullScalarExpr[float64]
func DenseRank() WindowFuncExpr[int64]
func Exp[T Number](x Expr[T]) NullScalarExpr[float64]
func FirstValue[T any](x Expr[T]) NullWindowFuncExpr[T]
func Floor[T, Res any](x Operand[T, Res]) Res
func Greatest[T any](x, y NonNullExpr[T], more ...NonNullExpr[T]) ScalarExpr[T]
func LTrim[Res any](x Operand[string, Res]) Res
func Lag[T any](x Expr[T], offset int) NullWindowFuncExpr[T]
func LastValue[T any](x Expr[T]) NullWindowFuncExpr[T]
func Lead[T any](x Expr[T], offset int) NullWindowFuncExpr[T]
func Least[T any](x, y NonNullExpr[T], more ...NonNullExpr[T]) ScalarExpr[T]
func Ln[T Number](x Expr[T]) NullScalarExpr[float64]
func Log10[T Number](x Expr[T]) NullScalarExpr[float64]
func Lower[Res any](x Operand[string, Res]) Res
func Max[T any](x Expr[T]) NullAggExpr[T]
func Min[T any](x Expr[T]) NullAggExpr[T]
func NthValue[T any](x Expr[T], n int) NullWindowFuncExpr[T]
func Ntile(n int) WindowFuncExpr[int64]
func NullCall[ResultType any](name string, args ...Node) NullScalarExpr[ResultType]
func NullIfExpr[T any](x, y Expr[T]) NullScalarExpr[T]
func NullIf[T any](x Expr[T], v T) NullScalarExpr[T]
func OctetLength(x Expr[string]) ScalarExpr[int64]
func PercentRank() WindowFuncExpr[float64]
func Pi() ScalarExpr[float64]
func Power[T Number](x Expr[T], y float64) NullScalarExpr[float64]
func RTrim[Res any](x Operand[string, Res]) Res
func Radians[T Number](x Expr[T]) NullScalarExpr[float64]
func Rank() WindowFuncExpr[int64]
func Replace[Res any](x Operand[string, Res], from, to string) Res
func RowNumber() WindowFuncExpr[int64]
func Sign[T, Res any](x Operand[T, Res]) Res
func Sin[T Number](x Expr[T]) NullScalarExpr[float64]
func Sqrt[T Number](x Expr[T]) NullScalarExpr[float64]
func Substr[Res any](x Operand[string, Res], start, length int) Res
func Sum[T any](x Expr[T]) NullAggExpr[T]
func Tan[T Number](x Expr[T]) NullScalarExpr[float64]
func Trim[Res any](x Operand[string, Res]) Res
func Upper[Res any](x Operand[string, Res]) Res
```
