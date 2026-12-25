package detection_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/detection"
)

func TestRiskWeightsThresholdsAndConfidence(t *testing.T) {
	if detection.RiskWeight(detection.RiskLow) != 1 ||
		detection.RiskWeight(detection.RiskMedium) != 2 ||
		detection.RiskWeight(detection.RiskHigh) != 3 ||
		detection.RiskWeight(detection.RiskCritical) != 5 {
		t.Fatal("risk weights must follow 1/2/3/5")
	}
	if detection.NormalizeConfidence(0) != 1 || detection.NormalizeConfidence(1.5) != 1 ||
		detection.NormalizeConfidence(0.5) != 0.5 {
		t.Fatal("confidence normalization mismatch")
	}
	cases := []struct {
		score float64
		want  detection.RiskLevel
	}{
		{0, detection.RiskLow}, {2.99, detection.RiskLow},
		{3, detection.RiskMedium}, {5.99, detection.RiskMedium},
		{6, detection.RiskHigh}, {9.99, detection.RiskHigh},
		{10, detection.RiskCritical},
	}
	for _, testCase := range cases {
		if got := detection.RiskLevelForScore(testCase.score); got != testCase.want {
			t.Fatalf("RiskLevelForScore(%v)=%s, want %s", testCase.score, got, testCase.want)
		}
	}
	if got := detection.RaiseRiskLevel(detection.RiskHigh, detection.RiskMedium); got != detection.RiskHigh {
		t.Fatalf("accumulated risk must not downgrade base level, got %s", got)
	}
	if got := detection.RaiseRiskLevel(detection.RiskMedium, detection.RiskHigh); got != detection.RiskHigh {
		t.Fatalf("accumulated risk must raise level, got %s", got)
	}
}

func TestAccumulateRiskDeduplicatesRulesAndRespectsWindow(t *testing.T) {
	at := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	history := []detection.RiskRecord{
		{RuleID: "R-HIGH", RiskLevel: detection.RiskHigh, Contribution: 3, EvaluatedAt: at.Add(-time.Minute)},
		{RuleID: "R-HIGH", RiskLevel: detection.RiskHigh, Contribution: 3, EvaluatedAt: at.Add(-2 * time.Minute)},
		{RuleID: "R-MED", RiskLevel: detection.RiskMedium, Contribution: 2, EvaluatedAt: at.Add(-4 * time.Minute)},
		{RuleID: "R-OLD", RiskLevel: detection.RiskCritical, Contribution: 5, EvaluatedAt: at.Add(-6 * time.Minute)},
		{RuleID: "R-FUTURE", RiskLevel: detection.RiskCritical, Contribution: 5, EvaluatedAt: at.Add(time.Second)},
	}
	candidate := detection.RiskRecord{
		RuleID: "R-CRIT", RiskLevel: detection.RiskCritical, Contribution: 5, EvaluatedAt: at,
	}
	// R-HIGH 去重 3 + R-MED 2 + R-CRIT 5 = 10；窗口外的 R-OLD 与未来记录不计入。
	score, level := detection.AccumulateRisk(history, candidate, 5*time.Minute)
	if score != 10 || level != detection.RiskCritical {
		t.Fatalf("score=%v level=%s, want 10/CRITICAL", score, level)
	}

	sameRule := detection.RiskRecord{
		RuleID: "R-HIGH", RiskLevel: detection.RiskHigh, Contribution: 3, EvaluatedAt: at,
	}
	score, level = detection.AccumulateRisk(history, sameRule, 5*time.Minute)
	if score != 5 || level != detection.RiskHigh {
		t.Fatalf("same-rule dedup score=%v level=%s, want 5/HIGH", score, level)
	}
}

func riskResult(ruleID string, level detection.RiskLevel, at time.Time, suffix string) detection.Result {
	return detection.Result{
		ResultID:     "risk-" + suffix,
		TenantID:     "tenant-a",
		RegionID:     "region-a",
		DeviceIDHash: strings.Repeat("ab", 32),
		EventID:      "event-" + suffix,
		RuleID:       ruleID,
		RuleVersion:  "1",
		Verdict:      detection.VerdictFail,
		RiskLevel:    level,
		Confidence:   1,
		EvaluatedAt:  at,
	}
}

