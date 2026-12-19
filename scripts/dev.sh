#!/usr/bin/env bash
# Starts the Go rate engine and the Vite dev server together for local development.
# The Vite server proxies /api to the rate engine (see vite.config.ts).
#
# Usage: ./scripts/dev.sh
# Environment:
#   RATE_ENGINE_PORT  port for the Go rate engine (default 8081)
#   DATABASE_URL      optional PostgreSQL URL for quote history
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

RATE_ENGINE_PORT="${RATE_ENGINE_PORT:-8081}"
ENGINE_PID=""

cleanup() {
  if [[ -n "$ENGINE_PID" ]] && kill -0 "$ENGINE_PID" 2>/dev/null; then
    echo "Stopping rate engine (pid $ENGINE_PID)"
    kill "$ENGINE_PID" 2>/dev/null || true
    wait "$ENGINE_PID" 2>/dev/null || true
  fi
}
trap cleanup EXIT INT TERM

if ! command -v go >/dev/null 2>&1; then
  echo "warning: Go is not installed; starting the web app only (browser-side calculation)" >&2
elif ! command -v npm >/dev/null 2>&1; then
  echo "error: npm is required" >&2
  exit 1
else
  echo "Starting rate engine on port $RATE_ENGINE_PORT"
  (cd services/rate-engine && PORT="$RATE_ENGINE_PORT" CORS_ALLOWED_ORIGINS="*" go run ./cmd/server) &
  ENGINE_PID=$!
fi

if [[ ! -d node_modules ]]; then
  echo "Installing npm dependencies"
  npm ci
fi

echo "Starting Vite dev server"
RATE_ENGINE_PORT="$RATE_ENGINE_PORT" npm run dev
