// Package pgxdeform adapts native pgx connections, pools, and transactions to deform.
package pgxdeform

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DB is the common interface implemented by pgx connections and pools.
type DB interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error)
}

// NewAdapter wraps db for use with deform. Nil pools and connections return nil.
func NewAdapter(db DB) deform.TxBeginner {
	switch db := db.(type) {
	case nil:
		return nil
	case *pgxpool.Pool:
		if db == nil {
			return nil
		}
	case *pgx.Conn:
		if db == nil {
			return nil
		}
	}
	return &adapter{executor: executor{db: db}, db: db}
}

// NewClient creates a PostgreSQL client. A nil db creates a client for SQL building.
func NewClient(db DB, opts ...deform.ClientOption) *deform.Client {
	return deform.NewClient(NewAdapter(db), postgres.New(), opts...)
}

// WrapTx adapts an externally managed transaction; the caller retains ownership.
// Because PostgreSQL connections execute queries sequentially without wire
// multiplexing, callers must not execute another query on the wrapped session
// while an Iter cursor on the same transaction is still open (collect with All
// first or execute after the loop).
func WrapTx(tx pgx.Tx) deform.TxSession {
	if tx == nil {
		return nil
	}
	return &txSession{tx: tx}
}

type executor struct {
	db interface {
		Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
		Query(context.Context, string, ...any) (pgx.Rows, error)
	}
}

func (e executor) ExecContext(ctx context.Context, query string, args ...any) (deform.Result, error) {
	tag, err := e.db.Exec(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return result{tag}, nil
}

func (e executor) QueryContext(ctx context.Context, query string, args ...any) (deform.Rows, error) {
	rows, err := e.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return rowSet{rows}, nil
}

type adapter struct {
	executor
	db DB
}

func (a *adapter) BeginTx(ctx context.Context, opts *deform.TxOptions) (deform.TxSession, error) {
	var pgxOpts pgx.TxOptions
	if opts != nil {
		switch opts.Isolation {
		case sql.LevelDefault:
		case sql.LevelReadUncommitted:
			pgxOpts.IsoLevel = pgx.ReadUncommitted
		case sql.LevelReadCommitted:
			pgxOpts.IsoLevel = pgx.ReadCommitted
		case sql.LevelRepeatableRead:
			pgxOpts.IsoLevel = pgx.RepeatableRead
		case sql.LevelSerializable:
			pgxOpts.IsoLevel = pgx.Serializable
		default:
			return nil, fmt.Errorf("pgxdeform: unsupported isolation level %s", opts.Isolation)
		}
		if opts.ReadOnly {
			pgxOpts.AccessMode = pgx.ReadOnly
		}
	}
	tx, err := a.db.BeginTx(ctx, pgxOpts)
	if err != nil {
		return nil, err
	}
	return WrapTx(tx), nil
}

type pgPreparer interface {
	Prepare(ctx context.Context, name, sql string) (*pgconn.StatementDescription, error)
}

func (a *adapter) PrepareContext(ctx context.Context, query string) (deform.PreparedStmt, error) {
	switch db := a.db.(type) {
	case *pgxpool.Pool:
		conn, err := db.Acquire(ctx)
		if err != nil {
			return nil, err
		}
		var prepErr error
		func() {
			defer conn.Release()
			_, prepErr = conn.Conn().Prepare(ctx, "", query)
		}()
		if prepErr != nil {
			return nil, prepErr
		}
	case pgPreparer:
		if _, err := db.Prepare(ctx, "", query); err != nil {
			return nil, err
		}
	}
	return &pgxStmt{exec: a, query: query}, nil
}

type txSession struct {
	mu       sync.Mutex
	tx       pgx.Tx
	finished atomic.Bool
}

func (s *txSession) ExecContext(ctx context.Context, query string, args ...any) (deform.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tag, err := s.tx.Exec(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return result{tag}, nil
}

func (s *txSession) QueryContext(ctx context.Context, query string, args ...any) (deform.Rows, error) {
	s.mu.Lock()
	rows, err := s.tx.Query(ctx, query, args...)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	return &txRowSet{Rows: rows, mu: &s.mu}, nil
}

func (s *txSession) PrepareContext(ctx context.Context, query string) (deform.PreparedStmt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished.Load() {
		return nil, deform.ErrStmtClosed
	}
	if _, err := s.tx.Prepare(ctx, "", query); err != nil {
		return nil, err
	}
	return &pgxStmt{exec: s, query: query}, nil
}

func (s *txSession) Commit(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finished.Store(true)
	return s.tx.Commit(ctx)
}

func (s *txSession) Rollback(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finished.Store(true)
	return s.tx.Rollback(ctx)
}

// TxFinished reports whether Commit or Rollback has been called on this session.
func (s *txSession) TxFinished() bool {
	if s == nil {
		return true
	}
	return s.finished.Load()
}

type pgxStmt struct {
	exec   deform.Executor
	query  string
	closed atomic.Bool
}

func (s *pgxStmt) ExecContext(ctx context.Context, args ...any) (deform.Result, error) {
	if s.closed.Load() {
		return nil, deform.ErrStmtClosed
	}
	return s.exec.ExecContext(ctx, s.query, args...)
}

func (s *pgxStmt) QueryContext(ctx context.Context, args ...any) (deform.Rows, error) {
	if s.closed.Load() {
		return nil, deform.ErrStmtClosed
	}
	return s.exec.QueryContext(ctx, s.query, args...)
}

func (s *pgxStmt) Close() error {
	s.closed.Store(true)
	return nil
}

type rowSet struct{ pgx.Rows }

func (r rowSet) Close() error { r.Rows.Close(); return nil }

type txRowSet struct {
	pgx.Rows
	mu   *sync.Mutex
	once sync.Once
}

func (r *txRowSet) Close() error {
	r.once.Do(func() {
		if r.Rows != nil {
			r.Rows.Close()
		}
		if r.mu != nil {
			r.mu.Unlock()
		}
	})
	return nil
}

type result struct{ pgconn.CommandTag }

func (r result) RowsAffected() (int64, error) { return r.CommandTag.RowsAffected(), nil }
func (r result) LastInsertId() (int64, error) { return 0, deform.ErrUnsupportedByDialect }

var (
	_ DB                  = (*pgxpool.Pool)(nil)
	_ DB                  = (*pgx.Conn)(nil)
	_ deform.TxBeginner   = (*adapter)(nil)
	_ deform.StmtPreparer = (*adapter)(nil)
	_ deform.TxSession    = (*txSession)(nil)
	_ deform.StmtPreparer = (*txSession)(nil)
	_ deform.PreparedStmt = (*pgxStmt)(nil)
	_ deform.Rows         = rowSet{}
	_ deform.Rows         = (*txRowSet)(nil)
	_ deform.Result       = result{}
)
