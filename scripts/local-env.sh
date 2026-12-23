#!/usr/bin/env bash
# Write .env for a local FeatureTrace: the demo tenant `northline` and the
# demo ingest key that `make seed` stores, read from featuretrace.io's
# deploy/compose/.env. Run `make dev` and `make seed` there first.
#
#   scripts/local-env.sh [path/to/featuretrace.io/deploy/compose/.env]
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
src="${1:-$root/../featuretrace.io/deploy/compose/.env}"
dst="$root/.env"

if [[ -e "$dst" ]]; then
  echo "$dst exists; remove it first to write a new one." >&2
  exit 1
fi
if [[ ! -r "$src" ]]; then
  echo "$src not found: run 'make secrets' in featuretrace.io, or pass its path." >&2
  exit 1
fi

value() { grep -m1 "^$1=" "$src" | cut -d= -f2-; }
key="$(value FT_DEMO_API_KEY)"
port="$(value FT_HTTP_PORT)"
suffix="$(value FT_INGEST_HOST_SUFFIX)"
if [[ "$key" != ftk_* ]]; then
  echo "FT_DEMO_API_KEY in $src is not an ftk_ key." >&2
  exit 1
fi

umask 077
cat >"$dst" <<ENV
# Local FeatureTrace (featuretrace.io: make dev, make seed). Written by scripts/local-env.sh.
FEATURETRACE_TENANT=northline
FEATURETRACE_API_KEY=$key
FEATURETRACE_ENDPOINT=northline${suffix:-.ingest.localhost}:${port:-80}
FEATURETRACE_DASHBOARD_URL=http://dashboard.localhost:${port:-80}/northline
ENV
# Traefik already holds 8080: the shop moves to 8081.
if [[ "${port:-80}" == 8080 ]]; then
  echo "DEMO_SHOP_PORT=8081" >>"$dst"
  echo "FeatureTrace uses port 8080: the shop is on http://localhost:8081."
fi
echo "wrote $dst (tenant northline, endpoint northline${suffix:-.ingest.localhost}:${port:-80})"
echo "For ./demo verify, add a read key: FEATURETRACE_READ_KEY=ftr_... (dashboard, Settings, Read keys)."
