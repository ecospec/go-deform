package ir

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"time"
)

// Dialect is data only. It is built once and never changes.
//
// Every Since is one number: PostgreSQL 18 is 18, MySQL 8.4 is 804, SQLite 3.50.2 is 35002.
type Dialect struct {
	DB         Databases // exactly one bit
	Forms      map[FormID]*Form
	Ops        []OpInfo // indexed by Op
	Types      map[reflect.Type]*TypeRecord
	Spellings  []Spelling
	Limits     Limits
	Quote      byte
	SchemaMode SchemaMode
	Caps       Capabilities
	Min        string         // lowest server version the caller targets; empty is "do not check"
	Loc        *time.Location // MySQL JSON wall-clock location; nil means time.UTC
}

// Capabilities are the abilities of a server that change what is written. They are internal data of a dialect.
type Capabilities struct {
	MaxParams   int
	Returning   bool
	Filter      bool
	RowLocks    bool
	ValuesRow   bool
	UpsertAlias bool
}

// Name is the name of the database: postgresql, mysql or sqlite.
func (d *Dialect) Name() string {
	switch d.DB {
	case PostgreSQL:
		return "postgresql"
	case MySQL:
		return "mysql"
	case SQLite:
		return "sqlite"
	}
	return ""
}

// Form is one statement form: its phrases in SQL order and where it can run.
type Form struct {
	ID      FormID
	Phrases []FormPhrase
	Place   Place
	Commits bool
	Since   uint16
}

// FormSpec aliases Form for the pure-Go static form tables (replaces the dropped .forms DSL).
type FormSpec = Form

// FormPhrase is one phrase of a form.
type FormPhrase struct {
	Text    string
	Go      string // public name, for error texts; a test checks that it exists
	Since   uint16
	Verdict Verdict
	Place   Place  // phrase-level placement constraint, e.g. InPool|InConn for CONCURRENTLY
	Instead string // what to use when the phrase is not supported here
	Slot    uint16 // fixed rendering slot order within the form
	Kind    uint8  // phrase category for pure-Go FormSpec tables
	Group   uint8  // mutually exclusive phrase group (0 means ungrouped)
}

// PhraseSpec aliases FormPhrase for the pure-Go static form tables.
type PhraseSpec = FormPhrase

// Verdict is what the server does with a phrase.
type Verdict uint8

const (
	Supported Verdict = iota
	Unsupported
	Ignored
	Different
)

// OpInfo is one function or operator in one dialect.
type OpInfo struct {
	Text    string
	Go      string // public name, for error texts, e.g. pg.UUIDv7
	Null    NullRule
	Since   uint16
	Verdict Verdict
	Instead string
}

// OpSpec aliases OpInfo for the pure-Go static operator tables.
type OpSpec = OpInfo

// Spelling is one allowed rewriting; the documented list is generated from it.
type Spelling struct {
	Op        Op
	Text      string
	Condition string
}

// Limits are the hard limits of a server.
type Limits struct {
	Params          int
	Identifier      int  // longest name; 0 is no limit
	IdentifierBytes bool // Identifier counts bytes (PostgreSQL); otherwise characters (MySQL)
}

// SchemaMode says what a schema name becomes.
type SchemaMode uint8

const (
	SchemaIgnore SchemaMode = iota
	SchemaAsDatabase
	SchemaAsPrefix
	SchemaAsAttached
	SchemaNative
)

// SlotKind classifies scalar result slots for non-generic allocation in scanState.
const (
	SlotOther uint8 = iota
	SlotInt64
	SlotInt32
	SlotString
	SlotFloat64
	SlotBool
	SlotInt
	SlotTime
)

// SlotKindOf maps a Go type to its inline scan slot kind.
func SlotKindOf(t reflect.Type) uint8 {
	if t == nil {
		return SlotOther
	}
	if t == reflect.TypeFor[time.Time]() {
		return SlotTime
	}
	switch t.Kind() {
	case reflect.Int64:
		if t == reflect.TypeFor[int64]() {
			return SlotInt64
		}
	case reflect.Int32:
		if t == reflect.TypeFor[int32]() {
			return SlotInt32
		}
	case reflect.String:
		if t == reflect.TypeFor[string]() {
			return SlotString
		}
	case reflect.Float64:
		if t == reflect.TypeFor[float64]() {
			return SlotFloat64
		}
	case reflect.Bool:
		if t == reflect.TypeFor[bool]() {
			return SlotBool
		}
	case reflect.Int:
		if t == reflect.TypeFor[int]() {
			return SlotInt
		}
	}
	return SlotOther
}

// TypeRecord is what the library knows about one Go type.
type TypeRecord struct {
	Go       reflect.Type
	Names    [3]string // PostgreSQL, MySQL, SQLite
	Casts    [3]string // names used by CAST where they differ
	Kind     ValueKind
	SlotKind uint8
	Encode   func(v any) (any, error)
	Literal  func(db Databases, v any) (string, error)
	Decode   func(src any) (any, error)
	Labels   []string // enum values
}

var (
	types         sync.Map // reflect.Type -> *TypeRecord
	typesMu       sync.Mutex
	used          sync.Map // *TypeRecord -> struct{}; filled by the first statement rendered with the record
	sqlTypeLookup func(reflect.Type) ([3]string, []string, bool)
)

