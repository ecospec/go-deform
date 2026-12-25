package deform

import (
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/ecospec/go-deform/internal/ir"
)

// A definition belongs to a relation, not to a handle. DefineTable runs twice: once inside NewTable, which checks
// tags and handles and keeps only what depends on this table alone (required columns, which columns are generated
// or have a default), because package variables declared later are still zero; and once per copy of the relation,
// at the first use that needs an expression or a value of the definition.

// TableDef collects what DefineTable declares.
type TableDef struct {
	table *ir.Table
	owner *ir.Rel
	dbs   ir.Databases
}

func (d *TableDef) collected() *ir.Table {
	if d.table == nil {
		d.table = &ir.Table{}
	}
	return d.table
}

func (d *TableDef) databases() ir.Databases {
	if d.dbs == 0 {
		return ir.AllDatabases
	}
	return d.dbs
}

// add collects options, and the objects a satellite package has defined: pg.ExcludeWith, pg.DefinePolicy.
func (d *TableDef) add(cs ...ir.Clause) {
	t := d.collected()
	for _, c := range cs {
		c.DBs &= d.databases()
		if len(c.Objs) == 0 {
			t.Options = append(t.Options, c)
			continue
		}
		for _, o := range c.Objs {
			x, def := *o, *o.Own
			def.DBs &= c.DBs
			x.Own = &def
			t.Objects = append(t.Objects, &x)
		}
	}
}

// object starts a definition for a handle field or a string name. It never writes to the handle.
func (d *TableDef) object(h any, kind ir.ObjectKind) *ir.Object {
	o := &ir.Object{Kind: kind, Own: &ir.Def{DBs: d.databases()}}
	if x, ok := h.(handle); !ok {
		o.Name, o.Owner = reflect.ValueOf(h).String(), d.owner
	} else if src := x.IRObject(); ir.OpenObject(src) != nil {
		o.Name, o.Owner = ir.OpenObject(src).Name, ir.OpenObject(src).Owner
	}
	t := d.collected()
	t.Objects = append(t.Objects, o)
	return o
}

func (d *TableDef) def(h any, kind ir.ObjectKind) *ir.Def { return d.object(h, kind).Own }

type (
	tableDefiner interface{ DefineTable(*TableDef) }
	groupDefiner interface{ DefineGroup(*TableDef) }
)

// definition keeps a way to run DefineTable or DefineView of this copy, with its own columns and handles.
// Foreign-key verification against referenced tables must run strictly after this sync.OnceValue callback returns
// (never inside define) to avoid self-deadlock or AB/BA deadlock on cyclic foreign keys.
func definition(s any, rel *ir.Rel) func() *ir.Table {
	if _, ok := s.(tableDefiner); rel.Of == nil || !ok && rel.ID.Kind != ir.RelView && rel.ID.Kind != ir.RelMaterializedView {
		return nil
	}
	return sync.OnceValue(func() *ir.Table { return define(s, rel) })
}

func define(s any, rel *ir.Rel) *ir.Table {
	t := *rel.Of
	t.Required, t.Options, t.Objects = nil, slices.Clip(t.Options), slices.Clip(t.Objects)
	d := TableDef{table: &t, owner: rel}
	v := reflect.ValueOf(s)
	defineGroups(v, &d)
	if m, ok := s.(tableDefiner); ok {
		m.DefineTable(&d)
		return &t
	}
	// The result of DefineView carries the type of the view itself, so no interface can name it.
	if m := v.MethodByName("DefineView"); m.IsValid() {
		out := m.Call([]reflect.Value{reflect.ValueOf(&ViewDef{d})})
		t.Query = ir.OpenStmt(out[0].Interface().(Statement).IRStmt())
	}
	return &t
}

func defineGroups(v reflect.Value, d *TableDef) {
	for i := range v.NumField() {
		f := v.Field(i)
		if !v.Type().Field(i).Anonymous || f.Kind() != reflect.Struct {
			continue
		}
		if f.CanInterface() {
			if g, ok := f.Interface().(groupDefiner); ok {
				g.DefineGroup(d)
			}
		}
		defineGroups(f, d)
	}
}

func badDefinition(fn, format string, args ...any) error {
	return &reason{"deform: " + fn + ": " + fmt.Sprintf(format, args...), ErrDefinition}
}

// checkFields panics where reflection cannot bind a field or would silently leave out a definition.
func checkFields(fn string, t reflect.Type) {
	if f := hiddenField(t); f != "" {
		panic(badDefinition(fn, "%s: the field is not exported, so it cannot be bound; start its name with a capital letter", f))
	}
	checkMembers(fn, t)
	checkGroups(fn, t, false)
}

