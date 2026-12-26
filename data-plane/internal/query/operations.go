package query

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"net/http"
	"strconv"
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
	ID           string          `json:"id"`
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

// AuditFilter 是区域审计查询条件；命令以 resource 精确匹配，设备通过关联处置指令过滤。
type AuditFilter struct {
	Actor        string
	Action       string
	Resource     string
	Decision     string
	Keyword      string
	TraceID      string
	DeviceIDHash string
	From         *time.Time
	To           *time.Time
}

// AuditChainVerification 是区域审计哈希链校验结果。
type AuditChainVerification struct {
	Valid      bool     `json:"valid"`
	ChainScope string   `json:"chainScope"`
	Length     int64    `json:"length"`
	RootHash   string   `json:"rootHash"`
	Problems   []string `json:"problems"`
}

// OperationalLister 提供真实主链 E2E 与 BFF 所需的事件、审计只读查询。
type OperationalLister interface {
	ListEvents(context.Context, Scope, Paging, string) (Page[EventRecord], error)
	ListAuditRecords(context.Context, Scope, Paging, AuditFilter) (Page[AuditRecord], error)
	VerifyAuditChain(context.Context, Scope) (AuditChainVerification, error)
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

func (s *PostgresStore) ListAuditRecords(ctx context.Context, scope Scope, paging Paging, filter AuditFilter) (Page[AuditRecord], error) {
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
	appendEqual := func(column, value string) {
		if value == "" {
			return
		}
		args = append(args, value)
		where += fmt.Sprintf(" AND %s = $%d", column, len(args))
	}
	appendEqual("actor", filter.Actor)
	appendEqual("action", filter.Action)
	appendEqual("resource", filter.Resource)
	appendEqual("COALESCE(trace_id, '')", filter.TraceID)
	if decision := normalizeAuditDecision(filter.Decision); decision != "" {
		args = append(args, decision)
		where += fmt.Sprintf(" AND UPPER(COALESCE(result, '')) = $%d", len(args))
	}
	if keyword := strings.ToLower(strings.TrimSpace(filter.Keyword)); keyword != "" {
		pattern := "%" + escapeAuditLike(keyword) + "%"
		args = append(args, pattern)
		index := len(args)
		where += fmt.Sprintf(` AND (LOWER(COALESCE(actor, '')) LIKE $%[1]d ESCAPE '\'
			OR LOWER(COALESCE(action, '')) LIKE $%[1]d ESCAPE '\'
			OR LOWER(COALESCE(resource, '')) LIKE $%[1]d ESCAPE '\'
			OR LOWER(COALESCE(result, '')) LIKE $%[1]d ESCAPE '\'
			OR LOWER(COALESCE(trace_id, '')) LIKE $%[1]d ESCAPE '\'
			OR LOWER(COALESCE(convert_from(before_state, 'UTF8'), '')) LIKE $%[1]d ESCAPE '\'
			OR LOWER(COALESCE(convert_from(after_state, 'UTF8'), '')) LIKE $%[1]d ESCAPE '\')`, index)
	}
	if hash := strings.ToLower(strings.TrimSpace(filter.DeviceIDHash)); hash != "" {
		args = append(args, hash)
		where += fmt.Sprintf(` AND EXISTS (SELECT 1 FROM action a
			WHERE a.tenant_id = audit_record.tenant_id AND a.region_id = audit_record.region_id
			  AND a.command_id = audit_record.resource
			  AND (encode(a.device_id_hash, 'hex') = $%[1]d
			       OR encode(a.device_id_hash_previous, 'hex') = $%[1]d))`, len(args))
	}
	if filter.From != nil {
		args = append(args, *filter.From)
		where += fmt.Sprintf(" AND occurred_at >= $%d", len(args))
	}
	if filter.To != nil {
		args = append(args, *filter.To)
		where += fmt.Sprintf(" AND occurred_at <= $%d", len(args))
	}
	var total int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM audit_record WHERE "+where, args...).Scan(&total); err != nil {
		return Page[AuditRecord]{}, fmt.Errorf("query: count audit records: %w", err)
	}
	queryArgs := append(append([]any{}, args...), paging.PageSize, (paging.Page-1)*paging.PageSize)
	rows, err := tx.Query(ctx, `SELECT id::text, tenant_id::text, region_id::text, chain_scope, seq_no,
		actor, action, resource, before_state, after_state, result, COALESCE(trace_id, ''),
		prev_hash, hash, occurred_at FROM audit_record WHERE `+where+`
		ORDER BY occurred_at DESC, seq_no DESC
		LIMIT $`+fmt.Sprint(len(args)+1)+` OFFSET $`+fmt.Sprint(len(args)+2), queryArgs...)
	if err != nil {
		return Page[AuditRecord]{}, fmt.Errorf("query: list audit records: %w", err)
	}
	defer rows.Close()
	items := []AuditRecord{}
	for rows.Next() {
		var item AuditRecord
		var previousHash, hash []byte
		if err := rows.Scan(&item.ID, &item.TenantID, &item.RegionID, &item.ChainScope, &item.Sequence,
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

func normalizeAuditDecision(decision string) string {
	switch strings.ToUpper(strings.TrimSpace(decision)) {
	case "":
		return ""
	case "ALLOW", "SUCCESS":
		return "SUCCESS"
	case "DENY", "DENIED":
		return "DENIED"
	case "FAIL", "FAILURE":
		return "FAILURE"
	default:
		return strings.ToUpper(strings.TrimSpace(decision))
	}
}

func escapeAuditLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

type auditChainRecord struct {
	TenantID     string
	RegionID     string
	ChainScope   string
	Sequence     int64
	Actor        string
	Action       string
	Resource     string
	BeforeState  []byte
	AfterState   []byte
	Result       string
	TraceID      string
	PreviousHash []byte
	Hash         []byte
	OccurredAt   time.Time
}

// VerifyAuditChain 按区域链域重算哈希并校验序号与前序哈希连续性。
func (s *PostgresStore) VerifyAuditChain(ctx context.Context, scope Scope) (AuditChainVerification, error) {
	tx, err := s.begin(ctx, scope)
	if err != nil {
		return AuditChainVerification{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT tenant_id::text, region_id::text, chain_scope, seq_no,
		actor, action, resource, before_state, after_state, result, COALESCE(trace_id, ''),
		prev_hash, hash, occurred_at FROM audit_record
		WHERE tenant_id = $1 AND region_id = $2 ORDER BY seq_no`, scope.TenantID, scope.RegionID)
	if err != nil {
		return AuditChainVerification{}, fmt.Errorf("query: verify audit chain: %w", err)
	}
	defer rows.Close()
	records := []auditChainRecord{}
	for rows.Next() {
		var record auditChainRecord
		if err := rows.Scan(&record.TenantID, &record.RegionID, &record.ChainScope, &record.Sequence,
			&record.Actor, &record.Action, &record.Resource, &record.BeforeState, &record.AfterState,
			&record.Result, &record.TraceID, &record.PreviousHash, &record.Hash, &record.OccurredAt); err != nil {
			return AuditChainVerification{}, fmt.Errorf("query: scan audit chain: %w", err)
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return AuditChainVerification{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AuditChainVerification{}, err
	}
	verification := verifyAuditRecords(strings.TrimSpace(scope.RegionID), records)
	return verification, nil
}

func verifyAuditRecords(regionID string, records []auditChainRecord) AuditChainVerification {
	chainScope := "region:" + regionID
	rootHash := strings.Repeat("0", sha256.Size*2)
	problems := []string{}
	previousHash := make([]byte, sha256.Size)
	expectedSequence := int64(1)
	for index, record := range records {
		if index == 0 && record.ChainScope != "" {
			chainScope = record.ChainScope
		}
		if record.ChainScope != chainScope {
			problems = append(problems, fmt.Sprintf("chain_scope 不一致: seq=%d scope=%s", record.Sequence, record.ChainScope))
		}
		if record.Sequence != expectedSequence {
			problems = append(problems, fmt.Sprintf("seq_no 不连续: 期望 %d, 实际 %d", expectedSequence, record.Sequence))
		}
		if !bytes.Equal(record.PreviousHash, previousHash) {
			problems = append(problems, fmt.Sprintf("prev_hash 断裂: seq=%d", record.Sequence))
		}
		computed, err := auditRecordHash(record)
		if err != nil {
			problems = append(problems, fmt.Sprintf("状态 JSON 非法: seq=%d %v", record.Sequence, err))
		} else if !bytes.Equal(computed, record.Hash) {
			problems = append(problems, fmt.Sprintf("hash 不匹配: seq=%d", record.Sequence))
		}
		previousHash = record.Hash
		rootHash = hex.EncodeToString(record.Hash)
		expectedSequence = record.Sequence + 1
	}
	return AuditChainVerification{
		Valid:      len(problems) == 0,
		ChainScope: chainScope,
		Length:     int64(len(records)),
		RootHash:   rootHash,
		Problems:   problems,
	}
}

func auditRecordHash(record auditChainRecord) ([]byte, error) {
	before, err := canonicalAuditJSON(record.BeforeState)
	if err != nil {
		return nil, err
	}
	after, err := canonicalAuditJSON(record.AfterState)
	if err != nil {
		return nil, err
	}
	digest := sha256.New()
	_, _ = digest.Write(record.PreviousHash)
	for _, part := range [][]byte{
		[]byte(record.TenantID), []byte(record.RegionID), []byte(record.ChainScope),
		[]byte(strconv.FormatInt(record.Sequence, 10)), []byte(record.Actor), []byte(record.Action),
		[]byte(record.Resource), before, after, []byte(record.Result), []byte(record.TraceID),
		[]byte(record.OccurredAt.UTC().Format(time.RFC3339Nano)),
	} {
		writeAuditPart(digest, part)
	}
	return digest.Sum(nil), nil
}

func canonicalAuditJSON(raw []byte) ([]byte, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, err
	}
	return json.Marshal(decoded)
}

func writeAuditPart(digest hash.Hash, value []byte) {
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(value)))
	_, _ = digest.Write(size[:])
	_, _ = digest.Write(value)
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
		from, err := timeParam(r, "from")
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "from 必须为 RFC3339 时间")
			return
		}
		to, err := timeParam(r, "to")
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "to 必须为 RFC3339 时间")
			return
		}
		if from != nil && to != nil && from.After(*to) {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "from 必须早于或等于 to")
			return
		}
		deviceIDHash := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("deviceIdHash")))
		if deviceIDHash != "" && !isHex64(deviceIDHash) {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "deviceIdHash 必须为 64 位十六进制")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		page, err := lister.ListAuditRecords(ctx, scope, paging, AuditFilter{
			Actor:        strings.TrimSpace(r.URL.Query().Get("actor")),
			Action:       strings.TrimSpace(r.URL.Query().Get("action")),
			Resource:     strings.TrimSpace(r.URL.Query().Get("resource")),
			Decision:     strings.TrimSpace(r.URL.Query().Get("decision")),
			Keyword:      strings.TrimSpace(r.URL.Query().Get("keyword")),
			TraceID:      strings.TrimSpace(r.URL.Query().Get("traceId")),
			DeviceIDHash: deviceIDHash,
			From:         from,
			To:           to,
		})
		writePage(w, page, err)
	})
}

func NewAuditVerifyHandler(lister OperationalLister) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, err := scopeFromRequest(r)
		if err != nil {
			code := codeContextRequired
			if errors.Is(err, errContextInvalid) {
				code = codeContextInvalid
			}
			writeError(w, http.StatusUnprocessableEntity, code, err.Error())
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		verification, err := lister.VerifyAuditChain(ctx, scope)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				writeError(w, http.StatusGatewayTimeout, codeTimeout, "区域查询超时")
				return
			}
			writeError(w, http.StatusServiceUnavailable, codeInternal, "区域审计链校验失败")
			return
		}
		writeJSON(w, http.StatusOK, verification)
	})
}
