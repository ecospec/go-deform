package e2e

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/sqlite"
	deformotel "github.com/ecospec/go-deform/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

type grpBHookRecord struct {
	op   deform.OperationKind
	inTx bool
	sql  string
	rows int64
	err  error
}

type grpBRecordingHook struct {
	mu      sync.Mutex
	records []grpBHookRecord
}

func (h *grpBRecordingHook) Before(ctx context.Context, info *deform.HookInfo) (context.Context, func(deform.HookResult)) {
	op := info.Operation
	inTx := info.InTx
	sqlStr := info.SQL
	h.mu.Lock()
	idx := len(h.records)
	h.records = append(h.records, grpBHookRecord{op: op, inTx: inTx, sql: sqlStr})
	h.mu.Unlock()
	return ctx, func(res deform.HookResult) {
		h.mu.Lock()
		h.records[idx].rows = res.Rows
		h.records[idx].err = res.Err
		h.mu.Unlock()
	}
}

func (h *grpBRecordingHook) snapshot() []grpBHookRecord {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.records)
}

// TestE2E_S40_WithinTxPanicSafetyAndSavepoints tests outer tx panic rollback,
// caught inner savepoint panic rollback preserving outer work, uncaught inner
// savepoint panic unwinding both savepoint and outer tx, and hook panic reporting.
func TestE2E_S40_WithinTxPanicSafetyAndSavepoints(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		hk := &grpBRecordingHook{}
		client := env.NewClient(deform.WithHooks(hk))

		// 1. Outer tx panic propagates and rolls back completely.
		var outerPanic any
		func() {
			defer func() { outerPanic = recover() }()
			_ = client.WithinTx(ctx, func(txCtx context.Context) error {
				if _, err := client.Insert(Tenants).Set(Tenants.Slug, "s40-outer-panic").Set(Tenants.Name, "OuterPanic").Exec(txCtx); err != nil {
					return err
				}
				panic("boom-outer")
			})
		}()
		if outerPanic != "boom-outer" {
			t.Fatalf("outerPanic = %v, want boom-outer", outerPanic)
		}
		cnt, err := env.Client.SelectCol(deform.CountAll()).From(Tenants).Where(Tenants.Slug.Eq("s40-outer-panic")).One(ctx)
		if err != nil || cnt != 0 {
			t.Fatalf("outer panic tenant count = (%d, %v), want 0", cnt, err)
		}

		// 2a. Caught inner savepoint panic rolls back only savepoint; outer commits t1.
		err = client.WithinTx(ctx, func(txCtx context.Context) error {
			if _, err := client.Insert(Tenants).Set(Tenants.Slug, "s40-t1-keep").Set(Tenants.Name, "Keep").Exec(txCtx); err != nil {
				return err
			}
			var innerPanic any
			func() {
				defer func() { innerPanic = recover() }()
				_ = client.WithinTx(txCtx, func(spCtx context.Context) error {
					if _, err := client.Insert(Tenants).Set(Tenants.Slug, "s40-t2-drop").Set(Tenants.Name, "Drop").Exec(spCtx); err != nil {
						return err
					}
					panic("boom-inner-caught")
				}, deform.WithPropagation(deform.PropagationNested))
			}()
			if innerPanic != "boom-inner-caught" {
				return fmt.Errorf("expected boom-inner-caught, got %v", innerPanic)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("caught inner panic tx failed: %v", err)
		}
		keptCnt, err := env.Client.SelectCol(deform.CountAll()).From(Tenants).Where(Tenants.Slug.Eq("s40-t1-keep")).One(ctx)
		if err != nil || keptCnt != 1 {
			t.Fatalf("s40-t1-keep count = (%d, %v), want 1", keptCnt, err)
		}
		dropCnt, err := env.Client.SelectCol(deform.CountAll()).From(Tenants).Where(Tenants.Slug.Eq("s40-t2-drop")).One(ctx)
		if err != nil || dropCnt != 0 {
			t.Fatalf("s40-t2-drop count = (%d, %v), want 0", dropCnt, err)
		}

		// 2b. Uncaught inner savepoint panic unwinds both savepoint and outer tx.
		var uncaught any
		func() {
			defer func() { uncaught = recover() }()
			_ = client.WithinTx(ctx, func(txCtx context.Context) error {
				if _, err := client.Insert(Tenants).Set(Tenants.Slug, "s40-unwind-outer").Set(Tenants.Name, "UnwindOuter").Exec(txCtx); err != nil {
					return err
				}
				return client.WithinTx(txCtx, func(spCtx context.Context) error {
					if _, err := client.Insert(Tenants).Set(Tenants.Slug, "s40-unwind-inner").Set(Tenants.Name, "UnwindInner").Exec(spCtx); err != nil {
						return err
					}
					panic("boom-inner-uncaught")
				}, deform.WithPropagation(deform.PropagationNested))
			})
		}()
		if uncaught != "boom-inner-uncaught" {
			t.Fatalf("uncaught = %v, want boom-inner-uncaught", uncaught)
		}
		unwindCnt, err := env.Client.SelectCol(deform.CountAll()).From(Tenants).
			Where(Tenants.Slug.In("s40-unwind-outer", "s40-unwind-inner")).One(ctx)
		if err != nil || unwindCnt != 0 {
			t.Fatalf("uncaught unwind tenant count = (%d, %v), want 0", unwindCnt, err)
		}

		// Verify custom hook recorded "deform: panic in transaction" errors.
		var panicHookCount int
		for _, rec := range hk.snapshot() {
			if rec.err != nil && strings.Contains(rec.err.Error(), "deform: panic in transaction") {
				panicHookCount++
			}
		}
		if panicHookCount < 3 {
			t.Fatalf("recorded %d panic hook errors, want >= 3 (records=%+v)", panicHookCount, hk.snapshot())
		}
	})
}

// TestE2E_S41_CompileExecReturningAndPreparedWrites tests CompileExec, CompileReturning,
// Prepare/PreparedExec/PreparedQuery lifecycle (outside tx, inside WithinTx, Close/ErrStmtClosed),
// F02 (postgres-pgx StmtPreparer gap), and F03 (prepared-inside-tx stale after commit).
func TestE2E_S41_CompileExecReturningAndPreparedWrites(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s41-t", "S41 Tenant")
		uid := grpBInsertUser(t, env, tid, "u@s41.test", "U41", 100)

		type tenantArg struct {
			Slug string
			Name string
		}
		insExec := deform.MustCompileExec(func(p *deform.Params[tenantArg]) deform.ExecQuery {
			return env.Client.Insert(Tenants).
				SetExpr(Tenants.Slug, deform.Arg(p, func(a tenantArg) string { return a.Slug })).
				SetExpr(Tenants.Name, deform.Arg(p, func(a tenantArg) string { return a.Name }))
		})

		type updArg struct {
			ID    int64
			Delta int64
		}
		var updRet *deform.CompiledQuery[updArg, int64]
		if env.SupportsReturning {
			updRet = deform.MustCompileReturning(func(p *deform.Params[updArg]) *deform.ReturningQuery[int64] {
				return env.Client.Update(Users).
					SetExpr(Users.Balance, Users.Balance.AddExpr(deform.Arg(p, func(a updArg) int64 { return a.Delta }))).
					Where(Users.ID.EqExpr(deform.Arg(p, func(a updArg) int64 { return a.ID }))).
					ReturningCol(Users.Balance)
			})
		} else {
			if _, err := deform.CompileReturning(func(p *deform.Params[updArg]) *deform.ReturningQuery[int64] {
				return env.Client.Update(Users).
					SetExpr(Users.Balance, Users.Balance.AddExpr(deform.Arg(p, func(a updArg) int64 { return a.Delta }))).
					Where(Users.ID.EqExpr(deform.Arg(p, func(a updArg) int64 { return a.ID }))).
					ReturningCol(Users.Balance)
			}); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("mysql CompileReturning err = %v, want ErrUnsupportedByDialect", err)
			}
		}

		// 1. Concurrent CompiledExec execution.
		var wg sync.WaitGroup
		errCh := make(chan error, 4)
		for i := range 4 {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				for attempt := range 10 {
					_, err := insExec.WithClient(env.Client).Exec(ctx, tenantArg{
						Slug: fmt.Sprintf("s41-conc-%d", idx),
						Name: fmt.Sprintf("Conc %d", idx),
					})
					if err == nil {
						return
					}
					if env.IsSQLite() && grpBIsSQLiteBusy(err) {
						time.Sleep(time.Duration(2+attempt) * time.Millisecond)
						continue
					}
					errCh <- err
					return
				}
			}(i)
		}
		wg.Wait()
		close(errCh)
		for err := range errCh {
			t.Fatalf("concurrent CompiledExec failed: %v", err)
		}

		// 2. CompiledReturning execution on PG & SQLite.
		if updRet != nil {
			bal, err := updRet.WithClient(env.Client).One(ctx, updArg{ID: uid, Delta: 50})
			if err != nil || bal != 150 {
				t.Fatalf("CompiledReturning One = (%d, %v), want 150", bal, err)
			}
		}

		// 3. StmtPreparer across ALL 4 targets (including postgres-pgx after F02 fix):
		// Prepare, outside tx, inside WithinTx commit & rollback, Close -> ErrStmtClosed.
		prepExec, err := insExec.WithClient(env.Client).Prepare(ctx)
		if err != nil {
			t.Fatalf("%s Prepare CompiledExec: %v", env.Kind, err)
		}
		defer prepExec.Close()

		if _, err := prepExec.Exec(ctx, tenantArg{Slug: "s41-prep-out", Name: "PrepOut"}); err != nil {
			t.Fatalf("PreparedExec outside tx: %v", err)
		}

		// Inside WithinTx commit.
		if err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			_, err := prepExec.Exec(txCtx, tenantArg{Slug: "s41-prep-commit", Name: "PrepCommit"})
			return err
		}); err != nil {
			t.Fatalf("PreparedExec in tx commit: %v", err)
		}
		// Inside WithinTx rollback.
		errRB := errors.New("rb")
		_ = env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			if _, err := prepExec.Exec(txCtx, tenantArg{Slug: "s41-prep-rb", Name: "PrepRB"}); err != nil {
				return err
			}
			return errRB
		})
		rbCnt, err := env.Client.SelectCol(deform.CountAll()).From(Tenants).Where(Tenants.Slug.Eq("s41-prep-rb")).One(ctx)
		if err != nil || rbCnt != 0 {
			t.Fatalf("rolled-back PreparedExec count = (%d, %v), want 0", rbCnt, err)
		}
		cmCnt, err := env.Client.SelectCol(deform.CountAll()).From(Tenants).Where(Tenants.Slug.Eq("s41-prep-commit")).One(ctx)
		if err != nil || cmCnt != 1 {
			t.Fatalf("committed PreparedExec count = (%d, %v), want 1", cmCnt, err)
		}

		if err := prepExec.Close(); err != nil {
			t.Fatalf("PreparedExec Close: %v", err)
		}
		if _, err := prepExec.Exec(ctx, tenantArg{Slug: "s41-after-close", Name: "Closed"}); !errors.Is(err, deform.ErrStmtClosed) {
			t.Fatalf("PreparedExec after Close err = %v, want ErrStmtClosed", err)
		}

		// 5. PreparedQuery on CompileReturning (postgres-stdlib & sqlite).
		if updRet != nil {
			prepRet, err := updRet.WithClient(env.Client).Prepare(ctx)
			if err != nil {
				t.Fatalf("Prepare CompiledReturning: %v", err)
			}
			defer prepRet.Close()
			if err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
				bal, err := prepRet.One(txCtx, updArg{ID: uid, Delta: 25})
				if err != nil || bal != 175 {
					return fmt.Errorf("prepRet.One = (%d, %w)", bal, err)
				}
				return nil
			}); err != nil {
				t.Fatalf("PreparedReturning in tx: %v", err)
			}
		}

		// 6. F03: Prepare(txCtx) inside WithinTx, commit tx, then Exec after commit -> must return ErrStmtClosed.
		var txScopedPrep *deform.PreparedExec[tenantArg]
		if err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			var err error
			txScopedPrep, err = insExec.WithClient(env.Client).Prepare(txCtx)
			return err
		}); err != nil {
			t.Fatalf("Prepare inside WithinTx: %v", err)
		}
		defer txScopedPrep.Close()
		if _, err := txScopedPrep.Exec(ctx, tenantArg{Slug: "s41-stale-tx-prep", Name: "Stale"}); !errors.Is(err, deform.ErrStmtClosed) {
			t.Fatalf("%s F03: post-commit tx-prepared Exec err = %v, want ErrStmtClosed", env.Kind, err)
		}
	})
}

