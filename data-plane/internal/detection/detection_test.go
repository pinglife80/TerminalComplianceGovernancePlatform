package detection_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/detection"
	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/l3"
)

const (
	testPepper  = "0123456789abcdef0123456789abcdef"
	testHMACKey = "test-hmac-key-00000000000000000000"
)

const usbRule = `{
  "id": "R-USB-001",
  "name": "未授权 USB 存储设备接入",
  "version": 1,
  "dslVersion": 1,
  "scope": {"tenant": "*", "region": "*"},
  "when": {
    "all": [
      {"field": "device.type", "op": "eq", "value": "storage"},
      {"field": "device.authorized", "op": "eq", "value": false},
      {"field": "event.type", "op": "eq", "value": "usb.insert"}
    ]
  },
  "risk": "HIGH",
  "action": {"type": "BLOCK", "target": "device"},
  "window": {"cooldown": "10m"}
}`

const networkRule = `{
  "id": "R-NET-001",
  "name": "访问内部网段",
  "version": 1,
  "dslVersion": 1,
  "scope": {"tenant": "*", "region": "*"},
  "when": {"field": "event.src_ip", "op": "cidr", "value": "192.0.2.0/24"},
  "risk": "MEDIUM",
  "action": {"type": "RATE_LIMIT", "target": "device"},
  "window": {"cooldown": "5m"}
}`

func testDeriver(t *testing.T) *identity.Deriver {
	t.Helper()
	kms, err := l3.NewLocalFakeKMSWithHMACKeys(nil, map[string][]byte{"tenant-master": []byte(testHMACKey)})
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	source, err := l3.NewKMSHMACSaltSource(kms, map[string]string{"tenant-local": "tenant-master"})
	if err != nil {
		t.Fatalf("new salt source: %v", err)
	}
	deriver, err := identity.NewDeriver([]byte(testPepper), source)
	if err != nil {
		t.Fatalf("new deriver: %v", err)
	}
	return deriver
}

func rotatingTestDeriver(t *testing.T) *identity.Deriver {
	t.Helper()
	kms, err := l3.NewLocalFakeKMSWithHMACKeys(nil, map[string][]byte{
		"tenant-master": []byte(testHMACKey),
	})
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	if _, err := kms.RotateHMACKey("tenant-master", []byte("rotated-hmac-key-0123456789abcdef")); err != nil {
		t.Fatalf("rotate hmac key: %v", err)
	}
	source, err := l3.NewRotatingKMSHMACSaltSource(kms, map[string]l3.TenantSaltConfig{
		"tenant-local": {ActiveKeyID: "tenant-master", PreviousVersion: "1"},
	})
	if err != nil {
		t.Fatalf("new rotating salt source: %v", err)
	}
	deriver, err := identity.NewDeriver([]byte(testPepper), source)
	if err != nil {
		t.Fatalf("new deriver: %v", err)
	}
	return deriver
}

func TestEngineRotationEmitsPreviousDeviceHash(t *testing.T) {
	rules := loadRules(t, map[string]string{"usb.json": usbRule})
	engine, err := detection.NewEngine(detection.EngineOptions{
		TenantID: "tenant-local",
		RegionID: "region-local",
		Rules:    rules,
		Deriver:  rotatingTestDeriver(t),
		Budget:   time.Second,
	})
	if err != nil {
		t.Fatalf("new rotating engine: %v", err)
	}
	results, err := engine.Evaluate(t.Context(), testEvent())
	if err != nil || len(results) != 1 {
		t.Fatalf("evaluate rotation: results=%d err=%v", len(results), err)
	}
	if len(results[0].DeviceIDHash) != 64 || len(results[0].PreviousDeviceIDHash) != 64 ||
		results[0].DeviceIDHash == results[0].PreviousDeviceIDHash {
		t.Fatalf("rotation result hashes active=%q previous=%q",
			results[0].DeviceIDHash, results[0].PreviousDeviceIDHash)
	}
	event := detection.NewCloudEvent(results[0])
	if event.Data.PreviousDeviceIDHash != results[0].PreviousDeviceIDHash {
		t.Fatal("CloudEvent must carry optional previous device hash during rotation")
	}
}

func writeRule(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatalf("write rule: %v", err)
	}
}

func loadRules(t *testing.T, bodies map[string]string) []*detection.CompiledRule {
	t.Helper()
	dir := t.TempDir()
	for name, body := range bodies {
		writeRule(t, dir, name, body)
	}
	rules, err := detection.LoadAndCompile(dir)
	if err != nil {
		t.Fatalf("load rules: %v", err)
	}
	return rules
}

