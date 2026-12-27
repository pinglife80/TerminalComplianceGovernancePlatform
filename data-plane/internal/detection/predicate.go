package detection

import (
	"fmt"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/tcgp/data-plane/internal/ingest"
)

type verdict int

const (
	verdictNoMatch verdict = iota
	verdictMatch
	verdictUnknown
)

type evaluation struct {
	verdict  verdict
	evidence []string
}

type predicate interface {
	evaluate(ctx *evalContext) evaluation
	// cost 返回执行成本估计（相对单位），用于按成本升序安排规则评估（FR-DET-05）。
	cost() int
}

// evidenceRuleTimeout 是单规则超过执行超时时结果附带的证据标记（TC-DET-02）。
const evidenceRuleTimeout = "rule_timeout"

func timeoutEvaluation() evaluation {
	return evaluation{verdict: verdictUnknown, evidence: []string{evidenceRuleTimeout}}
}

// ListCatalog 提供名单快照；未配置或名单缺失时相关条件返回 UNKNOWN。
type ListCatalog interface {
	Entries(name string) (map[string]struct{}, bool)
}

// StaticLists 是只读的进程内名单，用于本地运行与测试。
type StaticLists map[string][]string

func (s StaticLists) Entries(name string) (map[string]struct{}, bool) {
	values, ok := s[name]
	if !ok {
		return nil, false
	}
	entries := make(map[string]struct{}, len(values))
	for _, value := range values {
		entries[value] = struct{}{}
	}
	return entries, true
}

// History 提供时间窗聚合所需的历史事件；由数据层后续接入。
type History interface {
	Within(tenantID, regionID, deviceIDHash string, from, to time.Time) []map[string]any
}

type evalContext struct {
	fields     map[string]any
	event      *ingest.NormalizedEvent
	lists      ListCatalog
	history    History
	tenantID   string
	regionID   string
	deviceHash string
	// deadline 是当前规则评估的截止时间；零值表示不设置单规则超时。
	deadline time.Time
}

func (c *evalContext) expired() bool {
	return !c.deadline.IsZero() && time.Now().After(c.deadline)
}

// lookup 先查标准化字段；event.timestamp 由规范化事件时间兜底。
func (c *evalContext) lookup(path string) (any, bool) {
	if path == "event.timestamp" && c.event != nil {
		return c.event.Time.UTC().Format(time.RFC3339), true
	}
	return lookupField(c.fields, path)
}

func compileCondition(raw any, depth int) (predicate, error) {
	if depth > maxConditionDepth {
		return nil, fmt.Errorf("条件嵌套深度不得超过 %d 层", maxConditionDepth)
	}
	condition, ok := raw.(map[string]any)
	if !ok || len(condition) == 0 {
		return nil, fmt.Errorf("条件必须是 JSON 对象")
	}
	for key := range condition {
		switch key {
		case "all", "any", "not", "in_list", "time_window", "field", "op", "value":
		default:
			return nil, fmt.Errorf("条件包含未知属性 %q", key)
		}
	}
	variants := 0
	for _, key := range []string{"all", "any", "not", "in_list", "time_window"} {
		if _, ok := condition[key]; ok {
			variants++
		}
	}
	_, hasField := condition["field"]
	_, hasOp := condition["op"]
	if hasField || hasOp {
		variants++
	}
	if variants != 1 {
		return nil, fmt.Errorf("条件必须且只能使用一种形式")
	}

	switch {
	case condition["all"] != nil:
		children, err := compileChildren(condition["all"], depth)
		if err != nil {
			return nil, err
		}
		return allPredicate(children), nil
	case condition["any"] != nil:
		children, err := compileChildren(condition["any"], depth)
		if err != nil {
			return nil, err
		}
		return anyPredicate(children), nil
	case condition["not"] != nil:
		child, err := compileCondition(condition["not"], depth+1)
		if err != nil {
			return nil, err
		}
		return notPredicate{child: child}, nil
	case condition["in_list"] != nil:
		return compileInList(condition["in_list"])
	case condition["time_window"] != nil:
		return compileTimeWindow(condition["time_window"])
	default:
		return compileFieldCondition(condition)
	}
}

