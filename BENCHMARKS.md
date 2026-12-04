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
| SelectSimple | **661** | 1119 (1.7×) | 2767 (4.2×) | 3046 (4.6×) | 3484 (5.3×) | 4887 (7.4×) |
| SelectComplex | **1223** | 1747 (1.4×) | 5855 (4.8×) | 6389 (5.2×) | 10017 (8.2×) | 10421 (8.5×) |
| Insert | **415** | 635 (1.5×) | 2778 (6.7×) | 1501 (3.6×) | 1466 (3.5×) | 2703 (6.5×) |
| Update | **410** | 689 (1.7×) | 2466 (6.0×) | 1907 (4.7×) | 1547 (3.8×) | 3193 (7.8×) |

allocs/op:

| Shape | **go-deform** | bun | gorm | goqu | jet | squirrel |
|---|---:|---:|---:|---:|---:|---:|
| SelectSimple | **10** | 22 | 62 | 97 | 69 | 89 |
| SelectComplex | **18** | 25 | 114 | 260 | 173 | 170 |
| Insert | **10** | 11 | 39 | 58 | 40 | 54 |
| Update | **11** | 16 | 43 | 72 | 46 | 67 |

go-deform is the fastest builder across all four shapes: 1.4–1.7× faster than
bun with fewer allocations (even though bun interpolates arguments into SQL text
rather than emitting placeholders and a separate argument slice), and 3.5–8.5×
faster than squirrel, goqu, jet and gorm with 3–14× fewer allocations.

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
| 1 | 487 ns | 895 ns | **1.02 µs** | 2.11 µs | 3.54 µs | 4.02 µs | 8.73 µs |
| 1 (allocs) | 8 | 15 | **14** | 20 | 80 | 61 | 103 |
| 1000 | 109 µs | 208 µs | **114 µs** | 191 µs | 477 µs | 393 µs | 787 µs |
| 1000 (allocs) | 1761 | 3766 | **1767** | 2773 | 7827 | 6805 | 10860 |

For 1000 rows go-deform is within 4% of hand-written `database/sql` (113.6 µs
vs. 109.3 µs) with only 6 extra allocations across the entire result set
(1767 vs. 1761), because rows are scanned into pooled, typed slots without
reflection. For a single row go-deform is 2.1–8.6× faster than every other
query-building library and allocates one fewer object than sqlx with a
prewritten string (the timing difference vs. sqlx is not statistically
significant, p = 0.47).

## go-deform before and after optimization

`run.sh` compares commit `7e08433` with the working tree. The public API is
unchanged, so the same [`bench_test.go`](bench_test.go) compiles against both;
the two test binaries run interleaved to cancel out thermal drift.

| Benchmark | Before | After | Change | allocs |
|---|---:|---:|---:|---:|
| SelectBuild_Simple (compile a built query) | 600 ns | 258 ns | **−57%** | 6 → 2 |
| SelectBuild_ComplexCTELateral | 1.90 µs | 1.07 µs | **−44%** | 15 → 3 |
| SelectConstructAndBuild_Simple (build + compile) | 1.13 µs | 512 ns | **−55%** | 32 → 10 |
| InsertConstructAndBuild | 874 ns | 308 ns | **−65%** | 28 → 10 |
| UpdateConstructAndBuild | 841 ns | 358 ns | **−57%** | 26 → 11 |
| SelectScan_1000Rows | 26.5 µs | 15.1 µs | **−43%** | 24 → 13 |
| SelectIter_1000Rows | 19.2 µs | 8.44 µs | **−56%** | 13 → 2 |

All seven improvements are statistically significant (p < 0.001, n = 10);
`SelectIter_1000Rows` also drops memory from 912 B to 96 B (−89%).
