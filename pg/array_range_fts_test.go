package pg_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
	"github.com/ecospec/go-deform/internal/ast"
	"github.com/ecospec/go-deform/pg"
)

var extTable = deform.NewTable(struct {
	deform.Meta `table:"articles" schema:"public"`
	ID          deform.Col[int64]                `db:"id,pk,auto"`
	Title       deform.Col[string]               `db:"title"`
	Tags        deform.Col[pg.Array[string]]     `db:"tags"`
	Scores      deform.Col[pg.Array[int32]]      `db:"scores"`
	Window      deform.Col[pg.Range[int32]]      `db:"window"`
	MultiWin    deform.Col[pg.Multirange[int32]] `db:"multi_win"`
	TSV         deform.Col[pg.TSVector]          `db:"tsv"`
	TSQ         deform.Col[pg.TSQuery]           `db:"tsq"`
	Addr        deform.Col[pg.Inet]              `db:"addr"`
	Net         deform.Col[pg.CIDR]              `db:"net"`
	MAC         deform.Col[pg.MacAddr]           `db:"mac"`
	Loc         deform.Col[pg.Point]             `db:"loc"`
	Area        deform.Col[pg.Box]               `db:"area"`
	Ring        deform.Col[pg.Circle]            `db:"ring"`
	Trail       deform.Col[pg.Path]              `db:"trail"`
	Doc         deform.Col[pg.XML]               `db:"doc"`
	MetaJSON    deform.Col[pg.RawJSON]           `db:"meta_json"`
}{})

func TestArrayFunctionsOperatorsAndSubscripts(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	sub := b.SelectCol(extTable.Title).From(extTable).Where(extTable.ID.Gt(0))
	sqlStr, args, err := b.Select(func(r *deform.Row) struct{} {
		r.Get(pg.ArrayAppend(extTable.Tags, deform.Val("go")))
		r.Get(pg.ArrayCat(extTable.Tags, pg.ArrayLiteral[string](deform.Val("sql"))))
		r.Get(pg.ArrayDims(extTable.Tags))
		r.Get(pg.ArrayFill(deform.Val("x"), pg.ArrayLiteral[int32](deform.Val(int32(3)))))
		r.Get(pg.ArrayLength(extTable.Tags, deform.Val(1)))
		r.Get(pg.ArrayLower(extTable.Tags, deform.Val(1)))
		r.Get(pg.ArrayNDims(extTable.Tags))
		r.Get(pg.ArrayPosition(extTable.Tags, deform.Val("go")))
		r.Get(pg.ArrayPositions(extTable.Tags, deform.Val("go")))
		r.Get(pg.ArrayPrepend(deform.Val("top"), extTable.Tags))
		r.Get(pg.ArrayRemove(extTable.Tags, deform.Val("old")))
		r.Get(pg.ArrayReplace(extTable.Tags, deform.Val("a"), deform.Val("b")))
		r.Get(pg.ArraySample(extTable.Tags, deform.Val(2)))
		r.Get(pg.ArrayShuffle(extTable.Tags))
		r.Get(pg.ArraySort(extTable.Tags, deform.Val(true), deform.Val(false)))
		r.Get(pg.ArrayToString(extTable.Tags, deform.Val(","), deform.Val("none")))
		r.Get(pg.ArrayUpper(extTable.Tags, deform.Val(1)))
		r.Get(pg.Cardinality(extTable.Tags))
		r.Get(pg.StringToArray(extTable.Title, deform.Val(" ")))
		r.Get(pg.TrimArray(extTable.Tags, deform.Val(1)))
		r.Get(pg.Unnest(extTable.Tags))
		r.Get(pg.ArrayConcat(extTable.Tags, pg.ArrayLiteral[string](deform.Val("z"))))
		r.Get(pg.ArrayAt(extTable.Tags, deform.Val(1)))
		r.Get(pg.ArrayAt(pg.ArraySort(extTable.Tags), deform.Val(1)))
		r.Get(pg.ArraySlice(extTable.Tags, deform.Val(1), deform.Val(3)))
		r.Get(pg.ArraySlice(extTable.Tags, nil, deform.Val(2)))
		r.Get(pg.ArraySlice(extTable.Tags, deform.Val(2), nil))
		return struct{}{}
	}).From(extTable).Where(deform.And(
		pg.ArrayContains(extTable.Tags, pg.ArrayLiteral[string](deform.Val("go"))),
		pg.ArrayContained(extTable.Tags, pg.ArrayLiteral[string](deform.Val("go"), deform.Val("pg"))),
		pg.ArrayOverlaps(extTable.Tags, pg.ArrayLiteral[string](deform.Val("pg"))),
		pg.EqAnyArray(extTable.Title, extTable.Tags),
		pg.NeqAllArray(extTable.Title, extTable.Tags),
		pg.OpAnyArray("LIKE", extTable.Title, extTable.Tags),
		pg.OpAllArray("<>", extTable.Title, extTable.Tags),
		pg.OpAnySub("=", extTable.Title, sub),
		pg.OpAllSub("<>", extTable.Title, sub),
	)).ToSQL()
	if err != nil {
		t.Fatalf("Array ToSQL failed: %v", err)
	}
	for _, needle := range []string{
		`ARRAY_APPEND("articles"."tags", $1)`,
		`ARRAY_SORT("articles"."tags", $14, $15)`,
		`CARDINALITY("articles"."tags")`,
		`ARRAY[$2]`,
		`"articles"."tags"[$22]`,
		`(ARRAY_SORT("articles"."tags"))[$23]`,
		`"articles"."tags"[$24:$25]`,
		`"articles"."tags"[:$26]`,
		`"articles"."tags"[$27:]`,
		`@>`, `<@`, `&&`,
		`= ANY ("articles"."tags")`,
		`<> ALL ("articles"."tags")`,
		`= ANY (SELECT `,
	} {
		if !strings.Contains(sqlStr, needle) {
			t.Fatalf("expected %q in SQL:\n%s", needle, sqlStr)
		}
	}
	if len(args) == 0 {
		t.Fatal("expected bound args")
	}

	// Unsafe quantifier operator must fail
	if _, _, err := b.SelectCol(extTable.ID).From(extTable).Where(pg.OpAnyArray("= 1; DROP TABLE x --", extTable.Title, extTable.Tags)).ToSQL(); err == nil {
		t.Fatal("expected invalid operator error in OpAnyArray")
	}
}

