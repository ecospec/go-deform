package deform

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
	"github.com/ecospec/go-deform/internal/ast"
)

func TestSelect_ComplexNestedPlaceholderOrdering(t *testing.T) {
	u := usersForExpr()
	cb := NewCTE("agg")
	uid, sum := cb.Col(u.ID), cb.ColAs(Sum(u.Balance), "s")
	cte := cb.From(u).Where(u.Name.Eq("p1")).GroupBy(u.ID)
	lb := NewLateral("lat")
	lid := lb.Col(u.ID)
	lat := lb.From(u).Where(u.ManagerID.EqCol(u.ID), u.Balance.Gt(200)).Limit(1)
	ids := SelectCol(u.ID).From(u).Where(u.Balance.Gte(400))
	q := NewBuilder(postgres.New()).With(cte).SelectCol(When(sum.Gt(100), lid).Else(Val(int64(0)))).From(u).
		LeftJoin(cte, u.ID.EqCol(uid)).LeftJoinLateral(lat, True()).Where(u.ID.InSub(ids))
	checkSelectSQL(t, q, `WITH "agg" AS (SELECT "users"."id", SUM("users"."balance") AS "s" FROM "auth"."users" WHERE "users"."name" = $1 GROUP BY "users"."id") SELECT CASE WHEN "agg"."s" > $2 THEN "lat"."id" ELSE $3 END FROM "auth"."users" LEFT JOIN "agg" ON "users"."id" = "agg"."id" LEFT JOIN LATERAL (SELECT "users"."id" FROM "auth"."users" WHERE ("users"."manager_id" = "users"."id" AND "users"."balance" > $4) LIMIT 1) AS "lat" ON 1 = 1 WHERE "users"."id" IN (SELECT "users"."id" FROM "auth"."users" WHERE "users"."balance" >= $5)`, "p1", int64(100), int64(0), int64(200), int64(400))
}

func TestSubquery_DerivedScalarExistsAndSchema(t *testing.T) {
	u := usersForExpr()
	b := NewSub("agg")
	sum := b.ColAs(Sum(u.Balance), "s")
	sub := b.From(u).Where(u.ID.Gt(1))
	c := NewBuilder(postgres.New()).WithSchema("tenant_1")
	checkSelectSQL(t, c.SelectCol(sum).From(sub), `SELECT "agg"."s" FROM (SELECT SUM("users"."balance") AS "s" FROM "tenant_1"."users" WHERE "users"."id" > $1) AS "agg"`, int64(1))
	checkSelectSQL(t, c.SelectCol(sum).From(u).Join(sub, True()), `SELECT "agg"."s" FROM "tenant_1"."users" JOIN (SELECT SUM("users"."balance") AS "s" FROM "tenant_1"."users" WHERE "users"."id" > $1) AS "agg" ON 1 = 1`, int64(1))
	cb := NewCTE("agg")
	cs := cb.ColAs(Sum(u.Balance), "s")
	checkSelectSQL(t, c.With(cb.From(u)).SelectCol(cs).From(cb.From(u)), `WITH "agg" AS (SELECT SUM("users"."balance") AS "s" FROM "tenant_1"."users") SELECT "agg"."s" FROM "agg"`)
	sq := SelectCol(u.ID).From(u).Where(u.ID.Eq(2))
	checkSelectSQL(t, c.SelectCol(Scalar(sq)).Where(Exists(SubSelectOne().From(u).Where(u.Name.Eq("yes"))), NotExists(SubSelect(u.ID).From(u).Where(u.ID.Eq(3)))), `SELECT (SELECT "users"."id" FROM "tenant_1"."users" WHERE "users"."id" = $1) WHERE (EXISTS (SELECT 1 FROM "tenant_1"."users" WHERE "users"."name" = $2) AND NOT EXISTS (SELECT "users"."id" FROM "tenant_1"."users" WHERE "users"."id" = $3))`, int64(2), "yes", int64(3))
	checkSelectSQL(t, c.SelectCol(u.ID).Where(u.ID.NotInSub(sq)), `SELECT "users"."id" WHERE "users"."id" NOT IN (SELECT "users"."id" FROM "tenant_1"."users" WHERE "users"."id" = $1)`, int64(2))
}

