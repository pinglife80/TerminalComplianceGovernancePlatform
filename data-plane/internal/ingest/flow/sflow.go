package flow

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"time"
)

const (
	sflowVersion5         = 5
	sflowFormatFlowSample = 1
	sflowFormatCounter    = 2
	sflowFormatExpanded   = 3
	sflowFormatExpCounter = 4

	sflowRecordRawHeader      = 1
	sflowRecordExtendedSwitch = 2
	sflowRecordExtendedRouter = 3

	sflowMaxSamples          = 256
	sflowMaxRecordsPerSample = 64
	sflowMaxOpaqueBytes      = 4096
)

type xdrReader struct {
	data   []byte
	offset int
}

func (r *xdrReader) remaining() int {
	return len(r.data) - r.offset
}

func (r *xdrReader) uint32() (uint32, error) {
	if r.offset+4 > len(r.data) {
		return 0, errors.New("sflow: truncated uint32")
	}
	value := binary.BigEndian.Uint32(r.data[r.offset : r.offset+4])
	r.offset += 4
	return value, nil
}

func (r *xdrReader) bytes(length int) ([]byte, error) {
	if length < 0 || r.offset+length > len(r.data) {
		return nil, errors.New("sflow: truncated opaque data")
	}
	value := r.data[r.offset : r.offset+length]
	r.offset += length
	return value, nil
}

func (r *xdrReader) align4() error {
	pad := (4 - (r.offset % 4)) % 4
	if r.offset+pad > len(r.data) {
		return errors.New("sflow: truncated padding")
	}
	r.offset += pad
	return nil
}

func (r *xdrReader) opaque() ([]byte, error) {
	length, err := r.uint32()
	if err != nil {
		return nil, err
	}
	if length > sflowMaxOpaqueBytes {
		return nil, errors.New("sflow: opaque field too large")
	}
	value, err := r.bytes(int(length))
	if err != nil {
		return nil, err
	}
	if err := r.align4(); err != nil {
		return nil, err
	}
	return value, nil
}

func (d *Decoder) decodeSFlowV5(packet []byte, exporter string, receivedAt time.Time) ([]map[string]any, error) {
	if len(packet) < 24 {
		return nil, errors.New("sflow: packet too short")
	}
	reader := &xdrReader{data: packet}
	version, err := reader.uint32()
	if err != nil || version != sflowVersion5 {
		return nil, errors.New("sflow: invalid version")
	}
	addressType, err := reader.uint32()
	if err != nil {
		return nil, err
	}
	addressLength := 0
	switch addressType {
	case 1:
		addressLength = 4
	case 2:
		addressLength = 16
	default:
		return nil, fmt.Errorf("sflow: unsupported agent address type %d", addressType)
	}
	addressBytes, err := reader.bytes(addressLength)
	if err != nil {
		return nil, err
	}
	agentIP := net.IP(addressBytes).String()
	subAgentID, err := reader.uint32()
	if err != nil {
		return nil, err
	}
	sequence, err := reader.uint32()
	if err != nil {
		return nil, err
	}
	uptimeMS, err := reader.uint32()
	if err != nil {
		return nil, err
	}
	sampleCount, err := reader.uint32()
	if err != nil {
		return nil, err
	}
	if sampleCount > sflowMaxSamples {
		return nil, errors.New("sflow: too many samples")
	}
	sourceExporter := agentIP
	if sourceExporter == "" || sourceExporter == "<nil>" {
		sourceExporter = exporter
	}
	baseMeta := flowMeta{
		versionName: "sflow5",
		protocol:    "sflow",
		exporter:    sourceExporter,
		exportTime:  receivedAt.UTC(),
		sequence:    sequence,
		extra: map[string]any{
			"flow.sflow.agent_ip":     agentIP,
			"flow.sflow.sub_agent_id": uint64(subAgentID),
			"flow.sflow.uptime_ms":    uint64(uptimeMS),
		},
	}
	records := make([]map[string]any, 0)
	for sampleIndex := uint32(0); sampleIndex < sampleCount; sampleIndex++ {
		dataFormat, err := reader.uint32()
		if err != nil {
			return nil, err
		}
		sampleLength, err := reader.uint32()
		if err != nil {
			return nil, err
		}
		if sampleLength > uint32(reader.remaining()) {
			return nil, errors.New("sflow: sample exceeds datagram")
		}
		sampleBytes, err := reader.bytes(int(sampleLength))
		if err != nil {
			return nil, err
		}
		if err := reader.align4(); err != nil {
			return nil, err
		}
		enterprise := dataFormat >> 12
		format := dataFormat & 0x0FFF
		if enterprise != 0 {
			continue
		}
		switch format {
		case sflowFormatFlowSample, sflowFormatExpanded:
			sampled, err := parseSFlowSample(sampleBytes, format == sflowFormatExpanded, baseMeta)
			if err != nil {
				return nil, err
			}
			for _, item := range sampled {
				if len(records) >= maxFlowRecords {
					return nil, errors.New("sflow: too many flow records")
				}
				records = append(records, item)
			}
		case sflowFormatCounter, sflowFormatExpCounter:
			// 计数器采样不产生流事件。
		default:
			// 其他标准/扩展格式跳过，保持前向兼容。
		}
	}
	return records, nil
}

