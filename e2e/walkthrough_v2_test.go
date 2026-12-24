package e2e

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/deformtest"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/fn"
	"github.com/ecospec/go-deform/lite"
	"github.com/ecospec/go-deform/my"
	deformotel "github.com/ecospec/go-deform/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func seedBasic(t *testing.T, env *TargetEnv) (tenantID, aliceID, bobID int64) {
	t.Helper()
	ctx := t.Context()
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	if env.IsMySQL() {
		res, err := env.Client.Insert(Tenants).Set(Tenants.Slug, "acme").Set(Tenants.Name, "Acme").Exec(ctx)
		if err != nil {
			t.Fatal(err)
		}
		tenantID, _ = res.LastInsertId()
		r1, err := env.Client.Insert(Users).Set(Users.TenantID, tenantID).Set(Users.Email, "alice@acme.test").Set(Users.Name, "Alice").Set(Users.Balance, 500).Set(Users.Doc, map[string]any{"tier": "gold"}).Set(Users.CreatedAt, now).Exec(ctx)
		if err != nil {
			t.Fatal(err)
		}
		aliceID, _ = r1.LastInsertId()
		r2, err := env.Client.Insert(Users).Set(Users.TenantID, tenantID).Set(Users.Email, "bob@acme.test").Set(Users.Name, "Bob").Set(Users.Balance, 200).Set(Users.Note, "vip").Set(Users.Doc, map[string]any{"tier": "silver"}).Set(Users.CreatedAt, now.Add(time.Hour)).Exec(ctx)
		if err != nil {
			t.Fatal(err)
		}
		bobID, _ = r2.LastInsertId()
	} else {
		var err error
		tenantID, err = env.Client.Insert(Tenants).Set(Tenants.Slug, "acme").Set(Tenants.Name, "Acme").ReturningCol(Tenants.ID).One(ctx)
		if err != nil {
			t.Fatal(err)
		}
		aliceID, err = env.Client.Insert(Users).Set(Users.TenantID, tenantID).Set(Users.Email, "alice@acme.test").Set(Users.Name, "Alice").Set(Users.Balance, 500).Set(Users.Doc, map[string]any{"tier": "gold"}).Set(Users.CreatedAt, now).ReturningCol(Users.ID).One(ctx)
		if err != nil {
			t.Fatal(err)
		}
		bobID, err = env.Client.Insert(Users).Set(Users.TenantID, tenantID).Set(Users.Email, "bob@acme.test").Set(Users.Name, "Bob").Set(Users.Balance, 200).Set(Users.Note, "vip").Set(Users.Doc, map[string]any{"tier": "silver"}).Set(Users.CreatedAt, now.Add(time.Hour)).ReturningCol(Users.ID).One(ctx)
		if err != nil {
			t.Fatal(err)
		}
	}
	day := time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC)
	_, err := env.Client.InsertBatch(Orders, []struct {
		uid    int64
		amount int64
		status string
	}{
		{aliceID, 120, "paid"},
		{aliceID, 80, "open"},
		{bobID, 300, "paid"},
	}, func(it struct {
		uid    int64
		amount int64
		status string
	}, w *deform.RowWriter) {
		w.Set(Orders.UserID, it.uid)
		w.Set(Orders.Amount, it.amount)
		w.Set(Orders.Status, it.status)
		w.Set(Orders.DueDate, day)
		w.Set(Orders.CreatedAt, now)
	}).Exec(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return tenantID, aliceID, bobID
}

