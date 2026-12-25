package detection

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPostgresRiskAccumulationWindowAndDedup(t *testing.T) {
	fixture := setupPostgresIntegration(t)
	store := NewPostgresStore(fixture.pool, WithRiskWindow(5*time.Minute))
	tenant := "11111111-1111-1111-1111-111111111111"
	region := "22222222-2222-2222-2222-222222222222"
	at := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	device := strings.Repeat("ab", 32)
	newResult := func(suffix, ruleID string, level RiskLevel, evaluatedAt time.Time) Result {
		result := newPostgresTestResult()
		result.TenantID = tenant
		result.RegionID = region
		result.ResultID = "risk-" + suffix
		result.EventID = "event-" + suffix
		result.DeviceIDHash = device
		result.RuleID = ruleID
		result.RiskLevel = level
		result.EvaluatedAt = evaluatedAt
		result.MatchedEvidence = []string{"rule matched"}
		return result
	}

	steps := []struct {
		suffix string
		ruleID string
		level  RiskLevel
		at     time.Time
		score  float64
		out    RiskLevel
	}{
		{"r1", "R-1", RiskHigh, at, 3, RiskHigh},
		{"r2", "R-2", RiskHigh, at.Add(time.Minute), 6, RiskHigh},
		{"r3", "R-3", RiskHigh, at.Add(2 * time.Minute), 9, RiskHigh},
		{"r4", "R-4", RiskHigh, at.Add(3 * time.Minute), 12, RiskCritical},
		{"r1-repeat", "R-1", RiskHigh, at.Add(4 * time.Minute), 12, RiskCritical},
		{"outside-window", "R-5", RiskMedium, at.Add(10 * time.Minute), 2, RiskMedium},
	}
	var lastResult Result
	for _, step := range steps {
		result := newResult(step.suffix, step.ruleID, step.level, step.at)
		inserted, enriched, err := store.SaveResult(t.Context(), result)
		if err != nil || !inserted {
			t.Fatalf("save %s: inserted=%t err=%v", step.suffix, inserted, err)
		}
		if enriched.RiskScore != step.score || enriched.RiskLevel != step.out {
			t.Fatalf("save %s risk=%v/%s, want %v/%s",
				step.suffix, enriched.RiskScore, enriched.RiskLevel, step.score, step.out)
		}
		lastResult = enriched
	}

	// 验证累计结果同时落库并写入 Outbox 事件载荷。
	state := readOutboxState(t, fixture.pool, lastResult)
	var event CloudEvent
	if err := json.Unmarshal(state.Payload, &event); err != nil {
		t.Fatalf("decode outbox payload: %v", err)
	}
	if event.Data.RiskScore != 2 || event.Data.RiskLevel != RiskMedium {
		t.Fatalf("outbox risk = %v/%s, want 2/MEDIUM", event.Data.RiskScore, event.Data.RiskLevel)
	}
	tx, err := fixture.pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin risk check: %v", err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if err := setRLSScope(t.Context(), tx, tenant, region); err != nil {
		t.Fatalf("set risk check scope: %v", err)
	}
	var riskScore, contribution float64
	var riskLevel string
	if err := tx.QueryRow(t.Context(), `
		SELECT risk_score, risk_contribution, risk_level
		FROM compliance_result
		WHERE tenant_id = $1 AND region_id = $2 AND result_id = $3`,
		tenant, region, lastResult.ResultID).Scan(&riskScore, &contribution, &riskLevel); err != nil {
		t.Fatalf("read stored risk: %v", err)
	}
	if riskScore != 2 || contribution != 2 || riskLevel != string(RiskMedium) {
		t.Fatalf("stored risk = %v/%v/%s, want 2/2/MEDIUM", riskScore, contribution, riskLevel)
	}

	// 跨设备隔离：另一设备只累计自身贡献，不受原设备窗口影响。
	otherDevice := newResult("other-device", "R-X", RiskHigh, at.Add(3*time.Minute))
	otherDevice.DeviceIDHash = strings.Repeat("ef", 32)
	_, enriched, err := store.SaveResult(t.Context(), otherDevice)
	if err != nil || enriched.RiskScore != 3 || enriched.RiskLevel != RiskHigh {
		t.Fatalf("other device risk = %+v err=%v, want 3/HIGH", enriched, err)
	}

	// 置信度缩放：MEDIUM 权重 2 × 0.5 = 1。
	scaledDevice := newResult("scaled", "R-S", RiskMedium, at)
	scaledDevice.DeviceIDHash = strings.Repeat("fe", 32)
	scaledDevice.Confidence = 0.5
	_, enriched, err = store.SaveResult(t.Context(), scaledDevice)
	if err != nil || enriched.RiskScore != 1 || enriched.RiskLevel != RiskMedium {
		t.Fatalf("scaled risk = %+v err=%v, want 1/MEDIUM", enriched, err)
	}
}
