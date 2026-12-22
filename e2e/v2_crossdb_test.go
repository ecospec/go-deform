package e2e

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/ecospec/go-deform"
)

func seedCrossDBTenantAndUsers(t *testing.T, env *TargetEnv) int64 {
	t.Helper()
	ctx := t.Context()

	var tenantID int64
	if env.SupportsReturning {
		id, err := env.Client.Insert(Tenants).
			Set(Tenants.Slug, "v2-crossdb").
			Set(Tenants.Name, "V2 CrossDB").
			ReturningCol(Tenants.ID).
			One(ctx)
		if err != nil {
			t.Fatalf("insert tenant: %v", err)
		}
		tenantID = id
	} else {
		res, err := env.Client.Insert(Tenants).
			Set(Tenants.Slug, "v2-crossdb").
			Set(Tenants.Name, "V2 CrossDB").
			Exec(ctx)
		if err != nil {
			t.Fatalf("insert tenant: %v", err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			t.Fatalf("tenant LastInsertId: %v", err)
		}
		tenantID = id
	}

	type seedUser struct {
		Email   string
		Name    string
		Bio     *string
		Balance int64
		Role    string
	}
	seeds := []seedUser{
		{Email: "u1@v2.test", Name: "Alpha", Bio: new("charlie"), Balance: 100, Role: "member"},
		{Email: "u2@v2.test", Name: "Beta", Bio: nil, Balance: 200, Role: "member"},
		{Email: "u3@v2.test", Name: "Gamma", Bio: new("alpha"), Balance: 300, Role: "member"},
		{Email: "u4@v2.test", Name: "Delta", Bio: nil, Balance: 400, Role: "member"},
		{Email: "u5@v2.test", Name: "Epsilon", Bio: new("bravo"), Balance: 500, Role: "member"},
	}
	if _, err := env.Client.InsertBatch(Users, seeds, func(s seedUser, w *deform.RowWriter) {
		w.Set(Users.TenantID, tenantID)
		w.Set(Users.Email, s.Email)
		w.Set(Users.Name, s.Name)
		w.SetPtr(Users.Bio, s.Bio)
		w.Set(Users.Balance, s.Balance)
		w.SetJSON(Users.Metadata, UserMetadata{Role: s.Role, Tier: 1})
	}).Exec(ctx); err != nil {
		t.Fatalf("seed users: %v", err)
	}
	return tenantID
}

func TestV2_CrossDB_UpdateBatchAndValues(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tenantID := seedCrossDBTenantAndUsers(t, env)

		ids, err := env.Client.SelectCol(Users.ID).
			From(Users).
			Where(Users.TenantID.Eq(tenantID)).
			OrderBy(Users.ID.Asc()).
			All(ctx)
		if err != nil || len(ids) != 5 {
			t.Fatalf("seeded user IDs = (%v, %v), want 5 rows", ids, err)
		}

		// 1. UpdateBatch with BatchSize(2) across zero values, SetPtr(nil) clearing non-null Bio,
		// SetPtr(&val) setting nil Bio, and SetJSON updating metadata.
		type patch struct {
			ID      int64
			Balance int64
			Bio     *string
			Role    string
		}
		patches := []patch{
			{ID: ids[0], Balance: 0, Bio: nil, Role: "cleared"},
			{ID: ids[1], Balance: 250, Bio: new("filled-beta"), Role: "promoted"},
			{ID: ids[2], Balance: 0, Bio: new("updated-gamma"), Role: "zeroed"},
			{ID: ids[3], Balance: 450, Bio: nil, Role: "kept-null"},
		}
		if err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			res, err := env.Client.UpdateBatch(Users, patches, func(p patch, w *deform.UpdateRowWriter) {
				w.Match(Users.ID, p.ID)
				w.Set(Users.Balance, p.Balance)
				w.SetPtr(Users.Bio, p.Bio)
				w.SetJSON(Users.Metadata, UserMetadata{Role: p.Role, Tier: 2})
			}).BatchSize(2).Where(Users.TenantID.Eq(tenantID)).Exec(txCtx)
			if err != nil {
				return err
			}
			affected, err := res.RowsAffected()
			if err != nil {
				return err
			}
			if affected != 4 {
				t.Fatalf("UpdateBatch RowsAffected = %d, want 4", affected)
			}
			return nil
		}); err != nil {
			t.Fatalf("UpdateBatch tx failed: %v", err)
		}

		type gotUser struct {
			ID      int64
			Balance int64
			Bio     *string
			Meta    UserMetadata
		}
		got, err := env.Client.Select(func(r *deform.Row) gotUser {
			return gotUser{
				ID:      r.Get(Users.ID),
				Balance: r.Get(Users.Balance),
				Bio:     r.GetPtr(Users.Bio),
				Meta:    r.GetJSON(Users.Metadata),
			}
		}).From(Users).Where(Users.TenantID.Eq(tenantID)).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil || len(got) != 5 {
			t.Fatalf("post-UpdateBatch select = (%+v, %v)", got, err)
		}
		if got[0].Balance != 0 || got[0].Bio != nil || got[0].Meta.Role != "cleared" {
			t.Fatalf("row 0 mismatch: %+v", got[0])
		}
		if got[1].Balance != 250 || got[1].Bio == nil || *got[1].Bio != "filled-beta" || got[1].Meta.Role != "promoted" {
			t.Fatalf("row 1 mismatch: %+v", got[1])
		}
		if got[2].Balance != 0 || got[2].Bio == nil || *got[2].Bio != "updated-gamma" || got[2].Meta.Role != "zeroed" {
			t.Fatalf("row 2 mismatch: %+v", got[2])
		}
		if got[3].Balance != 450 || got[3].Bio != nil || got[3].Meta.Role != "kept-null" {
			t.Fatalf("row 3 mismatch: %+v", got[3])
		}
		if got[4].Balance != 500 || got[4].Bio == nil || *got[4].Bio != "bravo" || got[4].Meta.Role != "member" {
			t.Fatalf("untouched row 4 mismatch: %+v", got[4])
		}

		// 2. Typed deform.Values derived table joined with Users.
		type weightRow struct {
			ID     int64
			Bonus  int64
			Remark *string
		}
		weights := []weightRow{
			{ID: ids[1], Bonus: 15, Remark: new("vip")},
			{ID: ids[4], Bonus: 25, Remark: nil},
		}
		v := deform.Values("w", weights, func(wr weightRow, w *deform.ValuesRowWriter) {
			w.Col(Users.ID, wr.ID)
			w.Col(Users.Balance, wr.Bonus)
			w.ColPtr(Users.Bio, wr.Remark)
		})
		type joinRes struct {
			Name   string
			Total  int64
			Remark *string
		}
		joined, err := env.Client.Select(func(r *deform.Row) joinRes {
			return joinRes{
				Name:   r.Get(Users.Name),
				Total:  r.Get(Users.Balance.AddExpr(v.Col(Users.Balance))),
				Remark: r.GetPtr(v.NullCol(Users.Bio)),
			}
		}).From(Users).
			Join(v, Users.ID.EqExpr(v.Col(Users.ID))).
			OrderBy(Users.ID.Asc()).
			All(ctx)
		if err != nil {
			t.Fatalf("Values join failed: %v", err)
		}
		if len(joined) != 2 ||
			joined[0].Name != "Beta" || joined[0].Total != 265 || joined[0].Remark == nil || *joined[0].Remark != "vip" ||
			joined[1].Name != "Epsilon" || joined[1].Total != 525 || joined[1].Remark != nil {
			t.Fatalf("unexpected Values join rows: %+v", joined)
		}
	})
}

