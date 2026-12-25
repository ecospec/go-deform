package deform

import (
	"reflect"
	"strings"

	"github.com/ecospec/go-deform/internal/ir"
)

type (
	relSetter    interface{ setRel(*ir.Rel) }
	nodeSetter   interface{ setNode(*ir.Node) }
	objectSetter interface{ IRSetObject(ir.OpaqueObject) }
)

// eachField calls fn with every exported field of a struct and of the structs embedded in it.
// Addressable fields are passed as pointers, the rest as values.
func eachField(v reflect.Value, fn func(reflect.StructField, any)) {
	if v.Kind() == reflect.Interface {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return
	}
	for i := range v.NumField() {
		f, sf := v.Field(i), v.Type().Field(i)
		if f.CanInterface() {
			if f.CanAddr() {
				fn(sf, f.Addr().Interface())
			} else {
				fn(sf, f.Interface())
			}
		}
		if sf.Anonymous {
			eachField(f, fn)
		}
		if sf.IsExported() && f.Kind() == reflect.Slice && f.Type().Elem().Implements(columnType) {
			eachElem(f, fn)
		}
	}
}

var columnType = reflect.TypeFor[Column]()

// eachElem visits a slice of columns: output columns whose number is known only at run time.
func eachElem(s reflect.Value, fn func(reflect.StructField, any)) {
	if s.CanSet() {
		// The caller changes the elements, and the slice is shared with the value it was copied from.
		c := reflect.MakeSlice(s.Type(), s.Len(), s.Len())
		reflect.Copy(c, s)
		s.Set(c)
	}
	for i := range s.Len() {
		if e := s.Index(i); s.CanSet() {
			fn(reflect.StructField{}, e.Addr().Interface())
		} else {
			fn(reflect.StructField{}, e.Interface())
		}
	}
}

// declare gives a model its relation. The marker's own kind wins, except for temporary tables.
func declare[S any](fn string, model S, kind ir.RelKind) S {
	checkFields(fn, reflect.TypeOf(model))
	table := &ir.Table{}
	rel := &ir.Rel{Of: table}
	marker, _ := any(model).(interface{ IRRelKind() ir.RelKind })
	if marker != nil && kind != ir.RelTempTable {
		kind = marker.IRRelKind()
	}
	rel.ID.Kind = kind
	readTags(reflect.TypeOf(model), &rel.ID)
	if kind == ir.RelExternal && rel.ID.Schema != "" {
		rel.ID.SchemaFrom = ir.SchemaFixed
	}
	table.Name = rel.ID.Name
	seenCols := map[string]string{}
	eachField(reflect.ValueOf(model), func(sf reflect.StructField, v any) {
		if _, ok := v.(Column); ok {
			c := columnFromTag(fn, sf)
			_, c.Nullable = v.(NullableCol)
			if sf.Name != "" {
				if prev, dup := seenCols[c.Name]; dup {
					panic(badDefinition(fn, "%s: duplicate db column name %q on fields %s and %s", table.Name, c.Name, prev, sf.Name))
				}
				seenCols[c.Name] = sf.Name
			}
			table.Columns = append(table.Columns, c)
		}
	})
	bound := rebind(model, rel)
	if rel.Of != nil {
		// Copy resolved TypeRecord/Kind from bound column nodes onto table.Columns so DDL emits exact SQL types.
		idx := 0
		eachField(reflect.ValueOf(bound), func(_ reflect.StructField, v any) {
			col, ok := v.(Column)
			if !ok {
				return
			}
			if idx < len(rel.Of.Columns) && rel.Of.Columns[idx].Type == nil {
				if n := ir.NodeOf(col); n != nil {
					if n.Kind() == ir.KindJSON {
						rel.Of.Columns[idx].Type = jsonColType
					} else if n.Type() != nil {
						rel.Of.Columns[idx].Type = n.Type()
					}
				}
			}
			idx++
		})
	}
	checkDefinition(fn, bound, rel)
	return bound
}

func readTags(t reflect.Type, id *ir.RelID) {
	if t == nil || t.Kind() != reflect.Struct {
		return
	}
	var seenName, seenSchema bool
	for i := range t.NumField() {
		f := t.Field(i)
		for _, key := range []string{"table", "view"} {
			if name := f.Tag.Get(key); name != "" {
				if seenName {
					panic(badDefinition(key, "%s.%s: duplicate %s tag (%q and %q)", t.Name(), f.Name, key, id.Name, name))
				}
				id.Name, seenName = name, true
			}
		}
		if schema := f.Tag.Get("schema"); schema != "" {
			if seenSchema {
				panic(badDefinition("schema", "%s.%s: duplicate schema tag (%q and %q)", t.Name(), f.Name, id.Schema, schema))
			}
			id.Schema, id.SchemaFrom, seenSchema = schema, ir.SchemaTag, true
		}
		if f.Anonymous && id.Name == "" {
			readTags(f.Type, id)
		}
	}
}