// SetSQLTypeLookup installs package deform's SQLTyper adapter so TypeOf resolves SQLType()
// without introducing an import cycle.
func SetSQLTypeLookup(fn func(reflect.Type) ([3]string, []string, bool)) {
	typesMu.Lock()
	defer typesMu.Unlock()
	sqlTypeLookup = fn
}

// TypeOf returns the record of a Go type, creating one from SQLType() or built-in names the first time.
func TypeOf(t reflect.Type) *TypeRecord {
	if r, ok := types.Load(t); ok {
		return r.(*TypeRecord)
	}
	rec := &TypeRecord{Go: t, Names: builtinNames(t), Kind: KindOf(t), SlotKind: SlotKindOf(t)}
	typesMu.Lock()
	lookup := sqlTypeLookup
	typesMu.Unlock()
	if lookup != nil {
		if names, labels, ok := lookup(t); ok {
			rec.Names = names
			rec.Labels = labels
		}
	}
	if rec.Names[0] == "" && t != nil && t.Kind() == reflect.Slice &&
		t.PkgPath() == "github.com/ecospec/go-deform" && strings.HasPrefix(t.Name(), "Array[") {
		pgName := ""
		if elem := TypeOf(t.Elem()); elem != nil && elem.Names[0] != "" {
			pgName = elem.Names[0] + "[]"
		}
		rec.Names = [3]string{pgName, "json", "TEXT"}
	}
	r, _ := types.LoadOrStore(t, rec)
	return r.(*TypeRecord)
}

// Register fills the record of a Go type in place: a column declared before the registration, in a
// package variable, already points at the record. It reports false when a statement has used the record.
func Register(r *TypeRecord) bool {
	old := TypeOf(r.Go)
	typesMu.Lock()
	defer typesMu.Unlock()
	if _, ok := used.Load(old); ok {
		return false
	}
	if r.SlotKind == SlotOther {
		r.SlotKind = SlotKindOf(r.Go)
	}
	*old = *r
	return true
}

// RegisteredType returns the record of t if one has already been created or registered, or nil otherwise.
func RegisteredType(t reflect.Type) *TypeRecord {
	if t == nil {
		return nil
	}
	if r, ok := types.Load(t); ok {
		return r.(*TypeRecord)
	}
	return nil
}

// MarkUsed is called by the renderer for every record a statement needs.
func MarkUsed(r *TypeRecord) { used.LoadOrStore(r, struct{}{}) }

// DateType is the record of a day: the result of fn.Date and a time.Time column tagged type:date.
var DateType = &TypeRecord{
	Go:       reflect.TypeFor[time.Time](),
	Names:    [3]string{"date", "date", "TEXT"},
	Kind:     KindTime,
	SlotKind: SlotTime,
	Encode:   func(v any) (any, error) { return v.(time.Time).Format(time.DateOnly), nil },
	Literal: func(_ Databases, v any) (string, error) {
		return "'" + v.(time.Time).Format(time.DateOnly) + "'", nil
	},
	Decode: func(src any) (any, error) {
		switch v := src.(type) {
		case time.Time:
			return time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, time.UTC), nil
		case string:
			return time.Parse(time.DateOnly, v)
		case []byte:
			return time.Parse(time.DateOnly, string(v))
		}
		return nil, fmt.Errorf("deform: cannot decode %T as date", src)
	},
}

// builtinNames gives the column type of the basic Go types and of every type based on them. An empty name means
// that no single type holds every value; the db tag must say which one is meant.
func builtinNames(t reflect.Type) [3]string {
	if t == nil {
		return [3]string{}
	}
	if t == reflect.TypeFor[time.Time]() {
		return [3]string{"timestamptz(6)", "datetime(6)", "TEXT"}
	}
	if t.PkgPath() == "uuid" && t.Name() == "UUID" { // by name: importing uuid would link crypto/rand everywhere
		return [3]string{"uuid", "", ""}
	}
	switch t.Kind() {
	case reflect.Bool:
		return [3]string{"boolean", "boolean", "INTEGER"}
	case reflect.Int8:
		return [3]string{"smallint", "tinyint", "INTEGER"}
	case reflect.Int16:
		return [3]string{"smallint", "smallint", "INTEGER"}
	case reflect.Int32:
		return [3]string{"integer", "int", "INTEGER"}
	case reflect.Int, reflect.Int64:
		return [3]string{"bigint", "bigint", "INTEGER"}
	case reflect.Uint8:
		return [3]string{"smallint", "tinyint unsigned", "INTEGER"}
	case reflect.Uint16:
		return [3]string{"integer", "smallint unsigned", "INTEGER"}
	case reflect.Uint32:
		return [3]string{"bigint", "int unsigned", "INTEGER"}
	case reflect.Uint, reflect.Uint64:
		return [3]string{"", "bigint unsigned", ""}
	case reflect.Float32:
		return [3]string{"real", "float", "REAL"}
	case reflect.Float64:
		return [3]string{"double precision", "double", "REAL"}
	case reflect.String:
		return [3]string{"text", "", "TEXT"}
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return [3]string{"bytea", "", "BLOB"}
		}
	}
	return [3]string{}
}
