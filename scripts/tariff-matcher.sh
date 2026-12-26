#!/usr/bin/env bash
# Builds, tests and runs the Rust tariff matcher locally.
#
# Usage:
#   ./scripts/tariff-matcher.sh test                 # cargo test
#   ./scripts/tariff-matcher.sh serve                # HTTP API on port 8082
#   ./scripts/tariff-matcher.sh classify dumbbells   # classify a description
#   ./scripts/tariff-matcher.sh manifest items.csv   # estimate a CSV/JSON manifest
#   ./scripts/tariff-matcher.sh categories
#
# Environment:
#   TARIFF_MATCHER_PORT  port for the HTTP API (default 8082)
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIR="$ROOT/services/tariff-matcher"
PORT="${TARIFF_MATCHER_PORT:-8082}"

if ! command -v cargo >/dev/null 2>&1; then
  echo "error: cargo (Rust) is required: https://rustup.rs" >&2
  exit 1
fi

cmd="${1:-serve}"
if [[ $# -gt 0 ]]; then shift; fi

case "$cmd" in
  test)
    cd "$DIR"
    cargo test --locked
    ;;
  serve)
    cd "$DIR"
    cargo build --release --locked
    echo "Tariff matcher API: http://localhost:$PORT"
    PORT="$PORT" exec ./target/release/tariff-matcher serve
    ;;
  classify|manifest|categories)
    # Resolve a relative manifest path against the caller's directory before
    # changing into the crate directory.
    if [[ "$cmd" == "manifest" ]]; then
      args=()
      for a in "$@"; do
        if [[ "$a" != -* && "$a" != /* && -e "$a" ]]; then
          a="$(cd "$(dirname "$a")" && pwd)/$(basename "$a")"
        fi
        args+=("$a")
      done
      set -- ${args[@]+"${args[@]}"}
    fi
    cd "$DIR"
    cargo build --release --locked --quiet
    exec ./target/release/tariff-matcher "$cmd" "$@"
    ;;
  *)
    echo "usage: $0 {test|serve|classify|manifest|categories} [args...]" >&2
    exit 2
    ;;
esac
