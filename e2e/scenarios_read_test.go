package e2e

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/sqlite"
)

func readA_insertTenant(t *testing.T, ctx context.Context, env *TargetEnv, slug, name string) int64 {
	t.Helper()
	q := env.Client.Insert(Tenants).
		Set(Tenants.Slug, slug).
		Set(Tenants.Name, name)
	if env.SupportsReturning {
		id, err := q.ReturningCol(Tenants.ID).One(ctx)
		if err != nil {
			t.Fatalf("%s insert tenant %q: %v", env.Kind, slug, err)
		}
		return id
	}
	res, err := q.Exec(ctx)
	if err != nil {
		t.Fatalf("%s insert tenant %q: %v", env.Kind, slug, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("%s tenant LastInsertId %q: %v", env.Kind, slug, err)
	}
	return id
}

func readA_execInsertID(t *testing.T, ctx context.Context, env *TargetEnv, q *deform.InsertQuery, idCol deform.Col[int64], label string) int64 {
	t.Helper()
	if env.SupportsReturning {
		id, err := q.ReturningCol(idCol).One(ctx)
		if err != nil {
			t.Fatalf("%s insert %s returning: %v", env.Kind, label, err)
		}
		return id
	}
	res, err := q.Exec(ctx)
	if err != nil {
		t.Fatalf("%s insert %s exec: %v", env.Kind, label, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("%s insert %s LastInsertId: %v", env.Kind, label, err)
	}
	return id
}

func readA_insertUser(t *testing.T, ctx context.Context, env *TargetEnv, tenantID int64, email, name string, bal int64, status string, bio *string, score *float64, mgrID *int64) int64 {
	t.Helper()
	q := env.Client.Insert(Users).
		Set(Users.TenantID, tenantID).
		Set(Users.Email, email).
		Set(Users.Name, name).
		Set(Users.Balance, bal)
	if status != "" {
		q = q.Set(Users.Status, status)
	}
	if bio != nil {
		q = q.Set(Users.Bio, *bio)
	} else {
		q = q.SetNull(Users.Bio)
	}
	if score != nil {
		q = q.Set(Users.Score, *score)
	} else {
		q = q.SetNull(Users.Score)
	}
	if mgrID != nil {
		q = q.Set(Users.ManagerID, *mgrID)
	} else {
		q = q.SetNull(Users.ManagerID)
	}
	return readA_execInsertID(t, ctx, env, q, Users.ID, "user "+email)
}

func readA_insertCategory(t *testing.T, ctx context.Context, env *TargetEnv, tenantID int64, parentID *int64, slug, name string, depth int64) int64 {
	t.Helper()
	q := env.Client.Insert(Categories).
		Set(Categories.TenantID, tenantID).
		Set(Categories.Slug, slug).
		Set(Categories.Name, name).
		Set(Categories.Depth, depth)
	if parentID != nil {
		q = q.Set(Categories.ParentID, *parentID)
	} else {
		q = q.SetNull(Categories.ParentID)
	}
	return readA_execInsertID(t, ctx, env, q, Categories.ID, "category "+slug)
}

func readA_insertProduct(t *testing.T, ctx context.Context, env *TargetEnv, tenantID int64, catID *int64, sku, name string, price int64) int64 {
	t.Helper()
	q := env.Client.Insert(Products).
		Set(Products.TenantID, tenantID).
		Set(Products.SKU, sku).
		Set(Products.Name, name).
		Set(Products.Price, price)
	if catID != nil {
		q = q.Set(Products.CategoryID, *catID)
	} else {
		q = q.SetNull(Products.CategoryID)
	}
	return readA_execInsertID(t, ctx, env, q, Products.ID, "product "+sku)
}

func readA_insertOrder(t *testing.T, ctx context.Context, env *TargetEnv, tenantID, userID int64, orderNo, status string, total int64, placedAt *time.Time) int64 {
	t.Helper()
	q := env.Client.Insert(Orders).
		Set(Orders.TenantID, tenantID).
		Set(Orders.UserID, userID).
		Set(Orders.OrderNo, orderNo).
		Set(Orders.Status, status).
		Set(Orders.Total, total)
	if placedAt != nil {
		q = q.Set(Orders.PlacedAt, *placedAt)
	}
	return readA_execInsertID(t, ctx, env, q, Orders.ID, "order "+orderNo)
}

// S01 — Basic & Multi-Shape SELECT Projections (Select, SelectCol, Select2..5) + Ordering
func TestE2E_S01_SelectProjectionsOrderingAndTuples(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s01-acme", "S01 Acme")

		u1 := readA_insertUser(t, ctx, env, tid, "u1@test", "User One", 100, "active", nil, nil, nil)
		u2 := readA_insertUser(t, ctx, env, tid, "u2@test", "User Two", 300, "active", nil, nil, nil)
		u3 := readA_insertUser(t, ctx, env, tid, "u3@test", "User Three", 300, "active", nil, nil, nil)
		u4 := readA_insertUser(t, ctx, env, tid, "u4@test", "User Four", 50, "active", nil, nil, nil)

		type userSummary struct {
			ID   int64
			Name string
			Bal  int64
		}
		rows, err := env.Client.Select(func(r *deform.Row) userSummary {
			return userSummary{
				ID:   r.Get(Users.ID),
				Name: r.Get(Users.Name),
				Bal:  r.Get(Users.Balance),
			}
		}).From(Users).Where(Users.TenantID.Eq(tid)).OrderBy(Users.Balance.Desc(), Users.ID.Asc()).All(ctx)
		if err != nil {
			t.Fatalf("Select All: %v", err)
		}
		wantOrder := []userSummary{
			{ID: u2, Name: "User Two", Bal: 300},
			{ID: u3, Name: "User Three", Bal: 300},
			{ID: u1, Name: "User One", Bal: 100},
			{ID: u4, Name: "User Four", Bal: 50},
		}
		if !slices.Equal(rows, wantOrder) {
			t.Fatalf("ordered rows = %+v, want %+v", rows, wantOrder)
		}

		pagedEmails, err := env.Client.SelectCol(Users.Email).
			From(Users).
			Where(Users.TenantID.Eq(tid)).
			OrderBy(Users.ID.Asc()).
			Limit(2).
			Offset(1).
			All(ctx)
		if err != nil {
			t.Fatalf("SelectCol Limit/Offset: %v", err)
		}
		wantEmails := []string{"u2@test", "u3@test"}
		if !slices.Equal(pagedEmails, wantEmails) {
			t.Fatalf("pagedEmails = %v, want %v", pagedEmails, wantEmails)
		}

		// Select2, Select3.OneValues, Select4, Select5.Unpack
		t2, err := env.Client.Select2(Users.ID, Users.Email).From(Users).Where(Users.Email.Eq("u1@test")).One(ctx)
		if err != nil || t2.V1 != u1 || t2.V2 != "u1@test" {
			t.Fatalf("Select2 One = (%+v, %v), want (%d, u1@test)", t2, err, u1)
		}

		vID, vEmail, vBal, err := env.Client.Select3(Users.ID, Users.Email, Users.Balance).
			From(Users).Where(Users.Email.Eq("u1@test")).OneValues(ctx)
		if err != nil || vID != u1 || vEmail != "u1@test" || vBal != 100 {
			t.Fatalf("Select3 OneValues = (%d, %q, %d, %v)", vID, vEmail, vBal, err)
		}

		t4, err := env.Client.Select4(Users.ID, Users.TenantID, Users.Email, Users.Balance).
			From(Users).Where(Users.Email.Eq("u1@test")).One(ctx)
		if err != nil {
			t.Fatalf("Select4 One: %v", err)
		}
		a4, b4, c4, d4 := t4.Unpack()
		if a4 != u1 || b4 != tid || c4 != "u1@test" || d4 != 100 {
			t.Fatalf("Select4 Unpack = (%d, %d, %q, %d)", a4, b4, c4, d4)
		}

		t5, err := env.Client.Select5(Users.ID, Users.TenantID, Users.Email, Users.Name, Users.Balance).
			From(Users).Where(Users.Email.Eq("u1@test")).One(ctx)
		if err != nil {
			t.Fatalf("Select5 One: %v", err)
		}
		p1, p2, p3, p4, p5 := t5.Unpack()
		if p1 != u1 || p2 != tid || p3 != "u1@test" || p4 != "User One" || p5 != 100 {
			t.Fatalf("Select5 Unpack = (%d, %d, %q, %q, %d)", p1, p2, p3, p4, p5)
		}

		// Exercise >8 columns (exceeding inlineScanCols=8 in row.go).
		type wideUser struct {
			ID        int64
			TenantID  int64
			Email     string
			Name      string
			Status    string
			Balance   int64
			Version   int64
			Bio       *string
			Score     *float64
			CreatedAt time.Time
		}
		wideRows, err := env.Client.Select(func(r *deform.Row) wideUser {
			return wideUser{
				ID:        r.Get(Users.ID),
				TenantID:  r.Get(Users.TenantID),
				Email:     r.Get(Users.Email),
				Name:      r.Get(Users.Name),
				Status:    r.Get(Users.Status),
				Balance:   r.Get(Users.Balance),
				Version:   r.Get(Users.Version),
				Bio:       r.GetPtr(Users.Bio),
				Score:     r.GetPtr(Users.Score),
				CreatedAt: r.Get(Users.CreatedAt),
			}
		}).From(Users).Where(Users.TenantID.Eq(tid)).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil || len(wideRows) != 4 {
			t.Fatalf("wide 10-col Select = (len=%d, %v), want 4", len(wideRows), err)
		}
		if wideRows[0].ID != u1 || wideRows[0].Version != 1 || wideRows[0].CreatedAt.IsZero() {
			t.Fatalf("unexpected wideRows[0]: %+v", wideRows[0])
		}
	})
}

