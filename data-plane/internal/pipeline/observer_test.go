package pipeline_test

import (
	"context"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/normalize"
	"github.com/tcgp/data-plane/internal/pipeline"
)

type captureObserver struct {
	events []ingest.NormalizedEvent
	panics bool
}

func (o *captureObserver) Observe(event ingest.NormalizedEvent) {
	if o.panics {
		panic("observer failure must not break pipeline")
	}
	o.events = append(o.events, event)
}

// FR-AI-03/FR-AI-04: 标准化事件成功输出后通知行为基线观察者，观察者异常不影响主链路。
func TestProcessorNotifiesObserverAfterEmit(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC) }
	observer := &captureObserver{}
	processor := pipeline.New(pipeline.Options{
		Normalizer: normalize.New(),
		Sink:       ingest.DiscardSink{},
		Stats:      ingest.NewStats(),
		Limits:     ingest.NewLimiterRegistry(ingest.Limit{RatePerSecond: 100, Burst: 10, MaxInFlight: 10}, now),
		Alerts:     ingest.NopAlerter{},
		Observer:   observer,
		Now:        now,
	})
	outcome, err := processor.Handle(context.Background(), validRaw())
	if err != nil || outcome != ingest.OutcomeEmitted {
		t.Fatalf("handle outcome=%s err=%v", outcome, err)
	}
	if len(observer.events) != 1 || observer.events[0].EventID != "evt-ok" {
		t.Fatalf("unexpected observed events: %+v", observer.events)
	}

	panicking := &captureObserver{panics: true}
	processor = pipeline.New(pipeline.Options{
		Normalizer: normalize.New(),
		Sink:       ingest.DiscardSink{},
		Stats:      ingest.NewStats(),
		Limits:     ingest.NewLimiterRegistry(ingest.Limit{RatePerSecond: 100, Burst: 10, MaxInFlight: 10}, now),
		Alerts:     ingest.NopAlerter{},
		Observer:   panicking,
		Now:        now,
	})
	outcome, err = processor.Handle(context.Background(), validRaw())
	if err != nil || outcome != ingest.OutcomeEmitted {
		t.Fatalf("panic observer should not break pipeline: outcome=%s err=%v", outcome, err)
	}
}
