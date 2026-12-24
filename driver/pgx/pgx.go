// Package pgxdeform adapts native pgx connections, pools, and transactions to deform.
package pgxdeform

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"iter"
	"reflect"
	"strings"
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

func isNilInterface(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	return (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface) && rv.IsNil()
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
	case *pgxpool.Conn:
		if db == nil {
			return nil
		}
	default:
		if isNilInterface(db) {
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
func WrapTx(tx pgx.Tx) deform.TxSession {
	if tx == nil || isNilInterface(tx) {
		return nil
	}
	return &txSession{tx: tx}
}

// TxFrom returns the underlying pgx.Tx for db's active transaction in ctx.
func TxFrom(ctx context.Context, db *deform.Client) (pgx.Tx, bool) {
	if db == nil {
		return nil, false
	}
	sess, ok := db.TxSessionFrom(ctx)
	if !ok {
		return nil, false
	}
	ts, ok := sess.(*txSession)
	if !ok || ts == nil {
		return nil, false
	}
	return ts.tx, true
}

// Listen subscribes to channel on conn and yields incoming notifications until ctx is canceled.
func Listen(ctx context.Context, conn *pgx.Conn, channel string) iter.Seq2[*pgconn.Notification, error] {
	return func(yield func(*pgconn.Notification, error) bool) {
		if conn == nil {
			yield(nil, deform.ErrNoExecutor)
			return
		}
		quoted := `"` + strings.ReplaceAll(channel, `"`, `""`) + `"`
		if _, err := conn.Exec(ctx, "LISTEN "+quoted); err != nil {
			yield(nil, err)
			return
		}
		defer func() {
			_, _ = conn.Exec(context.Background(), "UNLISTEN "+quoted)
		}()
		for {
			n, err := conn.WaitForNotification(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				yield(nil, err)
				return
			}
			if !yield(n, nil) {
				return
			}
		}
	}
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

func (a *adapter) Place() deform.Place {
	switch a.db.(type) {
	case *pgx.Conn, *pgxpool.Conn:
		return deform.InConn
	default:
		return deform.InPool
	}
}

func (a *adapter) AcquireConn(ctx context.Context) (deform.TxBeginner, func(discard bool) error, error) {
	switch db := a.db.(type) {
	case *pgxpool.Pool:
		conn, err := db.Acquire(ctx)
		if err != nil {
			return nil, nil, err
		}
		release := func(discard bool) error {
			if discard {
				_ = conn.Conn().Close(context.Background())
			}
			conn.Release()
			return nil
		}
		return NewAdapter(conn), release, nil
	case *pgx.Conn:
		return a, func(discard bool) error {
			if discard {
				return db.Close(context.Background())
			}
			return nil
		}, nil
	case *pgxpool.Conn:
		return a, func(discard bool) error {
			if discard {
				_ = db.Conn().Close(context.Background())
			}
			return nil
		}, nil
	default:
		return nil, nil, fmt.Errorf("pgxdeform: %T does not support AcquireConn: %w", a.db, deform.ErrUnsupportedByDriver)
	}
}

func (a *adapter) LoadData(ctx context.Context, stmt string, data io.Reader) (int64, error) {
	switch db := a.db.(type) {
	case *pgxpool.Pool:
		conn, err := db.Acquire(ctx)
		if err != nil {
			return 0, err
		}
		defer conn.Release()
		tag, err := conn.Conn().PgConn().CopyFrom(ctx, data, stmt)
		if err != nil {
			return 0, err
		}
		return tag.RowsAffected(), nil
	case *pgxpool.Conn:
		tag, err := db.Conn().PgConn().CopyFrom(ctx, data, stmt)
		if err != nil {
			return 0, err
		}
		return tag.RowsAffected(), nil
	case *pgx.Conn:
		tag, err := db.PgConn().CopyFrom(ctx, data, stmt)
		if err != nil {
			return 0, err
		}
		return tag.RowsAffected(), nil
	default:
		return 0, fmt.Errorf("pgxdeform: %T does not support BulkLoader: %w", a.db, deform.ErrUnsupportedByDriver)
	}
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
	case *pgxpool.Conn:
		if _, err := db.Conn().Prepare(ctx, "", query); err != nil {
			return nil, err
		}
	case pgPreparer:
		if _, err := db.Prepare(ctx, "", query); err != nil {
			return nil, err
		}
	}
	return &pgxStmt{exec: a, query: query}, nil
}

type txSession struct {
	tx       pgx.Tx
	finished atomic.Bool
}

func (s *txSession) ExecContext(ctx context.Context, query string, args ...any) (deform.Result, error) {
	if s.finished.Load() {
		return nil, deform.ErrTxClosed
	}
	tag, err := s.tx.Exec(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return result{tag}, nil
}

func (s *txSession) QueryContext(ctx context.Context, query string, args ...any) (deform.Rows, error) {
	if s.finished.Load() {
		return nil, deform.ErrTxClosed
	}
	rows, err := s.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return rowSet{rows}, nil
}

func (s *txSession) PrepareContext(ctx context.Context, query string) (deform.PreparedStmt, error) {
	if s.finished.Load() {
		return nil, deform.ErrTxClosed
	}
	if _, err := s.tx.Prepare(ctx, "", query); err != nil {
		return nil, err
	}
	return &pgxStmt{exec: s, query: query}, nil
}

func (s *txSession) LoadData(ctx context.Context, stmt string, data io.Reader) (int64, error) {
	if s.finished.Load() {
		return 0, deform.ErrTxClosed
	}
	conn := s.tx.Conn()
	if conn == nil {
		return 0, deform.ErrUnsupportedByDriver
	}
	tag, err := conn.PgConn().CopyFrom(ctx, data, stmt)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (s *txSession) Commit(ctx context.Context) error {
	s.finished.Store(true)
	return s.tx.Commit(ctx)
}

func (s *txSession) Rollback(ctx context.Context) error {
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
	if ts, ok := s.exec.(*txSession); ok && ts.finished.Load() {
		return nil, deform.ErrStmtClosed
	}
	return s.exec.ExecContext(ctx, s.query, args...)
}

func (s *pgxStmt) QueryContext(ctx context.Context, args ...any) (deform.Rows, error) {
	if s.closed.Load() {
		return nil, deform.ErrStmtClosed
	}
	if ts, ok := s.exec.(*txSession); ok && ts.finished.Load() {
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

func (r rowSet) Columns() ([]string, error) {
	fds := r.Rows.FieldDescriptions()
	names := make([]string, len(fds))
	for i, fd := range fds {
		names[i] = fd.Name
	}
	return names, nil
}

type result struct{ pgconn.CommandTag }

func (r result) RowsAffected() (int64, error) { return r.CommandTag.RowsAffected(), nil }
func (r result) LastInsertId() (int64, error) { return 0, deform.ErrUnsupportedByDialect }

var (
	_ DB                   = (*pgxpool.Pool)(nil)
	_ DB                   = (*pgx.Conn)(nil)
	_ DB                   = (*pgxpool.Conn)(nil)
	_ deform.TxBeginner    = (*adapter)(nil)
	_ deform.PlaceReporter = (*adapter)(nil)
	_ deform.ConnAcquirer  = (*adapter)(nil)
	_ deform.BulkLoader    = (*adapter)(nil)
	_ deform.StmtPreparer  = (*adapter)(nil)
	_ deform.TxSession     = (*txSession)(nil)
	_ deform.StmtPreparer  = (*txSession)(nil)
	_ deform.BulkLoader    = (*txSession)(nil)
	_ deform.PreparedStmt  = (*pgxStmt)(nil)
	_ deform.Rows          = rowSet{}
	_ deform.ColumnNamer   = rowSet{}
	_ deform.Result        = result{}
)
