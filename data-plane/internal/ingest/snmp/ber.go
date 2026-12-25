// Package snmp 解析 SNMP Trap/Inform 报文（v1/v2c 与 v3 noAuthNoPriv/authNoPriv/authPriv）为可标准化 JSON 事件。
package snmp

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	berTagInteger        = 0x02
	berTagOctetString    = 0x04
	berTagNull           = 0x05
	berTagOID            = 0x06
	berTagSequence       = 0x30
	berTagIPAddress      = 0x40
	berTagCounter32      = 0x41
	berTagGauge32        = 0x42
	berTagTimeTicks      = 0x43
	berTagOpaque         = 0x44
	berTagCounter64      = 0x46
	berTagNoSuchObject   = 0x80
	berTagNoSuchInstance = 0x81
	berTagEndOfMibView   = 0x82

	berMaxDepth    = 32
	berMaxChildren = 8192
)

type berValue struct {
	tag      byte
	data     []byte
	children []berValue
	// start/dataStart 为相对完整报文的绝对偏移，用于 USM 认证时清零 authParams 后重算 HMAC。
	start     int
	dataStart int
}

func parseBER(data []byte, offset, depth int) (berValue, int, error) {
	return parseBERAt(data, offset, depth, 0)
}

func parseBERAt(data []byte, offset, depth, base int) (berValue, int, error) {
	if depth > berMaxDepth {
		return berValue{}, 0, errors.New("snmp: BER nesting too deep")
	}
	if offset < 0 || offset+2 > len(data) {
		return berValue{}, 0, errors.New("snmp: truncated BER header")
	}
	start := base + offset
	tag := data[offset]
	lengthByte := data[offset+1]
	offset += 2
	var length int
	if lengthByte&0x80 == 0 {
		length = int(lengthByte)
	} else {
		count := int(lengthByte & 0x7F)
		if count == 0 {
			return berValue{}, 0, errors.New("snmp: indefinite BER length not supported")
		}
		if count > 4 || offset+count > len(data) {
			return berValue{}, 0, errors.New("snmp: invalid BER length")
		}
		for index := 0; index < count; index++ {
			length = (length << 8) | int(data[offset+index])
		}
		offset += count
	}
	if length < 0 || offset+length > len(data) {
		return berValue{}, 0, errors.New("snmp: BER length exceeds packet")
	}
	dataStart := base + offset
	value := berValue{tag: tag, data: data[offset : offset+length], start: start, dataStart: dataStart}
	if tag&0x20 != 0 {
		childOffset := 0
		for childOffset < len(value.data) {
			if len(value.children) >= berMaxChildren {
				return berValue{}, 0, errors.New("snmp: too many BER elements")
			}
			child, next, err := parseBERAt(value.data, childOffset, depth+1, dataStart)
			if err != nil {
				return berValue{}, 0, err
			}
			value.children = append(value.children, child)
			childOffset = next
		}
	}
	return value, offset + length, nil
}

func requireSequence(value berValue, minChildren int) error {
	if value.tag != berTagSequence {
		return fmt.Errorf("snmp: expected sequence, got 0x%02x", value.tag)
	}
	if len(value.children) < minChildren {
		return fmt.Errorf("snmp: sequence has %d children, want at least %d", len(value.children), minChildren)
	}
	return nil
}

func parseBERInteger(value berValue) (int64, error) {
	if value.tag != berTagInteger {
		return 0, fmt.Errorf("snmp: expected integer, got 0x%02x", value.tag)
	}
	if len(value.data) == 0 || len(value.data) > 8 {
		return 0, errors.New("snmp: invalid integer length")
	}
	var unsigned uint64
	for _, item := range value.data {
		unsigned = (unsigned << 8) | uint64(item)
	}
	if len(value.data) < 8 && value.data[0]&0x80 != 0 {
		unsigned |= ^uint64(0) << (uint(len(value.data)) * 8)
	}
	return int64(unsigned), nil
}

func parseBERUnsigned(value berValue) (uint64, error) {
	switch value.tag {
	case berTagCounter32, berTagGauge32, berTagTimeTicks, berTagCounter64:
	default:
		return 0, fmt.Errorf("snmp: expected unsigned, got 0x%02x", value.tag)
	}
	if len(value.data) == 0 {
		return 0, nil
	}
	if len(value.data) > 8 {
		return 0, errors.New("snmp: unsigned value too large")
	}
	var unsigned uint64
	for _, item := range value.data {
		unsigned = (unsigned << 8) | uint64(item)
	}
	return unsigned, nil
}

func parseBEROID(value berValue) (string, error) {
	if value.tag != berTagOID {
		return "", fmt.Errorf("snmp: expected OID, got 0x%02x", value.tag)
	}
	if len(value.data) == 0 || len(value.data) > 128 {
		return "", errors.New("snmp: invalid OID length")
	}
	subids := make([]uint64, 0, 10)
	var current uint64
	inProgress := false
	overflow := false
	for _, item := range value.data {
		if current > (1<<57)-1 {
			overflow = true
			break
		}
		current = (current << 7) | uint64(item&0x7F)
		inProgress = item&0x80 != 0
		if !inProgress {
			subids = append(subids, current)
			current = 0
		}
	}
	if inProgress || overflow || len(subids) == 0 {
		return "", errors.New("snmp: invalid OID encoding")
	}
	firstCombined := subids[0]
	var first, second uint64
	switch {
	case firstCombined < 40:
		first, second = 0, firstCombined
	case firstCombined < 80:
		first, second = 1, firstCombined-40
	default:
		first, second = 2, firstCombined-80
	}
	parts := make([]string, 0, len(subids)+1)
	parts = append(parts, strconv.FormatUint(first, 10), strconv.FormatUint(second, 10))
	for _, subid := range subids[1:] {
		parts = append(parts, strconv.FormatUint(subid, 10))
	}
	return strings.Join(parts, "."), nil
}

func decodeBERValue(value berValue) (any, error) {
	switch value.tag {
	case berTagInteger:
		number, err := parseBERInteger(value)
		if err != nil {
			return nil, err
		}
		return number, nil
	case berTagOctetString:
		return decodeDisplayString(value.data), nil
	case berTagNull:
		return nil, nil
	case berTagOID:
		return parseBEROID(value)
	case berTagIPAddress:
		if len(value.data) != 4 {
			return nil, errors.New("snmp: invalid IpAddress length")
		}
		return net.IP(value.data).String(), nil
	case berTagCounter32, berTagGauge32, berTagTimeTicks, berTagCounter64:
		return parseBERUnsigned(value)
	case berTagOpaque:
		return "0x" + encodeHexCapped(value.data, 512), nil
	case berTagNoSuchObject, berTagNoSuchInstance, berTagEndOfMibView:
		return nil, nil
	default:
		return "0x" + encodeHexCapped(value.data, 512), nil
	}
}

func decodeDisplayString(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	printable := utf8.Valid(data)
	if printable {
		for _, char := range string(data) {
			if char == '\n' || char == '\r' || char == '\t' {
				continue
			}
			if char < 0x20 || char == 0x7F {
				printable = false
				break
			}
		}
	}
	if !printable {
		return "0x" + encodeHexCapped(data, 512)
	}
	text := strings.TrimSpace(string(data))
	if len(text) > 4096 {
		text = text[:4096]
	}
	return text
}

func encodeHexCapped(data []byte, limit int) string {
	if len(data) > limit {
		data = data[:limit]
	}
	return hex.EncodeToString(data)
}
