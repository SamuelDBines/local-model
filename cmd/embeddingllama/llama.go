package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"time"
)

type llamaClients struct {
	cfg    Config
	client *http.Client
}

func newLlamaClients(cfg Config) *llamaClients {
	return &llamaClients{
		cfg: cfg,
		client: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

func startLlamaServers(ctx context.Context, cfg Config) error {
	go func() {
		_ = runServer(ctx, "chat", cfg.LlamaBin,
			"-m", cfg.ChatModelPath,
			"--host", "127.0.0.1",
			"--port", cfg.ChatPort,
		)
	}()
	go func() {
		_ = runServer(ctx, "embed", cfg.LlamaBin,
			"-m", cfg.EmbedModelPath,
			"--embedding",
			"--pooling", "mean",
			"--host", "127.0.0.1",
			"--port", cfg.EmbedPort,
		)
	}()
	return nil
}

func waitForLlamaReady(ctx context.Context, cfg Config) error {
	if err := waitForServer(ctx, "chat", cfg.chatBaseURL()+"/v1/models", cfg.StartupTimeout); err != nil {
		return err
	}
	return waitForServer(ctx, "embed", cfg.embedBaseURL()+"/v1/models", cfg.StartupTimeout)
}

func (l *llamaClients) Embed(ctx context.Context, text string) ([]float64, error) {
	body, _ := json.Marshal(map[string]string{
		"model": l.cfg.EmbedModelName,
		"input": text,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.cfg.embedBaseURL()+"/v1/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer no-key")

	res, err := l.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return nil, fmt.Errorf("embed status %d: %s", res.StatusCode, string(b))
	}

	var parsed struct {
		Data []struct {
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	if len(parsed.Data) == 0 {
		return nil, fmt.Errorf("no embedding returned")
	}
	return parsed.Data[0].Embedding, nil
}

func (l *llamaClients) Chat(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"model":       l.cfg.ChatModelName,
		"temperature": 0.2,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.cfg.chatBaseURL()+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer no-key")

	res, err := l.client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return "", fmt.Errorf("chat status %d: %s", res.StatusCode, string(b))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(res.Body).Decode(&parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("no chat choice returned")
	}
	return parsed.Choices[0].Message.Content, nil
}

func waitForServer(ctx context.Context, name, url string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	client := &http.Client{Timeout: 2 * time.Second}
	for {
		if time.Now().After(deadline) {
			return fmt.Errorf("%s not ready before timeout", name)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err == nil {
			res, err := client.Do(req)
			if err == nil {
				res.Body.Close()
				if res.StatusCode >= 200 && res.StatusCode < 500 {
					return nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func runServer(ctx context.Context, name, command string, args ...string) error {
	cmd := exec.CommandContext(ctx, command, args...)
	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		return err
	}
	go streamOutput(name, stdout)
	go streamOutput(name, stderr)
	err := cmd.Wait()
	if ctx.Err() != nil {
		return nil
	}
	return err
}

func streamOutput(name string, pipe io.Reader) {
	sc := bufio.NewScanner(pipe)
	for sc.Scan() {
		fmt.Printf("[%s] %s\n", name, sc.Text())
	}
}
