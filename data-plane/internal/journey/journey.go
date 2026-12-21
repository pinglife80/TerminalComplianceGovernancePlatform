// Package journey 提供可重复执行的演示旅程：
// 违规事件 → 检测 → 阻断 → 回读 → 审计可见。
//
// 旅程只使用进程内模拟设备与控制面 demo 审计端点，不触达真实设备。
package journey

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/tcgp/data-plane/internal/detection"
	"github.com/tcgp/data-plane/internal/enforcement"
	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/observability"
)

// Failure 是演示旅程可注入的失败类型。
type Failure string

const (
	FailureNone             Failure = ""
	FailureCommandRejected  Failure = "command_rejected"
	FailureReadbackMismatch Failure = "readback_mismatch"
)

const (
	demoActor       = "e2e-runner"
	demoBlockTarget = "192.0.2.40/32"
	demoMAC         = "00:00:5e:00:53:01"
	demoHostname    = "finance-ws-014-01"
	demoIP          = "192.0.2.23"
)

// Options 是演示旅程的依赖配置。
type Options struct {
	TenantID        string
	RegionID        string
	RulesPath       string
	IdentityPepper  string
	HMACKey         string
	ControlPlaneURL string
	HTTPClient      *http.Client
	Now             func() time.Time
	MaxAttempts     int
	BaseBackoff     time.Duration
	TraceID         string
	Stats           *enforcement.Stats
	Runtime         *detection.Runtime
	Persister       Persister
}

// Step 是旅程单个步骤的结构化结果。
type Step struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// Report 是旅程输出，供脚本断言与留档。
type Report struct {
	Status       string              `json:"status"`
	Case         string              `json:"case"`
	TenantID     string              `json:"tenant_id"`
	RegionID     string              `json:"region_id"`
	EventID      string              `json:"event_id"`
	TraceID      string              `json:"trace_id"`
	ResultID     string              `json:"result_id"`
	RuleID       string              `json:"rule_id"`
	RiskLevel    detection.RiskLevel `json:"risk_level"`
	DeviceIDHash string              `json:"device_id_hash"`
	CommandID    string              `json:"command_id"`
	ActionState  enforcement.State   `json:"action_state"`
	Attempts     int                 `json:"attempts"`
	Readback     string              `json:"readback"`
	AuditVisible bool                `json:"audit_visible"`
	Steps        []Step              `json:"steps"`
	DurationMS   int64               `json:"duration_ms"`
	Error        string              `json:"error,omitempty"`
}

