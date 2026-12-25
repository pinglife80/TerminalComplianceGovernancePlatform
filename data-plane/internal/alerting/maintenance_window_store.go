package alerting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ListMaintenanceWindows 查询当前租户/区域全部告警静默/维护窗口（按开始时间排序）。
func (s *PostgresStore) ListMaintenanceWindows(
	ctx context.Context, scope Scope,
) ([]MaintenanceWindow, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `
		SELECT window_id, name, starts_at, ends_at, sources, levels, kinds, note, created_by
		FROM alert_maintenance_window
		WHERE tenant_id = $1 AND region_id = $2
		ORDER BY starts_at, window_id`, scope.TenantID, scope.RegionID)
	if err != nil {
		return nil, fmt.Errorf("alerting: list maintenance windows: %w", err)
	}
	defer rows.Close()
	windows := []MaintenanceWindow{}
	for rows.Next() {
		window, err := scanMaintenanceWindow(rows)
		if err != nil {
			return nil, err
		}
		windows = append(windows, window)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return windows, nil
}

// CreateMaintenanceWindow 持久化维护窗口；同一区域由 window_id 唯一。
func (s *PostgresStore) CreateMaintenanceWindow(
	ctx context.Context, scope Scope, window MaintenanceWindow, actor string,
) (MaintenanceWindow, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return MaintenanceWindow{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	sources, err := json.Marshal(sourceStrings(window.Sources))
	if err != nil {
		return MaintenanceWindow{}, err
	}
	levels, err := json.Marshal(levelStrings(window.Levels))
	if err != nil {
		return MaintenanceWindow{}, err
	}
	kinds, err := json.Marshal(window.Kinds)
	if err != nil {
		return MaintenanceWindow{}, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO alert_maintenance_window (
			window_id, tenant_id, region_id, name, starts_at, ends_at,
			sources, levels, kinds, note, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8::jsonb, $9::jsonb, $10, $11)`,
		window.ID, scope.TenantID, scope.RegionID, window.Name,
		window.StartsAt.UTC(), window.EndsAt.UTC(), string(sources), string(levels),
		string(kinds), window.Note, actor)
	if err != nil {
		return MaintenanceWindow{}, fmt.Errorf("alerting: create maintenance window: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return MaintenanceWindow{}, err
	}
	window.CreatedBy = actor
	return window, nil
}

// DeleteMaintenanceWindow 删除指定窗口；不存在返回 false。
func (s *PostgresStore) DeleteMaintenanceWindow(
	ctx context.Context, scope Scope, windowID string,
) (bool, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		DELETE FROM alert_maintenance_window
		WHERE tenant_id = $1 AND region_id = $2 AND window_id = $3`,
		scope.TenantID, scope.RegionID, windowID)
	if err != nil {
		return false, fmt.Errorf("alerting: delete maintenance window: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func scanMaintenanceWindow(row pgx.Row) (MaintenanceWindow, error) {
	var window MaintenanceWindow
	var sourcesRaw, levelsRaw, kindsRaw []byte
	if err := row.Scan(
		&window.ID, &window.Name, &window.StartsAt, &window.EndsAt,
		&sourcesRaw, &levelsRaw, &kindsRaw, &window.Note, &window.CreatedBy,
	); err != nil {
		return MaintenanceWindow{}, fmt.Errorf("alerting: scan maintenance window: %w", err)
	}
	var sources, levels, kinds []string
	if len(sourcesRaw) > 0 {
		if err := json.Unmarshal(sourcesRaw, &sources); err != nil {
			return MaintenanceWindow{}, errors.New("alerting: invalid maintenance window sources")
		}
	}
	if len(levelsRaw) > 0 {
		if err := json.Unmarshal(levelsRaw, &levels); err != nil {
			return MaintenanceWindow{}, errors.New("alerting: invalid maintenance window levels")
		}
	}
	if len(kindsRaw) > 0 {
		if err := json.Unmarshal(kindsRaw, &kinds); err != nil {
			return MaintenanceWindow{}, errors.New("alerting: invalid maintenance window kinds")
		}
	}
	window.Sources = make([]Source, 0, len(sources))
	for _, item := range sources {
		window.Sources = append(window.Sources, Source(item))
	}
	window.Levels = make([]Level, 0, len(levels))
	for _, item := range levels {
		window.Levels = append(window.Levels, Level(item))
	}
	window.Kinds = kinds
	window.StartsAt = window.StartsAt.UTC()
	window.EndsAt = window.EndsAt.UTC()
	return window, nil
}

func sourceStrings(sources []Source) []string {
	out := make([]string, 0, len(sources))
	for _, item := range sources {
		out = append(out, string(item))
	}
	return out
}

func levelStrings(levels []Level) []string {
	out := make([]string, 0, len(levels))
	for _, item := range levels {
		out = append(out, string(item))
	}
	return out
}
