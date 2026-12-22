package e2e

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
	"github.com/ecospec/go-deform/internal/ast"
	deformotel "github.com/ecospec/go-deform/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func allDialects() []dialect.Dialect {
	return []dialect.Dialect{
		postgres.New(),
		mysql.New(),
		mysql.New(mysql.WithSchemaMode(mysql.SchemaAsDatabase)),
		mysql.New(mysql.WithSchemaMode(mysql.SchemaAsPrefix)),
		sqlite.New(),
		sqlite.New(sqlite.WithSchemaMode(sqlite.SchemaAsAttached)),
	}
}

// TestRedTeam_Hardened_IdentifierQuoteEscaping verifies that normal delimiter
// breakout attempts in identifiers are doubled by QuoteIdent across all dialects.
func TestRedTeam_Hardened_IdentifierQuoteEscaping(t *testing.T) {
	payloads := []string{
		`users"; DROP TABLE users; --`,
		"users`; DROP TABLE users; --",
		`users' OR '1'='1`,
		"users\n; DROP TABLE users; --",
		"users/*comment*/",
		`users\"; DROP TABLE users; --`,
		"users\\`; DROP TABLE users; --",
	}
	for _, d := range allDialects() {
		b := deform.NewBuilder(d)
		for _, p := range payloads {
			u := deform.Alias(Users, p)
			sqlStr, _, err := b.SelectCol(u.ID.As(p)).From(u).ToSQL()
			if err != nil {
				t.Fatalf("%s unexpected err for %q: %v", d.Name(), p, err)
			}
			q := byte('"')
			if d.Name() == "mysql" {
				q = '`'
			}
			wantEscaped := strings.ReplaceAll(p, string(q), string([]byte{q, q}))
			if !strings.Contains(sqlStr, string(q)+wantEscaped+string(q)) {
				t.Fatalf("%s failed to escape identifier %q in %q", d.Name(), p, sqlStr)
			}
		}
	}
}

// TestRedTeam_EmptyAndNulIdentifiersAccepted proves that empty identifiers
// (As(""), OnConflictConstraint(""), NewCTE("") without columns) and NUL bytes (\x00)
// in identifiers are accepted without error at compile/NewTable time.
func TestRedTeam_EmptyAndNulIdentifiersAccepted(t *testing.T) {
	for _, d := range []dialect.Dialect{postgres.New(), mysql.New(), sqlite.New()} {
		b := deform.NewBuilder(d)

		t.Run(d.Name()+"/empty_alias_As", func(t *testing.T) {
			sqlStr, _, err := b.SelectCol(Users.ID.As("")).From(Users).ToSQL()
			if err == nil {
				t.Errorf("%s accepted empty column alias As(\"\") and produced invalid SQL: %s", d.Name(), sqlStr)
			}
		})

		t.Run(d.Name()+"/nul_in_alias", func(t *testing.T) {
			u := deform.Alias(Users, "u\x00\"; DROP TABLE users;--")
			sqlStr, _, err := b.SelectCol(u.ID).From(u).ToSQL()
			if err == nil {
				t.Errorf("%s accepted NUL byte in Alias and emitted: %q", d.Name(), sqlStr)
			}
		})

		t.Run(d.Name()+"/nul_in_col_as", func(t *testing.T) {
			sqlStr, _, err := b.SelectCol(Users.ID.As("c\x00evil")).From(Users).ToSQL()
			if err == nil {
				t.Errorf("%s accepted NUL byte in As() and emitted: %q", d.Name(), sqlStr)
			}
		})

		t.Run(d.Name()+"/nul_in_schema", func(t *testing.T) {
			u := deform.InSchema(Users, "s\x00evil")
			sqlStr, _, err := b.SelectCol(u.ID).From(u).ToSQL()
			if err == nil {
				t.Errorf("%s accepted NUL byte in InSchema() and emitted: %q", d.Name(), sqlStr)
			}
		})

		t.Run(d.Name()+"/nul_in_cte", func(t *testing.T) {
			cb := deform.NewCTE("cte\x00evil")
			id := cb.Col(Users.ID)
			cte := cb.From(Users)
			sqlStr, _, err := b.With(cte).SelectCol(id).From(cte).ToSQL()
			if err == nil {
				t.Errorf("%s accepted NUL byte in NewCTE() and emitted: %q", d.Name(), sqlStr)
			}
		})
	}

	t.Run("postgres/empty_on_conflict_constraint", func(t *testing.T) {
		pg := deform.NewBuilder(postgres.New())
		sqlStr, _, err := pg.Insert(Users).Set(Users.Email, "a@b.c").
			OnConflictConstraint("").DoNothing().ToSQL()
		if err == nil {
			t.Errorf("accepted empty OnConflictConstraint(\"\") and emitted: %s", sqlStr)
		}
	})

	t.Run("newtable_nul_tag", func(t *testing.T) {
		didPanic := false
		func() {
			defer func() {
				if recover() != nil {
					didPanic = true
				}
			}()
			_ = deform.NewTable(struct {
				deform.Meta `table:"users\x00evil" schema:"auth\x00x"`
				ID          deform.Col[int64] `db:"id\x00evil"`
			}{})
		}()
		if !didPanic {
			t.Errorf("NewTable accepted NUL bytes in table/schema/db tags without validation error/panic")
		}
	})
}

// TestRedTeam_Hardened_JSONPathInjection verifies that SQL injection attempts
// via JSONCol.Path* are rejected by ast.JSONPathParts across all dialects.
func TestRedTeam_Hardened_JSONPathInjection(t *testing.T) {
	badPaths := []string{
		"",
		"$a",
		"$.",
		"$.a..b",
		"$.a' OR '1'='1",
		"$.a'); DROP TABLE users;--",
		"$.a\"; DROP TABLE users;--",
		"$.a`",
		"$.a\\'",
		"$.a\x00b",
		"$.a\nb",
		"$.a}",
		"$.a,b",
		"$.a b",
		"$.a[0]",
		"$.1bad",
	}
	for _, d := range allDialects() {
		b := deform.NewBuilder(d)
		for _, p := range badPaths {
			for _, expr := range []deform.Expr[string]{
				Users.Metadata.PathText(p),
				Users.Metadata.Path[string](p),
			} {
				_, _, err := b.SelectCol(expr).From(Users).ToSQL()
				if !errors.Is(err, deform.ErrUnsupportedByDialect) {
					t.Fatalf("%s Path(%q): got err=%v, want ErrUnsupportedByDialect", d.Name(), p, err)
				}
			}
			_, _, err := b.SelectCol(Users.Metadata.PathInt(p)).From(Users).ToSQL()
			if !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("%s PathInt(%q): got err=%v, want ErrUnsupportedByDialect", d.Name(), p, err)
			}
		}
	}
}

// TestRedTeam_JSONPathPointerAndZeroColBugs tests JSONCol.Path[V] with
// pointer/sql.Null types and uninitialized JSONCol[T]{}.
func TestRedTeam_JSONPathPointerAndZeroColBugs(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())

	t.Run("Path_star_string_uses_raw_operator", func(t *testing.T) {
		sqlStr, _, err := pg.SelectCol(Users.Metadata.Path[*string]("$.role")).From(Users).ToSQL()
		if err != nil {
			t.Fatal(err)
		}
		// Path[*string] should extract text (#>>), not JSONB raw (#>) which returns `"admin"` with quotes.
		if !strings.Contains(sqlStr, "#>>") {
			t.Errorf("Path[*string] used raw #> instead of text #>>: %s", sqlStr)
		}
	})

	t.Run("Path_sql_Null_string_uses_raw_operator", func(t *testing.T) {
		sqlStr, _, err := pg.SelectCol(Users.Metadata.Path[sql.Null[string]]("$.role")).From(Users).ToSQL()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(sqlStr, "#>>") {
			t.Errorf("Path[sql.Null[string]] used raw #> instead of text #>>: %s", sqlStr)
		}
	})

	t.Run("zero_JSONCol_PathText_corrupt_SQL", func(t *testing.T) {
		var zeroCol deform.JSONCol[UserMetadata]
		sqlStr, _, err := pg.SelectCol(zeroCol.PathText("$.role")).From(Users).ToSQL()
		if err == nil {
			t.Errorf("zero-value JSONCol.PathText returned err=nil and emitted corrupt SQL: %s", sqlStr)
		}
	})

	t.Run("zero_JSONCol_Contains_corrupt_SQL", func(t *testing.T) {
		var zeroCol deform.JSONCol[UserMetadata]
		sqlStr, _, err := pg.SelectCol(Users.ID).From(Users).Where(zeroCol.Contains(map[string]any{"a": 1})).ToSQL()
		if err == nil {
			t.Errorf("zero-value JSONCol.Contains returned err=nil and emitted corrupt SQL: %s", sqlStr)
		}
	})
}

// TestRedTeam_RawPlaceholderLiteralAndCommentCorruption proves Raw/RawCond
// miscounts '?' inside SQL string literals and SQL comments, corrupting SQL or failing.
func TestRedTeam_RawPlaceholderLiteralAndCommentCorruption(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())

	t.Run("question_mark_in_string_literal_with_trailing_param", func(t *testing.T) {
		sqlStr, args, err := pg.SelectCol(Users.ID).From(Users).
			Where(deform.RawCond("name = '?' AND id = ?", int64(42))).ToSQL()
		if err != nil || strings.Contains(sqlStr, "'$1'") || !strings.Contains(sqlStr, "'?'") || len(args) != 1 {
			t.Errorf("RawCond corrupted/rejected literal '?': sql=%q args=%v err=%v", sqlStr, args, err)
		}
	})

	t.Run("question_mark_only_in_string_literal_corrupts_SQL", func(t *testing.T) {
		// 1 '?' inside string literal + 1 arg -> silently replaces '?' inside quotes with '$1'!
		sqlStr, args, err := pg.SelectCol(Users.ID).From(Users).
			Where(deform.RawCond("name = '?'", int64(42))).ToSQL()
		if err == nil && strings.Contains(sqlStr, "'$1'") {
			t.Errorf("RawCond rewrote '?' inside string literal into '$1': sql=%q args=%v", sqlStr, args)
		}
	})

	t.Run("question_mark_in_line_comment", func(t *testing.T) {
		sqlStr, args, err := pg.SelectCol(Users.ID).From(Users).
			Where(deform.RawCond("-- is id valid?\n\"users\".\"id\" = ?", int64(1))).ToSQL()
		if err != nil {
			t.Errorf("RawCond miscounted '?' in -- comment: sql=%q args=%v err=%v", sqlStr, args, err)
		}
	})

	t.Run("question_mark_in_block_comment", func(t *testing.T) {
		sqlStr, args, err := pg.SelectCol(Users.ID).From(Users).
			Where(deform.RawCond("/* why? */ \"users\".\"id\" = ?", int64(1))).ToSQL()
		if err != nil {
			t.Errorf("RawCond miscounted '?' in /* */ comment: sql=%q args=%v err=%v", sqlStr, args, err)
		}
	})
}

// TestRedTeam_CountWrappingBugs demonstrates semantic & SQL errors in SelectQuery.Count/ToCountSQL.
func TestRedTeam_CountWrappingBugs(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())
	my := deform.NewBuilder(mysql.New())

	t.Run("aggregate_without_group_by_not_wrapped", func(t *testing.T) {
		// SELECT COUNT(*) FROM users returns 1 row, NOT len(users) rows!
		q := pg.SelectCol(deform.CountAll()).From(Users)
		cntSQL, _, err := q.ToCountSQL()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(cntSQL, "FROM (SELECT COUNT(*)") {
			t.Errorf("ToCountSQL on ungrouped aggregate did not wrap subquery (counts table rows instead of 1 result row): %s", cntSQL)
		}
	})

	t.Run("sum_without_group_by_not_wrapped", func(t *testing.T) {
		q := pg.SelectCol(deform.Sum(Users.Balance)).From(Users)
		cntSQL, _, err := q.ToCountSQL()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(cntSQL, "FROM (SELECT SUM(") {
			t.Errorf("ToCountSQL on ungrouped SUM did not wrap subquery: %s", cntSQL)
		}
	})

	t.Run("mysql_distinct_join_duplicate_col_name", func(t *testing.T) {
		// Round 2 verified: ToCountSQL disambiguates duplicate column names inside _deform_cnt.
		q := my.Select2(Users.ID, Orders.ID).From(Users).Join(Orders, Orders.UserID.EqCol(Users.ID)).Distinct()
		cntSQL, _, err := q.ToCountSQL()
		if err != nil {
			t.Fatalf("MySQL ToCountSQL failed: %v", err)
		}
		if strings.Contains(cntSQL, "SELECT DISTINCT `users`.`id`, `orders`.`id` FROM") || !strings.Contains(cntSQL, "`_deform_c0`") {
			t.Errorf("MySQL ToCountSQL failed to disambiguate duplicate `id` columns: %s", cntSQL)
		}
	})
}

