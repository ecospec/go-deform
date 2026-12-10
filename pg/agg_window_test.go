package pg_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
	"github.com/ecospec/go-deform/internal/ast"
	"github.com/ecospec/go-deform/pg"
)

var aggTable = deform.NewTable(struct {
	deform.Meta `table:"metrics" schema:"public"`
	ID          deform.Col[int64]                `db:"id,pk,auto"`
	Dept        deform.Col[string]               `db:"dept"`
	Val         deform.Col[float64]              `db:"val"`
	Weight      deform.Col[float64]              `db:"weight"`
	Flag        deform.Col[bool]                 `db:"flag"`
	Mask        deform.Col[int64]                `db:"mask"`
	Doc         deform.Col[pg.RawJSON]           `db:"doc"`
	Span        deform.Col[pg.Range[int32]]      `db:"span"`
	MultiSpan   deform.Col[pg.Multirange[int32]] `db:"multi_span"`
	Payload     deform.Col[pg.XML]               `db:"payload"`
}{})

func TestAllAggregatesAndOrderedHypotheticalSets(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	sqlStr, _, err := b.Select(func(r *deform.Row) struct{} {
		r.Get(pg.AnyValue(aggTable.Dept))
		r.Get(pg.ArrayAgg(aggTable.Dept).Distinct().OrderBy(aggTable.Dept.Desc()))
		r.Get(pg.BitAndAgg(aggTable.Mask))
		r.Get(pg.BitOrAgg(aggTable.Mask))
		r.Get(pg.BitXorAgg(aggTable.Mask))
		r.Get(pg.BoolAnd(aggTable.Flag))
		r.Get(pg.BoolOr(aggTable.Flag))
		r.Get(pg.Every(aggTable.Flag))
		r.Get(pg.Corr(aggTable.Val, aggTable.Weight))
		r.Get(pg.CovarPop(aggTable.Val, aggTable.Weight))
		r.Get(pg.CovarSamp(aggTable.Val, aggTable.Weight))
		r.Get(pg.JSONAgg(aggTable.Dept))
		r.Get(pg.JSONAggStrict(aggTable.Dept))
		r.Get(pg.JSONBAgg(aggTable.Dept))
		r.Get(pg.JSONBAggStrict(aggTable.Dept))
		r.Get(pg.JSONObjectAgg(aggTable.Dept, aggTable.Val))
		r.Get(pg.JSONObjectAggStrict(aggTable.Dept, aggTable.Val))
		r.Get(pg.JSONBObjectAgg(aggTable.Dept, aggTable.Val))
		r.Get(pg.JSONBObjectAggStrict(aggTable.Dept, aggTable.Val))
		r.Get(pg.JSONArrayAgg(aggTable.Dept).OrderBy(aggTable.Dept.Asc()))
		r.Get(pg.JSONObjectAggSQL(aggTable.Dept, aggTable.Val).Filter(aggTable.Val.Gt(0)))
		r.Get(pg.RangeAgg[int32](aggTable.Span))
		r.Get(pg.RangeIntersectAgg(aggTable.Span))
		r.Get(pg.RegrAvgX(aggTable.Val, aggTable.Weight))
		r.Get(pg.RegrAvgY(aggTable.Val, aggTable.Weight))
		r.Get(pg.RegrCount(aggTable.Val, aggTable.Weight))
		r.Get(pg.RegrIntercept(aggTable.Val, aggTable.Weight))
		r.Get(pg.RegrR2(aggTable.Val, aggTable.Weight))
		r.Get(pg.RegrSlope(aggTable.Val, aggTable.Weight))
		r.Get(pg.RegrSXX(aggTable.Val, aggTable.Weight))
		r.Get(pg.RegrSXY(aggTable.Val, aggTable.Weight))
		r.Get(pg.RegrSYY(aggTable.Val, aggTable.Weight))
		r.Get(pg.Stddev(aggTable.Val))
		r.Get(pg.StddevPop(aggTable.Val))
		r.Get(pg.StddevSamp(aggTable.Val))
		r.Get(pg.StringAgg(aggTable.Dept, deform.Val(",")).OrderBy(aggTable.Dept.Asc()))
		r.Get(pg.VarPop(aggTable.Val))
		r.Get(pg.VarSamp(aggTable.Val))
		r.Get(pg.Variance(aggTable.Val))
		r.Get(pg.XMLAgg(aggTable.Payload).OrderBy(aggTable.ID.Asc()))
		r.Get(pg.Mode[string]().Filter(aggTable.Flag.Eq(true)).WithinGroup(aggTable.Dept.Asc()))
		r.Get(pg.PercentileCont(deform.Val(0.5)).WithinGroup(aggTable.Val.Asc()))
		r.Get(pg.PercentileContArray(pg.ArrayLiteral[float64](deform.Val(0.25), deform.Val(0.75))).WithinGroup(aggTable.Val.Asc()))
		r.Get(pg.PercentileDisc[string](deform.Val(0.9)).WithinGroup(aggTable.Dept.Asc()))
		r.Get(pg.PercentileDiscArray[string](pg.ArrayLiteral[float64](deform.Val(0.1), deform.Val(0.9))).WithinGroup(aggTable.Dept.Asc()))
		r.Get(pg.RankWithin(deform.Val(50.0)).WithinGroup(aggTable.Val.Asc()))
		r.Get(pg.DenseRankWithin(deform.Val(50.0)).WithinGroup(aggTable.Val.Asc()))
		r.Get(pg.PercentRankWithin(deform.Val(50.0)).WithinGroup(aggTable.Val.Asc()))
		r.Get(pg.CumeDistWithin(deform.Val(50.0)).WithinGroup(aggTable.Val.Asc()))
		return struct{}{}
	}).From(aggTable).ToSQL()
	if err != nil {
		t.Fatalf("Aggregates ToSQL failed: %v", err)
	}

	for _, needle := range []string{
		`ANY_VALUE("metrics"."dept")`,
		`ARRAY_AGG(DISTINCT "metrics"."dept" ORDER BY "metrics"."dept" DESC)`,
		`BIT_XOR("metrics"."mask")`,
		`JSON_AGG_STRICT("metrics"."dept")`,
		`JSONB_OBJECT_AGG_STRICT("metrics"."dept", "metrics"."val")`,
		`JSON_ARRAYAGG("metrics"."dept" ORDER BY "metrics"."dept" ASC)`,
		`JSON_OBJECTAGG("metrics"."dept" VALUE "metrics"."val") FILTER (WHERE "metrics"."val" > $1)`,
		`RANGE_AGG("metrics"."span")`,
		`RANGE_INTERSECT_AGG("metrics"."span")`,
		`REGR_SYY("metrics"."val", "metrics"."weight")`,
		`STRING_AGG("metrics"."dept", $2 ORDER BY "metrics"."dept" ASC)`,
		`XMLAGG("metrics"."payload" ORDER BY "metrics"."id" ASC)`,
		`MODE() WITHIN GROUP (ORDER BY "metrics"."dept" ASC) FILTER (WHERE "metrics"."flag" = $3)`,
		`PERCENTILE_CONT($4) WITHIN GROUP (ORDER BY "metrics"."val" ASC)`,
		`PERCENTILE_CONT(ARRAY[$5, $6]) WITHIN GROUP (ORDER BY "metrics"."val" ASC)`,
		`PERCENTILE_DISC($7) WITHIN GROUP (ORDER BY "metrics"."dept" ASC)`,
		`RANK($10) WITHIN GROUP (ORDER BY "metrics"."val" ASC)`,
		`DENSE_RANK($11) WITHIN GROUP (ORDER BY "metrics"."val" ASC)`,
		`PERCENT_RANK($12) WITHIN GROUP (ORDER BY "metrics"."val" ASC)`,
		`CUME_DIST($13) WITHIN GROUP (ORDER BY "metrics"."val" ASC)`,
	} {
		if !strings.Contains(sqlStr, needle) {
			t.Fatalf("expected %q in SQL:\n%s", needle, sqlStr)
		}
	}
	if strings.Contains(sqlStr, "_WITHIN") {
		t.Fatalf("hypothetical-set aggregates must not emit *_WITHIN: %s", sqlStr)
	}

	// Mode without orders must error
	if _, _, err := b.SelectCol(pg.Mode[string]().WithinGroup()).From(aggTable).ToSQL(); err == nil {
		t.Fatal("expected error for empty Mode().WithinGroup()")
	}

	// JSONObjectAggSQL with TypedVal key must parenthesize ($1::text) before VALUE
	objAggSQL, _, err := b.SelectCol(pg.JSONObjectAggSQL(pg.TypedVal("k", pg.TypeText), aggTable.Val)).From(aggTable).ToSQL()
	if err != nil {
		t.Fatalf("JSONObjectAggSQL TypedVal ToSQL failed: %v", err)
	}
	if !strings.Contains(objAggSQL, `JSON_OBJECTAGG(($1::text) VALUE "metrics"."val")`) {
		t.Fatalf("expected parenthesized TypedVal key before VALUE, got: %s", objAggSQL)
	}
}

