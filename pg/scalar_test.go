package pg_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/pg"
)

var scalarTable = deform.NewTable(struct {
	deform.Meta `table:"docs" schema:"public"`
	ID          deform.Col[int64]       `db:"id,pk,auto"`
	UID         deform.Col[pg.UUID]     `db:"uid"`
	Title       deform.Col[string]      `db:"title"`
	Slug        deform.Col[string]      `db:"slug"`
	Val         deform.Col[float64]     `db:"val"`
	Dec         deform.Col[pg.Numeric]  `db:"dec"`
	Raw         deform.Col[[]byte]      `db:"raw"`
	CreatedAt   deform.Col[time.Time]   `db:"created_at"`
	Span        deform.Col[pg.Interval] `db:"span"`
}{})

func TestStringFunctions(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	sqlStr, _, err := b.Select(func(r *deform.Row) struct{} {
		r.Get(pg.ASCII(scalarTable.Title))
		r.Get(pg.BitLength(scalarTable.Title))
		r.Get(pg.BTrim(scalarTable.Title, deform.Val(" ")))
		r.Get(pg.Casefold(scalarTable.Title))
		r.Get(pg.CharLength(scalarTable.Title))
		r.Get(pg.CharacterLength(scalarTable.Title))
		r.Get(pg.Chr(scalarTable.ID))
		r.Get(pg.Concat(scalarTable.Title, deform.Val("-"), scalarTable.ID))
		r.Get(pg.ConcatWS(deform.Val(","), scalarTable.Title, scalarTable.Slug))
		r.Get(pg.Format(deform.Val("%s:%s"), scalarTable.Title, scalarTable.Slug))
		r.Get(pg.Initcap(scalarTable.Title))
		r.Get(pg.Left(scalarTable.Title, deform.Val(3)))
		r.Get(pg.Length(scalarTable.Title))
		r.Get(pg.Lower(scalarTable.Title))
		r.Get(pg.LPad(scalarTable.Title, deform.Val(10), deform.Val("0")))
		r.Get(pg.LTrim(scalarTable.Title))
		r.Get(pg.MD5(scalarTable.Title))
		r.Get(pg.Normalize(scalarTable.Title, "NFC"))
		r.Get(pg.OctetLength(scalarTable.Title))
		r.Get(pg.Overlay(scalarTable.Title, deform.Val("X"), deform.Val(2), deform.Val(3)))
		r.Get(pg.ParseIdent(scalarTable.Title))
		r.Get(pg.Position(deform.Val("sub"), scalarTable.Title))
		r.Get(pg.QuoteIdent(scalarTable.Title))
		r.Get(pg.QuoteLiteral(scalarTable.Title))
		r.Get(pg.QuoteNullable(scalarTable.Title))
		r.Get(pg.RegexpCount(scalarTable.Title, deform.Val("[a-z]+")))
		r.Get(pg.RegexpInstr(scalarTable.Title, deform.Val("foo")))
		r.Get(pg.RegexpMatch(scalarTable.Title, deform.Val("(\\w+)")))
		r.Get(pg.RegexpMatches(scalarTable.Title, deform.Val("(\\w+)"), deform.Val("g")))
		r.Get(pg.RegexpReplace(scalarTable.Title, deform.Val("a"), deform.Val("b")))
		r.Get(pg.RegexpSplitToArray(scalarTable.Title, deform.Val(",")))
		r.Get(pg.RegexpSplitToTable(scalarTable.Title, deform.Val(",")))
		r.Get(pg.RegexpSubstr(scalarTable.Title, deform.Val("\\d+")))
		r.Get(pg.Repeat(scalarTable.Title, deform.Val(2)))
		r.Get(pg.Replace(scalarTable.Title, deform.Val("a"), deform.Val("b")))
		r.Get(pg.Reverse(scalarTable.Title))
		r.Get(pg.Right(scalarTable.Title, deform.Val(4)))
		r.Get(pg.RPad(scalarTable.Title, deform.Val(8)))
		r.Get(pg.RTrim(scalarTable.Title, deform.Val(".")))
		r.Get(pg.SplitPart(scalarTable.Title, deform.Val("/"), deform.Val(1)))
		r.Get(pg.Strpos(scalarTable.Title, deform.Val("x")))
		r.Get(pg.Substr(scalarTable.Title, deform.Val(1), deform.Val(5)))
		r.Get(pg.Substring(scalarTable.Title, deform.Val(2), deform.Val(4)))
		r.Get(pg.SubstringSimilar(scalarTable.Title, deform.Val("%a!_b%"), "!"))
		r.Get(pg.ToASCII(scalarTable.Title))
		r.Get(pg.ToHex(scalarTable.ID))
		r.Get(pg.Translate(scalarTable.Title, deform.Val("abc"), deform.Val("xyz")))
		r.Get(pg.Trim("BOTH", deform.Val("*"), scalarTable.Title))
		r.Get(pg.Trim("LEADING", nil, scalarTable.Title))
		r.Get(pg.Upper(scalarTable.Title))
		return struct{}{}
	}).From(scalarTable).Where(deform.And(
		pg.IsNormalized(scalarTable.Title, "NFKC"),
		pg.RegexpLike(scalarTable.Title, deform.Val("^a")),
		pg.StartsWith(scalarTable.Title, deform.Val("pre")),
		pg.UnicodeAssigned(scalarTable.Title),
	)).ToSQL()
	if err != nil {
		t.Fatalf("String functions ToSQL failed: %v", err)
	}
	for _, needle := range []string{
		`CASEFOLD("docs"."title")`,
		`NORMALIZE("docs"."title", NFC)`,
		`IS_NORMALIZED("docs"."title", 'NFKC')`,
		`OVERLAY("docs"."title" PLACING $8 FROM $9 FOR $10)`,
		`POSITION($11 IN "docs"."title")`,
		`SUBSTRING("docs"."title" FROM $33 FOR $34)`,
		`SUBSTRING("docs"."title" SIMILAR $35 ESCAPE '!')`,
		`TRIM(BOTH $38 FROM "docs"."title")`,
		`TRIM(LEADING FROM "docs"."title")`,
		`STARTS_WITH("docs"."title", $40)`,
		`UNICODE_ASSIGNED("docs"."title")`,
	} {
		if !strings.Contains(sqlStr, needle) {
			t.Fatalf("expected %q in SQL: %s", needle, sqlStr)
		}
	}

	// Validation rejections
	if _, _, err := b.SelectCol(pg.Normalize(scalarTable.Title, "BAD")).From(scalarTable).ToSQL(); err == nil {
		t.Fatal("expected error for invalid Normalize form")
	}
	if _, _, err := b.SelectCol(scalarTable.ID).From(scalarTable).Where(pg.IsNormalized(scalarTable.Title, "INVALID")).ToSQL(); err == nil {
		t.Fatal("expected error for invalid IsNormalized form")
	}
	if _, _, err := b.SelectCol(pg.Trim("DROP", nil, scalarTable.Title)).From(scalarTable).ToSQL(); err == nil {
		t.Fatal("expected error for invalid Trim mode")
	}
}

