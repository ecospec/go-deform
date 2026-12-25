# deform API Reference

Import path: `github.com/ecospec/go-deform`

Package deform builds SQL from typed columns and reads rows with plain Go functions.

This copy holds declarations only: values can be built and combined, but nothing renders SQL
and nothing talks to a database.

Methods whose name starts with IR are the bridge to the satellite packages of this module.
Their types live in internal packages, so application code cannot build values for them.

## Constants and Variables

```go
const Cascade = "CASCADE"
const CheckViolation
const ConnectionLost
const Deadlock
const ExclusionViolation
const ForeignKeyViolation
const InConn
const InConnTx
const InPool
const InTx
const LockTimeout
const MySQL
const NoAction = "NO ACTION"
const NotNullViolation
const ObjectExists
const OpDelete = "DELETE"
const OpInsert = "INSERT"
const OpMerge = "MERGE"
const OpSavepoint = "SAVEPOINT"
const OpSelect = "SELECT"
const OpTruncate = "TRUNCATE"
const OpTxBegin = "BEGIN"
const OpTxCommit = "COMMIT"
const OpTxRollback = "ROLLBACK"
const OpUpdate = "UPDATE"
const OtherError
const PermissionDenied
const PostgreSQL
const Public = "PUBLIC"
const QueryCanceled
const RaisedByUser
const ReadOnlyViolation
const Restrict = "RESTRICT"
const SQLite
const SampleBernoulli = "BERNOULLI"
const SampleSystem = "SYSTEM"
const SerializationFailure
const SetDefault = "SET DEFAULT"
const SetNull = "SET NULL"
const UniqueViolation
var CurrentRow
var ErrAfterCommit
var ErrAmbiguousResult
var ErrArgsInDDL
var ErrBadCursor
var ErrConcurrentTxAccess
var ErrDefinition
var ErrDetachedParam
var ErrDuplicateColumn
var ErrEmptyCond
var ErrEmptyUpdateSet
var ErrEmptyValues
var ErrForeignColumn
var ErrForeignParam
var ErrIdentifier
var ErrInconsistentRowRead
var ErrLiteral
var ErrMayBeNull
var ErrMissingRequired
var ErrMultipleRows
var ErrNeedsConn
var ErrNeedsVersion
var ErrNestedTxOptions
var ErrNoActiveTx
var ErrNoExecutor
var ErrNoRows
var ErrNotVisible
var ErrNotWritable
var ErrOperandType
var ErrOptionalCond
var ErrRawArgMismatch
var ErrReadOnlyTx
var ErrShape
var ErrStatementInTx
var ErrStmtClosed
var ErrTooManyParams
var ErrTxAborted
var ErrTxClosed
var ErrTxLost
var ErrTxRollbackOnly
var ErrUnsafeMissingWhere
var ErrUnsupportedByDialect
var ErrUnsupportedByDriver
var ErrWrongPlace
var UnboundedFollowing
var UnboundedPreceding
```

## Types

```go
type AggExpr[T any] struct { ScalarExpr[T] }
type AlterTableStmt struct
type AnyJSONPath interface { Node }
type AnyQuery interface { Statement }
type AnyRowSet interface
type Array[T any] []T
type Assignments struct
type Bindable interface
type BoolExpr struct
type BulkLoader interface { LoadData(ctx context.Context, stmt string, data io.Reader) (int64, error) }
type CaseExpr[T any] struct
type Check struct
type Client struct
type ClientOption func(*Client)
type Codec[T any] struct { Encode(v T) (driver.Value, error); Decode(src any) (T, error) }
type Col[T any] struct { ScalarExpr[T] }
type Column interface { Node; Orderable; Bindable; Info() ColumnInfo }
type ColumnInfo struct { Table string; Name string; GoType string; SQLType SQLType; Nullable bool; PrimaryKey bool; Generated bool; HasDefault bool; Marks []string }
type ColumnNamer interface { Columns() ([]string, error) }
type ColumnOption interface
type CompiledExec[P any] struct
type CompiledQuery[P, R any] struct
type ConflictBuilder struct
type ConflictTarget interface
type ConflictUpdate struct
type ConnAcquirer interface { AcquireConn(ctx context.Context) (conn TxBeginner, release func(discard bool) error, err error) }
type ConstraintDef interface { ConstraintRef }
type ConstraintInfo struct { Kind string; Name string; Columns []string; References []string; OnDelete RefAction; OnUpdate RefAction; Databases Databases }
type ConstraintRef interface
type ConstraintTarget interface
type CreateIndexStmt struct
type CreateStmt struct
type CreateTableStmt struct
type CreateViewStmt struct
type DBError struct { Kind ErrorKind; Code string; Message string; Table string; Constraint string; Columns []string }
type DDLClause interface
type Databases uint8
type DeleteClause interface
type DeleteQuery struct
type Derived struct
type DropIndexStmt struct
type DropStmt struct
type ErrorKind uint8
type Executor interface { ExecContext(ctx context.Context, query string, args ...any) (Result, error); QueryContext(ctx context.Context, query string, args ...any) (Rows, error) }
type Expr[T any] interface { Node; Null() NullScalarExpr[T] }
type External struct
type ForeignKey struct
type ForeignKeySpec struct
type FrameBound struct
type FunctionDef interface
type GeneratedSpec struct
type GoneObject struct
type GrantObject interface
type GrantStmt struct
type Hook interface { Before(ctx context.Context, info *HookInfo) (context.Context, func(HookResult)) }
type HookInfo struct { Operation OperationKind; Dialect string; Schema string; Table string; SQL string; Args []any; InTx bool; Name string; Reads []string; Targets []string; Writes bool; Places Place }
type HookResult struct { Rows int64; Err error; Expected bool; Duration time.Duration; FirstRow time.Duration }
type Index struct
type IndexDef interface { IndexRef }
type IndexInfo struct { Name string; Unique bool; Columns []string; Databases Databases }
type IndexOption interface
type IndexRef interface
type IndexSpec struct
type InsertClause interface
type InsertQuery struct
type JSONCol[T any] struct { JSONExpr[T] }
type JSONExpr[T any] struct
type JSONPath[V any] struct { NullScalarExpr[V] }
type JSONRowsExpr[T any] struct
type JSON[T any] struct { V T; Valid bool }
type Keyset struct
type ListOf[T any] struct { Derived; Value Col[T]; Ord Col[int64] }
type MergeClause interface
type MergeQuery struct
type MergeWhenMatched struct
type MergeWhenNotMatched struct
type Meta struct
type Model interface { Table; DefineTable(d *TableDef) }
type Node = ir.Expr
type NonNullExpr[T any] interface { Expr[T] }
type NullAggExpr[T any] struct { NullScalarExpr[T] }
type NullCaseExpr[T any] struct
type NullCol[T any] struct { NullScalarExpr[T] }
type NullJSONCol[T any] struct { NullJSONExpr[T] }
type NullJSONExpr[T any] struct
type NullScalarExpr[T any] struct
type NullWindowFuncExpr[T any] struct
type NullableCol interface { Column }
type NullableTypedCol[T any] interface { WritableCol[T] }
type Number interface
type Operand[T, Res any] interface { Expr[T] }
type OperationKind string
type OrderExpr struct
type Orderable interface { Asc() OrderExpr; Desc() OrderExpr }
type Page[T any] struct { Total int64; Items []T; Page int; PageSize int }
type Params[P any] struct
type PathSeg struct
type Place uint8
type PlaceReporter interface { Place() Place }
type PreparedExec[P any] struct
type PreparedQuery[P, R any] struct
type PreparedStmt interface { ExecContext(ctx context.Context, args ...any) (Result, error); QueryContext(ctx context.Context, args ...any) (Rows, error); Close() error }
type PrimaryKey struct
type Privilege string
type RawJSON []byte
type RawStatement struct
type Readable[R any] interface { Node }
type RefAction string
type RelationInfo struct { Kind string; Schema string; Name string; Columns []ColumnInfo; PrimaryKey []string; Constraints []ConstraintInfo; Indexes []IndexInfo }
type RenameTableStmt struct
type RenameViewStmt struct
type Rendered struct { SQL string; Args []any; Name string; Places Place; Writes bool; Commits bool; Rerunnable bool; Reads []string; Targets []string; MinVersion string }
type Result interface { LastInsertId() (int64, error); RowsAffected() (int64, error) }
type ResultSet struct
type ResultSetter interface { NextResultSet() bool }
type RevokeStmt struct
type Role string
type Row struct
type RowSet[S any] struct
type RowStmt[T any] struct
type RowWriter struct
type Rows interface { Next() bool; Scan(dest ...any) error; Err() error; Close() error }
type RowsOf[T any] interface { Statement }
type SQLType struct { PostgreSQL string; MySQL string; SQLite string }
type SQLTyper interface { SQLType() SQLType }
type SampleMethod string
type ScalarExpr[T any] struct
type Script struct
type ScriptError struct { Index int; SQL string; Err error }
type SecretValue struct
type SelectClause interface
type SelectQuery[T any] struct
type Shape interface { Source }
type Source interface
type Statement interface { TriggerBody }
type StmtPreparer interface { PrepareContext(ctx context.Context, query string) (PreparedStmt, error) }
type Table interface { Target }
type TableDef struct
type TableOption interface
type TableRef interface
type Target interface { Source }
type Trigger struct
type TriggerBody interface
type TriggerRef interface
type TriggerSpec struct
type TruncateStmt struct
type Tuple2[A, B any] struct { V1 A; V2 B }
type Tuple3[A, B, C any] struct { V1 A; V2 B; V3 C }
type Tuple4[A, B, C, D any] struct { V1 A; V2 B; V3 C; V4 D }
type Tuple5[A, B, C, D, E any] struct { V1 A; V2 B; V3 C; V4 D; V5 E }
type TupleExpr3[A, B, C any] struct
type TupleExpr4[A, B, C, D any] struct
type TupleExpr[A, B any] struct
type TxBeginner interface { Executor; BeginTx(ctx context.Context, opts *TxOptions) (TxSession, error) }
type TxOption func(*TxOptions)
type TxOptions struct { Isolation sql.IsolationLevel; ReadOnly bool }
type TxSession interface { Executor; Commit(ctx context.Context) error; Rollback(ctx context.Context) error }
type Unique struct
type UpdatableView struct { View }
type UpdateClause interface
type UpdateQuery struct
type View struct
type ViewDef struct
type ViewModel[S any] interface { Source; DefineView(d *ViewDef) *SelectQuery[S] }
type ViewOption interface
type ViewRef interface
type WindowDef struct
type WindowFuncExpr[T any] struct
type WindowRef interface
type WindowSpec struct
type WritableCol[T any] interface { Expr[T]; Column }
type WriteClause interface { InsertClause; UpdateClause; DeleteClause; MergeClause }
```

