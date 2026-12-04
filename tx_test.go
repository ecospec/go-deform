package deform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
)

type txTestExec struct {
	name   string
	events *[]string
	errors map[string]error
	ctx    context.Context
}

func (e *txTestExec) ExecContext(ctx context.Context, query string, _ ...any) (Result, error) {
	e.ctx = ctx
	*e.events = append(*e.events, e.name+query)
	return writeResult(1), e.errors[query]
}

func (e *txTestExec) QueryContext(ctx context.Context, query string, args ...any) (Rows, error) {
	if _, err := e.ExecContext(ctx, query, args...); err != nil {
		return nil, err
	}
	return &selectRows{data: [][]any{{int64(1)}}}, nil
}

type txTestSession struct {
	txTestExec
	commits, rollbacks     int
	commitErr, rollbackErr error
	commitCtx, rollbackCtx context.Context
}

func (s *txTestSession) Commit(ctx context.Context) error {
	s.commits++
	s.commitCtx = ctx
	*s.events = append(*s.events, s.name+"COMMIT")
	return s.commitErr
}

func (s *txTestSession) Rollback(ctx context.Context) error {
	s.rollbacks++
	s.rollbackCtx = ctx
	*s.events = append(*s.events, s.name+"ROLLBACK")
	return errors.Join(ctx.Err(), s.rollbackErr)
}

type txTestDB struct {
	txTestExec
	sessions               []*txTestSession
	options                []TxOptions
	beginCtx               context.Context
	beginErr               error
	commitErr, rollbackErr error
}

func (d *txTestDB) BeginTx(ctx context.Context, opts *TxOptions) (TxSession, error) {
	d.beginCtx = ctx
	*d.events = append(*d.events, d.name+"BEGIN")
	if opts == nil {
		d.options = append(d.options, TxOptions{})
	} else {
		d.options = append(d.options, *opts)
	}
	if d.beginErr != nil {
		return nil, d.beginErr
	}
	s := &txTestSession{
		name: fmt.Sprintf("%sTX%d:", d.name, len(d.sessions)+1), events: d.events, errors: d.errors,
		commitErr: d.commitErr, rollbackErr: d.rollbackErr,
	}
	d.sessions = append(d.sessions, s)
	return s, nil
}

func newTxTestDB(name string, events *[]string) *txTestDB {
	return &txTestDB{name: name + ":", events: events, errors: make(map[string]error)}
}

func txTestDelete(t *testing.T, c *Client, ctx context.Context) {
	t.Helper()
	u := usersForExpr()
	if _, err := c.Delete(u).Where(u.ID.Eq(1)).Exec(ctx); err != nil {
		t.Fatal(err)
	}
}

func txTestEvents(t *testing.T, actual, want []string) {
	t.Helper()
	if !slices.Equal(actual, want) {
		t.Fatalf("events = %q; want %q", actual, want)
	}
}

type txTestSpanKey struct{}

type txTestHookCall struct {
	info   HookInfo
	parent any
	result HookResult
	after  int
}

type txTestHook struct {
	calls  []*txTestHookCall
	events *[]string
}

func (h *txTestHook) Before(ctx context.Context, info *HookInfo) (context.Context, func(HookResult)) {
	call := &txTestHookCall{info: *info, parent: ctx.Value(txTestSpanKey{})}
	h.calls = append(h.calls, call)
	if h.events != nil {
		*h.events = append(*h.events, "before:"+string(info.Operation))
	}
	return context.WithValue(ctx, txTestSpanKey{}, info.Operation), func(result HookResult) {
		call.after++
		call.result = result
		if h.events != nil {
			*h.events = append(*h.events, "after:"+string(info.Operation))
		}
	}
}

