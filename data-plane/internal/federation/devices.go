package federation

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tcgp/data-plane/internal/l3"
)

// ErrFieldNotAllowed 表示请求了下钻未授权字段（禁止明文/敏感字段名）。
var ErrFieldNotAllowed = errors.New("federation: field not allowed")

// DeviceFilter 是联邦设备级下钻查询条件（FR-GOV-07）。
type DeviceFilter struct {
	Verdict     string
	RiskLevel   string
	RuleID      string
	DeviceGroup string
	StartTime   *time.Time
	EndTime     *time.Time
	Cursor      string
	PageSize    int
	Fields      []string
}

// DeviceDetail 是设备级下钻返回的脱敏字段集合；禁止包含任何 L3 明文。
type DeviceDetail struct {
	DeviceIDHash      string     `json:"deviceIdHash"`
	HostnameMasked    string     `json:"hostnameMasked"`
	IPMasked          string     `json:"ipMasked"`
	MACMasked         string     `json:"macMasked"`
	AccountMasked     string     `json:"accountMasked,omitempty"`
	DeviceGroup       string     `json:"deviceGroup,omitempty"`
	Status            string     `json:"status"`
	RiskLevel         string     `json:"riskLevel"`
	LastSeenAt        *time.Time `json:"lastSeenAt,omitempty"`
	LatestResultID    string     `json:"latestResultId,omitempty"`
	LatestVerdict     string     `json:"latestVerdict,omitempty"`
	LatestEvaluatedAt *time.Time `json:"latestEvaluatedAt,omitempty"`
}

// DevicePage 是设备级下钻分页响应，支持游标继续翻页。
type DevicePage struct {
	Items      []map[string]any `json:"items"`
	Page       int              `json:"page"`
	PageSize   int              `json:"pageSize"`
	Total      int64            `json:"total"`
	NextCursor string           `json:"nextCursor,omitempty"`
}

// DeviceLister 是联邦设备级下钻查询依赖，便于处理程序单测使用测试替身。
type DeviceLister interface {
	ListDevices(ctx context.Context, scope Scope, filter DeviceFilter) (DevicePage, error)
}

// AllowedDeviceFields 是设备级下钻允许请求与返回的字段白名单（仅脱敏字段）。
var AllowedDeviceFields = map[string]bool{
	"deviceIdHash":      true,
	"hostnameMasked":    true,
	"ipMasked":          true,
	"macMasked":         true,
	"accountMasked":     true,
	"deviceGroup":       true,
	"status":            true,
	"riskLevel":         true,
	"lastSeenAt":        true,
	"latestResultId":    true,
	"latestVerdict":     true,
	"latestEvaluatedAt": true,
}

// ValidateDeviceFields 校验 fields 白名单；空表示返回全部允许的脱敏字段。
func ValidateDeviceFields(fields []string) ([]string, error) {
	if len(fields) == 0 {
		return nil, nil
	}
	result := make([]string, 0, len(fields))
	seen := map[string]bool{}
	for _, raw := range fields {
		field := strings.TrimSpace(raw)
		if field == "" {
			continue
		}
		if !AllowedDeviceFields[field] {
			return nil, fmt.Errorf("%w: %s", ErrFieldNotAllowed, field)
		}
		if !seen[field] {
			seen[field] = true
			result = append(result, field)
		}
	}
	return result, nil
}

