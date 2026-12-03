package deform

import (
	"context"
	"database/sql"
)

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

type stdlibExecutor struct{ db sqlExecutor }

func (e stdlibExecutor) ExecContext(ctx context.Context, query string, args ...any) (Result, error) {
	return e.db.ExecContext(ctx, query, args...)
}
func (e stdlibExecutor) QueryContext(ctx context.Context, query string, args ...any) (Rows, error) {
	rows, err := e.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

type stdlibBeginner struct {
	stdlibExecutor
	beginner interface {
		BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
	}
}

func (e *stdlibBeginner) BeginTx(ctx context.Context, opts *TxOptions) (TxSession, error) {
	var sqlOpts *sql.TxOptions
	if opts != nil {
		sqlOpts = &sql.TxOptions{Isolation: opts.Isolation, ReadOnly: opts.ReadOnly}
	}
	tx, err := e.beginner.BeginTx(ctx, sqlOpts)
	if err != nil {
		return nil, err
	}
	return &stdlibTx{stdlibExecutor: stdlibExecutor{tx}, tx: tx}, nil
}

type stdlibTx struct {
	stdlibExecutor
	tx *sql.Tx
}

func (e *stdlibTx) Commit(context.Context) error   { return e.tx.Commit() }
func (e *stdlibTx) Rollback(context.Context) error { return e.tx.Rollback() }

var (
	_ TxBeginner  = (*stdlibBeginner)(nil)
	_ TxSession   = (*stdlibTx)(nil)
	_ sqlExecutor = (*sql.DB)(nil)
	_ sqlExecutor = (*sql.Conn)(nil)
	_ sqlExecutor = (*sql.Tx)(nil)
)
