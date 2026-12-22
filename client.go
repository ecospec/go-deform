package deform

import (
	"context"
	"database/sql"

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
// prepared statements (including *sql.DB, *sql.Conn, and *sql.Tx via NewSQLClient/WrapSQL*).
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

type execAccess uint8

const (
	accessRead execAccess = iota
	accessSharedLock
	accessExclusiveLock
	accessWrite
)

type Client struct {
	txKey          *txKey
	exec           Executor
	explicitExec   bool
	explicitTx     *txRoot
	dialect        dialect.Dialect
	dialectSig     dialectSignature
	hasDialectSig  bool
	schemaOverride string
	hooks          []Hook
	withCTEs       []WithSource
	err            error
}

type ClientOption func(*Client)

func normalizeExecutor(exec Executor) Executor {
	if exec == nil || isNilUnknown(exec) {
		return nil
	}
	return exec
}

// NewClient constructs a client backed by a typed Executor (or a builder-only client if exec is nil).
func NewClient(exec Executor, d dialect.Dialect, opts ...ClientOption) *Client {
	c := NewBuilder(d, opts...)
	c.exec = normalizeExecutor(exec)
	if session, ok := c.exec.(TxSession); ok {
		c.explicitExec = true
		c.explicitTx = &txRoot{session: session, dialectName: c.dialectName()}
	}
	return c
}

// NewSQLClient constructs a client backed by a standard library *sql.DB.
func NewSQLClient(db *sql.DB, d dialect.Dialect, opts ...ClientOption) *Client {
	return NewClient(WrapSQLDB(db), d, opts...)
}

func NewBuilder(d dialect.Dialect, opts ...ClientOption) *Client {
	c := &Client{
		txKey:         new(txKey),
		dialect:       d,
		dialectSig:    signatureForDialect(d),
		hasDialectSig: d != nil,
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

func (c *Client) dialectName() string {
	if c == nil || c.dialect == nil {
		return ""
	}
	return c.dialect.Name()
}

func (c *Client) WithExecutor(exec Executor) *Client {
	if c == nil {
		return &Client{err: errNilClient}
	}
	exec = normalizeExecutor(exec)
	clone := *c
	clone.txKey = new(txKey)
	clone.exec = exec
	clone.explicitTx = nil
	if _, isBeginner := exec.(TxBeginner); isBeginner {
		clone.explicitExec = false
	} else {
		clone.explicitExec = true
		if session, ok := exec.(TxSession); ok {
			clone.explicitTx = &txRoot{session: session, dialectName: clone.dialectName()}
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

func (c *Client) resolveTxRoot(ctx context.Context) *txRoot {
	if c == nil {
		return nil
	}
	if c.explicitExec {
		return c.explicitTx
	}
	if ctx == nil || c.txKey == nil {
		return nil
	}
	binding, ok := ctx.Value(c.txKey).(txBinding)
	if !ok || binding.root == nil {
		return nil
	}
	if currentDetachEpoch(ctx) != binding.epoch {
		return nil
	}
	return binding.root
}

func (c *Client) resolveExec(ctx context.Context, access execAccess) (Executor, *txRoot, bool, error) {
	if c == nil {
		return nil, nil, false, ErrNoExecutor
	}
	if c.err != nil {
		return nil, nil, false, c.err
	}
	if root := c.resolveTxRoot(ctx); root != nil {
		if root.isClosed() {
			return nil, nil, false, ErrTxClosed
		}
		if root.poisoned.Load() {
			return nil, nil, false, ErrTxAborted
		}
		// PostgreSQL rejects FOR SHARE / FOR KEY SHARE in READ ONLY transactions
		// (SQLSTATE 25006) because row locks write tuple-header lock bits.
		if root.readOnly && (access == accessWrite || access == accessExclusiveLock ||
			(access == accessSharedLock && c.dialect != nil && c.dialect.Name() == "postgresql")) {
			return nil, nil, false, ErrReadOnlyTx
		}
		return root.session, root, true, nil
	}
	if c.exec == nil {
		return nil, nil, false, ErrNoExecutor
	}
	if access == accessSharedLock || access == accessExclusiveLock {
		return nil, nil, false, ErrNoActiveTx
	}
	return c.exec, nil, false, nil
}

// With adds CTE definitions without changing the original client.
func (c *Client) With(ctes ...WithSource) *Client {
	if c == nil {
		return &Client{err: errNilClient}
	}
	return with(c, func(clone *Client) { clone.withCTEs = append(ast.CloneSlice(c.withCTEs), ctes...) })
}
