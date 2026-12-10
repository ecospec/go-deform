package pg

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/internal/ast"
)

// ---------------------------------------------------------------------------
// Table-Valued Functions & VALUES Table Sources
// ---------------------------------------------------------------------------

func validateAliasAndCols(alias string, cols []string, minCols int) error {
	if err := validatePGIdent(alias); err != nil {
		return fmt.Errorf("pg: invalid table source alias: %w", err)
	}
	if len(cols) < minCols {
		return fmt.Errorf("pg: table source %q requires at least %d column(s)", alias, minCols)
	}
	for _, c := range cols {
		if err := validatePGIdent(c); err != nil {
			return fmt.Errorf("pg: invalid column name %q in %q: %w", c, alias, err)
		}
	}
	return nil
}

func writeTableAliasCols(w *ast.Writer, alias string, cols []string) {
	w.WriteString(" AS ")
	w.Dialect().WriteIdent(w, alias)
	if len(cols) > 0 {
		w.WriteByte('(')
		for i, c := range cols {
			if i > 0 {
				w.WriteString(", ")
			}
			w.Dialect().WriteIdent(w, c)
		}
		w.WriteByte(')')
	}
}

// Values builds a PostgreSQL (VALUES (...), (...)) AS "alias"("c1", "c2") TableSource.
func Values(alias string, cols []string, rows ...[]ast.Node) deform.TableSource {
	if err := validateAliasAndCols(alias, cols, 1); err != nil {
		return deform.TableSourceFromNode(alias, errorASTNode(err))
	}
	if len(rows) == 0 {
		return deform.TableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: VALUES requires at least one row")))
	}
	cleanRows := make([][]ast.Node, len(rows))
	children := make([]ast.Node, 0, len(rows)*len(cols))
	for i, r := range rows {
		if len(r) != len(cols) {
			return deform.TableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: VALUES row %d has %d columns, expected %d", i, len(r), len(cols))))
		}
		cr := make([]ast.Node, len(r))
		for j, cell := range r {
			cn := sanitizeASTNode(cell)
			cr[j] = cn
			children = append(children, cn)
		}
		cleanRows[i] = cr
	}
	clonedCols := slices.Clone(cols)
	return deform.TableSourceFromNode(alias, &customASTNode{
		kind:     "values_table",
		key:      [3]any{alias, clonedCols, len(cleanRows)},
		children: children,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("(VALUES ")
			for i, r := range cleanRows {
				if i > 0 {
					w.WriteString(", ")
				}
				w.WriteByte('(')
				for j, cell := range r {
					if j > 0 {
						w.WriteString(", ")
					}
					if err := deform.AppendNode(w, cell); err != nil {
						return err
					}
				}
				w.WriteByte(')')
			}
			w.WriteByte(')')
			writeTableAliasCols(w, alias, clonedCols)
			return nil
		},
	})
}

// GenerateSeries emits GENERATE_SERIES(start, stop).
func GenerateSeries(start, stop ast.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("GENERATE_SERIES", sanitizeASTNode(start), sanitizeASTNode(stop))
}

// GenerateSeriesStep emits GENERATE_SERIES(start, stop, step).
func GenerateSeriesStep(start, stop, step ast.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("GENERATE_SERIES", sanitizeASTNode(start), sanitizeASTNode(stop), sanitizeASTNode(step))
}

// GenerateSeriesTimestamp emits GENERATE_SERIES(start, stop, step) for timestamps.
func GenerateSeriesTimestamp(start, stop deform.Expr[time.Time], step deform.Expr[Interval]) deform.ScalarExpr[time.Time] {
	return funcExpr[time.Time]("GENERATE_SERIES", unwrapExpr(start), unwrapExpr(stop), unwrapExpr(step))
}

// GenerateSeriesTable builds GENERATE_SERIES(start, stop [, step]) AS "alias"("colName").
func GenerateSeriesTable(alias, colName string, start, stop ast.Node, step ...ast.Node) deform.TableSource {
	if err := validateAliasAndCols(alias, []string{colName}, 1); err != nil {
		return deform.TableSourceFromNode(alias, errorASTNode(err))
	}
	if len(step) > 1 {
		return deform.TableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: GenerateSeriesTable accepts at most 1 step argument")))
	}
	args := []ast.Node{sanitizeASTNode(start), sanitizeASTNode(stop)}
	if len(step) == 1 {
		args = append(args, sanitizeASTNode(step[0]))
	}
	fn := funcNode("GENERATE_SERIES", args...)
	return FuncTable(alias, []string{colName}, fn)
}