// TestE2E_S42_DoubleEntryLedgerWorkflow tests concurrent double-entry transfers across
// 4 accounts using deterministic ascending ForUpdate lock ordering on PG & MySQL (and
// SQLite WAL retry on deferred BEGIN upgrade), verifying balance and ledger invariants.
func TestE2E_S42_DoubleEntryLedgerWorkflow(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s42-t", "S42 Tenant")

		var userIDs [4]int64
		for i := range 4 {
			userIDs[i] = grpBInsertUser(t, env, tid, fmt.Sprintf("acct%d@s42.test", i), fmt.Sprintf("Acct%d", i), 10_000)
		}

		const workers = 8
		const transfersPerWorker = 15
		const amount = int64(100)

		var sqliteBusyRetries atomic.Int64
		var wg sync.WaitGroup
		errCh := make(chan error, workers)

		for w := range workers {
			wg.Add(1)
			go func(workerID int) {
				defer wg.Done()
				for step := range transfersPerWorker {
					// Mix opposite pairs (A->B and B->A) across workers to stress deadlock freedom.
					fromIdx := (workerID + step) % 4
					toIdx := (workerID + step + 1) % 4
					if (workerID+step)%2 == 1 {
						fromIdx, toIdx = toIdx, fromIdx
					}
					fromID, toID := userIDs[fromIdx], userIDs[toIdx]
					minID, maxID := min(fromID, toID), max(fromID, toID)
					ref := fmt.Sprintf("xfer-%d-%d", workerID, step)

					var done bool
					for attempt := range 200 {
						err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
							q := env.Client.Select(func(r *deform.Row) struct {
								ID      int64
								Balance int64
							} {
								return struct {
									ID      int64
									Balance int64
								}{r.Get(Users.ID), r.Get(Users.Balance)}
							}).From(Users).
								Where(Users.ID.In(minID, maxID)).
								OrderBy(Users.ID.Asc())
							if env.SupportsRowLocks {
								q = q.ForUpdate()
							}
							rows, err := q.All(txCtx)
							if err != nil {
								return err
							}
							if len(rows) != 2 {
								return fmt.Errorf("expected 2 locked rows, got %d", len(rows))
							}
							var fromBal, toBal int64
							for _, r := range rows {
								if r.ID == fromID {
									fromBal = r.Balance
								} else {
									toBal = r.Balance
								}
							}
							if fromBal < amount {
								return nil
							}
							newFrom := fromBal - amount
							newTo := toBal + amount
							if _, err := env.Client.Update(Users).Set(Users.Balance, newFrom).Where(Users.ID.Eq(fromID)).Exec(txCtx); err != nil {
								return err
							}
							if _, err := env.Client.Update(Users).Set(Users.Balance, newTo).Where(Users.ID.Eq(toID)).Exec(txCtx); err != nil {
								return err
							}
							if _, err := env.Client.Insert(LedgerEntries).
								Set(LedgerEntries.TenantID, tid).
								Set(LedgerEntries.UserID, fromID).
								Set(LedgerEntries.Kind, "debit").
								Set(LedgerEntries.Amount, -amount).
								Set(LedgerEntries.BalanceAfter, newFrom).
								Set(LedgerEntries.Reference, ref).
								Exec(txCtx); err != nil {
								return err
							}
							if _, err := env.Client.Insert(LedgerEntries).
								Set(LedgerEntries.TenantID, tid).
								Set(LedgerEntries.UserID, toID).
								Set(LedgerEntries.Kind, "credit").
								Set(LedgerEntries.Amount, amount).
								Set(LedgerEntries.BalanceAfter, newTo).
								Set(LedgerEntries.Reference, ref).
								Exec(txCtx); err != nil {
								return err
							}
							return nil
						})
						if err == nil {
							done = true
							break
						}
						if env.IsSQLite() && grpBIsSQLiteBusy(err) {
							sqliteBusyRetries.Add(1)
							time.Sleep(time.Duration(2+attempt%6) * time.Millisecond)
							continue
						}
						errCh <- fmt.Errorf("worker %d step %d: %w", workerID, step, err)
						return
					}
					if !done {
						errCh <- fmt.Errorf("worker %d step %d exhausted SQLITE_BUSY retries", workerID, step)
						return
					}
				}
			}(w)
		}
		wg.Wait()
		close(errCh)
		for err := range errCh {
			t.Fatalf("ledger transfer failed: %v", err)
		}
		if env.IsSQLite() {
			t.Logf("sqlite S42 deferred-BEGIN upgrade SQLITE_BUSY retries: %d", sqliteBusyRetries.Load())
		}

		// Verify conservation invariant: SUM(users.balance) == 40_000 and no negative balances.
		type acctRow struct {
			ID      int64
			Balance int64
		}
		accts, err := env.Client.Select(func(r *deform.Row) acctRow {
			return acctRow{r.Get(Users.ID), r.Get(Users.Balance)}
		}).From(Users).Where(Users.TenantID.Eq(tid)).All(ctx)
		if err != nil || len(accts) != 4 {
			t.Fatalf("select accounts = (%d, %v), want 4", len(accts), err)
		}
		var totalBal int64
		for _, a := range accts {
			if a.Balance < 0 {
				t.Fatalf("negative balance on user %d: %d", a.ID, a.Balance)
			}
			totalBal += a.Balance
		}
		if totalBal != 40_000 {
			t.Fatalf("total system balance = %d, want 40000", totalBal)
		}

		// Verify double-entry sum == 0 and per-user ledger reconciliation.
		var ledgerTotal int64
		env.QueryRowRaw(t, `SELECT COALESCE(SUM(amount), 0) FROM ledger_entries`, nil, &ledgerTotal)
		if ledgerTotal != 0 {
			t.Fatalf("double-entry SUM(ledger_entries.amount) = %d, want 0", ledgerTotal)
		}
		for _, a := range accts {
			// CastInt ensures MySQL DECIMAL(65,30) from COALESCE(SUM(...), ?) scans cleanly as int64.
			delta, err := env.Client.SelectCol(deform.CastInt(deform.CoalesceVal(deform.Sum(LedgerEntries.Amount), 0))).
				From(LedgerEntries).
				Where(LedgerEntries.UserID.Eq(a.ID)).
				One(ctx)
			if err != nil {
				t.Fatalf("user %d ledger sum: %v", a.ID, err)
			}
			if a.Balance != 10_000+delta {
				t.Fatalf("user %d balance %d != 10000 + ledger delta %d", a.ID, a.Balance, delta)
			}
		}
	})
}

