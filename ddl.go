package deform

import (
	"context"
	"strconv"

	"github.com/ecospec/go-deform/internal/ir"
)

func (c *Client) ddl(form ir.FormID, cs ...ir.Clause) *ir.Stmt {
	return c.bound(ir.NewStmt(form).With(cs...))
}

// CreateTable writes CREATE TABLE from the model. What the model declares and this statement does not write is
// listed in one warning of the logger: indexes, unique indexes, triggers, policies, pg.ForceRowLevelSecurity, comments.
func (c *Client) CreateTable(t Table) *CreateTableStmt {
	return &CreateTableStmt{c.ddl("CREATE TABLE", relClause("TABLE", t))}
}

// CreateTableAs writes CREATE TABLE t AS SELECT ....
func (c *Client) CreateTableAs(t Table, q AnyQuery) *CreateTableStmt {
	return &CreateTableStmt{c.ddl("CREATE TABLE AS", relClause("TABLE", t), ir.Clause{Phrase: "AS", DBs: ir.AllDatabases, Stmts: []*ir.Stmt{ir.OpenStmt(q.IRStmt())}})}
}

// CreateTableStmt is CREATE TABLE.
type CreateTableStmt struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (s *CreateTableStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes CreateTableStmt satisfy TriggerBody via Statement.
func (s *CreateTableStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *CreateTableStmt) with(cs ...ir.Clause) *CreateTableStmt {
	return &CreateTableStmt{s.s.With(cs...)}
}

// IfNotExists writes IF NOT EXISTS.
func (s *CreateTableStmt) IfNotExists() *CreateTableStmt { return s.with(ir.Phrase("IF NOT EXISTS")) }

// WithIndexes writes the indexes of the model inside CREATE TABLE (MySQL).
func (s *CreateTableStmt) WithIndexes() *CreateTableStmt { return s.with(ir.Phrase("WITH INDEXES")) }

// OmitForeignKeys leaves out the foreign keys, to be added later with AddConstraint.
func (s *CreateTableStmt) OmitForeignKeys() *CreateTableStmt {
	return s.with(ir.Phrase("OMIT FOREIGN KEYS"))
}

// Ext writes clauses only one database has.
func (s *CreateTableStmt) Ext(cs ...DDLClause) *CreateTableStmt { return s.with(ddlClauses(cs)...) }

// ToSQL returns the SQL text; only CREATE TABLE ... AS has arguments, those of its query.
func (s *CreateTableStmt) ToSQL() (string, []any, error) { return stmtToSQL(s.s) }

// Exec runs the statement.
func (s *CreateTableStmt) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, s.s) }

// CreateIndex writes CREATE INDEX.
func (c *Client) CreateIndex(i IndexDef) *CreateIndexStmt {
	return &CreateIndexStmt{c.ddl("CREATE INDEX", objClause("INDEX", ir.OpenObject(i.IRIndexDef())))}
}

// CreateIndexStmt is CREATE INDEX.
type CreateIndexStmt struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (s *CreateIndexStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes CreateIndexStmt satisfy TriggerBody via Statement.
func (s *CreateIndexStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *CreateIndexStmt) with(cs ...ir.Clause) *CreateIndexStmt {
	return &CreateIndexStmt{s.s.With(cs...)}
}

// IfNotExists writes IF NOT EXISTS.
func (s *CreateIndexStmt) IfNotExists() *CreateIndexStmt { return s.with(ir.Phrase("IF NOT EXISTS")) }

// Concurrently writes CONCURRENTLY (PostgreSQL).
func (s *CreateIndexStmt) Concurrently() *CreateIndexStmt { return s.with(ir.Phrase("CONCURRENTLY")) }

// Ext writes clauses only one database has.
func (s *CreateIndexStmt) Ext(cs ...DDLClause) *CreateIndexStmt { return s.with(ddlClauses(cs)...) }

// ToSQL returns the SQL text; DDL never has arguments.
func (s *CreateIndexStmt) ToSQL() (string, []any, error) { return stmtToSQL(s.s) }

// Exec runs the statement.
func (s *CreateIndexStmt) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, s.s) }

// CreateView writes CREATE VIEW v AS with the query of DefineView.
func (c *Client) CreateView(v ViewRef) *CreateViewStmt {
	return &CreateViewStmt{c.ddl("CREATE VIEW", objClause("VIEW", ir.OpenObject(v.IRViewRef())))}
}

