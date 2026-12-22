package deform

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
)

type writeSQL interface{ ToSQL() (string, []any, error) }

type writeTxSession struct{ *writeExec }

func (*writeTxSession) Commit(context.Context) error   { return nil }
func (*writeTxSession) Rollback(context.Context) error { return nil }

func checkWrite(t *testing.T, q writeSQL, want string, args ...any) {
	t.Helper()
	got, actual, err := q.ToSQL()
	if err != nil || got != want || !reflect.DeepEqual(actual, args) {
		t.Fatalf("SQL=%q args=%#v err=%v; want %q %#v", got, actual, err, want, args)
	}
}
func writeError(t *testing.T, q writeSQL, want error) {
	t.Helper()
	_, _, err := q.ToSQL()
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

type writeExec struct {
	queries []string
	args    [][]any
	rows    []*selectRows
	failAt  int
	err     error
	ctx     context.Context
}

func (e *writeExec) ExecContext(ctx context.Context, q string, args ...any) (Result, error) {
	e.ctx = ctx
	e.queries = append(e.queries, q)
	e.args = append(e.args, slices.Clone(args))
	if e.failAt == len(e.queries) {
		return nil, e.err
	}
	return writeResult(1), nil
}
func (e *writeExec) QueryContext(ctx context.Context, q string, args ...any) (Rows, error) {
	_, err := e.ExecContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	r := e.rows[0]
	e.rows = e.rows[1:]
	return r, nil
}

type writeResult int64

func (r writeResult) RowsAffected() (int64, error) { return int64(r), nil }
func (r writeResult) LastInsertId() (int64, error) { return 42, nil }

type writeTx struct{ *writeExec }

func (*writeTx) Commit(context.Context) error   { return nil }
func (*writeTx) Rollback(context.Context) error { return nil }

func TestWrite_InsertGoldens(t *testing.T) {
	u := usersForExpr()
	for _, tt := range []struct {
		name     string
		d        dialect.Dialect
		table, p string
	}{
		{"pg", postgres.New(), `"auth"."users"`, "$1"}, {"mysql", mysql.New(), "`users`", "?"}, {"legacy", mysql.New(mysql.WithLegacyValuesFunc()), "`users`", "?"}, {"sqlite", sqlite.New(), `"users"`, "?"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := NewBuilder(tt.d)
			quote := `"`
			if tt.name == "mysql" || tt.name == "legacy" {
				quote = "`"
			}
			id := func(s string) string { return quote + s + quote }
			q := c.Insert(u).Set(u.ID, int64(0)).Set(u.Name, "").SetOpt(u.Name, new("Bob")).SetOpt(u.Name, (*string)(nil)).SetNull(u.ManagerID).SetJSON(u.Data, exprMeta{VIP: 3}).SetExpr(u.Balance, u.Balance.Add(2))
			p2, p3, p4 := tt.p, tt.p, tt.p
			if tt.name == "pg" {
				p2, p3, p4 = "$2", "$3", "$4"
			}
			checkWrite(t, q, "INSERT INTO "+tt.table+" ("+id("id")+", "+id("name")+", "+id("manager_id")+", "+id("meta")+", "+id("balance")+") VALUES ("+tt.p+", "+p2+", NULL, "+p3+", ("+id("users")+"."+id("balance")+" + "+p4+"))", int64(0), "Bob", NewJSON(exprMeta{VIP: 3}), int64(2))
			checkWrite(t, c.Insert(u).Set(u.Name, "x").OnConflict(u.Name).DoNothing(), "INSERT INTO "+tt.table+" ("+id("name")+") VALUES ("+tt.p+")"+map[bool]string{true: " ON DUPLICATE KEY UPDATE `name` = `name`", false: " ON CONFLICT (\"name\") DO NOTHING"}[tt.d.Name() == "mysql"], "x")
		})
	}
	b := NewBuilder(postgres.New())
	checkWrite(t, b.Insert(u).SetExpr(u.Name, Val("")).Set(u.Data, NewJSON(exprMeta{})), `INSERT INTO "auth"."users" ("name", "meta") VALUES ($1, $2)`, "", NewJSON(exprMeta{}))
	boolTable := NewTable(struct {
		Meta `table:"flags"`
		Flag Col[bool] `db:"flag"`
	}{})
	checkWrite(t, b.Insert(boolTable).Set(boolTable.Flag, false), `INSERT INTO "flags" ("flag") VALUES ($1)`, false)
}

