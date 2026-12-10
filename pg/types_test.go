package pg_test

import (
	"database/sql/driver"
	"encoding/binary"
	"encoding/json"
	"math"
	"net"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/pg"
)

var testItems = deform.NewTable(struct {
	deform.Meta `table:"items" schema:"public"`
	ID          deform.Col[int64]              `db:"id,pk,auto"`
	UID         deform.Col[pg.UUID]            `db:"uid"`
	Amount      deform.Col[pg.Numeric]         `db:"amount"`
	Name        deform.Col[string]             `db:"name"`
	Note        deform.NullCol[string]         `db:"note"`
	Payload     deform.JSONCol[map[string]any] `db:"payload"`
}{})

func TestUUID_ValuerScannerJSON(t *testing.T) {
	rawStr := "550e8400-e29b-41d4-a716-446655440000"
	u := pg.MustParseUUID(rawStr)
	if u.IsZero() {
		t.Fatal("expected non-zero UUID")
	}
	if got := u.String(); got != rawStr {
		t.Fatalf("String() = %q, want %q", got, rawStr)
	}
	v, err := u.Value()
	if err != nil || v != rawStr {
		t.Fatalf("Value() = (%v, %v), want (%q, nil)", v, err, rawStr)
	}

	// Alternative input formats
	for _, s := range []string{
		strings.ToUpper(rawStr),
		"550e8400e29b41d4a716446655440000",
		"{" + rawStr + "}",
		"urn:uuid:" + rawStr,
	} {
		var parsed pg.UUID
		if err := parsed.Scan(s); err != nil {
			t.Fatalf("Scan(%q) failed: %v", s, err)
		}
		if parsed != u {
			t.Fatalf("Scan(%q) = %s, want %s", s, parsed, u)
		}
	}

	// 16-byte binary wire scan
	var binScanned pg.UUID
	if err := binScanned.Scan(u[:]); err != nil {
		t.Fatalf("Scan(16-byte) failed: %v", err)
	}
	if binScanned != u {
		t.Fatalf("Scan(16-byte) = %s, want %s", binScanned, u)
	}

	// Text []byte scan
	var txtBytesScanned pg.UUID
	if err := txtBytesScanned.Scan([]byte(rawStr)); err != nil {
		t.Fatalf("Scan(text []byte) failed: %v", err)
	}
	if txtBytesScanned != u {
		t.Fatalf("Scan(text []byte) = %s, want %s", txtBytesScanned, u)
	}

	// [16]byte scan
	var arrScanned pg.UUID
	if err := arrScanned.Scan([16]byte(u)); err != nil {
		t.Fatalf("Scan([16]byte) failed: %v", err)
	}
	if arrScanned != u {
		t.Fatalf("Scan([16]byte) = %s, want %s", arrScanned, u)
	}

	// nil resets to zero
	if err := arrScanned.Scan(nil); err != nil || !arrScanned.IsZero() {
		t.Fatalf("Scan(nil) = (%s, %v), want zero", arrScanned, err)
	}

	// JSON round-trip
	jb, err := json.Marshal(u)
	if err != nil || string(jb) != `"`+rawStr+`"` {
		t.Fatalf("MarshalJSON = %s, err=%v", jb, err)
	}
	var ju pg.UUID
	if err := json.Unmarshal(jb, &ju); err != nil || ju != u {
		t.Fatalf("UnmarshalJSON = (%s, %v), want %s", ju, err, u)
	}
	if err := json.Unmarshal([]byte("null"), &ju); err != nil || !ju.IsZero() {
		t.Fatalf("UnmarshalJSON(null) = (%s, %v)", ju, err)
	}

	// Invalid UUIDs
	if _, err := pg.ParseUUID("not-a-uuid"); err == nil {
		t.Fatal("expected error for invalid UUID")
	}
	if err := ju.Scan(12345); err == nil {
		t.Fatal("expected error scanning int into UUID")
	}
}

