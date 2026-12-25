// Package flow 解析 NetFlow v5/v9 与 IPFIX 流记录为可标准化 JSON 事件（FR-ING-01 原生接入）。
package flow

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"
)

const (
	versionNetFlowV5 = 5
	versionNetFlowV9 = 9
	versionIPFIX     = 10

	netFlowV5HeaderLength = 24
	netFlowV5RecordLength = 48
	netFlowV9HeaderLength = 20
	ipfixHeaderLength     = 16
	ipfixTemplateSetID    = 2
	ipfixOptionsSetID     = 3

	maxFlowRecords     = 4096
	maxTemplateFields  = 128
	maxFlowTemplates   = 4096
	defaultTemplateTTL = 30 * time.Minute
)

type fieldSpec struct {
	typeID     uint16
	length     uint16
	enterprise uint32
	variable   bool
}

type templateKey struct {
	exporter   string
	version    uint16
	domain     uint32
	templateID uint16
}

type templateEntry struct {
	fields    []fieldSpec
	updatedAt time.Time
}

// Decoder 解析流数据报文并维护按导出器/观察域隔离的 v9/IPFIX 模板缓存。
type Decoder struct {
	now      func() time.Time
	mu       sync.Mutex
	template map[templateKey]templateEntry
}

func NewDecoder() *Decoder {
	return &Decoder{
		now:      time.Now,
		template: make(map[templateKey]templateEntry),
	}
}

type flowMeta struct {
	version     uint16
	versionName string
	protocol    string
	exporter    string
	exportTime  time.Time
	sequence    uint32
	domain      uint32
	sysUptime   uint32
	extra       map[string]any
}

func (m flowMeta) newRecord() map[string]any {
	record := map[string]any{
		"time":             m.exportTime.UTC().Format(time.RFC3339Nano),
		"flow.version":     m.versionName,
		"flow.export_time": m.exportTime.UTC().Format(time.RFC3339Nano),
		"flow.sequence":    uint64(m.sequence),
	}
	if m.exporter != "" {
		record["flow.exporter_ip"] = m.exporter
		record["source"] = m.exporter
	}
	for key, value := range m.extra {
		record[key] = value
	}
	return record
}

// Decode 将单个流数据 UDP 报文解析为一条或多条流事件；畸形报文、未知模板与超限记录返回错误。
func (d *Decoder) Decode(packet []byte, remote net.IP, receivedAt time.Time) ([]map[string]any, error) {
	if len(packet) < 2 {
		return nil, errors.New("flow: packet too short")
	}
	exporter := ""
	if remote != nil && !remote.IsUnspecified() {
		exporter = remote.String()
	}
	if len(packet) >= 4 && binary.BigEndian.Uint16(packet[0:2]) == 0 &&
		binary.BigEndian.Uint32(packet[0:4]) == sflowVersion5 {
		return d.decodeSFlowV5(packet, exporter, receivedAt)
	}
	switch version := binary.BigEndian.Uint16(packet[0:2]); version {
	case versionNetFlowV5:
		return d.decodeV5(packet, exporter)
	case versionNetFlowV9:
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.decodeV9(packet, exporter)
	case versionIPFIX:
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.decodeIPFIX(packet, exporter)
	default:
		return nil, fmt.Errorf("flow: unsupported version %d", version)
	}
}

