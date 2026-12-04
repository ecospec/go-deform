package pgxdeform_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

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
	rows              pgx.Rows
	execErr, queryErr error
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
	return tx.rollbackErr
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
					if _, err := client.Delete(users).Where(users.ID.Eq(7)).Exec(ctx); err != nil {
						return err
					}
					id, err := client.SelectCol(users.ID).From(users).One(ctx)
					if err != nil || id != 7 {
						t.Fatalf("transaction query = %d, %v", id, err)
					}
					return nil
				}, opts...)
				if err != nil || db.opts != wantOpts || db.begins != 1 || tx.commits != 1 || tx.rollbacks != 0 || tx.db.execs != 1 || tx.db.queries != 1 || db.execs != 0 || db.queries != 0 {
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
		if !errors.Is(err, failure) || !errors.Is(err, callbackErr) || tx.rollbacks != 1 || tx.commits != 0 || tx.rollbackCtx.Err() != nil {
			t.Fatalf("WithinTx = %v, tx=%+v", err, tx)
		}
	})
}
