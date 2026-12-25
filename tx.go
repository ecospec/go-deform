package deform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ecospec/go-deform/internal/driverr"
	"github.com/ecospec/go-deform/internal/ir"
)

type sessionKey struct{}

// mysqlRollbackOnTimeoutCache stores the one-time SELECT @@innodb_rollback_on_timeout result per client family.
var mysqlRollbackOnTimeoutCache sync.Map // *clientID -> bool

// sessionFrom finds the transaction that began last in ctx, of any client.
func sessionFrom(ctx context.Context) *ir.Session {
	s, _ := ctx.Value(sessionKey{}).(*ir.Session)
	return s
}

// session finds the transaction of this client: the shared BeginTx session if WrapSQLTx wrapped it,
// an adopted external transaction, or the one in ctx.
func (c *Client) session(ctx context.Context) *ir.Session {
	if c.sharedSession != nil {
		return c.sharedSession
	}
	if c.adopted != nil {
		return c.adopted
	}
	s := sessionFrom(ctx)
	for s != nil && s.Client != any(c.id) {
		s = s.Outer
	}
	return s
}

// strayTx is the check before a statement or WithinTx runs without a transaction of its own client: within the same
// family (derived from a bound client via WithExecutor), using another client under a transaction ctx returns
// ErrWrongPlace unless DetachTx(ctx) is called. Clients created from a NewBuilder template via WithExecutor each get
// their own family and do not trigger strayTx against each other.
func (c *Client) strayTx(ctx context.Context) error {
	if c.session(ctx) != nil || c.family == nil {
		return nil
	}
	for s := sessionFrom(ctx); s != nil; s = s.Outer {
		if s.Family == any(c.family) {
			return errStrayTx
		}
	}
	return nil
}

// textTxSession wraps a pinned connection where BEGIN/START TRANSACTION was sent as raw SQL text.
type textTxSession struct {
	conn    TxBeginner
	release func(discard bool) error
	once    sync.Once
}

func (t *textTxSession) ExecContext(ctx context.Context, query string, args ...any) (Result, error) {
	return t.conn.ExecContext(ctx, query, args...)
}

func (t *textTxSession) QueryContext(ctx context.Context, query string, args ...any) (Rows, error) {
	return t.conn.QueryContext(ctx, query, args...)
}

func (t *textTxSession) Commit(ctx context.Context) error {
	_, err := t.conn.ExecContext(ctx, "COMMIT")
	t.done(err != nil)
	return err
}

func (t *textTxSession) Rollback(ctx context.Context) error {
	_, err := t.conn.ExecContext(ctx, "ROLLBACK")
	t.done(err != nil)
	return err
}

func (t *textTxSession) done(discard bool) {
	t.once.Do(func() {
		if t.release != nil {
			_ = t.release(discard)
		}
	})
}

// validateTxOptions checks dialect-specific option combinations before sending BEGIN.
func (c *Client) validateTxOptions(o *TxOptions) error {
	for _, p := range o.phrases {
		if p.Phrase == "WITH CONSISTENT SNAPSHOT" && c.dialect.DB == ir.MySQL {
			if o.Isolation != sql.LevelRepeatableRead {
				return &reason{"deform: my.WithConsistentSnapshot requires WithIsolation(sql.LevelRepeatableRead)", ErrShape}
			}
		}
	}
	for _, then := range o.then {
		for _, cl := range then.Clauses {
			if cl.Phrase == "SET TRANSACTION" {
				for _, n := range cl.Nodes {
					if strings.EqualFold(n.Name(), "DEFERRABLE") && c.dialect.DB == ir.PostgreSQL {
						if o.Isolation != sql.LevelSerializable || !o.ReadOnly {
							return &reason{"deform: pg.WithDeferrable requires WithIsolation(sql.LevelSerializable) and WithReadOnly()", ErrShape}
						}
					}
				}
			}
			if cl.Phrase == "SET TRANSACTION SNAPSHOT" && c.dialect.DB == ir.PostgreSQL {
				if o.Isolation != sql.LevelRepeatableRead && o.Isolation != sql.LevelSerializable {
					return &reason{"deform: pg.WithSnapshot requires WithIsolation(sql.LevelRepeatableRead) or sql.LevelSerializable", ErrShape}
				}
			}
		}
	}
	return nil
}

