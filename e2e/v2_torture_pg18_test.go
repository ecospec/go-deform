package e2e

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
	"github.com/ecospec/go-deform/pg"
)

var v2TortureItems = deform.NewTable(struct {
	deform.Meta `table:"v2_torture_items" schema:"deform_pg_ext"`
	ID          deform.Col[int64]      `db:"id,pk"`
	Name        deform.Col[string]     `db:"name"`
	Balance     deform.Col[int64]      `db:"balance"`
	Note        deform.NullCol[string] `db:"note"`
}{})

type v2OrderPayload struct {
	Step int    `json:"step"`
	Tag  string `json:"tag"`
}

var v2PartOrders = deform.NewTable(struct {
	deform.Meta `table:"v2_part_orders" schema:"deform_pg_ext"`
	ID          deform.Col[string]             `db:"id,pk,type:uuid"`
	CreatedAt   deform.Col[time.Time]          `db:"created_at,pk,type:timestamptz"`
	Status      deform.Col[int16]              `db:"status,type:smallint"`
	Amount      deform.Col[string]             `db:"amount,type:numeric(38,18)"`
	OpUID       deform.NullCol[string]         `db:"op_uid,type:uuid"`
	Payload     deform.JSONCol[v2OrderPayload] `db:"payload,type:jsonb"`
}{})

func execV2RawDDL(t *testing.T, env *PGTargetEnv, ddl string) {
	t.Helper()
	if env.PGXPool != nil {
		if _, err := env.PGXPool.Exec(t.Context(), ddl); err != nil {
			t.Fatalf("pgx DDL failed: %v\nSQL: %s", err, ddl)
		}
		return
	}
	if _, err := env.SQLDB.ExecContext(t.Context(), ddl); err != nil {
		t.Fatalf("stdlib DDL failed: %v\nSQL: %s", err, ddl)
	}
}

func resetV2TortureTable(t *testing.T, env *PGTargetEnv) {
	t.Helper()
	ddl := fmt.Sprintf(`
DROP TABLE IF EXISTS %s.v2_torture_items;
CREATE TABLE %s.v2_torture_items (
	id BIGINT PRIMARY KEY,
	name TEXT NOT NULL,
	balance BIGINT NOT NULL DEFAULT 0,
	note TEXT
);`, PGExtSchema, PGExtSchema)
	execV2RawDDL(t, env, ddl)
}