// TestE2E_S43_EcommerceCheckoutWorkflow tests concurrent atomic stock decrement,
// balance debit, Order + OrderItems + AuditLogs creation, and rollback on injected payment failure.
func TestE2E_S43_EcommerceCheckoutWorkflow(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s43-t", "S43 Tenant")

		var buyers [5]int64
		for i := range 5 {
			buyers[i] = grpBInsertUser(t, env, tid, fmt.Sprintf("buyer%d@s43.test", i), fmt.Sprintf("Buyer%d", i), 1_000)
		}
		var prodID int64
		if env.SupportsReturning {
			var err error
			prodID, err = env.Client.Insert(Products).
				Set(Products.TenantID, tid).
				Set(Products.SKU, "HOT-ITEM").
				Set(Products.Name, "Hot Item").
				Set(Products.Price, 200).
				Set(Products.Stock, 3).
				ReturningCol(Products.ID).
				One(ctx)
			if err != nil {
				t.Fatalf("seed hot product: %v", err)
			}
		} else {
			res, err := env.Client.Insert(Products).
				Set(Products.TenantID, tid).
				Set(Products.SKU, "HOT-ITEM").
				Set(Products.Name, "Hot Item").
				Set(Products.Price, 200).
				Set(Products.Stock, 3).
				Exec(ctx)
			if err != nil {
				t.Fatalf("seed hot product: %v", err)
			}
			prodID, _ = res.LastInsertId()
		}

		errOutOfStock := errors.New("out of stock")
		errPaymentFailed := errors.New("payment gateway declined")

		runCheckout := func(buyerIdx int, failPayment bool) error {
			uid := buyers[buyerIdx]
			for attempt := range 100 {
				err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
					dec := env.Client.Update(Products).
						SetExpr(Products.Stock, Products.Stock.Sub(1)).
						SetExpr(Products.Version, Products.Version.Add(1)).
						Where(Products.ID.Eq(prodID), Products.Stock.Gte(1))
					if env.SupportsReturning {
						if _, err := dec.ReturningCol(Products.Stock).One(txCtx); err != nil {
							if errors.Is(err, deform.ErrNoRows) {
								return errOutOfStock
							}
							return err
						}
					} else {
						res, err := dec.Exec(txCtx)
						if err != nil {
							return err
						}
						if n, _ := res.RowsAffected(); n == 0 {
							return errOutOfStock
						}
					}

					debRes, err := env.Client.Update(Users).
						SetExpr(Users.Balance, Users.Balance.Sub(200)).
						Where(Users.ID.Eq(uid), Users.Balance.Gte(200)).
						Exec(txCtx)
					if err != nil {
						return err
					}
					if n, _ := debRes.RowsAffected(); n != 1 {
						return errors.New("insufficient balance")
					}

					orderNo := fmt.Sprintf("ORD-%d-%d", buyerIdx, attempt)
					var orderID int64
					insOrder := env.Client.Insert(Orders).
						Set(Orders.TenantID, tid).
						Set(Orders.UserID, uid).
						Set(Orders.OrderNo, orderNo).
						Set(Orders.Status, "paid").
						Set(Orders.Total, 200)
					if env.SupportsReturning {
						orderID, err = insOrder.ReturningCol(Orders.ID).One(txCtx)
						if err != nil {
							return err
						}
					} else {
						res, err := insOrder.Exec(txCtx)
						if err != nil {
							return err
						}
						orderID, err = res.LastInsertId()
						if err != nil {
							return err
						}
					}

					if _, err := env.Client.Insert(OrderItems).
						Set(OrderItems.OrderID, orderID).
						Set(OrderItems.ProductID, prodID).
						Set(OrderItems.Quantity, 1).
						Set(OrderItems.UnitPrice, 200).
						Exec(txCtx); err != nil {
						return err
					}
					if _, err := env.Client.Insert(AuditLogs).
						Set(AuditLogs.TenantID, tid).
						Set(AuditLogs.UserID, uid).
						Set(AuditLogs.Action, "checkout").
						Set(AuditLogs.EntityType, "order").
						Set(AuditLogs.EntityID, orderID).
						SetJSON(AuditLogs.Detail, AuditDetail{Actor: orderNo, Reason: "checkout"}).
						Exec(txCtx); err != nil {
						return err
					}

					if failPayment {
						return errPaymentFailed
					}
					return nil
				})
				if env.IsSQLite() && grpBIsSQLiteBusy(err) {
					time.Sleep(time.Duration(2+attempt%5) * time.Millisecond)
					continue
				}
				return err
			}
			return errors.New("exhausted sqlite busy retries")
		}

		// 1. Deterministic payment failure after stock decrement must roll back stock, order, items, audit log.
		if err := runCheckout(4, true); !errors.Is(err, errPaymentFailed) {
			t.Fatalf("injected payment failure checkout err = %v, want errPaymentFailed", err)
		}
		stockAfterFail, err := env.Client.SelectCol(Products.Stock).From(Products).Where(Products.ID.Eq(prodID)).One(ctx)
		if err != nil || stockAfterFail != 3 {
			t.Fatalf("stock after rolled-back payment = (%d, %v), want 3", stockAfterFail, err)
		}

		// 2. Launch 5 concurrent buyers (4 valid, 1 failing payment) for stock=3 -> exact 3 orders!
		var succeeded atomic.Int64
		var wg sync.WaitGroup
		errCh := make(chan error, 5)
		for i := range 5 {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				failPay := idx == 4
				err := runCheckout(idx, failPay)
				switch {
				case err == nil:
					succeeded.Add(1)
				case errors.Is(err, errOutOfStock) || (failPay && errors.Is(err, errPaymentFailed)):
					// Expected rejection.
				default:
					errCh <- fmt.Errorf("buyer %d unexpected err: %w", idx, err)
				}
			}(i)
		}
		wg.Wait()
		close(errCh)
		for err := range errCh {
			t.Fatalf("concurrent checkout error: %v", err)
		}

		finalStock, err := env.Client.SelectCol(Products.Stock).From(Products).Where(Products.ID.Eq(prodID)).One(ctx)
		if err != nil || finalStock != 0 {
			t.Fatalf("finalStock = (%d, %v), want 0", finalStock, err)
		}
		orderCnt, err := env.Client.SelectCol(deform.CountAll()).From(Orders).One(ctx)
		itemCnt, err2 := env.Client.SelectCol(deform.CountAll()).From(OrderItems).One(ctx)
		auditCnt, err3 := env.Client.SelectCol(deform.CountAll()).From(AuditLogs).One(ctx)
		if err != nil || err2 != nil || err3 != nil {
			t.Fatalf("count errs: %v %v %v", err, err2, err3)
		}
		if succeeded.Load() != 3 || orderCnt != 3 || itemCnt != 3 || auditCnt != 3 {
			t.Fatalf("checkout totals: succeeded=%d orders=%d items=%d audits=%d (want all 3)",
				succeeded.Load(), orderCnt, itemCnt, auditCnt)
		}
	})
}

