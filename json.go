package deform

import (
	"database/sql/driver"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"reflect"
	"strings"

	"github.com/ecospec/go-deform/internal/ir"
)

// JSONExpr is a JSON document that is never NULL; Row.Get decodes it into T.
type JSONExpr[T any] struct{ n *ir.Node }

// IRNode_wrapGoValueInVal is the bridge to the internal node.
func (e JSONExpr[T]) IRNode_wrapGoValueInVal() ir.OpaqueNode { return ir.Seal(e.n) }
func (JSONExpr[T]) exprOf(T)                                 {}
func (JSONExpr[T]) notNull_useCoalesceOrNotNull(T)           {}
func (e JSONExpr[T]) readAs(r *Row) T                        { return readValue[T](r, e.n) }
func (e JSONExpr[T]) IRConflictTarget() ir.OpaqueClause      { return ir.SealClause(exprTarget(e.n)) }

// IRWrap gives satellite packages a result with the nullability of this operand.
func (JSONExpr[T]) IRWrap(n ir.OpaqueNode) JSONExpr[T] { return JSONExpr[T]{ir.Open(n)} }

// Null writes the expression unchanged and reads it as *T.
func (e JSONExpr[T]) Null() NullScalarExpr[T] { return NullScalarExpr[T]{e.n} }

// Asc writes e ASC.
func (e JSONExpr[T]) Asc() OrderExpr { return order(ir.OpAsc, e.n) }

// Desc writes e DESC.
func (e JSONExpr[T]) Desc() OrderExpr { return order(ir.OpDesc, e.n) }

// IsNull writes e IS NULL.
func (e JSONExpr[T]) IsNull[_ lazy[T]]() BoolExpr { return nullTest(ir.OpIsNull, e.n) }

// IsNotNull writes e IS NOT NULL.
func (e JSONExpr[T]) IsNotNull[_ lazy[T]]() BoolExpr { return nullTest(ir.OpIsNotNull, e.n) }

// As writes e AS name and gives a column of that name.
func (e JSONExpr[T]) As[_ lazy[T]](name string) JSONCol[T] {
	return JSONCol[T]{JSONExpr[T]{named(ir.OpAlias, name, e.n)}}
}

// Path writes the value at a path, one key per argument: #>> on PostgreSQL, JSON_VALUE on MySQL, ->> on SQLite.
// One argument that starts with $, as in "$.a.b", keeps the SQL it always had: a CASE around JSON_EXTRACT on MySQL,
// CAST(json_extract(...)) on SQLite. Such a call still compiles, so its result must not change. Only a decimal does
// not keep it: that SQL compared text, 10.5 below 9.50, so a decimal has one SQL for both spellings. The SQL type is
// the one that a CAST of a parameter gets from the record of ResultType: numeric, DECIMAL(65,30), NUMERIC for a
// decimal. SQLite compares and reads such a decimal as a double, which holds about 15 digits; of text that is not a
// number it takes the digits at the start, or 0. Path[string](p) has the text as it is stored: compare it with
// Eq(string(v)) or Like, read it with ReadAs[D](). A key that comes from input goes to PathOf as Key(k), because here
// a key that starts with $ would be read as a path.
func (e JSONExpr[T]) Path[ResultType any](keys ...string) JSONPath[ResultType] {
	return pathValue[ResultType](e.n, pathKeys(keys))
}

// PathOf writes the value at a path given segment by segment.
func (e JSONExpr[T]) PathOf[ResultType any](segs ...PathSeg) JSONPath[ResultType] {
	return pathValue[ResultType](e.n, segs)
}

// JSONSet writes the document with the value at p replaced by v. On PostgreSQL pg.JSONBSet writes the same
// function with a path and a value that are expressions.
func (e JSONExpr[T]) JSONSet[V any](p JSONPath[V], v V) JSONExpr[T] {
	return JSONExpr[T]{jsonSet(e.n, p.n, ir.Param(v))}
}

