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
	mu           sync.Mutex
	records      map[string]Command
	requests     map[string]Command
	decisions    []ApprovalDecision
	approvalExp  []string
	effectiveExp []string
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

func (a *memoryCommandAudit) RecordApprovalRequest(_ context.Context, command Command) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.requests == nil {
		a.requests = make(map[string]Command)
	}
	a.requests[command.Action.CommandID] = command
	return nil
}

func (a *memoryCommandAudit) RecordApprovalDecision(
	_ context.Context, _ Command, decision ApprovalDecision,
) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.decisions = append(a.decisions, decision)
	return nil
}

func (a *memoryCommandAudit) RecordApprovalExpired(
	_ context.Context, command Command, kind string,
) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.approvalExp = append(a.approvalExp, kind)
	return nil
}

func (a *memoryCommandAudit) RecordEffectiveExpired(
	_ context.Context, command Command, _ time.Time,
) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.effectiveExp = append(a.effectiveExp, command.Action.CommandID)
	return nil
}

func TestResultProcessorProductionOutcomes(t *testing.T) {
	scope := CommandScope{TenantID: "11111111-1111-4111-8111-111111111111", RegionID: "22222222-2222-4222-8222-222222222222"}
	newProcessor := func(simulator *Simulator) (*ResultProcessor, *countingResultAdapter, *memoryCommandAudit, *MemoryCommandStore) {
		adapter := &countingResultAdapter{Simulator: simulator}
		audit := &memoryCommandAudit{}
		store := NewMemoryCommandStore()
		orchestrator := NewOrchestrator(adapter, WithCommandStore(store), WithBaseBackoff(time.Millisecond))
		return NewResultProcessor(orchestrator, scope, ResultProcessorOptions{Audit: audit}), adapter, audit, store
	}
	approve := func(store *MemoryCommandStore, command Command) {
		t.Helper()
		command.State = StatePending
		command.Approval.State = ApprovalApproved
		command.Approval.ApprovedBy = "operator-a"
		now := time.Now().UTC()
		command.Approval.ApprovedAt = now
		command.Approval.EffectiveFrom = now.Add(-time.Minute)
		command.Approval.EffectiveUntil = now.Add(time.Hour)
		store.Save(command)
	}

	t.Run("pass is ignored and fail waits for approval before executing once", func(t *testing.T) {
		processor, adapter, audit, store := newProcessor(NewSimulator())
		event := resultConsumerEvent(scope, "01")
		event.Data.Verdict = detection.VerdictPass
		if _, handled, err := processor.Process(t.Context(), event); err != nil || handled {
			t.Fatalf("pass result: handled=%t err=%v", handled, err)
		}
		event.Data.Verdict = detection.VerdictFail
		pending, handled, err := processor.Process(t.Context(), event)
		if err != nil || !handled || pending.Approval.State != ApprovalPending || pending.State != StatePending {
			t.Fatalf("pending fail result: command=%+v handled=%t err=%v", pending, handled, err)
		}
		if adapter.applies != 0 {
			t.Fatalf("unapproved action executed: applies=%d", adapter.applies)
		}
		if len(audit.requests) != 1 {
			t.Fatalf("approval request audit count=%d", len(audit.requests))
		}
		approve(store, pending)
		for range 2 {
			command, handled, err := processor.Process(t.Context(), event)
			if err != nil || !handled || command.State != StateSucceeded {
				t.Fatalf("approved fail result: command=%+v handled=%t err=%v", command, handled, err)
			}
		}
		if adapter.applies != 1 || len(audit.records) != 1 {
			t.Fatalf("duplicate execution: applies=%d audits=%d", adapter.applies, len(audit.records))
		}
	})

	t.Run("rejected and expired approvals never execute", func(t *testing.T) {
		for _, state := range []ApprovalState{ApprovalRejected, ApprovalExpired} {
			processor, adapter, _, store := newProcessor(NewSimulator())
			event := resultConsumerEvent(scope, "09")
			event.Data.ActionTarget = "device"
			pending, _, err := processor.Process(t.Context(), event)
			if err != nil {
				t.Fatalf("submit pending: %v", err)
			}
			pending.State = StateRejected
			pending.Approval.State = state
			store.Save(pending)
			command, handled, err := processor.Process(t.Context(), event)
			if err != nil || !handled || command.State != StateRejected {
				t.Fatalf("state=%s command=%+v handled=%t err=%v", state, command, handled, err)
			}
			if adapter.applies != 0 {
				t.Fatalf("state=%s executed unapproved action", state)
			}
		}
	})

	t.Run("device rejection is committed as FAILED", func(t *testing.T) {
		simulator := NewSimulator()
		simulator.InjectFault("", FaultCommandRejected, 0)
		processor, adapter, audit, store := newProcessor(simulator)
		event := resultConsumerEvent(scope, "02")
		pending, _, err := processor.Process(t.Context(), event)
		if err != nil {
			t.Fatalf("submit pending: %v", err)
		}
		approve(store, pending)
		command, handled, err := processor.Process(t.Context(), event)
		if err != nil || !handled || command.State != StateFailed {
			t.Fatalf("rejected result: command=%+v handled=%t err=%v", command, handled, err)
		}
		if adapter.applies != 1 || audit.records[command.Action.CommandID].State != StateFailed {
			t.Fatal("failed terminal state was not audited")
		}
	})

	t.Run("readback mismatch compensates as ROLLED_BACK", func(t *testing.T) {
		processor, _, audit, store := newProcessor(NewSimulator(WithReadbackMismatch(true)))
		event := resultConsumerEvent(scope, "03")
		pending, _, err := processor.Process(t.Context(), event)
		if err != nil {
			t.Fatalf("submit pending: %v", err)
		}
		approve(store, pending)
		command, handled, err := processor.Process(t.Context(), event)
		if err != nil || !handled || command.State != StateRolledBack {
			t.Fatalf("mismatch result: command=%+v handled=%t err=%v", command, handled, err)
		}
		if audit.records[command.Action.CommandID].State != StateRolledBack {
			t.Fatal("rolled back terminal state was not audited")
		}
	})

	t.Run("rule action type and target are propagated, unsupported actions are ignored", func(t *testing.T) {
		processor, adapter, _, _ := newProcessor(NewSimulator())
		event := resultConsumerEvent(scope, "04")
		event.Data.ActionType = "QUARANTINE"
		event.Data.ActionTarget = "vlan-isolated"
		event.Data.RequireApproval = true
		pending, handled, err := processor.Process(t.Context(), event)
		if err != nil || !handled || pending.Action.ActionType != ActionQuarantine ||
			pending.Action.Target != "vlan-isolated" || pending.Approval.State != ApprovalPending {
			t.Fatalf("quarantine action: command=%+v handled=%t err=%v", pending, handled, err)
		}
		if adapter.applies != 0 {
			t.Fatal("pending quarantine must not execute")
		}
		unsupported := resultConsumerEvent(scope, "05")
		unsupported.Data.ActionType = "ALLOW"
		unsupported.Data.ActionTarget = "device"
		if command, handled, err := processor.Process(t.Context(), unsupported); err != nil || handled || command.Action.CommandID != "" {
			t.Fatalf("unsupported action: command=%+v handled=%t err=%v", command, handled, err)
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

func TestResultProcessorCarriesPreviousDeviceHashDuringRotation(t *testing.T) {
	scope := CommandScope{TenantID: "11111111-1111-4111-8111-111111111111", RegionID: "22222222-2222-4222-8222-222222222222"}
	store := NewMemoryCommandStore()
	orchestrator := NewOrchestrator(NewSimulator(), WithCommandStore(store), WithBaseBackoff(time.Millisecond))
	processor := NewResultProcessor(orchestrator, scope, ResultProcessorOptions{})
	event := resultConsumerEvent(scope, "07")
	event.Data.PreviousDeviceIDHash = strings.Repeat("08", 32)
	command, handled, err := processor.Process(t.Context(), event)
	if err != nil || !handled {
		t.Fatalf("process rotation event: handled=%t err=%v", handled, err)
	}
	if command.Action.DeviceIDHashPrevious != event.Data.PreviousDeviceIDHash {
		t.Fatalf("action previous device hash = %q, want %q",
			command.Action.DeviceIDHashPrevious, event.Data.PreviousDeviceIDHash)
	}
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
