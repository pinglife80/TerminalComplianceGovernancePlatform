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

type policyRecordingApplier struct {
	mu       sync.Mutex
	rules    []*detection.CompiledRule
	policies []*detection.CompiledPolicy
}

func (a *policyRecordingApplier) ReplaceRules(rules []*detection.CompiledRule) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rules = append([]*detection.CompiledRule(nil), rules...)
}

func (a *policyRecordingApplier) ReplacePolicies(policies []*detection.CompiledPolicy) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.policies = append([]*detection.CompiledPolicy(nil), policies...)
}

func (a *policyRecordingApplier) policyCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.policies)
}

func TestSyncPoliciesHotReplacePersistAndRestoreOffline(t *testing.T) {
	ruleRaw, checksum := testRuleJSON(t, "R-SYNC-POL", 1, "BLOCK")
	policy := DesiredPolicy{
		PolicyID: "11111111-1111-4111-8111-111111111111", Name: "office-allow",
		Priority: 10, MatchRuleIDs: []string{"R-SYNC-POL"},
		MatchRiskLevels: []string{"HIGH"}, ActionType: "ALLOW",
		DeviceGroup: "office", Version: 1,
		UpdatedAt: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC),
	}
	var mu sync.Mutex
	currentPolicies := []DesiredPolicy{policy}
	var policyAcks []PolicyAckRequest
	var policyAckKeys []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/rules:desired-state":
			mu.Lock()
			policies := append([]DesiredPolicy(nil), currentPolicies...)
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(DesiredState{
				TenantID: testTenant, RegionID: testRegion,
				Releases: []DesiredRelease{{
					RuleID: "R-SYNC-POL", RuleVersion: 1, DesiredVersion: 1,
					Checksum: checksum, Status: "ACTIVE", Rule: ruleRaw,
					RolloutMode: "FULL",
				}},
				Policies: policies,
			})
		case "/api/v1/rules:ack":
			_, _ = w.Write([]byte(`{"status":"DISTRIBUTING"}`))
		case "/api/v1/policies:ack":
			var ack PolicyAckRequest
			if err := json.NewDecoder(r.Body).Decode(&ack); err != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			mu.Lock()
			policyAcks = append(policyAcks, ack)
			policyAckKeys = append(policyAckKeys, r.Header.Get("Idempotency-Key"))
			mu.Unlock()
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
	applier := &policyRecordingApplier{}
	worker, err := NewWorker(Options{
		Client: client, Applier: applier,
		StatePath: statePath, ActualSnapshotPath: actualPath,
		Now: func() time.Time { return time.Date(2026, 12, 24, 1, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("new worker: %v", err)
	}
	if err := worker.SyncOnce(t.Context()); err != nil {
		t.Fatalf("sync once: %v", err)
	}
	if applier.policyCount() != 1 {
		t.Fatalf("applied policies=%d, want 1", applier.policyCount())
	}
	mu.Lock()
	if len(policyAcks) != 1 || len(policyAcks[0].Items) != 1 ||
		policyAcks[0].Items[0].PolicyID != policy.PolicyID ||
		policyAcks[0].Items[0].DeviceGroup != "office" ||
		policyAcks[0].Items[0].Version != 1 {
		t.Fatalf("policy acks = %+v", policyAcks)
	}
	if len(policyAckKeys) != 1 || policyAckKeys[0] == "" || len(policyAckKeys[0]) > 200 {
		t.Fatalf("policy ack idempotency keys = %v", policyAckKeys)
	}
	mu.Unlock()
	actual := readActual(t, actualPath)
	if len(actual.Policies) != 1 || actual.Policies[0].PolicyID != policy.PolicyID ||
		actual.Policies[0].DeviceGroup != "office" || actual.Policies[0].Version != 1 {
		t.Fatalf("actual policy snapshot = %+v", actual.Policies)
	}

	// 非法策略被拒绝且保留上一生效策略，不影响规则同步。
	mu.Lock()
	currentPolicies = []DesiredPolicy{{
		PolicyID: "bad-policy", Priority: 0, ActionType: "ALLOW", DeviceGroup: "*",
	}}
	mu.Unlock()
	if err := worker.SyncOnce(t.Context()); err != nil {
		t.Fatalf("sync invalid policy: %v", err)
	}
	if applier.policyCount() != 1 {
		t.Fatalf("invalid policy must keep previous policies, got %d", applier.policyCount())
	}

	// 中心不可达时从持久化状态恢复已生效策略（离线自治）。
	offlineClient, err := NewClient("http://127.0.0.1:1", testTenant, testRegion, 200*time.Millisecond)
	if err != nil {
		t.Fatalf("new offline client: %v", err)
	}
	restored := &policyRecordingApplier{}
	if _, err := NewWorker(Options{
		Client: offlineClient, Applier: restored,
		StatePath: statePath, ActualSnapshotPath: actualPath,
	}); err != nil {
		t.Fatalf("restore worker: %v", err)
	}
	if restored.policyCount() != 1 {
		t.Fatalf("restored policies=%d, want 1", restored.policyCount())
	}

	// 控制面清空策略后热替换为空。
	mu.Lock()
	currentPolicies = []DesiredPolicy{}
	mu.Unlock()
	if err := worker.SyncOnce(t.Context()); err != nil {
		t.Fatalf("sync empty policies: %v", err)
	}
	if applier.policyCount() != 0 {
		t.Fatalf("empty desired policies must clear applied policies, got %d", applier.policyCount())
	}
	// G2-19 / FR-GOV-05：当前生效策略集合为空时仍上报空策略 ACK，供中心对账。
	mu.Lock()
	if len(policyAcks) != 2 || len(policyAcks[1].Items) != 0 {
		mu.Unlock()
		t.Fatalf("empty desired policies must report empty ack, acks=%+v", policyAcks)
	}
	emptyKey, initialKey := policyAckKeys[1], policyAckKeys[0]
	mu.Unlock()
	if emptyKey == "" || emptyKey == initialKey || len(emptyKey) > 200 {
		t.Fatalf("empty policy ack idempotency key=%q initial=%q", emptyKey, initialKey)
	}
}
