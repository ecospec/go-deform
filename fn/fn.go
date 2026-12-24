// Package fn holds the SQL functions that give the same result on PostgreSQL, MySQL and SQLite for
// every input their parameter types allow. A function that only one or two databases have, or that
// they compute differently, is in pg, my and lite.
package fn

import (
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
)

const db = build.DB(ir.AllDatabases)

// Count writes COUNT(x), or COUNT(*) without an argument; ToSQL refuses more than one.
func Count(x ...deform.Node) deform.AggExpr[int64] {
	return deform.IRAggFromNode[int64](build.TypeFromArgs(db.Count("COUNT", build.List(x))))
}

// Sum writes SUM(x), NULL for an empty group.
func Sum[T any](x deform.Expr[T]) deform.NullAggExpr[T] {
	return deform.IRNullAggFromNode[T](build.TypeFromArgs(db.Agg("SUM", x)))
}

// Min writes MIN(x), NULL for an empty group.
func Min[T any](x deform.Expr[T]) deform.NullAggExpr[T] {
	return deform.IRNullAggFromNode[T](build.TypeFromArgs(db.Agg("MIN", x)))
}

// Max writes MAX(x), NULL for an empty group.
func Max[T any](x deform.Expr[T]) deform.NullAggExpr[T] {
	return deform.IRNullAggFromNode[T](build.TypeFromArgs(db.Agg("MAX", x)))
}

// Coalesce writes COALESCE(x, v).
func Coalesce[T any](x deform.Expr[T], v T) deform.ScalarExpr[T] {
	return deform.ExprFromNode[T](allNull(db.Call("COALESCE", x, ir.Param(v))))
}

// CoalesceExpr writes COALESCE(x, y); the result can be NULL when y can.
func CoalesceExpr[T, Res any](x deform.Expr[T], y deform.Operand[T, Res]) Res {
	return y.IRWrap(ir.Seal(allNull(db.Call("COALESCE", x, y))))
}

func allNull(n *ir.Node) *ir.Node {
	n.SetNull(ir.NullIfAllArgs)
	return n
}

// NullIf writes NULLIF(x, v).
func NullIf[T any](x deform.Expr[T], v T) deform.NullScalarExpr[T] {
	return deform.IRNullExprFromNode[T](build.Nullable(db.Call("NULLIF", x, ir.Param(v))))
}

// NullIfExpr writes NULLIF(x, y).
func NullIfExpr[T any](x, y deform.Expr[T]) deform.NullScalarExpr[T] {
	return deform.IRNullExprFromNode[T](build.Nullable(db.Call("NULLIF", x, y)))
}

// RowNumber writes ROW_NUMBER().
func RowNumber() deform.WindowFuncExpr[int64] {
	return deform.WindowFuncFromNode[int64](db.Window("ROW_NUMBER"))
}

// Rank writes RANK().
func Rank() deform.WindowFuncExpr[int64] { return deform.WindowFuncFromNode[int64](db.Window("RANK")) }

// DenseRank writes DENSE_RANK().
func DenseRank() deform.WindowFuncExpr[int64] {
	return deform.WindowFuncFromNode[int64](db.Window("DENSE_RANK"))
}

// Ntile writes NTILE(n).
func Ntile(n int) deform.WindowFuncExpr[int64] {
	return deform.WindowFuncFromNode[int64](db.Window("NTILE", ir.Literal(n)))
}

// PercentRank writes PERCENT_RANK().
func PercentRank() deform.WindowFuncExpr[float64] {
	return deform.WindowFuncFromNode[float64](db.Window("PERCENT_RANK"))
}

// CumeDist writes CUME_DIST().
func CumeDist() deform.WindowFuncExpr[float64] {
	return deform.WindowFuncFromNode[float64](db.Window("CUME_DIST"))
}

// Lag writes LAG(x, offset), NULL before the first row.
func Lag[T any](x deform.Expr[T], offset int) deform.NullWindowFuncExpr[T] {
	return deform.IRNullWindowFuncFromNode[T](build.Nullable(db.Window("LAG", x, ir.Literal(offset))))
}