// JSONSetExpr writes the document with the value at p replaced by an expression. A NULL would turn the whole
// document into NULL on PostgreSQL, so x is never NULL. What is stored has the type that V says: PostgreSQL writes
// to_jsonb(x); on MySQL and SQLite, where a boolean is a number and SQLite keeps a document as text, only a number or
// a text is written as it is, a boolean becomes true or false, and anything else goes through CAST(x AS JSON) or json(x).
func (e JSONExpr[T]) JSONSetExpr[V any](p JSONPath[V], x NonNullExpr[V]) JSONExpr[T] {
	return JSONExpr[T]{jsonSet(e.n, p.n, ir.NodeOf(x))}
}

// JSONRemove writes the document without the values at ps.
func (e JSONExpr[T]) JSONRemove(ps ...AnyJSONPath) JSONExpr[T] {
	return JSONExpr[T]{jsonRemove(e.n, ps)}
}

// NullJSONExpr is a JSON document that can be NULL; Row.Get decodes it into *T.
type NullJSONExpr[T any] struct{ n *ir.Node }

// IRNode_wrapGoValueInVal is the bridge to the internal node.
func (e NullJSONExpr[T]) IRNode_wrapGoValueInVal() ir.OpaqueNode { return ir.Seal(e.n) }
func (NullJSONExpr[T]) exprOf(T)                                 {}
func (e NullJSONExpr[T]) readAs(r *Row) *T                       { return readPtr[T](r, e.n) }
func (e NullJSONExpr[T]) IRConflictTarget() ir.OpaqueClause      { return ir.SealClause(exprTarget(e.n)) }

// IRWrap gives satellite packages a result with the nullability of this operand.
func (NullJSONExpr[T]) IRWrap(n ir.OpaqueNode) NullJSONExpr[T] { return NullJSONExpr[T]{ir.Open(n)} }

// Null writes the expression unchanged and reads it as *T.
func (e NullJSONExpr[T]) Null() NullScalarExpr[T] { return NullScalarExpr[T]{e.n} }

// Asc writes e ASC.
func (e NullJSONExpr[T]) Asc() OrderExpr { return order(ir.OpAsc, e.n) }

// Desc writes e DESC.
func (e NullJSONExpr[T]) Desc() OrderExpr { return order(ir.OpDesc, e.n) }

// IsNull writes e IS NULL.
func (e NullJSONExpr[T]) IsNull[_ lazy[T]]() BoolExpr { return nullTest(ir.OpIsNull, e.n) }

// IsNotNull writes e IS NOT NULL.
func (e NullJSONExpr[T]) IsNotNull[_ lazy[T]]() BoolExpr { return nullTest(ir.OpIsNotNull, e.n) }

// As writes e AS name and gives a column of that name.
func (e NullJSONExpr[T]) As[_ lazy[T]](name string) NullJSONCol[T] {
	return NullJSONCol[T]{NullJSONExpr[T]{named(ir.OpAlias, name, e.n)}}
}

// Path writes the value at a path, one key per argument: #>> on PostgreSQL, JSON_VALUE on MySQL, ->> on SQLite.
// One argument that starts with $, as in "$.a.b", keeps the SQL it always had: a CASE around JSON_EXTRACT on MySQL,
// CAST(json_extract(...)) on SQLite. Such a call still compiles, so its result must not change. Only a decimal does
// not keep it: that SQL compared text, 10.5 below 9.50, so a decimal has one SQL for both spellings. The SQL type is
// the one that a CAST of a parameter gets from the record of ResultType: numeric, DECIMAL(65,30), NUMERIC for a
// decimal. SQLite compares and reads such a decimal as a double, which holds about 15 digits; of text that is not a
// number it takes the digits at the start, or 0. Path[string](p) has the text as it is stored: compare it with
// Eq(string(v)) or Like, read it with ReadAs[D](). A key that comes from input goes to PathOf as Key(k), because here
// a key that starts with $ would be read as a path.
func (e NullJSONExpr[T]) Path[ResultType any](keys ...string) JSONPath[ResultType] {
	return pathValue[ResultType](e.n, pathKeys(keys))
}

// PathOf writes the value at a path given segment by segment.
func (e NullJSONExpr[T]) PathOf[ResultType any](segs ...PathSeg) JSONPath[ResultType] {
	return pathValue[ResultType](e.n, segs)
}

