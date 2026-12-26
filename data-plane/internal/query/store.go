// Package query 提供区域只读查询能力，供控制面 BFF 按页面聚合。
//
// 设计依据：系统设计 §5.12（BFF 聚合）、STD-BE-001 §7（多租户）、
// STD-DATA-001 §6（RLS 与 L3 脱敏）。所有查询都在只读事务内设置
// tcgp.tenant_id / tcgp.region_id，由行级安全策略强制数据域隔离。
package query

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/l3"
)

// ErrInvalidPaging 表示分页参数越界。
var ErrInvalidPaging = errors.New("query: invalid paging")

// ErrInvalidFilter 表示筛选值不在枚举范围内。
var ErrInvalidFilter = errors.New("query: invalid filter")

// ErrNotFound 表示未找到匹配的设备。
var ErrNotFound = errors.New("query: not found")

// ErrForbidden 表示请求跨越主体授权的设备组数据域。
var ErrForbidden = errors.New("query: device group forbidden")

// Scope 是请求的租户、区域与设备组数据域。
// DeviceGroups 为空表示无设备组限制（保持既有行为）；非空表示仅允许列出设备组（FR-GOV-01）。
type Scope struct {
	TenantID     string
	RegionID     string
	DeviceGroups []string
}

// AllowsDeviceGroup 判断设备组是否在授权数据域内；无限制时恒为 true。
func (s Scope) AllowsDeviceGroup(deviceGroup string) bool {
	if len(s.DeviceGroups) == 0 {
		return true
	}
	normalized := strings.TrimSpace(deviceGroup)
	for _, allowed := range s.DeviceGroups {
		if allowed == normalized {
			return true
		}
	}
	return false
}

func appendDeviceGroupFilter(
	scope Scope, conditions []string, args []any, column, explicit string,
) ([]string, []any, error) {
	if len(scope.DeviceGroups) > 0 {
		args = append(args, scope.DeviceGroups)
		conditions = append(conditions, fmt.Sprintf("%s::text = ANY($%d::text[])", column, len(args)))
	}
	if explicit = strings.TrimSpace(explicit); explicit != "" {
		if !scope.AllowsDeviceGroup(explicit) {
			return nil, nil, fmt.Errorf("%w: deviceGroup=%s", ErrForbidden, explicit)
		}
		args = append(args, explicit)
		conditions = append(conditions, fmt.Sprintf("%s = $%d", column, len(args)))
	}
	return conditions, args, nil
}

// Paging 是分页参数，Page 从 1 开始。
type Paging struct {
	Page     int
	PageSize int
}

// ComplianceFilter 是检测结果筛选条件。
type ComplianceFilter struct {
	Verdict       string
	RiskLevel     string
	DeviceIDHash  string
	RuleID        string
	DeviceGroup   string
	StartTime     *time.Time
	EndTime       *time.Time
	FalsePositive *bool
}

// DeviceFilter 是设备筛选条件；Keyword 只匹配设备摘要，不接触 L3 明文。
type DeviceFilter struct {
	Status      string
	Keyword     string
	DeviceGroup string
}

// ActionFilter 是处置指令筛选条件。
type ActionFilter struct {
	State       string
	DeviceGroup string
}

// ComplianceResult 是脱敏后的检测结果，不携带 MAC/IP/主机名。
type ComplianceResult struct {
	ResultID              string     `json:"resultId"`
	TenantID              string     `json:"tenantId"`
	RegionID              string     `json:"regionId"`
	DeviceIDHash          string     `json:"deviceIdHash"`
	Verdict               string     `json:"verdict"`
	RiskLevel             string     `json:"riskLevel"`
	RiskScore             float64    `json:"riskScore,omitempty"`
	RuleID                string     `json:"ruleId"`
	RuleVersion           string     `json:"ruleVersion"`
	MatchedEvidence       []string   `json:"matchedEvidence"`
	EvaluatedAt           time.Time  `json:"evaluatedAt"`
	CostMs                float64    `json:"costMs,omitempty"`
	FalsePositive         bool       `json:"falsePositive"`
	FalsePositiveMarkedAt *time.Time `json:"falsePositiveMarkedAt,omitempty"`
	FalsePositiveMarkedBy string     `json:"falsePositiveMarkedBy,omitempty"`
	FalsePositiveReason   string     `json:"falsePositiveReason,omitempty"`
	FalsePositiveCategory string     `json:"falsePositiveCategory,omitempty"`
	FalsePositiveReviewID string     `json:"falsePositiveReviewId,omitempty"`
	DeviceGroup           string     `json:"deviceGroup,omitempty"`
}

