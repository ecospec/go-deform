package pg

import (
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
)

// CurrentDate writes CURRENT_DATE.
func CurrentDate() deform.ScalarExpr[Date] {
	return deform.ExprFromNode[Date](db.Keyword("CURRENT_DATE"))
}

// CurrentTime writes CURRENT_TIME.
func CurrentTime() deform.ScalarExpr[Time] {
	return deform.ExprFromNode[Time](db.Keyword("CURRENT_TIME"))
}

// LocalTime writes LOCALTIME.
func LocalTime() deform.ScalarExpr[Time] {
	return deform.ExprFromNode[Time](db.Keyword("LOCALTIME"))
}

// LocalTimestamp writes LOCALTIMESTAMP.
func LocalTimestamp() deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Keyword("LOCALTIMESTAMP"))
}

// CurrentTimeP writes CURRENT_TIME(precision).
func CurrentTimeP(precision int) deform.ScalarExpr[Time] {
	return deform.ExprFromNode[Time](db.Call("CURRENT_TIME", ir.Literal(precision)))
}

// CurrentTimestampP writes CURRENT_TIMESTAMP(precision).
func CurrentTimestampP(precision int) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("CURRENT_TIMESTAMP", ir.Literal(precision)))
}

// LocalTimeP writes LOCALTIME(precision).
func LocalTimeP(precision int) deform.ScalarExpr[Time] {
	return deform.ExprFromNode[Time](db.Call("LOCALTIME", ir.Literal(precision)))
}

// LocalTimestampP writes LOCALTIMESTAMP(precision).
func LocalTimestampP(precision int) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("LOCALTIMESTAMP", ir.Literal(precision)))
}

// Now writes NOW().
func Now() deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("NOW"))
}

// ClockTimestamp writes CLOCK_TIMESTAMP().
func ClockTimestamp() deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("CLOCK_TIMESTAMP"))
}

// StatementTimestamp writes STATEMENT_TIMESTAMP().
func StatementTimestamp() deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("STATEMENT_TIMESTAMP"))
}

// TransactionTimestamp writes TRANSACTION_TIMESTAMP().
func TransactionTimestamp() deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("TRANSACTION_TIMESTAMP"))
}

// TimeOfDay writes TIMEOFDAY().
func TimeOfDay() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("TIMEOFDAY"))
}

// ToTimestamp writes TO_TIMESTAMP(epoch).
func ToTimestamp(epoch deform.Expr[float64]) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("TO_TIMESTAMP", epoch))
}

// ToTimestampText writes TO_TIMESTAMP(text, format).
func ToTimestampText(text, format deform.Expr[string]) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("TO_TIMESTAMP", text, format))
}

// Extract writes EXTRACT(field, expr).
// The field is a keyword; ToSQL checks it against the list of the server.
func Extract(field string, expr deform.Node) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](build.TypeFromArgs(db.Syntax("EXTRACT", db.Keyword(field), db.Keyword("FROM"), expr)))
}

// DateTrunc writes DATE_TRUNC(field, expr, tz).
func DateTrunc(field string, expr deform.Node, tz ...string) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](build.TypeFromArgs(db.Call("DATE_TRUNC", field, expr, build.Values(tz))))
}

// DatePart writes DATE_PART(field, expr).
func DatePart(field string, expr deform.Node) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](build.TypeFromArgs(db.Call("DATE_PART", field, expr)))
}

// DateBin writes DATE_BIN(stride, source, origin).
func DateBin(stride deform.Expr[Interval], source, origin deform.Node) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("DATE_BIN", stride, source, origin))
}

// DateAdd writes DATE_ADD(ts, interval, tz).
func DateAdd(ts, interval deform.Node, tz ...string) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("DATE_ADD", ts, interval, build.Values(tz)))
}

// DateSubtract writes DATE_SUBTRACT(ts, interval, tz).
func DateSubtract(ts, interval deform.Node, tz ...string) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("DATE_SUBTRACT", ts, interval, build.Values(tz)))
}

// Age writes AGE(ts1, ts2).
func Age(ts1 deform.Node, ts2 ...deform.Node) deform.ScalarExpr[Interval] {
	return deform.ExprFromNode[Interval](db.Call("AGE", ts1, build.List(ts2)))
}

// IsFinite writes ISFINITE(expr).
func IsFinite(expr deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ISFINITE", expr))
}

// JustifyDays writes JUSTIFY_DAYS(iv).
func JustifyDays(iv deform.Expr[Interval]) deform.ScalarExpr[Interval] {
	return deform.ExprFromNode[Interval](db.Call("JUSTIFY_DAYS", iv))
}

// JustifyHours writes JUSTIFY_HOURS(iv).
func JustifyHours(iv deform.Expr[Interval]) deform.ScalarExpr[Interval] {
	return deform.ExprFromNode[Interval](db.Call("JUSTIFY_HOURS", iv))
}

// JustifyInterval writes JUSTIFY_INTERVAL(iv).
func JustifyInterval(iv deform.Expr[Interval]) deform.ScalarExpr[Interval] {
	return deform.ExprFromNode[Interval](db.Call("JUSTIFY_INTERVAL", iv))
}

// MakeDate writes MAKE_DATE(year, month, day).
func MakeDate[Y, M, D any](year deform.Expr[Y], month deform.Expr[M], day deform.Expr[D]) deform.ScalarExpr[Date] {
	return deform.ExprFromNode[Date](db.Call("MAKE_DATE", year, month, day))
}

// MakeTime writes MAKE_TIME(hour, min, sec).
func MakeTime[H, M, S any](hour deform.Expr[H], min deform.Expr[M], sec deform.Expr[S]) deform.ScalarExpr[Time] {
	return deform.ExprFromNode[Time](db.Call("MAKE_TIME", hour, min, sec))
}

// MakeTimestamp writes MAKE_TIMESTAMP(year, month, day, hour, min, sec).
func MakeTimestamp(year, month, day, hour, min, sec deform.Node) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("MAKE_TIMESTAMP", year, month, day, hour, min, sec))
}

// MakeTimestampTZ writes MAKE_TIMESTAMPTZ(year, month, day, hour, min, sec, tz).
func MakeTimestampTZ(year, month, day, hour, min, sec deform.Node, tz ...deform.Expr[string]) deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](db.Call("MAKE_TIMESTAMPTZ", year, month, day, hour, min, sec, build.List(tz)))
}

// MakeInterval writes MAKE_INTERVAL(name => val, ...) using PostgreSQL named arguments.
func MakeInterval(args ...IntervalArg) deform.ScalarExpr[Interval] {
	return deform.ExprFromNode[Interval](db.Call("MAKE_INTERVAL", intervalArgs(args)))
}

// MakeIntervalPositional writes MAKE_INTERVAL(years, months, weeks, days, hours, mins, secs).
func MakeIntervalPositional(years, months, weeks, days, hours, mins, secs deform.Node) deform.ScalarExpr[Interval] {
	return deform.ExprFromNode[Interval](db.Call("MAKE_INTERVAL", years, months, weeks, days, hours, mins, secs))
}
