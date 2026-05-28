package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

//go:embed data.sql
var schemaSQL string

var ErrNotFound = errors.New("not found")

type Store struct {
	db *sql.DB
}

func openStore(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path+"?_foreign_keys=on&_journal_mode=WAL")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite: single writer
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) migrate(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, schemaSQL)
	return err
}

func (s *Store) CreateDataset(ctx context.Context, tenant, name, description string) (Dataset, error) {
	tenant = normalizeTenant(tenant)
	id := uuid.NewString()
	now := time.Now().UTC()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO datasets (id, tenant, name, description, created_at) VALUES (?, ?, ?, ?, ?)`,
		id, tenant, name, description, now.Format(time.RFC3339),
	)
	if err != nil {
		return Dataset{}, err
	}
	return Dataset{ID: id, Tenant: tenant, Name: name, Description: description, CreatedAt: now}, nil
}

func (s *Store) ListDatasets(ctx context.Context, tenant string) ([]Dataset, error) {
	tenant = normalizeTenant(tenant)
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, tenant, name, description, created_at FROM datasets WHERE tenant = ? ORDER BY created_at DESC`,
		tenant,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Dataset
	for rows.Next() {
		var d Dataset
		var created string
		if err := rows.Scan(&d.ID, &d.Tenant, &d.Name, &d.Description, &created); err != nil {
			return nil, err
		}
		d.CreatedAt, _ = time.Parse(time.RFC3339, created)
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) GetDataset(ctx context.Context, tenant, id string) (Dataset, error) {
	tenant = normalizeTenant(tenant)
	var d Dataset
	var created string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, tenant, name, description, created_at FROM datasets WHERE id = ? AND tenant = ?`,
		id, tenant,
	).Scan(&d.ID, &d.Tenant, &d.Name, &d.Description, &created)
	if err != nil {
		if err == sql.ErrNoRows {
			return Dataset{}, ErrNotFound
		}
		return Dataset{}, err
	}
	d.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return d, nil
}

func (s *Store) InsertDocument(ctx context.Context, datasetID, title, sourceType, content string) (Document, error) {
	id := uuid.NewString()
	now := time.Now().UTC()
	if sourceType == "" {
		sourceType = string(SourceTypeAPI)
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO documents (id, dataset_id, title, source_type, content, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id, datasetID, title, sourceType, content, now.Format(time.RFC3339),
	)
	if err != nil {
		return Document{}, err
	}
	return Document{
		ID: id, DatasetID: datasetID, Title: title,
		SourceType: sourceType, Content: content, CreatedAt: now,
	}, nil
}

func (s *Store) InsertChunk(ctx context.Context, datasetID, documentID string, idx int, content string, embedding []float64) (Chunk, error) {
	id := uuid.NewString()
	now := time.Now().UTC()
	raw, err := json.Marshal(embedding)
	if err != nil {
		return Chunk{}, err
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO chunks (id, dataset_id, document_id, chunk_index, content, embedding_json, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, datasetID, documentID, idx, content, string(raw), now.Format(time.RFC3339),
	)
	if err != nil {
		return Chunk{}, err
	}
	return Chunk{
		ID: id, DatasetID: datasetID, DocumentID: documentID,
		ChunkIndex: idx, Content: content, Embedding: embedding, CreatedAt: now,
	}, nil
}

func (s *Store) ListChunks(ctx context.Context, datasetID string) ([]Chunk, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, dataset_id, document_id, chunk_index, content, embedding_json, metadata_json, created_at
		 FROM chunks WHERE dataset_id = ? ORDER BY document_id, chunk_index`,
		datasetID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Chunk
	for rows.Next() {
		var c Chunk
		var embJSON, metaJSON, created string
		if err := rows.Scan(&c.ID, &c.DatasetID, &c.DocumentID, &c.ChunkIndex, &c.Content, &embJSON, &metaJSON, &created); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(embJSON), &c.Embedding); err != nil {
			return nil, err
		}
		c.MetadataJSON = metaJSON
		c.CreatedAt, _ = time.Parse(time.RFC3339, created)
		out = append(out, c)
	}
	return out, rows.Err()
}

func normalizeTenant(tenant string) string {
	tenant = strings.TrimSpace(strings.ToLower(tenant))
	if tenant == "" {
		return "default"
	}
	return tenant
}

func chunkText(content string, maxChars int) []string {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil
	}
	if len(content) <= maxChars {
		return []string{content}
	}

	parts := strings.FieldsFunc(content, func(r rune) bool {
		return r == '\n'
	})

	var chunks []string
	var b strings.Builder
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if b.Len()+len(p)+1 > maxChars && b.Len() > 0 {
			chunks = append(chunks, strings.TrimSpace(b.String()))
			b.Reset()
		}
		if len(p) > maxChars {
			for i := 0; i < len(p); i += maxChars {
				end := i + maxChars
				if end > len(p) {
					end = len(p)
				}
				chunks = append(chunks, p[i:end])
			}
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(p)
	}
	if b.Len() > 0 {
		chunks = append(chunks, strings.TrimSpace(b.String()))
	}
	return chunks
}

func fmtStoreErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrNotFound) || err == sql.ErrNoRows {
		return ErrNotFound
	}
	return err
}
