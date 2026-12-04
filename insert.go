package deform

import (
	"context"
	"fmt"

	"github.com/ecospec/go-deform/internal/ast"
)

// WritableCol retains the column's value type at assignment sites.
type WritableCol[V any] interface {
	Expr[V]
	columnInfo() columnMeta
	columnMeta() *columnMeta
}
type ColumnRef interface {
	ast.Node
	columnInfo() columnMeta
	columnMeta() *columnMeta
}

// NullableCol excludes non-nullable Col values at compile time.
type NullableCol interface {
	ColumnRef
	nullableCol()
}

func colMeta(col ColumnRef) *columnMeta {
	if col == nil {
		return nil
	}
	return col.columnMeta()
}

type writeBase struct {
	client *Client
	table  TableSource
	err    error
}

func (c *Client) newWrite(table TableSource) writeBase {
	return writeBase{client: c, table: normalizeSource(table)}
}
func (b writeBase) ctes() []WithSource {
	if b.client == nil {
		return nil
	}
	return b.client.withCTEs
}
func (b writeBase) writeInfo() writeBase { return b }
func (b writeBase) checkMeta(m *columnMeta) error {
	if b.err != nil {
		return b.err
	}
	tm, ok := b.table.(*tableMeta)
	if m == nil || !ok || m.handle != tm.handle {
		return ErrForeignColumn
	}
	return nil
}
func (b writeBase) checkColumn(col ColumnRef) error {
	return b.checkMeta(colMeta(col))
}

type writeQuery interface {
	ast.Node
	writeInfo() writeBase
	writeOp() OperationKind
	writeChunks() ([]ast.Node, error)
	registerTables(*ast.Writer)
}

func compileWrite(b writeBase, node ast.Node) (string, []any, error) {
	if b.client == nil || b.client.dialect == nil {
		return "", nil, fmt.Errorf("deform: query has no dialect configured")
	}
	return ast.CompileWithSchema(b.client.dialect, b.client.schemaOverride, node)
}

type zeroResult struct{}

func (zeroResult) LastInsertId() (int64, error) { return 0, nil }
func (zeroResult) RowsAffected() (int64, error) { return 0, nil }

type affectedResult int64

func (affectedResult) LastInsertId() (int64, error)   { return 0, nil }
func (r affectedResult) RowsAffected() (int64, error) { return int64(r), nil }

func execWrite(ctx context.Context, q writeQuery) (Result, error) {
	chunks, err := q.writeChunks()
	if err != nil {
		return zeroResult{}, err
	}
	if len(chunks) == 0 {
		return zeroResult{}, nil
	}
	b := q.writeInfo()
	var total int64
	for _, chunk := range chunks {
		sql, args, err := compileWrite(b, chunk)
		if err != nil {
			return affectedResult(total), err
		}
		exec, inTx := b.client.resolveExecutor(ctx)
		if exec == nil {
			return affectedResult(total), ErrNoExecutor
		}
		callCtx := ctx
		var after func(HookResult)
		if len(b.client.hooks) > 0 {
			callCtx, after = runHooks(ctx, b.client.hooks, newHookInfo(b.client, q.writeOp(), b.table, sql, args, inTx))
		}
		result, err := exec.ExecContext(callCtx, sql, args...)
		var n int64
		if err == nil {
			if result == nil {
				err = fmt.Errorf("deform: executor returned a nil result")
			} else {
				n, err = result.RowsAffected()
			}
		}
		total += n
		if after != nil {
			after(HookResult{Rows: n, Err: err})
		}
		if err != nil {
			return affectedResult(total), err
		}
		if len(chunks) == 1 {
			return result, nil
		}
	}
	return affectedResult(total), nil
}

type insertState struct {
	writeBase
	head     *setLink // reverse-linked assignments for single-row InsertQuery
	setLen   int
	cols     []ColumnRef
	rows     [][]ast.Node
	source   ast.Node
	conflict *conflictClause
}

