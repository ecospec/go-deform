package pg

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ast"
)

// Parameterless SQL Date/Time Keywords & Precision Variants

func CurrentDate() deform.ScalarExpr[Date] {
	return deform.ExprFromNode[Date](litSQLNode("CURRENT_DATE"))
}

func CurrentTime() deform.ScalarExpr[Time] {
	return deform.ExprFromNode[Time](litSQLNode("CURRENT_TIME"))
}

func CurrentTimestamp() deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](litSQLNode("CURRENT_TIMESTAMP"))
}

func LocalTime() deform.ScalarExpr[Time] {
	return deform.ExprFromNode[Time](litSQLNode("LOCALTIME"))
}

func LocalTimestamp() deform.ScalarExpr[time.Time] {
	return deform.ExprFromNode[time.Time](litSQLNode("LOCALTIMESTAMP"))
}

func timePrecisionKeyword[V any](kw string, precision int) deform.ScalarExpr[V] {
	if precision < 0 || precision > 6 {
		return errorExpr[V](fmt.Errorf("pg: %s precision %d out of range [0, 6]", kw, precision))
	}
	return deform.ExprFromNode[V](litSQLNode(kw + "(" + strconv.Itoa(precision) + ")"))
}

func CurrentTimeP(precision int) deform.ScalarExpr[Time] {
	return timePrecisionKeyword[Time]("CURRENT_TIME", precision)
}

func CurrentTimestampP(precision int) deform.ScalarExpr[time.Time] {
	return timePrecisionKeyword[time.Time]("CURRENT_TIMESTAMP", precision)
}

func LocalTimeP(precision int) deform.ScalarExpr[Time] {
	return timePrecisionKeyword[Time]("LOCALTIME", precision)
}

func LocalTimestampP(precision int) deform.ScalarExpr[time.Time] {
	return timePrecisionKeyword[time.Time]("LOCALTIMESTAMP", precision)
}

// Clock & Transaction Timestamps

func Now() deform.ScalarExpr[time.Time] {
	return funcExpr[time.Time]("NOW")
}

func ClockTimestamp() deform.ScalarExpr[time.Time] {
	return funcExpr[time.Time]("CLOCK_TIMESTAMP")
}

func StatementTimestamp() deform.ScalarExpr[time.Time] {
	return funcExpr[time.Time]("STATEMENT_TIMESTAMP")
}

func TransactionTimestamp() deform.ScalarExpr[time.Time] {
	return funcExpr[time.Time]("TRANSACTION_TIMESTAMP")
}

func TimeOfDay() deform.ScalarExpr[string] {
	return funcExpr[string]("TIMEOFDAY")
}

func ToTimestamp(epoch deform.Expr[float64]) deform.ScalarExpr[time.Time] {
	return funcExpr[time.Time]("TO_TIMESTAMP", unwrapExpr(epoch))
}

func ToTimestampText(text, format deform.Expr[string]) deform.ScalarExpr[time.Time] {
	return funcExpr[time.Time]("TO_TIMESTAMP", unwrapExpr(text), unwrapExpr(format))
}

// Extract, DateTrunc, DatePart, DateBin, DateAdd, DateSubtract, Age

var validExtractFields = map[string]struct{}{
	"CENTURY":         {},
	"DAY":             {},
	"DECADE":          {},
	"DOW":             {},
	"DOY":             {},
	"EPOCH":           {},
	"HOUR":            {},
	"ISODOW":          {},
	"ISOYEAR":         {},
	"JULIAN":          {},
	"MICROSECONDS":    {},
	"MILLENNIUM":      {},
	"MILLISECONDS":    {},
	"MINUTE":          {},
	"MONTH":           {},
	"QUARTER":         {},
	"SECOND":          {},
	"TIMEZONE":        {},
	"TIMEZONE_HOUR":   {},
	"TIMEZONE_MINUTE": {},
	"WEEK":            {},
	"YEAR":            {},
}

