package query

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrMergeConflict 表示设备合并/拆分状态冲突（重复合并、匹配多个设备、已拆分等）。
var ErrMergeConflict = errors.New("query: device merge conflict")

// ErrMergeInvalid 表示合并/拆分请求参数非法。
var ErrMergeInvalid = errors.New("query: invalid device merge request")

// DeviceMergeRequest 是人工合并/拆分设备的参数。
type DeviceMergeRequest struct {
	TargetDeviceIDHash string
	SourceDeviceIDHash string
	MergeID            string
	Reason             string
	Actor              string
}

// DeviceMergeResult 是合并/拆分结果与历史记录视图。
type DeviceMergeResult struct {
	MergeID            string     `json:"mergeId"`
	TargetDeviceIDHash string     `json:"targetDeviceIdHash"`
	SourceDeviceIDHash string     `json:"sourceDeviceIdHash"`
	Status             string     `json:"status"`
	MovedHistoryCount  int        `json:"movedHistoryCount"`
	MovedResultCount   int        `json:"movedResultCount"`
	Reason             string     `json:"reason"`
	CreatedBy          string     `json:"createdBy"`
	CreatedAt          time.Time  `json:"createdAt"`
	SplitBy            string     `json:"splitBy,omitempty"`
	SplitReason        string     `json:"splitReason,omitempty"`
	SplitAt            *time.Time `json:"splitAt,omitempty"`
}

// DeviceIdentityMerger 提供设备人工合并、拆分与合并记录查询。
type DeviceIdentityMerger interface {
	MergeDevice(context.Context, Scope, DeviceMergeRequest) (DeviceMergeResult, error)
	SplitDevice(context.Context, Scope, DeviceMergeRequest) (DeviceMergeResult, error)
	ListDeviceMerges(context.Context, Scope, string) ([]DeviceMergeResult, error)
}

