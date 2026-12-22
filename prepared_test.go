package deform_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
)

type prepFilter struct {
	DeptID     int64
	MinBalance int64
	MaxBalance int64
	Pattern    string
	Limit      int
	Offset     int
}

type prepUserView struct {
	ID      int64
	Name    string
	Balance int64
}

func TestCompileSelect_DialectsStaticMixAndReuse(t *testing.T) {
	u := benchUsers
	for _, tc := range []struct {
		name     string
		d        dialect.Dialect
		wantSQL  string
		wantArgs []any
	}{
		{
			name: "postgres",
			d:    postgres.New(),
			wantSQL: `SELECT "users"."id", "users"."name", "users"."balance" FROM "auth"."users"` +
				` WHERE ("users"."dept_id" = $1 AND "users"."balance" BETWEEN $2 AND $3` +
				` AND "users"."name" ILIKE $4 AND "users"."name" <> $5 AND "users"."id" <> $6)` +
				` ORDER BY "users"."id" DESC LIMIT $7 OFFSET $8`,
			wantArgs: []any{int64(7), int64(100), int64(500), "ali%", "banned", int64(7), 20, 40},
		},
		{
			name: "mysql",
			d:    mysql.New(),
			wantSQL: "SELECT `users`.`id`, `users`.`name`, `users`.`balance` FROM `users`" +
				" WHERE (`users`.`dept_id` = ? AND `users`.`balance` BETWEEN ? AND ?" +
				" AND LOWER(`users`.`name`) LIKE LOWER(?) AND `users`.`name` <> ? AND `users`.`id` <> ?)" +
				" ORDER BY `users`.`id` DESC LIMIT ? OFFSET ?",
			wantArgs: []any{int64(7), int64(100), int64(500), "ali%", "banned", int64(7), 20, 40},
		},
		{
			name: "sqlite",
			d:    sqlite.New(),
			wantSQL: `SELECT "users"."id", "users"."name", "users"."balance" FROM "users"` +
				` WHERE ("users"."dept_id" = ? AND "users"."balance" BETWEEN ? AND ?` +
				` AND LOWER("users"."name") LIKE LOWER(?) AND "users"."name" <> ? AND "users"."id" <> ?)` +
				` ORDER BY "users"."id" DESC LIMIT ? OFFSET ?`,
			wantArgs: []any{int64(7), int64(100), int64(500), "ali%", "banned", int64(7), 20, 40},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := deform.NewBuilder(tc.d)
			q, err := deform.CompileSelect(func(p *deform.Params[prepFilter]) *deform.SelectQuery[prepUserView] {
				dept := deform.Arg(p, func(f prepFilter) int64 { return f.DeptID })
				minB := deform.Arg(p, func(f prepFilter) int64 { return f.MinBalance })
				maxB := deform.Arg(p, func(f prepFilter) int64 { return f.MaxBalance })
				pat := deform.Arg(p, func(f prepFilter) string { return f.Pattern })
				lim := deform.Arg(p, func(f prepFilter) int { return f.Limit })
				off := deform.Arg(p, func(f prepFilter) int { return f.Offset })
				return b.Select(func(r *deform.Row) prepUserView {
					return prepUserView{ID: r.Get(u.ID), Name: r.Get(u.Name), Balance: r.Get(u.Balance)}
				}).From(u).Where(
					u.DeptID.EqExpr(dept),
					u.Balance.BetweenExpr(minB, maxB),
					u.Name.ILikeExpr(pat),
					u.Name.Neq("banned"), // static literal mixed with dynamic params
					u.ID.NeqExpr(dept),   // same Arg reused twice
				).OrderBy(u.ID.Desc()).LimitExpr(lim).OffsetExpr(off)
			})
			if err != nil {
				t.Fatalf("CompileSelect failed: %v", err)
			}
			if q.SQL() != tc.wantSQL {
				t.Fatalf("SQL mismatch:\ngot:  %s\nwant: %s", q.SQL(), tc.wantSQL)
			}
			f := prepFilter{DeptID: 7, MinBalance: 100, MaxBalance: 500, Pattern: "ali%", Limit: 20, Offset: 40}
			gotSQL, gotArgs := q.Bind(f)
			if gotSQL != tc.wantSQL || !reflect.DeepEqual(gotArgs, tc.wantArgs) {
				t.Fatalf("Bind mismatch:\nsql:  %s\nargs: %#v\nwant: %#v", gotSQL, gotArgs, tc.wantArgs)
			}
			// Mutating returned args must not affect static literals on future calls.
			gotArgs[4] = "mutated"
			_, secondArgs := q.Bind(f)
			if secondArgs[4] != "banned" {
				t.Fatalf("static baseArgs mutated: %#v", secondArgs)
			}
		})
	}
}

