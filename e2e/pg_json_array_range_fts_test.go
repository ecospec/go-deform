package e2e

import (
	"database/sql"
	"encoding/json"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ast"
	"github.com/ecospec/go-deform/pg"
)

var pgComplexTable = deform.NewTable(struct {
	deform.Meta `table:"pg_complex_docs" schema:"deform_pg_ext"`
	ID          deform.Col[int64]                `db:"id,pk,auto"`
	Name        deform.Col[string]               `db:"name"`
	JRaw        deform.Col[pg.RawJSON]           `db:"jraw"`
	JB          deform.Col[pg.RawJSON]           `db:"jb"`
	TxtJSON     deform.Col[string]               `db:"txt_json"`
	Tags        deform.Col[pg.Array[string]]     `db:"tags"`
	Nums        deform.Col[pg.Array[int32]]      `db:"nums"`
	Span        deform.Col[pg.Range[int32]]      `db:"span"`
	MultiSpan   deform.Col[pg.Multirange[int32]] `db:"multi_span"`
	Body        deform.Col[string]               `db:"body"`
	TSV         deform.Col[pg.TSVector]          `db:"tsv"`
	IP          deform.Col[pg.Inet]              `db:"ip"`
	Net         deform.Col[pg.CIDR]              `db:"net"`
	Mac         deform.Col[pg.MacAddr]           `db:"mac"`
	Pt          deform.Col[pg.Point]             `db:"pt"`
	Bx          deform.Col[pg.Box]               `db:"bx"`
	Circ        deform.Col[pg.Circle]            `db:"circ"`
	XMLDoc      deform.Col[pg.XML]               `db:"xml_doc"`
}{})

func setupPGComplexTable(t *testing.T, env *PGTargetEnv) {
	t.Helper()
	env.CleanupDropTable(t, PGExtSchema+".pg_complex_docs")
	env.ExecDDL(t,
		`DROP TABLE IF EXISTS "deform_pg_ext"."pg_complex_docs"`,
		`CREATE TABLE "deform_pg_ext"."pg_complex_docs" (
			id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
			name TEXT NOT NULL,
			jraw JSON NOT NULL,
			jb JSONB NOT NULL,
			txt_json TEXT NOT NULL,
			tags TEXT[] NOT NULL,
			nums INT4[] NOT NULL,
			span INT4RANGE NOT NULL,
			multi_span INT4MULTIRANGE NOT NULL,
			body TEXT NOT NULL,
			tsv TSVECTOR NOT NULL,
			ip INET NOT NULL,
			net CIDR NOT NULL,
			mac MACADDR NOT NULL,
			pt POINT NOT NULL,
			bx BOX NOT NULL,
			circ CIRCLE NOT NULL,
			xml_doc XML NOT NULL
		)`,
	)

	ip1, _ := pg.ParseInet("192.168.1.10/24")
	ip2, _ := pg.ParseInet("10.0.5.1/16")
	net1, _ := pg.ParseCIDR("192.168.1.0/24")
	net2, _ := pg.ParseCIDR("10.0.0.0/8")
	mac1, _ := pg.ParseMacAddr("08:00:2b:01:02:03")
	mac2, _ := pg.ParseMacAddr("aa:bb:cc:dd:ee:ff")

	type seed struct {
		Name      string
		JRaw      pg.RawJSON
		JB        pg.RawJSON
		TxtJSON   string
		Tags      pg.Array[string]
		Nums      pg.Array[int32]
		Span      pg.Range[int32]
		MultiSpan pg.Multirange[int32]
		Body      string
		IP        pg.Inet
		Net       pg.CIDR
		Mac       pg.MacAddr
		Pt        pg.Point
		Bx        pg.Box
		Circ      pg.Circle
		XMLDoc    pg.XML
	}

	seeds := []seed{
		{
			Name: "alpha",
			JRaw: pg.RawJSON(`{"a":1,"b":null,"arr":[10,20]}`),
			JB: pg.RawJSON(`{
				"owner": "O'Reilly",
				"tier": "gold",
				"items": [
					{"sku": "S1", "qty": 2, "price": 150, "vip": true},
					{"sku": "S2", "qty": 5, "price": 50, "vip": false}
				],
				"nested": {"k": "v", "empty": null}
			}`),
			TxtJSON:   `{"x":1,"y":2}`,
			Tags:      pg.Array[string]{"go", "postgres", "sql"},
			Nums:      pg.Array[int32]{30, 10, 20},
			Span:      pg.NewRange[int32](1, 10, true, false),
			MultiSpan: pg.Multirange[int32]{pg.NewRange[int32](1, 5, true, false), pg.NewRange[int32](10, 15, true, false)},
			Body:      "PostgreSQL JSON table full text search engine",
			IP:        ip1,
			Net:       net1,
			Mac:       mac1,
			Pt:        pg.NewPoint(2, 3),
			Bx:        pg.NewBox(pg.NewPoint(10, 10), pg.NewPoint(0, 0)),
			Circ:      pg.NewCircle(pg.NewPoint(0, 0), 5),
			XMLDoc:    pg.XML(`<books><book id="1"><title>PG17</title></book><book id="2"><title>PG18</title></book></books>`),
		},
		{
			Name:      "beta",
			JRaw:      pg.RawJSON(`[1,2,3]`),
			JB:        pg.RawJSON(`{"owner":"Alice","tier":"silver","items":[{"sku":"S3","qty":1,"price":20,"vip":false}]}`),
			TxtJSON:   `{"a":1,"a":2}`,
			Tags:      pg.Array[string]{"rust", "wasm"},
			Nums:      pg.Array[int32]{},
			Span:      pg.NewRange[int32](10, 25, true, false),
			MultiSpan: pg.Multirange[int32]{pg.NewRange[int32](20, 30, true, false)},
			Body:      "Distributed transaction isolation and lock management",
			IP:        ip2,
			Net:       net2,
			Mac:       mac2,
			Pt:        pg.NewPoint(20, 20),
			Bx:        pg.NewBox(pg.NewPoint(25, 25), pg.NewPoint(15, 15)),
			Circ:      pg.NewCircle(pg.NewPoint(20, 20), 2),
			XMLDoc:    pg.XML(`<books><book id="3"><title>Go</title></book></books>`),
		},
	}

	for _, s := range seeds {
		if _, err := env.Client.Insert(pgComplexTable).
			Set(pgComplexTable.Name, s.Name).
			Set(pgComplexTable.JRaw, s.JRaw).
			Set(pgComplexTable.JB, s.JB).
			Set(pgComplexTable.TxtJSON, s.TxtJSON).
			Set(pgComplexTable.Tags, s.Tags).
			Set(pgComplexTable.Nums, s.Nums).
			Set(pgComplexTable.Span, s.Span).
			Set(pgComplexTable.MultiSpan, s.MultiSpan).
			Set(pgComplexTable.Body, s.Body).
			SetExpr(pgComplexTable.TSV, pg.ToTSVector(deform.Val(s.Body))).
			Set(pgComplexTable.IP, s.IP).
			Set(pgComplexTable.Net, s.Net).
			Set(pgComplexTable.Mac, s.Mac).
			Set(pgComplexTable.Pt, s.Pt).
			Set(pgComplexTable.Bx, s.Bx).
			Set(pgComplexTable.Circ, s.Circ).
			Set(pgComplexTable.XMLDoc, s.XMLDoc).
			Exec(t.Context()); err != nil {
			t.Fatalf("seed pg_complex_docs failed: %v", err)
		}
	}
}

