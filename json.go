package deform

import (
	"database/sql/driver"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
)

// JSON is a typed JSON value. Invalid values encode as SQL NULL or JSON null.
type JSON[T any] struct {
	V     T
	Valid bool
}

// NewJSON returns a valid JSON value, including when v is the zero value of T.
func NewJSON[T any](v T) JSON[T] {
	return JSON[T]{V: v, Valid: true}
}

// Value implements driver.Valuer.
func (j JSON[T]) Value() (driver.Value, error) {
	if !j.Valid {
		return nil, nil
	}
	return json.Marshal(j.V)
}

// Scan implements sql.Scanner without retaining driver-owned buffers.
func (j *JSON[T]) Scan(src any) error {
	switch src := src.(type) {
	case nil:
		*j = JSON[T]{}
		return nil
	case []byte:
		return j.UnmarshalJSON(src)
	case string:
		return j.UnmarshalJSON([]byte(src))
	default:
		return fmt.Errorf("deform: cannot scan %T into JSON", src)
	}
}

// MarshalJSONTo implements json.MarshalerTo.
func (j JSON[T]) MarshalJSONTo(enc *jsontext.Encoder) error {
	if !j.Valid {
		return enc.WriteToken(jsontext.Null)
	}
	return json.MarshalEncode(enc, j.V)
}

// UnmarshalJSONFrom implements json.UnmarshalerFrom. JSON null resets the value.
func (j *JSON[T]) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	if dec.PeekKind() == 'n' {
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		*j = JSON[T]{}
		return nil
	}
	var v T
	if err := json.UnmarshalDecode(dec, &v); err != nil {
		return err
	}
	*j = NewJSON(v)
	return nil
}

// MarshalJSON implements encoding/json.Marshaler using JSON v2 semantics.
func (j JSON[T]) MarshalJSON() ([]byte, error) {
	if !j.Valid {
		return []byte("null"), nil
	}
	return json.Marshal(j.V)
}

// UnmarshalJSON implements encoding/json.Unmarshaler using JSON v2 semantics.
func (j *JSON[T]) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, j)
}
