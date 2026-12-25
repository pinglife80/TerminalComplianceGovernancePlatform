// Package normalize 将接入原始事件转换为标准化事件并计算质量分。
package normalize

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/syslog"
)

const defaultTimelinessWindow = time.Hour

const defaultSourceTrust = 0.6

// Normalizer 实现字段映射、时区归一、候选键提取与质量评分。
type Normalizer struct {
	Now              func() time.Time
	TimelinessWindow time.Duration
	SourceTrust      map[string]float64
	// Mappings 保存按源类型版本化的映射配置（支持热更新与回滚）；为空时使用内置默认映射。
	Mappings *Registry
}

func New() *Normalizer {
	return &Normalizer{
		Now:              time.Now,
		TimelinessWindow: defaultTimelinessWindow,
		SourceTrust: map[string]float64{
			ingest.SourceTypeSyslog:     0.9,
			ingest.SourceTypeHTTPPull:   0.8,
			ingest.SourceTypeHTTPPush:   0.8,
			ingest.SourceTypeDHCP:       0.9,
			ingest.SourceTypeDNS:        0.8,
			ingest.SourceTypeRADIUS:     0.8,
			ingest.SourceTypeSNMP:       0.85,
			ingest.SourceTypeFlow:       0.7,
			ingest.SourceTypeTACACS:     0.85,
			ingest.SourceTypePrometheus: 0.8,
			ingest.SourceTypeOTel:       0.8,
			ingest.SourceTypeInflux:     0.8,
			ingest.SourceTypeFluent:     0.8,
			ingest.SourceTypeBeats:      0.8,
		},
		Mappings: NewRegistry(),
	}
}

// Normalize 按来源类型分派到 Syslog 或 JSON 标准化路径，并应用当前生效的源类型映射版本。
func (n *Normalizer) Normalize(raw ingest.RawEvent) (ingest.NormalizedEvent, error) {
	mapping, hasMapping := n.mappingFor(raw.SourceType)
	if raw.SourceType == ingest.SourceTypeSyslog {
		return n.normalizeSyslog(raw, mapping, hasMapping)
	}
	return n.normalizeJSON(raw, mapping, hasMapping)
}

func (n *Normalizer) normalizeSyslog(raw ingest.RawEvent, mapping Mapping, hasMapping bool) (ingest.NormalizedEvent, error) {
	msg, err := syslog.ParseRFC5424(raw.Payload)
	if err != nil {
		return ingest.NormalizedEvent{}, err
	}
	occurred := msg.Timestamp
	hasTime := !msg.TimestampMissing && !occurred.IsZero()
	if !hasTime {
		occurred = raw.ReceivedAt
	}
	source, hasSource := syslogSource(msg)
	keys := deviceKeysFromSyslog(msg)
	fields := map[string]any{
		"facility": msg.Facility,
		"severity": msg.Severity,
		"message":  msg.Message,
	}
	if msg.AppName != "" {
		fields["app_name"] = msg.AppName
	}
	if msg.ProcID != "" {
		fields["proc_id"] = msg.ProcID
	}
	if msg.MsgID != "" {
		fields["msg_id"] = msg.MsgID
	}
	if len(msg.StructuredData) > 0 {
		fields["structured_data"] = msg.StructuredData
		ids := make([]string, 0, len(msg.StructuredData))
		for id := range msg.StructuredData {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			for name, value := range msg.StructuredData[id] {
				name = strings.TrimSpace(name)
				if name != "" && name != "event_id" && name != "eventid" {
					fields[name] = syslogFieldValue(name, value)
				}
			}
		}
	}
	if hasMapping {
		applyFieldMapping(fields, mapping.FieldMap)
		applyFieldNormalizations(fields, mapping)
	}
	completeness := completenessScore(hasTime, hasSource, hasStableKey(keys))
	return n.build(raw, occurred, source, keys, fields, completeness), nil
}

