package alerting

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/regionaudit"
)

type fakeWindowStore struct {
	mu        sync.Mutex
	windows   map[string]MaintenanceWindow
	deleteErr error
}

func newFakeWindowStore() *fakeWindowStore {
	return &fakeWindowStore{windows: map[string]MaintenanceWindow{}}
}

func (f *fakeWindowStore) ListMaintenanceWindows(context.Context, Scope) ([]MaintenanceWindow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	items := make([]MaintenanceWindow, 0, len(f.windows))
	for _, window := range f.windows {
		items = append(items, window)
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].StartsAt.Before(items[j].StartsAt)
	})
	return items, nil
}

func (f *fakeWindowStore) CreateMaintenanceWindow(
	_ context.Context, _ Scope, window MaintenanceWindow, actor string,
) (MaintenanceWindow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	window.CreatedBy = actor
	f.windows[window.ID] = window
	return window, nil
}

func (f *fakeWindowStore) DeleteMaintenanceWindow(_ context.Context, _ Scope, windowID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.deleteErr != nil {
		return false, f.deleteErr
	}
	if _, ok := f.windows[windowID]; !ok {
		return false, nil
	}
	delete(f.windows, windowID)
	return true, nil
}

type memoryAuditAppender struct {
	mu      sync.Mutex
	entries []regionaudit.Entry
}

func (m *memoryAuditAppender) Append(_ context.Context, entry regionaudit.Entry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries = append(m.entries, entry)
	return nil
}

