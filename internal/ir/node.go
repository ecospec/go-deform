// Package ir holds the data structures every deform package builds and every renderer reads.
// It depends on the standard library only.
package ir

import (
	"database/sql/driver"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"reflect"
	"time"
)

// OpaqueNode wraps *Node in an unexported field with zero exported methods so external
// modules cannot read, copy, or mutate internal IR nodes through IRNode_wrapGoValueInVal.
type OpaqueNode struct{ n *Node }

// Seal wraps a *Node into an OpaqueNode.
func Seal(n *Node) OpaqueNode { return OpaqueNode{n: n} }

// Open unwraps an OpaqueNode back into its *Node.
func Open(o OpaqueNode) *Node { return o.n }

// Expr is what deform.Node aliases. The result type is internal and opaque, so only this module can implement or unwrap it.
// The second half of the method name is for the person who passes a Go value where an expression is
// expected: the compiler prints the first missing method, and exported names come first.
type Expr interface{ IRNode_wrapGoValueInVal() OpaqueNode }

// Node is one expression, condition, parameter or identifier. It never changes after construction;
// the pointer is its identity.
//
// On PostgreSQL every place that writes a bound parameter writes a new $n, also when the node is the same, because
// PostgreSQL takes the type of a parameter from the first place that uses it. One exception: a term of GROUP BY,
// DISTINCT ON or ORDER BY met again by its pointer, anywhere in that SELECT, writes the numbers of its first writing
// once more, because the server must see the same expression. A term is an entry that fixes the types of its parameters
// itself: it writes a function (not ROW), an operator, CASE, CAST or a scalar subquery, or it is a template that outside
// of all parentheses is one function call, or has an operator and no comma; a template that cannot be split for certain
// is not one. Any other node, such as a row value, NotNull, Collate or ROLLUP, is looked through, and its operands are
// asked the same. The list says what is collected, not what is left out: what it forgets is refused by the server, 42803
// or 42P10, and never gives other rows.
type Node struct {
	op    Op          // index into the dialect's operation table
	kind  ValueKind   // number, text, time, boolean, JSON, bytes, other
	null  NullRule    // when the result can be NULL
	flag  Flag        // literal, nothing given, aggregate, window
	dbs   Databases   // 0 is an error, not "any"
	place Place       // 0 is "anywhere"
	since uint16      // first server version, 0 is the baseline; only for a node of one database
	rel   *Rel        // columns only
	name  string      // column name, As name, or name of a declared function
	val   any         // bound value, literal, nested *Stmt or *RowSet
	typ   *TypeRecord // record of the Go type
	x, y  *Node       // first two operands, inline
	rest  []*Node
}

// Accessors for module-internal packages. External modules never receive *Node because every IR* bridge returns an opaque wrapper.
func (n *Node) Op() Op                { return n.op }
func (n *Node) SetOp(v Op)            { n.op = v }
func (n *Node) Kind() ValueKind       { return n.kind }
func (n *Node) SetKind(v ValueKind)   { n.kind = v }
func (n *Node) Null() NullRule        { return n.null }
func (n *Node) SetNull(v NullRule)    { n.null = v }
func (n *Node) Flag() Flag            { return n.flag }
func (n *Node) SetFlag(v Flag)        { n.flag = v }
func (n *Node) DBs() Databases        { return n.dbs }
func (n *Node) SetDBs(v Databases)    { n.dbs = v }
func (n *Node) Place() Place          { return n.place }
func (n *Node) SetPlace(v Place)      { n.place = v }
func (n *Node) Since() uint16         { return n.since }
func (n *Node) SetSince(v uint16)     { n.since = v }
func (n *Node) Rel() *Rel             { return n.rel }
func (n *Node) SetRel(v *Rel)         { n.rel = v }
func (n *Node) Name() string          { return n.name }
func (n *Node) SetName(v string)      { n.name = v }
func (n *Node) Val() any              { return n.val }
func (n *Node) SetVal(v any)          { n.val = v }
func (n *Node) Type() *TypeRecord     { return n.typ }
func (n *Node) SetType(v *TypeRecord) { n.typ = v }
func (n *Node) X() *Node              { return n.x }
func (n *Node) SetX(v *Node)          { n.x = v }
func (n *Node) Y() *Node              { return n.y }
func (n *Node) SetY(v *Node)          { n.y = v }
func (n *Node) Rest() []*Node         { return n.rest }
func (n *Node) SetRest(v []*Node)     { n.rest = v }

