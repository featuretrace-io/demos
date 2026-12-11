#!/usr/bin/env bash
# Forward the shop and the agent's stats to the same localhost URLs as docker
# compose. FeatureTrace's own ports: featuretrace.io/deploy/k8s/port-forward.sh.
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
forward svc/featuretrace-agent 4318:4318

echo "shop          http://localhost:8080"
echo "stats         http://localhost:4318/stats"
echo "Ctrl-C stops the forwards."
wait
