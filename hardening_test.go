package deform

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
	"github.com/ecospec/go-deform/internal/ast"
)

type hMeta struct {
	VIP    int     `json:"vip"`
	Score  float64 `json:"score"`
	Active bool    `json:"active"`
	Tag    string  `json:"tag"`
}

func hardeningTables() (
	users struct {
		Meta   `table:"users" schema:"auth"`
		ID     Col[int64]      `db:"id,pk"`
		Name   Col[string]     `db:"name"`
		Status Col[string]     `db:"status,default"`
		Role   NullCol[string] `db:"role"`
		Data   JSONCol[hMeta]  `db:"meta"`
	},
	orders struct {
		Meta   `table:"orders"`
		ID     Col[int64] `db:"id,pk"`
		UserID Col[int64] `db:"user_id"`
		Amount Col[int64] `db:"amount"`
	},
) {
	users = NewTable(users)
	orders = NewTable(orders)
	return users, orders
}

type hRows struct {
	data         [][]any
	idx          int
	closed       bool
	err, scanErr error
}

func (r *hRows) Next() bool {
	if r.idx >= len(r.data) {
		return false
	}
	r.idx++
	return true
}

func (r *hRows) Scan(dest ...any) error {
	if r.scanErr != nil {
		return r.scanErr
	}
	row := r.data[r.idx-1]
	for i, d := range dest {
		switch p := d.(type) {
		case *int64:
			*p = row[i].(int64)
		case *string:
			*p = row[i].(string)
		case *bool:
			*p = row[i].(bool)
		default:
			return sql.ErrNoRows
		}
	}
	return nil
}

func (r *hRows) Err() error   { return r.err }
func (r *hRows) Close() error { r.closed = true; return nil }

type hExecResult int64

func (hExecResult) LastInsertId() (int64, error)   { return 0, nil }
func (r hExecResult) RowsAffected() (int64, error) { return int64(r), nil }

type hStmt struct {
	exec       *hExec
	sql        string
	closed     bool
	queryCount int
	execCount  int
}

func (s *hStmt) ExecContext(ctx context.Context, args ...any) (Result, error) {
	if s.closed {
		return nil, errors.New("sql: statement is closed")
	}
	s.execCount++
	return s.exec.ExecContext(ctx, s.sql, args...)
}

func (s *hStmt) QueryContext(ctx context.Context, args ...any) (Rows, error) {
	if s.closed {
		return nil, errors.New("sql: statement is closed")
	}
	s.queryCount++
	return s.exec.QueryContext(ctx, s.sql, args...)
}

func (s *hStmt) Close() error {
	s.closed = true
	return nil
}

type hExec struct {
	execCalls        []string
	execCtxCancelled []bool
	queryCalls       []string
	rowsQueue        []*hRows
	tx               *hTx
}

func (e *hExec) ExecContext(ctx context.Context, query string, _ ...any) (Result, error) {
	e.execCalls = append(e.execCalls, query)
	e.execCtxCancelled = append(e.execCtxCancelled, ctx.Err() != nil)
	return hExecResult(1), nil
}

func (e *hExec) QueryContext(_ context.Context, query string, _ ...any) (Rows, error) {
	e.queryCalls = append(e.queryCalls, query)
	if len(e.rowsQueue) > 0 {
		r := e.rowsQueue[0]
		e.rowsQueue = e.rowsQueue[1:]
		return r, nil
	}
	return &hRows{}, nil
}

func (e *hExec) PrepareContext(_ context.Context, query string) (PreparedStmt, error) {
	return &hStmt{exec: e, sql: query}, nil
}

func (e *hExec) BeginTx(context.Context, *TxOptions) (TxSession, error) {
	if e.tx != nil {
		return e.tx, nil
	}
	return &hTx{hExec: &hExec{}}, nil
}

type hTx struct {
	*hExec
	committed  bool
	rolledBack bool
	stmts      []*hStmt
}

func (t *hTx) Commit(context.Context) error {
	t.committed = true
	for _, s := range t.stmts {
		s.closed = true
	}
	return nil
}

func (t *hTx) Rollback(context.Context) error {
	t.rolledBack = true
	for _, s := range t.stmts {
		s.closed = true
	}
	return nil
}

func (t *hTx) PrepareContext(_ context.Context, query string) (PreparedStmt, error) {
	s := &hStmt{exec: t.hExec, sql: query}
	t.stmts = append(t.stmts, s)
	return s, nil
}