func TestWrite_ConflictGoldens(t *testing.T) {
	u := usersForExpr()
	pg := NewBuilder(postgres.New())
	sq := NewBuilder(sqlite.New())
	my := NewBuilder(mysql.New())
	legacy := NewBuilder(mysql.New(mysql.WithLegacyValuesFunc()))
	checkWrite(t, pg.Insert(u).Set(u.Name, "a").OnConflict(u.Name).IndexWhere(u.ID.Gt(0)).DoUpdate().SetExcluded(u.Name).Set(u.Balance, int64(0)).Where(u.ID.Eq(1)), `INSERT INTO "auth"."users" ("name") VALUES ($1) ON CONFLICT ("name") WHERE "users"."id" > $2 DO UPDATE SET "name" = EXCLUDED."name", "balance" = $3 WHERE "users"."id" = $4`, "a", int64(0), int64(0), int64(1))
	checkWrite(t, sq.Insert(u).Set(u.Name, "a").OnConflict(u.Name).DoUpdate().SetExcluded(u.Name), `INSERT INTO "users" ("name") VALUES (?) ON CONFLICT ("name") DO UPDATE SET "name" = EXCLUDED."name"`, "a")
	checkWrite(t, pg.Insert(u).Set(u.Name, "a").OnConflictConstraint(`uk"name`).DoNothing(), `INSERT INTO "auth"."users" ("name") VALUES ($1) ON CONFLICT ON CONSTRAINT "uk""name" DO NOTHING`, "a")
	checkWrite(t, my.Insert(u).Set(u.Name, "a").OnConflict(u.Name).DoUpdate().SetExcluded(u.Name), "INSERT INTO `users` (`name`) VALUES (?) AS `_excluded` ON DUPLICATE KEY UPDATE `name` = `_excluded`.`name`", "a")
	checkWrite(t, legacy.Insert(u).Set(u.Name, "a").OnConflict(u.Name).DoUpdate().SetExcluded(u.Name), "INSERT INTO `users` (`name`) VALUES (?) ON DUPLICATE KEY UPDATE `name` = VALUES(`name`)", "a")
	checkWrite(t, my.Insert(u).Set(u.Name, "a").OnConflict().DoNothing(), "INSERT INTO `users` (`name`) VALUES (?) ON DUPLICATE KEY UPDATE `name` = `name`", "a")
	checkWrite(t, pg.Insert(u).Set(u.Name, "a").OnConflict(u.Name).DoUpdate().SetOpt(u.Name, nil).SetOpt(u.Name, new("Bob")).SetNull(u.ManagerID).SetNull(u.Data).SetJSON(u.Data, exprMeta{}).SetExpr(u.Balance, Val(int64(0))).Done(), `INSERT INTO "auth"."users" ("name") VALUES ($1) ON CONFLICT ("name") DO UPDATE SET "name" = $2, "manager_id" = NULL, "meta" = $3, "balance" = $4`, "a", "Bob", NewJSON(exprMeta{}), int64(0))
	for _, q := range []writeSQL{
		sq.Insert(u).Set(u.Name, "a").OnConflictConstraint("uk").DoNothing(), my.Insert(u).Set(u.Name, "a").OnConflictConstraint("uk").DoNothing(), my.Insert(u).Set(u.Name, "a").OnConflict(u.Name).IndexWhere(u.ID.Gt(0)).DoNothing(), my.Insert(u).Set(u.Name, "a").OnConflict().DoUpdate().SetExcluded(u.Name).Where(u.ID.Gt(0)), pg.Insert(u).Set(u.Name, "a").OnConflict().DoUpdate().Set(u.Balance, int64(0)),
	} {
		writeError(t, q, ErrUnsupportedByDialect)
	}
	writeError(t, pg.Insert(u).Set(u.Name, "a").OnConflict().DoUpdate(), ErrEmptyUpdateSet)
}