func TestGroupingSetsRollupCubeAndCountDetection(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	sqlStr, _, err := b.Select(func(r *deform.Row) struct{} {
		r.Get(aggTable.Dept)
		r.Get(pg.Grouping(aggTable.Dept, aggTable.Flag))
		r.Get(deform.CountAll())
		return struct{}{}
	}).From(aggTable).GroupBy(
		pg.GroupingSets(
			[]ast.Node{aggTable.Dept, aggTable.Flag},
			[]ast.Node{aggTable.Dept},
			[]ast.Node{},
		),
		pg.Rollup(aggTable.Dept, aggTable.Mask),
		pg.Cube(aggTable.Flag, aggTable.Mask),
	).ToSQL()
	if err != nil {
		t.Fatalf("GroupBy ToSQL failed: %v", err)
	}
	wantSub := `GROUP BY GROUPING SETS (("metrics"."dept", "metrics"."flag"), ("metrics"."dept"), ()), ROLLUP("metrics"."dept", "metrics"."mask"), CUBE("metrics"."flag", "metrics"."mask")`
	if !strings.Contains(sqlStr, wantSub) {
		t.Fatalf("expected %q in SQL: %s", wantSub, sqlStr)
	}
	if !strings.Contains(sqlStr, `GROUPING("metrics"."dept", "metrics"."flag")`) {
		t.Fatalf("expected GROUPING(...) in SQL: %s", sqlStr)
	}

	// Dialect errors on SQLite and MySQL
	sq := deform.NewBuilder(sqlite.New())
	if _, _, err := sq.SelectCol(aggTable.Dept).From(aggTable).GroupBy(pg.GroupingSets([]ast.Node{aggTable.Dept})).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect on SQLite GroupingSets, got %v", err)
	}
	my := deform.NewBuilder(mysql.New())
	if _, _, err := my.SelectCol(aggTable.Dept).From(aggTable).GroupBy(pg.Cube(aggTable.Dept)).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect on MySQL Cube, got %v", err)
	}

	// AggregateAware detection in ToCountSQL()
	for name, expr := range map[string]ast.Node{
		"Stddev":           pg.Stddev(aggTable.Val),
		"Abs(Stddev)":      pg.Abs(pg.Stddev(aggTable.Val)),
		"Mode.WithinGroup": pg.Mode[string]().WithinGroup(aggTable.Dept.Asc()),
		"RankWithin":       pg.RankWithin(deform.Val(1.0)).WithinGroup(aggTable.Val.Asc()),
		"JSONArrayAgg":     pg.JSONArrayAgg(aggTable.Dept),
		"JSONObjectAggSQL": pg.JSONObjectAggSQL(aggTable.Dept, aggTable.Val),
	} {
		q := b.Select(func(r *deform.Row) struct{} {
			r.Get(deform.ExprFromNode[any](expr))
			return struct{}{}
		}).From(aggTable)
		cntSQL, _, err := q.ToCountSQL()
		if err != nil {
			t.Fatalf("%s ToCountSQL failed: %v", name, err)
		}
		if !strings.Contains(cntSQL, `AS "_deform_cnt"`) {
			t.Fatalf("%s should wrap aggregate in count subquery, got: %s", name, cntSQL)
		}
	}

	// Windowed aggregate must NOT trigger aggregate wrapping in ToCountSQL()
	winCntSQL, _, err := b.SelectCol(pg.Stddev(aggTable.Val).Over(deform.PartitionBy(aggTable.Dept))).From(aggTable).ToCountSQL()
	if err != nil {
		t.Fatalf("windowed ToCountSQL failed: %v", err)
	}
	if winCntSQL != `SELECT COUNT(*) FROM "public"."metrics"` {
		t.Fatalf("windowed aggregate should count base rows directly, got: %s", winCntSQL)
	}

	// SameOrderNode in UNION ORDER BY (column OrderExpr and non-column OrderExpr)
	u1 := b.SelectCol(pg.Mode[string]().WithinGroup(aggTable.Dept.Asc()).As("m")).From(aggTable)
	u2 := b.SelectCol(aggTable.Dept.As("m")).From(aggTable)
	uSQL, _, err := u1.Union(u2).OrderBy(pg.Mode[string]().WithinGroup(aggTable.Dept.Asc()).Desc()).ToSQL()
	if err != nil {
		t.Fatalf("Union OrderBy failed: %v", err)
	}
	if !strings.Contains(uSQL, `ORDER BY "m" DESC`) {
		t.Fatalf("expected compound ORDER BY rewrite to \"m\", got: %s", uSQL)
	}

	u3 := b.SelectCol(pg.Mode[float64]().WithinGroup(pg.Lower(aggTable.Dept).Asc()).As("m_lower")).From(aggTable)
	u4 := b.SelectCol(aggTable.Val.As("m_lower")).From(aggTable)
	uLowerSQL, _, err := u3.Union(u4).OrderBy(pg.Mode[float64]().WithinGroup(pg.Lower(aggTable.Dept).Asc()).Desc()).ToSQL()
	if err != nil {
		t.Fatalf("Union non-column Mode OrderBy failed: %v", err)
	}
	if !strings.Contains(uLowerSQL, `ORDER BY "m_lower" DESC`) {
		t.Fatalf("expected compound ORDER BY rewrite to \"m_lower\", got: %s", uLowerSQL)
	}
}