func (n *Normalizer) normalizeJSON(raw ingest.RawEvent, mapping Mapping, hasMapping bool) (ingest.NormalizedEvent, error) {
	record := map[string]any{}
	cefLEEF := false
	if IsCEFLEEF(raw.Payload) {
		parsed, err := ParseCEFLEEF(raw.Payload)
		if err != nil {
			return ingest.NormalizedEvent{}, err
		}
		record = parsed
		cefLEEF = true
	} else {
		decoder := json.NewDecoder(bytes.NewReader(raw.Payload))
		decoder.UseNumber()
		if err := decoder.Decode(&record); err != nil {
			return ingest.NormalizedEvent{}, fmt.Errorf("normalize: invalid json: %w", err)
		}
	}
	mergeNestedFields(record)
	if hasMapping {
		applyFieldMapping(record, mapping.FieldMap)
	}
	var location *time.Location
	if hasMapping {
		location = mapping.location
	}
	occurred, hasTime, err := parseEventTime(record, location)
	if err != nil {
		if cefLEEF && strings.Contains(err.Error(), "missing event time") {
			occurred, hasTime, err = raw.ReceivedAt, false, nil
		}
		if err != nil {
			return ingest.NormalizedEvent{}, err
		}
	}
	source, hasSource := parseSource(record)
	keys := buildDeviceKeys(map[string]string{
		"mac":              stringify(record["mac"]),
		"ip":               stringify(record["ip"]),
		"hostname":         stringify(record["hostname"]),
		"sysname":          stringify(record["sysname"]),
		"account":          stringify(record["account"]),
		"cert_fingerprint": stringify(record["cert_fingerprint"]),
	})
	fields := map[string]any{}
	for key, value := range record {
		if reservedField(key) {
			continue
		}
		fields[key] = value
	}
	if hasMapping {
		applyFieldNormalizations(fields, mapping)
	}
	completeness := completenessScore(hasTime, hasSource, hasStableKey(keys))
	return n.build(raw, occurred, source, keys, fields, completeness), nil
}

func syslogFieldValue(name, value string) any {
	switch name {
	case "device.authorized", "device.online", "device.trusted",
		"security.edr_installed", "security.av_installed":
		if parsed, err := strconv.ParseBool(value); err == nil {
			return parsed
		}
	case "event.bytes", "event.dst_port":
		if parsed, err := strconv.ParseFloat(value, 64); err == nil {
			return parsed
		}
	}
	return value
}

func syslogSource(msg syslog.Message) (string, bool) {
	source := msg.Hostname
	if msg.AppName != "" {
		if source != "" {
			source += "/"
		}
		source += msg.AppName
	}
	return source, source != ""
}

func deviceKeysFromSyslog(msg syslog.Message) []ingest.DeviceKey {
	values := map[string]string{}
	for _, params := range msg.StructuredData {
		for name, value := range params {
			switch strings.ToLower(strings.TrimSpace(name)) {
			case "mac", "macaddress":
				values["mac"] = value
			case "ip", "ipaddress", "srcip":
				values["ip"] = value
			case "hostname":
				values["hostname"] = value
			case "sysname", "sys_name":
				values["sysname"] = value
			case "account", "user", "username":
				values["account"] = value
			case "cert", "certfingerprint", "cert_fingerprint":
				values["cert_fingerprint"] = value
			}
		}
	}
	if values["hostname"] == "" {
		values["hostname"] = msg.Hostname
	}
	return buildDeviceKeys(values)
}

func buildDeviceKeys(values map[string]string) []ingest.DeviceKey {
	keys := make([]ingest.DeviceKey, 0, 5)
	if mac, ok := normalizeMAC(values["mac"]); ok {
		keyType, priority := "mac", 1
		if macLocallyAdministered(mac) {
			keyType, priority = "mac_randomized", 0
		}
		keys = append(keys, ingest.DeviceKey{Type: keyType, Value: mac, Priority: priority})
	}
	if cert := normalizeFingerprint(values["cert_fingerprint"]); cert != "" {
		keys = append(keys, ingest.DeviceKey{Type: "cert_fingerprint", Value: cert, Priority: 2})
	}
	if account := normalizeText(values["account"]); account != "" {
		keys = append(keys, ingest.DeviceKey{Type: "account", Value: account, Priority: 3})
	}
	ip, hasIP := normalizeIP(values["ip"])
	hostname := normalizeHostname(values["hostname"])
	switch {
	case hasIP && hostname != "":
		keys = append(keys, ingest.DeviceKey{Type: "ip_hostname", Value: ip + "|" + hostname, Priority: 4})
	case hostname != "":
		keys = append(keys, ingest.DeviceKey{Type: "hostname", Value: hostname, Priority: 0})
	}
	if sysname := normalizeHostname(values["sysname"]); sysname != "" {
		keys = append(keys, ingest.DeviceKey{Type: "sysname", Value: sysname, Priority: 5})
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Priority == keys[j].Priority {
			return keys[i].Type < keys[j].Type
		}
		return keys[i].Priority < keys[j].Priority
	})
	return keys
}

func mergeNestedFields(record map[string]any) {
	nested, ok := record["fields"].(map[string]any)
	if !ok {
		return
	}
	for key, value := range nested {
		if _, exists := record[key]; !exists {
			record[key] = value
		}
	}
}

