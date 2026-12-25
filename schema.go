package deform

import "github.com/ecospec/go-deform/internal/ir"

// Handles are fields of a model, tagged `name:"..."`; DefineTable gives their content.

// PrimaryKey is the handle of PRIMARY KEY.
type PrimaryKey struct{ o *ir.Object }

// Unique is the handle of a UNIQUE constraint.
type Unique struct{ o *ir.Object }

// Check is the handle of a CHECK constraint.
type Check struct{ o *ir.Object }

// ForeignKey is the handle of a FOREIGN KEY constraint.
type ForeignKey struct{ o *ir.Object }

// Index is the handle of an index; a unique index is an Index defined with Unique().
type Index struct{ o *ir.Object }

// Trigger is the handle of a trigger.
type Trigger struct{ o *ir.Object }

// handle is a field of a model that names an object: kind, name and relation, no definition. Satellite
// packages add their own kinds, so the two methods are exported.
type handle interface{ IRObject() ir.OpaqueObject }

func (h PrimaryKey) IRObject() ir.OpaqueObject { return ir.SealObject(h.o) }
func (h Unique) IRObject() ir.OpaqueObject     { return ir.SealObject(h.o) }
func (h Check) IRObject() ir.OpaqueObject      { return ir.SealObject(h.o) }
func (h ForeignKey) IRObject() ir.OpaqueObject { return ir.SealObject(h.o) }
func (h Index) IRObject() ir.OpaqueObject      { return ir.SealObject(h.o) }
func (h Trigger) IRObject() ir.OpaqueObject    { return ir.SealObject(h.o) }

func (h *PrimaryKey) IRSetObject(o ir.OpaqueObject) {
	h.o = ofKind(ir.OpenObject(o), ir.ObjectPrimaryKey)
}
func (h *Unique) IRSetObject(o ir.OpaqueObject) {
	h.o = ofKind(ir.OpenObject(o), ir.ObjectUnique)
}
func (h *Check) IRSetObject(o ir.OpaqueObject) {
	h.o = ofKind(ir.OpenObject(o), ir.ObjectCheck)
}
func (h *ForeignKey) IRSetObject(o ir.OpaqueObject) {
	h.o = ofKind(ir.OpenObject(o), ir.ObjectForeignKey)
}
func (h *Index) IRSetObject(o ir.OpaqueObject) {
	h.o = ofKind(ir.OpenObject(o), ir.ObjectIndex)
}
func (h *Trigger) IRSetObject(o ir.OpaqueObject) {
	h.o = ofKind(ir.OpenObject(o), ir.ObjectTrigger)
}

func ofKind(o *ir.Object, k ir.ObjectKind) *ir.Object {
	o.Kind = k
	return o
}

// ConstraintRef names a constraint: DROP and RENAME CONSTRAINT take it.
type ConstraintRef interface{ IRConstraintRef() ir.OpaqueObject }

// ConstraintDef is a constraint with its definition: ADD and VALIDATE CONSTRAINT take it.
type ConstraintDef interface {
	ConstraintRef
	IRConstraintDef() ir.OpaqueObject
}

// ConstraintTarget is a constraint or a unique index: Violates takes it.
type ConstraintTarget interface{ IRConstraintTarget() ir.OpaqueObject }

// IndexRef names an index: DROP, RENAME and index hints take it.
type IndexRef interface{ IRIndexRef() ir.OpaqueObject }

// IndexDef is an index with its definition: CREATE INDEX takes it.
type IndexDef interface {
	IndexRef
	IRIndexDef() ir.OpaqueObject
}

// TableRef names a table: DROP and RENAME take it.
type TableRef interface{ IRTableRef() ir.OpaqueObject }

// ViewRef names a view: CREATE, DROP and RENAME take it.
type ViewRef interface{ IRViewRef() ir.OpaqueObject }

// TriggerRef names a trigger: DROP TRIGGER takes it.
type TriggerRef interface{ IRTriggerRef() ir.OpaqueObject }

func (h PrimaryKey) IRConstraintRef() ir.OpaqueObject    { return ir.SealObject(h.o) }
func (h PrimaryKey) IRConstraintDef() ir.OpaqueObject    { return ir.SealObject(h.o) }
func (h PrimaryKey) IRConstraintTarget() ir.OpaqueObject { return ir.SealObject(h.o) }
func (h PrimaryKey) IRConflictTarget() ir.OpaqueClause   { return ir.SealClause(objClause("", h.o)) }