func TestCompileSelect_ScalarValueAndZeroParam(t *testing.T) {
	u := benchUsers
	exec := &recordingExec{rows: 3}
	c := deform.NewClient(exec, postgres.New())

	byID := deform.MustCompileSelect(func(id *deform.Params[int64]) *deform.SelectQuery[prepUserView] {
		return c.Select(func(r *deform.Row) prepUserView {
			return prepUserView{ID: r.Get(u.ID), Name: r.Get(u.Name), Balance: r.Get(u.Balance)}
		}).From(u).Where(u.ID.EqExpr(id.Value())).Limit(10)
	})
	rows, err := byID.All(t.Context(), 42)
	if err != nil || len(rows) != 3 || rows[0].ID != 1 || rows[2].Balance != 300 {
		t.Fatalf("All unexpected: rows=%+v err=%v", rows, err)
	}
	if !reflect.DeepEqual(exec.lastArgs, []any{int64(42)}) {
		t.Fatalf("args = %#v, want [42]", exec.lastArgs)
	}

	one, err := byID.One(t.Context(), 99)
	if err != nil || one.ID != 1 || one.Name != "alice" {
		t.Fatalf("One unexpected: %+v err=%v", one, err)
	}

	// Early break in Iter.
	var seen int
	for row, err := range byID.Iter(t.Context(), 100) {
		if err != nil {
			t.Fatalf("Iter err: %v", err)
		}
		seen++
		if row.ID == 2 {
			break
		}
	}
	if seen != 2 {
		t.Fatalf("Iter saw %d rows, want 2", seen)
	}

	// ErrNoRows on empty result.
	emptyClient := deform.NewClient(&recordingExec{rows: 0}, postgres.New())
	if _, err := byID.WithClient(emptyClient).One(t.Context(), 1); !errors.Is(err, deform.ErrNoRows) {
		t.Fatalf("One empty err = %v, want ErrNoRows", err)
	}

	// Zero-parameter compiled query.
	allUsers := deform.MustCompileSelect(func(*deform.Params[struct{}]) *deform.SelectQuery[prepUserView] {
		return c.Select(func(r *deform.Row) prepUserView {
			return prepUserView{ID: r.Get(u.ID), Name: r.Get(u.Name), Balance: r.Get(u.Balance)}
		}).From(u)
	})
	if _, args := allUsers.Bind(struct{}{}); args != nil {
		t.Fatalf("zero-param Bind args = %#v, want nil", args)
	}
	if rows, err := allUsers.All(t.Context(), struct{}{}); err != nil || len(rows) != 3 {
		t.Fatalf("zero-param All = %d, %v", len(rows), err)
	}
}

type prepHookFunc func(context.Context, *deform.HookInfo) (context.Context, func(deform.HookResult))

func (f prepHookFunc) Before(ctx context.Context, info *deform.HookInfo) (context.Context, func(deform.HookResult)) {
	return f(ctx, info)
}