func TestNumeric_TextAndBinaryWire(t *testing.T) {
	n := pg.MustNumeric("12345.6700")
	if v, err := n.Value(); err != nil || v != "12345.6700" {
		t.Fatalf("Value = (%v, %v)", v, err)
	}

	// Binary wire: -12345.6700 -> ndigits=3, weight=1, sign=0x4000, dscale=4, digits=[1, 2345, 6700]
	bin := make([]byte, 8+6)
	binary.BigEndian.PutUint16(bin[0:2], 3)      // ndigits
	binary.BigEndian.PutUint16(bin[2:4], 1)      // weight
	binary.BigEndian.PutUint16(bin[4:6], 0x4000) // negative
	binary.BigEndian.PutUint16(bin[6:8], 4)      // dscale
	binary.BigEndian.PutUint16(bin[8:10], 1)
	binary.BigEndian.PutUint16(bin[10:12], 2345)
	binary.BigEndian.PutUint16(bin[12:14], 6700)
	var scanned pg.Numeric
	if err := scanned.Scan(bin); err != nil {
		t.Fatalf("Scan(binary numeric) failed: %v", err)
	}
	if !scanned.Valid || scanned.Raw != "-12345.6700" {
		t.Fatalf("Scan(binary numeric) = %+v, want -12345.6700", scanned)
	}

	// Binary wire: 0.0005 -> ndigits=1, weight=-1, sign=0, dscale=4, digits=[5]
	binSmall := make([]byte, 10)
	binary.BigEndian.PutUint16(binSmall[0:2], 1)
	binary.BigEndian.PutUint16(binSmall[2:4], ^uint16(0)) // weight = -1
	binary.BigEndian.PutUint16(binSmall[4:6], 0)
	binary.BigEndian.PutUint16(binSmall[6:8], 4)
	binary.BigEndian.PutUint16(binSmall[8:10], 5)
	if err := scanned.Scan(binSmall); err != nil || scanned.Raw != "0.0005" {
		t.Fatalf("Scan(0.0005 binary) = (%+v, %v)", scanned, err)
	}

	// Binary wire NaN
	binNaN := make([]byte, 8)
	binary.BigEndian.PutUint16(binNaN[4:6], 0xC000)
	if err := scanned.Scan(binNaN); err != nil || scanned.Raw != "NaN" {
		t.Fatalf("Scan(NaN binary) = (%+v, %v)", scanned, err)
	}

	// Scan int64 / float64 / nil
	if err := scanned.Scan(int64(99)); err != nil || scanned.Raw != "99" {
		t.Fatalf("Scan(int64) = (%+v, %v)", scanned, err)
	}
	if err := scanned.Scan(nil); err != nil || scanned.Valid {
		t.Fatalf("Scan(nil) = (%+v, %v)", scanned, err)
	}

	// Invalid numeric
	if _, err := pg.NewNumeric("12.34; DROP TABLE x"); err == nil {
		t.Fatal("expected error for invalid numeric")
	}
}

func TestDateTimeIntervalMoney(t *testing.T) {
	// Date text & binary
	d := pg.NewDate(2026, time.December, 9)
	if v, err := d.Value(); err != nil || v != "2026-12-09" {
		t.Fatalf("Date.Value = (%v, %v)", v, err)
	}
	var d2 pg.Date
	if err := d2.Scan("infinity"); err != nil || d2.InfinityModifier != pg.Infinity {
		t.Fatalf("Date.Scan(infinity) = (%+v, %v)", d2, err)
	}
	if err := d2.Scan("-infinity"); err != nil || d2.InfinityModifier != pg.NegativeInfinity {
		t.Fatalf("Date.Scan(-infinity) = (%+v, %v)", d2, err)
	}
	// Binary date: days since 2000-01-01 = 1 -> 2000-01-02
	var dbuf [4]byte
	binary.BigEndian.PutUint32(dbuf[:], 1)
	if err := d2.Scan(dbuf[:]); err != nil || d2.String() != "2000-01-02" {
		t.Fatalf("Date.Scan(binary) = (%+v, %v)", d2, err)
	}

	// Interval text (postgres, iso_8601, verbose) & 16-byte binary
	iv, err := pg.ParseInterval("1 year 2 mons 3 days 04:05:06.5")
	if err != nil || iv.Months != 14 || iv.Days != 3 || iv.Microseconds != ((4*3600+5*60+6)*1_000_000+500_000) {
		t.Fatalf("ParseInterval = (%+v, %v)", iv, err)
	}
	isoIv, err := pg.ParseInterval("P1Y2M3DT4H5M6.5S")
	if err != nil || isoIv != iv {
		t.Fatalf("ParseInterval(ISO) = (%+v, %v), want %+v", isoIv, err, iv)
	}
	// 16-byte binary wire: int64 usec + int32 days + int32 months
	var ivBin [16]byte
	binary.BigEndian.PutUint64(ivBin[0:8], uint64(iv.Microseconds))
	binary.BigEndian.PutUint32(ivBin[8:12], uint32(iv.Days))
	binary.BigEndian.PutUint32(ivBin[12:16], uint32(iv.Months))
	var ivScan pg.Interval
	if err := ivScan.Scan(ivBin[:]); err != nil || ivScan != iv {
		t.Fatalf("Interval.Scan(binary) = (%+v, %v), want %+v", ivScan, err, iv)
	}

	// Time binary
	var tm pg.Time
	var tbuf [8]byte
	binary.BigEndian.PutUint64(tbuf[:], uint64((13*3600+45*60+9)*1_000_000+123000))
	if err := tm.Scan(tbuf[:]); err != nil || tm.String() != "13:45:09.123" {
		t.Fatalf("Time.Scan(binary) = (%+v, %v)", tm, err)
	}

	// Money
	m := pg.MustMoney("$19.95")
	if v, err := m.Value(); err != nil || v != "$19.95" {
		t.Fatalf("Money.Value = (%v, %v)", v, err)
	}
}

