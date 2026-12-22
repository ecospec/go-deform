package deform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ecospec/go-deform/internal/ast"
)

const txCleanupTimeout = 5 * time.Second

type txConfig struct {
	TxOptions
}

type TxOption func(*txConfig)

func WithIsolation(level sql.IsolationLevel) TxOption {
	return func(cfg *txConfig) { cfg.Isolation = level }
}

func WithReadOnly() TxOption {
	return func(cfg *txConfig) { cfg.ReadOnly = true }
}

func configureTx(opts []TxOption) txConfig {
	var cfg txConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}

type txKey struct{ _ uint8 }
type detachEpochKey struct{}

var txEpochSeq atomic.Uint64

type txRoot struct {
	session      TxSession
	dialectName  string
	readOnly     bool
	rootDone     <-chan struct{}
	spSeq        atomic.Uint64
	spDepth      atomic.Int32
	inUse        atomic.Bool
	poisoned     atomic.Bool
	rollbackOnly atomic.Bool
	closed       atomic.Bool
}

type sqlStater interface {
	SQLState() string
}

// observeExecErr inspects a database execution error and marks the transaction
// poisoned when the database has aborted the transaction block (e.g. PostgreSQL
// 40P01 deadlock, 40001 serialization failure, 25P02 aborted tx, or any non-warning
// PostgreSQL server error / child cancellation outside a SAVEPOINT).
// Errors inside an active SAVEPOINT (spDepth > 0) other than whole-tx aborts
// (25P02/40P01/40001) leave the outer transaction recoverable via ROLLBACK TO SAVEPOINT.
func (r *txRoot) observeExecErr(ctx context.Context, err error, preCanceled bool) {
	if r == nil || err == nil {
		return
	}
	if isDone(r.rootDone) {
		r.poisoned.Store(true)
		return
	}
	var se sqlStater
	if errors.As(err, &se) {
		code := se.SQLState()
		switch code {
		case "25P02", "40P01", "40001":
			r.poisoned.Store(true)
			return
		}
		if r.dialectName == "postgresql" && r.spDepth.Load() == 0 && len(code) == 5 &&
			code != "00000" && !strings.HasPrefix(code, "01") && !strings.HasPrefix(code, "02") {
			r.poisoned.Store(true)
			return
		}
	}
	if !preCanceled && r.dialectName == "postgresql" && r.spDepth.Load() == 0 && ctx != nil && ctx.Err() != nil {
		r.poisoned.Store(true)
	}
}

func withTxAcquire(root *txRoot, fn func() error) (bool, error) {
	if acqErr := root.acquire(); acqErr != nil {
		return false, acqErr
	}
	defer root.release()
	return true, fn()
}

func execSavepointSQL(ctx context.Context, root *txRoot, sql string) error {
	if acqErr := root.acquire(); acqErr != nil {
		return acqErr
	}
	defer root.release()
	_, err := root.session.ExecContext(ctx, sql)
	return err
}

type txBinding struct {
	root  *txRoot
	epoch uint64
}

func (r *txRoot) isClosed() bool {
	if r == nil {
		return true
	}
	if r.closed.Load() {
		return true
	}
	if fin, ok := r.session.(interface{ TxFinished() bool }); ok && fin.TxFinished() {
		r.closed.Store(true)
		return true
	}
	return false
}

func (r *txRoot) acquire() error {
	if r == nil {
		return nil
	}
	if !r.inUse.CompareAndSwap(false, true) {
		return ErrConcurrentTxAccess
	}
	return nil
}

func (r *txRoot) release() {
	if r == nil {
		return
	}
	r.inUse.Store(false)
}

func isDone(ch <-chan struct{}) bool {
	if ch == nil {
		return false
	}
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func currentDetachEpoch(ctx context.Context) uint64 {
	if ctx == nil {
		return 0
	}
	ep, _ := ctx.Value(detachEpochKey{}).(uint64)
	return ep
}

// DetachTx returns a derived context that hides any enclosing client transactions,
// allowing independent pooled queries or a separate top-level WithinTx.
func DetachTx(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, detachEpochKey{}, txEpochSeq.Add(1))
}

func withCtxTx(ctx context.Context, key *txKey, root *txRoot) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, key, txBinding{
		root:  root,
		epoch: currentDetachEpoch(ctx),
	})
}

func normalizeTxEndErr(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctx != nil && ctx.Err() != nil && errors.Is(err, sql.ErrTxDone) {
		return ctx.Err()
	}
	return err
}