func TestWrite_SafetyAndOwnership(t *testing.T) {
	u := usersForExpr()
	other := Alias(u, "o")
	c := NewBuilder(postgres.New())
	for _, q := range []writeSQL{c.Insert(u), c.Insert(u).SetOpt(u.Name, nil), c.InsertFrom(u), c.InsertFrom(u).Cols(u.Name)} {
		writeError(t, q, ErrEmptyValues)
	}
	for _, q := range []writeSQL{c.Update(u), c.Update(u).SetOpt(u.Name, nil).Where(u.ID.Eq(1)), c.Update(u).AllowEmptySet()} {
		writeError(t, q, ErrEmptyUpdateSet)
	}
	for _, q := range []writeSQL{c.Update(u).Set(u.Name, ""), c.Update(u).Set(u.Name, "").Where(nil, NoOpCond{}), c.Update(u).Set(u.Name, "").WhereIf(false, u.ID.Eq(1)), c.Delete(u), c.Delete(u).OrWhere(nil), c.Delete(u).WhereIf(false, u.ID.Eq(1))} {
		writeError(t, q, ErrUnsafeMissingWhere)
	}
	for _, q := range []writeSQL{c.Insert(u).Set(other.ID, int64(1)), c.Insert(u).SetOpt(other.Name, nil), c.Insert(u).SetNull(other.ManagerID), c.Insert(u).SetJSON(other.Data, exprMeta{}), c.Insert(u).Set(u.Name, "").OnConflict(other.Name).DoNothing(), c.Insert(u).Set(u.Name, "").OnConflict().DoUpdate().SetExcluded(other.ID), c.Insert(u).Set(u.Name, "").OnConflict().DoUpdate().Set(other.ID, int64(1)), c.Insert(u).Set(u.Name, "").OnConflict().DoUpdate().SetOpt(other.Name, nil), c.Update(u).Set(other.Name, "").AllowGlobal(), c.Update(u).SetOpt(other.Name, nil).AllowEmptySet(), c.InsertFrom(u).Cols(other.ID).Query(SubSelect(Val(int64(1))))} {
		writeError(t, q, ErrForeignColumn)
	}
	checkWrite(t, c.Update(u).Set(u.Name, "").AllowGlobal(), `UPDATE "auth"."users" SET "name" = $1`, "")
	checkWrite(t, c.Delete(u).AllowGlobal(), `DELETE FROM "auth"."users"`)
	checkWrite(t, c.Update(u).SetOpt(u.Name, new("Bob")).SetNull(u.ManagerID).SetJSON(u.Data, exprMeta{}).SetExpr(u.Balance, Val(int64(0))).Where(u.ID.Eq(1)).WhereIf(true, u.Name.Eq("")).OrWhere(u.ID.Eq(2)), `UPDATE "auth"."users" SET "name" = $1, "manager_id" = NULL, "meta" = $2, "balance" = $3 WHERE (("users"."id" = $4 AND "users"."name" = $5) OR "users"."id" = $6)`, "Bob", NewJSON(exprMeta{}), int64(0), int64(1), "", int64(2))
	e := &writeExec{}
	live := NewClient(e, postgres.New())
	r, err := live.Update(u).AllowEmptySet().Exec(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	n, _ := r.RowsAffected()
	if n != 0 || len(e.queries) != 0 {
		t.Fatal("empty update hit DB")
	}
	for _, q := range []interface {
		Exec(context.Context) (Result, error)
	}{live.Insert(u), live.Update(u), live.Update(u).Set(u.Name, ""), live.Delete(u)} {
		if _, err := q.Exec(t.Context()); err == nil {
			t.Fatal("unsafe Exec succeeded")
		}
	}
	if len(e.queries) != 0 {
		t.Fatal("guard hit DB")
	}
}

func TestWrite_MultiTableGoldens(t *testing.T) {
	u := usersForExpr()
	o := Alias(u, "o")
	j := Alias(u, "j")
	pg := NewBuilder(postgres.New())
	my := NewBuilder(mysql.New())
	sq := NewBuilder(sqlite.New())
	checkWrite(t, pg.Update(u).From(o).LeftJoin(j, o.ID.EqCol(j.ID)).Set(u.Name, "").Where(u.ID.EqCol(o.ID)), `UPDATE "auth"."users" SET "name" = $1 FROM "auth"."users" AS "o" LEFT JOIN "auth"."users" AS "j" ON "o"."id" = "j"."id" WHERE "users"."id" = "o"."id"`, "")
	checkWrite(t, sq.Update(u).From(o).Join(j, o.ID.EqCol(j.ID)).Set(u.Name, "").Where(u.ID.EqCol(o.ID)), `UPDATE "users" SET "name" = ? FROM "users" AS "o" JOIN "users" AS "j" ON "o"."id" = "j"."id" WHERE "users"."id" = "o"."id"`, "")
	checkWrite(t, my.Update(u).From(o).Join(j, o.ID.EqCol(j.ID)).Set(u.Name, "").Where(u.ID.EqCol(o.ID)), "UPDATE `users`, `users` AS `o` JOIN `users` AS `j` ON `o`.`id` = `j`.`id` SET `users`.`name` = ? WHERE `users`.`id` = `o`.`id`", "")
	checkWrite(t, my.Update(u).Set(u.Name, "").Where(u.ID.Eq(1)), "UPDATE `users` SET `name` = ? WHERE `users`.`id` = ?", "", int64(1))
	checkWrite(t, pg.Delete(u).Using(o).LeftJoin(j, o.ID.EqCol(j.ID)).Where(u.ID.EqCol(o.ID)), `DELETE FROM "auth"."users" USING "auth"."users" AS "o" LEFT JOIN "auth"."users" AS "j" ON "o"."id" = "j"."id" WHERE "users"."id" = "o"."id"`)
	checkWrite(t, my.Delete(u).Using(o).Join(j, o.ID.EqCol(j.ID)).Where(u.ID.EqCol(o.ID)), "DELETE `users` FROM `users`, `users` AS `o` JOIN `users` AS `j` ON `o`.`id` = `j`.`id` WHERE `users`.`id` = `o`.`id`")
	checkWrite(t, my.Delete(u).Where(u.ID.Eq(1)), "DELETE FROM `users` WHERE `users`.`id` = ?", int64(1))
	checkWrite(t, sq.Delete(u).Where(u.ID.Eq(1)), `DELETE FROM "users" WHERE "users"."id" = ?`, int64(1))
	writeError(t, sq.Delete(u).Using(o).AllowGlobal(), ErrUnsupportedByDialect)
	writeError(t, sq.Delete(u).Join(o, u.ID.EqCol(o.ID)).AllowGlobal(), ErrUnsupportedByDialect)
}

func TestWrite_InsertFromAndWith(t *testing.T) {
	u := usersForExpr()
	c := NewBuilder(postgres.New())
	s := NewCTE("names")
	name := s.Col(u.Name)
	cte := s.From(u).Where(u.ID.Gt(4))
	with := c.With(cte)
	checkWrite(t, with.Insert(u).Set(u.Name, "a"), `WITH "names" AS (SELECT "users"."name" FROM "auth"."users" WHERE "users"."id" > $1) INSERT INTO "auth"."users" ("name") VALUES ($2)`, int64(4), "a")
	checkWrite(t, with.InsertFrom(u).Cols(u.Name).Query(SubSelect(name).From(cte)).OnConflict(u.Name).DoNothing().ReturningCol(u.ID), `WITH "names" AS (SELECT "users"."name" FROM "auth"."users" WHERE "users"."id" > $1) INSERT INTO "auth"."users" ("name") SELECT "names"."name" FROM "names" ON CONFLICT ("name") DO NOTHING RETURNING "users"."id"`, int64(4))
	checkWrite(t, with.Update(u).Set(u.Name, "a").Where(u.ID.Eq(1)), `WITH "names" AS (SELECT "users"."name" FROM "auth"."users" WHERE "users"."id" > $1) UPDATE "auth"."users" SET "name" = $2 WHERE "users"."id" = $3`, int64(4), "a", int64(1))
	checkWrite(t, with.Delete(u).Where(u.ID.Eq(1)), `WITH "names" AS (SELECT "users"."name" FROM "auth"."users" WHERE "users"."id" > $1) DELETE FROM "auth"."users" WHERE "users"."id" = $2`, int64(4), int64(1))
	checkWrite(t, with.InsertBatch(u, []string{"a"}, func(s string, w *RowWriter) { w.Set(u.Name, s) }), `WITH "names" AS (SELECT "users"."name" FROM "auth"."users" WHERE "users"."id" > $1) INSERT INTO "auth"."users" ("name") VALUES ($2)`, int64(4), "a")
	for _, d := range []dialect.Dialect{mysql.New(), mysql.New(mysql.WithLegacyValuesFunc())} {
		checkWrite(t, NewBuilder(d).InsertFrom(u).Cols(u.Name).Query(SubSelect(Val("a"))).OnConflict(u.Name).DoUpdate().SetExcluded(u.Name), "INSERT INTO `users` (`name`) SELECT ? ON DUPLICATE KEY UPDATE `name` = VALUES(`name`)", "a")
	}
}

func TestWrite_Batch(t *testing.T) {
	u := usersForExpr()
	c := NewBuilder(postgres.New())
	items := []*int64{new(int64(10)), nil, new(int64(30)), new(int64(40)), new(int64(50))}
	q := c.InsertBatch(u, items, func(m *int64, w *RowWriter) {
		w.SetPtr(u.ManagerID, m)
		w.Set(u.ID, int64(0))
		w.SetNull(u.Data)
		w.SetJSON(u.Data, exprMeta{})
		w.SetExpr(u.Balance, Val(int64(0)))
	})
	sql, args, err := q.ToSQL()
	if err != nil || !strings.Contains(sql, "VALUES ($1, $2, $3, $4), (NULL, $5, $6, $7)") || len(args) != 19 {
		t.Fatal(sql, args, err)
	}
	failure := errors.New("chunk failed")
	e := &writeExec{failAt: 3, err: failure}
	live := NewClient(e, postgres.New())
	batch := live.InsertBatch(u, []int64{1, 2, 3, 4, 5}, func(n int64, w *RowWriter) { w.Set(u.ID, n) }).BatchSize(2)
	r, err := batch.Exec(t.Context())
	n, _ := r.RowsAffected()
	if !errors.Is(err, failure) || n != 2 || len(e.queries) != 3 || !strings.Contains(e.queries[1], "($1), ($2)") || !reflect.DeepEqual(e.args[2], []any{int64(5)}) {
		t.Fatal(n, err, e.queries, e.args)
	}
	for _, size := range []int{0, -1} {
		bad := batch.BatchSize(size)
		if _, _, err := bad.ToSQL(); err == nil {
			t.Fatal("bad batch size")
		}
		if _, err := bad.Exec(t.Context()); err == nil {
			t.Fatal("bad batch Exec")
		}
	}
	empty := live.InsertBatch(u, []int{}, func(int, *RowWriter) { t.Fatal("empty callback") })
	writeError(t, empty, ErrEmptyValues)
	r, err = empty.Exec(t.Context())
	n, _ = r.RowsAffected()
	all, readErr := empty.ReturningCol(u.ID).All(t.Context())
	if err != nil || n != 0 || readErr != nil || all != nil || len(e.queries) != 3 {
		t.Fatal("empty batch did not short circuit")
	}
	for _, fn := range []func(int, *RowWriter){func(n int, w *RowWriter) {
		if n == 1 {
			w.Set(u.ID, int64(1))
		} else {
			w.Set(u.Name, "a")
		}
	}, func(n int, w *RowWriter) {
		if n == 1 {
			w.Set(u.ID, int64(1))
			w.Set(u.Name, "a")
		} else {
			w.Set(u.Name, "a")
			w.Set(u.ID, int64(1))
		}
	}, func(n int, w *RowWriter) {
		if n == 1 {
			w.Set(u.ID, int64(1))
		}
	}} {
		bad := c.InsertBatch(u, []int{1, 2}, fn)
		if _, _, err := bad.ToSQL(); err == nil {
			t.Fatal("mismatched batch columns accepted")
		}
	}
	other := Alias(u, "o")
	writeError(t, c.InsertBatch(u, []int{1}, func(_ int, w *RowWriter) { w.SetPtr(other.ManagerID, nil) }), ErrForeignColumn)
	emptyForeign := c.InsertBatch(u, []int{}, func(int, *RowWriter) {}).OnConflict(other.Name).DoNothing()
	writeError(t, emptyForeign, ErrForeignColumn)
	if _, err := emptyForeign.Exec(t.Context()); !errors.Is(err, ErrForeignColumn) {
		t.Fatal(err)
	}
	checkWrite(t, c.InsertBatch(u, []string{"a", "b"}, func(s string, w *RowWriter) { w.Set(u.Name, s) }).OnConflict(u.Name).DoUpdate().SetExcluded(u.Name), `INSERT INTO "auth"."users" ("name") VALUES ($1), ($2) ON CONFLICT ("name") DO UPDATE SET "name" = EXCLUDED."name"`, "a", "b")
}

func TestWrite_ReturningAndHooks(t *testing.T) {
	u := usersForExpr()
	for _, op := range []OperationKind{OpInsert, OpUpdate, OpDelete} {
		t.Run(string(op), func(t *testing.T) {
			rows := &selectRows{data: [][]any{{int64(1), "a", int64(9), `{"vip_level":2}`}, {int64(2), "b", nil, nil}}}
			e := &writeExec{rows: []*selectRows{rows}}
			var info HookInfo
			var result HookResult
			done := 0
			type key struct{}
			h := selectHook(func(ctx context.Context, i *HookInfo) (context.Context, func(HookResult)) {
				info = *i
				return context.WithValue(ctx, key{}, true), func(r HookResult) {
					done++
					result = r
					if rows.closes != 1 {
						t.Fatal("hook before close")
					}
				}
			})
			c := NewClient(&writeTx{e}, postgres.New(), WithHooks(h)).WithSchema("tenant")
			type view struct {
				ID   int64
				Name string
				Ptr  *int64
				Data exprMeta
			}
			fn := func(r *Row) view { return view{r.Get(u.ID), r.Get(u.Name), r.GetPtr(u.ManagerID), r.GetJSON(u.Data)} }
			var q *ReturningQuery[view]
			switch op {
			case OpInsert:
				q = c.Insert(u).Set(u.Name, "").OnConflict(u.Name).DoUpdate().SetExcluded(u.Name).Returning(fn)
			case OpUpdate:
				q = c.Update(u).Set(u.Name, "").Where(u.ID.Eq(1)).Returning(fn)
			case OpDelete:
				q = c.Delete(u).Where(u.ID.Eq(1)).Returning(fn)
			}
			values, err := q.All(t.Context())
			if err != nil || len(values) != 2 || values[0].ID != 1 || *values[0].Ptr != 9 || values[0].Data.VIP != 2 || values[1].Ptr != nil || values[1].Data != (exprMeta{}) {
				t.Fatal(values, err)
			}
			if done != 1 || result.Rows != 2 || result.Err != nil || info.Operation != op || info.Dialect != "postgresql" || info.Schema != "tenant" || info.Table != "users" || !info.InTx || info.SQL != e.queries[0] || !reflect.DeepEqual(info.Args, e.args[0]) || e.ctx.Value(key{}) != true {
				t.Fatal(info, result)
			}
		})
	}
	for _, d := range []dialect.Dialect{postgres.New(), sqlite.New()} {
		e := &writeExec{rows: []*selectRows{{data: [][]any{{int64(7)}}}}}
		id, err := NewClient(e, d).Insert(u).Set(u.Name, "a").ReturningCol(u.ID).One(t.Context())
		if err != nil || id != 7 {
			t.Fatal(id, err)
		}
	}
	my := NewClient(&writeExec{}, mysql.New())
	for _, q := range []*ReturningQuery[int64]{my.Insert(u).Set(u.Name, "a").ReturningCol(u.ID), my.InsertBatch(u, []int{}, func(int, *RowWriter) {}).ReturningCol(u.ID), my.InsertFrom(u).Cols(u.ID).Query(SubSelect(Val(int64(1)))).ReturningCol(u.ID), my.Update(u).Set(u.Name, "a").AllowGlobal().ReturningCol(u.ID), my.Delete(u).AllowGlobal().ReturningCol(u.ID)} {
		writeError(t, q, ErrUnsupportedByDialect)
		if _, err := q.One(t.Context()); !errors.Is(err, ErrUnsupportedByDialect) {
			t.Fatal(err)
		}
		if _, err := q.All(t.Context()); !errors.Is(err, ErrUnsupportedByDialect) {
			t.Fatal(err)
		}
		count := 0
		for _, err := range q.Iter(t.Context()) {
			count++
			if !errors.Is(err, ErrUnsupportedByDialect) {
				t.Fatal(err)
			}
		}
		if count != 1 {
			t.Fatal(count)
		}
	}
}

func TestWrite_ReturningLifecycle(t *testing.T) {
	u := usersForExpr()
	failure := errors.New("failure")
	for _, kind := range []string{"empty", "query", "scan", "next", "close", "break", "inconsistent"} {
		t.Run(kind, func(t *testing.T) {
			rows := &selectRows{data: [][]any{{int64(1)}, {int64(2)}}}
			e := &writeExec{rows: []*selectRows{rows}}
			wantRows := int64(2)
			wantErr := failure
			switch kind {
			case "empty":
				rows.data = nil
				wantRows = 0
				wantErr = ErrNoRows
			case "query":
				e.failAt = 1
				e.err = failure
				wantRows = 0
			case "scan":
				rows.scanErr = failure
				wantRows = 0
			case "next":
				rows.nextErr = failure
			case "close":
				rows.closeErr = failure
			case "break":
				wantRows = 1
				wantErr = nil
			case "inconsistent":
				wantRows = 0
				wantErr = ErrInconsistentRowRead
			}
			var result HookResult
			c := NewClient(e, postgres.New(), WithHooks(selectHook(func(ctx context.Context, _ *HookInfo) (context.Context, func(HookResult)) {
				return ctx, func(r HookResult) { result = r }
			})))
			q := c.Insert(u).Set(u.Name, "a").ReturningCol(u.ID)
			var err error
			switch kind {
			case "empty":
				_, err = q.One(t.Context())
			case "break":
				for _, readErr := range q.Iter(t.Context()) {
					err = readErr
					break
				}
			case "inconsistent":
				_, err = c.Insert(u).Set(u.Name, "a").Returning(func(r *Row) int64 {
					id := r.Get(u.ID)
					if id != 0 {
						r.Get(u.Name)
					}
					return id
				}).All(t.Context())
			default:
				_, err = q.All(t.Context())
			}
			if !errors.Is(err, wantErr) || !errors.Is(result.Err, wantErr) || result.Rows != wantRows {
				t.Fatal(err, result, wantRows)
			}
			if kind != "query" && rows.closes != 1 {
				t.Fatal("rows not closed")
			}
		})
	}
	e := &writeExec{rows: []*selectRows{{data: [][]any{{int64(1)}, {int64(2)}}}, {data: [][]any{{int64(3)}}}}}
	got, err := NewClient(e, postgres.New()).InsertBatch(u, []int64{1, 2, 3}, func(n int64, w *RowWriter) { w.Set(u.ID, n) }).BatchSize(2).ReturningCol(u.ID).All(t.Context())
	if err != nil || !slices.Equal(got, []int64{1, 2, 3}) || len(e.queries) != 2 {
		t.Fatal(got, err)
	}
}

func TestWrite_ExecHooksAndExecutor(t *testing.T) {
	u := usersForExpr()
	failure := errors.New("exec failure")
	for _, op := range []OperationKind{OpInsert, OpUpdate, OpDelete} {
		for _, fail := range []bool{false, true} {
			e := &writeExec{}
			if fail {
				e.failAt = 1
				e.err = failure
			}
			var info HookInfo
			var result HookResult
			calls := 0
			c := NewClient(e, postgres.New(), WithHooks(selectHook(func(ctx context.Context, i *HookInfo) (context.Context, func(HookResult)) {
				info = *i
				return ctx, func(r HookResult) { calls++; result = r }
			}))).WithSchema("tenant")
			var q interface {
				Exec(context.Context) (Result, error)
			}
			switch op {
			case OpInsert:
				q = c.Insert(u).Set(u.Name, "")
			case OpUpdate:
				q = c.Update(u).Set(u.Name, "").Where(u.ID.Eq(1))
			case OpDelete:
				q = c.Delete(u).Where(u.ID.Eq(1))
			}
			_, err := q.Exec(t.Context())
			if calls != 1 || info.Operation != op || info.Schema != "tenant" || info.Table != "users" || info.Dialect != "postgresql" || info.InTx || info.SQL != e.queries[0] || !reflect.DeepEqual(info.Args, e.args[0]) || fail != errors.Is(err, failure) || fail != errors.Is(result.Err, failure) || (!fail && result.Rows != 1) {
				t.Fatal(info, result, err)
			}
		}
	}
	c := NewBuilder(postgres.New())
	for _, q := range []interface {
		Exec(context.Context) (Result, error)
	}{c.Insert(u).Set(u.Name, "a"), c.InsertFrom(u).Cols(u.Name).Query(SubSelect(Val("a"))), c.Update(u).Set(u.Name, "a").AllowGlobal(), c.Delete(u).AllowGlobal()} {
		if _, err := q.Exec(t.Context()); !errors.Is(err, ErrNoExecutor) {
			t.Fatal(err)
		}
	}
	e := &writeExec{}
	c = NewClient(&writeExec{}, postgres.New())
	txCtx := withCtxTx(t.Context(), c.txKey, &txRoot{session: &writeTxSession{writeExec: e}})
	if _, err := c.Insert(u).Set(u.Name, "").Exec(txCtx); err != nil || len(e.queries) != 1 {
		t.Fatal(err)
	}
}

func TestWrite_ImmutableBranches(t *testing.T) {
	u := usersForExpr()
	c := NewBuilder(postgres.New())
	base := c.Insert(u).Set(u.ID, int64(1))
	a := base.Set(u.Name, "a")
	b := base.Set(u.Name, "b")
	checkWrite(t, a, `INSERT INTO "auth"."users" ("id", "name") VALUES ($1, $2)`, int64(1), "a")
	checkWrite(t, b, `INSERT INTO "auth"."users" ("id", "name") VALUES ($1, $2)`, int64(1), "b")
	cb := base.OnConflict(u.ID)
	cu := cb.DoUpdate().Set(u.Name, "a")
	left := cu.Set(u.ID, int64(2))
	right := cu.Set(u.ID, int64(3))
	if sql, _, _ := left.ToSQL(); sql == "" {
		t.Fatal("missing SQL")
	}
	checkWrite(t, right, `INSERT INTO "auth"."users" ("id") VALUES ($1) ON CONFLICT ("id") DO UPDATE SET "name" = $2, "id" = $3`, int64(1), "a", int64(3))
	update := c.Update(u).Set(u.Name, "a").Where(u.ID.Eq(1))
	del := c.Delete(u).Where(u.ID.Eq(1))
	from := c.InsertFrom(u).Cols(u.ID).Query(SubSelect(Val(int64(1))))
	cols := []ColumnRef{u.ID}
	copied := base.OnConflict(cols...).DoNothing()
	cols[0] = Alias(u, "x").ID
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			_ = update.Set(u.ID, int64(i)).Where(u.Name.Eq("a"))
			_ = del.OrWhere(u.ID.Eq(int64(i)))
			_ = from.Cols(u.Name)
			checkWrite(t, base, `INSERT INTO "auth"."users" ("id") VALUES ($1)`, int64(1))
			checkWrite(t, copied, `INSERT INTO "auth"."users" ("id") VALUES ($1) ON CONFLICT ("id") DO NOTHING`, int64(1))
		})
	}
	wg.Wait()
}