// splitTagFlags splits comma-separated db tag flags while ignoring commas inside parentheses
// (e.g. "pk,type:numeric(12,2),default").
func splitTagFlags(flags string) ([]string, error) {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(flags); i++ {
		switch flags[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return nil, &reason{"unmatched ')' in db tag flags " + flags, ErrDefinition}
			}
		case ',':
			if depth == 0 {
				parts = append(parts, flags[start:i])
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return nil, &reason{"unclosed '(' in db tag flags " + flags, ErrDefinition}
	}
	parts = append(parts, flags[start:])
	return parts, nil
}

// applyTagSQLType applies type:, pg:, mysql: and sqlite: overrides from a column's db tag flags.
func applyTagSQLType(st *SQLType, rest string) {
	if rest == "" {
		return
	}
	opts, err := splitTagFlags(rest)
	if err != nil {
		return
	}
	for _, opt := range opts {
		opt = strings.TrimSpace(opt)
		switch {
		case strings.HasPrefix(opt, "type:"):
			v := strings.TrimSpace(opt[len("type:"):])
			if v != "" {
				st.PostgreSQL, st.MySQL, st.SQLite = v, v, v
				if strings.EqualFold(v, "date") {
					st.SQLite = "TEXT"
				}
			}
		case strings.HasPrefix(opt, "pg:"):
			st.PostgreSQL = strings.TrimSpace(opt[len("pg:"):])
		case strings.HasPrefix(opt, "mysql:"):
			st.MySQL = strings.TrimSpace(opt[len("mysql:"):])
		case strings.HasPrefix(opt, "sqlite:"):
			st.SQLite = strings.TrimSpace(opt[len("sqlite:"):])
		}
	}
}

func columnDateDBs(rest string) ir.Databases {
	if rest == "" {
		return 0
	}
	opts, err := splitTagFlags(rest)
	if err != nil {
		return 0
	}
	var dbs ir.Databases
	for _, opt := range opts {
		opt = strings.TrimSpace(opt)
		switch {
		case strings.HasPrefix(opt, "type:"):
			if strings.EqualFold(strings.TrimSpace(opt[len("type:"):]), "date") {
				dbs = ir.AllDatabases
			} else {
				dbs = 0
			}
		case strings.HasPrefix(opt, "pg:"):
			if strings.EqualFold(strings.TrimSpace(opt[len("pg:"):]), "date") {
				dbs |= ir.PostgreSQL
			} else {
				dbs &^= ir.PostgreSQL
			}
		case strings.HasPrefix(opt, "mysql:"):
			if strings.EqualFold(strings.TrimSpace(opt[len("mysql:"):]), "date") {
				dbs |= ir.MySQL
			} else {
				dbs &^= ir.MySQL
			}
		case strings.HasPrefix(opt, "sqlite:"):
			if strings.EqualFold(strings.TrimSpace(opt[len("sqlite:"):]), "date") {
				dbs |= ir.SQLite
			} else {
				dbs &^= ir.SQLite
			}
		}
	}
	return dbs
}

func columnFromTag(fn string, f reflect.StructField) ir.Column {
	name, rest, _ := strings.Cut(f.Tag.Get("db"), ",")
	if name == "" {
		name = f.Name
	}
	c := ir.Column{Name: name, Field: f.Name, Tag: rest}
	if rest == "" {
		return c
	}
	opts, err := splitTagFlags(rest)
	if err != nil {
		panic(badDefinition(fn, "%s: %v", f.Name, err))
	}
	for _, opt := range opts {
		switch opt = strings.TrimSpace(opt); {
		case opt == "pk":
			c.PrimaryKey = true
		case opt == "auto":
			c.Auto = true
		case strings.HasPrefix(opt, "mark:"):
			c.Marks = append(c.Marks, opt[len("mark:"):])
		}
	}
	c.DateDBs = columnDateDBs(rest)
	if c.DateDBs == ir.AllDatabases {
		c.Type = ir.DateType
	}
	return c
}

// rebind copies s and points its marker, columns and handles at rel.
func rebind[S any](s S, rel *ir.Rel) S {
	v := reflect.ValueOf(&s).Elem()
	if v.Kind() == reflect.Interface && !v.IsNil() {
		c := reflect.New(v.Elem().Type()).Elem()
		c.Set(v.Elem())
		repoint(c, rel)
		v.Set(c)
	} else {
		repoint(v, rel)
	}
	rel.Defined = definition(s, rel)
	return s
}

// bindShapeColumns binds any zero-value column fields of a Derived shape from their db tags while
// preserving any fields the caller already populated (e.g. table columns). Bound tables/views are returned as-is.
func bindShapeColumns[S Source](s S) S {
	if rel := ir.OpenRel(s.IRRel()); rel != nil && rel.ID.Kind != ir.RelDerived {
		return s
	}
	r := &ir.Rel{ID: ir.RelID{Kind: ir.RelDerived}}
	v := reflect.ValueOf(&s).Elem()
	if v.Kind() == reflect.Interface && !v.IsNil() {
		c := reflect.New(v.Elem().Type()).Elem()
		c.Set(v.Elem())
		repointUnbound(c, r)
		v.Set(c)
	} else {
		repointUnbound(v, r)
	}
	return s
}

func repointUnbound(v reflect.Value, rel *ir.Rel) {
	eachField(v, func(sf reflect.StructField, p any) {
		switch x := p.(type) {
		case nodeSetter:
			oldVal := reflect.ValueOf(p).Elem().Interface()
			if e, ok := oldVal.(Node); ok && ir.NodeOf(e) != nil {
				return
			}
			x.setNode(columnNode(sf, oldVal, rel))
		case relSetter:
			x.setRel(rel)
		}
	})
}

// shaped gives a shape its relation and keeps the error of a field that reflection cannot reach.
func shaped[S any](fn string, shape S, rel *ir.Rel) S {
	rel.Err = checkShape(fn, shape)
	return rebind(shape, rel)
}

func repoint(v reflect.Value, rel *ir.Rel) {
	if n, ok := v.Addr().Interface().(nodeSetter); ok {
		n.setNode(columnNode(reflect.StructField{}, v.Interface(), rel))
		return
	}
	eachField(v, func(sf reflect.StructField, p any) {
		switch x := p.(type) {
		case nodeSetter:
			x.setNode(columnNode(sf, reflect.ValueOf(p).Elem().Interface(), rel))
		case objectSetter:
			x.IRSetObject(ir.SealObject(handleObject(sf, p, rel)))
		case relSetter:
			x.setRel(rel)
		}
	})
}

// columnName is the output name of a field: its tag, else the name of the expression, else the field name.
func columnName(sf reflect.StructField, value any) string {
	if name, _, _ := strings.Cut(sf.Tag.Get("db"), ","); name != "" {
		return name
	}
	if e, ok := value.(Node); ok {
		if n := ir.NodeOf(e); n != nil && n.Name() != "" {
			return n.Name()
		}
	}
	return sf.Name
}

func columnNode(sf reflect.StructField, old any, rel *ir.Rel) *ir.Node {
	name := columnName(sf, old)
	n := ir.NewNode(ir.OpColumn, ir.NullNever)
	n.SetRel(rel)
	n.SetName(name)
	if _, rest, ok := strings.Cut(sf.Tag.Get("db"), ","); ok && columnDateDBs(rest) == ir.AllDatabases {
		n.SetType(ir.DateType)
	}
	return n
}

// physicalObjectName expands {table} or replaces a leading <oldTable>_ prefix with <newTable>_
// for InTable copies and partitions.
func physicalObjectName(name, oldTable, newTable string) string {
	if newTable == "" || name == "" {
		return name
	}
	if strings.Contains(name, "{table}") {
		return strings.ReplaceAll(name, "{table}", newTable)
	}
	if oldTable != "" && oldTable != newTable && strings.HasPrefix(name, oldTable+"_") {
		return newTable + name[len(oldTable):]
	}
	return name
}

func handleObject(sf reflect.StructField, p any, rel *ir.Rel) *ir.Object {
	if h, ok := p.(handle); ok && ir.OpenObject(h.IRObject()) != nil {
		o := *ir.OpenObject(h.IRObject())
		oldTable := ""
		if o.Owner != nil {
			oldTable = o.Owner.ID.Name
		}
		if oldTable == "" && rel.Of != nil {
			oldTable = rel.Of.Name
		}
		o.Name = physicalObjectName(o.Name, oldTable, rel.ID.Name)
		o.Owner, o.Own = rel, nil
		return &o
	}
	return &ir.Object{Name: physicalObjectName(sf.Tag.Get("name"), "", rel.ID.Name), Owner: rel}
}

// pseudo points a column or a table at a row the server provides: excluded, OLD, NEW.
func pseudo[C any](c C, kind ir.RelKind) C {
	rel := &ir.Rel{ID: ir.RelID{Kind: kind}}
	switch x := any(c).(type) {
	case Source:
		rel.Of = relOf(x).Of
	case Node:
		if n := ir.NodeOf(x); n != nil && n.Rel() != nil {
			rel.Of = n.Rel().Of
		}
	}
	return rebind(c, rel)
}

func relObject(kind ir.ObjectKind, rel *ir.Rel) *ir.Object {
	o := &ir.Object{Kind: kind, Owner: rel}
	if rel != nil {
		o.Name = rel.ID.Name
	}
	return o
}

func relKindName(k ir.RelKind) string {
	switch k {
	case ir.RelTable:
		return "table"
	case ir.RelTempTable:
		return "temporary table"
	case ir.RelView:
		return "view"
	case ir.RelMaterializedView:
		return "materialized view"
	case ir.RelVirtualTable:
		return "virtual table"
	case ir.RelExternal:
		return "external"
	}
	return "derived"
}