// S02 — NULL vs Zero-Value Fidelity (NullCol, GetPtr, GetNull, Coalesce, NullIf, IsDistinctFrom, EqOpt)
func TestE2E_S02_NullVsZeroValueFidelity(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s02-acme", "S02 Acme")

		emptyStr := ""
		zeroScore := 0.0
		hiStr := "hi"
		hiScore := 9.5

		uA := readA_insertUser(t, ctx, env, tid, "a@test", "User A", 0, "active", nil, nil, nil)
		uB := readA_insertUser(t, ctx, env, tid, "b@test", "User B", 0, "pending", &emptyStr, &zeroScore, nil)
		uC := readA_insertUser(t, ctx, env, tid, "c@test", "User C", 10, "active", &hiStr, &hiScore, nil)

		type rowView struct {
			ID          int64
			Bio         *string
			Score       sql.Null[float64]
			CoalesceBio string
			NullIfBio   *string
		}
		rows, err := env.Client.Select(func(r *deform.Row) rowView {
			return rowView{
				ID:          r.Get(Users.ID),
				Bio:         r.GetPtr(Users.Bio),
				Score:       r.GetNull(Users.Score),
				CoalesceBio: r.Get(deform.CoalesceVal(Users.Bio, "n/a")),
				NullIfBio:   r.GetPtr(deform.NullIf(Users.Bio, deform.Val(""))),
			}
		}).From(Users).Where(Users.TenantID.Eq(tid)).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil {
			t.Fatalf("select null/zero rows: %v", err)
		}
		if len(rows) != 3 {
			t.Fatalf("got %d rows, want 3", len(rows))
		}

		// User A: SQL NULL vs Go zero
		if rows[0].ID != uA || rows[0].Bio != nil || rows[0].Score.Valid || rows[0].CoalesceBio != "n/a" || rows[0].NullIfBio != nil {
			t.Fatalf("User A mismatch: %+v", rows[0])
		}
		// User B: empty string "" and 0.0 must remain non-null, while NullIf("", "") becomes NULL
		if rows[1].ID != uB || rows[1].Bio == nil || *rows[1].Bio != "" || !rows[1].Score.Valid || rows[1].Score.V != 0.0 || rows[1].CoalesceBio != "" || rows[1].NullIfBio != nil {
			t.Fatalf("User B mismatch: %+v", rows[1])
		}
		// User C: populated
		if rows[2].ID != uC || rows[2].Bio == nil || *rows[2].Bio != "hi" || !rows[2].Score.Valid || rows[2].Score.V != 9.5 || rows[2].CoalesceBio != "hi" || rows[2].NullIfBio == nil || *rows[2].NullIfBio != "hi" {
			t.Fatalf("User C mismatch: %+v", rows[2])
		}

		// IsDistinctFrom("") must match NULL (User A) AND "hi" (User C), excluding "" (User B).
		distinctIDs, err := env.Client.SelectCol(Users.ID).
			From(Users).
			Where(Users.TenantID.Eq(tid), Users.Bio.IsDistinctFrom("")).
			OrderBy(Users.ID.Asc()).
			All(ctx)
		if err != nil {
			t.Fatalf("IsDistinctFrom: %v", err)
		}
		if !slices.Equal(distinctIDs, []int64{uA, uC}) {
			t.Fatalf("IsDistinctFrom('') = %v, want [%d, %d]", distinctIDs, uA, uC)
		}

		// IsNotDistinctFrom("") must match ONLY User B.
		notDistinctIDs, err := env.Client.SelectCol(Users.ID).
			From(Users).
			Where(Users.TenantID.Eq(tid), Users.Bio.IsNotDistinctFrom("")).
			OrderBy(Users.ID.Asc()).
			All(ctx)
		if err != nil {
			t.Fatalf("IsNotDistinctFrom: %v", err)
		}
		if !slices.Equal(notDistinctIDs, []int64{uB}) {
			t.Fatalf("IsNotDistinctFrom('') = %v, want [%d]", notDistinctIDs, uB)
		}

		// EqOpt(nil) is a NoOpCond, whereas EqOpt(&0) filters Balance == 0.
		zeroBal := int64(0)
		optIDs, err := env.Client.SelectCol(Users.ID).
			From(Users).
			Where(Users.TenantID.Eq(tid), Users.Status.EqOpt(nil), Users.Balance.EqOpt(&zeroBal)).
			OrderBy(Users.ID.Asc()).
			All(ctx)
		if err != nil {
			t.Fatalf("EqOpt: %v", err)
		}
		if !slices.Equal(optIDs, []int64{uA, uB}) {
			t.Fatalf("EqOpt(nil, &0) = %v, want [%d, %d]", optIDs, uA, uB)
		}
	})
}

// S03 — Empty In() / NotIn() Slice Handling & Subquery InSub / NotInSub (F12 probe)
func TestE2E_S03_EmptyInAndNotInSubqueries(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s03-acme", "S03 Acme")

		u1 := readA_insertUser(t, ctx, env, tid, "m1@test", "Mgr1", 0, "active", nil, nil, nil)
		u2 := readA_insertUser(t, ctx, env, tid, "m2@test", "Emp2", 0, "active", nil, nil, &u1)
		u3 := readA_insertUser(t, ctx, env, tid, "m3@test", "Emp3", 0, "active", nil, nil, &u2)

		// Empty In() -> 1 = 0, returns 0 rows cleanly.
		emptyIn, err := env.Client.SelectCol(Users.ID).
			From(Users).
			Where(Users.TenantID.Eq(tid), Users.ID.In([]int64{}...)).
			All(ctx)
		if err != nil {
			t.Fatalf("empty In(): %v", err)
		}
		if len(emptyIn) != 0 {
			t.Fatalf("empty In() returned %v, want []", emptyIn)
		}

		// Empty NotIn() -> 1 = 1, returns all 3 rows.
		emptyNotIn, err := env.Client.SelectCol(Users.ID).
			From(Users).
			Where(Users.TenantID.Eq(tid), Users.ID.NotIn([]int64{}...)).
			OrderBy(Users.ID.Asc()).
			All(ctx)
		if err != nil {
			t.Fatalf("empty NotIn(): %v", err)
		}
		if !slices.Equal(emptyNotIn, []int64{u1, u2, u3}) {
			t.Fatalf("empty NotIn() = %v, want [%d %d %d]", emptyNotIn, u1, u2, u3)
		}

		// F12 demonstration: NullCol.NotIn() (1=1) includes NULL row u1, whereas NullCol.NotIn(u1) excludes NULL row u1!
		mgrEmptyNotIn, err := env.Client.SelectCol(Users.ID).
			From(Users).
			Where(Users.TenantID.Eq(tid), Users.ManagerID.NotIn([]int64{}...)).
			OrderBy(Users.ID.Asc()).
			All(ctx)
		if err != nil {
			t.Fatalf("NullCol empty NotIn(): %v", err)
		}
		if !slices.Equal(mgrEmptyNotIn, []int64{u1, u2, u3}) {
			t.Fatalf("NullCol empty NotIn() = %v, want all 3 [%d %d %d]", mgrEmptyNotIn, u1, u2, u3)
		}

		mgrNotInU1, err := env.Client.SelectCol(Users.ID).
			From(Users).
			Where(Users.TenantID.Eq(tid), Users.ManagerID.NotIn(u1)).
			OrderBy(Users.ID.Asc()).
			All(ctx)
		if err != nil {
			t.Fatalf("NullCol NotIn(u1): %v", err)
		}
		if !slices.Equal(mgrNotInU1, []int64{u3}) {
			t.Fatalf("NullCol NotIn(u1) = %v, want [%d] (NULL excluded by 3-valued SQL logic)", mgrNotInU1, u3)
		}
		t.Logf("F12 observed: ManagerID.NotIn() returned %v (includes NULL), ManagerID.NotIn(%d) returned %v (excludes NULL)", mgrEmptyNotIn, u1, mgrNotInU1)

		// InSub / NotInSub when Orders has 0 rows.
		ordSub := deform.SelectCol(Orders.UserID).From(Orders).Where(Orders.TenantID.Eq(tid))
		inEmptySub, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tid), Users.ID.InSub(ordSub)).All(ctx)
		if err != nil || len(inEmptySub) != 0 {
			t.Fatalf("InSub(empty) = (%v, %v), want []", inEmptySub, err)
		}
		notInEmptySub, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tid), Users.ID.NotInSub(ordSub)).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil || !slices.Equal(notInEmptySub, []int64{u1, u2, u3}) {
			t.Fatalf("NotInSub(empty) = (%v, %v), want [%d %d %d]", notInEmptySub, err, u1, u2, u3)
		}

		// Seed 1 Order for u1, then verify InSub & NotInSub.
		_ = readA_insertOrder(t, ctx, env, tid, u1, "ORD-S03-1", "paid", 100, nil)
		inSub, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tid), Users.ID.InSub(ordSub)).All(ctx)
		if err != nil || !slices.Equal(inSub, []int64{u1}) {
			t.Fatalf("InSub(1 order) = (%v, %v), want [%d]", inSub, err, u1)
		}
		notInSub, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tid), Users.ID.NotInSub(ordSub)).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil || !slices.Equal(notInSub, []int64{u2, u3}) {
			t.Fatalf("NotInSub(1 order) = (%v, %v), want [%d %d]", notInSub, err, u2, u3)
		}

		// Classic SQL NOT IN (subquery yielding NULL) returns 0 rows.
		if _, err := env.Client.Insert(LedgerEntries).
			Set(LedgerEntries.TenantID, tid).
			Set(LedgerEntries.UserID, u1).
			SetNull(LedgerEntries.OrderID).
			Set(LedgerEntries.Kind, "credit").
			Set(LedgerEntries.Amount, 10).
			Set(LedgerEntries.BalanceAfter, 10).
			Exec(ctx); err != nil {
			t.Fatalf("insert ledger with null order_id: %v", err)
		}
		nullSub := deform.SelectCol(LedgerEntries.OrderID).From(LedgerEntries).Where(LedgerEntries.TenantID.Eq(tid))
		nullTrap, err := env.Client.SelectCol(Orders.ID).From(Orders).Where(Orders.TenantID.Eq(tid), Orders.ID.NotInSub(nullSub)).All(ctx)
		if err != nil || len(nullTrap) != 0 {
			t.Fatalf("NotInSub(with NULL) = (%v, %v), want []", nullTrap, err)
		}
	})
}

