package alerting

import (
	"context"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

type platformRecordingStore struct {
	mu       sync.Mutex
	inputs   []AlertInput
	byDedupe map[string]Alert
	resolved []string
}

func newPlatformRecordingStore() *platformRecordingStore {
	return &platformRecordingStore{byDedupe: map[string]Alert{}}
}

func (s *platformRecordingStore) Record(
	_ context.Context, scope Scope, input AlertInput,
) (Alert, AlertEvent, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inputs = append(s.inputs, input)
	if existing, ok := s.byDedupe[input.DedupKey]; ok {
		existing.Occurrences++
		existing.LastSeenAt = input.OccurredAt
		s.byDedupe[input.DedupKey] = existing
		return existing, AlertEvent{EventType: EventRecurred, ToState: existing.State}, false, nil
	}
	alert := Alert{
		AlertID:  "alt-platform-" + input.DedupKey,
		TenantID: scope.TenantID, RegionID: scope.RegionID,
		Source: input.Source, Kind: input.Kind, Level: input.Level, State: StateNew,
		Title: input.Title, Message: input.Message, DedupKey: input.DedupKey,
		Occurrences: 1, FirstSeenAt: input.OccurredAt, LastSeenAt: input.OccurredAt,
	}
	s.byDedupe[input.DedupKey] = alert
	return alert, AlertEvent{EventType: EventCreated, ToState: StateNew}, true, nil
}

func (s *platformRecordingStore) ResolveActiveByDedupe(
	_ context.Context, _ Scope, dedupeKey, actor, note string, now time.Time,
) (Alert, AlertEvent, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	alert, ok := s.byDedupe[dedupeKey]
	if !ok || !alert.State.Active() {
		return Alert{}, AlertEvent{}, false, nil
	}
	from := alert.State
	alert.State = StateResolved
	s.byDedupe[dedupeKey] = alert
	s.resolved = append(s.resolved, dedupeKey)
	return alert, AlertEvent{
		EventType: EventResolved, FromState: from, ToState: StateResolved,
		Actor: actor, Note: note, OccurredAt: now,
	}, true, nil
}

func (s *platformRecordingStore) Transition(
	context.Context, Scope, string, Action, string, string, string, time.Time,
) (Alert, AlertEvent, error) {
	return Alert{}, AlertEvent{}, nil
}

func (s *platformRecordingStore) EscalateOverdue(
	context.Context, Scope, EscalationPolicy, time.Time,
) ([]AlertEscalation, error) {
	return nil, nil
}

func (s *platformRecordingStore) ListAlerts(
	_ context.Context, _ Scope, filter AlertFilter, paging Paging,
) (AlertPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]Alert, 0, len(s.byDedupe))
	for _, alert := range s.byDedupe {
		if filter.State != "" && alert.State != filter.State {
			continue
		}
		if filter.Level != "" && alert.Level != filter.Level {
			continue
		}
		if filter.Source != "" && alert.Source != filter.Source {
			continue
		}
		items = append(items, alert)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].AlertID < items[j].AlertID })
	return AlertPage{Items: items, Page: paging.Page, PageSize: paging.PageSize, Total: len(items)}, nil
}

func (s *platformRecordingStore) GetAlert(context.Context, Scope, string) (Alert, error) {
	return Alert{}, nil
}

func (s *platformRecordingStore) ListDeliveryFailures(
	context.Context, Scope, int,
) ([]DeliveryFailure, error) {
	return nil, nil
}

func (s *platformRecordingStore) ClaimNotification(
	context.Context, Scope, string, time.Duration, time.Time,
) (Notification, bool, error) {
	return Notification{}, false, nil
}

func (s *platformRecordingStore) DeferNotification(
	context.Context, Scope, string, time.Time, string, time.Time,
) (bool, error) {
	return false, nil
}

func (s *platformRecordingStore) MarkNotificationSent(
	context.Context, Scope, string, time.Time,
) error {
	return nil
}

func (s *platformRecordingStore) MarkNotificationFailed(
	context.Context, Scope, string, string, time.Duration, time.Time,
) (bool, error) {
	return false, nil
}

func TestPlatformOpsPolicyNormalizeDefaults(t *testing.T) {
	policy := PlatformOpsPolicy{}.Normalize()
	if policy.DiskWarningRatio != 0.80 || policy.DiskCriticalRatio != 0.90 ||
		policy.ErrorRateThreshold != 0.02 || policy.ErrorRateMinSamples != 20 ||
		policy.Interval != 30*time.Second {
		t.Fatalf("normalized defaults = %+v", policy)
	}
	inverted := PlatformOpsPolicy{
		DiskWarningRatio: 0.95, DiskCriticalRatio: 0.70,
		ErrorRateThreshold: 0.05, ErrorRateMinSamples: 10, Interval: time.Minute,
	}.Normalize()
	if inverted.DiskCriticalRatio != inverted.DiskWarningRatio || inverted.ErrorRateThreshold != 0.05 {
		t.Fatalf("inverted policy = %+v", inverted)
	}
}