func TestNetworkTypes(t *testing.T) {
	in, err := pg.ParseInet("192.168.1.5/24")
	if err != nil || in.String() != "192.168.1.5/24" {
		t.Fatalf("ParseInet = (%+v, %v)", in, err)
	}
	// Binary inet: family=2, bits=24, isCidr=0, len=4, 10.0.0.5
	binInet := []byte{2, 24, 0, 4, 10, 0, 0, 5}
	var inScan pg.Inet
	if err := inScan.Scan(binInet); err != nil || inScan.String() != "10.0.0.5/24" {
		t.Fatalf("Inet.Scan(binary) = (%+v, %v)", inScan, err)
	}

	// CIDR rejects non-zero host bits
	if _, err := pg.ParseCIDR("192.168.1.5/24"); err == nil {
		t.Fatal("expected CIDR host bits error")
	}
	cidr, err := pg.ParseCIDR("192.168.1.0/24")
	if err != nil || cidr.Prefix != netip.MustParsePrefix("192.168.1.0/24") {
		t.Fatalf("ParseCIDR = (%+v, %v)", cidr, err)
	}

	// MacAddr text & 6-byte binary
	mac, err := pg.ParseMacAddr("08:00:2b:01:02:03")
	if err != nil || mac.String() != "08:00:2b:01:02:03" {
		t.Fatalf("ParseMacAddr = (%+v, %v)", mac, err)
	}
	var macScan pg.MacAddr
	if err := macScan.Scan([]byte{0x08, 0x00, 0x2b, 0x01, 0x02, 0x03}); err != nil {
		t.Fatalf("MacAddr.Scan(binary) failed: %v", err)
	}
	if macScan.Addr.String() != net.HardwareAddr([]byte{0x08, 0x00, 0x2b, 0x01, 0x02, 0x03}).String() {
		t.Fatalf("MacAddr.Scan(binary) = %s", macScan)
	}
}

