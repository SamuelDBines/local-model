package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
)

type Document struct {
	Title   string
	Content string
}

type ScoredDocument struct {
	Document Document
	Score    float64
}

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRequest struct {
	Model       string        `json:"model"`
	Messages    []ChatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
}

type ChatResponse struct {
	Choices []struct {
		Message ChatMessage `json:"message"`
	} `json:"choices"`
}

func main() {
	ctx := context.Background()

	// This is your mini knowledge base.
	// Later this will come from SQLite.
	documents := []Document{
		{
			Title: "Damien Hirst Website",
			Content: "I built the Damien Hirst website from scratch. I worked on frontend architecture, backend integration, delivery, and production readiness.",
		},
		{
			Title: "Lead Developer Experience",
			Content: "I have worked as a lead developer in a large IBM environment. I helped guide technical decisions, reviewed work, supported delivery, and worked with product teams.",
		},
		{
			Title: "Contracting Experience",
			Content: "I have worked as a contractor delivering applications close to production readiness. I am comfortable with ambiguous requirements, fast delivery, and ownership.",
		},
		{
			Title: "Own Companies",
			Content: "I have run my own companies alongside working as a developer. This gave me experience with product thinking, client communication, business ownership, and delivery pressure.",
		},
		{
			Title: "AI Learning",
			Content: "I have been learning AI from the ground up, including local models, RAG systems, vector search, embeddings, and practical AI product architecture.",
		},
	}

	question := "Has he built anything from scratch?"

	relevantDocs := retrieveRelevantDocuments(question, documents, 3)

	contextText := buildContext(relevantDocs)

	prompt := fmt.Sprintf(`Portfolio context:
%s

User question:
%s`, contextText, question)

	answer, err := callLlama(ctx, "http://localhost:8080", "local-model", prompt)
	if err != nil {
		fmt.Println("Error calling llama.cpp:", err)
		return
	}

	fmt.Println("Question:")
	fmt.Println(question)

	fmt.Println("\nRelevant sources:")
	for _, doc := range relevantDocs {
		fmt.Printf("- %s, score %.3f\n", doc.Document.Title, doc.Score)
	}

	fmt.Println("\nAnswer:")
	fmt.Println(answer)
}

func retrieveRelevantDocuments(question string, documents []Document, limit int) []ScoredDocument {
	questionVector := simpleEmbedding(question)

	var scored []ScoredDocument

	for _, document := range documents {
		documentVector := simpleEmbedding(document.Title + " " + document.Content)
		score := cosineSimilarity(questionVector, documentVector)

		scored = append(scored, ScoredDocument{
			Document: document,
			Score:    score,
		})
	}

	sort.Slice(scored, func(i, j int) bool {
		return scored[i].Score > scored[j].Score
	})

	if len(scored) > limit {
		scored = scored[:limit]
	}

	return scored
}

func buildContext(scoredDocs []ScoredDocument) string {
	var builder strings.Builder

	for i, scored := range scoredDocs {
		builder.WriteString(fmt.Sprintf("Source %d: %s\n", i+1, scored.Document.Title))
		builder.WriteString(scored.Document.Content)
		builder.WriteString("\n\n")
	}

	return builder.String()
}

// This is NOT a real AI embedding.
// It is a tiny test embedding so you can understand the RAG flow.
// Later, replace this with llama.cpp /v1/embeddings or another embedding model.
func simpleEmbedding(text string) []float64 {
	keywords := []string{
		"built",
		"scratch",
		"frontend",
		"backend",
		"lead",
		"developer",
		"contractor",
		"delivery",
		"company",
		"ai",
		"model",
		"rag",
		"vector",
		"client",
		"product",
	}

	text = strings.ToLower(text)

	vector := make([]float64, len(keywords))

	for i, keyword := range keywords {
		vector[i] = float64(strings.Count(text, keyword))
	}

	return vector
}

func cosineSimilarity(a, b []float64) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}

	var dot float64
	var normA float64
	var normB float64

	for i := range a {
		dot += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}

	if normA == 0 || normB == 0 {
		return 0
	}

	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}

func callLlama(ctx context.Context, baseURL string, model string, userPrompt string) (string, error) {
	client := &http.Client{
		Timeout: 60 * time.Second,
	}

	reqBody := ChatRequest{
		Model:       model,
		Temperature: 0.2,
		Messages: []ChatMessage{
			{
				Role: "system",
				Content: `You are the AI portfolio assistant for a software engineer.

Only answer using the supplied portfolio context.
Do not invent dates, companies, achievements, clients, metrics, or technologies.

If the answer is not in the context, say:
"I don't have enough information about that from the portfolio data."

Keep answers clear, direct, and useful.`,
			},
			{
				Role:    "user",
				Content: userPrompt,
			},
		},
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		baseURL+"/v1/chat/completions",
		bytes.NewReader(jsonBody),
	)
	if err != nil {
		return "", err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer no-key")

	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode > 299 {
		return "", fmt.Errorf("llama.cpp returned status %d", res.StatusCode)
	}

	var parsed ChatResponse
	if err := json.NewDecoder(res.Body).Decode(&parsed); err != nil {
		return "", err
	}

	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("no choices returned from llama.cpp")
	}

	return parsed.Choices[0].Message.Content, nil
}