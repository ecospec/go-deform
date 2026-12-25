package ir

import (
	"strconv"
	"sync"
)

// Session is a transaction as one client sees it. It travels in the context. Session and TxShared are the only mutable
// structures; each carries its own lock.
type Session struct {
	Mu       sync.Mutex
	Client   any      // identity of the client that began it; clients derived with With and WithSchema share it
	Family   any      // shared by every client derived from one NewClient, also through WithExecutor
	Outer    *Session // the transaction of another client that ctx carried before
	Exec     any      // deform.Executor
	Place    Place
	ReadOnly bool
	State    TxState
	Err      error   // the first error, wrapped by every later refusal
	Levels   []Level // Levels[0] is the transaction, the rest are savepoints
	Shared   *TxShared
	Active   bool // true while a statement or query cursor is actively executing on this session
	TestTx   bool // true for deformtest.Tx wrapper transactions (never committed; nested WithinTx/BeginTx become non-explicit savepoints)
	TestLog  func(format string, a ...any)
}

// BeginTestTxFn is registered by package deform's init so deformtest.Tx can create
// a rollback-only test session without exposing extra public symbols on deform.
var BeginTestTxFn func(ctx any, client any, logf func(string, ...any)) (txCtx any, rollback func() error, err error)

// CheckModelFn is registered by package deform's init so deformtest.CheckModels can
// force step-2 DefineTable/DefineView and validate CreateAll rendering.
var CheckModelFn func(rel *Rel) error

// CheckRowFuncFn is registered by package deform's init so deformtest.CheckRowFunc can
// plan a row function directly against its bound expressions and verify consistent reads
// across varied typed and NULL sample rows without false ErrNotVisible or dialect hardcoding.
var CheckRowFuncFn func(run func(any)) error

// TxShared is what holds for a transaction whichever client looks at it, so every client that wraps the same *sql.Tx has
// the same one. It must not hold that *sql.Tx. When BeginTx started the transaction, origin points at its *Session so
// WrapSQLTx(tx) reuses Place, ReadOnly, State, Err and Levels; for an external transaction origin is nil and TxState
// stays with each client.
type TxShared struct {
	mu         sync.Mutex
	origin     *Session
	lost       error
	savepoints int
}

// Attach records the session created by BeginTx so WrapSQLTx(tx) reuses its full transaction state.
func (t *TxShared) Attach(s *Session) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.origin == nil {
		t.origin = s
	}
}

// Origin returns the session created by BeginTx, or nil for a transaction begun outside deform.
func (t *TxShared) Origin() *Session {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.origin
}

// Lose records the first error that means that the server has ended the transaction, or that deform cannot tell.
func (t *TxShared) Lose(err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.lost == nil {
		t.lost = err
	}
}

// Lost returns that error, or nil while the transaction is there.
func (t *TxShared) Lost() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.lost
}

// NextSavepoint returns a name that this transaction has not used: on MySQL a second savepoint of one name removes the
// first.
func (t *TxShared) NextSavepoint() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.savepoints++
	return "sp_" + strconv.Itoa(t.savepoints)
}

// Level is one savepoint level. Rolling a level back drops what hangs on it.
type Level struct {
	Name              string
	ExplicitSavepoint bool // true for real Savepoint calls; false for simulated levels such as deformtest.Tx
	TempTables        []*Rel
	AfterCommit       []any // func(context.Context) error
}

// TxState is the state of a transaction that is not lost; see TxShared.
type TxState uint8

const (
	TxActive TxState = iota
	TxAborted
	TxRollbackOnly
	TxClosed
)
