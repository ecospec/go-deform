package deform_test

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
	"github.com/ecospec/go-deform/internal/ast"
	"github.com/ecospec/go-deform/internal/pgbridge"
)

var pgItems = deform.NewTable(struct {
	deform.Meta `table:"items" schema:"public"`
	ID          deform.Col[int64]      `db:"id,pk,auto"`
	ParentID    deform.NullCol[int64]  `db:"parent_id"`
	Name        deform.Col[string]     `db:"name"`
	Category    deform.Col[string]     `db:"category"`
	Price       deform.Col[int64]      `db:"price"`
	Note        deform.NullCol[string] `db:"note"`
}{})

var pgStaging = deform.NewTable(struct {
	deform.Meta `table:"staging" schema:"public"`
	ID          deform.Col[int64]      `db:"id,pk"`
	Name        deform.Col[string]     `db:"name"`
	Price       deform.Col[int64]      `db:"price"`
	Note        deform.NullCol[string] `db:"note"`
}{})

// customExtNode verifies internal/ast OperandNode, AggregateAware, and SameOrderNode bridges.
type customExtNode struct {
	sql   string
	isAgg bool
}

func (n customExtNode) AppendSQL(w *ast.Writer) error {
	w.WriteString(n.sql)
	return nil
}

func (n customExtNode) AppendOperandSQL(w *ast.Writer) error {
	w.WriteByte('(')
	w.WriteString(n.sql)
	w.WriteByte(')')
	return nil
}

func (n customExtNode) ContainsAggregate(string) bool {
	return n.isAgg
}

func (n customExtNode) SameOrderNode(other ast.Node) bool {
	o, ok := other.(customExtNode)
	return ok && n == o
}

func TestASTInterfacesAndSingleQuotedLiteral(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())

	// OperandNode parenthesization inside arithmetic/comparison
	expr := deform.ExprFromNode[int64](customExtNode{sql: "1 + 2"})
	cond := deform.BoolFromNode(customExtNode{sql: "a = 1 OR b = 2"})
	sqlStr, args, err := pg.SelectCol(expr.Mul(3)).From(pgItems).Where(deform.And(cond, pgItems.ID.Gt(0))).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL failed: %v", err)
	}
	want := `SELECT ((1 + 2) * $1) FROM "public"."items" WHERE ((a = 1 OR b = 2) AND "items"."id" > $2)`
	if sqlStr != want || len(args) != 2 {
		t.Fatalf("got %q (%v), want %q", sqlStr, args, want)
	}

	// AggregateAware detected by ToCountSQL
	aggExpr := deform.ExprFromNode[int64](customExtNode{sql: "MY_AGG(x)", isAgg: true})
	cntSQL, _, err := pg.SelectCol(aggExpr).From(pgItems).ToCountSQL()
	if err != nil {
		t.Fatalf("ToCountSQL failed: %v", err)
	}
	wantCnt := `SELECT COUNT(*) FROM (SELECT COUNT(*) FROM "public"."items") AS "_deform_cnt"`
	if cntSQL != wantCnt {
		t.Fatalf("got count SQL %q, want %q", cntSQL, wantCnt)
	}

	// SameOrderNode triggers compound ORDER BY rewriting in UNION
	ordExpr := deform.ExprFromNode[int64](customExtNode{sql: "custom_fn(x)"})
	u1 := pg.SelectCol(ordExpr.As("cf")).From(pgItems)
	u2 := pg.SelectCol(pgItems.Price.As("cf")).From(pgItems)
	unionSQL, _, err := u1.Union(u2).OrderBy(ordExpr.Desc()).ToSQL()
	if err != nil {
		t.Fatalf("Union ToSQL failed: %v", err)
	}
	if !strings.Contains(unionSQL, `ORDER BY "cf" DESC`) {
		t.Fatalf("expected compound ORDER BY rewrite to \"cf\", got %q", unionSQL)
	}

	// WriteSingleQuotedLiteral
	litSQL, _, err := ast.Compile(postgres.New(), ast.NodeFunc(func(w *ast.Writer) error {
		return ast.WriteSingleQuotedLiteral(w, "O'Reilly")
	}))
	if err != nil || litSQL != `'O''Reilly'` {
		t.Fatalf("WriteSingleQuotedLiteral = %q, err=%v", litSQL, err)
	}
	if _, _, err := ast.Compile(postgres.New(), ast.NodeFunc(func(w *ast.Writer) error {
		return ast.WriteSingleQuotedLiteral(w, "bad\x00str")
	})); err == nil {
		t.Fatal("expected NUL byte rejection in WriteSingleQuotedLiteral")
	}
	if err := ast.WriteSingleQuotedLiteral(nil, "abc"); err == nil {
		t.Fatal("expected nil writer rejection in WriteSingleQuotedLiteral")
	}
}

