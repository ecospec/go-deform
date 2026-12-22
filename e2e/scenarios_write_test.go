package e2e

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/mysql"
)

// grpBInsertTenant inserts a tenant and returns its generated ID portably.
func grpBInsertTenant(t *testing.T, env *TargetEnv, slug, name string) int64 {
	t.Helper()
	ctx := t.Context()
	if env.SupportsReturning {
		id, err := env.Client.Insert(Tenants).
			Set(Tenants.Slug, slug).
			Set(Tenants.Name, name).
			ReturningCol(Tenants.ID).
			One(ctx)
		if err != nil {
			t.Fatalf("insert tenant %q returning: %v", slug, err)
		}
		return id
	}
	res, err := env.Client.Insert(Tenants).
		Set(Tenants.Slug, slug).
		Set(Tenants.Name, name).
		Exec(ctx)
	if err != nil {
		t.Fatalf("insert tenant %q exec: %v", slug, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("tenant %q LastInsertId: %v", slug, err)
	}
	return id
}

// grpBInsertUser inserts a user and returns its generated ID portably.
func grpBInsertUser(t *testing.T, env *TargetEnv, tenantID int64, email, name string, balance int64) int64 {
	t.Helper()
	ctx := t.Context()
	q := env.Client.Insert(Users).
		Set(Users.TenantID, tenantID).
		Set(Users.Email, email).
		Set(Users.Name, name).
		Set(Users.Balance, balance)
	if env.SupportsReturning {
		id, err := q.ReturningCol(Users.ID).One(ctx)
		if err != nil {
			t.Fatalf("insert user %q returning: %v", email, err)
		}
		return id
	}
	res, err := q.Exec(ctx)
	if err != nil {
		t.Fatalf("insert user %q exec: %v", email, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("user %q LastInsertId: %v", email, err)
	}
	return id
}

// grpBIsSQLiteBusy checks whether an error represents SQLITE_BUSY locking contention.
func grpBIsSQLiteBusy(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "SQLITE_BUSY") || strings.Contains(msg, "database is locked")
}

// TestE2E_S27_InsertSingleRowAndZeroValues tests single-row InsertQuery with Set,
// SetOpt nil-omission (DEFAULT), SetNull, SetJSON, SetExpr, explicit zero values,
// and builder safety errors (ErrEmptyValues, ErrForeignColumn).
func TestE2E_S27_InsertSingleRowAndZeroValues(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s27-t", "S27 Tenant")

		// 1. Insert User with explicit zero values, SetOpt(nil) omitting column -> DB DEFAULT,
		// SetOpt(non-nil), SetNull, and SetJSON.
		bio := "bio"
		if _, err := env.Client.Insert(Users).
			Set(Users.TenantID, tid).
			Set(Users.Email, "zero@acme.test").
			Set(Users.Balance, 0).
			Set(Users.Name, "").
			SetOpt(Users.Status, (*string)(nil)).
			SetOpt(Users.Bio, &bio).
			SetNull(Users.Score).
			SetJSON(Users.Metadata, UserMetadata{Role: "guest"}).
			Exec(ctx); err != nil {
			t.Fatalf("insert zero-value user: %v", err)
		}

		// 2. Insert Product overriding DEFAULT TRUE with explicit false, 0.0 float, and SetExpr.
		// Note: PG requires CastInt on Val(250) inside untyped binary arithmetic (otherwise 42725 unknown * unknown).
		if _, err := env.Client.Insert(Products).
			Set(Products.TenantID, tid).
			Set(Products.SKU, "SKU-ZERO-1").
			Set(Products.Name, "ZeroBool").
			Set(Products.Active, false).
			Set(Products.Weight, 0.0).
			SetExpr(Products.Price, deform.CastInt(deform.Val(int64(250))).Mul(2)).
			Exec(ctx); err != nil {
			t.Fatalf("insert zero-value product: %v", err)
		}

		// 3. Negative builder guards.
		if _, err := env.Client.Insert(Users).Exec(ctx); !errors.Is(err, deform.ErrEmptyValues) {
			t.Fatalf("empty Insert Exec err = %v, want ErrEmptyValues", err)
		}
		if _, err := env.Client.Insert(Users).Set(Products.SKU, "x").Exec(ctx); !errors.Is(err, deform.ErrForeignColumn) {
			t.Fatalf("foreign column Insert Exec err = %v, want ErrForeignColumn", err)
		}

		// 4. Verify real persisted DB rows.
		type userView struct {
			Balance  int64
			Name     string
			Status   string
			Bio      *string
			Score    *float64
			Metadata UserMetadata
		}
		gotUser, err := env.Client.Select(func(r *deform.Row) userView {
			return userView{
				Balance:  r.Get(Users.Balance),
				Name:     r.Get(Users.Name),
				Status:   r.Get(Users.Status),
				Bio:      r.GetPtr(Users.Bio),
				Score:    r.GetPtr(Users.Score),
				Metadata: r.GetJSON(Users.Metadata),
			}
		}).From(Users).Where(Users.Email.Eq("zero@acme.test")).One(ctx)
		if err != nil {
			t.Fatalf("select user: %v", err)
		}
		if gotUser.Balance != 0 || gotUser.Name != "" || gotUser.Status != "active" ||
			gotUser.Bio == nil || *gotUser.Bio != "bio" || gotUser.Score != nil || gotUser.Metadata.Role != "guest" {
			t.Fatalf("unexpected persisted user: %+v", gotUser)
		}

		type prodView struct {
			Active bool
			Weight float64
			Price  int64
		}
		gotProd, err := env.Client.Select(func(r *deform.Row) prodView {
			return prodView{
				Active: r.Get(Products.Active),
				Weight: r.Get(Products.Weight),
				Price:  r.Get(Products.Price),
			}
		}).From(Products).Where(Products.SKU.Eq("SKU-ZERO-1")).One(ctx)
		if err != nil {
			t.Fatalf("select product: %v", err)
		}
		if gotProd.Active != false || gotProd.Weight != 0.0 || gotProd.Price != 500 {
			t.Fatalf("unexpected persisted product: %+v", gotProd)
		}
	})
}

// TestE2E_S28_InsertBatchAndRowWriterSetOptTrap tests chunked BatchInsertQuery,
// empty slice Exec vs ToSQL behavior, mismatched row columns, and probes F10
// (RowWriter.SetOpt(nil) emitting NULL instead of DEFAULT on NOT NULL DEFAULT columns).
func TestE2E_S28_InsertBatchAndRowWriterSetOptTrap(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s28-t", "S28 Tenant")

		type userInput struct {
			Email string
			Name  string
			Bio   *string
			Role  string
		}

		// 1. Empty slice divergence: Exec returns (0, nil) while ToSQL returns ErrEmptyValues.
		qEmpty := env.Client.InsertBatch(Users, []userInput{}, func(in userInput, w *deform.RowWriter) {
			w.Set(Users.TenantID, tid)
			w.Set(Users.Email, in.Email)
		})
		resEmpty, err := qEmpty.Exec(ctx)
		if err != nil {
			t.Fatalf("empty InsertBatch Exec failed: %v", err)
		}
		if n, err := resEmpty.RowsAffected(); err != nil || n != 0 {
			t.Fatalf("empty InsertBatch RowsAffected = (%d, %v), want (0, nil)", n, err)
		}
		if _, _, err := qEmpty.ToSQL(); !errors.Is(err, deform.ErrEmptyValues) {
			t.Fatalf("empty InsertBatch ToSQL err = %v, want ErrEmptyValues", err)
		}

		// 2. Valid 7-row batch with BatchSize(3) -> 3 chunks (3, 3, 1).
		items := make([]userInput, 7)
		for i := range items {
			var bio *string
			if i%2 == 0 {
				b := fmt.Sprintf("bio-%d", i)
				bio = &b
			}
			items[i] = userInput{
				Email: fmt.Sprintf("batch-%d@s28.test", i),
				Name:  fmt.Sprintf("BatchUser%d", i),
				Bio:   bio,
				Role:  "member",
			}
		}
		res, err := env.Client.InsertBatch(Users, items, func(in userInput, w *deform.RowWriter) {
			w.Set(Users.TenantID, tid)
			w.Set(Users.Email, in.Email)
			w.Set(Users.Name, in.Name)
			w.SetPtr(Users.Bio, in.Bio)
			w.SetJSON(Users.Metadata, UserMetadata{Role: in.Role})
			w.SetNull(Users.Score)
		}).BatchSize(3).Exec(ctx)
		if err != nil {
			t.Fatalf("chunked InsertBatch Exec: %v", err)
		}
		if n, err := res.RowsAffected(); err != nil || n != 7 {
			t.Fatalf("chunked InsertBatch RowsAffected = (%d, %v), want (7, nil)", n, err)
		}
		cnt, err := env.Client.SelectCol(deform.CountAll()).From(Users).Where(Users.TenantID.Eq(tid)).One(ctx)
		if err != nil || cnt != 7 {
			t.Fatalf("persisted batch count = (%d, %v), want (7, nil)", cnt, err)
		}

		// Verify NULL vs non-NULL Bio & Score values persisted.
		bio0, err := env.Client.Select(func(r *deform.Row) *string { return r.GetPtr(Users.Bio) }).
			From(Users).Where(Users.Email.Eq("batch-0@s28.test")).One(ctx)
		if err != nil || bio0 == nil || *bio0 != "bio-0" {
			t.Fatalf("batch-0 bio = (%v, %v), want bio-0", bio0, err)
		}
		bio1, err := env.Client.Select(func(r *deform.Row) *string { return r.GetPtr(Users.Bio) }).
			From(Users).Where(Users.Email.Eq("batch-1@s28.test")).One(ctx)
		if err != nil || bio1 != nil {
			t.Fatalf("batch-1 bio = (%v, %v), want nil", bio1, err)
		}

		// 3. Mismatched row columns across items must return a builder error without panicking.
		badBatch := env.Client.InsertBatch(Users, []int{0, 1}, func(idx int, w *deform.RowWriter) {
			w.Set(Users.TenantID, tid)
			w.Set(Users.Email, fmt.Sprintf("mismatch-%d@s28.test", idx))
			w.Set(Users.Name, "Mismatch")
			if idx == 0 {
				w.SetPtr(Users.Bio, new("only-row-0"))
			}
		})
		if _, err := badBatch.Exec(ctx); err == nil {
			t.Fatalf("expected error on mismatched InsertBatch row columns, got nil")
		}

		// 4. F10 Bug Probe: RowWriter.SetOpt(Users.Status, nil) on NOT NULL DEFAULT 'active' column.
		// Expected ORM parity with InsertQuery.SetOpt(nil): omitting / defaulting to 'active'
		// rather than emitting NULL and violating NOT NULL constraint.
		t.Run("F10_row_writer_SetOpt_nil_not_null_default", func(t *testing.T) {
			type statusRow struct {
				Email  string
				Status *string
			}
			vip := "vip"
			rows := []statusRow{
				{Email: "f10-vip@s28.test", Status: &vip},
				{Email: "f10-default@s28.test", Status: nil},
			}
			qF10 := env.Client.InsertBatch(Users, rows, func(in statusRow, w *deform.RowWriter) {
				w.Set(Users.TenantID, tid)
				w.Set(Users.Email, in.Email)
				w.Set(Users.Name, in.Email)
				w.SetOrDefault(Users.Status, in.Status)
			})
			if _, err := qF10.Exec(ctx); err != nil {
				sqlStr, _, _ := qF10.ToSQL()
				t.Errorf("%s F10: InsertBatch RowWriter.SetOpt(Users.Status, nil) failed NOT NULL DEFAULT 'active' constraint: %v (sql=%s)", env.Kind, err, sqlStr)
				return
			}
			gotStatus, err := env.Client.SelectCol(Users.Status).From(Users).Where(Users.Email.Eq("f10-default@s28.test")).One(ctx)
			if err != nil || gotStatus != "active" {
				t.Errorf("%s F10: defaulted batch status = (%q, %v), want \"active\"", env.Kind, gotStatus, err)
			}
		})
	})
}