func buildTextBeginSQL(db ir.Databases, o *TxOptions) string {
	var sb strings.Builder
	switch db {
	case ir.MySQL:
		sb.WriteString("START TRANSACTION")
		for _, p := range o.phrases {
			if p.Phrase != "" {
				sb.WriteByte(' ')
				sb.WriteString(p.Phrase)
			}
		}
		if o.ReadOnly {
			sb.WriteString(", READ ONLY")
		}
	case ir.SQLite:
		sb.WriteString("BEGIN")
		for _, p := range o.phrases {
			if p.Phrase != "" {
				sb.WriteByte(' ')
				sb.WriteString(p.Phrase)
			}
		}
	default:
		sb.WriteString("BEGIN")
		if o.Isolation != sql.LevelDefault {
			sb.WriteString(" ISOLATION LEVEL ")
			sb.WriteString(o.Isolation.String())
		}
		if o.ReadOnly {
			sb.WriteString(" READ ONLY")
		}
		for _, p := range o.phrases {
			if p.Phrase != "" {
				sb.WriteByte(' ')
				sb.WriteString(p.Phrase)
			}
		}
	}
	return sb.String()
}

func (c *Client) beginSession(ctx context.Context, emitBeginHook bool, opts ...TxOption) (TxSession, *ir.Session, error) {
	if c == nil || c.exec == nil {
		return nil, nil, ErrNoExecutor
	}
	o := &TxOptions{}
	for _, opt := range opts {
		if opt != nil {
			opt(o)
		}
	}
	if err := c.validateTxOptions(o); err != nil {
		return nil, nil, err
	}
	// P1-04: When BEGIN phrases require a pinned connection via ConnAcquirer, Session.Place stays ir.InTx
	// unless the underlying executor itself reported ir.InConn.
	underlyingPlace := InPool
	if pr, ok := c.exec.(PlaceReporter); ok {
		underlyingPlace = pr.Place()
	}
	sessPlace := ir.InTx
	if underlyingPlace == InConn {
		sessPlace = ir.InConnTx
	}

	var tx TxSession
	var shared *ir.TxShared
	if len(o.phrases) > 0 {
		acq, ok := c.exec.(ConnAcquirer)
		if !ok {
			return nil, nil, &reason{"deform: executor does not implement ConnAcquirer; required for custom BEGIN options", ErrUnsupportedByDriver}
		}
		conn, release, err := acq.AcquireConn(ctx)
		if err != nil {
			return nil, nil, err
		}
		if c.dialect.DB == ir.MySQL && o.Isolation != sql.LevelDefault {
			isoSQL := "SET TRANSACTION ISOLATION LEVEL " + strings.ToUpper(o.Isolation.String())
			if _, err := conn.ExecContext(ctx, isoSQL); err != nil {
				_ = release(true)
				return nil, nil, err
			}
		}
		beginSQL := buildTextBeginSQL(c.dialect.DB, o)
		hctx := ctx
		var finish func(HookResult)
		if emitBeginHook {
			hctx, finish = c.beginHooks(ctx, OpTxBegin, &Rendered{SQL: beginSQL, Places: Place(sessPlace)}, false, false)
		}
		if _, err := conn.ExecContext(hctx, beginSQL); err != nil {
			if finish != nil {
				finish(HookResult{Err: err})
			}
			_ = release(true)
			return nil, nil, err
		}
		if finish != nil {
			finish(HookResult{})
		}
		tx = &textTxSession{conn: conn, release: release}
		shared = new(ir.TxShared)
	} else {
		beg, ok := c.exec.(TxBeginner)
		if !ok {
			return nil, nil, ErrNoExecutor
		}
		hctx := ctx
		var finish func(HookResult)
		if emitBeginHook {
			hctx, finish = c.beginHooks(ctx, OpTxBegin, &Rendered{SQL: "BEGIN", Places: Place(sessPlace)}, false, false)
		}
		var err error
		tx, err = beg.BeginTx(hctx, o)
		if err != nil {
			if finish != nil {
				finish(HookResult{Err: err})
			}
			return nil, nil, err
		}
		if finish != nil {
			finish(HookResult{})
		}
		if st, ok := tx.(*stdTx); ok {
			shared = st.shared
		} else {
			shared = new(ir.TxShared)
		}
	}

	s := &ir.Session{
		Client:   c.id,
		Family:   c.family,
		Outer:    sessionFrom(ctx),
		Exec:     tx,
		Place:    sessPlace,
		ReadOnly: o.ReadOnly,
		State:    ir.TxActive,
		Levels:   []ir.Level{{}},
		Shared:   shared,
	}
	// P1-01: attach *ir.Session to stdTx.shared (and external adapter origin registry) so WrapSQLTx / pgxdeform.WrapTx reuses full state & AfterCommit.
	shared.Attach(s)
	registerTxOrigin(tx, s)

	for _, then := range o.then {
		rend, _, _, hasSec, err := renderStatement(c, then, false)
		if err != nil {
			_ = tx.Rollback(context.Background())
			s.State = ir.TxClosed
			return nil, nil, err
		}
		hctx, finish := c.beginHooks(ctx, opKindOf(then), rend, true, hasSec)
		if _, err := tx.ExecContext(hctx, rend.SQL, rend.Args...); err != nil {
			finish(HookResult{Err: err})
			_ = tx.Rollback(context.Background())
			s.State = ir.TxClosed
			return nil, nil, wrapSecretErr(err, hasSec)
		}
		finish(HookResult{})
	}
	return tx, s, nil
}

