package alerting

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTransitionStateMachine_STD_ENF_001_12(t *testing.T) {
	valid := []struct {
		from   State
		action Action
		to     State
		event  EventType
	}{
		{StateNew, ActionAck, StateAcknowledged, EventAcknowledged},
		{StateNew, ActionEscalate, StateEscalated, EventEscalated},
		{StateNew, ActionResolve, StateResolved, EventResolved},
		{StateAcknowledged, ActionEscalate, StateEscalated, EventEscalated},
		{StateAcknowledged, ActionResolve, StateResolved, EventResolved},
		{StateEscalated, ActionResolve, StateResolved, EventResolved},
		{StateResolved, ActionClose, StateClosed, EventClosed},
	}
	for _, tc := range valid {
		to, event, err := TransitionState(tc.from, tc.action)
		if err != nil || to != tc.to || event != tc.event {
			t.Fatalf("%s + %s = %s/%s err=%v, want %s/%s",
				tc.from, tc.action, to, event, err, tc.to, tc.event)
		}
	}
	invalid := []struct {
		from   State
		action Action
	}{
		{StateNew, ActionClose},
		{StateAcknowledged, ActionAck},
		{StateAcknowledged, ActionClose},
		{StateEscalated, ActionAck},
		{StateEscalated, ActionEscalate},
		{StateResolved, ActionAck},
		{StateResolved, ActionResolve},
		{StateResolved, ActionEscalate},
		{StateClosed, ActionAck},
		{StateClosed, ActionResolve},
		{StateClosed, ActionClose},
		{StateClosed, Action("unknown")},
	}
	for _, tc := range invalid {
		if _, _, err := TransitionState(tc.from, tc.action); !errors.Is(err, ErrInvalidTransition) {
			t.Fatalf("%s + %s err=%v want ErrInvalidTransition", tc.from, tc.action, err)
		}
	}
	for raw, expected := range map[string]Action{
		"ack": ActionAck, "ESCALATE": ActionEscalate, " resolve ": ActionResolve, "close": ActionClose,
	} {
		parsed, ok := ParseAction(raw)
		if !ok || parsed != expected {
			t.Fatalf("ParseAction(%q)=%v,%v", raw, parsed, ok)
		}
	}
	if _, ok := ParseAction("delete"); ok {
		t.Fatal("unknown action accepted")
	}
}