func TestMathFunctions(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	sqlStr, _, err := b.Select(func(r *deform.Row) struct{} {
		r.Get(pg.Abs(scalarTable.Val))
		r.Get(pg.Cbrt(scalarTable.Val))
		r.Get(pg.Ceil(scalarTable.Val))
		r.Get(pg.Ceiling(scalarTable.Val))
		r.Get(pg.Degrees(scalarTable.Val))
		r.Get(pg.DivFn(scalarTable.ID, deform.Val(int64(2))))
		r.Get(pg.Erf(scalarTable.Val))
		r.Get(pg.Erfc(scalarTable.Val))
		r.Get(pg.Exp(scalarTable.Val))
		r.Get(pg.Factorial(scalarTable.ID))
		r.Get(pg.Floor(scalarTable.Val))
		r.Get(pg.Gamma(scalarTable.Val))
		r.Get(pg.GCD(scalarTable.ID, deform.Val(int64(12))))
		r.Get(pg.LCM(scalarTable.ID, deform.Val(int64(12))))
		r.Get(pg.LGamma(scalarTable.Val))
		r.Get(pg.Ln(scalarTable.Val))
		r.Get(pg.Log1(scalarTable.Val))
		r.Get(pg.Log(deform.Val(2.0), scalarTable.Val))
		r.Get(pg.Log10(scalarTable.Val))
		r.Get(pg.MinScale(scalarTable.Dec))
		r.Get(pg.ModFn(scalarTable.ID, deform.Val(int64(5))))
		r.Get(pg.Pi())
		r.Get(pg.Power(scalarTable.Val, deform.Val(2.0)))
		r.Get(pg.Radians(scalarTable.Val))
		r.Get(pg.Random())
		r.Get(pg.RandomNormal(deform.Val(0.0), deform.Val(1.0)))
		r.Get(pg.Round(scalarTable.Val))
		r.Get(pg.RoundScale(scalarTable.Dec, deform.Val(2)))
		r.Get(pg.Scale(scalarTable.Dec))
		r.Get(pg.Sign(scalarTable.Val))
		r.Get(pg.Sqrt(scalarTable.Val))
		r.Get(pg.TrimScale(scalarTable.Dec))
		r.Get(pg.Trunc(scalarTable.Val))
		r.Get(pg.TruncScale(scalarTable.Dec, deform.Val(1)))
		r.Get(pg.WidthBucket(scalarTable.Val, deform.Val(0.0), deform.Val(10.0), deform.Val(5)))
		r.Get(pg.Acos(scalarTable.Val))
		r.Get(pg.Acosd(scalarTable.Val))
		r.Get(pg.Asin(scalarTable.Val))
		r.Get(pg.Asind(scalarTable.Val))
		r.Get(pg.Atan(scalarTable.Val))
		r.Get(pg.Atand(scalarTable.Val))
		r.Get(pg.Atan2(scalarTable.Val, deform.Val(1.0)))
		r.Get(pg.Atan2d(scalarTable.Val, deform.Val(1.0)))
		r.Get(pg.Cos(scalarTable.Val))
		r.Get(pg.Cosd(scalarTable.Val))
		r.Get(pg.Cot(scalarTable.Val))
		r.Get(pg.Cotd(scalarTable.Val))
		r.Get(pg.Sin(scalarTable.Val))
		r.Get(pg.Sind(scalarTable.Val))
		r.Get(pg.Tan(scalarTable.Val))
		r.Get(pg.Tand(scalarTable.Val))
		r.Get(pg.Sinh(scalarTable.Val))
		r.Get(pg.Cosh(scalarTable.Val))
		r.Get(pg.Tanh(scalarTable.Val))
		r.Get(pg.Asinh(scalarTable.Val))
		r.Get(pg.Acosh(scalarTable.Val))
		r.Get(pg.Atanh(scalarTable.Val))
		return struct{}{}
	}).From(scalarTable).ToSQL()
	if err != nil {
		t.Fatalf("Math functions ToSQL failed: %v", err)
	}
	for _, needle := range []string{
		`GAMMA("docs"."val")`,
		`LGAMMA("docs"."val")`,
		`RANDOM_NORMAL($7, $8)`,
		`WIDTH_BUCKET("docs"."val", $11, $12, $13)`,
		`ATAN2D("docs"."val", $15)`,
		`PI()`,
		`RANDOM()`,
	} {
		if !strings.Contains(sqlStr, needle) {
			t.Fatalf("expected %q in SQL: %s", needle, sqlStr)
		}
	}
}

