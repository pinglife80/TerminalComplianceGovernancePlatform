package detection_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/detection"
)

// blockingHistory 模拟外部历史聚合阻塞，用于验证单规则超时不阻塞整体评估（TC-DET-02）。
type blockingHistory struct {
	delay time.Duration
}

func (h blockingHistory) Within(
	_, _, _ string, _, _ time.Time,
) []map[string]any {
	time.Sleep(h.delay)
	return []map[string]any{{"event": map[string]any{"bytes": 1}}}
}

const slowTimeWindowRule = `{
  "id": "R-TLW-001",
  "name": "慢速时间窗规则",
  "version": 1,
  "dslVersion": 1,
  "scope": {"tenant": "*", "region": "*"},
  "when": {"time_window": {"size": "5m", "agg": "count"}},
  "risk": "CRITICAL",
  "action": {"type": "QUARANTINE", "target": "vlan-999"},
  "window": {"cooldown": "10m"}
}`

const cheapFieldRule = `{
  "id": "R-FAST-001",
  "name": "快速字段规则",
  "version": 1,
  "dslVersion": 1,
  "scope": {"tenant": "*", "region": "*"},
  "when": {"field": "device.type", "op": "eq", "value": "storage"},
  "risk": "LOW",
  "action": {"type": "RATE_LIMIT", "target": "device"},
  "window": {"cooldown": "5m"}
}`

func TestExecutionOrderCostAscendingPriorityDescending(t *testing.T) {
	// 三条规则：慢成本高优先级（time_window）、快成本低优先级、快成本同成本同风险但 ID 不同；
	// 引擎必须先评估低成本规则，再评估高成本规则（FR-DET-05）。
	mediumRule := strings.Replace(cheapFieldRule, `"R-FAST-001"`, `"R-FAST-002"`, 1)
	rules := loadRules(t, map[string]string{
		"slow.json":   slowTimeWindowRule,
		"fast.json":   cheapFieldRule,
		"medium.json": mediumRule,
	})
	engine, err := detection.NewEngine(detection.EngineOptions{
		TenantID: "tenant-local",
		RegionID: "region-local",
		Rules:    rules,
		Deriver:  testDeriver(t),
		History:  blockingHistory{delay: 10 * time.Millisecond},
		Budget:   time.Second,
	})
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	ids := engine.RuleIDs()
	if len(ids) != 3 || ids[0] != "R-FAST-001" || ids[1] != "R-FAST-002" || ids[2] != "R-TLW-001" {
		t.Fatalf("unexpected execution order: %v", ids)
	}
	results, err := engine.Evaluate(t.Context(), testEvent())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("results=%d, want 3", len(results))
	}
	for index, expected := range []string{"R-FAST-001", "R-FAST-002", "R-TLW-001"} {
		if results[index].RuleID != expected {
			t.Fatalf("result[%d]=%s, want %s", index, results[index].RuleID, expected)
		}
		if results[index].CostMs < 0 {
			t.Fatalf("result[%d] negative costMs=%v", index, results[index].CostMs)
		}
	}
	if results[2].CostMs < 5 {
		t.Fatalf("time_window rule costMs=%v, expected to reflect blocking history", results[2].CostMs)
	}
	event := detection.NewCloudEvent(results[2])
	if event.Data.CostMs != results[2].CostMs {
		t.Fatalf("CloudEvent cost_ms=%v, want %v", event.Data.CostMs, results[2].CostMs)
	}
}

func TestRuleTimeoutDoesNotBlockOverallEvaluation(t *testing.T) {
	rules := loadRules(t, map[string]string{
		"slow.json": slowTimeWindowRule,
		"fast.json": cheapFieldRule,
	})
	engine, err := detection.NewEngine(detection.EngineOptions{
		TenantID:    "tenant-local",
		RegionID:    "region-local",
		Rules:       rules,
		Deriver:     testDeriver(t),
		History:     blockingHistory{delay: 400 * time.Millisecond},
		Budget:      time.Second,
		RuleTimeout: 30 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	started := time.Now()
	results, err := engine.Evaluate(context.Background(), testEvent())
	elapsed := time.Since(started)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if elapsed > 250*time.Millisecond {
		t.Fatalf("evaluation blocked by slow rule: elapsed=%s", elapsed)
	}
	if len(results) != 2 {
		t.Fatalf("results=%d, want 2", len(results))
	}
	if results[0].RuleID != "R-FAST-001" || results[0].Verdict != detection.VerdictFail {
		t.Fatalf("fast rule must complete normally: %+v", results[0])
	}
	slow := results[1]
	if slow.RuleID != "R-TLW-001" || slow.Verdict != detection.VerdictUnknown {
		t.Fatalf("slow rule must be UNKNOWN after timeout: %+v", slow)
	}
	if len(slow.MatchedEvidence) == 0 || slow.MatchedEvidence[0] != "rule_timeout" {
		t.Fatalf("slow rule evidence=%v, want rule_timeout", slow.MatchedEvidence)
	}
	if slow.CostMs < 20 {
		t.Fatalf("slow rule costMs=%v, expected around timeout", slow.CostMs)
	}
}

func TestOverallBudgetExceededMarksRulesUnknown(t *testing.T) {
	rules := loadRules(t, map[string]string{
		"slow.json":   slowTimeWindowRule,
		"fast.json":   cheapFieldRule,
		"medium.json": strings.Replace(cheapFieldRule, `"R-FAST-001"`, `"R-FAST-002"`, 1),
	})
	engine, err := detection.NewEngine(detection.EngineOptions{
		TenantID:    "tenant-local",
		RegionID:    "region-local",
		Rules:       rules,
		Deriver:     testDeriver(t),
		History:     blockingHistory{delay: 80 * time.Millisecond},
		Budget:      time.Nanosecond,
		RuleTimeout: 30 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	results, err := engine.Evaluate(t.Context(), testEvent())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("results=%d, want 3", len(results))
	}
	for index, result := range results {
		if result.Verdict != detection.VerdictUnknown {
			t.Fatalf("result[%d]=%+v, want UNKNOWN when budget exceeded", index, result)
		}
		if len(result.MatchedEvidence) == 0 ||
			result.MatchedEvidence[0] != "evaluation_budget_exceeded" {
			t.Fatalf("result[%d] evidence=%v, want evaluation_budget_exceeded",
				index, result.MatchedEvidence)
		}
	}
}
