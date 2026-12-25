// Package detection 加载规则 DSL、对标准化事件执行三值评估，并产出
// compliance.result.v1 结果与事件。
//
// 设计依据：系统设计 §5.4、§6.3；算法与模型治理规范 §4、§7。
// 本包只做纯计算与结果落盘，不直接执行处置动作。
package detection

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// DSLVersion 是当前支持的规则 DSL 语法版本。
const DSLVersion = 1

const (
	maxConditionDepth = 5
	maxRegexLength    = 256
	maxTimeWindow     = 24 * time.Hour
	minCooldown       = time.Minute
)

var (
	ruleIDPattern       = regexp.MustCompile(`^R-[A-Z]{2,8}-[0-9]{3}$`)
	scopePattern        = regexp.MustCompile(`^(\*|[A-Za-z0-9_-]+)$`)
	deviceGroupRegexp   = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	durationPattern     = regexp.MustCompile(`^([1-9][0-9]*)([smhd])$`)
	actionTargetPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]+$`)
)

// Verdict 是单条规则的三值评估结果。
type Verdict string

const (
	VerdictPass    Verdict = "PASS"
	VerdictFail    Verdict = "FAIL"
	VerdictUnknown Verdict = "UNKNOWN"
)

// RiskLevel 是规则风险等级。
type RiskLevel string

const (
	RiskLow      RiskLevel = "LOW"
	RiskMedium   RiskLevel = "MEDIUM"
	RiskHigh     RiskLevel = "HIGH"
	RiskCritical RiskLevel = "CRITICAL"
)

// Scope 对应 DSL 的 scope，tenant 与 region 支持通配。
type Scope struct {
	Tenant      string
	Region      string
	DeviceGroup string
}

// Rule 是从磁盘加载并完成语义校验的规则。
type Rule struct {
	ID              string
	Name            string
	Version         int
	Risk            RiskLevel
	Scope           Scope
	ActionType      string
	ActionTarget    string
	RequireApproval bool
	Cooldown        time.Duration
	When            any
	ValidFrom       *time.Time
	ValidUntil      *time.Time
}

// CompiledRule 是可直接执行的规则；predicate 无副作用。
// RolloutMode/CanaryPercent/EffectiveFrom/EffectiveUntil 来自控制面发布记录的下发策略
// （FULL/INCREMENTAL/CANARY/SCHEDULED），静态本地规则默认 FULL 且无发布窗口。
type CompiledRule struct {
	ID              string
	Version         int
	Risk            RiskLevel
	Scope           Scope
	ActionType      string
	ActionTarget    string
	RequireApproval bool
	// Cooldown 是同一设备同一规则冷却窗口（系统设计 §5.5、STD-RULE 4.4/5）；
	// 窗口内规则只产生一次动作，由结果事件携带给处置消费端执行。
	Cooldown       time.Duration
	RolloutMode    string
	CanaryPercent  int
	EffectiveFrom  *time.Time
	EffectiveUntil *time.Time
	// Cost 为编译期估计的条件执行成本（相对单位），Priority 由风险等级派生；
	// 引擎按“成本升序 + 优先级降序”排序评估（FR-DET-05）。
	Cost     int
	Priority int
	from     *time.Time
	to       *time.Time
	when     predicate
}

func riskPriority(risk RiskLevel) int {
	switch risk {
	case RiskCritical:
		return 4
	case RiskHigh:
		return 3
	case RiskMedium:
		return 2
	default:
		return 1
	}
}

// LoadAndCompile 读取规则文件或目录，选中每个规则 ID 的最高版本并编译。
func LoadAndCompile(path string) ([]*CompiledRule, error) {
	rules, err := LoadRules(path)
	if err != nil {
		return nil, err
	}
	return CompileRules(rules)
}

// LoadRules 从单个 JSON 文件或目录加载规则；目录中按文件名排序读取 *.json。
func LoadRules(path string) ([]Rule, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("detection: stat rules path: %w", err)
	}
	if !info.IsDir() {
		rule, err := loadRuleFile(path)
		if err != nil {
			return nil, err
		}
		return []Rule{rule}, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("detection: read rules dir: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	rules := make([]Rule, 0, len(names))
	for _, name := range names {
		rule, err := loadRuleFile(filepath.Join(path, name))
		if err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	if len(rules) == 0 {
		return nil, fmt.Errorf("detection: no rules found in %s", path)
	}
	return rules, nil
}

// CompileRules 校验语义并编译条件树，同一 ID 只保留最高版本。
func CompileRules(rules []Rule) ([]*CompiledRule, error) {
	selected := make(map[string]Rule, len(rules))
	for _, rule := range rules {
		existing, ok := selected[rule.ID]
		if ok {
			if rule.Version == existing.Version {
				return nil, fmt.Errorf("detection: duplicate rule %s version %d", rule.ID, rule.Version)
			}
			if rule.Version < existing.Version {
				continue
			}
		}
		selected[rule.ID] = rule
	}
	ids := make([]string, 0, len(selected))
	for id := range selected {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	compiled := make([]*CompiledRule, 0, len(ids))
	for _, id := range ids {
		rule := selected[id]
		condition, err := compileCondition(rule.When, 1)
		if err != nil {
			return nil, fmt.Errorf("detection: rule %s: %w", rule.ID, err)
		}
		compiled = append(compiled, &CompiledRule{
			ID:              rule.ID,
			Version:         rule.Version,
			Risk:            rule.Risk,
			Scope:           rule.Scope,
			ActionType:      rule.ActionType,
			ActionTarget:    rule.ActionTarget,
			RequireApproval: rule.RequireApproval,
			Cooldown:        rule.Cooldown,
			Cost:            condition.cost(),
			Priority:        riskPriority(rule.Risk),
			from:            rule.ValidFrom,
			to:              rule.ValidUntil,
			when:            condition,
		})
	}
	return compiled, nil
}

type ruleJSON struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Version    int    `json:"version"`
	DSLVersion int    `json:"dslVersion"`
	Scope      struct {
		Tenant      string `json:"tenant"`
		Region      string `json:"region"`
		DeviceGroup string `json:"deviceGroup"`
	} `json:"scope"`
	When   any    `json:"when"`
	Risk   string `json:"risk"`
	Action struct {
		Type            string `json:"type"`
		Target          string `json:"target"`
		RequireApproval *bool  `json:"requireApproval"`
	} `json:"action"`
	Window struct {
		Cooldown  string `json:"cooldown"`
		Effective *struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"effective"`
	} `json:"window"`
}

