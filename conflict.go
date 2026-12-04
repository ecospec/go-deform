package deform

import (
	"context"
	"errors"
	"fmt"
	"iter"

	"github.com/go-deform/deform/internal/ast"
)

type writeAssignment struct {
	col  ColumnRef
	expr ast.Node
}
type conflictClause struct {
	cols              []ColumnRef
	constraint        string
	named             bool
	indexWhere, where BoolExpr
	update            bool
	sets              []writeAssignment
	err               error
}
type excludedValue struct{ col ColumnRef }

func (e excludedValue) AppendSQL(w *ast.Writer) error { return e.appendSQL(w, false) }
func (e excludedValue) appendSQL(w *ast.Writer, fromSelect bool) error {
	name := e.col.columnInfo().name
	if w.Dialect().Name() == "mysql" {
		if fromSelect || w.Dialect().MySQLUseLegacyValues() {
			w.WriteString("VALUES(")
			w.Dialect().WriteIdent(w, name)
			w.WriteByte(')')
			return nil
		}
		w.Dialect().WriteIdent(w, "_excluded")
	} else {
		w.WriteString("EXCLUDED")
	}
	w.WriteByte('.')
	w.Dialect().WriteIdent(w, name)
	return nil
}
func (c *conflictClause) appendSQL(w *ast.Writer, inserted []ColumnRef, fromSelect bool) error {
	if c.err != nil {
		return c.err
	}
	mysql := w.Dialect().Name() == "mysql"
	if (c.named && w.Dialect().Name() != "postgresql") || (mysql && (!isNoOp(c.indexWhere) || !isNoOp(c.where))) {
		return ErrUnsupportedByDialect
	}
	if c.update && len(c.sets) == 0 {
		return ErrEmptyUpdateSet
	}
	if mysql {
		if c.update && !fromSelect && !w.Dialect().MySQLUseLegacyValues() {
			w.WriteString(" AS ")
			w.Dialect().WriteIdent(w, "_excluded")
		}
		w.WriteString(" ON DUPLICATE KEY UPDATE ")
		if !c.update {
			col := inserted[0]
			if len(c.cols) > 0 {
				col = c.cols[0]
			}
			w.Dialect().WriteIdent(w, col.columnInfo().name)
			w.WriteString(" = ")
			w.Dialect().WriteIdent(w, col.columnInfo().name)
			return nil
		}
	} else {
		w.WriteString(" ON CONFLICT")
		if c.named {
			w.WriteString(" ON CONSTRAINT ")
			w.Dialect().WriteIdent(w, c.constraint)
		} else if len(c.cols) > 0 {
			w.WriteString(" (")
			for i, col := range c.cols {
				if i > 0 {
					w.WriteString(", ")
				}
				w.Dialect().WriteIdent(w, col.columnInfo().name)
			}
			w.WriteByte(')')
		}
		if err := appendWriteWhere(w, c.indexWhere); err != nil {
			return err
		}
		if !c.update {
			w.WriteString(" DO NOTHING")
			return nil
		}
		w.WriteString(" DO UPDATE SET ")
	}
	if err := appendAssignments(w, c.sets, false, fromSelect); err != nil {
		return err
	}
	return appendWriteWhere(w, c.where)
}
func appendAssignments(w *ast.Writer, sets []writeAssignment, qualified, fromSelect bool) error {
	for i, set := range sets {
		if i > 0 {
			w.WriteString(", ")
		}
		if qualified {
			info := set.col.columnInfo()
			w.WriteColumnRef(info.ident, info.name)
		} else {
			w.Dialect().WriteIdent(w, set.col.columnInfo().name)
		}
		w.WriteString(" = ")
		if excluded, ok := set.expr.(excludedValue); ok {
			if err := excluded.appendSQL(w, fromSelect); err != nil {
				return err
			}
		} else {
			if set.expr == nil {
				return fmt.Errorf("deform: assignment requires an expression")
			}
			if err := set.expr.AppendSQL(w); err != nil {
				return err
			}
		}
	}
	return nil
}

type conflictQuery[Q any] interface {
	writeQuery
	withConflict(conflictClause) Q
}

