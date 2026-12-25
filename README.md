# go-deform (v2)

SQL-faithful, zero-dependency, compile-time type-safe query builder and lightweight runtime for Go 1.27+ targeting **PostgreSQL 17+**, **MySQL 8.4+**, and **SQLite 3.45+**.

## Core Principles

- **Zero third-party dependencies** in the core module (`go-deform`). Optional modules live separately: `driver/pgx`, `otel`, `deformvet`, `deformgen`.
- **SQL-faithful**: one Go call maps to predictable SQL, with dialect-specific helpers isolated in `pg`, `my`, `lite`, and portable functions in `fn`.
- **Single-read projection model**: `Select(func(r *deform.Row) T)` plans columns once and decodes via typed inline slots (`scanStatePool`). Never branch `r.Get*` calls on row data; use `r.Nullable(key, fn)` for outer-join groups.
- **Explicit safety boundaries**: `Update`/`Delete` require `WHERE` or `AllowGlobal()`; empty `UPDATE` sets require `AllowEmptySet()`; `Raw` / `RawStmt` enforce single-statement lexical validation; `Secret` values are redacted across logs, hooks, `InlineSQL`, and `AsDBError`.
- **Strict transaction state machine**: tracks `TxActive`, `TxAborted`, `TxRollbackOnly`, `TxClosed`, and shared `TxShared.Lost()` across `WrapSQLTx` / `pgxdeform.WrapTx`, handles PostgreSQL `40001`/`40P01`/`25P02`, MySQL `1213`/`1206`/`1205`, and SQLite `BEGIN` liveness probing.

## Quick Start

```go
type OrdersTable struct {
	deform.Meta `table:"orders"`
	ID          deform.Col[int64]      `db:"id,pk,auto"`
	UserID      deform.Col[int64]      `db:"user_id"`
	Code        deform.Col[string]     `db:"code,mysql:varchar(64)"`
	Amount      deform.Col[string]     `db:"amount,pg:numeric(12,2),mysql:decimal(12,2)"`
	Note        deform.NullCol[string] `db:"note,mysql:varchar(255)"`
	CodeUq      deform.Unique          `name:"uq_orders_code"`
	UserFK      deform.ForeignKey      `name:"fk_orders_user"`
}

func (t OrdersTable) DefineTable(d *deform.TableDef) {
	d.Unique(t.CodeUq, t.Code)
	d.ForeignKey(t.UserFK, t.UserID).References(Users.ID).OnDelete(deform.Cascade)
}

var Orders = deform.NewTable(OrdersTable{})

type OrderRow struct {
	ID     int64
	Code   string
	Amount string
	Note   *string
}

func ReadOrder(r *deform.Row) OrderRow {
	return OrderRow{
		ID:     r.Get(Orders.ID),
		Code:   r.Get(Orders.Code),
		Amount: r.Get(Orders.Amount),
		Note:   r.Get(Orders.Note),
	}
}
```

### Querying, Writing, Transactions & Error Inspection

```go
db := deform.NewSQLClient(
	sqlDB,
	postgres.New(),
	deform.WithHooks(deformotel.NewHook(deformotel.WithDBQueryText(true))),
)

// Create schema (topological FK order + indexes):
if err := db.CreateAll(Users, Orders).IfNotExists().Exec(ctx); err != nil {
	return err
}

// 1-based pagination + OneOrNil (3 return values: val, found, err):
pageRows, err := db.Select(ReadOrder).From(Orders).OrderBy(Orders.ID.Desc()).Page(1, 20).All(ctx)
one, found, err := db.Select(ReadOrder).From(Orders).Where(Orders.Code.Eq("ORD-1")).OneOrNil(ctx)

// Writes (.Set, .SetExpr, .SetOpt, .SetNull) inside WithinTx or 3-return BeginTx:
err = db.WithinTx(ctx, func(txCtx context.Context) error {
	_, err := db.Insert(Orders).
		Set(Orders.UserID, 42).
		Set(Orders.Code, "ORD-2").
		Set(Orders.Amount, "19.99").
		Exec(txCtx)
	if deform.Violates(err, Orders.CodeUq) {
		// DBError is inspected via deform.AsDBError(err), NOT errors.As!
		if dbErr, ok := deform.AsDBError(err); ok {
			_ = dbErr.Constraint
		}
	}
	return err
})
```

