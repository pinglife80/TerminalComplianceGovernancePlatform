package detection_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/detection"
	"github.com/tcgp/data-plane/internal/ingest"
)

type fixedHistory struct {
	items []map[string]any
}

func (h fixedHistory) Within(string, string, string, time.Time, time.Time) []map[string]any {
	return h.items
}

func ruleWithWhen(id string, when any) string {
	body := map[string]any{
		"id":         id,
		"name":       "谓词覆盖规则",
		"version":    1,
		"dslVersion": 1,
		"scope":      map[string]any{"tenant": "*", "region": "*"},
		"when":       when,
		"risk":       "MEDIUM",
		"action":     map[string]any{"type": "RATE_LIMIT", "target": "device"},
		"window":     map[string]any{"cooldown": "2m"},
	}
	encoded, _ := json.Marshal(body)
	return string(encoded)
}

func evaluateRule(t *testing.T, id string, when any, options detection.EngineOptions, event ingest.NormalizedEvent) detection.Result {
	t.Helper()
	if options.TenantID == "" {
		options.TenantID = "tenant-local"
	}
	if options.RegionID == "" {
		options.RegionID = "region-local"
	}
	if options.Deriver == nil {
		options.Deriver = testDeriver(t)
	}
	if options.Budget == 0 {
		options.Budget = time.Second
	}
	if options.Now == nil {
		options.Now = func() time.Time { return time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC) }
	}
	rules := loadRules(t, map[string]string{"case.json": ruleWithWhen(id, when)})
	options.Rules = rules
	engine, err := detection.NewEngine(options)
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	results, err := engine.Evaluate(context.Background(), event)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("results=%d, want 1", len(results))
	}
	return results[0]
}