func TestMaintenanceWindowHandlerLifecycleAndAudit(t *testing.T) {
	store := newFakeWindowStore()
	audit := &memoryAuditAppender{}
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	service := NewMaintenanceWindowService(store, audit, func() time.Time { return now })
	handler := NewMaintenanceWindowHandler(service)
	headers := map[string]string{
		"X-Tenant-Id": "11111111-1111-4111-8111-111111111111",
		"X-Region-Id": "22222222-2222-4222-8222-222222222222",
		"X-User-Id":   "operator-1",
		"X-Roles":     "OPERATOR",
	}
	serve := func(method, path, body string, extra map[string]string) *httptest.ResponseRecorder {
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

	invalid := serve(http.MethodPost, "/api/v1/alert-maintenance-windows",
		`{"name":"x","startsAt":"2026-12-24T11:00:00Z","endsAt":"2026-12-24T10:00:00Z"}`, nil)
	if invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid time status=%d body=%s", invalid.Code, invalid.Body.String())
	}
	unknownField := serve(http.MethodPost, "/api/v1/alert-maintenance-windows",
		`{"name":"x","startsAt":"2026-12-24T09:00:00Z","endsAt":"2026-12-24T11:00:00Z","extra":1}`, nil)
	if unknownField.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown field status=%d", unknownField.Code)
	}
	tooLong := serve(http.MethodPost, "/api/v1/alert-maintenance-windows",
		`{"name":"x","startsAt":"2026-12-24T09:00:00Z","endsAt":"2027-02-24T11:00:00Z"}`, nil)
	if tooLong.Code != http.StatusUnprocessableEntity {
		t.Fatalf("too long window status=%d", tooLong.Code)
	}
	viewer := serve(http.MethodPost, "/api/v1/alert-maintenance-windows",
		`{"name":"x","startsAt":"2026-12-24T09:00:00Z","endsAt":"2026-12-24T11:00:00Z"}`,
		map[string]string{"X-Roles": "VIEWER", "X-User-Id": "viewer-1"})
	if viewer.Code != http.StatusForbidden {
		t.Fatalf("viewer create status=%d", viewer.Code)
	}
	noActor := serve(http.MethodPost, "/api/v1/alert-maintenance-windows",
		`{"name":"x","startsAt":"2026-12-24T09:00:00Z","endsAt":"2026-12-24T11:00:00Z"}`,
		map[string]string{"X-User-Id": ""})
	if noActor.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing actor status=%d", noActor.Code)
	}
	noScope := serve(http.MethodGet, "/api/v1/alert-maintenance-windows", "",
		map[string]string{"X-Tenant-Id": ""})
	if noScope.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing scope status=%d", noScope.Code)
	}

	created := serve(http.MethodPost, "/api/v1/alert-maintenance-windows",
		`{"name":"CHG-2026-020 区域维护","startsAt":"2026-12-24T09:00:00Z",`+
			`"endsAt":"2026-12-24T11:00:00Z","sources":["capacity"],"levels":["high"],`+
			`"kinds":["ingest_dead_letter"],"note":"变更窗口"}`, nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	var window MaintenanceWindow
	if err := json.Unmarshal(created.Body.Bytes(), &window); err != nil {
		t.Fatalf("decode created window: %v", err)
	}
	if !strings.HasPrefix(window.ID, "mw-") || len(window.ID) != 19 {
		t.Fatalf("window id = %q", window.ID)
	}
	if window.Name != "CHG-2026-020 区域维护" || window.CreatedBy != "operator-1" ||
		len(window.Sources) != 1 || window.Sources[0] != SourceCapacity ||
		len(window.Levels) != 1 || window.Levels[0] != LevelHigh ||
		len(window.Kinds) != 1 || window.Kinds[0] != "INGEST_DEAD_LETTER" {
		t.Fatalf("created window = %+v", window)
	}
	if !window.StartsAt.Equal(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("startsAt = %v", window.StartsAt)
	}

	listed := serve(http.MethodGet, "/api/v1/alert-maintenance-windows", "", nil)
	if listed.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", listed.Code, listed.Body.String())
	}
	var page MaintenanceWindowPage
	if err := json.Unmarshal(listed.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode page: %v", err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != window.ID {
		t.Fatalf("page = %+v", page)
	}

	if w := serve(http.MethodDelete, "/api/v1/alert-maintenance-windows/"+window.ID, "",
		map[string]string{"X-Roles": "VIEWER", "X-User-Id": "viewer-1"}); w.Code != http.StatusForbidden {
		t.Fatalf("viewer delete status=%d", w.Code)
	}
	if w := serve(http.MethodDelete, "/api/v1/alert-maintenance-windows/mw-missing", "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("missing delete status=%d", w.Code)
	}
	deleted := serve(http.MethodDelete, "/api/v1/alert-maintenance-windows/"+window.ID, "",
		map[string]string{"X-Roles": "ADMIN", "X-User-Id": "admin-1"})
	if deleted.Code != http.StatusOK || !strings.Contains(deleted.Body.String(), `"deleted":true`) {
		t.Fatalf("delete status=%d body=%s", deleted.Code, deleted.Body.String())
	}
	listedAfter := serve(http.MethodGet, "/api/v1/alert-maintenance-windows", "", nil)
	if !strings.Contains(listedAfter.Body.String(), `"total":0`) {
		t.Fatalf("listed after delete = %s", listedAfter.Body.String())
	}

	if len(audit.entries) != 2 || audit.entries[0].Action != "alert.maintenance_window.create" ||
		audit.entries[1].Action != "alert.maintenance_window.delete" {
		t.Fatalf("audit entries = %+v", audit.entries)
	}
	if !strings.Contains(string(audit.entries[0].After), window.ID) ||
		audit.entries[0].Actor != "operator-1" || audit.entries[1].Actor != "admin-1" {
		t.Fatalf("audit create = %+v delete = %+v", audit.entries[0], audit.entries[1])
	}
}

func TestMaintenanceWindowDeleteStoreErrorReturns500(t *testing.T) {
	store := newFakeWindowStore()
	store.deleteErr = errors.New("boom")
	handler := NewMaintenanceWindowHandler(NewMaintenanceWindowService(store, nil, time.Now))
	request := httptest.NewRequest(http.MethodDelete, "/api/v1/alert-maintenance-windows/mw-1", nil)
	request.Header.Set("X-Tenant-Id", "11111111-1111-4111-8111-111111111111")
	request.Header.Set("X-Region-Id", "22222222-2222-4222-8222-222222222222")
	request.Header.Set("X-User-Id", "admin-1")
	request.Header.Set("X-Roles", "ADMIN")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("store error status=%d", recorder.Code)
	}
}

// fakeNotificationStore 仅实现 ProcessNotifications 用到的 Claim/Defer 能力，其余方法返回零值。
type fakeNotificationStore struct {
	notifications []Notification
	deferred      []string
	deferUntil    time.Time
	markedSent    []string
}

func (f *fakeNotificationStore) Record(context.Context, Scope, AlertInput) (Alert, AlertEvent, bool, error) {
	return Alert{}, AlertEvent{}, false, nil
}

