package emergency

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

const testRegion = "22222222-2222-4222-8222-222222222222"

func TestGuardMatchesGlobalRegionAndDeviceGroup(t *testing.T) {
	guard := NewGuard(testRegion)
	if guard.Stopped("") || guard.Stopped("office") {
		t.Fatal("fresh guard must not stop enforcement")
	}

	guard.Update(Snapshot{Stops: []Stop{
		{StopID: "g", Scope: ScopeGlobal, Enabled: true},
	}})
	if !guard.Stopped("") || !guard.Stopped("office") {
		t.Fatal("global stop must apply to every device")
	}

	guard.Update(Snapshot{Stops: []Stop{
		{StopID: "r", Scope: ScopeRegion, RegionID: testRegion, Enabled: true},
		{StopID: "d", Scope: ScopeDeviceGroup, RegionID: testRegion, DeviceGroup: "finance", Enabled: true},
		{StopID: "off", Scope: ScopeDeviceGroup, RegionID: testRegion, DeviceGroup: "lab", Enabled: false},
		{StopID: "other-region", Scope: ScopeDeviceGroup, RegionID: "33333333-3333-4333-8333-333333333333", DeviceGroup: "office", Enabled: true},
	}})
	if !guard.Stopped("office") || !guard.Stopped("") {
		t.Fatal("region stop must apply to every device in the region")
	}
	status := guard.Status()
	if !status.Stopped || !status.Region || status.Global {
		t.Fatalf("unexpected status = %+v", status)
	}
	if len(status.DeviceGroups) != 1 || status.DeviceGroups[0] != "finance" {
		t.Fatalf("device groups = %+v", status.DeviceGroups)
	}

	guard.Update(Snapshot{Stops: []Stop{
		{StopID: "d", Scope: ScopeDeviceGroup, RegionID: testRegion, DeviceGroup: "finance", Enabled: true},
	}})
	if guard.Stopped("") || guard.Stopped("office") || !guard.Stopped("finance") {
		t.Fatalf("device group stop mismatch: %+v", guard.Status())
	}
}

func TestHTTPClientFetchAndSyncKeepsLastStateOnFailure(t *testing.T) {
	var mu sync.Mutex
	fail := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/control/emergency-stop" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("X-Tenant-Id") != "tenant-1" || r.Header.Get("X-Region-Id") != testRegion ||
			r.Header.Get("X-Roles") != "ADMIN" {
			http.Error(w, "missing context", http.StatusForbidden)
			return
		}
		mu.Lock()
		shouldFail := fail
		mu.Unlock()
		if shouldFail {
			http.Error(w, "control plane unavailable", http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items": []map[string]any{
				{"stopId": "s1", "scope": "DEVICE_GROUP", "regionId": testRegion,
					"deviceGroup": "finance", "enabled": true, "version": 1},
			},
		})
	}))
	defer server.Close()

	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	client := NewHTTPClient(server.URL, "tenant-1", testRegion, time.Second)
	client.Now = func() time.Time { return now }
	guard := NewGuard(testRegion)
	var changes []Status
	syncer, err := NewSyncer(SyncOptions{
		Client:   client,
		Guard:    guard,
		Interval: 10 * time.Millisecond,
		OnChange: func(status Status) { changes = append(changes, status) },
	})
	if err != nil {
		t.Fatalf("new syncer: %v", err)
	}
	changed, err := syncer.SyncOnce(context.Background())
	if err != nil || !changed {
		t.Fatalf("first sync changed=%t err=%v", changed, err)
	}
	if !guard.Stopped("finance") || guard.Stopped("office") {
		t.Fatalf("guard status = %+v", guard.Status())
	}
	if status := guard.Status(); status.LastSyncAt == nil || !status.LastSyncAt.Equal(now) {
		t.Fatalf("last sync = %+v", status.LastSyncAt)
	}

	mu.Lock()
	fail = true
	mu.Unlock()
	changed, err = syncer.SyncOnce(context.Background())
	if err == nil || changed {
		t.Fatalf("failed sync changed=%t err=%v", changed, err)
	}
	status := guard.Status()
	if !status.Stopped || !guard.Stopped("finance") {
		t.Fatalf("last known stop must be retained on sync failure: %+v", status)
	}
	if status.LastError == "" {
		t.Fatal("expected sanitized last error in status")
	}
}

