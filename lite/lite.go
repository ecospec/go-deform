// Package lite holds what only SQLite has: its functions, statements, clauses and options. Everything
// here carries the SQLite mark, so ToSQL on another database returns deform.ErrUnsupportedByDialect.
//
// A statement is a value: db.Exec(ctx, lite.Vacuum()). A clause goes into Ext, an option into
// TableDef.Add or TableDef.Column.
package lite

import (
	"strings"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
	"github.com/ecospec/go-deform/internal/sqltext"
)

const db = build.DB(ir.SQLite)

// Call writes name(args) for any function, including one the application registers with its driver. The name chooses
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
	n.SetDBs(ir.SQLite)
	return n
}

// RowID writes t.rowid.
func RowID(t deform.Source) deform.Col[int64] {
	n := ir.NewNode(ir.OpColumn, ir.NullNever)
	n.SetDBs(ir.SQLite)
	n.SetRel(ir.OpenRel(t.IRRel()))
	n.SetName("rowid")
	return deform.Col[int64]{ScalarExpr: deform.ExprFromNode[int64](n)}
}

// Glob writes x GLOB pattern; it is case-sensitive and uses * and ?.
func Glob(x deform.Expr[string], pattern string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("GLOB", x, pattern)))
}

// NotGlob writes x NOT GLOB pattern.
func NotGlob(x deform.Expr[string], pattern string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("NOT GLOB", x, pattern)))
}

// IfNull writes ifnull(x, v).
func IfNull[T any](x deform.Expr[T], v T) deform.ScalarExpr[T] {
	return deform.ExprFromNode[T](build.Never(db.Call("ifnull", x, ir.Param(v))))
}

// IfNullExpr writes ifnull(x, y); the result can be NULL when y can.
func IfNullExpr[T, Res any](x deform.Expr[T], y deform.Operand[T, Res]) Res {
	n := db.Call("ifnull", x, y)
	n.SetNull(ir.NullIfAllArgs)
	return y.IRWrap(ir.Seal(n))
}

// IIf writes iif(c, a, b).
func IIf[T any](c deform.BoolExpr, a, b T) deform.ScalarExpr[T] {
	return deform.ExprFromNode[T](build.Never(db.Call("iif", c, ir.Param(a), ir.Param(b))))
}

// IIfExpr writes iif(c, a, b); it can be NULL when a or b can.
func IIfExpr[T any](c deform.BoolExpr, a, b deform.Expr[T]) deform.NullScalarExpr[T] {
	return deform.IRNullExprFromNode[T](build.Nullable(db.Call("iif", c, a, b)))
}

// JSONExtract writes json_extract(doc, path): a scalar comes back as an SQL value, an object or array as text.
func JSONExtract[T any](doc deform.Node, path string) deform.NullScalarExpr[T] {
	return deform.IRNullExprFromNode[T](build.Nullable(db.Call("json_extract", doc, ir.Literal(path))))
}

// JSONEachRel is the shape of json_each and json_tree.
type JSONEachRel struct {
	deform.Derived
	Key     deform.NullCol[string] `db:"key"` // object key, or array position as a number
	Value   deform.NullCol[any]    `db:"value"`
	Type    deform.Col[string]     `db:"type"`
	Atom    deform.NullCol[any]    `db:"atom"`
	ID      deform.Col[int64]      `db:"id"`
	Parent  deform.NullCol[int64]  `db:"parent"`
	FullKey deform.Col[string]     `db:"fullkey"`
	Path    deform.Col[string]     `db:"path"`
}

// JSONEach writes json_each(doc) AS name: one row per element of the top level.
func JSONEach(name string, doc deform.Node) JSONEachRel {
	return deform.FuncTable(name, JSONEachRel{}, db.Call("json_each", doc))
}

// JSONTree writes json_tree(doc) AS name: one row per element at every level.
func JSONTree(name string, doc deform.Node) JSONEachRel {
	return deform.FuncTable(name, JSONEachRel{}, db.Call("json_tree", doc))
}

// JSONEachRows writes the rows as one JSON document read by json_each, so there is one parameter. A time is the same
// text as a bound one, not the form of encoding/json; under sqlite.WithPreserveTimeArg the driver writes the bound one,
// so a time is ErrOperandType here.
func JSONEachRows[S deform.Source](rs *deform.RowSet[S]) *deform.RowSet[S] {
	return rs.IRSpread(ir.SpreadJSONEach)
}

