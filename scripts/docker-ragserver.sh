#!/usr/bin/env bash
# Build and optionally push the embeddingllama image to GitHub Container Registry.
#
# Usage (from repo root):
#   ./scripts/docker-ragserver.sh              # build only
#   ./scripts/docker-ragserver.sh push         # build + push
#   TAG=v0.1.0 ./scripts/docker-ragserver.sh push
#
# Auth (once per machine):
#   export GITHUB_TOKEN=ghp_...   # PAT with write:packages (or GH Actions GITHUB_TOKEN)
#   echo "$GITHUB_TOKEN" | docker login ghcr.io -u YOUR_GITHUB_USERNAME --password-stdin

set -euo pipefail

alias docker="podman"


ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

REGISTRY="${REGISTRY:-ghcr.io}"
IMAGE_NAME="${IMAGE_NAME:-samueldbines/ragserver}"
TAG="${TAG:-latest}"
PLATFORM="${PLATFORM:-}" # e.g. linux/amd64 or linux/arm64

FULL_IMAGE="${REGISTRY}/${IMAGE_NAME}:${TAG}"

echo "Building ${FULL_IMAGE}"
if [[ -n "$PLATFORM" ]]; then
  docker build --platform "$PLATFORM" \
    -f cmd/embeddingllama/Dockerfile \
    -t "${FULL_IMAGE}" \
    .
else
  docker build \
    -f cmd/embeddingllama/Dockerfile \
    -t "${FULL_IMAGE}" \
    .
fi

# Also tag as embeddingllama locally for convenience
docker tag "${FULL_IMAGE}" "embeddingllama:${TAG}"

echo "Built:"
echo "  ${FULL_IMAGE}"
echo "  embeddingllama:${TAG}"

if [[ "${1:-}" == "push" ]]; then
  echo "Pushing ${FULL_IMAGE} ..."
  docker push "${FULL_IMAGE}"

  if [[ "$TAG" != "latest" ]]; then
    LATEST="${REGISTRY}/${IMAGE_NAME}:latest"
    docker tag "${FULL_IMAGE}" "${LATEST}"
    docker push "${LATEST}"
    echo "Also pushed ${LATEST}"
  fi

  echo ""
  echo "Pull anywhere with:"
  echo "  docker pull ${FULL_IMAGE}"
fi
