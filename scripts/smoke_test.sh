#!/usr/bin/env bash
set -euo pipefail

# Smoke test for the lost-and-found API.
#
# It exercises the full core flow against a real PostgreSQL database:
#   health check -> create item -> search -> submit claim -> approve ->
#   read status logs -> assert an illegal transition is blocked with 409.
#
# Database sourcing order:
#   1. $TEST_DATABASE_URL (if set)
#   2. $DATABASE_URL (if set)
#   3. a disposable PostgreSQL container started with `docker`
#
# A trap performs all cleanup (kills the server, removes temp files and, when
# applicable, removes the throwaway database container).

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

DB_URL="${TEST_DATABASE_URL:-${DATABASE_URL:-}}"

# Container/state tracked for cleanup.
DB_CONTAINER=""
TMPDIR_DATA=""

cleanup() {
  if [ -n "$PID" ] && kill -0 "$PID" 2>/dev/null; then
    kill "$PID" 2>/dev/null || true
    wait "$PID" 2>/dev/null || true
  fi
  if [ -n "$DB_CONTAINER" ] && [ "${SMOKE_KEEP_DB:-0}" != "1" ]; then
    docker rm -f "$DB_CONTAINER" >/dev/null 2>&1 || true
  fi
  [ -z "$TMPDIR_DATA" ] || rm -rf "$TMPDIR_DATA" 2>/dev/null || true
}

# Provision a disposable PostgreSQL when no external URL is supplied.
provision_db() {
  if ! command -v docker >/dev/null 2>&1; then
    echo "ERROR: neither TEST_DATABASE_URL nor DATABASE_URL is set, and docker is unavailable" >&2
    exit 1
  fi

  DB_CONTAINER="lostfound-smoke-$$"
  TMPDIR_DATA="$(mktemp -d)"

  # Publish Postgres on a random localhost port so the host-running API binary
  # can reach it, while avoiding collisions with other services.
  docker run -d --rm --name "$DB_CONTAINER" \
    -p 127.0.0.1::5432 \
    -e POSTGRES_USER=lostfound \
    -e POSTGRES_PASSWORD=lostfound \
    -e POSTGRES_DB=lostfound \
    postgres:16-alpine >/dev/null

  echo "==> waiting for postgres container..."
  for i in $(seq 1 60); do
    if docker exec "$DB_CONTAINER" pg_isready -U lostfound >/dev/null 2>&1; then
      break
    fi
    sleep 0.5
  done
  docker exec "$DB_CONTAINER" pg_isready -U lostfound >/dev/null 2>&1 || {
    echo "FAIL: postgres container did not become ready" >&2
    exit 1
  }

  HOST_PORT="$(docker port "$DB_CONTAINER" 5432/tcp | sed -E 's/.*:([0-9]+).*/\1/')"
  [ -n "$HOST_PORT" ] || {
    echo "FAIL: could not determine published postgres port" >&2
    exit 1
  }
  DB_URL="postgres://lostfound:lostfound@127.0.0.1:${HOST_PORT}/lostfound?sslmode=disable"
  echo "==> postgres ready"
}

if [ -z "$DB_URL" ]; then
  provision_db
fi

trap cleanup EXIT

PORT="${SMOKE_PORT:-18080}"
BIN_DIR="$(mktemp -d)"
BIN="$BIN_DIR/server"
PID=""

echo "==> building server..."
go build -o "$BIN" ./cmd/server

echo "==> starting server on :${PORT}..."
ADDR=":${PORT}" DATABASE_URL="$DB_URL" "$BIN" &
PID=$!

echo "==> waiting for health check..."
HEALTH_OK=""
for i in $(seq 1 60); do
  if curl -fsS "http://127.0.0.1:${PORT}/healthz" >/tmp/lf_health.json 2>/dev/null; then
    HEALTH_OK=1
    break
  fi
  sleep 0.5
done
[ -n "$HEALTH_OK" ] || {
  echo "FAIL: health check never became reachable" >&2
  exit 1
}

# Assert db is up.
grep -q '"db":"up"' /tmp/lf_health.json || {
  echo "FAIL: health check did not report db up" >&2
  cat /tmp/lf_health.json >&2 || true
  exit 1
}
echo "==> health check OK: $(cat /tmp/lf_health.json)"
rm -f /tmp/lf_health.json

