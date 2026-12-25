package detection

import (
	"math"
	"time"
)

const (
	// DefaultRiskWindow 是风险累计评估窗口（系统设计 §5.4）。同一窗口内按规则权重
	// 与置信度累计风险分，同规则只取窗口内最高贡献，避免重复命中无限放大。
	DefaultRiskWindow = 5 * time.Minute
)

// RiskRecord 是风险累计窗口内的一条历史记录或待评估候选记录。
type RiskRecord struct {
	RuleID       string
	RiskLevel    RiskLevel
	Contribution float64
	EvaluatedAt  time.Time
}

// RiskWeight 返回规则风险等级对应的累计权重（系统设计 §5.4）。
func RiskWeight(level RiskLevel) float64 {
	switch level {
	case RiskCritical:
		return 5
	case RiskHigh:
		return 3
	case RiskMedium:
		return 2
	default:
		return 1
	}
}

// NormalizeConfidence 归一化置信度：缺失或非法值按 1 处理，上限 1。
func NormalizeConfidence(value float64) float64 {
	if math.IsNaN(value) || value <= 0 {
		return 1
	}
	if value > 1 {
		return 1
	}
	return value
}

// RiskContribution 计算单条结果的累计贡献：风险权重 × 置信度。
func RiskContribution(level RiskLevel, confidence float64) float64 {
	return RiskWeight(level) * NormalizeConfidence(confidence)
}

// RiskLevelForScore 将累计风险分映射为等级：CRITICAL ≥10、HIGH ≥6、MEDIUM ≥3。
func RiskLevelForScore(score float64) RiskLevel {
	switch {
	case score >= 10:
		return RiskCritical
	case score >= 6:
		return RiskHigh
	case score >= 3:
		return RiskMedium
	default:
		return RiskLow
	}
}

func riskRank(level RiskLevel) int {
	switch level {
	case RiskCritical:
		return 4
	case RiskHigh:
		return 3
	case RiskMedium:
		return 2
	case RiskLow:
		return 1
	default:
		return 0
	}
}

// RaiseRiskLevel 取规则基础风险与累计阈值风险的较高者，累计只升级不降级。
func RaiseRiskLevel(base, accumulated RiskLevel) RiskLevel {
	if riskRank(accumulated) > riskRank(base) {
		return accumulated
	}
	return base
}

// AccumulateRisk 在窗口内累计风险：过滤候选评估时间之前或窗口之外的历史记录，
// 同规则仅保留最大贡献，最后输出风险分与累计后风险等级。
func AccumulateRisk(history []RiskRecord, candidate RiskRecord, window time.Duration) (float64, RiskLevel) {
	if window <= 0 {
		window = DefaultRiskWindow
	}
	contribution := candidate.Contribution
	if contribution <= 0 {
		contribution = RiskContribution(candidate.RiskLevel, 1)
	}
	from := candidate.EvaluatedAt.Add(-window)
	perRule := make(map[string]float64, len(history)+1)
	for _, record := range history {
		if record.RuleID == "" || record.EvaluatedAt.Before(from) || record.EvaluatedAt.After(candidate.EvaluatedAt) {
			continue
		}
		value := record.Contribution
		if value <= 0 {
			value = RiskContribution(record.RiskLevel, 1)
		}
		if value > perRule[record.RuleID] {
			perRule[record.RuleID] = value
		}
	}
	if candidate.RuleID != "" && contribution > perRule[candidate.RuleID] {
		perRule[candidate.RuleID] = contribution
	}
	score := 0.0
	for _, value := range perRule {
		score += value
	}
	score = math.Round(score*10000) / 10000
	return score, RaiseRiskLevel(candidate.RiskLevel, RiskLevelForScore(score))
}

func riskRecordFor(result Result) RiskRecord {
	contribution := result.riskContribution
	if contribution <= 0 {
		contribution = RiskContribution(result.RiskLevel, result.Confidence)
	}
	return RiskRecord{
		RuleID:       result.RuleID,
		RiskLevel:    result.RiskLevel,
		Contribution: contribution,
		EvaluatedAt:  result.EvaluatedAt,
	}
}

// enrichRisk 按窗口历史计算累计风险，并记录本次基础贡献供后续窗口复用。
func enrichRisk(result *Result, history []RiskRecord, window time.Duration) {
	if result.Verdict != VerdictFail {
		return
	}
	candidate := RiskRecord{
		RuleID:       result.RuleID,
		RiskLevel:    result.RiskLevel,
		Contribution: RiskContribution(result.RiskLevel, result.Confidence),
		EvaluatedAt:  result.EvaluatedAt,
	}
	score, level := AccumulateRisk(history, candidate, window)
	result.RiskScore = score
	result.RiskLevel = level
	result.riskContribution = candidate.Contribution
}