func TestHardening_RT02_CountAggregatesAndDuplicates(t *testing.T) {
	u, o := hardeningTables()
	pg := NewBuilder(postgres.New())
	my := NewBuilder(mysql.New())

	// Ungrouped aggregate must wrap into _deform_cnt so Count() yields 1 instead of COUNT(*).
	for _, tc := range []struct {
		name string
		q    interface{ ToCountSQL() (string, []any, error) }
		want string
	}{
		{"CountAll", pg.SelectCol(CountAll()).From(u), `SELECT COUNT(*) FROM (SELECT COUNT(*) FROM "auth"."users") AS "_deform_cnt"`},
		{"SumExpr", pg.SelectCol(Sum(o.Amount).Add(1)).From(o), `SELECT COUNT(*) FROM (SELECT COUNT(*) FROM "orders") AS "_deform_cnt"`},
		{"CaseWithAgg", pg.SelectCol(When(CountAll().Gt(0), Val(int64(1))).Else(Val(int64(0)))).From(u), `SELECT COUNT(*) FROM (SELECT COUNT(*) FROM "auth"."users") AS "_deform_cnt"`},
		{"RawAgg", pg.SelectCol(Raw[int64]("COUNT(*)")).From(u), `SELECT COUNT(*) FROM (SELECT COUNT(*) FROM "auth"."users") AS "_deform_cnt"`},
		// Window OVER (...) is NOT an ungrouped aggregate; fast count stays un-wrapped.
		{"WindowOverNotWrapped", pg.SelectCol(Sum(o.Amount).Over(Window().PartitionBy(o.UserID))).From(o), `SELECT COUNT(*) FROM "orders"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := tc.q.ToCountSQL()
			if err != nil || got != tc.want {
				t.Fatalf("ToCountSQL() = %q, err=%v; want %q", got, err, tc.want)
			}
		})
	}

	// Duplicate column names inside _deform_cnt (both id from users & orders, and unnamed expressions)
	// must be disambiguated so MySQL never hits Error 1060.
	type pair struct{ A, B int64 }
	qDupCols := my.Select(func(r *Row) pair {
		return pair{r.Get(u.ID), r.Get(o.ID)}
	}).From(u).Join(o, o.UserID.EqCol(u.ID)).GroupBy(u.ID, o.ID)
	sqlStr, _, err := qDupCols.ToCountSQL()
	wantMy := "SELECT COUNT(*) FROM (SELECT `users`.`id`, `orders`.`id` AS `_deform_c0` FROM `users` JOIN `orders` ON `orders`.`user_id` = `users`.`id` GROUP BY `users`.`id`, `orders`.`id`) AS `_deform_cnt`"
	if err != nil || sqlStr != wantMy {
		t.Fatalf("dup col count = %q, err=%v; want %q", sqlStr, err, wantMy)
	}

	// Duplicate explicit aliases in _deform_cnt keep first and replace second alias cleanly (not AS x AS _deform_c0).
	qDupAlias := my.Select(func(r *Row) pair {
		return pair{r.Get(u.ID.As("x")), r.Get(o.ID.As("x"))}
	}).From(u).Join(o, o.UserID.EqCol(u.ID)).Distinct()
	sqlAlias, _, err := qDupAlias.ToCountSQL()
	wantAlias := "SELECT COUNT(*) FROM (SELECT DISTINCT `users`.`id` AS `x`, `orders`.`id` AS `_deform_c0` FROM `users` JOIN `orders` ON `orders`.`user_id` = `users`.`id`) AS `_deform_cnt`"
	if err != nil || sqlAlias != wantAlias {
		t.Fatalf("dup alias count = %q, err=%v; want %q", sqlAlias, err, wantAlias)
	}

	// Two unnamed expressions inside _deform_cnt also disambiguate cleanly.
	qTwoAggs := my.Select(func(r *Row) pair {
		return pair{r.Get(Val(int64(1))), r.Get(Val(int64(2)))}
	}).From(u).Distinct()
	sqlTwoAggs, argsTwo, err := qTwoAggs.ToCountSQL()
	wantTwo := "SELECT COUNT(*) FROM (SELECT DISTINCT ? AS `_deform_c0`, ? AS `_deform_c1` FROM `users`) AS `_deform_cnt`"
	if err != nil || sqlTwoAggs != wantTwo || !slices.Equal(argsTwo, []any{int64(1), int64(2)}) {
		t.Fatalf("two unnamed count = %q %v err=%v", sqlTwoAggs, argsTwo, err)
	}
}

func TestHardening_RT03_RawLexerQuotesAndComments(t *testing.T) {
	u, _ := hardeningTables()
	pg := postgres.New()
	my := mysql.New()

	for _, tc := range []struct {
		name    string
		d       dialect.Dialect
		node    ast.Node
		wantSQL string
		wantArg []any
	}{
		{
			"PGJSONBQuestionAndDollarQuote",
			pg,
			RawCond(`meta ?? ? AND $tag$has ? and ??$tag$ = ? AND /* outer /* ? */ ? */ ? = 'ok'`, "vip", "ok", u.Name),
			`meta ? $1 AND $tag$has ? and ??$tag$ = $2 AND /* outer /* ? */ ? */ "users"."name" = 'ok'`,
			[]any{"vip", "ok"},
		},
		{
			"SingleQuoteAndLineComment",
			pg,
			RawCond(`name = 'who?''what?' -- ignore ? here`+"\nAND ? = ?", u.Name, "alice"),
			`name = 'who?''what?' -- ignore ? here` + "\nAND \"users\".\"name\" = $1",
			[]any{"alice"},
		},
		{
			"PGEscapeString",
			pg,
			RawCond(`name = E'it\'s ?' AND ? > ?`, u.ID, int64(5)),
			`name = E'it\'s ?' AND "users"."id" > $1`,
			[]any{int64(5)},
		},
		{
			"MySQLBackslashAndBacktick",
			my,
			RawCond("`why?` = 'don\\'t ?' AND name = ? -- ?\n", "bob"),
			"`why?` = 'don\\'t ?' AND name = ? -- ?\n",
			[]any{"bob"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sqlStr, args, err := ast.Compile(tc.d, tc.node)
			if err != nil || sqlStr != tc.wantSQL || !slices.Equal(args, tc.wantArg) {
				t.Fatalf("got %q %v err=%v; want %q %v", sqlStr, args, err, tc.wantSQL, tc.wantArg)
			}
		})
	}
}

func TestHardening_RT04_IdentifierNULAndEmptyValidation(t *testing.T) {
	u, _ := hardeningTables()
	pg := NewBuilder(postgres.New())

	if _, _, err := pg.SelectCol(u.Name.As("")).From(u).ToSQL(); err == nil {
		t.Fatal("expected error for empty As alias")
	}
	if _, _, err := pg.SelectCol(u.Name.As("bad\x00alias")).From(u).ToSQL(); !errors.Is(err, errNULIdentifier) {
		t.Fatalf("expected NUL error for As alias, got %v", err)
	}
	if _, _, err := pg.SelectCol(u.ID).From(Alias(u, "u\x00x")).ToSQL(); err == nil {
		t.Fatal("expected error for NUL in table Alias")
	}
	if _, _, err := pg.WithSchema("s\x00x").SelectCol(u.ID).From(u).ToSQL(); err == nil {
		t.Fatal("expected error for NUL in client WithSchema")
	}
	if _, _, err := pg.Insert(u).Set(u.Name, "a").OnConflictConstraint("").DoNothing().ToSQL(); err == nil {
		t.Fatal("expected error for empty OnConflictConstraint")
	}
	if _, _, err := pg.Insert(u).Set(u.Name, "a").OnConflictConstraint("uk\x00x").DoNothing().ToSQL(); !errors.Is(err, errNULIdentifier) {
		t.Fatalf("expected NUL error for OnConflictConstraint, got %v", err)
	}
	for _, name := range []string{"", "   ", "bad\x00cte"} {
		cb := NewCTE(name)
		idCol := cb.ColAs(u.ID, "id")
		cte := cb.From(u)
		if _, _, err := pg.With(cte).SelectCol(idCol).From(cte).ToSQL(); err == nil {
			t.Fatalf("expected error for invalid CTE name %q", name)
		}
		sb := NewSub(name)
		sCol := sb.ColAs(u.ID, "id")
		sub := sb.From(u)
		if _, _, err := pg.SelectCol(sCol).From(sub).ToSQL(); err == nil {
			t.Fatalf("expected error for invalid subquery alias %q", name)
		}
	}
}

func TestHardening_RT06_BatchSetOptDefaultAndSQLiteChunks(t *testing.T) {
	u, _ := hardeningTables()
	type item struct {
		Name   string
		Status *string
	}
	items := []item{{Name: "alice", Status: nil}, {Name: "bob", Status: new("vip")}}

	// Non-nil vs nil default column on PG & MySQL emits DEFAULT; SetPtr on NullCol emits NULL.
	pgSQL, pgArgs, err := NewBuilder(postgres.New()).InsertBatch(u, items, func(it item, w *RowWriter) {
		w.Set(u.Name, it.Name)
		w.SetOrDefault(u.Status, it.Status)
		w.SetPtr(u.Role, nil)
	}).ToSQL()
	wantPG := `INSERT INTO "auth"."users" ("name", "status", "role") VALUES ($1, DEFAULT, NULL), ($2, $3, NULL)`
	if err != nil || pgSQL != wantPG || !slices.Equal(pgArgs, []any{"alice", "bob", "vip"}) {
		t.Fatalf("PG batch default = %q %v err=%v", pgSQL, pgArgs, err)
	}

	// SQLite splits mixed default/non-default rows into column-omitting chunks cleanly on Exec / ToSQLChunks.
	sqExec := &hExec{}
	sq := NewClient(sqExec, sqlite.New())
	qMixed := sq.InsertBatch(u, items, func(it item, w *RowWriter) {
		w.Set(u.Name, it.Name)
		w.SetOrDefault(u.Status, it.Status)
	})
	if _, _, err := qMixed.ToSQL(); err == nil {
		t.Fatal("expected ToSQL error on multi-chunk SQLite default batch")
	}
	chunks, err := qMixed.ToSQLChunks()
	if err != nil || len(chunks) != 2 {
		t.Fatalf("SQLite default chunks = %+v, err=%v", chunks, err)
	}
	if chunks[0].SQL != `INSERT INTO "users" ("name") VALUES (?)` || chunks[1].SQL != `INSERT INTO "users" ("name", "status") VALUES (?, ?)` {
		t.Fatalf("unexpected chunk SQL: %+v", chunks)
	}
	if _, err := qMixed.Exec(t.Context()); err != nil || len(sqExec.execCalls) != 2 {
		t.Fatalf("Exec = %v, calls=%v", err, sqExec.execCalls)
	}

	// SQLite all-default single-column batch emits DEFAULT VALUES.
	qAllDef := sq.InsertBatch(u, []item{{}}, func(_ item, w *RowWriter) {
		w.SetDefault(u.Status)
	})
	defSQL, _, err := qAllDef.ToSQL()
	if err != nil || defSQL != `INSERT INTO "users" DEFAULT VALUES` {
		t.Fatalf("SQLite all-default = %q, err=%v", defSQL, err)
	}

	// Empty batch Exec is no-op, ToSQL errors with ErrEmptyValues, fn == nil errors cleanly.
	if res, err := sq.InsertBatch(u, []item{}, func(item, *RowWriter) {}).Exec(t.Context()); err != nil {
		t.Fatalf("empty batch Exec = %v", err)
	} else if n, _ := res.RowsAffected(); n != 0 {
		t.Fatalf("empty batch rows = %d", n)
	}
	if _, _, err := sq.InsertBatch(u, []item{}, func(item, *RowWriter) {}).ToSQL(); !errors.Is(err, ErrEmptyValues) {
		t.Fatalf("empty batch ToSQL = %v, want ErrEmptyValues", err)
	}
	if _, _, err := sq.InsertBatch(u, items, nil).ToSQL(); err == nil {
		t.Fatal("expected error for nil InsertBatch writer callback")
	}
}

func TestHardening_RT07_WriteDeduplicationLastWriteWins(t *testing.T) {
	u, _ := hardeningTables()
	pg := NewBuilder(postgres.New())

	updSQL, updArgs, err := pg.Update(u).
		Set(u.Name, "first").
		Set(u.Status, "active").
		Set(u.Name, "second").
		Where(u.ID.Eq(1)).
		ToSQL()
	wantUpd := `UPDATE "auth"."users" SET "name" = $1, "status" = $2 WHERE "users"."id" = $3`
	if err != nil || updSQL != wantUpd || !slices.Equal(updArgs, []any{"second", "active", int64(1)}) {
		t.Fatalf("Update dedup = %q %v err=%v", updSQL, updArgs, err)
	}

	batchSQL, batchArgs, err := pg.InsertBatch(u, []int{1}, func(v int, w *RowWriter) {
		w.Set(u.Name, "first")
		w.Set(u.Status, "init")
		w.Set(u.Name, "last")
	}).ToSQL()
	wantBatch := `INSERT INTO "auth"."users" ("name", "status") VALUES ($1, $2)`
	if err != nil || batchSQL != wantBatch || !slices.Equal(batchArgs, []any{"last", "init"}) {
		t.Fatalf("InsertBatch dedup = %q %v err=%v", batchSQL, batchArgs, err)
	}

	// InsertFrom duplicate columns must error cleanly.
	if _, _, err := pg.InsertFrom(u).Cols(u.Name, u.Name).Query(pg.SelectCol(u.Name).From(u)).ToSQL(); err == nil {
		t.Fatal("expected error for duplicate InsertFrom.Cols")
	}
}

type hHook func(context.Context, *HookInfo) (context.Context, func(HookResult))

func (h hHook) Before(ctx context.Context, info *HookInfo) (context.Context, func(HookResult)) {
	return h(ctx, info)
}

func TestHardening_RT08_PanicRecoveryRecordsHookErr(t *testing.T) {
	u, _ := hardeningTables()
	var seen []HookResult
	hook := hHook(func(ctx context.Context, _ *HookInfo) (context.Context, func(HookResult)) {
		return ctx, func(res HookResult) { seen = append(seen, res) }
	})
	exec := &hExec{rowsQueue: []*hRows{
		{data: [][]any{{int64(1)}}},
		{data: [][]any{{int64(2)}}},
		{data: [][]any{{int64(3)}}},
	}}
	client := NewClient(exec, postgres.New(), WithHooks(hook))

	runAndCatch := func(fn func()) {
		t.Helper()
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected panic to re-panic")
			}
		}()
		fn()
	}

	panicMapper := func(r *Row) int64 {
		v := r.Get(u.ID)
		if v > 0 {
			panic("boom")
		}
		return v
	}

	runAndCatch(func() { _, _ = client.Select(panicMapper).From(u).All(t.Context()) })
	compiled := MustCompileSelect(func(*Params[struct{}]) *SelectQuery[int64] {
		return client.Select(panicMapper).From(u)
	})
	runAndCatch(func() { _, _ = compiled.One(t.Context(), struct{}{}) })
	prep, err := compiled.Prepare(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer prep.Close()
	runAndCatch(func() {
		for _, err := range prep.Iter(t.Context(), struct{}{}) {
			_ = err
		}
	})

	if len(seen) != 3 {
		t.Fatalf("hook count = %d, want 3", len(seen))
	}
	for i, res := range seen {
		if res.Err == nil || !strings.Contains(res.Err.Error(), "boom") {
			t.Fatalf("hook[%d] = %+v, want non-nil panic error", i, res)
		}
	}
}

func TestHardening_RT09_JSONPathPointersAndNullTypes(t *testing.T) {
	u, _ := hardeningTables()
	d := postgres.New()
	for _, tc := range []struct {
		name string
		node ast.Node
		want string
	}{
		{"PtrString", u.Data.Path[*string]("$.tag"), `("users"."meta" #>> '{tag}')`},
		{"PtrInt", u.Data.Path[*int64]("$.vip"), `("users"."meta" #>> '{vip}')::bigint`},
		{"NullString", u.Data.Path[sql.Null[string]]("$.tag"), `("users"."meta" #>> '{tag}')`},
		{"SqlNullString", u.Data.Path[sql.NullString]("$.tag"), `("users"."meta" #>> '{tag}')`},
		{"NullBool", u.Data.Path[sql.Null[bool]]("$.active"), `("users"."meta" #>> '{active}')::boolean`},
		{"JSONStruct", u.Data.Path[JSON[hMeta]]("$"), `("users"."meta" #> '{}')`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := ast.Compile(d, tc.node)
			if err != nil || got != tc.want {
				t.Fatalf("got %q err=%v, want %q", got, err, tc.want)
			}
		})
	}
}

func TestHardening_RT10_NilAndZeroSafety(t *testing.T) {
	u, _ := hardeningTables()
	pg := NewBuilder(postgres.New())
	var nilSel *SelectQuery[int64]
	var nilColQ *ColQuery[int64]
	var nilIns *InsertQuery
	var nilBatch *BatchInsertQuery
	var nilFrom *InsertFromQuery
	var nilUpd *UpdateQuery
	var nilDel *DeleteQuery
	var nilRet *ReturningQuery[int64]
	var nilSub *SubQuery
	var nilCTE *RecursiveCTE
	var nilComp *CompiledQuery[int64, int64]
	var nilPrep *PreparedQuery[int64, int64]
	var nilCompE *CompiledExec[int64]
	var nilPrepE *PreparedExec[int64]
	var zeroCol Col[int64]
	var zeroExpr ScalarExpr[int64]
	var zeroOrder OrderExpr

	// None of these may panic and all compilation/execution calls must error cleanly.
	exprs := []ast.Node{
		zeroCol,
		zeroExpr,
		zeroExpr.Eq(1),
		zeroExpr.Add(1),
		Not(BoolExpr((*notNode)(nil))),
		Coalesce[int64](nil, zeroCol),
		CastInt[int64](nil),
		Scalar[int64](nilColQ),
		Exists(nil),
		Count[int64](nil),
		AggExpr[int64]{}.Filter(u.ID.Gt(0)),
		AggExpr[int64]{}.Over(Window()),
		WindowFuncExpr[int64]{}.Over(Window()),
		Lag[int64](nil, 1).Over(Window()),
		u.Data.PathInt("$.x"), // checked via invalid zero JSONCol below
		JSONCol[hMeta]{}.PathInt("$.x"),
		JSONCol[hMeta]{}.Contains(hMeta{}),
		When[int64](u.ID.Gt(0), nil).Else(Val(int64(1))),
		When[int64](u.ID.Gt(0), Val(int64(1))).Else(nil),
		Raw[int64]("?", (*SubQuery)(nil)),
	}
	for i, n := range exprs {
		if i == 14 {
			continue
		}
		if _, _, err := ast.Compile(postgres.New(), n); err == nil {
			t.Fatalf("exprs[%d] compiled unexpectedly without error", i)
		}
	}

	type userTable struct {
		Meta `table:"users"`
		ID   Col[int64] `db:"id,pk"`
	}
	var zeroUserTable userTable
	var nilTableMeta *tableMeta
	type sqlAble interface{ ToSQL() (string, []any, error) }
	queries := []sqlAble{
		pg.Select[int64](nil),
		pg.SelectCol[int64](nil),
		pg.SelectCol(u.ID).From(nil),
		pg.SelectCol(u.ID).From(zeroUserTable),
		pg.SelectCol(u.ID).From(nilTableMeta),
		pg.SelectCol(u.ID).From(nilSub),
		pg.SelectCol(u.ID).From(nilCTE),
		pg.SelectCol(u.ID).From(u).Join(nil, True()),
		pg.SelectCol(u.ID).From(u).Join(zeroUserTable, True()),
		pg.SelectCol(u.ID).From(u).Join(nilTableMeta, True()),
		pg.SelectCol(u.ID).From(u).Join(nilSub, True()),
		pg.SelectCol(u.ID).From(u).Join(nilCTE, True()),
		pg.SelectCol(u.ID).From(u).OrderBy(zeroOrder),
		pg.SelectCol(u.ID).From(u).LimitExpr(nil),
		pg.SelectCol(u.ID).From(u).OffsetExpr(nil),
		pg.With(nilCTE).SelectCol(u.ID).From(u),
		pg.With(nilSub).SelectCol(u.ID).From(u),
		nilSel.Where(u.ID.Eq(1)),
		nilColQ,
		nilSub.Where(u.ID.Eq(1)),
		nilIns.Set(u.ID, 1),
		pg.Insert(nil).Set(u.ID, 1),
		pg.Insert(zeroUserTable).Set(u.ID, 1),
		pg.Insert(nilTableMeta).Set(u.ID, 1),
		pg.Insert(u).SetExpr(u.ID, nil),
		pg.InsertFrom(u).Cols(u.ID).Query(nil),
		nilBatch.BatchSize(1),
		nilFrom.Query(nil),
		nilUpd.Set(u.ID, 1),
		pg.Update(u).From(nil).AllowGlobal().Set(u.ID, 1),
		nilDel.Where(u.ID.Eq(1)),
		pg.Delete(u).Using(nil).AllowGlobal(),
		pg.Insert(u).Set(u.Name, "x").OnConflict().DoUpdate().Done().Returning(func(*Row) int64 { return 0 }),
		pg.Insert(u).Set(u.Name, "x").Returning(func(*Row) int64 { return 0 }),
		nilRet,
		nilIns.OnConflict(u.ID).DoUpdate().Set(u.ID, 1),
		pg.Insert(u).Set(u.Name, "x").Returning[int64](nil),
	}
	for i, q := range queries {
		if _, _, err := q.ToSQL(); err == nil {
			t.Fatalf("queries[%d] compiled without error", i)
		}
	}
	if _, err := nilSel.All(t.Context()); err == nil {
		t.Fatal("nil SelectQuery.All should error")
	}
	if _, err := nilSel.One(t.Context()); err == nil {
		t.Fatal("nil SelectQuery.One should error")
	}
	if _, err := nilComp.All(t.Context(), 1); err == nil {
		t.Fatal("nil CompiledQuery.All should error")
	}
	if _, err := nilPrep.One(t.Context(), 1); err == nil {
		t.Fatal("nil PreparedQuery.One should error")
	}
	if _, err := nilCompE.Exec(t.Context(), 1); err == nil {
		t.Fatal("nil CompiledExec.Exec should error")
	}
	if _, err := nilPrepE.Exec(t.Context(), 1); err == nil {
		t.Fatal("nil PreparedExec.Exec should error")
	}
	if _, err := CompileReturning(func(*Params[int64]) *ReturningQuery[int64] {
		return pg.Insert(u).Set(u.Name, "x").Returning[int64](nil)
	}); err == nil {
		t.Fatal("CompileReturning with nil mapper should error")
	}
}

func TestHardening_RT11_SetOpOrderByAliasLockAndDedupe(t *testing.T) {
	u, o := hardeningTables()
	pg := NewBuilder(postgres.New())
	my := NewBuilder(mysql.New())

	// OrderBy using As(...) alias expression AND bare column when projection used As(...)
	q1 := pg.SelectCol(u.Name.As("uname")).From(u)
	q2 := pg.SelectCol(u.Name.As("uname")).From(u)
	sqlAs, _, err := q1.Union(q2).OrderBy(u.Name.As("uname").Asc()).ToSQL()
	wantAs := `SELECT "users"."name" AS "uname" FROM "auth"."users" UNION SELECT "users"."name" AS "uname" FROM "auth"."users" ORDER BY "uname" ASC`
	if err != nil || sqlAs != wantAs {
		t.Fatalf("setop As order = %q err=%v; want %q", sqlAs, err, wantAs)
	}
	sqlOrigCol, _, err := q1.Union(q2).OrderBy(u.Name.Desc()).ToSQL()
	wantOrig := `SELECT "users"."name" AS "uname" FROM "auth"."users" UNION SELECT "users"."name" AS "uname" FROM "auth"."users" ORDER BY "uname" DESC`
	if err != nil || sqlOrigCol != wantOrig {
		t.Fatalf("setop orig col -> alias order = %q err=%v; want %q", sqlOrigCol, err, wantOrig)
	}

	// ForUpdate / ForShare on compound query must return ErrUnsupportedByDialect while Count still succeeds.
	if _, _, err := q1.Union(q2).ForUpdate().ToSQL(); !errors.Is(err, ErrUnsupportedByDialect) {
		t.Fatalf("Union.ForUpdate = %v, want ErrUnsupportedByDialect", err)
	}
	if cntSQL, _, err := q1.Union(q2).ForUpdate().ToCountSQL(); err != nil || !strings.HasPrefix(cntSQL, "SELECT COUNT(*)") {
		t.Fatalf("Union.ForUpdate.ToCountSQL = %q err=%v", cntSQL, err)
	}

	// MySQL duplicate column names in _deform_set derived wrappers deduplicated automatically.
	type pair struct{ A, B int64 }
	mq1 := my.Select(func(r *Row) pair { return pair{r.Get(u.ID), r.Get(o.ID)} }).From(u).Join(o, o.UserID.EqCol(u.ID)).Limit(2)
	mq2 := my.Select(func(r *Row) pair { return pair{r.Get(u.ID), r.Get(o.ID)} }).From(u).Join(o, o.UserID.EqCol(u.ID)).Limit(2)
	sqlSetMy, _, err := mq1.Union(mq2).ToSQL()
	wantSetMy := "SELECT * FROM (SELECT `users`.`id`, `orders`.`id` AS `_deform_c0` FROM `users` JOIN `orders` ON `orders`.`user_id` = `users`.`id` LIMIT 2) AS `_deform_set` UNION SELECT * FROM (SELECT `users`.`id`, `orders`.`id` AS `_deform_c0` FROM `users` JOIN `orders` ON `orders`.`user_id` = `users`.`id` LIMIT 2) AS `_deform_set`"
	if err != nil || sqlSetMy != wantSetMy {
		t.Fatalf("mysql setop dedup = %q err=%v; want %q", sqlSetMy, err, wantSetMy)
	}
}

func TestHardening_RT12_RT13_RT14_RT15_AndHelpers(t *testing.T) {
	u, _ := hardeningTables()
	pg := NewBuilder(postgres.New())
	my := NewBuilder(mysql.New())
	sq := NewBuilder(sqlite.New())

	// RT-12: MySQL rejects Insert(Alias(...)) while PG allows it.
	au := Alias(u, "u")
	if _, _, err := my.Insert(au).Set(au.Name, "a").ToSQL(); !errors.Is(err, ErrUnsupportedByDialect) {
		t.Fatalf("mysql Insert(Alias) = %v, want ErrUnsupportedByDialect", err)
	}
	if _, _, err := pg.Insert(au).Set(au.Name, "a").ToSQL(); err != nil {
		t.Fatalf("pg Insert(Alias) = %v", err)
	}

	// RT-13: One() preserves LimitExpr without wrapping with Limit(1).
	exec := &hExec{rowsQueue: []*hRows{{data: [][]any{{int64(7)}}}}}
	pgExec := pg.WithExecutor(exec)
	v, err := pgExec.SelectCol(u.ID).From(u).LimitExpr(Val(2)).One(t.Context())
	if err != nil || v != 7 || !strings.HasSuffix(exec.queryCalls[0], `LIMIT $1`) {
		t.Fatalf("One with LimitExpr = %d %v sql=%q", v, err, exec.queryCalls)
	}

	// RT-14: WithClient checks full dialect options (SchemaMode, LegacyValues, PreserveTimeArg).
	compiledMySel := MustCompileSelect(func(p *Params[int64]) *SelectQuery[int64] {
		return my.SelectCol(u.ID).From(u).Where(u.ID.EqExpr(p.Value())).SelectQuery
	})
	if _, err := compiledMySel.WithClient(NewClient(exec, mysql.New(mysql.WithSchemaMode(mysql.SchemaAsDatabase)))).All(t.Context(), 1); err == nil {
		t.Fatal("expected MySQL SchemaAsDatabase mismatch error in WithClient")
	}
	if _, err := compiledMySel.WithClient(NewClient(exec, mysql.New(mysql.WithSchemaMode(mysql.SchemaAsPrefix)))).All(t.Context(), 1); err == nil {
		t.Fatal("expected MySQL SchemaAsPrefix mismatch error in WithClient")
	}
	compiledMy := MustCompileExec(func(p *Params[string]) ExecQuery {
		return my.Insert(u).SetExpr(u.Name, p.Value()).OnConflict(u.Name).DoUpdate().SetExcluded(u.Name).Done()
	})
	if _, err := compiledMy.WithClient(NewClient(exec, mysql.New(mysql.WithLegacyValuesFunc()))).Exec(t.Context(), "a"); err == nil {
		t.Fatal("expected LegacyValues mismatch error in WithClient")
	}
	compiledSQ := MustCompileSelect(func(p *Params[int64]) *SelectQuery[int64] {
		return sq.SelectCol(u.ID).From(u).Where(u.ID.EqExpr(p.Value())).SelectQuery
	})
	if _, err := compiledSQ.WithClient(NewClient(exec, sqlite.New(sqlite.WithPreserveTimeArg()))).All(t.Context(), 1); err == nil {
		t.Fatal("expected PreserveTimeArg mismatch error in WithClient")
	}
	if _, err := compiledSQ.WithClient(NewClient(exec, sqlite.New(sqlite.WithSchemaMode(sqlite.SchemaAsAttached)))).All(t.Context(), 1); err == nil {
		t.Fatal("expected SQLite SchemaAsAttached mismatch error in WithClient")
	}

	// RT-15: Multi-chunk BatchInsertQuery.ToSQL() and Returning().ToSQL() error cleanly, ToSQLChunks() returns all chunks.
	batch3 := pg.InsertBatch(u, []string{"a", "b", "c"}, func(s string, w *RowWriter) { w.Set(u.Name, s) }).BatchSize(2)
	if _, _, err := batch3.ToSQL(); err == nil {
		t.Fatal("expected multi-chunk BatchInsertQuery.ToSQL error")
	}
	if chunks, err := batch3.ToSQLChunks(); err != nil || len(chunks) != 2 {
		t.Fatalf("BatchInsert ToSQLChunks = %d err=%v", len(chunks), err)
	}
	ret3 := batch3.ReturningCol(u.ID)
	if _, _, err := ret3.ToSQL(); err == nil {
		t.Fatal("expected multi-chunk ReturningQuery.ToSQL error")
	}
	if chunks, err := ret3.ToSQLChunks(); err != nil || len(chunks) != 2 {
		t.Fatalf("Returning ToSQLChunks = %d err=%v", len(chunks), err)
	}

	// New helpers: ForUpdateSkipLocked, ForUpdateNoWait, CastBool, LikeEscaped/ILikeContains, OneOrNil, Exists.
	if sqlSkip, _, err := pg.SelectCol(u.ID).From(u).ForUpdateSkipLocked().ToSQL(); err != nil || !strings.HasSuffix(sqlSkip, "FOR UPDATE SKIP LOCKED") {
		t.Fatalf("ForUpdateSkipLocked = %q err=%v", sqlSkip, err)
	}
	if sqlNoWait, _, err := pg.SelectCol(u.ID).From(u).ForUpdateNoWait().ToSQL(); err != nil || !strings.HasSuffix(sqlNoWait, "FOR UPDATE NOWAIT") {
		t.Fatalf("ForUpdateNoWait = %q err=%v", sqlNoWait, err)
	}
	if EscapeLike(`a!b%c_d\e`) != `a!!b!%c!_d\e` {
		t.Fatalf("EscapeLike = %q", EscapeLike(`a!b%c_d\e`))
	}
	likeSQL, likeArgs, err := my.SelectCol(u.ID).From(u).Where(u.Name.ILikeContains("100%_!a")).ToSQL()
	wantLike := "SELECT `users`.`id` FROM `users` WHERE LOWER(`users`.`name`) LIKE LOWER(?) ESCAPE '!'"
	if err != nil || likeSQL != wantLike || !slices.Equal(likeArgs, []any{"%100!%!_!!a%"}) {
		t.Fatalf("ILikeContains = %q %v err=%v", likeSQL, likeArgs, err)
	}
	if castPG, _, err := pg.SelectCol(CastBool(Val(1))).ToSQL(); err != nil || castPG != "SELECT (CAST($1 AS BIGINT) <> 0)" {
		t.Fatalf("CastBool(int) = %q err=%v", castPG, err)
	}
	if castPGBool, _, err := pg.SelectCol(CastBool(Val(true))).ToSQL(); err != nil || castPGBool != "SELECT CAST($1 AS BOOLEAN)" {
		t.Fatalf("CastBool(bool) = %q err=%v", castPGBool, err)
	}
	ex := &hExec{rowsQueue: []*hRows{{}, {data: [][]any{{int64(1)}}}, {}, {data: [][]any{{int64(1)}}}}}
	cl := NewClient(ex, postgres.New())
	if _, ok, err := cl.SelectCol(u.ID).From(u).OneOrNil(t.Context()); err != nil || ok {
		t.Fatalf("OneOrNil empty = %v, %v", ok, err)
	}
	if v, ok, err := cl.SelectCol(u.ID).From(u).OneOrNil(t.Context()); err != nil || !ok || v != 1 {
		t.Fatalf("OneOrNil hit = %d, %v, %v", v, ok, err)
	}
	if ok, err := cl.SelectCol(u.ID).From(u).Exists(t.Context()); err != nil || ok {
		t.Fatalf("Exists empty = %v, %v", ok, err)
	}
	if ok, err := cl.SelectCol(u.ID).From(u).Where(u.Name.Eq("a")).OrderBy(u.ID.Desc()).Limit(10).Exists(t.Context()); err != nil || !ok {
		t.Fatalf("Exists hit = %v, %v", ok, err)
	}
}

func TestHardening_F03_F14_TxPreparedAndSavepointWithoutCancel(t *testing.T) {
	u, _ := hardeningTables()

	// F14 + v2 dirty-write guard: when child spCtx is canceled while outer txCtx stays alive,
	// Savepoint rolls back and releases with a bounded non-cancelled cleanup context and returns context.Canceled,
	// while the outer transaction stays healthy and commits.
	rootExec := &hExec{tx: &hTx{hExec: &hExec{}}}
	c := NewClient(rootExec, postgres.New())
	err := c.WithinTx(t.Context(), func(txCtx context.Context) error {
		spCtx, spCancel := context.WithCancel(txCtx)
		defer spCancel()
		spErr := c.Savepoint(spCtx, func(context.Context) error {
			spCancel() // cancel child savepoint ctx, callback returns nil (swallows cancel)
			return nil
		})
		if !errors.Is(spErr, context.Canceled) {
			t.Fatalf("savepoint after child ctx cancel = %v, want context.Canceled", spErr)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("outer tx failed after clean child-canceled savepoint: %v", err)
	}
	if len(rootExec.tx.execCalls) != 3 ||
		rootExec.tx.execCalls[0] != `SAVEPOINT "sp_1"` ||
		rootExec.tx.execCalls[1] != `ROLLBACK TO SAVEPOINT "sp_1"` ||
		rootExec.tx.execCalls[2] != `RELEASE SAVEPOINT "sp_1"` {
		t.Fatalf("unexpected tx execs: %v", rootExec.tx.execCalls)
	}
	if rootExec.tx.execCtxCancelled[1] || rootExec.tx.execCtxCancelled[2] {
		t.Fatal("savepoint cleanup received cancelled context")
	}

	// F03: PreparedQuery & PreparedExec prepared inside WithinTx/BeginTx reject post-commit/post-rollback reuse cleanly.
	compiledSel := MustCompileSelect(func(p *Params[int64]) *SelectQuery[int64] {
		return NewBuilder(postgres.New()).SelectCol(u.ID).From(u).Where(u.ID.EqExpr(p.Value())).SelectQuery
	}).WithClient(c)
	compiledUpd := MustCompileExec(func(p *Params[int64]) ExecQuery {
		return NewBuilder(postgres.New()).Update(u).Set(u.Name, "x").Where(u.ID.EqExpr(p.Value()))
	}).WithClient(c)

	var txPQ *PreparedQuery[int64, int64]
	var txPE *PreparedExec[int64]
	var staleTxCtx context.Context
	rootExec.tx = &hTx{hExec: &hExec{rowsQueue: []*hRows{{data: [][]any{{int64(1)}}}}}}
	if err := c.WithinTx(t.Context(), func(txCtx context.Context) error {
		staleTxCtx = txCtx
		var err error
		if txPQ, err = compiledSel.Prepare(txCtx); err != nil {
			return err
		}
		if txPE, err = compiledUpd.Prepare(txCtx); err != nil {
			return err
		}
		// Valid inside nested savepoint of same tx!
		return c.Savepoint(txCtx, func(spCtx context.Context) error {
			if _, err := txPQ.One(spCtx, 1); err != nil {
				return err
			}
			_, err := txPE.Exec(spCtx, 1)
			return err
		})
	}); err != nil {
		t.Fatalf("WithinTx prepare failed: %v", err)
	}
	for _, callCtx := range []context.Context{t.Context(), staleTxCtx} {
		if _, err := txPQ.One(callCtx, 1); !errors.Is(err, ErrStmtClosed) || !strings.Contains(err.Error(), "deform:") {
			t.Fatalf("post-commit PreparedQuery = %v", err)
		}
		if _, err := txPE.Exec(callCtx, 1); !errors.Is(err, ErrStmtClosed) || !strings.Contains(err.Error(), "deform:") {
			t.Fatalf("post-commit PreparedExec = %v", err)
		}
	}

	// BeginTx + Commit post-commit check too.
	rootExec.tx = &hTx{hExec: &hExec{}}
	sess, txCtx, err := c.BeginTx(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	p2, err := compiledSel.Prepare(txCtx)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := p2.One(txCtx, 1); !errors.Is(err, ErrStmtClosed) || !strings.Contains(err.Error(), "deform:") {
		t.Fatalf("post-BeginTx-Commit = %v", err)
	}
}

func TestHardening_R2_NilTupleClientCaseAnchorAndCtxGuards(t *testing.T) {
	u, _ := hardeningTables()
	pg := NewBuilder(postgres.New())
	var nilCtx context.Context

	checkErrNoPanic := func(name string, fn func() error) {
		t.Helper()
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("%s panicked: %v", name, r)
			}
		}()
		if err := fn(); err == nil {
			t.Fatalf("%s expected error, got nil", name)
		}
	}

	var nilT2 *Tuple2Query[int64, string]
	var nilT3 *Tuple3Query[int64, string, string]
	var nilT4 *Tuple4Query[int64, string, string, int64]
	var nilT5 *Tuple5Query[int64, string, string, int64, string]
	checkErrNoPanic("nilT2.From", func() error { _, _, e := nilT2.From(u).ToSQL(); return e })
	checkErrNoPanic("nilT2.Where", func() error { _, _, e := nilT2.Where(True()).ToSQL(); return e })
	checkErrNoPanic("nilT2.ForUpdateSkipLocked", func() error { _, _, e := nilT2.ForUpdateSkipLocked().ToSQL(); return e })
	checkErrNoPanic("nilT2.ForUpdateNoWait", func() error { _, _, e := nilT2.ForUpdateNoWait().ToSQL(); return e })
	checkErrNoPanic("nilT3.Limit", func() error { _, _, e := nilT3.Limit(1).ToSQL(); return e })
	checkErrNoPanic("nilT4.OrderBy", func() error { _, _, e := nilT4.OrderBy(u.ID.Asc()).ToSQL(); return e })
	checkErrNoPanic("nilT5.Distinct", func() error { _, _, e := nilT5.Distinct().ToSQL(); return e })

	var nilClient *Client
	checkErrNoPanic("nilClient.WithSchema", func() error { _, _, e := nilClient.WithSchema("auth").SelectCol(u.ID).From(u).ToSQL(); return e })
	checkErrNoPanic("nilClient.WithExecutor", func() error { _, _, e := nilClient.WithExecutor(nil).SelectCol(u.ID).From(u).ToSQL(); return e })
	checkErrNoPanic("nilClient.With", func() error { _, _, e := nilClient.With().SelectCol(u.ID).From(u).ToSQL(); return e })

	var nilCase *CaseBuilder[int64]
	checkErrNoPanic("nilCase.When", func() error {
		_, _, e := pg.SelectCol(nilCase.When(True(), Val[int64](1)).End()).From(u).ToSQL()
		return e
	})
	checkErrNoPanic("nilCase.Else", func() error { _, _, e := pg.SelectCol(nilCase.Else(Val[int64](1))).From(u).ToSQL(); return e })

	var nilAnchor *RecursiveAnchorBuilder
	checkErrNoPanic("nilAnchor.Where", func() error {
		_, _, e := pg.With(nilAnchor.Where(True()).UnionAll(nil)).SelectCol(u.ID).From(u).ToSQL()
		return e
	})

	ex := &hExec{}
	c := NewClient(ex, postgres.New())
	cq := MustCompileSelect(func(p *Params[int64]) *SelectQuery[int64] {
		return pg.SelectCol(u.ID).From(u).Where(u.ID.EqExpr(p.Value())).SelectQuery
	}).WithClient(c)
	ce := MustCompileExec(func(p *Params[int64]) ExecQuery {
		return pg.Update(u).Set(u.Name, "x").Where(u.ID.EqExpr(p.Value()))
	}).WithClient(c)
	pq, err := cq.Prepare(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer pq.Close()
	pe, err := ce.Prepare(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer pe.Close()

	checkErrNoPanic("nilCtx.SelectAll", func() error { _, e := c.SelectCol(u.ID).From(u).All(nilCtx); return e })
	checkErrNoPanic("nilCtx.OneOrNil", func() error { _, _, e := c.SelectCol(u.ID).From(u).OneOrNil(nilCtx); return e })
	checkErrNoPanic("nilCtx.Exists", func() error { _, e := c.SelectCol(u.ID).From(u).Exists(nilCtx); return e })
	checkErrNoPanic("nilCtx.Count", func() error { _, e := c.SelectCol(u.ID).From(u).Count(nilCtx); return e })
	checkErrNoPanic("nilCtx.Page", func() error { _, e := c.SelectCol(u.ID).From(u).Page(nilCtx, 1, 10); return e })
	checkErrNoPanic("nilCtx.Exec", func() error { _, e := c.Delete(u).Where(u.ID.Eq(1)).Exec(nilCtx); return e })
	checkErrNoPanic("nilCtx.Returning", func() error { _, e := c.Delete(u).Where(u.ID.Eq(1)).ReturningCol(u.ID).All(nilCtx); return e })
	checkErrNoPanic("nilCtx.CompiledQuery", func() error { _, e := cq.One(nilCtx, 1); return e })
	checkErrNoPanic("nilCtx.PreparedQuery", func() error { _, e := pq.One(nilCtx, 1); return e })
	checkErrNoPanic("nilCtx.CompiledExec", func() error { _, e := ce.Exec(nilCtx, 1); return e })
	checkErrNoPanic("nilCtx.PreparedExec", func() error { _, e := pe.Exec(nilCtx, 1); return e })
	checkErrNoPanic("nilCtx.WithinTx", func() error { return c.WithinTx(nilCtx, func(context.Context) error { return nil }) })
	checkErrNoPanic("nilCtx.BeginTx", func() error { _, _, e := c.BeginTx(nilCtx); return e })
}

func TestHardening_R2_AggregateCountAndCompoundOrderBy(t *testing.T) {
	u, o := hardeningTables()
	pg := NewBuilder(postgres.New())
	my := NewBuilder(mysql.New())
	sq := NewBuilder(sqlite.New())

	// RT2-02: aggregate detection through IsDistinctFrom, In, NotIn, InSub, ILike, LikeContains, SQLite funcs.
	subAgg := SelectCol(CountAll()).From(u).Limit(1)
	for name, q := range map[string]interface{ ToCountSQL() (string, []any, error) }{
		"IsDistinctFrom":  pg.SelectCol(When(CountAll().IsDistinctFrom(0), Val[int64](1)).Else(Val[int64](0))).From(u),
		"In":              pg.SelectCol(When(CountAll().In(1, 2), Val[int64](1)).Else(Val[int64](0))).From(u),
		"NotInSlice":      pg.SelectCol(When(CountAll().NotIn(1, 2, 3, 4, 5, 6, 7, 8, 9), Val[int64](1)).Else(Val[int64](0))).From(u),
		"InSub":           pg.SelectCol(When(CountAll().InSub(subAgg), Val[int64](1)).Else(Val[int64](0))).From(u),
		"LikeContains":    pg.SelectCol(When(CastText(CountAll()).LikeContains("1"), Val[int64](1)).Else(Val[int64](0))).From(u),
		"ILike":           pg.SelectCol(When(CastText(CountAll()).ILike("1%"), Val[int64](1)).Else(Val[int64](0))).From(u),
		"ILikeExpr":       pg.SelectCol(When(CastText(CountAll()).ILikeExpr(Val("1%")), Val[int64](1)).Else(Val[int64](0))).From(u),
		"CastBoolAgg":     pg.SelectCol(CastBool(CountAll())).From(u),
		"SQLiteTotal":     sq.SelectCol(Raw[int64]("TOTAL(?)", u.ID)).From(u),
		"SQLiteJsonGroup": sq.SelectCol(Raw[string]("JSON_GROUP_ARRAY(?)", u.Name)).From(u),
	} {
		cntSQL, _, err := q.ToCountSQL()
		if err != nil {
			t.Fatalf("%s ToCountSQL err=%v", name, err)
		}
		if !strings.Contains(cntSQL, "FROM (SELECT ") {
			t.Fatalf("%s bypassed aggregate count wrapper: %s", name, cntSQL)
		}
	}

	// Validation error inside simplified aggregate projection still propagates in ToCountSQL.
	if _, _, err := pg.SelectCol(When(CountAll().Gt(0), CastBool[int64](nil)).Else(Val(false))).From(u).ToCountSQL(); err == nil {
		t.Fatal("expected invalid projection error in ToCountSQL")
	}

	// RT2-03: duplicate column names across compound operands disambiguated cleanly in OrderBy.
	q1 := pg.Select2(u.ID, o.ID).From(u).Join(o, o.UserID.EqCol(u.ID))
	q2 := pg.Select2(u.ID, o.ID).From(u).Join(o, o.UserID.EqCol(u.ID))
	dupSQL, _, err := q1.Union(q2.SelectQuery).OrderBy(o.ID.Desc()).ToSQL()
	wantDup := `SELECT "users"."id", "orders"."id" AS "_deform_c0" FROM "auth"."users" JOIN "orders" ON "orders"."user_id" = "users"."id" UNION SELECT "users"."id", "orders"."id" FROM "auth"."users" JOIN "orders" ON "orders"."user_id" = "users"."id" ORDER BY "_deform_c0" DESC`
	if err != nil || dupSQL != wantDup {
		t.Fatalf("Union dup col OrderBy = %q err=%v; want %q", dupSQL, err, wantDup)
	}

	// Colliding alias renamed by dedupeDerivedColumns resolves through derivedAliasNode in compound OrderBy.
	aq1 := my.Select2(u.ID, u.Name.As("id")).From(u).Limit(5)
	aq2 := my.Select2(u.ID, u.Name.As("id")).From(u)
	aliasDedupSQL, _, err := aq1.Union(aq2.SelectQuery).OrderBy(u.Name.As("id").Asc()).ToSQL()
	if err != nil || !strings.Contains(aliasDedupSQL, "AS `_deform_c0`") || !strings.HasSuffix(aliasDedupSQL, "ORDER BY `_deform_c0` ASC") {
		t.Fatalf("Union colliding alias OrderBy = %q err=%v", aliasDedupSQL, err)
	}
}

func TestHardening_R2_RawSQLWhitespaceEscapeCastBoolAndTxFinished(t *testing.T) {
	u, _ := hardeningTables()
	pg := NewBuilder(postgres.New())
	my := NewBuilder(mysql.New())
	sq := NewBuilder(sqlite.New())

	// RT2-04: MySQL '#' single-line comments + PG unclosed $tag$/$$ dollar quotes + PG #> JSONB unaffected.
	myHashSQL, myHashArgs, err := my.SelectCol(u.ID).From(u).
		Where(RawCond("name = ? # ignore ?\n AND status = ?", "a", "b")).ToSQL()
	if err != nil || len(myHashArgs) != 2 || !strings.Contains(myHashSQL, "# ignore ?") {
		t.Fatalf("MySQL hash comment RawCond = %q %v err=%v", myHashSQL, myHashArgs, err)
	}
	pgDollarSQL, pgDollarArgs, err := pg.SelectCol(u.ID).From(u).
		Where(RawCond("$$ unclosed ?")).ToSQL()
	if err != nil || len(pgDollarArgs) != 0 || !strings.Contains(pgDollarSQL, "$$ unclosed ?") {
		t.Fatalf("PG unclosed $$ RawCond = %q %v err=%v", pgDollarSQL, pgDollarArgs, err)
	}
	pgJSONSQL, pgJSONArgs, err := pg.SelectCol(u.ID).From(u).
		Where(RawCond("metadata #>> '{a}' = ?", "x")).ToSQL()
	if err != nil || len(pgJSONArgs) != 1 || !strings.Contains(pgJSONSQL, "#>> '{a}' = $1") {
		t.Fatalf("PG #>> unaffected = %q %v err=%v", pgJSONSQL, pgJSONArgs, err)
	}

	// RT2-05: whitespace-only non-empty identifiers rejected while "" clears alias/schema.
	if _, _, err := pg.SelectCol(u.ID).From(Alias(u, "   ")).ToSQL(); !errors.Is(err, errWhitespaceIdentifier) {
		t.Fatalf("Alias(whitespace) = %v, want errWhitespaceIdentifier", err)
	}
	if _, _, err := pg.SelectCol(u.ID).From(InSchema(u, "   ")).ToSQL(); !errors.Is(err, errWhitespaceIdentifier) {
		t.Fatalf("InSchema(whitespace) = %v, want errWhitespaceIdentifier", err)
	}
	if _, _, err := pg.WithSchema(" \t ").SelectCol(u.ID).From(u).ToSQL(); !errors.Is(err, errWhitespaceIdentifier) {
		t.Fatalf("WithSchema(whitespace) = %v, want errWhitespaceIdentifier", err)
	}
	if _, _, err := pg.SelectCol(Alias(u, "").ID).From(u).ToSQL(); err == nil {
		t.Fatal("expected empty Alias to return error")
	}
	if cleared, _, err := pg.WithSchema("").SelectCol(u.ID).From(InSchema(u, "")).ToSQL(); err != nil || cleared != `SELECT "users"."id" FROM "users"` {
		t.Fatalf("clearing empty schema = %q err=%v", cleared, err)
	}

	// RT2-06: ILikeEscaped normalizes cased ESCAPE chars (e.g. 'A') without colliding with literal lowercase chars on LOWER().
	if sqLike, sqArgs, err := sq.SelectCol(u.ID).From(u).Where(u.Name.ILikeEscaped("fooA_bar", "A")).ToSQL(); err != nil || !strings.HasSuffix(sqLike, `ESCAPE '!'`) || !slices.Equal(sqArgs, []any{"foo!_bar"}) {
		t.Fatalf("SQLite ILikeEscaped uppercase escape = %q %v err=%v", sqLike, sqArgs, err)
	}
	if myLike, myArgs, err := my.SelectCol(u.ID).From(u).Where(u.Name.ILikeEscaped("fooA_!barAA", "A")).ToSQL(); err != nil || !strings.HasSuffix(myLike, `ESCAPE '!'`) || !slices.Equal(myArgs, []any{"foo!_!!barA"}) {
		t.Fatalf("MySQL ILikeEscaped uppercase escape = %q %v err=%v", myLike, myArgs, err)
	}
	if pgLike, pgArgs, err := pg.SelectCol(u.ID).From(u).Where(u.Name.ILikeEscaped("fooA_bar", "A")).ToSQL(); err != nil || !strings.HasSuffix(pgLike, `ESCAPE 'A'`) || !slices.Equal(pgArgs, []any{"fooA_bar"}) {
		t.Fatalf("PG ILikeEscaped uppercase escape = %q %v err=%v", pgLike, pgArgs, err)
	}

	// RT2-08: CastBool across int, int32, int64, float64, bool, sql.NullInt64, *int64 across dialects.
	for _, tc := range []struct {
		name string
		b    *Client
		expr ast.Node
		want string
	}{
		{"pg_int32", pg, CastBool(Val(int32(1))), "SELECT (CAST($1 AS BIGINT) <> 0)"},
		{"pg_col_int64", pg, CastBool(u.ID), `SELECT (CAST("users"."id" AS BIGINT) <> 0)`},
		{"pg_null_int64", pg, CastBool(Val(sql.NullInt64{Int64: 1, Valid: true})), "SELECT (CAST($1 AS BIGINT) <> 0)"},
		{"pg_ptr_int64", pg, CastBool(Val[*int64](nil)), "SELECT (CAST($1 AS BIGINT) <> 0)"},
		{"pg_float64", pg, CastBool(Val(1.5)), "SELECT (CAST($1 AS DOUBLE PRECISION) <> 0)"},
		{"pg_bool", pg, CastBool(Val(true)), "SELECT CAST($1 AS BOOLEAN)"},
		{"pg_string", pg, CastBool(Val("true")), "SELECT CAST($1 AS BOOLEAN)"},
		{"my_col_int64", my, CastBool(u.ID), "SELECT (CAST(`users`.`id` AS SIGNED) <> 0)"},
		{"sq_col_int64", sq, CastBool(u.ID), `SELECT (CAST("users"."id" AS INTEGER) <> 0)`},
	} {
		got, _, err := tc.b.Select(func(r *Row) bool { return r.Get(ScalarExpr[bool]{node: tc.expr}) }).ToSQL()
		if err != nil || got != tc.want {
			t.Fatalf("%s = %q err=%v; want %q", tc.name, got, err, tc.want)
		}
	}
}

func TestHardening_OptUpgradesCoverage(t *testing.T) {
	u, _ := hardeningTables()
	pg, my, sq := NewBuilder(postgres.New()), NewBuilder(mysql.New()), NewBuilder(sqlite.New())

	// I06: NUL, empty, and whitespace validation at CTE/SubQuery/Lateral/RecursiveCTE/OnConflictConstraint construction.
	for _, badName := range []string{"", "   ", "bad\x00cte"} {
		cb := NewCTE(badName)
		if _, _, err := pg.With(cb.From(u)).SelectCol(Val(1)).From(u).ToSQL(); err == nil {
			t.Fatalf("NewCTE(%q) accepted", badName)
		}
		lb := NewLateral(badName)
		if _, _, err := pg.SelectCol(Val(1)).From(u).JoinLateral(lb.From(u), True()).ToSQL(); err == nil {
			t.Fatalf("NewLateral(%q) accepted", badName)
		}
		sb := NewSub(badName)
		if _, _, err := pg.SelectCol(Val(1)).From(sb.From(u)).ToSQL(); err == nil {
			t.Fatalf("NewSub(%q) accepted", badName)
		}
		rb := NewRecursiveCTE(badName)
		_ = rb.AnchorCol(u.ID)
		if _, _, err := pg.With(rb.AnchorFrom(u).UnionAll(func(s *RecursiveStep) *SubQuery { s.Next(u.ID, u.ID); return s.From(u) })).SelectCol(Val(1)).From(u).ToSQL(); err == nil {
			t.Fatalf("NewRecursiveCTE(%q) accepted", badName)
		}
		if _, _, err := pg.Insert(u).Set(u.Name, "a").OnConflictConstraint(badName).DoNothing().ToSQL(); err == nil {
			t.Fatalf("OnConflictConstraint(%q) accepted", badName)
		}
	}

	// I07: structural sameOrderNode (Case/Coalesce/CastBool) & 1-based ordinal fallback for unaliased computed expressions in Union.
	caseExpr := When(u.ID.Gt(0), Val(int64(1))).Else(Val(int64(0)))
	unionCaseSQL, _, err := pg.SelectCol(caseExpr).From(u).
		Union(pg.SelectCol(caseExpr).From(u)).
		OrderBy(caseExpr.Desc()).ToSQL()
	if err != nil || !strings.HasSuffix(unionCaseSQL, `ORDER BY 1 DESC`) {
		t.Fatalf("Union CASE structural order = %q err=%v", unionCaseSQL, err)
	}
	unaliasedExpr := Coalesce(u.Name, Val("anon"))
	unionCoalesceSQL, _, err := pg.Select2(u.ID, unaliasedExpr).From(u).
		UnionAll(pg.Select2(u.ID, unaliasedExpr).From(u).SelectQuery).
		OrderBy(unaliasedExpr.Asc()).ToSQL()
	if err != nil || !strings.HasSuffix(unionCoalesceSQL, `ORDER BY 2 ASC`) {
		t.Fatalf("Union Coalesce 2nd-col structural order = %q err=%v", unionCoalesceSQL, err)
	}
	aliasedExpr := Coalesce(u.Name, Val("anon")).As("disp")
	unionAliasedSQL, _, err := pg.SelectCol(unaliasedExpr.As("disp")).From(u).
		Union(pg.SelectCol(aliasedExpr).From(u)).
		OrderBy(unaliasedExpr.Asc()).ToSQL()
	if err != nil || !strings.HasSuffix(unionAliasedSQL, `ORDER BY "disp" ASC`) {
		t.Fatalf("Union aliased structural order = %q err=%v", unionAliasedSQL, err)
	}
	unmatchedSQL, _, err := pg.SelectCol(u.ID).From(u).Union(pg.SelectCol(u.ID).From(u)).OrderBy(Coalesce(u.Name, Val("anon")).Asc()).ToSQL()
	if err != nil || !strings.HasSuffix(unmatchedSQL, `ORDER BY COALESCE("users"."name", $1) ASC`) {
		t.Fatalf("Union unmatched order = %q err=%v", unmatchedSQL, err)
	}

	// I10: lowercase 'a' and '!' escape handling in ILikeEscaped.
	if sqLike, sqArgs, err := sq.SelectCol(u.ID).From(u).Where(u.Name.ILikeEscaped("foo!a_b", "a")).ToSQL(); err != nil || !strings.HasSuffix(sqLike, `ESCAPE '!'`) || !slices.Equal(sqArgs, []any{"foo!!!_b"}) {
		t.Fatalf("SQLite ILikeEscaped lowercase 'a' = %q %v err=%v", sqLike, sqArgs, err)
	}
	if myLike, myArgs, err := my.SelectCol(u.ID).From(u).Where(u.Name.ILikeEscaped("bar!%", "!")).ToSQL(); err != nil || !strings.HasSuffix(myLike, `ESCAPE '!'`) || !slices.Equal(myArgs, []any{"bar!%"}) {
		t.Fatalf("MySQL ILikeEscaped '!' = %q %v err=%v", myLike, myArgs, err)
	}
	if pgLike, pgArgs, err := pg.SelectCol(u.ID).From(u).Where(u.Name.ILikeEscaped("fooa_bar", "a")).ToSQL(); err != nil || !strings.HasSuffix(pgLike, `ESCAPE 'a'`) || !slices.Equal(pgArgs, []any{"fooa_bar"}) {
		t.Fatalf("PG ILikeEscaped lowercase 'a' = %q %v err=%v", pgLike, pgArgs, err)
	}

	// I16: cached dialectSig on Client & DialectFast skip ast.Compile (0 allocs on clientSignature).
	compiledQ := MustCompileSelect(func(p *Params[int64]) *SelectQuery[int64] {
		return pg.SelectCol(u.ID).From(u).Where(u.ID.EqExpr(p.Value())).SelectQuery
	})
	pg2 := NewBuilder(postgres.New())
	sigAllocs := testing.AllocsPerRun(50, func() {
		if clientSignature(pg2) != compiledQ.dialectSig {
			t.Fatal("cached dialectSig mismatch")
		}
		if signatureForDialect(postgres.New()) != compiledQ.dialectSig {
			t.Fatal("DialectFast signature mismatch")
		}
	})
	if sigAllocs != 0 {
		t.Fatalf("clientSignature / signatureForDialect(DialectFast) allocs = %v, want 0", sigAllocs)
	}
	if qAllocs := testing.AllocsPerRun(50, func() {
		if compiledQ.WithClient(pg2) == nil {
			t.Fatal("nil WithClient")
		}
	}); qAllocs > 1 {
		t.Fatalf("CompiledQuery.WithClient(same dialect) allocs = %v, want <= 1", qAllocs)
	}
	compiledE := MustCompileExec(func(p *Params[string]) ExecQuery {
		return pg.Insert(u).SetExpr(u.Name, p.Value())
	})
	if eAllocs := testing.AllocsPerRun(50, func() {
		if compiledE.WithClient(pg2) == nil {
			t.Fatal("nil CompiledExec.WithClient")
		}
	}); eAllocs > 1 {
		t.Fatalf("CompiledExec.WithClient(same dialect) allocs = %v, want <= 1", eAllocs)
	}
	sqlPG, argsPG := compiledQ.WithClient(pg2).Bind(int64(7))
	if sqlPG != `SELECT "users"."id" FROM "auth"."users" WHERE "users"."id" = $1` || !slices.Equal(argsPG, []any{int64(7)}) {
		t.Fatalf("WithClient(pg2) Bind = %q %v", sqlPG, argsPG)
	}
	if compiledQ.WithClient(my).err == nil {
		t.Fatal("expected WithClient(mysql) dialect mismatch error")
	}

	// I22: hookedTxSession implements TxFinished(), invalidating stmts prepared under WrapTx on Commit/Rollback.
	base := &hExec{tx: &hTx{hExec: &hExec{rowsQueue: []*hRows{{data: [][]any{{int64(5)}}}}}}}
	wrappedClient := NewClient(base, postgres.New())
	rawTx, _, err := wrappedClient.BeginTx(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if fin, ok := rawTx.(interface{ TxFinished() bool }); !ok || fin.TxFinished() {
		t.Fatalf("TxFinished before Commit: ok=%v finished=%v", ok, fin.TxFinished())
	}
	txBound := wrappedClient.WithExecutor(rawTx)
	stmt, err := compiledQ.WithClient(txBound).Prepare(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer stmt.Close()
	if err := rawTx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !rawTx.(interface{ TxFinished() bool }).TxFinished() {
		t.Fatal("TxFinished false after Commit")
	}
	if _, err := stmt.One(t.Context(), 5); !errors.Is(err, ErrStmtClosed) {
		t.Fatalf("post-Commit stmt.One = %v, want ErrStmtClosed", err)
	}

	rawTx2, _, err := wrappedClient.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := rawTx2.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !rawTx2.(interface{ TxFinished() bool }).TxFinished() {
		t.Fatal("TxFinished false after Rollback")
	}
}

func TestHardening_Round4EdgeFixes(t *testing.T) {
	u, _ := hardeningTables()
	pg := NewBuilder(postgres.New())
	my := NewBuilder(mysql.New())

	// 1. Typed-nil *Col, *NullCol, *JSONCol never panic across write builders.
	var nilCol *Col[int64]
	var nilNullCol *NullCol[string]
	var nilJSONCol *JSONCol[hMeta]
	writeQueries := []ast.Node{
		pg.Insert(u).Set(nilCol, 1),
		pg.Insert(u).SetOpt(nilCol, nil),
		pg.Insert(u).SetNull(nilNullCol),
		pg.Insert(u).SetNull(nilJSONCol),
		pg.Insert(u).SetExpr(nilCol, Val(int64(1))),
		pg.Update(u).Set(nilCol, 1).Where(True()),
		pg.Update(u).SetNull(nilNullCol).Where(True()),
		pg.InsertBatch(u, []int{1}, func(_ int, rw *RowWriter) {
			rw.Set(nilCol, 1)
			rw.SetNull(nilNullCol)
		}),
		pg.Insert(u).Set(u.Name, "a").OnConflict(nilCol).DoNothing(),
		pg.Insert(u).Set(u.Name, "a").OnConflict(u.ID).DoUpdate().SetExcluded(nilCol).Done(),
		pg.InsertFrom(u).Cols(nilCol).Query(SelectCol(u.ID).From(u)),
	}
	for i, wq := range writeQueries {
		if _, _, err := ast.Compile(postgres.New(), wq); err == nil {
			t.Fatalf("typed-nil write[%d] succeeded unexpectedly", i)
		}
	}

	// 2. Typed-nil *Tuple2Query..*Tuple5Query on ToCountSQL, Count, Page, Union never panic.
	var nilT2 *Tuple2Query[int64, string]
	var nilT3 *Tuple3Query[int64, string, string]
	var nilT4 *Tuple4Query[int64, string, string, string]
	var nilT5 *Tuple5Query[int64, string, string, string, string]
	for _, fn := range []func() error{
		func() error { _, _, err := nilT2.ToCountSQL(); return err },
		func() error { _, err := nilT2.Count(t.Context()); return err },
		func() error { _, err := nilT2.Page(t.Context(), 1, 10); return err },
		func() error { _, _, err := nilT2.Union(nil).ToSQL(); return err },
		func() error { _, _, err := nilT3.ToCountSQL(); return err },
		func() error { _, _, err := nilT4.ToCountSQL(); return err },
		func() error { _, _, err := nilT5.ToCountSQL(); return err },
	} {
		if err := fn(); err == nil {
			t.Fatal("expected error from nil TupleNQuery method")
		}
	}

	// 3. rawHasAggregate dialect-aware stripping (PG $$, E'...', MySQL #) + FILTER (...) OVER ().
	for _, expr := range []struct {
		name string
		b    *Client
		col  ast.Node
		want string
	}{
		{"pg_dollar", pg, Raw[string]("$$COUNT(*)$$"), `SELECT COUNT(*) FROM "auth"."users"`},
		{"pg_escape", pg, Raw[string](`E'it\'s COUNT(*)'`), `SELECT COUNT(*) FROM "auth"."users"`},
		{"pg_filter_over", pg, Raw[int64]("COUNT(*) FILTER (WHERE id > 0) OVER ()"), `SELECT COUNT(*) FROM "auth"."users"`},
		{"my_hash_comment", my, Raw[int64]("id # COUNT(*)\n"), "SELECT COUNT(*) FROM `users`"},
	} {
		got, _, err := expr.b.SelectCol(ScalarExpr[int64]{node: expr.col}).From(u).ToCountSQL()
		if err != nil || got != expr.want {
			t.Fatalf("%s ToCountSQL = %q err=%v; want %q", expr.name, got, err, expr.want)
		}
	}

	// 4. NewRecursiveCTE invalid names caught in From/Join/AppendTableSQL.
	for _, bad := range []string{"", "   ", "evil\x00cte"} {
		rcb := NewRecursiveCTE(bad)
		if _, _, err := pg.SelectCol(u.ID).From(rcb).ToSQL(); err == nil {
			t.Fatalf("From(NewRecursiveCTE(%q)) accepted", bad)
		}
	}

	// 5. sameOrderNode structural coverage (IsNull, Between, In, uncomparable WindowSpec).
	winRaw := Raw[int64]("COUNT(*) OVER (?)", Window())
	if _, _, err := pg.SelectCol(winRaw).From(u).Union(pg.SelectCol(winRaw).From(u)).OrderBy(ScalarExpr[int64]{node: winRaw}.Asc()).ToSQL(); err != nil {
		t.Fatalf("sameOrderNode uncomparable WindowSpec failed: %v", err)
	}
	whenExpr := When(And(u.Role.IsNull(), u.ID.In(1, 2)), Val(int64(1))).Else(Val(int64(2)))
	whenSQL, _, err := pg.SelectCol(whenExpr).From(u).Union(pg.SelectCol(whenExpr).From(u)).OrderBy(whenExpr.Asc()).ToSQL()
	if err != nil || !strings.HasSuffix(whenSQL, "ORDER BY 1 ASC") {
		t.Fatalf("Union When(IsNull().And(In())) OrderBy = %q err=%v", whenSQL, err)
	}

	// 6. WithHooks(nil) skips nil and typed-nil hooks safely.
	hookExec := &hExec{rowsQueue: []*hRows{{data: [][]any{{int64(42)}}}}}
	c := NewClient(hookExec, postgres.New(), WithHooks(nil, (*hHook)(nil)))
	got, err := c.SelectCol(u.ID).From(u).One(t.Context())
	if err != nil || got != 42 {
		t.Fatalf("WithHooks(nil) failed: got=%d err=%v", got, err)
	}
}