func TestCompileExec_AndReturning(t *testing.T) {
	u := benchUsers
	var hookedOps []deform.OperationKind
	var hookedSQL []string
	var hookedRows []int64
	hook := prepHookFunc(func(ctx context.Context, info *deform.HookInfo) (context.Context, func(deform.HookResult)) {
		hookedOps = append(hookedOps, info.Operation)
		hookedSQL = append(hookedSQL, info.SQL)
		return ctx, func(res deform.HookResult) { hookedRows = append(hookedRows, res.Rows) }
	})

	exec := &recordingExec{rows: 1, affected: 2}
	c := deform.NewClient(exec, postgres.New(), deform.WithHooks(hook))

	type insertReq struct {
		DeptID  int64
		Name    string
		Balance int64
	}
	ins := deform.MustCompileExec(func(p *deform.Params[insertReq]) deform.ExecQuery {
		return c.Insert(u).
			SetExpr(u.DeptID, deform.Arg(p, func(r insertReq) int64 { return r.DeptID })).
			SetExpr(u.Name, deform.Arg(p, func(r insertReq) string { return r.Name })).
			SetExpr(u.Balance, deform.Arg(p, func(r insertReq) int64 { return r.Balance }))
	})
	if want := `INSERT INTO "auth"."users" ("dept_id", "name", "balance") VALUES ($1, $2, $3)`; ins.SQL() != want {
		t.Fatalf("insert SQL = %s, want %s", ins.SQL(), want)
	}
	res, err := ins.Exec(t.Context(), insertReq{DeptID: 3, Name: "bob", Balance: 250})
	if err != nil {
		t.Fatalf("insert Exec err: %v", err)
	}
	if aff, _ := res.RowsAffected(); aff != 2 {
		t.Fatalf("RowsAffected = %d, want 2", aff)
	}
	if !reflect.DeepEqual(exec.lastArgs, []any{int64(3), "bob", int64(250)}) {
		t.Fatalf("insert args = %#v", exec.lastArgs)
	}

	type updReq struct {
		ID      int64
		Balance int64
	}
	upd := deform.MustCompileExec(func(p *deform.Params[updReq]) deform.ExecQuery {
		return c.Update(u).
			SetExpr(u.Balance, deform.Arg(p, func(r updReq) int64 { return r.Balance })).
			Where(u.ID.EqExpr(deform.Arg(p, func(r updReq) int64 { return r.ID })))
	})
	if _, err := upd.Exec(t.Context(), updReq{ID: 7, Balance: 900}); err != nil {
		t.Fatalf("update Exec err: %v", err)
	}

	del := deform.MustCompileExec(func(id *deform.Params[int64]) deform.ExecQuery {
		return c.Delete(u).Where(u.ID.EqExpr(id.Value()))
	})
	if _, err := del.Exec(t.Context(), 7); err != nil {
		t.Fatalf("delete Exec err: %v", err)
	}

	// RETURNING compiled query.
	insRet := deform.MustCompileReturning(func(p *deform.Params[insertReq]) *deform.ReturningQuery[prepUserView] {
		return c.Insert(u).
			SetExpr(u.DeptID, deform.Arg(p, func(r insertReq) int64 { return r.DeptID })).
			SetExpr(u.Name, deform.Arg(p, func(r insertReq) string { return r.Name })).
			SetExpr(u.Balance, deform.Arg(p, func(r insertReq) int64 { return r.Balance })).
			Returning(func(r *deform.Row) prepUserView {
				return prepUserView{ID: r.Get(u.ID), Name: r.Get(u.Name), Balance: r.Get(u.Balance)}
			})
	})
	got, err := insRet.One(t.Context(), insertReq{DeptID: 9, Name: "carol", Balance: 500})
	if err != nil || got.ID != 1 || got.Name != "alice" {
		t.Fatalf("Returning One = %+v, %v", got, err)
	}

	wantOps := []deform.OperationKind{deform.OpInsert, deform.OpUpdate, deform.OpDelete, deform.OpInsert}
	if !reflect.DeepEqual(hookedOps, wantOps) {
		t.Fatalf("hooked ops = %v, want %v", hookedOps, wantOps)
	}
	if !reflect.DeepEqual(hookedRows, []int64{2, 2, 2, 1}) {
		t.Fatalf("hooked rows = %v, want [2 2 2 1]", hookedRows)
	}

	// MySQL RETURNING fails at compile time.
	my := deform.NewBuilder(mysql.New())
	if _, err := deform.CompileReturning(func(id *deform.Params[int64]) *deform.ReturningQuery[int64] {
		return my.Delete(u).Where(u.ID.EqExpr(id.Value())).ReturningCol(u.ID)
	}); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("MySQL CompileReturning err = %v, want ErrUnsupportedByDialect", err)
	}
}