// TestRedTeam_SetOpOrderingAndForUpdateBugs demonstrates invalid SQL generated for
// compound queries with aliased ORDER BY or FOR UPDATE.
func TestRedTeam_SetOpOrderingAndForUpdateBugs(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())

	t.Run("union_order_by_aliased_column_with_As", func(t *testing.T) {
		q1 := pg.SelectCol(Users.Name.As("uname")).From(Users)
		q2 := pg.SelectCol(Tenants.Name.As("uname")).From(Tenants)
		sqlStr, _, err := q1.Union(q2).OrderBy(Users.Name.As("uname").Asc()).ToSQL()
		if err == nil && strings.Contains(sqlStr, `ORDER BY "users"."name" AS "uname"`) {
			t.Errorf("Union OrderBy emitted invalid 'AS' inside ORDER BY: %s", sqlStr)
		}
	})

	t.Run("union_for_update_accepted_at_compile", func(t *testing.T) {
		q1 := pg.SelectCol(Users.ID).From(Users)
		q2 := pg.SelectCol(Tenants.ID).From(Tenants)
		sqlStr, _, err := q1.Union(q2).ForUpdate().ToSQL()
		if err == nil {
			t.Errorf("Union().ForUpdate() compiled without error despite being invalid in PostgreSQL/MySQL: %s", sqlStr)
		}
	})
}

// TestRedTeam_BatchToSQLIgnoresBatchSize proves BatchInsertQuery.ToSQL() and
// BatchInsertQuery.Returning().ToSQL() emit all rows in one statement, ignoring BatchSize(n).
func TestRedTeam_BatchToSQLIgnoresBatchSize(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())
	q := pg.InsertBatch(Tenants, []string{"a", "b", "c"}, func(s string, w *deform.RowWriter) {
		w.Set(Tenants.Slug, s)
		w.Set(Tenants.Name, s)
	}).BatchSize(1)

	sqlStr, args, err := q.ToSQL()
	if err == nil && len(args) > 2 {
		t.Errorf("BatchInsertQuery.ToSQL() ignored BatchSize(1) and emitted all %d rows in one SQL (%s)", len(args)/2, sqlStr)
	}
	retSQL, retArgs, retErr := q.ReturningCol(Tenants.ID).ToSQL()
	if retErr == nil && len(retArgs) > 2 {
		t.Errorf("BatchInsertQuery.Returning().ToSQL() ignored BatchSize(1) and emitted all %d rows (%s)", len(retArgs)/2, retSQL)
	}
}

// TestRedTeam_SelectOneOverwritesLimitExpr proves SelectQuery.One overwrites LimitExpr
// because One checks !q.hasLimit, ignoring q.extra.limitExpr.
func TestRedTeam_SelectOneOverwritesLimitExpr(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())
	q := pg.SelectCol(Users.ID).From(Users).LimitExpr(deform.Val(0))
	// Inspect what One's cloned query builds by simulating One's logic vs checking if LimitExpr is preserved.
	var seenSQL string
	var seenArgs []any
	exec := &captureExec{
		onQuery: func(sqlStr string, args []any) {
			seenSQL = sqlStr
			seenArgs = args
		},
	}
	qLive := deform.NewClient(exec, postgres.New()).SelectCol(Users.ID).From(Users).LimitExpr(deform.Val(0))
	_, _ = qLive.One(t.Context())
	_ = q
	if !strings.Contains(seenSQL, "LIMIT $1") || len(seenArgs) != 1 {
		t.Errorf("One() clobbered LimitExpr(Val(0)) with hardcoded LIMIT 1: sql=%q args=%v", seenSQL, seenArgs)
	}
}

type captureExec struct {
	onQuery func(string, []any)
}

func (e *captureExec) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return nil, nil
}
func (e *captureExec) QueryContext(_ context.Context, q string, args ...any) (deform.Rows, error) {
	if e.onQuery != nil {
		e.onQuery(q, args)
	}
	return nil, errors.New("stop")
}

// TestRedTeam_NilAndZeroValuePanicsOrCorruptSQL tests nil pointers, typed nils,
// and uninitialized structs across the public API. Any panic or silent corrupt SQL fails loudly.
func TestRedTeam_NilAndZeroValuePanicsOrCorruptSQL(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())

	type panicCase struct {
		name string
		fn   func() (string, []any, error)
	}

	var uninitTable struct {
		deform.Meta `table:"users"`
		ID          deform.Col[int64] `db:"id"`
	}

	cases := []panicCase{
		{"Select_nil_fn", func() (string, []any, error) { return pg.Select[int](nil).From(Users).ToSQL() }},
		{"SelectCol_nil_expr", func() (string, []any, error) { return pg.SelectCol[int64](nil).From(Users).ToSQL() }},
		{"Select2_nil_exprs", func() (string, []any, error) { return pg.Select2[int64, int64](nil, nil).From(Users).ToSQL() }},
		{"Returning_nil_fn", func() (string, []any, error) {
			return pg.Insert(Users).Set(Users.Name, "a").Returning[int](nil).ToSQL()
		}},
		{"ReturningCol_nil_expr", func() (string, []any, error) {
			return pg.Insert(Users).Set(Users.Name, "a").ReturningCol[int64](nil).ToSQL()
		}},
		{"From_typed_nil_SubQuery", func() (string, []any, error) {
			return pg.SelectCol(Users.ID).From((*deform.SubQuery)(nil)).ToSQL()
		}},
		{"Join_typed_nil_SubQuery", func() (string, []any, error) {
			return pg.SelectCol(Users.ID).From(Users).Join((*deform.SubQuery)(nil), deform.True()).ToSQL()
		}},
		{"With_typed_nil_SubQuery", func() (string, []any, error) {
			return pg.With((*deform.SubQuery)(nil)).SelectCol(Users.ID).From(Users).ToSQL()
		}},
		{"With_typed_nil_RecursiveCTE", func() (string, []any, error) {
			return pg.With((*deform.RecursiveCTE)(nil)).SelectCol(Users.ID).From(Users).ToSQL()
		}},
		{"InsertFrom_typed_nil_SubQuery", func() (string, []any, error) {
			return pg.InsertFrom(Users).Cols(Users.ID).Query((*deform.SubQuery)(nil)).ToSQL()
		}},
		{"EqCol_nil", func() (string, []any, error) {
			return pg.SelectCol(Users.ID).From(Users).Where(Users.ID.EqCol(nil)).ToSQL()
		}},
		{"BetweenExpr_nil", func() (string, []any, error) {
			return pg.SelectCol(Users.ID).From(Users).Where(Users.ID.BetweenExpr(nil, nil)).ToSQL()
		}},
		{"AddExpr_nil", func() (string, []any, error) {
			return pg.SelectCol(Users.ID.AddExpr(nil)).From(Users).ToSQL()
		}},
		{"LikeExpr_nil", func() (string, []any, error) {
			return pg.SelectCol(Users.ID).From(Users).Where(Users.Name.LikeExpr(nil)).ToSQL()
		}},
		{"ILikeExpr_nil", func() (string, []any, error) {
			return pg.SelectCol(Users.ID).From(Users).Where(Users.Name.ILikeExpr(nil)).ToSQL()
		}},
		{"InSub_nil", func() (string, []any, error) {
			return pg.SelectCol(Users.ID).From(Users).Where(Users.ID.InSub(nil)).ToSQL()
		}},
		{"Exists_nil", func() (string, []any, error) {
			return pg.SelectCol(Users.ID).From(Users).Where(deform.Exists(nil)).ToSQL()
		}},
		{"Scalar_nil", func() (string, []any, error) {
			return pg.SelectCol(deform.Scalar[int64](nil)).From(Users).ToSQL()
		}},
		{"Coalesce_nil_elem", func() (string, []any, error) {
			return pg.SelectCol(deform.Coalesce[int64](nil)).From(Users).ToSQL()
		}},
		{"NullIf_nil", func() (string, []any, error) {
			return pg.SelectCol(deform.NullIf[int64](nil, nil)).From(Users).ToSQL()
		}},
		{"CastInt_nil", func() (string, []any, error) {
			return pg.SelectCol(deform.CastInt[int64](nil)).From(Users).ToSQL()
		}},
		{"When_nil_then", func() (string, []any, error) {
			return pg.SelectCol(deform.When[int64](deform.True(), nil).End()).From(Users).ToSQL()
		}},
		{"Lag_nil_expr", func() (string, []any, error) {
			return pg.SelectCol(deform.Lag[int64](nil, 1).Over(deform.Window())).From(Users).ToSQL()
		}},
		{"PartitionBy_nil", func() (string, []any, error) {
			return pg.SelectCol(deform.RowNumber().Over(deform.PartitionBy(nil))).From(Users).ToSQL()
		}},
		{"OrderBy_zero_OrderExpr", func() (string, []any, error) {
			return pg.SelectCol(Users.ID).From(Users).OrderBy(deform.OrderExpr{}).ToSQL()
		}},
		{"GroupBy_nil", func() (string, []any, error) {
			return pg.SelectCol(Users.ID).From(Users).GroupBy(nil).ToSQL()
		}},
		{"DistinctOn_nil", func() (string, []any, error) {
			return pg.SelectCol(Users.ID).From(Users).DistinctOn(nil).ToSQL()
		}},
		{"Raw_typed_nil_SubQuery", func() (string, []any, error) {
			return pg.SelectCol(deform.Raw[int64]("?", (*deform.SubQuery)(nil))).ToSQL()
		}},
		{"Raw_typed_nil_SelectQuery", func() (string, []any, error) {
			return pg.SelectCol(deform.Raw[int64]("?", (*deform.SelectQuery[int64])(nil))).ToSQL()
		}},
		{"zero_ScalarExpr", func() (string, []any, error) {
			return pg.SelectCol(deform.ScalarExpr[int64]{}).From(Users).ToSQL()
		}},
		{"Sum_nil_emits_SUM_star", func() (string, []any, error) {
			return pg.SelectCol(deform.Sum[int64](nil)).From(Users).ToSQL()
		}},
		{"uninitialized_Col_emits_corrupt_SQL", func() (string, []any, error) {
			return pg.SelectCol(Users.ID).From(Users).Where(uninitTable.ID.Eq(1)).ToSQL()
		}},
		{"LimitExpr_zero_Col_emits_corrupt_SQL", func() (string, []any, error) {
			return pg.SelectCol(Users.ID).From(Users).LimitExpr(deform.Col[int]{}).ToSQL()
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var panicked any
			var sqlStr string
			var err error
			func() {
				defer func() {
					panicked = recover()
				}()
				sqlStr, _, err = tc.fn()
			}()
			if panicked != nil {
				t.Errorf("panicked on %s: %v", tc.name, panicked)
				return
			}
			if err == nil {
				t.Errorf("%s succeeded without error and emitted corrupt SQL: %q", tc.name, sqlStr)
			}
		})
	}
}

type panicRows struct {
	idx    int
	closed int
}

func (r *panicRows) Next() bool {
	if r.idx == 0 {
		r.idx++
		return true
	}
	return false
}
func (r *panicRows) Scan(dest ...any) error {
	*(dest[0].(*int64)) = 1
	return nil
}
func (r *panicRows) Err() error   { return nil }
func (r *panicRows) Close() error { r.closed++; return nil }

type panicExec struct{ rows *panicRows }

func (e *panicExec) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return nil, nil
}
func (e *panicExec) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return e.rows, nil
}

// TestRedTeam_PanicInRowMapperHookReportsSuccess verifies that when a Row mapper
// callback panics, rows are closed (good) AND hooks/OTel receive a non-nil error.
func TestRedTeam_PanicInRowMapperHookReportsSuccess(t *testing.T) {
	rows := &panicRows{}
	sr := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(sr))
	defer func() { _ = tp.Shutdown(context.Background()) }()
	mr := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(mr))
	defer func() { _ = mp.Shutdown(context.Background()) }()

	var hookErr error
	var hookCalled bool
	recHook := hookFunc(func(ctx context.Context, _ *deform.HookInfo) (context.Context, func(deform.HookResult)) {
		return ctx, func(res deform.HookResult) {
			hookCalled = true
			hookErr = res.Err
		}
	})

	c := deform.NewClient(&panicExec{rows: rows}, postgres.New(),
		deform.WithHooks(recHook, deformotel.NewHook(
			deformotel.WithTracerProvider(tp),
			deformotel.WithMeterProvider(mp),
		)),
	)

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = c.Select(func(r *deform.Row) int64 {
			id := r.Get(Users.ID)
			if id == 1 {
				panic("mapper boom")
			}
			return id
		}).From(Users).All(t.Context())
	}()

	if recovered != "mapper boom" {
		t.Fatalf("panic was not propagated: %v", recovered)
	}
	if rows.closed != 1 {
		t.Errorf("rows.Close was not called on mapper panic: closed=%d", rows.closed)
	}
	if !hookCalled || hookErr == nil {
		t.Errorf("hook received Err=%v (nil!) after mapper panic; OTel span recorded OK for a crashed query", hookErr)
	}
}

type hookFunc func(context.Context, *deform.HookInfo) (context.Context, func(deform.HookResult))

func (h hookFunc) Before(ctx context.Context, info *deform.HookInfo) (context.Context, func(deform.HookResult)) {
	return h(ctx, info)
}

