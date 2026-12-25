package deform

import (
	"context"

	"github.com/ecospec/go-deform/internal/ir"
)

// Assignments is a list of "column = source"; INSERT, UPDATE, conflict updates and MERGE share it.
type Assignments struct{ sets []ir.Assign }

// Assign gives an empty list.
func Assign() *Assignments { return &Assignments{} }

func (a *Assignments) add(sets ...ir.Assign) *Assignments {
	return &Assignments{append(a.list()[:len(a.list()):len(a.list())], sets...)}
}

func (a *Assignments) list() []ir.Assign {
	if a == nil {
		return nil
	}
	return a.sets
}

func makeValueAssign(col, src *ir.Node) ir.Assign {
	if col != nil && src != nil {
		if col.Kind() == ir.KindJSON {
			src.SetKind(ir.KindJSON)
		} else if col.Type() != nil && src.Type() == nil {
			src.SetType(col.Type())
		}
	}
	return ir.Assign{Col: col, Src: src, How: ir.HowValue}
}

func setValue[T any](c WritableCol[T], v T) ir.Assign {
	return makeValueAssign(ir.NodeOf(c), ir.Param(v))
}

func setExpr[T any](c WritableCol[T], e Expr[T]) ir.Assign {
	return ir.Assign{Col: ir.NodeOf(c), Src: ir.NodeOf(e), How: ir.HowExpr}
}

func setNull(c Column) ir.Assign { return ir.Assign{Col: ir.NodeOf(c), How: ir.HowNull} }

func setDefault(c Column) ir.Assign {
	return ir.Assign{Col: ir.NodeOf(c), How: ir.HowDefault}
}

func setPtr[T any](c NullableTypedCol[T], p *T) ir.Assign {
	if p == nil {
		return setNull(c)
	}
	return setValue[T](c, *p)
}

func setOpt[T any](c WritableCol[T], p *T) ir.Assign {
	a := ir.Assign{Col: ir.NodeOf(c), How: ir.HowSkip}
	if p != nil {
		a = setValue(c, *p)
	}
	a.Maybe = true
	return a
}

func setExcluded(cs []Column) []ir.Assign {
	sets := make([]ir.Assign, len(cs))
	for i, c := range cs {
		sets[i] = ir.Assign{Col: ir.NodeOf(c), How: ir.HowExcluded}
	}
	return sets
}

// assign appends to the statement's own list of assignments.
func assign(s *ir.Stmt, sets ...ir.Assign) *ir.Stmt {
	return s.AddAssigns(sets...)
}

// conflictSet appends to the latest DO UPDATE or ON DUPLICATE KEY UPDATE.
func conflictSet(s *ir.Stmt, sets ...ir.Assign) *ir.Stmt {
	c := ir.Phrase("SET")
	c.Sets = sets
	return s.With(c)
}

// RowWriter writes one row of Values; every row must write the same columns.
type RowWriter struct {
	sets []ir.Assign
	err  error
}

func (w *RowWriter) add(a ir.Assign) {
	if a.Col == nil {
		w.SetErr(&reason{"deform: column was not bound by NewTable or NewShape", ErrDefinition})
		return
	}
	w.sets = append(w.sets, a)
}

// Set writes v into c.
func (w *RowWriter) Set[GoValue_orSetExpr_orSetPtr any](c WritableCol[GoValue_orSetExpr_orSetPtr], v GoValue_orSetExpr_orSetPtr) {
	w.add(setValue(c, v))
}

// SetExpr writes an expression into c. An array, a JSON document and pg.CopyFrom hold values only: ErrShape.
func (w *RowWriter) SetExpr[T any](c WritableCol[T], e Expr[T]) {
	w.add(setExpr(c, e))
}

// SetNull writes NULL into c.
func (w *RowWriter) SetNull(c NullableCol) { w.add(setNull(c)) }

// SetPtr writes *p into c, or NULL when p is nil.
func (w *RowWriter) SetPtr[T any](c NullableTypedCol[T], p *T) {
	w.add(setPtr(c, p))
}

// SetDefault writes DEFAULT into c. SQLite has no DEFAULT in VALUES, and a named row set, an array, a JSON document and
// pg.CopyFrom take none on any database: ErrUnsupportedByDialect.
func (w *RowWriter) SetDefault(c Column) { w.add(setDefault(c)) }