func TestArray_ValuerAndTextBinaryScan(t *testing.T) {
	// nil vs empty slice Value()
	var nilArr pg.Array[string]
	if v, err := nilArr.Value(); err != nil || v != nil {
		t.Fatalf("nil Array.Value = (%v, %v), want (nil, nil)", v, err)
	}
	emptyArr := pg.Array[string]{}
	if v, err := emptyArr.Value(); err != nil || v != "{}" {
		t.Fatalf("empty Array.Value = (%v, %v), want ({}, nil)", v, err)
	}

	// Escaping text elements
	arr := pg.Array[string]{"hello", `a,b`, `say "hi"`, `back\slash`, "", "NULL"}
	v, err := arr.Value()
	if err != nil {
		t.Fatalf("Array.Value failed: %v", err)
	}
	var roundTrip pg.Array[string]
	if err := roundTrip.Scan(v); err != nil {
		t.Fatalf("Array.Scan(text) failed: %v", err)
	}
	if !reflect.DeepEqual(roundTrip, arr) {
		t.Fatalf("Array text roundtrip = %#v, want %#v", roundTrip, arr)
	}

	// Binary wire scan for int4 array [10, NULL, -5]
	// Header: ndim=1, hasNull=1, elemOID=23, dim=3, lbound=1
	var bin []byte
	bin = binary.BigEndian.AppendUint32(bin, 1)  // ndim
	bin = binary.BigEndian.AppendUint32(bin, 1)  // hasNull
	bin = binary.BigEndian.AppendUint32(bin, 23) // int4 OID
	bin = binary.BigEndian.AppendUint32(bin, 3)  // dim
	bin = binary.BigEndian.AppendUint32(bin, 1)  // lbound
	// elem 0: len=4, val=10
	bin = binary.BigEndian.AppendUint32(bin, 4)
	bin = binary.BigEndian.AppendUint32(bin, 10)
	// elem 1: NULL len=-1
	bin = binary.BigEndian.AppendUint32(bin, 0xFFFFFFFF)
	// elem 2: len=4, val=-5
	bin = binary.BigEndian.AppendUint32(bin, 4)
	neg5 := int32(-5)
	bin = binary.BigEndian.AppendUint32(bin, uint32(neg5))

	var intPtrs pg.Array[*int32]
	if err := intPtrs.Scan(bin); err != nil {
		t.Fatalf("Array.Scan(binary int4) failed: %v", err)
	}
	if len(intPtrs) != 3 || *intPtrs[0] != 10 || intPtrs[1] != nil || *intPtrs[2] != -5 {
		t.Fatalf("Array.Scan(binary int4) = %#v", intPtrs)
	}

	// Empty binary array ndim=0
	var emptyBin []byte
	emptyBin = binary.BigEndian.AppendUint32(emptyBin, 0)
	emptyBin = binary.BigEndian.AppendUint32(emptyBin, 0)
	emptyBin = binary.BigEndian.AppendUint32(emptyBin, 25)
	var emptyOut pg.Array[string]
	if err := emptyOut.Scan(emptyBin); err != nil || emptyOut == nil || len(emptyOut) != 0 {
		t.Fatalf("empty binary array scan = (%#v, %v)", emptyOut, err)
	}

	// Binary UUID array
	u1 := pg.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")
	var uBin []byte
	uBin = binary.BigEndian.AppendUint32(uBin, 1)
	uBin = binary.BigEndian.AppendUint32(uBin, 0)
	uBin = binary.BigEndian.AppendUint32(uBin, 2950) // UUID OID
	uBin = binary.BigEndian.AppendUint32(uBin, 1)
	uBin = binary.BigEndian.AppendUint32(uBin, 1)
	uBin = binary.BigEndian.AppendUint32(uBin, 16)
	uBin = append(uBin, u1[:]...)
	var uArr pg.Array[pg.UUID]
	if err := uArr.Scan(uBin); err != nil || len(uArr) != 1 || uArr[0] != u1 {
		t.Fatalf("UUID binary array scan = (%#v, %v)", uArr, err)
	}
}

