package identityconflict_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/identityconflict"
)

const (
	testTenant = "11111111-1111-4111-8111-111111111111"
	testRegion = "22222222-2222-4222-8222-222222222222"
	testID     = "77777777-7777-4777-8777-777777777777"
)

var testScope = identityconflict.Scope{TenantID: testTenant, RegionID: testRegion}

type fakeStore struct {
	mu    sync.Mutex
	items map[string]identityconflict.Conflict
}

func (s *fakeStore) List(_ context.Context, _ identityconflict.Scope, status string) ([]identityconflict.Conflict, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]identityconflict.Conflict, 0)
	for _, item := range s.items {
		if status == "" || item.Status == status {
			items = append(items, item)
		}
	}
	return items, nil
}

func (s *fakeStore) Resolve(
	_ context.Context,
	_ identityconflict.Scope,
	conflictID, decision, note, actor string,
	at time.Time,
) (identityconflict.Conflict, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[conflictID]
	if !ok {
		return identityconflict.Conflict{}, identityconflict.ErrNotFound
	}
	if item.Status != "OPEN" {
		return identityconflict.Conflict{}, identityconflict.ErrConflict
	}
	item.Status = decision
	item.Note = note
	item.ResolvedBy = actor
	item.ResolvedAt = &at
	s.items[conflictID] = item
	return item, nil
}

type recordingAudit struct {
	mu      sync.Mutex
	actions []string
	after   []map[string]any
}

func (r *recordingAudit) Record(
	_ context.Context, _ identityconflict.Scope, _ string, action, _ string,
	_, after map[string]any, _ string, _ time.Time,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.actions = append(r.actions, action)
	r.after = append(r.after, after)
	return nil
}

func fixedClock() time.Time {
	return time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
}

func sampleConflict() identityconflict.Conflict {
	return identityconflict.Conflict{
		ConflictID:              testID,
		TenantID:                testTenant,
		RegionID:                testRegion,
		DeviceIDHash:            strings.Repeat("a", 64),
		ConflictingDeviceIDHash: strings.Repeat("b", 64),
		Field:                   "mac",
		ValueMasked:             "00:00:5e:**:**:**",
		Source:                  "controller-1",
		Weight:                  1,
		ObservedAt:              fixedClock(),
		Status:                  "OPEN",
		CreatedAt:               fixedClock(),
	}
}

