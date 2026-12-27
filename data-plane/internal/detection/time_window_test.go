package detection_test

import (
	"encoding/hex"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/detection"
	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/ingest"
)

func TestTimeWindowThresholdAndMemoryHistoryFR_DET_03(t *testing.T) {
	event := testEvent()
	event.EventID = "evt-threshold"
	event.Time = time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	event.Fields["event.type"] = "auth.failure"
	deriver := testDeriver(t)
	derived, err := deriver.Derive(identity.Input{
		TenantID: "tenant-local", RegionID: "region-local", Keys: event.DeviceKeys,
	})
	if err != nil {
		t.Fatalf("derive device hash: %v", err)
	}
	deviceHash := hex.EncodeToString(derived.KeyHash)
	when := map[string]any{"time_window": map[string]any{"size": "5m", "agg": "count", "threshold": 4}}
	history := detection.NewMemoryHistory(10)
	options := detection.EngineOptions{
		TenantID: "tenant-local", RegionID: "region-local",
		Deriver: deriver, History: history,
	}
	if result := evaluateRule(t, "R-TW-001", when, options, event); result.Verdict != detection.VerdictPass {
		t.Fatalf("empty history verdict=%s, want PASS", result.Verdict)
	}
	history.Record("tenant-local", "region-local", deviceHash, event.Time.Add(-time.Minute), event.Fields)
	history.Record("tenant-local", "region-local", deviceHash, event.Time.Add(-2*time.Minute), event.Fields)
	if result := evaluateRule(t, "R-TW-002", when, options, event); result.Verdict != detection.VerdictPass {
		t.Fatalf("below threshold verdict=%s, want PASS", result.Verdict)
	}
	history.Record("tenant-local", "region-local", deviceHash, event.Time.Add(-3*time.Minute), event.Fields)
	if result := evaluateRule(t, "R-TW-003", when, options, event); result.Verdict != detection.VerdictFail {
		t.Fatalf("at threshold verdict=%s, want FAIL", result.Verdict)
	}
	_ = ingest.NormalizedEvent{}
}
