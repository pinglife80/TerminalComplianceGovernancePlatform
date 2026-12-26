package enforcement

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	headerTenant       = "X-Tenant-Id"
	headerRegion       = "X-Region-Id"
	headerUserID       = "X-User-Id"
	headerRoles        = "X-Roles"
	headerDeviceGroups = "X-Device-Groups"
)

var approvalDeviceGroupPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// NewActionApprovalHandler 返回区域内部审批端点：
// POST /api/v1/actions/{actionId}:approve。调用方为控制面 BFF，已完成 RBAC 校验。
func NewActionApprovalHandler(service *ApprovalService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeApprovalError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST")
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/api/v1/actions/")
		if !strings.HasSuffix(path, ":approve") {
			writeApprovalError(w, http.StatusNotFound, "RES_404", "审批端点不存在")
			return
		}
		actionID := strings.TrimSuffix(path, ":approve")
		if actionID == "" || strings.Contains(actionID, "/") || len(actionID) > 128 {
			writeApprovalError(w, http.StatusUnprocessableEntity, "VAL_422", "actionId 长度必须在 1 到 128 之间")
			return
		}
		scope, ok := approvalScope(w, r)
		if !ok {
			return
		}
		actor := strings.TrimSpace(r.Header.Get(headerUserID))
		if actor == "" || len(actor) > 128 {
			writeApprovalError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_REQUIRED", "缺少有效的 X-User-Id")
			return
		}
		if !hasApprovalRole(r.Header.Get(headerRoles)) {
			writeApprovalError(w, http.StatusForbidden, "AUTHZ_403", "缺少审批操作权限")
			return
		}
		var payload approvalPayload
		decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&payload); err != nil {
			writeApprovalError(w, http.StatusUnprocessableEntity, "VAL_422", "请求正文格式非法")
			return
		}
		if payload.Approved == nil || payload.Note == nil {
			writeApprovalError(w, http.StatusUnprocessableEntity, "VAL_422", "approved 与 note 为必填字段")
			return
		}
		request := ApprovalRequest{
			Approved:     *payload.Approved,
			Note:         *payload.Note,
			ChangeTicket: stringValue(payload.ChangeTicket),
		}
		if payload.ValidUntil != nil && strings.TrimSpace(*payload.ValidUntil) != "" {
			parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*payload.ValidUntil))
			if err != nil {
				writeApprovalError(w, http.StatusUnprocessableEntity, "VAL_422", "validUntil 必须为 RFC3339 时间")
				return
			}
			request.ValidUntil = parsed.UTC()
		}
		command, err := service.Approve(r.Context(), scope, actionID, actor, request)
		if err != nil {
			switch {
			case errors.Is(err, ErrCommandNotFound):
				writeApprovalError(w, http.StatusNotFound, "RES_404", "处置动作不存在")
			case errors.Is(err, ErrDeviceGroupForbidden):
				writeApprovalError(w, http.StatusForbidden, "AUTHZ_403", "无权访问该设备组数据域")
			case errors.Is(err, ErrApprovalInvalid):
				writeApprovalError(w, http.StatusUnprocessableEntity, "VAL_422", err.Error())
			case errors.Is(err, ErrApprovalConflict):
				writeApprovalError(w, http.StatusConflict, "CONFLICT_409", err.Error())
			case errors.Is(err, ErrScopeRequired):
				writeApprovalError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_REQUIRED", "租户与区域作用域必填")
			default:
				writeApprovalError(w, http.StatusInternalServerError, "INTERNAL_500", "审批处理失败")
			}
			return
		}
		writeApprovalJSON(w, http.StatusOK, newApprovalResponse(command))
	})
}