func TestEvaluatePlatformHealthRecordsNodeDiskAndErrorRateAlerts_STD_ALT_04(t *testing.T) {
	store := newPlatformRecordingStore()
	now := time.Date(2026, 12, 24, 16, 0, 0, 0, time.UTC)
	service := NewService(store, nil, ServiceOptions{
		PlatformOps: PlatformOpsPolicy{
			DiskWarningRatio: 0.80, DiskCriticalRatio: 0.90,
			ErrorRateThreshold: 0.02, ErrorRateMinSamples: 20,
		},
		Now: func() time.Time { return now },
	})
	scope := Scope{TenantID: "tenant-a", RegionID: "region-a"}
	baseline := PlatformCounters{
		IngestReceived: 1000, IngestErrors: 500,
		DetectionEvaluated: 500, DetectionErrors: 100,
		EnforcementTotal: 1000, EnforcementFailed: 100,
	}
	created, err := service.EvaluatePlatformHealth(context.Background(), scope, PlatformHealthSnapshot{
		Nodes: []NodeHealth{
			{NodeID: "dp-1", Role: "DATA_PLANE", Status: "ONLINE", Health: "OFFLINE"},
			{NodeID: "cp-1", Role: "CONTROL_PLANE", Status: "ONLINE", Health: "ONLINE"},
			{NodeID: "old-1", Role: "DATA_PLANE", Status: "REVOKED", Health: "OFFLINE"},
			{NodeID: "  ", Health: "OFFLINE"},
		},
		Disks: []DiskUsage{
			{Path: "/data", UsageRatio: 0.85},
			{Path: "/var", UsageRatio: 0.95},
			{Path: "/ok", UsageRatio: 0.50},
			{Path: ""},
		},
		Counters: baseline,
	})
	if err != nil || created != 3 {
		t.Fatalf("first evaluate created=%d err=%v", created, err)
	}
	if len(store.inputs) != 3 {
		t.Fatalf("first inputs=%+v", store.inputs)
	}
	byKey := map[string]AlertInput{}
	for _, input := range store.inputs {
		byKey[input.DedupKey] = input
	}
	nodeAlert, ok := byKey["platform:node-offline:dp-1"]
	if !ok || nodeAlert.Kind != "NODE_OFFLINE" || nodeAlert.Level != LevelCritical ||
		nodeAlert.Source != SourcePlatform || !strings.Contains(nodeAlert.Message, "dp-1") {
		t.Fatalf("node alert=%+v", nodeAlert)
	}
	warningDisk, ok := byKey["platform:disk-usage:/data"]
	if !ok || warningDisk.Kind != "DISK_USAGE_HIGH" || warningDisk.Level != LevelHigh {
		t.Fatalf("warning disk alert=%+v", warningDisk)
	}
	criticalDisk, ok := byKey["platform:disk-usage:/var"]
	if !ok || criticalDisk.Level != LevelCritical || !strings.Contains(criticalDisk.Message, "usage_ratio=0.9500") {
		t.Fatalf("critical disk alert=%+v", criticalDisk)
	}
	for _, input := range store.inputs {
		if strings.HasSuffix(input.Kind, "_ERROR_RATE") {
			t.Fatalf("first evaluation must only establish baseline, got %+v", input)
		}
	}

	now = now.Add(30 * time.Second)
	created, err = service.EvaluatePlatformHealth(context.Background(), scope, PlatformHealthSnapshot{
		Nodes: []NodeHealth{{NodeID: "dp-1", Role: "DATA_PLANE", Status: "ONLINE", Health: "OFFLINE"}},
		Disks: []DiskUsage{{Path: "/data", UsageRatio: 0.85}, {Path: "/var", UsageRatio: 0.95}},
		Counters: PlatformCounters{
			IngestReceived:     1100,
			IngestErrors:       510,
			DetectionEvaluated: 600,
			DetectionErrors:    103,
			EnforcementTotal:   1100,
			EnforcementFailed:  101,
		},
	})
	if err != nil || created != 2 {
		t.Fatalf("second evaluate created=%d err=%v", created, err)
	}
	byKey = map[string]AlertInput{}
	for _, input := range store.inputs[3:] {
		byKey[input.DedupKey] = input
	}
	ingestAlert, ok := byKey["platform:ingest-error-rate"]
	if !ok || ingestAlert.Kind != "INGEST_ERROR_RATE" || ingestAlert.Level != LevelCritical ||
		!strings.Contains(ingestAlert.Message, "rate=0.1000") {
		t.Fatalf("ingest error rate alert=%+v", ingestAlert)
	}
	detectionAlert, ok := byKey["platform:detection-error-rate"]
	if !ok || detectionAlert.Kind != "DETECTION_ERROR_RATE" || detectionAlert.Level != LevelHigh ||
		!strings.Contains(detectionAlert.Message, "rate=0.0300") {
		t.Fatalf("detection error rate alert=%+v", detectionAlert)
	}
	if _, ok := byKey["platform:enforcement-error-rate"]; ok {
		t.Fatalf("enforcement 1%% rate must stay below threshold: %+v", byKey)
	}
	if got := store.byDedupe["platform:node-offline:dp-1"].Occurrences; got != 2 {
		t.Fatalf("node alert occurrences=%d want 2", got)
	}
	if got := store.byDedupe["platform:disk-usage:/data"].Occurrences; got != 2 {
		t.Fatalf("disk alert occurrences=%d want 2", got)
	}
}