func TestConflictServiceValidationAndResolveAudit(t *testing.T) {
	ctx := context.Background()
	store := &fakeStore{items: map[string]identityconflict.Conflict{testID: sampleConflict()}}
	audit := &recordingAudit{}
	service := identityconflict.NewService(store, audit, identityconflict.WithClock(fixedClock))

	items, err := service.List(ctx, testScope, "open")
	if err != nil || len(items) != 1 || items[0].Status != "OPEN" {
		t.Fatalf("list open = %+v err=%v", items, err)
	}
	if _, err := service.List(ctx, testScope, "BAD"); !errors.Is(err, identityconflict.ErrInvalid) {
		t.Fatalf("invalid status err = %v", err)
	}
	if _, err := service.List(ctx, identityconflict.Scope{}, ""); !errors.Is(err, identityconflict.ErrInvalid) {
		t.Fatalf("missing scope err = %v", err)
	}
	invalidResolves := []identityconflict.ResolveInput{
		{Decision: "MAYBE", Actor: "operator-1"},
		{Decision: "CONFIRMED", Note: strings.Repeat("n", 513), Actor: "operator-1"},
		{Decision: "CONFIRMED"},
	}
	for index, input := range invalidResolves {
		if _, err := service.Resolve(ctx, testScope, testID, input); !errors.Is(err, identityconflict.ErrInvalid) {
			t.Fatalf("invalid resolve %d err = %v", index, err)
		}
	}
	if _, err := service.Resolve(ctx, testScope, "not-a-uuid",
		identityconflict.ResolveInput{Decision: "CONFIRMED", Actor: "operator-1"}); !errors.Is(err, identityconflict.ErrInvalid) {
		t.Fatalf("bad conflict id err = %v", err)
	}

	resolved, err := service.Resolve(ctx, testScope, testID, identityconflict.ResolveInput{
		Decision: "confirmed", Note: "确认归属新设备", Actor: "operator-1",
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if resolved.Status != "CONFIRMED" || resolved.ResolvedBy != "operator-1" ||
		resolved.Note != "确认归属新设备" || resolved.ResolvedAt == nil {
		t.Fatalf("resolved = %+v", resolved)
	}
	if len(audit.actions) != 1 || audit.actions[0] != "identity.conflict.resolve" {
		t.Fatalf("audit actions = %v", audit.actions)
	}
	if audit.after[0]["status"] != "CONFIRMED" || audit.after[0]["decision"] != "CONFIRMED" ||
		audit.after[0]["field"] != "mac" || audit.after[0]["note"] != "确认归属新设备" {
		t.Fatalf("audit after = %+v", audit.after[0])
	}
	if _, err := service.Resolve(ctx, testScope, testID, identityconflict.ResolveInput{
		Decision: "DISMISSED", Actor: "operator-1",
	}); !errors.Is(err, identityconflict.ErrConflict) {
		t.Fatalf("resolved again err = %v", err)
	}
	if _, err := service.Resolve(ctx, testScope, "88888888-8888-4888-8888-888888888888",
		identityconflict.ResolveInput{Decision: "DISMISSED", Actor: "operator-1"}); !errors.Is(err, identityconflict.ErrNotFound) {
		t.Fatalf("missing conflict err = %v", err)
	}
}

func TestConflictHandlerRoutes(t *testing.T) {
	store := &fakeStore{items: map[string]identityconflict.Conflict{testID: sampleConflict()}}
	service := identityconflict.NewService(store, nil, identityconflict.WithClock(fixedClock))
	handler := identityconflict.NewConflictsHandler(service)
	mux := http.NewServeMux()
	mux.Handle("GET /api/v1/identity-conflicts", handler)
	mux.Handle("POST /api/v1/identity-conflicts/{conflictId}/resolve", handler)

	request := func(method, target, body, roles, actor string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("X-Tenant-Id", testTenant)
		req.Header.Set("X-Region-Id", testRegion)
		req.Header.Set("X-Roles", roles)
		if actor != "" {
			req.Header.Set("X-User-Id", actor)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	listed := request(http.MethodGet, "/api/v1/identity-conflicts?status=OPEN", "", "VIEWER", "viewer-1")
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), testID) {
		t.Fatalf("list status=%d body=%s", listed.Code, listed.Body.String())
	}
	badStatus := request(http.MethodGet, "/api/v1/identity-conflicts?status=BAD", "", "VIEWER", "viewer-1")
	if badStatus.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad status code = %d", badStatus.Code)
	}
	resolveTarget := "/api/v1/identity-conflicts/" + testID + "/resolve"
	viewer := request(http.MethodPost, resolveTarget,
		`{"decision":"CONFIRMED"}`, "VIEWER", "viewer-1")
	if viewer.Code != http.StatusForbidden {
		t.Fatalf("viewer resolve code = %d", viewer.Code)
	}
	missingActor := request(http.MethodPost, resolveTarget,
		`{"decision":"CONFIRMED"}`, "OPERATOR", "")
	if missingActor.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing actor code = %d", missingActor.Code)
	}
	badID := request(http.MethodPost, "/api/v1/identity-conflicts/not-a-uuid/resolve",
		`{"decision":"CONFIRMED"}`, "OPERATOR", "operator-1")
	if badID.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad id code = %d", badID.Code)
	}
	badJSON := request(http.MethodPost, resolveTarget, `{"decision":`, "OPERATOR", "operator-1")
	if badJSON.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad json code = %d", badJSON.Code)
	}
	unknownField := request(http.MethodPost, resolveTarget,
		`{"decision":"CONFIRMED","extra":1}`, "OPERATOR", "operator-1")
	if unknownField.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown field code = %d", unknownField.Code)
	}
	badDecision := request(http.MethodPost, resolveTarget,
		`{"decision":"MAYBE"}`, "OPERATOR", "operator-1")
	if badDecision.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad decision code = %d", badDecision.Code)
	}
	resolved := request(http.MethodPost, resolveTarget,
		`{"decision":"CONFIRMED","note":"确认归属"}`, "OPERATOR", "operator-1")
	if resolved.Code != http.StatusOK || !strings.Contains(resolved.Body.String(), `"status":"CONFIRMED"`) {
		t.Fatalf("resolve status=%d body=%s", resolved.Code, resolved.Body.String())
	}
	again := request(http.MethodPost, resolveTarget,
		`{"decision":"DISMISSED"}`, "OPERATOR", "operator-1")
	if again.Code != http.StatusConflict {
		t.Fatalf("resolve again code = %d body=%s", again.Code, again.Body.String())
	}
	missing := request(http.MethodPost, "/api/v1/identity-conflicts/88888888-8888-4888-8888-888888888888/resolve",
		`{"decision":"DISMISSED"}`, "OPERATOR", "operator-1")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing conflict code = %d", missing.Code)
	}
}
