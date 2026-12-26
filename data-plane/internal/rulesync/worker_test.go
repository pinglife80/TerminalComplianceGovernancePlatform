package rulesync

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/detection"
)

const (
	testTenant = "11111111-1111-4111-8111-111111111111"
	testRegion = "22222222-2222-4222-8222-222222222222"
)

func testRuleJSON(t *testing.T, id string, version int, action string) (json.RawMessage, string) {
	t.Helper()
	document := map[string]any{
		"id": id, "name": "规则同步测试", "version": version, "dslVersion": 1,
		"scope": map[string]any{"tenant": "*", "region": "*"},
		"when": map[string]any{
			"all": []any{
				map[string]any{"field": "device.type", "op": "eq", "value": "storage"},
				map[string]any{"field": "event.type", "op": "eq", "value": "usb.insert"},
			},
		},
		"risk":   "HIGH",
		"action": map[string]any{"type": action, "target": "device", "requireApproval": false},
		"window": map[string]any{
			"cooldown": "10m",
			"effective": map[string]any{
				"from": "2026-01-01T00:00:00Z",
				"to":   "2027-12-31T23:59:59Z",
			},
		},
	}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("marshal rule: %v", err)
	}
	checksum, err := CanonicalChecksum(raw)
	if err != nil {
		t.Fatalf("checksum rule: %v", err)
	}
	return raw, checksum
}

type recordingApplier struct {
	mu    sync.Mutex
	rules []*detection.CompiledRule
}

func (a *recordingApplier) ReplaceRules(rules []*detection.CompiledRule) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rules = append([]*detection.CompiledRule(nil), rules...)
}

func (a *recordingApplier) byID(id string) *detection.CompiledRule {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, rule := range a.rules {
		if rule.ID == id {
			return rule
		}
	}
	return nil
}

type fakeControlPlane struct {
	mu       sync.Mutex
	releases []DesiredRelease
	policies []DesiredPolicy
	configs  []DesiredConfig
	acks     []AckRequest
	ackKeys  []string
	authSeen bool
}

func (f *fakeControlPlane) setReleases(releases []DesiredRelease) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.releases = append([]DesiredRelease(nil), releases...)
}

func (f *fakeControlPlane) setPoliciesAndConfigs(policies []DesiredPolicy, configs []DesiredConfig) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.policies = append([]DesiredPolicy(nil), policies...)
	f.configs = append([]DesiredConfig(nil), configs...)
}

func (f *fakeControlPlane) acksSnapshot() []AckRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]AckRequest(nil), f.acks...)
}

