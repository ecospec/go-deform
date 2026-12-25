package ir

import (
	"slices"
	"sync/atomic"
)

// Assign is one assignment: column, source, and how the source is written.
type Assign struct {
	Col *Node
	Src *Node
	How How
	// Maybe marks SetOpt and SetOrDefault, whatever the pointer was: such a column is not counted as given.
	Maybe bool
}

// How is the kind of an assignment source.
type How uint8

const (
	HowValue How = iota
	HowExpr
	HowNull
	HowDefault
	HowExcluded
	HowSkip
)

type stmtSlab struct {
	clauseUsed uint32
	setUsed    uint32
	clauses    [8]Clause
	sets       [8]Assign
}

// Stmt is one statement. It never changes; every chained call copies the header.
type Stmt struct {
	Form    FormID     // SELECT, CREATE INDEX, ...
	Clauses []Clause   // in call order; the form decides the position
	Proj    Projection // none, row function, shape or assignments: exactly one
	Attr    *Attrs     // name, comment, permissions
	Client  any        // *deform.Client, or nil
	Err     error      // first error found while building
	slab    *stmtSlab
}

// NewStmt allocates a statement together with a small inline slab for linear clause/assignment appends.
func NewStmt(form FormID) *Stmt {
	a := &struct {
		s    Stmt
		slab stmtSlab
	}{}
	a.s.Form = form
	a.s.slab = &a.slab
	a.s.Clauses = a.slab.clauses[:0:len(a.slab.clauses)]
	a.s.Proj.Sets = a.slab.sets[:0:len(a.slab.sets)]
	return &a.s
}

// CanReuseBlank reports whether s is an untouched slab-backed statement safe to attach a client in place.
func (s *Stmt) CanReuseBlank() bool {
	return s != nil && s.Client == nil && s.slab != nil && len(s.Clauses) == 0 && atomic.LoadUint32(&s.slab.clauseUsed) == 0
}

// OpaqueStmt wraps *Stmt with zero exported fields or methods so external modules cannot inspect or mutate statements.
type OpaqueStmt struct{ s *Stmt }

// SealStmt wraps a *Stmt into an OpaqueStmt.
func SealStmt(s *Stmt) OpaqueStmt { return OpaqueStmt{s: s} }

// OpenStmt unwraps an OpaqueStmt back into its *Stmt.
func OpenStmt(o OpaqueStmt) *Stmt { return o.s }

// OpaqueClause wraps Clause with zero exported fields or methods so external modules cannot inspect or mutate clauses.
type OpaqueClause struct{ c Clause }

// SealClause wraps a Clause into an OpaqueClause.
func SealClause(c Clause) OpaqueClause { return OpaqueClause{c: c} }

// OpenClause unwraps an OpaqueClause back into its Clause.
func OpenClause(o OpaqueClause) Clause { return o.c }

// IRStmt makes *Stmt a statement by itself.
func (s *Stmt) IRStmt() OpaqueStmt { return OpaqueStmt{s: s} }

// IRTriggerStmt makes *Stmt usable inside a trigger body.
func (s *Stmt) IRTriggerStmt() OpaqueStmt { return OpaqueStmt{s: s} }

// With returns a copy with more clauses.
func (s *Stmt) With(cs ...Clause) *Stmt {
	c := *s
	if len(cs) == 0 {
		return &c
	}
	cur := len(s.Clauses)
	next := cur + len(cs)
	if s.slab != nil && next <= cap(s.Clauses) && atomic.CompareAndSwapUint32(&s.slab.clauseUsed, uint32(cur), uint32(next)) {
		buf := s.Clauses[:next:cap(s.Clauses)]
		copy(buf[cur:], cs)
		c.Clauses = buf
		return &c
	}
	c.slab = nil
	c.Clauses = append(slices.Clip(s.Clauses), cs...)
	return &c
}

// AddAssigns returns a copy with more projection assignments.
func (s *Stmt) AddAssigns(sets ...Assign) *Stmt {
	c := *s
	c.Proj.Kind = ProjAssign
	if len(sets) == 0 {
		return &c
	}
	cur := len(s.Proj.Sets)
	next := cur + len(sets)
	if s.slab != nil && next <= cap(s.Proj.Sets) && atomic.CompareAndSwapUint32(&s.slab.setUsed, uint32(cur), uint32(next)) {
		buf := s.Proj.Sets[:next:cap(s.Proj.Sets)]
		copy(buf[cur:], sets)
		c.Proj.Sets = buf
		return &c
	}
	c.slab = nil
	c.Proj.Sets = append(slices.Clip(s.Proj.Sets), sets...)
	return &c
}

// FormID names a statement form by its leading keywords.
type FormID string

// Projection says what the statement returns or writes.
type Projection struct {
	Kind  ProjKind
	Func  any               // func(*deform.Row) T
	Run   func(row any) any // calls Func on a *deform.Row; planning and nested queries do not know T
	Shape any               // the column struct
	Outs  []Out             // columns of the shape; a row function, SelectCol included, tells its reads when it runs
	Sets  []Assign          // INSERT, UPDATE
}

// ProjKind is the kind of a projection.
type ProjKind uint8

const (
	ProjNone ProjKind = iota
	ProjFunc
	ProjShape
	ProjAssign
)

