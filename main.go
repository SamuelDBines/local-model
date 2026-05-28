package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SamuelDBines/go-helpers/pkg/env"
	"github.com/SamuelDBines/localmodel/internal/appconfig"
)

//go:embed bin/llama-cli
var embedded embed.FS

var sessionID string

var (
	extractOnce        sync.Once
	llamaCLIResolved   string
	llamaCLIExtractErr error
)

func init() {
	cfgPath := os.Getenv("CONFIG_PATH")
	if cfgPath == "" {
		cfgPath = "config.yaml"
	}
	if err := appconfig.Load(cfgPath); err != nil {
		log.Fatal(err)
	}
	appconfig.ApplyAsEnvDefaults()
	loadDotEnv()

	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		sessionID = fmt.Sprintf("sess-%d", time.Now().UnixNano())
	} else {
		sessionID = "sess-" + hex.EncodeToString(b)
	}
}

type GenerateRequest struct {
	Prompt string `json:"prompt"`
	Tokens string `json:"tokens,omitempty"`
	Temp   string `json:"temp,omitempty"`
	Model  string `json:"model,omitempty"`
}

type GenerateResponse struct {
	Output string `json:"output"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type HistoryFile struct {
	Messages []Message `json:"messages"`
}

func main() {
	if err := validateInferenceMode(); err != nil {
		log.Fatal(err)
	}

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "serve":
			runServer()
			return
		case "chat":
			runChat()
			return
		case "smoke":
			runSmoke()
			return
		}
	}

	prompt := firstNonEmpty(
		getenv("PROMPT", ""),
		argPrompt(),
	)
	if prompt == "" {
		log.Fatal("PROMPT is required")
	}

	stream := getenvBool("STREAM", false)
	out, err := generate(prompt, GenerateRequest{}, stream)
	if err != nil {
		log.Fatal(err)
	}

	if !stream {
		fmt.Println(out)
	}
}

func runSmoke() {
	req := GenerateRequest{
		Tokens: "32",
		Temp:   "0",
	}
	stream := getenvBool("STREAM", false)
	out, err := inferSingleTurn("Say hello in one sentence.", req, stream)
	if err != nil {
		log.Fatal(err)
	}
	if !stream && strings.TrimSpace(out) != "" {
		fmt.Println(out)
	}
}

func runChat() {
	scanner := bufio.NewScanner(os.Stdin)

	fmt.Println("Local chat started.")
	fmt.Println("Commands: /exit, /quit, /clear")
	fmt.Println()

	// Default STREAM=true only for MODE=server (SSE tokens). For MODE=cli, default false so
	// we buffer stdout until the model loads — otherwise the user sees silence for minutes,
	// presses Enter thinking it hung, and each empty line redraws ">" (looks like a runaway prompt).
	stream := getenvBool("STREAM", inferenceMode() == "server")

	switch inferenceMode() {
	case "server":
		fmt.Printf("MODE=server — using llama-server at %s (keep it running; model stays loaded).\n", llamaServerURL())
	default:
		fmt.Println("MODE=cli — each reply runs embedded llama-cli (cold load is slow). Use MODE=server + llama-server for instant follow-ups.")
		fmt.Println("First reply may take a while; DEBUG=true prints llama-cli stderr. Empty Enter only redraws \">\"; wait or set STREAM=true to stream tokens.")
	}
	fmt.Println()

	for {
		fmt.Print("> ")

		if !scanner.Scan() {
			break
		}

		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}

		switch input {
		case "/exit", "/quit":
			fmt.Println("bye")
			return
		case "/clear":
			historyPath := getenv("HISTORY_PATH", "./history.json")
			_ = os.Remove(historyPath)
			fmt.Println("history cleared")
			continue
		}

		fmt.Println()

		out, err := generate(input, GenerateRequest{}, stream)
		if err != nil {
			fmt.Println("error:", err)
			continue
		}

		if !stream && strings.TrimSpace(out) != "" {
			fmt.Println(out)
		}

		fmt.Println()

		// Non-streaming generate() already persists the assistant turn; streaming returns before that save.
		if stream && getenvBool("USE_HISTORY", true) {
			if err := appendAssistantToHistory(out); err != nil {
				fmt.Println("history error:", err)
			}
		}

		fmt.Println()
	}

	if err := scanner.Err(); err != nil {
		fmt.Println("error:", err)
	}
}

func runServer() {
	mux := http.NewServeMux()

	mux.HandleFunc("/generate", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		maxBody := appconfig.Global().MaxRequestBodyBytes()
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)

		var req GenerateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		if strings.TrimSpace(req.Prompt) == "" {
			http.Error(w, "prompt is required", http.StatusBadRequest)
			return
		}

		modelPath := firstNonEmpty(
			req.Model,
			getenv("MODEL_PATH", ""),
			"./models/qwen2.5-0.5b-instruct-q4_k_m.gguf",
		)
		if err := appconfig.ValidateGenerateRequest(modelPath, req.Prompt, req.Tokens); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		// HTTP API always collects full output for JSON (streaming would go to server stdout).
		out, err := generate(req.Prompt, req, false)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(GenerateResponse{Output: out})
	})

	addr := getenv("ADDR", "127.0.0.1:8787")
	log.Printf("Listening on http://%s — MODE=%s", addr, inferenceMode())
	if inferenceMode() == "server" {
		log.Printf("POST /generate forwards to llama-server at %s", llamaServerURL())
	}
	log.Fatal(http.ListenAndServe(addr, mux))
}

func generate(prompt string, req GenerateRequest, stream bool) (string, error) {
	if !getenvBool("USE_HISTORY", true) {
		return inferSingleTurn(prompt, req, stream)
	}

	historyPath := getenv("HISTORY_PATH", "./history.json")
	maxHistory := getenvInt("MAX_HISTORY_MESSAGES", 12)

	history, err := loadHistory(historyPath)
	if err != nil {
		return "", err
	}

	history = append(history, Message{
		Role:    "user",
		Content: prompt,
	})

	history = trimHistory(history, maxHistory)

	if err := saveHistory(historyPath, history); err != nil {
		return "", err
	}

	switch inferenceMode() {
	case "server":
		msgs := historyToChatMessages(history)
		if stream {
			return runLlamaServerChat(msgs, req, true)
		}
		output, err := runLlamaServerChat(msgs, req, false)
		if err != nil {
			return "", err
		}
		history = append(history, Message{
			Role:    "assistant",
			Content: output,
		})
		history = trimHistory(history, maxHistory)
		if err := saveHistory(historyPath, history); err != nil {
			return "", err
		}
		return output, nil
	default:
		fullPrompt := renderPrompt(history)
		if stream {
			return runLlama(fullPrompt, req, true)
		}
		output, err := runLlama(fullPrompt, req, false)
		if err != nil {
			return "", err
		}
		history = append(history, Message{
			Role:    "assistant",
			Content: output,
		})
		history = trimHistory(history, maxHistory)
		if err := saveHistory(historyPath, history); err != nil {
			return "", err
		}
		return output, nil
	}
}

func validateInferenceMode() error {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("MODE")))
	if v == "" {
		return nil
	}
	switch v {
	case "cli", "server":
		return nil
	default:
		return fmt.Errorf("MODE must be cli or server (pick one), got %q", os.Getenv("MODE"))
	}
}

func inferenceMode() string {
	return strings.ToLower(strings.TrimSpace(getenv("MODE", "cli")))
}

func systemPrompt() string {
	return "You are a helpful local coding assistant. Answer clearly and concisely."
}

func historyToChatMessages(history []Message) []Message {
	out := make([]Message, 0, len(history)+1)
	out = append(out, Message{Role: "system", Content: systemPrompt()})
	for _, m := range history {
		switch m.Role {
		case "user", "assistant":
			out = append(out, Message{Role: m.Role, Content: m.Content})
		default:
			out = append(out, Message{Role: "user", Content: m.Content})
		}
	}
	return out
}

func inferSingleTurn(prompt string, req GenerateRequest, stream bool) (string, error) {
	switch inferenceMode() {
	case "server":
		msgs := []Message{
			{Role: "system", Content: systemPrompt()},
			{Role: "user", Content: prompt},
		}
		return runLlamaServerChat(msgs, req, stream)
	default:
		return runLlama(prompt, req, stream)
	}
}

func appendAssistantToHistory(output string) error {
	historyPath := getenv("HISTORY_PATH", "./history.json")
	maxHistory := getenvInt("MAX_HISTORY_MESSAGES", 12)

	history, err := loadHistory(historyPath)
	if err != nil {
		return err
	}

	history = append(history, Message{
		Role:    "assistant",
		Content: strings.TrimSpace(output),
	})

	history = trimHistory(history, maxHistory)

	return saveHistory(historyPath, history)
}

// buildLlamaArgs matches a minimal llama-cli invocation. CTX_SIZE is optional: if unset, -c is
// omitted (llama default) like the original wrapper — that often starts faster than forcing -c 4096.
func buildLlamaArgs(model, prompt, tokens, temp string) []string {
	args := []string{
		"-m", model,
		"-p", prompt,
		"-n", tokens,
	}
	if cs := strings.TrimSpace(getenv("CTX_SIZE", "")); cs != "" && cs != "0" {
		args = append(args, "-c", cs)
	}
	args = append(args, "--temp", temp)
	if getenvBool("SIMPLE_IO", true) {
		args = append(args, "--simple-io")
	}
	if getenvBool("NO_DISPLAY_PROMPT", true) {
		args = append(args, "--no-display-prompt")
	}
	if getenvBool("LOG_DISABLE", true) {
		args = append(args, "--log-disable")
	}
	return args
}

func loadDotEnv() {
	// Prefer .env next to cwd, then parents (e.g. running from ./dist), then next to the binary.
	if wd, err := os.Getwd(); err == nil {
		dir := wd
		for i := 0; i < 12; i++ {
			p := filepath.Join(dir, ".env")
			if _, err := os.Stat(p); err == nil {
				_ = env.Load(p)
				return
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), ".env")
		if _, err := os.Stat(p); err == nil {
			_ = env.Load(p)
			return
		}
	}
	_ = env.Load()
}

func debugPrintLlama(llamaPath, model string, args []string) {
	fmt.Fprintf(os.Stderr, "[DEBUG] session=%s\n", sessionID)
	fmt.Fprintf(os.Stderr, "[DEBUG] llama-cli=%s\n", llamaPath)
	fmt.Fprintf(os.Stderr, "[DEBUG] model=%s\n", model)
	sec := getenvInt("GENERATION_TIMEOUT_SECONDS", 600)
	if sec <= 0 {
		fmt.Fprintf(os.Stderr, "[DEBUG] GENERATION_TIMEOUT_SECONDS=0 (no timer; subprocess runs until exit)\n")
	} else {
		fmt.Fprintf(os.Stderr, "[DEBUG] GENERATION_TIMEOUT_SECONDS=%ds (wall-clock for whole llama-cli: mmap weights + GPU init + tokens)\n", sec)
	}
	if cs := strings.TrimSpace(getenv("CTX_SIZE", "")); cs == "" || cs == "0" {
		fmt.Fprintf(os.Stderr, "[DEBUG] CTX_SIZE unset → no -c flag (llama default)\n")
	} else {
		fmt.Fprintf(os.Stderr, "[DEBUG] CTX_SIZE=%s (KV cache budget via -c; does not skip reading GGUF weights from disk)\n", cs)
	}
	if fi, err := os.Stat(model); err != nil {
		fmt.Fprintf(os.Stderr, "[DEBUG] model exists=false err=%v\n", err)
	} else {
		fmt.Fprintf(os.Stderr, "[DEBUG] model exists=true size=%d\n", fi.Size())
	}
	fmt.Fprintf(os.Stderr, "[DEBUG] args=%q\n", args)
	argv := append([]string{llamaPath}, args...)
	q := make([]string, len(argv))
	for i, a := range argv {
		q[i] = strconv.Quote(a)
	}
	fmt.Fprintf(os.Stderr, "[DEBUG] executing: %s\n", strings.Join(q, " "))
}

func generationContext(parent context.Context) (context.Context, context.CancelFunc) {
	// Default 10m: first cold mmap + large CTX_SIZE often exceeds 120s on laptop disks.
	sec := getenvInt("GENERATION_TIMEOUT_SECONDS", 600)
	if sec <= 0 {
		return context.WithCancel(parent)
	}
	return context.WithTimeout(parent, time.Duration(sec)*time.Second)
}

// explainLlamaExit turns raw exec errors (e.g. "signal: killed") into actionable context.
func explainLlamaExit(ctx context.Context, err error, stderr string) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("GENERATION_TIMEOUT_SECONDS wall-clock limit hit while llama-cli was still running (Metal init is early; GGUF mmap/KV setup can take many minutes). Remedies: set GENERATION_TIMEOUT_SECONDS=0 for no limit, raise the value, lower or omit CTX_SIZE, or use MODE=server with llama-server: %w", ctx.Err())
		}
		return fmt.Errorf("generation cancelled: %w", ctx.Err())
	}
	s := err.Error()
	if strings.Contains(s, "signal: killed") || strings.Contains(s, "terminated") {
		return fmt.Errorf("llama-cli process was killed (SIGKILL): often GENERATION_TIMEOUT_SECONDS (default 600) expires during slow model load, or the OS OOM-killed the worker — raise timeout, set GENERATION_TIMEOUT_SECONDS=0 to disable, or use DEBUG=true to watch stderr; original error: %w; stderr: %s", err, stderr)
	}
	return fmt.Errorf("%w: %s", err, stderr)
}

func runLlama(prompt string, req GenerateRequest, stream bool) (string, error) {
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

	args := buildLlamaArgs(model, prompt, tokens, temp)
	debug := getenvBool("DEBUG", false)
	if debug {
		debugPrintLlama(llamaPath, model, args)
	}

	ctx, cancel := generationContext(context.Background())
	defer cancel()

	cmd := exec.CommandContext(ctx, llamaPath, args...)

	stdinDev, err := os.Open(os.DevNull)
	if err != nil {
		return "", err
	}
	defer stdinDev.Close()
	cmd.Stdin = stdinDev

	var stderrBuf bytes.Buffer
	// Tee llama-cpp stderr when DEBUG or SHOW_LLAMA_START_NOTICE (default): load logs go to the
	// terminal during long mmap/GPU init; buffer keeps a copy for error messages.
	teeStderr := debug || getenvBool("SHOW_LLAMA_START_NOTICE", true)
	if teeStderr {
		cmd.Stderr = io.MultiWriter(&stderrBuf, os.Stderr)
	} else {
		cmd.Stderr = &stderrBuf
	}

	if !debug && getenvBool("SHOW_LLAMA_START_NOTICE", true) {
		if stream {
			fmt.Fprintln(os.Stderr, "[agent] llama-cli: stderr = Metal/GPU init, then GGUF load, then inference; stdout streams tokens after weights are ready.")
		} else {
			fmt.Fprintln(os.Stderr, "[agent] llama-cli: stderr = Metal/GPU init, then GGUF load (Metal lines are not “done yet”); full reply on stdout at the end.")
		}
	}

	if stream {
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return "", err
		}

		if err := cmd.Start(); err != nil {
			return "", fmt.Errorf("%w: %s", err, stderrBuf.String())
		}

		var output bytes.Buffer
		reader := bufio.NewReader(stdout)

		for {
			chunk := make([]byte, 256)
			n, readErr := reader.Read(chunk)
			if n > 0 {
				text := string(chunk[:n])
				fmt.Print(text)
				output.WriteString(text)
			}
			if readErr != nil {
				if readErr == io.EOF {
					break
				}
				return output.String(), fmt.Errorf("%w: %s", readErr, stderrBuf.String())
			}
			// Some Readers return (0, nil); avoid a busy loop.
			if n == 0 {
				time.Sleep(5 * time.Millisecond)
			}
		}

		waitErr := cmd.Wait()
		if waitErr != nil {
			return output.String(), explainLlamaExit(ctx, waitErr, stderrBuf.String())
		}

		return strings.TrimSpace(output.String()), nil
	}

	var stdoutBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf

	if err := cmd.Run(); err != nil {
		return "", explainLlamaExit(ctx, err, stderrBuf.String())
	}

	return strings.TrimSpace(stdoutBuf.String()), nil
}

func renderPrompt(messages []Message) string {
	var b strings.Builder

	b.WriteString("You are a helpful local coding assistant. Answer clearly and concisely.\n\n")

	for _, msg := range messages {
		switch msg.Role {
		case "user":
			b.WriteString("User: ")
		case "assistant":
			b.WriteString("Assistant: ")
		default:
			b.WriteString("System: ")
		}

		b.WriteString(msg.Content)
		b.WriteString("\n\n")
	}

	b.WriteString("Assistant:")
	return b.String()
}

func loadHistory(path string) ([]Message, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return []Message{}, nil
	}
	if err != nil {
		return nil, err
	}

	var file HistoryFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}

	return file.Messages, nil
}

func saveHistory(path string, messages []Message) error {
	dir := filepath.Dir(path)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}

	data, err := json.MarshalIndent(HistoryFile{Messages: messages}, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}

func trimHistory(messages []Message, max int) []Message {
	if max <= 0 || len(messages) <= max {
		return messages
	}

	return messages[len(messages)-max:]
}

func extractLlamaCLI() (string, error) {
	extractOnce.Do(func() {
		data, err := embedded.ReadFile("bin/llama-cli")
		if err != nil {
			llamaCLIExtractErr = err
			return
		}

		dir, err := os.UserCacheDir()
		if err != nil {
			llamaCLIExtractErr = err
			return
		}

		targetDir := filepath.Join(dir, "ibm-prototype-engine", "bin")
		if err := os.MkdirAll(targetDir, 0755); err != nil {
			llamaCLIExtractErr = err
			return
		}

		target := filepath.Join(targetDir, "llama-cli")

		// Reuse existing cache if size matches — avoids rewriting tens of MB every chat turn.
		if fi, err := os.Stat(target); err == nil && fi.Size() == int64(len(data)) {
			llamaCLIResolved = target
			return
		}

		if err := os.WriteFile(target, data, 0755); err != nil {
			llamaCLIExtractErr = err
			return
		}
		llamaCLIResolved = target
	})
	return llamaCLIResolved, llamaCLIExtractErr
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

func getenvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}

	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}

	return n
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}

	return ""
}
