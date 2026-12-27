package admission

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/enforcement"
	"github.com/tcgp/data-plane/internal/regionaudit"
)

var testScope = Scope{
	TenantID: "11111111-1111-4111-8111-111111111111",
	RegionID: "22222222-2222-4222-8222-222222222222",
}

type memoryAudit struct {
	mu      sync.Mutex
	entries []regionaudit.Entry
}

func (m *memoryAudit) Append(_ context.Context, entry regionaudit.Entry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry.After = append([]byte(nil), entry.After...)
	m.entries = append(m.entries, entry)
	return nil
}

func (m *memoryAudit) list() []regionaudit.Entry {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]regionaudit.Entry(nil), m.entries...)
}

func (m *memoryAudit) count(action string) int {
	items := m.list()
	count := 0
	for _, entry := range items {
		if entry.Action == action {
			count++
		}
	}
	return count
}

type memoryAlerts struct {
	mu     sync.Mutex
	alerts []Alert
}

func (m *memoryAlerts) Raise(_ context.Context, alert Alert) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.alerts = append(m.alerts, alert)
	return nil
}

func (m *memoryAlerts) list() []Alert {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Alert(nil), m.alerts...)
}

func newTestService(t *testing.T, mutate ...func(*Options)) (*Service, *memoryAudit, *memoryAlerts) {
	t.Helper()
	audit := &memoryAudit{}
	alerts := &memoryAlerts{}
	options := Options{
		Scope: testScope, Mode: "simulator",
		AuthorizedVLAN: "100", QuarantineVLAN: "999", NASID: "nas-test",
		RadiusSecret: []byte("unit-test-admission-secret-0123456789"),
		Timeout:      150 * time.Millisecond, Attempts: 1,
		Audit: audit, Alerts: alerts,
	}
	for _, apply := range mutate {
		apply(&options)
	}
	service, err := NewService(options)
	if err != nil {
		t.Fatalf("new admission service: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- service.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		_ = service.Close()
		select {
		case <-done:
		case <-time.After(time.Second):
		}
	})
	return service, audit, alerts
}

func deviceHash(char string) string {
	return strings.Repeat(char, 64)
}

func admissionEvent(eventID string, method AccessMethod, device string) EventRequest {
	return EventRequest{EventID: eventID, Method: method, DeviceIDHash: device, NASID: "nas-test"}
}

func admissionAction(device string, actionType enforcement.ActionType, target string) enforcement.Action {
	return enforcement.Action{
		TenantID: testScope.TenantID, RegionID: testScope.RegionID, DeviceIDHash: device,
		ActionType: actionType, Target: target, RuleVersion: "1",
		RequestedAt: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC),
	}
}

func newAdmissionOrchestrator(
	t *testing.T, service *Service, maxAttempts int, now func() time.Time,
) (*enforcement.Orchestrator, *enforcement.MemoryCommandStore) {
	t.Helper()
	store := enforcement.NewMemoryCommandStore()
	options := []enforcement.OrchestratorOption{
		enforcement.WithCommandStore(store),
		enforcement.WithMaxAttempts(maxAttempts),
		enforcement.WithSleeper(func(context.Context, time.Duration) error { return nil }),
		enforcement.WithJitter(func(delay time.Duration) time.Duration { return delay }),
	}
	if now != nil {
		options = append(options, enforcement.WithOrchestratorClock(now))
	}
	return enforcement.NewOrchestrator(NewAdapter(service), options...), store
}

type testApprovalStore struct {
	store *enforcement.MemoryCommandStore
}

