package appconfig

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config holds optional defaults (YAML). Precedence: process env > .env > YAML > code fallbacks.
type Config struct {
	ModelPath        string `yaml:"model_path"`
	ListenAddr       string `yaml:"listen_addr"`
	Mode             string `yaml:"mode"`
	LLamaServerURL   string `yaml:"llama_server_url"`
	LLamaServerModel string `yaml:"llama_server_model"`
	Tokens           string `yaml:"tokens"`
	Temp             string `yaml:"temp"`
	CtxSize          string `yaml:"ctx_size"`
	// Pointer so YAML can set 0 = unlimited (omit key to leave env default from binary).
	GenerationTimeoutSeconds *int     `yaml:"generation_timeout_seconds"`
	HTTPMaxBodyBytes         int64    `yaml:"max_request_body_bytes"`
	MaxPromptChars           int      `yaml:"max_prompt_chars"`
	MaxTokensRequest         int      `yaml:"max_tokens_request"`
	ModelPathAllowlist       []string `yaml:"model_path_allowlist"`
}

var global *Config

// Load reads path if it exists; missing file is OK (zero config).
func Load(path string) error {
	if path == "" {
		path = os.Getenv("CONFIG_PATH")
	}
	if path == "" {
		path = "config.yaml"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			global = &Config{}
			return nil
		}
		return fmt.Errorf("read config %s: %w", path, err)
	}
	var c Config
	if err := yaml.Unmarshal(data, &c); err != nil {
		return fmt.Errorf("parse yaml %s: %w", path, err)
	}
	global = &c
	return nil
}

// ApplyAsEnvDefaults sets os.Getenv keys only when not already set (YAML is lowest precedence among files).
func ApplyAsEnvDefaults() {
	if global == nil {
		return
	}
	set := func(key, val string) {
		if strings.TrimSpace(val) == "" {
			return
		}
		if _, ok := os.LookupEnv(key); ok {
			return
		}
		_ = os.Setenv(key, val)
	}
	set("MODEL_PATH", global.ModelPath)
	set("ADDR", global.ListenAddr)
	set("MODE", global.Mode)
	set("LLAMA_SERVER_URL", global.LLamaServerURL)
	set("LLAMA_SERVER_MODEL", global.LLamaServerModel)
	set("TOKENS", global.Tokens)
	set("TEMP", global.Temp)
	set("CTX_SIZE", global.CtxSize)
	if global.GenerationTimeoutSeconds != nil {
		set("GENERATION_TIMEOUT_SECONDS", strconv.Itoa(*global.GenerationTimeoutSeconds))
	}
}

// Global returns the loaded config (never nil after Load).
func Global() *Config {
	if global == nil {
		return &Config{}
	}
	return global
}

// MaxRequestBodyBytes returns limit for HTTP body; 0 means default 1 MiB.
func (c *Config) MaxRequestBodyBytes() int64 {
	if c.HTTPMaxBodyBytes > 0 {
		return c.HTTPMaxBodyBytes
	}
	return 1 << 20
}

// ValidateGenerateRequest enforces policy for HTTP /generate (model path, prompt size, tokens).
func ValidateGenerateRequest(modelPath, prompt, tokensStr string) error {
	c := Global()
	if c.MaxPromptChars > 0 && len(prompt) > c.MaxPromptChars {
		return fmt.Errorf("prompt exceeds max_prompt_chars (%d)", c.MaxPromptChars)
	}
	if c.MaxTokensRequest > 0 && strings.TrimSpace(tokensStr) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(tokensStr))
		if err != nil {
			return fmt.Errorf("invalid tokens: %w", err)
		}
		if n > c.MaxTokensRequest {
			return fmt.Errorf("tokens exceeds max_tokens_request (%d)", c.MaxTokensRequest)
		}
	}
	if len(c.ModelPathAllowlist) == 0 {
		return nil
	}
	if strings.TrimSpace(modelPath) == "" {
		return nil
	}
	clean := filepath.Clean(modelPath)
	for _, prefix := range c.ModelPathAllowlist {
		p := filepath.Clean(prefix)
		if p == "." || p == "" {
			continue
		}
		if clean == p || strings.HasPrefix(clean+string(filepath.Separator), p+string(filepath.Separator)) {
			return nil
		}
	}
	return fmt.Errorf("model path %q is not under allowed prefixes %v", modelPath, c.ModelPathAllowlist)
}
