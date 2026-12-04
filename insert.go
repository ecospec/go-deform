package deform

import (
	"context"
	"fmt"

	"github.com/go-deform/deform/internal/ast"
)

// WritableCol retains the column's value type at assignment sites.
type WritableCol[V any] interface {
	Expr[V]
	columnInfo() columnMeta
}
type ColumnRef interface {
	ast.Node
	columnInfo() columnMeta
}

// NullableCol excludes non-nullable Col values at compile time.
type NullableCol interface {
	ColumnRef
	nullableCol()
}

type writeBase struct {
	client    *Client
	table     TableSource
	ctes      []WithSource
	operation OperationKind
	err       error
}

func (c *Client) newWrite(table TableSource, op OperationKind) writeBase {
	return writeBase{client: c, table: table, ctes: ast.CloneSlice(c.withCTEs), operation: op}
}
func (b writeBase) writeInfo() writeBase { return b }
func (b writeBase) checkColumn(col ColumnRef) error {
	if b.err != nil {
		return b.err
	}
	if col == nil || b.table == nil || col.columnInfo().handle != b.table.TableHandle() {
		return ErrForeignColumn
	}
	return nil
}

type writeQuery interface {
	ast.Node
	writeInfo() writeBase
	writeChunks() ([]ast.Node, error)
	registerTables(*ast.Writer)
}

func compileWrite(b writeBase, node ast.Node) (string, []any, error) {
	if b.client == nil || b.client.dialect == nil {
		return "", nil, fmt.Errorf("deform: query has no dialect configured")
	}
	return ast.CompileWithSchema(b.client.dialect, b.client.schemaOverride, node)
}
func (b writeBase) hookInfo(sql string, args []any, inTx bool) *HookInfo {
	var schema, table string
	if b.table != nil {
		ident := b.table.TableAST()
		schema, table = ident.Schema, ident.Name
		if !ident.SchemaExplicit && b.client.schemaOverride != "" {
			schema = b.client.schemaOverride
		}
	}
	return &HookInfo{Operation: b.operation, Dialect: b.client.dialect.Name(), Schema: schema, Table: table, SQL: sql, Args: args, InTx: inTx}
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
		callCtx, after := runHooks(ctx, b.client.hooks, b.hookInfo(sql, args, inTx))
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
		after(HookResult{Rows: n, Err: err})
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
	if len(q.cols) == 0 || (q.source == nil && len(q.rows) == 0) {
		return ErrEmptyValues
	}
	mysql := w.Dialect().Name() == "mysql"
	if mysql && len(q.ctes) > 0 && q.source == nil {
		return ErrUnsupportedByDialect
	}
	defer w.PushScope()()
	if !mysql {
		if err := appendCTEs(w, q.ctes); err != nil {
			return err
		}
	}
	q.registerTables(w)
	w.WriteString("INSERT INTO ")
	if err := q.table.AppendTableSQL(w); err != nil {
		return err
	}
	w.WriteString(" (")
	for i, col := range q.cols {
		if err := q.checkColumn(col); err != nil {
			return err
		}
		if i > 0 {
			w.WriteString(", ")
		}
		w.Dialect().WriteIdent(w, col.columnInfo().name)
	}
	w.WriteString(") ")
	if q.source != nil {
		// SQLite otherwise parses ON CONFLICT as a SELECT join's ON clause.
		wrap := q.conflict != nil && w.Dialect().Name() == "sqlite"
		if mysql && len(q.ctes) > 0 {
			if err := appendCTEs(w, q.ctes); err != nil {
				return err
			}
		}
		if wrap {
			w.WriteString("SELECT * FROM (")
		}
		if err := q.source.AppendSQL(w); err != nil {
			return err
		}
		if wrap {
			w.WriteString(") AS ")
			w.Dialect().WriteIdent(w, "_deform_insert")
			w.WriteString(" WHERE 1 = 1")
		}
	} else {
		w.WriteString("VALUES ")
		for i, row := range q.rows {
			if len(row) != len(q.cols) {
				return fmt.Errorf("deform: batch rows must write identical columns in the same order")
			}
			if i > 0 {
				w.WriteString(", ")
			}
			w.WriteByte('(')
			if err := appendSQLList(w, row); err != nil {
				return err
			}
			w.WriteByte(')')
		}
	}
	if q.conflict != nil {
		return q.conflict.appendSQL(w, q.cols, q.source != nil)
	}
	return nil
}

// InsertQuery is an immutable single-row INSERT.
type InsertQuery struct{ insertState }

func (c *Client) Insert(table TableSource) *InsertQuery {
	return &InsertQuery{writeBase: c.newWrite(table, OpInsert)}
}
func (q *InsertQuery) set(col ColumnRef, expr ast.Node) *InsertQuery {
	clone := *q
	clone.err = q.checkColumn(col)
	if clone.err != nil {
		return &clone
	}
	clone.cols = append(ast.CloneSlice(q.cols), col)
	var values []ast.Node
	if len(q.rows) > 0 {
		values = q.rows[0]
	}
	clone.rows = [][]ast.Node{append(ast.CloneSlice(values), expr)}
	return &clone
}
func (q *InsertQuery) Set[V any](col WritableCol[V], val V) *InsertQuery { return q.set(col, Val(val)) }
func (q *InsertQuery) SetOpt[V any](col WritableCol[V], ptr *V) *InsertQuery {
	if ptr != nil {
		return q.Set(col, *ptr)
	}
	clone := *q
	clone.err = q.checkColumn(col)
	return &clone
}
func (q *InsertQuery) SetNull(col NullableCol) *InsertQuery { return q.set(col, nullValue()) }
func (q *InsertQuery) SetJSON[T any](col JSONCol[T], val T) *InsertQuery {
	return q.Set(col, NewJSON(val))
}
func (q *InsertQuery) SetExpr[V any](col WritableCol[V], expr Expr[V]) *InsertQuery {
	return q.set(col, expr)
}
func nullValue() ast.Node {
	return ast.NodeFunc(func(w *ast.Writer) error { w.WriteString("NULL"); return nil })
}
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
	w.cols = append(ast.CloneSlice(w.cols), col)
	w.values = append(ast.CloneSlice(w.values), expr)
}
func (w *RowWriter) Set[V any](col WritableCol[V], val V) { w.set(col, Val(val)) }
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
	q := &BatchInsertQuery{writeBase: c.newWrite(table, OpInsert), rows: make([][]ast.Node, len(items))}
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
	return &InsertFromQuery{writeBase: c.newWrite(table, OpInsert)}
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
	clone := *q
	clone.source = src
	return &clone
}
func (q *InsertFromQuery) ToSQL() (string, []any, error)            { return compileWrite(q.writeBase, q) }
func (q *InsertFromQuery) Exec(ctx context.Context) (Result, error) { return execWrite(ctx, q) }