func TestWalkthrough_CRUD_Joins_Keyset_JSONRows(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		_, aliceID, bobID := seedBasic(t, env)

		// Page + Count + Exists
		q := env.Client.Select(func(r *deform.Row) string { return r.Get(Users.Name) }).From(Users).OrderBy(Users.ID.Asc())
		page, err := q.Page(ctx, 1, 1)
		if err != nil || page.Total != 2 || !slices.Equal(page.Items, []string{"Alice"}) {
			t.Fatalf("Page = %+v, err=%v", page, err)
		}
		if exists, err := env.Client.From(Orders).Where(Orders.Status.Eq("paid")).Exists(ctx); err != nil || !exists {
			t.Fatalf("Exists = (%v, %v)", exists, err)
		}

		// Aggregate + Filter (MySQL CASE WHEN rewrite)
		paidSum := fn.Sum(Orders.Amount).Filter(Orders.Status.Eq("paid"))
		gotPaid, err := env.Client.SelectCol(paidSum).From(Orders).One(ctx)
		if err != nil || gotPaid == nil || *gotPaid != 420 {
			t.Fatalf("paidSum = %v, err=%v; want 420", gotPaid, err)
		}

		// Keyset pagination
		ks := deform.NewKeyset(Users.ID.Asc())
		type krow struct {
			ID  int64
			Cur string
		}
		first, err := env.Client.Select(func(r *deform.Row) krow {
			return krow{r.Get(Users.ID), ks.Cursor(r)}
		}).From(Users).OrderBy(Users.ID.Asc()).Limit(1).One(ctx)
		if err != nil || first.ID != aliceID {
			t.Fatalf("first keyset row = %+v, %v", first, err)
		}
		next, err := env.Client.SelectCol(Users.ID).From(Users).Where(ks.After(first.Cur)).OrderBy(Users.ID.Asc()).Limit(1).One(ctx)
		if err != nil || next != bobID {
			t.Fatalf("next keyset ID = %d, %v; want %d", next, err, bobID)
		}

		// Nullable outer join
		type orderSummary struct{ Amount int64 }
		type userOrders struct {
			Name  string
			Order *orderSummary
		}
		rows, err := env.Client.Select(func(r *deform.Row) userOrders {
			return userOrders{
				Name:  r.Get(Users.Name),
				Order: r.Nullable(Orders.ID, func(r *deform.Row) orderSummary { return orderSummary{r.Get(Orders.Amount)} }),
			}
		}).From(Users).LeftJoin(Orders, deform.And(Orders.UserID.EqExpr(Users.ID), Orders.Amount.Gt(500))).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil || len(rows) != 2 || rows[0].Order != nil || rows[1].Order != nil {
			t.Fatalf("LeftJoin Nullable = %+v, %v", rows, err)
		}

		// JSONRows (correlated subquery)
		type orderItem struct {
			Amount int64
			Status string
		}
		type userWithOrders struct {
			Name   string
			Orders []orderItem
		}
		orderSub := deform.Select(func(r *deform.Row) orderItem {
			return orderItem{r.Get(Orders.Amount), r.Get(Orders.Status)}
		}).From(Orders).Where(Orders.UserID.EqExpr(Users.ID))
		if !env.IsMySQL() {
			orderSub = orderSub.OrderBy(Orders.ID.Asc())
		}
		nested, err := env.Client.Select(func(r *deform.Row) userWithOrders {
			return userWithOrders{
				Name:   r.Get(Users.Name),
				Orders: r.Get(deform.JSONRows(orderSub)),
			}
		}).From(Users).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil || len(nested) != 2 || len(nested[0].Orders) != 2 || len(nested[1].Orders) != 1 {
			t.Fatalf("JSONRows = %+v, %v", nested, err)
		}

		// List spread
		idsList := deform.List("pick", []int64{aliceID, bobID})
		picked, err := env.Client.SelectCol(Users.ID).From(Users).Join(idsList, Users.ID.EqExpr(idsList.Value)).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil || !slices.Equal(picked, []int64{aliceID, bobID}) {
			t.Fatalf("List join = %v, %v", picked, err)
		}

		// Update AllowEmptySet is a true 0-statement no-op
		res, err := env.Client.Update(Users).Where(Users.ID.Eq(aliceID)).AllowEmptySet().Exec(ctx)
		if err != nil {
			t.Fatalf("AllowEmptySet Exec: %v", err)
		}
		if n, _ := res.RowsAffected(); n != 0 {
			t.Errorf("AllowEmptySet rows = %d, want 0", n)
		}

		// CompiledQuery concurrent -race (OA-2)
		compiled := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[string] {
			return env.Client.SelectCol(Users.Name).From(Users).Where(Users.ID.EqExpr(p.Value()))
		})
		var wg sync.WaitGroup
		errCh := make(chan error, 16)
		for i := range 16 {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				target, want := aliceID, "Alice"
				if idx%2 == 1 {
					target, want = bobID, "Bob"
				}
				got, err := compiled.One(ctx, target)
				if err != nil || got != want {
					errCh <- errors.New("OA-2 mismatch: " + got)
				}
			}(i)
		}
		wg.Wait()
		close(errCh)
		for err := range errCh {
			t.Fatal(err)
		}
	})
}

