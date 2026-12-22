package e2e

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/sqlite"
	pgxdeform "github.com/ecospec/go-deform/driver/pgx"
	"github.com/jackc/pgx/v5/pgxpool"
)

func seedTenantAndUsers(t *testing.T, env *TargetEnv, n int) int64 {
	t.Helper()
	ctx := t.Context()
	if _, err := env.Client.Insert(Tenants).
		Set(Tenants.Slug, "rt-tenant").
		Set(Tenants.Name, "RedTeam Tenant").
		Exec(ctx); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	tenantID, err := env.Client.SelectCol(Tenants.ID).From(Tenants).Where(Tenants.Slug.Eq("rt-tenant")).One(ctx)
	if err != nil {
		t.Fatalf("lookup tenant: %v", err)
	}
	for i := 1; i <= n; i++ {
		ins := env.Client.Insert(Users).
			Set(Users.TenantID, tenantID).
			Set(Users.Email, fmt.Sprintf("u%d@rt.test", i)).
			Set(Users.Name, fmt.Sprintf("User%d", i)).
			Set(Users.Balance, int64(i*100)).
			SetJSON(Users.Metadata, UserMetadata{
				Role:   "member",
				Tier:   i,
				Active: i%2 == 0,
				Score:  float64(i) * 1.5,
				Prefs:  &UserPrefs{Theme: "light", Null: "explicit"},
			})
		if i > 1 {
			ins = ins.Set(Users.ManagerID, int64(1))
		}
		if _, err := ins.Exec(ctx); err != nil {
			t.Fatalf("seed user %d: %v", i, err)
		}
	}
	return tenantID
}

// TestRedTeamDB_SQLInjectionAndNulIdentExecution attempts live SQL injection via
// identifiers, parameter values, LIKE/ILIKE, and NUL bytes against all 4 real DB targets.
func TestRedTeamDB_SQLInjectionAndNulIdentExecution(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tenantID := seedTenantAndUsers(t, env, 2)

		t.Run("hardened_alias_and_value_sqli", func(t *testing.T) {
			evilAlias := `u"; DROP TABLE tenants; --`
			if env.IsMySQL() {
				evilAlias = "u`; DROP TABLE tenants; --"
			}
			uEvil := deform.Alias(Users, evilAlias)
			got, err := env.Client.SelectCol(uEvil.Name.As(evilAlias)).
				From(uEvil).
				Where(uEvil.Name.Eq("'; DROP TABLE tenants; --")).
				All(ctx)
			if err != nil {
				t.Fatalf("evil alias/value query failed: %v", err)
			}
			if len(got) != 0 {
				t.Fatalf("unexpected match: %v", got)
			}
			// Also check LIKE/ILIKE with SQLi payload and wildcards.
			if _, err := env.Client.SelectCol(Users.ID).From(Users).
				Where(Users.Name.Like("%' OR '1'='1")).
				All(ctx); err != nil {
				t.Fatalf("LIKE SQLi payload failed: %v", err)
			}
			if _, err := env.Client.SelectCol(Users.ID).From(Users).
				Where(Users.Name.ILike("%'; SELECT 1;--")).
				All(ctx); err != nil {
				t.Fatalf("ILIKE SQLi payload failed: %v", err)
			}
			// Verify tenants table still intact.
			cnt, err := env.Client.SelectCol(deform.CountAll()).From(Tenants).One(ctx)
			if err != nil || cnt != 1 {
				t.Fatalf("tenants table corrupted: cnt=%d err=%v", cnt, err)
			}
		})

		t.Run("empty_col_alias_fails_at_compile", func(t *testing.T) {
			q := env.Client.SelectCol(Users.ID.As("")).From(Users)
			if _, _, err := q.ToSQL(); err == nil {
				t.Errorf("%s As(\"\") ToSQL unexpectedly succeeded", env.Kind)
			}
			if _, err := q.All(ctx); err == nil || !strings.Contains(err.Error(), "deform:") {
				t.Errorf("%s As(\"\") All expected deform error, got: %v", env.Kind, err)
			}
		})

		t.Run("nul_byte_in_identifier_rejected_at_compile", func(t *testing.T) {
			uNul := deform.Alias(Users, "u\x00evil")
			q := env.Client.SelectCol(uNul.ID).From(uNul)
			if _, _, err := q.ToSQL(); err == nil {
				t.Errorf("%s NUL byte in Alias ToSQL unexpectedly succeeded", env.Kind)
			}
			if _, err := q.All(ctx); err == nil || !strings.Contains(err.Error(), "deform:") {
				t.Errorf("%s NUL byte in Alias All expected deform error, got: %v", env.Kind, err)
			}
		})

		t.Run("nul_byte_in_parameter_value", func(t *testing.T) {
			_, err := env.Client.Insert(Users).
				Set(Users.TenantID, tenantID).
				Set(Users.Email, "nul@rt.test").
				Set(Users.Name, "bad\x00name").
				Exec(ctx)
			if err != nil {
				t.Logf("%s rejected NUL byte in TEXT param as expected/DB-specific: %v", env.Kind, err)
			}
		})
	})
}

// TestRedTeamDB_LagLeadExecution executes Lag/Lead window functions on all 4 real targets.
// Bug: window.go passes Go int offset as a bound SQL parameter ($1/?), which fails on
// MySQL 8.4 (requires literal integer) and fails on PostgreSQL if typed as int8/bigint.
func TestRedTeamDB_LagLeadExecution(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		seedTenantAndUsers(t, env, 3)

		w := deform.Window().OrderBy(Users.ID.Asc())
		type rowView struct {
			ID   int64
			Prev *int64
		}
		q := env.Client.Select(func(r *deform.Row) rowView {
			return rowView{
				ID:   r.Get(Users.ID),
				Prev: r.GetPtr(deform.Lag(Users.Balance, 1).Over(w)),
			}
		}).From(Users).OrderBy(Users.ID.Asc())

		rows, err := q.All(ctx)
		if err != nil {
			sqlStr, args, _ := q.ToSQL()
			t.Fatalf("%s Lag(col, 1) failed at DB execution: %v (sql=%q args=%v)", env.Kind, err, sqlStr, args)
		}
		if len(rows) != 3 || rows[0].Prev != nil || rows[1].Prev == nil || *rows[1].Prev != 100 {
			t.Fatalf("%s unexpected Lag results: %+v", env.Kind, rows)
		}
	})
}

// TestRedTeamDB_JSONPathNullAndCompositeDivergence tests JSON null vs SQL NULL,
// missing paths, Path[*string], and non-ASCII keys across all 4 live DB targets.
func TestRedTeamDB_JSONPathNullAndCompositeDivergence(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tenantID := seedTenantAndUsers(t, env, 1)

		// Row 2: explicit JSON null values inside JSON object!
		env.ExecRaw(t,
			fmt.Sprintf(`INSERT INTO users (tenant_id, email, name, metadata) VALUES (%s, %s, %s, %s)`,
				ph(env, 1), ph(env, 2), ph(env, 3), ph(env, 4)),
			tenantID, "jsonnull@rt.test", "JSONNull",
			`{"role": null, "tier": null, "active": null, "score": null, "café": "espresso", "prefs": {"null": "literal_null_key"}}`,
		)

		t.Run("json_null_text_returns_nil_pointer", func(t *testing.T) {
			got, err := env.Client.SelectCol(Users.Metadata.PathText("$.role")).
				From(Users).Where(Users.Email.Eq("jsonnull@rt.test")).
				SelectQuery.All(ctx)
			_ = got
			// Use GetPtr to inspect SQL NULL vs string "null"
			ptrs, err := env.Client.Select(func(r *deform.Row) *string {
				return r.GetPtr(Users.Metadata.PathText("$.role"))
			}).From(Users).Where(Users.Email.Eq("jsonnull@rt.test")).All(ctx)
			if err != nil {
				t.Fatalf("%s PathText on JSON null failed: %v", env.Kind, err)
			}
			if len(ptrs) != 1 || ptrs[0] != nil {
				val := "<nil>"
				if len(ptrs) > 0 && ptrs[0] != nil {
					val = fmt.Sprintf("%q", *ptrs[0])
				}
				t.Errorf("%s PathText on JSON null returned %s instead of SQL NULL (nil)", env.Kind, val)
			}
		})

		t.Run("json_null_int_returns_nil_pointer", func(t *testing.T) {
			ptrs, err := env.Client.Select(func(r *deform.Row) *int64 {
				return r.GetPtr(Users.Metadata.PathInt("$.tier"))
			}).From(Users).Where(Users.Email.Eq("jsonnull@rt.test")).All(ctx)
			if err != nil {
				t.Errorf("%s PathInt on JSON null failed (strict CAST error): %v", env.Kind, err)
				return
			}
			if len(ptrs) != 1 || ptrs[0] != nil {
				t.Errorf("%s PathInt on JSON null returned %v instead of nil", env.Kind, ptrs)
			}
		})

		t.Run("json_null_bool_returns_nil_pointer", func(t *testing.T) {
			ptrs, err := env.Client.Select(func(r *deform.Row) *bool {
				return r.GetPtr(Users.Metadata.PathBool("$.active"))
			}).From(Users).Where(Users.Email.Eq("jsonnull@rt.test")).All(ctx)
			if err != nil {
				t.Errorf("%s PathBool on JSON null failed: %v", env.Kind, err)
				return
			}
			if len(ptrs) != 1 || ptrs[0] != nil {
				t.Errorf("%s PathBool on JSON null returned %v instead of nil", env.Kind, ptrs)
			}
		})

		t.Run("json_null_float_returns_nil_pointer", func(t *testing.T) {
			ptrs, err := env.Client.Select(func(r *deform.Row) *float64 {
				return r.GetPtr(Users.Metadata.PathFloat("$.score"))
			}).From(Users).Where(Users.Email.Eq("jsonnull@rt.test")).All(ctx)
			if err != nil {
				t.Errorf("%s PathFloat on JSON null failed: %v", env.Kind, err)
				return
			}
			if len(ptrs) != 1 || ptrs[0] != nil {
				t.Errorf("%s PathFloat on JSON null returned %v instead of nil", env.Kind, ptrs)
			}
		})

		t.Run("path_generic_star_string_unquoted", func(t *testing.T) {
			val, err := env.Client.SelectCol(Users.Metadata.Path[*string]("$.prefs.null")).
				From(Users).Where(Users.Email.Eq("jsonnull@rt.test")).One(ctx)
			if err != nil {
				t.Fatalf("%s Path[*string] failed: %v", env.Kind, err)
			}
			if val == nil || *val != "literal_null_key" {
				gotStr := "<nil>"
				if val != nil {
					gotStr = *val
				}
				t.Errorf("%s Path[*string] returned %q, want %q", env.Kind, gotStr, "literal_null_key")
			}
		})

		t.Run("non_ascii_json_key", func(t *testing.T) {
			val, err := env.Client.SelectCol(Users.Metadata.PathText("$.café")).
				From(Users).Where(Users.Email.Eq("jsonnull@rt.test")).One(ctx)
			if err != nil || val != "espresso" {
				t.Errorf("%s non-ASCII JSON key failed: val=%q err=%v", env.Kind, val, err)
			}
		})
	})
}

