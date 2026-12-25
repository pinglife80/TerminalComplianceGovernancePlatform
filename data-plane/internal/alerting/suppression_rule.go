package alerting

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tcgp/data-plane/internal/regionaudit"
)

var (
	suppressionRuleIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	suppressionObjectPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)
	suppressionActionPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,64}$`)
	suppressionDevicePattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// SuppressionRule 是可配置告警抑制规则（FR-ALT-03、系统设计 §5.8）：
// 按设备 HMAC、规则与动作维度（可组合）抑制通知；告警记录与审计仍保留。
type SuppressionRule struct {
	ID           string     `json:"suppressionId,omitempty"`
	Name         string     `json:"name"`
	DeviceIDHash string     `json:"deviceIdHash,omitempty"`
	RuleID       string     `json:"ruleId,omitempty"`
	ActionType   string     `json:"actionType,omitempty"`
	Sources      []Source   `json:"sources,omitempty"`
	Levels       []Level    `json:"levels,omitempty"`
	Kinds        []string   `json:"kinds,omitempty"`
	Enabled      bool       `json:"enabled"`
	StartsAt     *time.Time `json:"startsAt,omitempty"`
	EndsAt       *time.Time `json:"endsAt,omitempty"`
	Note         string     `json:"note,omitempty"`
	CreatedBy    string     `json:"createdBy,omitempty"`
}

// SuppressionRulePage 是抑制规则列表响应。
type SuppressionRulePage struct {
	Items []SuppressionRule `json:"items"`
	Total int               `json:"total"`
}

func validSuppressionRuleID(value string) bool {
	return suppressionRuleIDPattern.MatchString(value)
}

// NormalizeAndValidate 规范化并校验抑制规则；至少需要一个抑制维度（设备/规则/动作）。
func (r *SuppressionRule) NormalizeAndValidate() error {
	if r == nil {
		return invalidInput("抑制规则不能为空")
	}
	r.ID = strings.TrimSpace(r.ID)
	r.Name = strings.TrimSpace(r.Name)
	r.DeviceIDHash = strings.ToLower(strings.TrimSpace(r.DeviceIDHash))
	r.RuleID = strings.TrimSpace(r.RuleID)
	r.ActionType = strings.ToUpper(strings.TrimSpace(r.ActionType))
	r.Note = strings.TrimSpace(r.Note)
	r.CreatedBy = strings.TrimSpace(r.CreatedBy)
	if r.ID != "" && !validSuppressionRuleID(r.ID) {
		return invalidInput("suppressionId 仅允许字母、数字、下划线、连字符（1-64 字符）")
	}
	if r.Name == "" || utf8.RuneCountInString(r.Name) > 128 {
		return invalidInput("抑制规则 name 长度必须在 1 到 128 之间")
	}
	if utf8.RuneCountInString(r.Note) > 500 {
		return invalidInput("抑制规则 note 不能超过 500 字符")
	}
	if len(r.CreatedBy) > 128 {
		return invalidInput("抑制规则 createdBy 不能超过 128 字符")
	}
	if r.DeviceIDHash != "" && !suppressionDevicePattern.MatchString(r.DeviceIDHash) {
		return invalidInput("deviceIdHash 必须为 64 位小写十六进制")
	}
	if r.RuleID != "" && !suppressionObjectPattern.MatchString(r.RuleID) {
		return invalidInput("ruleId 仅允许字母、数字、下划线、点、冒号、连字符（1-128 字符）")
	}
	if r.ActionType != "" && !suppressionActionPattern.MatchString(r.ActionType) {
		return invalidInput("actionType 仅允许字母、数字、下划线、点、冒号、连字符（1-64 字符）")
	}
	if r.DeviceIDHash == "" && r.RuleID == "" && r.ActionType == "" {
		return invalidInput("抑制规则至少需要提供 deviceIdHash、ruleId 或 actionType 之一")
	}
	if (r.StartsAt == nil) != (r.EndsAt == nil) {
		return invalidInput("startsAt 与 endsAt 必须同时提供或同时省略")
	}
	if r.StartsAt != nil && r.EndsAt != nil {
		if !r.EndsAt.After(*r.StartsAt) {
			return invalidInput("抑制规则 endsAt 必须晚于 startsAt")
		}
		if r.EndsAt.Sub(*r.StartsAt) > maxMaintenanceWindowSpan {
			return invalidInput("抑制规则时间跨度不能超过 30 天")
		}
		start := r.StartsAt.UTC()
		end := r.EndsAt.UTC()
		r.StartsAt, r.EndsAt = &start, &end
	}
	for index := range r.Sources {
		r.Sources[index] = Source(strings.ToUpper(strings.TrimSpace(string(r.Sources[index]))))
		if !r.Sources[index].Valid() {
			return invalidInput("抑制规则 source 非法")
		}
	}
	for index := range r.Levels {
		r.Levels[index] = Level(strings.ToUpper(strings.TrimSpace(string(r.Levels[index]))))
		if !r.Levels[index].Valid() {
			return invalidInput("抑制规则 level 非法")
		}
	}
	for index := range r.Kinds {
		r.Kinds[index] = strings.ToUpper(strings.TrimSpace(r.Kinds[index]))
		if r.Kinds[index] == "" || len(r.Kinds[index]) > 64 {
			return invalidInput("抑制规则 kind 长度必须在 1 到 64 之间")
		}
	}
	return nil
}

// ActiveAt 判断规则在给定时刻是否生效（启用且处于可选时间窗口内，左闭右开）。
func (r SuppressionRule) ActiveAt(now time.Time) bool {
	if !r.Enabled {
		return false
	}
	if r.StartsAt != nil && now.Before(*r.StartsAt) {
		return false
	}
	if r.EndsAt != nil && !now.Before(*r.EndsAt) {
		return false
	}
	return true
}

// MatchesInput 判断告警输入是否命中本规则的设备/规则/动作维度与过滤条件。
func (r SuppressionRule) MatchesInput(input AlertInput) bool {
	if r.DeviceIDHash != "" && !strings.EqualFold(r.DeviceIDHash, strings.TrimSpace(input.DeviceIDHash)) {
		return false
	}
	if r.RuleID != "" && !strings.EqualFold(r.RuleID, strings.TrimSpace(input.RuleID)) {
		return false
	}
	if r.ActionType != "" && !strings.EqualFold(r.ActionType, strings.TrimSpace(input.ActionType)) {
		return false
	}
	if len(r.Sources) > 0 && !sourceInSlice(r.Sources, input.Source) {
		return false
	}
	if len(r.Levels) > 0 && !levelInSlice(r.Levels, input.Level) {
		return false
	}
	if len(r.Kinds) > 0 {
		matched := false
		for _, kind := range r.Kinds {
			if strings.EqualFold(kind, strings.TrimSpace(input.Kind)) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func sourceInSlice(sources []Source, candidate Source) bool {
	for _, item := range sources {
		if strings.EqualFold(string(item), string(candidate)) {
			return true
		}
	}
	return false
}

func levelInSlice(levels []Level, candidate Level) bool {
	for _, item := range levels {
		if strings.EqualFold(string(item), string(candidate)) {
			return true
		}
	}
	return false
}

// SuppressionRuleStore 是告警抑制规则的持久化能力（PostgreSQL 实现，测试可注入内存替身）。
type SuppressionRuleStore interface {
	ListSuppressionRules(context.Context, Scope) ([]SuppressionRule, error)
	ListActiveSuppressionRules(context.Context, Scope, time.Time) ([]SuppressionRule, error)
	CreateSuppressionRule(context.Context, Scope, SuppressionRule, string) (SuppressionRule, error)
	DeleteSuppressionRule(context.Context, Scope, string) (bool, error)
}

// SuppressionRuleService 管理告警抑制规则并写区域审计链（FR-ALT-03）。
type SuppressionRuleService struct {
	store SuppressionRuleStore
	audit AuditAppender
	now   func() time.Time
}

func NewSuppressionRuleService(store SuppressionRuleStore, audit AuditAppender, now func() time.Time) *SuppressionRuleService {
	if now == nil {
		now = time.Now
	}
	return &SuppressionRuleService{store: store, audit: audit, now: now}
}

func (s *SuppressionRuleService) List(ctx context.Context, scope Scope) (SuppressionRulePage, error) {
	if s == nil || s.store == nil {
		return SuppressionRulePage{}, errors.New("alerting: suppression rule store not configured")
	}
	rules, err := s.store.ListSuppressionRules(ctx, scope)
	if err != nil {
		return SuppressionRulePage{}, err
	}
	if rules == nil {
		rules = []SuppressionRule{}
	}
	return SuppressionRulePage{Items: rules, Total: len(rules)}, nil
}

func (s *SuppressionRuleService) Create(
	ctx context.Context, scope Scope, actor string, rule SuppressionRule,
) (SuppressionRule, error) {
	if s == nil || s.store == nil {
		return SuppressionRule{}, errors.New("alerting: suppression rule store not configured")
	}
	if err := rule.NormalizeAndValidate(); err != nil {
		return SuppressionRule{}, err
	}
	if rule.ID == "" {
		id, err := newSuppressionRuleID()
		if err != nil {
			return SuppressionRule{}, err
		}
		rule.ID = id
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "system"
	}
	rule.CreatedBy = actor
	saved, err := s.store.CreateSuppressionRule(ctx, scope, rule, actor)
	if err != nil {
		return SuppressionRule{}, err
	}
	if err := s.auditRule(ctx, scope, actor, "alert.suppression_rule.create", saved, s.now().UTC()); err != nil {
		return saved, err
	}
	return saved, nil
}

func (s *SuppressionRuleService) Delete(
	ctx context.Context, scope Scope, actor, ruleID string,
) (bool, error) {
	if s == nil || s.store == nil {
		return false, errors.New("alerting: suppression rule store not configured")
	}
	ruleID = strings.TrimSpace(ruleID)
	if !validSuppressionRuleID(ruleID) {
		return false, invalidInput("suppressionId 仅允许字母、数字、下划线、连字符（1-64 字符）")
	}
	deleted, err := s.store.DeleteSuppressionRule(ctx, scope, ruleID)
	if err != nil || !deleted {
		return deleted, err
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "system"
	}
	now := s.now().UTC()
	if s.audit != nil {
		after, err := json.Marshal(map[string]any{
			"suppression_id": ruleID, "deleted": true,
		})
		if err != nil {
			return true, err
		}
		if err := s.audit.Append(ctx, regionaudit.Entry{
			Scope: regionaudit.Scope{TenantID: scope.TenantID, RegionID: scope.RegionID},
			Actor: actor, Action: "alert.suppression_rule.delete",
			Resource: "alert-suppression-rule:" + ruleID,
			After:    after, Result: "SUCCESS", OccurredAt: now,
		}); err != nil {
			return true, err
		}
	}
	return true, nil
}

func (s *SuppressionRuleService) auditRule(
	ctx context.Context, scope Scope, actor, action string, rule SuppressionRule, occurredAt time.Time,
) error {
	if s.audit == nil {
		return nil
	}
	after, err := json.Marshal(map[string]any{
		"suppression_id":   rule.ID,
		"name":             rule.Name,
		"device_dimension": rule.DeviceIDHash != "",
		"rule_id":          rule.RuleID,
		"action_type":      rule.ActionType,
		"sources":          rule.Sources,
		"levels":           rule.Levels,
		"kinds":            rule.Kinds,
		"enabled":          rule.Enabled,
		"starts_at":        formatOptionalTime(rule.StartsAt),
		"ends_at":          formatOptionalTime(rule.EndsAt),
		"note":             rule.Note,
		"created_by":       rule.CreatedBy,
	})
	if err != nil {
		return fmt.Errorf("alerting: encode suppression rule audit: %w", err)
	}
	return s.audit.Append(ctx, regionaudit.Entry{
		Scope:    regionaudit.Scope{TenantID: scope.TenantID, RegionID: scope.RegionID},
		Actor:    actor,
		Action:   action,
		Resource: "alert-suppression-rule:" + rule.ID,
		After:    after, Result: "SUCCESS", OccurredAt: occurredAt,
	})
}

func formatOptionalTime(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func newSuppressionRuleID() (string, error) {
	var value [8]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", fmt.Errorf("alerting: generate suppression rule id: %w", err)
	}
	return "sr-" + hex.EncodeToString(value[:]), nil
}

type suppressionRulePayload struct {
	Name         string     `json:"name"`
	DeviceIDHash string     `json:"deviceIdHash,omitempty"`
	RuleID       string     `json:"ruleId,omitempty"`
	ActionType   string     `json:"actionType,omitempty"`
	Sources      []Source   `json:"sources,omitempty"`
	Levels       []Level    `json:"levels,omitempty"`
	Kinds        []string   `json:"kinds,omitempty"`
	Enabled      *bool      `json:"enabled,omitempty"`
	StartsAt     *time.Time `json:"startsAt,omitempty"`
	EndsAt       *time.Time `json:"endsAt,omitempty"`
	Note         string     `json:"note,omitempty"`
}

// NewSuppressionRuleHandler 返回数据面告警抑制规则内部端点：
// GET/POST /api/v1/alert-suppression-rules、DELETE /api/v1/alert-suppression-rules/{suppressionId}。
func NewSuppressionRuleHandler(service *SuppressionRuleService) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/alert-suppression-rules", func(w http.ResponseWriter, r *http.Request) {
		scope, ok := alertScope(w, r)
		if !ok {
			return
		}
		page, err := service.List(r.Context(), scope)
		if err != nil {
			writeAlertError(w, http.StatusInternalServerError, "INTERNAL_500", "抑制规则查询失败")
			return
		}
		writeAlertJSON(w, http.StatusOK, page)
	})
	mux.HandleFunc("POST /api/v1/alert-suppression-rules", func(w http.ResponseWriter, r *http.Request) {
		scope, ok := alertScope(w, r)
		if !ok {
			return
		}
		actor, ok := requireAlertActor(w, r)
		if !ok {
			return
		}
		var payload suppressionRulePayload
		decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&payload); err != nil {
			writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "请求正文格式非法")
			return
		}
		if err := decoder.Decode(&struct{}{}); err != io.EOF {
			writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", "请求正文必须为单个 JSON 对象")
			return
		}
		enabled := true
		if payload.Enabled != nil {
			enabled = *payload.Enabled
		}
		rule, err := service.Create(r.Context(), scope, actor, SuppressionRule{
			Name: payload.Name, DeviceIDHash: payload.DeviceIDHash, RuleID: payload.RuleID,
			ActionType: payload.ActionType, Sources: payload.Sources, Levels: payload.Levels,
			Kinds: payload.Kinds, Enabled: enabled, StartsAt: payload.StartsAt,
			EndsAt: payload.EndsAt, Note: payload.Note,
		})
		if err != nil {
			if errors.Is(err, ErrInvalidAlert) || errors.Is(err, ErrScopeRequired) {
				writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", err.Error())
				return
			}
			writeAlertError(w, http.StatusInternalServerError, "INTERNAL_500", "抑制规则创建失败")
			return
		}
		writeAlertJSON(w, http.StatusCreated, rule)
	})
	mux.HandleFunc("DELETE /api/v1/alert-suppression-rules/{suppressionId}", func(w http.ResponseWriter, r *http.Request) {
		scope, ok := alertScope(w, r)
		if !ok {
			return
		}
		actor, ok := requireAlertActor(w, r)
		if !ok {
			return
		}
		ruleID := strings.TrimSpace(r.PathValue("suppressionId"))
		deleted, err := service.Delete(r.Context(), scope, actor, ruleID)
		if err != nil {
			if errors.Is(err, ErrInvalidAlert) {
				writeAlertError(w, http.StatusUnprocessableEntity, "VAL_422", err.Error())
				return
			}
			writeAlertError(w, http.StatusInternalServerError, "INTERNAL_500", "抑制规则删除失败")
			return
		}
		if !deleted {
			writeAlertError(w, http.StatusNotFound, "RES_404", "抑制规则不存在")
			return
		}
		writeAlertJSON(w, http.StatusOK, map[string]any{"deleted": true, "suppressionId": ruleID})
	})
	return mux
}
