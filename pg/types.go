package pg

import (
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/netip"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ir"
	"github.com/ecospec/go-deform/internal/sqltext"
)

var errInvalidType = errors.New("pg: invalid SQL type")

func init() {
	deform.RegisterType[UUID](deform.SQLType{PostgreSQL: "uuid"})
	deform.RegisterType[Numeric](deform.SQLType{PostgreSQL: "numeric"})
	deform.RegisterType[Money](deform.SQLType{PostgreSQL: "money"})
	deform.RegisterType[Date](deform.SQLType{PostgreSQL: "date"})
	deform.RegisterType[Time](deform.SQLType{PostgreSQL: "time"})
	deform.RegisterType[Interval](deform.SQLType{PostgreSQL: "interval"})
	deform.RegisterType[Inet](deform.SQLType{PostgreSQL: "inet"})
	deform.RegisterType[CIDR](deform.SQLType{PostgreSQL: "cidr"})
	deform.RegisterType[MacAddr](deform.SQLType{PostgreSQL: "macaddr"})
	deform.RegisterType[TSVector](deform.SQLType{PostgreSQL: "tsvector"})
	deform.RegisterType[TSQuery](deform.SQLType{PostgreSQL: "tsquery"})
	deform.RegisterType[Bit](deform.SQLType{PostgreSQL: "bit"})
	deform.RegisterType[XML](deform.SQLType{PostgreSQL: "xml"})
	deform.RegisterType[Point](deform.SQLType{PostgreSQL: "point"})
	deform.RegisterType[Line](deform.SQLType{PostgreSQL: "line"})
	deform.RegisterType[Lseg](deform.SQLType{PostgreSQL: "lseg"})
	deform.RegisterType[Box](deform.SQLType{PostgreSQL: "box"})
	deform.RegisterType[Path](deform.SQLType{PostgreSQL: "path"})
	deform.RegisterType[Polygon](deform.SQLType{PostgreSQL: "polygon"})
	deform.RegisterType[Circle](deform.SQLType{PostgreSQL: "circle"})
	deform.RegisterType[Range[int32]](deform.SQLType{PostgreSQL: "int4range"})
	deform.RegisterType[Range[int]](deform.SQLType{PostgreSQL: "int8range"})
	deform.RegisterType[Range[int64]](deform.SQLType{PostgreSQL: "int8range"})
	deform.RegisterType[Range[Numeric]](deform.SQLType{PostgreSQL: "numrange"})
	deform.RegisterType[Range[Date]](deform.SQLType{PostgreSQL: "daterange"})
	deform.RegisterType[Range[time.Time]](deform.SQLType{PostgreSQL: "tstzrange"})
	deform.RegisterType[Multirange[int32]](deform.SQLType{PostgreSQL: "int4multirange"})
	deform.RegisterType[Multirange[int]](deform.SQLType{PostgreSQL: "int8multirange"})
	deform.RegisterType[Multirange[int64]](deform.SQLType{PostgreSQL: "int8multirange"})
	deform.RegisterType[Multirange[Numeric]](deform.SQLType{PostgreSQL: "nummultirange"})
	deform.RegisterType[Multirange[Date]](deform.SQLType{PostgreSQL: "datemultirange"})
	deform.RegisterType[Multirange[time.Time]](deform.SQLType{PostgreSQL: "tstzmultirange"})
}

// RawJSON is JSON text that is not decoded; it is the same type as deform.RawJSON.
type RawJSON = deform.RawJSON

// Array is a PostgreSQL array; it is the same type as deform.Array.
type Array[T any] = deform.Array[T]

// TypedVal binds val as a positional parameter with an explicit PostgreSQL cast (CAST($N AS pgType)).
func TypedVal[V any](val V, pgType Type) deform.ScalarExpr[V] {
	validType, err := validatePGType(string(pgType))
	if err != nil {
		n := ir.NewNode(ir.OpInvalid, ir.NullNever)
		n.SetDBs(ir.PostgreSQL)
		n.SetVal(err)
		return deform.ExprFromNode[V](n)
	}
	return deform.ExprFromNode[V](db.Syntax("CAST", val, db.Keyword("AS "+validType)))
}

type Type string

const (
	TypeSmallInt        Type = "smallint"
	TypeInt             Type = "integer"
	TypeBigInt          Type = "bigint"
	TypeNumeric         Type = "numeric"
	TypeReal            Type = "real"
	TypeDoublePrecision Type = "double precision"
	TypeBool            Type = "boolean"
	TypeText            Type = "text"
	TypeVarchar         Type = "varchar"
	TypeChar            Type = "char"
	TypeBytea           Type = "bytea"
	TypeDate            Type = "date"
	TypeTime            Type = "time"
	TypeTimetz          Type = "timetz"
	TypeTimestamp       Type = "timestamp"
	TypeTimestamptz     Type = "timestamptz"
	TypeInterval        Type = "interval"
	TypeUUID            Type = "uuid"
	TypeJSON            Type = "json"
	TypeJSONB           Type = "jsonb"
	TypeJSONPath        Type = "jsonpath"
	TypeInet            Type = "inet"
	TypeCIDR            Type = "cidr"
	TypeMacAddr         Type = "macaddr"
	TypeMacAddr8        Type = "macaddr8"
	TypeTSVector        Type = "tsvector"
	TypeTSQuery         Type = "tsquery"
	TypeInt4Range       Type = "int4range"
	TypeInt8Range       Type = "int8range"
	TypeNumRange        Type = "numrange"
	TypeTSRange         Type = "tsrange"
	TypeTSTZRange       Type = "tstzrange"
	TypeDateRange       Type = "daterange"
	TypeInt4Multirange  Type = "int4multirange"
	TypeInt8Multirange  Type = "int8multirange"
	TypeNumMultirange   Type = "nummultirange"
	TypeTSMultirange    Type = "tsmultirange"
	TypeTSTZMultirange  Type = "tstzmultirange"
	TypeDateMultirange  Type = "datemultirange"
	TypePoint           Type = "point"
	TypeLine            Type = "line"
	TypeLseg            Type = "lseg"
	TypeBox             Type = "box"
	TypePath            Type = "path"
	TypePolygon         Type = "polygon"
	TypeCircle          Type = "circle"
	TypeXML             Type = "xml"
	TypeMoney           Type = "money"
	TypeBit             Type = "bit"
	TypeVarbit          Type = "varbit"
	TypeRegconfig       Type = "regconfig"
	TypeOID             Type = "oid"
)

// String returns the SQL type string.
func (t Type) String() string { return string(t) }

// Validate checks that t conforms to the safe PostgreSQL type grammar.
func (t Type) Validate() error {
	_, err := validatePGType(string(t))
	return err
}

// ArrayType returns the PostgreSQL array type corresponding to t.
func ArrayType(t Type) Type {
	trimmed := strings.TrimSpace(string(t))
	if trimmed == "" {
		return ""
	}
	return Type(trimmed + "[]")
}

// CustomType wraps a custom or parameterized PostgreSQL type name (e.g.
// "numeric(10,2)", "character varying(64)", "public.status_enum").
// Invalid type strings are rejected by Validate(), Cast, CastColon, and TypedVal.
func CustomType(name string) Type {
	return Type(strings.TrimSpace(name))
}

func validatePGType(raw string) (string, error) {
	s, err := sqltext.ValidateSQLType(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %v", errInvalidType, err)
	}
	return s, nil
}

type UUID [16]byte

// ParseUUID parses standard hyphenated, compact 32-hex, braced {...}, or urn:uuid: strings.
func ParseUUID(s string) (UUID, error) {
	var u UUID
	orig := s
	s = strings.TrimSpace(s)
	if len(s) >= 9 && strings.EqualFold(s[:9], "urn:uuid:") {
		s = s[9:]
	} else if len(s) >= 2 && s[0] == '{' && s[len(s)-1] == '}' {
		s = s[1 : len(s)-1]
	}
	var hexStr string
	switch len(s) {
	case 32:
		hexStr = s
	case 36:
		if s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
			return u, fmt.Errorf("pg: invalid UUID %q", orig)
		}
		hexStr = s[0:8] + s[9:13] + s[14:18] + s[19:23] + s[24:36]
	default:
		return u, fmt.Errorf("pg: invalid UUID %q", orig)
	}
	n, err := hex.Decode(u[:], []byte(hexStr))
	if err != nil || n != 16 {
		return UUID{}, fmt.Errorf("pg: invalid UUID %q", orig)
	}
	return u, nil
}

// MustParseUUID parses s or panics.
func MustParseUUID(s string) UUID {
	u, err := ParseUUID(s)
	if err != nil {
		panic(err)
	}
	return u
}

func (u UUID) IsZero() bool { return u == UUID{} }

func (u UUID) String() string {
	var buf [36]byte
	hex.Encode(buf[0:8], u[0:4])
	buf[8] = '-'
	hex.Encode(buf[9:13], u[4:6])
	buf[13] = '-'
	hex.Encode(buf[14:18], u[6:8])
	buf[18] = '-'
	hex.Encode(buf[19:23], u[8:10])
	buf[23] = '-'
	hex.Encode(buf[24:36], u[10:16])
	return string(buf[:])
}

func (u UUID) MarshalText() ([]byte, error) {
	return []byte(u.String()), nil
}

func (u *UUID) UnmarshalText(b []byte) error {
	parsed, err := ParseUUID(string(b))
	if err != nil {
		return err
	}
	*u = parsed
	return nil
}

func (u UUID) MarshalJSON() ([]byte, error) {
	var buf [38]byte
	buf[0] = '"'
	copy(buf[1:37], u.String())
	buf[37] = '"'
	return buf[:], nil
}

func (u *UUID) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "null" {
		*u = UUID{}
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	parsed, err := ParseUUID(s)
	if err != nil {
		return err
	}
	*u = parsed
	return nil
}