// TestRedTeam_Hardened_ImmutabilityAndConcurrencyRace hammers every builder type
// concurrently under -race to verify README's immutability & branching guarantees.
func TestRedTeam_Hardened_ImmutabilityAndConcurrencyRace(t *testing.T) {
	b := deform.NewBuilder(postgres.New())
	u2 := deform.Alias(Users, "u2")

	cb := deform.NewCTE("active")
	cteID := cb.Col(Users.ID)
	cte := cb.From(Users).Where(Users.Status.Eq("active"))

	cb2 := deform.NewCTE("other")
	_ = cb2.Col(Users.ID)
	cte2 := cb2.From(Users)

	baseSel := b.With(cte).Select(func(r *deform.Row) int64 { return r.Get(Users.ID) }).
		From(Users).
		Join(u2, Users.ManagerID.EqCol(u2.ID)).
		Where(Users.ID.Gt(0)).
		GroupBy(Users.ID).
		OrderBy(Users.ID.Asc()).
		DistinctOn(Users.ID)

	baseIns := b.Insert(Users).Set(Users.TenantID, 1)
	baseConf := baseIns.OnConflict(Users.Email)
	baseConfUpd := baseConf.DoUpdate().Set(Users.Name, "init")
	baseUpd := b.Update(Users).Set(Users.Name, "base").Where(Users.ID.Gt(0))
	baseDel := b.Delete(Users).Where(Users.ID.Gt(0))
	baseCase := deform.When(Users.Balance.Gt(100), deform.Val("vip"))
	baseWin := deform.PartitionBy(Users.TenantID).OrderBy(Users.ID.Asc())

	compiled := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
		return b.SelectCol(Users.ID).From(Users).Where(Users.ID.EqExpr(p.Value())).SelectQuery
	})

	wantSelSQL, wantSelArgs, err := baseSel.ToSQL()
	if err != nil {
		t.Fatal(err)
	}
	wantCountSQL, _, err := baseSel.ToCountSQL()
	if err != nil {
		t.Fatal(err)
	}

	const workers = 24
	const iters = 30
	var wg sync.WaitGroup
	for g := range workers {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range iters {
				alias := deform.Alias(Users, fmt.Sprintf("j_%d_%d", id, i))
				s := baseSel.
					LeftJoin(alias, Users.ID.EqCol(alias.ID)).
					Where(Users.Balance.Gt(int64(i))).
					OrWhere(Users.Name.Eq("x")).
					GroupBy(Users.Name).
					Having(deform.CountAll().Gt(1)).
					OrderBy(Users.Balance.Desc()).
					DistinctOn(Users.Name).
					Limit(10).
					Offset(i)
				if _, _, err := s.ToSQL(); err != nil {
					t.Errorf("branch Select ToSQL: %v", err)
					return
				}
				if _, _, err := s.ToCountSQL(); err != nil {
					t.Errorf("branch Select ToCountSQL: %v", err)
					return
				}
				if _, _, err := s.Union(b.SelectCol(Users.ID).From(Users).SelectQuery).ToSQL(); err != nil {
					t.Errorf("branch Union ToSQL: %v", err)
					return
				}

				_ = b.With(cte2).SelectCol(cteID).From(cte)
				if _, _, err := baseIns.Set(Users.Name, fmt.Sprintf("n%d", i)).ToSQL(); err != nil {
					t.Errorf("branch Insert ToSQL: %v", err)
					return
				}
				if _, _, err := baseConf.IndexWhere(Users.DeletedAt.IsNull()).DoNothing().ToSQL(); err != nil {
					t.Errorf("branch Conflict DoNothing: %v", err)
					return
				}
				if _, _, err := baseConfUpd.Set(Users.Balance, int64(i)).Where(Users.ID.Gt(int64(i))).ToSQL(); err != nil {
					t.Errorf("branch ConflictUpdate: %v", err)
					return
				}
				if _, _, err := baseUpd.Set(Users.Balance, int64(i)).Join(alias, Users.ID.EqCol(alias.ID)).Where(Users.ID.Eq(int64(i))).ToSQL(); err != nil {
					t.Errorf("branch Update: %v", err)
					return
				}
				if _, _, err := baseDel.Join(alias, Users.ID.EqCol(alias.ID)).OrWhere(Users.ID.Eq(int64(i))).ToSQL(); err != nil {
					t.Errorf("branch Delete: %v", err)
					return
				}
				_ = baseCase.When(Users.Balance.Gt(int64(i)), deform.Val("mid")).Else(deform.Val("low"))
				_ = baseWin.PartitionBy(Users.Status).OrderBy(Users.Balance.Desc())
				_, args := compiled.Bind(int64(id*100 + i))
				if len(args) != 1 || args[0] != int64(id*100+i) {
					t.Errorf("compiled Bind args mismatch: %v", args)
					return
				}
			}
		}(g)
	}
	wg.Wait()

	gotSelSQL, gotSelArgs, err := baseSel.ToSQL()
	if err != nil || gotSelSQL != wantSelSQL || len(gotSelArgs) != len(wantSelArgs) {
		t.Fatalf("baseSel mutated: got %q %v, want %q %v", gotSelSQL, gotSelArgs, wantSelSQL, wantSelArgs)
	}
	gotCountSQL, _, err := baseSel.ToCountSQL()
	if err != nil || gotCountSQL != wantCountSQL {
		t.Fatalf("baseSel count mutated: got %q, want %q", gotCountSQL, wantCountSQL)
	}
}

// TestRedTeam_CompiledWithClientIgnoresDialectOptions proves CompiledQuery.WithClient
// accepts a client with an incompatible mysql SchemaMode or LegacyValuesFunc.
func TestRedTeam_CompiledWithClientIgnoresDialectOptions(t *testing.T) {
	b := deform.NewBuilder(mysql.New(mysql.WithSchemaMode(mysql.SchemaAsDatabase)))
	compiled := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
		return b.SelectCol(Sessions.ID).From(Sessions).Where(Sessions.ID.EqExpr(p.Value())).SelectQuery
	})
	incompatible := deform.NewClient(&captureExec{}, mysql.New(mysql.WithSchemaMode(mysql.SchemaIgnore)))
	rebound := compiled.WithClient(incompatible)
	// SQL was compiled with `auth`.`sessions`, yet incompatible client uses SchemaIgnore (`sessions`)!
	_, err := rebound.All(t.Context(), 1)
	if err == nil || strings.Contains(err.Error(), "stop") {
		t.Errorf("WithClient allowed binding `auth`.`sessions` SQL to a SchemaIgnore MySQL client without error (SQL=%s)", compiled.SQL())
	}
}

// TestRedTeam_DeepAndMassiveAST checks deep And/Or nesting and 65536-param In() generation.
func TestRedTeam_DeepAndMassiveAST(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())

	t.Run("deep_and_tree_5000", func(t *testing.T) {
		var cond deform.BoolExpr = Users.ID.Eq(0)
		for i := 1; i < 5000; i++ {
			cond = deform.And(cond, Users.ID.Eq(int64(i)))
		}
		sqlStr, args, err := pg.SelectCol(Users.ID).From(Users).Where(cond).ToSQL()
		if err != nil || len(args) != 5000 || !strings.Contains(sqlStr, "$5000") {
			t.Fatalf("deep And failed: err=%v args=%d", err, len(args))
		}
	})

	t.Run("massive_in_65536", func(t *testing.T) {
		ids := make([]int64, 65536)
		for i := range ids {
			ids[i] = int64(i + 1)
		}
		sqlStr, args, err := pg.SelectCol(Users.ID).From(Users).Where(Users.ID.In(ids...)).ToSQL()
		if err != nil || len(args) != 65536 || !strings.Contains(sqlStr, "$65536") {
			t.Fatalf("65536 IN SQL build failed: err=%v args=%d", err, len(args))
		}
	})
}

func FuzzRedTeam_QuoteIdent(f *testing.F) {
	for _, seed := range []string{"users", `a"b`, "a`b", `"; DROP TABLE users; --`, "\x00", "a\nb\rc", `\"`, "\\`"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, ident string) {
		for _, q := range []byte{'"', '`'} {
			out := ast.QuoteIdent(q, ident)
			if len(out) < 2 || out[0] != q || out[len(out)-1] != q {
				t.Fatalf("unwrapped output %q for %q", out, ident)
			}
			inner := out[1 : len(out)-1]
			// Every quote byte inside inner must be paired.
			for i := 0; i < len(inner); i++ {
				if inner[i] == q {
					if i+1 >= len(inner) || inner[i+1] != q {
						t.Fatalf("unescaped quote at %d in %q (input %q)", i, out, ident)
					}
					i++
				}
			}
			unquoted := strings.ReplaceAll(inner, string([]byte{q, q}), string(q))
			if unquoted != ident {
				t.Fatalf("roundtrip mismatch: got %q, want %q", unquoted, ident)
			}
		}
	})
}

func FuzzRedTeam_JSONPath(f *testing.F) {
	for _, seed := range []string{"$", "$.a", "$.a.b", "$.null", "$.a'b", "$.a\"", "$.a\\", "$.a\x00", "$.a[0]", "$.123", "$.café"} {
		f.Add(seed, uint8(0))
		f.Add(seed, uint8(1))
		f.Add(seed, uint8(4))
	}
	f.Fuzz(func(t *testing.T, path string, kindByte uint8) {
		kind := ast.JSONValueKind(kindByte % 7)
		for _, d := range []dialect.Dialect{postgres.New(), mysql.New(), sqlite.New()} {
			b := deform.NewBuilder(d)
			switch kind {
			case ast.JSONText:
				_, _, _ = b.SelectCol(Users.Metadata.PathText(path)).From(Users).ToSQL()
			case ast.JSONInt:
				_, _, _ = b.SelectCol(Users.Metadata.PathInt(path)).From(Users).ToSQL()
			case ast.JSONFloat:
				_, _, _ = b.SelectCol(Users.Metadata.PathFloat(path)).From(Users).ToSQL()
			case ast.JSONBool:
				_, _, _ = b.SelectCol(Users.Metadata.PathBool(path)).From(Users).ToSQL()
			case ast.JSONRaw:
				_, _, _ = b.SelectCol(Users.Metadata.Path[UserMetadata](path)).From(Users).ToSQL()
			}
			sqlStr, _, err := ast.Compile(d, ast.NodeFunc(func(w *ast.Writer) error {
				return d.WriteJSONPath(w, Users.Metadata, path, kind)
			}))
			if err != nil {
				continue
			}
			if strings.ContainsAny(sqlStr, ";\x00\\") {
				t.Fatalf("%s accepted dangerous characters in path %q -> %q", d.Name(), path, sqlStr)
			}
		}
	})
}

func FuzzRedTeam_RawAndAST(f *testing.F) {
	f.Add("? = ?", "alice", int64(1))
	f.Add("?? = ?", "alice", int64(2))
	f.Add("'?' = ?", "bob", int64(3))
	f.Add("-- ?\n?", "carol", int64(4))
	f.Add("E'it\\'s ?' = ?", "dave", int64(5))
	f.Add("$$?$$ = ? /* /* ? */ ? */", "eve", int64(6))
	f.Add("? # ignore ?\n AND ?", "frank", int64(7))
	f.Fuzz(func(t *testing.T, tpl string, s string, n int64) {
		for _, d := range []dialect.Dialect{postgres.New(), mysql.New(), sqlite.New()} {
			b := deform.NewBuilder(d)
			q := b.SelectCol(Users.ID).From(Users).
				Where(deform.RawCond(tpl, s, n)).
				Where(Users.Name.Eq(s)).
				Limit(1)
			sqlStr, args, err := q.ToSQL()
			if err == nil && len(args) == 0 && strings.Contains(sqlStr, "$1") {
				t.Fatalf("placeholder/arg mismatch: %q %v", sqlStr, args)
			}
			_, _, _ = q.ToCountSQL()
		}
	})
}

// --- Round 2 Adversarial Bypass & Verification Tests ---

