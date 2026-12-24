package pg

import (
	"slices"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
	"github.com/ecospec/go-deform/internal/sqltext"
)

// VacuumStmt is VACUUM.
type VacuumStmt struct{ s *ir.Stmt }

// Vacuum writes VACUUM ts; without tables it takes the whole database. It cannot run in a transaction.
func Vacuum(ts ...deform.Table) *VacuumStmt {
	return &VacuumStmt{db.Stmt("VACUUM", db.Tables("", build.Relations(ts)))}
}

// IRStmt is the bridge to the internal statement.
func (s *VacuumStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes VacuumStmt satisfy deform.TriggerBody via Statement.
func (s *VacuumStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *VacuumStmt) with(phrase string) *VacuumStmt { return &VacuumStmt{s.s.With(db.Clause(phrase))} }

// Full writes FULL.
func (s *VacuumStmt) Full() *VacuumStmt { return s.with("FULL") }

// Freeze writes FREEZE.
func (s *VacuumStmt) Freeze() *VacuumStmt { return s.with("FREEZE") }

// Analyze writes ANALYZE.
func (s *VacuumStmt) Analyze() *VacuumStmt { return s.with("ANALYZE") }

// Analyze writes ANALYZE ts; without tables it takes the whole database.
func Analyze(ts ...deform.Table) deform.Statement {
	return db.Stmt("ANALYZE", db.Tables("", build.Relations(ts)))
}

// ReindexStmt is REINDEX TABLE.
type ReindexStmt struct{ s *ir.Stmt }

// Reindex writes REINDEX TABLE t.
func Reindex(t deform.Table) *ReindexStmt {
	return &ReindexStmt{db.Stmt("REINDEX TABLE", db.Clause("TABLE", t))}
}

// IRStmt is the bridge to the internal statement.
func (s *ReindexStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes ReindexStmt satisfy deform.TriggerBody via Statement.
func (s *ReindexStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// Concurrently writes CONCURRENTLY; the statement then cannot run in a transaction.
func (s *ReindexStmt) Concurrently() *ReindexStmt {
	return &ReindexStmt{s.s.With(db.Clause("CONCURRENTLY"))}
}

// Checkpoint writes CHECKPOINT.
func Checkpoint() deform.Statement { return db.Stmt("CHECKPOINT") }

// CopyFrom writes COPY table (columns) FROM STDIN and streams the rows as text; the executor must be a
// deform.BulkLoader. The text holds values only: SetDefault and SetOrDefault are ErrUnsupportedByDialect, whatever the
// values, and SetExpr is ErrShape. ToSQL sees the first row of ValuesSeq; Exec calls defer stop() on the iterator, and
// callers that invoke ToSQL without Exec must call RowSet.Close. A later row that breaks a rule ends the COPY, and no
// row stays.
func CopyFrom(rs deform.AnyRowSet) deform.Statement {
	rows := db.Keyword("FROM STDIN")
	rows.SetVal(ir.OpenRowSet(rs.IRRowSet()))
	c := db.Clause("COPY", rows)
	c.Rels = []*ir.Rel{ir.OpenRowSet(rs.IRRowSet()).Shape}
	return db.Stmt("COPY FROM", c)
}

// UnnestRows writes the rows as one array per column, so the number of parameters is the number of columns. The element
// type of an array is the declared type of the column without its length, as for a named Values.
func UnnestRows[S deform.Source](rs *deform.RowSet[S]) *deform.RowSet[S] {
	return rs.IRSpread(ir.SpreadUnnest)
}

// ReturningAliases writes RETURNING WITH (OLD AS old, NEW AS new) (PostgreSQL 18).
func ReturningAliases(old, new string) deform.WriteClause {
	c := db.Clause("RETURNING WITH", db.Name(old), db.Name(new))
	c.Since = 18
	return ir.WriteClause(c)
}

func setting(phrase, name string, value any) deform.Statement {
	c := db.Clause(phrase, db.Name(name), db.Keyword("TO"))
	if list, ok := value.([]string); ok { // one literal per item: 'a, b' would be one name
		c.Nodes = append(c.Nodes, build.Fixed(list)...)
	} else {
		c.Nodes = append(c.Nodes, ir.Literal(value))
	}
	return db.Stmt(phrase, c)
}

// SetLocal writes SET LOCAL name TO value; it needs a transaction and ends with it. A list setting such as
// search_path takes a []string. For search_path, temp_tablespaces, session_preload_libraries and
// local_preload_libraries one string with a comma is ErrLiteral: the server would read it as one name.
func SetLocal(name string, value any) deform.Statement { return setting("SET LOCAL", name, value) }

// SetSession writes SET SESSION name TO value; it stays on the connection, so a pooled connection is refused. Lists are
// as in SetLocal.
func SetSession(name string, value any) deform.Statement { return setting("SET SESSION", name, value) }

// Reset writes RESET name.
func Reset(name string) deform.Statement { return db.Stmt("RESET", db.Clause("RESET", db.Name(name))) }

// LockTableStmt is LOCK TABLE.
type LockTableStmt struct{ s *ir.Stmt }

// LockTable writes LOCK TABLE ts IN mode MODE. mode is one of the eight modes of the server, such as
// "SHARE ROW EXCLUSIVE"; ToSQL refuses anything else. It needs a transaction.
func LockTable(mode string, ts ...deform.Table) *LockTableStmt {
	return &LockTableStmt{db.Stmt("LOCK TABLE", db.Tables("TABLE", build.Relations(ts)), db.Clause("IN", db.Keyword(mode), db.Keyword("MODE")))}
}

// IRStmt is the bridge to the internal statement.
func (s *LockTableStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes LockTableStmt satisfy deform.TriggerBody via Statement.
func (s *LockTableStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// NoWait writes NOWAIT.
func (s *LockTableStmt) NoWait() *LockTableStmt {
	return &LockTableStmt{s.s.With(db.Clause("NOWAIT"))}
}

// SetConstraints writes SET CONSTRAINTS cs DEFERRED or IMMEDIATE; without constraints it writes ALL.
func SetConstraints(deferred bool, cs ...deform.ConstraintRef) deform.Statement {
	when := "IMMEDIATE"
	if deferred {
		when = "DEFERRED"
	}
	c := db.Clause("SET CONSTRAINTS")
	for _, r := range cs {
		c.Objs = append(c.Objs, ir.OpenObject(r.IRConstraintRef()))
	}
	return db.Stmt("SET CONSTRAINTS", c, db.Clause(when))
}

// Notify writes NOTIFY channel, payload; listeners get it after COMMIT.
func Notify(channel, payload string) deform.Statement {
	return db.Stmt("NOTIFY", db.Clause("NOTIFY", db.Name(channel), ir.Literal(payload)))
}

// Listen writes LISTEN channel; it belongs to the connection. pgxdeform.Listen receives the messages.
func Listen(channel string) deform.Statement {
	return db.Stmt("LISTEN", db.Clause("LISTEN", db.Name(channel)))
}

// Unlisten writes UNLISTEN channel.
func Unlisten(channel string) deform.Statement {
	return db.Stmt("UNLISTEN", db.Clause("UNLISTEN", db.Name(channel)))
}

// WithDeferrable writes SET TRANSACTION DEFERRABLE after BEGIN. PostgreSQL ignores it unless the
// transaction is SERIALIZABLE and READ ONLY, so without both options WithinTx returns an error.
func WithDeferrable() deform.TxOption {
	return func(o *deform.TxOptions) {
		o.IRThen(ir.SealStmt(db.Stmt("SET TRANSACTION", db.Clause("SET TRANSACTION", db.Keyword("DEFERRABLE")))))
	}
}

// WithSnapshot writes SET TRANSACTION SNAPSHOT id after BEGIN: the transaction sees what the one that
// called pg_export_snapshot() sees. It needs REPEATABLE READ or SERIALIZABLE.
func WithSnapshot(id string) deform.TxOption {
	return func(o *deform.TxOptions) {
		o.IRThen(ir.SealStmt(db.Stmt("SET TRANSACTION", db.Clause("SET TRANSACTION SNAPSHOT", ir.Literal(id)))))
	}
}

// TriggerFunc is a trigger function: db.CreateFunction creates it, ExecuteFunction calls it.
type TriggerFunc struct{ o *ir.Object }

// NewTriggerFunc declares a trigger function; db.CreateFunction writes
// CREATE FUNCTION name() RETURNS trigger LANGUAGE plpgsql AS body. In body, ? takes statements,
// columns and values, written as literals.
func NewTriggerFunc(name string, body sqltext.Constant_orUseUnsafeSQL, args ...any) *TriggerFunc {
	return triggerFunc(name, db.Clause("RETURNS trigger LANGUAGE plpgsql AS", raw(body, args)))
}

// Add adds properties of the function, such as pg.Clause("SECURITY DEFINER").
func (f *TriggerFunc) Add(opts ...deform.TableOption) *TriggerFunc {
	cs := slices.Clip(f.o.Own.Clauses)
	for _, opt := range opts {
		cs = append(cs, ir.OpenClause(opt.IRTableOption()))
	}
	return triggerFunc(f.o.Name, cs...)
}

func triggerFunc(name string, cs ...ir.Clause) *TriggerFunc {
	return &TriggerFunc{&ir.Object{Kind: ir.ObjectFunction, Name: name, Own: &ir.Def{DBs: ir.PostgreSQL, Clauses: cs}}}
}

// IRFunctionDef is the bridge to the internal object.
func (f *TriggerFunc) IRFunctionDef() ir.OpaqueObject {
	if f == nil {
		return ir.SealObject(nil)
	}
	return ir.SealObject(f.o)
}

// IRGrantObject lets the function stand in GRANT EXECUTE ON.
func (f *TriggerFunc) IRGrantObject() ir.OpaqueObject {
	if f == nil {
		return ir.SealObject(nil)
	}
	return ir.SealObject(f.o)
}

// ExecuteFunction writes EXECUTE FUNCTION f(), the body of a trigger.
func ExecuteFunction(f *TriggerFunc) deform.Statement {
	if f == nil { // NewTable runs DefineTable once before every package variable is set; see 5.3
		return db.Stmt("EXECUTE FUNCTION")
	}
	return db.Stmt("EXECUTE FUNCTION", db.Clause("EXECUTE FUNCTION", f.o))
}
