package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

func main() {
	// Set USE_LOCAL=false to call OpenAI instead of a local Ollama server.
	useLocal := os.Getenv("USE_LOCAL") != "false"

	var client openai.Client
	var modelName string

	if useLocal {
		// Ollama exposes an OpenAI-compatible API on port 11434.
		client = openai.NewClient(
			option.WithBaseURL("http://localhost:11434/v1"),
			option.WithAPIKey("ollama"), // required by the SDK; ignored by Ollama
		)
		modelName = getenvDefault("OLLAMA_MODEL", "qwen2.5:0.5b")
	} else {
		apiKey := os.Getenv("OPENAI_API_KEY")
		if apiKey == "" {
			log.Fatal("OPENAI_API_KEY is not set")
		}
		client = openai.NewClient(option.WithAPIKey(apiKey))
		modelName = getenvDefault("OPENAI_MODEL", "gpt-4o")
	}

	ctx := context.Background()

	chatCompletion, err := client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.UserMessage("Hello! Explain why I should use Golang for AI development."),
		},
		Model: modelName,
	})
	if err != nil {
		log.Fatal(err)
	}

	if len(chatCompletion.Choices) == 0 {
		log.Fatal("no choices in response")
	}

	fmt.Println("AI Response:")
	fmt.Println(chatCompletion.Choices[0].Message.Content)
}

func getenvDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