// Clone returns a shallow copy of n.
func (n *Node) Clone() *Node {
	c := *n
	return &c
}

// IRNode_wrapGoValueInVal makes *Node an expression by itself.
func (n *Node) IRNode_wrapGoValueInVal() OpaqueNode { return OpaqueNode{n: n} }

// NumArgs returns the number of operands without allocating.
func (n *Node) NumArgs() int {
	if n == nil {
		return 0
	}
	k := 0
	if n.x != nil {
		k++
	}
	if n.y != nil {
		k++
	}
	return k + len(n.rest)
}

// ArgAt returns the i-th operand in order without allocating.
func (n *Node) ArgAt(i int) *Node {
	if n == nil || i < 0 {
		return nil
	}
	if n.x != nil {
		if i == 0 {
			return n.x
		}
		i--
	}
	if n.y != nil {
		if i == 0 {
			return n.y
		}
		i--
	}
	if i < len(n.rest) {
		return n.rest[i]
	}
	return nil
}

// Args returns every operand in order.
func (n *Node) Args() []*Node {
	var args []*Node
	if n.x != nil {
		args = append(args, n.x)
	}
	if n.y != nil {
		args = append(args, n.y)
	}
	return append(args, n.rest...)
}

// NewNode builds a node available on every database.
func NewNode(op Op, null NullRule, args ...*Node) *Node {
	return (&Node{op: op, null: null, dbs: AllDatabases}).withArgs(args)
}

// NewCall builds a function call. Packages for one database pass their own mark in dbs.
func NewCall(dbs Databases, name string, null NullRule, args ...*Node) *Node {
	return (&Node{op: OpCall, null: null, dbs: dbs, name: name}).withArgs(args)
}

// Param builds a bound parameter.
func Param(v any) *Node {
	if e, ok := v.(Expr); ok {
		if inner := Open(e.IRNode_wrapGoValueInVal()); inner != nil && inner.op == OpParam {
			if sec, isSec := inner.val.(Secret); isSec {
				return &Node{op: OpParam, kind: KindText, null: NullNever, dbs: AllDatabases, val: sec}
			}
		}
	}
	var k ValueKind
	switch v.(type) {
	case int, int64, int32, int16, int8, uint, uint64, uint32, uint16, uint8, float64, float32:
		k = KindNumber
	case string, Secret:
		k = KindText
	case bool:
		k = KindBool
	case time.Time:
		k = KindTime
	case []byte:
		k = KindBytes
	default:
		k = KindOf(reflect.TypeOf(v))
	}
	return &Node{op: OpParam, kind: k, null: NullNever, dbs: AllDatabases, val: v}
}

// Literal builds a value written into the SQL text.
func Literal(v any) *Node {
	n := Param(v)
	n.op, n.flag = OpLiteral, FlagLiteral
	return n
}

// Late is the value of a parameter of a compiled statement: Get takes it out of the argument of each run, and is
// nil when the argument is the value.
type Late struct {
	Get   any
	Owner any
}

func (n *Node) late() bool {
	_, ok := n.val.(Late)
	return ok
}

// EmptyValue reports a bound value that is a list without elements or a text without characters. Only the value of
// a parameter counts; nobody looks into a column, a query or the result of a function. A value that comes after
// rendering may be empty, so it counts as empty.
func (n *Node) EmptyValue() bool {
	if n == nil || n.op != OpParam {
		return false
	}
	if n.late() {
		return true
	}
	switch v := reflect.ValueOf(n.val); v.Kind() {
	case reflect.Slice, reflect.Array, reflect.String:
		return v.Len() == 0
	}
	return false
}

