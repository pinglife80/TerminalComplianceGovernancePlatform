package enforcement_test

import (
	"context"
	"errors"
	"testing"

	"github.com/tcgp/data-plane/internal/enforcement"
)

// FR-ENF-07：V23 配置快照持久化、跨租户隔离、区域审计链与恢复前自动快照。
func TestPostgresConfigSnapshotStoreAndAudit(t *testing.T) {
	pool := enforcementIntegrationPool(t)
	scope := randomCommandScope(t)
	ctx := context.Background()
	simulator := enforcement.NewSimulator()
	if _, err := simulator.Apply(ctx, persistentAction(scope)); err != nil {
		t.Fatalf("seed device state: %v", err)
	}
	store := enforcement.NewPostgresSnapshotStore(pool)
	audit := enforcement.NewPostgresAuditWriter(pool)
	service := enforcement.NewConfigSnapshotService(simulator, store, audit)

	baseline, err := service.Capture(ctx, scope, testDevice, "PG 基线", "集成快照", "pg-operator")
	if err != nil {
		t.Fatalf("capture: %v", err)
	}
	if baseline.EntryCount != 1 || baseline.CapturedAt.IsZero() {
		t.Fatalf("unexpected baseline snapshot: %+v", baseline)
	}

	preEntries := []enforcement.ACLEntry{{Action: "DENY", Value: "192.0.2.0/24"}}
	preCommand, err := service.CapturePreCommand(ctx, scope, testDevice, "cmd-pg-pre-1", preEntries)
	if err != nil {
		t.Fatalf("capture pre-command: %v", err)
	}
	duplicate, err := service.CapturePreCommand(ctx, scope, testDevice, "cmd-pg-pre-1", preEntries)
	if err != nil || duplicate.SnapshotID != preCommand.SnapshotID {
		t.Fatalf("duplicate pre-command = %+v err=%v", duplicate, err)
	}

	list, err := service.List(ctx, scope, testDevice)
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %+v err=%v", list, err)
	}

	otherScope := randomCommandScope(t)
	otherList, err := service.List(ctx, otherScope, testDevice)
	if err != nil || len(otherList) != 0 {
		t.Fatalf("cross-tenant list = %+v err=%v", otherList, err)
	}
	if _, err := service.Diff(ctx, otherScope, testDevice, baseline.SnapshotID, "current"); !errors.Is(err, enforcement.ErrSnapshotNotFound) {
		t.Fatalf("cross-tenant diff err = %v", err)
	}
	if _, err := service.Restore(ctx, otherScope, testDevice, baseline.SnapshotID, "", "other"); !errors.Is(err, enforcement.ErrSnapshotNotFound) {
		t.Fatalf("cross-tenant restore err = %v", err)
	}

	drifted := persistentAction(scope)
	drifted.ActionType = enforcement.ActionQuarantine
	drifted.Target = ""
	drifted.CommandID = enforcement.CommandID(
		drifted.DeviceIDHash, drifted.ActionType, drifted.Target, drifted.RuleVersion)
	if _, err := simulator.Apply(ctx, drifted); err != nil {
		t.Fatalf("apply drift: %v", err)
	}
	diff, err := service.Diff(ctx, scope, testDevice, baseline.SnapshotID, "current")
	if err != nil || diff.Identical || len(diff.Added) != 1 {
		t.Fatalf("diff current = %+v err=%v", diff, err)
	}

	restore, err := service.Restore(ctx, scope, testDevice, baseline.SnapshotID, "PG 恢复", "pg-restorer")
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if !restore.Verified || restore.PreRestoreSnapshotID == "" {
		t.Fatalf("restore result = %+v", restore)
	}
	list, err = service.List(ctx, scope, testDevice)
	if err != nil || len(list) != 3 {
		t.Fatalf("list after restore = %+v err=%v", list, err)
	}

	rows := auditRowsForScope(t, pool, scope)
	createCount, restoreCount := 0, 0
	for _, row := range rows {
		switch row.action {
		case "device.config_snapshot.create":
			createCount++
		case "device.config_snapshot.restore":
			restoreCount++
			if row.result != "SUCCESS" || row.resource != "device:"+testDevice ||
				row.afterState == "" {
				t.Fatalf("restore audit row = %+v", row)
			}
		}
	}
	if createCount != 3 || restoreCount != 1 {
		t.Fatalf("audit counts create=%d restore=%d rows=%+v", createCount, restoreCount, rows)
	}

	// 无会话租户/区域上下文时 FORCE RLS 必须返回 0 行。
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin raw query: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var visible int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM device_config_snapshot`).Scan(&visible); err != nil {
		t.Fatalf("raw count: %v", err)
	}
	if visible != 0 {
		t.Fatalf("unscoped snapshot rows visible = %d, want 0", visible)
	}
}