func TestWrite_ColumnConstraints(t *testing.T) {
	u := usersForExpr()
	var _ WritableCol[int64] = u.ID
	var _ WritableCol[int64] = u.ManagerID
	var _ WritableCol[JSON[exprMeta]] = u.Data
	var _ NullableCol = u.ManagerID
	var _ NullableCol = u.Data
	if _, ok := any(u.ID).(NullableCol); ok {
		t.Fatal("non-null Col implements NullableCol")
	}
}

func TestWrite_SetNullRejectsNonNullableColumnAtCompileTime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "constraint_test.go")
	source := `package deform_test
import "github.com/ecospec/go-deform"
func reject(c *deform.Client, col deform.Col[int64]) { c.Insert(nil).SetNull(col) }
`
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.CommandContext(t.Context(), "go", "test", path).CombinedOutput()
	if err == nil || !strings.Contains(string(output), "missing method nullableCol") {
		t.Fatalf("expected nullable column compile error: %v\n%s", err, output)
	}
}

func TestWrite_BatchReturningSkipsEmptyChunks(t *testing.T) {
	u := usersForExpr()
	e := &writeExec{rows: []*selectRows{{}, {data: [][]any{{int64(3)}}}}}
	q := NewClient(e, postgres.New()).InsertBatch(u, []int64{1, 2, 3}, func(n int64, w *RowWriter) { w.Set(u.ID, n) }).BatchSize(2).OnConflict(u.ID).DoNothing().ReturningCol(u.ID)
	id, err := q.One(t.Context())
	if err != nil || id != 3 || len(e.queries) != 2 {
		t.Fatalf("id=%d err=%v queries=%v", id, err, e.queries)
	}
}

