// Package pgxdeform adapts native pgx connections, pools, and transactions to deform.
package pgxdeform

import (
	"context"
	"database/sql"
	"fmt"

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
func WrapTx(tx pgx.Tx) deform.TxSession {
	if tx == nil {
		return nil
	}
	return &txSession{executor: executor{db: tx}, tx: tx}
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

type txSession struct {
	executor
	tx pgx.Tx
}

func (s *txSession) Commit(ctx context.Context) error   { return s.tx.Commit(ctx) }
func (s *txSession) Rollback(ctx context.Context) error { return s.tx.Rollback(ctx) }

type rowSet struct{ pgx.Rows }

func (r rowSet) Close() error { r.Rows.Close(); return nil }

type result struct{ pgconn.CommandTag }

func (r result) RowsAffected() (int64, error) { return r.CommandTag.RowsAffected(), nil }
func (r result) LastInsertId() (int64, error) { return 0, deform.ErrUnsupportedByDialect }

var (
	_ DB                = (*pgxpool.Pool)(nil)
	_ DB                = (*pgx.Conn)(nil)
	_ deform.TxBeginner = (*adapter)(nil)
	_ deform.TxSession  = (*txSession)(nil)
	_ deform.Rows       = rowSet{}
	_ deform.Result     = result{}
)