func TestRangeAndMultirangeFunctionsOperators(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	sqlStr, _, err := b.Select(func(r *deform.Row) struct{} {
		r.Get(pg.RangeLower(extTable.Window))
		r.Get(pg.RangeUpper(extTable.Window))
		r.Get(pg.RangeMerge(extTable.Window, pg.Int4Range(deform.Val(10), deform.Val(20), "[]")))
		r.Get(pg.RangeMergeMultirange(extTable.MultiWin))
		r.Get(pg.ToMultirange(extTable.Window))
		r.Get(pg.RangeUnnest(extTable.MultiWin))
		r.Get(pg.Int4Range(deform.Val(1), deform.Val(10), "[)"))
		r.Get(pg.Int4Range(nil, deform.Val(5)))
		r.Get(pg.Int4RangeEmpty())
		r.Get(pg.Int8Range(deform.Val(int64(1)), deform.Val(int64(100)), "(]"))
		r.Get(pg.NumRange(deform.Val(pg.MustNumeric("1.5")), deform.Val(pg.MustNumeric("9.5")), "()"))
		r.Get(pg.TSRange(deform.Val(time.Unix(0, 0).UTC()), deform.Val(time.Unix(3600, 0).UTC())))
		r.Get(pg.TSTZRange(deform.Val(time.Unix(0, 0).UTC()), deform.Val(time.Unix(3600, 0).UTC())))
		r.Get(pg.DateRange(deform.Val(pg.NewDate(2026, 1, 1)), deform.Val(pg.NewDate(2026, 12, 31)), "[]"))
		r.Get(pg.Int4Multirange(extTable.Window, pg.Int4Range(deform.Val(20), deform.Val(30))))
		r.Get(pg.Int8Multirange())
		r.Get(pg.NumMultirange())
		r.Get(pg.TSMultirange())
		r.Get(pg.TSTZMultirange())
		r.Get(pg.DateMultirange())
		r.Get(pg.RangeUnion(extTable.Window, pg.Int4Range(deform.Val(5), deform.Val(15))))
		r.Get(pg.RangeIntersect(extTable.Window, pg.Int4Range(deform.Val(5), deform.Val(15))))
		r.Get(pg.RangeDiff(extTable.Window, pg.Int4Range(deform.Val(5), deform.Val(15))))
		return struct{}{}
	}).From(extTable).Where(deform.And(
		pg.RangeIsEmpty(extTable.Window),
		pg.RangeLowerInc(extTable.Window),
		pg.RangeUpperInc(extTable.Window),
		pg.RangeLowerInf(extTable.Window),
		pg.RangeUpperInf(extTable.Window),
		pg.RangeContainsElem(extTable.Window, deform.Val(int32(5))),
		pg.RangeContains(extTable.Window, pg.Int4Range(deform.Val(2), deform.Val(4))),
		pg.RangeContainedBy(extTable.Window, pg.Int4Range(deform.Val(0), deform.Val(100))),
		pg.RangeOverlaps(extTable.Window, pg.Int4Range(deform.Val(2), deform.Val(4))),
		pg.RangeLeftOf(extTable.Window, pg.Int4Range(deform.Val(50), deform.Val(60))),
		pg.RangeRightOf(extTable.Window, pg.Int4Range(deform.Val(-10), deform.Val(0))),
		pg.RangeDoesNotExtendRight(extTable.Window, pg.Int4Range(deform.Val(0), deform.Val(10))),
		pg.RangeDoesNotExtendLeft(extTable.Window, pg.Int4Range(deform.Val(0), deform.Val(10))),
		pg.RangeAdjacent(extTable.Window, pg.Int4Range(deform.Val(10), deform.Val(20))),
	)).ToSQL()
	if err != nil {
		t.Fatalf("Range ToSQL failed: %v", err)
	}
	for _, needle := range []string{
		`INT4RANGE($1, $2, '[]')`,
		`INT4RANGE(NULL, $5)`,
		`CAST('empty' AS int4range)`,
		`NUMRANGE($8, $9, '()')`,
		`DATERANGE($14, $15, '[]')`,
		`INT4MULTIRANGE("articles"."window", INT4RANGE($16, $17))`,
		`RANGE_MERGE("articles"."window", `,
		`ISEMPTY("articles"."window")`,
		`LOWER_INC("articles"."window")`,
		`UPPER_INF("articles"."window")`,
		`-|-`, `&<`, `&>`, `<<`, `>>`,
	} {
		if !strings.Contains(sqlStr, needle) {
			t.Fatalf("expected %q in SQL:\n%s", needle, sqlStr)
		}
	}

	// Invalid bounds must fail
	if _, _, err := b.SelectCol(pg.Int4Range(deform.Val(1), deform.Val(2), "][")).From(extTable).ToSQL(); err == nil {
		t.Fatal("expected invalid range bounds error")
	}
}

