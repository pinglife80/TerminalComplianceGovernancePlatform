package autoblock

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/behavior"
	"github.com/tcgp/data-plane/internal/detection"
	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/lists"
)

type fakeAppender struct {
	inputs []lists.EntryInput
	listID string
	err    error
}

func (f *fakeAppender) AutoBlockEntry(
	_ context.Context, _ lists.Scope, _ string, listID string, input lists.EntryInput,
) (lists.BatchResult, error) {
	f.listID = listID
	f.inputs = append(f.inputs, input)
	if f.err != nil {
		return lists.BatchResult{}, f.err
	}
	return lists.BatchResult{Created: 1}, nil
}

func testEvent() ingest.NormalizedEvent {
	return ingest.NormalizedEvent{
		EventID: "evt-1",
		DeviceKeys: []ingest.DeviceKey{
			{Type: "mac", Value: "00:00:5e:00:53:01", Priority: 1},
			{Type: "ip_hostname", Value: "10.20.30.40|host-1", Priority: 4},
		},
	}
}

func TestParseConfigValidationFR_POL_05(t *testing.T) {
	config, err := ParseConfig(" lst-1 ", " IP ", 2*time.Hour, true, "R-IDS-, R-THREAT-", true, true)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if config.ListID != "lst-1" || config.Field != "ip" || config.TTL != 2*time.Hour ||
		!config.Compliance || len(config.ThreatRulePrefixes) != 2 || !config.BehaviorAnomaly {
		t.Fatalf("config=%+v", config)
	}
	if _, err := ParseConfig("", "ip", time.Hour, true, "", false, true); err == nil {
		t.Fatal("enabled config requires list id")
	}
	if _, err := ParseConfig("lst", "hostname", time.Hour, true, "", false, false); err == nil {
		t.Fatal("invalid field must fail")
	}
	if _, err := ParseConfig("lst", "ip", 10*time.Second, true, "", false, false); err == nil {
		t.Fatal("too short ttl must fail")
	}
	disabled, err := ParseConfig("", "mac", 0, true, "", false, false)
	if err != nil || disabled.Enabled || disabled.Field != "mac" || disabled.TTL != defaultTTL {
		t.Fatalf("disabled config=%+v err=%v", disabled, err)
	}
}