// CreateViewStmt is CREATE VIEW.
type CreateViewStmt struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (s *CreateViewStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes CreateViewStmt satisfy TriggerBody via Statement.
func (s *CreateViewStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *CreateViewStmt) with(cs ...ir.Clause) *CreateViewStmt {
	return &CreateViewStmt{s.s.With(cs...)}
}

// OrReplace writes OR REPLACE.
func (s *CreateViewStmt) OrReplace() *CreateViewStmt { return s.with(ir.Phrase("OR REPLACE")) }

// IfNotExists writes IF NOT EXISTS.
func (s *CreateViewStmt) IfNotExists() *CreateViewStmt { return s.with(ir.Phrase("IF NOT EXISTS")) }

// Ext writes clauses only one database has.
func (s *CreateViewStmt) Ext(cs ...DDLClause) *CreateViewStmt { return s.with(ddlClauses(cs)...) }

// ToSQL returns the SQL text; DDL never has arguments.
func (s *CreateViewStmt) ToSQL() (string, []any, error) { return stmtToSQL(s.s) }

// Exec runs the statement.
func (s *CreateViewStmt) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, s.s) }

// CreateTrigger writes CREATE TRIGGER.
func (c *Client) CreateTrigger(t Trigger) *CreateStmt {
	return &CreateStmt{c.ddl("CREATE TRIGGER", objClause("TRIGGER", t.o))}
}

// CreateSchema writes CREATE SCHEMA name.
func (c *Client) CreateSchema(name string) *CreateStmt {
	return &CreateStmt{c.ddl("CREATE SCHEMA", nameClause("SCHEMA", name))}
}

// CreateDatabase writes CREATE DATABASE name.
func (c *Client) CreateDatabase(name string) *CreateStmt {
	return &CreateStmt{c.ddl("CREATE DATABASE", nameClause("DATABASE", name))}
}

// CreateStmt is any other CREATE statement.
type CreateStmt struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (s *CreateStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes CreateStmt satisfy TriggerBody via Statement.
func (s *CreateStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *CreateStmt) with(cs ...ir.Clause) *CreateStmt { return &CreateStmt{s.s.With(cs...)} }

// IfNotExists writes IF NOT EXISTS.
func (s *CreateStmt) IfNotExists() *CreateStmt { return s.with(ir.Phrase("IF NOT EXISTS")) }

// OrReplace writes OR REPLACE.
func (s *CreateStmt) OrReplace() *CreateStmt { return s.with(ir.Phrase("OR REPLACE")) }

// Ext writes clauses only one database has.
func (s *CreateStmt) Ext(cs ...DDLClause) *CreateStmt { return s.with(ddlClauses(cs)...) }

// ToSQL returns the SQL text; DDL never has arguments.
func (s *CreateStmt) ToSQL() (string, []any, error) { return stmtToSQL(s.s) }

// Exec runs the statement.
func (s *CreateStmt) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, s.s) }

// DropIndex writes DROP INDEX i, with ON table on MySQL.
func (c *Client) DropIndex(i IndexRef) *DropIndexStmt {
	return &DropIndexStmt{c.ddl("DROP INDEX", objClause("INDEX", ir.OpenObject(i.IRIndexRef())))}
}

// DropIndexStmt is DROP INDEX.
type DropIndexStmt struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (s *DropIndexStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes DropIndexStmt satisfy TriggerBody via Statement.
func (s *DropIndexStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *DropIndexStmt) with(cs ...ir.Clause) *DropIndexStmt { return &DropIndexStmt{s.s.With(cs...)} }

// IfExists writes IF EXISTS.
func (s *DropIndexStmt) IfExists() *DropIndexStmt { return s.with(ir.Phrase("IF EXISTS")) }

// Concurrently writes CONCURRENTLY (PostgreSQL).
func (s *DropIndexStmt) Concurrently() *DropIndexStmt { return s.with(ir.Phrase("CONCURRENTLY")) }

// Cascade writes CASCADE.
func (s *DropIndexStmt) Cascade() *DropIndexStmt { return s.with(ir.Phrase("CASCADE")) }

// Ext writes clauses only one database has.
func (s *DropIndexStmt) Ext(cs ...DDLClause) *DropIndexStmt { return s.with(ddlClauses(cs)...) }

// ToSQL returns the SQL text; DDL never has arguments.
func (s *DropIndexStmt) ToSQL() (string, []any, error) { return stmtToSQL(s.s) }

// Exec runs the statement.
func (s *DropIndexStmt) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, s.s) }

