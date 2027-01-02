#!/usr/bin/env bash
# Builds, tests, migrates and runs the Go saved-quotes service locally.
#
# Usage:
#   bash ./scripts/saved-quotes.sh {test|build|migrate|serve}
#
# Environment:
#   DATABASE_URL                    PostgreSQL connection URL
#   SAVED_QUOTES_PORT               HTTP port (default 8087)
#   AUTO_MIGRATE                    apply migrations on startup (default true)
#   SAVED_QUOTES_TEST_DATABASE_URL  PostgreSQL URL for integration tests
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIR="$ROOT/services/saved-quotes"
export PORT="${SAVED_QUOTES_PORT:-${PORT:-8087}}"

if ! command -v go >/dev/null 2>&1; then
  echo "error: Go 1.25 or later is required: https://go.dev/dl/" >&2
  exit 1
fi

cmd="${1:-serve}"
if [[ $# -gt 1 ]]; then
  echo "usage: $0 {test|build|migrate|serve}" >&2
  exit 2
fi
cd "$DIR"
case "$cmd" in
  test)
    unformatted="$(gofmt -l .)"
    if [[ -n "$unformatted" ]]; then
      echo "gofmt needed:" >&2
      echo "$unformatted" >&2
      exit 1
    fi
    go vet ./...
    go test -race -cover ./...
    ;;
  build)
    mkdir -p "$ROOT/bin"
    CGO_ENABLED=0 go build -trimpath -o "$ROOT/bin/saved-quotes" ./cmd/saved-quotes
    echo "built $ROOT/bin/saved-quotes"
    ;;
  migrate|serve)
    if [[ -z "${DATABASE_URL:-}" ]]; then
      echo "error: DATABASE_URL is required" >&2
      exit 1
    fi
    exec go run ./cmd/saved-quotes "$cmd"
    ;;
  *)
    echo "usage: $0 {test|build|migrate|serve}" >&2
    exit 2
    ;;
esac
