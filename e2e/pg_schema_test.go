package e2e

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"net"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/pg"
)

type pgDocPayload struct {
	Title string   `json:"title"`
	Count int      `json:"count"`
	Tags  []string `json:"tags,omitempty"`
}

var pgAllTypesTable = deform.NewTable(struct {
	deform.Meta `table:"pg_all_types" schema:"deform_pg_ext"`
	ID          deform.Col[int64]                `db:"id,pk,auto"`
	I16         deform.Col[int16]                `db:"i16"`
	I32         deform.Col[int32]                `db:"i32"`
	I64         deform.Col[int64]                `db:"i64"`
	Num         deform.Col[pg.Numeric]           `db:"num"`
	Mon         deform.Col[pg.Money]             `db:"mon"`
	F32         deform.Col[float32]              `db:"f32"`
	F64         deform.Col[float64]              `db:"f64"`
	Flag        deform.Col[bool]                 `db:"flag"`
	VChar       deform.Col[string]               `db:"vchar"`
	FChar       deform.Col[string]               `db:"fchar"`
	Txt         deform.Col[string]               `db:"txt"`
	Bin         deform.Col[[]byte]               `db:"bin"`
	Dt          deform.Col[pg.Date]              `db:"dt"`
	Tm          deform.Col[pg.Time]              `db:"tm"`
	TmTZ        deform.Col[pg.Time]              `db:"tmtz"`
	TS          deform.Col[time.Time]            `db:"ts"`
	TSTZ        deform.Col[time.Time]            `db:"tstz"`
	Iv          deform.Col[pg.Interval]          `db:"iv"`
	UID         deform.Col[pg.UUID]              `db:"uid"`
	JRaw        deform.Col[pg.RawJSON]           `db:"jraw"`
	JBDoc       deform.JSONCol[pgDocPayload]     `db:"jbdoc"`
	IP          deform.Col[pg.Inet]              `db:"ip"`
	Net         deform.Col[pg.CIDR]              `db:"net"`
	Mac         deform.Col[pg.MacAddr]           `db:"mac"`
	R4          deform.Col[pg.Range[int32]]      `db:"r4"`
	R8          deform.Col[pg.Range[int64]]      `db:"r8"`
	RN          deform.Col[pg.Range[pg.Numeric]] `db:"rn"`
	RTS         deform.Col[pg.Range[time.Time]]  `db:"rts"`
	RTSTZ       deform.Col[pg.Range[time.Time]]  `db:"rtstz"`
	RDt         deform.Col[pg.Range[pg.Date]]    `db:"rdt"`
	MR4         deform.Col[pg.Multirange[int32]] `db:"mr4"`
	TSV         deform.Col[pg.TSVector]          `db:"tsv"`
	TSQ         deform.Col[pg.TSQuery]           `db:"tsq"`
	BitFixed    deform.Col[pg.Bit]               `db:"bit_fixed"`
	BitVar      deform.Col[pg.Bit]               `db:"bit_var"`
	XMLDoc      deform.Col[pg.XML]               `db:"xml_doc"`
	Pt          deform.Col[pg.Point]             `db:"pt"`
	Ln          deform.Col[pg.Line]              `db:"ln"`
	Ls          deform.Col[pg.Lseg]              `db:"ls"`
	Bx          deform.Col[pg.Box]               `db:"bx"`
	Pth         deform.Col[pg.Path]              `db:"pth"`
	Poly        deform.Col[pg.Polygon]           `db:"poly"`
	Circ        deform.Col[pg.Circle]            `db:"circ"`
	ArrI32      deform.Col[pg.Array[int32]]      `db:"arr_i32"`
	ArrTxt      deform.Col[pg.Array[string]]     `db:"arr_txt"`
	ArrUID      deform.Col[pg.Array[pg.UUID]]    `db:"arr_uid"`
	Status      deform.Col[pg.Enum]              `db:"status"`
	DoubleI32   deform.Col[int32]                `db:"double_i32,default"`
	NullTxt     deform.NullCol[string]           `db:"null_txt"`
	NullArr     deform.NullCol[pg.Array[string]] `db:"null_arr"`
	NullRange   deform.NullCol[pg.Range[int32]]  `db:"null_range"`
	NullDt      deform.NullCol[pg.Date]          `db:"null_dt"`
}{})

