package deform

import (
	"context"
	"fmt"
	"strings"

	"github.com/ecospec/go-deform/internal/ast"
)

const updateBatchAlias = "_v"

type updateBatchCol struct {
	meta  *columnMeta
	alias string
}

// UpdateRowWriter collects match keys and column assignments for one row in UpdateBatch.
type UpdateRowWriter struct {
	base       writeBase
	matchCols  []*columnMeta
	matchCells []valuesCell
	setCols    []*columnMeta
	setCells   []valuesCell
	err        error
}

func (w *UpdateRowWriter) putMatch(m *columnMeta, cell valuesCell) {
	if w == nil || w.err != nil {
		return
	}
	if err := w.base.checkMeta(m); err != nil {
		w.err = err
		return
	}
	for i, existing := range w.matchCols {
		if existing.name == m.name {
			w.matchCells[i] = cell
			return
		}
	}
	w.matchCols = append(w.matchCols, m)
	w.matchCells = append(w.matchCells, cell)
}

func (w *UpdateRowWriter) putSet(m *columnMeta, cell valuesCell) {
	if w == nil || w.err != nil {
		return
	}
	if err := w.base.checkMeta(m); err != nil {
		w.err = err
		return
	}
	for i, existing := range w.setCols {
		if existing.name == m.name {
			w.setCells[i] = cell
			return
		}
	}
	w.setCols = append(w.setCols, m)
	w.setCells = append(w.setCells, cell)
}

func (w *UpdateRowWriter) Match[V any](col WritableCol[V], val V) {
	w.putMatch(writableColMeta(col), valuesCell{val: val})
}

func (w *UpdateRowWriter) Set[V any](col WritableCol[V], val V) {
	w.putSet(writableColMeta(col), valuesCell{val: val})
}

func (w *UpdateRowWriter) SetPtr[V any](col NullableTypedCol[V], ptr *V) {
	if ptr == nil {
		w.putSet(writableColMeta(col), valuesCell{isNull: true})
		return
	}
	w.putSet(writableColMeta(col), valuesCell{val: *ptr})
}

func (w *UpdateRowWriter) SetNull(col NullableCol) {
	w.putSet(colMeta(col), valuesCell{isNull: true})
}

func (w *UpdateRowWriter) SetJSON[T any](col JSONCol[T], val T) {
	w.putSet(col.meta, valuesCell{val: NewJSON(val)})
}

func (w *UpdateRowWriter) SetJSONPtr[T any](col JSONCol[T], ptr *T) {
	if ptr == nil {
		w.putSet(col.meta, valuesCell{isNull: true})
		return
	}
	w.putSet(col.meta, valuesCell{val: NewJSON(*ptr)})
}

func (w *UpdateRowWriter) SetExpr[V any](col WritableCol[V], expr Expr[V]) {
	if w == nil || w.err != nil {
		return
	}
	unwrapped, err := unwrapExpr(expr)
	if err != nil {
		w.err = err
		return
	}
	w.putSet(writableColMeta(col), valuesCell{expr: unwrapped, isExpr: true})
}

func (w *UpdateRowWriter) SetErr(err error) {
	if w == nil || err == nil || w.err != nil {
		return
	}
	w.err = err
}

// BatchUpdateQuery executes multi-row heterogeneous updates via VALUES joins/CTEs
// (UPDATE ... FROM (VALUES ...) on PostgreSQL, WITH _v AS (VALUES ...) UPDATE ... FROM _v
// on SQLite 3.33+, and UPDATE ... JOIN (VALUES ROW(...)) on MySQL 8.0.19+).
type BatchUpdateQuery struct {
	writeBase
	matchCols []updateBatchCol
	setCols   []updateBatchCol
	rows      [][]valuesCell // each row is concat(matchCells, setCells)
	where     BoolExpr
	batchSize int
}

func (q *BatchUpdateQuery) isNil() bool          { return q == nil }
func (*BatchUpdateQuery) writeOp() OperationKind { return OpUpdate }

func nilBatchUpdateQuery() *BatchUpdateQuery {
	return &BatchUpdateQuery{writeBase: writeBase{err: errNilQuery}}
}

