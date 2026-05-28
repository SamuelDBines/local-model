#!/usr/bin/env bash
set -euo pipefail

mkdir -p .cache bin

if [ ! -d ".cache/llama.cpp" ]; then
  git clone https://github.com/ggml-org/llama.cpp .cache/llama.cpp
fi

cd .cache/llama.cpp
git pull

cmake -B build
cmake --build build --config Release -j

cd ../..

if [ -f ".cache/llama.cpp/build/bin/llama-cli" ]; then
  cp ".cache/llama.cpp/build/bin/llama-cli" "bin/llama-cli"
elif [ -f ".cache/llama.cpp/build/bin/Release/llama-cli.exe" ]; then
  cp ".cache/llama.cpp/build/bin/Release/llama-cli.exe" "bin/llama-cli.exe"
else
  echo "Could not find llama-cli build output"
  exit 1
fi

if [ -f ".cache/llama.cpp/build/bin/llama-server" ]; then
  cp ".cache/llama.cpp/build/bin/llama-server" "bin/llama-server"
elif [ -f ".cache/llama.cpp/build/bin/Release/llama-server.exe" ]; then
  cp ".cache/llama.cpp/build/bin/Release/llama-server.exe" "bin/llama-server.exe"
fi

chmod +x bin/llama-cli bin/llama-server 2>/dev/null || true

echo "llama-cli and llama-server copied to bin/"