// SetOrDefault writes *p into c, or DEFAULT when p is nil. Where SetDefault is refused, so is SetOrDefault, whatever
// the values: a batch without nil must not pass a test that the next batch fails.
func (w *RowWriter) SetOrDefault[T any](c WritableCol[T], p *T) {
	a := setDefault(c)
	if p != nil {
		a = setValue(c, *p)
	}
	a.Maybe = true
	w.add(a)
}

// SetErr ends the statement with err before anything is sent.
func (w *RowWriter) SetErr(err error) {
	if w.err == nil {
		w.err = err
	}
}

// Insert writes INSERT INTO t.
func Insert(t Target) *InsertQuery {
	return &InsertQuery{ir.NewStmt("INSERT").With(relClause("INTO", t))}
}

// Update writes UPDATE t.
func Update(t Target) *UpdateQuery {
	return &UpdateQuery{ir.NewStmt("UPDATE").With(relClause("UPDATE", t))}
}

// Delete writes DELETE FROM t.
func Delete(t Target) *DeleteQuery {
	return &DeleteQuery{ir.NewStmt("DELETE").With(relClause("FROM", t))}
}

// InsertQuery is INSERT with exactly one source: Set, Rows, Select or DefaultValues.
type InsertQuery struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (q *InsertQuery) IRStmt() ir.OpaqueStmt { return ir.SealStmt(q.s) }

// IRTriggerStmt makes InsertQuery satisfy TriggerBody via Statement.
func (q *InsertQuery) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(q.s) }

// Rows writes VALUES (...), (...) from Go data.
func (q *InsertQuery) Rows(rs AnyRowSet) *InsertQuery {
	n := ir.NewNode(ir.OpRelation, ir.NullNever)
	n.SetVal(ir.OpenRowSet(rs.IRRowSet()))
	c := ir.Phrase("VALUES")
	c.Nodes = []*ir.Node{n}
	return &InsertQuery{q.s.With(c)}
}

// Select writes INSERT INTO t (columns) SELECT sources FROM ..., pairing each column with its SetExpr. A column
// without a source is left to the database, which has its default or reports it. With OnConflict, SQLite gets the
// query as SELECT * FROM (...) AS _deform_insert WHERE 1 = 1, or it reads ON CONFLICT as a join condition.
func (q *InsertQuery) Select(body *SelectQuery[struct{}]) *InsertQuery {
	c := ir.Phrase("SELECT")
	c.Stmts = []*ir.Stmt{body.s}
	return &InsertQuery{q.s.With(c)}
}

// DefaultValues writes DEFAULT VALUES, on MySQL () VALUES (). It does not go with my.Ignore, which fills columns
// without a default with zero values, nor with OnConflict on SQLite.
func (q *InsertQuery) DefaultValues() *InsertQuery { return q.with(ir.Phrase("DEFAULT VALUES")) }

// OverridingSystemValue writes OVERRIDING SYSTEM VALUE.
func (q *InsertQuery) OverridingSystemValue() *InsertQuery {
	return q.with(ir.Phrase("OVERRIDING SYSTEM VALUE"))
}

// OverridingUserValue writes OVERRIDING USER VALUE.
func (q *InsertQuery) OverridingUserValue() *InsertQuery {
	return q.with(ir.Phrase("OVERRIDING USER VALUE"))
}

func (q *InsertQuery) with(cs ...ir.Clause) *InsertQuery { return &InsertQuery{q.s.With(cs...)} }

// ConflictTarget is a column, expression, Unique, unique Index, PrimaryKey or pg.Exclude. A key gives its columns,
// expressions and condition. An EXCLUDE constraint has no columns to write there, so it is written as ON CONSTRAINT
// name; it is the only target of its clause, without IndexWhere, and PostgreSQL has no DO UPDATE for it.
type ConflictTarget interface{ IRConflictTarget() ir.OpaqueClause }

func onConflict(s *ir.Stmt, target []ConflictTarget) *ConflictBuilder {
	c := ir.Phrase("ON CONFLICT")
	for _, t := range target {
		part := ir.OpenClause(t.IRConflictTarget())
		c.Nodes = append(c.Nodes, part.Nodes...)
		c.Objs = append(c.Objs, part.Objs...)
	}
	return &ConflictBuilder{s.With(c)}
}

