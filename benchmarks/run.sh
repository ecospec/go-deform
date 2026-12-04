#!/usr/bin/env bash
# Reproduces every number in BENCHMARKS.md.
#
#   ./benchmarks/run.sh            # COUNT=10 by default
#   COUNT=20 ./benchmarks/run.sh   # tighter confidence intervals
#   SKIP_COMPETITORS=1 ./benchmarks/run.sh  # only go-deform before vs. after
#
# Requires Go 1.27+. benchstat is installed on first run. No database needed:
# library comparisons run through database/sql against the in-memory fakedb.
set -euo pipefail

COUNT="${COUNT:-10}"
BASE_REF="${BASE_REF:-7e08433}" # last commit before the optimization work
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
} | tee "$OUT/env${SKIP_COMPETITORS:+-self}.txt"

if [[ -z "${SKIP_COMPETITORS:-}" ]]; then
  echo "== 1/2 go-deform vs. competitors (benchmarks module) =="
  (cd "$ROOT/benchmarks" && go test -run '^$' -bench . -benchmem -count "$COUNT" -timeout 2h) | tee "$OUT/competitors.txt"
  (cd "$OUT" && "$BENCHSTAT" -col /lib -row .name,/shape,/rows competitors.txt) | tee "$OUT/competitors.benchstat.txt"
fi

echo "== 2/2 go-deform before ($BASE_REF) vs. after (working tree) =="
# The public API is unchanged, so the current benchmark file compiles against
# the old code too: both sides run exactly the same benchmark source.
BASE_DIR="$(mktemp -d)/deform-base"
git -C "$ROOT" worktree add --detach "$BASE_DIR" "$BASE_REF" >/dev/null
trap 'git -C "$ROOT" worktree remove --force "$BASE_DIR"' EXIT
# The baseline predates the move to github.com/ecospec/go-deform; align its module path.
grep -rl 'github.com/go-deform/deform' "$BASE_DIR" --include='*.go' --include='go.mod' | xargs perl -pi -e 's#github\.com/go-deform/deform#github.com/ecospec/go-deform#g'
cp "$ROOT/bench_test.go" "$BASE_DIR/bench_test.go"
(cd "$BASE_DIR" && go test -c -o "$OUT/.before.test" .)
(cd "$ROOT" && go test -c -o "$OUT/.after.test" .)
# Interleave before/after runs so thermal or background drift hits both sides equally.
: > "$OUT/self-before.txt"; : > "$OUT/self-after.txt"
for _ in $(seq "$COUNT"); do
  "$OUT/.before.test" -test.run '^$' -test.bench . -test.benchmem >> "$OUT/self-before.txt"
  "$OUT/.after.test" -test.run '^$' -test.bench . -test.benchmem >> "$OUT/self-after.txt"
done
rm -f "$OUT/.before.test" "$OUT/.after.test"
(cd "$OUT" && "$BENCHSTAT" before=self-before.txt after=self-after.txt) | tee "$OUT/self.benchstat.txt"
