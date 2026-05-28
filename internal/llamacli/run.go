package llamacli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// BuildLlamaArgs builds argv for llama-cli (CTX_SIZE optional; flags from env).
func BuildLlamaArgs(model, prompt, tokens, temp string) []string {
	args := []string{
		"-m", model,
		"-p", prompt,
		"-n", tokens,
	}
	if cs := strings.TrimSpace(Getenv("CTX_SIZE", "")); cs != "" && cs != "0" {
		args = append(args, "-c", cs)
	}
	args = append(args, "--temp", temp)
	if GetenvBool("SIMPLE_IO", true) {
		args = append(args, "--simple-io")
	}
	if GetenvBool("NO_DISPLAY_PROMPT", true) {
		args = append(args, "--no-display-prompt")
	}
	if GetenvBool("LOG_DISABLE", true) {
		args = append(args, "--log-disable")
	}
	return args
}

// GenerationContext returns a context with GENERATION_TIMEOUT_SECONDS (0 = no deadline; default 600).
func GenerationContext(parent context.Context) (context.Context, context.CancelFunc) {
	sec := GetenvInt("GENERATION_TIMEOUT_SECONDS", 600)
	if sec <= 0 {
		return context.WithCancel(parent)
	}
	return context.WithTimeout(parent, time.Duration(sec)*time.Second)
}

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

func debugPrintLlama(llamaPath, model string, args []string, sessionID string) {
	fmt.Fprintf(os.Stderr, "[DEBUG] session=%s\n", sessionID)
	fmt.Fprintf(os.Stderr, "[DEBUG] llama-cli=%s\n", llamaPath)
	fmt.Fprintf(os.Stderr, "[DEBUG] model=%s\n", model)
	sec := GetenvInt("GENERATION_TIMEOUT_SECONDS", 600)
	if sec <= 0 {
		fmt.Fprintf(os.Stderr, "[DEBUG] GENERATION_TIMEOUT_SECONDS=0 (no timer; subprocess runs until exit)\n")
	} else {
		fmt.Fprintf(os.Stderr, "[DEBUG] GENERATION_TIMEOUT_SECONDS=%ds (wall-clock for whole llama-cli: mmap weights + GPU init + tokens)\n", sec)
	}
	if cs := strings.TrimSpace(Getenv("CTX_SIZE", "")); cs == "" || cs == "0" {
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

// RunLlama runs embedded llama-cli: non-streaming collects stdout; streaming prints tokens and returns full text.
// sessionID is used only when DEBUG=true (e.g. "agent" or "single").
func RunLlama(prompt string, req GenerateRequest, stream bool, sessionID string) (string, error) {
	llamaPath, err := CachedLlamaPath()
	if err != nil {
		return "", err
	}

	model := FirstNonEmpty(
		req.Model,
		Getenv("MODEL_PATH", ""),
		"./models/qwen2.5-0.5b-instruct-q4_k_m.gguf",
	)

	tokens := FirstNonEmpty(
		req.Tokens,
		Getenv("TOKENS", ""),
		"512",
	)

	temp := FirstNonEmpty(
		req.Temp,
		Getenv("TEMP", ""),
		"0.2",
	)

	args := BuildLlamaArgs(model, prompt, tokens, temp)
	debug := GetenvBool("DEBUG", false)
	showNotice := GetenvBool("SHOW_LLAMA_START_NOTICE", true)
	if debug {
		debugPrintLlama(llamaPath, model, args, sessionID)
	} else if showNotice {
		fmt.Fprintln(os.Stderr, "[llama-cli] stderr: backend init (Metal/GPU lines first), then GGUF load — stdout is the completion only when the run finishes.")
	}

	ctx, cancel := GenerationContext(context.Background())
	defer cancel()

	cmd := exec.CommandContext(ctx, llamaPath, args...)

	stdinDev, err := os.Open(os.DevNull)
	if err != nil {
		return "", err
	}
	defer stdinDev.Close()
	cmd.Stdin = stdinDev

	var stderrBuf bytes.Buffer
	if debug || showNotice {
		cmd.Stderr = io.MultiWriter(&stderrBuf, os.Stderr)
	} else {
		cmd.Stderr = &stderrBuf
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