## Functions and Methods

```go
func (Derived) DefineTable(derivedIsReadOnly)
func (Meta) DefineTable(d *TableDef)
func (a *Array[T]) Scan(src any) error
func (a *Assignments) SetAll(as *Assignments) *Assignments
func (a *Assignments) SetDefault(c Column) *Assignments
func (a *Assignments) SetExcluded(cs ...Column) *Assignments
func (a *Assignments) SetExpr[T any](c WritableCol[T], e Expr[T]) *Assignments
func (a *Assignments) SetNull(c NullableCol) *Assignments
func (a *Assignments) SetOpt[T any](c WritableCol[T], p *T) *Assignments
func (a *Assignments) SetPtr[T any](c NullableTypedCol[T], p *T) *Assignments
func (a *Assignments) Set[GoValue_orSetExpr_orSetPtr any](c WritableCol[GoValue_orSetExpr_orSetPtr], v GoValue_orSetExpr_orSetPtr) *Assignments
func (a AggExpr[T]) Distinct() AggExpr[T]
func (a AggExpr[T]) Filter(c BoolExpr) AggExpr[T]
func (a AggExpr[T]) OrderBy(orders ...OrderExpr) AggExpr[T]
func (a AggExpr[T]) Over(w WindowRef) ScalarExpr[T]
func (a AggExpr[T]) WithinGroup(orders ...OrderExpr) ScalarExpr[T]
func (a Array[T]) Value() (driver.Value, error)
func (a NullAggExpr[T]) Distinct() NullAggExpr[T]
func (a NullAggExpr[T]) Filter(c BoolExpr) NullAggExpr[T]
func (a NullAggExpr[T]) OrderBy(orders ...OrderExpr) NullAggExpr[T]
func (a NullAggExpr[T]) Over(w WindowRef) NullScalarExpr[T]
func (a NullAggExpr[T]) WithinGroup(orders ...OrderExpr) NullScalarExpr[T]
func (b BoolExpr) As(name string) Col[bool]
func (b BoolExpr) Asc() OrderExpr
func (b BoolExpr) Desc() OrderExpr
func (b BoolExpr) IsFalse() BoolExpr
func (b BoolExpr) IsNotFalse() BoolExpr
func (b BoolExpr) IsNotTrue() BoolExpr
func (b BoolExpr) IsTrue() BoolExpr
func (b BoolExpr) Null() NullScalarExpr[bool]
func (c *CaseExpr[T]) Else(v T) ScalarExpr[T]
func (c *CaseExpr[T]) ElseExpr(e NonNullExpr[T]) ScalarExpr[T]
func (c *CaseExpr[T]) End() NullScalarExpr[T]
func (c *CaseExpr[T]) When(cond BoolExpr, v T) *CaseExpr[T]
func (c *CaseExpr[T]) WhenExpr(cond BoolExpr, e NonNullExpr[T]) *CaseExpr[T]
func (c *Client) AfterCommit(ctx context.Context, fn func(ctx context.Context) error) error
func (c *Client) AllSets(ctx context.Context, s Statement, sets ...ResultSet) error
func (c *Client) All[T any](ctx context.Context, s RowsOf[T]) ([]T, error)
func (c *Client) AlterTable(t Table) *AlterTableStmt
func (c *Client) BeginTx(ctx context.Context, opts ...TxOption) (TxSession, context.Context, error)
func (c *Client) Cols[S columnStruct](s S) *SelectQuery[S]
func (c *Client) Commented(text string) *Client
func (c *Client) CreateAll(rels ...Source) *Script
func (c *Client) CreateDatabase(name string) *CreateStmt
func (c *Client) CreateFunction(f FunctionDef) *CreateStmt
func (c *Client) CreateIndex(i IndexDef) *CreateIndexStmt
func (c *Client) CreateSchema(name string) *CreateStmt
func (c *Client) CreateTable(t Table) *CreateTableStmt
func (c *Client) CreateTableAs(t Table, q AnyQuery) *CreateTableStmt
func (c *Client) CreateTrigger(t Trigger) *CreateStmt
func (c *Client) CreateView(v ViewRef) *CreateViewStmt
func (c *Client) Database() Databases
func (c *Client) Delete(t Target) *DeleteQuery
func (c *Client) DropDatabase(name string) *DropStmt
func (c *Client) DropFunction(f FunctionDef) *DropStmt
func (c *Client) DropIndex(i IndexRef) *DropIndexStmt
func (c *Client) DropSchema(name string) *DropStmt
func (c *Client) DropTable(ts ...TableRef) *DropStmt
func (c *Client) DropTrigger(t TriggerRef) *DropStmt
func (c *Client) DropView(vs ...ViewRef) *DropStmt
func (c *Client) Exec(ctx context.Context, s Statement) (Result, error)
func (c *Client) From(s Source) *SelectQuery[struct{}]
func (c *Client) Grant(ps ...Privilege) *GrantStmt
func (c *Client) InTx(ctx context.Context) bool
func (c *Client) InlineSQL(s Statement) (string, error)
func (c *Client) Insert(t Target) *InsertQuery
func (c *Client) InsertBatch[E any](t Target, items []E, fn func(E, *RowWriter)) *InsertQuery
func (c *Client) Iter[T any](ctx context.Context, s RowsOf[T]) iter.Seq2[T, error]
func (c *Client) Merge(t Target) *MergeQuery
func (c *Client) Named(name string) *Client
func (c *Client) OneOrNil[T any](ctx context.Context, s RowsOf[T]) (T, bool, error)
func (c *Client) One[T any](ctx context.Context, s RowsOf[T]) (T, error)
func (c *Client) Raw[T any](fn func(*Row) T, sql sqltext.Constant_orUseUnsafeSQL, args ...any) *RowStmt[T]
func (c *Client) RenameTable(from TableRef, to string) *RenameTableStmt
func (c *Client) RenameView(from ViewRef, to string) *RenameViewStmt
func (c *Client) Render(s Statement) (*Rendered, error)
func (c *Client) RequireTx(ctx context.Context) error
func (c *Client) Revoke(ps ...Privilege) *RevokeStmt
func (c *Client) SQLTxFrom(ctx context.Context) (*sql.Tx, bool)
func (c *Client) Savepoint(ctx context.Context, fn func(ctx context.Context) error) error
func (c *Client) Select2[A, B any](a Readable[A], b Readable[B]) *SelectQuery[Tuple2[A, B]]
func (c *Client) Select3[A, B, C any](a Readable[A], b Readable[B], d Readable[C]) *SelectQuery[Tuple3[A, B, C]]
func (c *Client) Select4[A, B, C, D any](a Readable[A], b Readable[B], d Readable[C], e Readable[D]) *SelectQuery[Tuple4[A, B, C, D]]
func (c *Client) Select5[A, B, C, D, E any](a Readable[A], b Readable[B], d Readable[C], e Readable[D], f Readable[E]) *SelectQuery[Tuple5[A, B, C, D, E]]
func (c *Client) SelectCol[R any](e Readable[R]) *SelectQuery[R]
func (c *Client) Select[T any](fn func(*Row) T) *SelectQuery[T]
func (c *Client) ToSQL(s Statement) (string, []any, error)
func (c *Client) Truncate(ts ...Table) *TruncateStmt
func (c *Client) TxSessionFrom(ctx context.Context) (TxSession, bool)
func (c *Client) Update(t Target) *UpdateQuery
func (c *Client) With(ctes ...Source) *Client
func (c *Client) WithExecutor(exec Executor) *Client
func (c *Client) WithSchema(schema string) *Client
func (c *Client) WithinTx(ctx context.Context, fn func(ctx context.Context) error, opts ...TxOption) error
func (c *ConflictBuilder) DoNothing() *InsertQuery
func (c *ConflictBuilder) DoUpdate() *ConflictUpdate
func (c *ConflictBuilder) IndexWhere(conds ...BoolExpr) *ConflictBuilder
func (c *NullCaseExpr[T]) Else(v T) NullScalarExpr[T]
func (c *NullCaseExpr[T]) ElseExpr(e Expr[T]) NullScalarExpr[T]
func (c *NullCaseExpr[T]) End() NullScalarExpr[T]
func (c *NullCaseExpr[T]) When(cond BoolExpr, v T) *NullCaseExpr[T]
func (c *NullCaseExpr[T]) WhenExpr(cond BoolExpr, e Expr[T]) *NullCaseExpr[T]
func (c Col[T]) Info() ColumnInfo
func (c JSONCol[T]) Contains(v any) BoolExpr
func (c JSONCol[T]) Info() ColumnInfo
func (c NullCol[T]) Info() ColumnInfo
func (c NullJSONCol[T]) Contains(v any) BoolExpr
func (c NullJSONCol[T]) Info() ColumnInfo
func (d *TableDef) Add(opts ...TableOption)
func (d *TableDef) Check[H interface{ ~string | Check }](h H, cond BoolExpr)
func (d *TableDef) Column(c Column, opts ...ColumnOption)
func (d *TableDef) Comment(text string)
func (d *TableDef) CommentOn(c Column, text string)
func (d *TableDef) DefaultExpr[T any](c WritableCol[T], e Expr[T])
func (d *TableDef) Default[T any](c WritableCol[T], v T)
func (d *TableDef) ForeignKey[H interface{ ~string | ForeignKey }](h H, cols ...Column) *ForeignKeySpec
func (d *TableDef) Generated[T any](c WritableCol[T], e Expr[T]) *GeneratedSpec
func (d *TableDef) Index[H interface{ ~string | Index }](h H, keys ...Node) *IndexSpec
func (d *TableDef) On(dbs Databases, fn func(d *TableDef))
func (d *TableDef) PrimaryKey[H interface{ ~string | PrimaryKey }](h H, cols ...Column)
func (d *TableDef) Require(cols ...Column)
func (d *TableDef) Trigger[H interface{ ~string | Trigger }](h H) *TriggerSpec
func (d *TableDef) Unique[H interface{ ~string | Unique }](h H, cols ...Column)
func (e *ScriptError) Error() string
func (e *ScriptError) Unwrap() error
func (e JSONExpr[T]) As[_ lazy[T]](name string) JSONCol[T]
func (e JSONExpr[T]) Asc() OrderExpr
func (e JSONExpr[T]) Desc() OrderExpr
func (e JSONExpr[T]) IsNotNull[_ lazy[T]]() BoolExpr
func (e JSONExpr[T]) IsNull[_ lazy[T]]() BoolExpr
func (e JSONExpr[T]) JSONRemove(ps ...AnyJSONPath) JSONExpr[T]
func (e JSONExpr[T]) JSONSetExpr[V any](p JSONPath[V], x NonNullExpr[V]) JSONExpr[T]
func (e JSONExpr[T]) JSONSet[V any](p JSONPath[V], v V) JSONExpr[T]
func (e JSONExpr[T]) Null() NullScalarExpr[T]
func (e JSONExpr[T]) PathOf[ResultType any](segs ...PathSeg) JSONPath[ResultType]
func (e JSONExpr[T]) Path[ResultType any](keys ...string) JSONPath[ResultType]
func (e NullJSONExpr[T]) As[_ lazy[T]](name string) NullJSONCol[T]
func (e NullJSONExpr[T]) Asc() OrderExpr
func (e NullJSONExpr[T]) Desc() OrderExpr
func (e NullJSONExpr[T]) IsNotNull[_ lazy[T]]() BoolExpr
func (e NullJSONExpr[T]) IsNull[_ lazy[T]]() BoolExpr
func (e NullJSONExpr[T]) JSONRemove(ps ...AnyJSONPath) NullJSONExpr[T]
func (e NullJSONExpr[T]) JSONSetExpr[V any](p JSONPath[V], x NonNullExpr[V]) NullJSONExpr[T]
func (e NullJSONExpr[T]) JSONSet[V any](p JSONPath[V], v V) NullJSONExpr[T]
func (e NullJSONExpr[T]) Null() NullScalarExpr[T]
func (e NullJSONExpr[T]) PathOf[ResultType any](segs ...PathSeg) JSONPath[ResultType]
func (e NullJSONExpr[T]) Path[ResultType any](keys ...string) JSONPath[ResultType]
func (e NullScalarExpr[T]) AddExpr[E Expr[T]](x E) NullScalarExpr[T]
func (e NullScalarExpr[T]) Add[_ lazy[T]](v T) NullScalarExpr[T]
func (e NullScalarExpr[T]) As[_ lazy[T]](name string) NullCol[T]
func (e NullScalarExpr[T]) Asc() OrderExpr
func (e NullScalarExpr[T]) BetweenExpr[A, B Expr[T]](lo A, hi B) BoolExpr
func (e NullScalarExpr[T]) Between[_ lazy[T]](lo, hi T) BoolExpr
func (e NullScalarExpr[T]) CastAs[U any](t SQLType) NullScalarExpr[U]
func (e NullScalarExpr[T]) Cast[U any]() NullScalarExpr[U]
func (e NullScalarExpr[T]) Collate[_ lazy[T]](name string) NullScalarExpr[T]
func (e NullScalarExpr[T]) Desc() OrderExpr
func (e NullScalarExpr[T]) DivExpr[E Expr[T]](x E) NullScalarExpr[T]
func (e NullScalarExpr[T]) Div[_ lazy[T]](v T) NullScalarExpr[T]
func (e NullScalarExpr[T]) EqExpr[E Expr[T]](x E) BoolExpr
func (e NullScalarExpr[T]) Eq[_ lazy[T]](v T) BoolExpr
func (e NullScalarExpr[T]) GtExpr[E Expr[T]](x E) BoolExpr
func (e NullScalarExpr[T]) Gt[_ lazy[T]](v T) BoolExpr
func (e NullScalarExpr[T]) GteExpr[E Expr[T]](x E) BoolExpr
func (e NullScalarExpr[T]) Gte[_ lazy[T]](v T) BoolExpr
func (e NullScalarExpr[T]) ILikeContains[_ lazy[T]](s string) BoolExpr
func (e NullScalarExpr[T]) ILikeEscaped[_ lazy[T]](pattern, escape string) BoolExpr
func (e NullScalarExpr[T]) ILikeExpr[_ lazy[T]](x Expr[string]) BoolExpr
func (e NullScalarExpr[T]) ILikePrefix[_ lazy[T]](s string) BoolExpr
func (e NullScalarExpr[T]) ILikeSuffix[_ lazy[T]](s string) BoolExpr
func (e NullScalarExpr[T]) ILike[_ lazy[T]](pattern string) BoolExpr
func (e NullScalarExpr[T]) InExpr[_ lazy[T]](xs ...Expr[T]) BoolExpr
func (e NullScalarExpr[T]) In[SliceOrQuery interface { ~[]T | *SelectQuery[T] | *SelectQuery[*T] }](sliceOrQuery SliceOrQuery) BoolExpr
func (e NullScalarExpr[T]) IntDivExpr[E Expr[T]](x E) NullScalarExpr[T]
func (e NullScalarExpr[T]) IntDiv[_ lazy[T]](v T) NullScalarExpr[T]
func (e NullScalarExpr[T]) IsDistinctFromExpr[E Expr[T]](x E) BoolExpr
func (e NullScalarExpr[T]) IsDistinctFromPtr[_ lazy[T]](p *T) BoolExpr
func (e NullScalarExpr[T]) IsDistinctFrom[_ lazy[T]](v T) BoolExpr
func (e NullScalarExpr[T]) IsNotDistinctFromExpr[E Expr[T]](x E) BoolExpr
func (e NullScalarExpr[T]) IsNotDistinctFromPtr[_ lazy[T]](p *T) BoolExpr
func (e NullScalarExpr[T]) IsNotDistinctFrom[_ lazy[T]](v T) BoolExpr
func (e NullScalarExpr[T]) IsNotNull[_ lazy[T]]() BoolExpr
func (e NullScalarExpr[T]) IsNull[_ lazy[T]]() BoolExpr
func (e NullScalarExpr[T]) LikeContains[_ lazy[T]](s string) BoolExpr
func (e NullScalarExpr[T]) LikeEscaped[_ lazy[T]](pattern, escape string) BoolExpr
func (e NullScalarExpr[T]) LikeExpr[_ lazy[T]](x Expr[string]) BoolExpr
func (e NullScalarExpr[T]) LikePrefix[_ lazy[T]](s string) BoolExpr
func (e NullScalarExpr[T]) LikeSuffix[_ lazy[T]](s string) BoolExpr
func (e NullScalarExpr[T]) Like[_ lazy[T]](pattern string) BoolExpr
func (e NullScalarExpr[T]) LtExpr[E Expr[T]](x E) BoolExpr
func (e NullScalarExpr[T]) Lt[_ lazy[T]](v T) BoolExpr
func (e NullScalarExpr[T]) LteExpr[E Expr[T]](x E) BoolExpr
func (e NullScalarExpr[T]) Lte[_ lazy[T]](v T) BoolExpr
func (e NullScalarExpr[T]) ModExpr[E Expr[T]](x E) NullScalarExpr[T]
func (e NullScalarExpr[T]) Mod[_ lazy[T]](v T) NullScalarExpr[T]
func (e NullScalarExpr[T]) MulExpr[E Expr[T]](x E) NullScalarExpr[T]
func (e NullScalarExpr[T]) Mul[_ lazy[T]](v T) NullScalarExpr[T]
func (e NullScalarExpr[T]) NeqExpr[E Expr[T]](x E) BoolExpr
func (e NullScalarExpr[T]) Neq[_ lazy[T]](v T) BoolExpr
func (e NullScalarExpr[T]) NotBetweenExpr[A, B Expr[T]](lo A, hi B) BoolExpr
func (e NullScalarExpr[T]) NotBetween[_ lazy[T]](lo, hi T) BoolExpr
func (e NullScalarExpr[T]) NotILike[_ lazy[T]](pattern string) BoolExpr
func (e NullScalarExpr[T]) NotInExpr[_ lazy[T]](xs ...Expr[T]) BoolExpr
func (e NullScalarExpr[T]) NotIn[SliceOrQuery interface{ ~[]T | *SelectQuery[T] }](sliceOrNonNullQuery SliceOrQuery) BoolExpr
func (e NullScalarExpr[T]) NotLikeEscaped[_ lazy[T]](pattern, escape string) BoolExpr
func (e NullScalarExpr[T]) NotLikeExpr[_ lazy[T]](x Expr[string]) BoolExpr
func (e NullScalarExpr[T]) NotLike[_ lazy[T]](pattern string) BoolExpr
func (e NullScalarExpr[T]) NotNull[_ lazy[T]]() ScalarExpr[T]
func (e NullScalarExpr[T]) Null() NullScalarExpr[T]
func (e NullScalarExpr[T]) ReadAs[U any]() NullScalarExpr[U]
func (e NullScalarExpr[T]) SubExpr[E Expr[T]](x E) NullScalarExpr[T]
func (e NullScalarExpr[T]) Sub[_ lazy[T]](v T) NullScalarExpr[T]
func (e ScalarExpr[T]) AddExpr[Res any](x Operand[T, Res]) Res
func (e ScalarExpr[T]) Add[_ lazy[T]](v T) ScalarExpr[T]
func (e ScalarExpr[T]) As[_ lazy[T]](name string) Col[T]
func (e ScalarExpr[T]) Asc() OrderExpr
func (e ScalarExpr[T]) BetweenExpr[A, B Expr[T]](lo A, hi B) BoolExpr
func (e ScalarExpr[T]) Between[_ lazy[T]](lo, hi T) BoolExpr
func (e ScalarExpr[T]) CastAs[U any](t SQLType) ScalarExpr[U]
func (e ScalarExpr[T]) Cast[U any]() ScalarExpr[U]
func (e ScalarExpr[T]) Collate[_ lazy[T]](name string) ScalarExpr[T]
func (e ScalarExpr[T]) Desc() OrderExpr
func (e ScalarExpr[T]) DivExpr[E Expr[T]](x E) NullScalarExpr[T]
func (e ScalarExpr[T]) Div[_ lazy[T]](v T) NullScalarExpr[T]
func (e ScalarExpr[T]) EqExpr[E Expr[T]](x E) BoolExpr
func (e ScalarExpr[T]) Eq[_ lazy[T]](v T) BoolExpr
func (e ScalarExpr[T]) GtExpr[E Expr[T]](x E) BoolExpr
func (e ScalarExpr[T]) Gt[_ lazy[T]](v T) BoolExpr
func (e ScalarExpr[T]) GteExpr[E Expr[T]](x E) BoolExpr
func (e ScalarExpr[T]) Gte[_ lazy[T]](v T) BoolExpr
func (e ScalarExpr[T]) ILikeContains[_ lazy[T]](s string) BoolExpr
func (e ScalarExpr[T]) ILikeEscaped[_ lazy[T]](pattern, escape string) BoolExpr
func (e ScalarExpr[T]) ILikeExpr[_ lazy[T]](x Expr[string]) BoolExpr
func (e ScalarExpr[T]) ILikePrefix[_ lazy[T]](s string) BoolExpr
func (e ScalarExpr[T]) ILikeSuffix[_ lazy[T]](s string) BoolExpr
func (e ScalarExpr[T]) ILike[_ lazy[T]](pattern string) BoolExpr
func (e ScalarExpr[T]) InExpr[_ lazy[T]](xs ...Expr[T]) BoolExpr
func (e ScalarExpr[T]) In[SliceOrQuery interface { ~[]T | *SelectQuery[T] | *SelectQuery[*T] }](sliceOrQuery SliceOrQuery) BoolExpr
func (e ScalarExpr[T]) IntDivExpr[E Expr[T]](x E) NullScalarExpr[T]
func (e ScalarExpr[T]) IntDiv[_ lazy[T]](v T) NullScalarExpr[T]
func (e ScalarExpr[T]) IsDistinctFromExpr[E Expr[T]](x E) BoolExpr
func (e ScalarExpr[T]) IsDistinctFromPtr[_ lazy[T]](p *T) BoolExpr
func (e ScalarExpr[T]) IsDistinctFrom[_ lazy[T]](v T) BoolExpr
func (e ScalarExpr[T]) IsNotDistinctFromExpr[E Expr[T]](x E) BoolExpr
func (e ScalarExpr[T]) IsNotDistinctFromPtr[_ lazy[T]](p *T) BoolExpr
func (e ScalarExpr[T]) IsNotDistinctFrom[_ lazy[T]](v T) BoolExpr
func (e ScalarExpr[T]) IsNotNull[_ lazy[T]]() BoolExpr
func (e ScalarExpr[T]) IsNull[_ lazy[T]]() BoolExpr
func (e ScalarExpr[T]) LikeContains[_ lazy[T]](s string) BoolExpr
func (e ScalarExpr[T]) LikeEscaped[_ lazy[T]](pattern, escape string) BoolExpr
func (e ScalarExpr[T]) LikeExpr[_ lazy[T]](x Expr[string]) BoolExpr
func (e ScalarExpr[T]) LikePrefix[_ lazy[T]](s string) BoolExpr
func (e ScalarExpr[T]) LikeSuffix[_ lazy[T]](s string) BoolExpr
func (e ScalarExpr[T]) Like[_ lazy[T]](pattern string) BoolExpr
func (e ScalarExpr[T]) LtExpr[E Expr[T]](x E) BoolExpr
func (e ScalarExpr[T]) Lt[_ lazy[T]](v T) BoolExpr
func (e ScalarExpr[T]) LteExpr[E Expr[T]](x E) BoolExpr
func (e ScalarExpr[T]) Lte[_ lazy[T]](v T) BoolExpr
func (e ScalarExpr[T]) ModExpr[E Expr[T]](x E) NullScalarExpr[T]
func (e ScalarExpr[T]) Mod[_ lazy[T]](v T) NullScalarExpr[T]
func (e ScalarExpr[T]) MulExpr[Res any](x Operand[T, Res]) Res
func (e ScalarExpr[T]) Mul[_ lazy[T]](v T) ScalarExpr[T]
func (e ScalarExpr[T]) NeqExpr[E Expr[T]](x E) BoolExpr
func (e ScalarExpr[T]) Neq[_ lazy[T]](v T) BoolExpr
func (e ScalarExpr[T]) NotBetweenExpr[A, B Expr[T]](lo A, hi B) BoolExpr
func (e ScalarExpr[T]) NotBetween[_ lazy[T]](lo, hi T) BoolExpr
func (e ScalarExpr[T]) NotILike[_ lazy[T]](pattern string) BoolExpr
func (e ScalarExpr[T]) NotInExpr[_ lazy[T]](xs ...Expr[T]) BoolExpr
func (e ScalarExpr[T]) NotIn[SliceOrQuery interface{ ~[]T | *SelectQuery[T] }](sliceOrNonNullQuery SliceOrQuery) BoolExpr
func (e ScalarExpr[T]) NotLikeEscaped[_ lazy[T]](pattern, escape string) BoolExpr
func (e ScalarExpr[T]) NotLikeExpr[_ lazy[T]](x Expr[string]) BoolExpr
func (e ScalarExpr[T]) NotLike[_ lazy[T]](pattern string) BoolExpr
func (e ScalarExpr[T]) NotNull[_ lazy[T]]() ScalarExpr[T]
func (e ScalarExpr[T]) Null() NullScalarExpr[T]
func (e ScalarExpr[T]) ReadAs[U any]() ScalarExpr[U]
func (e ScalarExpr[T]) SubExpr[Res any](x Operand[T, Res]) Res
func (e ScalarExpr[T]) Sub[_ lazy[T]](v T) ScalarExpr[T]
func (f *ForeignKeySpec) Deferrable() *ForeignKeySpec
func (f *ForeignKeySpec) InitiallyDeferred() *ForeignKeySpec
func (f *ForeignKeySpec) OnDelete(a RefAction, cols ...Column) *ForeignKeySpec
func (f *ForeignKeySpec) OnUpdate(a RefAction) *ForeignKeySpec
func (f *ForeignKeySpec) References(cols ...Column) *ForeignKeySpec
func (f NullWindowFuncExpr[T]) IgnoreNulls() NullWindowFuncExpr[T]
func (f NullWindowFuncExpr[T]) Over(w WindowRef) NullScalarExpr[T]
func (f NullWindowFuncExpr[T]) RespectNulls() NullWindowFuncExpr[T]
func (f WindowFuncExpr[T]) Over(w WindowRef) ScalarExpr[T]
func (g *GeneratedSpec) Stored()
func (g *GeneratedSpec) Virtual()
func (i *IndexSpec) Add(opts ...IndexOption) *IndexSpec
func (i *IndexSpec) Comment(text string) *IndexSpec
func (i *IndexSpec) Include(cols ...Column) *IndexSpec
func (i *IndexSpec) Unique() *IndexSpec
func (i *IndexSpec) Using(method string) *IndexSpec
func (i *IndexSpec) Where(conds ...BoolExpr) *IndexSpec
func (j *JSON[T]) Scan(src any) error
func (j *JSON[T]) UnmarshalJSON(data []byte) error
func (j *JSON[T]) UnmarshalJSONFrom(dec *jsontext.Decoder) error
func (j JSON[T]) MarshalJSON() ([]byte, error)
func (j JSON[T]) MarshalJSONTo(enc *jsontext.Encoder) error
func (j JSON[T]) Value() (driver.Value, error)
func (k *Keyset) After(cursor string) BoolExpr
func (k *Keyset) Cursor(r *Row) string
func (k *Keyset) Orders() []OrderExpr
func (k *Keyset) Reverse() *Keyset
func (m *MergeWhenMatched) Delete() *MergeQuery
func (m *MergeWhenMatched) DoNothing() *MergeQuery
func (m *MergeWhenMatched) Update(as *Assignments) *MergeQuery
func (m *MergeWhenNotMatched) DoNothing() *MergeQuery
func (m *MergeWhenNotMatched) Insert(as *Assignments) *MergeQuery
func (m *MergeWhenNotMatched) InsertDefaultValues() *MergeQuery
func (o OrderExpr) NullsFirst() OrderExpr
func (o OrderExpr) NullsLast() OrderExpr
func (o OrderExpr) Using(op string) OrderExpr
func (p *Params[P]) Arg[V any](get func(P) V) ScalarExpr[V]
func (p *Params[P]) Value() ScalarExpr[P]
func (q *CompiledExec[P]) Exec(ctx context.Context, p P) (Result, error)
func (q *CompiledExec[P]) Prepare(ctx context.Context) (*PreparedExec[P], error)
func (q *CompiledExec[P]) ToSQL(p P) (string, []any, error)
func (q *CompiledExec[P]) WithClient(c *Client) *CompiledExec[P]
func (q *CompiledQuery[P, R]) All[_ lazy[R]](ctx context.Context, p P) ([]R, error)
func (q *CompiledQuery[P, R]) Iter[_ lazy[R]](ctx context.Context, p P) iter.Seq2[R, error]
func (q *CompiledQuery[P, R]) OneOrNil[_ lazy[R]](ctx context.Context, p P) (R, bool, error)
func (q *CompiledQuery[P, R]) One[_ lazy[R]](ctx context.Context, p P) (R, error)
func (q *CompiledQuery[P, R]) Prepare(ctx context.Context) (*PreparedQuery[P, R], error)
func (q *CompiledQuery[P, R]) ToSQL(p P) (string, []any, error)
func (q *CompiledQuery[P, R]) WithClient(c *Client) *CompiledQuery[P, R]
func (q *DeleteQuery) AllowGlobal() *DeleteQuery
func (q *DeleteQuery) AllowUnscoped(ts ...Source) *DeleteQuery
func (q *DeleteQuery) Exec(ctx context.Context) (Result, error)
func (q *DeleteQuery) Ext(cs ...DeleteClause) *DeleteQuery
func (q *DeleteQuery) Join(s Source, on BoolExpr) *DeleteQuery
func (q *DeleteQuery) LeftJoin(s Source, on BoolExpr) *DeleteQuery
func (q *DeleteQuery) Limit(n int) *DeleteQuery
func (q *DeleteQuery) OrderBy(orders ...OrderExpr) *DeleteQuery
func (q *DeleteQuery) ReturningAs[S shapeStruct](name string, s S) S
func (q *DeleteQuery) ReturningCol[R any](e Readable[R]) *RowStmt[R]
func (q *DeleteQuery) Returning[T any](fn func(*Row) T) *RowStmt[T]
func (q *DeleteQuery) ToSQL() (string, []any, error)
func (q *DeleteQuery) Using(s Source) *DeleteQuery
func (q *DeleteQuery) Where(conds ...BoolExpr) *DeleteQuery
func (q *InsertQuery) AllowUnscoped(ts ...Source) *InsertQuery
func (q *InsertQuery) DefaultValues() *InsertQuery
func (q *InsertQuery) Exec(ctx context.Context) (Result, error)
func (q *InsertQuery) Ext(cs ...InsertClause) *InsertQuery
func (q *InsertQuery) OnConflict(target ...ConflictTarget) *ConflictBuilder
func (q *InsertQuery) OnDuplicateKeyUpdate() *ConflictUpdate
func (q *InsertQuery) OverridingSystemValue() *InsertQuery
func (q *InsertQuery) OverridingUserValue() *InsertQuery
func (q *InsertQuery) ReturningAs[S shapeStruct](name string, s S) S
func (q *InsertQuery) ReturningCol[R any](e Readable[R]) *RowStmt[R]
func (q *InsertQuery) Returning[T any](fn func(*Row) T) *RowStmt[T]
func (q *InsertQuery) Rows(rs AnyRowSet) *InsertQuery
func (q *InsertQuery) Select(body *SelectQuery[struct{}]) *InsertQuery
func (q *InsertQuery) SetAll(as *Assignments) *InsertQuery
func (q *InsertQuery) SetDefault(c Column) *InsertQuery
func (q *InsertQuery) SetExpr[T any](c WritableCol[T], e Expr[T]) *InsertQuery
func (q *InsertQuery) SetNull(c NullableCol) *InsertQuery
func (q *InsertQuery) SetOpt[T any](c WritableCol[T], p *T) *InsertQuery
func (q *InsertQuery) SetPtr[T any](c NullableTypedCol[T], p *T) *InsertQuery
func (q *InsertQuery) Set[GoValue_orSetExpr_orSetPtr any](c WritableCol[GoValue_orSetExpr_orSetPtr], v GoValue_orSetExpr_orSetPtr) *InsertQuery
func (q *InsertQuery) ToSQL() (string, []any, error)
func (q *MergeQuery) AllowUnscoped(ts ...Source) *MergeQuery
func (q *MergeQuery) Exec(ctx context.Context) (Result, error)
func (q *MergeQuery) Ext(cs ...MergeClause) *MergeQuery
func (q *MergeQuery) ReturningAs[S shapeStruct](name string, s S) S
func (q *MergeQuery) ReturningCol[R any](e Readable[R]) *RowStmt[R]
func (q *MergeQuery) Returning[T any](fn func(*Row) T) *RowStmt[T]
func (q *MergeQuery) ToSQL() (string, []any, error)
func (q *MergeQuery) Using(s Source, on BoolExpr) *MergeQuery
func (q *MergeQuery) WhenMatched() *MergeWhenMatched
func (q *MergeQuery) WhenMatchedAnd(c BoolExpr) *MergeWhenMatched
func (q *MergeQuery) WhenNotMatched() *MergeWhenNotMatched
func (q *MergeQuery) WhenNotMatchedAnd(c BoolExpr) *MergeWhenNotMatched
func (q *MergeQuery) WhenNotMatchedBySource() *MergeWhenMatched
func (q *MergeQuery) WhenNotMatchedBySourceAnd(c BoolExpr) *MergeWhenMatched
func (q *PreparedExec[P]) Close() error
func (q *PreparedExec[P]) Exec(ctx context.Context, p P) (Result, error)
func (q *PreparedExec[P]) ToSQL(p P) (string, []any, error)
func (q *PreparedQuery[P, R]) All[_ lazy[R]](ctx context.Context, p P) ([]R, error)
func (q *PreparedQuery[P, R]) Close() error
func (q *PreparedQuery[P, R]) Iter[_ lazy[R]](ctx context.Context, p P) iter.Seq2[R, error]
func (q *PreparedQuery[P, R]) OneOrNil[_ lazy[R]](ctx context.Context, p P) (R, bool, error)
func (q *PreparedQuery[P, R]) One[_ lazy[R]](ctx context.Context, p P) (R, error)
func (q *PreparedQuery[P, R]) ToSQL(p P) (string, []any, error)
func (q *RowStmt[T]) All[_ lazy[T]](ctx context.Context) ([]T, error)
func (q *RowStmt[T]) Iter[_ lazy[T]](ctx context.Context) iter.Seq2[T, error]
func (q *RowStmt[T]) OneOrNil[_ lazy[T]](ctx context.Context) (T, bool, error)
func (q *RowStmt[T]) One[_ lazy[T]](ctx context.Context) (T, error)
func (q *RowStmt[T]) ToSQL() (string, []any, error)
func (q *SelectQuery[T]) All[_ lazy[T]](ctx context.Context) ([]T, error)
func (q *SelectQuery[T]) AllowUnscoped[_ lazy[T]](ts ...Source) *SelectQuery[T]
func (q *SelectQuery[T]) As[S shapeOf[T]](name string) T
func (q *SelectQuery[T]) Cols[S columnStruct](s S) *SelectQuery[S]
func (q *SelectQuery[T]) Count[_ lazy[T]](ctx context.Context) (int64, error)
func (q *SelectQuery[T]) CrossJoinLateral[_ lazy[T]](s Source) *SelectQuery[T]
func (q *SelectQuery[T]) CrossJoin[_ lazy[T]](s Source) *SelectQuery[T]
func (q *SelectQuery[T]) DistinctOn[_ lazy[T]](es ...Node) *SelectQuery[T]
func (q *SelectQuery[T]) Distinct[_ lazy[T]]() *SelectQuery[T]
func (q *SelectQuery[T]) ExceptAll[_ lazy[T]](o *SelectQuery[T]) *SelectQuery[T]
func (q *SelectQuery[T]) Except[_ lazy[T]](o *SelectQuery[T]) *SelectQuery[T]
func (q *SelectQuery[T]) Exists[_ lazy[T]](ctx context.Context) (bool, error)
func (q *SelectQuery[T]) Ext[_ lazy[T]](cs ...SelectClause) *SelectQuery[T]
func (q *SelectQuery[T]) FetchFirstWithTies[_ lazy[T]](n int) *SelectQuery[T]
func (q *SelectQuery[T]) FetchFirst[_ lazy[T]](n int) *SelectQuery[T]
func (q *SelectQuery[T]) ForKeyShare[_ lazy[T]]() *SelectQuery[T]
func (q *SelectQuery[T]) ForNoKeyUpdate[_ lazy[T]]() *SelectQuery[T]
func (q *SelectQuery[T]) ForShare[_ lazy[T]]() *SelectQuery[T]
func (q *SelectQuery[T]) ForUpdate[_ lazy[T]]() *SelectQuery[T]
func (q *SelectQuery[T]) FromLateral[_ lazy[T]](s Source) *SelectQuery[T]
func (q *SelectQuery[T]) From[_ lazy[T]](s Source) *SelectQuery[T]
func (q *SelectQuery[T]) FullJoinUsing[_ lazy[T]](s Source, cols ...Column) *SelectQuery[T]
func (q *SelectQuery[T]) FullJoin[_ lazy[T]](s Source, on BoolExpr) *SelectQuery[T]
func (q *SelectQuery[T]) GroupBy[_ lazy[T]](es ...Node) *SelectQuery[T]
func (q *SelectQuery[T]) Having[_ lazy[T]](conds ...BoolExpr) *SelectQuery[T]
func (q *SelectQuery[T]) IntersectAll[_ lazy[T]](o *SelectQuery[T]) *SelectQuery[T]
func (q *SelectQuery[T]) Intersect[_ lazy[T]](o *SelectQuery[T]) *SelectQuery[T]
func (q *SelectQuery[T]) Iter[_ lazy[T]](ctx context.Context) iter.Seq2[T, error]
func (q *SelectQuery[T]) JoinLateral[_ lazy[T]](s Source, on BoolExpr) *SelectQuery[T]
func (q *SelectQuery[T]) JoinUsing[_ lazy[T]](s Source, cols ...Column) *SelectQuery[T]
func (q *SelectQuery[T]) Join[_ lazy[T]](s Source, on BoolExpr) *SelectQuery[T]
func (q *SelectQuery[T]) LeftJoinLateral[_ lazy[T]](s Source, on BoolExpr) *SelectQuery[T]
func (q *SelectQuery[T]) LeftJoinUsing[_ lazy[T]](s Source, cols ...Column) *SelectQuery[T]
func (q *SelectQuery[T]) LeftJoin[_ lazy[T]](s Source, on BoolExpr) *SelectQuery[T]
func (q *SelectQuery[T]) LimitExpr[_ lazy[T]](n Expr[int]) *SelectQuery[T]
func (q *SelectQuery[T]) Limit[_ lazy[T]](n int) *SelectQuery[T]
func (q *SelectQuery[T]) NaturalFullJoin[_ lazy[T]](s Source) *SelectQuery[T]
func (q *SelectQuery[T]) NaturalJoin[_ lazy[T]](s Source) *SelectQuery[T]
func (q *SelectQuery[T]) NaturalLeftJoin[_ lazy[T]](s Source) *SelectQuery[T]
func (q *SelectQuery[T]) NaturalRightJoin[_ lazy[T]](s Source) *SelectQuery[T]
func (q *SelectQuery[T]) NoWait[_ lazy[T]]() *SelectQuery[T]
func (q *SelectQuery[T]) Of[_ lazy[T]](ts ...Source) *SelectQuery[T]
func (q *SelectQuery[T]) OffsetExpr[_ lazy[T]](n Expr[int]) *SelectQuery[T]
func (q *SelectQuery[T]) Offset[_ lazy[T]](n int) *SelectQuery[T]
func (q *SelectQuery[T]) OneOrNil[_ lazy[T]](ctx context.Context) (T, bool, error)
func (q *SelectQuery[T]) One[_ lazy[T]](ctx context.Context) (T, error)
func (q *SelectQuery[T]) OrderBy[_ lazy[T]](orders ...OrderExpr) *SelectQuery[T]
func (q *SelectQuery[T]) Page[_ lazy[T]](ctx context.Context, page, pageSize int) (Page[T], error)
func (q *SelectQuery[T]) RightJoinUsing[_ lazy[T]](s Source, cols ...Column) *SelectQuery[T]
func (q *SelectQuery[T]) RightJoin[_ lazy[T]](s Source, on BoolExpr) *SelectQuery[T]
func (q *SelectQuery[T]) SelectCol[R any](e Readable[R]) *SelectQuery[R]
func (q *SelectQuery[T]) Select[U any](fn func(*Row) U) *SelectQuery[U]
func (q *SelectQuery[T]) SkipLocked[_ lazy[T]]() *SelectQuery[T]
func (q *SelectQuery[T]) ToCountSQL[_ lazy[T]]() (string, []any, error)
func (q *SelectQuery[T]) ToSQL() (string, []any, error)
func (q *SelectQuery[T]) UnionAll[_ lazy[T]](o *SelectQuery[T]) *SelectQuery[T]
func (q *SelectQuery[T]) Union[_ lazy[T]](o *SelectQuery[T]) *SelectQuery[T]
func (q *SelectQuery[T]) Where[_ lazy[T]](conds ...BoolExpr) *SelectQuery[T]
func (q *SelectQuery[T]) Window[_ lazy[T]](ws ...*WindowDef) *SelectQuery[T]
func (q *SelectQuery[T]) With[_ lazy[T]](ctes ...Source) *SelectQuery[T]
func (q *UpdateQuery) AllowEmptySet() *UpdateQuery
func (q *UpdateQuery) AllowGlobal() *UpdateQuery
func (q *UpdateQuery) AllowUnscoped(ts ...Source) *UpdateQuery
func (q *UpdateQuery) Exec(ctx context.Context) (Result, error)
func (q *UpdateQuery) Ext(cs ...UpdateClause) *UpdateQuery
func (q *UpdateQuery) From(s Source) *UpdateQuery
func (q *UpdateQuery) Join(s Source, on BoolExpr) *UpdateQuery
func (q *UpdateQuery) LeftJoin(s Source, on BoolExpr) *UpdateQuery
func (q *UpdateQuery) Limit(n int) *UpdateQuery
func (q *UpdateQuery) OrderBy(orders ...OrderExpr) *UpdateQuery
func (q *UpdateQuery) ReturningAs[S shapeStruct](name string, s S) S
func (q *UpdateQuery) ReturningCol[R any](e Readable[R]) *RowStmt[R]
func (q *UpdateQuery) Returning[T any](fn func(*Row) T) *RowStmt[T]
func (q *UpdateQuery) SetAll(as *Assignments) *UpdateQuery
func (q *UpdateQuery) SetDefault(c Column) *UpdateQuery
func (q *UpdateQuery) SetExpr[T any](c WritableCol[T], e Expr[T]) *UpdateQuery
func (q *UpdateQuery) SetNull(c NullableCol) *UpdateQuery
func (q *UpdateQuery) SetOpt[T any](c WritableCol[T], p *T) *UpdateQuery
func (q *UpdateQuery) SetPtr[T any](c NullableTypedCol[T], p *T) *UpdateQuery
func (q *UpdateQuery) Set[GoValue_orSetExpr_orSetPtr any](c WritableCol[GoValue_orSetExpr_orSetPtr], v GoValue_orSetExpr_orSetPtr) *UpdateQuery
func (q *UpdateQuery) ToSQL() (string, []any, error)
func (q *UpdateQuery) Where(conds ...BoolExpr) *UpdateQuery
func (r *RawJSON) Scan(src any) error
func (r *RawJSON) UnmarshalJSON(data []byte) error
func (r *RawStatement) AllowInTx() *RawStatement
func (r *Row) GetMap[R, O any](e Readable[R], fn func(R) (O, error)) (v O)
func (r *Row) GetNull[T any](e Expr[T]) (v sql.Null[T])
func (r *Row) GetPtr[T any](e Expr[T]) (p *T)
func (r *Row) Get[R any](e Readable[R]) R
func (r *Row) IsPlanning() bool
func (r *Row) Nullable[K, T any](key NonNullExpr[K], fn func(*Row) T) *T
func (r *Row) SetErr(err error)
func (r *RowSet[S]) As[D shapeOf[S]](name string) S
func (r *RowSet[S]) Close()
func (r RawJSON) MarshalJSON() ([]byte, error)
func (r RawJSON) Value() (driver.Value, error)
func (s *AlterTableStmt) AddColumn(c Column) *AlterTableStmt
func (s *AlterTableStmt) AddConstraint(cs ...ConstraintDef) *AlterTableStmt
func (s *AlterTableStmt) AddIndex(i IndexDef) *AlterTableStmt
func (s *AlterTableStmt) DefaultNull() *AlterTableStmt
func (s *AlterTableStmt) DisableRowLevelSecurity() *AlterTableStmt
func (s *AlterTableStmt) DropColumn(old string) *AlterTableStmt
func (s *AlterTableStmt) DropConstraint(c ConstraintRef) *AlterTableStmt
func (s *AlterTableStmt) DropDefault(c Column) *AlterTableStmt
func (s *AlterTableStmt) DropIndex(i IndexRef) *AlterTableStmt
func (s *AlterTableStmt) DropNotNull(c Column) *AlterTableStmt
func (s *AlterTableStmt) EnableRowLevelSecurity() *AlterTableStmt
func (s *AlterTableStmt) Exec(ctx context.Context) (Result, error)
func (s *AlterTableStmt) Ext(cs ...DDLClause) *AlterTableStmt
func (s *AlterTableStmt) ForceRowLevelSecurity() *AlterTableStmt
func (s *AlterTableStmt) ModifyColumn(c Column) *AlterTableStmt
func (s *AlterTableStmt) NoForceRowLevelSecurity() *AlterTableStmt
func (s *AlterTableStmt) NotValid() *AlterTableStmt
func (s *AlterTableStmt) Null() *AlterTableStmt
func (s *AlterTableStmt) RenameColumn(old string, to Column) *AlterTableStmt
func (s *AlterTableStmt) RenameConstraint(from, to ConstraintRef) *AlterTableStmt
func (s *AlterTableStmt) RenameIndex(from, to IndexRef) *AlterTableStmt
func (s *AlterTableStmt) SetDefault(c Column) *AlterTableStmt
func (s *AlterTableStmt) SetNotNull(c Column) *AlterTableStmt
func (s *AlterTableStmt) SetType(c Column) *AlterTableStmt
func (s *AlterTableStmt) ToSQL() (string, []any, error)
func (s *AlterTableStmt) Using(e Node) *AlterTableStmt
func (s *AlterTableStmt) ValidateConstraint(c ConstraintDef) *AlterTableStmt
func (s *CreateIndexStmt) Concurrently() *CreateIndexStmt
func (s *CreateIndexStmt) Exec(ctx context.Context) (Result, error)
func (s *CreateIndexStmt) Ext(cs ...DDLClause) *CreateIndexStmt
func (s *CreateIndexStmt) IfNotExists() *CreateIndexStmt
func (s *CreateIndexStmt) ToSQL() (string, []any, error)
func (s *CreateStmt) Exec(ctx context.Context) (Result, error)
func (s *CreateStmt) Ext(cs ...DDLClause) *CreateStmt
func (s *CreateStmt) IfNotExists() *CreateStmt
func (s *CreateStmt) OrReplace() *CreateStmt
func (s *CreateStmt) ToSQL() (string, []any, error)
func (s *CreateTableStmt) Exec(ctx context.Context) (Result, error)
func (s *CreateTableStmt) Ext(cs ...DDLClause) *CreateTableStmt
func (s *CreateTableStmt) IfNotExists() *CreateTableStmt
func (s *CreateTableStmt) OmitForeignKeys() *CreateTableStmt
func (s *CreateTableStmt) ToSQL() (string, []any, error)
func (s *CreateTableStmt) WithIndexes() *CreateTableStmt
func (s *CreateViewStmt) Exec(ctx context.Context) (Result, error)
func (s *CreateViewStmt) Ext(cs ...DDLClause) *CreateViewStmt
func (s *CreateViewStmt) IfNotExists() *CreateViewStmt
func (s *CreateViewStmt) OrReplace() *CreateViewStmt
func (s *CreateViewStmt) ToSQL() (string, []any, error)
func (s *DropIndexStmt) Cascade() *DropIndexStmt
func (s *DropIndexStmt) Concurrently() *DropIndexStmt
func (s *DropIndexStmt) Exec(ctx context.Context) (Result, error)
func (s *DropIndexStmt) Ext(cs ...DDLClause) *DropIndexStmt
func (s *DropIndexStmt) IfExists() *DropIndexStmt
func (s *DropIndexStmt) ToSQL() (string, []any, error)
func (s *DropStmt) Cascade() *DropStmt
func (s *DropStmt) Exec(ctx context.Context) (Result, error)
func (s *DropStmt) Ext(cs ...DDLClause) *DropStmt
func (s *DropStmt) IfExists() *DropStmt
func (s *DropStmt) ToSQL() (string, []any, error)
func (s *GrantStmt) Exec(ctx context.Context) (Result, error)
func (s *GrantStmt) On(o GrantObject, cols ...Column) *GrantStmt
func (s *GrantStmt) OnSchema(name string) *GrantStmt
func (s *GrantStmt) To(roles ...Role) *GrantStmt
func (s *GrantStmt) ToSQL() (string, []any, error)
func (s *GrantStmt) WithGrantOption() *GrantStmt
func (s *RenameTableStmt) And(from TableRef, to string) *RenameTableStmt
func (s *RenameTableStmt) Exec(ctx context.Context) (Result, error)
func (s *RenameTableStmt) ToSQL() (string, []any, error)
func (s *RenameViewStmt) Exec(ctx context.Context) (Result, error)
func (s *RenameViewStmt) ToSQL() (string, []any, error)
func (s *RevokeStmt) Cascade() *RevokeStmt
func (s *RevokeStmt) Exec(ctx context.Context) (Result, error)
func (s *RevokeStmt) From(roles ...Role) *RevokeStmt
func (s *RevokeStmt) On(o GrantObject, cols ...Column) *RevokeStmt
func (s *RevokeStmt) OnSchema(name string) *RevokeStmt
func (s *RevokeStmt) ToSQL() (string, []any, error)
func (s *Script) Exec(ctx context.Context) error
func (s *Script) IfNotExists() *Script
func (s *Script) SQL() (string, error)
func (s *Script) Statements() ([]Statement, error)
func (s *TruncateStmt) Cascade() *TruncateStmt
func (s *TruncateStmt) Exec(ctx context.Context) (Result, error)
func (s *TruncateStmt) RestartIdentity() *TruncateStmt
func (s *TruncateStmt) ToSQL() (string, []any, error)
func (t *TriggerSpec) After() *TriggerSpec
func (t *TriggerSpec) Before() *TriggerSpec
func (t *TriggerSpec) Delete() *TriggerSpec
func (t *TriggerSpec) Do(body ...TriggerBody) *TriggerSpec
func (t *TriggerSpec) ForEachStatement() *TriggerSpec
func (t *TriggerSpec) Insert() *TriggerSpec
func (t *TriggerSpec) InsteadOf() *TriggerSpec
func (t *TriggerSpec) Temp() *TriggerSpec
func (t *TriggerSpec) Update() *TriggerSpec
func (t *TriggerSpec) UpdateOf(cols ...Column) *TriggerSpec
func (t *TriggerSpec) When(c BoolExpr) *TriggerSpec
func (t Tuple2[A, B]) Unpack() (A, B)
func (t Tuple3[A, B, C]) Unpack() (A, B, C)
func (t Tuple4[A, B, C, D]) Unpack() (A, B, C, D)
func (t Tuple5[A, B, C, D, E]) Unpack() (A, B, C, D, E)
func (t TupleExpr3[A, B, C]) Eq(a A, b B, c C) BoolExpr
func (t TupleExpr3[A, B, C]) EqExpr(o TupleExpr3[A, B, C]) BoolExpr
func (t TupleExpr3[A, B, C]) Gt(a A, b B, c C) BoolExpr
func (t TupleExpr3[A, B, C]) Gte(a A, b B, c C) BoolExpr
func (t TupleExpr3[A, B, C]) In[SliceOrQuery interface { ~[]Tuple3[A, B, C] | *SelectQuery[Tuple3[A, B, C]] }](rowsOrQuery SliceOrQuery) BoolExpr
func (t TupleExpr3[A, B, C]) Lt(a A, b B, c C) BoolExpr
func (t TupleExpr3[A, B, C]) Lte(a A, b B, c C) BoolExpr
func (t TupleExpr3[A, B, C]) Neq(a A, b B, c C) BoolExpr
func (t TupleExpr3[A, B, C]) NotIn[SliceOrQuery interface { ~[]Tuple3[A, B, C] | *SelectQuery[Tuple3[A, B, C]] }](rowsOrQuery SliceOrQuery) BoolExpr
func (t TupleExpr4[A, B, C, D]) Eq(a A, b B, c C, d D) BoolExpr
func (t TupleExpr4[A, B, C, D]) EqExpr(o TupleExpr4[A, B, C, D]) BoolExpr
func (t TupleExpr4[A, B, C, D]) Gt(a A, b B, c C, d D) BoolExpr
func (t TupleExpr4[A, B, C, D]) Gte(a A, b B, c C, d D) BoolExpr
func (t TupleExpr4[A, B, C, D]) In[SliceOrQuery interface { ~[]Tuple4[A, B, C, D] | *SelectQuery[Tuple4[A, B, C, D]] }](rowsOrQuery SliceOrQuery) BoolExpr
func (t TupleExpr4[A, B, C, D]) Lt(a A, b B, c C, d D) BoolExpr
func (t TupleExpr4[A, B, C, D]) Lte(a A, b B, c C, d D) BoolExpr
func (t TupleExpr4[A, B, C, D]) Neq(a A, b B, c C, d D) BoolExpr
func (t TupleExpr4[A, B, C, D]) NotIn[SliceOrQuery interface { ~[]Tuple4[A, B, C, D] | *SelectQuery[Tuple4[A, B, C, D]] }](rowsOrQuery SliceOrQuery) BoolExpr
func (t TupleExpr[A, B]) Eq(a A, b B) BoolExpr
func (t TupleExpr[A, B]) EqExpr(o TupleExpr[A, B]) BoolExpr
func (t TupleExpr[A, B]) Gt(a A, b B) BoolExpr
func (t TupleExpr[A, B]) Gte(a A, b B) BoolExpr
func (t TupleExpr[A, B]) In[SliceOrQuery interface { ~[]Tuple2[A, B] | *SelectQuery[Tuple2[A, B]] }](rowsOrQuery SliceOrQuery) BoolExpr
func (t TupleExpr[A, B]) Lt(a A, b B) BoolExpr
func (t TupleExpr[A, B]) Lte(a A, b B) BoolExpr
func (t TupleExpr[A, B]) Neq(a A, b B) BoolExpr
func (t TupleExpr[A, B]) NotIn[SliceOrQuery interface { ~[]Tuple2[A, B] | *SelectQuery[Tuple2[A, B]] }](rowsOrQuery SliceOrQuery) BoolExpr
func (u *ConflictUpdate) Exec(ctx context.Context) (Result, error)
func (u *ConflictUpdate) OnConflict(target ...ConflictTarget) *ConflictBuilder
func (u *ConflictUpdate) ReturningAs[S shapeStruct](name string, s S) S
func (u *ConflictUpdate) ReturningCol[R any](e Readable[R]) *RowStmt[R]
func (u *ConflictUpdate) Returning[T any](fn func(*Row) T) *RowStmt[T]
func (u *ConflictUpdate) SetAll(as *Assignments) *ConflictUpdate
func (u *ConflictUpdate) SetDefault(c Column) *ConflictUpdate
func (u *ConflictUpdate) SetExcluded(cs ...Column) *ConflictUpdate
func (u *ConflictUpdate) SetExpr[T any](c WritableCol[T], e Expr[T]) *ConflictUpdate
func (u *ConflictUpdate) SetNull(c NullableCol) *ConflictUpdate
func (u *ConflictUpdate) SetOpt[T any](c WritableCol[T], p *T) *ConflictUpdate
func (u *ConflictUpdate) SetPtr[T any](c NullableTypedCol[T], p *T) *ConflictUpdate
func (u *ConflictUpdate) Set[GoValue_orSetExpr_orSetPtr any](c WritableCol[GoValue_orSetExpr_orSetPtr], v GoValue_orSetExpr_orSetPtr) *ConflictUpdate
func (u *ConflictUpdate) ToSQL() (string, []any, error)
func (u *ConflictUpdate) Where(conds ...BoolExpr) *ConflictUpdate
func (v *ViewDef) Add(opts ...ViewOption)
func (v *ViewDef) Comment(text string)
func (v *ViewDef) Index[H interface{ ~string | Index }](h H, keys ...Node) *IndexSpec
func (v *ViewDef) On(dbs Databases, fn func(v *ViewDef))
func (v *ViewDef) Require(cols ...Column)
func (v *ViewDef) Trigger[H interface{ ~string | Trigger }](h H) *TriggerSpec
func (w *RowWriter) SetDefault(c Column)
func (w *RowWriter) SetErr(err error)
func (w *RowWriter) SetExpr[T any](c WritableCol[T], e Expr[T])
func (w *RowWriter) SetNull(c NullableCol)
func (w *RowWriter) SetOrDefault[T any](c WritableCol[T], p *T)
func (w *RowWriter) SetPtr[T any](c NullableTypedCol[T], p *T)
func (w *RowWriter) Set[GoValue_orSetExpr_orSetPtr any](c WritableCol[GoValue_orSetExpr_orSetPtr], v GoValue_orSetExpr_orSetPtr)
func (w WindowSpec) ExcludeCurrentRow() WindowSpec
func (w WindowSpec) ExcludeGroup() WindowSpec
func (w WindowSpec) ExcludeNoOthers() WindowSpec
func (w WindowSpec) ExcludeTies() WindowSpec
func (w WindowSpec) GroupsBetween(start, end FrameBound) WindowSpec
func (w WindowSpec) Inherit(base *WindowDef) WindowSpec
func (w WindowSpec) OrderBy(orders ...OrderExpr) WindowSpec
func (w WindowSpec) PartitionBy(es ...Node) WindowSpec
func (w WindowSpec) RangeBetween(start, end FrameBound) WindowSpec
func (w WindowSpec) RowsBetween(start, end FrameBound) WindowSpec
func Alias[S Source](s S, alias string) S
func And(conds ...BoolExpr) BoolExpr
func AsDBError(err error) (DBError, bool)
func Assign() *Assignments
func At(i int) PathSeg
func AtLast() PathSeg
func BoolFromNode(n Node) BoolExpr
func ByDatabase[T any](branches ...NonNullExpr[T]) ScalarExpr[T]
func CTE(name string, stmt Statement) Source
func Case[ResultType any]() *CaseExpr[ResultType]
func Cols[S columnStruct](s S) *SelectQuery[S]
func ColumnByName(s Source, name string) (Column, bool)
func Columns(s Source) []Column
func ColumnsDiffer(a, b Column) BoolExpr
func CompileExec[P any](build func(*Params[P]) Statement) (*CompiledExec[P], error)
func CompileReturning[P, R any](build func(*Params[P]) *RowStmt[R]) (*CompiledQuery[P, R], error)
func CompileSelect[P, R any](build func(*Params[P]) *SelectQuery[R]) (*CompiledQuery[P, R], error)
func Cond(e Expr[bool]) BoolExpr
func Cycle(r Source, mark, path Column, cols ...Column) Source
func Delete(t Target) *DeleteQuery
func Describe(s Source) RelationInfo
func DetachTx(ctx context.Context) context.Context
func EnumValues[E SQLTyper]() []E
func Enum[E ~string](name string, labels ...E) SQLType
func EscapeLike(s string) string
func Excluded[C Bindable](c C) C
func Exists(q AnyQuery) BoolExpr
func ExprFromNode[T any](n Node) ScalarExpr[T]
func False() BoolExpr
func Field[ColumnType any](name string) Col[ColumnType]
func Following(n int) FrameBound
func FollowingExpr(e Node) FrameBound
func From(s Source) *SelectQuery[struct{}]
func FuncTable[S shapeStruct](name string, shape S, call Node) S
func Gone(name string, owner ...Source) GoneObject
func Ident(parts ...string) Node
func InSchema[S Source](s S, schema string) S
func InTable[S Table](t S, table string) S
func Insert(t Target) *InsertQuery
func Into[T any](dst *[]T, fn func(*Row) T) ResultSet
func IsCheckViolation(err error) bool
func IsExclusionViolation(err error) bool
func IsForeignKeyViolation(err error) bool
func IsNotNullViolation(err error) bool
func IsPermissionDenied(err error) bool
func IsRetryable(err error) bool
func IsUniqueViolation(err error) bool
func JSONRows[T any](q *SelectQuery[T]) JSONRowsExpr[T]
func Key(k string) PathSeg
func KeyExpr(e Expr[string]) PathSeg
func List[T any](name string, items []T) ListOf[T]
func LitEnum[E SQLTyper](v E) ScalarExpr[E]
func LitString(s sqltext.Constant_orUseUnsafeSQL) ScalarExpr[string]
func Lit[T interface { Number | ~bool | time.Time }](v T) ScalarExpr[T]
func Materialized(s Source) Source
func MustCompileExec[P any](build func(*Params[P]) Statement) *CompiledExec[P]
func MustCompileReturning[P, R any](build func(*Params[P]) *RowStmt[R]) *CompiledQuery[P, R]
func MustCompileSelect[P, R any](build func(*Params[P]) *SelectQuery[R]) *CompiledQuery[P, R]
func NamedWindow(name string, spec WindowSpec) *WindowDef
func NewAggExpr[T any](name string, args ...Node) AggExpr[T]
func NewBuilder(d dialect.Dialect, opts ...ClientOption) *Client
func NewCheck(name string, cond BoolExpr) Check
func NewClient(exec Executor, d dialect.Dialect, opts ...ClientOption) *Client
func NewExternal[S Source](model S) S
func NewIndex(name string, t Table, keys ...Node) *IndexSpec
func NewJSON[T any](v T) JSON[T]
func NewKeyset(orders ...OrderExpr) *Keyset
func NewRow[S Target](t S) S
func NewSQLClient(db *sql.DB, d dialect.Dialect, opts ...ClientOption) *Client
func NewShape[S Shape](shape S) S
func NewTable[S Model](model S) S
func NewTempTable[S Model](model S) S
func NewView[S ViewModel[S]](model S) S
func Not(c BoolExpr) BoolExpr
func NotExists(q AnyQuery) BoolExpr
func NotMaterialized(s Source) Source
func NullByDatabase[T any](branches ...Expr[T]) NullScalarExpr[T]
func NullCase[ResultType any]() *NullCaseExpr[ResultType]
func NullField[ColumnType any](name string) NullCol[ColumnType]
func NullOnDatabase[T any](dbs Databases, e Expr[T]) NullScalarExpr[T]
func NullRaw[ResultType any](tpl sqltext.Constant_orUseUnsafeSQL, args ...any) NullScalarExpr[ResultType]
func NullSubquery[T any](q *SelectQuery[*T]) NullScalarExpr[T]
func Null[T any]() NullScalarExpr[T]
func OldRow[S Target](t S) S
func OnDatabase[T any](dbs Databases, e NonNullExpr[T]) ScalarExpr[T]
func Only[S Source](s S) S
func Opt[T any](p *T, fn func(T) BoolExpr) BoolExpr
func Or(conds ...BoolExpr) BoolExpr
func OrderFromNode(n Node, dir, nulls string) OrderExpr
func PartitionBy(es ...Node) WindowSpec
func Preceding(n int) FrameBound
func PrecedingExpr(e Node) FrameBound
func PrimaryKeyOf(t Table) PrimaryKey
func RawCond(tpl sqltext.Constant_orUseUnsafeSQL, args ...any) BoolExpr
func RawStmt(sql sqltext.Constant_orUseUnsafeSQL, args ...any) *RawStatement
func Raw[ResultType any](tpl sqltext.Constant_orUseUnsafeSQL, args ...any) ScalarExpr[ResultType]
func Recursive[S shapeStruct](name string, fn func(self S) *SelectQuery[S]) S
func RegisterErrorClassifier(fn func(error) (DBError, bool))
func RegisterType[T any](t SQLType, codec ...Codec[T])
func SearchBreadthFirst(r Source, seq Column, by ...Column) Source
func SearchDepthFirst(r Source, seq Column, by ...Column) Source
func Secret(v string) SecretValue
func SelectCol[R any](e Readable[R]) *SelectQuery[R]
func Select[T any](fn func(*Row) T) *SelectQuery[T]
func Subquery[T any](q *SelectQuery[T]) NullScalarExpr[T]
func TableSample[S Source](s S, method SampleMethod, percent float64, repeatable ...float64) S
func TempLike[S Table](t S, name string) S
func True() BoolExpr
func TupleOf3[A, B, C any](a Expr[A], b Expr[B], c Expr[C]) TupleExpr3[A, B, C]
func TupleOf4[A, B, C, D any](a Expr[A], b Expr[B], c Expr[C], d Expr[D]) TupleExpr4[A, B, C, D]
func Tuple[A, B any](a Expr[A], b Expr[B]) TupleExpr[A, B]
func UnsafeSQL(s string) sqltext.Constant_orUseUnsafeSQL
func Update(t Target) *UpdateQuery
func Val[T any](v T) ScalarExpr[T]
func ValuesSeq[S Source, E any](shape S, items iter.Seq[E], fn func(E, *RowWriter)) *RowSet[S]
func Values[S Source, E any](shape S, items []E, fn func(E, *RowWriter)) *RowSet[S]
func Violates(err error, h ConstraintTarget) (hit, known bool)
func Window() WindowSpec
func WindowFuncFromNode[T any](n Node) WindowFuncExpr[T]
func WithHooks(hooks ...Hook) ClientOption
func WithIsolation(level sql.IsolationLevel) TxOption
func WithLogger(l *slog.Logger) ClientOption
func WithReadOnly() TxOption
func WrapSQLConn(conn *sql.Conn) TxBeginner
func WrapSQLDB(db *sql.DB) TxBeginner
func WrapSQLTx(tx *sql.Tx) TxSession
```
