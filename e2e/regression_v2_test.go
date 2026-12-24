package e2e

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/pg"
	mysqldriver "github.com/go-sql-driver/mysql"
	sqlitedriver "modernc.org/sqlite"
)

var regressionNotes = deform.NewTable(struct {
	deform.Meta `table:"regression_notes"`
	ID          deform.Col[int64]                `db:"id,pk"`
	Tags        deform.Col[deform.Array[string]] `db:"tags"`
}{})

func TestRegression_CountWithSetReturningProjection(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		if !env.IsPostgres() {
			t.Skip("UNNEST in projection is PostgreSQL only")
		}
		ctx := t.Context()
		env.ExecRawDDL(t, `DROP TABLE IF EXISTS regression_notes`)
		env.ExecRawDDL(t, `CREATE TABLE regression_notes (id BIGINT PRIMARY KEY, tags TEXT[] NOT NULL)`)
		env.CleanupDropTable(t, "regression_notes")
		env.ExecRaw(t, `INSERT INTO regression_notes VALUES (1, '{a,b,c}'), (2, '{}')`)

		q := env.Client.SelectCol(pg.Unnest(regressionNotes.Tags)).From(regressionNotes)
		tags, err := q.All(ctx)
		if err != nil || len(tags) != 3 {
			t.Fatalf("All = (%v, %v), want 3 tags", tags, err)
		}
		cnt, err := q.Count(ctx)
		if err != nil || cnt != 3 {
			sqlText, _, _ := q.ToCountSQL()
			t.Fatalf("Count = (%d, %v), want 3 (sql=%s)", cnt, err, sqlText)
		}
	})
}

func TestRegression_FloatComparedWithIntegerColumn(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		for _, p := range []int64{7, 8} {
			if _, err := env.Client.Insert(Jobs).Set(Jobs.Priority, p).Exec(ctx); err != nil {
				t.Fatalf("insert job: %v", err)
			}
		}
		priority := deform.ExprFromNode[float64](Jobs.Priority)
		eqGot, err := env.Client.SelectCol(Jobs.Priority).From(Jobs).Where(priority.Eq(7.9)).OrderBy(Jobs.Priority.Asc()).All(ctx)
		if err != nil || len(eqGot) != 0 {
			t.Errorf("priority = 7.9 got %v, err=%v; want empty", eqGot, err)
		}
		ltGot, err := env.Client.SelectCol(Jobs.Priority).From(Jobs).Where(priority.Lt(7.9)).OrderBy(Jobs.Priority.Asc()).All(ctx)
		if err != nil || !slices.Equal(ltGot, []int64{7}) {
			t.Errorf("priority < 7.9 got %v, err=%v; want [7]", ltGot, err)
		}
	})
}

var regressionDocs = deform.NewTable(struct {
	deform.Meta `table:"regression_docs"`
	ID          deform.Col[int64]              `db:"id,pk"`
	Doc         deform.JSONCol[map[string]any] `db:"doc"`
	Want        deform.JSONCol[map[string]any] `db:"want"`
}{})

func TestRegression_JSONContainsExpression(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		if env.IsSQLite() {
			t.Skip("Contains is not supported on SQLite")
		}
		ctx := t.Context()
		jsonType := "JSON"
		if env.IsPostgres() {
			jsonType = "JSONB"
		}
		env.ExecRawDDL(t, `DROP TABLE IF EXISTS regression_docs`)
		env.ExecRawDDL(t, `CREATE TABLE regression_docs (id BIGINT PRIMARY KEY, doc `+jsonType+` NOT NULL, want `+jsonType+` NOT NULL)`)
		env.CleanupDropTable(t, "regression_docs")
		env.ExecRaw(t, `INSERT INTO regression_docs VALUES (1, '{"role":"admin","sub":{"role":"admin"}}', '{"role":"admin"}'), (2, '{"role":"guest","sub":{"role":"admin"}}', '{"role":"admin"}')`)

		ids, err := env.Client.SelectCol(regressionDocs.ID).From(regressionDocs).
			Where(regressionDocs.Doc.Contains(map[string]any{"role": "admin"})).OrderBy(regressionDocs.ID.Asc()).All(ctx)
		if err != nil || !slices.Equal(ids, []int64{1}) {
			t.Fatalf("Contains(value) = (%v, %v), want [1]", ids, err)
		}
		if _, err := env.Client.SelectCol(regressionDocs.ID).From(regressionDocs).Where(regressionDocs.Doc.Contains(regressionDocs.Want)).All(ctx); !errors.Is(err, deform.ErrOperandType) {
			t.Errorf("Contains(col) err = %v, want ErrOperandType", err)
		}
		if _, err := env.Client.SelectCol(regressionDocs.ID).From(regressionDocs).Where(regressionDocs.Doc.Contains(regressionDocs.Doc.Path[map[string]any]("$.sub"))).All(ctx); !errors.Is(err, deform.ErrOperandType) {
			t.Errorf("Contains(path) err = %v, want ErrOperandType", err)
		}
	})
}