// OnConflict writes ON CONFLICT (target); MySQL has no such clause and fails in ToSQL. Without a target, DoNothing
// skips the row on a conflict with any key or EXCLUDE constraint.
func (q *InsertQuery) OnConflict(target ...ConflictTarget) *ConflictBuilder {
	return onConflict(q.s, target)
}

// OnDuplicateKeyUpdate writes ON DUPLICATE KEY UPDATE; any unique key triggers it (MySQL).
func (q *InsertQuery) OnDuplicateKeyUpdate() *ConflictUpdate {
	return &ConflictUpdate{q.s.With(ir.Phrase("ON DUPLICATE KEY UPDATE"))}
}

// Ext writes clauses only one database has.
func (q *InsertQuery) Ext(cs ...InsertClause) *InsertQuery { return q.with(insertClauses(cs)...) }

// AllowUnscoped writes nothing; it lets ts be written without their required columns.
func (q *InsertQuery) AllowUnscoped(ts ...Source) *InsertQuery {
	return &InsertQuery{allowUnscoped(q.s, ts)}
}

// Returning writes RETURNING with the expressions fn reads.
func (q *InsertQuery) Returning[T any](fn func(*Row) T) *RowStmt[T] { return returning(q.s, fn) }

// ReturningCol writes RETURNING e.
func (q *InsertQuery) ReturningCol[R any](e Readable[R]) *RowStmt[R] { return returningCol(q.s, e) }

// ReturningAs names the returned rows, so the statement can stand in With.
func (q *InsertQuery) ReturningAs[S shapeStruct](name string, s S) S {
	return returningAs(q.s, name, s)
}

// ToSQL returns the SQL text and its arguments without running anything.
func (q *InsertQuery) ToSQL() (string, []any, error) { return stmtToSQL(q.s) }

// Exec runs the statement.
func (q *InsertQuery) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, q.s) }

// ConflictBuilder is ON CONFLICT (...) waiting for its action.
type ConflictBuilder struct{ s *ir.Stmt }

// IndexWhere writes WHERE conds after the conflict target, to pick a partial unique index.
func (c *ConflictBuilder) IndexWhere(conds ...BoolExpr) *ConflictBuilder {
	return &ConflictBuilder{c.s.With(nodeClause("INDEX WHERE", conds...))}
}

// DoNothing writes DO NOTHING.
func (c *ConflictBuilder) DoNothing() *InsertQuery {
	return &InsertQuery{c.s.With(ir.Phrase("DO NOTHING"))}
}

// DoUpdate writes DO UPDATE SET.
func (c *ConflictBuilder) DoUpdate() *ConflictUpdate {
	return &ConflictUpdate{c.s.With(ir.Phrase("DO UPDATE"))}
}

// ConflictUpdate is the SET list of DO UPDATE or ON DUPLICATE KEY UPDATE. An empty list is ErrEmptyUpdateSet and there is
// no AllowEmptySet here: write DoNothing, or on MySQL SetExpr(T.ID, T.ID).
type ConflictUpdate struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (u *ConflictUpdate) IRStmt() ir.OpaqueStmt { return ir.SealStmt(u.s) }

// IRTriggerStmt makes ConflictUpdate satisfy TriggerBody via Statement.
func (u *ConflictUpdate) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(u.s) }

// Where writes WHERE conds after DO UPDATE SET.
func (u *ConflictUpdate) Where(conds ...BoolExpr) *ConflictUpdate {
	return &ConflictUpdate{u.s.With(nodeClause("UPDATE WHERE", conds...))}
}

// OnConflict writes one more ON CONFLICT clause.
func (u *ConflictUpdate) OnConflict(target ...ConflictTarget) *ConflictBuilder {
	return onConflict(u.s, target)
}

// Returning writes RETURNING with the expressions fn reads.
func (u *ConflictUpdate) Returning[T any](fn func(*Row) T) *RowStmt[T] { return returning(u.s, fn) }

// ReturningCol writes RETURNING e.
func (u *ConflictUpdate) ReturningCol[R any](e Readable[R]) *RowStmt[R] {
	return returningCol(u.s, e)
}

// ReturningAs names the returned rows, so the statement can stand in With.
func (u *ConflictUpdate) ReturningAs[S shapeStruct](name string, s S) S {
	return returningAs(u.s, name, s)
}