// WithinTx runs fn between BEGIN and COMMIT; an error rolls back. Inside a transaction it joins the outer one;
// if the joined transaction is already lost or aborted, WithinTx returns ErrTxLost or ErrTxAborted even when fn returns nil.
// When acquiring a pooled connection via ConnAcquirer (e.g. lite.WithImmediate, my.WithConsistentSnapshot), Session.Place
// stays ir.InTx (never ir.InConnTx). Internal probes and compensating ROLLBACKs use context.WithTimeout(context.WithoutCancel(ctx), 5s).
func (c *Client) WithinTx(ctx context.Context, fn func(ctx context.Context) error, opts ...TxOption) error {
	if err := c.strayTx(ctx); err != nil {
		return err
	}
	if outer := c.session(ctx); outer != nil {
		// Joined nested WithinTx.
		if outer.TestTx {
			if len(opts) > 0 && outer.TestLog != nil {
				outer.TestLog("deformtest.Tx: ignoring nested WithinTx options")
			}
			return c.savepointInternal(ctx, outer, false, fn)
		}
		if len(opts) > 0 {
			return ErrNestedTxOptions
		}
		if err := outer.Shared.Lost(); err != nil && outer.State != ir.TxClosed {
			return fmt.Errorf("%w: %w", ErrTxLost, err)
		}
		if outer.State == ir.TxClosed {
			return ErrTxClosed
		}
		if outer.State == ir.TxAborted {
			return fmt.Errorf("%w: %w", ErrTxAborted, outer.Err)
		}
		if outer.State == ir.TxRollbackOnly {
			return fmt.Errorf("%w: %w", ErrTxRollbackOnly, outer.Err)
		}
		fnErr := fn(ctx)
		if err := outer.Shared.Lost(); err != nil {
			if fnErr != nil {
				return fmt.Errorf("%w: %w", ErrTxLost, fnErr)
			}
			return fmt.Errorf("%w: %w", ErrTxLost, err)
		}
		if outer.State == ir.TxAborted {
			if fnErr != nil {
				return fmt.Errorf("%w: %w", ErrTxAborted, fnErr)
			}
			return fmt.Errorf("%w: %w", ErrTxAborted, outer.Err)
		}
		if fnErr != nil {
			outer.Mu.Lock()
			if outer.State == ir.TxActive {
				outer.State = ir.TxRollbackOnly
				outer.Err = fnErr
			}
			outer.Mu.Unlock()
			return fnErr
		}
		if outer.State == ir.TxRollbackOnly {
			return fmt.Errorf("%w: %w", ErrTxRollbackOnly, outer.Err)
		}
		return nil
	}

	hctx, txFinish := c.beginHooks(ctx, OpTxBegin, &Rendered{SQL: "BEGIN", Places: InTx}, false, false)
	tx, s, err := c.beginSession(hctx, false, opts...)
	if err != nil {
		txFinish(HookResult{Err: err})
		return err
	}
	txCtx := context.WithValue(hctx, sessionKey{}, s)
	var fnErr error
	panicked := true
	func() {
		defer func() {
			if panicked {
				rbErr := c.rollbackSession(hctx, s, tx)
				txFinish(HookResult{Err: rbErr})
			}
		}()
		fnErr = fn(txCtx)
		panicked = false
	}()
	if panicked {
		return nil // unreachable; panic continues unwinding
	}

	// Check if transaction was lost/aborted/rollback-only even if fn returned nil.
	if lostErr := s.Shared.Lost(); lostErr != nil {
		_ = c.rollbackSession(hctx, s, tx)
		retErr := fmt.Errorf("%w: %w", ErrTxLost, lostErr)
		if fnErr != nil {
			retErr = fmt.Errorf("%w: %w", ErrTxLost, fnErr)
		}
		txFinish(HookResult{Err: retErr})
		return retErr
	}
	if s.State == ir.TxClosed {
		txFinish(HookResult{Err: fnErr})
		return fnErr
	}
	if fnErr != nil || s.State == ir.TxAborted || s.State == ir.TxRollbackOnly {
		rbErr := c.rollbackSession(hctx, s, tx)
		var retErr error
		if fnErr != nil {
			retErr = errors.Join(fnErr, rbErr)
		} else if s.State == ir.TxAborted {
			retErr = fmt.Errorf("%w: %w", ErrTxAborted, s.Err)
		} else {
			retErr = fmt.Errorf("%w: %w", ErrTxRollbackOnly, s.Err)
		}
		txFinish(HookResult{Err: retErr})
		return retErr
	}
	// Collect AfterCommit hooks before commit.
	s.Mu.Lock()
	var afters []any
	for _, lvl := range s.Levels {
		afters = append(afters, lvl.AfterCommit...)
	}
	s.Mu.Unlock()

	commitErr := tx.Commit(hctx)
	s.Mu.Lock()
	s.State = ir.TxClosed
	s.Mu.Unlock()
	if commitErr != nil {
		txFinish(HookResult{Err: commitErr})
		return commitErr
	}
	txFinish(HookResult{})

	for _, raw := range afters {
		cb, ok := raw.(func(context.Context) error)
		if !ok || cb == nil {
			continue
		}
		if cbErr := cb(ctx); cbErr != nil {
			return fmt.Errorf("%w: %w", ErrAfterCommit, cbErr)
		}
	}
	return nil
}

