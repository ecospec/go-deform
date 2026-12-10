package deform

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync"
	"unique"

	"github.com/ecospec/go-deform/internal/ast"
)

// TableSource is a table reference with an interned ownership identity.
type TableSource interface {
	TableAST() ast.TableIdent
	TableHandle() unique.Handle[ast.TableIdent]
	AppendTableSQL(*ast.Writer) error
	tableSource() TableSource
}

type tableMeta struct {
	ident          ast.TableIdent
	handle         unique.Handle[ast.TableIdent]
	schemaDouble   string
	schemaBacktick string
	nameDouble     string
	nameBacktick   string
	aliasDouble    string
	aliasBacktick  string
	err            error
}

func (m *tableMeta) TableAST() ast.TableIdent {
	if m == nil {
		return ast.TableIdent{}
	}
	return m.ident
}
func (m *tableMeta) TableHandle() unique.Handle[ast.TableIdent] {
	if m == nil {
		return unique.Handle[ast.TableIdent]{}
	}
	return m.handle
}
func (m *tableMeta) AppendTableSQL(w *ast.Writer) error {
	if m == nil {
		return fmt.Errorf("deform: nil table")
	}
	if m.err != nil {
		return m.err
	}
	w.WriteTableIdentFast(m.ident, m.schemaDouble, m.schemaBacktick, m.nameDouble, m.nameBacktick, m.aliasDouble, m.aliasBacktick)
	return nil
}
func (m *tableMeta) tableSource() TableSource {
	if m == nil {
		return nil
	}
	return m
}
func (m *tableMeta) isNil() bool { return m == nil }

// Meta is embedded by value in a table definition struct with table and optional
// schema tags. Table definitions must be passed as value structs (not pointers
// to structs embedding Meta).
type Meta struct {
	meta *tableMeta
}

func newMeta(ident ast.TableIdent) Meta {
	tm := &tableMeta{ident: ident, handle: unique.Make(ident)}
	if ident.Schema != "" {
		tm.schemaDouble = ast.QuoteIdent('"', ident.Schema)
		tm.schemaBacktick = ast.QuoteIdent('`', ident.Schema)
	}
	if ident.Name != "" {
		tm.nameDouble = ast.QuoteIdent('"', ident.Name)
		tm.nameBacktick = ast.QuoteIdent('`', ident.Name)
	}
	if ident.Alias != "" {
		tm.aliasDouble = ast.QuoteIdent('"', ident.Alias)
		tm.aliasBacktick = ast.QuoteIdent('`', ident.Alias)
	}
	return Meta{meta: tm}
}

func (m Meta) TableAST() ast.TableIdent {
	if m.meta == nil {
		return ast.TableIdent{}
	}
	return m.meta.ident
}
func (m Meta) TableHandle() unique.Handle[ast.TableIdent] {
	if m.meta == nil {
		return unique.Handle[ast.TableIdent]{}
	}
	return m.meta.handle
}
func (m Meta) AppendTableSQL(w *ast.Writer) error {
	if m.meta == nil {
		return fmt.Errorf("deform: uninitialized table")
	}
	return m.meta.AppendTableSQL(w)
}
func (m Meta) tableSource() TableSource {
	if m.meta == nil {
		return nil
	}
	return m.meta
}
func (m Meta) isNil() bool { return m.meta == nil }

// normalizeSource unwraps table structs embedding Meta to their preallocated
// *tableMeta pointer so passing a table value to From/Join/Insert/Update/Delete
// does not copy the whole table struct onto the heap.
// Tables are value structs embedding Meta by value; nil, zero-value table structs,
// and nil *SubQuery/*RecursiveCTE/*tableMeta pointers all normalize to nil.
func normalizeSource(s TableSource) TableSource {
	if s == nil {
		return nil
	}
	return s.tableSource()
}

type columnSetter interface {
	setColumn(columnMeta)
	columnInfo() columnMeta
}

type tableField struct {
	index int
	info  columnMeta
}
type tableLayout struct {
	metaIndex int
	ident     ast.TableIdent
	columns   []tableField
}

var tableLayouts sync.Map // reflect.Type -> func() tableLayout, evaluated once.

func layoutFor[S any]() tableLayout {
	typ := reflect.TypeFor[S]()
	if cached, ok := tableLayouts.Load(typ); ok {
		return cached.(func() tableLayout)()
	}
	cached, _ := tableLayouts.LoadOrStore(typ, sync.OnceValue(func() tableLayout { return inspectTable(typ) }))
	return cached.(func() tableLayout)()
}

