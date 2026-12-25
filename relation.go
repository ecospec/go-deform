package deform

import (
	"iter"
	"reflect"
	"slices"

	"github.com/ecospec/go-deform/internal/ir"
)

// Node is anything that can stand inside a statement: column, expression, condition, order term.
type Node = ir.Expr

// Source is a relation that can be read: FROM, JOIN and USING take it.
type Source interface {
	IRRel() ir.OpaqueRel
	nameQueriesWithAs()
}

// Target is a relation that can be written: INSERT, UPDATE, DELETE and MERGE take it.
type Target interface {
	Source
	target()
}

// Table is a relation whose structure can be changed: CREATE, ALTER, DROP and TRUNCATE take it.
type Table interface {
	Target
	table()
}

// Shape is a struct that embeds Derived; only a Shape can be named and used as a relation.
type Shape interface {
	Source
	shape_embedDerived()
}

// shapeOf makes As compile only when T itself is a Shape. It lists only the unexported method:
// the compiler reports the first missing method, and exported names sort first.
type shapeOf[T any] interface {
	*T
	shape_embedDerived()
}

// columnStruct is what Cols takes and shapeStruct what Recursive, FuncTable and ReturningAs take. Each lists one
// unexported method, so the compiler prints that name for a struct that embeds nothing.
type (
	columnStruct interface{ columns_embedDerived() }
	shapeStruct  interface{ shape_embedDerived() }
)

// derivedIsReadOnly is in the signature of the methods that hide an embedded model's method of the
// same name. The compiler prints it when a derived table is written or altered.
type derivedIsReadOnly struct{}

// Meta marks a struct as a table; tag `table:"name"`, optionally `schema:"name"`.
type Meta struct{ rel *ir.Rel }

// IRRel is the bridge to the internal relation.
func (m Meta) IRRel() ir.OpaqueRel { return ir.SealRel(m.rel) }

// IRRelKind says which kind of relation the marker declares.
func (Meta) IRRelKind() ir.RelKind { return ir.RelTable }

// IRTableRef lets a table be dropped and renamed.
func (m Meta) IRTableRef() ir.OpaqueObject { return ir.SealObject(relObject(ir.ObjectTable, m.rel)) }

// IRGrantObject lets a table stand in GRANT ... ON.
func (m Meta) IRGrantObject() ir.OpaqueObject { return ir.SealObject(relObject(ir.ObjectTable, m.rel)) }

// DefineTable defines nothing; a model declares its own method to add defaults, checks and indexes.
func (Meta) DefineTable(d *TableDef) {}

func (m *Meta) setRel(r *ir.Rel)   { m.rel = r }
func (Meta) nameQueriesWithAs()    {}
func (Meta) columns_embedDerived() {}
func (Meta) target()               {}
func (Meta) table()                {}
func (Meta) bind()                 {}

// View marks a struct as a read-only view; tag `view:"name"`.
type View struct{ rel *ir.Rel }

// IRRel is the bridge to the internal relation.
func (v View) IRRel() ir.OpaqueRel { return ir.SealRel(v.rel) }

// IRRelKind says which kind of relation the marker declares.
func (View) IRRelKind() ir.RelKind { return ir.RelView }

// IRViewRef lets a view be created, dropped and renamed.
func (v View) IRViewRef() ir.OpaqueObject { return ir.SealObject(relObject(ir.ObjectView, v.rel)) }

// IRGrantObject lets a view stand in GRANT ... ON.
func (v View) IRGrantObject() ir.OpaqueObject { return ir.SealObject(relObject(ir.ObjectView, v.rel)) }

func (v *View) setRel(r *ir.Rel)   { v.rel = r }
func (View) nameQueriesWithAs()    {}
func (View) columns_embedDerived() {}
func (View) bind()                 {}

// UpdatableView marks a struct as a view that INSERT, UPDATE and DELETE accept. On SQLite such a view needs an
// INSTEAD OF trigger, and RETURNING gives values that were not stored; a virtual table has the same flaw. So there
// neither takes Returning. The result of a write into a view returns an error from RowsAffected and LastInsertId on
// SQLite, where the driver answers 0 and an earlier number; the write itself is done. On MySQL LastInsertId is right, also
// when the view leaves out the AUTO_INCREMENT column.
type UpdatableView struct{ View }

