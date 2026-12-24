package sqltext

import (
	"database/sql"
	"encoding/hex"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
)

const pgEpochUnixSec int64 = 946684800

// QuotePGTextElement quotes a PostgreSQL array/range text element when required.
func QuotePGTextElement(s string) string {
	if s == "" || strings.EqualFold(s, "NULL") || strings.ContainsAny(s, "\"\\{}, \t\n\r") {
		var sb strings.Builder
		sb.Grow(len(s) + 4)
		sb.WriteByte('"')
		for i := 0; i < len(s); i++ {
			if s[i] == '\\' || s[i] == '"' {
				sb.WriteByte('\\')
			}
			sb.WriteByte(s[i])
		}
		sb.WriteByte('"')
		return sb.String()
	}
	return s
}

// PGMicrosToTime converts microseconds since the PostgreSQL epoch (2000-01-01 UTC) to time.Time.
func PGMicrosToTime(usec int64) time.Time {
	sec := usec / 1_000_000
	remUsec := usec % 1_000_000
	if remUsec < 0 {
		sec--
		remUsec += 1_000_000
	}
	return time.Unix(pgEpochUnixSec+sec, remUsec*1000).UTC()
}

// ParsePGBool parses PostgreSQL boolean text representations.
func ParsePGBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "t", "true", "y", "yes", "on", "1":
		return true, nil
	case "f", "false", "n", "no", "off", "0":
		return false, nil
	default:
		return false, fmt.Errorf("invalid boolean %q", s)
	}
}

// ParsePGTimeValue parses PostgreSQL text timestamp and date formats.
func ParsePGTimeValue(s string) (time.Time, error) {
	for _, layout := range []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999-07",
		"2006-01-02 15:04:05.999999999+00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid timestamp %q", s)
}

// ScanPGTextValue decodes a PostgreSQL text element into dst, allocating pointer destinations.
func ScanPGTextValue[T any](dst *T, s string) error {
	rv := reflect.ValueOf(dst).Elem()
	if rv.Kind() == reflect.Pointer {
		elemPtr := reflect.New(rv.Type().Elem())
		if err := ScanPGTextReflect(elemPtr.Interface(), s); err != nil {
			return err
		}
		rv.Set(elemPtr)
		return nil
	}
	return ScanPGTextReflect(dst, s)
}

// ScanPGTextReflect decodes a PostgreSQL text element into a non-nil pointer.
func ScanPGTextReflect(dstPtr any, s string) error {
	if sc, ok := dstPtr.(sql.Scanner); ok {
		return sc.Scan(s)
	}
	switch d := dstPtr.(type) {
	case *string:
		*d = s
		return nil
	case *[]byte:
		if strings.HasPrefix(s, `\x`) || strings.HasPrefix(s, `\X`) {
			b, err := hex.DecodeString(s[2:])
			if err != nil {
				return err
			}
			*d = b
			return nil
		}
		*d = []byte(s)
		return nil
	case *bool:
		b, err := ParsePGBool(s)
		if err != nil {
			return err
		}
		*d = b
		return nil
	case *int:
		v, err := strconv.ParseInt(s, 10, 0)
		if err != nil {
			return err
		}
		*d = int(v)
		return nil
	case *int16:
		v, err := strconv.ParseInt(s, 10, 16)
		if err != nil {
			return err
		}
		*d = int16(v)
		return nil
	case *int32:
		v, err := strconv.ParseInt(s, 10, 32)
		if err != nil {
			return err
		}
		*d = int32(v)
		return nil
	case *int64:
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return err
		}
		*d = v
		return nil
	case *uint32:
		v, err := strconv.ParseUint(s, 10, 32)
		if err != nil {
			return err
		}
		*d = uint32(v)
		return nil
	case *uint64:
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return err
		}
		*d = v
		return nil
	case *float32:
		v, err := strconv.ParseFloat(s, 32)
		if err != nil {
			return err
		}
		*d = float32(v)
		return nil
	case *float64:
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return err
		}
		*d = v
		return nil
	case *time.Time:
		t, err := ParsePGTimeValue(s)
		if err != nil {
			return err
		}
		*d = t
		return nil
	}
	rv := reflect.ValueOf(dstPtr).Elem()
	if rv.Kind() == reflect.String {
		rv.SetString(s)
		return nil
	}
	return fmt.Errorf("unsupported array text element type %T", dstPtr)
}

// TrimASCIISpace trims ASCII whitespace bytes from both ends of b.
func TrimASCIISpace(b []byte) []byte {
	start := 0
	for start < len(b) && (b[start] == ' ' || b[start] == '\t' || b[start] == '\n' || b[start] == '\r') {
		start++
	}
	end := len(b)
	for end > start && (b[end-1] == ' ' || b[end-1] == '\t' || b[end-1] == '\n' || b[end-1] == '\r') {
		end--
	}
	return b[start:end]
}