func TestCompile_WithClientAndValidationErrors(t *testing.T) {
	u := benchUsers
	builder := deform.NewBuilder(postgres.New())
	tmpl := deform.MustCompileSelect(func(id *deform.Params[int64]) *deform.SelectQuery[int64] {
		return builder.SelectCol(u.ID).From(u).Where(u.ID.EqExpr(id.Value())).SelectQuery
	})

	// Builder has no executor.
	if _, err := tmpl.All(t.Context(), 1); !errors.Is(err, deform.ErrNoExecutor) {
		t.Fatalf("builder All err = %v, want ErrNoExecutor", err)
	}
	if _, err := tmpl.Prepare(t.Context()); !errors.Is(err, deform.ErrNoExecutor) {
		t.Fatalf("builder Prepare err = %v, want ErrNoExecutor", err)
	}

	// Bind live client with matching dialect.
	live := deform.NewClient(&recordingExec{rows: 1}, postgres.New())
	if rows, err := tmpl.WithClient(live).All(t.Context(), 5); err != nil || len(rows) != 1 {
		t.Fatalf("WithClient All = %v, %v", rows, err)
	}
	// Original template remains immutable.
	if _, err := tmpl.All(t.Context(), 1); !errors.Is(err, deform.ErrNoExecutor) {
		t.Fatalf("original template mutated: %v", err)
	}

	// Dialect mismatch.
	myClient := deform.NewClient(&recordingExec{rows: 1}, mysql.New())
	if _, err := tmpl.WithClient(myClient).All(t.Context(), 5); err == nil || !strings.Contains(err.Error(), "dialect") {
		t.Fatalf("dialect mismatch err = %v", err)
	}

	// Schema override mismatch.
	tenantClient := live.WithSchema("tenant_a")
	if _, err := tmpl.WithClient(tenantClient).All(t.Context(), 5); err == nil || !strings.Contains(err.Error(), "schema") {
		t.Fatalf("schema mismatch err = %v", err)
	}

	// Compile-time safety checks.
	if _, err := deform.CompileSelect[int64, int64](nil); err == nil {
		t.Fatal("nil callback should fail")
	}
	if _, err := deform.CompileSelect(func(*deform.Params[int64]) *deform.SelectQuery[int64] { return nil }); err == nil {
		t.Fatal("nil query should fail")
	}
	if _, err := deform.CompileExec(func(*deform.Params[int64]) deform.ExecQuery { return (*deform.InsertQuery)(nil) }); err == nil {
		t.Fatal("typed-nil ExecQuery should fail")
	}
	if _, err := deform.CompileExec(func(*deform.Params[int64]) deform.ExecQuery {
		return builder.Update(u).Set(u.Name, "x") // missing WHERE
	}); !errors.Is(err, deform.ErrUnsafeMissingWhere) {
		t.Fatalf("unsafe update err = %v, want ErrUnsafeMissingWhere", err)
	}
	if _, err := deform.CompileExec(func(*deform.Params[int64]) deform.ExecQuery {
		return builder.InsertBatch(u, []string{"a"}, func(v string, w *deform.RowWriter) { w.Set(u.Name, v) })
	}); err == nil {
		t.Fatal("BatchInsertQuery should be rejected by CompileExec")
	}

	// Detached parameter escaped out of CompileSelect callback must fail on ToSQL.
	var leaked deform.ScalarExpr[int64]
	_, err := deform.CompileSelect(func(id *deform.Params[int64]) *deform.SelectQuery[int64] {
		leaked = id.Value()
		return builder.SelectCol(u.ID).From(u).Where(u.ID.EqExpr(leaked)).SelectQuery
	})
	if err != nil {
		t.Fatalf("unexpected compile err: %v", err)
	}
	if _, _, err := builder.SelectCol(u.ID).From(u).Where(u.ID.EqExpr(leaked)).ToSQL(); !errors.Is(err, deform.ErrDetachedParam) {
		t.Fatalf("detached param err = %v, want ErrDetachedParam", err)
	}

	// Foreign parameter from another active CompileSelect must fail with ErrForeignParam.
	_, err = deform.CompileSelect(func(outer *deform.Params[int64]) *deform.SelectQuery[int64] {
		outerArg := outer.Value()
		_, innerErr := deform.CompileSelect(func(*deform.Params[int64]) *deform.SelectQuery[int64] {
			return builder.SelectCol(u.ID).From(u).Where(u.ID.EqExpr(outerArg)).SelectQuery
		})
		if !errors.Is(innerErr, deform.ErrForeignParam) {
			t.Fatalf("foreign param err = %v, want ErrForeignParam", innerErr)
		}
		return builder.SelectCol(u.ID).From(u).Where(u.ID.EqExpr(outerArg)).SelectQuery
	})
	if err != nil {
		t.Fatalf("outer compile failed: %v", err)
	}
}