// ToSQL returns the SQL text and its arguments without running anything.
func (u *ConflictUpdate) ToSQL() (string, []any, error) { return stmtToSQL(u.s) }

// Exec runs the statement.
func (u *ConflictUpdate) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, u.s) }

// UpdateQuery is UPDATE.
type UpdateQuery struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (q *UpdateQuery) IRStmt() ir.OpaqueStmt { return ir.SealStmt(q.s) }

// IRTriggerStmt makes UpdateQuery satisfy TriggerBody via Statement.
func (q *UpdateQuery) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(q.s) }

func (q *UpdateQuery) with(cs ...ir.Clause) *UpdateQuery { return &UpdateQuery{q.s.With(cs...)} }

// From writes FROM s. When SET or Returning reads columns of s, one updated row must match at most one row of s; group
// s by the join column first.
func (q *UpdateQuery) From(s Source) *UpdateQuery { return q.with(relClause("FROM", s)) }

// Join writes JOIN s ON on; PostgreSQL and SQLite get FROM and WHERE. See From for a statement that reads s.
func (q *UpdateQuery) Join(s Source, on BoolExpr) *UpdateQuery {
	return q.with(joinClause("JOIN", s, on))
}

// LeftJoin writes LEFT JOIN s ON on (MySQL).
func (q *UpdateQuery) LeftJoin(s Source, on BoolExpr) *UpdateQuery {
	return q.with(joinClause("LEFT JOIN", s, on))
}

// Where writes WHERE, joining the conditions of all calls with AND.
func (q *UpdateQuery) Where(conds ...BoolExpr) *UpdateQuery {
	return q.with(nodeClause("WHERE", conds...))
}

// OrderBy writes ORDER BY orders (MySQL, one table only).
func (q *UpdateQuery) OrderBy(orders ...OrderExpr) *UpdateQuery {
	return q.with(nodeClause("ORDER BY", orders...))
}

// Limit writes LIMIT n (MySQL, one table only).
func (q *UpdateQuery) Limit(n int) *UpdateQuery { return q.with(valueClause("LIMIT", n)) }

// AllowGlobal writes nothing; it lets the statement run without WHERE.
func (q *UpdateQuery) AllowGlobal() *UpdateQuery {
	return &UpdateQuery{q.s.Edit(func(a *ir.Attrs) { a.AllowGlobal = true })}
}

// AllowEmptySet writes nothing; it makes an empty SET list a no-op instead of an error.
func (q *UpdateQuery) AllowEmptySet() *UpdateQuery {
	return &UpdateQuery{q.s.Edit(func(a *ir.Attrs) { a.AllowEmptySet = true })}
}

// AllowUnscoped writes nothing; it lets ts appear without their required condition.
func (q *UpdateQuery) AllowUnscoped(ts ...Source) *UpdateQuery {
	return &UpdateQuery{allowUnscoped(q.s, ts)}
}

// Ext writes clauses only one database has.
func (q *UpdateQuery) Ext(cs ...UpdateClause) *UpdateQuery { return q.with(updateClauses(cs)...) }

// Returning writes RETURNING with the expressions fn reads.
func (q *UpdateQuery) Returning[T any](fn func(*Row) T) *RowStmt[T] { return returning(q.s, fn) }

// ReturningCol writes RETURNING e.
func (q *UpdateQuery) ReturningCol[R any](e Readable[R]) *RowStmt[R] { return returningCol(q.s, e) }

// ReturningAs names the returned rows, so the statement can stand in With.
func (q *UpdateQuery) ReturningAs[S shapeStruct](name string, s S) S {
	return returningAs(q.s, name, s)
}

// ToSQL returns the SQL text and its arguments without running anything.
func (q *UpdateQuery) ToSQL() (string, []any, error) { return stmtToSQL(q.s) }

// Exec runs the statement.
func (q *UpdateQuery) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, q.s) }

// DeleteQuery is DELETE.
type DeleteQuery struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (q *DeleteQuery) IRStmt() ir.OpaqueStmt { return ir.SealStmt(q.s) }

// IRTriggerStmt makes DeleteQuery satisfy TriggerBody via Statement.
func (q *DeleteQuery) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(q.s) }