func TestPG17_18_JSONAndSQLJSON(t *testing.T) {
	forEachPG1718Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		setupPGComplexTable(t, env)

		// 1. Classic JSON/JSONB functions & operators.
		type jRes struct {
			ToJV       pg.RawJSON
			ToJBV      pg.RawJSON
			ArrToJ     pg.RawJSON
			RowToJ     pg.RawJSON
			BuildArr   pg.RawJSON
			BBuildArr  pg.RawJSON
			BuildObj   pg.RawJSON
			BBuildObj  pg.RawJSON
			ObjFromArr pg.RawJSON
			BObj       pg.RawJSON
			ArrLen     int64
			BArrLen    int64
			TypeOfV    string
			BTypeOfV   string
			StripV     pg.RawJSON
			BStripV    pg.RawJSON
			SetV       pg.RawJSON
			SetLaxV    pg.RawJSON
			InsertV    pg.RawJSON
			PrettyV    string
			ExtPath    pg.RawJSON
			BExtPath   pg.RawJSON
			ExtText    string
			BExtText   string
			PathExists bool
			PathMatch  bool
			PathQArr   pg.RawJSON
			PathQFirst pg.RawJSON
			ScalarV    pg.RawJSON
			SerialV    string
			GetTier    string
			GetItem0   pg.RawJSON
			PathOwner  string
			ConcatV    pg.RawJSON
			DelTier    pg.RawJSON
			DelPath    pg.RawJSON
			IsJObj     bool
			IsJUniq    bool
		}

		res, err := env.Client.Select(func(r *deform.Row) jRes {
			return jRes{
				ToJV:       r.Get(pg.ToJSON(pgComplexTable.Name)),
				ToJBV:      r.Get(pg.ToJSONB(pgComplexTable.Name)),
				ArrToJ:     r.Get(pg.ArrayToJSON(pgComplexTable.Tags)),
				RowToJ:     r.Get(pg.RowToJSON(pg.Row(pgComplexTable.ID, pgComplexTable.Name))),
				BuildArr:   r.Get(pg.JSONBuildArray(pg.TypedVal(int32(1), pg.TypeInt), pg.TypedVal("x", pg.TypeText))),
				BBuildArr:  r.Get(pg.JSONBBuildArray(pg.TypedVal(int32(1), pg.TypeInt), pg.TypedVal("x", pg.TypeText))),
				BuildObj:   r.Get(pg.JSONBuildObject(pg.TypedVal("k", pg.TypeText), pgComplexTable.Name)),
				BBuildObj:  r.Get(pg.JSONBBuildObject(pg.TypedVal("k", pg.TypeText), pgComplexTable.Name)),
				ObjFromArr: r.Get(pg.JSONObjectFromArray(pg.ArrayLiteral[string](pg.TypedVal("a", pg.TypeText), pg.TypedVal("1", pg.TypeText)))),
				BObj:       r.Get(pg.JSONBObject(pg.ArrayLiteral[string](pg.TypedVal("b", pg.TypeText), pg.TypedVal("2", pg.TypeText)))),
				ArrLen:     r.Get(pg.JSONArrayLength(pg.JSONGet(pgComplexTable.JRaw, "arr"))),
				BArrLen:    r.Get(pg.JSONBArrayLength(pg.JSONGet(pgComplexTable.JB, "items"))),
				TypeOfV:    r.Get(pg.JSONTypeof(pgComplexTable.JRaw)),
				BTypeOfV:   r.Get(pg.JSONBTypeof(pgComplexTable.JB)),
				StripV:     r.Get(pg.JSONStripNulls(pgComplexTable.JRaw)),
				BStripV:    r.Get(pg.JSONBStripNulls(pg.JSONGet(pgComplexTable.JB, "nested"))),
				SetV:       r.Get(pg.JSONBSet(pgComplexTable.JB, pg.ArrayLiteral[string](pg.TypedVal("tier", pg.TypeText)), pg.ToJSONB(pg.TypedVal("platinum", pg.TypeText)))),
				SetLaxV:    r.Get(pg.JSONBSetLax(pgComplexTable.JB, pg.ArrayLiteral[string](pg.TypedVal("opt", pg.TypeText)), pg.Cast[pg.RawJSON](deform.Raw[pg.RawJSON]("NULL"), pg.TypeJSONB), pg.TypedVal(true, pg.TypeBool), pg.TypedVal("delete_key", pg.TypeText))),
				InsertV:    r.Get(pg.JSONBInsert(pgComplexTable.JB, pg.ArrayLiteral[string](pg.TypedVal("items", pg.TypeText), pg.TypedVal("0", pg.TypeText)), pg.Cast[pg.RawJSON](deform.Val(`{"sku":"S0","qty":1,"price":10,"vip":false}`), pg.TypeJSONB))),
				PrettyV:    r.Get(pg.JSONBPretty(pg.JSONGet(pgComplexTable.JB, "nested"))),
				ExtPath:    r.Get(pg.JSONExtractPath(pgComplexTable.JRaw, pg.TypedVal("arr", pg.TypeText), pg.TypedVal("0", pg.TypeText))),
				BExtPath:   r.Get(pg.JSONBExtractPath(pgComplexTable.JB, pg.TypedVal("nested", pg.TypeText), pg.TypedVal("k", pg.TypeText))),
				ExtText:    r.Get(pg.JSONExtractPathText(pgComplexTable.JRaw, pg.TypedVal("a", pg.TypeText))),
				BExtText:   r.Get(pg.JSONBExtractPathText(pgComplexTable.JB, pg.TypedVal("nested", pg.TypeText), pg.TypedVal("k", pg.TypeText))),
				PathExists: r.Get(asBoolExpr(pg.JSONBPathExists(pgComplexTable.JB, pg.TypedVal("$.items[*] ? (@.price > 100)", pg.TypeJSONPath)))),
				PathMatch:  r.Get(asBoolExpr(pg.JSONBPathMatch(pgComplexTable.JB, pg.TypedVal("$.items[0].vip == true", pg.TypeJSONPath)))),
				PathQArr:   r.Get(pg.JSONBPathQueryArray(pgComplexTable.JB, pg.TypedVal("$.items[*].sku", pg.TypeJSONPath))),
				PathQFirst: r.Get(pg.JSONBPathQueryFirst(pgComplexTable.JB, pg.TypedVal("$.items[*].sku", pg.TypeJSONPath))),
				ScalarV:    r.Get(pg.JSONScalar(pgComplexTable.ID)),
				SerialV:    r.Get(pg.JSONSerialize(pg.JSONBBuildObject(pg.TypedVal("x", pg.TypeText), pg.TypedVal(int32(1), pg.TypeInt)), pg.TypeText)),
				GetTier:    r.Get(pg.JSONGetText(pgComplexTable.JB, "tier")),
				GetItem0:   r.Get(pg.JSONGetIndex(pg.JSONGet(pgComplexTable.JB, "items"), 0)),
				PathOwner:  r.Get(pg.JSONPathText(pgComplexTable.JB, []string{"owner"})),
				ConcatV:    r.Get(pg.JSONConcat(pg.JSONGet(pgComplexTable.JB, "nested"), pg.Cast[pg.RawJSON](deform.Val(`{"extra":1}`), pg.TypeJSONB))),
				DelTier:    r.Get(pg.JSONDeleteKey(pgComplexTable.JB, "tier")),
				DelPath:    r.Get(pg.JSONDeletePath(pgComplexTable.JB, []string{"nested", "empty"})),
				IsJObj:     r.Get(asBoolExpr(pg.IsJSON(pgComplexTable.TxtJSON, pg.IsJSONObject()))),
				IsJUniq:    r.Get(asBoolExpr(pg.IsJSON(pgComplexTable.TxtJSON, pg.IsJSONWithUniqueKeys()))),
			}
		}).
			From(pgComplexTable).
			Where(
				pgComplexTable.Name.Eq("alpha"),
				pg.JSONContains(pgComplexTable.JB, pg.Cast[pg.RawJSON](deform.Val(`{"tier":"gold"}`), pg.TypeJSONB)),
				pg.JSONContainedBy(pg.JSONGet(pgComplexTable.JB, "nested"), pg.Cast[pg.RawJSON](deform.Val(`{"k":"v","empty":null,"extra":9}`), pg.TypeJSONB)),
				pg.JSONHasKey(pgComplexTable.JB, "owner"),
				pg.JSONHasAnyKey(pgComplexTable.JB, []string{"missing", "tier"}),
				pg.JSONHasAllKeys(pgComplexTable.JB, []string{"owner", "tier"}),
				pg.JSONPathExistsOp(pgComplexTable.JB, "$.items[*] ? (@.vip == true)"),
				pg.JSONPathMatchOp(pgComplexTable.JB, "$.items[0].price == 150"),
			).
			One(ctx)
		if err != nil {
			t.Fatalf("Classic JSON/JSONB query failed: %v", err)
		}
		if res.ArrLen != 2 || res.BArrLen != 2 || res.TypeOfV != "object" || res.BTypeOfV != "object" {
			t.Fatalf("JSON len/typeof mismatch: %+v", res)
		}
		if res.ExtText != "1" || res.BExtText != "v" || !res.PathExists || !res.PathMatch || res.GetTier != "gold" || res.PathOwner != "O'Reilly" {
			t.Fatalf("JSON path/get mismatch: %+v", res)
		}
		if !res.IsJObj || !res.IsJUniq || !strings.Contains(string(res.SetV), `"platinum"`) || strings.Contains(string(res.DelTier), `"tier"`) {
			t.Fatalf("IsJSON/Set/Delete mismatch: %+v", res)
		}

		// Beta row has duplicate key `{"a":1,"a":2}` -> IS JSON WITHOUT UNIQUE KEYS vs NOT IS JSON WITH UNIQUE KEYS.
		dupUnique, err := env.Client.SelectCol(asBoolExpr(pg.IsJSON(pgComplexTable.TxtJSON, pg.IsJSONNot(), pg.IsJSONWithUniqueKeys()))).
			From(pgComplexTable).
			Where(pgComplexTable.Name.Eq("beta")).
			One(ctx)
		if err != nil || !dupUnique {
			t.Fatalf("IsJSONNot WithUniqueKeys = (%v, %v), want true", dupUnique, err)
		}

		// Set-returning JSONB functions: JSONBObjectKeys, JSONBArrayElementsText, JSONBEachText via FuncTable.
		keys, err := env.Client.SelectCol(pg.JSONBObjectKeys(pg.JSONGet(pgComplexTable.JB, "nested"))).
			From(pgComplexTable).
			Where(pgComplexTable.Name.Eq("alpha")).
			All(ctx)
		if err != nil || len(keys) != 2 {
			t.Fatalf("JSONBObjectKeys = (%v, %v), want 2 keys", keys, err)
		}

		eachSrc := pg.FuncTable("je", []string{"key", "value"}, pg.JSONBEachText(pg.JSONGet(pgComplexTable.JB, "nested")))
		jeKey := deform.BindCol[string]("je", "key")
		jeVal := deform.BindNullCol[string]("je", "value")
		eachRows, err := env.Client.Select(func(r *deform.Row) [2]string {
			v := "<null>"
			if nv := r.GetNull(jeVal); nv.Valid {
				v = nv.V
			}
			return [2]string{r.Get(jeKey), v}
		}).
			From(pgComplexTable).
			CrossJoinLateral(eachSrc).
			Where(pgComplexTable.Name.Eq("alpha")).
			OrderBy(jeKey.Asc()).
			All(ctx)
		if err != nil || len(eachRows) != 2 || eachRows[0] != [2]string{"empty", "<null>"} || eachRows[1] != [2]string{"k", "v"} {
			t.Fatalf("JSONBEachText = (%v, %v)", eachRows, err)
		}

		// 2. PG17 SQL/JSON functions: JSON(...), JSON_ARRAY(...), JSON_OBJECT(...), JSON_EXISTS, JSON_QUERY, JSON_VALUE, JSON_TABLE.
		type sqlJSONRes struct {
			JCons  pg.RawJSON
			JArr   pg.RawJSON
			JObj   pg.RawJSON
			JEx    bool
			JVal   int64
			JQ     pg.RawJSON
			JQText string
		}
		sj, err := env.Client.Select(func(r *deform.Row) sqlJSONRes {
			return sqlJSONRes{
				JCons:  r.Get(pg.JSONConstructor(pgComplexTable.TxtJSON, pg.JSONWithUniqueKeys())),
				JArr:   r.Get(pg.JSONArray(pgComplexTable.ID, pgComplexTable.Name, pg.JSONAbsentOnNull(), pg.JSONReturning(pg.TypeJSONB))),
				JObj:   r.Get(pg.JSONObject(pg.JSONKV(pg.TypedVal("id", pg.TypeText), pgComplexTable.ID), pg.JSONKV(pg.TypedVal("owner", pg.TypeText), pg.JSONGetText(pgComplexTable.JB, "owner")), pg.JSONWithUniqueKeys(), pg.JSONReturning(pg.TypeJSONB))),
				JEx:    r.Get(asBoolExpr(pg.JSONExists(pgComplexTable.JB, `$ ? (@.owner == "O'Reilly" && @.items[*].price >= $min)`, pg.JSONPassing("min", pg.TypedVal(int32(100), pg.TypeInt)), pg.JSONOnError("FALSE")))),
				JVal:   r.Get(pg.JSONValue[int64](pgComplexTable.JB, `$.items[0].price`, pg.JSONReturning(pg.TypeBigInt), pg.JSONOnEmpty("DEFAULT", 0), pg.JSONOnError("NULL"))),
				JQ:     r.Get(pg.JSONQuery(pgComplexTable.JB, `$.items[*].sku`, pg.JSONReturning(pg.TypeJSONB), pg.JSONWrapper("WITH CONDITIONAL ARRAY"), pg.JSONOnEmpty("EMPTY ARRAY"))),
				JQText: r.Get(pg.JSONQueryAs[string](pgComplexTable.JB, `$.items[0].sku`, pg.JSONReturning(pg.TypeText), pg.JSONQuotes("OMIT"))),
			}
		}).
			From(pgComplexTable).
			Where(
				pgComplexTable.Name.Eq("alpha"),
				pg.JSONExists(pgComplexTable.JB, `$.items[*] ? (@.price > $min)`, pg.JSONPassing("min", pg.TypedVal(int32(100), pg.TypeInt)), pg.JSONOnError("FALSE")),
			).
			One(ctx)
		if err != nil {
			t.Fatalf("PG17 SQL/JSON failed: %v", err)
		}
		if sj.JVal != 150 || sj.JQText != "S1" {
			t.Fatalf("PG17 SQL/JSON scalar mismatch: %+v", sj)
		}
		var skus []string
		if err := json.Unmarshal(sj.JQ, &skus); err != nil || !reflect.DeepEqual(skus, []string{"S1", "S2"}) {
			t.Fatalf("JSON_QUERY skus = %s (%v)", sj.JQ, err)
		}

		// JSON_TABLE with PASSING, FOR ORDINALITY, EXISTS PATH, NESTED PATH, BindCol, BindNullCol.
		jt := pg.JSONTable(
			"jt",
			pgComplexTable.JB,
			`$.items[*] ? (@.price >= $min)`,
			pg.JSONPassing("min", pg.TypedVal(int32(40), pg.TypeInt)),
			pg.JTForOrdinality("ord"),
			pg.JTColumn("sku", pg.TypeText, pg.JTPath("$.sku"), pg.JSONOnEmpty("ERROR")),
			pg.JTColumn("qty", pg.TypeInt, pg.JTPath("$.qty"), pg.JSONOnEmpty("DEFAULT", 0)),
			pg.JTExistsColumn("is_vip", pg.TypeBool, pg.JTPath("$.vip"), pg.JSONOnError("FALSE")),
			pg.JSONOnError("EMPTY"),
		)
		jtOrd := deform.BindCol[int64]("jt", "ord")
		jtSKU := deform.BindCol[string]("jt", "sku")
		jtQty := deform.BindCol[int32]("jt", "qty")
		jtVIP := deform.BindCol[bool]("jt", "is_vip")
		type jtRow struct {
			Ord   int64
			SKU   string
			Qty   int32
			IsVIP bool
		}
		jtRows, err := env.Client.Select(func(r *deform.Row) jtRow {
			return jtRow{Ord: r.Get(jtOrd), SKU: r.Get(jtSKU), Qty: r.Get(jtQty), IsVIP: r.Get(jtVIP)}
		}).
			From(pgComplexTable).
			CrossJoinLateral(jt).
			Where(pgComplexTable.Name.Eq("alpha")).
			OrderBy(jtOrd.Asc()).
			All(ctx)
		if err != nil {
			t.Fatalf("JSON_TABLE failed: %v", err)
		}
		wantJT := []jtRow{
			{Ord: 1, SKU: "S1", Qty: 2, IsVIP: true},
			{Ord: 2, SKU: "S2", Qty: 5, IsVIP: true}, // EXISTS PATH checks if $.vip path exists on item
		}
		if !reflect.DeepEqual(jtRows, wantJT) {
			t.Fatalf("JSON_TABLE = %+v, want %+v", jtRows, wantJT)
		}

		// JSON_TABLE with NESTED PATH.
		jtNested := pg.JSONTable(
			"jtn",
			pg.Cast[pg.RawJSON](deform.Val(`{"dept":"eng","members":[{"name":"Ada"},{"name":"Linus"}]}`), pg.TypeJSONB),
			`$`,
			pg.JTColumn("dept", pg.TypeText, pg.JTPath("$.dept")),
			pg.JTNested(`$.members[*]`,
				pg.JTForOrdinality("m_ord"),
				pg.JTColumn("member_name", pg.TypeText, pg.JTPath("$.name")),
			),
		)
		jtnDept := deform.BindCol[string]("jtn", "dept")
		jtnOrd := deform.BindCol[int64]("jtn", "m_ord")
		jtnName := deform.BindCol[string]("jtn", "member_name")
		nestedRows, err := env.Client.Select(func(r *deform.Row) [3]any {
			return [3]any{r.Get(jtnDept), r.Get(jtnOrd), r.Get(jtnName)}
		}).From(jtNested).OrderBy(jtnOrd.Asc()).All(ctx)
		if err != nil || len(nestedRows) != 2 || nestedRows[0][2] != "Ada" || nestedRows[1][2] != "Linus" {
			t.Fatalf("JSON_TABLE NESTED = (%v, %v)", nestedRows, err)
		}
	})
}

