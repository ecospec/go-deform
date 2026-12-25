package deform

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"reflect"
	"runtime"
	"sync"
	"weak"

	"github.com/ecospec/go-deform/internal/ir"
)

// Executor is the smallest interface a driver adapter implements.
type Executor interface {
	ExecContext(ctx context.Context, query string, args ...any) (Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (Rows, error)
}

// Result is the outcome of a statement without rows.
type Result interface {
	LastInsertId() (int64, error)
	RowsAffected() (int64, error)
}

// Rows is a cursor over result rows. A driver that sends rows early can report a failure of the statement only when the
// result is closed: deform looks at the error of Close and at Err after it, and both count for the state of the
// transaction.
type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close() error
}

// ConnAcquirer is implemented by executors that can hand out one connection: a pool takes one out, a pinned
// connection hands out itself. deform needs it when it sends BEGIN as text; without it such an option fails with
// ErrUnsupportedByDriver and nothing is sent. release gives the connection back, or closes it when discard is true.
type ConnAcquirer interface {
	AcquireConn(ctx context.Context) (conn TxBeginner, release func(discard bool) error, err error)
}

// PlaceReporter is implemented by executors that are one connection. An executor without it counts as a
// pool, or as a transaction when it is a TxSession.
type PlaceReporter interface{ Place() Place }

// ColumnNamer is implemented by Rows that know their column names; db.Raw needs it.
type ColumnNamer interface{ Columns() ([]string, error) }

// ResultSetter is implemented by Rows that can move to the next result set; db.AllSets needs it.
type ResultSetter interface{ NextResultSet() bool }

// TxBeginner is implemented by executors that can begin a transaction.
type TxBeginner interface {
	Executor
	BeginTx(ctx context.Context, opts *TxOptions) (TxSession, error)
}

// TxSession is an open transaction.
type TxSession interface {
	Executor
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// StmtPreparer is implemented by executors that can prepare statements on the server.
type StmtPreparer interface {
	PrepareContext(ctx context.Context, query string) (PreparedStmt, error)
}

// PreparedStmt is a statement prepared on the server.
type PreparedStmt interface {
	ExecContext(ctx context.Context, args ...any) (Result, error)
	QueryContext(ctx context.Context, args ...any) (Rows, error)
	Close() error
}

// BulkLoader is implemented by executors that can send a data stream after COPY ... FROM STDIN; only pg.CopyFrom
// needs it. deform encodes the rows in the text format of COPY: tab between values, one row per line, \N for
// NULL, backslash escapes. The result is the number of rows the server took. The transaction sessions of such an
// executor implement it as well.
type BulkLoader interface {
	LoadData(ctx context.Context, stmt string, data io.Reader) (int64, error)
}

type sqlHandle interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
}

type stdPreparedStmt struct{ stmt *sql.Stmt }

func (s stdPreparedStmt) ExecContext(ctx context.Context, args ...any) (Result, error) {
	return s.stmt.ExecContext(ctx, args...)
}