// ConflictBuilder chooses the action for a unique-key conflict.
type ConflictBuilder[Q conflictQuery[Q]] struct {
	query  Q
	clause conflictClause
}

func newConflict[Q conflictQuery[Q]](q Q, cols []ColumnRef, name string, named bool) *ConflictBuilder[Q] {
	clause := conflictClause{cols: append(ast.CloneSlice([]ColumnRef(nil)), cols...), constraint: name, named: named}
	for _, col := range cols {
		if err := q.writeInfo().checkColumn(col); err != nil {
			clause.err = err
			break
		}
	}
	return &ConflictBuilder[Q]{query: q, clause: clause}
}
func (b *ConflictBuilder[Q]) IndexWhere(cond BoolExpr) *ConflictBuilder[Q] {
	clone := *b
	clone.clause.indexWhere = And(b.clause.indexWhere, cond)
	return &clone
}
func (b *ConflictBuilder[Q]) DoNothing() Q { return b.query.withConflict(b.clause) }
func (b *ConflictBuilder[Q]) DoUpdate() *ConflictUpdate[Q] {
	clause := b.clause
	clause.update = true
	return &ConflictUpdate[Q]{query: b.query, clause: clause}
}

// ConflictUpdate is immutable and forwards terminal operations to its INSERT.
type ConflictUpdate[Q conflictQuery[Q]] struct {
	query  Q
	clause conflictClause
}

func (q *ConflictUpdate[Q]) set(col ColumnRef, expr ast.Node) *ConflictUpdate[Q] {
	clone := *q
	if clone.clause.err != nil {
		return &clone
	}
	clone.clause.err = q.query.writeInfo().checkColumn(col)
	if clone.clause.err == nil {
		clone.clause.sets = append(ast.CloneSlice(q.clause.sets), writeAssignment{col, expr})
	}
	return &clone
}
func (q *ConflictUpdate[Q]) Set[V any](col WritableCol[V], val V) *ConflictUpdate[Q] {
	return q.set(col, Val(val))
}
func (q *ConflictUpdate[Q]) SetOpt[V any](col WritableCol[V], ptr *V) *ConflictUpdate[Q] {
	if ptr != nil {
		return q.Set(col, *ptr)
	}
	clone := *q
	if clone.clause.err == nil {
		clone.clause.err = q.query.writeInfo().checkColumn(col)
	}
	return &clone
}
func (q *ConflictUpdate[Q]) SetNull(col NullableCol) *ConflictUpdate[Q] {
	return q.set(col, nullValue())
}
func (q *ConflictUpdate[Q]) SetJSON[T any](col JSONCol[T], val T) *ConflictUpdate[Q] {
	return q.Set(col, NewJSON(val))
}
func (q *ConflictUpdate[Q]) SetExcluded(col ColumnRef) *ConflictUpdate[Q] {
	return q.set(col, excludedValue{col})
}
func (q *ConflictUpdate[Q]) SetExpr[V any](col WritableCol[V], expr Expr[V]) *ConflictUpdate[Q] {
	return q.set(col, expr)
}
func (q *ConflictUpdate[Q]) Where(conds ...BoolExpr) *ConflictUpdate[Q] {
	clone := *q
	clone.clause.where = And(q.clause.where, And(conds...))
	return &clone
}
func (q *ConflictUpdate[Q]) Done() Q { return q.query.withConflict(q.clause) }
func (q *ConflictUpdate[Q]) ToSQL() (string, []any, error) {
	query := q.Done()
	return compileWrite(query.writeInfo(), query)
}
func (q *ConflictUpdate[Q]) Exec(ctx context.Context) (Result, error) {
	return execWrite(ctx, q.Done())
}
func (q *ConflictUpdate[Q]) Returning[R any](fn func(*Row) R) *ReturningQuery[R] {
	return newReturning(q.Done(), fn)
}
func (q *ConflictUpdate[Q]) ReturningCol[V any](expr Expr[V]) *ReturningQuery[V] {
	return q.Returning(func(r *Row) V { return r.Get(expr) })
}

