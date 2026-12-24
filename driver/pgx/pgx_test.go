package pgxdeform_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
	pgxdeform "github.com/ecospec/go-deform/driver/pgx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type fakeDB struct {
	ctx               context.Context
	query             string
	args              []any
	execs, queries    int
	prepares          int
	rows              pgx.Rows
	execErr, queryErr error
	prepareErr        error
	tx                *fakeTx
	opts              pgx.TxOptions
	begins            int
	beginErr          error
}

func (db *fakeDB) Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	db.ctx, db.query, db.args = ctx, query, args
	db.execs++
	return pgconn.NewCommandTag("DELETE 3"), db.execErr
}

func (db *fakeDB) Query(ctx context.Context, query string, args ...any) (pgx.Rows, error) {
	db.ctx, db.query, db.args = ctx, query, args
	db.queries++
	return db.rows, db.queryErr
}

func (db *fakeDB) Prepare(ctx context.Context, _ string, sql string) (*pgconn.StatementDescription, error) {
	db.ctx, db.query = ctx, sql
	db.prepares++
	if db.prepareErr != nil {
		return nil, db.prepareErr
	}
	return &pgconn.StatementDescription{SQL: sql}, nil
}

func (db *fakeDB) BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
	db.ctx, db.opts = ctx, opts
	db.begins++
	if db.beginErr != nil {
		return nil, db.beginErr
	}
	return db.tx, nil
}

type fakeTx struct {
	pgx.Tx
	db                     *fakeDB
	commits, rollbacks     int
	commitCtx, rollbackCtx context.Context
	rollbackCtxErrOnCall   error
	commitErr, rollbackErr error
}

func (tx *fakeTx) Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	return tx.db.Exec(ctx, query, args...)
}

func (tx *fakeTx) Query(ctx context.Context, query string, args ...any) (pgx.Rows, error) {
	return tx.db.Query(ctx, query, args...)
}

func (tx *fakeTx) Commit(ctx context.Context) error {
	tx.commits++
	tx.commitCtx = ctx
	return tx.commitErr
}

func (tx *fakeTx) Rollback(ctx context.Context) error {
	tx.rollbacks++
	tx.rollbackCtx = ctx
	tx.rollbackCtxErrOnCall = ctx.Err()
	return tx.rollbackErr
}

func (tx *fakeTx) Prepare(ctx context.Context, _ string, sql string) (*pgconn.StatementDescription, error) {
	if tx.db == nil {
		return &pgconn.StatementDescription{SQL: sql}, nil
	}
	return tx.db.Prepare(ctx, "", sql)
}

type fakeRows struct {
	pgx.Rows
	data             [][]any
	index, closes    int
	scanErr, rowsErr error
}

func (r *fakeRows) Next() bool {
	if r.index == len(r.data) {
		return false
	}
	r.index++
	return true
}

func (r *fakeRows) Scan(dest ...any) error {
	if r.scanErr != nil {
		return r.scanErr
	}
	values := r.data[r.index-1]
	if len(dest) != len(values) {
		return fmt.Errorf("scan arity: %d != %d", len(dest), len(values))
	}
	for i, target := range dest {
		switch target := target.(type) {
		case sql.Scanner:
			if err := target.Scan(values[i]); err != nil {
				return err
			}
		case *int64:
			*target = values[i].(int64)
		case *string:
			*target = values[i].(string)
		default:
			return fmt.Errorf("unsupported scan target %T", target)
		}
	}
	return nil
}

func (r *fakeRows) Close()     { r.closes++ }
func (r *fakeRows) Err() error { return r.rowsErr }

var users = deform.NewTable(struct {
	deform.Meta `table:"users" schema:"auth"`
	ID          deform.Col[int64]  `db:"id,pk"`
	Name        deform.Col[string] `db:"name"`
}{})

type hookFunc func(context.Context, *deform.HookInfo) (context.Context, func(deform.HookResult))

func (h hookFunc) Before(ctx context.Context, info *deform.HookInfo) (context.Context, func(deform.HookResult)) {
	return h(ctx, info)
}