func TestWithinTx_ContextPropagationMultiDBAndSavepoint(t *testing.T) {
	var events []string
	mainExec, auditExec := newTxTestDB("MAIN", &events), newTxTestDB("AUDIT", &events)
	mainDB, auditDB := NewClient(mainExec, postgres.New()), NewClient(auditExec, postgres.New())
	innerErr := errors.New("inner failed")
	err := mainDB.WithinTx(t.Context(), func(txCtx context.Context) error {
		if !mainDB.InTx(txCtx) || auditDB.InTx(txCtx) || mainDB.InTx(t.Context()) {
			t.Fatal("transaction crossed root IDs or leaked into the original context")
		}
		txTestDelete(t, mainDB, txCtx)
		txTestDelete(t, auditDB, txCtx)
		if err := auditDB.WithinTx(txCtx, func(auditCtx context.Context) error {
			if !mainDB.InTx(auditCtx) || !auditDB.InTx(auditCtx) {
				t.Fatal("adding the audit transaction lost the main transaction")
			}
			txTestDelete(t, mainDB, auditCtx)
			txTestDelete(t, auditDB, auditCtx)
			return nil
		}); err != nil {
			return err
		}
		if auditDB.InTx(txCtx) {
			t.Fatal("audit scope mutated the outer context")
		}
		if err := mainDB.WithinTx(txCtx, func(spCtx context.Context) error {
			txTestDelete(t, mainDB, spCtx)
			return innerErr
		}, WithPropagation(PropagationNested)); !errors.Is(err, innerErr) {
			t.Fatalf("nested error = %v", err)
		}
		return mainDB.WithinTx(txCtx, func(context.Context) error { return nil }, WithPropagation(PropagationNested))
	})
	if err != nil {
		t.Fatal(err)
	}
	query := `DELETE FROM "auth"."users" WHERE "users"."id" = $1`
	txTestEvents(t, events, []string{
		"MAIN:BEGIN", "MAIN:TX1:" + query, "AUDIT:" + query,
		"AUDIT:BEGIN", "MAIN:TX1:" + query, "AUDIT:TX1:" + query, "AUDIT:TX1:COMMIT",
		`MAIN:TX1:SAVEPOINT "sp_1"`, "MAIN:TX1:" + query, `MAIN:TX1:ROLLBACK TO SAVEPOINT "sp_1"`,
		`MAIN:TX1:SAVEPOINT "sp_2"`, `MAIN:TX1:RELEASE SAVEPOINT "sp_2"`, "MAIN:TX1:COMMIT",
	})
}

