#!/usr/bin/env bash
# Build the demo images, load them into a local cluster, and apply the manifests.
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
docker compose build

images=(
  featuretrace-demo/storefront:local
  featuretrace-demo/catalog-api:local
  featuretrace-demo/orders-api:local
  featuretrace-demo/payments-api:local
  featuretrace-demo/inventory-api:local
  featuretrace-agent:demo
  featuretrace/app:demo
  featuretrace/dashboard:demo
)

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

kubectl apply -k "$root/k8s"
kubectl -n featuretrace-demo rollout status deploy/catalog-api --timeout=180s
kubectl -n featuretrace-demo rollout status deploy/orders-api --timeout=180s
kubectl -n featuretrace-demo rollout status deploy/storefront --timeout=180s
kubectl -n featuretrace-demo rollout status deploy/feature-trace-dashboard --timeout=180s
kubectl -n featuretrace-demo rollout status daemonset/featuretrace-agent --timeout=180s

echo
echo "Shop, dashboard, and stats are inside the cluster. Forward them with:"
echo "  $root/k8s/port-forward.sh"