func TestPG17_18_Arrays(t *testing.T) {
	forEachPG1718Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		setupPGComplexTable(t, env)

		type arrRes struct {
			Appended  pg.Array[int32]
			Prepended pg.Array[int32]
			CatV      pg.Array[int32]
			DimsV     string
			FillV     pg.Array[string]
			LenV      int64
			LowerV    int64
			UpperV    int64
			NDimsV    int64
			PosV      int64
			Positions pg.Array[int64]
			Removed   pg.Array[int32]
			Replaced  pg.Array[int32]
			Sampled   pg.Array[int32]
			Shuffled  pg.Array[int32]
			Joined    string
			CardV     int64
			SplitArr  pg.Array[string]
			Trimmed   pg.Array[int32]
			ConcatOp  pg.Array[int32]
			At1       int32
			Slice12   pg.Array[int32]
			EmptyLen  sql.Null[int64]
		}
		res, err := env.Client.Select(func(r *deform.Row) arrRes {
			arr12 := pg.ArrayLiteral[int32](pg.TypedVal(int32(10), pg.TypeInt), pg.TypedVal(int32(20), pg.TypeInt))
			return arrRes{
				Appended:  r.Get(pg.ArrayAppend(pgComplexTable.Nums, pg.TypedVal(int32(40), pg.TypeInt))),
				Prepended: r.Get(pg.ArrayPrepend(pg.TypedVal(int32(5), pg.TypeInt), pgComplexTable.Nums)),
				CatV:      r.Get(pg.ArrayCat(pgComplexTable.Nums, arr12)),
				DimsV:     r.Get(pg.ArrayDims(pgComplexTable.Nums)),
				FillV:     r.Get(pg.ArrayFill(pg.TypedVal("x", pg.TypeText), pg.ArrayLiteral[int32](pg.TypedVal(int32(3), pg.TypeInt)))),
				LenV:      r.Get(pg.ArrayLength(pgComplexTable.Nums, deform.Val(int32(1)))),
				LowerV:    r.Get(pg.ArrayLower(pgComplexTable.Nums, deform.Val(int32(1)))),
				UpperV:    r.Get(pg.ArrayUpper(pgComplexTable.Nums, deform.Val(int32(1)))),
				NDimsV:    r.Get(pg.ArrayNDims(pgComplexTable.Nums)),
				PosV:      r.Get(pg.ArrayPosition(pgComplexTable.Nums, pg.TypedVal(int32(10), pg.TypeInt))),
				Positions: r.Get(pg.ArrayPositions(pgComplexTable.Nums, pg.TypedVal(int32(10), pg.TypeInt))),
				Removed:   r.Get(pg.ArrayRemove(pgComplexTable.Nums, pg.TypedVal(int32(10), pg.TypeInt))),
				Replaced:  r.Get(pg.ArrayReplace(pgComplexTable.Nums, pg.TypedVal(int32(10), pg.TypeInt), pg.TypedVal(int32(99), pg.TypeInt))),
				Sampled:   r.Get(pg.ArraySample(pgComplexTable.Nums, deform.Val(int32(2)))),
				Shuffled:  r.Get(pg.ArrayShuffle(pgComplexTable.Nums)),
				Joined:    r.Get(pg.ArrayToString(pgComplexTable.Tags, deform.Val("|"))),
				CardV:     r.Get(pg.Cardinality(pgComplexTable.Nums)),
				SplitArr:  r.Get(pg.StringToArray(pg.TypedVal("a,b,c", pg.TypeText), deform.Val(","))),
				Trimmed:   r.Get(pg.TrimArray(pgComplexTable.Nums, deform.Val(int32(1)))),
				ConcatOp:  r.Get(pg.ArrayConcat(pgComplexTable.Nums, arr12)),
				At1:       r.Get(pg.ArrayAt(pgComplexTable.Nums, deform.Val(1))),
				Slice12:   r.Get(pg.ArraySlice(pgComplexTable.Nums, deform.Val(1), deform.Val(2))),
				EmptyLen:  r.GetNull(pg.ArrayLength(pg.Cast[pg.Array[int32]](pg.ArrayLiteral[int32](), pg.ArrayType(pg.TypeInt)), deform.Val(int32(1)))),
			}
		}).
			From(pgComplexTable).
			Where(
				pgComplexTable.Name.Eq("alpha"),
				pg.ArrayContains(pgComplexTable.Tags, pg.ArrayLiteral[string](pg.TypedVal("go", pg.TypeText), pg.TypedVal("sql", pg.TypeText))),
				pg.ArrayContained(pg.ArrayLiteral[string](pg.TypedVal("go", pg.TypeText)), pgComplexTable.Tags),
				pg.ArrayOverlaps(pgComplexTable.Tags, pg.ArrayLiteral[string](pg.TypedVal("rust", pg.TypeText), pg.TypedVal("postgres", pg.TypeText))),
				pg.EqAnyArray(pg.TypedVal("go", pg.TypeText), pgComplexTable.Tags),
				pg.NeqAllArray(pg.TypedVal("python", pg.TypeText), pgComplexTable.Tags),
				pg.OpAnySub("=", pgComplexTable.Name, deform.SelectCol(pgComplexTable.Name).From(pgComplexTable).Where(pgComplexTable.Name.Eq("alpha"))),
			).
			One(ctx)
		if err != nil {
			t.Fatalf("Array functions/operators failed: %v", err)
		}
		if !reflect.DeepEqual(res.Appended, pg.Array[int32]{30, 10, 20, 40}) ||
			!reflect.DeepEqual(res.Prepended, pg.Array[int32]{5, 30, 10, 20}) ||
			!reflect.DeepEqual(res.Removed, pg.Array[int32]{30, 20}) ||
			!reflect.DeepEqual(res.Replaced, pg.Array[int32]{30, 99, 20}) ||
			!reflect.DeepEqual(res.Trimmed, pg.Array[int32]{30, 10}) ||
			!reflect.DeepEqual(res.Slice12, pg.Array[int32]{30, 10}) {
			t.Fatalf("array mutation mismatch: %+v", res)
		}
		if res.DimsV != "[1:3]" || res.LenV != 3 || res.LowerV != 1 || res.UpperV != 3 || res.NDimsV != 1 ||
			res.PosV != 2 || !reflect.DeepEqual(res.Positions, pg.Array[int64]{2}) || res.Joined != "go|postgres|sql" ||
			res.CardV != 3 || res.At1 != 30 || res.EmptyLen.Valid || len(res.Sampled) != 2 || len(res.Shuffled) != 3 ||
			!reflect.DeepEqual(res.SplitArr, pg.Array[string]{"a", "b", "c"}) {
			t.Fatalf("array metadata/slice mismatch: %+v", res)
		}
		// STRING_TO_ARRAY with null_string produces NULL elements, which require pg.Array[*string].
		splitNulls, err := env.Client.SelectCol(deform.Raw[pg.Array[*string]]("STRING_TO_ARRAY('a,b,,c', ',', '')")).One(ctx)
		if err != nil || len(splitNulls) != 4 || splitNulls[2] != nil || *splitNulls[3] != "c" {
			t.Fatalf("STRING_TO_ARRAY nullable elements = (%#v, %v)", splitNulls, err)
		}

		// UnnestTable & UnnestWithOrdinality.
		ut := pg.UnnestWithOrdinality("ut", "tag", "ord", pgComplexTable.Tags)
		utTag := deform.BindCol[string]("ut", "tag")
		utOrd := deform.BindCol[int64]("ut", "ord")
		unRows, err := env.Client.Select(func(r *deform.Row) [2]any {
			return [2]any{r.Get(utOrd), r.Get(utTag)}
		}).
			From(pgComplexTable).
			CrossJoinLateral(ut).
			Where(pgComplexTable.Name.Eq("alpha")).
			OrderBy(utOrd.Asc()).
			All(ctx)
		if err != nil || len(unRows) != 3 || unRows[1][1] != "postgres" {
			t.Fatalf("UnnestWithOrdinality = (%v, %v)", unRows, err)
		}

		// PG18 array_sort.
		if env.MajorVersion >= 18 {
			sorted, err := env.Client.SelectCol(pg.ArraySort(pgComplexTable.Nums)).
				From(pgComplexTable).
				Where(pgComplexTable.Name.Eq("alpha")).
				One(ctx)
			if err != nil || !reflect.DeepEqual(sorted, pg.Array[int32]{10, 20, 30}) {
				t.Fatalf("PG18 ArraySort = (%v, %v), want [10 20 30]", sorted, err)
			}
			sortedDesc, err := env.Client.SelectCol(pg.ArraySort(pgComplexTable.Nums, deform.Val(true))).
				From(pgComplexTable).
				Where(pgComplexTable.Name.Eq("alpha")).
				One(ctx)
			if err != nil || !reflect.DeepEqual(sortedDesc, pg.Array[int32]{30, 20, 10}) {
				t.Fatalf("PG18 ArraySort desc = (%v, %v), want [30 20 10]", sortedDesc, err)
			}
		}
	})
}

