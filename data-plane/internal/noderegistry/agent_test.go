package noderegistry

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type fakeNodeServer struct {
	mu            sync.Mutex
	regCalls      int
	beatCalls     int
	nodeToken     string
	status        string
	target        string
	rejectToken   string
	heartbeatAuth []string
}

func (f *fakeNodeServer) handler(registrationToken string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/nodes/register", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.regCalls++
		if r.Header.Get("X-Node-Token") != registrationToken {
			http.Error(w, `{"code":"AUTH_401","message":"bad registration token"}`, http.StatusUnauthorized)
			return
		}
		if r.Header.Get("X-Tenant-Id") == "" || r.Header.Get("X-Region-Id") == "" {
			http.Error(w, `{"code":"AUTH_401","message":"context required"}`, http.StatusBadRequest)
			return
		}
		f.nodeToken = "node-secret-token-" + time.Now().Format("150405.000000")
		var target *string
		if f.target != "" {
			value := f.target
			target = &value
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"node": map[string]any{
				"nodeId": "node-1", "status": StatusPending, "health": "UNKNOWN",
				"agentVersion": "1.0.0", "targetVersion": target,
			},
			"nodeToken": f.nodeToken,
		})
	})
	mux.HandleFunc("POST /api/v1/nodes:heartbeat", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.beatCalls++
		token := r.Header.Get("X-Node-Token")
		f.heartbeatAuth = append(f.heartbeatAuth, token)
		if token != f.nodeToken || token == f.rejectToken {
			http.Error(w, `{"code":"AUTH_401","message":"bad node token"}`, http.StatusUnauthorized)
			return
		}
		var target *string
		if f.target != "" {
			value := f.target
			target = &value
		}
		now := time.Now().UTC()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"node": map[string]any{
				"nodeId": "node-1", "status": f.status, "health": "ONLINE",
				"agentVersion": "1.0.0", "targetVersion": target,
				"lastHeartbeatAt": now,
			},
			"desiredStatus": f.status,
			"targetVersion": target,
		})
	})
	return mux
}