// JSONSet writes the document with the value at p replaced by v. On PostgreSQL pg.JSONBSet writes the same
// function with a path and a value that are expressions.
func (e NullJSONExpr[T]) JSONSet[V any](p JSONPath[V], v V) NullJSONExpr[T] {
	return NullJSONExpr[T]{jsonSet(e.n, p.n, ir.Param(v))}
}

// JSONSetExpr writes the document with the value at p replaced by an expression. A NULL would turn the whole
// document into NULL on PostgreSQL, so x is never NULL. What is stored has the type that V says: PostgreSQL writes
// to_jsonb(x); on MySQL and SQLite, where a boolean is a number and SQLite keeps a document as text, only a number or
// a text is written as it is, a boolean becomes true or false, and anything else goes through CAST(x AS JSON) or json(x).
func (e NullJSONExpr[T]) JSONSetExpr[V any](p JSONPath[V], x NonNullExpr[V]) NullJSONExpr[T] {
	return NullJSONExpr[T]{jsonSet(e.n, p.n, ir.NodeOf(x))}
}

// JSONRemove writes the document without the values at ps.
func (e NullJSONExpr[T]) JSONRemove(ps ...AnyJSONPath) NullJSONExpr[T] {
	return NullJSONExpr[T]{jsonRemove(e.n, ps)}
}

var jsonColType = &ir.TypeRecord{
	Go:    reflect.TypeFor[RawJSON](),
	Names: [3]string{"jsonb", "json", "TEXT"},
	Kind:  ir.KindJSON,
}

// JSONCol is a NOT NULL column that stores a T as JSON.
type JSONCol[T any] struct{ JSONExpr[T] }

// Info describes the column.
func (c JSONCol[T]) Info() ColumnInfo {
	info := columnInfo(c.n, jsonColType, false)
	info.GoType = typeRecord[T]().Go.String()
	return info
}

// Contains writes c @> v on PostgreSQL and JSON_CONTAINS(c, v) on MySQL. Every document contains {} and [], so
// those give nothing to compare with.
func (c JSONCol[T]) Contains(v any) BoolExpr { return containsDoc(c.n, v) }

func (JSONCol[T]) column() {}
func (JSONCol[T]) bind()   {}
func (c *JSONCol[T]) setNode(n *ir.Node) {
	n.SetType(typeRecord[T]())
	n.SetKind(ir.KindJSON)
	c.n = n
}

// NullJSONCol is a column that stores a T as JSON and can be NULL.
type NullJSONCol[T any] struct{ NullJSONExpr[T] }

// Info describes the column.
func (c NullJSONCol[T]) Info() ColumnInfo {
	info := columnInfo(c.n, jsonColType, true)
	info.GoType = typeRecord[T]().Go.String()
	return info
}

// Contains writes c @> v on PostgreSQL and JSON_CONTAINS(c, v) on MySQL. Every document contains {} and [], so
// those give nothing to compare with.
func (c NullJSONCol[T]) Contains(v any) BoolExpr { return containsDoc(c.n, v) }

func (NullJSONCol[T]) column()   {}
func (NullJSONCol[T]) nullable() {}
func (NullJSONCol[T]) bind()     {}
func (c *NullJSONCol[T]) setNode(n *ir.Node) {
	n.SetType(typeRecord[T]())
	n.SetKind(ir.KindJSON)
	n.SetNull(ir.NullAlways)
	c.n = n
}

func containsDoc(doc *ir.Node, v any) BoolExpr {
	if e, ok := v.(Node); ok {
		n := ir.NodeOf(e)
		if n != nil && n.Op() == ir.OpParam {
			if _, isLate := n.Val().(ir.Late); isLate {
				return given(false, cond(ir.OpJSONContains, doc, n))
			}
			return containsDoc(doc, n.Val())
		}
		bad := ir.NewNode(ir.OpInvalid, ir.NullNever, n)
		bad.SetVal(&reason{`deform: Contains takes a Go value or deform.Val, not a column or expression (Contains); use pg.JSONContains or my.JSONContains`, ErrOperandType})
		return cond(ir.OpJSONContains, doc, bad)
	}
	if r, ok := v.(RawJSON); ok && r != nil && len(r) == 0 {
		bad := ir.NewNode(ir.OpInvalid, ir.NullNever)
		bad.SetVal(&reason{`deform: an empty RawJSON is not JSON (RawJSON); write RawJSON("null") for JSON null, or RawJSON(nil) for SQL NULL`, ErrOperandType})
		return cond(ir.OpJSONContains, doc, bad)
	}
	p := ir.Param(v)
	return given(!p.EmptyDocument(), cond(ir.OpJSONContains, doc, p))
}

