package detection

import (
	"testing"
	"time"
)

// M3-03 灰度/增量按 ruleId + 设备摘要稳定分桶，全量/定时不受比例限制。
func TestRolloutAllowsDeterministicPercentAndModes(t *testing.T) {
	deviceHash := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if !rolloutAllows("FULL", 0, "R-ROLL-001", deviceHash) {
		t.Fatal("FULL rollout must allow all devices")
	}
	if !rolloutAllows("SCHEDULED", 0, "R-ROLL-001", deviceHash) {
		t.Fatal("SCHEDULED rollout must allow all devices inside effective window")
	}
	if rolloutAllows("CANARY", 0, "R-ROLL-001", deviceHash) {
		t.Fatal("CANARY 0 percent must not allow any device")
	}
	if !rolloutAllows("CANARY", 100, "R-ROLL-001", deviceHash) {
		t.Fatal("CANARY 100 percent must allow all devices")
	}
	if rolloutAllows("CANARY", 50, "R-ROLL-001", "") {
		t.Fatal("CANARY without device hash must fail closed")
	}
	// 同一规则与设备摘要结果稳定，重复计算不漂移。
	first := rolloutAllows("INCREMENTAL", 20, "R-ROLL-001", deviceHash)
	for index := 0; index < 20; index++ {
		if rolloutAllows("INCREMENTAL", 20, "R-ROLL-001", deviceHash) != first {
			t.Fatal("rollout bucket must be deterministic")
		}
	}
	// 统计 200 个设备在 50% 灰度下应覆盖约半数（允许宽范围避免固定种子脆弱）。
	allowed := 0
	for index := 0; index < 200; index++ {
		hash := string(rune('a'+index%26)) + "-" + string(rune('0'+index%10)) + "-device"
		if rolloutAllows("CANARY", 50, "R-ROLL-002", hash) {
			allowed++
		}
	}
	if allowed == 0 || allowed == 200 {
		t.Fatalf("CANARY 50 percent coverage looks wrong allowed=%d/200", allowed)
	}
}

// M3-03 发布生效窗口与灰度比例共同约束规则是否适用。
func TestCompiledRuleAppliesReleaseWindowAndRollout(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	from := now.Add(-time.Hour)
	until := now.Add(time.Hour)
	rule := &CompiledRule{
		ID: "R-ROLL-010", Scope: Scope{Tenant: "*"},
		RolloutMode: "CANARY", CanaryPercent: 100,
		EffectiveFrom: &from, EffectiveUntil: &until,
	}
	if !rule.applies("tenant", "region", nil, now, "device-1") {
		t.Fatal("rule inside effective window should apply")
	}
	if rule.applies("tenant", "region", nil, now.Add(-2*time.Hour), "device-1") {
		t.Fatal("rule before effective window must not apply")
	}
	if rule.applies("tenant", "region", nil, now.Add(2*time.Hour), "device-1") {
		t.Fatal("rule after effective window must not apply")
	}
	rule.CanaryPercent = 0
	if rule.applies("tenant", "region", nil, now, "device-1") {
		t.Fatal("CANARY 0 percent must not apply")
	}
}