func TestFTSNetworkGeoXML(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	cfg := pg.TSConfig("english")
	q := pg.TSDistance(pg.ToTSQueryCfg(cfg, deform.Val("postgres")), pg.WebsearchToTSQuery(deform.Val("search")), 2)

	sqlStr, ftsArgs, err := b.Select(func(r *deform.Row) struct{} {
		// FTS
		r.Get(pg.ToTSVector(extTable.Title))
		r.Get(pg.ToTSVectorCfg(cfg, extTable.Title))
		r.Get(pg.ToTSQuery(extTable.Title))
		r.Get(pg.PlaintoTSQuery(extTable.Title))
		r.Get(pg.PlaintoTSQueryCfg(cfg, extTable.Title))
		r.Get(pg.PhrasetoTSQuery(extTable.Title))
		r.Get(pg.PhrasetoTSQueryCfg(cfg, extTable.Title))
		r.Get(pg.WebsearchToTSQueryCfg(cfg, extTable.Title))
		r.Get(pg.TSVectorToArray(extTable.TSV))
		r.Get(pg.ArrayToTSVector(extTable.Tags))
		r.Get(pg.SetWeight(extTable.TSV, "a"))
		r.Get(pg.StripTSVector(extTable.TSV))
		r.Get(pg.TSDelete(extTable.TSV, deform.Val("noise")))
		r.Get(pg.TSFilter(extTable.TSV, pg.ArrayLiteral[string](deform.Val("a"), deform.Val("b"))))
		r.Get(pg.TSHeadline(extTable.Title, extTable.TSQ))
		r.Get(pg.TSHeadlineCfg(cfg, extTable.Title, extTable.TSQ, deform.Val("MaxWords=20")))
		r.Get(pg.TSRank(extTable.TSV, extTable.TSQ, deform.Val(1)))
		r.Get(pg.TSRankCD(extTable.TSV, extTable.TSQ))
		r.Get(pg.TSRewrite(extTable.TSQ, extTable.TSQ, extTable.TSQ))
		r.Get(pg.NumNode(extTable.TSQ))
		r.Get(pg.QueryTree(extTable.TSQ))
		r.Get(pg.GetCurrentTSConfig())
		r.Get(pg.JSONToTSVector(extTable.MetaJSON, pg.TypedVal(`["string"]`, pg.TypeJSONB)))
		r.Get(pg.JSONBToTSVector(extTable.MetaJSON, pg.TypedVal(`["all"]`, pg.TypeJSONB)))
		r.Get(pg.TSAnd(extTable.TSQ, pg.TSNot(extTable.TSQ)))
		r.Get(pg.TSOr(extTable.TSQ, pg.TSFollowedBy(extTable.TSQ, q)))
		// Network
		r.Get(pg.InetAbbrev(extTable.Addr))
		r.Get(pg.InetBroadcast(extTable.Addr))
		r.Get(pg.InetFamily(extTable.Addr))
		r.Get(pg.InetHost(extTable.Addr))
		r.Get(pg.InetHostmask(extTable.Addr))
		r.Get(pg.InetMasklen(extTable.Addr))
		r.Get(pg.InetNetmask(extTable.Addr))
		r.Get(pg.InetNetwork(extTable.Addr))
		r.Get(pg.InetSetMasklen(extTable.Addr, deform.Val(24)))
		r.Get(pg.InetMerge(extTable.Net, extTable.Net))
		r.Get(pg.MacAddr8Set7Bit(extTable.MAC))
		r.Get(pg.MacTrunc(extTable.MAC))
		r.Get(pg.InetBitNot(extTable.Addr))
		r.Get(pg.InetBitAnd[pg.Inet](extTable.Addr, extTable.Net))
		r.Get(pg.InetBitOr[pg.Inet](extTable.Addr, extTable.Net))
		// Geo
		r.Get(pg.GeoArea(extTable.Ring))
		r.Get(pg.GeoCenter(extTable.Area))
		r.Get(pg.GeoDiameter(extTable.Ring))
		r.Get(pg.GeoHeight(extTable.Area))
		r.Get(pg.GeoWidth(extTable.Area))
		r.Get(pg.GeoNPoints(extTable.Trail))
		r.Get(pg.GeoPClose(extTable.Trail))
		r.Get(pg.GeoPOpen(extTable.Trail))
		r.Get(pg.GeoRadius(extTable.Ring))
		r.Get(pg.BoundBox(extTable.Area, extTable.Area))
		r.Get(pg.MakeBox(extTable.Loc, extTable.Loc))
		r.Get(pg.MakeCircle(extTable.Loc, deform.Val(5.0)))
		r.Get(pg.MakeLine(extTable.Loc, extTable.Loc))
		r.Get(pg.MakeLseg(extTable.Loc, extTable.Loc))
		r.Get(pg.MakePolygon(extTable.Area))
		r.Get(pg.MakePoint(deform.Val(1.0), deform.Val(2.0)))
		r.Get(pg.GeoDistance(extTable.Loc, pg.MakePoint(deform.Val(0.0), deform.Val(0.0))))
		// XML
		r.Get(pg.XMLElement("item", []pg.XMLAttr{{Name: "id", Val: extTable.ID}}, extTable.Title))
		r.Get(pg.XMLForest(pg.XMLAttr{Name: "title", Val: extTable.Title}))
		r.Get(pg.XMLConcat(extTable.Doc, pg.XMLText(extTable.Title)))
		r.Get(pg.XMLComment(extTable.Title))
		r.Get(pg.XMLPI("proc", deform.Val("val")))
		r.Get(pg.XMLRoot(extTable.Doc, "1.0", "NO"))
		r.Get(pg.XMLParse("CONTENT", extTable.Title))
		r.Get(pg.XMLSerialize("CONTENT", extTable.Doc, pg.TypeText))
		r.Get(pg.XPath(deform.Val("//item/text()"), extTable.Doc))
		return struct{}{}
	}).From(extTable).Where(deform.And(
		pg.TSMatches(extTable.TSV, q),
		pg.InetSameFamily(extTable.Addr, extTable.Net),
		pg.InetContainedBy(extTable.Addr, extTable.Net),
		pg.InetContainedByOrEq(extTable.Addr, extTable.Net),
		pg.InetContains(extTable.Net, extTable.Addr),
		pg.InetContainsOrEq(extTable.Net, extTable.Addr),
		pg.InetOverlaps(extTable.Net, extTable.Net),
		pg.GeoIsClosed(extTable.Trail),
		pg.GeoIsOpen(extTable.Trail),
		pg.GeoContains(extTable.Area, extTable.Loc),
		pg.GeoContainedBy(extTable.Loc, extTable.Area),
		pg.GeoSame(extTable.Loc, extTable.Loc),
		pg.XMLExists(deform.Val("//item"), extTable.Doc),
		pg.XPathExists(deform.Val("//item"), extTable.Doc),
	)).ToSQL()
	if err != nil {
		t.Fatalf("FTS/Net/Geo/XML ToSQL failed: %v", err)
	}
	for _, needle := range []string{
		`'english'::regconfig`,
		`SETWEIGHT("articles"."tsv", 'A')`,
		`TSQUERY_PHRASE("articles"."tsq", TSQUERY_PHRASE(TO_TSQUERY(`,
		`!! `,
		`<->`,
		`MACADDR8_SET7BIT("articles"."mac")`,
		`<<=`, `>>=`, `~=`,
		`XMLELEMENT(NAME "item", XMLATTRIBUTES("articles"."id" AS "id"), "articles"."title")`,
		`XMLFOREST("articles"."title" AS "title")`,
		`XMLROOT("articles"."doc", VERSION '1.0', STANDALONE NO)`,
		`XMLPARSE(CONTENT "articles"."title")`,
		`XMLSERIALIZE(CONTENT "articles"."doc" AS text)`,
		`XMLEXISTS(`,
	} {
		if !strings.Contains(sqlStr, needle) {
			t.Fatalf("expected %q in SQL:\n%s", needle, sqlStr)
		}
	}

	if !func() bool {
		for _, a := range ftsArgs {
			if v, ok := a.(int32); ok && v == 2 {
				return true
			}
		}
		return false
	}() {
		t.Fatalf("expected int32(2) arg for TSDistance in %v", ftsArgs)
	}

	// Validations
	if _, _, err := b.SelectCol(pg.TSConfig("bad; DROP TABLE x")).From(extTable).ToSQL(); err == nil {
		t.Fatal("expected invalid TSConfig rejection")
	}
	if _, _, err := b.SelectCol(pg.SetWeight(extTable.TSV, "Z")).From(extTable).ToSQL(); err == nil {
		t.Fatal("expected invalid SetWeight rejection")
	}
	if _, _, err := b.SelectCol(pg.TSDistance(extTable.TSQ, extTable.TSQ, -1)).From(extTable).ToSQL(); err == nil {
		t.Fatal("expected negative TSDistance rejection")
	}
	if _, _, err := b.SelectCol(pg.XMLParse("BOGUS", extTable.Title)).From(extTable).ToSQL(); err == nil {
		t.Fatal("expected invalid XMLParse kind rejection")
	}
	if _, _, err := b.SelectCol(pg.XMLRoot(extTable.Doc, "1.0", "MAYBE")).From(extTable).ToSQL(); err == nil {
		t.Fatal("expected invalid XMLRoot standalone rejection")
	}
}