func TestV2_CrossDB_NullsOrderParity(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tenantID := seedCrossDBTenantAndUsers(t, env)

		// Seeded Bios by ID order:
		// 1: "charlie", 2: NULL, 3: "alpha", 4: NULL, 5: "bravo"
		cases := []struct {
			name  string
			order deform.OrderExpr
			want  []string
		}{
			{
				name:  "AscNullsLast",
				order: Users.Bio.Asc().NullsLast(),
				want:  []string{"Gamma", "Epsilon", "Alpha", "Beta", "Delta"},
			},
			{
				name:  "AscNullsFirst",
				order: Users.Bio.Asc().NullsFirst(),
				want:  []string{"Beta", "Delta", "Gamma", "Epsilon", "Alpha"},
			},
			{
				name:  "DescNullsFirst",
				order: Users.Bio.Desc().NullsFirst(),
				want:  []string{"Beta", "Delta", "Alpha", "Epsilon", "Gamma"},
			},
			{
				name:  "DescNullsLast",
				order: Users.Bio.Desc().NullsLast(),
				want:  []string{"Alpha", "Epsilon", "Gamma", "Beta", "Delta"},
			},
		}
		for _, tc := range cases {
			names, err := env.Client.SelectCol(Users.Name).
				From(Users).
				Where(Users.TenantID.Eq(tenantID)).
				OrderBy(tc.order, Users.ID.Asc()).
				All(ctx)
			if err != nil {
				t.Fatalf("%s failed: %v", tc.name, err)
			}
			if !reflect.DeepEqual(names, tc.want) {
				t.Fatalf("%s order = %v, want %v", tc.name, names, tc.want)
			}
		}
	})
}

