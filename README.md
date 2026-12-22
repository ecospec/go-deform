# go-deform

[![CI](https://github.com/ecospec/go-deform/actions/workflows/ci.yml/badge.svg)](https://github.com/ecospec/go-deform/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/ecospec/go-deform.svg)](https://pkg.go.dev/github.com/ecospec/go-deform)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Type-safe SQL builder and row mapper for Go 1.27+. No code generation, no
reflection on the hot path, zero dependencies.

```bash
go get github.com/ecospec/go-deform
```

## Example

```go
var Users = deform.NewTable(struct {
	deform.Meta `table:"users" schema:"auth"`
	ID          deform.Col[int64]     `db:"id,pk,auto"`
	Name        deform.Col[string]    `db:"name"`
	ManagerID   deform.NullCol[int64] `db:"manager_id"`
	Balance     deform.Col[int64]     `db:"balance"`
}{})

db := deform.NewSQLClient(sqlDB, postgres.New())

users, err := db.Select(func(r *deform.Row) UserView {
	return UserView{ID: r.Get(Users.ID), Name: r.Get(Users.Name), Manager: r.GetPtr(Users.ManagerID)}
}).From(Users).Where(Users.Balance.Gt(100)).OrderBy(Users.ID.Desc()).Limit(20).All(ctx)
// SELECT "users"."id", "users"."name", "users"."manager_id" FROM "auth"."users"
// WHERE "users"."balance" > $1 ORDER BY "users"."id" DESC LIMIT 20

err = db.WithinTx(ctx, func(txCtx context.Context) error {
	_, err := db.Update(Users).Set(Users.Balance, 0).Where(Users.ID.Eq(7)).Exec(txCtx)
	return err
})
```

Column and value types are checked at compile time. Builders are immutable,
so a base query can be safely branched and reused.

## Features

- Joins, `LATERAL`, typed `Values` derived tables, subqueries, CTEs and recursive CTEs,
  window functions, aggregate `FILTER`, `CASE`, `UNION`/`INTERSECT`/`EXCEPT`, row locks
- `INSERT` (single, batch, from `SELECT`), `UPDATE`/`DELETE` with joins, auto-chunking
  `UpdateBatch`, `MERGE`, `ON CONFLICT` / `ON DUPLICATE KEY`, `RETURNING`
- Explicit nullable writes (`SetPtr`, `SetNull`, `SetOpt`), single-pass validated mapping
  (`Row.GetMap`, `Row.GetPtrMap`), typed JSON columns and path expressions, `Raw` escape hatches
- `Count` and `Page`, streaming with `Iter`
- Precompiled parameterized query templates (`CompileSelect` / `CompileExec` /
  `CompileReturning`) with optional database-level `.Prepare(ctx)` statements
- Context-propagated transactions (`WithinTx`, `BeginTx`, explicit `Savepoint`, `DetachTx`)
  with rollback-only, read-only, active-tx row-lock, and PG abort-state guards, plus hooks
- PostgreSQL (with `pg` package for `EqAny`, `InUnnest2`/`3`, advisory locks, JSONB/Array/Range/FTS,
  and PG 17/18 SQL), MySQL 8.4, and SQLite dialects

| Module / Package | Purpose |
|---|---|
| `github.com/ecospec/go-deform` | Core SQL builder, row mapper, transaction kernel, and dialects |
| `github.com/ecospec/go-deform/pg` | PostgreSQL-specific functions, operators, locks, and native types |
| `github.com/ecospec/go-deform/driver/pgx` | Native `pgx/v5` executor |
| `github.com/ecospec/go-deform/otel` | OpenTelemetry tracing and metrics hook |

## Performance

go-deform builds queries 3.2–8.0× faster than squirrel, goqu, jet and gorm (and
up to 2.0× faster than bun), reads 1000 rows on par with hand-written
`database/sql`, and with `CompileSelect` executes single-row queries in 597 ns
(faster than prepared `sqlx`, `bun`, and `gorm`). See
[BENCHMARKS.md](BENCHMARKS.md) for methodology and reproduction.

## Development

```bash
go test -race ./...                        # core
(cd otel && go test ./...)                 # sub-modules: otel, driver/pgx, benchmarks
./benchmarks/run.sh                        # benchmarks
```

## License

[MIT](LICENSE)