func (c *Client) rollbackSession(ctx context.Context, s *ir.Session, tx TxSession) error {
	s.Mu.Lock()
	alreadyClosed := s.State == ir.TxClosed
	s.State = ir.TxClosed
	s.Mu.Unlock()
	if alreadyClosed {
		return nil
	}
	rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return tx.Rollback(rbCtx)
}

// BeginTx sends BEGIN and leaves COMMIT or ROLLBACK to the caller.
func (c *Client) BeginTx(ctx context.Context, opts ...TxOption) (TxSession, context.Context, error) {
	if err := c.strayTx(ctx); err != nil {
		return nil, nil, err
	}
	if outer := c.session(ctx); outer != nil && outer.TestTx {
		if len(opts) > 0 && outer.TestLog != nil {
			outer.TestLog("deformtest.Tx: ignoring nested BeginTx options")
		}
		spName := outer.Shared.NextSavepoint()
		ex, _ := outer.Exec.(Executor)
		if _, err := ex.ExecContext(ctx, "SAVEPOINT "+spName); err != nil {
			return nil, nil, err
		}
		outer.Mu.Lock()
		outer.Levels = append(outer.Levels, ir.Level{Name: spName, ExplicitSavepoint: false})
		outer.Mu.Unlock()
		return &savepointTxSession{client: c, session: outer, name: spName, ex: ex}, ctx, nil
	}
	tx, s, err := c.beginSession(ctx, true, opts...)
	if err != nil {
		return nil, nil, err
	}
	wrapped := &managedTxSession{client: c, session: s, tx: tx}
	return wrapped, context.WithValue(ctx, sessionKey{}, s), nil
}

type managedTxSession struct {
	client  *Client
	session *ir.Session
	tx      TxSession
}

func (m *managedTxSession) ExecContext(ctx context.Context, query string, args ...any) (Result, error) {
	return m.tx.ExecContext(ctx, query, args...)
}

func (m *managedTxSession) QueryContext(ctx context.Context, query string, args ...any) (Rows, error) {
	return m.tx.QueryContext(ctx, query, args...)
}