func TestV2_CrossDB_TxSavepointRollbackOnlyAndDetach(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()

		// 1. Swallowed error in nested WithinTx marks rollbackOnly and blocks outer commit.
		swallowErr := env.Client.WithinTx(ctx, func(outerCtx context.Context) error {
			if _, err := env.Client.Insert(Tenants).
				Set(Tenants.Slug, "rb-only-outer").
				Set(Tenants.Name, "Outer").
				Exec(outerCtx); err != nil {
				return err
			}
			_ = env.Client.WithinTx(outerCtx, func(innerCtx context.Context) error {
				if _, err := env.Client.Insert(Tenants).
					Set(Tenants.Slug, "rb-only-inner").
					Set(Tenants.Name, "Inner").
					Exec(innerCtx); err != nil {
					return err
				}
				return errors.New("boom")
			})
			return nil // intentionally swallow inner failure
		})
		if !errors.Is(swallowErr, deform.ErrTxRollbackOnly) {
			t.Fatalf("swallowed nested err = %v, want ErrTxRollbackOnly", swallowErr)
		}
		cnt, err := env.Client.SelectCol(deform.CountAll()).From(Tenants).One(ctx)
		if err != nil || cnt != 0 {
			t.Fatalf("tenants after rollbackOnly = (%d, %v), want (0, nil)", cnt, err)
		}

		// 2. Explicit Savepoint isolates inner rollback while outer commit persists.
		if err := env.Client.WithinTx(ctx, func(outerCtx context.Context) error {
			if _, err := env.Client.Insert(Tenants).
				Set(Tenants.Slug, "sp-outer").
				Set(Tenants.Name, "SP Outer").
				Exec(outerCtx); err != nil {
				return err
			}
			spErr := env.Client.Savepoint(outerCtx, func(spCtx context.Context) error {
				if _, err := env.Client.Insert(Tenants).
					Set(Tenants.Slug, "sp-inner").
					Set(Tenants.Name, "SP Inner").
					Exec(spCtx); err != nil {
					return err
				}
				return errors.New("rollback savepoint")
			})
			if spErr == nil {
				t.Fatal("expected savepoint error")
			}
			return nil
		}); err != nil {
			t.Fatalf("outer tx with rolled-back savepoint failed: %v", err)
		}
		slugs, err := env.Client.SelectCol(Tenants.Slug).From(Tenants).OrderBy(Tenants.ID.Asc()).All(ctx)
		if err != nil || !reflect.DeepEqual(slugs, []string{"sp-outer"}) {
			t.Fatalf("slugs after savepoint = (%v, %v), want [sp-outer]", slugs, err)
		}

		// 3. Autocommit ForUpdate rejected with ErrNoActiveTx on row-lock dialects,
		// and ErrUnsupportedByDialect on SQLite.
		_, lockErr := env.Client.SelectCol(Tenants.ID).From(Tenants).ForUpdate().All(ctx)
		if env.SupportsRowLocks {
			if !errors.Is(lockErr, deform.ErrNoActiveTx) {
				t.Fatalf("autocommit ForUpdate err = %v, want ErrNoActiveTx", lockErr)
			}
		} else {
			if !errors.Is(lockErr, deform.ErrUnsupportedByDialect) {
				t.Fatalf("sqlite ForUpdate err = %v, want ErrUnsupportedByDialect", lockErr)
			}
		}

		// 4. DetachTx persists independent write even when enclosing tx rolls back.
		// (Skip SQLite where single-file WAL holds the exclusive writer lock across the outer tx.)
		if !env.IsSQLite() {
			rbErr := env.Client.WithinTx(ctx, func(outerCtx context.Context) error {
				if _, err := env.Client.Insert(Tenants).
					Set(Tenants.Slug, "outer-aborted").
					Set(Tenants.Name, "Aborted").
					Exec(outerCtx); err != nil {
					return err
				}
				if _, err := env.Client.Insert(Tenants).
					Set(Tenants.Slug, "detached-persisted").
					Set(Tenants.Name, "Detached").
					Exec(deform.DetachTx(outerCtx)); err != nil {
					return err
				}
				return errors.New("abort outer")
			})
			if rbErr == nil {
				t.Fatal("expected outer abort error")
			}
			slugs, err = env.Client.SelectCol(Tenants.Slug).From(Tenants).OrderBy(Tenants.Slug.Asc()).All(ctx)
			if err != nil || !reflect.DeepEqual(slugs, []string{"detached-persisted", "sp-outer"}) {
				t.Fatalf("slugs after DetachTx = (%v, %v), want [detached-persisted sp-outer]", slugs, err)
			}
		}
	})
}

