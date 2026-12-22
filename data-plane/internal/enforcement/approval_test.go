package enforcement

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestApprovalPolicyDefaults(t *testing.T) {
	policy := ApprovalPolicy{}.Normalize()
	if policy.ApprovalTTL != 24*time.Hour || policy.EffectiveWindow != 24*time.Hour {
		t.Fatalf("default windows = %v/%v", policy.ApprovalTTL, policy.EffectiveWindow)
	}
	if policy.RequiredApprovers != 2 || policy.RequiredFor(true) != 2 || policy.RequiredFor(false) != 1 {
		t.Fatalf("default approvers = %d/%d", policy.RequiredApprovers, policy.RequiredFor(true))
	}
	single := ApprovalPolicy{RequiredApprovers: 2, SingleOperatorMode: true}.Normalize()
	if single.RequiredFor(true) != 1 {
		t.Fatalf("single operator required approvers = %d, want 1", single.RequiredFor(true))
	}
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	meta := ApprovalMetadata(true, policy, now)
	if !meta.Required || meta.State != ApprovalPending || meta.RequiredApprovals != 2 ||
		!meta.ExpiresAt.Equal(now.Add(24*time.Hour)) || !meta.RequestedAt.Equal(now) {
		t.Fatalf("approval metadata = %+v", meta)
	}
	notRequired := ApprovalMetadata(false, policy, now)
	if notRequired.Required || notRequired.State != ApprovalNotRequired || notRequired.RequiredApprovals != 1 {
		t.Fatalf("not required metadata = %+v", notRequired)
	}
}

func TestCommandExecutableGate_STD_ENF_001_9(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name     string
		command  Command
		expected bool
	}{
		{name: "legacy not required", command: Command{State: StatePending, Approval: Approval{State: ApprovalNotRequired}}, expected: true},
		{name: "pending approval blocked", command: Command{State: StatePending, Approval: Approval{Required: true, State: ApprovalPending}}, expected: false},
		{name: "rejected blocked", command: Command{State: StatePending, Approval: Approval{Required: true, State: ApprovalRejected}}, expected: false},
		{name: "expired blocked", command: Command{State: StatePending, Approval: Approval{Required: true, State: ApprovalExpired}}, expected: false},
		{name: "approved before window", command: Command{State: StateApproved, Approval: Approval{Required: true, State: ApprovalApproved, EffectiveFrom: now.Add(time.Minute), EffectiveUntil: now.Add(time.Hour)}}, expected: false},
		{name: "approved inside window", command: Command{State: StateApproved, Approval: Approval{Required: true, State: ApprovalApproved, EffectiveFrom: now.Add(-time.Minute), EffectiveUntil: now.Add(time.Hour)}}, expected: true},
		{name: "approved after window", command: Command{State: StateApproved, Approval: Approval{Required: true, State: ApprovalApproved, EffectiveFrom: now.Add(-time.Hour), EffectiveUntil: now}}, expected: false},
		{name: "terminal blocked", command: Command{State: StateSucceeded, Approval: Approval{State: ApprovalNotRequired}}, expected: false},
	}
	for _, tc := range cases {
		if got := tc.command.Executable(now); got != tc.expected {
			t.Fatalf("%s: Executable=%t want %t", tc.name, got, tc.expected)
		}
	}
}

func TestOrchestratorBlocksUnapprovedAndExecutesApproved_STD_ENF_001_9(t *testing.T) {
	scope := CommandScope{TenantID: "11111111-1111-4111-8111-111111111111", RegionID: "22222222-2222-4222-8222-222222222222"}
	store := NewMemoryCommandStore()
	adapter := &countingResultAdapter{Simulator: NewSimulator()}
	orchestrator := NewOrchestrator(adapter, WithCommandStore(store),
		WithOrchestratorClock(func() time.Time { return time.Now().UTC() }))
	action := NormalizeAction(Action{
		TenantID: scope.TenantID, RegionID: scope.RegionID,
		DeviceIDHash: strings.Repeat("ab", 32), ActionType: ActionBlock,
		Target: "device", RuleVersion: "1",
	}, time.Now().UTC())
	pending, err := orchestrator.SubmitApproval(action, Approval{
		Required: true, State: ApprovalPending, RequiredApprovals: 2,
	})
	if err != nil {
		t.Fatalf("submit approval: %v", err)
	}
	if _, err := orchestrator.Process(t.Context(), action.CommandID); !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("pending process err = %v, want ErrApprovalRequired", err)
	}
	if adapter.applies != 0 {
		t.Fatalf("pending action executed: %d", adapter.applies)
	}
	now := time.Now().UTC()
	pending.State = StatePending
	pending.Approval.State = ApprovalApproved
	pending.Approval.EffectiveFrom = now.Add(-time.Minute)
	pending.Approval.EffectiveUntil = now.Add(time.Hour)
	store.Save(pending)
	command, err := orchestrator.Process(t.Context(), action.CommandID)
	if err != nil || command.State != StateSucceeded || adapter.applies != 1 {
		t.Fatalf("approved process command=%+v err=%v applies=%d", command, err, adapter.applies)
	}
}

