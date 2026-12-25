package ir

import (
	"iter"
	"slices"
)

// OpaqueRel wraps *Rel with zero exported fields or methods so external modules cannot inspect or mutate relations.
type OpaqueRel struct{ r *Rel }

// SealRel wraps a *Rel into an OpaqueRel.
func SealRel(r *Rel) OpaqueRel { return OpaqueRel{r: r} }

// OpenRel unwraps an OpaqueRel back into its *Rel.
func OpenRel(o OpaqueRel) *Rel { return o.r }

// OpaqueRowSet wraps *RowSet with zero exported fields or methods.
type OpaqueRowSet struct{ r *RowSet }

// SealRowSet wraps a *RowSet into an OpaqueRowSet.
func SealRowSet(r *RowSet) OpaqueRowSet { return OpaqueRowSet{r: r} }

// OpenRowSet unwraps an OpaqueRowSet back into its *RowSet.
func OpenRowSet(o OpaqueRowSet) *RowSet { return o.r }

// OpaqueModifier wraps Modifier with zero exported fields or methods.
type OpaqueModifier struct{ m Modifier }

// SealModifier wraps a Modifier into an OpaqueModifier.
func SealModifier(m Modifier) OpaqueModifier { return OpaqueModifier{m: m} }

// OpenModifier unwraps an OpaqueModifier back into its Modifier.
func OpenModifier(o OpaqueModifier) Modifier { return o.m }

// Rel is one reference of a relation: what it is, and the name this reference has. It never changes;
// renaming makes a new one.
type Rel struct {
	ID    RelID
	Alias string
	Of    *Table     // what the tags say and NewTable keeps of DefineTable; nil for derived relations
	Outs  []Out      // output columns
	Mods  []Modifier // ONLY, FORCE INDEX, PARTITION, TABLESAMPLE; not part of the identity

	// Defined runs DefineTable or DefineView of this copy, once, at the first use that needs a definition.
	// Every copy made by Alias, InSchema or InTable has its own, so a copy never changes the original.
	Defined func() *Table

	Err error // first error found while building, such as a shape field that is not exported
}

// RelID is the definition of a relation, compared with ==.
type RelID struct {
	Kind       RelKind
	Schema     string
	SchemaFrom SchemaSource
	Name       string
	Body       *Stmt   // derived table, CTE, RETURNING of a write statement
	Rows       *RowSet // Go data used as a row source
	Call       *Node   // table-valued function call (FuncTable / RecordTable / JSONTable / XMLTable)
}

// Same reports whether a column of s can be read from r: the same definition under the same alias.
func (r *Rel) Same(s *Rel) bool { return r.ID == s.ID && r.Alias == s.Alias }

// SameDefinition reports whether r and s are the same table or query, whatever their aliases. With lists a
// relation when it has the same definition; a column is visible only from the reference it belongs to.
// Two named queries with one name and different bodies in one statement are ErrAmbiguousResult.
func (r *Rel) SameDefinition(s *Rel) bool { return r.ID == s.ID }

// Table gives the columns together with what DefineTable declares for this copy; nil for derived relations.
func (r *Rel) Table() *Table {
	if r.Defined == nil {
		return r.Of
	}
	return r.Defined()
}

// RelKind is the kind of a relation.
type RelKind uint8

const (
	RelTable RelKind = iota + 1
	RelTempTable
	RelView
	RelMaterializedView
	RelVirtualTable
	RelExternal
	RelDerived
	RelRowSource
	RelFuncTable
	RelExcluded
	RelOld
	RelNew
)

// SchemaSource says who wrote the schema name.
type SchemaSource uint8

const (
	SchemaNone  SchemaSource = iota
	SchemaTag                // replaceable; MySQL and SQLite ignore it by default
	SchemaCode               // written in code; an error where it cannot be honored
	SchemaFixed              // External; never replaced
)

// Out is one output column of a relation.
type Out struct {
	Name     string
	Tag      string
	Path     string
	Node     *Node
	Type     *TypeRecord
	Nullable bool
}

// Modifier is a phrase attached to one reference of a relation. The form table places the known phrases; a raw
// TableClause is written after the alias.
type Modifier struct {
	DBs    Databases
	Since  uint16
	Phrase string // as the form table spells it, e.g. "ONLY", "FORCE INDEX"
	Nodes  []*Node
	Objs   []*Object
}

// With returns a copy that also carries m.
func (r *Rel) With(m Modifier) *Rel {
	c := *r
	c.Mods = append(slices.Clip(c.Mods), m)
	return &c
}

// ScopedText is table or view text scoped to the databases where it applies.
type ScopedText struct {
	DBs  Databases
	Text string
}

// String returns Text.
func (s ScopedText) String() string { return s.Text }

// ScopedCol is a column name scoped to the databases where it applies.
type ScopedCol struct {
	DBs  Databases
	Name string
	Rel  *Rel
}

// String returns Name.
func (s ScopedCol) String() string { return s.Name }

// Table is the structure read from a model.
type Table struct {
	Name     string
	Columns  []Column
	Objects  []*Object   // constraints, indexes, triggers and policies, each with its definition
	Required []ScopedCol // columns every statement must constrain, scoped by database
	Options  []Clause
	Comment  []ScopedText // table or view comments, scoped by database
	Query    *Stmt        // what DefineView returned
}

// Column is one column of a model.
type Column struct {
	Name          string
	Field         string // Go field name
	Type          *TypeRecord
	Tag           string // the db tag after the name
	Nullable      bool
	PrimaryKey    bool
	Auto          bool
	Generated     bool
	GeneratedDBs  Databases
	HasDefault    bool
	HasDefaultDBs Databases
	DateDBs       Databases // databases where the tag declared date
	Marks         []string
}

// RowSet is Go data used as rows: shape, written columns, values, and how to spread them.
type RowSet struct {
	Shape  *Rel
	Rows   iter.Seq2[[]Assign, error]
	Spread Spread
	Once   bool   // from ValuesSeq: COPY only, and the second read is ErrStmtClosed
	close  func() // stops iter.Pull when ToSQL pulled the first row before Exec
}

// SetClose registers a cleanup function invoked by Close.
func (r *RowSet) SetClose(fn func()) { r.close = fn }

// Close releases any iterator pull goroutine attached to this row set. Safe to call on nil or more than once.
func (r *RowSet) Close() {
	if r != nil && r.close != nil {
		fn := r.close
		r.close = nil
		fn()
	}
}

// Spread is how a RowSet becomes SQL.
type Spread uint8

const (
	SpreadValues    Spread = iota // VALUES rows, one parameter per cell
	SpreadList                    // one parameter for the whole slice
	SpreadUnnest                  // PostgreSQL: one array per column
	SpreadJSONTable               // MySQL: one JSON document
	SpreadJSONEach                // SQLite: one JSON document
)