func (d *Decoder) decodeV5(packet []byte, exporter string) ([]map[string]any, error) {
	if len(packet) < netFlowV5HeaderLength {
		return nil, errors.New("flow: truncated NetFlow v5 header")
	}
	count := int(binary.BigEndian.Uint16(packet[2:4]))
	if count > maxFlowRecords {
		return nil, errors.New("flow: too many NetFlow v5 records")
	}
	if len(packet) < netFlowV5HeaderLength+count*netFlowV5RecordLength {
		return nil, errors.New("flow: truncated NetFlow v5 records")
	}
	sysUptime := binary.BigEndian.Uint32(packet[4:8])
	unixSecs := binary.BigEndian.Uint32(packet[8:12])
	unixNsecs := binary.BigEndian.Uint32(packet[12:16])
	sequence := binary.BigEndian.Uint32(packet[16:20])
	sampling := binary.BigEndian.Uint16(packet[22:24])
	exportTime := time.Unix(int64(unixSecs), int64(unixNsecs)).UTC()
	meta := flowMeta{
		version:     versionNetFlowV5,
		versionName: "v5",
		protocol:    "netflow-v5",
		exporter:    exporter,
		exportTime:  exportTime,
		sequence:    sequence,
		sysUptime:   sysUptime,
		extra: map[string]any{
			"flow.sys_uptime":        uint64(sysUptime),
			"flow.engine_type":       uint64(packet[20]),
			"flow.engine_id":         uint64(packet[21]),
			"flow.sampling_interval": uint64(sampling & 0x3FFF),
		},
	}
	records := make([]map[string]any, 0, count)
	for index := 0; index < count; index++ {
		offset := netFlowV5HeaderLength + index*netFlowV5RecordLength
		recordBytes := packet[offset : offset+netFlowV5RecordLength]
		record := meta.newRecord()
		applyFlowField(record, fieldSpec{typeID: 8, length: 4}, recordBytes[0:4], meta)
		applyFlowField(record, fieldSpec{typeID: 12, length: 4}, recordBytes[4:8], meta)
		applyFlowField(record, fieldSpec{typeID: 15, length: 4}, recordBytes[8:12], meta)
		applyFlowField(record, fieldSpec{typeID: 10, length: 2}, recordBytes[12:14], meta)
		applyFlowField(record, fieldSpec{typeID: 14, length: 2}, recordBytes[14:16], meta)
		applyFlowField(record, fieldSpec{typeID: 2, length: 4}, recordBytes[16:20], meta)
		applyFlowField(record, fieldSpec{typeID: 1, length: 4}, recordBytes[20:24], meta)
		applyFlowField(record, fieldSpec{typeID: 22, length: 4}, recordBytes[24:28], meta)
		applyFlowField(record, fieldSpec{typeID: 21, length: 4}, recordBytes[28:32], meta)
		applyFlowField(record, fieldSpec{typeID: 7, length: 2}, recordBytes[32:34], meta)
		applyFlowField(record, fieldSpec{typeID: 11, length: 2}, recordBytes[34:36], meta)
		applyFlowField(record, fieldSpec{typeID: 6, length: 1}, recordBytes[37:38], meta)
		applyFlowField(record, fieldSpec{typeID: 4, length: 1}, recordBytes[38:39], meta)
		applyFlowField(record, fieldSpec{typeID: 5, length: 1}, recordBytes[39:40], meta)
		applyFlowField(record, fieldSpec{typeID: 16, length: 2}, recordBytes[40:42], meta)
		applyFlowField(record, fieldSpec{typeID: 17, length: 2}, recordBytes[42:44], meta)
		applyFlowField(record, fieldSpec{typeID: 9, length: 1}, recordBytes[44:45], meta)
		applyFlowField(record, fieldSpec{typeID: 13, length: 1}, recordBytes[45:46], meta)
		finalizeFlowRecord(record, meta)
		records = append(records, record)
	}
	return records, nil
}

func (d *Decoder) decodeV9(packet []byte, exporter string) ([]map[string]any, error) {
	if len(packet) < netFlowV9HeaderLength {
		return nil, errors.New("flow: truncated NetFlow v9 header")
	}
	sysUptime := binary.BigEndian.Uint32(packet[4:8])
	unixSecs := binary.BigEndian.Uint32(packet[8:12])
	sequence := binary.BigEndian.Uint32(packet[12:16])
	domain := binary.BigEndian.Uint32(packet[16:20])
	exportTime := time.Unix(int64(unixSecs), 0).UTC()
	meta := flowMeta{
		version:     versionNetFlowV9,
		versionName: "v9",
		protocol:    "netflow-v9",
		exporter:    exporter,
		exportTime:  exportTime,
		sequence:    sequence,
		domain:      domain,
		sysUptime:   sysUptime,
		extra: map[string]any{
			"flow.sys_uptime": uint64(sysUptime),
			"flow.source_id":  uint64(domain),
		},
	}
	return d.decodeSets(packet, netFlowV9HeaderLength, len(packet), meta, versionNetFlowV9)
}

