package pg_test

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
	"github.com/ecospec/go-deform/pg"
)

var v2PartitionOrders = deform.NewTable(struct {
	deform.Meta `table:"part_orders" schema:"public"`
	ID          deform.Col[string]    `db:"id,pk,type:uuid"`
	CreatedAt   deform.Col[time.Time] `db:"created_at,type:timestamptz"`
	TenantID    deform.Col[int64]     `db:"tenant_id,type:bigint"`
	Status      deform.Col[int16]     `db:"status,type:smallint"`
}{})

func TestV2_EqAnyInUnnestAndLockSQL(t *testing.T) {
	pgB := deform.NewBuilder(postgres.New())
	sqB := deform.NewBuilder(sqlite.New())

	// EqAny with type:uuid emits ::uuid[]
	sqlAny, argsAny, err := pgB.SelectCol(v2PartitionOrders.ID).
		From(v2PartitionOrders).
		Where(pg.EqAny(v2PartitionOrders.ID, []string{"u1", "u2"})).
		ToSQL()
	if err != nil || sqlAny != `SELECT "part_orders"."id" FROM "public"."part_orders" WHERE "part_orders"."id" = ANY($1::uuid[])` || len(argsAny) != 1 {
		t.Fatalf("EqAny = %q args=%v err=%v", sqlAny, argsAny, err)
	}
	// Non-PG dialect guard on EqAny (both non-empty and empty).
	if _, _, err := sqB.SelectCol(v2PartitionOrders.ID).From(v2PartitionOrders).Where(pg.EqAny(v2PartitionOrders.ID, []string{"u1"})).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("SQLite EqAny = %v, want ErrUnsupportedByDialect", err)
	}
	if _, _, err := sqB.SelectCol(v2PartitionOrders.ID).From(v2PartitionOrders).Where(pg.EqAny(v2PartitionOrders.ID, nil)).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("SQLite EqAny(nil) = %v, want ErrUnsupportedByDialect", err)
	}

	// InUnnest2 & InUnnest3
	type key struct {
		ID  string
		At  time.Time
		TID int64
	}
	now := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	keys := []key{{ID: "u1", At: now, TID: 7}, {ID: "u2", At: now.Add(time.Hour), TID: 8}}
	sqlU2, argsU2, err := pgB.SelectCol(v2PartitionOrders.ID).
		From(v2PartitionOrders).
		Where(pg.InUnnest2(v2PartitionOrders.ID, v2PartitionOrders.CreatedAt, keys, func(k key) string { return k.ID }, func(k key) time.Time { return k.At })).
		ToSQL()
	wantU2 := `SELECT "part_orders"."id" FROM "public"."part_orders" WHERE ("part_orders"."id", "part_orders"."created_at") IN (SELECT * FROM UNNEST($1::uuid[], $2::timestamptz[]))`
	if err != nil || sqlU2 != wantU2 || len(argsU2) != 2 {
		t.Fatalf("InUnnest2 = %q args=%v err=%v", sqlU2, argsU2, err)
	}
	sqlU3, argsU3, err := pgB.SelectCol(v2PartitionOrders.ID).
		From(v2PartitionOrders).
		Where(pg.InUnnest3(v2PartitionOrders.ID, v2PartitionOrders.CreatedAt, v2PartitionOrders.TenantID, keys,
			func(k key) string { return k.ID }, func(k key) time.Time { return k.At }, func(k key) int64 { return k.TID })).
		ToSQL()
	if err != nil || !strings.Contains(sqlU3, `UNNEST($1::uuid[], $2::timestamptz[], $3::bigint[])`) || len(argsU3) != 3 {
		t.Fatalf("InUnnest3 = %q args=%v err=%v", sqlU3, argsU3, err)
	}
	// Empty InUnnest2 emits FALSE on PG and ErrUnsupportedByDialect on SQLite.
	sqlU2Empty, _, err := pgB.SelectCol(v2PartitionOrders.ID).
		From(v2PartitionOrders).
		Where(pg.InUnnest2(v2PartitionOrders.ID, v2PartitionOrders.CreatedAt, []key(nil), func(k key) string { return k.ID }, func(k key) time.Time { return k.At })).
		ToSQL()
	if err != nil || !strings.HasSuffix(sqlU2Empty, "WHERE FALSE") {
		t.Fatalf("empty InUnnest2 = %q err=%v", sqlU2Empty, err)
	}

	// Unnest2 table source.
	src, uID, uAt := pg.Unnest2("u", v2PartitionOrders.ID, v2PartitionOrders.CreatedAt, keys, func(k key) string { return k.ID }, func(k key) time.Time { return k.At })
	sqlJoin, _, err := pgB.Select2(v2PartitionOrders.ID, uAt).From(v2PartitionOrders).Join(src, deform.And(v2PartitionOrders.ID.EqCol(uID), v2PartitionOrders.CreatedAt.EqCol(uAt))).ToSQL()
	if err != nil || !strings.Contains(sqlJoin, `JOIN UNNEST($1::uuid[], $2::timestamptz[]) AS "u"("id", "created_at")`) {
		t.Fatalf("Unnest2 join = %q err=%v", sqlJoin, err)
	}

	// B7: Go int and custom named scalar types infer explicit PG array types; unknown custom struct returns error.
	type customUID int64
	type customCode string
	type unknownStruct struct{ X int }
	type untaggedTbl struct {
		deform.Meta `table:"unnest_untagged"`
		IntCol      deform.Col[int]           `db:"int_col"`
		UIDCol      deform.Col[customUID]     `db:"uid_col"`
		CodeCol     deform.Col[customCode]    `db:"code_col"`
		UnknownCol  deform.Col[unknownStruct] `db:"unk_col"`
	}
	ut := deform.NewTable(untaggedTbl{})
	type intKey struct {
		A int
		B customUID
		C customCode
	}
	intKeys := []intKey{{A: 1, B: 10, C: "c1"}}
	sqlIntU2, _, err := pgB.SelectCol(ut.IntCol).From(ut).Where(
		pg.InUnnest2(ut.IntCol, ut.CodeCol, intKeys, func(k intKey) int { return k.A }, func(k intKey) customCode { return k.C }),
	).ToSQL()
	if err != nil || !strings.Contains(sqlIntU2, `UNNEST($1::bigint[], $2::text[])`) {
		t.Fatalf("InUnnest2(int, customCode) = %q err=%v", sqlIntU2, err)
	}
	sqlNamedU3, _, err := pgB.SelectCol(ut.IntCol).From(ut).Where(
		pg.InUnnest3(ut.IntCol, ut.UIDCol, ut.CodeCol, intKeys,
			func(k intKey) int { return k.A },
			func(k intKey) customUID { return k.B },
			func(k intKey) customCode { return k.C }),
	).ToSQL()
	if err != nil || !strings.Contains(sqlNamedU3, `UNNEST($1::bigint[], $2::bigint[], $3::text[])`) {
		t.Fatalf("InUnnest3(int, customUID, customCode) = %q err=%v", sqlNamedU3, err)
	}
	if _, _, err := pgB.SelectCol(ut.IntCol).From(ut).Where(
		pg.InUnnest2(ut.UnknownCol, ut.IntCol, []intKey{{A: 1}}, func(intKey) unknownStruct { return unknownStruct{} }, func(k intKey) int { return k.A }),
	).ToSQL(); err == nil {
		t.Fatal("expected error for InUnnest2 with un-inferable custom struct type without type: tag")
	}

	// Lock & SetConfig ScalarExprs + dialect guard + Void.Scan.
	if sqlLock, argsLock, err := pgB.SelectCol(pg.AdvisoryXactLock("order:1")).ToSQL(); err != nil || sqlLock != "SELECT PG_ADVISORY_XACT_LOCK(HASHTEXTEXTENDED($1, 0))" || len(argsLock) != 1 {
		t.Fatalf("AdvisoryXactLock = %q %v err=%v", sqlLock, argsLock, err)
	}
	if sqlCfg, argsCfg, err := pgB.SelectCol(pg.SetConfig("app.tenant", "t1", true)).ToSQL(); err != nil || sqlCfg != "SELECT SET_CONFIG($1, $2, $3)" || len(argsCfg) != 3 {
		t.Fatalf("SetConfig = %q %v err=%v", sqlCfg, argsCfg, err)
	}
	if _, _, err := sqB.SelectCol(pg.AdvisoryXactLock("order:1")).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("SQLite AdvisoryXactLock = %v, want ErrUnsupportedByDialect", err)
	}
	var v pg.Void
	if err := v.Scan([]byte{}); err != nil {
		t.Fatalf("Void.Scan: %v", err)
	}
}