func Extract(field string, expr deform.Node) deform.ScalarExpr[float64] {
	upper := strings.ToUpper(strings.TrimSpace(field))
	if _, ok := validExtractFields[upper]; !ok {
		return errorExpr[float64](fmt.Errorf("pg: invalid EXTRACT temporal field %q", field))
	}
	ce := sanitizeASTNode(expr)
	return deform.ExprFromNode[float64](&customASTNode{
		kind:     "extract",
		key:      upper,
		children: []ast.Node{ce},
		appendFn: func(w *ast.Writer) error {
			w.WriteString("EXTRACT(")
			w.WriteString(upper)
			w.WriteString(" FROM ")
			if err := appendNode(w, ce); err != nil {
				return err
			}
			w.WriteByte(')')
			return nil
		},
	})
}

func DateTrunc(field string, expr deform.Node, tz ...string) deform.ScalarExpr[time.Time] {
	if len(tz) > 1 {
		return errorExpr[time.Time](fmt.Errorf("pg: DateTrunc accepts at most 1 timezone argument"))
	}
	args := []ast.Node{valNode(field), sanitizeASTNode(expr)}
	if len(tz) == 1 {
		args = append(args, valNode(tz[0]))
	}
	return funcExpr[time.Time]("DATE_TRUNC", args...)
}

func DatePart(field string, expr deform.Node) deform.ScalarExpr[float64] {
	return funcExpr[float64]("DATE_PART", valNode(field), sanitizeASTNode(expr))
}

func DateBin(stride deform.Expr[Interval], source, origin deform.Node) deform.ScalarExpr[time.Time] {
	return funcExpr[time.Time]("DATE_BIN", unwrapExpr(stride), sanitizeASTNode(source), sanitizeASTNode(origin))
}

func DateAdd(ts, interval deform.Node, tz ...string) deform.ScalarExpr[time.Time] {
	if len(tz) > 1 {
		return errorExpr[time.Time](fmt.Errorf("pg: DateAdd accepts at most 1 timezone argument"))
	}
	args := []ast.Node{sanitizeASTNode(ts), sanitizeASTNode(interval)}
	if len(tz) == 1 {
		args = append(args, valNode(tz[0]))
	}
	return funcExpr[time.Time]("DATE_ADD", args...)
}

func DateSubtract(ts, interval deform.Node, tz ...string) deform.ScalarExpr[time.Time] {
	if len(tz) > 1 {
		return errorExpr[time.Time](fmt.Errorf("pg: DateSubtract accepts at most 1 timezone argument"))
	}
	args := []ast.Node{sanitizeASTNode(ts), sanitizeASTNode(interval)}
	if len(tz) == 1 {
		args = append(args, valNode(tz[0]))
	}
	return funcExpr[time.Time]("DATE_SUBTRACT", args...)
}

func Age(ts1 deform.Node, ts2 ...deform.Node) deform.ScalarExpr[Interval] {
	if len(ts2) > 1 {
		return errorExpr[Interval](fmt.Errorf("pg: Age accepts at most 2 arguments"))
	}
	args := []ast.Node{sanitizeASTNode(ts1)}
	if len(ts2) == 1 {
		args = append(args, sanitizeASTNode(ts2[0]))
	}
	return funcExpr[Interval]("AGE", args...)
}

// Interval & Validity Helpers

func IsFinite(expr deform.Node) deform.BoolExpr {
	return funcBool("ISFINITE", sanitizeASTNode(expr))
}

func JustifyDays(iv deform.Expr[Interval]) deform.ScalarExpr[Interval] {
	return funcExpr[Interval]("JUSTIFY_DAYS", unwrapExpr(iv))
}

func JustifyHours(iv deform.Expr[Interval]) deform.ScalarExpr[Interval] {
	return funcExpr[Interval]("JUSTIFY_HOURS", unwrapExpr(iv))
}

func JustifyInterval(iv deform.Expr[Interval]) deform.ScalarExpr[Interval] {
	return funcExpr[Interval]("JUSTIFY_INTERVAL", unwrapExpr(iv))
}

// Constructors: MakeDate, MakeTime, MakeTimestamp, MakeTimestampTZ, MakeInterval

