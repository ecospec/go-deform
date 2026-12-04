package deform_test

import (
	"bytes"
	"database/sql"
	"database/sql/driver"
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/ecospec/go-deform"
)

type profilePayload struct {
	Age  int    `json:"age"`
	City string `json:"city"`
}

var (
	_ sql.Scanner          = (*deform.JSON[profilePayload])(nil)
	_ driver.Valuer        = deform.JSON[profilePayload]{}
	_ json.MarshalerTo     = deform.JSON[profilePayload]{}
	_ json.UnmarshalerFrom = (*deform.JSON[profilePayload])(nil)
	_ jsonv1.Marshaler     = deform.JSON[profilePayload]{}
	_ jsonv1.Unmarshaler   = (*deform.JSON[profilePayload])(nil)
)

func TestErrors_IsSqlErrNoRows(t *testing.T) {
	if !errors.Is(deform.ErrNoRows, sql.ErrNoRows) {
		t.Fatal("expected ErrNoRows to wrap sql.ErrNoRows")
	}
	if !errors.Is(errors.Unwrap(deform.ErrNoRows), sql.ErrNoRows) {
		t.Fatal("expected ErrNoRows to have sql.ErrNoRows in its unwrap chain")
	}
}

func TestErrors_Sentinels(t *testing.T) {
	sentinels := []error{
		deform.ErrNoRows,
		deform.ErrNoExecutor,
		deform.ErrEmptyValues,
		deform.ErrEmptyUpdateSet,
		deform.ErrUnsafeMissingWhere,
		deform.ErrForeignColumn,
		deform.ErrUnsupportedByDialect,
		deform.ErrInconsistentRowRead,
		deform.ErrRawArgMismatch,
	}
	for i, sentinel := range sentinels {
		if sentinel == nil || !errors.Is(fmt.Errorf("query: %w", sentinel), sentinel) {
			t.Fatalf("sentinel %d is nil or cannot be matched through wrapping", i)
		}
		for _, other := range sentinels[:i] {
			if errors.Is(sentinel, other) || errors.Is(other, sentinel) {
				t.Fatalf("sentinels %v and %v must be distinct", sentinel, other)
			}
		}
	}
}

func TestJSON_ValueAndJSONv2RoundTrip(t *testing.T) {
	j := deform.NewJSON(profilePayload{Age: 28, City: "SH"})
	val, err := j.Value()
	if err != nil {
		t.Fatalf("Value() unexpected err: %v", err)
	}
	data, ok := val.([]byte)
	if !ok || string(data) != `{"age":28,"city":"SH"}` {
		t.Fatalf("expected JSON []byte driver.Value, got %T(%v)", val, val)
	}
	raw, err := json.Marshal(j)
	if err != nil || string(raw) != `{"age":28,"city":"SH"}` {
		t.Fatalf("got %s, err %v", raw, err)
	}
	var decoded deform.JSON[profilePayload]
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded != j {
		t.Fatalf("JSON v2 round trip: got %+v, err %v", decoded, err)
	}

	var nullJSON deform.JSON[profilePayload]
	nv, err := nullJSON.Value()
	if err != nil || nv != nil {
		t.Fatalf("expected nil driver.Value for invalid JSON[T], got %v, %v", nv, err)
	}
	nullBytes, err := json.Marshal(nullJSON)
	if err != nil || string(nullBytes) != "null" {
		t.Fatalf("expected null JSON text, got %s, err %v", nullBytes, err)
	}
	if err := json.Unmarshal(nullBytes, &decoded); err != nil || decoded != nullJSON {
		t.Fatalf("JSON v2 null did not reset value: %+v, err %v", decoded, err)
	}
}

