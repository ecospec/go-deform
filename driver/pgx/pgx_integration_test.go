package pgxdeform_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	pgxdeform "github.com/ecospec/go-deform/driver/pgx"
	"github.com/ecospec/go-deform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const pgIntegSchema = "deform_pgx_integ"

type pgIntegTarget struct {
	name       string
	dsn        string
	major      int
	versionNum int
	pool       *pgxpool.Pool
	client     *deform.Client
}

func requireDockerInteg() bool {
	return strings.TrimSpace(os.Getenv("DEFORM_E2E_REQUIRE_DOCKER")) == "1"
}

func resolveIntegDSN(primary, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(primary)); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv(fallback))
}

func openIntegTarget(t *testing.T, name, primaryEnv, fallbackEnv string, expectedMajor int) *pgIntegTarget {
	t.Helper()

	dsn := resolveIntegDSN(primaryEnv, fallbackEnv)
	if dsn == "" {
		if requireDockerInteg() {
			t.Fatalf("DEFORM_E2E_REQUIRE_DOCKER=1 but neither %s nor %s is set for %s", primaryEnv, fallbackEnv, name)
		}
		t.Skipf("%s DSN not set (%s / %s); skipping live integration test", name, primaryEnv, fallbackEnv)
		return nil
	}

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		if requireDockerInteg() {
			t.Fatalf("%s parse DSN %q: %v", name, dsn, err)
		}
		t.Skipf("%s invalid DSN: %v", name, err)
		return nil
	}
	cfg.MaxConns = 4

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		if requireDockerInteg() {
			t.Fatalf("%s pgxpool.NewWithConfig failed: %v", name, err)
		}
		t.Skipf("%s unreachable: %v", name, err)
		return nil
	}
	t.Cleanup(pool.Close)

	if err := pool.Ping(ctx); err != nil {
		if requireDockerInteg() {
			t.Fatalf("DEFORM_E2E_REQUIRE_DOCKER=1 and %s is unreachable (%s): %v", name, dsn, err)
		}
		t.Skipf("%s unreachable (%s): %v", name, dsn, err)
		return nil
	}

	var verStr string
	if err := pool.QueryRow(ctx, "SHOW server_version_num").Scan(&verStr); err != nil {
		t.Fatalf("%s SHOW server_version_num failed: %v", name, err)
	}
	verNum, err := strconv.Atoi(strings.TrimSpace(verStr))
	if err != nil {
		t.Fatalf("%s parse server_version_num %q: %v", name, verStr, err)
	}

	switch expectedMajor {
	case 17:
		if verNum < 170000 || verNum >= 180000 {
			t.Fatalf("%s server_version_num = %d, want [170000, 180000)", name, verNum)
		}
	case 18:
		if verNum < 180000 {
			t.Fatalf("%s server_version_num = %d, want >= 180000", name, verNum)
		}
	default:
		t.Fatalf("unsupported expectedMajor %d", expectedMajor)
	}

	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE SCHEMA IF NOT EXISTS "%s"`, pgIntegSchema)); err != nil {
		t.Fatalf("%s CREATE SCHEMA %q failed: %v", name, pgIntegSchema, err)
	}

	return &pgIntegTarget{
		name:       name,
		dsn:        dsn,
		major:      expectedMajor,
		versionNum: verNum,
		pool:       pool,
		client:     pgxdeform.NewClient(pool).WithSchema(pgIntegSchema),
	}
}

func forEachPGIntegTarget(t *testing.T, fn func(t *testing.T, target *pgIntegTarget)) {
	t.Helper()

	pg17DSN := resolveIntegDSN("DEFORM_PG17_DSN", "DEFORM_E2E_PG_DSN")
	pg18DSN := resolveIntegDSN("DEFORM_PG18_DSN", "DEFORM_E2E_PG18_DSN")
	if !requireDockerInteg() && pg17DSN == "" && pg18DSN == "" {
		t.Skip("DEFORM_PG17_DSN/DEFORM_E2E_PG_DSN and DEFORM_PG18_DSN/DEFORM_E2E_PG18_DSN are unset; skipping pgx integration tests")
	}

	t.Run("pg17", func(t *testing.T) {
		target := openIntegTarget(t, "pg17", "DEFORM_PG17_DSN", "DEFORM_E2E_PG_DSN", 17)
		fn(t, target)
	})
	t.Run("pg18", func(t *testing.T) {
		target := openIntegTarget(t, "pg18", "DEFORM_PG18_DSN", "DEFORM_E2E_PG18_DSN", 18)
		fn(t, target)
	})
}

func execIntegDDL(t *testing.T, pool *pgxpool.Pool, stmts ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	for _, stmt := range stmts {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("DDL %q failed: %v", stmt, err)
		}
	}
}

func dropIntegTableOnCleanup(t *testing.T, pool *pgxpool.Pool, tableName string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(ctx, fmt.Sprintf(`DROP TABLE IF EXISTS "%s"."%s"`, pgIntegSchema, tableName))
	})
}

type jsonMeta struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

var wireTypesTable = deform.NewTable(struct {
	deform.Meta   `table:"pgx_wire_types" schema:"deform_pgx_integ"`
	ID            deform.Col[int64]                      `db:"id,pk"`
	UID           deform.Col[pg.UUID]                    `db:"uid"`
	UIDNull       deform.NullCol[pg.UUID]                `db:"uid_null"`
	Num           deform.Col[pg.Numeric]                 `db:"num"`
	NumNull       deform.NullCol[pg.Numeric]             `db:"num_null"`
	Price         deform.Col[pg.Money]                   `db:"price"`
	DVal          deform.Col[pg.Date]                    `db:"d_val"`
	DInf          deform.Col[pg.Date]                    `db:"d_inf"`
	DNegInf       deform.Col[pg.Date]                    `db:"d_neginf"`
	TVal          deform.Col[pg.Time]                    `db:"t_val"`
	IVPos         deform.Col[pg.Interval]                `db:"iv_pos"`
	IVNeg         deform.Col[pg.Interval]                `db:"iv_neg"`
	IPAddr        deform.Col[pg.Inet]                    `db:"ip_addr"`
	IP6Addr       deform.Col[pg.Inet]                    `db:"ip6_addr"`
	NetCIDR       deform.Col[pg.CIDR]                    `db:"net_cidr"`
	MAC           deform.Col[pg.MacAddr]                 `db:"mac"`
	ArrI32        deform.Col[pg.Array[int32]]            `db:"arr_i32"`
	ArrI64        deform.Col[pg.Array[int64]]            `db:"arr_i64"`
	ArrStr        deform.Col[pg.Array[string]]           `db:"arr_str"`
	ArrF64        deform.Col[pg.Array[float64]]          `db:"arr_f64"`
	ArrUID        deform.Col[pg.Array[pg.UUID]]          `db:"arr_uid"`
	ArrEmpty      deform.Col[pg.Array[string]]           `db:"arr_empty"`
	ArrNull       deform.NullCol[pg.Array[int32]]        `db:"arr_null"`
	ArrNullElems  deform.Col[pg.Array[sql.Null[string]]] `db:"arr_null_elems"`
	ArrNullI32Ptr deform.Col[pg.Array[*int32]]           `db:"arr_null_i32"`
	RngI32        deform.Col[pg.Range[int32]]            `db:"rng_i32"`
	RngI64        deform.Col[pg.Range[int64]]            `db:"rng_i64"`
	RngNum        deform.Col[pg.Range[pg.Numeric]]       `db:"rng_num"`
	RngDate       deform.Col[pg.Range[pg.Date]]          `db:"rng_date"`
	RngTSTZ       deform.Col[pg.Range[time.Time]]        `db:"rng_tstz"`
	RngUnbounded  deform.Col[pg.Range[int32]]            `db:"rng_unbounded"`
	RngEmpty      deform.Col[pg.Range[int32]]            `db:"rng_empty"`
	MrngI32       deform.Col[pg.Multirange[int32]]       `db:"mrng_i32"`
	MrngDate      deform.Col[pg.Multirange[pg.Date]]     `db:"mrng_date"`
	MrngEmpty     deform.Col[pg.Multirange[int32]]       `db:"mrng_empty"`
	TSV           deform.Col[pg.TSVector]                `db:"tsv"`
	TSQ           deform.Col[pg.TSQuery]                 `db:"tsq"`
	Bits          deform.Col[pg.Bit]                     `db:"bits"`
	XMLDoc        deform.Col[pg.XML]                     `db:"xml_doc"`
	RawDoc        deform.Col[pg.RawJSON]                 `db:"raw_doc"`
	TypedDoc      deform.JSONCol[jsonMeta]               `db:"typed_doc"`
	TypedDocNull  deform.JSONCol[jsonMeta]               `db:"typed_doc_null"`
	GeoPt         deform.Col[pg.Point]                   `db:"geo_pt"`
	GeoLine       deform.Col[pg.Line]                    `db:"geo_line"`
	GeoLseg       deform.Col[pg.Lseg]                    `db:"geo_lseg"`
	GeoBox        deform.Col[pg.Box]                     `db:"geo_box"`
	GeoPathOpen   deform.Col[pg.Path]                    `db:"geo_path_open"`
	GeoPathClosed deform.Col[pg.Path]                    `db:"geo_path_closed"`
	GeoPoly       deform.Col[pg.Polygon]                 `db:"geo_poly"`
	GeoCircle     deform.Col[pg.Circle]                  `db:"geo_circle"`
}{})

type wireRow struct {
	ID            int64
	UID           pg.UUID
	UIDNull       sql.Null[pg.UUID]
	Num           pg.Numeric
	NumNull       sql.Null[pg.Numeric]
	Price         pg.Money
	DVal          pg.Date
	DInf          pg.Date
	DNegInf       pg.Date
	TVal          pg.Time
	IVPos         pg.Interval
	IVNeg         pg.Interval
	IPAddr        pg.Inet
	IP6Addr       pg.Inet
	NetCIDR       pg.CIDR
	MAC           pg.MacAddr
	ArrI32        pg.Array[int32]
	ArrI64        pg.Array[int64]
	ArrStr        pg.Array[string]
	ArrF64        pg.Array[float64]
	ArrUID        pg.Array[pg.UUID]
	ArrEmpty      pg.Array[string]
	ArrNull       sql.Null[pg.Array[int32]]
	ArrNullElems  pg.Array[sql.Null[string]]
	ArrNullI32Ptr pg.Array[*int32]
	RngI32        pg.Range[int32]
	RngI64        pg.Range[int64]
	RngNum        pg.Range[pg.Numeric]
	RngDate       pg.Range[pg.Date]
	RngTSTZ       pg.Range[time.Time]
	RngUnbounded  pg.Range[int32]
	RngEmpty      pg.Range[int32]
	MrngI32       pg.Multirange[int32]
	MrngDate      pg.Multirange[pg.Date]
	MrngEmpty     pg.Multirange[int32]
	TSV           pg.TSVector
	TSQ           pg.TSQuery
	Bits          pg.Bit
	XMLDoc        pg.XML
	RawDoc        pg.RawJSON
	TypedDoc      jsonMeta
	TypedDocNull  *jsonMeta
	GeoPt         pg.Point
	GeoLine       pg.Line
	GeoLseg       pg.Lseg
	GeoBox        pg.Box
	GeoPathOpen   pg.Path
	GeoPathClosed pg.Path
	GeoPoly       pg.Polygon
	GeoCircle     pg.Circle
}

func scanWireRow(r *deform.Row) wireRow {
	return wireRow{
		ID:            r.Get(wireTypesTable.ID),
		UID:           r.Get(wireTypesTable.UID),
		UIDNull:       r.GetNull(wireTypesTable.UIDNull),
		Num:           r.Get(wireTypesTable.Num),
		NumNull:       r.GetNull(wireTypesTable.NumNull),
		Price:         r.Get(wireTypesTable.Price),
		DVal:          r.Get(wireTypesTable.DVal),
		DInf:          r.Get(wireTypesTable.DInf),
		DNegInf:       r.Get(wireTypesTable.DNegInf),
		TVal:          r.Get(wireTypesTable.TVal),
		IVPos:         r.Get(wireTypesTable.IVPos),
		IVNeg:         r.Get(wireTypesTable.IVNeg),
		IPAddr:        r.Get(wireTypesTable.IPAddr),
		IP6Addr:       r.Get(wireTypesTable.IP6Addr),
		NetCIDR:       r.Get(wireTypesTable.NetCIDR),
		MAC:           r.Get(wireTypesTable.MAC),
		ArrI32:        r.Get(wireTypesTable.ArrI32),
		ArrI64:        r.Get(wireTypesTable.ArrI64),
		ArrStr:        r.Get(wireTypesTable.ArrStr),
		ArrF64:        r.Get(wireTypesTable.ArrF64),
		ArrUID:        r.Get(wireTypesTable.ArrUID),
		ArrEmpty:      r.Get(wireTypesTable.ArrEmpty),
		ArrNull:       r.GetNull(wireTypesTable.ArrNull),
		ArrNullElems:  r.Get(wireTypesTable.ArrNullElems),
		ArrNullI32Ptr: r.Get(wireTypesTable.ArrNullI32Ptr),
		RngI32:        r.Get(wireTypesTable.RngI32),
		RngI64:        r.Get(wireTypesTable.RngI64),
		RngNum:        r.Get(wireTypesTable.RngNum),
		RngDate:       r.Get(wireTypesTable.RngDate),
		RngTSTZ:       r.Get(wireTypesTable.RngTSTZ),
		RngUnbounded:  r.Get(wireTypesTable.RngUnbounded),
		RngEmpty:      r.Get(wireTypesTable.RngEmpty),
		MrngI32:       r.Get(wireTypesTable.MrngI32),
		MrngDate:      r.Get(wireTypesTable.MrngDate),
		MrngEmpty:     r.Get(wireTypesTable.MrngEmpty),
		TSV:           r.Get(wireTypesTable.TSV),
		TSQ:           r.Get(wireTypesTable.TSQ),
		Bits:          r.Get(wireTypesTable.Bits),
		XMLDoc:        r.Get(wireTypesTable.XMLDoc),
		RawDoc:        r.Get(wireTypesTable.RawDoc),
		TypedDoc:      r.GetJSON(wireTypesTable.TypedDoc),
		TypedDocNull:  r.GetJSONPtr(wireTypesTable.TypedDocNull),
		GeoPt:         r.Get(wireTypesTable.GeoPt),
		GeoLine:       r.Get(wireTypesTable.GeoLine),
		GeoLseg:       r.Get(wireTypesTable.GeoLseg),
		GeoBox:        r.Get(wireTypesTable.GeoBox),
		GeoPathOpen:   r.Get(wireTypesTable.GeoPathOpen),
		GeoPathClosed: r.Get(wireTypesTable.GeoPathClosed),
		GeoPoly:       r.Get(wireTypesTable.GeoPoly),
		GeoCircle:     r.Get(wireTypesTable.GeoCircle),
	}
}

func TestPGXIntegration_BinaryWireTypesRoundtrip(t *testing.T) {
	forEachPGIntegTarget(t, func(t *testing.T, target *pgIntegTarget) {
		ctx := t.Context()
		dropIntegTableOnCleanup(t, target.pool, "pgx_wire_types")
		execIntegDDL(t, target.pool,
			`DROP TABLE IF EXISTS "deform_pgx_integ"."pgx_wire_types"`,
			`CREATE TABLE "deform_pgx_integ"."pgx_wire_types" (
				id BIGINT PRIMARY KEY,
				uid UUID NOT NULL,
				uid_null UUID,
				num NUMERIC NOT NULL,
				num_null NUMERIC,
				price MONEY NOT NULL,
				d_val DATE NOT NULL,
				d_inf DATE NOT NULL,
				d_neginf DATE NOT NULL,
				t_val TIME(6) NOT NULL,
				iv_pos INTERVAL NOT NULL,
				iv_neg INTERVAL NOT NULL,
				ip_addr INET NOT NULL,
				ip6_addr INET NOT NULL,
				net_cidr CIDR NOT NULL,
				mac MACADDR NOT NULL,
				arr_i32 INTEGER[] NOT NULL,
				arr_i64 BIGINT[] NOT NULL,
				arr_str TEXT[] NOT NULL,
				arr_f64 DOUBLE PRECISION[] NOT NULL,
				arr_uid UUID[] NOT NULL,
				arr_empty TEXT[] NOT NULL,
				arr_null INTEGER[],
				arr_null_elems TEXT[] NOT NULL,
				arr_null_i32 INTEGER[] NOT NULL,
				rng_i32 INT4RANGE NOT NULL,
				rng_i64 INT8RANGE NOT NULL,
				rng_num NUMRANGE NOT NULL,
				rng_date DATERANGE NOT NULL,
				rng_tstz TSTZRANGE NOT NULL,
				rng_unbounded INT4RANGE NOT NULL,
				rng_empty INT4RANGE NOT NULL,
				mrng_i32 INT4MULTIRANGE NOT NULL,
				mrng_date DATEMULTIRANGE NOT NULL,
				mrng_empty INT4MULTIRANGE NOT NULL,
				tsv TSVECTOR NOT NULL,
				tsq TSQUERY NOT NULL,
				bits VARBIT(16) NOT NULL,
				xml_doc XML NOT NULL,
				raw_doc JSONB NOT NULL,
				typed_doc JSONB NOT NULL,
				typed_doc_null JSONB,
				geo_pt POINT NOT NULL,
				geo_line LINE NOT NULL,
				geo_lseg LSEG NOT NULL,
				geo_box BOX NOT NULL,
				geo_path_open PATH NOT NULL,
				geo_path_closed PATH NOT NULL,
				geo_poly POLYGON NOT NULL,
				geo_circle CIRCLE NOT NULL
			)`,
		)

		uid1 := pg.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")
		uid2 := pg.MustParseUUID("6ba7b810-9dad-11d1-80b4-00c04fd430c8")
		num1 := pg.MustNumeric("98765432109876543210.00123450")
		money1 := pg.MustMoney("$123.45")
		dVal := pg.NewDate(2026, time.December, 9)
		dInf := pg.InfinityDate()
		dNegInf := pg.NegInfinityDate()
		tVal := pg.MustTime("13:45:09.123456")
		ivPos := pg.NewInterval(14, 3, (4*3600+5*60+6)*1_000_000+500_000)
		ivNeg := pg.NewInterval(-2, -5, -((1*3600+2*60+3)*1_000_000 + 250_000))
		inet4, err := pg.ParseInet("192.168.10.42/24")
		if err != nil {
			t.Fatal(err)
		}
		inet6, err := pg.ParseInet("2001:db8::1/64")
		if err != nil {
			t.Fatal(err)
		}
		cidr1, err := pg.ParseCIDR("10.20.0.0/16")
		if err != nil {
			t.Fatal(err)
		}
		mac1, err := pg.ParseMacAddr("08:00:2b:01:02:03")
		if err != nil {
			t.Fatal(err)
		}

		arrI32 := pg.Array[int32]{-10, 0, 42, 1024}
		arrI64 := pg.Array[int64]{-9000000000000, 7, 9000000000000}
		arrStr := pg.Array[string]{"plain", "", "NULL", "a,b", `say "hi"`, `back\slash`, `{braces}`, "line1\nline2", "café"}
		arrF64 := pg.Array[float64]{-1.5, 0.0, 3.125}
		arrUID := pg.Array[pg.UUID]{uid1, uid2}
		arrEmpty := pg.Array[string]{}
		var arrNil pg.Array[int32]
		arrNullElems := pg.Array[sql.Null[string]]{
			{V: "alpha", Valid: true},
			{Valid: false},
			{V: `quote"here`, Valid: true},
		}

		rngI32 := pg.NewRange[int32](1, 10, true, false)
		rngI64 := pg.NewRange[int64](100, 200, true, false)
		rngNum := pg.NewRange[pg.Numeric](pg.MustNumeric("1.25"), pg.MustNumeric("9.75"), false, true)
		rngDate := pg.NewRange[pg.Date](pg.NewDate(2026, time.January, 1), pg.NewDate(2026, time.February, 1), true, false)
		tsStart := time.Date(2026, 6, 1, 12, 30, 45, 123456000, time.UTC)
		tsEnd := time.Date(2026, 6, 2, 18, 0, 0, 0, time.UTC)
		rngTSTZ := pg.NewRange[time.Time](tsStart, tsEnd, false, true)
		rngUnbounded := pg.Range[int32]{Upper: 50, LowerInf: true}
		rngEmpty := pg.EmptyRange[int32]()

		mrngI32 := pg.Multirange[int32]{
			pg.NewRange[int32](1, 5, true, false),
			pg.NewRange[int32](10, 20, true, false),
		}
		mrngDate := pg.Multirange[pg.Date]{
			pg.NewRange[pg.Date](pg.NewDate(2026, time.January, 1), pg.NewDate(2026, time.January, 10), true, false),
			pg.NewRange[pg.Date](pg.NewDate(2026, time.June, 1), pg.NewDate(2026, time.June, 15), true, false),
		}
		mrngEmpty := pg.Multirange[int32]{}

		tsv := pg.TSVector("'cat':1 'fat':2")
		tsq := pg.TSQuery("'cat' & 'fat'")
		bits := pg.MustBit("10101100")
		xmlDoc := pg.XML(`<item id="1">hello</item>`)
		rawDoc := pg.RawJSON(`{"a": 1, "b": "two"}`)
		typedDoc := jsonMeta{Label: "native", Count: 7}

		geoPt := pg.NewPoint(1.5, -2.5)
		geoLine := pg.NewLine(1, -1, 0)
		geoLseg := pg.NewLseg(pg.NewPoint(0, 0), pg.NewPoint(3, 4))
		geoBox := pg.NewBox(pg.NewPoint(10, 20), pg.NewPoint(1, 2))
		geoPathOpen := pg.NewPath(false, pg.NewPoint(0, 0), pg.NewPoint(1, 1), pg.NewPoint(2, 0))
		geoPathClosed := pg.NewPath(true, pg.NewPoint(0, 0), pg.NewPoint(1, 0), pg.NewPoint(1, 1))
		geoPoly := pg.NewPolygon(pg.NewPoint(0, 0), pg.NewPoint(4, 0), pg.NewPoint(2, 3))
		geoCircle := pg.NewCircle(pg.NewPoint(5, -5), 3.25)

		inserted, err := target.client.Insert(wireTypesTable).
			Set(wireTypesTable.ID, 1).
			Set(wireTypesTable.UID, uid1).
			SetNull(wireTypesTable.UIDNull).
			Set(wireTypesTable.Num, num1).
			SetNull(wireTypesTable.NumNull).
			Set(wireTypesTable.Price, money1).
			Set(wireTypesTable.DVal, dVal).
			Set(wireTypesTable.DInf, dInf).
			Set(wireTypesTable.DNegInf, dNegInf).
			Set(wireTypesTable.TVal, tVal).
			Set(wireTypesTable.IVPos, ivPos).
			Set(wireTypesTable.IVNeg, ivNeg).
			Set(wireTypesTable.IPAddr, inet4).
			Set(wireTypesTable.IP6Addr, inet6).
			Set(wireTypesTable.NetCIDR, cidr1).
			Set(wireTypesTable.MAC, mac1).
			Set(wireTypesTable.ArrI32, arrI32).
			Set(wireTypesTable.ArrI64, arrI64).
			Set(wireTypesTable.ArrStr, arrStr).
			Set(wireTypesTable.ArrF64, arrF64).
			Set(wireTypesTable.ArrUID, arrUID).
			Set(wireTypesTable.ArrEmpty, arrEmpty).
			Set(wireTypesTable.ArrNull, arrNil).
			Set(wireTypesTable.ArrNullElems, arrNullElems).
			SetExpr(wireTypesTable.ArrNullI32Ptr, pg.ArrayLiteral[*int32](pg.TypedVal(int32(11), pg.TypeInt), pg.SQL[int32]("NULL"), pg.TypedVal(int32(-3), pg.TypeInt))).
			Set(wireTypesTable.RngI32, rngI32).
			Set(wireTypesTable.RngI64, rngI64).
			Set(wireTypesTable.RngNum, rngNum).
			Set(wireTypesTable.RngDate, rngDate).
			Set(wireTypesTable.RngTSTZ, rngTSTZ).
			Set(wireTypesTable.RngUnbounded, rngUnbounded).
			Set(wireTypesTable.RngEmpty, rngEmpty).
			Set(wireTypesTable.MrngI32, mrngI32).
			Set(wireTypesTable.MrngDate, mrngDate).
			Set(wireTypesTable.MrngEmpty, mrngEmpty).
			Set(wireTypesTable.TSV, tsv).
			Set(wireTypesTable.TSQ, tsq).
			Set(wireTypesTable.Bits, bits).
			Set(wireTypesTable.XMLDoc, xmlDoc).
			Set(wireTypesTable.RawDoc, rawDoc).
			SetJSON(wireTypesTable.TypedDoc, typedDoc).
			SetNull(wireTypesTable.TypedDocNull).
			Set(wireTypesTable.GeoPt, geoPt).
			Set(wireTypesTable.GeoLine, geoLine).
			Set(wireTypesTable.GeoLseg, geoLseg).
			Set(wireTypesTable.GeoBox, geoBox).
			Set(wireTypesTable.GeoPathOpen, geoPathOpen).
			Set(wireTypesTable.GeoPathClosed, geoPathClosed).
			Set(wireTypesTable.GeoPoly, geoPoly).
			Set(wireTypesTable.GeoCircle, geoCircle).
			Returning(scanWireRow).
			One(ctx)
		if err != nil {
			t.Fatalf("INSERT ... RETURNING failed: %v", err)
		}

		// Verify pgxpool uses BinaryFormatCode (1) on wire for PG binary codecs.
		rawRows, err := target.pool.Query(ctx, `SELECT uid, num, d_val, iv_pos, ip_addr, arr_i32, arr_uid, rng_i32, mrng_i32, bits, geo_pt, geo_circle FROM "deform_pgx_integ"."pgx_wire_types" WHERE id = $1`, int64(1))
		if err != nil {
			t.Fatalf("raw pgxpool.Query failed: %v", err)
		}
		for _, fd := range rawRows.FieldDescriptions() {
			if fd.Format != pgx.BinaryFormatCode {
				rawRows.Close()
				t.Fatalf("column %q wire format = %d, want BinaryFormatCode (%d)", fd.Name, fd.Format, pgx.BinaryFormatCode)
			}
		}
		rawRows.Close()

		selected, err := target.client.Select(scanWireRow).From(wireTypesTable).Where(wireTypesTable.ID.Eq(1)).One(ctx)
		if err != nil {
			t.Fatalf("SELECT failed: %v", err)
		}

		assertWireRow := func(label string, got wireRow) {
			t.Helper()
			if got.UID != uid1 || got.UIDNull.Valid {
				t.Fatalf("%s UID/UIDNull = (%v, %+v), want (%v, invalid)", label, got.UID, got.UIDNull, uid1)
			}
			if got.Num != num1 || got.NumNull.Valid {
				t.Fatalf("%s Num/NumNull = (%+v, %+v), want (%+v, invalid)", label, got.Num, got.NumNull, num1)
			}
			if got.Price != money1 {
				t.Fatalf("%s Price = %+v, want %+v", label, got.Price, money1)
			}
			if got.DVal != dVal || got.DInf.InfinityModifier != pg.Infinity || !got.DInf.Valid || got.DNegInf.InfinityModifier != pg.NegativeInfinity || !got.DNegInf.Valid {
				t.Fatalf("%s Dates = (%+v, %+v, %+v)", label, got.DVal, got.DInf, got.DNegInf)
			}
			if got.TVal != tVal {
				t.Fatalf("%s Time = %+v, want %+v", label, got.TVal, tVal)
			}
			if got.IVPos != ivPos || got.IVNeg != ivNeg {
				t.Fatalf("%s Intervals = (%+v, %+v), want (%+v, %+v)", label, got.IVPos, got.IVNeg, ivPos, ivNeg)
			}
			if got.IPAddr != inet4 || got.IP6Addr != inet6 || got.NetCIDR != cidr1 || got.MAC.String() != mac1.String() {
				t.Fatalf("%s Net = (%v, %v, %v, %v)", label, got.IPAddr, got.IP6Addr, got.NetCIDR, got.MAC)
			}
			if !reflect.DeepEqual(got.ArrI32, arrI32) || !reflect.DeepEqual(got.ArrI64, arrI64) ||
				!reflect.DeepEqual(got.ArrStr, arrStr) || !reflect.DeepEqual(got.ArrF64, arrF64) ||
				!reflect.DeepEqual(got.ArrUID, arrUID) {
				t.Fatalf("%s Arrays mismatch:\n got:  %#v %#v %#v %#v %#v\n want: %#v %#v %#v %#v %#v",
					label, got.ArrI32, got.ArrI64, got.ArrStr, got.ArrF64, got.ArrUID,
					arrI32, arrI64, arrStr, arrF64, arrUID)
			}
			if got.ArrEmpty == nil || len(got.ArrEmpty) != 0 {
				t.Fatalf("%s ArrEmpty = %#v, want non-nil empty slice", label, got.ArrEmpty)
			}
			if got.ArrNull.Valid {
				t.Fatalf("%s ArrNull = %+v, want SQL NULL (Valid=false)", label, got.ArrNull)
			}
			if !reflect.DeepEqual(got.ArrNullElems, arrNullElems) {
				t.Fatalf("%s ArrNullElems = %#v, want %#v", label, got.ArrNullElems, arrNullElems)
			}
			if len(got.ArrNullI32Ptr) != 3 || got.ArrNullI32Ptr[0] == nil || *got.ArrNullI32Ptr[0] != 11 ||
				got.ArrNullI32Ptr[1] != nil || got.ArrNullI32Ptr[2] == nil || *got.ArrNullI32Ptr[2] != -3 {
				t.Fatalf("%s ArrNullI32Ptr = %#v, want [11, nil, -3]", label, got.ArrNullI32Ptr)
			}
			if got.RngI32 != rngI32 || got.RngI64 != rngI64 || got.RngNum != rngNum || got.RngDate != rngDate || got.RngUnbounded != rngUnbounded || !got.RngEmpty.Empty {
				t.Fatalf("%s Ranges mismatch:\n got:  %+v %+v %+v %+v %+v %+v",
					label, got.RngI32, got.RngI64, got.RngNum, got.RngDate, got.RngUnbounded, got.RngEmpty)
			}
			if !got.RngTSTZ.Lower.Equal(tsStart) || !got.RngTSTZ.Upper.Equal(tsEnd) || got.RngTSTZ.LowerInc || !got.RngTSTZ.UpperInc {
				t.Fatalf("%s RngTSTZ = %+v, want (%v, %v]", label, got.RngTSTZ, tsStart, tsEnd)
			}
			if !reflect.DeepEqual(got.MrngI32, mrngI32) || !reflect.DeepEqual(got.MrngDate, mrngDate) {
				t.Fatalf("%s Multiranges = (%+v, %+v), want (%+v, %+v)", label, got.MrngI32, got.MrngDate, mrngI32, mrngDate)
			}
			if got.MrngEmpty == nil || len(got.MrngEmpty) != 0 {
				t.Fatalf("%s MrngEmpty = %#v, want non-nil empty multirange", label, got.MrngEmpty)
			}
			if got.TSV != tsv || got.TSQ != tsq || got.Bits != bits || got.XMLDoc != xmlDoc {
				t.Fatalf("%s FTS/Bit/XML = (%q, %q, %+v, %q)", label, got.TSV, got.TSQ, got.Bits, got.XMLDoc)
			}
			if !strings.Contains(string(got.RawDoc), `"a"`) || got.TypedDoc != typedDoc || got.TypedDocNull != nil {
				t.Fatalf("%s JSON = (%s, %+v, %v)", label, got.RawDoc, got.TypedDoc, got.TypedDocNull)
			}
			if got.GeoPt != geoPt || got.GeoLine != geoLine || got.GeoLseg != geoLseg || got.GeoBox != geoBox ||
				!reflect.DeepEqual(got.GeoPathOpen, geoPathOpen) || !reflect.DeepEqual(got.GeoPathClosed, geoPathClosed) ||
				!reflect.DeepEqual(got.GeoPoly, geoPoly) || got.GeoCircle != geoCircle {
				t.Fatalf("%s Geo mismatch:\n got:  pt=%+v line=%+v lseg=%+v box=%+v open=%+v closed=%+v poly=%+v circle=%+v",
					label, got.GeoPt, got.GeoLine, got.GeoLseg, got.GeoBox, got.GeoPathOpen, got.GeoPathClosed, got.GeoPoly, got.GeoCircle)
			}
		}

		assertWireRow("INSERT RETURNING", inserted)
		assertWireRow("SELECT", selected)

		// Verify NULL scanning directly via r.Get(wireTypesTable.ArrNull) into pg.Array[int32] (nil).
		directNullArr, err := target.client.SelectCol(wireTypesTable.ArrNull).From(wireTypesTable).Where(wireTypesTable.ID.Eq(1)).One(ctx)
		if err != nil || directNullArr != nil {
			t.Fatalf("direct nil pg.Array scan = (%#v, %v), want (nil, nil)", directNullArr, err)
		}

		// UPDATE ... RETURNING over native pgxpool.
		numUpdated := pg.MustNumeric("-0.0005")
		arrI32Updated := pg.Array[int32]{77, 88}
		rngI32Updated := pg.NewRange[int32](5, 15, true, false)
		updated, err := target.client.Update(wireTypesTable).
			Set(wireTypesTable.Num, numUpdated).
			Set(wireTypesTable.UIDNull, uid2).
			Set(wireTypesTable.ArrI32, arrI32Updated).
			Set(wireTypesTable.RngI32, rngI32Updated).
			SetJSON(wireTypesTable.TypedDocNull, jsonMeta{Label: "updated", Count: 99}).
			Where(wireTypesTable.ID.Eq(1)).
			Returning(scanWireRow).
			One(ctx)
		if err != nil {
			t.Fatalf("UPDATE ... RETURNING failed: %v", err)
		}
		if updated.Num != numUpdated || !updated.UIDNull.Valid || updated.UIDNull.V != uid2 ||
			!reflect.DeepEqual(updated.ArrI32, arrI32Updated) || updated.RngI32 != rngI32Updated ||
			updated.TypedDocNull == nil || *updated.TypedDocNull != (jsonMeta{Label: "updated", Count: 99}) {
			t.Fatalf("UPDATE ... RETURNING got unexpected values: %+v", updated)
		}
	})
}

