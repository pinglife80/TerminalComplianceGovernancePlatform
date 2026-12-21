package query

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// EventRecord 是真实采集入口的脱敏事件元数据。
type EventRecord struct {
	EventID      string    `json:"eventId"`
	TenantID     string    `json:"tenantId"`
	RegionID     string    `json:"regionId"`
	EventType    string    `json:"eventType"`
	SourceID     string    `json:"sourceId"`
	DeviceIDHash string    `json:"deviceIdHash"`
	EventTime    time.Time `json:"eventTime"`
	IngestTime   time.Time `json:"ingestTime"`
	TraceID      string    `json:"traceId,omitempty"`
	PayloadHash  string    `json:"payloadHash"`
}

// AuditRecord 是区域处置审计的只读视图。
type AuditRecord struct {
	TenantID     string          `json:"tenantId"`
	RegionID     string          `json:"regionId"`
	ChainScope   string          `json:"chainScope"`
	Sequence     int64           `json:"sequence"`
	Actor        string          `json:"actor"`
	Action       string          `json:"action"`
	Resource     string          `json:"resource"`
	BeforeState  json.RawMessage `json:"beforeState,omitempty"`
	AfterState   json.RawMessage `json:"afterState,omitempty"`
	Result       string          `json:"result"`
	TraceID      string          `json:"traceId,omitempty"`
	PreviousHash string          `json:"previousHash"`
	Hash         string          `json:"hash"`
	OccurredAt   time.Time       `json:"occurredAt"`
}

// OperationalLister 提供真实主链 E2E 与 BFF 所需的事件、审计只读查询。
type OperationalLister interface {
	ListEvents(context.Context, Scope, Paging, string) (Page[EventRecord], error)
	ListAuditRecords(context.Context, Scope, Paging, string) (Page[AuditRecord], error)
}

func (s *PostgresStore) ListEvents(ctx context.Context, scope Scope, paging Paging, eventID string) (Page[EventRecord], error) {
	if err := validatePaging(paging); err != nil {
		return Page[EventRecord]{}, err
	}
	tx, err := s.begin(ctx, scope)
	if err != nil {
		return Page[EventRecord]{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	where := "tenant_id = $1 AND region_id = $2"
	args := []any{scope.TenantID, scope.RegionID}
	if eventID != "" {
		args = append(args, eventID)
		where += fmt.Sprintf(" AND event_id = $%d", len(args))
	}
	var total int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM event_record WHERE "+where, args...).Scan(&total); err != nil {
		return Page[EventRecord]{}, fmt.Errorf("query: count events: %w", err)
	}
	queryArgs := append(append([]any{}, args...), paging.PageSize, (paging.Page-1)*paging.PageSize)
	rows, err := tx.Query(ctx, `SELECT event_id, tenant_id::text, region_id::text, event_type,
		source_id, encode(device_id_hash, 'hex'), event_time, ingest_time,
		COALESCE(trace_id, ''), encode(payload_hash, 'hex') FROM event_record WHERE `+where+`
		ORDER BY ingest_time DESC, event_id LIMIT $`+fmt.Sprint(len(args)+1)+
		` OFFSET $`+fmt.Sprint(len(args)+2), queryArgs...)
	if err != nil {
		return Page[EventRecord]{}, fmt.Errorf("query: list events: %w", err)
	}
	defer rows.Close()
	items := []EventRecord{}
	for rows.Next() {
		var item EventRecord
		var deviceHash, payloadHash *string
		if err := rows.Scan(&item.EventID, &item.TenantID, &item.RegionID, &item.EventType,
			&item.SourceID, &deviceHash, &item.EventTime, &item.IngestTime, &item.TraceID, &payloadHash); err != nil {
			return Page[EventRecord]{}, fmt.Errorf("query: scan event: %w", err)
		}
		if deviceHash != nil {
			item.DeviceIDHash = *deviceHash
		}
		if payloadHash != nil {
			item.PayloadHash = *payloadHash
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page[EventRecord]{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Page[EventRecord]{}, err
	}
	return Page[EventRecord]{Items: items, Page: paging.Page, PageSize: paging.PageSize, Total: total}, nil
}

func (s *PostgresStore) ListAuditRecords(ctx context.Context, scope Scope, paging Paging, resource string) (Page[AuditRecord], error) {
	if err := validatePaging(paging); err != nil {
		return Page[AuditRecord]{}, err
	}
	tx, err := s.begin(ctx, scope)
	if err != nil {
		return Page[AuditRecord]{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	where := "tenant_id = $1 AND region_id = $2"
	args := []any{scope.TenantID, scope.RegionID}
	if resource != "" {
		args = append(args, resource)
		where += fmt.Sprintf(" AND resource = $%d", len(args))
	}
	var total int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM audit_record WHERE "+where, args...).Scan(&total); err != nil {
		return Page[AuditRecord]{}, fmt.Errorf("query: count audit records: %w", err)
	}
	queryArgs := append(append([]any{}, args...), paging.PageSize, (paging.Page-1)*paging.PageSize)
	rows, err := tx.Query(ctx, `SELECT tenant_id::text, region_id::text, chain_scope, seq_no,
		actor, action, resource, before_state, after_state, result, COALESCE(trace_id, ''),
		prev_hash, hash, occurred_at FROM audit_record WHERE `+where+`
		ORDER BY seq_no DESC LIMIT $`+fmt.Sprint(len(args)+1)+` OFFSET $`+fmt.Sprint(len(args)+2), queryArgs...)
	if err != nil {
		return Page[AuditRecord]{}, fmt.Errorf("query: list audit records: %w", err)
	}
	defer rows.Close()
	items := []AuditRecord{}
	for rows.Next() {
		var item AuditRecord
		var previousHash, hash []byte
		if err := rows.Scan(&item.TenantID, &item.RegionID, &item.ChainScope, &item.Sequence,
			&item.Actor, &item.Action, &item.Resource, &item.BeforeState, &item.AfterState,
			&item.Result, &item.TraceID, &previousHash, &hash, &item.OccurredAt); err != nil {
			return Page[AuditRecord]{}, fmt.Errorf("query: scan audit record: %w", err)
		}
		item.PreviousHash = hex.EncodeToString(previousHash)
		item.Hash = hex.EncodeToString(hash)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page[AuditRecord]{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Page[AuditRecord]{}, err
	}
	return Page[AuditRecord]{Items: items, Page: paging.Page, PageSize: paging.PageSize, Total: total}, nil
}

func NewEventsHandler(lister OperationalLister) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, paging, ok := prepare(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		page, err := lister.ListEvents(ctx, scope, paging, strings.TrimSpace(r.URL.Query().Get("eventId")))
		writePage(w, page, err)
	})
}

func NewAuditRecordsHandler(lister OperationalLister) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, paging, ok := prepare(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		page, err := lister.ListAuditRecords(ctx, scope, paging, strings.TrimSpace(r.URL.Query().Get("resource")))
		writePage(w, page, err)
	})
}
