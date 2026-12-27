package rulesync

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/detection"
)

type configTestApplier struct{}

func (a *configTestApplier) ReplaceRules(_ []*detection.CompiledRule) {}

func TestSyncConfigsValidatesWindowsChecksumsPersistsAndReconciles(t *testing.T) {
	now := time.Date(2026, 12, 24, 1, 0, 0, 0, time.UTC)
	contentV1 := json.RawMessage(`{"format":"json","batchSize":100}`)
	checksumV1, err := CanonicalChecksum(contentV1)
	if err != nil {
		t.Fatalf("checksum v1: %v", err)
	}
	contentV2 := json.RawMessage(`{"batchSize":200,"format":"json"}`)
	checksumV2, err := CanonicalChecksum(contentV2)
	if err != nil {
		t.Fatalf("checksum v2: %v", err)
	}
	future := now.Add(24 * time.Hour)
	past := now.Add(-time.Hour)
	publishedAt := now.Add(-time.Hour)

	current := []DesiredConfig{
		{
			ConfigID: "cfg-ingest-v1", Type: "INGESTION", Scope: "region:" + testRegion,
			Version: 1, Checksum: checksumV1, ContentRef: "config://cfg-ingest-v1/v1",
			Content: contentV1, RolloutMode: "FULL", Status: "PUBLISHED", PublishedAt: &publishedAt,
		},
		{
			ConfigID: "cfg-ingest-v2", Type: "INGESTION", Scope: "region:" + testRegion,
			Version: 2, Checksum: checksumV2, ContentRef: "config://cfg-ingest-v2/v2",
			Content: contentV2, RolloutMode: "SCHEDULED", EffectiveFrom: &future,
			Status: "PUBLISHED",
		},
		{
			ConfigID: "cfg-expired", Type: "ALERTING", Scope: "device-group:office",
			Version: 1, Checksum: checksumV1, ContentRef: "config://cfg-expired/v1",
			Content: contentV1, RolloutMode: "FULL", EffectiveUntil: &past, Status: "PUBLISHED",
		},
		{
			ConfigID: "cfg-mismatch", Type: "RETENTION", Scope: "region:" + testRegion,
			Version: 1, Checksum: "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff",
			ContentRef: "config://cfg-mismatch/v1", Content: contentV1, RolloutMode: "FULL",
			Status: "PUBLISHED",
		},
	}
	var mu sync.Mutex
	var configAcks []ConfigAckRequest
	var configAckKeys []string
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
			var ack ConfigAckRequest
			if err := json.NewDecoder(r.Body).Decode(&ack); err != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			mu.Lock()
			configAcks = append(configAcks, ack)
			configAckKeys = append(configAckKeys, r.Header.Get("Idempotency-Key"))
			mu.Unlock()
			_, _ = w.Write([]byte(`{"accepted":1}`))
		case "/api/v1/policies:ack":
			_, _ = w.Write([]byte(`{"accepted":0}`))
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
	if len(actual.Configs) != 1 {
		t.Fatalf("actual configs=%d, want 1: %+v", len(actual.Configs), actual.Configs)
	}
	got := actual.Configs[0]
	if got.Type != "INGESTION" || got.Version != 1 || got.Checksum != checksumV1 ||
		got.ContentRef != "config://cfg-ingest-v1/v1" || got.RolloutMode != "FULL" {
		t.Fatalf("unexpected actual config snapshot: %+v", got)
	}
	if len(worker.configs) != 1 {
		t.Fatalf("worker configs=%d, want 1", len(worker.configs))
	}

	// 离线重启保留最后生效配置。
	offlineClient, err := NewClient("http://127.0.0.1:1", testTenant, testRegion, 200*time.Millisecond)
	if err != nil {
		t.Fatalf("offline client: %v", err)
	}
	restored, err := NewWorker(Options{
		Client: offlineClient, Applier: &configTestApplier{},
		StatePath: statePath, ActualSnapshotPath: actualPath,
	})
	if err != nil {
		t.Fatalf("restore worker: %v", err)
	}
	if len(restored.configs) != 1 || restored.configs["INGESTION|region:"+testRegion].Version != 1 {
		t.Fatalf("restored configs missing: %+v", restored.configs)
	}

	// checksum 不匹配的更新被拒绝且保留原已生效版本。
	mu.Lock()
	current = []DesiredConfig{{
		ConfigID: "cfg-ingest-v3", Type: "INGESTION", Scope: "region:" + testRegion,
		Version: 3, Checksum: "bad-checksum", ContentRef: "config://cfg-ingest-v3/v3",
		Content: contentV2, RolloutMode: "FULL", Status: "PUBLISHED",
	}}
	mu.Unlock()
	if err := worker.SyncOnce(t.Context()); err != nil {
		t.Fatalf("sync mismatch: %v", err)
	}
	if worker.configs["INGESTION|region:"+testRegion].Version != 1 {
		t.Fatalf("checksum mismatch must keep previous version: %+v", worker.configs)
	}

	// 发布 v2 全量后替换并写入 actual 快照；清空后移除。
	mu.Lock()
	current = []DesiredConfig{{
		ConfigID: "cfg-ingest-v2", Type: "INGESTION", Scope: "region:" + testRegion,
		Version: 2, Checksum: checksumV2, ContentRef: "config://cfg-ingest-v2/v2",
		Content: contentV2, RolloutMode: "CANARY", CanaryPercent: configIntPtr(30),
		Status: "PUBLISHED",
	}}
	mu.Unlock()
	if err := worker.SyncOnce(t.Context()); err != nil {
		t.Fatalf("sync v2: %v", err)
	}
	actual = readActual(t, actualPath)
	if len(actual.Configs) != 1 || actual.Configs[0].Version != 2 ||
		actual.Configs[0].RolloutMode != "CANARY" {
		t.Fatalf("actual configs after v2: %+v", actual.Configs)
	}
	mu.Lock()
	current = []DesiredConfig{}
	mu.Unlock()
	if err := worker.SyncOnce(t.Context()); err != nil {
		t.Fatalf("sync empty: %v", err)
	}
	actual = readActual(t, actualPath)
	if len(actual.Configs) != 0 {
		t.Fatalf("empty desired configs must clear actual snapshot: %+v", actual.Configs)
	}
	// G2-19 / FR-GOV-05：当前生效配置集合为空时仍上报空配置 ACK，供中心对账。
	mu.Lock()
	if len(configAcks) < 2 || len(configAcks[0].Items) != 1 {
		mu.Unlock()
		t.Fatalf("config acks=%+v want initial 1 item and empty final ack", configAcks)
	}
	lastIndex := len(configAcks) - 1
	lastAck, emptyKey := configAcks[lastIndex], configAckKeys[lastIndex]
	previousKey := configAckKeys[lastIndex-1]
	mu.Unlock()
	if len(lastAck.Items) != 0 {
		t.Fatalf("empty desired configs must report empty ack, last=%+v", lastAck)
	}
	if emptyKey == "" || emptyKey == previousKey || len(emptyKey) > 200 {
		t.Fatalf("empty config ack idempotency key=%q previous=%q", emptyKey, previousKey)
	}
}

func configIntPtr(value int) *int {
	return &value
}