func parseSFlowSample(sample []byte, expanded bool, baseMeta flowMeta) ([]map[string]any, error) {
	reader := &xdrReader{data: sample}
	sampleSequence, err := reader.uint32()
	if err != nil {
		return nil, err
	}
	var sourceIDType, sourceIDIndex, inputFormat, inputValue, outputFormat, outputValue uint32
	if expanded {
		if sourceIDType, err = reader.uint32(); err != nil {
			return nil, err
		}
		if sourceIDIndex, err = reader.uint32(); err != nil {
			return nil, err
		}
	} else {
		encoded, err := reader.uint32()
		if err != nil {
			return nil, err
		}
		sourceIDType = encoded >> 24
		sourceIDIndex = encoded & 0x00FFFFFF
	}
	var samplingRate, samplePool, drops uint32
	if samplingRate, err = reader.uint32(); err != nil {
		return nil, err
	}
	if samplePool, err = reader.uint32(); err != nil {
		return nil, err
	}
	if drops, err = reader.uint32(); err != nil {
		return nil, err
	}
	if expanded {
		if inputFormat, err = reader.uint32(); err != nil {
			return nil, err
		}
		if inputValue, err = reader.uint32(); err != nil {
			return nil, err
		}
		if outputFormat, err = reader.uint32(); err != nil {
			return nil, err
		}
		if outputValue, err = reader.uint32(); err != nil {
			return nil, err
		}
	} else {
		if inputFormat, inputValue, err = readSFlowInterface(reader); err != nil {
			return nil, err
		}
		if outputFormat, outputValue, err = readSFlowInterface(reader); err != nil {
			return nil, err
		}
	}
	recordCount, err := reader.uint32()
	if err != nil {
		return nil, err
	}
	if recordCount > sflowMaxRecordsPerSample {
		return nil, errors.New("sflow: too many sample records")
	}
	meta := baseMeta
	meta.extra = make(map[string]any, len(baseMeta.extra)+10)
	for key, value := range baseMeta.extra {
		meta.extra[key] = value
	}
	meta.extra["flow.sflow.sample_sequence"] = uint64(sampleSequence)
	meta.extra["flow.sflow.source_id_type"] = uint64(sourceIDType)
	meta.extra["flow.sflow.source_id_index"] = uint64(sourceIDIndex)
	meta.extra["flow.sflow.sampling_rate"] = uint64(samplingRate)
	meta.extra["flow.sflow.sample_pool"] = uint64(samplePool)
	meta.extra["flow.sflow.drops"] = uint64(drops)
	meta.extra["flow.input"] = uint64(inputValue)
	meta.extra["flow.input_format"] = uint64(inputFormat)
	meta.extra["flow.output"] = uint64(outputValue)
	meta.extra["flow.output_format"] = uint64(outputFormat)
	record := meta.newRecord()
	for index := uint32(0); index < recordCount; index++ {
		dataFormat, err := reader.uint32()
		if err != nil {
			return nil, err
		}
		recordLength, err := reader.uint32()
		if err != nil {
			return nil, err
		}
		if recordLength > uint32(reader.remaining()) {
			return nil, errors.New("sflow: record exceeds sample")
		}
		recordBytes, err := reader.bytes(int(recordLength))
		if err != nil {
			return nil, err
		}
		if err := reader.align4(); err != nil {
			return nil, err
		}
		enterprise := dataFormat >> 12
		format := dataFormat & 0x0FFF
		if enterprise != 0 {
			continue
		}
		switch format {
		case sflowRecordRawHeader:
			if err := parseSFlowRawHeader(record, recordBytes); err != nil {
				return nil, err
			}
		case sflowRecordExtendedSwitch:
			if err := parseSFlowExtendedSwitch(record, recordBytes); err != nil {
				return nil, err
			}
		case sflowRecordExtendedRouter:
			if err := parseSFlowExtendedRouter(record, recordBytes); err != nil {
				return nil, err
			}
		default:
			// 未实现的扩展记录类型跳过。
		}
	}
	finalizeFlowRecord(record, meta)
	return []map[string]any{record}, nil
}