func objects[R any](refs []R, read func(R) ir.OpaqueObject) []*ir.Object {
	out := make([]*ir.Object, len(refs))
	for i, r := range refs {
		out[i] = ir.OpenObject(read(r))
	}
	return out
}

// DropTable writes DROP TABLE for every name given. SQLite with foreign_keys on deletes the rows first, so the
// foreign keys of other tables act: ON DELETE CASCADE deletes their rows without an error.
func (c *Client) DropTable(ts ...TableRef) *DropStmt {
	return &DropStmt{c.ddl("DROP TABLE", objClause("TABLE", objects(ts, TableRef.IRTableRef)...))}
}

// DropView writes DROP VIEW for every name given.
func (c *Client) DropView(vs ...ViewRef) *DropStmt {
	return &DropStmt{c.ddl("DROP VIEW", objClause("VIEW", objects(vs, ViewRef.IRViewRef)...))}
}

// DropTrigger writes DROP TRIGGER t, with ON table on PostgreSQL.
func (c *Client) DropTrigger(t TriggerRef) *DropStmt {
	return &DropStmt{c.ddl("DROP TRIGGER", objClause("TRIGGER", ir.OpenObject(t.IRTriggerRef())))}
}

// DropSchema writes DROP SCHEMA name.
func (c *Client) DropSchema(name string) *DropStmt {
	return &DropStmt{c.ddl("DROP SCHEMA", nameClause("SCHEMA", name))}
}

// DropDatabase writes DROP DATABASE name.
func (c *Client) DropDatabase(name string) *DropStmt {
	return &DropStmt{c.ddl("DROP DATABASE", nameClause("DATABASE", name))}
}

// DropStmt is any other DROP statement.
type DropStmt struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (s *DropStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes DropStmt satisfy TriggerBody via Statement.
func (s *DropStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *DropStmt) with(cs ...ir.Clause) *DropStmt { return &DropStmt{s.s.With(cs...)} }

// IfExists writes IF EXISTS.
func (s *DropStmt) IfExists() *DropStmt { return s.with(ir.Phrase("IF EXISTS")) }

// Cascade writes CASCADE.
func (s *DropStmt) Cascade() *DropStmt { return s.with(ir.Phrase("CASCADE")) }

// Ext writes clauses only one database has.
func (s *DropStmt) Ext(cs ...DDLClause) *DropStmt { return s.with(ddlClauses(cs)...) }

// ToSQL returns the SQL text; DDL never has arguments.
func (s *DropStmt) ToSQL() (string, []any, error) { return stmtToSQL(s.s) }

// Exec runs the statement.
func (s *DropStmt) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, s.s) }

// AlterTable writes ALTER TABLE t; every action below adds to the same statement.
func (c *Client) AlterTable(t Table) *AlterTableStmt {
	return &AlterTableStmt{c.ddl("ALTER TABLE", relClause("TABLE", t))}
}

