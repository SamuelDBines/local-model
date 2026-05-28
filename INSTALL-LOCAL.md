# Local model setup

Two ways to run models from this repo:

| Path | Best for | Model format |
|------|----------|--------------|
| **[Ollama](#path-a-ollama)** | Fastest “install + pull + chat” | Ollama registry (`ollama pull …`) |
| **[llama.cpp + agent](#path-b-llamacpp--agent-this-repo)** | Same stack as `dist/agent`, full control | `.gguf` files in `./models/` |

**Full llama.cpp guide (build Mac/Linux, models, CLI, server, Docker):** [LLAMA-CPP.md](./LLAMA-CPP.md)

**`llama-cli` does not download models.** It only runs inference on a `.gguf` you already have. For a model manager like `ollama pull`, use **Ollama** or download **GGUF** files yourself (see [Downloading GGUF models](#downloading-gguf-models)).

---

## Path A: Ollama

Used by `cmd/local-include` and any client that speaks the OpenAI HTTP API.

### Install

```bash
brew install ollama
```

Or install from [https://ollama.com](https://ollama.com). On macOS the app usually starts the server in the background.

Check the server:

```bash
curl -s http://localhost:11434/api/tags
```

### Download models

```bash
ollama pull llama3.3          # larger, capable
ollama pull llama3.2:1b       # small, fast
ollama pull qwen2.5:0.5b      # tiny, good for testing
ollama pull mistral           # another common choice
```

List installed models:

```bash
ollama list
```

Browse more: [https://ollama.com/library](https://ollama.com/library)

### Run

**Interactive chat (terminal):**

```bash
ollama run llama3.3
```

**From this repo (`cmd/local-include`):**

```bash
OLLAMA_MODEL=llama3.3 go run ./cmd/local-include
```

**OpenAI-compatible HTTP** (default base URL `http://localhost:11434/v1`):

```bash
curl -sS http://localhost:11434/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "llama3.3",
    "messages": [{"role": "user", "content": "hi"}],
    "max_tokens": 32
  }'
```

**Cloud OpenAI instead of local** (same program):

```bash
USE_LOCAL=false OPENAI_API_KEY=sk-... go run ./cmd/local-include
```

---

## Path B: llama.cpp + agent (this repo)

Build llama.cpp, download a `.gguf`, then use `dist/agent` or the raw binaries.

### One-time setup

From the repo root:

```bash
make setup    # build llama-cli + llama-server, download default GGUF
make build    # build dist/agent (embeds llama-cli)
```

Default model: `./models/qwen2.5-0.5b-instruct-q4_k_m.gguf`

Optional config:

```bash
cp config.example.yaml config.yaml
cp .env.example .env
```

**Config precedence:** shell env → `.env` → `config.yaml` → code defaults.

### Downloading GGUF models

#### Option 1 — `make model` (project release)

Downloads from [SamuelDBines/kitsune-models](https://github.com/SamuelDBines/kitsune-models) releases into `./models/`:

```bash
make model
```

Different file from the same release:

```bash
MODEL=qwen2.5-1.5b-instruct-q4_k_m.gguf make model
```

Other release tag:

```bash
VERSION=v0.0.1 MODEL=qwen2.5-0.5b-instruct-q4_k_m.gguf make model
```

#### Option 2 — Hugging Face (manual)

1. Find a model on [Hugging Face](https://huggingface.co/models?library=gguf) (look for **GGUF** quantizations, e.g. `Q4_K_M`).
2. Download the `.gguf` into `./models/`:

```bash
mkdir -p models
curl -L -o models/my-model.gguf 'https://huggingface.co/.../resolve/main/....gguf'
```

3. Point the agent at it:

```bash
MODEL_PATH=./models/my-model.gguf ./dist/agent chat
```

Or set `model_path` in `config.yaml`.

#### Option 3 — Your own file

Any valid **instruct/chat** GGUF works. Place it under `./models/` and set `MODEL_PATH`. If you use `config.yaml`, keep paths under `model_path_allowlist` (default: `./models/`).

### `llama-cli` vs `llama-server`

| Binary | Role | `--port`? |
|--------|------|-----------|
| **`bin/llama-cli`** | One-shot or interactive prompt in the terminal | **No** — not an HTTP server |
| **`bin/llama-server`** | HTTP API; model stays loaded in memory | **Yes** |

**Wrong** (will error with `invalid argument: --port`):

```bash
./bin/llama-cli -m ./models/qwen2.5-0.5b-instruct-q4_k_m.gguf --port 8080
```

**One-shot prompt (no server):**

```bash
./bin/llama-cli \
  -m ./models/qwen2.5-0.5b-instruct-q4_k_m.gguf \
  -p "hey" \
  -n 32 \
  --temp 0.2
```

**HTTP server (recommended for fast multi-turn chat):**

```bash
./bin/llama-server \
  -m ./models/qwen2.5-0.5b-instruct-q4_k_m.gguf \
  --port 8080
```

Test:

```bash
curl -sS http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"local","messages":[{"role":"user","content":"hi"}],"max_tokens":32}'
```

Both binaries are produced by `make llama` / `make setup`.

### Run `dist/agent`

**Interactive chat:**

```bash
MODEL_PATH=./models/qwen2.5-0.5b-instruct-q4_k_m.gguf ./dist/agent chat
```

Or:

```bash
make agent
```

**Smoke test (one prompt):**

```bash
MODEL_PATH=./models/qwen2.5-0.5b-instruct-q4_k_m.gguf go run . smoke
```

**HTTP wrapper (`POST /generate`):**

```bash
make build && ./dist/agent serve
```

```bash
curl -sS http://127.0.0.1:8787/generate \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"hi","tokens":"32"}'
```

### `MODE=cli` vs `MODE=server`

| `MODE` | Behavior | Speed for chat |
|--------|----------|----------------|
| **`cli`** (default) | New `llama-cli` subprocess **every message** — full load each time | Slow per reply |
| **`server`** | HTTP to **`llama-server`** you keep running | Fast after first load |

**Recommended for chat:** start `llama-server`, then:

```bash
MODE=server LLAMA_SERVER_URL=http://127.0.0.1:8080 ./dist/agent chat
```

Or in `config.yaml`:

```yaml
mode: server
llama_server_url: http://127.0.0.1:8080
```

---

## Configuration tips

### Context size (`CTX_SIZE` / `ctx_size`)

- **Empty / omitted** — fastest cold starts; llama-cli uses its default.
- **2048–4096** — reasonable for local chat.
- **8000+** — larger KV cache; in **`MODE=cli`** that cost is paid **on every message**.

### Timeouts (`GENERATION_TIMEOUT_SECONDS`)

Applies to the **whole** `llama-cli` run (Metal init + GGUF mmap + generation). Default in code: **600** seconds.

- **`0`** — no wall-clock limit (good while debugging slow loads).
- Too low → `context deadline exceeded` while stderr still shows only Metal init.

### Streaming (`STREAM`)

- **`MODE=cli`:** default **`STREAM=false`** — reply appears when the subprocess finishes.
- **`MODE=server`:** default **`STREAM=true`** — tokens stream from llama-server.

### Debug

```bash
DEBUG=true MODEL_PATH=./models/qwen2.5-0.5b-instruct-q4_k_m.gguf ./dist/agent chat
```

---

## Quick reference

```bash
make help          # all make targets
make setup         # llama.cpp + default model
make llama         # rebuild binaries only
make model         # download MODEL=... into ./models/
make build         # dist/agent
make agent         # build + chat
```

| Goal | Command |
|------|---------|
| Ollama chat | `ollama run <model>` |
| Ollama from Go | `OLLAMA_MODEL=<model> go run ./cmd/local-include` |
| Agent chat (subprocess) | `MODEL_PATH=./models/<file>.gguf ./dist/agent chat` |
| Agent chat (fast) | `llama-server` + `MODE=server LLAMA_SERVER_URL=... ./dist/agent chat` |
| One-shot GGUF | `./bin/llama-cli -m ./models/<file>.gguf -p "..." -n 32` |
| Download another GGUF | `MODEL=<name>.gguf make model` or manual curl to `./models/` |

---

## Troubleshooting

| Symptom | Likely cause | Fix |
|---------|----------------|-----|
| `invalid argument: --port` | Used `--port` on **`llama-cli`** | Use **`llama-server`** for HTTP |
| `bin/llama-server: No such file` | Haven’t run `make llama` | `make llama` or `make setup` |
| Metal lines then long silence | Normal; weights still loading | Wait, lower `ctx_size`, or use `MODE=server` |
| `context deadline exceeded` | `GENERATION_TIMEOUT_SECONDS` too low | Set `600`, `0`, or raise in `config.yaml` |
| Flood of `>` prompts | Empty Enter while waiting | Wait for reply; don’t spam Enter |
| Ollama connection refused | Server not running | `ollama serve` or open Ollama app |
| `MODEL_PATH is required` | No model configured | `MODEL_PATH=...` or `config.yaml` |

---

## Which path should I use?

- **`cmd/local-include` + Ollama** — minimal setup, `ollama pull`, good for experimenting with the OpenAI Go SDK against a local server.
- **`dist/agent` + GGUF** — matches this repo’s embedded `llama-cli`, history, `/generate` API, and YAML policy limits.
- **Best chat UX with GGUF** — **`llama-server` + `MODE=server`**, not raw `llama-cli` per message.

---

## Docker (internal API)

To run **`agent serve`** and **`llama-server`** in containers (other services call `http://agent:8787/generate` on a private network), see **[DOCKER.md](./DOCKER.md)**.

## Kubernetes

For **ConfigMap + Deployments + Jobs** (download model, run stack, smoke test), see **[KUBERNETES.md](./KUBERNETES.md)**.
