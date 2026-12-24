package deform

import (
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/ecospec/go-deform/internal/sqltext"
)

func (a Array[T]) Value() (driver.Value, error) {
	if a == nil {
		return nil, nil
	}
	if len(a) == 0 {
		return "{}", nil
	}
	var sb strings.Builder
	sb.WriteByte('{')
	for i, elem := range a {
		if i > 0 {
			sb.WriteByte(',')
		}
		s, err := formatArrayElem(elem)
		if err != nil {
			return nil, err
		}
		sb.WriteString(s)
	}
	sb.WriteByte('}')
	return sb.String(), nil
}

func formatArrayElem(elem any) (string, error) {
	for elem != nil {
		rv := reflect.ValueOf(elem)
		if rv.Kind() == reflect.Pointer {
			if rv.IsNil() {
				return "NULL", nil
			}
			if v, ok := elem.(driver.Valuer); ok {
				dv, err := v.Value()
				if err != nil {
					return "", err
				}
				if dv == nil {
					return "NULL", nil
				}
				return formatDriverValueForArray(dv), nil
			}
			elem = rv.Elem().Interface()
			continue
		}
		if v, ok := elem.(driver.Valuer); ok {
			dv, err := v.Value()
			if err != nil {
				return "", err
			}
			if dv == nil {
				return "NULL", nil
			}
			return formatDriverValueForArray(dv), nil
		}
		return formatDriverValueForArray(elem), nil
	}
	return "NULL", nil
}

func formatDriverValueForArray(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case string:
		return sqltext.QuotePGTextElement(x)
	case []byte:
		if x == nil {
			return "NULL"
		}
		return sqltext.QuotePGTextElement(`\x` + hex.EncodeToString(x))
	case bool:
		if x {
			return "t"
		}
		return "f"
	case int:
		return strconv.Itoa(x)
	case int8:
		return strconv.FormatInt(int64(x), 10)
	case int16:
		return strconv.FormatInt(int64(x), 10)
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint:
		return strconv.FormatUint(uint64(x), 10)
	case uint8:
		return strconv.FormatUint(uint64(x), 10)
	case uint16:
		return strconv.FormatUint(uint64(x), 10)
	case uint32:
		return strconv.FormatUint(uint64(x), 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case float32:
		return strconv.FormatFloat(float64(x), 'g', -1, 32)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case time.Time:
		return sqltext.QuotePGTextElement(x.Format(time.RFC3339Nano))
	case fmt.Stringer:
		return sqltext.QuotePGTextElement(x.String())
	default:
		rv := reflect.ValueOf(v)
		if rv.IsValid() && rv.Kind() == reflect.Slice && rv.Type().Elem().Kind() == reflect.Uint8 {
			if rv.IsNil() {
				return "NULL"
			}
			return sqltext.QuotePGTextElement(`\x` + hex.EncodeToString(rv.Bytes()))
		}
		return sqltext.QuotePGTextElement(fmt.Sprint(x))
	}
}

func (a *Array[T]) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*a = nil
		return nil
	case Array[T]:
		if v == nil {
			*a = nil
			return nil
		}
		cp := make(Array[T], len(v))
		copy(cp, v)
		*a = cp
		return nil
	case []T:
		if v == nil {
			*a = nil
			return nil
		}
		cp := make(Array[T], len(v))
		copy(cp, v)
		*a = cp
		return nil
	case []any:
		out := make(Array[T], len(v))
		for i, item := range v {
			if err := scanValueInto(&out[i], item); err != nil {
				return fmt.Errorf("deform: array element %d: %w", i, err)
			}
		}
		*a = out
		return nil
	case string:
		return a.scanText(v)
	case []byte:
		if v == nil {
			*a = nil
			return nil
		}
		trimmed := strings.TrimSpace(string(v))
		if len(v) >= 12 && (len(trimmed) == 0 || (trimmed[0] != '{' && trimmed[0] != '[')) {
			return a.scanBinary(v)
		}
		return a.scanText(string(v))
	default:
		return fmt.Errorf("deform: cannot scan %T into Array", src)
	}
}

