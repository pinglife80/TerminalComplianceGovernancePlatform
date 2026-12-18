package httppull

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/tcgp/data-plane/internal/ingest"
)

type captureHandler struct {
	mu   sync.Mutex
	raws []ingest.RawEvent
}

func (h *captureHandler) Handle(_ context.Context, raw ingest.RawEvent) (ingest.Outcome, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.raws = append(h.raws, raw)
	return ingest.OutcomeEmitted, nil
}

func (h *captureHandler) payloads() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]string, len(h.raws))
	for index, raw := range h.raws {
		out[index] = string(raw.Payload)
	}
	return out
}

func newTestSource(t *testing.T, body string) (*Source, *captureHandler) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	handler := &captureHandler{}
	return &Source{ID: "pull-test", URL: server.URL, Handler: handler}, handler
}

func TestPullOnceJSONArray(t *testing.T) {
	source, handler := newTestSource(t, `[{"time":"2026-12-18T10:00:00Z","source":"dhcp"},{"time":"2026-12-18T10:00:01Z","source":"dhcp"}]`)
	count, err := source.PullOnce(context.Background())
	if err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	if count != 2 || len(handler.payloads()) != 2 {
		t.Fatalf("count = %d, payloads = %v", count, handler.payloads())
	}
	if raw := handler.raws[0]; raw.SourceID != "pull-test" || raw.SourceType != ingest.SourceTypeHTTPPull {
		t.Fatalf("unexpected raw event: %+v", raw)
	}
}

func TestPullOnceWrappedRecords(t *testing.T) {
	source, handler := newTestSource(t, `{"records":[{"time":"2026-12-18T10:00:00Z"},{"time":"2026-12-18T10:00:01Z"}]}`)
	count, err := source.PullOnce(context.Background())
	if err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	if count != 2 || len(handler.payloads()) != 2 {
		t.Fatalf("count = %d", count)
	}
}

func TestPullOnceNDJSON(t *testing.T) {
	source, handler := newTestSource(t, "{\"time\":\"2026-12-18T10:00:00Z\"}\n{\"time\":\"2026-12-18T10:00:01Z\"}\n")
	count, err := source.PullOnce(context.Background())
	if err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	if count != 2 || len(handler.payloads()) != 2 {
		t.Fatalf("count = %d, payloads = %v", count, handler.payloads())
	}
}

func TestPullOnceInvalidBodyBecomesSingleRawEvent(t *testing.T) {
	source, handler := newTestSource(t, "not-json")
	count, err := source.PullOnce(context.Background())
	if err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	if count != 1 || len(handler.payloads()) != 1 || handler.payloads()[0] != "not-json" {
		t.Fatalf("unexpected payloads: %v", handler.payloads())
	}
}

func TestPullOnceRejectsNonSuccessStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer server.Close()
	source := &Source{ID: "pull-test", URL: server.URL, Handler: &captureHandler{}}
	if _, err := source.PullOnce(context.Background()); err == nil {
		t.Fatal("expected error for 500 response")
	}
}

func TestValidateRejectsUnsupportedScheme(t *testing.T) {
	source := &Source{ID: "pull-test", URL: "ftp://example.test/events", Handler: &captureHandler{}}
	if err := source.Validate(); err == nil {
		t.Fatal("expected error for ftp scheme")
	}
}

func TestSplitRecordsSingleObject(t *testing.T) {
	records := splitRecords([]byte(`{"time":"2026-12-18T10:00:00Z"}`))
	if len(records) != 1 {
		t.Fatalf("len = %d, want 1", len(records))
	}
	if string(records[0]) != `{"time":"2026-12-18T10:00:00Z"}` {
		t.Fatalf("record = %s", records[0])
	}
}
