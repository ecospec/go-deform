package deform

import (
	"context"
	"database/sql"
	"fmt"
	"sync/atomic"

	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/internal/ast"
)

type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close() error
}

type Result interface {
	LastInsertId() (int64, error)
	RowsAffected() (int64, error)
}

type Executor interface {
	ExecContext(ctx context.Context, query string, args ...any) (Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (Rows, error)
}

// PreparedStmt is a database-prepared statement returned by a StmtPreparer.
type PreparedStmt interface {
	ExecContext(ctx context.Context, args ...any) (Result, error)
	QueryContext(ctx context.Context, args ...any) (Rows, error)
	Close() error
}

// StmtPreparer is optionally implemented by executors that support server-side
// prepared statements (including *sql.DB, *sql.Conn, and *sql.Tx via NewClient).
type StmtPreparer interface {
	PrepareContext(ctx context.Context, query string) (PreparedStmt, error)
}

type TxOptions struct {
	Isolation sql.IsolationLevel
	ReadOnly  bool
}

type TxSession interface {
	Executor
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

type TxBeginner interface {
	Executor
	BeginTx(ctx context.Context, opts *TxOptions) (TxSession, error)
}

var clientIDs atomic.Uint64

// txResolver supplies an active context transaction for a root client ID.
type txResolver func(context.Context, uint64) (Executor, bool)

type Client struct {
	rootID         uint64
	exec           Executor
	explicitExec   bool
	explicitTx     *txState // Share the savepoint sequence across clones of an external session.
	dialect        dialect.Dialect
	dialectSig     dialectSignature
	hasDialectSig  bool
	schemaOverride string
	hooks          []Hook
	withCTEs       []WithSource
	txResolver     txResolver
	err            error
}

type ClientOption func(*Client)

func NewClient(db any, d dialect.Dialect, opts ...ClientOption) *Client {
	c := NewBuilder(d, opts...)
	switch db := db.(type) {
	case *sql.DB:
		if db != nil {
			c.exec = &stdlibBeginner{stdlibExecutor: stdlibExecutor{db}, beginner: db}
		}
	case *sql.Conn:
		if db != nil {
			c.exec = &stdlibBeginner{stdlibExecutor: stdlibExecutor{db}, beginner: db}
		}
	case *sql.Tx:
		if db != nil {
			c.exec = &stdlibTx{stdlibExecutor: stdlibExecutor{db}, tx: db}
		}
	case Executor:
		c.exec = db
	case nil:
	default:
		panic(fmt.Sprintf("deform: unsupported executor %T", db))
	}
	if session, ok := c.exec.(TxSession); ok {
		c.explicitExec = true
		c.explicitTx = &txState{session: session}
	}
	return c
}

func NewBuilder(d dialect.Dialect, opts ...ClientOption) *Client {
	c := &Client{
		rootID:        clientIDs.Add(1),
		dialect:       d,
		dialectSig:    signatureForDialect(d),
		hasDialectSig: d != nil,
		txResolver:    resolveCtxTx,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

func (c *Client) WithSchema(ns string) *Client {
	if c == nil {
		return &Client{err: errNilClient}
	}
	return with(c, func(clone *Client) {
		if err := validateOptionalIdent(ns); err != nil {
			if clone.err == nil {
				clone.err = err
			}
			return
		}
		clone.schemaOverride = ns
	})
}

func (c *Client) WithExecutor(exec Executor) *Client {
	if c == nil {
		return &Client{err: errNilClient}
	}
	clone := *c
	clone.rootID = clientIDs.Add(1)
	clone.exec = exec
	clone.explicitTx = nil
	if _, isBeginner := exec.(TxBeginner); isBeginner {
		clone.explicitExec = false
		clone.txResolver = resolveCtxTx
	} else {
		clone.explicitExec = true
		if session, ok := exec.(TxSession); ok {
			clone.explicitTx = &txState{session: session}
		}
	}
	return &clone
}

func WithHooks(hooks ...Hook) ClientOption {
	filtered := make([]Hook, 0, len(hooks))
	for _, h := range hooks {
		if h != nil && !isNilUnknown(h) {
			filtered = append(filtered, h)
		}
	}
	return func(c *Client) { c.hooks = append(ast.CloneSlice(c.hooks), filtered...) }
}

func (c *Client) resolveExecutor(ctx context.Context) (Executor, bool) {
	if !c.explicitExec && c.txResolver != nil {
		if exec, ok := c.txResolver(ctx, c.rootID); ok {
			return exec, true
		}
	}
	_, inTx := c.exec.(TxSession)
	return c.exec, inTx
}

func (c *Client) resolveTxState(ctx context.Context) *txState {
	if c == nil {
		return nil
	}
	if !c.explicitExec && c.txResolver != nil {
		return ctxTxState(ctx, c.rootID)
	}
	return c.explicitTx
}

// With adds CTE definitions without changing the original client.
func (c *Client) With(ctes ...WithSource) *Client {
	if c == nil {
		return &Client{err: errNilClient}
	}
	return with(c, func(clone *Client) { clone.withCTEs = append(ast.CloneSlice(c.withCTEs), ctes...) })
}
