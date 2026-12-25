// Package datasource 实现数据源与采集任务管理（FR-ING-04/06/07、系统设计 §5.1/§6.2）：
// 数据源协议/模式/限流配置、连通性测试、采集任务 Cron 与批量参数、立即执行、执行记录与失败重试。
package datasource

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// 领域错误（handler 映射为统一 HTTP 错误码）。
var (
	ErrValidation = errors.New("datasource: invalid input")
	ErrNotFound   = errors.New("datasource: not found")
	ErrConflict   = errors.New("datasource: conflict")
	ErrForbidden  = errors.New("datasource: forbidden")
)

const (
	ModePull   = "PULL"
	ModePush   = "PUSH"
	ModeHybrid = "HYBRID"

	ProtocolSyslog     = "SYSLOG"
	ProtocolSNMP       = "SNMP"
	ProtocolDHCP       = "DHCP"
	ProtocolDNS        = "DNS"
	ProtocolRADIUS     = "RADIUS"
	ProtocolTACACS     = "TACACS"
	ProtocolNetflow    = "NETFLOW"
	ProtocolLDAP       = "LDAP"
	ProtocolHTTPPull   = "HTTP_PULL"
	ProtocolWebhook    = "WEBHOOK"
	ProtocolPrometheus = "PROMETHEUS"
	ProtocolOTEL       = "OTEL"
	ProtocolFilebeat   = "FILEBEAT"
	ProtocolZeek       = "ZEEK"
	ProtocolSuricata   = "SURICATA"
	ProtocolCustom     = "CUSTOM"

	TriggerManual    = "MANUAL"
	TriggerScheduled = "SCHEDULED"
	TriggerRetry     = "RETRY"

	StatusSucceeded = "SUCCEEDED"
	StatusFailed    = "FAILED"

	MaxRunAttempts = 3

	defaultRatePerSecond = 1000
	defaultBurst         = 1000
	defaultMaxInFlight   = 256
	maxPageSize          = 200
	defaultPageSize      = 20
	maxNameLength        = 128
	maxDescriptionLength = 512
	maxEndpointLength    = 512
	maxConfigBytes       = 8192
	maxBatchParams       = 32
)

var (
	idPattern     = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	sourcePattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)
	paramPattern  = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	uuidPattern   = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

var validProtocols = map[string]bool{
	ProtocolSyslog: true, ProtocolSNMP: true, ProtocolDHCP: true, ProtocolDNS: true,
	ProtocolRADIUS: true, ProtocolTACACS: true, ProtocolNetflow: true, ProtocolLDAP: true,
	ProtocolHTTPPull: true, ProtocolWebhook: true, ProtocolPrometheus: true, ProtocolOTEL: true,
	ProtocolFilebeat: true, ProtocolZeek: true, ProtocolSuricata: true, ProtocolCustom: true,
}

var validModes = map[string]bool{ModePull: true, ModePush: true, ModeHybrid: true}

// Scope 是区域数据面的租户/区域上下文。
type Scope struct {
	TenantID string `json:"tenantId"`
	RegionID string `json:"regionId"`
}

// Valid 校验租户与区域均为 UUID。
func (s Scope) Valid() bool {
	return uuidPattern.MatchString(s.TenantID) && uuidPattern.MatchString(s.RegionID)
}

// Datasource 是采集数据源配置；不得保存口令、密钥或令牌（凭据由 Secret/环境变量注入）。
type Datasource struct {
	DatasourceID  string         `json:"datasourceId"`
	TenantID      string         `json:"tenantId"`
	RegionID      string         `json:"regionId"`
	Name          string         `json:"name"`
	Protocol      string         `json:"protocol"`
	Mode          string         `json:"mode"`
	Endpoint      string         `json:"endpoint,omitempty"`
	SourceID      string         `json:"sourceId"`
	Description   string         `json:"description,omitempty"`
	RatePerSecond float64        `json:"ratePerSecond"`
	Burst         int            `json:"burst"`
	MaxInFlight   int            `json:"maxInFlight"`
	Config        map[string]any `json:"config"`
	Enabled       bool           `json:"enabled"`
	CreatedBy     string         `json:"createdBy"`
	UpdatedBy     string         `json:"updatedBy"`
	CreatedAt     time.Time      `json:"createdAt"`
	UpdatedAt     time.Time      `json:"updatedAt"`
	Version       int            `json:"version"`
}