func TestBridgeHelpers(t *testing.T) {
	pg := deform.NewBuilder(postgres.New()).WithSchema("tenant_a")

	// TableSourceFromNode + BindCol + BindNullCol (SchemaExplicit ignores WithSchema)
	srcNode := ast.NodeFunc(func(w *ast.Writer) error {
		w.WriteString(`(VALUES (1, 'a')) AS "v"("id", "label")`)
		return nil
	})
	vSrc := pgbridge.TableSourceFromNode("v", srcNode).(deform.TableSource)
	vID := deform.BindCol[int64]("v", "id")
	vLabel := deform.BindNullCol[string]("v", "label")

	sqlStr, args, err := pg.Select2(vID, vLabel).From(vSrc).Where(vID.Eq(1)).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL failed: %v", err)
	}
	want := `SELECT "v"."id", "v"."label" FROM (VALUES (1, 'a')) AS "v"("id", "label") WHERE "v"."id" = $1`
	if sqlStr != want || len(args) != 1 || args[0] != int64(1) {
		t.Fatalf("got %q (%v), want %q", sqlStr, args, want)
	}

	if name, ok := deform.ColMetaName(vID); !ok || name != "id" {
		t.Fatalf("ColMetaName = %q, %v", name, ok)
	}
	if _, ok := deform.ColMetaName(deform.BindCol[int64]("", "id")); ok {
		t.Fatal("expected invalid BindCol to have ok=false in ColMetaName")
	}
	if _, _, err := pg.SelectCol(deform.BindCol[int64](" ", "id")).From(vSrc).ToSQL(); err == nil {
		t.Fatal("expected blank tableName error in BindCol")
	}
	if _, _, err := pg.SelectCol(deform.BindNullCol[string]("v", "bad\x00")).From(vSrc).ToSQL(); err == nil {
		t.Fatal("expected NUL colName error in BindNullCol")
	}
	if _, _, err := pg.SelectCol(vID).From(pgbridge.TableSourceFromNode("", srcNode).(deform.TableSource)).ToSQL(); err == nil {
		t.Fatal("expected empty name error in TableSourceFromNode")
	}
	if _, _, err := pg.SelectCol(vID).From(pgbridge.TableSourceFromNode("v", nil).(deform.TableSource)).ToSQL(); err == nil {
		t.Fatal("expected nil node error in TableSourceFromNode")
	}

	// OrderFromNode normalization & validation
	o1 := deform.OrderFromNode(pgbridge.UnwrapNode(pgItems.Price), "DESC", "NULLS LAST")
	o2 := deform.OrderFromNode(pgbridge.UnwrapNode(pgItems.ID), "asc", "nulls first")
	ordSQL, _, err := pg.SelectCol(pgItems.ID).From(pgItems).OrderBy(o1, o2).ToSQL()
	if err != nil {
		t.Fatalf("OrderFromNode ToSQL failed: %v", err)
	}
	if !strings.Contains(ordSQL, `ORDER BY "items"."price" DESC NULLS LAST, "items"."id" ASC NULLS FIRST`) {
		t.Fatalf("unexpected ORDER BY SQL: %q", ordSQL)
	}
	if _, _, err := pg.SelectCol(pgItems.ID).From(pgItems).OrderBy(deform.OrderFromNode(pgItems.ID, "SIDEWAYS", "")).ToSQL(); err == nil {
		t.Fatal("expected invalid direction error in OrderFromNode")
	}
	if _, _, err := pg.SelectCol(pgItems.ID).From(pgItems).OrderBy(deform.OrderFromNode(pgItems.ID, "ASC", "NULLS MIDDLE")).ToSQL(); err == nil {
		t.Fatal("expected invalid nulls error in OrderFromNode")
	}

	// BoolFromNode with nil / NoOpCond / node
	if _, _, err := pg.SelectCol(pgItems.ID).From(pgItems).Where(deform.BoolFromNode(nil)).ToSQL(); err == nil {
		t.Fatal("expected nil BoolFromNode error")
	}
	noOp := deform.BoolFromNode(deform.NoOpCond{})
	sNoOp, _, err := pg.SelectCol(pgItems.ID).From(pgItems).Where(noOp).ToSQL()
	if err != nil || strings.Contains(sNoOp, "WHERE") {
		t.Fatalf("expected NoOpCond BoolFromNode to be omitted, got %q err=%v", sNoOp, err)
	}
	if _, _, err := pg.SelectCol(deform.WindowFuncFromNode[int64](nil).Over(deform.Window())).From(pgItems).ToSQL(); err == nil {
		t.Fatal("expected nil WindowFuncFromNode error")
	}

	// HasAggregateNode and SameOrder bridges
	if !pgbridge.HasAggregateNode(deform.Count(pgItems.ID), "postgresql") {
		t.Fatal("expected HasAggregateNode(Count) to be true")
	}
	if pgbridge.HasAggregateNode(pgItems.ID, "postgresql") {
		t.Fatal("expected HasAggregateNode(Col) to be false")
	}
	if pgbridge.HasAggregateNode(deform.Count(pgItems.ID).Over(deform.Window()), "postgresql") {
		t.Fatal("expected HasAggregateNode(Count.Over) to be false")
	}
	if !pgbridge.SameOrder(pgItems.Price.Add(1), pgItems.Price.Add(1)) {
		t.Fatal("expected SameOrder on identical arith expressions to be true")
	}
	if pgbridge.SameOrder(pgItems.Price.Add(1), pgItems.Price.Add(2)) {
		t.Fatal("expected SameOrder on different arith expressions to be false")
	}
	if !pgbridge.SameOrder(deform.Val("abc"), deform.Val("abc")) || pgbridge.SameOrder(deform.Val("abc"), deform.Val("xyz")) {
		t.Fatal("unexpected SameOrder result on Val")
	}
	if !pgbridge.SameOrder(pgItems.ID, pgItems.ID) || pgbridge.SameOrder(pgItems.ID, pgItems.Price) {
		t.Fatal("unexpected SameOrder result on Col")
	}
}

func TestAggregatesAndWindowExtensions(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())

	// Multi-arg aggregate with Distinct, OrderBy, Filter
	strAgg := deform.NewAggExpr[string]("STRING_AGG",
		pgItems.Name,
		deform.Val(","),
	)
	base := strAgg
	ordered := base.OrderBy(pgItems.Name.Desc())
	filtered := ordered.Filter(pgItems.Price.Gt(0))
	distinct := base.Distinct()

	sql1, args1, err := pg.SelectCol(filtered).From(pgItems).ToSQL()
	if err != nil {
		t.Fatalf("filtered ToSQL failed: %v", err)
	}
	want1 := `SELECT STRING_AGG("items"."name", $1 ORDER BY "items"."name" DESC) FILTER (WHERE "items"."price" > $2) FROM "public"."items"`
	if sql1 != want1 || len(args1) != 2 {
		t.Fatalf("got %q (%v), want %q", sql1, args1, want1)
	}

	// Verify base was not mutated by branching
	sqlBase, _, err := pg.SelectCol(base).From(pgItems).ToSQL()
	if err != nil || sqlBase != `SELECT STRING_AGG("items"."name", $1) FROM "public"."items"` {
		t.Fatalf("base mutated: %q err=%v", sqlBase, err)
	}
	sqlDist, _, err := pg.SelectCol(distinct).From(pgItems).ToSQL()
	if err != nil || sqlDist != `SELECT STRING_AGG(DISTINCT "items"."name", $1) FROM "public"."items"` {
		t.Fatalf("distinct SQL: %q err=%v", sqlDist, err)
	}

	// WithinGroup
	pct := deform.NewAggExpr[float64]("PERCENTILE_CONT", deform.Val(0.5))
	median := pct.WithinGroup(pgItems.Price.Asc())
	sqlMed, argsMed, err := pg.SelectCol(median).From(pgItems).ToSQL()
	if err != nil {
		t.Fatalf("WithinGroup ToSQL failed: %v", err)
	}
	wantMed := `SELECT PERCENTILE_CONT($1) WITHIN GROUP (ORDER BY "items"."price" ASC) FROM "public"."items"`
	if sqlMed != wantMed || len(argsMed) != 1 || argsMed[0] != 0.5 {
		t.Fatalf("got %q (%v), want %q", sqlMed, argsMed, wantMed)
	}
	// WithinGroup ContainsAggregate() == true (Count() wraps in subquery instead of counting base rows)
	cntMed, _, err := pg.SelectCol(median).From(pgItems).ToCountSQL()
	if err != nil || cntMed != `SELECT COUNT(*) FROM (SELECT PERCENTILE_CONT($1) WITHIN GROUP (ORDER BY "items"."price" ASC) FROM "public"."items") AS "_deform_cnt"` {
		t.Fatalf("WithinGroup ToCountSQL = %q err=%v", cntMed, err)
	}
	// WithinGroup validation errors
	if _, _, err := pg.SelectCol(pct.WithinGroup()).From(pgItems).ToSQL(); err == nil {
		t.Fatal("expected error for empty WithinGroup orders")
	}
	if _, _, err := pg.SelectCol(pct.Distinct().WithinGroup(pgItems.Price.Asc())).From(pgItems).ToSQL(); err == nil {
		t.Fatal("expected error for Distinct + WithinGroup")
	}
	if _, _, err := pg.SelectCol(pct.OrderBy(pgItems.ID.Asc()).WithinGroup(pgItems.Price.Asc())).From(pgItems).ToSQL(); err == nil {
		t.Fatal("expected error for OrderBy + WithinGroup")
	}
	if _, _, err := pg.SelectCol(deform.CountAll().Distinct()).From(pgItems).ToSQL(); err == nil {
		t.Fatal("expected error for CountAll().Distinct()")
	}

	// OverNamed returns ContainsAggregate() == false, Window(..., spec), GroupsBetween, Exclude*, Inherit
	winSpec := deform.Window().
		PartitionBy(pgItems.Category).
		OrderBy(pgItems.Price.Asc()).
		GroupsBetween(deform.Preceding(1), deform.Following(1)).
		ExcludeTies()
	winInherit := deform.Window().Inherit("w_base").OrderBy(pgItems.ID.Asc()).
		RowsBetween(deform.UnboundedPreceding, deform.CurrentRow).ExcludeGroup()

	qWin := pg.Select2(
		deform.Sum(pgItems.Price).OverNamed("w_base"),
		deform.RowNumber().OverNamed("w_sub"),
	).From(pgItems).
		Window("w_base", winSpec).
		Window("w_sub", winInherit)

	winSQL, _, err := qWin.ToSQL()
	if err != nil {
		t.Fatalf("Window ToSQL failed: %v", err)
	}
	wantWin := `SELECT SUM("items"."price") OVER "w_base", ROW_NUMBER() OVER "w_sub" FROM "public"."items" WINDOW "w_base" AS (PARTITION BY "items"."category" ORDER BY "items"."price" ASC GROUPS BETWEEN 1 PRECEDING AND 1 FOLLOWING EXCLUDE TIES), "w_sub" AS ("w_base" ORDER BY "items"."id" ASC ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW EXCLUDE GROUP)`
	if winSQL != wantWin {
		t.Fatalf("got:\n  %s\nwant:\n  %s", winSQL, wantWin)
	}

	// OverNamed ContainsAggregate() == false -> Count() does NOT wrap as aggregate
	cntWinSQL, _, err := pg.SelectCol(deform.Sum(pgItems.Price).OverNamed("w")).From(pgItems).Window("w", deform.Window().OrderBy(pgItems.ID.Asc())).ToCountSQL()
	if err != nil || cntWinSQL != `SELECT COUNT(*) FROM "public"."items"` {
		t.Fatalf("expected non-aggregate count SQL, got %q err=%v", cntWinSQL, err)
	}

	// Exclude without frame error
	if _, _, err := pg.SelectCol(deform.RowNumber().Over(deform.Window().OrderBy(pgItems.ID.Asc()).ExcludeCurrentRow())).From(pgItems).ToSQL(); err == nil {
		t.Fatal("expected error for Exclude without frame")
	}
	// ExcludeNoOthers validation
	if s, _, err := pg.SelectCol(deform.RowNumber().Over(deform.Window().RowsBetween(deform.CurrentRow, deform.CurrentRow).ExcludeNoOthers())).From(pgItems).ToSQL(); err != nil || !strings.Contains(s, "EXCLUDE NO OTHERS") {
		t.Fatalf("ExcludeNoOthers failed: %q err=%v", s, err)
	}
	// Inherit blank error
	if _, _, err := pg.SelectCol(deform.RowNumber().Over(deform.Window().Inherit(""))).From(pgItems).ToSQL(); err == nil {
		t.Fatal("expected error for empty WindowSpec.Inherit")
	}
	// OverNamed blank error
	if _, _, err := pg.SelectCol(deform.RowNumber().OverNamed(" ")).From(pgItems).ToSQL(); err == nil {
		t.Fatal("expected error for blank OverNamed")
	}
	// Duplicate window name error
	if _, _, err := pg.SelectCol(pgItems.ID).From(pgItems).Window("w", deform.Window()).Window("w", deform.Window()).ToSQL(); err == nil {
		t.Fatal("expected error for duplicate Window name")
	}
	// NewAggExpr validation errors
	if _, _, err := pg.SelectCol(deform.NewAggExpr[int64]("", pgItems.ID)).From(pgItems).ToSQL(); err == nil {
		t.Fatal("expected error for empty aggregate name")
	}
	if _, _, err := pg.SelectCol(deform.NewAggExpr[int64]("SUM")).From(pgItems).ToSQL(); err == nil {
		t.Fatal("expected error for zero-arg NewAggExpr")
	}
	if _, _, err := pg.SelectCol(deform.NewAggExpr[int64]("SUM", nil)).From(pgItems).ToSQL(); err == nil {
		t.Fatal("expected error for nil arg in NewAggExpr")
	}

	// Concurrent branching race test
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			e := base.OrderBy(pgItems.ID.Asc())
			if i%2 == 0 {
				e = e.Distinct()
			} else {
				e = e.Filter(pgItems.ID.Gt(int64(i)))
			}
			if _, _, err := pg.SelectCol(e).From(pgItems).ToSQL(); err != nil {
				t.Errorf("concurrent ToSQL failed: %v", err)
			}
		}(i)
	}
	wg.Wait()
}