func TestDateTimeFunctions(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	sqlStr, args, err := b.Select(func(r *deform.Row) struct{} {
		r.Get(pg.CurrentDate())
		r.Get(pg.CurrentTime())
		r.Get(pg.CurrentTimestamp())
		r.Get(pg.LocalTime())
		r.Get(pg.LocalTimestamp())
		r.Get(pg.CurrentTimeP(3))
		r.Get(pg.CurrentTimestampP(6))
		r.Get(pg.LocalTimeP(0))
		r.Get(pg.LocalTimestampP(2))
		r.Get(pg.Now())
		r.Get(pg.ClockTimestamp())
		r.Get(pg.StatementTimestamp())
		r.Get(pg.TransactionTimestamp())
		r.Get(pg.TimeOfDay())
		r.Get(pg.ToTimestamp(deform.Val(1700000000.0)))
		r.Get(pg.ToTimestampText(deform.Val("2026-01-01"), deform.Val("YYYY-MM-DD")))
		r.Get(pg.Extract("EPOCH", scalarTable.CreatedAt))
		r.Get(pg.DateTrunc("day", scalarTable.CreatedAt, "UTC"))
		r.Get(pg.DatePart("year", scalarTable.CreatedAt))
		r.Get(pg.DateBin(scalarTable.Span, scalarTable.CreatedAt, deform.Val(time.Unix(0, 0).UTC())))
		r.Get(pg.DateAdd(scalarTable.CreatedAt, scalarTable.Span, "UTC"))
		r.Get(pg.DateSubtract(scalarTable.CreatedAt, scalarTable.Span))
		r.Get(pg.Age(scalarTable.CreatedAt))
		r.Get(pg.JustifyDays(scalarTable.Span))
		r.Get(pg.JustifyHours(scalarTable.Span))
		r.Get(pg.JustifyInterval(scalarTable.Span))
		r.Get(pg.MakeDate(deform.Val(2026), deform.Val(12), deform.Val(9)))
		r.Get(pg.MakeTime(deform.Val(10), deform.Val(20), deform.Val(30.5)))
		r.Get(pg.MakeTimestamp(deform.Val(2026), deform.Val(12), deform.Val(9), deform.Val(10), deform.Val(20), deform.Val(30.5)))
		r.Get(pg.MakeTimestampTZ(deform.Val(2026), deform.Val(12), deform.Val(9), deform.Val(10), deform.Val(20), deform.Val(30.5), deform.Val("UTC")))
		r.Get(pg.MakeInterval(pg.IntervalDays(3), pg.IntervalHours(4)))
		return struct{}{}
	}).From(scalarTable).Where(pg.IsFinite(scalarTable.CreatedAt)).ToSQL()
	if err != nil {
		t.Fatalf("DateTime ToSQL failed: %v", err)
	}

	// Verify parameterless keywords have NO ()
	if strings.Contains(sqlStr, "CURRENT_DATE()") ||
		strings.Contains(sqlStr, "CURRENT_TIME()") ||
		strings.Contains(sqlStr, "CURRENT_TIMESTAMP()") ||
		strings.Contains(sqlStr, "LOCALTIME()") ||
		strings.Contains(sqlStr, "LOCALTIMESTAMP()") {
		t.Fatalf("parameterless datetime keywords must not emit (): %s", sqlStr)
	}
	for _, needle := range []string{
		`SELECT CURRENT_DATE, CURRENT_TIME, CURRENT_TIMESTAMP, LOCALTIME, LOCALTIMESTAMP, CURRENT_TIME(3), CURRENT_TIMESTAMP(6), LOCALTIME(0), LOCALTIMESTAMP(2)`,
		`EXTRACT(EPOCH FROM "docs"."created_at")`,
		`DATE_TRUNC($4, "docs"."created_at", $5)`,
		`DATE_BIN("docs"."span", "docs"."created_at", $7)`,
		`DATE_ADD("docs"."created_at", "docs"."span", $8)`,
		`DATE_SUBTRACT("docs"."created_at", "docs"."span")`,
		`MAKE_INTERVAL(days => $28, hours => $29)`,
		`WHERE ISFINITE("docs"."created_at")`,
	} {
		if !strings.Contains(sqlStr, needle) {
			t.Fatalf("expected %q in SQL: %s", needle, sqlStr)
		}
	}
	if len(args) != 29 {
		t.Fatalf("expected 29 args, got %d", len(args))
	}

	// Validation errors
	if _, _, err := b.SelectCol(pg.Extract("YEAR; DROP TABLE x", scalarTable.CreatedAt)).From(scalarTable).ToSQL(); err == nil {
		t.Fatal("expected error for invalid EXTRACT field")
	}
	if _, _, err := b.SelectCol(pg.CurrentTimestampP(7)).From(scalarTable).ToSQL(); err == nil {
		t.Fatal("expected error for out-of-range precision")
	}
}