// TestE2E_S29_InsertFromWithCTEAndOnConflict tests INSERT ... SELECT with WITH CTE,
// INSERT ... SELECT ... ON CONFLICT DO UPDATE (MySQL VALUES() & SQLite _deform_insert wrapping),
// and MySQL CTE+VALUES ErrUnsupportedByDialect.
func TestE2E_S29_InsertFromWithCTEAndOnConflict(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s29-t", "S29 Tenant")

		u1ID := grpBInsertUser(t, env, tid, "u1@s29.test", "U1", 100)
		grpBInsertUser(t, env, tid, "u2@s29.test", "U2", 200)
		grpBInsertUser(t, env, tid, "u3@s29.test", "U3", 300)

		// 1. InsertFrom with CTE selecting Users with Balance >= 200 into LedgerEntries.
		srcCTE := deform.NewCTE("bonus_src")
		cTID := srcCTE.Col(Users.TenantID)
		cUID := srcCTE.Col(Users.ID)
		cBal := srcCTE.Col(Users.Balance)
		cte := srcCTE.From(Users).Where(Users.TenantID.Eq(tid), Users.Balance.Gte(200))

		res, err := env.Client.With(cte).
			InsertFrom(LedgerEntries).
			Cols(LedgerEntries.TenantID, LedgerEntries.UserID, LedgerEntries.Kind, LedgerEntries.Amount, LedgerEntries.BalanceAfter, LedgerEntries.Reference).
			Query(deform.SubSelect(cTID, cUID, deform.Val("bonus"), cBal, cBal, deform.Val("promo")).From(cte)).
			Exec(ctx)
		if err != nil {
			t.Fatalf("With(cte).InsertFrom Exec: %v", err)
		}
		if n, err := res.RowsAffected(); err != nil || n != 2 {
			t.Fatalf("InsertFrom RowsAffected = (%d, %v), want (2, nil)", n, err)
		}
		amounts, err := env.Client.SelectCol(LedgerEntries.Amount).
			From(LedgerEntries).
			Where(LedgerEntries.TenantID.Eq(tid)).
			OrderBy(LedgerEntries.Amount.Asc()).
			All(ctx)
		if err != nil || len(amounts) != 2 || amounts[0] != 200 || amounts[1] != 300 {
			t.Fatalf("ledger amounts = (%v, %v), want [200 300]", amounts, err)
		}

		// 2. InsertFrom + OnConflict().DoUpdate().SetExcluded(...) across all 4 targets.
		if _, err := env.Client.Insert(Products).
			Set(Products.TenantID, tid).
			Set(Products.SKU, "SKU-IF-1").
			Set(Products.Name, "Initial Prod").
			Set(Products.Price, 100).
			Exec(ctx); err != nil {
			t.Fatalf("seed product: %v", err)
		}
		if _, err := env.Client.InsertFrom(Products).
			Cols(Products.TenantID, Products.SKU, Products.Name, Products.Price).
			Query(deform.SubSelect(
				Users.TenantID,
				deform.Val("SKU-IF-1"),
				deform.Val("Updated Prod"),
				deform.Val(int64(275)),
			).From(Users).Where(Users.ID.Eq(u1ID))).
			OnConflict(Products.SKU).
			DoUpdate().
			SetExcluded(Products.Price).
			Done().
			Exec(ctx); err != nil {
			t.Fatalf("InsertFrom + OnConflict Exec: %v", err)
		}
		gotPrice, err := env.Client.SelectCol(Products.Price).From(Products).Where(Products.SKU.Eq("SKU-IF-1")).One(ctx)
		if err != nil || gotPrice != 275 {
			t.Fatalf("upserted price = (%d, %v), want 275", gotPrice, err)
		}

		// 3. With(cte).Insert(... VALUES ...) is unsupported on MySQL (ErrUnsupportedByDialect)
		// and supported on PG & SQLite.
		withIns := env.Client.With(cte).
			Insert(Tenants).
			Set(Tenants.Slug, "s29-with-ins").
			Set(Tenants.Name, "WithInsert")
		_, err = withIns.Exec(ctx)
		if env.IsMySQL() {
			if !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("mysql With(cte).Insert err = %v, want ErrUnsupportedByDialect", err)
			}
		} else if err != nil {
			t.Fatalf("%s With(cte).Insert failed: %v", env.Kind, err)
		}
	})
}

