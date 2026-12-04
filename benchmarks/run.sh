#!/usr/bin/env bash
# Reproduces every number in BENCHMARKS.md.
#
#   ./benchmarks/run.sh            # COUNT=10 by default
#   COUNT=20 ./benchmarks/run.sh   # tighter confidence intervals
#
# Requires Go 1.27+. benchstat is installed on first run. No database needed:
# library comparisons run through database/sql against the in-memory fakedb.
set -euo pipefail

COUNT="${COUNT:-10}"
BASE_REF="${BASE_REF:-4243831}" # last commit before the optimization work
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$ROOT/benchmarks/results"
mkdir -p "$OUT"
command -v benchstat >/dev/null || go install golang.org/x/perf/cmd/benchstat@latest
BENCHSTAT="$(command -v benchstat || echo "$(go env GOPATH)/bin/benchstat")"

{
  echo "date:   $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "go:     $(go version)"
  echo "cpu:    $(sysctl -n machdep.cpu.brand_string 2>/dev/null || grep -m1 'model name' /proc/cpuinfo | cut -d: -f2)"
  echo "commit: $(git -C "$ROOT" rev-parse --short HEAD)"
} | tee "$OUT/env.txt"

echo "== 1/2 go-deform vs. competitors (benchmarks module) =="
(cd "$ROOT/benchmarks" && go test -run '^$' -bench . -benchmem -count "$COUNT" -timeout 2h) | tee "$OUT/competitors.txt"
"$BENCHSTAT" -col /lib -row .name,/shape,/rows "$OUT/competitors.txt" | tee "$OUT/competitors.benchstat.txt"

echo "== 2/2 go-deform before ($BASE_REF) vs. after (working tree) =="
# The public API is unchanged, so the current benchmark file compiles against
# the old code too: both sides run exactly the same benchmark source.
BASE_DIR="$(mktemp -d)/deform-base"
git -C "$ROOT" worktree add --detach "$BASE_DIR" "$BASE_REF" >/dev/null
trap 'git -C "$ROOT" worktree remove --force "$BASE_DIR"' EXIT
cp "$ROOT/bench_test.go" "$BASE_DIR/bench_test.go"
(cd "$BASE_DIR" && go test -run '^$' -bench . -benchmem -count "$COUNT") | tee "$OUT/self-before.txt"
(cd "$ROOT" && go test -run '^$' -bench . -benchmem -count "$COUNT") | tee "$OUT/self-after.txt"
"$BENCHSTAT" "$OUT/self-before.txt" "$OUT/self-after.txt" | tee "$OUT/self.benchstat.txt"
