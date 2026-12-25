package detection_test

import (
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/detection"
)

func boolPtr(value bool) *bool { return &value }

func policyTime(value time.Time) *time.Time { return &value }

func TestCompilePoliciesValidatesFieldsAndDuplicateBindings(t *testing.T) {
	valid := detection.Policy{
		PolicyID: "11111111-1111-4111-8111-111111111111", Name: "block-usb",
		Priority: 10, ActionType: "BLOCK", ActionTarget: "device",
		MatchRuleIDs: []string{"R-USB-001"}, MatchRiskLevels: []detection.RiskLevel{detection.RiskHigh},
		RequireApproval: boolPtr(true), DeviceGroup: "office", Version: 1,
		UpdatedAt: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC),
	}
	compiled, err := detection.CompilePolicies([]detection.Policy{valid})
	if err != nil || len(compiled) != 1 {
		t.Fatalf("compile valid policy: compiled=%d err=%v", len(compiled), err)
	}
	if _, err := detection.CompilePolicies([]detection.Policy{valid, valid}); err == nil {
		t.Fatal("duplicate policy binding must be rejected")
	}
	invalid := []detection.Policy{
		{Priority: 0, ActionType: "INHERIT"},
		{PolicyID: "p1", Priority: 1, ActionType: "ALLOW", ActionTarget: "device"},
		{PolicyID: "p2", Priority: 1, ActionType: "ALLOW", RequireApproval: boolPtr(true)},
		{PolicyID: "p3", Priority: 1, ActionType: "BOGUS"},
		{PolicyID: "p4", Priority: 1, ActionType: "INHERIT", MatchRuleIDs: []string{"bad rule id"}},
		{PolicyID: "p5", Priority: 1, ActionType: "INHERIT", MatchRiskLevels: []detection.RiskLevel{"SEVERE"}},
		{PolicyID: "p6", Priority: 1, ActionType: "INHERIT", DeviceGroup: "bad group"},
		{PolicyID: "p7", Priority: 1, ActionType: "INHERIT",
			EffectiveFrom: policyTime(time.Now()), EffectiveUntil: policyTime(time.Now().Add(-time.Hour))},
	}
	for index, item := range invalid {
		if _, err := detection.CompilePolicies([]detection.Policy{item}); err == nil {
			t.Fatalf("invalid policy[%d] was accepted: %+v", index, item)
		}
	}
}

