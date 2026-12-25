// Package identityconflict 管理跨设备身份字段冲突待确认队列（FR-IDN-02）。
package identityconflict

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// Scope 限制一次数据库操作只能访问一个租户与区域。
type Scope struct {
	TenantID string
	RegionID string
}

var (
	// ErrInvalid 表示冲突查询或处理参数非法。
	ErrInvalid = errors.New("identityconflict: invalid request")
	// ErrNotFound 表示冲突记录不存在或不属于当前租户/区域。
	ErrNotFound = errors.New("identityconflict: not found")
	// ErrConflict 表示冲突记录已处理，不能重复处理。
	ErrConflict = errors.New("identityconflict: conflict already resolved")
)

// Conflict 是跨设备身份冲突的脱敏视图。
type Conflict struct {
	ConflictID              string     `json:"conflictId"`
	TenantID                string     `json:"tenantId"`
	RegionID                string     `json:"regionId"`
	DeviceIDHash            string     `json:"deviceIdHash"`
	ConflictingDeviceIDHash string     `json:"conflictingDeviceIdHash"`
	Field                   string     `json:"field"`
	ValueMasked             string     `json:"valueMasked"`
	Source                  string     `json:"source"`
	Weight                  float64    `json:"weight"`
	ObservedAt              time.Time  `json:"observedAt"`
	Status                  string     `json:"status"`
	Note                    string     `json:"note"`
	ResolvedBy              string     `json:"resolvedBy,omitempty"`
	ResolvedAt              *time.Time `json:"resolvedAt,omitempty"`
	CreatedAt               time.Time  `json:"createdAt"`
}

// ResolveInput 是人工确认/忽略冲突的参数。
type ResolveInput struct {
	Decision string
	Note     string
	Actor    string
}

// Store 持久化冲突队列并执行确认/忽略。
type Store interface {
	List(context.Context, Scope, string) ([]Conflict, error)
	Resolve(context.Context, Scope, string, string, string, string, time.Time) (Conflict, error)
}

// AuditWriter 将冲突处理操作追加到区域审计链。
type AuditWriter interface {
	Record(ctx context.Context, scope Scope, actor, action, resource string,
		before, after map[string]any, result string, occurredAt time.Time) error
}

// Service 提供冲突队列查询与人工处理。
type Service struct {
	store Store
	audit AuditWriter
	now   func() time.Time
}

type ServiceOption func(*Service)

func WithClock(now func() time.Time) ServiceOption {
	return func(s *Service) {
		if now != nil {
			s.now = now
		}
	}
}

func NewService(store Store, audit AuditWriter, options ...ServiceOption) *Service {
	service := &Service{store: store, audit: audit, now: time.Now}
	for _, option := range options {
		option(service)
	}
	return service
}

// List 返回当前租户/区域的冲突列表，status 为空时返回全部状态。
func (s *Service) List(ctx context.Context, scope Scope, status string) ([]Conflict, error) {
	if err := validateScope(scope); err != nil {
		return nil, err
	}
	normalized := strings.ToUpper(strings.TrimSpace(status))
	if normalized != "" && normalized != "OPEN" && normalized != "CONFIRMED" && normalized != "DISMISSED" {
		return nil, fmt.Errorf("%w: status must be OPEN/CONFIRMED/DISMISSED", ErrInvalid)
	}
	items, err := s.store.List(ctx, scope, normalized)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []Conflict{}
	}
	return items, nil
}

// Resolve 人工确认（CONFIRMED）或忽略（DISMISSED）冲突并写区域审计。
func (s *Service) Resolve(ctx context.Context, scope Scope, conflictID string, input ResolveInput) (Conflict, error) {
	if err := validateScope(scope); err != nil {
		return Conflict{}, err
	}
	normalizedID := strings.TrimSpace(conflictID)
	var parsed pgtype.UUID
	if parsed.Scan(normalizedID) != nil {
		return Conflict{}, fmt.Errorf("%w: conflictId must be UUID", ErrInvalid)
	}
	decision := strings.ToUpper(strings.TrimSpace(input.Decision))
	if decision != "CONFIRMED" && decision != "DISMISSED" {
		return Conflict{}, fmt.Errorf("%w: decision must be CONFIRMED or DISMISSED", ErrInvalid)
	}
	note := strings.TrimSpace(input.Note)
	if len([]rune(note)) > 512 {
		return Conflict{}, fmt.Errorf("%w: note exceeds 512 chars", ErrInvalid)
	}
	actor := strings.TrimSpace(input.Actor)
	if actor == "" || len([]rune(actor)) > 128 {
		return Conflict{}, fmt.Errorf("%w: actor is required", ErrInvalid)
	}
	now := s.now().UTC()
	resolved, err := s.store.Resolve(ctx, scope, normalizedID, decision, note, actor, now)
	if err != nil {
		return Conflict{}, err
	}
	if s.audit != nil {
		before := map[string]any{"status": "OPEN"}
		after := map[string]any{
			"conflict_id":                resolved.ConflictID,
			"decision":                   decision,
			"status":                     resolved.Status,
			"field":                      resolved.Field,
			"device_id_hash":             resolved.DeviceIDHash,
			"conflicting_device_id_hash": resolved.ConflictingDeviceIDHash,
			"observed_at":                resolved.ObservedAt.UTC().Format(time.RFC3339),
			"note":                       resolved.Note,
		}
		if auditErr := s.audit.Record(ctx, scope, actor, "identity.conflict.resolve",
			"identity-conflict:"+resolved.ConflictID, before, after, "SUCCESS", now); auditErr != nil {
			return Conflict{}, auditErr
		}
	}
	return resolved, nil
}

func validateScope(scope Scope) error {
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.RegionID) == "" {
		return fmt.Errorf("%w: tenant and region scope are required", ErrInvalid)
	}
	return nil
}
