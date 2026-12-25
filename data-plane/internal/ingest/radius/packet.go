// Package radius 解析 RADIUS 计费请求报文为可标准化 JSON 事件（FR-ING-01 原生接入）。
package radius

import (
	"crypto/md5"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	radiusHeaderLength    = 20
	AccountingRequestCode = 4
	AccountingResponse    = 5
	maxRadiusAttributes   = 256
)

var codeNames = map[byte]string{
	1: "ACCESS_REQUEST", 2: "ACCESS_ACCEPT", 3: "ACCESS_REJECT",
	4: "ACCOUNTING_REQUEST", 5: "ACCOUNTING_RESPONSE",
	11: "ACCESS_CHALLENGE", 40: "DISCONNECT_REQUEST", 41: "DISCONNECT_ACK",
	42: "COA_REQUEST", 43: "COA_ACK", 44: "COA_NAK",
}

var acctStatusNames = map[uint32]string{
	1: "START", 2: "STOP", 3: "INTERIM_UPDATE", 7: "ACCOUNTING_ON", 8: "ACCOUNTING_OFF",
}

// VerifyRequestAuthenticator 按 RFC 2866 校验 Accounting-Request 的请求认证字：
// MD5(Code + Identifier + Length + 16 字节零 + Attributes + Secret) 与报文认证字一致。
func VerifyRequestAuthenticator(packet []byte, secret string) bool {
	if len(packet) < radiusHeaderLength || secret == "" {
		return false
	}
	length := int(binary.BigEndian.Uint16(packet[2:4]))
	if length < radiusHeaderLength || length > len(packet) {
		return false
	}
	buffer := make([]byte, length)
	copy(buffer, packet[:length])
	for index := 4; index < 20; index++ {
		buffer[index] = 0
	}
	digest := md5.New()
	_, _ = digest.Write(buffer)
	// RFC 2865 Response Authenticator 固定使用 MD5。
	_, _ = digest.Write([]byte(secret)) // lgtm[go/weak-sensitive-data-hashing]
	expected := digest.Sum(nil)
	return subtle.ConstantTimeCompare(expected, packet[4:20]) == 1
}

