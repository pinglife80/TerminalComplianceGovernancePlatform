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

	t.Run("rate limit executes without default approval and can be rolled back", func(t *testing.T) {
		simulator := NewSimulator()
		processor, adapter, audit, _ := newProcessor(simulator)
		event := resultConsumerEvent(scope, "0a")
		event.Data.RiskLevel = detection.RiskLow
		event.Data.RequireApproval = false
		event.Data.ActionType = "RATE_LIMIT"
		event.Data.ActionTarget = "5mbit"
		command, handled, err := processor.Process(t.Context(), event)
		if err != nil || !handled || command.State != StateSucceeded ||
			command.Approval.State != ApprovalNotRequired ||
			command.Action.ActionType != ActionRateLimit || command.Action.Target != "5mbit" {
			t.Fatalf("rate limit result: command=%+v handled=%t err=%v", command, handled, err)
		}
		if adapter.applies != 1 || audit.records[command.Action.CommandID].State != StateSucceeded {
			t.Fatal("rate limit execution was not audited")
		}
		entries := simulator.State(command.Action.DeviceIDHash)
		if len(entries) != 1 || entries[0] != (ACLEntry{Action: "RATE_LIMIT", Value: "5mbit"}) {
			t.Fatalf("device state = %+v, want RATE_LIMIT 5mbit", entries)
		}

		mismatchProcessor, _, mismatchAudit, _ := newProcessor(NewSimulator(WithReadbackMismatch(true)))
		mismatchEvent := resultConsumerEvent(scope, "0b")
		mismatchEvent.Data.RiskLevel = detection.RiskLow
		mismatchEvent.Data.RequireApproval = false
		mismatchEvent.Data.ActionType = "RATE_LIMIT"
		mismatchEvent.Data.ActionTarget = "5mbit"
		rolledBack, handled, err := mismatchProcessor.Process(t.Context(), mismatchEvent)
		if err != nil || !handled || rolledBack.State != StateRolledBack ||
			mismatchAudit.records[rolledBack.Action.CommandID].State != StateRolledBack {
			t.Fatalf("rate limit rollback: command=%+v handled=%t err=%v", rolledBack, handled, err)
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

// STD-RULE 4.4/5：同一设备同一规则在 cooldown 内只产生一次动作，窗口外恢复。
func TestResultProcessorEnforcesRuleCooldown(t *testing.T) {
	scope := CommandScope{TenantID: "11111111-1111-4111-8111-111111111111", RegionID: "22222222-2222-4222-8222-222222222222"}
	store := NewMemoryCommandStore()
	orchestrator := NewOrchestrator(NewSimulator(), WithCommandStore(store),
		WithBaseBackoff(time.Millisecond), WithOrchestratorClock(func() time.Time { return fixedCooldownTime }))
	processor := NewResultProcessor(orchestrator, scope, ResultProcessorOptions{})
	base := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	newEvent := func(suffix, target string, at time.Time) detection.CloudEvent {
		event := resultConsumerEvent(scope, suffix)
		event.Data.DeviceIDHash = strings.Repeat("c0", 32)
		event.Data.RiskLevel = detection.RiskLow
		event.Data.RequireApproval = false
		event.Data.ActionType = "RATE_LIMIT"
		event.Data.ActionTarget = target
		event.Data.RuleID = "R-COOL-001"
		event.Data.CooldownMs = 600000
		event.Data.EvaluatedAt = at
		return event
	}
	first := newEvent("c1", "5mbit", base)
	command, handled, err := processor.Process(t.Context(), first)
	if err != nil || !handled || command.State != StateSucceeded {
		t.Fatalf("first event: command=%+v handled=%t err=%v", command, handled, err)
	}
	second := newEvent("c2", "8mbit", base.Add(time.Minute))
	if command, handled, err := processor.Process(t.Context(), second); err != nil || handled || command.Action.CommandID != "" {
		t.Fatalf("within cooldown must skip action: command=%+v handled=%t err=%v", command, handled, err)
	}
	if commands := store.List(); len(commands) != 1 {
		t.Fatalf("commands within cooldown=%d, want 1", len(commands))
	}
	third := newEvent("c3", "9mbit", base.Add(11*time.Minute))
	after, handled, err := processor.Process(t.Context(), third)
	if err != nil || !handled || after.State != StateSucceeded ||
		after.Action.CommandID == command.Action.CommandID {
		t.Fatalf("after cooldown: command=%+v handled=%t err=%v", after, handled, err)
	}
	if commands := store.List(); len(commands) != 2 {
		t.Fatalf("commands after cooldown=%d, want 2", len(commands))
	}
	// 同一结果事件重放仍走既有幂等链路，不被冷却误判为冲突。
	replay, handled, err := processor.Process(t.Context(), first)
	if err != nil || !handled || replay.Action.CommandID != command.Action.CommandID {
		t.Fatalf("replay first: command=%+v handled=%t err=%v", replay, handled, err)
	}
	if commands := store.List(); len(commands) != 2 {
		t.Fatalf("commands after replay=%d, want 2", len(commands))
	}
	// 不同规则不受本规则冷却影响。
	otherRule := newEvent("c4", "10mbit", base.Add(2*time.Minute))
	otherRule.Data.RuleID = "R-OTHER-001"
	if command, handled, err := processor.Process(t.Context(), otherRule); err != nil || !handled {
		t.Fatalf("other rule within cooldown: command=%+v handled=%t err=%v", command, handled, err)
	}
}

var fixedCooldownTime = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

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
