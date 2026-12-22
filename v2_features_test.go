package deform_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
)

type v2OrdersTable struct {
	deform.Meta `table:"orders" schema:"sales"`
	ID          deform.Col[string]       `db:"id,pk,type:uuid"`
	CreatedAt   deform.Col[time.Time]    `db:"created_at,type:timestamptz"`
	Status      deform.Col[int16]        `db:"status,type:smallint"`
	Amount      deform.Col[string]       `db:"amount,type:numeric(38,18)"`
	OpUID       deform.NullCol[string]   `db:"op_uid,type:uuid"`
	Payload     deform.JSONCol[struct{}] `db:"payload,type:jsonb"`
	Balance     deform.Col[int64]        `db:"balance"`
	Name        deform.Col[string]       `db:"name"`
	Email       deform.Col[string]       `db:"email"`
}

func v2Orders() v2OrdersTable { return deform.NewTable(v2OrdersTable{}) }

func TestV2_TypeTagParsingAndInjectionGuards(t *testing.T) {
	o := v2Orders()
	pg := deform.NewBuilder(postgres.New())
	type item struct {
		ID    string
		OpUID *string
		Amt   string
	}
	v := deform.Values("v", []item{
		{ID: "00000000-0000-0000-0000-000000000001", OpUID: nil, Amt: "12.345"},
		{ID: "00000000-0000-0000-0000-000000000002", OpUID: new("00000000-0000-0000-0000-000000000099"), Amt: "0.000"},
	}, func(it item, w *deform.ValuesRowWriter) {
		w.Col(o.ID, it.ID)
		w.ColPtr(o.OpUID, it.OpUID)
		w.Col(o.Amount, it.Amt)
	})
	sqlStr, args, err := pg.Select3(v.Col(o.ID), v.NullCol(o.OpUID), v.Col(o.Amount)).From(v).ToSQL()
	if err != nil {
		t.Fatalf("Values ToSQL: %v", err)
	}
	want := `SELECT "v"."id", "v"."op_uid", "v"."amount" FROM (VALUES ($1::uuid, NULL::uuid, $2::numeric(38,18)), ($3, $4, $5)) AS "v"("id", "op_uid", "amount")`
	if sqlStr != want || len(args) != 5 {
		t.Fatalf("PG Values = %q args=%v\nwant %q", sqlStr, args, want)
	}

	// MySQL and SQLite VALUES rendering.
	mySQL, _, err := deform.NewBuilder(mysql.New()).Select2(v.Col(o.ID), v.NullCol(o.OpUID)).From(v).ToSQL()
	if err != nil || !strings.Contains(mySQL, "VALUES ROW(?, NULL, ?), ROW(?, ?, ?)") {
		t.Fatalf("MySQL Values = %q err=%v", mySQL, err)
	}
	sqSQL, _, err := deform.NewBuilder(sqlite.New()).Select2(v.Col(o.ID), v.NullCol(o.OpUID)).From(v).ToSQL()
	if err != nil || !strings.Contains(sqSQL, `SELECT ? AS "id", NULL AS "op_uid", ? AS "amount" UNION ALL SELECT ?, ?, ?`) {
		t.Fatalf("SQLite Values = %q err=%v", sqSQL, err)
	}

	// Reject SQL injection in type: tag and duplicate db columns.
	for _, fn := range []func(){
		func() {
			type bad struct {
				deform.Meta `table:"bad"`
				ID          deform.Col[string] `db:"id,type:uuid; DROP TABLE users"`
			}
			_ = deform.NewTable(bad{})
		},
		func() {
			type bad struct {
				deform.Meta `table:"bad"`
				ID          deform.Col[string] `db:"id,type:text -- comment"`
			}
			_ = deform.NewTable(bad{})
		},
		func() {
			type bad struct {
				deform.Meta `table:"bad"`
				A           deform.Col[int64] `db:"dup"`
				B           deform.Col[int64] `db:"dup"`
			}
			_ = deform.NewTable(bad{})
		},
	} {
		panicked := false
		func() {
			defer func() {
				if recover() != nil {
					panicked = true
				}
			}()
			fn()
		}()
		if !panicked {
			t.Fatal("expected NewTable panic on invalid type tag or duplicate db column")
		}
	}
}