func TestNewClient(t *testing.T) {
	db := &fakeDB{}
	var info deform.HookInfo
	var hookResult deform.HookResult
	client := pgxdeform.NewClient(db, deform.WithHooks(hookFunc(func(ctx context.Context, i *deform.HookInfo) (context.Context, func(deform.HookResult)) {
		info = *i
		return ctx, func(result deform.HookResult) { hookResult = result }
	})))
	result, err := client.Delete(users).Where(users.ID.Eq(9)).Exec(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if db.query != `DELETE FROM "auth"."users" WHERE "users"."id" = $1` || !slices.Equal(db.args, []any{int64(9)}) || db.ctx != t.Context() {
		t.Fatalf("Exec = %q, %v, ctx=%v", db.query, db.args, db.ctx)
	}
	if info.Dialect != "postgresql" || info.Operation != deform.OpDelete || hookResult.Rows != 3 || hookResult.Err != nil {
		t.Fatalf("hook = %+v, %+v", info, hookResult)
	}
	affected, err := result.RowsAffected()
	if affected != 3 || err != nil {
		t.Fatalf("RowsAffected = %d, %v", affected, err)
	}
	id, err := result.LastInsertId()
	if id != 0 || !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("LastInsertId = %d, %v", id, err)
	}
}

func TestNewClientNilDB(t *testing.T) {
	for _, tt := range []struct {
		name string
		db   pgxdeform.DB
	}{
		{"nil", nil},
		{"nil pool", (*pgxpool.Pool)(nil)},
		{"nil connection", (*pgx.Conn)(nil)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := pgxdeform.NewClient(tt.db)
			query := client.SelectCol(users.ID).From(users)
			if _, _, err := query.ToSQL(); err != nil {
				t.Fatalf("ToSQL = %v", err)
			}
			if _, err := query.All(t.Context()); !errors.Is(err, deform.ErrNoExecutor) {
				t.Fatalf("All = %v", err)
			}
			called := false
			err := client.WithinTx(t.Context(), func(context.Context) error { called = true; return nil })
			if !errors.Is(err, deform.ErrNoExecutor) || called {
				t.Fatalf("WithinTx = %v, called=%v", err, called)
			}
		})
	}
}

func TestWithinTxOptions(t *testing.T) {
	for _, level := range []struct {
		isolation sql.IsolationLevel
		want      pgx.TxIsoLevel
	}{
		{sql.LevelDefault, ""},
		{sql.LevelReadUncommitted, pgx.ReadUncommitted},
		{sql.LevelReadCommitted, pgx.ReadCommitted},
		{sql.LevelRepeatableRead, pgx.RepeatableRead},
		{sql.LevelSerializable, pgx.Serializable},
	} {
		for _, readOnly := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/readOnly=%v", level.isolation, readOnly), func(t *testing.T) {
				tx := &fakeTx{db: &fakeDB{rows: &fakeRows{data: [][]any{{int64(7)}}}}}
				db := &fakeDB{tx: tx}
				client := pgxdeform.NewClient(db)
				opts := []deform.TxOption{deform.WithIsolation(level.isolation)}
				wantOpts := pgx.TxOptions{IsoLevel: level.want}
				if readOnly {
					opts = append(opts, deform.WithReadOnly())
					wantOpts.AccessMode = pgx.ReadOnly
				}
				err := client.WithinTx(t.Context(), func(ctx context.Context) error {
					if !client.InTx(ctx) {
						t.Fatal("transaction context did not select the session")
					}
					if readOnly {
						if _, err := client.Delete(users).Where(users.ID.Eq(7)).Exec(ctx); !errors.Is(err, deform.ErrReadOnlyTx) {
							return fmt.Errorf("read-only delete = %v, want ErrReadOnlyTx", err)
						}
					} else {
						if _, err := client.Delete(users).Where(users.ID.Eq(7)).Exec(ctx); err != nil {
							return err
						}
					}
					id, err := client.SelectCol(users.ID).From(users).One(ctx)
					if err != nil || id != 7 {
						t.Fatalf("transaction query = %d, %v", id, err)
					}
					return nil
				}, opts...)
				wantExecs := 1
				if readOnly {
					wantExecs = 0
				}
				if err != nil || db.opts != wantOpts || db.begins != 1 || tx.commits != 1 || tx.rollbacks != 0 || tx.db.execs != wantExecs || tx.db.queries != 1 || db.execs != 0 || db.queries != 0 {
					t.Fatalf("WithinTx = %v, opts=%+v, db=%+v, tx=%+v", err, db.opts, db, tx)
				}
			})
		}
	}
}