func buildUpdateBatchCols(matchMetas, setMetas []*columnMeta) ([]updateBatchCol, []updateBatchCol) {
	setNames := make(map[string]struct{}, len(setMetas))
	for _, m := range setMetas {
		setNames[m.name] = struct{}{}
	}
	used := make(map[string]struct{}, len(matchMetas)+len(setMetas))
	matchCols := make([]updateBatchCol, len(matchMetas))
	for i, m := range matchMetas {
		alias := m.name
		if _, overlap := setNames[m.name]; overlap {
			alias = "__m_" + m.name
		}
		for {
			if _, taken := used[alias]; !taken {
				used[alias] = struct{}{}
				break
			}
			alias = "_" + alias
		}
		matchCols[i] = updateBatchCol{meta: m, alias: alias}
	}
	matchNames := make(map[string]struct{}, len(matchMetas))
	for _, m := range matchMetas {
		matchNames[m.name] = struct{}{}
	}
	setCols := make([]updateBatchCol, len(setMetas))
	for i, m := range setMetas {
		alias := m.name
		if _, overlap := matchNames[m.name]; overlap {
			alias = "__s_" + m.name
		}
		for {
			if _, taken := used[alias]; !taken {
				used[alias] = struct{}{}
				break
			}
			alias = "_" + alias
		}
		setCols[i] = updateBatchCol{meta: m, alias: alias}
	}
	return matchCols, setCols
}

// UpdateBatch constructs an immutable batch UPDATE query from items.
// Empty items is a no-op on Exec (returns zeroResult, nil) and returns ErrEmptyValues on ToSQL.
func (c *Client) UpdateBatch[E any](table TableSource, items []E, fn func(E, *UpdateRowWriter)) *BatchUpdateQuery {
	q := &BatchUpdateQuery{
		writeBase: c.newWrite(table, true),
		rows:      make([][]valuesCell, len(items)),
	}
	if fn == nil {
		q.err = fmt.Errorf("deform: UpdateBatch requires a non-nil writer callback")
		return q
	}
	var baseMatch, baseSet []*columnMeta
	for i, item := range items {
		w := &UpdateRowWriter{base: q.writeBase}
		fn(item, w)
		if w.err != nil {
			q.err = fmt.Errorf("deform: UpdateBatch row %d: %w", i, w.err)
			return q
		}
		if len(w.matchCols) == 0 {
			q.err = fmt.Errorf("deform: UpdateBatch row %d requires at least one Match key", i)
			return q
		}
		if len(w.setCols) == 0 {
			q.err = fmt.Errorf("deform: UpdateBatch row %d requires at least one Set assignment", i)
			return q
		}
		if i == 0 {
			baseMatch = w.matchCols
			baseSet = w.setCols
		} else {
			if len(w.matchCols) != len(baseMatch) {
				q.err = fmt.Errorf("deform: UpdateBatch row %d wrote %d Match columns, expected %d", i, len(w.matchCols), len(baseMatch))
				return q
			}
			for j, col := range w.matchCols {
				if col.name != baseMatch[j].name {
					q.err = fmt.Errorf("deform: UpdateBatch row %d Match column %d is %q, expected %q", i, j, col.name, baseMatch[j].name)
					return q
				}
			}
			if len(w.setCols) != len(baseSet) {
				q.err = fmt.Errorf("deform: UpdateBatch row %d wrote %d Set columns, expected %d", i, len(w.setCols), len(baseSet))
				return q
			}
			for j, col := range w.setCols {
				if col.name != baseSet[j].name {
					q.err = fmt.Errorf("deform: UpdateBatch row %d Set column %d is %q, expected %q", i, j, col.name, baseSet[j].name)
					return q
				}
			}
		}
		row := make([]valuesCell, 0, len(w.matchCells)+len(w.setCells))
		row = append(row, w.matchCells...)
		row = append(row, w.setCells...)
		q.rows[i] = row
	}
	if len(items) > 0 {
		q.matchCols, q.setCols = buildUpdateBatchCols(baseMatch, baseSet)
	}
	return q
}

