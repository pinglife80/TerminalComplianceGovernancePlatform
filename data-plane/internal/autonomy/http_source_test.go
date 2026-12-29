package autonomy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// M3-02/NFR-AVL-02：期望快照从中心 desired-state 拉取，携带租户/区域上下文并按版本摘要对账。
func TestControlPlaneDesiredSourceFetch(t *testing.T) {
	var gotTenant, gotRegion, gotRoles string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/rules:desired-state" || r.Method != http.MethodGet {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		gotTenant = r.Header.Get("X-Tenant-Id")
		gotRegion = r.Header.Get("X-Region-Id")
		gotRoles = r.Header.Get("X-Roles")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tenantId":"tenanta",
			"regionId":"regioneast",
			"releases":[
				{"ruleId":"r2","ruleVersion":1,"desiredVersion":5,"checksum":"c2","status":"ACTIVE"},
				{"ruleId":"r1","ruleVersion":3,"desiredVersion":7,"checksum":"c1","status":"DISTRIBUTING"}
			]
		}`))
	}))
	defer server.Close()

	source := NewControlPlaneDesiredSource(server.URL, "tenant-a", "region-east")
	source.Now = func() time.Time { return time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC) }
	snapshot, err := source.Fetch(context.Background())
	if err != nil {
		t.Fatalf("拉取期望状态失败: %v", err)
	}
	if gotTenant != "tenant-a" || gotRegion != "region-east" || gotRoles != "ADMIN" {
		t.Fatalf("期望状态请求未携带正确上下文: tenant=%s region=%s roles=%s", gotTenant, gotRegion, gotRoles)
	}
	if snapshot.Version != 7 || len(snapshot.Rules) != 2 {
		t.Fatalf("快照版本或规则数错误: %+v", snapshot)
	}
	if snapshot.Rules[0].RuleID != "r1" || snapshot.Rules[1].RuleID != "r2" {
		t.Fatalf("规则应按 ruleId 排序: %+v", snapshot.Rules)
	}
	if snapshot.Checksum == "" || snapshot.CapturedAt.IsZero() {
		t.Fatalf("快照缺少摘要或采集时间: %+v", snapshot)
	}
}

// FR-GOV-03/NFR-SEC-01：期望状态拉取携带机器身份 X-Api-Key，兼容生产关闭测试身份头。
func TestControlPlaneDesiredSourceSendsAPIKey(t *testing.T) {
	var gotKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-Api-Key")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tenantId":"tenant-a","regionId":"region-east","releases":[]}`))
	}))
	defer server.Close()

	source := NewControlPlaneDesiredSource(server.URL, "tenant-a", "region-east")
	source.APIKey = "tcgp_ak_autonomy"
	if _, err := source.Fetch(context.Background()); err != nil {
		t.Fatalf("拉取期望状态失败: %v", err)
	}
	if gotKey != "tcgp_ak_autonomy" {
		t.Fatalf("未携带 X-Api-Key: %q", gotKey)
	}
}

// M3-02/NFR-AVL-02：中心不可达或返回非 2xx 时返回错误，由对账器保持缓存并累计失败。
func TestControlPlaneDesiredSourceErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	source := NewControlPlaneDesiredSource(server.URL, "tenant-a", "region-east")
	if _, err := source.Fetch(context.Background()); err == nil {
		t.Fatalf("中心 503 应返回错误")
	}

	invalid := &ControlPlaneDesiredSource{BaseURL: "", TenantID: "t", RegionID: "r"}
	if _, err := invalid.Fetch(context.Background()); err == nil {
		t.Fatalf("缺少中心地址应返回错误")
	}
}

// M3-02/NFR-AVL-02：本地实际生效快照文件读取、缺失为空快照、损坏报错。
func TestFileActualSourceCurrent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "actual.json")
	source := NewFileActualSource(path)
	source.Now = func() time.Time { return time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC) }

	empty, err := source.Current(context.Background())
	if err != nil || len(empty.Rules) != 0 || empty.Version != 0 {
		t.Fatalf("缺失文件应返回空实际快照: snapshot=%+v err=%v", empty, err)
	}

	body := `{"version":6,"rules":[{"ruleId":"r1","ruleVersion":3,"checksum":"c1"}],"capturedAt":"2026-12-08T00:00:00Z"}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("写入实际快照失败: %v", err)
	}
	snapshot, err := source.Current(context.Background())
	if err != nil || snapshot.Version != 6 || len(snapshot.Rules) != 1 || snapshot.Rules[0].Checksum != "c1" {
		t.Fatalf("实际快照解析错误: snapshot=%+v err=%v", snapshot, err)
	}

	if err := os.WriteFile(path, []byte("not-json"), 0o600); err != nil {
		t.Fatalf("写入损坏快照失败: %v", err)
	}
	if _, err := source.Current(context.Background()); err == nil {
		t.Fatalf("损坏实际快照应返回错误")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := source.Current(ctx); err == nil {
		t.Fatalf("上下文取消应返回错误")
	}
}
