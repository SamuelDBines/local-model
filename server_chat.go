package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
)

func llamaServerURL() string {
	return strings.TrimRight(getenv("LLAMA_SERVER_URL", "http://127.0.0.1:8080"), "/")
}

func llamaServerModelID() string {
	return getenv("LLAMA_SERVER_MODEL", "local-model")
}

type chatCompletionAPIRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	MaxTokens   int       `json:"max_tokens"`
	Temperature float64   `json:"temperature"`
	Stream      bool      `json:"stream"`
}

type chatCompletionAPIResponse struct {
	Choices []struct {
		Message Message `json:"message"`
	} `json:"choices"`
}

func inferMaxTokens(req GenerateRequest) int {
	s := firstNonEmpty(req.Tokens, getenv("TOKENS", ""), "512")
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 512
	}
	return n
}

func inferTemperature(req GenerateRequest) float64 {
	s := firstNonEmpty(req.Temp, getenv("TEMP", ""), "0.2")
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0.2
	}
	return f
}

// runLlamaServerChat calls llama-server OpenAI-compatible POST /v1/chat/completions.
func runLlamaServerChat(messages []Message, req GenerateRequest, stream bool) (string, error) {
	url := llamaServerURL() + "/v1/chat/completions"

	body := chatCompletionAPIRequest{
		Model:       llamaServerModelID(),
		Messages:    messages,
		MaxTokens:   inferMaxTokens(req),
		Temperature: inferTemperature(req),
		Stream:      stream,
	}

	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}

	ctx, cancel := generationContext(context.Background())
	defer cancel()

	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	hreq.Header.Set("Content-Type", "application/json")

	if getenvBool("DEBUG", false) {
		fmt.Fprintf(os.Stderr, "[DEBUG] session=%s MODE=server POST %s\n", sessionID, url)
		fmt.Fprintf(os.Stderr, "[DEBUG] chat payload (stream=%v) messages=%d max_tokens=%d temp=%g\n", stream, len(messages), body.MaxTokens, body.Temperature)
	}

	client := &http.Client{Timeout: 0}

	resp, err := client.Do(hreq)
	if err != nil {
		return "", fmt.Errorf("llama-server request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		slurp, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		return "", fmt.Errorf("llama-server %s: %s — %s", resp.Status, url, strings.TrimSpace(string(slurp)))
	}

	if stream {
		return readChatCompletionStream(ctx, resp.Body)
	}

	var out chatCompletionAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("decode chat completion: %w", err)
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("llama-server returned no choices")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

func readChatCompletionStream(ctx context.Context, r io.Reader) (string, error) {
	sc := bufio.NewScanner(r)
	var acc strings.Builder

	// Large tokens in SSE lines
	sc.Buffer(make([]byte, 64*1024), 1024*1024)

	for sc.Scan() {
		if err := ctx.Err(); err != nil {
			return acc.String(), err
		}
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data: "))
		if payload == "[DONE]" {
			break
		}

		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		text := chunk.Choices[0].Delta.Content
		if text != "" {
			fmt.Print(text)
			acc.WriteString(text)
		}
	}
	if err := sc.Err(); err != nil {
		return acc.String(), err
	}
	return strings.TrimSpace(acc.String()), nil
}