func TestOnlyAndTableSample(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())
	my := deform.NewBuilder(mysql.New())
	sq := deform.NewBuilder(sqlite.New())

	// ONLY in SELECT / UPDATE / DELETE / MERGE
	aliased := deform.Alias(pgItems, "it")
	selOnly, _, err := pg.SelectCol(aliased.ID).From(deform.Only(aliased)).ToSQL()
	if err != nil || selOnly != `SELECT "it"."id" FROM ONLY "public"."items" AS "it"` {
		t.Fatalf("SELECT ONLY = %q err=%v", selOnly, err)
	}
	updOnly, updArgs, err := pg.Update(deform.Only(pgItems)).Set(pgItems.Price, 99).Where(pgItems.ID.Eq(1)).ToSQL()
	if err != nil || updOnly != `UPDATE ONLY "public"."items" SET "price" = $1 WHERE "items"."id" = $2` || len(updArgs) != 2 {
		t.Fatalf("UPDATE ONLY = %q (%v) err=%v", updOnly, updArgs, err)
	}
	delOnly, _, err := pg.Delete(deform.Only(pgItems)).Where(pgItems.ID.Eq(1)).ToSQL()
	if err != nil || delOnly != `DELETE FROM ONLY "public"."items" WHERE "items"."id" = $1` {
		t.Fatalf("DELETE ONLY = %q err=%v", delOnly, err)
	}

	// Non-PG dialect errors
	for _, b := range []*deform.Client{my, sq} {
		if _, _, err := b.SelectCol(pgItems.ID).From(deform.Only(pgItems)).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
			t.Fatalf("expected ErrUnsupportedByDialect for Only, got %v", err)
		}
		if _, _, err := b.SelectCol(pgItems.ID).From(deform.TableSample(pgItems, deform.SampleSystem, 10)).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
			t.Fatalf("expected ErrUnsupportedByDialect for TableSample, got %v", err)
		}
	}

	// TableSample with alias & REPEATABLE
	tsSQL, tsArgs, err := pg.SelectCol(aliased.ID).From(deform.TableSample(aliased, deform.SampleBernoulli, 12.5, 42)).ToSQL()
	if err != nil {
		t.Fatalf("TableSample ToSQL failed: %v", err)
	}
	wantTS := `SELECT "it"."id" FROM "public"."items" AS "it" TABLESAMPLE BERNOULLI ($1) REPEATABLE ($2)`
	if tsSQL != wantTS || len(tsArgs) != 2 || tsArgs[0] != 12.5 || tsArgs[1] != float64(42) {
		t.Fatalf("got %q (%v), want %q", tsSQL, tsArgs, wantTS)
	}

	// TableSample validation errors
	sub := deform.NewSub("s")
	sID := sub.Col(pgItems.ID)
	subQ := sub.From(pgItems)
	badSources := []deform.TableSource{nil, subQ, pgbridge.TableSourceFromNode("x", pgItems.ID).(deform.TableSource), deform.TableSample(pgItems, deform.SampleSystem, 10)}
	for _, src := range badSources {
		if _, _, err := pg.SelectCol(sID).From(deform.Only(src)).ToSQL(); err == nil {
			t.Fatalf("expected Only to reject %T", src)
		}
		if _, _, err := pg.SelectCol(sID).From(deform.TableSample(src, deform.SampleSystem, 10)).ToSQL(); err == nil {
			t.Fatalf("expected TableSample to reject %T", src)
		}
	}
	if _, _, err := pg.SelectCol(pgItems.ID).From(deform.TableSample(pgItems, "INVALID", 10)).ToSQL(); err == nil {
		t.Fatal("expected invalid sample method error")
	}
	for _, pct := range []float64{-1, 101, math.NaN()} {
		if _, _, err := pg.SelectCol(pgItems.ID).From(deform.TableSample(pgItems, deform.SampleSystem, pct)).ToSQL(); err == nil {
			t.Fatalf("expected invalid percent %v error", pct)
		}
	}
	if _, _, err := pg.SelectCol(pgItems.ID).From(deform.TableSample(pgItems, deform.SampleSystem, 10, math.NaN())).ToSQL(); err == nil {
		t.Fatal("expected NaN repeatable error")
	}
	if _, _, err := pg.SelectCol(pgItems.ID).From(deform.TableSample(pgItems, deform.SampleSystem, 10, 1, 2)).ToSQL(); err == nil {
		t.Fatal("expected multiple repeatable seeds error")
	}

	// TableSample rejected as direct DML write target
	sampleTarget := deform.TableSample(pgItems, deform.SampleSystem, 10)
	if _, _, err := pg.Insert(sampleTarget).Set(pgItems.Name, "x").ToSQL(); err == nil {
		t.Fatal("expected Insert(TableSample) error")
	}
	if _, _, err := pg.Update(sampleTarget).Set(pgItems.Name, "x").Where(pgItems.ID.Eq(1)).ToSQL(); err == nil {
		t.Fatal("expected Update(TableSample) error")
	}
	if _, _, err := pg.Delete(sampleTarget).Where(pgItems.ID.Eq(1)).ToSQL(); err == nil {
		t.Fatal("expected Delete(TableSample) error")
	}
	if _, _, err := pg.Merge(sampleTarget).Using(pgStaging, pgItems.ID.EqCol(pgStaging.ID)).WhenMatched().Delete().ToSQL(); err == nil {
		t.Fatal("expected Merge(TableSample) error")
	}
	// TableSample IS valid in USING / FROM
	if s, _, err := pg.Delete(pgItems).Using(deform.TableSample(pgStaging, deform.SampleSystem, 50)).Where(pgItems.ID.EqCol(pgStaging.ID)).ToSQL(); err != nil || !strings.Contains(s, "TABLESAMPLE SYSTEM") {
		t.Fatalf("Delete.Using(TableSample) failed: %q err=%v", s, err)
	}
}