func (a *Array[T]) scanText(s string) error {
	elems, err := parsePGTextArray(s)
	if err != nil {
		return err
	}
	out := make(Array[T], len(elems))
	for i, el := range elems {
		if el.isNull {
			if err := scanValueInto(&out[i], nil); err != nil {
				return fmt.Errorf("deform: array element %d: %w", i, err)
			}
			continue
		}
		if err := sqltext.ScanPGTextValue(&out[i], el.val); err != nil {
			return fmt.Errorf("deform: array element %d: %w", i, err)
		}
	}
	*a = out
	return nil
}

type parsedArrayElem struct {
	val    string
	isNull bool
}

func parsePGTextArray(s string) ([]parsedArrayElem, error) {
	rest := strings.TrimSpace(s)
	// Strip optional dimension prefix e.g. "[1:3]={a,b,c}"
	if strings.HasPrefix(rest, "[") {
		eq := strings.IndexByte(rest, '=')
		if eq < 0 {
			return nil, fmt.Errorf("deform: invalid array %q", s)
		}
		rest = strings.TrimSpace(rest[eq+1:])
	}
	if len(rest) < 2 || rest[0] != '{' || rest[len(rest)-1] != '}' {
		return nil, fmt.Errorf("deform: invalid array %q", s)
	}
	inner := rest[1 : len(rest)-1]
	if strings.TrimSpace(inner) == "" {
		return []parsedArrayElem{}, nil
	}
	var elems []parsedArrayElem
	i := 0
	for i < len(inner) {
		for i < len(inner) && (inner[i] == ' ' || inner[i] == '\t') {
			i++
		}
		if i >= len(inner) {
			return nil, fmt.Errorf("deform: trailing comma in array %q", s)
		}
		if inner[i] == '{' {
			return nil, fmt.Errorf("deform: nested multidimensional array not supported by 1D Array[T]")
		}
		if inner[i] == '"' {
			i++
			var sb strings.Builder
			closed := false
			for i < len(inner) {
				if inner[i] == '\\' {
					i++
					if i >= len(inner) {
						return nil, fmt.Errorf("deform: unterminated escape in array %q", s)
					}
					sb.WriteByte(inner[i])
					i++
					continue
				}
				if inner[i] == '"' {
					closed = true
					i++
					break
				}
				sb.WriteByte(inner[i])
				i++
			}
			if !closed {
				return nil, fmt.Errorf("deform: unterminated quoted element in array %q", s)
			}
			elems = append(elems, parsedArrayElem{val: sb.String()})
			for i < len(inner) && (inner[i] == ' ' || inner[i] == '\t') {
				i++
			}
			if i < len(inner) {
				if inner[i] != ',' {
					return nil, fmt.Errorf("deform: expected ',' in array %q", s)
				}
				i++
				if i == len(inner) {
					return nil, fmt.Errorf("deform: trailing comma in array %q", s)
				}
			}
		} else {
			start := i
			for i < len(inner) && inner[i] != ',' {
				if inner[i] == '"' || inner[i] == '{' || inner[i] == '}' {
					return nil, fmt.Errorf("deform: unexpected character in array %q", s)
				}
				i++
			}
			raw := strings.TrimSpace(inner[start:i])
			if raw == "" {
				return nil, fmt.Errorf("deform: empty unquoted element in array %q", s)
			}
			if strings.EqualFold(raw, "NULL") {
				elems = append(elems, parsedArrayElem{isNull: true})
			} else {
				elems = append(elems, parsedArrayElem{val: raw})
			}
			if i < len(inner) {
				i++ // skip ','
				if i == len(inner) {
					return nil, fmt.Errorf("deform: trailing comma in array %q", s)
				}
			}
		}
	}
	return elems, nil
}