func TestWithinTx_PanicRollbackAndHook(t *testing.T) {
	for _, nested := range []bool{false, true} {
		t.Run(fmt.Sprint("nested=", nested), func(t *testing.T) {
			var events []string
			exec := newTxTestDB("DB", &events)
			hook := &txTestHook{}
			c := NewClient(exec, postgres.New(), WithHooks(hook))
			boom := new("boom")
			panicScope := func(ctx context.Context, opts ...TxOption) {
				t.Helper()
				defer func() {
					if r := recover(); r != boom {
						t.Fatalf("panic = %v; want original panic %v", r, boom)
					}
				}()
				_ = c.WithinTx(ctx, func(context.Context) error { panic(boom) }, opts...)
				t.Error("panic did not propagate")
			}
			if nested {
				if err := c.WithinTx(t.Context(), func(ctx context.Context) error {
					panicScope(ctx, WithPropagation(PropagationNested))
					if exec.sessions[0].rollbacks != 0 || exec.sessions[0].commits != 0 {
						t.Fatal("nested panic ended the outer transaction")
					}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				txTestEvents(t, events, []string{"DB:BEGIN", `DB:TX1:SAVEPOINT "sp_1"`, `DB:TX1:ROLLBACK TO SAVEPOINT "sp_1"`, "DB:TX1:COMMIT"})
			} else {
				panicScope(t.Context())
				txTestEvents(t, events, []string{"DB:BEGIN", "DB:TX1:ROLLBACK"})
			}
			call := hook.calls[len(hook.calls)-1]
			if call.after != 1 || call.result.Err == nil || !strings.Contains(call.result.Err.Error(), "deform: panic in transaction:") {
				t.Fatalf("panic hook = %+v", call)
			}
			if nested && (call.info.Operation != OpSavepoint || hook.calls[0].after != 1 || hook.calls[0].result.Err != nil) {
				t.Fatalf("nested/outer hooks = %+v / %+v", call, hook.calls[0])
			}
		})
	}
}

func TestWithinTx_PropagationRequiredReusesOuterTx(t *testing.T) {
	var events []string
	exec := newTxTestDB("DB", &events)
	hook := &txTestHook{}
	c := NewClient(exec, postgres.New(), WithHooks(hook))
	failure := errors.New("joined failure")
	err := c.WithinTx(t.Context(), func(outer context.Context) error {
		if err := c.WithinTx(outer, func(inner context.Context) error {
			if inner != outer {
				t.Fatal("Required changed the context")
			}
			return failure
		}); !errors.Is(err, failure) {
			t.Fatal(err)
		}
		if len(exec.sessions) != 1 || exec.sessions[0].commits != 0 || exec.sessions[0].rollbacks != 0 || hook.calls[0].after != 0 {
			t.Fatal("joined scope ended the transaction or parent hook")
		}
		txTestDelete(t, c, outer)
		return nil
	})
	if err != nil || len(hook.calls) != 2 || exec.sessions[0].commits != 1 || exec.sessions[0].rollbacks != 0 {
		t.Fatalf("Required = %v, events = %v", err, events)
	}
}

func TestWithinTx_PropagationRequiresNewIsolatesOuterTx(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint("fail=", fail), func(t *testing.T) {
			var events []string
			exec := newTxTestDB("DB", &events)
			c := NewClient(exec, postgres.New())
			failure := errors.New("independent failure")
			err := c.WithinTx(t.Context(), func(outer context.Context) error {
				outerExec, _ := c.resolveExecutor(outer)
				innerErr := c.WithinTx(outer, func(inner context.Context) error {
					innerExec, inTx := c.resolveExecutor(inner)
					if !inTx || innerExec == outerExec || innerExec != exec.sessions[1] {
						t.Fatal("RequiresNew reused the outer transaction")
					}
					txTestDelete(t, c, inner)
					if fail {
						return failure
					}
					return nil
				}, WithPropagation(PropagationRequiresNew))
				if fail != errors.Is(innerErr, failure) || (!fail && innerErr != nil) {
					t.Fatal(innerErr)
				}
				resolved, inTx := c.resolveExecutor(outer)
				if !inTx || resolved != outerExec || exec.sessions[0].commits != 0 || exec.sessions[0].rollbacks != 0 {
					t.Fatal("inner scope mutated or ended the outer transaction")
				}
				txTestDelete(t, c, outer)
				return nil
			})
			if err != nil || len(exec.sessions) != 2 || exec.sessions[0].commits != 1 || exec.sessions[0].rollbacks != 0 {
				t.Fatalf("outer scope = %v; %v", err, events)
			}
			inner := exec.sessions[1]
			if (fail && (inner.rollbacks != 1 || inner.commits != 0)) || (!fail && (inner.commits != 1 || inner.rollbacks != 0)) {
				t.Fatalf("inner commits=%d rollbacks=%d", inner.commits, inner.rollbacks)
			}
		})
	}
}

