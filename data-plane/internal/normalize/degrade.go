package normalize

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

// NormalizeDegraded 按数据源 DEGRADE 错误策略生成降级标准化事件（系统设计 §5.2）：
// 解析失败时仍尽量保留已解析字段/身份候选键，时间回落为接收时间，质量分按完整度为 0 计算，
// 并写入 ingest.degraded/ingest.error 标记；不携带原始报文或凭据。
func (n *Normalizer) NormalizeDegraded(
	raw ingest.RawEvent, cause error,
) (ingest.NormalizedEvent, error) {
	if strings.TrimSpace(raw.EventID) == "" {
		return ingest.NormalizedEvent{}, errors.New("normalize: degraded event requires event_id")
	}
	mapping, hasMapping := n.mappingFor(raw.SourceType)
	received := raw.ReceivedAt
	if received.IsZero() {
		received = n.now()
	}
	received = received.UTC()
	occurred := received
	source := strings.TrimSpace(raw.SourceID)
	keys := make([]ingest.DeviceKey, 0)
	fields := map[string]any{}

	if raw.SourceType != ingest.SourceTypeSyslog {
		record := map[string]any{}
		decoder := json.NewDecoder(bytes.NewReader(raw.Payload))
		decoder.UseNumber()
		if err := decoder.Decode(&record); err == nil && record != nil {
			mergeNestedFields(record)
			if hasMapping {
				applyFieldMapping(record, mapping.FieldMap)
			}
			var location *time.Location
			if hasMapping {
				location = mapping.location
			}
			if parsedTime, _, parseErr := parseEventTime(record, location); parseErr == nil {
				occurred = parsedTime.UTC()
			}
			if parsedSource, ok := parseSource(record); ok && parsedSource != "" {
				source = parsedSource
			}
			keys = buildDeviceKeys(map[string]string{
				"mac":              stringify(record["mac"]),
				"ip":               stringify(record["ip"]),
				"hostname":         stringify(record["hostname"]),
				"sysname":          stringify(record["sysname"]),
				"account":          stringify(record["account"]),
				"cert_fingerprint": stringify(record["cert_fingerprint"]),
			})
			for key, value := range record {
				if reservedField(key) {
					continue
				}
				fields[key] = value
			}
			if hasMapping {
				applyFieldNormalizations(fields, mapping)
			}
		}
	}
	if source == "" {
		source = strings.TrimSpace(raw.SourceType)
	}
	if source == "" {
		source = "unknown"
	}
	fields["ingest.degraded"] = true
	fields["ingest.error"] = degradeReason(cause)
	quality := n.quality(0, received, occurred, raw.SourceType)
	return ingest.NormalizedEvent{
		EventID:    raw.EventID,
		SourceID:   raw.SourceID,
		SourceType: raw.SourceType,
		Time:       occurred.UTC(),
		IngestTime: received.UTC(),
		TraceID:    raw.TraceID,
		Source:     source,
		DeviceKeys: keys,
		Fields:     fields,
		Quality:    quality,
	}, nil
}

func degradeReason(cause error) string {
	if cause == nil {
		return "normalize_failed"
	}
	message := strings.ToLower(cause.Error())
	switch {
	case strings.Contains(message, "invalid json"):
		return "invalid_json"
	case strings.Contains(message, "missing event time"):
		return "missing_event_time"
	case strings.Contains(message, "invalid time"), strings.Contains(message, "invalid timestamp"),
		strings.Contains(message, "invalid ts"), strings.Contains(message, "invalid event_time"):
		return "invalid_time"
	case strings.Contains(message, "syslog"):
		return "syslog_parse_failed"
	default:
		return "normalize_failed"
	}
}
