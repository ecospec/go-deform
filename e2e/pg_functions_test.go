package e2e

import (
	"database/sql"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/pg"
)

var pgFnRows = deform.NewTable(struct {
	deform.Meta `table:"pg_fn_rows" schema:"deform_pg_ext"`
	ID          deform.Col[int64]           `db:"id,pk,auto"`
	Grp         deform.Col[string]          `db:"grp"`
	Txt         deform.Col[string]          `db:"txt"`
	NullTxt     deform.NullCol[string]      `db:"null_txt"`
	I64         deform.Col[int64]           `db:"i64"`
	F64         deform.Col[float64]         `db:"f64"`
	Weight      deform.Col[float64]         `db:"weight"`
	Num         deform.Col[pg.Numeric]      `db:"num"`
	Flag        deform.Col[bool]            `db:"flag"`
	NullFlag    deform.NullCol[bool]        `db:"null_flag"`
	Bin         deform.Col[[]byte]          `db:"bin"`
	TS          deform.Col[time.Time]       `db:"ts"`
	Iv          deform.Col[pg.Interval]     `db:"iv"`
	Span        deform.Col[pg.Range[int32]] `db:"span"`
	XMLDoc      deform.Col[pg.XML]          `db:"xml_doc"`
	UID         deform.Col[pg.UUID]         `db:"uid"`
}{})

func setupPGFnRows(t *testing.T, env *PGTargetEnv) {
	t.Helper()
	env.CleanupDropTable(t, PGExtSchema+".pg_fn_rows")
	env.ExecDDL(t,
		`DROP TABLE IF EXISTS "deform_pg_ext"."pg_fn_rows"`,
		`CREATE TABLE "deform_pg_ext"."pg_fn_rows" (
			id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
			grp TEXT NOT NULL,
			txt TEXT NOT NULL,
			null_txt TEXT,
			i64 BIGINT NOT NULL,
			f64 DOUBLE PRECISION NOT NULL,
			weight DOUBLE PRECISION NOT NULL,
			num NUMERIC(12,4) NOT NULL,
			flag BOOLEAN NOT NULL,
			null_flag BOOLEAN,
			bin BYTEA NOT NULL,
			ts TIMESTAMPTZ NOT NULL,
			iv INTERVAL NOT NULL,
			span INT4RANGE NOT NULL,
			xml_doc XML NOT NULL,
			uid UUID NOT NULL
		)`,
	)

	type seedRow struct {
		Grp      string
		Txt      string
		NullTxt  *string
		I64      int64
		F64      float64
		Weight   float64
		Num      pg.Numeric
		Flag     bool
		NullFlag *bool
		Bin      []byte
		TS       time.Time
		Iv       pg.Interval
		Span     pg.Range[int32]
		XMLDoc   pg.XML
		UID      pg.UUID
	}
	s1 := "alpha"
	s2 := "O'Reilly '; DROP TABLE x; --"
	bTrue := true
	bFalse := false
	baseTS := time.Date(2026, 3, 15, 10, 15, 30, 0, time.UTC)

	rows := []seedRow{
		{
			Grp: "eng", Txt: "Hello PostgreSQL", NullTxt: &s1,
			I64: 10, F64: 10.0, Weight: 1.0, Num: pg.MustNumeric("12.3400"),
			Flag: true, NullFlag: &bTrue, Bin: []byte("abc"),
			TS: baseTS, Iv: pg.NewInterval(0, 2, 0),
			Span: pg.NewRange[int32](1, 10, true, false), XMLDoc: pg.XML("<item>a</item>"),
			UID: pg.MustParseUUID("6ba7b810-9dad-11d1-80b4-00c04fd430c8"), // UUID v1
		},
		{
			Grp: "eng", Txt: "hello café 🚀", NullTxt: &s2,
			I64: 20, F64: 20.0, Weight: 2.0, Num: pg.MustNumeric("25.5000"),
			Flag: true, NullFlag: nil, Bin: []byte("abd"),
			TS: baseTS.Add(15 * time.Minute), Iv: pg.NewInterval(0, 5, 0),
			Span: pg.NewRange[int32](5, 15, true, false), XMLDoc: pg.XML("<item>b</item>"),
			UID: pg.MustParseUUID("550e8400-e29b-41d4-a716-446655440000"), // UUID v4
		},
		{
			Grp: "ops", Txt: "PG17_18_test", NullTxt: nil,
			I64: 20, F64: 30.0, Weight: 3.0, Num: pg.MustNumeric("30.0000"),
			Flag: false, NullFlag: &bFalse, Bin: []byte("xyz"),
			TS: baseTS.Add(45 * time.Minute), Iv: pg.NewInterval(0, 1, 0),
			Span: pg.NewRange[int32](8, 20, true, false), XMLDoc: pg.XML("<item>c</item>"),
			UID: pg.MustParseUUID("550e8400-e29b-41d4-a716-446655440001"),
		},
		{
			Grp: "ops", Txt: "omega", NullTxt: &s1,
			I64: 40, F64: 40.0, Weight: 4.0, Num: pg.MustNumeric("40.0000"),
			Flag: true, NullFlag: &bTrue, Bin: []byte{0x01, 0x02, 0x03},
			TS: baseTS.Add(90 * time.Minute), Iv: pg.NewInterval(1, 0, 0),
			Span: pg.NewRange[int32](12, 25, true, false), XMLDoc: pg.XML("<item>d</item>"),
			UID: pg.MustParseUUID("550e8400-e29b-41d4-a716-446655440002"),
		},
	}

	if _, err := env.Client.InsertBatch(pgFnRows, rows, func(r seedRow, w *deform.RowWriter) {
		w.Set(pgFnRows.Grp, r.Grp)
		w.Set(pgFnRows.Txt, r.Txt)
		w.SetPtr(pgFnRows.NullTxt, r.NullTxt)
		w.Set(pgFnRows.I64, r.I64)
		w.Set(pgFnRows.F64, r.F64)
		w.Set(pgFnRows.Weight, r.Weight)
		w.Set(pgFnRows.Num, r.Num)
		w.Set(pgFnRows.Flag, r.Flag)
		w.SetPtr(pgFnRows.NullFlag, r.NullFlag)
		w.Set(pgFnRows.Bin, r.Bin)
		w.Set(pgFnRows.TS, r.TS)
		w.Set(pgFnRows.Iv, r.Iv)
		w.Set(pgFnRows.Span, r.Span)
		w.Set(pgFnRows.XMLDoc, r.XMLDoc)
		w.Set(pgFnRows.UID, r.UID)
	}).Exec(t.Context()); err != nil {
		t.Fatalf("seed pg_fn_rows failed: %v", err)
	}
}

