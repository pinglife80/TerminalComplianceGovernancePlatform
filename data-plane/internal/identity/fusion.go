package identity

import (
	"math"
	"strings"
	"time"
)

// DecayWindow 是身份字段来源权重的半衰期（系统设计 §5.3：decay(Δt) = 2^(-Δt / 24h)）。
const DecayWindow = 24 * time.Hour

const (
	// 系统设计 §5.3 字段冲突裁决的来源可信度权重。
	SourceWeightController = 1.0
	SourceWeightDHCP       = 0.95
	SourceWeightSNMP       = 0.85
	SourceWeightRADIUS     = 0.8
	SourceWeightDNS        = 0.7
	SourceWeightNetFlow    = 0.6
	SourceWeightDefault    = 0.8
)

// SourceWeight 按来源类型/标识/来源名称解析来源可信度权重（FR-IDN-02）。
// 控制器 1.0 / DHCP 0.95 / SNMP 0.85 / RADIUS 0.8 / DNS 0.7 / NetFlow 0.6；
// 未命中时回退到标准化质量分中的来源可信度，仍缺失则使用默认 0.8。
func SourceWeight(sourceType, sourceID, source string, fallback float64) float64 {
	text := strings.ToLower(strings.Join([]string{sourceType, sourceID, source}, " "))
	switch {
	case containsAnyToken(text, "controller", "nac", "sdn"):
		return SourceWeightController
	case containsAnyToken(text, "dhcp", "lease"):
		return SourceWeightDHCP
	case containsAnyToken(text, "snmp", "sysname"):
		return SourceWeightSNMP
	case containsAnyToken(text, "radius", "802.1x", "dot1x"):
		return SourceWeightRADIUS
	case containsAnyToken(text, "dns"):
		return SourceWeightDNS
	case containsAnyToken(text, "netflow", "net_flow", "flow"):
		return SourceWeightNetFlow
	}
	if fallback > 0 {
		return round4(clamp01(fallback))
	}
	return SourceWeightDefault
}

// QualityFactor 返回融合裁决的质量因子：优先使用事件质量分，缺失时回退来源可信度，仍缺失按 1 处理。
func QualityFactor(score, sourceTrust float64) float64 {
	if score > 0 {
		return clamp01(score)
	}
	if sourceTrust > 0 {
		return clamp01(sourceTrust)
	}
	return 1
}

// BaseScore 计算字段融合基础分 source_weight × quality（保留 6 位小数）。
func BaseScore(sourceWeight, quality float64) float64 {
	return round6(clamp01(sourceWeight) * clamp01(quality))
}

// Decay 计算时间衰减因子：24 小时半衰期，未来时间按 1 处理。
func Decay(age time.Duration) float64 {
	if age <= 0 {
		return 1
	}
	return math.Exp2(-age.Seconds() / DecayWindow.Seconds())
}

// EffectiveScore 计算某字段观测在 reference 时刻的生效分 base × decay(reference - observedAt)。
func EffectiveScore(baseScore float64, observedAt, reference time.Time) float64 {
	if baseScore <= 0 || observedAt.IsZero() {
		return 0
	}
	return clamp01(baseScore * Decay(reference.Sub(observedAt)))
}

// ShouldReplace 判断新观测是否应替换/刷新当前字段绑定（FR-IDN-02）。
// 规则：生效分高者胜；分数相同（1e-9 容差）时较新观测胜；观测时间相同且基础分更高者胜；否则保留当前值。
func ShouldReplace(
	currentBase float64,
	currentObservedAt *time.Time,
	candidateBase float64,
	candidateObservedAt, reference time.Time,
) bool {
	if candidateBase <= 0 {
		return false
	}
	if currentObservedAt == nil || currentObservedAt.IsZero() {
		return true
	}
	currentScore := EffectiveScore(currentBase, *currentObservedAt, reference)
	candidateScore := EffectiveScore(candidateBase, candidateObservedAt, reference)
	if candidateScore > currentScore+1e-9 {
		return true
	}
	if currentScore > candidateScore+1e-9 {
		return false
	}
	if candidateObservedAt.After(*currentObservedAt) {
		return true
	}
	if candidateObservedAt.Before(*currentObservedAt) {
		return false
	}
	return candidateBase > currentBase+1e-9
}

func containsAnyToken(text string, tokens ...string) bool {
	for _, token := range tokens {
		if strings.Contains(text, token) {
			return true
		}
	}
	return false
}

func clamp01(value float64) float64 {
	if value < 0 || math.IsNaN(value) {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func round4(value float64) float64 {
	return math.Round(value*10000) / 10000
}

func round6(value float64) float64 {
	return math.Round(value*1000000) / 1000000
}
