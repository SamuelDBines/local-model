#!/usr/bin/env bash
# Configure and build llama.cpp inside Docker (linux/arm64 needs +fp16 for NEON F16 ops).
set -euo pipefail

if [[ -f /src/llama.cpp/CMakeLists.txt ]]; then
  cd /src/llama.cpp
elif [[ -f /src/CMakeLists.txt ]]; then
  cd /src
else
  echo "llama.cpp source not found under /src" >&2
  exit 1
fi

ARCH="$(uname -m)"
CMAKE_ARGS=(
  -B build
  -DCMAKE_BUILD_TYPE=Release
  -DGGML_NATIVE=OFF
  -DLLAMA_BUILD_TESTS=OFF
  -DLLAMA_BUILD_EXAMPLES=OFF
)

# Without +fp16, gcc aarch64 hits "vfmaq_f16: target specific option mismatch" in vec.cpp.
if [[ "$ARCH" == "aarch64" || "$ARCH" == "arm64" ]]; then
  export CFLAGS="-O3 -march=armv8.2-a+fp16"
  export CXXFLAGS="-O3 -march=armv8.2-a+fp16"
  echo "llama.cpp build: aarch64 with -march=armv8.2-a+fp16"
else
  echo "llama.cpp build: ${ARCH}"
fi

cmake "${CMAKE_ARGS[@]}"
cmake --build build --config Release -j"$(nproc)"
