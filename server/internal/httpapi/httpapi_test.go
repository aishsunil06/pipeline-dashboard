package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aishsunil06/pipeline-dashboard/server/internal/store"
)

type fake struct {
	gotQuery store.Query
	gotID    int64
	err      error
}

func (f *fake) Meta(context.Context) (*store.Meta, error) {
	return &store.Meta{Masters: []string{"general"}, Statuses: []string{"new"}, Total: 3}, f.err
}
func (f *fake) Stats(context.Context) (*store.Stats, error) { return &store.Stats{}, f.err }
func (f *fake) Postings(_ context.Context, q store.Query) (*store.Page[store.PostingBrief], error) {
	f.gotQuery = q
	return &store.Page[store.PostingBrief]{Total: 0, Limit: q.Limit, Items: []store.PostingBrief{}}, f.err
}
func (f *fake) Posting(_ context.Context, id int64) (*store.PostingDetail, error) {
	f.gotID = id
	if f.err != nil {
		return nil, f.err
	}
	return &store.PostingDetail{}, nil
}

func (f *fake) Ping(context.Context) error { return f.err }

func serve(t *testing.T, f *fake, target string) *httptest.ResponseRecorder {
	t.Helper()
	srv := New(f, slog.New(slog.NewTextHandler(io.Discard, nil)))
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestMetaReturnsJSON(t *testing.T) {
	rec := serve(t, &fake{}, "/api/meta")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var m store.Meta
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if m.Total != 3 || len(m.Masters) != 1 {
		t.Errorf("meta = %+v", m)
	}
}

func TestPostingsParsesQuery(t *testing.T) {
	f := &fake{}
	serve(t, f, "/api/postings?master=ml&minScore=40&q=amazon&gatedOnly=1&sort=company&dir=asc&limit=7&offset=14")
	want := store.Query{Master: "ml", MinScore: 40, Text: "amazon", GatedOnly: true,
		Sort: "company", Dir: "asc", Limit: 7, Offset: 14}
	if f.gotQuery != want {
		t.Errorf("query = %+v, want %+v", f.gotQuery, want)
	}
}

func TestPostingsDefaultsAndClampsOffset(t *testing.T) {
	f := &fake{}
	serve(t, f, "/api/postings?offset=-5")
	if f.gotQuery.Limit != 50 {
		t.Errorf("limit = %d, want default 50", f.gotQuery.Limit)
	}
	if f.gotQuery.Offset != 0 {
		t.Errorf("offset = %d, want clamped to 0", f.gotQuery.Offset)
	}
}

func TestPostingNotFound(t *testing.T) {
	rec := serve(t, &fake{err: store.ErrNotFound}, "/api/postings/99")
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestPostingRejectsNonNumericID(t *testing.T) {
	// The {id} wildcard matches any single segment, so a bad id reaches the
	// handler and is rejected there as a bad request rather than a missing route.
	rec := serve(t, &fake{}, "/api/postings/abc")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestPostingPassesID(t *testing.T) {
	f := &fake{}
	if rec := serve(t, f, "/api/postings/4321"); rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if f.gotID != 4321 {
		t.Errorf("id = %d, want 4321", f.gotID)
	}
}

func TestHealthz(t *testing.T) {
	if rec := serve(t, &fake{}, "/healthz"); rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

func TestReadyzFailsWhenDatabaseIsDown(t *testing.T) {
	rec := serve(t, &fake{err: errors.New("no connection")}, "/readyz")
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", rec.Code)
	}
}

func TestMetricsCountsRequests(t *testing.T) {
	srv := New(&fake{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h := srv.Routes()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/meta", nil))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(rec.Body.String(), `pipeline_http_requests_total{method="GET",route="/api/meta",status="200"}`) {
		t.Error("metrics output is missing the /api/meta counter")
	}
}