func TestPredicateOperatorsAndEvidenceRedaction(t *testing.T) {
	event := testEvent()
	event.Fields["event"].(map[string]any)["bytes"] = 2048
	event.Fields["device"].(map[string]any)["hostname"] = "FIN-WS-014-01"
	event.Fields["device"].(map[string]any)["os"] = "windows"
	event.Fields["device"].(map[string]any)["mac"] = "00:00:5e:00:53:01"
	event.Fields["device"].(map[string]any)["group"] = "finance"
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)

	cases := []struct {
		name    string
		when    any
		options detection.EngineOptions
		want    detection.Verdict
	}{
		{
			name: "in_list matches static list",
			when: map[string]any{"in_list": map[string]any{"list": "trusted_storage", "field": "device.type"}},
			options: detection.EngineOptions{
				Lists: detection.StaticLists{"trusted_storage": {"storage", "nas"}},
			},
			want: detection.VerdictFail,
		},
		{
			name: "in_list rejects non member",
			when: map[string]any{"in_list": map[string]any{"list": "trusted_storage", "field": "device.type"}},
			options: detection.EngineOptions{
				Lists: detection.StaticLists{"trusted_storage": {"nas"}},
			},
			want: detection.VerdictPass,
		},
		{
			name:    "in_list without catalog is unknown",
			when:    map[string]any{"in_list": map[string]any{"list": "trusted_storage", "field": "device.type"}},
			options: detection.EngineOptions{},
			want:    detection.VerdictUnknown,
		},
		{
			name:    "in_list missing list is unknown",
			when:    map[string]any{"in_list": map[string]any{"list": "missing", "field": "device.type"}},
			options: detection.EngineOptions{Lists: detection.StaticLists{"trusted_storage": {"storage"}}},
			want:    detection.VerdictUnknown,
		},
		{
			name:    "time_window count matches non empty history",
			when:    map[string]any{"time_window": map[string]any{"size": "10m", "agg": "count"}},
			options: detection.EngineOptions{History: fixedHistory{items: []map[string]any{{"a": 1}}}},
			want:    detection.VerdictFail,
		},
		{
			name:    "time_window rate matches non empty history",
			when:    map[string]any{"time_window": map[string]any{"size": "10m", "agg": "rate"}},
			options: detection.EngineOptions{History: fixedHistory{items: []map[string]any{{"a": 1}}}},
			want:    detection.VerdictFail,
		},
		{
			name: "time_window sum matches positive bytes",
			when: map[string]any{"time_window": map[string]any{"size": "10m", "agg": "sum"}},
			options: detection.EngineOptions{History: fixedHistory{items: []map[string]any{
				{"event": map[string]any{"bytes": 100}},
				{"event": map[string]any{"bytes": 50}},
			}}},
			want: detection.VerdictFail,
		},
		{
			name: "time_window sum ignores non numeric bytes",
			when: map[string]any{"time_window": map[string]any{"size": "10m", "agg": "sum"}},
			options: detection.EngineOptions{History: fixedHistory{items: []map[string]any{
				{"event": map[string]any{"bytes": "x"}},
			}}},
			want: detection.VerdictPass,
		},
		{
			name: "time_window distinct matches dst_ip",
			when: map[string]any{"time_window": map[string]any{"size": "10m", "agg": "distinct"}},
			options: detection.EngineOptions{History: fixedHistory{items: []map[string]any{
				{"event": map[string]any{"dst_ip": "192.0.2.10"}},
			}}},
			want: detection.VerdictFail,
		},
		{
			name:    "time_window empty history is pass",
			when:    map[string]any{"time_window": map[string]any{"size": "10m", "agg": "count"}},
			options: detection.EngineOptions{History: fixedHistory{}},
			want:    detection.VerdictPass,
		},
		{
			name:    "time_window without history is unknown",
			when:    map[string]any{"time_window": map[string]any{"size": "10m", "agg": "count"}},
			options: detection.EngineOptions{},
			want:    detection.VerdictUnknown,
		},
		{
			name: "not wraps child",
			when: map[string]any{"not": map[string]any{"field": "device.authorized", "op": "eq", "value": true}},
			want: detection.VerdictFail,
		},
		{
			name: "any matches one branch",
			when: map[string]any{"any": []any{
				map[string]any{"field": "device.type", "op": "eq", "value": "printer"},
				map[string]any{"field": "device.os", "op": "eq", "value": "windows"},
			}},
			want: detection.VerdictFail,
		},
		{
			name: "in operator matches enum",
			when: map[string]any{"field": "device.type", "op": "in", "value": []any{"storage", "nas"}},
			want: detection.VerdictFail,
		},
		{
			name: "in operator no match",
			when: map[string]any{"field": "device.type", "op": "in", "value": []any{"printer"}},
			want: detection.VerdictPass,
		},
		{
			name: "matches regex",
			when: map[string]any{"field": "device.hostname", "op": "matches", "value": "FIN-.*"},
			want: detection.VerdictFail,
		},
		{
			name: "matches regex no hit",
			when: map[string]any{"field": "device.hostname", "op": "matches", "value": "MAC-.*"},
			want: detection.VerdictPass,
		},
		{
			name: "mac regex redacted in evidence",
			when: map[string]any{"field": "device.mac", "op": "matches", "value": "00:00:5e:00:53:01"},
			want: detection.VerdictFail,
		},
		{
			name: "exists true",
			when: map[string]any{"field": "device.os", "op": "exists", "value": true},
			want: detection.VerdictFail,
		},
		{
			name: "exists missing field",
			when: map[string]any{"field": "security.av_installed", "op": "exists", "value": true},
			want: detection.VerdictPass,
		},
		{
			name: "number ordering gt",
			when: map[string]any{"field": "event.bytes", "op": "gt", "value": 1000},
			want: detection.VerdictFail,
		},
		{
			name: "number ordering le",
			when: map[string]any{"field": "event.bytes", "op": "le", "value": 2048},
			want: detection.VerdictFail,
		},
		{
			name: "number ordering ge no match",
			when: map[string]any{"field": "event.bytes", "op": "ge", "value": 9999},
			want: detection.VerdictPass,
		},
		{
			name: "datetime ordering ge",
			when: map[string]any{"field": "event.timestamp", "op": "ge", "value": "2026-12-18T09:00:00Z"},
			want: detection.VerdictFail,
		},
		{
			name: "datetime ordering lt no match",
			when: map[string]any{"field": "event.timestamp", "op": "lt", "value": "2026-12-18T09:00:00Z"},
			want: detection.VerdictPass,
		},
		{
			name: "ne bool match",
			when: map[string]any{"field": "device.online", "op": "ne", "value": false},
			want: detection.VerdictUnknown,
		},
		{
			name: "cidr invalid source returns pass",
			when: map[string]any{"field": "event.src_ip", "op": "cidr", "value": "198.51.100.0/24"},
			want: detection.VerdictPass,
		},
		{
			name:    "device group scope applies",
			when:    map[string]any{"field": "device.type", "op": "eq", "value": "storage"},
			options: detection.EngineOptions{},
			want:    detection.VerdictFail,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			result := evaluateRule(t, "R-PRED-001", testCase.when, testCase.options, event)
			if result.Verdict != testCase.want {
				t.Fatalf("verdict=%s want=%s evidence=%v", result.Verdict, testCase.want, result.MatchedEvidence)
			}
			for _, item := range result.MatchedEvidence {
				if strings.Contains(item, "00:00:5e:00:53:01") || strings.Contains(item, "192.0.2.3") {
					t.Fatalf("evidence leaked L3 plaintext: %v", result.MatchedEvidence)
				}
			}
		})
	}
	if now.IsZero() {
		t.Fatal("unreachable")
	}
}

