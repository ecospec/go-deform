# pg API Reference

Import path: `github.com/ecospec/go-deform/pg`

Package pg holds what only PostgreSQL has: its functions, operators, value types, statements,
clauses and options. Everything here carries the PostgreSQL mark, so ToSQL on another database
returns deform.ErrUnsupportedByDialect.

A statement is a value: db.Exec(ctx, pg.Vacuum(Users)). A clause goes into Ext, an option into
TableDef.Add, TableDef.Column or IndexSpec.Add.

## Constants and Variables

```go
const ExplainFormatJSON = "JSON"
const ExplainFormatText = "TEXT"
const ExplainFormatXML = "XML"
const ExplainFormatYAML = "YAML"
const Finite = 0
const Infinity = 1
const NegativeInfinity
const TypeBigInt = "bigint"
const TypeBit = "bit"
const TypeBool = "boolean"
const TypeBox = "box"
const TypeBytea = "bytea"
const TypeCIDR = "cidr"
const TypeChar = "char"
const TypeCircle = "circle"
const TypeDate = "date"
const TypeDateMultirange = "datemultirange"
const TypeDateRange = "daterange"
const TypeDoublePrecision = "double precision"
const TypeInet = "inet"
const TypeInt = "integer"
const TypeInt4Multirange = "int4multirange"
const TypeInt4Range = "int4range"
const TypeInt8Multirange = "int8multirange"
const TypeInt8Range = "int8range"
const TypeInterval = "interval"
const TypeJSON = "json"
const TypeJSONB = "jsonb"
const TypeJSONPath = "jsonpath"
const TypeLine = "line"
const TypeLseg = "lseg"
const TypeMacAddr = "macaddr"
const TypeMacAddr8 = "macaddr8"
const TypeMoney = "money"
const TypeNumMultirange = "nummultirange"
const TypeNumRange = "numrange"
const TypeNumeric = "numeric"
const TypeOID = "oid"
const TypePath = "path"
const TypePoint = "point"
const TypePolygon = "polygon"
const TypeReal = "real"
const TypeRegconfig = "regconfig"
const TypeSmallInt = "smallint"
const TypeTSMultirange = "tsmultirange"
const TypeTSQuery = "tsquery"
const TypeTSRange = "tsrange"
const TypeTSTZMultirange = "tstzmultirange"
const TypeTSTZRange = "tstzrange"
const TypeTSVector = "tsvector"
const TypeText = "text"
const TypeTime = "time"
const TypeTimestamp = "timestamp"
const TypeTimestamptz = "timestamptz"
const TypeTimetz = "timetz"
const TypeUUID = "uuid"
const TypeVarbit = "varbit"
const TypeVarchar = "varchar"
const TypeXML = "xml"
```

## Types

```go
type AlterTypeStmt[E SQLTyper] struct
type AnyMaterializedView interface
type Array[T any] = Array[T]
type AttachPartitionStmt struct
type Bit struct { Raw string; Valid bool }
type Box struct { High Point; Low Point; Valid bool }
type CIDR struct { Prefix netip.Prefix; Valid bool }
type Circle struct { Center Point; Radius float64; Valid bool }
type CreateMaterializedViewStmt struct
type CreatePartitionStmt struct
type CreateSequenceStmt struct
type Date struct { Time time.Time; InfinityModifier InfinityModifier; Valid bool }
type DetachPartitionStmt struct
type Enum string
type Exclude struct
type ExcludePair struct
type ExcludeSpec struct
type ExplainFormatType string
type ExplainOption func(*explainConfig)
type ExplainQuery struct
type ExplainTarget interface { ToSQL() (string, []any, error) }
type Inet struct { Prefix netip.Prefix; Valid bool }
type InfinityModifier int8
type Interval struct { Microseconds int64; Days int32; Months int32; Valid bool }
type IntervalArg struct
type IsJSONOption func(*words)
type JSONPair struct { Key Node; Val Node }
type JSONTableColumn struct
type Line struct { A float64; B float64; C float64; Valid bool }
type LockTableStmt struct
type Lseg struct { P1 Point; P2 Point; Valid bool }
type MacAddr struct { Addr net.HardwareAddr; Valid bool }
type MaterializedView struct
type ModeAgg[V any] struct
type Money struct { Raw string; Valid bool }
type Multirange[T any] []Range[T]
type Numeric struct { Raw string; Valid bool }
type Path struct { Points []Point; Closed bool; Valid bool }
type Point struct { X float64; Y float64; Valid bool }
type Policy struct
type PolicyRef interface
type PolicySpec struct
type Polygon struct { Points []Point; Valid bool }
type Range[T any] struct { Lower T; Upper T; LowerInc bool; UpperInc bool; LowerInf bool; UpperInf bool; Empty bool }
type RawJSON = RawJSON
type RefreshMaterializedViewStmt struct
type ReindexStmt struct
type RoleStmt struct
type SQLJSONOption func(*words)
type Sequence[T any] struct
type SimpleCaseBuilder[S, V any] struct
type TSQuery string
type TSVector string
type Time struct { Raw string; Valid bool }
type TriggerFunc struct
type Type string
type UUID [16]byte
type VacuumStmt struct
type Void struct
type XML string
type XMLAttr struct { Name string; Val Node }
type XMLTableColOption func(*words)
type XMLTableColumn struct
type XMLTableOption func(*words)
```

## Functions and Methods

