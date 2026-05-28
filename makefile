APP_NAME := agent

MODEL ?= qwen2.5-0.5b-instruct-q4_k_m.gguf
MODEL_PATH := ./models/$(MODEL)

GO := go
STAGED_LLAMA := internal/llamacli/bin/llama-cli

# Embedded by internal/llamacli — run `make llama` first to create bin/llama-cli
$(STAGED_LLAMA): bin/llama-cli
	mkdir -p $(dir $(STAGED_LLAMA))
	cp -f bin/llama-cli $(STAGED_LLAMA)

bin/llama-cli:
	@echo "Missing bin/llama-cli. Run: make llama" && exit 1

.PHONY: help
help:
	@echo "Targets:"
	@echo "  make setup          Build llama.cpp + download default model"
	@echo "  make llama          Build llama.cpp"
	@echo "  make model          Download model"
	@echo "  make run            Run locally"
	@echo "  make agent          Build and run interactive chat (dist/agent chat)"
	@echo "  make build          Build dist/agent (requires: make llama once)"
	@echo "  make single         Build dist/single — old one-shot + /generate, same .env/llama as agent"
	@echo "  make clean          Remove build artifacts"
	@echo ""
	@echo "Minimal local API tests (pick one):"
	@echo "  Option A — llama-server only (fast, model stays loaded):"
	@echo "    ./bin/llama-server -m ./models/<model>.gguf --port 8080"
	@echo "    curl -sS http://127.0.0.1:8080/v1/chat/completions -H 'Content-Type: application/json' -d '{\"model\":\"local\",\"messages\":[{\"role\":\"user\",\"content\":\"hi\"}],\"max_tokens\":32}'"
	@echo "  Option B — this repo wraps inference (POST /generate):"
	@echo "    make build && ./dist/agent serve"
	@echo "    curl -sS http://127.0.0.1:8787/generate -H 'Content-Type: application/json' -d '{\"prompt\":\"hi\",\"tokens\":\"32\"}'"
	@echo "  Optional YAML: cp config.example.yaml config.yaml (precedence: shell env > .env > config.yaml)"
	@echo "  Docker internal API: see DOCKER.md (docker compose up)"
	@echo "  llama.cpp full guide: see LLAMA-CPP.md"
	@echo "  Kubernetes: see KUBERNETES.md"
	@echo "  Kubernetes ragserver: see KUBERNETES-RAGSERVER.md (k8s/ragserver/)"
	@echo ""
	@echo "Examples:"
	@echo '  MODE=cli  USE_HISTORY=false TOKENS=32 TEMP=0 DEBUG=true STREAM=true $(GO) run . smoke'
	@echo '  MODE=server LLAMA_SERVER_URL=http://127.0.0.1:8080 STREAM=true $(GO) run . chat'
	@echo '  TOKENS=128 CTX_SIZE=4096 MAX_HISTORY_MESSAGES=6 $(GO) run . chat'

.PHONY: setup
setup: llama model

.PHONY: llama
llama:
	./scripts/build-llama.sh

.PHONY: model
model:
	MODEL=$(MODEL) ./scripts/download-model.sh


.PHONY: agent
agent: build
	./dist/$(APP_NAME) chat

.PHONY: run
run:
	MODEL_PATH=$(MODEL_PATH) $(GO) run .

.PHONY: build
build: $(STAGED_LLAMA)
	mkdir -p dist
	$(GO) build -o dist/$(APP_NAME) .

.PHONY: single
single: $(STAGED_LLAMA)
	mkdir -p dist
	$(GO) build -o dist/single ./cmd/single

.PHONY: clean
clean:
	rm -rf dist
	rm -rf .cache
	rm -f $(STAGED_LLAMA)