// Attrs is what a statement carries besides its SQL phrases.
type Attrs struct {
	Name          string // hooks only
	Comment       string // written into the SQL
	Place         Place  // more places the caller allows, for raw statements
	AllowGlobal   bool
	AllowEmptySet bool
	AllowUnscoped []*Rel
}

// Edit returns a copy whose attributes were changed by fn.
func (s *Stmt) Edit(fn func(*Attrs)) *Stmt {
	c, a := *s, Attrs{}
	if s.Attr != nil {
		a = *s.Attr
	}
	fn(&a)
	c.Attr = &a
	return &c
}

// Clause is one phrase of a statement.
type Clause struct {
	Phrase    string // as the form table spells it, e.g. "LEFT JOIN", "IF NOT EXISTS"
	DBs       Databases
	Since     uint16
	ForColumn bool // true when attached to a specific column (Nodes[0]) via TableDef
	Nodes     []*Node
	Rels      []*Rel
	Sets      []Assign
	Objs      []*Object
	Stmts     []*Stmt
}

// Phrase builds a clause that is only keywords, available on every database.
func Phrase(text string) Clause { return Clause{Phrase: text, DBs: AllDatabases} }

// The wrappers below satisfy the sealed clause and option interfaces of package deform.
type (
	// SelectClause fits deform.SelectClause.
	SelectClause Clause
	// WriteClause fits deform.WriteClause and the three interfaces it contains.
	WriteClause Clause
	// DDLClause fits deform.DDLClause.
	DDLClause Clause
	// TableOption fits deform.TableOption.
	TableOption Clause
	// ViewOption fits deform.ViewOption.
	ViewOption Clause
	// ColumnOption fits deform.ColumnOption.
	ColumnOption Clause
	// IndexOption fits deform.IndexOption.
	IndexOption Clause
	// QueryClause fits deform.SelectClause and deform.WriteClause, such as an optimizer hint.
	// It wraps Clause in an unexported field so external modules cannot inspect or mutate IR nodes.
	QueryClause struct{ c Clause }
	// RawClause fits every clause and option interface.
	// It wraps Clause in an unexported field so external modules cannot inspect or mutate IR nodes.
	RawClause struct{ c Clause }
)

// NewQueryClause seals c as a QueryClause.
func NewQueryClause(c Clause) QueryClause { return QueryClause{c: c} }

// NewRawClause seals c as a RawClause.
func NewRawClause(c Clause) RawClause { return RawClause{c: c} }

func (c SelectClause) IRSelectClause() OpaqueClause { return OpaqueClause{c: Clause(c)} }
func (c WriteClause) IRInsertClause() OpaqueClause  { return OpaqueClause{c: Clause(c)} }
func (c WriteClause) IRUpdateClause() OpaqueClause  { return OpaqueClause{c: Clause(c)} }
func (c WriteClause) IRDeleteClause() OpaqueClause  { return OpaqueClause{c: Clause(c)} }
func (c WriteClause) IRMergeClause() OpaqueClause   { return OpaqueClause{c: Clause(c)} }
func (c DDLClause) IRDDLClause() OpaqueClause       { return OpaqueClause{c: Clause(c)} }
func (c TableOption) IRTableOption() OpaqueClause   { return OpaqueClause{c: Clause(c)} }
func (c ViewOption) IRViewOption() OpaqueClause     { return OpaqueClause{c: Clause(c)} }
func (c ColumnOption) IRColumnOption() OpaqueClause { return OpaqueClause{c: Clause(c)} }
func (c IndexOption) IRIndexOption() OpaqueClause   { return OpaqueClause{c: Clause(c)} }
func (c QueryClause) IRSelectClause() OpaqueClause  { return OpaqueClause{c: c.c} }
func (c QueryClause) IRInsertClause() OpaqueClause  { return OpaqueClause{c: c.c} }
func (c QueryClause) IRUpdateClause() OpaqueClause  { return OpaqueClause{c: c.c} }
func (c QueryClause) IRDeleteClause() OpaqueClause  { return OpaqueClause{c: c.c} }
func (c QueryClause) IRMergeClause() OpaqueClause   { return OpaqueClause{c: c.c} }
func (c RawClause) IRSelectClause() OpaqueClause    { return OpaqueClause{c: c.c} }
func (c RawClause) IRInsertClause() OpaqueClause    { return OpaqueClause{c: c.c} }
func (c RawClause) IRUpdateClause() OpaqueClause    { return OpaqueClause{c: c.c} }
func (c RawClause) IRDeleteClause() OpaqueClause    { return OpaqueClause{c: c.c} }
func (c RawClause) IRMergeClause() OpaqueClause     { return OpaqueClause{c: c.c} }
func (c RawClause) IRDDLClause() OpaqueClause       { return OpaqueClause{c: c.c} }
func (c RawClause) IRTableOption() OpaqueClause     { return OpaqueClause{c: c.c} }
func (c RawClause) IRViewOption() OpaqueClause      { return OpaqueClause{c: c.c} }
func (c RawClause) IRColumnOption() OpaqueClause    { return OpaqueClause{c: c.c} }
func (c RawClause) IRIndexOption() OpaqueClause     { return OpaqueClause{c: c.c} }