// DatasourceCreateInput 是创建数据源请求。
type DatasourceCreateInput struct {
	Name          string         `json:"name"`
	Protocol      string         `json:"protocol"`
	Mode          string         `json:"mode"`
	Endpoint      string         `json:"endpoint"`
	SourceID      string         `json:"sourceId"`
	Description   string         `json:"description"`
	RatePerSecond *float64       `json:"ratePerSecond"`
	Burst         *int           `json:"burst"`
	MaxInFlight   *int           `json:"maxInFlight"`
	Config        map[string]any `json:"config"`
	Enabled       *bool          `json:"enabled"`
}

// DatasourceUpdateInput 是数据源部分更新请求；nil 字段保持不变。
type DatasourceUpdateInput struct {
	Name          *string        `json:"name"`
	Protocol      *string        `json:"protocol"`
	Mode          *string        `json:"mode"`
	Endpoint      *string        `json:"endpoint"`
	SourceID      *string        `json:"sourceId"`
	Description   *string        `json:"description"`
	RatePerSecond *float64       `json:"ratePerSecond"`
	Burst         *int           `json:"burst"`
	MaxInFlight   *int           `json:"maxInFlight"`
	Config        map[string]any `json:"config"`
	Enabled       *bool          `json:"enabled"`
}

// DatasourceFilter 是数据源列表过滤条件。
type DatasourceFilter struct {
	Protocol string
	Mode     string
	Enabled  *bool
	Name     string
	Page     int
	PageSize int
}

// DatasourcePage 是数据源分页响应。
type DatasourcePage struct {
	Items    []Datasource `json:"items"`
	Page     int          `json:"page"`
	PageSize int          `json:"pageSize"`
	Total    int          `json:"total"`
}

// CollectionTask 是采集任务定义（Cron 调度与批量参数）。
type CollectionTask struct {
	TaskID       string            `json:"taskId"`
	DatasourceID string            `json:"datasourceId"`
	TenantID     string            `json:"tenantId"`
	RegionID     string            `json:"regionId"`
	Name         string            `json:"name"`
	Enabled      bool              `json:"enabled"`
	Cron         string            `json:"cron"`
	Timezone     string            `json:"timezone"`
	BatchParams  map[string]string `json:"batchParams"`
	NextRunAt    *time.Time        `json:"nextRunAt"`
	LastRunAt    *time.Time        `json:"lastRunAt"`
	LastStatus   string            `json:"lastStatus"`
	CreatedBy    string            `json:"createdBy"`
	UpdatedBy    string            `json:"updatedBy"`
	CreatedAt    time.Time         `json:"createdAt"`
	UpdatedAt    time.Time         `json:"updatedAt"`
	Version      int               `json:"version"`
}

// TaskCreateInput 是创建采集任务请求。
type TaskCreateInput struct {
	Name        string            `json:"name"`
	Enabled     *bool             `json:"enabled"`
	Cron        string            `json:"cron"`
	Timezone    string            `json:"timezone"`
	BatchParams map[string]string `json:"batchParams"`
}

// TaskUpdateInput 是采集任务部分更新请求；nil 字段保持不变。
type TaskUpdateInput struct {
	Name        *string           `json:"name"`
	Enabled     *bool             `json:"enabled"`
	Cron        *string           `json:"cron"`
	Timezone    *string           `json:"timezone"`
	BatchParams map[string]string `json:"batchParams"`
}

// TaskPage 是采集任务分页响应。
type TaskPage struct {
	Items    []CollectionTask `json:"items"`
	Page     int              `json:"page"`
	PageSize int              `json:"pageSize"`
	Total    int              `json:"total"`
}