// Device 是设备资产摘要。主机名与 IP 只返回脱敏占位，明文由 L3 授权接口提供。
type Device struct {
	DeviceIDHash   string    `json:"deviceIdHash"`
	HostnameMasked string    `json:"hostnameMasked"`
	IPMasked       string    `json:"ipMasked"`
	Status         string    `json:"status"`
	RiskLevel      string    `json:"riskLevel"`
	LastSeenAt     time.Time `json:"lastSeenAt"`
	Vendor         string    `json:"vendor,omitempty"`
	Model          string    `json:"model,omitempty"`
	OSType         string    `json:"osType,omitempty"`
	OSVersion      string    `json:"osVersion,omitempty"`
	DeviceType     string    `json:"deviceType,omitempty"`
	OpenPorts      []int     `json:"openPorts"`
	DeviceGroup    string    `json:"deviceGroup,omitempty"`
}

// ActionApproval 是处置动作审批记录视图。
type ActionApproval struct {
	Approver       string    `json:"approver"`
	Decision       string    `json:"decision"`
	Note           string    `json:"note"`
	ChangeTicket   string    `json:"changeTicket"`
	SingleOperator bool      `json:"singleOperator"`
	DecidedAt      time.Time `json:"decidedAt"`
}

// Action 是处置指令列表项。
type Action struct {
	ActionID          string           `json:"actionId"`
	TenantID          string           `json:"tenantId"`
	RegionID          string           `json:"regionId"`
	DeviceIDHash      string           `json:"deviceIdHash"`
	ActionType        string           `json:"actionType"`
	Target            string           `json:"target,omitempty"`
	State             string           `json:"state"`
	CommandID         string           `json:"commandId"`
	RuleVersion       string           `json:"ruleVersion"`
	RollbackState     *string          `json:"rollbackState"`
	RequireApproval   bool             `json:"requireApproval"`
	ApprovalState     string           `json:"approvalState"`
	RequiredApprovals int              `json:"requiredApprovals"`
	ApprovalExpiresAt *time.Time       `json:"approvalExpiresAt,omitempty"`
	ApprovedBy        string           `json:"approvedBy,omitempty"`
	ApprovedAt        *time.Time       `json:"approvedAt,omitempty"`
	ApprovalNote      string           `json:"approvalNote,omitempty"`
	EffectiveFrom     *time.Time       `json:"effectiveFrom,omitempty"`
	EffectiveUntil    *time.Time       `json:"effectiveUntil,omitempty"`
	Approvals         []ActionApproval `json:"approvals"`
	CreatedAt         time.Time        `json:"createdAt"`
	UpdatedAt         time.Time        `json:"updatedAt"`
	DeviceGroup       string           `json:"deviceGroup,omitempty"`
}

// Page 是统一分页响应。
type Page[T any] struct {
	Items    []T `json:"items"`
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
	Total    int `json:"total"`
}

const (
	defaultPageSize = 20
	maxPageSize     = 200
	// maskedValue 表示列表接口不提供 L3 明文；显式请求明文需走授权与审计接口。
	maskedValue = "***"
)

// DeviceSensitive 是授权后返回的 L3 明文集合，仅用于控制面 BFF 审计后转发单个字段。
type DeviceSensitive struct {
	DeviceIDHash string `json:"-"`
	Hostname     string `json:"hostname"`
	IP           string `json:"ip"`
	MAC          string `json:"mac"`
}

