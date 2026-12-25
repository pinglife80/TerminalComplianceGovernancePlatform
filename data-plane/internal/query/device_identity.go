package query

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// DeviceIdentityBinding 是设备 IP/MAC/主机名绑定历史（L3 脱敏展示，FR-IDN-04）。
type DeviceIdentityBinding struct {
	Field       string    `json:"field"`
	ValueMasked string    `json:"valueMasked"`
	Source      string    `json:"source"`
	Weight      float64   `json:"weight"`
	ObservedAt  time.Time `json:"observedAt"`
}

// DeviceIdentityHistoryLister 提供设备绑定历史只读查询。
type DeviceIdentityHistoryLister interface {
	ListDeviceIdentityHistory(
		context.Context, Scope, string, int,
	) ([]DeviceIdentityBinding, error)
}

// ListDeviceIdentityHistory 返回指定设备的绑定历史（按观测时间倒序，值仅脱敏展示）。
func (s *PostgresStore) ListDeviceIdentityHistory(
	ctx context.Context, scope Scope, deviceHash string, limit int,
) ([]DeviceIdentityBinding, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	hashBytes, err := hex.DecodeString(strings.ToLower(strings.TrimSpace(deviceHash)))
	if err != nil || len(hashBytes) != 32 {
		return nil, fmt.Errorf("%w: deviceIdHash 必须为 64 位十六进制", ErrInvalidFilter)
	}
	tx, err := s.begin(ctx, scope)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	device, err := resolveDeviceByHashTx(ctx, tx, scope, hashBytes)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT field, value_cipher, source, weight, observed_at
		FROM device_identity_history
		WHERE tenant_id = $1 AND region_id = $2 AND device_id = $3::uuid
		ORDER BY observed_at DESC, id DESC
		LIMIT $4`, scope.TenantID, scope.RegionID, device.ID, limit)
	if err != nil {
		return nil, fmt.Errorf("query: list device identity history: %w", err)
	}
	defer rows.Close()
	items := []DeviceIdentityBinding{}
	for rows.Next() {
		var field, source string
		var cipher []byte
		var weight float64
		var observedAt time.Time
		if err := rows.Scan(&field, &cipher, &source, &weight, &observedAt); err != nil {
			return nil, fmt.Errorf("query: scan device identity history: %w", err)
		}
		items = append(items, DeviceIdentityBinding{
			Field:       field,
			ValueMasked: s.maskIdentityValue(ctx, field, cipher),
			Source:      source,
			Weight:      weight,
			ObservedAt:  observedAt.UTC(),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("query: iterate device identity history: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("query: commit device identity history: %w", err)
	}
	return items, nil
}

func (s *PostgresStore) maskIdentityValue(ctx context.Context, field string, ciphertext []byte) string {
	if len(ciphertext) == 0 || s.cipher == nil {
		return s.maskPolicy.Placeholder
	}
	plaintext, err := s.cipher.Decrypt(ctx, ciphertext)
	if err != nil || plaintext == "" {
		return s.maskPolicy.Placeholder
	}
	switch field {
	case "mac":
		return s.maskPolicy.MaskMAC(plaintext)
	case "ip":
		return s.maskPolicy.MaskIP(plaintext)
	case "hostname":
		return s.maskPolicy.MaskHostname(plaintext)
	default:
		return s.maskPolicy.Placeholder
	}
}

var _ DeviceIdentityHistoryLister = (*PostgresStore)(nil)
