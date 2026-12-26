package admission

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/enforcement"
)

// TestAdmissionLiveModeUsesExternalCoAAndDHCPGateway 验证 ADMISSION_MODE=live 对接
// 外部 RADIUS CoA 目标（RFC 5176）与外部 DHCP 强制网关（HMAC 签名），
// 覆盖认证、隔离、阻断、恢复与回读（系统设计 §6.5、FR-ENF-06）。
func TestAdmissionLiveModeUsesExternalCoAAndDHCPGateway(t *testing.T) {
	secret := []byte("unit-test-radius-secret-0123456789")
	gatewaySecret := []byte("unit-test-gateway-secret-0123456789")

	var mu sync.Mutex
	coaRequests := []CoARequest{}
	nas, err := NewCoAServer("", secret, func(_ context.Context, request CoARequest) error {
		mu.Lock()
		coaRequests = append(coaRequests, request)
		mu.Unlock()
		return nil
	})
	if err != nil {
		t.Fatalf("new external nas: %v", err)
	}
	nasCtx, nasCancel := context.WithCancel(context.Background())
	nasDone := make(chan error, 1)
	go func() { nasDone <- nas.Run(nasCtx) }()
	t.Cleanup(func() {
		nasCancel()
		_ = nas.Close()
		<-nasDone
	})

	var gatewayMu sync.Mutex
	blockedState := map[string]bool{}
	enforceCalls := []string{}
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		timestamp := r.Header.Get("X-TCGP-Timestamp")
		signature := r.Header.Get("X-TCGP-Signature")
		if timestamp == "" || !strings.HasPrefix(signature, "sha256=") {
			http.Error(w, "missing signature", http.StatusUnauthorized)
			return
		}
		mac := hmac.New(sha256.New, gatewaySecret)
		_, _ = mac.Write([]byte(timestamp))
		_, _ = mac.Write([]byte("."))
		_, _ = mac.Write(body)
		if "sha256="+hex.EncodeToString(mac.Sum(nil)) != signature {
			http.Error(w, "bad signature", http.StatusUnauthorized)
			return
		}
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		device, _ := payload["deviceIdHash"].(string)
		switch r.URL.Path {
		case gatewayEnforcePath:
			blocked, _ := payload["blocked"].(bool)
			gatewayMu.Lock()
			blockedState[device] = blocked
			enforceCalls = append(enforceCalls, device)
			gatewayMu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"enforced":true}`))
		case gatewayReadbackPath:
			gatewayMu.Lock()
			blocked := blockedState[device]
			gatewayMu.Unlock()
			state := "ACTIVE"
			if blocked {
				state = "BLOCKED"
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"state": state, "blocked": blocked})
		default:
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	t.Cleanup(gateway.Close)

	nac := newFakeLiveNAC(t)
	service, _, alerts := newTestService(t, func(options *Options) {
		options.Mode = "live"
		options.RadiusSecret = secret
		options.CoATarget = nas.Addr()
		options.DHCPGatewayURL = gateway.URL
		options.GatewaySecret = gatewaySecret
		options.NACURL = nac.URL
		options.NACToken = "live-nac-token"
	})
	ctx := context.Background()
	device := deviceHash("b")

	if _, err := service.IngestEvent(ctx, testScope, admissionEvent("live-evt-1", MethodMAB, device)); err != nil {
		t.Fatalf("ingest live event: %v", err)
	}
	view, err := service.GetSession(ctx, testScope, device)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if view.State != StateAuthorized || view.VLAN != "100" || view.DHCPLease.Blocked {
		t.Fatalf("unexpected authorized view: %+v", view)
	}

	quarantine := admissionAction(device, enforcement.ActionQuarantine, "999")
	quarantine.CommandID = enforcement.CommandID(
		quarantine.DeviceIDHash, quarantine.ActionType, quarantine.Target, quarantine.RuleVersion)
	if result, err := service.Apply(ctx, quarantine); err != nil || result.Status != enforcement.StatusSuccess {
		nas.mu.Lock()
		received, rejected := nas.received, nas.rejected
		nas.mu.Unlock()
		t.Fatalf("apply quarantine: result=%+v err=%v nasAddr=%s received=%d rejected=%d",
			result, err, nas.Addr(), received, rejected)
	}
	mu.Lock()
	if len(coaRequests) != 1 || coaRequests[0].Code != CodeCoARequest || coaRequests[0].VLAN != "999" {
		t.Fatalf("expected external CoA VLAN 999, got %+v", coaRequests)
	}
	mu.Unlock()

	block := admissionAction(device, enforcement.ActionBlock, "192.0.2.60/32")
	block.CommandID = enforcement.CommandID(
		block.DeviceIDHash, block.ActionType, block.Target, block.RuleVersion)
	if result, err := service.Apply(ctx, block); err != nil || result.Status != enforcement.StatusSuccess {
		t.Fatalf("apply block: result=%+v err=%v", result, err)
	}
	mu.Lock()
	if len(coaRequests) != 2 || coaRequests[1].Code != CodeDisconnectRequest {
		t.Fatalf("expected external CoA disconnect, got %+v", coaRequests)
	}
	mu.Unlock()
	gatewayMu.Lock()
	if !blockedState[device] {
		t.Fatalf("expected gateway DHCP blocked after block")
	}
	gatewayMu.Unlock()

	restored, err := service.Restore(ctx, testScope, device)
	if err != nil || !restored.Restored {
		t.Fatalf("restore: result=%+v err=%v", restored, err)
	}
	if restored.Session.State != StateAuthorized || restored.Session.VLAN != "100" ||
		restored.Session.DHCPLease.Blocked {
		t.Fatalf("unexpected restored session: %+v", restored.Session)
	}
	mu.Lock()
	if len(coaRequests) != 3 || coaRequests[2].Code != CodeCoARequest || coaRequests[2].VLAN != "100" {
		t.Fatalf("expected restore CoA VLAN 100, got %+v", coaRequests)
	}
	mu.Unlock()
	gatewayMu.Lock()
	if blockedState[device] {
		t.Fatalf("expected gateway DHCP unblocked after restore")
	}
	if len(enforceCalls) < 3 {
		t.Fatalf("expected gateway enforce calls, got %v", enforceCalls)
	}
	gatewayMu.Unlock()
	if len(alerts.list()) != 0 {
		t.Fatalf("unexpected alerts: %+v", alerts.list())
	}
	status := service.Status()
	if status.Mode != "live" || status.RadiusCoA.Acks < 3 || status.DHCP.ForceRenews < 3 {
		t.Fatalf("unexpected live status: %+v", status)
	}
}

func TestAdmissionLiveModeValidatesExternalTargets(t *testing.T) {
	base := Options{
		Scope: testScope, Mode: "live",
		AuthorizedVLAN: "100", QuarantineVLAN: "999", NASID: "nas-live",
		RadiusSecret: []byte("unit-test-radius-secret-0123456789"),
		NACURL:       "http://127.0.0.1:1",
		Timeout:      100 * time.Millisecond, Attempts: 1,
	}
	cases := []struct {
		name   string
		mutate func(*Options)
	}{
		{"missing coa target", func(o *Options) {
			o.DHCPGatewayURL = "http://127.0.0.1:1"
			o.GatewaySecret = []byte("secret")
		}},
		{"invalid coa target", func(o *Options) {
			o.CoATarget = "not-host-port"
			o.DHCPGatewayURL = "http://127.0.0.1:1"
			o.GatewaySecret = []byte("secret")
		}},
		{"missing gateway url", func(o *Options) { o.CoATarget = "127.0.0.1:3799" }},
		{"missing gateway secret", func(o *Options) {
			o.CoATarget = "127.0.0.1:3799"
			o.DHCPGatewayURL = "http://127.0.0.1:1"
		}},
		{"plaintext non-loopback gateway", func(o *Options) {
			o.CoATarget = "127.0.0.1:3799"
			o.DHCPGatewayURL = "http://gateway.internal:8080"
			o.GatewaySecret = []byte("secret")
		}},
		{"missing nac url", func(o *Options) {
			o.CoATarget = "127.0.0.1:3799"
			o.DHCPGatewayURL = "http://127.0.0.1:1"
			o.GatewaySecret = []byte("secret")
			o.NACURL = ""
		}},
		{"plaintext non-loopback nac", func(o *Options) {
			o.CoATarget = "127.0.0.1:3799"
			o.DHCPGatewayURL = "http://127.0.0.1:1"
			o.GatewaySecret = []byte("secret")
			o.NACURL = "http://nac.internal:8443"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			options := base
			tc.mutate(&options)
			if _, err := NewService(options); err == nil {
				t.Fatal("expected live mode configuration error")
			}
		})
	}
}

// G-08 / FR-ENF-06：live 模式外部 NAC 不可达时必须 fail-closed，不得回退模拟器假成功。
func TestAdmissionLiveModeFailsClosedWhenExternalNACUnavailable(t *testing.T) {
	unavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nac unavailable", http.StatusServiceUnavailable)
	}))
	t.Cleanup(unavailable.Close)
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"enforced":true,"state":"ACTIVE","blocked":false}`))
	}))
	t.Cleanup(gateway.Close)
	service, _, alerts := newTestService(t, func(options *Options) {
		options.Mode = "live"
		options.RadiusSecret = []byte("unit-test-radius-secret-0123456789")
		options.CoATarget = "127.0.0.1:3799"
		options.DHCPGatewayURL = gateway.URL
		options.GatewaySecret = []byte("unit-test-gateway-secret-0123456789")
		options.NACURL = unavailable.URL
		options.Timeout = 100 * time.Millisecond
		options.Attempts = 1
	})
	device := deviceHash("c")
	result, err := service.IngestEvent(context.Background(), testScope, admissionEvent("live-down-1", MethodMAB, device))
	if err != nil {
		t.Fatalf("ingest event should return fail-closed result, got error: %v", err)
	}
	if result.Accepted || result.Reason == "" {
		t.Fatalf("expected fail-closed denied result, got %+v", result)
	}
	if _, err := service.GetSession(context.Background(), testScope, device); err == nil {
		t.Fatal("live mode must not fabricate local simulator session when NAC is unavailable")
	}
	if len(alerts.list()) == 0 || alerts.list()[0].Code != "ADMISSION_AUTH_FAILED" {
		t.Fatalf("expected ADMISSION_AUTH_FAILED alert, got %+v", alerts.list())
	}
	if service.Status().ActiveSessions != 0 {
		t.Fatalf("active sessions should be 0 when external NAC unavailable, got %d",
			service.Status().ActiveSessions)
	}
}