// Lead writes LEAD(x, offset), NULL after the last row.
func Lead[T any](x deform.Expr[T], offset int) deform.NullWindowFuncExpr[T] {
	return deform.IRNullWindowFuncFromNode[T](build.Nullable(db.Window("LEAD", x, ir.Literal(offset))))
}

// FirstValue writes FIRST_VALUE(x), NULL for an empty frame.
func FirstValue[T any](x deform.Expr[T]) deform.NullWindowFuncExpr[T] {
	return deform.IRNullWindowFuncFromNode[T](build.Nullable(db.Window("FIRST_VALUE", x)))
}

// LastValue writes LAST_VALUE(x); the default frame ends at the current row.
func LastValue[T any](x deform.Expr[T]) deform.NullWindowFuncExpr[T] {
	return deform.IRNullWindowFuncFromNode[T](build.Nullable(db.Window("LAST_VALUE", x)))
}

// NthValue writes NTH_VALUE(x, n), NULL when the frame has fewer rows.
func NthValue[T any](x deform.Expr[T], n int) deform.NullWindowFuncExpr[T] {
	return deform.IRNullWindowFuncFromNode[T](build.Nullable(db.Window("NTH_VALUE", x, ir.Literal(n))))
}

// Lower writes LOWER(x). SQLite folds ASCII letters only, so fold both sides of a comparison with it, never one in Go.
func Lower[Res any](x deform.Operand[string, Res]) Res { return x.IRWrap(ir.Seal(db.Call("LOWER", x))) }

// Upper writes UPPER(x). SQLite folds ASCII letters only, as in Lower.
func Upper[Res any](x deform.Operand[string, Res]) Res { return x.IRWrap(ir.Seal(db.Call("UPPER", x))) }

// Trim writes TRIM(x), which removes spaces at both ends.
func Trim[Res any](x deform.Operand[string, Res]) Res { return x.IRWrap(ir.Seal(db.Call("TRIM", x))) }

// LTrim writes LTRIM(x).
func LTrim[Res any](x deform.Operand[string, Res]) Res { return x.IRWrap(ir.Seal(db.Call("LTRIM", x))) }

// RTrim writes RTRIM(x).
func RTrim[Res any](x deform.Operand[string, Res]) Res { return x.IRWrap(ir.Seal(db.Call("RTRIM", x))) }

// Replace writes REPLACE(x, from, to).
func Replace[Res any](x deform.Operand[string, Res], from, to string) Res {
	return x.IRWrap(ir.Seal(db.Call("REPLACE", x, from, to)))
}

// Substr writes SUBSTR(x, start, length); the first character is 1. The databases differ for a start below 1 and a
// negative length.
func Substr[Res any](x deform.Operand[string, Res], start, length int) Res {
	return x.IRWrap(ir.Seal(db.Call("SUBSTR", x, start, length)))
}

// Abs writes ABS(x).
func Abs[T, Res any](x deform.Operand[T, Res]) Res {
	return x.IRWrap(ir.Seal(build.TypeFromArgs(db.Call("ABS", x))))
}

// Floor writes FLOOR(x) of a decimal or a float. An integer is ErrOperandType: it is already whole, and PostgreSQL would
// make a double precision of it, 9007199254740992 of 9007199254740993.
func Floor[T, Res any](x deform.Operand[T, Res]) Res {
	return x.IRWrap(ir.Seal(build.TypeFromArgs(db.Call("FLOOR", x))))
}

// Ceil writes CEIL(x) of a decimal or a float. An integer is ErrOperandType, as in Floor.
func Ceil[T, Res any](x deform.Operand[T, Res]) Res {
	return x.IRWrap(ir.Seal(build.TypeFromArgs(db.Call("CEIL", x))))
}

func math(name string, args ...any) deform.NullScalarExpr[float64] {
	return deform.IRNullExprFromNode[float64](build.Nullable(db.Call(name, args...)))
}

