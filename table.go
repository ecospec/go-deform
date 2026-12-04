package deform

import (
	"fmt"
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
	ident  ast.TableIdent
	handle unique.Handle[ast.TableIdent]
}

func (m *tableMeta) TableAST() ast.TableIdent                   { return m.ident }
func (m *tableMeta) TableHandle() unique.Handle[ast.TableIdent] { return m.handle }
func (m *tableMeta) AppendTableSQL(w *ast.Writer) error         { w.WriteTableIdent(m.ident); return nil }
func (m *tableMeta) tableSource() TableSource                   { return m }

// Meta is embedded in a table definition with table and optional schema tags.
type Meta struct {
	meta *tableMeta
}

func newMeta(ident ast.TableIdent) Meta {
	return Meta{meta: &tableMeta{ident: ident, handle: unique.Make(ident)}}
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
	w.WriteTableIdent(m.TableAST())
	return nil
}
func (m Meta) tableSource() TableSource {
	if m.meta == nil {
		return nil
	}
	return m.meta
}

// normalizeSource unwraps table structs embedding Meta to their preallocated
// *tableMeta pointer so passing a table value to From/Join/Insert/Update/Delete
// does not copy the whole table struct onto the heap.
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
			if strings.TrimSpace(layout.ident.Name) == "" {
				panic("deform: Meta requires a nonempty table tag")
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
		if strings.TrimSpace(name) == "" {
			panic(fmt.Sprintf("deform: column %s requires a name", field.Name))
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

// NewTable initializes a table value. Tag inspection is cached per schema type.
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
	value.Field(layout.metaIndex).Set(reflect.ValueOf(meta))
	for _, field := range layout.columns {
		col := value.Field(field.index).Addr().Interface().(columnSetter)
		info := col.columnInfo()
		info.ident, info.handle = meta.meta.ident, meta.meta.handle
		col.setColumn(info)
	}
	return schema
}
