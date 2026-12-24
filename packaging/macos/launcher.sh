#!/bin/bash
# IsoMetAtlas desktop launcher. Starts the bundled Go API in native OpenMS
# mode, waits for /api/health, opens the default browser, and stops the API
# when this process exits.
set -euo pipefail

CONTENTS="$(cd "$(dirname "$0")/.." && pwd)"
RESOURCES="$CONTENTS/Resources"
API="$CONTENTS/MacOS/isometatlas-api"
ENGINE="$CONTENTS/MacOS/imat-engine"
DATA_DIR="${ISOMETATLAS_DATA_DIR:-$HOME/Library/Application Support/IsoMetAtlas}"
LIBRARY_DIR="${ISOMETATLAS_LIBRARY_DIR:-$DATA_DIR/libraries}"
PORT="${ISOMETATLAS_DESKTOP_PORT:-18765}"
HOST="127.0.0.1"

mkdir -p "$DATA_DIR" "$LIBRARY_DIR"
LOG_PATH="$DATA_DIR/api.log"

set -- "$API" \
  --addr "$HOST:$PORT" \
  --data-dir "$DATA_DIR" \
  --openms-root "$RESOURCES/openms" \
  --engine-bin "$ENGINE" \
  --web-dir "$RESOURCES/web-dist" \
  --configs-dir "$RESOURCES/configs" \
  --library-dir "$LIBRARY_DIR"
if [ -n "${ISOMETATLAS_API_TOKEN:-}" ]; then
  set -- "$@" --api-token "$ISOMETATLAS_API_TOKEN"
fi
if [ -n "${ISOMETATLAS_PATHWAY_MAP:-}" ]; then
  set -- "$@" --pathway-map "$ISOMETATLAS_PATHWAY_MAP"
fi
"$@" >"$LOG_PATH" 2>&1 &
API_PID=$!

cleanup() {
  if kill -0 "$API_PID" 2>/dev/null; then
    kill "$API_PID" 2>/dev/null || true
    wait "$API_PID" 2>/dev/null || true
  fi
}
trap cleanup EXIT INT TERM

READY=0
for _ in $(seq 1 100); do
  if ! kill -0 "$API_PID" 2>/dev/null; then
    echo "IsoMetAtlas API exited during startup; see $LOG_PATH" >&2
    if command -v osascript >/dev/null 2>&1 && [ "${ISOMETATLAS_NO_BROWSER:-0}" != "1" ]; then
      osascript -e 'display alert "IsoMetAtlas failed to start" message "See ~/Library/Application Support/IsoMetAtlas/api.log"' >/dev/null 2>&1 || true
    fi
    exit 1
  fi
  if curl -fsS "http://$HOST:$PORT/api/health" >/dev/null 2>&1; then
    READY=1
    break
  fi
  sleep 0.2
done
if [ "$READY" != "1" ]; then
  echo "IsoMetAtlas API did not become healthy; see $LOG_PATH" >&2
  exit 1
fi

if [ "${ISOMETATLAS_NO_BROWSER:-0}" != "1" ]; then
  open "http://$HOST:$PORT/"
fi
wait "$API_PID"