// S04 — Large IN (...) Lists & PostgreSQL 65,535 / SQLite Parameter Limit Boundary
func TestE2E_S04_LargeInListAndParameterBoundaries(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s04-acme", "S04 Acme")

		type seedU struct {
			Email string
			Name  string
		}
		items := make([]seedU, 50)
		for i := range items {
			items[i] = seedU{
				Email: fmt.Sprintf("s04-%02d@test", i+1),
				Name:  fmt.Sprintf("User %02d", i+1),
			}
		}
		if _, err := env.Client.InsertBatch(Users, items, func(u seedU, w *deform.RowWriter) {
			w.Set(Users.TenantID, tid)
			w.Set(Users.Email, u.Email)
			w.Set(Users.Name, u.Name)
		}).Exec(ctx); err != nil {
			t.Fatalf("seed 50 users: %v", err)
		}

		allIDs, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tid)).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil || len(allIDs) != 50 {
			t.Fatalf("fetch 50 user IDs = (len=%d, %v)", len(allIDs), err)
		}
		wantHits := []int64{allIDs[0], allIDs[9], allIDs[24], allIDs[39], allIDs[49]}

		// 2,000 IDs (exceeds inSmallNode[8] -> inSliceNode path).
		ids2k := make([]int64, 0, 2000)
		ids2k = append(ids2k, wantHits...)
		for i := range 1995 {
			ids2k = append(ids2k, 100000+int64(i))
		}
		got2k, err := env.Client.SelectCol(Users.ID).
			From(Users).
			Where(Users.TenantID.Eq(tid), Users.ID.In(ids2k...)).
			OrderBy(Users.ID.Asc()).
			All(ctx)
		if err != nil {
			t.Fatalf("2000-element In: %v", err)
		}
		if !slices.Equal(got2k, wantHits) {
			t.Fatalf("2000-element In = %v, want %v", got2k, wantHits)
		}

		// 70,000 IDs (> 65,535 protocol limit on PG & MySQL prepared stmt, > 32,766 on SQLite).
		ids70k := make([]int64, 0, 70000)
		ids70k = append(ids70k, wantHits...)
		for i := range 69995 {
			ids70k = append(ids70k, 200000+int64(i))
		}
		_, err70k := env.Client.SelectCol(Users.ID).
			From(Users).
			Where(Users.ID.In(ids70k...)).
			All(ctx)
		if err70k == nil {
			t.Fatalf("%s 70,000-element In unexpectedly succeeded without parameter-limit error", env.Kind)
		}
		t.Logf("%s 70,000-element In returned expected limit error: %v", env.Kind, err70k)

		// Verify MySQL handles 10,000-element IN cleanly.
		if env.IsMySQL() {
			ids10k := make([]int64, 0, 10000)
			ids10k = append(ids10k, wantHits...)
			for i := range 9995 {
				ids10k = append(ids10k, 300000+int64(i))
			}
			got10k, err := env.Client.SelectCol(Users.ID).
				From(Users).
				Where(Users.ID.In(ids10k...)).
				OrderBy(Users.ID.Asc()).
				All(ctx)
			if err != nil || !slices.Equal(got10k, wantHits) {
				t.Fatalf("mysql 10k In = (%v, %v), want %v", got10k, err, wantHits)
			}
		}

		// Verify PostgreSQL `= ANY($1)` workaround handles 70,000 IDs cleanly.
		if env.IsPostgres() {
			gotAny, err := env.Client.SelectCol(Users.ID).
				From(Users).
				Where(deform.RawCond("? = ANY(?)", Users.ID, ids70k)).
				OrderBy(Users.ID.Asc()).
				All(ctx)
			if err != nil {
				t.Fatalf("postgres = ANY(70k int64): %v", err)
			}
			if !slices.Equal(gotAny, wantHits) {
				t.Fatalf("postgres = ANY(70k) = %v, want %v", gotAny, wantHits)
			}
		}

		// Portable chunked IN workaround across all 4 targets.
		var chunkedHits []int64
		for start := 0; start < len(ids70k); start += 1000 {
			end := min(start+1000, len(ids70k))
			part, err := env.Client.SelectCol(Users.ID).
				From(Users).
				Where(Users.ID.In(ids70k[start:end]...)).
				All(ctx)
			if err != nil {
				t.Fatalf("chunked In [%d:%d]: %v", start, end, err)
			}
			chunkedHits = append(chunkedHits, part...)
		}
		slices.Sort(chunkedHits)
		if !slices.Equal(chunkedHits, wantHits) {
			t.Fatalf("chunked In = %v, want %v", chunkedHits, wantHits)
		}
	})
}

// S05 — LEFT JOIN Nullable Scan Traps (GetPtr vs Get) & Multi-Table Alias Hygiene
func TestE2E_S05_LeftJoinNullableScans(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s05-acme", "S05 Acme")

		u1 := readA_insertUser(t, ctx, env, tid, "alice@test", "Alice", 0, "active", nil, nil, nil)
		u2 := readA_insertUser(t, ctx, env, tid, "bob@test", "Bob", 0, "active", nil, nil, nil)

		pA := readA_insertProduct(t, ctx, env, tid, nil, "SKU-A", "Widget A", 100)
		pB := readA_insertProduct(t, ctx, env, tid, nil, "SKU-B", "Widget B", 200)

		o1 := readA_insertOrder(t, ctx, env, tid, u1, "ORD-1", "paid", 100, nil)
		o2 := readA_insertOrder(t, ctx, env, tid, u1, "ORD-2", "paid", 200, nil)

		for _, oi := range []struct {
			orderID, prodID, qty, price int64
		}{
			{o1, pA, 1, 100},
			{o2, pB, 1, 200},
		} {
			if _, err := env.Client.Insert(OrderItems).
				Set(OrderItems.OrderID, oi.orderID).
				Set(OrderItems.ProductID, oi.prodID).
				Set(OrderItems.Quantity, oi.qty).
				Set(OrderItems.UnitPrice, oi.price).
				Exec(ctx); err != nil {
				t.Fatalf("insert order_item: %v", err)
			}
		}

		type joinRow struct {
			UserID  int64
			Name    string
			OrderID *int64
			OrderNo *string
			SKU     *string
		}
		got, err := env.Client.Select(func(r *deform.Row) joinRow {
			return joinRow{
				UserID:  r.Get(Users.ID),
				Name:    r.Get(Users.Name),
				OrderID: r.GetPtr(Orders.ID),
				OrderNo: r.GetPtr(Orders.OrderNo),
				SKU:     r.GetPtr(Products.SKU),
			}
		}).
			From(Users).
			LeftJoin(Orders, Users.ID.EqCol(Orders.UserID)).
			LeftJoin(OrderItems, Orders.ID.EqCol(OrderItems.OrderID)).
			LeftJoin(Products, OrderItems.ProductID.EqCol(Products.ID)).
			Where(Users.TenantID.Eq(tid)).
			OrderBy(Users.ID.Asc(), Orders.ID.Asc()).
			All(ctx)
		if err != nil {
			t.Fatalf("LeftJoin GetPtr: %v", err)
		}
		if len(got) != 3 {
			t.Fatalf("LeftJoin got %d rows, want 3: %+v", len(got), got)
		}
		if got[0].UserID != u1 || got[0].OrderID == nil || *got[0].OrderID != o1 || got[0].SKU == nil || *got[0].SKU != "SKU-A" {
			t.Fatalf("row 0 mismatch: %+v", got[0])
		}
		if got[1].UserID != u1 || got[1].OrderID == nil || *got[1].OrderID != o2 || got[1].SKU == nil || *got[1].SKU != "SKU-B" {
			t.Fatalf("row 1 mismatch: %+v", got[1])
		}
		if got[2].UserID != u2 || got[2].OrderID != nil || got[2].OrderNo != nil || got[2].SKU != nil {
			t.Fatalf("row 2 (Bob, no orders) expected nil order fields, got: %+v", got[2])
		}

		// Trap query: non-nullable r.Get(Orders.ID) on LEFT JOIN must fail with scan error on NULL row.
		type badRow struct {
			UserID  int64
			OrderID int64
		}
		_, trapErr := env.Client.Select(func(r *deform.Row) badRow {
			return badRow{UserID: r.Get(Users.ID), OrderID: r.Get(Orders.ID)}
		}).
			From(Users).
			LeftJoin(Orders, Users.ID.EqCol(Orders.UserID)).
			Where(Users.TenantID.Eq(tid)).
			OrderBy(Users.ID.Asc()).
			All(ctx)
		if trapErr == nil {
			t.Fatalf("expected scan error when using r.Get(Orders.ID) on LEFT JOIN NULL row, got nil")
		}
	})
}

