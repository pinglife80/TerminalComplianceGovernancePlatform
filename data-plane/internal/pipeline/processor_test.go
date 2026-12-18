package pipeline_test

import (
	"context"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/normalize"
	"github.com/tcgp/data-plane/internal/pipeline"
)

type captureSink struct {
	events []ingest.NormalizedEvent
}

func (s *captureSink) Emit(_ context.Context, event ingest.NormalizedEvent) error {
	s.events = append(s.events, event)
	return nil
}

type captureAlerter struct {
	alerts []ingest.Alert
}

func (a *captureAlerter) Alert(_ context.Context, alert ingest.Alert) {
	a.alerts = append(a.alerts, alert)
}

type harness struct {
	processor   *pipeline.Processor
	sink        *captureSink
	deadLetters *ingest.MemoryDeadLetterQueue
	alerts      *captureAlerter
	stats       *ingest.Stats
}

func newHarness(limit ingest.Limit, now func() time.Time, normalizer pipeline.Normalizer) *harness {
	stats := ingest.NewStats()
	deadLetters := ingest.NewMemoryDeadLetterQueue(10, 1024)
	sink := &captureSink{}
	alerts := &captureAlerter{}
	processor := pipeline.New(pipeline.Options{
		Normalizer:  normalizer,
		Sink:        sink,
		DeadLetters: deadLetters,
		Stats:       stats,
		Limits:      ingest.NewLimiterRegistry(limit, now),
		Alerts:      alerts,
		Now:         now,
	})
	return &harness{processor: processor, sink: sink, deadLetters: deadLetters, alerts: alerts, stats: stats}
}

func validRaw() ingest.RawEvent {
	return ingest.RawEvent{
		EventID:    "evt-ok",
		SourceID:   "source-a",
		SourceType: ingest.SourceTypeHTTPPull,
		ReceivedAt: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC),
		Payload:    []byte(`{"time":"2026-12-18T10:00:00Z","source":"dhcp-01","mac":"00:11:22:33:44:55"}`),
	}
}

func TestProcessorEmitsNormalizedEvent(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC) }
	harness := newHarness(ingest.Limit{RatePerSecond: 100, Burst: 10, MaxInFlight: 10}, now, normalize.New())

	outcome, err := harness.processor.Handle(context.Background(), validRaw())
	if err != nil {
		t.Fatalf("handle failed: %v", err)
	}
	if outcome != ingest.OutcomeEmitted {
		t.Fatalf("outcome = %s, want emitted", outcome)
	}
	if len(harness.sink.events) != 1 || harness.sink.events[0].Time.IsZero() {
		t.Fatalf("unexpected sink events: %+v", harness.sink.events)
	}
	snapshot := harness.stats.Snapshot()
	if snapshot.Received != 1 || snapshot.Emitted != 1 || snapshot.DeadLettered != 0 {
		t.Fatalf("unexpected stats: %+v", snapshot)
	}
}

func TestProcessorDeadLettersDirtyData(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC) }
	harness := newHarness(ingest.Limit{RatePerSecond: 100, Burst: 10, MaxInFlight: 10}, now, normalize.New())
	raw := validRaw()
	raw.Payload = []byte("not-json")

	outcome, err := harness.processor.Handle(context.Background(), raw)
	if err != nil {
		t.Fatalf("handle failed: %v", err)
	}
	if outcome != ingest.OutcomeDeadLettered {
		t.Fatalf("outcome = %s, want dead_lettered", outcome)
	}
	items := harness.deadLetters.List()
	if len(items) != 1 || items[0].RawSample != "not-json" || items[0].Reason == "" {
		t.Fatalf("unexpected dead letter: %+v", items)
	}
	if len(harness.sink.events) != 0 {
		t.Fatalf("dirty event should not reach sink: %+v", harness.sink.events)
	}
	if harness.stats.Snapshot().DeadLettered != 1 {
		t.Fatalf("dead letter counter = %d", harness.stats.Snapshot().DeadLettered)
	}
}

func TestProcessorRateLimitCountsAndAlerts(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	harness := newHarness(ingest.Limit{RatePerSecond: 0.0001, Burst: 1, MaxInFlight: 10}, func() time.Time { return now }, normalize.New())

	if outcome, err := harness.processor.Handle(context.Background(), validRaw()); err != nil || outcome != ingest.OutcomeEmitted {
		t.Fatalf("first handle outcome=%s err=%v", outcome, err)
	}
	outcome, err := harness.processor.Handle(context.Background(), validRaw())
	if err != nil {
		t.Fatalf("second handle error: %v", err)
	}
	if outcome != ingest.OutcomeDropped {
		t.Fatalf("second outcome = %s, want dropped", outcome)
	}
	snapshot := harness.stats.Snapshot()
	if snapshot.RateLimited != 1 || snapshot.Emitted != 1 {
		t.Fatalf("unexpected stats: %+v", snapshot)
	}
	if len(harness.alerts.alerts) != 1 || harness.alerts.alerts[0].Kind != "rate_limit" {
		t.Fatalf("unexpected alerts: %+v", harness.alerts.alerts)
	}
}

type blockingNormalizer struct {
	entered chan struct{}
	release chan struct{}
}

func (b *blockingNormalizer) Normalize(raw ingest.RawEvent) (ingest.NormalizedEvent, error) {
	close(b.entered)
	<-b.release
	return ingest.NormalizedEvent{EventID: raw.EventID}, nil
}

func TestProcessorBackpressureDropsAndAlerts(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	blocking := &blockingNormalizer{entered: make(chan struct{}), release: make(chan struct{})}
	harness := newHarness(ingest.Limit{RatePerSecond: 100, Burst: 10, MaxInFlight: 1}, func() time.Time { return now }, blocking)

	firstDone := make(chan ingest.Outcome, 1)
	go func() {
		outcome, _ := harness.processor.Handle(context.Background(), validRaw())
		firstDone <- outcome
	}()
	<-blocking.entered

	outcome, err := harness.processor.Handle(context.Background(), validRaw())
	if err != nil {
		t.Fatalf("second handle error: %v", err)
	}
	if outcome != ingest.OutcomeDropped {
		t.Fatalf("second outcome = %s, want dropped", outcome)
	}
	if harness.stats.Snapshot().Backpressured != 1 {
		t.Fatalf("backpressure counter = %d", harness.stats.Snapshot().Backpressured)
	}
	if len(harness.alerts.alerts) != 1 || harness.alerts.alerts[0].Kind != "backpressure" {
		t.Fatalf("unexpected alerts: %+v", harness.alerts.alerts)
	}

	close(blocking.release)
	if outcome := <-firstDone; outcome != ingest.OutcomeEmitted {
		t.Fatalf("first outcome = %s, want emitted", outcome)
	}
}