func TestRecursiveCTE_AlignedColumnsAndValidation(t *testing.T) {
	u := usersForExpr()
	tree := NewRecursiveCTE("tree")
	id, depth := tree.AnchorCol(u.ID), tree.AnchorColAs(Val(1), "depth")
	child := Alias(u, "c")
	anchor := tree.AnchorFrom(u).Where(u.ID.Eq(10))
	recursive := anchor.UnionAll(func(step *RecursiveStep) *SubQuery {
		step.Next(depth, depth.Add(1))
		step.Next(id, child.ID)
		return step.From(child).Join(tree, child.ManagerID.EqCol(id)).Where(depth.Lt(3))
	})
	c := NewBuilder(postgres.New()).WithSchema("tenant_1")
	checkSelectSQL(t, c.With(recursive).Select2(id, depth).From(recursive), `WITH RECURSIVE "tree" AS (SELECT "users"."id", $1::bigint AS "depth" FROM "tenant_1"."users" WHERE "users"."id" = $2 UNION ALL SELECT "c"."id", ("tree"."depth" + $3) FROM "tenant_1"."users" AS "c" JOIN "tree" ON "c"."manager_id" = "tree"."id" WHERE "tree"."depth" < $4) SELECT "tree"."id", "tree"."depth" FROM "tree"`, 1, int64(10), 1, 3)
	union := anchor.Union(func(s *RecursiveStep) *SubQuery { s.Next(id, child.ID); s.Next(depth, Val(2)); return s.From(child) })
	sql, _, err := c.With(union).SelectCol(id).From(union).ToSQL()
	if err != nil || !strings.Contains(sql, " UNION SELECT ") {
		t.Fatalf("recursive union: %s %v", sql, err)
	}
	for name, fn := range map[string]func(*RecursiveStep) *SubQuery{
		"missing": func(s *RecursiveStep) *SubQuery { s.Next(id, child.ID); return s.From(child) },
		"duplicate": func(s *RecursiveStep) *SubQuery {
			s.Next(id, child.ID)
			s.Next(id, child.ID)
			s.Next(depth, Val(2))
			return s.From(child)
		},
		"foreign": func(s *RecursiveStep) *SubQuery { s.Next(u.ID, child.ID); s.Next(depth, Val(2)); return s.From(child) },
		"nil":     func(*RecursiveStep) *SubQuery { return nil },
	} {
		t.Run(name, func(t *testing.T) {
			r := anchor.UnionAll(fn)
			if _, _, err := c.With(r).SelectCol(id).From(r).ToSQL(); err == nil {
				t.Fatal("invalid recursive step accepted")
			}
		})
	}
}

func TestSubquery_ScopesAndRegistrationSnapshots(t *testing.T) {
	u := usersForExpr()
	audit := InSchema(u, "audit")
	b := NewCTE("agg")
	id := b.Col(u.ID)
	snapshot := b.From(u)
	b.Col(u.Name)
	c := NewBuilder(postgres.New())
	checkSelectSQL(t, c.With(snapshot).SelectCol(u.ID).From(u).Where(Exists(SubSelectOne().From(audit)), u.ID.Eq(1)), `WITH "agg" AS (SELECT "users"."id" FROM "auth"."users") SELECT "users"."id" FROM "auth"."users" WHERE (EXISTS (SELECT 1 FROM "audit"."users") AND "users"."id" = $1)`, int64(1))
	checkSelectSQL(t, c.With(snapshot).SelectCol(id).From(snapshot), `WITH "agg" AS (SELECT "users"."id" FROM "auth"."users") SELECT "agg"."id" FROM "agg"`)
	// Correlated references must retain outer cross-schema disambiguation.
	checkSelectSQL(t, c.SelectCol(u.ID).From(u).Join(audit, u.ID.EqCol(audit.ID)).Where(Exists(SubSelectOne().Where(u.ID.Eq(1)))), `SELECT "auth"."users"."id" FROM "auth"."users" JOIN "audit"."users" ON "auth"."users"."id" = "audit"."users"."id" WHERE EXISTS (SELECT 1 WHERE "auth"."users"."id" = $1)`, int64(1))
	for _, b := range []*SubBuilder{NewCTE("bad"), NewSub("bad")} {
		b.Col(u.ID.Add(1))
		if _, _, err := c.SelectCol(u.ID).From(b.From(u)).ToSQL(); err == nil {
			t.Fatal("computed Col requires ColAs")
		}
	}
	nb := NewSub("nullable")
	nc := nb.Col(u.ManagerID)
	if _, _, err := c.SelectCol(nc).From(nb.From(u)).ToSQL(); err != nil {
		t.Fatal(err)
	}
	jb := NewSub("json")
	jc := jb.Col(u.Data)
	if _, _, err := c.SelectCol(jc).From(jb.From(u)).ToSQL(); err != nil {
		t.Fatal(err)
	}
}

