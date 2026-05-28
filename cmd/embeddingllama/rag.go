package main

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
)

const defaultSystemPrompt = `You answer questions using only the supplied context.
If the answer is not in the context, say: "I don't have enough information in the dataset."
Be clear and concise. Do not invent facts.`

type Service struct {
	cfg    Config
	store  *Store
	llama  *llamaClients
}

func newService(cfg Config, store *Store, llama *llamaClients) *Service {
	return &Service{cfg: cfg, store: store, llama: llama}
}

func (s *Service) IngestDocuments(ctx context.Context, tenant, datasetID string, docs []ingestDocumentInput) (int, error) {
	if _, err := s.store.GetDataset(ctx, tenant, datasetID); err != nil {
		return 0, fmtStoreErr(err)
	}

	chunkCount := 0
	for _, in := range docs {
		if strings.TrimSpace(in.Content) == "" {
			continue
		}
		title := strings.TrimSpace(in.Title)
		if title == "" {
			title = "untitled"
		}
		doc, err := s.store.InsertDocument(ctx, datasetID, title, in.SourceType, in.Content)
		if err != nil {
			return chunkCount, err
		}
		parts := chunkText(doc.Title+"\n"+doc.Content, s.cfg.ChunkSize)
		for i, part := range parts {
			emb, err := s.llama.Embed(ctx, part)
			if err != nil {
				return chunkCount, fmt.Errorf("embed chunk: %w", err)
			}
			if _, err := s.store.InsertChunk(ctx, datasetID, doc.ID, i, part, emb); err != nil {
				return chunkCount, err
			}
			chunkCount++
		}
	}
	return chunkCount, nil
}

func (s *Service) Search(ctx context.Context, tenant, datasetID, query string, topK int) ([]ScoredChunk, error) {
	if topK <= 0 {
		topK = s.cfg.DefaultTopK
	}
	if _, err := s.store.GetDataset(ctx, tenant, datasetID); err != nil {
		return nil, fmtStoreErr(err)
	}
	qEmb, err := s.llama.Embed(ctx, query)
	if err != nil {
		return nil, err
	}
	chunks, err := s.store.ListChunks(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	return rankChunks(qEmb, chunks, topK), nil
}

func (s *Service) Query(ctx context.Context, tenant, datasetID, question string, topK int) (queryResponse, error) {
	sources, err := s.Search(ctx, tenant, datasetID, question, topK)
	if err != nil {
		return queryResponse{}, err
	}
	contextText := buildContext(sources)
	userPrompt := fmt.Sprintf("Context:\n%s\n\nQuestion:\n%s", contextText, question)
	answer, err := s.llama.Chat(ctx, defaultSystemPrompt, userPrompt)
	if err != nil {
		return queryResponse{}, err
	}
	return queryResponse{Answer: answer, Sources: sources}, nil
}

func rankChunks(queryEmb []float64, chunks []Chunk, topK int) []ScoredChunk {
	scored := make([]ScoredChunk, 0, len(chunks))
	for _, c := range chunks {
		scored = append(scored, ScoredChunk{
			Chunk: c,
			Score: cosineSimilarity(queryEmb, c.Embedding),
		})
	}
	sort.Slice(scored, func(i, j int) bool {
		return scored[i].Score > scored[j].Score
	})
	if len(scored) > topK {
		scored = scored[:topK]
	}
	return scored
}

func buildContext(sources []ScoredChunk) string {
	var b strings.Builder
	for i, s := range sources {
		fmt.Fprintf(&b, "Source %d (score %.3f):\n%s\n\n", i+1, s.Score, s.Chunk.Content)
	}
	return b.String()
}

func cosineSimilarity(a, b []float64) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, normA, normB float64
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