type deviceSnapshot struct {
	ID               string     `json:"id"`
	TenantID         string     `json:"tenantId"`
	RegionID         string     `json:"regionId"`
	MacCipher        []byte     `json:"macCipher,omitempty"`
	MacHMAC          []byte     `json:"macHmac,omitempty"`
	MacHMACPrevious  []byte     `json:"macHmacPrevious,omitempty"`
	IPCipher         []byte     `json:"ipCipher,omitempty"`
	IPHMAC           []byte     `json:"ipHmac,omitempty"`
	IPHMACPrevious   []byte     `json:"ipHmacPrevious,omitempty"`
	HostnameCipher   []byte     `json:"hostnameCipher,omitempty"`
	HostnameHMAC     []byte     `json:"hostnameHmac,omitempty"`
	HostnamePrevious []byte     `json:"hostnameHmacPrevious,omitempty"`
	Vendor           string     `json:"vendor,omitempty"`
	Model            string     `json:"model,omitempty"`
	OSType           string     `json:"osType,omitempty"`
	OSVersion        string     `json:"osVersion,omitempty"`
	DeviceType       string     `json:"deviceType,omitempty"`
	OpenPorts        []int      `json:"openPorts,omitempty"`
	Confidence       float64    `json:"confidence"`
	Status           string     `json:"status"`
	FirstSeen        *time.Time `json:"firstSeen,omitempty"`
	LastSeen         *time.Time `json:"lastSeen,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	CreatedBy        string     `json:"createdBy"`
	UpdatedBy        string     `json:"updatedBy"`
	Version          int        `json:"version"`
	DeviceGroup      string     `json:"deviceGroup,omitempty"`
}

func (s *PostgresStore) beginWrite(ctx context.Context, scope Scope) (pgx.Tx, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("query: postgres store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadWrite})
	if err != nil {
		return nil, fmt.Errorf("query: begin read-write transaction: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		SELECT set_config('tcgp.tenant_id', $1, true),
		       set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		_ = tx.Rollback(ctx)
		return nil, fmt.Errorf("query: set tenant and region scope: %w", err)
	}
	return tx, nil
}

func decodeDeviceHash(value string) ([]byte, error) {
	decoded, err := hex.DecodeString(strings.ToLower(strings.TrimSpace(value)))
	if err != nil || len(decoded) != 32 {
		return nil, fmt.Errorf("%w: deviceIdHash 必须为 64 位十六进制", ErrMergeInvalid)
	}
	return decoded, nil
}

const deviceSelectColumns = `
	SELECT id::text, tenant_id::text, region_id::text,
	       mac_cipher, mac_hmac, mac_hmac_previous,
	       ip_cipher, ip_hmac, ip_hmac_previous,
	       hostname_cipher, hostname_hmac, hostname_hmac_previous,
	       COALESCE(vendor, ''), COALESCE(model, ''), COALESCE(os_type, ''), COALESCE(os_version, ''),
	       COALESCE(device_type, ''), COALESCE(open_ports, '[]'::jsonb), confidence::float8, status,
	       first_seen, last_seen, created_at, updated_at, created_by, updated_by, version,
	       COALESCE(device_group, 'default')
	FROM device`

func scanDeviceSnapshot(row pgx.Row) (deviceSnapshot, error) {
	var item deviceSnapshot
	var openPortsRaw []byte
	if err := row.Scan(
		&item.ID, &item.TenantID, &item.RegionID,
		&item.MacCipher, &item.MacHMAC, &item.MacHMACPrevious,
		&item.IPCipher, &item.IPHMAC, &item.IPHMACPrevious,
		&item.HostnameCipher, &item.HostnameHMAC, &item.HostnamePrevious,
		&item.Vendor, &item.Model, &item.OSType, &item.OSVersion,
		&item.DeviceType, &openPortsRaw, &item.Confidence, &item.Status,
		&item.FirstSeen, &item.LastSeen, &item.CreatedAt, &item.UpdatedAt,
		&item.CreatedBy, &item.UpdatedBy, &item.Version, &item.DeviceGroup,
	); err != nil {
		return deviceSnapshot{}, err
	}
	if len(openPortsRaw) > 0 {
		if err := json.Unmarshal(openPortsRaw, &item.OpenPorts); err != nil {
			return deviceSnapshot{}, err
		}
	}
	return item, nil
}

// resolveDeviceByHashTx 按公开设备摘要定位活跃设备；匹配多个设备时冲突拒绝（需人工确认）。
func resolveDeviceByHashTx(
	ctx context.Context, tx pgx.Tx, scope Scope, hash []byte,
) (deviceSnapshot, error) {
	rows, err := tx.Query(ctx, deviceSelectColumns+`
		WHERE tenant_id = $1 AND region_id = $2 AND deleted_at IS NULL
		  AND (mac_hmac = $3 OR hostname_hmac = $3 OR ip_hmac = $3
		       OR mac_hmac_previous = $3 OR hostname_hmac_previous = $3 OR ip_hmac_previous = $3)
		ORDER BY last_seen DESC NULLS LAST, id
		LIMIT 2`, scope.TenantID, scope.RegionID, hash)
	if err != nil {
		return deviceSnapshot{}, fmt.Errorf("query: resolve device by hash: %w", err)
	}
	defer rows.Close()
	matches := make([]deviceSnapshot, 0, 2)
	for rows.Next() {
		item, err := scanDeviceSnapshot(rows)
		if err != nil {
			return deviceSnapshot{}, fmt.Errorf("query: scan device: %w", err)
		}
		matches = append(matches, item)
	}
	if err := rows.Err(); err != nil {
		return deviceSnapshot{}, err
	}
	if len(matches) == 0 {
		return deviceSnapshot{}, ErrNotFound
	}
	if len(matches) > 1 {
		return deviceSnapshot{}, fmt.Errorf("%w: 设备摘要匹配到多个设备，请先人工确认", ErrMergeConflict)
	}
	if !scope.AllowsDeviceGroup(matches[0].DeviceGroup) {
		return deviceSnapshot{}, fmt.Errorf("%w: deviceGroup=%s", ErrForbidden, matches[0].DeviceGroup)
	}
	return matches[0], nil
}

func inheritedFields(target, source deviceSnapshot) []string {
	fields := make([]string, 0, 8)
	if len(target.MacHMAC) == 0 && len(source.MacHMAC) > 0 {
		fields = append(fields, "mac")
	}
	if len(target.IPHMAC) == 0 && len(source.IPHMAC) > 0 {
		fields = append(fields, "ip")
	}
	if len(target.HostnameHMAC) == 0 && len(source.HostnameHMAC) > 0 {
		fields = append(fields, "hostname")
	}
	if target.Vendor == "" && source.Vendor != "" {
		fields = append(fields, "vendor")
	}
	if target.Model == "" && source.Model != "" {
		fields = append(fields, "model")
	}
	if target.OSType == "" && source.OSType != "" {
		fields = append(fields, "osType")
	}
	if target.OSVersion == "" && source.OSVersion != "" {
		fields = append(fields, "osVersion")
	}
	if target.DeviceType == "" && source.DeviceType != "" {
		fields = append(fields, "deviceType")
	}
	if len(target.OpenPorts) == 0 && len(source.OpenPorts) > 0 {
		fields = append(fields, "openPorts")
	}
	return fields
}

func collectStringRows(ctx context.Context, tx pgx.Tx, query string, args ...any) ([]string, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]string, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		items = append(items, value)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// MergeDevice 将来源设备人工合并到目标设备：
// 目标继承缺失身份字段、移动身份历史与检测结果、来源软删除并建立合并别名；
// 合并前快照与移动清单写入 device_merge_history，供拆分精确回退。
func (s *PostgresStore) MergeDevice(
	ctx context.Context, scope Scope, req DeviceMergeRequest,
) (DeviceMergeResult, error) {
	targetHash, err := decodeDeviceHash(req.TargetDeviceIDHash)
	if err != nil {
		return DeviceMergeResult{}, err
	}
	sourceHash, err := decodeDeviceHash(req.SourceDeviceIDHash)
	if err != nil {
		return DeviceMergeResult{}, err
	}
	if strings.EqualFold(strings.TrimSpace(req.TargetDeviceIDHash), strings.TrimSpace(req.SourceDeviceIDHash)) {
		return DeviceMergeResult{}, fmt.Errorf("%w: 目标设备与来源设备不能相同", ErrMergeInvalid)
	}
	actor := strings.TrimSpace(req.Actor)
	if actor == "" {
		actor = "unknown"
	}
	reason := strings.TrimSpace(req.Reason)
	if len(reason) > 512 {
		return DeviceMergeResult{}, fmt.Errorf("%w: reason 不能超过 512 字符", ErrMergeInvalid)
	}

	tx, err := s.beginWrite(ctx, scope)
	if err != nil {
		return DeviceMergeResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	target, err := resolveDeviceByHashTx(ctx, tx, scope, targetHash)
	if err != nil {
		return DeviceMergeResult{}, err
	}
	source, err := resolveDeviceByHashTx(ctx, tx, scope, sourceHash)
	if err != nil {
		return DeviceMergeResult{}, err
	}
	if target.ID == source.ID {
		return DeviceMergeResult{}, fmt.Errorf("%w: 目标设备与来源设备相同", ErrMergeConflict)
	}
	var activeMerge bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM device_merge_history
			WHERE tenant_id = $1 AND region_id = $2 AND source_device_id = $3::uuid AND status = 'MERGED'
		)`, scope.TenantID, scope.RegionID, source.ID).Scan(&activeMerge); err != nil {
		return DeviceMergeResult{}, fmt.Errorf("query: check active merge: %w", err)
	}
	if activeMerge {
		return DeviceMergeResult{}, fmt.Errorf("%w: 来源设备已存在生效合并记录", ErrMergeConflict)
	}

	snapshot := source
	snapshotJSON, err := json.Marshal(snapshot)
	if err != nil {
		return DeviceMergeResult{}, fmt.Errorf("query: encode source snapshot: %w", err)
	}
	inherited := inheritedFields(target, source)
	inheritedJSON, err := json.Marshal(inherited)
	if err != nil {
		return DeviceMergeResult{}, fmt.Errorf("query: encode inherited fields: %w", err)
	}

	// 先软删除来源（释放 mac 唯一索引），再由目标继承缺失字段。
	command, err := tx.Exec(ctx, `
		UPDATE device
		SET deleted_at = now(), merged_into = $4::uuid, merged_at = now(),
		    updated_at = now(), updated_by = $5, version = version + 1
		WHERE tenant_id = $1 AND region_id = $2 AND id = $3::uuid AND deleted_at IS NULL`,
		scope.TenantID, scope.RegionID, source.ID, target.ID, actor)
	if err != nil {
		return DeviceMergeResult{}, fmt.Errorf("query: mark source device merged: %w", err)
	}
	if command.RowsAffected() == 0 {
		return DeviceMergeResult{}, fmt.Errorf("%w: 来源设备状态已变化", ErrMergeConflict)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE device AS t SET
			mac_cipher = COALESCE(t.mac_cipher, s.mac_cipher),
			mac_hmac = COALESCE(t.mac_hmac, s.mac_hmac),
			mac_hmac_previous = COALESCE(t.mac_hmac_previous, s.mac_hmac_previous),
			ip_cipher = COALESCE(t.ip_cipher, s.ip_cipher),
			ip_hmac = COALESCE(t.ip_hmac, s.ip_hmac),
			ip_hmac_previous = COALESCE(t.ip_hmac_previous, s.ip_hmac_previous),
			hostname_cipher = COALESCE(t.hostname_cipher, s.hostname_cipher),
			hostname_hmac = COALESCE(t.hostname_hmac, s.hostname_hmac),
			hostname_hmac_previous = COALESCE(t.hostname_hmac_previous, s.hostname_hmac_previous),
			vendor = COALESCE(t.vendor, s.vendor),
			model = COALESCE(t.model, s.model),
			os_type = COALESCE(t.os_type, s.os_type),
			os_version = COALESCE(t.os_version, s.os_version),
			device_type = COALESCE(t.device_type, s.device_type),
			open_ports = COALESCE(t.open_ports, s.open_ports),
			first_seen = LEAST(t.first_seen, s.first_seen),
			last_seen = GREATEST(t.last_seen, s.last_seen),
			updated_at = now(), updated_by = $4, version = t.version + 1
		FROM device s
		WHERE t.tenant_id = $1 AND t.region_id = $2 AND t.id = $3::uuid
		  AND s.tenant_id = $1 AND s.region_id = $2 AND s.id = $5::uuid`,
		scope.TenantID, scope.RegionID, target.ID, actor, source.ID); err != nil {
		return DeviceMergeResult{}, fmt.Errorf("query: inherit source device fields: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM device_identity_history h
		WHERE h.tenant_id = $1 AND h.region_id = $2 AND h.device_id = $3::uuid
		  AND EXISTS (
			SELECT 1 FROM device_identity_history t
			WHERE t.tenant_id = h.tenant_id AND t.region_id = h.region_id
			  AND t.device_id = $4::uuid AND t.field = h.field
			  AND t.value_hmac = h.value_hmac AND t.observed_at = h.observed_at
		  )`, scope.TenantID, scope.RegionID, source.ID, target.ID); err != nil {
		return DeviceMergeResult{}, fmt.Errorf("query: drop conflicting identity history: %w", err)
	}
	movedHistory, err := collectStringRows(ctx, tx, `
		UPDATE device_identity_history SET device_id = $4::uuid
		WHERE tenant_id = $1 AND region_id = $2 AND device_id = $3::uuid
		RETURNING id::text`, scope.TenantID, scope.RegionID, source.ID, target.ID)
	if err != nil {
		return DeviceMergeResult{}, fmt.Errorf("query: move identity history: %w", err)
	}
	movedResults, err := collectStringRows(ctx, tx, `
		UPDATE compliance_result SET device_id = $4::uuid
		WHERE tenant_id = $1 AND region_id = $2 AND device_id = $3::uuid
		RETURNING result_id`, scope.TenantID, scope.RegionID, source.ID, target.ID)
	if err != nil {
		return DeviceMergeResult{}, fmt.Errorf("query: move compliance results: %w", err)
	}
	historyJSON, _ := json.Marshal(movedHistory)
	resultJSON, _ := json.Marshal(movedResults)

	var mergeID string
	var createdAt time.Time
	if err := tx.QueryRow(ctx, `
		INSERT INTO device_merge_history (
			tenant_id, region_id, target_device_id, source_device_id,
			target_hash, source_hash, status, reason, source_snapshot, inherited_fields,
			moved_history_ids, moved_result_ids, moved_history_count, moved_result_count, created_by)
		VALUES ($1, $2, $3::uuid, $4::uuid, $5, $6, 'MERGED', $7, $8::jsonb, $9::jsonb,
		        $10::jsonb, $11::jsonb, $12, $13, $14)
		RETURNING merge_id::text, created_at`,
		scope.TenantID, scope.RegionID, target.ID, source.ID,
		targetHash, sourceHash, reason, string(snapshotJSON), string(inheritedJSON),
		string(historyJSON), string(resultJSON), len(movedHistory), len(movedResults), actor,
	).Scan(&mergeID, &createdAt); err != nil {
		return DeviceMergeResult{}, fmt.Errorf("query: insert device merge history: %w", err)
	}

	var effectiveTargetHash string
	if err := tx.QueryRow(ctx, `
		SELECT encode(COALESCE(mac_hmac, hostname_hmac, ip_hmac), 'hex')
		FROM device WHERE tenant_id = $1 AND region_id = $2 AND id = $3::uuid`,
		scope.TenantID, scope.RegionID, target.ID).Scan(&effectiveTargetHash); err != nil {
		return DeviceMergeResult{}, fmt.Errorf("query: read merged target hash: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return DeviceMergeResult{}, fmt.Errorf("query: commit device merge: %w", err)
	}
	return DeviceMergeResult{
		MergeID:            mergeID,
		TargetDeviceIDHash: effectiveTargetHash,
		SourceDeviceIDHash: strings.ToLower(strings.TrimSpace(req.SourceDeviceIDHash)),
		Status:             "MERGED",
		MovedHistoryCount:  len(movedHistory),
		MovedResultCount:   len(movedResults),
		Reason:             reason,
		CreatedBy:          actor,
		CreatedAt:          createdAt,
	}, nil
}