func (q *BatchUpdateQuery) Where(conds ...BoolExpr) *BatchUpdateQuery {
	if q == nil {
		return nilBatchUpdateQuery()
	}
	return with(q, func(clone *BatchUpdateQuery) {
		clone.where = combineCond(" AND ", q.where, joinConditions(" AND ", conds))
	})
}

func (q *BatchUpdateQuery) BatchSize(n int) *BatchUpdateQuery {
	if q == nil {
		return nilBatchUpdateQuery()
	}
	clone := *q
	clone.batchSize = n
	if n <= 0 && clone.err == nil {
		clone.err = fmt.Errorf("deform: batch size must be positive")
	}
	return &clone
}

func (q *BatchUpdateQuery) Returning[R any](fn func(*Row) R) *ReturningQuery[R] {
	return newReturning(q, fn)
}

func (q *BatchUpdateQuery) ReturningCol[V any](expr Expr[V]) *ReturningQuery[V] {
	return q.Returning(func(r *Row) V { return r.read[V](unwrapExprNode(expr)) })
}

func (q *BatchUpdateQuery) ReturningWith[R any](fn func(*Row) R, oldAlias, newAlias string) *ReturningQuery[R] {
	return newReturningWith(q, fn, oldAlias, newAlias)
}

func (q *BatchUpdateQuery) registerTables(w *ast.Writer) {
	if q.table != nil {
		w.RegisterTable(q.table.TableAST())
	}
}

func dialectMaxParams(d ast.DialectSpec) int {
	if d == nil {
		return 0
	}
	switch d.Name() {
	case "postgresql", "mysql":
		return 65535
	case "sqlite":
		return 32766
	default:
		return 0
	}
}

func countNodeArgs(d ast.DialectSpec, n ast.Node) (int, error) {
	if n == nil || d == nil {
		return 0, nil
	}
	_, args, err := ast.Compile(d, n)
	if err != nil {
		return 0, err
	}
	return len(args), nil
}

func (q *BatchUpdateQuery) fixedParamCount(d ast.DialectSpec) (int, error) {
	if d == nil {
		return 0, nil
	}
	fixed := 0
	if ctes := q.ctes(); len(ctes) > 0 {
		n, err := countNodeArgs(d, ast.NodeFunc(func(w *ast.Writer) error {
			return appendCTEs(w, ctes)
		}))
		if err != nil {
			return 0, err
		}
		fixed += n
	}
	if !isNoOp(q.where) {
		n, err := countNodeArgs(d, q.where)
		if err != nil {
			return 0, err
		}
		fixed += n
	}
	return fixed, nil
}

func rowParamCount(d ast.DialectSpec, row []valuesCell) (int, error) {
	n := 0
	for _, cell := range row {
		if cell.isNull {
			continue
		}
		if !cell.isExpr {
			n++
			continue
		}
		en, err := countNodeArgs(d, cell.expr)
		if err != nil {
			return 0, err
		}
		n += en
	}
	return n, nil
}

func (q *BatchUpdateQuery) valuesAlias() string {
	used := make(map[string]struct{}, 1+len(q.ctes()))
	record := func(ident ast.TableIdent) {
		if ident.Alias != "" {
			used[strings.ToLower(ident.Alias)] = struct{}{}
		}
		if ident.Name != "" {
			used[strings.ToLower(ident.Name)] = struct{}{}
		}
	}
	if q.table != nil {
		record(q.table.TableAST())
	}
	for _, cte := range q.ctes() {
		if cte != nil && cte.tableSource() != nil {
			record(cte.tableSource().TableAST())
		}
	}
	alias := updateBatchAlias
	for i := 1; ; i++ {
		if _, conflict := used[strings.ToLower(alias)]; !conflict {
			return alias
		}
		alias = fmt.Sprintf("%s_%d", updateBatchAlias, i)
	}
}

