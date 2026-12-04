package deform_test

import (
	"context"
	"testing"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
)

type benchMeta struct {
	VipLevel int `json:"vip_level"`
}

var benchUsers = deform.NewTable(struct {
	deform.Meta `table:"users" schema:"auth"`
	ID          deform.Col[int64]         `db:"id,pk,auto"`
	DeptID      deform.Col[int64]         `db:"dept_id"`
	Name        deform.Col[string]        `db:"name"`
	Balance     deform.Col[int64]         `db:"balance"`
	Profile     deform.JSONCol[benchMeta] `db:"profile"`
}{})

var benchOrders = deform.NewTable(struct {
	deform.Meta `table:"orders" schema:"trade"`
	ID          deform.Col[int64]  `db:"id,pk,auto"`
	UserID      deform.Col[int64]  `db:"user_id"`
	Amount      deform.Col[int64]  `db:"amount"`
	Status      deform.Col[string] `db:"status"`
}{})

type benchUserRow struct {
	ID      int64
	Name    string
	Balance int64
}

type benchRows struct {
	n   int
	idx int
}

func (r *benchRows) Next() bool {
	if r.idx >= r.n {
		return false
	}
	r.idx++
	return true
}
func (r *benchRows) Scan(dest ...any) error {
	*(dest[0].(*int64)) = int64(r.idx)
	*(dest[1].(*string)) = "alice"
	*(dest[2].(*int64)) = int64(r.idx * 100)
	return nil
}
func (r *benchRows) Err() error   { return nil }
func (r *benchRows) Close() error { return nil }

type benchExec struct{ rows int }

func (e benchExec) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return nil, nil
}
func (e benchExec) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return &benchRows{n: e.rows}, nil
}

func BenchmarkSelectBuild_Simple(b *testing.B) {
	builder := deform.NewBuilder(postgres.New())
	q := builder.Select(func(r *deform.Row) benchUserRow {
		return benchUserRow{
			ID:      r.Get(benchUsers.ID),
			Name:    r.Get(benchUsers.Name),
			Balance: r.Get(benchUsers.Balance),
		}
	}).From(benchUsers).Where(benchUsers.ID.Eq(1), benchUsers.Balance.Gt(100)).OrderBy(benchUsers.ID.Desc()).Limit(20)

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		sql, args, err := q.ToSQL()
		if err != nil || sql == "" || len(args) != 2 {
			b.Fatalf("unexpected: %q %v %v", sql, args, err)
		}
	}
}

func BenchmarkSelectBuild_ComplexCTELateral(b *testing.B) {
	builder := deform.NewBuilder(postgres.New())

	agg := deform.NewCTE("order_agg")
	aggUID := agg.Col(benchOrders.UserID)
	aggSum := agg.ColAs(deform.Sum(benchOrders.Amount).Filter(benchOrders.Status.Eq("paid")), "paid_sum")
	cte := agg.From(benchOrders).GroupBy(benchOrders.UserID)

	lat := deform.NewLateral("latest_ord")
	latAmt := lat.Col(benchOrders.Amount)
	latSub := lat.From(benchOrders).Where(benchOrders.UserID.EqCol(benchUsers.ID)).OrderBy(benchOrders.ID.Desc()).Limit(1)

	totalPaid := deform.CoalesceVal(aggSum, 0)
	rankExpr := deform.DenseRank().Over(deform.PartitionBy(benchUsers.DeptID).OrderBy(totalPaid.Desc()))
	tierExpr := deform.When(totalPaid.Gte(10000), deform.Val("VIP")).Else(deform.Val("REG"))

	q := builder.With(cte).Select(func(r *deform.Row) struct {
		ID   int64
		Rank int64
		Tier string
		Last *int64
	} {
		return struct {
			ID   int64
			Rank int64
			Tier string
			Last *int64
		}{
			ID:   r.Get(benchUsers.ID),
			Rank: r.Get(rankExpr),
			Tier: r.Get(tierExpr),
			Last: r.GetPtr(latAmt),
		}
	}).From(benchUsers).
		LeftJoin(cte, benchUsers.ID.EqCol(aggUID)).
		LeftJoinLateral(latSub, deform.True()).
		Where(benchUsers.Profile.PathInt("$.vip_level").Gte(2))

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		sql, _, err := q.ToSQL()
		if err != nil || sql == "" {
			b.Fatalf("unexpected err: %v", err)
		}
	}
}