type mergeRecord struct {
	MergeID      string
	TargetID     string
	SourceID     string
	TargetHash   []byte
	SourceHash   []byte
	Status       string
	Reason       string
	Snapshot     deviceSnapshot
	Inherited    []string
	MovedHistory []string
	MovedResults []string
	CreatedBy    string
	CreatedAt    time.Time
	SplitBy      string
	SplitReason  string
	SplitAt      *time.Time
	HistoryCount int
	ResultCount  int
}

const mergeRecordColumns = `
	merge_id::text, target_device_id::text, source_device_id::text, target_hash, source_hash,
	status, reason, source_snapshot, inherited_fields, moved_history_ids, moved_result_ids,
	moved_history_count, moved_result_count, created_by, created_at,
	COALESCE(split_by, ''), COALESCE(split_reason, ''), split_at`

func scanMergeRecord(row pgx.Row) (mergeRecord, error) {
	var record mergeRecord
	var snapshotRaw, inheritedRaw, historyRaw, resultRaw []byte
	if err := row.Scan(
		&record.MergeID, &record.TargetID, &record.SourceID, &record.TargetHash, &record.SourceHash,
		&record.Status, &record.Reason, &snapshotRaw, &inheritedRaw, &historyRaw, &resultRaw,
		&record.HistoryCount, &record.ResultCount, &record.CreatedBy, &record.CreatedAt,
		&record.SplitBy, &record.SplitReason, &record.SplitAt,
	); err != nil {
		return mergeRecord{}, err
	}
	if err := json.Unmarshal(snapshotRaw, &record.Snapshot); err != nil {
		return mergeRecord{}, fmt.Errorf("query: decode device merge snapshot: %w", err)
	}
	if err := json.Unmarshal(inheritedRaw, &record.Inherited); err != nil {
		return mergeRecord{}, fmt.Errorf("query: decode inherited fields: %w", err)
	}
	if err := json.Unmarshal(historyRaw, &record.MovedHistory); err != nil {
		return mergeRecord{}, fmt.Errorf("query: decode moved history ids: %w", err)
	}
	if err := json.Unmarshal(resultRaw, &record.MovedResults); err != nil {
		return mergeRecord{}, fmt.Errorf("query: decode moved result ids: %w", err)
	}
	return record, nil
}