// PostgresStore 是区域 PostgreSQL 只读查询实现。
type PostgresStore struct {
	pool       *pgxpool.Pool
	cipher     *l3.EnvelopeService
	maskPolicy l3.MaskPolicy
}

// PostgresStoreOption 配置只读查询存储的可选行为。
type PostgresStoreOption func(*PostgresStore)

// WithMaskPolicy 注入 FR-NRM-02 可配置脱敏策略；零值保持设计默认策略。
func WithMaskPolicy(policy l3.MaskPolicy) PostgresStoreOption {
	return func(store *PostgresStore) {
		if strings.TrimSpace(policy.Placeholder) == "" {
			return
		}
		store.maskPolicy = policy
	}
}

// NewPostgresStore 创建只读查询存储；独立的 L3 信封服务用于在内存中解密封装字段。
func NewPostgresStore(pool *pgxpool.Pool, cipher *l3.EnvelopeService, options ...PostgresStoreOption) *PostgresStore {
	store := &PostgresStore{pool: pool, cipher: cipher, maskPolicy: l3.DefaultMaskPolicy()}
	for _, option := range options {
		option(store)
	}
	return store
}

// ListComplianceResults 按租户与区域分页查询检测结果。
func (s *PostgresStore) ListComplianceResults(
	ctx context.Context, scope Scope, paging Paging, filter ComplianceFilter) (Page[ComplianceResult], error) {
	if err := validatePaging(paging); err != nil {
		return Page[ComplianceResult]{}, err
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
	appendEqual("verdict", filter.Verdict)
	appendEqual("risk_level", filter.RiskLevel)
	if hash := strings.ToLower(strings.TrimSpace(filter.DeviceIDHash)); hash != "" {
		args = append(args, hash)
		placeholder := len(args)
		aliasSubquery := fmt.Sprintf(`(
			SELECT encode(source_hash, 'hex') FROM device_merge_history m
			WHERE m.tenant_id = $1 AND m.region_id = $2 AND m.status = 'MERGED'
			  AND encode(m.target_hash, 'hex') = $%[1]d
			UNION
			SELECT encode(target_hash, 'hex') FROM device_merge_history m
			WHERE m.tenant_id = $1 AND m.region_id = $2 AND m.status = 'MERGED'
			  AND encode(m.source_hash, 'hex') = $%[1]d)`, placeholder)
		conditions = append(conditions, fmt.Sprintf(
			"(encode(device_id_hash, 'hex') = $%[1]d OR encode(device_id_hash_previous, 'hex') = $%[1]d"+
				" OR encode(device_id_hash, 'hex') IN %[2]s OR encode(device_id_hash_previous, 'hex') IN %[2]s)",
			placeholder, aliasSubquery))
	}
	appendEqual("rule_id", filter.RuleID)
	if filter.StartTime != nil {
		args = append(args, *filter.StartTime)
		conditions = append(conditions, fmt.Sprintf("evaluated_at >= $%d", len(args)))
	}
	if filter.EndTime != nil {
		args = append(args, *filter.EndTime)
		conditions = append(conditions, fmt.Sprintf("evaluated_at <= $%d", len(args)))
	}
	if filter.FalsePositive != nil {
		args = append(args, *filter.FalsePositive)
		conditions = append(conditions, fmt.Sprintf("false_positive = $%d", len(args)))
	}
	var groupErr error
	conditions, args, groupErr = appendDeviceGroupFilter(
		scope, conditions, args, "device_group", filter.DeviceGroup)
	if groupErr != nil {
		return Page[ComplianceResult]{}, groupErr
	}
	where := strings.Join(conditions, " AND ")

	tx, err := s.begin(ctx, scope)
	if err != nil {
		return Page[ComplianceResult]{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var total int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM compliance_result WHERE "+where, args...).Scan(&total); err != nil {
		return Page[ComplianceResult]{}, fmt.Errorf("query: count compliance results: %w", err)
	}

	queryArgs := append(append([]any{}, args...), paging.PageSize, (paging.Page-1)*paging.PageSize)
	rows, err := tx.Query(ctx, `
		SELECT result_id, tenant_id::text, region_id::text, encode(device_id_hash, 'hex'),
		       verdict, risk_level, COALESCE(risk_score, 0), rule_id, rule_version, matched_evidence, evaluated_at,
		       COALESCE(cost_ms, 0), false_positive, false_positive_marked_at,
		       COALESCE(false_positive_marked_by, ''), COALESCE(false_positive_reason, ''),
		       COALESCE(false_positive_category, ''), COALESCE(false_positive_review_id, ''),
		       COALESCE(device_group, 'default')
		FROM compliance_result
		WHERE `+where+`
		ORDER BY evaluated_at DESC, result_id
		LIMIT $`+fmt.Sprint(len(args)+1)+` OFFSET $`+fmt.Sprint(len(args)+2), queryArgs...)
	if err != nil {
		return Page[ComplianceResult]{}, fmt.Errorf("query: list compliance results: %w", err)
	}
	defer rows.Close()

	items := make([]ComplianceResult, 0, paging.PageSize)
	for rows.Next() {
		var item ComplianceResult
		var evidence []byte
		if err := rows.Scan(
			&item.ResultID, &item.TenantID, &item.RegionID, &item.DeviceIDHash,
			&item.Verdict, &item.RiskLevel, &item.RiskScore, &item.RuleID, &item.RuleVersion,
			&evidence, &item.EvaluatedAt, &item.CostMs, &item.FalsePositive, &item.FalsePositiveMarkedAt,
			&item.FalsePositiveMarkedBy, &item.FalsePositiveReason,
			&item.FalsePositiveCategory, &item.FalsePositiveReviewID, &item.DeviceGroup); err != nil {
			return Page[ComplianceResult]{}, fmt.Errorf("query: scan compliance result: %w", err)
		}
		if err := json.Unmarshal(evidence, &item.MatchedEvidence); err != nil {
			return Page[ComplianceResult]{}, fmt.Errorf("query: decode matched evidence: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page[ComplianceResult]{}, fmt.Errorf("query: iterate compliance results: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Page[ComplianceResult]{}, fmt.Errorf("query: commit compliance result query: %w", err)
	}
	return Page[ComplianceResult]{Items: items, Page: paging.Page, PageSize: paging.PageSize, Total: total}, nil
}

// GetComplianceResult 在租户与区域数据域内读取单条脱敏检测结果。
func (s *PostgresStore) GetComplianceResult(
	ctx context.Context, scope Scope, resultID string) (ComplianceResult, error) {
	tx, err := s.begin(ctx, scope)
	if err != nil {
		return ComplianceResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var item ComplianceResult
	var evidence []byte
	err = tx.QueryRow(ctx, `
		SELECT result_id, tenant_id::text, region_id::text, encode(device_id_hash, 'hex'),
		       verdict, risk_level, COALESCE(risk_score, 0), rule_id, rule_version, matched_evidence, evaluated_at,
		       COALESCE(cost_ms, 0), false_positive, false_positive_marked_at,
		       COALESCE(false_positive_marked_by, ''), COALESCE(false_positive_reason, ''),
		       COALESCE(false_positive_category, ''), COALESCE(false_positive_review_id, ''),
		       COALESCE(device_group, 'default')
		FROM compliance_result
		WHERE tenant_id = $1 AND region_id = $2 AND result_id = $3`,
		scope.TenantID, scope.RegionID, resultID).Scan(
		&item.ResultID, &item.TenantID, &item.RegionID, &item.DeviceIDHash,
		&item.Verdict, &item.RiskLevel, &item.RiskScore, &item.RuleID, &item.RuleVersion,
		&evidence, &item.EvaluatedAt, &item.CostMs, &item.FalsePositive, &item.FalsePositiveMarkedAt,
		&item.FalsePositiveMarkedBy, &item.FalsePositiveReason,
		&item.FalsePositiveCategory, &item.FalsePositiveReviewID, &item.DeviceGroup)
	if errors.Is(err, pgx.ErrNoRows) {
		return ComplianceResult{}, ErrNotFound
	}
	if err != nil {
		return ComplianceResult{}, fmt.Errorf("query: get compliance result: %w", err)
	}
	if !scope.AllowsDeviceGroup(item.DeviceGroup) {
		return ComplianceResult{}, fmt.Errorf("%w: deviceGroup=%s", ErrForbidden, item.DeviceGroup)
	}
	if err := json.Unmarshal(evidence, &item.MatchedEvidence); err != nil {
		return ComplianceResult{}, fmt.Errorf("query: decode matched evidence: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ComplianceResult{}, fmt.Errorf("query: commit compliance result detail: %w", err)
	}
	return item, nil
}

// ListDevices 查询设备资产摘要。列表只返回 *** 占位，L3 明文不进入该接口。
func (s *PostgresStore) ListDevices(
	ctx context.Context, scope Scope, paging Paging, filter DeviceFilter) (Page[Device], error) {
	if err := validatePaging(paging); err != nil {
		return Page[Device]{}, err
	}

	dbStatus := ""
	if filter.Status != "" {
		mapped, ok := deviceStatusToDB[filter.Status]
		if !ok {
			return Page[Device]{}, fmt.Errorf("%w: status=%s", ErrInvalidFilter, filter.Status)
		}
		dbStatus = mapped
	}

	deviceHashExpr := "COALESCE(d.mac_hmac, d.hostname_hmac, d.ip_hmac)"
	previousDeviceHashExpr := "COALESCE(d.mac_hmac_previous, d.hostname_hmac_previous, d.ip_hmac_previous)"
	conditions := []string{
		"d.tenant_id = $1",
		"d.region_id = $2",
		"d.deleted_at IS NULL",
		deviceHashExpr + " IS NOT NULL",
	}
	args := []any{scope.TenantID, scope.RegionID}
	if dbStatus != "" {
		args = append(args, dbStatus)
		conditions = append(conditions, fmt.Sprintf("d.status = $%d", len(args)))
	}
	if keyword := strings.ToLower(strings.TrimSpace(filter.Keyword)); keyword != "" {
		args = append(args, keyword)
		conditions = append(conditions, fmt.Sprintf(
			"position($%d in encode(%s, 'hex')) > 0", len(args), deviceHashExpr))
	}
	var groupErr error
	conditions, args, groupErr = appendDeviceGroupFilter(
		scope, conditions, args, "d.device_group", filter.DeviceGroup)
	if groupErr != nil {
		return Page[Device]{}, groupErr
	}
	where := strings.Join(conditions, " AND ")
	from := `
		FROM device d
		LEFT JOIN LATERAL (
			SELECT cr.risk_level
			FROM compliance_result cr
			WHERE cr.tenant_id = d.tenant_id
			  AND cr.region_id = d.region_id
			  AND (cr.device_id = d.id
			       OR cr.device_id_hash IN (` + deviceHashExpr + `, ` + previousDeviceHashExpr + `)
			       OR cr.device_id_hash_previous IN (` + deviceHashExpr + `, ` + previousDeviceHashExpr + `))
			ORDER BY cr.evaluated_at DESC
			LIMIT 1
		) latest ON true
		WHERE ` + where

	tx, err := s.begin(ctx, scope)
	if err != nil {
		return Page[Device]{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var total int
	if err := tx.QueryRow(ctx, "SELECT count(*) "+from, args...).Scan(&total); err != nil {
		return Page[Device]{}, fmt.Errorf("query: count devices: %w", err)
	}

	queryArgs := append(append([]any{}, args...), paging.PageSize, (paging.Page-1)*paging.PageSize)
	rows, err := tx.Query(ctx, `
		SELECT encode(`+deviceHashExpr+`, 'hex'),
		       d.status, COALESCE(latest.risk_level, 'LOW'), COALESCE(d.last_seen, d.created_at),
		       d.hostname_cipher, d.ip_cipher,
		       COALESCE(d.vendor, ''), COALESCE(d.model, ''), COALESCE(d.os_type, ''),
		       COALESCE(d.os_version, ''), COALESCE(d.device_type, ''),
		       COALESCE(d.open_ports, '[]'::jsonb), COALESCE(d.device_group, 'default')`+from+`
		ORDER BY d.last_seen DESC NULLS LAST, d.id
		LIMIT $`+fmt.Sprint(len(args)+1)+` OFFSET $`+fmt.Sprint(len(args)+2), queryArgs...)
	if err != nil {
		return Page[Device]{}, fmt.Errorf("query: list devices: %w", err)
	}
	defer rows.Close()

	items := make([]Device, 0, paging.PageSize)
	for rows.Next() {
		var item Device
		var status string
		var hostnameCipher, ipCipher, openPortsRaw []byte
		if err := rows.Scan(
			&item.DeviceIDHash, &status, &item.RiskLevel, &item.LastSeenAt,
			&hostnameCipher, &ipCipher,
			&item.Vendor, &item.Model, &item.OSType, &item.OSVersion, &item.DeviceType,
			&openPortsRaw, &item.DeviceGroup); err != nil {
			return Page[Device]{}, fmt.Errorf("query: scan device: %w", err)
		}
		item.Status = deviceStatusFromDB(status)
		item.HostnameMasked = s.maskHostname(ctx, hostnameCipher)
		item.IPMasked = s.maskIP(ctx, ipCipher)
		item.OpenPorts = []int{}
		if len(openPortsRaw) > 0 {
			if err := json.Unmarshal(openPortsRaw, &item.OpenPorts); err != nil {
				item.OpenPorts = []int{}
			}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page[Device]{}, fmt.Errorf("query: iterate devices: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Page[Device]{}, fmt.Errorf("query: commit device query: %w", err)
	}
	return Page[Device]{Items: items, Page: paging.Page, PageSize: paging.PageSize, Total: total}, nil
}

// ListActions 按租户与区域分页查询处置指令。
func (s *PostgresStore) ListActions(
	ctx context.Context, scope Scope, paging Paging, filter ActionFilter) (Page[Action], error) {
	if err := validatePaging(paging); err != nil {
		return Page[Action]{}, err
	}
	if filter.State != "" && !validActionStates[filter.State] {
		return Page[Action]{}, fmt.Errorf("%w: state=%s", ErrInvalidFilter, filter.State)
	}

	conditions := []string{"tenant_id = $1", "region_id = $2"}
	args := []any{scope.TenantID, scope.RegionID}
	if filter.State != "" {
		args = append(args, filter.State)
		conditions = append(conditions, fmt.Sprintf("state = $%d", len(args)))
	}
	var groupErr error
	conditions, args, groupErr = appendDeviceGroupFilter(
		scope, conditions, args, "device_group", filter.DeviceGroup)
	if groupErr != nil {
		return Page[Action]{}, groupErr
	}
	where := strings.Join(conditions, " AND ")

	tx, err := s.begin(ctx, scope)
	if err != nil {
		return Page[Action]{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var total int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM action WHERE "+where, args...).Scan(&total); err != nil {
		return Page[Action]{}, fmt.Errorf("query: count actions: %w", err)
	}

	queryArgs := append(append([]any{}, args...), paging.PageSize, (paging.Page-1)*paging.PageSize)
	rows, err := tx.Query(ctx, `
		SELECT action_id, tenant_id::text, region_id::text, encode(device_id_hash, 'hex'),
		       action_type, COALESCE(target, ''), state, rule_version, command_id,
		       created_at, updated_at,
		       require_approval, approval_state, required_approvals, approval_expires_at,
		       COALESCE(approved_by, ''), approved_at, COALESCE(approval_note, ''),
		       effective_from, effective_until, COALESCE(device_group, 'default'),
		       COALESCE((
		           SELECT json_agg(json_build_object(
		               'approver', ap.approver, 'decision', ap.decision, 'note', ap.note,
		               'changeTicket', COALESCE(ap.change_ticket, ''),
		               'singleOperator', ap.single_operator, 'decidedAt', ap.decided_at)
		               ORDER BY ap.decided_at, ap.approver)
		           FROM action_approval ap
		           WHERE ap.tenant_id = action.tenant_id AND ap.region_id = action.region_id
		             AND ap.action_id = action.id
		       ), '[]'::json)::text
		FROM action
		WHERE `+where+`
		ORDER BY created_at DESC, action_id
		LIMIT $`+fmt.Sprint(len(args)+1)+` OFFSET $`+fmt.Sprint(len(args)+2), queryArgs...)
	if err != nil {
		return Page[Action]{}, fmt.Errorf("query: list actions: %w", err)
	}
	defer rows.Close()

	items := make([]Action, 0, paging.PageSize)
	for rows.Next() {
		var item Action
		var (
			approvalExpiresAt, approvedAt, effectiveFrom, effectiveUntil *time.Time
			approvalsJSON                                                string
		)
		if err := rows.Scan(
			&item.ActionID, &item.TenantID, &item.RegionID, &item.DeviceIDHash,
			&item.ActionType, &item.Target, &item.State, &item.RuleVersion,
			&item.CommandID, &item.CreatedAt, &item.UpdatedAt,
			&item.RequireApproval, &item.ApprovalState, &item.RequiredApprovals,
			&approvalExpiresAt, &item.ApprovedBy, &approvedAt, &item.ApprovalNote,
			&effectiveFrom, &effectiveUntil, &item.DeviceGroup, &approvalsJSON); err != nil {
			return Page[Action]{}, fmt.Errorf("query: scan action: %w", err)
		}
		item.ApprovalExpiresAt = approvalExpiresAt
		item.ApprovedAt = approvedAt
		item.EffectiveFrom = effectiveFrom
		item.EffectiveUntil = effectiveUntil
		item.Approvals = []ActionApproval{}
		if err := json.Unmarshal([]byte(approvalsJSON), &item.Approvals); err != nil {
			return Page[Action]{}, fmt.Errorf("query: decode action approvals: %w", err)
		}
		if item.State == "ROLLED_BACK" {
			rollback := "回滚已完成"
			item.RollbackState = &rollback
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page[Action]{}, fmt.Errorf("query: iterate actions: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Page[Action]{}, fmt.Errorf("query: commit action query: %w", err)
	}
	return Page[Action]{Items: items, Page: paging.Page, PageSize: paging.PageSize, Total: total}, nil
}

// DeviceSensitive 在只读事务内按租户域读取设备并短暂解密 L3 字段。
// 调用方（控制面 BFF）必须已完成 device:sensitive:read 授权并写入审计。
func (s *PostgresStore) DeviceSensitive(
	ctx context.Context, scope Scope, deviceIDHash string) (DeviceSensitive, error) {
	tx, err := s.begin(ctx, scope)
	if err != nil {
		return DeviceSensitive{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		matchedHash                         string
		hostnameCipher, ipCipher, macCipher []byte
		deviceGroup                         string
	)
	err = tx.QueryRow(ctx, `
		SELECT encode(COALESCE(mac_hmac, hostname_hmac, ip_hmac), 'hex'),
		       hostname_cipher, ip_cipher, mac_cipher, COALESCE(device_group, 'default')
		FROM device
		WHERE tenant_id = $1 AND region_id = $2 AND deleted_at IS NULL
		  AND (encode(mac_hmac, 'hex') = $3
		       OR encode(hostname_hmac, 'hex') = $3
		       OR encode(ip_hmac, 'hex') = $3
		       OR encode(mac_hmac_previous, 'hex') = $3
		       OR encode(hostname_hmac_previous, 'hex') = $3
		       OR encode(ip_hmac_previous, 'hex') = $3)
		ORDER BY last_seen DESC NULLS LAST, id
		LIMIT 1`, scope.TenantID, scope.RegionID, deviceIDHash).
		Scan(&matchedHash, &hostnameCipher, &ipCipher, &macCipher, &deviceGroup)
	if errors.Is(err, pgx.ErrNoRows) {
		return DeviceSensitive{}, ErrNotFound
	}
	if err != nil {
		return DeviceSensitive{}, fmt.Errorf("query: get device sensitive: %w", err)
	}
	if !scope.AllowsDeviceGroup(deviceGroup) {
		return DeviceSensitive{}, fmt.Errorf("%w: deviceGroup=%s", ErrForbidden, deviceGroup)
	}
	if err := tx.Commit(ctx); err != nil {
		return DeviceSensitive{}, fmt.Errorf("query: commit device sensitive query: %w", err)
	}

	hostname, err := s.cipher.Decrypt(ctx, hostnameCipher)
	if err != nil {
		return DeviceSensitive{}, fmt.Errorf("query: decrypt hostname: %w", err)
	}
	ip, err := s.cipher.Decrypt(ctx, ipCipher)
	if err != nil {
		return DeviceSensitive{}, fmt.Errorf("query: decrypt ip: %w", err)
	}
	mac, err := s.cipher.Decrypt(ctx, macCipher)
	if err != nil {
		return DeviceSensitive{}, fmt.Errorf("query: decrypt mac: %w", err)
	}
	return DeviceSensitive{
		DeviceIDHash: matchedHash,
		Hostname:     hostname,
		IP:           ip,
		MAC:          mac,
	}, nil
}

func (s *PostgresStore) maskHostname(ctx context.Context, ciphertext []byte) string {
	if len(ciphertext) == 0 || s.cipher == nil {
		return s.maskPolicy.Placeholder
	}
	plaintext, err := s.cipher.Decrypt(ctx, ciphertext)
	if err != nil || plaintext == "" {
		return s.maskPolicy.Placeholder
	}
	return s.maskPolicy.MaskHostname(plaintext)
}

func (s *PostgresStore) maskIP(ctx context.Context, ciphertext []byte) string {
	if len(ciphertext) == 0 || s.cipher == nil {
		return s.maskPolicy.Placeholder
	}
	plaintext, err := s.cipher.Decrypt(ctx, ciphertext)
	if err != nil || plaintext == "" {
		return s.maskPolicy.Placeholder
	}
	return s.maskPolicy.MaskIP(plaintext)
}

func (s *PostgresStore) begin(ctx context.Context, scope Scope) (pgx.Tx, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("query: postgres store requires a pool")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("query: begin read-only transaction: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		SELECT set_config('tcgp.tenant_id', $1, true),
		       set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		_ = tx.Rollback(ctx)
		return nil, fmt.Errorf("query: set tenant and region scope: %w", err)
	}
	return tx, nil
}

func validatePaging(paging Paging) error {
	if paging.Page < 1 || paging.PageSize < 1 || paging.PageSize > maxPageSize {
		return fmt.Errorf("%w: page=%d pageSize=%d", ErrInvalidPaging, paging.Page, paging.PageSize)
	}
	return nil
}

var deviceStatusToDB = map[string]string{
	"ONLINE":      "ACTIVE",
	"STALE":       "STALE",
	"OFFLINE":     "INACTIVE",
	"ARCHIVED":    "ARCHIVED",
	"QUARANTINED": "QUARANTINED",
	"BLOCKED":     "BLOCKED",
	"UNKNOWN":     "UNKNOWN",
}

func deviceStatusFromDB(status string) string {
	switch status {
	case "ACTIVE":
		return "ONLINE"
	case "STALE":
		return "STALE"
	case "INACTIVE":
		return "OFFLINE"
	case "ARCHIVED":
		return "ARCHIVED"
	case "QUARANTINED":
		return "QUARANTINED"
	case "BLOCKED":
		return "BLOCKED"
	case "UNKNOWN":
		return "UNKNOWN"
	default:
		return "UNKNOWN"
	}
}

var validActionStates = map[string]bool{
	"CREATED": true, "VALIDATING": true, "INVALID": true, "APPROVED": true,
	"REJECTED": true, "DISPATCHING": true, "VERIFYING": true, "EFFECTIVE": true,
	"RETRYING": true, "COMPENSATING": true, "ROLLED_BACK": true, "FAILED": true,
}