// --- In-memory database/sql driver verifying real *sql.Stmt & tx.StmtContext ---

type prepDriverState struct {
	mu           sync.Mutex
	prepareCount int
	stmtQueries  int
	stmtExecs    int
	stmtCloses   int
	txQueries    int
	txExecs      int
	connQueries  int
	lastArgs     []any
	rowsPerQuery int
}

type prepTestDriver struct{ state *prepDriverState }

func (d *prepTestDriver) Open(string) (driver.Conn, error) {
	return &prepTestConn{state: d.state}, nil
}

type prepTestConn struct {
	state *prepDriverState
	inTx  bool
}

func (c *prepTestConn) Prepare(string) (driver.Stmt, error) {
	return c.PrepareContext(context.Background(), "")
}
func (c *prepTestConn) PrepareContext(context.Context, string) (driver.Stmt, error) {
	c.state.mu.Lock()
	c.state.prepareCount++
	c.state.mu.Unlock()
	return &prepTestStmt{conn: c}, nil
}
func (c *prepTestConn) Close() error { return nil }
func (c *prepTestConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}
func (c *prepTestConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	c.inTx = true
	return &prepTestTx{conn: c}, nil
}
func (c *prepTestConn) QueryContext(_ context.Context, _ string, args []driver.NamedValue) (driver.Rows, error) {
	c.state.mu.Lock()
	c.state.connQueries++
	c.state.mu.Unlock()
	return &prepTestRows{n: c.state.rowsPerQuery}, nil
}
func (c *prepTestConn) CheckNamedValue(*driver.NamedValue) error { return nil }

type prepTestTx struct{ conn *prepTestConn }

func (t *prepTestTx) Commit() error   { t.conn.inTx = false; return nil }
func (t *prepTestTx) Rollback() error { t.conn.inTx = false; return nil }

type prepTestStmt struct{ conn *prepTestConn }

func (s *prepTestStmt) Close() error {
	s.conn.state.mu.Lock()
	s.conn.state.stmtCloses++
	s.conn.state.mu.Unlock()
	return nil
}
func (s *prepTestStmt) NumInput() int { return -1 }
func (s *prepTestStmt) Exec([]driver.Value) (driver.Result, error) {
	return driver.RowsAffected(1), nil
}
func (s *prepTestStmt) Query([]driver.Value) (driver.Rows, error) {
	return &prepTestRows{n: s.conn.state.rowsPerQuery}, nil
}
func (s *prepTestStmt) CheckNamedValue(*driver.NamedValue) error { return nil }
func (s *prepTestStmt) QueryContext(_ context.Context, args []driver.NamedValue) (driver.Rows, error) {
	s.conn.state.mu.Lock()
	s.conn.state.stmtQueries++
	if s.conn.inTx {
		s.conn.state.txQueries++
	}
	s.conn.state.lastArgs = namedValues(args)
	n := s.conn.state.rowsPerQuery
	s.conn.state.mu.Unlock()
	return &prepTestRows{n: n}, nil
}
func (s *prepTestStmt) ExecContext(_ context.Context, args []driver.NamedValue) (driver.Result, error) {
	s.conn.state.mu.Lock()
	s.conn.state.stmtExecs++
	if s.conn.inTx {
		s.conn.state.txExecs++
	}
	s.conn.state.lastArgs = namedValues(args)
	s.conn.state.mu.Unlock()
	return driver.RowsAffected(1), nil
}

func namedValues(args []driver.NamedValue) []any {
	out := make([]any, len(args))
	for i, a := range args {
		out[i] = a.Value
	}
	return out
}

type prepTestRows struct{ n, i int }

func (r *prepTestRows) Columns() []string { return []string{"id", "name", "balance"} }
func (r *prepTestRows) Close() error      { return nil }
func (r *prepTestRows) Next(dest []driver.Value) error {
	if r.i >= r.n {
		return io.EOF
	}
	r.i++
	dest[0] = int64(r.i)
	dest[1] = "alice"
	dest[2] = int64(r.i * 100)
	return nil
}

var prepDriverSeq atomic.Uint64