func TestJSON_ScanDriverVariants(t *testing.T) {
	buf := []byte(`{"age":19,"city":"BJ"}`)
	var j deform.JSON[profilePayload]
	if err := j.Scan(buf); err != nil {
		t.Fatalf("Scan([]byte): %v", err)
	}
	clear(buf) // Drivers may reuse the entire backing buffer after Scan returns.
	if !j.Valid || j.V != (profilePayload{Age: 19, City: "BJ"}) {
		t.Fatalf("unexpected scanned value: %+v", j)
	}
	if err := j.Scan(nil); err != nil {
		t.Fatalf("Scan(nil): %v", err)
	}
	if j.Valid || j.V != (profilePayload{}) {
		t.Fatalf("expected reset on nil scan, got %+v", j)
	}
	if err := j.Scan(`{"age":30,"city":"SZ"}`); err != nil || !j.Valid || j.V != (profilePayload{Age: 30, City: "SZ"}) {
		t.Fatalf("Scan(string) failed: %+v, %v", j, err)
	}
}

func TestJSON_ScanNull(t *testing.T) {
	for _, src := range []any{[]byte("null"), " \n null \t"} {
		j := deform.NewJSON(profilePayload{Age: 28, City: "SH"})
		if err := j.Scan(src); err != nil || j.Valid || j.V != (profilePayload{}) {
			t.Fatalf("Scan(%T(%v)) did not reset value: %+v, err %v", src, src, j, err)
		}
	}
}

func TestJSON_ScanErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  any
	}{
		{"invalid_bytes", []byte(`{"age":`)},
		{"invalid_string", `{"city":`},
		{"type_mismatch", `{"age":"old"}`},
		{"empty_bytes", []byte{}},
		{"nil_bytes", []byte(nil)},
		{"empty_string", ""},
		{"trailing_value", `{"age":1} null`},
		{"unsupported_int", int64(42)},
		{"unsupported_bool", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var j deform.JSON[profilePayload]
			if err := j.Scan(tc.src); err == nil {
				t.Fatalf("Scan(%T(%v)) should fail", tc.src, tc.src)
			}
		})
	}
}

func TestJSON_ScanReplacesPreviousValue(t *testing.T) {
	j := deform.NewJSON(profilePayload{Age: 28, City: "SH"})
	if err := j.Scan(`{"age":19}`); err != nil || !j.Valid || j.V != (profilePayload{Age: 19}) {
		t.Fatalf("Scan retained fields from previous row: %+v, err %v", j, err)
	}
	m := deform.NewJSON(map[string]int{"old": 1})
	if err := m.Scan(`{"new":2}`); err != nil || !m.Valid || len(m.V) != 1 || m.V["new"] != 2 {
		t.Fatalf("Scan retained map entries from previous row: %+v, err %v", m, err)
	}
}

func TestJSON_MarshalJSONMethods(t *testing.T) {
	for _, tc := range []struct {
		name string
		j    deform.JSON[profilePayload]
		want string
	}{
		{"object", deform.NewJSON(profilePayload{Age: 28, City: "SH"}), `{"age":28,"city":"SH"}`},
		{"valid_zero", deform.NewJSON(profilePayload{}), `{"age":0,"city":""}`},
		{"null", deform.JSON[profilePayload]{V: profilePayload{Age: 28, City: "SH"}}, "null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := tc.j.MarshalJSON()
			if err != nil || string(raw) != tc.want {
				t.Fatalf("MarshalJSON() = %s, %v; want %s", raw, err, tc.want)
			}
			var buf bytes.Buffer
			if err := tc.j.MarshalJSONTo(jsontext.NewEncoder(&buf)); err != nil || strings.TrimSpace(buf.String()) != tc.want {
				t.Fatalf("MarshalJSONTo() = %q, %v; want %s", buf.String(), err, tc.want)
			}
			if !tc.j.Valid {
				if val, err := tc.j.Value(); err != nil || val != nil {
					t.Fatalf("invalid value must ignore V: got %v, err %v", val, err)
				}
			}
		})
	}
}