// TestE2E_S44_MultiTenantIsolationAndSchemaModes tests WithSchema across PG schemas,
// MySQL SchemaAsPrefix, SQLite SchemaAsAttached, concurrent tenant queries under -race,
// and tenant-scoped Select/Count/Page/Update/Delete repository helpers.
func TestE2E_S44_MultiTenantIsolationAndSchemaModes(t *testing.T) {
	notesTbl := deform.NewTable(struct {
		deform.Meta `table:"notes"`
		ID          deform.Col[int64]  `db:"id,pk,auto"`
		Body        deform.Col[string] `db:"body"`
	}{})

	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()

		// 1. Per-tenant schema / prefix / attached-DB isolation with shared Table struct.
		var clientA, clientB *deform.Client
		switch env.Kind {
		case TargetPostgresStdlib, TargetPostgresPGX:
			env.ExecRawDDL(t, `CREATE SCHEMA IF NOT EXISTS tenant_a`)
			env.ExecRawDDL(t, `CREATE SCHEMA IF NOT EXISTS tenant_b`)
			t.Cleanup(func() {
				bg, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				for _, q := range []string{`DROP SCHEMA IF EXISTS tenant_a CASCADE`, `DROP SCHEMA IF EXISTS tenant_b CASCADE`} {
					if env.PGXPool != nil {
						_, _ = env.PGXPool.Exec(bg, q)
					} else {
						_, _ = env.SQLDB.ExecContext(bg, q)
					}
				}
			})
			env.ExecRawDDL(t, `CREATE TABLE IF NOT EXISTS tenant_a.notes (id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY, body TEXT NOT NULL)`)
			env.ExecRawDDL(t, `CREATE TABLE IF NOT EXISTS tenant_b.notes (id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY, body TEXT NOT NULL)`)
			clientA = env.Client.WithSchema("tenant_a")
			clientB = env.Client.WithSchema("tenant_b")

		case TargetMySQL:
			env.ExecRawDDL(t, `CREATE TABLE IF NOT EXISTS tenant_a_notes (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, body VARCHAR(255) NOT NULL)`)
			env.ExecRawDDL(t, `CREATE TABLE IF NOT EXISTS tenant_b_notes (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, body VARCHAR(255) NOT NULL)`)
			env.CleanupDropTable(t, "tenant_a_notes")
			env.CleanupDropTable(t, "tenant_b_notes")
			prefClient := env.NewClientWithDialect(mysql.New(mysql.WithSchemaMode(mysql.SchemaAsPrefix)))
			clientA = prefClient.WithSchema("tenant_a")
			clientB = prefClient.WithSchema("tenant_b")

		case TargetSQLite:
			dir := t.TempDir()
			mainPath := filepath.Join(dir, "main.sqlite")
			u := url.URL{Scheme: "file", Path: filepath.ToSlash(mainPath)}
			q := url.Values{}
			q.Add("_pragma", "busy_timeout(5000)")
			u.RawQuery = q.Encode()
			db, err := sql.Open("sqlite", u.String())
			if err != nil {
				t.Fatalf("open sqlite main: %v", err)
			}
			t.Cleanup(func() { _ = db.Close() })
			db.SetMaxOpenConns(1) // ATTACH DATABASE is per-connection in SQLite
			for _, ns := range []string{"tenant_a", "tenant_b"} {
				p := filepath.Join(dir, ns+".sqlite")
				if _, err := db.ExecContext(ctx, fmt.Sprintf(`ATTACH DATABASE '%s' AS %s`, strings.ReplaceAll(p, "'", "''"), ns)); err != nil {
					t.Fatalf("attach %s: %v", ns, err)
				}
				if _, err := db.ExecContext(ctx, fmt.Sprintf(`CREATE TABLE %s.notes (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT NOT NULL)`, ns)); err != nil {
					t.Fatalf("create %s.notes: %v", ns, err)
				}
			}
			attachedClient := deform.NewClient(db, sqlite.New(sqlite.WithSchemaMode(sqlite.SchemaAsAttached)))
			clientA = attachedClient.WithSchema("tenant_a")
			clientB = attachedClient.WithSchema("tenant_b")
		}

		// Write isolated notes into tenant_a and tenant_b, including clientA.WithinTx.
		if err := clientA.WithinTx(ctx, func(txCtx context.Context) error {
			_, err := clientA.Insert(notesTbl).Set(notesTbl.Body, "secret-a").Exec(txCtx)
			return err
		}); err != nil {
			t.Fatalf("clientA WithinTx insert: %v", err)
		}
		if _, err := clientB.Insert(notesTbl).Set(notesTbl.Body, "secret-b").Exec(ctx); err != nil {
			t.Fatalf("clientB insert: %v", err)
		}

		// Concurrent reads under -race from clientA & clientB.
		var wg sync.WaitGroup
		readErr := make(chan error, 8)
		for i := range 4 {
			wg.Add(2)
			go func(iter int) {
				defer wg.Done()
				vals, err := clientA.SelectCol(notesTbl.Body).From(notesTbl).All(ctx)
				if err != nil || len(vals) != 1 || vals[0] != "secret-a" {
					readErr <- fmt.Errorf("clientA #%d = (%v, %v)", iter, vals, err)
				}
			}(i)
			go func(iter int) {
				defer wg.Done()
				vals, err := clientB.SelectCol(notesTbl.Body).From(notesTbl).All(ctx)
				if err != nil || len(vals) != 1 || vals[0] != "secret-b" {
					readErr <- fmt.Errorf("clientB #%d = (%v, %v)", iter, vals, err)
				}
			}(i)
		}
		wg.Wait()
		close(readErr)
		for err := range readErr {
			t.Fatalf("concurrent tenant read mismatch: %v", err)
		}

		// 2. Shared-table tenant_id scoping repository helpers across all 4 targets.
		tA := grpBInsertTenant(t, env, "s44-a", "Tenant A")
		tB := grpBInsertTenant(t, env, "s44-b", "Tenant B")
		grpBInsertUser(t, env, tA, "a1@s44.test", "A1", 100)
		grpBInsertUser(t, env, tA, "a2@s44.test", "A2", 200)
		grpBInsertUser(t, env, tB, "b1@s44.test", "B1", 999)

		scopedSelect := func(tenantID int64) *deform.SelectQuery[string] {
			return env.Client.Select(func(r *deform.Row) string { return r.Get(Users.Email) }).
				From(Users).
				Where(Users.TenantID.Eq(tenantID))
		}
		scopedUpdate := func(tenantID int64) *deform.UpdateQuery {
			return env.Client.Update(Users).Where(Users.TenantID.Eq(tenantID))
		}
		scopedDelete := func(tenantID int64) *deform.DeleteQuery {
			return env.Client.Delete(Users).Where(Users.TenantID.Eq(tenantID))
		}

		cntA, err := scopedSelect(tA).Count(ctx)
		if err != nil || cntA != 2 {
			t.Fatalf("scoped Count(tA) = (%d, %v), want 2", cntA, err)
		}
		pageA, err := scopedSelect(tA).OrderBy(Users.ID.Asc()).Page(ctx, 1, 1)
		if err != nil || pageA.Total != 2 || len(pageA.Items) != 1 || pageA.Items[0] != "a1@s44.test" {
			t.Fatalf("scoped Page(tA) = (%+v, %v)", pageA, err)
		}
		// Scoped update/delete targeting tA must not touch tB's user even when filtering by B's email!
		resUpd, err := scopedUpdate(tA).Set(Users.Status, "locked").Where(Users.Email.Eq("b1@s44.test")).Exec(ctx)
		if err != nil {
			t.Fatalf("cross-tenant scoped update: %v", err)
		}
		if n, _ := resUpd.RowsAffected(); n != 0 {
			t.Fatalf("cross-tenant update touched %d rows, want 0", n)
		}
		resDel, err := scopedDelete(tA).Where(Users.Email.Eq("b1@s44.test")).Exec(ctx)
		if err != nil {
			t.Fatalf("cross-tenant scoped delete: %v", err)
		}
		if n, _ := resDel.RowsAffected(); n != 0 {
			t.Fatalf("cross-tenant delete touched %d rows, want 0", n)
		}
		bStatus, err := env.Client.SelectCol(Users.Status).From(Users).Where(Users.Email.Eq("b1@s44.test")).One(ctx)
		if err != nil || bStatus != "active" {
			t.Fatalf("Tenant B user altered: status=%q err=%v", bStatus, err)
		}
	})
}

// TestE2E_S45_IdempotentWebhookDeduplication tests 8 concurrent webhook deliveries
// using OnConflict(IdempotencyKey).DoNothing() inside WithinTx so only 1 winner credits balance.
func TestE2E_S45_IdempotentWebhookDeduplication(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s45-t", "S45 Tenant")
		uid := grpBInsertUser(t, env, tid, "wh@s45.test", "WebhookUser", 0)

		const goroutines = 8
		const amount = int64(500)
		const idemKey = "wh_evt_123"

		var winners atomic.Int64
		var duplicates atomic.Int64
		var wg sync.WaitGroup
		errCh := make(chan error, goroutines)

		for g := range goroutines {
			wg.Add(1)
			go func(workerID int) {
				defer wg.Done()
				for attempt := range 100 {
					var won bool
					err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
						ins := env.Client.Insert(WebhookEvents).
							Set(WebhookEvents.TenantID, tid).
							Set(WebhookEvents.IdempotencyKey, idemKey).
							Set(WebhookEvents.Provider, "stripe").
							SetJSON(WebhookEvents.Payload, WebhookPayload{EventType: "payment.succeeded", Amount: amount, Ref: "inv_1"}).
							OnConflict(WebhookEvents.IdempotencyKey).
							DoNothing()

						var eventID int64
						if env.SupportsReturning {
							id, err := ins.ReturningCol(WebhookEvents.ID).One(txCtx)
							if errors.Is(err, deform.ErrNoRows) {
								return nil
							}
							if err != nil {
								return err
							}
							eventID = id
						} else {
							res, err := ins.Exec(txCtx)
							if err != nil {
								return err
							}
							n, err := res.RowsAffected()
							if err != nil {
								return err
							}
							if n == 0 {
								return nil
							}
							eventID, err = res.LastInsertId()
							if err != nil {
								return err
							}
						}

						if _, err := env.Client.Update(Users).
							SetExpr(Users.Balance, Users.Balance.Add(amount)).
							Where(Users.ID.Eq(uid)).
							Exec(txCtx); err != nil {
							return err
						}
						if _, err := env.Client.Insert(LedgerEntries).
							Set(LedgerEntries.TenantID, tid).
							Set(LedgerEntries.UserID, uid).
							Set(LedgerEntries.Kind, "webhook_credit").
							Set(LedgerEntries.Amount, amount).
							Set(LedgerEntries.BalanceAfter, amount).
							Set(LedgerEntries.Reference, idemKey).
							Exec(txCtx); err != nil {
							return err
						}
						if _, err := env.Client.Update(WebhookEvents).
							Set(WebhookEvents.Status, "processed").
							Set(WebhookEvents.ProcessedAt, time.Now().UTC().Truncate(time.Microsecond)).
							Where(WebhookEvents.ID.Eq(eventID)).
							Exec(txCtx); err != nil {
							return err
						}
						won = true
						return nil
					})
					if err == nil {
						if won {
							winners.Add(1)
						} else {
							duplicates.Add(1)
						}
						return
					}
					if env.IsSQLite() && grpBIsSQLiteBusy(err) {
						time.Sleep(time.Duration(2+attempt%5) * time.Millisecond)
						continue
					}
					errCh <- fmt.Errorf("goroutine %d: %w", workerID, err)
					return
				}
				errCh <- fmt.Errorf("goroutine %d exhausted retries", workerID)
			}(g)
		}
		wg.Wait()
		close(errCh)
		for err := range errCh {
			t.Fatalf("webhook ingestion error: %v", err)
		}

		if winners.Load() != 1 || duplicates.Load() != goroutines-1 {
			t.Fatalf("winners=%d duplicates=%d, want 1 and %d", winners.Load(), duplicates.Load(), goroutines-1)
		}
		bal, err := env.Client.SelectCol(Users.Balance).From(Users).Where(Users.ID.Eq(uid)).One(ctx)
		if err != nil || bal != amount {
			t.Fatalf("user balance = (%d, %v), want %d", bal, err, amount)
		}
		whStatus, err := env.Client.SelectCol(WebhookEvents.Status).From(WebhookEvents).Where(WebhookEvents.IdempotencyKey.Eq(idemKey)).One(ctx)
		if err != nil || whStatus != "processed" {
			t.Fatalf("webhook status = (%q, %v), want processed", whStatus, err)
		}
		ledgerCnt, err := env.Client.SelectCol(deform.CountAll()).From(LedgerEntries).One(ctx)
		if err != nil || ledgerCnt != 1 {
			t.Fatalf("ledger count = (%d, %v), want 1", ledgerCnt, err)
		}
	})
}