func (f *fakeNotificationStore) Transition(
	context.Context, Scope, string, Action, string, string, string, time.Time,
) (Alert, AlertEvent, error) {
	return Alert{}, AlertEvent{}, nil
}

func (f *fakeNotificationStore) EscalateOverdue(context.Context, Scope, EscalationPolicy, time.Time) ([]AlertEscalation, error) {
	return nil, nil
}

func (f *fakeNotificationStore) ListAlerts(context.Context, Scope, AlertFilter, Paging) (AlertPage, error) {
	return AlertPage{}, nil
}

func (f *fakeNotificationStore) GetAlert(context.Context, Scope, string) (Alert, error) {
	return Alert{}, nil
}

func (f *fakeNotificationStore) ListDeliveryFailures(context.Context, Scope, int) ([]DeliveryFailure, error) {
	return nil, nil
}

func (f *fakeNotificationStore) ClaimNotification(
	_ context.Context, _ Scope, _ string, _ time.Duration, _ time.Time,
) (Notification, bool, error) {
	if len(f.notifications) == 0 {
		return Notification{}, false, nil
	}
	notification := f.notifications[0]
	f.notifications = f.notifications[1:]
	return notification, true, nil
}

func (f *fakeNotificationStore) DeferNotification(
	_ context.Context, _ Scope, id string, until time.Time, window string, _ time.Time,
) (bool, error) {
	f.deferred = append(f.deferred, id+":"+window)
	f.deferUntil = until
	return true, nil
}

func (f *fakeNotificationStore) MarkNotificationSent(_ context.Context, _ Scope, id string, _ time.Time) error {
	f.markedSent = append(f.markedSent, id)
	return nil
}

func (f *fakeNotificationStore) MarkNotificationFailed(
	context.Context, Scope, string, string, time.Duration, time.Time,
) (bool, error) {
	return true, nil
}

func TestProcessNotificationsDefersUsingDynamicMaintenanceWindow(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	windows := newFakeWindowStore()
	expires := now.Add(time.Hour)
	windows.windows["mw-dynamic-1"] = MaintenanceWindow{
		ID: "mw-dynamic-1", Name: "CHG-2026-030 动态静默",
		StartsAt: now.Add(-time.Hour), EndsAt: expires,
		Sources: []Source{SourceCapacity}, Levels: []Level{LevelHigh},
		Kinds: []string{"INGEST_DEAD_LETTER"}, Note: "动态窗口",
	}
	store := &fakeNotificationStore{notifications: []Notification{{
		ID: "notify-1", AlertID: "alt-1", AlertSource: SourceCapacity,
		AlertKind: "INGEST_DEAD_LETTER", AlertLevel: LevelHigh, AlertState: StateNew,
	}}}
	service := NewService(store, nil, ServiceOptions{
		Now:            func() time.Time { return now },
		WindowStore:    windows,
		PrimaryAdapter: &countingSuccessAdapter{},
	})
	processed, err := service.ProcessNotifications(context.Background(), Scope{
		TenantID: "11111111-1111-4111-8111-111111111111",
		RegionID: "22222222-2222-4222-8222-222222222222",
	})
	if err != nil || processed != 1 {
		t.Fatalf("processed=%d err=%v", processed, err)
	}
	if len(store.deferred) != 1 || store.deferred[0] != "notify-1:CHG-2026-030 动态静默" {
		t.Fatalf("deferred=%v", store.deferred)
	}
	if !store.deferUntil.Equal(expires) {
		t.Fatalf("defer until=%v want %v", store.deferUntil, expires)
	}
	if len(store.markedSent) != 0 {
		t.Fatalf("mark sent=%v", store.markedSent)
	}
}

func TestMaintenanceWindowValidationLimits(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	tooLong := MaintenanceWindow{Name: "x", StartsAt: now, EndsAt: now.Add(31 * 24 * time.Hour)}
	if err := tooLong.NormalizeAndValidate(); !errors.Is(err, ErrInvalidAlert) {
		t.Fatalf("31-day window err=%v", err)
	}
	badID := MaintenanceWindow{ID: "bad id", Name: "x", StartsAt: now, EndsAt: now.Add(time.Hour)}
	if err := badID.NormalizeAndValidate(); !errors.Is(err, ErrInvalidAlert) {
		t.Fatalf("bad id err=%v", err)
	}
}
