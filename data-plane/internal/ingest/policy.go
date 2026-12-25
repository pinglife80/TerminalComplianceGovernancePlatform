package ingest

// ErrorPolicy 是标准化解析失败时的数据源级错误策略（系统设计 §5.2）：
//   - BLOCK：进入死信队列并告警（默认）
//   - SKIP：丢弃该条事件并计数，不进入死信
//   - DEGRADE：生成降级标准化事件继续下游（质量分受控、标记 ingest.degraded）
type ErrorPolicy string

const (
	ErrorPolicyBlock   ErrorPolicy = "BLOCK"
	ErrorPolicySkip    ErrorPolicy = "SKIP"
	ErrorPolicyDegrade ErrorPolicy = "DEGRADE"
)

// ErrorPolicyResolver 按数据源 SourceID 解析错误策略；未知来源默认 BLOCK。
type ErrorPolicyResolver interface {
	PolicyFor(sourceID string) ErrorPolicy
}

// DegradingNormalizer 是支持降级标准化的标准化器扩展点（DEGRADE 策略）。
type DegradingNormalizer interface {
	NormalizeDegraded(raw RawEvent, cause error) (NormalizedEvent, error)
}