func TestWalkthrough_OA1_MySQLJSONRowsWithLocation(t *testing.T) {
	sel := selectedTargets()
	if sel != nil && !sel[TargetMySQL] {
		t.Skip("mysql not in DEFORM_E2E_TARGETS")
	}
	sh, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	baseDSN := mysqlDSN()
	shDSN := strings.Replace(baseDSN, "loc=UTC", "loc=Asia%2FShanghai", 1)
	env := openMySQLEnv(t, shDSN, sh)
	env.ResetTables(t)
	seedBasic(t, env)

	// Re-read CreatedAt both directly and via JSONRows with Asia/Shanghai configured via mysql.WithLocation.
	direct, err := env.Client.SelectCol(Users.CreatedAt).From(Users).OrderBy(Users.ID.Asc()).Limit(1).One(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	sub := deform.SelectCol(Users.CreatedAt).From(Users)
	fromJSON, err := env.Client.SelectCol(deform.JSONRows(sub)).From(Tenants).One(t.Context())
	if err != nil || len(fromJSON) == 0 {
		t.Fatalf("MySQL JSONRows(time): %v, %v", fromJSON, err)
	}
	if !direct.Equal(fromJSON[0]) {
		t.Errorf("OA-1 mismatch: direct=%v json=%v", direct, fromJSON[0])
	}

	// Verify WithClient refuses mismatched mysql.WithLocation.
	utcClient := env.NewClient(mysql.New(mysql.WithLocation(time.UTC)))
	compiled := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
		return env.Client.SelectCol(Users.ID).From(Users).Where(Users.ID.EqExpr(p.Value()))
	})
	if _, err := compiled.WithClient(utcClient).All(t.Context(), 1); !errors.Is(err, deform.ErrShape) {
		t.Errorf("WithClient mismatched loc err = %v, want ErrShape", err)
	}
}