// Run 执行一次完整旅程。设备拒绝与回读不一致属于预期失败，
// 只有环境或依赖错误才返回 error。
func Run(ctx context.Context, options Options, failure Failure) (Report, error) {
	started := time.Now()
	if options.TenantID == "" || options.RegionID == "" {
		return Report{}, errors.New("journey: tenant and region are required")
	}
	if options.RulesPath == "" {
		return Report{}, errors.New("journey: rules path is required")
	}
	if options.ControlPlaneURL == "" {
		return Report{}, errors.New("journey: control plane url is required")
	}
	if options.HTTPClient == nil {
		options.HTTPClient = &http.Client{Timeout: 5 * time.Second}
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.MaxAttempts <= 0 {
		options.MaxAttempts = 3
	}
	if options.BaseBackoff <= 0 {
		options.BaseBackoff = time.Millisecond
	}

	traceID := options.TraceID
	if !observability.ValidTraceID(traceID) {
		traceID = observability.NewTraceID()
	}
	options.TraceID = traceID
	report := Report{
		Case:     string(failure),
		TenantID: options.TenantID,
		RegionID: options.RegionID,
		TraceID:  traceID,
		Steps:    make([]Step, 0, 8),
	}
	if report.Case == "" {
		report.Case = "happy"
	}
	pass := func(step Step) {
		report.Steps = append(report.Steps, step)
	}
	fail := func(step Step) {
		report.Steps = append(report.Steps, step)
	}

	rules, err := detection.LoadAndCompile(options.RulesPath)
	if err != nil {
		return Report{}, fmt.Errorf("journey: load rules: %w", err)
	}
	deriver, err := identity.NewDeriver([]byte(options.IdentityPepper), []byte(options.HMACKey))
	if err != nil {
		return Report{}, fmt.Errorf("journey: identity pepper: %w", err)
	}
	now := options.Now()
	event := ingest.NormalizedEvent{
		EventID:    fmt.Sprintf("evt-e2e-%d", now.UnixNano()),
		SourceID:   "e2e-source",
		SourceType: ingest.SourceTypeHTTPPull,
		Time:       now.UTC(),
		IngestTime: now.UTC(),
		TraceID:    traceID,
		Source:     "e2e",
		DeviceKeys: []ingest.DeviceKey{{Type: identity.KeyTypeMAC, Value: demoMAC, Priority: 1}},
		Fields: map[string]any{
			"device": map[string]any{"type": "storage", "authorized": false},
			"event":  map[string]any{"type": "usb.insert"},
		},
	}
	report.EventID = event.EventID

	engine, err := detection.NewEngine(detection.EngineOptions{
		TenantID: options.TenantID,
		RegionID: options.RegionID,
		Rules:    rules,
		Deriver:  deriver,
		Budget:   time.Second,
		Now:      options.Now,
	})
	if err != nil {
		return Report{}, fmt.Errorf("journey: build detection engine: %w", err)
	}
	var results []detection.Result
	if options.Runtime != nil {
		results, err = options.Runtime.EvaluateResults(ctx, event)
	} else {
		results, err = engine.Evaluate(ctx, event)
	}
	if err != nil {
		return Report{}, fmt.Errorf("journey: evaluate: %w", err)
	}
	var violation *detection.Result
	for index := range results {
		if results[index].Verdict == detection.VerdictFail {
			violation = &results[index]
			break
		}
	}
	if violation == nil {
		return Report{}, errors.New("journey: no violating rule result")
	}
	report.ResultID = violation.ResultID
	report.RuleID = violation.RuleID
	report.RiskLevel = violation.RiskLevel
	report.DeviceIDHash = violation.DeviceIDHash
	pass(Step{Name: "detect", Status: "PASS",
		Detail: fmt.Sprintf("rule=%s verdict=%s risk=%s", violation.RuleID, violation.Verdict, violation.RiskLevel)})

	simulator := enforcement.NewSimulator()
	var adapter enforcement.Adapter = simulator
	switch failure {
	case FailureCommandRejected:
		simulator.InjectFault(violation.DeviceIDHash, enforcement.FaultCommandRejected, 0)
	case FailureReadbackMismatch:
		adapter = &mismatchedReadback{Simulator: simulator}
	}

	commandID := enforcement.CommandID(
		violation.DeviceIDHash, enforcement.ActionBlock, demoBlockTarget, violation.RuleVersion)
	action := enforcement.Action{
		CommandID:    commandID,
		TenantID:     options.TenantID,
		RegionID:     options.RegionID,
		DeviceIDHash: violation.DeviceIDHash,
		ActionType:   enforcement.ActionBlock,
		Target:       demoBlockTarget,
		RuleVersion:  violation.RuleVersion,
		RequestedAt:  now.UTC(),
		TraceID:      traceID,
	}
	report.CommandID = commandID

	orchestrator := enforcement.NewOrchestrator(adapter,
		enforcement.WithMaxAttempts(options.MaxAttempts),
		enforcement.WithBaseBackoff(options.BaseBackoff),
		enforcement.WithSleeper(func(context.Context, time.Duration) error { return nil }),
		enforcement.WithJitter(func(delay time.Duration) time.Duration { return delay }),
		enforcement.WithStats(options.Stats),
	)
	if _, err := orchestrator.Submit(action); err != nil {
		return Report{}, fmt.Errorf("journey: submit action: %w", err)
	}
	command, processErr := orchestrator.Process(ctx, commandID)
	report.ActionState = command.State
	report.Attempts = command.Attempts

	readback := "MATCHED"
	if command.State == enforcement.StateRolledBack || command.State == enforcement.StateFailed {
		readback = "MISMATCH"
	}
	report.Readback = readback
	expectedState := enforcement.StateSucceeded
	if failure == FailureCommandRejected {
		expectedState = enforcement.StateFailed
	}
	if failure == FailureReadbackMismatch {
		expectedState = enforcement.StateRolledBack
	}
	if command.State != expectedState {
		fail(Step{Name: "enforce", Status: "FAIL",
			Detail: fmt.Sprintf("state=%s want=%s error=%v", command.State, expectedState, processErr)})
		report.Status = "FAIL"
		report.Error = "unexpected action state"
		report.DurationMS = time.Since(started).Milliseconds()
		return report, nil
	}
	pass(Step{Name: "enforce", Status: "PASS",
		Detail: fmt.Sprintf("command=%s state=%s attempts=%d readback=%s",
			commandID, command.State, command.Attempts, readback)})

	if options.Persister != nil {
		err := options.Persister.Persist(ctx, PersistRecord{
			TenantID:     options.TenantID,
			RegionID:     options.RegionID,
			DeviceIDHash: violation.DeviceIDHash,
			Hostname:     demoHostname,
			IP:           demoIP,
			MAC:          demoMAC,
			ResultID:     violation.ResultID,
			CommandID:    commandID,
			ActionType:   string(enforcement.ActionBlock),
			Target:       demoBlockTarget,
			ActionState:  actionTableState(command.State),
			RuleVersion:  violation.RuleVersion,
			Reason:       enforcementReason(command.State),
			RequestedBy:  demoActor,
			OccurredAt:   now.UTC(),
		})
		if err != nil {
			fail(Step{Name: "persist", Status: "FAIL", Detail: err.Error()})
			report.Status = "FAIL"
			report.Error = "persist failed"
			report.DurationMS = time.Since(started).Milliseconds()
			return report, nil
		}
		pass(Step{Name: "persist", Status: "PASS", Detail: "device/action persisted"})
	}

	if err := postAudit(ctx, options, violation.DeviceIDHash, command.State); err != nil {
		fail(Step{Name: "audit-write", Status: "FAIL", Detail: err.Error()})
		report.Status = "FAIL"
		report.Error = "audit write failed"
		report.DurationMS = time.Since(started).Milliseconds()
		return report, nil
	}
	pass(Step{Name: "audit-write", Status: "PASS", Detail: "enforcement.block recorded"})

	visible, err := queryAudit(ctx, options, violation.DeviceIDHash)
	if err != nil {
		fail(Step{Name: "audit-query", Status: "FAIL", Detail: err.Error()})
		report.Status = "FAIL"
		report.Error = "audit query failed"
		report.DurationMS = time.Since(started).Milliseconds()
		return report, nil
	}
	report.AuditVisible = visible
	if !visible {
		fail(Step{Name: "audit-query", Status: "FAIL", Detail: "enforcement.block not visible"})
		report.Status = "FAIL"
		report.Error = "audit record not visible"
		report.DurationMS = time.Since(started).Milliseconds()
		return report, nil
	}
	pass(Step{Name: "audit-query", Status: "PASS", Detail: "enforcement.block visible"})

	report.Status = "PASS"
	report.DurationMS = time.Since(started).Milliseconds()
	return report, nil
}

type mismatchedReadback struct {
	*enforcement.Simulator
}

// Readback 模拟设备未真正生效：隐藏已下发的 DENY 项，触发回读不一致。
func (a *mismatchedReadback) Readback(ctx context.Context, deviceIDHash string) ([]enforcement.ACLEntry, error) {
	entries, err := a.Simulator.Readback(ctx, deviceIDHash)
	if err != nil {
		return nil, err
	}
	filtered := make([]enforcement.ACLEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.Action == "DENY" {
			continue
		}
		filtered = append(filtered, entry)
	}
	return filtered, nil
}

func actionTableState(state enforcement.State) string {
	switch state {
	case enforcement.StateSucceeded:
		return "EFFECTIVE"
	case enforcement.StateRolledBack:
		return "ROLLED_BACK"
	default:
		return "FAILED"
	}
}

func enforcementReason(state enforcement.State) string {
	if state == enforcement.StateSucceeded {
		return "readback matched"
	}
	return "readback mismatch; compensation applied"
}

func postAudit(ctx context.Context, options Options, deviceIDHash string, state enforcement.State) error {
	reason := enforcementReason(state)
	payload := map[string]any{
		"action":      "enforcement.block",
		"resource":    "device:" + deviceIDHash,
		"beforeState": "absent",
		"afterState":  state,
		"decision":    "ALLOW",
		"reason":      reason,
		"at":          options.Now().UTC().Format(time.RFC3339Nano),
	}
	return doJSON(ctx, options,
		http.MethodPost,
		options.ControlPlaneURL+"/api/v1/demo/audit",
		"ADMIN", demoActor, payload, nil)
}

func queryAudit(ctx context.Context, options Options, deviceIDHash string) (bool, error) {
	endpoint := options.ControlPlaneURL + "/api/v1/audit?" + url.Values{
		"action":   []string{"enforcement.block"},
		"resource": []string{"device:" + deviceIDHash},
		"page":     []string{"1"},
		"pageSize": []string{"20"},
	}.Encode()
	var response struct {
		Total   int `json:"total"`
		Records []struct {
			Action   string `json:"action"`
			Resource string `json:"resource"`
			Decision string `json:"decision"`
		} `json:"records"`
	}
	if err := doJSON(ctx, options, http.MethodGet, endpoint, "AUDITOR", demoActor+"-auditor", nil, &response); err != nil {
		return false, err
	}
	for _, record := range response.Records {
		if record.Action == "enforcement.block" &&
			record.Resource == "device:"+deviceIDHash &&
			record.Decision == "ALLOW" {
			return true, nil
		}
	}
	return false, nil
}

func doJSON(
	ctx context.Context,
	options Options,
	method, endpoint, roles, user string,
	payload any,
	out any,
) error {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Tenant-Id", options.TenantID)
	request.Header.Set("X-Region-Id", options.RegionID)
	request.Header.Set("X-Roles", roles)
	request.Header.Set("X-User-Id", user)
	traceID := options.TraceID
	if !observability.ValidTraceID(traceID) {
		traceID = observability.NewTraceID()
	}
	observability.InjectHTTP(request.Header, traceID)
	request.Header.Set("X-Request-Id", traceID)
	if method != http.MethodGet {
		request.Header.Set("Idempotency-Key", traceID+"-"+user)
	}
	response, err := options.HTTPClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("%s %s: status=%d body=%s", method, endpoint, response.StatusCode, string(data))
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}
