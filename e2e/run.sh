#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
COMPOSE_FILE="$ROOT/e2e/docker-compose.yml"

KEEP_CONTAINERS="${DEFORM_E2E_KEEP_CONTAINERS:-0}"
for arg in "$@"; do
  case "$arg" in
    --down)
      docker compose -f "$COMPOSE_FILE" down -v
      exit 0
      ;;
    --keep)
      KEEP_CONTAINERS=1
      ;;
    *)
      echo "Unknown option: $arg (supported: --down, --keep)" >&2
      exit 2
      ;;
  esac
done

cleanup() {
  local exit_code=$?
  if [[ "$KEEP_CONTAINERS" != "1" ]]; then
    docker compose -f "$COMPOSE_FILE" down -v >/dev/null 2>&1 || true
  fi
  exit "$exit_code"
}
trap cleanup EXIT INT TERM

export DEFORM_E2E_PG_DSN="${DEFORM_E2E_PG_DSN:-postgres://deform:deform@127.0.0.1:15432/deform_e2e?sslmode=disable}"
export DEFORM_E2E_PG18_DSN="${DEFORM_E2E_PG18_DSN:-postgres://deform:deform@127.0.0.1:15433/deform_e2e?sslmode=disable}"
export DEFORM_E2E_REQUIRE_DOCKER=1

docker compose -f "$COMPOSE_FILE" up -d --wait

verify_pg_service() {
  local service="$1"
  local min_ver="$2"
  local max_ver="$3"

  local ver_num
  for _ in $(seq 1 15); do
    if ver_num="$(docker compose -f "$COMPOSE_FILE" exec -T "$service" psql -U deform -d deform_e2e -tAc "SHOW server_version_num;" 2>/dev/null | tr -d '[:space:]')" && [[ "$ver_num" =~ ^[0-9]+$ ]]; then
      break
    fi
    sleep 1
  done

  if [[ ! "${ver_num:-}" =~ ^[0-9]+$ ]]; then
    echo "ERROR: $service failed readiness query check" >&2
    return 1
  fi
  if (( ver_num < min_ver || ver_num >= max_ver )); then
    echo "ERROR: $service server_version_num=$ver_num outside [$min_ver, $max_ver)" >&2
    return 1
  fi

  local ver_str
  ver_str="$(docker compose -f "$COMPOSE_FILE" exec -T "$service" psql -U deform -d deform_e2e -tAc "SELECT version();")"
  echo "Verified $service (server_version_num=$ver_num): $ver_str"
}

verify_pg_service postgres 170000 180000
verify_pg_service postgres18 180000 190000

(
  cd "$ROOT/e2e"
  DEFORM_E2E_PG_DSN="$DEFORM_E2E_PG_DSN" \
  DEFORM_E2E_PG18_DSN="$DEFORM_E2E_PG18_DSN" \
  DEFORM_E2E_REQUIRE_DOCKER=1 \
    go test -race -v -count=1 ./...
)

(
  cd "$ROOT/driver/pgx"
  DEFORM_E2E_PG_DSN="$DEFORM_E2E_PG_DSN" \
  DEFORM_E2E_PG18_DSN="$DEFORM_E2E_PG18_DSN" \
  DEFORM_E2E_REQUIRE_DOCKER=1 \
    go test -race -v -count=1 ./...
)