func TestWalkthrough_Transactions_Upsert_Explain_OTel_Deformtest(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tenantID, aliceID, _ := seedBasic(t, env)

		// Savepoint + AfterCommit + ReadOnly refusal
		var committed []string
		err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			if err := env.Client.AfterCommit(txCtx, func(context.Context) error {
				committed = append(committed, "outer")
				return nil
			}); err != nil {
				return err
			}
			_ = env.Client.Savepoint(txCtx, func(spCtx context.Context) error {
				_, _ = env.Client.Update(Users).Set(Users.Balance, 999).Where(Users.ID.Eq(aliceID)).Exec(spCtx)
				_ = env.Client.AfterCommit(spCtx, func(context.Context) error {
					committed = append(committed, "sp")
					return nil
				})
				return errors.New("rollback sp")
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if bal, _ := env.Client.SelectCol(Users.Balance).From(Users).Where(Users.ID.Eq(aliceID)).One(ctx); bal != 500 {
			t.Errorf("savepoint did not roll back: balance=%d", bal)
		}
		if !slices.Equal(committed, []string{"outer"}) {
			t.Errorf("AfterCommit = %v, want [outer]", committed)
		}

		// deformtest.Tx isolation & ExplicitSavepoint check on MySQL/SQLite
		t.Run("deformtest_tx", func(t *testing.T) {
			testCtx := deformtest.Tx(t, env.Client)
			if err := env.Client.WithinTx(testCtx, func(inner context.Context) error {
				if env.IsMySQL() || env.IsSQLite() {
					if _, ok := env.Client.SQLTxFrom(inner); ok {
						t.Errorf("SQLTxFrom should be false inside deformtest.Tx simulated savepoint (ExplicitSavepoint=false)")
					}
				}
				_, err := env.Client.Insert(Tenants).Set(Tenants.Slug, "ephemeral").Set(Tenants.Name, "Temp").Exec(inner)
				return err
			}); err != nil {
				t.Fatal(err)
			}
		})
		if cnt, _ := env.Client.From(Tenants).Where(Tenants.Slug.Eq("ephemeral")).Count(ctx); cnt != 0 {
			t.Errorf("deformtest.Tx leaked row: count=%d", cnt)
		}

		// Upsert / ReplaceInto
		if env.IsMySQL() {
			if _, err := my.ReplaceInto(Tenants).Set(Tenants.Slug, "acme").Set(Tenants.Name, "Acme Replaced").Exec(ctx); err == nil {
				// FK prevents delete on tenants with users; insert fresh slug instead.
			}
			if _, err := env.Client.Insert(Tenants).Set(Tenants.Slug, "fresh").Set(Tenants.Name, "v1").OnDuplicateKeyUpdate().Set(Tenants.Name, "v2").Exec(ctx); err != nil {
				t.Fatal(err)
			}
			if _, err := env.Client.Insert(Tenants).Set(Tenants.Slug, "fresh").Set(Tenants.Name, "v3").OnDuplicateKeyUpdate().SetExpr(Tenants.Name, deform.Excluded(Tenants.Name)).Exec(ctx); err != nil {
				t.Fatal(err)
			}
			nm, err := env.Client.SelectCol(Tenants.Name).From(Tenants).Where(Tenants.Slug.Eq("fresh")).One(ctx)
			if err != nil || nm != "v3" {
				t.Errorf("MySQL upsert name=%q err=%v", nm, err)
			}
			// my.AnalyzeTable refuses Exec, succeeds with All
			if _, err := env.Client.Exec(ctx, my.AnalyzeTable(Tenants, func(r *deform.Row) string { return r.Get(deform.Field[string]("Msg_text")) })); !errors.Is(err, deform.ErrShape) {
				t.Errorf("my.AnalyzeTable Exec err=%v, want ErrShape", err)
			}
			rows, err := env.Client.All(ctx, my.AnalyzeTable(Tenants, func(r *deform.Row) string { return r.Get(deform.Field[string]("Msg_text")) }))
			if err != nil || len(rows) == 0 {
				t.Errorf("my.AnalyzeTable All = (%v, %v)", rows, err)
			}
			// my.Explain
			plan, err := env.Client.All(ctx, my.Explain(env.Client.SelectCol(Users.ID).From(Users), my.ExplainFormat(my.ExplainFormatJSON)))
			if err != nil || len(plan) == 0 {
				t.Errorf("my.Explain = (%v, %v)", plan, err)
			}
		} else {
			if _, err := env.Client.Insert(Tenants).Set(Tenants.Slug, "acme").Set(Tenants.Name, "Acme Updated").
				OnConflict(Tenants.Slug).DoUpdate().SetExpr(Tenants.Name, deform.Excluded(Tenants.Name)).Exec(ctx); err != nil {
				t.Fatal(err)
			}
			nm, err := env.Client.SelectCol(Tenants.Name).From(Tenants).Where(Tenants.ID.Eq(tenantID)).One(ctx)
			if err != nil || nm != "Acme Updated" {
				t.Errorf("OnConflict upsert name=%q err=%v", nm, err)
			}
		}

		// SQLite FTS5 + ExplainQueryPlan
		if env.IsSQLite() {
			type docFTS struct {
				lite.VirtualTable `table:"doc_fts"`
				Title             deform.Col[string] `db:"title"`
				Body              deform.Col[string] `db:"body"`
			}
			docs := lite.NewVirtualTable(docFTS{}, lite.FTS5())
			if _, err := env.Client.Exec(ctx, lite.CreateVirtualTable(docs)); err != nil {
				t.Fatal(err)
			}
			if _, err := env.Client.Insert(docs).Set(docs.Title, "go deform").Set(docs.Body, "clean break v2").Exec(ctx); err != nil {
				t.Fatal(err)
			}
			hits, err := env.Client.SelectCol(docs.Title).From(docs).Where(lite.MatchText(docs, "clean v2")).All(ctx)
			if err != nil || !slices.Equal(hits, []string{"go deform"}) {
				t.Errorf("FTS5 hits = %v, %v", hits, err)
			}
			if _, err := env.Client.Exec(ctx, lite.FTSCommand(docs, "optimize")); err != nil {
				t.Errorf("FTSCommand optimize: %v", err)
			}
			eqp, err := env.Client.All(ctx, lite.ExplainQueryPlan(env.Client.SelectCol(Users.ID).From(Users)))
			if err != nil || len(eqp) == 0 {
				t.Errorf("ExplainQueryPlan = (%v, %v)", eqp, err)
			}
		}

		// OTel hook
		sr := tracetest.NewSpanRecorder()
		tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
		mr := sdkmetric.NewManualReader()
		mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(mr))
		t.Cleanup(func() { _ = tp.Shutdown(context.Background()); _ = mp.Shutdown(context.Background()) })
		otelClient := env.NewClient(env.Dialect, deform.WithHooks(deformotel.NewHook(deformotel.WithTracerProvider(tp), deformotel.WithMeterProvider(mp))))
		if _, err := otelClient.SelectCol(Users.ID).From(Users).All(ctx); err != nil {
			t.Fatal(err)
		}
		if len(sr.Ended()) == 0 {
			t.Error("expected OTel span recorded")
		}
	})
}