// TableXInfoRel is the shape of pragma_table_xinfo.
type TableXInfoRel struct {
	deform.Derived
	CID          deform.Col[int64]      `db:"cid"`
	Name         deform.Col[string]     `db:"name"`
	Type         deform.Col[string]     `db:"type"`
	NotNull      deform.Col[bool]       `db:"notnull"`
	DefaultValue deform.NullCol[string] `db:"dflt_value"`
	PrimaryKey   deform.Col[int64]      `db:"pk"`     // position in the primary key, 0 when not part of it
	Hidden       deform.Col[int64]      `db:"hidden"` // 2 virtual generated, 3 stored generated
}

// PragmaTableXInfo writes pragma_table_xinfo(table) AS name; table can be a column of a relation to its left.
func PragmaTableXInfo(name string, table deform.Node) TableXInfoRel {
	return deform.FuncTable(name, TableXInfoRel{}, db.Call("pragma_table_xinfo", table))
}

// IndexListRel is the shape of pragma_index_list.
type IndexListRel struct {
	deform.Derived
	Seq     deform.Col[int64]  `db:"seq"`
	Name    deform.Col[string] `db:"name"`
	Unique  deform.Col[bool]   `db:"unique"`
	Origin  deform.Col[string] `db:"origin"` // c CREATE INDEX, u UNIQUE, pk PRIMARY KEY
	Partial deform.Col[bool]   `db:"partial"`
}

// PragmaIndexList writes pragma_index_list(table) AS name.
func PragmaIndexList(name string, table deform.Node) IndexListRel {
	return deform.FuncTable(name, IndexListRel{}, db.Call("pragma_index_list", table))
}

// ForeignKeyListRel is the shape of pragma_foreign_key_list.
type ForeignKeyListRel struct {
	deform.Derived
	ID       deform.Col[int64]      `db:"id"`
	Seq      deform.Col[int64]      `db:"seq"`
	Table    deform.Col[string]     `db:"table"`
	From     deform.Col[string]     `db:"from"`
	To       deform.NullCol[string] `db:"to"`
	OnUpdate deform.Col[string]     `db:"on_update"`
	OnDelete deform.Col[string]     `db:"on_delete"`
	Match    deform.Col[string]     `db:"match"`
}

// PragmaForeignKeyList writes pragma_foreign_key_list(table) AS name.
func PragmaForeignKeyList(name string, table deform.Node) ForeignKeyListRel {
	return deform.FuncTable(name, ForeignKeyListRel{}, db.Call("pragma_foreign_key_list", table))
}

// IndexedBy writes INDEXED BY i after one reference of a table; the statement fails when the index cannot be used.
func IndexedBy[S deform.Source](s S, i deform.IndexRef) S {
	return deform.IRModifySource(s, ir.SealModifier(db.Modifier("INDEXED BY", ir.OpenObject(i.IRIndexRef()))))
}

// NotIndexed writes NOT INDEXED after one reference of a table.
func NotIndexed[S deform.Source](s S) S {
	return deform.IRModifySource(s, ir.SealModifier(db.Modifier("NOT INDEXED")))
}

func or(action string) deform.WriteClause { return ir.WriteClause(db.Clause("OR " + action)) }

// OrIgnore writes INSERT OR IGNORE: a row that breaks a constraint is skipped.
func OrIgnore() deform.WriteClause { return or("IGNORE") }

// OrReplace writes INSERT OR REPLACE: a row with the same unique key is deleted first.
func OrReplace() deform.WriteClause { return or("REPLACE") }

// OrAbort writes OR ABORT, the default: the statement is undone, the transaction goes on.
func OrAbort() deform.WriteClause { return or("ABORT") }

// OrFail writes OR FAIL: the statement stops but keeps the rows already changed.
func OrFail() deform.WriteClause { return or("FAIL") }

// OrRollback writes OR ROLLBACK: a broken UNIQUE, NOT NULL or CHECK constraint ends the whole transaction, a broken
// foreign key does not. The error is the same either way, so deform asks SQLite with one BEGIN, as after every failed
// statement except the codes 5 and 517; when the transaction is gone, later statements are not sent and report ErrTxLost.
func OrRollback() deform.WriteClause { return or("ROLLBACK") }

