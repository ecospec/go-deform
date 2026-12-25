# my API Reference

Import path: `github.com/ecospec/go-deform/my`

Package my holds what only MySQL has: its functions, statements, clauses and options. Everything
here carries the MySQL mark, so ToSQL on another database returns deform.ErrUnsupportedByDialect.

A statement is a value: db.Exec(ctx, my.OptimizeTable(...)). A clause goes into Ext, an option into
TableDef.Add, TableDef.Column or IndexSpec.Add.

## Constants and Variables

```go
const ExplainFormatJSON = "JSON"
const ExplainFormatTree = "TREE"
```

## Types

```go
type AddPartitionStmt struct
type ExplainFormatType string
type ExplainOption func(*ir.Stmt) *ir.Stmt
type ListPartitions struct
type MatchExpr struct
type MatchScore struct
type RangePartitions struct
type ReorganizePartitionStmt struct
type TriggerStmt struct
type UserStmt struct
```

## Functions and Methods

```go
func (m MatchExpr) Against(q string) MatchScore
func (m MatchExpr) AgainstBoolean(q string) MatchScore
func (m MatchExpr) AgainstQueryExpansion(q string) MatchScore
func (p *ListPartitions) In(name string, values ...any) *ListPartitions
func (p *RangePartitions) LessThan(name string, bound ...any) *RangePartitions
func (s *AddPartitionStmt) In(values ...any) *AddPartitionStmt
func (s *AddPartitionStmt) LessThan(bound ...any) *AddPartitionStmt
func (s *ReorganizePartitionStmt) In(name string, values ...any) *ReorganizePartitionStmt
func (s *ReorganizePartitionStmt) LessThan(name string, bound ...any) *ReorganizePartitionStmt
func (s *UserStmt) AccountLock() *UserStmt
func (s *UserStmt) AccountUnlock() *UserStmt
func (s *UserStmt) IfNotExists() *UserStmt
func (s *UserStmt) Password(p SecretValue) *UserStmt
func (s MatchScore) Matches() BoolExpr
func AESDecrypt(x Expr[[]byte], key string) NullScalarExpr[[]byte]
func AESDecryptExpr(x Expr[[]byte], key Expr[string]) NullScalarExpr[[]byte]
func AESEncrypt(x Node, key string) NullScalarExpr[[]byte]
func AESEncryptExpr(x Node, key Expr[string]) NullScalarExpr[[]byte]
func ASCII(s Expr[string]) ScalarExpr[int64]
func Account(user, host string) Role
func AddPartition(t Table, name string) *AddPartitionStmt
func AddTimeExpr[Res any](t Operand[time.Time, Res], d Expr[string]) Res
func AddTime[Res any](t Operand[time.Time, Res], d string) Res
func Algorithm(value string) DDLClause
func AllTables(database string) GrantObject
func AlterUser(a Role) *UserStmt
func AnalyzeTable[T any](t Table, fn func(*Row) T) RowsOf[T]
func AnyValue[T any, Res any](x Operand[T, Res]) Res
func AutoIncrement(n int64) TableOption
func Avg[N Number](x Expr[N]) NullAggExpr[float64]
func Benchmark(count int64, x Node) ScalarExpr[int64]
func BenchmarkExpr(count Expr[int64], x Node) ScalarExpr[int64]
func BinToUUID(x Expr[[]byte], swap ...bool) ScalarExpr[string]
func Bin[N Number](n Expr[N]) ScalarExpr[string]
func BitAndAgg[N Number](x Expr[N]) AggExpr[uint64]
func BitCount(x Node) ScalarExpr[int64]
func BitLength(s Expr[string]) ScalarExpr[int64]
func BitOrAgg[N Number](x Expr[N]) AggExpr[uint64]
func BitXorAgg[N Number](x Expr[N]) AggExpr[uint64]
func CRC32(x Node) ScalarExpr[int64]
func CallAgg[ResultType any](name string, args ...Node) NullAggExpr[ResultType]
func Call[ResultType any](name string, args ...Node) ScalarExpr[ResultType]
func Char(codes ...Node) ScalarExpr[string]
func Character(codes ...Node) ScalarExpr[string]
func CharacterSet(name string) ColumnOption
func Charset(x Node) ScalarExpr[string]
func CheckTable[T any](t Table, fn func(*Row) T) RowsOf[T]
func Clause(tpl sqltext.Constant_orUseUnsafeSQL, args ...any) ir.RawClause
func Coercibility(x Node) ScalarExpr[int64]
func Collation(x Node) ScalarExpr[string]
func ColumnCollate(name string) ColumnOption
func Compress(x Node) ScalarExpr[[]byte]
func ConnectionID() ScalarExpr[int64]
func Conv(x Node, from, to int) NullScalarExpr[string]
func ConvExpr(x Node, from, to Expr[int64]) NullScalarExpr[string]
func ConvertTZ(t Expr[time.Time], from, to string) NullScalarExpr[time.Time]
func ConvertTZExpr(t Expr[time.Time], from, to Expr[string]) NullScalarExpr[time.Time]
func ConvertUsing[Res any](x Operand[string, Res], charset string) Res
func Cot[N Number](x Expr[N]) NullScalarExpr[float64]
func CreateRole(name string) *CreateStmt
func CreateUser(a Role) *UserStmt
func CurDate() ScalarExpr[time.Time]
func CurTime(fsp ...int) ScalarExpr[string]
func CurrentDate() ScalarExpr[time.Time]
func CurrentRole() ScalarExpr[string]
func CurrentTime(fsp ...int) ScalarExpr[string]
func CurrentUser() ScalarExpr[string]
func Database() NullScalarExpr[string]
func DateAddExpr(t Expr[time.Time], n Expr[int64], unit string) NullScalarExpr[time.Time]
func DateAdd[Res any](t Operand[time.Time, Res], n int64, unit string) Res
func DateDiff(a, b Expr[time.Time]) ScalarExpr[int64]
func DateFormat(t Expr[time.Time], format string) ScalarExpr[string]
func DateFormatExpr(t Expr[time.Time], format Expr[string]) ScalarExpr[string]
func DateSubExpr(t Expr[time.Time], n Expr[int64], unit string) NullScalarExpr[time.Time]
func DateSub[Res any](t Operand[time.Time, Res], n int64, unit string) Res
func DayName(t Expr[time.Time]) ScalarExpr[string]
func DayOfMonth(t Expr[time.Time]) ScalarExpr[int64]
func DayOfWeek(t Expr[time.Time]) ScalarExpr[int64]
func DayOfYear(t Expr[time.Time]) ScalarExpr[int64]
func DefaultCharset(name string) TableOption
func DefaultCollate(name string) TableOption
func Definer(a Role) ViewOption
func DropPartition(t Table, names ...string) Statement
func DropRole(name string) *DropStmt
func DropUser(a Role) *DropStmt
func EltExpr[N Number](n Expr[N], xs ...Expr[string]) NullScalarExpr[string]
func Elt[N Number](n Expr[N], xs ...string) NullScalarExpr[string]
func Engine(name string) TableOption
func Explain(q Statement, opts ...ExplainOption) RowsOf[string]
func ExplainAnalyze() ExplainOption
func ExplainFormat(format ExplainFormatType) ExplainOption
func ExportSetExpr[N Number](bits Expr[N], on, off Expr[string], sep ...Expr[string]) ScalarExpr[string]
func ExportSet[N Number](bits Expr[N], on, off string, sep ...string) ScalarExpr[string]
func Extract(unit string, t Expr[time.Time]) ScalarExpr[int64]
func ExtractValue(xml Expr[string], xpath string) ScalarExpr[string]
func ExtractValueExpr(xml, xpath Expr[string]) ScalarExpr[string]
func FieldExpr[T any](x Expr[T], ys ...Expr[T]) ScalarExpr[int64]
func Field[T any](x Expr[T], vs ...T) ScalarExpr[int64]
func FindInSet(v string, list Expr[string]) ScalarExpr[int64]
func FindInSetExpr(v, list Expr[string]) ScalarExpr[int64]
func ForceIndex[S Source](s S, is ...IndexRef) S
func FormatBytes[N Number](x Expr[N]) ScalarExpr[string]
func FormatExpr[N Number](x Expr[N], decimals Expr[int64], locale ...Expr[string]) ScalarExpr[string]
func FormatPicoTime[N Number](x Expr[N]) ScalarExpr[string]
func Format[N Number](x Expr[N], decimals int, locale ...string) ScalarExpr[string]
func FoundRows() ScalarExpr[int64]
func FromBase64(s Expr[string]) NullScalarExpr[[]byte]
func FromDays[N Number](n Expr[N]) ScalarExpr[time.Time]
func FromUnixTime[N Number](n Expr[N]) ScalarExpr[time.Time]
func FullText() IndexOption
func GTIDSubset(a, b Expr[string]) BoolExpr
func GTIDSubtract(a, b Expr[string]) ScalarExpr[string]
func GeometryCollection(gs ...Node) ScalarExpr[[]byte]
func GetLock(name string, timeout int) NullScalarExpr[int64]
func GroupConcat(x Node, separator ...string) NullAggExpr[string]
func Grouping(xs ...Node) ScalarExpr[int64]
func Hex(x Node) ScalarExpr[string]
func Hint(tpl sqltext.Constant_orUseUnsafeSQL) ir.QueryClause
func Hour(t Expr[time.Time]) ScalarExpr[int64]
func ICUVersion() ScalarExpr[string]
func IfExpr[T any](c BoolExpr, a, b Expr[T]) NullScalarExpr[T]
func IfNullExpr[T, Res any](x Expr[T], y Operand[T, Res]) Res
func IfNull[T any](x Expr[T], v T) ScalarExpr[T]
func IfThen(c BoolExpr, then ...TriggerBody) Statement
func If[T any](c BoolExpr, a, b T) ScalarExpr[T]
func Ignore() WriteClause
func IgnoreIndex[S Source](s S, is ...IndexRef) S
func Inet6AToN(s Expr[string]) NullScalarExpr[[]byte]
func Inet6NToA(x Expr[[]byte]) NullScalarExpr[string]
func InetAToN(s Expr[string]) NullScalarExpr[int64]
func InetNToA[N Number](n Expr[N]) NullScalarExpr[string]
func Instr(s Expr[string], substr string) ScalarExpr[int64]
func InstrExpr(s, substr Expr[string]) ScalarExpr[int64]
func Interval(n int64, unit string) Node
func Invisible() ColumnOption
func IsFreeLock(name string) NullScalarExpr[int64]
func IsIPv4(s Node) BoolExpr
func IsIPv4Compat(x Node) BoolExpr
func IsIPv4Mapped(x Node) BoolExpr
func IsIPv6(s Node) BoolExpr
func IsNull(x Node) BoolExpr
func IsUUID(s Node) BoolExpr
func IsUsedLock(name string) NullScalarExpr[int64]
func JSONArray(xs ...Node) ScalarExpr[RawJSON]
func JSONArrayAgg(x Node) NullAggExpr[RawJSON]
func JSONArrayAppend(doc Node, path string, v any, more ...any) ScalarExpr[RawJSON]
func JSONArrayInsert(doc Node, path string, v any, more ...any) ScalarExpr[RawJSON]
func JSONContains(doc Node, candidate any, path ...string) BoolExpr
func JSONContainsPath(doc Node, oneOrAll string, paths ...string) BoolExpr
func JSONDepth(doc Node) ScalarExpr[int64]
func JSONExtract(doc Node, path string, more ...string) NullScalarExpr[RawJSON]
func JSONExtractExpr(doc Node, path Expr[string], more ...Expr[string]) NullScalarExpr[RawJSON]
func JSONInsert(doc Node, path string, v any, more ...any) ScalarExpr[RawJSON]
func JSONKeys(doc Node, path ...string) NullScalarExpr[RawJSON]
func JSONLength(doc Node, path ...string) NullScalarExpr[int64]
func JSONMergePatch(docs ...Node) ScalarExpr[RawJSON]
func JSONMergePreserve(docs ...Node) ScalarExpr[RawJSON]
func JSONObject(kvs ...Node) ScalarExpr[RawJSON]
func JSONObjectAgg(k, v Node) NullAggExpr[RawJSON]
func JSONOverlaps(a, b Node) BoolExpr
func JSONPretty(doc Node) ScalarExpr[string]
func JSONQuote(s Expr[string]) ScalarExpr[string]
func JSONRemove(doc Node, path string, more ...string) ScalarExpr[RawJSON]
func JSONReplace(doc Node, path string, v any, more ...any) ScalarExpr[RawJSON]
func JSONSchemaValid(schema string, doc Node) BoolExpr
func JSONSchemaValidExpr(schema Expr[string], doc Node) BoolExpr
func JSONSchemaValidationReport(schema string, doc Node) ScalarExpr[RawJSON]
func JSONSchemaValidationReportExpr(schema Expr[string], doc Node) ScalarExpr[RawJSON]
func JSONSearch(doc Node, oneOrAll, pattern string, rest ...string) NullScalarExpr[RawJSON]
func JSONSearchExpr(doc Node, oneOrAll string, pattern Expr[string], rest ...string) NullScalarExpr[RawJSON]
func JSONSet(doc Node, path string, v any, more ...any) ScalarExpr[RawJSON]
func JSONStorageFree(doc Node) ScalarExpr[int64]
func JSONStorageSize(doc Node) ScalarExpr[int64]
func JSONTableRows[S Source](rs *RowSet[S]) *RowSet[S]
func JSONTable[S Shape](name string, shape S, doc Node, path string) S
func JSONType(doc Node) ScalarExpr[string]
func JSONUnquote(doc Node) ScalarExpr[string]
func JSONValid(x Node) BoolExpr
func JSONValue[T any](doc Node, path string) NullScalarExpr[T]
func Kill(id int64) Statement
func KillQuery(id int64) Statement
func LPadExpr[Res any](s Operand[string, Res], n Expr[int64], fill Expr[string]) Res
func LPad[Res any](s Operand[string, Res], n int, fill string) Res
func LastDay[Res any](t Operand[time.Time, Res]) Res
func LastInsertID(x ...Expr[int64]) ScalarExpr[int64]
func LeftExpr[Res any](s Operand[string, Res], n Expr[int64]) Res
func Left[Res any](s Operand[string, Res], n int) Res
func Length(x Node) ScalarExpr[int64]
func LoadFile(s Expr[string]) NullScalarExpr[[]byte]
func Locate(substr string, s Expr[string], pos ...int) ScalarExpr[int64]
func LocateExpr(substr, s Expr[string], pos ...Expr[int64]) ScalarExpr[int64]
func Lock(value string) DDLClause
func Log2[N Number](x Expr[N]) NullScalarExpr[float64]
func Log[N Number](x Expr[N]) NullScalarExpr[float64]
func MBRContains(a, b Node) BoolExpr
func MBRCoveredBy(a, b Node) BoolExpr
func MBRCovers(a, b Node) BoolExpr
func MBRDisjoint(a, b Node) BoolExpr
func MBREquals(a, b Node) BoolExpr
func MBRIntersects(a, b Node) BoolExpr
func MBROverlaps(a, b Node) BoolExpr
func MBRTouches(a, b Node) BoolExpr
func MBRWithin(a, b Node) BoolExpr
func MD5(x Node) ScalarExpr[string]
func MakeDateExpr[N Number](year Expr[N], day Expr[int64]) NullScalarExpr[time.Time]
func MakeDate[N Number](year Expr[N], day int) NullScalarExpr[time.Time]
func MakeSetExpr[N Number](bits Expr[N], xs ...Expr[string]) ScalarExpr[string]
func MakeSet[N Number](bits Expr[N], xs ...string) ScalarExpr[string]
func MakeTimeExpr[N Number](hour Expr[N], minute, second Expr[int64]) NullScalarExpr[string]
func MakeTime[N Number](hour Expr[N], minute, second int) NullScalarExpr[string]
func Match(cols ...Column) MatchExpr
func MaxExecutionTime(ms int) SelectClause
func Microsecond(t Expr[time.Time]) ScalarExpr[int64]
func Minute(t Expr[time.Time]) ScalarExpr[int64]
func Month(t Expr[time.Time]) ScalarExpr[int64]
func MonthName(t Expr[time.Time]) ScalarExpr[string]
func Now(fsp ...int) ScalarExpr[time.Time]
func NullCall[ResultType any](name string, args ...Node) NullScalarExpr[ResultType]
func Oct[N Number](n Expr[N]) ScalarExpr[string]
func OnUpdateCurrentTimestamp() ColumnOption
func Op[ResultType any](a Node, op sqltext.Constant_orUseUnsafeSQL, b Node) ScalarExpr[ResultType]
func OptimizeTable[T any](t Table, fn func(*Row) T) RowsOf[T]
func Ord(s Expr[string]) ScalarExpr[int64]
func PSCurrentThreadID() NullScalarExpr[int64]
func PSThreadID[N Number](id Expr[N]) NullScalarExpr[int64]
func PartitionBy() DDLClause
func PartitionByHash(e Node, n int) TableOption
func PartitionByListColumns(cols ...Column) *ListPartitions
func PartitionByRangeColumns(cols ...Column) *RangePartitions
func Partition[S Source](s S, names ...string) S
func PeriodAddExpr[N Number](p Expr[N], months Expr[int64]) ScalarExpr[int64]
func PeriodAdd[N Number](p Expr[N], months int) ScalarExpr[int64]
func PeriodDiff[N Number, M Number](a Expr[N], b Expr[M]) ScalarExpr[int64]
func Point[N Number, M Number](x Expr[N], y Expr[M]) ScalarExpr[[]byte]
func Position(substr string, s Expr[string]) ScalarExpr[int64]
func PositionExpr(substr, s Expr[string]) ScalarExpr[int64]
func Prefix(c Column, n int) Node
func Quarter(t Expr[time.Time]) ScalarExpr[int64]
func Quote(s Expr[string]) ScalarExpr[string]
func RPadExpr[Res any](s Operand[string, Res], n Expr[int64], fill Expr[string]) Res
func RPad[Res any](s Operand[string, Res], n int, fill string) Res
func Rand(seed ...int) ScalarExpr[float64]
func RandomBytes(n int) ScalarExpr[[]byte]
func RegexpInstr(s Expr[string], pattern string, opts ...any) ScalarExpr[int64]
func RegexpInstrExpr(s, pattern Expr[string], opts ...any) ScalarExpr[int64]
func RegexpLike(s Expr[string], pattern string, matchType ...string) BoolExpr
func RegexpLikeExpr(s, pattern Expr[string], matchType ...Expr[string]) BoolExpr
func RegexpReplaceExpr[Res any](s Operand[string, Res], pattern, replacement Expr[string], opts ...any) Res
func RegexpReplace[Res any](s Operand[string, Res], pattern, replacement string, opts ...any) Res
func RegexpSubstr(s Expr[string], pattern string, opts ...any) NullScalarExpr[string]
func RegexpSubstrExpr(s, pattern Expr[string], opts ...any) NullScalarExpr[string]
func ReleaseAllLocks() ScalarExpr[int64]
func ReleaseLock(name string) NullScalarExpr[int64]
func ReorganizePartition(t Table, names ...string) *ReorganizePartitionStmt
func RepeatExpr[Res any](s Operand[string, Res], n Expr[int64]) Res
func Repeat[Res any](s Operand[string, Res], n int) Res
func ReplaceInto(t Target) *InsertQuery
func ResetSession(name string) Statement
func Reverse[Res any](s Operand[string, Res]) Res
func RightExpr[Res any](s Operand[string, Res], n Expr[int64]) Res
func Right[Res any](s Operand[string, Res], n int) Res
func RolesGraphml() ScalarExpr[string]
func Round[T, Res any](x Operand[T, Res], decimals ...int) Res
func RowCount() ScalarExpr[int64]
func SHA1(x Node) ScalarExpr[string]
func SHA2(x Node, bits int) NullScalarExpr[string]
func SHA2Expr(x Node, bits Expr[int64]) NullScalarExpr[string]
func SQLSecurityDefiner() ViewOption
func SQLSecurityInvoker() ViewOption
func STArea(g Node) ScalarExpr[float64]
func STAsBinary(g Node) ScalarExpr[[]byte]
func STAsGeoJSON(g Node, opts ...int) ScalarExpr[RawJSON]
func STAsText(g Node) ScalarExpr[string]
func STBuffer(g Node, d float64, strategies ...Node) ScalarExpr[[]byte]
func STBufferExpr(g Node, d Expr[float64], strategies ...Node) ScalarExpr[[]byte]
func STBufferStrategy(name string, points ...float64) ScalarExpr[[]byte]
func STCentroid(g Node) NullScalarExpr[[]byte]
func STContains(a, b Node) BoolExpr
func STConvexHull(g Node) NullScalarExpr[[]byte]
func STCrosses(a, b Node) BoolExpr
func STDifference(a, b Node) ScalarExpr[[]byte]
func STDimension(g Node) ScalarExpr[int64]
func STDisjoint(a, b Node) BoolExpr
func STDistance(a, b Node, unit ...string) NullScalarExpr[float64]
func STDistanceSphere(a, b Node, radius ...float64) NullScalarExpr[float64]
func STEndPoint(g Node) NullScalarExpr[[]byte]
func STEnvelope(g Node) ScalarExpr[[]byte]
func STEquals(a, b Node) BoolExpr
func STExteriorRing(g Node) NullScalarExpr[[]byte]
func STFrechetDistance(a, b Node) NullScalarExpr[float64]
func STGeoHash(g Node, maxLength int) ScalarExpr[string]
func STGeoHashExpr(g Node, maxLength Expr[int64]) ScalarExpr[string]
func STGeomCollFromText(s Expr[string], srid ...int) ScalarExpr[[]byte]
func STGeomCollFromWKB(x Expr[[]byte], srid ...int) ScalarExpr[[]byte]
func STGeomFromGeoJSON(doc Node, opts ...int) ScalarExpr[[]byte]
func STGeomFromText(s Expr[string], srid ...int) ScalarExpr[[]byte]
func STGeomFromWKB(x Expr[[]byte], srid ...int) ScalarExpr[[]byte]
func STGeometryN(g Node, n int) NullScalarExpr[[]byte]
func STGeometryNExpr(g Node, n Expr[int64]) NullScalarExpr[[]byte]
func STGeometryType(g Node) ScalarExpr[string]
func STHausdorffDistance(a, b Node) NullScalarExpr[float64]
func STInteriorRingN(g Node, n int) NullScalarExpr[[]byte]
func STInteriorRingNExpr(g Node, n Expr[int64]) NullScalarExpr[[]byte]
func STIntersection(a, b Node) ScalarExpr[[]byte]
func STIntersects(a, b Node) BoolExpr
func STIsClosed(g Node) BoolExpr
func STIsEmpty(g Node) BoolExpr
func STIsSimple(g Node) BoolExpr
func STIsValid(g Node) BoolExpr
func STLatFromGeoHash(s Expr[string]) ScalarExpr[float64]
func STLatitude(g Node) ScalarExpr[float64]
func STLength(g Node, unit ...string) NullScalarExpr[float64]
func STLineFromText(s Expr[string], srid ...int) ScalarExpr[[]byte]
func STLineFromWKB(x Expr[[]byte], srid ...int) ScalarExpr[[]byte]
func STLineInterpolatePoint(g Node, fraction float64) ScalarExpr[[]byte]
func STLineInterpolatePointExpr(g Node, fraction Expr[float64]) ScalarExpr[[]byte]
func STLineInterpolatePoints(g Node, fraction float64) ScalarExpr[[]byte]
func STLineInterpolatePointsExpr(g Node, fraction Expr[float64]) ScalarExpr[[]byte]
func STLongFromGeoHash(s Expr[string]) ScalarExpr[float64]
func STLongitude(g Node) ScalarExpr[float64]
func STMLineFromText(s Expr[string], srid ...int) ScalarExpr[[]byte]
func STMLineFromWKB(x Expr[[]byte], srid ...int) ScalarExpr[[]byte]
func STMPointFromText(s Expr[string], srid ...int) ScalarExpr[[]byte]
func STMPointFromWKB(x Expr[[]byte], srid ...int) ScalarExpr[[]byte]
func STMPolyFromText(s Expr[string], srid ...int) ScalarExpr[[]byte]
func STMPolyFromWKB(x Expr[[]byte], srid ...int) ScalarExpr[[]byte]
func STMakeEnvelope(a, b Node) ScalarExpr[[]byte]
func STNumGeometries(g Node) NullScalarExpr[int64]
func STNumInteriorRings(g Node) NullScalarExpr[int64]
func STNumPoints(g Node) NullScalarExpr[int64]
func STOverlaps(a, b Node) BoolExpr
func STPointAtDistance(g Node, d float64) ScalarExpr[[]byte]
func STPointAtDistanceExpr(g Node, d Expr[float64]) ScalarExpr[[]byte]
func STPointFromGeoHash(s Expr[string], srid int) ScalarExpr[[]byte]
func STPointFromGeoHashExpr(s Expr[string], srid Expr[int64]) ScalarExpr[[]byte]
func STPointFromText(s Expr[string], srid ...int) ScalarExpr[[]byte]
func STPointFromWKB(x Expr[[]byte], srid ...int) ScalarExpr[[]byte]
func STPointN(g Node, n int) NullScalarExpr[[]byte]
func STPointNExpr(g Node, n Expr[int64]) NullScalarExpr[[]byte]
func STPolyFromText(s Expr[string], srid ...int) ScalarExpr[[]byte]
func STPolyFromWKB(x Expr[[]byte], srid ...int) ScalarExpr[[]byte]
func STSRID(g Node) ScalarExpr[int64]
func STSimplify(g Node, d float64) NullScalarExpr[[]byte]
func STSimplifyExpr(g Node, d Expr[float64]) NullScalarExpr[[]byte]
func STStartPoint(g Node) NullScalarExpr[[]byte]
func STSwapXY(g Node) ScalarExpr[[]byte]
func STSymDifference(a, b Node) ScalarExpr[[]byte]
func STTouches(a, b Node) BoolExpr
func STTransform(g Node, srid int) ScalarExpr[[]byte]
func STTransformExpr(g Node, srid Expr[int64]) ScalarExpr[[]byte]
func STUnion(a, b Node) ScalarExpr[[]byte]
func STValidate(g Node) NullScalarExpr[[]byte]
func STWithin(a, b Node) BoolExpr
func STX(g Node) ScalarExpr[float64]
func STY(g Node) ScalarExpr[float64]
func SecToTime[N Number](n Expr[N]) ScalarExpr[string]
func Second(t Expr[time.Time]) ScalarExpr[int64]
func SetNew[T any](c WritableCol[T], e Expr[T]) TriggerStmt
func SetSession(name string, value any) Statement
func ShowColumns[T any](t Source, fn func(*Row) T) RowsOf[T]
func ShowIndex[T any](t Source, fn func(*Row) T) RowsOf[T]
func Signal(sqlstate, message string) Statement
func Sleep(seconds float64) ScalarExpr[int64]
func Soundex(s Expr[string]) ScalarExpr[string]
func SourcePosWait(log string, pos int64, timeout ...int) NullScalarExpr[int64]
func Space[N Number](n Expr[N]) ScalarExpr[string]
func Spatial() IndexOption
func StatementDigest(s Expr[string]) ScalarExpr[string]
func StatementDigestText(s Expr[string]) ScalarExpr[string]
func StddevPop[N Number](x Expr[N]) NullAggExpr[float64]
func StddevSamp[N Number](x Expr[N]) NullAggExpr[float64]
func StrCmp(a, b Expr[string]) ScalarExpr[int64]
func StrToDate(s Expr[string], format string) NullScalarExpr[time.Time]
func StrToDateExpr(s, format Expr[string]) NullScalarExpr[time.Time]
func SubTimeExpr[Res any](t Operand[time.Time, Res], d Expr[string]) Res
func SubTime[Res any](t Operand[time.Time, Res], d string) Res
func SubstringIndexExpr[Res any](s Operand[string, Res], delim Expr[string], count Expr[int64]) Res
func SubstringIndex[Res any](s Operand[string, Res], delim string, count int) Res
func SysDate(fsp ...int) ScalarExpr[time.Time]
func TableClause[S Source](s S, tpl sqltext.Constant_orUseUnsafeSQL, args ...any) S
func Time(t Expr[time.Time]) ScalarExpr[string]
func TimeDiff(a, b Node) ScalarExpr[string]
func TimeFormat(x Node, format string) ScalarExpr[string]
func TimeFormatExpr(x Node, format Expr[string]) ScalarExpr[string]
func TimeToSec(x Node) ScalarExpr[int64]
func Timestamp(x Node) NullScalarExpr[time.Time]
func TimestampAddExpr[Res any](unit string, n Expr[int64], t Operand[time.Time, Res]) Res
func TimestampAdd[Res any](unit string, n int64, t Operand[time.Time, Res]) Res
func TimestampDiff(unit string, a, b Expr[time.Time]) ScalarExpr[int64]
func ToBase64(x Node) ScalarExpr[string]
func ToDays(t Expr[time.Time]) ScalarExpr[int64]
func ToSeconds(t Expr[time.Time]) ScalarExpr[int64]
func TruncateExpr[T, Res any](x Operand[T, Res], decimals Expr[int64]) Res
func TruncatePartition(t Table, names ...string) Statement
func Truncate[T, Res any](x Operand[T, Res], decimals int) Res
func UTCDate() ScalarExpr[time.Time]
func UTCTime(fsp ...int) ScalarExpr[string]
func UTCTimestamp(fsp ...int) ScalarExpr[time.Time]
func UUID() ScalarExpr[string]
func UUIDShort() ScalarExpr[uint64]
func UUIDToBin(s Expr[string], swap ...bool) ScalarExpr[[]byte]
func Uncompress(x Expr[[]byte]) NullScalarExpr[[]byte]
func UncompressedLength(x Expr[[]byte]) ScalarExpr[int64]
func Unhex(s Expr[string]) NullScalarExpr[[]byte]
func UnixTimestamp(t ...Expr[time.Time]) ScalarExpr[float64]
func UpdateXML(xml Expr[string], xpath, xmlNew string) ScalarExpr[string]
func UpdateXMLExpr(xml, xpath, xmlNew Expr[string]) ScalarExpr[string]
func UseIndex[S Source](s S, is ...IndexRef) S
func User() ScalarExpr[string]
func ValidatePasswordStrength(s Expr[string]) ScalarExpr[int64]
func VarPop[N Number](x Expr[N]) NullAggExpr[float64]
func VarSamp[N Number](x Expr[N]) NullAggExpr[float64]
func Version() ScalarExpr[string]
func WaitForExecutedGTIDSet(gtids string, timeout ...float64) ScalarExpr[int64]
func Week(t Expr[time.Time], mode ...int) ScalarExpr[int64]
func WeekOfYear(t Expr[time.Time]) ScalarExpr[int64]
func Weekday(t Expr[time.Time]) ScalarExpr[int64]
func WeightString(s Expr[string]) ScalarExpr[[]byte]
func WithConsistentSnapshot() TxOption
func WithParser(name string) IndexOption
func WithRollup() SelectClause
func Year(t Expr[time.Time]) ScalarExpr[int64]
func YearWeek(t Expr[time.Time], mode ...int) ScalarExpr[int64]
```