func TestWithinTx_CanceledContextStillRollsBack(t *testing.T) {
	for _, nested := range []bool{false, true} {
		for _, panics := range []bool{false, true} {
			t.Run(fmt.Sprintf("nested=%v/panic=%v", nested, panics), func(t *testing.T) {
				var events []string
				exec := newTxTestDB("DB", &events)
				hook := &txTestHook{}
				c := NewClient(exec, postgres.New(), WithHooks(hook))
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				failure := errors.New("callback failed")
				callback := func(context.Context) error {
					cancel()
					if panics {
						panic(failure)
					}
					return failure
				}
				invoke := func(ctx context.Context, opts ...TxOption) {
					t.Helper()
					if panics {
						defer func() {
							if recover() != failure {
								t.Error("original panic was not preserved")
							}
						}()
					}
					if err := c.WithinTx(ctx, callback, opts...); !errors.Is(err, failure) {
						t.Errorf("callback error = %v", err)
					}
				}
				if nested {
					if err := c.WithinTx(ctx, func(outer context.Context) error {
						invoke(outer, WithPropagation(PropagationNested))
						rollbackCtx := exec.sessions[0].ctx
						if rollbackCtx.Err() != nil || rollbackCtx.Done() != nil || rollbackCtx.Value(txTestSpanKey{}) != OpSavepoint {
							t.Fatal("savepoint rollback lost values or retained cancellation")
						}
						return failure
					}); !errors.Is(err, failure) {
						t.Fatal(err)
					}
				} else {
					invoke(ctx)
				}
				rollbackCtx := exec.sessions[0].rollbackCtx
				if rollbackCtx == nil || rollbackCtx.Err() != nil || rollbackCtx.Done() != nil || rollbackCtx.Value(txTestSpanKey{}) != OpTxBegin || !c.InTx(rollbackCtx) {
					t.Fatal("transaction rollback lost values/routing or retained cancellation")
				}
			})
		}
	}
}

func TestWithinTx_OptionsForwardedToBeginner(t *testing.T) {
	var events []string
	exec := newTxTestDB("DB", &events)
	c := NewClient(exec, postgres.New())
	if err := c.WithinTx(t.Context(), func(context.Context) error { return nil }, WithIsolation(sql.LevelSerializable), WithReadOnly()); err != nil {
		t.Fatal(err)
	}
	if err := c.WithinTx(t.Context(), func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(exec.options, []TxOptions{{Isolation: sql.LevelSerializable, ReadOnly: true}, {}}) {
		t.Fatal(exec.options)
	}
}

func TestWithinTx_PropagationNestedStartsTransaction(t *testing.T) {
	var events []string
	exec := newTxTestDB("DB", &events)
	c := NewClient(exec, postgres.New())
	if err := c.WithinTx(t.Context(), func(ctx context.Context) error {
		txTestDelete(t, c, ctx)
		return nil
	}, WithPropagation(PropagationNested)); err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[0] != "DB:BEGIN" || !strings.HasPrefix(events[1], "DB:TX1:DELETE") || events[2] != "DB:TX1:COMMIT" {
		t.Fatal(events)
	}
}

func TestBeginTx_AndInTx(t *testing.T) {
	var events []string
	exec := newTxTestDB("DB", &events)
	c := NewClient(exec, postgres.New())
	session, ctx, err := c.BeginTx(t.Context(), WithIsolation(sql.LevelRepeatableRead), WithReadOnly())
	if err != nil || session == nil || !c.InTx(ctx) || c.InTx(t.Context()) {
		t.Fatalf("BeginTx = %v, %v", session, err)
	}
	txTestDelete(t, c, ctx)
	if resolved, inTx := c.resolveExecutor(ctx); resolved != session || !inTx || len(exec.options) != 1 || exec.options[0] != (TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}) {
		t.Fatal("manual transaction not routed or options not forwarded")
	}
	if err := session.Commit(ctx); err != nil || exec.sessions[0].commits != 1 {
		t.Fatal(err)
	}
}