func normalizeDeviceFilter(filter DeviceFilter) (DeviceFilter, error) {
	normalized := Filter{
		Verdict: filter.Verdict, RiskLevel: filter.RiskLevel, RuleID: filter.RuleID,
		StartTime: filter.StartTime, EndTime: filter.EndTime,
	}
	base, err := normalizeFilter(normalized)
	if err != nil {
		return DeviceFilter{}, err
	}
	fields, err := ValidateDeviceFields(filter.Fields)
	if err != nil {
		return DeviceFilter{}, err
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	deviceGroup := strings.TrimSpace(filter.DeviceGroup)
	if len(deviceGroup) > 64 {
		return DeviceFilter{}, fmt.Errorf("%w: deviceGroup length exceeds 64", ErrInvalidFilter)
	}
	if _, err := DecodeDeviceCursor(filter.Cursor); err != nil {
		return DeviceFilter{}, err
	}
	return DeviceFilter{
		Verdict: base.Verdict, RiskLevel: base.RiskLevel, RuleID: base.RuleID,
		DeviceGroup: deviceGroup, StartTime: base.StartTime, EndTime: base.EndTime,
		Cursor: strings.TrimSpace(filter.Cursor), PageSize: pageSize, Fields: fields,
	}, nil
}

type deviceCursor struct {
	EvaluatedAt time.Time `json:"evaluatedAt"`
	DeviceHash  string    `json:"deviceHash"`
}

func encodeDeviceCursor(evaluatedAt time.Time, deviceHash string) string {
	payload, err := json.Marshal(deviceCursor{EvaluatedAt: evaluatedAt.UTC(), DeviceHash: deviceHash})
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(payload)
}

// DecodeDeviceCursor 解码并校验设备下钻游标。
func DecodeDeviceCursor(raw string) (deviceCursor, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return deviceCursor{}, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(trimmed)
	if err != nil {
		return deviceCursor{}, fmt.Errorf("%w: cursor invalid", ErrInvalidFilter)
	}
	var cursor deviceCursor
	if err := json.Unmarshal(data, &cursor); err != nil {
		return deviceCursor{}, fmt.Errorf("%w: cursor invalid", ErrInvalidFilter)
	}
	if cursor.EvaluatedAt.IsZero() {
		return deviceCursor{}, fmt.Errorf("%w: cursor invalid", ErrInvalidFilter)
	}
	if _, err := hex.DecodeString(cursor.DeviceHash); err != nil || len(cursor.DeviceHash) != 64 {
		return deviceCursor{}, fmt.Errorf("%w: cursor invalid", ErrInvalidFilter)
	}
	return cursor, nil
}

// ListDevices 在区域只读事务内执行设备级下钻查询，仅在区域内存解密并返回脱敏字段；
// 中心仅接收脱敏响应，不落任何明细（FR-GOV-07）。
func (s *PostgresStore) ListDevices(ctx context.Context, scope Scope, filter DeviceFilter) (DevicePage, error) {
	normalized, err := normalizeDeviceFilter(filter)
	if err != nil {
		return DevicePage{}, err
	}
	cursor, err := DecodeDeviceCursor(normalized.Cursor)
	if err != nil {
		return DevicePage{}, err
	}
	conditions := []string{"tenant_id = $1", "region_id = $2"}
	args := []any{scope.TenantID, scope.RegionID}
	appendEqual := func(column, value string) {
		if value == "" {
			return
		}
		args = append(args, value)
		conditions = append(conditions, fmt.Sprintf("%s = $%d", column, len(args)))
	}
	appendEqual("verdict", normalized.Verdict)
	appendEqual("risk_level", normalized.RiskLevel)
	appendEqual("rule_id", normalized.RuleID)
	if normalized.DeviceGroup != "" {
		appendEqual("device_group", normalized.DeviceGroup)
	}
	if normalized.StartTime != nil {
		args = append(args, *normalized.StartTime)
		conditions = append(conditions, fmt.Sprintf("evaluated_at >= $%d", len(args)))
	}
	if normalized.EndTime != nil {
		args = append(args, *normalized.EndTime)
		conditions = append(conditions, fmt.Sprintf("evaluated_at <= $%d", len(args)))
	}
	where := strings.Join(conditions, " AND ")

	tx, err := s.begin(ctx, scope)
	if err != nil {
		return DevicePage{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var total int64
	if err := tx.QueryRow(ctx,
		"SELECT count(DISTINCT device_id_hash) FROM compliance_result WHERE "+where, args...).
		Scan(&total); err != nil {
		return DevicePage{}, fmt.Errorf("federation: count drilldown devices: %w", err)
	}

	queryConditions := []string{"true"}
	queryArgs := append([]any{}, args...)
	if normalized.Cursor != "" && !cursor.EvaluatedAt.IsZero() {
		cursorHash, _ := hex.DecodeString(cursor.DeviceHash)
		queryArgs = append(queryArgs, cursor.EvaluatedAt, cursorHash)
		queryConditions = append(queryConditions, fmt.Sprintf(
			"(l.evaluated_at, l.device_id_hash) < ($%d, $%d)", len(queryArgs)-1, len(queryArgs)))
	}
	queryArgs = append(queryArgs, normalized.PageSize+1)
	limitPlaceholder := len(queryArgs)

	rows, err := tx.Query(ctx, `
		WITH latest AS (
			SELECT DISTINCT ON (device_id_hash) device_id_hash, result_id, verdict, risk_level, evaluated_at
			FROM compliance_result
			WHERE `+where+`
			ORDER BY device_id_hash, evaluated_at DESC, result_id DESC
		)
		SELECT encode(l.device_id_hash, 'hex'), l.result_id, l.verdict, l.risk_level, l.evaluated_at,
		       d.status, COALESCE(d.device_group, 'default'), d.last_seen,
		       d.hostname_cipher, d.ip_cipher, d.mac_cipher,
		       (SELECT h.value_cipher FROM device_identity_history h
		        WHERE h.tenant_id = $1 AND h.region_id = $2 AND h.device_id = d.id
		          AND h.field = 'account'
		        ORDER BY h.observed_at DESC, h.id DESC LIMIT 1)
		FROM latest l
		LEFT JOIN LATERAL (
			SELECT id, status, device_group, last_seen, hostname_cipher, ip_cipher, mac_cipher
			FROM device d
			WHERE d.tenant_id = $1 AND d.region_id = $2 AND d.deleted_at IS NULL
			  AND (d.mac_hmac = l.device_id_hash OR d.hostname_hmac = l.device_id_hash
			       OR d.ip_hmac = l.device_id_hash OR d.mac_hmac_previous = l.device_id_hash
			       OR d.hostname_hmac_previous = l.device_id_hash
			       OR d.ip_hmac_previous = l.device_id_hash)
			ORDER BY d.last_seen DESC NULLS LAST, d.id
			LIMIT 1
		) d ON true
		WHERE `+strings.Join(queryConditions, " AND ")+`
		ORDER BY l.evaluated_at DESC, l.device_id_hash
		LIMIT $`+fmt.Sprint(limitPlaceholder), queryArgs...)
	if err != nil {
		return DevicePage{}, fmt.Errorf("federation: list drilldown devices: %w", err)
	}
	defer rows.Close()

	details := make([]DeviceDetail, 0, normalized.PageSize)
	for rows.Next() {
		var item DeviceDetail
		var status, deviceGroup, resultID, verdict, riskLevel *string
		var evaluatedAt, lastSeen *time.Time
		var hostnameCipher, ipCipher, macCipher, accountCipher []byte
		if err := rows.Scan(
			&item.DeviceIDHash, &resultID, &verdict, &riskLevel, &evaluatedAt,
			&status, &deviceGroup, &lastSeen,
			&hostnameCipher, &ipCipher, &macCipher, &accountCipher); err != nil {
			return DevicePage{}, fmt.Errorf("federation: scan drilldown device: %w", err)
		}
		if resultID != nil {
			item.LatestResultID = *resultID
		}
		if verdict != nil {
			item.LatestVerdict = *verdict
		}
		if riskLevel != nil {
			item.RiskLevel = *riskLevel
		}
		item.LatestEvaluatedAt = evaluatedAt
		if status != nil {
			item.Status = *status
		} else {
			item.Status = "UNKNOWN"
		}
		if deviceGroup != nil {
			item.DeviceGroup = *deviceGroup
		}
		item.LastSeenAt = lastSeen
		item.HostnameMasked = s.maskField(ctx, "hostname", hostnameCipher)
		item.IPMasked = s.maskField(ctx, "ip", ipCipher)
		item.MACMasked = s.maskField(ctx, "mac", macCipher)
		item.AccountMasked = s.maskField(ctx, "account", accountCipher)
		details = append(details, item)
	}
	if err := rows.Err(); err != nil {
		return DevicePage{}, fmt.Errorf("federation: iterate drilldown devices: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return DevicePage{}, fmt.Errorf("federation: commit drilldown query: %w", err)
	}

	hasNext := len(details) > normalized.PageSize
	if hasNext {
		details = details[:normalized.PageSize]
	}
	items := make([]map[string]any, 0, len(details))
	for _, item := range details {
		projected, projectErr := projectDeviceFields(item, normalized.Fields)
		if projectErr != nil {
			return DevicePage{}, projectErr
		}
		items = append(items, projected)
	}
	page := DevicePage{
		Items: items, Page: 1, PageSize: normalized.PageSize, Total: total,
	}
	if hasNext && len(details) > 0 {
		last := details[len(details)-1]
		if last.LatestEvaluatedAt != nil {
			page.NextCursor = encodeDeviceCursor(*last.LatestEvaluatedAt, last.DeviceIDHash)
		}
	}
	return page, nil
}

func (s *PostgresStore) maskField(ctx context.Context, field string, ciphertext []byte) string {
	policy := s.maskPolicy
	if strings.TrimSpace(policy.Placeholder) == "" {
		policy = l3.DefaultMaskPolicy()
	}
	if len(ciphertext) == 0 || s.cipher == nil {
		return policy.Placeholder
	}
	plaintext, err := s.cipher.Decrypt(ctx, ciphertext)
	if err != nil || plaintext == "" {
		return policy.Placeholder
	}
	switch field {
	case "hostname":
		return policy.MaskHostname(plaintext)
	case "ip":
		return policy.MaskIP(plaintext)
	case "mac":
		return policy.MaskMAC(plaintext)
	case "account":
		return policy.MaskAccount(plaintext)
	default:
		return policy.Placeholder
	}
}

func projectDeviceFields(item DeviceDetail, fields []string) (map[string]any, error) {
	encoded, err := json.Marshal(item)
	if err != nil {
		return nil, fmt.Errorf("federation: encode drilldown device: %w", err)
	}
	var all map[string]any
	if err := json.Unmarshal(encoded, &all); err != nil {
		return nil, fmt.Errorf("federation: decode drilldown device: %w", err)
	}
	if len(fields) == 0 {
		return all, nil
	}
	projected := make(map[string]any, len(fields))
	for _, field := range fields {
		if !AllowedDeviceFields[field] {
			return nil, fmt.Errorf("%w: %s", ErrFieldNotAllowed, field)
		}
		if value, ok := all[field]; ok {
			projected[field] = value
		}
	}
	return projected, nil
}