func TestPG17_18_RangesAndMultiranges(t *testing.T) {
	forEachPG1718Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		setupPGComplexTable(t, env)

		type rngRes struct {
			LowerV   int32
			UpperV   int32
			IsEmptyB bool
			LowerInc bool
			UpperInc bool
			LowerInf bool
			UpperInf bool
			Merged   pg.Range[int32]
			MergedMR pg.Range[int32]
			MultiR   pg.Multirange[int32]
			UnionV   pg.Range[int32]
			InterV   pg.Range[int32]
			DiffV    pg.Range[int32]
			R8       pg.Range[int64]
			RNum     pg.Range[pg.Numeric]
			RTS      pg.Range[time.Time]
			RTSTZ    pg.Range[time.Time]
			RDate    pg.Range[pg.Date]
			MR8      pg.Multirange[int64]
		}
		t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		t1 := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
		d0 := pg.NewDate(2026, 1, 1)
		d1 := pg.NewDate(2026, 1, 10)

		rOther := pg.Int4Range(pg.TypedVal(int32(5), pg.TypeInt), pg.TypedVal(int32(15), pg.TypeInt), "[)")
		rLeft := pg.Int4Range(pg.TypedVal(int32(-5), pg.TypeInt), pg.TypedVal(int32(0), pg.TypeInt), "[)")
		rRight := pg.Int4Range(pg.TypedVal(int32(10), pg.TypeInt), pg.TypedVal(int32(20), pg.TypeInt), "[)")

		res, err := env.Client.Select(func(r *deform.Row) rngRes {
			return rngRes{
				LowerV:   r.Get(pg.RangeLower(pgComplexTable.Span)),
				UpperV:   r.Get(pg.RangeUpper(pgComplexTable.Span)),
				IsEmptyB: r.Get(asBoolExpr(pg.RangeIsEmpty(pg.Int4RangeEmpty()))),
				LowerInc: r.Get(asBoolExpr(pg.RangeLowerInc(pgComplexTable.Span))),
				UpperInc: r.Get(asBoolExpr(pg.RangeUpperInc(pgComplexTable.Span))),
				LowerInf: r.Get(asBoolExpr(pg.RangeLowerInf(pgComplexTable.Span))),
				UpperInf: r.Get(asBoolExpr(pg.RangeUpperInf(pgComplexTable.Span))),
				Merged:   r.Get(pg.RangeMerge(pgComplexTable.Span, rRight)),
				MergedMR: r.Get(pg.RangeMergeMultirange(pgComplexTable.MultiSpan)),
				MultiR:   r.Get(pg.ToMultirange(pgComplexTable.Span)),
				UnionV:   r.Get(pg.RangeUnion(pgComplexTable.Span, rOther)),
				InterV:   r.Get(pg.RangeIntersect(pgComplexTable.Span, rOther)),
				DiffV:    r.Get(pg.RangeDiff(pgComplexTable.Span, rOther)),
				R8:       r.Get(pg.Int8Range(pg.TypedVal(int64(10), pg.TypeBigInt), pg.TypedVal(int64(20), pg.TypeBigInt), "[]")),
				RNum:     r.Get(pg.NumRange(pg.TypedVal(pg.MustNumeric("1.5"), pg.TypeNumeric), pg.TypedVal(pg.MustNumeric("4.5"), pg.TypeNumeric), "(]")),
				RTS:      r.Get(pg.TSRange(pg.TypedVal(t0, pg.TypeTimestamp), pg.TypedVal(t1, pg.TypeTimestamp), "[)")),
				RTSTZ:    r.Get(pg.TSTZRange(pg.TypedVal(t0, pg.TypeTimestamptz), pg.TypedVal(t1, pg.TypeTimestamptz), "[)")),
				RDate:    r.Get(pg.DateRange(pg.TypedVal(d0, pg.TypeDate), pg.TypedVal(d1, pg.TypeDate), "[)")),
				MR8:      r.Get(pg.Int8Multirange(pg.Int8Range(pg.TypedVal(int64(1), pg.TypeBigInt), pg.TypedVal(int64(3), pg.TypeBigInt)), pg.Int8Range(pg.TypedVal(int64(5), pg.TypeBigInt), pg.TypedVal(int64(7), pg.TypeBigInt)))),
			}
		}).
			From(pgComplexTable).
			Where(
				pgComplexTable.Name.Eq("alpha"),
				pg.RangeContainsElem(pgComplexTable.Span, pg.TypedVal(int32(5), pg.TypeInt)),
				pg.RangeContains(pgComplexTable.Span, pg.Int4Range(pg.TypedVal(int32(2), pg.TypeInt), pg.TypedVal(int32(5), pg.TypeInt))),
				pg.RangeContainedBy(pg.Int4Range(pg.TypedVal(int32(2), pg.TypeInt), pg.TypedVal(int32(5), pg.TypeInt)), pgComplexTable.Span),
				pg.RangeOverlaps(pgComplexTable.Span, rOther),
				pg.RangeLeftOf(rLeft, pgComplexTable.Span),
				pg.RangeRightOf(rRight, pgComplexTable.Span),
				pg.RangeDoesNotExtendRight(pgComplexTable.Span, rRight),
				pg.RangeDoesNotExtendLeft(pgComplexTable.Span, rLeft),
				pg.RangeAdjacent(pgComplexTable.Span, rRight),
			).
			One(ctx)
		if err != nil {
			t.Fatalf("Ranges/Multiranges query failed: %v", err)
		}
		if res.LowerV != 1 || res.UpperV != 10 || !res.IsEmptyB || !res.LowerInc || res.UpperInc || res.LowerInf || res.UpperInf {
			t.Fatalf("range bounds mismatch: %+v", res)
		}
		if res.Merged != (pg.Range[int32]{Lower: 1, Upper: 20, LowerInc: true}) ||
			res.MergedMR != (pg.Range[int32]{Lower: 1, Upper: 15, LowerInc: true}) ||
			res.InterV != (pg.Range[int32]{Lower: 5, Upper: 10, LowerInc: true}) ||
			res.DiffV != (pg.Range[int32]{Lower: 1, Upper: 5, LowerInc: true}) {
			t.Fatalf("range ops mismatch: %+v", res)
		}
		if len(res.MR8) != 2 || res.R8 != (pg.Range[int64]{Lower: 10, Upper: 21, LowerInc: true, UpperInc: false}) || res.RNum.Lower.String() != "1.5" {
			t.Fatalf("multirange/typed range constructors mismatch: %+v", res)
		}
	})
}