func (UpdatableView) target() {}

// External marks a read-only relation this program does not create; its schema is fixed. Tags as Meta.
type External struct{ rel *ir.Rel }

// IRRel is the bridge to the internal relation.
func (x External) IRRel() ir.OpaqueRel { return ir.SealRel(x.rel) }

// IRRelKind says which kind of relation the marker declares.
func (External) IRRelKind() ir.RelKind { return ir.RelExternal }

// IRGrantObject lets the relation stand in GRANT ... ON.
func (x External) IRGrantObject() ir.OpaqueObject {
	return ir.SealObject(relObject(ir.ObjectTable, x.rel))
}

func (x *External) setRel(r *ir.Rel)   { x.rel = r }
func (External) nameQueriesWithAs()    {}
func (External) columns_embedDerived() {}
func (External) bind()                 {}

// Derived marks the output columns of a derived table, CTE, RETURNING or table function.
// It hides the write and DDL methods of a model embedded next to it.
type Derived struct{ rel *ir.Rel }

// IRRel is the bridge to the internal relation.
func (d Derived) IRRel() ir.OpaqueRel { return ir.SealRel(d.rel) }

// IRRelKind says which kind of relation the marker declares.
func (Derived) IRRelKind() ir.RelKind { return ir.RelDerived }

// IRTableRef hides the method of an embedded model.
func (Derived) IRTableRef(derivedIsReadOnly) {}

// IRViewRef hides the method of an embedded view.
func (Derived) IRViewRef(derivedIsReadOnly) {}

// IRGrantObject hides the method of an embedded model.
func (Derived) IRGrantObject(derivedIsReadOnly) {}

// DefineTable hides the method of an embedded model.
func (Derived) DefineTable(derivedIsReadOnly) {}

func (d *Derived) setRel(r *ir.Rel)      { d.rel = r }
func (Derived) nameQueriesWithAs()       {}
func (Derived) columns_embedDerived()    {}
func (Derived) shape_embedDerived()      {}
func (Derived) target(derivedIsReadOnly) {}
func (Derived) table(derivedIsReadOnly)  {}
func (Derived) bind()                    {}

// Model is a struct NewTable accepts.
type Model interface {
	Table
	DefineTable(d *TableDef)
}

// ViewModel is a struct NewView accepts; DefineView returns the query of CREATE VIEW ... AS.
type ViewModel[S any] interface {
	Source
	DefineView(d *ViewDef) *SelectQuery[S]
}

// Bindable is a relation or a column.
type Bindable interface{ bind() }

// NewTable binds the columns and handles of a model to the table named in its tag.
func NewTable[S Model](model S) S { return declare("NewTable", model, ir.RelTable) }

// NewTempTable binds a model to a table created with CREATE TEMPORARY TABLE.
func NewTempTable[S Model](model S) S { return declare("NewTempTable", model, ir.RelTempTable) }

// TempLike gives a temporary table with the structure of t and another name.
func TempLike[S Table](t S, name string) S {
	r := relOf(t)
	r.ID = ir.RelID{Kind: ir.RelTempTable, Name: name}
	return rebind(t, &r)
}

// NewView binds a model to the view named in its tag.
func NewView[S ViewModel[S]](model S) S { return declare("NewView", model, ir.RelView) }

// NewExternal binds a struct to an existing relation; WithSchema never replaces its schema.
func NewExternal[S Source](model S) S { return declare("NewExternal", model, ir.RelExternal) }

// NewShape binds any zero-value column fields of a Derived shape from their db tags while preserving
// any fields already populated (such as table columns for column-type inheritance). Use it when
// passing an ad-hoc Derived shape to Values or ValuesSeq.
func NewShape[S Shape](shape S) S {
	if err := checkShape("NewShape", shape); err != nil {
		panic(err)
	}
	return bindShapeColumns(shape)
}

