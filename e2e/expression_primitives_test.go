package e2e

import (
	"slices"
	"testing"

	"github.com/ecospec/go-deform"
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
