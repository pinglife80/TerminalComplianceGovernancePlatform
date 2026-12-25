package enforcement

import (
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/detection"
)

// 策略 ALLOW（action_type=ALLOW）保留检测结果但不生成或执行处置动作。
func TestResultProcessorSkipsEnforcementForAllowPolicy(t *testing.T) {
	scope := CommandScope{
		TenantID: "11111111-1111-4111-8111-111111111111",
		RegionID: "22222222-2222-4222-8222-222222222222",
	}
	adapter := &countingResultAdapter{Simulator: NewSimulator()}
	audit := &memoryCommandAudit{}
	store := NewMemoryCommandStore()
	orchestrator := NewOrchestrator(adapter, WithCommandStore(store), WithBaseBackoff(time.Millisecond))
	processor := NewResultProcessor(orchestrator, scope, ResultProcessorOptions{Audit: audit})
	event := resultConsumerEvent(scope, "02")
	event.Data.Verdict = detection.VerdictFail
	event.Data.ActionType = "ALLOW"
	event.Data.RequireApproval = false

	command, handled, err := processor.Process(t.Context(), event)
	if err != nil || handled || command.Action.ActionType != "" {
		t.Fatalf("allow result: command=%+v handled=%t err=%v", command, handled, err)
	}
	if adapter.applies != 0 || len(store.List()) != 0 || len(audit.requests) != 0 {
		t.Fatalf("allow policy must not enforce: applies=%d commands=%d requests=%d",
			adapter.applies, len(store.List()), len(audit.requests))
	}
}