func (q *insertState) writeChunks() ([]ast.Node, error) {
	if q.err != nil {
		return nil, q.err
	}
	return []ast.Node{q}, nil
}
func (q *insertState) writeOp() OperationKind { return OpInsert }
func (q *insertState) registerTables(w *ast.Writer) {
	if q.table != nil {
		w.RegisterTable(q.table.TableAST())
	}
}
func (q *insertState) AppendSQL(w *ast.Writer) error {
	if q.err != nil {
		return q.err
	}
	if q.table == nil {
		return fmt.Errorf("deform: INSERT requires a target table")
	}
	if q.head == nil && (len(q.cols) == 0 || (q.source == nil && len(q.rows) == 0)) {
		return ErrEmptyValues
	}
	ctes := q.ctes()
	mysql := w.Dialect().Name() == "mysql"
	if mysql && len(ctes) > 0 && q.source == nil {
		return ErrUnsupportedByDialect
	}
	scope := w.PushScope()
	if !mysql {
		w.Check(appendCTEs(w, ctes))
	}
	q.registerTables(w)
	w.WriteString("INSERT INTO ")
	w.Check(q.table.AppendTableSQL(w))
	if q.head != nil {
		var linkBuf [16]*setLink
		links := linkBuf[:q.setLen]
		if q.setLen > len(linkBuf) {
			links = make([]*setLink, q.setLen)
		}
		for i, cur := q.setLen-1, q.head; cur != nil; i, cur = i-1, cur.prev {
			links[i] = cur
		}
		w.WriteString(" (")
		for i, link := range links {
			if i > 0 {
				w.WriteString(", ")
			}
			link.col.writeName(w)
		}
		w.WriteString(") VALUES (")
		for i, link := range links {
			if i > 0 {
				w.WriteString(", ")
			}
			if !link.isExpr {
				w.AddArg(link.rhs)
			} else if expr, ok := link.rhs.(ast.Node); ok && expr != nil {
				w.Append(expr)
			} else {
				w.PopScope(scope)
				return fmt.Errorf("deform: assignment requires an expression")
			}
		}
		w.WriteByte(')')
		var err error
		if q.conflict != nil {
			err = q.conflict.appendSQL(w, links[0].col, false)
		}
		w.PopScope(scope)
		return err
	}
	w.WriteString(" (")
	for i, col := range q.cols {
		if err := q.checkColumn(col); err != nil {
			w.PopScope(scope)
			return err
		}
		if i > 0 {
			w.WriteString(", ")
		}
		col.columnMeta().writeName(w)
	}
	w.WriteString(") ")
	if q.source != nil {
		// SQLite otherwise parses ON CONFLICT as a SELECT join's ON clause.
		wrap := q.conflict != nil && w.Dialect().Name() == "sqlite"
		if mysql && len(ctes) > 0 {
			w.Check(appendCTEs(w, ctes))
		}
		if wrap {
			w.WriteString("SELECT * FROM (")
		}
		w.Append(q.source)
		if wrap {
			w.WriteString(") AS ")
			w.Dialect().WriteIdent(w, "_deform_insert")
			w.WriteString(" WHERE 1 = 1")
		}
	} else {
		w.WriteString("VALUES ")
		for i, row := range q.rows {
			if len(row) != len(q.cols) {
				w.PopScope(scope)
				return fmt.Errorf("deform: batch rows must write identical columns in the same order")
			}
			if i > 0 {
				w.WriteString(", ")
			}
			w.WriteByte('(')
			w.Check(appendSQLList(w, row))
			w.WriteByte(')')
		}
	}
	var err error
	if q.conflict != nil {
		err = q.conflict.appendSQL(w, q.cols[0].columnMeta(), q.source != nil)
	}
	w.PopScope(scope)
	return err
}

// InsertQuery is an immutable single-row INSERT.
type InsertQuery struct{ insertState }

func (c *Client) Insert(table TableSource) *InsertQuery {
	return &InsertQuery{insertState: insertState{writeBase: writeBase{client: c, table: normalizeSource(table)}}}
}
func (q *InsertQuery) setVal(col *columnMeta, val any) *InsertQuery {
	clone := *q
	if clone.err = q.checkMeta(col); clone.err == nil {
		clone.head = &setLink{prev: q.head, col: col, rhs: val}
		clone.setLen++
	}
	return &clone
}
func (q *InsertQuery) setExpr(col *columnMeta, expr ast.Node) *InsertQuery {
	clone := *q
	if clone.err = q.checkMeta(col); clone.err == nil {
		clone.head = &setLink{prev: q.head, col: col, rhs: expr, isExpr: true}
		clone.setLen++
	}
	return &clone
}
func (q *InsertQuery) Set[V any](col WritableCol[V], val V) *InsertQuery {
	return q.setVal(colMeta(col), val)
}
func (q *InsertQuery) SetOpt[V any](col WritableCol[V], ptr *V) *InsertQuery {
	if ptr != nil {
		return q.setVal(colMeta(col), *ptr)
	}
	clone := *q
	clone.err = q.checkMeta(colMeta(col))
	return &clone
}
func (q *InsertQuery) SetNull(col NullableCol) *InsertQuery {
	return q.setExpr(colMeta(col), nullValue())
}
func (q *InsertQuery) SetJSON[T any](col JSONCol[T], val T) *InsertQuery {
	return q.setVal(col.meta, NewJSON(val))
}
func (q *InsertQuery) SetExpr[V any](col WritableCol[V], expr Expr[V]) *InsertQuery {
	return q.setExpr(colMeta(col), expr)
}
func nullValue() ast.Node                                       { return staticSQL("NULL") }
func (q *InsertQuery) ToSQL() (string, []any, error)            { return compileWrite(q.writeBase, q) }
func (q *InsertQuery) Exec(ctx context.Context) (Result, error) { return execWrite(ctx, q) }