func inspectTable(typ reflect.Type) tableLayout {
	if typ.Kind() != reflect.Struct {
		panic("deform: NewTable requires a struct value")
	}
	layout := tableLayout{metaIndex: -1}
	for field := range typ.Fields() {
		if field.Type == reflect.TypeFor[Meta]() {
			if !field.Anonymous || layout.metaIndex >= 0 {
				panic("deform: table requires one embedded Meta")
			}
			layout.metaIndex = field.Index[0]
			layout.ident = ast.TableIdent{Schema: field.Tag.Get("schema"), Name: field.Tag.Get("table")}
			if strings.IndexByte(layout.ident.Schema, 0) >= 0 {
				panic("deform: Meta schema tag cannot contain NUL byte")
			}
			if layout.ident.Schema != "" && strings.TrimSpace(layout.ident.Schema) == "" {
				panic("deform: Meta schema tag cannot be whitespace-only")
			}
			if strings.TrimSpace(layout.ident.Name) == "" || strings.IndexByte(layout.ident.Name, 0) >= 0 {
				panic("deform: Meta requires a nonempty table tag without NUL bytes")
			}
			continue
		}
		if field.PkgPath != "" || !reflect.PointerTo(field.Type).Implements(reflect.TypeFor[columnSetter]()) {
			panic(fmt.Sprintf("deform: field %s must be an exported column", field.Name))
		}
		tag, ok := field.Tag.Lookup("db")
		if !ok {
			panic(fmt.Sprintf("deform: column %s requires a db tag", field.Name))
		}
		name, flags, _ := strings.Cut(tag, ",")
		if strings.TrimSpace(name) == "" || strings.IndexByte(name, 0) >= 0 {
			panic(fmt.Sprintf("deform: column %s requires a valid name without NUL bytes", field.Name))
		}
		info := columnMeta{
			name:           name,
			quotedDouble:   ast.QuoteIdent('"', name),
			quotedBacktick: ast.QuoteIdent('`', name),
		}
		if strings.Contains(tag, ",") {
			for flag := range strings.SplitSeq(flags, ",") {
				switch flag {
				case "pk":
					info.pk = true
				case "auto":
					info.auto = true
				case "default":
					info.hasDefault = true
				default:
					panic(fmt.Sprintf("deform: invalid db flag %q on %s", flag, field.Name))
				}
			}
		}
		layout.columns = append(layout.columns, tableField{index: field.Index[0], info: info})
	}
	if layout.metaIndex < 0 {
		panic("deform: table requires an embedded Meta")
	}
	return layout
}

// NewTable initializes a table value struct (not a pointer). Tag inspection is cached per schema type.
func NewTable[S any](schema S) S {
	layout := layoutFor[S]()
	value := reflect.ValueOf(&schema).Elem()
	meta := newMeta(layout.ident)
	value.Field(layout.metaIndex).Set(reflect.ValueOf(meta))
	for _, field := range layout.columns {
		info := field.info
		info.ident, info.handle = meta.meta.ident, meta.meta.handle
		value.Field(field.index).Addr().Interface().(columnSetter).setColumn(info)
	}
	return schema
}

// Alias clones a table and rebinds its columns to alias.
func Alias[S any](schema S, alias string) S {
	return rebindTable(schema, func(ident *ast.TableIdent) { ident.Alias = alias })
}

// InSchema clones a table with an explicit schema, including an empty schema.
func InSchema[S any](schema S, ns string) S {
	return rebindTable(schema, func(ident *ast.TableIdent) { ident.Schema = ns; ident.SchemaExplicit = true })
}

func validateOptionalIdent(s string) error {
	if strings.IndexByte(s, 0) >= 0 {
		return errNULIdentifier
	}
	if s != "" && strings.TrimSpace(s) == "" {
		return errWhitespaceIdentifier
	}
	return nil
}

// Reflection is confined to table setup and cloning; SQL nodes contain values only.
func rebindTable[S any](schema S, update func(*ast.TableIdent)) S {
	layout := layoutFor[S]()
	value := reflect.ValueOf(&schema).Elem()
	meta := value.Field(layout.metaIndex).Interface().(Meta)
	if meta.meta == nil || meta.meta.handle == (unique.Handle[ast.TableIdent]{}) {
		panic("deform: initialize tables with NewTable before cloning")
	}
	ident := meta.meta.ident
	update(&ident)
	meta = newMeta(ident)
	var identErr error
	if err := validateOptionalIdent(ident.Schema); err != nil {
		identErr = err
	} else if err := validateOptionalIdent(ident.Name); err != nil {
		identErr = err
	} else if err := validateOptionalIdent(ident.Alias); err != nil {
		identErr = err
	}
	if identErr != nil {
		meta.meta.err = identErr
	}
	value.Field(layout.metaIndex).Set(reflect.ValueOf(meta))
	for _, field := range layout.columns {
		col := value.Field(field.index).Addr().Interface().(columnSetter)
		info := col.columnInfo()
		info.ident, info.handle = meta.meta.ident, meta.meta.handle
		if identErr != nil {
			info.override = errorNode{err: identErr}
		} else {
			info.override = nil
		}
		col.setColumn(info)
	}
	return schema
}