func (c *Client) requireActiveTx(ctx context.Context) (*txRoot, error) {
	if ctx == nil {
		return nil, errNilContext
	}
	if c == nil {
		return nil, ErrNoExecutor
	}
	if c.err != nil {
		return nil, c.err
	}
	root := c.resolveTxRoot(ctx)
	if root == nil {
		return nil, ErrNoActiveTx
	}
	if root.isClosed() {
		return nil, ErrTxClosed
	}
	if root.poisoned.Load() {
		return nil, ErrTxAborted
	}
	return root, nil
}

// RequireTx verifies that ctx carries an active, open, un-aborted transaction for this client.
func (c *Client) RequireTx(ctx context.Context) error {
	_, err := c.requireActiveTx(ctx)
	return err
}

// WithinTx runs fn inside a transaction propagated through txCtx.
// Nested calls join the active transaction (rejecting isolation/read-only overrides
// with ErrNestedTxOptions) and mark the transaction rollback-only on error.
// Use Savepoint for partial rollback or DetachTx for an independent transaction.
func (c *Client) WithinTx(ctx context.Context, fn func(txCtx context.Context) error, opts ...TxOption) (err error) {
	if ctx == nil {
		return errNilContext
	}
	if fn == nil {
		return errors.New("deform: nil transaction callback")
	}
	if c == nil {
		return ErrNoExecutor
	}
	if c.err != nil {
		return c.err
	}
	cfg := configureTx(opts)
	if root := c.resolveTxRoot(ctx); root != nil {
		if root.isClosed() {
			return ErrTxClosed
		}
		if root.poisoned.Load() {
			return ErrTxAborted
		}
		if cfg.Isolation != sql.LevelDefault || cfg.ReadOnly {
			return ErrNestedTxOptions
		}
		defer func() {
			if r := recover(); r != nil {
				root.rollbackOnly.Store(true)
				panic(r)
			}
		}()
		if err = fn(ctx); err != nil {
			root.rollbackOnly.Store(true)
			return err
		}
		return nil
	}
	if c.exec == nil {
		return ErrNoExecutor
	}
	beginner, ok := c.exec.(TxBeginner)
	if !ok {
		return errors.New("deform: executor does not implement TxBeginner")
	}
	txCtx, after := runTxHooks(ctx, c, OpTxBegin, "")
	session, err := beginner.BeginTx(txCtx, &cfg.TxOptions)
	if err != nil {
		after(HookResult{Err: err})
		return err
	}
	root := &txRoot{
		session:     session,
		dialectName: c.dialectName(),
		readOnly:    cfg.ReadOnly,
		rootDone:    ctx.Done(),
	}
	txCtx = withCtxTx(txCtx, c.txKey, root)

	rollbackBounded := func() error {
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(txCtx), txCleanupTimeout)
		defer cancel()
		rbErr := session.Rollback(cleanCtx)
		if isDone(root.rootDone) && errors.Is(rbErr, sql.ErrTxDone) {
			return nil
		}
		return normalizeTxEndErr(ctx, rbErr)
	}

	defer func() {
		if r := recover(); r != nil {
			root.closed.Store(true)
			panicErr := fmt.Errorf("deform: panic in transaction: %v", r)
			acquired, rbErr := withTxAcquire(root, func() error {
				if !isDone(root.rootDone) {
					return rollbackBounded()
				}
				_ = rollbackBounded()
				return nil
			})
			if !acquired {
				root.poisoned.Store(true)
			}
			after(HookResult{Err: errors.Join(panicErr, rbErr)})
			panic(r)
		}
		root.closed.Store(true)
		after(HookResult{Err: err})
	}()

	err = fn(txCtx)
	if err != nil {
		root.closed.Store(true)
		acquired, rbErr := withTxAcquire(root, rollbackBounded)
		if !acquired {
			root.poisoned.Store(true)
		}
		err = errors.Join(err, rbErr)
		return err
	}

	if root.poisoned.Load() {
		root.closed.Store(true)
		_, _ = withTxAcquire(root, rollbackBounded)
		err = ErrTxAborted
		return err
	}
	if root.rollbackOnly.Load() {
		root.closed.Store(true)
		_, _ = withTxAcquire(root, rollbackBounded)
		err = ErrTxRollbackOnly
		return err
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		root.closed.Store(true)
		_, _ = withTxAcquire(root, rollbackBounded)
		err = ctxErr
		return err
	}

	acquired, commitErr := withTxAcquire(root, func() error {
		root.closed.Store(true)
		return session.Commit(txCtx)
	})
	if !acquired {
		root.closed.Store(true)
		root.poisoned.Store(true)
		err = commitErr
		return err
	}
	err = normalizeTxEndErr(txCtx, commitErr)
	return err
}