// RowWriter collects one batch row; each callback invocation gets a fresh writer.
type RowWriter struct {
	base   writeBase
	cols   []ColumnRef
	values []ast.Node
	err    error
}

func (w *RowWriter) set(col ColumnRef, expr ast.Node) {
	if w.err != nil {
		return
	}
	w.err = w.base.checkColumn(col)
	if w.err != nil {
		return
	}
	w.cols = append(w.cols, col)
	w.values = append(w.values, expr)
}
func (w *RowWriter) Set[V any](col WritableCol[V], val V) { w.set(col, Val(val).node) }
func (w *RowWriter) SetOpt[V any](col WritableCol[V], ptr *V) {
	if ptr == nil {
		w.set(col, nullValue())
	} else {
		w.Set(col, *ptr)
	}
}
func (w *RowWriter) SetNull(col NullableCol)                         { w.set(col, nullValue()) }
func (w *RowWriter) SetJSON[T any](col JSONCol[T], val T)            { w.Set(col, NewJSON(val)) }
func (w *RowWriter) SetExpr[V any](col WritableCol[V], expr Expr[V]) { w.set(col, expr) }

// BatchInsertQuery executes chunks on the current executor, without starting a transaction.
type BatchInsertQuery struct {
	insertState
	batchSize int
}

func (c *Client) InsertBatch[E any](table TableSource, items []E, fn func(E, *RowWriter)) *BatchInsertQuery {
	q := &BatchInsertQuery{insertState: insertState{writeBase: c.newWrite(table), rows: make([][]ast.Node, len(items))}}
	for i, item := range items {
		writer := &RowWriter{base: q.writeBase}
		fn(item, writer)
		if writer.err != nil {
			q.err = writer.err
			break
		}
		if i == 0 {
			q.cols = ast.CloneSlice(writer.cols)
		} else {
			if len(writer.cols) != len(q.cols) {
				q.err = fmt.Errorf("deform: batch rows must write identical columns in the same order")
				break
			}
			for j, col := range writer.cols {
				if col.columnInfo().name != q.cols[j].columnInfo().name {
					q.err = fmt.Errorf("deform: batch rows must write identical columns in the same order")
					break
				}
			}
		}
		if q.err != nil {
			break
		}
		q.rows[i] = ast.CloneSlice(writer.values)
	}
	return q
}
func (q *BatchInsertQuery) BatchSize(n int) *BatchInsertQuery {
	clone := *q
	clone.batchSize = n
	if n <= 0 && clone.err == nil {
		clone.err = fmt.Errorf("deform: batch size must be positive")
	}
	return &clone
}
func (q *BatchInsertQuery) writeChunks() ([]ast.Node, error) {
	if q.err != nil {
		return nil, q.err
	}
	if len(q.rows) == 0 {
		return nil, nil
	}
	size := q.batchSize
	if size == 0 {
		size = len(q.rows)
	}
	var chunks []ast.Node
	for start := 0; start < len(q.rows); {
		end := start + min(size, len(q.rows)-start)
		chunk := q.insertState
		chunk.rows = ast.CloneSlice(q.rows[start:end])
		chunks = append(chunks, &chunk)
		start = end
	}
	return chunks, nil
}
func (q *BatchInsertQuery) ToSQL() (string, []any, error)            { return compileWrite(q.writeBase, q) }
func (q *BatchInsertQuery) Exec(ctx context.Context) (Result, error) { return execWrite(ctx, q) }

// InsertFromQuery inserts a SELECT's projection into explicitly named columns.
type InsertFromQuery struct{ insertState }

func (c *Client) InsertFrom(table TableSource) *InsertFromQuery {
	return &InsertFromQuery{insertState: insertState{writeBase: c.newWrite(table)}}
}
func (q *InsertFromQuery) Cols(cols ...ColumnRef) *InsertFromQuery {
	clone := *q
	for _, col := range cols {
		if err := q.checkColumn(col); err != nil {
			clone.err = err
			return &clone
		}
	}
	clone.cols = append(ast.CloneSlice(q.cols), cols...)
	return &clone
}
func (q *InsertFromQuery) Query(src ast.Node) *InsertFromQuery {
	return with(q, func(clone *InsertFromQuery) { clone.source = src })
}
func (q *InsertFromQuery) ToSQL() (string, []any, error)            { return compileWrite(q.writeBase, q) }
func (q *InsertFromQuery) Exec(ctx context.Context) (Result, error) { return execWrite(ctx, q) }