func openPrepTestDB(t *testing.T, rows int) (*sql.DB, *prepDriverState) {
	t.Helper()
	state := &prepDriverState{rowsPerQuery: rows}
	name := "deform_prep_test_" + strings.Repeat("x", 0) + string(rune('a'+prepDriverSeq.Add(1)%26)) + "_" + t.Name()
	sql.Register(name, &prepTestDriver{state: state})
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	t.Cleanup(func() { _ = db.Close() })
	return db, state
}

func TestPrepared_StdlibLifecycleAndTransactions(t *testing.T) {
	db, state := openPrepTestDB(t, 2)
	u := benchUsers
	var hookInTx []bool
	c := deform.NewSQLClient(db, postgres.New(), deform.WithHooks(prepHookFunc(
		func(ctx context.Context, info *deform.HookInfo) (context.Context, func(deform.HookResult)) {
			hookInTx = append(hookInTx, info.InTx)
			return ctx, nil
		},
	)))

	selCompiled := deform.MustCompileSelect(func(minBal *deform.Params[int64]) *deform.SelectQuery[prepUserView] {
		return c.Select(func(r *deform.Row) prepUserView {
			return prepUserView{ID: r.Get(u.ID), Name: r.Get(u.Name), Balance: r.Get(u.Balance)}
		}).From(u).Where(u.Balance.GtExpr(minBal.Value()))
	})
	selStmt, err := selCompiled.Prepare(t.Context())
	if err != nil {
		t.Fatalf("Prepare select: %v", err)
	}
	defer selStmt.Close()

	updCompiled := deform.MustCompileExec(func(id *deform.Params[int64]) deform.ExecQuery {
		return c.Update(u).Set(u.Balance, 0).Where(u.ID.EqExpr(id.Value()))
	})
	updStmt, err := updCompiled.Prepare(t.Context())
	if err != nil {
		t.Fatalf("Prepare update: %v", err)
	}
	defer updStmt.Close()

	// Outside transaction: executes via prepared *sql.Stmt, never conn.QueryContext.
	rows, err := selStmt.All(t.Context(), 100)
	if err != nil || len(rows) != 2 {
		t.Fatalf("Prepared All = %d, %v", len(rows), err)
	}
	if _, err := updStmt.Exec(t.Context(), 42); err != nil {
		t.Fatalf("Prepared Exec: %v", err)
	}

	// Inside WithinTx: automatically binds to transaction via tx.StmtContext.
	if err := c.WithinTx(t.Context(), func(txCtx context.Context) error {
		one, err := selStmt.One(txCtx, 200)
		if err != nil || one.ID != 1 {
			return errors.New("unexpected tx One result")
		}
		var iterCount int
		for _, err := range selStmt.Iter(txCtx, 300) {
			if err != nil {
				return err
			}
			iterCount++
			break // early break must still close rows & tx-bound stmt wrapper
		}
		if iterCount != 1 {
			return errors.New("unexpected tx Iter count")
		}
		if _, err := updStmt.Exec(txCtx, 7); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatalf("WithinTx: %v", err)
	}

	// Inside manual BeginTx: hookedTxSession also forwards tx.StmtContext.
	txSess, txCtx, err := c.BeginTx(t.Context())
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	if _, err := selStmt.All(txCtx, 400); err != nil {
		t.Fatalf("BeginTx Prepared All: %v", err)
	}
	if err := txSess.Commit(txCtx); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	state.mu.Lock()
	gotConnQ := state.connQueries
	gotStmtQ := state.stmtQueries
	gotTxQ := state.txQueries
	gotStmtE := state.stmtExecs
	gotTxE := state.txExecs
	state.mu.Unlock()

	if gotConnQ != 0 {
		t.Fatalf("connQueries = %d, want 0 (should always use prepared stmt)", gotConnQ)
	}
	if gotStmtQ != 4 || gotTxQ != 3 {
		t.Fatalf("stmtQueries=%d txQueries=%d, want 4 and 3", gotStmtQ, gotTxQ)
	}
	if gotStmtE != 2 || gotTxE != 1 {
		t.Fatalf("stmtExecs=%d txExecs=%d, want 2 and 1", gotStmtE, gotTxE)
	}
	// Verify hooks saw false, false, true, true, true, true (plus begin/commit tx hooks).
	if len(hookInTx) < 6 || hookInTx[0] || hookInTx[1] {
		t.Fatalf("unexpected hookInTx sequence: %v", hookInTx)
	}

	// Idempotent Close and ErrStmtClosed afterwards.
	if err := selStmt.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := selStmt.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if _, err := selStmt.All(t.Context(), 1); !errors.Is(err, deform.ErrStmtClosed) {
		t.Fatalf("All after Close = %v, want ErrStmtClosed", err)
	}
	if _, err := selStmt.One(t.Context(), 1); !errors.Is(err, deform.ErrStmtClosed) {
		t.Fatalf("One after Close = %v, want ErrStmtClosed", err)
	}
	for _, err := range selStmt.Iter(t.Context(), 1) {
		if !errors.Is(err, deform.ErrStmtClosed) {
			t.Fatalf("Iter after Close = %v, want ErrStmtClosed", err)
		}
	}
	if err := updStmt.Close(); err != nil {
		t.Fatalf("upd Close: %v", err)
	}
	if _, err := updStmt.Exec(t.Context(), 1); !errors.Is(err, deform.ErrStmtClosed) {
		t.Fatalf("Exec after Close = %v, want ErrStmtClosed", err)
	}
}

func TestPrepared_NonPreparerAndTxFallback(t *testing.T) {
	u := benchUsers
	plain := deform.NewClient(&recordingExec{rows: 1}, postgres.New())
	q := deform.MustCompileSelect(func(id *deform.Params[int64]) *deform.SelectQuery[int64] {
		return plain.SelectCol(u.ID).From(u).Where(u.ID.EqExpr(id.Value())).SelectQuery
	})
	if _, err := q.Prepare(t.Context()); err == nil || !strings.Contains(err.Error(), "StmtPreparer") {
		t.Fatalf("non-preparer Prepare err = %v", err)
	}

	// Custom TxBeginner that supports StmtPreparer but whose TxSession does NOT
	// implement txStmtBinder: inside WithinTx, PreparedQuery/Exec must fall back
	// to the transaction executor rather than executing outside the transaction.
	exec := &customPrepBeginner{}
	c := deform.NewClient(exec, postgres.New())
	selQ := deform.MustCompileSelect(func(id *deform.Params[int64]) *deform.SelectQuery[prepUserView] {
		return c.Select(func(r *deform.Row) prepUserView {
			return prepUserView{ID: r.Get(u.ID), Name: r.Get(u.Name), Balance: r.Get(u.Balance)}
		}).From(u).Where(u.ID.EqExpr(id.Value()))
	})
	selStmt, err := selQ.Prepare(t.Context())
	if err != nil {
		t.Fatalf("custom Prepare: %v", err)
	}
	defer selStmt.Close()

	updQ := deform.MustCompileExec(func(id *deform.Params[int64]) deform.ExecQuery {
		return c.Update(u).Set(u.Balance, 1).Where(u.ID.EqExpr(id.Value()))
	})
	updStmt, err := updQ.Prepare(t.Context())
	if err != nil {
		t.Fatalf("custom Prepare upd: %v", err)
	}
	defer updStmt.Close()

	if err := c.WithinTx(t.Context(), func(txCtx context.Context) error {
		if _, err := selStmt.All(txCtx, 1); err != nil {
			return err
		}
		_, err := updStmt.Exec(txCtx, 1)
		return err
	}); err != nil {
		t.Fatalf("WithinTx fallback: %v", err)
	}
	if exec.txQueries.Load() != 1 || exec.txExecs.Load() != 1 {
		t.Fatalf("expected tx fallback: txQueries=%d txExecs=%d", exec.txQueries.Load(), exec.txExecs.Load())
	}
	if exec.stmtQueries.Load() != 0 || exec.stmtExecs.Load() != 0 {
		t.Fatalf("leaked outside tx: stmtQueries=%d stmtExecs=%d", exec.stmtQueries.Load(), exec.stmtExecs.Load())
	}
}

func TestPrepared_ConcurrentRace(t *testing.T) {
	db, _ := openPrepTestDB(t, 5)
	u := benchUsers
	c := deform.NewSQLClient(db, postgres.New())

	selCompiled := deform.MustCompileSelect(func(minBal *deform.Params[int64]) *deform.SelectQuery[prepUserView] {
		return c.Select(func(r *deform.Row) prepUserView {
			return prepUserView{ID: r.Get(u.ID), Name: r.Get(u.Name), Balance: r.Get(u.Balance)}
		}).From(u).Where(u.Balance.GtExpr(minBal.Value()))
	})
	selPrepared, err := selCompiled.Prepare(t.Context())
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	defer selPrepared.Close()

	updCompiled := deform.MustCompileExec(func(id *deform.Params[int64]) deform.ExecQuery {
		return c.Update(u).Set(u.Balance, 10).Where(u.ID.EqExpr(id.Value()))
	})
	updPrepared, err := updCompiled.Prepare(t.Context())
	if err != nil {
		t.Fatalf("Prepare upd: %v", err)
	}
	defer updPrepared.Close()

	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			ctx := context.Background()
			for i := range 25 {
				param := id*100 + int64(i)
				if rows, err := selCompiled.All(ctx, param); err != nil || len(rows) != 5 {
					t.Errorf("compiled All: %d, %v", len(rows), err)
					return
				}
				if rows, err := selPrepared.All(ctx, param); err != nil || len(rows) != 5 {
					t.Errorf("prepared All: %d, %v", len(rows), err)
					return
				}
				if _, err := updCompiled.Exec(ctx, param); err != nil {
					t.Errorf("compiled Exec: %v", err)
					return
				}
				if _, err := updPrepared.Exec(ctx, param); err != nil {
					t.Errorf("prepared Exec: %v", err)
					return
				}
			}
		}(int64(g))
	}
	wg.Wait()
}

