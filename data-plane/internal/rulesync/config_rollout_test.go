package rulesync

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// FR-GOV-05：配置增量/灰度按稳定分桶生效，实际快照与 ACK 带灰度摘要，重复同步稳定。
func TestConfigIncrementalCanaryStableBucketingActualAndAck_FR_GOV_05(t *testing.T) {
	now := time.Date(2026, 12, 25, 1, 0, 0, 0, time.UTC)
	content := json.RawMessage(`{"format":"json","batchSize":100}`)
	checksum, err := CanonicalChecksum(content)
	if err != nil {
		t.Fatalf("checksum: %v", err)
	}
	percent := 40
	selectedGroup := findConfigGroup("cfg-inc-selected", percent, true)
	skippedGroup := findConfigGroup("cfg-inc-skipped", percent, false)
	var deviceSelected, deviceSkipped string
	for index := 0; index < 10000; index++ {
		candidate := fmt.Sprintf("device-%04d", index)
		if ConfigRolloutAllows("CANARY", intPtr(30), "cfg-region-canary", "device:"+candidate) {
			deviceSelected = candidate
		} else if deviceSkipped == "" {
			deviceSkipped = candidate
		}
		if deviceSelected != "" && deviceSkipped != "" {
			break
		}
	}
	if selectedGroup == "" || skippedGroup == "" || deviceSelected == "" || deviceSkipped == "" {
		t.Fatal("failed to find deterministic bucket subjects")
	}

	config := func(id, configType, scope, mode string, pct int) DesiredConfig {
		return DesiredConfig{
			ConfigID: id, Type: configType, Scope: scope, Version: 1,
			Checksum: checksum, ContentRef: "config://" + id + "/v1",
			Content: content, RolloutMode: mode, CanaryPercent: intPtr(pct),
			Status: "PUBLISHED",
		}
	}
	var mu sync.Mutex
	current := []DesiredConfig{
		config("cfg-inc-selected", "INGESTION", "device-group:"+selectedGroup, "INCREMENTAL", percent),
		config("cfg-inc-skipped", "INGESTION", "device-group:"+skippedGroup, "INCREMENTAL", percent),
		config("cfg-region-canary", "ALERTING", "region:"+testRegion, "CANARY", 30),
	}
	var configAcks []ConfigAckRequest
	var ackKeys []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/rules:desired-state":
			mu.Lock()
			configs := append([]DesiredConfig(nil), current...)
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(DesiredState{
				TenantID: testTenant, RegionID: testRegion, Configs: configs,
			})
		case "/api/v1/configs:ack":
			var payload ConfigAckRequest
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			mu.Lock()
			configAcks = append(configAcks, payload)
			ackKeys = append(ackKeys, r.Header.Get("Idempotency-Key"))
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"accepted":1}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	actualPath := filepath.Join(dir, "actual.json")
	client, err := NewClient(server.URL, testTenant, testRegion, time.Second)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	worker, err := NewWorker(Options{
		Client: client, Applier: &configTestApplier{},
		StatePath: statePath, ActualSnapshotPath: actualPath,
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("new worker: %v", err)
	}
	if err := worker.SyncOnce(t.Context()); err != nil {
		t.Fatalf("sync once: %v", err)
	}

	actual := readActual(t, actualPath)
	if len(actual.Configs) != 2 {
		t.Fatalf("actual configs=%d want 2 (skipped group not applied): %+v", len(actual.Configs), actual.Configs)
	}
	byID := map[string]actualConfigSnapshot{}
	for _, item := range actual.Configs {
		byID[item.ConfigID] = item
	}
	if _, ok := byID["cfg-inc-skipped"]; ok {
		t.Fatal("unselected device-group config must not be applied")
	}
	incremental := byID["cfg-inc-selected"]
	if incremental.RolloutMode != "INCREMENTAL" || incremental.CanaryPercent == nil ||
		*incremental.CanaryPercent != percent ||
		incremental.RolloutSummary == "" ||
		!containsAll(incremental.RolloutSummary, "INCREMENTAL:40%", "selected=true") {
		t.Fatalf("incremental actual summary=%+v", incremental)
	}
	canary := byID["cfg-region-canary"]
	if canary.RolloutMode != "CANARY" || canary.RolloutSummary == "" ||
		!containsAll(canary.RolloutSummary, "CANARY:30%", "bucketing=device") {
		t.Fatalf("canary actual summary=%+v", canary)
	}

	mu.Lock()
	acks := append([]ConfigAckRequest(nil), configAcks...)
	keys := append([]string(nil), ackKeys...)
	mu.Unlock()
	if len(acks) != 1 || len(acks[0].Items) != 2 || keys[0] == "" {
		t.Fatalf("config acks=%+v keys=%v", acks, keys)
	}
	for _, item := range acks[0].Items {
		if item.RolloutSummary == "" {
			t.Fatalf("config ack missing rollout summary: %+v", item)
		}
	}

	// 设备解析：组作用域仅匹配目标组且稳定分桶命中；区域灰度按设备摘要稳定命中。
	for _, item := range worker.EffectiveConfigsForDevice(deviceSelected, selectedGroup) {
		if item.ConfigID == "cfg-inc-skipped" {
			t.Fatal("skipped group config leaked to device")
		}
	}
	if !hasEffectiveConfig(worker.EffectiveConfigsForDevice(deviceSelected, selectedGroup), "cfg-inc-selected") {
		t.Fatal("selected group config missing for selected device")
	}
	if hasEffectiveConfig(worker.EffectiveConfigsForDevice(deviceSelected, selectedGroup), "cfg-inc-skipped") {
		t.Fatal("skipped group config must not be effective")
	}
	if !hasEffectiveConfig(worker.EffectiveConfigsForDevice(deviceSelected, "other"), "cfg-region-canary") {
		t.Fatal("canary config missing for selected device bucket")
	}
	if hasEffectiveConfig(worker.EffectiveConfigsForDevice(deviceSkipped, "other"), "cfg-region-canary") {
		t.Fatal("canary config must not apply to non-selected device bucket")
	}
	if StableConfigBucket("cfg-region-canary", "device:"+deviceSelected) !=
		StableConfigBucket("cfg-region-canary", "device:"+deviceSelected) {
		t.Fatal("stable bucket must be deterministic across calls")
	}

	// 重复同步不重复 ACK，且结果保持一致。
	if err := worker.SyncOnce(t.Context()); err != nil {
		t.Fatalf("resync: %v", err)
	}
	mu.Lock()
	ackCount := len(configAcks)
	mu.Unlock()
	if ackCount != 1 {
		t.Fatalf("config ack repeated for identical state: %d", ackCount)
	}

	// 非法灰度比例被拒绝并保留已生效配置。
	mu.Lock()
	current = []DesiredConfig{config("cfg-inc-invalid", "INGESTION", "device-group:"+selectedGroup, "INCREMENTAL", 101),
		config("cfg-region-canary", "ALERTING", "region:"+testRegion, "CANARY", 30)}
	mu.Unlock()
	if err := worker.SyncOnce(t.Context()); err != nil {
		t.Fatalf("sync invalid percent: %v", err)
	}
	actual = readActual(t, actualPath)
	foundPrevious := false
	for _, item := range actual.Configs {
		if item.ConfigID == "cfg-inc-selected" {
			foundPrevious = true
		}
	}
	if !foundPrevious {
		t.Fatalf("invalid canary percent must keep previous config: %+v", actual.Configs)
	}
}

func findConfigGroup(configID string, percent int, wantSelected bool) string {
	for index := 0; index < 10000; index++ {
		group := fmt.Sprintf("group-%04d", index)
		selected := ConfigRolloutAllows("INCREMENTAL", &percent, configID, "group:"+group)
		if selected == wantSelected {
			return group
		}
	}
	return ""
}

func containsAll(value string, parts ...string) bool {
	for _, part := range parts {
		found := false
		for index := 0; index+len(part) <= len(value); index++ {
			if value[index:index+len(part)] == part {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func hasEffectiveConfig(items []EffectiveConfigState, configID string) bool {
	for _, item := range items {
		if item.ConfigID == configID {
			return true
		}
	}
	return false
}
