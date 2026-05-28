#!/usr/bin/env bash
# Build container images for Kubernetes (run from repo root).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

TAG="${TAG:-latest}"
LLAMA_IMAGE="${LLAMA_IMAGE:-localmodel/llama-server:${TAG}}"
AGENT_IMAGE="${AGENT_IMAGE:-localmodel/agent:${TAG}}"

echo "Building ${LLAMA_IMAGE}"
docker build -f docker/Dockerfile.llama-server -t "${LLAMA_IMAGE}" .

echo "Building ${AGENT_IMAGE}"
docker build -f docker/Dockerfile.agent -t "${AGENT_IMAGE}" .

echo "Done."
echo "  ${LLAMA_IMAGE}"
echo "  ${AGENT_IMAGE}"
echo ""
echo "Local cluster (kind example):"
echo "  kind load docker-image ${LLAMA_IMAGE} ${AGENT_IMAGE}"