// EmptyDocument reports a bound value that is a JSON document without content, see EmptyJSON: text is JSON text, any
// other Go value is encoded first. A value that comes after rendering counts as empty.
func (n *Node) EmptyDocument() bool {
	if n == nil || n.op != OpParam {
		return false
	}
	if n.late() {
		return true
	}
	var doc jsontext.Value
	if raw, ok := n.val.(jsontext.Value); ok {
		doc = append(doc, raw...)
	} else if v := reflect.ValueOf(n.val); v.Kind() == reflect.String {
		doc = jsontext.Value(v.String())
	} else {
		text, err := json.Marshal(n.val)
		if err != nil {
			return false // a value that has no JSON form fails when it is encoded
		}
		doc = text
	}
	return EmptyJSON(doc)
}

// EmptyJSON reports a document that asks for nothing. Every document contains {}; no object contains null, which is
// what a nil pointer is encoded to, so NOT turns that condition into every row.
func EmptyJSON(doc jsontext.Value) bool {
	if len(doc) == 0 {
		return true
	}
	if doc.Compact() != nil {
		return false
	}
	switch string(doc) {
	case "{}", "[]", "null":
		return true
	}
	return false
}

// NodeOf reads the node of an expression and accepts nil.
func NodeOf(e Expr) *Node {
	if e == nil {
		return nil
	}
	return e.IRNode_wrapGoValueInVal().n
}

// NodesOf reads the nodes of several expressions.
func NodesOf[E Expr](es ...E) []*Node {
	nodes := make([]*Node, len(es))
	for i, e := range es {
		nodes[i] = NodeOf(e)
	}
	return nodes
}

func (n *Node) withArgs(args []*Node) *Node {
	if len(args) > 0 {
		n.x = args[0]
	}
	if len(args) > 1 {
		n.y = args[1]
	}
	if len(args) > 2 {
		n.rest = args[2:]
	}
	return n
}

// Op is an operation code.
type Op uint16

const (
	OpInvalid Op = iota // the zero value, and a handle that a template was given for ?: Val is its *Object
	OpColumn
	OpParam
	OpLiteral
	OpNull
	OpDefault
	OpIdent
	OpRaw
	OpCall
	OpAlias
	OpRelation
	OpSubquery
	OpQuantified

	OpEq
	OpNeq
	OpGt
	OpGte
	OpLt
	OpLte
	OpBetween
	OpNotBetween
	OpIn
	OpNotIn
	OpIsNull
	OpIsNotNull
	OpIsDistinctFrom
	OpIsNotDistinctFrom
	OpLike
	OpNotLike
	OpILike
	OpNotILike
	OpIsTrue
	OpIsNotTrue
	OpIsFalse
	OpIsNotFalse
	OpAnd
	OpOr
	OpNot
	OpTrue
	OpFalse
	OpOptional // X only when the caller gave a value; Name is the function that made it
	OpExists
	OpNotExists
	OpJSONContains
	OpKeysetAfter
	OpColumnsDiffer

	OpAdd
	OpSub
	OpMul
	OpDiv
	OpIntDiv
	OpMod

	OpCast
	OpReadAs
	OpCollate
	OpByDatabase
	OpTuple
	OpCase
	OpWhen
	OpElse

	OpJSONPath
	OpJSONKey
	OpJSONAt
	OpJSONAtLast
	OpJSONSet
	OpJSONRemove
	OpJSONRows

	OpAggFilter
	OpAggDistinct
	OpAggOrderBy
	OpWithinGroup
	OpIgnoreNulls
	OpRespectNulls
	OpOver
	OpWindow
	OpWindowRef
	OpPartitionBy
	OpOrderBy
	OpFrame
	OpBound

	OpAsc
	OpDesc
	OpNullsFirst
	OpNullsLast
	OpOrderUsing

	// The satellite packages name their functions and operators with these; Name holds the text.
	OpInfix   // x name y
	OpPrefix  // name x
	OpPostfix // x name
	OpSyntax  // name(args), with keywords instead of commas between the arguments
	OpKeyword // a bare keyword inside OpSyntax
)