func TestMiscUUIDBinaryCryptoFunctions(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	// SimpleCase immutability
	baseCase := pg.SimpleCase[string, int64](scalarTable.Title).When("a", deform.Val(int64(1)))
	branchA := baseCase.When("b", deform.Val(int64(2))).Else(deform.Val(int64(0)))
	branchB := baseCase.When("c", deform.Val(int64(3))).End()

	sqlStr, _, err := b.Select(func(r *deform.Row) struct{} {
		r.Get(pg.Greatest(scalarTable.ID, deform.Val(int64(0))))
		r.Get(pg.Least(scalarTable.ID, deform.Val(int64(100))))
		r.Get(branchA)
		r.Get(branchB)
		r.Get(pg.GenRandomUUID())
		r.Get(pg.UUIDv4())
		r.Get(pg.UUIDv7())
		r.Get(pg.UUIDv7Shift(scalarTable.Span))
		r.Get(pg.UUIDExtractTimestamp(scalarTable.UID))
		r.Get(pg.UUIDExtractVersion(scalarTable.UID))
		r.Get(pg.ToChar(scalarTable.CreatedAt, deform.Val("YYYY")))
		r.Get(pg.ToDate(scalarTable.Title, deform.Val("YYYY-MM-DD")))
		r.Get(pg.ToNumber(scalarTable.Title, deform.Val("999.99")))
		r.Get(pg.ToBin(scalarTable.ID))
		r.Get(pg.ToOct(scalarTable.ID))
		r.Get(pg.PGTypeOf(scalarTable.ID))
		r.Get(pg.CurrentDatabase())
		r.Get(pg.CurrentSchema())
		r.Get(pg.CurrentUser())
		r.Get(pg.SessionUser())
		r.Get(pg.Version())
		r.Get(pg.NumNonnulls(scalarTable.ID, scalarTable.Title))
		r.Get(pg.NumNulls(scalarTable.ID, scalarTable.Title))
		r.Get(pg.MergeAction())
		r.Get(pg.Encode(scalarTable.Raw, deform.Val("hex")))
		r.Get(pg.Decode(scalarTable.Title, deform.Val("hex")))
		r.Get(pg.Convert(scalarTable.Raw, deform.Val("UTF8"), deform.Val("LATIN1")))
		r.Get(pg.ConvertFrom(scalarTable.Raw, deform.Val("UTF8")))
		r.Get(pg.ConvertTo(scalarTable.Title, deform.Val("UTF8")))
		r.Get(pg.MD5Bytes(scalarTable.Raw))
		r.Get(pg.SHA224(scalarTable.Raw))
		r.Get(pg.SHA256(scalarTable.Raw))
		r.Get(pg.SHA384(scalarTable.Raw))
		r.Get(pg.SHA512(scalarTable.Raw))
		r.Get(pg.CRC32(scalarTable.Raw))
		r.Get(pg.CRC32C(scalarTable.Raw))
		r.Get(pg.GetBit(scalarTable.Raw, deform.Val(0)))
		r.Get(pg.SetBit(scalarTable.Raw, deform.Val(0), deform.Val(1)))
		r.Get(pg.GetByte(scalarTable.Raw, deform.Val(0)))
		r.Get(pg.SetByte(scalarTable.Raw, deform.Val(0), deform.Val(65)))
		r.Get(pg.BitCount(scalarTable.Raw))
		r.Get(pg.ReverseBytes(scalarTable.Raw))
		r.Get(pg.SubstrBytes(scalarTable.Raw, deform.Val(1), deform.Val(4)))
		r.Get(pg.OverlayBytes(scalarTable.Raw, deform.Val([]byte{1, 2}), deform.Val(1)))
		return struct{}{}
	}).From(scalarTable).ToSQL()
	if err != nil {
		t.Fatalf("Misc functions ToSQL failed: %v", err)
	}
	for _, needle := range []string{
		`GREATEST("docs"."id", $1)`,
		`LEAST("docs"."id", $2)`,
		`CASE "docs"."title" WHEN $3 THEN $4 WHEN $5 THEN $6 ELSE $7 END`,
		`CASE "docs"."title" WHEN $8 THEN $9 WHEN $10 THEN $11 END`,
		`GEN_RANDOM_UUID()`,
		`UUIDV4()`,
		`UUIDV7()`,
		`UUIDV7("docs"."span")`,
		`UUID_EXTRACT_TIMESTAMP("docs"."uid")`,
		`UUID_EXTRACT_VERSION("docs"."uid")`,
		`TO_BIN("docs"."id")`,
		`TO_OCT("docs"."id")`,
		`CURRENT_USER, SESSION_USER`,
		`NUM_NONNULLS("docs"."id", "docs"."title")`,
		`NUM_NULLS("docs"."id", "docs"."title")`,
		`MERGE_ACTION()`,
		`CRC32C("docs"."raw")`,
		`BIT_COUNT("docs"."raw")`,
		`REVERSE("docs"."raw")`,
	} {
		if !strings.Contains(sqlStr, needle) {
			t.Fatalf("expected %q in SQL: %s", needle, sqlStr)
		}
	}

	// Empty SimpleCase / Greatest / Least must fail
	if _, _, err := b.SelectCol(pg.SimpleCase[string, int64](scalarTable.Title).End()).From(scalarTable).ToSQL(); err == nil {
		t.Fatal("expected error for empty SimpleCase")
	}
	if _, _, err := b.SelectCol(pg.Greatest[int64]()).From(scalarTable).ToSQL(); err == nil {
		t.Fatal("expected error for empty Greatest")
	}
	if _, _, err := b.SelectCol(pg.Least[int64]()).From(scalarTable).ToSQL(); err == nil {
		t.Fatal("expected error for empty Least")
	}
}