// Alias writes s AS alias; the returned columns are qualified with the alias. A subquery that reads a table of
// the outer statement again needs one if a single condition reads columns of that table twice, also inside a function:
// without it both mean the inner table, and ToSQL reports ErrAmbiguousResult. So does an alias, or a name given with
// As, that hides a relation of the outer statement from a subquery that reads a column of it: the server takes the
// nearest relation of that name.
func Alias[S Source](s S, alias string) S {
	r := relOf(s)
	r.Alias = alias
	return rebind(s, &r)
}

// InSchema writes schema.name for this reference of s.
func InSchema[S Source](s S, schema string) S {
	r := relOf(s)
	r.ID.Schema, r.ID.SchemaFrom = schema, ir.SchemaCode
	return rebind(s, &r)
}

// InTable gives a table with the structure of t and another physical name. Constraints, indexes and triggers take
// the new name where their name has {table} or starts with the old name and an underscore; creating one that has
// neither is ErrDefinition.
func InTable[S Table](t S, table string) S {
	r := relOf(t)
	r.ID.Name = table
	return rebind(t, &r)
}

// Excluded writes excluded.c for a column, or gives the whole excluded row of a table. MySQL names the row _excluded,
// and writes VALUES(c) when the rows come from a query. The INSERT must give the column a value every time, see
// SetExcluded.
func Excluded[C Bindable](c C) C { return pseudo(c, ir.RelExcluded) }

// OldRow gives the OLD row of a trigger or RETURNING.
func OldRow[S Target](t S) S { return pseudo(t, ir.RelOld) }

// NewRow gives the NEW row of a trigger or RETURNING.
func NewRow[S Target](t S) S { return pseudo(t, ir.RelNew) }

// Only writes ONLY s, leaving out child tables and partitions.
func Only[S Source](s S) S {
	return IRModifySource(s, ir.SealModifier(ir.Modifier{DBs: ir.PostgreSQL, Phrase: "ONLY"}))
}

// SampleMethod is a TABLESAMPLE method.
type SampleMethod string

const (
	// SampleSystem writes TABLESAMPLE SYSTEM.
	SampleSystem SampleMethod = "SYSTEM"
	// SampleBernoulli writes TABLESAMPLE BERNOULLI.
	SampleBernoulli SampleMethod = "BERNOULLI"
)

// TableSample writes s TABLESAMPLE method (percent) REPEATABLE (seed).
func TableSample[S Source](s S, method SampleMethod, percent float64, repeatable ...float64) S {
	m := ir.Modifier{DBs: ir.PostgreSQL, Phrase: "TABLESAMPLE " + string(method), Nodes: []*ir.Node{ir.Literal(percent)}}
	for _, seed := range repeatable {
		m.Nodes = append(m.Nodes, ir.Literal(seed))
	}
	return IRModifySource(s, ir.SealModifier(m))
}

// relation is a Source without columns: the result of Materialized, CTE, SearchDepthFirst and Cycle.
type relation struct{ rel *ir.Rel }

// relOf copies the relation of s. A model that NewTable has not bound yet gives a relation without a name:
// NewTable runs DefineTable once while package variables declared later are still zero. No other function
// may read *s.IRRel(). A relation without a name in a statement is ErrDefinition in ToSQL.
func relOf(s Source) ir.Rel {
	if r := ir.OpenRel(s.IRRel()); r != nil {
		return *r
	}
	return ir.Rel{}
}

func (r relation) IRRel() ir.OpaqueRel { return ir.SealRel(r.rel) }
func (relation) nameQueriesWithAs()    {}

func modified(s Source, phrase string, nodes ...*ir.Node) Source {
	r := relOf(s)
	return relation{r.With(ir.Modifier{DBs: ir.AllDatabases, Phrase: phrase, Nodes: nodes})}
}

// Recursive writes WITH RECURSIVE name AS (...); fn gets the relation itself and returns anchor UNION ALL step.
func Recursive[S shapeStruct](name string, fn func(self S) *SelectQuery[S]) S {
	var shape S
	// Body is there before fn runs, so an alias taken inside fn has the same body.
	rel := &ir.Rel{ID: ir.RelID{Kind: ir.RelDerived, Name: name, Body: &ir.Stmt{}}}
	self := shaped("Recursive", shape, rel)
	*rel.ID.Body = *ir.OpenStmt(fn(self).IRStmt())
	return self
}