func TestCTEExtensionsAndWritableCTE(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())
	my := deform.NewBuilder(mysql.New())
	sq := deform.NewBuilder(sqlite.New())

	// Materialized / NotMaterialized SubQuery CTE
	c := deform.NewCTE("c")
	cID := c.Col(pgItems.ID)
	cteMat := c.From(pgItems).Materialized()
	cteNotMat := c.From(pgItems).NotMaterialized()

	sqlMat, _, err := pg.With(cteMat).SelectCol(cID).From(cteMat).ToSQL()
	if err != nil || !strings.Contains(sqlMat, `WITH "c" AS MATERIALIZED (SELECT`) {
		t.Fatalf("Materialized SQL = %q err=%v", sqlMat, err)
	}
	sqlNotMat, _, err := pg.With(cteNotMat).SelectCol(cID).From(cteNotMat).ToSQL()
	if err != nil || !strings.Contains(sqlNotMat, `WITH "c" AS NOT MATERIALIZED (SELECT`) {
		t.Fatalf("NotMaterialized SQL = %q err=%v", sqlNotMat, err)
	}
	for _, b := range []*deform.Client{my, sq} {
		if _, _, err := b.With(cteMat).SelectCol(cID).From(cteMat).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
			t.Fatalf("expected ErrUnsupportedByDialect for Materialized CTE, got %v", err)
		}
	}

	// Recursive CTE: Materialized, SearchBreadthFirst/DepthFirst, Cycle
	rec := deform.NewRecursiveCTE("tree")
	rID := rec.AnchorCol(pgItems.ID)
	rParent := rec.AnchorCol(pgItems.ParentID)
	recBase := rec.AnchorFrom(pgItems).Where(pgItems.ParentID.IsNull()).
		UnionAll(func(s *deform.RecursiveStep) *deform.SubQuery {
			s.Next(rID, pgItems.ID)
			s.Next(rParent, pgItems.ParentID)
			return s.From(pgItems).Join(rec, pgItems.ParentID.EqCol(rID))
		})

	recFull := recBase.Materialized().
		SearchDepthFirst(rID).Set("ordercol").
		Cycle(rID).Set("is_cycle", "Y'es", "No").Using("pathcol")

	recSQL, recArgs, err := pg.With(recFull).SelectCol(rID).From(recFull).ToSQL()
	if err != nil {
		t.Fatalf("Recursive SEARCH/CYCLE ToSQL failed: %v", err)
	}
	if len(recArgs) != 0 {
		t.Fatalf("CYCLE literals must NOT bind as $N params, got args=%v", recArgs)
	}
	if !strings.Contains(recSQL, `AS MATERIALIZED (`) ||
		!strings.Contains(recSQL, `SEARCH DEPTH FIRST BY "id" SET "ordercol"`) ||
		!strings.Contains(recSQL, `CYCLE "id" SET "is_cycle" TO 'Y''es' DEFAULT 'No' USING "pathcol"`) {
		t.Fatalf("unexpected recursive CTE SQL: %q", recSQL)
	}

	recBreadth := recBase.NotMaterialized().
		SearchBreadthFirst(rID).Set("seq").
		Cycle(rID).Set("cycled", true, false).Using("p")
	bSQL, bArgs, err := pg.With(recBreadth).SelectCol(rID).From(recBreadth).ToSQL()
	if err != nil || len(bArgs) != 0 ||
		!strings.Contains(bSQL, `SEARCH BREADTH FIRST BY "id" SET "seq"`) ||
		!strings.Contains(bSQL, `CYCLE "id" SET "cycled" TO TRUE DEFAULT FALSE USING "p"`) {
		t.Fatalf("unexpected breadth recursive SQL: %q args=%v err=%v", bSQL, bArgs, err)
	}

	recIntCycle := recBase.Cycle(rID).Set("cycled", 1, 0).Using("p")
	iSQL, iArgs, err := pg.With(recIntCycle).SelectCol(rID).From(recIntCycle).ToSQL()
	if err != nil || len(iArgs) != 0 || !strings.Contains(iSQL, `TO 1 DEFAULT 0`) {
		t.Fatalf("unexpected int cycle SQL: %q args=%v err=%v", iSQL, iArgs, err)
	}

	// Recursive CTE validation errors
	if _, _, err := my.With(recFull).SelectCol(rID).From(recFull).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect on MySQL for SEARCH/CYCLE, got %v", err)
	}
	if _, _, err := sq.With(recFull).SelectCol(rID).From(recFull).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect on SQLite for SEARCH/CYCLE, got %v", err)
	}
	if _, _, err := pg.With(recBase.Cycle(rID).Set("c", 1.5, 0.0).Using("p")).SelectCol(rID).From(recBase).ToSQL(); err == nil {
		t.Fatal("expected unsupported float literal error in CYCLE")
	}
	if _, _, err := pg.With(recBase.Cycle(rID).Set("c", "a\x00b", "n").Using("p")).SelectCol(rID).From(recBase).ToSQL(); err == nil {
		t.Fatal("expected NUL string error in CYCLE")
	}
	if _, _, err := pg.With(recBase.Cycle(rID).Set("same", 1, 0).Using("same")).SelectCol(rID).From(recBase).ToSQL(); err == nil {
		t.Fatal("expected markCol == pathCol error in CYCLE")
	}
	if _, _, err := pg.With(recBase.SearchBreadthFirst(pgItems.ID).Set("seq")).SelectCol(rID).From(recBase).ToSQL(); err == nil {
		t.Fatal("expected foreign column error in SEARCH")
	}

	// NewReturningCTE (writable CTE)
	insRet := pg.Insert(pgItems).Set(pgItems.Name, "widget").Set(pgItems.Price, 100).Returning(func(r *deform.Row) struct {
		ID    int64
		Total int64
	} {
		return struct {
			ID    int64
			Total int64
		}{
			ID:    r.Get(pgItems.ID),
			Total: r.Get(pgItems.Price.Mul(2).As("doubled")),
		}
	})
	wCTE := deform.NewReturningCTE("ins", insRet)
	wID := wCTE.Col[int64](pgItems.ID)
	wNote := wCTE.NullColAs[string]("doubled")
	wSQL, wArgs, err := pg.With(wCTE).Select2(wID, wNote).From(wCTE).ToSQL()
	if err != nil {
		t.Fatalf("NewReturningCTE ToSQL failed: %v", err)
	}
	wantW := `WITH "ins" AS (INSERT INTO "public"."items" ("name", "price") VALUES ($1, $2) RETURNING "items"."id", ("items"."price" * $3) AS "doubled") SELECT "ins"."id", "ins"."doubled" FROM "ins"`
	if wSQL != wantW || len(wArgs) != 3 {
		t.Fatalf("got:\n  %s (%v)\nwant:\n  %s", wSQL, wArgs, wantW)
	}
	if _, _, err := sq.With(wCTE).SelectCol(wID).From(wCTE).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect on SQLite for writable CTE, got %v", err)
	}
	// Missing column/alias rejected
	if _, _, err := pg.With(wCTE).SelectCol(wCTE.Col[int64](pgItems.Price)).From(wCTE).ToSQL(); err == nil {
		t.Fatal("expected error for unprojected column in ReturningCTE.Col")
	}
	if _, _, err := pg.With(wCTE).SelectCol(wCTE.ColAs[int64]("missing")).From(wCTE).ToSQL(); err == nil {
		t.Fatal("expected error for unprojected alias in ReturningCTE.ColAs")
	}
	// Multi-chunk batch rejected
	batchRet := pg.InsertBatch(pgItems, []int{1, 2}, func(v int, w *deform.RowWriter) {
		w.Set(pgItems.Name, "a")
	}).BatchSize(1).ReturningCol(pgItems.ID)
	badCTE := deform.NewReturningCTE("bad_batch", batchRet)
	if _, _, err := pg.With(badCTE).SelectCol(badCTE.Col[int64](pgItems.ID)).From(badCTE).ToSQL(); err == nil {
		t.Fatal("expected multi-chunk BatchInsertQuery rejection in NewReturningCTE")
	}
}