// PG OID constants used in binary array decoding.
const (
	oidBool        uint32 = 16
	oidBytea       uint32 = 17
	oidName        uint32 = 19
	oidInt8        uint32 = 20
	oidInt2        uint32 = 21
	oidInt4        uint32 = 23
	oidText        uint32 = 25
	oidOID         uint32 = 26
	oidJSON        uint32 = 114
	oidXML         uint32 = 142
	oidPoint       uint32 = 600
	oidLseg        uint32 = 601
	oidPath        uint32 = 602
	oidBox         uint32 = 603
	oidPolygon     uint32 = 604
	oidLine        uint32 = 628
	oidCIDR        uint32 = 650
	oidFloat4      uint32 = 700
	oidFloat8      uint32 = 701
	oidCircle      uint32 = 718
	oidMacaddr8    uint32 = 774
	oidMacaddr     uint32 = 829
	oidInet        uint32 = 869
	oidBPChar      uint32 = 1042
	oidVarchar     uint32 = 1043
	oidDate        uint32 = 1082
	oidTime        uint32 = 1083
	oidTimestamp   uint32 = 1114
	oidTimestamptz uint32 = 1184
	oidInterval    uint32 = 1186
	oidTimetz      uint32 = 1266
	oidBit         uint32 = 1560
	oidVarbit      uint32 = 1562
	oidNumeric     uint32 = 1700
	oidUUID        uint32 = 2950
	oidTSVector    uint32 = 3614
	oidTSQuery     uint32 = 3615
	oidJSONB       uint32 = 3802
	oidInt4Range   uint32 = 3904
	oidNumRange    uint32 = 3906
	oidTSRange     uint32 = 3908
	oidTSTZRange   uint32 = 3910
	oidDateRange   uint32 = 3912
	oidInt8Range   uint32 = 3926
)

func (a *Array[T]) scanBinary(src []byte) error {
	if len(src) < 12 {
		return fmt.Errorf("deform: binary array header too short (%d bytes)", len(src))
	}
	ndim := int(int32(binary.BigEndian.Uint32(src[0:4])))
	_ = int32(binary.BigEndian.Uint32(src[4:8])) // hasNull
	elemOID := binary.BigEndian.Uint32(src[8:12])
	if ndim < 0 {
		return fmt.Errorf("deform: invalid binary array dimensions %d", ndim)
	}
	if ndim > 1 {
		return fmt.Errorf("deform: nested multidimensional array (ndim=%d) not supported by 1D Array[T]", ndim)
	}
	if ndim == 0 {
		if len(src) != 12 {
			return fmt.Errorf("deform: trailing bytes in empty binary array")
		}
		*a = make(Array[T], 0)
		return nil
	}
	headerLen := 12 + ndim*8
	if len(src) < headerLen {
		return fmt.Errorf("deform: binary array dimensions truncated")
	}
	rem := len(src) - headerLen
	total := 1
	for i := 0; i < ndim; i++ {
		dim := int(int32(binary.BigEndian.Uint32(src[12+i*8 : 16+i*8])))
		if dim < 0 {
			return fmt.Errorf("deform: negative binary array dimension %d", dim)
		}
		if dim == 0 {
			total = 0
			continue
		}
		if total > math.MaxInt/dim {
			return fmt.Errorf("deform: binary array dimension overflow")
		}
		total *= dim
		if total > rem/4 {
			return fmt.Errorf("deform: binary array element count %d exceeds payload", total)
		}
	}
	if total > rem/4 {
		return fmt.Errorf("deform: binary array element count %d exceeds payload", total)
	}
	pos := headerLen
	out := make(Array[T], total)
	for i := 0; i < total; i++ {
		if pos+4 > len(src) {
			return fmt.Errorf("deform: binary array element %d length truncated", i)
		}
		elemLen := int(int32(binary.BigEndian.Uint32(src[pos : pos+4])))
		pos += 4
		if elemLen == -1 {
			if err := scanValueInto(&out[i], nil); err != nil {
				return fmt.Errorf("deform: binary array element %d: %w", i, err)
			}
			continue
		}
		if elemLen < 0 || pos+elemLen > len(src) {
			return fmt.Errorf("deform: binary array element %d length %d out of bounds", i, elemLen)
		}
		elemBytes := src[pos : pos+elemLen]
		pos += elemLen
		if err := decodeBinaryArrayElem(elemOID, elemBytes, &out[i]); err != nil {
			return fmt.Errorf("deform: binary array element %d: %w", i, err)
		}
	}
	if pos != len(src) {
		return fmt.Errorf("deform: trailing bytes in binary array")
	}
	*a = out
	return nil
}

