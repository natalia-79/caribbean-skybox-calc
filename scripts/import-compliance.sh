#!/usr/bin/env bash
# Builds, tests and runs the Go import compliance service locally.
#
# Usage:
#   ./scripts/import-compliance.sh test                  # go vet and go test -race
#   ./scripts/import-compliance.sh build                 # build bin/import-compliance
#   ./scripts/import-compliance.sh serve                 # HTTP API on port 8086
#   ./scripts/import-compliance.sh check cart.json       # screen a JSON cart
#   ./scripts/import-compliance.sh rules                 # list the sample rules
#
# Environment:
#   IMPORT_COMPLIANCE_PORT  port for the HTTP API (default 8086)
#   COMPLIANCE_RULES        optional path to an alternative ruleset JSON file
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIR="$ROOT/services/import-compliance"
PORT="${IMPORT_COMPLIANCE_PORT:-8086}"

if ! command -v go >/dev/null 2>&1; then
  echo "error: Go 1.25 or later is required: https://go.dev/dl/" >&2
  exit 1
fi

cmd="${1:-serve}"
if [[ $# -gt 0 ]]; then shift; fi

case "$cmd" in
  test)
    cd "$DIR"
    gofmt_out="$(gofmt -l .)"
    if [[ -n "$gofmt_out" ]]; then
      echo "gofmt needed:" >&2
      echo "$gofmt_out" >&2
      exit 1
    fi
    go vet ./...
    go test -race -cover ./...
    ;;
  build)
    cd "$DIR"
    mkdir -p "$ROOT/bin"
    CGO_ENABLED=0 go build -trimpath -o "$ROOT/bin/import-compliance" ./cmd/import-compliance
    echo "built $ROOT/bin/import-compliance"
    ;;
  serve)
    cd "$DIR"
    echo "Import compliance API: http://localhost:$PORT"
    PORT="$PORT" exec go run ./cmd/import-compliance serve
    ;;
  check|rules)
    args=()
    for a in "$@"; do
      if [[ "$a" != -* && "$a" != /* && -e "$a" ]]; then
        a="$(cd "$(dirname "$a")" && pwd)/$(basename "$a")"
      fi
      args+=("$a")
    done
    cd "$DIR"
    exec go run ./cmd/import-compliance "$cmd" ${args[@]+"${args[@]}"}
    ;;
  *)
    echo "usage: $0 {test|build|serve|check|rules} [args...]" >&2
    exit 2
    ;;
esac
