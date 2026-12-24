package benchmarks

import (
	"context"
	"database/sql"
	"strconv"
	"testing"

	"github.com/ecospec/go-deform"
	dpostgres "github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/fn"
	"github.com/jmoiron/sqlx"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	gpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/ecospec/go-deform/benchmarks/fakedb"
)

// Prepared / precompiled query benchmarks compare steady-state execution when
// the query shape is known ahead of time:
//
//	SELECT id, name, balance FROM auth.users WHERE balance > $1
//
// Each library uses its idiomatic prepared / precompiled mechanism:
//   - database/sql:    db.PrepareContext + hand-written rows.Scan (floor)
//   - deform:          L1 CompileSelect (type-safe precompiled template, no *sql.Stmt)
//   - deform-stmt:     L1+L2 CompileSelect + Prepare (precompiled template + *sql.Stmt)
//   - sqlx:            PreparexContext + stmt.SelectContext (prewritten SQL)
//   - bun:             bdb.PrepareContext + bdb.ScanRows (prewritten SQL)
//   - gorm:            PrepareStmt: true statement cache

type preparedReader struct {
	name string
	cols []string
	open func(ctx context.Context, db *sql.DB) (run func(context.Context, int64) (int, error), closeFn func())
}

func preparedReaders() []preparedReader {
	byName := []string{"id", "name", "balance"}
	return []preparedReader{
		{
			name: "database/sql", cols: byName,
			open: func(ctx context.Context, db *sql.DB) (func(context.Context, int64) (int, error), func()) {
				stmt, err := db.PrepareContext(ctx, rawQuery)
				must(err)
				return func(ctx context.Context, minBal int64) (int, error) {
					rows, err := stmt.QueryContext(ctx, minBal)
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
				}, func() { _ = stmt.Close() }
			},
		},
		{
			name: "deform", cols: byName,
			open: func(_ context.Context, db *sql.DB) (func(context.Context, int64) (int, error), func()) {
				client := deform.NewSQLClient(db, dpostgres.New())
				compiled := deform.MustCompileSelect(func(minBal *deform.Params[int64]) *deform.SelectQuery[UserRow] {
					return client.Select(func(r *deform.Row) UserRow {
						return UserRow{ID: r.Get(dUsers.ID), Name: r.Get(dUsers.Name), Balance: r.Get(dUsers.Balance)}
					}).From(dUsers).Where(dUsers.Balance.GtExpr(minBal.Value()))
				})
				return func(ctx context.Context, minBal int64) (int, error) {
					out, err := compiled.All(ctx, minBal)
					return len(out), err
				}, func() {}
			},
		},
		{
			name: "deform-stmt", cols: byName,
			open: func(ctx context.Context, db *sql.DB) (func(context.Context, int64) (int, error), func()) {
				client := deform.NewSQLClient(db, dpostgres.New())
				compiled := deform.MustCompileSelect(func(minBal *deform.Params[int64]) *deform.SelectQuery[UserRow] {
					return client.Select(func(r *deform.Row) UserRow {
						return UserRow{ID: r.Get(dUsers.ID), Name: r.Get(dUsers.Name), Balance: r.Get(dUsers.Balance)}
					}).From(dUsers).Where(dUsers.Balance.GtExpr(minBal.Value()))
				})
				stmt, err := compiled.Prepare(ctx)
				must(err)
				return func(ctx context.Context, minBal int64) (int, error) {
					out, err := stmt.All(ctx, minBal)
					return len(out), err
				}, func() { _ = stmt.Close() }
			},
		},
		{
			name: "sqlx", cols: byName,
			open: func(ctx context.Context, db *sql.DB) (func(context.Context, int64) (int, error), func()) {
				x := sqlx.NewDb(db, "postgres")
				stmt, err := x.PreparexContext(ctx, rawQuery)
				must(err)
				return func(ctx context.Context, minBal int64) (int, error) {
					var out []UserRow
					err := stmt.SelectContext(ctx, &out, minBal)
					return len(out), err
				}, func() { _ = stmt.Close() }
			},
		},
		{
			name: "bun", cols: byName,
			open: func(ctx context.Context, db *sql.DB) (func(context.Context, int64) (int, error), func()) {
				bdb := bun.NewDB(db, pgdialect.New())
				stmt, err := bdb.PrepareContext(ctx, rawQuery)
				must(err)
				return func(ctx context.Context, minBal int64) (int, error) {
					rows, err := stmt.QueryContext(ctx, minBal)
					if err != nil {
						return 0, err
					}
					var out []BunUser
					err = bdb.ScanRows(ctx, rows, &out)
					return len(out), err
				}, func() { _ = stmt.Close() }
			},
		},
		{
			name: "gorm", cols: byName,
			open: func(_ context.Context, db *sql.DB) (func(context.Context, int64) (int, error), func()) {
				g, err := gorm.Open(gpostgres.New(gpostgres.Config{Conn: db}), &gorm.Config{
					PrepareStmt:            true,
					SkipDefaultTransaction: true,
					Logger:                 logger.Discard,
				})
				must(err)
				return func(ctx context.Context, minBal int64) (int, error) {
					var out []UserRow
					err := g.WithContext(ctx).Model(&User{}).Select("id", "name", "balance").Where("balance > ?", minBal).Find(&out).Error
					return len(out), err
				}, func() {}
			},
		},
	}
}

