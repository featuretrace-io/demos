#!/usr/bin/env bash
# Build the demo images, load them into a local cluster, store the agent's
# tenant endpoint and API key in a Secret, and apply the manifests.
#
# The tenant comes from .env (FEATURETRACE_TENANT, FEATURETRACE_API_KEY,
# FEATURETRACE_ENDPOINT; see .env.example). A variable already set in the
# environment wins, for instance FeatureTrace's own data plane in the same
# cluster (featuretrace.io: make k8s):
#
#   FEATURETRACE_ENDPOINT=ingest-api.featuretrace.svc.cluster.local:50051 ./k8s/up.sh
#
#   ./k8s/up.sh                  # kind cluster named "kind"
#   KIND_CLUSTER=demo ./k8s/up.sh
#   LOAD_IMAGES=minikube ./k8s/up.sh
#   LOAD_IMAGES=none ./k8s/up.sh   # images already on the nodes
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cluster="${KIND_CLUSTER:-kind}"
loader="${LOAD_IMAGES:-kind}"

cd "$root"
if [[ -r .env ]]; then
  while IFS='=' read -r name value; do
    [[ "$name" =~ ^FEATURETRACE_[A-Z_]+$ && -z "${!name:-}" ]] && export "$name=$value"
  done < .env
fi
: "${FEATURETRACE_TENANT:?set FEATURETRACE_TENANT in .env (see .env.example)}"
: "${FEATURETRACE_API_KEY:?set FEATURETRACE_API_KEY in .env (see .env.example)}"
endpoint="${FEATURETRACE_ENDPOINT:-$FEATURETRACE_TENANT.ingest.featuretrace.io:443}"

docker compose --profile traffic build

images=()
for name in storefront catalog-api orders-api accounts-api cart-api inventory-api \
  payments-api recommendations-api fulfilment-worker traffic; do
  images+=("featuretrace-demo/$name:local")
done
# The agent image is public (ghcr.io); the nodes pull it themselves.

case "$loader" in
  kind)
    for image in "${images[@]}"; do
      kind load docker-image "$image" --name "$cluster"
    done
    ;;
  minikube)
    for image in "${images[@]}"; do
      minikube image load "$image"
    done
    ;;
  none) ;;
  *)
    echo "LOAD_IMAGES must be kind, minikube, or none" >&2
    exit 1
    ;;
esac

kubectl apply -f "$root/k8s/namespace.yaml"
kubectl -n featuretrace-demo create secret generic featuretrace-agent \
  --from-literal=endpoint="$endpoint" \
  --from-literal=api-key="$FEATURETRACE_API_KEY" \
  --dry-run=client -o yaml | kubectl apply -f -
kubectl -n featuretrace-demo create configmap storefront \
  --from-literal=FEATURETRACE_DASHBOARD_URL="${FEATURETRACE_DASHBOARD_URL:-https://dashboard.featuretrace.io/$FEATURETRACE_TENANT}" \
  --dry-run=client -o yaml | kubectl apply -f -
kubectl apply -k "$root/k8s"
kubectl -n featuretrace-demo rollout restart daemonset/featuretrace-agent
kubectl -n featuretrace-demo rollout status daemonset/featuretrace-agent --timeout=180s
kubectl -n featuretrace-demo wait deploy --all --for=condition=Available --timeout=300s

echo
echo "The agent sends to $endpoint as tenant $FEATURETRACE_TENANT."
echo "The shop and the agent's stats are inside the cluster. Forward them with:"
echo "  $root/k8s/port-forward.sh"
echo "Shoppers:"
echo "  kubectl -n featuretrace-demo scale deploy/shoppers --replicas=1"