// checkMembers refuses the fields that eachField would pass over without a word: a struct embedded as a pointer, and a
// named field that is neither a column nor a handle, such as a column group that was given a field name.
func checkMembers(fn string, t reflect.Type) {
	if t == nil || t.Kind() != reflect.Struct {
		return
	}
	for i := range t.NumField() {
		f := t.Field(i)
		switch column, handle := member(f.Type); {
		case column || handle:
		case !f.Anonymous:
			panic(badDefinition(fn, "%s.%s: the field is neither a column nor a handle; declare a column as deform.Col, embed a column group without a field name", t.Name(), f.Name))
		case f.Type.Kind() == reflect.Pointer:
			panic(badDefinition(fn, "%s.%s: the struct is embedded as a pointer, so its columns cannot be bound; embed %s itself", t.Name(), f.Name, f.Name))
		case f.Type.PkgPath() != reflect.TypeFor[Meta]().PkgPath(): // the markers keep their relation in a field of their own
			checkMembers(fn, f.Type)
		}
	}
}

// hasOwnMethod distinguishes a method declared directly on t from one promoted from an embedded struct.
func hasOwnMethod(t reflect.Type, name string) bool {
	for _, typ := range []reflect.Type{t, reflect.PointerTo(t)} {
		m, ok := typ.MethodByName(name)
		if !ok || m.Func.Pointer() == 0 {
			continue
		}
		fn := runtime.FuncForPC(m.Func.Pointer())
		if fn == nil {
			continue
		}
		file, _ := fn.FileLine(m.Func.Pointer())
		if file != "<autogenerated>" {
			return true
		}
	}
	return false
}
func member(t reflect.Type) (column, handle bool) {
	p := reflect.PointerTo(t)
	column = p.Implements(reflect.TypeFor[nodeSetter]()) || t.Kind() == reflect.Slice && t.Elem().Implements(columnType)
	return column, p.Implements(reflect.TypeFor[objectSetter]())
}

// checkGroups looks the methods up by name: with a pointer receiver or another parameter type they compile, satisfy
// no interface, and would be skipped without a word.
func checkGroups(fn string, t reflect.Type, inGroup bool) {
	groups := 0
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.Anonymous || f.Type.Kind() != reflect.Struct || f.Type == reflect.TypeFor[Meta]() {
			continue
		}
		checkGroups(fn, f.Type, true)
		p := reflect.PointerTo(f.Type)
		if _, ok := p.MethodByName("DefineTable"); ok {
			panic(badDefinition(fn, "%s.%s: DefineTable of a column group is never called; rename it to DefineGroup", t.Name(), f.Name))
		}
		if _, ok := p.MethodByName("DefineGroup"); ok {
			groups++
			switch {
			case !f.Type.Implements(reflect.TypeFor[groupDefiner]()):
				panic(badDefinition(fn, "%s.%s: DefineGroup would never be called; declare it as func (g %s) DefineGroup(d *deform.TableDef)", t.Name(), f.Name, f.Name))
			case !f.IsExported():
				panic(badDefinition(fn, "%s.%s: DefineGroup of a type that is not exported cannot be called; start its name with a capital letter", t.Name(), f.Name))
			case inGroup: // the group around it has a promoted DefineGroup, and reflection cannot tell it from its own
				panic(badDefinition(fn, "%s.%s: a column group cannot embed another one that has DefineGroup; embed %s in the table itself", t.Name(), f.Name, f.Name))
			}
		}
	}
	if inGroup {
		return
	}
	if hasOwnMethod(t, "DefineGroup") {
		if groups == 1 {
			panic(badDefinition(fn, "%s declares DefineGroup while embedding a column group with DefineGroup; move the table's declarations into DefineTable", t.Name()))
		}
		panic(badDefinition(fn, "%s: DefineGroup of a table is never called; write the definitions in DefineTable", t.Name()))
	}
}

var hiddenFields sync.Map // reflect.Type -> string

// hiddenField finds a column, a slice of columns or a handle in a field that is not exported, whether or not it has a value.
// An embedded struct of an unexported type is fine: its exported fields can be bound.
func hiddenField(t reflect.Type) string {
	if name, ok := hiddenFields.Load(t); ok {
		return name.(string)
	}
	name := findHidden(t)
	hiddenFields.Store(t, name)
	return name
}

func findHidden(t reflect.Type) string {
	return findHiddenSeen(t, map[reflect.Type]bool{})
}