func loadRuleFile(path string) (Rule, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Rule{}, fmt.Errorf("detection: read rule %s: %w", path, err)
	}
	rule, err := ParseRuleJSON(data)
	if err != nil {
		if strings.Contains(err.Error(), "parse rule") {
			return Rule{}, fmt.Errorf("detection: parse rule %s: %w", path, err)
		}
		return Rule{}, fmt.Errorf("detection: invalid rule %s: %w", path, err)
	}
	return rule, nil
}

// ParseRuleJSON 解析并校验单条规则 DSL，供本地规则加载与控制面下发共用。
func ParseRuleJSON(data []byte) (Rule, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var raw ruleJSON
	if err := decoder.Decode(&raw); err != nil {
		return Rule{}, fmt.Errorf("parse rule: %w", err)
	}
	return convertRule(raw)
}

// CompileRuleJSON 解析并编译单条规则 DSL；返回可热替换到 Engine 的 CompiledRule。
func CompileRuleJSON(data []byte) (*CompiledRule, error) {
	rule, err := ParseRuleJSON(data)
	if err != nil {
		return nil, err
	}
	compiled, err := CompileRules([]Rule{rule})
	if err != nil {
		return nil, err
	}
	if len(compiled) != 1 {
		return nil, fmt.Errorf("detection: compile rule %s: unexpected result count %d", rule.ID, len(compiled))
	}
	return compiled[0], nil
}

