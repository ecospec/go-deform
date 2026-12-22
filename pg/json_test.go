package pg_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
	"github.com/ecospec/go-deform/pg"
)

var jsonTable = deform.NewTable(struct {
	deform.Meta `table:"records" schema:"public"`
	ID          deform.Col[int64]      `db:"id,pk,auto"`
	Name        deform.Col[string]     `db:"name"`
	Data        deform.Col[pg.RawJSON] `db:"data"`
	TextJSON    deform.Col[string]     `db:"text_json"`
}{})

func TestClassicJSONFunctionsAndOperators(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	sqlStr, args, err := b.Select(func(r *deform.Row) struct{} {
		r.Get(pg.ToJSON(jsonTable.Name))
		r.Get(pg.ToJSONB(jsonTable.Name))
		r.Get(pg.ArrayToJSON(pg.ArrayLiteral[string](jsonTable.Name)))
		r.Get(pg.RowToJSON(pg.Row(jsonTable.ID, jsonTable.Name)))
		r.Get(pg.JSONBuildArray(jsonTable.ID, jsonTable.Name))
		r.Get(pg.JSONBBuildArray(jsonTable.ID, jsonTable.Name))
		r.Get(pg.JSONBuildObject(deform.Val("id"), jsonTable.ID))
		r.Get(pg.JSONBBuildObject(deform.Val("name"), jsonTable.Name))
		r.Get(pg.JSONObjectFromArray(pg.ArrayLiteral[string](deform.Val("a"), deform.Val("1"))))
		r.Get(pg.JSONBObject(pg.ArrayLiteral[string](deform.Val("a"), deform.Val("1"))))
		r.Get(pg.JSONArrayLength(jsonTable.Data))
		r.Get(pg.JSONBArrayLength(jsonTable.Data))
		r.Get(pg.JSONTypeof(jsonTable.Data))
		r.Get(pg.JSONBTypeof(jsonTable.Data))
		r.Get(pg.JSONStripNulls(jsonTable.Data))
		r.Get(pg.JSONBStripNulls(jsonTable.Data, deform.Val(true)))
		r.Get(pg.JSONBSet(jsonTable.Data, pg.ArrayLiteral[string](deform.Val("a")), pg.ToJSONB(deform.Val("x")), deform.Val(true)))
		r.Get(pg.JSONBSetLax(jsonTable.Data, pg.ArrayLiteral[string](deform.Val("a")), pg.ToJSONB(deform.Val("x")), deform.Val(true), deform.Val("use_json_null")))
		r.Get(pg.JSONBInsert(jsonTable.Data, pg.ArrayLiteral[string](deform.Val("arr"), deform.Val("0")), pg.ToJSONB(deform.Val(1)), deform.Val(true)))
		r.Get(pg.JSONBPretty(jsonTable.Data))
		r.Get(pg.JSONExtractPath(jsonTable.Data, deform.Val("a"), deform.Val("b")))
		r.Get(pg.JSONBExtractPath(jsonTable.Data, deform.Val("a")))
		r.Get(pg.JSONExtractPathText(jsonTable.Data, deform.Val("a")))
		r.Get(pg.JSONBExtractPathText(jsonTable.Data, deform.Val("a")))
		r.Get(pg.JSONBPathQuery(jsonTable.Data, pg.TypedVal("$.a", pg.TypeJSONPath)))
		r.Get(pg.JSONBPathQueryArray(jsonTable.Data, pg.TypedVal("$.a[*]", pg.TypeJSONPath)))
		r.Get(pg.JSONBPathQueryFirst(jsonTable.Data, pg.TypedVal("$.a", pg.TypeJSONPath)))
		r.Get(pg.JSONBPathQueryTZ(jsonTable.Data, pg.TypedVal("$.ts", pg.TypeJSONPath)))
		r.Get(pg.JSONBPathQueryArrayTZ(jsonTable.Data, pg.TypedVal("$.ts", pg.TypeJSONPath)))
		r.Get(pg.JSONBPathQueryFirstTZ(jsonTable.Data, pg.TypedVal("$.ts", pg.TypeJSONPath)))
		r.Get(pg.JSONScalar(jsonTable.ID))
		r.Get(pg.JSONSerialize(jsonTable.Data, pg.TypeText))
		r.Get(pg.JSONGet(jsonTable.Data, "meta"))
		r.Get(pg.JSONGetText(jsonTable.Data, "title"))
		r.Get(pg.JSONGetIndex(jsonTable.Data, 0))
		r.Get(pg.JSONGetIndexText(jsonTable.Data, 1))
		r.Get(pg.JSONPath(jsonTable.Data, []string{"a", "b"}))
		r.Get(pg.JSONPathText(jsonTable.Data, []string{"a", "b"}))
		r.Get(pg.JSONConcat(jsonTable.Data, pg.TypedVal(`{"k":1}`, pg.TypeJSONB)))
		r.Get(pg.JSONDeleteKey(jsonTable.Data, "temp"))
		r.Get(pg.JSONDeleteIndex(jsonTable.Data, 0))
		r.Get(pg.JSONDeleteKeys(jsonTable.Data, []string{"x", "y"}))
		r.Get(pg.JSONDeletePath(jsonTable.Data, []string{"a", "b"}))
		return struct{}{}
	}).From(jsonTable).Where(deform.And(
		pg.JSONBPathExists(jsonTable.Data, pg.TypedVal("$.active", pg.TypeJSONPath)),
		pg.JSONBPathMatch(jsonTable.Data, pg.TypedVal("$.score > 10", pg.TypeJSONPath)),
		pg.JSONBPathExistsTZ(jsonTable.Data, pg.TypedVal("$.ts", pg.TypeJSONPath)),
		pg.JSONBPathMatchTZ(jsonTable.Data, pg.TypedVal("$.ts > $t", pg.TypeJSONPath)),
		pg.JSONContains(jsonTable.Data, pg.TypedVal(`{"a":1}`, pg.TypeJSONB)),
		pg.JSONContainedBy(jsonTable.Data, pg.TypedVal(`{"a":1,"b":2}`, pg.TypeJSONB)),
		pg.JSONHasKey(jsonTable.Data, "a"),
		pg.JSONHasAnyKey(jsonTable.Data, []string{"a", "b"}),
		pg.JSONHasAllKeys(jsonTable.Data, []string{"a", "b"}),
		pg.JSONPathExistsOp(jsonTable.Data, "$.a"),
		pg.JSONPathMatchOp(jsonTable.Data, "$.a == 1"),
		pg.IsJSON(jsonTable.TextJSON, pg.IsJSONObject(), pg.IsJSONWithUniqueKeys()),
		pg.IsJSON(jsonTable.Name, pg.IsJSONNot(), pg.IsJSONArray()),
	)).ToSQL()
	if err != nil {
		t.Fatalf("JSON ToSQL failed: %v", err)
	}

	for _, needle := range []string{
		`TO_JSON("records"."name")`,
		`TO_JSONB("records"."name")`,
		`JSONB_BUILD_OBJECT(`,
		`JSONB_STRIP_NULLS("records"."data", `,
		`JSON_SERIALIZE("records"."data" RETURNING text)`,
		`"records"."data" -> `,
		`"records"."data" ->> `,
		`::integer)`,
		`"records"."data" #> `,
		`"records"."data" #>> `,
		`"records"."data" @> `,
		`"records"."data" <@ `,
		`"records"."data" ? `,
		`"records"."data" ?| `,
		`"records"."data" ?& `,
		`"records"."data" #- `,
		`"records"."data" @? `,
		`"records"."data" @@ `,
		`"records"."text_json" IS JSON OBJECT WITH UNIQUE KEYS`,
		`"records"."name" IS NOT JSON ARRAY`,
	} {
		if !strings.Contains(sqlStr, needle) {
			t.Fatalf("expected %q in SQL:\n%s", needle, sqlStr)
		}
	}
	if len(args) == 0 {
		t.Fatal("expected bound args")
	}

	// Odd args to JSONBuildObject / JSONBBuildObject must fail
	if _, _, err := b.SelectCol(pg.JSONBuildObject(deform.Val("only_key"))).From(jsonTable).ToSQL(); err == nil {
		t.Fatal("expected odd arg count error in JSONBuildObject")
	}
	if _, _, err := b.SelectCol(pg.JSONBBuildObject(deform.Val("only_key"))).From(jsonTable).ToSQL(); err == nil {
		t.Fatal("expected odd arg count error in JSONBBuildObject")
	}
	// Conflicting IsJSON options must fail
	if _, _, err := b.SelectCol(jsonTable.ID).From(jsonTable).Where(pg.IsJSON(jsonTable.TextJSON, pg.IsJSONObject(), pg.IsJSONArray())).ToSQL(); err == nil {
		t.Fatal("expected conflicting IS JSON item types error")
	}
	if _, _, err := b.SelectCol(jsonTable.ID).From(jsonTable).Where(pg.IsJSON(jsonTable.TextJSON, pg.IsJSONWithUniqueKeys(), pg.IsJSONWithoutUniqueKeys())).ToSQL(); err == nil {
		t.Fatal("expected conflicting IS JSON unique keys error")
	}
}