// TestE2E_S30_ReturningVsLastInsertId tests Returning on Insert, BatchInsert
// (All, One running all chunks, Iter early break stopping subsequent chunks),
// Update, and Delete on PG & SQLite, plus ErrUnsupportedByDialect & LastInsertId on MySQL.
func TestE2E_S30_ReturningVsLastInsertId(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s30-t", "S30 Tenant")

		type userRet struct {
			ID        int64
			Status    string
			CreatedAt time.Time
		}
		singleRet := env.Client.Insert(Users).
			Set(Users.TenantID, tid).
			Set(Users.Email, "ret1@s30.test").
			Set(Users.Name, "Ret1").
			Returning(func(r *deform.Row) userRet {
				return userRet{
					ID:        r.Get(Users.ID),
					Status:    r.Get(Users.Status),
					CreatedAt: r.Get(Users.CreatedAt),
				}
			})

		if !env.SupportsReturning {
			if _, err := singleRet.One(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("mysql Insert Returning.One err = %v, want ErrUnsupportedByDialect", err)
			}
			if _, err := singleRet.All(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("mysql Insert Returning.All err = %v, want ErrUnsupportedByDialect", err)
			}
			// MySQL sequential LastInsertId verification.
			r1, err := env.Client.Insert(Users).Set(Users.TenantID, tid).Set(Users.Email, "my1@s30.test").Set(Users.Name, "M1").Exec(ctx)
			if err != nil {
				t.Fatalf("mysql insert 1: %v", err)
			}
			id1, err := r1.LastInsertId()
			if err != nil || id1 != 1 {
				t.Fatalf("mysql LastInsertId 1 = (%d, %v), want (1, nil)", id1, err)
			}
			r2, err := env.Client.Insert(Users).Set(Users.TenantID, tid).Set(Users.Email, "my2@s30.test").Set(Users.Name, "M2").Exec(ctx)
			if err != nil {
				t.Fatalf("mysql insert 2: %v", err)
			}
			id2, err := r2.LastInsertId()
			if err != nil || id2 != 2 {
				t.Fatalf("mysql LastInsertId 2 = (%d, %v), want (2, nil)", id2, err)
			}
			// Verify Update/Delete Returning also return ErrUnsupportedByDialect on MySQL.
			if _, err := env.Client.Update(Users).Set(Users.Name, "M1b").Where(Users.ID.Eq(id1)).ReturningCol(Users.ID).One(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("mysql Update Returning err = %v, want ErrUnsupportedByDialect", err)
			}
			if _, err := env.Client.Delete(Users).Where(Users.ID.Eq(id2)).ReturningCol(Users.ID).One(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("mysql Delete Returning err = %v, want ErrUnsupportedByDialect", err)
			}
			return
		}

		// PG & SQLite (SupportsReturning == true).
		gotSingle, err := singleRet.One(ctx)
		if err != nil {
			t.Fatalf("single Insert Returning.One: %v", err)
		}
		if gotSingle.ID != 1 || gotSingle.Status != "active" || gotSingle.CreatedAt.IsZero() {
			t.Fatalf("unexpected single Returning result: %+v", gotSingle)
		}

		// Multi-chunk InsertBatch Returning.All (5 rows, BatchSize 2 -> 3 chunks).
		mkBatch := func(prefix string) *deform.ReturningQuery[int64] {
			skus := make([]string, 5)
			for i := range skus {
				skus[i] = fmt.Sprintf("%s-%d", prefix, i)
			}
			return env.Client.InsertBatch(Products, skus, func(sku string, w *deform.RowWriter) {
				w.Set(Products.TenantID, tid)
				w.Set(Products.SKU, sku)
				w.Set(Products.Name, sku)
				w.Set(Products.Price, 100)
			}).BatchSize(2).ReturningCol(Products.ID)
		}

		allIDs, err := mkBatch("ALL").All(ctx)
		if err != nil || len(allIDs) != 5 {
			t.Fatalf("Batch Returning.All = (%v, %v), want 5 IDs", allIDs, err)
		}

		// BatchInsert Returning.One returns first ID AND executes ALL chunks!
		oneID, err := mkBatch("ONE").One(ctx)
		if err != nil || oneID != allIDs[4]+1 {
			t.Fatalf("Batch Returning.One = (%d, %v), want %d", oneID, err, allIDs[4]+1)
		}
		oneCnt, err := env.Client.SelectCol(deform.CountAll()).From(Products).Where(Products.SKU.Like("ONE-%")).One(ctx)
		if err != nil || oneCnt != 5 {
			t.Fatalf("Batch Returning.One persisted count = (%d, %v), want 5", oneCnt, err)
		}

		// BatchInsert Returning.Iter early break after row #1 stops before chunks 2 & 3!
		var iterIDs []int64
		for id, err := range mkBatch("ITER").Iter(ctx) {
			if err != nil {
				t.Fatalf("Batch Returning.Iter: %v", err)
			}
			iterIDs = append(iterIDs, id)
			break
		}
		if len(iterIDs) != 1 {
			t.Fatalf("iterIDs = %v, want 1", iterIDs)
		}
		iterCnt, err := env.Client.SelectCol(deform.CountAll()).From(Products).Where(Products.SKU.Like("ITER-%")).One(ctx)
		if err != nil || iterCnt != 2 {
			t.Fatalf("Batch Returning.Iter early-break persisted count = (%d, %v), want 2 (chunk 1 only)", iterCnt, err)
		}

		// Update & Delete Returning.
		updPrice, err := env.Client.Update(Products).
			Set(Products.Price, 999).
			Where(Products.ID.Eq(oneID)).
			ReturningCol(Products.Price).
			One(ctx)
		if err != nil || updPrice != 999 {
			t.Fatalf("Update ReturningCol = (%d, %v), want 999", updPrice, err)
		}
		delID, err := env.Client.Delete(Products).
			Where(Products.ID.Eq(oneID)).
			ReturningCol(Products.ID).
			One(ctx)
		if err != nil || delID != oneID {
			t.Fatalf("Delete ReturningCol = (%d, %v), want %d", delID, err, oneID)
		}
	})
}

