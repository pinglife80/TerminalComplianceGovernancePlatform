package lists

import (
	"context"
	"encoding/hex"
	"errors"
	"testing"
	"time"
)

// TestBatchCreateUpdateSkipAndAudit 覆盖 FR-POL-04 批量写入 CREATE/UPDATE/SKIP 与错误回执。
func TestBatchCreateUpdateSkipAndAudit(t *testing.T) {
	env := newTestEnv(t, Options{})
	ctx := context.Background()
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "batch-list", MatchType: MatchExact})

	createResult := mustBatch(t, env, scopeA(), "operator", list.ID, ModeCreate,
		EntryInput{Value: "192.0.2.21", Source: SourceAPI},
		EntryInput{Value: "192.0.2.22", Source: SourceAPI},
		EntryInput{Value: "192.0.2.21", Source: SourceAPI},
		EntryInput{Value: "   ", Source: SourceAPI},
	)
	if createResult.Total != 4 || createResult.Created != 2 || createResult.Failed != 2 || createResult.Version != 2 {
		t.Fatalf("create result = %+v", createResult)
	}
	if len(createResult.Errors) != 2 ||
		createResult.Errors[0].Row != 3 || createResult.Errors[0].Field != "value" ||
		createResult.Errors[1].Row != 4 || createResult.Errors[1].Field != "value" {
		t.Fatalf("create errors = %+v", createResult.Errors)
	}
	for _, rowErr := range createResult.Errors {
		if rowErr.Reason == "" || rowErr.Reason == "192.0.2.21" {
			t.Fatalf("row error reason should not echo plaintext: %+v", rowErr)
		}
	}

	updateResult := mustBatch(t, env, scopeA(), "operator", list.ID, ModeUpdate,
		EntryInput{Value: "192.0.2.21", Source: SourceManual, Reason: "updated-by-operator"},
		EntryInput{Value: "192.0.2.99", Source: SourceManual},
	)
	if updateResult.Updated != 1 || updateResult.Failed != 1 || updateResult.Created != 0 {
		t.Fatalf("update result = %+v", updateResult)
	}
	if updateResult.Errors[0].Row != 2 || updateResult.Errors[0].Reason == "" {
		t.Fatalf("update errors = %+v", updateResult.Errors)
	}
	matched := mustMatch(t, env, scopeA(), "192.0.2.21", list.ID)
	if !matched.Matched || matched.Matches[0].Source != SourceManual || matched.Matches[0].Reason != "updated-by-operator" {
		t.Fatalf("updated match = %+v", matched)
	}

	skipResult := mustBatch(t, env, scopeA(), "operator", list.ID, ModeSkip,
		EntryInput{Value: "192.0.2.21", Source: SourceManual},
		EntryInput{Value: "192.0.2.23", Source: SourceManual},
	)
	if skipResult.Skipped != 1 || skipResult.Created != 1 || skipResult.Failed != 0 {
		t.Fatalf("skip result = %+v", skipResult)
	}
	if result := mustMatch(t, env, scopeA(), "192.0.2.23", list.ID); !result.Matched {
		t.Fatalf("skip-created entry should match: %+v", result)
	}

	// 错误回执不包含明文；条目分页只返回脱敏占位与 HMAC。
	page, err := env.service.ListEntries(ctx, scopeA(), list.ID, EntryActive, Paging{Page: 1, PageSize: 2})
	if err != nil {
		t.Fatalf("list entries: %v", err)
	}
	if page.Total != 3 || len(page.Items) != 2 {
		t.Fatalf("entry page = %+v", page)
	}
	for _, entry := range page.Items {
		if len(entry.ValueHMAC) != 32 {
			t.Fatalf("value hmac length = %d", len(entry.ValueHMAC))
		}
		if string(entry.ValueCipher) == "192.0.2.21" || string(entry.ValueCipher) == "192.0.2.22" {
			t.Fatalf("entry cipher must not contain plaintext")
		}
	}
	entryResponse := newEntryResponse(page.Items[0])
	if entryResponse.ValueMasked != "***" || len(entryResponse.ValueHMAC) != 64 {
		t.Fatalf("entry response = %+v", entryResponse)
	}
	if _, err := hex.DecodeString(entryResponse.ValueHMAC); err != nil {
		t.Fatalf("value hmac is not hex: %v", err)
	}

	// 审计哈希链可校验且不含条目明文。
	events, err := env.audit.List(ctx, scopeA(), list.ID)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if len(events) < 4 {
		t.Fatalf("audit events = %d", len(events))
	}
	for _, event := range events {
		for _, value := range event.Detail {
			if text, ok := value.(string); ok && (text == "192.0.2.21" || text == "192.0.2.22") {
				t.Fatalf("audit detail leaked plaintext: %+v", event)
			}
		}
	}
	verification, err := env.audit.Verify(ctx, scopeA())
	if err != nil || !verification.Valid || verification.Length < 4 {
		t.Fatalf("audit verification = %+v err=%v", verification, err)
	}
}

