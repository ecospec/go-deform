// Package my holds what only MySQL has: its functions, statements, clauses and options. Everything
// here carries the MySQL mark, so ToSQL on another database returns deform.ErrUnsupportedByDialect.
//
// A statement is a value: db.Exec(ctx, my.OptimizeTable(...)). A clause goes into Ext, an option into
// TableDef.Add, TableDef.Column or IndexSpec.Add.
package my

import (
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
	"github.com/ecospec/go-deform/internal/sqltext"
)

const db = build.DB(ir.MySQL)

// Call writes name(args) for any function; name may be database.name and is checked as an identifier. The name chooses
// the function, so it must not come from input.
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

// Op writes a op b for any operator; deform.Cond makes a condition of an Op[bool].
// ToSQL refuses "", #, --, /*, */, ; and ||: #/--//*/*/ start or end comments, ; terminates a statement,
// and || is OR or concatenation depending on sql_mode.
func Op[ResultType any](a deform.Node, op sqltext.Constant_orUseUnsafeSQL, b deform.Node) deform.ScalarExpr[ResultType] {
	return deform.ExprFromNode[ResultType](db.Infix(string(op), a, b))
}

// Clause writes raw text at the end of a statement or definition; every Ext and Add takes it.
func Clause(tpl sqltext.Constant_orUseUnsafeSQL, args ...any) ir.RawClause {
	return ir.NewRawClause(db.Clause("", raw(tpl, args)))
}

// TableClause writes raw text after one reference of a table and keeps its type.
func TableClause[S deform.Source](s S, tpl sqltext.Constant_orUseUnsafeSQL, args ...any) S {
	return deform.IRModifySource(s, ir.SealModifier(db.Modifier("", raw(tpl, args))))
}

// raw reads a template the way deform.Raw does: ? takes values, columns, relations and queries.
func raw(tpl sqltext.Constant_orUseUnsafeSQL, args []any) *ir.Node {
	n := ir.NodeOf(deform.Raw[any](tpl, args...)).Clone()
	n.SetDBs(ir.MySQL)
	return n
}

func interval(n any, unit string) *ir.Node {
	return build.Never(db.Syntax("INTERVAL", n, db.Keyword(unit)))
}

// Interval writes INTERVAL n unit, an operand of Op with + or -; it is not a value by itself. ToSQL checks the unit
// against the list of the server.
func Interval(n int64, unit string) deform.Node { return interval(n, unit) }

// DateAdd writes DATE_ADD(t, INTERVAL n unit).
func DateAdd[Res any](t deform.Operand[time.Time, Res], n int64, unit string) Res {
	return t.IRWrap(ir.Seal(db.Call("DATE_ADD", t, interval(n, unit))))
}

// DateAddExpr writes DATE_ADD(t, INTERVAL n unit) with the number taken from an expression.
func DateAddExpr(t deform.Expr[time.Time], n deform.Expr[int64], unit string) deform.NullScalarExpr[time.Time] {
	return deform.IRNullExprFromNode[time.Time](db.Call("DATE_ADD", t, interval(n, unit)))
}

// DateSub writes DATE_SUB(t, INTERVAL n unit).
func DateSub[Res any](t deform.Operand[time.Time, Res], n int64, unit string) Res {
	return t.IRWrap(ir.Seal(db.Call("DATE_SUB", t, interval(n, unit))))
}

// DateSubExpr writes DATE_SUB(t, INTERVAL n unit) with the number taken from an expression.
func DateSubExpr(t deform.Expr[time.Time], n deform.Expr[int64], unit string) deform.NullScalarExpr[time.Time] {
	return deform.IRNullExprFromNode[time.Time](db.Call("DATE_SUB", t, interval(n, unit)))
}

// Extract writes EXTRACT(unit FROM t). The unit is a keyword; ToSQL checks it against the list of the server.
func Extract(unit string, t deform.Expr[time.Time]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Syntax("EXTRACT", db.Keyword(unit), db.Keyword("FROM"), t))
}

// ConvertUsing writes CONVERT(x USING charset).
func ConvertUsing[Res any](x deform.Operand[string, Res], charset string) Res {
	return x.IRWrap(ir.Seal(db.Syntax("CONVERT", x, db.Keyword("USING"), db.Name(charset))))
}

// Position writes POSITION(substr IN s).
func Position(substr string, s deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Syntax("POSITION", substr, db.Keyword("IN"), s))
}

// PositionExpr writes POSITION(substr IN s).
func PositionExpr(substr, s deform.Expr[string]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Syntax("POSITION", substr, db.Keyword("IN"), s))
}

// Field writes FIELD(x, vs): the position of x in vs, 0 when it is not there.
func Field[T any](x deform.Expr[T], vs ...T) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.Never(db.Call("FIELD", x, build.Values(vs))))
}