func TestOrderUsingNullsAndSelectClauses(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())
	my := deform.NewBuilder(mysql.New())
	sq := deform.NewBuilder(sqlite.New())

	// OrderExpr.Using, NullsFirst, NullsLast
	oSQL, _, err := pg.SelectCol(pgItems.ID).From(pgItems).
		OrderBy(pgItems.Name.Asc().Using("<").NullsLast(), pgItems.Price.Desc().NullsFirst()).ToSQL()
	if err != nil {
		t.Fatalf("OrderBy Using failed: %v", err)
	}
	if !strings.Contains(oSQL, `ORDER BY "items"."name" USING < NULLS LAST, "items"."price" DESC NULLS FIRST`) {
		t.Fatalf("unexpected ORDER BY SQL: %q", oSQL)
	}
	if _, _, err := sq.SelectCol(pgItems.ID).From(pgItems).OrderBy(pgItems.Name.Asc().Using("<")).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect for OrderExpr.Using on SQLite, got %v", err)
	}
	for _, badOp := range []string{"", " ", "<; DROP TABLE x", "< -- comment", "< /* c */", "'<'", "<\x00"} {
		if _, _, err := pg.SelectCol(pgItems.ID).From(pgItems).OrderBy(pgItems.Name.Asc().Using(badOp)).ToSQL(); err == nil {
			t.Fatalf("expected invalid OrderExpr.Using operator %q to error", badOp)
		}
	}

	// FromLateral + Count() retains LATERAL
	lat := deform.NewLateral("lat")
	latID := lat.Col(pgStaging.ID)
	latSub := lat.From(pgStaging).Where(pgStaging.ID.EqCol(pgItems.ID))
	qLat := pg.SelectCol(latID).FromLateral(latSub)
	latSQL, _, err := qLat.ToSQL()
	if err != nil || !strings.Contains(latSQL, `FROM LATERAL (`) {
		t.Fatalf("FromLateral SQL = %q err=%v", latSQL, err)
	}
	latCnt, _, err := qLat.ToCountSQL()
	if err != nil || !strings.Contains(latCnt, `FROM LATERAL (`) {
		t.Fatalf("FromLateral Count SQL = %q err=%v", latCnt, err)
	}
	if _, _, err := sq.SelectCol(latID).FromLateral(latSub).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect for FromLateral on SQLite, got %v", err)
	}

	// CrossJoinLateral, Natural*Join, *JoinUsing
	cjSQL, _, err := pg.SelectCol(pgItems.ID).From(pgItems).CrossJoinLateral(latSub).ToSQL()
	if err != nil || !strings.Contains(cjSQL, `CROSS JOIN LATERAL (`) || strings.Contains(cjSQL, " ON ") {
		t.Fatalf("CrossJoinLateral SQL = %q err=%v", cjSQL, err)
	}
	if _, _, err := sq.SelectCol(pgItems.ID).From(pgItems).CrossJoinLateral(latSub).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect for CrossJoinLateral on SQLite, got %v", err)
	}

	natSQL, _, err := pg.SelectCol(pgItems.ID).From(pgItems).NaturalLeftJoin(pgStaging).ToSQL()
	if err != nil || !strings.Contains(natSQL, `NATURAL LEFT JOIN "public"."staging"`) || strings.Contains(natSQL, " ON ") {
		t.Fatalf("NaturalLeftJoin SQL = %q err=%v", natSQL, err)
	}
	if _, _, err := my.SelectCol(pgItems.ID).From(pgItems).NaturalFullJoin(pgStaging).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect for NaturalFullJoin on MySQL, got %v", err)
	}

	usingSQL, _, err := pg.SelectCol(pgItems.ID).From(pgItems).LeftJoinUsing(pgStaging, "id", "name").ToSQL()
	if err != nil || !strings.Contains(usingSQL, `LEFT JOIN "public"."staging" USING ("id", "name")`) {
		t.Fatalf("LeftJoinUsing SQL = %q err=%v", usingSQL, err)
	}
	if _, _, err := my.SelectCol(pgItems.ID).From(pgItems).FullJoinUsing(pgStaging, "id").ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect for FullJoinUsing on MySQL, got %v", err)
	}
	if _, _, err := pg.SelectCol(pgItems.ID).From(pgItems).JoinUsing(pgStaging).ToSQL(); err == nil {
		t.Fatal("expected error for empty JoinUsing cols")
	}

	// FetchFirst / FetchFirstWithTies + Limit mutual exclusion + One(ctx)
	fSQL, _, err := pg.SelectCol(pgItems.ID).From(pgItems).Limit(99).FetchFirstWithTies(5).OrderBy(pgItems.Price.Desc()).ToSQL()
	if err != nil || !strings.HasSuffix(fSQL, `ORDER BY "items"."price" DESC FETCH FIRST 5 ROWS WITH TIES`) || strings.Contains(fSQL, "LIMIT") {
		t.Fatalf("FetchFirstWithTies SQL = %q err=%v", fSQL, err)
	}
	// Limit after FetchFirst clears FetchFirst
	lSQL, _, err := pg.SelectCol(pgItems.ID).From(pgItems).FetchFirst(5).Limit(2).ToSQL()
	if err != nil || strings.Contains(lSQL, "FETCH") || !strings.HasSuffix(lSQL, "LIMIT 2") {
		t.Fatalf("Limit after FetchFirst SQL = %q err=%v", lSQL, err)
	}
	// FetchFirstWithTies requires OrderBy
	if _, _, err := pg.SelectCol(pgItems.ID).From(pgItems).FetchFirstWithTies(5).ToSQL(); err == nil {
		t.Fatal("expected error for FetchFirstWithTies without OrderBy")
	}
	if _, _, err := pg.SelectCol(pgItems.ID).From(pgItems).FetchFirst(-1).ToSQL(); err == nil {
		t.Fatal("expected error for negative FetchFirst")
	}
	for _, b := range []*deform.Client{my, sq} {
		if _, _, err := b.SelectCol(pgItems.ID).From(pgItems).FetchFirst(5).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
			t.Fatalf("expected ErrUnsupportedByDialect for FetchFirst, got %v", err)
		}
	}
	// One(ctx) respects FetchFirst without overwriting with Limit(1)
	var seenSQL string
	recClient := deform.NewClient(&captureExec{onQuery: func(q string) { seenSQL = q }}, postgres.New())
	_, _ = recClient.SelectCol(pgItems.ID).From(pgItems).FetchFirst(3).One(context.Background())
	if !strings.Contains(seenSQL, "FETCH FIRST 3 ROWS ONLY") || strings.Contains(seenSQL, "LIMIT") {
		t.Fatalf("One(ctx) overwrote FetchFirst: %q", seenSQL)
	}

	// Row Locking (FOR NO KEY UPDATE / FOR KEY SHARE / ForLock + Of)
	aliased := deform.Alias(pgItems, "it")
	lockSQL, _, err := pg.SelectCol(aliased.ID).From(aliased).Join(pgStaging, aliased.ID.EqCol(pgStaging.ID)).
		ForLock(deform.LockNoKeyUpdate, deform.Of(aliased, pgStaging), deform.SkipLocked()).ToSQL()
	if err != nil {
		t.Fatalf("ForLock SQL failed: %v", err)
	}
	wantLock := `FOR NO KEY UPDATE OF "it", "staging" SKIP LOCKED`
	if !strings.HasSuffix(lockSQL, wantLock) {
		t.Fatalf("got %q, want suffix %q", lockSQL, wantLock)
	}
	if s, _, err := pg.SelectCol(pgItems.ID).From(pgItems).ForKeyShareNoWait().ToSQL(); err != nil || !strings.HasSuffix(s, "FOR KEY SHARE NOWAIT") {
		t.Fatalf("ForKeyShareNoWait = %q err=%v", s, err)
	}
	if _, _, err := my.SelectCol(pgItems.ID).From(pgItems).ForNoKeyUpdate().ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect for ForNoKeyUpdate on MySQL, got %v", err)
	}
	if _, _, err := my.SelectCol(pgItems.ID).From(pgItems).ForKeyShare().ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect for ForKeyShare on MySQL, got %v", err)
	}
	if _, _, err := sq.SelectCol(pgItems.ID).From(pgItems).ForShare().ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect for ForShare on SQLite, got %v", err)
	}
	if _, _, err := pg.SelectCol(pgItems.ID).From(pgItems).ForLock(deform.LockUpdate, deform.NoWait(), deform.SkipLocked()).ToSQL(); err == nil {
		t.Fatal("expected error combining NoWait and SkipLocked")
	}
	if _, _, err := pg.SelectCol(pgItems.ID).From(pgItems).ForLock(deform.LockUpdate, deform.Of()).ToSQL(); err == nil {
		t.Fatal("expected error for empty Of()")
	}

	// Set operations: IntersectAll, ExceptAll, *Distinct + associativity wrapping
	qA := pg.Select2(pgItems.ID, pgItems.Name).From(pgItems)
	qB := pg.Select2(pgStaging.ID, pgStaging.Name).From(pgStaging)
	qC := pg.Select2(pgItems.ID, pgItems.Name).From(pgItems).FetchFirst(2)
	setSQL, _, err := qA.UnionDistinct(qB.SelectQuery).IntersectAll(qC.SelectQuery).ToSQL()
	if err != nil {
		t.Fatalf("Tuple2Query set op failed: %v", err)
	}
	if !strings.HasPrefix(setSQL, `SELECT * FROM (SELECT `) ||
		!strings.Contains(setSQL, ` UNION DISTINCT `) ||
		!strings.Contains(setSQL, ` INTERSECT ALL SELECT * FROM (SELECT `) ||
		!strings.Contains(setSQL, ` FETCH FIRST 2 ROWS ONLY`) {
		t.Fatalf("unexpected compound set op SQL: %q", setSQL)
	}
	if _, _, err := sq.SelectCol(pgItems.ID).From(pgItems).IntersectAll(sq.SelectCol(pgStaging.ID).From(pgStaging)).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect for IntersectAll on SQLite, got %v", err)
	}
	if _, _, err := sq.SelectCol(pgItems.ID).From(pgItems).ExceptDistinct(sq.SelectCol(pgStaging.ID).From(pgStaging)).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect for ExceptDistinct on SQLite, got %v", err)
	}
}

