package normalize

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrInvalidMapping 表示映射配置非法（字段/单位/时区/版本校验失败）。
var ErrInvalidMapping = errors.New("normalize: invalid mapping")

// ErrNoRollback 表示源类型没有可回滚的历史映射版本。
var ErrNoRollback = errors.New("normalize: no previous mapping version")

// UnitConversion 描述同一量纲内单位换算（如 KB→B、S→MS）。
type UnitConversion struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Mapping 是单个源类型的版本化映射配置（系统设计 §5.2）。
// 字段映射在 JSON 提取身份/时间前生效；枚举归一、单位换算与时间解析时区作用于标准化结果。
type Mapping struct {
	SourceType string                       `json:"sourceType"`
	Version    int                          `json:"version"`
	FieldMap   map[string]string            `json:"fieldMap,omitempty"`
	EnumMap    map[string]map[string]string `json:"enumMap,omitempty"`
	UnitMap    map[string]UnitConversion    `json:"unitMap,omitempty"`
	Timezone   string                       `json:"timezone,omitempty"`

	location *time.Location
}

type unitSpec struct {
	group  string
	factor float64
}

var unitTable = map[string]unitSpec{
	"b":   {group: "bytes", factor: 1},
	"kb":  {group: "bytes", factor: 1e3},
	"mb":  {group: "bytes", factor: 1e6},
	"gb":  {group: "bytes", factor: 1e9},
	"tb":  {group: "bytes", factor: 1e12},
	"kib": {group: "bytes", factor: 1024},
	"mib": {group: "bytes", factor: 1024 * 1024},
	"gib": {group: "bytes", factor: 1024 * 1024 * 1024},
	"tib": {group: "bytes", factor: 1024 * 1024 * 1024 * 1024},
	"ms":  {group: "duration", factor: 0.001},
	"s":   {group: "duration", factor: 1},
	"min": {group: "duration", factor: 60},
	"h":   {group: "duration", factor: 3600},
}