func compileChildren(raw any, depth int) ([]predicate, error) {
	items, ok := raw.([]any)
	if !ok || len(items) == 0 || len(items) > 32 {
		return nil, fmt.Errorf("all/any 必须包含 1..32 个条件")
	}
	children := make([]predicate, 0, len(items))
	for _, item := range items {
		child, err := compileCondition(item, depth+1)
		if err != nil {
			return nil, err
		}
		children = append(children, child)
	}
	return children, nil
}

func compileInList(raw any) (predicate, error) {
	body, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("in_list 必须是对象")
	}
	listName, _ := body["list"].(string)
	fieldPath, _ := body["field"].(string)
	if listName == "" {
		return nil, fmt.Errorf("in_list.list 不能为空")
	}
	if _, ok := fieldDictionary[fieldPath]; !ok {
		return nil, fmt.Errorf("in_list.field 不在字段字典中: %s", fieldPath)
	}
	return inListPredicate{list: listName, field: fieldPath}, nil
}

type inListPredicate struct {
	list  string
	field string
}

func (p inListPredicate) cost() int { return 3 }

func (p inListPredicate) evaluate(ctx *evalContext) evaluation {
	if ctx.expired() {
		return timeoutEvaluation()
	}
	actual, ok := ctx.lookup(p.field)
	if !ok {
		return evaluation{verdict: verdictUnknown, evidence: []string{p.field + " missing"}}
	}
	if ctx.lists == nil {
		return evaluation{verdict: verdictUnknown, evidence: []string{"in_list " + p.list + " unavailable"}}
	}
	entries, ok := ctx.lists.Entries(p.list)
	if !ok {
		return evaluation{verdict: verdictUnknown, evidence: []string{"in_list " + p.list + " unavailable"}}
	}
	if _, hit := entries[stringify(actual)]; hit {
		return evaluation{verdict: verdictMatch, evidence: []string{p.field + " in_list " + p.list}}
	}
	return evaluation{verdict: verdictNoMatch, evidence: []string{p.field + " not_in_list " + p.list}}
}

func compileTimeWindow(raw any) (predicate, error) {
	body, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("time_window 必须是对象")
	}
	sizeText, _ := body["size"].(string)
	size, ok := ParseDuration(sizeText)
	if !ok {
		return nil, fmt.Errorf("time_window.size 非法: %q", sizeText)
	}
	if size > maxTimeWindow {
		return nil, fmt.Errorf("time_window.size 不得超过 24h")
	}
	agg, _ := body["agg"].(string)
	switch agg {
	case "count", "sum", "distinct", "rate":
	default:
		return nil, fmt.Errorf("time_window.agg 非法: %q", agg)
	}
	predicate := timeWindowPredicate{size: size, agg: agg}
	if rawThreshold, exists := body["threshold"]; exists && rawThreshold != nil {
		threshold, ok := toNumber(rawThreshold)
		if !ok || threshold <= 0 {
			return nil, fmt.Errorf("time_window.threshold 必须为正数")
		}
		predicate.hasThreshold = true
		predicate.threshold = threshold
	}
	return predicate, nil
}

type timeWindowPredicate struct {
	size         time.Duration
	agg          string
	threshold    float64
	hasThreshold bool
}

func (p timeWindowPredicate) cost() int { return 5 }