func TestV2_UpdateBatchDialectsAndEdgeCases(t *testing.T) {
	o := v2Orders()
	type upd struct {
		ID      string
		Status  int16
		OpUID   *string
		Balance int64
	}
	items := []upd{
		{ID: "u1", Status: 0, OpUID: nil, Balance: 0},
		{ID: "u2", Status: 2, OpUID: new("op2"), Balance: 500},
	}

	// PostgreSQL: first row casts (including NULL::uuid), zero values preserved, extra WHERE + Returning.
	pgB := deform.NewBuilder(postgres.New())
	qPG := pgB.UpdateBatch(o, items, func(it upd, w *deform.UpdateRowWriter) {
		w.Match(o.ID, it.ID)
		w.Set(o.Status, it.Status)
		w.SetPtr(o.OpUID, it.OpUID)
		w.Set(o.Balance, it.Balance)
	}).Where(o.Balance.Gte(0))
	sqlPG, argsPG, err := qPG.ToSQL()
	if err != nil {
		t.Fatalf("PG UpdateBatch: %v", err)
	}
	wantPG := `UPDATE "sales"."orders" SET "status" = "_v"."status", "op_uid" = "_v"."op_uid", "balance" = "_v"."balance" FROM (VALUES ($1::uuid, $2::smallint, NULL::uuid, $3::bigint), ($4, $5, $6, $7)) AS "_v"("id", "status", "op_uid", "balance") WHERE ("orders"."id" = "_v"."id") AND "orders"."balance" >= $8`
	if sqlPG != wantPG || !reflect.DeepEqual(argsPG, []any{"u1", int16(0), int64(0), "u2", int16(2), "op2", int64(500), int64(0)}) {
		t.Fatalf("PG UpdateBatch = %q args=%#v\nwant %q", sqlPG, argsPG, wantPG)
	}

	// Column overlap between Match and Set disambiguates aliases (__m_ / __s_).
	sqlOverlap, _, err := pgB.UpdateBatch(o, items[:1], func(it upd, w *deform.UpdateRowWriter) {
		w.Match(o.Status, int16(1))
		w.Set(o.Status, int16(2))
	}).ToSQL()
	if err != nil || !strings.Contains(sqlOverlap, `AS "_v"("__m_status", "__s_status")`) || !strings.Contains(sqlOverlap, `SET "status" = "_v"."__s_status"`) || !strings.Contains(sqlOverlap, `WHERE ("orders"."status" = "_v"."__m_status")`) {
		t.Fatalf("overlap UpdateBatch = %q err=%v", sqlOverlap, err)
	}

	// SQLite: uses WITH "_v"(...) AS (VALUES ...) UPDATE ... FROM "_v".
	sqSQL, _, err := deform.NewBuilder(sqlite.New()).UpdateBatch(o, items, func(it upd, w *deform.UpdateRowWriter) {
		w.Match(o.ID, it.ID)
		w.Set(o.Status, it.Status)
		w.SetPtr(o.OpUID, it.OpUID)
	}).ToSQL()
	if err != nil || !strings.HasPrefix(sqSQL, `WITH "_v"("id", "status", "op_uid") AS (VALUES (?, ?, NULL), (?, ?, ?)) UPDATE "orders" SET "status" = "_v"."status", "op_uid" = "_v"."op_uid" FROM "_v"`) {
		t.Fatalf("SQLite UpdateBatch = %q err=%v", sqSQL, err)
	}

	// MySQL: uses UPDATE ... JOIN (VALUES ROW(...)) AS `_v`(...) ON ... SET ...
	mySQL, _, err := deform.NewBuilder(mysql.New()).UpdateBatch(o, items, func(it upd, w *deform.UpdateRowWriter) {
		w.Match(o.ID, it.ID)
		w.Set(o.Status, it.Status)
	}).ToSQL()
	if err != nil || !strings.Contains(mySQL, "JOIN (VALUES ROW(?, ?), ROW(?, ?)) AS `_v`(`id`, `status`) ON (`orders`.`id` = `_v`.`id`) SET `orders`.`status` = `_v`.`status`") {
		t.Fatalf("MySQL UpdateBatch = %q err=%v", mySQL, err)
	}
	if _, _, err := deform.NewBuilder(mysql.New()).UpdateBatch(o, items, func(it upd, w *deform.UpdateRowWriter) {
		w.Match(o.ID, it.ID)
		w.Set(o.Status, it.Status)
	}).ReturningCol(o.ID).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("MySQL UpdateBatch Returning err = %v, want ErrUnsupportedByDialect", err)
	}

	// Empty items parity with InsertBatch.
	emptyQ := pgB.UpdateBatch(o, []upd{}, func(upd, *deform.UpdateRowWriter) { t.Fatal("empty callback called") })
	if _, _, err := emptyQ.ToSQL(); !errors.Is(err, deform.ErrEmptyValues) {
		t.Fatalf("empty UpdateBatch ToSQL = %v, want ErrEmptyValues", err)
	}
	if chunks, err := emptyQ.ToSQLChunks(); err != nil || chunks != nil {
		t.Fatalf("empty UpdateBatch ToSQLChunks = %v, %v", chunks, err)
	}
	if res, err := emptyQ.Exec(t.Context()); err != nil {
		t.Fatalf("empty UpdateBatch Exec = %v", err)
	} else if n, _ := res.RowsAffected(); n != 0 {
		t.Fatalf("empty UpdateBatch RowsAffected = %d", n)
	}

	// CompileExec rejects BatchUpdateQuery.
	if _, err := deform.CompileExec(func(_ *deform.Params[int]) deform.ExecQuery { return qPG }); err == nil {
		t.Fatal("expected CompileExec to reject BatchUpdateQuery")
	}
}