func TestScalar_AggregateAwareAndSameOrderNode(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	// AggregateAware: pg.Abs(deform.Sum(scalarTable.Val))
	aggAbs := pg.Abs(deform.Sum(scalarTable.Val))
	cntSQL, _, err := b.SelectCol(aggAbs).From(scalarTable).ToCountSQL()
	if err != nil {
		t.Fatalf("ToCountSQL failed: %v", err)
	}
	if !strings.Contains(cntSQL, `FROM (SELECT COUNT(*) FROM "public"."docs") AS "_deform_cnt"`) {
		t.Fatalf("expected aggregate subquery wrap for pg.Abs(deform.Sum(...)), got: %s", cntSQL)
	}

	// SameOrderNode: pg.Lower(scalarTable.Title) in UNION ORDER BY
	u1 := b.SelectCol(pg.Lower(scalarTable.Title).As("lt")).From(scalarTable)
	u2 := b.SelectCol(scalarTable.Slug.As("lt")).From(scalarTable)
	uSQL, _, err := u1.Union(u2).OrderBy(pg.Lower(scalarTable.Title).Asc()).ToSQL()
	if err != nil {
		t.Fatalf("Union OrderBy failed: %v", err)
	}
	if !strings.Contains(uSQL, `ORDER BY "lt" ASC`) {
		t.Fatalf("expected compound ORDER BY rewrite to \"lt\", got: %s", uSQL)
	}
}