// TestImportCSVTSVJSONModesAndReceipts 覆盖 FR-POL-04 导入格式、逐行错误回执与导入记录审计。
func TestImportCSVTSVJSONModesAndReceipts(t *testing.T) {
	env := newTestEnv(t, Options{})
	ctx := context.Background()
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "import-list", MatchType: MatchExact})

	csvContent := "value,matchType,source,expireAt\n" +
		"198.51.100.1,EXACT,IMPORT,2027-01-01T00:00:00Z\n" +
		"^bad[,REGEX,IMPORT,\n" +
		",EXACT,IMPORT,\n" +
		"2001:db8::/32,CIDR,IMPORT,not-a-time\n"
	report, err := env.service.Import(ctx, scopeA(), "operator", ImportRequest{
		ListID: list.ID, Format: FormatCSV, Mode: ModeCreate, Content: csvContent,
	})
	if err != nil {
		t.Fatalf("import csv: %v", err)
	}
	if report.Total != 4 || report.Created != 1 || report.Failed != 3 || len(report.Errors) != 3 {
		t.Fatalf("csv report = %+v", report)
	}
	if report.Errors[0].Row != 3 || report.Errors[0].Field != "value" ||
		report.Errors[1].Row != 4 || report.Errors[1].Field != "value" ||
		report.Errors[2].Row != 5 || report.Errors[2].Field != "expireAt" {
		t.Fatalf("csv errors = %+v", report.Errors)
	}
	if report.ReportID == "" || report.Format != FormatCSV || report.Mode != ModeCreate {
		t.Fatalf("csv report metadata = %+v", report)
	}
	if mustMatch(t, env, scopeA(), "198.51.100.1", list.ID).Matched != true {
		t.Fatalf("imported entry should match")
	}
	if mustMatch(t, env, scopeA(), "2001:db8::1", list.ID).Matched {
		t.Fatalf("failed row should not be stored")
	}
	stored, err := env.service.GetImportReport(ctx, scopeA(), list.ID, report.ReportID)
	if err != nil || stored.ReportID != report.ReportID || stored.Created != 1 || len(stored.Errors) != 3 {
		t.Fatalf("stored report = %+v err=%v", stored, err)
	}

	// JSON 包装 + UPDATE：已存在更新，缺失行返回错误回执。
	jsonUpdate := `{"entries":[{"value":"198.51.100.1","source":"API","reason":"json-updated"},` +
		`{"value":"198.51.100.2","matchType":"EXACT"}]}`
	updateReport, err := env.service.Import(ctx, scopeA(), "operator", ImportRequest{
		ListID: list.ID, Format: FormatJSON, Mode: ModeUpdate, Content: jsonUpdate,
	})
	if err != nil {
		t.Fatalf("import json update: %v", err)
	}
	if updateReport.Total != 2 || updateReport.Updated != 1 || updateReport.Failed != 1 ||
		len(updateReport.Errors) != 1 || updateReport.Errors[0].Row != 2 {
		t.Fatalf("json update report = %+v", updateReport)
	}
	if result := mustMatch(t, env, scopeA(), "198.51.100.1", list.ID); !result.Matched || result.Matches[0].Reason != "json-updated" {
		t.Fatalf("json updated match = %+v", result)
	}

	// JSON 数组 + SKIP：已存在跳过，新值创建。
	jsonSkip := `[{"value":"198.51.100.1"},{"value":"198.51.100.3","matchType":"WILDCARD","source":"IMPORT"}]`
	skipReport, err := env.service.Import(ctx, scopeA(), "operator", ImportRequest{
		ListID: list.ID, Format: FormatJSON, Mode: ModeSkip, Content: jsonSkip,
	})
	if err != nil {
		t.Fatalf("import json skip: %v", err)
	}
	if skipReport.Total != 2 || skipReport.Skipped != 1 || skipReport.Created != 1 || skipReport.Failed != 0 {
		t.Fatalf("json skip report = %+v", skipReport)
	}
	if !mustMatch(t, env, scopeA(), "198.51.100.3", list.ID).Matched {
		t.Fatalf("skip-created entry should match")
	}

	// TSV 导入与新行。
	tsvContent := "value\tmatchType\tsource\n203.0.113.5\tEXACT\tIMPORT\n"
	tsvReport, err := env.service.Import(ctx, scopeA(), "operator", ImportRequest{
		ListID: list.ID, Format: FormatTSV, Mode: ModeCreate, Content: tsvContent,
	})
	if err != nil || tsvReport.Created != 1 || tsvReport.Failed != 0 {
		t.Fatalf("tsv report = %+v err=%v", tsvReport, err)
	}
	if !mustMatch(t, env, scopeA(), "203.0.113.5", list.ID).Matched {
		t.Fatalf("tsv entry should match")
	}

	// 非法结构与不支持格式返回校验错误。
	invalidRequests := []ImportRequest{
		{ListID: list.ID, Format: ImportFormat("XLSX"), Mode: ModeCreate, Content: "value\n1\n"},
		{ListID: list.ID, Format: FormatJSON, Mode: ModeCreate, Content: "{"},
		{ListID: list.ID, Format: FormatCSV, Mode: ModeCreate, Content: "value,matchType\n"},
		{ListID: list.ID, Format: FormatCSV, Mode: ModeCreate, Content: ""},
		{ListID: list.ID, Format: FormatCSV, Mode: ImportMode("UPSERT"), Content: "value\n1\n"},
		{ListID: list.ID, Format: FormatCSV, Mode: ModeCreate, Content: "other\n1\n"},
	}
	for i, request := range invalidRequests {
		if _, err := env.service.Import(ctx, scopeA(), "operator", request); !errors.Is(err, ErrValidation) {
			t.Fatalf("invalid request %d error = %v, want ErrValidation", i, err)
		}
	}

	// 导入审计事件与哈希链校验。
	events, err := env.audit.List(ctx, scopeA(), list.ID)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	importCount := 0
	for _, event := range events {
		if event.Action == AuditEntriesImported {
			importCount++
		}
	}
	if importCount != 4 {
		t.Fatalf("import audit events = %d, want 4", importCount)
	}
	verification, _ := env.audit.Verify(ctx, scopeA())
	if !verification.Valid {
		t.Fatalf("audit chain invalid: %+v", verification)
	}
}

// TestImportEntryExpireAtParsed 验证导入的 expireAt 被解析并参与到期过滤。
func TestImportEntryExpireAtParsed(t *testing.T) {
	env := newTestEnv(t, Options{})
	ctx := context.Background()
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "import-expire", MatchType: MatchExact})
	expire := testBaseTime.Add(time.Hour).Format(time.RFC3339)
	content := "value,source,expireAt\n198.51.100.9,IMPORT," + expire + "\n"
	report, err := env.service.Import(ctx, scopeA(), "operator", ImportRequest{
		ListID: list.ID, Format: FormatCSV, Mode: ModeCreate, Content: content,
	})
	if err != nil || report.Created != 1 {
		t.Fatalf("import report = %+v err=%v", report, err)
	}
	if !mustMatch(t, env, scopeA(), "198.51.100.9", list.ID).Matched {
		t.Fatalf("entry should be active before expireAt")
	}
	env.clock.Set(testBaseTime.Add(time.Hour))
	if mustMatch(t, env, scopeA(), "198.51.100.9", list.ID).Matched {
		t.Fatalf("entry should not match at expireAt")
	}
}