func (m *managedTxSession) Commit(ctx context.Context) error {
	m.session.Mu.Lock()
	if m.session.State == ir.TxClosed {
		m.session.Mu.Unlock()
		return ErrTxClosed
	}
	if m.session.State == ir.TxAborted {
		err := m.session.Err
		m.session.Mu.Unlock()
		return fmt.Errorf("%w: %w", ErrTxAborted, err)
	}
	if m.session.State == ir.TxRollbackOnly {
		err := m.session.Err
		m.session.Mu.Unlock()
		return fmt.Errorf("%w: %w", ErrTxRollbackOnly, err)
	}
	var afters []any
	for _, lvl := range m.session.Levels {
		afters = append(afters, lvl.AfterCommit...)
	}
	m.session.Mu.Unlock()

	if lostErr := m.session.Shared.Lost(); lostErr != nil {
		return fmt.Errorf("%w: %w", ErrTxLost, lostErr)
	}
	err := m.tx.Commit(ctx)
	m.session.Mu.Lock()
	m.session.State = ir.TxClosed
	m.session.Mu.Unlock()
	if err != nil {
		return err
	}
	for _, raw := range afters {
		if cb, ok := raw.(func(context.Context) error); ok && cb != nil {
			if cbErr := cb(ctx); cbErr != nil {
				unregisterTxOrigin(m.tx)
				return fmt.Errorf("%w: %w", ErrAfterCommit, cbErr)
			}
		}
	}
	unregisterTxOrigin(m.tx)
	return nil
}

func (m *managedTxSession) Rollback(ctx context.Context) error {
	m.session.Mu.Lock()
	already := m.session.State == ir.TxClosed
	m.session.State = ir.TxClosed
	m.session.Mu.Unlock()
	unregisterTxOrigin(m.tx)
	if already {
		return nil
	}
	return m.tx.Rollback(ctx)
}

type savepointTxSession struct {
	client  *Client
	session *ir.Session
	name    string
	ex      Executor
	done    bool
}

func (s *savepointTxSession) ExecContext(ctx context.Context, query string, args ...any) (Result, error) {
	return s.ex.ExecContext(ctx, query, args...)
}

func (s *savepointTxSession) QueryContext(ctx context.Context, query string, args ...any) (Rows, error) {
	return s.ex.QueryContext(ctx, query, args...)
}

func (s *savepointTxSession) Commit(ctx context.Context) error {
	if s.done {
		return ErrTxClosed
	}
	s.done = true
	_, err := s.ex.ExecContext(ctx, "RELEASE SAVEPOINT "+s.name)
	s.client.mergeSavepointLevel(s.session, s.name)
	return err
}

func (s *savepointTxSession) Rollback(ctx context.Context) error {
	if s.done {
		return nil
	}
	s.done = true
	_, err := s.ex.ExecContext(ctx, "ROLLBACK TO SAVEPOINT "+s.name)
	s.client.dropSavepointLevel(ctx, s.session, s.name)
	return err
}

// Savepoint runs fn between SAVEPOINT and RELEASE SAVEPOINT; an error rolls back to the savepoint.
func (c *Client) Savepoint(ctx context.Context, fn func(ctx context.Context) error) error {
	s := c.session(ctx)
	if s == nil {
		return ErrNoActiveTx
	}
	return c.savepointInternal(ctx, s, true, fn)
}