// S06 — RIGHT JOIN, FULL JOIN, CROSS JOIN & Self-Join with deform.Alias
func TestE2E_S06_RightFullCrossAndSelfJoins(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s06-acme", "S06 Acme")

		ceo := readA_insertUser(t, ctx, env, tid, "ceo@test", "CEO", 0, "active", nil, nil, nil)
		vp := readA_insertUser(t, ctx, env, tid, "vp@test", "VP", 0, "active", nil, nil, &ceo)
		eng := readA_insertUser(t, ctx, env, tid, "eng@test", "Engineer", 0, "active", nil, nil, &vp)

		catWith := readA_insertCategory(t, ctx, env, tid, nil, "cat-with", "CatWithProd", 0)
		_ = readA_insertCategory(t, ctx, env, tid, nil, "cat-empty", "CatEmpty", 0)
		_ = readA_insertProduct(t, ctx, env, tid, &catWith, "SKU-WITH", "WithCat", 10)
		_ = readA_insertProduct(t, ctx, env, tid, nil, "SKU-NO", "NoCat", 20)

		// Self-join with deform.Alias.
		mgr := deform.Alias(Users, "mgr")
		type orgRow struct {
			ID      int64
			Name    string
			MgrName *string
		}
		orgRows, err := env.Client.Select(func(r *deform.Row) orgRow {
			return orgRow{
				ID:      r.Get(Users.ID),
				Name:    r.Get(Users.Name),
				MgrName: r.GetPtr(mgr.Name),
			}
		}).From(Users).LeftJoin(mgr, Users.ManagerID.EqCol(mgr.ID)).Where(Users.TenantID.Eq(tid)).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil {
			t.Fatalf("self-join: %v", err)
		}
		if len(orgRows) != 3 || orgRows[0].ID != ceo || orgRows[0].MgrName != nil ||
			orgRows[1].ID != vp || orgRows[1].MgrName == nil || *orgRows[1].MgrName != "CEO" ||
			orgRows[2].ID != eng || orgRows[2].MgrName == nil || *orgRows[2].MgrName != "VP" {
			t.Fatalf("unexpected self-join org rows: %+v", orgRows)
		}

		// CROSS JOIN.
		crossRows, err := env.Client.Select2(Tenants.Slug, Categories.Slug).
			From(Tenants).
			CrossJoin(Categories).
			Where(Tenants.ID.Eq(tid), Categories.TenantID.Eq(tid)).
			OrderBy(Categories.ID.Asc()).
			All(ctx)
		if err != nil || len(crossRows) != 2 {
			t.Fatalf("CrossJoin = (%+v, %v), want 2 rows", crossRows, err)
		}

		// RIGHT JOIN.
		if env.SupportsRightJoin {
			type rightRow struct {
				SKU     *string
				CatName string
			}
			rRows, err := env.Client.Select(func(r *deform.Row) rightRow {
				return rightRow{SKU: r.GetPtr(Products.SKU), CatName: r.Get(Categories.Name)}
			}).From(Products).RightJoin(Categories, Products.CategoryID.EqCol(Categories.ID)).
				Where(Categories.TenantID.Eq(tid)).
				OrderBy(Categories.ID.Asc()).
				All(ctx)
			if err != nil {
				t.Fatalf("RightJoin: %v", err)
			}
			if len(rRows) != 2 || rRows[0].SKU == nil || *rRows[0].SKU != "SKU-WITH" || rRows[1].SKU != nil || rRows[1].CatName != "CatEmpty" {
				t.Fatalf("unexpected RightJoin rows: %+v", rRows)
			}
		}

		// FULL JOIN.
		type fullRow struct {
			SKU     *string
			CatName *string
		}
		fullQ := env.Client.Select(func(r *deform.Row) fullRow {
			return fullRow{SKU: r.GetPtr(Products.SKU), CatName: r.GetPtr(Categories.Name)}
		}).From(Products).FullJoin(Categories, Products.CategoryID.EqCol(Categories.ID))
		if env.SupportsFullJoin {
			fRows, err := fullQ.All(ctx)
			if err != nil {
				t.Fatalf("FullJoin: %v", err)
			}
			if len(fRows) != 3 {
				t.Fatalf("FullJoin len = %d, want 3: %+v", len(fRows), fRows)
			}
			var sawBoth, sawOnlyProd, sawOnlyCat bool
			for _, fr := range fRows {
				switch {
				case fr.SKU != nil && fr.CatName != nil && *fr.SKU == "SKU-WITH" && *fr.CatName == "CatWithProd":
					sawBoth = true
				case fr.SKU != nil && fr.CatName == nil && *fr.SKU == "SKU-NO":
					sawOnlyProd = true
				case fr.SKU == nil && fr.CatName != nil && *fr.CatName == "CatEmpty":
					sawOnlyCat = true
				}
			}
			if !sawBoth || !sawOnlyProd || !sawOnlyCat {
				t.Fatalf("FullJoin missing expected row variant: %+v", fRows)
			}
		} else {
			if _, _, err := fullQ.ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("FullJoin ToSQL err = %v, want ErrUnsupportedByDialect", err)
			}
			if _, err := fullQ.All(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("FullJoin All err = %v, want ErrUnsupportedByDialect", err)
			}
		}
	})
}

