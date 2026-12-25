# lite API Reference

Import path: `github.com/ecospec/go-deform/lite`

Package lite holds what only SQLite has: its functions, statements, clauses and options. Everything
here carries the SQLite mark, so ToSQL on another database returns deform.ErrUnsupportedByDialect.

A statement is a value: db.Exec(ctx, lite.Vacuum()). A clause goes into Ext, an option into
TableDef.Add or TableDef.Column.

## Types

```go
type AnyVirtualTable interface
type ForeignKeyListRel struct { ID Col[int64]; Seq Col[int64]; Table Col[string]; From Col[string]; To NullCol[string]; OnUpdate Col[string]; OnDelete Col[string]; Match Col[string] }
type IndexListRel struct { Seq Col[int64]; Name Col[string]; Unique Col[bool]; Origin Col[string]; Partial Col[bool] }
type JSONEachRel struct { Key NullCol[string]; Value NullCol[any]; Type Col[string]; Atom NullCol[any]; ID Col[int64]; Parent NullCol[int64]; FullKey Col[string]; Path Col[string] }
type Module struct
type TableXInfoRel struct { CID Col[int64]; Name Col[string]; Type Col[string]; NotNull Col[bool]; DefaultValue NullCol[string]; PrimaryKey Col[int64]; Hidden Col[int64] }
type VirtualTable struct
```

## Functions and Methods