func TestTableFuncsTruncateAndExplain(t *testing.T) {
	b := deform.NewBuilder(postgres.New()).WithSchema("pg_ext")

	// VALUES table source + BindCol + BindNullCol
	valSrc := pg.Values("v", []string{"id", "label"},
		[]ast.Node{deform.Val(int64(1)), deform.Val("one")},
		[]ast.Node{deform.Val(int64(2)), deform.Val("two")},
	)
	vID := deform.BindCol[int64]("v", "id")
	vLabel := deform.BindNullCol[string]("v", "label")
	vSQL, vArgs, err := b.Select2(vID, vLabel).From(valSrc).Where(vID.Eq(1)).ToSQL()
	if err != nil {
		t.Fatalf("Values ToSQL failed: %v", err)
	}
	wantV := `SELECT "v"."id", "v"."label" FROM (VALUES ($1, $2), ($3, $4)) AS "v"("id", "label") WHERE "v"."id" = $5`
	if vSQL != wantV || len(vArgs) != 5 {
		t.Fatalf("Values got %q (%v), want %q", vSQL, vArgs, wantV)
	}

	// GenerateSeriesTable, UnnestWithOrdinality, RowsFrom
	gs := pg.GenerateSeriesTable("gs", "n", deform.Val(1), deform.Val(5), deform.Val(2))
	gsN := deform.BindCol[int64]("gs", "n")
	uo := pg.UnnestWithOrdinality("u", "tag", "ord", extTable.Tags)
	uTag := deform.BindCol[string]("u", "tag")
	uOrd := deform.BindCol[int64]("u", "ord")
	rf := pg.RowsFrom("rf", []string{"a", "b"}, pg.GenerateSeries(deform.Val(1), deform.Val(3)), pg.GenerateSubscripts(extTable.Tags, deform.Val(1)))
	rfA := deform.BindCol[int64]("rf", "a")

	tfSQL, _, err := b.Select(func(r *deform.Row) struct{} {
		r.Get(gsN)
		r.Get(uTag)
		r.Get(uOrd)
		r.Get(rfA)
		return struct{}{}
	}).From(extTable).CrossJoinLateral(gs).CrossJoinLateral(uo).CrossJoinLateral(rf).ToSQL()
	if err != nil {
		t.Fatalf("TableFuncs ToSQL failed: %v", err)
	}
	for _, needle := range []string{
		`CROSS JOIN LATERAL GENERATE_SERIES($1, $2, $3) AS "gs"("n")`,
		`CROSS JOIN LATERAL UNNEST("articles"."tags") WITH ORDINALITY AS "u"("tag", "ord")`,
		`CROSS JOIN LATERAL ROWS FROM (GENERATE_SERIES($4, $5), GENERATE_SUBSCRIPTS("articles"."tags", $6)) AS "rf"("a", "b")`,
	} {
		if !strings.Contains(tfSQL, needle) {
			t.Fatalf("expected %q in SQL:\n%s", needle, tfSQL)
		}
	}

	// Dialect rejection on SQLite for UnnestWithOrdinality / RowsFrom
	sq := deform.NewBuilder(sqlite.New())
	if _, _, err := sq.SelectCol(uTag).From(uo).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect on SQLite UnnestWithOrdinality, got %v", err)
	}
	if _, _, err := sq.SelectCol(rfA).From(rf).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect on SQLite RowsFrom, got %v", err)
	}

	// Truncate with WithSchema & Only
	tNoSchema := deform.NewTable(struct {
		deform.Meta `table:"tmp_items"`
		ID          deform.Col[int64] `db:"id"`
	}{})
	truncSQL, _, err := pg.Truncate(b, pg.TruncateOptions{RestartIdentity: true, Cascade: true}, tNoSchema, deform.Only(deform.InSchema(extTable, "public"))).ToSQL()
	if err != nil {
		t.Fatalf("Truncate ToSQL failed: %v", err)
	}
	wantTrunc := `TRUNCATE TABLE "pg_ext"."tmp_items", ONLY "public"."articles" RESTART IDENTITY CASCADE`
	if truncSQL != wantTrunc {
		t.Fatalf("Truncate got %q, want %q", truncSQL, wantTrunc)
	}
	if _, _, err := pg.Truncate(sq, pg.TruncateOptions{}, tNoSchema).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect on SQLite Truncate, got %v", err)
	}
	if _, _, err := pg.Truncate(b, pg.TruncateOptions{RestartIdentity: true, ContinueIdentity: true}, tNoSchema).ToSQL(); err == nil {
		t.Fatal("expected error for conflicting RestartIdentity + ContinueIdentity")
	}

	// Explain with SelectQuery + PG17 SERIALIZE / MEMORY options
	selQ := b.SelectCol(extTable.ID).From(extTable).Where(extTable.ID.Eq(42))
	expSQL, expArgs, err := pg.Explain(selQ,
		pg.ExplainAnalyze(),
		pg.ExplainBuffers(),
		pg.ExplainMemory(),
		pg.ExplainSerialize("TEXT"),
		pg.ExplainFormat(pg.ExplainFormatJSON),
	).ToSQL()
	if err != nil {
		t.Fatalf("Explain ToSQL failed: %v", err)
	}
	wantExp := `EXPLAIN (ANALYZE, BUFFERS, MEMORY, SERIALIZE TEXT, FORMAT JSON) SELECT "articles"."id" FROM "pg_ext"."articles" WHERE "articles"."id" = $1`
	if expSQL != wantExp || len(expArgs) != 1 || expArgs[0] != int64(42) {
		t.Fatalf("Explain got %q (%v), want %q", expSQL, expArgs, wantExp)
	}
	if _, _, err := pg.Explain(selQ, pg.ExplainFormat("CSV")).ToSQL(); err == nil {
		t.Fatal("expected invalid EXPLAIN FORMAT rejection")
	}
	if _, _, err := pg.Explain(selQ, pg.ExplainSerialize("XML")).ToSQL(); err == nil {
		t.Fatal("expected invalid EXPLAIN SERIALIZE rejection")
	}

	// AggregateAware & SameOrderNode on array/range/fts/xml expressions
	aggArr := pg.ArrayAt(pg.ArrayAgg(extTable.Title), deform.Val(1))
	cntSQL, _, err := b.SelectCol(aggArr).From(extTable).ToCountSQL()
	if err != nil {
		t.Fatalf("ToCountSQL failed: %v", err)
	}
	if !strings.Contains(cntSQL, `FROM (SELECT COUNT(*) FROM "pg_ext"."articles") AS "_deform_cnt"`) {
		t.Fatalf("expected aggregate subquery wrap for ArrayAt(ArrayAgg(...)), got: %s", cntSQL)
	}
	u1 := b.SelectCol(pg.ArrayAt(extTable.Tags, deform.Val(1)).As("t1")).From(extTable)
	u2 := b.SelectCol(extTable.Title.As("t1")).From(extTable)
	uSQL, _, err := u1.Union(u2).OrderBy(pg.ArrayAt(extTable.Tags, deform.Val(1)).Desc()).ToSQL()
	if err != nil {
		t.Fatalf("Union OrderBy failed: %v", err)
	}
	if !strings.Contains(uSQL, `ORDER BY "t1" DESC`) {
		t.Fatalf("expected compound ORDER BY rewrite to \"t1\", got: %s", uSQL)
	}
}

