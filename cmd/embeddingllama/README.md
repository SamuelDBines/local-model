# embeddingllama

Single-process service (one container) that runs:

1. **Chat** `llama-server` (port 8081)
2. **Embedding** `llama-server` (port 8082, `--embedding`)
3. **HTTP API** (port 8090) — ingest datasets from external APIs, search, RAG query
4. **SQLite** — created on first run at `DB_PATH`

Tenants isolate datasets (e.g. `samuelbines`, `bishopcotech`).

## Models

Mount two GGUF files under `/models`:

| Env | Default |
|-----|---------|
| `CHAT_MODEL_PATH` | `./models/qwen2.5-0.5b-instruct-q4_k_m.gguf` |
| `EMBED_MODEL_PATH` | `./models/nomic-embed-text-v1.5.Q8_0.gguf` |

## Local run

```bash
make llama   # bin/llama-server
go run ./cmd/embeddingllama
```

## Docker

### Build locally

From the **repo root** (first build compiles llama.cpp — can take several minutes):

```bash
docker build -f cmd/embeddingllama/Dockerfile -t embeddingllama .
```

Or use the helper script:

```bash
chmod +x scripts/docker-ragserver.sh
./scripts/docker-ragserver.sh
```

### Run

```bash
docker run --rm -p 8090:8090 \
  -v "$(pwd)/models:/models:ro" \
  -v embeddingllama-data:/data \
  embeddingllama
```

### Push to GitHub Container Registry (`ghcr.io`)

Image name: **`ghcr.io/samueldbines/ragserver`**

1. **Create a GitHub PAT** with `write:packages` (Settings → Developer settings → Personal access tokens).

2. **Log in to GHCR:**

```bash
export GITHUB_TOKEN=ghp_your_token_here
echo "$GITHUB_TOKEN" | docker login ghcr.io -u samueldbines --password-stdin
```

3. **Build and push:**

```bash
./scripts/docker-ragserver.sh push
```

With a version tag:

```bash
TAG=v0.1.0 ./scripts/docker-ragserver.sh push
```

That pushes `ghcr.io/samueldbines/ragserver:v0.1.0` and also updates `:latest`.

4. **Pull on another machine:**

```bash
docker pull ghcr.io/samueldbines/ragserver:latest
docker run --rm -p 8090:8090 \
  -v /path/to/models:/models:ro \
  -v ragserver-data:/data \
  ghcr.io/samueldbines/ragserver:latest
```

**Apple Silicon → Linux server:** build for amd64 before push:

```bash
PLATFORM=linux/amd64 TAG=v0.1.0 ./scripts/docker-ragserver.sh push
```

**Build fails on arm64 with `vfmaq_f16` / target specific option mismatch:**  
The Dockerfile sets `-march=armv8.2-a+fp16` for aarch64. Rebuild after pulling latest. Or use `PLATFORM=linux/amd64` above.

**Make the package public (optional):** GitHub → Your profile → Packages → `ragserver` → Package settings → Change visibility.

Override image name:

```bash
IMAGE_NAME=samueldbines/ragserver REGISTRY=ghcr.io ./scripts/docker-ragserver.sh push
```

### Kubernetes

Deploy on a cluster: **[KUBERNETES-RAGSERVER.md](../../KUBERNETES-RAGSERVER.md)** — manifests in `k8s/ragserver/`.

```bash
kubectl apply -k k8s/ragserver/
kubectl apply -f k8s/ragserver/job-download-models.yaml
```


## API

| Method | Path | Description |
|--------|------|-------------|
| GET | `/health` | Liveness |
| POST | `/v1/datasets` | Create dataset |
| GET | `/v1/datasets?tenant=samuelbines` | List datasets |
| POST | `/v1/datasets/{id}/ingest?tenant=samuelbines` | Ingest documents (embed + store) |
| POST | `/v1/search` | Vector search |
| POST | `/v1/query` | RAG answer |
| POST | `/v1/embed` | Raw embedding |

### Create dataset (tenant: samuelbines)

```bash
curl -sS -X POST http://127.0.0.1:8090/v1/datasets \
  -H 'Content-Type: application/json' \
  -d '{"tenant":"samuelbines","name":"portfolio","description":"CV and projects"}'
```

### Ingest from external API

```bash
curl -sS -X POST 'http://127.0.0.1:8090/v1/datasets/{DATASET_ID}/ingest?tenant=samuelbines' \
  -H 'Content-Type: application/json' \
  -d '{
    "documents": [
      {"title":"Project A","content":"Built X from scratch...","source_type":"api"}
    ]
  }'
```

### Query

```bash
curl -sS -X POST http://127.0.0.1:8090/v1/query \
  -H 'Content-Type: application/json' \
  -d '{
    "tenant":"bishopcotech",
    "dataset_id":"...",
    "question":"What services do you offer?",
    "top_k": 5
  }'
```

## Environment

| Variable | Default |
|----------|---------|
| `HTTP_ADDR` | `0.0.0.0:8090` |
| `DB_PATH` | `./data/embeddingllama.db` |
| `LLAMA_BIN` | `./bin/llama-server` |
| `CHUNK_SIZE` | `800` |
| `DEFAULT_TOP_K` | `5` |
| `STARTUP_TIMEOUT_SECONDS` | `300` |