var pg18VirtualTable = deform.NewTable(struct {
	deform.Meta `table:"pg18_virtual_gen" schema:"deform_pg_ext"`
	ID          deform.Col[int64] `db:"id,pk,auto"`
	Base        deform.Col[int32] `db:"base"`
	Triple      deform.Col[int32] `db:"triple,default"`
}{})

func ensurePGAllTypesSchema(t *testing.T, env *PGTargetEnv) {
	t.Helper()
	env.CleanupDropTable(t, PGExtSchema+".pg_all_types")
	env.ExecDDL(t,
		`DROP TABLE IF EXISTS "deform_pg_ext"."pg_all_types"`,
		`DO $$ BEGIN
			IF NOT EXISTS (
				SELECT 1 FROM pg_type t
				JOIN pg_namespace n ON n.oid = t.typnamespace
				WHERE n.nspname = 'deform_pg_ext' AND t.typname = 'pg_status_enum'
			) THEN
				CREATE TYPE "deform_pg_ext"."pg_status_enum" AS ENUM ('pending', 'active', 'archived');
			END IF;
		END $$`,
		`CREATE TABLE "deform_pg_ext"."pg_all_types" (
			id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
			i16 SMALLINT NOT NULL,
			i32 INTEGER NOT NULL,
			i64 BIGINT NOT NULL,
			num NUMERIC(12,4) NOT NULL,
			mon MONEY NOT NULL,
			f32 REAL NOT NULL,
			f64 DOUBLE PRECISION NOT NULL,
			flag BOOLEAN NOT NULL,
			vchar VARCHAR(64) NOT NULL,
			fchar CHAR(8) NOT NULL,
			txt TEXT NOT NULL,
			bin BYTEA NOT NULL,
			dt DATE NOT NULL,
			tm TIME(6) NOT NULL,
			tmtz TIMETZ(6) NOT NULL,
			ts TIMESTAMP(6) NOT NULL,
			tstz TIMESTAMPTZ(6) NOT NULL,
			iv INTERVAL NOT NULL,
			uid UUID NOT NULL,
			jraw JSON NOT NULL,
			jbdoc JSONB NOT NULL,
			ip INET NOT NULL,
			net CIDR NOT NULL,
			mac MACADDR NOT NULL,
			r4 INT4RANGE NOT NULL,
			r8 INT8RANGE NOT NULL,
			rn NUMRANGE NOT NULL,
			rts TSRANGE NOT NULL,
			rtstz TSTZRANGE NOT NULL,
			rdt DATERANGE NOT NULL,
			mr4 INT4MULTIRANGE NOT NULL,
			tsv TSVECTOR NOT NULL,
			tsq TSQUERY NOT NULL,
			bit_fixed BIT(4) NOT NULL,
			bit_var VARBIT(16) NOT NULL,
			xml_doc XML NOT NULL,
			pt POINT NOT NULL,
			ln LINE NOT NULL,
			ls LSEG NOT NULL,
			bx BOX NOT NULL,
			pth PATH NOT NULL,
			poly POLYGON NOT NULL,
			circ CIRCLE NOT NULL,
			arr_i32 INT4[] NOT NULL,
			arr_txt TEXT[] NOT NULL,
			arr_uid UUID[] NOT NULL,
			status "deform_pg_ext"."pg_status_enum" NOT NULL,
			double_i32 INTEGER GENERATED ALWAYS AS (i32 * 2) STORED,
			null_txt TEXT,
			null_arr TEXT[],
			null_range INT4RANGE,
			null_dt DATE
		)`,
	)
}