func (q *BatchUpdateQuery) writeChunks() ([]ast.Node, error) {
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
		return nil, fmt.Errorf("deform: UPDATE requires a target table")
	}
	if len(q.rows) == 0 {
		return nil, nil
	}
	var d ast.DialectSpec
	if q.client != nil {
		d = q.client.dialect
	}
	maxParams := dialectMaxParams(d)
	availParams := maxParams
	if maxParams > 0 {
		fixed, err := q.fixedParamCount(d)
		if err != nil {
			return nil, err
		}
		availParams = maxParams - fixed
		if availParams <= 0 {
			return nil, fmt.Errorf("deform: UpdateBatch CTE/WHERE uses %d parameters, exceeding %s limit of %d", fixed, d.Name(), maxParams)
		}
	}
	maxRows := q.batchSize
	if maxRows == 0 {
		maxRows = len(q.rows)
	}

	var chunks []ast.Node
	for start := 0; start < len(q.rows); {
		end := start
		chunkParams := 0
		for end < len(q.rows) && end-start < maxRows {
			if maxParams > 0 {
				rp, err := rowParamCount(d, q.rows[end])
				if err != nil {
					return nil, err
				}
				if rp > availParams {
					return nil, fmt.Errorf("deform: UpdateBatch row %d uses %d parameters, exceeding remaining %s limit of %d", end, rp, d.Name(), availParams)
				}
				if end > start && chunkParams+rp > availParams {
					break
				}
				chunkParams += rp
			}
			end++
		}
		chunk := *q
		chunk.rows = ast.CloneSlice(q.rows[start:end])
		chunks = append(chunks, &chunk)
		start = end
	}
	return chunks, nil
}

func (q *BatchUpdateQuery) ToSQL() (string, []any, error) {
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
	return compileSingleChunk(q.writeBase, q, chunks, "deform: batch update spans %d chunks; use Exec or ToSQLChunks")
}