func TestMemoryStoreRiskAccumulationWindowAndDedup(t *testing.T) {
	at := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	store := detection.NewMemoryStore(detection.WithRiskWindow(5 * time.Minute))
	steps := []struct {
		ruleID   string
		level    detection.RiskLevel
		suffix   string
		at       time.Time
		score    float64
		levelOut detection.RiskLevel
	}{
		{"R-1", detection.RiskHigh, "1", at, 3, detection.RiskHigh},
		{"R-2", detection.RiskHigh, "2", at.Add(time.Minute), 6, detection.RiskHigh},
		{"R-3", detection.RiskHigh, "3", at.Add(2 * time.Minute), 9, detection.RiskHigh},
		{"R-4", detection.RiskHigh, "4", at.Add(3 * time.Minute), 12, detection.RiskCritical},
		// 同规则重复命中只取最大贡献，不再增加累计分。
		{"R-1", detection.RiskHigh, "5", at.Add(4 * time.Minute), 12, detection.RiskCritical},
		// 超出 5 分钟窗口后的新结果只累计自身贡献。
		{"R-5", detection.RiskMedium, "6", at.Add(10 * time.Minute), 2, detection.RiskMedium},
	}
	for _, step := range steps {
		inserted, enriched, err := store.SaveResult(context.Background(),
			riskResult(step.ruleID, step.level, step.at, step.suffix))
		if err != nil || !inserted {
			t.Fatalf("save %s: inserted=%t err=%v", step.suffix, inserted, err)
		}
		if enriched.RiskScore != step.score || enriched.RiskLevel != step.levelOut {
			t.Fatalf("step %s risk=%v/%s, want %v/%s", step.suffix,
				enriched.RiskScore, enriched.RiskLevel, step.score, step.levelOut)
		}
	}
}

func TestWriterStoreEnrichesRiskScoreInOutput(t *testing.T) {
	at := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	var buffer bytes.Buffer
	store := detection.NewWriterStore(&buffer, detection.WithRiskWindow(5*time.Minute))
	for index, rule := range []string{"R-1", "R-2"} {
		inserted, enriched, err := store.SaveResult(context.Background(),
			riskResult(rule, detection.RiskHigh, at.Add(time.Duration(index)*time.Minute), rule))
		if err != nil || !inserted || enriched.RiskScore != float64((index+1)*3) {
			t.Fatalf("save %s: inserted=%t enriched=%+v err=%v", rule, inserted, enriched, err)
		}
	}
	lines := strings.Split(strings.TrimSpace(buffer.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[1], `"risk_score":6`) {
		t.Fatalf("writer output risk_score missing: %s", buffer.String())
	}
}

func TestRuntimeReturnsAndEmitsAccumulatedRisk(t *testing.T) {
	rules := loadRules(t, map[string]string{"usb.json": usbRule, "net.json": networkRule})
	engine := newEngine(t, rules)
	emitter := &captureEmitter{}
	runtime := detection.NewRuntime(engine, detection.NewMemoryStore(detection.WithRiskWindow(5*time.Minute)),
		emitter, detection.NewStats(time.Second))

	results, err := runtime.EvaluateResults(context.Background(), testEvent())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("results = %d, want 2", len(results))
	}
	if results[0].RiskScore != 3 || results[1].RiskScore != 5 {
		t.Fatalf("accumulated risk scores = %v/%v, want 3/5", results[0].RiskScore, results[1].RiskScore)
	}
	emitter.mu.Lock()
	emitted := append([]detection.Result(nil), emitter.results...)
	emitter.mu.Unlock()
	if len(emitted) != 2 || emitted[1].RiskScore != 5 {
		t.Fatalf("emitted results = %+v", emitted)
	}
	event := detection.NewCloudEvent(emitted[1])
	if event.Data.RiskScore != 5 {
		t.Fatalf("cloud event risk_score = %v, want 5", event.Data.RiskScore)
	}
}