func newEngine(t *testing.T, rules []*detection.CompiledRule) *detection.Engine {
	t.Helper()
	engine, err := detection.NewEngine(detection.EngineOptions{
		TenantID: "tenant-local",
		RegionID: "region-local",
		Rules:    rules,
		Deriver:  testDeriver(t),
		Budget:   time.Second,
		Now:      func() time.Time { return time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	return engine
}

func testEvent() ingest.NormalizedEvent {
	return ingest.NormalizedEvent{
		EventID:  "evt-1",
		SourceID: "source-a",
		Time:     time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC),
		DeviceKeys: []ingest.DeviceKey{
			{Type: "mac", Value: "00:00:5E:00:53:01", Priority: 1},
		},
		Fields: map[string]any{
			"device": map[string]any{
				"type":       "storage",
				"authorized": false,
			},
			"event": map[string]any{
				"type":   "usb.insert",
				"src_ip": "192.0.2.3",
			},
		},
	}
}

type captureEmitter struct {
	mu      sync.Mutex
	results []detection.Result
}

func (c *captureEmitter) Emit(_ context.Context, result detection.Result) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.results = append(c.results, result)
	return nil
}

func (c *captureEmitter) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.results)
}

type captureSink struct {
	events []ingest.NormalizedEvent
}

func (s *captureSink) Emit(_ context.Context, event ingest.NormalizedEvent) error {
	s.events = append(s.events, event)
	return nil
}

func TestEngineVerdicts(t *testing.T) {
	rules := loadRules(t, map[string]string{"usb.json": usbRule})
	engine := newEngine(t, rules)
	ctx := context.Background()

	results, err := engine.Evaluate(ctx, testEvent())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
	}
	if results[0].Verdict != detection.VerdictFail || results[0].RiskLevel != detection.RiskHigh {
		t.Fatalf("unexpected fail result: %+v", results[0])
	}
	if results[0].RuleID != "R-USB-001" || results[0].RuleVersion != "1" {
		t.Fatalf("unexpected rule metadata: %+v", results[0])
	}
	if len(results[0].DeviceIDHash) != 64 {
		t.Fatalf("device hash length = %d, want 64 hex chars", len(results[0].DeviceIDHash))
	}
	if len(results[0].MatchedEvidence) == 0 {
		t.Fatal("FAIL result must carry evidence")
	}

	passEvent := testEvent()
	passEvent.Fields["device"].(map[string]any)["authorized"] = true
	results, err = engine.Evaluate(ctx, passEvent)
	if err != nil {
		t.Fatalf("evaluate pass: %v", err)
	}
	if results[0].Verdict != detection.VerdictPass || results[0].RiskLevel != detection.RiskLow {
		t.Fatalf("unexpected pass result: %+v", results[0])
	}
	if len(results[0].MatchedEvidence) != 0 {
		t.Fatalf("PASS must not carry evidence: %v", results[0].MatchedEvidence)
	}

	unknownEvent := testEvent()
	delete(unknownEvent.Fields["device"].(map[string]any), "authorized")
	results, err = engine.Evaluate(ctx, unknownEvent)
	if err != nil {
		t.Fatalf("evaluate unknown: %v", err)
	}
	if results[0].Verdict != detection.VerdictUnknown || results[0].RiskLevel != detection.RiskHigh {
		t.Fatalf("unexpected unknown result: %+v", results[0])
	}
	if len(results[0].MatchedEvidence) == 0 {
		t.Fatal("UNKNOWN result must explain missing field")
	}
}

func TestRuntimeIdempotentAndRedacted(t *testing.T) {
	rules := loadRules(t, map[string]string{"usb.json": usbRule, "net.json": networkRule})
	engine := newEngine(t, rules)

	var resultsBuffer bytes.Buffer
	var eventsBuffer bytes.Buffer
	runtime := detection.NewRuntime(engine, detection.NewWriterStore(&resultsBuffer),
		detection.NewWriterEmitter(&eventsBuffer), detection.NewStats(100*time.Millisecond))

	event := testEvent()
	if err := runtime.Evaluate(context.Background(), event); err != nil {
		t.Fatalf("first evaluate: %v", err)
	}
	if err := runtime.Evaluate(context.Background(), event); err != nil {
		t.Fatalf("second evaluate: %v", err)
	}

	if lines := strings.Count(resultsBuffer.String(), "\n"); lines != 2 {
		t.Fatalf("result lines = %d, want 2 (one per rule)", lines)
	}
	if lines := strings.Count(eventsBuffer.String(), "\n"); lines != 2 {
		t.Fatalf("event lines = %d, want 2", lines)
	}

	snapshot := runtime.Stats().Snapshot()
	if snapshot.EventsEvaluated != 2 || snapshot.ResultsProduced != 2 {
		t.Fatalf("unexpected stats: %+v", snapshot)
	}
	if snapshot.ResultsDeduplicated != 2 {
		t.Fatalf("deduplicated = %d, want 2", snapshot.ResultsDeduplicated)
	}

	output := resultsBuffer.String() + eventsBuffer.String()
	for _, plaintext := range []string{"00:00:5E:00:53:01", "192.0.2.3", "192.0.2"} {
		if strings.Contains(output, plaintext) {
			t.Fatalf("output contains L3 plaintext %q", plaintext)
		}
	}
	if !strings.Contains(eventsBuffer.String(), `"type":"tcgp.compliance.result.v1"`) {
		t.Fatalf("event type missing: %s", eventsBuffer.String())
	}
	if !strings.Contains(eventsBuffer.String(), "event.src_ip cidr <redacted>") {
		t.Fatalf("IP evidence not redacted: %s", eventsBuffer.String())
	}
}

