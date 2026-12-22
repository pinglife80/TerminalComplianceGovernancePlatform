package detection_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tcgp/data-plane/internal/detection"
)

const approvalMetadataRule = `{
  "id": "R-APR-001",
  "name": "测试审批元数据",
  "version": 1,
  "dslVersion": 1,
  "scope": {"tenant": "*", "region": "*"},
  "when": {"field": "device.type", "op": "eq", "value": "storage"},
  "risk": "MEDIUM",
  "action": {"type": "BLOCK", "target": "device", "requireApproval": false},
  "window": {"cooldown": "10m"}
}`

const explicitApprovalRule = `{
  "id": "R-APR-002",
  "name": "显式审批允许动作",
  "version": 1,
  "dslVersion": 1,
  "scope": {"tenant": "*", "region": "*"},
  "when": {"field": "device.type", "op": "eq", "value": "storage"},
  "risk": "LOW",
  "action": {"type": "ALLOW", "target": "device", "requireApproval": true},
  "window": {"cooldown": "10m"}
}`

const highRiskRateLimitRule = `{
  "id": "R-APR-003",
  "name": "高风险限速",
  "version": 1,
  "dslVersion": 1,
  "scope": {"tenant": "*", "region": "*"},
  "when": {"field": "device.type", "op": "eq", "value": "storage"},
  "risk": "HIGH",
  "action": {"type": "RATE_LIMIT", "target": "device"},
  "window": {"cooldown": "10m"}
}`

func TestRuleApprovalMetadataDefaults(t *testing.T) {
	rules := loadRules(t, map[string]string{
		"approval.json": approvalMetadataRule,
		"allow.json":    explicitApprovalRule,
		"rate.json":     highRiskRateLimitRule,
	})
	byID := make(map[string]*detection.CompiledRule, len(rules))
	for _, rule := range rules {
		byID[rule.ID] = rule
	}
	if rule := byID["R-APR-001"]; rule.ActionType != "BLOCK" || rule.ActionTarget != "device" || !rule.RequireApproval {
		t.Fatalf("blocking action must default require approval even when explicit false: %+v", rule)
	}
	if rule := byID["R-APR-002"]; rule.ActionType != "ALLOW" || !rule.RequireApproval {
		t.Fatalf("explicit requireApproval=true must be preserved: %+v", rule)
	}
	if rule := byID["R-APR-003"]; rule.ActionType != "RATE_LIMIT" || !rule.RequireApproval {
		t.Fatalf("HIGH risk must default require approval: %+v", rule)
	}
}

func TestRuleActionValidation(t *testing.T) {
	badType := strings.Replace(approvalMetadataRule, `"type": "BLOCK"`, `"type": "DROP"`, 1)
	badTarget := strings.Replace(approvalMetadataRule, `"target": "device"`, `"target": "bad target"`, 1)
	if _, err := detection.LoadAndCompile(writeRuleDir(t, map[string]string{"bad-type.json": badType})); err == nil {
		t.Fatal("expected invalid action type to fail")
	}
	if _, err := detection.LoadAndCompile(writeRuleDir(t, map[string]string{"bad-target.json": badTarget})); err == nil {
		t.Fatal("expected invalid action target to fail")
	}
}

func writeRuleDir(t *testing.T, bodies map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range bodies {
		writeRule(t, dir, name, body)
	}
	return dir
}

func TestFailResultCarriesActionMetadataAndPassDoesNot(t *testing.T) {
	rules := loadRules(t, map[string]string{"approval.json": approvalMetadataRule})
	engine := newEngine(t, rules)
	results, err := engine.Evaluate(t.Context(), testEvent())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if len(results) != 1 || results[0].Verdict != detection.VerdictFail {
		t.Fatalf("results = %+v", results)
	}
	result := results[0]
	if result.ActionType != "BLOCK" || result.ActionTarget != "device" || !result.RequireApproval {
		t.Fatalf("FAIL result missing action metadata: %+v", result)
	}
	event := detection.NewCloudEvent(result)
	if event.Data.ActionType != "BLOCK" || event.Data.ActionTarget != "device" || !event.Data.RequireApproval {
		t.Fatalf("cloud event missing action metadata: %+v", event.Data)
	}
	encoded, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}
	for _, token := range []string{`"action_type":"BLOCK"`, `"action_target":"device"`, `"require_approval":true`} {
		if !strings.Contains(string(encoded), token) {
			t.Fatalf("event json missing %s: %s", token, encoded)
		}
	}

	passEvent := testEvent()
	passEvent.Fields["device"].(map[string]any)["type"] = "printer"
	passResults, err := engine.Evaluate(t.Context(), passEvent)
	if err != nil {
		t.Fatalf("evaluate pass: %v", err)
	}
	if len(passResults) != 1 || passResults[0].Verdict != detection.VerdictPass {
		t.Fatalf("pass results = %+v", passResults)
	}
	if passResults[0].ActionType != "" || passResults[0].ActionTarget != "" || passResults[0].RequireApproval {
		t.Fatalf("PASS result must not carry actionable metadata: %+v", passResults[0])
	}
	passJSON, err := json.Marshal(detection.NewCloudEvent(passResults[0]))
	if err != nil {
		t.Fatalf("marshal pass event: %v", err)
	}
	for _, token := range []string{"action_type", "action_target", "require_approval"} {
		if strings.Contains(string(passJSON), token) {
			t.Fatalf("PASS event must not carry %s: %s", token, passJSON)
		}
	}
}