func TestSelect_LateralDialect(t *testing.T) {
	u := usersForExpr()
	sb := NewLateral("lat")
	id := sb.Col(u.ID)
	sub := sb.From(u)
	for _, d := range []ast.DialectSpec{postgres.New(), mysql.New(), sqlite.New()} {
		c := NewBuilder(d)
		for _, q := range []*ColQuery[int64]{c.SelectCol(id).From(u).JoinLateral(sub, True()), c.SelectCol(id).From(u).LeftJoinLateral(sub, True())} {
			_, _, err := q.ToSQL()
			if d.Name() == "sqlite" {
				if !errors.Is(err, ErrUnsupportedByDialect) {
					t.Fatal(err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestSelect_SetOperationsAndBranches(t *testing.T) {
	for _, d := range []ast.DialectSpec{postgres.New(), mysql.New(), sqlite.New()} {
		c := NewBuilder(d)
		base := c.SelectCol(Val(1))
		rhs := c.SelectCol(Val(2))
		for _, tc := range []struct {
			op string
			q  *ColQuery[int]
		}{{"UNION", base.Union(rhs)}, {"UNION ALL", base.UnionAll(rhs)}, {"INTERSECT", base.Intersect(rhs)}, {"EXCEPT", base.Except(rhs)}} {
			p1, p2 := "?", "?"
			if d.Name() == "postgresql" {
				p1, p2 = "$1::bigint", "$2"
			}
			checkSelectSQL(t, tc.q.OrderBy(Raw[int]("1").Desc()).Limit(10).Offset(2), "SELECT "+p1+" "+tc.op+" SELECT "+p2+" ORDER BY 1 DESC LIMIT 10 OFFSET 2", 1, 2)
		}
		left := base.Union(rhs)
		_ = left.Union(c.SelectCol(Val(9)))
		branch := left.Except(c.SelectCol(Val(3)))
		if _, args, err := branch.ToSQL(); err != nil || !slices.Equal(args, []any{1, 2, 3}) {
			t.Fatal(args, err)
		}
		if _, args, err := left.ToSQL(); err != nil || !slices.Equal(args, []any{1, 2}) {
			t.Fatal(args, err)
		}
		p := "?"
		if d.Name() == "postgresql" {
			p = "$1::bigint"
		}
		checkSelectSQL(t, base, "SELECT "+p, 1)
		// The result mapping remains that of the left query.
		mapped := c.Select(func(r *Row) int { return r.Get(Val(1)) }).UnionAll(c.Select(func(r *Row) int { return r.Get(Val(2)) }))
		if _, _, err := mapped.ToSQL(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSelect_CountSQLAndCopyOnWrite(t *testing.T) {
	u := usersForExpr()
	cb := NewCTE("ids")
	id := cb.Col(u.ID)
	cte := cb.From(u).Where(u.Name.Eq("cte"))
	c := NewBuilder(postgres.New()).With(cte)
	base := c.SelectCol(id).From(cte).Where(id.Gt(1)).OrderBy(id.Desc()).Limit(5).Offset(2).ForUpdate()
	prefix := `WITH "ids" AS (SELECT "users"."id" FROM "auth"."users" WHERE "users"."name" = $1) `
	for _, tc := range []struct {
		name string
		q    *ColQuery[int64]
		body string
		args []any
	}{
		{"fast", base, `SELECT COUNT(*) FROM "ids" WHERE "ids"."id" > $2`, []any{"cte", int64(1)}},
		{"distinct", base.Distinct(), `SELECT COUNT(*) FROM (SELECT DISTINCT "ids"."id" FROM "ids" WHERE "ids"."id" > $2) AS "_deform_cnt"`, []any{"cte", int64(1)}},
		{"distinct on", base.DistinctOn(id), `SELECT COUNT(*) FROM (SELECT DISTINCT ON ("ids"."id") "ids"."id" FROM "ids" WHERE "ids"."id" > $2) AS "_deform_cnt"`, []any{"cte", int64(1)}},
		{"group", base.GroupBy(id).Having(CountAll().Gt(2)), `SELECT COUNT(*) FROM (SELECT "ids"."id" FROM "ids" WHERE "ids"."id" > $2 GROUP BY "ids"."id" HAVING COUNT(*) > $3) AS "_deform_cnt"`, []any{"cte", int64(1), int64(2)}},
		{"union", c.SelectCol(id).From(cte).Where(id.Gt(1)).Union(SelectCol(Val(int64(9)))).OrderBy(id.Desc()).Limit(5).Offset(2), `SELECT COUNT(*) FROM (SELECT "ids"."id" FROM "ids" WHERE "ids"."id" > $2 UNION SELECT $3) AS "_deform_cnt"`, []any{"cte", int64(1), int64(9)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, beforeArgs, err := tc.q.ToSQL()
			if err != nil {
				t.Fatal(err)
			}
			got, args, err := tc.q.ToCountSQL()
			if err != nil || got != prefix+tc.body || !slices.Equal(args, tc.args) {
				t.Fatalf("count: %s %v %v", got, args, err)
			}
			after, afterArgs, err := tc.q.ToSQL()
			if err != nil || before != after || !slices.Equal(beforeArgs, afterArgs) {
				t.Fatal("Count mutated query")
			}
			e := &pageExec{results: []*selectRows{{data: [][]any{{int64(7)}}}}}
			q := *tc.q.SelectQuery
			q.client = c.WithExecutor(e)
			n, err := q.Count(t.Context())
			if err != nil || n != 7 || len(e.queries) != 1 || e.queries[0] != got {
				t.Fatalf("Count: %d %v %v", n, err, e.queries)
			}
		})
	}
	// Hoisting and quoting are portable to all three dialects.
	for _, d := range []ast.DialectSpec{mysql.New(), sqlite.New()} {
		q := NewBuilder(d).With(cte).SelectCol(id).From(cte).Distinct().Limit(3)
		sql, args, err := q.ToCountSQL()
		if err != nil || !strings.HasPrefix(sql, "WITH ") || strings.Count(sql, "WITH ") != 1 || strings.Contains(sql, "(WITH ") || !slices.Equal(args, []any{"cte"}) {
			t.Fatalf("hoisted: %s %v %v", sql, args, err)
		}
	}
}

type pageExec struct {
	results []*selectRows
	queries []string
	err     error
}

func (*pageExec) ExecContext(context.Context, string, ...any) (Result, error) { return nil, nil }
func (e *pageExec) QueryContext(_ context.Context, q string, _ ...any) (Rows, error) {
	e.queries = append(e.queries, q)
	if e.err != nil {
		return nil, e.err
	}
	if len(e.queries) > len(e.results) {
		return nil, errors.New("unexpected data query")
	}
	return e.results[len(e.queries)-1], nil
}

func TestSelect_PageShortCircuitAndErrors(t *testing.T) {
	for _, tc := range []struct {
		name              string
		total             int64
		page, size, calls int
	}{
		{"zero", 0, 1, 10, 1}, {"out of range", 10, 2, 10, 1}, {"normal", 3, 1, 2, 2}, {"normalize", 3, -1, 2, 2}, {"overflow", 3, math.MaxInt, math.MaxInt, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := &pageExec{results: []*selectRows{{data: [][]any{{tc.total}}}, {data: [][]any{{int64(8)}}}}}
			q := NewClient(e, postgres.New()).SelectCol(Val(int64(8)))
			got, err := q.Page(t.Context(), tc.page, tc.size)
			if err != nil || got.Total != tc.total || got.Page != max(1, tc.page) || got.PageSize != tc.size || len(e.queries) != tc.calls {
				t.Fatalf("Page: %+v %v calls=%v", got, err, e.queries)
			}
			if tc.calls == 1 && got.Items != nil {
				t.Fatal("short circuit items")
			}
			if tc.calls == 2 && (!slices.Equal(got.Items, []int64{8}) || !strings.HasSuffix(e.queries[1], " LIMIT 2 OFFSET 0")) {
				t.Fatalf("data query: %+v %v", got, e.queries)
			}
			checkSelectSQL(t, q, "SELECT $1::bigint", int64(8))
		})
	}
	e := &pageExec{}
	q := NewClient(e, postgres.New()).SelectCol(Val(1))
	if _, err := q.Page(t.Context(), 1, 0); err == nil || len(e.queries) != 0 {
		t.Fatal("invalid page size queried")
	}
	failure := errors.New("query failed")
	e.err = failure
	if _, err := q.Page(t.Context(), 1, 2); !errors.Is(err, failure) || len(e.queries) != 1 {
		t.Fatal(err, e.queries)
	}
	if _, err := NewBuilder(postgres.New()).SelectCol(Val(1)).Count(t.Context()); !errors.Is(err, ErrNoExecutor) {
		t.Fatal(err)
	}
	for _, rows := range []*selectRows{{}, {scanErr: failure, data: [][]any{{int64(1)}}}, {nextErr: failure}, {closeErr: failure, data: [][]any{{int64(1)}}}} {
		_, err := NewClient(&pageExec{results: []*selectRows{rows}}, postgres.New()).SelectCol(Val(1)).Count(t.Context())
		if err == nil || rows.closes != 1 {
			t.Fatal("Count row error/close", err, rows.closes)
		}
	}
}

func TestSelect_ConcurrentCountBranches(t *testing.T) {
	u := usersForExpr()
	q := NewBuilder(postgres.New()).SelectCol(u.ID).From(u).Distinct().OrderBy(u.ID.Asc()).Limit(5)
	var wg sync.WaitGroup
	for i := range 10 {
		wg.Go(func() {
			branch := q.Where(u.ID.Gt(int64(i)))
			if _, _, err := branch.ToCountSQL(); err != nil {
				t.Error(err)
			}
			if _, _, err := branch.ToSQL(); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	checkSelectSQL(t, q, `SELECT DISTINCT "users"."id" FROM "auth"."users" ORDER BY "users"."id" ASC LIMIT 5`)
}

func TestSelect_SetOperandPagingAndOrdering(t *testing.T) {
	u := usersForExpr()
	c := NewBuilder(postgres.New())
	q := c.SelectCol(u.ID).From(u).Union(c.SelectCol(u.ID).From(u).Where(u.ID.Gt(2)).OrderBy(u.ID.Desc()).Limit(1)).OrderBy(u.ID.Asc()).Limit(5)
	checkSelectSQL(t, q, `SELECT "users"."id" FROM "auth"."users" UNION SELECT * FROM (SELECT "users"."id" FROM "auth"."users" WHERE "users"."id" > $1 ORDER BY "users"."id" DESC LIMIT 1) AS "_deform_set" ORDER BY "id" ASC LIMIT 5`, int64(2))
	// INTERSECT has higher precedence in PG/MySQL; fluent composition is left-associated.
	mixed := c.SelectCol(Val(1)).Union(c.SelectCol(Val(2))).Intersect(c.SelectCol(Val(3)))
	checkSelectSQL(t, mixed, `SELECT * FROM (SELECT $1::bigint UNION SELECT $2) AS "_deform_set" INTERSECT SELECT $3`, 1, 2, 3)
	bad := c.SelectCol(Val(1)).Union(nil)
	if _, _, err := bad.ToSQL(); err == nil {
		t.Fatal("nil set operand accepted")
	}
}

func TestSubquery_BranchWrappers(t *testing.T) {
	u := usersForExpr()
	m := Alias(u, "m")
	sb := NewSub("s")
	id := sb.Col(u.ID)
	base := sb.From(u).Where(u.ID.Gt(0)).GroupBy(u.ID).OrderBy(u.ID.Asc())
	left := base.WhereIf(true, u.Name.Eq("left")).OrWhere(u.ID.Eq(5)).Having(CountAll().Gt(1)).Distinct().Limit(3).Offset(1).LeftJoin(m, True())
	_ = base.Where(u.Name.Eq("right")).GroupBy(u.Name).OrderBy(u.Name.Desc()).Join(m, True())
	c := NewBuilder(postgres.New())
	checkSelectSQL(t, c.SelectCol(id).From(base), `SELECT "s"."id" FROM (SELECT "users"."id" FROM "auth"."users" WHERE "users"."id" > $1 GROUP BY "users"."id" ORDER BY "users"."id" ASC) AS "s"`, int64(0))
	sql, args, err := c.SelectCol(id).From(left).ToSQL()
	if err != nil || !slices.Equal(args, []any{int64(0), "left", int64(5), int64(1)}) || !strings.Contains(sql, "LEFT JOIN") || !strings.Contains(sql, "LIMIT 3 OFFSET 1") {
		t.Fatal(sql, args, err)
	}
	for _, q := range []*SubQuery{base.Join(m, True()), base.RightJoin(m, True()), base.FullJoin(m, True()), base.CrossJoin(m), base.DistinctOn(u.ID), base.WhereIf(false, u.ID.Eq(8)), base.JoinLateral(sb.From(m), True()), base.LeftJoinLateral(sb.From(m), True())} {
		if _, _, err := c.SelectCol(id).From(q).ToSQL(); err != nil {
			t.Fatal(err)
		}
	}
	tree := NewRecursiveCTE("t")
	tid := tree.AnchorCol(u.ID)
	anchor := tree.AnchorFrom(u)
	branch := anchor.LeftJoin(m, True()).Where(u.ID.Eq(1)).OrWhere(u.ID.Eq(2)).WhereIf(true, u.ID.Gt(0)).GroupBy(u.ID).Having(CountAll().Gt(0)).Distinct()
	r := branch.UnionAll(func(s *RecursiveStep) *SubQuery { s.Next(tid, u.ID); return s.From(u) })
	if _, _, err := c.With(r).SelectCol(tid).From(r).ToSQL(); err != nil {
		t.Fatal(err)
	}
	// Client With appends on independent branches and never changes an earlier SELECT.
	cb := NewCTE("one")
	cid := cb.Col(u.ID)
	one := cb.From(u)
	cb2 := NewCTE("two")
	cb2.Col(u.ID)
	two := cb2.From(u)
	root := c.With(one)
	snapshot := root.SelectCol(cid).From(one)
	_ = root.With(two)
	_ = root.With(one)
	checkSelectSQL(t, snapshot, `WITH "one" AS (SELECT "users"."id" FROM "auth"."users") SELECT "one"."id" FROM "one"`)
}

func TestSelect_RecursiveCountHoisting(t *testing.T) {
	u := usersForExpr()
	tree := NewRecursiveCTE("t")
	id := tree.AnchorCol(u.ID)
	r := tree.AnchorFrom(u).Where(u.ID.Eq(1)).UnionAll(func(s *RecursiveStep) *SubQuery { s.Next(id, u.ID); return s.From(u).Join(tree, u.ManagerID.EqCol(id)) })
	c := NewBuilder(postgres.New()).With(r)
	prefix := `WITH RECURSIVE "t" AS (SELECT "users"."id" FROM "auth"."users" WHERE "users"."id" = $1 UNION ALL SELECT "users"."id" FROM "auth"."users" JOIN "t" ON "users"."manager_id" = "t"."id") `
	for _, distinct := range []bool{false, true} {
		q := c.SelectCol(id).From(r).Limit(2)
		body := `SELECT COUNT(*) FROM "t"`
		if distinct {
			q = q.Distinct()
			body = `SELECT COUNT(*) FROM (SELECT DISTINCT "t"."id" FROM "t") AS "_deform_cnt"`
		}
		sql, args, err := q.ToCountSQL()
		if err != nil || sql != prefix+body || !slices.Equal(args, []any{int64(1)}) {
			t.Fatal(sql, args, err)
		}
	}
}

func TestSubquery_ErrorPropagation(t *testing.T) {
	failure := errors.New("node failed")
	bad := ScalarExpr[int64]{node: ast.NodeFunc(func(*ast.Writer) error { return failure })}
	c := NewBuilder(postgres.New())
	u := usersForExpr()
	cb := NewCTE("bad")
	cb.ColAs(bad, "v")
	sb := NewSub("bad")
	col := sb.ColAs(bad, "v")
	for _, q := range []*ColQuery[int64]{c.With(cb.From(u)).SelectCol(u.ID), c.SelectCol(col).From(sb.From(u)), c.SelectCol(Scalar(SelectCol(bad))), c.SelectCol(u.ID).Where(Exists(SubSelect(bad))), c.SelectCol(u.ID).Where(NotExists(SubSelect(bad))), c.SelectCol(u.ID).Union(SelectCol(bad))} {
		if sql, args, err := q.ToSQL(); !errors.Is(err, failure) || sql != "" || args != nil {
			t.Fatal(sql, args, err)
		}
	}
	tree := NewRecursiveCTE("bad")
	id := tree.AnchorCol(u.ID)
	r := tree.AnchorFrom(u).UnionAll(func(s *RecursiveStep) *SubQuery { s.Next(id, bad); return s.From(u) })
	if _, _, err := c.With(r).SelectCol(id).From(r).ToSQL(); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	for _, b := range []*SubBuilder{NewSub(""), NewCTE("empty_col"), NewCTE("duplicate")} {
		if b.name == "duplicate" {
			b.Col(u.ID)
			b.Col(u.ID)
		} else {
			b.ColAs(u.ID, "")
		}
		if _, _, err := c.SelectCol(u.ID).From(b.From(u)).ToSQL(); err == nil {
			t.Fatal("invalid names accepted")
		}
	}
	if _, _, err := c.With(sb.From(u)).SelectCol(u.ID).ToSQL(); err == nil {
		t.Fatal("derived table accepted as CTE")
	}
}

func TestSelect_CountDropsOnlyTopLevelParameters(t *testing.T) {
	u := usersForExpr()
	c := NewBuilder(postgres.New())
	base := c.SelectCol(Val("projection")).From(u).Where(u.Name.Eq("where")).OrderBy(Val("order").Asc()).Limit(2).Offset(1).ForUpdate()
	sql, args, err := base.ToCountSQL()
	if err != nil || sql != `SELECT COUNT(*) FROM "auth"."users" WHERE "users"."name" = $1` || !slices.Equal(args, []any{"where"}) {
		t.Fatal(sql, args, err)
	}
	wrapped := c.SelectCol(Val("projection")).From(u).Where(u.Name.Eq("where")).Distinct().Union(c.SelectCol(Val("rhs")).OrderBy(Val("rhs order").Asc()).Limit(1)).OrderBy(Val("order").Asc()).Limit(2).Offset(1).ForUpdate()
	sql, args, err = wrapped.ToCountSQL()
	if err != nil || !slices.Equal(args, []any{"projection", "where", "rhs", "rhs order"}) || !strings.Contains(sql, "LIMIT 1") || strings.Contains(sql, "LIMIT 2") || strings.Contains(sql, "FOR UPDATE") {
		t.Fatal(sql, args, err)
	}
}

func TestSelect_PageDataQueryFailure(t *testing.T) {
	failure := errors.New("scan failed")
	rows := &selectRows{scanErr: failure, data: [][]any{{int64(1)}}}
	e := &pageExec{results: []*selectRows{{data: [][]any{{int64(2)}}}, rows}}
	_, err := NewClient(e, postgres.New()).SelectCol(Val(int64(1))).Page(t.Context(), 1, 1)
	if !errors.Is(err, failure) || len(e.queries) != 2 || rows.closes != 1 {
		t.Fatal(err, e.queries, rows.closes)
	}
}

func TestSelect_CountUsesResolverAndHooks(t *testing.T) {
	type key struct{}
	root := &selectExec{rows: &selectRows{data: [][]any{{int64(99)}}}}
	tx := &selectExec{rows: &selectRows{data: [][]any{{int64(4)}}}}
	var info HookInfo
	var result HookResult
	c := NewClient(root, postgres.New(), WithHooks(selectHook(func(ctx context.Context, i *HookInfo) (context.Context, func(HookResult)) {
		info = *i
		return context.WithValue(ctx, key{}, true), func(r HookResult) { result = r }
	})))
	txCtx := withCtxTx(t.Context(), c.txKey, &txRoot{session: &selectTxSession{selectExec: tx}})
	n, err := c.SelectCol(Val(1)).Count(txCtx)
	if err != nil || n != 4 || !info.InTx || info.SQL != "SELECT COUNT(*)" || result.Rows != 1 || tx.ctx.Value(key{}) != true || root.query != "" {
		t.Fatal(n, err, info, result)
	}
}

func TestTuple_LateralPreservesOneValues(t *testing.T) {
	c := NewBuilder(postgres.New())
	sub := SubSelectOne().From(usersForExpr())
	sub.Meta = namedQueryMeta("s")
	_, _, err := c.Select2(Val(1), Val(2)).JoinLateral(sub, True()).LeftJoinLateral(sub, True()).OneValues(t.Context())
	if !errors.Is(err, ErrNoExecutor) {
		t.Fatal(err)
	}
	_, _, _, err = c.Select3(Val(1), Val(2), Val(3)).JoinLateral(sub, True()).LeftJoinLateral(sub, True()).OneValues(t.Context())
	if !errors.Is(err, ErrNoExecutor) {
		t.Fatal(err)
	}
	_, _, _, _, err = c.Select4(Val(1), Val(2), Val(3), Val(4)).JoinLateral(sub, True()).LeftJoinLateral(sub, True()).OneValues(t.Context())
	if !errors.Is(err, ErrNoExecutor) {
		t.Fatal(err)
	}
	_, _, _, _, _, err = c.Select5(Val(1), Val(2), Val(3), Val(4), Val(5)).JoinLateral(sub, True()).LeftJoinLateral(sub, True()).OneValues(t.Context())
	if !errors.Is(err, ErrNoExecutor) {
		t.Fatal(err)
	}
}

func TestSubBuilder_NullColAndNullColAs(t *testing.T) {
	u := usersForExpr()
	cb := NewCTE("c")
	mgr := cb.NullCol(u.ManagerID)
	note := cb.NullColAs(NullIf(u.Name, Val("")), "opt_name")
	var _ NullableCol = mgr
	var _ NullableCol = note
	cte := cb.From(u)

	q := NewBuilder(postgres.New()).With(cte).
		Select2(mgr, note).From(cte).
		Where(mgr.IsNull(), note.IsNotNull())
	got, args, err := q.ToSQL()
	if err != nil {
		t.Fatalf("CTE NullCol ToSQL failed: %v", err)
	}
	want := `WITH "c" AS (SELECT "users"."manager_id", NULLIF("users"."name", $1) AS "opt_name" FROM "auth"."users") SELECT "c"."manager_id", "c"."opt_name" FROM "c" WHERE ("c"."manager_id" IS NULL AND "c"."opt_name" IS NOT NULL)`
	if got != want || !slices.Equal(args, []any{""}) {
		t.Fatalf("got %q %v, want %q", got, args, want)
	}

	// Duplicate column registration error.
	dupCB := NewCTE("dup")
	_ = dupCB.NullCol(u.ManagerID)
	_ = dupCB.NullColAs(u.Name, "manager_id")
	if _, _, err := NewBuilder(postgres.New()).With(dupCB.From(u)).SelectCol(Val(1)).From(u).ToSQL(); err == nil {
		t.Fatal("expected duplicate NullColAs error")
	}

	// Nil expression in NullColAs propagates error instead of panicking.
	nilCB := NewCTE("bad")
	badCol := nilCB.NullColAs(Expr[string](nil), "x")
	if _, _, err := NewBuilder(postgres.New()).With(nilCB.From(u)).SelectCol(badCol).From(nilCB.From(u)).ToSQL(); err == nil {
		t.Fatal("expected nil expr error in NullColAs")
	}
}