HDR_ADMIN=(-H "X-User-Id: 1001" -H "X-User-Role: ADMIN")
HDR_USER=(-H "X-User-Id: 2001" -H "X-User-Role: USER")
BASE="http://127.0.0.1:${PORT}"

echo "==> creating item..."
ITEM_JSON=$(curl -fsS "${HDR_ADMIN[@]}" -H "Content-Type: application/json" \
  -d '{"type":"FOUND","title":"黑色钱包","description":"内有身份证与银行卡","category":"箱包","location":"3号楼大厅","event_time":"2024-01-01T10:00:00Z","contact":"13800001111"}' \
  "${BASE}/api/v1/items")
echo "$ITEM_JSON"
ITEM_ID=$(echo "$ITEM_JSON" | grep -o '"id":[0-9]*' | head -1 | grep -o '[0-9]*')
[ -n "$ITEM_ID" ] || {
  echo "FAIL: could not parse item id from create response" >&2
  exit 1
}

echo "==> searching items..."
curl -fsS "${HDR_USER[@]}" "${BASE}/api/v1/items?keyword=%E9%92%B1%E5%8C%85" >/dev/null

echo "==> submitting claim..."
CLAIM_JSON=$(curl -fsS "${HDR_USER[@]}" -H "Content-Type: application/json" \
  -d '{"contact":"13800001111","description":"我是失主"}' \
  "${BASE}/api/v1/items/${ITEM_ID}/claims")
echo "$CLAIM_JSON"
CLAIM_ID=$(echo "$CLAIM_JSON" | grep -o '"id":[0-9]*' | head -1 | grep -o '[0-9]*')
[ -n "$CLAIM_ID" ] || {
  echo "FAIL: could not parse claim id from submit response" >&2
  exit 1
}

echo "==> reviewing claim (approve)..."
curl -fsS "${HDR_ADMIN[@]}" -H "Content-Type: application/json" \
  -d '{"action":"APPROVE","comment":"确认"}' \
  "${BASE}/api/v1/claims/${CLAIM_ID}/review" >/dev/null

echo "==> reading status logs..."
curl -fsS "${HDR_ADMIN[@]}" "${BASE}/api/v1/items/${ITEM_ID}/logs" >/tmp/lf_logs.json
grep -q '"result":"SUCCESS"' /tmp/lf_logs.json || {
  echo "FAIL: expected SUCCESS log entries" >&2
  exit 1
}
echo "==> status logs OK"
rm -f /tmp/lf_logs.json

# Illegal transition must be rejected with 409.
echo "==> attempting illegal transition..."
STATUS=$(curl -s -o /dev/null -w '%{http_code}' -X PATCH "${HDR_ADMIN[@]}" -H "Content-Type: application/json" \
  -d '{"target_status":"CLAIMED","reason":"bypass"}' \
  "${BASE}/api/v1/items/${ITEM_ID}/status")
if [ "$STATUS" != "409" ]; then
  echo "FAIL: expected 409 for illegal transition, got $STATUS" >&2
  exit 1
fi
echo "==> illegal transition blocked with 409"

echo "==> JWT register + login..."
REG_JSON=$(curl -fsS -H "Content-Type: application/json" \
  -d '{"email":"jwt-admin@example.com","password":"secret123","role":"ADMIN"}' \
  "${BASE}/api/v1/auth/register")
echo "$REG_JSON"
TOKEN=$(echo "$REG_JSON" | grep -o '"token":"[^"]*"' | sed -E 's/.*"token":"([^"]*)".*/\1/')
[ -n "$TOKEN" ] || {
  echo "FAIL: could not parse JWT token from register response" >&2
  exit 1
}

echo "==> using JWT to query stats..."
curl -fsS -H "Authorization: Bearer ${TOKEN}" "${BASE}/api/v1/stats/items" >/tmp/lf_stats.json
grep -q '"total"' /tmp/lf_stats.json || {
  echo "FAIL: stats did not return a total" >&2
  exit 1
}
echo "==> stats OK"
rm -f /tmp/lf_stats.json

echo "==> exporting logs as CSV..."
curl -fsS -H "Authorization: Bearer ${TOKEN}" "${BASE}/api/v1/logs/export" >/tmp/lf_logs.csv
grep -q 'from_status' /tmp/lf_logs.csv || {
  echo "FAIL: CSV export missing header" >&2
  exit 1
}
echo "==> CSV export OK"
rm -f /tmp/lf_logs.csv

echo "SMOKE TEST PASSED"