func TestWithinTx_ErrorCases(t *testing.T) {
	for _, manual := range []bool{false, true} {
		for _, noExecutor := range []bool{false, true} {
			t.Run(fmt.Sprintf("manual=%v/noExecutor=%v", manual, noExecutor), func(t *testing.T) {
				c := NewBuilder(postgres.New())
				if !noExecutor {
					c = NewClient(&writeExec{}, postgres.New())
				}
				var err error
				if manual {
					var session TxSession
					session, _, err = c.BeginTx(t.Context())
					if session != nil {
						t.Fatal("failed begin returned a session")
					}
				} else {
					err = c.WithinTx(t.Context(), func(context.Context) error {
						t.Fatal("invalid executor called callback")
						return nil
					})
				}
				if err == nil || (noExecutor && !errors.Is(err, ErrNoExecutor)) || (!noExecutor && !strings.Contains(err.Error(), "TxBeginner")) {
					t.Fatal(err)
				}
			})
		}
	}
	var events []string
	exec := newTxTestDB("DB", &events)
	c := NewClient(exec, postgres.New())
	if err := c.WithinTx(t.Context(), nil); err == nil || len(events) != 0 {
		t.Fatalf("nil callback = %v, %v", err, events)
	}
	if err := c.WithinTx(t.Context(), func(context.Context) error {
		t.Fatal("invalid propagation called callback")
		return nil
	}, WithPropagation(Propagation(255))); err == nil || len(events) != 0 {
		t.Fatalf("invalid propagation = %v, %v", err, events)
	}
	explicit := c.WithExecutor(&txTestSession{events: &events})
	if err := explicit.WithinTx(t.Context(), func(context.Context) error { return nil }, WithPropagation(PropagationRequiresNew)); err == nil || !strings.Contains(err.Error(), "TxBeginner") {
		t.Fatalf("RequiresNew on TxSession = %v", err)
	}
}