// S07 — Multi-Schema Qualification (Meta, WithSchema, InSchema, Collision Disambiguation)
func TestE2E_S07_MultiSchemaQualificationAndCollision(t *testing.T) {
	type s07Item struct {
		ID    int64
		Label string
	}
	auditItems := deform.NewTable(struct {
		deform.Meta `table:"audit_items"`
		ID          deform.Col[int64]  `db:"id,pk"`
		Label       deform.Col[string] `db:"label"`
	}{})

	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s07-acme", "S07 Acme")
		uid := readA_insertUser(t, ctx, env, tid, "s07@test", "S07 User", 0, "active", nil, nil, nil)

		if _, err := env.Client.Insert(Sessions).
			Set(Sessions.UserID, uid).
			Set(Sessions.Token, "tok-main-s07").
			Set(Sessions.ExpiresAt, time.Now().UTC().Add(time.Hour)).
			Exec(ctx); err != nil {
			t.Fatalf("insert session: %v", err)
		}

		sessQ := env.Client.Select2(Users.Email, Sessions.Token).
			From(Sessions).
			Join(Users, Sessions.UserID.EqCol(Users.ID)).
			Where(Users.ID.Eq(uid))
		sqlStr, _, err := sessQ.ToSQL()
		if err != nil {
			t.Fatalf("Sessions join ToSQL: %v", err)
		}
		if env.SupportsSchema {
			if !strings.Contains(sqlStr, `"auth"."sessions"`) {
				t.Fatalf("PG SQL missing auth.sessions qualifier: %s", sqlStr)
			}
		} else if env.IsMySQL() {
			if strings.Contains(sqlStr, "`auth`.") {
				t.Fatalf("MySQL default SchemaIgnore should omit auth schema: %s", sqlStr)
			}
		}
		gotSess, err := sessQ.One(ctx)
		if err != nil || gotSess.V1 != "s07@test" || gotSess.V2 != "tok-main-s07" {
			t.Fatalf("Sessions join One = (%+v, %v)", gotSess, err)
		}

		switch {
		case env.IsPostgres():
			env.ExecRawDDL(t, `CREATE SCHEMA IF NOT EXISTS tenant_x`)
			t.Cleanup(func() {
				cCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				if env.PGXPool != nil {
					_, _ = env.PGXPool.Exec(cCtx, `DROP SCHEMA IF EXISTS tenant_x CASCADE`)
				} else if env.SQLDB != nil {
					_, _ = env.SQLDB.ExecContext(cCtx, `DROP SCHEMA IF EXISTS tenant_x CASCADE`)
				}
			})
			env.ExecRawDDL(t, `CREATE TABLE IF NOT EXISTS tenant_x.audit_items (id BIGINT PRIMARY KEY, label TEXT NOT NULL)`)
			env.CleanupDropTable(t, "tenant_x.audit_items")
			env.ExecRawDDL(t, `CREATE TABLE IF NOT EXISTS public.audit_items (id BIGINT PRIMARY KEY, label TEXT NOT NULL)`)
			env.CleanupDropTable(t, "public.audit_items")

			env.ExecRaw(t, `DELETE FROM tenant_x.audit_items`)
			env.ExecRaw(t, `DELETE FROM public.audit_items`)
			env.ExecRaw(t, `INSERT INTO tenant_x.audit_items (id, label) VALUES (1, 'tx-only')`)
			env.ExecRaw(t, `INSERT INTO public.audit_items (id, label) VALUES (1, 'pub-one'), (2, 'pub-two')`)

			clientX := env.Client.WithSchema("tenant_x")
			txVal, err := clientX.SelectCol(auditItems.Label).From(auditItems).Where(auditItems.ID.Eq(1)).One(ctx)
			if err != nil || txVal != "tx-only" {
				t.Fatalf("WithSchema(tenant_x) = (%q, %v), want tx-only", txVal, err)
			}
			// Explicit InSchema overrides WithSchema.
			pubItems := deform.InSchema(auditItems, "public")
			pubVal, err := clientX.SelectCol(pubItems.Label).From(pubItems).Where(pubItems.ID.Eq(1)).One(ctx)
			if err != nil || pubVal != "pub-one" {
				t.Fatalf("InSchema(public) over WithSchema(tenant_x) = (%q, %v), want pub-one", pubVal, err)
			}
			// Static Meta schema (auth.sessions) is overridden by WithSchema("tenant_x"),
			// while explicit InSchema(Sessions, "auth") takes highest precedence.
			txSessSQL, _, err := clientX.SelectCol(Sessions.Token).From(Sessions).Where(Sessions.UserID.Eq(uid)).ToSQL()
			if err != nil || !strings.Contains(txSessSQL, `"tenant_x"."sessions"`) {
				t.Fatalf("clientX Sessions SQL = (%q, %v), expected WithSchema tenant_x.sessions", txSessSQL, err)
			}
			authSess := deform.InSchema(Sessions, "auth")
			authTok, err := clientX.SelectCol(authSess.Token).From(authSess).Where(authSess.UserID.Eq(uid)).One(ctx)
			if err != nil || authTok != "tok-main-s07" {
				t.Fatalf("clientX InSchema(Sessions, auth) = (%q, %v), want tok-main-s07", authTok, err)
			}

			// Correlated Exists collision disambiguation: tenant_x.audit_items vs public.audit_items.
			txItems := deform.InSchema(auditItems, "tenant_x")
			corrQ := env.Client.Select(func(r *deform.Row) s07Item {
				return s07Item{ID: r.Get(txItems.ID), Label: r.Get(txItems.Label)}
			}).From(txItems).Where(deform.Exists(
				deform.SubSelectOne().From(pubItems).Where(pubItems.ID.EqCol(txItems.ID)),
			))
			corrSQL, _, err := corrQ.ToSQL()
			if err != nil {
				t.Fatalf("correlated collision ToSQL: %v", err)
			}
			if !strings.Contains(corrSQL, `"tenant_x"."audit_items"`) || !strings.Contains(corrSQL, `"public"."audit_items"`) {
				t.Fatalf("correlated collision SQL missing qualified disambiguation: %s", corrSQL)
			}
			corrRows, err := corrQ.All(ctx)
			if err != nil || len(corrRows) != 1 || corrRows[0] != (s07Item{ID: 1, Label: "tx-only"}) {
				t.Fatalf("correlated collision rows = (%+v, %v)", corrRows, err)
			}

			// RegisterTable detects cross-schema table name collision and schema-qualifies
			// both tables' columns, allowing unaliased cross-schema FROM+JOIN on PG!
			// (Same-schema self-join without Alias still fails with PG 42712.)
			crossSchemaID, err := env.Client.SelectCol(txItems.ID).From(txItems).Join(pubItems, txItems.ID.EqCol(pubItems.ID)).One(ctx)
			if err != nil || crossSchemaID != 1 {
				t.Fatalf("unaliased cross-schema same-table JOIN = (%d, %v), want 1", crossSchemaID, err)
			}
			if _, selfErr := env.Client.SelectCol(pubItems.ID).From(pubItems).Join(pubItems, pubItems.ID.EqCol(pubItems.ID)).All(ctx); selfErr == nil {
				t.Fatalf("expected PG 42712 error on unaliased same-schema self-JOIN")
			}
			pubAlias := deform.Alias(pubItems, "p")
			aliasedID, err := env.Client.SelectCol(txItems.ID).From(txItems).Join(pubAlias, txItems.ID.EqCol(pubAlias.ID)).One(ctx)
			if err != nil || aliasedID != 1 {
				t.Fatalf("aliased cross-schema join = (%d, %v), want 1", aliasedID, err)
			}

		case env.IsMySQL():
			env.ExecRawDDL(t, `CREATE TABLE IF NOT EXISTS auth_audit_items (id BIGINT PRIMARY KEY, label VARCHAR(64) NOT NULL)`)
			env.CleanupDropTable(t, "auth_audit_items")
			env.ExecRaw(t, `DELETE FROM auth_audit_items`)
			env.ExecRaw(t, `INSERT INTO auth_audit_items (id, label) VALUES (1, 'prefix-ok')`)

			prefClient := env.NewClientWithDialect(mysql.New(mysql.WithSchemaMode(mysql.SchemaAsPrefix)))
			authItems := deform.InSchema(auditItems, "auth")
			prefLabel, err := prefClient.SelectCol(authItems.Label).From(authItems).Where(authItems.ID.Eq(1)).One(ctx)
			if err != nil || prefLabel != "prefix-ok" {
				t.Fatalf("MySQL SchemaAsPrefix = (%q, %v), want prefix-ok", prefLabel, err)
			}

			dbClient := env.NewClientWithDialect(mysql.New(mysql.WithSchemaMode(mysql.SchemaAsDatabase)))
			dbSess := deform.InSchema(Sessions, "deform_e2e")
			dbTok, err := dbClient.SelectCol(dbSess.Token).From(dbSess).Where(dbSess.UserID.Eq(uid)).One(ctx)
			if err != nil || dbTok != "tok-main-s07" {
				t.Fatalf("MySQL SchemaAsDatabase = (%q, %v), want tok-main-s07", dbTok, err)
			}

		case env.IsSQLite():
			// SQLite ATTACH DATABASE is per-connection, so use a dedicated 1-conn SQLite handle.
			mainPath := filepath.Join(t.TempDir(), "main.sqlite")
			authPath := filepath.Join(t.TempDir(), "auth.sqlite")

			openOne := func(p string) *sql.DB {
				u := url.URL{Scheme: "file", Path: filepath.ToSlash(p)}
				db, err := sql.Open("sqlite", u.String())
				if err != nil {
					t.Fatalf("open sqlite %s: %v", p, err)
				}
				db.SetMaxOpenConns(1)
				t.Cleanup(func() { _ = db.Close() })
				return db
			}

			authDB := openOne(authPath)
			if _, err := authDB.ExecContext(ctx, `CREATE TABLE sessions (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL, token TEXT NOT NULL, ip_address TEXT, user_agent TEXT, expires_at DATETIME NOT NULL, revoked_at DATETIME, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`); err != nil {
				t.Fatalf("create auth.sqlite sessions: %v", err)
			}
			if _, err := authDB.ExecContext(ctx, `INSERT INTO sessions (user_id, token, expires_at) VALUES (1, 'tok-attached-s07', '2030-01-01 00:00:00')`); err != nil {
				t.Fatalf("insert auth.sqlite session: %v", err)
			}
			_ = authDB.Close()

			mainDB := openOne(mainPath)
			if _, err := mainDB.ExecContext(ctx, `CREATE TABLE sessions (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL, token TEXT NOT NULL, ip_address TEXT, user_agent TEXT, expires_at DATETIME NOT NULL, revoked_at DATETIME, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`); err != nil {
				t.Fatalf("create main.sqlite sessions: %v", err)
			}
			if _, err := mainDB.ExecContext(ctx, `INSERT INTO sessions (user_id, token, expires_at) VALUES (1, 'tok-main-only', '2030-01-01 00:00:00')`); err != nil {
				t.Fatalf("insert main.sqlite session: %v", err)
			}
			if _, err := mainDB.ExecContext(ctx, `ATTACH DATABASE ? AS auth`, authPath); err != nil {
				t.Fatalf("ATTACH DATABASE auth: %v", err)
			}
			t.Cleanup(func() { _, _ = mainDB.ExecContext(context.Background(), `DETACH DATABASE auth`) })

			ignClient := deform.NewSQLClient(mainDB, sqlite.New())
			mainTok, err := ignClient.SelectCol(Sessions.Token).From(Sessions).Where(Sessions.UserID.Eq(1)).One(ctx)
			if err != nil || mainTok != "tok-main-only" {
				t.Fatalf("SQLite SchemaIgnore = (%q, %v), want tok-main-only", mainTok, err)
			}
			attClient := deform.NewSQLClient(mainDB, sqlite.New(sqlite.WithSchemaMode(sqlite.SchemaAsAttached)))
			attTok, err := attClient.SelectCol(Sessions.Token).From(Sessions).Where(Sessions.UserID.Eq(1)).One(ctx)
			if err != nil || attTok != "tok-attached-s07" {
				t.Fatalf("SQLite SchemaAsAttached = (%q, %v), want tok-attached-s07", attTok, err)
			}
		}
	})
}

