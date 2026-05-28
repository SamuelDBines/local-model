package main

import "time"

type Dataset struct {
	ID          string    `json:"id"`
	Tenant      string    `json:"tenant"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

type SourceType string

const (
	SourceTypeText SourceType = "text"
	SourceTypeFile SourceType = "file"
	SourceTypeURL  SourceType = "url"
	SourceTypeAPI  SourceType = "api"
)

type Document struct {
	ID         string    `json:"id"`
	DatasetID  string    `json:"dataset_id"`
	Title      string    `json:"title"`
	SourceType string    `json:"source_type"`
	Content    string    `json:"content"`
	CreatedAt  time.Time `json:"created_at"`
}

type Chunk struct {
	ID           string    `json:"id"`
	DatasetID    string    `json:"dataset_id"`
	DocumentID   string    `json:"document_id"`
	ChunkIndex   int       `json:"chunk_index"`
	Content      string    `json:"content"`
	Embedding    []float64 `json:"-"`
	MetadataJSON string    `json:"metadata_json,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

type ScoredChunk struct {
	Chunk Chunk   `json:"chunk"`
	Score float64 `json:"score"`
}

// --- HTTP API bodies ---

type createDatasetRequest struct {
	Tenant      string `json:"tenant"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type ingestDocumentInput struct {
	Title      string `json:"title"`
	Content    string `json:"content"`
	SourceType string `json:"source_type"`
}

type ingestRequest struct {
	Documents []ingestDocumentInput `json:"documents"`
}

type queryRequest struct {
	Tenant    string `json:"tenant"`
	DatasetID string `json:"dataset_id"`
	Question  string `json:"question"`
	TopK      int    `json:"top_k"`
}

type searchRequest struct {
	Tenant    string `json:"tenant"`
	DatasetID string `json:"dataset_id"`
	Query     string `json:"query"`
	TopK      int    `json:"top_k"`
}

type embedRequest struct {
	Text string `json:"text"`
}

type queryResponse struct {
	Answer  string        `json:"answer"`
	Sources []ScoredChunk `json:"sources"`
}

type errorResponse struct {
	Error string `json:"error"`
}
