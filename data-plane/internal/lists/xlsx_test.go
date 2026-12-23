package lists

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

// buildTestXLSX 构造最小 .xlsx 工作簿（sharedStrings + sheet1），用于验证 Excel 导入。
func buildTestXLSX(t *testing.T, shared []string, sheetXML string) string {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	write := func(name, body string) {
		writer, err := archive.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := writer.Write([]byte(body)); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}
	var sharedBody strings.Builder
	sharedBody.WriteString(`<?xml version="1.0" encoding="UTF-8"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	for _, item := range shared {
		sharedBody.WriteString(`<si><t>` + item + `</t></si>`)
	}
	sharedBody.WriteString(`</sst>`)
	write("xl/sharedStrings.xml", sharedBody.String())
	write("xl/worksheets/sheet1.xml", `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`+sheetXML+`</sheetData></worksheet>`)
	if err := archive.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return base64.StdEncoding.EncodeToString(buffer.Bytes())
}

// M3-04/FR-POL-04：Excel(.xlsx) 批量导入、逐行错误回执与 UPDATE 语义。
func TestImportXLSXImportAndReceipts(t *testing.T) {
	env := newTestEnv(t, Options{})
	ctx := context.Background()
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "xlsx-list", MatchType: MatchExact})

	shared := []string{"value", "matchType", "source", "203.0.113.20", "EXACT", "IMPORT", "198.51.100.0/24", "CIDR"}
	sheet := `<row r="1">` +
		`<c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s"><v>2</v></c>` +
		`</row>` +
		`<row r="2">` +
		`<c r="A2" t="s"><v>3</v></c><c r="B2" t="s"><v>4</v></c><c r="C2" t="s"><v>5</v></c>` +
		`</row>` +
		`<row r="3"><c r="A3" t="inlineStr"><is><t>2001:db8::/32</t></is></c><c r="B3" t="s"><v>7</v></c></row>` +
		`<row r="4"><c r="A4" t="inlineStr"><is><t></t></is></c><c r="B4" t="s"><v>4</v></c></row>` +
		`<row r="5"><c r="A5" t="inlineStr"><is><t>^bad[</t></is></c><c r="B5" t="inlineStr"><is><t>REGEX</t></is></c></row>`
	content := buildTestXLSX(t, shared, sheet)

	report, err := env.service.Import(ctx, scopeA(), "operator", ImportRequest{
		ListID: list.ID, Format: FormatXLSX, Mode: ModeCreate, Content: content,
	})
	if err != nil {
		t.Fatalf("import xlsx: %v", err)
	}
	if report.Format != FormatXLSX || report.Total != 4 || report.Created != 2 || report.Failed != 2 {
		t.Fatalf("xlsx report = %+v", report)
	}
	if len(report.Errors) != 2 || report.Errors[0].Row != 4 || report.Errors[0].Field != "value" ||
		report.Errors[1].Row != 5 || report.Errors[1].Field != "value" {
		t.Fatalf("xlsx errors = %+v", report.Errors)
	}
	if !mustMatch(t, env, scopeA(), "203.0.113.20", list.ID).Matched {
		t.Fatalf("xlsx created exact entry should match")
	}
	if !mustMatch(t, env, scopeA(), "2001:db8::1", list.ID).Matched {
		t.Fatalf("xlsx created CIDR entry should match")
	}

	// data URL 前缀 + UPDATE 更新既有条目。
	updateSheet := `<row r="1"><c r="A1" t="inlineStr"><is><t>value</t></is></c><c r="B1" t="inlineStr"><is><t>source</t></is></c><c r="C1" t="inlineStr"><is><t>reason</t></is></c></row>` +
		`<row r="2"><c r="A2" t="inlineStr"><is><t>203.0.113.20</t></is></c><c r="B2" t="inlineStr"><is><t>API</t></is></c><c r="C2" t="inlineStr"><is><t>xlsx-updated</t></is></c></row>`
	updateContent := "data:application/vnd.openxmlformats-officedocument.spreadsheetml.sheet;base64," + buildTestXLSX(t, nil, updateSheet)
	updateReport, err := env.service.Import(ctx, scopeA(), "operator", ImportRequest{
		ListID: list.ID, Format: FormatXLSX, Mode: ModeUpdate, Content: updateContent,
	})
	if err != nil || updateReport.Updated != 1 || updateReport.Failed != 0 {
		t.Fatalf("xlsx update report = %+v err=%v", updateReport, err)
	}
	if result := mustMatch(t, env, scopeA(), "203.0.113.20", list.ID); !result.Matched || result.Matches[0].Reason != "xlsx-updated" {
		t.Fatalf("xlsx updated match = %+v", result)
	}
}

// M3-04/FR-POL-04：损坏的 XLSX/base64 输入返回校验错误，不泄露内部异常。
func TestImportXLSXRejectsInvalidWorkbook(t *testing.T) {
	env := newTestEnv(t, Options{})
	list := mustCreateList(t, env, scopeA(), "admin", CreateListInput{Name: "xlsx-invalid", MatchType: MatchExact})
	for i, content := range []string{"not-base64!!", base64.StdEncoding.EncodeToString([]byte("not-a-zip")), ""} {
		_, err := env.service.Import(context.Background(), scopeA(), "operator", ImportRequest{
			ListID: list.ID, Format: FormatXLSX, Mode: ModeCreate, Content: content,
		})
		if !errors.Is(err, ErrValidation) {
			t.Fatalf("case %d error = %v, want ErrValidation", i, err)
		}
	}
}
