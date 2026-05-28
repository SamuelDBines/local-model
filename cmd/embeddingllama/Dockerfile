# Single container: chat + embedding llama-server + HTTP API + SQLite.
# Build from repo root:
#   docker build -f cmd/embeddingllama/Dockerfile -t embeddingllama .
# Run:
#   docker run --rm -p 8090:8090 \
#     -v "$(pwd)/models:/models:ro" \
#     -v embeddingllama-data:/data \
#     embeddingllama

FROM debian:bookworm-slim AS llama-build
RUN apt-get update && apt-get install -y --no-install-recommends \
    git ca-certificates cmake build-essential \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /src
RUN git clone --depth 1 https://github.com/ggml-org/llama.cpp .
COPY cmd/embeddingllama/docker-build-llama.sh /docker-build-llama.sh
RUN chmod +x /docker-build-llama.sh && /docker-build-llama.sh

FROM golang:1.26-bookworm AS go-build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /embeddingllama ./cmd/embeddingllama

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates libgomp1 \
    && rm -rf /var/lib/apt/lists/*

COPY --from=llama-build /src/build/bin/llama-server /usr/local/bin/llama-server
COPY --from=go-build /embeddingllama /usr/local/bin/embeddingllama

ENV HTTP_ADDR=0.0.0.0:8090 \
    DB_PATH=/data/embeddingllama.db \
    LLAMA_BIN=/usr/local/bin/llama-server \
    CHAT_MODEL_PATH=/models/qwen2.5-0.5b-instruct-q4_k_m.gguf \
    EMBED_MODEL_PATH=/models/nomic-embed-text-v1.5.Q8_0.gguf \
    CHAT_PORT=8081 \
    EMBED_PORT=8082 \
    STARTUP_TIMEOUT_SECONDS=600

VOLUME ["/data", "/models"]
EXPOSE 8090

ENTRYPOINT ["/usr/local/bin/embeddingllama"]