func ph(env *TargetEnv, n int) string {
	if env.IsPostgres() {
		return fmt.Sprintf("$%d", n)
	}
	return "?"
}

// TestRedTeamDB_CountPageAndSetOpBugs verifies Count/Page/Union live failures.
func TestRedTeamDB_CountPageAndSetOpBugs(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tenantID := seedTenantAndUsers(t, env, 3)

		// Create an order for join tests.
		if _, err := env.Client.Insert(Orders).
			Set(Orders.TenantID, tenantID).
			Set(Orders.UserID, int64(1)).
			Set(Orders.OrderNo, "ORD-1").
			Exec(ctx); err != nil {
			t.Fatalf("insert order: %v", err)
		}

		t.Run("count_and_page_ungrouped_aggregate", func(t *testing.T) {
			q := env.Client.SelectCol(deform.CountAll()).From(Users)
			page, err := q.Page(ctx, 1, 10)
			if err != nil {
				t.Fatalf("Page: %v", err)
			}
			if page.Total != int64(len(page.Items)) {
				t.Errorf("%s ungrouped aggregate Page inconsistent: Total=%d, len(Items)=%d (items=%v)",
					env.Kind, page.Total, len(page.Items), page.Items)
			}
		})

		t.Run("distinct_join_duplicate_col_name_count", func(t *testing.T) {
			q := env.Client.Select2(Users.ID, Orders.ID).
				From(Users).
				Join(Orders, Orders.UserID.EqCol(Users.ID)).
				Distinct()
			cnt, err := q.Count(ctx)
			if err != nil {
				sqlStr, _, _ := q.ToCountSQL()
				t.Errorf("%s Distinct join Count() failed: %v (sql=%s)", env.Kind, err, sqlStr)
				return
			}
			if cnt != 1 {
				t.Errorf("%s Distinct join Count() = %d, want 1", env.Kind, cnt)
			}
		})

		t.Run("union_left_limit_with_duplicate_col_names", func(t *testing.T) {
			q1 := env.Client.Select2(Users.ID, Orders.ID).
				From(Users).
				Join(Orders, Orders.UserID.EqCol(Users.ID)).
				Limit(1)
			q2 := env.Client.Select2(Users.ID, Orders.ID).
				From(Users).
				Join(Orders, Orders.UserID.EqCol(Users.ID))
			rows, err := q1.Union(q2.SelectQuery).All(ctx)
			if err != nil {
				sqlStr, _, _ := q1.Union(q2.SelectQuery).ToSQL()
				t.Errorf("%s Limit().Union() with duplicate col names failed: %v (sql=%s)", env.Kind, err, sqlStr)
				return
			}
			if len(rows) != 1 {
				t.Errorf("got %d rows, want 1", len(rows))
			}
		})

		t.Run("union_order_by_aliased_column", func(t *testing.T) {
			q1 := env.Client.SelectCol(Users.Name.As("uname")).From(Users)
			q2 := env.Client.SelectCol(Tenants.Name.As("uname")).From(Tenants)
			_, err := q1.Union(q2).OrderBy(Users.Name.Asc()).All(ctx)
			if err != nil {
				t.Errorf("%s Union().OrderBy(Users.Name.Asc()) failed on aliased projection: %v", env.Kind, err)
			}
		})

		if env.SupportsRowLocks {
			t.Run("union_for_update", func(t *testing.T) {
				q1 := env.Client.SelectCol(Users.ID).From(Users)
				q2 := env.Client.SelectCol(Tenants.ID).From(Tenants)
				_, err := q1.Union(q2).ForUpdate().All(ctx)
				if !errors.Is(err, deform.ErrUnsupportedByDialect) {
					t.Errorf("%s Union().ForUpdate() err=%v, want ErrUnsupportedByDialect", env.Kind, err)
				}
			})
		}
	})
}

// TestRedTeamDB_InsertFromNestedCTEAndAlias tests InsertFrom with a source SelectQuery
// carrying its own CTE, and Insert(Alias(Table)) across dialects.
func TestRedTeamDB_InsertFromNestedCTEAndAlias(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tenantID := seedTenantAndUsers(t, env, 1)

		t.Run("insert_from_select_with_cte", func(t *testing.T) {
			cb := deform.NewCTE("src")
			slugCol := cb.ColAs(deform.Val("copied-slug"), "slug")
			nameCol := cb.ColAs(deform.Val("Copied Name"), "name")
			cte := cb.From(Tenants).Where(Tenants.ID.Eq(tenantID))
			src := env.Client.With(cte).Select(func(r *deform.Row) struct{ S, N string } {
				return struct{ S, N string }{r.Get(slugCol), r.Get(nameCol)}
			}).From(cte)

			q := env.Client.InsertFrom(Tenants).Cols(Tenants.Slug, Tenants.Name).Query(src)
			_, err := q.Exec(ctx)
			if err != nil {
				sqlStr, _, _ := q.ToSQL()
				t.Errorf("%s InsertFrom(src with CTE) failed at DB: %v (sql=%s)", env.Kind, err, sqlStr)
			}
		})

		t.Run("insert_aliased_table", func(t *testing.T) {
			tu := deform.Alias(Tenants, "t_alias")
			q := env.Client.Insert(tu).Set(tu.Slug, "aliased-slug").Set(tu.Name, "Aliased")
			_, err := q.Exec(ctx)
			if env.IsMySQL() {
				if !errors.Is(err, deform.ErrUnsupportedByDialect) {
					t.Errorf("mysql Insert(Alias(table)) err=%v, want ErrUnsupportedByDialect", err)
				}
				return
			}
			if err != nil {
				sqlStr, _, _ := q.ToSQL()
				t.Errorf("%s Insert(Alias(table)) failed at DB: %v (sql=%s)", env.Kind, err, sqlStr)
			}
		})
	})
}

// openIsolatedPool opens a dedicated pool with maxConns=2 so connection-leak stress
// tests cannot perturb the shared harness pool settings.
func openIsolatedPool(t *testing.T, env *TargetEnv, maxConns int) *deform.Client {
	t.Helper()
	switch env.Kind {
	case TargetPostgresStdlib:
		db, err := sql.Open("pgx", postgresDSN())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		db.SetMaxOpenConns(maxConns)
		db.SetMaxIdleConns(maxConns)
		return deform.NewSQLClient(db, env.Dialect)
	case TargetPostgresPGX:
		cfg, err := pgxpool.ParseConfig(postgresDSN())
		if err != nil {
			t.Fatal(err)
		}
		cfg.MaxConns = int32(maxConns)
		pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return pgxdeform.NewClient(pool)
	case TargetMySQL:
		db, err := sql.Open("mysql", mysqlDSN())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		db.SetMaxOpenConns(maxConns)
		db.SetMaxIdleConns(maxConns)
		return deform.NewSQLClient(db, env.Dialect)
	case TargetSQLite:
		dbPath := filepath.Join(t.TempDir(), "isolated.sqlite")
		u := url.URL{Scheme: "file", Path: filepath.ToSlash(dbPath)}
		q := url.Values{}
		q.Add("_pragma", "foreign_keys(1)")
		q.Add("_pragma", "journal_mode(WAL)")
		q.Add("_pragma", "busy_timeout(5000)")
		u.RawQuery = q.Encode()
		db, err := sql.Open("sqlite", u.String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		db.SetMaxOpenConns(maxConns)
		db.SetMaxIdleConns(maxConns)
		for _, stmt := range schemaDDL(TargetSQLite) {
			if _, err := db.ExecContext(t.Context(), stmt); err != nil {
				t.Fatal(err)
			}
		}
		return deform.NewSQLClient(db, env.Dialect)
	default:
		t.Fatalf("unknown target %s", env.Kind)
		return nil
	}
}

// TestRedTeamDB_Hardened_IterEarlyBreakNoPoolExhaustion verifies that breaking out of
// Select.Iter, CompiledQuery.Iter, PreparedQuery.Iter, Returning.Iter, or panicking inside
// an Iter loop body does NOT leak connections under MaxOpenConns(2).
func TestRedTeamDB_Hardened_IterEarlyBreakNoPoolExhaustion(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		c := openIsolatedPool(t, env, 2)
		ctx := t.Context()

		if _, err := c.Insert(Tenants).Set(Tenants.Slug, "pool-t").Set(Tenants.Name, "Pool").Exec(ctx); err != nil {
			t.Fatal(err)
		}
		tid, err := c.SelectCol(Tenants.ID).From(Tenants).Where(Tenants.Slug.Eq("pool-t")).One(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for i := range 5 {
			if _, err := c.Insert(Users).
				Set(Users.TenantID, tid).
				Set(Users.Email, fmt.Sprintf("pool%d@rt.test", i)).
				Set(Users.Name, fmt.Sprintf("P%d", i)).
				Exec(ctx); err != nil {
				t.Fatal(err)
			}
		}

		compiled := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
			return c.SelectCol(Users.ID).From(Users).Where(Users.TenantID.EqExpr(p.Value())).OrderBy(Users.ID.Asc()).SelectQuery
		})

		var prep *deform.PreparedQuery[int64, int64]
		if !env.IsPostgres() || env.Kind == TargetPostgresStdlib {
			prep, err = compiled.Prepare(ctx)
			if err != nil {
				t.Fatalf("Prepare: %v", err)
			}
			defer prep.Close()
		}

		for iterNum := range 40 {
			iterCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			for _, err := range c.SelectCol(Users.ID).From(Users).OrderBy(Users.ID.Asc()).Iter(iterCtx) {
				if err != nil {
					cancel()
					t.Fatalf("Select.Iter #%d: %v", iterNum, err)
				}
				break
			}
			for _, err := range compiled.Iter(iterCtx, tid) {
				if err != nil {
					cancel()
					t.Fatalf("Compiled.Iter #%d: %v", iterNum, err)
				}
				break
			}
			if prep != nil {
				for _, err := range prep.Iter(iterCtx, tid) {
					if err != nil {
						cancel()
						t.Fatalf("Prepared.Iter #%d: %v", iterNum, err)
					}
					break
				}
			}
			// Panic inside Iter body must still close rows and release conn!
			func() {
				defer func() { _ = recover() }()
				for _, err := range c.SelectCol(Users.ID).From(Users).Iter(iterCtx) {
					if err != nil {
						t.Errorf("Iter panic prep err: %v", err)
						return
					}
					panic("loop body abort")
				}
			}()
			cancel()
		}

		// Verify connections are healthy with a strict timeout.
		probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		cnt, err := c.SelectCol(deform.CountAll()).From(Users).One(probeCtx)
		if err != nil || cnt != 5 {
			t.Fatalf("post-stress query failed (possible pool exhaustion!): cnt=%d err=%v", cnt, err)
		}
	})
}

