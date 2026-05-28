package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed bin/llama-cli
var embedded embed.FS

type GenerateRequest struct {
	Prompt string `json:"prompt"`
	Tokens string `json:"tokens,omitempty"`
	Temp   string `json:"temp,omitempty"`
	Model  string `json:"model,omitempty"`
}

type GenerateResponse struct {
	Output string `json:"output"`
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		runServer()
		return
	}

	prompt := firstNonEmpty(
		getenv("PROMPT", ""),
		argPrompt(),
		"Write a tiny OpenAPI example",
	)

	out, err := generate(prompt, GenerateRequest{})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(out)
}

func runServer() {
	mux := http.NewServeMux()

	mux.HandleFunc("/generate", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req GenerateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		if strings.TrimSpace(req.Prompt) == "" {
			http.Error(w, "prompt is required", http.StatusBadRequest)
			return
		}

		out, err := generate(req.Prompt, req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(GenerateResponse{Output: out})
	})

	addr := getenv("ADDR", "127.0.0.1:8787")
	log.Println("Listening on http://" + addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func generate(prompt string, req GenerateRequest) (string, error) {
	llamaPath, err := extractLlamaCLI()
	if err != nil {
		return "", err
	}

	model := firstNonEmpty(
		req.Model,
		getenv("MODEL_PATH", ""),
		"./models/qwen2.5-0.5b-instruct-q4_k_m.gguf",
	)

	tokens := firstNonEmpty(
		req.Tokens,
		getenv("TOKENS", ""),
		"512",
	)

	temp := firstNonEmpty(
		req.Temp,
		getenv("TEMP", ""),
		"0.2",
	)

	args := []string{
		"-m", model,
		"-p", prompt,
		"-n", tokens,
		"--temp", temp,
	}

	if getenvBool("SIMPLE_IO", true) {
		args = append(args, "--simple-io")
	}

	if getenvBool("NO_DISPLAY_PROMPT", true) {
		args = append(args, "--no-display-prompt")
	}

	if getenvBool("LOG_DISABLE", true) {
		args = append(args, "--log-disable")
	}

	cmd := exec.Command(llamaPath, args...)

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	cmd.Stdout = &stdout

	if getenvBool("SHOW_LLAMA_LOGS", false) {
		cmd.Stderr = os.Stderr
	} else {
		cmd.Stderr = &stderr
	}

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%w: %s", err, stderr.String())
	}

	return strings.TrimSpace(stdout.String()), nil
}

func extractLlamaCLI() (string, error) {
	data, err := embedded.ReadFile("bin/llama-cli")
	if err != nil {
		return "", err
	}

	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}

	targetDir := filepath.Join(dir, "ibm-prototype-engine", "bin")
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return "", err
	}

	target := filepath.Join(targetDir, "llama-cli")

	if err := os.WriteFile(target, data, 0755); err != nil {
		return "", err
	}

	return target, nil
}

func argPrompt() string {
	if len(os.Args) <= 1 {
		return ""
	}

	return strings.Join(os.Args[1:], " ")
}
func getenv(key, fallback string) string {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	return v
}

func getenvBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}

	switch strings.ToLower(v) {
	case "1", "true", "yes", "y", "on":
		return true
	case "0", "false", "no", "n", "off":
		return false
	default:
		return fallback
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

var _ = io.Discard
