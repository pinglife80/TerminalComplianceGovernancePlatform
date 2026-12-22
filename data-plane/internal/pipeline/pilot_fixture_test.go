package pipeline_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/normalize"
)

// STD-DATA-001 §10 / STD-QA-001 §8：试点脱敏夹具覆盖成功输出与解析失败入死信路径。
func TestProcessorPilotFixtures(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 18, 10, 0, 30, 0, time.UTC) }
	cases := []struct {
		name        string
		sourceType  string
		protocol    string
		file        string
		wantOutcome ingest.Outcome
		wantErr     string
	}{
		{
			name:        "syslog success",
			sourceType:  ingest.SourceTypeSyslog,
			protocol:    "rfc5424-udp",
			file:        "syslog_success.txt",
			wantOutcome: ingest.OutcomeEmitted,
		},
		{
			name:        "http pull success",
			sourceType:  ingest.SourceTypeHTTPPull,
			protocol:    "http",
			file:        "httppull_success.json",
			wantOutcome: ingest.OutcomeEmitted,
		},
		{
			name:        "syslog invalid",
			sourceType:  ingest.SourceTypeSyslog,
			protocol:    "rfc5424-udp",
			file:        "syslog_invalid.txt",
			wantOutcome: ingest.OutcomeDeadLettered,
			wantErr:     "invalid timestamp",
		},
		{
			name:        "http pull missing time",
			sourceType:  ingest.SourceTypeHTTPPull,
			protocol:    "http",
			file:        "httppull_invalid_missing_time.json",
			wantOutcome: ingest.OutcomeDeadLettered,
			wantErr:     "missing event time",
		},
		{
			name:        "http pull invalid json",
			sourceType:  ingest.SourceTypeHTTPPull,
			protocol:    "http",
			file:        "httppull_invalid_json.txt",
			wantOutcome: ingest.OutcomeDeadLettered,
			wantErr:     "invalid json",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload, err := os.ReadFile(filepath.Join("..", "normalize", "testdata", "pilot", tc.file))
			if err != nil {
				t.Fatalf("read fixture %s: %v", tc.file, err)
			}
			harness := newHarness(
				ingest.Limit{RatePerSecond: 100, Burst: 10, MaxInFlight: 10},
				now,
				normalize.New(),
			)
			raw := validRaw()
			raw.EventID = "evt-" + tc.name
			raw.SourceType = tc.sourceType
			raw.Protocol = tc.protocol
			raw.Payload = payload

			outcome, err := harness.processor.Handle(context.Background(), raw)
			if err != nil {
				t.Fatalf("handle: %v", err)
			}
			if outcome != tc.wantOutcome {
				t.Fatalf("outcome = %s, want %s", outcome, tc.wantOutcome)
			}
			if tc.wantOutcome == ingest.OutcomeEmitted {
				if len(harness.sink.events) != 1 {
					t.Fatalf("sink events = %+v", harness.sink.events)
				}
				if len(harness.deadLetters.List()) != 0 {
					t.Fatalf("unexpected dead letters: %+v", harness.deadLetters.List())
				}
				return
			}

			items := harness.deadLetters.List()
			if len(items) != 1 {
				t.Fatalf("dead letters = %+v", items)
			}
			if items[0].RawSample != string(payload) {
				t.Fatalf("raw sample changed: %q", items[0].RawSample)
			}
			if !strings.Contains(items[0].Reason, tc.wantErr) {
				t.Fatalf("dead letter reason = %q, want substring %q", items[0].Reason, tc.wantErr)
			}
			if len(harness.sink.events) != 0 {
				t.Fatalf("malformed fixture reached sink: %+v", harness.sink.events)
			}
			stats := harness.stats.Snapshot()
			if stats.DeadLettered != 1 || stats.Emitted != 0 {
				t.Fatalf("unexpected stats: %+v", stats)
			}
		})
	}
}
