#!/usr/bin/env bash
# Runs the Python FX rate snapshot and batch landed-cost audit locally.
#
# Usage:
#   ./scripts/fx-audit.sh test                         # unit and HTTP tests
#   ./scripts/fx-audit.sh serve                        # HTTP API on port 8083
#   ./scripts/fx-audit.sh snapshot                     # USD/TTD reference snapshot
#   ./scripts/fx-audit.sh band 6.80                    # classify an exchange rate
#   ./scripts/fx-audit.sh audit shipments.csv          # audit a JSON or CSV manifest
#   ./scripts/fx-audit.sh c82 shipments.csv            # indicative C82 summary
#   ./scripts/fx-audit.sh categories
#
# Environment:
#   FX_AUDIT_PORT  port for the HTTP API (default 8083)
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIR="$ROOT/services/fx-audit"
PORT="${FX_AUDIT_PORT:-8083}"

if ! command -v python3 >/dev/null 2>&1; then
  echo "error: python3 is required" >&2
  exit 1
fi

cmd="${1:-serve}"
if [[ $# -gt 0 ]]; then shift; fi

case "$cmd" in
  test)
    cd "$DIR"
    python3 -m unittest discover -s tests -v
    ;;
  serve)
    cd "$DIR"
    echo "FX audit API: http://localhost:$PORT"
    PORT="$PORT" exec python3 -m fx_audit serve
    ;;
  snapshot|band|audit|c82|categories)
    if [[ "$cmd" == "audit" || "$cmd" == "c82" ]]; then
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
    exec python3 -m fx_audit "$cmd" "$@"
    ;;
  *)
    echo "usage: $0 {test|serve|snapshot|band|audit|c82|categories} [args...]" >&2
    exit 2
    ;;
esac
