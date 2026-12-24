// Package pg holds what only PostgreSQL has: its functions, operators, value types, statements,
// clauses and options. Everything here carries the PostgreSQL mark, so ToSQL on another database
// returns deform.ErrUnsupportedByDialect.
//
// A statement is a value: db.Exec(ctx, pg.Vacuum(Users)). A clause goes into Ext, an option into
// TableDef.Add, TableDef.Column or IndexSpec.Add.
package pg

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
	"github.com/ecospec/go-deform/internal/sqltext"
)

const db = build.DB(ir.PostgreSQL)

// Call writes name(args) for any function; name may be schema.name and is checked as an identifier. The name chooses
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

// Op writes a op b for any operator, such as <-> or @@; deform.Cond makes a condition of an Op[bool].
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
	n.SetDBs(ir.PostgreSQL)
	return n
}

// SystemCol names a system column of t: ctid, xmax, tableoid.
func SystemCol[T any](t deform.Source, name string) deform.Col[T] {
	n := ir.NewNode(ir.OpColumn, ir.NullNever)
	n.SetDBs(ir.PostgreSQL)
	n.SetRel(ir.OpenRel(t.IRRel()))
	n.SetName(name)
	return deform.Col[T]{ScalarExpr: deform.ExprFromNode[T](n)}
}

// RegClass writes 'schema.table'::regclass, for comparing with the oid columns of the catalog.
func RegClass(t deform.Table) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](build.Never(db.Syntax("CAST", t, db.Keyword("AS regclass"))))
}

// CurrentSetting writes current_setting(name, missingOK), NULL when the setting does not exist.
func CurrentSetting(name string, missingOK bool) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("current_setting", name, missingOK)))
}

// SetConfig writes set_config(name, value, true): the setting lasts until the transaction ends.
func SetConfig(name, value string) deform.ScalarExpr[string] {
	n := db.Call("set_config", name, value, ir.Literal(true))
	n.SetPlace(ir.InTx | ir.InConnTx)
	return deform.ExprFromNode[string](n)
}

// SetConfigSession writes set_config(name, value, false): the setting stays on the connection, so a
// pooled connection is refused.
func SetConfigSession(name, value string) deform.ScalarExpr[string] {
	n := db.Call("set_config", name, value, ir.Literal(false))
	n.SetPlace(ir.InConn | ir.InConnTx)
	return deform.ExprFromNode[string](n)
}

// Void is the result of a function that returns void.
type Void struct{}

// Scan implements sql.Scanner and reads nothing.
func (v *Void) Scan(any) error { return nil }

func lockKey(key string) *ir.Node { return db.Call("hashtextextended", key, ir.Literal(0)) }

func onConn(n *ir.Node) *ir.Node {
	n.SetPlace(ir.InConn | ir.InConnTx)
	return n
}

// AdvisoryLock writes pg_advisory_lock(hashtextextended(key, 0)); it belongs to the connection.
func AdvisoryLock(key string) deform.ScalarExpr[Void] {
	return deform.ExprFromNode[Void](onConn(db.Call("pg_advisory_lock", lockKey(key))))
}

// AdvisoryLockInt64 writes pg_advisory_lock(key).
func AdvisoryLockInt64(key int64) deform.ScalarExpr[Void] {
	return deform.ExprFromNode[Void](onConn(db.Call("pg_advisory_lock", key)))
}

// TryAdvisoryLock writes pg_try_advisory_lock(hashtextextended(key, 0)) and does not wait.
func TryAdvisoryLock(key string) deform.ScalarExpr[bool] {
	return deform.ExprFromNode[bool](onConn(db.Call("pg_try_advisory_lock", lockKey(key))))
}

// TryAdvisoryLockInt64 writes pg_try_advisory_lock(key) and does not wait.
func TryAdvisoryLockInt64(key int64) deform.ScalarExpr[bool] {
	return deform.ExprFromNode[bool](onConn(db.Call("pg_try_advisory_lock", key)))
}

// AdvisoryUnlock writes pg_advisory_unlock(hashtextextended(key, 0)); false means the lock was not held.
func AdvisoryUnlock(key string) deform.ScalarExpr[bool] {
	return deform.ExprFromNode[bool](onConn(db.Call("pg_advisory_unlock", lockKey(key))))
}

// AdvisoryUnlockInt64 writes pg_advisory_unlock(key).
func AdvisoryUnlockInt64(key int64) deform.ScalarExpr[bool] {
	return deform.ExprFromNode[bool](onConn(db.Call("pg_advisory_unlock", key)))
}