func (u UUID) Value() (driver.Value, error) {
	return u.String(), nil
}

func (u *UUID) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*u = UUID{}
		return nil
	case UUID:
		*u = v
		return nil
	case [16]byte:
		*u = UUID(v)
		return nil
	case []byte:
		if len(v) == 16 {
			copy(u[:], v)
			return nil
		}
		parsed, err := ParseUUID(string(v))
		if err != nil {
			return err
		}
		*u = parsed
		return nil
	case string:
		parsed, err := ParseUUID(v)
		if err != nil {
			return err
		}
		*u = parsed
		return nil
	default:
		return fmt.Errorf("pg: cannot scan %T into UUID", src)
	}
}

// Numeric represents an exact string-backed PostgreSQL numeric / decimal value.
type Numeric struct {
	Raw   string
	Valid bool
}

// NewNumeric validates and constructs a Numeric from a PostgreSQL decimal string.
func NewNumeric(raw string) (Numeric, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return Numeric{}, fmt.Errorf("pg: empty numeric string")
	}
	canon, ok := validateNumericText(s)
	if !ok {
		return Numeric{}, fmt.Errorf("pg: invalid numeric %q", raw)
	}
	return Numeric{Raw: canon, Valid: true}, nil
}

// MustNumeric validates raw or panics.
func MustNumeric(raw string) Numeric {
	n, err := NewNumeric(raw)
	if err != nil {
		panic(err)
	}
	return n
}

func validateNumericText(s string) (string, bool) {
	switch strings.ToLower(s) {
	case "nan":
		return "NaN", true
	case "infinity", "+infinity", "inf", "+inf":
		return "Infinity", true
	case "-infinity", "-inf":
		return "-Infinity", true
	}
	i := 0
	if s[i] == '+' || s[i] == '-' {
		i++
	}
	if i >= len(s) {
		return "", false
	}
	digits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		digits++
		i++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			digits++
			i++
		}
	}
	if digits == 0 {
		return "", false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		expDigits := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			expDigits++
			i++
		}
		if expDigits == 0 {
			return "", false
		}
	}
	if i != len(s) {
		return "", false
	}
	return s, true
}

func (n Numeric) String() string {
	if !n.Valid {
		return ""
	}
	return n.Raw
}

func (n Numeric) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}
	return n.Raw, nil
}

func (n Numeric) MarshalJSON() ([]byte, error) {
	if !n.Valid {
		return []byte("null"), nil
	}
	return json.Marshal(n.Raw)
}

func (n *Numeric) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "null" {
		*n = Numeric{}
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		parsed, err := NewNumeric(s)
		if err != nil {
			return err
		}
		*n = parsed
		return nil
	}
	parsed, err := NewNumeric(trimmed)
	if err != nil {
		return err
	}
	*n = parsed
	return nil
}

func (n *Numeric) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*n = Numeric{}
		return nil
	case Numeric:
		*n = v
		return nil
	case string:
		parsed, err := NewNumeric(v)
		if err != nil {
			return err
		}
		*n = parsed
		return nil
	case []byte:
		trimmed := sqltext.TrimASCIISpace(v)
		if hasNonPrintableOrNUL(trimmed) {
			parsed, err := decodeBinaryNumeric(v)
			if err != nil {
				return err
			}
			*n = parsed
			return nil
		}
		parsed, err := NewNumeric(string(v))
		if err != nil {
			return err
		}
		*n = parsed
		return nil
	case int64:
		*n = Numeric{Raw: strconv.FormatInt(v, 10), Valid: true}
		return nil
	case int:
		*n = Numeric{Raw: strconv.Itoa(v), Valid: true}
		return nil
	case int32:
		*n = Numeric{Raw: strconv.FormatInt(int64(v), 10), Valid: true}
		return nil
	case int16:
		*n = Numeric{Raw: strconv.FormatInt(int64(v), 10), Valid: true}
		return nil
	case float64:
		switch {
		case math.IsNaN(v):
			*n = Numeric{Raw: "NaN", Valid: true}
		case math.IsInf(v, 1):
			*n = Numeric{Raw: "Infinity", Valid: true}
		case math.IsInf(v, -1):
			*n = Numeric{Raw: "-Infinity", Valid: true}
		default:
			*n = Numeric{Raw: strconv.FormatFloat(v, 'f', -1, 64), Valid: true}
		}
		return nil
	case float32:
		return n.Scan(float64(v))
	default:
		return fmt.Errorf("pg: cannot scan %T into Numeric", src)
	}
}

func decodeBinaryNumeric(b []byte) (Numeric, error) {
	if len(b) < 8 {
		return Numeric{}, fmt.Errorf("pg: binary numeric too short (%d bytes)", len(b))
	}
	ndigits := int(int16(binary.BigEndian.Uint16(b[0:2])))
	weight := int(int16(binary.BigEndian.Uint16(b[2:4])))
	sign := binary.BigEndian.Uint16(b[4:6])
	dscale := int(binary.BigEndian.Uint16(b[6:8]))
	if ndigits < 0 || len(b) != 8+2*ndigits {
		return Numeric{}, fmt.Errorf("pg: invalid binary numeric length")
	}
	switch sign {
	case 0xC000:
		return Numeric{Raw: "NaN", Valid: true}, nil
	case 0xD000:
		return Numeric{Raw: "Infinity", Valid: true}, nil
	case 0xF000:
		return Numeric{Raw: "-Infinity", Valid: true}, nil
	case 0x0000, 0x4000:
	default:
		return Numeric{}, fmt.Errorf("pg: invalid binary numeric sign 0x%x", sign)
	}
	digits := make([]uint16, ndigits)
	for i := range digits {
		d := binary.BigEndian.Uint16(b[8+2*i : 10+2*i])
		if d >= 10000 {
			return Numeric{}, fmt.Errorf("pg: invalid base-10000 digit %d", d)
		}
		digits[i] = d
	}
	var sb strings.Builder
	if sign == 0x4000 {
		sb.WriteByte('-')
	}
	if ndigits == 0 || weight < 0 {
		sb.WriteByte('0')
	} else {
		for idx := 0; idx <= weight; idx++ {
			var d uint16
			if idx < ndigits {
				d = digits[idx]
			}
			if idx == 0 {
				sb.WriteString(strconv.Itoa(int(d)))
			} else {
				fmt.Fprintf(&sb, "%04d", d)
			}
		}
	}
	if dscale > 0 {
		sb.WriteByte('.')
		var frac strings.Builder
		startIdx := weight + 1
		if startIdx < 0 {
			zeros := (-startIdx) * 4
			if zeros > dscale {
				zeros = dscale
			}
			for z := 0; z < zeros; z++ {
				frac.WriteByte('0')
			}
			startIdx = 0
		}
		for idx := startIdx; frac.Len() < dscale; idx++ {
			var d uint16
			if idx >= 0 && idx < ndigits {
				d = digits[idx]
			}
			fmt.Fprintf(&frac, "%04d", d)
		}
		sb.WriteString(frac.String()[:dscale])
	}
	return Numeric{Raw: sb.String(), Valid: true}, nil
}

// Money represents a PostgreSQL money value.
type Money struct {
	Raw   string
	Valid bool
}

// NewMoney creates a Money value from a PostgreSQL money literal string (e.g. "$12.34").
func NewMoney(raw string) (Money, error) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.IndexByte(s, 0) >= 0 {
		return Money{}, fmt.Errorf("pg: invalid money string %q", raw)
	}
	return Money{Raw: s, Valid: true}, nil
}

func MustMoney(raw string) Money {
	m, err := NewMoney(raw)
	if err != nil {
		panic(err)
	}
	return m
}

func (m Money) String() string {
	if !m.Valid {
		return ""
	}
	return m.Raw
}

func (m Money) Value() (driver.Value, error) {
	if !m.Valid {
		return nil, nil
	}
	return m.Raw, nil
}

func (m *Money) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*m = Money{}
		return nil
	case Money:
		*m = v
		return nil
	case string:
		parsed, err := NewMoney(v)
		if err != nil {
			return err
		}
		*m = parsed
		return nil
	case []byte:
		parsed, err := NewMoney(string(v))
		if err != nil {
			return err
		}
		*m = parsed
		return nil
	default:
		return fmt.Errorf("pg: cannot scan %T into Money", src)
	}
}

// InfinityModifier represents PostgreSQL finite, infinity, and -infinity values.
type InfinityModifier int8

const (
	Finite           InfinityModifier = 0
	Infinity         InfinityModifier = 1
	NegativeInfinity InfinityModifier = -1
)

var pgDateEpoch = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// Date represents a PostgreSQL date value (including infinity/-infinity).
type Date struct {
	Time             time.Time
	InfinityModifier InfinityModifier
	Valid            bool
}

func NewDate(year int, month time.Month, day int) Date {
	return Date{Time: time.Date(year, month, day, 0, 0, 0, 0, time.UTC), Valid: true}
}

func DateFromTime(t time.Time) Date {
	return NewDate(t.Year(), t.Month(), t.Day())
}

func InfinityDate() Date    { return Date{InfinityModifier: Infinity, Valid: true} }
func NegInfinityDate() Date { return Date{InfinityModifier: NegativeInfinity, Valid: true} }

func (d Date) String() string {
	if !d.Valid {
		return ""
	}
	switch d.InfinityModifier {
	case Infinity:
		return "infinity"
	case NegativeInfinity:
		return "-infinity"
	default:
		return d.Time.Format("2006-01-02")
	}
}

func (d Date) Value() (driver.Value, error) {
	if !d.Valid {
		return nil, nil
	}
	return d.String(), nil
}

