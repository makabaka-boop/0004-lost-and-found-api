#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

TMP_GOCACHE="$(mktemp -d)"
cleanup() {
  rm -rf "$TMP_GOCACHE"
}
trap cleanup EXIT

export GOCACHE="$TMP_GOCACHE"

if go test ./internal/service -run TestAddAttachmentMissingItemDoesNotTouchStorage -count=1; then
  echo "verification passed"
else
  echo "verification failed"
  exit 1
fi