// TestRedTeamR2_NilReceiversAndNewHelpers probes nil/typed-nil safety on Tuple2..5Query
// chain methods, Client modifiers, CaseBuilder, RecursiveAnchorBuilder, nil context,
// and all newly added Round 2 helpers.
func TestRedTeamR2_NilReceiversAndNewHelpers(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())
	my := deform.NewBuilder(mysql.New())
	sq := deform.NewBuilder(sqlite.New())
	ctx := t.Context()

	assertNoPanicErr := func(t *testing.T, name string, fn func() error) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("PANIC on %s: %v", name, r)
				}
			}()
			if err := fn(); err == nil {
				t.Errorf("%s returned err=nil, want explicit error", name)
			}
		})
	}

	// Known Round 2 bypass: Tuple2..Tuple5Query embed chain[R,S,P] with value receivers,
	// so promoted chain methods dereference typed-nil pointers before entering chain!
	var nilT2 *deform.Tuple2Query[int64, string]
	var nilT3 *deform.Tuple3Query[int64, string, bool]
	var nilT4 *deform.Tuple4Query[int64, string, bool, int64]
	var nilT5 *deform.Tuple5Query[int64, string, bool, int64, string]
	assertNoPanicErr(t, "nil_Tuple2Query_From", func() error { _, _, err := nilT2.From(Users).ToSQL(); return err })
	assertNoPanicErr(t, "nil_Tuple2Query_Where", func() error { _, _, err := nilT2.Where(deform.True()).ToSQL(); return err })
	assertNoPanicErr(t, "nil_Tuple2Query_ForUpdateSkipLocked", func() error { _, _, err := nilT2.ForUpdateSkipLocked().ToSQL(); return err })
	assertNoPanicErr(t, "nil_Tuple2Query_ForUpdateNoWait", func() error { _, _, err := nilT2.ForUpdateNoWait().ToSQL(); return err })
	assertNoPanicErr(t, "nil_Tuple3Query_Limit", func() error { _, _, err := nilT3.Limit(1).ToSQL(); return err })
	assertNoPanicErr(t, "nil_Tuple4Query_OrderBy", func() error { _, _, err := nilT4.OrderBy(Users.ID.Asc()).ToSQL(); return err })
	assertNoPanicErr(t, "nil_Tuple5Query_Distinct", func() error { _, _, err := nilT5.Distinct().ToSQL(); return err })

	// Nil *Client modifiers
	var nilClient *deform.Client
	assertNoPanicErr(t, "nil_Client_WithSchema", func() error {
		_, _, err := nilClient.WithSchema("auth").SelectCol(Users.ID).From(Users).ToSQL()
		return err
	})
	assertNoPanicErr(t, "nil_Client_WithExecutor", func() error {
		_, _, err := nilClient.WithExecutor(nil).SelectCol(Users.ID).From(Users).ToSQL()
		return err
	})
	assertNoPanicErr(t, "nil_Client_With", func() error { _, _, err := nilClient.With().SelectCol(Users.ID).From(Users).ToSQL(); return err })

	// Nil *CaseBuilder and *RecursiveAnchorBuilder
	var nilCase *deform.CaseBuilder[int64]
	var nilAnchor *deform.RecursiveAnchorBuilder
	assertNoPanicErr(t, "nil_CaseBuilder_When", func() error {
		_, _, err := pg.SelectCol(nilCase.When(deform.True(), deform.Val[int64](1)).End()).From(Users).ToSQL()
		return err
	})
	assertNoPanicErr(t, "nil_CaseBuilder_Else", func() error {
		_, _, err := pg.SelectCol(nilCase.Else(deform.Val[int64](1))).From(Users).ToSQL()
		return err
	})
	assertNoPanicErr(t, "nil_RecursiveAnchorBuilder_Where", func() error {
		_, _, err := pg.With(nilAnchor.Where(deform.True()).UnionAll(nil)).SelectCol(Users.ID).From(Users).ToSQL()
		return err
	})

	// Nil context checks on query execution / tx entrypoints
	var nilCtx context.Context
	assertNoPanicErr(t, "nil_ctx_All", func() error { _, err := pg.SelectCol(Users.ID).From(Users).All(nilCtx); return err })
	assertNoPanicErr(t, "nil_ctx_OneOrNil", func() error { _, _, err := pg.SelectCol(Users.ID).From(Users).OneOrNil(nilCtx); return err })
	assertNoPanicErr(t, "nil_ctx_Exists", func() error { _, err := pg.SelectCol(Users.ID).From(Users).Exists(nilCtx); return err })
	assertNoPanicErr(t, "nil_ctx_WithinTx", func() error {
		return pg.WithinTx(nilCtx, func(context.Context) error { return nil })
	})

	// Hardened nil checks on new helpers
	var nilSel *deform.SelectQuery[int64]
	var nilCol *deform.ColQuery[int64]
	var nilCQ *deform.CompiledQuery[int64, int64]
	var nilPQ *deform.PreparedQuery[int64, int64]
	var nilRet *deform.ReturningQuery[int64]
	var nilBatch *deform.BatchInsertQuery

	assertNoPanicErr(t, "nil_Select_ForUpdateSkipLocked", func() error { _, _, err := nilSel.ForUpdateSkipLocked().ToSQL(); return err })
	assertNoPanicErr(t, "nil_Select_ForUpdateNoWait", func() error { _, _, err := nilSel.ForUpdateNoWait().ToSQL(); return err })
	assertNoPanicErr(t, "nil_Select_OneOrNil", func() error { _, _, err := nilSel.OneOrNil(ctx); return err })
	assertNoPanicErr(t, "nil_Select_Exists", func() error { _, err := nilSel.Exists(ctx); return err })
	assertNoPanicErr(t, "nil_ColQuery_ForUpdateSkipLocked", func() error { _, _, err := nilCol.ForUpdateSkipLocked().ToSQL(); return err })
	assertNoPanicErr(t, "nil_ColQuery_ForUpdateNoWait", func() error { _, _, err := nilCol.ForUpdateNoWait().ToSQL(); return err })
	assertNoPanicErr(t, "nil_ColQuery_OneOrNil", func() error { _, _, err := nilCol.OneOrNil(ctx); return err })
	assertNoPanicErr(t, "nil_ColQuery_Exists", func() error { _, err := nilCol.Exists(ctx); return err })
	assertNoPanicErr(t, "nil_Tuple2_OneOrNil", func() error { _, _, err := nilT2.OneOrNil(ctx); return err })
	assertNoPanicErr(t, "nil_Tuple2_Exists", func() error { _, err := nilT2.Exists(ctx); return err })
	assertNoPanicErr(t, "nil_CompiledQuery_OneOrNil", func() error { _, _, err := nilCQ.OneOrNil(ctx, 1); return err })
	assertNoPanicErr(t, "nil_PreparedQuery_OneOrNil", func() error { _, _, err := nilPQ.OneOrNil(ctx, 1); return err })
	assertNoPanicErr(t, "nil_ReturningQuery_OneOrNil", func() error { _, _, err := nilRet.OneOrNil(ctx); return err })
	assertNoPanicErr(t, "nil_ReturningQuery_ToSQLChunks", func() error { _, err := nilRet.ToSQLChunks(); return err })
	assertNoPanicErr(t, "nil_BatchInsertQuery_ToSQLChunks", func() error { _, err := nilBatch.ToSQLChunks(); return err })
	assertNoPanicErr(t, "CastBool_nil", func() error { _, _, err := pg.SelectCol(deform.CastBool[int64](nil)).From(Users).ToSQL(); return err })

	var zeroExpr deform.ScalarExpr[string]
	var zeroCol deform.Col[string]
	assertNoPanicErr(t, "zero_ScalarExpr_LikeContains", func() error {
		_, _, err := pg.SelectCol(Users.ID).From(Users).Where(zeroExpr.LikeContains("x")).ToSQL()
		return err
	})
	assertNoPanicErr(t, "zero_Col_ILikeContains", func() error {
		_, _, err := sq.SelectCol(Users.ID).From(Users).Where(zeroCol.ILikeContains("x")).ToSQL()
		return err
	})
	assertNoPanicErr(t, "LikeEscaped_empty_escape", func() error {
		_, _, err := pg.SelectCol(Users.ID).From(Users).Where(Users.Name.LikeEscaped("%x", "")).ToSQL()
		return err
	})
	assertNoPanicErr(t, "LikeEscaped_multi_escape", func() error {
		_, _, err := pg.SelectCol(Users.ID).From(Users).Where(Users.Name.LikeEscaped("%x", "!!")).ToSQL()
		return err
	})
	assertNoPanicErr(t, "LikeEscaped_nul_escape", func() error {
		_, _, err := pg.SelectCol(Users.ID).From(Users).Where(Users.Name.LikeEscaped("%x", "\x00")).ToSQL()
		return err
	})

	// Dialect locks & ToSQLChunks checks
	for _, tc := range []struct {
		name string
		b    *deform.Client
		want string
	}{
		{"pg_skip_locked", pg, "FOR UPDATE SKIP LOCKED"},
		{"pg_nowait", pg, "FOR UPDATE NOWAIT"},
		{"my_skip_locked", my, "FOR UPDATE SKIP LOCKED"},
		{"my_nowait", my, "FOR UPDATE NOWAIT"},
	} {
		var sqlStr string
		var err error
		if strings.HasSuffix(tc.name, "nowait") {
			sqlStr, _, err = tc.b.SelectCol(Users.ID).From(Users).ForUpdateNoWait().ToSQL()
		} else {
			sqlStr, _, err = tc.b.SelectCol(Users.ID).From(Users).ForUpdateSkipLocked().ToSQL()
		}
		if err != nil || !strings.Contains(sqlStr, tc.want) {
			t.Errorf("%s got sql=%q err=%v, want %q", tc.name, sqlStr, err, tc.want)
		}
	}
	if _, _, err := sq.SelectCol(Users.ID).From(Users).ForUpdateSkipLocked().ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Errorf("sqlite ForUpdateSkipLocked err=%v, want ErrUnsupportedByDialect", err)
	}
	if _, _, err := sq.SelectCol(Users.ID).From(Users).ForUpdateNoWait().ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Errorf("sqlite ForUpdateNoWait err=%v, want ErrUnsupportedByDialect", err)
	}
	// Backslash escape quoting on MySQL vs PG
	if sqlStr, _, err := my.SelectCol(Users.ID).From(Users).Where(Users.Name.LikeEscaped(`a\%`, `\`)).ToSQL(); err != nil || !strings.Contains(sqlStr, `ESCAPE '\\'`) {
		t.Errorf("mysql backslash escape got sql=%q err=%v", sqlStr, err)
	}
	if sqlStr, _, err := pg.SelectCol(Users.ID).From(Users).Where(Users.Name.LikeEscaped(`a\%`, `\`)).ToSQL(); err != nil || !strings.Contains(sqlStr, `ESCAPE '\'`) {
		t.Errorf("pg backslash escape got sql=%q err=%v", sqlStr, err)
	}
}

// TestRedTeamR2_CountAndSetOpBypass attacks dedupeDerivedColumns, hasAggregateNode,
// and compoundOrderName for Round 2 regressions or bypasses.
func TestRedTeamR2_CountAndSetOpBypass(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())
	my := deform.NewBuilder(mysql.New())

	t.Run("user_alias_deform_c0_collision_avoided", func(t *testing.T) {
		q := my.Select3(Users.ID, Orders.ID, Users.Name.As("_deform_c0")).
			From(Users).Join(Orders, Orders.UserID.EqCol(Users.ID)).Distinct()
		cntSQL, _, err := q.ToCountSQL()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(cntSQL, "`_deform_c1`") {
			t.Errorf("expected _deform_c1 when _deform_c0 already projected, got: %s", cntSQL)
		}
	})

	t.Run("case_insensitive_duplicate_alias_deduped", func(t *testing.T) {
		q := my.Select2(Users.ID, Users.Name.As("ID")).From(Users).Distinct()
		cntSQL, _, err := q.ToCountSQL()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(cntSQL, "`_deform_c0`") {
			t.Errorf("expected case-insensitive duplicate alias `ID` to be disambiguated: %s", cntSQL)
		}
	})

	t.Run("hasAggregate_false_negative_distinct_in_like", func(t *testing.T) {
		cases := []struct {
			name string
			q    *deform.SelectQuery[int64]
		}{
			{"CountAll_IsDistinctFrom", pg.SelectCol(deform.When(deform.CountAll().IsDistinctFrom(0), deform.Val[int64](1)).Else(deform.Val[int64](0))).From(Users).SelectQuery},
			{"CountAll_In", pg.SelectCol(deform.When(deform.CountAll().In(1, 2, 3), deform.Val[int64](1)).Else(deform.Val[int64](0))).From(Users).SelectQuery},
			{"CastText_CountAll_LikeContains", pg.SelectCol(deform.When(deform.CastText(deform.CountAll()).LikeContains("1"), deform.Val[int64](1)).Else(deform.Val[int64](0))).From(Users).SelectQuery},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				cntSQL, _, err := tc.q.ToCountSQL()
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(cntSQL, "FROM (SELECT ") {
					t.Errorf("%s bypassed hasAggregateNode (returns table row count instead of 1): %s", tc.name, cntSQL)
				}
			})
		}
	})

	t.Run("union_order_by_duplicate_col_name_across_joins", func(t *testing.T) {
		q1 := pg.Select2(Users.ID, Orders.ID).From(Users).Join(Orders, Orders.UserID.EqCol(Users.ID))
		q2 := pg.Select2(Users.ID, Orders.ID).From(Users).Join(Orders, Orders.UserID.EqCol(Users.ID))
		sqlStr, _, err := q1.Union(q2.SelectQuery).OrderBy(Orders.ID.Asc()).ToSQL()
		if err == nil && strings.Contains(sqlStr, `ORDER BY "id" ASC`) {
			t.Errorf("Union OrderBy(Orders.ID.Asc()) emitted ambiguous ORDER BY \"id\" when both Users.ID and Orders.ID are projected: %s", sqlStr)
		}
	})

	t.Run("union_order_by_alias_renamed_by_dedupe", func(t *testing.T) {
		q1 := pg.Select2(Users.ID, Users.Name.As("id")).From(Users).Limit(5)
		q2 := pg.Select2(Users.ID, Users.Name.As("id")).From(Users)
		sqlStr, _, err := q1.Union(q2.SelectQuery).OrderBy(Users.Name.As("id").Desc()).ToSQL()
		if err == nil && strings.Contains(sqlStr, `AS "_deform_c0"`) && strings.Contains(sqlStr, `ORDER BY "id" DESC`) {
			t.Errorf("Union OrderBy ordered by wrong column \"id\" (Users.ID) instead of deduped \"_deform_c0\" (Users.Name): %s", sqlStr)
		}
	})

	t.Run("union_for_update_variants_disallowed", func(t *testing.T) {
		q1 := pg.SelectCol(Users.ID).From(Users)
		q2 := pg.SelectCol(Tenants.ID).From(Tenants)
		if _, _, err := q1.Union(q2).ForUpdateSkipLocked().ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
			t.Errorf("Union.ForUpdateSkipLocked err=%v, want ErrUnsupportedByDialect", err)
		}
		if _, _, err := q1.Union(q2).ForUpdateNoWait().ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
			t.Errorf("Union.ForUpdateNoWait err=%v, want ErrUnsupportedByDialect", err)
		}
	})
}