// AlterTableStmt is ALTER TABLE with one or more actions.
type AlterTableStmt struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (s *AlterTableStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes AlterTableStmt satisfy TriggerBody via Statement.
func (s *AlterTableStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *AlterTableStmt) with(cs ...ir.Clause) *AlterTableStmt {
	return &AlterTableStmt{s.s.With(cs...)}
}

// AddColumn writes ADD COLUMN with the definition in the model. A NOT NULL column without a default is ErrDefinition
// on MySQL, which would fill the existing rows with 0 or an empty string; the others refuse it
// themselves when there are rows.
func (s *AlterTableStmt) AddColumn(c Column) *AlterTableStmt {
	return s.with(nodeClause("ADD COLUMN", c))
}

// Null writes NULL after AddColumn, so existing rows can be filled first.
func (s *AlterTableStmt) Null() *AlterTableStmt { return s.with(ir.Phrase("NULL")) }

// DefaultNull writes DEFAULT NULL after AddColumn, in place of the default in the model.
func (s *AlterTableStmt) DefaultNull() *AlterTableStmt { return s.with(ir.Phrase("DEFAULT NULL")) }

// DropColumn writes DROP COLUMN old. PostgreSQL drops every UNIQUE and CHECK that uses the column; MySQL shrinks
// UNIQUE (a, old) to UNIQUE (a), so drop that constraint in the same statement; SQLite refuses.
func (s *AlterTableStmt) DropColumn(old string) *AlterTableStmt {
	return s.with(nameClause("DROP COLUMN", old))
}

// RenameColumn writes RENAME COLUMN old TO to.
func (s *AlterTableStmt) RenameColumn(old string, to Column) *AlterTableStmt {
	return s.with(nameClause("RENAME COLUMN", old), nodeClause("TO", to))
}

// SetType writes ALTER COLUMN TYPE with the type and the COLLATE in the model.
func (s *AlterTableStmt) SetType(c Column) *AlterTableStmt {
	return s.with(nodeClause("ALTER COLUMN TYPE", c))
}

// Using writes USING e after SetType (PostgreSQL).
func (s *AlterTableStmt) Using(e Node) *AlterTableStmt { return s.with(nodeClause("USING", e)) }

// SetDefault writes SET DEFAULT with the default in the model.
func (s *AlterTableStmt) SetDefault(c Column) *AlterTableStmt {
	return s.with(nodeClause("SET DEFAULT", c))
}

// DropDefault writes DROP DEFAULT.
func (s *AlterTableStmt) DropDefault(c Column) *AlterTableStmt {
	return s.with(nodeClause("DROP DEFAULT", c))
}

// SetNotNull writes SET NOT NULL; the model may still say NullCol, since the database is changed first.
func (s *AlterTableStmt) SetNotNull(c Column) *AlterTableStmt {
	return s.with(nodeClause("SET NOT NULL", c))
}

// DropNotNull writes DROP NOT NULL.
func (s *AlterTableStmt) DropNotNull(c Column) *AlterTableStmt {
	return s.with(nodeClause("DROP NOT NULL", c))
}

// ModifyColumn writes MODIFY COLUMN with the definition in the model (MySQL).
func (s *AlterTableStmt) ModifyColumn(c Column) *AlterTableStmt {
	return s.with(nodeClause("MODIFY COLUMN", c))
}

// AddConstraint writes ADD CONSTRAINT with the definition of each.
func (s *AlterTableStmt) AddConstraint(cs ...ConstraintDef) *AlterTableStmt {
	return s.with(objClause("ADD CONSTRAINT", objects(cs, ConstraintDef.IRConstraintDef)...))
}

// NotValid writes NOT VALID after AddConstraint (PostgreSQL).
func (s *AlterTableStmt) NotValid() *AlterTableStmt { return s.with(ir.Phrase("NOT VALID")) }

// ValidateConstraint writes VALIDATE CONSTRAINT c (PostgreSQL). It takes what AddConstraint takes, so a name that
// is Gone does not compile.
func (s *AlterTableStmt) ValidateConstraint(c ConstraintDef) *AlterTableStmt {
	return s.with(objClause("VALIDATE CONSTRAINT", ir.OpenObject(c.IRConstraintDef())))
}

// DropConstraint writes DROP CONSTRAINT c.
func (s *AlterTableStmt) DropConstraint(c ConstraintRef) *AlterTableStmt {
	return s.with(objClause("DROP CONSTRAINT", ir.OpenObject(c.IRConstraintRef())))
}

// RenameConstraint writes RENAME CONSTRAINT from TO to.
func (s *AlterTableStmt) RenameConstraint(from, to ConstraintRef) *AlterTableStmt {
	return s.with(objClause("RENAME CONSTRAINT", ir.OpenObject(from.IRConstraintRef()), ir.OpenObject(to.IRConstraintRef())))
}

// AddIndex writes ADD INDEX (MySQL).
func (s *AlterTableStmt) AddIndex(i IndexDef) *AlterTableStmt {
	return s.with(objClause("ADD INDEX", ir.OpenObject(i.IRIndexDef())))
}

// DropIndex writes DROP INDEX i (MySQL).
func (s *AlterTableStmt) DropIndex(i IndexRef) *AlterTableStmt {
	return s.with(objClause("DROP INDEX", ir.OpenObject(i.IRIndexRef())))
}

// RenameIndex writes RENAME INDEX from TO to on MySQL, and the statement ALTER INDEX from RENAME TO to on PostgreSQL.
func (s *AlterTableStmt) RenameIndex(from, to IndexRef) *AlterTableStmt {
	return s.with(objClause("RENAME INDEX", ir.OpenObject(from.IRIndexRef()), ir.OpenObject(to.IRIndexRef())))
}

// EnableRowLevelSecurity writes ENABLE ROW LEVEL SECURITY (PostgreSQL).
func (s *AlterTableStmt) EnableRowLevelSecurity() *AlterTableStmt {
	return s.with(ir.Phrase("ENABLE ROW LEVEL SECURITY"))
}

// DisableRowLevelSecurity writes DISABLE ROW LEVEL SECURITY (PostgreSQL).
func (s *AlterTableStmt) DisableRowLevelSecurity() *AlterTableStmt {
	return s.with(ir.Phrase("DISABLE ROW LEVEL SECURITY"))
}

// ForceRowLevelSecurity writes FORCE ROW LEVEL SECURITY (PostgreSQL).
func (s *AlterTableStmt) ForceRowLevelSecurity() *AlterTableStmt {
	return s.with(ir.Phrase("FORCE ROW LEVEL SECURITY"))
}

// NoForceRowLevelSecurity writes NO FORCE ROW LEVEL SECURITY (PostgreSQL).
func (s *AlterTableStmt) NoForceRowLevelSecurity() *AlterTableStmt {
	return s.with(ir.Phrase("NO FORCE ROW LEVEL SECURITY"))
}

// Ext writes clauses only one database has.
func (s *AlterTableStmt) Ext(cs ...DDLClause) *AlterTableStmt { return s.with(ddlClauses(cs)...) }

// ToSQL returns the SQL text; DDL never has arguments.
func (s *AlterTableStmt) ToSQL() (string, []any, error) { return stmtToSQL(s.s) }

// Exec runs the statement.
func (s *AlterTableStmt) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, s.s) }