// TestE2E_S46_BulkETLBatchChunkingAndTxSemantics tests BatchSize(250) on 1,500 rows,
// F11 (10,000 rows / 70,000 params > 65,535 without BatchSize vs BatchSize(1000)),
// and partial commit without WithinTx vs full rollback inside WithinTx on mid-batch error.
func TestE2E_S46_BulkETLBatchChunkingAndTxSemantics(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s46-t", "S46 Tenant")

		type prodRow struct {
			SKU   string
			Name  string
			Price int64
			Stock int64
		}
		writeProd := func(p prodRow, w *deform.RowWriter) {
			w.Set(Products.TenantID, tid)
			w.Set(Products.SKU, p.SKU)
			w.Set(Products.Name, p.Name)
			w.Set(Products.Price, p.Price)
			w.Set(Products.Stock, p.Stock)
			w.Set(Products.Weight, 1.25)
			w.Set(Products.Active, true)
		}

		// 1. 1,500 rows with BatchSize(250) inside WithinTx (6 chunks).
		// Also verify multi-chunk ToSQL() error vs ToSQLChunks() returning all 6 chunks.
		etl1500 := make([]prodRow, 1500)
		for i := range etl1500 {
			etl1500[i] = prodRow{SKU: fmt.Sprintf("ETL1500-%04d", i), Name: "Item", Price: 10, Stock: 5}
		}
		batch1500 := env.Client.InsertBatch(Products, etl1500, writeProd).BatchSize(250)
		if _, _, err := batch1500.ToSQL(); err == nil {
			t.Fatalf("expected multi-chunk BatchInsert ToSQL() to return error directing to ToSQLChunks")
		}
		chunks, err := batch1500.ToSQLChunks()
		if err != nil || len(chunks) != 6 {
			t.Fatalf("batch1500.ToSQLChunks() = (len=%d, %v), want (6, nil)", len(chunks), err)
		}
		for i, ch := range chunks {
			if ch.SQL == "" || len(ch.Args) != 250*7 {
				t.Fatalf("chunk %d invalid: sqlLen=%d argsLen=%d, want non-empty and 1750 args", i, len(ch.SQL), len(ch.Args))
			}
		}
		if err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			res, err := batch1500.Exec(txCtx)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n != 1500 {
				return fmt.Errorf("RowsAffected = %d, want 1500", n)
			}
			return nil
		}); err != nil {
			t.Fatalf("ETL 1500 WithinTx failed: %v", err)
		}
		cnt1500, err := env.Client.SelectCol(deform.CountAll()).From(Products).Where(Products.SKU.Like("ETL1500-%")).One(ctx)
		if err != nil || cnt1500 != 1500 {
			t.Fatalf("persisted ETL1500 count = (%d, %v), want 1500", cnt1500, err)
		}

		// 2. F11 Probe: 10,000 rows * 7 params = 70,000 > 65,535.
		// Without BatchSize -> exceeds parameter limit on PG, MySQL (65,535 prepared limit), and SQLite (32,766).
		// With BatchSize(1000) inside WithinTx -> succeeds on all 4 targets.
		etl10k := make([]prodRow, 10_000)
		for i := range etl10k {
			etl10k[i] = prodRow{SKU: fmt.Sprintf("ETL10K-%05d", i), Name: "Bulk", Price: 20, Stock: 1}
		}
		if _, err := env.Client.InsertBatch(Products, etl10k, writeProd).Exec(ctx); err == nil {
			t.Fatalf("%s F11: expected >65535/variable-limit error for unchunked 70,000-param InsertBatch, got nil", env.Kind)
		} else {
			t.Logf("%s F11 observed expected parameter-limit error without BatchSize: %v", env.Kind, err)
		}

		if err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			res, err := env.Client.InsertBatch(Products, etl10k, writeProd).BatchSize(1000).Exec(txCtx)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n != 10_000 {
				return fmt.Errorf("10k RowsAffected = %d, want 10000", n)
			}
			return nil
		}); err != nil {
			t.Fatalf("ETL 10k with BatchSize(1000) failed: %v", err)
		}
		cnt10k, err := env.Client.SelectCol(deform.CountAll()).From(Products).Where(Products.SKU.Like("ETL10K-%")).One(ctx)
		if err != nil || cnt10k != 10_000 {
			t.Fatalf("persisted ETL10K count = (%d, %v), want 10000", cnt10k, err)
		}

		// 3. Mid-batch duplicate error (3 chunks of 3 rows; chunk 2 repeats SKU from chunk 1).
		mkDupBatch := func(prefix string) []prodRow {
			return []prodRow{
				{SKU: prefix + "-1", Name: "A", Price: 1, Stock: 1},
				{SKU: prefix + "-2", Name: "B", Price: 1, Stock: 1},
				{SKU: prefix + "-3", Name: "C", Price: 1, Stock: 1},
				{SKU: prefix + "-4", Name: "D", Price: 1, Stock: 1},
				{SKU: prefix + "-1", Name: "DUP", Price: 1, Stock: 1}, // fails chunk 2!
				{SKU: prefix + "-6", Name: "F", Price: 1, Stock: 1},
				{SKU: prefix + "-7", Name: "G", Price: 1, Stock: 1},
			}
		}

		// 3a. Without WithinTx: F11 partial commit leaves chunk 1 (3 rows) persisted!
		if _, err := env.Client.InsertBatch(Products, mkDupBatch("PARTIAL"), writeProd).BatchSize(3).Exec(ctx); err == nil {
			t.Fatalf("expected duplicate SKU error in chunk 2")
		}
		partialCnt, err := env.Client.SelectCol(deform.CountAll()).From(Products).Where(Products.SKU.Like("PARTIAL-%")).One(ctx)
		if err != nil || partialCnt != 3 {
			t.Fatalf("non-tx mid-batch failure persisted %d rows, want 3 (chunk 1 partial commit)", partialCnt)
		}

		// 3b. Inside WithinTx: chunk 2 failure rolls back chunk 1 -> 0 rows persisted!
		if err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			_, err := env.Client.InsertBatch(Products, mkDupBatch("ATOMIC"), writeProd).BatchSize(3).Exec(txCtx)
			return err
		}); err == nil {
			t.Fatalf("expected tx duplicate SKU error in chunk 2")
		}
		atomicCnt, err := env.Client.SelectCol(deform.CountAll()).From(Products).Where(Products.SKU.Like("ATOMIC-%")).One(ctx)
		if err != nil || atomicCnt != 0 {
			t.Fatalf("tx mid-batch failure persisted %d rows, want 0", atomicCnt)
		}
	})
}

// TestE2E_S47_ContextTimeoutAndCancelMidTx tests mid-query context deadline cancellation
// and mid-transaction cancellation verifying context.WithoutCancel rollback safety.
func TestE2E_S47_ContextTimeoutAndCancelMidTx(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()

		// 1. Mid-query deadline timeout (~150ms, must abort well before 2s).
		timeoutCtx, cancelTimeout := context.WithTimeout(ctx, 150*time.Millisecond)
		defer cancelTimeout()
		start := time.Now()
		var qErr error
		switch {
		case env.IsPostgres():
			_, qErr = env.Client.SelectCol(deform.Raw[string]("pg_sleep(2)::text")).One(timeoutCtx)
		case env.IsMySQL():
			_, qErr = env.Client.SelectCol(deform.Raw[int64]("SLEEP(2)")).One(timeoutCtx)
		case env.IsSQLite():
			// Heavy recursive CTE (1..20_000_000) takes seconds if uninterrupted.
			rct := deform.NewRecursiveCTE("heavy")
			nCol := rct.AnchorColAs(deform.Val(int64(1)), "n")
			cte := rct.AnchorFrom(Tenants).UnionAll(func(step *deform.RecursiveStep) *deform.SubQuery {
				step.Next(nCol, nCol.Add(1))
				return step.From(rct).Where(nCol.Lt(20_000_000))
			})
			// Ensure Tenants has 1 anchor row for the recursive CTE.
			grpBInsertTenant(t, env, "s47-anchor", "Anchor")
			_, qErr = env.Client.With(cte).SelectCol(deform.Sum(nCol)).From(cte).One(timeoutCtx)
		}
		elapsed := time.Since(start)
		if qErr == nil {
			t.Fatalf("%s slow query unexpectedly succeeded under 150ms timeout", env.Kind)
		}
		if elapsed > 1800*time.Millisecond {
			t.Fatalf("%s slow query took %v, expected prompt cancellation (~150ms)", env.Kind, elapsed)
		}
		t.Logf("%s mid-query timeout aborted in %v with err: %v", env.Kind, elapsed, qErr)

		// 2. Mid-transaction cancel: insert row, cancel tx parent context, fail next query,
		// verify rollback executes via context.WithoutCancel leaving 0 dirty rows and healthy pool.
		parentCtx, cancelParent := context.WithCancel(ctx)
		defer cancelParent()
		txErr := env.Client.WithinTx(parentCtx, func(txCtx context.Context) error {
			if _, err := env.Client.Insert(Tenants).
				Set(Tenants.Slug, "s47-pre-cancel").
				Set(Tenants.Name, "PreCancel").
				Exec(txCtx); err != nil {
				return err
			}
			cancelParent()
			_, err := env.Client.SelectCol(Tenants.ID).From(Tenants).All(txCtx)
			return err
		})
		if txErr == nil {
			t.Fatalf("expected error after cancelling parent ctx mid-tx")
		}

		// Verify with fresh context that row was rolled back and pool is healthy.
		freshCtx, cancelFresh := context.WithTimeout(ctx, 2*time.Second)
		defer cancelFresh()
		cnt, err := env.Client.SelectCol(deform.CountAll()).From(Tenants).Where(Tenants.Slug.Eq("s47-pre-cancel")).One(freshCtx)
		if err != nil || cnt != 0 {
			t.Fatalf("post-cancel rollback check = (%d, %v), want (0, nil)", cnt, err)
		}
	})
}