// TestRedTeamDB_Hardened_PanicRollbackAndSavepointRecovery verifies full tx rollback
// on panic, savepoint rollback on recovered nested panic, and PG 25P02 recovery.
func TestRedTeamDB_Hardened_PanicRollbackAndSavepointRecovery(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := seedTenantAndUsers(t, env, 1)

		// 1. Outer WithinTx panic must roll back and propagate panic.
		var outerPanic any
		func() {
			defer func() { outerPanic = recover() }()
			_ = env.Client.WithinTx(ctx, func(txCtx context.Context) error {
				if _, err := env.Client.Insert(Users).
					Set(Users.TenantID, tid).
					Set(Users.Email, "panic-outer@rt.test").
					Set(Users.Name, "PanicOuter").
					Exec(txCtx); err != nil {
					return err
				}
				panic("outer-boom")
			})
		}()
		if outerPanic != "outer-boom" {
			t.Fatalf("expected outer panic propagated, got %v", outerPanic)
		}
		cnt, err := env.Client.SelectCol(deform.CountAll()).From(Users).
			Where(Users.Email.Eq("panic-outer@rt.test")).One(ctx)
		if err != nil || cnt != 0 {
			t.Fatalf("outer panic did not roll back: cnt=%d err=%v", cnt, err)
		}

		// 2. Nested savepoint panic (recovered by caller) + SQL error (recovered by savepoint)
		// must roll back only the inner savepoint and allow outer commit.
		err = env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			if _, err := env.Client.Insert(Users).
				Set(Users.TenantID, tid).
				Set(Users.Email, "outer-keep1@rt.test").
				Set(Users.Name, "Keep1").
				Exec(txCtx); err != nil {
				return err
			}

			// Nested savepoint that panics (caught by caller)
			var innerPanic any
			func() {
				defer func() { innerPanic = recover() }()
				_ = env.Client.Savepoint(txCtx, func(spCtx context.Context) error {
					if _, err := env.Client.Insert(Users).
						Set(Users.TenantID, tid).
						Set(Users.Email, "sp-panic@rt.test").
						Set(Users.Name, "SPPanic").
						Exec(spCtx); err != nil {
						return err
					}
					panic("sp-boom")
				})
			}()
			if innerPanic != "sp-boom" {
				return fmt.Errorf("expected sp-boom, got %v", innerPanic)
			}

			// Nested savepoint that hits a unique constraint SQL error (tests PG 25P02 recovery)
			spErr := env.Client.Savepoint(txCtx, func(spCtx context.Context) error {
				_, err := env.Client.Insert(Users).
					Set(Users.TenantID, tid).
					Set(Users.Email, "u1@rt.test"). // duplicate!
					Set(Users.Name, "Dup").
					Exec(spCtx)
				return err
			})
			if spErr == nil {
				return errors.New("expected duplicate error")
			}

			// Outer transaction should still be healthy and able to write & commit!
			_, err := env.Client.Insert(Users).
				Set(Users.TenantID, tid).
				Set(Users.Email, "outer-keep2@rt.test").
				Set(Users.Name, "Keep2").
				Exec(txCtx)
			return err
		})
		if err != nil {
			t.Fatalf("outer tx after savepoint panic/error failed: %v", err)
		}

		kept, err := env.Client.SelectCol(Users.Email).From(Users).
			Where(Users.Email.In("outer-keep1@rt.test", "outer-keep2@rt.test", "sp-panic@rt.test")).
			All(ctx)
		if err != nil || len(kept) != 2 {
			t.Fatalf("unexpected rows after savepoint recovery: %v err=%v", kept, err)
		}
	})
}

// TestRedTeamDB_ContextCancelAndPreparedPinning tests context cancellation mid-tx
// and prepared statements prepared on DB vs inside WithinTx with SetMaxOpenConns(1).
func TestRedTeamDB_ContextCancelAndPreparedPinning(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()

		t.Run("mid_tx_cancel_rolls_back", func(t *testing.T) {
			c := openIsolatedPool(t, env, 2)
			if _, err := c.Insert(Tenants).Set(Tenants.Slug, "ctx-t").Set(Tenants.Name, "Ctx").Exec(ctx); err != nil {
				t.Fatal(err)
			}
			txCtxParent, cancel := context.WithCancel(ctx)
			err := c.WithinTx(txCtxParent, func(txCtx context.Context) error {
				if _, err := c.Insert(Tenants).Set(Tenants.Slug, "ctx-rb").Set(Tenants.Name, "RB").Exec(txCtx); err != nil {
					return err
				}
				cancel()
				_, err := c.SelectCol(Tenants.ID).From(Tenants).All(txCtx)
				return err
			})
			if err == nil {
				t.Fatalf("expected error after cancelling ctx mid-tx")
			}
			cnt, err := c.SelectCol(deform.CountAll()).From(Tenants).Where(Tenants.Slug.Eq("ctx-rb")).One(ctx)
			if err != nil || cnt != 0 {
				t.Fatalf("cancelled tx was not rolled back cleanly: cnt=%d err=%v", cnt, err)
			}
		})

		t.Run("prepared_stmt_tx_pinning_maxconns_1", func(t *testing.T) {
			c := openIsolatedPool(t, env, 1)
			if _, err := c.Insert(Tenants).Set(Tenants.Slug, "prep-t").Set(Tenants.Name, "Prep").Exec(ctx); err != nil {
				t.Fatal(err)
			}
			compiledSel := deform.MustCompileSelect(func(slug *deform.Params[string]) *deform.SelectQuery[int64] {
				return c.SelectCol(Tenants.ID).From(Tenants).Where(Tenants.Slug.EqExpr(slug.Value())).SelectQuery
			})
			compiledUpd := deform.MustCompileExec(func(slug *deform.Params[string]) deform.ExecQuery {
				return c.Update(Tenants).Set(Tenants.Name, "Updated").Where(Tenants.Slug.EqExpr(slug.Value()))
			})

			pq, err := compiledSel.Prepare(ctx)
			if err != nil {
				t.Fatalf("%s Prepare sel: %v", env.Kind, err)
			}
			defer pq.Close()
			pe, err := compiledUpd.Prepare(ctx)
			if err != nil {
				t.Fatalf("%s Prepare upd: %v", env.Kind, err)
			}
			defer pe.Close()

			// Run inside WithinTx with SetMaxOpenConns(1)!
			txCtxTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			err = c.WithinTx(txCtxTimeout, func(txCtx context.Context) error {
				id, err := pq.One(txCtx, "prep-t")
				if err != nil || id == 0 {
					return fmt.Errorf("pq.One in tx: id=%d err=%w", id, err)
				}
				if _, err := pe.Exec(txCtx, "prep-t"); err != nil {
					return fmt.Errorf("pe.Exec in tx: %w", err)
				}
				// Re-use same prepared query outside of iter break inside tx
				for _, err := range pq.Iter(txCtx, "prep-t") {
					if err != nil {
						return err
					}
					break
				}
				return nil
			})
			if err != nil {
				t.Fatalf("%s prepared stmt in WithinTx(MaxOpenConns=1) failed: %v", env.Kind, err)
			}

			// Now test preparing INSIDE WithinTx and calling AFTER commit (should fail cleanly, never panic).
			var txStmt *deform.PreparedQuery[string, int64]
			if err := c.WithinTx(txCtxTimeout, func(txCtx context.Context) error {
				var err error
				txStmt, err = compiledSel.Prepare(txCtx)
				return err
			}); err != nil {
				t.Fatalf("Prepare inside tx: %v", err)
			}
			defer txStmt.Close()
			if _, err := txStmt.One(ctx, "prep-t"); err == nil {
				t.Errorf("%s tx-prepared stmt succeeded after tx committed", env.Kind)
			}
		})

		t.Run("pgx_concurrent_txCtx_sharing", func(t *testing.T) {
			if env.Kind != TargetPostgresPGX {
				return
			}
			// Concurrent goroutines sharing one txCtx fail fast with ErrConcurrentTxAccess (zero races or conn busy).
			var mu sync.Mutex
			var unexpected []error
			var okCount int
			err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
				var wg sync.WaitGroup
				for range 4 {
					wg.Add(1)
					go func() {
						defer wg.Done()
						_, qErr := env.Client.SelectCol(Tenants.ID).From(Tenants).Limit(1).All(txCtx)
						mu.Lock()
						if qErr == nil {
							okCount++
						} else if !errors.Is(qErr, deform.ErrConcurrentTxAccess) {
							unexpected = append(unexpected, qErr)
						}
						mu.Unlock()
					}()
				}
				wg.Wait()
				return nil
			})
			if err != nil || len(unexpected) != 0 || okCount == 0 {
				t.Errorf("pgx concurrent txCtx use produced err=%v okCount=%d unexpected=%v", err, okCount, unexpected)
			}
		})
	})
}