// RenameTable writes ALTER TABLE from RENAME TO to, or RENAME TABLE on MySQL. Only the name changes: triggers,
// grants, row level security and the next identity value stay with the old table. So do foreign keys of other
// tables, except on SQLite with foreign_keys off and legacy_alter_table on. A view stays with the old table on
// PostgreSQL, reads the new one on MySQL, and on SQLite follows legacy_alter_table.
func (c *Client) RenameTable(from TableRef, to string) *RenameTableStmt {
	return &RenameTableStmt{c.ddl("RENAME TABLE", objClause("RENAME", ir.OpenObject(from.IRTableRef())), nameClause("TO", to))}
}

// RenameView writes ALTER VIEW from RENAME TO to, ALTER MATERIALIZED VIEW from RENAME TO to for a materialized
// view, or RENAME TABLE on MySQL. On PostgreSQL, a Gone target must distinguish view from materialized view
// or ToSQL reports ErrShape / ErrDefinition.
func (c *Client) RenameView(from ViewRef, to string) *RenameViewStmt {
	return &RenameViewStmt{c.ddl("RENAME VIEW", objClause("RENAME", ir.OpenObject(from.IRViewRef())), nameClause("TO", to))}
}

// RenameViewStmt is a statement that renames a single view or materialized view (no And method).
type RenameViewStmt struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (s *RenameViewStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes RenameViewStmt satisfy TriggerBody via Statement.
func (s *RenameViewStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// ToSQL returns the SQL text and its arguments without running anything.
func (s *RenameViewStmt) ToSQL() (string, []any, error) { return stmtToSQL(s.s) }

// Exec runs the statement.
func (s *RenameViewStmt) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, s.s) }

// RenameTableStmt is a statement that renames tables.
type RenameTableStmt struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (s *RenameTableStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes RenameTableStmt satisfy TriggerBody via Statement.
func (s *RenameTableStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *RenameTableStmt) with(cs ...ir.Clause) *RenameTableStmt {
	return &RenameTableStmt{s.s.With(cs...)}
}

// And writes one more rename in the same statement (MySQL).
func (s *RenameTableStmt) And(from TableRef, to string) *RenameTableStmt {
	return s.with(objClause("RENAME", ir.OpenObject(from.IRTableRef())), nameClause("TO", to))
}

// ToSQL returns the SQL text and its arguments without running anything.
func (s *RenameTableStmt) ToSQL() (string, []any, error) { return stmtToSQL(s.s) }

// Exec runs the statement.
func (s *RenameTableStmt) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, s.s) }