// ReturningQuery uses the same typed plan and scan slots as SELECT.
type ReturningQuery[R any] struct {
	query     writeQuery
	fn        func(*Row) R
	columns   []ast.Node
	factories []func() scanSlot
}

func newReturning[R any](q writeQuery, fn func(*Row) R) *ReturningQuery[R] {
	plan := &Row{mode: modePlan}
	fn(plan)
	return &ReturningQuery[R]{query: q, fn: fn, columns: ast.CloneSlice(plan.exprs), factories: ast.CloneSlice(plan.factories)}
}
func (q *ReturningQuery[R]) AppendSQL(w *ast.Writer) error { return q.appendQuery(w, q.query) }
func (q *ReturningQuery[R]) appendQuery(w *ast.Writer, query ast.Node) error {
	if !w.Dialect().SupportsReturning() {
		return ErrUnsupportedByDialect
	}
	if len(q.columns) == 0 {
		return fmt.Errorf("deform: RETURNING requires a projection")
	}
	if err := query.AppendSQL(w); err != nil {
		return err
	}
	defer w.PushScope()()
	if w.Dialect().Name() == "sqlite" {
		// SQLite RETURNING only allows unqualified column references of the modified table.
		defer w.PushUnqualifiedColumns()()
	} else {
		q.query.registerTables(w)
	}
	w.WriteString(" RETURNING ")
	return appendSQLList(w, q.columns)
}
func (q *ReturningQuery[R]) ToSQL() (string, []any, error) {
	return compileWrite(q.query.writeInfo(), q)
}
func (q *ReturningQuery[R]) All(ctx context.Context) ([]R, error) {
	var values []R
	err := q.read(ctx, func(v R) bool { values = append(values, v); return true }, false)
	if err != nil {
		return nil, err
	}
	return values, nil
}
func (q *ReturningQuery[R]) One(ctx context.Context) (R, error) {
	var value R
	err := q.read(ctx, func(v R) bool { value = v; return false }, true)
	if err != nil {
		var zero R
		return zero, err
	}
	return value, nil
}
func (q *ReturningQuery[R]) Iter(ctx context.Context) iter.Seq2[R, error] {
	return func(yield func(R, error) bool) {
		stopped := false
		err := q.read(ctx, func(v R) bool { stopped = !yield(v, nil); return !stopped }, false)
		if err != nil && !stopped {
			var zero R
			yield(zero, err)
		}
	}
}
func (q *ReturningQuery[R]) read(ctx context.Context, yield func(R) bool, requireRow bool) error {
	b := q.query.writeInfo()
	if b.client == nil || b.client.dialect == nil {
		return ErrNoExecutor
	}
	if !b.client.dialect.SupportsReturning() {
		return ErrUnsupportedByDialect
	}
	chunks, err := q.query.writeChunks()
	if err != nil {
		return err
	}
	var count int64
	for i, chunk := range chunks {
		stopped := false
		err := q.readChunk(ctx, chunk, func(v R) bool {
			// One keeps its first value but must still execute every INSERT chunk.
			if requireRow && count > 0 {
				return false
			}
			count++
			stopped = !yield(v)
			return !stopped
		}, requireRow && count == 0 && i == len(chunks)-1)
		if err != nil {
			return err
		}
		if stopped && !requireRow {
			break
		}
	}
	if requireRow && count == 0 {
		return ErrNoRows
	}
	return nil
}
func (q *ReturningQuery[R]) readChunk(ctx context.Context, chunk ast.Node, yield func(R) bool, requireRow bool) (err error) {
	b := q.query.writeInfo()
	sql, args, err := compileWrite(b, ast.NodeFunc(func(w *ast.Writer) error { return q.appendQuery(w, chunk) }))
	if err != nil {
		return err
	}
	exec, inTx := b.client.resolveExecutor(ctx)
	if exec == nil {
		return ErrNoExecutor
	}
	ctx, after := runHooks(ctx, b.client.hooks, b.hookInfo(sql, args, inTx))
	var rows Rows
	var count int64
	defer func() {
		if rows != nil {
			err = errors.Join(err, rows.Close())
		}
		if requireRow && count == 0 && err == nil {
			err = ErrNoRows
		}
		after(HookResult{Rows: count, Err: err})
	}()
	rows, err = exec.QueryContext(ctx, sql, args...)
	if err != nil {
		return err
	}
	r := &Row{mode: modeScan, slots: make([]scanSlot, len(q.factories))}
	dest := make([]any, len(r.slots))
	for i, factory := range q.factories {
		r.slots[i] = factory()
		dest[i] = r.slots[i].scanTarget()
	}
	for rows.Next() {
		for _, slot := range r.slots {
			slot.reset()
		}
		r.slotIdx, r.err = 0, nil
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		value := q.fn(r)
		if r.err != nil || r.slotIdx != len(r.slots) {
			return ErrInconsistentRowRead
		}
		count++
		if !yield(value) {
			break
		}
	}
	return rows.Err()
}