// TestE2E_S31_OnConflictAndUpsertDialects tests DoNothing+Returning, MySQL AS _excluded
// and legacy VALUES(), partial unique index IndexWhere, OnConflictConstraint,
// and F09 (OnConflict().DoUpdate() without target columns).
func TestE2E_S31_OnConflictAndUpsertDialects(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s31-t", "S31 Tenant")

		// 1. WebhookEvents DoNothing() + Returning / RowsAffected + MySQL AUTO_INCREMENT gap probe.
		insK1 := env.Client.Insert(WebhookEvents).
			Set(WebhookEvents.TenantID, tid).
			Set(WebhookEvents.IdempotencyKey, "k1").
			Set(WebhookEvents.Provider, "stripe").
			SetJSON(WebhookEvents.Payload, WebhookPayload{EventType: "charge", Amount: 500}).
			OnConflict(WebhookEvents.IdempotencyKey).
			DoNothing()

		var id1 int64
		if env.SupportsReturning {
			var err error
			id1, err = insK1.ReturningCol(WebhookEvents.ID).One(ctx)
			if err != nil {
				t.Fatalf("insert k1 returning: %v", err)
			}
			// Replay k1 -> ErrNoRows on Returning.One, RowsAffected == 0 on Exec.
			if _, err := insK1.ReturningCol(WebhookEvents.ID).One(ctx); !errors.Is(err, deform.ErrNoRows) {
				t.Fatalf("replay k1 Returning.One err = %v, want ErrNoRows", err)
			}
			res, err := insK1.Exec(ctx)
			if err != nil {
				t.Fatalf("replay k1 Exec: %v", err)
			}
			if n, _ := res.RowsAffected(); n != 0 {
				t.Fatalf("replay k1 RowsAffected = %d, want 0", n)
			}
		} else {
			res1, err := insK1.Exec(ctx)
			if err != nil {
				t.Fatalf("mysql insert k1: %v", err)
			}
			id1, _ = res1.LastInsertId()
			resDup, err := insK1.Exec(ctx)
			if err != nil {
				t.Fatalf("mysql replay k1: %v", err)
			}
			if n, _ := resDup.RowsAffected(); n != 0 {
				t.Fatalf("mysql replay k1 RowsAffected = %d, want 0", n)
			}
			// Insert fresh k2 and observe MySQL InnoDB AUTO_INCREMENT behavior after ON DUPLICATE KEY UPDATE.
			res2, err := env.Client.Insert(WebhookEvents).
				Set(WebhookEvents.TenantID, tid).
				Set(WebhookEvents.IdempotencyKey, "k2").
				Set(WebhookEvents.Provider, "stripe").
				Exec(ctx)
			if err != nil {
				t.Fatalf("mysql insert k2: %v", err)
			}
			id2, _ := res2.LastInsertId()
			t.Logf("mysql AUTO_INCREMENT after DoNothing replay: k1.id=%d, k2.id=%d", id1, id2)
		}

		// 2. DoUpdate + SetExcluded + SetExpr, plus MySQL legacy VALUES() vs AS _excluded.
		if _, err := env.Client.Insert(Products).
			Set(Products.TenantID, tid).
			Set(Products.SKU, "SKU-UPSERT").
			Set(Products.Name, "UpsertItem").
			Set(Products.Price, 100).
			Exec(ctx); err != nil {
			t.Fatalf("seed upsert product: %v", err)
		}
		if _, err := env.Client.Insert(Products).
			Set(Products.TenantID, tid).
			Set(Products.SKU, "SKU-UPSERT").
			Set(Products.Name, "UpsertItem").
			Set(Products.Price, 180).
			OnConflict(Products.SKU).
			DoUpdate().
			SetExcluded(Products.Price).
			SetExpr(Products.Version, Products.Version.Add(1)).
			Done().
			Exec(ctx); err != nil {
			t.Fatalf("upsert product: %v", err)
		}
		if env.IsMySQL() {
			legacyClient := env.NewClientWithDialect(mysql.New(mysql.WithLegacyValuesFunc()))
			if _, err := legacyClient.Insert(Products).
				Set(Products.TenantID, tid).
				Set(Products.SKU, "SKU-UPSERT").
				Set(Products.Name, "UpsertItem").
				Set(Products.Price, 220).
				OnConflict(Products.SKU).
				DoUpdate().
				SetExcluded(Products.Price).
				SetExpr(Products.Version, Products.Version.Add(1)).
				Done().
				Exec(ctx); err != nil {
				t.Fatalf("mysql legacy VALUES() upsert: %v", err)
			}
		}
		type pv struct {
			Price   int64
			Version int64
		}
		gotP, err := env.Client.Select(func(r *deform.Row) pv {
			return pv{r.Get(Products.Price), r.Get(Products.Version)}
		}).From(Products).Where(Products.SKU.Eq("SKU-UPSERT")).One(ctx)
		if err != nil {
			t.Fatalf("select upserted product: %v", err)
		}
		wantPrice, wantVer := int64(180), int64(2)
		if env.IsMySQL() {
			wantPrice, wantVer = 220, 3
		}
		if gotP.Price != wantPrice || gotP.Version != wantVer {
			t.Fatalf("upserted product = %+v, want {Price:%d Version:%d}", gotP, wantPrice, wantVer)
		}

		// 3. Partial Unique Index (IndexWhere) & ConflictUpdate.Where.
		partialQ := env.Client.Insert(Jobs).
			Set(Jobs.DedupeKey, "job-k1").
			Set(Jobs.Status, "queued").
			Set(Jobs.Priority, 10).
			Set(Jobs.Attempts, 1).
			OnConflict(Jobs.DedupeKey).
			IndexWhere(Jobs.Status.Eq("queued")).
			DoUpdate().
			Set(Jobs.Priority, 99).
			SetExpr(Jobs.Attempts, Jobs.Attempts.Add(1)).
			Where(Jobs.Attempts.Lt(3)).
			Done()

		if env.SupportsPartialUniqueIndex {
			if _, err := env.Client.Insert(Jobs).
				Set(Jobs.DedupeKey, "job-k1").
				Set(Jobs.Status, "queued").
				Set(Jobs.Priority, 1).
				Set(Jobs.Attempts, 1).
				Exec(ctx); err != nil {
				t.Fatalf("seed queued job: %v", err)
			}
			t.Run("partial_index_upsert_IndexWhere_Eq", func(t *testing.T) {
				if env.IsSQLite() {
					// SQLite inherently disallows bound ? parameters inside ON CONFLICT (...) WHERE
					// partial-index conflict arbiters; verify the expected SQLite prepare error cleanly,
					// then verify RawCond literal partial-index upsert below.
					if _, err := partialQ.Exec(ctx); err == nil {
						t.Fatalf("sqlite expected ON CONFLICT partial-index error with bound ? parameter, got nil")
					}
					return
				}
				if _, err := partialQ.Exec(ctx); err != nil {
					sqlStr, _, _ := partialQ.ToSQL()
					t.Errorf("%s partial index upsert via IndexWhere(Jobs.Status.Eq(\"queued\")) failed: %v (sql=%s)", env.Kind, err, sqlStr)
					return
				}
				pri, att, err := env.Client.Select2(Jobs.Priority, Jobs.Attempts).
					From(Jobs).Where(Jobs.DedupeKey.Eq("job-k1")).OneValues(ctx)
				if err != nil || pri != 99 || att != 2 {
					t.Errorf("after partial upsert = (%d, %d, %v), want (99, 2, nil)", pri, att, err)
				}
			})
			if env.IsSQLite() {
				// Verify SQLite partial index upsert works when predicate literal matches idx_jobs_active_dedupe directly.
				litPartialQ := env.Client.Insert(Jobs).
					Set(Jobs.DedupeKey, "job-k1").
					Set(Jobs.Status, "queued").
					Set(Jobs.Priority, 10).
					Set(Jobs.Attempts, 1).
					OnConflict(Jobs.DedupeKey).
					IndexWhere(deform.RawCond("? = 'queued'", Jobs.Status)).
					DoUpdate().
					Set(Jobs.Priority, 99).
					SetExpr(Jobs.Attempts, Jobs.Attempts.Add(1)).
					Where(Jobs.Attempts.Lt(3)).
					Done()
				if _, err := litPartialQ.Exec(ctx); err != nil {
					t.Fatalf("sqlite RawCond literal partial index upsert failed: %v", err)
				}
				pri, att, err := env.Client.Select2(Jobs.Priority, Jobs.Attempts).
					From(Jobs).Where(Jobs.DedupeKey.Eq("job-k1")).OneValues(ctx)
				if err != nil || pri != 99 || att != 2 {
					t.Fatalf("sqlite after literal partial upsert = (%d, %d, %v), want (99, 2, nil)", pri, att, err)
				}
			}
			// Mark done, then verify another 'queued' row with same dedupe_key inserts cleanly.
			if _, err := env.Client.Update(Jobs).Set(Jobs.Status, "done").Where(Jobs.DedupeKey.Eq("job-k1")).Exec(ctx); err != nil {
				t.Fatalf("mark job done: %v", err)
			}
			if _, err := env.Client.Insert(Jobs).Set(Jobs.DedupeKey, "job-k1").Set(Jobs.Status, "queued").Exec(ctx); err != nil {
				t.Fatalf("insert second queued job after first done: %v", err)
			}
		} else {
			if _, err := partialQ.Exec(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("mysql IndexWhere/ConflictWhere err = %v, want ErrUnsupportedByDialect", err)
			}
		}

		// 4. Named constraint (OnConflictConstraint): works on PG, ErrUnsupportedByDialect on MySQL & SQLite.
		namedQ := env.Client.Insert(Products).
			Set(Products.TenantID, tid).
			Set(Products.SKU, "SKU-UPSERT").
			Set(Products.Name, "Named").
			Set(Products.Price, 300).
			OnConflictConstraint("uq_products_sku").
			DoUpdate().
			SetExcluded(Products.Price).
			Done()
		if env.IsPostgres() {
			if _, err := namedQ.Exec(ctx); err != nil {
				t.Fatalf("postgres OnConflictConstraint: %v", err)
			}
		} else {
			if _, err := namedQ.Exec(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("%s OnConflictConstraint err = %v, want ErrUnsupportedByDialect", env.Kind, err)
			}
		}

		// 5. F09 Probe: OnConflict().DoUpdate() without target columns on PG/SQLite.
		// Expected ORM safety: either builder rejects missing conflict target on PG/SQLite
		// at ToSQL() time rather than emitting invalid SQL that fails at DB runtime.
		t.Run("F09_do_update_without_target_columns", func(t *testing.T) {
			noTarget := env.Client.Insert(Products).
				Set(Products.TenantID, tid).
				Set(Products.SKU, "SKU-UPSERT").
				Set(Products.Name, "NoTarget").
				Set(Products.Price, 333).
				OnConflict().
				DoUpdate().
				Set(Products.Price, 333).
				Done()
			sqlStr, _, compileErr := noTarget.ToSQL()
			if env.IsMySQL() {
				if compileErr != nil {
					t.Fatalf("mysql DoUpdate ToSQL: %v", compileErr)
				}
				if _, err := noTarget.Exec(ctx); err != nil {
					t.Fatalf("mysql DoUpdate Exec: %v", err)
				}
				return
			}
			if env.IsPostgres() {
				if !errors.Is(compileErr, deform.ErrUnsupportedByDialect) {
					t.Errorf("postgres F09: OnConflict().DoUpdate() without target columns ToSQL err = %v, want ErrUnsupportedByDialect", compileErr)
				}
				return
			}
			if compileErr == nil {
				if _, execErr := noTarget.Exec(ctx); execErr != nil {
					t.Errorf("%s F09: OnConflict().DoUpdate() without target columns compiled invalid SQL (%s) and failed at DB instead of returning builder error: %v", env.Kind, sqlStr, execErr)
				}
			}
		})
	})
}

// TestE2E_S32_UpdateGuardsZeroValuesAndDuplicateSet tests ErrUnsafeMissingWhere,
// AllowGlobal, ErrEmptyUpdateSet, AllowEmptySet, zero-value/NULL/Expr updates,
// and probes F13 (repeated .Set on same column failing on PostgreSQL).
func TestE2E_S32_UpdateGuardsZeroValuesAndDuplicateSet(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s32-t", "S32 Tenant")

		u1ID := grpBInsertUser(t, env, tid, "u1@s32.test", "Alice", 100)
		if _, err := env.Client.Update(Users).Set(Users.Bio, "non-empty").Set(Users.Score, 9.5).Where(Users.ID.Eq(u1ID)).Exec(ctx); err != nil {
			t.Fatalf("seed u1 bio/score: %v", err)
		}
		u2ID := grpBInsertUser(t, env, tid, "u2@s32.test", "Bob", 100)

		// 1. Missing WHERE -> ErrUnsafeMissingWhere; AllowGlobal -> updates both.
		if _, err := env.Client.Update(Users).Set(Users.Status, "inactive").Exec(ctx); !errors.Is(err, deform.ErrUnsafeMissingWhere) {
			t.Fatalf("Update without WHERE err = %v, want ErrUnsafeMissingWhere", err)
		}
		resGlobal, err := env.Client.Update(Users).Set(Users.Status, "inactive").AllowGlobal().Exec(ctx)
		if err != nil {
			t.Fatalf("Update AllowGlobal: %v", err)
		}
		if n, _ := resGlobal.RowsAffected(); n != 2 {
			t.Fatalf("AllowGlobal RowsAffected = %d, want 2", n)
		}

		// 2. Empty SET (via SetOpt nil) -> ErrEmptyUpdateSet; AllowEmptySet -> (0, nil).
		if _, err := env.Client.Update(Users).SetOpt(Users.Bio, (*string)(nil)).Where(Users.ID.Eq(u1ID)).Exec(ctx); !errors.Is(err, deform.ErrEmptyUpdateSet) {
			t.Fatalf("empty SetOpt Update err = %v, want ErrEmptyUpdateSet", err)
		}
		resEmpty, err := env.Client.Update(Users).SetOpt(Users.Bio, (*string)(nil)).Where(Users.ID.Eq(u1ID)).AllowEmptySet().Exec(ctx)
		if err != nil {
			t.Fatalf("AllowEmptySet Update: %v", err)
		}
		if n, _ := resEmpty.RowsAffected(); n != 0 {
			t.Fatalf("AllowEmptySet RowsAffected = %d, want 0", n)
		}

		// 3. Zero values, SetNull, and SetExpr.
		if _, err := env.Client.Update(Users).
			Set(Users.Balance, 0).
			Set(Users.Name, "").
			SetNull(Users.Bio).
			SetExpr(Users.Version, Users.Version.Add(1)).
			Where(Users.ID.Eq(u1ID)).
			Exec(ctx); err != nil {
			t.Fatalf("update zero/null/expr: %v", err)
		}
		type uView struct {
			Balance int64
			Name    string
			Bio     *string
			Version int64
			Status  string
		}
		got, err := env.Client.Select(func(r *deform.Row) uView {
			return uView{r.Get(Users.Balance), r.Get(Users.Name), r.GetPtr(Users.Bio), r.Get(Users.Version), r.Get(Users.Status)}
		}).From(Users).Where(Users.ID.Eq(u1ID)).One(ctx)
		if err != nil {
			t.Fatalf("select u1: %v", err)
		}
		if got.Balance != 0 || got.Name != "" || got.Bio != nil || got.Version != 2 || got.Status != "inactive" {
			t.Fatalf("unexpected u1 after update: %+v", got)
		}

		// 4. F13 Probe: Duplicate .Set(col, v1).Set(col, v2) should overwrite cleanly, not fail at PG with 42601.
		t.Run("F13_duplicate_set_column", func(t *testing.T) {
			qDup := env.Client.Update(Users).
				Set(Users.Name, "first").
				Set(Users.Name, "second").
				Where(Users.ID.Eq(u2ID))
			if _, err := qDup.Exec(ctx); err != nil {
				sqlStr, _, _ := qDup.ToSQL()
				t.Errorf("%s F13: Update with duplicate Set(Users.Name, ...) failed at DB: %v (sql=%s)", env.Kind, err, sqlStr)
				return
			}
			gotName, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.ID.Eq(u2ID)).One(ctx)
			if err != nil || gotName != "second" {
				t.Errorf("%s F13: name after duplicate Set = (%q, %v), want \"second\"", env.Kind, gotName, err)
			}
		})
	})
}

