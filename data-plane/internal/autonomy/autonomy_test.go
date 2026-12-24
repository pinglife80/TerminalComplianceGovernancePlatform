package autonomy

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// M3-02/NFR-AVL-02：验证 Compare 对缺失、落后、版本/摘要冲突的分类，冲突项必须人工确认。
func TestCompareClassifiesDiffs(t *testing.T) {
	desired := Snapshot{
		Version: 12,
		Rules: []RuleState{
			{RuleID: "rule-missing", RuleVersion: 3, Checksum: "d3"},
			{RuleID: "rule-diverged", RuleVersion: 4, Checksum: "d4"},
			{RuleID: "rule-conflict-version", RuleVersion: 2, Checksum: "d2"},
			{RuleID: "rule-conflict-checksum", RuleVersion: 5, Checksum: "d5"},
			{RuleID: "rule-same", RuleVersion: 1, Checksum: "same"},
		},
	}
	actual := Snapshot{
		Version: 11,
		Rules: []RuleState{
			{RuleID: "rule-diverged", RuleVersion: 3, Checksum: "d3"},
			{RuleID: "rule-conflict-version", RuleVersion: 2, Checksum: "d2"},
			{RuleID: "rule-conflict-checksum", RuleVersion: 5, Checksum: "other"},
			{RuleID: "rule-same", RuleVersion: 1, Checksum: "same"},
			{RuleID: "rule-orphan", RuleVersion: 1, Checksum: "x"},
		},
	}
	// 构造真正冲突版本：实际版本高于期望版本。
	actual.Rules[1] = RuleState{RuleID: "rule-conflict-version", RuleVersion: 9, Checksum: "a9"}

	diffs := Compare(desired, actual)
	got := make(map[string]Diff, len(diffs))
	for _, diff := range diffs {
		got[diff.RuleID] = diff
	}
	if len(diffs) != 5 {
		t.Fatalf("期望 5 条差异，实际 %d: %+v", len(diffs), diffs)
	}
	if got["rule-missing"].Kind != DiffKindMissing || got["rule-missing"].RequiresManualConfirm {
		t.Fatalf("缺失规则分类错误: %+v", got["rule-missing"])
	}
	if got["rule-diverged"].Kind != DiffKindDiverged || got["rule-diverged"].RequiresManualConfirm {
		t.Fatalf("期望规则落后应可自动追平: %+v", got["rule-diverged"])
	}
	for _, id := range []string{"rule-conflict-version", "rule-conflict-checksum", "rule-orphan"} {
		if got[id].Kind != DiffKindConflict || !got[id].RequiresManualConfirm {
			t.Fatalf("%s 应标记为需人工确认冲突: %+v", id, got[id])
		}
	}
	if _, ok := got["rule-same"]; ok {
		t.Fatalf("一致规则不应出现在差异中")
	}
}

