package pg

import (
	"database/sql"
	"encoding/binary"
	"math"
	"strings"
	"testing"
)

// Regression for integer overflow in Array[T].scanBinary when multiplying ndim > 1
// dimensions (total *= dim), causing makeslice panic.
func TestRegression_ArrayBinaryNdimOverflow(t *testing.T) {
	b := make([]byte, 12+3*8)
	binary.BigEndian.PutUint32(b[0:4], 3) // ndim = 3
	binary.BigEndian.PutUint32(b[4:8], 0) // hasNull = 0
	binary.BigEndian.PutUint32(b[8:12], oidInt4)
	// 1<<30 * 1<<30 * 8 overflows int64 to math.MinInt64.
	binary.BigEndian.PutUint32(b[12:16], 1<<30)
	binary.BigEndian.PutUint32(b[16:20], 1)
	binary.BigEndian.PutUint32(b[20:24], 1<<30)
	binary.BigEndian.PutUint32(b[24:28], 1)
	binary.BigEndian.PutUint32(b[28:32], 8)
	binary.BigEndian.PutUint32(b[32:36], 1)

	var a Array[int32]
	if err := a.Scan(b); err == nil {
		t.Fatalf("expected error on dimension overflow, got nil (len=%d)", len(a))
	}
}

// Regression for Array[*T].Value() emitting pointer hex addresses instead of
// dereferencing non-nil pointers to primitive/non-Valuer element types.
func TestRegression_ArrayPointerElemValue(t *testing.T) {
	s := "hello"
	vPtr, err := Array[*string]{&s, nil}.Value()
	if err != nil {
		t.Fatalf("Array[*string].Value() err: %v", err)
	}
	vNull, err := Array[sql.Null[string]]{{V: "hello", Valid: true}, {Valid: false}}.Value()
	if err != nil {
		t.Fatalf("Array[sql.Null[string]].Value() err: %v", err)
	}
	if vPtr != vNull {
		t.Fatalf("Array[*string].Value() = %q, want %q", vPtr, vNull)
	}
}

// Regression for Range[T].Scan and Numeric.Scan misclassifying []byte text
// with leading tab/newline whitespace as binary wire payloads.
func TestRegression_RangeAndNumericLeadingTabTextScan(t *testing.T) {
	var r Range[int32]
	if err := r.Scan([]byte("\t[1,10)")); err != nil {
		t.Fatalf("Range.Scan failed on text with leading tab: %v", err)
	}
	if r.Lower != 1 || r.Upper != 10 || !r.LowerInc || r.UpperInc {
		t.Fatalf("unexpected Range: %+v", r)
	}

	var n Numeric
	if err := n.Scan([]byte("\t123.45")); err != nil {
		t.Fatalf("Numeric.Scan failed on text with leading tab: %v", err)
	}
	if !n.Valid || n.Raw != "123.45" {
		t.Fatalf("unexpected Numeric: %+v", n)
	}
}

// Regression for Interval formatting math.MinInt64 microseconds (negation overflow)
// and ParseInterval accepting empty/unitless inputs ("@", "@ ago", "PT").
func TestRegression_IntervalMinInt64AndDegenerateParse(t *testing.T) {
	iv := NewInterval(0, 0, math.MinInt64)
	s := iv.String()
	if strings.Contains(s, "--") || strings.Contains(s, "-00") {
		t.Fatalf("Interval(MinInt64).String() produced malformed string %q", s)
	}

	for _, bad := range []string{"@", "@ ago", "PT"} {
		if parsed, err := ParseInterval(bad); err == nil {
			t.Fatalf("ParseInterval(%q) succeeded with %+v, expected error", bad, parsed)
		}
	}
}
