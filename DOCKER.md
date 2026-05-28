# Docker: internal API

**Prerequisites:** build llama.cpp and obtain a GGUF — see [LLAMA-CPP.md](./LLAMA-CPP.md).

Run **`agent serve`** behind Docker so other containers call **`POST /generate`** on a private network. Inference runs in **`llama-server`** (model loaded once); the agent forwards requests when `MODE=server`.

```
┌─────────────┐     POST /generate      ┌─────────────┐     OpenAI API     ┌──────────────┐
│ Your app    │ ──────────────────────► │ agent:8787  │ ─────────────────► │ llama:8080   │
│ (same net)  │                         │ (Go)        │                      │ (GGUF loaded)│
└─────────────┘                         └─────────────┘                      └──────────────┘
```

---

## Prerequisites

1. **A GGUF model** in `./models/` (host):

   ```bash
   make model
   # or: MODEL=qwen2.5-1.5b-instruct-q4_k_m.gguf make model
   ```

2. **Docker** with Compose v2.

First build compiles **llama.cpp inside the image** (several minutes). Later starts are fast.

---

## Quick start (internal-only API)

From the repo root:

```bash
docker compose build
docker compose up -d
```

Smoke test **from inside the Docker network** (no host port required):

```bash
docker compose --profile test run --rm curl-test
```

Another container on the same Compose project calls:

```http
POST http://agent:8787/generate
Content-Type: application/json

{"prompt":"Explain this API","tokens":"128"}
```

Response:

```json
{"output":"..."}
```

---

## Bind addresses (important)

Inside a container, **`127.0.0.1` is only the container itself**. Other containers cannot reach it.

| Service | Env / flag | Value in Docker |
|---------|------------|-----------------|
| **agent** | `ADDR` | `0.0.0.0:8787` (set in `docker-compose.yml`) |
| **llama-server** | `--host` | `0.0.0.0` (set in compose `command`) |

The repo default `ADDR=127.0.0.1:8787` is for local dev on the host, not for Docker.

---

## Exposing “internally” vs on the host

### Internal only (recommended)

`docker-compose.yml` uses **`expose:`** (documented ports for linked services) and **does not** publish to the host. Only containers on network **`inference`** can reach `agent:8787` and `llama:8080`.

Attach your app to the same network:

```yaml
services:
  my-app:
    image: my-app:latest
    networks:
      - inference

networks:
  inference:
    external: true
    name: localmodel_inference   # prefix from compose project name; check: docker network ls
```

Or run everything in one `docker-compose.yml` and set `LLM_URL=http://agent:8787`.

### Dev: publish agent to localhost

Add under `agent`:

```yaml
ports:
  - "127.0.0.1:8787:8787"
```

Then from the host:

```bash
curl -sS http://127.0.0.1:8787/generate \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"hi","tokens":"32"}'
```

Keep **`llama` unpublished** so only `agent` is the public surface.

---

## Configuration

Environment variables (see also `.env.example` and `config.example.yaml`):

| Variable | Compose default | Purpose |
|----------|-----------------|--------|
| `MODE` | `server` | Use `llama-server` instead of subprocess per request |
| `LLAMA_SERVER_URL` | `http://llama:8080` | Backend on Docker DNS name `llama` |
| `ADDR` | `0.0.0.0:8787` | Listen on all interfaces in the container |
| `USE_HISTORY` | `false` | Stateless API (no `history.json` per client) |
| `TOKENS` / `TEMP` | `512` / `0.2` | Defaults when omitted in JSON body |

Request body fields for `/generate`:

```json
{
  "prompt": "required",
  "tokens": "optional",
  "temp": "optional",
  "model": "optional path override"
}
```

Optional **`config.yaml`**: mount into the agent container and set `CONFIG_PATH=/app/config.yaml`.

Different GGUF file:

```bash
MODEL_FILE=qwen2.5-1.5b-instruct-q4_k_m.gguf docker compose up -d --build llama
```

---

## Build images manually

```bash
docker build -f docker/Dockerfile.llama-server -t localmodel-llama .
docker build -f docker/Dockerfile.agent -t localmodel-agent .
```

Run with a user-defined network:

```bash
docker network create inference

docker run -d --name llama --network inference \
  -v "$(pwd)/models:/models:ro" \
  localmodel-llama \
  -m /models/qwen2.5-0.5b-instruct-q4_k_m.gguf --host 0.0.0.0 --port 8080

docker run -d --name agent --network inference \
  -e MODE=server \
  -e LLAMA_SERVER_URL=http://llama:8080 \
  -e ADDR=0.0.0.0:8787 \
  -e USE_HISTORY=false \
  localmodel-agent serve
```

---

## Alternative: Ollama in Docker

If you prefer **Ollama** instead of llama.cpp GGUF + `llama-server`:

```yaml
services:
  ollama:
    image: ollama/ollama:latest
    volumes:
      - ollama-data:/root/.ollama
    expose:
      - "11434"
    networks:
      - inference

  # Extend cmd/local-include or a thin HTTP wrapper; point at:
  #   http://ollama:11434/v1
```

Pull a model after start:

```bash
docker compose exec ollama ollama pull qwen2.5:0.5b
```

Ollama is **not** wired to `POST /generate` in this repo today; you would call its OpenAI-compatible API or adapt `cmd/local-include`.

---

## Apple Silicon / GPU notes

- Docker Desktop on Mac runs **Linux** containers. **Metal/GPU is not available** inside typical Mac Docker builds; inference is **CPU** unless you use remote GPU or Linux + NVIDIA (`--gpus all`).
- Use **`platform: linux/arm64`** on M-series if you hit amd64 emulation slowness.
- For fast local dev on Mac, running **`llama-server` on the host** (Metal) and only containerizing **`agent`** is often faster than full in-container inference.

---

## Troubleshooting

| Symptom | Fix |
|---------|-----|
| Connection refused from another container | Set `ADDR=0.0.0.0:8787` and llama `--host 0.0.0.0` |
| `agent` up but errors on generate | Wait for `llama` to finish loading GGUF; check `docker compose logs llama` |
| Model not found | Ensure file exists under `./models/` and matches `MODEL_FILE` |
| Very slow responses | Expected on CPU in Docker; use host `llama-server` + GPU or smaller model |
| Build fails on embed | Image build must place Linux `bin/llama-cli` before `go build` (see `docker/Dockerfile.agent`) |

---

## Related docs

- [INSTALL-LOCAL.md](./INSTALL-LOCAL.md) — models, `llama-cli` vs `llama-server`, Ollama
- `make help` — local non-Docker workflows