// GenerateSubscripts emits GENERATE_SUBSCRIPTS(arr, dim [, reverse]).
func GenerateSubscripts(arr, dim ast.Node, reverse ...deform.Expr[bool]) deform.ScalarExpr[int64] {
	if len(reverse) > 1 {
		return errorExpr[int64](fmt.Errorf("pg: GenerateSubscripts accepts at most 1 reverse argument"))
	}
	args := []ast.Node{sanitizeASTNode(arr), sanitizeASTNode(dim)}
	if len(reverse) == 1 {
		args = append(args, unwrapExpr(reverse[0]))
	}
	return funcExpr[int64]("GENERATE_SUBSCRIPTS", args...)
}

// GenerateSubscriptsTable builds GENERATE_SUBSCRIPTS(arr, dim [, reverse]) AS "alias"("colName").
func GenerateSubscriptsTable(alias, colName string, arr, dim ast.Node, reverse ...deform.Expr[bool]) deform.TableSource {
	if err := validateAliasAndCols(alias, []string{colName}, 1); err != nil {
		return deform.TableSourceFromNode(alias, errorASTNode(err))
	}
	if len(reverse) > 1 {
		return deform.TableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: GenerateSubscriptsTable accepts at most 1 reverse argument")))
	}
	args := []ast.Node{sanitizeASTNode(arr), sanitizeASTNode(dim)}
	if len(reverse) == 1 {
		args = append(args, unwrapExpr(reverse[0]))
	}
	return FuncTable(alias, []string{colName}, funcNode("GENERATE_SUBSCRIPTS", args...))
}

// UnnestTable builds UNNEST(arrays...) AS "alias"("c1", ...).
func UnnestTable(alias string, cols []string, arrays ...ast.Node) deform.TableSource {
	if err := validateAliasAndCols(alias, cols, 1); err != nil {
		return deform.TableSourceFromNode(alias, errorASTNode(err))
	}
	if len(arrays) == 0 {
		return deform.TableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: UnnestTable requires at least one array expression")))
	}
	if len(cols) != len(arrays) {
		return deform.TableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: UnnestTable column count %d must match array count %d", len(cols), len(arrays))))
	}
	return FuncTable(alias, cols, funcNode("UNNEST", arrays...))
}

// UnnestWithOrdinality builds UNNEST(arr) WITH ORDINALITY AS "alias"("valCol", "ordCol").
func UnnestWithOrdinality(alias, valCol, ordCol string, arr ast.Node) deform.TableSource {
	cols := []string{valCol, ordCol}
	if err := validateAliasAndCols(alias, cols, 2); err != nil {
		return deform.TableSourceFromNode(alias, errorASTNode(err))
	}
	ca := sanitizeASTNode(arr)
	return deform.TableSourceFromNode(alias, &customASTNode{
		kind:     "unnest_with_ord",
		key:      [3]string{alias, valCol, ordCol},
		children: []ast.Node{ca},
		appendFn: func(w *ast.Writer) error {
			if w.Dialect().Name() != "postgresql" {
				return deform.ErrUnsupportedByDialect
			}
			w.WriteString("UNNEST(")
			if err := deform.AppendNode(w, ca); err != nil {
				return err
			}
			w.WriteString(") WITH ORDINALITY")
			writeTableAliasCols(w, alias, cols)
			return nil
		},
	})
}

// RowsFrom builds ROWS FROM (f1, f2, ...) AS "alias"("c1", ...).
func RowsFrom(alias string, cols []string, funcs ...ast.Node) deform.TableSource {
	if err := validateAliasAndCols(alias, cols, 1); err != nil {
		return deform.TableSourceFromNode(alias, errorASTNode(err))
	}
	if len(funcs) == 0 {
		return deform.TableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: RowsFrom requires at least one function expression")))
	}
	clean := make([]ast.Node, len(funcs))
	for i, f := range funcs {
		clean[i] = sanitizeASTNode(f)
	}
	clonedCols := slices.Clone(cols)
	return deform.TableSourceFromNode(alias, &customASTNode{
		kind:     "rows_from",
		key:      [2]any{alias, clonedCols},
		children: clean,
		appendFn: func(w *ast.Writer) error {
			if w.Dialect().Name() != "postgresql" {
				return deform.ErrUnsupportedByDialect
			}
			w.WriteString("ROWS FROM (")
			for i, f := range clean {
				if i > 0 {
					w.WriteString(", ")
				}
				if err := deform.AppendNode(w, f); err != nil {
					return err
				}
			}
			w.WriteByte(')')
			writeTableAliasCols(w, alias, clonedCols)
			return nil
		},
	})
}

