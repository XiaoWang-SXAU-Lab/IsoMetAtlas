#!/bin/sh
set -eu

set -- /app/bin/isometatlas-api \
  --addr "${ISOMETATLAS_ADDR:-0.0.0.0:8080}" \
  --data-dir "${ISOMETATLAS_DATA_DIR:-/data}" \
  --engine-bin /app/bin/imat-engine \
  --web-dir /app/web-dist

if [ -n "${ISOMETATLAS_DATABASE_URL:-}" ]; then
  set -- "$@" --db-url "${ISOMETATLAS_DATABASE_URL}"
fi
if [ -n "${ISOMETATLAS_API_TOKEN:-}" ]; then
  set -- "$@" --api-token "${ISOMETATLAS_API_TOKEN}"
fi
if [ -n "${ISOMETATLAS_PATHWAY_MAP:-}" ]; then
  set -- "$@" --pathway-map "${ISOMETATLAS_PATHWAY_MAP}"
fi
if [ -x /opt/openms/bin/FeatureFinderMetabo ]; then
  set -- "$@" --openms-root /opt/openms
fi

exec "$@"