// Savepoint runs fn inside an explicit SQL SAVEPOINT on the active transaction in ctx.
// On error, panic, or sub-context cancellation, both ROLLBACK TO SAVEPOINT and
// RELEASE SAVEPOINT are executed so savepoint slots never leak.
func (c *Client) Savepoint(ctx context.Context, fn func(spCtx context.Context) error) (err error) {
	if ctx == nil {
		return errNilContext
	}
	if fn == nil {
		return errors.New("deform: nil savepoint callback")
	}
	root, err := c.requireActiveTx(ctx)
	if err != nil {
		return err
	}
	if c.dialect == nil {
		return errors.New("deform: no dialect configured for savepoint")
	}
	if isDone(root.rootDone) {
		root.poisoned.Store(true)
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		return ErrTxAborted
	}
	if cerr := ctx.Err(); cerr != nil {
		return cerr
	}
	name := "sp_" + strconv.FormatUint(root.spSeq.Add(1), 10)
	quoted, _, err := ast.Compile(c.dialect, ast.NodeFunc(func(w *ast.Writer) error {
		c.dialect.WriteIdent(w, name)
		return nil
	}))
	if err != nil {
		return err
	}
	query := "SAVEPOINT " + quoted
	spCtx, after := runTxHooks(ctx, c, OpSavepoint, query)
	if err = execSavepointSQL(spCtx, root, query); err != nil {
		if !errors.Is(err, ErrConcurrentTxAccess) {
			root.poisoned.Store(true)
		}
		after(HookResult{Err: err})
		return err
	}
	root.spDepth.Add(1)
	defer root.spDepth.Add(-1)

	rollbackAndRelease := func() error {
		if isDone(root.rootDone) {
			root.poisoned.Store(true)
			return nil
		}
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(spCtx), txCleanupTimeout)
		defer cancel()
		if acqErr := root.acquire(); acqErr != nil {
			root.poisoned.Store(true)
			return acqErr
		}
		defer root.release()
		if _, rbErr := root.session.ExecContext(cleanCtx, "ROLLBACK TO SAVEPOINT "+quoted); rbErr != nil {
			root.poisoned.Store(true)
			return rbErr
		}
		if _, relErr := root.session.ExecContext(cleanCtx, "RELEASE SAVEPOINT "+quoted); relErr != nil {
			root.poisoned.Store(true)
			return relErr
		}
		return nil
	}

	prevRollbackOnly := root.rollbackOnly.Load()

	defer func() {
		if r := recover(); r != nil {
			panicErr := fmt.Errorf("deform: panic in transaction: %v", r)
			cleanErr := rollbackAndRelease()
			if cleanErr == nil && !root.poisoned.Load() {
				root.rollbackOnly.Store(prevRollbackOnly)
			}
			after(HookResult{Err: errors.Join(panicErr, cleanErr)})
			panic(r)
		}
		after(HookResult{Err: err})
	}()

	err = fn(spCtx)
	if err != nil {
		cleanErr := rollbackAndRelease()
		if cleanErr == nil && !root.poisoned.Load() {
			root.rollbackOnly.Store(prevRollbackOnly)
		}
		err = errors.Join(err, cleanErr)
		return err
	}
	if spErr := spCtx.Err(); spErr != nil {
		cleanErr := rollbackAndRelease()
		if cleanErr == nil && !root.poisoned.Load() {
			root.rollbackOnly.Store(prevRollbackOnly)
		}
		err = errors.Join(spErr, cleanErr)
		return err
	}
	if isDone(root.rootDone) {
		root.poisoned.Store(true)
		if cerr := ctx.Err(); cerr != nil {
			err = cerr
		} else {
			err = ErrTxAborted
		}
		return err
	}
	if !prevRollbackOnly && root.rollbackOnly.Load() {
		cleanErr := rollbackAndRelease()
		if cleanErr == nil && !root.poisoned.Load() {
			root.rollbackOnly.Store(false)
		}
		err = errors.Join(ErrTxRollbackOnly, cleanErr)
		return err
	}
	cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(spCtx), txCleanupTimeout)
	defer cancel()
	if relErr := execSavepointSQL(cleanCtx, root, "RELEASE SAVEPOINT "+quoted); relErr != nil {
		root.poisoned.Store(true)
		err = relErr
		return err
	}
	return nil
}