func TestAgentRegistersPersistsTokenAndHeartbeats(t *testing.T) {
	fake := &fakeNodeServer{status: StatusOnline}
	server := httptest.NewServer(fake.handler("reg-token-1"))
	defer server.Close()
	tokenPath := filepath.Join(t.TempDir(), "node", "node-token")
	var changes []Status
	agent, err := NewAgent(Config{
		NodeID: "node-1", Name: "data-plane", Role: "DATA_PLANE",
		TenantID: "tenant-1", RegionID: "region-1", AgentVersion: "1.0.0",
		ControlPlaneURL: server.URL, RegistrationToken: "reg-token-1",
		TokenPath: tokenPath, HeartbeatInterval: time.Second,
		Capacity: map[string]any{"cpu_cores": 8},
		OnChange: func(status Status) { changes = append(changes, status) },
	})
	if err != nil {
		t.Fatalf("new agent: %v", err)
	}
	status, err := agent.SyncOnce(context.Background())
	if err != nil {
		t.Fatalf("sync once: %v", err)
	}
	if !status.Registered || status.Status != StatusOnline || status.Health != "ONLINE" {
		t.Fatalf("status = %+v", status)
	}
	if status.LastHeartbeatAt == nil || status.LastError != "" {
		t.Fatalf("heartbeat status = %+v", status)
	}
	if fake.regCalls != 1 || fake.beatCalls != 1 {
		t.Fatalf("calls reg=%d beat=%d", fake.regCalls, fake.beatCalls)
	}
	info, err := os.Stat(tokenPath)
	if err != nil {
		t.Fatalf("stat token: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("token mode = %o", info.Mode().Perm())
	}
	raw, _ := os.ReadFile(tokenPath)
	if string(raw) == "" {
		t.Fatal("persisted token empty")
	}

	// 模拟重启：读取持久化节点密钥，不再次使用注册令牌。
	restarted, err := NewAgent(Config{
		NodeID: "node-1", Name: "data-plane", Role: "DATA_PLANE",
		TenantID: "tenant-1", RegionID: "region-1", AgentVersion: "1.0.0",
		ControlPlaneURL: server.URL, RegistrationToken: "reg-token-1",
		TokenPath: tokenPath, HeartbeatInterval: time.Second,
	})
	if err != nil {
		t.Fatalf("restart agent: %v", err)
	}
	if _, err := restarted.SyncOnce(context.Background()); err != nil {
		t.Fatalf("restarted sync: %v", err)
	}
	if fake.regCalls != 1 || fake.beatCalls != 2 {
		t.Fatalf("restart calls reg=%d beat=%d", fake.regCalls, fake.beatCalls)
	}
	if len(changes) == 0 {
		t.Fatal("expected status change callback")
	}

	// 控制面进入 DRAINING/UPGRADING 时同步状态与目标版本。
	fake.mu.Lock()
	fake.status = StatusDraining
	fake.mu.Unlock()
	status, err = restarted.SyncOnce(context.Background())
	if err != nil || status.Status != StatusDraining {
		t.Fatalf("draining status = %+v err=%v", status, err)
	}
	fake.mu.Lock()
	fake.status = StatusUpgrading
	fake.target = "2.0.0"
	fake.mu.Unlock()
	status, err = restarted.SyncOnce(context.Background())
	if err != nil || status.Status != StatusUpgrading || status.TargetVersion != "2.0.0" {
		t.Fatalf("upgrading status = %+v err=%v", status, err)
	}
}

func TestAgentReregistersOnRejectedTokenAndHandlesMissingToken(t *testing.T) {
	fake := &fakeNodeServer{status: StatusOnline}
	server := httptest.NewServer(fake.handler("reg-token-2"))
	defer server.Close()
	tokenPath := filepath.Join(t.TempDir(), "node-token")
	if err := os.WriteFile(tokenPath, []byte("stale-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	agent, err := NewAgent(Config{
		NodeID: "node-1", Role: "DATA_PLANE",
		TenantID: "tenant-1", RegionID: "region-1", AgentVersion: "1.0.0",
		ControlPlaneURL: server.URL, RegistrationToken: "reg-token-2",
		TokenPath: tokenPath,
	})
	if err != nil {
		t.Fatalf("new agent: %v", err)
	}
	status, err := agent.SyncOnce(context.Background())
	if err != nil || status.Status != StatusOnline {
		t.Fatalf("reregister sync: status=%+v err=%v", status, err)
	}
	if fake.regCalls != 1 || fake.beatCalls != 2 {
		t.Fatalf("calls reg=%d beat=%d", fake.regCalls, fake.beatCalls)
	}

	noTokenAgent, err := NewAgent(Config{
		NodeID: "node-2", Role: "DATA_PLANE",
		TenantID: "tenant-1", RegionID: "region-1", AgentVersion: "1.0.0",
		ControlPlaneURL: server.URL, TokenPath: filepath.Join(t.TempDir(), "missing"),
	})
	if err != nil {
		t.Fatalf("new agent without token: %v", err)
	}
	if _, err := noTokenAgent.SyncOnce(context.Background()); err == nil {
		t.Fatal("expected error when no token configured")
	}
	if noTokenAgent.Status().LastError == "" {
		t.Fatal("expected last error in status")
	}
}

func TestAgentFetchesNodeHealthSnapshot(t *testing.T) {
	var mu sync.Mutex
	var gotToken, gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotPath = r.URL.Path
		gotToken = r.Header.Get("X-Node-Token")
		mu.Unlock()
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/nodes:health" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("X-Node-Token") != "node-token-health" {
			http.Error(w, `{"code":"AUTH_401"}`, http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items": []map[string]any{
				{"nodeId": "dp-1", "role": "DATA_PLANE", "status": "ONLINE", "health": "OFFLINE"},
				{"nodeId": "cp-1", "role": "CONTROL_PLANE", "status": "ONLINE", "health": "ONLINE"},
			},
			"page": 1, "pageSize": 200, "total": 2,
		})
	}))
	defer server.Close()
	tokenPath := filepath.Join(t.TempDir(), "node-token")
	if err := os.WriteFile(tokenPath, []byte("node-token-health\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	agent, err := NewAgent(Config{
		NodeID: "dp-1", Role: "DATA_PLANE", TenantID: "tenant-1", RegionID: "region-1",
		AgentVersion: "1.0.0", ControlPlaneURL: server.URL, TokenPath: tokenPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	healths, err := agent.FetchNodeHealth(context.Background())
	if err != nil || len(healths) != 2 {
		t.Fatalf("node healths=%+v err=%v", healths, err)
	}
	mu.Lock()
	path, token := gotPath, gotToken
	mu.Unlock()
	if path != "/api/v1/nodes:health" || token != "node-token-health" {
		t.Fatalf("request path=%q token=%q", path, token)
	}
	if healths[0].NodeID != "dp-1" || healths[0].Role != "DATA_PLANE" || healths[0].Health != "OFFLINE" {
		t.Fatalf("first health=%+v", healths[0])
	}
	noToken, err := NewAgent(Config{
		NodeID: "dp-2", Role: "DATA_PLANE", TenantID: "tenant-1", RegionID: "region-1",
		AgentVersion: "1.0.0", ControlPlaneURL: server.URL,
		TokenPath: filepath.Join(t.TempDir(), "missing"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if healths, err := noToken.FetchNodeHealth(context.Background()); err != nil || len(healths) != 0 {
		t.Fatalf("no-token healths=%+v err=%v", healths, err)
	}
}

func TestStatusHandler(t *testing.T) {
	fake := &fakeNodeServer{status: StatusOnline}
	server := httptest.NewServer(fake.handler("reg-token-3"))
	defer server.Close()
	agent, err := NewAgent(Config{
		NodeID: "node-1", Role: "DATA_PLANE",
		TenantID: "tenant-1", RegionID: "region-1", AgentVersion: "1.0.0",
		ControlPlaneURL: server.URL, RegistrationToken: "reg-token-3",
		TokenPath: filepath.Join(t.TempDir(), "node-token"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := agent.SyncOnce(context.Background()); err != nil {
		t.Fatalf("sync: %v", err)
	}
	recorder := httptest.NewRecorder()
	NewStatusHandler(agent).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/node/status", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status code = %d", recorder.Code)
	}
	var body Status
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.NodeID != "node-1" || body.Status != StatusOnline || !body.Registered {
		t.Fatalf("status body = %+v", body)
	}
	bad := httptest.NewRecorder()
	NewStatusHandler(agent).ServeHTTP(bad, httptest.NewRequest(http.MethodPost, "/api/v1/node/status", nil))
	if bad.Code != http.StatusMethodNotAllowed {
		t.Fatalf("method status = %d", bad.Code)
	}
}