func (d *Date) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*d = Date{}
		return nil
	case Date:
		*d = v
		return nil
	case time.Time:
		*d = DateFromTime(v)
		return nil
	case string:
		return d.scanText(v)
	case []byte:
		if len(v) == 4 {
			days := int32(binary.BigEndian.Uint32(v))
			switch days {
			case math.MaxInt32:
				*d = InfinityDate()
			case math.MinInt32:
				*d = NegInfinityDate()
			default:
				*d = Date{Time: pgDateEpoch.AddDate(0, 0, int(days)), Valid: true}
			}
			return nil
		}
		return d.scanText(string(v))
	default:
		return fmt.Errorf("pg: cannot scan %T into Date", src)
	}
}

func (d *Date) scanText(s string) error {
	trimmed := strings.TrimSpace(s)
	switch strings.ToLower(trimmed) {
	case "infinity", "+infinity":
		*d = InfinityDate()
		return nil
	case "-infinity":
		*d = NegInfinityDate()
		return nil
	}
	for _, layout := range []string{"2006-01-02", time.RFC3339Nano, "2006-01-02 15:04:05.999999999Z07:00", "2006-01-02 15:04:05.999999999"} {
		if t, err := time.Parse(layout, trimmed); err == nil {
			*d = DateFromTime(t)
			return nil
		}
	}
	return fmt.Errorf("pg: invalid date %q", s)
}

// Time represents a PostgreSQL time / timetz value.
type Time struct {
	Raw   string
	Valid bool
}

func NewTime(raw string) (Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.IndexByte(s, 0) >= 0 {
		return Time{}, fmt.Errorf("pg: invalid time %q", raw)
	}
	return Time{Raw: s, Valid: true}, nil
}

func MustTime(raw string) Time {
	t, err := NewTime(raw)
	if err != nil {
		panic(err)
	}
	return t
}

func TimeFromTime(t time.Time) Time {
	return Time{Raw: t.Format("15:04:05.999999"), Valid: true}
}

func (t Time) String() string {
	if !t.Valid {
		return ""
	}
	return t.Raw
}

func (t Time) Value() (driver.Value, error) {
	if !t.Valid {
		return nil, nil
	}
	return t.Raw, nil
}

func (t *Time) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*t = Time{}
		return nil
	case Time:
		*t = v
		return nil
	case time.Time:
		*t = TimeFromTime(v)
		return nil
	case string:
		parsed, err := NewTime(v)
		if err != nil {
			return err
		}
		*t = parsed
		return nil
	case []byte:
		if len(v) == 12 && hasNonPrintableOrNUL(v) {
			*t = decodeBinaryTimeTZ(v)
			return nil
		}
		if len(v) == 8 && hasNonPrintableOrNUL(v) {
			usec := int64(binary.BigEndian.Uint64(v))
			*t = Time{Raw: formatTimeOfDayMicros(usec), Valid: true}
			return nil
		}
		parsed, err := NewTime(string(v))
		if err != nil {
			if len(v) == 12 {
				*t = decodeBinaryTimeTZ(v)
				return nil
			}
			return err
		}
		*t = parsed
		return nil
	default:
		return fmt.Errorf("pg: cannot scan %T into Time", src)
	}
}

func decodeBinaryTimeTZ(v []byte) Time {
	usec := int64(binary.BigEndian.Uint64(v[0:8]))
	// PostgreSQL timetz binary zone is seconds west of UTC (negate for ISO +HH:MM east).
	offsetEast := -int64(int32(binary.BigEndian.Uint32(v[8:12])))
	tzSign := byte('+')
	var absOff uint64
	if offsetEast < 0 {
		tzSign = '-'
		absOff = uint64(-offsetEast)
	} else {
		absOff = uint64(offsetEast)
	}
	hh := absOff / 3600
	mm := (absOff % 3600) / 60
	ss := absOff % 60
	base := formatTimeOfDayMicros(usec)
	if ss != 0 {
		return Time{Raw: fmt.Sprintf("%s%c%02d:%02d:%02d", base, tzSign, hh, mm, ss), Valid: true}
	}
	return Time{Raw: fmt.Sprintf("%s%c%02d:%02d", base, tzSign, hh, mm), Valid: true}
}

func formatTimeOfDayMicros(usec int64) string {
	sign := ""
	var absUsec uint64
	if usec < 0 {
		sign = "-"
		absUsec = uint64(-(usec + 1)) + 1
	} else {
		absUsec = uint64(usec)
	}
	totalSec := absUsec / 1_000_000
	remUsec := absUsec % 1_000_000
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	s := totalSec % 60
	if remUsec == 0 {
		return fmt.Sprintf("%s%02d:%02d:%02d", sign, h, m, s)
	}
	frac := fmt.Sprintf("%06d", remUsec)
	frac = strings.TrimRight(frac, "0")
	return fmt.Sprintf("%s%02d:%02d:%02d.%s", sign, h, m, s, frac)
}

// Interval represents a PostgreSQL interval value.
type Interval struct {
	Microseconds int64
	Days         int32
	Months       int32
	Valid        bool
}

func NewInterval(months, days int32, microseconds int64) Interval {
	return Interval{Microseconds: microseconds, Days: days, Months: months, Valid: true}
}

func IntervalFromDuration(d time.Duration) Interval {
	return Interval{Microseconds: d.Microseconds(), Valid: true}
}

func (iv Interval) String() string {
	if !iv.Valid {
		return ""
	}
	var parts []string
	if iv.Months != 0 {
		parts = append(parts, fmt.Sprintf("%d mons", iv.Months))
	}
	if iv.Days != 0 {
		parts = append(parts, fmt.Sprintf("%d days", iv.Days))
	}
	if iv.Microseconds != 0 || len(parts) == 0 {
		parts = append(parts, formatTimeOfDayMicros(iv.Microseconds))
	}
	return strings.Join(parts, " ")
}

func (iv Interval) Value() (driver.Value, error) {
	if !iv.Valid {
		return nil, nil
	}
	return iv.String(), nil
}

func (iv *Interval) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*iv = Interval{}
		return nil
	case Interval:
		*iv = v
		return nil
	case time.Duration:
		*iv = IntervalFromDuration(v)
		return nil
	case string:
		parsed, err := ParseInterval(v)
		if err != nil {
			return err
		}
		*iv = parsed
		return nil
	case []byte:
		if len(v) == 16 && hasNonPrintableOrNUL(v) {
			*iv = Interval{
				Microseconds: int64(binary.BigEndian.Uint64(v[0:8])),
				Days:         int32(binary.BigEndian.Uint32(v[8:12])),
				Months:       int32(binary.BigEndian.Uint32(v[12:16])),
				Valid:        true,
			}
			return nil
		}
		parsed, err := ParseInterval(string(v))
		if err == nil {
			*iv = parsed
			return nil
		}
		if len(v) == 16 {
			*iv = Interval{
				Microseconds: int64(binary.BigEndian.Uint64(v[0:8])),
				Days:         int32(binary.BigEndian.Uint32(v[8:12])),
				Months:       int32(binary.BigEndian.Uint32(v[12:16])),
				Valid:        true,
			}
			return nil
		}
		return err
	default:
		return fmt.Errorf("pg: cannot scan %T into Interval", src)
	}
}

// ParseInterval parses PostgreSQL postgres, postgres_verbose, iso_8601, and sql_standard interval formats.
func ParseInterval(s string) (Interval, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return Interval{}, fmt.Errorf("pg: empty interval")
	}
	if strings.HasPrefix(trimmed, "P") || strings.HasPrefix(trimmed, "p") {
		return parseISOInterval(trimmed)
	}
	tokens := strings.Fields(trimmed)
	var months int32
	var days int32
	var usec int64
	ago := false
	parsedComponents := 0
	i := 0
	if tokens[0] == "@" {
		i = 1
	}
	if len(tokens) > i && strings.EqualFold(tokens[len(tokens)-1], "ago") {
		ago = true
		tokens = tokens[:len(tokens)-1]
	}
	for i < len(tokens) {
		tok := tokens[i]
		if strings.Contains(tok, ":") {
			u, err := parseIntervalTimePart(tok)
			if err != nil {
				return Interval{}, err
			}
			usec += u
			parsedComponents++
			i++
			continue
		}
		// SQL standard year-month like "1-2" or "-1-2"
		if idx := strings.IndexByte(tok[1:], '-'); idx >= 0 {
			neg := tok[0] == '-'
			body := tok
			if neg || tok[0] == '+' {
				body = tok[1:]
			}
			ym := strings.SplitN(body, "-", 2)
			if len(ym) == 2 {
				y, err1 := strconv.ParseInt(ym[0], 10, 32)
				m, err2 := strconv.ParseInt(ym[1], 10, 32)
				if err1 == nil && err2 == nil {
					totalM := int32(y*12 + m)
					if neg {
						totalM = -totalM
					}
					months += totalM
					parsedComponents++
					i++
					continue
				}
			}
		}
		if i+1 < len(tokens) {
			unit := strings.ToLower(tokens[i+1])
			if val, err := strconv.ParseFloat(tok, 64); err == nil {
				switch unit {
				case "year", "years", "yr", "yrs", "y":
					months += int32(math.Round(val * 12))
					parsedComponents++
					i += 2
					continue
				case "mon", "mons", "month", "months":
					months += int32(math.Round(val))
					parsedComponents++
					i += 2
					continue
				case "week", "weeks", "w":
					days += int32(math.Round(val * 7))
					parsedComponents++
					i += 2
					continue
				case "day", "days", "d":
					days += int32(math.Round(val))
					parsedComponents++
					i += 2
					continue
				case "hour", "hours", "hr", "hrs", "h":
					usec += int64(math.Round(val * 3600 * 1_000_000))
					parsedComponents++
					i += 2
					continue
				case "min", "mins", "minute", "minutes", "m":
					usec += int64(math.Round(val * 60 * 1_000_000))
					parsedComponents++
					i += 2
					continue
				case "sec", "secs", "second", "seconds", "s":
					usec += int64(math.Round(val * 1_000_000))
					parsedComponents++
					i += 2
					continue
				}
			}
		}
		// Standalone day count followed by HH:MM:SS (SQL standard "3 04:05:06")
		if d, err := strconv.ParseInt(tok, 10, 32); err == nil && i+1 < len(tokens) && strings.Contains(tokens[i+1], ":") {
			days += int32(d)
			parsedComponents++
			i++
			continue
		}
		return Interval{}, fmt.Errorf("pg: invalid interval %q", s)
	}
	if parsedComponents == 0 {
		return Interval{}, fmt.Errorf("pg: invalid interval %q", s)
	}
	if ago {
		months, days, usec = -months, -days, -usec
	}
	return Interval{Microseconds: usec, Days: days, Months: months, Valid: true}, nil
}