func (h Unique) IRConstraintRef() ir.OpaqueObject    { return ir.SealObject(h.o) }
func (h Unique) IRConstraintDef() ir.OpaqueObject    { return ir.SealObject(h.o) }
func (h Unique) IRConstraintTarget() ir.OpaqueObject { return ir.SealObject(h.o) }
func (h Unique) IRIndexRef() ir.OpaqueObject         { return ir.SealObject(h.o) }
func (h Unique) IRConflictTarget() ir.OpaqueClause   { return ir.SealClause(objClause("", h.o)) }

func (h Check) IRConstraintRef() ir.OpaqueObject    { return ir.SealObject(h.o) }
func (h Check) IRConstraintDef() ir.OpaqueObject    { return ir.SealObject(h.o) }
func (h Check) IRConstraintTarget() ir.OpaqueObject { return ir.SealObject(h.o) }

func (h ForeignKey) IRConstraintRef() ir.OpaqueObject    { return ir.SealObject(h.o) }
func (h ForeignKey) IRConstraintDef() ir.OpaqueObject    { return ir.SealObject(h.o) }
func (h ForeignKey) IRConstraintTarget() ir.OpaqueObject { return ir.SealObject(h.o) }

func (h Index) IRConstraintTarget() ir.OpaqueObject { return ir.SealObject(h.o) }
func (h Index) IRIndexRef() ir.OpaqueObject         { return ir.SealObject(h.o) }
func (h Index) IRIndexDef() ir.OpaqueObject         { return ir.SealObject(h.o) }
func (h Index) IRConflictTarget() ir.OpaqueClause   { return ir.SealClause(objClause("", h.o)) }

func (h Trigger) IRTriggerRef() ir.OpaqueObject { return ir.SealObject(h.o) }

// PrimaryKeyOf gives the primary key of a table that has no handle field for it.
func PrimaryKeyOf(t Table) PrimaryKey {
	d := &ir.Def{DBs: ir.AllDatabases}
	for _, c := range Columns(t) {
		if c.Info().PrimaryKey {
			d.Keys = append(d.Keys, ir.NodeOf(c))
		}
	}
	return PrimaryKey{&ir.Object{Kind: ir.ObjectPrimaryKey, Owner: ir.OpenRel(t.IRRel()), Own: d}}
}

// GoneObject is a name that is no longer in the model; only DROP and RENAME take it.
type GoneObject struct{ o *ir.Object }

// Gone names an object that was removed from the model; owner is its table where the statement needs one.
func Gone(name string, owner ...Source) GoneObject {
	o := &ir.Object{Name: name, Gone: true}
	if len(owner) > 0 {
		o.Owner = ir.OpenRel(owner[0].IRRel())
	}
	return GoneObject{o}
}

func (g GoneObject) IRConstraintRef() ir.OpaqueObject { return ir.SealObject(g.o) }
func (g GoneObject) IRIndexRef() ir.OpaqueObject      { return ir.SealObject(g.o) }
func (g GoneObject) IRTableRef() ir.OpaqueObject      { return ir.SealObject(g.o) }
func (g GoneObject) IRViewRef() ir.OpaqueObject       { return ir.SealObject(g.o) }
func (g GoneObject) IRTriggerRef() ir.OpaqueObject    { return ir.SealObject(g.o) }
func (g GoneObject) IRPolicyRef() ir.OpaqueObject     { return ir.SealObject(g.o) }

// NewCheck defines a CHECK constraint used by one statement only.
func NewCheck(name string, cond BoolExpr) Check {
	return Check{&ir.Object{Kind: ir.ObjectCheck, Name: name, Own: &ir.Def{DBs: ir.AllDatabases, Cond: cond.n}}}
}

// NewIndex defines an index used by one statement only.
func NewIndex(name string, t Table, keys ...Node) *IndexSpec {
	return newIndexSpec(&ir.Object{Kind: ir.ObjectIndex, Name: name, Owner: ir.OpenRel(t.IRRel()), Own: &ir.Def{DBs: ir.AllDatabases}}, keys)
}

// TableOption is a physical option of a table only one database has.
type TableOption interface{ IRTableOption() ir.OpaqueClause }

// ViewOption is a physical option of a view only one database has.
type ViewOption interface{ IRViewOption() ir.OpaqueClause }

// ColumnOption is a property of a column only one database has.
type ColumnOption interface{ IRColumnOption() ir.OpaqueClause }

// IndexOption is a property of an index only one database has.
type IndexOption interface{ IRIndexOption() ir.OpaqueClause }