// TestRedTeamR2_RawSQLLexerBypass tests tricky Raw/RawCond lexing boundaries.
func TestRedTeamR2_RawSQLLexerBypass(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())
	my := deform.NewBuilder(mysql.New())
	sq := deform.NewBuilder(sqlite.New())

	t.Run("pg_dollar_quotes_and_jsonb_ops", func(t *testing.T) {
		sqlStr, args, err := pg.SelectCol(Users.ID).From(Users).
			Where(deform.RawCond("$tag$? inside tag$tag$ = ? AND metadata ??| array[?]", "a", "role")).
			ToSQL()
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		want := `WHERE $tag$? inside tag$tag$ = $1 AND metadata ?| array[$2]`
		if !strings.Contains(sqlStr, want) || len(args) != 2 {
			t.Errorf("got sql=%q args=%v, want containing %q with 2 args", sqlStr, args, want)
		}
	})

	t.Run("pg_e_string_escaped_backslash_vs_quote", func(t *testing.T) {
		sqlStr, args, err := pg.SelectCol(Users.ID).From(Users).
			Where(deform.RawCond(`E'\\?' = ? AND E'it\'s ?' = ?`, "x", "y")).
			ToSQL()
		if err != nil || len(args) != 2 || !strings.Contains(sqlStr, `E'\\?' = $1 AND E'it\'s ?' = $2`) {
			t.Errorf("got sql=%q args=%v err=%v", sqlStr, args, err)
		}
	})

	t.Run("pg_unclosed_dollar_quote_still_parses_question_mark", func(t *testing.T) {
		// Inside unclosed '...', scanRawSQL suppresses '?' until EOF; inside unclosed $$..., it falls through!
		sqlStr, args, err := pg.SelectCol(Users.ID).From(Users).
			Where(deform.RawCond("$$ unclosed ?")).
			ToSQL()
		if err != nil {
			t.Errorf("unclosed $$ incorrectly parsed '?' as placeholder inside literal: sql=%q args=%v err=%v", sqlStr, args, err)
		}
	})

	t.Run("mysql_hash_comment_bypass", func(t *testing.T) {
		sqlStr, args, err := my.SelectCol(Users.ID).From(Users).
			Where(deform.RawCond("name = ? # ignore ? in hash comment\n AND status = ?", "alice", "active")).
			ToSQL()
		if err != nil {
			t.Errorf("MySQL '#' comment with '?' broke scanRawSQL: err=%v (sql=%q args=%v)", err, sqlStr, args)
		}
	})

	t.Run("pg_vs_mysql_nested_block_comment", func(t *testing.T) {
		if sqlStr, args, err := pg.SelectCol(Users.ID).From(Users).
			Where(deform.RawCond("/* outer /* ? */ ? */ name = ?", "a")).
			ToSQL(); err != nil || len(args) != 1 || !strings.Contains(sqlStr, "name = $1") {
			t.Errorf("PG nested comment failed: sql=%q args=%v err=%v", sqlStr, args, err)
		}
		if sqlStr, args, err := my.SelectCol(Users.ID).From(Users).
			Where(deform.RawCond("/* not nested ? */ ? = ?", "a", "b")).
			ToSQL(); err != nil || len(args) != 2 || !strings.Contains(sqlStr, "*/ ? = ?") {
			t.Errorf("MySQL non-nested comment failed: sql=%q args=%v err=%v", sqlStr, args, err)
		}
	})

	t.Run("escaped_q_adjacent_to_quotes_and_comments_and_utf8", func(t *testing.T) {
		sqlStr, args, err := sq.SelectCol(Users.ID).From(Users).
			Where(deform.RawCond("'?'??'?' = ? -- ?\n AND name = '🚀?'", "v")).
			ToSQL()
		if err != nil || len(args) != 1 || !strings.Contains(sqlStr, "'?'?'?' = ? -- ?\n AND name = '🚀?'") {
			t.Errorf("got sql=%q args=%v err=%v", sqlStr, args, err)
		}
	})
}

// TestRedTeamR2_WhitespaceAndNulIdentifiers checks all identifier entrypoints for
// whitespace-only, empty, and NUL-byte rejection.
func TestRedTeamR2_WhitespaceAndNulIdentifiers(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())

	t.Run("Alias_whitespace_only", func(t *testing.T) {
		u := deform.Alias(Users, "   ")
		sqlStr, _, err := pg.SelectCol(u.ID).From(u).ToSQL()
		if err == nil {
			t.Errorf("Alias(Users, \"   \") accepted whitespace-only alias without error: %s", sqlStr)
		}
	})

	t.Run("InSchema_whitespace_only", func(t *testing.T) {
		u := deform.InSchema(Users, "   ")
		sqlStr, _, err := pg.SelectCol(u.ID).From(u).ToSQL()
		if err == nil {
			t.Errorf("InSchema(Users, \"   \") accepted whitespace-only schema without error: %s", sqlStr)
		}
	})

	t.Run("WithSchema_whitespace_only", func(t *testing.T) {
		sqlStr, _, err := pg.WithSchema("   ").SelectCol(Users.ID).From(Users).ToSQL()
		if err == nil {
			t.Errorf("WithSchema(\"   \") accepted whitespace-only schema without error: %s", sqlStr)
		}
	})

	t.Run("hardened_whitespace_other_entrypoints", func(t *testing.T) {
		if _, _, err := pg.SelectCol(Users.ID.As("  \t\n ")).From(Users).ToSQL(); err == nil {
			t.Errorf("expected As(whitespace) to error")
		}
		if _, _, err := pg.Insert(Users).Set(Users.Email, "a").OnConflictConstraint("   ").DoNothing().ToSQL(); err == nil {
			t.Errorf("expected OnConflictConstraint(whitespace) to error")
		}
		cb := deform.NewCTE("   ")
		id := cb.Col(Users.ID)
		if _, _, err := pg.With(cb.From(Users)).SelectCol(id).From(cb.From(Users)).ToSQL(); err == nil {
			t.Errorf("expected NewCTE(whitespace) to error")
		}
		if _, _, err := pg.WithSchema("bad\x00ns").SelectCol(Users.ID).From(Users).ToSQL(); err == nil {
			t.Errorf("expected WithSchema(nul) to error")
		}
	})
}

// TestRedTeamR2_MapperPanicAndCompiledOptions verifies Iter/OneOrNil/Returning panic hooks,
// JSONCol.Path null/pointer wrappers, and CompiledExec WithClient dialect signature checks.
func TestRedTeamR2_MapperPanicAndCompiledOptions(t *testing.T) {
	t.Run("otel_and_hooks_capture_iter_and_returning_panics", func(t *testing.T) {
		mr := sdkmetric.NewManualReader()
		mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(mr))
		sr := tracetest.NewInMemoryExporter()
		tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(sr))
		defer func() { _ = tp.Shutdown(context.Background()) }()
		defer func() { _ = mp.Shutdown(context.Background()) }()
		otelHook := deformotel.NewHook(
			deformotel.WithTracerProvider(tp),
			deformotel.WithMeterProvider(mp),
		)
		var hookErrs []error
		capHook := hookFunc(func(ctx context.Context, info *deform.HookInfo) (context.Context, func(deform.HookResult)) {
			return ctx, func(res deform.HookResult) {
				hookErrs = append(hookErrs, res.Err)
			}
		})

		db := openBareSQLite(t)
		c := deform.NewSQLClient(db, sqlite.New(), deform.WithHooks(otelHook, capHook))

		// 1. Select.Iter panic in mapper
		func() {
			defer func() { _ = recover() }()
			for _, _ = range c.Select(func(r *deform.Row) int64 {
				if r.Get(Users.ID) > 0 {
					panic("iter-mapper-boom")
				}
				return 0
			}).From(Users).Iter(t.Context()) {
			}
		}()

		// 2. CompiledQuery.Iter panic + PreparedQuery.Iter panic + loop body panic
		cq := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
			return c.Select(func(r *deform.Row) int64 {
				if r.Get(Users.ID) > 0 {
					panic("cq-iter-boom")
				}
				return 0
			}).From(Users).Where(Users.ID.GtExpr(p.Value()))
		})
		func() {
			defer func() { _ = recover() }()
			for _, _ = range cq.Iter(t.Context(), 0) {
			}
		}()
		cqOK := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
			return c.SelectCol(Users.ID).From(Users).Where(Users.ID.GtExpr(p.Value())).SelectQuery
		})
		pq, err := cqOK.Prepare(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer pq.Close()
		func() {
			defer func() { _ = recover() }()
			for _, _ = range pq.Iter(t.Context(), 0) {
				panic("loop-body-boom")
			}
		}()

		// 3. ReturningQuery.Iter panic
		func() {
			defer func() { _ = recover() }()
			for _, _ = range c.Insert(Tenants).Set(Tenants.Slug, "p1").Set(Tenants.Name, "P1").
				Returning(func(r *deform.Row) int64 {
					if r.Get(Tenants.ID) > 0 {
						panic(errors.New("ret-boom"))
					}
					return 0
				}).Iter(t.Context()) {
			}
		}()

		if len(hookErrs) != 4 {
			t.Fatalf("expected 4 hook callbacks, got %d", len(hookErrs))
		}
		for i, he := range hookErrs {
			if he == nil {
				t.Errorf("hook callback %d got Err=nil on mapper/iter panic", i)
			}
		}
	})

	t.Run("compiled_exec_and_returning_WithClient_dialect_options", func(t *testing.T) {
		myFull := deform.NewBuilder(mysql.New(mysql.WithSchemaMode(mysql.SchemaAsDatabase)))
		myIgn := deform.NewBuilder(mysql.New(mysql.WithSchemaMode(mysql.SchemaIgnore)))
		myLeg := deform.NewBuilder(mysql.New(mysql.WithLegacyValuesFunc()))

		ce := deform.MustCompileExec(func(p *deform.Params[int64]) deform.ExecQuery {
			return myFull.Delete(Sessions).Where(Sessions.ID.EqExpr(p.Value()))
		})
		if _, err := ce.WithClient(myIgn).Exec(t.Context(), 1); err == nil {
			t.Errorf("CompiledExec.WithClient accepted SchemaAsDatabase -> SchemaIgnore mismatch")
		}
		ceLegacy := deform.MustCompileExec(func(p *deform.Params[string]) deform.ExecQuery {
			return myFull.Insert(Tenants).Set(Tenants.Slug, "s").SetExpr(Tenants.Name, p.Value()).
				OnConflict(Tenants.Slug).DoUpdate().SetExcluded(Tenants.Name).Done()
		})
		if _, err := ceLegacy.WithClient(myLeg).Exec(t.Context(), "n"); err == nil {
			t.Errorf("CompiledExec.WithClient accepted mismatch with MySQL legacy values option")
		}

		sqDef := deform.NewBuilder(sqlite.New())
		sqPres := deform.NewBuilder(sqlite.New(sqlite.WithPreserveTimeArg()))
		cr := deform.MustCompileReturning(func(p *deform.Params[string]) *deform.ReturningQuery[int64] {
			return sqDef.Insert(Tenants).SetExpr(Tenants.Slug, p.Value()).Set(Tenants.Name, "n").ReturningCol(Tenants.ID)
		})
		if _, err := cr.WithClient(sqPres).One(t.Context(), "x"); err == nil {
			t.Errorf("CompiledReturning.WithClient accepted sqlite preserve-time-arg mismatch")
		}
	})

	t.Run("json_path_multi_pointer_and_null_wrappers", func(t *testing.T) {
		pg := deform.NewBuilder(postgres.New())
		if s, _, err := pg.SelectCol(Users.Metadata.Path[**string]("$.role")).From(Users).ToSQL(); err != nil || !strings.Contains(s, "#>> '{role}'") {
			t.Errorf("Path[**string] got %q err=%v", s, err)
		}
		if s, _, err := pg.SelectCol(Users.Metadata.Path[*sql.Null[int32]]("$.tier")).From(Users).ToSQL(); err != nil || !strings.Contains(s, "#>> '{tier}'") {
			t.Errorf("Path[*sql.Null[int32]] got %q err=%v", s, err)
		}
		if s, _, err := pg.SelectCol(Users.Metadata.Path[sql.Null[deform.JSON[UserPrefs]]]("$.prefs")).From(Users).ToSQL(); err != nil || !strings.Contains(s, "#> '{prefs}'") {
			t.Errorf("Path[sql.Null[deform.JSON[UserPrefs]]] should stay raw #>, got %q err=%v", s, err)
		}
	})
}