func readSFlowInterface(reader *xdrReader) (uint32, uint32, error) {
	value, err := reader.uint32()
	if err != nil {
		return 0, 0, err
	}
	return value >> 30, value & 0x3FFFFFFF, nil
}

func parseSFlowRawHeader(record map[string]any, data []byte) error {
	reader := &xdrReader{data: data}
	headerProtocol, err := reader.uint32()
	if err != nil {
		return err
	}
	frameLength, err := reader.uint32()
	if err != nil {
		return err
	}
	stripped, err := reader.uint32()
	if err != nil {
		return err
	}
	header, err := reader.opaque()
	if err != nil {
		return err
	}
	record["flow.header_protocol"] = uint64(headerProtocol)
	record["flow.frame_length"] = uint64(frameLength)
	record["flow.stripped_bytes"] = uint64(stripped)
	switch headerProtocol {
	case 1:
		return parseSampledEthernet(record, header)
	case 11:
		return parseSampledIPv4(record, header, 0)
	case 12:
		return parseSampledIPv6(record, header, 0)
	default:
		if len(header) > 0 {
			record["flow.header_hex"] = hex.EncodeToString(header)
		}
		return nil
	}
}

func parseSampledEthernet(record map[string]any, header []byte) error {
	if len(header) < 14 {
		return errors.New("sflow: truncated ethernet header")
	}
	dstMAC := net.HardwareAddr(header[0:6]).String()
	srcMAC := net.HardwareAddr(header[6:12]).String()
	record["flow.dst_mac"] = dstMAC
	record["flow.src_mac"] = srcMAC
	if _, exists := record["mac"]; !exists {
		record["mac"] = srcMAC
	}
	etherType := binary.BigEndian.Uint16(header[12:14])
	offset := 14
	if etherType == 0x8100 && len(header) >= 18 {
		vlan := binary.BigEndian.Uint16(header[14:16]) & 0x0FFF
		record["flow.vlan"] = uint64(vlan)
		etherType = binary.BigEndian.Uint16(header[16:18])
		offset = 18
	}
	switch etherType {
	case 0x0800:
		return parseSampledIPv4(record, header, offset)
	case 0x86DD:
		return parseSampledIPv6(record, header, offset)
	default:
		return nil
	}
}

func parseSampledIPv4(record map[string]any, header []byte, offset int) error {
	if offset+20 > len(header) {
		return errors.New("sflow: truncated IPv4 header")
	}
	packet := header[offset:]
	if packet[0]>>4 != 4 {
		return errors.New("sflow: invalid IPv4 version")
	}
	headerLength := int(packet[0]&0x0F) * 4
	if headerLength < 20 || headerLength > len(packet) {
		return errors.New("sflow: invalid IPv4 IHL")
	}
	protocol := packet[9]
	srcIP := net.IP(packet[12:16]).String()
	dstIP := net.IP(packet[16:20]).String()
	record["flow.ip_version"] = uint64(4)
	record["flow.src_ip"] = srcIP
	record["flow.dst_ip"] = dstIP
	if _, exists := record["ip"]; !exists {
		record["ip"] = srcIP
	}
	record["flow.protocol"] = uint64(protocol)
	record["flow.protocol_name"] = protocolName(uint64(protocol))
	record["flow.tos"] = uint64(packet[1])
	record["flow.ttl"] = uint64(packet[8])
	return parseSampledTransport(record, protocol, packet, headerLength)
}