// FuncTable wraps any set-returning function AST node as a table source `<fn> AS "alias"("c1", ...)`.
func FuncTable(alias string, cols []string, fn ast.Node) deform.TableSource {
	if err := validateAliasAndCols(alias, cols, 0); err != nil {
		return deform.TableSourceFromNode(alias, errorASTNode(err))
	}
	cf := sanitizeASTNode(fn)
	clonedCols := slices.Clone(cols)
	return deform.TableSourceFromNode(alias, &customASTNode{
		kind:     "func_table",
		key:      [2]any{alias, clonedCols},
		children: []ast.Node{cf},
		appendFn: func(w *ast.Writer) error {
			if err := deform.AppendNode(w, cf); err != nil {
				return err
			}
			writeTableAliasCols(w, alias, clonedCols)
			return nil
		},
	})
}

// ---------------------------------------------------------------------------
// PostgreSQL TRUNCATE & EXPLAIN Utility Builders
// ---------------------------------------------------------------------------

// TruncateOptions configures PostgreSQL TRUNCATE TABLE behavior.
type TruncateOptions struct {
	RestartIdentity  bool
	ContinueIdentity bool
	Cascade          bool
	Restrict         bool
}

// TruncateQuery builds and optionally executes a PostgreSQL TRUNCATE statement.
type TruncateQuery struct {
	client *deform.Client
	opts   TruncateOptions
	tables []deform.TableSource
}

// Truncate creates a PostgreSQL TRUNCATE TABLE builder.
func Truncate(c *deform.Client, opts TruncateOptions, tables ...deform.TableSource) *TruncateQuery {
	return &TruncateQuery{
		client: c,
		opts:   opts,
		tables: slices.Clone(tables),
	}
}

func (q *TruncateQuery) RestartIdentity() *TruncateQuery {
	c := *q
	c.opts.RestartIdentity = true
	c.opts.ContinueIdentity = false
	return &c
}

func (q *TruncateQuery) ContinueIdentity() *TruncateQuery {
	c := *q
	c.opts.ContinueIdentity = true
	c.opts.RestartIdentity = false
	return &c
}

func (q *TruncateQuery) Cascade() *TruncateQuery {
	c := *q
	c.opts.Cascade = true
	c.opts.Restrict = false
	return &c
}

func (q *TruncateQuery) Restrict() *TruncateQuery {
	c := *q
	c.opts.Restrict = true
	c.opts.Cascade = false
	return &c
}

var truncateProbeTable = deform.NewTable(struct {
	deform.Meta `table:"_deform_probe"`
}{})

func probeClientPostgresSchema(c *deform.Client) (string, error) {
	if c == nil {
		return "", nil
	}
	sqlStr, _, err := c.SelectCol(deform.Val(1)).From(deform.Only(truncateProbeTable)).ToSQL()
	if err != nil {
		return "", err
	}
	const marker = `SELECT $1 FROM ONLY `
	const suffix = `."_deform_probe"`
	idx := strings.LastIndex(sqlStr, marker)
	if idx < 0 {
		return "", deform.ErrUnsupportedByDialect
	}
	rest := sqlStr[idx+len(marker):]
	if strings.HasSuffix(rest, suffix) {
		schemaPart := rest[:len(rest)-len(suffix)]
		if len(schemaPart) >= 2 && schemaPart[0] == '"' && schemaPart[len(schemaPart)-1] == '"' {
			return strings.ReplaceAll(schemaPart[1:len(schemaPart)-1], `""`, `"`), nil
		}
	}
	return "", nil
}