func TestApprovalServiceValidationAndExpiryAudit_STD_ENF_001_9(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	store := &fakeApprovalStore{}
	audit := &memoryCommandAudit{}
	service := NewApprovalService(store, nil, audit, ApprovalPolicy{}, func() time.Time { return now })
	scope := CommandScope{TenantID: "11111111-1111-4111-8111-111111111111", RegionID: "22222222-2222-4222-8222-222222222222"}
	for name, request := range map[string]struct {
		actionID, actor string
		request         ApprovalRequest
	}{
		"blank action":      {"", "operator-a", ApprovalRequest{Approved: true, Note: "ok"}},
		"blank actor":       {"act-1", " ", ApprovalRequest{Approved: true, Note: "ok"}},
		"blank note":        {"act-1", "operator-a", ApprovalRequest{Approved: true, Note: " "}},
		"past validUntil":   {"act-1", "operator-a", ApprovalRequest{Approved: true, Note: "ok", ValidUntil: now.Add(-time.Second)}},
		"long changeTicket": {"act-1", "operator-a", ApprovalRequest{Approved: true, Note: "ok", ChangeTicket: strings.Repeat("x", 129)}},
	} {
		if _, err := service.Approve(t.Context(), scope, request.actionID, request.actor, request.request); !errors.Is(err, ErrApprovalInvalid) {
			t.Fatalf("%s: err=%v want ErrApprovalInvalid", name, err)
		}
	}
	if store.calls != 0 {
		t.Fatalf("invalid requests reached store: %d", store.calls)
	}
	if _, err := service.Approve(t.Context(), scope, "act-1", "operator-a",
		ApprovalRequest{Approved: true, Note: "ok", ValidUntil: now.Add(time.Hour)}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if len(audit.decisions) != 1 || audit.decisions[0].Approver != "operator-a" {
		t.Fatalf("decision audits = %+v", audit.decisions)
	}
	store.expired = []ExpiredAction{
		{Command: Command{Action: Action{CommandID: "cmd-expired"}}, Kind: "APPROVAL_EXPIRED"},
	}
	if _, err := service.Expire(t.Context(), scope); err != nil {
		t.Fatalf("expire: %v", err)
	}
	if len(audit.approvalExp) != 1 || audit.approvalExp[0] != "APPROVAL_EXPIRED" {
		t.Fatalf("expired audits = %+v", audit.approvalExp)
	}
}

func TestApprovalHandlerValidation_STD_SEC_001(t *testing.T) {
	service := NewApprovalService(&fakeApprovalStore{}, nil, nil, ApprovalPolicy{}, nil)
	handler := NewActionApprovalHandler(service)
	request := func(method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		for key, value := range headers {
			r.Header.Set(key, value)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	baseHeaders := map[string]string{
		"X-Tenant-Id": "11111111-1111-4111-8111-111111111111",
		"X-Region-Id": "22222222-2222-4222-8222-222222222222",
		"X-User-Id":   "operator-a",
		"X-Roles":     "OPERATOR",
	}
	if w := request("GET", "/api/v1/actions/act-1:approve", "", baseHeaders); w.Code != 405 {
		t.Fatalf("method status = %d", w.Code)
	}
	if w := request("POST", "/api/v1/actions/act-1:rollback", "{}", baseHeaders); w.Code != 404 {
		t.Fatalf("unknown suffix status = %d", w.Code)
	}
	if w := request("POST", "/api/v1/actions/act-1:approve", `{"approved":true,"note":"ok"}`,
		map[string]string{"X-Tenant-Id": "bad", "X-Region-Id": "bad", "X-User-Id": "a", "X-Roles": "OPERATOR"}); w.Code != 422 {
		t.Fatalf("invalid scope status = %d", w.Code)
	}
	if w := request("POST", "/api/v1/actions/act-1:approve", `{"approved":true,"note":"ok"}`,
		map[string]string{
			"X-Tenant-Id": baseHeaders["X-Tenant-Id"], "X-Region-Id": baseHeaders["X-Region-Id"],
			"X-User-Id": "viewer", "X-Roles": "VIEWER",
		}); w.Code != 403 {
		t.Fatalf("viewer status = %d", w.Code)
	}
	if w := request("POST", "/api/v1/actions/act-1:approve", `{"note":"ok"}`, baseHeaders); w.Code != 422 {
		t.Fatalf("missing approved status = %d", w.Code)
	}
	if w := request("POST", "/api/v1/actions/act-1:approve", `{"approved":true,"note":"ok","extra":1}`, baseHeaders); w.Code != 422 {
		t.Fatalf("unknown field status = %d", w.Code)
	}
	if w := request("POST", "/api/v1/actions/act-1:approve", `{"approved":true,"note":"ok","validUntil":"not-time"}`, baseHeaders); w.Code != 422 {
		t.Fatalf("bad validUntil status = %d", w.Code)
	}
	if w := request("POST", "/api/v1/actions/act-1:approve", `{"approved":true,"note":"ok"}`, baseHeaders); w.Code != 200 {
		t.Fatalf("ok status = %d body=%s", w.Code, w.Body.String())
	}
	store := service.store.(*fakeApprovalStore)
	store.err = ErrCommandNotFound
	if w := request("POST", "/api/v1/actions/act-1:approve", `{"approved":true,"note":"ok"}`, baseHeaders); w.Code != 404 {
		t.Fatalf("not found status = %d", w.Code)
	}
	store.err = ErrApprovalConflict
	if w := request("POST", "/api/v1/actions/act-1:approve", `{"approved":true,"note":"ok"}`, baseHeaders); w.Code != 409 {
		t.Fatalf("conflict status = %d", w.Code)
	}
}

type fakeApprovalStore struct {
	calls   int
	err     error
	expired []ExpiredAction
}

func (s *fakeApprovalStore) DecideApproval(
	_ context.Context, _ CommandScope, actionID, _ string,
	request ApprovalRequest, _ ApprovalPolicy, now time.Time,
) (Command, ApprovalDecision, error) {
	s.calls++
	if s.err != nil {
		return Command{}, ApprovalDecision{}, s.err
	}
	state := ApprovalPending
	if request.Approved {
		state = ApprovalApproved
	} else {
		state = ApprovalRejected
	}
	command := Command{
		Action: Action{
			CommandID: actionID, TenantID: "11111111-1111-4111-8111-111111111111",
			RegionID:     "22222222-2222-4222-8222-222222222222",
			DeviceIDHash: strings.Repeat("cd", 32), ActionType: ActionBlock,
			Target: "device", RuleVersion: "1", RequestedAt: now,
		},
		State: StatePending, CreatedAt: now, UpdatedAt: now,
		Approval: Approval{
			Required: true, State: state, RequiredApprovals: 1,
			ApprovedBy: "operator-a", ApprovedAt: now,
			EffectiveFrom: now, EffectiveUntil: now.Add(time.Hour),
		},
	}
	command.Approvals = []ApprovalRecord{{
		Approver: "operator-a", Decision: string(state), Note: request.Note,
		ChangeTicket: request.ChangeTicket, DecidedAt: now,
	}}
	return command, ApprovalDecision{
		Approver: "operator-a", Decision: string(state), Note: request.Note,
		ChangeTicket: request.ChangeTicket, DecidedAt: now,
	}, nil
}

func (s *fakeApprovalStore) ExpirePendingApprovals(
	_ context.Context, _ CommandScope, _ time.Time, _ int,
) ([]ExpiredAction, error) {
	return s.expired, s.err
}