func TestStatsP95WithinBudget(t *testing.T) {
	rules := loadRules(t, map[string]string{"usb.json": usbRule})
	engine := newEngine(t, rules)
	runtime := detection.NewRuntime(engine, detection.NewMemoryStore(), &captureEmitter{},
		detection.NewStats(100*time.Millisecond))

	for index := 0; index < 200; index++ {
		event := testEvent()
		event.EventID = fmt.Sprintf("evt-%03d", index)
		if err := runtime.Evaluate(context.Background(), event); err != nil {
			t.Fatalf("evaluate %d: %v", index, err)
		}
	}
	snapshot := runtime.Stats().Snapshot()
	if snapshot.LatencySamples != 200 {
		t.Fatalf("latency samples = %d, want 200", snapshot.LatencySamples)
	}
	if !snapshot.WithinBudget || snapshot.P95Ms > 100 {
		t.Fatalf("P95 out of budget: %+v", snapshot)
	}
}

func TestSinkSkipsWithoutIdentity(t *testing.T) {
	rules := loadRules(t, map[string]string{"usb.json": usbRule})
	engine := newEngine(t, rules)
	emitter := &captureEmitter{}
	runtime := detection.NewRuntime(engine, detection.NewMemoryStore(), emitter, detection.NewStats(0))
	next := &captureSink{}
	sink := detection.NewSink(next, runtime)

	event := testEvent()
	event.DeviceKeys = nil
	if err := sink.Emit(context.Background(), event); err != nil {
		t.Fatalf("emit without identity: %v", err)
	}
	if len(next.events) != 1 {
		t.Fatalf("downstream events = %d, want 1", len(next.events))
	}
	if emitter.count() != 0 {
		t.Fatalf("results without identity = %d, want 0", emitter.count())
	}
	if snapshot := runtime.Stats().Snapshot(); snapshot.SkippedNoIdentity != 1 {
		t.Fatalf("skipped = %d, want 1", snapshot.SkippedNoIdentity)
	}

	if err := sink.Emit(context.Background(), testEvent()); err != nil {
		t.Fatalf("emit with identity: %v", err)
	}
	if len(next.events) != 2 || emitter.count() != 1 {
		t.Fatalf("downstream=%d results=%d", len(next.events), emitter.count())
	}
}

func TestScopeFiltersRule(t *testing.T) {
	scoped := `{
  "id": "R-USB-001",
  "name": "未授权 USB 存储设备接入",
  "version": 1,
  "dslVersion": 1,
  "scope": {"tenant": "tenant-local", "region": "region-other"},
  "when": {"field": "event.type", "op": "eq", "value": "usb.insert"},
  "risk": "HIGH",
  "action": {"type": "BLOCK"},
  "window": {"cooldown": "10m"}
}`
	rules := loadRules(t, map[string]string{"scoped.json": scoped})
	engine := newEngine(t, rules)
	results, err := engine.Evaluate(context.Background(), testEvent())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("rule from other region should not apply: %+v", results)
	}
}

func TestCompileRulesSelectsHighestVersion(t *testing.T) {
	version2 := strings.Replace(usbRule, `"version": 1`, `"version": 2`, 1)
	version2 = strings.Replace(version2, `"risk": "HIGH"`, `"risk": "CRITICAL"`, 1)
	rules := loadRules(t, map[string]string{"v1.json": usbRule, "v2.json": version2})
	if len(rules) != 1 || rules[0].Version != 2 || rules[0].Risk != detection.RiskCritical {
		t.Fatalf("unexpected active rules: %+v", rules)
	}
}

func TestLoadRulesRejectsInvalidDSL(t *testing.T) {
	invalidField := strings.Replace(usbRule, "device.authorized", "device.unknown", 1)
	if _, err := detection.LoadAndCompile(writeSingle(t, invalidField)); err == nil {
		t.Fatal("unknown field should be rejected")
	}
	shortCooldown := strings.Replace(usbRule, `"cooldown": "10m"`, `"cooldown": "30s"`, 1)
	if _, err := detection.LoadAndCompile(writeSingle(t, shortCooldown)); err == nil {
		t.Fatal("cooldown below 1m should be rejected")
	}
}

func TestLoadRulesNameLengthUsesCharacters(t *testing.T) {
	multiByte := strings.Replace(usbRule, `"name": "未授权 USB 存储设备接入"`, `"name": "Staging 合成事件：未授权 USB 存储接入"`, 1)
	if _, err := detection.LoadAndCompile(writeSingle(t, multiByte)); err != nil {
		t.Fatalf("25-character name with 49 UTF-8 bytes should be accepted: %v", err)
	}
	tooLong := strings.Replace(usbRule, `"name": "未授权 USB 存储设备接入"`, `"name": "`+strings.Repeat("规", 41)+`"`, 1)
	if _, err := detection.LoadAndCompile(writeSingle(t, tooLong)); err == nil {
		t.Fatal("name over 40 characters should be rejected")
	}
}

func writeSingle(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "rule.json")
	writeRule(t, dir, "rule.json", body)
	return path
}
