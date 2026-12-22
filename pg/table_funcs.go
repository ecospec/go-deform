package pg

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/internal/ast"
	"github.com/ecospec/go-deform/internal/pgbridge"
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
	seen := make(map[string]struct{}, len(cols))
	for _, c := range cols {
		if err := validatePGIdent(c); err != nil {
			return fmt.Errorf("pg: invalid column name %q in %q: %w", c, alias, err)
		}
		if _, dup := seen[c]; dup {
			return fmt.Errorf("pg: duplicate column name %q in %q", c, alias)
		}
		seen[c] = struct{}{}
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

func inferPGArrayElemType[V any](col any) (string, error) {
	if t := pgbridge.ColSQLType(col); t != "" {
		return t, nil
	}
	var zero V
	switch any(zero).(type) {
	case int64, int:
		return "bigint", nil
	case int32:
		return "integer", nil
	case int16:
		return "smallint", nil
	case string:
		return "text", nil
	case bool:
		return "boolean", nil
	case float64:
		return "double precision", nil
	case float32:
		return "real", nil
	case []byte:
		return "bytea", nil
	case time.Time:
		return "timestamptz", nil
	case UUID:
		return "uuid", nil
	case Date:
		return "date", nil
	case Numeric:
		return "numeric", nil
	case Time:
		return "time", nil
	case Interval:
		return "interval", nil
	case Inet:
		return "inet", nil
	case CIDR:
		return "cidr", nil
	case MacAddr:
		return "macaddr", nil
	}
	rt := reflect.TypeFor[V]()
	switch rt.Kind() {
	case reflect.Int64, reflect.Int:
		return "bigint", nil
	case reflect.Int32:
		return "integer", nil
	case reflect.Int16:
		return "smallint", nil
	case reflect.String:
		return "text", nil
	case reflect.Bool:
		return "boolean", nil
	case reflect.Float64:
		return "double precision", nil
	case reflect.Float32:
		return "real", nil
	case reflect.Slice:
		if rt.Elem().Kind() == reflect.Uint8 {
			return "bytea", nil
		}
	}
	return "", fmt.Errorf("pg: cannot infer PostgreSQL array element type for %T; annotate column with db:\"...,type:<pgtype>\"", zero)
}

func writeTypedArrayArg(w *ast.Writer, arr any, elemType string) {
	w.AddArg(arr)
	if elemType != "" {
		w.WriteString("::")
		w.WriteString(elemType)
		w.WriteString("[]")
	}
}

// InUnnest2 emits `(c1, c2) IN (SELECT * FROM UNNEST($1::<t1>[], $2::<t2>[]))`
// extracting both slices in a single pass. Empty items emits FALSE.
func InUnnest2[T, A, B any](
	c1 deform.Expr[A], c2 deform.Expr[B],
	items []T, get1 func(T) A, get2 func(T) B,
) deform.BoolExpr {
	n1, n2 := unwrapExpr(c1), unwrapExpr(c2)
	if get1 == nil || get2 == nil {
		return errorBool(fmt.Errorf("pg: InUnnest2 requires non-nil extractor functions"))
	}
	t1, err := inferPGArrayElemType[A](c1)
	if err != nil {
		return errorBool(err)
	}
	t2, err := inferPGArrayElemType[B](c2)
	if err != nil {
		return errorBool(err)
	}
	if len(items) == 0 {
		return pgEmptyBoolCond("FALSE", n1, n2)
	}
	s1 := make(Array[A], len(items))
	s2 := make(Array[B], len(items))
	for i, item := range items {
		s1[i] = get1(item)
		s2[i] = get2(item)
	}
	return deform.BoolFromNode(&customASTNode{
		kind:         "pg_in_unnest2",
		key:          [4]any{s1, s2, t1, t2},
		children:     []ast.Node{n1, n2},
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			if w.Dialect().Name() != "postgresql" {
				return deform.ErrUnsupportedByDialect
			}
			w.WriteByte('(')
			if err := appendNode(w, n1); err != nil {
				return err
			}
			w.WriteString(", ")
			if err := appendNode(w, n2); err != nil {
				return err
			}
			w.WriteString(") IN (SELECT * FROM UNNEST(")
			writeTypedArrayArg(w, s1, t1)
			w.WriteString(", ")
			writeTypedArrayArg(w, s2, t2)
			w.WriteString("))")
			return nil
		},
	})
}