func TestInsertDefaultValuesOverridingAndReturningWith(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())
	my := deform.NewBuilder(mysql.New())
	sq := deform.NewBuilder(sqlite.New())

	// DefaultValues on PG and SQLite, unsupported on MySQL
	pgDef, _, err := pg.Insert(pgItems).DefaultValues().ToSQL()
	if err != nil || pgDef != `INSERT INTO "public"."items" DEFAULT VALUES` {
		t.Fatalf("PG DefaultValues = %q err=%v", pgDef, err)
	}
	sqDef, _, err := sq.Insert(pgItems).DefaultValues().ToSQL()
	if err != nil || sqDef != `INSERT INTO "items" DEFAULT VALUES` {
		t.Fatalf("SQLite DefaultValues = %q err=%v", sqDef, err)
	}
	if _, _, err := my.Insert(pgItems).DefaultValues().ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect for MySQL DefaultValues, got %v", err)
	}
	// Empty Insert without DefaultValues still returns ErrEmptyValues
	if _, _, err := pg.Insert(pgItems).ToSQL(); !errors.Is(err, deform.ErrEmptyValues) {
		t.Fatalf("expected ErrEmptyValues, got %v", err)
	}
	// Combining DefaultValues with Set errors in both orders; nil SetOpt allowed
	if _, _, err := pg.Insert(pgItems).DefaultValues().Set(pgItems.Name, "x").ToSQL(); err == nil {
		t.Fatal("expected error combining DefaultValues + Set")
	}
	if _, _, err := pg.Insert(pgItems).Set(pgItems.Name, "x").DefaultValues().ToSQL(); err == nil {
		t.Fatal("expected error combining Set + DefaultValues")
	}
	if s, _, err := pg.Insert(pgItems).SetOpt(pgItems.Name, nil).DefaultValues().ToSQL(); err != nil || s != `INSERT INTO "public"."items" DEFAULT VALUES` {
		t.Fatalf("nil SetOpt + DefaultValues = %q err=%v", s, err)
	}

	// OverridingSystemValue / OverridingUserValue
	ovSQL, _, err := pg.Insert(pgItems).OverridingSystemValue().Set(pgItems.ID, 10).Set(pgItems.Name, "a").ToSQL()
	if err != nil || ovSQL != `INSERT INTO "public"."items" ("id", "name") OVERRIDING SYSTEM VALUE VALUES ($1, $2)` {
		t.Fatalf("OverridingSystemValue = %q err=%v", ovSQL, err)
	}
	ovFrom, _, err := pg.InsertFrom(pgItems).Cols(pgItems.ID, pgItems.Name).OverridingUserValue().
		Query(pg.Select2(pgStaging.ID, pgStaging.Name).From(pgStaging)).ToSQL()
	if err != nil || !strings.Contains(ovFrom, `("id", "name") OVERRIDING USER VALUE SELECT`) {
		t.Fatalf("InsertFrom OverridingUserValue = %q err=%v", ovFrom, err)
	}
	ovBatch, _, err := pg.InsertBatch(pgItems, []int64{1}, func(v int64, w *deform.RowWriter) {
		w.Set(pgItems.ID, v)
	}).OverridingSystemValue().ToSQL()
	if err != nil || !strings.Contains(ovBatch, `("id") OVERRIDING SYSTEM VALUE VALUES`) {
		t.Fatalf("Batch OverridingSystemValue = %q err=%v", ovBatch, err)
	}
	if _, _, err := sq.Insert(pgItems).OverridingSystemValue().Set(pgItems.Name, "a").ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect for SQLite OverridingSystemValue, got %v", err)
	}

	// ReturningWith (PG18)
	oldCol := deform.BindCol[int64]("o", "price")
	newCol := deform.BindCol[int64]("n", "price")
	rwSQL, _, err := pg.Update(pgItems).Set(pgItems.Price, 50).Where(pgItems.ID.Eq(1)).
		ReturningWith(func(r *deform.Row) [2]int64 {
			return [2]int64{r.Get(oldCol), r.Get(newCol)}
		}, "o", "n").ToSQL()
	if err != nil {
		t.Fatalf("ReturningWith ToSQL failed: %v", err)
	}
	wantRW := `UPDATE "public"."items" SET "price" = $1 WHERE "items"."id" = $2 RETURNING WITH (OLD AS "o", NEW AS "n") "o"."price", "n"."price"`
	if rwSQL != wantRW {
		t.Fatalf("got:\n  %s\nwant:\n  %s", rwSQL, wantRW)
	}
	// Empty both aliases omits WITH (...)
	rwEmpty, _, err := pg.Delete(pgItems).Where(pgItems.ID.Eq(1)).
		ReturningWith(func(r *deform.Row) int64 { return r.Get(pgItems.ID) }, "", "").ToSQL()
	if err != nil || strings.Contains(rwEmpty, "WITH (") || !strings.HasSuffix(rwEmpty, `RETURNING "items"."id"`) {
		t.Fatalf("ReturningWith empty aliases = %q err=%v", rwEmpty, err)
	}
	// Validation and dialect checks
	if _, _, err := pg.Update(pgItems).Set(pgItems.Price, 1).Where(pgItems.ID.Eq(1)).
		ReturningWith(func(r *deform.Row) int64 { return r.Get(pgItems.ID) }, "same", "same").ToSQL(); err == nil {
		t.Fatal("expected error for identical non-empty ReturningWith aliases")
	}
	if _, _, err := pg.Update(pgItems).Set(pgItems.Price, 1).Where(pgItems.ID.Eq(1)).
		ReturningWith(func(r *deform.Row) int64 { return r.Get(pgItems.ID) }, " ", "n").ToSQL(); err == nil {
		t.Fatal("expected error for blank ReturningWith alias")
	}
	if _, _, err := sq.Update(pgItems).Set(pgItems.Price, 1).Where(pgItems.ID.Eq(1)).
		ReturningWith(func(r *deform.Row) int64 { return r.Get(pgItems.ID) }, "o", "n").ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect for SQLite ReturningWith, got %v", err)
	}
	if _, _, err := my.Insert(pgItems).Set(pgItems.Name, "x").
		ReturningWith(func(r *deform.Row) int64 { return r.Get(pgItems.ID) }, "o", "n").ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect for MySQL ReturningWith, got %v", err)
	}
}

