package deform

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
	"github.com/ecospec/go-deform/internal/ast"
)

type selectRows struct {
	data                       [][]any
	idx, closes                int
	scanErr, nextErr, closeErr error
	targets                    []any
}

func (r *selectRows) Next() bool {
	if r.idx == len(r.data) {
		return false
	}
	r.idx++
	return true
}
func (r *selectRows) Scan(dest ...any) error {
	if r.scanErr != nil {
		return r.scanErr
	}
	row := r.data[r.idx-1]
	if len(dest) != len(row) {
		return fmt.Errorf("scan arity: %d != %d", len(dest), len(row))
	}
	if r.targets == nil {
		r.targets = slices.Clone(dest)
	} else {
		for i := range dest {
			if dest[i] != r.targets[i] {
				return errors.New("scan targets reallocated per row")
			}
		}
	}
	for i, target := range dest {
		switch d := target.(type) {
		case sql.Scanner:
			if err := d.Scan(row[i]); err != nil {
				return err
			}
		case *int64:
			v, ok := row[i].(int64)
			if !ok {
				return fmt.Errorf("cannot scan %T into int64", row[i])
			}
			*d = v
		case *string:
			v, ok := row[i].(string)
			if !ok {
				return fmt.Errorf("cannot scan %T into string", row[i])
			}
			*d = v
		case *bool:
			v, ok := row[i].(bool)
			if !ok {
				return fmt.Errorf("cannot scan %T into bool", row[i])
			}
			*d = v
		default:
			return fmt.Errorf("unsupported destination %T", target)
		}
	}
	return nil
}
func (r *selectRows) Err() error   { return r.nextErr }
func (r *selectRows) Close() error { r.closes++; return r.closeErr }

type selectExec struct {
	rows  *selectRows
	err   error
	query string
	args  []any
	ctx   context.Context
}

func (*selectExec) ExecContext(context.Context, string, ...any) (Result, error) { return nil, nil }
func (e *selectExec) QueryContext(ctx context.Context, query string, args ...any) (Rows, error) {
	e.ctx, e.query, e.args = ctx, query, args
	if e.err != nil {
		return nil, e.err
	}
	return e.rows, nil
}

type selectHook func(context.Context, *HookInfo) (context.Context, func(HookResult))

func (h selectHook) Before(ctx context.Context, info *HookInfo) (context.Context, func(HookResult)) {
	return h(ctx, info)
}

func TestSelect_ApplicativeAndNullablePointers(t *testing.T) {
	u := usersForExpr()
	rows := &selectRows{data: [][]any{
		{int64(1), "a", int64(10), int64(20)},
		{int64(2), "b", int64(11), int64(21)},
		{int64(3), "c", nil, nil},
	}}
	c := NewClient(&selectExec{rows: rows}, postgres.New())
	type view struct {
		ID   int64
		Name string
		Ptr  *int64
		Null sql.Null[int64]
	}
	calls := 0
	q := c.Select(func(r *Row) view {
		calls++
		return view{r.Get(u.ID), r.Get(u.Name), r.GetPtr(u.ManagerID), r.GetNull(u.ManagerID)}
	}).From(u)
	if calls != 1 {
		t.Fatalf("plan calls = %d", calls)
	}
	got, err := q.All(t.Context())
	if err != nil || len(got) != 3 {
		t.Fatalf("All = %+v, %v", got, err)
	}
	if got[0].ID != 1 || got[1].Name != "b" || *got[0].Ptr != 10 || *got[1].Ptr != 11 || got[0].Ptr == got[1].Ptr || got[2].Ptr != nil || got[0].Null != (sql.Null[int64]{V: 20, Valid: true}) || got[2].Null != (sql.Null[int64]{}) || calls != 4 || rows.closes != 1 {
		t.Fatalf("bad rows/calls/close: %+v, %d, %d", got, calls, rows.closes)
	}
}

// A scanner may leave its value untouched on NULL; the row must reset it first.
type stickyScan struct{ V int64 }

func (s *stickyScan) Scan(v any) error {
	if v != nil {
		s.V = v.(int64)
	}
	return nil
}
func TestSelect_ResetSlotsBeforeEveryScan(t *testing.T) {
	rows := &selectRows{data: [][]any{{int64(9)}, {nil}}}
	c := NewClient(&selectExec{rows: rows}, postgres.New())
	got, err := c.SelectCol(Raw[stickyScan]("v")).All(t.Context())
	if err != nil || !slices.Equal(got, []stickyScan{{9}, {0}}) {
		t.Fatalf("reset = %+v, %v", got, err)
	}
}

func TestSelect_GetJSONAndPtrNull(t *testing.T) {
	u := usersForExpr()
	buf := []byte(`{"vip_level":5}`)
	rows := &selectRows{data: [][]any{{buf, buf}, {`{"vip_level":7}`, `{"vip_level":7}`}, {nil, nil}}}
	c := NewClient(&selectExec{rows: rows}, postgres.New())
	type view struct {
		Data exprMeta
		Ptr  *exprMeta
	}
	got, err := c.Select(func(r *Row) view { return view{r.GetJSON(u.Data), r.GetJSONPtr(u.Data)} }).From(u).All(t.Context())
	clear(buf)
	if err != nil || len(got) != 3 {
		t.Fatalf("JSON = %+v, %v", got, err)
	}
	if got[0].Data.VIP != 5 || got[0].Ptr.VIP != 5 || got[1].Ptr.VIP != 7 || got[0].Ptr == got[1].Ptr || got[2].Data != (exprMeta{}) || got[2].Ptr != nil {
		t.Fatalf("JSON copies/reset = %+v", got)
	}
}

