package deform_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
)

var testUsers = deform.NewTable(struct {
	deform.Meta `table:"users" schema:"auth"`
	ID          deform.Col[int64]  `db:"id,pk,auto"`
	Name        deform.Col[string] `db:"name"`
	Balance     deform.Col[int64]  `db:"balance"`
}{})

type auditTx struct {
	queries   []string
	committed bool
	rolled    bool
}

func (t *auditTx) ExecContext(_ context.Context, q string, _ ...any) (deform.Result, error) {
	t.queries = append(t.queries, "TX:"+q)
	return auditRes(1), nil
}
func (t *auditTx) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return nil, nil
}
func (t *auditTx) Commit(context.Context) error   { t.committed = true; return nil }
func (t *auditTx) Rollback(context.Context) error { t.rolled = true; return nil }

type auditBeginner struct {
	queries []string
	txs     []*auditTx
}

func (b *auditBeginner) ExecContext(_ context.Context, q string, _ ...any) (deform.Result, error) {
	b.queries = append(b.queries, "BASE:"+q)
	return auditRes(1), nil
}
func (b *auditBeginner) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return nil, nil
}
func (b *auditBeginner) BeginTx(context.Context, *deform.TxOptions) (deform.TxSession, error) {
	tx := &auditTx{}
	b.txs = append(b.txs, tx)
	return tx, nil
}

type auditRes int64

func (r auditRes) LastInsertId() (int64, error) { return 0, nil }
func (r auditRes) RowsAffected() (int64, error) { return int64(r), nil }

type auditOpHook struct {
	ops []deform.OperationKind
}

func (h *auditOpHook) Before(ctx context.Context, info *deform.HookInfo) (context.Context, func(deform.HookResult)) {
	h.ops = append(h.ops, info.Operation)
	return ctx, nil
}

// Audit Critical #1: WithExecutor(TxBeginner) must propagate WithinTx and isolate rootID.
func TestRegression_WithExecutorBeginnerPropagatesAndIsolates(t *testing.T) {
	poolA := &auditBeginner{}
	poolB := &auditBeginner{}
	rootA := deform.NewClient(poolA, postgres.New())
	clientB := deform.NewBuilder(postgres.New()).WithExecutor(poolB)
	clientBFromA := rootA.WithExecutor(poolB)

	// 1. NewBuilder().WithExecutor(poolB).WithinTx routes queries inside tx and reports InTx == true.
	if err := clientB.WithinTx(context.Background(), func(txCtx context.Context) error {
		if !clientB.InTx(txCtx) {
			t.Fatal("expected InTx(txCtx) == true for WithExecutor(TxBeginner)")
		}
		// Nested PropagationRequired must join, NOT open a second tx.
		if err := clientB.WithinTx(txCtx, func(innerCtx context.Context) error {
			_, err := clientB.Delete(testUsers).Where(testUsers.ID.Eq(1)).Exec(innerCtx)
			return err
		}); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatalf("clientB.WithinTx: %v", err)
	}
	if len(poolB.txs) != 1 || !poolB.txs[0].committed || len(poolB.txs[0].queries) != 1 || len(poolB.queries) != 0 {
		t.Fatalf("expected 1 committed tx with 1 query and 0 base queries, got txs=%+v base=%v", poolB.txs, poolB.queries)
	}

	// 2. rootA.WithExecutor(poolB) must have distinct rootID so rootA is NOT hijacked by clientBFromA's tx.
	if err := clientBFromA.WithinTx(context.Background(), func(txCtx context.Context) error {
		if rootA.InTx(txCtx) {
			t.Fatal("rootA must not see clientBFromA's transaction")
		}
		_, err := rootA.Delete(testUsers).Where(testUsers.ID.Eq(2)).Exec(txCtx)
		return err
	}); err != nil {
		t.Fatalf("clientBFromA.WithinTx: %v", err)
	}
	if len(poolA.queries) != 1 {
		t.Fatalf("expected rootA query on poolA base, got %v", poolA.queries)
	}

	// 3. Nested savepoint on pinned external TxSession must NOT overwrite rootA's active tx in spCtx.
	extTx := &auditTx{}
	pinned := rootA.WithExecutor(extTx)
	if err := rootA.WithinTx(context.Background(), func(txCtx context.Context) error {
		return pinned.WithinTx(txCtx, func(spCtx context.Context) error {
			_, err := rootA.Delete(testUsers).Where(testUsers.ID.Eq(3)).Exec(spCtx)
			return err
		}, deform.WithPropagation(deform.PropagationNested))
	}); err != nil {
		t.Fatalf("pinned savepoint: %v", err)
	}
	if len(poolA.txs) != 1 || len(poolA.txs[0].queries) != 1 {
		t.Fatalf("rootA query inside pinned savepoint was hijacked away from rootA's tx: %+v", poolA.txs)
	}
}

// Audit Important #2: Left-operand ORDER BY/LIMIT/OFFSET/FOR UPDATE must stay local to left operand in Union.
func TestRegression_SetOpPreservesLeftOperandOrderAndLimit(t *testing.T) {
	b := deform.NewBuilder(postgres.New())
	q1 := b.SelectCol(testUsers.ID).From(testUsers).OrderBy(testUsers.Balance.Desc()).Limit(5)
	q2 := b.SelectCol(testUsers.ID).From(testUsers).OrderBy(testUsers.Balance.Asc()).Limit(5)

	combined := q1.Union(q2).OrderBy(testUsers.ID.Desc()).Limit(8)
	sql, args, err := combined.ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	want := `SELECT * FROM (SELECT "users"."id" FROM "auth"."users" ORDER BY "users"."balance" DESC LIMIT 5) AS "_deform_set" UNION SELECT * FROM (SELECT "users"."id" FROM "auth"."users" ORDER BY "users"."balance" ASC LIMIT 5) AS "_deform_set" ORDER BY "id" DESC LIMIT 8`
	if sql != want || len(args) != 0 {
		t.Fatalf("got %q args=%v, want %q", sql, args, want)
	}
}

// Audit Important #3: MySQL WITH positioning on INSERT ... SELECT vs INSERT ... VALUES.
func TestRegression_MySQLInsertWithCTE(t *testing.T) {
	my := deform.NewBuilder(mysql.New())
	cteB := deform.NewCTE("names")
	nCol := cteB.Col(testUsers.Name)
	cte := cteB.From(testUsers).Where(testUsers.ID.Eq(1))

	// INSERT ... VALUES with CTE is unsupported in MySQL.
	if _, _, err := my.With(cte).Insert(testUsers).Set(testUsers.Name, "x").ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect for MySQL WITH INSERT VALUES, got %v", err)
	}

	// INSERT ... SELECT places WITH right before SELECT in MySQL.
	sql, args, err := my.With(cte).InsertFrom(testUsers).Cols(testUsers.Name).Query(deform.SubSelect(nCol).From(cte)).ToSQL()
	want := "INSERT INTO `users` (`name`) WITH `names` AS (SELECT `users`.`name` FROM `users` WHERE `users`.`id` = ?) SELECT `names`.`name` FROM `names`"
	if err != nil || sql != want || len(args) != 1 || args[0] != int64(1) {
		t.Fatalf("got %q args=%v err=%v, want %q", sql, args, err, want)
	}
}