func TestMergeBuilderAndHooks(t *testing.T) {
	var seenOps []deform.OperationKind
	hook := testHookFunc(func(ctx context.Context, info *deform.HookInfo) (context.Context, func(deform.HookResult)) {
		seenOps = append(seenOps, info.Operation)
		return ctx, nil
	})
	pg := deform.NewClient(&captureExec{rowsAffected: 3}, postgres.New(), deform.WithHooks(hook))
	my := deform.NewBuilder(mysql.New())
	sq := deform.NewBuilder(sqlite.New())

	mBase := pg.Merge(pgItems).Using(pgStaging, pgItems.ID.EqCol(pgStaging.ID))
	mFull := mBase.
		WhenMatchedAnd(pgStaging.Price.Gt(0)).Update().
		SetExpr(pgItems.Price, pgStaging.Price).
		Set(pgItems.Name, "updated").
		Done().
		WhenMatched().Delete().
		WhenNotMatchedAnd(pgStaging.Price.Gt(0)).Insert().
		SetExpr(pgItems.Name, pgStaging.Name).
		SetExpr(pgItems.Price, pgStaging.Price).
		SetNull(pgItems.Note).
		Done().
		WhenNotMatched().InsertDefaultValues().
		WhenNotMatchedBySourceAnd(pgItems.Price.Eq(0)).Delete().
		WhenNotMatchedBySource().DoNothing()

	sqlStr, args, err := mFull.ToSQL()
	if err != nil {
		t.Fatalf("Merge ToSQL failed: %v", err)
	}
	want := `MERGE INTO "public"."items" USING "public"."staging" ON "items"."id" = "staging"."id"` +
		` WHEN MATCHED AND "staging"."price" > $1 THEN UPDATE SET "price" = "staging"."price", "name" = $2` +
		` WHEN MATCHED THEN DELETE` +
		` WHEN NOT MATCHED AND "staging"."price" > $3 THEN INSERT ("name", "price", "note") VALUES ("staging"."name", "staging"."price", NULL)` +
		` WHEN NOT MATCHED THEN INSERT DEFAULT VALUES` +
		` WHEN NOT MATCHED BY SOURCE AND "items"."price" = $4 THEN DELETE` +
		` WHEN NOT MATCHED BY SOURCE THEN DO NOTHING`
	if sqlStr != want || len(args) != 4 {
		t.Fatalf("got:\n  %s (%v)\nwant:\n  %s", sqlStr, args, want)
	}

	// Exec emits OpMerge
	res, err := mFull.Exec(context.Background())
	if err != nil {
		t.Fatalf("Merge Exec failed: %v", err)
	}
	if n, _ := res.RowsAffected(); n != 3 {
		t.Fatalf("RowsAffected = %d, want 3", n)
	}
	if len(seenOps) != 1 || seenOps[0] != deform.OpMerge {
		t.Fatalf("hook ops = %v, want [MERGE]", seenOps)
	}

	// Returning / ReturningCol / ReturningWith on Merge
	retSQL, _, err := mFull.ReturningWith(func(r *deform.Row) string {
		return r.Get(pgItems.Name)
	}, "old_row", "new_row").ToSQL()
	if err != nil || !strings.Contains(retSQL, ` RETURNING WITH (OLD AS "old_row", NEW AS "new_row") "items"."name"`) {
		t.Fatalf("Merge ReturningWith = %q err=%v", retSQL, err)
	}

	// CompileExec & CompileReturning compatibility
	compiledExec, err := deform.CompileExec(func(p *deform.Params[int64]) deform.ExecQuery {
		return pg.Merge(pgItems).Using(pgStaging, pgItems.ID.EqCol(pgStaging.ID)).
			WhenMatched().Update().SetExpr(pgItems.Price, p.Value()).Done()
	})
	if err != nil {
		t.Fatalf("CompileExec(Merge) failed: %v", err)
	}
	_, cArgs := compiledExec.Bind(777)
	if len(cArgs) != 1 || cArgs[0] != int64(777) {
		t.Fatalf("compiled Merge args = %v", cArgs)
	}

	// Immutability check on branched MergeQuery
	mBranch := mBase.WhenMatched().DoNothing()
	if s, _, err := mBranch.ToSQL(); err != nil || strings.Contains(s, "DELETE") {
		t.Fatalf("Merge branch mutated: %q err=%v", s, err)
	}

	// Dialect and validation errors
	for _, b := range []*deform.Client{my, sq} {
		mOther := b.Merge(pgItems).Using(pgStaging, pgItems.ID.EqCol(pgStaging.ID)).WhenMatched().Delete()
		if _, _, err := mOther.ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
			t.Fatalf("expected ErrUnsupportedByDialect for Merge, got %v", err)
		}
	}
	if _, _, err := pg.Merge(pgItems).WhenMatched().Delete().ToSQL(); err == nil {
		t.Fatal("expected error for Merge without Using")
	}
	if _, _, err := pg.Merge(pgItems).Using(pgStaging, nil).WhenMatched().Delete().ToSQL(); err == nil {
		t.Fatal("expected error for Merge without ON condition")
	}
	if _, _, err := pg.Merge(pgItems).Using(pgStaging, pgItems.ID.EqCol(pgStaging.ID)).ToSQL(); err == nil {
		t.Fatal("expected error for Merge without WHEN clauses")
	}
	if _, _, err := mBase.WhenMatched().Update().Done().ToSQL(); !errors.Is(err, deform.ErrEmptyUpdateSet) {
		t.Fatalf("expected ErrEmptyUpdateSet, got %v", err)
	}
	if _, _, err := mBase.WhenNotMatched().Insert().Done().ToSQL(); !errors.Is(err, deform.ErrEmptyValues) {
		t.Fatalf("expected ErrEmptyValues, got %v", err)
	}
	if _, _, err := mBase.WhenMatched().Update().Set(pgStaging.Name, "x").Done().ToSQL(); !errors.Is(err, deform.ErrForeignColumn) {
		t.Fatalf("expected ErrForeignColumn in MergeUpdate, got %v", err)
	}
	if _, _, err := mBase.WhenNotMatched().Insert().Set(pgStaging.Name, "x").Done().ToSQL(); !errors.Is(err, deform.ErrForeignColumn) {
		t.Fatalf("expected ErrForeignColumn in MergeInsert, got %v", err)
	}
}

