#!/usr/bin/env bash
#
# Brings the whole stack up on a local kind cluster: builds the images, creates
# the cluster with the SQLite source mounted, loads the images, applies the
# manifests and waits for the data load.
#
#   JOBS_DIR=~/.agent-hub/jobs ./scripts/kind-up.sh
#
# Needs docker, kind and kubectl on PATH.
set -euo pipefail
cd "$(dirname "$0")/.."

CLUSTER="${CLUSTER:-pipeline}"
JOBS_DIR="${JOBS_DIR:-$HOME/.agent-hub/jobs}"
DOCKER="${DOCKER:-docker}"
KIND="${KIND:-kind}"

if [ ! -f "$JOBS_DIR/jobs.db" ]; then
  echo "no jobs.db under $JOBS_DIR; set JOBS_DIR" >&2
  exit 1
fi

# The loader reads a mode-600 file off the host, so it runs as that file's owner.
UID_=$(stat -c '%u' "$JOBS_DIR/jobs.db")
GID_=$(stat -c '%g' "$JOBS_DIR/jobs.db")
echo "==> source $JOBS_DIR (owner ${UID_}:${GID_})"

echo "==> building images"
$DOCKER build -q -t pipeline-dashboard-api:dev ./server
$DOCKER build -q -t pipeline-dashboard-web:dev ./web

if ! $KIND get clusters 2>/dev/null | grep -qx "$CLUSTER"; then
  echo "==> creating cluster $CLUSTER"
  tmp=$(mktemp); trap 'rm -f "$tmp"' EXIT
  sed "s|\${JOBS_DIR}|$JOBS_DIR|" deploy/k8s/overlays/kind/cluster.yaml > "$tmp"
  $KIND create cluster --config "$tmp"
fi

echo "==> loading images"
$KIND load docker-image pipeline-dashboard-api:dev pipeline-dashboard-web:dev --name "$CLUSTER"

echo "==> applying manifests"
kubectl kustomize deploy/k8s/overlays/kind \
  | sed -e "s/__LOADER_UID__/$UID_/" -e "s/__LOADER_GID__/$GID_/" \
  | kubectl apply -f -

echo "==> waiting for the database and the API"
kubectl -n pipeline rollout status statefulset/db --timeout=300s
kubectl -n pipeline rollout status deploy/api --timeout=300s
kubectl -n pipeline rollout status deploy/web --timeout=300s

echo "==> loading data"
kubectl -n pipeline wait --for=condition=complete job/loader --timeout=600s

echo
echo "dashboard: http://localhost:8081"