func parseEventTime(record map[string]any, location *time.Location) (time.Time, bool, error) {
	for _, key := range []string{"time", "timestamp", "ts", "event_time"} {
		value, ok := record[key]
		if !ok {
			continue
		}
		if number, ok := value.(json.Number); ok {
			seconds, err := number.Int64()
			if err != nil {
				return time.Time{}, false, fmt.Errorf("normalize: invalid %s: %w", key, err)
			}
			return time.Unix(seconds, 0).UTC(), true, nil
		}
		text := strings.TrimSpace(stringify(value))
		if text == "" {
			continue
		}
		parsed, err := time.Parse(time.RFC3339Nano, text)
		if err == nil {
			return parsed.UTC(), true, nil
		}
		if location != nil {
			for _, layout := range []string{
				"2006-01-02 15:04:05.999999999", "2006-01-02 15:04:05",
				"2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05",
			} {
				if local, localErr := time.ParseInLocation(layout, text, location); localErr == nil {
					return local.UTC(), true, nil
				}
			}
		}
		return time.Time{}, false, fmt.Errorf("normalize: invalid %s: %w", key, err)
	}
	return time.Time{}, false, fmt.Errorf("normalize: missing event time")
}

func parseSource(record map[string]any) (string, bool) {
	for _, key := range []string{"source", "source_id", "host", "hostname"} {
		if source := normalizeText(stringify(record[key])); source != "" {
			return source, true
		}
	}
	return "", false
}

func (n *Normalizer) build(raw ingest.RawEvent, occurred time.Time, source string, keys []ingest.DeviceKey, fields map[string]any, completeness float64) ingest.NormalizedEvent {
	received := raw.ReceivedAt
	if received.IsZero() {
		received = n.now()
	}
	if source == "" {
		source = raw.SourceID
	}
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
		Quality:    n.quality(completeness, received, occurred, raw.SourceType),
	}
}

func (n *Normalizer) quality(completeness float64, received, occurred time.Time, sourceType string) ingest.Quality {
	timeliness := 1.0
	if occurred.Before(received) {
		window := n.TimelinessWindow
		if window <= 0 {
			window = defaultTimelinessWindow
		}
		age := received.Sub(occurred)
		if age >= window {
			timeliness = 0
		} else {
			timeliness = 1 - age.Seconds()/window.Seconds()
		}
	}
	trust := n.SourceTrust[sourceType]
	if trust <= 0 {
		trust = defaultSourceTrust
	}
	score := 0.5*completeness + 0.3*timeliness + 0.2*trust
	return ingest.Quality{
		Completeness: round3(completeness),
		Timeliness:   round3(timeliness),
		SourceTrust:  round3(trust),
		Score:        round3(score),
	}
}

func (n *Normalizer) now() time.Time {
	if n.Now != nil {
		return n.Now()
	}
	return time.Now()
}

func completenessScore(hasTime, hasSource, hasStableKey bool) float64 {
	score := 0.0
	if hasTime {
		score += 0.4
	}
	if hasSource {
		score += 0.2
	}
	if hasStableKey {
		score += 0.4
	}
	return score
}

func hasStableKey(keys []ingest.DeviceKey) bool {
	for _, key := range keys {
		if key.Priority > 0 {
			return true
		}
	}
	return false
}

func reservedField(key string) bool {
	switch strings.ToLower(key) {
	case "time", "timestamp", "ts", "event_time", "event_id", "eventid", "source", "source_id", "host",
		"hostname", "mac", "ip", "sysname", "account", "cert_fingerprint", "fields":
		return true
	default:
		return false
	}
}

func normalizeMAC(value string) (string, bool) {
	cleaned := strings.NewReplacer(":", "", "-", "", ".", "", " ", "").Replace(strings.ToLower(strings.TrimSpace(value)))
	if len(cleaned) != 12 {
		return "", false
	}
	decoded, err := hex.DecodeString(cleaned)
	if err != nil {
		return "", false
	}
	parts := make([]string, len(decoded))
	for index, octet := range decoded {
		parts[index] = fmt.Sprintf("%02x", octet)
	}
	return strings.Join(parts, ":"), true
}

func macLocallyAdministered(mac string) bool {
	first := strings.SplitN(mac, ":", 2)[0]
	octet, err := strconv.ParseUint(first, 16, 8)
	return err == nil && octet&0x02 != 0
}

func normalizeFingerprint(value string) string {
	return strings.NewReplacer(":", "", "-", "", " ", "").Replace(strings.ToLower(strings.TrimSpace(value)))
}

func normalizeText(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func normalizeHostname(value string) string {
	return strings.TrimSuffix(normalizeText(value), ".")
}

func normalizeIP(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}
	ip := net.ParseIP(value)
	if ip == nil {
		return "", false
	}
	return ip.String(), true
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

func round3(value float64) float64 {
	return math.Round(value*1000) / 1000
}