func TestWrite_BatchReturningOneExecutesEveryChunk(t *testing.T) {
	u := usersForExpr()
	e := &writeExec{rows: []*selectRows{{data: [][]any{{int64(1)}}}, {data: [][]any{{int64(3)}}}}}
	q := NewClient(e, postgres.New()).InsertBatch(u, []int64{1, 2, 3}, func(n int64, w *RowWriter) { w.Set(u.ID, n) }).BatchSize(2).ReturningCol(u.ID)
	id, err := q.One(t.Context())
	if err != nil || id != 1 || len(e.queries) != 2 {
		t.Fatalf("id=%d err=%v queries=%v", id, err, e.queries)
	}
}

func TestWrite_DirectJoinAndAliases(t *testing.T) {
	u := usersForExpr()
	o := Alias(u, "o")
	pg := NewBuilder(postgres.New())
	my := NewBuilder(mysql.New())
	checkWrite(t, pg.Update(u).Join(o, u.ID.EqCol(o.ID)).Set(u.Name, "").Where(u.ID.Eq(1)), `UPDATE "auth"."users" SET "name" = $1 FROM "auth"."users" AS "o" WHERE ("users"."id" = "o"."id" AND "users"."id" = $2)`, "", int64(1))
	checkWrite(t, pg.Delete(u).Join(o, u.ID.EqCol(o.ID)).Where(u.ID.Eq(1)), `DELETE FROM "auth"."users" USING "auth"."users" AS "o" WHERE ("users"."id" = "o"."id" AND "users"."id" = $1)`, int64(1))
	checkWrite(t, my.Update(o).LeftJoin(u, o.ID.EqCol(u.ID)).Set(o.Name, "").Where(o.ID.Eq(1)), "UPDATE `users` AS `o` LEFT JOIN `users` ON `o`.`id` = `users`.`id` SET `o`.`name` = ? WHERE `o`.`id` = ?", "", int64(1))
	checkWrite(t, my.Delete(o).LeftJoin(u, o.ID.EqCol(u.ID)).WhereIf(true, o.ID.Eq(1)).OrWhere(o.Name.Eq("")).Where(nil), "DELETE `o` FROM `users` AS `o` LEFT JOIN `users` ON `o`.`id` = `users`.`id` WHERE (`o`.`id` = ? OR `o`.`name` = ?)", int64(1), "")
}