func TestPG17_18_FullTextSearch(t *testing.T) {
	forEachPG1718Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		setupPGComplexTable(t, env)

		type ftsRes struct {
			Rank     float64
			RankW    float64
			RankCD   float64
			Headline string
			Lexemes  pg.Array[string]
			Weighted pg.TSVector
			Stripped pg.TSVector
			Deleted  pg.TSVector
			Filtered pg.TSVector
			NumNodes int64
			QTree    string
			CurCfg   string
			JSONVec  pg.TSVector
			JSONBVec pg.TSVector
			ComboQ   pg.TSQuery
		}
		enCfg := pg.TSConfig("english")
		res, err := env.Client.Select(func(r *deform.Row) ftsRes {
			q := pg.WebsearchToTSQueryCfg(enCfg, deform.Val(`"full text" search`))
			qPlain := pg.PlaintoTSQueryCfg(enCfg, deform.Val("engine"))
			qPhrase := pg.PhrasetoTSQuery(deform.Val("full text"))
			vec := pg.ToTSVectorCfg(enCfg, pgComplexTable.Body)
			wVec := pg.SetWeight(vec, "A")
			return ftsRes{
				Rank:     r.Get(pg.TSRank(pgComplexTable.TSV, q)),
				RankW:    r.Get(pg.TSRankWeights(pg.ArrayLiteral[float32](pg.TypedVal(float32(0.1), pg.TypeReal), pg.TypedVal(float32(0.2), pg.TypeReal), pg.TypedVal(float32(0.4), pg.TypeReal), pg.TypedVal(float32(1.0), pg.TypeReal)), pgComplexTable.TSV, q)),
				RankCD:   r.Get(pg.TSRankCD(pgComplexTable.TSV, qPlain)),
				Headline: r.Get(pg.TSHeadlineCfg(enCfg, pgComplexTable.Body, q)),
				Lexemes:  r.Get(pg.TSVectorToArray(pg.ArrayToTSVector(pg.ArrayLiteral[string](pg.TypedVal("go", pg.TypeText), pg.TypedVal("pg", pg.TypeText))))),
				Weighted: r.Get(wVec),
				Stripped: r.Get(pg.StripTSVector(wVec)),
				Deleted:  r.Get(pg.TSDelete(pgComplexTable.TSV, pg.TypedVal("engin", pg.TypeText))),
				Filtered: r.Get(pg.TSFilter(wVec, pg.Cast[pg.Array[string]](pg.ArrayLiteral[string](pg.TypedVal("A", pg.TypeText)), pg.CustomType(`"char"[]`)))),
				NumNodes: r.Get(pg.NumNode(pg.TSFollowedBy(qPlain, qPhrase))),
				QTree:    r.Get(pg.QueryTree(pg.TSDistance(pg.ToTSQuery(deform.Val("full")), pg.ToTSQuery(deform.Val("search")), 2))),
				CurCfg:   r.Get(pg.GetCurrentTSConfig()),
				JSONVec:  r.Get(pg.JSONToTSVectorCfg(enCfg, pgComplexTable.JRaw, pg.TypedVal(pg.RawJSON(`["string"]`), pg.TypeJSONB))),
				JSONBVec: r.Get(pg.JSONBToTSVector(pgComplexTable.JB, pg.TypedVal(pg.RawJSON(`["string"]`), pg.TypeJSONB))),
				ComboQ:   r.Get(pg.TSAnd(pg.TSOr(q, qPlain), pg.TSNot(pg.ToTSQuery(deform.Val("missing"))))),
			}
		}).
			From(pgComplexTable).
			Where(
				pgComplexTable.Name.Eq("alpha"),
				pg.TSMatches(pg.TSConcat(pgComplexTable.TSV, pg.ToTSVector(deform.Val("extra"))), pg.TSAnd(pg.ToTSQuery(deform.Val("postgresql")), pg.ToTSQuery(deform.Val("search")))),
			).
			One(ctx)
		if err != nil {
			t.Fatalf("FullTextSearch query failed: %v", err)
		}
		if res.Rank <= 0 || res.RankW <= 0 || res.RankCD <= 0 || !strings.Contains(res.Headline, "<b>") {
			t.Fatalf("FTS rank/headline mismatch: %+v", res)
		}
		if !reflect.DeepEqual(res.Lexemes, pg.Array[string]{"go", "pg"}) || res.NumNodes < 2 || res.CurCfg == "" || !strings.Contains(res.QTree, "<2>") {
			t.Fatalf("FTS lexemes/numnode/qtree mismatch: %+v", res)
		}
		if !strings.Contains(string(res.JSONBVec), "gold") {
			t.Fatalf("JSONBToTSVector = %q, expected 'gold'", res.JSONBVec)
		}
	})
}