func TestPG17_18_SchemaAndAllTypesRoundtrip(t *testing.T) {
	forEachPG1718Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		ensurePGAllTypesSchema(t, env)

		uid1 := pg.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")
		uid2 := pg.MustParseUUID("6ba7b810-9dad-11d1-80b4-00c04fd430c8")
		tsVal := time.Date(2026, 6, 15, 14, 30, 45, 123456000, time.UTC)
		tsEnd := time.Date(2026, 6, 16, 14, 30, 45, 0, time.UTC)
		dt1 := pg.NewDate(2026, time.June, 15)
		dt2 := pg.NewDate(2026, time.June, 20)
		tm1 := pg.MustTime("14:30:45.123456")
		tmtz1 := pg.MustTime("14:30:45.123456+00")
		iv1 := pg.NewInterval(14, 3, 5*int64(time.Hour/time.Microsecond))
		ip1, _ := pg.ParseInet("192.168.10.42/24")
		cidr1, _ := pg.ParseCIDR("10.20.0.0/16")
		mac1, _ := pg.ParseMacAddr("08:00:2b:01:02:03")

		r4 := pg.NewRange[int32](10, 20, true, false)
		r8 := pg.NewRange[int64](1000, 2000, true, false)
		rn := pg.NewRange(pg.MustNumeric("1.25"), pg.MustNumeric("9.75"), true, true)
		rts := pg.NewRange(tsVal, tsEnd, true, false)
		rtstz := pg.NewRange(tsVal, tsEnd, true, false)
		rdt := pg.NewRange(dt1, dt2, true, false)
		mr4 := pg.Multirange[int32]{
			pg.NewRange[int32](1, 5, true, false),
			pg.NewRange[int32](10, 20, true, false),
		}

		pt := pg.NewPoint(1.5, 2.5)
		ln := pg.NewLine(1, -1, 0)
		ls := pg.NewLseg(pg.NewPoint(0, 0), pg.NewPoint(3, 4))
		bx := pg.NewBox(pg.NewPoint(5, 6), pg.NewPoint(1, 2))
		pth := pg.NewPath(true, pg.NewPoint(0, 0), pg.NewPoint(2, 0), pg.NewPoint(2, 2))
		poly := pg.NewPolygon(pg.NewPoint(0, 0), pg.NewPoint(4, 0), pg.NewPoint(4, 3), pg.NewPoint(0, 3))
		circ := pg.NewCircle(pg.NewPoint(3, 4), 5)

		doc1 := pgDocPayload{Title: "PostgreSQL Guide 🚀", Count: 42, Tags: []string{"pg17", "pg18"}}
		injPayload := "O'Reilly '; DROP TABLE \"deform_pg_ext\".\"pg_all_types\"; -- 東京 café"

		// 1. INSERT ... RETURNING full row via Row.Get & Row.GetNull.
		type fullRow struct {
			ID        int64
			I16       int16
			I32       int32
			I64       int64
			Num       pg.Numeric
			Mon       pg.Money
			F32       float32
			F64       float64
			Flag      bool
			VChar     string
			FChar     string
			Txt       string
			Bin       []byte
			Dt        pg.Date
			Tm        pg.Time
			TmTZ      pg.Time
			TS        time.Time
			TSTZ      time.Time
			Iv        pg.Interval
			UID       pg.UUID
			JRaw      pg.RawJSON
			JBDoc     pgDocPayload
			IP        pg.Inet
			Net       pg.CIDR
			Mac       pg.MacAddr
			R4        pg.Range[int32]
			R8        pg.Range[int64]
			RN        pg.Range[pg.Numeric]
			RTS       pg.Range[time.Time]
			RTSTZ     pg.Range[time.Time]
			RDt       pg.Range[pg.Date]
			MR4       pg.Multirange[int32]
			TSV       pg.TSVector
			TSQ       pg.TSQuery
			BitFixed  pg.Bit
			BitVar    pg.Bit
			XMLDoc    pg.XML
			Pt        pg.Point
			Ln        pg.Line
			Ls        pg.Lseg
			Bx        pg.Box
			Pth       pg.Path
			Poly      pg.Polygon
			Circ      pg.Circle
			ArrI32    pg.Array[int32]
			ArrTxt    pg.Array[string]
			ArrUID    pg.Array[pg.UUID]
			Status    pg.Enum
			DoubleI32 int32
			NullTxt   sql.Null[string]
			NullArr   sql.Null[pg.Array[string]]
			NullRange sql.Null[pg.Range[int32]]
			NullDt    sql.Null[pg.Date]
		}

		readFullRow := func(r *deform.Row) fullRow {
			return fullRow{
				ID:        r.Get(pgAllTypesTable.ID),
				I16:       r.Get(pgAllTypesTable.I16),
				I32:       r.Get(pgAllTypesTable.I32),
				I64:       r.Get(pgAllTypesTable.I64),
				Num:       r.Get(pgAllTypesTable.Num),
				Mon:       r.Get(pgAllTypesTable.Mon),
				F32:       r.Get(pgAllTypesTable.F32),
				F64:       r.Get(pgAllTypesTable.F64),
				Flag:      r.Get(pgAllTypesTable.Flag),
				VChar:     r.Get(pgAllTypesTable.VChar),
				FChar:     r.Get(pgAllTypesTable.FChar),
				Txt:       r.Get(pgAllTypesTable.Txt),
				Bin:       r.Get(pgAllTypesTable.Bin),
				Dt:        r.Get(pgAllTypesTable.Dt),
				Tm:        r.Get(pgAllTypesTable.Tm),
				TmTZ:      r.Get(pgAllTypesTable.TmTZ),
				TS:        r.Get(pgAllTypesTable.TS),
				TSTZ:      r.Get(pgAllTypesTable.TSTZ),
				Iv:        r.Get(pgAllTypesTable.Iv),
				UID:       r.Get(pgAllTypesTable.UID),
				JRaw:      r.Get(pgAllTypesTable.JRaw),
				JBDoc:     r.GetJSON(pgAllTypesTable.JBDoc),
				IP:        r.Get(pgAllTypesTable.IP),
				Net:       r.Get(pgAllTypesTable.Net),
				Mac:       r.Get(pgAllTypesTable.Mac),
				R4:        r.Get(pgAllTypesTable.R4),
				R8:        r.Get(pgAllTypesTable.R8),
				RN:        r.Get(pgAllTypesTable.RN),
				RTS:       r.Get(pgAllTypesTable.RTS),
				RTSTZ:     r.Get(pgAllTypesTable.RTSTZ),
				RDt:       r.Get(pgAllTypesTable.RDt),
				MR4:       r.Get(pgAllTypesTable.MR4),
				TSV:       r.Get(pgAllTypesTable.TSV),
				TSQ:       r.Get(pgAllTypesTable.TSQ),
				BitFixed:  r.Get(pgAllTypesTable.BitFixed),
				BitVar:    r.Get(pgAllTypesTable.BitVar),
				XMLDoc:    r.Get(pgAllTypesTable.XMLDoc),
				Pt:        r.Get(pgAllTypesTable.Pt),
				Ln:        r.Get(pgAllTypesTable.Ln),
				Ls:        r.Get(pgAllTypesTable.Ls),
				Bx:        r.Get(pgAllTypesTable.Bx),
				Pth:       r.Get(pgAllTypesTable.Pth),
				Poly:      r.Get(pgAllTypesTable.Poly),
				Circ:      r.Get(pgAllTypesTable.Circ),
				ArrI32:    r.Get(pgAllTypesTable.ArrI32),
				ArrTxt:    r.Get(pgAllTypesTable.ArrTxt),
				ArrUID:    r.Get(pgAllTypesTable.ArrUID),
				Status:    r.Get(pgAllTypesTable.Status),
				DoubleI32: r.Get(pgAllTypesTable.DoubleI32),
				NullTxt:   r.GetNull(pgAllTypesTable.NullTxt),
				NullArr:   r.GetNull(pgAllTypesTable.NullArr),
				NullRange: r.GetNull(pgAllTypesTable.NullRange),
				NullDt:    r.GetNull(pgAllTypesTable.NullDt),
			}
		}

		inserted, err := env.Client.Insert(pgAllTypesTable).
			Set(pgAllTypesTable.I16, int16(-32000)).
			Set(pgAllTypesTable.I32, int32(21)).
			Set(pgAllTypesTable.I64, int64(9000000000001)).
			Set(pgAllTypesTable.Num, pg.MustNumeric("12345.6789")).
			Set(pgAllTypesTable.Mon, pg.MustMoney("99.50")).
			Set(pgAllTypesTable.F32, float32(1.25)).
			Set(pgAllTypesTable.F64, 3.1415926535).
			Set(pgAllTypesTable.Flag, true).
			Set(pgAllTypesTable.VChar, "café-vchar").
			Set(pgAllTypesTable.FChar, "abc").
			Set(pgAllTypesTable.Txt, injPayload).
			Set(pgAllTypesTable.Bin, []byte{0x00, 0xde, 0xad, 0xbe, 0xef}).
			Set(pgAllTypesTable.Dt, dt1).
			Set(pgAllTypesTable.Tm, tm1).
			Set(pgAllTypesTable.TmTZ, tmtz1).
			Set(pgAllTypesTable.TS, tsVal).
			Set(pgAllTypesTable.TSTZ, tsVal).
			Set(pgAllTypesTable.Iv, iv1).
			Set(pgAllTypesTable.UID, uid1).
			Set(pgAllTypesTable.JRaw, pg.RawJSON(`{"k":"v"}`)).
			SetJSON(pgAllTypesTable.JBDoc, doc1).
			Set(pgAllTypesTable.IP, ip1).
			Set(pgAllTypesTable.Net, cidr1).
			Set(pgAllTypesTable.Mac, mac1).
			Set(pgAllTypesTable.R4, r4).
			Set(pgAllTypesTable.R8, r8).
			Set(pgAllTypesTable.RN, rn).
			Set(pgAllTypesTable.RTS, rts).
			Set(pgAllTypesTable.RTSTZ, rtstz).
			Set(pgAllTypesTable.RDt, rdt).
			Set(pgAllTypesTable.MR4, mr4).
			SetExpr(pgAllTypesTable.TSV, pg.ToTSVector(deform.Val("PostgreSQL full text search"))).
			SetExpr(pgAllTypesTable.TSQ, pg.ToTSQuery(deform.Val("postgresql & search"))).
			SetExpr(pgAllTypesTable.BitFixed, pg.Cast[pg.Bit](deform.Val("1010"), pg.CustomType("bit(4)"))).
			SetExpr(pgAllTypesTable.BitVar, pg.Cast[pg.Bit](deform.Val("110011"), pg.CustomType("varbit(16)"))).
			Set(pgAllTypesTable.XMLDoc, pg.XML(`<root id="1">hello</root>`)).
			Set(pgAllTypesTable.Pt, pt).
			Set(pgAllTypesTable.Ln, ln).
			Set(pgAllTypesTable.Ls, ls).
			Set(pgAllTypesTable.Bx, bx).
			Set(pgAllTypesTable.Pth, pth).
			Set(pgAllTypesTable.Poly, poly).
			Set(pgAllTypesTable.Circ, circ).
			Set(pgAllTypesTable.ArrI32, pg.Array[int32]{1, 2, 3}).
			Set(pgAllTypesTable.ArrTxt, pg.Array[string]{"alpha", "O'Brien", "東京"}).
			Set(pgAllTypesTable.ArrUID, pg.Array[pg.UUID]{uid1, uid2}).
			SetExpr(pgAllTypesTable.Status, pg.CastColon[pg.Enum](deform.Val("active"), pg.CustomType(`"deform_pg_ext"."pg_status_enum"`))).
			SetNull(pgAllTypesTable.NullTxt).
			SetNull(pgAllTypesTable.NullArr).
			SetNull(pgAllTypesTable.NullRange).
			SetNull(pgAllTypesTable.NullDt).
			Returning(readFullRow).
			One(ctx)
		if err != nil {
			t.Fatalf("INSERT RETURNING full row failed: %v", err)
		}

		// Verify exact roundtrip values on INSERT RETURNING and SELECT.
		selected, err := env.Client.Select(readFullRow).
			From(pgAllTypesTable).
			Where(pgAllTypesTable.ID.Eq(inserted.ID)).
			One(ctx)
		if err != nil {
			t.Fatalf("SELECT full row failed: %v", err)
		}

		for _, got := range []fullRow{inserted, selected} {
			if got.I16 != -32000 || got.I32 != 21 || got.I64 != 9000000000001 {
				t.Fatalf("int mismatch: %d %d %d", got.I16, got.I32, got.I64)
			}
			if got.DoubleI32 != 42 {
				t.Fatalf("generated STORED column double_i32 = %d, want 42", got.DoubleI32)
			}
			if got.Num.String() != "12345.6789" {
				t.Fatalf("Num = %q, want 12345.6789", got.Num.String())
			}
			if !strings.Contains(got.Mon.String(), "99.50") {
				t.Fatalf("Mon = %q, want 99.50", got.Mon.String())
			}
			if got.F32 != 1.25 || math.Abs(got.F64-3.1415926535) > 1e-9 || !got.Flag {
				t.Fatalf("float/bool mismatch: %v %v %v", got.F32, got.F64, got.Flag)
			}
			if got.VChar != "café-vchar" || got.FChar != "abc     " || got.Txt != injPayload {
				t.Fatalf("string mismatch: vchar=%q fchar=%q txt=%q", got.VChar, got.FChar, got.Txt)
			}
			if !reflect.DeepEqual(got.Bin, []byte{0x00, 0xde, 0xad, 0xbe, 0xef}) {
				t.Fatalf("bytea mismatch: %x", got.Bin)
			}
			if got.Dt.String() != "2026-06-15" {
				t.Fatalf("Date = %q", got.Dt.String())
			}
			if !strings.HasPrefix(got.Tm.String(), "14:30:45.123456") || !strings.HasPrefix(got.TmTZ.String(), "14:30:45.123456") {
				t.Fatalf("Time/TimeTZ = %q / %q", got.Tm.String(), got.TmTZ.String())
			}
			if !got.TS.UTC().Equal(tsVal) || !got.TSTZ.UTC().Equal(tsVal) {
				t.Fatalf("TS/TSTZ = %v / %v, want %v", got.TS, got.TSTZ, tsVal)
			}
			if got.Iv.Months != 14 || got.Iv.Days != 3 || got.Iv.Microseconds != 5*int64(time.Hour/time.Microsecond) {
				t.Fatalf("Interval = %+v", got.Iv)
			}
			if got.UID != uid1 {
				t.Fatalf("UUID = %s, want %s", got.UID, uid1)
			}
			if string(got.JRaw) != `{"k":"v"}` || !reflect.DeepEqual(got.JBDoc, doc1) {
				t.Fatalf("JSON/JSONB = %s / %+v", got.JRaw, got.JBDoc)
			}
			if got.IP.Prefix != netip.MustParsePrefix("192.168.10.42/24") {
				t.Fatalf("Inet = %+v", got.IP)
			}
			if got.Net.Prefix != netip.MustParsePrefix("10.20.0.0/16") {
				t.Fatalf("CIDR = %+v", got.Net)
			}
			if !got.Mac.Valid || net.HardwareAddr(got.Mac.Addr).String() != "08:00:2b:01:02:03" {
				t.Fatalf("MacAddr = %+v", got.Mac)
			}
			if got.R4 != r4 || got.R8 != r8 {
				t.Fatalf("R4/R8 = %+v / %+v", got.R4, got.R8)
			}
			if got.RN.Lower.String() != "1.25" || got.RN.Upper.String() != "9.75" || !got.RN.LowerInc || !got.RN.UpperInc {
				t.Fatalf("NumRange = %+v", got.RN)
			}
			if !got.RTS.Lower.UTC().Equal(tsVal) || !got.RTS.Upper.UTC().Equal(tsEnd) {
				t.Fatalf("TSRange = %+v", got.RTS)
			}
			if !got.RTSTZ.Lower.UTC().Equal(tsVal) || !got.RTSTZ.Upper.UTC().Equal(tsEnd) {
				t.Fatalf("TSTZRange = %+v", got.RTSTZ)
			}
			if got.RDt.Lower.String() != "2026-06-15" || got.RDt.Upper.String() != "2026-06-20" {
				t.Fatalf("DateRange = %+v", got.RDt)
			}
			if !reflect.DeepEqual(got.MR4, mr4) {
				t.Fatalf("Multirange = %+v, want %+v", got.MR4, mr4)
			}
			if !strings.Contains(string(got.TSV), "postgresql") || !strings.Contains(string(got.TSQ), "postgresql") {
				t.Fatalf("FTS = %q / %q", got.TSV, got.TSQ)
			}
			if got.BitFixed.Raw != "1010" || got.BitVar.Raw != "110011" {
				t.Fatalf("Bit = %q / %q", got.BitFixed.Raw, got.BitVar.Raw)
			}
			if string(got.XMLDoc) != `<root id="1">hello</root>` {
				t.Fatalf("XML = %q", got.XMLDoc)
			}
			if got.Pt != pt || got.Ln != ln || got.Ls != ls || got.Bx != bx || got.Circ != circ {
				t.Fatalf("Geom mismatch: pt=%+v ln=%+v ls=%+v bx=%+v circ=%+v", got.Pt, got.Ln, got.Ls, got.Bx, got.Circ)
			}
			if !got.Pth.Closed || !reflect.DeepEqual(got.Pth.Points, pth.Points) || !reflect.DeepEqual(got.Poly.Points, poly.Points) {
				t.Fatalf("Path/Poly = %+v / %+v", got.Pth, got.Poly)
			}
			if !reflect.DeepEqual(got.ArrI32, pg.Array[int32]{1, 2, 3}) ||
				!reflect.DeepEqual(got.ArrTxt, pg.Array[string]{"alpha", "O'Brien", "東京"}) ||
				!reflect.DeepEqual(got.ArrUID, pg.Array[pg.UUID]{uid1, uid2}) {
				t.Fatalf("Arrays = %v / %v / %v", got.ArrI32, got.ArrTxt, got.ArrUID)
			}
			if got.Status != pg.Enum("active") {
				t.Fatalf("Enum = %q, want active", got.Status)
			}
			if got.NullTxt.Valid || got.NullArr.Valid || got.NullRange.Valid || got.NullDt.Valid {
				t.Fatalf("expected NULL nullable fields, got %+v %+v %+v %+v", got.NullTxt, got.NullArr, got.NullRange, got.NullDt)
			}
		}

		// 2. UPDATE ... RETURNING with empty array, empty range, unbounded range, Infinity/NegInfinity dates, and TypedVal/Cast.
		unboundedR4 := pg.Range[int32]{Lower: 5, LowerInc: true, UpperInf: true}
		updated, err := env.Client.Update(pgAllTypesTable).
			Set(pgAllTypesTable.I32, int32(50)).
			Set(pgAllTypesTable.ArrTxt, pg.Array[string]{}).
			Set(pgAllTypesTable.R4, pg.EmptyRange[int32]()).
			Set(pgAllTypesTable.Dt, pg.InfinityDate()).
			Set(pgAllTypesTable.NullDt, pg.NegInfinityDate()).
			Set(pgAllTypesTable.NullRange, unboundedR4).
			Set(pgAllTypesTable.NullArr, pg.Array[string](nil)). // nil pg.Array -> SQL NULL
			SetExpr(pgAllTypesTable.Status, pg.Cast[pg.Enum](deform.Val("archived"), pg.CustomType(`"deform_pg_ext"."pg_status_enum"`))).
			SetExpr(pgAllTypesTable.NullTxt, pg.TypedVal("casted-text", pg.TypeText)).
			Where(pgAllTypesTable.ID.Eq(inserted.ID)).
			Returning(readFullRow).
			One(ctx)
		if err != nil {
			t.Fatalf("UPDATE RETURNING edge cases failed: %v", err)
		}
		if updated.DoubleI32 != 100 {
			t.Fatalf("updated generated double_i32 = %d, want 100", updated.DoubleI32)
		}
		if updated.ArrTxt == nil || len(updated.ArrTxt) != 0 {
			t.Fatalf("empty Array[string] = %#v, want non-nil empty slice", updated.ArrTxt)
		}
		if !updated.R4.Empty {
			t.Fatalf("empty Range[int32] = %+v, want Empty=true", updated.R4)
		}
		if updated.Dt.InfinityModifier != pg.Infinity || !updated.NullDt.Valid || updated.NullDt.V.InfinityModifier != pg.NegativeInfinity {
			t.Fatalf("infinity dates = (%+v, %+v)", updated.Dt, updated.NullDt)
		}
		if !updated.NullRange.Valid || updated.NullRange.V.Lower != 5 || !updated.NullRange.V.LowerInc || !updated.NullRange.V.UpperInf {
			t.Fatalf("unbounded range = %+v", updated.NullRange)
		}
		if updated.NullArr.Valid {
			t.Fatalf("nil Array[string] scanned as Valid=true: %+v", updated.NullArr)
		}
		if !updated.NullTxt.Valid || updated.NullTxt.V != "casted-text" {
			t.Fatalf("NullTxt = %+v, want casted-text", updated.NullTxt)
		}
		if updated.Status != "archived" {
			t.Fatalf("Status = %q, want archived", updated.Status)
		}

		// 3. Transaction rollback leaves row unchanged.
		rbErr := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			if _, err := env.Client.Update(pgAllTypesTable).
				Set(pgAllTypesTable.I32, int32(999)).
				Where(pgAllTypesTable.ID.Eq(inserted.ID)).
				Exec(txCtx); err != nil {
				return err
			}
			return errors.New("force rollback")
		})
		if rbErr == nil {
			t.Fatal("expected rollback error")
		}
		afterRB, err := env.Client.SelectCol(pgAllTypesTable.I32).From(pgAllTypesTable).Where(pgAllTypesTable.ID.Eq(inserted.ID)).One(ctx)
		if err != nil || afterRB != 50 {
			t.Fatalf("post-rollback i32 = (%d, %v), want (50, nil)", afterRB, err)
		}

		// 4. Prepared / Compiled Select, Exec, and Returning.
		compSel := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[pg.UUID] {
			return env.Client.SelectCol(pgAllTypesTable.UID).From(pgAllTypesTable).Where(pgAllTypesTable.ID.EqExpr(p.Value())).SelectQuery
		})
		prepSel, err := compSel.Prepare(ctx)
		if err != nil {
			t.Fatalf("CompileSelect Prepare: %v", err)
		}
		defer prepSel.Close()
		gotUID, err := prepSel.One(ctx, inserted.ID)
		if err != nil || gotUID != uid1 {
			t.Fatalf("prepared Select One = (%v, %v), want %v", gotUID, err, uid1)
		}

		type updParam struct {
			I32 int32
			ID  int64
		}
		compExec := deform.MustCompileExec(func(p *deform.Params[updParam]) deform.ExecQuery {
			return env.Client.Update(pgAllTypesTable).
				SetExpr(pgAllTypesTable.I32, deform.Arg(p, func(v updParam) int32 { return v.I32 })).
				Where(pgAllTypesTable.ID.EqExpr(deform.Arg(p, func(v updParam) int64 { return v.ID })))
		})
		prepExec, err := compExec.Prepare(ctx)
		if err != nil {
			t.Fatalf("CompileExec Prepare: %v", err)
		}
		defer prepExec.Close()
		if _, err := prepExec.Exec(ctx, updParam{I32: 77, ID: inserted.ID}); err != nil {
			t.Fatalf("prepared Exec: %v", err)
		}

		compRet := deform.MustCompileReturning(func(p *deform.Params[int64]) *deform.ReturningQuery[int32] {
			return env.Client.Update(pgAllTypesTable).
				Set(pgAllTypesTable.I32, int32(88)).
				Where(pgAllTypesTable.ID.EqExpr(p.Value())).
				ReturningCol(pgAllTypesTable.DoubleI32)
		})
		prepRet, err := compRet.Prepare(ctx)
		if err != nil {
			t.Fatalf("CompileReturning Prepare: %v", err)
		}
		defer prepRet.Close()
		gotDouble, err := prepRet.One(ctx, inserted.ID)
		if err != nil || gotDouble != 176 {
			t.Fatalf("prepared Returning One = (%d, %v), want 176", gotDouble, err)
		}
	})
}

func TestPG18_VirtualGeneratedColumn(t *testing.T) {
	forEachPG18Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		env.CleanupDropTable(t, PGExtSchema+".pg18_virtual_gen")
		env.ExecDDL(t,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg18_virtual_gen"`,
			`CREATE TABLE "deform_pg_ext"."pg18_virtual_gen" (
				id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
				base INTEGER NOT NULL,
				triple INTEGER GENERATED ALWAYS AS (base * 3) VIRTUAL
			)`,
		)

		type vRow struct {
			ID     int64
			Base   int32
			Triple int32
		}
		got, err := env.Client.Insert(pg18VirtualTable).
			Set(pg18VirtualTable.Base, int32(14)).
			Returning(func(r *deform.Row) vRow {
				return vRow{
					ID:     r.Get(pg18VirtualTable.ID),
					Base:   r.Get(pg18VirtualTable.Base),
					Triple: r.Get(pg18VirtualTable.Triple),
				}
			}).
			One(ctx)
		if err != nil {
			t.Fatalf("PG18 virtual generated column INSERT RETURNING failed: %v", err)
		}
		if got.Base != 14 || got.Triple != 42 {
			t.Fatalf("PG18 virtual generated row = %+v, want Base=14 Triple=42", got)
		}
	})
}
