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
| SelectSimple | **799** | 1017 (1.3×) | 2420 (3.0×) | 2539 (3.2×) | 2777 (3.5×) | 4500 (5.6×) |
| SelectComplex | 1598 | **1330 (0.83×)** | 5014 (3.1×) | 5948 (3.7×) | 6843 (4.3×) | 9283 (5.8×) |
| Insert | 718 | **573 (0.80×)** | 2201 (3.1×) | 1465 (2.0×) | 1370 (1.9×) | 2612 (3.6×) |
| Update | **611** | 641 (1.05×) | 2345 (3.8×) | 1893 (3.1×) | 1531 (2.5×) | 3114 (5.1×) |

allocs/op:

| Shape | **go-deform** | bun | gorm | goqu | jet | squirrel |
|---|---:|---:|---:|---:|---:|---:|
| SelectSimple | **14** | 22 | 62 | 97 | 69 | 89 |
| SelectComplex | **25** | **25** | 114 | 260 | 173 | 170 |
| Insert | 17 | **11** | 39 | 58 | 40 | 54 |
| Update | **15** | 16 | 43 | 72 | 46 | 67 |

go-deform is 2–6× faster than squirrel, goqu, jet and gorm with 2–10× fewer
allocations. bun is in the same class: go-deform is faster for SelectSimple and
Update, bun for SelectComplex and Insert. Note that bun interpolates arguments
into the SQL text instead of emitting placeholders and an argument slice, so
its output is not strictly equivalent.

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
| 1 | 485 ns | 854 ns | **1.41 µs** | 2.14 µs | 2.86 µs | 3.62 µs | 5.49 µs |
| 1000 | 108 µs | 206 µs | **128 µs** | 199 µs | 463 µs | 393 µs | 808 µs |
| 1000 (allocs) | 1761 | 3766 | **1777** | 2773 | 7827 | 6805 | 10860 |

For 1000 rows go-deform is within 19% of hand-written `database/sql` with
nearly identical allocations, because rows are scanned into reused, typed slots
without reflection. For a single row the cost is dominated by building the
query (~0.8 µs); go-deform is the fastest of the libraries that build queries,
but slower than sqlx with a prewritten string.

## go-deform before and after optimization

`run.sh` compares commit `7e08433` with the working tree. The public API is
unchanged, so the same [`bench_test.go`](bench_test.go) compiles against both;
the two test binaries run interleaved to cancel out thermal drift.

| Benchmark | Before | After | Change | allocs |
|---|---:|---:|---:|---:|
| SelectBuild_Simple (compile a built query) | 656 ns | 354 ns | **−46%** | 6 → 2 |
| SelectBuild_ComplexCTELateral | 2.02 µs | 1.32 µs | **−34%** | 15 → 3 |
| SelectConstructAndBuild_Simple (build + compile) | 1.27 µs | 0.80 µs | **−37%** | 32 → 14 |
| InsertConstructAndBuild | 949 ns | 688 ns | **−28%** | 28 → 17 |
| UpdateConstructAndBuild | 880 ns | 606 ns | **−31%** | 26 → 15 |
| SelectScan_1000Rows | 28.9 µs | 30.0 µs | not significant | 24 → 21 |
| SelectIter_1000Rows | 20.5 µs | 21.6 µs | +5% (~1 ns/row) | 13 → 10 |

The row-scanning path was already close to the floor and was not the target of
this work; the `SelectIter` difference was significant in one interleaved run
and not in another (p = 0.44).