func (s *testApprovalStore) DecideApproval(
	_ context.Context, _ enforcement.CommandScope, actionID, approver string,
	request enforcement.ApprovalRequest, policy enforcement.ApprovalPolicy, now time.Time,
) (enforcement.Command, enforcement.ApprovalDecision, error) {
	command, ok := s.store.Get(actionID)
	if !ok {
		return enforcement.Command{}, enforcement.ApprovalDecision{}, errors.New("command not found")
	}
	decision := "APPROVED"
	if !request.Approved {
		decision = "REJECTED"
	}
	record := enforcement.ApprovalRecord{
		Approver: approver, Decision: decision, Note: request.Note,
		ChangeTicket: request.ChangeTicket, DecidedAt: now,
	}
	command.Approvals = append(command.Approvals, record)
	approvalDecision := enforcement.ApprovalDecision{
		Approver: approver, Decision: decision, Note: request.Note,
		ChangeTicket: request.ChangeTicket, DecidedAt: now,
	}
	if decision == "REJECTED" {
		command.State = enforcement.StateRejected
		command.Approval.State = enforcement.ApprovalRejected
	} else {
		approved := 0
		names := make([]string, 0, len(command.Approvals))
		for _, item := range command.Approvals {
			if item.Decision == "APPROVED" {
				approved++
				names = append(names, item.Approver)
			}
		}
		if approved >= command.Approval.RequiredApprovals {
			command.State = enforcement.StateApproved
			command.Approval.State = enforcement.ApprovalApproved
			command.Approval.ApprovedBy = strings.Join(names, ",")
			command.Approval.ApprovedAt = now
			command.Approval.EffectiveFrom = now
			until := now.Add(policy.Normalize().EffectiveWindow)
			if !request.ValidUntil.IsZero() && request.ValidUntil.Before(until) {
				until = request.ValidUntil
			}
			command.Approval.EffectiveUntil = until
		}
	}
	command.UpdatedAt = now
	s.store.Save(command)
	return command, approvalDecision, nil
}

func (s *testApprovalStore) ExpirePendingApprovals(
	context.Context, enforcement.CommandScope, time.Time, int,
) ([]enforcement.ExpiredAction, error) {
	return nil, nil
}

func TestAdmissionEventsSupportDot1XMabPortalAndIdempotency(t *testing.T) {
	service, audit, _ := newTestService(t)
	devices := map[AccessMethod]string{
		MethodDot1X: deviceHash("a"), MethodMAB: deviceHash("b"), MethodPortal: deviceHash("c"),
	}
	for method, device := range devices {
		request := admissionEvent("evt-"+string(method), method, device)
		result, err := service.IngestEvent(context.Background(), testScope, request)
		if err != nil {
			t.Fatalf("ingest %s: %v", method, err)
		}
		if !result.Accepted || result.Replayed || result.Session.State != StateAuthorized ||
			result.Session.VLAN != "100" || result.Session.Method != method || result.Session.SessionID == "" {
			t.Fatalf("event result=%+v", result)
		}
		replayed, err := service.IngestEvent(context.Background(), testScope, request)
		if err != nil || !replayed.Replayed || replayed.Session.SessionID != result.Session.SessionID {
			t.Fatalf("replayed=%+v err=%v", replayed, err)
		}
	}
	if audit.count("admission.event") != 3 {
		t.Fatalf("audit event count=%d want 3", audit.count("admission.event"))
	}
	for _, entry := range audit.list() {
		text := string(entry.After)
		for _, forbidden := range []string{"192.0.2", "hostname", "00:11", "\"mac\""} {
			if strings.Contains(text, forbidden) {
				t.Fatalf("audit leaked %q: %s", forbidden, text)
			}
		}
		if entry.Result != "SUCCESS" {
			t.Fatalf("audit result=%s", entry.Result)
		}
	}
	status := service.Status()
	if status.ActiveSessions != 3 || status.Mode != "simulator" || status.AuthorizedVLAN != "100" {
		t.Fatalf("status=%+v", status)
	}

	wrongScope := Scope{TenantID: "44444444-4444-4444-8444-444444444444", RegionID: testScope.RegionID}
	if _, err := service.IngestEvent(context.Background(), wrongScope, admissionEvent("evt-wrong", MethodMAB, deviceHash("d"))); !errors.Is(err, ErrForbidden) {
		t.Fatalf("scope mismatch error=%v want ErrForbidden", err)
	}
	if audit.count("admission.access") != 1 {
		t.Fatalf("access audit count=%d want 1", audit.count("admission.access"))
	}
	if _, err := service.IngestEvent(context.Background(), testScope, admissionEvent("evt-bad-method", AccessMethod("LDAP"), deviceHash("d"))); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad method error=%v want ErrInvalid", err)
	}
	if _, err := service.IngestEvent(context.Background(), testScope, admissionEvent("evt-bad-hash", MethodMAB, "not-a-hash")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad hash error=%v want ErrInvalid", err)
	}
}