func (f *fakeControlPlane) server(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/rules:desired-state", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("X-Tenant-Id") == testTenant && r.Header.Get("X-Region-Id") == testRegion &&
			r.Header.Get("X-Roles") == "ADMIN" {
			f.authSeen = true
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(DesiredState{
			TenantID: testTenant, RegionID: testRegion, Releases: f.releases,
			Policies: f.policies, Configs: f.configs,
		})
	})
	mux.HandleFunc("/api/v1/rules:ack", func(w http.ResponseWriter, r *http.Request) {
		var ack AckRequest
		if err := json.NewDecoder(r.Body).Decode(&ack); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.acks = append(f.acks, ack)
		f.ackKeys = append(f.ackKeys, r.Header.Get("Idempotency-Key"))
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"DISTRIBUTING"}`))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

type recordingAlertSink struct {
	mu         sync.Mutex
	rejections []Rejection
}

func (s *recordingAlertSink) ReportSyncRejection(_ context.Context, rejection Rejection) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rejections = append(s.rejections, rejection)
	return nil
}

func (s *recordingAlertSink) snapshot() []Rejection {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Rejection(nil), s.rejections...)
}

func TestWorkerReportsRulePolicyAndConfigRejections(t *testing.T) {
	now := time.Date(2026, 12, 24, 19, 0, 0, 0, time.UTC)
	fake := &fakeControlPlane{}
	baseRuleJSON, _ := testRuleJSON(t, "R-SYN-901", 1, "BLOCK")
	baseCompiled, err := detection.CompileRuleJSON(baseRuleJSON)
	if err != nil {
		t.Fatalf("compile base rule: %v", err)
	}
	brokenRaw, _ := testRuleJSON(t, "R-SYN-902", 1, "BLOCK")
	fake.setReleases([]DesiredRelease{{
		RuleID: "R-SYN-902", RuleVersion: 1, DesiredVersion: 7,
		Checksum: "not-matching", Rule: brokenRaw,
		Status: statusActive, RolloutMode: "FULL",
	}})
	fake.setPoliciesAndConfigs(
		[]DesiredPolicy{
			{PolicyID: "P-DUP", DeviceGroup: "office", Version: 1, ActionType: "ALLOW"},
			{PolicyID: "P-DUP", DeviceGroup: "office", Version: 2, ActionType: "ALLOW"},
		},
		[]DesiredConfig{{
			ConfigID: "cfg-bad", Type: "INGESTION", Scope: "region:*", Version: 3,
			Checksum: "deadbeef", ContentRef: "config://cfg-bad/v3",
			Content: json.RawMessage(`{"a":1}`), Status: "PUBLISHED",
		}},
	)
	server := fake.server(t)
	client, err := NewClient(server.URL, testTenant, testRegion, 2*time.Second)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	applier := &recordingApplier{}
	sink := &recordingAlertSink{}
	worker, err := NewWorker(Options{
		Client: client, Applier: applier, BaseRules: []*detection.CompiledRule{baseCompiled},
		StatePath:          filepath.Join(t.TempDir(), "state.json"),
		ActualSnapshotPath: filepath.Join(t.TempDir(), "actual.json"),
		Alerts:             sink, Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("new worker: %v", err)
	}
	if err := worker.SyncOnce(context.Background()); err != nil {
		t.Fatalf("sync once: %v", err)
	}
	if applier.byID("R-SYN-901") == nil || applier.byID("R-SYN-902") != nil {
		t.Fatalf("rule compile failure must preserve base rule and reject broken rule: %+v", applier.rules)
	}
	rejections := sink.snapshot()
	if len(rejections) != 3 {
		t.Fatalf("rejections=%+v want 3", rejections)
	}
	byKind := map[string]Rejection{}
	for _, item := range rejections {
		byKind[item.Kind] = item
		if item.At != now || item.Reason == "" {
			t.Fatalf("rejection=%+v", item)
		}
	}
	ruleReject, ok := byKind[RejectionKindRuleCompile]
	if !ok || ruleReject.ResourceID != "R-SYN-902" || ruleReject.Version != 7 ||
		!strings.Contains(ruleReject.Reason, "checksum") {
		t.Fatalf("rule rejection=%+v", ruleReject)
	}
	if _, ok := byKind[RejectionKindPolicySync]; !ok {
		t.Fatalf("missing policy rejection: %+v", rejections)
	}
	configReject, ok := byKind[RejectionKindConfigSync]
	if !ok || configReject.ResourceID != "INGESTION|region:*" || configReject.Version != 3 ||
		configReject.Reason != "checksum mismatch" {
		t.Fatalf("config rejection=%+v", configReject)
	}
}

func newTestWorker(t *testing.T, baseURL string, applier RuleApplier, baseRules []*detection.CompiledRule, dir string, now func() time.Time) *Worker {
	t.Helper()
	client, err := NewClient(baseURL, testTenant, testRegion, 2*time.Second)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	worker, err := NewWorker(Options{
		Client: client, Applier: applier, BaseRules: baseRules,
		StatePath:          filepath.Join(dir, "rule-sync-state.json"),
		ActualSnapshotPath: filepath.Join(dir, "actual.json"),
		Now:                now,
	})
	if err != nil {
		t.Fatalf("new worker: %v", err)
	}
	return worker
}

func intPtr(value int) *int { return &value }

func readActual(t *testing.T, path string) actualSnapshotFile {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read actual snapshot: %v", err)
	}
	var snapshot actualSnapshotFile
	if err := json.Unmarshal(data, &snapshot); err != nil {
		t.Fatalf("decode actual snapshot: %v", err)
	}
	return snapshot
}

// M3-03 下发闭环：拉取 desired-state → 校验 checksum → 编译热替换 → ACK → actual 快照回写；
// 同一版本重复同步不重复 ACK（幂等状态持久化）。
func TestSyncAppliesRuleAcksAndWritesActualSnapshot(t *testing.T) {
	dir := t.TempDir()
	raw, checksum := testRuleJSON(t, "R-SYNC-001", 2, "ALLOW")
	control := &fakeControlPlane{}
	control.setReleases([]DesiredRelease{{
		RuleID: "R-SYNC-001", RuleVersion: 2, DesiredVersion: 7, Checksum: checksum,
		Status: "DISTRIBUTING", Rule: raw, RolloutMode: "FULL",
	}})
	server := control.server(t)
	applier := &recordingApplier{}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	worker := newTestWorker(t, server.URL, applier, nil, dir, func() time.Time { return now })

	if err := worker.SyncOnce(context.Background()); err != nil {
		t.Fatalf("sync once: %v", err)
	}
	applied := applier.byID("R-SYNC-001")
	if applied == nil || applied.Version != 2 || applied.RolloutMode != "FULL" {
		t.Fatalf("applied rule = %+v", applied)
	}
	acks := control.acksSnapshot()
	if len(acks) != 1 || acks[0].RuleID != "R-SYNC-001" || acks[0].ActualVersion != 2 ||
		acks[0].Outcome != "SUCCESS" || acks[0].Checksum != checksum {
		t.Fatalf("acks = %+v", acks)
	}
	if len(control.ackKeys) != 1 || control.ackKeys[0] == "" || len(control.ackKeys[0]) > 200 {
		t.Fatalf("ack idempotency keys = %v", control.ackKeys)
	}
	if !control.authSeen {
		t.Fatal("desired-state request missing tenant/region/role headers")
	}
	actual := readActual(t, filepath.Join(dir, "actual.json"))
	if actual.Version != 7 || len(actual.Rules) != 1 || actual.Rules[0].RuleID != "R-SYNC-001" ||
		actual.Rules[0].RuleVersion != 2 || actual.Rules[0].Checksum != checksum {
		t.Fatalf("actual snapshot = %+v", actual)
	}
	info, err := os.Stat(filepath.Join(dir, "rule-sync-state.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("state file perm=%v err=%v", info, err)
	}

	// 再次同步（仅控制面状态从 DISTRIBUTING 变为 ACTIVE）不重复 ACK。
	control.setReleases([]DesiredRelease{{
		RuleID: "R-SYNC-001", RuleVersion: 2, DesiredVersion: 7, Checksum: checksum,
		Status: "ACTIVE", Rule: raw, RolloutMode: "FULL",
	}})
	if err := worker.SyncOnce(context.Background()); err != nil {
		t.Fatalf("second sync: %v", err)
	}
	if len(control.acksSnapshot()) != 1 {
		t.Fatalf("expected idempotent single ack, got %+v", control.acksSnapshot())
	}
}

// FR-DET-02 规则显式停用：期望状态为 DISABLED 时卸载已生效规则并回报 DISABLED ACK，actual 快照不再包含该规则。
func TestSyncDisabledRuleUnloadsAndAcks(t *testing.T) {
	dir := t.TempDir()
	raw, checksum := testRuleJSON(t, "R-DIS-001", 1, "BLOCK")
	control := &fakeControlPlane{}
	control.setReleases([]DesiredRelease{{
		RuleID: "R-DIS-001", RuleVersion: 1, DesiredVersion: 4, Checksum: checksum,
		Status: statusActive, Rule: raw, RolloutMode: "FULL",
	}})
	server := control.server(t)
	applier := &recordingApplier{}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	worker := newTestWorker(t, server.URL, applier, nil, dir, func() time.Time { return now })
	if err := worker.SyncOnce(context.Background()); err != nil {
		t.Fatalf("initial sync: %v", err)
	}
	if applier.byID("R-DIS-001") == nil {
		t.Fatal("rule should be applied before disable")
	}

	control.setReleases([]DesiredRelease{{
		RuleID: "R-DIS-001", RuleVersion: 1, DesiredVersion: 4, Checksum: checksum,
		Status: statusDisabled, Rule: raw, RolloutMode: "FULL",
	}})
	if err := worker.SyncOnce(context.Background()); err != nil {
		t.Fatalf("disable sync: %v", err)
	}
	if applier.byID("R-DIS-001") != nil {
		t.Fatal("disabled rule must be unloaded from detection engine")
	}
	acks := control.acksSnapshot()
	var disabledAck *AckRequest
	for index := range acks {
		if acks[index].Outcome == statusDisabled {
			disabledAck = &acks[index]
		}
	}
	if disabledAck == nil || disabledAck.RuleID != "R-DIS-001" || disabledAck.ActualVersion != 0 ||
		disabledAck.Checksum != checksum {
		t.Fatalf("acks = %+v", acks)
	}
	actual := readActual(t, filepath.Join(dir, "actual.json"))
	if len(actual.Rules) != 0 {
		t.Fatalf("actual snapshot rules = %+v", actual.Rules)
	}
}

// M3-03 checksum 不匹配不应用规则并上报 FAILED，已有生效版本保持不变。
func TestSyncRejectsChecksumMismatchAndReportsFailed(t *testing.T) {
	dir := t.TempDir()
	rawV2, checksumV2 := testRuleJSON(t, "R-SYNC-002", 2, "ALLOW")
	rawV3, _ := testRuleJSON(t, "R-SYNC-002", 3, "BLOCK")
	control := &fakeControlPlane{}
	control.setReleases([]DesiredRelease{{
		RuleID: "R-SYNC-002", RuleVersion: 2, DesiredVersion: 3, Checksum: checksumV2,
		Status: "ACTIVE", Rule: rawV2, RolloutMode: "FULL",
	}})
	server := control.server(t)
	applier := &recordingApplier{}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	worker := newTestWorker(t, server.URL, applier, nil, dir, func() time.Time { return now })
	if err := worker.SyncOnce(context.Background()); err != nil {
		t.Fatalf("initial sync: %v", err)
	}

	control.setReleases([]DesiredRelease{{
		RuleID: "R-SYNC-002", RuleVersion: 3, DesiredVersion: 4, Checksum: "bad-checksum",
		Status: "DISTRIBUTING", Rule: rawV3, RolloutMode: "FULL",
	}})
	if err := worker.SyncOnce(context.Background()); err != nil {
		t.Fatalf("mismatch sync: %v", err)
	}
	applied := applier.byID("R-SYNC-002")
	if applied == nil || applied.Version != 2 || applied.ActionType != "ALLOW" {
		t.Fatalf("rule should stay on previous version, got %+v", applied)
	}
	acks := control.acksSnapshot()
	if len(acks) != 2 || acks[1].Outcome != "FAILED" || acks[1].ActualVersion != 2 {
		t.Fatalf("acks = %+v", acks)
	}
}

// M3-03 定时下发：生效窗口前不应用且不 ACK，窗口内应用并 ACK，过期后回退。
func TestSyncScheduledWindowApplyAndExpire(t *testing.T) {
	dir := t.TempDir()
	raw, checksum := testRuleJSON(t, "R-SYN-010", 1, "ALLOW")
	from := time.Date(2026, 12, 24, 13, 0, 0, 0, time.UTC)
	until := time.Date(2026, 12, 24, 14, 0, 0, 0, time.UTC)
	control := &fakeControlPlane{}
	control.setReleases([]DesiredRelease{{
		RuleID: "R-SYN-010", RuleVersion: 1, DesiredVersion: 9, Checksum: checksum,
		Status: "DISTRIBUTING", Rule: raw, RolloutMode: "SCHEDULED",
		EffectiveFrom: &from, EffectiveUntil: &until,
	}})
	server := control.server(t)
	applier := &recordingApplier{}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	worker := newTestWorker(t, server.URL, applier, nil, dir, func() time.Time { return now })

	if err := worker.SyncOnce(context.Background()); err != nil {
		t.Fatalf("pre-window sync: %v", err)
	}
	if applier.byID("R-SYN-010") != nil || len(control.acksSnapshot()) != 0 {
		t.Fatalf("scheduled rule must not apply before window, acks=%+v", control.acksSnapshot())
	}

	now = from.Add(time.Minute)
	if err := worker.SyncOnce(context.Background()); err != nil {
		t.Fatalf("in-window sync: %v", err)
	}
	if applier.byID("R-SYN-010") == nil || len(control.acksSnapshot()) != 1 ||
		control.acksSnapshot()[0].Outcome != "SUCCESS" {
		t.Fatalf("scheduled rule should apply in window, acks=%+v", control.acksSnapshot())
	}

	now = until.Add(time.Minute)
	if err := worker.SyncOnce(context.Background()); err != nil {
		t.Fatalf("expired sync: %v", err)
	}
	if applier.byID("R-SYN-010") != nil {
		t.Fatal("expired rule should be removed/reverted")
	}
	acks := control.acksSnapshot()
	if len(acks) != 2 || acks[1].Outcome != "EXPIRED" {
		t.Fatalf("expired ack = %+v", acks)
	}
}

// M3-02 离线自治：重启后中心不可达时仍从持久化状态恢复上次已生效规则。
func TestNewWorkerRestoresPersistedRulesWhenCenterUnreachable(t *testing.T) {
	dir := t.TempDir()
	raw, checksum := testRuleJSON(t, "R-SYN-011", 2, "ALLOW")
	control := &fakeControlPlane{}
	control.setReleases([]DesiredRelease{{
		RuleID: "R-SYN-011", RuleVersion: 2, DesiredVersion: 5, Checksum: checksum,
		Status: "ACTIVE", Rule: raw, RolloutMode: "CANARY", CanaryPercent: intPtr(30),
	}})
	server := control.server(t)
	applier := &recordingApplier{}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	worker := newTestWorker(t, server.URL, applier, nil, dir, func() time.Time { return now })
	if err := worker.SyncOnce(context.Background()); err != nil {
		t.Fatalf("initial sync: %v", err)
	}
	server.Close()

	restartedApplier := &recordingApplier{}
	client, err := NewClient(server.URL, testTenant, testRegion, time.Second)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	if _, err := NewWorker(Options{
		Client: client, Applier: restartedApplier,
		StatePath:          filepath.Join(dir, "rule-sync-state.json"),
		ActualSnapshotPath: filepath.Join(dir, "actual.json"),
		Now:                func() time.Time { return now },
	}); err != nil {
		t.Fatalf("restart worker: %v", err)
	}
	restored := restartedApplier.byID("R-SYN-011")
	if restored == nil || restored.Version != 2 || restored.RolloutMode != "CANARY" ||
		restored.CanaryPercent != 30 {
		t.Fatalf("restored rule = %+v", restored)
	}
}

// M3-03 暂停/失败发布保留上一已生效规则，避免灰度失败导致检测能力回退。
func TestSyncPausedReleaseKeepsPreviousAppliedVersion(t *testing.T) {
	dir := t.TempDir()
	rawV2, checksumV2 := testRuleJSON(t, "R-SYN-012", 2, "ALLOW")
	rawV3, checksumV3 := testRuleJSON(t, "R-SYN-012", 3, "BLOCK")
	control := &fakeControlPlane{}
	control.setReleases([]DesiredRelease{{
		RuleID: "R-SYN-012", RuleVersion: 2, DesiredVersion: 10, Checksum: checksumV2,
		Status: "ACTIVE", Rule: rawV2, RolloutMode: "FULL",
	}})
	server := control.server(t)
	applier := &recordingApplier{}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	worker := newTestWorker(t, server.URL, applier, nil, dir, func() time.Time { return now })
	if err := worker.SyncOnce(context.Background()); err != nil {
		t.Fatalf("initial sync: %v", err)
	}
	control.setReleases([]DesiredRelease{{
		RuleID: "R-SYN-012", RuleVersion: 3, DesiredVersion: 11, Checksum: checksumV3,
		Status: "PAUSED", Rule: rawV3, RolloutMode: "CANARY", CanaryPercent: intPtr(20),
	}})
	if err := worker.SyncOnce(context.Background()); err != nil {
		t.Fatalf("paused sync: %v", err)
	}
	applied := applier.byID("R-SYN-012")
	if applied == nil || applied.Version != 2 || applied.ActionType != "ALLOW" {
		t.Fatalf("paused release must keep previous applied rule, got %+v", applied)
	}
	actual := readActual(t, filepath.Join(dir, "actual.json"))
	if len(actual.Rules) != 1 || actual.Rules[0].RuleVersion != 2 {
		t.Fatalf("actual snapshot after paused = %+v", actual)
	}
}