// Materialized writes name AS MATERIALIZED (...) inside With.
func Materialized(s Source) Source { return modified(s, "MATERIALIZED") }

// NotMaterialized writes name AS NOT MATERIALIZED (...) inside With.
func NotMaterialized(s Source) Source { return modified(s, "NOT MATERIALIZED") }

// CTE writes name AS (stmt) inside With, for a write statement without RETURNING.
func CTE(name string, stmt Statement) Source {
	return relation{&ir.Rel{ID: ir.RelID{Kind: ir.RelDerived, Name: name, Body: ir.OpenStmt(stmt.IRStmt())}}}
}

// SearchDepthFirst writes SEARCH DEPTH FIRST BY by SET seq after a recursive CTE. seq is a field of the shape that
// both queries leave without a value; any other field without a value is ErrShape.
func SearchDepthFirst(r Source, seq Column, by ...Column) Source {
	return modified(r, "SEARCH DEPTH FIRST", prepend(ir.NodeOf(seq), ir.NodesOf(by...))...)
}

// SearchBreadthFirst writes SEARCH BREADTH FIRST BY by SET seq after a recursive CTE.
func SearchBreadthFirst(r Source, seq Column, by ...Column) Source {
	return modified(r, "SEARCH BREADTH FIRST", prepend(ir.NodeOf(seq), ir.NodesOf(by...))...)
}

// Cycle writes CYCLE cols SET mark USING path after a recursive CTE. mark and path are left without a value, like
// the seq of SearchDepthFirst.
func Cycle(r Source, mark, path Column, cols ...Column) Source {
	return modified(r, "CYCLE", append([]*ir.Node{ir.NodeOf(mark), ir.NodeOf(path)}, ir.NodesOf(cols...)...)...)
}

// FuncTable writes call AS name (columns), for a function that returns rows.
func FuncTable[S shapeStruct](name string, shape S, call Node) S {
	return shaped("FuncTable", shape, &ir.Rel{
		ID:   ir.RelID{Kind: ir.RelFuncTable, Name: name, Call: ir.NodeOf(call)},
		Outs: outputs(shape),
	})
}

// RowSet is a set of rows from Go data: INSERT ... VALUES, a derived table, or a bulk load.
type RowSet[S any] struct {
	rows  *ir.RowSet
	shape S
}

// AnyRowSet is a RowSet of any shape.
type AnyRowSet interface{ IRRowSet() ir.OpaqueRowSet }

// Values gives one row per item; fn writes the columns of a row. shape is a table (from NewTable),
// or a Derived shape bound with NewShape (or whose fields are populated with table columns / Field).
// Named with As, a cell that the server would read as text or as a number of another kind gets a CAST with the type
// of its Go value: PostgreSQL in the first row, MySQL in every row, SQLite where the columns get their names. On
// PostgreSQL a field that is a column takes the declared type of the column instead, without length or precision.
// A time.Time in a field that is a date column is written as the day only; in a field made with Field it follows the
// rule for times of List. A named row set has no DEFAULT on any database: SetDefault and SetOrDefault in fn are then
// ErrUnsupportedByDialect, whatever the values; give every row a value with Set, or split the rows into two batches.
func Values[S Source, E any](shape S, items []E, fn func(E, *RowWriter)) *RowSet[S] {
	return rowSet(shape, slices.Values(items), fn)
}

// ValuesSeq gives one row per item of a sequence, for pg.CopyFrom only: the rows are read once, while the
// statement is sent, and sending it again is ErrStmtClosed. Exec always calls defer stop() to release the iter.Pull
// goroutine; if ToSQL was called without a subsequent Exec, call Close on the RowSet to release it. Anywhere else
// ToSQL reports ErrShape; collect the sequence with slices.Collect and use Values.
func ValuesSeq[S Source, E any](shape S, items iter.Seq[E], fn func(E, *RowWriter)) *RowSet[S] {
	r := rowSet(shape, items, fn)
	r.rows.Once = true
	return r
}

// Close releases iterator resources created by ValuesSeq (such as an iter.Pull goroutine) when ToSQL was called
// without a subsequent Exec. Safe to call on nil or more than once.
func (r *RowSet[S]) Close() {
	if r != nil {
		r.rows.Close()
	}
}