// Truncate writes TRUNCATE TABLE ts.
func (c *Client) Truncate(ts ...Table) *TruncateStmt {
	return &TruncateStmt{c.ddl("TRUNCATE", tableClause("TABLE", ts))}
}

func tableClause(phrase string, ts []Table) ir.Clause {
	c := ir.Phrase(phrase)
	for _, t := range ts {
		c.Rels = append(c.Rels, ir.OpenRel(t.IRRel()))
	}
	return c
}

// TruncateStmt is TRUNCATE.
type TruncateStmt struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (s *TruncateStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes TruncateStmt satisfy TriggerBody via Statement.
func (s *TruncateStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *TruncateStmt) with(cs ...ir.Clause) *TruncateStmt { return &TruncateStmt{s.s.With(cs...)} }

// RestartIdentity writes RESTART IDENTITY (PostgreSQL).
func (s *TruncateStmt) RestartIdentity() *TruncateStmt { return s.with(ir.Phrase("RESTART IDENTITY")) }

// Cascade writes CASCADE.
func (s *TruncateStmt) Cascade() *TruncateStmt { return s.with(ir.Phrase("CASCADE")) }

// ToSQL returns the SQL text and its arguments without running anything.
func (s *TruncateStmt) ToSQL() (string, []any, error) { return stmtToSQL(s.s) }

// Exec runs the statement.
func (s *TruncateStmt) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, s.s) }

// Privilege is a privilege as SQL spells it: "SELECT", "ALL PRIVILEGES".
type Privilege string

// Role is a role name; it is quoted as an identifier.
type Role string

// Public writes PUBLIC.
const Public Role = "PUBLIC"

// GrantObject is anything GRANT ... ON accepts.
type GrantObject interface{ IRGrantObject() ir.OpaqueObject }

func grantClause(phrase string, ps []Privilege) ir.Clause {
	c := ir.Phrase(phrase)
	for _, p := range ps {
		c.Nodes = append(c.Nodes, named(ir.OpRaw, string(p)))
	}
	return c
}

func grantOn(o GrantObject, cols []Column) ir.Clause {
	c := objClause("ON", ir.OpenObject(o.IRGrantObject()))
	c.Nodes = ir.NodesOf(cols...)
	return c
}

func roleClause(phrase string, roles []Role) ir.Clause {
	c := ir.Phrase(phrase)
	for _, r := range roles {
		c.Nodes = append(c.Nodes, ir.NodeOf(Ident(string(r))))
	}
	return c
}

// Grant writes GRANT ps.
func (c *Client) Grant(ps ...Privilege) *GrantStmt {
	return &GrantStmt{c.ddl("GRANT", grantClause("GRANT", ps))}
}

// GrantStmt is GRANT.
type GrantStmt struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (s *GrantStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes GrantStmt satisfy TriggerBody via Statement.
func (s *GrantStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *GrantStmt) with(cs ...ir.Clause) *GrantStmt { return &GrantStmt{s.s.With(cs...)} }

// On writes ON o, limited to columns when given.
func (s *GrantStmt) On(o GrantObject, cols ...Column) *GrantStmt { return s.with(grantOn(o, cols)) }

// OnSchema writes ON SCHEMA name.
func (s *GrantStmt) OnSchema(name string) *GrantStmt { return s.with(nameClause("ON SCHEMA", name)) }

// To writes TO roles.
func (s *GrantStmt) To(roles ...Role) *GrantStmt { return s.with(roleClause("TO", roles)) }

// WithGrantOption writes WITH GRANT OPTION.
func (s *GrantStmt) WithGrantOption() *GrantStmt { return s.with(ir.Phrase("WITH GRANT OPTION")) }

// ToSQL returns the SQL text and its arguments without running anything.
func (s *GrantStmt) ToSQL() (string, []any, error) { return stmtToSQL(s.s) }

// Exec runs the statement.
func (s *GrantStmt) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, s.s) }

