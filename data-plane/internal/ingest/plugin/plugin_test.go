package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

type capturePluginHandler struct {
	mu     sync.Mutex
	events []ingest.RawEvent
}

func (h *capturePluginHandler) Handle(_ context.Context, raw ingest.RawEvent) (ingest.Outcome, error) {
	h.mu.Lock()
	h.events = append(h.events, raw)
	h.mu.Unlock()
	return ingest.OutcomeEmitted, nil
}

func (h *capturePluginHandler) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.events)
}

type fakePlugin struct {
	mu          sync.Mutex
	status      Status
	cfg         map[string]any
	updates     []map[string]any
	started     chan struct{}
	startedOnce sync.Once
	stopCalls   int
}

func newFakePlugin() *fakePlugin {
	return &fakePlugin{status: StatusRegistered, started: make(chan struct{})}
}

func (p *fakePlugin) Initialize(cfg map[string]any) error {
	if cfg["failInit"] == true {
		return errors.New("init failed")
	}
	p.mu.Lock()
	p.cfg = cfg
	p.mu.Unlock()
	return nil
}

func (p *fakePlugin) Start(ctx context.Context, _ ingest.Handler) error {
	p.mu.Lock()
	p.status = StatusRunning
	p.mu.Unlock()
	p.startedOnce.Do(func() { close(p.started) })
	<-ctx.Done()
	p.mu.Lock()
	p.status = StatusStopped
	p.mu.Unlock()
	return nil
}

func (p *fakePlugin) Stop(context.Context) error {
	p.mu.Lock()
	p.stopCalls++
	p.mu.Unlock()
	return nil
}

func (p *fakePlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *fakePlugin) UpdateConfig(cfg map[string]any) error {
	if cfg["reject"] == true {
		return errors.New("config rejected")
	}
	p.mu.Lock()
	p.cfg = cfg
	p.updates = append(p.updates, cfg)
	p.mu.Unlock()
	return nil
}

func waitFor(t *testing.T, condition func() bool, message string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", message)
}

func TestManagerRegisterLoadStartStopAndHotUpdate(t *testing.T) {
	handler := &capturePluginHandler{}
	manager, err := NewManager(handler, Options{MaxRestarts: 0, RestartBackoff: time.Millisecond})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	if err := manager.Register("bad name", func() Plugin { return newFakePlugin() }); err == nil {
		t.Fatal("invalid plugin name must fail")
	}
	if err := manager.Register("", func() Plugin { return newFakePlugin() }); err == nil {
		t.Fatal("empty plugin name must fail")
	}
	if err := manager.Register("demo", func() Plugin { return newFakePlugin() }); err != nil {
		t.Fatalf("register demo: %v", err)
	}
	if err := manager.Register("demo", func() Plugin { return newFakePlugin() }); err == nil {
		t.Fatal("duplicate registration must fail")
	}
	if err := manager.Load("missing", nil, false); err == nil {
		t.Fatal("loading unregistered plugin must fail")
	}
	if err := manager.Load("demo", map[string]any{"failInit": true}, false); err == nil {
		t.Fatal("initialize failure must fail load")
	}
	if err := manager.Load("demo", map[string]any{"sourceId": "v1"}, false); err != nil {
		t.Fatalf("load demo: %v", err)
	}
	if err := manager.Load("demo", nil, false); err == nil {
		t.Fatal("duplicate load must fail")
	}
	info, ok := manager.Status("demo")
	if !ok || info.Status != StatusRegistered || len(info.ConfigKeys) != 1 || info.ConfigKeys[0] != "sourceId" {
		t.Fatalf("initial info=%+v ok=%t", info, ok)
	}
	if err := manager.StartPlugin("demo"); err != nil {
		t.Fatalf("start demo: %v", err)
	}
	waitFor(t, func() bool {
		status, _ := manager.Status("demo")
		return status.Status == StatusRunning && status.StartedAt != nil
	}, "plugin running")
	if err := manager.UpdateConfig("demo", map[string]any{"sourceId": "v2"}); err != nil {
		t.Fatalf("update config: %v", err)
	}
	info, _ = manager.Status("demo")
	if len(info.ConfigKeys) != 1 || info.ConfigKeys[0] != "sourceId" {
		t.Fatalf("updated info=%+v", info)
	}
	if err := manager.UpdateConfig("demo", map[string]any{"reject": true}); err == nil {
		t.Fatal("rejected config update must fail")
	}
	if err := manager.UpdateConfig("missing", map[string]any{}); err == nil {
		t.Fatal("missing plugin update must fail")
	}
	stopCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := manager.StopPlugin(stopCtx, "demo"); err != nil {
		t.Fatalf("stop demo: %v", err)
	}
	info, _ = manager.Status("demo")
	if info.Status != StatusStopped || info.StoppedAt == nil {
		t.Fatalf("stopped info=%+v", info)
	}
	closeCtx, closeCancel := context.WithTimeout(context.Background(), time.Second)
	defer closeCancel()
	if err := manager.Close(closeCtx); err != nil {
		t.Fatalf("close manager: %v", err)
	}
	if err := manager.StartPlugin("demo"); err == nil {
		t.Fatal("start after close must fail")
	}
}