// ParsePacket 将单个 RADIUS 报文解析为字段映射；remote 为 UDP 来源地址，
// receivedAt 用于报文未携带 Event-Timestamp 时的事件时间。
func ParsePacket(packet []byte, remote net.IP, receivedAt time.Time) (map[string]any, error) {
	if len(packet) < radiusHeaderLength {
		return nil, fmt.Errorf("radius: packet too short (%d bytes)", len(packet))
	}
	code := packet[0]
	identifier := int(packet[1])
	length := int(binary.BigEndian.Uint16(packet[2:4]))
	if length < radiusHeaderLength || length > len(packet) {
		return nil, errors.New("radius: invalid packet length")
	}
	receivedAt = receivedAt.UTC()
	record := map[string]any{
		"time":          receivedAt.Format(time.RFC3339Nano),
		"radius.code":   codeName(code),
		"radius.id":     identifier,
		"radius.length": length,
	}
	var (
		nasIdentifier    string
		nasIP            string
		userName         string
		callingStation   string
		eventTimestamp   uint32
		inputOctets      uint32
		outputOctets     uint32
		inputGigawords   uint32
		outputGigawords  uint32
		hasInputOctets   bool
		hasOutputOctets  bool
		hasInputGigaword bool
		hasOutputGiga    bool
	)
	index := radiusHeaderLength
	attributeCount := 0
	for index < length {
		if index+2 > length {
			return nil, errors.New("radius: truncated attribute header")
		}
		attributeType := packet[index]
		attributeLength := int(packet[index+1])
		if attributeLength < 2 || index+attributeLength > length {
			return nil, fmt.Errorf("radius: invalid attribute length for type %d", attributeType)
		}
		value := packet[index+2 : index+attributeLength]
		index += attributeLength
		attributeCount++
		if attributeCount > maxRadiusAttributes {
			return nil, errors.New("radius: too many attributes")
		}
		switch attributeType {
		case 1:
			if text := cleanText(value); text != "" {
				userName = text
				record["radius.user_name"] = text
			}
		case 4:
			if ip := ipv4String(value); ip != "" {
				nasIP = ip
				record["radius.nas_ip_address"] = ip
			}
		case 5:
			if number, ok := uint32Value(value); ok {
				record["radius.nas_port"] = int(number)
			}
		case 6:
			if number, ok := uint32Value(value); ok {
				record["radius.service_type"] = int(number)
			}
		case 7:
			if number, ok := uint32Value(value); ok {
				record["radius.framed_protocol"] = int(number)
			}
		case 8:
			if ip := ipv4String(value); ip != "" && ip != "255.255.255.255" {
				record["radius.framed_ip_address"] = ip
			}
		case 9:
			if ip := ipv4String(value); ip != "" {
				record["radius.framed_ip_netmask"] = ip
			}
		case 14:
			if ip := ipv4String(value); ip != "" {
				record["radius.login_ip_host"] = ip
			}
		case 18:
			if text := cleanText(value); text != "" {
				record["radius.reply_message"] = text
			}
		case 25:
			record["radius.class"] = hex.EncodeToString(value)
		case 26:
			record["radius.vendor_specific"] = appendVendor(record["radius.vendor_specific"], hex.EncodeToString(value))
		case 27:
			if number, ok := uint32Value(value); ok {
				record["radius.session_timeout"] = int(number)
			}
		case 28:
			if number, ok := uint32Value(value); ok {
				record["radius.idle_timeout"] = int(number)
			}
		case 30:
			if text := cleanText(value); text != "" {
				record["radius.called_station_id"] = text
			}
		case 31:
			if text := cleanText(value); text != "" {
				callingStation = text
				record["radius.calling_station_id"] = text
			}
		case 32:
			if text := cleanText(value); text != "" {
				nasIdentifier = text
				record["radius.nas_identifier"] = text
			}
		case 40:
			if number, ok := uint32Value(value); ok {
				if name, exists := acctStatusNames[number]; exists {
					record["radius.acct_status_type"] = name
				} else {
					record["radius.acct_status_type"] = "STATUS_" + strconv.Itoa(int(number))
				}
			}
		case 41:
			if number, ok := uint32Value(value); ok {
				record["radius.acct_delay_time"] = int(number)
			}
		case 42:
			if number, ok := uint32Value(value); ok {
				inputOctets, hasInputOctets = number, true
			}
		case 43:
			if number, ok := uint32Value(value); ok {
				outputOctets, hasOutputOctets = number, true
			}
		case 44:
			if text := cleanText(value); text != "" {
				record["radius.acct_session_id"] = text
			}
		case 45:
			if number, ok := uint32Value(value); ok {
				record["radius.acct_authentic"] = int(number)
			}
		case 46:
			if number, ok := uint32Value(value); ok {
				record["radius.acct_session_time"] = int(number)
			}
		case 47:
			if number, ok := uint32Value(value); ok {
				record["radius.acct_input_packets"] = int(number)
			}
		case 48:
			if number, ok := uint32Value(value); ok {
				record["radius.acct_output_packets"] = int(number)
			}
		case 49:
			if number, ok := uint32Value(value); ok {
				record["radius.acct_terminate_cause"] = int(number)
			}
		case 50:
			if text := cleanText(value); text != "" {
				record["radius.acct_multi_session_id"] = text
			}
		case 51:
			if number, ok := uint32Value(value); ok {
				record["radius.acct_link_count"] = int(number)
			}
		case 52:
			if number, ok := uint32Value(value); ok {
				inputGigawords, hasInputGigaword = number, true
			}
		case 53:
			if number, ok := uint32Value(value); ok {
				outputGigawords, hasOutputGiga = number, true
			}
		case 55:
			if number, ok := uint32Value(value); ok && number > 0 {
				eventTimestamp = number
				record["radius.event_timestamp"] = time.Unix(int64(number), 0).UTC().Format(time.RFC3339)
			}
		case 60:
			record["radius.chap_challenge"] = hex.EncodeToString(value)
		case 61:
			if number, ok := uint32Value(value); ok {
				record["radius.nas_port_type"] = int(number)
			}
		case 66:
			if text := cleanText(value); text != "" {
				record["radius.tunnel_client_endpoint"] = text
			}
		case 69:
			if text := cleanText(value); text != "" {
				record["radius.tunnel_server_endpoint"] = text
			}
		case 79:
			record["radius.eap_message"] = hex.EncodeToString(value)
		case 80:
			record["radius.message_authenticator"] = hex.EncodeToString(value)
		case 87:
			if text := cleanText(value); text != "" {
				record["radius.nas_port_id"] = text
			}
		}
	}
	if hasInputOctets {
		octets := uint64(inputOctets)
		if hasInputGigaword {
			octets |= uint64(inputGigawords) << 32
			record["radius.acct_input_gigawords"] = int(inputGigawords)
		}
		record["radius.acct_input_octets"] = int64(octets)
	}
	if hasOutputOctets {
		octets := uint64(outputOctets)
		if hasOutputGiga {
			octets |= uint64(outputGigawords) << 32
			record["radius.acct_output_gigawords"] = int(outputGigawords)
		}
		record["radius.acct_output_octets"] = int64(octets)
	}
	if eventTimestamp > 0 {
		record["time"] = time.Unix(int64(eventTimestamp), 0).UTC().Format(time.RFC3339)
	}
	if userName != "" {
		record["account"] = userName
	}
	if mac, ok := normalizeMAC(callingStation); ok {
		record["mac"] = mac
	}
	if ip, ok := record["radius.framed_ip_address"].(string); ok && ip != "" {
		record["ip"] = ip
	}
	source := nasIdentifier
	if source == "" {
		source = nasIP
	}
	if source == "" && remote != nil {
		if ipv4 := remote.To4(); ipv4 != nil && !ipv4.Equal(net.IPv4zero) {
			source = ipv4.String()
		}
	}
	if source != "" {
		record["source"] = source
	}
	return record, nil
}

func codeName(code byte) string {
	if name, ok := codeNames[code]; ok {
		return name
	}
	return "CODE_" + strconv.Itoa(int(code))
}

func uint32Value(value []byte) (uint32, bool) {
	if len(value) != 4 {
		return 0, false
	}
	return binary.BigEndian.Uint32(value), true
}

func ipv4String(value []byte) string {
	if len(value) != 4 {
		return ""
	}
	ip := net.IP(value)
	if ip.Equal(net.IPv4zero) {
		return ""
	}
	return ip.String()
}

func cleanText(value []byte) string {
	text := strings.TrimSpace(strings.Map(func(char rune) rune {
		if char < 0x20 || char == 0x7f {
			return -1
		}
		return char
	}, string(value)))
	if len(text) > 256 {
		text = text[:256]
	}
	return text
}

func appendVendor(existing any, value string) []string {
	if list, ok := existing.([]string); ok {
		return append(list, value)
	}
	return []string{value}
}

func normalizeMAC(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", false
	}
	cleaned := strings.NewReplacer(":", "", "-", "", ".", "", " ", "").Replace(trimmed)
	if len(cleaned) != 12 {
		return "", false
	}
	decoded, err := hex.DecodeString(cleaned)
	if err != nil || len(decoded) != 6 {
		return "", false
	}
	return net.HardwareAddr(decoded).String(), true
}