func parseIntervalTimePart(tok string) (int64, error) {
	neg := false
	if strings.HasPrefix(tok, "-") {
		neg = true
		tok = tok[1:]
	} else if strings.HasPrefix(tok, "+") {
		tok = tok[1:]
	}
	parts := strings.Split(tok, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, fmt.Errorf("pg: invalid interval time %q", tok)
	}
	h, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("pg: invalid interval hours %q", parts[0])
	}
	m, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("pg: invalid interval minutes %q", parts[1])
	}
	var secUsec int64
	if len(parts) == 3 {
		secParts := strings.SplitN(parts[2], ".", 2)
		sec, err := strconv.ParseInt(secParts[0], 10, 64)
		if err != nil {
			return 0, fmt.Errorf("pg: invalid interval seconds %q", parts[2])
		}
		secUsec = sec * 1_000_000
		if len(secParts) == 2 && secParts[1] != "" {
			frac := secParts[1]
			if len(frac) > 6 {
				frac = frac[:6]
			}
			for len(frac) < 6 {
				frac += "0"
			}
			f, err := strconv.ParseInt(frac, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("pg: invalid interval fractional seconds %q", parts[2])
			}
			secUsec += f
		}
	}
	total := (h*3600+m*60)*1_000_000 + secUsec
	if neg {
		total = -total
	}
	return total, nil
}

func parseISOInterval(s string) (Interval, error) {
	rest := s[1:] // strip 'P'
	if rest == "" {
		return Interval{}, fmt.Errorf("pg: invalid ISO interval %q", s)
	}
	var months int32
	var days int32
	var usec int64
	inTime := false
	parsedComponents := 0
	for len(rest) > 0 {
		if rest[0] == 'T' || rest[0] == 't' {
			if inTime {
				return Interval{}, fmt.Errorf("pg: invalid ISO interval %q", s)
			}
			inTime = true
			rest = rest[1:]
			continue
		}
		j := 0
		if j < len(rest) && (rest[j] == '+' || rest[j] == '-') {
			j++
		}
		for j < len(rest) && ((rest[j] >= '0' && rest[j] <= '9') || rest[j] == '.') {
			j++
		}
		if j == 0 || j >= len(rest) {
			return Interval{}, fmt.Errorf("pg: invalid ISO interval %q", s)
		}
		val, err := strconv.ParseFloat(rest[:j], 64)
		if err != nil {
			return Interval{}, fmt.Errorf("pg: invalid ISO interval %q", s)
		}
		unit := rest[j]
		rest = rest[j+1:]
		switch {
		case !inTime && (unit == 'Y' || unit == 'y'):
			months += int32(math.Round(val * 12))
		case !inTime && (unit == 'M' || unit == 'm'):
			months += int32(math.Round(val))
		case !inTime && (unit == 'W' || unit == 'w'):
			days += int32(math.Round(val * 7))
		case !inTime && (unit == 'D' || unit == 'd'):
			days += int32(math.Round(val))
		case inTime && (unit == 'H' || unit == 'h'):
			usec += int64(math.Round(val * 3600 * 1_000_000))
		case inTime && (unit == 'M' || unit == 'm'):
			usec += int64(math.Round(val * 60 * 1_000_000))
		case inTime && (unit == 'S' || unit == 's'):
			usec += int64(math.Round(val * 1_000_000))
		default:
			return Interval{}, fmt.Errorf("pg: invalid ISO interval %q", s)
		}
		parsedComponents++
	}
	if parsedComponents == 0 {
		return Interval{}, fmt.Errorf("pg: invalid ISO interval %q", s)
	}
	return Interval{Microseconds: usec, Days: days, Months: months, Valid: true}, nil
}

// Inet represents a PostgreSQL inet host/network address.
type Inet struct {
	Prefix netip.Prefix
	Valid  bool
}

func NewInet(p netip.Prefix) Inet { return Inet{Prefix: p, Valid: p.IsValid()} }

func InetFromAddr(a netip.Addr) Inet {
	if !a.IsValid() {
		return Inet{}
	}
	return Inet{Prefix: netip.PrefixFrom(a, a.BitLen()), Valid: true}
}

func ParseInet(s string) (Inet, error) {
	trimmed := strings.TrimSpace(s)
	if strings.ContainsRune(trimmed, '/') {
		p, err := netip.ParsePrefix(trimmed)
		if err != nil {
			return Inet{}, fmt.Errorf("pg: invalid inet %q: %w", s, err)
		}
		return Inet{Prefix: p, Valid: true}, nil
	}
	a, err := netip.ParseAddr(trimmed)
	if err != nil {
		return Inet{}, fmt.Errorf("pg: invalid inet %q: %w", s, err)
	}
	return InetFromAddr(a), nil
}

func (n Inet) String() string {
	if !n.Valid {
		return ""
	}
	return n.Prefix.String()
}

func (n Inet) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}
	return n.Prefix.String(), nil
}

func (n *Inet) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*n = Inet{}
		return nil
	case Inet:
		*n = v
		return nil
	case netip.Prefix:
		*n = NewInet(v)
		return nil
	case netip.Addr:
		*n = InetFromAddr(v)
		return nil
	case *net.IPNet:
		if v == nil {
			*n = Inet{}
			return nil
		}
		p, err := ipNetToPrefix(v)
		if err != nil {
			return err
		}
		*n = Inet{Prefix: p, Valid: true}
		return nil
	case net.IP:
		a, ok := netip.AddrFromSlice(v)
		if !ok {
			return fmt.Errorf("pg: invalid net.IP")
		}
		*n = InetFromAddr(a.Unmap())
		return nil
	case string:
		parsed, err := ParseInet(v)
		if err != nil {
			return err
		}
		*n = parsed
		return nil
	case []byte:
		if isBinaryInet(v) {
			p, _, err := decodeBinaryInet(v)
			if err != nil {
				return err
			}
			*n = Inet{Prefix: p, Valid: true}
			return nil
		}
		parsed, err := ParseInet(string(v))
		if err != nil {
			return err
		}
		*n = parsed
		return nil
	default:
		return fmt.Errorf("pg: cannot scan %T into Inet", src)
	}
}

// CIDR represents a PostgreSQL cidr network block (host bits must be zero).
type CIDR struct {
	Prefix netip.Prefix
	Valid  bool
}

func NewCIDR(p netip.Prefix) CIDR {
	if !p.IsValid() {
		return CIDR{}
	}
	return CIDR{Prefix: p.Masked(), Valid: true}
}

func ParseCIDR(s string) (CIDR, error) {
	trimmed := strings.TrimSpace(s)
	if strings.ContainsRune(trimmed, '/') {
		p, err := netip.ParsePrefix(trimmed)
		if err != nil {
			return CIDR{}, fmt.Errorf("pg: invalid cidr %q: %w", s, err)
		}
		if p != p.Masked() {
			return CIDR{}, fmt.Errorf("pg: invalid cidr %q: non-zero host bits", s)
		}
		return CIDR{Prefix: p, Valid: true}, nil
	}
	a, err := netip.ParseAddr(trimmed)
	if err != nil {
		return CIDR{}, fmt.Errorf("pg: invalid cidr %q: %w", s, err)
	}
	return CIDR{Prefix: netip.PrefixFrom(a, a.BitLen()), Valid: true}, nil
}

func (c CIDR) String() string {
	if !c.Valid {
		return ""
	}
	return c.Prefix.String()
}

func (c CIDR) Value() (driver.Value, error) {
	if !c.Valid {
		return nil, nil
	}
	return c.Prefix.String(), nil
}

func (c *CIDR) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*c = CIDR{}
		return nil
	case CIDR:
		*c = v
		return nil
	case netip.Prefix:
		*c = NewCIDR(v)
		return nil
	case *net.IPNet:
		if v == nil {
			*c = CIDR{}
			return nil
		}
		p, err := ipNetToPrefix(v)
		if err != nil {
			return err
		}
		*c = NewCIDR(p)
		return nil
	case string:
		parsed, err := ParseCIDR(v)
		if err != nil {
			return err
		}
		*c = parsed
		return nil
	case []byte:
		if isBinaryInet(v) {
			p, _, err := decodeBinaryInet(v)
			if err != nil {
				return err
			}
			*c = NewCIDR(p)
			return nil
		}
		parsed, err := ParseCIDR(string(v))
		if err != nil {
			return err
		}
		*c = parsed
		return nil
	default:
		return fmt.Errorf("pg: cannot scan %T into CIDR", src)
	}
}

func ipNetToPrefix(n *net.IPNet) (netip.Prefix, error) {
	a, ok := netip.AddrFromSlice(n.IP)
	if !ok {
		return netip.Prefix{}, fmt.Errorf("pg: invalid IPNet address")
	}
	ones, _ := n.Mask.Size()
	return netip.PrefixFrom(a.Unmap(), ones), nil
}

func isBinaryInet(b []byte) bool {
	// PG inet/cidr binary header: [family (2=AF_INET, 3=AF_INET6), bits, isCidr, addrLen]
	return (len(b) == 8 || len(b) == 20) && (b[0] == 2 || b[0] == 3) && (b[3] == 4 || b[3] == 16)
}

