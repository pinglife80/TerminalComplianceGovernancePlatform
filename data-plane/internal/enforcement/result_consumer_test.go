package enforcement

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/detection"
)

type memoryCommandAudit struct {
	mu      sync.Mutex
	records map[string]Command
}

func (a *memoryCommandAudit) RecordCommand(_ context.Context, command Command) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.records == nil {
		a.records = make(map[string]Command)
	}
	a.records[command.Action.CommandID] = command
	return nil
}

func TestResultProcessorProductionOutcomes(t *testing.T) {
	scope := CommandScope{TenantID: "11111111-1111-4111-8111-111111111111", RegionID: "22222222-2222-4222-8222-222222222222"}
	newProcessor := func(simulator *Simulator) (*ResultProcessor, *countingResultAdapter, *memoryCommandAudit) {
		adapter := &countingResultAdapter{Simulator: simulator}
		audit := &memoryCommandAudit{}
		orchestrator := NewOrchestrator(adapter, WithBaseBackoff(time.Millisecond))
		return NewResultProcessor(orchestrator, scope, ResultProcessorOptions{Audit: audit}), adapter, audit
	}

	t.Run("pass and duplicate fail execute once", func(t *testing.T) {
		processor, adapter, audit := newProcessor(NewSimulator())
		event := resultConsumerEvent(scope, "01")
		event.Data.Verdict = detection.VerdictPass
		if _, handled, err := processor.Process(t.Context(), event); err != nil || handled {
			t.Fatalf("pass result: handled=%t err=%v", handled, err)
		}
		event.Data.Verdict = detection.VerdictFail
		for range 2 {
			command, handled, err := processor.Process(t.Context(), event)
			if err != nil || !handled || command.State != StateSucceeded {
				t.Fatalf("fail result: command=%+v handled=%t err=%v", command, handled, err)
			}
		}
		if adapter.applies != 1 || len(audit.records) != 1 {
			t.Fatalf("duplicate execution: applies=%d audits=%d", adapter.applies, len(audit.records))
		}
	})

	t.Run("device rejection is committed as FAILED", func(t *testing.T) {
		simulator := NewSimulator()
		simulator.InjectFault("", FaultCommandRejected, 0)
		processor, _, audit := newProcessor(simulator)
		command, handled, err := processor.Process(t.Context(), resultConsumerEvent(scope, "02"))
		if err != nil || !handled || command.State != StateFailed {
			t.Fatalf("rejected result: command=%+v handled=%t err=%v", command, handled, err)
		}
		if audit.records[command.Action.CommandID].State != StateFailed {
			t.Fatal("failed terminal state was not audited")
		}
	})

	t.Run("readback mismatch compensates as ROLLED_BACK", func(t *testing.T) {
		processor, _, audit := newProcessor(NewSimulator(WithReadbackMismatch(true)))
		command, handled, err := processor.Process(t.Context(), resultConsumerEvent(scope, "03"))
		if err != nil || !handled || command.State != StateRolledBack {
			t.Fatalf("mismatch result: command=%+v handled=%t err=%v", command, handled, err)
		}
		if audit.records[command.Action.CommandID].State != StateRolledBack {
			t.Fatal("rolled back terminal state was not audited")
		}
	})
}

type countingResultAdapter struct {
	*Simulator
	applies int
}

func (a *countingResultAdapter) Apply(ctx context.Context, action Action) (ExecutionResult, error) {
	a.applies++
	return a.Simulator.Apply(ctx, action)
}

func resultConsumerEvent(scope CommandScope, suffix string) detection.CloudEvent {
	return detection.CloudEvent{
		SpecVersion: "1.0", ID: "res-" + suffix, Type: detection.EventType,
		Data: detection.CloudEventData{
			TenantID: scope.TenantID, RegionID: scope.RegionID,
			DeviceIDHash: strings.Repeat(suffix, 32), Verdict: detection.VerdictFail,
			RiskLevel: detection.RiskHigh, RuleID: "R-DEMO-001", RuleVersion: "1",
			EvaluatedAt: time.Now().UTC(),
		},
	}
}
