package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/config"
	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/plugin"
	"github.com/tcgp/data-plane/internal/l3"
)

type testIngestHandler struct{}

func (testIngestHandler) Handle(context.Context, ingest.RawEvent) (ingest.Outcome, error) {
	return ingest.OutcomeEmitted, nil
}

func TestLoadProcessPluginsRegistersAndLoadsDefinitions_STD_ING_02(t *testing.T) {
	manager, err := plugin.NewManager(testIngestHandler{}, plugin.Options{})
	if err != nil {
		t.Fatalf("new plugin manager: %v", err)
	}
	dir := t.TempDir()
	validPath := filepath.Join(dir, "plugins.json")
	valid := `[{"name":"custom-proto","command":"/bin/true","args":["--stdio"],
		"enabled":false,"config":{"token":"v1","mode":"custom"}}]`
	if err := os.WriteFile(validPath, []byte(valid), 0o600); err != nil {
		t.Fatalf("write plugin definitions: %v", err)
	}
	if err := loadProcessPlugins(validPath, manager); err != nil {
		t.Fatalf("load process plugins: %v", err)
	}
	items := manager.List()
	if len(items) != 1 || items[0].Name != "custom-proto" || items[0].Status != plugin.StatusRegistered {
		t.Fatalf("plugins=%+v", items)
	}
	if len(items[0].ConfigKeys) != 2 || items[0].ConfigKeys[0] != "mode" || items[0].ConfigKeys[1] != "token" {
		t.Fatalf("config keys=%v", items[0].ConfigKeys)
	}
	invalidPath := filepath.Join(dir, "invalid.json")
	if err := os.WriteFile(invalidPath, []byte(`[{"name":"missing-command"}]`), 0o600); err != nil {
		t.Fatalf("write invalid definitions: %v", err)
	}
	if err := loadProcessPlugins(invalidPath, manager); err == nil {
		t.Fatal("definition without command must fail")
	}
}

type countingIngestHandler struct {
	count atomic.Int32
}

func (h *countingIngestHandler) Handle(context.Context, ingest.RawEvent) (ingest.Outcome, error) {
	h.count.Add(1)
	return ingest.OutcomeEmitted, nil
}