func (c *Client) savepointInternal(ctx context.Context, s *ir.Session, explicit bool, fn func(ctx context.Context) error) error {
	if err := s.Shared.Lost(); err != nil && s.State != ir.TxClosed {
		return fmt.Errorf("%w: %w", ErrTxLost, err)
	}
	if s.State == ir.TxClosed {
		return ErrTxClosed
	}
	if s.State == ir.TxAborted {
		return fmt.Errorf("%w: %w", ErrTxAborted, s.Err)
	}
	if s.State == ir.TxRollbackOnly {
		return fmt.Errorf("%w: %w", ErrTxRollbackOnly, s.Err)
	}
	ex, ok := s.Exec.(Executor)
	if !ok {
		return ErrNoExecutor
	}
	spName := s.Shared.NextSavepoint()
	hctx, finish := c.beginHooks(ctx, OpSavepoint, &Rendered{SQL: "SAVEPOINT " + spName}, true, false)
	if _, err := ex.ExecContext(hctx, "SAVEPOINT "+spName); err != nil {
		c.handleTxErr(hctx, s, err)
		finish(HookResult{Err: err})
		return err
	}
	finish(HookResult{})

	s.Mu.Lock()
	s.Levels = append(s.Levels, ir.Level{Name: spName, ExplicitSavepoint: explicit})
	s.Mu.Unlock()

	var fnErr error
	panicked := true
	func() {
		defer func() {
			if panicked {
				c.rollbackSavepoint(ctx, s, ex, spName)
			}
		}()
		fnErr = fn(ctx)
		panicked = false
	}()
	if panicked {
		return nil
	}

	if lostErr := s.Shared.Lost(); lostErr != nil {
		if fnErr != nil {
			return fmt.Errorf("%w: %w", ErrTxLost, fnErr)
		}
		return fmt.Errorf("%w: %w", ErrTxLost, lostErr)
	}
	// PG 40001 / 40P01 aborts the entire transaction even inside a savepoint.
	if s.State == ir.TxAborted {
		if de, ok := AsDBError(s.Err); ok && c.dialect.DB == ir.PostgreSQL && (de.Code == "40001" || de.Code == "40P01") {
			c.dropSavepointLevel(ctx, s, spName)
			if fnErr != nil {
				return fnErr
			}
			return fmt.Errorf("%w: %w", ErrTxAborted, s.Err)
		}
	}
	if fnErr != nil || s.State == ir.TxAborted || s.State == ir.TxRollbackOnly {
		prevState, prevErr := s.State, s.Err
		c.rollbackSavepoint(ctx, s, ex, spName)
		s.Mu.Lock()
		if s.State == ir.TxAborted || s.State == ir.TxRollbackOnly {
			s.State = ir.TxActive
			s.Err = nil
		}
		s.Mu.Unlock()
		if fnErr != nil {
			return fnErr
		}
		if prevState == ir.TxAborted {
			return fmt.Errorf("%w: %w", ErrTxAborted, prevErr)
		}
		return fmt.Errorf("%w: %w", ErrTxRollbackOnly, prevErr)
	}
	if _, err := ex.ExecContext(ctx, "RELEASE SAVEPOINT "+spName); err != nil {
		c.handleTxErr(ctx, s, err)
		return err
	}
	c.mergeSavepointLevel(s, spName)
	return nil
}

func (c *Client) rollbackSavepoint(ctx context.Context, s *ir.Session, ex Executor, spName string) {
	rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, _ = ex.ExecContext(rbCtx, "ROLLBACK TO SAVEPOINT "+spName)
	c.dropSavepointLevel(rbCtx, s, spName)
	// Release savepoint on SQLite/PG to avoid stack accumulation after rollback-to.
	if c.dialect.DB != ir.MySQL {
		_, _ = ex.ExecContext(rbCtx, "RELEASE SAVEPOINT "+spName)
	}
}

func (c *Client) mergeSavepointLevel(s *ir.Session, spName string) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if len(s.Levels) < 2 {
		return
	}
	top := s.Levels[len(s.Levels)-1]
	if top.Name != spName {
		return
	}
	s.Levels = s.Levels[:len(s.Levels)-1]
	parent := &s.Levels[len(s.Levels)-1]
	parent.AfterCommit = append(parent.AfterCommit, top.AfterCommit...)
	parent.TempTables = append(parent.TempTables, top.TempTables...)
}

func (c *Client) dropSavepointLevel(ctx context.Context, s *ir.Session, spName string) {
	s.Mu.Lock()
	var temps []*ir.Rel
	if len(s.Levels) >= 2 && s.Levels[len(s.Levels)-1].Name == spName {
		top := s.Levels[len(s.Levels)-1]
		temps = top.TempTables
		s.Levels = s.Levels[:len(s.Levels)-1]
	}
	s.Mu.Unlock()
	if len(temps) > 0 && (c.dialect.DB == ir.MySQL || c.dialect.DB == ir.SQLite) {
		if ex, ok := s.Exec.(Executor); ok {
			for _, rel := range temps {
				escaped := strings.ReplaceAll(rel.ID.Name, "`", "``")
				if c.dialect.DB == ir.MySQL {
					_, _ = ex.ExecContext(ctx, "DROP TEMPORARY TABLE IF EXISTS `"+escaped+"`")
				} else {
					_, _ = ex.ExecContext(ctx, "DROP TABLE IF EXISTS temp.`"+escaped+"`")
				}
			}
		}
	}
}