func TestV2_ArrayNullRejectionMultirangeAndTruncate(t *testing.T) {
	// B7: NULL in text & binary array rejected for non-pointer value types, allowed for pointer & sql.Null.
	var ints pg.Array[int64]
	if err := ints.Scan("{10,NULL,30}"); err == nil {
		t.Fatalf("expected NULL error for Array[int64], got %v", ints)
	}
	var nullInts pg.Array[sql.Null[int64]]
	if err := nullInts.Scan("{10,NULL,30}"); err != nil || len(nullInts) != 3 || nullInts[1].Valid {
		t.Fatalf("Array[sql.Null[int64]] = %+v err=%v", nullInts, err)
	}
	var ptrInts pg.Array[*int64]
	if err := ptrInts.Scan("{10,NULL,30}"); err != nil || len(ptrInts) != 3 || ptrInts[1] != nil || *ptrInts[2] != 30 {
		t.Fatalf("Array[*int64] = %+v err=%v", ptrInts, err)
	}

	// B7: Binary ndim > 1 rejected, timestamp infinity rejected, int16 overflow rejected.
	bin2D := make([]byte, 12+2*8)
	binary.BigEndian.PutUint32(bin2D[0:4], 2)   // ndim = 2
	binary.BigEndian.PutUint32(bin2D[8:12], 23) // int4
	if err := ints.Scan(bin2D); err == nil {
		t.Fatal("expected error for 2D binary array")
	}
	binInf := make([]byte, 12+8+4+8)
	binary.BigEndian.PutUint32(binInf[0:4], 1)
	binary.BigEndian.PutUint32(binInf[8:12], 1184) // timestamptz
	binary.BigEndian.PutUint32(binInf[12:16], 1)
	binary.BigEndian.PutUint32(binInf[16:20], 1)
	binary.BigEndian.PutUint32(binInf[20:24], 8)
	binary.BigEndian.PutUint64(binInf[24:32], uint64(math.MaxInt64))
	var tsArr pg.Array[time.Time]
	if err := tsArr.Scan(binInf); err == nil {
		t.Fatal("expected error for binary timestamp infinity")
	}
	var i16 pg.Array[int16]
	if err := i16.Scan([]any{int64(40000)}); err == nil {
		t.Fatal("expected int16 overflow error")
	}
	var u32 pg.Array[uint32]
	if err := u32.Scan([]any{int64(-1)}); err == nil {
		t.Fatal("expected uint32 negative overflow error")
	}

	// B1: Multirange malformed escape/quote returns error instead of panicking.
	var mr pg.Multirange[int32]
	for _, bad := range []string{`{"\}`, `{"[1,2)`} {
		if err := mr.Scan(bad); err == nil {
			t.Fatalf("expected error for malformed multirange %q", bad)
		}
	}

	// Mode().Filter(&deform.NoOpCond{}) omits FILTER clause.
	modeSQL, _, err := deform.NewBuilder(postgres.New()).SelectCol(pg.Mode[int16]().Filter(&deform.NoOpCond{}).WithinGroup(v2PartitionOrders.Status.Asc())).From(v2PartitionOrders).ToSQL()
	if err != nil || strings.Contains(modeSQL, "FILTER") {
		t.Fatalf("Mode Filter(*NoOpCond) = %q err=%v", modeSQL, err)
	}

	// Truncate nil receiver safety, non-PG rejection, and ExplainTarget/ExplainNode.
	var nilTrunc *pg.TruncateQuery
	if nilTrunc.RestartIdentity() != nil || nilTrunc.Cascade() != nil {
		t.Fatal("expected nil receiver safety on TruncateQuery")
	}
	if _, _, err := pg.Truncate(deform.NewBuilder(sqlite.New()), pg.TruncateOptions{}, v2PartitionOrders).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("SQLite Truncate ToSQL = %v, want ErrUnsupportedByDialect", err)
	}
	var nilSel *deform.SelectQuery[string]
	if _, _, err := pg.Explain(nilSel).ToSQL(); err == nil {
		t.Fatal("expected error on typed-nil ExplainTarget")
	}
	if expSQL, _, err := pg.ExplainNode(deform.Raw[int]("SELECT 1"), pg.ExplainFormat(pg.ExplainFormatJSON)).ToSQL(); err != nil || expSQL != "EXPLAIN (FORMAT JSON) SELECT 1" {
		t.Fatalf("ExplainNode = %q err=%v", expSQL, err)
	}

	// Truncate.Exec participates in WithinTx and respects WithReadOnly + hooks.
	rec := &pgMockDB{}
	var hookedOp deform.OperationKind
	client := deform.NewClient(rec, postgres.New(), deform.WithHooks(pgHookFunc(func(ctx context.Context, info *deform.HookInfo) (context.Context, func(deform.HookResult)) {
		hookedOp = info.Operation
		return ctx, nil
	})))
	if err := client.WithinTx(t.Context(), func(txCtx context.Context) error {
		_, err := pg.Truncate(client, pg.TruncateOptions{RestartIdentity: true}, v2PartitionOrders).Exec(txCtx)
		return err
	}); err != nil || hookedOp != deform.OpTruncate || len(rec.txExecs) != 1 {
		t.Fatalf("Truncate in WithinTx = err=%v op=%q txExecs=%v", err, hookedOp, rec.txExecs)
	}
	if err := client.WithinTx(t.Context(), func(txCtx context.Context) error {
		_, err := pg.Truncate(client, pg.TruncateOptions{}, v2PartitionOrders).Exec(txCtx)
		if !errors.Is(err, deform.ErrReadOnlyTx) {
			t.Fatalf("Truncate in ReadOnly = %v, want ErrReadOnlyTx", err)
		}
		return nil
	}, deform.WithReadOnly()); err != nil {
		t.Fatalf("ReadOnly tx failed: %v", err)
	}
}

