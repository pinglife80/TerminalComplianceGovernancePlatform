package detection_test

import (
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/detection"
)

// FR-DET-03：规则函数库提供 ip_in_range、mac_oui、in_list、today/now/ago 与时间窗聚合。
func TestRelativeTimeAndFunctionAliasesFR_DET_03(t *testing.T) {
	event := testEvent()
	event.Time = time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	event.Fields["device"].(map[string]any)["mac"] = "00:00:5e:00:53:01"
	event.Fields["event"].(map[string]any)["src_ip"] = "10.20.30.40"

	cases := []struct {
		name string
		when any
		want detection.Verdict
	}{
		{
			name: "ip_in_range alias matches CIDR",
			when: map[string]any{"field": "event.src_ip", "op": "ip_in_range", "value": "10.20.30.0/24"},
			want: detection.VerdictFail,
		},
		{
			name: "ip_in_range alias rejects outside CIDR",
			when: map[string]any{"field": "event.src_ip", "op": "ip_in_range", "value": "198.51.100.0/24"},
			want: detection.VerdictPass,
		},
		{
			name: "mac_oui matches colon format",
			when: map[string]any{"field": "device.mac", "op": "mac_oui", "value": "00:00:5E"},
			want: detection.VerdictFail,
		},
		{
			name: "mac_oui matches compact lowercase",
			when: map[string]any{"field": "device.mac", "op": "mac_oui", "value": "00005e"},
			want: detection.VerdictFail,
		},
		{
			name: "mac_oui rejects other vendor",
			when: map[string]any{"field": "device.mac", "op": "mac_oui", "value": "00:1a:2b"},
			want: detection.VerdictPass,
		},
		{
			name: "now function compares event time",
			when: map[string]any{"field": "event.timestamp", "op": "eq", "value": map[string]any{"fn": "now"}},
			want: detection.VerdictFail,
		},
		{
			name: "ago function relative to event time",
			when: map[string]any{"field": "event.timestamp", "op": "ge", "value": map[string]any{"fn": "ago", "duration": "24h"}},
			want: detection.VerdictFail,
		},
		{
			name: "ago function rejects too recent boundary",
			when: map[string]any{"field": "event.timestamp", "op": "lt", "value": map[string]any{"fn": "ago", "duration": "1h"}},
			want: detection.VerdictPass,
		},
		{
			name: "today function UTC start of day",
			when: map[string]any{"field": "event.timestamp", "op": "ge", "value": map[string]any{"fn": "today"}},
			want: detection.VerdictFail,
		},
		{
			name: "today function with timezone",
			when: map[string]any{"field": "event.timestamp", "op": "ge", "value": map[string]any{"fn": "today", "timezone": "Asia/Shanghai"}},
			want: detection.VerdictFail,
		},
		{
			name: "today timezone rejects before local midnight",
			when: map[string]any{"field": "event.timestamp", "op": "lt", "value": map[string]any{"fn": "today", "timezone": "Pacific/Kiritimati"}},
			want: detection.VerdictPass,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			result := evaluateRule(t, "R-PRED-003", testCase.when, detection.EngineOptions{}, event)
			if result.Verdict != testCase.want {
				t.Fatalf("verdict=%s want=%s evidence=%v", result.Verdict, testCase.want, result.MatchedEvidence)
			}
		})
	}
}

func TestInvalidRelativeTimeAndFunctionAliasesFR_DET_03(t *testing.T) {
	cases := []struct {
		name string
		when any
	}{
		{"unknown time function", map[string]any{"field": "event.timestamp", "op": "ge", "value": map[string]any{"fn": "yesterday"}}},
		{"timezone on now", map[string]any{"field": "event.timestamp", "op": "ge", "value": map[string]any{"fn": "now", "timezone": "UTC"}}},
		{"duration on today", map[string]any{"field": "event.timestamp", "op": "ge", "value": map[string]any{"fn": "today", "duration": "1h"}}},
		{"ago without duration", map[string]any{"field": "event.timestamp", "op": "ge", "value": map[string]any{"fn": "ago"}}},
		{"ago invalid duration", map[string]any{"field": "event.timestamp", "op": "ge", "value": map[string]any{"fn": "ago", "duration": "0m"}}},
		{"today invalid timezone", map[string]any{"field": "event.timestamp", "op": "ge", "value": map[string]any{"fn": "today", "timezone": "Mars/Olympus"}}},
		{"mac_oui invalid value", map[string]any{"field": "device.mac", "op": "mac_oui", "value": "zz:zz:zz"}},
		{"mac_oui wrong field", map[string]any{"field": "device.type", "op": "mac_oui", "value": "00:00:5e"}},
		{"ip_in_range wrong field", map[string]any{"field": "device.type", "op": "ip_in_range", "value": "10.0.0.0/8"}},
		{"ip_in_range invalid cidr", map[string]any{"field": "event.src_ip", "op": "ip_in_range", "value": "not-a-cidr"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := detection.CompileRuleJSON([]byte(ruleWithWhen("R-PRED-004", testCase.when))); err == nil {
				t.Fatalf("expected rule compilation failure for %s", testCase.name)
			}
		})
	}
}