// handleTxErr updates TxShared / Session state according to the 5-state machine after a statement or query fails inside a tx.
func (c *Client) handleTxErr(ctx context.Context, s *ir.Session, err error) {
	if s == nil || err == nil {
		return
	}
	// Context cancellation on PG / MySQL leaves server-side tx state indeterminate -> lost.
	if ctx.Err() != nil && (c.dialect.DB == ir.PostgreSQL || c.dialect.DB == ir.MySQL) {
		s.Shared.Lose(err)
		return
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		if c.dialect.DB == ir.PostgreSQL || c.dialect.DB == ir.MySQL {
			s.Shared.Lose(err)
			return
		}
	}
	de, hasDB := AsDBError(err)
	if hasDB && de.Kind == ConnectionLost {
		s.Shared.Lose(err)
		return
	}

	switch c.dialect.DB {
	case ir.PostgreSQL:
		// Any PostgreSQL server-side SQL error aborts the current transaction block
		// (or subtransaction inside a SAVEPOINT) until ROLLBACK / ROLLBACK TO SAVEPOINT.
		if hasDB && de.Code != "" {
			s.Mu.Lock()
			if s.State == ir.TxActive || s.State == ir.TxRollbackOnly {
				s.State = ir.TxAborted
				s.Err = err
			}
			s.Mu.Unlock()
		}
	case ir.MySQL:
		if !hasDB {
			return
		}
		switch de.Code {
		case "1213", "1206":
			s.Shared.Lose(err)
		case "1205":
			if c.mysqlRollsBackOnTimeout(ctx, s) {
				s.Shared.Lose(err)
			}
		}
	case ir.SQLite:
		if hasDB {
			pc := driverr.SQLitePrimaryCode(err)
			if pc == 5 || pc == 517 {
				return
			}
		}
		c.probeSQLiteTxAlive(ctx, s, err)
	}
}

func (c *Client) mysqlRollsBackOnTimeout(ctx context.Context, s *ir.Session) bool {
	if c.family != nil {
		if v, ok := mysqlRollbackOnTimeoutCache.Load(c.family); ok {
			return v.(bool)
		}
	}
	ex, ok := s.Exec.(Executor)
	if !ok {
		return true
	}
	probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	rows, err := ex.QueryContext(probeCtx, "SELECT @@innodb_rollback_on_timeout")
	if err != nil {
		return true // conservative: treat as lost if probe fails
	}
	defer func() { _ = rows.Close() }()
	rollbackOn := true
	if rows.Next() {
		var rs rawScanner
		if err := rows.Scan(&rs); err == nil {
			if b, err := parseDriverBool(rs.val); err == nil {
				rollbackOn = b
			}
		}
	}
	if c.family != nil {
		mysqlRollbackOnTimeoutCache.Store(c.family, rollbackOn)
	}
	return rollbackOn
}

func (c *Client) probeSQLiteTxAlive(ctx context.Context, s *ir.Session, origErr error) {
	ex, ok := s.Exec.(Executor)
	if !ok {
		s.Shared.Lose(origErr)
		return
	}
	probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	hctx, finish := c.beginHooks(probeCtx, OpTxBegin, &Rendered{SQL: "BEGIN"}, true, false)
	_, err := ex.ExecContext(hctx, "BEGIN")
	if err == nil {
		// BEGIN succeeded => SQLite had already rolled back the previous transaction!
		finish(HookResult{})
		rbCtx, rbCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer rbCancel()
		_, _ = ex.ExecContext(rbCtx, "ROLLBACK")
		s.Shared.Lose(origErr)
		return
	}
	if _, ok := AsDBError(err); ok && driverr.SQLitePrimaryCode(err) == 1 && strings.Contains(strings.ToLower(err.Error()), "cannot start a transaction within a transaction") {
		finish(HookResult{Err: err, Expected: true})
		return
	}
	finish(HookResult{Err: err})
	s.Shared.Lose(origErr)
}

// InTx reports whether ctx carries a transaction of this client, or the client was made for one.
func (c *Client) InTx(ctx context.Context) bool {
	s := c.session(ctx)
	return s != nil && s.State != ir.TxClosed
}

