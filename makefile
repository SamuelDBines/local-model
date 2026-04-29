APP_NAME := agent

MODEL ?= qwen2.5-0.5b-instruct-q4_k_m.gguf
MODEL_PATH := ./models/$(MODEL)

GO := go

.PHONY: help
help:
	@echo "Targets:"
	@echo "  make setup          Build llama.cpp + download default model"
	@echo "  make llama          Build llama.cpp"
	@echo "  make model          Download model"
	@echo "  make run            Run locally"
	@echo "  make agent          Build and run interactive chat (dist/agent chat)"
	@echo "  make build          Build binary"
	@echo "  make clean          Remove build artifacts"
	@echo ""
	@echo "MODE=cli (default) uses embedded llama-cli per request; MODE=server uses LLAMA_SERVER_URL (start llama-server first)."
	@echo ""
	@echo "Examples:"
	@echo '  MODE=cli  USE_HISTORY=false TOKENS=32 TEMP=0 DEBUG=true STREAM=true $(GO) run . smoke'
	@echo '  MODE=server LLAMA_SERVER_URL=http://127.0.0.1:8080 STREAM=true $(GO) run . chat'
	@echo '  TOKENS=128 CTX_SIZE=4096 MAX_HISTORY_MESSAGES=6 STREAM=true $(GO) run . chat'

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
build:
	mkdir -p dist
	$(GO) build -o dist/$(APP_NAME) .

.PHONY: clean
clean:
	rm -rf dist
	rm -rf .cache