func decodeBinaryArrayElem[T any](elemOID uint32, b []byte, dst *T) error {
	var val any
	switch elemOID {
	case oidBool:
		if len(b) != 1 {
			return fmt.Errorf("invalid binary bool length %d", len(b))
		}
		val = b[0] != 0
	case oidBytea:
		cp := make([]byte, len(b))
		copy(cp, b)
		val = cp
	case oidInt2:
		if len(b) != 2 {
			return fmt.Errorf("invalid binary int2 length %d", len(b))
		}
		val = int64(int16(binary.BigEndian.Uint16(b)))
	case oidInt4:
		if len(b) != 4 {
			return fmt.Errorf("invalid binary int4 length %d", len(b))
		}
		val = int64(int32(binary.BigEndian.Uint32(b)))
	case oidInt8:
		if len(b) != 8 {
			return fmt.Errorf("invalid binary int8 length %d", len(b))
		}
		val = int64(binary.BigEndian.Uint64(b))
	case oidOID:
		if len(b) != 4 {
			return fmt.Errorf("invalid binary oid length %d", len(b))
		}
		val = int64(binary.BigEndian.Uint32(b))
	case oidFloat4:
		if len(b) != 4 {
			return fmt.Errorf("invalid binary float4 length %d", len(b))
		}
		val = float64(math.Float32frombits(binary.BigEndian.Uint32(b)))
	case oidFloat8:
		if len(b) != 8 {
			return fmt.Errorf("invalid binary float8 length %d", len(b))
		}
		val = math.Float64frombits(binary.BigEndian.Uint64(b))
	case oidText, oidVarchar, oidBPChar, oidName, oidJSON, oidTSVector, oidTSQuery:
		val = string(b)
	case oidJSONB:
		if len(b) < 1 || b[0] != 1 {
			return fmt.Errorf("invalid binary jsonb element")
		}
		val = string(b[1:])
	case oidTimestamp, oidTimestamptz:
		if len(b) != 8 {
			return fmt.Errorf("invalid binary timestamp length %d", len(b))
		}
		usec := int64(binary.BigEndian.Uint64(b))
		if usec == math.MaxInt64 || usec == math.MinInt64 {
			return fmt.Errorf("deform: binary timestamp infinity/-infinity is not supported by time.Time")
		}
		val = sqltext.PGMicrosToTime(usec)
	case oidDate, oidInterval, oidNumeric, oidUUID, oidInet, oidCIDR, oidMacaddr, oidMacaddr8,
		oidXML, oidTime, oidTimetz, oidBit, oidVarbit, oidPoint, oidLine, oidLseg, oidBox,
		oidPath, oidPolygon, oidCircle, oidInt4Range, oidNumRange, oidTSRange, oidTSTZRange, oidDateRange, oidInt8Range:
		cp := make([]byte, len(b))
		copy(cp, b)
		val = cp
	default:
		cp := make([]byte, len(b))
		copy(cp, b)
		val = cp
	}
	return scanValueInto(dst, val)
}

func scanValueInto[T any](dst *T, val any) error {
	if val == nil {
		if sc, ok := any(dst).(sql.Scanner); ok {
			return sc.Scan(nil)
		}
		rv := reflect.ValueOf(dst).Elem()
		if rv.Kind() == reflect.Pointer {
			rv.SetZero()
			return nil
		}
		return fmt.Errorf("deform: cannot scan NULL array element into non-pointer %T", *dst)
	}
	// If T is a pointer type (e.g. *string, *int64), allocate when non-nil.
	rv := reflect.ValueOf(dst).Elem()
	if rv.Kind() == reflect.Pointer {
		elemPtr := reflect.New(rv.Type().Elem())
		if err := scanReflectInto(elemPtr.Interface(), val); err != nil {
			return err
		}
		rv.Set(elemPtr)
		return nil
	}
	return scanReflectInto(dst, val)
}