// S08 — JoinLateral & LeftJoinLateral Top-N-Per-Group Queries
func TestE2E_S08_LateralJoinsTopNPerGroup(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s08-acme", "S08 Acme")

		u1 := readA_insertUser(t, ctx, env, tid, "u1@s08", "U1", 0, "active", nil, nil, nil)
		u2 := readA_insertUser(t, ctx, env, tid, "u2@s08", "U2", 0, "active", nil, nil, nil)
		u3 := readA_insertUser(t, ctx, env, tid, "u3@s08", "U3", 0, "active", nil, nil, nil)

		_ = readA_insertOrder(t, ctx, env, tid, u1, "O1", "paid", 10, nil)
		o1_50 := readA_insertOrder(t, ctx, env, tid, u1, "O2", "paid", 50, nil)
		o1_90 := readA_insertOrder(t, ctx, env, tid, u1, "O3", "paid", 90, nil)
		_ = readA_insertOrder(t, ctx, env, tid, u1, "O4", "paid", 30, nil)
		o2_25 := readA_insertOrder(t, ctx, env, tid, u2, "O5", "paid", 25, nil)

		lat := deform.NewLateral("top_ord")
		topID := lat.Col(Orders.ID)
		topTotal := lat.Col(Orders.Total)
		latQ := lat.From(Orders).
			Where(Orders.UserID.EqCol(Users.ID)).
			OrderBy(Orders.Total.Desc()).
			Limit(2)

		type latRow struct {
			UserID   int64
			UserName string
			OrderID  *int64
			Total    *int64
		}
		leftQ := env.Client.Select(func(r *deform.Row) latRow {
			return latRow{
				UserID:   r.Get(Users.ID),
				UserName: r.Get(Users.Name),
				OrderID:  r.GetPtr(topID),
				Total:    r.GetPtr(topTotal),
			}
		}).From(Users).LeftJoinLateral(latQ, deform.True()).
			Where(Users.TenantID.Eq(tid)).
			OrderBy(Users.ID.Asc(), topTotal.DescNullsLast())

		innerQ := env.Client.Select(func(r *deform.Row) latRow {
			return latRow{
				UserID:   r.Get(Users.ID),
				UserName: r.Get(Users.Name),
				OrderID:  r.GetPtr(topID),
				Total:    r.GetPtr(topTotal),
			}
		}).From(Users).JoinLateral(latQ, deform.True()).
			Where(Users.TenantID.Eq(tid)).
			OrderBy(Users.ID.Asc(), topTotal.Desc())

		if !env.SupportsLateral {
			if _, _, err := leftQ.ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("LeftJoinLateral ToSQL err = %v, want ErrUnsupportedByDialect", err)
			}
			if _, err := leftQ.All(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("LeftJoinLateral All err = %v, want ErrUnsupportedByDialect", err)
			}
			if _, err := innerQ.All(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("JoinLateral All err = %v, want ErrUnsupportedByDialect", err)
			}
			return
		}

		leftRows, err := leftQ.All(ctx)
		if err != nil {
			t.Fatalf("LeftJoinLateral All: %v", err)
		}
		if len(leftRows) != 4 {
			t.Fatalf("LeftJoinLateral len = %d, want 4: %+v", len(leftRows), leftRows)
		}
		if leftRows[0].UserID != u1 || *leftRows[0].OrderID != o1_90 || *leftRows[0].Total != 90 ||
			leftRows[1].UserID != u1 || *leftRows[1].OrderID != o1_50 || *leftRows[1].Total != 50 ||
			leftRows[2].UserID != u2 || *leftRows[2].OrderID != o2_25 || *leftRows[2].Total != 25 ||
			leftRows[3].UserID != u3 || leftRows[3].OrderID != nil || leftRows[3].Total != nil {
			t.Fatalf("unexpected LeftJoinLateral rows: %+v", leftRows)
		}

		innerRows, err := innerQ.All(ctx)
		if err != nil {
			t.Fatalf("JoinLateral All: %v", err)
		}
		if len(innerRows) != 3 {
			t.Fatalf("JoinLateral len = %d, want 3: %+v", len(innerRows), innerRows)
		}
	})
}

// S09 — Scalar Subqueries, Exists / NotExists & Nested PG $N Renumbering
func TestE2E_S09_ScalarExistsSubqueriesAndDollarRenumbering(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s09-acme", "S09 Acme")

		alice := readA_insertUser(t, ctx, env, tid, "alice@s09", "Alice", 0, "active", nil, nil, nil)
		bob := readA_insertUser(t, ctx, env, tid, "bob@s09", "Bob", 0, "active", nil, nil, nil)
		carol := readA_insertUser(t, ctx, env, tid, "carol@s09", "Carol", 0, "suspended", nil, nil, nil)

		_ = readA_insertOrder(t, ctx, env, tid, alice, "A1", "paid", 120, nil)
		_ = readA_insertOrder(t, ctx, env, tid, alice, "A2", "paid", 200, nil)
		_ = readA_insertOrder(t, ctx, env, tid, alice, "A3", "pending", 500, nil)
		_ = readA_insertOrder(t, ctx, env, tid, bob, "B1", "paid", 50, nil)
		_ = readA_insertOrder(t, ctx, env, tid, carol, "C1", "paid", 300, nil)

		for _, uid := range []int64{alice, bob, carol} {
			if _, err := env.Client.Insert(LedgerEntries).
				Set(LedgerEntries.TenantID, tid).
				Set(LedgerEntries.UserID, uid).
				Set(LedgerEntries.Kind, "credit").
				Set(LedgerEntries.Amount, 100).
				Set(LedgerEntries.BalanceAfter, 100).
				Exec(ctx); err != nil {
				t.Fatalf("insert ledger: %v", err)
			}
		}
		now := time.Now().UTC()
		if _, err := env.Client.Insert(Sessions).
			Set(Sessions.UserID, alice).
			Set(Sessions.Token, "tok-a").
			Set(Sessions.ExpiresAt, now.Add(time.Hour)).
			SetNull(Sessions.RevokedAt).
			Exec(ctx); err != nil {
			t.Fatalf("insert alice session: %v", err)
		}
		if _, err := env.Client.Insert(Sessions).
			Set(Sessions.UserID, bob).
			Set(Sessions.Token, "tok-b").
			Set(Sessions.ExpiresAt, now.Add(time.Hour)).
			Set(Sessions.RevokedAt, now).
			Exec(ctx); err != nil {
			t.Fatalf("insert bob session: %v", err)
		}

		orderCount := deform.Scalar(
			deform.SelectCol(deform.CountAll()).
				From(Orders).
				Where(Orders.UserID.EqCol(Users.ID), Orders.Status.Eq("paid"), Orders.Total.Gte(100)),
		)
		type resRow struct {
			Name     string
			OrderCnt int64
		}
		q := env.Client.Select(func(r *deform.Row) resRow {
			return resRow{Name: r.Get(Users.Name), OrderCnt: r.Get(orderCount)}
		}).From(Users).Where(
			Users.TenantID.Eq(tid),
			Users.Status.Eq("active"),
			deform.Exists(deform.SubSelectOne().From(LedgerEntries).Where(
				LedgerEntries.UserID.EqCol(Users.ID),
				LedgerEntries.Kind.Eq("credit"),
				LedgerEntries.Amount.Gt(50),
			)),
			deform.NotExists(deform.SubSelectOne().From(Sessions).Where(
				Sessions.UserID.EqCol(Users.ID),
				Sessions.RevokedAt.IsNotNull(),
			)),
		).OrderBy(Users.ID.Asc())

		sqlStr, args, err := q.ToSQL()
		if err != nil {
			t.Fatalf("ToSQL: %v", err)
		}
		if env.IsPostgres() {
			for i := 1; i <= len(args); i++ {
				ph := fmt.Sprintf("$%d", i)
				if strings.Count(sqlStr, ph) != 1 {
					t.Fatalf("PG placeholder %s count != 1 in %s (args=%v)", ph, sqlStr, args)
				}
			}
		}

		rows, err := q.All(ctx)
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		if len(rows) != 1 || rows[0] != (resRow{Name: "Alice", OrderCnt: 2}) {
			t.Fatalf("got %+v, want [{Alice 2}]", rows)
		}
	})
}

// S10 — Non-Recursive CTEs (NewCTE, Client.With) Chaining & Multi-CTE Composition
func TestE2E_S10_NonRecursiveCTEsChainingAndCount(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s10-acme", "S10 Acme")

		u1 := readA_insertUser(t, ctx, env, tid, "u1@s10", "U1", 0, "active", nil, nil, nil)
		u2 := readA_insertUser(t, ctx, env, tid, "u2@s10", "U2", 0, "active", nil, nil, nil)
		u3 := readA_insertUser(t, ctx, env, tid, "u3@s10", "U3", 0, "active", nil, nil, nil)

		_ = readA_insertOrder(t, ctx, env, tid, u1, "S10-1", "paid", 300, nil)
		_ = readA_insertOrder(t, ctx, env, tid, u1, "S10-2", "paid", 250, nil)
		_ = readA_insertOrder(t, ctx, env, tid, u1, "S10-3", "pending", 999, nil)
		_ = readA_insertOrder(t, ctx, env, tid, u2, "S10-4", "paid", 500, nil)
		_ = readA_insertOrder(t, ctx, env, tid, u3, "S10-5", "paid", 499, nil)

		paidCTE := deform.NewCTE("paid_orders")
		paidUID := paidCTE.Col(Orders.UserID)
		paidSum := paidCTE.ColAs(deform.Sum(Orders.Total), "paid_sum")
		paidQ := paidCTE.From(Orders).Where(Orders.Status.Eq("paid")).GroupBy(Orders.UserID)

		vipCTE := deform.NewCTE("vip_users")
		vipUID := vipCTE.Col(paidUID)
		vipTotal := vipCTE.Col(paidSum)
		vipQ := vipCTE.From(paidQ).Where(paidSum.Gte(500))

		type vipRow struct {
			Name  string
			Total int64
		}
		q := env.Client.With(paidQ, vipQ).Select(func(r *deform.Row) vipRow {
			return vipRow{Name: r.Get(Users.Name), Total: r.Get(vipTotal)}
		}).From(Users).
			Join(vipQ, Users.ID.EqCol(vipUID)).
			Where(Users.TenantID.Eq(tid)).
			Distinct().
			OrderBy(vipTotal.Desc())

		cnt, err := q.Count(ctx)
		if err != nil {
			t.Fatalf("CTE Distinct Count: %v", err)
		}
		if cnt != 2 {
			t.Fatalf("CTE Distinct Count = %d, want 2", cnt)
		}
		rows, err := q.All(ctx)
		if err != nil {
			t.Fatalf("CTE All: %v", err)
		}
		want := []vipRow{{Name: "U1", Total: 550}, {Name: "U2", Total: 500}}
		if !slices.Equal(rows, want) {
			t.Fatalf("CTE rows = %+v, want %+v", rows, want)
		}
	})
}