// ValueKind is the operand family checked at render time.
type ValueKind uint8

const (
	KindOther ValueKind = iota
	KindNumber
	KindText
	KindTime
	KindBool
	KindJSON
	KindBytes
)

// KindOf derives the operand family from a Go type.
func KindOf(t reflect.Type) ValueKind {
	if t == nil {
		return KindOther
	}
	if t == reflect.TypeFor[time.Time]() {
		return KindTime
	}
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return KindNumber
	case reflect.String:
		return KindText
	case reflect.Bool:
		return KindBool
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return KindBytes
		}
	}
	return KindOther
}

// NullRule says when a node can be NULL. The zero value is "not declared" and fails at render time.
type NullRule uint8

const (
	NullUndeclared NullRule = iota
	NullNever
	NullAlways
	NullIfAnyArg
	NullIfAllArgs
	NullIfLastArg
	NullIfNoRow    // scalar subquery
	NullByUserWord // NotNull, Raw, ReadAs: the caller vouches for it
)

// Flag marks properties the render pass checks.
type Flag uint8

const (
	FlagLiteral Flag = 1 << iota
	// FlagRows marks a function that returns a set of rows. In a select list it turns one row into several, so
	// an ordering by the columns of the sources does not decide a row of the result.
	FlagRows
	// FlagNothing marks a condition made from nothing: And() and Or() without members, True() and False(), and
	// a condition whose Go value is empty, passed directly or inside deform.Val: a slice without elements, a
	// pattern without characters, a JSON document that is {}, [] or null (a nil pointer), a range without an
	// element (pg.Range: the zero value, Empty). The constructor sets it, and nobody derives it. A statement that
	// writes refuses it at every level, with three exceptions; see ErrEmptyCond.
	FlagNothing
	FlagAggregate
	FlagWindow
	// FlagTypeFromArgs marks a function that takes operands of any type, or has a version for several types, so
	// that PostgreSQL cannot tell the type of a bare parameter in it: it refuses the statement, or picks text or
	// double precision and answers wrongly. A typed operand next to the parameter does not help. The renderer for
	// PostgreSQL writes CAST($n AS type of the Go value) around every operand that the caller passed as a parameter
	// (deform.Val, Params.Arg: Type is set); a Go value that the constructor binds itself, such as the field of
	// pg.DateTrunc, has a declared type and stays bare. MySQL turns a decimal in such a function into a double, so its
	// renderer writes CAST(? AS DECIMAL(65,30)) around decimals and leaves everything else bare. SQLite does not read
	// the flag. The constructor sets it, and only for functions measured on a server.
	FlagTypeFromArgs
)

// Databases is a set of databases.
type Databases uint8

const (
	PostgreSQL Databases = 1 << iota
	MySQL
	SQLite

	AllDatabases = PostgreSQL | MySQL | SQLite
)

// Place is a set of places a statement can run in.
type Place uint8

const (
	InPool Place = 1 << iota
	InTx
	InConn
	InConnTx
)

// Secret is a value that logs, hooks and inlined SQL must not show. Every way of printing it writes ***;
// only the driver, through Value, gets the text.
//
// The text sits behind a pointer: package fmt cannot call String on a value in an unexported field, and
// verbs that do not fit a string skip String as well; both then print the address.
type Secret struct{ text *string }

// NewSecret hides text.
func NewSecret(text string) Secret { return Secret{&text} }

const mask = "***"

// Value gives the driver the real text.
func (s Secret) Value() (driver.Value, error) {
	if s.text == nil {
		return nil, nil
	}
	return *s.text, nil
}

// String hides the text from %v and %s.
func (Secret) String() string { return mask }

// GoString hides the text from %#v.
func (Secret) GoString() string { return mask }

// MarshalText hides the text from encoding/json and slog.
func (Secret) MarshalText() ([]byte, error) { return []byte(mask), nil }