func TestPG17_18_OperatorsAndPredicates(t *testing.T) {
	forEachPG1718Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		setupPGFnRows(t, env)

		// 1. Comparison, truth, distinct-from, IN, EXISTS, BETWEEN SYMMETRIC.
		subQ := deform.SelectCol(pgFnRows.Grp).From(pgFnRows).Where(pgFnRows.I64.Eq(40))
		ids, err := env.Client.SelectCol(pgFnRows.ID).
			From(pgFnRows).
			Where(
				deform.And(
					pgFnRows.I64.Gte(int64(10)),
					pgFnRows.I64.Lte(int64(40)),
					pgFnRows.Grp.Neq("none"),
					pg.BetweenSymmetric(pgFnRows.I64, int64(40), int64(10)),
					deform.Or(
						pg.IsTrue(pgFnRows.NullFlag),
						pg.IsUnknown(pgFnRows.NullFlag),
						pg.IsFalse(pgFnRows.NullFlag),
					),
					pg.IsDistinctFromExpr(pgFnRows.NullTxt, deform.Val("never-match")),
					pg.EqAny(pgFnRows.Grp, []string{"eng", "ops"}),
					pgFnRows.Grp.InSub(subQ),
				),
			).
			OrderBy(pgFnRows.ID.Asc()).
			All(ctx)
		if err != nil {
			t.Fatalf("comparison/truth predicates failed: %v", err)
		}
		if len(ids) != 2 || ids[0] != 3 || ids[1] != 4 {
			t.Fatalf("expected ops rows [3 4], got %v", ids)
		}

		// IsNotTrue, IsNotFalse, IsNotUnknown, IsNotDistinctFromExpr, NotBetweenSymmetric, NotInArray, NotInSub, Exists/NotExists.
		cnt, err := env.Client.SelectCol(deform.CountAll()).
			From(pgFnRows).
			Where(
				pg.IsNotTrue(pgFnRows.NullFlag),
				pg.IsNotUnknown(pgFnRows.NullFlag),
				pg.IsNotFalse(pgFnRows.Flag.Eq(false)),
				pg.NotBetweenSymmetric(pgFnRows.I64, int64(100), int64(50)),
				pg.NeqAll(pgFnRows.Grp, []string{"sales"}),
				deform.Exists(deform.SubSelectOne().From(pgFnRows).Where(pgFnRows.I64.Eq(10))),
				deform.NotExists(deform.SubSelectOne().From(pgFnRows).Where(pgFnRows.I64.Eq(9999))),
			).
			One(ctx)
		if err != nil || cnt != 1 {
			t.Fatalf("IsNotTrue/IsNotUnknown count = (%d, %v), want 1", cnt, err)
		}

		// 2. Pattern matching: ILike, NotILike, LikeEscaped, SimilarTo, NotSimilarTo, POSIX regex (~, ~*, !~, !~*), LikeAny, ILikeAll.
		patMatches, err := env.Client.SelectCol(pgFnRows.ID).
			From(pgFnRows).
			Where(
				pgFnRows.Txt.ILike("%hello%"),
				pg.NotILike(pgFnRows.Txt, "%omega%"),
				pg.RegexIMatch(pgFnRows.Txt, "^hello"),
				pg.RegexNotMatch(pgFnRows.Txt, "^ZZZ"),
				pg.ILikeAny(pgFnRows.Txt, []string{"%postgresql%", "%café%"}),
				pg.ILikeAll(pgFnRows.Txt, []string{"%hello%"}),
			).
			OrderBy(pgFnRows.ID.Asc()).
			All(ctx)
		if err != nil || !reflect.DeepEqual(patMatches, []int64{1, 2}) {
			t.Fatalf("pattern matching = (%v, %v), want [1 2]", patMatches, err)
		}

		escMatch, err := env.Client.SelectCol(pgFnRows.Txt).
			From(pgFnRows).
			Where(
				pg.LikeEscaped(pgFnRows.Txt, `PG17\_18\_%`, `\`),
				pg.SimilarTo(pgFnRows.Txt, `PG[0-9]{2}_18_test`),
				pg.NotSimilarTo(pgFnRows.Txt, `omega`),
				pg.RegexMatch(pgFnRows.Txt, `^PG17`),
				pg.RegexNotIMatch(pgFnRows.Txt, `^omega$`),
			).
			One(ctx)
		if err != nil || escMatch != "PG17_18_test" {
			t.Fatalf("LikeEscaped/SimilarTo = (%q, %v), want PG17_18_test", escMatch, err)
		}

		// SQL injection payload in pattern/comparison must bind safely without error or SQL breakout.
		injCnt, err := env.Client.SelectCol(deform.CountAll()).
			From(pgFnRows).
			Where(pgFnRows.NullTxt.Eq("O'Reilly '; DROP TABLE x; --")).
			One(ctx)
		if err != nil || injCnt != 1 {
			t.Fatalf("SQL injection payload Eq count = (%d, %v), want 1", injCnt, err)
		}

		// 3. Arithmetic, Bitwise, ConcatOp, Collate, AtTimeZone, Overlaps, Row(...), SafeOp, pg.SQL/SQLCond.
		type opRes struct {
			ModVal   int64
			PowVal   float64
			NegVal   int64
			SqrtVal  float64
			CbrtVal  float64
			BitAndV  int64
			BitOrV   int64
			BitXorV  int64
			BitNotV  int64
			ShiftLV  int64
			ShiftRV  int64
			ConcatV  string
			CollateV string
			TZTime   time.Time
			OverlapB bool
			RowEqB   bool
			SafeAdd  int64
			SQLSum   int64
		}
		res, err := env.Client.Select(func(r *deform.Row) opRes {
			two := pg.TypedVal(int64(2), pg.TypeBigInt)
			three := pg.TypedVal(int64(3), pg.TypeBigInt)
			six := pg.TypedVal(int64(6), pg.TypeBigInt)
			twentySeven := pg.TypedVal(27.0, pg.TypeDoublePrecision)
			sixteen := pg.TypedVal(16.0, pg.TypeDoublePrecision)
			return opRes{
				ModVal:   r.Get(pg.Mod(pgFnRows.I64, three)),
				PowVal:   r.Get(pg.Pow(two, three)),
				NegVal:   r.Get(pg.Neg(pgFnRows.I64)),
				SqrtVal:  r.Get(pg.SqrtOp(sixteen)),
				CbrtVal:  r.Get(pg.CbrtOp(twentySeven)),
				BitAndV:  r.Get(pg.BitAnd(pgFnRows.I64, six)),
				BitOrV:   r.Get(pg.BitOr(pgFnRows.I64, three)),
				BitXorV:  r.Get(pg.BitXor(pgFnRows.I64, three)),
				BitNotV:  r.Get(pg.BitNot(two)),
				ShiftLV:  r.Get(pg.ShiftLeft(three, pg.TypedVal(int32(2), pg.TypeInt))),
				ShiftRV:  r.Get(pg.ShiftRight(pgFnRows.I64, pg.TypedVal(int32(1), pg.TypeInt))),
				ConcatV:  r.Get(pg.ConcatOp(pgFnRows.Grp, deform.Val(":"), pgFnRows.Txt)),
				CollateV: r.Get(pg.Collate(pgFnRows.Grp, "C")),
				TZTime:   r.Get(pg.AtTimeZone(pgFnRows.TS, "America/New_York")),
				OverlapB: r.Get(asBoolExpr(pg.Overlaps(pgFnRows.TS, pg.SafeOp[time.Time]("+", pgFnRows.TS, pgFnRows.Iv), pgFnRows.TS, pg.SafeOp[time.Time]("+", pgFnRows.TS, pgFnRows.Iv)))),
				RowEqB:   r.Get(asBoolExpr(pg.RowEq(pg.Row(pgFnRows.Grp, pgFnRows.I64), pg.Row(pg.TypedVal("eng", pg.TypeText), pg.TypedVal(int64(10), pg.TypeBigInt))))),
				SafeAdd:  r.Get(pg.SafeOp[int64]("+", pgFnRows.I64, three)),
				SQLSum:   r.Get(pg.SQL[int64]("? + ?", pgFnRows.I64, 5)),
			}
		}).
			From(pgFnRows).
			Where(
				pgFnRows.I64.Eq(10),
				pg.RowIn(pg.Row(pgFnRows.Grp, pgFnRows.I64), pg.Row(pg.TypedVal("eng", pg.TypeText), pg.TypedVal(int64(10), pg.TypeBigInt))),
				pg.RowInSub(pg.Row(pgFnRows.Grp, pgFnRows.I64), deform.SubSelect(pgFnRows.Grp, pgFnRows.I64).From(pgFnRows).Where(pgFnRows.I64.Eq(10))),
				pg.SQLCond("? = ?", pgFnRows.Grp, "eng"),
			).
			One(ctx)
		if err != nil {
			t.Fatalf("arithmetic/bitwise/row/safeop failed: %v", err)
		}
		if res.ModVal != 1 || res.PowVal != 8 || res.NegVal != -10 || res.SqrtVal != 4 || res.CbrtVal != 3 {
			t.Fatalf("arithmetic mismatch: %+v", res)
		}
		if res.BitAndV != 2 || res.BitOrV != 11 || res.BitXorV != 9 || res.BitNotV != -3 || res.ShiftLV != 12 || res.ShiftRV != 5 {
			t.Fatalf("bitwise mismatch: %+v", res)
		}
		if res.ConcatV != "eng:Hello PostgreSQL" || res.CollateV != "eng" || !res.OverlapB || !res.RowEqB || res.SafeAdd != 13 || res.SQLSum != 15 {
			t.Fatalf("concat/collate/row/sql mismatch: %+v", res)
		}
	})
}

func TestPG17_18_StringMathDateTimeMiscCrypto(t *testing.T) {
	forEachPG1718Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		setupPGFnRows(t, env)

		// 1. String functions (PG17 & PG18).
		type strRes struct {
			AsciiV     int64
			BitLenV    int64
			BTrimV     string
			CharLenV   int64
			ChrV       string
			ConcatV    string
			ConcatWSV  string
			FormatV    string
			InitcapV   string
			LeftV      string
			LowerV     string
			UpperV     string
			LPadV      string
			RPadV      string
			MD5V       string
			NormV      string
			IsNormV    bool
			OctetLenV  int64
			OverlayV   string
			ParseIdV   pg.Array[string]
			PosV       int64
			QIdentV    string
			QLitV      string
			QNullV     string
			RegCountV  int64
			RegInstrV  int64
			RegLikeV   bool
			RegMatchV  pg.Array[string]
			RegRepV    string
			RegSplitV  pg.Array[string]
			RegSubV    string
			RepeatV    string
			ReplaceV   string
			ReverseV   string
			RightV     string
			SplitPartV string
			StartsV    bool
			StrposV    int64
			SubstrV    string
			SubstringV string
			SubPatV    string
			SubSimV    string
			ToHexV     string
			TransV     string
			TrimV      string
			UniAssgnV  bool
		}
		hello := pg.TypedVal("  Hello Café  ", pg.TypeText)
		sRes, err := env.Client.Select(func(r *deform.Row) strRes {
			return strRes{
				AsciiV:     r.Get(pg.ASCII(pg.TypedVal("A", pg.TypeText))),
				BitLenV:    r.Get(pg.BitLength(pg.TypedVal("AB", pg.TypeText))),
				BTrimV:     r.Get(pg.BTrim(hello)),
				CharLenV:   r.Get(pg.CharLength(pg.TypedVal("café", pg.TypeText))),
				ChrV:       r.Get(pg.Chr(pg.TypedVal(int32(65), pg.TypeInt))),
				ConcatV:    r.Get(pg.Concat(pg.TypedVal("a", pg.TypeText), pg.TypedVal(int32(1), pg.TypeInt), pg.TypedVal("b", pg.TypeText))),
				ConcatWSV:  r.Get(pg.ConcatWS(deform.Val("-"), pg.TypedVal("a", pg.TypeText), pg.TypedVal[*string](nil, pg.TypeText), pg.TypedVal("b", pg.TypeText))),
				FormatV:    r.Get(pg.Format(deform.Val("hi %s #%s"), pg.TypedVal("pg", pg.TypeText), pg.TypedVal(int32(17), pg.TypeInt))),
				InitcapV:   r.Get(pg.Initcap(pg.TypedVal("hello world", pg.TypeText))),
				LeftV:      r.Get(pg.Left(pg.TypedVal("abcdef", pg.TypeText), pg.TypedVal(int32(3), pg.TypeInt))),
				LowerV:     r.Get(pg.Lower(pg.TypedVal("HeLLo", pg.TypeText))),
				UpperV:     r.Get(pg.Upper(pg.TypedVal("HeLLo", pg.TypeText))),
				LPadV:      r.Get(pg.LPad(pg.TypedVal("7", pg.TypeText), pg.TypedVal(int32(3), pg.TypeInt), deform.Val("0"))),
				RPadV:      r.Get(pg.RPad(pg.TypedVal("7", pg.TypeText), pg.TypedVal(int32(3), pg.TypeInt), deform.Val("0"))),
				MD5V:       r.Get(pg.MD5(pg.TypedVal("abc", pg.TypeText))),
				NormV:      r.Get(pg.Normalize(pg.TypedVal("e\u0301", pg.TypeText), "NFC")),
				IsNormV:    r.Get(asBoolExpr(pg.IsNormalized(pg.TypedVal("é", pg.TypeText), "NFC"))),
				OctetLenV:  r.Get(pg.OctetLength(pg.TypedVal("é", pg.TypeText))),
				OverlayV:   r.Get(pg.Overlay(pg.TypedVal("Txxxxas", pg.TypeText), pg.TypedVal("hom", pg.TypeText), pg.TypedVal(int32(2), pg.TypeInt), pg.TypedVal(int32(4), pg.TypeInt))),
				ParseIdV:   r.Get(pg.ParseIdent(pg.TypedVal(`"my_schema"."my_table"`, pg.TypeText))),
				PosV:       r.Get(pg.Position(pg.TypedVal("om", pg.TypeText), pg.TypedVal("Thomas", pg.TypeText))),
				QIdentV:    r.Get(pg.QuoteIdent(pg.TypedVal("Foo bar", pg.TypeText))),
				QLitV:      r.Get(pg.QuoteLiteral(pg.TypedVal("O'Reilly", pg.TypeText))),
				QNullV:     r.Get(pg.QuoteNullable(pg.TypedVal[*string](nil, pg.TypeText))),
				RegCountV:  r.Get(pg.RegexpCount(pg.TypedVal("ab12cd34", pg.TypeText), pg.TypedVal("[0-9]+", pg.TypeText))),
				RegInstrV:  r.Get(pg.RegexpInstr(pg.TypedVal("ab12cd", pg.TypeText), pg.TypedVal("[0-9]+", pg.TypeText))),
				RegLikeV:   r.Get(asBoolExpr(pg.RegexpLike(pg.TypedVal("PG17", pg.TypeText), pg.TypedVal("^pg[0-9]+$", pg.TypeText), pg.TypedVal("i", pg.TypeText)))),
				RegMatchV:  r.Get(pg.RegexpMatch(pg.TypedVal("foobarbequebaz", pg.TypeText), pg.TypedVal("(bar)(beque)", pg.TypeText))),
				RegRepV:    r.Get(pg.RegexpReplace(pg.TypedVal("Thomas", pg.TypeText), pg.TypedVal(".[mN]a.", pg.TypeText), pg.TypedVal("M", pg.TypeText))),
				RegSplitV:  r.Get(pg.RegexpSplitToArray(pg.TypedVal("a, b,c", pg.TypeText), pg.TypedVal(`\s*,\s*`, pg.TypeText))),
				RegSubV:    r.Get(pg.RegexpSubstr(pg.TypedVal("ab123cd", pg.TypeText), pg.TypedVal("[0-9]+", pg.TypeText))),
				RepeatV:    r.Get(pg.Repeat(pg.TypedVal("pg", pg.TypeText), pg.TypedVal(int32(3), pg.TypeInt))),
				ReplaceV:   r.Get(pg.Replace(pg.TypedVal("abcdefabcdef", pg.TypeText), pg.TypedVal("cd", pg.TypeText), pg.TypedVal("XX", pg.TypeText))),
				ReverseV:   r.Get(pg.Reverse(pg.TypedVal("abc", pg.TypeText))),
				RightV:     r.Get(pg.Right(pg.TypedVal("abcdef", pg.TypeText), pg.TypedVal(int32(2), pg.TypeInt))),
				SplitPartV: r.Get(pg.SplitPart(pg.TypedVal("a:b:c", pg.TypeText), pg.TypedVal(":", pg.TypeText), pg.TypedVal(int32(2), pg.TypeInt))),
				StartsV:    r.Get(asBoolExpr(pg.StartsWith(pg.TypedVal("alphabet", pg.TypeText), pg.TypedVal("alpha", pg.TypeText)))),
				StrposV:    r.Get(pg.Strpos(pg.TypedVal("high", pg.TypeText), pg.TypedVal("ig", pg.TypeText))),
				SubstrV:    r.Get(pg.Substr(pg.TypedVal("alphabet", pg.TypeText), pg.TypedVal(int32(3), pg.TypeInt), pg.TypedVal(int32(2), pg.TypeInt))),
				SubstringV: r.Get(pg.Substring(pg.TypedVal("Thomas", pg.TypeText), pg.TypedVal(int32(2), pg.TypeInt), pg.TypedVal(int32(3), pg.TypeInt))),
				SubPatV:    r.Get(pg.SubstringPattern(pg.TypedVal("Thomas", pg.TypeText), pg.TypedVal("...$", pg.TypeText))),
				SubSimV:    r.Get(pg.SubstringSimilar(pg.TypedVal("Thomas", pg.TypeText), pg.TypedVal(`%#"o_a#"_`, pg.TypeText), "#")),
				ToHexV:     r.Get(pg.ToHex(pg.TypedVal(int64(255), pg.TypeBigInt))),
				TransV:     r.Get(pg.Translate(pg.TypedVal("12345", pg.TypeText), pg.TypedVal("143", pg.TypeText), pg.TypedVal("ax", pg.TypeText))),
				TrimV:      r.Get(pg.Trim("BOTH", pg.TypedVal("x", pg.TypeText), pg.TypedVal("xxhelloxx", pg.TypeText))),
				UniAssgnV:  r.Get(asBoolExpr(pg.UnicodeAssigned(pg.TypedVal("hello 🚀", pg.TypeText)))),
			}
		}).One(ctx)
		if err != nil {
			t.Fatalf("String functions failed: %v", err)
		}
		if sRes.AsciiV != 65 || sRes.BitLenV != 16 || sRes.BTrimV != "Hello Café" || sRes.CharLenV != 4 || sRes.ChrV != "A" {
			t.Fatalf("string basic mismatch: %+v", sRes)
		}
		if sRes.ConcatV != "a1b" || sRes.ConcatWSV != "a-b" || sRes.FormatV != "hi pg #17" || sRes.InitcapV != "Hello World" {
			t.Fatalf("concat/format mismatch: %+v", sRes)
		}
		if sRes.LowerV != "hello" || sRes.UpperV != "HELLO" || sRes.LPadV != "007" || sRes.RPadV != "700" || sRes.OverlayV != "Thomas" {
			t.Fatalf("pad/overlay mismatch: %+v", sRes)
		}
		if sRes.NormV != "é" || !sRes.IsNormV || sRes.OctetLenV != 2 || !reflect.DeepEqual(sRes.ParseIdV, pg.Array[string]{"my_schema", "my_table"}) {
			t.Fatalf("unicode/parse_ident mismatch: %+v", sRes)
		}
		if sRes.PosV != 3 || sRes.QIdentV != `"Foo bar"` || sRes.QLitV != `'O''Reilly'` || sRes.QNullV != "NULL" {
			t.Fatalf("quote/position mismatch: %+v", sRes)
		}
		if sRes.RegCountV != 2 || sRes.RegInstrV != 3 || !sRes.RegLikeV || !reflect.DeepEqual(sRes.RegMatchV, pg.Array[string]{"bar", "beque"}) ||
			sRes.RegRepV != "ThM" || !reflect.DeepEqual(sRes.RegSplitV, pg.Array[string]{"a", "b", "c"}) || sRes.RegSubV != "123" {
			t.Fatalf("regexp mismatch: %+v", sRes)
		}
		if sRes.RepeatV != "pgpgpg" || sRes.ReplaceV != "abXXefabXXef" || sRes.ReverseV != "cba" || sRes.RightV != "ef" ||
			sRes.SplitPartV != "b" || !sRes.StartsV || sRes.StrposV != 2 || sRes.SubstrV != "ph" || sRes.SubstringV != "hom" ||
			sRes.SubPatV != "mas" || sRes.SubSimV != "oma" || sRes.ToHexV != "ff" || sRes.TransV != "a2x5" || sRes.TrimV != "hello" || !sRes.UniAssgnV {
			t.Fatalf("misc string mismatch: %+v", sRes)
		}

		// PG UTF8 databases reject TO_ASCII(text) with SQLSTATE 0A000; verify rendered SQL and server error.
		toASCIIQ := env.Client.Select(func(r *deform.Row) string {
			return r.Get(pg.ToASCII(pg.TypedVal("ASCII", pg.TypeText)))
		})
		toASCIISQL, _, sqlErr := toASCIIQ.ToSQL()
		if sqlErr != nil || !strings.Contains(toASCIISQL, "TO_ASCII(") {
			t.Fatalf("ToASCII ToSQL = (%q, %v), want TO_ASCII(...)", toASCIISQL, sqlErr)
		}
		if _, err := toASCIIQ.One(ctx); err == nil || (!strings.Contains(err.Error(), "0A000") && !strings.Contains(err.Error(), "encoding conversion from UTF8 to ASCII not supported")) {
			t.Fatalf("ToASCII expected SQLSTATE 0A000 on UTF8 DB, got: %v", err)
		}

		// 2. Math functions (PG17 & PG18, incl. random_normal).
		type mathRes struct {
			AbsV       int64
			CbrtV      float64
			CeilV      float64
			DegV       float64
			DivV       int64
			ErfV       float64
			ErfcV      float64
			ExpV       float64
			FactV      pg.Numeric
			FloorV     float64
			GCDV       int64
			LCMV       int64
			LnV        float64
			Log1V      float64
			LogV       pg.Numeric
			Log10V     float64
			MinScaleV  int64
			ModV       int64
			PiV        float64
			PowV       float64
			RadV       float64
			RandV      float64
			RandNormV  float64
			RoundV     pg.Numeric
			ScaleV     int64
			SignV      int64
			SqrtV      float64
			TrimScaleV pg.Numeric
			TruncV     pg.Numeric
			WB1        int64
			WB2        int64
			Sin0       float64
			Cos0       float64
			Tan0       float64
			Atan2V     float64
			Cosh0      float64
		}
		mRes, err := env.Client.Select(func(r *deform.Row) mathRes {
			numVal := pg.TypedVal(pg.MustNumeric("12.3400"), pg.TypeNumeric)
			return mathRes{
				AbsV:       r.Get(pg.Abs(pg.TypedVal(int64(-42), pg.TypeBigInt))),
				CbrtV:      r.Get(pg.Cbrt(pg.TypedVal(27.0, pg.TypeDoublePrecision))),
				CeilV:      r.Get(pg.Ceil(pg.TypedVal(2.1, pg.TypeDoublePrecision))),
				DegV:       r.Get(pg.Degrees(pg.Pi())),
				DivV:       r.Get(pg.DivFn(pg.TypedVal(int64(17), pg.TypeBigInt), pg.TypedVal(int64(5), pg.TypeBigInt))),
				ErfV:       r.Get(pg.Erf(pg.TypedVal(0.0, pg.TypeDoublePrecision))),
				ErfcV:      r.Get(pg.Erfc(pg.TypedVal(0.0, pg.TypeDoublePrecision))),
				ExpV:       r.Get(pg.Exp(pg.TypedVal(0.0, pg.TypeDoublePrecision))),
				FactV:      r.Get(pg.Factorial(pg.TypedVal(int64(5), pg.TypeBigInt))),
				FloorV:     r.Get(pg.Floor(pg.TypedVal(2.9, pg.TypeDoublePrecision))),
				GCDV:       r.Get(pg.GCD(pg.TypedVal(int64(24), pg.TypeBigInt), pg.TypedVal(int64(36), pg.TypeBigInt))),
				LCMV:       r.Get(pg.LCM(pg.TypedVal(int64(4), pg.TypeBigInt), pg.TypedVal(int64(6), pg.TypeBigInt))),
				LnV:        r.Get(pg.Ln(pg.TypedVal(1.0, pg.TypeDoublePrecision))),
				Log1V:      r.Get(pg.Log1(pg.TypedVal(100.0, pg.TypeDoublePrecision))),
				LogV:       r.Get(pg.Log(pg.TypedVal(pg.MustNumeric("2"), pg.TypeNumeric), pg.TypedVal(pg.MustNumeric("8"), pg.TypeNumeric))),
				Log10V:     r.Get(pg.Log10(pg.TypedVal(1000.0, pg.TypeDoublePrecision))),
				MinScaleV:  r.Get(pg.MinScale(numVal)),
				ModV:       r.Get(pg.ModFn(pg.TypedVal(int64(17), pg.TypeBigInt), pg.TypedVal(int64(5), pg.TypeBigInt))),
				PiV:        r.Get(pg.Pi()),
				PowV:       r.Get(pg.Power(pg.TypedVal(2.0, pg.TypeDoublePrecision), pg.TypedVal(4.0, pg.TypeDoublePrecision))),
				RadV:       r.Get(pg.Radians(pg.TypedVal(180.0, pg.TypeDoublePrecision))),
				RandV:      r.Get(pg.Random()),
				RandNormV:  r.Get(pg.RandomNormal(pg.TypedVal(10.0, pg.TypeDoublePrecision), pg.TypedVal(1.0, pg.TypeDoublePrecision))),
				RoundV:     r.Get(pg.RoundScale(numVal, pg.TypedVal(int32(1), pg.TypeInt))),
				ScaleV:     r.Get(pg.Scale(numVal)),
				SignV:      r.Get(pg.Sign(pg.TypedVal(int64(-9), pg.TypeBigInt))),
				SqrtV:      r.Get(pg.Sqrt(pg.TypedVal(49.0, pg.TypeDoublePrecision))),
				TrimScaleV: r.Get(pg.TrimScale(numVal)),
				TruncV:     r.Get(pg.TruncScale(numVal, pg.TypedVal(int32(1), pg.TypeInt))),
				WB1:        r.Get(pg.WidthBucket(pg.TypedVal(5.35, pg.TypeDoublePrecision), pg.TypedVal(0.024, pg.TypeDoublePrecision), pg.TypedVal(10.06, pg.TypeDoublePrecision), pg.TypedVal(int32(5), pg.TypeInt))),
				WB2:        r.Get(pg.WidthBucketThresholds(pg.TypedVal(int32(12), pg.TypeInt), pg.ArrayLiteral[int32](pg.TypedVal(int32(0), pg.TypeInt), pg.TypedVal(int32(10), pg.TypeInt), pg.TypedVal(int32(20), pg.TypeInt)))),
				Sin0:       r.Get(pg.Sin(pg.TypedVal(0.0, pg.TypeDoublePrecision))),
				Cos0:       r.Get(pg.Cos(pg.TypedVal(0.0, pg.TypeDoublePrecision))),
				Tan0:       r.Get(pg.Tan(pg.TypedVal(0.0, pg.TypeDoublePrecision))),
				Atan2V:     r.Get(pg.Atan2d(pg.TypedVal(1.0, pg.TypeDoublePrecision), pg.TypedVal(1.0, pg.TypeDoublePrecision))),
				Cosh0:      r.Get(pg.Cosh(pg.TypedVal(0.0, pg.TypeDoublePrecision))),
			}
		}).One(ctx)
		if err != nil {
			t.Fatalf("Math functions failed: %v", err)
		}
		if mRes.AbsV != 42 || mRes.CbrtV != 3 || mRes.CeilV != 3 || math.Abs(mRes.DegV-180) > 1e-9 || mRes.DivV != 3 {
			t.Fatalf("math basic mismatch: %+v", mRes)
		}
		if mRes.ErfV != 0 || mRes.ErfcV != 1 || mRes.ExpV != 1 || mRes.FactV.String() != "120" || mRes.FloorV != 2 {
			t.Fatalf("math erf/exp/fact mismatch: %+v", mRes)
		}
		if mRes.GCDV != 12 || mRes.LCMV != 12 || mRes.LnV != 0 || math.Abs(mRes.Log1V-2) > 1e-9 || !strings.HasPrefix(mRes.LogV.String(), "3") || math.Abs(mRes.Log10V-3) > 1e-9 {
			t.Fatalf("math gcd/log mismatch: %+v", mRes)
		}
		if mRes.MinScaleV != 2 || mRes.ModV != 2 || math.Abs(mRes.PiV-math.Pi) > 1e-9 || mRes.PowV != 16 || math.Abs(mRes.RadV-math.Pi) > 1e-9 {
			t.Fatalf("math scale/pi mismatch: %+v", mRes)
		}
		if mRes.RoundV.String() != "12.3" || mRes.ScaleV != 4 || mRes.SignV != -1 || mRes.SqrtV != 7 || mRes.TrimScaleV.String() != "12.34" || mRes.TruncV.String() != "12.3" {
			t.Fatalf("math round/trim_scale mismatch: %+v", mRes)
		}
		if mRes.WB1 != 3 || mRes.WB2 != 2 || mRes.Sin0 != 0 || mRes.Cos0 != 1 || mRes.Tan0 != 0 || math.Abs(mRes.Atan2V-45) > 1e-9 || mRes.Cosh0 != 1 {
			t.Fatalf("math bucket/trig mismatch: %+v", mRes)
		}
		if math.IsNaN(mRes.RandNormV) || mRes.RandV < 0 || mRes.RandV >= 1 {
			t.Fatalf("random/random_normal out of bounds: rand=%v norm=%v", mRes.RandV, mRes.RandNormV)
		}

		// 3. Date/Time functions.
		type dtRes struct {
			NowV       time.Time
			CurDateV   pg.Date
			CurTimeV   pg.Time
			CurTSV     time.Time
			LocTimeV   pg.Time
			LocTSV     time.Time
			TruncV     time.Time
			BinV       time.Time
			AddV       time.Time
			SubV       time.Time
			ExtractYr  float64
			DatePartM  float64
			AgeV       pg.Interval
			FiniteB    bool
			MakeDtV    pg.Date
			MakeTmV    pg.Time
			MakeTSV    time.Time
			MakeTSTZV  time.Time
			MakeIvV    pg.Interval
			JustDaysV  pg.Interval
			JustHoursV pg.Interval
			JustIvV    pg.Interval
			ToTSV      time.Time
			ToTSTxtV   time.Time
		}
		tsFixed := pg.TypedVal(time.Date(2026, 5, 10, 14, 37, 22, 0, time.UTC), pg.TypeTimestamptz)
		tsOrigin := pg.TypedVal(time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC), pg.TypeTimestamptz)
		iv15Min := pg.TypedVal(pg.IntervalFromDuration(15*time.Minute), pg.TypeInterval)
		iv1Day := pg.TypedVal(pg.NewInterval(0, 1, 0), pg.TypeInterval)
		ivUnjust := pg.TypedVal(pg.NewInterval(0, 35, 36*int64(time.Hour/time.Microsecond)), pg.TypeInterval)

		dRes, err := env.Client.Select(func(r *deform.Row) dtRes {
			return dtRes{
				NowV:       r.Get(pg.Now()),
				CurDateV:   r.Get(pg.CurrentDate()),
				CurTimeV:   r.Get(pg.CurrentTime()),
				CurTSV:     r.Get(pg.CurrentTimestamp()),
				LocTimeV:   r.Get(pg.LocalTime()),
				LocTSV:     r.Get(pg.LocalTimestamp()),
				TruncV:     r.Get(pg.DateTrunc("hour", tsFixed, "UTC")),
				BinV:       r.Get(pg.DateBin(iv15Min, tsFixed, tsOrigin)),
				AddV:       r.Get(pg.DateAdd(tsFixed, iv1Day, "UTC")),
				SubV:       r.Get(pg.DateSubtract(tsFixed, iv1Day, "UTC")),
				ExtractYr:  r.Get(pg.Extract("YEAR", tsFixed)),
				DatePartM:  r.Get(pg.DatePart("month", tsFixed)),
				AgeV:       r.Get(pg.Age(tsFixed, tsOrigin)),
				FiniteB:    r.Get(asBoolExpr(pg.IsFinite(tsFixed))),
				MakeDtV:    r.Get(pg.MakeDate(pg.TypedVal(int32(2026), pg.TypeInt), pg.TypedVal(int32(7), pg.TypeInt), pg.TypedVal(int32(4), pg.TypeInt))),
				MakeTmV:    r.Get(pg.MakeTime(pg.TypedVal(int32(9), pg.TypeInt), pg.TypedVal(int32(8), pg.TypeInt), pg.TypedVal(7.5, pg.TypeDoublePrecision))),
				MakeTSV:    r.Get(pg.MakeTimestamp(pg.TypedVal(int32(2026), pg.TypeInt), pg.TypedVal(int32(7), pg.TypeInt), pg.TypedVal(int32(4), pg.TypeInt), pg.TypedVal(int32(9), pg.TypeInt), pg.TypedVal(int32(8), pg.TypeInt), pg.TypedVal(7.0, pg.TypeDoublePrecision))),
				MakeTSTZV:  r.Get(pg.MakeTimestampTZ(pg.TypedVal(int32(2026), pg.TypeInt), pg.TypedVal(int32(7), pg.TypeInt), pg.TypedVal(int32(4), pg.TypeInt), pg.TypedVal(int32(9), pg.TypeInt), pg.TypedVal(int32(8), pg.TypeInt), pg.TypedVal(7.0, pg.TypeDoublePrecision), deform.Val("UTC"))),
				MakeIvV:    r.Get(pg.MakeInterval(pg.IntervalDays(2), pg.IntervalHours(3))),
				JustDaysV:  r.Get(pg.JustifyDays(ivUnjust)),
				JustHoursV: r.Get(pg.JustifyHours(ivUnjust)),
				JustIvV:    r.Get(pg.JustifyInterval(ivUnjust)),
				ToTSV:      r.Get(pg.ToTimestamp(pg.TypedVal(float64(0), pg.TypeDoublePrecision))),
				ToTSTxtV:   r.Get(pg.ToTimestampText(deform.Val("2026-05-10 12:00:00+00"), deform.Val("YYYY-MM-DD HH24:MI:SSOF"))),
			}
		}).One(ctx)
		if err != nil {
			t.Fatalf("DateTime functions failed: %v", err)
		}
		if dRes.NowV.IsZero() || !dRes.CurDateV.Valid || !dRes.CurTimeV.Valid || !dRes.LocTimeV.Valid || dRes.LocTSV.IsZero() {
			t.Fatalf("clock/current datetime zero: %+v", dRes)
		}
		if dRes.TruncV.UTC() != time.Date(2026, 5, 10, 14, 0, 0, 0, time.UTC) ||
			dRes.BinV.UTC() != time.Date(2026, 5, 10, 14, 30, 0, 0, time.UTC) ||
			dRes.AddV.UTC() != time.Date(2026, 5, 11, 14, 37, 22, 0, time.UTC) ||
			dRes.SubV.UTC() != time.Date(2026, 5, 9, 14, 37, 22, 0, time.UTC) {
			t.Fatalf("date_trunc/bin/add/sub mismatch: %+v", dRes)
		}
		if dRes.ExtractYr != 2026 || dRes.DatePartM != 5 || !dRes.FiniteB || dRes.MakeDtV.String() != "2026-07-04" || !strings.HasPrefix(dRes.MakeTmV.String(), "09:08:07.5") {
			t.Fatalf("extract/make mismatch: %+v", dRes)
		}
		if dRes.MakeIvV.Days != 2 || dRes.JustIvV.Months != 1 || !dRes.ToTSV.UTC().Equal(time.Unix(0, 0).UTC()) {
			t.Fatalf("interval/to_timestamp mismatch: %+v", dRes)
		}

		// 4. Conditional, UUID (PG17 extract), Type/Formatting/System, Binary/Bit/Crypto.
		type miscRes struct {
			GreatV   int64
			LeastV   int64
			CaseV    string
			CoalV    string
			NullIfV  sql.Null[int64]
			RandUUID pg.UUID
			UUIDTs   time.Time
			UUIDVer  int64
			ToCharV  string
			ToDateV  pg.Date
			ToNumV   pg.Numeric
			ToBinV   string
			ToOctV   string
			TypeOfV  string
			DBName   string
			SchName  string
			Nonnulls int64
			Nulls    int64
			EncHex   string
			DecHex   []byte
			MD5B     string
			SHA256B  []byte
			BitCnt   int64
			GetByte0 int64
			SubstrB  []byte
		}
		rawBytes := pg.TypedVal([]byte("hello"), pg.TypeBytea)
		v1UUID := pg.TypedVal(pg.MustParseUUID("6ba7b810-9dad-11d1-80b4-00c04fd430c8"), pg.TypeUUID)
		m2Res, err := env.Client.Select(func(r *deform.Row) miscRes {
			return miscRes{
				GreatV:   r.Get(pg.Greatest(pgFnRows.I64, pg.TypedVal(int64(15), pg.TypeBigInt))),
				LeastV:   r.Get(pg.Least(pgFnRows.I64, pg.TypedVal(int64(15), pg.TypeBigInt))),
				CaseV:    r.Get(pg.SimpleCase[string, string](pgFnRows.Grp).When("eng", deform.Val("Engineering")).Else(deform.Val("Other"))),
				CoalV:    r.Get(deform.Coalesce(pgFnRows.NullTxt, deform.Val("fallback"))),
				NullIfV:  r.GetNull(deform.NullIf(pgFnRows.I64, pg.TypedVal(int64(10), pg.TypeBigInt))),
				RandUUID: r.Get(pg.GenRandomUUID()),
				UUIDTs:   r.Get(pg.UUIDExtractTimestamp(v1UUID)),
				UUIDVer:  r.Get(pg.UUIDExtractVersion(v1UUID)),
				ToCharV:  r.Get(pg.ToChar(pgFnRows.I64, deform.Val("FM0000"))),
				ToDateV:  r.Get(pg.ToDate(deform.Val("2026-08-01"), deform.Val("YYYY-MM-DD"))),
				ToNumV:   r.Get(pg.ToNumber(deform.Val("1,234.50"), deform.Val("9,999.99"))),
				ToBinV:   r.Get(pg.ToBin(pgFnRows.I64)),
				ToOctV:   r.Get(pg.ToOct(pgFnRows.I64)),
				TypeOfV:  r.Get(pg.PGTypeOf(pgFnRows.I64)),
				DBName:   r.Get(pg.CurrentDatabase()),
				SchName:  r.Get(pg.CurrentSchema()),
				Nonnulls: r.Get(pg.NumNonnulls(pgFnRows.I64, pgFnRows.NullTxt, pg.TypedVal[*string](nil, pg.TypeText))),
				Nulls:    r.Get(pg.NumNulls(pgFnRows.I64, pgFnRows.NullTxt, pg.TypedVal[*string](nil, pg.TypeText))),
				EncHex:   r.Get(pg.Encode(rawBytes, deform.Val("hex"))),
				DecHex:   r.Get(pg.Decode(deform.Val("68656c6c6f"), deform.Val("hex"))),
				MD5B:     r.Get(pg.MD5Bytes(rawBytes)),
				SHA256B:  r.Get(pg.SHA256(rawBytes)),
				BitCnt:   r.Get(pg.BitCount(rawBytes)),
				GetByte0: r.Get(pg.GetByte(rawBytes, pg.TypedVal(int32(0), pg.TypeInt))),
				SubstrB:  r.Get(pg.SubstrBytes(rawBytes, pg.TypedVal(int32(2), pg.TypeInt), pg.TypedVal(int32(3), pg.TypeInt))),
			}
		}).From(pgFnRows).Where(pgFnRows.I64.Eq(10)).One(ctx)
		if err != nil {
			t.Fatalf("Misc/UUID/Crypto functions failed: %v", err)
		}
		if m2Res.GreatV != 15 || m2Res.LeastV != 10 || m2Res.CaseV != "Engineering" || m2Res.CoalV != "alpha" || m2Res.NullIfV.Valid {
			t.Fatalf("conditional mismatch: %+v", m2Res)
		}
		if m2Res.RandUUID.IsZero() || m2Res.UUIDTs.IsZero() || m2Res.UUIDVer != 1 {
			t.Fatalf("UUID extract mismatch: %+v", m2Res)
		}
		if m2Res.ToCharV != "0010" || m2Res.ToDateV.String() != "2026-08-01" || m2Res.ToNumV.String() != "1234.50" ||
			m2Res.ToBinV != "1010" || m2Res.ToOctV != "12" || m2Res.TypeOfV != "bigint" || m2Res.DBName != "deform_e2e" ||
			m2Res.Nonnulls != 2 || m2Res.Nulls != 1 {
			t.Fatalf("formatting/system mismatch: %+v", m2Res)
		}
		if m2Res.EncHex != "68656c6c6f" || string(m2Res.DecHex) != "hello" || len(m2Res.SHA256B) != 32 ||
			m2Res.GetByte0 != 'h' || string(m2Res.SubstrB) != "ell" || m2Res.BitCnt <= 0 {
			t.Fatalf("binary/crypto mismatch: %+v", m2Res)
		}
	})
}