// S11 — Recursive CTEs (NewRecursiveCTE) for Category & Org Trees
func TestE2E_S11_RecursiveCTEsCategoryTree(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s11-acme", "S11 Acme")

		elec := readA_insertCategory(t, ctx, env, tid, nil, "electronics", "Electronics", 0)
		comp := readA_insertCategory(t, ctx, env, tid, &elec, "computers", "Computers", 1)
		audio := readA_insertCategory(t, ctx, env, tid, &elec, "audio", "Audio", 1)
		lap := readA_insertCategory(t, ctx, env, tid, &comp, "laptops", "Laptops", 2)
		gam := readA_insertCategory(t, ctx, env, tid, &lap, "gaming", "Gaming Laptops", 3)

		tree := deform.NewRecursiveCTE("cat_tree")
		cID := tree.AnchorCol(Categories.ID)
		cName := tree.AnchorCol(Categories.Name)
		// CastInt ensures PostgreSQL types the anchor column as BIGINT rather than untyped TEXT ($1).
		cDepth := tree.AnchorColAs(deform.CastInt(deform.Val(int64(0))), "lvl")

		rec := tree.AnchorFrom(Categories).
			Where(Categories.ParentID.IsNull(), Categories.TenantID.Eq(tid)).
			UnionAll(func(step *deform.RecursiveStep) *deform.SubQuery {
				step.Next(cID, Categories.ID)
				step.Next(cName, Categories.Name)
				step.Next(cDepth, cDepth.Add(1))
				return step.From(Categories).
					Join(tree, Categories.ParentID.EqCol(cID)).
					Where(cDepth.Lt(10))
			})

		type treeRow struct {
			ID   int64
			Name string
			Lvl  int64
		}
		rows, err := env.Client.With(rec).Select(func(r *deform.Row) treeRow {
			return treeRow{ID: r.Get(cID), Name: r.Get(cName), Lvl: r.Get(cDepth)}
		}).From(rec).OrderBy(cDepth.Asc(), cID.Asc()).All(ctx)
		if err != nil {
			t.Fatalf("RecursiveCTE UnionAll: %v", err)
		}
		want := []treeRow{
			{ID: elec, Name: "Electronics", Lvl: 0},
			{ID: comp, Name: "Computers", Lvl: 1},
			{ID: audio, Name: "Audio", Lvl: 1},
			{ID: lap, Name: "Laptops", Lvl: 2},
			{ID: gam, Name: "Gaming Laptops", Lvl: 3},
		}
		if !slices.Equal(rows, want) {
			t.Fatalf("RecursiveCTE rows = %+v, want %+v", rows, want)
		}

		// Observe bare Val(int64(0)) friction in PG recursive CTE anchor (42883: text + unknown).
		rawValTree := deform.NewRecursiveCTE("raw_val_tree")
		rvID := rawValTree.AnchorCol(Categories.ID)
		rvDepth := rawValTree.AnchorColAs(deform.Val(int64(0)), "lvl")
		rvRec := rawValTree.AnchorFrom(Categories).
			Where(Categories.ParentID.IsNull(), Categories.TenantID.Eq(tid)).
			UnionAll(func(step *deform.RecursiveStep) *deform.SubQuery {
				step.Next(rvID, Categories.ID)
				step.Next(rvDepth, rvDepth.Add(1))
				return step.From(Categories).Join(rawValTree, Categories.ParentID.EqCol(rvID)).Where(rvDepth.Lt(5))
			})
		if _, rvErr := env.Client.With(rvRec).SelectCol(rvDepth).From(rvRec).All(ctx); rvErr != nil {
			t.Logf("%s bare Val(int64(0)) in recursive CTE anchor returned: %v (use CastInt)", env.Kind, rvErr)
		}

		// Cycle deduplication via .Union(...)
		cycA := readA_insertCategory(t, ctx, env, tid, nil, "cyc-a", "CycleA", 0)
		cycB := readA_insertCategory(t, ctx, env, tid, &cycA, "cyc-b", "CycleB", 0)
		if _, err := env.Client.Update(Categories).Set(Categories.ParentID, cycB).Where(Categories.ID.Eq(cycA)).Exec(ctx); err != nil {
			t.Fatalf("create cycle A->B: %v", err)
		}
		cycTree := deform.NewRecursiveCTE("cyc_tree")
		ccID := cycTree.AnchorCol(Categories.ID)
		ccName := cycTree.AnchorCol(Categories.Name)
		cycRec := cycTree.AnchorFrom(Categories).Where(Categories.ID.Eq(cycA)).
			Union(func(step *deform.RecursiveStep) *deform.SubQuery {
				step.Next(ccID, Categories.ID)
				step.Next(ccName, Categories.Name)
				return step.From(Categories).Join(cycTree, Categories.ParentID.EqCol(ccID))
			})
		cycRows, err := env.Client.With(cycRec).SelectCol(ccName).From(cycRec).OrderBy(ccID.Asc()).All(ctx)
		if err != nil {
			t.Fatalf("RecursiveCTE Union cycle: %v", err)
		}
		if !slices.Equal(cycRows, []string{"CycleA", "CycleB"}) {
			t.Fatalf("RecursiveCTE Union cycle = %v, want [CycleA CycleB]", cycRows)
		}

		// Missing step.Next target must produce compile error.
		badTree := deform.NewRecursiveCTE("bad_tree")
		bcID := badTree.AnchorCol(Categories.ID)
		_ = badTree.AnchorCol(Categories.Name)
		badRec := badTree.AnchorFrom(Categories).UnionAll(func(step *deform.RecursiveStep) *deform.SubQuery {
			step.Next(bcID, Categories.ID) // omit Name
			return step.From(Categories).Join(badTree, Categories.ParentID.EqCol(bcID))
		})
		if _, _, err := env.Client.With(badRec).SelectCol(bcID).From(badRec).ToSQL(); err == nil {
			t.Fatalf("expected error for omitted step.Next target, got nil")
		}
	})
}

// S12 — Window Functions (RowNumber, Rank, DenseRank, Lag, Lead, Sum OVER, Frames)
func TestE2E_S12_WindowFunctionsAndFrames(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s12-acme", "S12 Acme")
		u1 := readA_insertUser(t, ctx, env, tid, "u1@s12", "U1", 0, "active", nil, nil, nil)
		u2 := readA_insertUser(t, ctx, env, tid, "u2@s12", "U2", 0, "active", nil, nil, nil)

		for _, entry := range []struct {
			uid, amt int64
		}{
			{u1, 100},
			{u1, 200},
			{u1, 200},
			{u1, 300},
			{u2, 50},
			{u2, 150},
		} {
			if _, err := env.Client.Insert(LedgerEntries).
				Set(LedgerEntries.TenantID, tid).
				Set(LedgerEntries.UserID, entry.uid).
				Set(LedgerEntries.Kind, "credit").
				Set(LedgerEntries.Amount, entry.amt).
				Set(LedgerEntries.BalanceAfter, entry.amt).
				Exec(ctx); err != nil {
				t.Fatalf("insert ledger: %v", err)
			}
		}

		winRank := deform.PartitionBy(LedgerEntries.UserID).OrderBy(LedgerEntries.Amount.Desc())
		win := winRank.OrderBy(LedgerEntries.ID.Asc())
		type winRow struct {
			UserID    int64
			Amount    int64
			RowNum    int64
			Rank      int64
			DenseRank int64
			PrevAmt   *int64
			NextAmt   *int64
			RunSum    int64
			Move2Sum  int64
			PartSum   int64
		}
		rows, err := env.Client.Select(func(r *deform.Row) winRow {
			return winRow{
				UserID:    r.Get(LedgerEntries.UserID),
				Amount:    r.Get(LedgerEntries.Amount),
				RowNum:    r.Get(deform.RowNumber().Over(win)),
				Rank:      r.Get(deform.Rank().Over(winRank)),
				DenseRank: r.Get(deform.DenseRank().Over(winRank)),
				PrevAmt:   r.GetPtr(deform.Lag(LedgerEntries.Amount, 1).Over(win)),
				NextAmt:   r.GetPtr(deform.Lead(LedgerEntries.Amount, 1).Over(win)),
				RunSum:    r.Get(deform.Sum(LedgerEntries.Amount).Over(win.RowsBetween(deform.UnboundedPreceding, deform.CurrentRow))),
				Move2Sum:  r.Get(deform.Sum(LedgerEntries.Amount).Over(win.RowsBetween(deform.Preceding(1), deform.CurrentRow))),
				PartSum:   r.Get(deform.Sum(LedgerEntries.Amount).Over(win.RangeBetween(deform.UnboundedPreceding, deform.UnboundedFollowing))),
			}
		}).From(LedgerEntries).
			Where(LedgerEntries.TenantID.Eq(tid)).
			OrderBy(LedgerEntries.UserID.Asc(), LedgerEntries.Amount.Desc(), LedgerEntries.ID.Asc()).
			All(ctx)
		if err != nil {
			t.Fatalf("window query: %v", err)
		}
		if len(rows) != 6 {
			t.Fatalf("got %d rows, want 6", len(rows))
		}

		ptrEq := func(p *int64, has bool, want int64) bool {
			if !has {
				return p == nil
			}
			return p != nil && *p == want
		}
		// User 1 rows: 300, 200, 200, 100
		if rows[0].Amount != 300 || rows[0].RowNum != 1 || rows[0].Rank != 1 || rows[0].DenseRank != 1 ||
			!ptrEq(rows[0].PrevAmt, false, 0) || !ptrEq(rows[0].NextAmt, true, 200) ||
			rows[0].RunSum != 300 || rows[0].Move2Sum != 300 || rows[0].PartSum != 800 {
			t.Fatalf("u1 row 0 mismatch: %+v", rows[0])
		}
		if rows[1].Amount != 200 || rows[1].RowNum != 2 || rows[1].Rank != 2 || rows[1].DenseRank != 2 ||
			!ptrEq(rows[1].PrevAmt, true, 300) || !ptrEq(rows[1].NextAmt, true, 200) ||
			rows[1].RunSum != 500 || rows[1].Move2Sum != 500 || rows[1].PartSum != 800 {
			t.Fatalf("u1 row 1 mismatch: %+v", rows[1])
		}
		if rows[2].Amount != 200 || rows[2].RowNum != 3 || rows[2].Rank != 2 || rows[2].DenseRank != 2 ||
			!ptrEq(rows[2].PrevAmt, true, 200) || !ptrEq(rows[2].NextAmt, true, 100) ||
			rows[2].RunSum != 700 || rows[2].Move2Sum != 400 || rows[2].PartSum != 800 {
			t.Fatalf("u1 row 2 mismatch: %+v", rows[2])
		}
		if rows[3].Amount != 100 || rows[3].RowNum != 4 || rows[3].Rank != 4 || rows[3].DenseRank != 3 ||
			!ptrEq(rows[3].PrevAmt, true, 200) || !ptrEq(rows[3].NextAmt, false, 0) ||
			rows[3].RunSum != 800 || rows[3].Move2Sum != 300 || rows[3].PartSum != 800 {
			t.Fatalf("u1 row 3 mismatch: %+v", rows[3])
		}
		// User 2 rows: 150, 50
		if rows[4].UserID != u2 || rows[4].Amount != 150 || rows[4].PartSum != 200 || rows[5].Amount != 50 || rows[5].RunSum != 200 {
			t.Fatalf("u2 rows mismatch: %+v %+v", rows[4], rows[5])
		}

		// Invalid frame error.
		badWin := win.RowsBetween(deform.Following(1), deform.Preceding(1))
		if _, _, err := env.Client.SelectCol(deform.Sum(LedgerEntries.Amount).Over(badWin)).From(LedgerEntries).ToSQL(); err == nil {
			t.Fatalf("expected invalid window frame error, got nil")
		}
	})
}

