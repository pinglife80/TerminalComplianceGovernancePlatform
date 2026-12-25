package fingerprint

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/regionaudit"
)

// PostgresAuditWriter 将指纹库运营操作追加到区域审计哈希链。
type PostgresAuditWriter struct {
	pool   *pgxpool.Pool
	writer *regionaudit.Writer
}

func NewPostgresAuditWriter(pool *pgxpool.Pool) *PostgresAuditWriter {
	writer := &PostgresAuditWriter{pool: pool}
	if pool != nil {
		writer.writer = regionaudit.NewWriter(pool)
	}
	return writer
}

var _ AuditWriter = (*PostgresAuditWriter)(nil)

func (w *PostgresAuditWriter) Record(
	ctx context.Context,
	scope Scope,
	actor, action, resource string,
	before, after map[string]any,
	result string,
	occurredAt time.Time,
) error {
	if w == nil || w.pool == nil {
		return fmt.Errorf("fingerprint: postgres audit writer requires a pool")
	}
	if w.writer == nil {
		w.writer = regionaudit.NewWriter(w.pool)
	}
	beforeRaw, err := json.Marshal(before)
	if err != nil {
		return fmt.Errorf("fingerprint: encode audit before state: %w", err)
	}
	afterRaw, err := json.Marshal(after)
	if err != nil {
		return fmt.Errorf("fingerprint: encode audit after state: %w", err)
	}
	return w.writer.Append(ctx, regionaudit.Entry{
		Scope: regionaudit.Scope{
			TenantID: scope.TenantID,
			RegionID: scope.RegionID,
		},
		Actor:      actor,
		Action:     action,
		Resource:   resource,
		Before:     beforeRaw,
		After:      afterRaw,
		Result:     result,
		OccurredAt: occurredAt.UTC(),
	})
}