// JSONPath is the value at a path of a document, and the path itself for JSONSet and JSONRemove.
type JSONPath[V any] struct {
	NullScalarExpr[V]
	segs []PathSeg
}

func (p JSONPath[V]) jsonPath() []PathSeg { return p.segs }

// AnyJSONPath is a JSONPath of any value type.
type AnyJSONPath interface {
	Node
	jsonPath() []PathSeg
}

// PathSeg is one segment of a JSON path.
type PathSeg struct{ n *ir.Node }

// Key is an object key; any character is allowed.
func Key(k string) PathSeg { return PathSeg{named(ir.OpJSONKey, k)} }

// KeyExpr is an object key computed by an expression.
func KeyExpr(e Expr[string]) PathSeg {
	return PathSeg{ir.NewNode(ir.OpJSONKey, ir.NullIfAnyArg, ir.NodeOf(e))}
}

// At is an array position, counted from 0.
func At(i int) PathSeg { return PathSeg{ir.NewNode(ir.OpJSONAt, ir.NullNever, ir.Literal(i))} }

// AtLast is the last array element.
func AtLast() PathSeg { return PathSeg{ir.NewNode(ir.OpJSONAtLast, ir.NullNever)} }

func pathKeys(keys []string) []PathSeg {
	if len(keys) == 1 && strings.HasPrefix(keys[0], "$") {
		seg := Key(keys[0])
		seg.n.SetFlag(seg.n.Flag() | ir.FlagLiteral)
		return []PathSeg{seg}
	}
	segs := make([]PathSeg, len(keys))
	for i, k := range keys {
		segs[i] = Key(k)
	}
	return segs
}

func jsonSet(doc, path, v *ir.Node) *ir.Node {
	return ir.NewNode(ir.OpJSONSet, ir.NullIfAnyArg, doc, path, v)
}

func jsonRemove(doc *ir.Node, ps []AnyJSONPath) *ir.Node {
	return ir.NewNode(ir.OpJSONRemove, ir.NullIfAnyArg, prepend(doc, ir.NodesOf(ps...))...)
}

// JSON wraps a Go value stored as JSON text.
type JSON[T any] struct {
	V     T
	Valid bool
}

// NewJSON wraps v.
func NewJSON[T any](v T) JSON[T] { return JSON[T]{V: v, Valid: true} }

// Value binds the document as text.
func (j JSON[T]) Value() (driver.Value, error) {
	if !j.Valid {
		return nil, nil
	}
	b, err := json.Marshal(j.V)
	return string(b), err
}

// Scan decodes a document read from a driver.
func (j *JSON[T]) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*j = JSON[T]{}
		return nil
	case []byte:
		return j.UnmarshalJSON(v)
	case string:
		return j.UnmarshalJSON([]byte(v))
	}
	return fmt.Errorf("deform: cannot scan %T into JSON", src)
}

// MarshalJSONTo encodes the wrapped value.
func (j JSON[T]) MarshalJSONTo(enc *jsontext.Encoder) error {
	if !j.Valid {
		return enc.WriteToken(jsontext.Null)
	}
	return json.MarshalEncode(enc, j.V)
}

// UnmarshalJSONFrom decodes into the wrapped value; JSON null resets it.
func (j *JSON[T]) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	if dec.PeekKind() == 'n' {
		*j = JSON[T]{}
		_, err := dec.ReadToken()
		return err
	}
	var v T
	if err := json.UnmarshalDecode(dec, &v); err != nil {
		return err
	}
	*j = NewJSON(v)
	return nil
}