func BenchmarkPreparedQuery(b *testing.B) {
	ctx := context.Background()
	for _, n := range []int{1, 1000} {
		for _, lib := range preparedReaders() {
			db := fakedb.Open(n, lib.cols...)
			run, closeFn := lib.open(ctx, db)
			b.Run("rows="+strconv.Itoa(n)+"/lib="+lib.name, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					got, err := run(ctx, 100)
					if err != nil || got != n {
						b.Fatalf("got %d rows, err %v", got, err)
					}
				}
			})
			closeFn()
			db.Close()
		}
	}
}

// BenchmarkPreparedBind measures parameter binding on precompiled deform
// templates for the same four query shapes as BenchmarkBuild.
func BenchmarkPreparedBind(b *testing.B) {
	dq := deform.NewBuilder(dpostgres.New())
	depts := []int64{1, 2, 3, 4, 5}

	selSimple := deform.MustCompileSelect(func(id *deform.Params[int64]) *deform.SelectQuery[UserRow] {
		return dq.Select(func(r *deform.Row) UserRow {
			return UserRow{ID: r.Get(dUsers.ID), Name: r.Get(dUsers.Name), Balance: r.Get(dUsers.Balance)}
		}).From(dUsers).Where(dUsers.ID.EqExpr(id.Value()), dUsers.Balance.Gt(100)).OrderBy(dUsers.ID.Desc()).Limit(20)
	})
	selComplex := deform.MustCompileSelect(func(minBal *deform.Params[int64]) *deform.SelectQuery[complexRow] {
		total := fn.Sum(dOrders.Amount)
		return dq.Select(func(r *deform.Row) complexRow {
			return complexRow{ID: r.Get(dUsers.ID), Name: r.Get(dUsers.Name), Total: r.Get(total.NotNull())}
		}).From(dUsers).Join(dOrders, dOrders.UserID.EqExpr(dUsers.ID)).
			Where(dOrders.Status.Eq("paid"), dUsers.Balance.GtExpr(minBal.Value()), dUsers.DeptID.In(depts)).
			GroupBy(dUsers.ID, dUsers.Name).Having(total.Gt(1000)).OrderBy(total.Desc()).Limit(10).Offset(20)
	})
	ins := deform.MustCompileExec(func(deptID *deform.Params[int64]) deform.Statement {
		return dq.Insert(dUsers).SetExpr(dUsers.DeptID, deptID.Value()).Set(dUsers.Name, "alice").Set(dUsers.Balance, 100)
	})
	upd := deform.MustCompileExec(func(val *deform.Params[int64]) deform.Statement {
		v := val.Value()
		return dq.Update(dUsers).Set(dUsers.Name, "bob").SetExpr(dUsers.Balance, v).Where(dUsers.ID.EqExpr(v))
	})

	for _, tc := range []struct {
		shape string
		bind  func(int64) (string, []any, error)
	}{
		{"SelectSimple", selSimple.ToSQL},
		{"SelectComplex", selComplex.ToSQL},
		{"Insert", ins.ToSQL},
		{"Update", upd.ToSQL},
	} {
		b.Run("shape="+tc.shape+"/lib=deform", func(b *testing.B) {
			b.ReportAllocs()
			var i int64
			for b.Loop() {
				i++
				if s, a, err := tc.bind(i + 1000); err != nil || s == "" || len(a) == 0 {
					b.Fatalf("empty SQL/args or err: %v", err)
				}
			}
		})
	}
}

func TestPreparedReaders(t *testing.T) {
	ctx := context.Background()
	for _, lib := range preparedReaders() {
		db := fakedb.Open(3, lib.cols...)
		run, closeFn := lib.open(ctx, db)
		got, err := run(ctx, 100)
		closeFn()
		db.Close()
		if err != nil || got != 3 {
			t.Fatalf("%s: got %d rows, err %v", lib.name, got, err)
		}
	}
}
