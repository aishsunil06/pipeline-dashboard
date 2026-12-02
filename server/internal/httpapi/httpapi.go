// Package httpapi exposes the store over the JSON routes the web app expects.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/aishsunil06/pipeline-dashboard/server/internal/store"
)

// Data is the slice of the store the HTTP layer needs. An interface rather than
// the concrete type so the handlers can be tested without a database.
type Data interface {
	Meta(ctx context.Context) (*store.Meta, error)
	Stats(ctx context.Context) (*store.Stats, error)
	Postings(ctx context.Context, q store.Query) (*store.Page[store.PostingBrief], error)
	Posting(ctx context.Context, id int64) (*store.PostingDetail, error)
	Ping(ctx context.Context) error
}

type Server struct {
	store Data
	log   *slog.Logger
}

func New(s Data, log *slog.Logger) *Server { return &Server{store: s, log: log} }

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/meta", observe("/api/meta", s.meta))
	mux.HandleFunc("GET /api/stats", observe("/api/stats", s.stats))
	mux.HandleFunc("GET /api/postings", observe("/api/postings", s.postings))
	mux.HandleFunc("GET /api/postings/{id}", observe("/api/postings/{id}", s.posting))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	// readyz additionally proves the database is reachable, so Kubernetes can
	// keep a pod out of the Service until it can actually answer.
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.Handle("GET /metrics", promhttp.Handler())
	return mux
}

func (s *Server) write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		s.log.Error("encode response", "err", err)
	}
}

func (s *Server) fail(w http.ResponseWriter, code int, err error) {
	if code >= 500 {
		s.log.Error("request failed", "err", err)
	}
	s.write(w, code, map[string]string{"error": http.StatusText(code)})
}

func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		s.fail(w, http.StatusServiceUnavailable, err)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ready"))
}

func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	m, err := s.store.Meta(r.Context())
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.write(w, http.StatusOK, m)
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.Stats(r.Context())
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.write(w, http.StatusOK, st)
}

func atoiOr(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}

func (s *Server) postings(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	q := store.Query{
		Master:    v.Get("master"),
		MinScore:  atoiOr(v.Get("minScore"), 0),
		Status:    v.Get("status"),
		Text:      v.Get("q"),
		GatedOnly: v.Get("gatedOnly") == "1" || v.Get("gatedOnly") == "true",
		Sort:      v.Get("sort"),
		Dir:       v.Get("dir"),
		Limit:     atoiOr(v.Get("limit"), 50),
		Offset:    atoiOr(v.Get("offset"), 0),
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	page, err := s.store.Postings(r.Context(), q)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.write(w, http.StatusOK, page)
}

func (s *Server) posting(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	d, err := s.store.Posting(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		s.fail(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.write(w, http.StatusOK, d)
}