// Audit Important #4: MySQL multi-table DELETE preserves schema qualifier in SchemaAsDatabase mode.
func TestRegression_MySQLMultiDeleteSchemaAsDatabase(t *testing.T) {
	my := deform.NewBuilder(mysql.New(mysql.WithSchemaMode(mysql.SchemaAsDatabase)))
	auditUsers := deform.InSchema(testUsers, "audit")
	sql, _, err := my.Delete(testUsers).Using(auditUsers).Where(testUsers.ID.EqCol(auditUsers.ID)).ToSQL()
	want := "DELETE `auth`.`users` FROM `auth`.`users`, `audit`.`users` WHERE `auth`.`users`.`id` = `audit`.`users`.`id`"
	if err != nil || sql != want {
		t.Fatalf("got %q err=%v, want %q", sql, err, want)
	}
}

// Audit Important #5: SQLite RETURNING emits unqualified column names.
func TestRegression_SQLiteReturningUnqualified(t *testing.T) {
	sq := deform.NewBuilder(sqlite.New(sqlite.WithSchemaMode(sqlite.SchemaAsAttached)))
	u := deform.Alias(testUsers, "u")
	sql, args, err := sq.Insert(u).Set(u.Name, "alice").ReturningCol(u.ID).ToSQL()
	want := `INSERT INTO "auth"."users" AS "u" ("name") VALUES (?) RETURNING "id"`
	if err != nil || sql != want || len(args) != 1 || args[0] != "alice" {
		t.Fatalf("got %q args=%v err=%v, want %q", sql, args, err, want)
	}
}

// Audit Minor #6: Raw / RawCond renders named CTE/Subquery via AppendTableSQL.
func TestRegression_RawWithNamedCTEAndDerivedSubquery(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())
	cteB := deform.NewCTE("active")
	_ = cteB.Col(testUsers.ID)
	cte := cteB.From(testUsers)

	sql, _, err := pg.With(cte).SelectCol(deform.Raw[int64]("COUNT(*) FROM ?", cte)).ToSQL()
	if err != nil || !strings.Contains(sql, `SELECT COUNT(*) FROM "active"`) {
		t.Fatalf("unexpected raw CTE SQL: %q err=%v", sql, err)
	}
}

// Audit Minor #7: Nil TableSource in Delete(nil) and Join(nil, ...) returns error instead of panicking.
func TestRegression_NilTableSourceNoPanic(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())
	if _, _, err := pg.Delete(nil).AllowGlobal().ToSQL(); err == nil {
		t.Fatal("expected error for Delete(nil)")
	}
	if _, _, err := pg.SelectCol(testUsers.ID).From(testUsers).Join(nil, deform.True()).ToSQL(); err == nil {
		t.Fatal("expected error for Select.Join(nil)")
	}
	if _, _, err := pg.Update(testUsers).Set(testUsers.Name, "a").Join(nil, deform.True()).Where(testUsers.ID.Eq(1)).ToSQL(); err == nil {
		t.Fatal("expected error for Update.Join(nil)")
	}
}

// Audit Minor #8: Manual BeginTx emits OpTxBegin, OpTxCommit, and OpTxRollback hooks.
func TestRegression_BeginTxEmitsLifecycleHooks(t *testing.T) {
	hk := &auditOpHook{}
	db := deform.NewClient(&auditBeginner{}, postgres.New(), deform.WithHooks(hk))
	tx, txCtx, err := db.BeginTx(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(txCtx); err != nil {
		t.Fatal(err)
	}
	tx2, txCtx2, err := db.BeginTx(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := tx2.Rollback(txCtx2); err != nil {
		t.Fatal(err)
	}
	want := []deform.OperationKind{deform.OpTxBegin, deform.OpTxCommit, deform.OpTxBegin, deform.OpTxRollback}
	if len(hk.ops) != len(want) {
		t.Fatalf("got hooks %v, want %v", hk.ops, want)
	}
	for i := range want {
		if hk.ops[i] != want[i] {
			t.Fatalf("hook[%d] = %v, want %v", i, hk.ops[i], want[i])
		}
	}
}