func TestBeginTxNilOptions(t *testing.T) {
	db := &fakeDB{tx: &fakeTx{db: &fakeDB{}}}
	session, err := pgxdeform.NewAdapter(db).BeginTx(t.Context(), nil)
	if err != nil || session == nil || db.opts != (pgx.TxOptions{}) || db.ctx != t.Context() {
		t.Fatalf("BeginTx = %v, %v, opts=%+v", session, err, db.opts)
	}
	if err := session.Rollback(t.Context()); err != nil || db.tx.rollbacks != 1 || db.tx.rollbackCtx != t.Context() {
		t.Fatalf("Rollback = %v, tx=%+v", err, db.tx)
	}
}

func TestUnsupportedIsolation(t *testing.T) {
	for _, level := range []sql.IsolationLevel{sql.LevelWriteCommitted, sql.LevelSnapshot, sql.LevelLinearizable, -1, 99} {
		t.Run(level.String(), func(t *testing.T) {
			db := &fakeDB{}
			called := false
			err := pgxdeform.NewClient(db).WithinTx(t.Context(), func(context.Context) error { called = true; return nil }, deform.WithIsolation(level))
			if err == nil || !strings.Contains(err.Error(), "isolation") || called || db.begins != 0 {
				t.Fatalf("WithinTx = %v, callback=%v, begins=%d", err, called, db.begins)
			}
		})
	}
}

func TestQueryContext(t *testing.T) {
	raw := &fakeRows{data: [][]any{{int64(1), "Ada"}}}
	db := &fakeDB{rows: raw}
	rows, err := pgxdeform.NewAdapter(db).QueryContext(t.Context(), "SELECT id, name FROM users WHERE id = $1", int64(1))
	if err != nil {
		t.Fatal(err)
	}
	if !rows.Next() {
		t.Fatal("missing row")
	}
	var id int64
	var name string
	if err := rows.Scan(&id, &name); err != nil || id != 1 || name != "Ada" {
		t.Fatalf("Scan = %d, %q, %v", id, name, err)
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatal("unexpected extra row or iteration error")
	}
	if err := rows.Close(); err != nil || raw.closes != 1 {
		t.Fatalf("Close = %v, closes=%d", err, raw.closes)
	}
	if db.ctx != t.Context() || db.query != "SELECT id, name FROM users WHERE id = $1" || !slices.Equal(db.args, []any{int64(1)}) {
		t.Fatalf("Query = %+v", db)
	}
}

func TestSelectAndIter(t *testing.T) {
	for _, mode := range []string{"All", "Iter", "Iter early break"} {
		t.Run(mode, func(t *testing.T) {
			raw := &fakeRows{data: [][]any{{int64(1), "Ada"}, {int64(2), "Grace"}}}
			db := &fakeDB{rows: raw}
			type user struct {
				ID   int64
				Name string
			}
			query := pgxdeform.NewClient(db).Select(func(r *deform.Row) user {
				return user{r.Get(users.ID), r.Get(users.Name)}
			}).From(users).Where(users.ID.Gte(1))
			var got []user
			if mode == "All" {
				var err error
				got, err = query.All(t.Context())
				if err != nil {
					t.Fatal(err)
				}
			} else {
				for row, err := range query.Iter(t.Context()) {
					if err != nil {
						t.Fatal(err)
					}
					got = append(got, row)
					if mode == "Iter early break" {
						break
					}
				}
			}
			want := []user{{1, "Ada"}, {2, "Grace"}}
			if mode == "Iter early break" {
				want = want[:1]
			}
			if !slices.Equal(got, want) || raw.closes != 1 || !slices.Equal(db.args, []any{int64(1)}) {
				t.Fatalf("rows=%+v, closes=%d, args=%v", got, raw.closes, db.args)
			}
		})
	}
}

