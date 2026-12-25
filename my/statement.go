package my

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ir"
)

// ReplaceInto writes REPLACE INTO t: a row with the same unique key is deleted first.
func ReplaceInto(t deform.Target) *deform.InsertQuery {
	return deform.Insert(t).Ext(ir.WriteClause(db.Clause("REPLACE")))
}

// SetSession writes SET SESSION name = value; it stays on the connection, so a pooled connection is refused.
// autocommit and completion_type are refused everywhere with ErrWrongPlace, here and in ResetSession: they begin
// transactions that deform does not see and would never commit.
func SetSession(name string, value any) deform.Statement {
	return db.Stmt("SET SESSION", db.Clause("SET SESSION", db.Name(name), ir.Literal(value)))
}

// ResetSession writes SET SESSION name = DEFAULT, which is the global value.
func ResetSession(name string) deform.Statement {
	return db.Stmt("SET SESSION", db.Clause("SET SESSION", db.Name(name), db.Keyword("DEFAULT")))
}

// WithConsistentSnapshot writes START TRANSACTION WITH CONSISTENT SNAPSHOT. MySQL ignores it below any level
// but REPEATABLE READ, so without WithIsolation(sql.LevelRepeatableRead) WithinTx returns an error.
func WithConsistentSnapshot() deform.TxOption {
	return func(o *deform.TxOptions) { o.IRPhrase(ir.SealClause(db.Clause("WITH CONSISTENT SNAPSHOT"))) }
}

func tableRows[T any](form string, t deform.Source, fn func(*deform.Row) T) deform.RowsOf[T] {
	return deform.IRRowsFromStmt(db.Stmt(form, db.Clause(form, t)), fn)
}

// ShowColumns writes SHOW FULL COLUMNS FROM t; read its columns with deform.Field and deform.NullField. db.All runs
// it, like the four functions below.
func ShowColumns[T any](t deform.Source, fn func(*deform.Row) T) deform.RowsOf[T] {
	return tableRows("SHOW FULL COLUMNS FROM", t, fn)
}

// ShowIndex writes SHOW INDEX FROM t.
func ShowIndex[T any](t deform.Source, fn func(*deform.Row) T) deform.RowsOf[T] {
	return tableRows("SHOW INDEX FROM", t, fn)
}

// AnalyzeTable writes ANALYZE TABLE t; the server reports its outcome as rows.
func AnalyzeTable[T any](t deform.Table, fn func(*deform.Row) T) deform.RowsOf[T] {
	return tableRows("ANALYZE TABLE", t, fn)
}

// CheckTable writes CHECK TABLE t; the server reports its outcome as rows.
func CheckTable[T any](t deform.Table, fn func(*deform.Row) T) deform.RowsOf[T] {
	return tableRows("CHECK TABLE", t, fn)
}

// OptimizeTable writes OPTIMIZE TABLE t; the server reports its outcome as rows.
func OptimizeTable[T any](t deform.Table, fn func(*deform.Row) T) deform.RowsOf[T] {
	return tableRows("OPTIMIZE TABLE", t, fn)
}

// Kill writes KILL id, which closes a connection.
func Kill(id int64) deform.Statement { return db.Stmt("KILL", db.Clause("KILL", ir.Literal(id))) }

// KillQuery writes KILL QUERY id, which cancels the running statement on connection id without closing the connection.
func KillQuery(id int64) deform.Statement {
	return db.Stmt("KILL", db.Clause("QUERY", ir.Literal(id)))
}

// IfThen writes IF c THEN ... END IF in the body of a trigger. The function is If.
func IfThen(c deform.BoolExpr, then ...deform.TriggerBody) deform.Statement {
	args := []any{c}
	for _, s := range then {
		args = append(args, s.IRTriggerStmt())
	}
	return db.Stmt("IF THEN", db.Clause("IF", args...))
}

// Signal writes SIGNAL SQLSTATE sqlstate SET MESSAGE_TEXT = message.
func Signal(sqlstate, message string) deform.Statement {
	return db.Stmt("SIGNAL", db.Clause("SIGNAL SQLSTATE", ir.Literal(sqlstate), ir.Literal(message)))
}