// TriggerBody is a statement allowed inside TriggerSpec.Do: any Statement or a trigger-only statement such as my.TriggerStmt.
type TriggerBody interface{ IRTriggerStmt() ir.OpaqueStmt }

func columnClause(phrase string, c Column, e *ir.Node) ir.Clause {
	cl := ir.Phrase(phrase)
	cl.ForColumn = true
	cl.Nodes = []*ir.Node{ir.NodeOf(c), e}
	return cl
}

// Default writes c ... DEFAULT v.
func (d *TableDef) Default[T any](c WritableCol[T], v T) {
	d.add(columnClause("DEFAULT", c, ir.Literal(v)))
}

// DefaultExpr writes c ... DEFAULT (e). For a NOT NULL column, a nullable expression is refused with ErrMayBeNull in ToSQL.
func (d *TableDef) DefaultExpr[T any](c WritableCol[T], e Expr[T]) {
	d.add(columnClause("DEFAULT", c, ir.NodeOf(e)))
}

// Generated writes c ... GENERATED ALWAYS AS (e); Stored or Virtual must follow.
func (d *TableDef) Generated[T any](c WritableCol[T], e Expr[T]) *GeneratedSpec {
	return &GeneratedSpec{d, columnClause("GENERATED ALWAYS AS", c, ir.NodeOf(e))}
}

// Column adds single-database properties to a column.
func (d *TableDef) Column(c Column, opts ...ColumnOption) {
	for _, o := range bridged(opts, ColumnOption.IRColumnOption) {
		o.ForColumn = true
		o.Nodes = append([]*ir.Node{ir.NodeOf(c)}, o.Nodes...)
		d.add(o)
	}
}

// CommentOn writes COMMENT ON COLUMN c on PostgreSQL and c ... COMMENT text on MySQL.
func (d *TableDef) CommentOn(c Column, text string) {
	d.add(columnClause("COMMENT", c, ir.Literal(text)))
}

// Require writes nothing; every statement on the table must then constrain these columns.
func (d *TableDef) Require(cols ...Column) {
	t := d.collected()
	dbs := d.databases()
	for _, c := range cols {
		var rel *ir.Rel
		if n := ir.NodeOf(c); n != nil {
			rel = n.Rel()
		}
		t.Required = append(t.Required, ir.ScopedCol{DBs: dbs, Name: c.Info().Name, Rel: rel})
	}
}

// PrimaryKey writes CONSTRAINT name PRIMARY KEY (cols).
func (d *TableDef) PrimaryKey[H interface{ ~string | PrimaryKey }](h H, cols ...Column) {
	d.def(h, ir.ObjectPrimaryKey).Keys = ir.NodesOf(cols...)
}

// Unique writes CONSTRAINT name UNIQUE (cols).
func (d *TableDef) Unique[H interface{ ~string | Unique }](h H, cols ...Column) {
	d.def(h, ir.ObjectUnique).Keys = ir.NodesOf(cols...)
}

// Check writes CONSTRAINT name CHECK (cond).
func (d *TableDef) Check[H interface{ ~string | Check }](h H, cond BoolExpr) {
	d.def(h, ir.ObjectCheck).Cond = cond.n
}

// ForeignKey writes CONSTRAINT name FOREIGN KEY (cols); References must follow.
func (d *TableDef) ForeignKey[H interface{ ~string | ForeignKey }](h H, cols ...Column) *ForeignKeySpec {
	def := d.def(h, ir.ObjectForeignKey)
	def.Keys = ir.NodesOf(cols...)
	return &ForeignKeySpec{def}
}

// Index writes CREATE INDEX name ON table (keys).
func (d *TableDef) Index[H interface{ ~string | Index }](h H, keys ...Node) *IndexSpec {
	return newIndexSpec(d.object(h, ir.ObjectIndex), keys)
}

// Trigger writes CREATE TRIGGER name.
func (d *TableDef) Trigger[H interface{ ~string | Trigger }](h H) *TriggerSpec {
	return &TriggerSpec{d.def(h, ir.ObjectTrigger)}
}

// Comment writes COMMENT ON TABLE on PostgreSQL and COMMENT = text on MySQL.
func (d *TableDef) Comment(text string) {
	t := d.collected()
	t.Comment = append(t.Comment, ir.ScopedText{DBs: d.databases(), Text: text})
}

// Add adds single-database table options.
func (d *TableDef) Add(opts ...TableOption) { d.add(bridged(opts, TableOption.IRTableOption)...) }

// On makes the definitions inside fn apply to dbs only.
func (d *TableDef) On(dbs Databases, fn func(d *TableDef)) {
	fn(&TableDef{table: d.collected(), owner: d.owner, dbs: ir.Databases(dbs)})
}

