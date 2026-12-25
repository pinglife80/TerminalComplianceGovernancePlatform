package rulesync

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/normalize"
)

// FR-NRM-01/§5.2：标准化映射配置经配置版本下发，支持热更新、拒绝非法版本与回滚。
func TestSyncNormalizationMappingHotUpdateRejectInvalidAndRollback(t *testing.T) {
	now := time.Date(2026, 12, 24, 2, 0, 0, 0, time.UTC)
	contentV1 := json.RawMessage(`{
		"sourceType":"HTTP_PULL","version":1,
		"enumMap":{"device.type":{"laptop":"WORKSTATION"}},
		"unitMap":{"event.bytes":{"from":"KB","to":"B"}},
		"timezone":"Asia/Shanghai"
	}`)
	contentV2 := json.RawMessage(`{
		"sourceType":"HTTP_PULL","version":2,
		"enumMap":{"device.type":{"laptop":"NOTEBOOK"}},
		"timezone":"Asia/Shanghai"
	}`)
	checksumV1, err := CanonicalChecksum(contentV1)
	if err != nil {
		t.Fatalf("checksum v1: %v", err)
	}
	checksumV2, err := CanonicalChecksum(contentV2)
	if err != nil {
		t.Fatalf("checksum v2: %v", err)
	}
	invalidContent := json.RawMessage(`{
		"sourceType":"HTTP_PULL","version":3,
		"unitMap":{"event.bytes":{"from":"KB","to":"S"}}
	}`)
	checksumInvalid, err := CanonicalChecksum(invalidContent)
	if err != nil {
		t.Fatalf("checksum invalid: %v", err)
	}
	config := func(id string, outerVersion int, checksum string, content json.RawMessage) DesiredConfig {
		return DesiredConfig{
			ConfigID: id, Type: "NORMALIZATION", Scope: "source:HTTP_PULL",
			Version: outerVersion, Checksum: checksum, ContentRef: "config://" + id + "/v1",
			Content: content, RolloutMode: "FULL", Status: "PUBLISHED",
		}
	}

	var mu sync.Mutex
	current := []DesiredConfig{config("cfg-map-v1", 1, checksumV1, contentV1)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/v1/rules:desired-state" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		configs := append([]DesiredConfig(nil), current...)
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(DesiredState{
			TenantID: testTenant, RegionID: testRegion, Configs: configs,
		})
	}))
	defer server.Close()

	registry := normalize.NewRegistry()
	normalizer := normalize.New()
	normalizer.Mappings = registry
	normalizer.Now = func() time.Time { return now }

	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	actualPath := filepath.Join(dir, "actual.json")
	client, err := NewClient(server.URL, testTenant, testRegion, time.Second)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	worker, err := NewWorker(Options{
		Client: client, Applier: &configTestApplier{}, Mappings: registry,
		StatePath: statePath, ActualSnapshotPath: actualPath,
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("new worker: %v", err)
	}
	raw := ingest.RawEvent{
		EventID: "evt-map-sync", SourceID: "pull-map", SourceType: ingest.SourceTypeHTTPPull,
		Protocol: "http", ReceivedAt: now,
		Payload: []byte(`{"time":"2026-12-24 10:00:00","source":"edge-1",
			"mac":"00:00:5E:00:53:41","device.type":"laptop","event.bytes":2}`),
	}

	if err := worker.SyncOnce(t.Context()); err != nil {
		t.Fatalf("sync v1: %v", err)
	}
	event, err := normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize with v1 mapping: %v", err)
	}
	if event.Fields["device.type"] != "WORKSTATION" || event.Fields["event.bytes"] != float64(2000) ||
		!event.Time.Equal(time.Date(2026, 12, 24, 2, 0, 0, 0, time.UTC)) {
		t.Fatalf("v1 mapping result fields=%+v time=%s", event.Fields, event.Time)
	}

	// 热更新到 v2：映射版本切换，旧映射立即失效。
	mu.Lock()
	current = []DesiredConfig{config("cfg-map-v2", 2, checksumV2, contentV2)}
	mu.Unlock()
	if err := worker.SyncOnce(t.Context()); err != nil {
		t.Fatalf("sync v2: %v", err)
	}
	event, err = normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize with v2 mapping: %v", err)
	}
	if event.Fields["device.type"] != "NOTEBOOK" || event.Fields["event.bytes"] != json.Number("2") {
		t.Fatalf("v2 mapping result fields=%+v", event.Fields)
	}

	// 非法映射（单位量纲不匹配）被拒绝并保留当前 v2 映射。
	mu.Lock()
	current = []DesiredConfig{config("cfg-map-bad", 3, checksumInvalid, invalidContent)}
	mu.Unlock()
	if err := worker.SyncOnce(t.Context()); err != nil {
		t.Fatalf("sync invalid: %v", err)
	}
	event, err = normalizer.Normalize(raw)
	if err != nil || event.Fields["device.type"] != "NOTEBOOK" {
		t.Fatalf("invalid mapping must keep v2: fields=%+v err=%v", event.Fields, err)
	}

	// 控制面回滚（旧内容重新发布为新的配置版本）触发映射热回滚到 v1。
	mu.Lock()
	current = []DesiredConfig{config("cfg-map-rollback", 4, checksumV1, contentV1)}
	mu.Unlock()
	if err := worker.SyncOnce(t.Context()); err != nil {
		t.Fatalf("sync rollback: %v", err)
	}
	event, err = normalizer.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize after rollback: %v", err)
	}
	if event.Fields["device.type"] != "WORKSTATION" || event.Fields["event.bytes"] != float64(2000) {
		t.Fatalf("rollback mapping result fields=%+v", event.Fields)
	}
	actual := readActual(t, actualPath)
	if len(actual.Configs) != 1 || actual.Configs[0].Version != 4 ||
		actual.Configs[0].Checksum != checksumV1 {
		t.Fatalf("actual config after rollback=%+v", actual.Configs)
	}

	// 离线重启后从本地状态恢复映射配置。
	offlineClient, err := NewClient("http://127.0.0.1:1", testTenant, testRegion, 200*time.Millisecond)
	if err != nil {
		t.Fatalf("offline client: %v", err)
	}
	restoredRegistry := normalize.NewRegistry()
	restoredNormalizer := normalize.New()
	restoredNormalizer.Mappings = restoredRegistry
	restoredNormalizer.Now = func() time.Time { return now }
	if _, err := NewWorker(Options{
		Client: offlineClient, Applier: &configTestApplier{}, Mappings: restoredRegistry,
		StatePath: statePath, ActualSnapshotPath: actualPath,
	}); err != nil {
		t.Fatalf("restore worker: %v", err)
	}
	restoredEvent, err := restoredNormalizer.Normalize(raw)
	if err != nil || restoredEvent.Fields["device.type"] != "WORKSTATION" {
		t.Fatalf("restored mapping fields=%+v err=%v", restoredEvent.Fields, err)
	}
}
