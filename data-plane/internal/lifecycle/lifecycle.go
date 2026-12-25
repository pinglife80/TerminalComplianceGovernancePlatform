// Package lifecycle 维护终端在线状态机：UNKNOWN → ONLINE(ACTIVE) → STALE(>5m) →
// OFFLINE(INACTIVE, >24h) → ARCHIVED(>90d)（FR-IDN-04、系统设计 §5.3）。
package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// OnlineWindow 内上报视为在线；超过 5 分钟进入 STALE。
	OnlineWindow = 5 * time.Minute
	// StaleWindow 内视为失联（STALE）；超过 24 小时进入 OFFLINE。
	StaleWindow = 24 * time.Hour
	// ArchiveWindow 内视为离线；超过 90 天进入 ARCHIVED。
	ArchiveWindow = 90 * 24 * time.Hour
)

// Scope 限制一次数据库操作只能访问一个租户与区域。
type Scope struct {
	TenantID string
	RegionID string
}

// Evaluate 根据当前状态、最近上报时间与指定时钟计算目标状态。
// QUARANTINED/BLOCKED 等处置态在 90 天内保持不变，超过 90 天未上报归档。
func Evaluate(status string, lastSeen *time.Time, now time.Time) string {
	if lastSeen == nil || lastSeen.IsZero() {
		return "UNKNOWN"
	}
	age := now.Sub(*lastSeen)
	if age > ArchiveWindow {
		return "ARCHIVED"
	}
	switch status {
	case "QUARANTINED", "BLOCKED":
		return status
	}
	switch {
	case age <= OnlineWindow:
		return "ACTIVE"
	case age <= StaleWindow:
		return "STALE"
	default:
		return "INACTIVE"
	}
}

// SweepResult 是一次生命周期扫描的迁移计数（按目标数据库状态聚合）。
type SweepResult struct {
	Transitioned int
	Transitions  map[string]int
}

// Sweeper 批量推进区域内设备的在线状态。
type Sweeper struct {
	pool *pgxpool.Pool
}

func NewSweeper(pool *pgxpool.Pool) *Sweeper {
	return &Sweeper{pool: pool}
}

// Sweep 在租户/区域作用域内更新与时钟不一致的设备状态，并返回迁移计数。
func (s *Sweeper) Sweep(ctx context.Context, scope Scope, now time.Time) (SweepResult, error) {
	if s == nil || s.pool == nil {
		return SweepResult{}, errors.New("lifecycle: sweeper requires a pool")
	}
	if scope.TenantID == "" || scope.RegionID == "" {
		return SweepResult{}, errors.New("lifecycle: tenant and region scope are required")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return SweepResult{}, fmt.Errorf("lifecycle: begin sweep: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		return SweepResult{}, fmt.Errorf("lifecycle: set sweep scope: %w", err)
	}
	rows, err := tx.Query(ctx, `
		WITH candidates AS (
			SELECT id, status,
				CASE
					WHEN last_seen IS NULL THEN 'UNKNOWN'
					WHEN last_seen < $3::timestamptz - interval '90 days' THEN 'ARCHIVED'
					WHEN status IN ('QUARANTINED', 'BLOCKED') THEN status
					WHEN last_seen >= $3::timestamptz - interval '5 minutes' THEN 'ACTIVE'
					WHEN last_seen >= $3::timestamptz - interval '24 hours' THEN 'STALE'
					ELSE 'INACTIVE'
				END AS target_status
			FROM device
			WHERE tenant_id = $1 AND region_id = $2 AND deleted_at IS NULL
		)
		UPDATE device d SET
			status = c.target_status,
			updated_at = now(),
			updated_by = 'device-lifecycle',
			version = d.version + 1
		FROM candidates c
		WHERE d.id = c.id AND d.status <> c.target_status
		RETURNING c.target_status`, scope.TenantID, scope.RegionID, now.UTC())
	if err != nil {
		return SweepResult{}, fmt.Errorf("lifecycle: sweep device status: %w", err)
	}
	defer rows.Close()
	result := SweepResult{Transitions: make(map[string]int)}
	for rows.Next() {
		var target string
		if err := rows.Scan(&target); err != nil {
			return SweepResult{}, fmt.Errorf("lifecycle: scan transition: %w", err)
		}
		result.Transitioned++
		result.Transitions[target]++
	}
	if err := rows.Err(); err != nil {
		return SweepResult{}, fmt.Errorf("lifecycle: iterate transitions: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return SweepResult{}, fmt.Errorf("lifecycle: commit sweep: %w", err)
	}
	return result, nil
}
