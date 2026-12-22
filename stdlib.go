package deform

import (
	"context"
	"database/sql"
	"sync"
	"sync/atomic"
)

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	PrepareContext(context.Context, string) (*sql.Stmt, error)
}

// WrapSQLDB adapts a *sql.DB to deform.TxBeginner. Returns nil if db is nil.
func WrapSQLDB(db *sql.DB) TxBeginner {
	if db == nil {
		return nil
	}
	return &stdlibBeginner{stdlibExecutor: stdlibExecutor{db}, beginner: db}
}

// WrapSQLConn adapts a *sql.Conn to deform.TxBeginner. Returns nil if conn is nil.
func WrapSQLConn(conn *sql.Conn) TxBeginner {
	if conn == nil {
		return nil
	}
	return &stdlibBeginner{stdlibExecutor: stdlibExecutor{conn}, beginner: conn}
}

// WrapSQLTx adapts a *sql.Tx to deform.TxSession. Returns nil if tx is nil.
func WrapSQLTx(tx *sql.Tx) TxSession {
	if tx == nil {
		return nil
	}
	return &stdlibTx{stdlibExecutor: stdlibExecutor{tx}, tx: tx}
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
	mu       sync.Mutex
	bound    map[*sql.Stmt]*sql.Stmt
	finished atomic.Bool
}

func (e *stdlibTx) ExecContext(ctx context.Context, query string, args ...any) (Result, error) {
	if e.finished.Load() {
		return nil, ErrTxClosed
	}
	return e.stdlibExecutor.ExecContext(ctx, query, args...)
}

func (e *stdlibTx) QueryContext(ctx context.Context, query string, args ...any) (Rows, error) {
	if e.finished.Load() {
		return nil, ErrTxClosed
	}
	return e.stdlibExecutor.QueryContext(ctx, query, args...)
}

func (e *stdlibTx) PrepareContext(ctx context.Context, query string) (PreparedStmt, error) {
	if e.finished.Load() {
		return nil, ErrTxClosed
	}
	return e.stdlibExecutor.PrepareContext(ctx, query)
}

func (e *stdlibTx) closeBound() {
	e.mu.Lock()
	e.finished.Store(true)
	bound := e.bound
	e.bound = nil
	e.mu.Unlock()
	for _, st := range bound {
		_ = st.Close()
	}
}

func (e *stdlibTx) Commit(context.Context) error {
	e.closeBound()
	return e.tx.Commit()
}
func (e *stdlibTx) Rollback(context.Context) error {
	e.closeBound()
	return e.tx.Rollback()
}

// TxFinished reports whether Commit or Rollback has been called on this transaction.
func (e *stdlibTx) TxFinished() bool { return e.finished.Load() }

func (e *stdlibTx) bindStmt(ctx context.Context, stmt PreparedStmt) (PreparedStmt, bool, error) {
	if e.finished.Load() {
		return nil, false, ErrTxClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	s, ok := stmt.(*stdlibStmt)
	if !ok || s == nil || s.stmt == nil {
		return nil, false, nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.finished.Load() {
		return nil, false, ErrTxClosed
	}
	if cached, ok := e.bound[s.stmt]; ok {
		return &stdlibStmt{stmt: cached}, false, nil
	}
	// Use a bounded non-canceled context to bind the tx-cached *sql.Stmt so a
	// canceled/expired child ctx cannot poison e.bound with a permanent stickyErr.
	// Execution still enforces caller ctx cancellation in QueryContext/ExecContext.
	bindCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), txCleanupTimeout)
	defer cancel()
	boundStmt := e.tx.StmtContext(bindCtx, s.stmt)
	if err := bindCtx.Err(); err != nil {
		_ = boundStmt.Close()
		return nil, false, err
	}
	if e.bound == nil {
		e.bound = make(map[*sql.Stmt]*sql.Stmt, 4)
	}
	e.bound[s.stmt] = boundStmt
	return &stdlibStmt{stmt: boundStmt}, false, nil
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