// MarshalJSON encodes the wrapped value.
func (j JSON[T]) MarshalJSON() ([]byte, error) {
	if !j.Valid {
		return []byte("null"), nil
	}
	return json.Marshal(j.V)
}

// UnmarshalJSON decodes into the wrapped value; JSON null resets it.
func (j *JSON[T]) UnmarshalJSON(data []byte) error { return json.Unmarshal(data, j) }

// RawJSON is JSON text that is not decoded.
type RawJSON []byte

// Value binds the text, SQL NULL for nil. Text of length 0 is refused, because SQLite would store it and fail on a
// later read. Other bad text is not checked, and SQLite stores that too: use json.Valid on text from outside.
func (r RawJSON) Value() (driver.Value, error) {
	if r == nil {
		return nil, nil
	}
	if len(r) == 0 {
		return nil, &reason{`deform: an empty RawJSON is not JSON (RawJSON); write RawJSON("null") for JSON null, or RawJSON(nil) for SQL NULL`, ErrOperandType}
	}
	return string(r), nil
}

// Scan copies the text read from a driver.
func (r *RawJSON) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*r = nil
	case []byte:
		*r = append(RawJSON{}, v...)
	case string:
		*r = RawJSON(v)
	default:
		return fmt.Errorf("deform: cannot scan %T into RawJSON", src)
	}
	return nil
}

// MarshalJSON returns the text, null for nil and for text of length 0. A RawJSON that is itself the document to bind
// must go through Value, which refuses the latter.
func (r RawJSON) MarshalJSON() ([]byte, error) {
	if len(r) == 0 {
		return []byte("null"), nil
	}
	return r, nil
}

// UnmarshalJSON copies the text.
func (r *RawJSON) UnmarshalJSON(data []byte) error {
	*r = append(RawJSON{}, data...)
	return nil
}

// JSONRows writes a correlated query as one JSON array column; Row.Get reads []T, empty when there is no row. A query
// with an aggregate, a window, Limit, Distinct or a set operation goes into a derived table first; its OrderBy must then
// name columns that the row function reads.
//
// On MySQL a time is read using the location configured via mysql.WithLocation (default time.UTC), matching direct
// scanning when the DSN loc agrees. Three things are ErrUnsupportedByDialect. OrderBy: JSON_ARRAYAGG has none, so sort
// in Go. A TIME, from a column or from a function such as my.TimeDiff, and a date or a time that Go reads as text: JSON
// writes them in another way; read a time.Time, or Cast[string]().
//
// A server writes bytes in JSON as base64 or hexadecimal text, also for a column that Go reads as a string. The type in
// the db tag decides: a binary type is decoded, a text type and Cast[string]() are taken as they are. A string without a
// type in the tag, or with a type that is neither, is an error when all of it looks like that encoding.
func JSONRows[T any](q *SelectQuery[T]) JSONRowsExpr[T] {
	n := ir.NewNode(ir.OpJSONRows, ir.NullNever, queryNode(q))
	n.SetKind(ir.KindJSON)
	return JSONRowsExpr[T]{n}
}

// JSONRowsExpr can only be projected.
type JSONRowsExpr[T any] struct{ n *ir.Node }

// IRNode_wrapGoValueInVal is the bridge to the internal node.
func (e JSONRowsExpr[T]) IRNode_wrapGoValueInVal() ir.OpaqueNode { return ir.Seal(e.n) }
func (e JSONRowsExpr[T]) readAs(r *Row) []T                      { return readValue[[]T](r, e.n) }

// Array is an array column on PostgreSQL and a JSON array on MySQL and SQLite. Statements of this library encode it
// through the type record. Value and Scan are for code that hands it to database/sql itself; they know the
// PostgreSQL text form only.
type Array[T any] []T

func pathValue[V any](doc *ir.Node, segs []PathSeg) JSONPath[V] {
	args := []*ir.Node{doc}
	for _, s := range segs {
		args = append(args, s.n)
	}
	t := typeRecord[V]()
	n := ir.NewNode(ir.OpJSONPath, ir.NullAlways, args...)
	n.SetType(t)
	n.SetKind(t.Kind)
	return JSONPath[V]{NullScalarExpr: NullScalarExpr[V]{n}, segs: segs}
}