// TestE2E_S48_TimezoneAndMicrosecondPrecision tests UTC/non-UTC time.Time roundtrips
// with 6-digit microsecond precision, range queries, and F18 SQLite CURRENT_TIMESTAMP
// vs Go time.Time chronological comparison.
func TestE2E_S48_TimezoneAndMicrosecondPrecision(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s48-t", "S48 Tenant")

		tsUTC := time.Date(2026, 12, 4, 9, 31, 45, 123456000, time.UTC)
		loc := time.FixedZone("UTC+8", 8*3600)
		tsLocal := tsUTC.In(loc)

		u1ID := grpBInsertUser(t, env, tid, "ts1@s48.test", "TS1", 0)
		u2ID := grpBInsertUser(t, env, tid, "ts2@s48.test", "TS2", 0)
		if _, err := env.Client.Update(Users).Set(Users.UpdatedAt, tsUTC).Set(Users.CreatedAt, tsUTC).Where(Users.ID.Eq(u1ID)).Exec(ctx); err != nil {
			t.Fatalf("set u1 timestamps: %v", err)
		}
		if _, err := env.Client.Update(Users).Set(Users.UpdatedAt, tsLocal).Set(Users.CreatedAt, tsLocal).Where(Users.ID.Eq(u2ID)).Exec(ctx); err != nil {
			t.Fatalf("set u2 timestamps: %v", err)
		}

		got1, err := env.Client.SelectCol(Users.UpdatedAt).From(Users).Where(Users.ID.Eq(u1ID)).One(ctx)
		if err != nil {
			t.Fatalf("read u1 UpdatedAt: %v", err)
		}
		if !got1.UTC().Equal(tsUTC) || got1.Nanosecond() != 123456000 {
			t.Fatalf("u1 UpdatedAt = %v (ns=%d), want %v (ns=123456000)", got1.UTC(), got1.Nanosecond(), tsUTC)
		}

		// F18 Probe 1: Non-UTC FixedZone("UTC+8") time.Time roundtrip and Between range query.
		t.Run("F18_non_utc_time_roundtrip_and_between", func(t *testing.T) {
			got2, err := env.Client.SelectCol(Users.UpdatedAt).From(Users).Where(Users.ID.Eq(u2ID)).One(ctx)
			if err != nil {
				var rawU2 string
				if env.IsSQLite() {
					env.QueryRowRaw(t, `SELECT CAST(updated_at AS TEXT) FROM users WHERE id = ?`, []any{u2ID}, &rawU2)
				}
				t.Errorf("%s F18: read u2 (UTC+8) UpdatedAt failed: %v (raw=%q)", env.Kind, err, rawU2)
			} else if !got2.UTC().Equal(tsUTC) || got2.Nanosecond() != 123456000 {
				t.Errorf("%s u2 UpdatedAt = %v (ns=%d), want %v (ns=123456000)", env.Kind, got2.UTC(), got2.Nanosecond(), tsUTC)
			}

			matchedIDs, err := env.Client.SelectCol(Users.ID).
				From(Users).
				Where(Users.UpdatedAt.Between(tsUTC.Add(-time.Millisecond), tsUTC.Add(time.Millisecond))).
				OrderBy(Users.ID.Asc()).
				All(ctx)
			if err != nil || len(matchedIDs) != 2 || matchedIDs[0] != u1ID || matchedIDs[1] != u2ID {
				t.Errorf("%s F18: Between range matched = (%v, %v), want [%d %d]", env.Kind, matchedIDs, err, u1ID, u2ID)
			}
		})

		// F18 Probe: Insert User 3 omitting CreatedAt (DB DEFAULT CURRENT_TIMESTAMP) and compare
		// chronologically using Go time.Time bounds (pastTS < User 3.CreatedAt < futureTS).
		t.Run("F18_default_current_timestamp_vs_go_time_comparison", func(t *testing.T) {
			beforeInsert := time.Now().UTC().Add(-10 * time.Second)
			u3ID := grpBInsertUser(t, env, tid, "ts3-default@s48.test", "TS3Default", 0)
			afterInsert := time.Now().UTC().Add(10 * time.Second)

			// Verify stored CreatedAt reads back within [beforeInsert, afterInsert].
			gotDefaultAt, err := env.Client.SelectCol(Users.CreatedAt).From(Users).Where(Users.ID.Eq(u3ID)).One(ctx)
			if err != nil {
				t.Fatalf("read u3 default CreatedAt: %v", err)
			}
			if gotDefaultAt.Before(beforeInsert) || gotDefaultAt.After(afterInsert) {
				t.Errorf("%s u3 default CreatedAt %v outside [%v, %v]", env.Kind, gotDefaultAt, beforeInsert, afterInsert)
			}

			// SQL WHERE comparison: User 3 (default CURRENT_TIMESTAMP) must match Gt(beforeInsert) AND Lt(afterInsert)!
			foundIDs, err := env.Client.SelectCol(Users.ID).
				From(Users).
				Where(Users.ID.Eq(u3ID), Users.CreatedAt.Gt(beforeInsert), Users.CreatedAt.Lt(afterInsert)).
				All(ctx)
			if err != nil {
				t.Fatalf("query u3 CreatedAt bounds: %v", err)
			}
			if len(foundIDs) != 1 || foundIDs[0] != u3ID {
				var rawStr string
				if env.IsSQLite() {
					env.QueryRowRaw(t, `SELECT CAST(created_at AS TEXT) FROM users WHERE id = ?`, []any{u3ID}, &rawStr)
				}
				t.Errorf("%s F18: CreatedAt BETWEEN Go time.Time bounds missed DEFAULT CURRENT_TIMESTAMP row u3=%d (got=%v, raw=%q, before=%v, after=%v)",
					env.Kind, u3ID, foundIDs, rawStr, beforeInsert, afterInsert)
			}
		})
	})
}

// TestE2E_S49_HooksAndOTelOnWritesChunksAndTx tests custom Hook + deformotel.NewHook
// across WithinTx, chunked InsertBatch, failed PropagationNested savepoint, rollback,
// and manual BeginTx Commit/Rollback (documenting F17 WithinTx vs BeginTx hook asymmetry).
func TestE2E_S49_HooksAndOTelOnWritesChunksAndTx(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()

		sr := tracetest.NewInMemoryExporter()
		tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(sr))
		t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
		mr := sdkmetric.NewManualReader()
		mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(mr))
		t.Cleanup(func() { _ = mp.Shutdown(context.Background()) })

		recHook := &grpBRecordingHook{}
		otelHook := deformotel.NewHook(
			deformotel.WithTracerProvider(tp),
			deformotel.WithMeterProvider(mp),
			deformotel.WithDBQueryText(true),
			deformotel.WithAttributes(attribute.String("e2e.scenario", "S49")),
		)
		client := env.NewClient(deform.WithHooks(recHook, otelHook))

		// Seed 1 tenant outside instrumented tx for FK setup, or inside an initial tx.
		tid := grpBInsertTenant(t, env, "s49-base", "S49 Base")
		grpBInsertUser(t, env, tid, "dup@s49.test", "DupBase", 0)

		// 1. WithinTx with single Insert, 3-chunk InsertBatch(5, BatchSize 2), failed savepoint, and outer rollback.
		errOuterRB := errors.New("outer-rb-s49")
		err := client.WithinTx(ctx, func(txCtx context.Context) error {
			if _, err := client.Insert(Tenants).
				Set(Tenants.Slug, "s49-secret-slug").
				Set(Tenants.Name, "SecretName").
				Exec(txCtx); err != nil {
				return err
			}
			emails := []string{"b1@s49.test", "b2@s49.test", "b3@s49.test", "b4@s49.test", "b5@s49.test"}
			if _, err := client.InsertBatch(Users, emails, func(em string, w *deform.RowWriter) {
				w.Set(Users.TenantID, tid)
				w.Set(Users.Email, em)
				w.Set(Users.Name, "BatchS49")
			}).BatchSize(2).Exec(txCtx); err != nil {
				return err
			}
			spErr := client.WithinTx(txCtx, func(spCtx context.Context) error {
				_, err := client.Insert(Users).
					Set(Users.TenantID, tid).
					Set(Users.Email, "dup@s49.test").
					Set(Users.Name, "DupAttempt").
					Exec(spCtx)
				return err
			}, deform.WithPropagation(deform.PropagationNested))
			if spErr == nil {
				return errors.New("expected duplicate error in savepoint")
			}
			return errOuterRB
		})
		if !errors.Is(err, errOuterRB) {
			t.Fatalf("WithinTx err = %v, want errOuterRB", err)
		}

		// 2. Manual BeginTx -> Update -> Commit, and BeginTx -> Delete -> Rollback.
		tx1, txCtx1, err := client.BeginTx(ctx)
		if err != nil {
			t.Fatalf("BeginTx 1: %v", err)
		}
		if _, err := client.Update(Users).Set(Users.Name, "UpdatedS49").Where(Users.Email.Eq("dup@s49.test")).Exec(txCtx1); err != nil {
			_ = tx1.Rollback(txCtx1)
			t.Fatalf("Update in BeginTx 1: %v", err)
		}
		if err := tx1.Commit(txCtx1); err != nil {
			t.Fatalf("Commit tx1: %v", err)
		}

		tx2, txCtx2, err := client.BeginTx(ctx)
		if err != nil {
			t.Fatalf("BeginTx 2: %v", err)
		}
		if _, err := client.Delete(Users).Where(Users.Email.Eq("dup@s49.test")).Exec(txCtx2); err != nil {
			_ = tx2.Rollback(txCtx2)
			t.Fatalf("Delete in BeginTx 2: %v", err)
		}
		if err := tx2.Rollback(txCtx2); err != nil {
			t.Fatalf("Rollback tx2: %v", err)
		}

		// Verify custom hook recorded exact operation sequence.
		recs := recHook.snapshot()
		// Expected ops:
		// WithinTx: OpTxBegin, OpInsert (tenants), OpInsert x3 (batch chunks), OpSavepoint, OpInsert (dup err)
		// BeginTx1: OpTxBegin, OpUpdate, OpTxCommit
		// BeginTx2: OpTxBegin, OpDelete, OpTxRollback
		var ops []deform.OperationKind
		for _, r := range recs {
			ops = append(ops, r.op)
		}
		wantOps := []deform.OperationKind{
			deform.OpTxBegin,
			deform.OpInsert,
			deform.OpInsert, deform.OpInsert, deform.OpInsert,
			deform.OpSavepoint,
			deform.OpInsert,
			deform.OpTxBegin,
			deform.OpUpdate,
			deform.OpTxCommit,
			deform.OpTxBegin,
			deform.OpDelete,
			deform.OpTxRollback,
		}
		if !slices.Equal(ops, wantOps) {
			t.Fatalf("recorded hook ops = %v, want %v (F17: WithinTx omits OpTxCommit/OpTxRollback)", ops, wantOps)
		}
		// Verify InTx == true on all DML hooks and batch chunk row counts (2, 2, 1).
		if recs[1].inTx != true || recs[2].rows != 2 || recs[3].rows != 2 || recs[4].rows != 1 {
			t.Fatalf("unexpected chunk hook metrics: %+v", recs[1:5])
		}
		if recs[5].op != deform.OpSavepoint || recs[5].err == nil {
			t.Fatalf("expected failed OpSavepoint hook, got %+v", recs[5])
		}
		if recs[0].op != deform.OpTxBegin || !errors.Is(recs[0].err, errOuterRB) {
			t.Fatalf("expected outer OpTxBegin hook errOuterRB, got %+v", recs[0])
		}

		// Verify OTel spans and zero leaked bound arguments.
		spans := sr.GetSpans()
		if len(spans) != len(wantOps) {
			t.Fatalf("exported %d spans, want %d", len(spans), len(wantOps))
		}
		var sawErrorSpan, sawQueryText bool
		for _, sp := range spans {
			if sp.Status.Code == codes.Error {
				sawErrorSpan = true
			}
			for _, attr := range sp.Attributes {
				if attr.Key == "db.query.text" {
					sawQueryText = true
				}
				valStr := attr.Value.AsString()
				if strings.Contains(valStr, "s49-secret-slug") || strings.Contains(valStr, "SecretName") || strings.Contains(valStr, "b1@s49.test") {
					t.Fatalf("PII/bound arg leaked in span attribute %s=%q", attr.Key, valStr)
				}
			}
		}
		if !sawErrorSpan || !sawQueryText {
			t.Fatalf("sawErrorSpan=%v sawQueryText=%v, want both true", sawErrorSpan, sawQueryText)
		}

		var rm metricdata.ResourceMetrics
		if err := mr.Collect(ctx, &rm); err != nil {
			t.Fatalf("collect OTel metrics: %v", err)
		}
		if len(rm.ScopeMetrics) == 0 {
			t.Fatalf("expected recorded OTel metrics, got 0 ScopeMetrics")
		}
	})
}