func findHiddenSeen(t reflect.Type, seen map[reflect.Type]bool) string {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct || seen[t] {
		return ""
	}
	seen[t] = true
	for i := range t.NumField() {
		f := t.Field(i)
		column, handle := member(f.Type)
		if !f.IsExported() && !f.Anonymous && (column || handle) {
			return t.Name() + "." + f.Name
		}
		if f.Anonymous && !column {
			if name := findHiddenSeen(f.Type, seen); name != "" {
				return name
			}
		}
	}
	return ""
}

// checkShapeMembers validates that a shape contains no named non-column/non-handle fields and no embedded pointers.
func checkShapeMembers(fn string, t reflect.Type, seen map[reflect.Type]bool) error {
	if t == nil || t.Kind() != reflect.Struct || seen[t] {
		return nil
	}
	seen[t] = true
	for i := range t.NumField() {
		f := t.Field(i)
		switch column, handle := member(f.Type); {
		case column || handle:
		case !f.Anonymous:
			return &reason{fmt.Sprintf("deform: %s: %s.%s is neither a column nor a handle; declare a column as deform.Col, embed a column group without a field name", fn, t.Name(), f.Name), ErrShape}
		case f.Type.Kind() == reflect.Pointer:
			return &reason{fmt.Sprintf("deform: %s: %s.%s is embedded as a pointer, so its columns cannot be bound; embed %s itself", fn, t.Name(), f.Name, f.Name), ErrShape}
		case f.Type.PkgPath() != reflect.TypeFor[Meta]().PkgPath():
			if err := checkShapeMembers(fn, f.Type, seen); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkShape is the same check for a shape, reported by ToSQL and not by a panic.
func checkShape(fn string, shape any) error {
	t := reflect.TypeOf(shape)
	if f := hiddenField(t); f != "" {
		return &reason{fmt.Sprintf("deform: %s: %s is not exported, so it is not a column; start its name with a capital letter", fn, f), ErrShape}
	}
	return checkShapeMembers(fn, t, map[reflect.Type]bool{})
}

func sameObjectNamespace(a, b ir.ObjectKind) bool {
	if a == b {
		return true
	}
	return (a == ir.ObjectUnique && b == ir.ObjectIndex) || (a == ir.ObjectIndex && b == ir.ObjectUnique)
}

func foreignColumnIn(rel *ir.Rel, n *ir.Node) *ir.Node {
	if n == nil || n.Op() == ir.OpSubquery {
		return nil
	}
	if n.Op() == ir.OpColumn {
		if n.Rel() == nil || !n.Rel().Same(rel) {
			return n
		}
		return nil
	}
	for i := range n.NumArgs() {
		if bad := foreignColumnIn(rel, n.ArgAt(i)); bad != nil {
			return bad
		}
	}
	return nil
}

// checkDefinition is the first run of DefineTable: it checks names, handles, and column ownership,
// and keeps what every SELECT, UPDATE and DELETE needs to know.
func checkDefinition(fn string, s any, rel *ir.Rel) {
	if _, ok := s.(tableDefiner); !ok {
		return
	}
	table := firstRun(fn, s, rel)
	var problems []string
	var foreign []string
	for i, x := range table.Objects {
		switch {
		case x.Owner == nil:
			problems = append(problems, rel.ID.Name+": a handle passed to DefineTable belongs to no table that NewTable has bound; use the handles of the receiver t")
		case x.Owner != rel:
			problems = append(problems, fmt.Sprintf("%s: the handle %q belongs to %s; use the handles of the receiver t", rel.ID.Name, x.Name, x.Owner.ID.Name))
		case slices.ContainsFunc(table.Objects[:i], func(y *ir.Object) bool {
			return y.Name == x.Name && sameObjectNamespace(y.Kind, x.Kind) && y.Own.DBs&x.Own.DBs != 0
		}):
			problems = append(problems, fmt.Sprintf("%s: %q is defined twice on the same database; remove one definition", rel.ID.Name, x.Name))
		}
		if x.Own == nil {
			continue
		}
		for _, k := range x.Own.Keys {
			if k == nil {
				foreign = append(foreign, fmt.Sprintf("%s: %q references an unbound column (or a table declared later); pass columns of the receiver t", rel.ID.Name, x.Name))
				continue
			}
			if bad := foreignColumnIn(rel, k); bad != nil {
				owner := ""
				if bad.Rel() != nil {
					owner = bad.Rel().ID.Name
				}
				foreign = append(foreign, fmt.Sprintf("%s: %q references column %q of %q, not %q; pass a column of %q", rel.ID.Name, x.Name, bad.Name(), owner, rel.ID.Name, rel.ID.Name))
			}
		}
		if x.Kind == ir.ObjectForeignKey {
			if len(x.Own.Refs) == 0 {
				problems = append(problems, fmt.Sprintf("%s: foreign key %q has no References(...); call .References(ParentTable.Col)", rel.ID.Name, x.Name))
			} else if len(x.Own.Refs) != len(x.Own.Keys) {
				problems = append(problems, fmt.Sprintf("%s: foreign key %q has %d local columns and %d referenced columns", rel.ID.Name, x.Name, len(x.Own.Keys), len(x.Own.Refs)))
			}
		}
		if (x.Kind == ir.ObjectCheck || x.Kind == ir.ObjectIndex || x.Kind == ir.ObjectExclude) && x.Own.Cond != nil {
			if bad := foreignColumnIn(rel, x.Own.Cond); bad != nil {
				owner := ""
				if bad.Rel() != nil {
					owner = bad.Rel().ID.Name
				}
				foreign = append(foreign, fmt.Sprintf("%s: %q references column %q of %q, not %q; pass a column of %q", rel.ID.Name, x.Name, bad.Name(), owner, rel.ID.Name, rel.ID.Name))
			}
		}
	}
	for _, opt := range table.Options {
		for _, n := range opt.Nodes {
			if bad := foreignColumnIn(rel, n); bad != nil {
				owner := ""
				if bad.Rel() != nil {
					owner = bad.Rel().ID.Name
				}
				foreign = append(foreign, fmt.Sprintf("%s: %s references column %q of %q, not %q; pass a column of %q", rel.ID.Name, opt.Phrase, bad.Name(), owner, rel.ID.Name, rel.ID.Name))
			}
		}
	}
	for _, req := range table.Required {
		if req.Rel == nil || !req.Rel.Same(rel) || !slices.ContainsFunc(rel.Of.Columns, func(c ir.Column) bool { return c.Name == req.Name }) {
			owner := ""
			if req.Rel != nil {
				owner = req.Rel.ID.Name
			}
			foreign = append(foreign, fmt.Sprintf("%s: Require references column %q of %q, not %q; pass a column of %q", rel.ID.Name, req.Name, owner, rel.ID.Name, rel.ID.Name))
		}
	}
	eachField(reflect.ValueOf(s), func(sf reflect.StructField, v any) {
		h, ok := v.(handle)
		if !ok {
			return
		}
		o := ir.OpenObject(h.IRObject())
		if o.Name == "" {
			problems = append(problems, rel.ID.Name+"."+sf.Name+": the handle has no name; add a name tag to the field")
			return
		}
		if !slices.ContainsFunc(table.Objects, func(x *ir.Object) bool { return x.Name == o.Name && x.Kind == o.Kind }) {
			line := "it"
			if sf.Type.PkgPath() == reflect.TypeFor[Check]().PkgPath() {
				line = fmt.Sprintf("d.%s(t.%s, …)", sf.Type.Name(), sf.Name)
			}
			problems = append(problems, fmt.Sprintf("%s.%s: the handle has no definition; write %s in DefineTable, or remove the field", rel.ID.Name, sf.Name, line))
		}
	})
	if len(foreign) > 0 {
		panic(&reason{"deform: " + fn + ": " + strings.Join(foreign, "\n\t"), ErrForeignColumn})
	}
	if len(problems) > 0 {
		panic(badDefinition(fn, "%s", strings.Join(problems, "\n\t")))
	}
	keepFirstRun(rel, table)
}

func keepFirstRun(rel *ir.Rel, table *ir.Table) {
	of := *rel.Of
	of.Required, of.Comment, of.Columns = slices.Clone(table.Required), slices.Clone(table.Comment), slices.Clone(of.Columns)
	for _, c := range table.Options {
		if len(c.Nodes) == 0 {
			continue
		}
		i := slices.IndexFunc(of.Columns, func(x ir.Column) bool { return x.Name == c.Nodes[0].Name() })
		if i < 0 {
			continue
		}
		switch c.Phrase {
		case "DEFAULT":
			of.Columns[i].HasDefault = true
			of.Columns[i].HasDefaultDBs |= c.DBs
		case "GENERATED ALWAYS AS":
			of.Columns[i].Generated = true
			of.Columns[i].GeneratedDBs |= c.DBs
		}
	}
	rel.Of = &of
}

func firstRun(fn string, s any, rel *ir.Rel) *ir.Table {
	defer func() {
		if e := recover(); e != nil {
			panic(badDefinition(fn, "%s: DefineTable panicked: %v; package variables declared later are still zero here, use the receiver t and do not read values out of other tables", rel.ID.Name, e))
		}
	}()
	return define(s, rel)
}
