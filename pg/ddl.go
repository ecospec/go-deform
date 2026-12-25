package pg

import (
	"strings"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
	"github.com/ecospec/go-deform/internal/sqltext"
)

func create(form string, cs ...ir.Clause) *deform.CreateStmt {
	return deform.IRCreateFromStmt(db.Stmt("CREATE "+form, cs...))
}

func drop(form string, cs ...ir.Clause) *deform.DropStmt {
	return deform.IRDropFromStmt(db.Stmt("DROP "+form, cs...))
}

func typeName[E deform.SQLTyper]() *ir.Node {
	var zero E
	return db.Keyword(zero.SQLType().PostgreSQL)
}

// CreateType writes CREATE TYPE name AS ENUM (labels), with both taken from E.
func CreateType[EnumGoType deform.SQLTyper]() *deform.CreateStmt {
	c := db.Clause("AS ENUM")
	for _, v := range deform.EnumValues[EnumGoType]() {
		c.Nodes = append(c.Nodes, ir.Literal(v))
	}
	return create("TYPE", db.Clause("TYPE", typeName[EnumGoType]()), c)
}

// DropType writes DROP TYPE name.
func DropType[EnumGoType deform.SQLTyper]() *deform.DropStmt {
	return drop("TYPE", db.Clause("TYPE", typeName[EnumGoType]()))
}

// AlterTypeStmt is ALTER TYPE of an enum type.
type AlterTypeStmt[E deform.SQLTyper] struct{ s *ir.Stmt }

// AlterType writes ALTER TYPE name; AddValue or RenameValue must follow.
func AlterType[EnumGoType deform.SQLTyper]() *AlterTypeStmt[EnumGoType] {
	return &AlterTypeStmt[EnumGoType]{db.Stmt("ALTER TYPE", db.Clause("TYPE", typeName[EnumGoType]()))}
}

// IRStmt is the bridge to the internal statement.
func (s *AlterTypeStmt[E]) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes AlterTypeStmt satisfy deform.TriggerBody via Statement.
func (s *AlterTypeStmt[E]) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *AlterTypeStmt[E]) with(phrase string, args ...any) *AlterTypeStmt[E] {
	return &AlterTypeStmt[E]{s.s.With(db.Clause(phrase, args...))}
}

// AddValue writes ADD VALUE v. The value cannot be used until the transaction that adds it commits.
func (s *AlterTypeStmt[E]) AddValue(v E) *AlterTypeStmt[E] { return s.with("ADD VALUE", ir.Literal(v)) }

// IfNotExists writes IF NOT EXISTS.
func (s *AlterTypeStmt[E]) IfNotExists() *AlterTypeStmt[E] { return s.with("IF NOT EXISTS") }

// Before writes BEFORE v.
func (s *AlterTypeStmt[E]) Before(v E) *AlterTypeStmt[E] { return s.with("BEFORE", ir.Literal(v)) }

// After writes AFTER v.
func (s *AlterTypeStmt[E]) After(v E) *AlterTypeStmt[E] { return s.with("AFTER", ir.Literal(v)) }

// RenameValue writes RENAME VALUE old TO to; old is a label that is no longer in E.
func (s *AlterTypeStmt[E]) RenameValue(old string, to E) *AlterTypeStmt[E] {
	return s.with("RENAME VALUE", ir.Literal(old), db.Keyword("TO"), ir.Literal(to))
}

// Sequence is a sequence whose numbers are read as T.
type Sequence[T any] struct{ o *ir.Object }

// NewSequence names a sequence; name may be schema.name.
func NewSequence[T any](name string) Sequence[T] {
	return Sequence[T]{&ir.Object{Kind: ir.ObjectSequence, Name: name}}
}

// name is empty while package variables are still being set; see 5.3.
func (s Sequence[T]) name() string {
	if s.o == nil {
		return ""
	}
	return s.o.Name
}

// Next writes nextval('"name"').
func (s Sequence[T]) Next() deform.ScalarExpr[T] {
	return deform.ExprFromNode[T](build.Never(db.Call("nextval", ir.Literal(s.name()))))
}

// Current writes currval('"name"'), the number the previous Next on this connection got; it fails before the
// first one. It is refused on the pool; run both statements inside one db.WithinTx.
func (s Sequence[T]) Current() deform.ScalarExpr[T] {
	return deform.ExprFromNode[T](build.SameConn(build.Never(db.Call("currval", ir.Literal(s.name())))))
}