func decodeBinaryInet(b []byte) (netip.Prefix, bool, error) {
	if len(b) < 4 {
		return netip.Prefix{}, false, fmt.Errorf("pg: binary inet too short")
	}
	family, bits, isCidr, addrLen := b[0], int(b[1]), b[2] != 0, int(b[3])
	if len(b) != 4+addrLen {
		return netip.Prefix{}, false, fmt.Errorf("pg: binary inet length mismatch")
	}
	switch family {
	case 2:
		if addrLen != 4 || bits > 32 {
			return netip.Prefix{}, false, fmt.Errorf("pg: invalid IPv4 binary inet")
		}
	case 3:
		if addrLen != 16 || bits > 128 {
			return netip.Prefix{}, false, fmt.Errorf("pg: invalid IPv6 binary inet")
		}
	default:
		return netip.Prefix{}, false, fmt.Errorf("pg: unknown inet family %d", family)
	}
	addr, ok := netip.AddrFromSlice(b[4:])
	if !ok {
		return netip.Prefix{}, false, fmt.Errorf("pg: invalid inet bytes")
	}
	return netip.PrefixFrom(addr, bits), isCidr, nil
}

// MacAddr represents a PostgreSQL macaddr (6-byte) or macaddr8 (8-byte) value.
type MacAddr struct {
	Addr  net.HardwareAddr
	Valid bool
}

func NewMacAddr(hw net.HardwareAddr) MacAddr {
	if len(hw) == 0 {
		return MacAddr{}
	}
	cp := make(net.HardwareAddr, len(hw))
	copy(cp, hw)
	return MacAddr{Addr: cp, Valid: true}
}

func ParseMacAddr(s string) (MacAddr, error) {
	hw, err := net.ParseMAC(strings.TrimSpace(s))
	if err != nil {
		return MacAddr{}, fmt.Errorf("pg: invalid macaddr %q: %w", s, err)
	}
	return MacAddr{Addr: hw, Valid: true}, nil
}

func (m MacAddr) String() string {
	if !m.Valid {
		return ""
	}
	return m.Addr.String()
}

func (m MacAddr) Value() (driver.Value, error) {
	if !m.Valid {
		return nil, nil
	}
	return m.Addr.String(), nil
}

func (m *MacAddr) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*m = MacAddr{}
		return nil
	case MacAddr:
		*m = NewMacAddr(v.Addr)
		return nil
	case net.HardwareAddr:
		*m = NewMacAddr(v)
		return nil
	case string:
		parsed, err := ParseMacAddr(v)
		if err != nil {
			return err
		}
		*m = parsed
		return nil
	case []byte:
		if len(v) == 6 || len(v) == 8 {
			*m = NewMacAddr(net.HardwareAddr(v))
			return nil
		}
		parsed, err := ParseMacAddr(string(v))
		if err != nil {
			return err
		}
		*m = parsed
		return nil
	default:
		return fmt.Errorf("pg: cannot scan %T into MacAddr", src)
	}
}

// TSVector represents a PostgreSQL tsvector text representation.
type TSVector string

func (t TSVector) Value() (driver.Value, error) { return string(t), nil }
func (t *TSVector) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*t = ""
		return nil
	case TSVector:
		*t = v
		return nil
	case string:
		*t = TSVector(v)
		return nil
	case []byte:
		*t = TSVector(v)
		return nil
	default:
		return fmt.Errorf("pg: cannot scan %T into TSVector", src)
	}
}

// TSQuery represents a PostgreSQL tsquery text representation.
type TSQuery string

func (t TSQuery) Value() (driver.Value, error) { return string(t), nil }
func (t *TSQuery) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*t = ""
		return nil
	case TSQuery:
		*t = v
		return nil
	case string:
		*t = TSQuery(v)
		return nil
	case []byte:
		*t = TSQuery(v)
		return nil
	default:
		return fmt.Errorf("pg: cannot scan %T into TSQuery", src)
	}
}

// Bit represents a PostgreSQL bit(n) / varbit(n) bit string ('0' and '1').
type Bit struct {
	Raw   string
	Valid bool
}

func NewBit(raw string) (Bit, error) {
	for i := 0; i < len(raw); i++ {
		if raw[i] != '0' && raw[i] != '1' {
			return Bit{}, fmt.Errorf("pg: invalid bit string %q", raw)
		}
	}
	return Bit{Raw: raw, Valid: true}, nil
}

func MustBit(raw string) Bit {
	b, err := NewBit(raw)
	if err != nil {
		panic(err)
	}
	return b
}

func (b Bit) String() string {
	if !b.Valid {
		return ""
	}
	return b.Raw
}

func (b Bit) Value() (driver.Value, error) {
	if !b.Valid {
		return nil, nil
	}
	return b.Raw, nil
}

func (b *Bit) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*b = Bit{}
		return nil
	case Bit:
		*b = v
		return nil
	case string:
		parsed, err := NewBit(v)
		if err != nil {
			return err
		}
		*b = parsed
		return nil
	case []byte:
		if len(v) >= 4 && !isOnlyBitChars(v) {
			bitLen := int(int32(binary.BigEndian.Uint32(v[0:4])))
			if bitLen >= 0 && len(v) == 4+(bitLen+7)/8 {
				var sb strings.Builder
				sb.Grow(bitLen)
				for idx := 0; idx < bitLen; idx++ {
					byteVal := v[4+idx/8]
					if (byteVal & (0x80 >> (idx % 8))) != 0 {
						sb.WriteByte('1')
					} else {
						sb.WriteByte('0')
					}
				}
				*b = Bit{Raw: sb.String(), Valid: true}
				return nil
			}
		}
		parsed, err := NewBit(string(v))
		if err != nil {
			return err
		}
		*b = parsed
		return nil
	default:
		return fmt.Errorf("pg: cannot scan %T into Bit", src)
	}
}

func isOnlyBitChars(b []byte) bool {
	for _, c := range b {
		if c != '0' && c != '1' {
			return false
		}
	}
	return true
}

// XML represents a PostgreSQL xml value.
type XML string

func (x XML) Value() (driver.Value, error) { return string(x), nil }

func (x *XML) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*x = ""
		return nil
	case XML:
		*x = v
		return nil
	case string:
		*x = XML(v)
		return nil
	case []byte:
		*x = XML(v)
		return nil
	default:
		return fmt.Errorf("pg: cannot scan %T into XML", src)
	}
}

type Enum string

func (e Enum) Value() (driver.Value, error) { return string(e), nil }

func (e *Enum) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*e = ""
		return nil
	case Enum:
		*e = v
		return nil
	case string:
		*e = Enum(v)
		return nil
	case []byte:
		*e = Enum(v)
		return nil
	default:
		return fmt.Errorf("pg: cannot scan %T into Enum", src)
	}
}

// ---------------------------------------------------------------------------
// Geometric Types: Point, Line, Lseg, Box, Path, Polygon, Circle
// ---------------------------------------------------------------------------

// Point represents a PostgreSQL point (x, y).
type Point struct {
	X, Y  float64
	Valid bool
}

func NewPoint(x, y float64) Point { return Point{X: x, Y: y, Valid: true} }

func (p Point) String() string {
	if !p.Valid {
		return ""
	}
	return fmt.Sprintf("(%s,%s)", strconv.FormatFloat(p.X, 'f', -1, 64), strconv.FormatFloat(p.Y, 'f', -1, 64))
}

func (p Point) Value() (driver.Value, error) {
	if !p.Valid {
		return nil, nil
	}
	return p.String(), nil
}

func (p *Point) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*p = Point{}
		return nil
	case Point:
		*p = v
		return nil
	case []byte:
		if len(v) == 16 && hasNonPrintableOrNUL(v) {
			*p = Point{
				X:     math.Float64frombits(binary.BigEndian.Uint64(v[0:8])),
				Y:     math.Float64frombits(binary.BigEndian.Uint64(v[8:16])),
				Valid: true,
			}
			return nil
		}
		parsed, err := parsePointText(string(v))
		if err != nil {
			if len(v) == 16 {
				*p = Point{
					X:     math.Float64frombits(binary.BigEndian.Uint64(v[0:8])),
					Y:     math.Float64frombits(binary.BigEndian.Uint64(v[8:16])),
					Valid: true,
				}
				return nil
			}
			return err
		}
		*p = parsed
		return nil
	case string:
		parsed, err := parsePointText(v)
		if err != nil {
			return err
		}
		*p = parsed
		return nil
	default:
		return fmt.Errorf("pg: cannot scan %T into Point", src)
	}
}

func parsePointText(s string) (Point, error) {
	t := strings.TrimSpace(s)
	if !strings.HasPrefix(t, "(") || !strings.HasSuffix(t, ")") {
		return Point{}, fmt.Errorf("pg: invalid point %q", s)
	}
	parts := strings.Split(t[1:len(t)-1], ",")
	if len(parts) != 2 {
		return Point{}, fmt.Errorf("pg: invalid point %q", s)
	}
	x, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	y, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err1 != nil || err2 != nil {
		return Point{}, fmt.Errorf("pg: invalid point %q", s)
	}
	return Point{X: x, Y: y, Valid: true}, nil
}

// Line represents a PostgreSQL infinite line {A, B, C} (Ax + By + C = 0).
type Line struct {
	A, B, C float64
	Valid   bool
}

func NewLine(a, b, c float64) Line { return Line{A: a, B: b, C: c, Valid: true} }

func (l Line) String() string {
	if !l.Valid {
		return ""
	}
	return fmt.Sprintf("{%s,%s,%s}",
		strconv.FormatFloat(l.A, 'f', -1, 64),
		strconv.FormatFloat(l.B, 'f', -1, 64),
		strconv.FormatFloat(l.C, 'f', -1, 64))
}