func TestSyncerRunNotifiesChangesAndStatusHandler(t *testing.T) {
	var mu sync.Mutex
	items := []map[string]any{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		payload := append([]map[string]any(nil), items...)
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"items": payload})
	}))
	defer server.Close()

	guard := NewGuard(testRegion)
	client := NewHTTPClient(server.URL, "tenant-1", testRegion, time.Second)
	notified := make(chan Status, 4)
	syncer, err := NewSyncer(SyncOptions{
		Client:   client,
		Guard:    guard,
		Interval: 5 * time.Millisecond,
		OnChange: func(status Status) { notified <- status },
	})
	if err != nil {
		t.Fatalf("new syncer: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = syncer.Run(ctx) }()

	mu.Lock()
	items = []map[string]any{
		{"stopId": "s1", "scope": "GLOBAL", "enabled": true, "version": 1},
	}
	mu.Unlock()
	select {
	case status := <-notified:
		if !status.Global || !status.Stopped {
			t.Fatalf("notification status = %+v", status)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("did not receive emergency stop change notification")
	}

	recorder := httptest.NewRecorder()
	NewStatusHandler(guard).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/status", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status code = %d", recorder.Code)
	}
	var body Status
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if !body.Global || !body.Stopped {
		t.Fatalf("handler status = %+v", body)
	}

	bad := httptest.NewRecorder()
	NewStatusHandler(guard).ServeHTTP(bad, httptest.NewRequest(http.MethodPost, "/status", nil))
	if bad.Code != http.StatusMethodNotAllowed {
		t.Fatalf("method status = %d", bad.Code)
	}
}

func TestGuardReadOnlySheddingAndMiddleware_STD_SEC_01(t *testing.T) {
	guard := NewGuard(testRegion)
	changed := guard.Update(Snapshot{ReadOnly: true, Shedding: true, FetchedAt: time.Now()})
	if !changed || !guard.ReadOnly() || !guard.Shedding() {
		t.Fatalf("guard flags readOnly=%t shedding=%t changed=%t", guard.ReadOnly(), guard.Shedding(), changed)
	}
	status := guard.Status()
	if !status.ReadOnly || !status.Shedding {
		t.Fatalf("status flags = %+v", status)
	}
	if guard.Update(Snapshot{ReadOnly: true, Shedding: true}) {
		t.Fatal("unchanged snapshot must not report change")
	}

	nextCalled := false
	handler := ReadOnlyMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	}), guard)
	blocked := httptest.NewRecorder()
	handler.ServeHTTP(blocked, httptest.NewRequest(http.MethodPost, "/api/v1/lists", nil))
	if blocked.Code != http.StatusServiceUnavailable || nextCalled {
		t.Fatalf("read-only write status=%d next=%t", blocked.Code, nextCalled)
	}
	if blocked.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("cache-control = %q", blocked.Header().Get("Cache-Control"))
	}
	var body map[string]any
	if err := json.Unmarshal(blocked.Body.Bytes(), &body); err != nil || body["code"] != "READ_ONLY_MODE" {
		t.Fatalf("read-only body = %s err=%v", blocked.Body.String(), err)
	}
	allowed := httptest.NewRecorder()
	handler.ServeHTTP(allowed, httptest.NewRequest(http.MethodGet, "/api/v1/lists", nil))
	if allowed.Code != http.StatusOK || !nextCalled {
		t.Fatalf("read-only GET status=%d next=%t", allowed.Code, nextCalled)
	}
}

func TestHTTPClientFetchReadOnlySheddingFlags_STD_SEC_01(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items":      []map[string]any{},
			"readOnly":   true,
			"regionShed": true,
		})
	}))
	defer server.Close()
	guard := NewGuard(testRegion)
	syncer, err := NewSyncer(SyncOptions{
		Client: NewHTTPClient(server.URL, "tenant-1", testRegion, time.Second),
		Guard:  guard,
	})
	if err != nil {
		t.Fatalf("new syncer: %v", err)
	}
	if _, err := syncer.SyncOnce(context.Background()); err != nil {
		t.Fatalf("sync: %v", err)
	}
	if !guard.ReadOnly() || !guard.Shedding() {
		t.Fatalf("fetched flags readOnly=%t shedding=%t", guard.ReadOnly(), guard.Shedding())
	}
}

func TestGuardStatusBeforeSync(t *testing.T) {
	status := NewGuard(testRegion).Status()
	if status.Stopped || status.Global || status.Region || len(status.DeviceGroups) != 0 {
		t.Fatalf("default status = %+v", status)
	}
	if status.LastSyncAt != nil {
		t.Fatalf("last sync = %+v", status.LastSyncAt)
	}
	guard := NewGuard(testRegion)
	guard.MarkSyncError(errors.New("boom"))
	if guard.Status().LastError != "boom" {
		t.Fatalf("last error = %q", guard.Status().LastError)
	}
}