func TestPG17SQLJSONAndLiteralSafety(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	// Constructors + JSON_EXISTS + JSON_VALUE + JSON_QUERY
	sqlStr, args, err := b.Select(func(r *deform.Row) struct{} {
		r.Get(pg.JSONConstructor(jsonTable.TextJSON, pg.JSONWithUniqueKeys()))
		r.Get(pg.JSONArray(jsonTable.ID, jsonTable.Name, pg.JSONAbsentOnNull(), pg.JSONReturning(pg.TypeJSONB)))
		r.Get(pg.JSONObject(
			pg.JSONKV(pg.TypedVal("id", pg.TypeText), jsonTable.ID),
			pg.JSONKV(deform.Val("name"), jsonTable.Name),
			pg.JSONNullOnNull(),
			pg.JSONWithUniqueKeys(),
			pg.JSONReturning(pg.TypeJSONB),
		))
		r.Get(pg.JSONValue[int64](
			jsonTable.Data,
			"$.items[0].qty ? (@.tag == 'O''Brien' || @.tag == $tag)",
			pg.JSONPassing("tag", "vip"),
			pg.JSONPassing("min", 5),
			pg.JSONReturning(pg.TypeBigInt),
			pg.JSONOnEmpty("DEFAULT", 0),
			pg.JSONOnError("NULL"),
		))
		r.Get(pg.JSONQuery(
			jsonTable.Data,
			"$.items[*]",
			pg.JSONReturning(pg.TypeJSONB),
			pg.JSONWrapper("WITH CONDITIONAL ARRAY"),
			pg.JSONQuotes("OMIT QUOTES"),
			pg.JSONOnEmpty("EMPTY ARRAY"),
			pg.JSONOnError("EMPTY OBJECT"),
		))
		return struct{}{}
	}).From(jsonTable).Where(pg.JSONExists(
		jsonTable.Data,
		"$.items[*] ? (@.price > $min && @.owner == 'O''Reilly')",
		pg.JSONPassing("min", 100),
		pg.JSONOnError("FALSE"),
	)).ToSQL()
	if err != nil {
		t.Fatalf("SQL/JSON ToSQL failed: %v", err)
	}

	for _, needle := range []string{
		`JSON("records"."text_json" WITH UNIQUE KEYS)`,
		`JSON_ARRAY("records"."id", "records"."name" ABSENT ON NULL RETURNING jsonb)`,
		`JSON_OBJECT(($1::text) VALUE "records"."id", $2 VALUE "records"."name" NULL ON NULL WITH UNIQUE KEYS RETURNING jsonb)`,
		`JSON_VALUE("records"."data", '$.items[0].qty ? (@.tag == ''O''''Brien'' || @.tag == $tag)' PASSING $3 AS "tag", $4 AS "min" RETURNING bigint DEFAULT 0 ON EMPTY NULL ON ERROR)`,
		`JSON_QUERY("records"."data", '$.items[*]' RETURNING jsonb WITH CONDITIONAL ARRAY WRAPPER OMIT QUOTES EMPTY ARRAY ON EMPTY EMPTY OBJECT ON ERROR)`,
		`JSON_EXISTS("records"."data", '$.items[*] ? (@.price > $min && @.owner == ''O''''Reilly'')' PASSING $5 AS "min" FALSE ON ERROR)`,
	} {
		if !strings.Contains(sqlStr, needle) {
			t.Fatalf("expected %q in SQL:\n%s", needle, sqlStr)
		}
	}
	if len(args) != 5 || args[2] != "vip" || args[3] != 5 || args[4] != 100 {
		t.Fatalf("unexpected args: %v", args)
	}

	// SQL/JSON DEFAULT literal types (string escape, bool, nil, float)
	defSQL, defArgs, err := b.Select(func(r *deform.Row) struct{} {
		r.Get(pg.JSONValue[string](jsonTable.Data, "$.s", pg.JSONOnEmpty("DEFAULT", "O'Reilly"), pg.JSONOnError("DEFAULT", nil)))
		r.Get(pg.JSONValue[bool](jsonTable.Data, "$.b", pg.JSONReturning(pg.TypeBool), pg.JSONOnEmpty("DEFAULT", true)))
		r.Get(pg.JSONValue[float64](jsonTable.Data, "$.f", pg.JSONReturning(pg.TypeDoublePrecision), pg.JSONOnEmpty("DEFAULT", 3.5)))
		return struct{}{}
	}).From(jsonTable).ToSQL()
	if err != nil {
		t.Fatalf("SQL/JSON DEFAULT literals ToSQL failed: %v", err)
	}
	if len(defArgs) != 0 {
		t.Fatalf("expected 0 bound args for DEFAULT literals, got %v", defArgs)
	}
	for _, needle := range []string{
		`DEFAULT 'O''Reilly' ON EMPTY DEFAULT NULL ON ERROR`,
		`DEFAULT TRUE ON EMPTY`,
		`DEFAULT 3.5 ON EMPTY`,
	} {
		if !strings.Contains(defSQL, needle) {
			t.Fatalf("expected %q in SQL:\n%s", needle, defSQL)
		}
	}

	// Reject NUL, NaN/Inf, and unsupported types in DEFAULT
	for _, bad := range []any{"bad\x00str", math.NaN(), math.Inf(1), []int{1, 2}} {
		if _, _, err := b.SelectCol(pg.JSONValue[string](jsonTable.Data, "$.x", pg.JSONOnEmpty("DEFAULT", bad))).From(jsonTable).ToSQL(); err == nil {
			t.Fatalf("expected DEFAULT rejection for %#v", bad)
		}
	}

	// JSON_TABLE with columns, NESTED PATH, PASSING, BindCol, BindNullCol
	jt := pg.JSONTable(
		"jt",
		jsonTable.Data,
		"$.orders[*] ? (@.total >= $min)",
		pg.JSONPassing("min", 10),
		pg.JTForOrdinality("ord"),
		pg.JTColumn("order_id", pg.TypeBigInt, pg.JTPath("$.id"), pg.JSONOnEmpty("ERROR")),
		pg.JTExistsColumn("has_vip", pg.TypeBool, pg.JTPath("$.vip"), pg.JSONOnError("FALSE")),
		pg.JTNested(
			"$.lines[*]",
			pg.JTColumn("sku", pg.TypeText, pg.JTPath("$.sku"), pg.JSONOnEmpty("NULL")),
		),
		pg.JSONOnError("EMPTY"),
	)
	jtOrd := deform.BindCol[int64]("jt", "ord")
	jtSKU := deform.BindNullCol[string]("jt", "sku")
	jtSQL, jtArgs, err := b.Select2(jtOrd, jtSKU).From(jt).Where(jtOrd.Gt(0)).ToSQL()
	if err != nil {
		t.Fatalf("JSONTable ToSQL failed: %v", err)
	}
	for _, needle := range []string{
		`SELECT "jt"."ord", "jt"."sku" FROM JSON_TABLE("records"."data", '$.orders[*] ? (@.total >= $min)' PASSING $1 AS "min" COLUMNS ("ord" FOR ORDINALITY, "order_id" bigint PATH '$.id' ERROR ON EMPTY, "has_vip" boolean EXISTS PATH '$.vip' FALSE ON ERROR, NESTED PATH '$.lines[*]' COLUMNS ("sku" text PATH '$.sku' NULL ON EMPTY)) EMPTY ON ERROR) AS "jt" WHERE "jt"."ord" > $2`,
	} {
		if !strings.Contains(jtSQL, needle) {
			t.Fatalf("expected %q in SQL:\n%s", needle, jtSQL)
		}
	}
	if len(jtArgs) != 2 || jtArgs[0] != 10 || jtArgs[1] != int64(0) {
		t.Fatalf("unexpected JSONTable args: %v", jtArgs)
	}

	// Dialect error on SQLite for JSON_TABLE
	sq := deform.NewBuilder(sqlite.New())
	if _, _, err := sq.SelectCol(jtOrd).From(jt).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
		t.Fatalf("expected ErrUnsupportedByDialect on SQLite JSON_TABLE, got %v", err)
	}

	// Literal NUL rejection & clause validation errors
	if _, _, err := b.SelectCol(jsonTable.ID).From(jsonTable).Where(pg.JSONExists(jsonTable.Data, "$.a\x00b")).ToSQL(); err == nil {
		t.Fatal("expected NUL rejection in JSONExists path")
	}
	if _, _, err := b.SelectCol(pg.JSONValue[int64](jsonTable.Data, "$.a\x00b")).From(jsonTable).ToSQL(); err == nil {
		t.Fatal("expected NUL rejection in JSONValue path")
	}
	if _, _, err := b.SelectCol(pg.JSONQuery(jsonTable.Data, "$.a\x00b")).From(jsonTable).ToSQL(); err == nil {
		t.Fatal("expected NUL rejection in JSONQuery path")
	}
	if _, _, err := b.SelectCol(jtOrd).From(pg.JSONTable("jt", jsonTable.Data, "$.a\x00b", pg.JTForOrdinality("ord"))).ToSQL(); err == nil {
		t.Fatal("expected NUL rejection in JSONTable path")
	}
	if _, _, err := b.SelectCol(jsonTable.ID).From(jsonTable).Where(pg.JSONExists(jsonTable.Data, "$.a", pg.JSONOnError("EMPTY ARRAY"))).ToSQL(); err == nil {
		t.Fatal("expected invalid ON ERROR mode rejection in JSONExists")
	}
	if _, _, err := b.SelectCol(pg.JSONValue[string](jsonTable.Data, "$.a", pg.JSONOnEmpty("EMPTY ARRAY"))).From(jsonTable).ToSQL(); err == nil {
		t.Fatal("expected invalid ON EMPTY mode rejection in JSONValue")
	}
	if _, _, err := b.SelectCol(pg.JSONQuery(jsonTable.Data, "$.a", pg.JSONWrapper("BOGUS WRAPPER"))).From(jsonTable).ToSQL(); err == nil {
		t.Fatal("expected invalid WRAPPER rejection in JSONQuery")
	}
	if _, _, err := b.SelectCol(pg.JSONQuery(jsonTable.Data, "$.a", pg.JSONQuotes("BOGUS QUOTES"))).From(jsonTable).ToSQL(); err == nil {
		t.Fatal("expected invalid QUOTES rejection in JSONQuery")
	}
	if _, _, err := b.SelectCol(jsonTable.ID).From(jsonTable).Where(pg.JSONExists(jsonTable.Data, "$.a", pg.JSONPassing("bad\x00name", 1))).ToSQL(); err == nil {
		t.Fatal("expected NUL rejection in PASSING varname")
	}
}