// TaskRun 是一次采集任务执行记录；ErrorCode/ErrorMessage 不包含凭据或原始报文。
type TaskRun struct {
	RunID          string    `json:"runId"`
	TaskID         string    `json:"taskId"`
	DatasourceID   string    `json:"datasourceId"`
	TenantID       string    `json:"tenantId"`
	RegionID       string    `json:"regionId"`
	Trigger        string    `json:"trigger"`
	Status         string    `json:"status"`
	Attempt        int       `json:"attempt"`
	RetryOf        string    `json:"retryOf,omitempty"`
	StartedAt      time.Time `json:"startedAt"`
	FinishedAt     time.Time `json:"finishedAt"`
	DurationMs     int64     `json:"durationMs"`
	EventsIngested int       `json:"eventsIngested"`
	Summary        string    `json:"summary"`
	ErrorCode      string    `json:"errorCode,omitempty"`
	ErrorMessage   string    `json:"errorMessage,omitempty"`
	Actor          string    `json:"actor"`
}

// TaskRunPage 是任务执行记录分页响应。
type TaskRunPage struct {
	Items    []TaskRun `json:"items"`
	Page     int       `json:"page"`
	PageSize int       `json:"pageSize"`
	Total    int       `json:"total"`
}

// TestResult 是数据源连通性测试结果。
type TestResult struct {
	DatasourceID string    `json:"datasourceId"`
	Protocol     string    `json:"protocol"`
	Mode         string    `json:"mode"`
	Reachable    bool      `json:"reachable"`
	StatusCode   int       `json:"statusCode"`
	LatencyMs    int64     `json:"latencyMs"`
	Message      string    `json:"message"`
	TestedAt     time.Time `json:"testedAt"`
}

// ExecutionResult 是任务执行结果（由 Runner 返回）。
type ExecutionResult struct {
	EventsIngested int
	Summary        string
	ErrorCode      string
	ErrorMessage   string
}

func normalizeName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || len(name) > maxNameLength {
		return "", fmt.Errorf("%w: name 长度必须在 1 到 %d 之间", ErrValidation, maxNameLength)
	}
	return name, nil
}

func normalizeDescription(raw string) (string, error) {
	description := strings.TrimSpace(raw)
	if len(description) > maxDescriptionLength {
		return "", fmt.Errorf("%w: description 不能超过 %d 字符", ErrValidation, maxDescriptionLength)
	}
	return description, nil
}

func normalizeProtocol(raw string) (string, error) {
	protocol := strings.ToUpper(strings.TrimSpace(raw))
	if !validProtocols[protocol] {
		return "", fmt.Errorf("%w: protocol 取值非法", ErrValidation)
	}
	return protocol, nil
}

func normalizeMode(raw string) (string, error) {
	mode := strings.ToUpper(strings.TrimSpace(raw))
	if !validModes[mode] {
		return "", fmt.Errorf("%w: mode 仅支持 PULL/PUSH/HYBRID", ErrValidation)
	}
	return mode, nil
}

func normalizeEndpoint(raw string) (string, error) {
	endpoint := strings.TrimSpace(raw)
	if len(endpoint) > maxEndpointLength {
		return "", fmt.Errorf("%w: endpoint 不能超过 %d 字符", ErrValidation, maxEndpointLength)
	}
	if strings.ContainsAny(endpoint, " \t\r\n") {
		return "", fmt.Errorf("%w: endpoint 不能包含空白字符", ErrValidation)
	}
	if strings.Contains(endpoint, "@") {
		return "", fmt.Errorf("%w: endpoint 不允许内嵌账号或凭据，请通过 Secret 注入", ErrValidation)
	}
	return endpoint, nil
}

func normalizeSourceID(raw, datasourceID string) (string, error) {
	sourceID := strings.TrimSpace(raw)
	if sourceID == "" {
		sourceID = datasourceID
	}
	if !sourcePattern.MatchString(sourceID) {
		return "", fmt.Errorf("%w: sourceId 仅允许字母、数字、_ . : -（1-128 字符）", ErrValidation)
	}
	return sourceID, nil
}