// TriggerStmt is a statement valid only inside a trigger body (TriggerSpec.Do or my.IfThen).
// It does not implement deform.Statement, so db.Exec refuses it at compile time.
type TriggerStmt struct{ s *ir.Stmt }

// IRTriggerStmt is the bridge to the internal statement for trigger bodies.
func (t TriggerStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(t.s) }

// SetNew writes SET NEW.c = e in a BEFORE INSERT or BEFORE UPDATE trigger.
// e remains deform.Expr[T] so NullCol[T] is accepted; passing a nullable expression to a NOT NULL column
// reports ErrMayBeNull in ToSQL (use fn.Coalesce). BEFORE DELETE, generated columns and foreign-table
// columns are refused in ToSQL.
func SetNew[T any](c deform.WritableCol[T], e deform.Expr[T]) TriggerStmt {
	return TriggerStmt{db.Stmt("SET NEW", db.Clause("SET NEW", ir.Assign{Col: ir.NodeOf(c), Src: ir.NodeOf(e), How: ir.HowExpr}))}
}

// CreateRole writes CREATE ROLE name.
func CreateRole(name string) *deform.CreateStmt {
	return deform.IRCreateFromStmt(db.Stmt("CREATE ROLE", db.Clause("ROLE", db.Name(name))))
}

// DropRole writes DROP ROLE name.
func DropRole(name string) *deform.DropStmt {
	return deform.IRDropFromStmt(db.Stmt("DROP ROLE", db.Clause("ROLE", db.Name(name))))
}

// Account names 'user'@'host', for GRANT ... TO and the user statements; host % is any host.
func Account(user, host string) deform.Role { return deform.Role(user + "\x00" + host) }

func account(a deform.Role) *ir.Node {
	for i := range len(a) {
		if a[i] == 0 {
			return db.Name(string(a[:i]), string(a[i+1:]))
		}
	}
	return db.Name(string(a))
}

// UserStmt is CREATE USER or ALTER USER.
type UserStmt struct{ s *ir.Stmt }

// CreateUser writes CREATE USER a.
func CreateUser(a deform.Role) *UserStmt {
	return &UserStmt{db.Stmt("CREATE USER", db.Clause("USER", account(a)))}
}

// AlterUser writes ALTER USER a.
func AlterUser(a deform.Role) *UserStmt {
	return &UserStmt{db.Stmt("ALTER USER", db.Clause("USER", account(a)))}
}

// DropUser writes DROP USER a.
func DropUser(a deform.Role) *deform.DropStmt {
	return deform.IRDropFromStmt(db.Stmt("DROP USER", db.Clause("USER", account(a))))
}

// IRStmt is the bridge to the internal statement.
func (s *UserStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes UserStmt satisfy deform.TriggerBody via Statement.
func (s *UserStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *UserStmt) with(phrase string, args ...any) *UserStmt {
	return &UserStmt{s.s.With(db.Clause(phrase, args...))}
}

// IfNotExists writes IF NOT EXISTS (CREATE USER only).
func (s *UserStmt) IfNotExists() *UserStmt { return s.with("IF NOT EXISTS") }

// Password writes IDENTIFIED BY p as a literal; logs and hooks never show it.
func (s *UserStmt) Password(p deform.SecretValue) *UserStmt { return s.with("IDENTIFIED BY", p) }

// AccountLock writes ACCOUNT LOCK.
func (s *UserStmt) AccountLock() *UserStmt { return s.with("ACCOUNT LOCK") }

// AccountUnlock writes ACCOUNT UNLOCK.
func (s *UserStmt) AccountUnlock() *UserStmt { return s.with("ACCOUNT UNLOCK") }

type grantObject struct{ o *ir.Object }

func (g grantObject) IRGrantObject() ir.OpaqueObject { return ir.SealObject(g.o) }

// AllTables writes database.* in GRANT ... ON, with a backslash before every _ and % of the name, because GRANT reads
// them as wildcards.
func AllTables(database string) deform.GrantObject {
	escaped := make([]byte, 0, len(database))
	for i := range len(database) {
		if database[i] == '_' || database[i] == '%' {
			escaped = append(escaped, '\\')
		}
		escaped = append(escaped, database[i])
	}
	return grantObject{&ir.Object{Kind: ir.ObjectSchema, Name: string(escaped)}}
}
