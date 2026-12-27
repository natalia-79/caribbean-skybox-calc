#!/usr/bin/env bash
# Builds, tests and runs the C# freight quote comparator locally.
#
# Usage:
#   ./scripts/freight-quotes.sh test                          # dotnet test
#   ./scripts/freight-quotes.sh serve                         # HTTP API on port 8084
#   ./scripts/freight-quotes.sh quote request.json            # ranked quotes as a table
#   ./scripts/freight-quotes.sh quote request.json --format json
#   ./scripts/freight-quotes.sh forwarders                    # example rate cards
#
# Environment:
#   FREIGHT_QUOTES_PORT    port for the HTTP API (default 8084)
#   FREIGHT_QUOTES_CONFIG  path to an alternative forwarder rate card JSON
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIR="$ROOT/services/freight-quotes"
DLL="$DIR/src/FreightQuotes/bin/Release/net8.0/FreightQuotes.dll"
PORT="${FREIGHT_QUOTES_PORT:-8084}"

if ! command -v dotnet >/dev/null 2>&1; then
  echo "error: the .NET 8 SDK is required: https://dotnet.microsoft.com/download/dotnet/8.0" >&2
  exit 1
fi

cmd="${1:-serve}"
if [[ $# -gt 0 ]]; then shift; fi

build() {
  dotnet build "$DIR/src/FreightQuotes/FreightQuotes.csproj" -c Release --nologo -v quiet
}

case "$cmd" in
  test)
    cd "$DIR"
    dotnet test --nologo
    ;;
  serve)
    build
    echo "Freight quotes API: http://localhost:$PORT"
    PORT="$PORT" exec dotnet "$DLL" serve
    ;;
  quote|forwarders)
    build >/dev/null
    # Run from the caller's directory so relative request paths keep working.
    exec dotnet "$DLL" "$cmd" "$@"
    ;;
  *)
    echo "usage: $0 {test|serve|quote|forwarders} [args...]" >&2
    exit 2
    ;;
esac