// TestE2E_S33_UpdateMultiTableFromJoinAndReturning tests UPDATE ... FROM / JOIN,
// Returning on PG/SQLite, and LeftJoin without From dialect support.
func TestE2E_S33_UpdateMultiTableFromJoinAndReturning(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s33-t", "S33 Tenant")

		u1ID := grpBInsertUser(t, env, tid, "u1@s33.test", "U1", 100)
		u2ID := grpBInsertUser(t, env, tid, "u2@s33.test", "U2", 200)

		if _, err := env.Client.Insert(Orders).
			Set(Orders.TenantID, tid).
			Set(Orders.UserID, u1ID).
			Set(Orders.OrderNo, "ORD-S33-1").
			Set(Orders.Status, "paid").
			Set(Orders.Total, 50).
			Exec(ctx); err != nil {
			t.Fatalf("seed paid order: %v", err)
		}

		// 1. Update(Users).From(Orders) adding paid order total to user balance.
		updFrom := env.Client.Update(Users).
			From(Orders).
			SetExpr(Users.Balance, Users.Balance.AddExpr(Orders.Total)).
			Where(Users.ID.EqCol(Orders.UserID), Orders.Status.Eq("paid"))
		if env.SupportsReturning {
			bals, err := updFrom.Returning(func(r *deform.Row) int64 { return r.Get(Users.Balance) }).All(ctx)
			if err != nil || len(bals) != 1 || bals[0] != 150 {
				t.Fatalf("Update.From.Returning = (%v, %v), want [150]", bals, err)
			}
		} else {
			res, err := updFrom.Exec(ctx)
			if err != nil {
				t.Fatalf("mysql Update.From Exec: %v", err)
			}
			if n, _ := res.RowsAffected(); n != 1 {
				t.Fatalf("mysql Update.From RowsAffected = %d, want 1", n)
			}
		}

		b1, err := env.Client.SelectCol(Users.Balance).From(Users).Where(Users.ID.Eq(u1ID)).One(ctx)
		if err != nil || b1 != 150 {
			t.Fatalf("u1 balance = (%d, %v), want 150", b1, err)
		}
		b2, err := env.Client.SelectCol(Users.Balance).From(Users).Where(Users.ID.Eq(u2ID)).One(ctx)
		if err != nil || b2 != 200 {
			t.Fatalf("u2 balance = (%d, %v), want 200", b2, err)
		}

		// 2. Update(Users).Join(Orders, ...) without From works across all 4 targets.
		if _, err := env.Client.Update(Users).
			Join(Orders, Users.ID.EqCol(Orders.UserID)).
			SetExpr(Users.Version, Users.Version.Add(1)).
			Where(Orders.Status.Eq("paid")).
			Exec(ctx); err != nil {
			t.Fatalf("Update.Join without From failed: %v", err)
		}
		ver1, err := env.Client.SelectCol(Users.Version).From(Users).Where(Users.ID.Eq(u1ID)).One(ctx)
		if err != nil || ver1 != 2 {
			t.Fatalf("u1 version after Update.Join = (%d, %v), want 2", ver1, err)
		}

		// 3. Update(Users).LeftJoin(Orders, ...) without From: works on MySQL, ErrUnsupportedByDialect on PG & SQLite.
		leftUpd := env.Client.Update(Users).
			LeftJoin(Orders, Users.ID.EqCol(Orders.UserID)).
			Set(Users.Status, "checked").
			Where(Users.TenantID.Eq(tid))
		_, err = leftUpd.Exec(ctx)
		if env.IsMySQL() {
			if err != nil {
				t.Fatalf("mysql Update.LeftJoin without From failed: %v", err)
			}
			cnt, err := env.Client.SelectCol(deform.CountAll()).From(Users).Where(Users.Status.Eq("checked")).One(ctx)
			if err != nil || cnt != 2 {
				t.Fatalf("mysql Update.LeftJoin checked count = (%d, %v), want 2", cnt, err)
			}
		} else {
			if !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("%s Update.LeftJoin without From err = %v, want ErrUnsupportedByDialect", env.Kind, err)
			}
		}
	})
}

// TestE2E_S34_DeleteUsingJoinAndGuards tests ErrUnsafeMissingWhere, DELETE ... USING,
// Returning on PG, SQLite ErrUnsupportedByDialect + InSub workaround, and AllowGlobal.
func TestE2E_S34_DeleteUsingJoinAndGuards(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s34-t", "S34 Tenant")

		activeUID := grpBInsertUser(t, env, tid, "active@s34.test", "Active", 0)
		inactUID := grpBInsertUser(t, env, tid, "inactive@s34.test", "Inactive", 0)
		if _, err := env.Client.Update(Users).Set(Users.Status, "inactive").Where(Users.ID.Eq(inactUID)).Exec(ctx); err != nil {
			t.Fatalf("mark user inactive: %v", err)
		}

		for _, uid := range []int64{activeUID, inactUID, inactUID} {
			if _, err := env.Client.Insert(AuditLogs).
				Set(AuditLogs.TenantID, tid).
				Set(AuditLogs.UserID, uid).
				Set(AuditLogs.Action, "login").
				Set(AuditLogs.EntityType, "user").
				Set(AuditLogs.EntityID, uid).
				Exec(ctx); err != nil {
				t.Fatalf("seed audit log: %v", err)
			}
		}

		// 1. Guard check: Delete without WHERE -> ErrUnsafeMissingWhere.
		if _, err := env.Client.Delete(AuditLogs).Exec(ctx); !errors.Is(err, deform.ErrUnsafeMissingWhere) {
			t.Fatalf("Delete without WHERE err = %v, want ErrUnsafeMissingWhere", err)
		}

		// 2. Multi-table DELETE ... USING.
		delUsing := env.Client.Delete(AuditLogs).
			Using(Users).
			Where(AuditLogs.UserID.EqCol(Users.ID), Users.Status.Eq("inactive"))

		if !env.SupportsDeleteUsing {
			// SQLite: assert ErrUnsupportedByDialect, then verify InSub + Returning workaround.
			if _, err := delUsing.Exec(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("sqlite Delete.Using err = %v, want ErrUnsupportedByDialect", err)
			}
			delSubIDs, err := env.Client.Delete(AuditLogs).
				Where(AuditLogs.UserID.InSub(deform.SelectCol(Users.ID).From(Users).Where(Users.Status.Eq("inactive")))).
				ReturningCol(AuditLogs.ID).
				All(ctx)
			if err != nil || len(delSubIDs) != 2 {
				t.Fatalf("sqlite InSub delete Returning = (%v, %v), want 2 IDs", delSubIDs, err)
			}
		} else if env.SupportsReturning {
			// Postgres: Delete.Using + ReturningCol.
			delIDs, err := delUsing.ReturningCol(AuditLogs.ID).All(ctx)
			if err != nil || len(delIDs) != 2 {
				t.Fatalf("pg Delete.Using Returning = (%v, %v), want 2 IDs", delIDs, err)
			}
		} else {
			// MySQL: Delete.Using Exec.
			res, err := delUsing.Exec(ctx)
			if err != nil {
				t.Fatalf("mysql Delete.Using Exec: %v", err)
			}
			if n, _ := res.RowsAffected(); n != 2 {
				t.Fatalf("mysql Delete.Using RowsAffected = %d, want 2", n)
			}
		}

		// Only active user's 1 audit log should remain.
		remCnt, err := env.Client.SelectCol(deform.CountAll()).From(AuditLogs).One(ctx)
		if err != nil || remCnt != 1 {
			t.Fatalf("remaining audit_logs count = (%d, %v), want 1", remCnt, err)
		}

		// 3. AllowGlobal deletes remaining rows.
		resAll, err := env.Client.Delete(AuditLogs).AllowGlobal().Exec(ctx)
		if err != nil {
			t.Fatalf("Delete AllowGlobal: %v", err)
		}
		if n, _ := resAll.RowsAffected(); n != 1 {
			t.Fatalf("Delete AllowGlobal RowsAffected = %d, want 1", n)
		}
	})
}

