// Package dns 解析 DNS 报文为可标准化 JSON 事件（FR-ING-01 原生接入）。
package dns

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
	dnsHeaderLength = 12
	maxDNSNameLen   = 255
	maxDNSJumps     = 64
	maxDNSAnswers   = 256
	maxDNSRawBytes  = 128
)

var typeNames = map[uint16]string{
	1: "A", 2: "NS", 5: "CNAME", 6: "SOA", 12: "PTR", 15: "MX", 16: "TXT",
	28: "AAAA", 33: "SRV", 41: "OPT", 64: "SVCB", 65: "HTTPS", 255: "ANY",
}

var classNames = map[uint16]string{1: "IN", 3: "CH", 4: "HS", 255: "ANY"}

var rcodeNames = map[int]string{
	0: "NOERROR", 1: "FORMERR", 2: "SERVFAIL", 3: "NXDOMAIN", 4: "NOTIMP", 5: "REFUSED",
}

var opcodeNames = map[int]string{0: "QUERY", 1: "IQUERY", 2: "STATUS", 4: "NOTIFY", 5: "UPDATE"}

// ParseMessage 将单个 DNS 报文解析为字段映射；支持 UDP/TCP 负载、常见问题与答案记录，
// 并对 PTR 响应提取反向地址与主机名作为身份候选字段。
func ParseMessage(message []byte, remote net.IP, receivedAt time.Time) (map[string]any, error) {
	if len(message) < dnsHeaderLength {
		return nil, fmt.Errorf("dns: message too short (%d bytes)", len(message))
	}
	id := binary.BigEndian.Uint16(message[0:2])
	flags := binary.BigEndian.Uint16(message[2:4])
	qdcount := int(binary.BigEndian.Uint16(message[4:6]))
	ancount := int(binary.BigEndian.Uint16(message[6:8]))
	nscount := int(binary.BigEndian.Uint16(message[8:10]))
	arcount := int(binary.BigEndian.Uint16(message[10:12]))
	qr := flags&0x8000 != 0
	opcode := int(flags>>11) & 0x0F
	rcode := int(flags) & 0x0F
	record := map[string]any{
		"time":                 receivedAt.UTC().Format(time.RFC3339Nano),
		"dns.id":               int(id),
		"dns.flags":            int(flags),
		"dns.response":         qr,
		"dns.opcode":           opcodeName(opcode),
		"dns.rcode":            rcodeName(rcode),
		"dns.answer_count":     ancount,
		"dns.authority_count":  nscount,
		"dns.additional_count": arcount,
	}
	if remote != nil {
		if ipv4 := remote.To4(); ipv4 != nil && !ipv4.Equal(net.IPv4zero) {
			record["dns.client_ip"] = ipv4.String()
			record["source"] = ipv4.String()
		} else if remote.IsGlobalUnicast() || remote.IsLoopback() || remote.IsPrivate() {
			record["dns.client_ip"] = remote.String()
			record["source"] = remote.String()
		}
	}

	offset := dnsHeaderLength
	var qname string
	var qtype, qclass uint16
	for index := 0; index < qdcount; index++ {
		name, next, err := readName(message, offset)
		if err != nil {
			return nil, err
		}
		if next+4 > len(message) {
			return nil, errors.New("dns: truncated question")
		}
		questionType := binary.BigEndian.Uint16(message[next : next+2])
		questionClass := binary.BigEndian.Uint16(message[next+2 : next+4])
		if index == 0 {
			qname, qtype, qclass = canonicalName(name), questionType, questionClass
			record["dns.qname"] = qname
			record["dns.qtype"] = typeName(qtype)
			record["dns.qclass"] = className(qclass)
		}
		offset = next + 4
	}

	answers := make([]map[string]any, 0, minInt(ancount, maxDNSAnswers))
	var ptrHostname string
	for index := 0; index < ancount; index++ {
		rr, next, err := readResourceRecord(message, offset)
		if err != nil {
			return nil, err
		}
		offset = next
		if index < maxDNSAnswers {
			answers = append(answers, rr)
		}
		if rr["type"] == "PTR" && ptrHostname == "" {
			if value, ok := rr["value"].(string); ok {
				ptrHostname = value
			}
		}
	}
	if len(answers) > 0 {
		record["dns.answers"] = answers
	}
	if qtype == 12 && ptrHostname != "" {
		record["hostname"] = ptrHostname
		if ip, ok := reverseNameToIP(qname); ok {
			record["ip"] = ip
		}
	}
	return record, nil
}

