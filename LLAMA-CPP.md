# llama.cpp — complete guide

[llama.cpp](https://github.com/ggml-org/llama.cpp) runs **GGUF** language models locally with no Python runtime. You build C++ binaries, download a `.gguf` file, then use **`llama-cli`** (terminal) or **`llama-server`** (HTTP API).

This repo wraps those binaries in **`dist/agent`**; this document covers llama.cpp itself on **macOS**, **Ubuntu/Debian**, and **Docker**.

**Related docs in this repo:**

- [INSTALL-LOCAL.md](./INSTALL-LOCAL.md) — Ollama vs this repo, quick paths
- [DOCKER.md](./DOCKER.md) — `docker compose` stack with `agent` + `llama-server`

---

## Table of contents

1. [What you get after building](#what-you-get-after-building)
2. [Prerequisites](#prerequisites)
3. [Clone and build on macOS](#clone-and-build-on-macos)
4. [Clone and build on Ubuntu / Debian](#clone-and-build-on-ubuntu--debian)
5. [Build via this repo (`make llama`)](#build-via-this-repo-make-llama)
6. [Optional: GPU and build flags](#optional-gpu-and-build-flags)
7. [Models: format, search, download](#models-format-search-download)
8. [Run locally: terminal and HTTP](#run-locally-terminal-and-http)
9. [Interact via HTTP (OpenAI-compatible)](#interact-via-http-openai-compatible)
10. [Use with this repo’s `agent`](#use-with-this-repos-agent)
11. [Bake into a Docker image](#bake-into-a-docker-image)
12. [Troubleshooting](#troubleshooting)

---

## What you get after building

After a successful build, look in `build/bin/` (or `bin/` if you used this repo’s `make llama`):

| Binary | Purpose |
|--------|---------|
| **`llama-cli`** | Chat or one-shot prompts in the **terminal** |
| **`llama-server`** | **HTTP server** — model stays loaded; OpenAI-style API |
| **`llama-completion`** | Non-interactive completion (scripting) |
| **`llama-quantize`** | Convert / quantize models to GGUF |

**Common mistake:** `llama-cli` does **not** accept `--port`. For an API, use **`llama-server`**.

---

## Prerequisites

### macOS (Apple Silicon or Intel)

```bash
xcode-select --install          # Command Line Tools (compiler)
brew install cmake git curl     # if not already installed
```

Metal (GPU) is enabled automatically on Apple Silicon when you build with default CMake settings.

### Ubuntu / Debian

```bash
sudo apt-get update
sudo apt-get install -y \
  git cmake build-essential \
  curl ca-certificates \
  libgomp1
```

For **NVIDIA GPU** on Linux, also install CUDA toolkit and drivers, then see [Optional: GPU and build flags](#optional-gpu-and-build-flags).

---

## Clone and build on macOS

```bash
git clone https://github.com/ggml-org/llama.cpp
cd llama.cpp

cmake -B build -DCMAKE_BUILD_TYPE=Release
cmake --build build --config Release -j"$(sysctl -n hw.ncpu)"

# Binaries:
ls build/bin/llama-cli build/bin/llama-server
```

Copy them somewhere convenient (optional):

```bash
mkdir -p ~/bin
cp build/bin/llama-cli build/bin/llama-server ~/bin/
```

---

## Clone and build on Ubuntu / Debian

```bash
git clone https://github.com/ggml-org/llama.cpp
cd llama.cpp

cmake -B build -DCMAKE_BUILD_TYPE=Release
cmake --build build --config Release -j"$(nproc)"

ls build/bin/llama-cli build/bin/llama-server
```

On a fresh VPS, if CMake is too old:

```bash
sudo apt-get install -y cmake
# or install a newer cmake from Kitware’s repo if required by llama.cpp
```

---

## Build via this repo (`make llama`)

From the **localmodel** repo root (same result, copies into `./bin/`):

```bash
make llama
# → .cache/llama.cpp  (clone + build)
# → bin/llama-cli
# → bin/llama-server
```

Full setup including a default model:

```bash
make setup    # make llama + make model
```

---

## Optional: GPU and build flags

Re-run CMake when changing backends, then rebuild.

**Apple Metal (default on Mac):**

```bash
cmake -B build -DCMAKE_BUILD_TYPE=Release
cmake --build build -j
```

**Linux NVIDIA (CUDA):**

```bash
cmake -B build -DCMAKE_BUILD_TYPE=Release -DGGML_CUDA=ON
cmake --build build -j
```

**CPU-only / explicit:**

```bash
cmake -B build -DCMAKE_BUILD_TYPE=Release -DGGML_CUDA=OFF
cmake --build build -j
```

Check what llama.cpp detected:

```bash
./build/bin/llama-cli --version
```

---

## Models: format, search, download

### What is a GGUF?

- **GGUF** is the file format llama.cpp loads (`-m path/to/model.gguf`).
- Models are often **quantized** (smaller, faster): `Q4_K_M`, `Q5_K_M`, `Q8_0`, etc.
- For chat, prefer **instruct** or **chat** variants (e.g. `qwen2.5-0.5b-instruct-q4_k_m.gguf`).

### Where to search for models

| Source | URL | Notes |
|--------|-----|--------|
| **Hugging Face** | [huggingface.co/models?library=gguf](https://huggingface.co/models?library=gguf) | Largest catalog; filter by GGUF |
| **Hugging Face search** | [huggingface.co/models](https://huggingface.co/models) | Search model name + “GGUF” |
| **TheBloke** (archived mirrors) | Various repos | Many classic GGUF quantizations |
| **lmstudio-community** | Hugging Face org | Popular quants for local use |
| **This repo’s release** | [SamuelDBines/kitsune-models](https://github.com/SamuelDBines/kitsune-models/releases) | Curated small models for testing |

**Search tips:**

- Include **`instruct`** or **`chat`** in the name for assistants.
- Smaller models for laptops: **0.5B–3B** parameters, **Q4_K_M** quant.
- Read the model card for license (Apache, MIT, Llama license, etc.).

### Download a model

#### Option A — This repo (`make model`)

```bash
make model
MODEL=qwen2.5-1.5b-instruct-q4_k_m.gguf make model
VERSION=v0.0.1 MODEL=... make model
```

Files land in `./models/`.

#### Option B — Hugging Face (`curl`)

1. Open the model page → **Files and versions**.
2. Copy the **direct download** link for a `.gguf` file.
3. Download:

```bash
mkdir -p models
curl -L --fail --progress-bar \
  -o models/my-model.gguf \
  'https://huggingface.co/<org>/<repo>/resolve/main/<file>.gguf'
```

Some repos require a Hugging Face token:

```bash
curl -L -H "Authorization: Bearer $HF_TOKEN" \
  -o models/my-model.gguf \
  'https://huggingface.co/.../resolve/main/....gguf'
```

#### Option C — Hugging Face CLI

```bash
pip install huggingface-hub
huggingface-cli download <org>/<repo> <file.gguf> --local-dir ./models
```

### Picking a quant (rough guide)

| Quant | Size | Speed | Quality |
|-------|------|-------|---------|
| **Q4_K_M** | Smaller | Fast | Good default |
| **Q5_K_M** | Medium | Medium | Slightly better |
| **Q8_0** | Larger | Slower | Near full precision |
| **F16** | Largest | Slowest | Best fidelity |

---

## Run locally: terminal and HTTP

Assume model path:

```bash
export MODEL=./models/qwen2.5-0.5b-instruct-q4_k_m.gguf
```

(Adjust if your file lives elsewhere.)

### One-shot prompt (`llama-cli`)

```bash
./build/bin/llama-cli \
  -m "$MODEL" \
  -p "Explain Go channels in two sentences." \
  -n 128 \
  --temp 0.2
```

Flags:

| Flag | Meaning |
|------|---------|
| `-m` | Path to `.gguf` |
| `-p` | Prompt text |
| `-n` | Max tokens to generate |
| `--temp` | Temperature (0 = deterministic) |
| `-c` | Context size (optional; larger = more RAM, slower start) |
| `--simple-io` | Simple stdin/stdout mode |

### Interactive chat (`llama-cli`)

```bash
./build/bin/llama-cli -m "$MODEL"
```

Built-in commands (in recent versions): `/exit`, `/clear`, `/read <file>`, etc.

### HTTP server (`llama-server`) — recommended for apps

Keeps the model **loaded in memory**:

```bash
./build/bin/llama-server \
  -m "$MODEL" \
  --host 127.0.0.1 \
  --port 8080
```

- **`--host 127.0.0.1`** — localhost only (safe default).
- **`--host 0.0.0.0`** — listen on all interfaces (Docker / LAN).

First start loads weights (may take seconds to minutes). Leave this process running while clients connect.

---

## Interact via HTTP (OpenAI-compatible)

With `llama-server` running on port **8080**:

### Chat completions

```bash
curl -sS http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "local",
    "messages": [
      {"role": "user", "content": "Say hello in one sentence."}
    ],
    "max_tokens": 64,
    "temperature": 0.2
  }'
```

### Streaming

```bash
curl -sS http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "local",
    "messages": [{"role": "user", "content": "Count to five."}],
    "max_tokens": 64,
    "stream": true
  }'
```

### Health / models (depending on version)

```bash
curl -sS http://127.0.0.1:8080/health
curl -sS http://127.0.0.1:8080/v1/models
```

Use any **OpenAI SDK** by setting base URL to `http://127.0.0.1:8080/v1` and any dummy API key if required.

---

## Use with this repo’s `agent`

This project embeds **`llama-cli`** and can front **`llama-server`** for faster multi-turn use.

### Path 1 — Subprocess per request (slow, simple)

```bash
make setup && make build
MODEL_PATH=./models/qwen2.5-0.5b-instruct-q4_k_m.gguf ./dist/agent chat
```

Each message spawns a new `llama-cli` (cold load every time). Set `GENERATION_TIMEOUT_SECONDS` high enough or `0` for unlimited.

### Path 2 — `llama-server` + agent (fast, recommended)

**Terminal 1:**

```bash
./bin/llama-server \
  -m ./models/qwen2.5-0.5b-instruct-q4_k_m.gguf \
  --host 127.0.0.1 --port 8080
```

**Terminal 2:**

```bash
MODE=server LLAMA_SERVER_URL=http://127.0.0.1:8080 ./dist/agent chat
```

### Path 3 — Agent HTTP API

**Terminal 1:** `llama-server` (as above).

**Terminal 2:**

```bash
MODE=server LLAMA_SERVER_URL=http://127.0.0.1:8080 \
  ADDR=127.0.0.1:8787 \
  ./dist/agent serve
```

**Client:**

```bash
curl -sS http://127.0.0.1:8787/generate \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"hi","tokens":"32"}'
```

Config files: copy `config.example.yaml` → `config.yaml`, set `mode: server` and `llama_server_url`.

---

## Bake into a Docker image

Docker runs **Linux** binaries. Build llama.cpp **inside** the image (or in a multi-stage build); do not copy macOS binaries into a Linux container.

### Architecture

```
┌──────────────────┐     optional      ┌──────────────────┐
│  llama-server    │ ◄──────────────── │  your Go app     │
│  :8080           │   OpenAI API      │  agent :8787     │
│  (GGUF mounted)  │                   │  POST /generate  │
└──────────────────┘                   └──────────────────┘
         ▲                                        ▲
         │  volume: ./models                      │  docker network
         └────────────────────────────────────────┘
```

### Option A — Use this repo’s Compose (recommended)

See **[DOCKER.md](./DOCKER.md)**.

```bash
make model
docker compose build
docker compose up -d
docker compose --profile test run --rm curl-test
```

Internal URL for other containers: `http://agent:8787/generate`.

### Option B — Minimal `llama-server` image only

**`Dockerfile`** (build from any directory; adjust paths as needed):

```dockerfile
# syntax=docker/dockerfile:1

FROM debian:bookworm-slim AS build
RUN apt-get update && apt-get install -y --no-install-recommends \
    git ca-certificates cmake build-essential \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /src
RUN git clone --depth 1 https://github.com/ggml-org/llama.cpp .
RUN cmake -B build -DCMAKE_BUILD_TYPE=Release \
    && cmake --build build --config Release -j"$(nproc)"

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates libgomp1 \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /src/build/bin/llama-server /usr/local/bin/llama-server
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/llama-server"]
CMD ["--host", "0.0.0.0", "--port", "8080"]
```

**Build and run:**

```bash
docker build -t my-llama-server .

docker run --rm -p 8080:8080 \
  -v "$(pwd)/models:/models:ro" \
  my-llama-server \
  -m /models/qwen2.5-0.5b-instruct-q4_k_m.gguf \
  --host 0.0.0.0 --port 8080
```

**Test:**

```bash
curl -sS http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"local","messages":[{"role":"user","content":"hi"}],"max_tokens":32}'
```

### Option C — This repo’s Dockerfiles

| File | Image contents |
|------|----------------|
| [`docker/Dockerfile.llama-server`](docker/Dockerfile.llama-server) | `llama-server` only |
| [`docker/Dockerfile.agent`](docker/Dockerfile.agent) | `agent serve` + embedded Linux `llama-cli` |

Build from repo root:

```bash
docker build -f docker/Dockerfile.llama-server -t localmodel-llama .
docker build -f docker/Dockerfile.agent -t localmodel-agent .
```

### Docker tips

| Topic | Guidance |
|-------|----------|
| **Models** | Mount `./models:/models:ro`; don’t bake huge GGUF into the image unless you want a self-contained image |
| **Listen address** | Always `--host 0.0.0.0` in containers |
| **Mac Docker** | Usually **CPU-only** inside the container; host `llama-server` + Metal is faster for dev |
| **NVIDIA** | Use `nvidia/cuda` base or install CUDA in build stage; run with `--gpus all` |
| **ARM64** | On Apple Silicon, prefer `platform: linux/arm64` to avoid amd64 emulation |
| **Image size** | Multi-stage build: compile in `build` stage, copy only `llama-server` binary to runtime |

### Example `docker-compose` snippet (server only)

```yaml
services:
  llama:
    build:
      context: .
      dockerfile: docker/Dockerfile.llama-server
    command:
      - -m
      - /models/qwen2.5-0.5b-instruct-q4_k_m.gguf
      - --host
      - "0.0.0.0"
      - --port
      - "8080"
    volumes:
      - ./models:/models:ro
    ports:
      - "127.0.0.1:8080:8080"
```

---

## Troubleshooting

| Problem | Cause | Fix |
|---------|--------|-----|
| `invalid argument: --port` | Flag used on **`llama-cli`** | Use **`llama-server`** |
| `error loading model` | Wrong path or corrupt file | Check `-m` path; re-download GGUF |
| Very slow first reply | Cold load / large `-c` | Use **`llama-server`**; omit or lower `-c` |
| `context deadline exceeded` (agent) | Timeout during load | `GENERATION_TIMEOUT_SECONDS=0` or `600+` |
| Metal lines then hang | Still loading weights | Wait; not the same as “ready” |
| Docker: connection refused | Bound to `127.0.0.1` inside container | `--host 0.0.0.0`, `ADDR=0.0.0.0:8787` |
| Docker on Mac is slow | No GPU in Linux VM | Run server on host or accept CPU speed |
| CMake fails | Old cmake / missing compiler | Upgrade cmake; install `build-essential` / Xcode CLT |
| Out of memory | Model too large for RAM | Smaller quant (Q4), smaller model, less `-c` |

---

## Quick command cheat sheet

```bash
# Build (standalone)
git clone https://github.com/ggml-org/llama.cpp && cd llama.cpp
cmake -B build -DCMAKE_BUILD_TYPE=Release && cmake --build build -j

# Build (this repo)
make llama

# Download model (this repo)
make model

# One-shot
llama-cli -m ./models/foo.gguf -p "hello" -n 32

# Server
llama-server -m ./models/foo.gguf --host 127.0.0.1 --port 8080

# HTTP test
curl http://127.0.0.1:8080/v1/chat/completions -H 'Content-Type: application/json' \
  -d '{"model":"local","messages":[{"role":"user","content":"hi"}],"max_tokens":32}'

# Docker (this repo)
make model && docker compose up -d --build
```

---

## llama.cpp vs Ollama

| | **llama.cpp** | **Ollama** |
|---|---------------|------------|
| Install models | Download `.gguf` yourself | `ollama pull name` |
| Server | `llama-server` | Built-in `:11434` |
| Best for | Control, embedding in apps, this repo | Fastest “install and go” |

Both can run locally; this repo’s **`agent`** and Docker stack target **llama.cpp**. For Ollama + OpenAI SDK, see **`cmd/local-include`** and [INSTALL-LOCAL.md](./INSTALL-LOCAL.md).
