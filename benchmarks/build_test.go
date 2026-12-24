package benchmarks

import (
	"testing"

	sq "github.com/Masterminds/squirrel"
	"github.com/doug-martin/goqu/v9"
	_ "github.com/doug-martin/goqu/v9/dialect/postgres"
	"github.com/ecospec/go-deform"
	dpostgres "github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/fn"
	"github.com/go-jet/jet/v2/postgres"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	gpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/ecospec/go-deform/benchmarks/fakedb"
)

// Query-building benchmarks construct a fresh query with new parameter values
// on every iteration and render it to SQL text (plus bound arguments where the
// library separates them). That is what a request handler pays per query.
// Shared, reusable objects (dialects, *gorm.DB, *bun.DB) are created once.
//
// The four shapes are the same for every library:
//
//	SelectSimple:  SELECT id, name, balance FROM auth.users
//	               WHERE id = ? AND balance > ? ORDER BY id DESC LIMIT 20
//	SelectComplex: SELECT u.id, u.name, SUM(o.amount) FROM auth.users JOIN trade.orders ...
//	               WHERE status = ? AND balance > ? AND dept_id IN (5 values)
//	               GROUP BY ... HAVING SUM(o.amount) > ? ORDER BY SUM DESC LIMIT 10 OFFSET 20
//	Insert:        INSERT INTO auth.users (dept_id, name, balance) VALUES (?, ?, ?)
//	Update:        UPDATE auth.users SET name = ?, balance = ? WHERE id = ?

type builder struct {
	name string
	// Each returns the SQL text and the number of bound arguments.
	selectSimple, selectComplex, insert, update func(i int64) (string, int)
}

type complexRow struct {
	ID    int64
	Name  string
	Total int64
}