func TestV2_RowGetMapSetErrAndColumnIdentity(t *testing.T) {
	o := v2Orders()
	planCalls := 0
	pg := deform.NewBuilder(postgres.New())
	qPlan := pg.Select(func(r *deform.Row) string {
		return r.GetMap(o.Name, func(s string) (string, error) {
			planCalls++
			return strings.ToUpper(s), nil
		})
	}).From(o)
	if _, _, err := qPlan.ToSQL(); err != nil {
		t.Fatalf("GetMap ToSQL: %v", err)
	}
	if planCalls != 0 {
		t.Fatalf("GetMap callback invoked %d times during planning, want 0", planCalls)
	}

	// Live scan via fake exec: verify GetMap, GetPtrMap, SetErr priority, and same-type swap detection.
	rows := &v2Rows{data: [][]any{{"alice", "op-1"}}}
	c := deform.NewClient(&v2Exec{rows: rows}, postgres.New())
	type view struct {
		Name string
		Op   string
	}
	got, err := c.Select(func(r *deform.Row) view {
		n := r.GetMap(o.Name, func(s string) (string, error) { return strings.ToUpper(s), nil })
		op := r.GetPtrMap(o.OpUID, func(p *string) (string, error) {
			if p == nil {
				return "none", nil
			}
			return *p, nil
		})
		return view{Name: n, Op: op}
	}).From(o).One(t.Context())
	if err != nil || got.Name != "ALICE" || got.Op != "op-1" {
		t.Fatalf("GetMap/GetPtrMap = %+v err=%v", got, err)
	}

	// SetErr error takes precedence over ErrInconsistentRowRead on early return.
	wantErr := errors.New("domain validation failed")
	rows2 := &v2Rows{data: [][]any{{"alice", "op-1"}}}
	c2 := deform.NewClient(&v2Exec{rows: rows2}, postgres.New())
	_, err = c2.Select(func(r *deform.Row) view {
		n := r.Get(o.Name)
		if !r.IsPlanning() {
			r.SetErr(wantErr)
			return view{} // intentionally skip reading second column
		}
		op := r.GetPtr(o.OpUID)
		_ = op
		return view{Name: n}
	}).From(o).One(t.Context())
	if !errors.Is(err, wantErr) {
		t.Fatalf("SetErr priority = %v, want %v", err, wantErr)
	}

	// Same-type column swap caught with ErrInconsistentRowRead.
	toggle := false
	rows3 := &v2Rows{data: [][]any{{"alice"}}}
	c3 := deform.NewClient(&v2Exec{rows: rows3}, postgres.New())
	_, err = c3.Select(func(r *deform.Row) string {
		if !toggle {
			toggle = true
			return r.Get(o.Name)
		}
		return r.Get(o.Email) // different string column at same slot!
	}).From(o).One(t.Context())
	if !errors.Is(err, deform.ErrInconsistentRowRead) {
		t.Fatalf("same-type column swap err = %v, want ErrInconsistentRowRead", err)
	}
}

