package health

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthEndpoint(t *testing.T) {
	srv := httptest.NewServer(NewHandler("region-test", "9.9.9"))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/health")
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var body Response
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if body.Status != "UP" || body.Service != "data-plane" {
		t.Fatalf("unexpected body: %+v", body)
	}
	if body.RegionID != "region-test" || body.Version != "9.9.9" {
		t.Fatalf("unexpected identity: %+v", body)
	}
	if body.Time == "" {
		t.Fatal("time is empty")
	}
}