// IRGrantObject lets a sequence stand in GRANT ... ON.
func (s Sequence[T]) IRGrantObject() ir.OpaqueObject { return ir.SealObject(s.o) }

// CreateSequenceStmt is CREATE SEQUENCE.
type CreateSequenceStmt struct{ s *ir.Stmt }

// CreateSequence writes CREATE SEQUENCE name.
func CreateSequence[T any](s Sequence[T]) *CreateSequenceStmt {
	return &CreateSequenceStmt{db.Stmt("CREATE SEQUENCE", db.Clause("SEQUENCE", s.o))}
}

// IRStmt is the bridge to the internal statement.
func (s *CreateSequenceStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes CreateSequenceStmt satisfy deform.TriggerBody via Statement.
func (s *CreateSequenceStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *CreateSequenceStmt) with(phrase string, args ...any) *CreateSequenceStmt {
	return &CreateSequenceStmt{s.s.With(db.Clause(phrase, args...))}
}

// StartWith writes START WITH n.
func (s *CreateSequenceStmt) StartWith(n int64) *CreateSequenceStmt {
	return s.with("START WITH", ir.Literal(n))
}

// IncrementBy writes INCREMENT BY n.
func (s *CreateSequenceStmt) IncrementBy(n int64) *CreateSequenceStmt {
	return s.with("INCREMENT BY", ir.Literal(n))
}

// OwnedBy writes OWNED BY c, so that dropping the column drops the sequence.
func (s *CreateSequenceStmt) OwnedBy(c deform.Column) *CreateSequenceStmt {
	return s.with("OWNED BY", c)
}

// IfNotExists writes IF NOT EXISTS.
func (s *CreateSequenceStmt) IfNotExists() *CreateSequenceStmt { return s.with("IF NOT EXISTS") }

// DropSequence writes DROP SEQUENCE name.
func DropSequence[T any](s Sequence[T]) *deform.DropStmt {
	return drop("SEQUENCE", db.Clause("SEQUENCE", s.o))
}

// CreateDomain writes CREATE DOMAIN name AS base CHECK (check(VALUE)), with the name taken from T.
func CreateDomain[T deform.SQLTyper](base sqltext.Constant_orUseUnsafeSQL, check func(value deform.ScalarExpr[T]) deform.BoolExpr) *deform.CreateStmt {
	cs := []ir.Clause{db.Clause("DOMAIN", typeName[T]()), db.Clause("AS", db.Keyword(string(base)))}
	if check != nil {
		cs = append(cs, db.Clause("CHECK", check(deform.ExprFromNode[T](db.Keyword("VALUE")))))
	}
	return create("DOMAIN", cs...)
}

// DropDomain writes DROP DOMAIN name.
func DropDomain[T deform.SQLTyper]() *deform.DropStmt {
	return drop("DOMAIN", db.Clause("DOMAIN", typeName[T]()))
}

// CreateExtension writes CREATE EXTENSION name.
func CreateExtension(name string) *deform.CreateStmt {
	return create("EXTENSION", db.Clause("EXTENSION", db.Name(name)))
}

// DropExtension writes DROP EXTENSION name.
func DropExtension(name string) *deform.DropStmt {
	return drop("EXTENSION", db.Clause("EXTENSION", db.Name(name)))
}

// CreatePublication writes CREATE PUBLICATION name FOR TABLE ts.
func CreatePublication(name string, ts ...deform.Table) *deform.CreateStmt {
	return create("PUBLICATION", db.Clause("PUBLICATION", db.Name(name)), db.Tables("FOR TABLE", build.Relations(ts)))
}

// DropPublication writes DROP PUBLICATION name.
func DropPublication(name string) *deform.DropStmt {
	return drop("PUBLICATION", db.Clause("PUBLICATION", db.Name(name)))
}

// MaterializedView marks a struct as a materialized view; tag `view:"name"`, optionally `schema:"name"`.
type MaterializedView struct{ deform.External }

// IRRelKind says which kind of relation the marker declares.
func (MaterializedView) IRRelKind() ir.RelKind { return ir.RelMaterializedView }

// IRViewRef lets a materialized view be dropped and renamed like a view.
func (v MaterializedView) IRViewRef() ir.OpaqueObject { return v.IRGrantObject() }

func (MaterializedView) materialized() {}

// AnyMaterializedView is a struct that embeds MaterializedView.
type AnyMaterializedView interface {
	deform.Source
	materialized()
}

// NewMaterializedView binds the columns of a model to the materialized view named in its tag.
func NewMaterializedView[S interface {
	AnyMaterializedView
	deform.ViewModel[S]
}](v S) S {
	return deform.NewExternal(v)
}

// CreateMaterializedViewStmt is CREATE MATERIALIZED VIEW.
type CreateMaterializedViewStmt struct{ s *ir.Stmt }

// CreateMaterializedView writes CREATE MATERIALIZED VIEW from the model.
func CreateMaterializedView(v AnyMaterializedView) *CreateMaterializedViewStmt {
	return &CreateMaterializedViewStmt{db.Stmt("CREATE MATERIALIZED VIEW", db.Clause("MATERIALIZED VIEW", v))}
}

// IRStmt is the bridge to the internal statement.
func (s *CreateMaterializedViewStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes CreateMaterializedViewStmt satisfy deform.TriggerBody via Statement.
func (s *CreateMaterializedViewStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IfNotExists writes IF NOT EXISTS.
func (s *CreateMaterializedViewStmt) IfNotExists() *CreateMaterializedViewStmt {
	return &CreateMaterializedViewStmt{s.s.With(db.Clause("IF NOT EXISTS"))}
}

// WithNoData writes WITH NO DATA; the view cannot be read before the first refresh.
func (s *CreateMaterializedViewStmt) WithNoData() *CreateMaterializedViewStmt {
	return &CreateMaterializedViewStmt{s.s.With(db.Clause("WITH NO DATA"))}
}

// DropMaterializedView writes DROP MATERIALIZED VIEW vs.
func DropMaterializedView(vs ...deform.ViewRef) *deform.DropStmt {
	c := db.Clause("MATERIALIZED VIEW")
	for _, v := range vs {
		c.Objs = append(c.Objs, ir.OpenObject(v.IRViewRef()))
	}
	return drop("MATERIALIZED VIEW", c)
}

// RefreshMaterializedViewStmt is REFRESH MATERIALIZED VIEW.
type RefreshMaterializedViewStmt struct{ s *ir.Stmt }

// RefreshMaterializedView writes REFRESH MATERIALIZED VIEW v.
func RefreshMaterializedView(v AnyMaterializedView) *RefreshMaterializedViewStmt {
	return &RefreshMaterializedViewStmt{db.Stmt("REFRESH MATERIALIZED VIEW", db.Clause("MATERIALIZED VIEW", v))}
}

// IRStmt is the bridge to the internal statement.
func (s *RefreshMaterializedViewStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes RefreshMaterializedViewStmt satisfy deform.TriggerBody via Statement.
func (s *RefreshMaterializedViewStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// Concurrently writes CONCURRENTLY; the view needs a unique index and must be filled.
func (s *RefreshMaterializedViewStmt) Concurrently() *RefreshMaterializedViewStmt {
	return &RefreshMaterializedViewStmt{s.s.With(db.Clause("CONCURRENTLY"))}
}

// WithNoData writes WITH NO DATA.
func (s *RefreshMaterializedViewStmt) WithNoData() *RefreshMaterializedViewStmt {
	return &RefreshMaterializedViewStmt{s.s.With(db.Clause("WITH NO DATA"))}
}

// SecurityInvoker writes WITH (security_invoker = true) on a view.
func SecurityInvoker() deform.ViewOption {
	return ir.ViewOption(db.Clause("WITH", db.Name("security_invoker"), ir.Literal(true)))
}

// SecurityBarrier writes WITH (security_barrier = true) on a view: conditions of the caller run after those of the
// view. It belongs to the declaration, because CREATE OR REPLACE VIEW clears what it does not repeat.
func SecurityBarrier() deform.ViewOption {
	return ir.ViewOption(db.Clause("WITH", db.Name("security_barrier"), ir.Literal(true)))
}

// CheckOption writes WITH CHECK OPTION on a view.
func CheckOption() deform.ViewOption { return ir.ViewOption(db.Clause("WITH CHECK OPTION")) }

// PartitionByRange writes PARTITION BY RANGE (cols).
func PartitionByRange(cols ...deform.Column) deform.TableOption {
	return ir.TableOption(db.Clause("PARTITION BY RANGE", build.List(cols)))
}

// PartitionByList writes PARTITION BY LIST (cols).
func PartitionByList(cols ...deform.Column) deform.TableOption {
	return ir.TableOption(db.Clause("PARTITION BY LIST", build.List(cols)))
}

// PartitionByHash writes PARTITION BY HASH (cols).
func PartitionByHash(cols ...deform.Column) deform.TableOption {
	return ir.TableOption(db.Clause("PARTITION BY HASH", build.List(cols)))
}

// CreatePartitionStmt is CREATE TABLE name PARTITION OF parent.
type CreatePartitionStmt struct{ s *ir.Stmt }

// CreatePartition writes CREATE TABLE name PARTITION OF parent; its bounds must follow.
func CreatePartition(parent deform.Table, name string) *CreatePartitionStmt {
	return &CreatePartitionStmt{db.Stmt("CREATE TABLE PARTITION OF", db.Clause("TABLE", db.Name(name)), db.Clause("PARTITION OF", parent))}
}

// IRStmt is the bridge to the internal statement.
func (s *CreatePartitionStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes CreatePartitionStmt satisfy deform.TriggerBody via Statement.
func (s *CreatePartitionStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *CreatePartitionStmt) with(phrase string, vs ...any) *CreatePartitionStmt {
	return &CreatePartitionStmt{s.s.With(db.Clause(phrase, build.Literals(vs)))}
}

// IfNotExists writes IF NOT EXISTS.
func (s *CreatePartitionStmt) IfNotExists() *CreatePartitionStmt { return s.with("IF NOT EXISTS") }

// ForValuesFrom writes FOR VALUES FROM (vs); To must follow.
func (s *CreatePartitionStmt) ForValuesFrom(vs ...any) *CreatePartitionStmt {
	return s.with("FOR VALUES FROM", vs...)
}

// To writes TO (vs); the upper bound is not part of the partition.
func (s *CreatePartitionStmt) To(vs ...any) *CreatePartitionStmt { return s.with("TO", vs...) }

// ForValuesIn writes FOR VALUES IN (vs).
func (s *CreatePartitionStmt) ForValuesIn(vs ...any) *CreatePartitionStmt {
	return s.with("FOR VALUES IN", vs...)
}

// ForValuesWith writes FOR VALUES WITH (MODULUS modulus, REMAINDER remainder).
func (s *CreatePartitionStmt) ForValuesWith(modulus, remainder int) *CreatePartitionStmt {
	return s.with("FOR VALUES WITH", modulus, remainder)
}

// Default writes DEFAULT.
func (s *CreatePartitionStmt) Default() *CreatePartitionStmt { return s.with("DEFAULT") }

// AttachPartitionStmt is ALTER TABLE parent ATTACH PARTITION child.
type AttachPartitionStmt struct{ s *ir.Stmt }

// AttachPartition writes ALTER TABLE parent ATTACH PARTITION child; its bounds must follow.
func AttachPartition(parent, child deform.Table) *AttachPartitionStmt {
	return &AttachPartitionStmt{db.Stmt("ALTER TABLE ATTACH PARTITION", db.Clause("ALTER TABLE", parent), db.Clause("ATTACH PARTITION", child))}
}

// IRStmt is the bridge to the internal statement.
func (s *AttachPartitionStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes AttachPartitionStmt satisfy deform.TriggerBody via Statement.
func (s *AttachPartitionStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *AttachPartitionStmt) with(phrase string, vs ...any) *AttachPartitionStmt {
	return &AttachPartitionStmt{s.s.With(db.Clause(phrase, build.Literals(vs)))}
}

// ForValuesFrom writes FOR VALUES FROM (vs); To must follow.
func (s *AttachPartitionStmt) ForValuesFrom(vs ...any) *AttachPartitionStmt {
	return s.with("FOR VALUES FROM", vs...)
}

// To writes TO (vs).
func (s *AttachPartitionStmt) To(vs ...any) *AttachPartitionStmt { return s.with("TO", vs...) }

// ForValuesIn writes FOR VALUES IN (vs).
func (s *AttachPartitionStmt) ForValuesIn(vs ...any) *AttachPartitionStmt {
	return s.with("FOR VALUES IN", vs...)
}

// ForValuesWith writes FOR VALUES WITH (MODULUS modulus, REMAINDER remainder).
func (s *AttachPartitionStmt) ForValuesWith(modulus, remainder int) *AttachPartitionStmt {
	return s.with("FOR VALUES WITH", modulus, remainder)
}

// Default writes DEFAULT.
func (s *AttachPartitionStmt) Default() *AttachPartitionStmt { return s.with("DEFAULT") }

// DetachPartitionStmt is ALTER TABLE parent DETACH PARTITION name.
type DetachPartitionStmt struct{ s *ir.Stmt }

// DetachPartition writes ALTER TABLE parent DETACH PARTITION name; the rows stay in the table name.
func DetachPartition(parent deform.Table, name string) *DetachPartitionStmt {
	return &DetachPartitionStmt{db.Stmt("ALTER TABLE DETACH PARTITION", db.Clause("ALTER TABLE", parent), db.Clause("DETACH PARTITION", db.Name(name)))}
}

// IRStmt is the bridge to the internal statement.
func (s *DetachPartitionStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes DetachPartitionStmt satisfy deform.TriggerBody via Statement.
func (s *DetachPartitionStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// Concurrently writes CONCURRENTLY; the statement then cannot run in a transaction.
func (s *DetachPartitionStmt) Concurrently() *DetachPartitionStmt {
	return &DetachPartitionStmt{s.s.With(db.Clause("CONCURRENTLY"))}
}

// RoleStmt is CREATE ROLE or ALTER ROLE.
type RoleStmt struct{ s *ir.Stmt }

// CreateRole writes CREATE ROLE name.
func CreateRole(name string) *RoleStmt {
	return &RoleStmt{db.Stmt("CREATE ROLE", db.Clause("ROLE", db.Name(name)))}
}

// AlterRole writes ALTER ROLE name.
func AlterRole(name string) *RoleStmt {
	return &RoleStmt{db.Stmt("ALTER ROLE", db.Clause("ROLE", db.Name(name)))}
}

// DropRole writes DROP ROLE name.
func DropRole(name string) *deform.DropStmt { return drop("ROLE", db.Clause("ROLE", db.Name(name))) }

// IRStmt is the bridge to the internal statement.
func (s *RoleStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes RoleStmt satisfy deform.TriggerBody via Statement.
func (s *RoleStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

func (s *RoleStmt) with(phrase string, args ...any) *RoleStmt {
	return &RoleStmt{s.s.With(db.Clause(phrase, args...))}
}

// Login writes LOGIN.
func (s *RoleStmt) Login() *RoleStmt { return s.with("LOGIN") }

// NoLogin writes NOLOGIN.
func (s *RoleStmt) NoLogin() *RoleStmt { return s.with("NOLOGIN") }

// Password writes PASSWORD p as a literal; logs and hooks never show it.
func (s *RoleStmt) Password(p deform.SecretValue) *RoleStmt { return s.with("PASSWORD", p) }

// InRole writes IN ROLE roles (CREATE ROLE only).
func (s *RoleStmt) InRole(roles ...deform.Role) *RoleStmt {
	names := make([]*ir.Node, len(roles))
	for i, r := range roles {
		names[i] = db.Name(string(r))
	}
	return s.with("IN ROLE", names)
}

// OpClass writes key class inside an index definition, such as text_pattern_ops; class may be schema.name.
func OpClass(key deform.Node, class string) deform.Node {
	return db.Postfix("OPCLASS", key, db.Name(strings.Split(class, ".")...))
}

// IndexWith writes WITH (name = value).
func IndexWith(name string, value any) deform.IndexOption {
	return ir.IndexOption(db.Clause("WITH", db.Name(name), ir.Literal(value)))
}

// NullsNotDistinct writes NULLS NOT DISTINCT: a unique index then allows one NULL.
func NullsNotDistinct() deform.IndexOption { return ir.IndexOption(db.Clause("NULLS NOT DISTINCT")) }

// ColumnCollate writes COLLATE name in a column definition.
func ColumnCollate(name string) deform.ColumnOption {
	return ir.ColumnOption(db.Clause("COLLATE", db.Name(name)))
}

// IdentityAlways writes GENERATED ALWAYS AS IDENTITY instead of BY DEFAULT.
func IdentityAlways() deform.ColumnOption {
	return ir.ColumnOption(db.Clause("GENERATED ALWAYS AS IDENTITY"))
}

// Exclude is the handle of an EXCLUDE constraint, a field of a model tagged `name:"..."`. OnConflict takes it before
// DoNothing.
type Exclude struct{ o *ir.Object }

// ExcludePair is one key WITH op of an EXCLUDE constraint.
type ExcludePair struct{ n *ir.Node }

// Pair writes key WITH op.
func Pair(key deform.Node, op sqltext.Constant_orUseUnsafeSQL) ExcludePair {
	return ExcludePair{db.Postfix("WITH "+string(op), key)}
}

// ExcludeSpec is the rest of an EXCLUDE constraint; it goes into TableDef.Add.
type ExcludeSpec struct{ o *ir.Object }

// ExcludeWith writes CONSTRAINT name EXCLUDE USING method (pairs).
func ExcludeWith(h Exclude, method string, pairs ...ExcludePair) *ExcludeSpec {
	o := defined(h.o, ir.ObjectExclude)
	for _, p := range pairs {
		o.Own.Keys = append(o.Own.Keys, p.n)
	}
	o.Own.Clauses = []ir.Clause{db.Clause("USING", db.Keyword(method))}
	return &ExcludeSpec{o}
}

// Where writes WHERE (conds): only rows that satisfy them are compared.
func (e *ExcludeSpec) Where(conds ...deform.BoolExpr) *ExcludeSpec {
	e.o.Own.Cond = ir.NodeOf(deform.And(conds...))
	return e
}

// IRTableOption is the bridge to the internal clause.
func (e *ExcludeSpec) IRTableOption() ir.OpaqueClause {
	return ir.SealClause(db.Clause("CONSTRAINT", e.o))
}

// defined starts the definition of a handle. The handle itself is not changed: TableDef.Add gives the new object
// to the relation. A handle that no table has bound yet is nil.
func defined(h *ir.Object, kind ir.ObjectKind) *ir.Object {
	o := &ir.Object{Kind: kind, Own: &ir.Def{DBs: ir.PostgreSQL}}
	if h != nil {
		o.Name, o.Owner = h.Name, h.Owner
	}
	return o
}

// IRObject and IRSetObject let NewTable bind the field like a handle of the core.
func (e Exclude) IRObject() ir.OpaqueObject { return ir.SealObject(e.o) }

// IRSetObject stores the object made from the name tag.
func (e *Exclude) IRSetObject(o ir.OpaqueObject) {
	obj := ir.OpenObject(o)
	obj.Kind = ir.ObjectExclude
	e.o = obj
}

// IRConstraintRef is the bridge to the internal object.
func (e Exclude) IRConstraintRef() ir.OpaqueObject { return ir.SealObject(e.o) }

// IRConstraintDef is the bridge to the internal object.
func (e Exclude) IRConstraintDef() ir.OpaqueObject { return ir.SealObject(e.o) }

// IRConstraintTarget is the bridge to the internal object.
func (e Exclude) IRConstraintTarget() ir.OpaqueObject { return ir.SealObject(e.o) }

// IRConflictTarget is the bridge to the internal clause. The object says that this is an EXCLUDE constraint, so
// OnConflict writes ON CONSTRAINT and its name.
func (e Exclude) IRConflictTarget() ir.OpaqueClause { return ir.SealClause(db.Clause("", e.o)) }

type constraint struct{ o *ir.Object }

func (c constraint) IRConstraintRef() ir.OpaqueObject { return ir.SealObject(c.o) }
func (c constraint) IRConstraintDef() ir.OpaqueObject { return ir.SealObject(c.o) }

// NotNull defines CONSTRAINT name NOT NULL c for AddConstraint, optionally with NotValid. It needs PostgreSQL 18.
func NotNull(name string, c deform.Column) deform.ConstraintDef {
	def := &ir.Def{DBs: ir.PostgreSQL, Keys: build.Nodes(c)}
	return constraint{&ir.Object{Kind: ir.ObjectNotNull, Name: name, Owner: ir.NodeOf(c).Rel(), Own: def}}
}

// Policy is the handle of a row-level security policy, a field of a model tagged `name:"..."`.
type Policy struct{ o *ir.Object }

// PolicyRef names a policy: a Policy, or deform.Gone with its table.
type PolicyRef interface{ IRPolicyRef() ir.OpaqueObject }

// IRObject and IRSetObject let NewTable bind the field like a handle of the core.
func (p Policy) IRObject() ir.OpaqueObject { return ir.SealObject(p.o) }

// IRSetObject stores the object made from the name tag.
func (p *Policy) IRSetObject(o ir.OpaqueObject) {
	obj := ir.OpenObject(o)
	obj.Kind = ir.ObjectPolicy
	p.o = obj
}

// IRPolicyRef is the bridge to the internal object.
func (p Policy) IRPolicyRef() ir.OpaqueObject { return ir.SealObject(p.o) }

// PolicySpec is the rest of a policy definition; it goes into TableDef.Add.
type PolicySpec struct{ o *ir.Object }

// DefinePolicy defines a policy of the table.
func DefinePolicy(h Policy) *PolicySpec { return &PolicySpec{defined(h.o, ir.ObjectPolicy)} }

// ForceRowLevelSecurity makes the policies of the table hold for its owner too: CreateAll writes FORCE ROW LEVEL SECURITY
// after ENABLE, and alone when the model defines no policy. Without it the owner reads and writes every row, and so does a
// view of the owner without SecurityInvoker. Only CreateAll acts on it: a partition, or a table built another way, needs
// AlterTable(t).ForceRowLevelSecurity().
// It also filters the owner's own maintenance: a materialized view refreshed without the setting the policy reads is empty.
// CreateTable and CreatePolicy write neither ENABLE nor FORCE. Superusers and roles with BYPASSRLS are never restricted,
// and neither is a view of theirs without SecurityInvoker.
func ForceRowLevelSecurity() deform.TableOption {
	return ir.TableOption(db.Clause("FORCE ROW LEVEL SECURITY"))
}

// IRTableOption is the bridge to the internal clause.
func (p *PolicySpec) IRTableOption() ir.OpaqueClause { return ir.SealClause(db.Clause("POLICY", p.o)) }

func (p *PolicySpec) with(phrase string, args ...any) *PolicySpec {
	p.o.Own.Clauses = append(p.o.Own.Clauses, db.Clause(phrase, args...))
	return p
}

// For writes FOR command: ALL, SELECT, INSERT, UPDATE or DELETE.
func (p *PolicySpec) For(command string) *PolicySpec { return p.with("FOR", db.Keyword(command)) }

// To writes TO roles.
func (p *PolicySpec) To(roles ...deform.Role) *PolicySpec {
	names := make([]*ir.Node, len(roles))
	for i, r := range roles {
		names[i] = db.Name(string(r))
	}
	return p.with("TO", names)
}

// Restrictive writes AS RESTRICTIVE.
func (p *PolicySpec) Restrictive() *PolicySpec { return p.with("AS RESTRICTIVE") }

// Using writes USING (c), checked on rows that are read.
func (p *PolicySpec) Using(c deform.BoolExpr) *PolicySpec { return p.with("USING", c) }

// WithCheck writes WITH CHECK (c), checked on rows that are written.
func (p *PolicySpec) WithCheck(c deform.BoolExpr) *PolicySpec { return p.with("WITH CHECK", c) }

// OnCommitDrop writes ON COMMIT DROP on a PostgreSQL temporary table; requires an active transaction.
func OnCommitDrop() deform.DDLClause { return ir.DDLClause(db.Clause("ON COMMIT DROP")) }

// OnCommitDeleteRows writes ON COMMIT DELETE ROWS on a PostgreSQL temporary table; requires an active transaction.
func OnCommitDeleteRows() deform.DDLClause { return ir.DDLClause(db.Clause("ON COMMIT DELETE ROWS")) }

// OnCommitPreserveRows writes ON COMMIT PRESERVE ROWS on a PostgreSQL temporary table.
func OnCommitPreserveRows() deform.DDLClause {
	return ir.DDLClause(db.Clause("ON COMMIT PRESERVE ROWS"))
}

// CreatePolicy writes CREATE POLICY from the definition in the model.
func CreatePolicy(h Policy) *deform.CreateStmt { return create("POLICY", db.Clause("POLICY", h.o)) }

// DropPolicy writes DROP POLICY p ON its table.
func DropPolicy(p PolicyRef) *deform.DropStmt {
	return drop("POLICY", db.Clause("POLICY", p.IRPolicyRef()))
}
