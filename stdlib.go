package deform

import (
	"context"
	"database/sql"
	"sync/atomic"
)

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	PrepareContext(context.Context, string) (*sql.Stmt, error)
}

type stdlibStmt struct{ stmt *sql.Stmt }

func (s *stdlibStmt) ExecContext(ctx context.Context, args ...any) (Result, error) {
	return s.stmt.ExecContext(ctx, args...)
}
func (s *stdlibStmt) QueryContext(ctx context.Context, args ...any) (Rows, error) {
	rows, err := s.stmt.QueryContext(ctx, args...)
	if err != nil {
		return nil, err
	}
	return rows, nil
}
func (s *stdlibStmt) Close() error { return s.stmt.Close() }

// txStmtBinder adapts a database-level PreparedStmt to run inside a transaction
// (e.g. via (*sql.Tx).StmtContext). closeAfter indicates whether the returned
// statement wrapper should be closed once the single execution finishes.
type txStmtBinder interface {
	bindStmt(ctx context.Context, stmt PreparedStmt) (bound PreparedStmt, closeAfter bool, err error)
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
func (e stdlibExecutor) PrepareContext(ctx context.Context, query string) (PreparedStmt, error) {
	stmt, err := e.db.PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	return &stdlibStmt{stmt: stmt}, nil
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
	tx       *sql.Tx
	finished atomic.Bool
}

func (e *stdlibTx) Commit(context.Context) error {
	e.finished.Store(true)
	return e.tx.Commit()
}
func (e *stdlibTx) Rollback(context.Context) error {
	e.finished.Store(true)
	return e.tx.Rollback()
}

// TxFinished reports whether Commit or Rollback has been called on this transaction.
func (e *stdlibTx) TxFinished() bool { return e.finished.Load() }
func (e *stdlibTx) bindStmt(ctx context.Context, stmt PreparedStmt) (PreparedStmt, bool, error) {
	if e.finished.Load() {
		return nil, false, ErrStmtClosed
	}
	s, ok := stmt.(*stdlibStmt)
	if !ok || s == nil || s.stmt == nil {
		return nil, false, nil
	}
	return &stdlibStmt{stmt: e.tx.StmtContext(ctx, s.stmt)}, true, nil
}

var (
	_ TxBeginner   = (*stdlibBeginner)(nil)
	_ TxSession    = (*stdlibTx)(nil)
	_ StmtPreparer = stdlibExecutor{}
	_ PreparedStmt = (*stdlibStmt)(nil)
	_ txStmtBinder = (*stdlibTx)(nil)
	_ sqlExecutor  = (*sql.DB)(nil)
	_ sqlExecutor  = (*sql.Conn)(nil)
	_ sqlExecutor  = (*sql.Tx)(nil)
)
