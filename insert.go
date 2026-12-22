package deform

import (
	"context"
	"fmt"
	"unique"

	"github.com/ecospec/go-deform/internal/ast"
)

// WritableCol retains the column's value type at assignment sites.
type WritableCol[V any] interface {
	Expr[V]
	columnInfo() columnMeta
	columnMeta() *columnMeta
}
type ColumnRef interface {
	Node
	columnInfo() columnMeta
	columnMeta() *columnMeta
}

// NullableCol excludes non-nullable Col values at compile time.
type NullableCol interface {
	ColumnRef
	nullableCol()
}

// NullableTypedCol is satisfied by NullCol[V] and JSONCol[T], excluding non-nullable Col[V].
type NullableTypedCol[V any] interface {
	WritableCol[V]
	nullableCol()
}

func colMeta(col ColumnRef) *columnMeta {
	if col == nil || isNilUnknown(col) {
		return nil
	}
	return col.columnMeta()
}

func writableColMeta[V any](col WritableCol[V]) *columnMeta {
	switch c := any(col).(type) {
	case nil:
		return nil
	case Col[V]:
		return c.meta
	case *Col[V]:
		if c == nil {
			return nil
		}
		return c.meta
	case NullCol[V]:
		return c.meta
	case *NullCol[V]:
		if c == nil {
			return nil
		}
		return c.meta
	}
	if isNilUnknown(col) {
		return nil
	}
	return col.columnMeta()
}

type writeBase struct {
	client *Client
	table  TableSource
	err    error
}

func (c *Client) newWrite(table TableSource, allowOnly bool) writeBase {
	norm := normalizeSource(table)
	var err error
	if norm != nil {
		switch norm.(type) {
		case *tableMeta:
		case *onlyTableSource:
			if !allowOnly {
				err = fmt.Errorf("deform: ONLY cannot be used as an INSERT target")
			}
		case *tableSampleSource:
			err = fmt.Errorf("deform: TABLESAMPLE cannot be used as a write target")
		default:
			err = fmt.Errorf("deform: write target must be a base table")
		}
	}
	return writeBase{client: c, table: norm, err: err}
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
	if b.client != nil && b.client.err != nil {
		return b.client.err
	}
	var zeroHandle unique.Handle[ast.TableIdent]
	if m == nil {
		return fmt.Errorf("%w: uninitialized column", ErrForeignColumn)
	}
	if b.table == nil || b.table.TableHandle() == zeroHandle {
		return fmt.Errorf("%w: column %q on uninitialized target table", ErrForeignColumn, m.name)
	}
	if m.handle != b.table.TableHandle() {
		target := b.table.TableAST()
		targetName := target.Name
		if target.Alias != "" {
			targetName = target.Alias
		}
		return fmt.Errorf("%w: column %q (table %q) does not belong to target %q", ErrForeignColumn, m.name, m.ident.Name, targetName)
	}
	return nil
}
func (b writeBase) checkColumn(col ColumnRef) error {
	return b.checkMeta(colMeta(col))
}

type writeQuery interface {
	ast.Node
	isNil() bool
	writeInfo() writeBase
	writeOp() OperationKind
	writeChunks() ([]ast.Node, error)
	registerTables(*ast.Writer)
}