func TestPG18_StringMathUUIDCryptoAgg(t *testing.T) {
	forEachPG18Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		setupPGFnRows(t, env)

		type pg18Res struct {
			Folded      string
			FoldedASCII string
			Gamma5      float64
			LGamma5     float64
			V4          pg.UUID
			V7          pg.UUID
			V7Shift     pg.UUID
			V7Ver       int64
			V7Ts        time.Time
			CRC32V      int64
			CRC32CV     int64
			RevBytes    []byte
		}
		rawHello := pg.TypedVal([]byte("hello"), pg.TypeBytea)
		shiftIv := pg.TypedVal(pg.IntervalFromDuration(-1*time.Hour), pg.TypeInterval)

		r18, err := env.Client.Select(func(r *deform.Row) pg18Res {
			v7 := pg.UUIDv7()
			return pg18Res{
				Folded:      r.Get(pg.Casefold(pg.Collate(pg.TypedVal("Straße", pg.TypeText), "pg_unicode_fast"))),
				FoldedASCII: r.Get(pg.Casefold(pg.TypedVal("HeLLo", pg.TypeText))),
				Gamma5:      r.Get(pg.Gamma(pg.TypedVal(5.0, pg.TypeDoublePrecision))),
				LGamma5:     r.Get(pg.LGamma(pg.TypedVal(5.0, pg.TypeDoublePrecision))),
				V4:          r.Get(pg.UUIDv4()),
				V7:          r.Get(v7),
				V7Shift:     r.Get(pg.UUIDv7Shift(shiftIv)),
				V7Ver:       r.Get(pg.UUIDExtractVersion(v7)),
				V7Ts:        r.Get(pg.UUIDExtractTimestamp(v7)),
				CRC32V:      r.Get(pg.CRC32(rawHello)),
				CRC32CV:     r.Get(pg.CRC32C(rawHello)),
				RevBytes:    r.Get(pg.ReverseBytes(pg.TypedVal([]byte{0x01, 0x02, 0x03}, pg.TypeBytea))),
			}
		}).One(ctx)
		if err != nil {
			t.Fatalf("PG18 scalar functions failed: %v", err)
		}
		if r18.Folded != "strasse" || r18.FoldedASCII != "hello" {
			t.Fatalf("PG18 casefold = (%q, %q), want (strasse, hello)", r18.Folded, r18.FoldedASCII)
		}
		if math.Abs(r18.Gamma5-24.0) > 1e-9 || math.Abs(r18.LGamma5-math.Log(24.0)) > 1e-9 {
			t.Fatalf("PG18 gamma/lgamma(5) = (%v, %v), want (24, ln(24))", r18.Gamma5, r18.LGamma5)
		}
		if r18.V4.IsZero() || r18.V7.IsZero() || r18.V7Shift.IsZero() || r18.V7Ver != 7 || r18.V7Ts.IsZero() {
			t.Fatalf("PG18 uuid mismatch: %+v", r18)
		}
		if r18.CRC32V == 0 || r18.CRC32CV == 0 || !reflect.DeepEqual(r18.RevBytes, []byte{0x03, 0x02, 0x01}) {
			t.Fatalf("PG18 crc32/crc32c/reverse(bytea) = (%d, %d, %x)", r18.CRC32V, r18.CRC32CV, r18.RevBytes)
		}

		// PG18 MIN/MAX on bytea!
		type minMaxBytea struct {
			MinB []byte
			MaxB []byte
		}
		mm, err := env.Client.Select(func(r *deform.Row) minMaxBytea {
			return minMaxBytea{
				MinB: r.Get(deform.Min(pgFnRows.Bin)),
				MaxB: r.Get(deform.Max(pgFnRows.Bin)),
			}
		}).From(pgFnRows).One(ctx)
		if err != nil {
			t.Fatalf("PG18 MIN/MAX(bytea) failed: %v", err)
		}
		if !reflect.DeepEqual(mm.MinB, []byte{0x01, 0x02, 0x03}) || string(mm.MaxB) != "xyz" {
			t.Fatalf("PG18 MIN/MAX(bytea) = (%x, %s), want (010203, xyz)", mm.MinB, mm.MaxB)
		}
	})
}