// --- Lightweight mock executors for unit tests ---

type recordingExec struct {
	rows     int
	affected int64
	lastSQL  string
	lastArgs []any
}

type staticResult int64

func (staticResult) LastInsertId() (int64, error)   { return 0, nil }
func (r staticResult) RowsAffected() (int64, error) { return int64(r), nil }

func (e *recordingExec) ExecContext(_ context.Context, query string, args ...any) (deform.Result, error) {
	e.lastSQL = query
	e.lastArgs = args
	return staticResult(e.affected), nil
}

type prepMockRows struct{ n, i int }

func (r *prepMockRows) Next() bool {
	if r.i >= r.n {
		return false
	}
	r.i++
	return true
}
func (r *prepMockRows) Scan(dest ...any) error {
	if len(dest) >= 1 {
		*(dest[0].(*int64)) = int64(r.i)
	}
	if len(dest) >= 2 {
		*(dest[1].(*string)) = "alice"
	}
	if len(dest) >= 3 {
		*(dest[2].(*int64)) = int64(r.i * 100)
	}
	return nil
}
func (r *prepMockRows) Err() error   { return nil }
func (r *prepMockRows) Close() error { return nil }

func (e *recordingExec) QueryContext(_ context.Context, query string, args ...any) (deform.Rows, error) {
	e.lastSQL = query
	e.lastArgs = args
	return &prepMockRows{n: e.rows}, nil
}