// TestE2E_S50_ZeroRowDMLReturningAndManualBeginTxEdges tests 0-row Update/Delete,
// Returning.One ErrNoRows vs All empty slice, and post-Commit/post-Rollback BeginTx context guard.
func TestE2E_S50_ZeroRowDMLReturningAndManualBeginTxEdges(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()

		// 1. 0-row Update and Delete via Exec.
		resUpd, err := env.Client.Update(Users).Set(Users.Name, "ghost").Where(Users.ID.Eq(999999)).Exec(ctx)
		if err != nil {
			t.Fatalf("0-row Update Exec: %v", err)
		}
		if n, _ := resUpd.RowsAffected(); n != 0 {
			t.Fatalf("0-row Update RowsAffected = %d, want 0", n)
		}
		resDel, err := env.Client.Delete(Users).Where(Users.ID.Eq(999999)).Exec(ctx)
		if err != nil {
			t.Fatalf("0-row Delete Exec: %v", err)
		}
		if n, _ := resDel.RowsAffected(); n != 0 {
			t.Fatalf("0-row Delete RowsAffected = %d, want 0", n)
		}

		// 2. 0-row Returning.One -> ErrNoRows (+ sql.ErrNoRows) and Returning.All -> empty slice.
		updRet := env.Client.Update(Users).Set(Users.Name, "ghost").Where(Users.ID.Eq(999999)).ReturningCol(Users.ID)
		delRet := env.Client.Delete(Users).Where(Users.ID.Eq(999999)).ReturningCol(Users.ID)
		if env.SupportsReturning {
			if _, err := updRet.One(ctx); !errors.Is(err, deform.ErrNoRows) || !errors.Is(err, sql.ErrNoRows) {
				t.Fatalf("0-row Update Returning.One err = %v, want ErrNoRows/sql.ErrNoRows", err)
			}
			gotUpdAll, err := updRet.All(ctx)
			if err != nil || len(gotUpdAll) != 0 {
				t.Fatalf("0-row Update Returning.All = (%v, %v), want empty", gotUpdAll, err)
			}
			if _, err := delRet.One(ctx); !errors.Is(err, deform.ErrNoRows) || !errors.Is(err, sql.ErrNoRows) {
				t.Fatalf("0-row Delete Returning.One err = %v, want ErrNoRows/sql.ErrNoRows", err)
			}
			gotDelAll, err := delRet.All(ctx)
			if err != nil || len(gotDelAll) != 0 {
				t.Fatalf("0-row Delete Returning.All = (%v, %v), want empty", gotDelAll, err)
			}
		} else {
			if _, err := updRet.One(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("mysql Update Returning.One err = %v, want ErrUnsupportedByDialect", err)
			}
			if _, err := delRet.All(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("mysql Delete Returning.All err = %v, want ErrUnsupportedByDialect", err)
			}
		}

		// 3. Manual BeginTx: using txCtx after Commit or Rollback must return error and NOT hit base pool.
		tx, txCtx, err := env.Client.BeginTx(ctx)
		if err != nil {
			t.Fatalf("BeginTx: %v", err)
		}
		if err := tx.Commit(txCtx); err != nil {
			t.Fatalf("Commit: %v", err)
		}
		if _, err := env.Client.Insert(Tenants).Set(Tenants.Slug, "s50-after-commit").Set(Tenants.Name, "AfterCommit").Exec(txCtx); err == nil {
			t.Fatalf("expected error executing query on committed txCtx, got nil")
		}
		cnt, err := env.Client.SelectCol(deform.CountAll()).From(Tenants).Where(Tenants.Slug.Eq("s50-after-commit")).One(ctx)
		if err != nil || cnt != 0 {
			t.Fatalf("query on committed txCtx leaked onto base pool: cnt=%d err=%v", cnt, err)
		}

		tx2, txCtx2, err := env.Client.BeginTx(ctx)
		if err != nil {
			t.Fatalf("BeginTx 2: %v", err)
		}
		if err := tx2.Rollback(txCtx2); err != nil {
			t.Fatalf("Rollback 2: %v", err)
		}
		if _, err := env.Client.Insert(Tenants).Set(Tenants.Slug, "s50-after-rb").Set(Tenants.Name, "AfterRB").Exec(txCtx2); err == nil {
			t.Fatalf("expected error executing query on rolled-back txCtx, got nil")
		}
	})
}