func TestV2_ErgonomicsAndP0Regressions(t *testing.T) {
	o := v2Orders()
	pg := deform.NewBuilder(postgres.New())

	// IfPtr: nil -> NoOpCond, non-nil -> predicate without eager panic.
	var nilBal *int64
	sqlNoFilter, _, err := pg.SelectCol(o.ID).From(o).Where(deform.IfPtr(nilBal, o.Balance.Gt)).ToSQL()
	if err != nil || strings.Contains(sqlNoFilter, "WHERE") {
		t.Fatalf("IfPtr(nil) = %q err=%v", sqlNoFilter, err)
	}
	minBal := int64(50)
	sqlFilter, argsFilter, err := pg.SelectCol(o.ID).From(o).Where(deform.IfPtr(&minBal, o.Balance.Gt)).ToSQL()
	if err != nil || !strings.Contains(sqlFilter, `WHERE "orders"."balance" > $1`) || !reflect.DeepEqual(argsFilter, []any{int64(50)}) {
		t.Fatalf("IfPtr(50) = %q %v err=%v", sqlFilter, argsFilter, err)
	}

	// Excluded[V] across dialects.
	for _, tc := range []struct {
		d    dialect.Dialect
		want string
	}{
		{postgres.New(), `EXCLUDED."balance"`},
		{sqlite.New(), `EXCLUDED."balance"`},
		{mysql.New(), "`_excluded`.`balance`"},
		{mysql.New(mysql.WithLegacyValuesFunc()), "VALUES(`balance`)"},
	} {
		q := deform.NewBuilder(tc.d).Insert(o).Set(o.ID, "id1").Set(o.Balance, 10).
			OnConflict(o.ID).DoUpdate().
			SetExpr(o.Balance, o.Balance.AddExpr(deform.Excluded(o.Balance)))
		got, _, err := q.ToSQL()
		if err != nil || !strings.Contains(got, tc.want) {
			t.Fatalf("%s Excluded SQL = %q err=%v, want %q", tc.d.Name(), got, err, tc.want)
		}
	}

	// Params.Arg[V] method and ReturningCTE.Col automatic type inference.
	type filter struct{ Min int64 }
	cq := deform.MustCompileSelect(func(p *deform.Params[filter]) *deform.SelectQuery[string] {
		return pg.SelectCol(o.ID).From(o).Where(o.Balance.GtExpr(p.Arg(func(f filter) int64 { return f.Min }))).SelectQuery
	})
	if sqlStr, args := cq.Bind(filter{Min: 99}); !strings.Contains(sqlStr, `> $1`) || !reflect.DeepEqual(args, []any{int64(99)}) {
		t.Fatalf("Params.Arg Bind = %q %v", sqlStr, args)
	}
	ret := pg.Insert(o).Set(o.ID, "i1").ReturningCol(o.ID)
	rcte := deform.NewReturningCTE("ins", ret)
	inferredID := rcte.Col(o.ID) // automatic type inference (no [string])
	if sqlStr, _, err := pg.With(rcte).SelectCol(inferredID).From(rcte).ToSQL(); err != nil || !strings.Contains(sqlStr, `SELECT "ins"."id" FROM "ins"`) {
		t.Fatalf("ReturningCTE.Col inference = %q err=%v", sqlStr, err)
	}

	// B1: Raw E'\ does not panic, col$a$ is not misclassified as dollar-quote.
	if _, _, err := pg.SelectCol(deform.Raw[int](`E'\`)).From(o).ToCountSQL(); err != nil {
		// Error or clean SQL is fine; must NOT panic!
		_ = err
	}
	sqlDollar, argsDollar, err := pg.SelectCol(o.ID).From(o).Where(deform.RawCond(`col$a$ = ?`, 7)).ToSQL()
	if err != nil || !strings.Contains(sqlDollar, `col$a$ = $1`) || !reflect.DeepEqual(argsDollar, []any{7}) {
		t.Fatalf("col$a$ = %q %v err=%v", sqlDollar, argsDollar, err)
	}

	// B2: Post-set-op Where returns error instead of silently dropping predicate.
	q1 := pg.SelectCol(o.ID).From(o).Limit(10)
	q2 := pg.SelectCol(o.ID).From(o).Limit(10)
	if _, _, err := q1.Union(q2).Where(o.Balance.Gt(0)).ToSQL(); err == nil {
		t.Fatal("expected post-Union Where to fail")
	}

	// B3: OrWhere inner conditions joined by AND.
	sqlOr, _, err := pg.SelectCol(o.ID).From(o).Where(o.Balance.Gt(1), o.Status.Eq(1)).OrWhere(o.Balance.Lt(0), o.Status.Eq(2)).ToSQL()
	wantOr := `WHERE (("orders"."balance" > $1 AND "orders"."status" = $2) OR ("orders"."balance" < $3 AND "orders"."status" = $4))`
	if err != nil || !strings.Contains(sqlOr, wantOr) {
		t.Fatalf("OrWhere SQL = %q err=%v, want %q", sqlOr, err, wantOr)
	}

	// B4: MySQL ASC NULLS LAST and DESC NULLS FIRST rewrite.
	myOrd, _, err := deform.NewBuilder(mysql.New()).SelectCol(o.ID).From(o).OrderBy(o.OpUID.Asc().NullsLast(), o.Balance.Desc().NullsFirst()).ToSQL()
	if err != nil || !strings.Contains(myOrd, "ORDER BY (`orders`.`op_uid` IS NULL) ASC, `orders`.`op_uid` ASC, (`orders`.`balance` IS NOT NULL) ASC, `orders`.`balance` DESC") {
		t.Fatalf("MySQL OrderExpr = %q err=%v", myOrd, err)
	}

	// B5: NoOpCond rejected in JOIN ON and MERGE WHEN AND.
	o2 := deform.Alias(o, "o2")
	if _, _, err := pg.SelectCol(o.ID).From(o).Join(o2, deform.NoOpCond{}).ToSQL(); err == nil {
		t.Fatal("expected Join(NoOpCond) error")
	}
	if _, _, err := pg.Merge(o).Using(o2, o.ID.EqCol(o2.ID)).WhenMatchedAnd(deform.NoOpCond{}).DoNothing().ToSQL(); err == nil {
		t.Fatal("expected Merge WhenMatchedAnd(NoOpCond) error")
	}

	// B6: Scalar subquery COUNT(*) inside Raw does NOT falsely wrap ToCountSQL; JSONB_AGG DOES wrap.
	cntSub, _, err := pg.SelectCol(deform.Raw[int64](`(SELECT COUNT(*) FROM sales.orders)`)).From(o).ToCountSQL()
	if err != nil || strings.Contains(cntSub, "_deform_cnt") {
		t.Fatalf("scalar subquery Raw Count falsely wrapped: %q err=%v", cntSub, err)
	}
	cntAgg, _, err := pg.SelectCol(deform.Raw[string](`JSONB_AGG("orders"."id")`)).From(o).ToCountSQL()
	if err != nil || !strings.Contains(cntAgg, "_deform_cnt") {
		t.Fatalf("JSONB_AGG Count missing subquery wrap: %q err=%v", cntAgg, err)
	}

	// B8: SQLite OnConflict().DoUpdate() missing target errors; Insert(Only(o)) rejected.
	if _, _, err := deform.NewBuilder(sqlite.New()).Insert(o).Set(o.ID, "a").OnConflict().DoUpdate().Set(o.Balance, 1).ToSQL(); err == nil {
		t.Fatal("expected SQLite OnConflict().DoUpdate() missing target error")
	}
	if _, _, err := pg.Insert(deform.Only(o)).Set(o.ID, "a").ToSQL(); err == nil {
		t.Fatal("expected Insert(Only(o)) error")
	}

	// B9: Same table name across two different structs cannot bypass ErrForeignColumn.
	type twinOrders struct {
		deform.Meta `table:"orders" schema:"sales"`
		ID          deform.Col[string] `db:"id"`
	}
	twin := deform.NewTable(twinOrders{})
	if _, _, err := pg.Update(o).Set(twin.ID, "x").AllowGlobal().ToSQL(); !errors.Is(err, deform.ErrForeignColumn) {
		t.Fatalf("twin struct ErrForeignColumn = %v", err)
	}

	// Track 1: ForUpdate requires tx at exec time (PG/MySQL -> ErrNoActiveTx, SQLite -> ErrUnsupportedByDialect).
	pgExec := deform.NewClient(&v2Exec{rows: &v2Rows{}}, postgres.New())
	if _, err := pgExec.SelectCol(o.ID).From(o).ForUpdate().All(t.Context()); !errors.Is(err, deform.ErrNoActiveTx) {
		t.Fatalf("PG autocommit ForUpdate = %v, want ErrNoActiveTx", err)
	}
	sqExec := deform.NewClient(&v2Exec{rows: &v2Rows{}}, sqlite.New())
	if _, err := sqExec.SelectCol(o.ID).From(o).ForUpdate().All(t.Context()); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("SQLite autocommit ForUpdate = %v, want ErrUnsupportedByDialect", err)
	}
	// External deform.Node slice usability.
	nodes := []deform.Node{o.ID, o.Status}
	if sqlStr, _, err := pg.SelectCol(o.ID).From(o).GroupBy(nodes...).ToSQL(); err != nil || !strings.Contains(sqlStr, `GROUP BY "orders"."id", "orders"."status"`) {
		t.Fatalf("deform.Node slice GroupBy = %q err=%v", sqlStr, err)
	}
}

type v2Exec struct{ rows *v2Rows }

func (e *v2Exec) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return v2Result(1), nil
}
func (e *v2Exec) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return e.rows, nil
}

type v2Result int64

func (r v2Result) RowsAffected() (int64, error) { return int64(r), nil }
func (r v2Result) LastInsertId() (int64, error) { return 0, sql.ErrNoRows }

type v2Rows struct {
	data [][]any
	idx  int
}

func (r *v2Rows) Next() bool {
	if r.idx >= len(r.data) {
		return false
	}
	r.idx++
	return true
}
func (r *v2Rows) Scan(dest ...any) error {
	row := r.data[r.idx-1]
	for i, d := range dest {
		switch ptr := d.(type) {
		case *string:
			*ptr = row[i].(string)
		case *sql.Null[string]:
			if row[i] == nil {
				*ptr = sql.Null[string]{}
			} else {
				*ptr = sql.Null[string]{V: row[i].(string), Valid: true}
			}
		case *sql.NullString:
			if row[i] == nil {
				*ptr = sql.NullString{}
			} else {
				*ptr = sql.NullString{String: row[i].(string), Valid: true}
			}
		default:
			reflect.ValueOf(d).Elem().Set(reflect.ValueOf(row[i]))
		}
	}
	return nil
}
func (r *v2Rows) Close() error { return nil }
func (r *v2Rows) Err() error   { return nil }

type rtCountingDB struct {
	commits   int
	rollbacks int
	rows      *v2Rows
}

func (d *rtCountingDB) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return v2Result(1), nil
}
func (d *rtCountingDB) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	if d.rows != nil {
		return d.rows, nil
	}
	return &v2Rows{}, nil
}
func (d *rtCountingDB) PrepareContext(context.Context, string) (deform.PreparedStmt, error) {
	return &rtMockStmt{db: d}, nil
}
func (d *rtCountingDB) BeginTx(context.Context, *deform.TxOptions) (deform.TxSession, error) {
	return &rtCountingTx{db: d}, nil
}

type rtCountingTx struct{ db *rtCountingDB }

func (t *rtCountingTx) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return v2Result(1), nil
}
func (t *rtCountingTx) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return t.db.QueryContext(context.Background(), "")
}
func (t *rtCountingTx) PrepareContext(context.Context, string) (deform.PreparedStmt, error) {
	return &rtMockStmt{db: t.db}, nil
}
func (t *rtCountingTx) Commit(context.Context) error   { t.db.commits++; return nil }
func (t *rtCountingTx) Rollback(context.Context) error { t.db.rollbacks++; return nil }

type rtMockStmt struct{ db *rtCountingDB }

func (s *rtMockStmt) ExecContext(context.Context, ...any) (deform.Result, error) {
	return v2Result(1), nil
}
func (s *rtMockStmt) QueryContext(context.Context, ...any) (deform.Rows, error) {
	return s.db.QueryContext(context.Background(), "")
}
func (s *rtMockStmt) Close() error { return nil }

type rtPanicHook struct{ op deform.OperationKind }

func (h rtPanicHook) Before(ctx context.Context, info *deform.HookInfo) (context.Context, func(deform.HookResult)) {
	if info.Operation == h.op {
		panic("hook boom")
	}
	return ctx, nil
}

type rtCustomID int64

func TestV2_RedTeamRegressions(t *testing.T) {
	// B1: Strict SQL type grammar rejects operator/function injection while allowing valid SQL/PG types.
	for _, fn := range []func(){
		func() {
			type bad struct {
				deform.Meta `table:"bad"`
				Flag        deform.NullCol[bool] `db:"flag,type:boolean OR pg_try_advisory_lock(987654)"`
			}
			_ = deform.NewTable(bad{})
		},
		func() {
			type bad struct {
				deform.Meta `table:"bad"`
				ID          deform.Col[int64] `db:"id,type:bigint UNION SELECT 1"`
			}
			_ = deform.NewTable(bad{})
		},
		func() {
			type bad struct {
				deform.Meta `table:"bad"`
				Name        deform.Col[string] `db:"name,type:text foo bar"`
			}
			_ = deform.NewTable(bad{})
		},
		func() {
			type bad struct {
				deform.Meta `table:"bad"`
				Num         deform.Col[string] `db:"num,type:numeric(1,2,3)"`
			}
			_ = deform.NewTable(bad{})
		},
	} {
		panicked := false
		func() {
			defer func() {
				if recover() != nil {
					panicked = true
				}
			}()
			fn()
		}()
		if !panicked {
			t.Fatal("expected NewTable panic on SQL type injection payload")
		}
	}

	// Valid standard multi-word, qualified, array, and PostGIS SQL types still accepted.
	type validTypesTable struct {
		deform.Meta `table:"valid_types"`
		A           deform.Col[float64]   `db:"a,type:double precision"`
		B           deform.Col[time.Time] `db:"b,type:timestamp(6) with time zone"`
		C           deform.Col[string]    `db:"c,type:character varying(64)"`
		D           deform.Col[string]    `db:"d,type:interval day to second(3)"`
		E           deform.Col[string]    `db:"e,type:public.my_enum"`
		F           deform.Col[string]    `db:"f,type:geometry(Point, 4326)"`
		G           deform.Col[string]    `db:"g,type:uuid[]"`
	}
	_ = deform.NewTable(validTypesTable{})

	// B2: Panic in PreparedQuery getter, Update hook.Before, and Select hook.Before MUST release inUse and rollback.
	o := v2Orders()
	type req struct{ ID *string }
	compiledQ, err := deform.CompileSelect(func(p *deform.Params[req]) *deform.SelectQuery[string] {
		return deform.NewBuilder(postgres.New()).Select(func(r *deform.Row) string { return r.Get(o.Name) }).
			From(o).Where(o.ID.EqExpr(deform.Arg(p, func(r req) string { return *r.ID })))
	})
	if err != nil {
		t.Fatalf("CompileQuery: %v", err)
	}
	t.Run("B2_PreparedGetterPanicRollsBack", func(t *testing.T) {
		db := &rtCountingDB{}
		c := deform.NewClient(db, postgres.New())
		pq, err := compiledQ.WithClient(c).Prepare(t.Context())
		if err != nil {
			t.Fatalf("Prepare: %v", err)
		}
		defer func() { _ = pq.Close() }()
		func() {
			defer func() { _ = recover() }()
			_ = c.WithinTx(t.Context(), func(txCtx context.Context) error {
				_, _ = pq.All(txCtx, req{ID: nil}) // panics inside evalArgs!
				return nil
			})
		}()
		if db.commits != 0 || db.rollbacks != 1 {
			t.Fatalf("commits=%d rollbacks=%d, want 0/1", db.commits, db.rollbacks)
		}
	})
	t.Run("B2_UpdateHookPanicRollsBack", func(t *testing.T) {
		db := &rtCountingDB{}
		c := deform.NewClient(db, postgres.New(), deform.WithHooks(rtPanicHook{op: deform.OpUpdate}))
		func() {
			defer func() { _ = recover() }()
			_ = c.WithinTx(t.Context(), func(txCtx context.Context) error {
				_, _ = c.Update(o).Set(o.Balance, 1).Where(o.ID.Eq("1")).Exec(txCtx)
				return nil
			})
		}()
		if db.commits != 0 || db.rollbacks != 1 {
			t.Fatalf("commits=%d rollbacks=%d, want 0/1", db.commits, db.rollbacks)
		}
	})
	t.Run("B2_SelectHookPanicRollsBack", func(t *testing.T) {
		db := &rtCountingDB{}
		c := deform.NewClient(db, postgres.New(), deform.WithHooks(rtPanicHook{op: deform.OpSelect}))
		func() {
			defer func() { _ = recover() }()
			_ = c.WithinTx(t.Context(), func(txCtx context.Context) error {
				_, _ = c.SelectCol(o.Name).From(o).All(txCtx)
				return nil
			})
		}()
		if db.commits != 0 || db.rollbacks != 1 {
			t.Fatalf("commits=%d rollbacks=%d, want 0/1", db.commits, db.rollbacks)
		}
	})

	// B4: BeginTx hookedTxSession.Commit MUST honor rollbackOnly and rollback instead of committing.
	t.Run("B4_BeginTxCommitHonorsRollbackOnly", func(t *testing.T) {
		db := &rtCountingDB{}
		c := deform.NewClient(db, postgres.New())
		sess, txCtx, err := c.BeginTx(t.Context())
		if err != nil {
			t.Fatalf("BeginTx: %v", err)
		}
		_ = c.WithinTx(txCtx, func(context.Context) error { return errors.New("inner fail") })
		if err := sess.Commit(txCtx); !errors.Is(err, deform.ErrTxRollbackOnly) {
			t.Fatalf("BeginTx Commit err = %v, want ErrTxRollbackOnly", err)
		}
		if db.commits != 0 || db.rollbacks != 1 {
			t.Fatalf("commits=%d rollbacks=%d, want 0/1", db.commits, db.rollbacks)
		}
	})

	// B6.1 + B6.2 + B6.3: Untagged default PG casts, auto parameter-limit chunking, and _v alias collision avoidance.
	t.Run("B6_UntaggedCastsAutoChunkAndAliasAvoidance", func(t *testing.T) {
		type untaggedTable struct {
			deform.Meta `table:"rt_untagged"`
			ID          deform.Col[int64]        `db:"id,pk"`
			UserID      deform.Col[rtCustomID]   `db:"user_id"`
			Score       deform.NullCol[int64]    `db:"score"`
			Active      deform.Col[bool]         `db:"active"`
			Payload     deform.JSONCol[struct{}] `db:"payload"`
		}
		ut := deform.NewTable(untaggedTable{})
		pgB := deform.NewBuilder(postgres.New())
		type item struct {
			ID     int64
			UID    rtCustomID
			Score  *int64
			Active bool
		}
		sqlStr, _, err := pgB.UpdateBatch(ut, []item{
			{ID: 1, UID: 10, Score: nil, Active: true},
			{ID: 2, UID: 20, Score: new(int64(99)), Active: false},
		}, func(it item, w *deform.UpdateRowWriter) {
			w.Match(ut.ID, it.ID)
			w.Set(ut.UserID, it.UID)
			w.SetPtr(ut.Score, it.Score)
			w.Set(ut.Active, it.Active)
			w.SetJSON(ut.Payload, struct{}{})
		}).ToSQL()
		if err != nil {
			t.Fatalf("untagged UpdateBatch ToSQL: %v", err)
		}
		for _, want := range []string{"$1::bigint", "$2::bigint", "NULL::bigint", "$3::boolean", "$4::jsonb"} {
			if !strings.Contains(sqlStr, want) {
				t.Fatalf("expected %q in SQL: %s", want, sqlStr)
			}
		}

		// Auto parameter-limit chunking: 20,000 rows x 4 non-null cols = 80,000 params -> 2 chunks <= 65535 each.
		big := make([]item, 20000)
		for i := range big {
			big[i] = item{ID: int64(i + 1), UID: rtCustomID(i + 1), Score: new(int64(i)), Active: true}
		}
		bigQ := pgB.UpdateBatch(ut, big, func(it item, w *deform.UpdateRowWriter) {
			w.Match(ut.ID, it.ID)
			w.Set(ut.UserID, it.UID)
			w.SetPtr(ut.Score, it.Score)
			w.Set(ut.Active, it.Active)
		}).Where(ut.ID.Gt(0)) // +1 fixed param -> avail = 65534 -> 16383 rows/chunk (65532 + 1 = 65533 <= 65535)
		if _, _, err := bigQ.ToSQL(); err == nil {
			t.Fatal("expected multi-chunk ToSQL error for 80,000 params")
		}
		chunks, err := bigQ.ToSQLChunks()
		if err != nil {
			t.Fatalf("ToSQLChunks: %v", err)
		}
		if len(chunks) != 2 {
			t.Fatalf("len(chunks) = %d, want 2", len(chunks))
		}
		totalArgs := 0
		for i, ch := range chunks {
			if len(ch.Args) > 65535 {
				t.Fatalf("chunk %d has %d args > 65535", i, len(ch.Args))
			}
			totalArgs += len(ch.Args)
		}
		if totalArgs != 80002 { // 80,000 row args + 1 WHERE arg per chunk x 2
			t.Fatalf("totalArgs = %d, want 80002", totalArgs)
		}

		// _v alias collision avoidance (target table aliased "_v").
		aliased := deform.Alias(ut, "_v")
		aliasSQL, _, err := pgB.UpdateBatch(aliased, []item{{ID: 1, UID: 10, Active: true}}, func(it item, w *deform.UpdateRowWriter) {
			w.Match(aliased.ID, it.ID)
			w.Set(aliased.Active, it.Active)
		}).ToSQL()
		if err != nil {
			t.Fatalf("aliased _v UpdateBatch: %v", err)
		}
		if !strings.Contains(aliasSQL, `AS "_v_1"(`) || !strings.Contains(aliasSQL, `"_v"."id" = "_v_1"."id"`) {
			t.Fatalf("expected _v_1 disambiguation in SQL: %s", aliasSQL)
		}
	})

	// Non-Blocking #3: Row.GetMap / GetPtrMap with nil fn fails fast during planning (even on 0 rows).
	t.Run("GetMapNilFnFailsAtPlanTime", func(t *testing.T) {
		pgB := deform.NewBuilder(postgres.New())
		q1 := pgB.Select(func(r *deform.Row) string {
			return r.GetMap[string, string](o.Name, nil)
		}).From(o)
		if _, _, err := q1.ToSQL(); err == nil {
			t.Fatal("expected GetMap(col, nil) to fail during planning/ToSQL")
		}
		q2 := pgB.Select(func(r *deform.Row) string {
			return r.GetPtrMap[string, string](o.OpUID, nil)
		}).From(o)
		if _, _, err := q2.ToSQL(); err == nil {
			t.Fatal("expected GetPtrMap(col, nil) to fail during planning/ToSQL")
		}
	})

	// Non-Blocking #1: >4096 dynamic InSchema rotates cleanly without panics or wrong schema bindings.
	t.Run("InSchemaOver4096Dynamic", func(t *testing.T) {
		pgB := deform.NewBuilder(postgres.New())
		for i := 0; i < 4200; i++ {
			ns := "t_" + strconv.Itoa(i)
			s := deform.InSchema(o, ns)
			if i == 0 || i == 4199 {
				sqlStr, _, err := pgB.SelectCol(s.ID).From(s).ToSQL()
				if err != nil || !strings.Contains(sqlStr, fmt.Sprintf(`"%s"."orders"`, ns)) {
					t.Fatalf("InSchema(%s) SQL = %q err=%v", ns, sqlStr, err)
				}
			}
		}
	})
}