func (d *Decoder) decodeIPFIX(packet []byte, exporter string) ([]map[string]any, error) {
	if len(packet) < ipfixHeaderLength {
		return nil, errors.New("flow: truncated IPFIX header")
	}
	length := int(binary.BigEndian.Uint16(packet[2:4]))
	if length < ipfixHeaderLength || length > len(packet) {
		return nil, errors.New("flow: invalid IPFIX message length")
	}
	exportSecs := binary.BigEndian.Uint32(packet[4:8])
	sequence := binary.BigEndian.Uint32(packet[8:12])
	domain := binary.BigEndian.Uint32(packet[12:16])
	exportTime := time.Unix(int64(exportSecs), 0).UTC()
	meta := flowMeta{
		version:     versionIPFIX,
		versionName: "ipfix",
		protocol:    "ipfix",
		exporter:    exporter,
		exportTime:  exportTime,
		sequence:    sequence,
		domain:      domain,
		extra: map[string]any{
			"flow.observation_domain_id": uint64(domain),
		},
	}
	return d.decodeSets(packet[:length], ipfixHeaderLength, length, meta, versionIPFIX)
}

func (d *Decoder) decodeSets(
	packet []byte, start, end int, meta flowMeta, version uint16,
) ([]map[string]any, error) {
	records := make([]map[string]any, 0)
	offset := start
	for offset < end {
		if offset+4 > end {
			return nil, errors.New("flow: truncated set header")
		}
		setID := binary.BigEndian.Uint16(packet[offset : offset+2])
		setLength := int(binary.BigEndian.Uint16(packet[offset+2 : offset+4]))
		if setLength < 4 || offset+setLength > end {
			return nil, errors.New("flow: invalid set length")
		}
		setStart := offset + 4
		setEnd := offset + setLength
		offset = setEnd
		switch {
		case (version == versionNetFlowV9 && setID == 0) || (version == versionIPFIX && setID == ipfixTemplateSetID):
			if err := d.parseTemplates(packet, setStart, setEnd, meta, version); err != nil {
				return nil, err
			}
		case (version == versionNetFlowV9 && setID == 1) || (version == versionIPFIX && setID == ipfixOptionsSetID):
			// 选项模板与选项数据不进入流事件范围，跳过。
		case setID >= 256:
			data, err := d.parseDataSet(packet, setStart, setEnd, meta, version, setID)
			if err != nil {
				return nil, err
			}
			for _, item := range data {
				if len(records) >= maxFlowRecords {
					return nil, errors.New("flow: too many records in packet")
				}
				records = append(records, item)
			}
		default:
			return nil, fmt.Errorf("flow: invalid set id %d", setID)
		}
	}
	return records, nil
}

func (d *Decoder) parseTemplates(packet []byte, start, end int, meta flowMeta, version uint16) error {
	offset := start
	for offset < end {
		if offset+4 > end {
			return errors.New("flow: truncated template header")
		}
		templateID := binary.BigEndian.Uint16(packet[offset : offset+2])
		fieldCount := int(binary.BigEndian.Uint16(packet[offset+2 : offset+4]))
		offset += 4
		if templateID < 256 {
			return errors.New("flow: template id must be >= 256")
		}
		key := templateKey{exporter: meta.exporter, version: version, domain: meta.domain, templateID: templateID}
		if fieldCount == 0 {
			delete(d.template, key)
			continue
		}
		if fieldCount > maxTemplateFields {
			return errors.New("flow: too many template fields")
		}
		fields := make([]fieldSpec, 0, fieldCount)
		for index := 0; index < fieldCount; index++ {
			if offset+4 > end {
				return errors.New("flow: truncated template field")
			}
			typeID := binary.BigEndian.Uint16(packet[offset : offset+2])
			fieldLength := binary.BigEndian.Uint16(packet[offset+2 : offset+4])
			offset += 4
			var enterprise uint32
			if version == versionIPFIX && typeID&0x8000 != 0 {
				if offset+4 > end {
					return errors.New("flow: truncated enterprise template field")
				}
				enterprise = binary.BigEndian.Uint32(packet[offset : offset+4])
				offset += 4
				typeID &= 0x7FFF
			}
			fields = append(fields, fieldSpec{
				typeID: typeID, length: fieldLength, enterprise: enterprise,
				variable: fieldLength == 0xFFFF,
			})
		}
		d.pruneTemplates()
		if len(d.template) >= maxFlowTemplates {
			return errors.New("flow: template table full")
		}
		d.template[key] = templateEntry{fields: fields, updatedAt: d.now()}
	}
	return nil
}