// M3-02/NFR-AVL-02：中心不可达时保持最后已知缓存并统计离线时长，恢复后完成对账。
func TestReconcileOfflineCacheAndRecovery(t *testing.T) {
	now := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	desired := &stubDesired{snap: Snapshot{
		Version:  7,
		Checksum: "cluster-7",
		Rules:    []RuleState{{RuleID: "r1", RuleVersion: 2, Checksum: "c2"}},
	}}
	actual := &stubActual{snap: Snapshot{
		Version:  7,
		Checksum: "cluster-7",
		Rules:    []RuleState{{RuleID: "r1", RuleVersion: 2, Checksum: "c2"}},
	}}
	alerts := &recordingAlerts{}
	reconciler, err := NewReconciler(Config{
		TenantID: "tenant-a",
		RegionID: "region-east",
		Desired:  desired,
		Actual:   actual,
		Alerts:   alerts,
		Clock:    clock,
	})
	if err != nil {
		t.Fatalf("创建对账器失败: %v", err)
	}

	report, err := reconciler.Reconcile(context.Background())
	if err != nil {
		t.Fatalf("首次对账失败: %v", err)
	}
	if !report.InSync || report.State != StateOnline || report.CachedVersion != 7 {
		t.Fatalf("首次对账结果不符合预期: %+v", report)
	}

	// 模拟中心不可达 72 小时，期间缓存仍可用于检测。
	desired.err = errors.New("center unreachable")
	report, err = reconciler.Reconcile(context.Background())
	if err != nil {
		t.Fatalf("离线对账不应返回致命错误: %v", err)
	}
	if report.State != StateOffline || report.ConsecutiveFailures != 1 || report.CachedVersion != 7 {
		t.Fatalf("离线状态与缓存版本不符合预期: %+v", report)
	}
	if report.OfflineSince == nil || !report.OfflineSince.Equal(now) {
		t.Fatalf("离线起点错误: %+v", report.OfflineSince)
	}
	now = now.Add(72 * time.Hour)
	report, err = reconciler.Reconcile(context.Background())
	if err != nil {
		t.Fatalf("持续离线对账不应返回致命错误: %v", err)
	}
	if report.State != StateOffline || report.ConsecutiveFailures != 2 || report.OfflineDuration != 72*time.Hour {
		t.Fatalf("持续离线状态不符合预期: %+v", report)
	}
	cached, ok, err := reconciler.CachedSnapshot()
	if err != nil || !ok || cached.Version != 7 || len(cached.Rules) != 1 {
		t.Fatalf("中心不可达时缓存不可用: ok=%v snapshot=%+v err=%v", ok, cached, err)
	}

	// 恢复中心可达：按版本对账并记录离线持续时长。
	desired.err = nil
	actual.snap = Snapshot{
		Version: 8,
		Rules: []RuleState{
			{RuleID: "r1", RuleVersion: 3, Checksum: "c3"},
			{RuleID: "r2", RuleVersion: 1, Checksum: "c1"},
		},
	}
	desired.snap = Snapshot{
		Version: 8,
		Rules: []RuleState{
			{RuleID: "r1", RuleVersion: 3, Checksum: "c3"},
			{RuleID: "r2", RuleVersion: 2, Checksum: "c2"},
		},
	}
	now = now.Add(time.Hour)
	report, err = reconciler.Reconcile(context.Background())
	if err != nil {
		t.Fatalf("恢复对账失败: %v", err)
	}
	if report.State != StateOutOfSync || report.InSync || len(report.Diffs) != 1 {
		t.Fatalf("恢复后差异未识别: %+v", report)
	}
	if report.OfflineDuration != 73*time.Hour {
		t.Fatalf("离线时长错误: got=%s", report.OfflineDuration)
	}
	if report.ConsecutiveFailures != 0 || report.AlertRaised {
		t.Fatalf("恢复后应清零失败计数: %+v", report)
	}
	if len(alerts.items) != 0 {
		t.Fatalf("未达阈值不应告警: %+v", alerts.items)
	}
	if cached, ok, _ := reconciler.CachedSnapshot(); !ok || cached.Version != 8 {
		t.Fatalf("恢复后应更新缓存快照: %+v", cached)
	}
}

// M3-02/NFR-AVL-02：连续 3 次对账失败仅升级告警一次，恢复后重新计数。
func TestReconcileEscalatesOnceAfterThreshold(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	desired := &stubDesired{err: errors.New("connection refused")}
	actual := &stubActual{snap: Snapshot{Version: 1}}
	alerts := &recordingAlerts{}
	reconciler, err := NewReconciler(Config{
		TenantID:         "tenant-a",
		RegionID:         "region-north",
		Desired:          desired,
		Actual:           actual,
		Alerts:           alerts,
		Clock:            func() time.Time { return now },
		FailureThreshold: 3,
	})
	if err != nil {
		t.Fatalf("创建对账器失败: %v", err)
	}

	for i := 1; i <= 5; i++ {
		report, err := reconciler.Reconcile(context.Background())
		if err != nil {
			t.Fatalf("第 %d 次对账返回错误: %v", i, err)
		}
		if report.ConsecutiveFailures != i {
			t.Fatalf("第 %d 次失败计数错误: %+v", i, report)
		}
		wantAlert := i == 3
		if report.AlertRaised != wantAlert {
			t.Fatalf("第 %d 次告警标记错误: got=%v want=%v", i, report.AlertRaised, wantAlert)
		}
		now = now.Add(5 * time.Minute)
	}
	if len(alerts.items) != 1 {
		t.Fatalf("达到阈值后仅应告警一次，实际 %d 次", len(alerts.items))
	}
	alert := alerts.items[0]
	if alert.Kind != "RECONCILE_FAILED" || alert.Attempts != 3 || alert.TenantID != "tenant-a" || alert.RegionID != "region-north" {
		t.Fatalf("告警内容错误: %+v", alert)
	}

	// 恢复后失败计数与告警状态重置，下一次连续失败可再次告警。
	desired.err = nil
	desired.snap = Snapshot{Version: 2, Rules: []RuleState{{RuleID: "r1", RuleVersion: 1, Checksum: "c1"}}}
	actual.snap = desired.snap
	if report, err := reconciler.Reconcile(context.Background()); err != nil || report.State != StateOnline {
		t.Fatalf("恢复对账失败: report=%+v err=%v", report, err)
	}
	desired.err = errors.New("center unreachable again")
	for i := 0; i < 3; i++ {
		now = now.Add(5 * time.Minute)
		if _, err := reconciler.Reconcile(context.Background()); err != nil {
			t.Fatalf("再次失败对账错误: %v", err)
		}
	}
	if len(alerts.items) != 2 {
		t.Fatalf("恢复后再次达到阈值应再告警一次，实际 %d 次", len(alerts.items))
	}
}