func TestWithinTx_WithSchemaSharesTransactionIdentity(t *testing.T) {
	for _, startOnClone := range []bool{false, true} {
		t.Run(fmt.Sprint("startOnClone=", startOnClone), func(t *testing.T) {
			var events []string
			exec := newTxTestDB("DB", &events)
			root := NewClient(exec, postgres.New())
			clone := root.WithSchema("tenant_1")
			starter, repository := root, clone
			if startOnClone {
				starter, repository = clone, root
			}
			if err := starter.WithinTx(t.Context(), func(ctx context.Context) error {
				if !repository.InTx(ctx) || root.rootID != clone.rootID {
					t.Fatal("schema clone lost transaction identity")
				}
				txTestDelete(t, repository, ctx)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if len(events) != 3 || !strings.HasPrefix(events[1], "DB:TX1:DELETE") {
				t.Fatal(events)
			}
			schema := "tenant_1"
			if startOnClone {
				schema = "auth"
			}
			if !strings.Contains(events[1], `"`+schema+`"."users"`) {
				t.Fatal(events)
			}
		})
	}
}

func TestWithinTx_HookScopeAndFailures(t *testing.T) {
	for _, stage := range []string{"success", "begin", "callback", "rollback", "commit"} {
		t.Run(stage, func(t *testing.T) {
			var events []string
			exec := newTxTestDB("DB", &events)
			hook := &txTestHook{events: &events}
			c := NewClient(exec, postgres.New(), WithHooks(hook)).WithSchema("tenant_1")
			failure, cleanup := errors.New("failure"), errors.New("cleanup failed")
			switch stage {
			case "begin":
				exec.beginErr = failure
			case "rollback":
				exec.rollbackErr = cleanup
			case "commit":
				exec.commitErr = failure
			}
			called := false
			err := c.WithinTx(t.Context(), func(ctx context.Context) error {
				called = true
				if hook.calls[0].after != 0 || ctx.Value(txTestSpanKey{}) != OpTxBegin || exec.beginCtx.Value(txTestSpanKey{}) != OpTxBegin {
					t.Fatal("begin/callback is outside the parent transaction hook")
				}
				txTestDelete(t, c, ctx)
				if stage == "callback" || stage == "rollback" {
					return failure
				}
				return nil
			})
			call := hook.calls[0]
			if call.after != 1 || call.info.Operation != OpTxBegin || !call.info.InTx || call.info.Dialect != "postgresql" || call.info.Schema != "tenant_1" || (stage == "success" && err != nil) || (stage != "success" && (!errors.Is(err, failure) || !errors.Is(call.result.Err, failure))) {
				t.Fatalf("err=%v, hook=%+v", err, call)
			}
			if stage == "rollback" && (!errors.Is(err, cleanup) || !errors.Is(call.result.Err, cleanup)) {
				t.Fatal("rollback error was not joined", err)
			}
			if events[0] != "before:BEGIN" || events[len(events)-1] != "after:BEGIN" || (stage == "begin" && called) {
				t.Fatal(events)
			}
			if stage != "begin" {
				if len(hook.calls) != 2 || hook.calls[1].parent != OpTxBegin || hook.calls[1].after != 1 || !hook.calls[1].info.InTx {
					t.Fatal("query did not inherit the transaction hook context")
				}
				s := exec.sessions[0]
				endCtx := s.commitCtx
				if s.rollbacks > 0 {
					endCtx = s.rollbackCtx
				}
				if endCtx.Value(txTestSpanKey{}) != OpTxBegin || !c.InTx(endCtx) || s.commits+s.rollbacks != 1 {
					t.Fatal("transaction completion escaped the parent hook or ran twice")
				}
			}
		})
	}
}

func TestWithinTx_SavepointDialectsAndFailures(t *testing.T) {
	for _, d := range []dialect.Dialect{postgres.New(), mysql.New(), sqlite.New()} {
		for _, stage := range []string{"success", "savepoint", "callback", "rollback", "release", "panic"} {
			t.Run(d.Name()+"/"+stage, func(t *testing.T) {
				var events []string
				exec := newTxTestDB("DB", &events)
				hook := &txTestHook{}
				c := NewClient(exec, d, WithHooks(hook))
				name := `"sp_1"`
				if d.Name() == "mysql" {
					name = "`sp_1`"
				}
				failure, cleanup := errors.New("failure"), errors.New("cleanup failed")
				switch stage {
				case "savepoint":
					exec.errors["SAVEPOINT "+name] = failure
				case "release":
					exec.errors["RELEASE SAVEPOINT "+name] = failure
				case "rollback", "panic":
					exec.errors["ROLLBACK TO SAVEPOINT "+name] = cleanup
				}
				if err := c.WithinTx(t.Context(), func(ctx context.Context) error {
					called := false
					var nestedErr error
					func() {
						if stage == "panic" {
							defer func() {
								if recover() != failure {
									t.Error("nested panic was replaced by rollback failure")
								}
							}()
						}
						nestedErr = c.WithinTx(ctx, func(spCtx context.Context) error {
							called = true
							if spCtx.Value(txTestSpanKey{}) != OpSavepoint || hook.calls[1].after != 0 || !c.InTx(spCtx) {
								t.Fatal("savepoint callback escaped its hook or transaction")
							}
							if stage == "panic" {
								panic(failure)
							}
							if stage == "callback" || stage == "rollback" {
								return failure
							}
							return nil
						}, WithPropagation(PropagationNested))
					}()
					if stage != "panic" && ((stage == "success" && nestedErr != nil) || (stage != "success" && !errors.Is(nestedErr, failure))) {
						t.Fatal(nestedErr)
					}
					call := hook.calls[1]
					if call.after != 1 || call.info.SQL != "SAVEPOINT "+name || call.info.Operation != OpSavepoint || !call.info.InTx || call.parent != OpTxBegin || (stage == "success" && call.result.Err != nil) || (stage != "success" && call.result.Err == nil) || (stage == "savepoint" && called) {
						t.Fatalf("savepoint hook = %+v", call)
					}
					if stage == "rollback" && (!errors.Is(nestedErr, cleanup) || !errors.Is(call.result.Err, cleanup)) {
						t.Fatal("savepoint rollback error was not joined")
					}
					return nil
				}); err != nil || exec.sessions[0].commits != 1 || exec.sessions[0].rollbacks != 0 {
					t.Fatalf("outer scope = %v, events=%v", err, events)
				}
				want := []string{"DB:BEGIN", "DB:TX1:SAVEPOINT " + name}
				if stage != "savepoint" {
					command := "RELEASE SAVEPOINT "
					if stage == "callback" || stage == "rollback" || stage == "panic" {
						command = "ROLLBACK TO SAVEPOINT "
					}
					want = append(want, "DB:TX1:"+command+name)
				}
				txTestEvents(t, events, append(want, "DB:TX1:COMMIT"))
			})
		}
	}
}

func TestWithinTx_ExplicitSession(t *testing.T) {
	var events []string
	session := &txTestSession{name: "EXTERNAL:", events: &events}
	for _, c := range []*Client{NewClient(session, postgres.New()), NewBuilder(postgres.New()).WithExecutor(session)} {
		if !c.InTx(t.Context()) {
			t.Fatal("explicit session not recognized")
		}
		if err := c.WithinTx(t.Context(), func(ctx context.Context) error {
			txTestDelete(t, c, ctx)
			return c.WithinTx(ctx, func(context.Context) error { return nil }, WithPropagation(PropagationNested))
		}); err != nil || session.commits != 0 || session.rollbacks != 0 {
			t.Fatalf("explicit session ended prematurely: %v", err)
		}
	}
}

func TestWithinTx_ExplicitSessionOverridesContext(t *testing.T) {
	var events []string
	exec := newTxTestDB("DB", &events)
	root := NewClient(exec, postgres.New())
	external := &txTestSession{name: "EXTERNAL:", events: &events}
	pinned := root.WithExecutor(external)
	if err := root.WithinTx(t.Context(), func(ctx context.Context) error {
		for i, c := range []*Client{pinned, pinned.WithSchema("tenant_1")} {
			failure := errors.New("savepoint failed")
			if err := c.WithinTx(ctx, func(spCtx context.Context) error {
				txTestDelete(t, c, spCtx)
				return failure
			}, WithPropagation(PropagationNested)); !errors.Is(err, failure) {
				t.Fatal(err)
			}
			name := fmt.Sprintf(`"sp_%d"`, i+1)
			if events[len(events)-3] != "EXTERNAL:SAVEPOINT "+name || events[len(events)-1] != "EXTERNAL:ROLLBACK TO SAVEPOINT "+name {
				t.Fatal("explicit session lost precedence or reused a savepoint name", events)
			}
		}
		if resolved, _ := root.resolveExecutor(ctx); resolved != exec.sessions[0] {
			t.Fatal("external session changed the outer context")
		}
		txTestDelete(t, root, ctx)
		return nil
	}); err != nil || external.commits != 0 || external.rollbacks != 0 {
		t.Fatalf("explicit transaction ended: %v", err)
	}
}

func TestCtxTx_CopyOnWriteAndConcurrentSavepointSequence(t *testing.T) {
	var events []string
	session := &txTestSession{events: &events}
	outer := &txState{session: session}
	ctx := withCtxTx(t.Context(), 1, outer)
	var wg sync.WaitGroup
	names := make(chan uint64, 32)
	for range cap(names) {
		wg.Go(func() {
			inner := &txState{session: session}
			child := withCtxTx(ctx, 1, inner)
			child = withCtxTx(child, 2, inner)
			if resolved, ok := resolveCtxTx(child, 2); !ok || resolved != session {
				t.Error("child transaction missing")
			}
			names <- outer.spSeq.Add(1)
		})
	}
	wg.Wait()
	close(names)
	seen := make(map[uint64]bool)
	for name := range names {
		if name == 0 || seen[name] {
			t.Fatal("duplicate savepoint sequence", name)
		}
		seen[name] = true
	}
	if resolved, ok := resolveCtxTx(ctx, 1); !ok || resolved != session || ctxTxState(ctx, 1) != outer {
		t.Fatal("outer transaction lost")
	}
	if _, ok := resolveCtxTx(ctx, 2); ok {
		t.Fatal("child map mutated the outer context")
	}
	if _, ok := resolveCtxTx(t.Context(), 1); ok {
		t.Fatal("transaction leaked into the initial context")
	}
}