// InUnnest3 emits `(c1, c2, c3) IN (SELECT * FROM UNNEST($1::<t1>[], $2::<t2>[], $3::<t3>[]))`
// extracting all three slices in a single pass. Empty items emits FALSE.
func InUnnest3[T, A, B, C any](
	c1 deform.Expr[A], c2 deform.Expr[B], c3 deform.Expr[C],
	items []T, get1 func(T) A, get2 func(T) B, get3 func(T) C,
) deform.BoolExpr {
	n1, n2, n3 := unwrapExpr(c1), unwrapExpr(c2), unwrapExpr(c3)
	if get1 == nil || get2 == nil || get3 == nil {
		return errorBool(fmt.Errorf("pg: InUnnest3 requires non-nil extractor functions"))
	}
	t1, err := inferPGArrayElemType[A](c1)
	if err != nil {
		return errorBool(err)
	}
	t2, err := inferPGArrayElemType[B](c2)
	if err != nil {
		return errorBool(err)
	}
	t3, err := inferPGArrayElemType[C](c3)
	if err != nil {
		return errorBool(err)
	}
	if len(items) == 0 {
		return pgEmptyBoolCond("FALSE", n1, n2, n3)
	}
	s1 := make(Array[A], len(items))
	s2 := make(Array[B], len(items))
	s3 := make(Array[C], len(items))
	for i, item := range items {
		s1[i] = get1(item)
		s2[i] = get2(item)
		s3[i] = get3(item)
	}
	return deform.BoolFromNode(&customASTNode{
		kind:         "pg_in_unnest3",
		key:          [6]any{s1, s2, s3, t1, t2, t3},
		children:     []ast.Node{n1, n2, n3},
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			if w.Dialect().Name() != "postgresql" {
				return deform.ErrUnsupportedByDialect
			}
			w.WriteByte('(')
			if err := appendNode(w, n1); err != nil {
				return err
			}
			w.WriteString(", ")
			if err := appendNode(w, n2); err != nil {
				return err
			}
			w.WriteString(", ")
			if err := appendNode(w, n3); err != nil {
				return err
			}
			w.WriteString(") IN (SELECT * FROM UNNEST(")
			writeTypedArrayArg(w, s1, t1)
			w.WriteString(", ")
			writeTypedArrayArg(w, s2, t2)
			w.WriteString(", ")
			writeTypedArrayArg(w, s3, t3)
			w.WriteString("))")
			return nil
		},
	})
}

// InUnnest2Expr emits `(c1, c2) IN (SELECT * FROM UNNEST(arr1, arr2))`.
func InUnnest2Expr[A, B any](
	c1 deform.Expr[A], c2 deform.Expr[B],
	arr1 deform.Expr[Array[A]], arr2 deform.Expr[Array[B]],
) deform.BoolExpr {
	n1, n2 := unwrapExpr(c1), unwrapExpr(c2)
	a1, a2 := unwrapExpr(arr1), unwrapExpr(arr2)
	return deform.BoolFromNode(&customASTNode{
		kind:         "pg_in_unnest2_expr",
		children:     []ast.Node{n1, n2, a1, a2},
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			if w.Dialect().Name() != "postgresql" {
				return deform.ErrUnsupportedByDialect
			}
			w.WriteByte('(')
			if err := appendNode(w, n1); err != nil {
				return err
			}
			w.WriteString(", ")
			if err := appendNode(w, n2); err != nil {
				return err
			}
			w.WriteString(") IN (SELECT * FROM UNNEST(")
			if err := appendNode(w, a1); err != nil {
				return err
			}
			w.WriteString(", ")
			if err := appendNode(w, a2); err != nil {
				return err
			}
			w.WriteString("))")
			return nil
		},
	})
}