// M3-02/NFR-AVL-02：冲突进入人工确认队列、去重且确认幂等。
func TestConflictQueueManualConfirmIdempotent(t *testing.T) {
	now := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	desired := &stubDesired{snap: Snapshot{
		Version: 3,
		Rules:   []RuleState{{RuleID: "r1", RuleVersion: 1, Checksum: "c1"}},
	}}
	actual := &stubActual{snap: Snapshot{
		Version: 3,
		Rules:   []RuleState{{RuleID: "r1", RuleVersion: 2, Checksum: "c2"}},
	}}
	reconciler, err := NewReconciler(Config{
		TenantID: "tenant-a",
		RegionID: "region-south",
		Desired:  desired,
		Actual:   actual,
		Clock:    func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("创建对账器失败: %v", err)
	}
	if _, err := reconciler.Reconcile(context.Background()); err != nil {
		t.Fatalf("对账失败: %v", err)
	}
	// 再次对账同一冲突不应重复入队。
	if _, err := reconciler.Reconcile(context.Background()); err != nil {
		t.Fatalf("重复对账失败: %v", err)
	}
	pending := reconciler.PendingConflicts()
	if len(pending) != 1 || pending[0].Diff.RuleID != "r1" || pending[0].Status != "PENDING" {
		t.Fatalf("冲突队列不符合预期: %+v", pending)
	}

	first, err := reconciler.ConfirmConflict("r1", "sre@example.com")
	if err != nil {
		t.Fatalf("人工确认失败: %v", err)
	}
	if first.Status != "CONFIRMED" || first.ConfirmedBy != "sre@example.com" || !first.ConfirmedAt.Equal(now) {
		t.Fatalf("确认结果错误: %+v", first)
	}
	second, err := reconciler.ConfirmConflict("r1", "other@example.com")
	if err != nil {
		t.Fatalf("重复确认应幂等: %v", err)
	}
	if second.ConfirmedBy != "sre@example.com" || !second.ConfirmedAt.Equal(now) {
		t.Fatalf("重复确认不应覆盖首次确认: %+v", second)
	}
	if len(reconciler.PendingConflicts()) != 0 {
		t.Fatalf("确认后不应仍在待处理队列")
	}
	if _, err := reconciler.ConfirmConflict("missing", "sre@example.com"); err == nil {
		t.Fatalf("确认不存在的冲突应报错")
	}
}

// M3-02/NFR-AVL-02：断网期间本地缓冲事件按租户/区域隔离，恢复补传幂等且失败不丢失。
func TestOfflineBufferFlushNoLossNoDuplicate(t *testing.T) {
	buffer := NewOfflineBuffer()
	base := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	events := []BufferedEvent{
		{ID: "e1", TenantID: "tenant-a", RegionID: "region-east", Kind: "AUDIT", Payload: "p1", CreatedAt: base},
		{ID: "e2", TenantID: "tenant-a", RegionID: "region-east", Kind: "AUDIT", Payload: "p2", CreatedAt: base.Add(time.Second)},
		{ID: "e1", TenantID: "tenant-b", RegionID: "region-east", Kind: "AUDIT", Payload: "other", CreatedAt: base},
	}
	for _, event := range events {
		if err := buffer.Append(event); err != nil {
			t.Fatalf("追加缓冲事件失败: %v", err)
		}
	}
	// 相同租户/区域/ID 且内容一致视为重试，不重复入队。
	if err := buffer.Append(events[0]); err != nil {
		t.Fatalf("幂等追加失败: %v", err)
	}
	if err := buffer.Append(BufferedEvent{ID: "e1", TenantID: "tenant-a", RegionID: "region-east", Kind: "AUDIT", Payload: "changed"}); err == nil {
		t.Fatalf("同一事件 ID 不同负载应冲突")
	}
	if got := buffer.Pending("tenant-a", "region-east"); len(got) != 2 || got[0].ID != "e1" || got[1].ID != "e2" {
		t.Fatalf("按租户/区域过滤或排序错误: %+v", got)
	}

	sink := &flakySink{failOnCall: 2}
	sent, err := buffer.Flush(context.Background(), "tenant-a", "region-east", sink)
	if err == nil || sent != 1 {
		t.Fatalf("首次补传应在失败处中止且仅发送 1 条: sent=%d err=%v", sent, err)
	}
	remaining := buffer.Pending("tenant-a", "region-east")
	if len(remaining) != 1 || remaining[0].ID != "e2" {
		t.Fatalf("失败事件应保留待重试: %+v", remaining)
	}

	sink.failOnCall = 0
	sent, err = buffer.Flush(context.Background(), "tenant-a", "region-east", sink)
	if err != nil || sent != 1 {
		t.Fatalf("重试补传失败: sent=%d err=%v", sent, err)
	}
	if len(buffer.Pending("tenant-a", "region-east")) != 0 {
		t.Fatalf("重试成功后应清空已补传事件")
	}
	if got := buffer.Pending("tenant-b", "region-east"); len(got) != 1 {
		t.Fatalf("其他租户缓冲事件不应被清理: %+v", got)
	}
	// 已成功补传的事件再次补传不会重复发送。
	sent, err = buffer.Flush(context.Background(), "tenant-a", "region-east", sink)
	if err != nil || sent != 0 {
		t.Fatalf("空缓冲补传应为 0: sent=%d err=%v", sent, err)
	}
	delivered := sink.deliveredCount("tenant-a", "region-east")
	if delivered != 2 {
		t.Fatalf("补传总条数应无丢失无重复，实际 %d", delivered)
	}
}

// M3-02/NFR-AVL-02：快照持久化仅保存规则摘要，按租户/区域隔离且文件权限收紧。
func TestFileSnapshotStoreRoundTripAndIsolation(t *testing.T) {
	dir := t.TempDir()
	store := FileSnapshotStore{Dir: dir}
	snapshot := Snapshot{
		Version:    9,
		Checksum:   "c9",
		Rules:      []RuleState{{RuleID: "r1", RuleVersion: 2, Checksum: "rule-c2"}},
		CapturedAt: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC),
	}
	if err := store.Save("tenant-a", "region-east", snapshot); err != nil {
		t.Fatalf("保存快照失败: %v", err)
	}
	if err := store.Save("tenant-a", "region-north", Snapshot{Version: 1}); err != nil {
		t.Fatalf("保存另一区域快照失败: %v", err)
	}
	loaded, ok, err := store.Load("tenant-a", "region-east")
	if err != nil || !ok || loaded.Version != 9 || len(loaded.Rules) != 1 {
		t.Fatalf("加载快照错误: ok=%v snapshot=%+v err=%v", ok, loaded, err)
	}
	other, ok, err := store.Load("tenant-a", "region-north")
	if err != nil || !ok || other.Version != 1 {
		t.Fatalf("区域隔离错误: ok=%v snapshot=%+v err=%v", ok, other, err)
	}
	if _, ok, err := store.Load("tenant-b", "region-east"); err != nil || ok {
		t.Fatalf("不应读取未保存租户快照: ok=%v err=%v", ok, err)
	}
	info, err := os.Stat(filepath.Join(dir, "tenant-a_region-east.json"))
	if err != nil {
		t.Fatalf("快照文件不存在: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("快照文件权限应为 0600，实际 %o", info.Mode().Perm())
	}
}

// M3-02/NFR-AVL-02：对账差异 CSV 可导出并为收尾演练留证。
func TestExportDiffCSV(t *testing.T) {
	report := Report{
		TenantID:       "tenant-a",
		RegionID:       "region-east",
		State:          StateOutOfSync,
		DesiredVersion: 5,
		ActualVersion:  4,
		Diffs: []Diff{
			{RuleID: "r1", Kind: DiffKindDiverged, DesiredVersion: 2, ActualVersion: 1},
			{RuleID: "r2", Kind: DiffKindConflict, DesiredVersion: 3, ActualVersion: 4, RequiresManualConfirm: true},
		},
	}
	out, err := ExportDiffCSV(report)
	if err != nil {
		t.Fatalf("导出 CSV 失败: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("CSV 行数错误: %d\n%s", len(lines), out)
	}
	if !strings.HasPrefix(lines[0], "tenantId,regionId,state") {
		t.Fatalf("CSV 表头错误: %s", lines[0])
	}
	if !strings.Contains(lines[2], "r2,CONFLICT,3,4,true") {
		t.Fatalf("冲突行内容错误: %s", lines[2])
	}
}

// M3-02/NFR-AVL-02：配置校验与告警发送失败的可观测性。
func TestReconcilerValidationAndAlertFailure(t *testing.T) {
	if _, err := NewReconciler(Config{}); err == nil {
		t.Fatalf("缺少租户/区域应校验失败")
	}
	if _, err := NewReconciler(Config{TenantID: "t", RegionID: "r"}); err == nil {
		t.Fatalf("缺少期望/实际来源应校验失败")
	}
	desired := &stubDesired{err: errors.New("down")}
	reconciler, err := NewReconciler(Config{
		TenantID:         "t",
		RegionID:         "r",
		Desired:          desired,
		Actual:           &stubActual{snap: Snapshot{Version: 1}},
		Alerts:           &recordingAlerts{err: errors.New("alert sink down")},
		FailureThreshold: 1,
	})
	if err != nil {
		t.Fatalf("创建对账器失败: %v", err)
	}
	if _, err := reconciler.Reconcile(context.Background()); err == nil {
		t.Fatalf("告警发送失败应返回错误")
	}
}

// M3-02/NFR-AVL-02：5 分钟对账周期的调度循环可启动、周期触发并在取消后退出。
func TestReconcilerRunScheduledInterval(t *testing.T) {
	desired := &stubDesired{snap: Snapshot{Version: 1, Rules: []RuleState{{RuleID: "r1", RuleVersion: 1, Checksum: "c1"}}}}
	actual := &stubActual{snap: Snapshot{Version: 1, Rules: []RuleState{{RuleID: "r1", RuleVersion: 1, Checksum: "c1"}}}}
	reconciler, err := NewReconciler(Config{
		TenantID: "tenant-a",
		RegionID: "region-east",
		Desired:  desired,
		Actual:   actual,
	})
	if err != nil {
		t.Fatalf("创建对账器失败: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	reports := make(chan Report, 8)
	done := make(chan struct{})
	go func() {
		defer close(done)
		reconciler.Run(ctx, 5*time.Millisecond, func(report Report) { reports <- report }, nil)
	}()
	// 立即执行一次 + 至少一次周期触发。
	for i := 0; i < 2; i++ {
		select {
		case report := <-reports:
			if !report.InSync || report.TenantID != "tenant-a" {
				t.Fatalf("周期对账报告不符合预期: %+v", report)
			}
		case <-time.After(time.Second):
			t.Fatalf("等待周期对账超时")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("取消后调度循环未退出")
	}
}

// M3-02/NFR-AVL-02：本地确定性 72 小时断网演练——缓存继续可用、事件不丢不重、
// 连续失败仅告警一次、恢复后 5 分钟内完成对账并可导出差异，冲突人工确认不重复处置。
func TestOfflineAutonomyDrill72Hours(t *testing.T) {
	base := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	now := base
	clock := func() time.Time { return now }

	desired := &stubDesired{snap: Snapshot{
		Version: 5,
		Rules:   []RuleState{{RuleID: "R-USB-001", RuleVersion: 3, Checksum: "c3"}},
	}}
	actual := &stubActual{snap: Snapshot{
		Version: 5,
		Rules:   []RuleState{{RuleID: "R-USB-001", RuleVersion: 3, Checksum: "c3"}},
	}}
	alerts := &recordingAlerts{}
	store := FileSnapshotStore{Dir: t.TempDir()}
	reconciler, err := NewReconciler(Config{
		TenantID: "tenant-a",
		RegionID: "region-east",
		Desired:  desired,
		Actual:   actual,
		Cache:    store,
		Alerts:   alerts,
		Clock:    clock,
	})
	if err != nil {
		t.Fatalf("创建对账器失败: %v", err)
	}
	if report, err := reconciler.Reconcile(context.Background()); err != nil || !report.InSync {
		t.Fatalf("断网前基线对账失败: report=%+v err=%v", report, err)
	}

	// 断网 72 小时：每 5 分钟尝试对账一次，期间继续本地缓冲审计/Outbox 事件。
	desired.err = errors.New("center unreachable")
	buffer := NewOfflineBuffer()
	var offlineEventTimes []time.Time
	offlineStart := now
	const interval = 5 * time.Minute
	const offlineDuration = 72 * time.Hour
	for elapsed := time.Duration(0); elapsed < offlineDuration; elapsed += interval {
		now = offlineStart.Add(elapsed)
		if elapsed == 0 || elapsed == 36*time.Hour || elapsed == offlineDuration-interval {
			eventID := "evt-" + now.Format("20060102T1504")
			event := BufferedEvent{
				ID: eventID, TenantID: "tenant-a", RegionID: "region-east",
				Kind: "AUDIT", Payload: "payload-" + eventID, CreatedAt: now,
			}
			if err := buffer.Append(event); err != nil {
				t.Fatalf("断网缓冲事件失败: %v", err)
			}
			offlineEventTimes = append(offlineEventTimes, now)
		}
		report, err := reconciler.Reconcile(context.Background())
		if err != nil {
			t.Fatalf("断网期间对账不应返回致命错误: %v", err)
		}
		if report.State != StateOffline || report.CachedVersion != 5 {
			t.Fatalf("断网期间应保持缓存版本 5: %+v", report)
		}
	}
	if len(alerts.items) != 1 || alerts.items[0].Kind != "RECONCILE_FAILED" {
		t.Fatalf("断网期间连续失败应仅升级告警一次: %+v", alerts.items)
	}

	// 恢复：中心版本推进到 6，区域实际仍为 5；恢复后 1 分钟内完成对账并补传事件。
	now = offlineStart.Add(offlineDuration + time.Minute)
	desired.err = nil
	desired.snap = Snapshot{
		Version: 6,
		Rules:   []RuleState{{RuleID: "R-USB-001", RuleVersion: 4, Checksum: "c4"}},
	}
	sink := &flakySink{}
	sent, err := buffer.Flush(context.Background(), "tenant-a", "region-east", sink)
	if err != nil || sent != len(offlineEventTimes) {
		t.Fatalf("恢复后补传失败: sent=%d err=%v", sent, err)
	}
	report, err := reconciler.Reconcile(context.Background())
	if err != nil {
		t.Fatalf("恢复对账失败: %v", err)
	}
	if report.OfflineDuration > offlineDuration+5*time.Minute {
		t.Fatalf("恢复对账超过 5 分钟窗口: %s", report.OfflineDuration)
	}
	if report.State != StateOutOfSync || len(report.Diffs) != 1 || report.Diffs[0].Kind != DiffKindDiverged {
		t.Fatalf("恢复后应识别规则版本落后: %+v", report)
	}
	if report.CachedVersion != 6 {
		t.Fatalf("恢复后缓存应更新到中心版本 6: %+v", report)
	}
	recoveryDuration := report.OfflineDuration
	diffCSV, err := ExportDiffCSV(report)
	if err != nil || !strings.Contains(diffCSV, "R-USB-001,DIVERGED") {
		t.Fatalf("差异导出不符合预期: err=%v csv=%s", err, diffCSV)
	}

	// 区域追平后对账一致；随后出现冲突需要人工确认且重复确认幂等。
	actual.snap = desired.snap.Clone()
	if report, err := reconciler.Reconcile(context.Background()); err != nil || !report.InSync || report.State != StateOnline {
		t.Fatalf("追平后对账应一致: report=%+v err=%v", report, err)
	}
	actual.snap = Snapshot{
		Version: 6,
		Rules:   []RuleState{{RuleID: "R-USB-001", RuleVersion: 5, Checksum: "local-c5"}},
	}
	if report, err := reconciler.Reconcile(context.Background()); err != nil || report.State != StateOutOfSync {
		t.Fatalf("冲突对账失败: report=%+v err=%v", report, err)
	}
	pending := reconciler.PendingConflicts()
	if len(pending) != 1 || !pending[0].Diff.RequiresManualConfirm {
		t.Fatalf("冲突未入人工确认队列: %+v", pending)
	}
	if _, err := reconciler.ConfirmConflict("R-USB-001", "sre@example.com"); err != nil {
		t.Fatalf("人工确认失败: %v", err)
	}
	if _, err := reconciler.ConfirmConflict("R-USB-001", "sre@example.com"); err != nil {
		t.Fatalf("重复确认应幂等: %v", err)
	}
	if len(reconciler.PendingConflicts()) != 0 {
		t.Fatalf("确认后冲突队列应清空")
	}
	t.Logf("M3-02 本地 72h 断网演练通过: offline=%s events=%d alerts=%d state=%s",
		recoveryDuration, sent, len(alerts.items), StateOnline)
}

// M3-02/NFR-AVL-02：对账运行态（离线计数/告警标记/冲突队列）在数据面重启后恢复。
func TestAutonomyRuntimeStatePersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	desired := &stubDesired{snap: Snapshot{
		Version: 2,
		Rules:   []RuleState{{RuleID: "r1", RuleVersion: 1, Checksum: "c1"}},
	}}
	actual := &stubActual{snap: Snapshot{
		Version: 2,
		Rules:   []RuleState{{RuleID: "r1", RuleVersion: 2, Checksum: "c2"}},
	}}
	alerts := &recordingAlerts{}
	newReconciler := func() *Reconciler {
		t.Helper()
		reconciler, err := NewReconciler(Config{
			TenantID: "tenant-a",
			RegionID: "region-east",
			Desired:  desired,
			Actual:   actual,
			State:    FileStateStore{Dir: dir},
			Alerts:   alerts,
			Clock:    func() time.Time { return now },
		})
		if err != nil {
			t.Fatalf("创建对账器失败: %v", err)
		}
		return reconciler
	}

	first := newReconciler()
	desired.err = errors.New("center unreachable")
	for i := 1; i <= 2; i++ {
		report, err := first.Reconcile(context.Background())
		if err != nil || report.ConsecutiveFailures != i || report.State != StateOffline {
			t.Fatalf("第 %d 次离线对账不符合预期: report=%+v err=%v", i, report, err)
		}
		now = now.Add(5 * time.Minute)
	}
	if len(alerts.items) != 0 {
		t.Fatalf("未达阈值不应告警: %+v", alerts.items)
	}

	// 重启后继续计数，达到阈值应触发且仅触发一次升级告警。
	second := newReconciler()
	report, err := second.Reconcile(context.Background())
	if err != nil || report.ConsecutiveFailures != 3 || !report.AlertRaised || len(alerts.items) != 1 {
		t.Fatalf("重启后第 3 次失败告警不符合预期: report=%+v alerts=%+v err=%v", report, alerts.items, err)
	}
	third := newReconciler()
	report, err = third.Reconcile(context.Background())
	if err != nil || report.ConsecutiveFailures != 4 || report.AlertRaised || len(alerts.items) != 1 {
		t.Fatalf("重启后既有告警标记未恢复: report=%+v alerts=%+v err=%v", report, alerts.items, err)
	}

	// 恢复在线并产生冲突；确认前后均跨重启保留冲突状态，同一冲突不重复入队。
	desired.err = nil
	now = now.Add(5 * time.Minute)
	desired.snap = Snapshot{Version: 3, Rules: []RuleState{{RuleID: "r1", RuleVersion: 3, Checksum: "c3"}}}
	actual.snap = Snapshot{Version: 3, Rules: []RuleState{{RuleID: "r1", RuleVersion: 4, Checksum: "c4"}}}
	if report, err := third.Reconcile(context.Background()); err != nil || report.State != StateOutOfSync || len(report.Diffs) != 1 {
		t.Fatalf("冲突对账不符合预期: report=%+v err=%v", report, err)
	}
	fourth := newReconciler()
	pending := fourth.PendingConflicts()
	if len(pending) != 1 || pending[0].Diff.RuleID != "r1" {
		t.Fatalf("重启后待确认冲突未恢复: %+v", pending)
	}
	if _, err := fourth.ConfirmConflict("r1", "sre@example.com"); err != nil {
		t.Fatalf("确认冲突失败: %v", err)
	}
	fifth := newReconciler()
	if len(fifth.PendingConflicts()) != 0 {
		t.Fatalf("重启后已确认冲突不应回到待处理: %+v", fifth.PendingConflicts())
	}
	confirmed, err := fifth.ConfirmConflict("r1", "other@example.com")
	if err != nil || confirmed.ConfirmedBy != "sre@example.com" {
		t.Fatalf("重启后重复确认应保持首次确认结果: item=%+v err=%v", confirmed, err)
	}
	if _, err := fifth.Reconcile(context.Background()); err != nil {
		t.Fatalf("重复对账失败: %v", err)
	}
	if len(fifth.PendingConflicts()) != 0 {
		t.Fatalf("已确认冲突不应因重复对账重新入队: %+v", fifth.PendingConflicts())
	}
}

// M3-02/NFR-AVL-02：离线缓冲文件持久化，重启后保留未补传事件且补传后清空。
func TestFileOfflineBufferPersistsAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "offline-buffer.json")
	base := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	buffer, err := NewFileOfflineBuffer(path)
	if err != nil {
		t.Fatalf("创建文件离线缓冲失败: %v", err)
	}
	events := []BufferedEvent{
		{ID: "e1", TenantID: "tenant-a", RegionID: "region-east", Kind: "AUDIT", Payload: "p1", CreatedAt: base},
		{ID: "e2", TenantID: "tenant-a", RegionID: "region-east", Kind: "EVENT", Payload: "p2", CreatedAt: base.Add(time.Second)},
	}
	for _, event := range events {
		if err := buffer.Append(event); err != nil {
			t.Fatalf("追加缓冲事件失败: %v", err)
		}
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("离线缓冲文件或权限错误: info=%v err=%v", info, err)
	}

	reloaded, err := NewFileOfflineBuffer(path)
	if err != nil {
		t.Fatalf("重启加载离线缓冲失败: %v", err)
	}
	pending := reloaded.Pending("tenant-a", "region-east")
	if len(pending) != 2 || pending[0].ID != "e1" || pending[1].ID != "e2" {
		t.Fatalf("重启后缓冲事件未恢复: %+v", pending)
	}
	sink := &flakySink{}
	if sent, err := reloaded.Flush(context.Background(), "tenant-a", "region-east", sink); err != nil || sent != 2 {
		t.Fatalf("补传失败: sent=%d err=%v", sent, err)
	}
	afterFlush, err := NewFileOfflineBuffer(path)
	if err != nil {
		t.Fatalf("补传后加载离线缓冲失败: %v", err)
	}
	if len(afterFlush.Pending("tenant-a", "region-east")) != 0 {
		t.Fatalf("补传后缓冲应清空")
	}
}

type stubDesired struct {
	snap Snapshot
	err  error
}

func (s *stubDesired) Fetch(context.Context) (Snapshot, error) {
	if s.err != nil {
		return Snapshot{}, s.err
	}
	return s.snap.Clone(), nil
}

type stubActual struct {
	snap Snapshot
	err  error
}

func (s *stubActual) Current(context.Context) (Snapshot, error) {
	if s.err != nil {
		return Snapshot{}, s.err
	}
	return s.snap.Clone(), nil
}

type recordingAlerts struct {
	items []EscalationAlert
	err   error
}

func (r *recordingAlerts) Escalate(_ context.Context, alert EscalationAlert) error {
	if r.err != nil {
		return r.err
	}
	r.items = append(r.items, alert)
	return nil
}

type flakySink struct {
	failOnCall int
	calls      int
	delivered  []BufferedEvent
}

func (s *flakySink) Send(_ context.Context, event BufferedEvent) error {
	s.calls++
	if s.failOnCall > 0 && s.calls == s.failOnCall {
		return errors.New("temporary failure")
	}
	s.delivered = append(s.delivered, event)
	return nil
}

func (s *flakySink) deliveredCount(tenantID, regionID string) int {
	count := 0
	seen := make(map[string]bool)
	for _, event := range s.delivered {
		if event.TenantID == tenantID && event.RegionID == regionID {
			if seen[event.ID] {
				// 重复投递被统计为额外条数，以便断言无重复。
				count++
				continue
			}
			seen[event.ID] = true
			count++
		}
	}
	return count
}
