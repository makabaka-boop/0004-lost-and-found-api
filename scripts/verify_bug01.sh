#!/usr/bin/env bash
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

unset GOROOT
export GOCACHE="${TMPDIR:-/tmp}/lostfound-go-cache"
mkdir -p "$GOCACHE"

if ! go test ./internal/repository -run '^TestListByUserUnreadTotalMatchesUnreadRows$' -count=1; then
  echo "verification failed"
  exit 1
fi
