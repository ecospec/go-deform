# Benchmarks

All numbers below are reproducible with one command and need no database:

```bash
./benchmarks/run.sh                     # library comparison + before/after, COUNT=10
COUNT=20 ./benchmarks/run.sh            # tighter confidence intervals
SKIP_COMPETITORS=1 ./benchmarks/run.sh  # go-deform before/after only
```

Every library talks to the same in-memory `database/sql` driver,
[`benchmarks/fakedb`](benchmarks/fakedb/fakedb.go), which answers any query
with a deterministic result set. Differences therefore come from the library
alone: building SQL, handling arguments, and mapping rows. Against a real
database, network and server time are added equally to every library.

The comparison lives in its own module ([`benchmarks/`](benchmarks)), so the
core library keeps zero third-party dependencies. Raw output and benchstat
reports are in [`benchmarks/results/`](benchmarks/results).

| | |
|---|---|
| CPU | Apple M1 Max |
| Go | go1.27.4 darwin/arm64 |
| Samples | `-count 10`; medians, only differences benchstat reports as significant (p < 0.05) are cited |
| Libraries | squirrel v1.5.4, goqu v9.27.0, go-jet v2.16.1, gorm v1.31.1, bun v1.3.0, sqlx v1.4.0 (see [`benchmarks/go.mod`](benchmarks/go.mod)) |

## Query building

Each iteration builds a fresh query with new parameter values and renders it to
SQL (plus bound arguments where the library separates them), which is what a
request handler pays per query. Reusable objects (dialects, `*gorm.DB`,
`*bun.DB`) are created once. `go test -run TestBuildOutputs -v ./benchmarks`
prints every library's SQL so the shapes can be checked for equivalence.

ns/op, lower is better; the ratio to go-deform is in parentheses.

| Shape | **go-deform** | bun | gorm (DryRun) | goqu | jet | squirrel |
|---|---:|---:|---:|---:|---:|---:|
| SelectSimple | **729** | 1491 (2.0×) | 3098 (4.2×) | 3324 (4.6×) | 3976 (5.5×) | 5166 (7.1×) |
| SelectComplex | **1477** | 1536 (1.04×) | 5404 (3.7×) | 8103 (5.5×) | 8836 (6.0×) | 11323 (7.7×) |
| Insert | **439** | 606 (1.4×) | 2258 (5.1×) | 1517 (3.5×) | 1403 (3.2×) | 2531 (5.8×) |
| Update | **400** | 811 (2.0×) | 2701 (6.8×) | 1917 (4.8×) | 1566 (3.9×) | 3188 (8.0×) |

allocs/op:

| Shape | **go-deform** | bun | gorm | goqu | jet | squirrel |
|---|---:|---:|---:|---:|---:|---:|
| SelectSimple | **10** | 22 | 62 | 97 | 69 | 89 |
| SelectComplex | **18** | 25 | 114 | 260 | 173 | 170 |
| Insert | **10** | 11 | 39 | 58 | 40 | 54 |
| Update | **11** | 16 | 43 | 72 | 46 | 67 |

go-deform is 3.2–8.0× faster than squirrel, goqu, jet and gorm with 3–14× fewer
allocations. Against bun, go-deform is 1.4–2.0× faster on SelectSimple, Insert
and Update (SelectComplex timing vs. bun is not statistically significant,
p = 0.35, while go-deform allocates 28% fewer objects: 18 vs. 25). Note that
bun interpolates arguments into SQL text instead of emitting placeholders and a
separate argument slice.

When the query shape is fixed, `CompileSelect` / `CompileExec` compile the SQL
once and only bind fresh parameters per call (`Bind`, `BenchmarkPreparedBind`):

| Shape | Dynamic build | **Precompiled `Bind`** | Speedup | allocs |
|---|---:|---:|---:|---:|
| SelectSimple | 729 ns (953 B) | **31.4 ns** (40 B) | **23×** | 10 → 2 |
| SelectComplex | 1477 ns (1650 B) | **60.9 ns** (136 B) | **24×** | 18 → 2 |
| Insert | 439 ns (680 B) | **33.8 ns** (56 B) | **13×** | 10 → 2 |
| Update | 400 ns (688 B) | **43.4 ns** (64 B) | **9.2×** | 11 → 3 |

## End-to-end query

Build the query, execute it through `database/sql`, and map every row into a
struct slice:

```sql
SELECT id, name, balance FROM auth.users WHERE balance > ?
```

`database/sql` is hand-written `rows.Scan` code and serves as the floor. It and
sqlx use a prewritten SQL string; every other library builds the query on each
iteration.

