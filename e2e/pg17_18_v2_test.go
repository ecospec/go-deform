package e2e

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	pgxdeform "github.com/ecospec/go-deform/driver/pgx"
	"github.com/ecospec/go-deform/pg"
	"github.com/jackc/pgx/v5"
)

func TestPG17_Features(t *testing.T) {
	env := setupTargetEnv(t, TargetPG17PGX)
	ctx := t.Context()
	tenantID, aliceID, _ := seedBasic(t, env)

	// pg.Explain with MEMORY & SERIALIZE
	q := env.Client.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tenantID))
	plan, err := env.Client.All(ctx, pg.Explain(q, pg.ExplainAnalyze(), pg.ExplainMemory(), pg.ExplainSerialize("TEXT")))
	if err != nil || len(plan) == 0 {
		t.Fatalf("pg.Explain PG17 = (%v, %v)", plan, err)
	}
	// pg.ExplainGenericPlan with args must refuse sending with ErrShape
	if _, err := env.Client.All(ctx, pg.Explain(q, pg.ExplainGenericPlan())); !errors.Is(err, deform.ErrShape) {
		t.Errorf("GENERIC_PLAN with args err=%v, want ErrShape", err)
	}

	// pg.CopyFrom with ValuesSeq
	seqRows := deform.ValuesSeq(Jobs, slices.Values([]int64{10, 20, 30}), func(p int64, w *deform.RowWriter) {
		w.Set(Jobs.Priority, p)
	})
	res, err := env.Client.Exec(ctx, pg.CopyFrom(seqRows))
	if err != nil {
		t.Fatalf("pg.CopyFrom: %v", err)
	}
	if n, _ := res.RowsAffected(); n != 3 {
		t.Errorf("CopyFrom rows=%d, want 3", n)
	}

	// MERGE ... WHEN NOT MATCHED BY SOURCE
	type srcJob struct {
		deform.Derived
		Priority deform.Col[int64] `db:"priority"`
	}
	src := deform.Values(srcJob{Priority: Jobs.Priority}, []int64{10, 99}, func(p int64, w *deform.RowWriter) {
		w.Set(Jobs.Priority, p)
	}).As("src")
	if _, err := env.Client.Merge(Jobs).Using(src, Jobs.Priority.EqExpr(src.Priority)).
		WhenNotMatched().Insert(deform.Assign().SetExpr(Jobs.Priority, src.Priority)).
		WhenNotMatchedBySource().Delete().Exec(ctx); err != nil {
		t.Fatalf("MERGE: %v", err)
	}
	gotPriorities, err := env.Client.SelectCol(Jobs.Priority).From(Jobs).OrderBy(Jobs.Priority.Asc()).All(ctx)
	if err != nil || !slices.Equal(gotPriorities, []int64{10, 99}) {
		t.Errorf("after MERGE priorities=%v err=%v; want [10 99]", gotPriorities, err)
	}

	// pgxdeform.Listen + pg.Notify
	listenConn, err := pgx.Connect(ctx, postgresDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer listenConn.Close(context.Background())
	lctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	gotCh := make(chan string, 1)
	ready := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		close(ready)
		for n, err := range pgxdeform.Listen(lctx, listenConn, "deform_v2_ev") {
			if err != nil {
				return
			}
			gotCh <- n.Payload
			return
		}
	}()
	defer func() {
		cancel()
		<-done
	}()
	<-ready
	time.Sleep(150 * time.Millisecond)
	if _, err := env.Client.Exec(ctx, pg.Notify("deform_v2_ev", "hello-v2")); err != nil {
		t.Fatalf("NOTIFY: %v", err)
	}
	select {
	case p := <-gotCh:
		if p != "hello-v2" {
			t.Errorf("notify payload=%q, want hello-v2", p)
		}
	case <-lctx.Done():
		t.Fatalf("timed out waiting for NOTIFY (aliceID=%d)", aliceID)
	}
}

func TestPG18_Features(t *testing.T) {
	env := setupTargetEnv(t, TargetPG18PGX)
	ctx := t.Context()
	_, aliceID, _ := seedBasic(t, env)

	// pg.UUIDv7()
	id, err := env.Client.SelectCol(pg.UUIDv7()).One(ctx)
	if err != nil || id.String() == "" {
		t.Fatalf("pg.UUIDv7() = (%q, %v)", id, err)
	}

	// PG18 RETURNING WITH (OLD AS o, NEW AS n)
	type balDelta struct{ OldBal, NewBal int64 }
	oldU := deform.Alias(deform.OldRow(Users), "o")
	newU := deform.Alias(deform.NewRow(Users), "n")
	delta, err := env.Client.Update(Users).Set(Users.Balance, 777).Where(Users.ID.Eq(aliceID)).
		Ext(pg.ReturningAliases("o", "n")).
		Returning(func(r *deform.Row) balDelta {
			return balDelta{OldBal: r.Get(oldU.Balance), NewBal: r.Get(newU.Balance)}
		}).One(ctx)
	if err != nil {
		t.Fatalf("PG18 ReturningAliases: %v", err)
	}
	if delta.OldBal != 500 || delta.NewBal != 777 {
		t.Errorf("ReturningAliases delta=%+v, want {500 777}", delta)
	}
}
