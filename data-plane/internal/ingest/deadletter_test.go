package ingest

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMemoryDeadLetterQueueTruncatesSample(t *testing.T) {
	queue := NewMemoryDeadLetterQueue(2, 4)
	queue.Add(DeadLetter{EventID: "e1", RawSample: "123456"})

	items := queue.List()
	if len(items) != 1 {
		t.Fatalf("len = %d, want 1", len(items))
	}
	if items[0].RawSample != "1234" || !items[0].Truncated {
		t.Fatalf("unexpected sample: %+v", items[0])
	}
}

func TestMemoryDeadLetterQueueKeepsNewest(t *testing.T) {
	queue := NewMemoryDeadLetterQueue(2, 16)
	queue.Add(DeadLetter{EventID: "e1"})
	queue.Add(DeadLetter{EventID: "e2"})
	queue.Add(DeadLetter{EventID: "e3"})

	items := queue.List()
	if len(items) != 2 || items[0].EventID != "e2" || items[1].EventID != "e3" {
		t.Fatalf("unexpected items: %+v", items)
	}
	if queue.Len() != 2 {
		t.Fatalf("queue len = %d, want 2", queue.Len())
	}
}

func TestEventIDsStatsHandlerAndAlerters(t *testing.T) {
	first := NewEventID()
	second := NewEventID()
	if !strings.HasPrefix(first, "evt-") || len(first) != 36 || first == second {
		t.Fatalf("event ids must be unique 128-bit hex: %q %q", first, second)
	}
	stable := StableEventID("syslog-a", []byte("payload"))
	if stable != StableEventID("syslog-a", []byte("payload")) || stable == StableEventID("syslog-a", []byte("other")) {
		t.Fatalf("stable event id not deterministic: %q", stable)
	}

	stats := NewStats()
	stats.MarkReceived()
	stats.MarkEmitted()
	stats.MarkDeadLettered()
	stats.MarkRateLimited()
	stats.MarkBackpressured()
	stats.MarkSinkError()
	stats.MarkSyslogEnqueued(3, 4096)
	stats.MarkSyslogProcessed(2)
	stats.MarkSyslogDropped()
	queue := NewMemoryDeadLetterQueue(4, 128)
	queue.Add(DeadLetter{EventID: "evt-dead"})
	handler := NewStatsHandler(stats, queue)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/ingest/stats", nil))
	if recorder.Code != http.StatusMethodNotAllowed || recorder.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("method status=%d allow=%q", recorder.Code, recorder.Header().Get("Allow"))
	}
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/ingest/stats", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"received":1`) ||
		!strings.Contains(recorder.Body.String(), `"dead_letter_queued":1`) ||
		!strings.Contains(recorder.Body.String(), `"syslog_enqueued":1`) ||
		!strings.Contains(recorder.Body.String(), `"syslog_processed":1`) ||
		!strings.Contains(recorder.Body.String(), `"syslog_dropped":1`) ||
		!strings.Contains(recorder.Body.String(), `"syslog_queue_peak":3`) ||
		!strings.Contains(recorder.Body.String(), `"syslog_queue_capacity":4096`) {
		t.Fatalf("stats response status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	var buffer strings.Builder
	alerter := NewLogAlerter(log.New(&buffer, "", 0))
	alerter.Alert(context.Background(), Alert{SourceID: "syslog-a", Kind: "RATE_LIMIT", Message: "throttled", At: time.Now()})
	if !strings.Contains(buffer.String(), "RATE_LIMIT") || !strings.Contains(buffer.String(), "syslog-a") {
		t.Fatalf("log alerter output=%q", buffer.String())
	}
	NewLogAlerter(nil).Alert(context.Background(), Alert{Kind: "BACKPRESSURE"})
	NopAlerter{}.Alert(context.Background(), Alert{})
	if _, err := io.Discard.Write([]byte("ok")); err != nil {
		t.Fatalf("unexpected discard error: %v", err)
	}
}