// RequireTx returns ErrNoActiveTx, ErrTxClosed, ErrTxAborted or ErrTxLost when ctx carries no usable
// transaction of this client.
func (c *Client) RequireTx(ctx context.Context) error {
	s := c.session(ctx)
	if s == nil {
		return ErrNoActiveTx
	}
	if err := s.Shared.Lost(); err != nil && s.State != ir.TxClosed {
		return fmt.Errorf("%w: %w", ErrTxLost, err)
	}
	switch s.State {
	case ir.TxClosed:
		return ErrTxClosed
	case ir.TxAborted:
		return fmt.Errorf("%w: %w", ErrTxAborted, s.Err)
	}
	return nil
}

// DetachTx returns a context without the transaction.
func DetachTx(ctx context.Context) context.Context {
	return context.WithValue(ctx, sessionKey{}, (*ir.Session)(nil))
}

// TxSessionFrom returns the driver's transaction of this client in ctx. Driver adapters build their own TxFrom on
// it; deform still ends the transaction. On MySQL and SQLite code that is handed the transaction runs inside
// db.Savepoint only (checked via ir.Level.ExplicitSavepoint, not len(Levels), so deformtest.Tx does not falsely pass).
func (c *Client) TxSessionFrom(ctx context.Context) (TxSession, bool) {
	s := c.session(ctx)
	if s == nil {
		return nil, false
	}
	if c.dialect.DB == ir.MySQL || c.dialect.DB == ir.SQLite {
		s.Mu.Lock()
		explicit := len(s.Levels) > 0 && s.Levels[len(s.Levels)-1].ExplicitSavepoint
		s.Mu.Unlock()
		if !explicit {
			return nil, false
		}
	}
	tx, ok := s.Exec.(TxSession)
	return tx, ok
}

// SQLTxFrom returns the *sql.Tx of this client in ctx for another library; deform still ends the transaction.
// There is none when the BEGIN was sent as text, as for lite.WithImmediate and my.WithConsistentSnapshot.
func (c *Client) SQLTxFrom(ctx context.Context) (*sql.Tx, bool) {
	s, _ := c.TxSessionFrom(ctx)
	tx, ok := s.(*stdTx)
	if !ok {
		return nil, false
	}
	return tx.tx, true
}

// AfterCommit runs fn after the outermost COMMIT of this client succeeds; a rollback, also one to a savepoint
// around the call, drops it. Without a usable transaction it returns the error of RequireTx and fn never runs.
// A transaction begun by deform's BeginTx and re-wrapped with WrapSQLTx shares the original session and keeps
// AfterCommit usable; only a transaction begun outside deform (adopted) returns ErrNoActiveTx, because deform does not
// see its COMMIT.
func (c *Client) AfterCommit(ctx context.Context, fn func(ctx context.Context) error) error {
	if err := c.RequireTx(ctx); err != nil {
		return err
	}
	if c.adopted != nil {
		return fmt.Errorf("%w: the caller commits this one (AfterCommit); run the function after your own Commit", ErrNoActiveTx)
	}
	s := c.session(ctx)
	s.Mu.Lock()
	defer s.Mu.Unlock()
	last := &s.Levels[len(s.Levels)-1]
	last.AfterCommit = append(last.AfterCommit, fn)
	return nil
}

// TxOption configures BEGIN.
type TxOption func(*TxOptions)

// WithIsolation writes the isolation level of the transaction.
func WithIsolation(level sql.IsolationLevel) TxOption {
	return func(o *TxOptions) { o.Isolation = level }
}

// WithReadOnly makes the transaction READ ONLY.
func WithReadOnly() TxOption { return func(o *TxOptions) { o.ReadOnly = true } }

// TxOptions is what an executor receives to begin a transaction.
type TxOptions struct {
	Isolation sql.IsolationLevel
	ReadOnly  bool

	phrases []ir.Clause // for the BEGIN itself, sent as text on a connection from ConnAcquirer
	then    []*ir.Stmt  // sent right after BEGIN
}

// IRPhrase adds a phrase to BEGIN, for options of one database.
func (o *TxOptions) IRPhrase(c ir.OpaqueClause) { o.phrases = append(o.phrases, ir.OpenClause(c)) }

// IRThen adds a statement that runs right after BEGIN, for options of one database.
func (o *TxOptions) IRThen(s ir.OpaqueStmt) { o.then = append(o.then, ir.OpenStmt(s)) }