func TestRegression_NegativeLimitExpr(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		for i := range 3 {
			if _, err := env.Client.Insert(Jobs).Set(Jobs.Priority, int64(i)).Exec(ctx); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := env.Client.SelectCol(Jobs.ID).From(Jobs).OrderBy(Jobs.ID.Asc()).LimitExpr(deform.Val(-1)).All(ctx); err == nil {
			t.Fatalf("LimitExpr(-1) succeeded on %s, want error", env.Kind)
		}
	})
}

func checkWriteAfterTxLost(t *testing.T, env *TargetEnv, lose func(txCtx context.Context) error, isLoss func(error) bool) {
	t.Helper()
	for _, tc := range []struct {
		name string
		ret  error
	}{
		{"callback_returns_nil", nil},
		{"callback_returns_error", errors.New("callback failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env.ResetTables(t)
			ctx := t.Context()
			insert := func(ctx context.Context, slug string) error {
				_, err := env.Client.Insert(Tenants).Set(Tenants.Slug, slug).Set(Tenants.Name, slug).Exec(ctx)
				return err
			}
			stored := func() []string {
				slugs, err := env.Client.SelectCol(Tenants.Slug).From(Tenants).
					Where(Tenants.Slug.In([]string{"before", "after"})).OrderBy(Tenants.ID.Asc()).All(ctx)
				if err != nil {
					t.Errorf("read stored: %v", err)
				}
				return slugs
			}
			var beforeErr, loseErr, afterErr error
			var visible []string
			txErr := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
				if beforeErr = insert(txCtx, "before"); beforeErr != nil {
					return beforeErr
				}
				loseErr = lose(txCtx)
				afterErr = insert(txCtx, "after")
				if !env.IsSQLite() {
					visible = stored()
				}
				return tc.ret
			})
			if beforeErr != nil || !isLoss(loseErr) {
				t.Fatalf("setup failed: before=%v lose=%v", beforeErr, loseErr)
			}
			if !errors.Is(afterErr, deform.ErrTxLost) {
				t.Errorf("write after loss err = %v, want ErrTxLost", afterErr)
			}
			if len(visible) != 0 {
				t.Errorf("other connection saw %v while tx still running", visible)
			}
			if !errors.Is(txErr, deform.ErrTxLost) {
				t.Errorf("WithinTx err = %v, want ErrTxLost", txErr)
			}
			if rows := stored(); len(rows) != 0 {
				t.Errorf("rows leaked after tx loss: %v", rows)
			}
		})
	}
}

func TestRegression_MySQLWriteAfterDeadlock(t *testing.T) {
	env := setupTargetEnv(t, TargetMySQL)
	deadlock := func(txCtx context.Context) error {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		if _, err := env.SQLDB.ExecContext(ctx, "INSERT INTO tenants (slug, name) VALUES ('lock-a', 'a'), ('lock-b', 'b')"); err != nil {
			return err
		}
		rename := func(slug string) error {
			_, err := env.Client.Update(Tenants).Set(Tenants.Name, "renamed").Where(Tenants.Slug.Eq(slug)).Exec(txCtx)
			return err
		}
		if err := rename("lock-a"); err != nil {
			return err
		}
		rival, err := env.SQLDB.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = rival.Rollback() }()
		for i := range 30 {
			if _, err := rival.ExecContext(ctx, "INSERT INTO tenants (slug, name) VALUES (?, 'filler')", fmt.Sprintf("filler-%d", i)); err != nil {
				return err
			}
		}
		if _, err := rival.ExecContext(ctx, "UPDATE tenants SET name = 'rival' WHERE slug = 'lock-b'"); err != nil {
			return err
		}
		done := make(chan error, 1)
		go func() {
			_, err := rival.ExecContext(ctx, "UPDATE tenants SET name = 'rival' WHERE slug = 'lock-a'")
			done <- err
		}()
		victimErr := rename("lock-b")
		if err := <-done; err != nil {
			return fmt.Errorf("rival: %w (victim: %v)", err, victimErr)
		}
		return victimErr
	}
	checkWriteAfterTxLost(t, env, deadlock, func(err error) bool {
		var myErr *mysqldriver.MySQLError
		return errors.As(err, &myErr) && myErr.Number == 1213
	})
}