func TestSelect_InconsistentRowRead(t *testing.T) {
	u := usersForExpr()
	for _, kind := range []string{"extra", "missing", "type"} {
		t.Run(kind, func(t *testing.T) {
			data := []any{int64(1)}
			if kind != "extra" {
				data = append(data, "a")
			}
			rows := &selectRows{data: [][]any{data}}
			c := NewClient(&selectExec{rows: rows}, postgres.New())
			_, err := c.Select(func(r *Row) int64 {
				id := r.Get(u.ID)
				switch kind {
				case "extra":
					if id != 0 {
						_ = r.Get(u.Name)
					}
				case "missing":
					if id == 0 {
						_ = r.Get(u.Name)
					}
				case "type":
					if id == 0 {
						_ = r.Get(u.Name)
					} else {
						_ = r.Get(u.ID)
					}
				}
				return id
			}).From(u).All(t.Context())
			if !errors.Is(err, ErrInconsistentRowRead) || rows.closes != 1 {
				t.Fatalf("guard = %v, closes = %d", err, rows.closes)
			}
		})
	}
}

func TestSelect_IterEarlyBreak(t *testing.T) {
	u := usersForExpr()
	rows := &selectRows{data: [][]any{{int64(1)}, {int64(2)}}}
	var result HookResult
	after := 0
	h := selectHook(func(ctx context.Context, info *HookInfo) (context.Context, func(HookResult)) {
		if info.Operation != OpSelect || info.Dialect != "postgresql" || info.Schema != "auth" || info.Table != "users" || info.InTx {
			t.Fatalf("info = %+v", info)
		}
		return ctx, func(r HookResult) {
			after++
			result = r
			if rows.closes != 1 {
				t.Fatal("after ran before Close")
			}
		}
	})
	c := NewClient(&selectExec{rows: rows}, postgres.New(), WithHooks(h))
	for id, err := range c.SelectCol(u.ID).From(u).Iter(t.Context()) {
		if err != nil || id != 1 {
			t.Fatalf("Iter = %d, %v", id, err)
		}
		break
	}
	if rows.closes != 1 || rows.idx != 1 || after != 1 || result.Rows != 1 || result.Err != nil {
		t.Fatalf("lifecycle = %+v, after %d, result %+v", rows, after, result)
	}
}

func TestSelect_ExecutionErrorsAndHooks(t *testing.T) {
	u := usersForExpr()
	failure := errors.New("driver failed")
	for _, kind := range []string{"normal", "empty", "query", "scan", "next", "close", "early_close"} {
		t.Run(kind, func(t *testing.T) {
			rows := &selectRows{data: [][]any{{int64(1)}, {int64(2)}}}
			e := &selectExec{rows: rows}
			wantCount := int64(2)
			switch kind {
			case "empty":
				rows.data = nil
				wantCount = 0
			case "query":
				e.err = failure
				wantCount = 0
			case "scan":
				rows.scanErr = failure
				wantCount = 0
			case "next":
				rows.nextErr = failure
			case "close", "early_close":
				rows.closeErr = failure
			}
			var result HookResult
			after := 0
			c := NewClient(e, postgres.New(), WithHooks(selectHook(func(ctx context.Context, _ *HookInfo) (context.Context, func(HookResult)) {
				return ctx, func(r HookResult) { result = r; after++ }
			})))
			count, errorCount := 0, 0
			for _, err := range c.SelectCol(u.ID).From(u).Iter(t.Context()) {
				if err != nil {
					errorCount++
					if !errors.Is(err, failure) {
						t.Fatal(err)
					}
				} else {
					count++
				}
				if kind == "early_close" {
					break
				}
			}
			if kind == "early_close" {
				wantCount = 1
			}
			wantError := kind != "normal" && kind != "empty"
			if int64(count) != wantCount || result.Rows != wantCount || after != 1 || (wantError != errors.Is(result.Err, failure)) || (wantError && kind != "early_close" && errorCount != 1) {
				t.Fatalf("count %d errors %d after %d result %+v", count, errorCount, after, result)
			}
			if kind != "query" && rows.closes != 1 {
				t.Fatalf("closes = %d", rows.closes)
			}
		})
	}
}