// S13 — Aggregate FILTER (WHERE ...), CASE WHEN, and HAVING
func TestE2E_S13_AggregateFilterCaseWhenAndHaving(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s13-acme", "S13 Acme")

		u1 := readA_insertUser(t, ctx, env, tid, "u1@s13", "U1", 0, "active", nil, nil, nil)
		u2 := readA_insertUser(t, ctx, env, tid, "u2@s13", "U2", 0, "active", nil, nil, nil)
		u3 := readA_insertUser(t, ctx, env, tid, "u3@s13", "U3", 0, "active", nil, nil, nil)

		_ = readA_insertOrder(t, ctx, env, tid, u1, "O1", "paid", 300, nil)
		_ = readA_insertOrder(t, ctx, env, tid, u1, "O2", "paid", 250, nil)
		_ = readA_insertOrder(t, ctx, env, tid, u1, "O3", "pending", 100, nil)
		_ = readA_insertOrder(t, ctx, env, tid, u2, "O4", "pending", 60, nil)
		_ = readA_insertOrder(t, ctx, env, tid, u2, "O5", "cancelled", 50, nil)
		_ = readA_insertOrder(t, ctx, env, tid, u3, "O6", "paid", 20, nil) // only 1 order -> filtered by HAVING

		type aggRow struct {
			UserID  int64
			PaidCnt int64
			PaidSum *int64
			Tier    string
		}
		q := env.Client.Select(func(r *deform.Row) aggRow {
			return aggRow{
				UserID:  r.Get(Orders.UserID),
				PaidCnt: r.Get(deform.CountAll().Filter(Orders.Status.Eq("paid"))),
				PaidSum: r.GetPtr(deform.Sum(Orders.Total).Filter(Orders.Status.Eq("paid"))),
				Tier: r.Get(
					deform.When(deform.Sum(Orders.Total).Gte(500), deform.Val("whale")).
						When(deform.Sum(Orders.Total).Gte(100), deform.Val("mid")).
						Else(deform.Val("small")),
				),
			}
		}).From(Orders).
			Where(Orders.TenantID.Eq(tid)).
			GroupBy(Orders.UserID).
			Having(deform.CountAll().Gte(2)).
			OrderBy(Orders.UserID.Asc())

		sqlStr, _, err := q.ToSQL()
		if err != nil {
			t.Fatalf("ToSQL: %v", err)
		}
		if env.SupportsAggregateFilter {
			if !strings.Contains(sqlStr, "FILTER (WHERE ") {
				t.Fatalf("expected FILTER (WHERE ...) in SQL: %s", sqlStr)
			}
		} else {
			if !strings.Contains(sqlStr, "CASE WHEN ") {
				t.Fatalf("expected CASE WHEN rewrite on MySQL in SQL: %s", sqlStr)
			}
		}

		rows, err := q.All(ctx)
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		if len(rows) != 2 {
			t.Fatalf("got %d rows, want 2: %+v", len(rows), rows)
		}
		if rows[0].UserID != u1 || rows[0].PaidCnt != 2 || rows[0].PaidSum == nil || *rows[0].PaidSum != 550 || rows[0].Tier != "whale" {
			t.Fatalf("u1 agg mismatch: %+v", rows[0])
		}
		if rows[1].UserID != u2 || rows[1].PaidCnt != 0 || rows[1].PaidSum != nil || rows[1].Tier != "mid" {
			t.Fatalf("u2 agg mismatch: %+v", rows[1])
		}
	})
}

// S14 — Set Operations (Union, UnionAll, Intersect, Except) + Operand Ordering/Limits
func TestE2E_S14_SetOperationsUnionIntersectExcept(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s14-acme", "S14 Acme")

		hasBio := "has"
		_ = readA_insertUser(t, ctx, env, tid, "a@test", "A", 200, "active", nil, nil, nil)
		_ = readA_insertUser(t, ctx, env, tid, "b@test", "B", 50, "active", &hasBio, nil, nil)
		_ = readA_insertUser(t, ctx, env, tid, "c@test", "C", 300, "inactive", nil, nil, nil)
		_ = readA_insertUser(t, ctx, env, tid, "d@test", "D", 150, "active", nil, nil, nil)

		// q1 -> {a@test, b@test}
		q1 := env.Client.SelectCol(Users.Email).From(Users).
			Where(Users.TenantID.Eq(tid), Users.Status.Eq("active")).
			OrderBy(Users.ID.Asc()).Limit(2)
		// q2 -> {c@test, a@test}
		q2 := env.Client.SelectCol(Users.Email).From(Users).
			Where(Users.TenantID.Eq(tid), Users.Balance.Gte(100)).
			OrderBy(Users.Balance.Desc()).Limit(2)
		// q3 -> {a@test, c@test, d@test}
		q3 := env.Client.SelectCol(Users.Email).From(Users).
			Where(Users.TenantID.Eq(tid), Users.Bio.IsNull())

		uRows, err := q1.Union(q2).OrderBy(Users.Email.Asc()).Limit(3).All(ctx)
		if err != nil {
			t.Fatalf("Union: %v", err)
		}
		if !slices.Equal(uRows, []string{"a@test", "b@test", "c@test"}) {
			t.Fatalf("Union = %v, want [a@test b@test c@test]", uRows)
		}

		uaRows, err := q1.UnionAll(q2).OrderBy(Users.Email.Asc()).All(ctx)
		if err != nil {
			t.Fatalf("UnionAll: %v", err)
		}
		if !slices.Equal(uaRows, []string{"a@test", "a@test", "b@test", "c@test"}) {
			t.Fatalf("UnionAll = %v, want [a@test a@test b@test c@test]", uaRows)
		}

		if env.SupportsIntersectExcept {
			// (q1 UNION q3) INTERSECT q2 = {a,b,c,d} INTERSECT {a,c} = {a,c}
			// (Whereas unparenthesized q1 UNION (q3 INTERSECT q2) would wrongly include b!)
			intRows, err := q1.Union(q3).Intersect(q2).OrderBy(Users.Email.Asc()).All(ctx)
			if err != nil {
				t.Fatalf("Union+Intersect: %v", err)
			}
			if !slices.Equal(intRows, []string{"a@test", "c@test"}) {
				t.Fatalf("(q1 UNION q3) INTERSECT q2 = %v, want [a@test c@test]", intRows)
			}

			excRows, err := q1.Except(q3).OrderBy(Users.Email.Asc()).All(ctx)
			if err != nil {
				t.Fatalf("Except: %v", err)
			}
			if !slices.Equal(excRows, []string{"b@test"}) {
				t.Fatalf("q1 EXCEPT q3 = %v, want [b@test]", excRows)
			}
		}

		// Negative test: column count mismatch.
		s1 := env.Client.Select(func(r *deform.Row) string { return r.Get(Users.Email) }).From(Users)
		s2 := env.Client.Select(func(r *deform.Row) string {
			_ = r.Get(Users.Name)
			return r.Get(Users.Email)
		}).From(Users)
		if _, _, err := s1.Union(s2).ToSQL(); err == nil {
			t.Fatalf("expected column-count mismatch error, got nil")
		}
	})
}
