package e2e

import (
	"slices"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/pg"
)

// seedOrderTotals creates three users: "ann" has orders 30 and 40, "bob" has 10,
// and "cid" has none. It returns their IDs in that order.
func seedOrderTotals(t *testing.T, env *TargetEnv) []int64 {
	t.Helper()
	ctx := t.Context()
	tid := seedTenantAndUsers(t, env, 3)
	ids, err := env.Client.SelectCol(Users.ID).From(Users).OrderBy(Users.ID.Asc()).All(ctx)
	if err != nil || len(ids) != 3 {
		t.Fatalf("seed users: ids=%v err=%v", ids, err)
	}
	for i, name := range []string{"ann", "bob", "cid"} {
		if _, err := env.Client.Update(Users).Set(Users.Name, name).Where(Users.ID.Eq(ids[i])).Exec(ctx); err != nil {
			t.Fatal(err)
		}
	}
	type order struct {
		user  int64
		no    string
		total int64
	}
	orders := []order{{ids[0], "a1", 30}, {ids[0], "a2", 40}, {ids[1], "b1", 10}}
	if _, err := env.Client.InsertBatch(Orders, orders, func(o order, w *deform.RowWriter) {
		w.Set(Orders.TenantID, tid)
		w.Set(Orders.UserID, o.user)
		w.Set(Orders.OrderNo, o.no)
		w.Set(Orders.Total, o.total)
	}).Exec(ctx); err != nil {
		t.Fatalf("seed orders: %v", err)
	}
	return ids
}

func TestExpressionPrimitives_AliasReuse(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		ids := seedOrderTotals(t, env)

		sum := deform.Sum(Orders.Total).As("sum_total")
		rows, err := env.Client.Select2(Orders.UserID, sum).From(Orders).
			GroupBy(Orders.UserID).Having(sum.Gt(5)).OrderBy(sum.Desc()).All(ctx)
		if err != nil || len(rows) != 2 || rows[0].V1 != ids[0] || rows[0].V2 != 70 || rows[1].V2 != 10 {
			t.Errorf("order by aliased aggregate: rows=%+v err=%v", rows, err)
		}

		// MySQL emulates NULLS LAST with an expression over the alias.
		last := deform.Max(Orders.Total).As("last_total")
		names, err := env.Client.Select(func(r *deform.Row) string {
			r.GetPtr(last)
			return r.Get(Users.Name)
		}).From(Users).LeftJoin(Orders, Orders.UserID.EqCol(Users.ID)).
			GroupBy(Users.ID, Users.Name).OrderBy(last.Asc().NullsLast()).All(ctx)
		if err != nil || !slices.Equal(names, []string{"bob", "ann", "cid"}) {
			t.Errorf("order by aliased aggregate nulls last: names=%v err=%v", names, err)
		}

		// Bound parameters must not stop the grouping from matching the projection.
		size := deform.When(Orders.Total.Gte(30), deform.Val("large")).Else(deform.Val("small")).As("size")
		sizes, err := env.Client.Select2(size, deform.CountAll()).From(Orders).
			GroupBy(size).OrderBy(size.Asc()).All(ctx)
		if err != nil || len(sizes) != 2 || sizes[0].V1 != "large" || sizes[0].V2 != 2 || sizes[1].V1 != "small" || sizes[1].V2 != 1 {
			t.Errorf("group by aliased CASE: rows=%+v err=%v", sizes, err)
		}
		distinct, err := env.Client.SelectCol(size).Distinct().From(Orders).OrderBy(size.Desc()).All(ctx)
		if err != nil || !slices.Equal(distinct, []string{"small", "large"}) {
			t.Errorf("distinct order by aliased CASE: rows=%v err=%v", distinct, err)
		}

		// Count wraps the grouped query; a derived table declares the alias again.
		if n, err := env.Client.Select2(size, deform.CountAll()).From(Orders).GroupBy(size).Count(ctx); err != nil || n != 2 {
			t.Errorf("count grouped by alias: %d err=%v", n, err)
		}
		sub := deform.NewSub("s")
		subSize := sub.ColAs(size, "size")
		derived, err := env.Client.SelectCol(subSize).From(sub.From(Orders).GroupBy(size)).OrderBy(subSize.Asc()).All(ctx)
		if err != nil || !slices.Equal(derived, []string{"large", "small"}) {
			t.Errorf("derived table grouped by alias: rows=%v err=%v", derived, err)
		}

		// The alias "name" shadows a real column that GROUP BY would prefer.
		shadow := deform.When(Users.Name.Eq("ann"), deform.Val("first")).Else(deform.Val("rest")).As("name")
		groups, err := env.Client.Select2(shadow, deform.CountAll()).From(Users).
			GroupBy(shadow).OrderBy(shadow.Asc()).All(ctx)
		if err != nil || len(groups) != 2 || groups[0].V2 != 1 || groups[1].V2 != 2 {
			t.Errorf("group by alias shadowing a column: rows=%+v err=%v", groups, err)
		}

		if env.IsPostgres() {
			top, err := env.Client.Select2(size, Orders.Total).DistinctOn(size).From(Orders).
				OrderBy(size.Asc(), Orders.Total.Desc()).All(ctx)
			if err != nil || len(top) != 2 || top[0].V2 != 40 || top[1].V2 != 10 {
				t.Errorf("distinct on alias: rows=%+v err=%v", top, err)
			}
		}
	})
}

