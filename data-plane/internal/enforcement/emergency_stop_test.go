package enforcement

import (
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/detection"
)

type staticEmergencyStop struct {
	group string
}

func (s staticEmergencyStop) Stopped(deviceGroup string) bool {
	return s.group == "*" || s.group == deviceGroup
}

// 急停开关生效时不生成自动处置动作，检测结果与审计保留；未命中设备组时仍正常处置。
func TestResultProcessorSkipsEnforcementDuringEmergencyStop(t *testing.T) {
	scope := CommandScope{
		TenantID: "11111111-1111-4111-8111-111111111111",
		RegionID: "22222222-2222-4222-8222-222222222222",
	}
	newProcessor := func(guard EmergencyStopGuard) (*ResultProcessor, *countingResultAdapter, *memoryCommandAudit, *MemoryCommandStore) {
		adapter := &countingResultAdapter{Simulator: NewSimulator()}
		audit := &memoryCommandAudit{}
		store := NewMemoryCommandStore()
		orchestrator := NewOrchestrator(adapter, WithCommandStore(store), WithBaseBackoff(time.Millisecond))
		return NewResultProcessor(orchestrator, scope, ResultProcessorOptions{
			Audit:         audit,
			EmergencyStop: guard,
		}), adapter, audit, store
	}

	processor, adapter, audit, store := newProcessor(staticEmergencyStop{group: "*"})
	event := resultConsumerEvent(scope, "51")
	event.Data.Verdict = detection.VerdictFail
	event.Data.DeviceGroup = "office"
	command, handled, err := processor.Process(t.Context(), event)
	if err != nil || handled || command.Action.ActionType != "" {
		t.Fatalf("global stop: command=%+v handled=%t err=%v", command, handled, err)
	}
	if adapter.applies != 0 || len(store.List()) != 0 || len(audit.requests) != 0 {
		t.Fatalf("global stop must not enforce: applies=%d commands=%d requests=%d",
			adapter.applies, len(store.List()), len(audit.requests))
	}

	processor, adapter, _, store = newProcessor(staticEmergencyStop{group: "finance"})
	event = resultConsumerEvent(scope, "52")
	event.Data.Verdict = detection.VerdictFail
	event.Data.DeviceGroup = "office"
	command, handled, err = processor.Process(t.Context(), event)
	if err != nil || !handled || command.Approval.State != ApprovalPending {
		t.Fatalf("non-matching group must keep enforcement: command=%+v handled=%t err=%v",
			command, handled, err)
	}
	if len(store.List()) != 1 || adapter.applies != 0 {
		t.Fatalf("unexpected command state: commands=%d applies=%d", len(store.List()), adapter.applies)
	}
}
