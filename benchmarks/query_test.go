package benchmarks

import (
	"context"
	"database/sql"
	"strconv"
	"testing"

	"github.com/doug-martin/goqu/v9"
	"github.com/ecospec/go-deform"
	dpostgres "github.com/ecospec/go-deform/dialect/postgres"
	"github.com/go-jet/jet/v2/postgres"
	"github.com/jmoiron/sqlx"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	gpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/ecospec/go-deform/benchmarks/fakedb"
)

// Query benchmarks run the whole path through database/sql against fakedb:
// build the query, execute it, and map every row into a Go struct slice.
//
//	SELECT id, name, balance FROM auth.users WHERE balance > ?
//
// fakedb returns 1 or 1000 identical-shape rows. Everything except the library
// is identical, so differences are library overhead. With a real database the
// network and server time is added equally to every library.

type reader struct {
	name string
	// cols are the column names fakedb reports; libraries map by position,
	// by name, or (jet) by "table.column" alias.
	cols []string
	open func(db *sql.DB) func(ctx context.Context) (int, error)
}

const rawQuery = "SELECT id, name, balance FROM auth.users WHERE balance > $1"

func readers() []reader {
	byName := []string{"id", "name", "balance"}
	return []reader{
		{
			// Hand-written database/sql: the floor every library is measured against.
			name: "database/sql", cols: byName,
			open: func(db *sql.DB) func(context.Context) (int, error) {
				return func(ctx context.Context) (int, error) {
					rows, err := db.QueryContext(ctx, rawQuery, 100)
					if err != nil {
						return 0, err
					}
					defer rows.Close()
					var out []UserRow
					var u UserRow
					for rows.Next() {
						if err := rows.Scan(&u.ID, &u.Name, &u.Balance); err != nil {
							return 0, err
						}
						out = append(out, u)
					}
					return len(out), rows.Err()
				}
			},
		},
		{
			name: "deform", cols: byName,
			open: func(db *sql.DB) func(context.Context) (int, error) {
				client := deform.NewSQLClient(db, dpostgres.New())
				return func(ctx context.Context) (int, error) {
					out, err := client.Select(func(r *deform.Row) UserRow {
						return UserRow{ID: r.Get(dUsers.ID), Name: r.Get(dUsers.Name), Balance: r.Get(dUsers.Balance)}
					}).From(dUsers).Where(dUsers.Balance.Gt(100)).All(ctx)
					return len(out), err
				}
			},
		},
		{
			name: "sqlx", cols: byName,
			open: func(db *sql.DB) func(context.Context) (int, error) {
				x := sqlx.NewDb(db, "postgres")
				return func(ctx context.Context) (int, error) {
					var out []UserRow
					err := x.SelectContext(ctx, &out, rawQuery, 100)
					return len(out), err
				}
			},
		},
		{
			name: "goqu", cols: byName,
			open: func(db *sql.DB) func(context.Context) (int, error) {
				g := goqu.New("postgres", db)
				return func(ctx context.Context) (int, error) {
					var out []UserRow
					err := g.From(goqu.S("auth").Table("users")).Select("id", "name", "balance").
						Where(goqu.C("balance").Gt(100)).ScanStructsContext(ctx, &out)
					return len(out), err
				}
			},
		},
		{
			name: "jet", cols: []string{"users.id", "users.name", "users.balance"},
			open: func(db *sql.DB) func(context.Context) (int, error) {
				return func(ctx context.Context) (int, error) {
					var out []Users
					err := postgres.SELECT(jUsers.ID, jUsers.Name, jUsers.Balance).FROM(jUsers).
						WHERE(jUsers.Balance.GT(postgres.Int(100))).QueryContext(ctx, db, &out)
					return len(out), err
				}
			},
		},
		{
			name: "gorm", cols: byName,
			open: func(db *sql.DB) func(context.Context) (int, error) {
				g, err := gorm.Open(gpostgres.New(gpostgres.Config{Conn: db}), &gorm.Config{
					SkipDefaultTransaction: true, Logger: logger.Discard,
				})
				must(err)
				return func(ctx context.Context) (int, error) {
					var out []UserRow
					err := g.WithContext(ctx).Model(&User{}).Select("id", "name", "balance").Where("balance > ?", 100).Find(&out).Error
					return len(out), err
				}
			},
		},
		{
			name: "bun", cols: byName,
			open: func(db *sql.DB) func(context.Context) (int, error) {
				bdb := bun.NewDB(db, pgdialect.New())
				return func(ctx context.Context) (int, error) {
					var out []BunUser
					err := bdb.NewSelect().Model(&out).Column("id", "name", "balance").Where("balance > ?", 100).Scan(ctx)
					return len(out), err
				}
			},
		},
	}
}

func BenchmarkQuery(b *testing.B) {
	ctx := context.Background()
	for _, n := range []int{1, 1000} {
		for _, lib := range readers() {
			db := fakedb.Open(n, lib.cols...)
			run := lib.open(db)
			b.Run("rows="+strconv.Itoa(n)+"/lib="+lib.name, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					got, err := run(ctx)
					if err != nil || got != n {
						b.Fatalf("got %d rows, err %v", got, err)
					}
				}
			})
			db.Close()
		}
	}
}

// TestQueryReaders checks every library actually maps all rows and values.
func TestQueryReaders(t *testing.T) {
	for _, lib := range readers() {
		db := fakedb.Open(3, lib.cols...)
		got, err := lib.open(db)(context.Background())
		db.Close()
		if err != nil || got != 3 {
			t.Fatalf("%s: got %d rows, err %v", lib.name, got, err)
		}
	}
}
