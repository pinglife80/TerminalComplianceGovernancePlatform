package enforcement

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/regionaudit"
)

// PostgresVRPAuditSink 将 VRP 适配器的连接/下发/回读/回滚/探测事件写入区域审计哈希链。
type PostgresVRPAuditSink struct {
	scope  CommandScope
	writer *regionaudit.Writer
	now    func() time.Time
}

func NewPostgresVRPAuditSink(pool *pgxpool.Pool, scope CommandScope) *PostgresVRPAuditSink {
	sink := &PostgresVRPAuditSink{scope: scope, now: time.Now}
	if pool != nil {
		sink.writer = regionaudit.NewWriter(pool)
	}
	return sink
}

// Record 实现 VRPAuditSink；单条事件写失败记录日志，不影响设备执行返回。
func (s *PostgresVRPAuditSink) Record(event VRPAuditEvent) {
	if s == nil || s.writer == nil || s.scope.TenantID == "" || s.scope.RegionID == "" {
		return
	}
	operation := strings.ToLower(strings.TrimSpace(event.Operation))
	if operation == "" {
		operation = "unknown"
	}
	result := "SUCCESS"
	if strings.EqualFold(event.Status, string(StatusFailed)) {
		result = "FAILURE"
	}
	after, err := json.Marshal(map[string]any{
		"operation":      event.Operation,
		"device_id_hash": event.DeviceIDHash,
		"command_id":     event.CommandID,
		"action_type":    event.ActionType,
		"target":         event.Target,
		"status":         event.Status,
		"error_kind":     event.ErrorKind,
		"changed":        event.Changed,
		"entries":        event.Entries,
		"detail":         event.Detail,
	})
	if err != nil {
		log.Printf("vrp audit encode failed: %v", err)
		return
	}
	occurredAt := event.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = s.now()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	resource := "device:" + event.DeviceIDHash
	if event.CommandID != "" {
		resource = "command:" + event.CommandID
	}
	if err := s.writer.Append(ctx, regionaudit.Entry{
		Scope:      regionaudit.Scope{TenantID: s.scope.TenantID, RegionID: s.scope.RegionID},
		Actor:      "enforcement-vrp",
		Action:     "vrp." + operation,
		Resource:   resource,
		After:      after,
		Result:     result,
		TraceID:    event.CommandID,
		OccurredAt: occurredAt,
	}); err != nil {
		log.Printf("vrp audit append failed action=vrp.%s resource=%s: %v", operation, resource, err)
	}
}