func TestTimeWindowUsesHistoryInterfaceAndEngineValidation(t *testing.T) {
	event := testEvent()
	result := evaluateRule(t, "R-PRED-002",
		map[string]any{"time_window": map[string]any{"size": "5m", "agg": "count"}},
		detection.EngineOptions{History: fixedHistory{items: []map[string]any{{"event": map[string]any{"bytes": 1}}}}},
		event)
	if result.Verdict != detection.VerdictFail {
		t.Fatalf("time window result=%+v", result)
	}

	deriver := testDeriver(t)
	cases := []detection.EngineOptions{
		{TenantID: "", RegionID: "r", Deriver: deriver, Rules: nil},
		{TenantID: "t", RegionID: "", Deriver: deriver, Rules: nil},
		{TenantID: "t", RegionID: "r", Deriver: nil, Rules: nil},
	}
	for _, options := range cases {
		if _, err := detection.NewEngine(options); err == nil {
			t.Fatalf("invalid engine options must fail: %+v", options)
		}
	}
}

func TestRuleScopeAndTimeWindowAndInvalidDSL(t *testing.T) {
	rules := loadRules(t, map[string]string{"scope.json": `{
	  "id": "R-SCOPE-001", "name": "作用域测试", "version": 1, "dslVersion": 1,
	  "scope": {"tenant": "*", "region": "region-b", "deviceGroup": "finance"},
	  "when": {"field": "device.type", "op": "eq", "value": "storage"},
	  "risk": "LOW", "action": {"type": "ALLOW", "target": "device"},
	  "window": {"cooldown": "2m",
	    "effective": {"from": "2026-01-01T00:00:00Z", "to": "2026-12-31T23:59:59Z"}}
	}`})
	engine, err := detection.NewEngine(detection.EngineOptions{
		TenantID: "tenant-local", RegionID: "region-a", Rules: rules, Deriver: testDeriver(t),
		Now: func() time.Time { return time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	results, err := engine.Evaluate(context.Background(), testEvent())
	if err != nil || len(results) != 0 {
		t.Fatalf("other region results=%+v err=%v", results, err)
	}
	engine, err = detection.NewEngine(detection.EngineOptions{
		TenantID: "tenant-local", RegionID: "region-b", Rules: rules, Deriver: testDeriver(t),
		Now: func() time.Time { return time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	event := testEvent()
	event.Fields["device"].(map[string]any)["group"] = "finance"
	results, err = engine.Evaluate(context.Background(), event)
	if err != nil || len(results) != 1 || results[0].Verdict != detection.VerdictFail {
		t.Fatalf("matching scope results=%+v err=%v", results, err)
	}
	expired, err := detection.NewEngine(detection.EngineOptions{
		TenantID: "tenant-local", RegionID: "region-b", Rules: rules, Deriver: testDeriver(t),
		Now: func() time.Time { return time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("new expired engine: %v", err)
	}
	results, err = expired.Evaluate(context.Background(), event)
	if err != nil || len(results) != 0 {
		t.Fatalf("expired results=%+v err=%v", results, err)
	}

	for _, testCase := range []struct {
		name string
		raw  string
	}{
		{"bad id", `{"id":"BAD","name":"x","version":1,"dslVersion":1,"scope":{"tenant":"*"},"when":{"field":"device.type","op":"eq","value":"storage"},"risk":"LOW","action":{"type":"ALLOW"},"window":{"cooldown":"2m"}}`},
		{"empty name", `{"id":"R-BAD-001","name":"","version":1,"dslVersion":1,"scope":{"tenant":"*"},"when":{"field":"device.type","op":"eq","value":"storage"},"risk":"LOW","action":{"type":"ALLOW"},"window":{"cooldown":"2m"}}`},
		{"bad version", `{"id":"R-BAD-001","name":"x","version":0,"dslVersion":1,"scope":{"tenant":"*"},"when":{"field":"device.type","op":"eq","value":"storage"},"risk":"LOW","action":{"type":"ALLOW"},"window":{"cooldown":"2m"}}`},
		{"bad dsl", `{"id":"R-BAD-001","name":"x","version":1,"dslVersion":2,"scope":{"tenant":"*"},"when":{"field":"device.type","op":"eq","value":"storage"},"risk":"LOW","action":{"type":"ALLOW"},"window":{"cooldown":"2m"}}`},
		{"bad tenant scope", `{"id":"R-BAD-001","name":"x","version":1,"dslVersion":1,"scope":{"tenant":"a b"},"when":{"field":"device.type","op":"eq","value":"storage"},"risk":"LOW","action":{"type":"ALLOW"},"window":{"cooldown":"2m"}}`},
		{"bad region scope", `{"id":"R-BAD-001","name":"x","version":1,"dslVersion":1,"scope":{"tenant":"*","region":"a b"},"when":{"field":"device.type","op":"eq","value":"storage"},"risk":"LOW","action":{"type":"ALLOW"},"window":{"cooldown":"2m"}}`},
		{"bad group scope", `{"id":"R-BAD-001","name":"x","version":1,"dslVersion":1,"scope":{"tenant":"*","deviceGroup":"a b"},"when":{"field":"device.type","op":"eq","value":"storage"},"risk":"LOW","action":{"type":"ALLOW"},"window":{"cooldown":"2m"}}`},
		{"bad risk", `{"id":"R-BAD-001","name":"x","version":1,"dslVersion":1,"scope":{"tenant":"*"},"when":{"field":"device.type","op":"eq","value":"storage"},"risk":"EXTREME","action":{"type":"ALLOW"},"window":{"cooldown":"2m"}}`},
		{"missing action", `{"id":"R-BAD-001","name":"x","version":1,"dslVersion":1,"scope":{"tenant":"*"},"when":{"field":"device.type","op":"eq","value":"storage"},"risk":"LOW","action":{},"window":{"cooldown":"2m"}}`},
		{"bad cooldown", `{"id":"R-BAD-001","name":"x","version":1,"dslVersion":1,"scope":{"tenant":"*"},"when":{"field":"device.type","op":"eq","value":"storage"},"risk":"LOW","action":{"type":"ALLOW"},"window":{"cooldown":"30s"}}`},
		{"bad effective", `{"id":"R-BAD-001","name":"x","version":1,"dslVersion":1,"scope":{"tenant":"*"},"when":{"field":"device.type","op":"eq","value":"storage"},"risk":"LOW","action":{"type":"ALLOW"},"window":{"cooldown":"2m","effective":{"from":"2026-12-31T00:00:00Z","to":"2026-01-01T00:00:00Z"}}}`},
		{"bad when", `{"id":"R-BAD-001","name":"x","version":1,"dslVersion":1,"scope":{"tenant":"*"},"when":{"field":"unknown.field","op":"eq","value":"x"},"risk":"LOW","action":{"type":"ALLOW"},"window":{"cooldown":"2m"}}`},
		{"bad in_list", `{"id":"R-BAD-001","name":"x","version":1,"dslVersion":1,"scope":{"tenant":"*"},"when":{"in_list":{"list":"","field":"device.type"}},"risk":"LOW","action":{"type":"ALLOW"},"window":{"cooldown":"2m"}}`},
		{"bad time window", `{"id":"R-BAD-001","name":"x","version":1,"dslVersion":1,"scope":{"tenant":"*"},"when":{"time_window":{"size":"2d","agg":"max"}},"risk":"LOW","action":{"type":"ALLOW"},"window":{"cooldown":"2m"}}`},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "rule.json"), []byte(testCase.raw), 0o600); err != nil {
				t.Fatalf("write rule: %v", err)
			}
			if _, err := detection.LoadAndCompile(dir); err == nil {
				t.Fatalf("invalid rule must fail: %s", testCase.name)
			}
		})
	}

	for _, value := range []string{"1s", "2m", "3h", "1d"} {
		if _, ok := detection.ParseDuration(value); !ok {
			t.Fatalf("duration %q should be valid", value)
		}
	}
	for _, value := range []string{"0s", "1x", "abc", ""} {
		if _, ok := detection.ParseDuration(value); ok {
			t.Fatalf("duration %q should be invalid", value)
		}
	}
}
