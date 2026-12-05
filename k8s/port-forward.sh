#!/usr/bin/env bash
# Forward the demo ports to the same localhost URLs as docker compose.
set -euo pipefail

ns=featuretrace-demo
pids=()

forward() {
  kubectl -n "$ns" port-forward "$1" "$2" &
  pids+=("$!")
}

cleanup() {
  for pid in "${pids[@]}"; do
    kill "$pid" 2>/dev/null || true
  done
}
trap cleanup EXIT INT TERM

forward svc/storefront 8080:80
forward svc/feature-trace-dashboard 3009:80
forward svc/featuretrace-agent 4318:4318
forward svc/feature-trace-query-api 3008:3008
forward svc/clickhouse 8123:8123

echo "shop          http://localhost:8080"
echo "FeatureTrace  http://localhost:3009"
echo "stats         http://localhost:4318/stats"
echo "ClickHouse    http://localhost:8123/play"
echo "Ctrl-C stops the forwards."
wait
