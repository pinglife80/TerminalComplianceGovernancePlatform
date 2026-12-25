package lists

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	// maxExportRows 限制单次导出条目数，避免大名单导出拖垮请求与内存。
	maxExportRows  = 10000
	exportPageSize = 500
)

// ExportResult 是名单条目导出结果（仅脱敏占位与 HMAC 索引，不含 L3 明文）。
type ExportResult struct {
	ListID      string
	State       EntryState
	Entries     []Entry
	Total       int
	Truncated   bool
	Limit       int
	GeneratedAt time.Time
}

// ExportEntries 按当前区域范围导出名单条目（脱敏占位与 HMAC），并写入区域审计链。
func (s *Service) ExportEntries(
	ctx context.Context, scope Scope, actor, listID string, state EntryState,
) (ExportResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !scope.Valid() {
		return ExportResult{}, fmt.Errorf("%w: 租户与区域上下文必填", ErrValidation)
	}
	if state != "" && !state.Valid() {
		return ExportResult{}, fmt.Errorf("%w: state 取值非法", ErrValidation)
	}
	actor = normalizeActor(actor)
	list, err := s.loadListForRead(ctx, scope, listID)
	if err != nil {
		return ExportResult{}, err
	}
	limit := s.maxExportRows
	if limit <= 0 {
		limit = maxExportRows
	}
	entries := make([]Entry, 0, exportPageSize)
	total := 0
	truncated := false
	for pageNo := 1; ; pageNo++ {
		page, err := s.store.ListEntries(ctx, EntryQuery{
			TenantID: scope.TenantID,
			ListID:   list.ID,
			RegionID: scope.RegionID,
			State:    state,
			Page:     pageNo,
			PageSize: exportPageSize,
		})
		if err != nil {
			return ExportResult{}, err
		}
		total = page.Total
		entries = append(entries, page.Items...)
		if len(entries) >= limit {
			if len(entries) > limit {
				entries = entries[:limit]
			}
			truncated = total > len(entries)
			break
		}
		if len(page.Items) < exportPageSize || len(entries) >= total {
			break
		}
	}
	now := s.now().UTC()
	result := ExportResult{
		ListID: list.ID, State: state, Entries: entries, Total: total,
		Truncated: truncated, Limit: limit, GeneratedAt: now,
	}
	if err := s.appendAudit(ctx, auditParams{
		TenantID: list.TenantID, RegionID: list.RegionID, Actor: actor,
		Action: AuditEntriesExported, Resource: list.ID,
		Detail: map[string]any{
			"state": string(state), "exported": len(entries), "total": total,
			"truncated": truncated,
		},
	}); err != nil {
		return ExportResult{}, err
	}
	return result, nil
}

// NewExportEntriesHandler 返回名单导出处理器 GET /api/v1/lists/{listId}/export。
// 导出内容仅包含脱敏占位（***）与 HMAC 索引，不返回任何 L3 明文。
func NewExportEntriesHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeListError(w, http.StatusMethodNotAllowed, codeMethod, "仅支持 GET")
			return
		}
		scope, ok := listScope(w, r)
		if !ok {
			return
		}
		listID, ok := listIDFromPath(w, r)
		if !ok {
			return
		}
		state := EntryState(strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("state"))))
		if state != "" && !state.Valid() {
			writeListError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "state 取值非法")
			return
		}
		actor := strings.TrimSpace(r.Header.Get(headerUserID))
		if actor == "" || len(actor) > 128 {
			actor = defaultActor
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		result, err := service.ExportEntries(ctx, scope, actor, listID, state)
		if err != nil {
			writeServiceError(w, err, "名单不存在")
			return
		}
		body, err := encodeExportCSV(result)
		if err != nil {
			writeListError(w, http.StatusInternalServerError, codeInternal, "名单导出编码失败")
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=\"list-export.csv\"")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-TCGP-Export-Rows", strconv.Itoa(len(result.Entries)))
		w.Header().Set("X-TCGP-Export-Total", strconv.Itoa(result.Total))
		w.Header().Set("X-TCGP-Export-Truncated", strconv.FormatBool(result.Truncated))
		w.Header().Set("X-TCGP-Export-Limit", strconv.Itoa(result.Limit))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	})
}

func encodeExportCSV(result ExportResult) ([]byte, error) {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	header := []string{
		"entryId", "listId", "tenantId", "regionId", "matchType", "valueMasked",
		"valueHmac", "source", "state", "reason", "effectiveFrom", "effectiveUntil",
		"expireAt", "listVersion", "dekVersion", "createdAt", "updatedAt", "expiredAt",
	}
	if err := writer.Write(header); err != nil {
		return nil, err
	}
	for _, entry := range result.Entries {
		row := []string{
			entry.ID,
			entry.ListID,
			entry.TenantID,
			entry.RegionID,
			string(entry.MatchType),
			"***",
			hex.EncodeToString(entry.ValueHMAC),
			entry.Source,
			string(entry.State),
			entry.Reason,
			formatExportTime(entry.EffectiveFrom),
			formatExportTime(entry.EffectiveUntil),
			formatExportTime(entry.ExpireAt),
			strconv.FormatInt(entry.ListVersion, 10),
			strconv.Itoa(entry.DEKVersion),
			entry.CreatedAt.UTC().Format(time.RFC3339Nano),
			entry.UpdatedAt.UTC().Format(time.RFC3339Nano),
			formatExportTime(entry.ExpiredAt),
		}
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func formatExportTime(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}