func convertRule(raw ruleJSON) (Rule, error) {
	if !ruleIDPattern.MatchString(raw.ID) {
		return Rule{}, fmt.Errorf("id 格式非法: %q", raw.ID)
	}
	if strings.TrimSpace(raw.Name) == "" || utf8.RuneCountInString(raw.Name) > 40 {
		return Rule{}, fmt.Errorf("name 长度必须为 1..40")
	}
	if raw.Version < 1 {
		return Rule{}, fmt.Errorf("version 必须 >= 1")
	}
	if raw.DSLVersion != DSLVersion {
		return Rule{}, fmt.Errorf("dslVersion 必须为 %d", DSLVersion)
	}
	if !scopePattern.MatchString(raw.Scope.Tenant) {
		return Rule{}, fmt.Errorf("scope.tenant 非法: %q", raw.Scope.Tenant)
	}
	if raw.Scope.Region != "" && !scopePattern.MatchString(raw.Scope.Region) {
		return Rule{}, fmt.Errorf("scope.region 非法: %q", raw.Scope.Region)
	}
	if raw.Scope.DeviceGroup != "" && !deviceGroupRegexp.MatchString(raw.Scope.DeviceGroup) {
		return Rule{}, fmt.Errorf("scope.deviceGroup 非法: %q", raw.Scope.DeviceGroup)
	}
	risk := RiskLevel(raw.Risk)
	switch risk {
	case RiskLow, RiskMedium, RiskHigh, RiskCritical:
	default:
		return Rule{}, fmt.Errorf("risk 非法: %q", raw.Risk)
	}
	if !validActionType(raw.Action.Type) {
		return Rule{}, fmt.Errorf("action.type 非法: %q", raw.Action.Type)
	}
	if raw.Action.Target != "" &&
		(len(raw.Action.Target) > 64 || !actionTargetPattern.MatchString(raw.Action.Target)) {
		return Rule{}, fmt.Errorf("action.target 非法: %q", raw.Action.Target)
	}
	cooldown, ok := ParseDuration(raw.Window.Cooldown)
	if !ok {
		return Rule{}, fmt.Errorf("window.cooldown 非法: %q", raw.Window.Cooldown)
	}
	if cooldown < minCooldown {
		return Rule{}, fmt.Errorf("window.cooldown 最小为 1m")
	}
	var from, to *time.Time
	if raw.Window.Effective != nil {
		parsedFrom, err := time.Parse(time.RFC3339, raw.Window.Effective.From)
		if err != nil {
			return Rule{}, fmt.Errorf("window.effective.from 非法: %w", err)
		}
		parsedTo, err := time.Parse(time.RFC3339, raw.Window.Effective.To)
		if err != nil {
			return Rule{}, fmt.Errorf("window.effective.to 非法: %w", err)
		}
		if !parsedFrom.Before(parsedTo) {
			return Rule{}, fmt.Errorf("window.effective.from 必须早于 to")
		}
		from, to = &parsedFrom, &parsedTo
	}
	return Rule{
		ID:              raw.ID,
		Name:            raw.Name,
		Version:         raw.Version,
		Risk:            risk,
		Scope:           Scope{Tenant: raw.Scope.Tenant, Region: raw.Scope.Region, DeviceGroup: raw.Scope.DeviceGroup},
		ActionType:      raw.Action.Type,
		ActionTarget:    raw.Action.Target,
		RequireApproval: requiresApproval(raw.Action.Type, risk, raw.Action.RequireApproval),
		Cooldown:        cooldown,
		When:            raw.When,
		ValidFrom:       from,
		ValidUntil:      to,
	}, nil
}

func validActionType(value string) bool {
	switch value {
	case "BLOCK", "ALLOW", "QUARANTINE", "RATE_LIMIT", "PORT_ISOLATE", "VLAN_MOVE":
		return true
	default:
		return false
	}
}

// rolloutAllows 按发布模式与灰度比例判断设备是否进入本次规则生效范围。
// CANARY/INCREMENTAL 使用稳定哈希分桶（ruleId + deviceIdHash），保证同一设备结果可复现，
// 且灰度期内不同设备集合稳定；FULL/SCHEDULED 表示全量生效（生效时间由 EffectiveFrom/Until 控制）。
func rolloutAllows(mode string, percent int, ruleID, deviceHash string) bool {
	normalized := strings.ToUpper(strings.TrimSpace(mode))
	if normalized != "CANARY" && normalized != "INCREMENTAL" {
		return true
	}
	if percent >= 100 {
		return true
	}
	if percent <= 0 {
		return false
	}
	if deviceHash == "" {
		return false
	}
	digest := sha256.Sum256([]byte(ruleID + "|" + deviceHash))
	bucket := int(binary.BigEndian.Uint64(digest[:8]) % 100)
	return bucket < percent
}

func requiresApproval(actionType string, risk RiskLevel, explicit *bool) bool {
	if explicit != nil && *explicit {
		return true
	}
	if risk == RiskHigh || risk == RiskCritical {
		return true
	}
	switch actionType {
	case "BLOCK", "QUARANTINE", "VLAN_MOVE", "PORT_ISOLATE":
		return true
	default:
		return false
	}
}