var wideTable = deform.NewTable(struct {
	deform.Meta `table:"wide" schema:"public"`
	C01         deform.Col[int64] `db:"c01"`
	C02         deform.Col[int64] `db:"c02"`
	C03         deform.Col[int64] `db:"c03"`
	C04         deform.Col[int64] `db:"c04"`
	C05         deform.Col[int64] `db:"c05"`
	C06         deform.Col[int64] `db:"c06"`
	C07         deform.Col[int64] `db:"c07"`
	C08         deform.Col[int64] `db:"c08"`
	C09         deform.Col[int64] `db:"c09"`
	C10         deform.Col[int64] `db:"c10"`
	C11         deform.Col[int64] `db:"c11"`
	C12         deform.Col[int64] `db:"c12"`
	C13         deform.Col[int64] `db:"c13"`
	C14         deform.Col[int64] `db:"c14"`
	C15         deform.Col[int64] `db:"c15"`
	C16         deform.Col[int64] `db:"c16"`
	C17         deform.Col[int64] `db:"c17"`
	C18         deform.Col[int64] `db:"c18"`
	C19         deform.Col[int64] `db:"c19"`
	C20         deform.Col[int64] `db:"c20"`
	C21         deform.Col[int64] `db:"c21"`
	C22         deform.Col[int64] `db:"c22"`
	C23         deform.Col[int64] `db:"c23"`
	C24         deform.Col[int64] `db:"c24"`
	C25         deform.Col[int64] `db:"c25"`
}{})

func TestSetLinksOver16AndSameOrderPanicSafety(t *testing.T) {
	pg := deform.NewBuilder(postgres.New())
	cols := []deform.Col[int64]{
		wideTable.C01, wideTable.C02, wideTable.C03, wideTable.C04, wideTable.C05,
		wideTable.C06, wideTable.C07, wideTable.C08, wideTable.C09, wideTable.C10,
		wideTable.C11, wideTable.C12, wideTable.C13, wideTable.C14, wideTable.C15,
		wideTable.C16, wideTable.C17, wideTable.C18, wideTable.C19, wideTable.C20,
		wideTable.C21, wideTable.C22, wideTable.C23, wideTable.C24, wideTable.C25,
	}

	// 25 distinct columns (> 16 stack buffer) for Insert and Update
	ins := pg.Insert(wideTable)
	upd := pg.Update(wideTable)
	for i, c := range cols {
		ins = ins.Set(c, int64(i+1))
		upd = upd.Set(c, int64(i+101))
	}
	insSQL, insArgs, err := ins.ToSQL()
	if err != nil || len(insArgs) != 25 || !strings.Contains(insSQL, `"c25"`) {
		t.Fatalf("25-col Insert failed: %q len(args)=%d err=%v", insSQL, len(insArgs), err)
	}
	updSQL, updArgs, err := upd.Where(wideTable.C01.Eq(1)).ToSQL()
	if err != nil || len(updArgs) != 26 || !strings.Contains(updSQL, `"c25" = $25`) {
		t.Fatalf("25-col Update failed: %q len(args)=%d err=%v", updSQL, len(updArgs), err)
	}

	// 51 Set calls (repeated overwrites > 16)
	ins51 := pg.Insert(wideTable)
	for i := 0; i < 51; i++ {
		ins51 = ins51.Set(cols[i%len(cols)], int64(i))
	}
	_, args51, err := ins51.ToSQL()
	if err != nil || len(args51) != 25 || args51[0] != int64(50) {
		t.Fatalf("51-set Insert failed: args=%v err=%v", args51, err)
	}

	// SameOrder with OrderExpr (as ast.Node)
	oA := pgItems.Price.Asc().Using("<").NullsFirst()
	oB := pgItems.Price.Asc().Using("<").NullsFirst()
	oC := pgItems.Price.Desc().NullsLast()
	if !pgbridge.SameOrder(oA, oB) {
		t.Fatal("expected SameOrder(OrderExpr, OrderExpr) to be true")
	}
	if pgbridge.SameOrder(oA, oC) {
		t.Fatal("expected SameOrder on different OrderExpr to be false")
	}

	// SameOrder / sameArg must NOT panic when comparing comparable wrappers holding uncomparable slices
	wrap1 := deform.Val([2]any{[]string{"a"}, 1})
	wrap2 := deform.Val([2]any{[]string{"a"}, 1})
	wrap3 := deform.Val([2]any{[]string{"b"}, 1})
	if !pgbridge.SameOrder(wrap1, wrap2) {
		t.Fatal("expected SameOrder on equal [2]any{[]string} to be true")
	}
	if pgbridge.SameOrder(wrap1, wrap3) {
		t.Fatal("expected SameOrder on unequal [2]any{[]string} to be false")
	}
}

type captureExec struct {
	rowsAffected int64
	onQuery      func(string)
}

func (e *captureExec) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return captureResult(e.rowsAffected), nil
}

func (e *captureExec) QueryContext(_ context.Context, query string, _ ...any) (deform.Rows, error) {
	if e.onQuery != nil {
		e.onQuery(query)
	}
	return emptyRows{}, nil
}

type captureResult int64

func (captureResult) LastInsertId() (int64, error)   { return 0, nil }
func (r captureResult) RowsAffected() (int64, error) { return int64(r), nil }

type emptyRows struct{}

func (emptyRows) Next() bool        { return false }
func (emptyRows) Scan(...any) error { return nil }
func (emptyRows) Err() error        { return nil }
func (emptyRows) Close() error      { return nil }

type testHookFunc func(context.Context, *deform.HookInfo) (context.Context, func(deform.HookResult))

func (f testHookFunc) Before(ctx context.Context, info *deform.HookInfo) (context.Context, func(deform.HookResult)) {
	return f(ctx, info)
}

// Compile-time check that sql.NullString works cleanly with BindNullCol.
var _ = sql.NullString{}