func TestEvaluatePlatformHealthErrorRateBoundaryAndMinSamples(t *testing.T) {
	store := newPlatformRecordingStore()
	now := time.Date(2026, 12, 24, 16, 30, 0, 0, time.UTC)
	service := NewService(store, nil, ServiceOptions{
		PlatformOps: PlatformOpsPolicy{
			ErrorRateThreshold: 0.02, ErrorRateMinSamples: 20,
		},
		Now: func() time.Time { return now },
	})
	scope := Scope{TenantID: "tenant-a", RegionID: "region-a"}
	if created, err := service.EvaluatePlatformHealth(context.Background(), scope, PlatformHealthSnapshot{
		Counters: PlatformCounters{IngestReceived: 100, DetectionEvaluated: 100, EnforcementTotal: 100},
	}); err != nil || created != 0 {
		t.Fatalf("baseline created=%d err=%v", created, err)
	}
	now = now.Add(30 * time.Second)
	// 接入窗口 10/10 低于最小样本 20；检测/处置命中 2% 阈值边界不告警。
	created, err := service.EvaluatePlatformHealth(context.Background(), scope, PlatformHealthSnapshot{
		Counters: PlatformCounters{
			IngestReceived: 110, IngestErrors: 10,
			DetectionEvaluated: 200, DetectionErrors: 2,
			EnforcementTotal: 1100, EnforcementFailed: 20,
		},
	})
	if err != nil || created != 0 {
		t.Fatalf("boundary created=%d inputs=%+v err=%v", created, store.inputs, err)
	}
	now = now.Add(30 * time.Second)
	created, err = service.EvaluatePlatformHealth(context.Background(), scope, PlatformHealthSnapshot{
		Counters: PlatformCounters{
			IngestReceived: 110, IngestErrors: 10,
			DetectionEvaluated: 200, DetectionErrors: 2,
			EnforcementTotal: 1200, EnforcementFailed: 23,
		},
	})
	if err != nil || created != 1 {
		t.Fatalf("over threshold created=%d inputs=%+v err=%v", created, store.inputs, err)
	}
	last := store.inputs[len(store.inputs)-1]
	if last.Kind != "ENFORCEMENT_ERROR_RATE" || last.Level != LevelHigh ||
		!strings.Contains(last.Message, "rate=0.0300") {
		t.Fatalf("enforcement alert=%+v", last)
	}
}