type panicOncePlugin struct {
	mu       sync.Mutex
	attempts int
	started  chan struct{}
}

func (p *panicOncePlugin) Initialize(map[string]any) error { return nil }
func (p *panicOncePlugin) Start(ctx context.Context, _ ingest.Handler) error {
	p.mu.Lock()
	p.attempts++
	attempt := p.attempts
	p.mu.Unlock()
	if attempt == 1 {
		panic("simulated plugin crash")
	}
	select {
	case <-p.started:
	default:
		close(p.started)
	}
	<-ctx.Done()
	return nil
}
func (p *panicOncePlugin) Stop(context.Context) error        { return nil }
func (p *panicOncePlugin) Status() Status                    { return StatusRunning }
func (p *panicOncePlugin) UpdateConfig(map[string]any) error { return nil }

func TestManagerIsolatesPluginPanicAndRestarts(t *testing.T) {
	pluginInstance := &panicOncePlugin{started: make(chan struct{})}
	manager, err := NewManager(&capturePluginHandler{}, Options{
		MaxRestarts: 1, RestartBackoff: time.Millisecond,
	})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	if err := manager.Register("flaky", func() Plugin { return pluginInstance }); err != nil {
		t.Fatalf("register flaky: %v", err)
	}
	if err := manager.Load("flaky", nil, true); err != nil {
		t.Fatalf("load flaky: %v", err)
	}
	runCtx, cancelRun := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- manager.Run(runCtx) }()
	waitFor(t, func() bool {
		info, _ := manager.Status("flaky")
		return info.Status == StatusRunning && info.Restarts == 1
	}, "plugin restarted after panic")
	cancelRun()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("manager run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("manager run did not stop")
	}
	if pluginInstance.attempts != 2 {
		t.Fatalf("plugin attempts=%d, want 2", pluginInstance.attempts)
	}
}

func TestHandlerManagesPluginLifecycle(t *testing.T) {
	manager, err := NewManager(&capturePluginHandler{}, Options{MaxRestarts: 0})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	fake := newFakePlugin()
	if err := manager.Register("demo", func() Plugin { return fake }); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := manager.Load("demo", map[string]any{"sourceId": "v1"}, false); err != nil {
		t.Fatalf("load: %v", err)
	}
	handler := NewHandler(manager, "tenant-1", "region-1")
	do := func(method, path, tenant, region, roles, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		if tenant != "" {
			request.Header.Set(headerTenant, tenant)
		}
		if region != "" {
			request.Header.Set(headerRegion, region)
		}
		if roles != "" {
			request.Header.Set(headerRoles, roles)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}

	if recorder := do(http.MethodGet, "/api/v1/ingest/plugins", "other", "region-1", "VIEWER", ""); recorder.Code != http.StatusForbidden {
		t.Fatalf("scope mismatch status=%d", recorder.Code)
	}
	list := do(http.MethodGet, "/api/v1/ingest/plugins", "tenant-1", "region-1", "VIEWER", "")
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"name":"demo"`) {
		t.Fatalf("list status=%d body=%s", list.Code, list.Body.String())
	}
	status := do(http.MethodGet, "/api/v1/ingest/plugins/demo", "tenant-1", "region-1", "VIEWER", "")
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), "REGISTERED") {
		t.Fatalf("status=%d body=%s", status.Code, status.Body.String())
	}
	if recorder := do(http.MethodPost, "/api/v1/ingest/plugins/demo:start", "tenant-1", "region-1", "VIEWER", ""); recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer start status=%d", recorder.Code)
	}
	start := do(http.MethodPost, "/api/v1/ingest/plugins/demo:start", "tenant-1", "region-1", "OPERATOR", "")
	if start.Code != http.StatusOK || !strings.Contains(start.Body.String(), "RUNNING") {
		t.Fatalf("start status=%d body=%s", start.Code, start.Body.String())
	}
	update := do(http.MethodPut, "/api/v1/ingest/plugins/demo/config", "tenant-1", "region-1", "ADMIN",
		`{"sourceId":"v2"}`)
	if update.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", update.Code, update.Body.String())
	}
	if recorder := do(http.MethodPut, "/api/v1/ingest/plugins/demo/config", "tenant-1", "region-1", "ADMIN",
		`{"reject":true}`); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid update status=%d", recorder.Code)
	}
	if recorder := do(http.MethodPut, "/api/v1/ingest/plugins/demo/config", "tenant-1", "region-1", "ADMIN",
		`not-json`); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad body status=%d", recorder.Code)
	}
	stop := do(http.MethodPost, "/api/v1/ingest/plugins/demo:stop", "tenant-1", "region-1", "ADMIN", "")
	if stop.Code != http.StatusOK || !strings.Contains(stop.Body.String(), "STOPPED") {
		t.Fatalf("stop status=%d body=%s", stop.Code, stop.Body.String())
	}
	if recorder := do(http.MethodGet, "/api/v1/ingest/plugins/missing", "tenant-1", "region-1", "VIEWER", ""); recorder.Code != http.StatusNotFound {
		t.Fatalf("missing status=%d", recorder.Code)
	}
	var info Info
	_ = json.Unmarshal(status.Body.Bytes(), &info)
}