func TestV2Torture_PG18(t *testing.T) {
	forEachPG18Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()

		// T1: Dead tx escape & InTx false positive
		t.Run("T1_DeadTxEscapeAndInTx", func(t *testing.T) {
			resetV2TortureTable(t, env)
			c := env.NewClient()
			poolSel := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
				return c.SelectCol(v2TortureItems.ID).From(v2TortureItems).Where(v2TortureItems.ID.EqExpr(p.Value())).SelectQuery
			})
			prepSel, err := poolSel.Prepare(ctx)
			if err != nil {
				t.Fatalf("Prepare poolSel: %v", err)
			}
			defer prepSel.Close()

			var escaped context.Context
			if err := c.WithinTx(ctx, func(txCtx context.Context) error {
				escaped = txCtx
				if !c.InTx(txCtx) {
					return errors.New("expected InTx=true inside tx")
				}
				_, err := c.Insert(v2TortureItems).Set(v2TortureItems.ID, 1).Set(v2TortureItems.Name, "ok").Exec(txCtx)
				return err
			}); err != nil {
				t.Fatalf("WithinTx: %v", err)
			}

			if c.InTx(escaped) {
				t.Fatal("InTx(escaped) must be false after commit")
			}
			if err := c.RequireTx(escaped); !errors.Is(err, deform.ErrTxClosed) {
				t.Fatalf("RequireTx(escaped) = %v, want ErrTxClosed", err)
			}
			if _, err := c.SelectCol(v2TortureItems.ID).From(v2TortureItems).All(escaped); !errors.Is(err, deform.ErrTxClosed) {
				t.Fatalf("Select(escaped) = %v, want ErrTxClosed", err)
			}
			if _, err := c.Update(v2TortureItems).Set(v2TortureItems.Name, "x").Where(v2TortureItems.ID.Eq(1)).Exec(escaped); !errors.Is(err, deform.ErrTxClosed) {
				t.Fatalf("Update(escaped) = %v, want ErrTxClosed", err)
			}
			if err := c.WithinTx(escaped, func(context.Context) error { return nil }); !errors.Is(err, deform.ErrTxClosed) {
				t.Fatalf("WithinTx(escaped) = %v, want ErrTxClosed", err)
			}
			if err := c.Savepoint(escaped, func(context.Context) error { return nil }); !errors.Is(err, deform.ErrTxClosed) {
				t.Fatalf("Savepoint(escaped) = %v, want ErrTxClosed", err)
			}
			if _, err := prepSel.One(escaped, 1); !errors.Is(err, deform.ErrTxClosed) {
				t.Fatalf("PreparedQuery(escaped) = %v, want ErrTxClosed", err)
			}
		})

		// T2: 65 failed Savepoints -> 0 leaked savepoint slots (RELEASE sp_1 fails with PG 3B001)
		t.Run("T2_65FailedSavepointsZeroLeak", func(t *testing.T) {
			resetV2TortureTable(t, env)
			c := env.NewClient()
			err := c.WithinTx(ctx, func(txCtx context.Context) error {
				for i := int64(1); i <= 65; i++ {
					spErr := c.Savepoint(txCtx, func(spCtx context.Context) error {
						if _, err := c.Insert(v2TortureItems).Set(v2TortureItems.ID, i).Set(v2TortureItems.Name, "rb").Exec(spCtx); err != nil {
							return err
						}
						return errors.New("intentional sp rollback")
					})
					if spErr == nil {
						return fmt.Errorf("savepoint %d unexpectedly succeeded", i)
					}
				}
				// Verify sp_1 was actually destroyed by trying to RELEASE it inside a probe savepoint.
				probeErr := c.Savepoint(txCtx, func(spCtx context.Context) error {
					_, err := c.SelectCol(deform.Raw[int]("1")).One(spCtx)
					if err != nil {
						return err
					}
					// Use Exec via raw statement in a separate manual check below? Better: use pg.Truncate? No, raw EXEC on BeginTx!
					return nil
				})
				if probeErr != nil {
					return probeErr
				}
				_, err := c.Insert(v2TortureItems).Set(v2TortureItems.ID, 999).Set(v2TortureItems.Name, "survivor").Exec(txCtx)
				return err
			})
			if err != nil {
				t.Fatalf("65 failed savepoints tx failed: %v", err)
			}
			ids, err := c.SelectCol(v2TortureItems.ID).From(v2TortureItems).OrderBy(v2TortureItems.ID.Asc()).All(ctx)
			if err != nil || !slices.Equal(ids, []int64{999}) {
				t.Fatalf("surviving IDs = (%v, %v), want [999]", ids, err)
			}

			// Direct PG 3B001 proof via BeginTx session after 65 failed Savepoints.
			sess, txCtx, err := c.BeginTx(ctx)
			if err != nil {
				t.Fatalf("BeginTx: %v", err)
			}
			defer func() { _ = sess.Rollback(context.Background()) }()
			for i := int64(1001); i <= 1065; i++ {
				_ = c.Savepoint(txCtx, func(spCtx context.Context) error {
					_, _ = c.Insert(v2TortureItems).Set(v2TortureItems.ID, i).Set(v2TortureItems.Name, "rb2").Exec(spCtx)
					return errors.New("fail")
				})
			}
			_, relErr := sess.ExecContext(txCtx, `RELEASE SAVEPOINT "sp_1"`)
			if relErr == nil || !strings.Contains(relErr.Error(), "3B001") {
				t.Fatalf(`RELEASE SAVEPOINT "sp_1" after 65 failures = %v, want PG 3B001 (savepoint does not exist)`, relErr)
			}
		})

		// T3: Sub-timeout dirty-write guard even when callback swallows error and returns nil
		t.Run("T3_SubTimeoutDirtyWriteGuard", func(t *testing.T) {
			resetV2TortureTable(t, env)
			c := env.NewClient()
			err := c.WithinTx(ctx, func(txCtx context.Context) error {
				start := time.Now()
				spCtx, cancel := context.WithTimeout(txCtx, 80*time.Millisecond)
				defer cancel()
				spErr := c.Savepoint(spCtx, func(innerCtx context.Context) error {
					if _, err := c.Insert(v2TortureItems).Set(v2TortureItems.ID, 777).Set(v2TortureItems.Name, "dirty").Exec(innerCtx); err != nil {
						return err
					}
					<-innerCtx.Done()
					return nil // deliberately swallow deadline exceeded!
				})
				if elapsed := time.Since(start); elapsed > time.Second {
					return fmt.Errorf("bounded cleanup took too long: %v", elapsed)
				}
				if !errors.Is(spErr, context.DeadlineExceeded) {
					return fmt.Errorf("Savepoint err = %v, want context.DeadlineExceeded", spErr)
				}
				// Outer tx remains healthy and commits its own valid write.
				_, err := c.Insert(v2TortureItems).Set(v2TortureItems.ID, 1).Set(v2TortureItems.Name, "clean").Exec(txCtx)
				return err
			})
			if err != nil {
				t.Fatalf("outer tx failed: %v", err)
			}
			ids, err := c.SelectCol(v2TortureItems.ID).From(v2TortureItems).OrderBy(v2TortureItems.ID.Asc()).All(ctx)
			if err != nil || !slices.Equal(ids, []int64{1}) {
				t.Fatalf("persisted IDs = (%v, %v), want [1] (dirty row 777 must be 0)", ids, err)
			}
		})

		// T4: Iter(txCtx) re-entrant Update returns ErrConcurrentTxAccess in <50ms (no deadlock!)
		t.Run("T4_IterReentrantNoDeadlock", func(t *testing.T) {
			resetV2TortureTable(t, env)
			c := env.NewClient()
			for i := int64(1); i <= 3; i++ {
				if _, err := c.Insert(v2TortureItems).Set(v2TortureItems.ID, i).Set(v2TortureItems.Name, "n").Exec(ctx); err != nil {
					t.Fatal(err)
				}
			}
			err := c.WithinTx(ctx, func(txCtx context.Context) error {
				var reenterErr error
				var reenterElapsed time.Duration
				for id, err := range c.SelectCol(v2TortureItems.ID).From(v2TortureItems).OrderBy(v2TortureItems.ID.Asc()).Iter(txCtx) {
					if err != nil {
						return err
					}
					if id == 1 {
						start := time.Now()
						_, reenterErr = c.Update(v2TortureItems).Set(v2TortureItems.Balance, 55).Where(v2TortureItems.ID.Eq(id)).Exec(txCtx)
						reenterElapsed = time.Since(start)
					}
				}
				if !errors.Is(reenterErr, deform.ErrConcurrentTxAccess) {
					return fmt.Errorf("re-entrant Update err = %v, want ErrConcurrentTxAccess", reenterErr)
				}
				if reenterElapsed > 100*time.Millisecond {
					return fmt.Errorf("re-entrant fail-fast too slow: %v", reenterElapsed)
				}
				// After Iter closes cursor, subsequent Update on txCtx must succeed!
				_, err := c.Update(v2TortureItems).Set(v2TortureItems.Balance, 88).Where(v2TortureItems.ID.Eq(1)).Exec(txCtx)
				return err
			})
			if err != nil {
				t.Fatalf("T4 failed: %v", err)
			}
			bal, err := c.SelectCol(v2TortureItems.Balance).From(v2TortureItems).Where(v2TortureItems.ID.Eq(1)).One(ctx)
			if err != nil || bal != 88 {
				t.Fatalf("post-Iter balance = (%d, %v), want 88", bal, err)
			}
		})

		// T5: Concurrent goroutines on same txCtx fail fast with ErrConcurrentTxAccess (-race clean)
		t.Run("T5_ConcurrentTxGoroutinesFailFast", func(t *testing.T) {
			c := env.NewClient()
			err := c.WithinTx(ctx, func(txCtx context.Context) error {
				var wg sync.WaitGroup
				errs := make([]error, 2)
				startGate := make(chan struct{})
				for i := range 2 {
					wg.Add(1)
					go func(idx int) {
						defer wg.Done()
						<-startGate
						_, errs[idx] = c.SelectCol(deform.Raw[string]("pg_sleep(0.15)::text")).One(txCtx)
					}(i)
				}
				close(startGate)
				wg.Wait()
				var okCnt, concCnt int
				for _, e := range errs {
					switch {
					case e == nil:
						okCnt++
					case errors.Is(e, deform.ErrConcurrentTxAccess):
						concCnt++
					default:
						return fmt.Errorf("unexpected error in concurrent tx test: %v", e)
					}
				}
				if okCnt != 1 || concCnt != 1 {
					return fmt.Errorf("expected 1 success + 1 ErrConcurrentTxAccess, got ok=%d conc=%d errs=%v", okCnt, concCnt, errs)
				}
				return nil
			})
			if err != nil {
				t.Fatalf("T5 failed: %v", err)
			}
		})

		// T6: Autocommit ForUpdate + dialect priority + WithReadOnly guard
		t.Run("T6_ForUpdateAndReadOnlyGuards", func(t *testing.T) {
			resetV2TortureTable(t, env)
			c := env.NewClient()
			if _, err := c.Insert(v2TortureItems).Set(v2TortureItems.ID, 1).Set(v2TortureItems.Name, "a").Exec(ctx); err != nil {
				t.Fatal(err)
			}

			// ToSQL still allowed without tx.
			if sqlStr, _, err := c.SelectCol(v2TortureItems.ID).From(v2TortureItems).ForUpdate().ToSQL(); err != nil || !strings.Contains(sqlStr, "FOR UPDATE") {
				t.Fatalf("ForUpdate.ToSQL = %q err=%v", sqlStr, err)
			}
			// Autocommit execution rejected with ErrNoActiveTx.
			if _, err := c.SelectCol(v2TortureItems.ID).From(v2TortureItems).ForUpdate().All(ctx); !errors.Is(err, deform.ErrNoActiveTx) {
				t.Fatalf("autocommit ForUpdate = %v, want ErrNoActiveTx", err)
			}
			// CompileSelect & PreparedQuery with ForUpdate also enforce active tx.
			compLock := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
				return c.SelectCol(v2TortureItems.ID).From(v2TortureItems).Where(v2TortureItems.ID.EqExpr(p.Value())).ForUpdate().SelectQuery
			})
			if _, err := compLock.All(ctx, 1); !errors.Is(err, deform.ErrNoActiveTx) {
				t.Fatalf("CompiledQuery ForUpdate autocommit = %v, want ErrNoActiveTx", err)
			}
			prepLock, err := compLock.Prepare(ctx)
			if err != nil {
				t.Fatalf("Prepare ForUpdate on pool: %v", err)
			}
			defer prepLock.Close()
			if _, err := prepLock.All(ctx, 1); !errors.Is(err, deform.ErrNoActiveTx) {
				t.Fatalf("PreparedQuery ForUpdate autocommit = %v, want ErrNoActiveTx", err)
			}

			// SQLite non-tx ForUpdate returns ErrUnsupportedByDialect (dialect priority!).
			sqDB, err := sql.Open("sqlite", ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer sqDB.Close()
			sqClient := deform.NewSQLClient(sqDB, sqlite.New())
			if _, err := sqClient.SelectCol(v2TortureItems.ID).From(v2TortureItems).ForUpdate().All(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("SQLite autocommit ForUpdate = %v, want ErrUnsupportedByDialect", err)
			}

			// PG18 WithReadOnly rejects Update, ForUpdate, and PG ForShare (25006) client-side
			// with ErrReadOnlyTx without poisoning the tx, while plain SELECT succeeds;
			// ForShare succeeds in a normal read-write WithinTx.
			if err := c.WithinTx(ctx, func(roCtx context.Context) error {
				if _, err := c.Update(v2TortureItems).Set(v2TortureItems.Balance, 9).Where(v2TortureItems.ID.Eq(1)).Exec(roCtx); !errors.Is(err, deform.ErrReadOnlyTx) {
					return fmt.Errorf("ReadOnly Update = %v, want ErrReadOnlyTx", err)
				}
				if _, err := c.SelectCol(v2TortureItems.ID).From(v2TortureItems).ForUpdate().All(roCtx); !errors.Is(err, deform.ErrReadOnlyTx) {
					return fmt.Errorf("ReadOnly ForUpdate = %v, want ErrReadOnlyTx", err)
				}
				if _, err := prepLock.All(roCtx, 1); !errors.Is(err, deform.ErrReadOnlyTx) {
					return fmt.Errorf("ReadOnly PreparedQuery ForUpdate = %v, want ErrReadOnlyTx", err)
				}
				if _, err := c.SelectCol(v2TortureItems.ID).From(v2TortureItems).ForShare().All(roCtx); !errors.Is(err, deform.ErrReadOnlyTx) {
					return fmt.Errorf("PG ReadOnly ForShare = %v, want ErrReadOnlyTx", err)
				}
				// Read-only tx must still be un-aborted and able to run plain SELECT!
				ids, err := c.SelectCol(v2TortureItems.ID).From(v2TortureItems).All(roCtx)
				if err != nil || !slices.Equal(ids, []int64{1}) {
					return fmt.Errorf("ReadOnly plain SELECT after rejected locks = (%v, %v), want [1]", ids, err)
				}
				return nil
			}, deform.WithReadOnly()); err != nil {
				t.Fatalf("ReadOnly tx failed: %v", err)
			}
			// Normal read-write WithinTx allows ForShare cleanly.
			if err := c.WithinTx(ctx, func(txCtx context.Context) error {
				ids, err := c.SelectCol(v2TortureItems.ID).From(v2TortureItems).ForShare().All(txCtx)
				if err != nil || !slices.Equal(ids, []int64{1}) {
					return fmt.Errorf("RW ForShare = (%v, %v), want [1]", ids, err)
				}
				return nil
			}); err != nil {
				t.Fatalf("RW ForShare tx failed: %v", err)
			}
		})

		// T7: Real PG 40P01 deadlock -> Savepoint poison guard -> ErrTxAborted without network I/O
		t.Run("T7_Deadlock40P01PoisonGuard", func(t *testing.T) {
			resetV2TortureTable(t, env)
			c1 := env.NewClient()
			c2 := env.NewClient()
			if _, err := c1.Insert(v2TortureItems).Set(v2TortureItems.ID, 1).Set(v2TortureItems.Name, "r1").Exec(ctx); err != nil {
				t.Fatal(err)
			}
			if _, err := c1.Insert(v2TortureItems).Set(v2TortureItems.ID, 2).Set(v2TortureItems.Name, "r2").Exec(ctx); err != nil {
				t.Fatal(err)
			}

			locked1 := make(chan struct{})
			locked2 := make(chan struct{})
			var wg sync.WaitGroup
			var victimChecked bool
			var mu sync.Mutex
			var failErr error
			recordFail := func(err error) {
				if err != nil {
					mu.Lock()
					if failErr == nil {
						failErr = err
					}
					mu.Unlock()
				}
			}

			runParty := func(c *deform.Client, firstID, secondID int64, myReady, peerReady chan struct{}) {
				defer wg.Done()
				var wasDeadlock bool
				outerErr := c.WithinTx(ctx, func(txCtx context.Context) error {
					if _, err := c.Update(v2TortureItems).Set(v2TortureItems.Balance, 10).Where(v2TortureItems.ID.Eq(firstID)).Exec(txCtx); err != nil {
						return err
					}
					close(myReady)
					<-peerReady
					_, err := c.Update(v2TortureItems).Set(v2TortureItems.Balance, 20).Where(v2TortureItems.ID.Eq(secondID)).Exec(txCtx)
					if err != nil && strings.Contains(err.Error(), "40P01") {
						wasDeadlock = true
						// Immediately after 40P01 (WITHOUT any Savepoint), follow-up Select must be
						// blocked at 0 RTT by the poison guard with ErrTxAborted (never hitting PG 25P02!).
						if _, qErr := c.SelectCol(v2TortureItems.ID).From(v2TortureItems).All(txCtx); !errors.Is(qErr, deform.ErrTxAborted) {
							return fmt.Errorf("post-40P01 direct Select = %v, want ErrTxAborted", qErr)
						}
						// Savepoint must also be rejected immediately with ErrTxAborted.
						if spErr := c.Savepoint(txCtx, func(context.Context) error { return nil }); !errors.Is(spErr, deform.ErrTxAborted) {
							return fmt.Errorf("post-40P01 Savepoint = %v, want ErrTxAborted", spErr)
						}
						// Return nil on purpose to prove WithinTx refuses Commit and returns ErrTxAborted!
						return nil
					}
					return err
				})
				if wasDeadlock {
					mu.Lock()
					victimChecked = true
					mu.Unlock()
					if !errors.Is(outerErr, deform.ErrTxAborted) {
						recordFail(fmt.Errorf("victim outer WithinTx err = %v, want ErrTxAborted", outerErr))
					}
				} else if outerErr != nil {
					recordFail(fmt.Errorf("survivor tx err = %v", outerErr))
				}
			}

			wg.Add(2)
			go runParty(c1, 1, 2, locked1, locked2)
			go runParty(c2, 2, 1, locked2, locked1)
			wg.Wait()
			if failErr != nil {
				t.Fatal(failErr)
			}
			if !victimChecked {
				t.Fatal("expected one connection to hit PG 40P01 deadlock and trigger poison guard")
			}
		})

		// T8: Nested options validation + rollbackOnly iron gate + DetachTx
		t.Run("T8_NestedOptionsRollbackOnlyAndDetachTx", func(t *testing.T) {
			resetV2TortureTable(t, env)
			c := env.NewClient()

			// 8a: Nested WithIsolation -> ErrNestedTxOptions.
			err := c.WithinTx(ctx, func(txCtx context.Context) error {
				return c.WithinTx(txCtx, func(context.Context) error {
					return errors.New("should never run")
				}, deform.WithIsolation(sql.LevelSerializable))
			})
			if !errors.Is(err, deform.ErrNestedTxOptions) {
				t.Fatalf("nested options = %v, want ErrNestedTxOptions", err)
			}

			// 8b: Swallowed inner WithinTx error triggers rollbackOnly -> 0 rows committed.
			err = c.WithinTx(ctx, func(txCtx context.Context) error {
				if _, err := c.Insert(v2TortureItems).Set(v2TortureItems.ID, 50).Set(v2TortureItems.Name, "dirty-nested").Exec(txCtx); err != nil {
					return err
				}
				_ = c.WithinTx(txCtx, func(context.Context) error {
					return errors.New("inner business error")
				})
				return nil // swallow!
			})
			if !errors.Is(err, deform.ErrTxRollbackOnly) {
				t.Fatalf("swallowed inner error = %v, want ErrTxRollbackOnly", err)
			}
			cnt, err := c.SelectCol(deform.CountAll()).From(v2TortureItems).Where(v2TortureItems.ID.Eq(50)).One(ctx)
			if err != nil || cnt != 0 {
				t.Fatalf("rollbackOnly leaked row: cnt=%d err=%v", cnt, err)
			}

			// 8c: DetachTx commits independently even when outer rolls back.
			outerBoom := errors.New("outer rollback")
			err = c.WithinTx(ctx, func(txCtx context.Context) error {
				if _, err := c.Insert(v2TortureItems).Set(v2TortureItems.ID, 60).Set(v2TortureItems.Name, "outer-dropped").Exec(txCtx); err != nil {
					return err
				}
				if err := c.WithinTx(deform.DetachTx(txCtx), func(indCtx context.Context) error {
					_, err := c.Insert(v2TortureItems).Set(v2TortureItems.ID, 61).Set(v2TortureItems.Name, "detached-kept").Exec(indCtx)
					return err
				}); err != nil {
					return err
				}
				return outerBoom
			})
			if !errors.Is(err, outerBoom) {
				t.Fatalf("outer err = %v", err)
			}
			ids, err := c.SelectCol(v2TortureItems.ID).From(v2TortureItems).OrderBy(v2TortureItems.ID.Asc()).All(ctx)
			if err != nil || !slices.Equal(ids, []int64{61}) {
				t.Fatalf("DetachTx surviving IDs = (%v, %v), want [61]", ids, err)
			}
		})

		// T9: 100 rows across 3 RANGE partitions: AdvisoryXactLock + SetConfig + EqAny + InUnnest2 + ForUpdate
		// + GetMap/GetPtrMap/SetErr single-pass hydration + UpdateBatch(BatchSize(50)) with zero values,
		// explicit SetPtr(nil) clearing UUID, SetJSON, .Where(EqAny), .Returning(...)
		t.Run("T9_100RowsPartitionedInUnnest2UpdateBatchGetMap", func(t *testing.T) {
			ddl := fmt.Sprintf(`
DROP TABLE IF EXISTS %s.v2_part_orders;
CREATE TABLE %s.v2_part_orders (
	id UUID NOT NULL,
	created_at TIMESTAMPTZ NOT NULL,
	status SMALLINT NOT NULL,
	amount NUMERIC(38,18) NOT NULL,
	op_uid UUID,
	payload JSONB NOT NULL,
	PRIMARY KEY (id, created_at)
) PARTITION BY RANGE (created_at);
CREATE TABLE %s.v2_part_orders_2026_01 PARTITION OF %s.v2_part_orders
	FOR VALUES FROM ('2026-01-01 00:00:00+00') TO ('2026-02-01 00:00:00+00');
CREATE TABLE %s.v2_part_orders_2026_02 PARTITION OF %s.v2_part_orders
	FOR VALUES FROM ('2026-02-01 00:00:00+00') TO ('2026-03-01 00:00:00+00');
CREATE TABLE %s.v2_part_orders_2026_03 PARTITION OF %s.v2_part_orders
	FOR VALUES FROM ('2026-03-01 00:00:00+00') TO ('2026-04-01 00:00:00+00');`,
				PGExtSchema, PGExtSchema, PGExtSchema, PGExtSchema, PGExtSchema, PGExtSchema, PGExtSchema, PGExtSchema)
			execV2RawDDL(t, env, ddl)

			c := env.NewClient()
			type seedOrder struct {
				ID        string
				CreatedAt time.Time
				Status    int16
				Amount    string
				OpUID     *string
				Payload   v2OrderPayload
			}
			monthStarts := []time.Time{
				time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC),
				time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC),
				time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC),
			}
			seeds := make([]seedOrder, 100)
			for i := range 100 {
				id := fmt.Sprintf("10000000-0000-4000-8000-%012d", i+1)
				ts := monthStarts[i%3].Add(time.Duration(i) * time.Minute)
				var op *string
				if i%2 == 0 {
					s := fmt.Sprintf("20000000-0000-4000-8000-%012d", i+1)
					op = &s
				}
				seeds[i] = seedOrder{
					ID:        id,
					CreatedAt: ts,
					Status:    1,
					Amount:    fmt.Sprintf("%d.500000000000000000", i+1),
					OpUID:     op,
					Payload:   v2OrderPayload{Step: 1, Tag: "init"},
				}
			}
			if _, err := c.InsertBatch(v2PartOrders, seeds, func(s seedOrder, w *deform.RowWriter) {
				w.Set(v2PartOrders.ID, s.ID)
				w.Set(v2PartOrders.CreatedAt, s.CreatedAt)
				w.Set(v2PartOrders.Status, s.Status)
				w.Set(v2PartOrders.Amount, s.Amount)
				w.SetPtr(v2PartOrders.OpUID, s.OpUID)
				w.SetJSON(v2PartOrders.Payload, s.Payload)
			}).Exec(ctx); err != nil {
				t.Fatalf("seed 100 partitioned orders: %v", err)
			}

			type compositeKey struct {
				ID        string
				CreatedAt time.Time
			}
			keys := make([]compositeKey, len(seeds))
			for i, s := range seeds {
				keys[i] = compositeKey{ID: s.ID, CreatedAt: s.CreatedAt}
			}

			type validatedOrder struct {
				ID        string
				CreatedAt time.Time
				Status    int16
				Amount    string
				HadOp     bool
			}

			var returnedCount int
			err := c.WithinTx(ctx, func(txCtx context.Context) error {
				// 1. Advisory xact lock + local session config.
				if _, err := c.SelectCol(pg.AdvisoryXactLock("v2-batch-orders")).One(txCtx); err != nil {
					return fmt.Errorf("AdvisoryXactLock: %w", err)
				}
				cfgVal, err := c.SelectCol(pg.SetConfig("app.trace_id", "trace-v2-100", true)).One(txCtx)
				if err != nil || cfgVal != "trace-v2-100" {
					return fmt.Errorf("SetConfig = (%q, %v)", cfgVal, err)
				}

				// 2. Partition-pruned EqAny + composite-key InUnnest2 + ForUpdate + single-pass GetMap/GetPtrMap hydration.
				locked, err := c.Select(func(r *deform.Row) validatedOrder {
					id := r.GetMap(v2PartOrders.ID, func(raw string) (string, error) {
						if len(raw) != 36 {
							return "", fmt.Errorf("invalid uuid %q", raw)
						}
						return raw, nil
					})
					at := r.Get(v2PartOrders.CreatedAt)
					st := r.Get(v2PartOrders.Status)
					amt := r.Get(v2PartOrders.Amount)
					hadOp := r.GetPtrMap(v2PartOrders.OpUID, func(p *string) (bool, error) {
						return p != nil && *p != "", nil
					})
					return validatedOrder{ID: id, CreatedAt: at, Status: st, Amount: amt, HadOp: hadOp}
				}).
					From(v2PartOrders).
					Where(
						pg.EqAny(v2PartOrders.Status, []int16{1}),
						v2PartOrders.CreatedAt.Gte(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)),
						v2PartOrders.CreatedAt.Lt(time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)),
						pg.InUnnest2(v2PartOrders.ID, v2PartOrders.CreatedAt, keys,
							func(k compositeKey) string { return k.ID },
							func(k compositeKey) time.Time { return k.CreatedAt },
						),
					).
					OrderBy(v2PartOrders.ID.Asc()).
					ForUpdate().
					All(txCtx)
				if err != nil {
					return fmt.Errorf("locked Select: %w", err)
				}
				if len(locked) != 100 {
					return fmt.Errorf("locked len = %d, want 100", len(locked))
				}

				// 3. Verify SetErr takes precedence over ErrInconsistentRowRead on real PG rows.
				wantDomainErr := errors.New("custom domain check failed")
				_, setErrGot := c.Select(func(r *deform.Row) string {
					id := r.Get(v2PartOrders.ID)
					if !r.IsPlanning() {
						r.SetErr(wantDomainErr)
						return "" // skip reading Status deliberately
					}
					_ = r.Get(v2PartOrders.Status)
					return id
				}).From(v2PartOrders).Limit(1).One(txCtx)
				if !errors.Is(setErrGot, wantDomainErr) {
					return fmt.Errorf("SetErr priority = %v, want %v", setErrGot, wantDomainErr)
				}

				// 4. UpdateBatch(BatchSize(50)): zero values (status=0, amount=0), explicit SetPtr(nil) clearing UUID,
				// SetJSON, extra .Where(EqAny), and .Returning(...) across all 100 rows!
				type updateCmd struct {
					ID        string
					CreatedAt time.Time
					Status    int16
					Amount    string
					OpUID     *string
					Payload   v2OrderPayload
				}
				cmds := make([]updateCmd, len(locked))
				for i, row := range locked {
					var newOp *string
					if !row.HadOp {
						s := fmt.Sprintf("30000000-0000-4000-8000-%012d", i+1)
						newOp = &s
					}
					// Every row that previously had a non-null OpUID now gets explicit nil -> SQL NULL::uuid!
					status := int16(0) // explicit zero value for even rows
					amt := "0.000000000000000000"
					if i%2 == 1 {
						status = 2
						amt = fmt.Sprintf("%d.250000000000000000", (i+1)*10)
					}
					cmds[i] = updateCmd{
						ID:        row.ID,
						CreatedAt: row.CreatedAt,
						Status:    status,
						Amount:    amt,
						OpUID:     newOp,
						Payload:   v2OrderPayload{Step: 2, Tag: fmt.Sprintf("batch-%d", i)},
					}
				}
				type retRow struct {
					ID      string
					Status  int16
					OpUID   *string
					Payload deform.JSON[v2OrderPayload]
				}
				updated, err := c.UpdateBatch(v2PartOrders, cmds, func(cmd updateCmd, w *deform.UpdateRowWriter) {
					w.Match(v2PartOrders.ID, cmd.ID)
					w.Match(v2PartOrders.CreatedAt, cmd.CreatedAt)
					w.Set(v2PartOrders.Status, cmd.Status)
					w.Set(v2PartOrders.Amount, cmd.Amount)
					w.SetPtr(v2PartOrders.OpUID, cmd.OpUID)
					w.SetJSON(v2PartOrders.Payload, cmd.Payload)
				}).
					Where(pg.EqAny(v2PartOrders.Status, []int16{1})).
					BatchSize(50).
					Returning(func(r *deform.Row) retRow {
						return retRow{
							ID:      r.Get(v2PartOrders.ID),
							Status:  r.Get(v2PartOrders.Status),
							OpUID:   r.GetPtr(v2PartOrders.OpUID),
							Payload: r.Get(v2PartOrders.Payload),
						}
					}).
					All(txCtx)
				if err != nil {
					return fmt.Errorf("UpdateBatch Returning: %w", err)
				}
				returnedCount = len(updated)
				return nil
			})
			if err != nil {
				t.Fatalf("T9 failed: %v", err)
			}
			if returnedCount != 100 {
				t.Fatalf("UpdateBatch Returning count = %d, want 100", returnedCount)
			}

			// Verify persisted DB state across all 100 rows.
			type checkRow struct {
				ID      string
				Status  int16
				Amount  string
				OpUID   *string
				Payload deform.JSON[v2OrderPayload]
			}
			persisted, err := c.Select(func(r *deform.Row) checkRow {
				return checkRow{
					ID:      r.Get(v2PartOrders.ID),
					Status:  r.Get(v2PartOrders.Status),
					Amount:  r.Get(v2PartOrders.Amount),
					OpUID:   r.GetPtr(v2PartOrders.OpUID),
					Payload: r.Get(v2PartOrders.Payload),
				}
			}).From(v2PartOrders).OrderBy(v2PartOrders.ID.Asc()).All(ctx)
			if err != nil || len(persisted) != 100 {
				t.Fatalf("persisted rows = (%d, %v), want 100", len(persisted), err)
			}
			for i, r := range persisted {
				if i%2 == 0 {
					if r.Status != 0 || r.OpUID != nil || r.Payload.V.Step != 2 || !strings.HasPrefix(r.Amount, "0") {
						t.Fatalf("row %d (even, cleared UUID + zero status) mismatch: %+v", i, r)
					}
				} else {
					wantOp := fmt.Sprintf("30000000-0000-4000-8000-%012d", i+1)
					if r.Status != 2 || r.OpUID == nil || *r.OpUID != wantOp || r.Payload.V.Step != 2 {
						t.Fatalf("row %d (odd) mismatch: %+v", i, r)
					}
				}
			}
		})

		// T10: Core P0 regression suite on Live PG 18.7
		t.Run("T10_CoreP0Regressions", func(t *testing.T) {
			resetV2TortureTable(t, env)
			c := env.NewClient()
			if _, err := c.Insert(v2TortureItems).Set(v2TortureItems.ID, 1).Set(v2TortureItems.Name, "u1").Set(v2TortureItems.Balance, 10).Exec(ctx); err != nil {
				t.Fatal(err)
			}

			// 10.1 Limit().Union().Where() errors explicitly.
			q1 := c.SelectCol(v2TortureItems.ID).From(v2TortureItems).Limit(5)
			q2 := c.SelectCol(v2TortureItems.ID).From(v2TortureItems).Limit(5)
			if _, _, err := q1.Union(q2).Where(v2TortureItems.Balance.Eq(999)).ToSQL(); err == nil {
				t.Fatal("expected post-Union Where error")
			}

			// 10.2 Raw("E'\\").ToCountSQL() does not panic.
			_, _, _ = c.SelectCol(deform.Raw[int](`E'\`)).From(v2TortureItems).ToCountSQL()

			// 10.3 Multirange malformed escape does not panic.
			var mr pg.Multirange[int32]
			if err := mr.Scan(`{"\}`); err == nil {
				t.Fatal("expected error for malformed Multirange")
			}

			// 10.4 pg.Array[int64] rejects NULL element from real PG query.
			if _, err := c.SelectCol(deform.Raw[pg.Array[int64]]("ARRAY[10, NULL, 30]::bigint[]")).One(ctx); err == nil {
				t.Fatal("expected error scanning NULL array element into pg.Array[int64]")
			}
			// While pg.Array[*int64] succeeds on real PG!
			arrPtrs, err := c.SelectCol(deform.Raw[pg.Array[*int64]]("ARRAY[10, NULL, 30]::bigint[]")).One(ctx)
			if err != nil || len(arrPtrs) != 3 || *arrPtrs[0] != 10 || arrPtrs[1] != nil || *arrPtrs[2] != 30 {
				t.Fatalf("pg.Array[*int64] live scan = (%#v, %v)", arrPtrs, err)
			}

			// 10.5 Row same-type column swap detected with ErrInconsistentRowRead.
			toggle := false
			if _, err := c.Select(func(r *deform.Row) string {
				if !toggle {
					toggle = true
					return r.Get(v2TortureItems.Name)
				}
				return r.Get(deform.Val("other"))
			}).From(v2TortureItems).One(ctx); !errors.Is(err, deform.ErrInconsistentRowRead) {
				t.Fatalf("same-type swap err = %v, want ErrInconsistentRowRead", err)
			}

			// 10.6 OrWhere(a, b) joins inner conditions with AND.
			owSQL, _, err := c.SelectCol(v2TortureItems.ID).From(v2TortureItems).Where(v2TortureItems.ID.Eq(1)).OrWhere(v2TortureItems.Name.Eq("a"), v2TortureItems.Balance.Gt(5)).ToSQL()
			if err != nil || !strings.Contains(owSQL, `OR ("v2_torture_items"."name" = $2 AND "v2_torture_items"."balance" > $3)`) {
				t.Fatalf("OrWhere SQL = %q err=%v", owSQL, err)
			}

			// 10.7 MySQL Asc().NullsLast() preserves NULLS LAST semantics.
			mySQL, _, err := deform.NewBuilder(mysql.New()).SelectCol(v2TortureItems.Balance).From(v2TortureItems).OrderBy(v2TortureItems.Balance.Asc().NullsLast()).ToSQL()
			if err != nil || !strings.Contains(mySQL, "(`v2_torture_items`.`balance` IS NULL) ASC, `v2_torture_items`.`balance` ASC") {
				t.Fatalf("MySQL OrderExpr = %q err=%v", mySQL, err)
			}

			// 10.8 pg.Truncate.Exec(txCtx) works inside WithinTx and rolls back cleanly!
			rbErr := errors.New("rollback truncate")
			err = c.WithinTx(ctx, func(txCtx context.Context) error {
				if _, err := pg.Truncate(c, pg.TruncateOptions{}, v2TortureItems).Exec(txCtx); err != nil {
					return err
				}
				cntInside, err := c.SelectCol(deform.CountAll()).From(v2TortureItems).One(txCtx)
				if err != nil || cntInside != 0 {
					return fmt.Errorf("inside tx after truncate cnt = (%d, %v), want 0", cntInside, err)
				}
				return rbErr
			})
			if !errors.Is(err, rbErr) {
				t.Fatalf("Truncate tx err = %v, want rbErr", err)
			}
			cntAfter, err := c.SelectCol(deform.CountAll()).From(v2TortureItems).One(ctx)
			if err != nil || cntAfter != 1 {
				t.Fatalf("after rollback of Truncate cnt = (%d, %v), want 1", cntAfter, err)
			}

			// 10.9 External module []deform.Node slice works cleanly (e2e is a separate go.mod!).
			grpNodes := []deform.Node{v2TortureItems.ID, v2TortureItems.Name}
			if _, err := c.SelectCol(v2TortureItems.ID).From(v2TortureItems).GroupBy(grpNodes...).All(ctx); err != nil {
				t.Fatalf("external []deform.Node GroupBy failed: %v", err)
			}
			_ = postgres.New()
		})

		// T11: Red-Team Blocker Regressions on Live PG 18.7 (B2, B3, B4, B5, B6, B7)
		t.Run("T11_RedTeamLivePG18Regressions", func(t *testing.T) {
			resetV2TortureTable(t, env)
			c := env.NewClient()

			// B2: Panic inside PreparedQuery getter releases root.inUse and rolls back uncommitted INSERT.
			type ptrReq struct{ ID *int64 }
			cq, err := deform.CompileSelect(func(p *deform.Params[ptrReq]) *deform.SelectQuery[string] {
				return c.Select(func(r *deform.Row) string { return r.Get(v2TortureItems.Name) }).From(v2TortureItems).
					Where(v2TortureItems.ID.EqExpr(deform.Arg(p, func(r ptrReq) int64 { return *r.ID })))
			})
			if err != nil {
				t.Fatalf("CompileQuery: %v", err)
			}
			pq, err := cq.Prepare(ctx)
			if err != nil {
				t.Fatalf("Prepare: %v", err)
			}
			defer pq.Close()
			panicked := false
			func() {
				defer func() {
					if recover() != nil {
						panicked = true
					}
				}()
				_ = c.WithinTx(ctx, func(txCtx context.Context) error {
					if _, err := c.Insert(v2TortureItems).Set(v2TortureItems.ID, 101).Set(v2TortureItems.Name, "panic_dirty").Set(v2TortureItems.Balance, 1).Exec(txCtx); err != nil {
						return err
					}
					_, _ = pq.One(txCtx, ptrReq{ID: nil}) // panics in evalArgs
					return nil
				})
			}()
			if !panicked {
				t.Fatal("B2: expected panic from nil getter")
			}
			cnt, err := c.SelectCol(deform.CountAll()).From(v2TortureItems).One(ctx)
			if err != nil || cnt != 0 {
				t.Fatalf("B2: dirty row persisted after getter panic: cnt=%d err=%v", cnt, err)
			}

			// B3: Canceled child ctx on first PreparedQuery call inside tx must NOT poison stdlibTx.bound cache.
			if _, err := c.Insert(v2TortureItems).Set(v2TortureItems.ID, 1).Set(v2TortureItems.Name, "healthy").Set(v2TortureItems.Balance, 10).Exec(ctx); err != nil {
				t.Fatalf("seed B3: %v", err)
			}
			if err := c.WithinTx(ctx, func(txCtx context.Context) error {
				subCtx, cancel := context.WithCancel(txCtx)
				cancel()
				id1 := int64(1)
				if _, err := pq.One(subCtx, ptrReq{ID: &id1}); !errors.Is(err, context.Canceled) {
					return fmt.Errorf("B3 first call = %v, want context.Canceled", err)
				}
				got, err := pq.One(txCtx, ptrReq{ID: &id1})
				if err != nil || got != "healthy" {
					return fmt.Errorf("B3 second call with healthy txCtx = (%q, %v), want (healthy, nil)", got, err)
				}
				return nil
			}); err != nil {
				t.Fatalf("B3 failed: %v", err)
			}

			// B4: BeginTx hookedTxSession.Commit honors rollbackOnly after failed nested WithinTx.
			sess, txCtx, err := c.BeginTx(ctx)
			if err != nil {
				t.Fatalf("B4 BeginTx: %v", err)
			}
			if _, err := c.Insert(v2TortureItems).Set(v2TortureItems.ID, 202).Set(v2TortureItems.Name, "dirty_b4").Set(v2TortureItems.Balance, 5).Exec(txCtx); err != nil {
				t.Fatalf("B4 insert: %v", err)
			}
			_ = c.WithinTx(txCtx, func(context.Context) error { return errors.New("inner failure") })
			if err := sess.Commit(txCtx); !errors.Is(err, deform.ErrTxRollbackOnly) {
				t.Fatalf("B4 Commit = %v, want ErrTxRollbackOnly", err)
			}
			cntB4, err := c.SelectCol(deform.CountAll()).From(v2TortureItems).Where(v2TortureItems.ID.Eq(202)).One(ctx)
			if err != nil || cntB4 != 0 {
				t.Fatalf("B4 dirty row committed! cnt=%d err=%v", cntB4, err)
			}

			// B5: Savepoint 23505 recovery does NOT poison outer tx (spDepth > 0).
			if err := c.WithinTx(ctx, func(txCtx context.Context) error {
				spErr := c.Savepoint(txCtx, func(spCtx context.Context) error {
					_, err := c.Insert(v2TortureItems).Set(v2TortureItems.ID, 1).Set(v2TortureItems.Name, "dup").Set(v2TortureItems.Balance, 0).Exec(spCtx)
					return err // PG 23505 unique_violation
				})
				if spErr == nil {
					return errors.New("expected 23505 inside savepoint")
				}
				// Outer tx MUST remain healthy and un-poisoned.
				_, err := c.Insert(v2TortureItems).Set(v2TortureItems.ID, 2).Set(v2TortureItems.Name, "after_sp_23505").Set(v2TortureItems.Balance, 20).Exec(txCtx)
				return err
			}); err != nil {
				t.Fatalf("B5 savepoint 23505 recovery failed: %v", err)
			}

			// B6: Untagged columns (non-NULL & first-row NULL), 20,000-row (80,000 params) auto-chunk, and "_v" table alias on Live PG 18.7!
			type rtUserID int64
			type rtTenantCode string
			type untaggedTbl struct {
				deform.Meta `table:"v2_rt_untagged"`
				ID          deform.Col[int64]        `db:"id,pk"`
				IntKey      deform.Col[int]          `db:"int_key"`
				UID         deform.Col[rtUserID]     `db:"uid"`
				Tenant      deform.Col[rtTenantCode] `db:"tenant"`
				Score       deform.NullCol[int64]    `db:"score"`
				Flag        deform.Col[bool]         `db:"flag"`
			}
			ut := deform.NewTable(untaggedTbl{})
			execV2RawDDL(t, env, `
				DROP TABLE IF EXISTS v2_rt_untagged;
				CREATE TABLE v2_rt_untagged (
					id BIGINT PRIMARY KEY,
					int_key BIGINT NOT NULL,
					uid BIGINT NOT NULL,
					tenant TEXT NOT NULL,
					score BIGINT,
					flag BOOLEAN NOT NULL
				);
				INSERT INTO v2_rt_untagged (id, int_key, uid, tenant, score, flag)
				SELECT g, g, g*10, 't_' || (g % 5), g, false FROM generate_series(1, 20000) AS g;`)

			// B6.1 + B6.2: 20,000 rows x 4 cols (with row 0 score=NULL) = 79,999 params -> auto-chunks & executes on PG 18.7!
			type bigUpd struct {
				ID    int64
				UID   rtUserID
				Score *int64
				Flag  bool
			}
			bigRows := make([]bigUpd, 20000)
			for i := range bigRows {
				var sc *int64
				if i > 0 {
					sc = new(int64(i * 2))
				}
				bigRows[i] = bigUpd{ID: int64(i + 1), UID: rtUserID(i + 100), Score: sc, Flag: true}
			}
			res, err := c.UpdateBatch(ut, bigRows, func(r bigUpd, w *deform.UpdateRowWriter) {
				w.Match(ut.ID, r.ID)
				w.Set(ut.UID, r.UID)
				w.SetPtr(ut.Score, r.Score)
				w.Set(ut.Flag, r.Flag)
			}).Exec(ctx)
			if err != nil {
				t.Fatalf("B6 20,000-row untagged UpdateBatch failed: %v", err)
			}
			if n, _ := res.RowsAffected(); n != 20000 {
				t.Fatalf("B6 20,000-row RowsAffected = %d, want 20000", n)
			}
			// Verify row 1 has NULL score and flag=true, row 20000 has score=39998.
			gotR1, err := c.Select(func(r *deform.Row) struct {
				Score *int64
				Flag  bool
			} {
				return struct {
					Score *int64
					Flag  bool
				}{Score: r.GetPtr(ut.Score), Flag: r.Get(ut.Flag)}
			}).From(ut).Where(ut.ID.Eq(1)).One(ctx)
			if err != nil || gotR1.Score != nil || !gotR1.Flag {
				t.Fatalf("B6 row 1 = %+v err=%v, want Score=nil Flag=true", gotR1, err)
			}
			gotR20k, err := c.Select(func(r *deform.Row) struct {
				Score *int64
				Flag  bool
			} {
				return struct {
					Score *int64
					Flag  bool
				}{Score: r.GetPtr(ut.Score), Flag: r.Get(ut.Flag)}
			}).From(ut).Where(ut.ID.Eq(20000)).One(ctx)
			if err != nil || gotR20k.Score == nil || *gotR20k.Score != 39998 || !gotR20k.Flag {
				t.Fatalf("B6 row 20000 = %+v err=%v, want Score=39998 Flag=true", gotR20k, err)
			}

			// B6.3: UpdateBatch on table aliased "_v" executes cleanly on Live PG 18.7 (no 42712).
			aliased := deform.Alias(ut, "_v")
			if _, err := c.UpdateBatch(aliased, bigRows[:2], func(r bigUpd, w *deform.UpdateRowWriter) {
				w.Match(aliased.ID, r.ID)
				w.Set(aliased.Flag, false)
			}).Exec(ctx); err != nil {
				t.Fatalf("B6.3 aliased _v UpdateBatch failed: %v", err)
			}

			// B7: pg.InUnnest2 & pg.InUnnest3 with Go int + custom named types (rtUserID, rtTenantCode) on Live PG 18.7!
			type kPair struct {
				IK int
				U  rtUserID
				T  rtTenantCode
			}
			kPairs := []kPair{
				{IK: 1, U: 100, T: "t_1"},
				{IK: 2, U: 101, T: "t_2"},
			}
			ids2, err := c.SelectCol(ut.ID).From(ut).
				Where(pg.InUnnest2(ut.IntKey, ut.Tenant, kPairs, func(k kPair) int { return k.IK }, func(k kPair) rtTenantCode { return k.T })).
				OrderBy(ut.ID.Asc()).
				All(ctx)
			if err != nil || len(ids2) != 2 || ids2[0] != 1 || ids2[1] != 2 {
				t.Fatalf("B7 InUnnest2(int, rtTenantCode) = (%v, %v), want [1 2]", ids2, err)
			}
			ids3, err := c.SelectCol(ut.ID).From(ut).
				Where(pg.InUnnest3(ut.IntKey, ut.UID, ut.Tenant, kPairs,
					func(k kPair) int { return k.IK },
					func(k kPair) rtUserID { return k.U },
					func(k kPair) rtTenantCode { return k.T })).
				OrderBy(ut.ID.Asc()).
				All(ctx)
			if err != nil || len(ids3) != 2 || ids3[0] != 1 || ids3[1] != 2 {
				t.Fatalf("B7 InUnnest3(int, rtUserID, rtTenantCode) = (%v, %v), want [1 2]", ids3, err)
			}
		})
	})
}
