// Package dhcp 解析 DHCPv4 报文为可标准化 JSON 事件（FR-ING-01 原生接入）。
package dhcp

import (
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
	dhcpHeaderLength = 240
	dhcpCookie       = 0x63825363
	maxDHCPHops      = 16
)

var messageTypes = map[byte]string{
	1: "DISCOVER",
	2: "OFFER",
	3: "REQUEST",
	4: "DECLINE",
	5: "ACK",
	6: "NAK",
	7: "RELEASE",
	8: "INFORM",
}

// ParsePacket 将单个 DHCPv4 报文解析为字段映射；remote 为 UDP 来源地址，
// receivedAt 作为事件时间（DHCPv4 报文自身不含时间戳）。
func ParsePacket(packet []byte, remote net.IP, receivedAt time.Time) (map[string]any, error) {
	if len(packet) < dhcpHeaderLength {
		return nil, fmt.Errorf("dhcp: packet too short (%d bytes)", len(packet))
	}
	if binary.BigEndian.Uint32(packet[236:240]) != dhcpCookie {
		return nil, errors.New("dhcp: invalid magic cookie")
	}
	op := packet[0]
	htype := packet[1]
	hlen := int(packet[2])
	hops := packet[3]
	if (op != 1 && op != 2) || htype == 0 || hlen < 1 || hlen > 16 || hops > maxDHCPHops {
		return nil, errors.New("dhcp: invalid header fields")
	}
	receivedAt = receivedAt.UTC()
	record := map[string]any{
		"time":       receivedAt.Format(time.RFC3339Nano),
		"dhcp.op":    "REQUEST",
		"dhcp.htype": int(htype),
		"dhcp.hlen":  hlen,
		"dhcp.xid":   fmt.Sprintf("0x%08x", binary.BigEndian.Uint32(packet[4:8])),
		"dhcp.secs":  int(binary.BigEndian.Uint16(packet[8:10])),
		"dhcp.flags": int(binary.BigEndian.Uint16(packet[10:12])),
		"dhcp.haddr": formatHardwareAddress(packet[28 : 28+hlen]),
	}
	if op == 2 {
		record["dhcp.op"] = "REPLY"
	}
	if giaddr := net.IP(packet[24:28]); isUsableIPv4(giaddr) {
		record["dhcp.giaddr"] = giaddr.String()
	}
	if hlen >= 6 {
		mac := net.HardwareAddr(packet[28:34]).String()
		record["mac"] = mac
		record["dhcp.chaddr"] = mac
	}
	ciaddr := net.IP(packet[12:16])
	yiaddr := net.IP(packet[16:20])
	siaddr := net.IP(packet[20:24])
	if isUsableIPv4(ciaddr) {
		record["dhcp.ciaddr"] = ciaddr.String()
	}
	if isUsableIPv4(yiaddr) {
		record["dhcp.yiaddr"] = yiaddr.String()
	}
	if isUsableIPv4(siaddr) {
		record["dhcp.siaddr"] = siaddr.String()
	}
	ip := selectClientIP(yiaddr, ciaddr, remote)
	if ip != "" {
		record["ip"] = ip
	}
	sname := cString(packet[44:108])
	if sname != "" {
		record["dhcp.sname"] = sname
	}
	bootFile := cString(packet[108:236])
	if bootFile != "" {
		record["dhcp.file"] = bootFile
	}
	if err := parseOptions(packet[240:], record); err != nil {
		return nil, err
	}
	return record, nil
}

func parseOptions(options []byte, record map[string]any) error {
	messageTypeSet := false
	for index := 0; index < len(options); {
		code := options[index]
		index++
		if code == 0 {
			continue
		}
		if code == 255 {
			break
		}
		if index >= len(options) {
			return fmt.Errorf("dhcp: truncated option %d", code)
		}
		length := int(options[index])
		index++
		if index+length > len(options) {
			return fmt.Errorf("dhcp: option %d exceeds packet length", code)
		}
		value := options[index : index+length]
		index += length
		switch code {
		case 12:
			if hostname := sanitizeText(value); hostname != "" {
				record["hostname"] = hostname
			}
		case 50:
			if len(value) == 4 {
				record["dhcp.requested_ip"] = net.IP(value).String()
			}
		case 51:
			if len(value) == 4 {
				record["dhcp.lease_time"] = int(binary.BigEndian.Uint32(value))
			}
		case 53:
			if len(value) != 1 {
				return errors.New("dhcp: invalid message type option")
			}
			name, ok := messageTypes[value[0]]
			if !ok {
				return fmt.Errorf("dhcp: unknown message type %d", value[0])
			}
			record["dhcp.message_type"] = name
			messageTypeSet = true
		case 54:
			if len(value) == 4 {
				record["dhcp.server_id"] = net.IP(value).String()
			}
		case 55:
			if len(value) > 0 {
				numbers := make([]string, 0, len(value))
				for _, item := range value {
					numbers = append(numbers, strconv.Itoa(int(item)))
				}
				record["dhcp.option55"] = strings.Join(numbers, ",")
			}
		case 58:
			if len(value) == 4 {
				record["dhcp.renewal_time"] = int(binary.BigEndian.Uint32(value))
			}
		case 59:
			if len(value) == 4 {
				record["dhcp.rebinding_time"] = int(binary.BigEndian.Uint32(value))
			}
		case 60:
			if vendor := sanitizeText(value); vendor != "" {
				record["dhcp.vendor_class"] = vendor
			}
		case 61:
			if len(value) > 0 {
				record["dhcp.client_id"] = hex.EncodeToString(value)
			}
		case 82:
			if len(value) > 0 {
				record["dhcp.relay_agent"] = hex.EncodeToString(value)
			}
		case 81:
			if len(value) > 3 {
				if fqdn := sanitizeText(value[3:]); fqdn != "" {
					record["dhcp.fqdn"] = fqdn
				}
			}
		}
	}
	if !messageTypeSet {
		// 兼容不含 option 53 的原始报文，保留已解析字段但不伪造消息类型。
		record["dhcp.message_type_absent"] = true
	}
	return nil
}

func selectClientIP(yiaddr, ciaddr, remote net.IP) string {
	if isUsableIPv4(yiaddr) {
		return yiaddr.String()
	}
	if isUsableIPv4(ciaddr) {
		return ciaddr.String()
	}
	if ipv4 := remote.To4(); ipv4 != nil && !ipv4.Equal(net.IPv4zero) {
		return ipv4.String()
	}
	return ""
}

func isUsableIPv4(ip net.IP) bool {
	ipv4 := ip.To4()
	return ipv4 != nil && !ipv4.Equal(net.IPv4zero)
}

func formatHardwareAddress(value []byte) string {
	if len(value) == 6 {
		return net.HardwareAddr(value).String()
	}
	return hex.EncodeToString(value)
}

func cString(value []byte) string {
	text := string(value)
	if index := strings.IndexByte(text, 0); index >= 0 {
		text = text[:index]
	}
	return sanitizeText([]byte(text))
}

func sanitizeText(value []byte) string {
	text := strings.TrimSpace(strings.TrimRight(string(value), "\x00"))
	if strings.ContainsAny(text, "\x00\r\n") {
		return ""
	}
	return text
}