| Rows | database/sql | sqlx | **go-deform** | bun | goqu | gorm | jet |
|---|---:|---:|---:|---:|---:|---:|---:|
| 1 | 495 ns | 849 ns | **1.01 µs** | 2.24 µs | 2.88 µs | 3.76 µs | 5.72 µs |
| 1 (allocs) | 8 | 15 | **14** | 20 | 80 | 61 | 103 |
| 1000 | 115 µs | 220 µs | **115 µs** | 197 µs | 479 µs | 400 µs | 765 µs |
| 1000 (allocs) | 1761 | 3766 | **1767** | 2773 | 7827 | 6805 | 10860 |

For 1000 rows go-deform is statistically indistinguishable from hand-written
`database/sql` (114.5 µs vs. 114.6 µs, p = 0.85) with only 6 extra allocations
across the entire result set (1767 vs. 1761), because rows are scanned into
pooled, typed slots without reflection. For a single row go-deform is 2.2–5.7×
faster than every other query-building library and allocates one fewer object
than sqlx with a prewritten string.

## Precompiled and prepared query

Execute the same query when its structure is fixed ahead of time
(`BenchmarkPreparedQuery`). Each library uses its idiomatic prepared mechanism:
`database/sql`, `sqlx` (`PreparexContext`), and `bun` (`PrepareContext` +
`ScanRows`) prepare a prewritten SQL string; `gorm` enables
`PrepareStmt: true`; `go-deform` builds the SQL type-safely once via
`CompileSelect` (L1 template, no `*sql.Stmt`) and optionally attaches a
`*sql.Stmt` via `.Prepare(ctx)` (L1+L2, `deform-stmt`).

| Rows | **go-deform (compiled)** | database/sql (stmt) | **go-deform (stmt)** | sqlx (stmt) | bun (stmt) | gorm (`PrepareStmt`) |
|---|---:|---:|---:|---:|---:|---:|
| 1 | **597 ns** | 730 ns | **905 ns** | 1.10 µs | 1.11 µs | 4.67 µs |
| 1 (allocs) | **9** | 10 | **11** | 18 | 16 | 63 |
| 1000 | **125 µs** | 118 µs | **121 µs** | 219 µs | 197 µs | 389 µs |
| 1000 (allocs) | **1762** | 1763 | **1764** | 3769 | 2768 | 6807 |

For a single row, `go-deform`'s precompiled template (`CompileSelect`) runs in
**597 ns / 9 allocs**—faster and with fewer allocations than `database/sql`
`PrepareContext` (`730 ns / 10 allocs`), 1.8× faster than prepared `sqlx` and
`bun`, and 7.8× faster than `gorm` `PrepareStmt` (which caches `*sql.Stmt` by
SQL string but still rebuilds SQL and reflects on each call). Adding
`.Prepare(ctx)` (`deform-stmt`) adds only 1 allocation (+16 B) over raw
`database/sql` `PrepareContext` (11 vs. 10 allocs). For 1000 rows, both
`go-deform` modes are statistically indistinguishable from `database/sql`
`PrepareContext` (p = 0.089) with virtually identical allocations (1762–1764 vs.
1763) and 1.6–3.2× faster than prepared `bun`, `sqlx` and `gorm`.

## go-deform before and after optimization

`run.sh` compares commit `7e08433` with the working tree. The public API is
unchanged, so the same [`bench_test.go`](bench_test.go) compiles against both;
the two test binaries run interleaved to cancel out thermal drift.

| Benchmark | Before | After | Change | allocs |
|---|---:|---:|---:|---:|
| SelectBuild_Simple (compile a built query) | 624 ns | 273 ns | **−56%** | 6 → 2 |
| SelectBuild_ComplexCTELateral | 1.98 µs | 1.12 µs | **−44%** | 15 → 3 |
| SelectConstructAndBuild_Simple (build + compile) | 1.19 µs | 543 ns | **−54%** | 32 → 10 |
| InsertConstructAndBuild | 914 ns | 329 ns | **−64%** | 28 → 10 |
| UpdateConstructAndBuild | 877 ns | 372 ns | **−58%** | 26 → 11 |
| SelectScan_1000Rows | 28.7 µs | 16.8 µs | **−42%** | 24 → 13 |
| SelectIter_1000Rows | 19.7 µs | 8.76 µs | **−56%** | 13 → 2 |

All seven improvements are statistically significant (p < 0.001, n = 10);
`SelectIter_1000Rows` also drops memory from 912 B to 96 B (−89%).