func (d *Decoder) pruneTemplates() {
	now := d.now()
	for key, entry := range d.template {
		if now.Sub(entry.updatedAt) > defaultTemplateTTL {
			delete(d.template, key)
		}
	}
}

func (d *Decoder) parseDataSet(
	packet []byte, start, end int, meta flowMeta, version uint16, templateID uint16,
) ([]map[string]any, error) {
	key := templateKey{exporter: meta.exporter, version: version, domain: meta.domain, templateID: templateID}
	entry, ok := d.template[key]
	if !ok {
		return nil, fmt.Errorf("flow: missing template %d", templateID)
	}
	if len(entry.fields) == 0 {
		return nil, nil
	}
	now := d.now()
	if now.Sub(entry.updatedAt) > defaultTemplateTTL {
		delete(d.template, key)
		return nil, fmt.Errorf("flow: template %d expired", templateID)
	}
	fixedSize := 0
	minSize := 0
	hasVariable := false
	for _, field := range entry.fields {
		if field.variable {
			hasVariable = true
			minSize++
			continue
		}
		fixedSize += int(field.length)
		minSize += int(field.length)
	}
	recordSize := fixedSize
	if hasVariable {
		recordSize = -1
	}
	records := make([]map[string]any, 0)
	offset := start
	for offset < end {
		remaining := end - offset
		if recordSize > 0 {
			if remaining < recordSize {
				if allZero(packet[offset:end]) {
					break
				}
				return nil, errors.New("flow: truncated data record")
			}
		} else if remaining < minSize {
			if allZero(packet[offset:end]) {
				break
			}
			return nil, errors.New("flow: truncated variable data record")
		}
		if len(records) >= maxFlowRecords {
			return nil, errors.New("flow: too many records in data set")
		}
		record := meta.newRecord()
		recordStart := offset
		for _, field := range entry.fields {
			length := int(field.length)
			if field.variable {
				if offset >= end {
					return nil, errors.New("flow: truncated variable field length")
				}
				first := int(packet[offset])
				offset++
				if first == 255 {
					if offset+2 > end {
						return nil, errors.New("flow: truncated long variable field length")
					}
					length = int(binary.BigEndian.Uint16(packet[offset : offset+2]))
					offset += 2
				} else {
					length = first
				}
			}
			if length < 0 || offset+length > end {
				return nil, errors.New("flow: data field exceeds set")
			}
			valueBytes := packet[offset : offset+length]
			offset += length
			applyFlowField(record, field, valueBytes, meta)
		}
		if offset == recordStart {
			return nil, errors.New("flow: zero-length data record")
		}
		finalizeFlowRecord(record, meta)
		records = append(records, record)
	}
	return records, nil
}

func applyFlowField(record map[string]any, field fieldSpec, data []byte, meta flowMeta) {
	name := flowFieldName(field.typeID)
	if field.enterprise != 0 {
		record[fmt.Sprintf("flow.enterprise_%d_%d", field.enterprise, field.typeID)] = decodeFlowValue(field.typeID, field.enterprise, data)
		return
	}
	value := decodeFlowValue(field.typeID, 0, data)
	switch field.typeID {
	case 8, 12, 15, 27, 28:
		if text, ok := value.(string); ok {
			record["flow."+name] = text
			if field.typeID == 8 || field.typeID == 27 {
				if _, exists := record["ip"]; !exists {
					record["ip"] = text
				}
			}
			return
		}
	case 56:
		if text, ok := value.(string); ok {
			record["flow.source_mac"] = text
			if _, exists := record["mac"]; !exists {
				record["mac"] = text
			}
			return
		}
	case 57:
		if text, ok := value.(string); ok {
			record["flow.destination_mac"] = text
			return
		}
	case 150, 151:
		if number, ok := value.(uint64); ok {
			record["flow."+name] = time.Unix(int64(number), 0).UTC().Format(time.RFC3339Nano)
			return
		}
	case 152, 153:
		if number, ok := value.(uint64); ok {
			record["flow."+name] = time.UnixMilli(int64(number)).UTC().Format(time.RFC3339Nano)
			return
		}
	case 4:
		if number, ok := value.(uint64); ok {
			record["flow.protocol"] = number
			record["flow.protocol_name"] = protocolName(number)
			return
		}
	}
	record["flow."+name] = value
	_ = meta
}