func (p timeWindowPredicate) evaluate(ctx *evalContext) evaluation {
	if ctx.expired() {
		return timeoutEvaluation()
	}
	if ctx.history == nil || ctx.event == nil {
		return evaluation{verdict: verdictUnknown, evidence: []string{"time_window history unavailable"}}
	}
	until := ctx.event.Time
	history := ctx.history.Within(ctx.tenantID, ctx.regionID, ctx.deviceHash, until.Add(-p.size), until)
	if ctx.expired() {
		return timeoutEvaluation()
	}
	if len(history) == 0 {
		return evaluation{verdict: verdictNoMatch, evidence: []string{"time_window " + p.size.String() + " empty"}}
	}
	var metric float64
	matched := false
	switch p.agg {
	case "count":
		metric = float64(len(history))
		matched = metric > 0
	case "rate":
		metric = float64(len(history)) / p.size.Seconds()
		matched = len(history) > 0
	case "sum":
		sum := 0.0
		for _, item := range history {
			if value, ok := lookupField(item, "event.bytes"); ok {
				if number, ok := toNumber(value); ok {
					sum += number
				}
			}
		}
		metric = sum
		matched = sum > 0
	case "distinct":
		seen := make(map[string]struct{})
		for _, item := range history {
			if value, ok := lookupField(item, "event.dst_ip"); ok {
				seen[stringify(value)] = struct{}{}
			}
		}
		metric = float64(len(seen))
		matched = len(seen) > 0
	}
	if p.hasThreshold {
		matched = metric >= p.threshold
	}
	if matched {
		return evaluation{
			verdict:  verdictMatch,
			evidence: []string{fmt.Sprintf("time_window(%s,%s)=%.6g", p.size, p.agg, metric)},
		}
	}
	return evaluation{verdict: verdictNoMatch, evidence: []string{"time_window condition not met"}}
}

// timeExpression 是 FR-DET-03 相对时间函数 now()/today()/ago() 的编译结果。
type timeExpression struct {
	fn       string
	location *time.Location
	duration time.Duration
}

func compileTimeExpression(raw any) (*timeExpression, error) {
	body, ok := raw.(map[string]any)
	if !ok || len(body) == 0 {
		return nil, fmt.Errorf("时间函数表达式必须是对象")
	}
	for key := range body {
		switch key {
		case "fn", "timezone", "duration":
		default:
			return nil, fmt.Errorf("时间函数表达式包含未知属性 %q", key)
		}
	}
	fn, _ := body["fn"].(string)
	fn = strings.ToLower(strings.TrimSpace(fn))
	switch fn {
	case "now", "today", "ago":
	default:
		return nil, fmt.Errorf("未知时间函数: %q", fn)
	}
	if _, hasTimezone := body["timezone"]; hasTimezone && fn != "today" {
		return nil, fmt.Errorf("timezone 仅适用于 today 函数")
	}
	if _, hasDuration := body["duration"]; hasDuration && fn != "ago" {
		return nil, fmt.Errorf("duration 仅适用于 ago 函数")
	}
	expression := &timeExpression{fn: fn, location: time.UTC}
	if fn == "today" {
		if rawTZ, ok := body["timezone"]; ok && rawTZ != nil {
			tz, ok := rawTZ.(string)
			if !ok || strings.TrimSpace(tz) == "" || len(tz) > 64 {
				return nil, fmt.Errorf("today.timezone 必须为 1..64 字符的 IANA 时区")
			}
			location, err := time.LoadLocation(strings.TrimSpace(tz))
			if err != nil {
				return nil, fmt.Errorf("today.timezone 非法: %s", tz)
			}
			expression.location = location
		}
	}
	if fn == "ago" {
		rawDuration, ok := body["duration"].(string)
		if !ok {
			return nil, fmt.Errorf("ago.duration 必须为时长字符串")
		}
		duration, ok := ParseDuration(rawDuration)
		if !ok {
			return nil, fmt.Errorf("ago.duration 格式非法: %q", rawDuration)
		}
		expression.duration = duration
	}
	return expression, nil
}

func (e *timeExpression) describe() string {
	if e == nil {
		return ""
	}
	switch e.fn {
	case "today":
		if e.location != nil && e.location != time.UTC {
			return "today(" + e.location.String() + ")"
		}
		return "today()"
	case "ago":
		return "ago(" + e.duration.String() + ")"
	default:
		return "now()"
	}
}