func TestV2_CrossDB_RowGetMapAndSetOpGuard(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tenantID := seedCrossDBTenantAndUsers(t, env)

		type mapped struct {
			Label string
			Bio   *string
		}
		rows, err := env.Client.Select(func(r *deform.Row) mapped {
			return mapped{
				Label: r.GetMap(Users.Name, func(s string) (string, error) {
					return "user:" + s, nil
				}),
				Bio: r.GetPtrMap(Users.Bio, func(s *string) (*string, error) {
					if s == nil {
						return nil, nil
					}
					v := "[" + *s + "]"
					return &v, nil
				}),
			}
		}).From(Users).Where(Users.TenantID.Eq(tenantID)).OrderBy(Users.ID.Asc()).Limit(2).All(ctx)
		if err != nil || len(rows) != 2 {
			t.Fatalf("GetMap rows = (%+v, %v)", rows, err)
		}
		if rows[0].Label != "user:Alpha" || rows[0].Bio == nil || *rows[0].Bio != "[charlie]" {
			t.Fatalf("mapped row 0 = %+v", rows[0])
		}
		if rows[1].Label != "user:Beta" || rows[1].Bio != nil {
			t.Fatalf("mapped row 1 = %+v", rows[1])
		}

		sentinel := errors.New("invalid balance")
		_, err = env.Client.Select(func(r *deform.Row) int64 {
			return r.GetMap(Users.Balance, func(v int64) (int64, error) {
				if v >= 200 {
					return 0, sentinel
				}
				return v, nil
			})
		}).From(Users).Where(Users.TenantID.Eq(tenantID)).OrderBy(Users.ID.Asc()).All(ctx)
		if !errors.Is(err, sentinel) {
			t.Fatalf("GetMap validation err = %v, want sentinel", err)
		}

		// Limit().Union().Where() must fail cleanly instead of silently dropping WHERE.
		q1 := env.Client.SelectCol(Users.ID).From(Users).OrderBy(Users.ID.Asc()).Limit(1)
		q2 := env.Client.SelectCol(Users.ID).From(Users).OrderBy(Users.ID.Desc()).Limit(1)
		if _, err := q1.Union(q2).Where(Users.TenantID.Eq(tenantID)).All(ctx); err == nil {
			t.Fatal("expected error when applying Where after Union")
		}
	})
}