// TestE2E_S35_SoftDeletePartialUniqueAndOrScoping tests soft-delete re-registration
// using partial unique indexes (PG/SQLite) or generated active-key constraint (MySQL),
// and ensures OR predicates do not escape parenthesized soft-delete scoping.
func TestE2E_S35_SoftDeletePartialUniqueAndOrScoping(t *testing.T) {
	softAccounts := deform.NewTable(struct {
		deform.Meta `table:"soft_accounts"`
		ID          deform.Col[int64]         `db:"id,pk,auto"`
		TenantID    deform.Col[int64]         `db:"tenant_id"`
		Email       deform.Col[string]        `db:"email"`
		Role        deform.Col[string]        `db:"role"`
		DeletedAt   deform.NullCol[time.Time] `db:"deleted_at"`
	}{})

	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		env.CleanupDropTable(t, "soft_accounts")

		switch env.Kind {
		case TargetPostgresStdlib, TargetPostgresPGX:
			env.ExecRawDDL(t, `CREATE TABLE soft_accounts (
				id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
				tenant_id BIGINT NOT NULL,
				email TEXT NOT NULL,
				role TEXT NOT NULL,
				deleted_at TIMESTAMPTZ NULL
			)`)
			env.ExecRawDDL(t, `CREATE UNIQUE INDEX uq_soft_accounts_active ON soft_accounts (tenant_id, email) WHERE deleted_at IS NULL`)
		case TargetSQLite:
			env.ExecRawDDL(t, `CREATE TABLE soft_accounts (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				tenant_id INTEGER NOT NULL,
				email TEXT NOT NULL,
				role TEXT NOT NULL,
				deleted_at DATETIME NULL
			)`)
			env.ExecRawDDL(t, `CREATE UNIQUE INDEX uq_soft_accounts_active ON soft_accounts (tenant_id, email) WHERE deleted_at IS NULL`)
		case TargetMySQL:
			env.ExecRawDDL(t, `CREATE TABLE soft_accounts (
				id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
				tenant_id BIGINT NOT NULL,
				email VARCHAR(255) NOT NULL,
				role VARCHAR(64) NOT NULL,
				deleted_at DATETIME(6) NULL,
				active_email VARCHAR(255) GENERATED ALWAYS AS (IF(deleted_at IS NULL, email, NULL)) VIRTUAL,
				UNIQUE KEY uq_soft_accounts_active (tenant_id, active_email)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`)
		}

		// 1. Insert first "dup@acme.test" with role "owner".
		if _, err := env.Client.Insert(softAccounts).
			Set(softAccounts.TenantID, 1).
			Set(softAccounts.Email, "dup@acme.test").
			Set(softAccounts.Role, "owner").
			Exec(ctx); err != nil {
			t.Fatalf("insert initial soft account: %v", err)
		}

		// 2. Soft-delete it.
		now := time.Now().UTC().Truncate(time.Microsecond)
		if _, err := env.Client.Update(softAccounts).
			Set(softAccounts.DeletedAt, now).
			Where(softAccounts.Email.Eq("dup@acme.test"), softAccounts.DeletedAt.IsNull()).
			Exec(ctx); err != nil {
			t.Fatalf("soft-delete account: %v", err)
		}

		// 3. Re-register same email with role "admin" -> must succeed!
		if _, err := env.Client.Insert(softAccounts).
			Set(softAccounts.TenantID, 1).
			Set(softAccounts.Email, "dup@acme.test").
			Set(softAccounts.Role, "admin").
			Exec(ctx); err != nil {
			t.Fatalf("re-insert after soft delete failed: %v", err)
		}

		// 4. Duplicate active row -> must fail unique constraint!
		if _, err := env.Client.Insert(softAccounts).
			Set(softAccounts.TenantID, 1).
			Set(softAccounts.Email, "dup@acme.test").
			Set(softAccounts.Role, "member").
			Exec(ctx); err == nil {
			t.Fatalf("expected unique constraint error on second active row, got nil")
		}

		// 5. Base soft-delete scope + OR branch must keep parenthesized AND (role = admin OR role = owner).
		activeBase := env.Client.Select(func(r *deform.Row) string {
			return r.Get(softAccounts.Role)
		}).From(softAccounts).Where(softAccounts.TenantID.Eq(1), softAccounts.DeletedAt.IsNull())

		roles, err := activeBase.Where(deform.Or(softAccounts.Role.Eq("admin"), softAccounts.Role.Eq("owner"))).All(ctx)
		if err != nil {
			t.Fatalf("query active scoped with OR: %v", err)
		}
		if len(roles) != 1 || roles[0] != "admin" {
			t.Fatalf("active scoped OR returned %v, want [admin] (soft-deleted owner must be excluded)", roles)
		}
	})
}

// TestE2E_S36_OptimisticLockingUnderContention verifies version-checked updates
// (stale update detection via Returning/RowsAffected and a 10-goroutine retry loop).
func TestE2E_S36_OptimisticLockingUnderContention(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s36-t", "S36 Tenant")

		var prodID int64
		if env.SupportsReturning {
			var err error
			prodID, err = env.Client.Insert(Products).
				Set(Products.TenantID, tid).
				Set(Products.SKU, "OPT-1").
				Set(Products.Name, "OptProd").
				Set(Products.Price, 100).
				Set(Products.Stock, 10).
				ReturningCol(Products.ID).
				One(ctx)
			if err != nil {
				t.Fatalf("seed product: %v", err)
			}
		} else {
			res, err := env.Client.Insert(Products).
				Set(Products.TenantID, tid).
				Set(Products.SKU, "OPT-1").
				Set(Products.Name, "OptProd").
				Set(Products.Price, 100).
				Set(Products.Stock, 10).
				Exec(ctx)
			if err != nil {
				t.Fatalf("seed product: %v", err)
			}
			prodID, _ = res.LastInsertId()
		}

		// 1. Two contenders read version=1; A wins, B detects stale version.
		vA, vB := int64(1), int64(1)
		updA := env.Client.Update(Products).
			Set(Products.Price, 120).
			SetExpr(Products.Version, Products.Version.Add(1)).
			Where(Products.ID.Eq(prodID), Products.Version.Eq(vA))
		updB := env.Client.Update(Products).
			Set(Products.Price, 130).
			SetExpr(Products.Version, Products.Version.Add(1)).
			Where(Products.ID.Eq(prodID), Products.Version.Eq(vB))

		if env.SupportsReturning {
			newV, err := updA.ReturningCol(Products.Version).One(ctx)
			if err != nil || newV != 2 {
				t.Fatalf("contender A Returning version = (%d, %v), want 2", newV, err)
			}
			if _, err := updB.ReturningCol(Products.Version).One(ctx); !errors.Is(err, deform.ErrNoRows) {
				t.Fatalf("stale contender B Returning err = %v, want ErrNoRows", err)
			}
		} else {
			resA, err := updA.Exec(ctx)
			if err != nil {
				t.Fatalf("contender A Exec: %v", err)
			}
			if n, _ := resA.RowsAffected(); n != 1 {
				t.Fatalf("contender A RowsAffected = %d, want 1", n)
			}
			resB, err := updB.Exec(ctx)
			if err != nil {
				t.Fatalf("stale contender B Exec: %v", err)
			}
			if n, _ := resB.RowsAffected(); n != 0 {
				t.Fatalf("stale contender B RowsAffected = %d, want 0", n)
			}
		}

		// 2. 10-goroutine optimistic retry loop incrementing Price by +10 and Version by +1.
		const workers = 10
		var wg sync.WaitGroup
		errCh := make(chan error, workers)
		for g := range workers {
			wg.Add(1)
			go func(workerID int) {
				defer wg.Done()
				for attempt := range 200 {
					curPrice, curVer, err := env.Client.Select2(Products.Price, Products.Version).
						From(Products).
						Where(Products.ID.Eq(prodID)).
						OneValues(ctx)
					if err != nil {
						if env.IsSQLite() && grpBIsSQLiteBusy(err) {
							time.Sleep(time.Duration(2+attempt%5) * time.Millisecond)
							continue
						}
						errCh <- fmt.Errorf("worker %d select: %w", workerID, err)
						return
					}
					res, err := env.Client.Update(Products).
						Set(Products.Price, curPrice+10).
						SetExpr(Products.Version, Products.Version.Add(1)).
						Where(Products.ID.Eq(prodID), Products.Version.Eq(curVer)).
						Exec(ctx)
					if err != nil {
						if env.IsSQLite() && grpBIsSQLiteBusy(err) {
							time.Sleep(time.Duration(2+attempt%5) * time.Millisecond)
							continue
						}
						errCh <- fmt.Errorf("worker %d update: %w", workerID, err)
						return
					}
					n, _ := res.RowsAffected()
					if n == 1 {
						return
					}
				}
				errCh <- fmt.Errorf("worker %d exhausted retries", workerID)
			}(g)
		}
		wg.Wait()
		close(errCh)
		for err := range errCh {
			t.Fatalf("optimistic contention error: %v", err)
		}

		finalPrice, finalVer, err := env.Client.Select2(Products.Price, Products.Version).
			From(Products).Where(Products.ID.Eq(prodID)).OneValues(ctx)
		if err != nil || finalPrice != 220 || finalVer != 12 {
			t.Fatalf("final product = (price=%d, version=%d, err=%v), want (220, 12, nil)", finalPrice, finalVer, err)
		}
	})
}

