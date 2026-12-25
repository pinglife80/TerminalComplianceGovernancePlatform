package lists

import (
	"encoding/csv"
	"net/http"
	"strings"
	"testing"
)

func TestHandlerExportEntriesReturnsMaskedCSVAndAudit(t *testing.T) {
	env := newTestEnv(t, Options{})
	handler := NewHandler(env.service)
	list := mustCreateList(t, env, scopeA(), "admin-1", CreateListInput{
		Name: "export-list", MatchType: MatchExact, TargetRegions: []string{testRegionA},
	})
	mustBatch(t, env, scopeA(), "admin-1", list.ID, ModeCreate,
		EntryInput{Value: "192.0.2.10", Source: "API"},
		EntryInput{Value: "192.0.2.11", Source: "API", Reason: "comma, quote \" reason"})

	recorder := performListRequest(t, handler, http.MethodGet,
		"/api/v1/lists/"+list.ID+"/export?state=ACTIVE", "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/csv") {
		t.Fatalf("content-type = %q", got)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("cache-control = %q", got)
	}
	if got := recorder.Header().Get("X-TCGP-Export-Rows"); got != "2" {
		t.Fatalf("rows header = %q", got)
	}
	if got := recorder.Header().Get("X-TCGP-Export-Truncated"); got != "false" {
		t.Fatalf("truncated header = %q", got)
	}
	body := recorder.Body.String()
	if strings.Contains(body, "192.0.2.10") || strings.Contains(body, "192.0.2.11") {
		t.Fatalf("export leaked plaintext: %s", body)
	}
	rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("csv rows = %d, want 3", len(rows))
	}
	header := rows[0]
	column := func(name string) int {
		for i, item := range header {
			if item == name {
				return i
			}
		}
		t.Fatalf("missing column %s in %v", name, header)
		return -1
	}
	for _, row := range rows[1:] {
		if row[column("valueMasked")] != "***" {
			t.Fatalf("valueMasked = %q", row[column("valueMasked")])
		}
		if len(row[column("valueHmac")]) != 64 {
			t.Fatalf("valueHmac length = %d", len(row[column("valueHmac")]))
		}
		if row[column("listId")] != list.ID {
			t.Fatalf("listId = %q", row[column("listId")])
		}
	}
	reasonFound := false
	for _, row := range rows[1:] {
		if row[column("reason")] == `comma, quote " reason` {
			reasonFound = true
		}
	}
	if !reasonFound {
		t.Fatalf("reason roundtrip failed: rows=%v", rows)
	}

	events, err := env.audit.List(t.Context(), scopeA(), list.ID)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	foundExport := false
	for _, event := range events {
		if event.Action == AuditEntriesExported {
			foundExport = true
			if event.Detail["exported"] != 2 || event.Detail["total"] != 2 ||
				event.Detail["truncated"] != false {
				t.Fatalf("export audit detail = %+v", event.Detail)
			}
		}
	}
	if !foundExport {
		t.Fatalf("missing export audit event: %+v", events)
	}

	invalid := performListRequest(t, handler, http.MethodGet,
		"/api/v1/lists/"+list.ID+"/export?state=INVALID", "", nil)
	assertListError(t, invalid, http.StatusUnprocessableEntity, codeInvalidArgument)
}

func TestExportEntriesTruncatesAtLimitAndFiltersState(t *testing.T) {
	env := newTestEnv(t, Options{MaxExportRows: 1})
	list := mustCreateList(t, env, scopeA(), "admin-1", CreateListInput{
		Name: "export-limit", MatchType: MatchExact, TargetRegions: []string{testRegionA},
	})
	result := mustBatch(t, env, scopeA(), "admin-1", list.ID, ModeCreate,
		EntryInput{Value: "192.0.2.20", Source: "API"},
		EntryInput{Value: "192.0.2.21", Source: "API"})
	if result.Created != 2 {
		t.Fatalf("batch result = %+v", result)
	}
	exported, err := env.service.ExportEntries(
		t.Context(), scopeA(), "admin-1", list.ID, EntryActive)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if len(exported.Entries) != 1 || exported.Total != 2 || !exported.Truncated || exported.Limit != 1 {
		t.Fatalf("exported = %+v", exported)
	}
	disabled, err := env.service.ExportEntries(
		t.Context(), scopeA(), "admin-1", list.ID, EntryDisabled)
	if err != nil {
		t.Fatalf("export disabled: %v", err)
	}
	if len(disabled.Entries) != 0 || disabled.Total != 0 || disabled.Truncated {
		t.Fatalf("disabled export = %+v", disabled)
	}
}
