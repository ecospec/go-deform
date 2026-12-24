# go-deform (v2)

SQL-faithful, zero-dependency, compile-time type-safe query builder and lightweight runtime for Go 1.27+ targeting **PostgreSQL 17+**, **MySQL 8.4+**, and **SQLite 3.45+**.

## Core Principles

- **Zero third-party dependencies** in the core module (`go-deform`). Optional modules live separately: `driver/pgx`, `otel`, `deformvet`, `deformgen`.
- **SQL-faithful**: one Go call maps to predictable SQL, with dialect-specific helpers explicitly isolated in `pg`, `my`, `lite`, and portable functions in `fn`.
- **Single-read projection model**: `Select(func(r *deform.Row) T)` plans columns once and decodes via typed inline slots (`scanStatePool`). `CompiledQuery` caches an immutable `selectPlan` and stays safe for concurrent reuse.
- **Explicit safety boundaries**: write statements require `WHERE` or `AllowGlobal()`; empty `UPDATE` sets require `AllowEmptySet()`; `Raw` / `RawStmt` enforce lexical checks and disallow `XA` / raw transaction control; `Secret` values are redacted in logs, hooks, `InlineSQL`, and driver errors.
- **Strict transaction state machine**: tracks `TxActive`, `TxAborted`, `TxRollbackOnly`, `TxClosed`, and shared `TxShared.Lost()` across `WrapSQLTx`, handles PostgreSQL `40001`/`40P01`/`25P02`, MySQL `1213`/`1206` and cached `1205` `innodb_rollback_on_timeout` probing, and SQLite `BEGIN` liveness probing with compensating `ROLLBACK`.
- **Zero legacy v1 compatibility**: v2 is a clean break. Legacy helpers (`UpdateBatch`, `BatchSize`, `WhereIf`, `IfPtr`, `EqCol`, `InSub`, `SubQuery`, `ColQuery`, `ReturningQuery`, root-level `Sum`/`Count`/`Avg`/`Cast*`) do not exist.

## Quick Start

```go
type usersTable struct {
	deform.Meta `table:"users"`
	ID          deform.Col[int64]      `db:"id,pk,auto"`
	Email       deform.Col[string]     `db:"email,mysql:varchar(255)"`
	Balance     deform.Col[int64]      `db:"balance"`
	Note        deform.NullCol[string] `db:"note,mysql:varchar(255)"`
}

var Users = deform.NewTable(usersTable{})

type UserRow struct {
	ID      int64
	Email   string
	Balance int64
}

db := deform.NewSQLClient(sqlDB, postgres.New())
rows, err := db.Select(func(r *deform.Row) UserRow {
	return UserRow{
		ID:      r.Get(Users.ID),
		Email:   r.Get(Users.Email),
		Balance: r.Get(Users.Balance),
	}
}).From(Users).Where(Users.Balance.Gte(100)).OrderBy(Users.ID.Asc()).Limit(20).All(ctx)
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
| `otel` | OpenTelemetry trace and metric hook (respects `HookResult.Expected`) |
| `deformvet` | Standalone stdlib-only `go vet -vettool` static checker |
| `deformgen` | One-shot database catalog introspector generating v2 models |

## Verification

```sh
go build ./... && go vet ./... && go test -race ./...
go test ./internal/compilecost/guard
go build -tags batch6 ./...
```

See [docs/](docs/) for the full API signature reference.