func (l Line) Value() (driver.Value, error) {
	if !l.Valid {
		return nil, nil
	}
	return l.String(), nil
}

func (l *Line) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*l = Line{}
		return nil
	case Line:
		*l = v
		return nil
	case []byte:
		if len(v) == 24 && hasNonPrintableOrNUL(v) {
			*l = decodeBinaryLine(v)
			return nil
		}
		if err := l.scanText(string(v)); err != nil {
			if len(v) == 24 {
				*l = decodeBinaryLine(v)
				return nil
			}
			return err
		}
		return nil
	case string:
		return l.scanText(v)
	default:
		return fmt.Errorf("pg: cannot scan %T into Line", src)
	}
}

func (l *Line) scanText(s string) error {
	t := strings.TrimSpace(s)
	if !strings.HasPrefix(t, "{") || !strings.HasSuffix(t, "}") {
		return fmt.Errorf("pg: invalid line %q", s)
	}
	parts := strings.Split(t[1:len(t)-1], ",")
	if len(parts) != 3 {
		return fmt.Errorf("pg: invalid line %q", s)
	}
	a, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	b, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	c, err3 := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return fmt.Errorf("pg: invalid line %q", s)
	}
	*l = Line{A: a, B: b, C: c, Valid: true}
	return nil
}

// Lseg represents a PostgreSQL line segment [(x1,y1),(x2,y2)].
type Lseg struct {
	P1, P2 Point
	Valid  bool
}

func NewLseg(p1, p2 Point) Lseg {
	p1.Valid, p2.Valid = true, true
	return Lseg{P1: p1, P2: p2, Valid: true}
}

func (l Lseg) String() string {
	if !l.Valid {
		return ""
	}
	p1, p2 := l.P1, l.P2
	p1.Valid, p2.Valid = true, true
	return fmt.Sprintf("[%s,%s]", p1.String(), p2.String())
}

func (l Lseg) Value() (driver.Value, error) {
	if !l.Valid {
		return nil, nil
	}
	return l.String(), nil
}

func (l *Lseg) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*l = Lseg{}
		return nil
	case Lseg:
		*l = v
		return nil
	case []byte:
		if len(v) == 32 && hasNonPrintableOrNUL(v) {
			*l = decodeBinaryLseg(v)
			return nil
		}
		if err := l.scanText(string(v)); err != nil {
			if len(v) == 32 {
				*l = decodeBinaryLseg(v)
				return nil
			}
			return err
		}
		return nil
	case string:
		return l.scanText(v)
	default:
		return fmt.Errorf("pg: cannot scan %T into Lseg", src)
	}
}

func (l *Lseg) scanText(s string) error {
	t := strings.TrimSpace(s)
	if len(t) >= 2 && ((t[0] == '[' && t[len(t)-1] == ']') || (t[0] == '(' && t[len(t)-1] == ')')) {
		t = strings.TrimSpace(t[1 : len(t)-1])
	}
	pts, err := parsePointList(t)
	if err != nil || len(pts) != 2 {
		return fmt.Errorf("pg: invalid lseg %q", s)
	}
	*l = Lseg{P1: pts[0], P2: pts[1], Valid: true}
	return nil
}

// Box represents a PostgreSQL rectangular box (x1,y1),(x2,y2).
type Box struct {
	High, Low Point
	Valid     bool
}

func NewBox(high, low Point) Box {
	high.Valid, low.Valid = true, true
	return Box{High: high, Low: low, Valid: true}
}

func (b Box) String() string {
	if !b.Valid {
		return ""
	}
	h, l := b.High, b.Low
	h.Valid, l.Valid = true, true
	return fmt.Sprintf("%s,%s", h.String(), l.String())
}

func (b Box) Value() (driver.Value, error) {
	if !b.Valid {
		return nil, nil
	}
	return b.String(), nil
}

func (b *Box) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*b = Box{}
		return nil
	case Box:
		*b = v
		return nil
	case []byte:
		if len(v) == 32 && hasNonPrintableOrNUL(v) {
			*b = decodeBinaryBox(v)
			return nil
		}
		if err := b.scanText(string(v)); err != nil {
			if len(v) == 32 {
				*b = decodeBinaryBox(v)
				return nil
			}
			return err
		}
		return nil
	case string:
		return b.scanText(v)
	default:
		return fmt.Errorf("pg: cannot scan %T into Box", src)
	}
}

func (b *Box) scanText(s string) error {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "((") && strings.HasSuffix(t, "))") {
		t = t[1 : len(t)-1]
	}
	pts, err := parsePointList(t)
	if err != nil || len(pts) != 2 {
		return fmt.Errorf("pg: invalid box %q", s)
	}
	*b = Box{High: pts[0], Low: pts[1], Valid: true}
	return nil
}

// Path represents a PostgreSQL open [...] or closed (...) geometric path.
type Path struct {
	Points []Point
	Closed bool
	Valid  bool
}

func NewPath(closed bool, points ...Point) Path {
	cp := make([]Point, len(points))
	for i, p := range points {
		p.Valid = true
		cp[i] = p
	}
	return Path{Points: cp, Closed: closed, Valid: true}
}

func (p Path) String() string {
	if !p.Valid {
		return ""
	}
	var sb strings.Builder
	if p.Closed {
		sb.WriteByte('(')
	} else {
		sb.WriteByte('[')
	}
	for i, pt := range p.Points {
		if i > 0 {
			sb.WriteByte(',')
		}
		pt.Valid = true
		sb.WriteString(pt.String())
	}
	if p.Closed {
		sb.WriteByte(')')
	} else {
		sb.WriteByte(']')
	}
	return sb.String()
}

func (p Path) Value() (driver.Value, error) {
	if !p.Valid {
		return nil, nil
	}
	return p.String(), nil
}

func (p *Path) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*p = Path{}
		return nil
	case Path:
		*p = NewPath(v.Closed, v.Points...)
		p.Valid = v.Valid
		return nil
	case []byte:
		if len(v) >= 5 && (v[0] == 0 || v[0] == 1) {
			npts := int(int32(binary.BigEndian.Uint32(v[1:5])))
			if npts >= 0 && len(v) == 5+16*npts {
				pts := make([]Point, npts)
				for i := range pts {
					off := 5 + 16*i
					pts[i] = NewPoint(
						math.Float64frombits(binary.BigEndian.Uint64(v[off:off+8])),
						math.Float64frombits(binary.BigEndian.Uint64(v[off+8:off+16])),
					)
				}
				*p = Path{Points: pts, Closed: v[0] == 1, Valid: true}
				return nil
			}
		}
		return p.scanText(string(v))
	case string:
		return p.scanText(v)
	default:
		return fmt.Errorf("pg: cannot scan %T into Path", src)
	}
}

func (p *Path) scanText(s string) error {
	t := strings.TrimSpace(s)
	if len(t) < 2 {
		return fmt.Errorf("pg: invalid path %q", s)
	}
	var closed bool
	switch {
	case t[0] == '(' && t[len(t)-1] == ')':
		closed = true
	case t[0] == '[' && t[len(t)-1] == ']':
		closed = false
	default:
		return fmt.Errorf("pg: invalid path %q", s)
	}
	pts, err := parsePointList(t[1 : len(t)-1])
	if err != nil {
		return fmt.Errorf("pg: invalid path %q: %w", s, err)
	}
	*p = Path{Points: pts, Closed: closed, Valid: true}
	return nil
}

// Polygon represents a PostgreSQL polygon ((x1,y1),...).
type Polygon struct {
	Points []Point
	Valid  bool
}

func NewPolygon(points ...Point) Polygon {
	cp := make([]Point, len(points))
	for i, p := range points {
		p.Valid = true
		cp[i] = p
	}
	return Polygon{Points: cp, Valid: true}
}

func (p Polygon) String() string {
	if !p.Valid {
		return ""
	}
	var sb strings.Builder
	sb.WriteByte('(')
	for i, pt := range p.Points {
		if i > 0 {
			sb.WriteByte(',')
		}
		pt.Valid = true
		sb.WriteString(pt.String())
	}
	sb.WriteByte(')')
	return sb.String()
}

func (p Polygon) Value() (driver.Value, error) {
	if !p.Valid {
		return nil, nil
	}
	return p.String(), nil
}

func (p *Polygon) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*p = Polygon{}
		return nil
	case Polygon:
		*p = NewPolygon(v.Points...)
		p.Valid = v.Valid
		return nil
	case []byte:
		if len(v) >= 4 && hasNonPrintableOrNUL(v) {
			if poly, ok := decodeBinaryPolygon(v); ok {
				*p = poly
				return nil
			}
		}
		if err := p.scanText(string(v)); err != nil {
			if poly, ok := decodeBinaryPolygon(v); ok {
				*p = poly
				return nil
			}
			return err
		}
		return nil
	case string:
		return p.scanText(v)
	default:
		return fmt.Errorf("pg: cannot scan %T into Polygon", src)
	}
}

func (p *Polygon) scanText(s string) error {
	t := strings.TrimSpace(s)
	if len(t) < 2 || t[0] != '(' || t[len(t)-1] != ')' {
		return fmt.Errorf("pg: invalid polygon %q", s)
	}
	pts, err := parsePointList(t[1 : len(t)-1])
	if err != nil || len(pts) == 0 {
		return fmt.Errorf("pg: invalid polygon %q", s)
	}
	*p = Polygon{Points: pts, Valid: true}
	return nil
}

// Circle represents a PostgreSQL circle <(x,y),r>.
type Circle struct {
	Center Point
	Radius float64
	Valid  bool
}

func NewCircle(center Point, radius float64) Circle {
	center.Valid = true
	return Circle{Center: center, Radius: radius, Valid: true}
}