// FieldExpr writes FIELD(x, ys).
func FieldExpr[T any](x deform.Expr[T], ys ...deform.Expr[T]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.Never(db.Call("FIELD", x, build.List(ys))))
}

// If writes IF(c, a, b).
func If[T any](c deform.BoolExpr, a, b T) deform.ScalarExpr[T] {
	return deform.ExprFromNode[T](build.Never(db.Call("IF", c, ir.Param(a), ir.Param(b))))
}

// IfExpr writes IF(c, a, b); it can be NULL when a or b can.
func IfExpr[T any](c deform.BoolExpr, a, b deform.Expr[T]) deform.NullScalarExpr[T] {
	return deform.IRNullExprFromNode[T](build.Nullable(db.Call("IF", c, a, b)))
}

// IfNull writes IFNULL(x, v).
func IfNull[T any](x deform.Expr[T], v T) deform.ScalarExpr[T] {
	return deform.ExprFromNode[T](build.Never(db.Call("IFNULL", x, ir.Param(v))))
}

// IfNullExpr writes IFNULL(x, y); the result can be NULL when y can.
func IfNullExpr[T, Res any](x deform.Expr[T], y deform.Operand[T, Res]) Res {
	n := db.Call("IFNULL", x, y)
	n.SetNull(ir.NullIfAllArgs)
	return y.IRWrap(ir.Seal(n))
}

// GroupConcat writes GROUP_CONCAT(x SEPARATOR separator), or GROUP_CONCAT(x) without a separator, which joins
// with a comma. It is NULL for an empty group. More than one separator is an error of ToSQL. The server cuts
// the result at group_concat_max_len, 1024 bytes by default.
func GroupConcat(x deform.Node, separator ...string) deform.NullAggExpr[string] {
	args := []any{x}
	for _, s := range separator {
		args = append(args, db.Keyword("SEPARATOR"), ir.Literal(s))
	}
	return deform.IRNullAggFromNode[string](db.Agg("GROUP_CONCAT", args...))
}

// JSONValue writes JSON_VALUE(doc, path RETURNING type ERROR ON ERROR), with the type taken from T.
func JSONValue[T any](doc deform.Node, path string) deform.NullScalarExpr[T] {
	return deform.IRNullExprFromNode[T](build.Nullable(db.Syntax("JSON_VALUE", doc, ir.Literal(path), db.Keyword("ERROR ON ERROR"))))
}

// LastInsertID writes LAST_INSERT_ID(), the number the previous INSERT on this connection got, or
// LAST_INSERT_ID(x), which also sets it. An INSERT that gives the number itself, or that goes through a view without
// the AUTO_INCREMENT column, leaves the old number: read LastInsertId of its result. Without x it is refused on the
// pool; run both statements inside one db.WithinTx.
func LastInsertID(x ...deform.Expr[int64]) deform.ScalarExpr[int64] {
	n := db.Call("LAST_INSERT_ID", build.List(x))
	if len(x) == 0 {
		n = build.SameConn(n)
	}
	return deform.ExprFromNode[int64](n)
}

// Grouping writes GROUPING(xs), used with WithRollup.
func Grouping(xs ...deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.Never(db.Call("GROUPING", build.List(xs))))
}

// Version writes VERSION().
func Version() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Never(db.Call("VERSION")))
}

// CurrentUser writes CURRENT_USER(), the account that decides the privileges.
func CurrentUser() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](build.Never(db.Call("CURRENT_USER")))
}

func onConn(n *ir.Node) *ir.Node {
	n.SetPlace(ir.InConn | ir.InConnTx)
	return build.Nullable(n)
}

// GetLock writes GET_LOCK(name, timeout): 1, 0 after timeout seconds, or NULL on an error. It belongs to the connection.
func GetLock(name string, timeout int) deform.NullScalarExpr[int64] {
	return deform.IRNullExprFromNode[int64](onConn(db.Call("GET_LOCK", name, timeout)))
}

// ReleaseLock writes RELEASE_LOCK(name).
func ReleaseLock(name string) deform.NullScalarExpr[int64] {
	return deform.IRNullExprFromNode[int64](onConn(db.Call("RELEASE_LOCK", name)))
}

// MatchExpr is MATCH (cols) without its search text.
type MatchExpr struct{ cols []*ir.Node }

// Match writes MATCH (cols); the columns must be those of one full-text index.
func Match(cols ...deform.Column) MatchExpr { return MatchExpr{build.List(cols)} }

func (m MatchExpr) against(q, mode string) MatchScore {
	args := []any{m.cols, db.Keyword("AGAINST"), q}
	if mode != "" {
		args = append(args, db.Keyword(mode))
	}
	return MatchScore{deform.ExprFromNode[float64](build.Never(db.Syntax("MATCH", args...)))}
}

// Against writes AGAINST (q), a natural-language search.
func (m MatchExpr) Against(q string) MatchScore { return m.against(q, "") }

