package pipeline_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/normalize"
	"github.com/tcgp/data-plane/internal/pipeline"
)

type staticErrorPolicies map[string]ingest.ErrorPolicy

func (p staticErrorPolicies) PolicyFor(sourceID string) ingest.ErrorPolicy {
	if policy, ok := p[sourceID]; ok {
		return policy
	}
	return ingest.ErrorPolicyBlock
}

func newPolicyHarness(t *testing.T, policies ingest.ErrorPolicyResolver) *harness {
	t.Helper()
	now := func() time.Time { return time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC) }
	stats := ingest.NewStats()
	deadLetters := ingest.NewMemoryDeadLetterQueue(10, 1024)
	sink := &captureSink{}
	alerts := &captureAlerter{}
	processor := pipeline.New(pipeline.Options{
		Normalizer:    normalize.New(),
		Sink:          sink,
		DeadLetters:   deadLetters,
		Stats:         stats,
		Limits:        ingest.NewLimiterRegistry(ingest.Limit{RatePerSecond: 100, Burst: 10, MaxInFlight: 10}, now),
		Alerts:        alerts,
		ErrorPolicies: policies,
		Now:           now,
	})
	return &harness{processor: processor, sink: sink, deadLetters: deadLetters, alerts: alerts, stats: stats}
}

// FR-NRM-01/§5.2：按数据源错误策略处理标准化失败（SKIP/DEGRADE/BLOCK）。
func TestProcessorErrorPoliciesSkipDegradeBlock(t *testing.T) {
	harness := newPolicyHarness(t, staticErrorPolicies{
		"skip-source":    ingest.ErrorPolicySkip,
		"degrade-source": ingest.ErrorPolicyDegrade,
		"block-source":   ingest.ErrorPolicyBlock,
	})

	skipRaw := validRaw()
	skipRaw.EventID = "evt-skip"
	skipRaw.SourceID = "skip-source"
	skipRaw.Payload = []byte("not-json")
	outcome, err := harness.processor.Handle(context.Background(), skipRaw)
	if err != nil || outcome != ingest.OutcomeDropped {
		t.Fatalf("skip outcome=%s err=%v", outcome, err)
	}
	if harness.deadLetters.Len() != 0 || len(harness.sink.events) != 0 ||
		harness.stats.Snapshot().Skipped != 1 {
		t.Fatalf("skip side effects deadLetters=%d sink=%d stats=%+v",
			harness.deadLetters.Len(), len(harness.sink.events), harness.stats.Snapshot())
	}

	degradeRaw := validRaw()
	degradeRaw.EventID = "evt-degrade"
	degradeRaw.SourceID = "degrade-source"
	degradeRaw.Payload = []byte(`{"source":"edge-1","mac":"00:00:5E:00:53:61","device.type":"laptop"}`)
	outcome, err = harness.processor.Handle(context.Background(), degradeRaw)
	if err != nil || outcome != ingest.OutcomeEmitted {
		t.Fatalf("degrade outcome=%s err=%v", outcome, err)
	}
	if len(harness.sink.events) != 1 {
		t.Fatalf("degrade sink events=%d", len(harness.sink.events))
	}
	degraded := harness.sink.events[0]
	if degraded.EventID != "evt-degrade" || degraded.Fields["ingest.degraded"] != true ||
		degraded.Fields["ingest.error"] != "missing_event_time" ||
		degraded.Quality.Score > 0.5 || len(degraded.DeviceKeys) == 0 ||
		degraded.Fields["device.type"] != "laptop" {
		t.Fatalf("degraded event=%+v", degraded)
	}
	if harness.stats.Snapshot().Degraded != 1 || harness.stats.Snapshot().Emitted != 1 {
		t.Fatalf("stats after degrade=%+v", harness.stats.Snapshot())
	}

	blockRaw := validRaw()
	blockRaw.EventID = "evt-block"
	blockRaw.SourceID = "block-source"
	blockRaw.Payload = []byte("not-json")
	outcome, err = harness.processor.Handle(context.Background(), blockRaw)
	if err != nil || outcome != ingest.OutcomeDeadLettered {
		t.Fatalf("block outcome=%s err=%v", outcome, err)
	}
	if harness.deadLetters.Len() != 1 || harness.stats.Snapshot().DeadLettered != 1 {
		t.Fatalf("block deadLetters=%d stats=%+v", harness.deadLetters.Len(), harness.stats.Snapshot())
	}
	if len(harness.alerts.alerts) == 0 ||
		harness.alerts.alerts[len(harness.alerts.alerts)-1].Kind != "normalize_blocked" {
		t.Fatalf("block alerts=%+v", harness.alerts.alerts)
	}
}

func TestProcessorDegradeFallsBackToBlockWhenNormalizerCannotDegrade(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC) }
	stats := ingest.NewStats()
	deadLetters := ingest.NewMemoryDeadLetterQueue(10, 1024)
	sink := &captureSink{}
	alerts := &captureAlerter{}
	processor := pipeline.New(pipeline.Options{
		Normalizer:    failingNormalizer{},
		Sink:          sink,
		DeadLetters:   deadLetters,
		Stats:         stats,
		Limits:        ingest.NewLimiterRegistry(ingest.Limit{RatePerSecond: 100, Burst: 10, MaxInFlight: 10}, now),
		Alerts:        alerts,
		ErrorPolicies: staticErrorPolicies{"degrade-source": ingest.ErrorPolicyDegrade},
		Now:           now,
	})
	raw := validRaw()
	raw.SourceID = "degrade-source"
	outcome, err := processor.Handle(context.Background(), raw)
	if err != nil || outcome != ingest.OutcomeDeadLettered {
		t.Fatalf("outcome=%s err=%v", outcome, err)
	}
	if deadLetters.Len() != 1 || len(sink.events) != 0 {
		t.Fatalf("fallback deadLetters=%d sink=%d", deadLetters.Len(), len(sink.events))
	}
}

type failingNormalizer struct{}

func (failingNormalizer) Normalize(ingest.RawEvent) (ingest.NormalizedEvent, error) {
	return ingest.NormalizedEvent{}, errors.New("normalize: forced failure")
}
