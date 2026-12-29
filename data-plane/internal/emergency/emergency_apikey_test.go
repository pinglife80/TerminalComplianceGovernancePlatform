package emergency

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// FR-GOV-03/NFR-SEC-01：急停状态同步携带机器身份 X-Api-Key。
func TestHTTPClientSendsAPIKeyHeader(t *testing.T) {
	var gotKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-Api-Key")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[],"readOnly":false,"regionShed":false}`))
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "tenant-a", "region-east", time.Second)
	client.APIKey = "tcgp_ak_emergency"
	if _, err := client.Fetch(context.Background()); err != nil {
		t.Fatalf("拉取急停状态失败: %v", err)
	}
	if gotKey != "tcgp_ak_emergency" {
		t.Fatalf("未携带 X-Api-Key: %q", gotKey)
	}
}