// AgainstBoolean writes AGAINST (q IN BOOLEAN MODE).
func (m MatchExpr) AgainstBoolean(q string) MatchScore { return m.against(q, "IN BOOLEAN MODE") }

// AgainstQueryExpansion writes AGAINST (q WITH QUERY EXPANSION).
func (m MatchExpr) AgainstQueryExpansion(q string) MatchScore {
	return m.against(q, "WITH QUERY EXPANSION")
}

// MatchScore is the relevance of a full-text search; it can be selected, compared and sorted by.
type MatchScore struct{ deform.ScalarExpr[float64] }

// Matches writes the same MATCH ... AGAINST as a condition.
func (s MatchScore) Matches() deform.BoolExpr {
	return deform.BoolFromNode(s)
}

// JSONTable writes JSON_TABLE(doc, path COLUMNS (...)) AS name. The fields of shape, a struct that embeds
// deform.Derived, give the columns: `db:"sku"` reads $.sku, `db:"tag" path:"$"` reads another path, and
// `db:"ord,ordinality"` is FOR ORDINALITY. A type in the tag is written as it stands; without one the column is
// LONGTEXT, DATETIME(6), DECIMAL(65,30) or the integer type of its Go type. Every column has ERROR ON ERROR, so a
// value that does not fit is an error, not NULL.
func JSONTable[S deform.Shape](name string, shape S, doc deform.Node, path string) S {
	return deform.FuncTable(name, shape, db.Syntax("JSON_TABLE", doc, ir.Literal(path)))
}

// JSONTableRows writes the rows as one JSON document read by JSON_TABLE, so there is one parameter. A time is the clock
// face in the location configured via mysql.WithLocation (default time.UTC), without an offset, matching what the driver
// writes for a bound one when the DSN loc agrees. WithExecutor inherits the client's dialect and loc; use NewSQLClient
// for a pool with a different loc. A column with type:date or mysql:date is written as a date. A time in a column with
// type:time is ErrUnsupportedByDialect; make it a string column, or use Values. When the DSN sets timeTruncate or
// sql_mode includes TIME_TRUNCATE_FRACTIONAL (with interpolateParams=false), a bound time is rounded/cut differently
// from JSON_TABLE; the library cannot see those settings, so use Values there too. A decimal with more than 30 digits
// after the point is refused.
func JSONTableRows[S deform.Source](rs *deform.RowSet[S]) *deform.RowSet[S] {
	return rs.IRSpread(ir.SpreadJSONTable)
}

func hinted[S deform.Source](s S, phrase string, is []deform.IndexRef) S {
	m := db.Modifier(phrase)
	for _, i := range is {
		m.Objs = append(m.Objs, ir.OpenObject(i.IRIndexRef()))
	}
	return deform.IRModifySource(s, ir.SealModifier(m))
}

// ForceIndex writes FORCE INDEX (is) after one reference of a table.
func ForceIndex[S deform.Source](s S, is ...deform.IndexRef) S { return hinted(s, "FORCE INDEX", is) }

// UseIndex writes USE INDEX (is) after one reference of a table; without indexes it uses none.
func UseIndex[S deform.Source](s S, is ...deform.IndexRef) S { return hinted(s, "USE INDEX", is) }

// IgnoreIndex writes IGNORE INDEX (is) after one reference of a table.
func IgnoreIndex[S deform.Source](s S, is ...deform.IndexRef) S { return hinted(s, "IGNORE INDEX", is) }

// Partition writes PARTITION (names) after one reference of a table.
func Partition[S deform.Source](s S, names ...string) S {
	return deform.IRModifySource(s, ir.SealModifier(db.Modifier("PARTITION", nameList(names))))
}

func nameList(names []string) []*ir.Node {
	nodes := make([]*ir.Node, len(names))
	for i, name := range names {
		nodes[i] = db.Name(name)
	}
	return nodes
}

// Hint writes /*+ tpl */ after the first keyword of SELECT, INSERT, UPDATE or DELETE.
func Hint(tpl sqltext.Constant_orUseUnsafeSQL) ir.QueryClause {
	return ir.NewQueryClause(db.Clause("HINT", db.Keyword(string(tpl))))
}

// MaxExecutionTime writes /*+ MAX_EXECUTION_TIME(ms) */. The server obeys it on the outermost SELECT only.
func MaxExecutionTime(ms int) deform.SelectClause {
	return ir.SelectClause(db.Clause("HINT", db.Call("MAX_EXECUTION_TIME", ir.Literal(ms))))
}

// WithRollup writes GROUP BY ... WITH ROLLUP.
func WithRollup() deform.SelectClause { return ir.SelectClause(db.Clause("WITH ROLLUP")) }

// Ignore writes INSERT IGNORE, UPDATE IGNORE or DELETE IGNORE: errors become warnings and rows are skipped.
func Ignore() deform.WriteClause { return ir.WriteClause(db.Clause("IGNORE")) }
