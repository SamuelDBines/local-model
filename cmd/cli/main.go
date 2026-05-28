package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func main() {
	llamaPath, err := resolveLlamaCLI()
	if err != nil {
		fmt.Fprintf(os.Stderr, "llama-cli: %v\n", err)
		fmt.Fprintf(os.Stderr, "Set LLAMA_CLI to the binary path, or install llama-cli on PATH.\n")
		os.Exit(1)
	}

	model := strings.TrimSpace(os.Getenv("MODEL_PATH"))
	if model == "" {
		fmt.Fprintf(os.Stderr, "MODEL_PATH is required (path to .gguf)\n")
		os.Exit(1)
	}

	fmt.Println("Local chat (no history). Commands: /exit")
	fmt.Println()

	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("> ")
		if !scanner.Scan() {
			break
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if line == "/exit" || line == "/quit" {
			fmt.Println("bye")
			return
		}

		out, err := runLlama(llamaPath, model, line)
		if err != nil {
			fmt.Println("error:", err)
			continue
		}
		if out != "" {
			fmt.Println(out)
		}
		fmt.Println()
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "stdin: %v\n", err)
		os.Exit(1)
	}
}

func resolveLlamaCLI() (string, error) {
	if p := strings.TrimSpace(os.Getenv("LLAMA_CLI")); p != "" {
		return p, nil
	}
	return exec.LookPath("llama-cli")
}

func runLlama(llamaPath, model, prompt string) (string, error) {
	tokens := getenvDefault("TOKENS", "512")
	temp := getenvDefault("TEMP", "0.2")

	args := []string{
		"-m", model,
		"-p", prompt,
		"-n", tokens,
		"--temp", temp,
	}
	if cs := strings.TrimSpace(os.Getenv("CTX_SIZE")); cs != "" && cs != "0" {
		args = append(args, "-c", cs)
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

	stdinDev, err := os.Open(os.DevNull)
	if err != nil {
		return "", err
	}
	defer stdinDev.Close()
	cmd.Stdin = stdinDev

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	if getenvBool("SHOW_LLAMA_LOGS", false) {
		cmd.Stderr = os.Stderr
	} else {
		cmd.Stderr = &stderr
	}

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}

func getenvDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getenvBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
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