func TestPG17_18_NetworkGeometricXML(t *testing.T) {
	forEachPG1718Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		setupPGComplexTable(t, env)

		type ngxRes struct {
			Abbrev    string
			Bcast     pg.Inet
			Fam       int64
			Host      string
			Hostmask  pg.Inet
			Masklen   int64
			Netmask   pg.Inet
			Network   pg.CIDR
			SetMask   pg.Inet
			SameFam   bool
			MergedNet pg.CIDR
			Mac7Bit   pg.MacAddr
			MacTrunc  pg.MacAddr
			BitNotNet pg.Inet
			AreaBox   float64
			CenterBox pg.Point
			DiamCirc  float64
			RadCirc   float64
			HeightBox float64
			WidthBox  float64
			IsClosedP bool
			NPointsB  int64
			DistPts   float64
			XElem     pg.XML
			XForest   pg.XML
			XConcat   pg.XML
			XText     pg.XML
			XParse    pg.XML
			XSerial   string
			XExists   bool
			XPathRes  pg.Array[pg.XML]
			XPathEx   bool
		}
		mac8 := pg.Cast[pg.MacAddr](deform.Val("08:00:2b:01:02:03:04:05"), pg.TypeMacAddr8)
		pA := pg.MakePoint(pg.TypedVal(0.0, pg.TypeDoublePrecision), pg.TypedVal(0.0, pg.TypeDoublePrecision))
		pB := pg.MakePoint(pg.TypedVal(3.0, pg.TypeDoublePrecision), pg.TypedVal(4.0, pg.TypeDoublePrecision))
		poly := pg.MakePolygon(pg.MakePath(pg.Cast[pg.Polygon](pg.MakeBox(pA, pB), pg.TypePolygon)))
		_ = poly

		res, err := env.Client.Select(func(r *deform.Row) ngxRes {
			closedPath := pg.GeoPClose(pg.Cast[pg.Path](deform.Val("((0,0),(1,0),(1,1))"), pg.TypePath))
			x1 := pg.XMLElement("item", []pg.XMLAttr{{Name: "id", Val: pgComplexTable.ID}}, pgComplexTable.Name)
			x2 := pg.XMLForest(pg.XMLAttr{Name: "name", Val: pgComplexTable.Name})
			return ngxRes{
				Abbrev:    r.Get(pg.InetAbbrev(pgComplexTable.IP)),
				Bcast:     r.Get(pg.InetBroadcast(pgComplexTable.IP)),
				Fam:       r.Get(pg.InetFamily(pgComplexTable.IP)),
				Host:      r.Get(pg.InetHost(pgComplexTable.IP)),
				Hostmask:  r.Get(pg.InetHostmask(pgComplexTable.IP)),
				Masklen:   r.Get(pg.InetMasklen(pgComplexTable.IP)),
				Netmask:   r.Get(pg.InetNetmask(pgComplexTable.IP)),
				Network:   r.Get(pg.InetNetwork(pgComplexTable.IP)),
				SetMask:   r.Get(pg.InetSetMasklen(pgComplexTable.IP, deform.Val(int32(16)))),
				SameFam:   r.Get(asBoolExpr(pg.InetSameFamily(pgComplexTable.IP, pgComplexTable.Net))),
				MergedNet: r.Get(pg.InetMerge(pgComplexTable.Net, pg.Cast[pg.CIDR](deform.Val("192.168.2.0/24"), pg.TypeCIDR))),
				Mac7Bit:   r.Get(pg.MacAddr8Set7Bit(mac8)),
				MacTrunc:  r.Get(pg.MacTrunc(pgComplexTable.Mac)),
				BitNotNet: r.Get(pg.InetBitNot(pgComplexTable.IP)),
				AreaBox:   r.Get(pg.GeoArea(pgComplexTable.Bx)),
				CenterBox: r.Get(pg.GeoCenter(pgComplexTable.Bx)),
				DiamCirc:  r.Get(pg.GeoDiameter(pgComplexTable.Circ)),
				RadCirc:   r.Get(pg.GeoRadius(pgComplexTable.Circ)),
				HeightBox: r.Get(pg.GeoHeight(pgComplexTable.Bx)),
				WidthBox:  r.Get(pg.GeoWidth(pgComplexTable.Bx)),
				IsClosedP: r.Get(asBoolExpr(pg.GeoIsClosed(closedPath))),
				NPointsB:  r.Get(pg.GeoNPoints(closedPath)),
				DistPts:   r.Get(pg.GeoDistance(pA, pB)),
				XElem:     r.Get(x1),
				XForest:   r.Get(x2),
				XConcat:   r.Get(pg.XMLConcat(x1, x2)),
				XText:     r.Get(pg.XMLText(deform.Val("a & b < c"))),
				XParse:    r.Get(pg.XMLParse("DOCUMENT", deform.Val("<doc>ok</doc>"))),
				XSerial:   r.Get(pg.XMLSerialize("CONTENT", x1, pg.TypeText)),
				XExists:   r.Get(asBoolExpr(pg.XMLExists(deform.Val(`/books/book[@id="1"]`), pgComplexTable.XMLDoc))),
				XPathRes:  r.Get(pg.XPath(deform.Val("/books/book/title/text()"), pgComplexTable.XMLDoc)),
				XPathEx:   r.Get(asBoolExpr(pg.XPathExists(deform.Val(`/books/book[@id="2"]`), pgComplexTable.XMLDoc))),
			}
		}).
			From(pgComplexTable).
			Where(
				pgComplexTable.Name.Eq("alpha"),
				pg.InetContainedByOrEq(pgComplexTable.IP, pgComplexTable.Net),
				pg.InetContainsOrEq(pgComplexTable.Net, pgComplexTable.IP),
				pg.InetOverlaps(pgComplexTable.IP, pgComplexTable.Net),
				pg.GeoContains(pgComplexTable.Bx, pgComplexTable.Pt),
				pg.GeoContainedBy(pgComplexTable.Pt, pgComplexTable.Bx),
			).
			One(ctx)
		if err != nil {
			t.Fatalf("Network/Geometric/XML query failed: %v", err)
		}
		if res.Fam != 4 || res.Host != "192.168.1.10" || res.Masklen != 24 || !res.SameFam ||
			res.SetMask.Prefix != netip.MustParsePrefix("192.168.1.10/16") ||
			res.MergedNet.Prefix != netip.MustParsePrefix("192.168.0.0/22") {
			t.Fatalf("network mismatch: %+v", res)
		}
		if res.AreaBox != 100 || res.CenterBox != pg.NewPoint(5, 5) || res.DiamCirc != 10 || res.RadCirc != 5 ||
			res.HeightBox != 10 || res.WidthBox != 10 || !res.IsClosedP || res.NPointsB != 3 || res.DistPts != 5 {
			t.Fatalf("geometric mismatch: %+v", res)
		}
		if !strings.Contains(string(res.XElem), `<item id="1">alpha</item>`) ||
			!strings.Contains(string(res.XText), "a &amp; b &lt; c") ||
			!res.XExists || !res.XPathEx || len(res.XPathRes) != 2 {
			t.Fatalf("XML mismatch: %+v", res)
		}
		// Check ast.Node import is used if needed (keep clean imports).
		_ = ast.Compile
	})
}