func TestConfigureIngestPluginsHTTPPullPreservesDurations_STD_ING_02(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"event_id":"evt-pull-interval","source":"edge-pull","mac":"00:00:5E:00:53:72"}`))
	}))
	defer server.Close()
	handler := &countingIngestHandler{}
	manager, err := plugin.NewManager(handler, plugin.Options{MaxRestarts: 0})
	if err != nil {
		t.Fatalf("new plugin manager: %v", err)
	}
	if err := plugin.RegisterBuiltins(manager, ingest.NewStats(), nil, nil); err != nil {
		t.Fatalf("register builtins: %v", err)
	}
	cfg := config.Config{Ingest: config.Ingest{
		PullURL: server.URL, PullSourceID: "http-pull-interval",
		PullInterval: 20 * time.Millisecond, HTTPTimeout: time.Second,
	}}
	if err := configureIngestPlugins(cfg, manager); err != nil {
		t.Fatalf("configure http pull plugin: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- manager.Run(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for handler.count.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	received := handler.count.Load()
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("plugin manager did not stop")
	}
	if received < 2 {
		t.Fatalf("http pull interval must stay 20ms after load, received=%d", received)
	}
}

func TestConfigureIngestPluginsWebhook_STD_ING_03(t *testing.T) {
	manager, err := plugin.NewManager(testIngestHandler{}, plugin.Options{})
	if err != nil {
		t.Fatalf("new plugin manager: %v", err)
	}
	if err := plugin.RegisterBuiltins(manager, ingest.NewStats(), nil, nil); err != nil {
		t.Fatalf("register builtins: %v", err)
	}
	cfg := config.Config{Ingest: config.Ingest{
		WebhookAddr: "127.0.0.1:0", WebhookPath: "/api/v1/ingest/webhook",
		WebhookSourceID: "webhook-main", WebhookToken: "webhook-secret-token",
		WebhookMaxBodyBytes: 1 << 20,
	}}
	if err := configureIngestPlugins(cfg, manager); err != nil {
		t.Fatalf("configure webhook plugin: %v", err)
	}
	items := manager.List()
	if len(items) != 1 || items[0].Name != "webhook" || items[0].Status != plugin.StatusRegistered {
		t.Fatalf("plugins=%+v", items)
	}
	foundToken := false
	for _, key := range items[0].ConfigKeys {
		if key == "token" {
			foundToken = true
		}
	}
	if !foundToken {
		t.Fatalf("webhook config keys=%v", items[0].ConfigKeys)
	}

	missingToken := config.Config{Ingest: config.Ingest{WebhookAddr: "127.0.0.1:0"}}
	if err := configureIngestPlugins(missingToken, manager); err == nil ||
		!strings.Contains(err.Error(), "INGEST_WEBHOOK_TOKEN") {
		t.Fatalf("missing webhook token must fail, err=%v", err)
	}
	invalidLimit := cfg
	invalidLimit.Ingest.WebhookMaxBodyBytes = 10
	if err := configureIngestPlugins(invalidLimit, manager); err == nil {
		t.Fatal("out-of-range webhook maxBodyBytes must fail")
	}
}

func TestConfigureIngestPluginsDHCP_STD_ING_01(t *testing.T) {
	manager, err := plugin.NewManager(testIngestHandler{}, plugin.Options{})
	if err != nil {
		t.Fatalf("new plugin manager: %v", err)
	}
	if err := plugin.RegisterBuiltins(manager, ingest.NewStats(), nil, nil); err != nil {
		t.Fatalf("register builtins: %v", err)
	}
	cfg := config.Config{Ingest: config.Ingest{
		DHCPUDPAddr: "127.0.0.1:0", DHCPSourceID: "dhcp-main",
	}}
	if err := configureIngestPlugins(cfg, manager); err != nil {
		t.Fatalf("configure dhcp plugin: %v", err)
	}
	items := manager.List()
	if len(items) != 1 || items[0].Name != "dhcp" || items[0].Status != plugin.StatusRegistered {
		t.Fatalf("plugins=%+v", items)
	}
	foundAddr := false
	for _, key := range items[0].ConfigKeys {
		if key == "udpAddr" {
			foundAddr = true
		}
	}
	if !foundAddr {
		t.Fatalf("dhcp config keys=%v", items[0].ConfigKeys)
	}
}

func TestConfigureIngestPluginsDNS_STD_ING_01(t *testing.T) {
	manager, err := plugin.NewManager(testIngestHandler{}, plugin.Options{})
	if err != nil {
		t.Fatalf("new plugin manager: %v", err)
	}
	if err := plugin.RegisterBuiltins(manager, ingest.NewStats(), nil, nil); err != nil {
		t.Fatalf("register builtins: %v", err)
	}
	cfg := config.Config{Ingest: config.Ingest{
		DNSUDPAddr: "127.0.0.1:0", DNSTCPAddr: "127.0.0.1:0", DNSSourceID: "dns-main",
	}}
	if err := configureIngestPlugins(cfg, manager); err != nil {
		t.Fatalf("configure dns plugin: %v", err)
	}
	items := manager.List()
	if len(items) != 1 || items[0].Name != "dns" || items[0].Status != plugin.StatusRegistered {
		t.Fatalf("plugins=%+v", items)
	}
	foundTCP := false
	for _, key := range items[0].ConfigKeys {
		if key == "tcpAddr" {
			foundTCP = true
		}
	}
	if !foundTCP {
		t.Fatalf("dns config keys=%v", items[0].ConfigKeys)
	}
	if err := configureIngestPlugins(config.Config{}, manager); err != nil {
		t.Fatalf("no ingest source should be allowed: %v", err)
	}
}

func TestConfigureIngestPluginsRadius_STD_ING_01(t *testing.T) {
	manager, err := plugin.NewManager(testIngestHandler{}, plugin.Options{})
	if err != nil {
		t.Fatalf("new plugin manager: %v", err)
	}
	if err := plugin.RegisterBuiltins(manager, ingest.NewStats(), nil, nil); err != nil {
		t.Fatalf("register builtins: %v", err)
	}
	missingSecret := config.Config{Ingest: config.Ingest{
		RadiusUDPAddr: "127.0.0.1:0", RadiusSourceID: "radius-main",
	}}
	if err := configureIngestPlugins(missingSecret, manager); err == nil ||
		!strings.Contains(err.Error(), "INGEST_RADIUS_SECRET") {
		t.Fatalf("missing radius secret must fail, err=%v", err)
	}
	cfg := config.Config{Ingest: config.Ingest{
		RadiusUDPAddr: "127.0.0.1:0", RadiusSecret: "radius-demo-secret-0123456789",
		RadiusSourceID: "radius-main",
	}}
	if err := configureIngestPlugins(cfg, manager); err != nil {
		t.Fatalf("configure radius plugin: %v", err)
	}
	items := manager.List()
	if len(items) != 1 || items[0].Name != "radius" || items[0].Status != plugin.StatusRegistered {
		t.Fatalf("plugins=%+v", items)
	}
	foundSecret := false
	for _, key := range items[0].ConfigKeys {
		if key == "secret" {
			foundSecret = true
		}
	}
	if !foundSecret {
		t.Fatalf("radius config keys=%v", items[0].ConfigKeys)
	}
}

func TestConfigureIngestPluginsSNMP_STD_ING_01(t *testing.T) {
	manager, err := plugin.NewManager(testIngestHandler{}, plugin.Options{})
	if err != nil {
		t.Fatalf("new plugin manager: %v", err)
	}
	if err := plugin.RegisterBuiltins(manager, ingest.NewStats(), nil, nil); err != nil {
		t.Fatalf("register builtins: %v", err)
	}
	missingAuth := config.Config{Ingest: config.Ingest{
		SNMPUDPAddr: "127.0.0.1:0", SNMPSourceID: "snmp-main",
	}}
	if err := configureIngestPlugins(missingAuth, manager); err == nil ||
		!strings.Contains(err.Error(), "community or v3User") {
		t.Fatalf("missing snmp auth must fail, err=%v", err)
	}
	cfg := config.Config{Ingest: config.Ingest{
		SNMPUDPAddr: "127.0.0.1:0", SNMPCommunity: "local-demo-snmp",
		SNMPSourceID: "snmp-main",
	}}
	if err := configureIngestPlugins(cfg, manager); err != nil {
		t.Fatalf("configure snmp plugin: %v", err)
	}
	items := manager.List()
	if len(items) != 1 || items[0].Name != "snmp" || items[0].Status != plugin.StatusRegistered {
		t.Fatalf("plugins=%+v", items)
	}
	foundCommunity := false
	hasV3Secrets := map[string]bool{}
	for _, key := range items[0].ConfigKeys {
		if key == "community" {
			foundCommunity = true
		}
		if key == "v3AuthPassphrase" || key == "v3PrivPassphrase" {
			hasV3Secrets[key] = true
		}
	}
	if !foundCommunity {
		t.Fatalf("snmp config keys=%v", items[0].ConfigKeys)
	}
	if !hasV3Secrets["v3AuthPassphrase"] || !hasV3Secrets["v3PrivPassphrase"] {
		t.Fatalf("snmp v3 USM keys missing from config keys=%v", items[0].ConfigKeys)
	}

	authManager, err := plugin.NewManager(testIngestHandler{}, plugin.Options{})
	if err != nil {
		t.Fatalf("new authPriv plugin manager: %v", err)
	}
	if err := plugin.RegisterBuiltins(authManager, ingest.NewStats(), nil, nil); err != nil {
		t.Fatalf("register builtins for authPriv manager: %v", err)
	}
	authPriv := config.Config{Ingest: config.Ingest{
		SNMPUDPAddr: "127.0.0.1:0", SNMPV3User: "trapuser",
		SNMPV3AuthProtocol: "SHA256", SNMPV3AuthPassphrase: "snmp-auth-pass-0123456789",
		SNMPV3PrivProtocol: "AES", SNMPV3PrivPassphrase: "snmp-priv-pass-0123456789",
		SNMPSourceID: "snmp-authpriv",
	}}
	if err := configureIngestPlugins(authPriv, authManager); err != nil {
		t.Fatalf("configure snmp authPriv plugin: %v", err)
	}
	if items := authManager.List(); len(items) != 1 || items[0].Name != "snmp" {
		t.Fatalf("snmp authPriv plugins=%+v", items)
	}
}

func TestConfigureIngestPluginsFlow_STD_ING_01(t *testing.T) {
	manager, err := plugin.NewManager(testIngestHandler{}, plugin.Options{})
	if err != nil {
		t.Fatalf("new plugin manager: %v", err)
	}
	if err := plugin.RegisterBuiltins(manager, ingest.NewStats(), nil, nil); err != nil {
		t.Fatalf("register builtins: %v", err)
	}
	cfg := config.Config{Ingest: config.Ingest{
		FlowUDPAddr: "127.0.0.1:0", FlowSourceID: "flow-main",
	}}
	if err := configureIngestPlugins(cfg, manager); err != nil {
		t.Fatalf("configure flow plugin: %v", err)
	}
	items := manager.List()
	if len(items) != 1 || items[0].Name != "flow" || items[0].Status != plugin.StatusRegistered {
		t.Fatalf("plugins=%+v", items)
	}
	foundAddr := false
	for _, key := range items[0].ConfigKeys {
		if key == "udpAddr" {
			foundAddr = true
		}
	}
	if !foundAddr {
		t.Fatalf("flow config keys=%v", items[0].ConfigKeys)
	}
}

func TestConfigureIngestPluginsTACACS_STD_ING_01(t *testing.T) {
	manager, err := plugin.NewManager(testIngestHandler{}, plugin.Options{})
	if err != nil {
		t.Fatalf("new plugin manager: %v", err)
	}
	if err := plugin.RegisterBuiltins(manager, ingest.NewStats(), nil, nil); err != nil {
		t.Fatalf("register builtins: %v", err)
	}
	missingSecret := config.Config{Ingest: config.Ingest{
		TacacsTCPAddr: "127.0.0.1:0", TacacsSourceID: "tacacs-main",
	}}
	if err := configureIngestPlugins(missingSecret, manager); err == nil ||
		!strings.Contains(err.Error(), "INGEST_TACACS_SECRET") {
		t.Fatalf("missing tacacs secret must fail, err=%v", err)
	}
	cfg := config.Config{Ingest: config.Ingest{
		TacacsTCPAddr: "127.0.0.1:0", TacacsSecret: "tacacs-demo-secret-0123456789",
		TacacsSourceID: "tacacs-main",
	}}
	if err := configureIngestPlugins(cfg, manager); err != nil {
		t.Fatalf("configure tacacs plugin: %v", err)
	}
	items := manager.List()
	if len(items) != 1 || items[0].Name != "tacacs" || items[0].Status != plugin.StatusRegistered {
		t.Fatalf("plugins=%+v", items)
	}
	foundSecret := false
	for _, key := range items[0].ConfigKeys {
		if key == "secret" {
			foundSecret = true
		}
	}
	if !foundSecret {
		t.Fatalf("tacacs config keys=%v", items[0].ConfigKeys)
	}
}

func TestConfigureIngestPluginsPrometheus_STD_ING_03(t *testing.T) {
	manager, err := plugin.NewManager(testIngestHandler{}, plugin.Options{})
	if err != nil {
		t.Fatalf("new plugin manager: %v", err)
	}
	if err := plugin.RegisterBuiltins(manager, ingest.NewStats(), nil, nil); err != nil {
		t.Fatalf("register builtins: %v", err)
	}
	pull := config.Config{Ingest: config.Ingest{
		PrometheusPullURL:      "http://127.0.0.1:19090/metrics",
		PrometheusPullInterval: 15 * time.Second, PrometheusPullTimeout: 5 * time.Second,
		PrometheusPullSourceID: "prom-pull-main",
	}}
	if err := configureIngestPlugins(pull, manager); err != nil {
		t.Fatalf("configure prometheus_pull plugin: %v", err)
	}
	items := manager.List()
	if len(items) != 1 || items[0].Name != "prometheus_pull" ||
		items[0].Status != plugin.StatusRegistered {
		t.Fatalf("plugins=%+v", items)
	}
	foundURL := false
	for _, key := range items[0].ConfigKeys {
		if key == "url" {
			foundURL = true
		}
	}
	if !foundURL {
		t.Fatalf("prometheus_pull config keys=%v", items[0].ConfigKeys)
	}

	missingToken := config.Config{Ingest: config.Ingest{
		PrometheusWriteAddr: "127.0.0.1:0", PrometheusWriteSourceID: "prom-write-main",
	}}
	if err := configureIngestPlugins(missingToken, manager); err == nil ||
		!strings.Contains(err.Error(), "INGEST_PROMETHEUS_WRITE_TOKEN") {
		t.Fatalf("missing prometheus write token must fail, err=%v", err)
	}
	write := config.Config{Ingest: config.Ingest{
		PrometheusWriteAddr:         "127.0.0.1:0",
		PrometheusWritePath:         "/api/v1/prometheus/write",
		PrometheusWriteToken:        "prometheus-write-token-0123456789",
		PrometheusWriteMaxBodyBytes: 4 << 20,
		PrometheusWriteSourceID:     "prom-write-main",
	}}
	if err := configureIngestPlugins(write, manager); err != nil {
		t.Fatalf("configure prometheus_write plugin: %v", err)
	}
	items = manager.List()
	if len(items) != 2 {
		t.Fatalf("expected 2 plugins, got %+v", items)
	}
	var writeInfo *plugin.Info
	for index := range items {
		if items[index].Name == "prometheus_write" {
			writeInfo = &items[index]
		}
	}
	if writeInfo == nil || writeInfo.Status != plugin.StatusRegistered {
		t.Fatalf("prometheus_write plugin not registered: %+v", items)
	}
	foundToken := false
	for _, key := range writeInfo.ConfigKeys {
		if key == "token" {
			foundToken = true
		}
	}
	if !foundToken {
		t.Fatalf("prometheus_write config keys=%v", writeInfo.ConfigKeys)
	}
}

func TestConfigureIngestPluginsOTel_STD_ING_03(t *testing.T) {
	manager, err := plugin.NewManager(testIngestHandler{}, plugin.Options{})
	if err != nil {
		t.Fatalf("new plugin manager: %v", err)
	}
	if err := plugin.RegisterBuiltins(manager, ingest.NewStats(), nil, nil); err != nil {
		t.Fatalf("register builtins: %v", err)
	}
	missingToken := config.Config{Ingest: config.Ingest{
		OTelAddr: "127.0.0.1:0", OTelSourceID: "otel-main",
	}}
	if err := configureIngestPlugins(missingToken, manager); err == nil ||
		!strings.Contains(err.Error(), "INGEST_OTEL_TOKEN") {
		t.Fatalf("missing otel token must fail, err=%v", err)
	}
	cfg := config.Config{Ingest: config.Ingest{
		OTelAddr: "127.0.0.1:0", OTelToken: "otel-http-token-0123456789abcdef",
		OTelMaxBodyBytes: 4 << 20, OTelSourceID: "otel-main",
	}}
	if err := configureIngestPlugins(cfg, manager); err != nil {
		t.Fatalf("configure otel_http plugin: %v", err)
	}
	items := manager.List()
	if len(items) != 1 || items[0].Name != "otel_http" || items[0].Status != plugin.StatusRegistered {
		t.Fatalf("plugins=%+v", items)
	}
	foundToken := false
	for _, key := range items[0].ConfigKeys {
		if key == "token" {
			foundToken = true
		}
	}
	if !foundToken {
		t.Fatalf("otel_http config keys=%v", items[0].ConfigKeys)
	}
}

func TestConfigureIngestPluginsInflux_STD_ING_03(t *testing.T) {
	manager, err := plugin.NewManager(testIngestHandler{}, plugin.Options{})
	if err != nil {
		t.Fatalf("new plugin manager: %v", err)
	}
	if err := plugin.RegisterBuiltins(manager, ingest.NewStats(), nil, nil); err != nil {
		t.Fatalf("register builtins: %v", err)
	}
	missingToken := config.Config{Ingest: config.Ingest{
		InfluxAddr: "127.0.0.1:0", InfluxSourceID: "influx-main",
	}}
	if err := configureIngestPlugins(missingToken, manager); err == nil ||
		!strings.Contains(err.Error(), "INGEST_INFLUX_TOKEN") {
		t.Fatalf("missing influx token must fail, err=%v", err)
	}
	cfg := config.Config{Ingest: config.Ingest{
		InfluxAddr: "127.0.0.1:0", InfluxPath: "/api/v1/ingest/influx",
		InfluxToken: "influx-write-token-0123456789", InfluxMaxBodyBytes: 4 << 20,
		InfluxSourceID: "influx-main",
	}}
	if err := configureIngestPlugins(cfg, manager); err != nil {
		t.Fatalf("configure influx_write plugin: %v", err)
	}
	items := manager.List()
	if len(items) != 1 || items[0].Name != "influx_write" || items[0].Status != plugin.StatusRegistered {
		t.Fatalf("plugins=%+v", items)
	}
	foundToken := false
	for _, key := range items[0].ConfigKeys {
		if key == "token" {
			foundToken = true
		}
	}
	if !foundToken {
		t.Fatalf("influx_write config keys=%v", items[0].ConfigKeys)
	}
}

func TestConfigureIngestPluginsFluent_STD_ING_03(t *testing.T) {
	manager, err := plugin.NewManager(testIngestHandler{}, plugin.Options{})
	if err != nil {
		t.Fatalf("new plugin manager: %v", err)
	}
	if err := plugin.RegisterBuiltins(manager, ingest.NewStats(), nil, nil); err != nil {
		t.Fatalf("register builtins: %v", err)
	}
	cfg := config.Config{Ingest: config.Ingest{
		FluentTCPAddr: "127.0.0.1:0", FluentSourceID: "fluent-main",
		FluentMaxFrameBytes: 4 << 20, FluentReadTimeout: 60 * time.Second,
	}}
	if err := configureIngestPlugins(cfg, manager); err != nil {
		t.Fatalf("configure fluent_forward plugin: %v", err)
	}
	items := manager.List()
	if len(items) != 1 || items[0].Name != "fluent_forward" || items[0].Status != plugin.StatusRegistered {
		t.Fatalf("plugins=%+v", items)
	}
	foundAddr := false
	for _, key := range items[0].ConfigKeys {
		if key == "addr" {
			foundAddr = true
		}
	}
	if !foundAddr {
		t.Fatalf("fluent_forward config keys=%v", items[0].ConfigKeys)
	}
}

func TestConfigureIngestPluginsBeats_STD_ING_05(t *testing.T) {
	manager, err := plugin.NewManager(testIngestHandler{}, plugin.Options{})
	if err != nil {
		t.Fatalf("new plugin manager: %v", err)
	}
	if err := plugin.RegisterBuiltins(manager, ingest.NewStats(), nil, nil); err != nil {
		t.Fatalf("register builtins: %v", err)
	}
	cfg := config.Config{Ingest: config.Ingest{
		BeatsTCPAddr: "127.0.0.1:0", BeatsSourceID: "beats-main",
		BeatsMaxFrameBytes: 4 << 20, BeatsReadTimeout: 60 * time.Second,
	}}
	if err := configureIngestPlugins(cfg, manager); err != nil {
		t.Fatalf("configure beats plugin: %v", err)
	}
	items := manager.List()
	if len(items) != 1 || items[0].Name != "beats" || items[0].Status != plugin.StatusRegistered {
		t.Fatalf("plugins=%+v", items)
	}
	foundAddr := false
	for _, key := range items[0].ConfigKeys {
		if key == "addr" {
			foundAddr = true
		}
	}
	if !foundAddr {
		t.Fatalf("beats config keys=%v", items[0].ConfigKeys)
	}
}

func fakeKMSConfig() config.Config {
	return config.Config{
		RegionID: "region-local",
		L3: config.L3{
			Provider:        "fake",
			FakeKMSKeyID:    "region-local-l3",
			FakeKMSKEK:      "local-demo-l3-kek-0123456789abcdef",
			HMACTenantKeyID: "tenant-hmac",
		},
		Detection: config.Detection{
			TenantID:       "tenant-local",
			IdentityPepper: "local-demo-pepper-0123456789abcdef",
			HMACKey:        "local-demo-hmac-key-0123456789abcdef",
		},
	}
}

func TestAutonomyAuditResultMapsToRegionAuditEnum(t *testing.T) {
	// 区域审计表 ck_audit_record_result 仅允许 SUCCESS/FAILURE/DENIED；
	// 自治状态与确认结果必须映射，原始值保留在 after_state JSON 中。
	cases := map[string]string{
		"ONLINE":       "SUCCESS",
		"OFFLINE":      "SUCCESS",
		"OUT_OF_SYNC":  "SUCCESS",
		"CONFIRMED":    "SUCCESS",
		"SUCCESS":      "SUCCESS",
		"DENY":         "DENIED",
		"denied":       "DENIED",
		"ERROR":        "FAILURE",
		"NOT_FOUND":    "FAILURE",
		"UNRECOGNIZED": "SUCCESS",
	}
	for input, want := range cases {
		if got := autonomyAuditResult(input); got != want {
			t.Fatalf("autonomyAuditResult(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestBuildMaskPolicy_STD_DATA_06(t *testing.T) {
	cfg := fakeKMSConfig()
	policy, err := buildMaskPolicy(cfg)
	if err != nil || policy.MaskHostname("finance-ws-014-01") != "***" {
		t.Fatalf("strict zero-value mask policy: %+v err=%v", policy, err)
	}

	cfg.L3.MaskPlaceholder = "#"
	cfg.L3.MaskHostnamePrefix = 1
	cfg.L3.MaskHostnameSuffix = 1
	cfg.L3.MaskIPv4Octets = 1
	cfg.L3.MaskIPv6Segments = 0
	cfg.L3.MaskMacOctets = 1
	cfg.L3.MaskAccountChars = 0
	policy, err = buildMaskPolicy(cfg)
	if err != nil {
		t.Fatalf("build custom mask policy: %v", err)
	}
	if policy.MaskHostname("finance-ws-014-01") != "f#1" || policy.MaskIP("192.0.2.23") != "192.#.#.#" {
		t.Fatalf("unexpected custom policy masks: %+v", policy)
	}

	invalid := cfg
	invalid.L3.MaskMacOctets = 4
	if _, err := buildMaskPolicy(invalid); err == nil {
		t.Fatal("weaker than default mac masking must fail")
	}
	invalid = cfg
	invalid.L3.MaskPlaceholder = "a:b"
	if _, err := buildMaskPolicy(invalid); err == nil {
		t.Fatal("placeholder containing separator must fail")
	}
}

func TestConfigureL3FakeProvider(t *testing.T) {
	cfg := fakeKMSConfig()
	_, service, err := configureL3(cfg)
	if err != nil || service == nil {
		t.Fatalf("fake provider: service=%v err=%v", service, err)
	}
	missingHMAC := fakeKMSConfig()
	missingHMAC.Detection.RulesPath = "rules"
	missingHMAC.Detection.HMACKey = ""
	if _, _, err := configureL3(missingHMAC); err == nil || !strings.Contains(err.Error(), "DETECTION_HMAC_KEY") {
		t.Fatalf("missing fake tenant master key error = %v", err)
	}
	missingFake := fakeKMSConfig()
	missingFake.L3.FakeKMSKeyID = ""
	missingFake.L3.FakeKMSKEK = ""
	if _, _, err := configureL3(missingFake); err == nil || !strings.Contains(err.Error(), "L3_FAKE_KMS_KEY_ID") {
		t.Fatalf("missing fake KEK error = %v", err)
	}
}

func TestConfigureL3VaultProvider(t *testing.T) {
	cfg := fakeKMSConfig()
	cfg.L3 = config.L3{
		Provider:        "vault",
		KeyID:           "region-local-l3",
		HMACTenantKeyID: "tenant-hmac",
		Vault: config.VaultKMS{
			Addr:         "https://vault.example.internal:8200",
			Token:        "test-token",
			TransitMount: "transit",
			KeyPrefix:    "tcgp-",
			Timeout:      time.Second,
		},
	}
	_, service, err := configureL3(cfg)
	if err != nil || service == nil {
		t.Fatalf("vault provider: service=%v err=%v", service, err)
	}
	missingKeyID := cfg
	missingKeyID.L3.KeyID = ""
	if _, _, err := configureL3(missingKeyID); err == nil || !strings.Contains(err.Error(), "L3_KMS_KEY_ID") {
		t.Fatalf("vault provider without key id error = %v", err)
	}
	missingVault := cfg
	missingVault.L3.Vault = config.VaultKMS{}
	if _, _, err := configureL3(missingVault); err == nil {
		t.Fatal("vault provider without addr/token must fail")
	}
}

func TestBuildIdentityDeriverUsesKMSCreatedSalt(t *testing.T) {
	cfg := fakeKMSConfig()
	kms, _, err := configureL3(cfg)
	if err != nil {
		t.Fatalf("configureL3: %v", err)
	}
	deriver, err := buildIdentityDeriver(cfg, kms)
	if err != nil || deriver == nil {
		t.Fatalf("buildIdentityDeriver: deriver=%v err=%v", deriver, err)
	}
	if _, err := deriver.IndexContext(t.Context(), cfg.Detection.TenantID, cfg.RegionID, "mac", "00:00:5e:00:53:01"); err != nil {
		t.Fatalf("index via KMS salt: %v", err)
	}
	unknownKey := cfg
	unknownKey.L3.HMACTenantKeyID = "tenant-master-missing"
	if _, err := buildIdentityDeriver(unknownKey, kms); err == nil {
		t.Fatal("missing KMS tenant master key must fail at startup")
	}
}

func TestBuildIdentityDeriverRotationWindow(t *testing.T) {
	cfg := fakeKMSConfig()
	kms, err := l3.NewLocalFakeKMSWithHMACKeys(
		map[string][]byte{cfg.L3.FakeKMSKeyID: []byte(cfg.L3.FakeKMSKEK)},
		map[string][]byte{cfg.L3.HMACTenantKeyID: []byte(cfg.Detection.HMACKey)},
	)
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	if _, err := kms.RotateHMACKey(cfg.L3.HMACTenantKeyID, []byte("rotated-hmac-key-0123456789abcdef")); err != nil {
		t.Fatalf("rotate hmac key: %v", err)
	}
	cfg.L3.HMACPreviousKeyVersion = "1"
	deriver, err := buildIdentityDeriver(cfg, kms)
	if err != nil || deriver == nil || !deriver.RotationActive() {
		t.Fatalf("rotation deriver active=%v err=%v", deriver != nil && deriver.RotationActive(), err)
	}
	pair, err := deriver.IndexPairContext(t.Context(), cfg.Detection.TenantID, cfg.RegionID, "mac", "00:00:5e:00:53:01")
	if err != nil || len(pair.Active) != 32 || len(pair.Previous) != 32 || bytes.Equal(pair.Active, pair.Previous) {
		t.Fatalf("rotation pair active=%d previous=%d err=%v", len(pair.Active), len(pair.Previous), err)
	}
	cfg.L3.HMACPreviousKeyVersion = "2"
	if _, err := buildIdentityDeriver(cfg, kms); !errors.Is(err, identity.ErrSameHMACSalt) {
		t.Fatalf("same previous/active salt error = %v, want ErrSameHMACSalt", err)
	}
	cfg.L3.HMACPreviousKeyVersion = "9"
	if _, err := buildIdentityDeriver(cfg, kms); err == nil {
		t.Fatal("missing previous salt version must fail closed at startup")
	}
}

func TestConfigureL3RejectsUnsupportedProvider(t *testing.T) {
	cfg := fakeKMSConfig()
	cfg.L3 = config.L3{Provider: "aws-kms", KeyID: "region-local-l3"}
	if _, _, err := configureL3(cfg); err == nil ||
		!strings.Contains(err.Error(), "unsupported L3_KMS_PROVIDER") {
		t.Fatalf("unsupported provider error = %v", err)
	}
}