// ViewDef collects what DefineView declares besides the query.
type ViewDef struct{ d TableDef }

// Add adds single-database view options.
func (v *ViewDef) Add(opts ...ViewOption) { v.d.add(bridged(opts, ViewOption.IRViewOption)...) }

// Comment writes COMMENT ON VIEW (PostgreSQL).
func (v *ViewDef) Comment(text string) { v.d.Comment(text) }

// Require writes nothing; every statement that reads the view must then constrain these columns.
func (v *ViewDef) Require(cols ...Column) { v.d.Require(cols...) }

// On makes the definitions inside fn apply to dbs only.
func (v *ViewDef) On(dbs Databases, fn func(v *ViewDef)) {
	v.d.On(dbs, func(d *TableDef) { fn(&ViewDef{*d}) })
}

// Trigger writes CREATE TRIGGER name ... ON the view; only INSTEAD OF triggers fit a view.
func (v *ViewDef) Trigger[H interface{ ~string | Trigger }](h H) *TriggerSpec {
	return v.d.Trigger(h)
}

// Index writes CREATE INDEX on a materialized view.
func (v *ViewDef) Index[H interface{ ~string | Index }](h H, keys ...Node) *IndexSpec {
	return v.d.Index(h, keys...)
}

// GeneratedSpec is a generated column waiting for its storage.
type GeneratedSpec struct {
	d *TableDef
	c ir.Clause
}

// Stored writes STORED.
func (g *GeneratedSpec) Stored() {
	cl := g.c
	cl.Nodes = append(cl.Nodes[:len(cl.Nodes):len(cl.Nodes)], named(ir.OpKeyword, "STORED"))
	g.d.add(cl)
}

// Virtual writes VIRTUAL.
func (g *GeneratedSpec) Virtual() {
	cl := g.c
	cl.Nodes = append(cl.Nodes[:len(cl.Nodes):len(cl.Nodes)], named(ir.OpKeyword, "VIRTUAL"))
	g.d.add(cl)
}

// ForeignKeySpec is the rest of a FOREIGN KEY.
type ForeignKeySpec struct{ def *ir.Def }

func (f *ForeignKeySpec) with(cs ...ir.Clause) *ForeignKeySpec {
	f.def.Clauses = append(f.def.Clauses, cs...)
	return f
}

// References writes REFERENCES table (cols).
func (f *ForeignKeySpec) References(cols ...Column) *ForeignKeySpec {
	f.def.Refs = ir.NodesOf(cols...)
	return f
}

// OnDelete writes ON DELETE a, with a column list for SET NULL and SET DEFAULT (PostgreSQL).
func (f *ForeignKeySpec) OnDelete(a RefAction, cols ...Column) *ForeignKeySpec {
	return f.with(nodeClause("ON DELETE "+string(a), cols...))
}

// OnUpdate writes ON UPDATE a.
func (f *ForeignKeySpec) OnUpdate(a RefAction) *ForeignKeySpec {
	return f.with(ir.Phrase("ON UPDATE " + string(a)))
}

// Deferrable writes DEFERRABLE.
func (f *ForeignKeySpec) Deferrable() *ForeignKeySpec { return f.with(ir.Phrase("DEFERRABLE")) }

// InitiallyDeferred writes INITIALLY DEFERRED.
func (f *ForeignKeySpec) InitiallyDeferred() *ForeignKeySpec {
	return f.with(ir.Phrase("INITIALLY DEFERRED"))
}

// RefAction is the action of ON DELETE and ON UPDATE.
type RefAction string

const (
	// NoAction writes NO ACTION.
	NoAction RefAction = "NO ACTION"
	// Restrict writes RESTRICT.
	Restrict RefAction = "RESTRICT"
	// Cascade writes CASCADE.
	Cascade RefAction = "CASCADE"
	// SetNull writes SET NULL.
	SetNull RefAction = "SET NULL"
	// SetDefault writes SET DEFAULT.
	SetDefault RefAction = "SET DEFAULT"
)

// IndexSpec is the rest of an index definition.
type IndexSpec struct {
	o   *ir.Object
	def *ir.Def
}

func newIndexSpec(o *ir.Object, keys []Node) *IndexSpec {
	o.Own.Keys = ir.NodesOf(keys...)
	return &IndexSpec{o, o.Own}
}

// IRIndexRef is the bridge to the internal object.
func (i *IndexSpec) IRIndexRef() ir.OpaqueObject { return ir.SealObject(i.o) }