func TestWrite_BatchHooksAndInsertFromExecution(t *testing.T) {
	u := usersForExpr()
	var infos []HookInfo
	var results []HookResult
	e := &writeExec{}
	c := NewClient(&writeTx{e}, postgres.New(), WithHooks(selectHook(func(ctx context.Context, i *HookInfo) (context.Context, func(HookResult)) {
		infos = append(infos, *i)
		return ctx, func(r HookResult) { results = append(results, r) }
	})))
	r, err := c.InsertBatch(u, []int64{1, 2, 3}, func(n int64, w *RowWriter) { w.Set(u.ID, n) }).BatchSize(1).OnConflictConstraint("pk").DoNothing().Exec(t.Context())
	n, _ := r.RowsAffected()
	if err != nil || n != 3 || len(results) != 3 {
		t.Fatal(n, err, results)
	}
	for i, info := range infos {
		if info.Operation != OpInsert || !info.InTx || info.Schema != "auth" || info.Table != "users" || results[i].Rows != 1 || results[i].Err != nil {
			t.Fatal(info, results[i])
		}
	}
	if _, err := c.InsertFrom(u).Cols(u.Name).Query(SubSelect(Val("a"))).OnConflict(u.Name).DoUpdate().SetExcluded(u.Name).Exec(t.Context()); err != nil || len(results) != 4 {
		t.Fatal(err, results)
	}
	e.rows = []*selectRows{{data: [][]any{{int64(4)}}}}
	id, err := c.InsertFrom(u).Cols(u.Name).Query(SubSelect(Val("a"))).Returning(func(r *Row) int64 { return r.Get(u.ID) }).One(t.Context())
	if err != nil || id != 4 || len(results) != 5 || results[4].Rows != 1 {
		t.Fatal(id, err, results)
	}
}