func TestObserveComplianceThreatAndBehaviorAnomalyFR_POL_05(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	appender := &fakeAppender{}
	cfg, err := ParseConfig("lst-1", "ip", time.Hour, true, "R-IDS-", false, true)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	service, err := NewService(cfg, appender, "tenant-a", "region-a", nil, func() time.Time { return now })
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	event := testEvent()
	results := []detection.Result{
		{ResultID: "res-1", RuleID: "R-USB-001", RuleVersion: "1", Verdict: detection.VerdictPass},
		{ResultID: "res-2", RuleID: "R-USB-001", RuleVersion: "1", Verdict: detection.VerdictFail},
		{ResultID: "res-3", RuleID: "R-IDS-001", RuleVersion: "2", Verdict: detection.VerdictFail},
	}
	service.ObserveResults(context.Background(), event, results)
	if len(appender.inputs) != 2 || appender.listID != "lst-1" {
		t.Fatalf("inputs=%+v list=%s", appender.inputs, appender.listID)
	}
	first := appender.inputs[0]
	if first.Value != "10.20.30.40" || first.Source != lists.SourceCompliance ||
		first.ExpireAt == nil || !first.ExpireAt.Equal(now.Add(time.Hour)) ||
		!strings.Contains(first.Reason, "rule=R-USB-001") ||
		!strings.Contains(first.Reason, "trigger=COMPLIANCE") {
		t.Fatalf("compliance input=%+v", first)
	}
	second := appender.inputs[1]
	if second.Source != lists.SourceThreat || !strings.Contains(second.Reason, "trigger=THREAT") {
		t.Fatalf("threat input=%+v", second)
	}
	if strings.Contains(first.Reason, "10.20.30.40") || strings.Contains(first.Reason, "host-1") {
		t.Fatalf("auto-block reason leaked L3 plaintext: %q", first.Reason)
	}

	// 行为异常默认关闭（FR-AI-04），不触发名单写入；显式开启后按 mac/ip 字段写入 Source=ANOMALY。
	anomaly := behavior.AnomalyAlert{
		DeviceIDHash: strings.Repeat("a", 64), DeviceKeys: event.DeviceKeys,
		ModelName: "behavior-baseline", ModelVersion: 2, Score: 0.91,
	}
	if err := service.ObserveAnomaly(context.Background(), anomaly); err != nil {
		t.Fatalf("default anomaly observe: %v", err)
	}
	if len(appender.inputs) != 2 {
		t.Fatalf("behavior anomaly must not auto-block by default, got %d", len(appender.inputs))
	}
	cfg.BehaviorAnomaly = true
	service, err = NewService(cfg, appender, "tenant-a", "region-a", nil, func() time.Time { return now })
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	if err := service.ObserveAnomaly(context.Background(), anomaly); err != nil {
		t.Fatalf("anomaly observe: %v", err)
	}
	if len(appender.inputs) != 3 || appender.inputs[2].Source != lists.SourceAnomaly ||
		!strings.Contains(appender.inputs[2].Reason, "trigger=ANOMALY") {
		t.Fatalf("anomaly input=%+v", appender.inputs)
	}

	// 字段选择 mac 时提取非随机 MAC，而不是 ip_hostname。
	macCfg, err := ParseConfig("lst-1", "mac", time.Hour, true, "", false, true)
	if err != nil {
		t.Fatalf("parse mac: %v", err)
	}
	macAppender := &fakeAppender{}
	macService, err := NewService(macCfg, macAppender, "tenant-a", "region-a", nil, func() time.Time { return now })
	if err != nil {
		t.Fatalf("new mac service: %v", err)
	}
	macService.ObserveResults(context.Background(), event, results[1:2])
	if len(macAppender.inputs) != 1 || macAppender.inputs[0].Value != "00:00:5e:00:53:01" {
		t.Fatalf("mac inputs=%+v", macAppender.inputs)
	}
}

func TestObserveSkipsMissingValueAndCountsErrorsFR_POL_05(t *testing.T) {
	cfg, err := ParseConfig("lst-1", "ip", time.Hour, true, "", false, true)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	appender := &fakeAppender{err: errors.New("list unavailable")}
	service, err := NewService(cfg, appender, "tenant-a", "region-a", nil, nil)
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	result := detection.Result{ResultID: "res-1", RuleID: "R-USB-001", RuleVersion: "1", Verdict: detection.VerdictFail}
	service.ObserveResults(context.Background(), testEvent(), []detection.Result{result})
	if snap := service.Stats().Snapshot(); snap.Triggers != 1 || snap.Errors != 1 {
		t.Fatalf("stats=%+v", snap)
	}
	event := testEvent()
	event.DeviceKeys = []ingest.DeviceKey{{Type: "hostname", Value: "host-1"}}
	service.ObserveResults(context.Background(), event, []detection.Result{result})
	if snap := service.Stats().Snapshot(); snap.Skipped != 1 {
		t.Fatalf("skip stats=%+v", snap)
	}
	// 未启用时 Observed 方法为无副作用。
	disabledCfg := Config{Enabled: false, Field: "ip", TTL: time.Hour}
	disabled, err := NewService(disabledCfg, appender, "tenant-a", "region-a", nil, nil)
	if err != nil {
		t.Fatalf("new disabled: %v", err)
	}
	before := len(appender.inputs)
	disabled.ObserveResults(context.Background(), testEvent(), []detection.Result{result})
	if len(appender.inputs) != before {
		t.Fatal("disabled service must not write lists")
	}
}
