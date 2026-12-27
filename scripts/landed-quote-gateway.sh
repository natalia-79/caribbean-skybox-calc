#!/usr/bin/env bash
# Builds, tests and runs the Kotlin landed-quote gateway locally.
#
# Usage:
#   ./scripts/landed-quote-gateway.sh test    # JUnit tests
#   ./scripts/landed-quote-gateway.sh build   # install the application under services/landed-quote-gateway/build/install
#   ./scripts/landed-quote-gateway.sh serve   # HTTP API on port 8085
#
# Environment:
#   LANDED_QUOTE_GATEWAY_PORT  port for the HTTP API (default 8085)
#   RATE_ENGINE_URL            default http://localhost:8081
#   TARIFF_MATCHER_URL         default http://localhost:8082
#   FX_AUDIT_URL               default http://localhost:8083
#   FREIGHT_QUOTES_URL         default http://localhost:8084
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIR="$ROOT/services/landed-quote-gateway"
PORT="${LANDED_QUOTE_GATEWAY_PORT:-8085}"

if ! command -v java >/dev/null 2>&1; then
  echo "error: a Java 21 JDK is required" >&2
  exit 1
fi

if ! command -v gradle >/dev/null 2>&1; then
  echo "error: Gradle 8.11 or later is required: https://gradle.org/install/" >&2
  exit 1
fi

cmd="${1:-serve}"
if [[ $# -gt 0 ]]; then shift; fi

case "$cmd" in
  test)
    cd "$DIR"
    gradle --no-daemon test "$@"
    ;;
  build)
    cd "$DIR"
    gradle --no-daemon installDist "$@"
    ;;
  serve)
    cd "$DIR"
    gradle --no-daemon -q installDist
    echo "Landed quote gateway: http://localhost:$PORT"
    PORT="$PORT" exec build/install/landed-quote-gateway/bin/landed-quote-gateway
    ;;
  *)
    echo "usage: $0 {test|build|serve}" >&2
    exit 2
    ;;
esac