func TestExpressionPrimitives_SubqueryInsideMapper(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		seedOrderTotals(t, env)

		type summary struct {
			name    string
			orders  int64
			largest *int64
			any     bool
		}
		got, err := env.Client.Select(func(r *deform.Row) summary {
			own := deform.Alias(Orders, "own")
			mine := own.UserID.EqCol(Users.ID)
			return summary{
				name:    r.Get(Users.Name),
				orders:  r.Get(deform.Scalar(deform.SelectCol(deform.CountAll()).From(own).Where(mine))),
				largest: r.GetPtr(deform.Scalar(deform.SelectCol(deform.Max(own.Total)).From(own).Where(mine))),
				any: r.Get(deform.When(deform.Exists(deform.SelectCol(own.ID).From(own).Where(mine)), deform.CastInt(deform.Val(1))).
					Else(deform.CastInt(deform.Val(0)))) == 1,
			}
		}).From(Users).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil || len(got) != 3 {
			t.Fatalf("rows=%+v err=%v", got, err)
		}
		if a := got[0]; a.name != "ann" || a.orders != 2 || a.largest == nil || *a.largest != 40 || !a.any {
			t.Errorf("ann = %+v", a)
		}
		if b := got[1]; b.name != "bob" || b.orders != 1 || b.largest == nil || *b.largest != 10 || !b.any {
			t.Errorf("bob = %+v", b)
		}
		if c := got[2]; c.name != "cid" || c.orders != 0 || c.largest != nil || c.any {
			t.Errorf("cid = %+v", c)
		}
	})
}

func TestExpressionPrimitives_UntypedParams(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		ids := seedOrderTotals(t, env)
		one, zero := deform.Val(int64(1)), deform.Val(int64(0))

		if v, err := env.Client.SelectCol(one).One(ctx); err != nil || v != 1 {
			t.Errorf("projection: %v err=%v", v, err)
		}
		large, err := env.Client.SelectCol(deform.Sum(deform.When(Orders.Total.Gte(30), one).Else(zero))).From(Orders).One(ctx)
		if err != nil || large != 2 {
			t.Errorf("conditional count: %v err=%v", large, err)
		}
		union, err := env.Client.SelectCol(one).UnionAll(env.Client.SelectCol(deform.Val(int64(2)))).All(ctx)
		if slices.Sort(union); err != nil || !slices.Equal(union, []int64{1, 2}) {
			t.Errorf("union of parameters: %v err=%v", union, err)
		}
		if _, err := env.Client.Update(Users).
			SetExpr(Users.Balance, deform.When(Users.ID.Eq(ids[0]), deform.Val(int64(11))).Else(deform.Val(int64(22)))).
			Where(Users.ID.In(ids...)).Exec(ctx); err != nil {
			t.Errorf("update set case: %v", err)
		}
		balances, err := env.Client.SelectCol(Users.Balance).From(Users).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil || !slices.Equal(balances, []int64{11, 22, 22}) {
			t.Errorf("balances after update: %v err=%v", balances, err)
		}

		cte := deform.NewRecursiveCTE("counter")
		n := cte.AnchorColAs(one, "n")
		counter := cte.AnchorFrom(Users).Where(Users.ID.Eq(ids[0])).UnionAll(func(s *deform.RecursiveStep) *deform.SubQuery {
			s.Next(n, n.Add(1))
			return s.From(cte).Where(n.Lt(4))
		})
		seq, err := env.Client.With(counter).SelectCol(n).From(counter).OrderBy(n.Asc()).All(ctx)
		if err != nil || !slices.Equal(seq, []int64{1, 2, 3, 4}) {
			t.Errorf("recursive anchor parameter: %v err=%v", seq, err)
		}

		// The target columns, not the Go types, decide INSERT ... SELECT parameters.
		at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		tid, err := env.Client.SelectCol(Users.TenantID).From(Users).Limit(1).One(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := env.Client.InsertFrom(Orders).
			Cols(Orders.TenantID, Orders.UserID, Orders.OrderNo, Orders.Total, Orders.PlacedAt).
			Query(deform.SubSelect(deform.Val(tid), deform.Val(ids[2]), deform.Val("c1"), deform.Val(int64(5)), deform.Val(at))).
			Exec(ctx); err != nil {
			t.Errorf("insert select parameters: %v", err)
		}
		placed, err := env.Client.SelectCol(Orders.PlacedAt).From(Orders).Where(Orders.OrderNo.Eq("c1")).One(ctx)
		if err != nil || !placed.Equal(at) {
			t.Errorf("inserted placed_at = %v err=%v", placed, err)
		}

		if !env.IsPostgres() {
			return
		}
		type scalars struct {
			f  float64
			b  bool
			at time.Time
			id pg.UUID
		}
		uid := pg.UUID{0x01, 0x90, 0xa5, 0xe4, 0x7b, 0x3c, 0x7d, 0xef, 0x8a, 0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc, 0xde}
		got, err := env.Client.Select(func(r *deform.Row) scalars {
			return scalars{
				f: r.Get(deform.Val(1.5)), b: r.Get(deform.Val(true)), at: r.Get(deform.Val(at)),
				id: r.Get(deform.When(deform.True(), deform.Val(uid)).Else(deform.Val(uid))),
			}
		}).One(ctx)
		if err != nil || got.f != 1.5 || !got.b || !got.at.Equal(at) || got.id != uid {
			t.Errorf("scalar parameters: %+v err=%v", got, err)
		}
	})
}