type approvalPayload struct {
	Approved     *bool   `json:"approved"`
	Note         *string `json:"note"`
	ValidUntil   *string `json:"validUntil"`
	ChangeTicket *string `json:"changeTicket"`
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func approvalScope(w http.ResponseWriter, r *http.Request) (CommandScope, bool) {
	tenantID := strings.TrimSpace(r.Header.Get(headerTenant))
	regionID := strings.TrimSpace(r.Header.Get(headerRegion))
	if tenantID == "" || regionID == "" {
		writeApprovalError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_REQUIRED", "缺少租户或区域上下文")
		return CommandScope{}, false
	}
	if !validScopeUUID(tenantID) || !validScopeUUID(regionID) {
		writeApprovalError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_INVALID", "租户或区域上下文格式非法")
		return CommandScope{}, false
	}
	deviceGroups, ok := parseApprovalDeviceGroups(r.Header.Get(headerDeviceGroups))
	if !ok {
		writeApprovalError(w, http.StatusUnprocessableEntity, "TENANT_CONTEXT_INVALID", "设备组上下文格式非法")
		return CommandScope{}, false
	}
	return CommandScope{TenantID: tenantID, RegionID: regionID, DeviceGroups: deviceGroups}, true
}

func parseApprovalDeviceGroups(raw string) ([]string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, true
	}
	groups := make([]string, 0)
	for _, item := range strings.Split(trimmed, ",") {
		group := strings.TrimSpace(item)
		if group == "" {
			continue
		}
		if group == "*" {
			return nil, true
		}
		if !approvalDeviceGroupPattern.MatchString(group) {
			return nil, false
		}
		groups = append(groups, group)
	}
	if len(groups) == 0 {
		return nil, true
	}
	return groups, true
}

func validScopeUUID(value string) bool {
	var id pgtype.UUID
	return id.Scan(value) == nil
}

func hasApprovalRole(raw string) bool {
	for _, role := range strings.Split(raw, ",") {
		normalized := strings.ToUpper(strings.TrimSpace(role))
		normalized = strings.TrimPrefix(normalized, "ROLE_")
		if normalized == "ADMIN" || normalized == "OPERATOR" {
			return true
		}
	}
	return false
}

type approvalResponse struct {
	ActionID          string           `json:"actionId"`
	TenantID          string           `json:"tenantId"`
	RegionID          string           `json:"regionId"`
	DeviceIDHash      string           `json:"deviceIdHash"`
	DeviceGroup       string           `json:"deviceGroup,omitempty"`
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
	Approvals         []ApprovalRecord `json:"approvals"`
	CreatedAt         time.Time        `json:"createdAt"`
	UpdatedAt         time.Time        `json:"updatedAt"`
}

func newApprovalResponse(command Command) approvalResponse {
	approvals := command.Approvals
	if approvals == nil {
		approvals = []ApprovalRecord{}
	}
	return approvalResponse{
		ActionID: command.Action.CommandID, TenantID: command.Action.TenantID,
		RegionID: command.Action.RegionID, DeviceIDHash: command.Action.DeviceIDHash,
		DeviceGroup: command.DeviceGroup,
		ActionType:  string(command.Action.ActionType), Target: command.Action.Target,
		State: contractState(command.State), CommandID: command.Action.CommandID,
		RuleVersion:       command.Action.RuleVersion,
		RequireApproval:   command.Approval.Required,
		ApprovalState:     string(command.Approval.State),
		RequiredApprovals: command.Approval.RequiredApprovals,
		ApprovalExpiresAt: optionalTime(command.Approval.ExpiresAt),
		ApprovedBy:        command.Approval.ApprovedBy,
		ApprovedAt:        optionalTime(command.Approval.ApprovedAt),
		ApprovalNote:      command.Approval.Note,
		EffectiveFrom:     optionalTime(command.Approval.EffectiveFrom),
		EffectiveUntil:    optionalTime(command.Approval.EffectiveUntil),
		Approvals:         approvals,
		CreatedAt:         command.CreatedAt, UpdatedAt: command.UpdatedAt,
	}
}

func contractState(state State) string {
	switch state {
	case StatePending:
		return "CREATED"
	case StateRunning:
		return "DISPATCHING"
	case StateSucceeded:
		return "EFFECTIVE"
	default:
		return string(state)
	}
}

func optionalTime(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	utc := value.UTC()
	return &utc
}

type approvalErrorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Details   []any  `json:"details"`
	TraceID   string `json:"traceId"`
	Retryable bool   `json:"retryable"`
}

func writeApprovalError(w http.ResponseWriter, status int, code, message string) {
	writeApprovalJSON(w, status, approvalErrorBody{
		Code: code, Message: message, Details: []any{}, TraceID: "",
		Retryable: status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout,
	})
}

func writeApprovalJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