// Pragma writes PRAGMA name = value; name may be schema.name. Most settings stay on the connection, so a pooled
// connection is refused; user_version and application_id belong to the file and follow the transaction. Exec drops
// the row in which the server answers. journal_mode tells there which mode it kept, without an error; to see it, read
// the row: db.Raw(fn, "PRAGMA journal_mode = WAL").
func Pragma(name string, value any) deform.Statement {
	return db.Stmt("PRAGMA", db.Clause("PRAGMA", db.Name(strings.Split(name, ".")...), ir.Literal(value)))
}

// Attach writes ATTACH DATABASE path AS schema, on this connection only.
func Attach(path, schema string) deform.Statement {
	return db.Stmt("ATTACH DATABASE", db.Clause("ATTACH DATABASE", ir.Literal(path), db.Keyword("AS"), db.Name(schema)))
}

// Detach writes DETACH DATABASE schema.
func Detach(schema string) deform.Statement {
	return db.Stmt("DETACH DATABASE", db.Clause("DETACH DATABASE", db.Name(schema)))
}

// Vacuum writes VACUUM, or VACUUM schema. It cannot run in a transaction.
func Vacuum(schema ...string) deform.Statement {
	s := db.Stmt("VACUUM")
	for _, name := range schema {
		s = s.With(db.Clause("", db.Name(name)))
	}
	return s
}

// VacuumInto writes VACUUM INTO path: a compact copy of the database in a new file.
func VacuumInto(path string) deform.Statement {
	return db.Stmt("VACUUM INTO", db.Clause("INTO", ir.Literal(path)))
}

// Analyze writes ANALYZE t. SQLite takes one table a statement; for the whole database write
// deform.RawStmt("ANALYZE").
func Analyze(t deform.Table) deform.Statement { return db.Stmt("ANALYZE", db.Clause("", t)) }

// ExplainQueryPlan writes EXPLAIN QUERY PLAN q: db.All(ctx, lite.ExplainQueryPlan(q)) gives the detail text of every
// step. The place of a step in the tree is in the columns id and parent, which db.Raw reads. ToSQL reports ErrShape for
// any statement but a query or a write: EXPLAIN QUERY PLAN PRAGMA really changes the setting. The plan of a write writes
// nothing, so a read-only transaction takes it.
func ExplainQueryPlan(q deform.Statement) deform.RowsOf[string] {
	return deform.IRRowsFromStmt(db.Stmt("EXPLAIN QUERY PLAN", db.Clause("STATEMENT", q)), func(r *deform.Row) string {
		return r.Get(deform.Field[string]("detail"))
	})
}

// WithImmediate writes BEGIN IMMEDIATE: the write lock is taken at once.
func WithImmediate() deform.TxOption {
	return func(o *deform.TxOptions) { o.IRPhrase(ir.SealClause(db.Clause("IMMEDIATE"))) }
}

// Strict writes STRICT: a value of the wrong type is an error.
func Strict() deform.TableOption { return ir.TableOption(db.Clause("STRICT")) }

// WithoutRowID writes WITHOUT ROWID.
func WithoutRowID() deform.TableOption { return ir.TableOption(db.Clause("WITHOUT ROWID")) }

// ColumnCollate writes COLLATE name in a column definition: BINARY, NOCASE or RTRIM.
func ColumnCollate(name string) deform.ColumnOption {
	return ir.ColumnOption(db.Clause("COLLATE", db.Name(name)))
}

func raise(action string, message ...any) deform.Statement {
	return db.Stmt("SELECT RAISE", db.Clause("RAISE "+action, build.Literals(message)))
}

// RaiseAbort writes SELECT RAISE(ABORT, message) in the body of a trigger.
func RaiseAbort(message string) deform.Statement { return raise("ABORT", message) }

// RaiseFail writes SELECT RAISE(FAIL, message). The rows that the statement wrote before this one stay written;
// RaiseAbort takes them back.
func RaiseFail(message string) deform.Statement { return raise("FAIL", message) }

// RaiseRollback writes SELECT RAISE(ROLLBACK, message), which ends the whole transaction. The error is that of
// RaiseAbort; deform tells them apart as described at OrRollback.
func RaiseRollback(message string) deform.Statement { return raise("ROLLBACK", message) }

// RaiseIgnore writes SELECT RAISE(IGNORE): the row is skipped without an error.
func RaiseIgnore() deform.Statement { return raise("IGNORE") }