func MakeDate[Y, M, D any](year deform.Expr[Y], month deform.Expr[M], day deform.Expr[D]) deform.ScalarExpr[Date] {
	return funcExpr[Date]("MAKE_DATE", unwrapExpr(year), unwrapExpr(month), unwrapExpr(day))
}

func MakeTime[H, M, S any](hour deform.Expr[H], min deform.Expr[M], sec deform.Expr[S]) deform.ScalarExpr[Time] {
	return funcExpr[Time]("MAKE_TIME", unwrapExpr(hour), unwrapExpr(min), unwrapExpr(sec))
}

func MakeTimestamp(year, month, day, hour, min, sec deform.Node) deform.ScalarExpr[time.Time] {
	return funcExpr[time.Time](
		"MAKE_TIMESTAMP",
		sanitizeASTNode(year), sanitizeASTNode(month), sanitizeASTNode(day),
		sanitizeASTNode(hour), sanitizeASTNode(min), sanitizeASTNode(sec),
	)
}

func MakeTimestampTZ(year, month, day, hour, min, sec deform.Node, tz ...deform.Expr[string]) deform.ScalarExpr[time.Time] {
	if len(tz) > 1 {
		return errorExpr[time.Time](fmt.Errorf("pg: MakeTimestampTZ accepts at most 1 timezone argument"))
	}
	args := []ast.Node{
		sanitizeASTNode(year), sanitizeASTNode(month), sanitizeASTNode(day),
		sanitizeASTNode(hour), sanitizeASTNode(min), sanitizeASTNode(sec),
	}
	if len(tz) == 1 {
		args = append(args, unwrapExpr(tz[0]))
	}
	return funcExpr[time.Time]("MAKE_TIMESTAMPTZ", args...)
}

// IntervalArg specifies a named parameter for MakeInterval.
type IntervalArg struct {
	name string
	val  ast.Node
}

func intervalNamedArg(name string, v any) IntervalArg {
	if n, ok := v.(ast.Node); ok {
		return IntervalArg{name: name, val: sanitizeASTNode(n)}
	}
	return IntervalArg{name: name, val: valNode(v)}
}

func IntervalYears(v any) IntervalArg  { return intervalNamedArg("years", v) }
func IntervalMonths(v any) IntervalArg { return intervalNamedArg("months", v) }
func IntervalWeeks(v any) IntervalArg  { return intervalNamedArg("weeks", v) }
func IntervalDays(v any) IntervalArg   { return intervalNamedArg("days", v) }
func IntervalHours(v any) IntervalArg  { return intervalNamedArg("hours", v) }
func IntervalMins(v any) IntervalArg   { return intervalNamedArg("mins", v) }
func IntervalSecs(v any) IntervalArg   { return intervalNamedArg("secs", v) }

// MakeInterval emits MAKE_INTERVAL(name => val, ...) using PostgreSQL named arguments.
func MakeInterval(args ...IntervalArg) deform.ScalarExpr[Interval] {
	children := make([]ast.Node, len(args))
	names := make([]string, len(args))
	for i, a := range args {
		if a.name == "" {
			return errorExpr[Interval](fmt.Errorf("pg: empty IntervalArg"))
		}
		names[i] = a.name
		children[i] = sanitizeASTNode(a.val)
	}
	return deform.ExprFromNode[Interval](&customASTNode{
		kind:     "make_interval",
		key:      strings.Join(names, ","),
		children: children,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("MAKE_INTERVAL(")
			for i := range args {
				if i > 0 {
					w.WriteString(", ")
				}
				w.WriteString(names[i])
				w.WriteString(" => ")
				if err := appendNode(w, children[i]); err != nil {
					return err
				}
			}
			w.WriteByte(')')
			return nil
		},
	})
}

func MakeIntervalPositional(years, months, weeks, days, hours, mins, secs deform.Node) deform.ScalarExpr[Interval] {
	return funcExpr[Interval](
		"MAKE_INTERVAL",
		sanitizeASTNode(years), sanitizeASTNode(months), sanitizeASTNode(weeks),
		sanitizeASTNode(days), sanitizeASTNode(hours), sanitizeASTNode(mins), sanitizeASTNode(secs),
	)
}