func BenchmarkSelectScan_1000Rows(b *testing.B) {
	client := deform.NewClient(benchExec{rows: 1000}, postgres.New())
	q := client.Select(func(r *deform.Row) benchUserRow {
		return benchUserRow{
			ID:      r.Get(benchUsers.ID),
			Name:    r.Get(benchUsers.Name),
			Balance: r.Get(benchUsers.Balance),
		}
	}).From(benchUsers)
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		rows, err := q.All(ctx)
		if err != nil || len(rows) != 1000 {
			b.Fatalf("unexpected rows: %d %v", len(rows), err)
		}
	}
}

func BenchmarkSelectIter_1000Rows(b *testing.B) {
	client := deform.NewClient(benchExec{rows: 1000}, postgres.New())
	q := client.Select(func(r *deform.Row) benchUserRow {
		return benchUserRow{
			ID:      r.Get(benchUsers.ID),
			Name:    r.Get(benchUsers.Name),
			Balance: r.Get(benchUsers.Balance),
		}
	}).From(benchUsers)
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		var sum int64
		for row, err := range q.Iter(ctx) {
			if err != nil {
				b.Fatal(err)
			}
			sum += row.Balance
		}
		if sum == 0 {
			b.Fatal("empty sum")
		}
	}
}

// Realistic request path: construct a fresh query with new parameters, then compile.
func BenchmarkSelectConstructAndBuild_Simple(b *testing.B) {
	builder := deform.NewBuilder(postgres.New())
	b.ReportAllocs()
	var i int64
	for b.Loop() {
		i++
		q := builder.Select(func(r *deform.Row) benchUserRow {
			return benchUserRow{ID: r.Get(benchUsers.ID), Name: r.Get(benchUsers.Name), Balance: r.Get(benchUsers.Balance)}
		}).From(benchUsers).Where(benchUsers.ID.Eq(i), benchUsers.Balance.Gt(100)).OrderBy(benchUsers.ID.Desc()).Limit(20)
		sql, args, err := q.ToSQL()
		if err != nil || sql == "" || len(args) != 2 {
			b.Fatalf("unexpected: %q %v %v", sql, args, err)
		}
	}
}

func BenchmarkInsertConstructAndBuild(b *testing.B) {
	builder := deform.NewBuilder(postgres.New())
	b.ReportAllocs()
	var i int64
	for b.Loop() {
		i++
		sql, args, err := builder.Insert(benchUsers).Set(benchUsers.DeptID, i).Set(benchUsers.Name, "alice").Set(benchUsers.Balance, 100).ToSQL()
		if err != nil || sql == "" || len(args) != 3 {
			b.Fatalf("unexpected: %q %v %v", sql, args, err)
		}
	}
}

func BenchmarkUpdateConstructAndBuild(b *testing.B) {
	builder := deform.NewBuilder(postgres.New())
	b.ReportAllocs()
	var i int64
	for b.Loop() {
		i++
		sql, args, err := builder.Update(benchUsers).Set(benchUsers.Name, "bob").Set(benchUsers.Balance, i).Where(benchUsers.ID.Eq(i)).ToSQL()
		if err != nil || sql == "" || len(args) != 3 {
			b.Fatalf("unexpected: %q %v %v", sql, args, err)
		}
	}
}

// Floor for the scan benchmarks: the same mock rows read by hand-written code.
func BenchmarkHandWrittenScan_1000Rows(b *testing.B) {
	ctx := context.Background()
	b.ReportAllocs()
	for b.Loop() {
		rows, _ := benchExec{rows: 1000}.QueryContext(ctx, "")
		var out []benchUserRow
		for rows.Next() {
			var u benchUserRow
			if err := rows.Scan(&u.ID, &u.Name, &u.Balance); err != nil {
				b.Fatal(err)
			}
			out = append(out, u)
		}
		rows.Close()
		if len(out) != 1000 {
			b.Fatal(len(out))
		}
	}
}