func (q *BatchUpdateQuery) ToSQLChunks() ([]SQLChunk, error) {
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
	if len(chunks) == 0 {
		return nil, nil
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

func (q *BatchUpdateQuery) Exec(ctx context.Context) (Result, error) {
	if q == nil {
		return zeroResult{}, errNilQuery
	}
	return execWrite(ctx, q)
}

func (q *BatchUpdateQuery) writeValuesAliases(w *ast.Writer) {
	w.WriteByte('(')
	idx := 0
	for _, mc := range q.matchCols {
		if idx > 0 {
			w.WriteString(", ")
		}
		w.WriteValidatedIdent(mc.alias)
		idx++
	}
	for _, sc := range q.setCols {
		if idx > 0 {
			w.WriteString(", ")
		}
		w.WriteValidatedIdent(sc.alias)
		idx++
	}
	w.WriteByte(')')
}

func (q *BatchUpdateQuery) writeValuesRows(w *ast.Writer, rowKeyword, castPG bool) {
	nMatch := len(q.matchCols)
	for i, row := range q.rows {
		if i > 0 {
			w.WriteString(", ")
		}
		if rowKeyword {
			w.WriteString("ROW(")
		} else {
			w.WriteByte('(')
		}
		for j, cell := range row {
			if j > 0 {
				w.WriteString(", ")
			}
			var sqlType string
			if castPG && i == 0 {
				if j < nMatch {
					sqlType = q.matchCols[j].meta.pgCastType()
				} else {
					sqlType = q.setCols[j-nMatch].meta.pgCastType()
				}
			}
			w.Check(cell.appendSQL(w, sqlType, castPG && i == 0))
		}
		w.WriteByte(')')
	}
}

func (q *BatchUpdateQuery) writeMatchPredicates(w *ast.Writer, alias string) {
	w.WriteByte('(')
	for i, mc := range q.matchCols {
		if i > 0 {
			w.WriteString(" AND ")
		}
		w.WriteColumnRefFast(mc.meta.ident, mc.meta.handle, mc.meta.name, mc.meta.quotedDouble, mc.meta.quotedBacktick)
		w.WriteString(" = ")
		w.WriteValidatedIdent(alias)
		w.WriteByte('.')
		w.WriteValidatedIdent(mc.alias)
	}
	w.WriteByte(')')
}

func (q *BatchUpdateQuery) AppendSQL(w *ast.Writer) error {
	if q == nil {
		return errNilQuery
	}
	if q.err != nil {
		return q.err
	}
	if q.table == nil {
		return fmt.Errorf("deform: UPDATE requires a target table")
	}
	if len(q.rows) == 0 {
		return ErrEmptyValues
	}
	if len(q.matchCols) == 0 || len(q.setCols) == 0 {
		return ErrEmptyUpdateSet
	}

	scope := w.PushScope()
	d := w.Dialect().Name()
	ctes := q.ctes()
	alias := q.valuesAlias()

	switch d {
	case "sqlite":
		// SQLite 3.33+: WITH [user_ctes...,] "_v"(...) AS (VALUES (...), ...) UPDATE ... SET ... FROM "_v" WHERE ...
		recursive := false
		for _, cte := range ctes {
			if cte == nil || cte.tableSource() == nil {
				w.PopScope(scope)
				return fmt.Errorf("deform: nil CTE")
			}
			recursive = recursive || cte.cteRecursive()
		}
		w.WriteString("WITH ")
		if recursive {
			w.WriteString("RECURSIVE ")
		}
		for i, cte := range ctes {
			if i > 0 {
				w.WriteString(", ")
			}
			w.Check(cte.appendCTEDef(w))
		}
		if len(ctes) > 0 {
			w.WriteString(", ")
		}
		w.WriteValidatedIdent(alias)
		q.writeValuesAliases(w)
		w.WriteString(" AS (VALUES ")
		q.writeValuesRows(w, false, false)
		w.WriteString(") ")

		q.registerTables(w)
		w.WriteString("UPDATE ")
		w.Check(q.table.AppendTableSQL(w))
		w.WriteString(" SET ")
		for i, sc := range q.setCols {
			if i > 0 {
				w.WriteString(", ")
			}
			sc.meta.writeName(w)
			w.WriteString(" = ")
			w.WriteValidatedIdent(alias)
			w.WriteByte('.')
			w.WriteValidatedIdent(sc.alias)
		}
		w.WriteString(" FROM ")
		w.WriteValidatedIdent(alias)
		w.WriteString(" WHERE ")
		q.writeMatchPredicates(w, alias)
		if !isNoOp(q.where) {
			w.WriteString(" AND ")
			w.Check(appendOperand(w, q.where))
		}

	case "mysql":
		w.Check(appendCTEs(w, ctes))
		q.registerTables(w)
		w.WriteString("UPDATE ")
		w.Check(q.table.AppendTableSQL(w))
		w.WriteString(" JOIN (VALUES ")
		q.writeValuesRows(w, true, false)
		w.WriteString(") AS ")
		w.WriteValidatedIdent(alias)
		q.writeValuesAliases(w)
		w.WriteString(" ON ")
		q.writeMatchPredicates(w, alias)
		w.WriteString(" SET ")
		for i, sc := range q.setCols {
			if i > 0 {
				w.WriteString(", ")
			}
			w.WriteColumnRefFast(sc.meta.ident, sc.meta.handle, sc.meta.name, sc.meta.quotedDouble, sc.meta.quotedBacktick)
			w.WriteString(" = ")
			w.WriteValidatedIdent(alias)
			w.WriteByte('.')
			w.WriteValidatedIdent(sc.alias)
		}
		if !isNoOp(q.where) {
			w.WriteString(" WHERE ")
			w.Check(appendNode(w, q.where))
		}

	default:
		isPG := d == "postgresql"
		w.Check(appendCTEs(w, ctes))
		q.registerTables(w)
		w.WriteString("UPDATE ")
		w.Check(q.table.AppendTableSQL(w))
		w.WriteString(" SET ")
		for i, sc := range q.setCols {
			if i > 0 {
				w.WriteString(", ")
			}
			sc.meta.writeName(w)
			w.WriteString(" = ")
			w.WriteValidatedIdent(alias)
			w.WriteByte('.')
			w.WriteValidatedIdent(sc.alias)
		}
		w.WriteString(" FROM (VALUES ")
		q.writeValuesRows(w, false, isPG)
		w.WriteString(") AS ")
		w.WriteValidatedIdent(alias)
		q.writeValuesAliases(w)
		w.WriteString(" WHERE ")
		q.writeMatchPredicates(w, alias)
		if !isNoOp(q.where) {
			w.WriteString(" AND ")
			w.Check(appendOperand(w, q.where))
		}
	}

	w.PopScope(scope)
	return w.Err()
}