type fakeLiveNACServer struct {
	URL   string
	mu    sync.Mutex
	seen  []string
	state map[string]Session
}

func newFakeLiveNAC(t *testing.T) *fakeLiveNACServer {
	t.Helper()
	fake := &fakeLiveNACServer{state: map[string]Session{}}
	server := httptest.NewServer(http.HandlerFunc(fake.handle))
	t.Cleanup(server.Close)
	fake.URL = server.URL
	return fake
}

func (f *fakeLiveNACServer) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen = append(f.seen, r.Method+" "+r.URL.Path)
	if r.URL.Path == "/api/v1/nac/sessions:count" {
		_ = json.NewEncoder(w).Encode(map[string]any{"count": len(f.state)})
		return
	}
	if r.URL.Path == "/api/v1/nac/sessions" {
		sessionID := r.URL.Query().Get("sessionId")
		for _, session := range f.state {
			if session.SessionID == sessionID {
				_ = json.NewEncoder(w).Encode(map[string]any{"found": true, "session": session})
				return
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"found": false})
		return
	}
	if r.URL.Path == "/api/v1/nac/sessions:authenticate" {
		var request struct {
			TenantID     string `json:"tenantId"`
			RegionID     string `json:"regionId"`
			Method       string `json:"method"`
			DeviceIDHash string `json:"deviceIdHash"`
			NASID        string `json:"nasId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		session := Session{
			SessionID: "live-" + request.DeviceIDHash[:12], TenantID: request.TenantID,
			RegionID: request.RegionID, DeviceIDHash: request.DeviceIDHash,
			Method: AccessMethod(request.Method), NASID: request.NASID,
			State: StateAuthorized, VLAN: "100", Revision: 1, UpdatedAt: time.Now().UTC(),
		}
		f.state[request.DeviceIDHash] = session
		_ = json.NewEncoder(w).Encode(session)
		return
	}
	prefix := "/api/v1/nac/sessions/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		http.NotFound(w, r)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, prefix)
	deviceHash, action, _ := strings.Cut(rest, ":")
	session, exists := f.state[deviceHash]
	if !exists {
		http.NotFound(w, r)
		return
	}
	switch action {
	case "move-vlan":
		if r.Method == http.MethodPost {
			var request struct {
				VLAN string `json:"vlan"`
			}
			_ = json.NewDecoder(r.Body).Decode(&request)
			session.VLAN = request.VLAN
			if request.VLAN == "100" {
				session.State = StateAuthorized
			} else {
				session.State = StateQuarantined
			}
			session.Revision++
			session.UpdatedAt = time.Now().UTC()
			f.state[deviceHash] = session
			_ = json.NewEncoder(w).Encode(session)
			return
		}
	case "disconnect":
		session.State = StateDisconnected
		session.Revision++
		session.UpdatedAt = time.Now().UTC()
		f.state[deviceHash] = session
		_ = json.NewEncoder(w).Encode(session)
		return
	case "restore":
		var request struct {
			Session Session `json:"session"`
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		f.state[deviceHash] = request.Session
		w.WriteHeader(http.StatusNoContent)
		return
	case "":
		_ = json.NewEncoder(w).Encode(map[string]any{"found": true, "session": session})
		return
	}
	http.Error(w, "unsupported nac operation", http.StatusBadRequest)
}
