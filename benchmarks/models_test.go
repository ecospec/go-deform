package benchmarks

import (
	"github.com/ecospec/go-deform"
	"github.com/go-jet/jet/v2/postgres"
	"github.com/uptrace/bun"
)

// Every library models the same two tables:
//
//	auth.users  (id, dept_id, name, balance)
//	trade.orders(id, user_id, amount, status)

// ---- go-deform ----

var dUsers = deform.NewTable(struct {
	deform.Meta `table:"users" schema:"auth"`
	ID          deform.Col[int64]  `db:"id,pk,auto"`
	DeptID      deform.Col[int64]  `db:"dept_id"`
	Name        deform.Col[string] `db:"name"`
	Balance     deform.Col[int64]  `db:"balance"`
}{})

var dOrders = deform.NewTable(struct {
	deform.Meta `table:"orders" schema:"trade"`
	ID          deform.Col[int64]  `db:"id,pk,auto"`
	UserID      deform.Col[int64]  `db:"user_id"`
	Amount      deform.Col[int64]  `db:"amount"`
	Status      deform.Col[string] `db:"status"`
}{})

// ---- shared row type (database/sql, sqlx, gorm, goqu) ----

type User struct {
	ID      int64  `db:"id" gorm:"column:id;primaryKey" goqu:"skipinsert"`
	DeptID  int64  `db:"dept_id" gorm:"column:dept_id"`
	Name    string `db:"name" gorm:"column:name"`
	Balance int64  `db:"balance" gorm:"column:balance"`
}

func (User) TableName() string { return "auth.users" }

// UserRow is the three-column projection every read benchmark returns.
type UserRow struct {
	ID      int64  `db:"id" gorm:"column:id"`
	Name    string `db:"name" gorm:"column:name"`
	Balance int64  `db:"balance" gorm:"column:balance"`
}

// ---- bun ----

type BunUser struct {
	bun.BaseModel `bun:"table:auth.users,alias:users"`
	ID            int64  `bun:"id,pk,autoincrement"`
	DeptID        int64  `bun:"dept_id"`
	Name          string `bun:"name"`
	Balance       int64  `bun:"balance"`
}

type BunOrder struct {
	bun.BaseModel `bun:"table:trade.orders,alias:orders"`
	ID            int64  `bun:"id,pk,autoincrement"`
	UserID        int64  `bun:"user_id"`
	Amount        int64  `bun:"amount"`
	Status        string `bun:"status"`
}

// ---- go-jet (hand-written equivalent of its generated table code) ----

type jetUsersTable struct {
	postgres.Table
	ID      postgres.ColumnInteger
	DeptID  postgres.ColumnInteger
	Name    postgres.ColumnString
	Balance postgres.ColumnInteger
}

func newJetUsers() *jetUsersTable {
	id, dept, name, balance := postgres.IntegerColumn("id"), postgres.IntegerColumn("dept_id"), postgres.StringColumn("name"), postgres.IntegerColumn("balance")
	return &jetUsersTable{Table: postgres.NewTable("auth", "users", "", id, dept, name, balance), ID: id, DeptID: dept, Name: name, Balance: balance}
}

type jetOrdersTable struct {
	postgres.Table
	ID     postgres.ColumnInteger
	UserID postgres.ColumnInteger
	Amount postgres.ColumnInteger
	Status postgres.ColumnString
}

func newJetOrders() *jetOrdersTable {
	id, user, amount, status := postgres.IntegerColumn("id"), postgres.IntegerColumn("user_id"), postgres.IntegerColumn("amount"), postgres.StringColumn("status")
	return &jetOrdersTable{Table: postgres.NewTable("trade", "orders", "", id, user, amount, status), ID: id, UserID: user, Amount: amount, Status: status}
}

var (
	jUsers  = newJetUsers()
	jOrders = newJetOrders()
)

// Users is the destination type jet's result mapper expects for "users.*" columns.
type Users struct {
	ID      int64 `sql:"primary_key"`
	Name    string
	Balance int64
}