type customPrepBeginner struct {
	stmtQueries atomic.Int64
	stmtExecs   atomic.Int64
	txQueries   atomic.Int64
	txExecs     atomic.Int64
}

func (b *customPrepBeginner) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return staticResult(1), nil
}
func (b *customPrepBeginner) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return &benchRows{n: 1}, nil
}
func (b *customPrepBeginner) PrepareContext(context.Context, string) (deform.PreparedStmt, error) {
	return &customPrepStmt{b: b}, nil
}
func (b *customPrepBeginner) BeginTx(context.Context, *deform.TxOptions) (deform.TxSession, error) {
	return &customTxSession{b: b}, nil
}

type customPrepStmt struct{ b *customPrepBeginner }

func (s *customPrepStmt) ExecContext(context.Context, ...any) (deform.Result, error) {
	s.b.stmtExecs.Add(1)
	return staticResult(1), nil
}
func (s *customPrepStmt) QueryContext(context.Context, ...any) (deform.Rows, error) {
	s.b.stmtQueries.Add(1)
	return &benchRows{n: 1}, nil
}
func (s *customPrepStmt) Close() error { return nil }

type customTxSession struct{ b *customPrepBeginner }

func (s *customTxSession) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	s.b.txExecs.Add(1)
	return staticResult(1), nil
}
func (s *customTxSession) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	s.b.txQueries.Add(1)
	return &benchRows{n: 1}, nil
}
func (s *customTxSession) Commit(context.Context) error   { return nil }
func (s *customTxSession) Rollback(context.Context) error { return nil }