func TestHooks_OnionAndContext(t *testing.T) {
	type key struct{}
	var events []string
	info := &HookInfo{Operation: OpSelect}
	hook := func(name string, nilAfter bool) Hook {
		return selectHook(func(ctx context.Context, got *HookInfo) (context.Context, func(HookResult)) {
			if got != info {
				t.Fatal("hook info copied")
			}
			events = append(events, "before "+name)
			if name == "b" && ctx.Value(key{}) != "a" {
				t.Fatal("context not propagated")
			}
			ctx = context.WithValue(ctx, key{}, name)
			if nilAfter {
				return ctx, nil
			}
			return ctx, func(HookResult) { events = append(events, "after "+name) }
		})
	}
	ctx, after := runHooks(t.Context(), []Hook{hook("a", false), hook("b", true), hook("c", false)}, info)
	after(HookResult{})
	if ctx.Value(key{}) != "c" || !slices.Equal(events, []string{"before a", "before b", "before c", "after c", "after a"}) {
		t.Fatalf("hooks = %v", events)
	}
}

func TestSelectCol_InSubAndPlaceholderOrder(t *testing.T) {
	u := usersForExpr()
	b := NewBuilder(postgres.New())
	sub := b.SelectCol(u.ID).From(u).Where(u.Name.Eq("a"))
	var _ ColSubquery[int64] = sub
	q := b.SelectCol(Val("projection")).From(u).Where(u.ID.InSub(sub), u.ID.Gt(3))
	checkSelectSQL(t, q, `SELECT $1 FROM "auth"."users" WHERE ("users"."id" IN (SELECT "users"."id" FROM "auth"."users" WHERE "users"."name" = $2) AND "users"."id" > $3)`, "projection", "a", int64(3))
}

func TestSelect_TuplesNaturalInference(t *testing.T) {
	u := usersForExpr()
	client := func(data ...any) *Client {
		return NewClient(&selectExec{rows: &selectRows{data: [][]any{data}}}, postgres.New())
	}
	a, b, err := client(int64(1), "a").Select2(u.ID, u.Name).From(u).Where(u.ID.Eq(1)).OneValues(t.Context())
	if err != nil || a != 1 || b != "a" {
		t.Fatalf("Select2 = %v %v %v", a, b, err)
	}
	a, b, c, err := client(int64(1), "a", int64(3)).Select3(u.ID, u.Name, CountAll()).From(u).OneValues(t.Context())
	if err != nil || a != 1 || b != "a" || c != 3 {
		t.Fatalf("Select3 = %v %v %v %v", a, b, c, err)
	}
	a, b, c, d, err := client(int64(1), "a", int64(3), true).Select4(u.ID, u.Name, CountAll(), Val(true)).From(u).OrderBy(u.ID.Asc()).OneValues(t.Context())
	if err != nil || a != 1 || b != "a" || c != 3 || !d {
		t.Fatalf("Select4 = %v %v %v %v %v", a, b, c, d, err)
	}
	a, b, c, d, e, err := client(int64(1), "a", int64(3), true, "z").Select5(u.ID, u.Name, CountAll(), Val(true), Val("z")).From(u).Limit(2).OneValues(t.Context())
	if err != nil || a != 1 || b != "a" || c != 3 || !d || e != "z" {
		t.Fatalf("Select5 = %v %v %v %v %v %v", a, b, c, d, e, err)
	}
	t2, err := client(int64(2), "b").Select2(u.ID, u.Name).From(u).One(t.Context())
	x, y := t2.Unpack()
	if err != nil || x != 2 || y != "b" {
		t.Fatal(t2, err)
	}
	x, y, z := (Tuple3[int64, string, int64]{1, "a", 3}).Unpack()
	if x != 1 || y != "a" || z != 3 {
		t.Fatal("Tuple3.Unpack")
	}
	x, y, z, w := (Tuple4[int64, string, int64, bool]{1, "a", 3, true}).Unpack()
	if x != 1 || y != "a" || z != 3 || !w {
		t.Fatal("Tuple4.Unpack")
	}
	x, y, z, w, v := (Tuple5[int64, string, int64, bool, string]{1, "a", 3, true, "z"}).Unpack()
	if x != 1 || y != "a" || z != 3 || !w || v != "z" {
		t.Fatal("Tuple5.Unpack")
	}
	_, _, err = NewBuilder(postgres.New()).Select2(u.ID, u.Name).From(u).OneValues(t.Context())
	if !errors.Is(err, ErrNoExecutor) {
		t.Fatal(err)
	}
}