func TestXMLTableAndTruncateWithClientCTE(t *testing.T) {
	b := deform.NewBuilder(postgres.New()).WithSchema("pg_ext")

	// XMLTable with namespaces, ordinality, default, not null, and BindCol/BindNullCol
	xt := pg.XMLTable(
		"xt",
		"/ns:root/item[@tag='a']",
		extTable.Doc,
		[]pg.XMLTableColumn{
			pg.XMLTableOrdinality("row_num"),
			pg.XMLTableCol("item_id", pg.TypeInt, "@id", pg.XMLColNotNull()),
			pg.XMLTableCol("title", pg.TypeText, "ns:title", pg.XMLColDefault("untitled"), pg.XMLColNull()),
		},
		pg.XMLNamespace("http://example.com/ns'1", "ns"),
		pg.XMLDefaultNamespace("http://example.com/default"),
		pg.XMLPassingByRef(),
	)
	xtRow := deform.BindCol[int64]("xt", "row_num")
	xtTitle := deform.BindNullCol[string]("xt", "title")
	xtSQL, xtArgs, err := b.Select2(xtRow, xtTitle).From(xt).Where(xtRow.Gt(0)).ToSQL()
	if err != nil {
		t.Fatalf("XMLTable ToSQL failed: %v", err)
	}
	for _, needle := range []string{
		`SELECT "xt"."row_num", "xt"."title" FROM XMLTABLE(XMLNAMESPACES('http://example.com/ns''1' AS "ns", DEFAULT 'http://example.com/default'), '/ns:root/item[@tag=''a'']' PASSING BY REF "articles"."doc" COLUMNS "row_num" FOR ORDINALITY, "item_id" integer PATH '@id' NOT NULL, "title" text PATH 'ns:title' DEFAULT $1 NULL) AS "xt" WHERE "xt"."row_num" > $2`,
	} {
		if !strings.Contains(xtSQL, needle) {
			t.Fatalf("expected %q in SQL:\n%s", needle, xtSQL)
		}
	}
	if len(xtArgs) != 2 || xtArgs[0] != "untitled" || xtArgs[1] != int64(0) {
		t.Fatalf("unexpected XMLTable args: %v", xtArgs)
	}

	// XMLPassing with bound parameter when xmlExpr is nil
	xtParam := pg.XMLTable(
		"xp",
		"/items/item",
		nil,
		[]pg.XMLTableColumn{pg.XMLTableCol("val", pg.TypeText, ".")},
		pg.XMLPassing("<items><item>hi</item></items>"),
		pg.XMLPassingByValue(),
	)
	xpSQL, xpArgs, err := b.SelectCol(deform.BindCol[string]("xp", "val")).From(xtParam).ToSQL()
	if err != nil {
		t.Fatalf("XMLTable XMLPassing ToSQL failed: %v", err)
	}
	if !strings.Contains(xpSQL, `XMLTABLE('/items/item' PASSING BY VALUE $1 COLUMNS "val" text PATH '.') AS "xp"`) || len(xpArgs) != 1 {
		t.Fatalf("unexpected XMLPassing SQL: %q (%v)", xpSQL, xpArgs)
	}

	// SQLite rejection + validation errors
	sq := deform.NewBuilder(sqlite.New())
	if _, _, err := sq.SelectCol(xtRow).From(xt).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect on SQLite XMLTable, got %v", err)
	}
	if _, _, err := b.SelectCol(xtRow).From(pg.XMLTable("xt", "/a\x00b", extTable.Doc, []pg.XMLTableColumn{pg.XMLTableOrdinality("n")})).ToSQL(); err == nil {
		t.Fatal("expected NUL rejection in XMLTable rowXPath")
	}
	if _, _, err := b.SelectCol(xtRow).From(pg.XMLTable("xt", "/a", extTable.Doc, nil)).ToSQL(); err == nil {
		t.Fatal("expected empty columns rejection in XMLTable")
	}

	// TestRegression_TruncateWithClientCTE
	cteBuilder := deform.NewCTE("active_ids")
	_ = cteBuilder.Col(extTable.ID)
	cte := cteBuilder.From(extTable)
	cteClient := b.With(cte)
	tTarget := deform.NewTable(struct {
		deform.Meta `table:"tmp_items"`
		ID          deform.Col[int64] `db:"id"`
	}{})
	truncSQL, _, err := pg.Truncate(cteClient, pg.TruncateOptions{RestartIdentity: true}, tTarget).ToSQL()
	if err != nil {
		t.Fatalf("Truncate with client CTE failed: %v", err)
	}
	wantTrunc := `TRUNCATE TABLE "pg_ext"."tmp_items" RESTART IDENTITY`
	if truncSQL != wantTrunc {
		t.Fatalf("Truncate with client CTE got %q, want %q", truncSQL, wantTrunc)
	}

	// Non-PG dialect with CTE must still return ErrUnsupportedByDialect
	sqCTE := sq.With(cte)
	if _, _, err := pg.Truncate(sqCTE, pg.TruncateOptions{}, tTarget).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect on SQLite client with CTE, got %v", err)
	}
}