## Key Contract Cheat Sheet

- **Struct Tags**:
  - Relation markers: `deform.Meta` (`table:"..."`, replaceable `schema:"..."`), `deform.View` / `deform.UpdatableView` (`view:"..."`), `deform.External` (`table:"..." schema:"..."`, never rewritten by `WithSchema`), `deform.Derived`.
  - Column `db` tag options: `pk`, `auto`, `type:<sql>`, `pg:<sql>`, `mysql:<sql>`, `sqlite:<sql>`, `mark:<label>`.
  - Handles (`Unique`, `Index`, `Check`, `ForeignKey`, `PrimaryKey`, `Trigger`, `pg.Exclude`, `pg.Policy`) require `` `name:"..."` ``.
- **Aggregates**: Portable aggregates in `fn` are `Count`, `CountAll`, `Sum`, `Min`, `Max`. Dialect-typed `AVG` lives in `pg.Avg`, `my.Avg`, and `lite.Avg`.
- **Errors**: `deform.AsDBError(err)` extracts `(deform.DBError, bool)` (`DBError` intentionally does not implement `error`; do not pass `*DBError` to `errors.As`).
- **Raw SQL**: `deform.Raw[T]("...", args...)`, `deform.RawCond("...", args...)`, `db.Exec(ctx, deform.RawStmt("...", args...))` use `?` for arguments and `??` for a literal `?`.
- **MySQL Snapshot Tx**: `my.WithConsistentSnapshot()` requires `deform.Isolation(deform.RepeatableRead)`.
- **`pgxdeform.Listen`**: Always exit/close the `Listen` iterator (which runs `UNLISTEN`) before closing the underlying `*pgx.Conn`.
- **Code Generation (`deformgen`)**:
  ```sh
  DEFORMGEN_DSN="postgres://user:pass@localhost:5432/app?sslmode=disable" \
    go run ./deformgen -driver postgres -out internal/models/models.go -pkg models
  ```

## Packages

| Package | Role |
|---|---|
| `github.com/ecospec/go-deform` | Core builder, IR runtime, projection/scan engine, transactions, DDL |
| `dialect/postgres`, `dialect/mysql`, `dialect/sqlite` | Dialect tables and options (`mysql.WithLocation`, `WithMinVersion`, etc.) |
| `fn` | Portable SQL functions and aggregates (`fn.Sum`, `fn.Count`, `fn.Coalesce`, ...) |
| `pg`, `my`, `lite` | Dialect-specific functions, types, statements, clauses, and options |
| `deformtest` | `Tx` (savepoint-isolated rollback tests), `CheckModels`, `CheckRowFunc` |
| `driver/pgx` | Native `pgxpool` / `*pgx.Conn` / `pgx.Tx` adapter with `BulkLoader`, `Listen`, `TxFrom` |
| `otel` | OpenTelemetry trace and metric hook (`deformotel.NewHook`) |
| `deformvet` | Standalone stdlib-only `go vet -vettool` static checker (`rowbranch`, `modeltag`, `outerctx`, `definetable`, `discarded`) |
| `deformgen` | One-shot database catalog introspector generating v2 models |

## Verification

```sh
go build ./... && go build -tags batch6 ./... && go vet ./... && go test -race ./...
go test ./internal/compilecost/guard
(cd deformvet && go build -o /tmp/deformvet . && go test -race ./...) && go vet -vettool=/tmp/deformvet ./...
```

See [llms.txt](llms.txt) for the compact AI/developer ruleset and [docs/](docs/) for the full API signature reference.