func TestJSON_AggregateAwareAndSameOrder(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	aggJSON := pg.JSONBBuildObject(deform.Val("count"), deform.CountAll())
	cntSQL, _, err := b.SelectCol(aggJSON).From(jsonTable).ToCountSQL()
	if err != nil {
		t.Fatalf("ToCountSQL failed: %v", err)
	}
	if !strings.Contains(cntSQL, `FROM (SELECT COUNT(*) FROM "public"."records") AS "_deform_cnt"`) {
		t.Fatalf("expected aggregate subquery wrap for JSONBBuildObject(..., CountAll), got: %s", cntSQL)
	}

	u1 := b.SelectCol(pg.JSONGetText(jsonTable.Data, "k").As("val")).From(jsonTable)
	u2 := b.SelectCol(jsonTable.Name.As("val")).From(jsonTable)
	uSQL, _, err := u1.Union(u2).OrderBy(pg.JSONGetText(jsonTable.Data, "k").Asc()).ToSQL()
	if err != nil {
		t.Fatalf("Union OrderBy failed: %v", err)
	}
	if !strings.Contains(uSQL, `ORDER BY "val" ASC`) {
		t.Fatalf("expected compound ORDER BY rewrite to \"val\", got: %s", uSQL)
	}

	// Caller slice mutation after query construction must not affect compiled args
	path := []string{"a", "b"}
	keys := []string{"x", "y"}
	q := b.Select(func(r *deform.Row) struct{} {
		r.Get(pg.JSONPath(jsonTable.Data, path))
		r.Get(pg.JSONPathText(jsonTable.Data, path))
		r.Get(pg.JSONDeleteKeys(jsonTable.Data, keys))
		r.Get(pg.JSONDeletePath(jsonTable.Data, path))
		return struct{}{}
	}).From(jsonTable).Where(deform.And(
		pg.JSONHasAnyKey(jsonTable.Data, keys),
		pg.JSONHasAllKeys(jsonTable.Data, keys),
	))
	path[0] = "MUTATED"
	keys[0] = "MUTATED"
	_, args, err := q.ToSQL()
	if err != nil {
		t.Fatalf("ToSQL failed: %v", err)
	}
	for i, a := range args {
		arr, ok := a.(pg.Array[string])
		if !ok {
			t.Fatalf("arg %d expected pg.Array[string], got %T", i, a)
		}
		if arr[0] == "MUTATED" {
			t.Fatalf("arg %d was mutated via caller slice aliasing: %v", i, arr)
		}
	}
}
