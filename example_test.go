package deform_test

import (
	"fmt"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
)

var Users = deform.NewTable(struct {
	deform.Meta `table:"users" schema:"auth"`
	ID          deform.Col[int64]     `db:"id,pk,auto"`
	Name        deform.Col[string]    `db:"name"`
	ManagerID   deform.NullCol[int64] `db:"manager_id"`
	Balance     deform.Col[int64]     `db:"balance"`
}{})

type UserView struct {
	ID      int64
	Name    string
	Manager *int64
}

func Example() {
	db := deform.NewBuilder(postgres.New()) // deform.NewClient(sqlDB, postgres.New()) to execute

	q := db.Select(func(r *deform.Row) UserView {
		return UserView{ID: r.Get(Users.ID), Name: r.Get(Users.Name), Manager: r.GetPtr(Users.ManagerID)}
	}).From(Users).Where(Users.Balance.Gt(100)).OrderBy(Users.ID.Desc()).Limit(20)
	sql, args, _ := q.ToSQL() // q.All(ctx) returns []UserView
	fmt.Println(sql, args)

	sql, args, _ = db.Update(Users).Set(Users.Balance, 0).Where(Users.ID.Eq(7)).ToSQL()
	fmt.Println(sql, args)
	// Output:
	// SELECT "users"."id", "users"."name", "users"."manager_id" FROM "auth"."users" WHERE "users"."balance" > $1 ORDER BY "users"."id" DESC LIMIT 20 [100]
	// UPDATE "auth"."users" SET "balance" = $1 WHERE "users"."id" = $2 [0 7]
}

func ExampleCompileSelect() {
	db := deform.NewBuilder(postgres.New())

	findByBalance := deform.MustCompileSelect(func(minBal *deform.Params[int64]) *deform.SelectQuery[UserView] {
		return db.Select(func(r *deform.Row) UserView {
			return UserView{ID: r.Get(Users.ID), Name: r.Get(Users.Name), Manager: r.GetPtr(Users.ManagerID)}
		}).From(Users).Where(Users.Balance.GtExpr(minBal.Value())).Limit(20)
	})
	sql, args := findByBalance.Bind(500) // findByBalance.All(ctx, 500) or findByBalance.Prepare(ctx)
	fmt.Println(sql, args)
	// Output:
	// SELECT "users"."id", "users"."name", "users"."manager_id" FROM "auth"."users" WHERE "users"."balance" > $1 LIMIT 20 [500]
}
