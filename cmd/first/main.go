package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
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

	prompt := getenv("PROMPT", "")
	if prompt == "" && len(os.Args) > 1 {
		prompt = os.Args[1]
	}
	if prompt == "" {
		prompt = "Write a tiny OpenAPI example"
	}

	out, err := generate(prompt, GenerateRequest{})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(out)
}

func runServer() {
	http.HandleFunc("/generate", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req GenerateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		if req.Prompt == "" {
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
	log.Fatal(http.ListenAndServe(addr, nil))
}

func generate(prompt string, req GenerateRequest) (string, error) {
	llamaPath, err := extractLlamaCLI()
	if err != nil {
		return "", err
	}

	model := req.Model
	if model == "" {
		model = getenv("MODEL_PATH", "./models/qwen2.5-0.5b-instruct-q4_k_m.gguf")
	}

	tokens := req.Tokens
	if tokens == "" {
		tokens = getenv("TOKENS", "512")
	}

	temp := req.Temp
	if temp == "" {
		temp = getenv("TEMP", "0.2")
	}

	cmd := exec.Command(
		llamaPath,
		"-m", model,
		"-p", prompt,
		"-n", tokens,
		"--temp", temp,
	)

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%w: %s", err, stderr.String())
	}

	return stdout.String(), nil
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

func getenv(key, fallback string) string {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	return v
}