// ParseMappingConfig 解析并校验配置版本下发的映射正文。
// 约定配置 scope 必须为 source:<sourceType>，且与正文 sourceType 一致（大小写不敏感）。
func ParseMappingConfig(content json.RawMessage, scope string) (Mapping, error) {
	if len(bytes.TrimSpace(content)) == 0 || string(bytes.TrimSpace(content)) == "null" {
		return Mapping{}, errors.New("normalize: mapping config content is empty")
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	var mapping Mapping
	if err := decoder.Decode(&mapping); err != nil {
		return Mapping{}, errors.New("normalize: decode mapping config: " + err.Error())
	}
	scopedSource, ok := parseMappingScope(scope)
	if !ok {
		return Mapping{}, errors.New("normalize: mapping scope must be source:<sourceType>")
	}
	sourceType := normalizeSourceType(mapping.SourceType)
	if sourceType == "" {
		sourceType = scopedSource
	}
	if sourceType != scopedSource {
		return Mapping{}, errors.New("normalize: mapping sourceType does not match scope")
	}
	mapping.SourceType = sourceType
	return validateMapping(mapping)
}

func parseMappingScope(scope string) (string, bool) {
	trimmed := strings.TrimSpace(scope)
	const prefix = "source:"
	if !strings.HasPrefix(strings.ToLower(trimmed), prefix) {
		return "", false
	}
	sourceType := normalizeSourceType(trimmed[len(prefix):])
	if sourceType == "" {
		return "", false
	}
	return sourceType, true
}

func normalizeSourceType(value string) string {
	normalized := strings.ToUpper(strings.TrimSpace(value))
	if len(normalized) == 0 || len(normalized) > 64 {
		return ""
	}
	for _, char := range normalized {
		if !((char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '_' || char == '-' || char == '.') {
			return ""
		}
	}
	return normalized
}

func validateMapping(mapping Mapping) (Mapping, error) {
	mapping.SourceType = normalizeSourceType(mapping.SourceType)
	if mapping.SourceType == "" {
		return Mapping{}, errors.New("normalize: mapping sourceType is required")
	}
	if mapping.Version <= 0 {
		return Mapping{}, errors.New("normalize: mapping version must be positive")
	}
	if len(mapping.FieldMap) > 0 {
		fields := make(map[string]string, len(mapping.FieldMap))
		for source, target := range mapping.FieldMap {
			sourceKey := strings.TrimSpace(source)
			targetKey := strings.TrimSpace(target)
			if sourceKey == "" || targetKey == "" {
				return Mapping{}, errors.New("normalize: fieldMap source and target must be non-empty")
			}
			if len(sourceKey) > 128 || len(targetKey) > 128 {
				return Mapping{}, errors.New("normalize: fieldMap key exceeds 128 characters")
			}
			fields[sourceKey] = targetKey
		}
		for source, target := range fields {
			if source == target {
				continue
			}
			if _, chained := fields[target]; chained {
				return Mapping{}, errors.New("normalize: fieldMap must not contain chained target " + target)
			}
		}
		mapping.FieldMap = fields
	} else {
		mapping.FieldMap = nil
	}
	if len(mapping.EnumMap) > 0 {
		enums := make(map[string]map[string]string, len(mapping.EnumMap))
		for field, table := range mapping.EnumMap {
			fieldName := strings.TrimSpace(field)
			if fieldName == "" || len(table) == 0 {
				return Mapping{}, errors.New("normalize: enumMap field and entries must be non-empty")
			}
			normalized := make(map[string]string, len(table))
			for raw, mapped := range table {
				key := strings.ToLower(strings.TrimSpace(raw))
				target := strings.TrimSpace(mapped)
				if key == "" || target == "" {
					return Mapping{}, errors.New("normalize: enumMap entries must be non-empty")
				}
				if existing, exists := normalized[key]; exists && existing != target {
					return Mapping{}, errors.New("normalize: enumMap duplicate key " + raw)
				}
				normalized[key] = target
			}
			enums[fieldName] = normalized
		}
		mapping.EnumMap = enums
	} else {
		mapping.EnumMap = nil
	}
	if len(mapping.UnitMap) > 0 {
		units := make(map[string]UnitConversion, len(mapping.UnitMap))
		for field, conversion := range mapping.UnitMap {
			fieldName := strings.TrimSpace(field)
			from := strings.ToLower(strings.TrimSpace(conversion.From))
			to := strings.ToLower(strings.TrimSpace(conversion.To))
			if fieldName == "" {
				return Mapping{}, errors.New("normalize: unitMap field must be non-empty")
			}
			fromSpec, fromOK := unitTable[from]
			toSpec, toOK := unitTable[to]
			if !fromOK || !toOK || fromSpec.group != toSpec.group {
				return Mapping{}, errors.New("normalize: unsupported unit conversion " + conversion.From + "->" + conversion.To)
			}
			units[fieldName] = UnitConversion{From: from, To: to}
		}
		mapping.UnitMap = units
	} else {
		mapping.UnitMap = nil
	}
	if timezone := strings.TrimSpace(mapping.Timezone); timezone != "" {
		location, err := time.LoadLocation(timezone)
		if err != nil {
			return Mapping{}, errors.New("normalize: invalid timezone " + timezone)
		}
		mapping.Timezone = timezone
		mapping.location = location
	} else {
		mapping.Timezone = ""
		mapping.location = nil
	}
	return mapping, nil
}

func mappingEqual(left, right Mapping) bool {
	if left.SourceType != right.SourceType || left.Version != right.Version ||
		left.Timezone != right.Timezone ||
		len(left.FieldMap) != len(right.FieldMap) ||
		len(left.EnumMap) != len(right.EnumMap) ||
		len(left.UnitMap) != len(right.UnitMap) {
		return false
	}
	for key, value := range left.FieldMap {
		if right.FieldMap[key] != value {
			return false
		}
	}
	for field, table := range left.EnumMap {
		other, ok := right.EnumMap[field]
		if !ok || len(table) != len(other) {
			return false
		}
		for key, value := range table {
			if other[key] != value {
				return false
			}
		}
	}
	for field, conversion := range left.UnitMap {
		if right.UnitMap[field] != conversion {
			return false
		}
	}
	return true
}

func cloneMapping(mapping Mapping) Mapping {
	if len(mapping.FieldMap) > 0 {
		fields := make(map[string]string, len(mapping.FieldMap))
		for key, value := range mapping.FieldMap {
			fields[key] = value
		}
		mapping.FieldMap = fields
	}
	if len(mapping.EnumMap) > 0 {
		enums := make(map[string]map[string]string, len(mapping.EnumMap))
		for field, table := range mapping.EnumMap {
			copied := make(map[string]string, len(table))
			for key, value := range table {
				copied[key] = value
			}
			enums[field] = copied
		}
		mapping.EnumMap = enums
	}
	if len(mapping.UnitMap) > 0 {
		units := make(map[string]UnitConversion, len(mapping.UnitMap))
		for key, value := range mapping.UnitMap {
			units[key] = value
		}
		mapping.UnitMap = units
	}
	return mapping
}

// Registry 保存按源类型隔离的当前映射版本与历史版本，支持并发读取、原子热更新与回滚。
type Registry struct {
	mu      sync.RWMutex
	current map[string]Mapping
	history map[string][]Mapping
}

const maxMappingHistory = 10

// NewRegistry 创建空映射注册表（未配置源类型使用内置默认标准化逻辑）。
func NewRegistry() *Registry {
	return &Registry{
		current: make(map[string]Mapping),
		history: make(map[string][]Mapping),
	}
}

// Get 返回源类型当前生效映射；未配置时返回 false。
func (r *Registry) Get(sourceType string) (Mapping, bool) {
	if r == nil {
		return Mapping{}, false
	}
	key := normalizeSourceType(sourceType)
	if key == "" {
		return Mapping{}, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	mapping, ok := r.current[key]
	if !ok {
		return Mapping{}, false
	}
	return cloneMapping(mapping), true
}

// ApplyMapping 校验并原子替换源类型映射；相同内容幂等，旧版本进入有界历史供回滚。
func (r *Registry) ApplyMapping(mapping Mapping) error {
	normalized, err := validateMapping(mapping)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	existing, hasExisting := r.current[normalized.SourceType]
	if hasExisting && mappingEqual(existing, normalized) {
		return nil
	}
	if hasExisting {
		r.pushHistoryLocked(normalized.SourceType, existing)
	}
	r.current[normalized.SourceType] = cloneMapping(normalized)
	return nil
}

// ReplaceMappings 原子替换全部生效映射：未出现在列表中的源类型恢复内置默认映射。
// 任一映射校验失败时整体拒绝且不改变当前状态。
func (r *Registry) ReplaceMappings(mappings []Mapping) error {
	next := make(map[string]Mapping, len(mappings))
	for _, raw := range mappings {
		normalized, err := validateMapping(raw)
		if err != nil {
			return err
		}
		if existing, duplicate := next[normalized.SourceType]; duplicate && !mappingEqual(existing, normalized) {
			return errors.New("normalize: duplicate mapping for source type " + normalized.SourceType)
		}
		next[normalized.SourceType] = normalized
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for sourceType := range r.current {
		if _, keep := next[sourceType]; !keep {
			delete(r.current, sourceType)
		}
	}
	for sourceType, mapping := range next {
		existing, hasExisting := r.current[sourceType]
		if hasExisting && mappingEqual(existing, mapping) {
			continue
		}
		if hasExisting {
			r.pushHistoryLocked(sourceType, existing)
		}
		r.current[sourceType] = cloneMapping(mapping)
	}
	return nil
}

// Rollback 将源类型恢复为上一历史版本并返回该版本；无历史版本时返回 ErrNoRollback。
func (r *Registry) Rollback(sourceType string) (Mapping, error) {
	if r == nil {
		return Mapping{}, ErrNoRollback
	}
	key := normalizeSourceType(sourceType)
	if key == "" {
		return Mapping{}, ErrNoRollback
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	stack := r.history[key]
	if len(stack) == 0 {
		return Mapping{}, ErrNoRollback
	}
	previous := stack[len(stack)-1]
	r.history[key] = stack[:len(stack)-1]
	restored := cloneMapping(previous)
	restored.location = previous.location
	r.current[key] = restored
	return cloneMapping(restored), nil
}

// Snapshot 返回所有源类型当前映射副本（键为规范化大写源类型）。
func (r *Registry) Snapshot() map[string]Mapping {
	if r == nil {
		return map[string]Mapping{}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make(map[string]Mapping, len(r.current))
	for key, mapping := range r.current {
		result[key] = cloneMapping(mapping)
	}
	return result
}

func (r *Registry) pushHistoryLocked(sourceType string, previous Mapping) {
	stack := r.history[sourceType]
	stack = append(stack, cloneMapping(previous))
	if len(stack) > maxMappingHistory {
		stack = stack[len(stack)-maxMappingHistory:]
	}
	r.history[sourceType] = stack
}

func (n *Normalizer) mappingFor(sourceType string) (Mapping, bool) {
	if n == nil || n.Mappings == nil {
		return Mapping{}, false
	}
	return n.Mappings.Get(sourceType)
}

func applyFieldMapping(record map[string]any, fieldMap map[string]string) {
	if len(fieldMap) == 0 {
		return
	}
	keys := make([]string, 0, len(fieldMap))
	for source := range fieldMap {
		keys = append(keys, source)
	}
	sortStrings(keys)
	for _, source := range keys {
		target := fieldMap[source]
		if source == target {
			continue
		}
		value, ok := record[source]
		if !ok {
			continue
		}
		if _, exists := record[target]; !exists {
			record[target] = value
		}
		delete(record, source)
	}
}

func applyFieldNormalizations(fields map[string]any, mapping Mapping) {
	if len(mapping.EnumMap) > 0 {
		for field, table := range mapping.EnumMap {
			value, ok := fields[field]
			if !ok || value == nil {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(stringify(value)))
			if mapped, exists := table[key]; exists {
				fields[field] = mapped
			}
		}
	}
	if len(mapping.UnitMap) > 0 {
		for field, conversion := range mapping.UnitMap {
			value, ok := fields[field]
			if !ok || value == nil {
				continue
			}
			number, numeric := numericValue(value)
			if !numeric {
				continue
			}
			if converted, ok := convertUnit(number, conversion.From, conversion.To); ok {
				fields[field] = converted
			}
		}
	}
}

func numericValue(value any) (float64, bool) {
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
	case int64:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func convertUnit(value float64, from, to string) (float64, bool) {
	fromSpec, fromOK := unitTable[strings.ToLower(strings.TrimSpace(from))]
	toSpec, toOK := unitTable[strings.ToLower(strings.TrimSpace(to))]
	if !fromOK || !toOK || fromSpec.group != toSpec.group {
		return 0, false
	}
	converted := value * fromSpec.factor / toSpec.factor
	if math.IsNaN(converted) || math.IsInf(converted, 0) {
		return 0, false
	}
	return converted, true
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
