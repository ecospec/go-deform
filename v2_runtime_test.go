package deform_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
)

type stubErr struct{ msg string }

func (e stubErr) Error() string { return e.msg }

type fakeRuntimeDB struct {
	mu      sync.Mutex
	queries []string
	execErr error
	tx      *fakeRuntimeTx
	rows    [][]any
	cols    []string
}

func (f *fakeRuntimeDB) ExecContext(_ context.Context, q string, _ ...any) (deform.Result, error) {
	f.mu.Lock()
	f.queries = append(f.queries, q)
	err := f.execErr
	f.mu.Unlock()
	return fakeRes(1), err
}

func (f *fakeRuntimeDB) QueryContext(_ context.Context, q string, _ ...any) (deform.Rows, error) {
	f.mu.Lock()
	f.queries = append(f.queries, q)
	rows := f.rows
	cols := f.cols
	f.mu.Unlock()
	return &fakeRuntimeRows{data: rows, cols: cols, idx: -1}, nil
}

func (f *fakeRuntimeDB) BeginTx(context.Context, *deform.TxOptions) (deform.TxSession, error) {
	if f.tx == nil {
		f.tx = &fakeRuntimeTx{db: f}
	}
	return f.tx, nil
}

type fakeRuntimeTx struct {
	db        *fakeRuntimeDB
	committed bool
	rolled    bool
}

func (t *fakeRuntimeTx) ExecContext(ctx context.Context, q string, args ...any) (deform.Result, error) {
	return t.db.ExecContext(ctx, q, args...)
}
func (t *fakeRuntimeTx) QueryContext(ctx context.Context, q string, args ...any) (deform.Rows, error) {
	return t.db.QueryContext(ctx, q, args...)
}
func (t *fakeRuntimeTx) Commit(context.Context) error   { t.committed = true; return nil }
func (t *fakeRuntimeTx) Rollback(context.Context) error { t.rolled = true; return nil }

type fakeRes int64

func (fakeRes) LastInsertId() (int64, error)   { return 0, nil }
func (r fakeRes) RowsAffected() (int64, error) { return int64(r), nil }

type fakeRuntimeRows struct {
	data [][]any
	cols []string
	idx  int
}

func (r *fakeRuntimeRows) Next() bool {
	r.idx++
	return r.idx < len(r.data)
}
func (r *fakeRuntimeRows) Scan(dest ...any) error {
	for i, d := range dest {
		if sc, ok := d.(sql.Scanner); ok {
			if err := sc.Scan(r.data[r.idx][i]); err != nil {
				return err
			}
		}
	}
	return nil
}
func (r *fakeRuntimeRows) Columns() ([]string, error) { return r.cols, nil }
func (r *fakeRuntimeRows) Err() error                 { return nil }
func (r *fakeRuntimeRows) Close() error               { return nil }

func TestOA2_CompiledQueryConcurrentRace(t *testing.T) {
	db := &fakeRuntimeDB{rows: [][]any{{int64(42), "alice"}}}
	c := deform.NewClient(db, postgres.New())
	type row struct {
		ID   int64
		Name string
	}
	q := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[row] {
		return c.Select(func(r *deform.Row) row {
			return row{ID: r.Get(v2Users.ID), Name: r.Get(v2Users.Name)}
		}).From(v2Users).Where(v2Users.ID.EqExpr(p.Value()))
	})

	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := range 32 {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			got, err := q.One(t.Context(), id)
			if err != nil || got.ID != 42 || got.Name != "alice" {
				errs <- errors.New("unexpected row or error")
			}
		}(int64(i))
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestTxStateAndStrayTxAndAfterCommit(t *testing.T) {
	base := &fakeRuntimeDB{}
	c1 := deform.NewClient(base, postgres.New())
	c2 := c1.WithExecutor(&fakeRuntimeDB{})

	// Family isolation (strayTx) vs NewBuilder independent families
	err := c1.WithinTx(t.Context(), func(txCtx context.Context) error {
		if _, err := c2.SelectCol(v2Users.ID).From(v2Users).All(txCtx); !errors.Is(err, deform.ErrWrongPlace) {
			t.Errorf("derived client under parent tx err = %v, want ErrWrongPlace", err)
		}
		if _, err := c2.SelectCol(v2Users.ID).From(v2Users).All(deform.DetachTx(txCtx)); err != nil {
			t.Errorf("DetachTx err = %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	tmpl := deform.NewBuilder(postgres.New())
	indep1 := tmpl.WithExecutor(&fakeRuntimeDB{})
	indep2 := tmpl.WithExecutor(&fakeRuntimeDB{})
	if err := indep1.WithinTx(t.Context(), func(txCtx context.Context) error {
		_, err := indep2.SelectCol(v2Users.ID).From(v2Users).All(txCtx)
		return err
	}); err != nil {
		t.Errorf("NewBuilder independent clients should not trigger strayTx: %v", err)
	}

	// Nested WithinTx with options -> ErrNestedTxOptions
	if err := c1.WithinTx(t.Context(), func(txCtx context.Context) error {
		return c1.WithinTx(txCtx, func(context.Context) error { return nil }, deform.WithReadOnly())
	}); !errors.Is(err, deform.ErrNestedTxOptions) {
		t.Errorf("nested WithinTx opts err = %v, want ErrNestedTxOptions", err)
	}

	// AfterCommit runs on outermost commit, dropped on Savepoint rollback
	var order []string
	if err := c1.WithinTx(t.Context(), func(txCtx context.Context) error {
		if err := c1.AfterCommit(txCtx, func(context.Context) error {
			order = append(order, "outer")
			return nil
		}); err != nil {
			return err
		}
		_ = c1.Savepoint(txCtx, func(spCtx context.Context) error {
			_ = c1.AfterCommit(spCtx, func(context.Context) error {
				order = append(order, "rolled-back")
				return nil
			})
			return stubErr{"sp fail"}
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(order, ",") != "outer" {
		t.Errorf("AfterCommit order = %v, want [outer]", order)
	}
}

func TestSecretErrorRedactionOnFakeDriver(t *testing.T) {
	db := &errQueryDB{err: stubErr{"server rejected token top-secret-token"}}
	c := deform.NewClient(db, postgres.New())
	_, err := c.SelectCol(v2Users.ID).From(v2Users).Where(
		v2Users.Email.EqExpr(deform.ExprFromNode[string](deform.Secret("top-secret-token"))),
	).All(t.Context())
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "top-secret-token") || !strings.Contains(err.Error(), "redacted") {
		t.Errorf("expected redacted error, got %v", err)
	}
	var se stubErr
	if !errors.As(err, &se) {
		t.Errorf("expected errors.As to still unwrap original error")
	}
}

type errQueryDB struct{ err error }

func (d *errQueryDB) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return nil, d.err
}
func (d *errQueryDB) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return nil, d.err
}

func TestConcurrentQueryBranching(t *testing.T) {
	b := deform.NewBuilder(postgres.New())
	base := b.SelectCol(v2Users.ID).From(v2Users)
	var wg sync.WaitGroup
	errCh := make(chan error, 32)
	for i := range 32 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			var q *deform.SelectQuery[int64]
			want := "email"
			if idx%2 == 0 {
				q = base.Where(v2Users.ID.Eq(int64(idx))).Limit(5)
				want = "id"
			} else {
				q = base.Where(v2Users.Email.Eq("u@test")).Offset(idx)
			}
			sqlText, _, err := q.ToSQL()
			if err != nil {
				errCh <- err
				return
			}
			if !strings.Contains(sqlText, want) {
				errCh <- stubErr{"branch clobbered: " + sqlText}
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
}