func scanReflectInto(dstPtr any, val any) error {
	if sc, ok := dstPtr.(sql.Scanner); ok {
		return sc.Scan(val)
	}
	switch d := dstPtr.(type) {
	case *string:
		switch v := val.(type) {
		case string:
			*d = v
		case []byte:
			*d = string(v)
		case int64:
			*d = strconv.FormatInt(v, 10)
		case float64:
			*d = strconv.FormatFloat(v, 'g', -1, 64)
		case bool:
			*d = strconv.FormatBool(v)
		default:
			*d = fmt.Sprint(v)
		}
		return nil
	case *[]byte:
		switch v := val.(type) {
		case []byte:
			cp := make([]byte, len(v))
			copy(cp, v)
			*d = cp
		case string:
			*d = []byte(v)
		default:
			return fmt.Errorf("cannot convert %T to []byte", val)
		}
		return nil
	case *bool:
		switch v := val.(type) {
		case bool:
			*d = v
		case string:
			b, err := sqltext.ParsePGBool(v)
			if err != nil {
				return err
			}
			*d = b
		default:
			return fmt.Errorf("cannot convert %T to bool", val)
		}
		return nil
	case *int:
		n, err := toInt64(val)
		if err != nil {
			return err
		}
		if n < math.MinInt || n > math.MaxInt {
			return fmt.Errorf("deform: value %d overflows int", n)
		}
		*d = int(n)
		return nil
	case *int16:
		n, err := toInt64(val)
		if err != nil {
			return err
		}
		if n < math.MinInt16 || n > math.MaxInt16 {
			return fmt.Errorf("deform: value %d overflows int16", n)
		}
		*d = int16(n)
		return nil
	case *int32:
		n, err := toInt64(val)
		if err != nil {
			return err
		}
		if n < math.MinInt32 || n > math.MaxInt32 {
			return fmt.Errorf("deform: value %d overflows int32", n)
		}
		*d = int32(n)
		return nil
	case *int64:
		n, err := toInt64(val)
		if err != nil {
			return err
		}
		*d = n
		return nil
	case *uint32:
		n, err := toInt64(val)
		if err != nil {
			return err
		}
		if n < 0 || n > math.MaxUint32 {
			return fmt.Errorf("deform: value %d overflows uint32", n)
		}
		*d = uint32(n)
		return nil
	case *uint64:
		switch v := val.(type) {
		case uint64:
			*d = v
			return nil
		case string:
			u, err := strconv.ParseUint(strings.TrimSpace(v), 10, 64)
			if err != nil {
				return err
			}
			*d = u
			return nil
		default:
			n, err := toInt64(val)
			if err != nil {
				return err
			}
			if n < 0 {
				return fmt.Errorf("deform: negative value %d overflows uint64", n)
			}
			*d = uint64(n)
			return nil
		}
	case *float32:
		f, err := toFloat64(val)
		if err != nil {
			return err
		}
		*d = float32(f)
		return nil
	case *float64:
		f, err := toFloat64(val)
		if err != nil {
			return err
		}
		*d = f
		return nil
	case *time.Time:
		switch v := val.(type) {
		case time.Time:
			*d = v
		case string:
			t, err := sqltext.ParsePGTimeValue(v)
			if err != nil {
				return err
			}
			*d = t
		default:
			return fmt.Errorf("cannot convert %T to time.Time", val)
		}
		return nil
	}
	rv := reflect.ValueOf(dstPtr).Elem()
	vv := reflect.ValueOf(val)
	if vv.Type().AssignableTo(rv.Type()) {
		rv.Set(vv)
		return nil
	}
	if rv.Kind() == reflect.String {
		if s, ok := val.(string); ok {
			rv.SetString(s)
			return nil
		}
	}
	return fmt.Errorf("unsupported array element type %T", dstPtr)
}

func toInt64(val any) (int64, error) {
	switch v := val.(type) {
	case int64:
		return v, nil
	case int32:
		return int64(v), nil
	case int16:
		return int64(v), nil
	case int:
		return int64(v), nil
	case string:
		return strconv.ParseInt(v, 10, 64)
	default:
		return 0, fmt.Errorf("cannot convert %T to int64", val)
	}
}

func toFloat64(val any) (float64, error) {
	switch v := val.(type) {
	case float64:
		return v, nil
	case float32:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case string:
		return strconv.ParseFloat(v, 64)
	default:
		return 0, fmt.Errorf("cannot convert %T to float64", val)
	}
}
