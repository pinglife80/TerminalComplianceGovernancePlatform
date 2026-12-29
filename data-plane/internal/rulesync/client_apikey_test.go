package rulesync

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// FR-GOV-03/NFR-SEC-01：规则同步内部调用携带机器身份 X-Api-Key，兼容生产关闭测试身份头。
func TestClientSendsAPIKeyHeader(t *testing.T) {
	var gotKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-Api-Key")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tenantId":"tenant-a","regionId":"region-east","releases":[]}`))
	}))
	defer server.Close()

	client, err := NewClient(server.URL, "tenant-a", "region-east", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	client.APIKey = "tcgp_ak_rule_sync"
	if _, err := client.Fetch(context.Background()); err != nil {
		t.Fatalf("拉取期望状态失败: %v", err)
	}
	if gotKey != "tcgp_ak_rule_sync" {
		t.Fatalf("未携带 X-Api-Key: %q", gotKey)
	}
}
