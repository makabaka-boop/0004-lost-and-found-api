#!/usr/bin/env bash
set -euo pipefail

cache_dir="$(mktemp -d /private/tmp/lostfound-gocache.XXXXXX)"
trap 'rm -rf "$cache_dir"' EXIT

unset GOROOT
GOCACHE="$cache_dir" go test ./internal/httpapi -count=1 -run TestAuthMiddlewareRejectsInvalidBearerWithIdentityHeaders
