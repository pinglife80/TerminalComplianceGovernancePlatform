package normalize

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

// FR-NRM-01/§5.2：映射配置按源类型版本化，支持字段映射、枚举/单位/时区归一与热更新回滚。
func TestParseMappingConfigValidation(t *testing.T) {
	valid := `{
		"sourceType":"http_pull",
		"version":2,
		"fieldMap":{"ts_text":"time","sev":"severity"},
		"enumMap":{"device.type":{"laptop":"WORKSTATION"}},
		"unitMap":{"event.bytes":{"from":"KB","to":"B"}},
		"timezone":"Asia/Shanghai"
	}`
	mapping, err := ParseMappingConfig(json.RawMessage(valid), "source:HTTP_PULL")
	if err != nil {
		t.Fatalf("parse valid mapping: %v", err)
	}
	if mapping.SourceType != "HTTP_PULL" || mapping.Version != 2 ||
		mapping.FieldMap["ts_text"] != "time" || mapping.Timezone != "Asia/Shanghai" {
		t.Fatalf("mapping=%+v", mapping)
	}

	cases := []struct {
		name    string
		content string
		scope   string
	}{
		{name: "bad scope", content: valid, scope: "region:r1"},
		{name: "scope mismatch", content: valid, scope: "source:SYSLOG"},
		{name: "unknown field", content: `{"sourceType":"SYSLOG","version":1,"unknown":true}`, scope: "source:SYSLOG"},
		{name: "zero version", content: `{"sourceType":"SYSLOG","version":0}`, scope: "source:SYSLOG"},
		{name: "chained field map", content: `{"sourceType":"SYSLOG","version":1,"fieldMap":{"a":"b","b":"c"}}`, scope: "source:SYSLOG"},
		{name: "bad unit", content: `{"sourceType":"SYSLOG","version":1,"unitMap":{"event.bytes":{"from":"KB","to":"S"}}}`, scope: "source:SYSLOG"},
		{name: "bad timezone", content: `{"sourceType":"SYSLOG","version":1,"timezone":"Mars/Olympus"}`, scope: "source:SYSLOG"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseMappingConfig(json.RawMessage(tc.content), tc.scope); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
}

func TestNormalizerAppliesMappingAndHotUpdateRollback(t *testing.T) {
	registry := NewRegistry()
	normalizer := New()
	normalizer.Mappings = registry
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	normalizer.Now = func() time.Time { return now }

	raw := ingest.RawEvent{
		EventID: "evt-map-1", SourceID: "pull-map", SourceType: ingest.SourceTypeHTTPPull,
		Protocol: "http", ReceivedAt: now,
		Payload: []byte(`{
			"time":"2026-12-24 10:30:00",
			"source":"edge-1",
			"mac":"00:00:5E:00:53:31",
			"sev":"high",
			"device.type":"laptop",
			"event.bytes":2
		}`),
	}
	if _, err := normalizer.Normalize(raw); err == nil {
		t.Fatal("default normalization should reject naive timestamp without mapping timezone")
	}

	v1 := Mapping{
		SourceType: "HTTP_PULL", Version: 1,
		FieldMap: map[string]string{"sev": "severity"},
		EnumMap:  map[string]map[string]string{"device.type": {"laptop": "WORKSTATION"}},
		UnitMap:  map[string]UnitConversion{"event.bytes": {From: "KB", To: "B"}},
		Timezone: "Asia/Shanghai",
	}
	if err := registry.ApplyMapping(v1); err != nil {
		t.Fatalf("apply v1: %v", err)
	}
	first, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize with v1: %v", err)
	}
	wantTime := time.Date(2026, 12, 24, 2, 30, 0, 0, time.UTC)
	if !first.Time.Equal(wantTime) {
		t.Fatalf("normalized time=%s, want %s", first.Time, wantTime)
	}
	if first.Fields["severity"] != "high" || first.Fields["device.type"] != "WORKSTATION" {
		t.Fatalf("field/enum mapping=%+v", first.Fields)
	}
	if first.Fields["event.bytes"] != float64(2000) {
		t.Fatalf("unit conversion event.bytes=%v, want 2000", first.Fields["event.bytes"])
	}
	if _, exists := first.Fields["sev"]; exists {
		t.Fatalf("mapped source field leaked: %+v", first.Fields)
	}

	v2 := Mapping{
		SourceType: "HTTP_PULL", Version: 2,
		EnumMap:  map[string]map[string]string{"device.type": {"laptop": "NOTEBOOK"}},
		Timezone: "Asia/Shanghai",
	}
	if err := registry.ApplyMapping(v2); err != nil {
		t.Fatalf("apply v2: %v", err)
	}
	second, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize with v2: %v", err)
	}
	if second.Fields["device.type"] != "NOTEBOOK" || second.Fields["event.bytes"] != json.Number("2") {
		t.Fatalf("hot update v2 fields=%+v", second.Fields)
	}

	// 显式回滚到 v1 映射。
	rolled, err := registry.Rollback("http_pull")
	if err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if rolled.Version != 1 {
		t.Fatalf("rolled back version=%d, want 1", rolled.Version)
	}
	third, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize after rollback: %v", err)
	}
	if third.Fields["device.type"] != "WORKSTATION" || third.Fields["event.bytes"] != float64(2000) {
		t.Fatalf("rollback fields=%+v", third.Fields)
	}
	if _, err := registry.Rollback("http_pull"); !errors.Is(err, ErrNoRollback) {
		t.Fatalf("second rollback err=%v, want ErrNoRollback", err)
	}

	// 配置移除后恢复内置默认映射（不再接受无时区时间或执行枚举/单位归一）。
	if err := registry.ReplaceMappings(nil); err != nil {
		t.Fatalf("clear mappings: %v", err)
	}
	if _, err := normalizer.Normalize(raw); err == nil {
		t.Fatal("cleared mapping should restore default timestamp handling")
	}
}

func TestReplaceMappingsIsAtomicOnInvalidMapping(t *testing.T) {
	registry := NewRegistry()
	if err := registry.ApplyMapping(Mapping{SourceType: "SYSLOG", Version: 1}); err != nil {
		t.Fatalf("apply initial: %v", err)
	}
	err := registry.ReplaceMappings([]Mapping{
		{SourceType: "SYSLOG", Version: 2},
		{SourceType: "HTTP_PULL", Version: 1, UnitMap: map[string]UnitConversion{
			"event.bytes": {From: "KB", To: "S"},
		}},
	})
	if err == nil {
		t.Fatal("invalid mapping must fail replace")
	}
	current, ok := registry.Get("SYSLOG")
	if !ok || current.Version != 1 {
		t.Fatalf("atomic replace violated: %+v ok=%t", current, ok)
	}
	if _, ok := registry.Get("HTTP_PULL"); ok {
		t.Fatal("invalid replace must not apply any mapping")
	}
}
