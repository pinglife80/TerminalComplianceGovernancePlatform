package datasource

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
	mu     sync.Mutex
	events []ingest.RawEvent
	err    error
}

func (h *captureHandler) Handle(_ context.Context, raw ingest.RawEvent) (ingest.Outcome, error) {
	h.mu.Lock()
	h.events = append(h.events, raw)
	err := h.err
	h.mu.Unlock()
	if err != nil {
		return ingest.OutcomeDropped, err
	}
	return ingest.OutcomeEmitted, nil
}

func TestHTTPRunnerFeedsRecordsIntoPipeline(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"events":[{"event_id":"e1","event":{"type":"test"}},{"event_id":"e2","event":{"type":"test"}}]}`)
	}))
	defer server.Close()
	handler := &captureHandler{}
	runner := NewHTTPRunner(server.Client())
	runner.handler = handler
	result := runner.Execute(context.Background(), Datasource{
		SourceID: "src-pull", Mode: ModePull, Endpoint: server.URL + "/events",
	}, CollectionTask{TaskID: "task-1"})
	if result.ErrorCode != "" || result.EventsIngested != 2 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(handler.events) != 2 {
		t.Fatalf("pipeline handled %d events, want 2", len(handler.events))
	}
	for _, raw := range handler.events {
		if raw.SourceID != "src-pull" || raw.SourceType != ingest.SourceTypeHTTPPull || raw.EventID == "" {
			t.Fatalf("unexpected raw event: %+v", raw)
		}
	}
}

// G2-03 / FR-ING-04：重复记录稳定 EventID（供检测/管线幂等去重）；管线失败返回明确错误码并保留已处理计数。
func TestHTTPRunnerStableEventIDAndPipelineFailure_G2_03(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"events":[{"event_id":"dup","value":"same"},{"event_id":"dup","value":"same"}]}`)
	}))
	defer server.Close()
	handler := &captureHandler{}
	runner := NewHTTPRunner(server.Client())
	runner.handler = handler
	result := runner.Execute(context.Background(), Datasource{
		SourceID: "src-pull", Mode: ModePull, Endpoint: server.URL + "/events",
	}, CollectionTask{TaskID: "task-dup"})
	if result.ErrorCode != "" || result.EventsIngested != 2 || len(handler.events) != 2 {
		t.Fatalf("duplicate payload result=%+v events=%d", result, len(handler.events))
	}
	if handler.events[0].EventID != handler.events[1].EventID {
		t.Fatalf("duplicate payload must produce stable event id: %q vs %q",
			handler.events[0].EventID, handler.events[1].EventID)
	}

	handler.err = io.ErrUnexpectedEOF
	result = runner.Execute(context.Background(), Datasource{
		SourceID: "src-pull", Mode: ModePull, Endpoint: server.URL + "/events",
	}, CollectionTask{TaskID: "task-fail"})
	if result.ErrorCode != "INGEST_PIPELINE_ERROR" || result.EventsIngested != 0 ||
		result.ErrorMessage == "" {
		t.Fatalf("pipeline failure result=%+v want INGEST_PIPELINE_ERROR", result)
	}
}