func parseSampledIPv6(record map[string]any, header []byte, offset int) error {
	if offset+40 > len(header) {
		return errors.New("sflow: truncated IPv6 header")
	}
	packet := header[offset:]
	if packet[0]>>4 != 6 {
		return errors.New("sflow: invalid IPv6 version")
	}
	protocol := packet[6]
	srcIP := net.IP(packet[8:24]).String()
	dstIP := net.IP(packet[24:40]).String()
	record["flow.ip_version"] = uint64(6)
	record["flow.src_ip"] = srcIP
	record["flow.dst_ip"] = dstIP
	if _, exists := record["ip"]; !exists {
		record["ip"] = srcIP
	}
	record["flow.protocol"] = uint64(protocol)
	record["flow.protocol_name"] = protocolName(uint64(protocol))
	record["flow.tos"] = uint64(((packet[0] & 0x0F) << 4) | (packet[1] >> 4))
	record["flow.ttl"] = uint64(packet[7])
	return parseSampledTransport(record, protocol, packet, 40)
}

func parseSampledTransport(record map[string]any, protocol byte, packet []byte, headerLength int) error {
	if headerLength+4 > len(packet) {
		return nil
	}
	record["flow.src_port"] = uint64(binary.BigEndian.Uint16(packet[headerLength : headerLength+2]))
	record["flow.dst_port"] = uint64(binary.BigEndian.Uint16(packet[headerLength+2 : headerLength+4]))
	switch protocol {
	case 6:
		if headerLength+14 <= len(packet) {
			record["flow.tcp_flags"] = uint64(packet[headerLength+13])
		}
	case 1, 58:
		if headerLength+2 <= len(packet) {
			record["flow.icmp_type"] = uint64(binary.BigEndian.Uint16(packet[headerLength : headerLength+2]))
		}
	}
	return nil
}

func parseSFlowExtendedSwitch(record map[string]any, data []byte) error {
	reader := &xdrReader{data: data}
	srcVLAN, err := reader.uint32()
	if err != nil {
		return err
	}
	srcPriority, err := reader.uint32()
	if err != nil {
		return err
	}
	dstVLAN, err := reader.uint32()
	if err != nil {
		return err
	}
	dstPriority, err := reader.uint32()
	if err != nil {
		return err
	}
	record["flow.src_vlan"] = uint64(srcVLAN)
	record["flow.src_priority"] = uint64(srcPriority)
	record["flow.dst_vlan"] = uint64(dstVLAN)
	record["flow.dst_priority"] = uint64(dstPriority)
	return nil
}

func parseSFlowExtendedRouter(record map[string]any, data []byte) error {
	reader := &xdrReader{data: data}
	nextHop, err := readXDRAddress(reader)
	if err != nil {
		return err
	}
	srcMask, err := reader.uint32()
	if err != nil {
		return err
	}
	dstMask, err := reader.uint32()
	if err != nil {
		return err
	}
	if nextHop != "" {
		record["flow.next_hop"] = nextHop
	}
	record["flow.src_mask"] = uint64(srcMask)
	record["flow.dst_mask"] = uint64(dstMask)
	return nil
}

func readXDRAddress(reader *xdrReader) (string, error) {
	addressType, err := reader.uint32()
	if err != nil {
		return "", err
	}
	length := 0
	switch addressType {
	case 1:
		length = 4
	case 2:
		length = 16
	default:
		return "", fmt.Errorf("sflow: unsupported address type %d", addressType)
	}
	address, err := reader.bytes(length)
	if err != nil {
		return "", err
	}
	return net.IP(address).String(), nil
}