func compileWrite(b writeBase, node ast.Node) (string, []any, error) {
	if b.err != nil {
		return "", nil, b.err
	}
	if b.client == nil {
		return "", nil, fmt.Errorf("deform: query has no dialect configured")
	}
	if b.client.err != nil {
		return "", nil, b.client.err
	}
	if b.client.dialect == nil {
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

func execWriteChunk(ctx context.Context, b writeBase, op OperationKind, sql string, args []any, exec Executor, root *txRoot, inTx bool) (Result, int64, error) {
	if err := root.acquire(); err != nil {
		return nil, 0, err
	}
	defer root.release()
	callCtx := ctx
	var after func(HookResult)
	if len(b.client.hooks) > 0 {
		callCtx, after = runHooks(ctx, b.client.hooks, newHookInfo(b.client, op, b.table, sql, args, inTx))
	}
	preCanceled := callCtx != nil && callCtx.Err() != nil
	result, err := exec.ExecContext(callCtx, sql, args...)
	if err != nil {
		root.observeExecErr(callCtx, err, preCanceled)
	}
	var n int64
	if err == nil {
		if result == nil {
			err = fmt.Errorf("deform: executor returned a nil result")
		} else {
			n, err = result.RowsAffected()
		}
	}
	if after != nil {
		after(HookResult{Rows: n, Err: err})
	}
	return result, n, err
}

func execWrite(ctx context.Context, q writeQuery) (Result, error) {
	if ctx == nil {
		return zeroResult{}, errNilContext
	}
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
		exec, root, inTx, err := b.client.resolveExec(ctx, accessWrite)
		if err != nil {
			return affectedResult(total), err
		}
		result, n, err := execWriteChunk(ctx, b, q.writeOp(), sql, args, exec, root, inTx)
		total += n
		if err != nil {
			return affectedResult(total), err
		}
		if len(chunks) == 1 {
			return result, nil
		}
	}
	return affectedResult(total), nil
}

// SQLChunk is a compiled SQL statement produced by a multi-chunk batch operation.
type SQLChunk struct {
	SQL  string
	Args []any
}

type defaultExpr struct{}

func (defaultExpr) AppendSQL(w *ast.Writer) error {
	if w.Dialect().Name() == "sqlite" {
		return ErrUnsupportedByDialect
	}
	w.WriteString("DEFAULT")
	return nil
}

func isDefaultNode(n ast.Node) bool {
	_, ok := n.(defaultExpr)
	return ok
}

type insertState struct {
	writeBase
	head          *setLink // reverse-linked assignments for single-row InsertQuery
	setLen        int
	cols          []ColumnRef
	rows          [][]ast.Node
	source        ast.Node
	conflict      *conflictClause
	defaultValues bool
	overriding    string
}

func (q *insertState) isNil() bool { return q == nil }
func (q *insertState) writeChunks() ([]ast.Node, error) {
	if q == nil {
		return nil, errNilQuery
	}
	if q.err != nil {
		return nil, q.err
	}
	if q.client != nil && q.client.err != nil {
		return nil, q.client.err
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
	if q == nil {
		return errNilQuery
	}
	if q.err != nil {
		return q.err
	}
	if q.table == nil {
		return fmt.Errorf("deform: INSERT requires a target table")
	}
	mysql := w.Dialect().Name() == "mysql"
	if mysql && q.table.TableAST().Alias != "" {
		return ErrUnsupportedByDialect
	}
	if q.overriding != "" && w.Dialect().Name() != "postgresql" {
		return ErrUnsupportedByDialect
	}
	if q.defaultValues && mysql {
		return ErrUnsupportedByDialect
	}
	allowDefaultValues := q.defaultValues || (len(q.cols) == 0 && len(q.rows) > 0 && q.source == nil)
	if q.head == nil && !allowDefaultValues && (len(q.cols) == 0 || (q.source == nil && len(q.rows) == 0)) {
		return ErrEmptyValues
	}
	ctes := q.ctes()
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
		links := collectSetLinks(q.head, q.setLen, &linkBuf)
		w.WriteString(" (")
		for i, link := range links {
			if i > 0 {
				w.WriteString(", ")
			}
			link.col.writeName(w)
		}
		w.WriteString(") ")
		if q.overriding != "" {
			w.WriteString(q.overriding)
			w.WriteByte(' ')
		}
		w.WriteString("VALUES (")
		for i, link := range links {
			if i > 0 {
				w.WriteString(", ")
			}
			if !link.isExpr {
				w.AddArg(link.rhs)
			} else if expr, ok := link.rhs.(ast.Node); ok && expr != nil {
				w.Check(appendNode(w, expr))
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
	if allowDefaultValues && len(q.cols) == 0 {
		if !q.defaultValues && w.Dialect().Name() != "sqlite" {
			w.PopScope(scope)
			return ErrEmptyValues
		}
		if q.overriding != "" {
			w.WriteByte(' ')
			w.WriteString(q.overriding)
		}
		w.WriteString(" DEFAULT VALUES")
		var err error
		if q.conflict != nil {
			err = q.conflict.appendSQL(w, nil, false)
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
	if q.overriding != "" {
		w.WriteString(q.overriding)
		w.WriteByte(' ')
	}
	if q.source != nil {
		// SQLite otherwise parses ON CONFLICT as a SELECT join's ON clause.
		wrap := q.conflict != nil && w.Dialect().Name() == "sqlite"
		if mysql && len(ctes) > 0 {
			w.Check(appendCTEs(w, ctes))
		}
		if wrap {
			w.WriteString("SELECT * FROM (")
		}
		w.ColumnsInferred = true
		w.Check(appendNode(w, q.source))
		w.ColumnsInferred = false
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
		var firstCol *columnMeta
		if len(q.cols) > 0 {
			firstCol = q.cols[0].columnMeta()
		}
		err = q.conflict.appendSQL(w, firstCol, q.source != nil)
	}
	w.PopScope(scope)
	return err
}

// InsertQuery is an immutable single-row INSERT.
type InsertQuery struct{ insertState }

func (q *InsertQuery) isNil() bool { return q == nil }

var errNilInsertQuery = &InsertQuery{insertState: insertState{writeBase: writeBase{err: errNilQuery}}}

func (c *Client) Insert(table TableSource) *InsertQuery {
	return &InsertQuery{insertState: insertState{writeBase: c.newWrite(table, false)}}
}
func (q *InsertQuery) DefaultValues() *InsertQuery {
	if q == nil {
		return errNilInsertQuery
	}
	clone := *q
	if clone.err == nil && clone.head != nil {
		clone.err = fmt.Errorf("deform: DefaultValues cannot be combined with Set")
	}
	clone.defaultValues = true
	return &clone
}
func (q *InsertQuery) OverridingSystemValue() *InsertQuery {
	if q == nil {
		return errNilInsertQuery
	}
	return with(q, func(clone *InsertQuery) { clone.overriding = "OVERRIDING SYSTEM VALUE" })
}
func (q *InsertQuery) OverridingUserValue() *InsertQuery {
	if q == nil {
		return errNilInsertQuery
	}
	return with(q, func(clone *InsertQuery) { clone.overriding = "OVERRIDING USER VALUE" })
}
func (q *InsertQuery) setVal(col *columnMeta, val any) *InsertQuery {
	if q == nil {
		return errNilInsertQuery
	}
	clone := *q
	if clone.err != nil {
		return &clone
	}
	if clone.defaultValues {
		clone.err = fmt.Errorf("deform: Set cannot be combined with DefaultValues")
		return &clone
	}
	if clone.err = q.checkMeta(col); clone.err == nil {
		clone.head = &setLink{prev: q.head, col: col, rhs: val}
		clone.setLen++
	}
	return &clone
}
func (q *InsertQuery) setExpr(col *columnMeta, expr ast.Node) *InsertQuery {
	if q == nil {
		return errNilInsertQuery
	}
	clone := *q
	if clone.err != nil {
		return &clone
	}
	if clone.defaultValues {
		clone.err = fmt.Errorf("deform: Set cannot be combined with DefaultValues")
		return &clone
	}
	if expr == nil {
		clone.err = fmt.Errorf("deform: assignment requires an expression")
		return &clone
	}
	if clone.err = q.checkMeta(col); clone.err == nil {
		clone.head = &setLink{prev: q.head, col: col, rhs: expr, isExpr: true}
		clone.setLen++
	}
	return &clone
}
func (q *InsertQuery) Set[V any](col WritableCol[V], val V) *InsertQuery {
	return q.setVal(writableColMeta(col), val)
}
func (q *InsertQuery) SetOpt[V any](col WritableCol[V], ptr *V) *InsertQuery {
	if q == nil {
		return errNilInsertQuery
	}
	if ptr != nil {
		return q.setVal(writableColMeta(col), *ptr)
	}
	clone := *q
	if clone.err == nil {
		clone.err = q.checkMeta(writableColMeta(col))
	}
	return &clone
}
func (q *InsertQuery) SetNull(col NullableCol) *InsertQuery {
	return q.setExpr(colMeta(col), nullValue())
}
func (q *InsertQuery) SetPtr[V any](col NullableTypedCol[V], ptr *V) *InsertQuery {
	if ptr == nil {
		return q.setExpr(writableColMeta(col), nullValue())
	}
	return q.setVal(writableColMeta(col), *ptr)
}
func (q *InsertQuery) SetJSON[T any](col JSONCol[T], val T) *InsertQuery {
	return q.setVal(col.meta, NewJSON(val))
}
func (q *InsertQuery) SetExpr[V any](col WritableCol[V], expr Expr[V]) *InsertQuery {
	if q == nil {
		return errNilInsertQuery
	}
	unwrapped, err := unwrapExpr(expr)
	if err != nil {
		clone := *q
		if clone.err == nil {
			clone.err = err
		}
		return &clone
	}
	return q.setExpr(writableColMeta(col), unwrapped)
}
func nullValue() ast.Node    { return staticSQL("NULL") }
func defaultValue() ast.Node { return defaultExpr{} }
func (q *InsertQuery) ToSQL() (string, []any, error) {
	if q == nil {
		return "", nil, errNilQuery
	}
	return compileWrite(q.writeBase, q)
}
func (q *InsertQuery) Exec(ctx context.Context) (Result, error) {
	if q == nil {
		return zeroResult{}, errNilQuery
	}
	return execWrite(ctx, q)
}
func (q *InsertQuery) writeChunks() ([]ast.Node, error) {
	if q == nil {
		return nil, errNilQuery
	}
	return q.insertState.writeChunks()
}
func (q *InsertQuery) AppendSQL(w *ast.Writer) error {
	if q == nil {
		return errNilQuery
	}
	return q.insertState.AppendSQL(w)
}

// RowWriter collects one batch row; each callback invocation gets a fresh writer.
type RowWriter struct {
	base   writeBase
	cols   []ColumnRef
	values []ast.Node
	err    error
}

func (w *RowWriter) setMeta(m *columnMeta, col ColumnRef, expr ast.Node) {
	if w == nil || w.err != nil {
		return
	}
	if expr == nil {
		w.err = fmt.Errorf("deform: assignment requires an expression")
		return
	}
	w.err = w.base.checkMeta(m)
	if w.err != nil {
		return
	}
	name := m.name
	for i, existing := range w.cols {
		if existing.columnInfo().name == name {
			w.values[i] = expr
			return
		}
	}
	w.cols = append(w.cols, col)
	w.values = append(w.values, expr)
}
func (w *RowWriter) Set[V any](col WritableCol[V], val V) {
	w.setMeta(writableColMeta(col), col, Val(val).node)
}
func (w *RowWriter) SetPtr[V any](col NullableTypedCol[V], ptr *V) {
	m := writableColMeta(col)
	if ptr == nil {
		w.setMeta(m, col, nullValue())
		return
	}
	w.setMeta(m, col, Val(*ptr).node)
}
func (w *RowWriter) SetDefault[V any](col WritableCol[V]) {
	w.setMeta(writableColMeta(col), col, defaultValue())
}
func (w *RowWriter) SetOrDefault[V any](col WritableCol[V], ptr *V) {
	m := writableColMeta(col)
	if ptr == nil {
		w.setMeta(m, col, defaultValue())
		return
	}
	w.setMeta(m, col, Val(*ptr).node)
}
func (w *RowWriter) SetNull(col NullableCol) { w.setMeta(colMeta(col), col, nullValue()) }
func (w *RowWriter) SetJSON[T any](col JSONCol[T], val T) {
	w.setMeta(col.meta, col, Val(NewJSON(val)).node)
}
func (w *RowWriter) SetExpr[V any](col WritableCol[V], expr Expr[V]) {
	if w == nil || w.err != nil {
		return
	}
	unwrapped, err := unwrapExpr(expr)
	if err != nil {
		w.err = err
		return
	}
	w.setMeta(writableColMeta(col), col, unwrapped)
}
func (w *RowWriter) SetErr(err error) {
	if w == nil || err == nil || w.err != nil {
		return
	}
	w.err = err
}

// BatchInsertQuery executes chunks on the current executor, without starting a transaction.
type BatchInsertQuery struct {
	insertState
	batchSize int
}

func (q *BatchInsertQuery) isNil() bool { return q == nil }

func nilBatchInsertQuery() *BatchInsertQuery {
	return &BatchInsertQuery{insertState: insertState{writeBase: writeBase{err: errNilQuery}}}
}

func (c *Client) InsertBatch[E any](table TableSource, items []E, fn func(E, *RowWriter)) *BatchInsertQuery {
	q := &BatchInsertQuery{insertState: insertState{writeBase: c.newWrite(table, false), rows: make([][]ast.Node, len(items))}}
	if fn == nil {
		q.err = fmt.Errorf("deform: InsertBatch requires a non-nil writer callback")
		return q
	}
	for i, item := range items {
		writer := &RowWriter{base: q.writeBase}
		fn(item, writer)
		if writer.err != nil {
			q.err = fmt.Errorf("deform: InsertBatch row %d: %w", i, writer.err)
			break
		}
		if i == 0 {
			q.cols = ast.CloneSlice(writer.cols)
		} else {
			if len(writer.cols) != len(q.cols) {
				q.err = fmt.Errorf("deform: InsertBatch row %d wrote %d columns, expected %d (batch rows must write identical columns in the same order)", i, len(writer.cols), len(q.cols))
				break
			}
			for j, col := range writer.cols {
				if col.columnInfo().name != q.cols[j].columnInfo().name {
					q.err = fmt.Errorf("deform: InsertBatch row %d column %d is %q, expected %q (batch rows must write identical columns in the same order)", i, j, col.columnInfo().name, q.cols[j].columnInfo().name)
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

// BatchSize limits rows per generated INSERT statement. For bulk ETL, prefer
// BatchSize(min(1000, 65535/cols)) inside WithinTx so chunks stay within wire
// parameter limits and commit atomically.
func (q *BatchInsertQuery) BatchSize(n int) *BatchInsertQuery {
	if q == nil {
		return nilBatchInsertQuery()
	}
	clone := *q
	clone.batchSize = n
	if n <= 0 && clone.err == nil {
		clone.err = fmt.Errorf("deform: batch size must be positive")
	}
	return &clone
}
func (q *BatchInsertQuery) OverridingSystemValue() *BatchInsertQuery {
	if q == nil {
		return nilBatchInsertQuery()
	}
	return with(q, func(clone *BatchInsertQuery) { clone.overriding = "OVERRIDING SYSTEM VALUE" })
}
func (q *BatchInsertQuery) OverridingUserValue() *BatchInsertQuery {
	if q == nil {
		return nilBatchInsertQuery()
	}
	return with(q, func(clone *BatchInsertQuery) { clone.overriding = "OVERRIDING USER VALUE" })
}
func (q *BatchInsertQuery) writeChunks() ([]ast.Node, error) {
	if q == nil {
		return nil, errNilQuery
	}
	if q.err != nil {
		return nil, q.err
	}
	if q.client != nil && q.client.err != nil {
		return nil, q.client.err
	}
	if q.table == nil {
		return nil, fmt.Errorf("deform: INSERT requires a target table")
	}
	if len(q.rows) == 0 {
		return nil, nil
	}
	size := q.batchSize
	if size == 0 {
		size = len(q.rows)
	}
	sqliteDefaults := q.client != nil && q.client.dialect != nil && q.client.dialect.Name() == "sqlite" && batchHasDefaultNode(q.rows)
	if sqliteDefaults {
		return q.writeSQLiteDefaultChunks(size), nil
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
func batchHasDefaultNode(rows [][]ast.Node) bool {
	for _, row := range rows {
		for _, v := range row {
			if isDefaultNode(v) {
				return true
			}
		}
	}
	return false
}
func sameBatchDefaultMask(a, b []ast.Node) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if isDefaultNode(a[i]) != isDefaultNode(b[i]) {
			return false
		}
	}
	return true
}
func (q *BatchInsertQuery) writeSQLiteDefaultChunks(size int) []ast.Node {
	var chunks []ast.Node
	for start := 0; start < len(q.rows); {
		first := q.rows[start]
		var keptCols []ColumnRef
		var keptIdx []int
		for j, v := range first {
			if !isDefaultNode(v) {
				keptCols = append(keptCols, q.cols[j])
				keptIdx = append(keptIdx, j)
			}
		}
		chunkSize := size
		if len(keptCols) == 0 {
			// SQLite's DEFAULT VALUES inserts a single row per statement.
			chunkSize = 1
		}
		end := start + 1
		for end < len(q.rows) && end-start < chunkSize && sameBatchDefaultMask(first, q.rows[end]) {
			end++
		}
		chunk := q.insertState
		chunk.cols = keptCols
		chunk.rows = make([][]ast.Node, end-start)
		for r := start; r < end; r++ {
			if len(keptIdx) > 0 {
				vals := make([]ast.Node, len(keptIdx))
				for k, colIdx := range keptIdx {
					vals[k] = q.rows[r][colIdx]
				}
				chunk.rows[r-start] = vals
			}
		}
		chunks = append(chunks, &chunk)
		start = end
	}
	return chunks
}
func compileSingleChunk(b writeBase, fallback ast.Node, chunks []ast.Node, errMsg string) (string, []any, error) {
	if len(chunks) == 0 {
		return compileWrite(b, fallback)
	}
	if len(chunks) > 1 {
		return "", nil, fmt.Errorf(errMsg, len(chunks))
	}
	return compileWrite(b, chunks[0])
}

func (q *BatchInsertQuery) ToSQL() (string, []any, error) {
	if q == nil {
		return "", nil, errNilQuery
	}
	if q.client == nil || q.client.dialect == nil {
		return "", nil, fmt.Errorf("deform: query has no dialect configured")
	}
	chunks, err := q.writeChunks()
	if err != nil {
		return "", nil, err
	}
	return compileSingleChunk(q.writeBase, q, chunks, "deform: batch insert spans %d chunks; use Exec or ToSQLChunks")
}
func (q *BatchInsertQuery) ToSQLChunks() ([]SQLChunk, error) {
	if q == nil {
		return nil, errNilQuery
	}
	if q.client == nil || q.client.dialect == nil {
		return nil, fmt.Errorf("deform: query has no dialect configured")
	}
	chunks, err := q.writeChunks()
	if err != nil {
		return nil, err
	}
	out := make([]SQLChunk, len(chunks))
	for i, chunk := range chunks {
		sql, args, err := compileWrite(q.writeBase, chunk)
		if err != nil {
			return nil, err
		}
		out[i] = SQLChunk{SQL: sql, Args: args}
	}
	return out, nil
}
func (q *BatchInsertQuery) Exec(ctx context.Context) (Result, error) {
	if q == nil {
		return zeroResult{}, errNilQuery
	}
	return execWrite(ctx, q)
}
func (q *BatchInsertQuery) AppendSQL(w *ast.Writer) error {
	if q == nil {
		return errNilQuery
	}
	return q.insertState.AppendSQL(w)
}

// InsertFromQuery inserts a SELECT's projection into explicitly named columns.
type InsertFromQuery struct{ insertState }

func (q *InsertFromQuery) isNil() bool { return q == nil }

func nilInsertFromQuery() *InsertFromQuery {
	return &InsertFromQuery{insertState: insertState{writeBase: writeBase{err: errNilQuery}}}
}

func (c *Client) InsertFrom(table TableSource) *InsertFromQuery {
	return &InsertFromQuery{insertState: insertState{writeBase: c.newWrite(table, false)}}
}
func (q *InsertFromQuery) OverridingSystemValue() *InsertFromQuery {
	if q == nil {
		return nilInsertFromQuery()
	}
	return with(q, func(clone *InsertFromQuery) { clone.overriding = "OVERRIDING SYSTEM VALUE" })
}
func (q *InsertFromQuery) OverridingUserValue() *InsertFromQuery {
	if q == nil {
		return nilInsertFromQuery()
	}
	return with(q, func(clone *InsertFromQuery) { clone.overriding = "OVERRIDING USER VALUE" })
}
func (q *InsertFromQuery) Cols(cols ...ColumnRef) *InsertFromQuery {
	if q == nil {
		return nilInsertFromQuery()
	}
	clone := *q
	if clone.err != nil {
		return &clone
	}
	combined := append(ast.CloneSlice(q.cols), cols...)
	for i, col := range cols {
		if err := q.checkColumn(col); err != nil {
			clone.err = err
			return &clone
		}
		name := col.columnInfo().name
		for j := 0; j < len(q.cols)+i; j++ {
			if combined[j].columnInfo().name == name {
				clone.err = fmt.Errorf("deform: duplicate column %q in INSERT", name)
				return &clone
			}
		}
	}
	clone.cols = combined
	return &clone
}
func (q *InsertFromQuery) Query(src Node) *InsertFromQuery {
	if q == nil {
		return nilInsertFromQuery()
	}
	return with(q, func(clone *InsertFromQuery) {
		if src == nil || isNilUnknown(src) {
			clone.source = nil
			if clone.err == nil {
				clone.err = fmt.Errorf("deform: InsertFrom requires a source query")
			}
			return
		}
		clone.source = sanitizeNode(src)
	})
}
func (q *InsertFromQuery) ToSQL() (string, []any, error) {
	if q == nil {
		return "", nil, errNilQuery
	}
	return compileWrite(q.writeBase, q)
}
func (q *InsertFromQuery) Exec(ctx context.Context) (Result, error) {
	if q == nil {
		return zeroResult{}, errNilQuery
	}
	return execWrite(ctx, q)
}
func (q *InsertFromQuery) writeChunks() ([]ast.Node, error) {
	if q == nil {
		return nil, errNilQuery
	}
	return q.insertState.writeChunks()
}
func (q *InsertFromQuery) AppendSQL(w *ast.Writer) error {
	if q == nil {
		return errNilQuery
	}
	return q.insertState.AppendSQL(w)
}