// ParseDuration 解析 DSL 的 <正整数><s|m|h|d> 时长格式。
func ParseDuration(raw string) (time.Duration, bool) {
	matches := durationPattern.FindStringSubmatch(strings.TrimSpace(raw))
	if matches == nil {
		return 0, false
	}
	amount, err := strconv.ParseInt(matches[1], 10, 64)
	if err != nil {
		return 0, false
	}
	var unit time.Duration
	switch matches[2] {
	case "s":
		unit = time.Second
	case "m":
		unit = time.Minute
	case "h":
		unit = time.Hour
	case "d":
		unit = 24 * time.Hour
	default:
		return 0, false
	}
	return time.Duration(amount) * unit, true
}

func (r *CompiledRule) applies(tenant, region string, fields map[string]any, now time.Time, deviceHash string) bool {
	if r.Scope.Tenant != "*" && r.Scope.Tenant != tenant {
		return false
	}
	if r.Scope.Region != "" && r.Scope.Region != "*" && r.Scope.Region != region {
		return false
	}
	if r.from != nil && now.Before(*r.from) {
		return false
	}
	if r.to != nil && now.After(*r.to) {
		return false
	}
	if r.EffectiveFrom != nil && now.Before(*r.EffectiveFrom) {
		return false
	}
	if r.EffectiveUntil != nil && !now.Before(*r.EffectiveUntil) {
		return false
	}
	if !rolloutAllows(r.RolloutMode, r.CanaryPercent, r.ID, deviceHash) {
		return false
	}
	if r.Scope.DeviceGroup != "" {
		value, ok := lookupField(fields, "device.group")
		if !ok || stringify(value) != r.Scope.DeviceGroup {
			return false
		}
	}
	return true
}

// ---- 字段字典与类型 ----

type fieldType int

const (
	fieldString fieldType = iota
	fieldNumber
	fieldBoolean
	fieldIP
	fieldMAC
	fieldDatetime
)

type fieldSpec struct {
	typ fieldType
}

var fieldDictionary = map[string]fieldSpec{
	"device.type":            {fieldString},
	"device.authorized":      {fieldBoolean},
	"device.online":          {fieldBoolean},
	"device.trusted":         {fieldBoolean},
	"device.ip":              {fieldIP},
	"device.mac":             {fieldMAC},
	"device.mac_oui":         {fieldString},
	"device.hostname":        {fieldString},
	"device.group":           {fieldString},
	"device.vendor":          {fieldString},
	"device.os":              {fieldString},
	"event.type":             {fieldString},
	"event.bytes":            {fieldNumber},
	"event.src_ip":           {fieldIP},
	"event.dst_ip":           {fieldIP},
	"event.dst_port":         {fieldNumber},
	"event.timestamp":        {fieldDatetime},
	"security.edr_installed": {fieldBoolean},
	"security.av_installed":  {fieldBoolean},
	"security.patch_level":   {fieldString},
	"user.name":              {fieldString},
}

func lookupField(fields map[string]any, path string) (any, bool) {
	if fields == nil {
		return nil, false
	}
	if value, ok := fields[path]; ok {
		return value, value != nil
	}
	var current any = fields
	for _, part := range strings.Split(path, ".") {
		source, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = source[part]
		if !ok || current == nil {
			return nil, false
		}
	}
	return current, true
}

func stringify(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case json.Number:
		return typed.String()
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(typed), 'f', -1, 32)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case uint64:
		return strconv.FormatUint(typed, 10)
	case bool:
		return strconv.FormatBool(typed)
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return ""
		}
		return string(encoded)
	}
}

func toNumber(value any) (float64, bool) {
	switch typed := value.(type) {
	case json.Number:
		parsed, err := typed.Float64()
		return parsed, err == nil
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case uint:
		return float64(typed), true
	case uint64:
		return float64(typed), true
	default:
		return 0, false
	}
}

func toBool(value any) (bool, bool) {
	typed, ok := value.(bool)
	return typed, ok
}

func toString(value any) (string, bool) {
	switch value.(type) {
	case string, json.Number, float64, float32, int, int64, uint64:
		return stringify(value), true
	default:
		return "", false
	}
}

func toTime(value any) (time.Time, bool) {
	text, ok := value.(string)
	if !ok {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339, text)
	return parsed, err == nil
}

func scalarMatches(value any, typ fieldType) bool {
	switch typ {
	case fieldString, fieldMAC:
		_, ok := value.(string)
		return ok
	case fieldIP:
		text, ok := value.(string)
		if !ok {
			return false
		}
		return net.ParseIP(text) != nil
	case fieldDatetime:
		_, ok := toTime(value)
		return ok
	case fieldNumber:
		_, ok := toNumber(value)
		return ok
	case fieldBoolean:
		_, ok := toBool(value)
		return ok
	default:
		return false
	}
}