// IRIndexDef is the bridge to the internal object.
func (i *IndexSpec) IRIndexDef() ir.OpaqueObject { return ir.SealObject(i.o) }

func (i *IndexSpec) with(cs ...ir.Clause) *IndexSpec {
	i.def.Clauses = append(i.def.Clauses, cs...)
	return i
}

// Unique writes CREATE UNIQUE INDEX.
func (i *IndexSpec) Unique() *IndexSpec { return i.with(ir.Phrase("UNIQUE")) }

// Where writes WHERE conds, making the index partial.
func (i *IndexSpec) Where(conds ...BoolExpr) *IndexSpec {
	i.def.Cond = And(conds...).n
	return i
}

// Using writes USING method.
func (i *IndexSpec) Using(method string) *IndexSpec { return i.with(nameClause("USING", method)) }

// Include writes INCLUDE (cols) (PostgreSQL).
func (i *IndexSpec) Include(cols ...Column) *IndexSpec {
	return i.with(nodeClause("INCLUDE", cols...))
}

// Comment writes COMMENT ON INDEX on PostgreSQL and COMMENT text on MySQL.
func (i *IndexSpec) Comment(text string) *IndexSpec {
	c := ir.Phrase("COMMENT")
	c.Nodes = []*ir.Node{ir.Literal(text)}
	return i.with(c)
}

// Add adds single-database index options.
func (i *IndexSpec) Add(opts ...IndexOption) *IndexSpec {
	return i.with(bridged(opts, IndexOption.IRIndexOption)...)
}

// TriggerSpec is the rest of a trigger definition.
type TriggerSpec struct{ def *ir.Def }

func (t *TriggerSpec) with(c ir.Clause) *TriggerSpec {
	t.def.Clauses = append(t.def.Clauses, c)
	return t
}

// Before writes BEFORE.
func (t *TriggerSpec) Before() *TriggerSpec { return t.with(ir.Phrase("BEFORE")) }

// After writes AFTER.
func (t *TriggerSpec) After() *TriggerSpec { return t.with(ir.Phrase("AFTER")) }

// InsteadOf writes INSTEAD OF, on a view only. PostgreSQL takes neither UpdateOf nor When with it.
func (t *TriggerSpec) InsteadOf() *TriggerSpec { return t.with(ir.Phrase("INSTEAD OF")) }

// Insert writes INSERT. On PostgreSQL one trigger takes several events: Insert().UpdateOf(c).Delete() writes
// INSERT OR UPDATE OF c OR DELETE. MySQL and SQLite take one event per trigger.
func (t *TriggerSpec) Insert() *TriggerSpec { return t.with(ir.Phrase("INSERT")) }

// Update writes UPDATE.
func (t *TriggerSpec) Update() *TriggerSpec { return t.with(ir.Phrase("UPDATE")) }

// UpdateOf writes UPDATE OF cols; MySQL has no such phrase.
func (t *TriggerSpec) UpdateOf(cols ...Column) *TriggerSpec {
	return t.with(nodeClause("UPDATE OF", cols...))
}

// Delete writes DELETE.
func (t *TriggerSpec) Delete() *TriggerSpec { return t.with(ir.Phrase("DELETE")) }

// Temp writes TEMP: the trigger exists on one connection and may watch a table of the main database (SQLite).
// CreateAll leaves it out; send db.CreateTrigger and db.DropTrigger on that connection (Place is InConn|InConnTx,
// refusing pool and InTx; DropTrigger qualifies it with temp.).
func (t *TriggerSpec) Temp() *TriggerSpec { return t.with(ir.Phrase("TEMP")) }

// ForEachStatement writes FOR EACH STATEMENT; without it a trigger is FOR EACH ROW.
func (t *TriggerSpec) ForEachStatement() *TriggerSpec {
	return t.with(ir.Phrase("FOR EACH STATEMENT"))
}

// When writes WHEN (c); on MySQL write my.IfThen in the body.
func (t *TriggerSpec) When(c BoolExpr) *TriggerSpec {
	t.def.Cond = c.n
	return t
}

// Do writes the trigger body.
func (t *TriggerSpec) Do(body ...TriggerBody) *TriggerSpec {
	t.def.Body = triggerStatements(body)
	return t
}

func triggerStatements(ss []TriggerBody) []*ir.Stmt {
	out := make([]*ir.Stmt, len(ss))
	for i, s := range ss {
		out[i] = ir.OpenStmt(s.IRTriggerStmt())
	}
	return out
}
