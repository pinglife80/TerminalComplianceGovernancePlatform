package enforcement_test

import (
	"testing"

	"github.com/tcgp/data-plane/internal/enforcement"
)

func TestStatsTrackSucceededEnforcement(t *testing.T) {
	stats := enforcement.NewStats()
	fixture := newOrchestratorFixture(t, newSimulator(), enforcement.WithStats(stats))

	if _, err := submitAndProcess(t, fixture); err != nil {
		t.Fatalf("process: %v", err)
	}

	snapshot := stats.Snapshot()
	if snapshot.Total != 1 || snapshot.Succeeded != 1 || snapshot.SuccessRate != 1 {
		t.Fatalf("unexpected stats: %+v", snapshot)
	}
}

func TestStatsTrackReconciliationDifference(t *testing.T) {
	stats := enforcement.NewStats()
	adapter := &mismatchedReadbackAdapter{
		Simulator: newSimulator(),
		hide:      enforcement.ACLEntry{Action: "DENY", Value: "192.0.2.0/24"},
	}
	fixture := newOrchestratorFixture(t, adapter, enforcement.WithStats(stats))

	command, err := submitAndProcess(t, fixture)
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if command.State != enforcement.StateRolledBack {
		t.Fatalf("state = %s, want ROLLED_BACK", command.State)
	}

	snapshot := stats.Snapshot()
	if snapshot.RolledBack != 1 || snapshot.Total != 1 || snapshot.SuccessRate != 0 {
		t.Fatalf("unexpected stats: %+v", snapshot)
	}
	if snapshot.ReconciliationDifferences == 0 {
		t.Fatalf("reconciliation differences not recorded: %+v", snapshot)
	}
}