func TestAlertInputAndPolicyValidation(t *testing.T) {
	valid := AlertInput{
		Source: SourceEnforcement, Kind: "EXECUTION_FAILED", Level: LevelHigh,
		Title: "处置失败", Message: "command failed", DedupKey: "enforcement:cmd-1",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid input rejected: %v", err)
	}
	invalid := []AlertInput{
		{Source: "UNKNOWN", Kind: "K", Level: LevelHigh, Title: "t", Message: "m", DedupKey: "k"},
		{Source: SourceEnforcement, Kind: "", Level: LevelHigh, Title: "t", Message: "m", DedupKey: "k"},
		{Source: SourceEnforcement, Kind: "K", Level: "FATAL", Title: "t", Message: "m", DedupKey: "k"},
		{Source: SourceEnforcement, Kind: "K", Level: LevelHigh, Title: "", Message: "m", DedupKey: "k"},
		{Source: SourceEnforcement, Kind: "K", Level: LevelHigh, Title: "t", Message: "", DedupKey: "k"},
		{Source: SourceEnforcement, Kind: "K", Level: LevelHigh, Title: "t", Message: "m", DedupKey: ""},
		{Source: SourceEnforcement, Kind: "K", Level: LevelHigh, Title: "t", Message: "m", DedupKey: "k", DeviceIDHash: "bad"},
		{Source: SourceEnforcement, Kind: "K", Level: LevelHigh, Title: "t", Message: "m", DedupKey: "k", AlertID: strings.Repeat("x", 129)},
	}
	for index, input := range invalid {
		if err := input.Validate(); !errors.Is(err, ErrInvalidAlert) {
			t.Fatalf("invalid case %d err=%v", index, err)
		}
	}
	escalation := EscalationPolicy{}.Normalize()
	if escalation.Thresholds[LevelHigh] != 15*time.Minute || escalation.Thresholds[LevelCritical] != 5*time.Minute {
		t.Fatalf("default escalation thresholds=%v", escalation.Thresholds)
	}
	if escalation.SecondThresholds[LevelHigh] != 30*time.Minute ||
		escalation.SecondThresholds[LevelCritical] != 15*time.Minute {
		t.Fatalf("default second thresholds=%v", escalation.SecondThresholds)
	}
	if escalation.Targets[LevelHigh] != "region-owner" ||
		escalation.SecondTargets[LevelHigh] != "center-duty" {
		t.Fatalf("default targets=%v/%v", escalation.Targets, escalation.SecondTargets)
	}
	custom := EscalationPolicy{
		Thresholds:       map[Level]time.Duration{LevelHigh: 10 * time.Minute},
		SecondThresholds: map[Level]time.Duration{LevelHigh: 25 * time.Minute},
		Targets:          map[Level]string{LevelHigh: "区域值班主管"},
		SecondTargets:    map[Level]string{LevelHigh: "中心值班主管"},
	}.Normalize()
	if custom.Thresholds[LevelHigh] != 10*time.Minute ||
		custom.SecondThresholds[LevelHigh] != 25*time.Minute ||
		custom.Targets[LevelHigh] != "区域值班主管" ||
		custom.SecondTargets[LevelHigh] != "中心值班主管" {
		t.Fatalf("custom escalation policy=%+v", custom)
	}
	derived := EscalationPolicy{Thresholds: map[Level]time.Duration{LevelHigh: 8 * time.Minute}}.Normalize()
	if derived.SecondThresholds[LevelHigh] != 16*time.Minute {
		t.Fatalf("derived second threshold=%v", derived.SecondThresholds)
	}
	firstTargets, secondTargets, err := ParseEscalationTargets("HIGH=region-duty,center-duty;CRITICAL=region-crit,center-crit")
	if err != nil || firstTargets[LevelHigh] != "region-duty" ||
		secondTargets[LevelHigh] != "center-duty" ||
		firstTargets[LevelCritical] != "region-crit" ||
		secondTargets[LevelCritical] != "center-crit" {
		t.Fatalf("parse escalation targets=%v/%v err=%v", firstTargets, secondTargets, err)
	}
	for _, invalidTargets := range []string{
		"HIGH=only-one",
		"FATAL=a,b",
		"HIGH=a,b;HIGH=c,d",
		"HIGH=,b",
		"badentry",
	} {
		if _, _, err := ParseEscalationTargets(invalidTargets); err == nil {
			t.Fatalf("invalid escalation targets accepted: %q", invalidTargets)
		}
	}
	policy := NotificationPolicy{}.Normalize()
	if policy.MaxAttempts != 3 || policy.Backoff(1) != time.Second || policy.Backoff(2) != 2*time.Second {
		t.Fatalf("notification policy=%+v backoff2=%v", policy, policy.Backoff(2))
	}
	if got := (NotificationPolicy{MaxAttempts: 3, BaseBackoff: time.Second, MaxBackoff: 2 * time.Second}).Backoff(5); got != 2*time.Second {
		t.Fatalf("backoff cap=%v", got)
	}
}

