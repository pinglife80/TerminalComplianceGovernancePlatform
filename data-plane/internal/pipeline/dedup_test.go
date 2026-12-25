package pipeline_test

import (
	"context"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/normalize"
	"github.com/tcgp/data-plane/internal/pipeline"
)

// FR-NRM-01/§5.2：事件 ID 在 TTL 窗口内去重；死信事件释放占用以支持重放。
func TestProcessorDeduplicatesEventIDAndReleasesOnDeadLetter(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC) }
	stats := ingest.NewStats()
	deadLetters := ingest.NewMemoryDeadLetterQueue(10, 1024)
	sink := &captureSink{}
	alerts := &captureAlerter{}
	processor := pipeline.New(pipeline.Options{
		Normalizer:  normalize.New(),
		Sink:        sink,
		DeadLetters: deadLetters,
		Stats:       stats,
		Limits:      ingest.NewLimiterRegistry(ingest.Limit{RatePerSecond: 100, Burst: 10, MaxInFlight: 10}, now),
		Alerts:      alerts,
		Dedup:       ingest.NewMemoryDedup(24*time.Hour, 100),
		Now:         now,
	})

	raw := validRaw()
	raw.EventID = "evt-dedup-1"
	if outcome, err := processor.Handle(context.Background(), raw); err != nil || outcome != ingest.OutcomeEmitted {
		t.Fatalf("first outcome=%s err=%v", outcome, err)
	}
	if outcome, err := processor.Handle(context.Background(), raw); err != nil || outcome != ingest.OutcomeDropped {
		t.Fatalf("duplicate outcome=%s err=%v", outcome, err)
	}
	if len(sink.events) != 1 || stats.Snapshot().Duplicates != 1 || stats.Snapshot().Emitted != 1 {
		t.Fatalf("dedup sink=%d stats=%+v", len(sink.events), stats.Snapshot())
	}

	// 标准化失败进入死信后释放事件 ID 占用，同一事件 ID 重试可成功。
	dirty := validRaw()
	dirty.EventID = "evt-dedup-2"
	dirty.Payload = []byte("not-json")
	if outcome, err := processor.Handle(context.Background(), dirty); err != nil || outcome != ingest.OutcomeDeadLettered {
		t.Fatalf("dirty outcome=%s err=%v", outcome, err)
	}
	retry := validRaw()
	retry.EventID = "evt-dedup-2"
	if outcome, err := processor.Handle(context.Background(), retry); err != nil || outcome != ingest.OutcomeEmitted {
		t.Fatalf("retry after dead-letter outcome=%s err=%v", outcome, err)
	}
	snapshot := stats.Snapshot()
	if len(sink.events) != 2 || snapshot.DeadLettered != 1 || snapshot.Emitted != 2 ||
		snapshot.Duplicates != 1 {
		t.Fatalf("final sink=%d stats=%+v", len(sink.events), snapshot)
	}
}