// TestRedTeamDB_BoundariesParamsUnicodeNaN tests empty IN/NOT IN with NULLs,
// 65536 parameters, NaN/Inf floats, invalid UTF-8, emojis, and RawCond '?' in literal.
func TestRedTeamDB_BoundariesParamsUnicodeNaN(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := seedTenantAndUsers(t, env, 2)

		t.Run("hardened_empty_in_and_not_in_null_semantics", func(t *testing.T) {
			// User1 has ManagerID = NULL; User2 has ManagerID = 1.
			inRows, err := env.Client.SelectCol(Users.ID).From(Users).
				Where(Users.ManagerID.In()).All(ctx)
			if err != nil || len(inRows) != 0 {
				t.Fatalf("ManagerID.In() = %v, %v; want empty", inRows, err)
			}
			notInRows, err := env.Client.SelectCol(Users.ID).From(Users).
				Where(Users.ManagerID.NotIn()).OrderBy(Users.ID.Asc()).All(ctx)
			if err != nil || len(notInRows) != 2 {
				t.Fatalf("ManagerID.NotIn() = %v, %v; want [1 2] (incl. NULL row)", notInRows, err)
			}
		})

		t.Run("raw_literal_question_mark_live_execution", func(t *testing.T) {
			// Ensure RawCond("name = '?'", "User1") fails/corrupts on live DBs
			rows, err := env.Client.SelectCol(Users.ID).From(Users).
				Where(deform.RawCond("name = '?'", "User1")).All(ctx)
			if err != nil || len(rows) != 0 {
				// Wait: if someone literally meant name = '?' (0 args), they wrote 1 arg;
				// if someone meant name = '?' AND id = ?, check that:
			}
			_ = err
			rows2, err2 := env.Client.SelectCol(Users.ID).From(Users).
				Where(deform.RawCond("name = '?' AND tenant_id = ?", tid)).All(ctx)
			if err2 != nil {
				t.Errorf("%s RawCond with '?' inside literal failed: %v (rows=%v)", env.Kind, err2, rows2)
			}
		})

		t.Run("unicode_emoji_wildcards", func(t *testing.T) {
			emoji := "Alice 🚀👨‍👩‍👧‍👦 %_\\ O'Reilly \"quoted\""
			if _, err := env.Client.Insert(Users).
				Set(Users.TenantID, tid).
				Set(Users.Email, "emoji@rt.test").
				Set(Users.Name, emoji).
				Exec(ctx); err != nil {
				t.Fatalf("%s emoji insert failed: %v", env.Kind, err)
			}
			got, err := env.Client.SelectCol(Users.Name).From(Users).
				Where(Users.Email.Eq("emoji@rt.test")).One(ctx)
			if err != nil || got != emoji {
				t.Fatalf("%s emoji roundtrip mismatch: got %q, want %q, err=%v", env.Kind, got, emoji, err)
			}
		})

		t.Run("nan_and_inf_floats", func(t *testing.T) {
			for _, tc := range []struct {
				label string
				val   float64
			}{
				{"NaN", math.NaN()},
				{"+Inf", math.Inf(1)},
				{"-Inf", math.Inf(-1)},
			} {
				_, err := env.Client.Insert(Users).
					Set(Users.TenantID, tid).
					Set(Users.Email, "flt-"+tc.label+"@rt.test").
					Set(Users.Name, tc.label).
					Set(Users.Score, tc.val).
					Exec(ctx)
				if err != nil {
					t.Logf("%s rejected %s float: %v", env.Kind, tc.label, err)
				}
			}
		})

		t.Run("massive_in_65536_params", func(t *testing.T) {
			ids := make([]int64, 65536)
			for i := range ids {
				ids[i] = int64(i + 1)
			}
			rows, err := env.Client.SelectCol(Users.ID).From(Users).
				Where(Users.ID.In(ids...)).All(ctx)
			if err != nil {
				t.Logf("%s 65536-param IN failed at driver/DB limit: %v", env.Kind, err)
			} else if len(rows) < 2 {
				t.Fatalf("%s 65536-param IN returned %d rows", env.Kind, len(rows))
			}
		})

		t.Run("invalid_utf8_bytes_in_string", func(t *testing.T) {
			badUTF8 := string([]byte{0xff, 0xfe, 'a'})
			_, err := env.Client.Insert(Users).
				Set(Users.TenantID, tid).
				Set(Users.Email, "badutf8@rt.test").
				Set(Users.Name, badUTF8).
				Exec(ctx)
			if err != nil {
				t.Logf("%s rejected invalid UTF-8 string: %v", env.Kind, err)
			}
		})
	})
}

// TestRedTeamDB_DuplicateSetAndBatchSetOpt tests real DB failures when a query
// builder chains .Set(col, ...) twice on the same column, or uses RowWriter.SetOpt(nil)
// on a NOT NULL DEFAULT column.
func TestRedTeamDB_DuplicateSetAndBatchSetOpt(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := seedTenantAndUsers(t, env, 1)

		t.Run("duplicate_set_in_insert_fails_at_db", func(t *testing.T) {
			q := env.Client.Insert(Users).
				Set(Users.TenantID, tid).
				Set(Users.Email, "dup@rt.test").
				Set(Users.Name, "first").
				Set(Users.Name, "second")
			_, err := q.Exec(ctx)
			if err != nil {
				sqlStr, _, _ := q.ToSQL()
				t.Errorf("%s Insert with overridden Set() emitted duplicate column and failed at DB: %v (sql=%s)", env.Kind, err, sqlStr)
			}
		})

		t.Run("duplicate_set_in_update_fails_on_pg", func(t *testing.T) {
			q := env.Client.Update(Users).
				Set(Users.Name, "first").
				Set(Users.Name, "second").
				Where(Users.Email.Eq("u1@rt.test"))
			_, err := q.Exec(ctx)
			if err != nil {
				sqlStr, _, _ := q.ToSQL()
				t.Errorf("%s Update with overridden Set() failed at DB: %v (sql=%s)", env.Kind, err, sqlStr)
			}
		})

		t.Run("targetless_on_conflict_do_update_rejected_on_pg_and_sqlite", func(t *testing.T) {
			if env.IsMySQL() {
				return
			}
			q := env.Client.Insert(Users).
				Set(Users.TenantID, tid).
				Set(Users.Email, "targetless@rt.test").
				Set(Users.Name, "x").
				OnConflict().DoUpdate().Set(Users.Name, "y")
			_, err := q.Exec(ctx)
			if !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Errorf("%s targetless OnConflict().DoUpdate() err=%v, want ErrUnsupportedByDialect", env.Kind, err)
			}
		})

		t.Run("batch_SetOpt_nil_on_not_null_default_column", func(t *testing.T) {
			// Single Insert.SetOpt(Users.Status, nil) omits column -> uses DB DEFAULT ('active').
			// Batch RowWriter.SetOpt(Users.Status, nil) emits NULL -> fails NOT NULL constraint!
			type rowIn struct {
				Email  string
				Status *string
			}
			s := "vip"
			items := []rowIn{
				{Email: "b1@rt.test", Status: &s},
				{Email: "b2@rt.test", Status: nil},
			}
			q := env.Client.InsertBatch(Users, items, func(it rowIn, w *deform.RowWriter) {
				w.Set(Users.TenantID, tid)
				w.Set(Users.Email, it.Email)
				w.Set(Users.Name, it.Email)
				w.SetOrDefault(Users.Status, it.Status)
			})
			_, err := q.Exec(ctx)
			if err != nil {
				sqlStr, _, _ := q.ToSQL()
				t.Errorf("%s InsertBatch SetOpt(nil) on NOT NULL DEFAULT col failed (emitted NULL instead of DEFAULT): %v (sql=%s)", env.Kind, err, sqlStr)
			}
		})
	})
}

// --- Round 2 Live Adversarial Bypass & Verification Suites ---

func TestRedTeamDB_R2_CountAndSetOpBypass(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := seedTenantAndUsers(t, env, 3)

		// Rename users so User ID order != Name order, and insert orders so Orders.ID order != Users.ID order.
		if _, err := env.Client.Update(Users).Set(Users.Name, "Zoe").Where(Users.Email.Eq("u1@rt.test")).Exec(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := env.Client.Update(Users).Set(Users.Name, "Amy").Where(Users.Email.Eq("u2@rt.test")).Exec(ctx); err != nil {
			t.Fatal(err)
		}
		uIDs, err := env.Client.SelectCol(Users.ID).From(Users).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil || len(uIDs) < 3 {
			t.Fatalf("fetch user IDs: %v", err)
		}
		for i, uid := range uIDs {
			// Insert orders in reverse relation so Orders.ID order differs cleanly.
			if _, err := env.Client.Insert(Orders).
				Set(Orders.TenantID, tid).
				Set(Orders.UserID, uid).
				Set(Orders.OrderNo, fmt.Sprintf("ORD-%d", 10-i)).
				Set(Orders.Total, int64((3-i)*100)).
				Exec(ctx); err != nil {
				t.Fatal(err)
			}
		}

		t.Run("count_aggregate_bypass_isdistinctfrom_in_like", func(t *testing.T) {
			c1 := deform.When(deform.CountAll().IsDistinctFrom(0), deform.Val[int64](1)).Else(deform.Val[int64](0))
			if cnt, err := env.Client.SelectCol(c1).From(Users).Count(ctx); err != nil || cnt != 1 {
				t.Errorf("%s CASE WHEN CountAll().IsDistinctFrom(0) Count() = %d (err=%v), want 1", env.Kind, cnt, err)
			}
			c2 := deform.When(deform.CountAll().In(1, 2, 3), deform.Val[int64](1)).Else(deform.Val[int64](0))
			if cnt, err := env.Client.SelectCol(c2).From(Users).Count(ctx); err != nil || cnt != 1 {
				t.Errorf("%s CASE WHEN CountAll().In(1,2,3) Count() = %d (err=%v), want 1", env.Kind, cnt, err)
			}
			c3 := deform.When(deform.CastText(deform.CountAll()).LikeContains("3"), deform.Val[int64](1)).Else(deform.Val[int64](0))
			if cnt, err := env.Client.SelectCol(c3).From(Users).Count(ctx); err != nil || cnt != 1 {
				t.Errorf("%s CASE WHEN CastText(CountAll()).LikeContains(\"3\") Count() = %d (err=%v), want 1", env.Kind, cnt, err)
			}
		})

		t.Run("count_distinct_join_user_deform_c0_alias", func(t *testing.T) {
			cnt, err := env.Client.Select3(Users.ID, Orders.ID, Users.Name.As("_deform_c0")).
				From(Users).Join(Orders, Orders.UserID.EqCol(Users.ID)).Distinct().Count(ctx)
			if err != nil || cnt != 3 {
				t.Errorf("%s Distinct join with _deform_c0 user alias got cnt=%d err=%v, want 3", env.Kind, cnt, err)
			}
		})

		t.Run("union_order_by_duplicate_col_name_across_joins", func(t *testing.T) {
			q1 := env.Client.Select2(Users.ID, Orders.ID).From(Users).Join(Orders, Orders.UserID.EqCol(Users.ID)).Where(Users.ID.Eq(uIDs[0]))
			q2 := env.Client.Select2(Users.ID, Orders.ID).From(Users).Join(Orders, Orders.UserID.EqCol(Users.ID)).Where(Users.ID.Eq(uIDs[1]))
			rows, err := q1.Union(q2.SelectQuery).OrderBy(Orders.ID.Desc()).All(ctx)
			if err != nil {
				t.Errorf("%s Union().OrderBy(Orders.ID.Desc()) failed: %v", env.Kind, err)
				return
			}
			if len(rows) != 2 || rows[0].V2 < rows[1].V2 {
				t.Errorf("%s Union().OrderBy(Orders.ID.Desc()) wrong order: %+v", env.Kind, rows)
			}
		})

		t.Run("union_order_by_alias_renamed_by_dedupe", func(t *testing.T) {
			q1 := env.Client.Select2(Users.ID, Users.Name.As("id")).From(Users).Where(Users.ID.In(uIDs[0], uIDs[1])).Limit(10)
			q2 := env.Client.Select2(Users.ID, Users.Name.As("id")).From(Users).Where(Users.ID.Eq(uIDs[0]))
			rows, err := q1.Union(q2.SelectQuery).OrderBy(Users.Name.As("id").Asc()).All(ctx)
			if err != nil {
				t.Fatalf("%s Union OrderBy(Users.Name.As(\"id\")) failed: %v", env.Kind, err)
			}
			if len(rows) != 2 || rows[0].V2 != "Amy" || rows[1].V2 != "Zoe" {
				t.Errorf("%s sorted by wrong column (Users.ID instead of Users.Name): %+v", env.Kind, rows)
			}
		})
	})
}

