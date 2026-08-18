#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

export GOCACHE="${GOCACHE:-${TMPDIR:-/tmp}/lostfound-go-build-cache}"
mkdir -p "$GOCACHE"

DB_URL="${TEST_DATABASE_URL:-${DATABASE_URL:-}}"
DB_CONTAINER=""

cleanup() {
  if [ -n "$DB_CONTAINER" ]; then
    docker rm -f "$DB_CONTAINER" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

provision_db() {
  if ! command -v docker >/dev/null 2>&1; then
    echo "verification failed: TEST_DATABASE_URL or DATABASE_URL is required when docker is unavailable" >&2
    exit 1
  fi

  DB_CONTAINER="lostfound-verify-bug01-$$"
  if ! docker run -d --rm --name "$DB_CONTAINER" \
    -p 127.0.0.1::5432 \
    -e POSTGRES_USER=lostfound \
    -e POSTGRES_PASSWORD=lostfound \
    -e POSTGRES_DB=lostfound \
    postgres:16-alpine >/dev/null; then
    echo "verification failed: could not start postgres container" >&2
    exit 1
  fi

  for _ in $(seq 1 60); do
    if docker exec "$DB_CONTAINER" pg_isready -U lostfound >/dev/null 2>&1; then
      break
    fi
    sleep 0.5
  done

  if ! docker exec "$DB_CONTAINER" pg_isready -U lostfound >/dev/null 2>&1; then
    echo "verification failed: postgres container did not become ready" >&2
    exit 1
  fi

  HOST_PORT="$(docker port "$DB_CONTAINER" 5432/tcp | sed -E 's/.*:([0-9]+).*/\1/')"
  if [ -z "$HOST_PORT" ]; then
    echo "verification failed: could not determine postgres port" >&2
    exit 1
  fi
  DB_URL="postgres://lostfound:lostfound@127.0.0.1:${HOST_PORT}/lostfound?sslmode=disable"
}

if [ -z "$DB_URL" ]; then
  provision_db
fi

if ! TEST_DATABASE_URL="$DB_URL" go test ./internal/service -run '^TestExportLogsCSVKeepsMultilineReasonOnSinglePhysicalLine$' -count=1; then
  echo "verification failed: CSV export multiline reason assertion failed" >&2
  exit 1
fi