func TestAdmissionAuthFailureRaisesAlertAuditAndReject(t *testing.T) {
	service, audit, alerts := newTestService(t)
	device := deviceHash("d")
	service.nac.(*NACSimulator).InjectFault(device, simFaultAuthFailed, 1)
	result, err := service.IngestEvent(context.Background(), testScope, admissionEvent("evt-fail", MethodDot1X, device))
	if err != nil {
		t.Fatalf("ingest rejected event should return result: %v", err)
	}
	if result.Accepted || result.Session.State != StateRejected || !strings.Contains(result.Reason, "auth") {
		t.Fatalf("rejected result=%+v", result)
	}
	if audit.count("admission.event") != 1 || audit.list()[0].Result != "DENIED" {
		t.Fatalf("audit entries=%+v", audit.list())
	}
	if len(alerts.list()) != 1 || alerts.list()[0].Code != "ADMISSION_AUTH_FAILED" ||
		alerts.list()[0].Severity != "HIGH" {
		t.Fatalf("alerts=%+v", alerts.list())
	}
	lease, err := service.dhcp.Readback(testScope, device)
	if err != nil || !lease.Blocked {
		t.Fatalf("rejected session dhcp lease=%+v err=%v", lease, err)
	}

	accepted, err := service.IngestEvent(context.Background(), testScope, admissionEvent("evt-ok", MethodDot1X, device))
	if err != nil || !accepted.Accepted || accepted.Session.State != StateAuthorized || accepted.Session.VLAN != "100" {
		t.Fatalf("accepted after clear fault=%+v err=%v", accepted, err)
	}
	lease, _ = service.dhcp.Readback(testScope, device)
	if lease.Blocked {
		t.Fatalf("accepted session should unblock dhcp: %+v", lease)
	}
}