func readResourceRecord(message []byte, offset int) (map[string]any, int, error) {
	name, next, err := readName(message, offset)
	if err != nil {
		return nil, 0, err
	}
	if next+10 > len(message) {
		return nil, 0, errors.New("dns: truncated resource record")
	}
	recordType := binary.BigEndian.Uint16(message[next : next+2])
	recordClass := binary.BigEndian.Uint16(message[next+2 : next+4])
	ttl := binary.BigEndian.Uint32(message[next+4 : next+8])
	rdlength := int(binary.BigEndian.Uint16(message[next+8 : next+10]))
	rdataStart := next + 10
	rdataEnd := rdataStart + rdlength
	if rdataEnd > len(message) {
		return nil, 0, errors.New("dns: truncated resource record data")
	}
	value, err := decodeRData(message, recordType, rdataStart, rdataEnd)
	if err != nil {
		return nil, 0, err
	}
	return map[string]any{
		"name":  canonicalName(name),
		"type":  typeName(recordType),
		"class": className(recordClass),
		"ttl":   int(ttl),
		"value": value,
	}, rdataEnd, nil
}

func decodeRData(message []byte, recordType uint16, start, end int) (any, error) {
	rdata := message[start:end]
	switch recordType {
	case 1:
		if len(rdata) != 4 {
			return nil, errors.New("dns: invalid A record length")
		}
		return net.IP(rdata).String(), nil
	case 28:
		if len(rdata) != 16 {
			return nil, errors.New("dns: invalid AAAA record length")
		}
		return net.IP(rdata).String(), nil
	case 2, 5, 12:
		name, _, err := readName(message, start)
		if err != nil {
			return nil, err
		}
		return canonicalName(name), nil
	case 15:
		if len(rdata) < 3 {
			return nil, errors.New("dns: truncated MX record")
		}
		preference := binary.BigEndian.Uint16(rdata[0:2])
		name, _, err := readName(message, start+2)
		if err != nil {
			return nil, err
		}
		return strconv.Itoa(int(preference)) + " " + canonicalName(name), nil
	case 16:
		return decodeTXT(rdata)
	case 33:
		if len(rdata) < 7 {
			return nil, errors.New("dns: truncated SRV record")
		}
		priority := binary.BigEndian.Uint16(rdata[0:2])
		weight := binary.BigEndian.Uint16(rdata[2:4])
		port := binary.BigEndian.Uint16(rdata[4:6])
		target, _, err := readName(message, start+6)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("%d %d %d %s", priority, weight, port, canonicalName(target)), nil
	case 6:
		primary, next, err := readName(message, start)
		if err != nil {
			return nil, err
		}
		mailbox, next, err := readName(message, next)
		if err != nil {
			return nil, err
		}
		if next+20 > end {
			return nil, errors.New("dns: truncated SOA record")
		}
		serial := binary.BigEndian.Uint32(message[next : next+4])
		return fmt.Sprintf("%s %s serial=%d", canonicalName(primary), canonicalName(mailbox), serial), nil
	default:
		if len(rdata) > maxDNSRawBytes {
			rdata = rdata[:maxDNSRawBytes]
		}
		return hex.EncodeToString(rdata), nil
	}
}

func decodeTXT(rdata []byte) (string, error) {
	var builder strings.Builder
	for index := 0; index < len(rdata); {
		length := int(rdata[index])
		index++
		if index+length > len(rdata) {
			return "", errors.New("dns: truncated TXT record")
		}
		builder.Write(rdata[index : index+length])
		index += length
	}
	return builder.String(), nil
}