func (q *DeleteQuery) with(cs ...ir.Clause) *DeleteQuery { return &DeleteQuery{q.s.With(cs...)} }

// Using writes USING s. When Returning reads columns of s, one deleted row must match at most one row of s, see
// UpdateQuery.From.
func (q *DeleteQuery) Using(s Source) *DeleteQuery { return q.with(relClause("USING", s)) }

// Join writes JOIN s ON on; PostgreSQL gets USING and WHERE.
func (q *DeleteQuery) Join(s Source, on BoolExpr) *DeleteQuery {
	return q.with(joinClause("JOIN", s, on))
}

// LeftJoin writes LEFT JOIN s ON on (MySQL).
func (q *DeleteQuery) LeftJoin(s Source, on BoolExpr) *DeleteQuery {
	return q.with(joinClause("LEFT JOIN", s, on))
}

// Where writes WHERE, joining the conditions of all calls with AND.
func (q *DeleteQuery) Where(conds ...BoolExpr) *DeleteQuery {
	return q.with(nodeClause("WHERE", conds...))
}

// OrderBy writes ORDER BY orders (MySQL, one table only).
func (q *DeleteQuery) OrderBy(orders ...OrderExpr) *DeleteQuery {
	return q.with(nodeClause("ORDER BY", orders...))
}

// Limit writes LIMIT n (MySQL, one table only).
func (q *DeleteQuery) Limit(n int) *DeleteQuery { return q.with(valueClause("LIMIT", n)) }

// AllowGlobal writes nothing; it lets the statement run without WHERE.
func (q *DeleteQuery) AllowGlobal() *DeleteQuery {
	return &DeleteQuery{q.s.Edit(func(a *ir.Attrs) { a.AllowGlobal = true })}
}

// AllowUnscoped writes nothing; it lets ts appear without their required condition.
func (q *DeleteQuery) AllowUnscoped(ts ...Source) *DeleteQuery {
	return &DeleteQuery{allowUnscoped(q.s, ts)}
}

// Ext writes clauses only one database has.
func (q *DeleteQuery) Ext(cs ...DeleteClause) *DeleteQuery { return q.with(deleteClauses(cs)...) }

// Returning writes RETURNING with the expressions fn reads.
func (q *DeleteQuery) Returning[T any](fn func(*Row) T) *RowStmt[T] { return returning(q.s, fn) }

// ReturningCol writes RETURNING e.
func (q *DeleteQuery) ReturningCol[R any](e Readable[R]) *RowStmt[R] { return returningCol(q.s, e) }

// ReturningAs names the returned rows, so the statement can stand in With.
func (q *DeleteQuery) ReturningAs[S shapeStruct](name string, s S) S {
	return returningAs(q.s, name, s)
}

// ToSQL returns the SQL text and its arguments without running anything.
func (q *DeleteQuery) ToSQL() (string, []any, error) { return stmtToSQL(q.s) }

// Exec runs the statement.
func (q *DeleteQuery) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, q.s) }

// MergeQuery is MERGE (PostgreSQL).
type MergeQuery struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (q *MergeQuery) IRStmt() ir.OpaqueStmt { return ir.SealStmt(q.s) }

// IRTriggerStmt makes MergeQuery satisfy TriggerBody via Statement.
func (q *MergeQuery) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(q.s) }

func (q *MergeQuery) with(cs ...ir.Clause) *MergeQuery { return &MergeQuery{q.s.With(cs...)} }

// Using writes USING s ON on; on must read a column of both sides.
func (q *MergeQuery) Using(s Source, on BoolExpr) *MergeQuery {
	return q.with(joinClause("USING", s, on))
}

// WhenMatched writes WHEN MATCHED THEN.
func (q *MergeQuery) WhenMatched() *MergeWhenMatched {
	return &MergeWhenMatched{q, ir.Phrase("WHEN MATCHED")}
}

// WhenMatchedAnd writes WHEN MATCHED AND c THEN.
func (q *MergeQuery) WhenMatchedAnd(c BoolExpr) *MergeWhenMatched {
	return &MergeWhenMatched{q, nodeClause("WHEN MATCHED AND", c)}
}

// WhenNotMatched writes WHEN NOT MATCHED THEN.
func (q *MergeQuery) WhenNotMatched() *MergeWhenNotMatched {
	return &MergeWhenNotMatched{q, ir.Phrase("WHEN NOT MATCHED")}
}