func TestWebhookAdapter_STD_ENF_001_12(t *testing.T) {
	var gotPath, gotKey string
	var gotBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("Idempotency-Key")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	adapter := NewWebhookAdapter(server.URL+"/notify", time.Second)
	notification := Notification{
		ID: "notification-1", AlertID: "alt-1", EventType: EventCreated,
		AlertLevel: LevelHigh, AlertState: StateNew, AlertTitle: "title",
		Payload: []byte(`{"alert_id":"alt-1"}`),
	}
	if err := adapter.Send(context.Background(), notification); err != nil {
		t.Fatalf("webhook send: %v", err)
	}
	if gotPath != "/notify" || gotKey != "notification-1" || string(gotBody) != `{"alert_id":"alt-1"}` {
		t.Fatalf("webhook request path=%s key=%s body=%s", gotPath, gotKey, gotBody)
	}
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer failing.Close()
	if err := NewWebhookAdapter(failing.URL, time.Second).Send(context.Background(), notification); err == nil ||
		!strings.Contains(err.Error(), "500") {
		t.Fatalf("failing webhook err=%v", err)
	}
	if err := (&WebhookAdapter{}).Send(context.Background(), notification); err == nil {
		t.Fatal("empty webhook url accepted")
	}
}

func TestMaintenanceWindowParseAndMatch_STD_SEC_001(t *testing.T) {
	raw := `[{"name":"CHG-2026-001 区域维护","startsAt":"2026-12-23T00:00:00Z",` +
		`"endsAt":"2026-12-23T02:00:00Z","sources":["capacity"],"levels":["high"],` +
		`"kinds":["ingest_dead_letter"],"note":"变更窗口"}]`
	windows, err := ParseMaintenanceWindows(raw)
	if err != nil || len(windows) != 1 {
		t.Fatalf("parse maintenance windows=%+v err=%v", windows, err)
	}
	window := windows[0]
	now := time.Date(2026, 12, 23, 1, 0, 0, 0, time.UTC)
	if !window.ActiveAt(now) {
		t.Fatal("expected active maintenance window")
	}
	if window.ActiveAt(window.EndsAt) || window.ActiveAt(window.StartsAt.Add(-time.Second)) {
		t.Fatal("maintenance window must be half-open [startsAt, endsAt)")
	}
	if !window.Matches(SourceCapacity, "INGEST_DEAD_LETTER", LevelHigh) {
		t.Fatal("expected maintenance window match")
	}
	if window.Matches(SourceEnforcement, "INGEST_DEAD_LETTER", LevelHigh) ||
		window.Matches(SourceCapacity, "INGEST_DEAD_LETTER", LevelCritical) ||
		window.Matches(SourceCapacity, "INGEST_BACKPRESSURE", LevelHigh) {
		t.Fatal("maintenance window filter did not narrow match")
	}
	if windows, err := ParseMaintenanceWindows("  "); err != nil || len(windows) != 0 {
		t.Fatalf("empty maintenance windows=%+v err=%v", windows, err)
	}
	for _, invalid := range []string{
		`not-json`,
		`[{"name":"x","startsAt":"2026-12-23T02:00:00Z","endsAt":"2026-12-23T01:00:00Z"}]`,
		`[{"name":"","startsAt":"2026-12-23T01:00:00Z","endsAt":"2026-12-23T02:00:00Z"}]`,
		`[{"name":"x","startsAt":"2026-12-23T01:00:00Z","endsAt":"2026-12-23T02:00:00Z","sources":["BAD"]}]`,
		`[{"name":"x","startsAt":"2026-12-23T01:00:00Z","endsAt":"2026-12-23T02:00:00Z","unknown":true}]`,
		`[{"name":"x","startsAt":"2026-12-23T01:00:00Z","endsAt":"2026-12-23T02:00:00Z"}] trailing`,
	} {
		if _, err := ParseMaintenanceWindows(invalid); err == nil {
			t.Fatalf("invalid maintenance windows accepted: %s", invalid)
		}
	}
}