func TestJSON_UnmarshalJSONFrom(t *testing.T) {
	dec := jsontext.NewDecoder(strings.NewReader(`{"age":19,"city":"BJ"} null {"age":30}`))
	j := deform.NewJSON(profilePayload{Age: 28, City: "SH"})
	for _, want := range []deform.JSON[profilePayload]{
		{V: profilePayload{Age: 19, City: "BJ"}, Valid: true},
		{},
		{V: profilePayload{Age: 30}, Valid: true},
	} {
		if err := j.UnmarshalJSONFrom(dec); err != nil || j != want {
			t.Fatalf("UnmarshalJSONFrom() = %+v, err %v; want %+v", j, err, want)
		}
	}
}

func TestJSON_UnmarshalJSON(t *testing.T) {
	j := deform.NewJSON(profilePayload{Age: 28, City: "SH"})
	if err := j.UnmarshalJSON([]byte(`{"age":19,"city":"BJ"}`)); err != nil || !j.Valid || j.V != (profilePayload{Age: 19, City: "BJ"}) {
		t.Fatalf("UnmarshalJSON(object) = %+v, err %v", j, err)
	}
	if err := j.UnmarshalJSON([]byte(" \n null \t")); err != nil || j.Valid || j.V != (profilePayload{}) {
		t.Fatalf("UnmarshalJSON(null) did not reset value: %+v, err %v", j, err)
	}
}

func TestJSON_UnmarshalErrors(t *testing.T) {
	for _, input := range []string{`{"age":`, "nul", `{"age":"old"}`, ""} {
		var j deform.JSON[profilePayload]
		if err := j.UnmarshalJSON([]byte(input)); err == nil {
			t.Errorf("UnmarshalJSON(%q) should fail", input)
		}
		if err := j.UnmarshalJSONFrom(jsontext.NewDecoder(strings.NewReader(input))); err == nil {
			t.Errorf("UnmarshalJSONFrom(%q) should fail", input)
		}
	}
	var j deform.JSON[profilePayload]
	if err := j.UnmarshalJSON([]byte(`{"age":1} null`)); err == nil {
		t.Fatal("UnmarshalJSON must reject trailing JSON values")
	}
}

func TestJSON_JSONv1RoundTrip(t *testing.T) {
	j := deform.NewJSON(profilePayload{Age: 28, City: "SH"})
	raw, err := jsonv1.Marshal(j)
	if err != nil || string(raw) != `{"age":28,"city":"SH"}` {
		t.Fatalf("JSON v1 Marshal() = %s, err %v", raw, err)
	}
	var decoded deform.JSON[profilePayload]
	if err := jsonv1.Unmarshal(raw, &decoded); err != nil || decoded != j {
		t.Fatalf("JSON v1 round trip: got %+v, err %v", decoded, err)
	}
	if err := jsonv1.Unmarshal([]byte("null"), &decoded); err != nil || decoded.Valid || decoded.V != (profilePayload{}) {
		t.Fatalf("JSON v1 null did not reset value: %+v, err %v", decoded, err)
	}
}

func TestJSON_JSONv2Options(t *testing.T) {
	j := deform.NewJSON(profilePayload{Age: 28, City: "SH"})
	raw, err := json.Marshal(j, json.StringifyNumbers(true))
	if err != nil || string(raw) != `{"age":"28","city":"SH"}` {
		t.Fatalf("Marshal did not propagate options: %s, err %v", raw, err)
	}
	var decoded deform.JSON[profilePayload]
	if err := json.Unmarshal(raw, &decoded, json.StringifyNumbers(true)); err != nil || decoded != j {
		t.Fatalf("Unmarshal did not propagate options: %+v, err %v", decoded, err)
	}
}

func TestJSON_MarshalErrors(t *testing.T) {
	j := deform.NewJSON(make(chan int))
	if _, err := j.Value(); err == nil {
		t.Error("Value() must return the payload marshal error")
	}
	if _, err := j.MarshalJSON(); err == nil {
		t.Error("MarshalJSON() must return the payload marshal error")
	}
	var buf bytes.Buffer
	if err := j.MarshalJSONTo(jsontext.NewEncoder(&buf)); err == nil {
		t.Error("MarshalJSONTo() must return the payload marshal error")
	}
}
