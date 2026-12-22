package deform

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"unique"
	"unsafe"

	"github.com/ecospec/go-deform/internal/ast"
)

var tableUIDSeq atomic.Uint64

func nextTableUID() uint64 { return tableUIDSeq.Add(1) }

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

func normalizeSource(s TableSource) TableSource {
	if s == nil {
		return nil
	}
	return s.tableSource()
}

type columnSetter interface {
	setColumn(columnMeta)
	setColumnMetaPtr(*columnMeta)
	columnInfo() columnMeta
	inferredPGType() string
}

type tableField struct {
	index  int
	offset uintptr
	info   columnMeta
}
type tableLayout struct {
	metaIndex  int
	metaOffset uintptr
	ident      ast.TableIdent
	columns    []tableField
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

// splitTagFlags splits comma-separated db tag flags while ignoring commas inside parentheses
// (e.g. "pk,type:numeric(38,18),default").
func splitTagFlags(flags string) ([]string, error) {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(flags); i++ {
		switch flags[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("unmatched ')' in db tag flags %q", flags)
			}
		case ',':
			if depth == 0 {
				parts = append(parts, flags[start:i])
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("unclosed '(' in db tag flags %q", flags)
	}
	parts = append(parts, flags[start:])
	return parts, nil
}

func validateSQLType(raw string) (string, error) {
	s, err := ast.ValidateSQLType(raw)
	if err != nil {
		return "", fmt.Errorf("deform: %v", err)
	}
	return s, nil
}

func inspectTable(typ reflect.Type) tableLayout {
	if typ.Kind() != reflect.Struct {
		panic("deform: NewTable requires a struct value")
	}
	layout := tableLayout{metaIndex: -1}
	seenCols := make(map[string]string)
	for field := range typ.Fields() {
		if field.Type == reflect.TypeFor[Meta]() {
			if !field.Anonymous || layout.metaIndex >= 0 {
				panic("deform: table requires one embedded Meta")
			}
			layout.metaIndex = field.Index[0]
			layout.metaOffset = field.Offset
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
		name, flags, hasFlags := strings.Cut(tag, ",")
		if strings.TrimSpace(name) == "" || strings.IndexByte(name, 0) >= 0 {
			panic(fmt.Sprintf("deform: column %s requires a valid name without NUL bytes", field.Name))
		}
		if prevField, dup := seenCols[name]; dup {
			panic(fmt.Sprintf("deform: duplicate db column name %q on fields %s and %s", name, prevField, field.Name))
		}
		seenCols[name] = field.Name
		info := columnMeta{
			name:           name,
			quotedDouble:   ast.QuoteIdent('"', name),
			quotedBacktick: ast.QuoteIdent('`', name),
			defaultPGType:  reflect.New(field.Type).Interface().(columnSetter).inferredPGType(),
		}
		if hasFlags {
			parsedFlags, err := splitTagFlags(flags)
			if err != nil {
				panic(fmt.Sprintf("deform: %v on %s", err, field.Name))
			}
			for _, flag := range parsedFlags {
				switch {
				case flag == "pk":
					info.pk = true
				case flag == "auto":
					info.auto = true
				case flag == "default":
					info.hasDefault = true
				case strings.HasPrefix(flag, "type:"):
					sqlType, err := validateSQLType(flag[len("type:"):])
					if err != nil {
						panic(fmt.Sprintf("deform: invalid db type on %s: %v", field.Name, err))
					}
					info.sqlType = sqlType
				default:
					panic(fmt.Sprintf("deform: invalid db flag %q on %s (valid flags: pk, auto, default, type:<sqltype>)", flag, field.Name))
				}
			}
		}
		if field.Type.Size() != unsafe.Sizeof((*columnMeta)(nil)) {
			panic(fmt.Sprintf("deform: unsupported column field layout on %s", field.Name))
		}
		layout.columns = append(layout.columns, tableField{index: field.Index[0], offset: field.Offset, info: info})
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
	ident := layout.ident
	ident.UID = nextTableUID()
	meta := newMeta(ident)
	value.Field(layout.metaIndex).Set(reflect.ValueOf(meta))
	metas := make([]columnMeta, len(layout.columns))
	for i, field := range layout.columns {
		metas[i] = field.info
		metas[i].ident, metas[i].handle = meta.meta.ident, meta.meta.handle
		value.Field(field.index).Addr().Interface().(columnSetter).setColumnMetaPtr(&metas[i])
	}
	return schema
}

const (
	rebindKindAlias    uint8 = 1
	rebindKindInSchema uint8 = 2
	maxRebindCacheSize       = 4096
)

type rebindKey struct {
	typ        reflect.Type
	baseHandle unique.Handle[ast.TableIdent]
	kind       uint8
	arg        string
}

var (
	rebindCacheMu   sync.RWMutex
	rebindCacheCur  = make(map[rebindKey]any, 64)
	rebindCachePrev map[rebindKey]any
)

// Alias clones a table and rebinds its columns to a non-empty alias.
func Alias[S TableSource](schema S, alias string) S {
	return rebindTable(schema, rebindKindAlias, alias)
}

// InSchema clones a table with an explicit schema, including an empty schema.
func InSchema[S TableSource](schema S, ns string) S {
	return rebindTable(schema, rebindKindInSchema, ns)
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

// rebindTable combines precompiled struct-offset rebinding (zero reflection on miss)
// with a bounded two-generation cache (O(1) insert, bounded eviction without O(N^2) copy).
func rebindTable[S TableSource](schema S, kind uint8, arg string) S {
	baseHandle := schema.TableHandle()
	if baseHandle == (unique.Handle[ast.TableIdent]{}) {
		panic("deform: initialize tables with NewTable before cloning")
	}
	key := rebindKey{typ: reflect.TypeFor[S](), baseHandle: baseHandle, kind: kind, arg: arg}
	rebindCacheMu.RLock()
	if cached, ok := rebindCacheCur[key]; ok {
		rebindCacheMu.RUnlock()
		return cached.(S)
	}
	if rebindCachePrev != nil {
		if cached, ok := rebindCachePrev[key]; ok {
			rebindCacheMu.RUnlock()
			return cached.(S)
		}
	}
	rebindCacheMu.RUnlock()

	rebound := buildReboundTable(schema, kind, arg)

	rebindCacheMu.Lock()
	if cached, ok := rebindCacheCur[key]; ok {
		rebindCacheMu.Unlock()
		return cached.(S)
	}
	if len(rebindCacheCur) >= maxRebindCacheSize {
		// Two-generation rotation: O(1) eviction caps memory and never pins unbounded dynamic tables forever.
		rebindCachePrev = rebindCacheCur
		rebindCacheCur = make(map[rebindKey]any, 64)
	}
	rebindCacheCur[key] = rebound
	rebindCacheMu.Unlock()
	return rebound
}

func buildReboundTable[S TableSource](schema S, kind uint8, arg string) S {
	layout := layoutFor[S]()
	basePtr := unsafe.Pointer(&schema)
	metaPtr := (*Meta)(unsafe.Add(basePtr, layout.metaOffset))
	meta := *metaPtr
	if meta.meta == nil || meta.meta.handle == (unique.Handle[ast.TableIdent]{}) {
		panic("deform: initialize tables with NewTable before cloning")
	}
	ident := meta.meta.ident
	var identErr error
	switch kind {
	case rebindKindAlias:
		ident.Alias = arg
		if strings.IndexByte(arg, 0) >= 0 {
			identErr = errNULIdentifier
		} else if strings.TrimSpace(arg) == "" {
			if arg != "" {
				identErr = errWhitespaceIdentifier
			} else {
				identErr = fmt.Errorf("deform: table alias must be nonempty")
			}
		}
	case rebindKindInSchema:
		ident.Schema = arg
		ident.SchemaExplicit = true
	}
	if identErr == nil {
		if err := validateOptionalIdent(ident.Schema); err != nil {
			identErr = err
		} else if err := validateOptionalIdent(ident.Name); err != nil {
			identErr = err
		} else if err := validateOptionalIdent(ident.Alias); err != nil {
			identErr = err
		}
	}
	meta = newMeta(ident)
	if identErr != nil {
		meta.meta.err = identErr
	}
	*metaPtr = meta
	metas := make([]columnMeta, len(layout.columns))
	for i, field := range layout.columns {
		slot := (**columnMeta)(unsafe.Add(basePtr, field.offset))
		if *slot != nil {
			metas[i] = **slot
		} else {
			metas[i] = field.info
		}
		metas[i].ident, metas[i].handle = meta.meta.ident, meta.meta.handle
		if identErr != nil {
			metas[i].override = errorNode{err: identErr}
		} else {
			metas[i].override = nil
		}
		*slot = &metas[i]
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