// Sqrt writes SQRT(x). PostgreSQL fails for a negative number; the other two give NULL.
func Sqrt[T deform.Number](x deform.Expr[T]) deform.NullScalarExpr[float64] { return math("SQRT", x) }

// Power writes POWER(x, y).
func Power[T deform.Number](x deform.Expr[T], y float64) deform.NullScalarExpr[float64] {
	return math("POWER", x, y)
}

// Exp writes EXP(x).
func Exp[T deform.Number](x deform.Expr[T]) deform.NullScalarExpr[float64] { return math("EXP", x) }

// Ln writes LN(x).
func Ln[T deform.Number](x deform.Expr[T]) deform.NullScalarExpr[float64] { return math("LN", x) }

// Log10 writes LOG10(x).
func Log10[T deform.Number](x deform.Expr[T]) deform.NullScalarExpr[float64] { return math("LOG10", x) }

// Sin writes SIN(x).
func Sin[T deform.Number](x deform.Expr[T]) deform.NullScalarExpr[float64] { return math("SIN", x) }

// Cos writes COS(x).
func Cos[T deform.Number](x deform.Expr[T]) deform.NullScalarExpr[float64] { return math("COS", x) }

// Tan writes TAN(x).
func Tan[T deform.Number](x deform.Expr[T]) deform.NullScalarExpr[float64] { return math("TAN", x) }

// Asin writes ASIN(x). PostgreSQL fails outside -1 to 1; the other two give NULL.
func Asin[T deform.Number](x deform.Expr[T]) deform.NullScalarExpr[float64] { return math("ASIN", x) }

// Acos writes ACOS(x). PostgreSQL fails outside -1 to 1; the other two give NULL.
func Acos[T deform.Number](x deform.Expr[T]) deform.NullScalarExpr[float64] { return math("ACOS", x) }

// Atan writes ATAN(x).
func Atan[T deform.Number](x deform.Expr[T]) deform.NullScalarExpr[float64] { return math("ATAN", x) }

// Atan2 writes ATAN2(y, x).
func Atan2[Y, X deform.Number](y deform.Expr[Y], x deform.Expr[X]) deform.NullScalarExpr[float64] {
	return math("ATAN2", y, x)
}

// Radians writes RADIANS(x).
func Radians[T deform.Number](x deform.Expr[T]) deform.NullScalarExpr[float64] {
	return math("RADIANS", x)
}

// Degrees writes DEGREES(x).
func Degrees[T deform.Number](x deform.Expr[T]) deform.NullScalarExpr[float64] {
	return math("DEGREES", x)
}

// OctetLength writes OCTET_LENGTH(x), the length in bytes.
func OctetLength(x deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("OCTET_LENGTH", x))
}

// CharLength writes CHAR_LENGTH(x), the length in characters; SQLite spells it LENGTH.
func CharLength(x deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("CHAR_LENGTH", x))
}

// Date writes DATE(t), the day in the time zone of the session; SQLite uses UTC. The result has the type date, so a
// time.Time compared with it is sent as its own year, month and day.
func Date[Res any](t deform.Operand[time.Time, Res]) Res {
	n := db.Call("DATE", t)
	n.SetType(ir.DateType)
	n.SetKind(ir.KindTime)
	return t.IRWrap(ir.Seal(n))
}

// ConcatWS writes CONCAT_WS(sep, x, more...), leaving out NULL. Every operand is text, because the databases write
// booleans and times differently. SQLite has it from 3.50.2.
func ConcatWS(sep string, x deform.Expr[string], more ...deform.Expr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Never(build.TypeFromArgs(db.Call("CONCAT_WS", sep, x, build.List(more)))))
}

// Concat writes CONCAT(x, more...). The databases treat NULL differently, so no operand may be NULL.
func Concat(x deform.NonNullExpr[string], more ...deform.NonNullExpr[string]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.TypeFromArgs(db.Call("CONCAT", x, build.List(more))))
}

