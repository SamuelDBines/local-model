package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

type apiServer struct {
	svc *Service
}

func newAPIServer(svc *Service) http.Handler {
	a := &apiServer{svc: svc}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", a.health)
	mux.HandleFunc("POST /v1/datasets", a.createDataset)
	mux.HandleFunc("GET /v1/datasets", a.listDatasets)
	mux.HandleFunc("POST /v1/datasets/{id}/ingest", a.ingest)
	mux.HandleFunc("POST /v1/search", a.search)
	mux.HandleFunc("POST /v1/query", a.query)
	mux.HandleFunc("POST /v1/embed", a.embed)
	return mux
}

func (a *apiServer) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *apiServer) createDataset(w http.ResponseWriter, r *http.Request) {
	var req createDatasetRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeErr(w, http.StatusBadRequest, "name is required")
		return
	}
	ds, err := a.svc.store.CreateDataset(r.Context(), req.Tenant, req.Name, req.Description)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ds)
}

func (a *apiServer) listDatasets(w http.ResponseWriter, r *http.Request) {
	tenant := r.URL.Query().Get("tenant")
	list, err := a.svc.store.ListDatasets(r.Context(), tenant)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []Dataset{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *apiServer) ingest(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tenant := r.URL.Query().Get("tenant")
	var req ingestRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.Documents) == 0 {
		writeErr(w, http.StatusBadRequest, "documents is required")
		return
	}
	n, err := a.svc.IngestDocuments(r.Context(), tenant, id, req.Documents)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"chunks_created": n})
}

func (a *apiServer) search(w http.ResponseWriter, r *http.Request) {
	var req searchRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.DatasetID == "" || strings.TrimSpace(req.Query) == "" {
		writeErr(w, http.StatusBadRequest, "dataset_id and query are required")
		return
	}
	out, err := a.svc.Search(r.Context(), req.Tenant, req.DatasetID, req.Query, req.TopK)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if out == nil {
		out = []ScoredChunk{}
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *apiServer) query(w http.ResponseWriter, r *http.Request) {
	var req queryRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.DatasetID == "" || strings.TrimSpace(req.Question) == "" {
		writeErr(w, http.StatusBadRequest, "dataset_id and question are required")
		return
	}
	out, err := a.svc.Query(r.Context(), req.Tenant, req.DatasetID, req.Question, req.TopK)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *apiServer) embed(w http.ResponseWriter, r *http.Request) {
	var req embedRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Text) == "" {
		writeErr(w, http.StatusBadRequest, "text is required")
		return
	}
	v, err := a.svc.llama.Embed(r.Context(), req.Text)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"embedding": v})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(dst); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, errorResponse{Error: msg})
}