func TestWrite_BatchDialectGoldens(t *testing.T) {
	u := usersForExpr()
	for _, d := range []dialect.Dialect{mysql.New(), mysql.New(mysql.WithLegacyValuesFunc()), sqlite.New()} {
		q := NewBuilder(d).InsertBatch(u, []*int64{new(int64(7)), nil}, func(v *int64, w *RowWriter) { w.SetPtr(u.ManagerID, v) }).OnConflict(u.ManagerID).DoUpdate().SetExcluded(u.ManagerID)
		want := `INSERT INTO "users" ("manager_id") VALUES (?), (NULL) ON CONFLICT ("manager_id") DO UPDATE SET "manager_id" = EXCLUDED."manager_id"`
		if d.Name() == "mysql" {
			want = "INSERT INTO `users` (`manager_id`) VALUES (?), (NULL)"
			if d.MySQLUseLegacyValues() {
				want += " ON DUPLICATE KEY UPDATE `manager_id` = VALUES(`manager_id`)"
			} else {
				want += " AS `_excluded` ON DUPLICATE KEY UPDATE `manager_id` = `_excluded`.`manager_id`"
			}
		}
		checkWrite(t, q, want, int64(7))
	}
}

func TestWrite_SQLiteInsertSelectConflictDisambiguation(t *testing.T) {
	u := usersForExpr()
	c := NewBuilder(sqlite.New())
	q := c.InsertFrom(u).Cols(u.Name).Query(SubSelect(u.Name).From(u)).OnConflict(u.Name).DoUpdate().SetExcluded(u.Name)
	checkWrite(t, q, `INSERT INTO "users" ("name") SELECT * FROM (SELECT "users"."name" FROM "users") AS "_deform_insert" WHERE 1 = 1 ON CONFLICT ("name") DO UPDATE SET "name" = EXCLUDED."name"`)
}

func TestWrite_CrossSchemaUpdateReturningDisambiguation(t *testing.T) {
	authUsers := usersForExpr()
	auditUsers := InSchema(authUsers, "audit")
	c := NewBuilder(postgres.New())
	q := c.Update(authUsers).From(auditUsers).Set(authUsers.Name, "synced").Where(authUsers.ID.EqCol(auditUsers.ID)).ReturningCol(authUsers.ID)
	checkWrite(t, q, `UPDATE "auth"."users" SET "name" = $1 FROM "audit"."users" WHERE "auth"."users"."id" = "audit"."users"."id" RETURNING "auth"."users"."id"`, "synced")
}