func (e *timeExpression) resolve(reference time.Time) time.Time {
	if e == nil {
		return reference
	}
	switch e.fn {
	case "today":
		local := reference.In(e.location)
		year, month, day := local.Date()
		return time.Date(year, month, day, 0, 0, 0, 0, e.location).UTC()
	case "ago":
		return reference.Add(-e.duration).UTC()
	default:
		return reference.UTC()
	}
}

func normalizeMACOUI(raw string) (string, bool) {
	cleaned := strings.NewReplacer(":", "", "-", "", ".", "", " ", "").Replace(strings.ToLower(strings.TrimSpace(raw)))
	if len(cleaned) != 6 {
		return "", false
	}
	if _, err := strconv.ParseUint(cleaned, 16, 32); err != nil {
		return "", false
	}
	return cleaned, true
}

func compileFieldCondition(condition map[string]any) (predicate, error) {
	fieldPath, _ := condition["field"].(string)
	op, _ := condition["op"].(string)
	spec, ok := fieldDictionary[fieldPath]
	if !ok {
		return nil, fmt.Errorf("字段不在字段字典白名单中: %s", fieldPath)
	}
	if op == "" {
		return nil, fmt.Errorf("字段谓词必须提供 op")
	}
	value, hasValue := condition["value"]
	switch op {
	case "exists":
		if hasValue && value != nil {
			if _, ok := value.(bool); !ok {
				return nil, fmt.Errorf("exists 的 value 必须为布尔值")
			}
		}
		return fieldPredicate{field: fieldPath, op: op, typ: spec.typ}, nil
	case "eq", "ne":
		if !hasValue || value == nil {
			return nil, fmt.Errorf("算子 %s 必须提供 value", op)
		}
		if spec.typ == fieldDatetime {
			if _, isExpression := value.(map[string]any); isExpression {
				expression, err := compileTimeExpression(value)
				if err != nil {
					return nil, err
				}
				return fieldPredicate{field: fieldPath, op: op, typ: spec.typ, timeExpr: expression}, nil
			}
		}
		if !scalarMatches(value, spec.typ) {
			return nil, fmt.Errorf("值类型与字段类型不匹配: %s", fieldPath)
		}
		return fieldPredicate{field: fieldPath, op: op, typ: spec.typ, value: value}, nil
	case "gt", "ge", "lt", "le":
		if spec.typ != fieldNumber && spec.typ != fieldDatetime {
			return nil, fmt.Errorf("算子 %s 仅适用于数值或时间字段", op)
		}
		if !hasValue || value == nil {
			return nil, fmt.Errorf("算子 %s 必须提供 value: %s", op, fieldPath)
		}
		if spec.typ == fieldDatetime {
			if _, isExpression := value.(map[string]any); isExpression {
				expression, err := compileTimeExpression(value)
				if err != nil {
					return nil, err
				}
				return fieldPredicate{field: fieldPath, op: op, typ: spec.typ, timeExpr: expression}, nil
			}
		}
		if !scalarMatches(value, spec.typ) {
			return nil, fmt.Errorf("算子 %s 的 value 类型不匹配: %s", op, fieldPath)
		}
		return fieldPredicate{field: fieldPath, op: op, typ: spec.typ, value: value}, nil
	case "in":
		if spec.typ != fieldString && spec.typ != fieldNumber {
			return nil, fmt.Errorf("算子 in 仅适用于枚举或字符串字段")
		}
		items, ok := value.([]any)
		if !ok {
			return nil, fmt.Errorf("算子 in 的 value 必须为数组")
		}
		values := make(map[string]struct{}, len(items))
		for _, item := range items {
			if !scalarMatches(item, spec.typ) {
				return nil, fmt.Errorf("in 列表元素类型不匹配: %s", fieldPath)
			}
			values[stringify(item)] = struct{}{}
		}
		return fieldPredicate{field: fieldPath, op: op, typ: spec.typ, values: values}, nil
	case "matches":
		if spec.typ != fieldString && spec.typ != fieldMAC {
			return nil, fmt.Errorf("算子 matches 仅适用于字符串或 MAC 字段")
		}
		pattern, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("matches 的 value 必须为字符串")
		}
		if len(pattern) > maxRegexLength {
			return nil, fmt.Errorf("正则长度不得超过 %d", maxRegexLength)
		}
		compiled, err := regexp.Compile("^(?:" + pattern + ")$")
		if err != nil {
			return nil, fmt.Errorf("RE2 正则无法编译: %w", err)
		}
		return fieldPredicate{field: fieldPath, op: op, typ: spec.typ, value: pattern, regex: compiled}, nil
	case "cidr", "ip_in_range":
		if spec.typ != fieldIP {
			return nil, fmt.Errorf("算子 %s 仅适用于 IP 字段", op)
		}
		text, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("%s 的 value 必须为字符串", op)
		}
		_, network, err := net.ParseCIDR(text)
		if err != nil {
			return nil, fmt.Errorf("CIDR 格式非法: %s", text)
		}
		return fieldPredicate{field: fieldPath, op: op, typ: spec.typ, value: text, network: network}, nil
	case "mac_oui":
		if spec.typ != fieldMAC {
			return nil, fmt.Errorf("算子 mac_oui 仅适用于 MAC 字段")
		}
		text, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("mac_oui 的 value 必须为字符串")
		}
		oui, ok := normalizeMACOUI(text)
		if !ok {
			return nil, fmt.Errorf("mac_oui 的 value 必须为 6 位十六进制 OUI: %s", text)
		}
		return fieldPredicate{field: fieldPath, op: op, typ: spec.typ, value: oui}, nil
	default:
		return nil, fmt.Errorf("未知算子: %s", op)
	}
}