func TestPG17_18_XMLTable(t *testing.T) {
	forEachPG1718Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		setupPGComplexTable(t, env)

		// 1. XMLTable against table column via CrossJoinLateral with FOR ORDINALITY,
		// NOT NULL, DEFAULT, NULL, BindCol, and BindNullCol.
		xt := pg.XMLTable(
			"xt",
			"/books/book",
			pgComplexTable.XMLDoc,
			[]pg.XMLTableColumn{
				pg.XMLTableOrdinality("ord"),
				pg.XMLTableCol("book_id", pg.TypeInt, "@id", pg.XMLColNotNull()),
				pg.XMLTableCol("title", pg.TypeText, "title", pg.XMLColNotNull()),
				pg.XMLTableCol("subtitle", pg.TypeText, "subtitle", pg.XMLColDefault(pg.TypedVal("none", pg.TypeText)), pg.XMLColNull()),
			},
		)
		xtOrd := deform.BindCol[int64]("xt", "ord")
		xtID := deform.BindCol[int32]("xt", "book_id")
		xtTitle := deform.BindCol[string]("xt", "title")
		xtSub := deform.BindNullCol[string]("xt", "subtitle")

		type xtRow struct {
			Ord      int64
			BookID   int32
			Title    string
			Subtitle sql.Null[string]
		}
		rows, err := env.Client.Select(func(r *deform.Row) xtRow {
			return xtRow{
				Ord:      r.Get(xtOrd),
				BookID:   r.Get(xtID),
				Title:    r.Get(xtTitle),
				Subtitle: r.GetNull(xtSub),
			}
		}).
			From(pgComplexTable).
			CrossJoinLateral(xt).
			Where(pgComplexTable.Name.Eq("alpha")).
			OrderBy(xtOrd.Asc()).
			All(ctx)
		if err != nil {
			t.Fatalf("XMLTable CrossJoinLateral failed: %v", err)
		}
		wantRows := []xtRow{
			{Ord: 1, BookID: 1, Title: "PG17", Subtitle: sql.Null[string]{V: "none", Valid: true}},
			{Ord: 2, BookID: 2, Title: "PG18", Subtitle: sql.Null[string]{V: "none", Valid: true}},
		}
		if !reflect.DeepEqual(rows, wantRows) {
			t.Fatalf("XMLTable rows = %+v, want %+v", rows, wantRows)
		}

		// 2. XMLTable with XMLNamespace, XMLPassing (xmlExpr=nil), XMLPassingByRef, DEFAULT, and NULL.
		xmlPayload := `<b:catalog xmlns:b="http://example.com/books"><b:entry code="X"><b:label>Alpha</b:label></b:entry><b:entry code="Y"/></b:catalog>`
		xtNS := pg.XMLTable(
			"xns",
			"/b:catalog/b:entry",
			nil,
			[]pg.XMLTableColumn{
				pg.XMLTableOrdinality("ord"),
				pg.XMLTableCol("code", pg.TypeText, "@code", pg.XMLColNotNull()),
				pg.XMLTableCol("label", pg.TypeText, "b:label", pg.XMLColNull()),
				pg.XMLTableCol("fallback", pg.TypeText, "b:missing", pg.XMLColDefault(pg.TypedVal("def", pg.TypeText))),
			},
			pg.XMLNamespace("http://example.com/books", "b"),
			pg.XMLPassing(pg.Cast[pg.XML](deform.Val(xmlPayload), pg.TypeXML)),
			pg.XMLPassingByRef(),
		)
		nsOrd := deform.BindCol[int64]("xns", "ord")
		nsCode := deform.BindCol[string]("xns", "code")
		nsLabel := deform.BindNullCol[string]("xns", "label")
		nsFallback := deform.BindCol[string]("xns", "fallback")

		type nsRow struct {
			Ord      int64
			Code     string
			Label    sql.Null[string]
			Fallback string
		}
		nsRows, err := env.Client.Select(func(r *deform.Row) nsRow {
			return nsRow{
				Ord:      r.Get(nsOrd),
				Code:     r.Get(nsCode),
				Label:    r.GetNull(nsLabel),
				Fallback: r.Get(nsFallback),
			}
		}).
			From(xtNS).
			OrderBy(nsOrd.Asc()).
			All(ctx)
		if err != nil {
			t.Fatalf("XMLTable with XMLNamespace/XMLPassing failed: %v", err)
		}
		wantNS := []nsRow{
			{Ord: 1, Code: "X", Label: sql.Null[string]{V: "Alpha", Valid: true}, Fallback: "def"},
			{Ord: 2, Code: "Y", Label: sql.Null[string]{Valid: false}, Fallback: "def"},
		}
		if !reflect.DeepEqual(nsRows, wantNS) {
			t.Fatalf("XMLTable NS rows = %+v, want %+v", nsRows, wantNS)
		}
	})
}