// Revoke writes REVOKE ps.
func (c *Client) Revoke(ps ...Privilege) *RevokeStmt {
	return &RevokeStmt{c.ddl("REVOKE", grantClause("REVOKE", ps))}
}

// RevokeStmt is REVOKE.
type RevokeStmt struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (s *RevokeStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes RevokeStmt satisfy TriggerBody via Statement.
func (s *RevokeStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *RevokeStmt) with(cs ...ir.Clause) *RevokeStmt { return &RevokeStmt{s.s.With(cs...)} }

// On writes ON o, limited to columns when given.
func (s *RevokeStmt) On(o GrantObject, cols ...Column) *RevokeStmt { return s.with(grantOn(o, cols)) }

// OnSchema writes ON SCHEMA name.
func (s *RevokeStmt) OnSchema(name string) *RevokeStmt { return s.with(nameClause("ON SCHEMA", name)) }

// From writes FROM roles.
func (s *RevokeStmt) From(roles ...Role) *RevokeStmt { return s.with(roleClause("FROM", roles)) }

// Cascade writes CASCADE.
func (s *RevokeStmt) Cascade() *RevokeStmt { return s.with(ir.Phrase("CASCADE")) }

// ToSQL returns the SQL text and its arguments without running anything.
func (s *RevokeStmt) ToSQL() (string, []any, error) { return stmtToSQL(s.s) }

// Exec runs the statement.
func (s *RevokeStmt) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, s.s) }

// CreateAll lists the statements that create every relation, in dependency order: enum types; tables and virtual
// tables; the foreign keys of a cycle; indexes and comments of tables; views and materialized views, each followed by
// its own indexes and comments; trigger functions; triggers; policies. ENABLE ROW LEVEL SECURITY stands before the
// policies of a table, followed by FORCE ROW LEVEL SECURITY when the model declares pg.ForceRowLevelSecurity; without
// that, the owner of the table is not subject to them. A view stands after every relation it reads; a cycle of views is
// ErrDefinition. Temporary triggers are left out. An enum type or a trigger function that several
// tables use is listed once. Two objects that may not share a name on this database, such as an index of each
// of two tables on PostgreSQL, or a unique constraint and an index of one table on MySQL, are ErrDefinition before
// anything is sent.
func (c *Client) CreateAll(rels ...Source) *Script {
	return &Script{c.ddl("SCRIPT", relClause("CREATE", rels...))}
}

// Script is a list of statements made from models; it reads no database and records nothing.
type Script struct{ s *ir.Stmt }

// IfNotExists still sends the statements one by one. A statement for which this database has IF NOT EXISTS is
// written with it. One without that form is sent as it is, and when the server answers that something of this name is
// already there (the ObjectExists class of errors), that statement counts as done; every other error is returned as usual.
// So is a column that the statement itself repeats (42701, 1060), although it belongs to that class, and so is the same
// answer to a statement that was written with IF NOT EXISTS. A view of MySQL is always sent as it is: 8.4 has no form.
// The text returned by SQL() cannot be re-run directly: only Exec skips ObjectExists for statements without IF NOT EXISTS.
func (s *Script) IfNotExists() *Script { return &Script{s.s.With(ir.Phrase("IF NOT EXISTS"))} }

// Statements returns the statements in order. A program that sends them itself, one by one, and skips ObjectExists
// learns only that something of this name is there, not that it is up to date.
func (s *Script) Statements() ([]Statement, error) {
	return buildCreateAllStatements(stmtClient(s.s), s.s)
}

// SQL returns the whole script as text.
func (s *Script) SQL() (string, error) { return scriptSQL(s) }

// Exec runs the statements one by one and stops at the first error, a *ScriptError.
func (s *Script) Exec(ctx context.Context) error { return scriptExec(ctx, s) }

// ScriptError says which statement of a script failed; the ones before it have run.
type ScriptError struct {
	Index int // position in Statements, from 0
	SQL   string
	Err   error
}

// Error gives the number of the statement and its error.
func (e *ScriptError) Error() string {
	return "deform: statement " + strconv.Itoa(e.Index) + ": " + e.Err.Error()
}

// Unwrap returns the error of the statement.
func (e *ScriptError) Unwrap() error { return e.Err }