func TestRedTeamDB_R2_RawSQLAndLikeEscapeBypass(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := seedTenantAndUsers(t, env, 1)

		for _, u := range []struct {
			email, name string
		}{
			{"pct@rt.test", "alice%admin"},
			{"und@rt.test", "bob_mod"},
			{"bng@rt.test", "carol!bang"},
			{"fbar@rt.test", "foo_bar"},
			{"fxbar@rt.test", "fooaxbar"},
			{"bs@rt.test", `x\_y`},
			{"bsa@rt.test", `x\ay`},
			{"sq@rt.test", `x'_y`},
		} {
			if _, err := env.Client.Insert(Users).
				Set(Users.TenantID, tid).
				Set(Users.Email, u.email).
				Set(Users.Name, u.name).
				Exec(ctx); err != nil {
				t.Fatalf("insert %s: %v", u.email, err)
			}
		}

		if env.IsMySQL() {
			t.Run("raw_sql_mysql_hash_comment", func(t *testing.T) {
				ids, err := env.Client.SelectCol(Users.ID).From(Users).
					Where(deform.RawCond("name = ? # ignore ?\n AND status = ?", "alice%admin", "active")).
					All(ctx)
				if err != nil || len(ids) != 1 {
					t.Errorf("mysql '#' comment RawCond failed: ids=%v err=%v", ids, err)
				}
			})
		}

		if env.IsPostgres() {
			t.Run("raw_sql_pg_dollar_quote_nested_comment_jsonb", func(t *testing.T) {
				ids, err := env.Client.SelectCol(Users.ID).From(Users).
					Where(deform.RawCond("$tag$? inside$tag$ = ? AND /* /* ? */ ? */ E'it\\'s ?' <> name AND metadata ??| array[?]", "? inside", "role")).
					All(ctx)
				if err != nil || len(ids) == 0 {
					t.Errorf("%s PG dollar/nested-comment/jsonb RawCond failed: ids=%v err=%v", env.Kind, ids, err)
				}
			})
		}

		t.Run("like_contains_and_ilike_contains", func(t *testing.T) {
			if names, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.Name.LikeContains("%admin")).All(ctx); err != nil || len(names) != 1 || names[0] != "alice%admin" {
				t.Errorf("%s LikeContains(\"%%admin\") = %v, err=%v", env.Kind, names, err)
			}
			if names, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.Name.LikeContains("_mod")).All(ctx); err != nil || len(names) != 1 || names[0] != "bob_mod" {
				t.Errorf("%s LikeContains(\"_mod\") = %v, err=%v", env.Kind, names, err)
			}
			if names, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.Name.LikeContains("!bang")).All(ctx); err != nil || len(names) != 1 || names[0] != "carol!bang" {
				t.Errorf("%s LikeContains(\"!bang\") = %v, err=%v", env.Kind, names, err)
			}
			if names, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.Name.ILikeContains("%ADMIN")).All(ctx); err != nil || len(names) != 1 || names[0] != "alice%admin" {
				t.Errorf("%s ILikeContains(\"%%ADMIN\") = %v, err=%v", env.Kind, names, err)
			}
			if names, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.Name.LikeEscaped(`x\\\_y`, `\`)).All(ctx); err != nil || len(names) != 1 || names[0] != `x\_y` {
				t.Errorf("%s LikeEscaped(\"x\\\\\\_y\", \"\\\\\") = %v, err=%v", env.Kind, names, err)
			}
			if names, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.Name.LikeEscaped(`x''_y`, `'`)).All(ctx); err != nil || len(names) != 1 || names[0] != `x'_y` {
				t.Errorf("%s LikeEscaped(\"x''_y\", \"'\") = %v, err=%v", env.Kind, names, err)
			}
		})

		t.Run("ilike_escaped_uppercase_escape_char", func(t *testing.T) {
			names, err := env.Client.SelectCol(Users.Name).From(Users).
				Where(Users.Name.ILikeEscaped("fooA_bar", "A")).
				All(ctx)
			if err != nil {
				t.Fatalf("%s ILikeEscaped error: %v", env.Kind, err)
			}
			if len(names) != 1 || names[0] != "foo_bar" {
				t.Errorf("%s ILikeEscaped(\"fooA_bar\", \"A\") returned %v (want [\"foo_bar\"], must not treat '_' as wildcard when LOWER folds 'A'->'a')", env.Kind, names)
			}
		})
	})
}

func TestRedTeamDB_R2_PgxTxStressAndPreparedLifecycle(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := seedTenantAndUsers(t, env, 2)

		t.Run("pgx_concurrent_txCtx_stress_iter_panic_savepoints", func(t *testing.T) {
			if env.Kind != TargetPostgresPGX {
				return
			}
			cSel := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
				return env.Client.SelectCol(Users.ID).From(Users).Where(Users.TenantID.EqExpr(p.Value())).SelectQuery
			})
			err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
				// 1. Sequential nested savepoint commit + rollback (SQL savepoints are LIFO per connection).
				if err := env.Client.Savepoint(txCtx, func(spCtx context.Context) error {
					_, e := env.Client.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tid)).Count(spCtx)
					return e
				}); err != nil {
					return err
				}
				_ = env.Client.Savepoint(txCtx, func(spCtx context.Context) error {
					return errors.New("intentional sp rollback")
				})

				// 2. Iter early break + panic-and-recover must release txRoot.inUse, and concurrent goroutines fail fast with ErrConcurrentTxAccess.
				pq, err := cSel.Prepare(txCtx)
				if err != nil {
					return err
				}
				defer pq.Close()
				// Panic during Iter must release inUse so subsequent queries succeed.
				func() {
					defer func() { _ = recover() }()
					for _, ie := range pq.Iter(txCtx, tid) {
						if ie != nil {
							return
						}
						panic("iter panic must release txRoot.inUse")
					}
				}()
				if _, _, e := env.Client.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tid)).Limit(1).OneOrNil(txCtx); e != nil {
					return e
				}

				var wg sync.WaitGroup
				var mu sync.Mutex
				var errs []error
				recordErr := func(e error) {
					if e != nil && !errors.Is(e, deform.ErrConcurrentTxAccess) {
						mu.Lock()
						errs = append(errs, e)
						mu.Unlock()
					}
				}
				for gid := range 6 {
					wg.Add(1)
					go func(id int) {
						defer wg.Done()
						_, _, e := env.Client.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tid)).Limit(1).OneOrNil(txCtx)
						recordErr(e)
						_, e = env.Client.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tid)).Exists(txCtx)
						recordErr(e)
						func() {
							defer func() { _ = recover() }()
							for _, ie := range pq.Iter(txCtx, tid) {
								recordErr(ie)
								if id%2 == 0 {
									panic("iter panic must release inUse")
								}
								break
							}
						}()
					}(gid)
				}
				wg.Wait()
				if len(errs) > 0 {
					return errs[0]
				}
				return nil
			})
			if err != nil {
				t.Errorf("%s concurrent tx stress failed: %v", env.Kind, err)
			}
		})

		t.Run("prepared_outside_tx_rollback_no_isolation_bypass", func(t *testing.T) {
			cUpd := deform.MustCompileExec(func(p *deform.Params[string]) deform.ExecQuery {
				return env.Client.Update(Users).SetExpr(Users.Name, p.Value()).Where(Users.Email.Eq("u1@rt.test"))
			})
			pe, err := cUpd.Prepare(ctx)
			if err != nil {
				t.Fatalf("%s Prepare upd: %v", env.Kind, err)
			}
			defer pe.Close()

			_ = env.Client.WithinTx(ctx, func(txCtx context.Context) error {
				if _, err := pe.Exec(txCtx, "SHOULD_ROLLBACK"); err != nil {
					return err
				}
				return errors.New("force rollback")
			})

			gotName, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.Email.Eq("u1@rt.test")).One(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if gotName == "SHOULD_ROLLBACK" {
				t.Errorf("%s prepared-outside-tx bypassed WithinTx isolation and persisted after rollback!", env.Kind)
			}
		})

		t.Run("tx_prepared_reuse_boundaries_and_ErrStmtClosed", func(t *testing.T) {
			cSel := deform.MustCompileSelect(func(p *deform.Params[string]) *deform.SelectQuery[int64] {
				return env.Client.SelectCol(Users.ID).From(Users).Where(Users.Email.EqExpr(p.Value())).SelectQuery
			})
			cUpd := deform.MustCompileExec(func(p *deform.Params[string]) deform.ExecQuery {
				return env.Client.Update(Users).SetExpr(Users.Name, p.Value()).Where(Users.Email.Eq("u1@rt.test"))
			})

			// 1. Inside open tx: calling outside txCtx & inside RequiresNew must return ErrStmtClosed
			var leakedSel *deform.PreparedQuery[string, int64]
			var leakedExec *deform.PreparedExec[string]
			var savedTxCtx context.Context
			err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
				savedTxCtx = txCtx
				var e error
				leakedSel, e = cSel.Prepare(txCtx)
				if e != nil {
					return e
				}
				leakedExec, e = cUpd.Prepare(txCtx)
				if e != nil {
					return e
				}
				// Reused outside txCtx while tx STILL OPEN
				if !env.IsSQLite() { // SQLite MaxOpenConns=1 would block on root pool if opened outside tx; on other 3 targets check directly!
					if _, e := leakedSel.One(ctx, "u1@rt.test"); !errors.Is(e, deform.ErrStmtClosed) {
						t.Errorf("%s tx-prepared query used outside tx while open: err=%v, want ErrStmtClosed", env.Kind, e)
					}
					if _, e := leakedExec.Exec(ctx, "nope"); !errors.Is(e, deform.ErrStmtClosed) {
						t.Errorf("%s tx-prepared exec used outside tx while open: err=%v, want ErrStmtClosed", env.Kind, e)
					}
					// Reused inside DetachTx independent transaction
					_ = env.Client.WithinTx(deform.DetachTx(txCtx), func(tx2Ctx context.Context) error {
						if _, e := leakedSel.One(tx2Ctx, "u1@rt.test"); !errors.Is(e, deform.ErrStmtClosed) {
							t.Errorf("%s tx-prepared query reused in DetachTx: err=%v, want ErrStmtClosed", env.Kind, e)
						}
						return nil
					})
				}
				return errors.New("rollback")
			})
			if err == nil || leakedSel == nil || leakedExec == nil {
				t.Fatalf("expected intentional rollback, got err=%v", err)
			}
			defer leakedSel.Close()
			defer leakedExec.Close()
			// 2. Post-rollback on savedTxCtx
			if _, e := leakedSel.One(savedTxCtx, "u1@rt.test"); !errors.Is(e, deform.ErrStmtClosed) {
				t.Errorf("%s post-rollback PreparedQuery err=%v, want ErrStmtClosed", env.Kind, e)
			}
			if _, e := leakedExec.Exec(savedTxCtx, "nope"); !errors.Is(e, deform.ErrStmtClosed) {
				t.Errorf("%s post-rollback PreparedExec err=%v, want ErrStmtClosed", env.Kind, e)
			}
		})

		if env.Kind == TargetPostgresPGX {
			t.Run("pgx_WrapTx_direct_commit_reuse_returns_ErrStmtClosed", func(t *testing.T) {
				cfg, err := pgxpool.ParseConfig(postgresDSN())
				if err != nil {
					t.Fatal(err)
				}
				pool, err := pgxpool.NewWithConfig(ctx, cfg)
				if err != nil {
					t.Fatal(err)
				}
				defer pool.Close()
				pgxTx, err := pool.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				sess := pgxdeform.WrapTx(pgxTx)
				txClient := deform.NewClient(sess, env.Dialect)
				pq, err := deform.MustCompileSelect(func(p *deform.Params[string]) *deform.SelectQuery[int64] {
					return txClient.SelectCol(Users.ID).From(Users).Where(Users.Email.EqExpr(p.Value())).SelectQuery
				}).Prepare(ctx)
				if err != nil {
					_ = sess.Rollback(ctx)
					t.Fatal(err)
				}
				defer pq.Close()
				if err := sess.Commit(ctx); err != nil {
					t.Fatal(err)
				}
				_, err = pq.One(ctx, "u1@rt.test")
				if !errors.Is(err, deform.ErrStmtClosed) {
					t.Errorf("pgx WrapTx committed session PreparedQuery reuse returned err=%v, want wrapping ErrStmtClosed", err)
				}
			})
		}

		t.Run("savepoint_rollback_guard_on_cancelled_child_ctx", func(t *testing.T) {
			err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
				childCtx, cancel := context.WithCancel(txCtx)
				defer cancel()
				spErr := env.Client.Savepoint(childCtx, func(spCtx context.Context) error {
					cancel() // Cancel child ctx right before returning nil -> v2 dirty-write guard rolls back & releases via bounded cleanup ctx!
					return nil
				})
				if !errors.Is(spErr, context.Canceled) {
					return fmt.Errorf("expected context.Canceled from canceled savepoint, got %v", spErr)
				}
				return nil
			})
			if err != nil {
				t.Errorf("%s outer tx failed after canceled child savepoint rollback: %v", env.Kind, err)
			}
		})
	})
}

func TestRedTeamDB_R2_SQLiteTimeBatchDefaultsCastBool(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := seedTenantAndUsers(t, env, 1)

		t.Run("batch_mixed_SetOpt_nil_BatchSize_Returning_OnConflict", func(t *testing.T) {
			type rowIn struct {
				Email  string
				Status *string
			}
			vip := "vip"
			pro := "pro"
			items := []rowIn{
				{Email: "m1@rt.test", Status: nil},
				{Email: "m2@rt.test", Status: &vip},
				{Email: "m3@rt.test", Status: nil},
				{Email: "m2@rt.test", Status: &pro}, // conflict with row 1 in earlier chunk!
			}
			// Test ToSQLChunks + Returning + OnConflict with BatchSize(2)
			q := env.Client.InsertBatch(Users, items, func(it rowIn, w *deform.RowWriter) {
				w.Set(Users.TenantID, tid)
				w.Set(Users.Email, it.Email)
				w.Set(Users.Name, it.Email)
				w.SetOrDefault(Users.Status, it.Status)
			}).BatchSize(2).
				OnConflict(Users.Email).DoUpdate().SetExcluded(Users.Status).Done()

			chunks, err := q.ToSQLChunks()
			if err != nil || len(chunks) < 2 {
				t.Fatalf("%s ToSQLChunks got len=%d err=%v", env.Kind, len(chunks), err)
			}
			if _, _, err := q.ToSQL(); err == nil {
				t.Errorf("%s multi-chunk BatchInsert.ToSQL() returned err=nil, want chunk error", env.Kind)
			}
			if env.Dialect.SupportsReturning() {
				ret := q.ReturningCol(Users.ID)
				retChunks, err := ret.ToSQLChunks()
				if err != nil || len(retChunks) != len(chunks) {
					t.Errorf("%s Returning.ToSQLChunks() mismatch: len=%d vs %d err=%v", env.Kind, len(retChunks), len(chunks), err)
				}
				ids, err := ret.All(ctx)
				if err != nil || len(ids) != 4 {
					t.Errorf("%s BatchSize+SetOpt(nil)+OnConflict+Returning.All() got ids=%v err=%v", env.Kind, ids, err)
				}
			} else {
				if _, err := q.Exec(ctx); err != nil {
					t.Errorf("%s BatchSize+SetOpt(nil)+OnConflict.Exec() failed: %v", env.Kind, err)
				}
			}
			st1, err := env.Client.SelectCol(Users.Status).From(Users).Where(Users.Email.Eq("m1@rt.test")).One(ctx)
			if err != nil || st1 != "active" {
				t.Errorf("%s m1 status=%q err=%v, want default \"active\"", env.Kind, st1, err)
			}
			st2, err := env.Client.SelectCol(Users.Status).From(Users).Where(Users.Email.Eq("m2@rt.test")).One(ctx)
			if err != nil || st2 != "pro" {
				t.Errorf("%s m2 upserted status=%q err=%v, want \"pro\"", env.Kind, st2, err)
			}
		})

		t.Run("sqlite_non_utc_time_and_nulltime_roundtrip", func(t *testing.T) {
			loc := time.FixedZone("UTC+8", 8*3600)
			targetTime := time.Date(2026, 5, 6, 14, 30, 45, 123456000, loc)
			var nilTimePtr *time.Time
			_, err := env.Client.Insert(Users).
				Set(Users.TenantID, tid).
				Set(Users.Email, "tz@rt.test").
				Set(Users.Name, "TZ").
				Set(Users.CreatedAt, targetTime).
				SetOpt(Users.UpdatedAt, nilTimePtr).
				SetOpt(Users.DeletedAt, &targetTime).
				Exec(ctx)
			if err != nil {
				t.Fatalf("%s insert time failed: %v", env.Kind, err)
			}
			type timePair struct {
				Created time.Time
				Updated *time.Time
				Deleted *time.Time
			}
			// CompileSelect dynamic time param via ArgNormalizer
			cSel := deform.MustCompileSelect(func(p *deform.Params[time.Time]) *deform.SelectQuery[timePair] {
				return env.Client.Select(func(r *deform.Row) timePair {
					return timePair{r.Get(Users.CreatedAt), r.GetPtr(Users.UpdatedAt), r.GetPtr(Users.DeletedAt)}
				}).
					From(Users).
					Where(Users.Email.Eq("tz@rt.test")).
					Where(Users.CreatedAt.EqExpr(p.Value()))
			})
			res, found, err := cSel.OneOrNil(ctx, targetTime.In(time.FixedZone("UTC-5", -5*3600)))
			if err != nil || !found {
				t.Errorf("%s CompiledSelect time comparison across zones failed: found=%v err=%v", env.Kind, found, err)
			}
			if res.Updated != nil || res.Deleted == nil {
				t.Errorf("%s nil/non-nil *time.Time roundtrip unexpected: %+v", env.Kind, res)
			}
			// Check sqlite.WithPreserveTimeArg() signature option exists
			_ = sqlite.WithPreserveTimeArg()
		})

		t.Run("exists_oneornil_forupdateskiplocked_castbool", func(t *testing.T) {
			ok, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.Email.Eq("u1@rt.test")).Exists(ctx)
			if err != nil || !ok {
				t.Errorf("%s Exists true got ok=%v err=%v", env.Kind, ok, err)
			}
			ok2, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.Email.Eq("missing@rt.test")).Exists(ctx)
			if err != nil || ok2 {
				t.Errorf("%s Exists false got ok=%v err=%v", env.Kind, ok2, err)
			}
			v, found, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.Email.Eq("missing@rt.test")).OneOrNil(ctx)
			if err != nil || found || v != "" {
				t.Errorf("%s OneOrNil missing got v=%q found=%v err=%v", env.Kind, v, found, err)
			}
			if env.SupportsRowLocks {
				err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
					if _, _, e := env.Client.SelectCol(Users.ID).From(Users).ForUpdateSkipLocked().OneOrNil(txCtx); e != nil {
						return e
					}
					if _, _, e := env.Client.SelectCol(Users.ID).From(Users).ForUpdateNoWait().OneOrNil(txCtx); e != nil {
						return e
					}
					return nil
				})
				if err != nil {
					t.Errorf("%s ForUpdateSkipLocked/NoWait failed: %v", env.Kind, err)
				}
			}
			// CastBool on boolean column & integer expressions
			if b, err := env.Client.SelectCol(deform.CastBool(Tenants.Active)).From(Tenants).Where(Tenants.ID.Eq(tid)).One(ctx); err != nil || !b {
				t.Errorf("%s CastBool(Tenants.Active) = %v err=%v", env.Kind, b, err)
			}
			// Round 2 finding: CastBool(Val(1)) and CastBool(Col[int64]) fail on PostgreSQL (OID 16 encode error / 42846 cannot cast bigint to boolean).
			if b, err := env.Client.SelectCol(deform.CastBool(deform.Val(int32(1)))).From(Tenants).Where(Tenants.ID.Eq(tid)).One(ctx); err != nil || !b {
				t.Errorf("%s CastBool(Val(int32(1))) = %v err=%v", env.Kind, b, err)
			}
			if b, err := env.Client.SelectCol(deform.CastBool(Users.Balance)).From(Users).Where(Users.Email.Eq("u1@rt.test")).One(ctx); err != nil || !b {
				t.Errorf("%s CastBool(Users.Balance Col[int64]) = %v err=%v", env.Kind, b, err)
			}
		})
	})
}

func TestRedTeamDB_R3_EdgeProbes(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := seedTenantAndUsers(t, env, 2)

		t.Run("DiscardAfter_CTE_Join_Where_Count_and_Exists", func(t *testing.T) {
			uID, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.Email.Eq("u1@rt.test")).One(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := env.Client.Insert(Orders).
				Set(Orders.TenantID, tid).
				Set(Orders.UserID, uID).
				Set(Orders.OrderNo, "R3-1").
				Set(Orders.Total, 250).
				Exec(ctx); err != nil {
				t.Fatal(err)
			}
			cb := deform.NewCTE("u_cte")
			cID := cb.Col(Users.ID)
			cte := cb.From(Users).Where(Users.Status.Eq("active"))
			q := env.Client.With(cte).
				SelectCol(deform.When(deform.CountAll().IsDistinctFrom(0), deform.Val[int64](42)).Else(deform.Val[int64](99))).
				From(cte).
				LeftJoin(Orders, deform.And(Orders.UserID.EqCol(cID), Orders.Total.Gt(10))).
				Where(cID.Gte(uID))
			cnt, err := q.Count(ctx)
			if err != nil || cnt != 1 {
				t.Errorf("%s CTE+Join+Where Count() = %d err=%v, want 1", env.Kind, cnt, err)
			}
			ok, err := q.Exists(ctx)
			if err != nil || !ok {
				t.Errorf("%s CTE+Join+Where Exists() = %v err=%v, want true", env.Kind, ok, err)
			}
		})

		t.Run("ILikeEscaped_cased_escape_plus_exclamation_literal", func(t *testing.T) {
			if _, err := env.Client.Insert(Users).
				Set(Users.TenantID, tid).
				Set(Users.Email, "excl@rt.test").
				Set(Users.Name, "X!Y%Z_W").
				Exec(ctx); err != nil {
				t.Fatal(err)
			}
			if _, err := env.Client.Insert(Users).
				Set(Users.TenantID, tid).
				Set(Users.Email, "exclbad@rt.test").
				Set(Users.Name, "X!YQQQ_W").
				Exec(ctx); err != nil {
				t.Fatal(err)
			}
			names, err := env.Client.SelectCol(Users.Name).From(Users).
				Where(Users.Name.ILikeEscaped("x!yA%zA_w", "A")).
				All(ctx)
			if err != nil || len(names) != 1 || names[0] != "X!Y%Z_W" {
				t.Errorf("%s ILikeEscaped(\"x!yA%%zA_w\", \"A\") = %v err=%v, want [\"X!Y%%Z_W\"]", env.Kind, names, err)
			}
		})

		t.Run("CastBool_strings_floats_and_null_roundtrip", func(t *testing.T) {
			if b, err := env.Client.SelectCol(deform.CastBool(deform.Val("true"))).From(Tenants).Where(Tenants.ID.Eq(tid)).One(ctx); err != nil || !b {
				t.Errorf("%s CastBool(\"true\") = %v err=%v", env.Kind, b, err)
			}
			if b, err := env.Client.SelectCol(deform.CastBool(deform.Val("0"))).From(Tenants).Where(Tenants.ID.Eq(tid)).One(ctx); err != nil || b {
				t.Errorf("%s CastBool(\"0\") = %v err=%v", env.Kind, b, err)
			}
			if b, err := env.Client.SelectCol(deform.CastBool(deform.Val(0.0))).From(Tenants).Where(Tenants.ID.Eq(tid)).One(ctx); err != nil || b {
				t.Errorf("%s CastBool(0.0) = %v err=%v", env.Kind, b, err)
			}
			if b, err := env.Client.SelectCol(deform.CastBool(deform.Val(2.5))).From(Tenants).Where(Tenants.ID.Eq(tid)).One(ctx); err != nil || !b {
				t.Errorf("%s CastBool(2.5) = %v err=%v", env.Kind, b, err)
			}
			// Nullable NULL -> nil *bool (no panic or coercion error)
			bp, err := env.Client.Select(func(r *deform.Row) *bool { return r.GetPtr(deform.CastBool(Users.Score)) }).
				From(Users).Where(Users.Email.Eq("u1@rt.test")).One(ctx)
			if err != nil || bp != nil {
				t.Errorf("%s CastBool(NULL float) = %v err=%v, want nil", env.Kind, bp, err)
			}
		})

		if env.Kind == TargetPostgresPGX {
			t.Run("pgx_WrapTx_direct_rollback_reuse_returns_ErrStmtClosed", func(t *testing.T) {
				cfg, err := pgxpool.ParseConfig(postgresDSN())
				if err != nil {
					t.Fatal(err)
				}
				pool, err := pgxpool.NewWithConfig(ctx, cfg)
				if err != nil {
					t.Fatal(err)
				}
				defer pool.Close()
				pgxTx, err := pool.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				sess := pgxdeform.WrapTx(pgxTx)
				txClient := deform.NewClient(sess, env.Dialect)
				pq, err := deform.MustCompileSelect(func(p *deform.Params[string]) *deform.SelectQuery[int64] {
					return txClient.SelectCol(Users.ID).From(Users).Where(Users.Email.EqExpr(p.Value())).SelectQuery
				}).Prepare(ctx)
				if err != nil {
					_ = sess.Rollback(ctx)
					t.Fatal(err)
				}
				defer pq.Close()
				if err := sess.Rollback(ctx); err != nil {
					t.Fatal(err)
				}
				if _, err = pq.One(ctx, "u1@rt.test"); !errors.Is(err, deform.ErrStmtClosed) {
					t.Errorf("pgx WrapTx rolled-back session PreparedQuery reuse returned err=%v, want wrapping ErrStmtClosed", err)
				}
			})
		}
	})
}

// --- Round 4 Live Adversarial Post-Refactor Verification & Bypass Suite ---

func TestRedTeamDB_R4_PostRefactorAdversarial(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := seedTenantAndUsers(t, env, 3)

		t.Run("I03_deep_json_path_over_8_segments_live", func(t *testing.T) {
			deepJSON := `{"a":{"b":{"c":{"d":{"e":{"f":{"g":{"h":{"i":{"j":"deep_ok"},"null":{"j":77}}}}}}}}}}`
			env.ExecRaw(t,
				fmt.Sprintf(`INSERT INTO users (tenant_id, email, name, metadata) VALUES (%s, %s, %s, %s)`,
					ph(env, 1), ph(env, 2), ph(env, 3), ph(env, 4)),
				tid, "deepjson@rt.test", "DeepJSON", deepJSON,
			)
			gotStr, err := env.Client.SelectCol(Users.Metadata.PathText("$.a.b.c.d.e.f.g.h.i.j")).
				From(Users).Where(Users.Email.Eq("deepjson@rt.test")).One(ctx)
			if err != nil || gotStr != "deep_ok" {
				t.Errorf("%s deep >8-seg PathText got %q err=%v", env.Kind, gotStr, err)
			}
			gotInt, err := env.Client.SelectCol(Users.Metadata.PathInt("$.a.b.c.d.e.f.g.h.null.j")).
				From(Users).Where(Users.Email.Eq("deepjson@rt.test")).One(ctx)
			if err != nil || gotInt != 77 {
				t.Errorf("%s deep >8-seg PathInt with null segment got %d err=%v", env.Kind, gotInt, err)
			}
		})

		t.Run("I04_rawHasAggregate_false_positive_Count_live", func(t *testing.T) {
			// I03 inserted 1 extra user row (deepjson@rt.test) on top of the 3 seeded users = 4 rows.
			const wantUsers = 4
			if env.IsPostgres() {
				q1 := env.Client.SelectCol(deform.Raw[string]("$$COUNT(*)$$")).From(Users)
				if cnt, err := q1.Count(ctx); err != nil || cnt != wantUsers {
					t.Errorf("%s $$COUNT(*)$$ Count() = %d err=%v, want %d", env.Kind, cnt, err, wantUsers)
				}
				q2 := env.Client.SelectCol(deform.Raw[int64]("COUNT(*) FILTER (WHERE id > 0) OVER ()")).From(Users)
				if cnt, err := q2.Count(ctx); err != nil || cnt != wantUsers {
					t.Errorf("%s FILTER(...) OVER () Count() = %d err=%v, want %d", env.Kind, cnt, err, wantUsers)
				}
			}
			if env.IsMySQL() {
				q := env.Client.SelectCol(deform.Raw[int64]("id # COUNT(*)\n")).From(Users)
				if cnt, err := q.Count(ctx); err != nil || cnt != wantUsers {
					t.Errorf("%s # COUNT(*) comment Count() = %d err=%v, want %d", env.Kind, cnt, err, wantUsers)
				}
			}
		})

		t.Run("I05_I06_appendSimple_and_RecursiveCTE_nul_reject", func(t *testing.T) {
			u1, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.Email.Eq("u1@rt.test")).One(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if env.IsPostgres() {
				// PG `???` -> literal `?` jsonb operator followed immediately by `$1`, plus `$2`
				ids, err := env.Client.SelectCol(Users.ID).From(Users).
					Where(deform.RawCond("metadata ??? AND id = ?", "role", u1)).All(ctx)
				if err != nil || len(ids) != 1 || ids[0] != u1 {
					t.Errorf("%s RawCond ??? jsonb ? + param failed: ids=%v err=%v", env.Kind, ids, err)
				}
			}
			rcbBad := deform.NewRecursiveCTE("evil\x00cte")
			if sqlStr, _, err := env.Client.SelectCol(Users.ID).From(rcbBad).ToSQL(); err == nil {
				t.Errorf("%s NewRecursiveCTE with NUL byte compiled without error: %q", env.Kind, sqlStr)
			}
		})

		t.Run("I07_Union_OrderBy_computed_expr_and_When_IsNull_live", func(t *testing.T) {
			q1 := env.Client.Select2(Users.ID, Users.Balance.Add(10)).From(Users).Where(Users.Email.Eq("u1@rt.test"))
			q2 := env.Client.Select2(Users.ID, Users.Balance.Add(10)).From(Users).Where(Users.Email.Eq("u2@rt.test"))
			rows, err := q1.Union(q2.SelectQuery).OrderBy(Users.Balance.Add(10).Desc()).All(ctx)
			if err != nil || len(rows) != 2 || rows[0].V2 < rows[1].V2 {
				t.Errorf("%s Union OrderBy(Balance.Add(10).Desc()) got %+v err=%v", env.Kind, rows, err)
			}

			// When(ManagerID.IsNull()) inside Union OrderBy must not leak "users"."manager_id" into ORDER BY!
			w1 := deform.When(Users.ManagerID.IsNull(), deform.CastInt(deform.Val[int64](10))).Else(deform.CastInt(deform.Val[int64](1)))
			w2 := deform.When(Users.ManagerID.IsNull(), deform.CastInt(deform.Val[int64](10))).Else(deform.CastInt(deform.Val[int64](1)))
			wRows, err := env.Client.SelectCol(w1).From(Users).
				Union(env.Client.SelectCol(w2).From(Users)).
				OrderBy(w2.Asc()).All(ctx)
			if err != nil || len(wRows) != 2 || wRows[0] != 1 || wRows[1] != 10 {
				t.Errorf("%s Union OrderBy(When(IsNull)) got %v err=%v", env.Kind, wRows, err)
			}
		})

		t.Run("I10_ILikeEscaped_lowercase_a_and_unicode_live", func(t *testing.T) {
			for _, u := range []struct{ email, name string }{
				{"low1@rt.test", "foo_bar"},
				{"low2@rt.test", "fooaxbar"},
				{"low3@rt.test", "a_match"},
				{"low4@rt.test", "b_match"},
				{"uni1@rt.test", "barİ_baz"},
				{"uni2@rt.test", "barı_baz"},
				{"uni3@rt.test", "bar_baz"},
			} {
				if _, err := env.Client.Insert(Users).
					Set(Users.TenantID, tid).
					Set(Users.Email, u.email).
					Set(Users.Name, u.name).
					Exec(ctx); err != nil {
					t.Fatal(err)
				}
			}

			// Lowercase 'a' escape char: "FOOa_baar" ('aa' = escaped literal 'a') must match ONLY "foo_bar", NOT "fooaxbar"
			got, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.Name.ILikeEscaped("FOOa_baar", "a")).All(ctx)
			if err != nil || len(got) != 1 || got[0] != "foo_bar" {
				t.Errorf("%s ILikeEscaped(\"FOOa_baar\", \"a\") = %v err=%v, want [\"foo_bar\"]", env.Kind, got, err)
			}
			// "FOOA_baar" with lowercase 'a' escape: 'A' is NOT an escape char, so '_' stays wildcard -> matches "fooaxbar"!
			gotWild, err := env.Client.SelectCol(Users.Name).From(Users).
				Where(Users.Name.ILikeEscaped("FOOA_baar", "a")).
				OrderBy(Users.Name.Asc()).All(ctx)
			if err != nil || len(gotWild) != 1 || gotWild[0] != "fooaxbar" {
				t.Errorf("%s ILikeEscaped(\"FOOA_baar\", \"a\") = %v err=%v, want [\"fooaxbar\"]", env.Kind, gotWild, err)
			}
			// Escaped escape char followed by wildcard: "aa%" with "a" -> matches literal "a" followed by %
			gotAA, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.Name.ILikeEscaped("aa%", "a")).All(ctx)
			if err != nil || len(gotAA) != 1 || gotAA[0] != "a_match" {
				t.Errorf("%s ILikeEscaped(\"aa%%\", \"a\") = %v err=%v, want [\"a_match\"]", env.Kind, gotAA, err)
			}
			// Unicode dotless 'ı' escape on "BARı_BAZ" -> matches ONLY "bar_baz"
			gotDotless, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.Name.ILikeEscaped("BARı_BAZ", "ı")).All(ctx)
			if err != nil || len(gotDotless) != 1 || gotDotless[0] != "bar_baz" {
				t.Errorf("%s ILikeEscaped(\"BARı_BAZ\", \"ı\") = %v err=%v, want [\"bar_baz\"]", env.Kind, gotDotless, err)
			}
		})

		t.Run("I11_CastBool_custom_types_and_wrappers_live", func(t *testing.T) {
			type customBool bool
			type customInt int64
			type customFloat float64
			type customStr string
			whereOne := Tenants.ID.Eq(tid)
			if b, err := env.Client.SelectCol(deform.CastBool(deform.Val(customBool(true)))).From(Tenants).Where(whereOne).One(ctx); err != nil || !b {
				t.Errorf("%s CastBool(customBool(true)) = %v err=%v", env.Kind, b, err)
			}
			if b, err := env.Client.SelectCol(deform.CastBool(deform.Val(customInt(7)))).From(Tenants).Where(whereOne).One(ctx); err != nil || !b {
				t.Errorf("%s CastBool(customInt(7)) = %v err=%v", env.Kind, b, err)
			}
			if b, err := env.Client.SelectCol(deform.CastBool(deform.Val(customFloat(0.0)))).From(Tenants).Where(whereOne).One(ctx); err != nil || b {
				t.Errorf("%s CastBool(customFloat(0.0)) = %v err=%v", env.Kind, b, err)
			}
			if b, err := env.Client.SelectCol(deform.CastBool(deform.Val(customStr("yes")))).From(Tenants).Where(whereOne).One(ctx); err != nil || !b {
				t.Errorf("%s CastBool(customStr(\"yes\")) = %v err=%v", env.Kind, b, err)
			}
			if b, err := env.Client.SelectCol(deform.CastBool(deform.Val(sql.Null[customStr]{V: "on", Valid: true}))).From(Tenants).Where(whereOne).One(ctx); err != nil || !b {
				t.Errorf("%s CastBool(sql.Null[customStr](\"on\")) = %v err=%v", env.Kind, b, err)
			}
			bp, err := env.Client.Select(func(r *deform.Row) *bool {
				return r.GetPtr(deform.CastBool(deform.Val(sql.Null[customInt]{Valid: false})))
			}).From(Tenants).Where(whereOne).One(ctx)
			if err != nil || bp != nil {
				t.Errorf("%s CastBool(NULL sql.Null[customInt]) = %v err=%v", env.Kind, bp, err)
			}
		})

		t.Run("I12_SubBuilder_NullCol_CTE_and_Lateral_live", func(t *testing.T) {
			cb := deform.NewCTE("u_null_cte")
			cEmail := cb.Col(Users.Email)
			cMgr := cb.NullCol(Users.ManagerID)
			cTag := cb.NullColAs(Users.Bio, "bio_col")
			cte := cb.From(Users).Where(Users.TenantID.Eq(tid))
			type cteRow struct {
				Email string
				Mgr   *int64
				Bio   *string
			}
			rows, err := env.Client.With(cte).Select(func(r *deform.Row) cteRow {
				return cteRow{r.Get(cEmail), r.GetPtr(cMgr), r.GetPtr(cTag)}
			}).From(cte).Where(cMgr.IsNull(), cEmail.Eq("u1@rt.test")).All(ctx)
			if err != nil || len(rows) != 1 || rows[0].Email != "u1@rt.test" || rows[0].Mgr != nil || rows[0].Bio != nil {
				t.Errorf("%s CTE NullCol/NullColAs null row got %+v err=%v", env.Kind, rows, err)
			}
			rowsNonNull, err := env.Client.With(cte).Select(func(r *deform.Row) cteRow {
				return cteRow{r.Get(cEmail), r.GetPtr(cMgr), r.GetPtr(cTag)}
			}).From(cte).Where(cMgr.IsNotNull(), cEmail.Eq("u2@rt.test")).All(ctx)
			if err != nil || len(rowsNonNull) != 1 || rowsNonNull[0].Mgr == nil || *rowsNonNull[0].Mgr != 1 {
				t.Errorf("%s CTE NullCol/NullColAs non-null row got %+v err=%v", env.Kind, rowsNonNull, err)
			}

			if env.SupportsLateral {
				lb := deform.NewLateral("lat_ord")
				lTot := lb.NullColAs(Orders.Total, "ord_total")
				lat := lb.From(Orders).Where(Orders.UserID.EqCol(Users.ID)).Limit(1)
				latRows, err := env.Client.Select(func(r *deform.Row) *int64 {
					return r.GetPtr(lTot)
				}).From(Users).LeftJoinLateral(lat, deform.True()).Where(Users.Email.Eq("u1@rt.test")).All(ctx)
				if err != nil || len(latRows) != 1 || latRows[0] != nil {
					t.Errorf("%s LeftJoinLateral NullColAs got %v err=%v", env.Kind, latRows, err)
				}
			}
		})

		t.Run("I14_I15_pgx_PrepareContext_cleanup_and_hookedTxSession_WithExecutor", func(t *testing.T) {
			if env.Kind == TargetPostgresPGX {
				cPool1 := openIsolatedPool(t, env, 1)
				badSel := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
					badTbl := deform.NewTable(struct {
						deform.Meta `table:"nonexistent_r4_table"`
						ID          deform.Col[int64] `db:"id,pk"`
					}{})
					return cPool1.SelectCol(badTbl.ID).From(badTbl).Where(badTbl.ID.EqExpr(p.Value())).SelectQuery
				})
				if _, err := badSel.Prepare(ctx); err == nil {
					t.Errorf("expected error preparing against nonexistent table")
				}
				cancelCtx, cancel := context.WithCancel(ctx)
				cancel()
				goodSel := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
					return cPool1.SelectCol(Users.ID).From(Users).Where(Users.ID.EqExpr(p.Value())).SelectQuery
				})
				if _, err := goodSel.Prepare(cancelCtx); err == nil {
					t.Errorf("expected error preparing with cancelled ctx")
				}
				// Verify MaxConns=1 pool is NOT exhausted after failed/cancelled PrepareContext!
				probeCtx, probeCancel := context.WithTimeout(ctx, 2*time.Second)
				defer probeCancel()
				if cnt, err := cPool1.SelectCol(deform.CountAll()).From(Users).One(probeCtx); err != nil || cnt == 0 {
					t.Errorf("pgx MaxConns=1 pool stuck/exhausted after Prepare failure: cnt=%d err=%v", cnt, err)
				}
			}

			for _, commit := range []bool{true, false} {
				sess, _, err := env.Client.BeginTx(ctx)
				if err != nil {
					t.Fatal(err)
				}
				txClient := env.Client.WithExecutor(sess)
				pq, err := deform.MustCompileSelect(func(p *deform.Params[string]) *deform.SelectQuery[int64] {
					return txClient.SelectCol(Users.ID).From(Users).Where(Users.Email.EqExpr(p.Value())).SelectQuery
				}).Prepare(ctx)
				if err != nil {
					_ = sess.Rollback(ctx)
					t.Fatalf("%s Prepare on WithExecutor(BeginTx) failed: %v", env.Kind, err)
				}
				if commit {
					if err := sess.Commit(ctx); err != nil {
						_ = pq.Close()
						t.Fatal(err)
					}
				} else {
					if err := sess.Rollback(ctx); err != nil {
						_ = pq.Close()
						t.Fatal(err)
					}
				}
				_, err = pq.One(ctx, "u1@rt.test")
				_ = pq.Close()
				if !errors.Is(err, deform.ErrStmtClosed) {
					t.Errorf("%s WithExecutor(hookedTxSession) commit=%v reuse err=%v, want ErrStmtClosed", env.Kind, commit, err)
				}
			}
		})
	})
}
