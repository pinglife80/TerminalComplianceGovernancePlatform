package lists

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

// TestRevokeEntriesBulkAndAudit_STD_DATA_01 验证名单批量撤销按目标区域副本一次性禁用、
// 推进名单版本使缓存失效、写入审计且不回显 L3 明文（§11.4 名单批量撤销）。
func TestRevokeEntriesBulkAndAudit_STD_DATA_01(t *testing.T) {
	env := newTestEnv(t, Options{})
	ctx := context.Background()
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{
		Name: "bulk-revoke-list", MatchType: MatchExact,
		TargetRegions: []string{testRegionA, testRegionB},
	})
	mustBatch(t, env, scopeA(), "operator", list.ID, ModeCreate,
		EntryInput{Value: "198.51.100.10"},
		EntryInput{Value: "198.51.100.11"},
		EntryInput{Value: "198.51.100.12"},
	)
	page, err := env.service.ListEntries(ctx, scopeA(), list.ID, EntryActive, Paging{Page: 1, PageSize: 20})
	if err != nil || page.Total != 3 {
		t.Fatalf("entries = %+v err=%v", page, err)
	}
	revokeIDs := []string{page.Items[0].ID, page.Items[1].ID}

	result, err := env.service.RevokeEntries(ctx, scopeA(), "operator-1", RevokeRequest{
		ListID: list.ID, EntryIDs: revokeIDs, Reason: "emergency bulk revoke",
	})
	if err != nil {
		t.Fatalf("revoke by ids: %v", err)
	}
	if result.Mode != RevokeModeIDs || result.Requested != 2 || result.Revoked != 4 ||
		result.ListID != list.ID || result.Reason != "emergency bulk revoke" {
		t.Fatalf("revoke result = %+v", result)
	}
	if result.Version != 3 {
		t.Fatalf("list version = %d, want 3", result.Version)
	}
	active, _ := env.service.ListEntries(ctx, scopeA(), list.ID, EntryActive, Paging{Page: 1, PageSize: 20})
	if active.Total != 1 {
		t.Fatalf("active entries after id revoke = %d, want 1", active.Total)
	}
	disabled, _ := env.service.ListEntries(ctx, scopeA(), list.ID, EntryDisabled, Paging{Page: 1, PageSize: 20})
	if disabled.Total != 2 || disabled.Items[0].Reason != "emergency bulk revoke" ||
		disabled.Items[0].UpdatedBy != "operator-1" {
		t.Fatalf("disabled entries = %+v", disabled)
	}

	allResult, err := env.service.RevokeEntries(ctx, scopeA(), "operator-2", RevokeRequest{
		ListID: list.ID, All: true, Reason: "emergency disable all",
	})
	if err != nil {
		t.Fatalf("revoke all: %v", err)
	}
	if allResult.Mode != RevokeModeAll || allResult.Requested != 0 || allResult.Revoked != 2 ||
		allResult.Version != 4 {
		t.Fatalf("revoke all result = %+v", allResult)
	}
	again, err := env.service.RevokeEntries(ctx, scopeA(), "operator-2", RevokeRequest{
		ListID: list.ID, All: true, Reason: "emergency disable all",
	})
	if err != nil {
		t.Fatalf("idempotent revoke all: %v", err)
	}
	if again.Revoked != 0 || again.Version != 4 {
		t.Fatalf("idempotent revoke result = %+v", again)
	}

	events, _ := env.audit.List(ctx, scopeA(), list.ID)
	revokeEvents := 0
	for _, event := range events {
		if event.Action != AuditEntriesRevoked {
			continue
		}
		revokeEvents++
		if event.Reason == "" || event.Detail["mode"] == nil || event.Detail["revoked"] == nil {
			t.Fatalf("revoke audit = %+v", event)
		}
	}
	if revokeEvents != 3 {
		t.Fatalf("revoke audit count = %d, want 3", revokeEvents)
	}
	verification, _ := env.audit.Verify(ctx, scopeA())
	if !verification.Valid {
		t.Fatalf("audit chain invalid: %+v", verification)
	}
}

func TestRevokeEntriesValidation_STD_DATA_01(t *testing.T) {
	env := newTestEnv(t, Options{})
	ctx := context.Background()
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "revoke-validation"})
	cases := []RevokeRequest{
		{ListID: list.ID, All: true},
		{ListID: list.ID, All: true, EntryIDs: []string{"ent-1"}, Reason: "both"},
		{ListID: list.ID, Reason: "neither"},
	}
	for _, req := range cases {
		if _, err := env.service.RevokeEntries(ctx, scopeA(), "operator", req); !errors.Is(err, ErrValidation) {
			t.Fatalf("revoke %+v error = %v, want ErrValidation", req, err)
		}
	}
	if _, err := env.service.RevokeEntries(ctx, Scope{TenantID: testTenantA, RegionID: testRegionB},
		"operator", RevokeRequest{ListID: list.ID, All: true, Reason: "cross region"}); !errors.Is(err, ErrOutOfScope) {
		t.Fatalf("cross-region revoke error = %v", err)
	}
}

func TestRevokeEntriesHandler_STD_DATA_01(t *testing.T) {
	env := newTestEnv(t, Options{})
	handler := NewHandler(env.service)
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "revoke-http"})
	mustBatch(t, env, scopeA(), "admin", list.ID, ModeCreate, EntryInput{Value: "203.0.113.77"})
	page, err := env.service.ListEntries(context.Background(), scopeA(), list.ID, EntryActive, Paging{Page: 1, PageSize: 10})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("entries = %+v err=%v", page, err)
	}

	recorder := performListRequest(t, handler, http.MethodPost,
		"/api/v1/lists/"+list.ID+"/entries:revoke",
		`{"entryIds":["`+page.Items[0].ID+`"],"reason":"emergency"}`,
		map[string]string{headerRoles: "VIEWER"})
	assertListError(t, recorder, http.StatusForbidden, codeForbidden)

	recorder = performListRequest(t, handler, http.MethodPost,
		"/api/v1/lists/"+list.ID+"/entries:revoke",
		`{"all":true,"reason":"   "}`, map[string]string{headerRoles: "OPERATOR"})
	assertListError(t, recorder, http.StatusUnprocessableEntity, codeInvalidArgument)

	recorder = performListRequest(t, handler, http.MethodPost,
		"/api/v1/lists/"+list.ID+"/entries:revoke",
		`{"all":true,"entryIds":["`+page.Items[0].ID+`"],"reason":"both"}`,
		map[string]string{headerRoles: "OPERATOR"})
	assertListError(t, recorder, http.StatusUnprocessableEntity, codeInvalidArgument)

	recorder = performListRequest(t, handler, http.MethodPost,
		"/api/v1/lists/"+list.ID+"/entries:revoke",
		`{"entryIds":["`+page.Items[0].ID+`"],"reason":"emergency"}`,
		map[string]string{headerRoles: "OPERATOR"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("revoke status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), "203.0.113.77") {
		t.Fatalf("revoke response leaked plaintext: %s", recorder.Body.String())
	}
	response := decodeListBody[revokeResponse](t, recorder)
	if response.ListID != list.ID || response.Mode != RevokeModeIDs || response.Requested != 1 ||
		response.Revoked != 1 || response.Reason != "emergency" || response.RevokedAt.IsZero() {
		t.Fatalf("revoke response = %+v", response)
	}
}