func TestSelect_CopyOnWriteAndClauses(t *testing.T) {
	u := usersForExpr()
	mgr := Alias(u, "mgr")
	b := NewBuilder(postgres.New())
	base := b.Select(func(r *Row) int64 { return r.Get(u.ID) }).From(u).Where(u.ID.Gt(0))
	left := base.Where(u.Name.Eq("left"))
	right := base.Where(u.Name.Eq("right"))
	checkSelectSQL(t, base, `SELECT "users"."id" FROM "auth"."users" WHERE "users"."id" > $1`, int64(0))
	checkSelectSQL(t, left, `SELECT "users"."id" FROM "auth"."users" WHERE ("users"."id" > $1 AND "users"."name" = $2)`, int64(0), "left")
	checkSelectSQL(t, right, `SELECT "users"."id" FROM "auth"."users" WHERE ("users"."id" > $1 AND "users"."name" = $2)`, int64(0), "right")
	checkSelectSQL(t, base.Where(NoOpCond{}).WhereIf(false, u.ID.Eq(9)).OrWhere(NoOpCond{}, u.ID.Eq(2)), `SELECT "users"."id" FROM "auth"."users" WHERE ("users"."id" > $1 OR "users"."id" = $2)`, int64(0), int64(2))
	q := base.LeftJoin(mgr, u.ManagerID.EqCol(mgr.ID)).WhereIf(true, u.Name.Eq("a")).GroupBy(u.ID).Having(CountAll().Gt(1)).OrderBy(u.ID.Desc()).Limit(10).Offset(2).Distinct().ForUpdate()
	checkSelectSQL(t, q, `SELECT DISTINCT "users"."id" FROM "auth"."users" LEFT JOIN "auth"."users" AS "mgr" ON "users"."manager_id" = "mgr"."id" WHERE ("users"."id" > $1 AND "users"."name" = $2) GROUP BY "users"."id" HAVING COUNT(*) > $3 ORDER BY "users"."id" DESC LIMIT 10 OFFSET 2 FOR UPDATE`, int64(0), "a", int64(1))
	checkSelectSQL(t, b.SelectCol(u.ID).From(u).DistinctOn(u.ID).ForShare(), `SELECT DISTINCT ON ("users"."id") "users"."id" FROM "auth"."users" FOR SHARE`)
	for _, q := range []*SelectQuery[int64]{base.Join(mgr, True()), base.RightJoin(mgr, True()), base.FullJoin(mgr, True()), base.CrossJoin(mgr)} {
		if _, _, err := q.ToSQL(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSelect_CrossSchemaCollision(t *testing.T) {
	u := usersForExpr()
	audit := InSchema(u, "audit")
	q := NewBuilder(postgres.New()).Select2(u.ID, audit.ID).From(u).Join(audit, u.ID.EqCol(audit.ID))
	checkSelectSQL(t, q, `SELECT "auth"."users"."id", "audit"."users"."id" FROM "auth"."users" JOIN "audit"."users" ON "auth"."users"."id" = "audit"."users"."id"`)
}

func TestSelect_OneLimitAndNoRows(t *testing.T) {
	u := usersForExpr()
	for _, limit := range []int{-1, 0, 5} {
		e := &selectExec{rows: &selectRows{data: [][]any{{int64(1)}, {int64(2)}}}}
		c := NewClient(e, postgres.New())
		q := c.SelectCol(u.ID).From(u)
		if limit >= 0 {
			q = q.Limit(limit)
		}
		got, err := q.One(t.Context())
		want := 1
		if limit >= 0 {
			want = limit
		}
		if err != nil || got != 1 || !strings.HasSuffix(e.query, fmt.Sprintf(" LIMIT %d", want)) || e.rows.idx != 1 || e.rows.closes != 1 {
			t.Fatalf("One = %d, %v; %s", got, err, e.query)
		}
		if limit < 0 {
			checkSelectSQL(t, q, `SELECT "users"."id" FROM "auth"."users"`)
		}
	}
	var result HookResult
	c := NewClient(&selectExec{rows: &selectRows{}}, postgres.New(), WithHooks(selectHook(func(ctx context.Context, _ *HookInfo) (context.Context, func(HookResult)) {
		return ctx, func(r HookResult) { result = r }
	})))
	_, err := c.SelectCol(u.ID).From(u).One(t.Context())
	if !errors.Is(err, ErrNoRows) || !errors.Is(err, sql.ErrNoRows) || !errors.Is(result.Err, ErrNoRows) || result.Rows != 0 {
		t.Fatalf("empty One = %v, hook %+v", err, result)
	}
}

func TestSelect_NewBuilderNoExecutor(t *testing.T) {
	q := NewBuilder(postgres.New()).SelectCol(Val(1))
	if _, err := q.All(t.Context()); !errors.Is(err, ErrNoExecutor) {
		t.Fatal(err)
	}
	if _, err := q.One(t.Context()); !errors.Is(err, ErrNoExecutor) {
		t.Fatal(err)
	}
	n := 0
	for _, err := range q.Iter(t.Context()) {
		n++
		if !errors.Is(err, ErrNoExecutor) {
			t.Fatal(err)
		}
	}
	if n != 1 {
		t.Fatal(n)
	}
	checkSelectSQL(t, q, "SELECT $1::bigint", 1)
}

type selectTxSession struct {
	*selectExec
}

func (s *selectTxSession) Commit(context.Context) error   { return nil }
func (s *selectTxSession) Rollback(context.Context) error { return nil }

func TestClient_ClonesResolverAndStdlibAdapters(t *testing.T) {
	u := usersForExpr()
	rootExec := &selectExec{rows: &selectRows{data: [][]any{{int64(1)}}}}
	txExec := &selectExec{rows: &selectRows{data: [][]any{{int64(2)}}}}
	root := NewClient(rootExec, postgres.New())
	txCtx := withCtxTx(t.Context(), root.txKey, &txRoot{session: &selectTxSession{selectExec: txExec}})
	clone := root.WithSchema("tenant")
	if clone.txKey != root.txKey || NewBuilder(postgres.New()).txKey == root.txKey {
		t.Fatal("client identity")
	}
	got, err := clone.SelectCol(u.ID).From(u).One(txCtx)
	if err != nil || got != 2 || !strings.Contains(txExec.query, `"tenant"."users"`) {
		t.Fatalf("resolver = %d %v %s", got, err, txExec.query)
	}
	got, err = clone.WithExecutor(rootExec).SelectCol(u.ID).From(u).One(txCtx)
	if err != nil || got != 1 || root.explicitExec {
		t.Fatal("explicit override", got, err)
	}
	checkSelectSQL(t, root.SelectCol(u.ID).From(u), `SELECT "users"."id" FROM "auth"."users"`)
	for _, tc := range []struct {
		name      string
		c         *Client
		wantBegin bool
		wantSess  bool
	}{
		{"sql.DB", NewSQLClient(new(sql.DB), postgres.New()), true, false},
		{"sql.Conn", NewClient(WrapSQLConn(new(sql.Conn)), postgres.New()), true, false},
		{"sql.Tx", NewClient(WrapSQLTx(new(sql.Tx)), postgres.New()), false, true},
		{"Executor", NewClient(rootExec, postgres.New()), false, false},
	} {
		if tc.c.exec == nil {
			t.Fatalf("adapter %s is nil", tc.name)
		}
		if tc.wantBegin {
			if _, ok := tc.c.exec.(TxBeginner); !ok {
				t.Fatalf("%s not TxBeginner", tc.name)
			}
		}
		if tc.wantSess {
			if _, ok := tc.c.exec.(TxSession); !ok {
				t.Fatalf("%s not TxSession", tc.name)
			}
		}
	}
}

func TestSelect_DialectAndNodeErrors(t *testing.T) {
	u := usersForExpr()
	for _, d := range []ast.DialectSpec{mysql.New(), sqlite.New()} {
		b := NewBuilder(d)
		if _, _, err := b.SelectCol(u.ID).DistinctOn(u.ID).ToSQL(); !errors.Is(err, ErrUnsupportedByDialect) {
			t.Fatalf("%s DISTINCT ON: %v", d.Name(), err)
		}
		if d.Name() == "sqlite" {
			if _, _, err := b.SelectCol(u.ID).ForUpdate().ToSQL(); !errors.Is(err, ErrUnsupportedByDialect) {
				t.Fatal(err)
			}
		}
	}
	failure := errors.New("AST failed")
	bad := ast.NodeFunc(func(*ast.Writer) error { return failure })
	base := NewBuilder(postgres.New()).SelectCol(u.ID).From(u)
	for _, q := range []*ColQuery[int64]{NewBuilder(postgres.New()).SelectCol(ScalarExpr[int64]{node: bad}), base.Where(RawCond("?", bad)), base.GroupBy(bad), base.Having(RawCond("?", bad)), base.OrderBy(OrderExpr{expr: bad}), base.DistinctOn(bad)} {
		if text, args, err := q.ToSQL(); !errors.Is(err, failure) || text != "" || args != nil {
			t.Fatalf("AST error = %q %v %v", text, args, err)
		}
	}
}

func TestSelect_SliceBranchesAndOffsetDialects(t *testing.T) {
	u := usersForExpr()
	mgr, other := Alias(u, "mgr"), Alias(u, "other")
	b := NewBuilder(postgres.New())
	base := b.SelectCol(u.ID).From(u).Join(mgr, True()).GroupBy(u.ID).OrderBy(u.ID.Asc()).DistinctOn(u.ID)
	left := base.Join(other, True()).GroupBy(u.Name).OrderBy(u.Name.Desc()).DistinctOn(u.Name)
	_ = base.CrossJoin(other).GroupBy(u.Balance).OrderBy(u.Balance.Asc()).DistinctOn(u.Balance)
	checkSelectSQL(t, base, `SELECT DISTINCT ON ("users"."id") "users"."id" FROM "auth"."users" JOIN "auth"."users" AS "mgr" ON 1 = 1 GROUP BY "users"."id" ORDER BY "users"."id" ASC`)
	checkSelectSQL(t, left, `SELECT DISTINCT ON ("users"."id", "users"."name") "users"."id" FROM "auth"."users" JOIN "auth"."users" AS "mgr" ON 1 = 1 JOIN "auth"."users" AS "other" ON 1 = 1 GROUP BY "users"."id", "users"."name" ORDER BY "users"."id" ASC, "users"."name" DESC`)
	for _, tc := range []struct {
		d    ast.DialectSpec
		want string
	}{
		{postgres.New(), "SELECT $1::bigint OFFSET 2"},
		{mysql.New(), "SELECT ? LIMIT 18446744073709551615 OFFSET 2"},
		{sqlite.New(), "SELECT ? LIMIT -1 OFFSET 2"},
	} {
		checkSelectSQL(t, NewBuilder(tc.d).SelectCol(Val(1)).Offset(2), tc.want, 1)
	}
	for _, q := range []*SelectQuery[int64]{b.Select(func(*Row) int64 { return 0 }), b.SelectCol(u.ID).Limit(-1).SelectQuery, b.SelectCol(u.ID).Offset(-1).SelectQuery} {
		if _, _, err := q.ToSQL(); err == nil {
			t.Fatal("invalid SELECT accepted")
		}
	}
}

func TestSelect_HookContextAndMetadata(t *testing.T) {
	type key struct{}
	u := usersForExpr()
	e := &selectExec{rows: &selectRows{data: [][]any{{int64(1)}}}}
	var info HookInfo
	h := selectHook(func(ctx context.Context, got *HookInfo) (context.Context, func(HookResult)) {
		info = *got
		return context.WithValue(ctx, key{}, "hook"), nil
	})
	c := NewClient(e, postgres.New(), WithHooks(h)).WithSchema("tenant")
	txCtx := withCtxTx(t.Context(), c.txKey, &txRoot{session: &selectTxSession{selectExec: e}})
	_, err := c.SelectCol(u.ID).From(InSchema(u, "explicit")).Where(u.ID.Eq(7)).One(txCtx)
	if err != nil || e.ctx.Value(key{}) != "hook" || !info.InTx || info.Schema != "explicit" || info.SQL != e.query || !slices.Equal(info.Args, []any{int64(7)}) {
		t.Fatalf("hook info/context = %+v, %v", info, err)
	}
}

// Exercise the adapters through database/sql without a third-party SQL driver.
type selectConnector struct{ conn *selectSQLConn }

func (c selectConnector) Connect(context.Context) (driver.Conn, error) { return c.conn, nil }
func (c selectConnector) Driver() driver.Driver                        { return selectSQLDriver{c.conn} }

type selectSQLDriver struct{ conn *selectSQLConn }

func (d selectSQLDriver) Open(string) (driver.Conn, error) { return d.conn, nil }

type selectSQLConn struct {
	opts                       driver.TxOptions
	query                      string
	args                       []driver.NamedValue
	commits, rollbacks, closes int
	failure                    error
}

func (*selectSQLConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected Prepare")
}
func (c *selectSQLConn) Close() error              { return nil }
func (c *selectSQLConn) Begin() (driver.Tx, error) { return c, nil }
func (c *selectSQLConn) BeginTx(_ context.Context, opts driver.TxOptions) (driver.Tx, error) {
	c.opts = opts
	return c, c.failure
}
func (c *selectSQLConn) Commit() error   { c.commits++; return c.failure }
func (c *selectSQLConn) Rollback() error { c.rollbacks++; return c.failure }
func (c *selectSQLConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.query, c.args = query, args
	return driver.RowsAffected(3), c.failure
}
func (c *selectSQLConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.query, c.args = query, args
	return &selectSQLRows{conn: c}, c.failure
}

type selectSQLRows struct {
	conn *selectSQLConn
	read bool
}

func (*selectSQLRows) Columns() []string { return []string{"v"} }
func (r *selectSQLRows) Close() error    { r.conn.closes++; return nil }
func (r *selectSQLRows) Next(dest []driver.Value) error {
	if r.read {
		return io.EOF
	}
	r.read = true
	dest[0] = int64(42)
	return nil
}

func TestStdlib_Adapters(t *testing.T) {
	conn := &selectSQLConn{}
	db := sql.OpenDB(selectConnector{conn})
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	c := NewSQLClient(db, postgres.New())
	v, err := c.SelectCol(Val(int64(42))).One(t.Context())
	if err != nil || v != 42 || conn.closes != 1 || conn.query != "SELECT $1::bigint LIMIT 1" || len(conn.args) != 1 || conn.args[0].Value != int64(42) {
		t.Fatalf("sql.DB query = %d, %v, %+v", v, err, conn)
	}
	res, err := c.exec.ExecContext(t.Context(), "exec", 1)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 3 {
		t.Fatal(n, err)
	}
	if _, err := res.LastInsertId(); err == nil {
		t.Fatal("expected RowsAffected LastInsertId error")
	}
	beginner := c.exec.(TxBeginner)
	tx, err := beginner.BeginTx(t.Context(), &TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil || conn.opts.Isolation != driver.IsolationLevel(sql.LevelSerializable) || !conn.opts.ReadOnly {
		t.Fatalf("BeginTx = %v, %+v", err, conn.opts)
	}
	v, err = c.WithExecutor(tx).SelectCol(Val(int64(42))).One(t.Context())
	if err != nil || v != 42 {
		t.Fatal(v, err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := tx.Commit(canceled); err != nil || conn.commits != 1 {
		t.Fatalf("Commit = %v", err)
	}
	sqlConn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer sqlConn.Close()
	cc := NewClient(WrapSQLConn(sqlConn), postgres.New())
	tx, err = cc.exec.(TxBeginner).BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if conn.opts != (driver.TxOptions{}) {
		t.Fatal(conn.opts)
	}
	if err := tx.Rollback(canceled); err != nil || conn.rollbacks != 1 {
		t.Fatalf("Rollback = %v", err)
	}
	sqlTx, err := sqlConn.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ct := NewClient(WrapSQLTx(sqlTx), postgres.New())
	if !ct.explicitExec {
		t.Fatal("external transaction not pinned")
	}
	if _, err := ct.exec.ExecContext(t.Context(), "tx exec"); err != nil {
		t.Fatal(err)
	}
	if err := ct.exec.(TxSession).Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("sql driver failed")
	conn.failure = failure
	if _, err := cc.exec.(TxBeginner).BeginTx(t.Context(), nil); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if _, err := cc.exec.QueryContext(t.Context(), "bad query"); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if _, err := cc.exec.ExecContext(t.Context(), "bad exec"); !errors.Is(err, failure) {
		t.Fatal(err)
	}
}

func checkSelectSQL(t *testing.T, q interface{ ToSQL() (string, []any, error) }, want string, wantArgs ...any) {
	t.Helper()
	got, args, err := q.ToSQL()
	if err != nil || got != want || !slices.Equal(args, wantArgs) {
		t.Fatalf("SQL = %q %v %v; want %q %v", got, args, err, want, wantArgs)
	}
}

// Subqueries built inside the mapper are new objects on every row.
func TestRegression_SubqueryInsideMapper(t *testing.T) {
	u, o := usersForExpr(), usersForExpr()
	o2 := Alias(o, "o")
	run := func(cols int, fn func(*Row) int64) ([]int64, error) {
		row := make([]any, cols)
		for i := range row {
			row[i] = int64(7)
		}
		c := NewClient(&selectExec{rows: &selectRows{data: [][]any{row, row}}}, postgres.New())
		return c.Select(fn).From(u).All(t.Context())
	}
	count := func(where ...BoolExpr) ScalarExpr[int64] {
		return Scalar(SelectCol(CountAll()).From(o2).Where(where...))
	}

	for name, fn := range map[string]func(*Row) int64{
		"correlated scalar": func(r *Row) int64 { return r.Get(count(o2.ManagerID.EqCol(u.ID))) },
		"nested in expression": func(r *Row) int64 {
			return r.Get(CoalesceVal(count(o2.ID.Gt(3)), 0).As("n"))
		},
		"set operation": func(r *Row) int64 {
			return r.Get(Scalar(SelectCol(o2.ID).From(o2).Union(SelectCol(o2.Balance).From(o2)).Limit(1)))
		},
		"table alias created per row": func(r *Row) int64 {
			m := Alias(o, "m")
			return r.Get(Scalar(SelectCol(m.ID).From(m).Where(m.ID.EqCol(u.ID))))
		},
		"derived table created per row": func(r *Row) int64 {
			sub := NewSub("s")
			id := sub.Col(o2.ID)
			return r.Get(Scalar(SelectCol(id).From(sub.From(o2))))
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := run(1, fn); err != nil || !slices.Equal(got, []int64{7, 7}) {
				t.Fatalf("got %v err=%v", got, err)
			}
		})
	}

	t.Run("compiled parameter", func(t *testing.T) {
		c := NewClient(&selectExec{rows: &selectRows{data: [][]any{{int64(7)}, {int64(7)}}}}, postgres.New())
		q, err := CompileSelect(func(p *Params[int64]) *SelectQuery[int64] {
			least := p.Value()
			return c.Select(func(r *Row) int64 { return r.Get(count(o2.Balance.GtExpr(least))) }).From(u)
		})
		if err != nil {
			t.Fatal(err)
		}
		if got, err := q.All(t.Context(), 5); err != nil || !slices.Equal(got, []int64{7, 7}) {
			t.Fatalf("got %v err=%v", got, err)
		}
	})

	// Reads that differ from the plan would return another slot's value.
	a, b := InSchema(o, "tenant_a"), InSchema(o, "tenant_b")
	for name, pair := range map[string][2]ScalarExpr[int64]{
		"argument":      {count(o2.ID.Eq(1)), count(o2.ID.Eq(2))},
		"condition":     {count(o2.ID.Eq(1)), count(o2.Balance.Eq(1))},
		"outer schema":  {count(o2.ID.EqCol(a.ID)), count(o2.ID.EqCol(b.ID))},
		"inner table":   {Scalar(SelectCol(a.ID).From(a)), Scalar(SelectCol(b.ID).From(b))},
		"scalar column": {count(), u.ID.expr()},
	} {
		t.Run("swapped "+name, func(t *testing.T) {
			_, err := run(2, func(r *Row) int64 {
				first, second := pair[0], pair[1]
				if !r.IsPlanning() {
					first, second = second, first
				}
				return r.Get(first) + r.Get(second)
			})
			if !errors.Is(err, ErrInconsistentRowRead) {
				t.Fatalf("err = %v, want ErrInconsistentRowRead", err)
			}
		})
	}
}

type valuerInt int64

func (v valuerInt) Value() (driver.Value, error) { return "v", nil }

// PostgreSQL resolves a parameter with nothing to infer its type from as text.
func TestRegression_PostgresUntypedParams(t *testing.T) {
	u := usersForExpr()
	pg := NewBuilder(postgres.New())
	one := Val(int64(1))
	at := Val(time.Unix(0, 0).UTC())
	cte := NewRecursiveCTE("tree")
	id, depth := cte.AnchorCol(u.ID), cte.AnchorColAs(one, "depth")
	tree := cte.AnchorFrom(u).UnionAll(func(s *RecursiveStep) *SubQuery {
		s.Next(id, one)
		s.Next(depth, depth.Add(1))
		return s.From(cte)
	})
	sub := NewSub("s")
	n := sub.ColAs(one, "n")

	for _, tc := range []struct {
		name string
		q    interface {
			ToSQL() (string, []any, error)
		}
		want string
	}{
		{"projection", pg.Select5(one, Val(int32(1)), Val(1.5), Val(true), at.As("at")).From(u),
			`SELECT $1::bigint, $2::integer, $3::double precision, $4::boolean, $5::timestamptz AS "at" FROM "auth"."users"`},
		{"case", pg.SelectCol(Sum(When(u.Balance.Gt(5), one).Else(Val(int64(0))))).From(u),
			`SELECT SUM(CASE WHEN "users"."balance" > $1 THEN $2::bigint ELSE $3::bigint END) FROM "auth"."users"`},
		{"case without else", pg.SelectCol(When(u.Balance.Gt(5), one).End()).From(u),
			`SELECT CASE WHEN "users"."balance" > $1 THEN $2::bigint END FROM "auth"."users"`},
		{"update set case", pg.Update(u).SetExpr(u.Balance, When(u.ID.Eq(1), one).Else(one)).AllowGlobal(),
			`UPDATE "auth"."users" SET "balance" = CASE WHEN "users"."id" = $1 THEN $2::bigint ELSE $3::bigint END`},
		{"returning", pg.Delete(u).Where(u.ID.Eq(1)).ReturningCol(one),
			`DELETE FROM "auth"."users" WHERE "users"."id" = $1 RETURNING $2::bigint`},
		{"derived table", pg.SelectCol(n).From(sub.From(u)),
			`SELECT "s"."n" FROM (SELECT $1::bigint AS "n" FROM "auth"."users") AS "s"`},
		{"recursive anchor but not step", pg.With(tree).SelectCol(depth).From(tree),
			`WITH RECURSIVE "tree" AS (SELECT "users"."id", $1::bigint AS "depth" FROM "auth"."users" UNION ALL SELECT $2, ("tree"."depth" + $3) FROM "tree") SELECT "tree"."depth" FROM "tree"`},
		{"set operands", pg.SelectCol(at).Union(pg.SelectCol(at)).Union(pg.SelectCol(at)),
			`SELECT $1::timestamptz UNION SELECT $2 UNION SELECT $3`},

		// Another expression or the target column already determines these types.
		{"case with typed branch", pg.SelectCol(When(u.ID.Eq(1), u.Balance).Else(one)).From(u),
			`SELECT CASE WHEN "users"."id" = $1 THEN "users"."balance" ELSE $2 END FROM "auth"."users"`},
		{"set operand beside column", pg.SelectCol(one).Union(pg.SelectCol(u.ID).From(u)),
			`SELECT $1 UNION SELECT "users"."id" FROM "auth"."users"`},
		{"set operand after column", pg.SelectCol(u.ID).From(u).Union(pg.SelectCol(one)),
			`SELECT "users"."id" FROM "auth"."users" UNION SELECT $1`},
		{"insert select", pg.InsertFrom(u).Cols(u.Balance).Query(SubSelect(one)),
			`INSERT INTO "auth"."users" ("balance") SELECT $1`},
		{"update set", pg.Update(u).SetExpr(u.Balance, one).AllowGlobal(),
			`UPDATE "auth"."users" SET "balance" = $1`},
		{"comparison", pg.SelectCol(u.ID).From(u).Where(u.ID.EqExpr(one)),
			`SELECT "users"."id" FROM "auth"."users" WHERE "users"."id" = $1`},

		// Text is PostgreSQL's own default, and a Valuer decides its own encoding.
		{"string", pg.Select2(Val("a"), When(u.ID.Eq(1), Val("a")).Else(Val("b"))).From(u),
			`SELECT $1, CASE WHEN "users"."id" = $2 THEN $3 ELSE $4 END FROM "auth"."users"`},
		{"valuer", pg.SelectCol(Val(valuerInt(1))), `SELECT $1`},
		{"bytes", pg.Select2(Val([]byte("{}")), Val(json.RawMessage("{}"))), `SELECT $1, $2`},
		{"mysql", NewBuilder(mysql.New()).SelectCol(When(u.ID.Eq(1), one).Else(one)).From(u),
			"SELECT CASE WHEN `users`.`id` = ? THEN ? ELSE ? END FROM `users`"},
		{"sqlite", NewBuilder(sqlite.New()).SelectCol(one), `SELECT ?`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := tc.q.ToSQL()
			if err != nil || got != tc.want {
				t.Fatalf("got  %s (err=%v)\nwant %s", got, err, tc.want)
			}
		})
	}

	t.Run("compiled parameter", func(t *testing.T) {
		q, err := CompileSelect(func(p *Params[int64]) *SelectQuery[int64] {
			return pg.SelectCol(p.Value()).From(u).SelectQuery
		})
		if err != nil || q.SQL() != `SELECT $1::bigint FROM "auth"."users"` {
			t.Fatalf("got %v err=%v", q, err)
		}
	})
}
