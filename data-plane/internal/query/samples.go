package query

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// G2-11：规则影子试点全量脱敏样本抽取。
// 仅返回区域 compliance_result 的脱敏证据摘要、结果/规则版本与设备 HMAC，不返回 L3 明文；
// 受租户/区域 RLS、角色（ADMIN/OPERATOR/AUDITOR）、条数上限与区域审计约束。

const (
	maxSampleExtractLimit = 1000
	defaultSampleLimit    = 100
	maxSampleBodyBytes    = 64 << 10
)

var (
	ipv4LikePattern  = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	macLikePattern   = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{2}[:-]){5}[0-9a-f]{2}\b`)
	emailLikePattern = regexp.MustCompile(`(?i)\b[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,}\b`)
)

// RuleSample 是规则影子/误报调优使用的脱敏检测结果样本。
type RuleSample struct {
	ResultID        string    `json:"resultId"`
	EventID         string    `json:"eventId,omitempty"`
	RuleID          string    `json:"ruleId"`
	RuleVersion     string    `json:"ruleVersion"`
	Verdict         string    `json:"verdict"`
	RiskLevel       string    `json:"riskLevel"`
	MatchedEvidence []string  `json:"matchedEvidence"`
	DeviceIDHash    string    `json:"deviceIdHash"`
	EvaluatedAt     time.Time `json:"evaluatedAt"`
}

// SampleExtractor 从区域检测结果抽取脱敏样本。
type SampleExtractor interface {
	ExtractRuleSamples(ctx context.Context, scope Scope, ruleID, verdict string, limit int) ([]RuleSample, error)
}

// SampleAuditor 记录样本抽取审计（动作 rule.sample.extract，不含 L3 明文）。
type SampleAuditor interface {
	RecordSampleExtraction(ctx context.Context, scope Scope, actor, ruleID, verdict string, limit, returned int) error
}

type sampleExtractRequest struct {
	RuleID  string `json:"ruleId"`
	Verdict string `json:"verdict"`
	Limit   int    `json:"limit"`
}

type sampleExtractResponse struct {
	Items    []RuleSample `json:"items"`
	RuleID   string       `json:"ruleId"`
	Verdict  string       `json:"verdict,omitempty"`
	Limit    int          `json:"limit"`
	Returned int          `json:"returned"`
}

// NewRuleSampleExtractHandler 返回 POST /api/v1/rule-samples:extract 处理器（内部区域端点）。
func NewRuleSampleExtractHandler(extractor SampleExtractor, auditor SampleAuditor) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, codeInvalidArgument, "仅支持 POST")
			return
		}
		scope, err := scopeFromRequest(r)
		if err != nil {
			code := codeContextRequired
			if errors.Is(err, errContextInvalid) {
				code = codeContextInvalid
			}
			writeError(w, http.StatusUnprocessableEntity, code, err.Error())
			return
		}
		actor, roles := sampleActor(r)
		if !hasSampleRole(roles) {
			writeError(w, http.StatusForbidden, codeForbidden, "样本抽取需要 ADMIN、OPERATOR 或 AUDITOR 角色")
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxSampleBodyBytes+1))
		if err != nil || len(body) > maxSampleBodyBytes {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "请求正文超限或不可读")
			return
		}
		var request sampleExtractRequest
		if err := json.Unmarshal(body, &request); err != nil {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "请求正文必须为 JSON 对象")
			return
		}
		ruleID := strings.TrimSpace(request.RuleID)
		if ruleID == "" || len(ruleID) > 128 {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "ruleId 必填且不超过 128 字符")
			return
		}
		verdict := strings.ToUpper(strings.TrimSpace(request.Verdict))
		if verdict != "" && !validVerdicts[verdict] {
			writeError(w, http.StatusUnprocessableEntity, codeInvalidArgument, "verdict 取值非法")
			return
		}
		limit := request.Limit
		if limit <= 0 {
			limit = defaultSampleLimit
		}
		if limit > maxSampleExtractLimit {
			limit = maxSampleExtractLimit
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		items, err := extractor.ExtractRuleSamples(ctx, scope, ruleID, verdict, limit)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				writeError(w, http.StatusGatewayTimeout, codeTimeout, "样本抽取超时")
				return
			}
			writeError(w, http.StatusServiceUnavailable, codeInternal, "样本抽取失败")
			return
		}
		if items == nil {
			items = []RuleSample{}
		}
		if auditor != nil {
			if err := auditor.RecordSampleExtraction(ctx, scope, actor, ruleID, verdict, limit, len(items)); err != nil {
				writeError(w, http.StatusServiceUnavailable, codeInternal, "样本抽取审计写入失败")
				return
			}
		}
		writeJSON(w, http.StatusOK, sampleExtractResponse{
			Items: items, RuleID: ruleID, Verdict: verdict, Limit: limit, Returned: len(items),
		})
	})
}

func sampleActor(r *http.Request) (string, []string) {
	actor := strings.TrimSpace(r.Header.Get("X-User-Id"))
	if actor == "" {
		actor = "unknown"
	}
	rawRoles := strings.Split(r.Header.Get("X-Roles"), ",")
	roles := make([]string, 0, len(rawRoles))
	for _, role := range rawRoles {
		if trimmed := strings.ToUpper(strings.TrimSpace(role)); trimmed != "" {
			roles = append(roles, trimmed)
		}
	}
	return actor, roles
}

func hasSampleRole(roles []string) bool {
	for _, role := range roles {
		if role == "ADMIN" || role == "OPERATOR" || role == "AUDITOR" {
			return true
		}
	}
	return false
}

// ExtractRuleSamples 在只读事务与 RLS 数据域内查询指定规则的脱敏结果样本。
func (s *PostgresStore) ExtractRuleSamples(
	ctx context.Context, scope Scope, ruleID, verdict string, limit int) ([]RuleSample, error) {
	if strings.TrimSpace(ruleID) == "" {
		return nil, fmt.Errorf("%w: ruleId required", ErrInvalidFilter)
	}
	if limit <= 0 {
		limit = defaultSampleLimit
	}
	if limit > maxSampleExtractLimit {
		limit = maxSampleExtractLimit
	}
	if verdict != "" && !validVerdicts[verdict] {
		return nil, fmt.Errorf("%w: verdict=%s", ErrInvalidFilter, verdict)
	}
	tx, err := s.begin(ctx, scope)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	args := []any{scope.TenantID, scope.RegionID, ruleID}
	where := "tenant_id = $1 AND region_id = $2 AND rule_id = $3"
	if verdict != "" {
		args = append(args, verdict)
		where += fmt.Sprintf(" AND verdict = $%d", len(args))
	}
	args = append(args, limit)
	limitPlaceholder := len(args)
	rows, err := tx.Query(ctx, `
		SELECT result_id, COALESCE(event_id, ''), rule_id, rule_version, verdict, risk_level,
		       matched_evidence, encode(device_id_hash, 'hex'), evaluated_at
		FROM compliance_result
		WHERE `+where+`
		ORDER BY evaluated_at DESC, result_id
		LIMIT $`+fmt.Sprint(limitPlaceholder), args...)
	if err != nil {
		return nil, fmt.Errorf("query: extract rule samples: %w", err)
	}
	defer rows.Close()
	items := []RuleSample{}
	for rows.Next() {
		var item RuleSample
		var evidenceRaw []byte
		if err := rows.Scan(
			&item.ResultID, &item.EventID, &item.RuleID, &item.RuleVersion, &item.Verdict,
			&item.RiskLevel, &evidenceRaw, &item.DeviceIDHash, &item.EvaluatedAt); err != nil {
			return nil, fmt.Errorf("query: scan rule sample: %w", err)
		}
		evidence := []string{}
		if len(evidenceRaw) > 0 {
			if err := json.Unmarshal(evidenceRaw, &evidence); err != nil {
				evidence = []string{}
			}
		}
		for index, value := range evidence {
			evidence[index] = maskSampleText(value)
		}
		item.MatchedEvidence = evidence
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return items, nil
}

// maskSampleText 对证据文本做兜底脱敏，防止上游误写入 IP/MAC/邮箱明文。
func maskSampleText(value string) string {
	masked := ipv4LikePattern.ReplaceAllString(value, "***")
	masked = macLikePattern.ReplaceAllString(masked, "***")
	return emailLikePattern.ReplaceAllString(masked, "***")
}
