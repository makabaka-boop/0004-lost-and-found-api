#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
unset GOROOT

TMP_WORK="$(mktemp -d)"

cleanup() {
  rm -rf "$TMP_WORK" 2>/dev/null || true
}
trap cleanup EXIT

if ! GOCACHE="$TMP_WORK/go-build" go test ./internal/httpapi -run TestItemStatsPassesTimeToAndBuildsEventTimeBounds -count=1; then
  echo "verification failed: item stats event_time range assertions failed" >&2
  exit 1
fi