func TestAdmissionApprovalEffectiveWindowAndIdempotency(t *testing.T) {
	service, audit, _ := newTestService(t)
	now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	current := now
	clock := func() time.Time { return current }
	device := deviceHash("e")
	if _, err := service.IngestEvent(context.Background(), testScope, admissionEvent("evt-e", MethodDot1X, device)); err != nil {
		t.Fatalf("ingest: %v", err)
	}
	client, err := NewDHCPClient(testScope, device, service.dhcp.Addr())
	if err != nil {
		t.Fatalf("dhcp client: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	if _, err := client.Acquire(context.Background()); err != nil {
		t.Fatalf("dhcp acquire: %v", err)
	}

	orchestrator, store := newAdmissionOrchestrator(t, service, 2, clock)
	policy := enforcement.ApprovalPolicy{
		ApprovalTTL: time.Hour, EffectiveWindow: time.Hour, RequiredApprovers: 2,
	}
	approvals := enforcement.NewApprovalService(&testApprovalStore{store: store}, orchestrator, nil, policy, clock)
	action := admissionAction(device, enforcement.ActionQuarantine, "")
	action.CommandID = enforcement.CommandID(device, action.ActionType, action.Target, action.RuleVersion)
	scope := enforcement.CommandScope{TenantID: testScope.TenantID, RegionID: testScope.RegionID}
	pending, err := orchestrator.SubmitApproval(action, enforcement.ApprovalMetadata(true, policy, now))
	if err != nil || pending.State != enforcement.StatePending || pending.Approval.State != enforcement.ApprovalPending {
		t.Fatalf("pending=%+v err=%v", pending, err)
	}
	if _, err := orchestrator.ProcessInScope(context.Background(), scope, action.CommandID); !errors.Is(err, enforcement.ErrApprovalRequired) {
		t.Fatalf("unapproved process error=%v want ErrApprovalRequired", err)
	}
	view, _ := service.GetSession(context.Background(), testScope, device)
	if view.State != StateAuthorized || view.VLAN != "100" {
		t.Fatalf("unapproved action changed session: %+v", view)
	}
	if _, err := approvals.Approve(context.Background(), scope, action.CommandID, "operator-a",
		enforcement.ApprovalRequest{Approved: true, Note: "同意隔离"}); err != nil {
		t.Fatalf("approve first: %v", err)
	}
	if _, err := orchestrator.ProcessInScope(context.Background(), scope, action.CommandID); !errors.Is(err, enforcement.ErrApprovalRequired) {
		t.Fatalf("single approval process error=%v want ErrApprovalRequired", err)
	}
	approved, err := approvals.Approve(context.Background(), scope, action.CommandID, "operator-b",
		enforcement.ApprovalRequest{Approved: true, Note: "复核通过"})
	if err != nil || approved.State != enforcement.StateApproved || approved.Approval.State != enforcement.ApprovalApproved {
		t.Fatalf("approved command=%+v err=%v", approved, err)
	}
	current = now.Add(2 * time.Hour) // 超出效期窗口，不可执行
	if _, err := orchestrator.ProcessInScope(context.Background(), scope, action.CommandID); !errors.Is(err, enforcement.ErrApprovalRequired) {
		t.Fatalf("expired window process error=%v want ErrApprovalRequired", err)
	}
	view, _ = service.GetSession(context.Background(), testScope, device)
	if view.State != StateAuthorized || view.VLAN != "100" {
		t.Fatalf("expired window changed session: %+v", view)
	}
	current = now.Add(10 * time.Minute) // 回到生效窗口内
	processed, err := orchestrator.ProcessInScope(context.Background(), scope, action.CommandID)
	if err != nil || processed.State != enforcement.StateSucceeded {
		t.Fatalf("processed=%+v err=%v", processed, err)
	}
	view, err = service.GetSession(context.Background(), testScope, device)
	if err != nil || view.State != StateQuarantined || view.VLAN != "999" {
		t.Fatalf("quarantined session=%+v err=%v", view, err)
	}
	entries, err := NewAdapter(service).Readback(context.Background(), device)
	if err != nil || len(entries) != 1 || entries[0].Action != "VLAN" || entries[0].Value != "999" {
		t.Fatalf("readback entries=%+v err=%v", entries, err)
	}
	forced, err := client.WaitForForceRenew(context.Background(), 400*time.Millisecond)
	if err != nil || !forced {
		t.Fatalf("dhcp force renew observed=%v err=%v", forced, err)
	}
	if audit.count("admission.enforce") != 1 {
		t.Fatalf("enforce audit count=%d want 1", audit.count("admission.enforce"))
	}
	// 幂等：重复提交/处理同一命令不重复下发。
	if _, err := orchestrator.SubmitApproval(action, enforcement.ApprovalMetadata(true, policy, now)); err != nil {
		t.Fatalf("resubmit: %v", err)
	}
	again, err := orchestrator.ProcessInScope(context.Background(), scope, action.CommandID)
	if err != nil || again.State != enforcement.StateSucceeded {
		t.Fatalf("idempotent process=%+v err=%v", again, err)
	}
	if audit.count("admission.enforce") != 1 {
		t.Fatalf("idempotent enforce audit count=%d want 1", audit.count("admission.enforce"))
	}
	stats := service.Status()
	if stats.RadiusCoA.Acks == 0 {
		t.Fatalf("expected radius coa ack: %+v", stats)
	}
}

func TestAdmissionReadbackMismatchTriggersCompensationAndAlert(t *testing.T) {
	service, audit, _ := newTestService(t)
	device := deviceHash("f")
	if _, err := service.IngestEvent(context.Background(), testScope, admissionEvent("evt-f", MethodMAB, device)); err != nil {
		t.Fatalf("ingest: %v", err)
	}
	orchestrator, _ := newAdmissionOrchestrator(t, service, 2, nil)
	action := admissionAction(device, enforcement.ActionQuarantine, "")
	action.CommandID = enforcement.CommandID(device, action.ActionType, action.Target, action.RuleVersion)
	if _, err := orchestrator.Submit(action); err != nil {
		t.Fatalf("submit: %v", err)
	}
	service.nac.(*NACSimulator).SetReadbackDrift(device, true)
	command, err := orchestrator.Process(context.Background(), action.CommandID)
	if err != nil || command.State != enforcement.StateRolledBack {
		t.Fatalf("mismatch command=%+v err=%v want ROLLED_BACK", command, err)
	}
	view, _ := service.GetSession(context.Background(), testScope, device)
	if view.State != StateAuthorized || view.VLAN != "100" {
		t.Fatalf("compensated session=%+v want authorized 100", view)
	}
	entries, _ := NewAdapter(service).Readback(context.Background(), device)
	if len(entries) != 0 {
		t.Fatalf("compensated readback=%+v want empty", entries)
	}
	if audit.count("admission.rollback") != 1 || audit.list()[len(audit.list())-1].Result != "SUCCESS" {
		t.Fatalf("rollback audit=%+v", audit.list())
	}
	alerts := orchestrator.Alerts()
	found := false
	for _, alert := range alerts {
		if alert.Kind == enforcement.AlertRolledBack {
			found = true
		}
	}
	if !found {
		t.Fatalf("orchestrator alerts=%+v want rolled back alert", alerts)
	}
}

func TestAdmissionApplyFailureCompensatesAndAlerts(t *testing.T) {
	// 部分失败（CoA 断开成功、DHCP 强制失败）后补偿成功恢复授权 VLAN。
	service, audit, alerts := newTestService(t)
	device := deviceHash("1")
	if _, err := service.IngestEvent(context.Background(), testScope, admissionEvent("evt-1", MethodDot1X, device)); err != nil {
		t.Fatalf("ingest: %v", err)
	}
	service.dhcp.SetFaultPlan(DHCPFaultReject)
	orchestrator, _ := newAdmissionOrchestrator(t, service, 1, nil)
	action := admissionAction(device, enforcement.ActionBlock, "192.0.2.40/32")
	action.CommandID = enforcement.CommandID(device, action.ActionType, action.Target, action.RuleVersion)
	if _, err := orchestrator.Submit(action); err != nil {
		t.Fatalf("submit: %v", err)
	}
	command, err := orchestrator.Process(context.Background(), action.CommandID)
	if err == nil || command.State != enforcement.StateFailed {
		t.Fatalf("apply failure command=%+v err=%v want FAILED", command, err)
	}
	view, _ := service.GetSession(context.Background(), testScope, device)
	if view.State != StateAuthorized || view.VLAN != "100" || view.DHCPLease.Blocked {
		t.Fatalf("compensated session=%+v want authorized", view)
	}
	if audit.count("admission.compensation") != 1 {
		t.Fatalf("compensation audit count=%d want 1", audit.count("admission.compensation"))
	}
	foundFailed := false
	for _, alert := range alerts.list() {
		if alert.Code == "ADMISSION_ENFORCE_FAILED" && alert.Severity == "HIGH" {
			foundFailed = true
		}
	}
	if !foundFailed {
		t.Fatalf("alerts=%+v want ADMISSION_ENFORCE_FAILED", alerts.list())
	}

	// 补偿失败：CoA 断开成功、DHCP 失败且补偿 CoA 被 NAK，应产生 CRITICAL 告警。
	service2, audit2, alerts2 := newTestService(t)
	device2 := deviceHash("2")
	if _, err := service2.IngestEvent(context.Background(), testScope, admissionEvent("evt-2", MethodPortal, device2)); err != nil {
		t.Fatalf("ingest: %v", err)
	}
	service2.coaServer.SetFaultPlan(CoAFaultNone, CoAFaultNAK)
	service2.dhcp.SetFaultPlan(DHCPFaultReject)
	orchestrator2, _ := newAdmissionOrchestrator(t, service2, 1, nil)
	action2 := admissionAction(device2, enforcement.ActionBlock, "192.0.2.41/32")
	action2.CommandID = enforcement.CommandID(device2, action2.ActionType, action2.Target, action2.RuleVersion)
	if _, err := orchestrator2.Submit(action2); err != nil {
		t.Fatalf("submit: %v", err)
	}
	command2, err := orchestrator2.Process(context.Background(), action2.CommandID)
	if err == nil || command2.State != enforcement.StateFailed {
		t.Fatalf("compensation failure command=%+v err=%v want FAILED", command2, err)
	}
	compFailed := false
	enforceFailed := false
	for _, alert := range alerts2.list() {
		if alert.Code == "ADMISSION_COMPENSATION_FAILED" && alert.Severity == "CRITICAL" {
			compFailed = true
		}
		if alert.Code == "ADMISSION_ENFORCE_FAILED" && alert.Severity == "HIGH" {
			enforceFailed = true
		}
	}
	if !compFailed || !enforceFailed {
		t.Fatalf("alerts=%+v want compensation+enforce alerts", alerts2.list())
	}
	compFailureAudit := false
	for _, entry := range audit2.list() {
		if entry.Action == "admission.compensation" && entry.Result == "FAILURE" {
			compFailureAudit = true
		}
	}
	if !compFailureAudit {
		t.Fatalf("audit=%+v want compensation failure", audit2.list())
	}
	// 清除故障后恢复路径应成功回到授权 VLAN。
	service2.coaServer.ClearFaults()
	service2.dhcp.ClearFaults()
	restored, err := service2.Restore(context.Background(), testScope, device2)
	if err != nil || !restored.Restored || restored.Session.State != StateAuthorized ||
		restored.Session.VLAN != "100" || restored.Session.DHCPLease.Blocked {
		t.Fatalf("restore after fault clear=%+v err=%v", restored, err)
	}
}

func TestAdmissionRestoreFailureAndSuccess(t *testing.T) {
	service, audit, alerts := newTestService(t)
	device := deviceHash("3")
	if _, err := service.IngestEvent(context.Background(), testScope, admissionEvent("evt-3", MethodDot1X, device)); err != nil {
		t.Fatalf("ingest: %v", err)
	}
	action := admissionAction(device, enforcement.ActionQuarantine, "")
	action.CommandID = enforcement.CommandID(device, action.ActionType, action.Target, action.RuleVersion)
	adapter := NewAdapter(service)
	if _, err := adapter.Apply(context.Background(), action); err != nil {
		t.Fatalf("apply quarantine: %v", err)
	}
	view, _ := service.GetSession(context.Background(), testScope, device)
	if view.State != StateQuarantined || view.VLAN != "999" {
		t.Fatalf("quarantined=%+v", view)
	}

	service.coaServer.SetFault(CoAFaultNAK)
	if _, err := service.Restore(context.Background(), testScope, device); err == nil {
		t.Fatal("restore under coa nak should fail")
	}
	view, _ = service.GetSession(context.Background(), testScope, device)
	if view.State != StateQuarantined || view.VLAN != "999" {
		t.Fatalf("after failed restore session=%+v want quarantined", view)
	}
	foundRestoreFailed := false
	for _, alert := range alerts.list() {
		if alert.Code == "ADMISSION_RESTORE_FAILED" && alert.Severity == "HIGH" {
			foundRestoreFailed = true
		}
	}
	if !foundRestoreFailed {
		t.Fatalf("alerts=%+v want ADMISSION_RESTORE_FAILED", alerts.list())
	}
	restoreFailureAudit := false
	for _, entry := range audit.list() {
		if entry.Action == "admission.restore" && entry.Result == "FAILURE" {
			restoreFailureAudit = true
		}
	}
	if !restoreFailureAudit {
		t.Fatalf("audit=%+v want restore failure", audit.list())
	}

	service.coaServer.ClearFaults()
	restored, err := service.Restore(context.Background(), testScope, device)
	if err != nil || !restored.Restored || !restored.Changed ||
		restored.Session.State != StateAuthorized || restored.Session.VLAN != "100" {
		t.Fatalf("restored=%+v err=%v", restored, err)
	}
	entries, err := adapter.Readback(context.Background(), device)
	if err != nil || len(entries) != 0 {
		t.Fatalf("readback after restore=%+v err=%v", entries, err)
	}
	again, err := service.Restore(context.Background(), testScope, device)
	if err != nil || !again.Restored || again.Changed {
		t.Fatalf("idempotent restore=%+v err=%v", again, err)
	}
	if audit.count("admission.restore") != 3 {
		t.Fatalf("restore audit count=%d want 3", audit.count("admission.restore"))
	}
}

func TestAdmissionApplyRequiresSessionAndMatchingScope(t *testing.T) {
	service, audit, alerts := newTestService(t)
	adapter := NewAdapter(service)
	unknown := admissionAction(deviceHash("4"), enforcement.ActionQuarantine, "")
	unknown.CommandID = enforcement.CommandID(unknown.DeviceIDHash, unknown.ActionType, unknown.Target, unknown.RuleVersion)
	if _, err := adapter.Apply(context.Background(), unknown); err == nil {
		t.Fatal("apply without admission session should fail")
	}
	if audit.count("admission.enforce") != 1 || audit.list()[0].Result != "FAILURE" {
		t.Fatalf("audit=%+v", audit.list())
	}
	if len(alerts.list()) == 0 || alerts.list()[0].Code != "ADMISSION_ENFORCE_FAILED" {
		t.Fatalf("alerts=%+v", alerts.list())
	}
	scoped := admissionAction(deviceHash("5"), enforcement.ActionQuarantine, "")
	scoped.TenantID = "44444444-4444-4444-8444-444444444444"
	scoped.CommandID = enforcement.CommandID(scoped.DeviceIDHash, scoped.ActionType, scoped.Target, scoped.RuleVersion)
	if _, err := adapter.Apply(context.Background(), scoped); !errors.Is(err, enforcement.ErrCommandRejected) {
		t.Fatalf("scope mismatch error=%v want ErrCommandRejected", err)
	}
}

// G2-19 / FR-ENF-01：准入适配器不宣称支持 RATE_LIMIT，必须返回显式 UNSUPPORTED，
// 不伪成功、不落权宜快照、不改写会话。
func TestAdmissionRejectsRateLimitAsUnsupported_G2_19(t *testing.T) {
	service, audit, alerts := newTestService(t)
	device := deviceHash("7")
	if _, err := service.IngestEvent(context.Background(), testScope, admissionEvent("evt-7", MethodDot1X, device)); err != nil {
		t.Fatalf("ingest: %v", err)
	}
	before, err := service.GetSession(context.Background(), testScope, device)
	if err != nil {
		t.Fatalf("session before: %v", err)
	}
	action := admissionAction(device, enforcement.ActionRateLimit, "100")
	action.CommandID = enforcement.CommandID(device, action.ActionType, action.Target, action.RuleVersion)

	result, err := NewAdapter(service).Apply(context.Background(), action)
	if !errors.Is(err, enforcement.ErrUnsupported) {
		t.Fatalf("rate limit error=%v want ErrUnsupported", err)
	}
	if result.Status != enforcement.StatusUnsupported ||
		result.ErrorKind != enforcement.ErrorKindUnsupported {
		t.Fatalf("rate limit result=%+v want UNSUPPORTED", result)
	}
	if audit.count("admission.enforce") != 0 || len(alerts.list()) != 0 {
		t.Fatalf("rate limit side effects: audit=%+v alerts=%+v", audit.list(), alerts.list())
	}
	after, err := service.GetSession(context.Background(), testScope, device)
	if err != nil || after.State != before.State || after.VLAN != before.VLAN {
		t.Fatalf("rate limit changed session: before=%+v after=%+v err=%v", before, after, err)
	}
}

func TestAdmissionAuditEntriesContainNoPlaintext(t *testing.T) {
	service, audit, _ := newTestService(t)
	device := deviceHash("6")
	if _, err := service.IngestEvent(context.Background(), testScope, admissionEvent("evt-6", MethodMAB, device)); err != nil {
		t.Fatalf("ingest: %v", err)
	}
	action := admissionAction(device, enforcement.ActionBlock, "192.0.2.40/32")
	action.CommandID = enforcement.CommandID(device, action.ActionType, action.Target, action.RuleVersion)
	if _, err := NewAdapter(service).Apply(context.Background(), action); err != nil {
		t.Fatalf("apply: %v", err)
	}
	for _, entry := range audit.list() {
		var payload map[string]any
		if err := json.Unmarshal(entry.After, &payload); err != nil {
			t.Fatalf("audit after json: %v", err)
		}
		text := string(entry.After)
		for _, forbidden := range []string{"192.0.2.40", "hostname", "00:11", "\"mac\""} {
			if strings.Contains(text, forbidden) {
				t.Fatalf("audit entry %s leaked %q: %s", entry.Action, forbidden, text)
			}
		}
	}
}