func (q *TruncateQuery) ToSQL() (string, []any, error) {
	if q == nil {
		return "", nil, fmt.Errorf("pg: nil TruncateQuery")
	}
	if q.opts.RestartIdentity && q.opts.ContinueIdentity {
		return "", nil, fmt.Errorf("pg: TRUNCATE cannot combine RestartIdentity and ContinueIdentity")
	}
	if q.opts.Cascade && q.opts.Restrict {
		return "", nil, fmt.Errorf("pg: TRUNCATE cannot combine Cascade and Restrict")
	}
	if len(q.tables) == 0 {
		return "", nil, fmt.Errorf("pg: TRUNCATE requires at least one table")
	}
	schemaOverride, err := probeClientPostgresSchema(q.client)
	if err != nil {
		return "", nil, err
	}
	node := ast.NodeFunc(func(w *ast.Writer) error {
		w.WriteString("TRUNCATE TABLE ")
		for i, t := range q.tables {
			if t == nil {
				return fmt.Errorf("pg: TRUNCATE table %d is nil", i)
			}
			ident := t.TableAST()
			if ident.Alias != "" {
				return fmt.Errorf("pg: TRUNCATE does not allow table alias %q", ident.Alias)
			}
			if ident.Name == "" {
				return fmt.Errorf("pg: TRUNCATE table %d has empty name", i)
			}
			if i > 0 {
				w.WriteString(", ")
			}
			if err := t.AppendTableSQL(w); err != nil {
				return err
			}
		}
		if q.opts.RestartIdentity {
			w.WriteString(" RESTART IDENTITY")
		} else if q.opts.ContinueIdentity {
			w.WriteString(" CONTINUE IDENTITY")
		}
		if q.opts.Cascade {
			w.WriteString(" CASCADE")
		} else if q.opts.Restrict {
			w.WriteString(" RESTRICT")
		}
		return nil
	})
	return ast.CompileWithSchema(postgres.New(), schemaOverride, node)
}

// ExecWith executes TRUNCATE using the provided deform.Executor (e.g. a TxSession).
func (q *TruncateQuery) ExecWith(ctx context.Context, exec deform.Executor) (deform.Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("pg: nil context")
	}
	if exec == nil {
		return nil, deform.ErrNoExecutor
	}
	sqlStr, args, err := q.ToSQL()
	if err != nil {
		return nil, err
	}
	return exec.ExecContext(ctx, sqlStr, args...)
}

// Exec executes TRUNCATE through the configured Client (starting and committing a transaction).
// If ctx already carries an active Client transaction, use ExecWith(txCtx, txSession) to avoid lock contention.
func (q *TruncateQuery) Exec(ctx context.Context) (deform.Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("pg: nil context")
	}
	if q == nil || q.client == nil {
		return nil, deform.ErrNoExecutor
	}
	if q.client.InTx(ctx) {
		return nil, fmt.Errorf("pg: Truncate.Exec called inside WithinTx; pass TxSession to ExecWith")
	}
	sqlStr, args, err := q.ToSQL()
	if err != nil {
		return nil, err
	}
	tx, txCtx, err := q.client.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(txCtx, sqlStr, args...)
	if err != nil {
		return nil, errors.Join(err, tx.Rollback(context.WithoutCancel(txCtx)))
	}
	if err := tx.Commit(txCtx); err != nil {
		return nil, err
	}
	return res, nil
}

// ExplainFormatType enumerates valid PostgreSQL EXPLAIN FORMAT values.
type ExplainFormatType string

const (
	ExplainFormatText ExplainFormatType = "TEXT"
	ExplainFormatXML  ExplainFormatType = "XML"
	ExplainFormatJSON ExplainFormatType = "JSON"
	ExplainFormatYAML ExplainFormatType = "YAML"
)

type explainConfig struct {
	options []string
	err     error
}

// ExplainOption configures PostgreSQL EXPLAIN options.
type ExplainOption func(*explainConfig)

func ExplainAnalyze() ExplainOption {
	return func(c *explainConfig) { c.options = append(c.options, "ANALYZE") }
}

func ExplainAnalyzeBool(on bool) ExplainOption {
	return func(c *explainConfig) { c.options = append(c.options, fmt.Sprintf("ANALYZE %t", on)) }
}

func ExplainVerbose() ExplainOption {
	return func(c *explainConfig) { c.options = append(c.options, "VERBOSE") }
}

func ExplainCosts(on bool) ExplainOption {
	return func(c *explainConfig) { c.options = append(c.options, fmt.Sprintf("COSTS %t", on)) }
}