// Unnest2 builds a strongly typed two-column UNNEST($1::<t1>[], $2::<t2>[]) AS "alias"("c1", "c2")
// table source along with typed column references bound to alias.
func Unnest2[T, A, B any](
	alias string, c1 deform.WritableCol[A], c2 deform.WritableCol[B],
	items []T, get1 func(T) A, get2 func(T) B,
) (deform.TableSource, deform.Col[A], deform.Col[B]) {
	name1, ok1 := deform.ColMetaName(c1)
	name2, ok2 := deform.ColMetaName(c2)
	if !ok1 || !ok2 {
		return tableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: Unnest2 requires valid initialized columns"))), deform.Col[A]{}, deform.Col[B]{}
	}
	cols := []string{name1, name2}
	if err := validateAliasAndCols(alias, cols, 2); err != nil {
		return tableSourceFromNode(alias, errorASTNode(err)), deform.Col[A]{}, deform.Col[B]{}
	}
	if get1 == nil || get2 == nil {
		return tableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: Unnest2 requires non-nil extractor functions"))), deform.Col[A]{}, deform.Col[B]{}
	}
	t1, err := inferPGArrayElemType[A](c1)
	if err != nil {
		return tableSourceFromNode(alias, errorASTNode(err)), deform.Col[A]{}, deform.Col[B]{}
	}
	t2, err := inferPGArrayElemType[B](c2)
	if err != nil {
		return tableSourceFromNode(alias, errorASTNode(err)), deform.Col[A]{}, deform.Col[B]{}
	}
	s1 := make(Array[A], len(items))
	s2 := make(Array[B], len(items))
	for i, item := range items {
		s1[i] = get1(item)
		s2[i] = get2(item)
	}
	src := tableSourceFromNode(alias, &customASTNode{
		kind: "pg_unnest2",
		key:  [6]any{alias, cols, s1, s2, t1, t2},
		appendFn: func(w *ast.Writer) error {
			if w.Dialect().Name() != "postgresql" {
				return deform.ErrUnsupportedByDialect
			}
			w.WriteString("UNNEST(")
			writeTypedArrayArg(w, s1, t1)
			w.WriteString(", ")
			writeTypedArrayArg(w, s2, t2)
			w.WriteByte(')')
			writeTableAliasCols(w, alias, cols)
			return nil
		},
	})
	return src, deform.BindCol[A](alias, name1), deform.BindCol[B](alias, name2)
}