func TestRegression_MySQLLockTimeout1205_RollbackOffVsOn(t *testing.T) {
	sel := selectedTargets()
	if sel != nil && !sel[TargetMySQL] {
		t.Skip("mysql not in DEFORM_E2E_TARGETS")
	}
	offEnv := openMySQLEnv(t, mysqlDSN(), time.UTC)
	offEnv.ResetTables(t)

	// Case 1: innodb_rollback_on_timeout=OFF -> 1205 only rolls back statement; tx stays alive!
	trigger1205 := func(t *testing.T, env *TargetEnv) (afterErr, txErr error, keptBefore bool) {
		t.Helper()
		ctx := t.Context()
		env.ExecRaw(t, "INSERT INTO tenants (slug, name) VALUES ('tlock', 'init')")
		holder, err := env.SQLDB.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = holder.Rollback() }()
		if _, err := holder.ExecContext(ctx, "UPDATE tenants SET name = 'held' WHERE slug = 'tlock'"); err != nil {
			t.Fatal(err)
		}
		txErr = env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			if _, err := env.Client.Insert(Tenants).Set(Tenants.Slug, "before-1205").Set(Tenants.Name, "b").Exec(txCtx); err != nil {
				return err
			}
			_, err1205 := env.Client.Update(Tenants).Set(Tenants.Name, "wait").Where(Tenants.Slug.Eq("tlock")).Exec(txCtx)
			var myErr *mysqldriver.MySQLError
			if !errors.As(err1205, &myErr) || myErr.Number != 1205 {
				t.Fatalf("expected MySQL 1205, got %v", err1205)
			}
			_, afterErr = env.Client.Insert(Tenants).Set(Tenants.Slug, "after-1205").Set(Tenants.Name, "a").Exec(txCtx)
			return nil
		})
		slugs, _ := env.Client.SelectCol(Tenants.Slug).From(Tenants).Where(Tenants.Slug.Eq("before-1205")).All(ctx)
		return afterErr, txErr, len(slugs) == 1
	}

	offAfter, offTx, offKept := trigger1205(t, offEnv)
	if offAfter != nil || offTx != nil || !offKept {
		t.Errorf("OFF mode: expected tx to stay alive & commit; afterErr=%v txErr=%v keptBefore=%v", offAfter, offTx, offKept)
	}

	// Case 2: innodb_rollback_on_timeout=ON -> 1205 rolls back whole tx; deform marks ErrTxLost!
	onDSN := mysqlRollbackOnDSN()
	if onDSN == "" {
		t.Skip("DEFORM_E2E_MYSQL_ROLLBACK_ON_DSN not set")
	}
	onEnv := openMySQLEnv(t, onDSN, time.UTC)
	onEnv.ResetTables(t)
	onAfter, onTx, onKept := trigger1205(t, onEnv)
	if !errors.Is(onAfter, deform.ErrTxLost) || !errors.Is(onTx, deform.ErrTxLost) || onKept {
		t.Errorf("ON mode: expected ErrTxLost & rollback; afterErr=%v txErr=%v keptBefore=%v", onAfter, onTx, onKept)
	}
}

func TestRegression_SQLiteWriteAfterCanceledWrite(t *testing.T) {
	env := setupTargetEnv(t, TargetSQLite)
	cancelWrite := func(txCtx context.Context) error {
		writeCtx, cancel := context.WithCancel(txCtx)
		defer cancel()
		defer time.AfterFunc(80*time.Millisecond, cancel).Stop()

		type numRow struct {
			deform.Derived
			N deform.Col[int64] `db:"n"`
		}
		counter := deform.Recursive("counter", func(self numRow) *deform.SelectQuery[numRow] {
			anchor := deform.Cols(numRow{N: deform.Lit[int64](1).As("n")})
			step := deform.Cols(numRow{N: self.N.Add(1).As("n")}).From(self).Where(self.N.Lt(50_000_000))
			return anchor.UnionAll(step)
		})
		_, err := env.Client.With(counter).Insert(Jobs).SetExpr(Jobs.Priority, counter.N).Select(deform.From(counter)).Exec(writeCtx)
		return err
	}
	checkWriteAfterTxLost(t, env, cancelWrite, func(err error) bool { return errors.Is(err, context.Canceled) })
}

var regressionGuarded = deform.NewTable(struct {
	deform.Meta `table:"regression_guarded"`
	ID          deform.Col[int64]  `db:"id,pk,auto"`
	Code        deform.Col[string] `db:"code"`
}{})

func TestRegression_SQLiteWriteAfterRollbackConstraint(t *testing.T) {
	env := setupTargetEnv(t, TargetSQLite)
	env.ExecRawDDL(t, `CREATE TABLE regression_guarded (id INTEGER PRIMARY KEY, code TEXT NOT NULL UNIQUE ON CONFLICT ROLLBACK)`)
	env.ExecRawDDL(t, `CREATE TRIGGER regression_guarded_refuse BEFORE INSERT ON regression_guarded WHEN NEW.code = 'refused' BEGIN SELECT RAISE(ROLLBACK, 'refused'); END`)
	env.ExecRaw(t, `INSERT INTO regression_guarded (code) VALUES ('taken')`)

	for _, tc := range []struct {
		name, code string
		sqliteCode int
	}{
		{"trigger_raise_rollback", "refused", 1811},
		{"unique_on_conflict_rollback", "taken", 2067},
	} {
		t.Run(tc.name, func(t *testing.T) {
			violate := func(txCtx context.Context) error {
				_, err := env.Client.Insert(regressionGuarded).Set(regressionGuarded.Code, tc.code).Exec(txCtx)
				return err
			}
			checkWriteAfterTxLost(t, env, violate, func(err error) bool {
				var liteErr *sqlitedriver.Error
				return errors.As(err, &liteErr) && liteErr.Code() == tc.sqliteCode
			})
		})
	}
}