func ExplainSettings() ExplainOption {
	return func(c *explainConfig) { c.options = append(c.options, "SETTINGS") }
}

func ExplainGenericPlan() ExplainOption {
	return func(c *explainConfig) { c.options = append(c.options, "GENERIC_PLAN") }
}

func ExplainBuffers() ExplainOption {
	return func(c *explainConfig) { c.options = append(c.options, "BUFFERS") }
}

// ExplainSerialize emits SERIALIZE NONE|TEXT|BINARY (PostgreSQL 17+).
func ExplainSerialize(mode string) ExplainOption {
	return func(c *explainConfig) {
		upper := strings.ToUpper(strings.TrimSpace(mode))
		switch upper {
		case "NONE", "TEXT", "BINARY":
			c.options = append(c.options, "SERIALIZE "+upper)
		default:
			if c.err == nil {
				c.err = fmt.Errorf("pg: invalid EXPLAIN SERIALIZE mode %q", mode)
			}
		}
	}
}

func ExplainWAL() ExplainOption {
	return func(c *explainConfig) { c.options = append(c.options, "WAL") }
}

func ExplainTiming(on bool) ExplainOption {
	return func(c *explainConfig) { c.options = append(c.options, fmt.Sprintf("TIMING %t", on)) }
}

func ExplainSummary(on bool) ExplainOption {
	return func(c *explainConfig) { c.options = append(c.options, fmt.Sprintf("SUMMARY %t", on)) }
}

// ExplainMemory emits MEMORY (PostgreSQL 17+).
func ExplainMemory() ExplainOption {
	return func(c *explainConfig) { c.options = append(c.options, "MEMORY") }
}

func ExplainFormat(format ExplainFormatType) ExplainOption {
	return func(c *explainConfig) {
		upper := ExplainFormatType(strings.ToUpper(strings.TrimSpace(string(format))))
		switch upper {
		case ExplainFormatText, ExplainFormatXML, ExplainFormatJSON, ExplainFormatYAML:
			c.options = append(c.options, "FORMAT "+string(upper))
		default:
			if c.err == nil {
				c.err = fmt.Errorf("pg: invalid EXPLAIN FORMAT %q", format)
			}
		}
	}
}

// ExplainQuery builds an EXPLAIN statement wrapping any query builder or ast.Node.
type ExplainQuery struct {
	target any
	opts   []ExplainOption
}

// Explain builds a PostgreSQL EXPLAIN [(options...)] <query> statement.
// target may be any deform query with ToSQL() (SelectQuery, InsertQuery, UpdateQuery, DeleteQuery, MergeQuery, etc.)
// or an ast.Node.
func Explain(target any, opts ...ExplainOption) *ExplainQuery {
	return &ExplainQuery{
		target: target,
		opts:   slices.Clone(opts),
	}
}

func (q *ExplainQuery) ToSQL() (string, []any, error) {
	if q == nil || q.target == nil {
		return "", nil, fmt.Errorf("pg: Explain requires a non-nil query")
	}
	var cfg explainConfig
	for _, opt := range q.opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.err != nil {
		return "", nil, cfg.err
	}
	var innerSQL string
	var args []any
	var err error
	switch t := q.target.(type) {
	case interface{ ToSQL() (string, []any, error) }:
		innerSQL, args, err = t.ToSQL()
	case ast.Node:
		innerSQL, args, err = ast.Compile(postgres.New(), t)
	default:
		return "", nil, fmt.Errorf("pg: Explain target %T does not implement ToSQL() or ast.Node", q.target)
	}
	if err != nil {
		return "", nil, err
	}
	var sb strings.Builder
	sb.WriteString("EXPLAIN ")
	if len(cfg.options) > 0 {
		sb.WriteByte('(')
		sb.WriteString(strings.Join(cfg.options, ", "))
		sb.WriteString(") ")
	}
	sb.WriteString(innerSQL)
	return sb.String(), args, nil
}

// Run executes the EXPLAIN statement via exec and returns all plan output lines.
func (q *ExplainQuery) Run(ctx context.Context, exec deform.Executor) ([]string, error) {
	if ctx == nil {
		return nil, fmt.Errorf("pg: nil context")
	}
	if exec == nil {
		return nil, deform.ErrNoExecutor
	}
	sqlStr, args, err := q.ToSQL()
	if err != nil {
		return nil, err
	}
	rows, err := exec.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}
