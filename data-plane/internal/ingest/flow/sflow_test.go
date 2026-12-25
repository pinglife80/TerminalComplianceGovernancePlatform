package flow

import (
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func sflowU32(value uint32) []byte {
	buffer := make([]byte, 4)
	binary.BigEndian.PutUint32(buffer, value)
	return buffer
}

func sflowOpaque(data []byte) []byte {
	result := append(sflowU32(uint32(len(data))), data...)
	if pad := (4 - (len(data) % 4)) % 4; pad > 0 {
		result = append(result, make([]byte, pad)...)
	}
	return result
}

func sflowRecord(dataFormat uint32, data []byte) []byte {
	result := append(sflowU32(dataFormat), sflowU32(uint32(len(data)))...)
	result = append(result, data...)
	if pad := (4 - (len(data) % 4)) % 4; pad > 0 {
		result = append(result, make([]byte, pad)...)
	}
	return result
}

func sflowPacket(sequence, sampleCount uint32, samples ...[]byte) []byte {
	packet := make([]byte, 0)
	packet = append(packet, sflowU32(5)...)
	packet = append(packet, sflowU32(1)...)
	packet = append(packet, []byte{192, 0, 2, 250}...)
	packet = append(packet, sflowU32(0)...)
	packet = append(packet, sflowU32(sequence)...)
	packet = append(packet, sflowU32(5000)...)
	packet = append(packet, sflowU32(sampleCount)...)
	for _, sample := range samples {
		packet = append(packet, sample...)
	}
	return packet
}

func sflowSample(format uint32, data []byte) []byte {
	packet := append(sflowU32(format), sflowU32(uint32(len(data)))...)
	packet = append(packet, data...)
	if pad := (4 - (len(data) % 4)) % 4; pad > 0 {
		packet = append(packet, make([]byte, pad)...)
	}
	return packet
}

func sampledEthernetIPv4TCP() []byte {
	ethernet := []byte{
		0x00, 0x11, 0x22, 0x33, 0x44, 0x55,
		0x00, 0x00, 0x5e, 0x00, 0x53, 0x01,
		0x08, 0x00,
	}
	ipv4 := make([]byte, 20)
	ipv4[0] = 0x45
	ipv4[1] = 0x00
	binary.BigEndian.PutUint16(ipv4[2:4], 60)
	ipv4[8] = 64
	ipv4[9] = 6
	copy(ipv4[12:16], []byte{192, 0, 2, 10})
	copy(ipv4[16:20], []byte{198, 51, 100, 8})
	tcp := make([]byte, 20)
	binary.BigEndian.PutUint16(tcp[0:2], 12345)
	binary.BigEndian.PutUint16(tcp[2:4], 443)
	tcp[12] = 0x50
	tcp[13] = 0x12
	header := make([]byte, 0)
	header = append(header, ethernet...)
	header = append(header, ipv4...)
	header = append(header, tcp...)
	return header
}

func TestDecodeSFlowV5FlowSample_STD_ING_01(t *testing.T) {
	decoder := NewDecoder()
	sample := make([]byte, 0)
	sample = append(sample, sflowU32(1)...)    // sequence
	sample = append(sample, sflowU32(1)...)    // source_id type 0, index 1
	sample = append(sample, sflowU32(100)...)  // sampling rate
	sample = append(sample, sflowU32(1000)...) // sample pool
	sample = append(sample, sflowU32(0)...)    // drops
	sample = append(sample, sflowU32(2)...)    // input (format 0, value 2)
	sample = append(sample, sflowU32(3)...)    // output (format 0, value 3)
	sample = append(sample, sflowU32(3)...)    // record count
	rawHeader := make([]byte, 0)
	rawHeader = append(rawHeader, sflowU32(1)...)  // ethernet
	rawHeader = append(rawHeader, sflowU32(64)...) // frame_length
	rawHeader = append(rawHeader, sflowU32(4)...)  // stripped
	rawHeader = append(rawHeader, sflowOpaque(sampledEthernetIPv4TCP())...)
	sample = append(sample, sflowRecord(1, rawHeader)...)
	sample = append(sample, sflowRecord(2, append(
		append(append(sflowU32(10), sflowU32(1)...), sflowU32(20)...), sflowU32(2)...,
	))...)
	router := make([]byte, 0)
	router = append(router, sflowU32(1)...)
	router = append(router, []byte{192, 0, 2, 1}...)
	router = append(router, sflowU32(24)...)
	router = append(router, sflowU32(16)...)
	sample = append(sample, sflowRecord(3, router)...)
	packet := sflowPacket(100, 1, sflowSample(sflowFormatFlowSample, sample))
	received := time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC)
	records, err := decoder.Decode(packet, net.ParseIP("192.0.2.200"), received)
	if err != nil {
		t.Fatalf("decode sFlow: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("records=%d, want 1", len(records))
	}
	record := records[0]
	if record["flow.version"] != "sflow5" || record["flow.exporter_ip"] != "192.0.2.250" ||
		record["source"] != "192.0.2.250" || record["flow.sequence"] != uint64(100) ||
		record["flow.sflow.agent_ip"] != "192.0.2.250" ||
		record["flow.sflow.sampling_rate"] != uint64(100) ||
		record["flow.sflow.sample_pool"] != uint64(1000) ||
		record["flow.sflow.sample_sequence"] != uint64(1) ||
		record["flow.sflow.source_id_index"] != uint64(1) ||
		record["flow.input"] != uint64(2) || record["flow.output"] != uint64(3) {
		t.Fatalf("unexpected sFlow sample fields: %+v", record)
	}
	if record["flow.header_protocol"] != uint64(1) || record["flow.frame_length"] != uint64(64) ||
		record["flow.stripped_bytes"] != uint64(4) ||
		record["flow.src_mac"] != "00:00:5e:00:53:01" ||
		record["flow.dst_mac"] != "00:11:22:33:44:55" ||
		record["mac"] != "00:00:5e:00:53:01" {
		t.Fatalf("unexpected sampled header metadata: %+v", record)
	}
	if record["flow.ip_version"] != uint64(4) || record["flow.src_ip"] != "192.0.2.10" ||
		record["flow.dst_ip"] != "198.51.100.8" || record["ip"] != "192.0.2.10" ||
		record["flow.protocol"] != uint64(6) || record["flow.protocol_name"] != "TCP" ||
		record["flow.ttl"] != uint64(64) || record["flow.tos"] != uint64(0) ||
		record["flow.src_port"] != uint64(12345) || record["flow.dst_port"] != uint64(443) ||
		record["flow.tcp_flags"] != uint64(0x12) {
		t.Fatalf("unexpected sampled IPv4/TCP fields: %+v", record)
	}
	if record["flow.src_vlan"] != uint64(10) || record["flow.src_priority"] != uint64(1) ||
		record["flow.dst_vlan"] != uint64(20) || record["flow.dst_priority"] != uint64(2) ||
		record["flow.next_hop"] != "192.0.2.1" || record["flow.src_mask"] != uint64(24) ||
		record["flow.dst_mask"] != uint64(16) {
		t.Fatalf("unexpected sFlow extensions: %+v", record)
	}
	if record["time"] != "2026-12-25T08:00:00Z" {
		t.Fatalf("time=%v", record["time"])
	}
}

func sampledVLANIPv6UDP() []byte {
	ethernet := []byte{
		0x00, 0x11, 0x22, 0x33, 0x44, 0x66,
		0x00, 0x00, 0x5e, 0x00, 0x53, 0x02,
		0x81, 0x00, 0x00, 0x64, 0x86, 0xdd,
	}
	ipv6 := make([]byte, 40)
	ipv6[0] = 0x60
	ipv6[1] = 0x20
	ipv6[6] = 17
	ipv6[7] = 63
	copy(ipv6[8:24], net.ParseIP("2001:db8::1").To16())
	copy(ipv6[24:40], net.ParseIP("2001:db8::2").To16())
	udp := make([]byte, 8)
	binary.BigEndian.PutUint16(udp[0:2], 5353)
	binary.BigEndian.PutUint16(udp[2:4], 53)
	header := make([]byte, 0)
	header = append(header, ethernet...)
	header = append(header, ipv6...)
	header = append(header, udp...)
	return header
}

func TestDecodeSFlowV5VLANIPv6AndCounterSample_STD_ING_01(t *testing.T) {
	decoder := NewDecoder()
	sample := make([]byte, 0)
	sample = append(sample, sflowU32(2)...)
	sample = append(sample, sflowU32(1|(2<<24))...)
	sample = append(sample, sflowU32(50)...)
	sample = append(sample, sflowU32(100)...)
	sample = append(sample, sflowU32(0)...)
	sample = append(sample, sflowU32(1|(1<<30))...)
	sample = append(sample, sflowU32(2|(1<<30))...)
	sample = append(sample, sflowU32(1)...)
	rawHeader := make([]byte, 0)
	rawHeader = append(rawHeader, sflowU32(1)...)
	rawHeader = append(rawHeader, sflowU32(90)...)
	rawHeader = append(rawHeader, sflowU32(0)...)
	rawHeader = append(rawHeader, sflowOpaque(sampledVLANIPv6UDP())...)
	sample = append(sample, sflowRecord(1, rawHeader)...)
	counterSample := sflowSample(sflowFormatCounter, make([]byte, 16))
	packet := sflowPacket(101, 2, counterSample, sflowSample(sflowFormatFlowSample, sample))
	records, err := decoder.Decode(packet, net.ParseIP("192.0.2.200"), time.Now())
	if err != nil {
		t.Fatalf("decode sFlow with counter sample: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("records=%d, want 1", len(records))
	}
	record := records[0]
	if record["flow.vlan"] != uint64(100) || record["flow.ip_version"] != uint64(6) ||
		record["flow.src_ip"] != "2001:db8::1" || record["flow.dst_ip"] != "2001:db8::2" ||
		record["flow.protocol"] != uint64(17) || record["flow.protocol_name"] != "UDP" ||
		record["flow.src_port"] != uint64(5353) || record["flow.dst_port"] != uint64(53) ||
		record["flow.ttl"] != uint64(63) || record["flow.tos"] != uint64(2) ||
		record["flow.input"] != uint64(1) || record["flow.input_format"] != uint64(1) ||
		record["flow.output"] != uint64(2) || record["flow.output_format"] != uint64(1) {
		t.Fatalf("unexpected sFlow VLAN/IPv6 record: %+v", record)
	}
	onlyCounter, err := decoder.Decode(sflowPacket(102, 1, counterSample), nil, time.Now())
	if err != nil || len(onlyCounter) != 0 {
		t.Fatalf("counter-only sFlow: records=%d err=%v", len(onlyCounter), err)
	}
}

func TestDecodeSFlowV5RejectsInvalid_STD_ING_01(t *testing.T) {
	decoder := NewDecoder()
	if _, err := decoder.Decode([]byte{0, 0, 0, 5, 0}, nil, time.Now()); err == nil {
		t.Fatal("short sFlow packet must be rejected")
	}
	badAddressType := sflowPacket(1, 0)
	binary.BigEndian.PutUint32(badAddressType[4:8], 9)
	if _, err := decoder.Decode(badAddressType, nil, time.Now()); err == nil {
		t.Fatal("unsupported agent address type must be rejected")
	}
	tooManySamples := make([]byte, 28)
	binary.BigEndian.PutUint32(tooManySamples[0:4], 5)
	binary.BigEndian.PutUint32(tooManySamples[4:8], 1)
	binary.BigEndian.PutUint32(tooManySamples[24:28], sflowMaxSamples+1)
	if _, err := decoder.Decode(tooManySamples, nil, time.Now()); err == nil {
		t.Fatal("too many sFlow samples must be rejected")
	}
	sampleExceeds := sflowPacket(2, 1)
	sampleExceeds = append(sampleExceeds, sflowU32(sflowFormatFlowSample)...)
	sampleExceeds = append(sampleExceeds, sflowU32(1000)...)
	if _, err := decoder.Decode(sampleExceeds, nil, time.Now()); err == nil {
		t.Fatal("sample exceeding datagram must be rejected")
	}
	badSample := make([]byte, 0)
	badSample = append(badSample, sflowU32(1)...)
	badSample = append(badSample, sflowU32(1)...)
	badSample = append(badSample, sflowU32(100)...)
	badSample = append(badSample, sflowU32(1000)...)
	badSample = append(badSample, sflowU32(0)...)
	badSample = append(badSample, sflowU32(1)...)
	badSample = append(badSample, sflowU32(2)...)
	badSample = append(badSample, sflowU32(1)...)
	badRaw := make([]byte, 0)
	badRaw = append(badRaw, sflowU32(11)...) // raw IPv4
	badRaw = append(badRaw, sflowU32(60)...)
	badRaw = append(badRaw, sflowU32(0)...)
	badRaw = append(badRaw, sflowOpaque([]byte{0x60, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})...)
	badSample = append(badSample, sflowRecord(1, badRaw)...)
	if _, err := decoder.Decode(sflowPacket(3, 1, sflowSample(sflowFormatFlowSample, badSample)), nil, time.Now()); err == nil {
		t.Fatal("invalid sampled IPv4 header must be rejected")
	}
	tooManyRecords := make([]byte, 0)
	tooManyRecords = append(tooManyRecords, sflowU32(1)...)
	tooManyRecords = append(tooManyRecords, sflowU32(1)...)
	tooManyRecords = append(tooManyRecords, sflowU32(100)...)
	tooManyRecords = append(tooManyRecords, sflowU32(1000)...)
	tooManyRecords = append(tooManyRecords, sflowU32(0)...)
	tooManyRecords = append(tooManyRecords, sflowU32(1)...)
	tooManyRecords = append(tooManyRecords, sflowU32(2)...)
	tooManyRecords = append(tooManyRecords, sflowU32(sflowMaxRecordsPerSample+1)...)
	if _, err := decoder.Decode(sflowPacket(4, 1, sflowSample(sflowFormatFlowSample, tooManyRecords)), nil, time.Now()); err == nil {
		t.Fatal("too many sample records must be rejected")
	}
}