func mergeRecordToResult(record mergeRecord) DeviceMergeResult {
	return DeviceMergeResult{
		MergeID:            record.MergeID,
		TargetDeviceIDHash: hex.EncodeToString(record.TargetHash),
		SourceDeviceIDHash: hex.EncodeToString(record.SourceHash),
		Status:             record.Status,
		MovedHistoryCount:  record.HistoryCount,
		MovedResultCount:   record.ResultCount,
		Reason:             record.Reason,
		CreatedBy:          record.CreatedBy,
		CreatedAt:          record.CreatedAt,
		SplitBy:            record.SplitBy,
		SplitReason:        record.SplitReason,
		SplitAt:            record.SplitAt,
	}
}

// SplitDevice 按合并记录恢复来源设备：回退目标继承字段、从快照恢复来源行、
// 按移动清单回迁身份历史与检测结果，并把合并记录标记为 SPLIT。
func (s *PostgresStore) SplitDevice(
	ctx context.Context, scope Scope, req DeviceMergeRequest,
) (DeviceMergeResult, error) {
	targetHash, err := decodeDeviceHash(req.TargetDeviceIDHash)
	if err != nil {
		return DeviceMergeResult{}, err
	}
	actor := strings.TrimSpace(req.Actor)
	if actor == "" {
		actor = "unknown"
	}
	reason := strings.TrimSpace(req.Reason)
	if len(reason) > 512 {
		return DeviceMergeResult{}, fmt.Errorf("%w: reason 不能超过 512 字符", ErrMergeInvalid)
	}
	mergeID := strings.TrimSpace(req.MergeID)
	sourceHashRaw := strings.TrimSpace(req.SourceDeviceIDHash)
	if mergeID == "" && sourceHashRaw == "" {
		return DeviceMergeResult{}, fmt.Errorf("%w: 必须提供 mergeId 或 sourceDeviceIdHash", ErrMergeInvalid)
	}

	tx, err := s.beginWrite(ctx, scope)
	if err != nil {
		return DeviceMergeResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	target, err := resolveDeviceByHashTx(ctx, tx, scope, targetHash)
	if err != nil {
		return DeviceMergeResult{}, err
	}

	var record mergeRecord
	if mergeID != "" {
		record, err = scanMergeRecord(tx.QueryRow(ctx,
			"SELECT "+mergeRecordColumns+`
			FROM device_merge_history
			WHERE tenant_id = $1 AND region_id = $2 AND merge_id = $3::uuid
			  AND target_device_id = $4::uuid AND status = 'MERGED'`,
			scope.TenantID, scope.RegionID, mergeID, target.ID))
	} else {
		sourceHash, decodeErr := decodeDeviceHash(sourceHashRaw)
		if decodeErr != nil {
			return DeviceMergeResult{}, decodeErr
		}
		record, err = scanMergeRecord(tx.QueryRow(ctx,
			"SELECT "+mergeRecordColumns+`
			FROM device_merge_history
			WHERE tenant_id = $1 AND region_id = $2 AND target_device_id = $3::uuid
			  AND source_hash = $4 AND status = 'MERGED'
			ORDER BY created_at DESC LIMIT 1`,
			scope.TenantID, scope.RegionID, target.ID, sourceHash))
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return DeviceMergeResult{}, ErrNotFound
	}
	if err != nil {
		return DeviceMergeResult{}, fmt.Errorf("query: find active device merge: %w", err)
	}
	snapshot := record.Snapshot
	if snapshot.ID != record.SourceID || snapshot.TenantID != scope.TenantID ||
		snapshot.RegionID != scope.RegionID {
		return DeviceMergeResult{}, fmt.Errorf("%w: 合并快照与数据域不一致", ErrMergeConflict)
	}

	// 按继承字段回退目标设备（仅当目标字段仍等于来源快照值时才清空，避免丢失后续新观测）。
	setParts := make([]string, 0, 8)
	args := []any{scope.TenantID, scope.RegionID, target.ID, actor}
	addArg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}
	for _, field := range record.Inherited {
		switch field {
		case "mac":
			if len(snapshot.MacHMAC) > 0 {
				p := addArg(snapshot.MacHMAC)
				setParts = append(setParts,
					fmt.Sprintf("mac_cipher = CASE WHEN mac_hmac = %s THEN NULL ELSE mac_cipher END", p),
					fmt.Sprintf("mac_hmac = CASE WHEN mac_hmac = %s THEN NULL ELSE mac_hmac END", p))
			}
			if len(snapshot.MacHMACPrevious) > 0 {
				p := addArg(snapshot.MacHMACPrevious)
				setParts = append(setParts,
					fmt.Sprintf("mac_hmac_previous = CASE WHEN mac_hmac_previous = %s THEN NULL ELSE mac_hmac_previous END", p))
			}
		case "ip":
			if len(snapshot.IPHMAC) > 0 {
				p := addArg(snapshot.IPHMAC)
				setParts = append(setParts,
					fmt.Sprintf("ip_cipher = CASE WHEN ip_hmac = %s THEN NULL ELSE ip_cipher END", p),
					fmt.Sprintf("ip_hmac = CASE WHEN ip_hmac = %s THEN NULL ELSE ip_hmac END", p))
			}
			if len(snapshot.IPHMACPrevious) > 0 {
				p := addArg(snapshot.IPHMACPrevious)
				setParts = append(setParts,
					fmt.Sprintf("ip_hmac_previous = CASE WHEN ip_hmac_previous = %s THEN NULL ELSE ip_hmac_previous END", p))
			}
		case "hostname":
			if len(snapshot.HostnameHMAC) > 0 {
				p := addArg(snapshot.HostnameHMAC)
				setParts = append(setParts,
					fmt.Sprintf("hostname_cipher = CASE WHEN hostname_hmac = %s THEN NULL ELSE hostname_cipher END", p),
					fmt.Sprintf("hostname_hmac = CASE WHEN hostname_hmac = %s THEN NULL ELSE hostname_hmac END", p))
			}
			if len(snapshot.HostnamePrevious) > 0 {
				p := addArg(snapshot.HostnamePrevious)
				setParts = append(setParts,
					fmt.Sprintf("hostname_hmac_previous = CASE WHEN hostname_hmac_previous = %s THEN NULL ELSE hostname_hmac_previous END", p))
			}
		case "vendor":
			p := addArg(snapshot.Vendor)
			setParts = append(setParts,
				fmt.Sprintf("vendor = CASE WHEN vendor = %s THEN NULL ELSE vendor END", p))
		case "model":
			p := addArg(snapshot.Model)
			setParts = append(setParts,
				fmt.Sprintf("model = CASE WHEN model = %s THEN NULL ELSE model END", p))
		case "osType":
			p := addArg(snapshot.OSType)
			setParts = append(setParts,
				fmt.Sprintf("os_type = CASE WHEN os_type = %s THEN NULL ELSE os_type END", p))
		case "osVersion":
			p := addArg(snapshot.OSVersion)
			setParts = append(setParts,
				fmt.Sprintf("os_version = CASE WHEN os_version = %s THEN NULL ELSE os_version END", p))
		case "deviceType":
			p := addArg(snapshot.DeviceType)
			setParts = append(setParts,
				fmt.Sprintf("device_type = CASE WHEN device_type = %s THEN NULL ELSE device_type END", p))
		case "openPorts":
			if encoded, encodeErr := json.Marshal(snapshot.OpenPorts); encodeErr == nil && len(snapshot.OpenPorts) > 0 {
				p := addArg(string(encoded))
				setParts = append(setParts,
					fmt.Sprintf("open_ports = CASE WHEN open_ports = %s::jsonb THEN NULL ELSE open_ports END", p))
			}
		}
	}
	if len(setParts) > 0 {
		if _, err := tx.Exec(ctx, "UPDATE device SET "+strings.Join(setParts, ", ")+
			", updated_at = now(), updated_by = $4, version = version + 1"+
			" WHERE tenant_id = $1 AND region_id = $2 AND id = $3::uuid", args...); err != nil {
			return DeviceMergeResult{}, fmt.Errorf("query: revert inherited device fields: %w", err)
		}
	}

	openPortsJSON := ""
	if len(snapshot.OpenPorts) > 0 {
		if encoded, encodeErr := json.Marshal(snapshot.OpenPorts); encodeErr == nil {
			openPortsJSON = string(encoded)
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO device (
			id, tenant_id, region_id, mac_cipher, mac_hmac, mac_hmac_previous,
			ip_cipher, ip_hmac, ip_hmac_previous, hostname_cipher, hostname_hmac, hostname_hmac_previous,
			vendor, model, os_type, os_version, device_type, open_ports, confidence, status,
			first_seen, last_seen, created_at, updated_at, created_by, updated_by, version, device_group)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12,
		        NULLIF($13, ''), NULLIF($14, ''), NULLIF($15, ''), NULLIF($16, ''),
		        NULLIF($17, ''), NULLIF($18, '')::jsonb, $19, $20, $21, $22, $23, $24, $25, $26, $27,
		        COALESCE(NULLIF($29, ''), 'default'))
		ON CONFLICT (id) DO UPDATE SET
			mac_cipher = EXCLUDED.mac_cipher, mac_hmac = EXCLUDED.mac_hmac,
			mac_hmac_previous = EXCLUDED.mac_hmac_previous,
			ip_cipher = EXCLUDED.ip_cipher, ip_hmac = EXCLUDED.ip_hmac,
			ip_hmac_previous = EXCLUDED.ip_hmac_previous,
			hostname_cipher = EXCLUDED.hostname_cipher, hostname_hmac = EXCLUDED.hostname_hmac,
			hostname_hmac_previous = EXCLUDED.hostname_hmac_previous,
			vendor = EXCLUDED.vendor, model = EXCLUDED.model,
			os_type = EXCLUDED.os_type, os_version = EXCLUDED.os_version,
			device_type = EXCLUDED.device_type, open_ports = EXCLUDED.open_ports,
			confidence = EXCLUDED.confidence, device_group = EXCLUDED.device_group,
			status = EXCLUDED.status, first_seen = EXCLUDED.first_seen, last_seen = EXCLUDED.last_seen,
			created_at = EXCLUDED.created_at, updated_at = now(), updated_by = $28,
			deleted_at = NULL, merged_into = NULL, merged_at = NULL,
			version = device.version + 1`,
		snapshot.ID, scope.TenantID, scope.RegionID,
		snapshot.MacCipher, snapshot.MacHMAC, snapshot.MacHMACPrevious,
		snapshot.IPCipher, snapshot.IPHMAC, snapshot.IPHMACPrevious,
		snapshot.HostnameCipher, snapshot.HostnameHMAC, snapshot.HostnamePrevious,
		snapshot.Vendor, snapshot.Model, snapshot.OSType, snapshot.OSVersion,
		snapshot.DeviceType, openPortsJSON, snapshot.Confidence, snapshot.Status,
		snapshot.FirstSeen, snapshot.LastSeen, snapshot.CreatedAt, snapshot.UpdatedAt,
		snapshot.CreatedBy, snapshot.UpdatedBy, snapshot.Version, actor, snapshot.DeviceGroup,
	); err != nil {
		return DeviceMergeResult{}, fmt.Errorf("query: restore source device snapshot: %w", err)
	}

	for _, historyID := range record.MovedHistory {
		if _, err := tx.Exec(ctx, `
			UPDATE device_identity_history SET device_id = $4::uuid
			WHERE tenant_id = $1 AND region_id = $2 AND device_id = $3::uuid AND id = $5::uuid`,
			scope.TenantID, scope.RegionID, target.ID, snapshot.ID, historyID); err != nil {
			return DeviceMergeResult{}, fmt.Errorf("query: restore identity history: %w", err)
		}
	}
	for _, resultID := range record.MovedResults {
		if _, err := tx.Exec(ctx, `
			UPDATE compliance_result SET device_id = $4::uuid
			WHERE tenant_id = $1 AND region_id = $2 AND device_id = $3::uuid AND result_id = $5`,
			scope.TenantID, scope.RegionID, target.ID, snapshot.ID, resultID); err != nil {
			return DeviceMergeResult{}, fmt.Errorf("query: restore compliance results: %w", err)
		}
	}

	var splitAt time.Time
	if err := tx.QueryRow(ctx, `
		UPDATE device_merge_history
		SET status = 'SPLIT', split_by = $4, split_reason = $5, split_at = now()
		WHERE tenant_id = $1 AND region_id = $2 AND merge_id = $3::uuid AND status = 'MERGED'
		RETURNING split_at`,
		scope.TenantID, scope.RegionID, record.MergeID, actor, reason,
	).Scan(&splitAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DeviceMergeResult{}, fmt.Errorf("%w: 合并记录状态已变化", ErrMergeConflict)
		}
		return DeviceMergeResult{}, fmt.Errorf("query: mark device merge split: %w", err)
	}

	var effectiveTargetHash string
	if err := tx.QueryRow(ctx, `
		SELECT encode(COALESCE(mac_hmac, hostname_hmac, ip_hmac), 'hex')
		FROM device WHERE tenant_id = $1 AND region_id = $2 AND id = $3::uuid`,
		scope.TenantID, scope.RegionID, target.ID).Scan(&effectiveTargetHash); err != nil {
		return DeviceMergeResult{}, fmt.Errorf("query: read split target hash: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return DeviceMergeResult{}, fmt.Errorf("query: commit device split: %w", err)
	}
	return DeviceMergeResult{
		MergeID:            record.MergeID,
		TargetDeviceIDHash: effectiveTargetHash,
		SourceDeviceIDHash: hex.EncodeToString(record.SourceHash),
		Status:             "SPLIT",
		MovedHistoryCount:  record.HistoryCount,
		MovedResultCount:   record.ResultCount,
		Reason:             record.Reason,
		CreatedBy:          record.CreatedBy,
		CreatedAt:          record.CreatedAt,
		SplitBy:            actor,
		SplitReason:        reason,
		SplitAt:            &splitAt,
	}, nil
}

// ListDeviceMerges 查询目标设备的全部合并/拆分记录（含已拆分历史）。
func (s *PostgresStore) ListDeviceMerges(
	ctx context.Context, scope Scope, targetDeviceIDHash string,
) ([]DeviceMergeResult, error) {
	targetHash, err := decodeDeviceHash(targetDeviceIDHash)
	if err != nil {
		return nil, err
	}
	tx, err := s.begin(ctx, scope)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	target, err := resolveDeviceByHashTx(ctx, tx, scope, targetHash)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			// 兼容合并后目标主摘要变化：允许按合并前目标摘要定位。
			var targetID, deviceGroup string
			findErr := tx.QueryRow(ctx, `
				SELECT m.target_device_id::text, COALESCE(d.device_group, 'default')
				FROM device_merge_history m
				LEFT JOIN device d ON d.id = m.target_device_id
				  AND d.tenant_id = m.tenant_id AND d.region_id = m.region_id
				WHERE m.tenant_id = $1 AND m.region_id = $2 AND m.target_hash = $3
				ORDER BY m.created_at DESC LIMIT 1`,
				scope.TenantID, scope.RegionID, targetHash).Scan(&targetID, &deviceGroup)
			if findErr != nil {
				return nil, err
			}
			if !scope.AllowsDeviceGroup(deviceGroup) {
				return nil, fmt.Errorf("%w: deviceGroup=%s", ErrForbidden, deviceGroup)
			}
			target = deviceSnapshot{ID: targetID}
		} else {
			return nil, err
		}
	}
	rows, err := tx.Query(ctx,
		"SELECT "+mergeRecordColumns+`
		FROM device_merge_history
		WHERE tenant_id = $1 AND region_id = $2 AND target_device_id = $3::uuid
		ORDER BY created_at DESC, merge_id DESC`,
		scope.TenantID, scope.RegionID, target.ID)
	if err != nil {
		return nil, fmt.Errorf("query: list device merges: %w", err)
	}
	defer rows.Close()
	items := make([]DeviceMergeResult, 0)
	for rows.Next() {
		record, err := scanMergeRecord(rows)
		if err != nil {
			return nil, fmt.Errorf("query: scan device merge: %w", err)
		}
		items = append(items, mergeRecordToResult(record))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("query: commit device merge list: %w", err)
	}
	return items, nil
}

var _ DeviceIdentityMerger = (*PostgresStore)(nil)