type fieldPredicate struct {
	field    string
	op       string
	typ      fieldType
	value    any
	values   map[string]struct{}
	regex    *regexp.Regexp
	network  *net.IPNet
	timeExpr *timeExpression
}

func (p fieldPredicate) cost() int {
	switch p.op {
	case "matches":
		return 4
	case "cidr", "ip_in_range", "mac_oui":
		return 3
	case "in":
		return 2
	case "gt", "ge", "lt", "le":
		return 2
	default:
		return 1
	}
}

func (p fieldPredicate) evaluate(ctx *evalContext) evaluation {
	if ctx.expired() {
		return timeoutEvaluation()
	}
	actual, present := ctx.lookup(p.field)
	if p.op == "exists" {
		if present && !emptyValue(actual) {
			return evaluation{verdict: verdictMatch, evidence: []string{p.field + " exists"}}
		}
		return evaluation{verdict: verdictNoMatch, evidence: []string{p.field + " missing"}}
	}
	if !present {
		return evaluation{verdict: verdictUnknown, evidence: []string{p.field + " missing"}}
	}
	if p.timeExpr != nil {
		return p.timeExpressionVerdict(ctx, actual)
	}

	switch p.op {
	case "eq":
		return p.scalarVerdict(actual, true)
	case "ne":
		return p.scalarVerdict(actual, false)
	case "gt", "ge", "lt", "le":
		return p.orderingVerdict(actual)
	case "in":
		if _, ok := p.values[stringify(actual)]; ok {
			return evaluation{verdict: verdictMatch, evidence: []string{p.describe()}}
		}
		return evaluation{verdict: verdictNoMatch, evidence: []string{p.describe()}}
	case "matches":
		if p.regex.MatchString(stringify(actual)) {
			return evaluation{verdict: verdictMatch, evidence: []string{p.describe()}}
		}
		return evaluation{verdict: verdictNoMatch, evidence: []string{p.describe()}}
	case "cidr", "ip_in_range":
		ip := net.ParseIP(stringify(actual))
		if ip != nil && p.network.Contains(ip) {
			return evaluation{verdict: verdictMatch, evidence: []string{p.describe()}}
		}
		return evaluation{verdict: verdictNoMatch, evidence: []string{p.describe()}}
	case "mac_oui":
		cleaned := strings.NewReplacer(":", "", "-", "", ".", "", " ", "").
			Replace(strings.ToLower(strings.TrimSpace(stringify(actual))))
		if len(cleaned) >= 6 && cleaned[:6] == stringify(p.value) {
			return evaluation{verdict: verdictMatch, evidence: []string{p.describe()}}
		}
		return evaluation{verdict: verdictNoMatch, evidence: []string{p.describe()}}
	default:
		return evaluation{verdict: verdictUnknown, evidence: []string{p.field + " unsupported op"}}
	}
}