func TestRangeAndMultirange_TextAndBinary(t *testing.T) {
	r := pg.NewRange[int32](1, 10, true, false)
	if v, err := r.Value(); err != nil || v != "[1,10)" {
		t.Fatalf("Range.Value = (%v, %v)", v, err)
	}

	var rScan pg.Range[int32]
	if err := rScan.Scan("[1,10)"); err != nil || rScan != r {
		t.Fatalf("Range.Scan(text) = (%+v, %v)", rScan, err)
	}
	if err := rScan.Scan("empty"); err != nil || !rScan.Empty {
		t.Fatalf("Range.Scan(empty) = (%+v, %v)", rScan, err)
	}

	// Binary int4range: flags=0x02 ([)), lower=5, upper=20
	var rBin []byte
	rBin = append(rBin, 0x02)
	rBin = binary.BigEndian.AppendUint32(rBin, 4)
	rBin = binary.BigEndian.AppendUint32(rBin, 5)
	rBin = binary.BigEndian.AppendUint32(rBin, 4)
	rBin = binary.BigEndian.AppendUint32(rBin, 20)
	if err := rScan.Scan(rBin); err != nil {
		t.Fatalf("Range.Scan(binary) failed: %v", err)
	}
	if rScan.Lower != 5 || rScan.Upper != 20 || !rScan.LowerInc || rScan.UpperInc || rScan.Empty {
		t.Fatalf("Range.Scan(binary) = %+v", rScan)
	}

	// Binary empty range: flags=0x01
	if err := rScan.Scan([]byte{0x01}); err != nil || !rScan.Empty {
		t.Fatalf("Range.Scan(binary empty) = (%+v, %v)", rScan, err)
	}

	// Binary unbounded lower, inclusive upper: flags=0x08|0x04 = 0x0c, upper=99
	var ubBin []byte
	ubBin = append(ubBin, 0x0c)
	ubBin = binary.BigEndian.AppendUint32(ubBin, 4)
	ubBin = binary.BigEndian.AppendUint32(ubBin, 99)
	if err := rScan.Scan(ubBin); err != nil || !rScan.LowerInf || rScan.Upper != 99 || !rScan.UpperInc {
		t.Fatalf("Range.Scan(binary unbounded) = (%+v, %v)", rScan, err)
	}

	// Multirange text & binary
	mr := pg.Multirange[int32]{
		pg.NewRange[int32](1, 5, true, false),
		pg.NewRange[int32](10, 20, true, false),
	}
	if v, err := mr.Value(); err != nil || v != "{[1,5),[10,20)}" {
		t.Fatalf("Multirange.Value = (%v, %v)", v, err)
	}
	var mrScan pg.Multirange[int32]
	if err := mrScan.Scan("{[1,5),[10,20)}"); err != nil || !reflect.DeepEqual(mrScan, mr) {
		t.Fatalf("Multirange.Scan(text) = (%+v, %v)", mrScan, err)
	}

	// Binary multirange
	var elem1 []byte
	elem1 = append(elem1, 0x02)
	elem1 = binary.BigEndian.AppendUint32(elem1, 4)
	elem1 = binary.BigEndian.AppendUint32(elem1, 1)
	elem1 = binary.BigEndian.AppendUint32(elem1, 4)
	elem1 = binary.BigEndian.AppendUint32(elem1, 5)

	var elem2 []byte
	elem2 = append(elem2, 0x02)
	elem2 = binary.BigEndian.AppendUint32(elem2, 4)
	elem2 = binary.BigEndian.AppendUint32(elem2, 10)
	elem2 = binary.BigEndian.AppendUint32(elem2, 4)
	elem2 = binary.BigEndian.AppendUint32(elem2, 20)

	var mrBin []byte
	mrBin = binary.BigEndian.AppendUint32(mrBin, 2)
	mrBin = binary.BigEndian.AppendUint32(mrBin, uint32(len(elem1)))
	mrBin = append(mrBin, elem1...)
	mrBin = binary.BigEndian.AppendUint32(mrBin, uint32(len(elem2)))
	mrBin = append(mrBin, elem2...)

	var mrBinScan pg.Multirange[int32]
	if err := mrBinScan.Scan(mrBin); err != nil || !reflect.DeepEqual(mrBinScan, mr) {
		t.Fatalf("Multirange.Scan(binary) = (%+v, %v)", mrBinScan, err)
	}
}