func TestWebhookAdapterSignsWhenSecretConfigured_STD_SEC_001(t *testing.T) {
	var gotTimestamp, gotSignature string
	var gotBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTimestamp = r.Header.Get("X-TCGP-Timestamp")
		gotSignature = r.Header.Get("X-TCGP-Signature")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	adapter := NewWebhookAdapter(server.URL, time.Second)
	adapter.Secret = []byte("local-test-webhook-secret")
	payload := []byte(`{"alert_id":"alt-sign"}`)
	if err := adapter.Send(context.Background(), Notification{ID: "notification-sign", Payload: payload}); err != nil {
		t.Fatalf("signed webhook send: %v", err)
	}
	if gotTimestamp == "" || !strings.HasPrefix(gotSignature, "sha256=") {
		t.Fatalf("missing webhook signature headers timestamp=%q signature=%q", gotTimestamp, gotSignature)
	}
	mac := hmac.New(sha256.New, []byte("local-test-webhook-secret"))
	_, _ = mac.Write([]byte(gotTimestamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(gotBody)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if gotSignature != want {
		t.Fatalf("webhook signature=%q want %q", gotSignature, want)
	}
}

func TestAlertHandlerValidation_STD_SEC_001(t *testing.T) {
	service := NewService(nil, nil, ServiceOptions{})
	listHandler := NewListHandler(service)
	detailHandler := NewDetailHandler(service)
	transitionHandler := NewTransitionHandler(service)
	headers := map[string]string{
		"X-Tenant-Id": "11111111-1111-4111-8111-111111111111",
		"X-Region-Id": "22222222-2222-4222-8222-222222222222",
		"X-User-Id":   "operator-a",
		"X-Roles":     "OPERATOR",
	}
	serve := func(handler http.Handler, method, path, body string, extra map[string]string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		for key, value := range headers {
			request.Header.Set(key, value)
		}
		for key, value := range extra {
			request.Header.Set(key, value)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}
	if w := serve(listHandler, http.MethodGet, "/api/v1/alerts?state=BAD", "", nil); w.Code != 422 {
		t.Fatalf("bad state status=%d", w.Code)
	}
	if w := serve(listHandler, http.MethodGet, "/api/v1/alerts?pageSize=201", "", nil); w.Code != 422 {
		t.Fatalf("bad pageSize status=%d", w.Code)
	}
	if w := serve(listHandler, http.MethodGet, "/api/v1/alerts", "", map[string]string{"X-Tenant-Id": "bad"}); w.Code != 422 {
		t.Fatalf("bad scope status=%d", w.Code)
	}
	detailReq := httptest.NewRequest(http.MethodGet, "/api/v1/alerts/alt-1", nil)
	detailReq.SetPathValue("alertId", "alt-1")
	detailReq.Header.Set("X-Tenant-Id", "11111111-1111-4111-8111-111111111111")
	detailReq.Header.Set("X-Region-Id", "22222222-2222-4222-8222-222222222222")
	recorder := httptest.NewRecorder()
	NewDetailHandler(nil).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/alerts/alt-1", nil))
	if recorder.Code != 422 {
		t.Fatalf("missing scope status=%d", recorder.Code)
	}
	if w := serve(transitionHandler, http.MethodGet, "/api/v1/alerts/alt-1:ack", "", nil); w.Code != 405 {
		t.Fatalf("wrong method status=%d", w.Code)
	}
	if w := serve(transitionHandler, http.MethodPost, "/api/v1/alerts/alt-1:delete", `{"note":"x"}`, nil); w.Code != 404 {
		t.Fatalf("unknown action status=%d", w.Code)
	}
	if w := serve(transitionHandler, http.MethodPost, "/api/v1/alerts/alt-1:ack", `{"note":"x"}`, map[string]string{"X-Roles": "VIEWER"}); w.Code != 403 {
		t.Fatalf("viewer status=%d", w.Code)
	}
	if w := serve(transitionHandler, http.MethodPost, "/api/v1/alerts/alt-1:ack", `{}`, nil); w.Code != 422 {
		t.Fatalf("missing note status=%d", w.Code)
	}
	if w := serve(transitionHandler, http.MethodPost, "/api/v1/alerts/alt-1:ack", `{"note":"x","extra":1}`, nil); w.Code != 422 {
		t.Fatalf("unknown field status=%d", w.Code)
	}
	_ = detailHandler
}