func openBareSQLite(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for _, stmt := range []string{
		`CREATE TABLE tenants (id INTEGER PRIMARY KEY AUTOINCREMENT, slug TEXT NOT NULL UNIQUE, name TEXT NOT NULL)`,
		`CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, tenant_id INTEGER NOT NULL, email TEXT NOT NULL, name TEXT NOT NULL)`,
		`INSERT INTO tenants (slug, name) VALUES ('t1', 'T1')`,
		`INSERT INTO users (tenant_id, email, name) VALUES (1, 'a@b.c', 'Alice'), (1, 'd@e.f', 'Bob')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestRedTeamR3_VerificationProbes(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())
	my := deform.NewBuilder(mysql.New())
	sq := deform.NewBuilder(sqlite.New())

	t.Run("DiscardAfter_preserves_CTE_args_and_renumbers_Join_Where_dollars", func(t *testing.T) {
		cb := deform.NewCTE("u_cte")
		cID := cb.Col(Users.ID)
		cte := cb.From(Users).Where(Users.Status.Eq("active"))
		q := pg.With(cte).
			SelectCol(deform.When(deform.CountAll().IsDistinctFrom(0), deform.Val[int64](42)).Else(deform.Val[int64](99))).
			From(cte).
			LeftJoin(Orders, deform.And(Orders.UserID.EqCol(cID), Orders.Total.Gt(10))).
			Where(cID.Gt(1))
		cntSQL, args, err := q.ToCountSQL()
		if err != nil {
			t.Fatal(err)
		}
		if len(args) != 3 || args[0] != "active" || args[1] != int64(10) || args[2] != int64(1) {
			t.Errorf("DiscardAfter leaked/corrupted args: sql=%q args=%v", cntSQL, args)
		}
		if !strings.Contains(cntSQL, "$1") || !strings.Contains(cntSQL, "$2") || !strings.Contains(cntSQL, "$3") || strings.Contains(cntSQL, "$4") {
			t.Errorf("DiscardAfter misnumbered PG placeholders: sql=%q args=%v", cntSQL, args)
		}

		// Invalid expression inside complex projection must still error after DiscardAfter validation!
		badRaw := pg.SelectCol(deform.When(deform.CountAll().IsDistinctFrom(0), deform.Raw[int64]("?")).Else(deform.Val[int64](0))).From(Users)
		if _, _, err := badRaw.ToCountSQL(); !errors.Is(err, deform.ErrRawArgMismatch) {
			t.Errorf("DiscardAfter swallowed ErrRawArgMismatch: got %v", err)
		}
	})

	t.Run("rewriteEscapedLikePattern_exclamation_and_unicode_escape", func(t *testing.T) {
		// Escaping '!' (escaped as '!!'), '%' ('!%'), and '_' ('!_') with cased escape 'A' on MySQL/SQLite:
		sqlMy, argsMy, err := my.SelectCol(Users.ID).From(Users).Where(Users.Name.ILikeEscaped("A!A%A_", "A")).ToSQL()
		if err != nil || len(argsMy) != 1 || argsMy[0] != "!!!%!_" || !strings.Contains(sqlMy, "ESCAPE '!'") {
			t.Errorf("mysql rewriteEscapedLikePattern got sql=%q args=%v err=%v", sqlMy, argsMy, err)
		}
		// Cased Unicode escape rune ('İ' -> 'i') must also safely re-encode to ESCAPE '!' on SQLite:
		sqlSq, argsSq, err := sq.SelectCol(Users.ID).From(Users).Where(Users.Name.ILikeEscaped("İ!İ%İ_", "İ")).ToSQL()
		if err != nil || len(argsSq) != 1 || argsSq[0] != "!!!%!_" || !strings.Contains(sqlSq, "ESCAPE '!'") {
			t.Errorf("sqlite unicode rewriteEscapedLikePattern got sql=%q args=%v err=%v", sqlSq, argsSq, err)
		}
	})

	t.Run("CastBool_sql_NullString_and_float_classifications", func(t *testing.T) {
		s, _, err := pg.SelectCol(deform.CastBool(deform.Val(sql.Null[string]{V: "true", Valid: true}))).From(Users).ToSQL()
		if err != nil || !strings.Contains(s, "CAST($1 AS BOOLEAN)") {
			t.Errorf("pg CastBool(sql.Null[string]) got %q err=%v", s, err)
		}
		sMy, _, err := my.SelectCol(deform.CastBool(deform.Val(sql.Null[string]{V: "true", Valid: true}))).From(Users).ToSQL()
		if err != nil || !strings.Contains(sMy, "LOWER(CAST(? AS CHAR)) IN") {
			t.Errorf("mysql CastBool(sql.Null[string]) got %q err=%v", sMy, err)
		}
		sSq, _, err := sq.SelectCol(deform.CastBool(deform.Val(1.5))).From(Users).ToSQL()
		if err != nil || !strings.Contains(sSq, "(CAST(? AS REAL) <> 0)") {
			t.Errorf("sqlite CastBool(float) got %q err=%v", sSq, err)
		}
	})
}

// --- Round 4 Post-Refactor Adversarial Verification & Bypass Tests ---

type r4CustomDialect struct {
	name string
	ph   string
}

func (d r4CustomDialect) Name() string                           { return d.name }
func (d r4CustomDialect) WriteIdent(w *ast.Writer, ident string) { w.WriteQuoted('"', ident) }
func (d r4CustomDialect) WritePlaceholder(w *ast.Writer, idx int) {
	w.WriteString(fmt.Sprintf("%s%d", d.ph, idx))
}
func (d r4CustomDialect) WriteTableRef(w *ast.Writer, schema, table, alias string) {
	ast.WriteQualifiedTable(w, d, schema, table, alias)
}
func (d r4CustomDialect) TableQualifier(schema, table string) (string, string) { return schema, table }
func (d r4CustomDialect) SupportsReturning() bool                              { return true }
func (d r4CustomDialect) SupportsDeleteUsing() bool                            { return true }
func (d r4CustomDialect) SupportsFilterClause() bool                           { return true }
func (d r4CustomDialect) SupportsILike() bool                                  { return true }
func (d r4CustomDialect) WriteJSONPath(*ast.Writer, ast.Node, string, ast.JSONValueKind) error {
	return nil
}
func (d r4CustomDialect) WriteJSONContains(*ast.Writer, ast.Node, any) error { return nil }
func (d r4CustomDialect) MySQLUseLegacyValues() bool                         { return false }

type r4CloseErrRows struct {
	idx      int
	closeErr error
	closed   int
}

func (r *r4CloseErrRows) Next() bool {
	if r.idx == 0 {
		r.idx++
		return true
	}
	return false
}
func (r *r4CloseErrRows) Scan(dest ...any) error {
	*(dest[0].(*int64)) = 7
	return nil
}
func (r *r4CloseErrRows) Err() error   { return nil }
func (r *r4CloseErrRows) Close() error { r.closed++; return r.closeErr }

type r4RowsExec struct {
	newRows func() deform.Rows
	stmtErr bool
}

func (e *r4RowsExec) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return r4Result(1), nil
}
func (e *r4RowsExec) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return e.newRows(), nil
}
func (e *r4RowsExec) PrepareContext(context.Context, string) (deform.PreparedStmt, error) {
	return &r4PrepStmt{newRows: e.newRows}, nil
}

type r4PrepStmt struct {
	newRows func() deform.Rows
}

func (s *r4PrepStmt) ExecContext(context.Context, ...any) (deform.Result, error) {
	return r4Result(1), nil
}
func (s *r4PrepStmt) QueryContext(context.Context, ...any) (deform.Rows, error) {
	return s.newRows(), nil
}
func (s *r4PrepStmt) Close() error { return nil }

type r4Result int64

func (r4Result) LastInsertId() (int64, error)   { return 0, nil }
func (r r4Result) RowsAffected() (int64, error) { return int64(r), nil }

type r4HookTxSession struct {
	newRows func() deform.Rows
}

func (s *r4HookTxSession) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return r4Result(1), nil
}
func (s *r4HookTxSession) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return s.newRows(), nil
}
func (s *r4HookTxSession) PrepareContext(context.Context, string) (deform.PreparedStmt, error) {
	return &r4PrepStmt{newRows: s.newRows}, nil
}
func (s *r4HookTxSession) Commit(context.Context) error   { return nil }
func (s *r4HookTxSession) Rollback(context.Context) error { return nil }

type r4TxBeginner struct {
	newRows func() deform.Rows
}

func (b *r4TxBeginner) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return r4Result(1), nil
}
func (b *r4TxBeginner) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return b.newRows(), nil
}
func (b *r4TxBeginner) BeginTx(context.Context, *deform.TxOptions) (deform.TxSession, error) {
	return &r4HookTxSession{newRows: b.newRows}, nil
}

func TestRedTeamR4_PostRefactorAdversarial(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())
	my := deform.NewBuilder(mysql.New())
	sq := deform.NewBuilder(sqlite.New())
	ctx := t.Context()

	assertNoPanicErr := func(t *testing.T, name string, fn func() error) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("PANIC on %s: %v", name, r)
				}
			}()
			if err := fn(); err == nil {
				t.Errorf("%s returned err=nil, want explicit error", name)
			}
		})
	}

	t.Run("I01_typed_nil_columns_tuples_and_unknown_nodes", func(t *testing.T) {
		var nilCol *deform.Col[int64]
		var nilNullCol *deform.NullCol[int64]
		var nilJSONCol *deform.JSONCol[UserMetadata]
		assertNoPanicErr(t, "Insert_Set_typed_nil_Col", func() error {
			_, _, err := pg.Insert(Users).Set(nilCol, 1).ToSQL()
			return err
		})
		assertNoPanicErr(t, "Insert_SetOpt_typed_nil_Col", func() error {
			_, _, err := pg.Insert(Users).SetOpt(nilCol, nil).ToSQL()
			return err
		})
		assertNoPanicErr(t, "Insert_SetNull_typed_nil_NullCol", func() error {
			_, _, err := pg.Insert(Users).SetNull(nilNullCol).ToSQL()
			return err
		})
		assertNoPanicErr(t, "Insert_SetNull_typed_nil_JSONCol", func() error {
			_, _, err := pg.Insert(Users).SetNull(nilJSONCol).ToSQL()
			return err
		})
		assertNoPanicErr(t, "Insert_SetJSON_zero_JSONCol", func() error {
			_, _, err := pg.Insert(Users).SetJSON(deform.JSONCol[UserMetadata]{}, UserMetadata{}).ToSQL()
			return err
		})
		assertNoPanicErr(t, "Insert_SetExpr_typed_nil_Col", func() error {
			_, _, err := pg.Insert(Users).SetExpr(nilCol, deform.Val[int64](1)).ToSQL()
			return err
		})
		assertNoPanicErr(t, "Update_Set_typed_nil_Col", func() error {
			_, _, err := pg.Update(Users).Set(nilCol, 1).AllowGlobal().ToSQL()
			return err
		})
		assertNoPanicErr(t, "InsertBatch_RowWriter_Set_typed_nil_Col", func() error {
			_, _, err := pg.InsertBatch(Users, []int{1}, func(_ int, w *deform.RowWriter) {
				w.Set(nilCol, 1)
			}).ToSQL()
			return err
		})
		assertNoPanicErr(t, "OnConflict_typed_nil_Col", func() error {
			_, _, err := pg.Insert(Users).Set(Users.Email, "a@b").OnConflict(nilCol).DoNothing().ToSQL()
			return err
		})
		assertNoPanicErr(t, "ConflictUpdate_SetExcluded_typed_nil_Col", func() error {
			_, _, err := pg.Insert(Users).Set(Users.Email, "a@b").OnConflict(Users.Email).DoUpdate().SetExcluded(nilCol).ToSQL()
			return err
		})
		assertNoPanicErr(t, "InsertFrom_Cols_typed_nil_Col", func() error {
			_, _, err := pg.InsertFrom(Users).Cols(nilCol).Query(pg.SelectCol(Users.ID).From(Users)).ToSQL()
			return err
		})

		var nilT2 *deform.Tuple2Query[int64, string]
		var nilT3 *deform.Tuple3Query[int64, string, bool]
		var nilT4 *deform.Tuple4Query[int64, string, bool, int64]
		var nilT5 *deform.Tuple5Query[int64, string, bool, int64, string]
		assertNoPanicErr(t, "nil_Tuple2Query_ToCountSQL", func() error { _, _, err := nilT2.ToCountSQL(); return err })
		assertNoPanicErr(t, "nil_Tuple2Query_Count", func() error { _, err := nilT2.Count(ctx); return err })
		assertNoPanicErr(t, "nil_Tuple2Query_Page", func() error { _, err := nilT2.Page(ctx, 1, 10); return err })
		assertNoPanicErr(t, "nil_Tuple2Query_Union", func() error { _, _, err := nilT2.Union(nil).ToSQL(); return err })
		assertNoPanicErr(t, "nil_Tuple2Query_UnionAll", func() error { _, _, err := nilT2.UnionAll(nil).ToSQL(); return err })
		assertNoPanicErr(t, "nil_Tuple2Query_Intersect", func() error { _, _, err := nilT2.Intersect(nil).ToSQL(); return err })
		assertNoPanicErr(t, "nil_Tuple2Query_Except", func() error { _, _, err := nilT2.Except(nil).ToSQL(); return err })
		assertNoPanicErr(t, "nil_Tuple3Query_ToCountSQL", func() error { _, _, err := nilT3.ToCountSQL(); return err })
		assertNoPanicErr(t, "nil_Tuple4Query_ToCountSQL", func() error { _, _, err := nilT4.ToCountSQL(); return err })
		assertNoPanicErr(t, "nil_Tuple5Query_ToCountSQL", func() error { _, _, err := nilT5.ToCountSQL(); return err })

		// Unknown external ast.Node typed-nil via isNilUnknown
		var nilNodeFn ast.NodeFunc
		assertNoPanicErr(t, "unknown_typed_nil_NodeFunc_GroupBy", func() error {
			_, _, err := pg.SelectCol(Users.ID).From(Users).GroupBy(nilNodeFn).ToSQL()
			return err
		})
		assertNoPanicErr(t, "unknown_typed_nil_NodeFunc_DistinctOn", func() error {
			_, _, err := pg.SelectCol(Users.ID).From(Users).DistinctOn(nilNodeFn).ToSQL()
			return err
		})
		assertNoPanicErr(t, "unknown_typed_nil_NodeFunc_PartitionBy", func() error {
			_, _, err := pg.SelectCol(deform.RowNumber().Over(deform.PartitionBy(nilNodeFn))).From(Users).ToSQL()
			return err
		})
		assertNoPanicErr(t, "unknown_typed_nil_NodeFunc_Raw", func() error {
			_, _, err := pg.SelectCol(deform.Raw[int64]("?", nilNodeFn)).From(Users).ToSQL()
			return err
		})
		assertNoPanicErr(t, "unknown_typed_nil_NodeFunc_InsertFrom", func() error {
			_, _, err := pg.InsertFrom(Users).Cols(Users.ID).Query(nilNodeFn).ToSQL()
			return err
		})
		assertNoPanicErr(t, "zero_Meta_From", func() error {
			var m deform.Meta
			_, _, err := pg.SelectCol(Users.ID).From(m).ToSQL()
			return err
		})
		assertNoPanicErr(t, "zero_Col_NullCol_OrderExpr", func() error {
			var c deform.Col[int64]
			var nc deform.NullCol[int64]
			_, _, err := pg.Select2(c, nc).From(Users).OrderBy(deform.OrderExpr{}).ToSQL()
			return err
		})
	})

	t.Run("I03_deep_json_path_over_8_segments_and_jsonKindOf", func(t *testing.T) {
		deep := "$.a.b.c.d.e.f.g.h.i.j"
		deepNull := "$.a.b.c.d.e.f.g.h.null.j"
		for _, d := range allDialects() {
			b := deform.NewBuilder(d)
			s, _, err := b.SelectCol(Users.Metadata.PathText(deep)).From(Users).ToSQL()
			if err != nil || s == "" {
				t.Errorf("%s deep >8-seg PathText err=%v sql=%q", d.Name(), err, s)
			}
			sNull, _, err := b.SelectCol(Users.Metadata.PathInt(deepNull)).From(Users).ToSQL()
			if err != nil {
				t.Errorf("%s deep >8-seg PathInt with null segment err=%v", d.Name(), err)
			}
			if d.Name() == "postgresql" && !strings.Contains(sNull, `{a,b,c,d,e,f,g,h,"null",j}`) {
				t.Errorf("pg deep null path = %s", sNull)
			}
			if _, _, err := b.SelectCol(Users.Metadata.PathText("$.a.b.c.d.e.f.g.h.i'; DROP TABLE users;--")).From(Users).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Errorf("%s deep >8-seg SQLi accepted: err=%v", d.Name(), err)
			}
		}

		// Custom named types and all scalar wrappers in jsonKindOf[V]
		type customStr string
		type customInt int32
		type customFloat float32
		type customBool bool
		if s, _, err := pg.SelectCol(Users.Metadata.Path[customStr]("$.role")).From(Users).ToSQL(); err != nil || !strings.Contains(s, "#>> '{role}'") {
			t.Errorf("Path[customStr] got %q err=%v", s, err)
		}
		if s, _, err := pg.SelectCol(Users.Metadata.Path[customInt]("$.tier")).From(Users).ToSQL(); err != nil || !strings.Contains(s, "::bigint") {
			t.Errorf("Path[customInt] got %q err=%v", s, err)
		}
		if s, _, err := pg.SelectCol(Users.Metadata.Path[customFloat]("$.score")).From(Users).ToSQL(); err != nil || !strings.Contains(s, "::double precision") {
			t.Errorf("Path[customFloat] got %q err=%v", s, err)
		}
		if s, _, err := pg.SelectCol(Users.Metadata.Path[customBool]("$.active")).From(Users).ToSQL(); err != nil || !strings.Contains(s, "::boolean") {
			t.Errorf("Path[customBool] got %q err=%v", s, err)
		}
		if s, _, err := pg.SelectCol(Users.Metadata.Path[sql.Null[customStr]]("$.role")).From(Users).ToSQL(); err != nil || !strings.Contains(s, "#>> '{role}'") {
			t.Errorf("Path[sql.Null[customStr]] got %q err=%v", s, err)
		}
		if s, _, err := pg.SelectCol(Users.Metadata.Path[**int64]("$.tier")).From(Users).ToSQL(); err != nil || !strings.Contains(s, "::bigint") {
			t.Errorf("Path[**int64] got %q err=%v", s, err)
		}
		if s, _, err := pg.SelectCol(Users.Metadata.Path[*deform.JSON[UserPrefs]]("$.prefs")).From(Users).ToSQL(); err != nil || !strings.Contains(s, "#> '{prefs}'") {
			t.Errorf("Path[*deform.JSON[UserPrefs]] got %q err=%v", s, err)
		}
	})

	t.Run("I04_aggregateAware_and_rawHasAggregate_false_positives", func(t *testing.T) {
		// Deeply nested aggregateAware expressions must wrap
		deepAgg := deform.And(
			Users.ID.Gt(0),
			Users.Balance.Gt(0),
			Users.Status.Eq("active"),
			deform.Not(deform.CountAll().Between(1, 5)),
		)
		cntSQL, _, err := pg.SelectCol(deform.When(deepAgg, deform.Val[int64](1)).Else(deform.Val[int64](0))).From(Users).ToCountSQL()
		if err != nil || !strings.Contains(cntSQL, "FROM (SELECT ") {
			t.Errorf("4-arg And + Not(Between(CountAll())) failed to wrap: %s err=%v", cntSQL, err)
		}
		// Scalar subquery containing CountAll() in outer projection must NOT mark outer query as aggregate
		subCnt := pg.SelectCol(deform.CountAll()).From(Tenants)
		cntSubSQL, _, err := pg.SelectCol(deform.Scalar[int64](subCnt)).From(Users).ToCountSQL()
		if err != nil || strings.Contains(cntSubSQL, "FROM (SELECT") {
			t.Errorf("Scalar(CountAll()) falsely triggered outer aggregate wrap: %s err=%v", cntSubSQL, err)
		}

		// False-positive aggregate traps in rawHasAggregate (must NOT wrap with validatedAggregateCountNode!)
		if s, _, err := pg.SelectCol(deform.Raw[string]("$$COUNT(*)$$").As("lit")).From(Users).ToCountSQL(); err != nil || strings.Contains(s, "FROM (SELECT") {
			t.Errorf("PG dollar-quoted $$COUNT(*)$$ triggered false aggregate wrap: %s err=%v", s, err)
		}
		if s, _, err := pg.SelectCol(deform.Raw[string](`E'it\'s COUNT(*)'`).As("lit")).From(Users).ToCountSQL(); err != nil || strings.Contains(s, "FROM (SELECT") {
			t.Errorf("PG E-string COUNT(*) triggered false aggregate wrap: %s err=%v", s, err)
		}
		if s, _, err := my.SelectCol(deform.Raw[int64]("id # COUNT(*)\n")).From(Users).ToCountSQL(); err != nil || strings.Contains(s, "FROM (SELECT") {
			t.Errorf("MySQL # comment COUNT(*) triggered false aggregate wrap: %s err=%v", s, err)
		}
		if s, _, err := pg.SelectCol(deform.Raw[int64]("COUNT(*) FILTER (WHERE id > 0) OVER ()")).From(Users).ToCountSQL(); err != nil || strings.Contains(s, "FROM (SELECT") {
			t.Errorf("FILTER (...) OVER () window expr triggered false aggregate wrap: %s err=%v", s, err)
		}
	})

	t.Run("I05_appendSimple_and_scanRawSQL_edges", func(t *testing.T) {
		if s, args, err := pg.SelectCol(Users.ID).From(Users).Where(deform.RawCond("")).ToSQL(); err != nil || len(args) != 0 || strings.Contains(s, "WHERE") {
			// Empty RawCond still emits WHERE <empty> or works without mismatch; ensure no error
			if err != nil {
				t.Errorf("empty RawCond unexpected err=%v sql=%q", err, s)
			}
		}
		if _, _, err := pg.SelectCol(Users.ID).From(Users).Where(deform.RawCond("", 1)).ToSQL(); !errors.Is(err, deform.ErrRawArgMismatch) {
			t.Errorf("empty RawCond with 1 arg err=%v, want ErrRawArgMismatch", err)
		}
		if s, args, err := pg.SelectCol(Users.ID).From(Users).Where(deform.RawCond("??")).ToSQL(); err != nil || len(args) != 0 || !strings.Contains(s, "WHERE ?") {
			t.Errorf("RawCond(\"??\") got sql=%q args=%v err=%v", s, args, err)
		}
		if s, args, err := pg.SelectCol(Users.ID).From(Users).Where(deform.RawCond("???", int64(9))).ToSQL(); err != nil || len(args) != 1 || !strings.Contains(s, "WHERE ?$1") {
			t.Errorf("RawCond(\"???\", 9) got sql=%q args=%v err=%v", s, args, err)
		}
		if _, _, err := pg.SelectCol(Users.ID).From(Users).Where(deform.RawCond("???")).ToSQL(); !errors.Is(err, deform.ErrRawArgMismatch) {
			t.Errorf("RawCond(\"???\") with 0 args err=%v, want ErrRawArgMismatch", err)
		}
		if s, args, err := pg.SelectCol(deform.Raw[int64]("?", Users.ID)).From(Users).ToSQL(); err != nil || len(args) != 0 || !strings.Contains(s, `SELECT "users"."id" FROM`) {
			t.Errorf("appendSimple node arg got sql=%q args=%v err=%v", s, args, err)
		}
	})

	t.Run("I06_identifiers_prequoted_recursive_cte_and_custom_dialect", func(t *testing.T) {
		// RecursiveCTEBuilder validation when passed directly to From / Join!
		for _, bad := range []string{"", "   ", "bad\x00cte"} {
			rcb := deform.NewRecursiveCTE(bad)
			if sqlStr, _, err := pg.SelectCol(Users.ID).From(rcb).ToSQL(); err == nil {
				t.Errorf("NewRecursiveCTE(%q) accepted in From() without error: %q", bad, sqlStr)
			}
			if sqlStr, _, err := pg.SelectCol(Users.ID).From(Users).Join(rcb, deform.True()).ToSQL(); err == nil {
				t.Errorf("NewRecursiveCTE(%q) accepted in Join() without error: %q", bad, sqlStr)
			}
		}
		// Empty Alias("") is rejected; clearing InSchema("") / WithSchema("") works cleanly.
		if _, _, err := pg.SelectCol(deform.Alias(Sessions, "").ID).From(Sessions).ToSQL(); err == nil {
			t.Errorf("empty Alias(\"\") accepted without error")
		}
		uCleared := deform.InSchema(Sessions, "")
		if s, _, err := pg.WithSchema("override").SelectCol(uCleared.ID).From(uCleared).ToSQL(); err != nil || s != `SELECT "sessions"."id" FROM "sessions"` {
			t.Errorf("cleared InSchema with WithSchema got %q err=%v", s, err)
		}
		if s, _, err := pg.WithSchema("auth").WithSchema("").SelectCol(Tenants.ID).From(Tenants).ToSQL(); err != nil || s != `SELECT "tenants"."id" FROM "tenants"` {
			t.Errorf("WithSchema(\"\") clear got %q err=%v", s, err)
		}
		// Direct ast.Writer.WriteQuoted still rejects NUL byte
		if _, _, err := ast.Compile(postgres.New(), ast.NodeFunc(func(w *ast.Writer) error {
			w.WriteQuoted('"', "bad\x00direct")
			return nil
		})); err == nil {
			t.Errorf("direct ast.Writer.WriteQuoted accepted NUL byte")
		}
		// Custom non-DialectFast dialect uses WriteTableRef / WriteIdent fallback cleanly
		cb := deform.NewBuilder(r4CustomDialect{name: "custom", ph: ":"})
		uAliased := deform.Alias(Sessions, `s"q`)
		if s, args, err := cb.SelectCol(uAliased.ID.As(`c"q`)).From(uAliased).Where(uAliased.ID.Eq(5)).ToSQL(); err != nil || len(args) != 1 || !strings.Contains(s, `"auth"."sessions" AS "s""q"`) {
			t.Errorf("custom non-DialectFast dialect got sql=%q args=%v err=%v", s, args, err)
		}
	})

	t.Run("I07_sameOrderNode_ordinals_missing_nodes_and_uncomparable_panic", func(t *testing.T) {
		// Unaliased computed expr 1-based ordinal fallback
		expr := Users.Balance.Add(10)
		q1 := pg.Select2(Users.ID, expr).From(Users)
		q2 := pg.Select2(Tenants.ID, Tenants.ID.Add(1)).From(Tenants)
		if s, _, err := q1.Union(q2.SelectQuery).OrderBy(expr.Desc()).ToSQL(); err != nil || !strings.HasSuffix(s, "ORDER BY 2 DESC") {
			t.Errorf("computed expr ordinal fallback got sql=%q err=%v", s, err)
		}

		// Case with IsNull / In / Between must structurally match in sameOrderNode and NOT leak table qualifier into ORDER BY!
		caseIsNull1 := deform.When(Users.ManagerID.IsNull(), deform.Val[int64](1)).Else(deform.Val[int64](0))
		caseIsNull2 := deform.When(Users.ManagerID.IsNull(), deform.Val[int64](1)).Else(deform.Val[int64](0))
		if s, _, err := pg.SelectCol(caseIsNull1).From(Users).Union(pg.SelectCol(caseIsNull2).From(Users)).OrderBy(caseIsNull2.Asc()).ToSQL(); err != nil || !strings.HasSuffix(s, "ORDER BY 1 ASC") {
			t.Errorf("Union OrderBy(When(IsNull)) failed to match structural node (leaked table qualifier): sql=%q err=%v", s, err)
		}
		caseIn1 := deform.When(Users.ID.In(1, 2), deform.Val[int64](1)).Else(deform.Val[int64](0))
		caseIn2 := deform.When(Users.ID.In(1, 2), deform.Val[int64](1)).Else(deform.Val[int64](0))
		if s, _, err := pg.SelectCol(caseIn1).From(Users).Union(pg.SelectCol(caseIn2).From(Users)).OrderBy(caseIn2.Asc()).ToSQL(); err != nil || !strings.HasSuffix(s, "ORDER BY 1 ASC") {
			t.Errorf("Union OrderBy(When(In)) failed to match structural node: sql=%q err=%v", s, err)
		}
		caseSliceIn1 := deform.When(Users.ID.In(1, 2, 3, 4, 5, 6, 7, 8, 9), deform.Val[int64](1)).Else(deform.Val[int64](0))
		caseSliceIn2 := deform.When(Users.ID.In(1, 2, 3, 4, 5, 6, 7, 8, 9), deform.Val[int64](1)).Else(deform.Val[int64](0))
		if s, _, err := pg.SelectCol(caseSliceIn1).From(Users).Union(pg.SelectCol(caseSliceIn2).From(Users)).OrderBy(caseSliceIn2.Asc()).ToSQL(); err != nil || !strings.HasSuffix(s, "ORDER BY 1 ASC") {
			t.Errorf("Union OrderBy(When(In >8)) failed to match structural node: sql=%q err=%v", s, err)
		}
		caseComplex1 := deform.When(deform.And(Users.ID.Between(1, 5), Users.ManagerID.IsDistinctFrom(1), Users.Name.LikeContains("a"), Users.Status.Eq("active")), deform.Val[int64](1)).Else(deform.Val[int64](0))
		caseComplex2 := deform.When(deform.And(Users.ID.Between(1, 5), Users.ManagerID.IsDistinctFrom(1), Users.Name.LikeContains("a"), Users.Status.Eq("active")), deform.Val[int64](1)).Else(deform.Val[int64](0))
		if s, _, err := pg.SelectCol(caseComplex1).From(Users).Union(pg.SelectCol(caseComplex2).From(Users)).OrderBy(caseComplex2.Asc()).ToSQL(); err != nil || !strings.HasSuffix(s, "ORDER BY 1 ASC") {
			t.Errorf("Union OrderBy(When(4-And+Between+Distinct+Like)) failed to match structural node: sql=%q err=%v", s, err)
		}

		// Uncomparable WindowSpec inside Raw must NOT panic sameOrderNode!
		assertNoPanicNoWrongErr := func(name string, fn func() error) {
			t.Helper()
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("PANIC in %s: %v", name, r)
				}
			}()
			if err := fn(); err != nil {
				t.Errorf("%s unexpected err: %v", name, err)
			}
		}
		assertNoPanicNoWrongErr("sameOrderNode_WindowSpec_in_Raw", func() error {
			w := deform.Window().OrderBy(Users.ID.Asc())
			rawWin := deform.Raw[int64]("COUNT(*) OVER (?)", w)
			s, _, err := pg.SelectCol(rawWin).From(Users).Union(pg.SelectCol(rawWin).From(Users)).OrderBy(rawWin.Asc()).ToSQL()
			if err != nil {
				return err
			}
			if !strings.HasSuffix(s, "ORDER BY 1 ASC") {
				return fmt.Errorf("expected ORDER BY 1 ASC, got %q", s)
			}
			return nil
		})
	})

	t.Run("I10_ILikeEscaped_lowercase_and_unicode", func(t *testing.T) {
		if s, args, err := my.SelectCol(Users.ID).From(Users).Where(Users.Name.ILikeEscaped("FOOa_baar", "a")).ToSQL(); err != nil || len(args) != 1 || args[0] != "FOO!_bar" || !strings.Contains(s, "ESCAPE '!'") {
			t.Errorf("mysql lowercase 'a' ILikeEscaped got sql=%q args=%v err=%v", s, args, err)
		}
		if s, args, err := sq.SelectCol(Users.ID).From(Users).Where(Users.Name.ILikeEscaped("aa%a_", "a")).ToSQL(); err != nil || len(args) != 1 || args[0] != "a%!_" || !strings.Contains(s, "ESCAPE '!'") {
			t.Errorf("sqlite lowercase 'a' escaped 'aa%%a_' got sql=%q args=%v err=%v", s, args, err)
		}
		if s, args, err := my.SelectCol(Users.ID).From(Users).Where(Users.Name.ILikeEscaped("FOOı_bar", "ı")).ToSQL(); err != nil || len(args) != 1 || args[0] != "FOO!_bar" || !strings.Contains(s, "ESCAPE '!'") {
			t.Errorf("mysql unicode dotless 'ı' got sql=%q args=%v err=%v", s, args, err)
		}
		if s, args, err := pg.SelectCol(Users.ID).From(Users).Where(Users.Name.ILikeEscaped("FOOa_baar", "a")).ToSQL(); err != nil || len(args) != 1 || args[0] != "FOOa_baar" || !strings.Contains(s, "ESCAPE 'a'") {
			t.Errorf("pg lowercase 'a' should stay ESCAPE 'a': got sql=%q args=%v err=%v", s, args, err)
		}
	})

	t.Run("I11_castBoolKindOf_custom_types_and_wrappers", func(t *testing.T) {
		type myBool bool
		type myInt int64
		type myFloat float64
		type myStr string
		if s, _, err := pg.SelectCol(deform.CastBool(deform.Val(myBool(true)))).From(Users).ToSQL(); err != nil || !strings.Contains(s, "CAST($1 AS BOOLEAN)") {
			t.Errorf("pg CastBool(myBool) got %q err=%v", s, err)
		}
		if s, _, err := pg.SelectCol(deform.CastBool(deform.Val(myInt(1)))).From(Users).ToSQL(); err != nil || !strings.Contains(s, "(CAST($1 AS BIGINT) <> 0)") {
			t.Errorf("pg CastBool(myInt) got %q err=%v", s, err)
		}
		if s, _, err := my.SelectCol(deform.CastBool(deform.Val(myFloat(1.5)))).From(Users).ToSQL(); err != nil || !strings.Contains(s, "(CAST(? AS DOUBLE) <> 0)") {
			t.Errorf("mysql CastBool(myFloat) got %q err=%v", s, err)
		}
		if s, _, err := sq.SelectCol(deform.CastBool(deform.Val(sql.Null[myStr]{V: "yes", Valid: true}))).From(Users).ToSQL(); err != nil || !strings.Contains(s, "LOWER(CAST(? AS TEXT)) IN") {
			t.Errorf("sqlite CastBool(sql.Null[myStr]) got %q err=%v", s, err)
		}
	})

	t.Run("I12_SubBuilder_NullCol_and_NullColAs", func(t *testing.T) {
		cb := deform.NewCTE("cte_null")
		nc1 := cb.NullCol(Users.ID)
		nc2 := cb.NullColAs(Users.Balance.Add(1), "b_plus")
		cte := cb.From(Users)
		s, _, err := pg.With(cte).Select2(nc1, nc2).From(cte).Where(nc1.IsNull(), nc2.IsNotNull()).ToSQL()
		if err != nil || !strings.Contains(s, `"cte_null"."id" IS NULL`) || !strings.Contains(s, `"cte_null"."b_plus" IS NOT NULL`) {
			t.Errorf("SubBuilder NullCol/NullColAs got %q err=%v", s, err)
		}
		var nilSB *deform.SubBuilder
		zeroNC := nilSB.NullCol(Users.ID)
		zeroNCAs := nilSB.NullColAs(Users.ID, "x")
		if _, _, err := pg.Select2(zeroNC, zeroNCAs).From(Users).ToSQL(); err == nil {
			t.Errorf("expected error for nil SubBuilder NullCol/NullColAs")
		}
	})

	t.Run("I16_WithClient_custom_dialect_and_CompileExec_nil", func(t *testing.T) {
		c1 := deform.NewBuilder(r4CustomDialect{name: "custom", ph: "$"})
		c2 := deform.NewClient(&captureExec{}, r4CustomDialect{name: "custom", ph: ":"})
		cq := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
			return c1.SelectCol(Users.ID).From(Users).Where(Users.ID.EqExpr(p.Value())).SelectQuery
		})
		if _, err := cq.WithClient(c2).All(ctx, 1); err == nil || strings.Contains(err.Error(), "stop") {
			t.Errorf("WithClient accepted custom dialect placeholder mismatch: err=%v", err)
		}
		if _, err := deform.CompileExec(func(*deform.Params[int64]) deform.ExecQuery {
			return (*deform.InsertQuery)(nil)
		}); err == nil {
			t.Errorf("CompileExec accepted typed-nil *InsertQuery")
		}
		if _, err := deform.CompileExec(func(*deform.Params[int64]) deform.ExecQuery {
			return (*deform.UpdateQuery)(nil)
		}); err == nil {
			t.Errorf("CompileExec accepted typed-nil *UpdateQuery")
		}
	})

	t.Run("I21_cur_finish_panics_and_rows_close_err_propagation", func(t *testing.T) {
		closeBoom := errors.New("rows close failed")
		exec := &r4RowsExec{
			newRows: func() deform.Rows { return &r4CloseErrRows{closeErr: closeBoom} },
		}
		var hookErrs []error
		c := deform.NewClient(exec, postgres.New(), deform.WithHooks(hookFunc(func(ctx context.Context, _ *deform.HookInfo) (context.Context, func(deform.HookResult)) {
			return ctx, func(res deform.HookResult) { hookErrs = append(hookErrs, res.Err) }
		})))

		// 1. rows.Close() error propagation on Select.{All, One, OneOrNil, Iter} & Returning.{All, One}
		if _, err := c.SelectCol(Users.ID).From(Users).All(ctx); !errors.Is(err, closeBoom) {
			t.Errorf("Select.All dropped rows.Close error: %v", err)
		}
		if _, err := c.SelectCol(Users.ID).From(Users).One(ctx); !errors.Is(err, closeBoom) {
			t.Errorf("Select.One dropped rows.Close error: %v", err)
		}
		if _, _, err := c.SelectCol(Users.ID).From(Users).OneOrNil(ctx); !errors.Is(err, closeBoom) {
			t.Errorf("Select.OneOrNil dropped rows.Close error: %v", err)
		}
		var iterGotErr error
		for _, err := range c.SelectCol(Users.ID).From(Users).Iter(ctx) {
			if err != nil {
				iterGotErr = err
			}
		}
		if !errors.Is(iterGotErr, closeBoom) {
			t.Errorf("Select.Iter dropped rows.Close error: %v", iterGotErr)
		}
		if _, err := c.Insert(Users).Set(Users.Name, "x").ReturningCol(Users.ID).All(ctx); !errors.Is(err, closeBoom) {
			t.Errorf("Returning.All dropped rows.Close error: %v", err)
		}
		if _, err := c.Insert(Users).Set(Users.Name, "x").ReturningCol(Users.ID).One(ctx); !errors.Is(err, closeBoom) {
			t.Errorf("Returning.One dropped rows.Close error: %v", err)
		}

		// 2. Mapper panics on Select.One, CompiledQuery.One, PreparedQuery.One, ReturningQuery.One
		hookErrs = nil
		panicMapper := func(r *deform.Row) int64 {
			if r.Get(Users.ID) > 0 {
				panic("r4-one-boom")
			}
			return 0
		}
		catchPanic := func(fn func()) {
			defer func() { _ = recover() }()
			fn()
		}
		catchPanic(func() { _, _ = c.Select(panicMapper).From(Users).One(ctx) })
		cq := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
			return c.Select(panicMapper).From(Users).Where(Users.ID.EqExpr(p.Value()))
		})
		catchPanic(func() { _, _ = cq.One(ctx, 1) })
		pq, err := cq.Prepare(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer pq.Close()
		catchPanic(func() { _, _ = pq.One(ctx, 1) })
		catchPanic(func() { _, _ = c.Insert(Users).Set(Users.Name, "x").Returning(panicMapper).One(ctx) })

		if len(hookErrs) != 4 {
			t.Fatalf("expected 4 hook callbacks on One panics, got %d", len(hookErrs))
		}
		for i, he := range hookErrs {
			if he == nil {
				t.Errorf("One panic hook %d received Err=nil", i)
			}
		}
	})

	t.Run("I15_I22_hookedTxSession_TxFinished_and_nil_options", func(t *testing.T) {
		beg := &r4TxBeginner{newRows: func() deform.Rows { return &r4CloseErrRows{} }}
		c := deform.NewClient(beg, postgres.New(), nil) // nil ClientOption
		sess, _, err := c.BeginTx(ctx, nil)             // nil TxOption
		if err != nil {
			t.Fatal(err)
		}
		txC := c.WithExecutor(sess)
		cq := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
			return txC.SelectCol(Users.ID).From(Users).Where(Users.ID.EqExpr(p.Value())).SelectQuery
		})
		pq, err := cq.Prepare(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer pq.Close()
		if err := sess.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := pq.One(ctx, 1); !errors.Is(err, deform.ErrStmtClosed) {
			t.Errorf("hookedTxSession via WithExecutor post-Commit err=%v, want ErrStmtClosed", err)
		}
		if err := c.WithinTx(ctx, func(context.Context) error { return nil }, nil); err != nil {
			t.Errorf("WithinTx with nil TxOption err=%v", err)
		}

		// nil Hook inside WithHooks(nil) must not panic
		assertNoPanicErr(t, "WithHooks_nil_hook_does_not_panic", func() error {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("PANIC on WithHooks(nil): %v", r)
				}
			}()
			cNilHook := deform.NewClient(&captureExec{}, postgres.New(), deform.WithHooks(nil))
			_, err := cNilHook.SelectCol(Users.ID).From(Users).All(ctx)
			return err
		})
	})
}