func TestGeometricXMLBitRawJSONEnum(t *testing.T) {
	// Point text & binary
	pt := pg.NewPoint(1.5, -2.5)
	if v, err := pt.Value(); err != nil || v != "(1.5,-2.5)" {
		t.Fatalf("Point.Value = (%v, %v)", v, err)
	}
	var ptBin [16]byte
	binary.BigEndian.PutUint64(ptBin[0:8], math.Float64bits(1.5))
	binary.BigEndian.PutUint64(ptBin[8:16], math.Float64bits(-2.5))
	var ptScan pg.Point
	if err := ptScan.Scan(ptBin[:]); err != nil || ptScan != pt {
		t.Fatalf("Point.Scan(binary) = (%+v, %v)", ptScan, err)
	}

	// Circle text & binary
	c := pg.NewCircle(pt, 3.25)
	var cScan pg.Circle
	if err := cScan.Scan("<(1.5,-2.5),3.25>"); err != nil || cScan != c {
		t.Fatalf("Circle.Scan(text) = (%+v, %v)", cScan, err)
	}

	// Path open/closed binary
	var pathBin []byte
	pathBin = append(pathBin, 1) // closed
	pathBin = binary.BigEndian.AppendUint32(pathBin, 2)
	pathBin = binary.BigEndian.AppendUint64(pathBin, math.Float64bits(0))
	pathBin = binary.BigEndian.AppendUint64(pathBin, math.Float64bits(0))
	pathBin = binary.BigEndian.AppendUint64(pathBin, math.Float64bits(1))
	pathBin = binary.BigEndian.AppendUint64(pathBin, math.Float64bits(2))
	var pathScan pg.Path
	if err := pathScan.Scan(pathBin); err != nil || !pathScan.Closed || len(pathScan.Points) != 2 {
		t.Fatalf("Path.Scan(binary) = (%+v, %v)", pathScan, err)
	}

	// XML accepts []byte and string
	var x pg.XML
	if err := x.Scan([]byte("<root/>")); err != nil || x != "<root/>" {
		t.Fatalf("XML.Scan([]byte) = (%q, %v)", x, err)
	}
	if err := x.Scan("<node>1</node>"); err != nil || x != "<node>1</node>" {
		t.Fatalf("XML.Scan(string) = (%q, %v)", x, err)
	}

	// Bit text & binary
	b := pg.MustBit("10101")
	if v, err := b.Value(); err != nil || v != "10101" {
		t.Fatalf("Bit.Value = (%v, %v)", v, err)
	}
	var bBin []byte
	bBin = binary.BigEndian.AppendUint32(bBin, 5)
	bBin = append(bBin, 0b10101000)
	var bScan pg.Bit
	if err := bScan.Scan(bBin); err != nil || bScan != b {
		t.Fatalf("Bit.Scan(binary) = (%+v, %v)", bScan, err)
	}

	// RawJSON & Enum
	var rj pg.RawJSON
	if err := rj.Scan([]byte(`{"a":1}`)); err != nil || string(rj) != `{"a":1}` {
		t.Fatalf("RawJSON.Scan = (%q, %v)", rj, err)
	}
	var e pg.Enum
	if err := e.Scan("active"); err != nil || e != "active" {
		t.Fatalf("Enum.Scan = (%q, %v)", e, err)
	}

	// 12-byte binary timetz: 13:45:09 +02:00 (zone = -7200 sec west of UTC)
	var tzBin [12]byte
	binary.BigEndian.PutUint64(tzBin[0:8], uint64((13*3600+45*60+9)*1_000_000))
	tzOff := int32(-7200)
	binary.BigEndian.PutUint32(tzBin[8:12], uint32(tzOff))
	var tzScan pg.Time
	if err := tzScan.Scan(tzBin[:]); err != nil || tzScan.String() != "13:45:09+02:00" {
		t.Fatalf("Time.Scan(binary timetz) = (%+v, %v)", tzScan, err)
	}

	// Printable-byte binary fallback for Line, Lseg, Box, Circle, Polygon (0x40='@' repeated)
	printableF64 := math.Float64frombits(0x4040404040404040)
	allAt := func(n int) []byte {
		buf := make([]byte, n)
		for i := range buf {
			buf[i] = '@'
		}
		return buf
	}
	var lineScan pg.Line
	if err := lineScan.Scan(allAt(24)); err != nil || !lineScan.Valid || lineScan.A != printableF64 {
		t.Fatalf("Line.Scan(printable binary) = (%+v, %v)", lineScan, err)
	}
	var lsegScan pg.Lseg
	if err := lsegScan.Scan(allAt(32)); err != nil || !lsegScan.Valid || lsegScan.P1.X != printableF64 {
		t.Fatalf("Lseg.Scan(printable binary) = (%+v, %v)", lsegScan, err)
	}
	var boxScan pg.Box
	if err := boxScan.Scan(allAt(32)); err != nil || !boxScan.Valid || boxScan.High.X != printableF64 {
		t.Fatalf("Box.Scan(printable binary) = (%+v, %v)", boxScan, err)
	}
	var circleScan pg.Circle
	if err := circleScan.Scan(allAt(24)); err != nil || !circleScan.Valid || circleScan.Radius != printableF64 {
		t.Fatalf("Circle.Scan(printable binary) = (%+v, %v)", circleScan, err)
	}

	// Far-future timestamp (>292 years from 2000) in binary Range[time.Time]
	farYear := time.Date(2500, 6, 15, 12, 0, 0, 0, time.UTC)
	farUsec := (farYear.Unix() - 946684800) * 1_000_000
	var tsRangeBin []byte
	tsRangeBin = append(tsRangeBin, 0x02) // [)
	tsRangeBin = binary.BigEndian.AppendUint32(tsRangeBin, 8)
	tsRangeBin = binary.BigEndian.AppendUint64(tsRangeBin, uint64(farUsec))
	tsRangeBin = binary.BigEndian.AppendUint32(tsRangeBin, 8)
	tsRangeBin = binary.BigEndian.AppendUint64(tsRangeBin, uint64(farUsec+1_000_000))
	var tsRange pg.Range[time.Time]
	if err := tsRange.Scan(tsRangeBin); err != nil || !tsRange.Lower.Equal(farYear) {
		t.Fatalf("Range[time.Time].Scan(far future) = (%+v, %v), want %v", tsRange, err, farYear)
	}

	var _ driver.Valuer = pg.UUID{}
	var _ driver.Valuer = pg.Numeric{}
	var _ driver.Valuer = pg.Array[int64]{}
	var _ driver.Valuer = pg.Range[int32]{}
	var _ driver.Valuer = pg.Multirange[int32]{}
	var _ driver.Valuer = pg.XML("")
}

