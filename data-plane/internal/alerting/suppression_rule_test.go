package alerting

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeSuppressionStore struct {
	mu      sync.Mutex
	rules   map[string]SuppressionRule
	listErr error
}

func newFakeSuppressionStore() *fakeSuppressionStore {
	return &fakeSuppressionStore{rules: map[string]SuppressionRule{}}
}

func (f *fakeSuppressionStore) ListSuppressionRules(context.Context, Scope) ([]SuppressionRule, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listErr != nil {
		return nil, f.listErr
	}
	items := make([]SuppressionRule, 0, len(f.rules))
	for _, rule := range f.rules {
		items = append(items, rule)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

func (f *fakeSuppressionStore) ListActiveSuppressionRules(
	_ context.Context, _ Scope, now time.Time,
) ([]SuppressionRule, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listErr != nil {
		return nil, f.listErr
	}
	items := make([]SuppressionRule, 0, len(f.rules))
	for _, rule := range f.rules {
		if rule.ActiveAt(now) {
			items = append(items, rule)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

func (f *fakeSuppressionStore) CreateSuppressionRule(
	_ context.Context, _ Scope, rule SuppressionRule, actor string,
) (SuppressionRule, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rule.CreatedBy = actor
	f.rules[rule.ID] = rule
	return rule, nil
}

func (f *fakeSuppressionStore) DeleteSuppressionRule(_ context.Context, _ Scope, ruleID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.rules[ruleID]; !ok {
		return false, nil
	}
	delete(f.rules, ruleID)
	return true, nil
}

func TestSuppressionRuleValidationAndMatchingFR_ALT_03(t *testing.T) {
	rule := SuppressionRule{
		Name:         " 办公区阻断误报抑制 ",
		DeviceIDHash: strings.Repeat("A", 64),
		RuleID:       "R-USB-001",
		ActionType:   "block",
		Sources:      []Source{"enforcement"},
		Levels:       []Level{"high"},
		Kinds:        []string{"execution_failed"},
		Enabled:      true,
	}
	if err := rule.NormalizeAndValidate(); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if rule.Name != "办公区阻断误报抑制" || rule.DeviceIDHash != strings.Repeat("a", 64) ||
		rule.ActionType != "BLOCK" || rule.Sources[0] != SourceEnforcement ||
		rule.Levels[0] != LevelHigh || rule.Kinds[0] != "EXECUTION_FAILED" {
		t.Fatalf("normalized rule=%+v", rule)
	}
	input := AlertInput{
		Source: SourceEnforcement, Kind: "EXECUTION_FAILED", Level: LevelHigh,
		DeviceIDHash: strings.Repeat("a", 64), RuleID: "R-USB-001", ActionType: "BLOCK",
	}
	if !rule.MatchesInput(input) {
		t.Fatal("matching alert input should be suppressed")
	}
	for name, mutate := range map[string]func(*AlertInput){
		"device": func(in *AlertInput) { in.DeviceIDHash = strings.Repeat("b", 64) },
		"rule":   func(in *AlertInput) { in.RuleID = "R-OTHER-001" },
		"action": func(in *AlertInput) { in.ActionType = "QUARANTINE" },
		"source": func(in *AlertInput) { in.Source = SourcePlatform },
		"level":  func(in *AlertInput) { in.Level = LevelMedium },
		"kind":   func(in *AlertInput) { in.Kind = "ROLLBACK_FAILED" },
	} {
		candidate := input
		mutate(&candidate)
		if rule.MatchesInput(candidate) {
			t.Fatalf("%s mismatch must not match", name)
		}
	}
	start := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	windowed := SuppressionRule{Name: "窗口内", RuleID: "R-USB-001", Enabled: true, StartsAt: &start, EndsAt: &end}
	if !windowed.ActiveAt(start) || !windowed.ActiveAt(start.Add(30*time.Minute)) || windowed.ActiveAt(end) {
		t.Fatal("suppression window boundary mismatch")
	}
	windowed.Enabled = false
	if windowed.ActiveAt(start) {
		t.Fatal("disabled suppression rule must not be active")
	}

	invalidCases := []SuppressionRule{
		{Name: "", RuleID: "R-USB-001", Enabled: true},
		{Name: "无维度", Enabled: true},
		{Name: "坏设备", DeviceIDHash: "xyz", Enabled: true},
		{Name: "坏动作", ActionType: "bad action", Enabled: true},
		{Name: "坏窗口", RuleID: "R-USB-001", Enabled: true, StartsAt: &start},
		{Name: "倒置窗口", RuleID: "R-USB-001", Enabled: true, StartsAt: &end, EndsAt: &start},
	}
	for _, candidate := range invalidCases {
		if err := candidate.NormalizeAndValidate(); err == nil {
			t.Fatalf("expected validation failure: %+v", candidate)
		}
	}
}

func TestSuppressionRuleHandlerLifecycleAndAuditFR_ALT_03(t *testing.T) {
	store := newFakeSuppressionStore()
	audit := &memoryAuditAppender{}
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	service := NewSuppressionRuleService(store, audit, func() time.Time { return now })
	handler := NewSuppressionRuleHandler(service)
	headers := map[string]string{
		"X-Tenant-Id": "11111111-1111-4111-8111-111111111111",
		"X-Region-Id": "22222222-2222-4222-8222-222222222222",
		"X-User-Id":   "operator-1",
		"X-Roles":     "OPERATOR",
	}
	serve := func(method, path, body string, extra map[string]string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		for key, value := range headers {
			request.Header.Set(key, value)
		}
		for key, value := range extra {
			request.Header.Set(key, value)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}
	viewer := serve(http.MethodPost, "/api/v1/alert-suppression-rules", `{"name":"x","ruleId":"R-USB-001"}`,
		map[string]string{"X-Roles": "VIEWER", "X-User-Id": "viewer-1"})
	if viewer.Code != http.StatusForbidden {
		t.Fatalf("viewer status=%d", viewer.Code)
	}
	invalid := serve(http.MethodPost, "/api/v1/alert-suppression-rules", `{"name":"x"}`, nil)
	if invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing dimension status=%d body=%s", invalid.Code, invalid.Body.String())
	}
	created := serve(http.MethodPost, "/api/v1/alert-suppression-rules",
		`{"name":"办公区抑制","deviceIdHash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",`+
			`"ruleId":"R-USB-001","actionType":"BLOCK","levels":["HIGH"],"note":"误报抑制"}`, nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	var saved SuppressionRule
	if err := json.Unmarshal(created.Body.Bytes(), &saved); err != nil {
		t.Fatalf("decode created: %v", err)
	}
	if !strings.HasPrefix(saved.ID, "sr-") || !saved.Enabled || saved.CreatedBy != "operator-1" ||
		saved.ActionType != "BLOCK" || saved.RuleID != "R-USB-001" {
		t.Fatalf("created rule=%+v", saved)
	}
	listed := serve(http.MethodGet, "/api/v1/alert-suppression-rules", "", nil)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), saved.ID) {
		t.Fatalf("list status=%d body=%s", listed.Code, listed.Body.String())
	}
	missing := serve(http.MethodDelete, "/api/v1/alert-suppression-rules/sr-missing", "", nil)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("delete missing status=%d", missing.Code)
	}
	deleted := serve(http.MethodDelete, "/api/v1/alert-suppression-rules/"+saved.ID, "", nil)
	if deleted.Code != http.StatusOK {
		t.Fatalf("delete status=%d body=%s", deleted.Code, deleted.Body.String())
	}
	audit.mu.Lock()
	actions := make([]string, 0, len(audit.entries))
	for _, entry := range audit.entries {
		actions = append(actions, entry.Action)
	}
	audit.mu.Unlock()
	if len(actions) != 2 || actions[0] != "alert.suppression_rule.create" ||
		actions[1] != "alert.suppression_rule.delete" {
		t.Fatalf("audit actions=%v", actions)
	}
}

func TestServiceAppliesSuppressionBeforeNotificationFR_ALT_03(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	store := newPlatformRecordingStore()
	audit := &memoryAuditAppender{}
	suppressions := newFakeSuppressionStore()
	deviceHash := strings.Repeat("a", 64)
	suppressions.rules["sr-1"] = SuppressionRule{
		ID: "sr-1", Name: "动作维度抑制", DeviceIDHash: deviceHash,
		ActionType: "BLOCK", Enabled: true,
	}
	service := NewService(store, audit, ServiceOptions{
		Now:              func() time.Time { return now },
		SuppressionRules: suppressions,
	})
	scope := Scope{TenantID: "11111111-1111-4111-8111-111111111111", RegionID: "22222222-2222-4222-8222-222222222222"}
	input := AlertInput{
		Source: SourceEnforcement, Kind: "EXECUTION_FAILED", Level: LevelHigh,
		Title: "处置失败", Message: "测试", DeviceIDHash: deviceHash,
		ActionType: "BLOCK", DedupKey: "enforcement:execution-failed:cmd-1",
		OccurredAt: now, Actor: "system",
	}
	if _, err := service.Record(context.Background(), scope, input); err != nil {
		t.Fatalf("record: %v", err)
	}
	store.mu.Lock()
	recorded := append([]AlertInput(nil), store.inputs...)
	store.mu.Unlock()
	if len(recorded) != 1 || !recorded[0].SuppressNotification {
		t.Fatalf("suppressed input=%+v", recorded)
	}
	audit.mu.Lock()
	entries := append([]string(nil), func() []string {
		out := make([]string, 0, len(audit.entries))
		for _, entry := range audit.entries {
			out = append(out, string(entry.After))
		}
		return out
	}()...)
	audit.mu.Unlock()
	if len(entries) != 1 || !strings.Contains(entries[0], `"suppressed_by":"sr-1"`) {
		t.Fatalf("audit detail=%v", entries)
	}

	other := input
	other.ActionType = "QUARANTINE"
	other.DedupKey = "enforcement:execution-failed:cmd-2"
	if _, err := service.Record(context.Background(), scope, other); err != nil {
		t.Fatalf("record other: %v", err)
	}
	store.mu.Lock()
	recorded = append([]AlertInput(nil), store.inputs...)
	store.mu.Unlock()
	if len(recorded) != 2 || recorded[1].SuppressNotification {
		t.Fatalf("non matching input must not be suppressed: %+v", recorded)
	}

	// 抑制规则存储故障时 fail-open：保留通知，不丢失告警。
	suppressions.listErr = errors.New("store unavailable")
	other.DedupKey = "enforcement:execution-failed:cmd-3"
	if _, err := service.Record(context.Background(), scope, other); err != nil {
		t.Fatalf("record fail-open: %v", err)
	}
	store.mu.Lock()
	recorded = append([]AlertInput(nil), store.inputs...)
	store.mu.Unlock()
	if len(recorded) != 3 || recorded[2].SuppressNotification {
		t.Fatalf("fail-open must not suppress: %+v", recorded)
	}
}