func (c Circle) String() string {
	if !c.Valid {
		return ""
	}
	center := c.Center
	center.Valid = true
	return fmt.Sprintf("<%s,%s>", center.String(), strconv.FormatFloat(c.Radius, 'f', -1, 64))
}

func (c Circle) Value() (driver.Value, error) {
	if !c.Valid {
		return nil, nil
	}
	return c.String(), nil
}

func (c *Circle) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*c = Circle{}
		return nil
	case Circle:
		*c = v
		return nil
	case []byte:
		if len(v) == 24 && hasNonPrintableOrNUL(v) {
			*c = decodeBinaryCircle(v)
			return nil
		}
		if err := c.scanText(string(v)); err != nil {
			if len(v) == 24 {
				*c = decodeBinaryCircle(v)
				return nil
			}
			return err
		}
		return nil
	case string:
		return c.scanText(v)
	default:
		return fmt.Errorf("pg: cannot scan %T into Circle", src)
	}
}

func (c *Circle) scanText(s string) error {
	t := strings.TrimSpace(s)
	if len(t) < 2 || !((t[0] == '<' && t[len(t)-1] == '>') || (t[0] == '(' && t[len(t)-1] == ')')) {
		return fmt.Errorf("pg: invalid circle %q", s)
	}
	inner := strings.TrimSpace(t[1 : len(t)-1])
	closeParen := strings.LastIndexByte(inner, ')')
	if closeParen < 0 {
		return fmt.Errorf("pg: invalid circle %q", s)
	}
	pt, err := parsePointText(inner[:closeParen+1])
	if err != nil {
		return fmt.Errorf("pg: invalid circle %q: %w", s, err)
	}
	rest := strings.TrimSpace(inner[closeParen+1:])
	if !strings.HasPrefix(rest, ",") {
		return fmt.Errorf("pg: invalid circle %q", s)
	}
	r, err := strconv.ParseFloat(strings.TrimSpace(rest[1:]), 64)
	if err != nil {
		return fmt.Errorf("pg: invalid circle %q: %w", s, err)
	}
	*c = Circle{Center: pt, Radius: r, Valid: true}
	return nil
}

func parsePointList(s string) ([]Point, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	var pts []Point
	for i := 0; i < len(s); {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == ',') {
			i++
		}
		if i >= len(s) {
			break
		}
		if s[i] != '(' {
			return nil, fmt.Errorf("expected '(' in point list %q", s)
		}
		end := strings.IndexByte(s[i:], ')')
		if end < 0 {
			return nil, fmt.Errorf("unclosed '(' in point list %q", s)
		}
		pt, err := parsePointText(s[i : i+end+1])
		if err != nil {
			return nil, err
		}
		pts = append(pts, pt)
		i += end + 1
	}
	return pts, nil
}

func looksLikeRangeText(v []byte) bool {
	trimmed := sqltext.TrimASCIISpace(v)
	if len(trimmed) == 0 {
		return false
	}
	if trimmed[0] == '[' || trimmed[0] == '(' {
		return true
	}
	return len(trimmed) == 5 && strings.EqualFold(string(trimmed), "empty")
}

func decodeBinaryLine(v []byte) Line {
	return Line{
		A:     math.Float64frombits(binary.BigEndian.Uint64(v[0:8])),
		B:     math.Float64frombits(binary.BigEndian.Uint64(v[8:16])),
		C:     math.Float64frombits(binary.BigEndian.Uint64(v[16:24])),
		Valid: true,
	}
}

func decodeBinaryLseg(v []byte) Lseg {
	return Lseg{
		P1:    NewPoint(math.Float64frombits(binary.BigEndian.Uint64(v[0:8])), math.Float64frombits(binary.BigEndian.Uint64(v[8:16]))),
		P2:    NewPoint(math.Float64frombits(binary.BigEndian.Uint64(v[16:24])), math.Float64frombits(binary.BigEndian.Uint64(v[24:32]))),
		Valid: true,
	}
}

func decodeBinaryBox(v []byte) Box {
	return Box{
		High:  NewPoint(math.Float64frombits(binary.BigEndian.Uint64(v[0:8])), math.Float64frombits(binary.BigEndian.Uint64(v[8:16]))),
		Low:   NewPoint(math.Float64frombits(binary.BigEndian.Uint64(v[16:24])), math.Float64frombits(binary.BigEndian.Uint64(v[24:32]))),
		Valid: true,
	}
}

func decodeBinaryPolygon(v []byte) (Polygon, bool) {
	if len(v) < 4 {
		return Polygon{}, false
	}
	npts := int(int32(binary.BigEndian.Uint32(v[0:4])))
	if npts < 0 || npts > (len(v)-4)/16 || len(v) != 4+16*npts {
		return Polygon{}, false
	}
	pts := make([]Point, npts)
	for i := range pts {
		off := 4 + 16*i
		pts[i] = NewPoint(
			math.Float64frombits(binary.BigEndian.Uint64(v[off:off+8])),
			math.Float64frombits(binary.BigEndian.Uint64(v[off+8:off+16])),
		)
	}
	return Polygon{Points: pts, Valid: true}, true
}

func decodeBinaryCircle(v []byte) Circle {
	return Circle{
		Center: NewPoint(math.Float64frombits(binary.BigEndian.Uint64(v[0:8])), math.Float64frombits(binary.BigEndian.Uint64(v[8:16]))),
		Radius: math.Float64frombits(binary.BigEndian.Uint64(v[16:24])),
		Valid:  true,
	}
}