```go
func (b *Bit) Scan(src any) error
func (b *Box) Scan(src any) error
func (b *SimpleCaseBuilder[S, V]) Else(expr Expr[V]) ScalarExpr[V]
func (b *SimpleCaseBuilder[S, V]) End() ScalarExpr[V]
func (b *SimpleCaseBuilder[S, V]) When(val S, then Expr[V]) *SimpleCaseBuilder[S, V]
func (b *SimpleCaseBuilder[S, V]) WhenExpr(val Expr[S], then Expr[V]) *SimpleCaseBuilder[S, V]
func (b Bit) String() string
func (b Bit) Value() (driver.Value, error)
func (b Box) String() string
func (b Box) Value() (driver.Value, error)
func (c *CIDR) Scan(src any) error
func (c *Circle) Scan(src any) error
func (c CIDR) String() string
func (c CIDR) Value() (driver.Value, error)
func (c Circle) String() string
func (c Circle) Value() (driver.Value, error)
func (d *Date) Scan(src any) error
func (d Date) String() string
func (d Date) Value() (driver.Value, error)
func (e *Enum) Scan(src any) error
func (e *ExcludeSpec) Where(conds ...BoolExpr) *ExcludeSpec
func (e Enum) Value() (driver.Value, error)
func (f *TriggerFunc) Add(opts ...TableOption) *TriggerFunc
func (iv *Interval) Scan(src any) error
func (iv Interval) String() string
func (iv Interval) Value() (driver.Value, error)
func (l *Line) Scan(src any) error
func (l *Lseg) Scan(src any) error
func (l Line) String() string
func (l Line) Value() (driver.Value, error)
func (l Lseg) String() string
func (l Lseg) Value() (driver.Value, error)
func (m *MacAddr) Scan(src any) error
func (m *Money) Scan(src any) error
func (m *Multirange[T]) Scan(src any) error
func (m MacAddr) String() string
func (m MacAddr) Value() (driver.Value, error)
func (m ModeAgg[V]) Filter(c BoolExpr) ModeAgg[V]
func (m ModeAgg[V]) WithinGroup(orders ...OrderExpr) NullScalarExpr[V]
func (m Money) String() string
func (m Money) Value() (driver.Value, error)
func (m Multirange[T]) Value() (driver.Value, error)
func (n *Inet) Scan(src any) error
func (n *Numeric) Scan(src any) error
func (n *Numeric) UnmarshalJSON(data []byte) error
func (n Inet) String() string
func (n Inet) Value() (driver.Value, error)
func (n Numeric) MarshalJSON() ([]byte, error)
func (n Numeric) String() string
func (n Numeric) Value() (driver.Value, error)
func (p *Path) Scan(src any) error
func (p *Point) Scan(src any) error
func (p *PolicySpec) For(command string) *PolicySpec
func (p *PolicySpec) Restrictive() *PolicySpec
func (p *PolicySpec) To(roles ...Role) *PolicySpec
func (p *PolicySpec) Using(c BoolExpr) *PolicySpec
func (p *PolicySpec) WithCheck(c BoolExpr) *PolicySpec
func (p *Polygon) Scan(src any) error
func (p Path) String() string
func (p Path) Value() (driver.Value, error)
func (p Point) String() string
func (p Point) Value() (driver.Value, error)
func (p Polygon) String() string
func (p Polygon) Value() (driver.Value, error)
func (q *ExplainQuery) ToSQL() (string, []any, error)
func (r *Range[T]) Scan(src any) error
func (r Range[T]) String() string
func (r Range[T]) Value() (driver.Value, error)
func (s *AlterTypeStmt[E]) AddValue(v E) *AlterTypeStmt[E]
func (s *AlterTypeStmt[E]) After(v E) *AlterTypeStmt[E]
func (s *AlterTypeStmt[E]) Before(v E) *AlterTypeStmt[E]
func (s *AlterTypeStmt[E]) IfNotExists() *AlterTypeStmt[E]
func (s *AlterTypeStmt[E]) RenameValue(old string, to E) *AlterTypeStmt[E]
func (s *AttachPartitionStmt) Default() *AttachPartitionStmt
func (s *AttachPartitionStmt) ForValuesFrom(vs ...any) *AttachPartitionStmt
func (s *AttachPartitionStmt) ForValuesIn(vs ...any) *AttachPartitionStmt
func (s *AttachPartitionStmt) ForValuesWith(modulus, remainder int) *AttachPartitionStmt
func (s *AttachPartitionStmt) To(vs ...any) *AttachPartitionStmt
func (s *CreateMaterializedViewStmt) IfNotExists() *CreateMaterializedViewStmt
func (s *CreateMaterializedViewStmt) WithNoData() *CreateMaterializedViewStmt
func (s *CreatePartitionStmt) Default() *CreatePartitionStmt
func (s *CreatePartitionStmt) ForValuesFrom(vs ...any) *CreatePartitionStmt
func (s *CreatePartitionStmt) ForValuesIn(vs ...any) *CreatePartitionStmt
func (s *CreatePartitionStmt) ForValuesWith(modulus, remainder int) *CreatePartitionStmt
func (s *CreatePartitionStmt) IfNotExists() *CreatePartitionStmt
func (s *CreatePartitionStmt) To(vs ...any) *CreatePartitionStmt
func (s *CreateSequenceStmt) IfNotExists() *CreateSequenceStmt
func (s *CreateSequenceStmt) IncrementBy(n int64) *CreateSequenceStmt
func (s *CreateSequenceStmt) OwnedBy(c Column) *CreateSequenceStmt
func (s *CreateSequenceStmt) StartWith(n int64) *CreateSequenceStmt
func (s *DetachPartitionStmt) Concurrently() *DetachPartitionStmt
func (s *LockTableStmt) NoWait() *LockTableStmt
func (s *RefreshMaterializedViewStmt) Concurrently() *RefreshMaterializedViewStmt
func (s *RefreshMaterializedViewStmt) WithNoData() *RefreshMaterializedViewStmt
func (s *ReindexStmt) Concurrently() *ReindexStmt
func (s *RoleStmt) InRole(roles ...Role) *RoleStmt
func (s *RoleStmt) Login() *RoleStmt
func (s *RoleStmt) NoLogin() *RoleStmt
func (s *RoleStmt) Password(p SecretValue) *RoleStmt
func (s *VacuumStmt) Analyze() *VacuumStmt
func (s *VacuumStmt) Freeze() *VacuumStmt
func (s *VacuumStmt) Full() *VacuumStmt
func (s Sequence[T]) Current() ScalarExpr[T]
func (s Sequence[T]) Next() ScalarExpr[T]
func (t *TSQuery) Scan(src any) error
func (t *TSVector) Scan(src any) error
func (t *Time) Scan(src any) error
func (t TSQuery) Value() (driver.Value, error)
func (t TSVector) Value() (driver.Value, error)
func (t Time) String() string
func (t Time) Value() (driver.Value, error)
func (t Type) String() string
func (t Type) Validate() error
func (u *UUID) Scan(src any) error
func (u *UUID) UnmarshalJSON(data []byte) error
func (u *UUID) UnmarshalText(b []byte) error
func (u UUID) IsZero() bool
func (u UUID) MarshalJSON() ([]byte, error)
func (u UUID) MarshalText() ([]byte, error)
func (u UUID) String() string
func (u UUID) Value() (driver.Value, error)
func (v *Void) Scan(any) error
func (x *XML) Scan(src any) error
func (x XML) Value() (driver.Value, error)
func ASCII(s Expr[string]) ScalarExpr[int64]
func Abs[V any](x Expr[V]) ScalarExpr[V]
func Acos[V any](x Expr[V]) ScalarExpr[float64]
func Acosd[V any](x Expr[V]) ScalarExpr[float64]
func Acosh[V any](x Expr[V]) ScalarExpr[float64]
func AdvisoryLock(key string) ScalarExpr[Void]
func AdvisoryLockInt64(key int64) ScalarExpr[Void]
func AdvisoryUnlock(key string) ScalarExpr[bool]
func AdvisoryUnlockInt64(key int64) ScalarExpr[bool]
func AdvisoryXactLock(key string) ScalarExpr[Void]
func AdvisoryXactLockInt64(k int64) ScalarExpr[Void]
func AdvisoryXactLockPair(k1, k2 int32) ScalarExpr[Void]
func AdvisoryXactLockShared(key string) ScalarExpr[Void]
func Age(ts1 Node, ts2 ...Node) ScalarExpr[Interval]
func AlterRole(name string) *RoleStmt
func AlterType[EnumGoType SQLTyper]() *AlterTypeStmt[EnumGoType]
func Analyze(ts ...Table) Statement
func AnyValue[V any](expr Expr[V]) NullAggExpr[V]
func ArrayAgg[V any](expr Expr[V]) NullAggExpr[Array[V]]
func ArrayAppend[T any](arr Expr[Array[T]], elem Expr[T]) ScalarExpr[Array[T]]
func ArrayAt[T any](arr Expr[Array[T]], idx Node) ScalarExpr[T]
func ArrayCat[T any](a, b Expr[Array[T]]) ScalarExpr[Array[T]]
func ArrayConcat[T any](lhs, rhs Expr[Array[T]]) ScalarExpr[Array[T]]
func ArrayContainedExpr(a, b Node) BoolExpr
func ArrayContained[T any](a Expr[Array[T]], v []T) BoolExpr
func ArrayContainsExpr(a, b Node) BoolExpr
func ArrayContains[T any](a Expr[Array[T]], v []T) BoolExpr
func ArrayDims(arr Node) ScalarExpr[string]
func ArrayFill[T any](val Expr[T], dims Node, lowerBounds ...Node) ScalarExpr[Array[T]]
func ArrayLength(arr, dim Node) ScalarExpr[int64]
func ArrayLiteral[T any](elems ...Node) ScalarExpr[Array[T]]
func ArrayLower(arr, dim Node) ScalarExpr[int64]
func ArrayNDims(arr Node) ScalarExpr[int64]
func ArrayOverlapsExpr(a, b Node) BoolExpr
func ArrayOverlaps[T any](a Expr[Array[T]], v []T) BoolExpr
func ArrayPosition[T any](arr Expr[Array[T]], elem Expr[T], start ...Node) ScalarExpr[int64]
func ArrayPositions[T any](arr Expr[Array[T]], elem Expr[T]) ScalarExpr[Array[int64]]
func ArrayPrepend[T any](elem Expr[T], arr Expr[Array[T]]) ScalarExpr[Array[T]]
func ArrayRemove[T any](arr Expr[Array[T]], elem Expr[T]) ScalarExpr[Array[T]]
func ArrayReplace[T any](arr Expr[Array[T]], oldElem, newElem Expr[T]) ScalarExpr[Array[T]]
func ArraySample[T any](arr Expr[Array[T]], n Node) ScalarExpr[Array[T]]
func ArrayShuffle[T any](arr Expr[Array[T]]) ScalarExpr[Array[T]]
func ArraySlice[T any](arr Expr[Array[T]], lo, hi Node) ScalarExpr[Array[T]]
func ArraySort[T any](arr Expr[Array[T]], opts ...Node) ScalarExpr[Array[T]]
func ArrayToJSON(arr Node, prettyBool ...Expr[bool]) ScalarExpr[RawJSON]
func ArrayToString(arr Node, sep Expr[string], nullStr ...Expr[string]) ScalarExpr[string]
func ArrayToTSVector(arr Expr[Array[string]]) ScalarExpr[TSVector]
func ArrayType(t Type) Type
func ArrayUpper(arr, dim Node) ScalarExpr[int64]
func Asin[V any](x Expr[V]) ScalarExpr[float64]
func Asind[V any](x Expr[V]) ScalarExpr[float64]
func Asinh[V any](x Expr[V]) ScalarExpr[float64]
func AtTimeZone(expr Node, tz string) ScalarExpr[time.Time]
func AtTimeZoneExpr(expr Node, tz Expr[string]) ScalarExpr[time.Time]
func Atan2[Y, X any](y Expr[Y], x Expr[X]) ScalarExpr[float64]
func Atan2d[Y, X any](y Expr[Y], x Expr[X]) ScalarExpr[float64]
func Atan[V any](x Expr[V]) ScalarExpr[float64]
func Atand[V any](x Expr[V]) ScalarExpr[float64]
func Atanh[V any](x Expr[V]) ScalarExpr[float64]
func AttachPartition(parent, child Table) *AttachPartitionStmt
func Avg[N Number](x Expr[N]) NullAggExpr[float64]
func BTrim(s Expr[string], chars ...Expr[string]) ScalarExpr[string]
func BetweenSymmetricExpr[V any](expr, lo, hi Expr[V]) BoolExpr
func BetweenSymmetric[V any](expr Expr[V], lo, hi V) BoolExpr
func BitAndAgg[V any](expr Expr[V]) NullAggExpr[V]
func BitAnd[V any](lhs, rhs Expr[V]) ScalarExpr[V]
func BitCount(data Node) ScalarExpr[int64]
func BitLength(s Expr[string]) ScalarExpr[int64]
func BitNot[V any](expr Expr[V]) ScalarExpr[V]
func BitOrAgg[V any](expr Expr[V]) NullAggExpr[V]
func BitOr[V any](lhs, rhs Expr[V]) ScalarExpr[V]
func BitXorAgg[V any](expr Expr[V]) NullAggExpr[V]
func BitXor[V any](lhs, rhs Expr[V]) ScalarExpr[V]
func BoolAnd(expr Expr[bool]) NullAggExpr[bool]
func BoolOr(expr Expr[bool]) NullAggExpr[bool]
func BoundBox(b1, b2 Expr[Box]) ScalarExpr[Box]
func CRC32(data Expr[[]byte]) ScalarExpr[int64]
func CRC32C(data Expr[[]byte]) ScalarExpr[int64]
func CallAgg[ResultType any](name string, args ...Node) NullAggExpr[ResultType]
func Call[ResultType any](name string, args ...Node) ScalarExpr[ResultType]
func Cardinality(arr Node) ScalarExpr[int64]
func Casefold(s Expr[string]) ScalarExpr[string]
func CbrtOp[V any](expr Expr[V]) ScalarExpr[float64]
func Cbrt[V any](x Expr[V]) ScalarExpr[float64]
func Ceil[V any](x Expr[V]) ScalarExpr[V]
func Ceiling[V any](x Expr[V]) ScalarExpr[V]
func CheckOption() ViewOption
func Checkpoint() Statement
func Chr[N any](code Expr[N]) ScalarExpr[string]
func Clause(tpl sqltext.Constant_orUseUnsafeSQL, args ...any) ir.RawClause
func ClockTimestamp() ScalarExpr[time.Time]
func ColumnCollate(name string) ColumnOption
func Concat(args ...Node) ScalarExpr[string]
func ConcatOp(exprs ...Expr[string]) ScalarExpr[string]
func ConcatWS(sep Expr[string], args ...Node) ScalarExpr[string]
func Convert(data Expr[[]byte], srcEncoding, destEncoding Expr[string]) ScalarExpr[[]byte]
func ConvertFrom(data Expr[[]byte], srcEncoding Expr[string]) ScalarExpr[string]
func ConvertTo(str, destEncoding Expr[string]) ScalarExpr[[]byte]
func CopyFrom(rs AnyRowSet) Statement
func Corr[Y, X any](y Expr[Y], x Expr[X]) NullAggExpr[float64]
func Cos[V any](x Expr[V]) ScalarExpr[float64]
func Cosd[V any](x Expr[V]) ScalarExpr[float64]
func Cosh[V any](x Expr[V]) ScalarExpr[float64]
func Cot[V any](x Expr[V]) ScalarExpr[float64]
func Cotd[V any](x Expr[V]) ScalarExpr[float64]
func CovarPop[Y, X any](y Expr[Y], x Expr[X]) NullAggExpr[float64]
func CovarSamp[Y, X any](y Expr[Y], x Expr[X]) NullAggExpr[float64]
func CreateDomain[T SQLTyper](base sqltext.Constant_orUseUnsafeSQL, check func(value ScalarExpr[T]) BoolExpr) *CreateStmt
func CreateExtension(name string) *CreateStmt
func CreateMaterializedView(v AnyMaterializedView) *CreateMaterializedViewStmt
func CreatePartition(parent Table, name string) *CreatePartitionStmt
func CreatePolicy(h Policy) *CreateStmt
func CreatePublication(name string, ts ...Table) *CreateStmt
func CreateRole(name string) *RoleStmt
func CreateSequence[T any](s Sequence[T]) *CreateSequenceStmt
func CreateType[EnumGoType SQLTyper]() *CreateStmt
func Cube(exprs ...Node) ScalarExpr[any]
func CumeDist() WindowFuncExpr[float64]
func CumeDistWithin(args ...Node) AggExpr[float64]
func CurrentDatabase() ScalarExpr[string]
func CurrentDate() ScalarExpr[Date]
func CurrentSchema() ScalarExpr[string]
func CurrentSetting(name string, missingOK bool) NullScalarExpr[string]
func CurrentTime() ScalarExpr[Time]
func CurrentTimeP(precision int) ScalarExpr[Time]
func CurrentTimestampP(precision int) ScalarExpr[time.Time]
func CurrentUser() ScalarExpr[string]
func CustomType(name string) Type
func DateAdd(ts, interval Node, tz ...string) ScalarExpr[time.Time]
func DateBin(stride Expr[Interval], source, origin Node) ScalarExpr[time.Time]
func DateFromTime(t time.Time) Date
func DateMultirange(ranges ...Expr[Range[Date]]) ScalarExpr[Multirange[Date]]
func DatePart(field string, expr Node) ScalarExpr[float64]
func DateRange(lo, hi Node, bounds ...string) ScalarExpr[Range[Date]]
func DateRangeEmpty() ScalarExpr[Range[Date]]
func DateSubtract(ts, interval Node, tz ...string) ScalarExpr[time.Time]
func DateTrunc(field string, expr Node, tz ...string) ScalarExpr[time.Time]
func Decode(data, format Expr[string]) ScalarExpr[[]byte]
func DefinePolicy(h Policy) *PolicySpec
func Degrees[V any](x Expr[V]) ScalarExpr[float64]
func DenseRankWithin(args ...Node) AggExpr[int64]
func DetachPartition(parent Table, name string) *DetachPartitionStmt
func DivFn[V any](y, x Expr[V]) ScalarExpr[V]
func DropDomain[T SQLTyper]() *DropStmt
func DropExtension(name string) *DropStmt
func DropMaterializedView(vs ...ViewRef) *DropStmt
func DropPolicy(p PolicyRef) *DropStmt
func DropPublication(name string) *DropStmt
func DropRole(name string) *DropStmt
func DropSequence[T any](s Sequence[T]) *DropStmt
func DropType[EnumGoType SQLTyper]() *DropStmt
func EmptyRange[T any]() Range[T]
func Encode(data Expr[[]byte], format Expr[string]) ScalarExpr[string]
func EqAnyArray[V any](lhs Expr[V], arr Node) BoolExpr
func EqAnyExpr[V any](col Expr[V], arr Expr[Array[V]]) BoolExpr
func EqAny[V any](col Expr[V], vals []V) BoolExpr
func Erf[V any](x Expr[V]) ScalarExpr[float64]
func Erfc[V any](x Expr[V]) ScalarExpr[float64]
func Every(expr Expr[bool]) NullAggExpr[bool]
func ExcludeWith(h Exclude, method string, pairs ...ExcludePair) *ExcludeSpec
func ExecuteFunction(f *TriggerFunc) Statement
func Exp[V any](x Expr[V]) ScalarExpr[float64]
func Explain(target ExplainTarget, opts ...ExplainOption) *ExplainQuery
func ExplainAnalyze() ExplainOption
func ExplainAnalyzeBool(on bool) ExplainOption
func ExplainBuffers() ExplainOption
func ExplainCosts(on bool) ExplainOption
func ExplainFormat(format ExplainFormatType) ExplainOption
func ExplainGenericPlan() ExplainOption
func ExplainMemory() ExplainOption
func ExplainNode(n Node, opts ...ExplainOption) *ExplainQuery
func ExplainSerialize(mode string) ExplainOption
func ExplainSettings() ExplainOption
func ExplainSummary(on bool) ExplainOption
func ExplainTiming(on bool) ExplainOption
func ExplainVerbose() ExplainOption
func ExplainWAL() ExplainOption
func Extract(field string, expr Node) ScalarExpr[float64]
func Factorial[V any](n Expr[V]) ScalarExpr[Numeric]
func FirstValue[V any](x Expr[V]) NullWindowFuncExpr[V]
func Floor[V any](x Expr[V]) ScalarExpr[V]
func ForceRowLevelSecurity() TableOption
func Format(fmtStr Expr[string], args ...Node) ScalarExpr[string]
func GCD[V any](a, b Expr[V]) ScalarExpr[V]
func Gamma[V any](x Expr[V]) ScalarExpr[float64]
func GenRandomUUID() ScalarExpr[UUID]
func GenerateSeries(start, stop Node) ScalarExpr[int64]
func GenerateSeriesStep(start, stop, step Node) ScalarExpr[int64]
func GenerateSeriesTable[S Shape](name string, shape S, start, stop Node, step ...Node) S
func GenerateSeriesTimestamp(start, stop Expr[time.Time], step Expr[Interval]) ScalarExpr[time.Time]
func GenerateSubscripts(arr, dim Node, reverse ...Expr[bool]) ScalarExpr[int64]
func GenerateSubscriptsTable[S Shape](name string, shape S, arr, dim Node, reverse ...Expr[bool]) S
func GeoArea(g Node) ScalarExpr[float64]
func GeoCenter(g Node) ScalarExpr[Point]
func GeoContainedBy(a, b Node) BoolExpr
func GeoContains(a, b Node) BoolExpr
func GeoDiameter(c Expr[Circle]) ScalarExpr[float64]
func GeoDistance(a, b Node) ScalarExpr[float64]
func GeoHeight(b Expr[Box]) ScalarExpr[float64]
func GeoIsClosed(p Expr[Path]) BoolExpr
func GeoIsOpen(p Expr[Path]) BoolExpr
func GeoNPoints(g Node) ScalarExpr[int64]
func GeoPClose(p Expr[Path]) ScalarExpr[Path]
func GeoPOpen(p Expr[Path]) ScalarExpr[Path]
func GeoRadius(c Expr[Circle]) ScalarExpr[float64]
func GeoSame(a, b Node) BoolExpr
func GeoWidth(b Expr[Box]) ScalarExpr[float64]
func GetBit(data Node, offset Node) ScalarExpr[int64]
func GetByte(data Expr[[]byte], offset Node) ScalarExpr[int64]
func GetCurrentTSConfig() ScalarExpr[string]
func Greatest[V any](exprs ...Expr[V]) ScalarExpr[V]
func Grouping(exprs ...Node) ScalarExpr[int64]
func GroupingSets(sets ...[]Node) ScalarExpr[any]
func ILikeAll(lhs Expr[string], patterns []string) BoolExpr
func ILikeAny(lhs Expr[string], patterns []string) BoolExpr
func IdentityAlways() ColumnOption
func IndexWith(name string, value any) IndexOption
func InetAbbrev(addr Node) ScalarExpr[string]
func InetBitAnd[V any](lhs, rhs Node) ScalarExpr[V]
func InetBitNot[V any](addr Expr[V]) ScalarExpr[V]
func InetBitOr[V any](lhs, rhs Node) ScalarExpr[V]
func InetBroadcast(addr Node) ScalarExpr[Inet]
func InetContainedBy(lhs, rhs Node) BoolExpr
func InetContainedByOrEq(lhs, rhs Node) BoolExpr
func InetContains(lhs, rhs Node) BoolExpr
func InetContainsOrEq(lhs, rhs Node) BoolExpr
func InetFamily(addr Node) ScalarExpr[int64]
func InetFromAddr(a netip.Addr) Inet
func InetHost(addr Node) ScalarExpr[string]
func InetHostmask(addr Node) ScalarExpr[Inet]
func InetMasklen(addr Node) ScalarExpr[int64]
func InetMerge(a, b Node) ScalarExpr[CIDR]
func InetNetmask(addr Node) ScalarExpr[Inet]
func InetNetwork(addr Node) ScalarExpr[CIDR]
func InetOverlaps(lhs, rhs Node) BoolExpr
func InetSameFamily(a, b Node) BoolExpr
func InetSetMasklen(addr, masklen Node) ScalarExpr[Inet]
func InfinityDate() Date
func Initcap(s Expr[string]) ScalarExpr[string]
func Int4Multirange(ranges ...Expr[Range[int32]]) ScalarExpr[Multirange[int32]]
func Int4Range(lo, hi Node, bounds ...string) ScalarExpr[Range[int32]]
func Int4RangeEmpty() ScalarExpr[Range[int32]]
func Int8Multirange(ranges ...Expr[Range[int64]]) ScalarExpr[Multirange[int64]]
func Int8Range(lo, hi Node, bounds ...string) ScalarExpr[Range[int64]]
func Int8RangeEmpty() ScalarExpr[Range[int64]]
func IntervalDays(v any) IntervalArg
func IntervalFromDuration(d time.Duration) Interval
func IntervalHours(v any) IntervalArg
func IntervalMins(v any) IntervalArg
func IntervalMonths(v any) IntervalArg
func IntervalSecs(v any) IntervalArg
func IntervalWeeks(v any) IntervalArg
func IntervalYears(v any) IntervalArg
func IsFinite(expr Node) BoolExpr
func IsJSON(expr Node, opts ...IsJSONOption) BoolExpr
func IsJSONArray() IsJSONOption
func IsJSONNot() IsJSONOption
func IsJSONObject() IsJSONOption
func IsJSONScalar() IsJSONOption
func IsJSONValue() IsJSONOption
func IsJSONWithUniqueKeys() IsJSONOption
func IsJSONWithoutUniqueKeys() IsJSONOption
func IsNormalized(s Expr[string], form ...string) BoolExpr
func JSONAbsentOnNull() SQLJSONOption
func JSONAgg(expr Node) NullAggExpr[RawJSON]
func JSONAggStrict(expr Node) NullAggExpr[RawJSON]
func JSONArray(args ...any) ScalarExpr[RawJSON]
func JSONArrayAgg(expr Node) NullAggExpr[RawJSON]
func JSONArrayElements(doc Node) ScalarExpr[RawJSON]
func JSONArrayElementsText(doc Node) NullScalarExpr[string]
func JSONArrayLength(doc Node) ScalarExpr[int64]
func JSONBAgg(expr Node) NullAggExpr[RawJSON]
func JSONBAggStrict(expr Node) NullAggExpr[RawJSON]
func JSONBArrayElements(doc Node) ScalarExpr[RawJSON]
func JSONBArrayElementsText(doc Node) NullScalarExpr[string]
func JSONBArrayLength(doc Node) ScalarExpr[int64]
func JSONBBuildArray(args ...Node) ScalarExpr[RawJSON]
func JSONBBuildObject(args ...Node) ScalarExpr[RawJSON]
func JSONBEach(doc Node) Node
func JSONBEachText(doc Node) Node
func JSONBExtractPath(target Node, pathElems ...Expr[string]) NullScalarExpr[RawJSON]
func JSONBExtractPathText(target Node, pathElems ...Expr[string]) NullScalarExpr[string]
func JSONBInsert[T, Res any](target Operand[T, Res], path, newVal Node, insertAfter ...Expr[bool]) Res
func JSONBObject(args ...Node) ScalarExpr[RawJSON]
func JSONBObjectAgg(key, val Node) NullAggExpr[RawJSON]
func JSONBObjectAggStrict(key, val Node) NullAggExpr[RawJSON]
func JSONBObjectKeys(doc Node) ScalarExpr[string]
func JSONBPathExists(target, path Node, extra ...Node) BoolExpr
func JSONBPathExistsTZ(target, path Node, extra ...Node) BoolExpr
func JSONBPathMatch(target, path Node, extra ...Node) BoolExpr
func JSONBPathMatchTZ(target, path Node, extra ...Node) BoolExpr
func JSONBPathQuery(target, path Node, extra ...Node) ScalarExpr[RawJSON]
func JSONBPathQueryArray(target, path Node, extra ...Node) ScalarExpr[RawJSON]
func JSONBPathQueryArrayTZ(target, path Node, extra ...Node) ScalarExpr[RawJSON]
func JSONBPathQueryFirst(target, path Node, extra ...Node) NullScalarExpr[RawJSON]
func JSONBPathQueryFirstTZ(target, path Node, extra ...Node) NullScalarExpr[RawJSON]
func JSONBPathQueryTZ(target, path Node, extra ...Node) ScalarExpr[RawJSON]
func JSONBPopulateRecord(base, doc Node) Node
func JSONBPretty(doc Node) ScalarExpr[string]
func JSONBSetLax[T, Res any](target Operand[T, Res], path, newVal Node, opts ...Node) Res
func JSONBSet[T, Res any](target Operand[T, Res], path, newVal Node, createIfMissing ...Expr[bool]) Res
func JSONBStripNulls[T, Res any](doc Operand[T, Res], stripInArrays ...Expr[bool]) Res
func JSONBToRecord(doc Node) Node
func JSONBToTSVector(doc Node, filter Node) ScalarExpr[TSVector]
func JSONBToTSVectorCfg(cfg, doc Node, filter Node) ScalarExpr[TSVector]
func JSONBTypeof(doc Node) ScalarExpr[string]
func JSONBuildArray(args ...Node) ScalarExpr[RawJSON]
func JSONBuildObject(args ...Node) ScalarExpr[RawJSON]
func JSONConcat[T, Res any](lhs Operand[T, Res], rhs Node) Res
func JSONConstructor(expr Node, opts ...SQLJSONOption) ScalarExpr[RawJSON]
func JSONContainedBy(lhs, rhs Node) BoolExpr
func JSONContains(lhs, rhs Node) BoolExpr
func JSONDeleteIndexExpr[T, Res any](lhs Operand[T, Res], idx Node) Res
func JSONDeleteIndex[T, Res any](lhs Operand[T, Res], idx int) Res
func JSONDeleteKeyExpr[T, Res any](lhs Operand[T, Res], key Expr[string]) Res
func JSONDeleteKey[T, Res any](lhs Operand[T, Res], key string) Res
func JSONDeleteKeysExpr[T, Res any](lhs Operand[T, Res], keys Node) Res
func JSONDeleteKeys[T, Res any](lhs Operand[T, Res], keys []string) Res
func JSONDeletePathExpr[T, Res any](lhs Operand[T, Res], path Node) Res
func JSONDeletePath[T, Res any](lhs Operand[T, Res], path []string) Res
func JSONEach(doc Node) Node
func JSONEachText(doc Node) Node
func JSONExists(context Node, path string, opts ...SQLJSONOption) BoolExpr
func JSONExtractPath(target Node, pathElems ...Expr[string]) NullScalarExpr[RawJSON]
func JSONExtractPathText(target Node, pathElems ...Expr[string]) NullScalarExpr[string]
func JSONGet(lhs Node, key string) NullScalarExpr[RawJSON]
func JSONGetExpr(lhs Node, key Expr[string]) NullScalarExpr[RawJSON]
func JSONGetIndex(lhs Node, idx int) NullScalarExpr[RawJSON]
func JSONGetIndexExpr(lhs, idx Node) NullScalarExpr[RawJSON]
func JSONGetIndexText(lhs Node, idx int) NullScalarExpr[string]
func JSONGetIndexTextExpr(lhs, idx Node) NullScalarExpr[string]
func JSONGetText(lhs Node, key string) NullScalarExpr[string]
func JSONGetTextExpr(lhs Node, key Expr[string]) NullScalarExpr[string]
func JSONHasAllKeys(lhs Node, keys []string) BoolExpr
func JSONHasAllKeysExpr(lhs, keys Node) BoolExpr
func JSONHasAnyKey(lhs Node, keys []string) BoolExpr
func JSONHasAnyKeyExpr(lhs, keys Node) BoolExpr
func JSONHasKey(lhs Node, key string) BoolExpr
func JSONHasKeyExpr(lhs Node, key Expr[string]) BoolExpr
func JSONKV(key, val Node) JSONPair
func JSONNullOnNull() SQLJSONOption
func JSONObject(args ...any) ScalarExpr[RawJSON]
func JSONObjectAgg(key, val Node) NullAggExpr[RawJSON]
func JSONObjectAggSQL(key, val Node) NullAggExpr[RawJSON]
func JSONObjectAggStrict(key, val Node) NullAggExpr[RawJSON]
func JSONObjectFromArray(args ...Node) ScalarExpr[RawJSON]
func JSONObjectKeys(doc Node) ScalarExpr[string]
func JSONOnEmpty(behavior string, def ...any) SQLJSONOption
func JSONOnError(behavior string, def ...any) SQLJSONOption
func JSONPassing(name string, val any) SQLJSONOption
func JSONPath(lhs Node, path []string) NullScalarExpr[RawJSON]
func JSONPathExistsOp(lhs Node, jsonpath string) BoolExpr
func JSONPathExistsOpExpr(lhs, jsonpath Node) BoolExpr
func JSONPathExpr(lhs, path Node) NullScalarExpr[RawJSON]
func JSONPathMatchOp(lhs Node, jsonpath string) BoolExpr
func JSONPathMatchOpExpr(lhs, jsonpath Node) BoolExpr
func JSONPathText(lhs Node, path []string) NullScalarExpr[string]
func JSONPathTextExpr(lhs, path Node) NullScalarExpr[string]
func JSONPopulateRecord(base, doc Node) Node
func JSONQuery(context Node, path string, opts ...SQLJSONOption) NullScalarExpr[RawJSON]
func JSONQueryAs[Out any](context Node, path string, opts ...SQLJSONOption) NullScalarExpr[Out]
func JSONQuotes(quotes string) SQLJSONOption
func JSONReturning(pgType Type) SQLJSONOption
func JSONScalar(val Node) ScalarExpr[RawJSON]
func JSONSerialize(val Node, returning ...Type) ScalarExpr[string]
func JSONStripNulls[T, Res any](doc Operand[T, Res], stripInArrays ...Expr[bool]) Res
func JSONTable[S Shape](name string, shape S, context Node, path string, args ...any) S
func JSONToRecord(doc Node) Node
func JSONToTSVector(doc Node, filter Node) ScalarExpr[TSVector]
func JSONToTSVectorCfg(cfg, doc Node, filter Node) ScalarExpr[TSVector]
func JSONTypeof(doc Node) ScalarExpr[string]
func JSONValue[Out any](context Node, path string, opts ...SQLJSONOption) NullScalarExpr[Out]
func JSONWithUniqueKeys() SQLJSONOption
func JSONWithoutUniqueKeys() SQLJSONOption
func JSONWrapper(wrapper string) SQLJSONOption
func JTColumn(colName string, pgType Type, opts ...SQLJSONOption) JSONTableColumn
func JTExistsColumn(colName string, pgType Type, opts ...SQLJSONOption) JSONTableColumn
func JTForOrdinality(colName string) JSONTableColumn
func JTNested(path string, cols ...JSONTableColumn) JSONTableColumn
func JTPath(path string) SQLJSONOption
func JustifyDays(iv Expr[Interval]) ScalarExpr[Interval]
func JustifyHours(iv Expr[Interval]) ScalarExpr[Interval]
func JustifyInterval(iv Expr[Interval]) ScalarExpr[Interval]
func LCM[V any](a, b Expr[V]) ScalarExpr[V]
func LGamma[V any](x Expr[V]) ScalarExpr[float64]
func LPad(s Expr[string], length int, fill string) ScalarExpr[string]
func LPadExpr[N any](s Expr[string], length Expr[N], fill ...Expr[string]) ScalarExpr[string]
func LTrim(s Expr[string], chars ...Expr[string]) ScalarExpr[string]
func LagDefault[V any](expr Expr[V], offset int, def Expr[V]) NullWindowFuncExpr[V]
func LastValue[V any](x Expr[V]) NullWindowFuncExpr[V]
func LeadDefault[V any](expr Expr[V], offset int, def Expr[V]) NullWindowFuncExpr[V]
func Least[V any](exprs ...Expr[V]) ScalarExpr[V]
func Left(s Expr[string], n int) ScalarExpr[string]
func LeftExpr[N any](s Expr[string], n Expr[N]) ScalarExpr[string]
func Length(s Expr[string]) ScalarExpr[int64]
func LikeAll(lhs Expr[string], patterns []string) BoolExpr
func LikeAny(lhs Expr[string], patterns []string) BoolExpr
func Listen(channel string) Statement
func Ln[V any](x Expr[V]) ScalarExpr[float64]
func LocalTime() ScalarExpr[Time]
func LocalTimeP(precision int) ScalarExpr[Time]
func LocalTimestamp() ScalarExpr[time.Time]
func LocalTimestampP(precision int) ScalarExpr[time.Time]
func LockTable(mode string, ts ...Table) *LockTableStmt
func Log10[V any](x Expr[V]) ScalarExpr[float64]
func Log1[V any](x Expr[V]) ScalarExpr[float64]
func Log[B, X any](base Expr[B], x Expr[X]) ScalarExpr[Numeric]
func MD5(s Expr[string]) ScalarExpr[string]
func MD5Bytes(data Expr[[]byte]) ScalarExpr[string]
func MacAddr8Set7Bit(mac Expr[MacAddr]) ScalarExpr[MacAddr]
func MacTrunc(mac Expr[MacAddr]) ScalarExpr[MacAddr]
func MakeBox(p1, p2 Expr[Point]) ScalarExpr[Box]
func MakeCircle(center Expr[Point], radius Expr[float64]) ScalarExpr[Circle]
func MakeDate[Y, M, D any](year Expr[Y], month Expr[M], day Expr[D]) ScalarExpr[Date]
func MakeInterval(args ...IntervalArg) ScalarExpr[Interval]
func MakeIntervalPositional(years, months, weeks, days, hours, mins, secs Node) ScalarExpr[Interval]
func MakeLine(p1, p2 Expr[Point]) ScalarExpr[Line]
func MakeLseg(p1, p2 Expr[Point]) ScalarExpr[Lseg]
func MakePath(p Expr[Polygon]) ScalarExpr[Path]
func MakePoint(x, y Expr[float64]) ScalarExpr[Point]
func MakePolygon(args ...Node) ScalarExpr[Polygon]
func MakeTime[H, M, S any](hour Expr[H], min Expr[M], sec Expr[S]) ScalarExpr[Time]
func MakeTimestamp(year, month, day, hour, min, sec Node) ScalarExpr[time.Time]
func MakeTimestampTZ(year, month, day, hour, min, sec Node, tz ...Expr[string]) ScalarExpr[time.Time]
func MergeAction() ScalarExpr[string]
func MinScale(x Expr[Numeric]) ScalarExpr[int64]
func ModFn[V any](y, x Expr[V]) ScalarExpr[V]
func Mod[V any](lhs, rhs Expr[V]) ScalarExpr[V]
func Mode[V any]() ModeAgg[V]
func MustBit(raw string) Bit
func MustMoney(raw string) Money
func MustNumeric(raw string) Numeric
func MustParseUUID(s string) UUID
func MustTime(raw string) Time
func NegInfinityDate() Date
func Neg[V any](expr Expr[V]) ScalarExpr[V]
func NeqAllArray[V any](lhs Expr[V], arr Node) BoolExpr
func NeqAll[V any](col Expr[V], vals []V) BoolExpr
func NewBit(raw string) (Bit, error)
func NewBox(high, low Point) Box
func NewCIDR(p netip.Prefix) CIDR
func NewCircle(center Point, radius float64) Circle
func NewDate(year int, month time.Month, day int) Date
func NewInet(p netip.Prefix) Inet
func NewInterval(months, days int32, microseconds int64) Interval
func NewLine(a, b, c float64) Line
func NewLseg(p1, p2 Point) Lseg
func NewMacAddr(hw net.HardwareAddr) MacAddr
func NewMaterializedView[S interface { AnyMaterializedView ViewModel[S] }](v S) S
func NewMoney(raw string) (Money, error)
func NewNumeric(raw string) (Numeric, error)
func NewPath(closed bool, points ...Point) Path
func NewPoint(x, y float64) Point
func NewPolygon(points ...Point) Polygon
func NewRange[T any](lower, upper T, lowerInc, upperInc bool) Range[T]
func NewSequence[T any](name string) Sequence[T]
func NewTime(raw string) (Time, error)
func NewTriggerFunc(name string, body sqltext.Constant_orUseUnsafeSQL, args ...any) *TriggerFunc
func Normalize(s Expr[string], form ...string) ScalarExpr[string]
func NotBetweenSymmetricExpr[V any](expr, lo, hi Expr[V]) BoolExpr
func NotBetweenSymmetric[V any](expr Expr[V], lo, hi V) BoolExpr
func NotNull(name string, c Column) ConstraintDef
func NotSimilarTo(lhs Expr[string], pattern string) BoolExpr
func NotSimilarToEscaped(lhs Expr[string], pattern, escape string) BoolExpr
func Notify(channel, payload string) Statement
func Now() ScalarExpr[time.Time]
func NthValueExpr[V, N any](expr Expr[V], n Expr[N]) NullWindowFuncExpr[V]
func NthValue[V any](x Expr[V], n int) NullWindowFuncExpr[V]
func Ntile(n int) WindowFuncExpr[int64]
func NtileExpr[N any](n Expr[N]) WindowFuncExpr[int64]
func NullCall[ResultType any](name string, args ...Node) NullScalarExpr[ResultType]
func NullsNotDistinct() IndexOption
func NumMultirange(ranges ...Expr[Range[Numeric]]) ScalarExpr[Multirange[Numeric]]
func NumNode(q Expr[TSQuery]) ScalarExpr[int64]
func NumNonnulls(exprs ...Node) ScalarExpr[int64]
func NumNulls(exprs ...Node) ScalarExpr[int64]
func NumRange(lo, hi Node, bounds ...string) ScalarExpr[Range[Numeric]]
func NumRangeEmpty() ScalarExpr[Range[Numeric]]
func OctetLength(s Expr[string]) ScalarExpr[int64]
func OnCommitDeleteRows() DDLClause
func OnCommitDrop() DDLClause
func OnCommitPreserveRows() DDLClause
func OpAllArray(op string, lhs, arr Node) BoolExpr
func OpAllSub(op string, lhs Node, q AnyQuery) BoolExpr
func OpAnyArray(op string, lhs, arr Node) BoolExpr
func OpAnySub(op string, lhs Node, q AnyQuery) BoolExpr
func OpClass(key Node, class string) Node
func Op[ResultType any](a Node, op sqltext.Constant_orUseUnsafeSQL, b Node) ScalarExpr[ResultType]
func Overlaps(start1, end1, start2, end2 Node) BoolExpr
func Overlay(s, placing Expr[string], from Node, count ...Node) ScalarExpr[string]
func OverlayBytes(data, placing Expr[[]byte], from Node, count ...Node) ScalarExpr[[]byte]
func PGTypeOf(expr Node) ScalarExpr[string]
func Pair(key Node, op sqltext.Constant_orUseUnsafeSQL) ExcludePair
func ParseCIDR(s string) (CIDR, error)
func ParseIdent(s Expr[string], strict ...Expr[bool]) ScalarExpr[Array[string]]
func ParseInet(s string) (Inet, error)
func ParseInterval(s string) (Interval, error)
func ParseMacAddr(s string) (MacAddr, error)
func ParseUUID(s string) (UUID, error)
func PartitionByHash(cols ...Column) TableOption
func PartitionByList(cols ...Column) TableOption
func PartitionByRange(cols ...Column) TableOption
func PercentRank() WindowFuncExpr[float64]
func PercentRankWithin(args ...Node) AggExpr[float64]
func PercentileCont(fraction Expr[float64]) NullAggExpr[float64]
func PercentileContArray(fractions Expr[Array[float64]]) NullAggExpr[Array[float64]]
func PercentileDiscArray[V any](fractions Expr[Array[float64]]) NullAggExpr[Array[V]]
func PercentileDisc[V any](fraction Expr[float64]) NullAggExpr[V]
func PhrasetoTSQuery(q Expr[string]) ScalarExpr[TSQuery]
func PhrasetoTSQueryCfg(cfg Node, q Expr[string]) ScalarExpr[TSQuery]
func Pi() ScalarExpr[float64]
func PlaintoTSQuery(q Expr[string]) ScalarExpr[TSQuery]
func PlaintoTSQueryCfg(cfg Node, q Expr[string]) ScalarExpr[TSQuery]
func Position(substr, s Expr[string]) ScalarExpr[int64]
func Pow[A, B any](lhs Expr[A], rhs Expr[B]) ScalarExpr[float64]
func Power[A, B any](a Expr[A], b Expr[B]) ScalarExpr[float64]
func QueryTree(q Expr[TSQuery]) ScalarExpr[string]
func QuoteIdent(s Expr[string]) ScalarExpr[string]
func QuoteLiteral(s Expr[string]) ScalarExpr[string]
func QuoteNullable(s Node) ScalarExpr[string]
func RPad(s Expr[string], length int, fill string) ScalarExpr[string]
func RPadExpr[N any](s Expr[string], length Expr[N], fill ...Expr[string]) ScalarExpr[string]
func RTrim(s Expr[string], chars ...Expr[string]) ScalarExpr[string]
func Radians[V any](x Expr[V]) ScalarExpr[float64]
func Random() ScalarExpr[float64]
func RandomNormal[M, S any](mean Expr[M], stddev Expr[S]) ScalarExpr[float64]
func RangeAdjacent(lhs, rhs Node) BoolExpr
func RangeAgg[T any](expr Node) NullAggExpr[Multirange[T]]
func RangeContainedByExpr(r, x Node) BoolExpr
func RangeContainedBy[T any](r Expr[Range[T]], v Range[T]) BoolExpr
func RangeContainsElemExpr(r, x Node) BoolExpr
func RangeContainsElem[T any](r Expr[Range[T]], v T) BoolExpr
func RangeContainsExpr(r, x Node) BoolExpr
func RangeContains[T any](r Expr[Range[T]], v Range[T]) BoolExpr
func RangeDiff[V any](lhs, rhs Expr[V]) ScalarExpr[V]
func RangeDoesNotExtendLeft(lhs, rhs Node) BoolExpr
func RangeDoesNotExtendRight(lhs, rhs Node) BoolExpr
func RangeIntersectAgg[V any](expr Expr[V]) NullAggExpr[V]
func RangeIntersect[V any](lhs, rhs Expr[V]) ScalarExpr[V]
func RangeIsEmpty(r Node) BoolExpr
func RangeLeftOf(lhs, rhs Node) BoolExpr
func RangeLowerInc(r Node) BoolExpr
func RangeLowerInf(r Node) BoolExpr
func RangeLower[T any](r Expr[Range[T]]) ScalarExpr[T]
func RangeMergeMultirange[T any](mr Expr[Multirange[T]]) ScalarExpr[Range[T]]
func RangeMerge[T any](r1, r2 Expr[Range[T]]) ScalarExpr[Range[T]]
func RangeOverlapsExpr(r, x Node) BoolExpr
func RangeOverlaps[T any](r Expr[Range[T]], v Range[T]) BoolExpr
func RangeRightOf(lhs, rhs Node) BoolExpr
func RangeUnion[V any](lhs, rhs Expr[V]) ScalarExpr[V]
func RangeUnnest[T any](mr Expr[Multirange[T]]) ScalarExpr[Range[T]]
func RangeUpperInc(r Node) BoolExpr
func RangeUpperInf(r Node) BoolExpr
func RangeUpper[T any](r Expr[Range[T]]) ScalarExpr[T]
func RankWithin(args ...Node) AggExpr[int64]
func RecordTable[S Shape](name string, shape S, call Node) S
func RefreshMaterializedView(v AnyMaterializedView) *RefreshMaterializedViewStmt
func RegClass(t Table) ScalarExpr[int64]
func RegexIMatch(lhs Expr[string], pattern string) BoolExpr
func RegexIMatchExpr(lhs, pattern Expr[string]) BoolExpr
func RegexMatch(lhs Expr[string], pattern string) BoolExpr
func RegexMatchExpr(lhs, pattern Expr[string]) BoolExpr
func RegexNotIMatch(lhs Expr[string], pattern string) BoolExpr
func RegexNotIMatchExpr(lhs, pattern Expr[string]) BoolExpr
func RegexNotMatch(lhs Expr[string], pattern string) BoolExpr
func RegexNotMatchExpr(lhs, pattern Expr[string]) BoolExpr
func RegexpCount(s, pattern Expr[string], opts ...Node) ScalarExpr[int64]
func RegexpInstr(s, pattern Expr[string], opts ...Node) ScalarExpr[int64]
func RegexpLike(s, pattern Expr[string], flags ...Expr[string]) BoolExpr
func RegexpMatch(s, pattern Expr[string], flags ...Expr[string]) ScalarExpr[Array[string]]
func RegexpMatches(s, pattern Expr[string], flags ...Expr[string]) ScalarExpr[Array[string]]
func RegexpReplace(s Expr[string], pattern, replacement string, flags ...string) ScalarExpr[string]
func RegexpReplaceExpr(s, pattern, replacement Expr[string], opts ...Node) ScalarExpr[string]
func RegexpSplitToArray(s, pattern Expr[string], flags ...Expr[string]) ScalarExpr[Array[string]]
func RegexpSplitToTable(s, pattern Expr[string], flags ...Expr[string]) ScalarExpr[string]
func RegexpSubstr(s, pattern Expr[string], opts ...Node) ScalarExpr[string]
func RegrAvgX[Y, X any](y Expr[Y], x Expr[X]) NullAggExpr[float64]
func RegrAvgY[Y, X any](y Expr[Y], x Expr[X]) NullAggExpr[float64]
func RegrCount[Y, X any](y Expr[Y], x Expr[X]) AggExpr[int64]
func RegrIntercept[Y, X any](y Expr[Y], x Expr[X]) NullAggExpr[float64]
func RegrR2[Y, X any](y Expr[Y], x Expr[X]) NullAggExpr[float64]
func RegrSXX[Y, X any](y Expr[Y], x Expr[X]) NullAggExpr[float64]
func RegrSXY[Y, X any](y Expr[Y], x Expr[X]) NullAggExpr[float64]
func RegrSYY[Y, X any](y Expr[Y], x Expr[X]) NullAggExpr[float64]
func RegrSlope[Y, X any](y Expr[Y], x Expr[X]) NullAggExpr[float64]
func Reindex(t Table) *ReindexStmt
func Repeat(s Expr[string], n int) ScalarExpr[string]
func RepeatExpr[N any](s Expr[string], n Expr[N]) ScalarExpr[string]
func Replace(s, from, to Expr[string]) ScalarExpr[string]
func Reset(name string) Statement
func ReturningAliases(old, new string) WriteClause
func Reverse(s Expr[string]) ScalarExpr[string]
func ReverseBytes(data Expr[[]byte]) ScalarExpr[[]byte]
func Right(s Expr[string], n int) ScalarExpr[string]
func RightExpr[N any](s Expr[string], n Expr[N]) ScalarExpr[string]
func Rollup(exprs ...Node) ScalarExpr[any]
func RoundScale[V, S any](x Expr[V], scale Expr[S]) ScalarExpr[V]
func Round[V any](x Expr[V]) ScalarExpr[V]
func RowToJSON(record Node, prettyBool ...Expr[bool]) ScalarExpr[RawJSON]
func RowsFrom[S Shape](name string, shape S, funcs ...Node) S
func SHA224(data Expr[[]byte]) ScalarExpr[[]byte]
func SHA256(data Expr[[]byte]) ScalarExpr[[]byte]
func SHA384(data Expr[[]byte]) ScalarExpr[[]byte]
func SHA512(data Expr[[]byte]) ScalarExpr[[]byte]
func Scale(x Expr[Numeric]) ScalarExpr[int64]
func SecurityBarrier() ViewOption
func SecurityInvoker() ViewOption
func SessionUser() ScalarExpr[string]
func SetBit[V any](data Expr[V], offset, newValue Node) ScalarExpr[V]
func SetByte(data Expr[[]byte], offset, newValue Node) ScalarExpr[[]byte]
func SetConfig(name, value string) ScalarExpr[string]
func SetConfigSession(name, value string) ScalarExpr[string]
func SetConstraints(deferred bool, cs ...ConstraintRef) Statement
func SetLocal(name string, value any) Statement
func SetSession(name string, value any) Statement
func SetWeight(vec Expr[TSVector], weight string, lexemes ...Expr[Array[string]]) ScalarExpr[TSVector]
func Setseed(seed Expr[float64]) ScalarExpr[any]
func ShiftLeft[V, S any](lhs Expr[V], shift Expr[S]) ScalarExpr[V]
func ShiftRight[V, S any](lhs Expr[V], shift Expr[S]) ScalarExpr[V]
func Sign[V any](x Expr[V]) ScalarExpr[V]
func SimilarTo(lhs Expr[string], pattern string) BoolExpr
func SimilarToEscaped(lhs Expr[string], pattern, escape string) BoolExpr
func SimpleCase[S, V any](subject Expr[S]) *SimpleCaseBuilder[S, V]
func Sin[V any](x Expr[V]) ScalarExpr[float64]
func Sind[V any](x Expr[V]) ScalarExpr[float64]
func Sinh[V any](x Expr[V]) ScalarExpr[float64]
func SplitPart[N any](s, delimiter Expr[string], field Expr[N]) ScalarExpr[string]
func SqrtOp[V any](expr Expr[V]) ScalarExpr[float64]
func Sqrt[V any](x Expr[V]) ScalarExpr[float64]
func StartsWith(s, prefix Expr[string]) BoolExpr
func StatementTimestamp() ScalarExpr[time.Time]
func StddevPop[V any](expr Expr[V]) NullAggExpr[float64]
func StddevSamp[V any](expr Expr[V]) NullAggExpr[float64]
func Stddev[V any](expr Expr[V]) NullAggExpr[float64]
func StringAgg(x Expr[string], delimiter string) NullAggExpr[string]
func StringAggExpr[V any](x, delimiter Expr[V]) NullAggExpr[V]
func StringToArray(str, sep Expr[string], nullStr ...Expr[string]) ScalarExpr[Array[string]]
func StripTSVector(vec Expr[TSVector]) ScalarExpr[TSVector]
func Strpos(s, substr Expr[string]) ScalarExpr[int64]
func Substr(s Expr[string], start Node, count ...Node) ScalarExpr[string]
func SubstrBytes(data Expr[[]byte], start Node, count ...Node) ScalarExpr[[]byte]
func Substring(s Expr[string], start Node, count ...Node) ScalarExpr[string]
func SubstringPattern(s, pattern Expr[string]) ScalarExpr[string]
func SubstringSimilar(s, pattern Expr[string], escape string) ScalarExpr[string]
func SystemCol[T any](t Source, name string) Col[T]
func TSAnd(a, b Expr[TSQuery]) ScalarExpr[TSQuery]
func TSConcat(a, b Expr[TSVector]) ScalarExpr[TSVector]
func TSConfig(name string) ScalarExpr[string]
func TSDelete(vec Expr[TSVector], lexeme Node) ScalarExpr[TSVector]
func TSDistance(a, b Expr[TSQuery], n int) ScalarExpr[TSQuery]
func TSFilter(vec Expr[TSVector], weights Expr[Array[string]]) ScalarExpr[TSVector]
func TSFollowedBy(a, b Expr[TSQuery]) ScalarExpr[TSQuery]
func TSHeadline(doc Expr[string], q Expr[TSQuery], opts ...Node) ScalarExpr[string]
func TSHeadlineCfg(cfg Node, doc Expr[string], q Expr[TSQuery], opts ...Node) ScalarExpr[string]
func TSMatches(vec Expr[TSVector], q Expr[TSQuery]) BoolExpr
func TSMultirange(ranges ...Expr[Range[time.Time]]) ScalarExpr[Multirange[time.Time]]
func TSNot(q Expr[TSQuery]) ScalarExpr[TSQuery]
func TSOr(a, b Expr[TSQuery]) ScalarExpr[TSQuery]
func TSRange(lo, hi Node, bounds ...string) ScalarExpr[Range[time.Time]]
func TSRangeEmpty() ScalarExpr[Range[time.Time]]
func TSRank(vec Expr[TSVector], q Expr[TSQuery], extra ...Node) ScalarExpr[float64]
func TSRankCD(vec Expr[TSVector], q Expr[TSQuery], extra ...Node) ScalarExpr[float64]
func TSRankWeights(weights Expr[Array[float32]], vec Expr[TSVector], q Expr[TSQuery], extra ...Node) ScalarExpr[float64]
func TSRewrite(q, target, substitute Expr[TSQuery]) ScalarExpr[TSQuery]
func TSTZMultirange(ranges ...Expr[Range[time.Time]]) ScalarExpr[Multirange[time.Time]]
func TSTZRange(lo, hi Node, bounds ...string) ScalarExpr[Range[time.Time]]
func TSTZRangeEmpty() ScalarExpr[Range[time.Time]]
func TSVectorToArray(vec Expr[TSVector]) ScalarExpr[Array[string]]
func TableClause[S Source](s S, tpl sqltext.Constant_orUseUnsafeSQL, args ...any) S
func Tan[V any](x Expr[V]) ScalarExpr[float64]
func Tand[V any](x Expr[V]) ScalarExpr[float64]
func Tanh[V any](x Expr[V]) ScalarExpr[float64]
func TimeFromTime(t time.Time) Time
func TimeOfDay() ScalarExpr[string]
func ToASCII(s Expr[string], encoding ...Expr[string]) ScalarExpr[string]
func ToBin[V any](n Expr[V]) ScalarExpr[string]
func ToChar(expr Node, format Expr[string]) ScalarExpr[string]
func ToDate(text, format Expr[string]) ScalarExpr[Date]
func ToHex[V any](n Expr[V]) ScalarExpr[string]
func ToJSON(val Node) ScalarExpr[RawJSON]
func ToJSONB(val Node) ScalarExpr[RawJSON]
func ToMultirange[T any](r Expr[Range[T]]) ScalarExpr[Multirange[T]]
func ToNumber(text, format Expr[string]) ScalarExpr[Numeric]
func ToOct[V any](n Expr[V]) ScalarExpr[string]
func ToTSQuery(q Expr[string]) ScalarExpr[TSQuery]
func ToTSQueryCfg(cfg Node, q Expr[string]) ScalarExpr[TSQuery]
func ToTSVector(doc Expr[string]) ScalarExpr[TSVector]
func ToTSVectorCfg(cfg Node, doc Expr[string]) ScalarExpr[TSVector]
func ToTimestamp(epoch Expr[float64]) ScalarExpr[time.Time]
func ToTimestampText(text, format Expr[string]) ScalarExpr[time.Time]
func TransactionTimestamp() ScalarExpr[time.Time]
func Translate(s, from, to Expr[string]) ScalarExpr[string]
func Trim(mode string, chars Expr[string], expr Expr[string]) ScalarExpr[string]
func TrimArray[T any](arr Expr[Array[T]], n Node) ScalarExpr[Array[T]]
func TrimScale(x Expr[Numeric]) ScalarExpr[Numeric]
func TruncScale[V, S any](x Expr[V], scale Expr[S]) ScalarExpr[V]
func Trunc[V any](x Expr[V]) ScalarExpr[V]
func TryAdvisoryLock(key string) ScalarExpr[bool]
func TryAdvisoryLockInt64(key int64) ScalarExpr[bool]
func TryAdvisoryXactLock(key string) ScalarExpr[bool]
func TryAdvisoryXactLockInt64(k int64) ScalarExpr[bool]
func TypedVal[V any](val V, pgType Type) ScalarExpr[V]
func UUIDExtractTimestamp(u Expr[UUID]) ScalarExpr[time.Time]
func UUIDExtractVersion(u Expr[UUID]) ScalarExpr[int64]
func UUIDv4() ScalarExpr[UUID]
func UUIDv7() ScalarExpr[UUID]
func UUIDv7Shift(shift Expr[Interval]) ScalarExpr[UUID]
func UnicodeAssigned(s Expr[string]) BoolExpr
func Unlisten(channel string) Statement
func UnnestRows[S Source](rs *RowSet[S]) *RowSet[S]
func UnnestTable[S Shape](name string, shape S, arrays ...Node) S
func UnnestWithOrdinality[S Shape](name string, shape S, arrays ...Node) S
func Unnest[T any](arr Expr[Array[T]]) ScalarExpr[T]
func Vacuum(ts ...Table) *VacuumStmt
func VarPop[V any](expr Expr[V]) NullAggExpr[float64]
func VarSamp[V any](expr Expr[V]) NullAggExpr[float64]
func Variance[V any](expr Expr[V]) NullAggExpr[float64]
func Version() ScalarExpr[string]
func WebsearchToTSQuery(q Expr[string]) ScalarExpr[TSQuery]
func WebsearchToTSQueryCfg(cfg Node, q Expr[string]) ScalarExpr[TSQuery]
func WidthBucketThresholds[V any](operand Expr[V], thresholds Node) ScalarExpr[int64]
func WidthBucket[V, B, C any](operand Expr[V], b1, b2 Expr[B], count Expr[C]) ScalarExpr[int64]
func WithDeferrable() TxOption
func WithSnapshot(id string) TxOption
func XMLAgg(expr Expr[XML]) NullAggExpr[XML]
func XMLColByRef() XMLTableColOption
func XMLColByValue() XMLTableColOption
func XMLColDefault(val any) XMLTableColOption
func XMLColNotNull() XMLTableColOption
func XMLColNull() XMLTableColOption
func XMLComment(text Expr[string]) ScalarExpr[XML]
func XMLConcat(xmls ...Expr[XML]) ScalarExpr[XML]
func XMLDefaultNamespace(uri string) XMLTableOption
func XMLElement(name string, attrs []XMLAttr, content ...Node) ScalarExpr[XML]
func XMLExists(xpath Expr[string], xml Expr[XML]) BoolExpr
func XMLForest(fields ...XMLAttr) ScalarExpr[XML]
func XMLNamespace(uri, prefix string) XMLTableOption
func XMLPI(name string, content ...Expr[string]) ScalarExpr[XML]
func XMLParse(kind string, content Expr[string]) ScalarExpr[XML]
func XMLPassing(val any) XMLTableOption
func XMLPassingByRef() XMLTableOption
func XMLPassingByValue() XMLTableOption
func XMLRoot(xml Expr[XML], version string, standalone ...string) ScalarExpr[XML]
func XMLSerialize(kind string, xml Expr[XML], pgType Type) ScalarExpr[string]
func XMLTableCol(name string, pgType Type, path string, opts ...XMLTableColOption) XMLTableColumn
func XMLTableOrdinality(name string) XMLTableColumn
func XMLTable[S Shape](name string, shape S, rowXPath string, xml Node, cols []XMLTableColumn, opts ...XMLTableOption) S
func XMLText(text Expr[string]) ScalarExpr[XML]
func XPath(xpath Expr[string], xml Expr[XML], ns ...Node) ScalarExpr[Array[XML]]
func XPathExists(xpath Expr[string], xml Expr[XML], ns ...Node) BoolExpr
```