func (s stdPreparedStmt) QueryContext(ctx context.Context, args ...any) (Rows, error) {
	rows, err := s.stmt.QueryContext(ctx, args...)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (s stdPreparedStmt) Close() error { return s.stmt.Close() }

type stdExec struct{ h sqlHandle }

func (e stdExec) PrepareContext(ctx context.Context, query string) (PreparedStmt, error) {
	stmt, err := e.h.PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	return stdPreparedStmt{stmt: stmt}, nil
}

func (e stdExec) ExecContext(ctx context.Context, query string, args ...any) (Result, error) {
	return e.h.ExecContext(ctx, query, args...)
}

func (e stdExec) QueryContext(ctx context.Context, query string, args ...any) (Rows, error) {
	rows, err := e.h.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

type stdBeginner struct {
	stdExec
	begin func(context.Context, *sql.TxOptions) (*sql.Tx, error)
}

func (p stdBeginner) BeginTx(ctx context.Context, opts *TxOptions) (TxSession, error) {
	tx, err := p.begin(ctx, &sql.TxOptions{Isolation: opts.Isolation, ReadOnly: opts.ReadOnly})
	if err != nil {
		return nil, err
	}
	return WrapSQLTx(tx), nil
}

type stdTx struct {
	stdExec
	tx     *sql.Tx
	shared *ir.TxShared
}

// txShares maps a weak.Pointer[sql.Tx] to its *ir.TxShared. Without it a second WrapSQLTx of one transaction would not
// know that the server has ended it, and MySQL and SQLite would commit the next write on its own. The entry goes away
// with the *sql.Tx.
var txShares sync.Map
var extTxOrigins sync.Map // uintptr -> weak.Pointer[ir.Session]

func underlyingTxPtr(tx TxSession) uintptr {
	if tx == nil {
		return 0
	}
	rv := reflect.ValueOf(tx)
	if rv.Kind() == reflect.Interface && !rv.IsNil() {
		rv = rv.Elem()
	}
	var st reflect.Value
	if rv.Kind() == reflect.Pointer && !rv.IsNil() {
		if rv.Elem().Kind() != reflect.Struct {
			return rv.Pointer()
		}
		st = rv.Elem()
	} else if rv.Kind() == reflect.Struct {
		st = rv
	}
	if st.IsValid() && st.NumField() >= 1 {
		f := st.Field(0)
		if f.Kind() == reflect.Interface && !f.IsNil() {
			f = f.Elem()
		}
		if f.Kind() == reflect.Pointer && !f.IsNil() {
			return f.Pointer()
		}
	}
	if rv.Kind() == reflect.Pointer && !rv.IsNil() {
		return rv.Pointer()
	}
	return 0
}

func registerTxOrigin(tx TxSession, s *ir.Session) {
	if _, ok := tx.(*stdTx); ok || s == nil {
		return
	}
	ptr := underlyingTxPtr(tx)
	if ptr == 0 {
		return
	}
	extTxOrigins.Store(ptr, weak.Make(s))
	runtime.AddCleanup(s, func(k uintptr) { extTxOrigins.Delete(k) }, ptr)
}

func unregisterTxOrigin(tx TxSession) {
	if ptr := underlyingTxPtr(tx); ptr != 0 {
		extTxOrigins.Delete(ptr)
	}
}

func lookupTxOrigin(tx TxSession) *ir.Session {
	if st, ok := tx.(*stdTx); ok {
		return st.shared.Origin()
	}
	ptr := underlyingTxPtr(tx)
	if ptr == 0 {
		return nil
	}
	if wp, ok := extTxOrigins.Load(ptr); ok {
		if s := wp.(weak.Pointer[ir.Session]).Value(); s != nil && s.State != ir.TxClosed {
			return s
		}
		extTxOrigins.Delete(ptr)
	}
	return nil
}

func sharedOf(tx *sql.Tx) *ir.TxShared {
	if tx == nil {
		return new(ir.TxShared)
	}
	key := weak.Make(tx)
	if shared, ok := txShares.Load(key); ok {
		return shared.(*ir.TxShared)
	}
	shared, found := txShares.LoadOrStore(key, new(ir.TxShared))
	if !found {
		runtime.AddCleanup(tx, func(key weak.Pointer[sql.Tx]) { txShares.Delete(key) }, key)
	}
	return shared.(*ir.TxShared)
}

func (t *stdTx) Commit(context.Context) error   { return t.tx.Commit() }
func (t *stdTx) Rollback(context.Context) error { return t.tx.Rollback() }

type stdPool struct {
	stdBeginner
	db *sql.DB
}

func (p stdPool) AcquireConn(ctx context.Context) (TxBeginner, func(discard bool) error, error) {
	conn, err := p.db.Conn(ctx)
	if err != nil {
		return nil, nil, err
	}
	release := func(discard bool) error {
		if discard {
			return discardConn(conn)
		}
		return conn.Close()
	}
	return WrapSQLConn(conn), release, nil
}

type stdConn struct {
	stdBeginner
	conn *sql.Conn
}

func (stdConn) Place() Place { return InConn }

// AcquireConn hands out the connection itself. Releasing it leaves it with the caller, unless discard is true.
func (c stdConn) AcquireConn(context.Context) (TxBeginner, func(discard bool) error, error) {
	return c, func(discard bool) error {
		if discard {
			return discardConn(c.conn)
		}
		return nil
	}, nil
}

// discardConn makes database/sql close a connection: one that reports driver.ErrBadConn is not kept.
func discardConn(conn *sql.Conn) error {
	if err := conn.Raw(func(any) error { return driver.ErrBadConn }); !errors.Is(err, driver.ErrBadConn) {
		return err
	}
	return nil
}

// WrapSQLDB adapts a *sql.DB. A nil db returns nil.
func WrapSQLDB(db *sql.DB) TxBeginner {
	if db == nil {
		return nil
	}
	return stdPool{stdBeginner{stdExec{db}, db.BeginTx}, db}
}

// WrapSQLConn adapts a *sql.Conn: every statement runs on that one connection. A nil conn returns nil.
func WrapSQLConn(conn *sql.Conn) TxBeginner {
	if conn == nil {
		return nil
	}
	return stdConn{stdBeginner{stdExec{conn}, conn.BeginTx}, conn}
}

// WrapSQLTx adapts a *sql.Tx begun elsewhere. It can be wrapped more than once: when a client of one wrapper finds the
// transaction lost, the clients of all of them report ErrTxLost. A nil tx returns nil.
func WrapSQLTx(tx *sql.Tx) TxSession {
	if tx == nil {
		return nil
	}
	return &stdTx{stdExec{tx}, tx, sharedOf(tx)}
}
