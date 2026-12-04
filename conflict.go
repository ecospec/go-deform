package deform

import (
	"context"
	"fmt"
	"iter"

	"github.com/ecospec/go-deform/internal/ast"
)

// setLink is an immutable reverse-linked node of column assignments. Each Set
// call is O(1) and safe to branch concurrently without copying prior slices.
type setLink struct {
	prev   *setLink
	col    *columnMeta
	rhs    any // literal argument when !isExpr, ast.Node when isExpr
	isExpr bool
}

type conflictClause struct {
	cols              []ColumnRef
	constraint        string
	named             bool
	indexWhere, where BoolExpr
	update            bool
	head              *setLink
	setLen            int
	err               error
}
type excludedValue struct{ col *columnMeta }

func (e excludedValue) AppendSQL(w *ast.Writer) error { return e.appendSQL(w, false) }
func (e excludedValue) appendSQL(w *ast.Writer, fromSelect bool) error {
	if w.Dialect().Name() == "mysql" {
		if fromSelect || w.Dialect().MySQLUseLegacyValues() {
			w.WriteString("VALUES(")
			e.col.writeName(w)
			w.WriteByte(')')
			return nil
		}
		w.Dialect().WriteIdent(w, "_excluded")
	} else {
		w.WriteString("EXCLUDED")
	}
	w.WriteByte('.')
	e.col.writeName(w)
	return nil
}
func (c *conflictClause) appendSQL(w *ast.Writer, firstCol *columnMeta, fromSelect bool) error {
	if c.err != nil {
		return c.err
	}
	mysql := w.Dialect().Name() == "mysql"
	if (c.named && w.Dialect().Name() != "postgresql") || (mysql && (!isNoOp(c.indexWhere) || !isNoOp(c.where))) {
		return ErrUnsupportedByDialect
	}
	if c.update && c.setLen == 0 {
		return ErrEmptyUpdateSet
	}
	if mysql {
		if c.update && !fromSelect && !w.Dialect().MySQLUseLegacyValues() {
			w.WriteString(" AS ")
			w.Dialect().WriteIdent(w, "_excluded")
		}
		w.WriteString(" ON DUPLICATE KEY UPDATE ")
		if !c.update {
			col := firstCol
			if len(c.cols) > 0 {
				col = c.cols[0].columnMeta()
			}
			col.writeName(w)
			w.WriteString(" = ")
			col.writeName(w)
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
				col.columnMeta().writeName(w)
			}
			w.WriteByte(')')
		}
		w.Check(appendWriteWhere(w, c.indexWhere))
		if !c.update {
			w.WriteString(" DO NOTHING")
			return nil
		}
		w.WriteString(" DO UPDATE SET ")
	}
	w.Check(appendSetLinks(w, c.head, c.setLen, false, fromSelect))
	return appendWriteWhere(w, c.where)
}
func appendSetLinks(w *ast.Writer, head *setLink, n int, qualified, fromSelect bool) error {
	var stackBuf [16]*setLink
	links := stackBuf[:n]
	if n > len(stackBuf) {
		links = make([]*setLink, n)
	}
	for i, cur := n-1, head; cur != nil; i, cur = i-1, cur.prev {
		links[i] = cur
	}
	for i, link := range links {
		if i > 0 {
			w.WriteString(", ")
		}
		if qualified {
			w.WriteColumnRefFast(link.col.ident, link.col.handle, link.col.name, link.col.quotedDouble, link.col.quotedBacktick)
		} else {
			link.col.writeName(w)
		}
		w.WriteString(" = ")
		if !link.isExpr {
			w.AddArg(link.rhs)
		} else if excluded, ok := link.rhs.(excludedValue); ok {
			w.Check(excluded.appendSQL(w, fromSelect))
		} else if expr, ok := link.rhs.(ast.Node); ok && expr != nil {
			w.Append(expr)
		} else {
			return fmt.Errorf("deform: assignment requires an expression")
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
	return with(b, func(clone *ConflictBuilder[Q]) {
		clone.clause.indexWhere = combineCond(" AND ", b.clause.indexWhere, cond)
	})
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

func (q *ConflictUpdate[Q]) setVal(col *columnMeta, val any) *ConflictUpdate[Q] {
	clone := *q
	if clone.clause.err != nil {
		return &clone
	}
	clone.clause.err = q.query.writeInfo().checkMeta(col)
	if clone.clause.err == nil {
		clone.clause.head = &setLink{prev: q.clause.head, col: col, rhs: val}
		clone.clause.setLen++
	}
	return &clone
}
func (q *ConflictUpdate[Q]) setExpr(col *columnMeta, expr ast.Node) *ConflictUpdate[Q] {
	clone := *q
	if clone.clause.err != nil {
		return &clone
	}
	clone.clause.err = q.query.writeInfo().checkMeta(col)
	if clone.clause.err == nil {
		clone.clause.head = &setLink{prev: q.clause.head, col: col, rhs: expr, isExpr: true}
		clone.clause.setLen++
	}
	return &clone
}
func (q *ConflictUpdate[Q]) Set[V any](col WritableCol[V], val V) *ConflictUpdate[Q] {
	return q.setVal(colMeta(col), val)
}
func (q *ConflictUpdate[Q]) SetOpt[V any](col WritableCol[V], ptr *V) *ConflictUpdate[Q] {
	if ptr != nil {
		return q.setVal(colMeta(col), *ptr)
	}
	clone := *q
	if clone.clause.err == nil {
		clone.clause.err = q.query.writeInfo().checkMeta(colMeta(col))
	}
	return &clone
}
func (q *ConflictUpdate[Q]) SetNull(col NullableCol) *ConflictUpdate[Q] {
	return q.setExpr(colMeta(col), nullValue())
}
func (q *ConflictUpdate[Q]) SetJSON[T any](col JSONCol[T], val T) *ConflictUpdate[Q] {
	return q.setVal(col.meta, NewJSON(val))
}
func (q *ConflictUpdate[Q]) SetExcluded(col ColumnRef) *ConflictUpdate[Q] {
	m := colMeta(col)
	return q.setExpr(m, excludedValue{m})
}
func (q *ConflictUpdate[Q]) SetExpr[V any](col WritableCol[V], expr Expr[V]) *ConflictUpdate[Q] {
	return q.setExpr(colMeta(col), expr)
}
func (q *ConflictUpdate[Q]) Where(conds ...BoolExpr) *ConflictUpdate[Q] {
	return with(q, func(clone *ConflictUpdate[Q]) {
		clone.clause.where = combineCond(" AND ", q.clause.where, joinConditions(" AND ", conds))
	})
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
	factories []slotFactory
}

func newReturning[R any](q writeQuery, fn func(*Row) R) *ReturningQuery[R] {
	plan := newPlan(fn)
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
	w.Append(query)
	scope := w.PushScope()
	if w.Dialect().Name() == "sqlite" {
		// SQLite RETURNING only allows unqualified column references of the modified table.
		unq := w.PushUnqualifiedColumns()
		w.WriteString(" RETURNING ")
		err := appendSQLList(w, q.columns)
		w.PopScope(unq)
		w.PopScope(scope)
		return err
	}
	q.query.registerTables(w)
	w.WriteString(" RETURNING ")
	err := appendSQLList(w, q.columns)
	w.PopScope(scope)
	return err
}
func (q *ReturningQuery[R]) ToSQL() (string, []any, error) {
	return compileWrite(q.query.writeInfo(), q)
}
func (q *ReturningQuery[R]) All(ctx context.Context) ([]R, error) { return readAll(ctx, q.read) }
func (q *ReturningQuery[R]) One(ctx context.Context) (R, error)   { return readOne(ctx, q.read) }
func (q *ReturningQuery[R]) Iter(ctx context.Context) iter.Seq2[R, error] {
	return readIter(ctx, q.read)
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
func (q *ReturningQuery[R]) readChunk(ctx context.Context, chunk ast.Node, yield func(R) bool, requireRow bool) error {
	b := q.query.writeInfo()
	sql, args, err := compileWrite(b, ast.NodeFunc(func(w *ast.Writer) error { return q.appendQuery(w, chunk) }))
	if err != nil {
		return err
	}
	exec, inTx := b.client.resolveExecutor(ctx)
	if exec == nil {
		return ErrNoExecutor
	}
	return scanRows(ctx, b.client, exec, q.query.writeOp(), b.table, sql, args, inTx, q.factories, q.fn, yield, requireRow)
}

func (s *insertState) setConflict(c conflictClause) {
	s.conflict = &c
	if s.err == nil {
		s.err = c.err
	}
}
func (q *InsertQuery) withConflict(c conflictClause) *InsertQuery {
	return with(q, func(n *InsertQuery) { n.setConflict(c) })
}
func (q *InsertQuery) OnConflict(cols ...ColumnRef) *ConflictBuilder[*InsertQuery] {
	return newConflict(q, cols, "", false)
}
func (q *InsertQuery) OnConflictConstraint(name string) *ConflictBuilder[*InsertQuery] {
	return newConflict(q, nil, name, true)
}

func (q *BatchInsertQuery) withConflict(c conflictClause) *BatchInsertQuery {
	return with(q, func(n *BatchInsertQuery) { n.setConflict(c) })
}
func (q *BatchInsertQuery) OnConflict(cols ...ColumnRef) *ConflictBuilder[*BatchInsertQuery] {
	return newConflict(q, cols, "", false)
}
func (q *BatchInsertQuery) OnConflictConstraint(name string) *ConflictBuilder[*BatchInsertQuery] {
	return newConflict(q, nil, name, true)
}

func (q *InsertFromQuery) withConflict(c conflictClause) *InsertFromQuery {
	return with(q, func(n *InsertFromQuery) { n.setConflict(c) })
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