// TestE2E_S51_DataTypeBoundariesAndStrictMode tests MaxInt64/MinInt64 roundtrip,
// IEEE-754 NaN/Inf across PG/MySQL/SQLite, NUL bytes in strings, and MySQL STRICT_TRANS_TABLES.
func TestE2E_S51_DataTypeBoundariesAndStrictMode(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := grpBInsertTenant(t, env, "s51-t", "S51 Tenant")
		uid := grpBInsertUser(t, env, tid, "u@s51.test", "User51", 0)

		// 1. int64 extremes: MaxInt64 and MinInt64 exact roundtrip across all 4 targets.
		if _, err := env.Client.Insert(Products).
			Set(Products.TenantID, tid).
			Set(Products.SKU, "MAXINT").
			Set(Products.Name, "MaxInt").
			Set(Products.Price, math.MaxInt64).
			Exec(ctx); err != nil {
			t.Fatalf("insert MaxInt64: %v", err)
		}
		gotMax, err := env.Client.SelectCol(Products.Price).From(Products).Where(Products.SKU.Eq("MAXINT")).One(ctx)
		if err != nil || gotMax != math.MaxInt64 {
			t.Fatalf("MaxInt64 roundtrip = (%d, %v), want %d", gotMax, err, int64(math.MaxInt64))
		}

		if _, err := env.Client.Insert(LedgerEntries).
			Set(LedgerEntries.TenantID, tid).
			Set(LedgerEntries.UserID, uid).
			Set(LedgerEntries.Kind, "min_test").
			Set(LedgerEntries.Amount, math.MinInt64).
			Set(LedgerEntries.BalanceAfter, 0).
			Exec(ctx); err != nil {
			t.Fatalf("insert MinInt64: %v", err)
		}
		gotMin, err := env.Client.SelectCol(LedgerEntries.Amount).From(LedgerEntries).Where(LedgerEntries.Kind.Eq("min_test")).One(ctx)
		if err != nil || gotMin != math.MinInt64 {
			t.Fatalf("MinInt64 roundtrip = (%d, %v), want %d", gotMin, err, int64(math.MinInt64))
		}

		// 2. float64 NaN and +Inf across dialects.
		nanUID := grpBInsertUser(t, env, tid, "nan@s51.test", "NaN", 0)
		infUID := grpBInsertUser(t, env, tid, "inf@s51.test", "Inf", 0)
		_, nanErr := env.Client.Update(Users).Set(Users.Score, math.NaN()).Where(Users.ID.Eq(nanUID)).Exec(ctx)
		_, infErr := env.Client.Update(Users).Set(Users.Score, math.Inf(1)).Where(Users.ID.Eq(infUID)).Exec(ctx)

		switch {
		case env.IsPostgres():
			if nanErr != nil || infErr != nil {
				t.Fatalf("pg float NaN/Inf failed: nanErr=%v infErr=%v", nanErr, infErr)
			}
			gotNaN, err := env.Client.SelectCol(Users.Score).From(Users).Where(Users.ID.Eq(nanUID)).One(ctx)
			if err != nil || !math.IsNaN(gotNaN) {
				t.Fatalf("pg NaN roundtrip = (%v, %v), want NaN", gotNaN, err)
			}
			gotInf, err := env.Client.SelectCol(Users.Score).From(Users).Where(Users.ID.Eq(infUID)).One(ctx)
			if err != nil || !math.IsInf(gotInf, 1) {
				t.Fatalf("pg +Inf roundtrip = (%v, %v), want +Inf", gotInf, err)
			}
		case env.IsMySQL():
			if nanErr == nil || infErr == nil {
				t.Fatalf("mysql expected error for IEEE NaN/Inf: nanErr=%v infErr=%v", nanErr, infErr)
			}
		case env.IsSQLite():
			if nanErr != nil || infErr != nil {
				t.Fatalf("sqlite float NaN/Inf failed: nanErr=%v infErr=%v", nanErr, infErr)
			}
			// SQLite converts NaN to SQL NULL per SQLite spec and stores +Inf.
			gotNaNPtr, err := env.Client.Select(func(r *deform.Row) *float64 { return r.GetPtr(Users.Score) }).
				From(Users).Where(Users.ID.Eq(nanUID)).One(ctx)
			if err != nil || gotNaNPtr != nil {
				t.Fatalf("sqlite NaN stored as = (%v, %v), want SQL NULL (nil)", gotNaNPtr, err)
			}
			gotInf, err := env.Client.SelectCol(Users.Score).From(Users).Where(Users.ID.Eq(infUID)).One(ctx)
			if err != nil || !math.IsInf(gotInf, 1) {
				t.Fatalf("sqlite +Inf roundtrip = (%v, %v), want +Inf", gotInf, err)
			}
		}

		// 3. NUL byte in string value.
		_, nulErr := env.Client.Insert(Users).
			Set(Users.TenantID, tid).
			Set(Users.Email, "nul@s51.test").
			Set(Users.Name, "abc\x00def").
			Exec(ctx)
		if env.IsPostgres() {
			if nulErr == nil {
				t.Fatalf("postgres expected error for NUL byte in UTF-8 text")
			}
		} else if nulErr == nil {
			gotNul, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.Email.Eq("nul@s51.test")).One(ctx)
			if err != nil {
				t.Fatalf("read back NUL byte user: %v", err)
			}
			t.Logf("%s NUL byte storage observed: %q (len=%d)", env.Kind, gotNul, len(gotNul))
		}

		// 4. MySQL strict SQL mode: >64 chars in VARCHAR(64) tenants.plan must error (no silent truncation).
		if env.IsMySQL() {
			longPlan := strings.Repeat("x", 300)
			if _, err := env.Client.Insert(Tenants).
				Set(Tenants.Slug, "s51-long-plan").
				Set(Tenants.Name, "StrictCheck").
				Set(Tenants.Plan, longPlan).
				Exec(ctx); err == nil {
				t.Fatalf("mysql expected strict-mode error for 300-char plan in VARCHAR(64), got nil")
			}
		}
	})
}

// TestE2E_S52_ReservedKeywordsAndQuotedIdentifiers creates a live table named "order"
// with SQL reserved keyword columns ("group", "select", "from") and dialect-specific
// embedded quote characters in column names, exercising full Insert/Select/Update/Delete.
func TestE2E_S52_ReservedKeywordsAndQuotedIdentifiers(t *testing.T) {
	tblDouble := deform.NewTable(struct {
		deform.Meta `table:"order"`
		ID          deform.Col[int64]  `db:"id,pk,auto"`
		Group       deform.Col[string] `db:"group"`
		Select      deform.Col[int64]  `db:"select"`
		From        deform.Col[string] `db:"from"`
		Embedded    deform.Col[string] "db:\"col\\\"q\""
	}{})
	tblBacktick := deform.NewTable(struct {
		deform.Meta `table:"order"`
		ID          deform.Col[int64]  `db:"id,pk,auto"`
		Group       deform.Col[string] `db:"group"`
		Select      deform.Col[int64]  `db:"select"`
		From        deform.Col[string] `db:"from"`
		Embedded    deform.Col[string] "db:\"col`q\""
	}{})

	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		env.CleanupDropTable(t, "order")

		if env.IsMySQL() {
			env.ExecRawDDL(t, "CREATE TABLE `order` ("+
				"`id` BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, "+
				"`group` VARCHAR(64) NOT NULL, "+
				"`select` BIGINT NOT NULL, "+
				"`from` VARCHAR(64) NOT NULL, "+
				"`col``q` VARCHAR(64) NOT NULL"+
				") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci")

			if _, err := env.Client.Insert(tblBacktick).
				Set(tblBacktick.Group, "g1").
				Set(tblBacktick.Select, 42).
				Set(tblBacktick.From, "origin").
				Set(tblBacktick.Embedded, "quoted-bt").
				Exec(ctx); err != nil {
				t.Fatalf("mysql reserved-ident Insert: %v", err)
			}

			type view struct {
				Where string
				Sum   int64
				Emb   string
			}
			got, err := env.Client.Select(func(r *deform.Row) view {
				return view{
					Where: r.Get(tblBacktick.Group.As("where")),
					Sum:   r.Get(deform.Sum(tblBacktick.Select)),
					Emb:   r.Get(tblBacktick.Embedded),
				}
			}).From(tblBacktick).
				GroupBy(tblBacktick.Group, tblBacktick.Embedded).
				OrderBy(tblBacktick.Group.Asc()).
				One(ctx)
			if err != nil || got.Where != "g1" || got.Sum != 42 || got.Emb != "quoted-bt" {
				t.Fatalf("mysql reserved-ident Select = (%+v, %v)", got, err)
			}

			if _, err := env.Client.Update(tblBacktick).
				Set(tblBacktick.Select, 99).
				Set(tblBacktick.Embedded, "updated-bt").
				Where(tblBacktick.Group.Eq("g1"), tblBacktick.From.Eq("origin")).
				Exec(ctx); err != nil {
				t.Fatalf("mysql reserved-ident Update: %v", err)
			}
			gotAfter, err := env.Client.Select2(tblBacktick.Select, tblBacktick.Embedded).
				From(tblBacktick).Where(tblBacktick.Group.Eq("g1")).One(ctx)
			if err != nil || gotAfter.V1 != 99 || gotAfter.V2 != "updated-bt" {
				t.Fatalf("mysql after Update = (%+v, %v)", gotAfter, err)
			}
			if _, err := env.Client.Delete(tblBacktick).Where(tblBacktick.Group.Eq("g1")).Exec(ctx); err != nil {
				t.Fatalf("mysql reserved-ident Delete: %v", err)
			}
			return
		}

		// Postgres and SQLite (double-quote identifiers including embedded `"`).
		if env.IsPostgres() {
			env.ExecRawDDL(t, `CREATE TABLE "order" (
				"id" BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
				"group" TEXT NOT NULL,
				"select" BIGINT NOT NULL,
				"from" TEXT NOT NULL,
				"col""q" TEXT NOT NULL
			)`)
		} else {
			env.ExecRawDDL(t, `CREATE TABLE "order" (
				"id" INTEGER PRIMARY KEY AUTOINCREMENT,
				"group" TEXT NOT NULL,
				"select" INTEGER NOT NULL,
				"from" TEXT NOT NULL,
				"col""q" TEXT NOT NULL
			)`)
		}

		id, err := env.Client.Insert(tblDouble).
			Set(tblDouble.Group, "g1").
			Set(tblDouble.Select, 42).
			Set(tblDouble.From, "origin").
			Set(tblDouble.Embedded, "quoted-dq").
			ReturningCol(tblDouble.ID).
			One(ctx)
		if err != nil || id != 1 {
			t.Fatalf("%s reserved-ident Insert Returning = (%d, %v)", env.Kind, id, err)
		}

		type view struct {
			Where string
			Sum   int64
			Emb   string
		}
		got, err := env.Client.Select(func(r *deform.Row) view {
			return view{
				Where: r.Get(tblDouble.Group.As("where")),
				Sum:   r.Get(deform.Sum(tblDouble.Select)),
				Emb:   r.Get(tblDouble.Embedded),
			}
		}).From(tblDouble).
			GroupBy(tblDouble.Group, tblDouble.Embedded).
			OrderBy(tblDouble.Group.Asc()).
			One(ctx)
		if err != nil || got.Where != "g1" || got.Sum != 42 || got.Emb != "quoted-dq" {
			t.Fatalf("%s reserved-ident Select = (%+v, %v)", env.Kind, got, err)
		}

		updEmb, err := env.Client.Update(tblDouble).
			Set(tblDouble.Select, 99).
			Set(tblDouble.Embedded, "updated-dq").
			Where(tblDouble.Group.Eq("g1"), tblDouble.From.Eq("origin")).
			ReturningCol(tblDouble.Embedded).
			One(ctx)
		if err != nil || updEmb != "updated-dq" {
			t.Fatalf("%s reserved-ident Update Returning = (%q, %v)", env.Kind, updEmb, err)
		}
		delID, err := env.Client.Delete(tblDouble).
			Where(tblDouble.ID.Eq(id)).
			ReturningCol(tblDouble.ID).
			One(ctx)
		if err != nil || delID != id {
			t.Fatalf("%s reserved-ident Delete Returning = (%d, %v)", env.Kind, delID, err)
		}
	})
}