func normalizeRate(value *float64, fallback float64) (float64, error) {
	if value == nil {
		return fallback, nil
	}
	if *value <= 0 || *value > 100000 {
		return 0, fmt.Errorf("%w: ratePerSecond 必须大于 0 且不超过 100000", ErrValidation)
	}
	return *value, nil
}

func normalizeBurst(value *int, fallback int) (int, error) {
	if value == nil {
		return fallback, nil
	}
	if *value < 1 || *value > 100000 {
		return 0, fmt.Errorf("%w: burst 必须在 1 到 100000 之间", ErrValidation)
	}
	return *value, nil
}

func normalizeMaxInFlight(value *int, fallback int) (int, error) {
	if value == nil {
		return fallback, nil
	}
	if *value < 1 || *value > 4096 {
		return 0, fmt.Errorf("%w: maxInFlight 必须在 1 到 4096 之间", ErrValidation)
	}
	return *value, nil
}

var forbiddenConfigParts = []string{
	"password", "passwd", "secret", "token", "credential", "api_key", "apikey", "private_key",
}

func validateConfig(config map[string]any) error {
	if config == nil {
		config = map[string]any{}
	}
	if err := validateConfigValue(config, 0); err != nil {
		return err
	}
	if _, err := ParseErrorPolicy(config); err != nil {
		return err
	}
	encoded, err := jsonMarshal(config)
	if err != nil {
		return fmt.Errorf("%w: config 无法序列化", ErrValidation)
	}
	if len(encoded) > maxConfigBytes {
		return fmt.Errorf("%w: config 不能超过 %d 字节", ErrValidation, maxConfigBytes)
	}
	return nil
}

func validateConfigValue(value any, depth int) error {
	if depth > 8 {
		return fmt.Errorf("%w: config 嵌套层级过深", ErrValidation)
	}
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			lower := strings.ToLower(strings.TrimSpace(key))
			for _, part := range forbiddenConfigParts {
				if strings.Contains(lower, part) {
					return fmt.Errorf("%w: config 禁止包含凭据/密钥字段 %q；请使用 Secret 或环境变量注入",
						ErrValidation, key)
				}
			}
			if err := validateConfigValue(item, depth+1); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range typed {
			if err := validateConfigValue(item, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func normalizeBatchParams(params map[string]string) (map[string]string, error) {
	if len(params) > maxBatchParams {
		return nil, fmt.Errorf("%w: batchParams 不能超过 %d 项", ErrValidation, maxBatchParams)
	}
	normalized := make(map[string]string, len(params))
	for key, value := range params {
		trimmedKey := strings.TrimSpace(key)
		if !paramPattern.MatchString(trimmedKey) {
			return nil, fmt.Errorf("%w: batchParams 键仅允许字母、数字、_ . -（1-64 字符）", ErrValidation)
		}
		trimmedValue := strings.TrimSpace(value)
		if len(trimmedValue) > 256 || strings.ContainsAny(trimmedValue, "\r\n") {
			return nil, fmt.Errorf("%w: batchParams[%s] 非法或超过 256 字符", ErrValidation, trimmedKey)
		}
		normalized[trimmedKey] = trimmedValue
	}
	return normalized, nil
}

func copyConfig(config map[string]any) map[string]any {
	if config == nil {
		return map[string]any{}
	}
	encoded, err := jsonMarshal(config)
	if err != nil {
		return map[string]any{}
	}
	var cloned map[string]any
	if err := jsonUnmarshal(encoded, &cloned); err != nil || cloned == nil {
		return map[string]any{}
	}
	return cloned
}

func copyBatchParams(params map[string]string) map[string]string {
	cloned := make(map[string]string, len(params))
	for key, value := range params {
		cloned[key] = value
	}
	return cloned
}

func configKeys(config map[string]any) []string {
	keys := make([]string, 0, len(config))
	for key := range config {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func paramKeys(params map[string]string) []string {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func validID(id string) bool {
	return idPattern.MatchString(id)
}

func jsonMarshal(value any) ([]byte, error) {
	return json.Marshal(value)
}

func jsonUnmarshal(data []byte, target any) error {
	return json.Unmarshal(data, target)
}