type pgHookFunc func(context.Context, *deform.HookInfo) (context.Context, func(deform.HookResult))

func (f pgHookFunc) Before(ctx context.Context, info *deform.HookInfo) (context.Context, func(deform.HookResult)) {
	return f(ctx, info)
}

type pgMockRes int64

func (r pgMockRes) RowsAffected() (int64, error) { return int64(r), nil }
func (r pgMockRes) LastInsertId() (int64, error) { return 0, sql.ErrNoRows }

type pgMockDB struct{ txExecs []string }

func (d *pgMockDB) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return pgMockRes(0), nil
}
func (d *pgMockDB) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return nil, errors.New("unexpected query")
}
func (d *pgMockDB) BeginTx(context.Context, *deform.TxOptions) (deform.TxSession, error) {
	return &pgMockTx{db: d}, nil
}

type pgMockTx struct{ db *pgMockDB }

func (tx *pgMockTx) ExecContext(_ context.Context, q string, _ ...any) (deform.Result, error) {
	tx.db.txExecs = append(tx.db.txExecs, q)
	return pgMockRes(0), nil
}
func (tx *pgMockTx) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return nil, errors.New("unexpected query")
}
func (tx *pgMockTx) Commit(context.Context) error   { return nil }
func (tx *pgMockTx) Rollback(context.Context) error { return nil }
