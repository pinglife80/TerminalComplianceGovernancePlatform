package enforcement

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

var _ ConfigSnapshotAuditWriter = (*PostgresAuditWriter)(nil)

// RecordConfigSnapshotCreated 将设备配置快照写入追加到区域审计链，按 snapshot_id 幂等。
func (w *PostgresAuditWriter) RecordConfigSnapshotCreated(
	ctx context.Context, scope CommandScope, actor string, snapshot ConfigSnapshot,
) error {
	before, err := json.Marshal(map[string]any{
		"device_id_hash": snapshot.DeviceIDHash,
		"source":         snapshot.Source,
	})
	if err != nil {
		return fmt.Errorf("enforcement: encode config snapshot audit before state: %w", err)
	}
	after, err := json.Marshal(map[string]any{
		"snapshot_id":    snapshot.SnapshotID,
		"device_id_hash": snapshot.DeviceIDHash,
		"source":         snapshot.Source,
		"command_id":     snapshot.CommandID,
		"checksum":       snapshot.Checksum,
		"entry_count":    snapshot.EntryCount,
		"label":          snapshot.Label,
		"reason":         snapshot.Reason,
	})
	if err != nil {
		return fmt.Errorf("enforcement: encode config snapshot audit after state: %w", err)
	}
	occurredAt := snapshot.CapturedAt.UTC()
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	return w.writeAudit(ctx, scope, actor, "device.config_snapshot.create",
		"device:"+snapshot.DeviceIDHash, before, after, "SUCCESS", "", occurredAt,
		func(ctx context.Context, tx pgx.Tx) (bool, error) {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (
				SELECT 1 FROM audit_record
				WHERE tenant_id = $1 AND chain_scope = $2 AND resource = $3 AND action = $4
				  AND after_state->>'snapshot_id' = $5)`,
				scope.TenantID, "region:"+scope.RegionID,
				"device:"+snapshot.DeviceIDHash,
				"device.config_snapshot.create", snapshot.SnapshotID).Scan(&exists); err != nil {
				return false, err
			}
			return exists, nil
		})
}

// RecordConfigSnapshotRestored 将一键恢复写入区域审计链，按恢复前快照 ID 幂等。
func (w *PostgresAuditWriter) RecordConfigSnapshotRestored(
	ctx context.Context,
	scope CommandScope,
	actor string,
	preRestore ConfigSnapshot,
	snapshot ConfigSnapshot,
	result ConfigSnapshotRestoreResult,
) error {
	before, err := json.Marshal(map[string]any{
		"snapshot_id":          snapshot.SnapshotID,
		"device_id_hash":       snapshot.DeviceIDHash,
		"pre_restore_snap_id":  preRestore.SnapshotID,
		"pre_restore_checksum": preRestore.Checksum,
		"pre_restore_entries":  preRestore.EntryCount,
	})
	if err != nil {
		return fmt.Errorf("enforcement: encode config snapshot restore before state: %w", err)
	}
	after, err := json.Marshal(map[string]any{
		"snapshot_id":             snapshot.SnapshotID,
		"device_id_hash":          snapshot.DeviceIDHash,
		"pre_restore_snapshot_id": result.PreRestoreSnapshotID,
		"checksum":                snapshot.Checksum,
		"entry_count":             snapshot.EntryCount,
		"verified":                result.Verified,
		"reason":                  result.Reason,
		"restored_by":             result.RestoredBy,
	})
	if err != nil {
		return fmt.Errorf("enforcement: encode config snapshot restore after state: %w", err)
	}
	auditResult := "SUCCESS"
	if !result.Verified {
		auditResult = "FAILURE"
	}
	occurredAt := result.RestoredAt.UTC()
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	return w.writeAudit(ctx, scope, actor, "device.config_snapshot.restore",
		"device:"+snapshot.DeviceIDHash, before, after, auditResult, "", occurredAt,
		func(ctx context.Context, tx pgx.Tx) (bool, error) {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (
				SELECT 1 FROM audit_record
				WHERE tenant_id = $1 AND chain_scope = $2 AND resource = $3 AND action = $4
				  AND after_state->>'pre_restore_snapshot_id' = $5)`,
				scope.TenantID, "region:"+scope.RegionID,
				"device:"+snapshot.DeviceIDHash,
				"device.config_snapshot.restore", result.PreRestoreSnapshotID).Scan(&exists); err != nil {
				return false, err
			}
			return exists, nil
		})
}
