#!/bin/bash
# Capture the API responses served by a running gnt-cc test instance
# (make test-vcluster-up, make test-app-run) into
# test-evidence/api-baseline.json for regression comparison.
# Live fields (memoryFree, job timestamps, statistics) drift between runs;
# compare those by shape, everything else byte-for-byte.
set -euo pipefail

APP="${APP:-http://gntcc-app:8000}"
if ! curl -sf -o /dev/null "$APP/api/v1/health"; then
  # app container is reachable only on the rig network — rerun via docker
  APP_HOST="${APP#http://}"; APP_HOST="${APP_HOST%%/*}"
  curl() { docker run --rm -i --network gntcc-net curlimages/curl "$@"; }
  curl -sf -o /dev/null "$APP/api/v1/health" || { echo "app not reachable at $APP (make test-app-up)" >&2; exit 1; }
fi
APP_USER="${APP_USER:-admin}"
APP_PASS="${APP_PASS:-baseline-admin}"
OUT="${OUT:-test-evidence/api-baseline.json}"

TOKEN=$(curl -s -X POST "$APP/api/v1/login" \
  -H "Content-Type: application/json" \
  -d "{\"username\":\"$APP_USER\",\"password\":\"$APP_PASS\"}" \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["token"])')
[ -n "$TOKEN" ] || { echo "login failed" >&2; exit 1; }

mkdir -p "$(dirname "$OUT")"
: > "$OUT"
for ep in \
  "clusters" \
  "clusters/test-cluster/instances" \
  "clusters/test-cluster/nodes" \
  "clusters/test-cluster/statistics" \
  "clusters/test-cluster/jobs" \
  "clusters/test-cluster/instances/homer" \
  "clusters/test-cluster/nodes/node1" \
  "search?query=homer"; do
  echo "=== /api/v1/$ep" >> "$OUT"
  curl -s -H "Cookie: jwt=$TOKEN" "$APP/api/v1/$ep" >> "$OUT"
  echo >> "$OUT"
done
echo "wrote $OUT ($(wc -c < "$OUT") bytes)"
