package deform

import (
	"context"
	"fmt"
	"iter"
	"strings"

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

// Excluded references the proposed conflicting row's column value inside an
// ON CONFLICT DO UPDATE / ON DUPLICATE KEY UPDATE expression or predicate.
func Excluded[V any](col WritableCol[V]) ScalarExpr[V] {
	m := writableColMeta(col)
	if m == nil || m.name == "" {
		return ScalarExpr[V]{node: errorNode{err: errUninitializedCol}}
	}
	return ScalarExpr[V]{node: excludedValue{col: m}}
}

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
	pg := w.Dialect().Name() == "postgresql"
	mysql := w.Dialect().Name() == "mysql"
	if (c.named && !pg) || (mysql && (!isNoOp(c.indexWhere) || !isNoOp(c.where))) {
		return ErrUnsupportedByDialect
	}
	if c.update && c.setLen == 0 {
		return ErrEmptyUpdateSet
	}
	if c.update && (pg || w.Dialect().Name() == "sqlite") && !c.named && len(c.cols) == 0 {
		return ErrUnsupportedByDialect
	}
	if mysql {
		if c.update && !fromSelect && !w.Dialect().MySQLUseLegacyValues() {
			w.WriteString(" AS ")
			w.WriteValidatedIdent("_excluded")
		}
		w.WriteString(" ON DUPLICATE KEY UPDATE ")
		if !c.update {
			col := firstCol
			if len(c.cols) > 0 {
				col = c.cols[0].columnMeta()
			}
			if col == nil {
				return fmt.Errorf("deform: conflict DO NOTHING requires a target column on mysql")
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
			w.WriteValidatedIdent(c.constraint)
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

// collectSetLinks collects reverse-linked assignments into insertion order,
// deduplicating repeated column writes with last-write-wins at first position.
func collectSetLinks(head *setLink, n int, stackBuf *[16]*setLink) []*setLink {
	if n <= 0 {
		return nil
	}
	var links []*setLink
	if n <= len(stackBuf) {
		links = stackBuf[:n]
	} else {
		links = make([]*setLink, n)
	}
	for i, cur := n-1, head; cur != nil; i, cur = i-1, cur.prev {
		links[i] = cur
	}
	if n <= 1 {
		return links
	}
	out := 0
	if n <= 16 {
		for i := 0; i < n; i++ {
			cur := links[i]
			name := cur.col.name
			dup := false
			for j := 0; j < out; j++ {
				if links[j].col.name == name {
					links[j] = cur
					dup = true
					break
				}
			}
			if !dup {
				links[out] = cur
				out++
			}
		}
		return links[:out]
	}
	seen := make(map[string]int, n)
	for i := 0; i < n; i++ {
		cur := links[i]
		if idx, exists := seen[cur.col.name]; exists {
			links[idx] = cur
			continue
		}
		seen[cur.col.name] = out
		links[out] = cur
		out++
	}
	return links[:out]
}

func appendSetLinks(w *ast.Writer, head *setLink, n int, qualified, fromSelect bool) error {
	var stackBuf [16]*setLink
	links := collectSetLinks(head, n, &stackBuf)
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
			w.Check(appendNode(w, expr))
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
	if any(q) == nil || q.isNil() {
		return &ConflictBuilder[Q]{query: q, clause: conflictClause{err: errNilQuery}}
	}
	base := q.writeInfo()
	err := base.err
	if err == nil && base.client != nil && base.client.err != nil {
		err = base.client.err
	}
	clause := conflictClause{cols: append(ast.CloneSlice([]ColumnRef(nil)), cols...), constraint: name, named: named, err: err}
	if clause.err == nil && named {
		if strings.IndexByte(name, 0) >= 0 {
			clause.err = errNULIdentifier
		} else if strings.TrimSpace(name) == "" {
			clause.err = fmt.Errorf("deform: conflict constraint name must be nonempty")
		}
	}
	if clause.err == nil {
		for _, col := range cols {
			if err := base.checkColumn(col); err != nil {
				clause.err = err
				break
			}
		}
	}
	return &ConflictBuilder[Q]{query: q, clause: clause}
}
func (b *ConflictBuilder[Q]) IndexWhere(cond BoolExpr) *ConflictBuilder[Q] {
	if b == nil {
		return &ConflictBuilder[Q]{clause: conflictClause{err: errNilQuery}}
	}
	return with(b, func(clone *ConflictBuilder[Q]) {
		clone.clause.indexWhere = combineCond(" AND ", b.clause.indexWhere, cond)
	})
}
func (b *ConflictBuilder[Q]) DoNothing() Q {
	if b == nil {
		var zero Q
		return zero
	}
	return b.query.withConflict(b.clause)
}
func (b *ConflictBuilder[Q]) DoUpdate() *ConflictUpdate[Q] {
	if b == nil {
		return &ConflictUpdate[Q]{clause: conflictClause{err: errNilQuery}}
	}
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
	if q == nil {
		return &ConflictUpdate[Q]{clause: conflictClause{err: errNilQuery}}
	}
	clone := *q
	if clone.clause.err != nil {
		return &clone
	}
	if any(q.query) == nil || q.query.isNil() {
		clone.clause.err = errNilQuery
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
	if q == nil {
		return &ConflictUpdate[Q]{clause: conflictClause{err: errNilQuery}}
	}
	clone := *q
	if clone.clause.err != nil {
		return &clone
	}
	if any(q.query) == nil || q.query.isNil() {
		clone.clause.err = errNilQuery
		return &clone
	}
	if expr == nil {
		clone.clause.err = fmt.Errorf("deform: assignment requires an expression")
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
	return q.setVal(writableColMeta(col), val)
}
func (q *ConflictUpdate[Q]) SetOpt[V any](col WritableCol[V], ptr *V) *ConflictUpdate[Q] {
	if q == nil {
		return &ConflictUpdate[Q]{clause: conflictClause{err: errNilQuery}}
	}
	if ptr != nil {
		return q.setVal(writableColMeta(col), *ptr)
	}
	clone := *q
	if clone.clause.err == nil {
		if any(q.query) == nil || q.query.isNil() {
			clone.clause.err = errNilQuery
		} else {
			clone.clause.err = q.query.writeInfo().checkMeta(writableColMeta(col))
		}
	}
	return &clone
}
func (q *ConflictUpdate[Q]) SetNull(col NullableCol) *ConflictUpdate[Q] {
	return q.setExpr(colMeta(col), nullValue())
}
func (q *ConflictUpdate[Q]) SetPtr[V any](col NullableTypedCol[V], ptr *V) *ConflictUpdate[Q] {
	if ptr == nil {
		return q.setExpr(writableColMeta(col), nullValue())
	}
	return q.setVal(writableColMeta(col), *ptr)
}
func (q *ConflictUpdate[Q]) SetJSON[T any](col JSONCol[T], val T) *ConflictUpdate[Q] {
	return q.setVal(col.meta, NewJSON(val))
}
func (q *ConflictUpdate[Q]) SetExcluded(col ColumnRef) *ConflictUpdate[Q] {
	m := colMeta(col)
	return q.setExpr(m, excludedValue{m})
}
func (q *ConflictUpdate[Q]) SetExpr[V any](col WritableCol[V], expr Expr[V]) *ConflictUpdate[Q] {
	if q == nil {
		return &ConflictUpdate[Q]{clause: conflictClause{err: errNilQuery}}
	}
	unwrapped, err := unwrapExpr(expr)
	if err != nil {
		clone := *q
		if clone.clause.err == nil {
			clone.clause.err = err
		}
		return &clone
	}
	return q.setExpr(writableColMeta(col), unwrapped)
}
func (q *ConflictUpdate[Q]) Where(conds ...BoolExpr) *ConflictUpdate[Q] {
	if q == nil {
		return &ConflictUpdate[Q]{clause: conflictClause{err: errNilQuery}}
	}
	return with(q, func(clone *ConflictUpdate[Q]) {
		clone.clause.where = combineCond(" AND ", q.clause.where, joinConditions(" AND ", conds))
	})
}
func (q *ConflictUpdate[Q]) Done() Q {
	if q == nil {
		var zero Q
		return zero
	}
	if any(q.query) == nil || q.query.isNil() {
		return q.query
	}
	return q.query.withConflict(q.clause)
}
func (q *ConflictUpdate[Q]) ToSQL() (string, []any, error) {
	if q == nil {
		return "", nil, errNilQuery
	}
	if q.clause.err != nil {
		return "", nil, q.clause.err
	}
	query := q.Done()
	if any(query) == nil || query.isNil() {
		return "", nil, errNilQuery
	}
	return compileWrite(query.writeInfo(), query)
}
func (q *ConflictUpdate[Q]) Exec(ctx context.Context) (Result, error) {
	if q == nil {
		return zeroResult{}, errNilQuery
	}
	if q.clause.err != nil {
		return zeroResult{}, q.clause.err
	}
	query := q.Done()
	if any(query) == nil || query.isNil() {
		return zeroResult{}, errNilQuery
	}
	return execWrite(ctx, query)
}
func (q *ConflictUpdate[Q]) Returning[R any](fn func(*Row) R) *ReturningQuery[R] {
	if q == nil {
		return &ReturningQuery[R]{err: errNilQuery}
	}
	if q.clause.err != nil {
		return &ReturningQuery[R]{err: q.clause.err}
	}
	return newReturning(q.Done(), fn)
}
func (q *ConflictUpdate[Q]) ReturningCol[V any](expr Expr[V]) *ReturningQuery[V] {
	return q.Returning(func(r *Row) V { return r.read[V](unwrapExprNode(expr)) })
}
func (q *ConflictUpdate[Q]) ReturningWith[R any](fn func(*Row) R, oldAlias, newAlias string) *ReturningQuery[R] {
	if q == nil {
		return &ReturningQuery[R]{err: errNilQuery}
	}
	if q.clause.err != nil {
		return &ReturningQuery[R]{err: q.clause.err}
	}
	return newReturningWith(q.Done(), fn, oldAlias, newAlias)
}

// ReturningQuery uses the same typed plan and scan slots as SELECT.
type ReturningQuery[R any] struct {
	query         writeQuery
	fn            func(*Row) R
	columns       []ast.Node
	factories     []slotFactory
	returningWith bool
	oldAlias      string
	newAlias      string
	err           error
}

func newReturning[R any](q writeQuery, fn func(*Row) R) *ReturningQuery[R] {
	if q == nil || q.isNil() {
		return &ReturningQuery[R]{err: errNilQuery}
	}
	plan := newPlan(fn)
	if plan.err != nil {
		return &ReturningQuery[R]{query: q, err: plan.err}
	}
	return &ReturningQuery[R]{query: q, fn: fn, columns: ast.CloneSlice(plan.exprs), factories: ast.CloneSlice(plan.factories)}
}
func newReturningWith[R any](q writeQuery, fn func(*Row) R, oldAlias, newAlias string) *ReturningQuery[R] {
	rq := newReturning(q, fn)
	if rq.err == nil {
		if err := validateOptionalIdent(oldAlias); err != nil {
			rq.err = err
		} else if err := validateOptionalIdent(newAlias); err != nil {
			rq.err = err
		} else if oldAlias != "" && oldAlias == newAlias {
			rq.err = fmt.Errorf("deform: RETURNING WITH OLD and NEW aliases must differ")
		}
	}
	rq.returningWith = true
	rq.oldAlias = oldAlias
	rq.newAlias = newAlias
	return rq
}
func (q *ReturningQuery[R]) AppendSQL(w *ast.Writer) error {
	if q == nil {
		return errNilQuery
	}
	if q.err != nil {
		return q.err
	}
	return q.appendQuery(w, q.query)
}
func (q *ReturningQuery[R]) appendQuery(w *ast.Writer, query ast.Node) error {
	if q.err != nil {
		return q.err
	}
	if !w.Dialect().SupportsReturning() {
		return ErrUnsupportedByDialect
	}
	if q.returningWith && w.Dialect().Name() != "postgresql" {
		return ErrUnsupportedByDialect
	}
	if len(q.columns) == 0 {
		return fmt.Errorf("deform: RETURNING requires a projection")
	}
	w.Check(appendNode(w, query))
	scope := w.PushScope()
	if w.Dialect().Name() == "sqlite" {
		// SQLite RETURNING only allows unqualified column references of the modified table.
		unq := w.PushUnqualifiedColumns()
		w.WriteString(" RETURNING ")
		err := appendProjection(w, q.columns)
		w.PopScope(unq)
		w.PopScope(scope)
		return err
	}
	q.query.registerTables(w)
	w.WriteString(" RETURNING ")
	if q.returningWith && (q.oldAlias != "" || q.newAlias != "") {
		w.WriteString("WITH (")
		if q.oldAlias != "" {
			w.WriteString("OLD AS ")
			w.WriteValidatedIdent(q.oldAlias)
		}
		if q.oldAlias != "" && q.newAlias != "" {
			w.WriteString(", ")
		}
		if q.newAlias != "" {
			w.WriteString("NEW AS ")
			w.WriteValidatedIdent(q.newAlias)
		}
		w.WriteString(") ")
	}
	cols := q.columns
	if w.Dialect().Name() == "postgresql" {
		cols = typedColumns(cols, nil)
	}
	err := appendProjection(w, cols)
	w.PopScope(scope)
	return err
}
func (q *ReturningQuery[R]) prepareReturningChunks() (writeBase, []ast.Node, error) {
	if q == nil {
		return writeBase{}, nil, errNilQuery
	}
	if q.err != nil {
		return writeBase{}, nil, q.err
	}
	b := q.query.writeInfo()
	if b.client == nil || b.client.dialect == nil {
		return writeBase{}, nil, fmt.Errorf("deform: query has no dialect configured")
	}
	if !b.client.dialect.SupportsReturning() {
		return writeBase{}, nil, ErrUnsupportedByDialect
	}
	if q.returningWith && b.client.dialect.Name() != "postgresql" {
		return writeBase{}, nil, ErrUnsupportedByDialect
	}
	chunks, err := q.query.writeChunks()
	if err != nil {
		return writeBase{}, nil, err
	}
	return b, chunks, nil
}

func (q *ReturningQuery[R]) ToSQL() (string, []any, error) {
	b, chunks, err := q.prepareReturningChunks()
	if err != nil {
		return "", nil, err
	}
	if len(chunks) == 0 {
		return compileWrite(b, q)
	}
	if len(chunks) > 1 {
		return "", nil, fmt.Errorf("deform: returning query spans %d chunks; use All/Iter or ToSQLChunks", len(chunks))
	}
	return compileWrite(b, ast.NodeFunc(func(w *ast.Writer) error { return q.appendQuery(w, chunks[0]) }))
}
func (q *ReturningQuery[R]) ToSQLChunks() ([]SQLChunk, error) {
	b, chunks, err := q.prepareReturningChunks()
	if err != nil {
		return nil, err
	}
	out := make([]SQLChunk, len(chunks))
	for i, chunk := range chunks {
		sql, args, err := compileWrite(b, ast.NodeFunc(func(w *ast.Writer) error { return q.appendQuery(w, chunk) }))
		if err != nil {
			return nil, err
		}
		out[i] = SQLChunk{SQL: sql, Args: args}
	}
	return out, nil
}
func (q *ReturningQuery[R]) All(ctx context.Context) ([]R, error) { return readAll(ctx, q.read) }
func (q *ReturningQuery[R]) One(ctx context.Context) (R, error)   { return readOne(ctx, q.read) }

// OneOrNil returns (zero, false, nil) when the RETURNING query yields no rows.
func (q *ReturningQuery[R]) OneOrNil(ctx context.Context) (R, bool, error) {
	return oneOrNil(q.One(ctx))
}
func (q *ReturningQuery[R]) Iter(ctx context.Context) iter.Seq2[R, error] {
	return readIter(ctx, q.read)
}
func (q *ReturningQuery[R]) read(ctx context.Context, yield func(R) bool, requireRow bool) error {
	if ctx == nil {
		return errNilContext
	}
	if q == nil {
		return errNilQuery
	}
	if q.err != nil {
		return q.err
	}
	b := q.query.writeInfo()
	if b.err != nil {
		return b.err
	}
	if b.client == nil {
		return ErrNoExecutor
	}
	if b.client.err != nil {
		return b.client.err
	}
	if b.client.dialect == nil {
		return fmt.Errorf("deform: query has no dialect configured")
	}
	if !b.client.dialect.SupportsReturning() {
		return ErrUnsupportedByDialect
	}
	if q.returningWith && b.client.dialect.Name() != "postgresql" {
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
	exec, root, inTx, err := b.client.resolveExec(ctx, accessWrite)
	if err != nil {
		return err
	}
	return scanRows(ctx, b.client, exec, root, q.query.writeOp(), b.table, sql, args, inTx, q.factories, q.columns, q.fn, yield, requireRow)
}

func (s *insertState) setConflict(c conflictClause) {
	s.conflict = &c
	if s.err == nil {
		s.err = c.err
	}
}
func (q *InsertQuery) withConflict(c conflictClause) *InsertQuery {
	if q == nil {
		return errNilInsertQuery
	}
	return with(q, func(n *InsertQuery) { n.setConflict(c) })
}
func (q *InsertQuery) OnConflict(cols ...ColumnRef) *ConflictBuilder[*InsertQuery] {
	return newConflict(q, cols, "", false)
}
func (q *InsertQuery) OnConflictConstraint(name string) *ConflictBuilder[*InsertQuery] {
	return newConflict(q, nil, name, true)
}

func (q *BatchInsertQuery) withConflict(c conflictClause) *BatchInsertQuery {
	if q == nil {
		return nilBatchInsertQuery()
	}
	return with(q, func(n *BatchInsertQuery) { n.setConflict(c) })
}
func (q *BatchInsertQuery) OnConflict(cols ...ColumnRef) *ConflictBuilder[*BatchInsertQuery] {
	return newConflict(q, cols, "", false)
}
func (q *BatchInsertQuery) OnConflictConstraint(name string) *ConflictBuilder[*BatchInsertQuery] {
	return newConflict(q, nil, name, true)
}

func (q *InsertFromQuery) withConflict(c conflictClause) *InsertFromQuery {
	if q == nil {
		return nilInsertFromQuery()
	}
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
	return q.Returning(func(r *Row) V { return r.read[V](unwrapExprNode(expr)) })
}
func (q *InsertQuery) ReturningWith[R any](fn func(*Row) R, oldAlias, newAlias string) *ReturningQuery[R] {
	return newReturningWith(q, fn, oldAlias, newAlias)
}

func (q *BatchInsertQuery) Returning[R any](fn func(*Row) R) *ReturningQuery[R] {
	return newReturning(q, fn)
}
func (q *BatchInsertQuery) ReturningCol[V any](expr Expr[V]) *ReturningQuery[V] {
	return q.Returning(func(r *Row) V { return r.read[V](unwrapExprNode(expr)) })
}
func (q *BatchInsertQuery) ReturningWith[R any](fn func(*Row) R, oldAlias, newAlias string) *ReturningQuery[R] {
	return newReturningWith(q, fn, oldAlias, newAlias)
}

func (q *InsertFromQuery) Returning[R any](fn func(*Row) R) *ReturningQuery[R] {
	return newReturning(q, fn)
}
func (q *InsertFromQuery) ReturningCol[V any](expr Expr[V]) *ReturningQuery[V] {
	return q.Returning(func(r *Row) V { return r.read[V](unwrapExprNode(expr)) })
}
func (q *InsertFromQuery) ReturningWith[R any](fn func(*Row) R, oldAlias, newAlias string) *ReturningQuery[R] {
	return newReturningWith(q, fn, oldAlias, newAlias)
}

func (q *UpdateQuery) Returning[R any](fn func(*Row) R) *ReturningQuery[R] {
	return newReturning(q, fn)
}
func (q *UpdateQuery) ReturningCol[V any](expr Expr[V]) *ReturningQuery[V] {
	return q.Returning(func(r *Row) V { return r.read[V](unwrapExprNode(expr)) })
}
func (q *UpdateQuery) ReturningWith[R any](fn func(*Row) R, oldAlias, newAlias string) *ReturningQuery[R] {
	return newReturningWith(q, fn, oldAlias, newAlias)
}

func (q *DeleteQuery) Returning[R any](fn func(*Row) R) *ReturningQuery[R] {
	return newReturning(q, fn)
}
func (q *DeleteQuery) ReturningCol[V any](expr Expr[V]) *ReturningQuery[V] {
	return q.Returning(func(r *Row) V { return r.read[V](unwrapExprNode(expr)) })
}
func (q *DeleteQuery) ReturningWith[R any](fn func(*Row) R, oldAlias, newAlias string) *ReturningQuery[R] {
	return newReturningWith(q, fn, oldAlias, newAlias)
}
