package alerting

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func hexDecodeHash(value string) ([]byte, error) {
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != 32 {
		return nil, invalidInput("deviceIdHash 必须为 64 位小写十六进制")
	}
	return decoded, nil
}

func encodeHash(value []byte) string {
	return hex.EncodeToString(value)
}

const suppressionRuleColumns = `suppression_id, name, device_id_hash, rule_id, action_type,
	sources, levels, kinds, enabled, starts_at, ends_at, note, created_by`

// ListSuppressionRules 查询当前租户/区域全部抑制规则。
func (s *PostgresStore) ListSuppressionRules(ctx context.Context, scope Scope) ([]SuppressionRule, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT `+suppressionRuleColumns+`
		FROM alert_suppression_rule
		WHERE tenant_id = $1 AND region_id = $2
		ORDER BY suppression_id`, scope.TenantID, scope.RegionID)
	if err != nil {
		return nil, fmt.Errorf("alerting: list suppression rules: %w", err)
	}
	defer rows.Close()
	rules := []SuppressionRule{}
	for rows.Next() {
		rule, err := scanSuppressionRule(rows)
		if err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return rules, nil
}

// ListActiveSuppressionRules 查询给定时刻生效的抑制规则，用于告警记录时评估。
func (s *PostgresStore) ListActiveSuppressionRules(
	ctx context.Context, scope Scope, now time.Time,
) ([]SuppressionRule, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadOnly)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT `+suppressionRuleColumns+`
		FROM alert_suppression_rule
		WHERE tenant_id = $1 AND region_id = $2 AND enabled
		  AND (starts_at IS NULL OR starts_at <= $3)
		  AND (ends_at IS NULL OR ends_at > $3)
		ORDER BY suppression_id`, scope.TenantID, scope.RegionID, now.UTC())
	if err != nil {
		return nil, fmt.Errorf("alerting: list active suppression rules: %w", err)
	}
	defer rows.Close()
	rules := []SuppressionRule{}
	for rows.Next() {
		rule, err := scanSuppressionRule(rows)
		if err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return rules, nil
}

// CreateSuppressionRule 持久化抑制规则。
func (s *PostgresStore) CreateSuppressionRule(
	ctx context.Context, scope Scope, rule SuppressionRule, actor string,
) (SuppressionRule, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return SuppressionRule{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	sources, err := json.Marshal(sourceStrings(rule.Sources))
	if err != nil {
		return SuppressionRule{}, err
	}
	levels, err := json.Marshal(levelStrings(rule.Levels))
	if err != nil {
		return SuppressionRule{}, err
	}
	kinds, err := json.Marshal(rule.Kinds)
	if err != nil {
		return SuppressionRule{}, err
	}
	var deviceHash any
	if rule.DeviceIDHash != "" {
		raw, err := hexDecodeHash(rule.DeviceIDHash)
		if err != nil {
			return SuppressionRule{}, err
		}
		deviceHash = raw
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO alert_suppression_rule (
			suppression_id, tenant_id, region_id, name, device_id_hash, rule_id, action_type,
			sources, levels, kinds, enabled, starts_at, ends_at, note, created_by)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), NULLIF($7, ''),
			$8::jsonb, $9::jsonb, $10::jsonb, $11, $12, $13, $14, $15)`,
		rule.ID, scope.TenantID, scope.RegionID, rule.Name, deviceHash,
		rule.RuleID, rule.ActionType, string(sources), string(levels), string(kinds),
		rule.Enabled, rule.StartsAt, rule.EndsAt, rule.Note, actor)
	if err != nil {
		return SuppressionRule{}, fmt.Errorf("alerting: create suppression rule: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return SuppressionRule{}, err
	}
	rule.CreatedBy = actor
	return rule, nil
}

// DeleteSuppressionRule 删除指定规则；不存在返回 false。
func (s *PostgresStore) DeleteSuppressionRule(
	ctx context.Context, scope Scope, ruleID string,
) (bool, error) {
	tx, err := s.scopedTx(ctx, scope, pgx.ReadWrite)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		DELETE FROM alert_suppression_rule
		WHERE tenant_id = $1 AND region_id = $2 AND suppression_id = $3`,
		scope.TenantID, scope.RegionID, ruleID)
	if err != nil {
		return false, fmt.Errorf("alerting: delete suppression rule: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func scanSuppressionRule(row pgx.Row) (SuppressionRule, error) {
	var rule SuppressionRule
	var deviceHash []byte
	var ruleID, actionType *string
	var sourcesRaw, levelsRaw, kindsRaw []byte
	var startsAt, endsAt *time.Time
	if err := row.Scan(
		&rule.ID, &rule.Name, &deviceHash, &ruleID, &actionType,
		&sourcesRaw, &levelsRaw, &kindsRaw, &rule.Enabled,
		&startsAt, &endsAt, &rule.Note, &rule.CreatedBy,
	); err != nil {
		return SuppressionRule{}, fmt.Errorf("alerting: scan suppression rule: %w", err)
	}
	if len(deviceHash) > 0 {
		rule.DeviceIDHash = encodeHash(deviceHash)
	}
	if ruleID != nil {
		rule.RuleID = *ruleID
	}
	if actionType != nil {
		rule.ActionType = *actionType
	}
	if len(sourcesRaw) > 0 {
		var sources []string
		if err := json.Unmarshal(sourcesRaw, &sources); err != nil {
			return SuppressionRule{}, errors.New("alerting: invalid suppression rule sources")
		}
		rule.Sources = make([]Source, 0, len(sources))
		for _, item := range sources {
			rule.Sources = append(rule.Sources, Source(item))
		}
	}
	if len(levelsRaw) > 0 {
		var levels []string
		if err := json.Unmarshal(levelsRaw, &levels); err != nil {
			return SuppressionRule{}, errors.New("alerting: invalid suppression rule levels")
		}
		rule.Levels = make([]Level, 0, len(levels))
		for _, item := range levels {
			rule.Levels = append(rule.Levels, Level(item))
		}
	}
	if len(kindsRaw) > 0 {
		if err := json.Unmarshal(kindsRaw, &rule.Kinds); err != nil {
			return SuppressionRule{}, errors.New("alerting: invalid suppression rule kinds")
		}
	}
	if startsAt != nil {
		utc := startsAt.UTC()
		rule.StartsAt = &utc
	}
	if endsAt != nil {
		utc := endsAt.UTC()
		rule.EndsAt = &utc
	}
	return rule, nil
}