// TestE2E_S37_RowLocksAndSkipLockedWorkerQueue tests ForUpdate/ForShare support,
// SQLite ErrUnsupportedByDialect, row-lock serialization, and a 4-worker SKIP LOCKED
// job queue (logging F06 absence of native ForUpdateSkipLocked/ForUpdateNoWait).
func TestE2E_S37_RowLocksAndSkipLockedWorkerQueue(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()

		// 1. Seed 10 queued jobs with varying priorities.
		jobInputs := make([]int64, 10)
		for i := range jobInputs {
			jobInputs[i] = int64(i + 1)
		}
		if _, err := env.Client.InsertBatch(Jobs, jobInputs, func(p int64, w *deform.RowWriter) {
			w.Set(Jobs.Priority, p)
			w.Set(Jobs.Status, "queued")
			w.SetJSON(Jobs.Payload, JobPayload{Task: "email", Priority: int(p), TargetID: p})
		}).Exec(ctx); err != nil {
			t.Fatalf("seed jobs: %v", err)
		}

		if !env.SupportsRowLocks {
			// SQLite: ForUpdate, ForShare, ForUpdateSkipLocked, and ForUpdateNoWait must return ErrUnsupportedByDialect.
			if _, err := env.Client.SelectCol(Jobs.ID).From(Jobs).ForUpdate().All(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("sqlite ForUpdate err = %v, want ErrUnsupportedByDialect", err)
			}
			if _, err := env.Client.SelectCol(Jobs.ID).From(Jobs).ForShare().All(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("sqlite ForShare err = %v, want ErrUnsupportedByDialect", err)
			}
			if _, err := env.Client.SelectCol(Jobs.ID).From(Jobs).ForUpdateSkipLocked().All(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("sqlite ForUpdateSkipLocked err = %v, want ErrUnsupportedByDialect", err)
			}
			if _, err := env.Client.SelectCol(Jobs.ID).From(Jobs).ForUpdateNoWait().All(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("sqlite ForUpdateNoWait err = %v, want ErrUnsupportedByDialect", err)
			}
			return
		}

		// 2. Verify ForShare compiles and executes inside WithinTx on PG & MySQL.
		if err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			ids, err := env.Client.SelectCol(Jobs.ID).From(Jobs).OrderBy(Jobs.ID.Asc()).Limit(1).ForShare().All(txCtx)
			if err != nil || len(ids) != 1 {
				return fmt.Errorf("ForShare = (%v, %w)", ids, err)
			}
			return nil
		}); err != nil {
			t.Fatalf("ForShare tx: %v", err)
		}

		// 3. Verify ForUpdate serializes concurrent access on the same row.
		lockedReady := make(chan struct{})
		releaseLock := make(chan struct{})
		var w1Err error
		var wgLock sync.WaitGroup
		wgLock.Add(1)
		go func() {
			defer wgLock.Done()
			w1Err = env.Client.WithinTx(ctx, func(txCtx context.Context) error {
				id, err := env.Client.SelectCol(Jobs.ID).From(Jobs).Where(Jobs.ID.Eq(1)).ForUpdate().One(txCtx)
				if err != nil {
					close(lockedReady)
					return err
				}
				close(lockedReady)
				<-releaseLock
				_, err = env.Client.Update(Jobs).Set(Jobs.Status, "queued").Set(Jobs.LockedBy, "probe").Where(Jobs.ID.Eq(id)).Exec(txCtx)
				return err
			})
		}()
		<-lockedReady
		var sawLockedBy string
		var wg2 sync.WaitGroup
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			_ = env.Client.WithinTx(ctx, func(txCtx context.Context) error {
				lb, err := env.Client.Select(func(r *deform.Row) string {
					if p := r.GetPtr(Jobs.LockedBy); p != nil {
						return *p
					}
					return ""
				}).From(Jobs).Where(Jobs.ID.Eq(1)).ForUpdate().One(txCtx)
				if err == nil {
					sawLockedBy = lb
				}
				return err
			})
		}()
		time.Sleep(60 * time.Millisecond)
		close(releaseLock)
		wgLock.Wait()
		wg2.Wait()
		if w1Err != nil || sawLockedBy != "probe" {
			t.Fatalf("ForUpdate serialization check failed: w1Err=%v sawLockedBy=%q", w1Err, sawLockedBy)
		}

		// 3b. Verify ForUpdateNoWait rejects immediately on a locked row and succeeds on an unlocked row.
		nowaitLockedReady := make(chan struct{})
		nowaitRelease := make(chan struct{})
		var nwHolderErr error
		var wgNW sync.WaitGroup
		wgNW.Add(1)
		go func() {
			defer wgNW.Done()
			nwHolderErr = env.Client.WithinTx(ctx, func(txCtx context.Context) error {
				if _, err := env.Client.SelectCol(Jobs.ID).From(Jobs).Where(Jobs.ID.Eq(1)).ForUpdate().One(txCtx); err != nil {
					close(nowaitLockedReady)
					return err
				}
				close(nowaitLockedReady)
				<-nowaitRelease
				return nil
			})
		}()
		<-nowaitLockedReady
		nwCtx, cancelNW := context.WithTimeout(ctx, 2*time.Second)
		_, nwErr := env.Client.SelectCol(Jobs.ID).From(Jobs).Where(Jobs.ID.Eq(1)).ForUpdateNoWait().One(nwCtx)
		cancelNW()
		close(nowaitRelease)
		wgNW.Wait()
		if nwHolderErr != nil {
			t.Fatalf("ForUpdateNoWait holder tx: %v", nwHolderErr)
		}
		if nwErr == nil {
			t.Fatalf("%s expected ForUpdateNoWait on locked job 1 to fail immediately, got nil", env.Kind)
		}
		if err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			id, err := env.Client.SelectCol(Jobs.ID).From(Jobs).Where(Jobs.ID.Eq(2)).ForUpdateNoWait().One(txCtx)
			if err != nil || id != 2 {
				return fmt.Errorf("uncontended ForUpdateNoWait = (%d, %w)", id, err)
			}
			return nil
		}); err != nil {
			t.Fatalf("uncontended ForUpdateNoWait: %v", err)
		}

		// 4. F06: 4 concurrent worker goroutines claiming all 10 jobs via native ForUpdateSkipLocked().
		var claimedTotal atomic.Int64
		var workerWG sync.WaitGroup
		workerErrs := make(chan error, 4)
		for w := range 4 {
			workerWG.Add(1)
			go func(workerName string) {
				defer workerWG.Done()
				for {
					var claimed bool
					err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
						ids, err := env.Client.SelectCol(Jobs.ID).
							From(Jobs).
							Where(Jobs.Status.Eq("queued")).
							OrderBy(Jobs.Priority.Desc(), Jobs.ID.Asc()).
							Limit(1).
							ForUpdateSkipLocked().
							All(txCtx)
						if err != nil {
							return err
						}
						if len(ids) == 0 {
							return nil
						}
						res, err := env.Client.Update(Jobs).
							Set(Jobs.Status, "done").
							Set(Jobs.LockedBy, workerName).
							SetExpr(Jobs.Attempts, Jobs.Attempts.Add(1)).
							Where(Jobs.ID.Eq(ids[0])).
							Exec(txCtx)
						if err != nil {
							return err
						}
						n, _ := res.RowsAffected()
						if n != 1 {
							return fmt.Errorf("expected 1 updated job row, got %d", n)
						}
						claimed = true
						return nil
					})
					if err != nil {
						workerErrs <- fmt.Errorf("%s: %w", workerName, err)
						return
					}
					if !claimed {
						return
					}
					claimedTotal.Add(1)
				}
			}(fmt.Sprintf("worker-%d", w))
		}
		workerWG.Wait()
		close(workerErrs)
		for err := range workerErrs {
			t.Fatalf("worker failed: %v", err)
		}
		if claimedTotal.Load() != 10 {
			t.Fatalf("claimedTotal = %d, want 10", claimedTotal.Load())
		}

		type jobState struct {
			ID       int64
			Status   string
			Attempts int64
		}
		states, err := env.Client.Select(func(r *deform.Row) jobState {
			return jobState{r.Get(Jobs.ID), r.Get(Jobs.Status), r.Get(Jobs.Attempts)}
		}).From(Jobs).OrderBy(Jobs.ID.Asc()).All(ctx)
		if err != nil || len(states) != 10 {
			t.Fatalf("final jobs query = (%d, %v), want 10", len(states), err)
		}
		for _, st := range states {
			if st.Status != "done" || st.Attempts != 1 {
				t.Fatalf("job %d state = %+v, want status=done attempts=1", st.ID, st)
			}
		}
	})
}