func TestWrapTx(t *testing.T) {
	tx := &fakeTx{db: &fakeDB{rows: &fakeRows{data: [][]any{{int64(42)}}}}}
	var session deform.TxSession = pgxdeform.WrapTx(tx)
	var executor deform.Executor = session
	root := pgxdeform.NewClient(&fakeDB{})
	for _, client := range []*deform.Client{root.WithExecutor(executor), deform.NewClient(session, postgres.New())} {
		if !client.InTx(t.Context()) {
			t.Fatal("external transaction not recognized")
		}
		if err := client.WithinTx(t.Context(), func(ctx context.Context) error {
			_, err := client.Delete(users).Where(users.ID.Eq(42)).Exec(ctx)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	id, err := root.WithExecutor(session).SelectCol(users.ID).From(users).One(t.Context())
	if err != nil || id != 42 || tx.db.execs != 2 || tx.commits != 0 || tx.rollbacks != 0 {
		t.Fatalf("external tx = %d, %v, tx=%+v", id, err, tx)
	}
	if err := session.Commit(t.Context()); err != nil || tx.commits != 1 || tx.commitCtx != t.Context() {
		t.Fatalf("Commit = %v, tx=%+v", err, tx)
	}
}

func TestAdapterErrors(t *testing.T) {
	failure := errors.New("driver failure")
	t.Run("exec", func(t *testing.T) {
		result, err := pgxdeform.NewAdapter(&fakeDB{execErr: failure}).ExecContext(t.Context(), "DELETE FROM users")
		if !errors.Is(err, failure) || result != nil {
			t.Fatalf("ExecContext = %v, %v", result, err)
		}
	})
	t.Run("query", func(t *testing.T) {
		rows, err := pgxdeform.NewAdapter(&fakeDB{queryErr: failure}).QueryContext(t.Context(), "SELECT id FROM users")
		if !errors.Is(err, failure) || rows != nil {
			t.Fatalf("QueryContext = %v, %v", rows, err)
		}
	})
	t.Run("begin", func(t *testing.T) {
		session, err := pgxdeform.NewAdapter(&fakeDB{beginErr: failure}).BeginTx(t.Context(), nil)
		if !errors.Is(err, failure) || session != nil {
			t.Fatalf("BeginTx = %v, %v", session, err)
		}
	})
	for _, operation := range []string{"scan", "iteration"} {
		t.Run(operation, func(t *testing.T) {
			rows := &fakeRows{data: [][]any{{int64(1)}}}
			if operation == "scan" {
				rows.scanErr = failure
			} else {
				rows.rowsErr = failure
			}
			_, err := pgxdeform.NewClient(&fakeDB{rows: rows}).SelectCol(users.ID).From(users).All(t.Context())
			if !errors.Is(err, failure) || rows.closes != 1 {
				t.Fatalf("All = %v, closes=%d", err, rows.closes)
			}
		})
	}
	t.Run("commit", func(t *testing.T) {
		tx := &fakeTx{commitErr: failure}
		err := pgxdeform.NewClient(&fakeDB{tx: tx}).WithinTx(t.Context(), func(context.Context) error { return nil })
		if !errors.Is(err, failure) || tx.commits != 1 {
			t.Fatalf("WithinTx = %v, commits=%d", err, tx.commits)
		}
	})
	t.Run("rollback", func(t *testing.T) {
		callbackErr := errors.New("callback failure")
		tx := &fakeTx{rollbackErr: failure}
		ctx, cancel := context.WithCancel(t.Context())
		err := pgxdeform.NewClient(&fakeDB{tx: tx}).WithinTx(ctx, func(context.Context) error {
			cancel()
			return callbackErr
		})
		defer cancel()
		if !errors.Is(err, failure) || !errors.Is(err, callbackErr) || tx.rollbacks != 1 || tx.commits != 0 || tx.rollbackCtxErrOnCall != nil {
			t.Fatalf("WithinTx = %v, tx=%+v", err, tx)
		}
	})
}

// busyTx simulates pgx.Tx's single-flight wire invariant: overlapping ops or
// unclosed rows return "conn busy" and mutate non-atomic counters (caught by -race).
type busyTx struct {
	pgx.Tx
	active   atomic.Int32
	ops      int
	rowOpens atomic.Int32
}

type busyRows struct {
	pgx.Rows
	tx    *busyTx
	index int
	done  bool
}

func (r *busyRows) Next() bool {
	if r.index > 0 {
		return false
	}
	r.index++
	return true
}

func (r *busyRows) Scan(dest ...any) error {
	if sc, ok := dest[0].(sql.Scanner); ok {
		return sc.Scan(int64(42))
	}
	*dest[0].(*int64) = 42
	return nil
}

func (r *busyRows) Err() error { return nil }
func (r *busyRows) Close() {
	if !r.done {
		r.done = true
		r.tx.active.Add(-1)
	}
}

func (tx *busyTx) enter() error {
	if tx.active.Add(1) != 1 {
		tx.active.Add(-1)
		return errors.New("conn busy")
	}
	return nil
}

func (tx *busyTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	if err := tx.enter(); err != nil {
		return pgconn.CommandTag{}, err
	}
	defer tx.active.Add(-1)
	tx.ops++
	time.Sleep(time.Millisecond)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (tx *busyTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	if err := tx.enter(); err != nil {
		return nil, err
	}
	tx.ops++
	tx.rowOpens.Add(1)
	time.Sleep(time.Millisecond)
	return &busyRows{tx: tx}, nil
}

func (tx *busyTx) Prepare(_ context.Context, _ string, sql string) (*pgconn.StatementDescription, error) {
	if err := tx.enter(); err != nil {
		return nil, err
	}
	defer tx.active.Add(-1)
	tx.ops++
	return &pgconn.StatementDescription{SQL: sql}, nil
}

func (tx *busyTx) Commit(context.Context) error {
	if err := tx.enter(); err != nil {
		return err
	}
	defer tx.active.Add(-1)
	return nil
}

func (tx *busyTx) Rollback(context.Context) error {
	if err := tx.enter(); err != nil {
		return err
	}
	defer tx.active.Add(-1)
	return nil
}

type busyDB struct{ tx pgx.Tx }

func (d *busyDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (d *busyDB) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (d *busyDB) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)  { return d.tx, nil }

func TestTxSession_ConcurrentRaceSafe(t *testing.T) {
	tx := &busyTx{}
	client := pgxdeform.NewClient(&busyDB{tx: tx})
	compiled := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
		return pgxdeform.NewClient(nil).SelectCol(users.ID).From(users).Where(users.ID.EqExpr(p.Value()))
	}).WithClient(client)

	err := client.WithinTx(t.Context(), func(txCtx context.Context) error {
		const workers = 6
		var wg sync.WaitGroup
		errs := make(chan error, workers*3)
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := client.Delete(users).Where(users.ID.Eq(1)).Exec(txCtx); err != nil {
					errs <- err
				}
				if _, err := client.SelectCol(users.ID).From(users).All(txCtx); err != nil {
					errs <- err
				}
				stmt, err := compiled.Prepare(txCtx)
				if err != nil {
					errs <- err
					return
				}
				if _, err := stmt.One(txCtx, 42); err != nil {
					errs <- err
				}
				if err := stmt.Close(); err != nil {
					errs <- err
				}
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if !errors.Is(err, deform.ErrConcurrentTxAccess) {
				return err
			}
		}
		// Sequential query after concurrent burst must still work cleanly.
		if _, err := client.SelectCol(users.ID).From(users).One(txCtx); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("concurrent tx failed: %v", err)
	}
	if tx.rowOpens.Load() == 0 {
		t.Fatalf("rowOpens = %d, want > 0", tx.rowOpens.Load())
	}
}

func TestAdapterAndTx_StmtPreparer(t *testing.T) {
	db := &fakeDB{
		rows: &fakeRows{data: [][]any{{int64(9)}}},
		tx:   &fakeTx{db: &fakeDB{rows: &fakeRows{data: [][]any{{int64(11)}}}}},
	}
	client := pgxdeform.NewClient(db)
	compiled := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
		return client.SelectCol(users.ID).From(users).Where(users.ID.EqExpr(p.Value()))
	})

	stmt, err := compiled.Prepare(t.Context())
	if err != nil {
		t.Fatalf("Prepare(db): %v", err)
	}
	if db.prepares != 1 {
		t.Fatalf("db.prepares = %d, want 1", db.prepares)
	}
	got, err := stmt.One(t.Context(), 9)
	if err != nil || got != 9 {
		t.Fatalf("stmt.One(db) = %d, %v", got, err)
	}
	// Prepared on adapter can still run inside WithinTx.
	if err := client.WithinTx(t.Context(), func(txCtx context.Context) error {
		v, err := stmt.One(txCtx, 11)
		if err != nil || v != 11 {
			return fmt.Errorf("tx One = %d, %v", v, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := stmt.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := stmt.One(t.Context(), 9); !errors.Is(err, deform.ErrStmtClosed) {
		t.Fatalf("post-Close = %v, want ErrStmtClosed", err)
	}

	// Prepare error propagates cleanly.
	prepErr := errors.New("syntax error")
	badClient := pgxdeform.NewClient(&fakeDB{prepareErr: prepErr})
	if _, err := compiled.WithClient(badClient).Prepare(t.Context()); !errors.Is(err, prepErr) {
		t.Fatalf("Prepare error = %v, want %v", err, prepErr)
	}

	// Statement prepared inside WithinTx fails with ErrStmtClosed post-commit.
	db.tx.db.rows = &fakeRows{data: [][]any{{int64(11)}}}
	var txStmt *deform.PreparedQuery[int64, int64]
	var staleTxCtx context.Context
	if err := client.WithinTx(t.Context(), func(txCtx context.Context) error {
		staleTxCtx = txCtx
		var err error
		txStmt, err = compiled.Prepare(txCtx)
		if err != nil {
			return err
		}
		v, err := txStmt.One(txCtx, 11)
		if err != nil || v != 11 {
			return fmt.Errorf("in-tx One = %d, %v", v, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := txStmt.One(t.Context(), 11); !errors.Is(err, deform.ErrStmtClosed) {
		t.Fatalf("post-commit outer ctx = %v, want ErrStmtClosed", err)
	}
	if _, err := txStmt.One(staleTxCtx, 11); !errors.Is(err, deform.ErrStmtClosed) {
		t.Fatalf("post-commit stale tx ctx = %v, want ErrStmtClosed", err)
	}
}

func TestWrapTx_DirectCommitPreparedReuseReturnsErrStmtClosed(t *testing.T) {
	ftx := &fakeTx{db: &fakeDB{rows: &fakeRows{data: [][]any{{int64(11)}}}}}
	sess := pgxdeform.WrapTx(ftx)
	txClient := deform.NewClient(sess, postgres.New())
	compiled := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
		return txClient.SelectCol(users.ID).From(users).Where(users.ID.EqExpr(p.Value()))
	})
	stmt, err := compiled.Prepare(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer stmt.Close()
	if err := sess.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := stmt.One(t.Context(), 11); !errors.Is(err, deform.ErrStmtClosed) {
		t.Fatalf("post-WrapTx.Commit reuse = %v, want ErrStmtClosed", err)
	}
}

func TestTxFromAndPlaceReporter(t *testing.T) {
	ftx := &fakeTx{db: &fakeDB{}}
	db := &fakeDB{tx: ftx}
	client := pgxdeform.NewClient(db)
	if _, ok := pgxdeform.TxFrom(t.Context(), client); ok {
		t.Fatal("expected TxFrom false outside transaction")
	}
	err := client.WithinTx(t.Context(), func(txCtx context.Context) error {
		got, ok := pgxdeform.TxFrom(txCtx, client)
		if !ok || got != ftx {
			t.Fatalf("TxFrom = (%v, %v), want (%v, true)", got, ok, ftx)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	poolAdapter := pgxdeform.NewAdapter(&pgxpool.Pool{})
	if pr, ok := poolAdapter.(deform.PlaceReporter); !ok || pr.Place() != deform.InPool {
		t.Fatalf("pool Place = %v, %v", pr, ok)
	}
	connAdapter := pgxdeform.NewAdapter(&pgx.Conn{})
	if pr, ok := connAdapter.(deform.PlaceReporter); !ok || pr.Place() != deform.InConn {
		t.Fatalf("conn Place = %v, %v", pr, ok)
	}
}