func TestWindowFunctionsAndPGClauses(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	winSpec := deform.PartitionBy(aggTable.Dept).
		OrderBy(aggTable.Val.Asc()).
		GroupsBetween(deform.Preceding(1), deform.Following(1)).
		ExcludeTies()

	sqlStr, args, err := b.Select(func(r *deform.Row) struct{} {
		r.Get(pg.PercentRank().OverNamed("w"))
		r.Get(pg.CumeDist().Over(winSpec))
		r.Get(pg.Ntile(4).Over(deform.Window().OrderBy(aggTable.Val.Asc())))
		r.Get(pg.FirstValue(aggTable.Val).OverNamed("w"))
		r.Get(pg.LastValue(aggTable.Val).Over(deform.Window().Inherit("w").ExcludeCurrentRow().RowsBetween(deform.UnboundedPreceding, deform.UnboundedFollowing)))
		r.Get(pg.NthValue(aggTable.Dept, 2).OverNamed("w"))
		r.Get(pg.LagDefault(aggTable.Val, 1, deform.Val(0.0)).OverNamed("w"))
		r.Get(pg.LeadDefault(aggTable.Val, 2, deform.Val(-1.0)).OverNamed("w"))
		r.Get(deform.Sum(aggTable.Val).OverNamed("w"))
		return struct{}{}
	}).From(aggTable).Window("w", deform.PartitionBy(aggTable.Dept).OrderBy(aggTable.ID.Asc())).ToSQL()
	if err != nil {
		t.Fatalf("Window ToSQL failed: %v", err)
	}
	for _, needle := range []string{
		`PERCENT_RANK() OVER "w"`,
		`CUME_DIST() OVER (PARTITION BY "metrics"."dept" ORDER BY "metrics"."val" ASC GROUPS BETWEEN 1 PRECEDING AND 1 FOLLOWING EXCLUDE TIES)`,
		`NTILE($1) OVER (ORDER BY "metrics"."val" ASC)`,
		`FIRST_VALUE("metrics"."val") OVER "w"`,
		`LAST_VALUE("metrics"."val") OVER ("w" ROWS BETWEEN UNBOUNDED PRECEDING AND UNBOUNDED FOLLOWING EXCLUDE CURRENT ROW)`,
		`NTH_VALUE("metrics"."dept", $2) OVER "w"`,
		`LAG("metrics"."val", $3, $4) OVER "w"`,
		`LEAD("metrics"."val", $5, $6) OVER "w"`,
		`WINDOW "w" AS (PARTITION BY "metrics"."dept" ORDER BY "metrics"."id" ASC)`,
	} {
		if !strings.Contains(sqlStr, needle) {
			t.Fatalf("expected %q in SQL:\n%s", needle, sqlStr)
		}
	}
	if len(args) != 6 {
		t.Fatalf("expected 6 args, got %d: %v", len(args), args)
	}

	// Invalid window args
	if _, _, err := b.SelectCol(pg.Ntile(0).Over(deform.Window())).From(aggTable).ToSQL(); err == nil {
		t.Fatal("expected error for Ntile(0)")
	}
	if _, _, err := b.SelectCol(pg.NthValue(aggTable.Val, 0).Over(deform.Window())).From(aggTable).ToSQL(); err == nil {
		t.Fatal("expected error for NthValue(..., 0)")
	}
	if _, _, err := b.SelectCol(pg.LagDefault(aggTable.Val, -1, deform.Val(0.0)).Over(deform.Window())).From(aggTable).ToSQL(); err == nil {
		t.Fatal("expected error for LagDefault negative offset")
	}
}