```go
func (m Module) Content(t Table, rowid Column) Module
func (m Module) Prefix(ns ...int) Module
func (m Module) Tokenize(spec string) Module
func Acosh[N Number](x Expr[N]) NullScalarExpr[float64]
func Analyze(t Table) Statement
func Asinh[N Number](x Expr[N]) NullScalarExpr[float64]
func Atanh[N Number](x Expr[N]) NullScalarExpr[float64]
func Attach(path, schema string) Statement
func Avg[N Number](x Expr[N]) NullAggExpr[float64]
func BM25(v AnyVirtualTable, weights ...float64) ScalarExpr[float64]
func CallAgg[ResultType any](name string, args ...Node) NullAggExpr[ResultType]
func Call[ResultType any](name string, args ...Node) ScalarExpr[ResultType]
func Changes() ScalarExpr[int64]
func Char(codes ...Node) ScalarExpr[string]
func Clause(tpl sqltext.Constant_orUseUnsafeSQL, args ...any) ir.RawClause
func ColumnCollate(name string) ColumnOption
func Cosh[N Number](x Expr[N]) NullScalarExpr[float64]
func CreateVirtualTable(v AnyVirtualTable) *CreateStmt
func CurrentDate() ScalarExpr[time.Time]
func CurrentTime() ScalarExpr[string]
func DateTime(x Node, modifiers ...sqltext.Constant_orUseUnsafeSQL) ScalarExpr[time.Time]
func Detach(schema string) Statement
func DropVirtualTable(v AnyVirtualTable) *DropStmt
func ExplainQueryPlan(q Statement) RowsOf[string]
func FTS5() Module
func FTSCommand(v AnyVirtualTable, command string) Statement
func Format(format string, args ...Node) ScalarExpr[string]
func Glob(x Expr[string], pattern string) BoolExpr
func GroupConcat(x Node, separator ...string) NullAggExpr[string]
func GroupConcatExpr(x Node, sep Expr[string]) NullAggExpr[string]
func Hex(x Node) ScalarExpr[string]
func Highlight(v AnyVirtualTable, column int, open, close string) ScalarExpr[string]
func IIfExpr[T any](c BoolExpr, a, b Expr[T]) NullScalarExpr[T]
func IIf[T any](c BoolExpr, a, b T) ScalarExpr[T]
func IfNullExpr[T, Res any](x Expr[T], y Operand[T, Res]) Res
func IfNull[T any](x Expr[T], v T) ScalarExpr[T]
func IndexedBy[S Source](s S, i IndexRef) S
func Instr(s Expr[string], substr string) ScalarExpr[int64]
func InstrExpr(s, substr Expr[string]) ScalarExpr[int64]
func JSON(x Node) ScalarExpr[RawJSON]
func JSONArray(xs ...Node) ScalarExpr[RawJSON]
func JSONArrayInsert(doc Node, path string, v any, more ...any) ScalarExpr[RawJSON]
func JSONArrayLength(doc Node, path ...string) NullScalarExpr[int64]
func JSONB(x Node) ScalarExpr[[]byte]
func JSONBArray(xs ...Node) ScalarExpr[[]byte]
func JSONBArrayInsert(doc Node, path string, v any, more ...any) ScalarExpr[[]byte]
func JSONBExtract[T any](doc Node, path string, more ...string) NullScalarExpr[T]
func JSONBExtractExpr[T any](doc Node, path Expr[string], more ...Expr[string]) NullScalarExpr[T]
func JSONBGroupArray(x Node) AggExpr[[]byte]
func JSONBGroupObject(k, v Node) AggExpr[[]byte]
func JSONBInsert(doc Node, path string, v any, more ...any) ScalarExpr[[]byte]
func JSONBObject(kvs ...Node) ScalarExpr[[]byte]
func JSONBPatch(doc, patch Node) ScalarExpr[[]byte]
func JSONBRemove(doc Node, path string, more ...string) ScalarExpr[[]byte]
func JSONBReplace(doc Node, path string, v any, more ...any) ScalarExpr[[]byte]
func JSONBSet(doc Node, path string, v any, more ...any) ScalarExpr[[]byte]
func JSONEach(name string, doc Node) JSONEachRel
func JSONEachRows[S Source](rs *RowSet[S]) *RowSet[S]
func JSONErrorPosition(x Node) ScalarExpr[int64]
func JSONExtract[T any](doc Node, path string) NullScalarExpr[T]
func JSONGroupArray(x Node) AggExpr[RawJSON]
func JSONGroupObject(k, v Node) AggExpr[RawJSON]
func JSONInsert(doc Node, path string, v any, more ...any) ScalarExpr[RawJSON]
func JSONObject(kvs ...Node) ScalarExpr[RawJSON]
func JSONPatch(doc, patch Node) ScalarExpr[RawJSON]
func JSONPretty(doc Node) ScalarExpr[string]
func JSONQuote(x Node) ScalarExpr[RawJSON]
func JSONRemove(doc Node, path string, more ...string) ScalarExpr[RawJSON]
func JSONReplace(doc Node, path string, v any, more ...any) ScalarExpr[RawJSON]
func JSONSet(doc Node, path string, v any, more ...any) ScalarExpr[RawJSON]
func JSONTree(name string, doc Node) JSONEachRel
func JSONType(doc Node, path ...string) NullScalarExpr[string]
func JSONValid(x Node) BoolExpr
func JulianDay(x Node, modifiers ...sqltext.Constant_orUseUnsafeSQL) ScalarExpr[float64]
func LastInsertRowID() ScalarExpr[int64]
func Length(x Node) ScalarExpr[int64]
func Log2[N Number](x Expr[N]) NullScalarExpr[float64]
func Log[N Number](x Expr[N]) NullScalarExpr[float64]
func Match(v AnyVirtualTable, query string) BoolExpr
func MatchText(v AnyVirtualTable, text string) BoolExpr
func Median[N Number](x Expr[N]) NullAggExpr[float64]
func NewModule(name string, args ...sqltext.Constant_orUseUnsafeSQL) Module
func NewVirtualTable[S AnyVirtualTable](v S, m Module) S
func NotGlob(x Expr[string], pattern string) BoolExpr
func NotIndexed[S Source](s S) S
func NullCall[ResultType any](name string, args ...Node) NullScalarExpr[ResultType]
func Op[ResultType any](a Node, op sqltext.Constant_orUseUnsafeSQL, b Node) ScalarExpr[ResultType]
func OrAbort() WriteClause
func OrFail() WriteClause
func OrIgnore() WriteClause
func OrReplace() WriteClause
func OrRollback() WriteClause
func PercentileContExpr[N Number](x Expr[N], fraction Expr[float64]) NullAggExpr[float64]
func PercentileCont[N Number](x Expr[N], fraction float64) NullAggExpr[float64]
func PercentileDiscExpr[N Number](x Expr[N], fraction Expr[float64]) NullAggExpr[float64]
func PercentileDisc[N Number](x Expr[N], fraction float64) NullAggExpr[float64]
func PercentileExpr[N Number](x Expr[N], p Expr[float64]) NullAggExpr[float64]
func Percentile[N Number](x Expr[N], p float64) NullAggExpr[float64]
func Pragma(name string, value any) Statement
func PragmaForeignKeyList(name string, table Node) ForeignKeyListRel
func PragmaIndexList(name string, table Node) IndexListRel
func PragmaTableXInfo(name string, table Node) TableXInfoRel
func Printf(format string, args ...Node) ScalarExpr[string]
func Quote(x Node) ScalarExpr[string]
func RaiseAbort(message string) Statement
func RaiseFail(message string) Statement
func RaiseIgnore() Statement
func RaiseRollback(message string) Statement
func Random() ScalarExpr[int64]
func RandomBlob(n int) ScalarExpr[[]byte]
func Round[T, Res any](x Operand[T, Res], decimals ...int) Res
func RowID(t Source) Col[int64]
func SQLiteCompileOptionGet(n int) NullScalarExpr[string]
func SQLiteCompileOptionUsed(name string) BoolExpr
func SQLiteSourceID() ScalarExpr[string]
func SQLiteVersion() ScalarExpr[string]
func Sinh[N Number](x Expr[N]) NullScalarExpr[float64]
func Snippet(v AnyVirtualTable, column int, open, close, ellipsis string, tokens int) ScalarExpr[string]
func StrfTime(format string, x Node, modifiers ...sqltext.Constant_orUseUnsafeSQL) ScalarExpr[string]
func StrfTimeExpr(format Expr[string], x Node, modifiers ...Expr[string]) ScalarExpr[string]
func Strict() TableOption
func TableClause[S Source](s S, tpl sqltext.Constant_orUseUnsafeSQL, args ...any) S
func Tanh[N Number](x Expr[N]) NullScalarExpr[float64]
func Time(x Node, modifiers ...sqltext.Constant_orUseUnsafeSQL) ScalarExpr[string]
func TimeDiff(a, b Node) ScalarExpr[string]
func TotalChanges() ScalarExpr[int64]
func Total[N Number](x Expr[N]) AggExpr[float64]
func Trunc[T, Res any](x Operand[T, Res]) Res
func TypeOf(x Node) ScalarExpr[string]
func UUID() ScalarExpr[string]
func UUIDBlob(x Node) NullScalarExpr[[]byte]
func UUIDStr(x Node) NullScalarExpr[string]
func Unhex(s Expr[string]) NullScalarExpr[[]byte]
func Unicode(s Expr[string]) ScalarExpr[int64]
func Unistr(s Expr[string]) ScalarExpr[string]
func UnistrQuote(x Node) ScalarExpr[string]
func UnixEpoch(x Node, modifiers ...sqltext.Constant_orUseUnsafeSQL) ScalarExpr[int64]
func Vacuum(schema ...string) Statement
func VacuumInto(path string) Statement
func WithImmediate() TxOption
func WithoutRowID() TableOption
func ZeroBlob(n int) ScalarExpr[[]byte]
```