func hasNonPrintableOrNUL(b []byte) bool {
	for _, c := range b {
		if c < 0x20 || c == 0x7f {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// PostgreSQL Range[T] & Multirange[T]
// ---------------------------------------------------------------------------

// Range represents a PostgreSQL range type (int4range, int8range, numrange, tsrange, tstzrange, daterange).
type Range[T any] struct {
	Lower    T
	Upper    T
	LowerInc bool
	UpperInc bool
	LowerInf bool
	UpperInf bool
	Empty    bool
}

func NewRange[T any](lower, upper T, lowerInc, upperInc bool) Range[T] {
	return Range[T]{Lower: lower, Upper: upper, LowerInc: lowerInc, UpperInc: upperInc}
}

func EmptyRange[T any]() Range[T] {
	return Range[T]{Empty: true}
}

func (r Range[T]) String() string {
	if r.Empty {
		return "empty"
	}
	var sb strings.Builder
	if r.LowerInc && !r.LowerInf {
		sb.WriteByte('[')
	} else {
		sb.WriteByte('(')
	}
	if !r.LowerInf {
		sb.WriteString(formatRangeBound(r.Lower))
	}
	sb.WriteByte(',')
	if !r.UpperInf {
		sb.WriteString(formatRangeBound(r.Upper))
	}
	if r.UpperInc && !r.UpperInf {
		sb.WriteByte(']')
	} else {
		sb.WriteByte(')')
	}
	return sb.String()
}

func formatRangeBound(v any) string {
	var s string
	switch x := v.(type) {
	case driver.Valuer:
		dv, err := x.Value()
		if err == nil && dv != nil {
			s = fmt.Sprint(dv)
		}
	case time.Time:
		s = x.Format(time.RFC3339Nano)
	default:
		s = fmt.Sprint(x)
	}
	if s == "" || strings.ContainsAny(s, "\"\\,()[] \t") {
		return sqltext.QuotePGTextElement(s)
	}
	return s
}

func (r Range[T]) Value() (driver.Value, error) {
	return r.String(), nil
}

func (r *Range[T]) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*r = Range[T]{}
		return nil
	case Range[T]:
		*r = v
		return nil
	case string:
		return r.scanText(v)
	case []byte:
		if len(v) > 0 && !looksLikeRangeText(v) && v[0] < 0x20 {
			return r.scanBinary(v)
		}
		return r.scanText(string(v))
	default:
		return fmt.Errorf("pg: cannot scan %T into Range", src)
	}
}

func (r *Range[T]) scanText(s string) error {
	trimmed := strings.TrimSpace(s)
	if trimmed == "empty" {
		*r = Range[T]{Empty: true}
		return nil
	}
	if len(trimmed) < 3 {
		return fmt.Errorf("pg: invalid range %q", s)
	}
	var out Range[T]
	switch trimmed[0] {
	case '[':
		out.LowerInc = true
	case '(':
		out.LowerInc = false
	default:
		return fmt.Errorf("pg: invalid range lower bracket %q", s)
	}
	switch trimmed[len(trimmed)-1] {
	case ']':
		out.UpperInc = true
	case ')':
		out.UpperInc = false
	default:
		return fmt.Errorf("pg: invalid range upper bracket %q", s)
	}
	body := trimmed[1 : len(trimmed)-1]
	lowerStr, upperStr, err := splitRangeBounds(body)
	if err != nil {
		return fmt.Errorf("pg: invalid range %q: %w", s, err)
	}
	if lowerStr == nil {
		out.LowerInf = true
		out.LowerInc = false
	} else if err := sqltext.ScanPGTextValue(&out.Lower, *lowerStr); err != nil {
		return fmt.Errorf("pg: invalid range lower bound %q: %w", *lowerStr, err)
	}
	if upperStr == nil {
		out.UpperInf = true
		out.UpperInc = false
	} else if err := sqltext.ScanPGTextValue(&out.Upper, *upperStr); err != nil {
		return fmt.Errorf("pg: invalid range upper bound %q: %w", *upperStr, err)
	}
	*r = out
	return nil
}

func splitRangeBounds(body string) (lower, upper *string, err error) {
	i := 0
	readBound := func() (*string, error) {
		if i >= len(body) || body[i] == ',' {
			return nil, nil
		}
		if body[i] == '"' {
			i++
			var sb strings.Builder
			for i < len(body) {
				if body[i] == '\\' {
					i++
					if i >= len(body) {
						return nil, fmt.Errorf("unterminated escape")
					}
					sb.WriteByte(body[i])
					i++
					continue
				}
				if body[i] == '"' {
					if i+1 < len(body) && body[i+1] == '"' {
						sb.WriteByte('"')
						i += 2
						continue
					}
					i++
					s := sb.String()
					return &s, nil
				}
				sb.WriteByte(body[i])
				i++
			}
			return nil, fmt.Errorf("unterminated quote")
		}
		start := i
		for i < len(body) && body[i] != ',' {
			i++
		}
		s := body[start:i]
		return &s, nil
	}
	lo, err := readBound()
	if err != nil {
		return nil, nil, err
	}
	if i >= len(body) || body[i] != ',' {
		return nil, nil, fmt.Errorf("missing comma")
	}
	i++ // skip ','
	hi, err := readBound()
	if err != nil {
		return nil, nil, err
	}
	if i != len(body) {
		return nil, nil, fmt.Errorf("trailing characters")
	}
	return lo, hi, nil
}

const (
	rangeEmptyMask   byte = 1
	rangeLBIncMask   byte = 2
	rangeUBIncMask   byte = 4
	rangeLBInfMask   byte = 8
	rangeUBInfMask   byte = 16
	rangeContainment      = rangeEmptyMask | rangeLBIncMask | rangeUBIncMask | rangeLBInfMask | rangeUBInfMask
)

func (r *Range[T]) scanBinary(src []byte) error {
	if len(src) < 1 {
		return fmt.Errorf("pg: empty binary range")
	}
	flags := src[0]
	if flags&^rangeContainment != 0 {
		return fmt.Errorf("pg: unknown binary range flags 0x%x", flags)
	}
	if flags&rangeEmptyMask != 0 {
		if len(src) != 1 {
			return fmt.Errorf("pg: trailing bytes in empty binary range")
		}
		*r = Range[T]{Empty: true}
		return nil
	}
	var out Range[T]
	out.LowerInf = flags&rangeLBInfMask != 0
	out.UpperInf = flags&rangeUBInfMask != 0
	out.LowerInc = !out.LowerInf && (flags&rangeLBIncMask != 0)
	out.UpperInc = !out.UpperInf && (flags&rangeUBIncMask != 0)
	pos := 1
	if !out.LowerInf {
		if pos+4 > len(src) {
			return fmt.Errorf("pg: truncated binary range lower bound")
		}
		blen := int(int32(binary.BigEndian.Uint32(src[pos : pos+4])))
		pos += 4
		if blen < 0 || pos+blen > len(src) {
			return fmt.Errorf("pg: invalid binary range lower length %d", blen)
		}
		if err := decodeBinaryRangeBound(src[pos:pos+blen], &out.Lower); err != nil {
			return fmt.Errorf("pg: binary range lower bound: %w", err)
		}
		pos += blen
	}
	if !out.UpperInf {
		if pos+4 > len(src) {
			return fmt.Errorf("pg: truncated binary range upper bound")
		}
		blen := int(int32(binary.BigEndian.Uint32(src[pos : pos+4])))
		pos += 4
		if blen < 0 || pos+blen > len(src) {
			return fmt.Errorf("pg: invalid binary range upper length %d", blen)
		}
		if err := decodeBinaryRangeBound(src[pos:pos+blen], &out.Upper); err != nil {
			return fmt.Errorf("pg: binary range upper bound: %w", err)
		}
		pos += blen
	}
	if pos != len(src) {
		return fmt.Errorf("pg: trailing bytes in binary range")
	}
	*r = out
	return nil
}

func decodeBinaryRangeBound[T any](b []byte, dst *T) error {
	switch d := any(dst).(type) {
	case *int32:
		if len(b) != 4 {
			return fmt.Errorf("invalid int4 bound length %d", len(b))
		}
		*d = int32(binary.BigEndian.Uint32(b))
		return nil
	case *int64:
		if len(b) != 8 {
			return fmt.Errorf("invalid int8 bound length %d", len(b))
		}
		*d = int64(binary.BigEndian.Uint64(b))
		return nil
	case *int:
		switch len(b) {
		case 4:
			*d = int(int32(binary.BigEndian.Uint32(b)))
		case 8:
			*d = int(int64(binary.BigEndian.Uint64(b)))
		default:
			return fmt.Errorf("invalid int bound length %d", len(b))
		}
		return nil
	case *float32:
		if len(b) != 4 {
			return fmt.Errorf("invalid float4 bound length %d", len(b))
		}
		*d = math.Float32frombits(binary.BigEndian.Uint32(b))
		return nil
	case *float64:
		if len(b) != 8 {
			return fmt.Errorf("invalid float8 bound length %d", len(b))
		}
		*d = math.Float64frombits(binary.BigEndian.Uint64(b))
		return nil
	case *time.Time:
		switch len(b) {
		case 4:
			days := int32(binary.BigEndian.Uint32(b))
			*d = pgDateEpoch.AddDate(0, 0, int(days))
			return nil
		case 8:
			usec := int64(binary.BigEndian.Uint64(b))
			*d = sqltext.PGMicrosToTime(usec)
			return nil
		default:
			return fmt.Errorf("invalid time bound length %d", len(b))
		}
	case *string:
		*d = string(b)
		return nil
	}
	if sc, ok := any(dst).(sql.Scanner); ok {
		cp := make([]byte, len(b))
		copy(cp, b)
		return sc.Scan(cp)
	}
	return fmt.Errorf("unsupported binary range bound type %T", dst)
}

// Multirange represents a PostgreSQL multirange type.
type Multirange[T any] []Range[T]

func (m Multirange[T]) Value() (driver.Value, error) {
	if m == nil {
		return nil, nil
	}
	var sb strings.Builder
	sb.WriteByte('{')
	for i, r := range m {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(r.String())
	}
	sb.WriteByte('}')
	return sb.String(), nil
}

func (m *Multirange[T]) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*m = nil
		return nil
	case Multirange[T]:
		if v == nil {
			*m = nil
			return nil
		}
		cp := make(Multirange[T], len(v))
		copy(cp, v)
		*m = cp
		return nil
	case string:
		return m.scanText(v)
	case []byte:
		trimmed := strings.TrimSpace(string(v))
		if len(trimmed) > 0 && trimmed[0] == '{' {
			return m.scanText(string(v))
		}
		return m.scanBinary(v)
	default:
		if rv := reflect.ValueOf(src); rv.IsValid() && rv.Kind() == reflect.Slice && rv.Type().ConvertibleTo(reflect.TypeFor[Multirange[T]]()) {
			if rv.IsNil() {
				*m = nil
				return nil
			}
			dst := make(Multirange[T], rv.Len())
			dv := reflect.ValueOf(dst)
			for i := range rv.Len() {
				dv.Index(i).Set(rv.Index(i))
			}
			*m = dst
			return nil
		}
		return fmt.Errorf("pg: cannot scan %T into Multirange", src)
	}
}

func (m *Multirange[T]) scanText(s string) error {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) < 2 || trimmed[0] != '{' || trimmed[len(trimmed)-1] != '}' {
		return fmt.Errorf("pg: invalid multirange %q", s)
	}
	inner := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
	if inner == "" {
		*m = make(Multirange[T], 0)
		return nil
	}
	parts, err := splitMultirangeElements(inner)
	if err != nil {
		return fmt.Errorf("pg: invalid multirange %q: %w", s, err)
	}
	out := make(Multirange[T], len(parts))
	for i, p := range parts {
		if err := out[i].scanText(p); err != nil {
			return fmt.Errorf("pg: multirange element %d: %w", i, err)
		}
	}
	*m = out
	return nil
}

func splitMultirangeElements(inner string) ([]string, error) {
	var parts []string
	i := 0
	for i < len(inner) {
		for i < len(inner) && unicode.IsSpace(rune(inner[i])) {
			i++
		}
		if i >= len(inner) {
			break
		}
		start := i
		inQuote := false
		depth := 0
		for i < len(inner) {
			c := inner[i]
			if inQuote {
				if c == '\\' {
					if i+1 >= len(inner) {
						return nil, fmt.Errorf("unterminated escape in multirange")
					}
					i += 2
					continue
				}
				if c == '"' {
					inQuote = false
				}
				i++
				continue
			}
			switch c {
			case '"':
				inQuote = true
			case '[', '(':
				depth++
			case ']', ')':
				depth--
			case ',':
				if depth == 0 {
					parts = append(parts, strings.TrimSpace(inner[start:i]))
					i++
					goto next
				}
			}
			i++
		}
		if inQuote {
			return nil, fmt.Errorf("unterminated quote in multirange")
		}
		parts = append(parts, strings.TrimSpace(inner[start:i]))
	next:
	}
	return parts, nil
}

func (m *Multirange[T]) scanBinary(src []byte) error {
	if len(src) < 4 {
		return fmt.Errorf("pg: binary multirange too short (%d bytes)", len(src))
	}
	count := int(int32(binary.BigEndian.Uint32(src[0:4])))
	if count < 0 || count > (len(src)-4)/4 {
		return fmt.Errorf("pg: invalid binary multirange count %d", count)
	}
	pos := 4
	out := make(Multirange[T], count)
	for i := 0; i < count; i++ {
		if pos+4 > len(src) {
			return fmt.Errorf("pg: truncated binary multirange element %d", i)
		}
		rlen := int(int32(binary.BigEndian.Uint32(src[pos : pos+4])))
		pos += 4
		if rlen < 1 || pos+rlen > len(src) {
			return fmt.Errorf("pg: invalid binary multirange element %d length %d", i, rlen)
		}
		if err := out[i].scanBinary(src[pos : pos+rlen]); err != nil {
			return fmt.Errorf("pg: binary multirange element %d: %w", i, err)
		}
		pos += rlen
	}
	if pos != len(src) {
		return fmt.Errorf("pg: trailing bytes in binary multirange")
	}
	*m = out
	return nil
}