func TestTypeValidationAndCasts(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	validTypes := []pg.Type{
		pg.TypeSmallInt,
		pg.TypeInt,
		pg.TypeBigInt,
		pg.TypeNumeric,
		pg.TypeDoublePrecision,
		pg.TypeRegconfig,
		pg.TypeTime,
		pg.TypeTimetz,
		pg.TypeTimestamp,
		pg.TypeTimestamptz,
		pg.ArrayType(pg.TypeText),
		pg.ArrayType(pg.TypeUUID),
		pg.ArrayType(pg.TypeTimestamptz),
		pg.CustomType("numeric(10, 2)"),
		pg.CustomType("character varying(255)"),
		pg.CustomType("timestamp(6) with time zone"),
		pg.CustomType("timestamptz(6)"),
		pg.CustomType("TIMESTAMPTZ(3)"),
		pg.CustomType("timetz(3)"),
		pg.CustomType("TIMETZ"),
		pg.CustomType("interval year to month"),
		pg.CustomType(`"my_schema"."status_enum"[]`),
	}
	for _, pt := range validTypes {
		if err := pt.Validate(); err != nil {
			t.Fatalf("expected valid type %q, got error: %v", pt, err)
		}
	}

	badTypes := []pg.Type{
		pg.CustomType(""),
		pg.CustomType("   "),
		pg.CustomType("int; DROP TABLE users"),
		pg.CustomType("text -- comment"),
		pg.CustomType("text /* block */"),
		pg.CustomType("'text'"),
		pg.CustomType("int\x00"),
		pg.CustomType("numeric(10, bad)"),
		pg.CustomType("text[abc]"),
		pg.CustomType("foo bar baz"),
		pg.CustomType("timestamptz()"),
		pg.CustomType("timestamptz with time zone"),
	}
	for _, pt := range badTypes {
		if err := pt.Validate(); err == nil {
			t.Fatalf("expected invalid type error for %q", pt)
		}
		_, _, err := b.SelectCol(pg.Cast[string](testItems.ID, pt)).From(testItems).ToSQL()
		if err == nil {
			t.Fatalf("expected Cast compile error for %q", pt)
		}
		_, _, err = b.SelectCol(pg.CastColon[string](testItems.ID, pt)).From(testItems).ToSQL()
		if err == nil {
			t.Fatalf("expected CastColon compile error for %q", pt)
		}
		_, _, err = b.SelectCol(pg.TypedVal("x", pt)).ToSQL()
		if err == nil {
			t.Fatalf("expected TypedVal compile error for %q", pt)
		}
	}

	sqlStr, args, err := b.Select2(
		pg.Cast[string](testItems.ID, pg.TypeText),
		pg.CastColon[int64](pg.TypedVal("42", pg.TypeText), pg.TypeBigInt).Add(1),
	).From(testItems).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL failed: %v", err)
	}
	want := `SELECT CAST("items"."id" AS text), ((($1::text)::bigint) + $2) FROM "public"."items"`
	if sqlStr != want || len(args) != 2 || args[0] != "42" || args[1] != int64(1) {
		t.Fatalf("got SQL %q args=%v, want %q", sqlStr, args, want)
	}
}