var ledgerTable = deform.NewTable(struct {
	deform.Meta `table:"pgx_ledger" schema:"deform_pgx_integ"`
	ID          deform.Col[int64]           `db:"id,pk"`
	Code        deform.Col[string]          `db:"code"`
	Amount      deform.Col[pg.Numeric]      `db:"amount"`
	Tags        deform.Col[pg.Array[int32]] `db:"tags"`
	Window      deform.Col[pg.Range[int32]] `db:"window"`
}{})

var ledgerStaging = deform.NewTable(struct {
	deform.Meta `table:"pgx_ledger_staging" schema:"deform_pgx_integ"`
	ID          deform.Col[int64]           `db:"id,pk"`
	Code        deform.Col[string]          `db:"code"`
	Amount      deform.Col[pg.Numeric]      `db:"amount"`
	Tags        deform.Col[pg.Array[int32]] `db:"tags"`
	Window      deform.Col[pg.Range[int32]] `db:"window"`
}{})

func TestPGXIntegration_PreparedTxMergeAndConn(t *testing.T) {
	forEachPGIntegTarget(t, func(t *testing.T, target *pgIntegTarget) {
		ctx := t.Context()
		dropIntegTableOnCleanup(t, target.pool, "pgx_ledger_staging")
		dropIntegTableOnCleanup(t, target.pool, "pgx_ledger")
		execIntegDDL(t, target.pool,
			`DROP TABLE IF EXISTS "deform_pgx_integ"."pgx_ledger_staging"`,
			`DROP TABLE IF EXISTS "deform_pgx_integ"."pgx_ledger"`,
			`CREATE TABLE "deform_pgx_integ"."pgx_ledger" (
				id BIGINT PRIMARY KEY,
				code TEXT NOT NULL,
				amount NUMERIC NOT NULL,
				tags INTEGER[] NOT NULL,
				"window" INT4RANGE NOT NULL
			)`,
			`CREATE TABLE "deform_pgx_integ"."pgx_ledger_staging" (
				id BIGINT PRIMARY KEY,
				code TEXT NOT NULL,
				amount NUMERIC NOT NULL,
				tags INTEGER[] NOT NULL,
				"window" INT4RANGE NOT NULL
			)`,
		)

		type ledgerRow struct {
			ID     int64
			Code   string
			Amount pg.Numeric
			Tags   pg.Array[int32]
			Window pg.Range[int32]
		}
		scanLedger := func(r *deform.Row) ledgerRow {
			return ledgerRow{
				ID:     r.Get(ledgerTable.ID),
				Code:   r.Get(ledgerTable.Code),
				Amount: r.Get(ledgerTable.Amount),
				Tags:   r.Get(ledgerTable.Tags),
				Window: r.Get(ledgerTable.Window),
			}
		}

		// Seed rows via single *pgx.Conn + pgxdeform.NewClient(conn).
		conn, err := pgx.Connect(ctx, target.dsn)
		if err != nil {
			t.Fatalf("pgx.Connect failed: %v", err)
		}
		defer conn.Close(ctx)
		connClient := pgxdeform.NewClient(conn).WithSchema(pgIntegSchema)

		_, err = connClient.Insert(ledgerTable).
			Set(ledgerTable.ID, 1).
			Set(ledgerTable.Code, "A").
			Set(ledgerTable.Amount, pg.MustNumeric("10.50")).
			Set(ledgerTable.Tags, pg.Array[int32]{1, 2}).
			Set(ledgerTable.Window, pg.NewRange[int32](1, 5, true, false)).
			Exec(ctx)
		if err != nil {
			t.Fatalf("connClient Insert(1) failed: %v", err)
		}
		_, err = connClient.Insert(ledgerTable).
			Set(ledgerTable.ID, 2).
			Set(ledgerTable.Code, "B").
			Set(ledgerTable.Amount, pg.MustNumeric("20.00")).
			Set(ledgerTable.Tags, pg.Array[int32]{3, 4}).
			Set(ledgerTable.Window, pg.NewRange[int32](5, 10, true, false)).
			Exec(ctx)
		if err != nil {
			t.Fatalf("connClient Insert(2) failed: %v", err)
		}

		// Direct WrapTx rollback test on *pgx.Conn.
		rawTx, err := conn.Begin(ctx)
		if err != nil {
			t.Fatalf("conn.Begin failed: %v", err)
		}
		txSession := pgxdeform.WrapTx(rawTx)
		txClient := connClient.WithExecutor(txSession)
		if _, err := txClient.Update(ledgerTable).Set(ledgerTable.Code, "ROLLED_BACK").Where(ledgerTable.ID.Eq(1)).Exec(ctx); err != nil {
			_ = txSession.Rollback(ctx)
			t.Fatalf("WrapTx update failed: %v", err)
		}
		if err := txSession.Rollback(ctx); err != nil {
			t.Fatalf("WrapTx Rollback failed: %v", err)
		}

		// WithinTx rollback test on *pgxpool.Pool.
		rollbackSentinel := errors.New("intentional rollback")
		err = target.client.WithinTx(ctx, func(txCtx context.Context) error {
			if _, err := target.client.Insert(ledgerTable).
				Set(ledgerTable.ID, 99).
				Set(ledgerTable.Code, "GHOST").
				Set(ledgerTable.Amount, pg.MustNumeric("999.99")).
				Set(ledgerTable.Tags, pg.Array[int32]{9}).
				Set(ledgerTable.Window, pg.NewRange[int32](90, 99, true, false)).
				Exec(txCtx); err != nil {
				return err
			}
			return rollbackSentinel
		})
		if !errors.Is(err, rollbackSentinel) {
			t.Fatalf("WithinTx rollback = %v, want %v", err, rollbackSentinel)
		}

		// CompileSelect + Prepare over pgxpool.Pool.
		selTmpl := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[ledgerRow] {
			return target.client.Select(scanLedger).
				From(ledgerTable).
				Where(ledgerTable.ID.EqExpr(p.Value()))
		})
		selStmt, err := selTmpl.Prepare(ctx)
		if err != nil {
			t.Fatalf("CompileSelect.Prepare failed: %v", err)
		}
		got1, err := selStmt.One(ctx, 1)
		if err != nil || got1.Code != "A" || got1.Amount != pg.MustNumeric("10.50") {
			t.Fatalf("selStmt.One(1) = (%+v, %v)", got1, err)
		}
		if _, _, err := selStmt.OneOrNil(ctx, 99); err != nil {
			t.Fatalf("selStmt.OneOrNil(99) = %v", err)
		} else if _, ok, err := selStmt.OneOrNil(ctx, 99); ok || err != nil {
			t.Fatalf("expected row 99 to be rolled back, got ok=%v err=%v", ok, err)
		}
		if err := selStmt.Close(); err != nil {
			t.Fatalf("selStmt.Close failed: %v", err)
		}
		if _, err := selStmt.One(ctx, 1); !errors.Is(err, deform.ErrStmtClosed) {
			t.Fatalf("post-Close selStmt.One = %v, want ErrStmtClosed", err)
		}

		// CompileReturning + Prepare over pgxpool.Pool.
		type updParam struct {
			ID     int64
			Amount pg.Numeric
			Tags   pg.Array[int32]
		}
		retTmpl := deform.MustCompileReturning(func(p *deform.Params[updParam]) *deform.ReturningQuery[ledgerRow] {
			return target.client.Update(ledgerTable).
				SetExpr(ledgerTable.Amount, deform.Arg(p, func(v updParam) pg.Numeric { return v.Amount })).
				SetExpr(ledgerTable.Tags, deform.Arg(p, func(v updParam) pg.Array[int32] { return v.Tags })).
				Where(ledgerTable.ID.EqExpr(deform.Arg(p, func(v updParam) int64 { return v.ID }))).
				Returning(scanLedger)
		})
		retStmt, err := retTmpl.Prepare(ctx)
		if err != nil {
			t.Fatalf("CompileReturning.Prepare failed: %v", err)
		}
		defer retStmt.Close()

		ret1, err := retStmt.One(ctx, updParam{
			ID:     1,
			Amount: pg.MustNumeric("15.75"),
			Tags:   pg.Array[int32]{10, 20},
		})
		if err != nil || ret1.Amount != pg.MustNumeric("15.75") || !reflect.DeepEqual(ret1.Tags, pg.Array[int32]{10, 20}) {
			t.Fatalf("retStmt.One(1) = (%+v, %v)", ret1, err)
		}

		// Seed staging and run MERGE ... RETURNING (PG17+) over pgxpool.Pool.
		for _, row := range []ledgerRow{
			{ID: 1, Code: "A_MERGED", Amount: pg.MustNumeric("100.25"), Tags: pg.Array[int32]{100}, Window: pg.NewRange[int32](1, 10, true, false)},
			{ID: 3, Code: "C_NEW", Amount: pg.MustNumeric("30.00"), Tags: pg.Array[int32]{30}, Window: pg.NewRange[int32](20, 30, true, false)},
		} {
			if _, err := target.client.Insert(ledgerStaging).
				Set(ledgerStaging.ID, row.ID).
				Set(ledgerStaging.Code, row.Code).
				Set(ledgerStaging.Amount, row.Amount).
				Set(ledgerStaging.Tags, row.Tags).
				Set(ledgerStaging.Window, row.Window).
				Exec(ctx); err != nil {
				t.Fatalf("insert staging(%d) failed: %v", row.ID, err)
			}
		}

		type mergeOut struct {
			Action string
			ID     int64
			Code   string
			Amount pg.Numeric
		}
		mergeRows, err := target.client.Merge(ledgerTable).
			Using(ledgerStaging, ledgerTable.ID.EqCol(ledgerStaging.ID)).
			WhenMatched().Update().
			SetExpr(ledgerTable.Code, ledgerStaging.Code).
			SetExpr(ledgerTable.Amount, ledgerStaging.Amount).
			SetExpr(ledgerTable.Tags, ledgerStaging.Tags).
			SetExpr(ledgerTable.Window, ledgerStaging.Window).
			Done().
			WhenNotMatched().Insert().
			SetExpr(ledgerTable.ID, ledgerStaging.ID).
			SetExpr(ledgerTable.Code, ledgerStaging.Code).
			SetExpr(ledgerTable.Amount, ledgerStaging.Amount).
			SetExpr(ledgerTable.Tags, ledgerStaging.Tags).
			SetExpr(ledgerTable.Window, ledgerStaging.Window).
			Done().
			WhenNotMatchedBySourceAnd(ledgerTable.ID.Eq(2)).Delete().
			Returning(func(r *deform.Row) mergeOut {
				return mergeOut{
					Action: r.Get(pg.MergeAction()),
					ID:     r.Get(ledgerTable.ID),
					Code:   r.Get(ledgerTable.Code),
					Amount: r.Get(ledgerTable.Amount),
				}
			}).All(ctx)
		if err != nil {
			t.Fatalf("MERGE ... RETURNING failed: %v", err)
		}
		if len(mergeRows) != 3 {
			t.Fatalf("MERGE ... RETURNING len = %d, want 3 (%+v)", len(mergeRows), mergeRows)
		}
		actions := map[int64]string{}
		for _, mr := range mergeRows {
			actions[mr.ID] = mr.Action
		}
		if actions[1] != "UPDATE" || actions[2] != "DELETE" || actions[3] != "INSERT" {
			t.Fatalf("MERGE actions = %+v, want {1:UPDATE, 2:DELETE, 3:INSERT}", actions)
		}
	})
}

