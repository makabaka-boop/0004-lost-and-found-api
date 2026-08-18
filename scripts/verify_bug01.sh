#!/usr/bin/env bash
set -u
set -o pipefail

cache_dir="$(mktemp -d /private/tmp/lf-gocache.XXXXXX)"
trap 'rm -rf "$cache_dir"' EXIT

env GOCACHE="$cache_dir" /Users/zhangxinyu/.goenv/versions/1.22.12/bin/go test -a ./internal/service -run '^TestStatsRangeKeepsBothBounds$' -count=1 || {
  echo "assertion failed"
  exit 1
}
