package pipeline_test

import (
	"context"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/normalize"
	"github.com/tcgp/data-plane/internal/pipeline"
)

// TestProcessorSheddingDropsAndCounts_STD_SEC_01 验证单区域摘流期间新事件被丢弃并计入
// ingest.shed，不进入标准化/输出/死信/告警（§11.4 单区域摘流）。
func TestProcessorSheddingDropsAndCounts_STD_SEC_01(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC) }
	shedding := true
	stats := ingest.NewStats()
	sink := &captureSink{}
	alerts := &captureAlerter{}
	deadLetters := ingest.NewMemoryDeadLetterQueue(10, 1024)
	processor := pipeline.New(pipeline.Options{
		Normalizer:  normalize.New(),
		Sink:        sink,
		DeadLetters: deadLetters,
		Stats:       stats,
		Limits:      ingest.NewLimiterRegistry(ingest.Limit{RatePerSecond: 100, Burst: 10, MaxInFlight: 10}, now),
		Alerts:      alerts,
		Shedding:    func() bool { return shedding },
		Now:         now,
	})
	outcome, err := processor.Handle(context.Background(), validRaw())
	if err != nil || outcome != ingest.OutcomeDropped {
		t.Fatalf("shedding outcome=%s err=%v", outcome, err)
	}
	if len(sink.events) != 0 || len(alerts.alerts) != 0 || deadLetters.Len() != 0 {
		t.Fatalf("shedded event must not emit/deadletter/alert: emitted=%d alerts=%d dlq=%d",
			len(sink.events), len(alerts.alerts), deadLetters.Len())
	}
	snapshot := stats.Snapshot()
	if snapshot.Received != 1 || snapshot.Shed != 1 || snapshot.Emitted != 0 {
		t.Fatalf("shedding stats = %+v", snapshot)
	}
	shedding = false
	outcome, err = processor.Handle(context.Background(), validRaw())
	if err != nil || outcome != ingest.OutcomeEmitted {
		t.Fatalf("after shedding outcome=%s err=%v", outcome, err)
	}
	if stats.Snapshot().Emitted != 1 || len(sink.events) != 1 {
		t.Fatalf("emit after shedding release = %+v", stats.Snapshot())
	}
}