func TestEngineAppliesPolicyPriorityConflictAndScope(t *testing.T) {
	rules := loadRules(t, map[string]string{"usb.json": usbRule})
	engine := newEngine(t, rules)
	event := testEvent()
	event.Fields["device"].(map[string]any)["group"] = "office"
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	older := now.Add(-2 * time.Hour)
	newer := now.Add(-1 * time.Hour)

	evaluate := func(t *testing.T) detection.Result {
		t.Helper()
		results, err := engine.Evaluate(t.Context(), event)
		if err != nil || len(results) != 1 {
			t.Fatalf("evaluate: results=%d err=%v", len(results), err)
		}
		return results[0]
	}

	// 未配置策略时沿用规则动作。
	if result := evaluate(t); result.ActionType != "BLOCK" || result.ActionTarget != "device" {
		t.Fatalf("base rule action = %+v", result)
	}

	allow := detection.Policy{
		PolicyID: "p-allow", Priority: 10, ActionType: "ALLOW",
		MatchRuleIDs: []string{"R-USB-001"}, MatchRiskLevels: []detection.RiskLevel{detection.RiskHigh},
		DeviceGroup: "*", UpdatedAt: older, Version: 1,
	}
	quarantine := detection.Policy{
		PolicyID: "p-quarantine", Priority: 20, ActionType: "QUARANTINE", ActionTarget: "vlan-999",
		RequireApproval: boolPtr(false), MatchRuleIDs: []string{"R-USB-001"},
		DeviceGroup: "office", UpdatedAt: newer, Version: 1,
	}
	compiled, err := detection.CompilePolicies([]detection.Policy{allow, quarantine})
	if err != nil {
		t.Fatalf("compile policies: %v", err)
	}
	engine.ReplacePolicies(compiled)
	if len(engine.Policies()) != 2 {
		t.Fatalf("policies len=%d", len(engine.Policies()))
	}
	// 优先级 10 的 ALLOW 胜过优先级 20 的拒绝策略。
	if result := evaluate(t); result.ActionType != "ALLOW" || result.ActionTarget != "" ||
		result.RequireApproval {
		t.Fatalf("allow policy result = %+v", result)
	}

	// 同优先级冲突：拒绝优先于放行。
	quarantine.Priority = 10
	compiled, err = detection.CompilePolicies([]detection.Policy{allow, quarantine})
	if err != nil {
		t.Fatalf("compile conflict policies: %v", err)
	}
	engine.ReplacePolicies(compiled)
	if result := evaluate(t); result.ActionType != "QUARANTINE" ||
		result.ActionTarget != "vlan-999" || result.RequireApproval {
		t.Fatalf("conflict resolution result = %+v", result)
	}

	// 设备组不匹配时不应用该策略。
	event.Fields["device"].(map[string]any)["group"] = "finance"
	compiled, err = detection.CompilePolicies([]detection.Policy{quarantine})
	if err != nil {
		t.Fatalf("compile scope policies: %v", err)
	}
	engine.ReplacePolicies(compiled)
	if result := evaluate(t); result.ActionType != "BLOCK" || result.ActionTarget != "device" {
		t.Fatalf("out-of-scope policy should not apply: %+v", result)
	}

	// 生效窗口外不应用；INHERIT 可只覆盖审批要求。
	event.Fields["device"].(map[string]any)["group"] = "office"
	future := detection.Policy{
		PolicyID: "p-future", Priority: 1, ActionType: "INHERIT",
		RequireApproval: boolPtr(false), DeviceGroup: "office",
		EffectiveFrom: policyTime(now.Add(time.Hour)), UpdatedAt: newer, Version: 1,
	}
	compiled, err = detection.CompilePolicies([]detection.Policy{future})
	if err != nil {
		t.Fatalf("compile window policy: %v", err)
	}
	engine.ReplacePolicies(compiled)
	if result := evaluate(t); result.ActionType != "BLOCK" || !result.RequireApproval {
		t.Fatalf("future policy must not apply: %+v", result)
	}
	future.EffectiveFrom = policyTime(now.Add(-time.Hour))
	future.EffectiveUntil = policyTime(now.Add(time.Hour))
	compiled, err = detection.CompilePolicies([]detection.Policy{future})
	if err != nil {
		t.Fatalf("compile active window policy: %v", err)
	}
	engine.ReplacePolicies(compiled)
	if result := evaluate(t); result.ActionType != "BLOCK" || result.RequireApproval {
		t.Fatalf("inherit policy should override approval: %+v", result)
	}

	// 风险级别不匹配时不应用策略。
	riskMismatch := detection.Policy{
		PolicyID: "p-risk", Priority: 1, ActionType: "QUARANTINE", ActionTarget: "vlan-999",
		MatchRiskLevels: []detection.RiskLevel{detection.RiskLow}, DeviceGroup: "*",
		UpdatedAt: newer, Version: 1,
	}
	compiled, err = detection.CompilePolicies([]detection.Policy{riskMismatch})
	if err != nil {
		t.Fatalf("compile risk policy: %v", err)
	}
	engine.ReplacePolicies(compiled)
	if result := evaluate(t); result.ActionType != "BLOCK" || result.ActionTarget != "device" {
		t.Fatalf("risk mismatch policy should not apply: %+v", result)
	}

	// 同优先级同类比最后修改时间新者优先。
	oldQuarantine := detection.Policy{
		PolicyID: "p-old", Priority: 5, ActionType: "QUARANTINE", ActionTarget: "vlan-111",
		DeviceGroup: "*", UpdatedAt: older, Version: 1,
	}
	newQuarantine := detection.Policy{
		PolicyID: "p-new", Priority: 5, ActionType: "QUARANTINE", ActionTarget: "vlan-222",
		DeviceGroup: "*", UpdatedAt: newer, Version: 1,
	}
	compiled, err = detection.CompilePolicies([]detection.Policy{oldQuarantine, newQuarantine})
	if err != nil {
		t.Fatalf("compile same priority policies: %v", err)
	}
	engine.ReplacePolicies(compiled)
	if result := evaluate(t); result.ActionType != "QUARANTINE" || result.ActionTarget != "vlan-222" {
		t.Fatalf("last modified should win: %+v", result)
	}
}