func TestPG17_18_AggregatesAndWindows(t *testing.T) {
	forEachPG1718Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		setupPGFnRows(t, env)

		// 1. Comprehensive Aggregates + Filter + OrderBy + WithinGroup + Count/Page wrapping.
		type aggRes struct {
			AnyGrp      string
			ArrI64      pg.Array[int64]
			BitAndV     int64
			BitOrV      int64
			BitXorV     int64
			BoolAndV    bool
			BoolOrV     bool
			EveryV      bool
			CorrV       float64
			CovarPopV   float64
			CovarSampV  float64
			JSONArrV    pg.RawJSON
			JSONBArrV   pg.RawJSON
			JSONObjV    pg.RawJSON
			JSONArrSQL  pg.RawJSON
			JSONObjSQL  pg.RawJSON
			RangeAggV   pg.Multirange[int32]
			RangeIntV   pg.Range[int32]
			RegrCountV  int64
			RegrSlopeV  float64
			StddevV     float64
			StddevPopV  float64
			StddevSampV float64
			StrAggV     string
			VarPopV     float64
			VarSampV    float64
			VarianceV   float64
			XMLAggV     pg.XML
			ModeI64     int64
			PCont50     float64
			PDisc50     int64
			RankWithinV int64
			DenseWithin int64
			PctWithin   float64
			CumeWithin  float64
		}
		aggQ := env.Client.Select(func(r *deform.Row) aggRes {
			return aggRes{
				AnyGrp:      r.Get(pg.AnyValue(pgFnRows.Grp)),
				ArrI64:      r.Get(pg.ArrayAgg(pgFnRows.I64).Distinct().OrderBy(pgFnRows.I64.Asc())),
				BitAndV:     r.Get(pg.BitAndAgg(pgFnRows.I64)),
				BitOrV:      r.Get(pg.BitOrAgg(pgFnRows.I64)),
				BitXorV:     r.Get(pg.BitXorAgg(pgFnRows.I64)),
				BoolAndV:    r.Get(pg.BoolAnd(pgFnRows.Flag)),
				BoolOrV:     r.Get(pg.BoolOr(pgFnRows.Flag)),
				EveryV:      r.Get(pg.Every(pgFnRows.Flag)),
				CorrV:       r.Get(pg.Corr(pgFnRows.F64, pgFnRows.Weight)),
				CovarPopV:   r.Get(pg.CovarPop(pgFnRows.F64, pgFnRows.Weight)),
				CovarSampV:  r.Get(pg.CovarSamp(pgFnRows.F64, pgFnRows.Weight)),
				JSONArrV:    r.Get(pg.JSONAggStrict(pgFnRows.NullTxt)),
				JSONBArrV:   r.Get(pg.JSONBAggStrict(pgFnRows.NullTxt)),
				JSONObjV:    r.Get(pg.JSONBObjectAgg(pg.Cast[string](pgFnRows.ID, pg.TypeText), pgFnRows.I64)),
				JSONArrSQL:  r.Get(pg.JSONArrayAgg(pgFnRows.Grp).OrderBy(pgFnRows.ID.Asc())),
				JSONObjSQL:  r.Get(pg.JSONObjectAggSQL(pg.Cast[string](pgFnRows.ID, pg.TypeText), pgFnRows.I64)),
				RangeAggV:   r.Get(pg.RangeAgg[int32](pgFnRows.Span)),
				RangeIntV:   r.Get(pg.RangeIntersectAgg(pgFnRows.Span).Filter(pgFnRows.I64.Lte(20))),
				RegrCountV:  r.Get(pg.RegrCount(pgFnRows.F64, pgFnRows.Weight)),
				RegrSlopeV:  r.Get(pg.RegrSlope(pgFnRows.F64, pgFnRows.Weight)),
				StddevV:     r.Get(pg.Stddev(pgFnRows.F64)),
				StddevPopV:  r.Get(pg.StddevPop(pgFnRows.F64)),
				StddevSampV: r.Get(pg.StddevSamp(pgFnRows.F64)),
				StrAggV:     r.Get(pg.StringAgg(pgFnRows.Grp, deform.Val(",")).Filter(pgFnRows.Flag.Eq(true)).OrderBy(pgFnRows.ID.Asc())),
				VarPopV:     r.Get(pg.VarPop(pgFnRows.F64)),
				VarSampV:    r.Get(pg.VarSamp(pgFnRows.F64)),
				VarianceV:   r.Get(pg.Variance(pgFnRows.F64)),
				XMLAggV:     r.Get(pg.XMLAgg(pgFnRows.XMLDoc).OrderBy(pgFnRows.ID.Asc())),
				ModeI64:     r.Get(pg.Mode[int64]().WithinGroup(pgFnRows.I64.Asc())),
				PCont50:     r.Get(pg.PercentileCont(deform.Val(0.5)).WithinGroup(pgFnRows.F64.Asc())),
				PDisc50:     r.Get(pg.PercentileDisc[int64](deform.Val(0.5)).WithinGroup(pgFnRows.I64.Asc())),
				RankWithinV: r.Get(pg.RankWithin(deform.Val(25.0)).WithinGroup(pgFnRows.F64.Asc())),
				DenseWithin: r.Get(pg.DenseRankWithin(deform.Val(25.0)).WithinGroup(pgFnRows.F64.Asc())),
				PctWithin:   r.Get(pg.PercentRankWithin(deform.Val(25.0)).WithinGroup(pgFnRows.F64.Asc())),
				CumeWithin:  r.Get(pg.CumeDistWithin(deform.Val(25.0)).WithinGroup(pgFnRows.F64.Asc())),
			}
		}).From(pgFnRows)

		aRes, err := aggQ.One(ctx)
		if err != nil {
			t.Fatalf("Aggregates query failed: %v", err)
		}
		if !reflect.DeepEqual(aRes.ArrI64, pg.Array[int64]{10, 20, 40}) {
			t.Fatalf("ArrayAgg distinct = %v, want [10 20 40]", aRes.ArrI64)
		}
		if aRes.BoolAndV || !aRes.BoolOrV || aRes.EveryV || aRes.RegrCountV != 4 || math.Abs(aRes.CorrV-1.0) > 1e-9 || math.Abs(aRes.RegrSlopeV-10.0) > 1e-9 {
			t.Fatalf("bool/corr/regr mismatch: %+v", aRes)
		}
		if aRes.StrAggV != "eng,eng,ops" || aRes.ModeI64 != 20 || aRes.PCont50 != 25 || aRes.PDisc50 != 20 || aRes.RankWithinV != 3 {
			t.Fatalf("string_agg/ordered-set/hypothetical mismatch: %+v", aRes)
		}
		if aRes.RangeIntV != (pg.Range[int32]{Lower: 8, Upper: 10, LowerInc: true, UpperInc: false}) {
			t.Fatalf("RangeIntersectAgg = %+v, want [8,10)", aRes.RangeIntV)
		}

		// Verify AggregateAware Count() & Page() wrapping on ungrouped aggregate query.
		cnt, err := aggQ.Count(ctx)
		if err != nil || cnt != 1 {
			t.Fatalf("aggQ.Count = (%d, %v), want 1", cnt, err)
		}
		page, err := aggQ.Page(ctx, 1, 10)
		if err != nil || page.Total != 1 || len(page.Items) != 1 {
			t.Fatalf("aggQ.Page = (%+v, %v), want Total=1 Items=1", page, err)
		}

		// 2. Window functions + named WINDOW + GROUPS BETWEEN + EXCLUDE + Inherit.
		type winRow struct {
			ID         int64
			PctRank    float64
			Cume       float64
			Ntile2     int64
			FirstTxt   string
			LastTxt    string
			NthTxt     sql.Null[string]
			LagDef     int64
			LeadDef    int64
			GroupSum   int64
			ExcludeSum int64
		}
		baseWin := deform.Window().OrderBy(pgFnRows.I64.Asc())
		grpWin := deform.Window().
			Inherit("w_base").
			GroupsBetween(deform.Preceding(1), deform.CurrentRow).
			ExcludeCurrentRow()

		winRows, err := env.Client.Select(func(r *deform.Row) winRow {
			return winRow{
				ID:         r.Get(pgFnRows.ID),
				PctRank:    r.Get(pg.PercentRank().OverNamed("w_base")),
				Cume:       r.Get(pg.CumeDist().OverNamed("w_base")),
				Ntile2:     r.Get(pg.Ntile(2).OverNamed("w_base")),
				FirstTxt:   r.Get(pg.FirstValue(pgFnRows.Txt).OverNamed("w_base")),
				LastTxt:    r.Get(pg.LastValue(pgFnRows.Txt).Over(deform.Window().OrderBy(pgFnRows.ID.Asc()).RowsBetween(deform.UnboundedPreceding, deform.UnboundedFollowing))),
				NthTxt:     r.GetNull(pg.NthValue(pgFnRows.Txt, 2).Over(deform.Window().OrderBy(pgFnRows.ID.Asc()).RowsBetween(deform.UnboundedPreceding, deform.UnboundedFollowing))),
				LagDef:     r.Get(pg.LagDefault(pgFnRows.I64, 1, pg.TypedVal(int64(-1), pg.TypeBigInt)).Over(deform.Window().OrderBy(pgFnRows.ID.Asc()))),
				LeadDef:    r.Get(pg.LeadDefault(pgFnRows.I64, 1, pg.TypedVal(int64(-99), pg.TypeBigInt)).Over(deform.Window().OrderBy(pgFnRows.ID.Asc()))),
				GroupSum:   r.Get(deform.Coalesce(deform.Sum(pgFnRows.I64).Over(deform.Window().OrderBy(pgFnRows.I64.Asc()).GroupsBetween(deform.CurrentRow, deform.CurrentRow).ExcludeNoOthers()), deform.Val(int64(0)))),
				ExcludeSum: r.Get(deform.Coalesce(deform.Sum(pgFnRows.I64).OverNamed("w_grp"), deform.Val(int64(0)))),
			}
		}).
			From(pgFnRows).
			Window("w_base", baseWin).
			Window("w_grp", grpWin).
			OrderBy(pgFnRows.ID.Asc()).
			All(ctx)
		if err != nil {
			t.Fatalf("Window query failed: %v", err)
		}
		if len(winRows) != 4 {
			t.Fatalf("winRows len = %d, want 4", len(winRows))
		}
		if winRows[0].LagDef != -1 || winRows[3].LeadDef != -99 || winRows[0].LastTxt != "omega" || !winRows[0].NthTxt.Valid || winRows[0].NthTxt.V != "hello café 🚀" {
			t.Fatalf("window row[0]/row[3] mismatch: %+v / %+v", winRows[0], winRows[3])
		}
		// For row with I64=20 (ID=2 or ID=3), peer group has two 20s -> GroupSum=40; ExcludeCurrentRow over [10,20,20] gives 10+20=30.
		if winRows[1].GroupSum != 40 || winRows[1].ExcludeSum != 30 {
			t.Fatalf("GROUPS/EXCLUDE window row[1] = %+v, want GroupSum=40 ExcludeSum=30", winRows[1])
		}

		// 3. Prepared Select with pg functions.
		compWin := deform.MustCompileSelect(func(p *deform.Params[string]) *deform.SelectQuery[int64] {
			return env.Client.SelectCol(deform.Sum(pgFnRows.I64)).
				From(pgFnRows).
				Where(pg.Lower(pgFnRows.Grp).EqExpr(pg.Lower(p.Value()))).
				SelectQuery
		})
		prepWin, err := compWin.Prepare(ctx)
		if err != nil {
			t.Fatalf("CompileSelect Prepare failed: %v", err)
		}
		defer prepWin.Close()
		engSum, err := prepWin.One(ctx, "ENG")
		if err != nil || engSum != 30 {
			t.Fatalf("prepared Sum = (%d, %v), want 30", engSum, err)
		}
	})
}
