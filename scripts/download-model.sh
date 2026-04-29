#!/usr/bin/env bash
set -euo pipefail

REPO="SamuelDBines/kitsune-models"
VERSION="${VERSION:-v0.0.1}"
MODEL="${MODEL:-qwen2.5-0.5b-instruct-q4_k_m.gguf}"

mkdir -p models

URL="https://github.com/${REPO}/releases/download/${VERSION}/${MODEL}"

echo "Downloading model:"
echo "$URL"

curl -L \
  --fail \
  --progress-bar \
  -o "models/${MODEL}" \
  "$URL"

echo "Downloaded to models/${MODEL}"