func decodeFlowValue(typeID uint16, enterprise uint32, data []byte) any {
	if enterprise != 0 {
		return decodeUnsignedOrHex(data)
	}
	switch typeID {
	case 8, 12, 15:
		if len(data) == 4 {
			return net.IP(data).String()
		}
		return "0x" + hex.EncodeToString(data)
	case 27, 28:
		if len(data) == 16 {
			return net.IP(data).String()
		}
		return "0x" + hex.EncodeToString(data)
	case 56, 57:
		if len(data) == 6 {
			return net.HardwareAddr(data).String()
		}
		return "0x" + hex.EncodeToString(data)
	default:
		return decodeUnsignedOrHex(data)
	}
}

func decodeUnsignedOrHex(data []byte) any {
	if len(data) == 0 {
		return uint64(0)
	}
	if len(data) <= 8 {
		var value uint64
		for _, item := range data {
			value = (value << 8) | uint64(item)
		}
		return value
	}
	if len(data) > 256 {
		data = data[:256]
	}
	return "0x" + hex.EncodeToString(data)
}

func flowFieldName(typeID uint16) string {
	switch typeID {
	case 1:
		return "octets"
	case 2:
		return "packets"
	case 4:
		return "protocol"
	case 5:
		return "tos"
	case 6:
		return "tcp_flags"
	case 7:
		return "src_port"
	case 8:
		return "src_ip"
	case 9:
		return "src_mask"
	case 10:
		return "input"
	case 11:
		return "dst_port"
	case 12:
		return "dst_ip"
	case 13:
		return "dst_mask"
	case 14:
		return "output"
	case 15:
		return "next_hop"
	case 16:
		return "src_as"
	case 17:
		return "dst_as"
	case 21:
		return "end_ticks"
	case 22:
		return "start_ticks"
	case 23:
		return "out_octets"
	case 24:
		return "out_packets"
	case 27:
		return "src_ip"
	case 28:
		return "dst_ip"
	case 29:
		return "src_mask"
	case 30:
		return "dst_mask"
	case 31:
		return "flow_label"
	case 32:
		return "icmp_type"
	case 56:
		return "source_mac"
	case 57:
		return "destination_mac"
	case 58:
		return "vlan"
	case 59:
		return "post_vlan"
	case 60:
		return "ip_version"
	case 61:
		return "direction"
	case 150, 152:
		return "start_time"
	case 151, 153:
		return "end_time"
	default:
		return "field_" + strconv.Itoa(int(typeID))
	}
}

func protocolName(value uint64) string {
	switch value {
	case 1:
		return "ICMP"
	case 6:
		return "TCP"
	case 17:
		return "UDP"
	case 47:
		return "GRE"
	case 50:
		return "ESP"
	case 51:
		return "AH"
	case 58:
		return "ICMPv6"
	case 132:
		return "SCTP"
	default:
		return "PROTO_" + strconv.FormatUint(value, 10)
	}
}

func finalizeFlowRecord(record map[string]any, meta flowMeta) {
	if meta.sysUptime > 0 {
		startup := meta.exportTime.Add(-time.Duration(meta.sysUptime) * time.Millisecond)
		if ticks, ok := record["flow.start_ticks"].(uint64); ok {
			record["flow.start_time"] = startup.Add(time.Duration(ticks) * time.Millisecond).UTC().Format(time.RFC3339Nano)
		}
		if ticks, ok := record["flow.end_ticks"].(uint64); ok {
			record["flow.end_time"] = startup.Add(time.Duration(ticks) * time.Millisecond).UTC().Format(time.RFC3339Nano)
		}
	}
	startText, hasStart := record["flow.start_time"].(string)
	endText, hasEnd := record["flow.end_time"].(string)
	if hasStart && hasEnd {
		start, startErr := time.Parse(time.RFC3339Nano, startText)
		end, endErr := time.Parse(time.RFC3339Nano, endText)
		if startErr == nil && endErr == nil && !end.Before(start) {
			record["flow.duration_ms"] = uint64(end.Sub(start) / time.Millisecond)
		}
	}
}

func allZero(data []byte) bool {
	for _, item := range data {
		if item != 0 {
			return false
		}
	}
	return true
}