func (q *InsertQuery) withConflict(clause conflictClause) *InsertQuery {
	clone := *q
	clone.conflict = &clause
	if clone.err == nil {
		clone.err = clause.err
	}
	return &clone
}
func (q *InsertQuery) OnConflict(cols ...ColumnRef) *ConflictBuilder[*InsertQuery] {
	return newConflict(q, cols, "", false)
}
func (q *InsertQuery) OnConflictConstraint(name string) *ConflictBuilder[*InsertQuery] {
	return newConflict(q, nil, name, true)
}

func (q *BatchInsertQuery) withConflict(clause conflictClause) *BatchInsertQuery {
	clone := *q
	clone.conflict = &clause
	if clone.err == nil {
		clone.err = clause.err
	}
	return &clone
}
func (q *BatchInsertQuery) OnConflict(cols ...ColumnRef) *ConflictBuilder[*BatchInsertQuery] {
	return newConflict(q, cols, "", false)
}
func (q *BatchInsertQuery) OnConflictConstraint(name string) *ConflictBuilder[*BatchInsertQuery] {
	return newConflict(q, nil, name, true)
}

func (q *InsertFromQuery) withConflict(clause conflictClause) *InsertFromQuery {
	clone := *q
	clone.conflict = &clause
	if clone.err == nil {
		clone.err = clause.err
	}
	return &clone
}
func (q *InsertFromQuery) OnConflict(cols ...ColumnRef) *ConflictBuilder[*InsertFromQuery] {
	return newConflict(q, cols, "", false)
}
func (q *InsertFromQuery) OnConflictConstraint(name string) *ConflictBuilder[*InsertFromQuery] {
	return newConflict(q, nil, name, true)
}

func (q *InsertQuery) Returning[R any](fn func(*Row) R) *ReturningQuery[R] {
	return newReturning(q, fn)
}
func (q *InsertQuery) ReturningCol[V any](expr Expr[V]) *ReturningQuery[V] {
	return q.Returning(func(r *Row) V { return r.Get(expr) })
}

func (q *BatchInsertQuery) Returning[R any](fn func(*Row) R) *ReturningQuery[R] {
	return newReturning(q, fn)
}
func (q *BatchInsertQuery) ReturningCol[V any](expr Expr[V]) *ReturningQuery[V] {
	return q.Returning(func(r *Row) V { return r.Get(expr) })
}

func (q *InsertFromQuery) Returning[R any](fn func(*Row) R) *ReturningQuery[R] {
	return newReturning(q, fn)
}
func (q *InsertFromQuery) ReturningCol[V any](expr Expr[V]) *ReturningQuery[V] {
	return q.Returning(func(r *Row) V { return r.Get(expr) })
}

func (q *UpdateQuery) Returning[R any](fn func(*Row) R) *ReturningQuery[R] {
	return newReturning(q, fn)
}
func (q *UpdateQuery) ReturningCol[V any](expr Expr[V]) *ReturningQuery[V] {
	return q.Returning(func(r *Row) V { return r.Get(expr) })
}

func (q *DeleteQuery) Returning[R any](fn func(*Row) R) *ReturningQuery[R] {
	return newReturning(q, fn)
}
func (q *DeleteQuery) ReturningCol[V any](expr Expr[V]) *ReturningQuery[V] {
	return q.Returning(func(r *Row) V { return r.Get(expr) })
}