// Values builds a PostgreSQL (VALUES (...), (...)) AS "alias"("c1", "c2") TableSource.
func Values(alias string, cols []string, rows ...[]deform.Node) deform.TableSource {
	if err := validateAliasAndCols(alias, cols, 1); err != nil {
		return tableSourceFromNode(alias, errorASTNode(err))
	}
	if len(rows) == 0 {
		return tableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: VALUES requires at least one row")))
	}
	cleanRows := make([][]ast.Node, len(rows))
	children := make([]ast.Node, 0, len(rows)*len(cols))
	for i, r := range rows {
		if len(r) != len(cols) {
			return tableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: VALUES row %d has %d columns, expected %d", i, len(r), len(cols))))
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
	return tableSourceFromNode(alias, &customASTNode{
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
					if err := appendNode(w, cell); err != nil {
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
func GenerateSeries(start, stop deform.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("GENERATE_SERIES", sanitizeASTNode(start), sanitizeASTNode(stop))
}

// GenerateSeriesStep emits GENERATE_SERIES(start, stop, step).
func GenerateSeriesStep(start, stop, step deform.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("GENERATE_SERIES", sanitizeASTNode(start), sanitizeASTNode(stop), sanitizeASTNode(step))
}

// GenerateSeriesTimestamp emits GENERATE_SERIES(start, stop, step) for timestamps.
func GenerateSeriesTimestamp(start, stop deform.Expr[time.Time], step deform.Expr[Interval]) deform.ScalarExpr[time.Time] {
	return funcExpr[time.Time]("GENERATE_SERIES", unwrapExpr(start), unwrapExpr(stop), unwrapExpr(step))
}

// GenerateSeriesTable builds GENERATE_SERIES(start, stop [, step]) AS "alias"("colName").
func GenerateSeriesTable(alias, colName string, start, stop deform.Node, step ...deform.Node) deform.TableSource {
	if err := validateAliasAndCols(alias, []string{colName}, 1); err != nil {
		return tableSourceFromNode(alias, errorASTNode(err))
	}
	if len(step) > 1 {
		return tableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: GenerateSeriesTable accepts at most 1 step argument")))
	}
	args := []ast.Node{sanitizeASTNode(start), sanitizeASTNode(stop)}
	if len(step) == 1 {
		args = append(args, sanitizeASTNode(step[0]))
	}
	fn := funcNode("GENERATE_SERIES", args...)
	return FuncTable(alias, []string{colName}, fn)
}

// GenerateSubscripts emits GENERATE_SUBSCRIPTS(arr, dim [, reverse]).
func GenerateSubscripts(arr, dim deform.Node, reverse ...deform.Expr[bool]) deform.ScalarExpr[int64] {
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
func GenerateSubscriptsTable(alias, colName string, arr, dim deform.Node, reverse ...deform.Expr[bool]) deform.TableSource {
	if err := validateAliasAndCols(alias, []string{colName}, 1); err != nil {
		return tableSourceFromNode(alias, errorASTNode(err))
	}
	if len(reverse) > 1 {
		return tableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: GenerateSubscriptsTable accepts at most 1 reverse argument")))
	}
	args := []ast.Node{sanitizeASTNode(arr), sanitizeASTNode(dim)}
	if len(reverse) == 1 {
		args = append(args, unwrapExpr(reverse[0]))
	}
	return FuncTable(alias, []string{colName}, funcNode("GENERATE_SUBSCRIPTS", args...))
}

// UnnestTable builds UNNEST(arrays...) AS "alias"("c1", ...).
func UnnestTable(alias string, cols []string, arrays ...deform.Node) deform.TableSource {
	if err := validateAliasAndCols(alias, cols, 1); err != nil {
		return tableSourceFromNode(alias, errorASTNode(err))
	}
	if len(arrays) == 0 {
		return tableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: UnnestTable requires at least one array expression")))
	}
	if len(cols) != len(arrays) {
		return tableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: UnnestTable column count %d must match array count %d", len(cols), len(arrays))))
	}
	return FuncTable(alias, cols, funcNode("UNNEST", arrays...))
}

// UnnestWithOrdinality builds UNNEST(arr) WITH ORDINALITY AS "alias"("valCol", "ordCol").
func UnnestWithOrdinality(alias, valCol, ordCol string, arr deform.Node) deform.TableSource {
	cols := []string{valCol, ordCol}
	if err := validateAliasAndCols(alias, cols, 2); err != nil {
		return tableSourceFromNode(alias, errorASTNode(err))
	}
	ca := sanitizeASTNode(arr)
	return tableSourceFromNode(alias, &customASTNode{
		kind:     "unnest_with_ord",
		key:      [3]string{alias, valCol, ordCol},
		children: []ast.Node{ca},
		appendFn: func(w *ast.Writer) error {
			if w.Dialect().Name() != "postgresql" {
				return deform.ErrUnsupportedByDialect
			}
			w.WriteString("UNNEST(")
			if err := appendNode(w, ca); err != nil {
				return err
			}
			w.WriteString(") WITH ORDINALITY")
			writeTableAliasCols(w, alias, cols)
			return nil
		},
	})
}

// RowsFrom builds ROWS FROM (f1, f2, ...) AS "alias"("c1", ...).
func RowsFrom(alias string, cols []string, funcs ...deform.Node) deform.TableSource {
	if err := validateAliasAndCols(alias, cols, 1); err != nil {
		return tableSourceFromNode(alias, errorASTNode(err))
	}
	if len(funcs) == 0 {
		return tableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: RowsFrom requires at least one function expression")))
	}
	clean := make([]ast.Node, len(funcs))
	for i, f := range funcs {
		clean[i] = sanitizeASTNode(f)
	}
	clonedCols := slices.Clone(cols)
	return tableSourceFromNode(alias, &customASTNode{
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
				if err := appendNode(w, f); err != nil {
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
func FuncTable(alias string, cols []string, fn deform.Node) deform.TableSource {
	if err := validateAliasAndCols(alias, cols, 0); err != nil {
		return tableSourceFromNode(alias, errorASTNode(err))
	}
	cf := sanitizeASTNode(fn)
	clonedCols := slices.Clone(cols)
	return tableSourceFromNode(alias, &customASTNode{
		kind:     "func_table",
		key:      [2]any{alias, clonedCols},
		children: []ast.Node{cf},
		appendFn: func(w *ast.Writer) error {
			if err := appendNode(w, cf); err != nil {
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
	if q == nil {
		return nil
	}
	c := *q
	c.opts.RestartIdentity = true
	c.opts.ContinueIdentity = false
	return &c
}

func (q *TruncateQuery) ContinueIdentity() *TruncateQuery {
	if q == nil {
		return nil
	}
	c := *q
	c.opts.ContinueIdentity = true
	c.opts.RestartIdentity = false
	return &c
}

func (q *TruncateQuery) Cascade() *TruncateQuery {
	if q == nil {
		return nil
	}
	c := *q
	c.opts.Cascade = true
	c.opts.Restrict = false
	return &c
}

func (q *TruncateQuery) Restrict() *TruncateQuery {
	if q == nil {
		return nil
	}
	c := *q
	c.opts.Restrict = true
	c.opts.Cascade = false
	return &c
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
	var schemaOverride string
	if q.client != nil {
		dialectName, schema, err := pgbridge.InspectClient(q.client)
		if err != nil {
			return "", nil, err
		}
		if dialectName != "postgresql" {
			return "", nil, deform.ErrUnsupportedByDialect
		}
		schemaOverride = schema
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

type truncateResult struct {
	rowsAffected int64
	lastID       int64
	lastIDErr    error
}

func (r truncateResult) RowsAffected() (int64, error) { return r.rowsAffected, nil }
func (r truncateResult) LastInsertId() (int64, error) { return r.lastID, r.lastIDErr }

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

// Exec executes TRUNCATE through the configured Client, automatically participating
// in an active WithinTx transaction, hooks, and read-only guards.
func (q *TruncateQuery) Exec(ctx context.Context) (deform.Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("pg: nil context")
	}
	if q == nil || q.client == nil {
		return nil, deform.ErrNoExecutor
	}
	sqlStr, args, err := q.ToSQL()
	if err != nil {
		return nil, err
	}
	tableName := ""
	if len(q.tables) > 0 && q.tables[0] != nil {
		tableName = q.tables[0].TableAST().Name
	}
	rowsAffected, lastID, lastIDErr, err := pgbridge.ExecOnClient(ctx, q.client, string(deform.OpTruncate), tableName, sqlStr, args)
	if err != nil {
		return nil, err
	}
	return truncateResult{rowsAffected: rowsAffected, lastID: lastID, lastIDErr: lastIDErr}, nil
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

// ExplainTarget is implemented by any query builder that compiles to SQL.
type ExplainTarget interface {
	ToSQL() (string, []any, error)
}

// ExplainQuery builds an EXPLAIN statement wrapping an ExplainTarget or deform.Node.
type ExplainQuery struct {
	target ExplainTarget
	node   deform.Node
	opts   []ExplainOption
}

// Explain builds a PostgreSQL EXPLAIN [(options...)] <query> statement.
func Explain(target ExplainTarget, opts ...ExplainOption) *ExplainQuery {
	return &ExplainQuery{
		target: target,
		opts:   slices.Clone(opts),
	}
}

// ExplainNode builds a PostgreSQL EXPLAIN [(options...)] <node> statement from a raw AST Node.
func ExplainNode(n deform.Node, opts ...ExplainOption) *ExplainQuery {
	return &ExplainQuery{
		node: n,
		opts: slices.Clone(opts),
	}
}

func isNilInterfaceValue(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan:
		return rv.IsNil()
	}
	return false
}

func (q *ExplainQuery) ToSQL() (string, []any, error) {
	if q == nil || (isNilInterfaceValue(q.target) && isNilInterfaceValue(q.node)) {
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
	if !isNilInterfaceValue(q.target) {
		innerSQL, args, err = q.target.ToSQL()
	} else {
		innerSQL, args, err = ast.Compile(postgres.New(), q.node)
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
func (q *ExplainQuery) Run(ctx context.Context, exec deform.Executor) (lines []string, retErr error) {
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
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && retErr == nil {
			retErr = closeErr
		}
	}()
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