func TestEvaluatePlatformHealthAutoRecoversWhenConditionClears_STD_ALT_04(t *testing.T) {
	store := newPlatformRecordingStore()
	now := time.Date(2026, 12, 24, 17, 0, 0, 0, time.UTC)
	service := NewService(store, nil, ServiceOptions{
		PlatformOps: PlatformOpsPolicy{
			DiskWarningRatio: 0.80, DiskCriticalRatio: 0.90,
			ErrorRateThreshold: 0.02, ErrorRateMinSamples: 20,
		},
		Now: func() time.Time { return now },
	})
	scope := Scope{TenantID: "tenant-a", RegionID: "region-a"}
	created, err := service.EvaluatePlatformHealth(context.Background(), scope, PlatformHealthSnapshot{
		Nodes: []NodeHealth{{NodeID: "dp-1", Role: "DATA_PLANE", Status: "ONLINE", Health: "OFFLINE"}},
		Disks: []DiskUsage{{Path: "/data", UsageRatio: 0.95}},
		Counters: PlatformCounters{
			IngestReceived: 100, DetectionEvaluated: 100, EnforcementTotal: 100,
		},
	})
	if err != nil || created != 2 {
		t.Fatalf("initial evaluate created=%d err=%v", created, err)
	}
	now = now.Add(30 * time.Second)
	created, err = service.EvaluatePlatformHealth(context.Background(), scope, PlatformHealthSnapshot{
		Nodes: []NodeHealth{{NodeID: "dp-1", Role: "DATA_PLANE", Status: "ONLINE", Health: "ONLINE"}},
		Disks: []DiskUsage{{Path: "/data", UsageRatio: 0.50}},
		Counters: PlatformCounters{
			IngestReceived: 200, DetectionEvaluated: 100, EnforcementTotal: 100,
		},
	})
	if err != nil || created != 0 {
		t.Fatalf("recovered evaluate created=%d err=%v", created, err)
	}
	for _, key := range []string{"platform:node-offline:dp-1", "platform:disk-usage:/data"} {
		if got := store.byDedupe[key].State; got != StateResolved {
			t.Fatalf("alert %s state=%s want RESOLVED", key, got)
		}
	}
	if len(store.resolved) != 2 {
		t.Fatalf("resolved=%v want 2 entries", store.resolved)
	}
	now = now.Add(30 * time.Second)
	created, err = service.EvaluatePlatformHealth(context.Background(), scope, PlatformHealthSnapshot{
		Nodes: []NodeHealth{{NodeID: "dp-1", Role: "DATA_PLANE", Status: "ONLINE", Health: "ONLINE"}},
		Disks: []DiskUsage{{Path: "/data", UsageRatio: 0.50}},
		Counters: PlatformCounters{
			IngestReceived: 200, DetectionEvaluated: 100, EnforcementTotal: 100,
		},
	})
	if err != nil || created != 0 || len(store.resolved) != 2 {
		t.Fatalf("repeat recovered evaluate created=%d resolved=%v err=%v", created, store.resolved, err)
	}
}

// G2-20 / FR-ALT-04：Outbox/DLQ/待发通知积压达到阈值进入统一告警中心，
// 重复评估按去重键聚合，恢复后自动 RESOLVED。
func TestEvaluatePlatformHealthBacklogAlertDedupeAndRecovery_G2_20(t *testing.T) {
	store := newPlatformRecordingStore()
	now := time.Date(2026, 12, 24, 18, 0, 0, 0, time.UTC)
	service := NewService(store, nil, ServiceOptions{Now: func() time.Time { return now }})
	scope := Scope{TenantID: "tenant-a", RegionID: "region-a"}

	backlog := BacklogSnapshot{
		OutboxPending: 1200, IngestDeadLetters: 50, ActionDeadLetters: 10,
		AlertNotificationsPending: 20,
	}
	created, err := service.EvaluatePlatformHealth(context.Background(), scope, PlatformHealthSnapshot{
		Backlog: &backlog,
	})
	if err != nil || created != 1 {
		t.Fatalf("backlog evaluate created=%d err=%v", created, err)
	}
	input := store.inputs[0]
	if input.Kind != "PLATFORM_BACKLOG" || input.Source != SourceCapacity ||
		input.Level != LevelHigh || input.DedupKey != "platform:backlog" ||
		!strings.Contains(input.Message, "outbox=1200") {
		t.Fatalf("backlog alert input=%+v", input)
	}

	now = now.Add(30 * time.Second)
	critical := BacklogSnapshot{OutboxPending: 2100}
	created, err = service.EvaluatePlatformHealth(context.Background(), scope, PlatformHealthSnapshot{
		Backlog: &critical,
	})
	if err != nil || created != 0 {
		t.Fatalf("repeat backlog evaluate created=%d err=%v", created, err)
	}
	if got := store.byDedupe["platform:backlog"].Occurrences; got != 2 {
		t.Fatalf("backlog occurrences=%d want 2", got)
	}
	if last := store.inputs[len(store.inputs)-1]; last.Level != LevelCritical {
		t.Fatalf("critical backlog level=%s want CRITICAL", last.Level)
	}

	now = now.Add(30 * time.Second)
	recovered := BacklogSnapshot{OutboxPending: 10}
	created, err = service.EvaluatePlatformHealth(context.Background(), scope, PlatformHealthSnapshot{
		Backlog: &recovered,
	})
	if err != nil || created != 0 {
		t.Fatalf("recovered backlog evaluate created=%d err=%v", created, err)
	}
	if store.byDedupe["platform:backlog"].State != StateResolved || len(store.resolved) != 1 {
		t.Fatalf("backlog alert state=%s resolved=%v want RESOLVED",
			store.byDedupe["platform:backlog"].State, store.resolved)
	}
}