// Greatest writes GREATEST(x, y, more), max(x, y, more) on SQLite, where max of one operand is the aggregate. The databases treat NULL differently, so no operand may be NULL.
func Greatest[T any](x, y deform.NonNullExpr[T], more ...deform.NonNullExpr[T]) deform.ScalarExpr[T] {
	return deform.ExprFromNode[T](db.Call("GREATEST", x, y, build.List(more)))
}

// Least writes LEAST(x, y, more), min(x, y, more) on SQLite, where min of one operand is the aggregate. The databases treat NULL differently, so no operand may be NULL.
func Least[T any](x, y deform.NonNullExpr[T], more ...deform.NonNullExpr[T]) deform.ScalarExpr[T] {
	return deform.ExprFromNode[T](db.Call("LEAST", x, y, build.List(more)))
}

// CurrentTimestamp writes CURRENT_TIMESTAMP, with (6) on MySQL: the start of the transaction on PostgreSQL,
// the start of the statement on MySQL and SQLite. SQLite gives whole seconds in UTC.
func CurrentTimestamp() deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](build.Never(db.Keyword("CURRENT_TIMESTAMP")))
}

// Unit is a unit of time that has the same length on every database. The four units below are all there are.
type Unit struct{ word string }

var (
	// Second is one second.
	Second = Unit{"SECOND"}
	// Minute is 60 seconds.
	Minute = Unit{"MINUTE"}
	// Hour is 60 minutes.
	Hour = Unit{"HOUR"}
	// Day is one day.
	Day = Unit{"DAY"}
)

// AddInterval writes t + n units: t + n * INTERVAL '1 second' on PostgreSQL, t + INTERVAL n SECOND on MySQL,
// datetime(t, n || ' seconds') on SQLite, which drops fractions of a second; date(t, ...) there when t is a date and
// u is Day. A negative n goes back in time. When t is a date (ir.DateType) and u is Day, the result type is
// ir.DateType; otherwise it is a point in time, and a time.Time compared with it is sent accordingly.
func AddInterval[Res any](t deform.Operand[time.Time, Res], n int64, u Unit) Res {
	res := db.Syntax("ADD_INTERVAL", t, n, db.Keyword(u.word))
	if tn := ir.NodeOf(t); u == Day && tn != nil && tn.Type() == ir.DateType {
		res.SetType(ir.DateType)
		res.SetKind(ir.KindTime)
	}
	return t.IRWrap(ir.Seal(res))
}

// AddIntervalExpr writes t + n units with the number taken from an expression; it can be NULL when n can.
// When t is a date (ir.DateType) and u is Day, the result type is ir.DateType.
func AddIntervalExpr(t deform.Expr[time.Time], n deform.Expr[int64], u Unit) deform.NullScalarExpr[time.Time] {
	res := db.Syntax("ADD_INTERVAL", t, n, db.Keyword(u.word))
	if tn := ir.NodeOf(t); u == Day && tn != nil && tn.Type() == ir.DateType {
		res.SetType(ir.DateType)
		res.SetKind(ir.KindTime)
	}
	return deform.IRNullExprFromNode[time.Time](res)
}

// Call writes name(args) for a function that exists under this name on every database used; name may be schema.name.
// The name chooses the function, so it must not come from input.
func Call[ResultType any](name string, args ...deform.Node) deform.ScalarExpr[ResultType] {
	return deform.ExprFromNode[ResultType](db.Call(name, build.List(args)))
}

// NullCall is Call for a function that can return NULL.
func NullCall[ResultType any](name string, args ...deform.Node) deform.NullScalarExpr[ResultType] {
	return deform.IRNullExprFromNode[ResultType](build.Nullable(db.Call(name, build.List(args))))
}

// CallAgg writes the aggregate name(args), NULL for an empty group.
func CallAgg[ResultType any](name string, args ...deform.Node) deform.NullAggExpr[ResultType] {
	return deform.IRNullAggFromNode[ResultType](db.Agg(name, build.List(args)))
}