// WhenNotMatchedAnd writes WHEN NOT MATCHED AND c THEN.
func (q *MergeQuery) WhenNotMatchedAnd(c BoolExpr) *MergeWhenNotMatched {
	return &MergeWhenNotMatched{q, nodeClause("WHEN NOT MATCHED AND", c)}
}

// WhenNotMatchedBySource writes WHEN NOT MATCHED BY SOURCE THEN. It reaches every row the source does not have, so
// Update and Delete want WhenNotMatchedBySourceAnd.
func (q *MergeQuery) WhenNotMatchedBySource() *MergeWhenMatched {
	return &MergeWhenMatched{q, ir.Phrase("WHEN NOT MATCHED BY SOURCE")}
}

// WhenNotMatchedBySourceAnd writes WHEN NOT MATCHED BY SOURCE AND c THEN.
func (q *MergeQuery) WhenNotMatchedBySourceAnd(c BoolExpr) *MergeWhenMatched {
	return &MergeWhenMatched{q, nodeClause("WHEN NOT MATCHED BY SOURCE AND", c)}
}

// AllowUnscoped writes nothing; it lets ts appear without their required condition.
func (q *MergeQuery) AllowUnscoped(ts ...Source) *MergeQuery {
	return &MergeQuery{allowUnscoped(q.s, ts)}
}

// Ext adds single-database clauses such as pg.ReturningAliases.
func (q *MergeQuery) Ext(cs ...MergeClause) *MergeQuery {
	return q.with(bridged(cs, MergeClause.IRMergeClause)...)
}

// Returning writes RETURNING with the expressions fn reads.
func (q *MergeQuery) Returning[T any](fn func(*Row) T) *RowStmt[T] { return returning(q.s, fn) }

// ReturningCol writes RETURNING e.
func (q *MergeQuery) ReturningCol[R any](e Readable[R]) *RowStmt[R] { return returningCol(q.s, e) }

// ReturningAs names the returned rows, so the statement can stand in With.
func (q *MergeQuery) ReturningAs[S shapeStruct](name string, s S) S { return returningAs(q.s, name, s) }

// ToSQL returns the SQL text and its arguments without running anything.
func (q *MergeQuery) ToSQL() (string, []any, error) { return stmtToSQL(q.s) }

// Exec runs the statement.
func (q *MergeQuery) Exec(ctx context.Context) (Result, error) { return stmtExec(ctx, q.s) }

// MergeWhenMatched is a WHEN MATCHED branch waiting for its action.
type MergeWhenMatched struct {
	q    *MergeQuery
	when ir.Clause
}

func (m *MergeWhenMatched) then(phrase string, as *Assignments) *MergeQuery {
	c := ir.Phrase(phrase)
	c.Sets = as.list()
	return m.q.with(m.when, c)
}

// Update writes UPDATE SET as.
func (m *MergeWhenMatched) Update(as *Assignments) *MergeQuery { return m.then("UPDATE SET", as) }

// Delete writes DELETE.
func (m *MergeWhenMatched) Delete() *MergeQuery { return m.then("DELETE", nil) }

// DoNothing writes DO NOTHING.
func (m *MergeWhenMatched) DoNothing() *MergeQuery { return m.then("DO NOTHING", nil) }

// MergeWhenNotMatched is a WHEN NOT MATCHED branch waiting for its action.
type MergeWhenNotMatched struct {
	q    *MergeQuery
	when ir.Clause
}

func (m *MergeWhenNotMatched) then(phrase string, as *Assignments) *MergeQuery {
	c := ir.Phrase(phrase)
	c.Sets = as.list()
	return m.q.with(m.when, c)
}

// Insert writes INSERT (columns) VALUES (sources).
func (m *MergeWhenNotMatched) Insert(as *Assignments) *MergeQuery { return m.then("INSERT", as) }

// InsertDefaultValues writes INSERT DEFAULT VALUES.
func (m *MergeWhenNotMatched) InsertDefaultValues() *MergeQuery {
	return m.then("INSERT DEFAULT VALUES", nil)
}

// DoNothing writes DO NOTHING.
func (m *MergeWhenNotMatched) DoNothing() *MergeQuery { return m.then("DO NOTHING", nil) }