func rowSet[S Source, E any](shape S, items iter.Seq[E], fn func(E, *RowWriter)) *RowSet[S] {
	hidden := checkShape("Values", shape)
	bound := bindShapeColumns(shape)
	rows := func(yield func([]ir.Assign, error) bool) {
		if hidden != nil {
			yield(nil, hidden)
			return
		}
		for item := range items {
			w := &RowWriter{}
			fn(item, w)
			if !yield(w.sets, w.err) {
				return
			}
		}
	}
	return &RowSet[S]{rows: &ir.RowSet{Shape: ir.OpenRel(bound.IRRel()), Rows: rows}, shape: bound}
}

// As names the rows, so they can stand in FROM like a table.
func (r *RowSet[S]) As[D shapeOf[S]](name string) S {
	return rebind(r.shape, &ir.Rel{ID: ir.RelID{Kind: ir.RelRowSource, Name: name, Rows: r.rows}})
}

// IRRowSet is the bridge to the internal row set.
func (r *RowSet[S]) IRRowSet() ir.OpaqueRowSet { return ir.SealRowSet(r.rows) }

// IRSpread returns the same rows written another way, e.g. as one array per column.
func (r *RowSet[S]) IRSpread(how ir.Spread) *RowSet[S] {
	rows := *r.rows
	rows.Spread = how
	return &RowSet[S]{rows: &rows, shape: r.shape}
}

// ListOf is the shape of List: the value and its position, starting at 1.
type ListOf[T any] struct {
	Derived
	Value Col[T]     `db:"value"`
	Ord   Col[int64] `db:"ord"`
}

// List writes a slice as rows from a single parameter, so the SQL text does not depend on its length. A decimal is
// DECIMAL(65,30) in JSON_TABLE and CAST(value AS NUMERIC) on SQLite, never the precision of a column; one that does
// not fit is ErrOperandType. Elements are encoded like a single parameter, not as encoding/json does it: on MySQL and
// SQLite bytes are hexadecimal inside UNHEX.
//
// On MySQL a time is the wall clock in the location configured via mysql.WithLocation (default time.UTC), like a single
// parameter. Do not use List for times when the DSN sets timeTruncate, or when sql_mode has TIME_TRUNCATE_FRACTIONAL:
// a parameter is then cut or rounded in another way, and the library cannot see the setting.
//
// Do not compare a TIME column of MySQL with a List, or with a field of Values: rows are missed. Use In with text. The
// library reports a List or Values as ErrUnsupportedByDialect where the tag of the column has the type time; a string
// column without a type in its tag or an expression that is a TIME is not reported.
//
// A uuid.UUID on MySQL and SQLite, and a time under sqlite.WithPreserveTimeArg, could not match and are ErrOperandType.
//
// A time.Time is a point in time. Where it meets a date, or a timestamp of PostgreSQL, it is ErrOperandType: next to a
// column or an expression of that type, as the output of a query in In, assigned with SetExpr. For days use In, or
// Values with the field set to the date column; both write the day of the value itself, while fn.Date(k.Value) is
// the day in UTC on SQLite, in the time zone of the session on PostgreSQL and in loc on MySQL.
func List[T any](name string, items []T) ListOf[T] {
	rows := func(yield func([]ir.Assign, error) bool) {
		for i, item := range items {
			if !yield([]ir.Assign{{Src: ir.Param(item)}, {Src: ir.Param(int64(i + 1))}}, nil) {
				return
			}
		}
	}
	return rebind(ListOf[T]{}, &ir.Rel{
		ID: ir.RelID{Kind: ir.RelRowSource, Name: name, Rows: &ir.RowSet{Rows: rows, Spread: ir.SpreadList}},
	})
}

// RelationInfo describes a relation; it can be encoded as JSON.
type RelationInfo struct {
	Kind        string
	Schema      string
	Name        string
	Columns     []ColumnInfo
	PrimaryKey  []string
	Constraints []ConstraintInfo
	Indexes     []IndexInfo
}

// ConstraintInfo describes one constraint.
type ConstraintInfo struct {
	Kind       string
	Name       string
	Columns    []string
	References []string // "table.column", in the order of Columns
	OnDelete   RefAction
	OnUpdate   RefAction
	Databases  Databases // where this definition applies
}

