#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
COMPOSE_FILE="$ROOT/e2e/docker-compose.yml"

if [[ "${1:-}" == "--down" ]]; then
  docker compose -f "$COMPOSE_FILE" down -v
  exit 0
fi

docker compose -f "$COMPOSE_FILE" up -d --wait

cd "$ROOT/e2e"
DEFORM_E2E_REQUIRE_DOCKER=1 go test -race -v -count=1 ./...