func builders() []builder {
	dq := deform.NewBuilder(dpostgres.New())
	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	gq := goqu.Dialect("postgres")
	gdb, err := gorm.Open(gpostgres.New(gpostgres.Config{Conn: fakedb.Open(1)}), &gorm.Config{
		DryRun: true, SkipDefaultTransaction: true, Logger: logger.Discard,
	})
	if err != nil {
		panic(err)
	}
	bdb := bun.NewDB(fakedb.Open(1), pgdialect.New())
	depts := []int64{1, 2, 3, 4, 5}

	return []builder{
		{
			name: "deform",
			selectSimple: func(i int64) (string, int) {
				s, a, err := dq.Select(func(r *deform.Row) UserRow {
					return UserRow{ID: r.Get(dUsers.ID), Name: r.Get(dUsers.Name), Balance: r.Get(dUsers.Balance)}
				}).From(dUsers).Where(dUsers.ID.Eq(i), dUsers.Balance.Gt(100)).OrderBy(dUsers.ID.Desc()).Limit(20).ToSQL()
				must(err)
				return s, len(a)
			},
			selectComplex: func(i int64) (string, int) {
				total := fn.Sum(dOrders.Amount)
				s, a, err := dq.Select(func(r *deform.Row) complexRow {
					return complexRow{ID: r.Get(dUsers.ID), Name: r.Get(dUsers.Name), Total: r.Get(total.NotNull())}
				}).From(dUsers).Join(dOrders, dOrders.UserID.EqExpr(dUsers.ID)).
					Where(dOrders.Status.Eq("paid"), dUsers.Balance.Gt(i), dUsers.DeptID.In(depts)).
					GroupBy(dUsers.ID, dUsers.Name).Having(total.Gt(1000)).OrderBy(total.Desc()).Limit(10).Offset(20).ToSQL()
				must(err)
				return s, len(a)
			},
			insert: func(i int64) (string, int) {
				s, a, err := dq.Insert(dUsers).Set(dUsers.DeptID, i).Set(dUsers.Name, "alice").Set(dUsers.Balance, 100).ToSQL()
				must(err)
				return s, len(a)
			},
			update: func(i int64) (string, int) {
				s, a, err := dq.Update(dUsers).Set(dUsers.Name, "bob").Set(dUsers.Balance, i).Where(dUsers.ID.Eq(i)).ToSQL()
				must(err)
				return s, len(a)
			},
		},
		{
			name: "squirrel",
			selectSimple: func(i int64) (string, int) {
				s, a, err := psql.Select("id", "name", "balance").From("auth.users").
					Where(sq.Eq{"id": i}).Where(sq.Gt{"balance": 100}).OrderBy("id DESC").Limit(20).ToSql()
				must(err)
				return s, len(a)
			},
			selectComplex: func(i int64) (string, int) {
				s, a, err := psql.Select("users.id", "users.name", "SUM(orders.amount)").From("auth.users").
					Join("trade.orders ON orders.user_id = users.id").
					Where(sq.Eq{"orders.status": "paid"}).Where(sq.Gt{"users.balance": i}).Where(sq.Eq{"users.dept_id": depts}).
					GroupBy("users.id", "users.name").Having("SUM(orders.amount) > ?", 1000).
					OrderBy("SUM(orders.amount) DESC").Limit(10).Offset(20).ToSql()
				must(err)
				return s, len(a)
			},
			insert: func(i int64) (string, int) {
				s, a, err := psql.Insert("auth.users").Columns("dept_id", "name", "balance").Values(i, "alice", 100).ToSql()
				must(err)
				return s, len(a)
			},
			update: func(i int64) (string, int) {
				s, a, err := psql.Update("auth.users").Set("name", "bob").Set("balance", i).Where(sq.Eq{"id": i}).ToSql()
				must(err)
				return s, len(a)
			},
		},
		{
			name: "goqu",
			selectSimple: func(i int64) (string, int) {
				s, a, err := gq.From(goqu.S("auth").Table("users")).Select("id", "name", "balance").
					Where(goqu.C("id").Eq(i), goqu.C("balance").Gt(100)).Order(goqu.C("id").Desc()).Limit(20).Prepared(true).ToSQL()
				must(err)
				return s, len(a)
			},
			selectComplex: func(i int64) (string, int) {
				total := goqu.SUM(goqu.I("orders.amount"))
				s, a, err := gq.From(goqu.S("auth").Table("users")).
					Join(goqu.S("trade").Table("orders"), goqu.On(goqu.I("orders.user_id").Eq(goqu.I("users.id")))).
					Select(goqu.I("users.id"), goqu.I("users.name"), total).
					Where(goqu.I("orders.status").Eq("paid"), goqu.I("users.balance").Gt(i), goqu.I("users.dept_id").In(depts)).
					GroupBy(goqu.I("users.id"), goqu.I("users.name")).Having(total.Gt(1000)).
					Order(total.Desc()).Limit(10).Offset(20).Prepared(true).ToSQL()
				must(err)
				return s, len(a)
			},
			insert: func(i int64) (string, int) {
				s, a, err := gq.Insert(goqu.S("auth").Table("users")).Cols("dept_id", "name", "balance").
					Vals(goqu.Vals{i, "alice", 100}).Prepared(true).ToSQL()
				must(err)
				return s, len(a)
			},
			update: func(i int64) (string, int) {
				s, a, err := gq.Update(goqu.S("auth").Table("users")).Set(goqu.Record{"name": "bob", "balance": i}).
					Where(goqu.C("id").Eq(i)).Prepared(true).ToSQL()
				must(err)
				return s, len(a)
			},
		},
		{
			name: "jet",
			selectSimple: func(i int64) (string, int) {
				s, a := postgres.SELECT(jUsers.ID, jUsers.Name, jUsers.Balance).FROM(jUsers).
					WHERE(jUsers.ID.EQ(postgres.Int(i)).AND(jUsers.Balance.GT(postgres.Int(100)))).
					ORDER_BY(jUsers.ID.DESC()).LIMIT(20).Sql()
				return s, len(a)
			},
			selectComplex: func(i int64) (string, int) {
				total := postgres.SUMi(jOrders.Amount)
				s, a := postgres.SELECT(jUsers.ID, jUsers.Name, total).
					FROM(jUsers.INNER_JOIN(jOrders, jOrders.UserID.EQ(jUsers.ID))).
					WHERE(jOrders.Status.EQ(postgres.String("paid")).AND(jUsers.Balance.GT(postgres.Int(i))).
						AND(jUsers.DeptID.IN(postgres.Int(1), postgres.Int(2), postgres.Int(3), postgres.Int(4), postgres.Int(5)))).
					GROUP_BY(jUsers.ID, jUsers.Name).HAVING(total.GT(postgres.Int(1000))).
					ORDER_BY(total.DESC()).LIMIT(10).OFFSET(20).Sql()
				return s, len(a)
			},
			insert: func(i int64) (string, int) {
				s, a := jUsers.INSERT(jUsers.DeptID, jUsers.Name, jUsers.Balance).VALUES(i, "alice", 100).Sql()
				return s, len(a)
			},
			update: func(i int64) (string, int) {
				s, a := jUsers.UPDATE(jUsers.Name, jUsers.Balance).SET("bob", i).WHERE(jUsers.ID.EQ(postgres.Int(i))).Sql()
				return s, len(a)
			},
		},
		{
			// GORM in DryRun mode builds the statement without executing it.
			name: "gorm",
			selectSimple: func(i int64) (string, int) {
				var out []UserRow
				st := gdb.Model(&User{}).Select("id", "name", "balance").Where("id = ?", i).Where("balance > ?", 100).
					Order("id DESC").Limit(20).Find(&out).Statement
				return st.SQL.String(), len(st.Vars)
			},
			selectComplex: func(i int64) (string, int) {
				var out []complexRow
				st := gdb.Table("auth.users").Select("users.id, users.name, SUM(orders.amount)").
					Joins("JOIN trade.orders ON orders.user_id = users.id").
					Where("orders.status = ?", "paid").Where("users.balance > ?", i).Where("users.dept_id IN ?", depts).
					Group("users.id, users.name").Having("SUM(orders.amount) > ?", 1000).
					Order("SUM(orders.amount) DESC").Limit(10).Offset(20).Find(&out).Statement
				return st.SQL.String(), len(st.Vars)
			},
			insert: func(i int64) (string, int) {
				st := gdb.Create(&User{DeptID: i, Name: "alice", Balance: 100}).Statement
				return st.SQL.String(), len(st.Vars)
			},
			update: func(i int64) (string, int) {
				st := gdb.Model(&User{}).Where("id = ?", i).Updates(map[string]any{"name": "bob", "balance": i}).Statement
				return st.SQL.String(), len(st.Vars)
			},
		},
		{
			// bun interpolates arguments into the SQL text instead of binding them.
			name: "bun",
			selectSimple: func(i int64) (string, int) {
				return bdb.NewSelect().Model((*BunUser)(nil)).Column("id", "name", "balance").
					Where("id = ?", i).Where("balance > ?", 100).Order("id DESC").Limit(20).String(), 0
			},
			selectComplex: func(i int64) (string, int) {
				return bdb.NewSelect().TableExpr("auth.users").ColumnExpr("users.id, users.name, SUM(orders.amount)").
					Join("JOIN trade.orders ON orders.user_id = users.id").
					Where("orders.status = ?", "paid").Where("users.balance > ?", i).Where("users.dept_id IN (?)", bun.List(depts)).
					GroupExpr("users.id, users.name").Having("SUM(orders.amount) > ?", 1000).
					OrderExpr("SUM(orders.amount) DESC").Limit(10).Offset(20).String(), 0
			},
			insert: func(i int64) (string, int) {
				return bdb.NewInsert().Model(&BunUser{DeptID: i, Name: "alice", Balance: 100}).String(), 0
			},
			update: func(i int64) (string, int) {
				return bdb.NewUpdate().Model((*BunUser)(nil)).Set("name = ?", "bob").Set("balance = ?", i).
					Where("id = ?", i).String(), 0
			},
		},
	}
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func BenchmarkBuild(b *testing.B) {
	for _, shape := range []struct {
		name string
		pick func(builder) func(int64) (string, int)
	}{
		{"SelectSimple", func(x builder) func(int64) (string, int) { return x.selectSimple }},
		{"SelectComplex", func(x builder) func(int64) (string, int) { return x.selectComplex }},
		{"Insert", func(x builder) func(int64) (string, int) { return x.insert }},
		{"Update", func(x builder) func(int64) (string, int) { return x.update }},
	} {
		for _, lib := range builders() {
			build := shape.pick(lib)
			b.Run("shape="+shape.name+"/lib="+lib.name, func(b *testing.B) {
				b.ReportAllocs()
				var i int64
				for b.Loop() {
					i++
					if s, _ := build(i + 1000); s == "" {
						b.Fatal("empty SQL")
					}
				}
			})
		}
	}
}

// TestBuildOutputs prints every library's SQL so a reader can confirm the
// benchmarked queries are equivalent; run with -v to see them.
func TestBuildOutputs(t *testing.T) {
	for _, lib := range builders() {
		for name, f := range map[string]func(int64) (string, int){
			"SelectSimple": lib.selectSimple, "SelectComplex": lib.selectComplex, "Insert": lib.insert, "Update": lib.update,
		} {
			s, n := f(1000)
			if s == "" {
				t.Fatalf("%s/%s: empty SQL", lib.name, name)
			}
			t.Logf("%-13s %-8s args=%d  %s", name, lib.name, n, s)
		}
	}
}