func (p fieldPredicate) timeExpressionVerdict(ctx *evalContext, actual any) evaluation {
	actualTime, ok := toTime(actual)
	if !ok {
		return evaluation{verdict: verdictUnknown, evidence: []string{p.field + " type mismatch"}}
	}
	reference := time.Now().UTC()
	if ctx != nil && ctx.event != nil && !ctx.event.Time.IsZero() {
		reference = ctx.event.Time.UTC()
	}
	expected := p.timeExpr.resolve(reference)
	comparison := 0
	switch {
	case actualTime.Before(expected):
		comparison = -1
	case actualTime.After(expected):
		comparison = 1
	}
	matched := false
	switch p.op {
	case "eq":
		matched = comparison == 0
	case "ne":
		matched = comparison != 0
	case "gt":
		matched = comparison > 0
	case "ge":
		matched = comparison >= 0
	case "lt":
		matched = comparison < 0
	case "le":
		matched = comparison <= 0
	}
	if matched {
		return evaluation{verdict: verdictMatch, evidence: []string{p.describe()}}
	}
	return evaluation{verdict: verdictNoMatch, evidence: []string{p.describe()}}
}

func (p fieldPredicate) scalarVerdict(actual any, eq bool) evaluation {
	equal := false
	switch p.typ {
	case fieldNumber:
		left, leftOK := toNumber(actual)
		right, rightOK := toNumber(p.value)
		equal = leftOK && rightOK && left == right
	case fieldBoolean:
		left, leftOK := toBool(actual)
		right, rightOK := toBool(p.value)
		equal = leftOK && rightOK && left == right
	case fieldDatetime:
		left, leftOK := toTime(actual)
		right, rightOK := toTime(p.value)
		equal = leftOK && rightOK && left.Equal(right)
	default:
		left, leftOK := actual.(string)
		right, rightOK := p.value.(string)
		equal = leftOK && rightOK && left == right
	}
	if eq == equal {
		return evaluation{verdict: verdictMatch, evidence: []string{p.describe()}}
	}
	return evaluation{verdict: verdictNoMatch, evidence: []string{p.describe()}}
}

func (p fieldPredicate) orderingVerdict(actual any) evaluation {
	var comparison int
	switch p.typ {
	case fieldNumber:
		left, leftOK := toNumber(actual)
		right, rightOK := toNumber(p.value)
		if !leftOK || !rightOK {
			return evaluation{verdict: verdictUnknown, evidence: []string{p.field + " type mismatch"}}
		}
		if left < right {
			comparison = -1
		} else if left > right {
			comparison = 1
		}
	case fieldDatetime:
		left, leftOK := toTime(actual)
		right, rightOK := toTime(p.value)
		if !leftOK || !rightOK {
			return evaluation{verdict: verdictUnknown, evidence: []string{p.field + " type mismatch"}}
		}
		if left.Before(right) {
			comparison = -1
		} else if left.After(right) {
			comparison = 1
		}
	default:
		return evaluation{verdict: verdictUnknown, evidence: []string{p.field + " ordering unsupported"}}
	}
	matched := false
	switch p.op {
	case "gt":
		matched = comparison > 0
	case "ge":
		matched = comparison >= 0
	case "lt":
		matched = comparison < 0
	case "le":
		matched = comparison <= 0
	}
	if matched {
		return evaluation{verdict: verdictMatch, evidence: []string{p.describe()}}
	}
	return evaluation{verdict: verdictNoMatch, evidence: []string{p.describe()}}
}