// IndexInfo describes one index.
type IndexInfo struct {
	Name      string
	Unique    bool
	Columns   []string  // "" for a key that is an expression
	Databases Databases // where this definition applies; a name can have one per database
}

// ColumnInfo describes one column.
type ColumnInfo struct {
	Table      string
	Name       string
	GoType     string
	SQLType    SQLType
	Nullable   bool
	PrimaryKey bool
	Generated  bool
	HasDefault bool
	Marks      []string
}

// Describe lists what the model says about a relation; it reads no database.
// Calling Describe triggers lazy DefineTable/DefineView collection so Constraints and Indexes are always populated.
func Describe(s Source) RelationInfo {
	if s == nil {
		return RelationInfo{}
	}
	rel := ir.OpenRel(s.IRRel())
	if rel == nil {
		return RelationInfo{}
	}
	info := RelationInfo{Kind: relKindName(rel.ID.Kind), Schema: rel.ID.Schema, Name: rel.ID.Name}
	for _, c := range Columns(s) {
		ci := c.Info()
		info.Columns = append(info.Columns, ci)
		if ci.PrimaryKey {
			info.PrimaryKey = append(info.PrimaryKey, ci.Name)
		}
	}
	if tbl := rel.Table(); tbl != nil {
		for _, o := range tbl.Objects {
			if o == nil || o.Own == nil {
				continue
			}
			switch o.Kind {
			case ir.ObjectIndex:
				unique := slices.ContainsFunc(o.Own.Clauses, func(cl ir.Clause) bool { return cl.Phrase == "UNIQUE" })
				info.Indexes = append(info.Indexes, IndexInfo{
					Name:      o.Name,
					Unique:    unique,
					Columns:   nodeNames(o.Own.Keys),
					Databases: Databases(o.Own.DBs),
				})
			case ir.ObjectPrimaryKey, ir.ObjectUnique, ir.ObjectCheck, ir.ObjectForeignKey, ir.ObjectNotNull, ir.ObjectExclude:
				ci := ConstraintInfo{
					Kind:      objectKindName(o.Kind),
					Name:      o.Name,
					Columns:   nodeNames(o.Own.Keys),
					Databases: Databases(o.Own.DBs),
				}
				for _, ref := range o.Own.Refs {
					if ref != nil && ref.Rel() != nil {
						ci.References = append(ci.References, ref.Rel().ID.Name+"."+ref.Name())
					} else if ref != nil {
						ci.References = append(ci.References, ref.Name())
					}
				}
				info.Constraints = append(info.Constraints, ci)
			}
		}
	}
	return info
}

func nodeNames(ns []*ir.Node) []string {
	out := make([]string, len(ns))
	for i, n := range ns {
		if n != nil && n.Op() == ir.OpColumn {
			out[i] = n.Name()
		}
	}
	return out
}

func objectKindName(k ir.ObjectKind) string {
	switch k {
	case ir.ObjectPrimaryKey:
		return "PRIMARY KEY"
	case ir.ObjectUnique:
		return "UNIQUE"
	case ir.ObjectCheck:
		return "CHECK"
	case ir.ObjectForeignKey:
		return "FOREIGN KEY"
	case ir.ObjectNotNull:
		return "NOT NULL"
	case ir.ObjectExclude:
		return "EXCLUDE"
	}
	return ""
}

// Columns lists the columns of a relation in declaration order.
func Columns(s Source) []Column {
	var cols []Column
	eachField(reflect.ValueOf(s), func(_ reflect.StructField, v any) {
		if c, ok := v.(Column); ok {
			cols = append(cols, c)
		}
	})
	return cols
}

// ColumnByName finds a column by its database name.
func ColumnByName(s Source, name string) (Column, bool) {
	for _, c := range Columns(s) {
		if c.Info().Name == name {
			return c, true
		}
	}
	return nil, false
}

// ColumnsDiffer writes a IS DISTINCT FROM b for two columns whose Go types are not known here.
func ColumnsDiffer(a, b Column) BoolExpr {
	return never(ir.OpColumnsDiffer, ir.NodeOf(a), ir.NodeOf(b))
}