// BeginTx starts a manually managed transaction. The caller must commit or roll
// back the session and use the returned context for repository queries.
// Unlike WithinTx (which wraps the entire closure in a single OpTxBegin hook),
// BeginTx emits discrete OpTxBegin, OpTxCommit, and OpTxRollback hook events.
func (c *Client) BeginTx(ctx context.Context, opts ...TxOption) (TxSession, context.Context, error) {
	if ctx == nil {
		return nil, ctx, errNilContext
	}
	if c == nil {
		return nil, ctx, ErrNoExecutor
	}
	if c.err != nil {
		return nil, ctx, c.err
	}
	if c.exec == nil {
		return nil, ctx, ErrNoExecutor
	}
	beginner, ok := c.exec.(TxBeginner)
	if !ok {
		return nil, ctx, errors.New("deform: executor does not implement TxBeginner")
	}
	cfg := configureTx(opts)
	beginCtx, afterBegin := runTxHooks(ctx, c, OpTxBegin, "")
	session, err := beginner.BeginTx(beginCtx, &cfg.TxOptions)
	afterBegin(HookResult{Err: err})
	if err != nil {
		return nil, ctx, err
	}
	root := &txRoot{
		dialectName: c.dialectName(),
		readOnly:    cfg.ReadOnly,
		rootDone:    ctx.Done(),
	}
	wrapped := &hookedTxSession{session: session, client: c, root: root}
	root.session = wrapped
	// Bind to original ctx (not beginCtx whose span already ended).
	return wrapped, withCtxTx(ctx, c.txKey, root), nil
}

type hookedTxSession struct {
	session TxSession
	client  *Client
	root    *txRoot
}

func (s *hookedTxSession) ExecContext(ctx context.Context, query string, args ...any) (Result, error) {
	return s.session.ExecContext(ctx, query, args...)
}
func (s *hookedTxSession) QueryContext(ctx context.Context, query string, args ...any) (Rows, error) {
	return s.session.QueryContext(ctx, query, args...)
}
func (s *hookedTxSession) PrepareContext(ctx context.Context, query string) (PreparedStmt, error) {
	preparer, ok := s.session.(StmtPreparer)
	if !ok {
		return nil, errors.New("deform: executor does not implement StmtPreparer")
	}
	return preparer.PrepareContext(ctx, query)
}
func (s *hookedTxSession) bindStmt(ctx context.Context, stmt PreparedStmt) (PreparedStmt, bool, error) {
	if binder, ok := s.session.(txStmtBinder); ok {
		return binder.bindStmt(ctx, stmt)
	}
	return nil, false, nil
}
func (s *hookedTxSession) Commit(ctx context.Context) error {
	if ctx == nil {
		return errNilContext
	}
	if s.root != nil {
		if err := s.root.acquire(); err != nil {
			return err
		}
		defer s.root.release()
		if s.root.closed.Swap(true) {
			return ErrTxClosed
		}
		if s.root.poisoned.Load() {
			cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), txCleanupTimeout)
			defer cancel()
			_ = s.session.Rollback(cleanCtx)
			return ErrTxAborted
		}
		if s.root.rollbackOnly.Load() {
			cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), txCleanupTimeout)
			defer cancel()
			_ = s.session.Rollback(cleanCtx)
			return ErrTxRollbackOnly
		}
	}
	hCtx, after := runTxHooks(ctx, s.client, OpTxCommit, "")
	err := normalizeTxEndErr(ctx, s.session.Commit(hCtx))
	after(HookResult{Err: err})
	return err
}
func (s *hookedTxSession) Rollback(ctx context.Context) error {
	if ctx == nil {
		return errNilContext
	}
	if s.root != nil {
		if err := s.root.acquire(); err != nil {
			return err
		}
		defer s.root.release()
		if s.root.closed.Swap(true) {
			return ErrTxClosed
		}
	}
	hCtx, after := runTxHooks(ctx, s.client, OpTxRollback, "")
	err := normalizeTxEndErr(ctx, s.session.Rollback(hCtx))
	after(HookResult{Err: err})
	return err
}

// TxFinished reports whether Commit or Rollback has been called on this session.
func (s *hookedTxSession) TxFinished() bool {
	if s == nil {
		return true
	}
	if s.root != nil && s.root.closed.Load() {
		return true
	}
	fin, ok := s.session.(interface{ TxFinished() bool })
	return ok && fin.TxFinished()
}

// InTx reports whether queries on this client use an active, open transaction in ctx.
func (c *Client) InTx(ctx context.Context) bool {
	if c == nil {
		return false
	}
	root := c.resolveTxRoot(ctx)
	return root != nil && !root.isClosed()
}

func (c *Client) txHookInfo(op OperationKind, sql string) *HookInfo {
	info := &HookInfo{Operation: op, Schema: c.schemaOverride, SQL: sql, InTx: true}
	if c.dialect != nil {
		info.Dialect = c.dialect.Name()
	}
	return info
}