func (p fieldPredicate) describe() string {
	if p.op == "in" {
		values := make([]string, 0, len(p.values))
		for value := range p.values {
			values = append(values, value)
		}
		sort.Strings(values)
		return p.field + " in [" + strings.Join(values, ",") + "]"
	}
	if p.timeExpr != nil {
		return p.field + " " + p.op + " " + p.timeExpr.describe()
	}
	return p.field + " " + p.op + " " + safeValue(p.typ, p.value)
}

func emptyValue(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case string:
		return typed == ""
	case []any:
		return len(typed) == 0
	case map[string]any:
		return len(typed) == 0
	default:
		return false
	}
}

var (
	ipv4Pattern = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	macPattern  = regexp.MustCompile(`(?i)\b[0-9a-f]{2}(?:[:\-][0-9a-f]{2}){5}\b`)
	ipv6Pattern = regexp.MustCompile(`(?i)\b[0-9a-f]{0,4}(?::[0-9a-f]{0,4}){2,7}\b`)
)

// safeValue 生成证据摘要中的值表示。IP/MAC 字段与疑似 L3 字面量一律脱敏，
// 结果中不得出现明文地址（系统设计 §5.4、数据安全规范）。
func safeValue(typ fieldType, value any) string {
	if typ == fieldIP || typ == fieldMAC {
		return "<redacted>"
	}
	text := stringify(value)
	if ipv4Pattern.MatchString(text) || macPattern.MatchString(text) || ipv6Pattern.MatchString(text) {
		return "<redacted>"
	}
	if _, ok := value.(string); ok {
		return strconv.Quote(text)
	}
	return text
}

type allPredicate []predicate

func (p allPredicate) cost() int {
	total := 0
	for _, child := range p {
		total += child.cost()
	}
	return total
}

func (p allPredicate) evaluate(ctx *evalContext) evaluation {
	var evidence []string
	unknown := false
	for _, child := range p {
		if ctx.expired() {
			return timeoutEvaluation()
		}
		result := child.evaluate(ctx)
		if result.verdict == verdictNoMatch {
			return result
		}
		evidence = append(evidence, result.evidence...)
		if result.verdict == verdictUnknown {
			unknown = true
		}
	}
	if unknown {
		return evaluation{verdict: verdictUnknown, evidence: evidence}
	}
	return evaluation{verdict: verdictMatch, evidence: evidence}
}

type anyPredicate []predicate

func (p anyPredicate) cost() int {
	total := 0
	for _, child := range p {
		total += child.cost()
	}
	return total
}

func (p anyPredicate) evaluate(ctx *evalContext) evaluation {
	var evidence []string
	unknown := false
	for _, child := range p {
		if ctx.expired() {
			return timeoutEvaluation()
		}
		result := child.evaluate(ctx)
		if result.verdict == verdictMatch {
			return evaluation{verdict: verdictMatch, evidence: append(evidence, result.evidence...)}
		}
		evidence = append(evidence, result.evidence...)
		if result.verdict == verdictUnknown {
			unknown = true
		}
	}
	if unknown {
		return evaluation{verdict: verdictUnknown, evidence: evidence}
	}
	return evaluation{verdict: verdictNoMatch, evidence: evidence}
}

type notPredicate struct {
	child predicate
}

func (p notPredicate) cost() int { return p.child.cost() + 1 }

func (p notPredicate) evaluate(ctx *evalContext) evaluation {
	if ctx.expired() {
		return timeoutEvaluation()
	}
	result := p.child.evaluate(ctx)
	switch result.verdict {
	case verdictMatch:
		result.verdict = verdictNoMatch
	case verdictNoMatch:
		result.verdict = verdictMatch
	}
	return result
}