var pg18Table = deform.NewTable(struct {
	deform.Meta `table:"pgx_pg18_items" schema:"deform_pgx_integ"`
	ID          deform.Col[pg.UUID]    `db:"id,pk"`
	Label       deform.Col[string]     `db:"label"`
	Score       deform.Col[pg.Numeric] `db:"score"`
}{})

var pg18Staging = deform.NewTable(struct {
	deform.Meta `table:"pgx_pg18_staging" schema:"deform_pgx_integ"`
	ID          deform.Col[pg.UUID]    `db:"id,pk"`
	Label       deform.Col[string]     `db:"label"`
	Score       deform.Col[pg.Numeric] `db:"score"`
}{})

func TestPGXIntegration_PG18Features(t *testing.T) {
	pg18DSN := resolveIntegDSN("DEFORM_PG18_DSN", "DEFORM_E2E_PG18_DSN")
	if !requireDockerInteg() && pg18DSN == "" {
		t.Skip("DEFORM_PG18_DSN/DEFORM_E2E_PG18_DSN unset; skipping PG18 pgx integration test")
	}
	target := openIntegTarget(t, "pg18", "DEFORM_PG18_DSN", "DEFORM_E2E_PG18_DSN", 18)
	ctx := t.Context()

	dropIntegTableOnCleanup(t, target.pool, "pgx_pg18_staging")
	dropIntegTableOnCleanup(t, target.pool, "pgx_pg18_items")
	execIntegDDL(t, target.pool,
		`DROP TABLE IF EXISTS "deform_pgx_integ"."pgx_pg18_staging"`,
		`DROP TABLE IF EXISTS "deform_pgx_integ"."pgx_pg18_items"`,
		`CREATE TABLE "deform_pgx_integ"."pgx_pg18_items" (
			id UUID PRIMARY KEY,
			label TEXT NOT NULL,
			score NUMERIC NOT NULL
		)`,
		`CREATE TABLE "deform_pgx_integ"."pgx_pg18_staging" (
			id UUID PRIMARY KEY,
			label TEXT NOT NULL,
			score NUMERIC NOT NULL
		)`,
	)

	// 1. PG18 pg.UUIDv7() roundtrip + uuid_extract_version == 7 over pgxpool.Pool.
	type uuid7Row struct {
		ID      pg.UUID
		Version int64
	}
	inserted, err := target.client.Insert(pg18Table).
		SetExpr(pg18Table.ID, pg.UUIDv7()).
		Set(pg18Table.Label, "v1").
		Set(pg18Table.Score, pg.MustNumeric("10.00")).
		Returning(func(r *deform.Row) uuid7Row {
			return uuid7Row{
				ID:      r.Get(pg18Table.ID),
				Version: r.Get(pg.UUIDExtractVersion(pg18Table.ID)),
			}
		}).One(ctx)
	if err != nil {
		t.Fatalf("PG18 UUIDv7 insert failed: %v", err)
	}
	if inserted.ID.IsZero() || inserted.Version != 7 {
		t.Fatalf("PG18 UUIDv7 = (%s, version=%d), want non-zero v7", inserted.ID, inserted.Version)
	}

	// Verify binary wire SELECT of UUIDv7 + UUIDExtractVersion.
	selectedVer, err := target.client.SelectCol(pg.UUIDExtractVersion(pg18Table.ID)).
		From(pg18Table).
		Where(pg18Table.ID.Eq(inserted.ID)).
		One(ctx)
	if err != nil || selectedVer != 7 {
		t.Fatalf("PG18 SELECT UUIDExtractVersion = (%d, %v), want 7", selectedVer, err)
	}

	// 2. PG18 Update ... ReturningWith(OLD AS prev, NEW AS curr) with OldAlias/NewAlias.
	type updateDiff struct {
		OldLabel string
		NewLabel string
		OldScore pg.Numeric
		NewScore pg.Numeric
	}
	updDiff, err := target.client.Update(pg18Table).
		Set(pg18Table.Label, "v2").
		Set(pg18Table.Score, pg.MustNumeric("25.50")).
		Where(pg18Table.ID.Eq(inserted.ID)).
		ReturningWith(func(r *deform.Row) updateDiff {
			return updateDiff{
				OldLabel: r.Get(pg.OldAlias("prev", pg18Table.Label)),
				NewLabel: r.Get(pg.NewAlias("curr", pg18Table.Label)),
				OldScore: r.Get(pg.OldAlias("prev", pg18Table.Score)),
				NewScore: r.Get(pg.NewAlias("curr", pg18Table.Score)),
			}
		}, "prev", "curr").One(ctx)
	if err != nil {
		t.Fatalf("PG18 Update ReturningWith failed: %v", err)
	}
	if updDiff.OldLabel != "v1" || updDiff.NewLabel != "v2" ||
		updDiff.OldScore != pg.MustNumeric("10.00") || updDiff.NewScore != pg.MustNumeric("25.50") {
		t.Fatalf("PG18 Update ReturningWith = %+v", updDiff)
	}

	// 3. PG18 Merge ... ReturningWith default OLD/NEW aliases ("old"/"new") via pg.Old / pg.New.
	newID, err := target.client.SelectCol(pg.UUIDv7()).One(ctx)
	if err != nil {
		t.Fatalf("SELECT pg.UUIDv7() failed: %v", err)
	}
	for _, st := range []struct {
		id    pg.UUID
		label string
		score pg.Numeric
	}{
		{inserted.ID, "v3-merged", pg.MustNumeric("50.00")},
		{newID, "inserted-via-merge", pg.MustNumeric("99.99")},
	} {
		if _, err := target.client.Insert(pg18Staging).
			Set(pg18Staging.ID, st.id).
			Set(pg18Staging.Label, st.label).
			Set(pg18Staging.Score, st.score).
			Exec(ctx); err != nil {
			t.Fatalf("insert pg18Staging failed: %v", err)
		}
	}

	type mergeDelta struct {
		Action   string
		OldLabel sql.Null[string]
		NewLabel sql.Null[string]
		OldScore sql.Null[pg.Numeric]
		NewScore sql.Null[pg.Numeric]
	}
	deltas, err := target.client.Merge(pg18Table).
		Using(pg18Staging, pg18Table.ID.EqCol(pg18Staging.ID)).
		WhenMatched().Update().
		SetExpr(pg18Table.Label, pg18Staging.Label).
		SetExpr(pg18Table.Score, pg18Staging.Score).
		Done().
		WhenNotMatched().Insert().
		SetExpr(pg18Table.ID, pg18Staging.ID).
		SetExpr(pg18Table.Label, pg18Staging.Label).
		SetExpr(pg18Table.Score, pg18Staging.Score).
		Done().
		ReturningWith(func(r *deform.Row) mergeDelta {
			return mergeDelta{
				Action:   r.Get(pg.MergeAction()),
				OldLabel: r.GetNull(pg.Old(pg18Table.Label)),
				NewLabel: r.GetNull(pg.New(pg18Table.Label)),
				OldScore: r.GetNull(pg.Old(pg18Table.Score)),
				NewScore: r.GetNull(pg.New(pg18Table.Score)),
			}
		}, "", "").All(ctx)
	if err != nil {
		t.Fatalf("PG18 Merge ReturningWith failed: %v", err)
	}
	if len(deltas) != 2 {
		t.Fatalf("PG18 Merge ReturningWith len = %d, want 2 (%+v)", len(deltas), deltas)
	}
	for _, d := range deltas {
		switch d.Action {
		case "UPDATE":
			if !d.OldLabel.Valid || d.OldLabel.V != "v2" || !d.NewLabel.Valid || d.NewLabel.V != "v3-merged" ||
				!d.OldScore.Valid || d.OldScore.V != pg.MustNumeric("25.50") || !d.NewScore.Valid || d.NewScore.V != pg.MustNumeric("50.00") {
				t.Fatalf("unexpected PG18 MERGE UPDATE delta: %+v", d)
			}
		case "INSERT":
			if d.OldLabel.Valid || !d.NewLabel.Valid || d.NewLabel.V != "inserted-via-merge" ||
				d.OldScore.Valid || !d.NewScore.Valid || d.NewScore.V != pg.MustNumeric("99.99") {
				t.Fatalf("unexpected PG18 MERGE INSERT delta: %+v", d)
			}
		default:
			t.Fatalf("unexpected PG18 MERGE action: %+v", d)
		}
	}

}
