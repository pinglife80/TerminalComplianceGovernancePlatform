package flow

import (
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func flowU16(value uint16) []byte {
	buffer := make([]byte, 2)
	binary.BigEndian.PutUint16(buffer, value)
	return buffer
}

func flowU32(value uint32) []byte {
	buffer := make([]byte, 4)
	binary.BigEndian.PutUint32(buffer, value)
	return buffer
}

func flowSet(setID uint16, content []byte) []byte {
	result := append(flowU16(setID), flowU16(uint16(4+len(content)))...)
	return append(result, content...)
}

func netFlowV5Record(src, dst, nextHop net.IP, srcPort, dstPort, input, output uint16,
	packets, octets, first, last uint32, flags, protocol, tos uint8,
	srcAS, dstAS uint16, srcMask, dstMask uint8) []byte {
	record := make([]byte, 48)
	copy(record[0:4], src.To4())
	copy(record[4:8], dst.To4())
	copy(record[8:12], nextHop.To4())
	binary.BigEndian.PutUint16(record[12:14], input)
	binary.BigEndian.PutUint16(record[14:16], output)
	binary.BigEndian.PutUint32(record[16:20], packets)
	binary.BigEndian.PutUint32(record[20:24], octets)
	binary.BigEndian.PutUint32(record[24:28], first)
	binary.BigEndian.PutUint32(record[28:32], last)
	binary.BigEndian.PutUint16(record[32:34], srcPort)
	binary.BigEndian.PutUint16(record[34:36], dstPort)
	record[37] = flags
	record[38] = protocol
	record[39] = tos
	binary.BigEndian.PutUint16(record[40:42], srcAS)
	binary.BigEndian.PutUint16(record[42:44], dstAS)
	record[44] = srcMask
	record[45] = dstMask
	return record
}

func netFlowV5Packet(records ...[]byte) []byte {
	packet := make([]byte, 24)
	binary.BigEndian.PutUint16(packet[0:2], 5)
	binary.BigEndian.PutUint16(packet[2:4], uint16(len(records)))
	binary.BigEndian.PutUint32(packet[4:8], 100000)
	binary.BigEndian.PutUint32(packet[8:12], 1766656800)
	binary.BigEndian.PutUint32(packet[12:16], 500000000)
	binary.BigEndian.PutUint32(packet[16:20], 77)
	packet[20] = 1
	packet[21] = 2
	binary.BigEndian.PutUint16(packet[22:24], 0x4010)
	for _, record := range records {
		packet = append(packet, record...)
	}
	return packet
}

func TestDecodeNetFlowV5_STD_ING_01(t *testing.T) {
	decoder := NewDecoder()
	first := netFlowV5Record(
		net.ParseIP("192.0.2.10"), net.ParseIP("192.0.2.20"), net.ParseIP("192.0.2.1"),
		12345, 443, 1, 2, 10, 1000, 90000, 95000, 0x12, 6, 0, 64512, 64513, 24, 24,
	)
	second := netFlowV5Record(
		net.ParseIP("192.0.2.11"), net.ParseIP("198.51.100.7"), net.ParseIP("192.0.2.1"),
		5353, 53, 3, 4, 2, 150, 96000, 97000, 0x00, 17, 0, 64512, 64513, 24, 16,
	)
	packet := netFlowV5Packet(first, second)
	records, err := decoder.Decode(packet, net.ParseIP("192.0.2.200"), time.Now())
	if err != nil {
		t.Fatalf("decode NetFlow v5: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("records=%d, want 2", len(records))
	}
	record := records[0]
	if record["flow.version"] != "v5" || record["flow.exporter_ip"] != "192.0.2.200" ||
		record["source"] != "192.0.2.200" || record["flow.sequence"] != uint64(77) ||
		record["flow.engine_type"] != uint64(1) || record["flow.engine_id"] != uint64(2) ||
		record["flow.sampling_interval"] != uint64(16) {
		t.Fatalf("unexpected v5 header fields: %+v", record)
	}
	if record["flow.src_ip"] != "192.0.2.10" || record["flow.dst_ip"] != "192.0.2.20" ||
		record["flow.next_hop"] != "192.0.2.1" || record["ip"] != "192.0.2.10" {
		t.Fatalf("unexpected v5 addresses: %+v", record)
	}
	if record["flow.src_port"] != uint64(12345) || record["flow.dst_port"] != uint64(443) ||
		record["flow.protocol"] != uint64(6) || record["flow.protocol_name"] != "TCP" ||
		record["flow.tcp_flags"] != uint64(0x12) || record["flow.tos"] != uint64(0) {
		t.Fatalf("unexpected v5 ports/protocol: %+v", record)
	}
	if record["flow.packets"] != uint64(10) || record["flow.octets"] != uint64(1000) ||
		record["flow.input"] != uint64(1) || record["flow.output"] != uint64(2) ||
		record["flow.src_as"] != uint64(64512) || record["flow.dst_as"] != uint64(64513) ||
		record["flow.src_mask"] != uint64(24) || record["flow.dst_mask"] != uint64(24) {
		t.Fatalf("unexpected v5 counters: %+v", record)
	}
	if record["time"] != "2025-12-25T10:00:00.5Z" ||
		record["flow.start_time"] != "2025-12-25T09:59:50.5Z" ||
		record["flow.end_time"] != "2025-12-25T09:59:55.5Z" ||
		record["flow.duration_ms"] != uint64(5000) {
		t.Fatalf("unexpected v5 times: %+v", record)
	}
	if records[1]["flow.protocol_name"] != "UDP" || records[1]["flow.dst_port"] != uint64(53) {
		t.Fatalf("unexpected second v5 record: %+v", records[1])
	}
}

func TestDecodeNetFlowV5RejectsInvalid_STD_ING_01(t *testing.T) {
	decoder := NewDecoder()
	valid := netFlowV5Packet(netFlowV5Record(
		net.ParseIP("192.0.2.10"), net.ParseIP("192.0.2.20"), net.ParseIP("192.0.2.1"),
		1, 2, 1, 2, 1, 1, 1, 1, 0, 6, 0, 1, 1, 24, 24,
	))
	if _, err := decoder.Decode(valid[:10], nil, time.Now()); err == nil {
		t.Fatal("short packet must be rejected")
	}
	badVersion := append([]byte(nil), valid...)
	binary.BigEndian.PutUint16(badVersion[0:2], 99)
	if _, err := decoder.Decode(badVersion, nil, time.Now()); err == nil {
		t.Fatal("unsupported version must be rejected")
	}
	truncated := append([]byte(nil), valid[:len(valid)-5]...)
	if _, err := decoder.Decode(truncated, nil, time.Now()); err == nil {
		t.Fatal("truncated v5 records must be rejected")
	}
	tooMany := append([]byte(nil), valid...)
	binary.BigEndian.PutUint16(tooMany[2:4], maxFlowRecords+1)
	if _, err := decoder.Decode(tooMany, nil, time.Now()); err == nil {
		t.Fatal("record count over limit must be rejected")
	}
}

func v9TemplateSet(templateID uint16, fields ...[3]uint32) []byte {
	content := append(flowU16(templateID), flowU16(uint16(len(fields)))...)
	for _, field := range fields {
		content = append(content, flowU16(uint16(field[0]))...)
		content = append(content, flowU16(uint16(field[1]))...)
	}
	return flowSet(0, content)
}

func v9Packet(count uint16, sysUptime, unixSecs, seq, sourceID uint32, sets ...[]byte) []byte {
	packet := make([]byte, 20)
	binary.BigEndian.PutUint16(packet[0:2], 9)
	binary.BigEndian.PutUint16(packet[2:4], count)
	binary.BigEndian.PutUint32(packet[4:8], sysUptime)
	binary.BigEndian.PutUint32(packet[8:12], unixSecs)
	binary.BigEndian.PutUint32(packet[12:16], seq)
	binary.BigEndian.PutUint32(packet[16:20], sourceID)
	for _, set := range sets {
		packet = append(packet, set...)
	}
	return packet
}

func TestDecodeNetFlowV9TemplatesAndData_STD_ING_01(t *testing.T) {
	decoder := NewDecoder()
	exporter := net.ParseIP("192.0.2.210")
	templateFields := [][3]uint32{
		{8, 4, 0}, {12, 4, 0}, {7, 2, 0}, {11, 2, 0}, {4, 1, 0},
		{1, 4, 0}, {2, 4, 0}, {22, 4, 0}, {21, 4, 0}, {56, 6, 0},
	}
	record := make([]byte, 0, 35)
	record = append(record, 192, 0, 2, 10)
	record = append(record, 198, 51, 100, 8)
	record = append(record, 0x30, 0x39)
	record = append(record, 0x01, 0xbb)
	record = append(record, 6)
	record = append(record, flowU32(500)...)
	record = append(record, flowU32(4)...)
	record = append(record, flowU32(90000)...)
	record = append(record, flowU32(91000)...)
	record = append(record, 0x00, 0x00, 0x5e, 0x00, 0x53, 0x01)
	dataSet := flowSet(256, record)
	combined := v9Packet(2, 100000, 1766656800, 11, 9, v9TemplateSet(256, templateFields...), dataSet)
	records, err := decoder.Decode(combined, exporter, time.Now())
	if err != nil {
		t.Fatalf("decode v9 template+data: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("records=%d, want 1", len(records))
	}
	decoded := records[0]
	if decoded["flow.version"] != "v9" || decoded["flow.source_id"] != uint64(9) ||
		decoded["flow.src_ip"] != "192.0.2.10" || decoded["flow.dst_ip"] != "198.51.100.8" ||
		decoded["flow.src_port"] != uint64(12345) || decoded["flow.dst_port"] != uint64(443) ||
		decoded["flow.protocol_name"] != "TCP" || decoded["flow.octets"] != uint64(500) ||
		decoded["flow.packets"] != uint64(4) || decoded["flow.source_mac"] != "00:00:5e:00:53:01" ||
		decoded["mac"] != "00:00:5e:00:53:01" {
		t.Fatalf("unexpected v9 record: %+v", decoded)
	}
	if decoded["flow.duration_ms"] != uint64(1000) {
		t.Fatalf("v9 duration=%v", decoded["flow.duration_ms"])
	}

	// 仅数据包复用模板缓存。
	records, err = decoder.Decode(v9Packet(1, 100000, 1766656805, 12, 9, dataSet), exporter, time.Now())
	if err != nil || len(records) != 1 {
		t.Fatalf("decode v9 data with cached template: records=%d err=%v", len(records), err)
	}
	// 其他导出器没有模板，必须拒绝。
	if _, err := decoder.Decode(v9Packet(1, 100000, 1766656805, 12, 9, dataSet), net.ParseIP("192.0.2.211"), time.Now()); err == nil {
		t.Fatal("unknown exporter must not reuse another exporter template")
	}
	// 模板撤销后无法解析数据。
	withdraw := v9Packet(1, 100000, 1766656810, 13, 9, flowSet(0, append(flowU16(256), flowU16(0)...)))
	if _, err := decoder.Decode(withdraw, exporter, time.Now()); err != nil {
		t.Fatalf("template withdrawal failed: %v", err)
	}
	if _, err := decoder.Decode(v9Packet(1, 100000, 1766656810, 13, 9, dataSet), exporter, time.Now()); err == nil {
		t.Fatal("data after template withdrawal must be rejected")
	}
}

func TestDecodeNetFlowV9TemplateExpiryAndErrors_STD_ING_01(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	decoder := NewDecoder()
	decoder.now = func() time.Time { return now }
	exporter := net.ParseIP("192.0.2.220")
	templateSet := v9TemplateSet(260, [3]uint32{8, 4, 0}, [3]uint32{12, 4, 0})
	record := append(append([]byte(nil), 192, 0, 2, 1), 192, 0, 2, 2)
	dataSet := flowSet(260, append(append([]byte(nil), record...), 0, 0))
	if _, err := decoder.Decode(v9Packet(2, 1000, 1766656800, 1, 1, templateSet), exporter, now); err != nil {
		t.Fatalf("load template: %v", err)
	}
	records, err := decoder.Decode(v9Packet(1, 1000, 1766656800, 2, 1, dataSet), exporter, now)
	if err != nil || len(records) != 1 || records[0]["flow.src_ip"] != "192.0.2.1" {
		t.Fatalf("decode with padding: records=%v err=%v", records, err)
	}
	now = now.Add(31 * time.Minute)
	if _, err := decoder.Decode(v9Packet(1, 1000, 1766656800, 3, 1, dataSet), exporter, now); err == nil {
		t.Fatal("expired template must be rejected")
	}
	if _, err := decoder.Decode(v9Packet(1, 1000, 1766656800, 4, 1, flowSet(999, record)), exporter, now); err == nil {
		t.Fatal("invalid v9 set id must be rejected")
	}
	badSetLength := v9Packet(1, 1000, 1766656800, 5, 1, []byte{0x01, 0x00, 0x00, 0x02})
	if _, err := decoder.Decode(badSetLength, exporter, now); err == nil {
		t.Fatal("set length < 4 must be rejected")
	}
	truncatedTemplate := v9Packet(1, 1000, 1766656800, 6, 1, flowSet(0, []byte{0x01, 0x00, 0x00, 0x01}))
	if _, err := decoder.Decode(truncatedTemplate, exporter, now); err == nil {
		t.Fatal("truncated template field must be rejected")
	}
}

func ipfixPacket(exportTime, sequence, domain uint32, sets ...[]byte) []byte {
	content := make([]byte, 0)
	for _, set := range sets {
		content = append(content, set...)
	}
	packet := make([]byte, 16)
	binary.BigEndian.PutUint16(packet[0:2], 10)
	binary.BigEndian.PutUint16(packet[2:4], uint16(16+len(content)))
	binary.BigEndian.PutUint32(packet[4:8], exportTime)
	binary.BigEndian.PutUint32(packet[8:12], sequence)
	binary.BigEndian.PutUint32(packet[12:16], domain)
	return append(packet, content...)
}

func TestDecodeIPFIXTemplatesAndVariableFields_STD_ING_01(t *testing.T) {
	decoder := NewDecoder()
	exporter := net.ParseIP("192.0.2.230")
	templateContent := append(flowU16(300), flowU16(3)...)
	templateContent = append(templateContent, flowU16(8)...)
	templateContent = append(templateContent, flowU16(4)...)
	templateContent = append(templateContent, flowU16(56)...)
	templateContent = append(templateContent, flowU16(6)...)
	templateContent = append(templateContent, flowU16(1)...)
	templateContent = append(templateContent, flowU16(0xFFFF)...)
	templateSet := flowSet(2, templateContent)
	record := make([]byte, 0)
	record = append(record, 192, 0, 2, 30)
	record = append(record, 0x00, 0x00, 0x5e, 0x00, 0x53, 0x02)
	record = append(record, 4, 0, 0, 0x03, 0xe8)
	dataSet := flowSet(300, record)
	packet := ipfixPacket(1766656800, 5, 9, templateSet, dataSet)
	records, err := decoder.Decode(packet, exporter, time.Now())
	if err != nil {
		t.Fatalf("decode IPFIX: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("records=%d, want 1", len(records))
	}
	decoded := records[0]
	if decoded["flow.version"] != "ipfix" || decoded["flow.observation_domain_id"] != uint64(9) ||
		decoded["flow.src_ip"] != "192.0.2.30" || decoded["flow.source_mac"] != "00:00:5e:00:53:02" ||
		decoded["flow.octets"] != uint64(1000) || decoded["time"] != "2025-12-25T10:00:00Z" {
		t.Fatalf("unexpected IPFIX record: %+v", decoded)
	}
	if _, err := decoder.Decode(ipfixPacket(1766656800, 6, 9, flowSet(2, append(flowU16(300), flowU16(0)...))), exporter, time.Now()); err != nil {
		t.Fatalf("IPFIX template withdrawal failed: %v", err)
	}
	if _, err := decoder.Decode(ipfixPacket(1766656800, 6, 9, dataSet), exporter, time.Now()); err == nil {
		t.Fatal("data after IPFIX template withdrawal must be rejected")
	}
	valid := ipfixPacket(1766656800, 7, 9, templateSet, dataSet)
	if _, err := decoder.Decode(valid[:12], exporter, time.Now()); err == nil {
		t.Fatal("truncated IPFIX header must be rejected")
	}
	badLength := append([]byte(nil), valid...)
	binary.BigEndian.PutUint16(badLength[2:4], uint16(len(badLength)+10))
	if _, err := decoder.Decode(badLength, exporter, time.Now()); err == nil {
		t.Fatal("IPFIX length beyond packet must be rejected")
	}
	truncatedField := append([]byte(nil), record[:5]...)
	if _, err := decoder.Decode(ipfixPacket(1766656800, 8, 9, templateSet, flowSet(300, truncatedField)), exporter, time.Now()); err == nil {
		t.Fatal("truncated IPFIX data field must be rejected")
	}
}