// TestE2E_S38_WithinTxPropagationAndRootIDIsolation tests PropagationRequired,
// multi-client rootID tx isolation, PropagationRequiresNew on PG/MySQL, and F14
// (SQLite SQLITE_BUSY write-lock deadlock on PropagationRequiresNew).
func TestE2E_S38_WithinTxPropagationAndRootIDIsolation(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s38-t", "S38 Tenant")

		c1 := env.NewClient()
		c2 := env.NewClient() // independent rootID

		// 1. rootID isolation + PropagationRequired rollback.
		errForced := errors.New("force rollback")
		err := c1.WithinTx(ctx, func(txCtx context.Context) error {
			if !c1.InTx(txCtx) || c1.InTx(ctx) || c2.InTx(txCtx) {
				return fmt.Errorf("unexpected InTx state: c1(txCtx)=%v c1(ctx)=%v c2(txCtx)=%v",
					c1.InTx(txCtx), c1.InTx(ctx), c2.InTx(txCtx))
			}
			// Nested PropagationRequired joins c1's outer tx.
			if err := c1.WithinTx(txCtx, func(innerCtx context.Context) error {
				_, err := c1.Insert(Users).
					Set(Users.TenantID, tid).
					Set(Users.Email, "req-inner@s38.test").
					Set(Users.Name, "ReqInner").
					Exec(innerCtx)
				return err
			}); err != nil {
				return err
			}
			// On PG/MySQL, c2 with txCtx runs outside c1's transaction and commits independently!
			if !env.IsSQLite() {
				if _, err := c2.Insert(AuditLogs).
					Set(AuditLogs.TenantID, tid).
					Set(AuditLogs.Action, "c2_outside_tx").
					Set(AuditLogs.EntityType, "tenant").
					Set(AuditLogs.EntityID, tid).
					Exec(txCtx); err != nil {
					return fmt.Errorf("c2 insert while c1 in tx: %w", err)
				}
			}
			return errForced
		})
		if !errors.Is(err, errForced) {
			t.Fatalf("c1 WithinTx err = %v, want %v", err, errForced)
		}

		innerUserCnt, err := env.Client.SelectCol(deform.CountAll()).From(Users).
			Where(Users.Email.Eq("req-inner@s38.test")).One(ctx)
		if err != nil || innerUserCnt != 0 {
			t.Fatalf("PropagationRequired user survived outer rollback: cnt=%d err=%v", innerUserCnt, err)
		}
		if !env.IsSQLite() {
			c2AuditCnt, err := env.Client.SelectCol(deform.CountAll()).From(AuditLogs).
				Where(AuditLogs.Action.Eq("c2_outside_tx")).One(ctx)
			if err != nil || c2AuditCnt != 1 {
				t.Fatalf("independent c2 audit log count = (%d, %v), want 1", c2AuditCnt, err)
			}
		}

		// 2. PropagationRequiresNew: survives outer rollback on PG & MySQL; surfaces F14 SQLITE_BUSY on SQLite.
		var requiresNewErr error
		outerErr := c1.WithinTx(ctx, func(txCtx context.Context) error {
			if _, err := c1.Insert(Tenants).Set(Tenants.Slug, "s38-outer-rb").Set(Tenants.Name, "OuterRB").Exec(txCtx); err != nil {
				return err
			}
			requiresNewErr = c1.WithinTx(deform.DetachTx(txCtx), func(newTxCtx context.Context) error {
				_, err := c1.Insert(Tenants).Set(Tenants.Slug, "s38-requires-new").Set(Tenants.Name, "ReqNew").Exec(newTxCtx)
				return err
			})
			if requiresNewErr != nil {
				return errors.Join(errForced, requiresNewErr)
			}
			return errForced
		})
		if outerErr == nil {
			t.Fatalf("expected outer rollback error")
		}

		outerCnt, err := env.Client.SelectCol(deform.CountAll()).From(Tenants).Where(Tenants.Slug.Eq("s38-outer-rb")).One(ctx)
		if err != nil || outerCnt != 0 {
			t.Fatalf("outer rolled-back tenant count = (%d, %v), want 0", outerCnt, err)
		}

		if env.IsSQLite() {
			// F14 Probe: SQLite single-writer lock cannot accommodate concurrent PropagationRequiresNew write tx.
			if !grpBIsSQLiteBusy(requiresNewErr) {
				t.Fatalf("sqlite F14 expected SQLITE_BUSY on nested write PropagationRequiresNew, got: %v", requiresNewErr)
			}
			t.Logf("sqlite F14 observed expected SQLITE_BUSY on PropagationRequiresNew writer: %v", requiresNewErr)
		} else {
			if requiresNewErr != nil {
				t.Fatalf("%s PropagationRequiresNew failed: %v", env.Kind, requiresNewErr)
			}
			newCnt, err := env.Client.SelectCol(deform.CountAll()).From(Tenants).Where(Tenants.Slug.Eq("s38-requires-new")).One(ctx)
			if err != nil || newCnt != 1 {
				t.Fatalf("%s PropagationRequiresNew tenant count = (%d, %v), want 1", env.Kind, newCnt, err)
			}
		}
	})
}

// TestE2E_S39_NestedSavepointsAndPG25P02Recovery tests PropagationNested savepoints,
// PostgreSQL 25P02 recovery after unique constraint failure, multi-level nested savepoints,
// outer rollback undoing committed savepoints, and probes F14 (RELEASE SAVEPOINT context cancel).
func TestE2E_S39_NestedSavepointsAndPG25P02Recovery(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s39-t", "S39 Tenant")
		grpBInsertUser(t, env, tid, "alice@s39.test", "Alice", 100)

		// 1. Recoverable inner unique constraint violation (PG 25P02 recovery) + multi-level savepoints.
		err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			// Step A: Insert Bob on outer tx.
			if _, err := env.Client.Insert(Users).
				Set(Users.TenantID, tid).
				Set(Users.Email, "bob@s39.test").
				Set(Users.Name, "Bob").
				Exec(txCtx); err != nil {
				return err
			}

			// Step B (sp_1): Trigger duplicate unique constraint on alice@s39.test -> rollback savepoint!
			sp1Err := env.Client.Savepoint(txCtx, func(spCtx context.Context) error {
				_, err := env.Client.Insert(Users).
					Set(Users.TenantID, tid).
					Set(Users.Email, "alice@s39.test").
					Set(Users.Name, "DupAlice").
					Exec(spCtx)
				return err
			})
			if sp1Err == nil {
				return errors.New("expected duplicate email error in sp_1")
			}

			// Step C (sp_2 containing sp_3): sp_2 inserts Carol, sp_3 fails and rolls back, sp_2 commits!
			return env.Client.Savepoint(txCtx, func(sp2Ctx context.Context) error {
				if _, err := env.Client.Insert(Users).
					Set(Users.TenantID, tid).
					Set(Users.Email, "carol@s39.test").
					Set(Users.Name, "Carol").
					Exec(sp2Ctx); err != nil {
					return err
				}
				sp3Err := env.Client.Savepoint(sp2Ctx, func(sp3Ctx context.Context) error {
					_, err := env.Client.Insert(Users).
						Set(Users.TenantID, tid).
						Set(Users.Email, "alice@s39.test").
						Set(Users.Name, "DupAlice3").
						Exec(sp3Ctx)
					return err
				})
				if sp3Err == nil {
					return errors.New("expected duplicate email error in sp_3")
				}
				return nil
			})
		})
		if err != nil {
			t.Fatalf("outer tx with savepoint recovery failed: %v", err)
		}

		emails, err := env.Client.SelectCol(Users.Email).
			From(Users).
			Where(Users.TenantID.Eq(tid)).
			OrderBy(Users.Email.Asc()).
			All(ctx)
		if err != nil || len(emails) != 3 || emails[0] != "alice@s39.test" || emails[1] != "bob@s39.test" || emails[2] != "carol@s39.test" {
			t.Fatalf("emails after savepoint recovery = (%v, %v), want [alice bob carol]", emails, err)
		}

		// 2. Outer rollback must undo a successfully released inner savepoint.
		errOuter := errors.New("outer abort")
		err = env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			if err := env.Client.Savepoint(txCtx, func(spCtx context.Context) error {
				_, err := env.Client.Insert(Users).
					Set(Users.TenantID, tid).
					Set(Users.Email, "dave@s39.test").
					Set(Users.Name, "Dave").
					Exec(spCtx)
				return err
			}); err != nil {
				return err
			}
			return errOuter
		})
		if !errors.Is(err, errOuter) {
			t.Fatalf("outer abort err = %v, want %v", err, errOuter)
		}
		daveCnt, err := env.Client.SelectCol(deform.CountAll()).From(Users).Where(Users.Email.Eq("dave@s39.test")).One(ctx)
		if err != nil || daveCnt != 0 {
			t.Fatalf("dave count after outer rollback = (%d, %v), want 0", daveCnt, err)
		}

		// 3. v2 Dirty-Write Guard: when child savepoint context is canceled before returning nil
		// while outer tx context remains valid, Savepoint rolls back & releases via bounded cleanup context
		// and returns context.Canceled, leaving zero dirty rows while outer tx commits cleanly.
		t.Run("F14_dirty_write_guard_on_canceled_child_ctx", func(t *testing.T) {
			err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
				spParentCtx, cancelSP := context.WithCancel(txCtx)
				defer cancelSP()
				spErr := env.Client.Savepoint(spParentCtx, func(spCtx context.Context) error {
					if _, err := env.Client.Insert(Users).
						Set(Users.TenantID, tid).
						Set(Users.Email, "sp-cancel-release@s39.test").
						Set(Users.Name, "SPCancelRelease").
						Exec(spCtx); err != nil {
						return err
					}
					cancelSP() // child savepoint ctx canceled; callback swallows error and returns nil
					return nil
				})
				if !errors.Is(spErr, context.Canceled) {
					return fmt.Errorf("%s expected context.Canceled on canceled savepoint, got %v", env.Kind, spErr)
				}
				return nil
			})
			if err != nil {
				t.Fatalf("%s outer tx failed after canceled child savepoint: %v", env.Kind, err)
			}
			dirtyCnt, err := env.Client.SelectCol(deform.CountAll()).From(Users).Where(Users.Email.Eq("sp-cancel-release@s39.test")).One(ctx)
			if err != nil || dirtyCnt != 0 {
				t.Fatalf("%s dirty row survived canceled savepoint: cnt=%d err=%v", env.Kind, dirtyCnt, err)
			}
		})
	})
}
