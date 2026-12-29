package auditarchive

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// FR-GOV-03/NFR-SEC-01：区域根哈希锚点上报携带机器身份 X-Api-Key。
func TestHTTPAnchorReporterSendsAPIKey(t *testing.T) {
	var gotKey, gotTenant, gotRegion string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/audit:region-anchors" || r.Method != http.MethodPost {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		gotKey = r.Header.Get("X-Api-Key")
		gotTenant = r.Header.Get("X-Tenant-Id")
		gotRegion = r.Header.Get("X-Region-Id")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	reporter := NewHTTPAnchorReporter(server.URL, "tenant-a", "region-east")
	reporter.APIKey = "tcgp_ak_anchor"
	reporter.Client = &http.Client{Timeout: time.Second}
	err := reporter.ReportAnchor(context.Background(), Anchor{
		TenantID: "tenant-a", RegionID: "region-east", ChainScope: "region-east",
		AnchorDate: "2026-12-29", ChainLength: 3, RootHash: "abc",
	})
	if err != nil {
		t.Fatalf("锚点上报失败: %v", err)
	}
	if gotKey != "tcgp_ak_anchor" || gotTenant != "tenant-a" || gotRegion != "region-east" {
		t.Fatalf("锚点上报认证/上下文头错误: key=%q tenant=%q region=%q", gotKey, gotTenant, gotRegion)
	}
}