type onlyTableSource struct {
	tm  *tableMeta
	err error
}

func (s *onlyTableSource) TableAST() ast.TableIdent {
	if s == nil || s.tm == nil {
		return ast.TableIdent{}
	}
	return s.tm.TableAST()
}
func (s *onlyTableSource) TableHandle() unique.Handle[ast.TableIdent] {
	if s == nil || s.tm == nil {
		return unique.Handle[ast.TableIdent]{}
	}
	return s.tm.TableHandle()
}
func (s *onlyTableSource) AppendTableSQL(w *ast.Writer) error {
	if s == nil {
		return fmt.Errorf("deform: nil table")
	}
	if s.err != nil {
		return s.err
	}
	if w.Dialect().Name() != "postgresql" {
		return ErrUnsupportedByDialect
	}
	w.WriteString("ONLY ")
	return s.tm.AppendTableSQL(w)
}
func (s *onlyTableSource) tableSource() TableSource {
	if s == nil {
		return nil
	}
	return s
}

// Only wraps a base table to emit PostgreSQL ONLY table_name (excluding inheritance descendants).
func Only(src TableSource) TableSource {
	norm := normalizeSource(src)
	tm, ok := norm.(*tableMeta)
	if !ok || tm == nil || tm.handle == (unique.Handle[ast.TableIdent]{}) {
		return &onlyTableSource{err: fmt.Errorf("deform: ONLY requires a base table")}
	}
	if tm.err != nil {
		return &onlyTableSource{err: tm.err}
	}
	return &onlyTableSource{tm: tm}
}

// SampleMethod selects a PostgreSQL TABLESAMPLE sampling method.
type SampleMethod string

const (
	SampleSystem    SampleMethod = "SYSTEM"
	SampleBernoulli SampleMethod = "BERNOULLI"
)

type tableSampleSource struct {
	tm            *tableMeta
	method        SampleMethod
	percent       float64
	hasRepeatable bool
	repeatable    float64
	err           error
}

func (s *tableSampleSource) TableAST() ast.TableIdent {
	if s == nil || s.tm == nil {
		return ast.TableIdent{}
	}
	return s.tm.TableAST()
}
func (s *tableSampleSource) TableHandle() unique.Handle[ast.TableIdent] {
	if s == nil || s.tm == nil {
		return unique.Handle[ast.TableIdent]{}
	}
	return s.tm.TableHandle()
}
func (s *tableSampleSource) AppendTableSQL(w *ast.Writer) error {
	if s == nil {
		return fmt.Errorf("deform: nil table")
	}
	if s.err != nil {
		return s.err
	}
	if w.Dialect().Name() != "postgresql" {
		return ErrUnsupportedByDialect
	}
	if err := s.tm.AppendTableSQL(w); err != nil {
		return err
	}
	w.WriteString(" TABLESAMPLE ")
	w.WriteString(string(s.method))
	w.WriteString(" (")
	w.AddArg(s.percent)
	w.WriteByte(')')
	if s.hasRepeatable {
		w.WriteString(" REPEATABLE (")
		w.AddArg(s.repeatable)
		w.WriteByte(')')
	}
	return nil
}
func (s *tableSampleSource) tableSource() TableSource {
	if s == nil {
		return nil
	}
	return s
}

// TableSample wraps a base table to emit PostgreSQL TABLESAMPLE method (percent) [REPEATABLE (seed)].
func TableSample(src TableSource, method SampleMethod, percent float64, repeatable ...float64) TableSource {
	norm := normalizeSource(src)
	tm, ok := norm.(*tableMeta)
	if !ok || tm == nil || tm.handle == (unique.Handle[ast.TableIdent]{}) {
		return &tableSampleSource{err: fmt.Errorf("deform: TABLESAMPLE requires a base table")}
	}
	if tm.err != nil {
		return &tableSampleSource{err: tm.err}
	}
	if method != SampleSystem && method != SampleBernoulli {
		return &tableSampleSource{err: fmt.Errorf("deform: invalid TABLESAMPLE method %q", method)}
	}
	if !(percent >= 0 && percent <= 100) {
		return &tableSampleSource{err: fmt.Errorf("deform: TABLESAMPLE percent must be between 0 and 100")}
	}
	if len(repeatable) > 1 {
		return &tableSampleSource{err: fmt.Errorf("deform: TABLESAMPLE accepts at most one REPEATABLE seed")}
	}
	out := &tableSampleSource{tm: tm, method: method, percent: percent}
	if len(repeatable) == 1 {
		if math.IsNaN(repeatable[0]) || math.IsInf(repeatable[0], 0) {
			return &tableSampleSource{err: fmt.Errorf("deform: TABLESAMPLE REPEATABLE seed must be finite")}
		}
		out.hasRepeatable = true
		out.repeatable = repeatable[0]
	}
	return out
}