// G2-20 / FR-ALT-04：证书到期阈值分级、重复告警聚合与续期后自动恢复，巡检失败不误消警。
func TestEvaluateCertificatesThresholdDedupeAndRecovery_G2_20(t *testing.T) {
	store := newPlatformRecordingStore()
	now := time.Date(2026, 12, 24, 18, 0, 0, 0, time.UTC)
	service := NewService(store, nil, ServiceOptions{Now: func() time.Time { return now }})
	scope := Scope{TenantID: "tenant-a", RegionID: "region-a"}
	warningCert := writeTestCertificate(t, now.Add(10*24*time.Hour))
	criticalCert := writeTestCertificate(t, now.Add(3*24*time.Hour))
	healthyCert := writeTestCertificate(t, now.Add(90*24*time.Hour))
	targets := []CertificateTarget{
		{Label: "cp-ingress", CertFile: warningCert},
		{Label: "internal-mtls", CertFile: criticalCert},
	}

	created, err := service.EvaluateCertificates(
		context.Background(), scope, targets, 30*24*time.Hour)
	if err != nil || created != 2 {
		t.Fatalf("certificate alerts created=%d err=%v", created, err)
	}
	levels := map[string]Level{}
	for _, input := range store.inputs {
		levels[certificateLabelFromDedupeKey(input.DedupKey)] = input.Level
	}
	if levels["cp-ingress"] != LevelHigh || levels["internal-mtls"] != LevelCritical {
		t.Fatalf("certificate alert levels=%v", levels)
	}

	created, err = service.EvaluateCertificates(
		context.Background(), scope, targets, 30*24*time.Hour)
	if err != nil || created != 0 {
		t.Fatalf("repeat certificate alerts created=%d err=%v", created, err)
	}
	for key, alert := range store.byDedupe {
		if strings.HasPrefix(key, "certificate:") && alert.Occurrences != 2 {
			t.Fatalf("certificate alert %s occurrences=%d want 2", key, alert.Occurrences)
		}
	}

	// 续期后旧告警自动恢复；仍临近到期的另一目标保持活跃。
	created, err = service.EvaluateCertificates(context.Background(), scope, []CertificateTarget{
		{Label: "cp-ingress", CertFile: healthyCert},
		{Label: "internal-mtls", CertFile: criticalCert},
	}, 30*24*time.Hour)
	if err != nil || created != 0 {
		t.Fatalf("renewed certificate evaluate created=%d err=%v", created, err)
	}
	for key, alert := range store.byDedupe {
		switch certificateLabelFromDedupeKey(key) {
		case "cp-ingress":
			if alert.State != StateResolved {
				t.Fatalf("renewed certificate alert %s state=%s want RESOLVED", key, alert.State)
			}
		case "internal-mtls":
			if alert.State != StateNew {
				t.Fatalf("expiring certificate alert %s state=%s want NEW", key, alert.State)
			}
		}
	}
	if len(store.resolved) != 1 {
		t.Fatalf("resolved=%v want 1 certificate recovery", store.resolved)
	}

	// 巡检失败（不可读/缺失）不得误消警。
	created, err = service.EvaluateCertificates(context.Background(), scope, []CertificateTarget{
		{Label: "cp-ingress", CertFile: writeTestCertificate(t, now.Add(90*24*time.Hour))},
		{Label: "internal-mtls", CertFile: "/nonexistent/tcgp-cert.pem"},
	}, 30*24*time.Hour)
	if err == nil || created != 0 {
		t.Fatalf("missing certificate evaluate created=%d err=%v", created, err)
	}
	for key, alert := range store.byDedupe {
		if certificateLabelFromDedupeKey(key) == "internal-mtls" && alert.State != StateNew {
			t.Fatalf("missing certificate must keep active alert, key=%s state=%s", key, alert.State)
		}
	}
}

func TestCollectDiskUsageSkipsInvalidPathsAndDeduplicates(t *testing.T) {
	dir := t.TempDir()
	usages := CollectDiskUsage([]string{dir, dir, "", "/path/that/does/not/exist/tcgp"})
	if len(usages) != 1 {
		t.Fatalf("disk usages=%+v want 1 entry", usages)
	}
	if usages[0].Path != dir || usages[0].TotalBytes == 0 ||
		usages[0].UsageRatio <= 0 || usages[0].UsageRatio > 1 {
		t.Fatalf("disk usage=%+v", usages[0])
	}
}
