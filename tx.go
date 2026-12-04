package deform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"sync/atomic"

	"github.com/ecospec/go-deform/internal/ast"
)

// Propagation controls how WithinTx joins an existing transaction.
type Propagation uint8

const (
	PropagationRequired Propagation = iota
	PropagationNested
	PropagationRequiresNew
)

type txConfig struct {
	TxOptions
	propagation Propagation
}

type TxOption func(*txConfig)

func WithPropagation(p Propagation) TxOption {
	return func(cfg *txConfig) { cfg.propagation = p }
}

func WithIsolation(level sql.IsolationLevel) TxOption {
	return func(cfg *txConfig) { cfg.Isolation = level }
}

func WithReadOnly() TxOption {
	return func(cfg *txConfig) { cfg.ReadOnly = true }
}

func configureTx(opts []TxOption) txConfig {
	var cfg txConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	return cfg
}

type txContextKey struct{}

type txState struct {
	session TxSession
	spSeq   atomic.Uint64
}

func withCtxTx(ctx context.Context, rootID uint64, state *txState) context.Context {
	states, _ := ctx.Value(txContextKey{}).(map[uint64]*txState)
	states = maps.Clone(states)
	if states == nil {
		states = make(map[uint64]*txState)
	}
	states[rootID] = state
	return context.WithValue(ctx, txContextKey{}, states)
}

func ctxTxState(ctx context.Context, rootID uint64) *txState {
	states, _ := ctx.Value(txContextKey{}).(map[uint64]*txState)
	return states[rootID]
}

func resolveCtxTx(ctx context.Context, rootID uint64) (Executor, bool) {
	if state := ctxTxState(ctx, rootID); state != nil {
		return state.session, true
	}
	return nil, false
}

// WithinTx propagates a transaction through the callback's context. Options only
// configure a new transaction; a joined transaction keeps its existing settings.
func (c *Client) WithinTx(ctx context.Context, fn func(txCtx context.Context) error, opts ...TxOption) (err error) {
	if fn == nil {
		return errors.New("deform: nil transaction callback")
	}
	if c.exec == nil {
		return ErrNoExecutor
	}
	cfg := configureTx(opts)
	if cfg.propagation > PropagationRequiresNew {
		return fmt.Errorf("deform: invalid transaction propagation %d", cfg.propagation)
	}
	state := ctxTxState(ctx, c.rootID)
	if c.explicitExec {
		state = c.explicitTx
	}
	if state != nil {
		switch cfg.propagation {
		case PropagationRequired:
			return fn(ctx)
		case PropagationNested:
			return c.withinSavepoint(ctx, state, fn)
		}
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
	txCtx = withCtxTx(txCtx, c.rootID, &txState{session: session})
	defer func() {
		if r := recover(); r != nil {
			panicErr := fmt.Errorf("deform: panic in transaction: %v", r)
			after(HookResult{Err: errors.Join(panicErr, session.Rollback(context.WithoutCancel(txCtx)))})
			panic(r)
		}
		after(HookResult{Err: err})
	}()
	if err = fn(txCtx); err != nil {
		return errors.Join(err, session.Rollback(context.WithoutCancel(txCtx)))
	}
	return session.Commit(txCtx)
}

func (c *Client) withinSavepoint(ctx context.Context, state *txState, fn func(context.Context) error) (err error) {
	if c.dialect == nil {
		return errors.New("deform: no dialect configured for savepoint")
	}
	name := "sp_" + strconv.FormatUint(state.spSeq.Add(1), 10)
	quoted, _, err := ast.Compile(c.dialect, ast.NodeFunc(func(w *ast.Writer) error {
		c.dialect.WriteIdent(w, name)
		return nil
	}))
	if err != nil {
		return err
	}
	query := "SAVEPOINT " + quoted
	spCtx, after := runTxHooks(ctx, c, OpSavepoint, query)
	spCtx = withCtxTx(spCtx, c.rootID, state)
	if _, err = state.session.ExecContext(spCtx, query); err != nil {
		after(HookResult{Err: err})
		return err
	}
	defer func() {
		if r := recover(); r != nil {
			panicErr := fmt.Errorf("deform: panic in transaction: %v", r)
			_, rollbackErr := state.session.ExecContext(context.WithoutCancel(spCtx), "ROLLBACK TO SAVEPOINT "+quoted)
			after(HookResult{Err: errors.Join(panicErr, rollbackErr)})
			panic(r)
		}
		after(HookResult{Err: err})
	}()
	if err = fn(spCtx); err != nil {
		_, rollbackErr := state.session.ExecContext(context.WithoutCancel(spCtx), "ROLLBACK TO SAVEPOINT "+quoted)
		return errors.Join(err, rollbackErr)
	}
	_, err = state.session.ExecContext(spCtx, "RELEASE SAVEPOINT "+quoted)
	return err
}

// BeginTx starts a manually managed transaction. The caller must commit or roll
// back the session and use the returned context for repository queries.
func (c *Client) BeginTx(ctx context.Context, opts ...TxOption) (TxSession, context.Context, error) {
	if c.exec == nil {
		return nil, ctx, ErrNoExecutor
	}
	beginner, ok := c.exec.(TxBeginner)
	if !ok {
		return nil, ctx, errors.New("deform: executor does not implement TxBeginner")
	}
	cfg := configureTx(opts)
	txCtx, afterBegin := runTxHooks(ctx, c, OpTxBegin, "")
	session, err := beginner.BeginTx(txCtx, &cfg.TxOptions)
	afterBegin(HookResult{Err: err})
	if err != nil {
		return nil, ctx, err
	}
	wrapped := &hookedTxSession{session: session, client: c}
	return wrapped, withCtxTx(txCtx, c.rootID, &txState{session: wrapped}), nil
}

type hookedTxSession struct {
	session TxSession
	client  *Client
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
	hCtx, after := runTxHooks(ctx, s.client, OpTxCommit, "")
	err := s.session.Commit(hCtx)
	after(HookResult{Err: err})
	return err
}
func (s *hookedTxSession) Rollback(ctx context.Context) error {
	hCtx, after := runTxHooks(ctx, s.client, OpTxRollback, "")
	err := s.session.Rollback(hCtx)
	after(HookResult{Err: err})
	return err
}

// InTx reports whether queries on this client use a transaction in ctx.
func (c *Client) InTx(ctx context.Context) bool {
	_, inTx := c.resolveExecutor(ctx)
	return inTx
}

func (c *Client) txHookInfo(op OperationKind, sql string) *HookInfo {
	info := &HookInfo{Operation: op, Schema: c.schemaOverride, SQL: sql, InTx: true}
	if c.dialect != nil {
		info.Dialect = c.dialect.Name()
	}
	return info
}