func readName(message []byte, offset int) (string, int, error) {
	if offset < 0 || offset >= len(message) {
		return "", 0, errors.New("dns: name offset out of range")
	}
	labels := make([]string, 0, 4)
	position := offset
	end := -1
	jumps := 0
	total := 0
	for {
		if position >= len(message) {
			return "", 0, errors.New("dns: truncated name")
		}
		length := int(message[position])
		if length == 0 {
			position++
			if end == -1 {
				end = position
			}
			break
		}
		switch length & 0xC0 {
		case 0xC0:
			if position+1 >= len(message) {
				return "", 0, errors.New("dns: truncated name pointer")
			}
			pointer := ((length & 0x3F) << 8) | int(message[position+1])
			if pointer >= len(message) {
				return "", 0, errors.New("dns: name pointer out of range")
			}
			if end == -1 {
				end = position + 2
			}
			jumps++
			if jumps > maxDNSJumps {
				return "", 0, errors.New("dns: name compression loop")
			}
			position = pointer
		case 0x00:
			if length > 63 || position+1+length > len(message) {
				return "", 0, errors.New("dns: invalid label length")
			}
			total += length + 1
			if total > maxDNSNameLen {
				return "", 0, errors.New("dns: name too long")
			}
			labels = append(labels, string(message[position+1:position+1+length]))
			position += 1 + length
		default:
			return "", 0, errors.New("dns: reserved label type")
		}
	}
	if len(labels) == 0 {
		return ".", end, nil
	}
	return strings.Join(labels, "."), end, nil
}

func canonicalName(name string) string {
	trimmed := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
	if trimmed == "" {
		return "."
	}
	return trimmed
}

func typeName(value uint16) string {
	if name, ok := typeNames[value]; ok {
		return name
	}
	return "TYPE" + strconv.Itoa(int(value))
}

func className(value uint16) string {
	if name, ok := classNames[value]; ok {
		return name
	}
	return "CLASS" + strconv.Itoa(int(value))
}

func rcodeName(value int) string {
	if name, ok := rcodeNames[value]; ok {
		return name
	}
	return "RCODE" + strconv.Itoa(value)
}

func opcodeName(value int) string {
	if name, ok := opcodeNames[value]; ok {
		return name
	}
	return "OPCODE" + strconv.Itoa(value)
}

func reverseNameToIP(qname string) (string, bool) {
	lowered := canonicalName(qname)
	if strings.HasSuffix(lowered, ".in-addr.arpa") {
		parts := strings.Split(strings.TrimSuffix(lowered, ".in-addr.arpa"), ".")
		if len(parts) != 4 {
			return "", false
		}
		octets := make([]string, 4)
		for index := 0; index < 4; index++ {
			value, err := strconv.Atoi(parts[3-index])
			if err != nil || value < 0 || value > 255 {
				return "", false
			}
			octets[index] = strconv.Itoa(value)
		}
		ip := net.ParseIP(strings.Join(octets, "."))
		if ip == nil {
			return "", false
		}
		return ip.String(), true
	}
	if strings.HasSuffix(lowered, ".ip6.arpa") {
		nibbles := strings.Split(strings.TrimSuffix(lowered, ".ip6.arpa"), ".")
		if len(nibbles) != 32 {
			return "", false
		}
		var builder strings.Builder
		for index := 31; index >= 0; index-- {
			nibble := nibbles[index]
			if len(nibble) != 1 || !strings.ContainsRune("0123456789abcdef", rune(nibble[0])) {
				return "", false
			}
			builder.WriteString(nibble)
			if index%4 == 0 && index != 0 {
				builder.WriteByte(':')
			}
		}
		ip := net.ParseIP(builder.String())
		if ip == nil || ip.To4() != nil {
			return "", false
		}
		return ip.String(), true
	}
	return "", false
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
