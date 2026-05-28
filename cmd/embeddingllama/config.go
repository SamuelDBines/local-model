package main

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr         string
	DBPath           string
	LlamaBin         string
	ChatModelPath    string
	EmbedModelPath   string
	ChatPort         string
	EmbedPort        string
	ChatModelName    string
	EmbedModelName   string
	ChunkSize        int
	DefaultTopK      int
	StartupTimeout   time.Duration
	HTTPReadTimeout  time.Duration
	HTTPWriteTimeout time.Duration
}

func loadConfig() Config {
	return Config{
		HTTPAddr:         getenv("HTTP_ADDR", "0.0.0.0:8090"),
		DBPath:           getenv("DB_PATH", "./data/embeddingllama.db"),
		LlamaBin:         getenv("LLAMA_BIN", "./bin/llama-server"),
		ChatModelPath:    getenv("CHAT_MODEL_PATH", "./models/qwen2.5-0.5b-instruct-q4_k_m.gguf"),
		EmbedModelPath:   getenv("EMBED_MODEL_PATH", "./models/nomic-embed-text-v1.5.Q8_0.gguf"),
		ChatPort:         getenv("CHAT_PORT", "8081"),
		EmbedPort:        getenv("EMBED_PORT", "8082"),
		ChatModelName:    getenv("CHAT_MODEL_NAME", "local-chat"),
		EmbedModelName:   getenv("EMBED_MODEL_NAME", "local-embed"),
		ChunkSize:        getenvInt("CHUNK_SIZE", 800),
		DefaultTopK:      getenvInt("DEFAULT_TOP_K", 5),
		StartupTimeout:   time.Duration(getenvInt("STARTUP_TIMEOUT_SECONDS", 300)) * time.Second,
		HTTPReadTimeout:  time.Duration(getenvInt("HTTP_READ_TIMEOUT_SECONDS", 30)) * time.Second,
		HTTPWriteTimeout: time.Duration(getenvInt("HTTP_WRITE_TIMEOUT_SECONDS", 300)) * time.Second,
	}
}

func (c Config) chatBaseURL() string {
	return "http://127.0.0.1:" + c.ChatPort
}

func (c Config) embedBaseURL() string {
	return "http://127.0.0.1:" + c.EmbedPort
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
