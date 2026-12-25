package dns

import (
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"
)

func encodeDNSName(name string) []byte {
	var encoded []byte
	for _, label := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		if label == "" {
			continue
		}
		encoded = append(encoded, byte(len(label)))
		encoded = append(encoded, label...)
	}
	return append(encoded, 0)
}

func dnsQueryMessage(id uint16, flags uint16, qname string, qtype uint16) []byte {
	message := make([]byte, 12)
	binary.BigEndian.PutUint16(message[0:2], id)
	binary.BigEndian.PutUint16(message[2:4], flags)
	binary.BigEndian.PutUint16(message[4:6], 1)
	message = append(message, encodeDNSName(qname)...)
	message = append(message, byte(qtype>>8), byte(qtype), 0, 1)
	return message
}

func appendAnswer(message []byte, rtype uint16, ttl uint32, rdata []byte) []byte {
	message = append(message, 0xc0, 0x0c)
	message = append(message, byte(rtype>>8), byte(rtype), 0, 1)
	ttlBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(ttlBytes, ttl)
	message = append(message, ttlBytes...)
	message = append(message, byte(len(rdata)>>8), byte(len(rdata)))
	return append(message, rdata...)
}

func TestParseMessageQueryAndAResponse_STD_ING_01(t *testing.T) {
	received := time.Date(2026, 12, 25, 3, 0, 0, 0, time.UTC)
	query := dnsQueryMessage(0x1a2b, 0x0100, "Example.COM", 1)
	record, err := ParseMessage(query, net.ParseIP("192.0.2.10"), received)
	if err != nil {
		t.Fatalf("parse DNS query: %v", err)
	}
	if record["dns.id"] != 0x1a2b || record["dns.response"] != false ||
		record["dns.opcode"] != "QUERY" || record["dns.rcode"] != "NOERROR" {
		t.Fatalf("unexpected DNS header: %+v", record)
	}
	if record["dns.qname"] != "example.com" || record["dns.qtype"] != "A" ||
		record["dns.qclass"] != "IN" || record["dns.answer_count"] != 0 {
		t.Fatalf("unexpected DNS question: %+v", record)
	}
	if record["dns.client_ip"] != "192.0.2.10" || record["source"] != "192.0.2.10" {
		t.Fatalf("unexpected DNS client fields: %+v", record)
	}
	if record["time"] != "2026-12-25T03:00:00Z" {
		t.Fatalf("unexpected time: %v", record["time"])
	}

	response := dnsQueryMessage(0x1a2b, 0x8180, "example.com", 1)
	binary.BigEndian.PutUint16(response[6:8], 1)
	response = appendAnswer(response, 1, 300, []byte{93, 184, 216, 34})
	record, err = ParseMessage(response, net.ParseIP("192.0.2.10"), received)
	if err != nil {
		t.Fatalf("parse DNS A response: %v", err)
	}
	if record["dns.response"] != true || record["dns.answer_count"] != 1 {
		t.Fatalf("unexpected response fields: %+v", record)
	}
	answers, ok := record["dns.answers"].([]map[string]any)
	if !ok || len(answers) != 1 {
		t.Fatalf("answers=%T %+v", record["dns.answers"], record["dns.answers"])
	}
	answer := answers[0]
	if answer["name"] != "example.com" || answer["type"] != "A" ||
		answer["value"] != "93.184.216.34" || answer["ttl"] != 300 {
		t.Fatalf("unexpected A answer: %+v", answer)
	}
}

func TestParseMessagePTRResponseAndReverseNames_STD_ING_01(t *testing.T) {
	received := time.Date(2026, 12, 25, 4, 0, 0, 0, time.UTC)
	message := dnsQueryMessage(0x2222, 0x8180, "60.2.0.192.in-addr.arpa", 12)
	binary.BigEndian.PutUint16(message[6:8], 1)
	message = appendAnswer(message, 12, 120, encodeDNSName("Host-60.Example.COM"))
	record, err := ParseMessage(message, net.ParseIP("192.0.2.1"), received)
	if err != nil {
		t.Fatalf("parse DNS PTR response: %v", err)
	}
	if record["hostname"] != "host-60.example.com" || record["ip"] != "192.0.2.60" {
		t.Fatalf("unexpected PTR identity mapping: %+v", record)
	}
	if ip, ok := reverseNameToIP("60.2.0.192.in-addr.arpa"); !ok || ip != "192.0.2.60" {
		t.Fatalf("reverseNameToIP IPv4=%q ok=%v", ip, ok)
	}
	hexAddress := "20010db8000000000000000000000001"
	labels := make([]string, 0, 32)
	for index := len(hexAddress) - 1; index >= 0; index-- {
		labels = append(labels, string(hexAddress[index]))
	}
	ipv6Name := strings.Join(labels, ".") + ".ip6.arpa"
	if ip, ok := reverseNameToIP(ipv6Name); !ok || ip != "2001:db8::1" {
		t.Fatalf("reverseNameToIP IPv6=%q ok=%v", ip, ok)
	}
	if _, ok := reverseNameToIP("bad.in-addr.arpa"); ok {
		t.Fatal("invalid reverse name must be rejected")
	}
}

func TestParseMessageAdditionalRecordTypes_STD_ING_01(t *testing.T) {
	message := dnsQueryMessage(0x3333, 0x8180, "example.com", 255)
	binary.BigEndian.PutUint16(message[6:8], 5)
	message = appendAnswer(message, 5, 60, encodeDNSName("alias.example.com"))
	message = appendAnswer(message, 15, 60, append([]byte{0, 10}, encodeDNSName("mx.example.com")...))
	txt := []byte{5, 'h', 'e', 'l', 'l', 'o', 3, 'a', 'b', 'c'}
	message = appendAnswer(message, 16, 30, txt)
	srvData := []byte{0, 1, 0, 2, 0x01, 0xbb}
	srvData = append(srvData, encodeDNSName("srv.example.com")...)
	message = appendAnswer(message, 33, 30, srvData)
	message = appendAnswer(message, 28, 30, net.ParseIP("2001:db8::1").To16())
	record, err := ParseMessage(message, nil, time.Now().UTC())
	if err != nil {
		t.Fatalf("parse additional record types: %v", err)
	}
	answers := record["dns.answers"].([]map[string]any)
	if len(answers) != 5 {
		t.Fatalf("expected 5 answers, got %d", len(answers))
	}
	if answers[0]["value"] != "alias.example.com" {
		t.Fatalf("CNAME=%+v", answers[0])
	}
	if answers[1]["value"] != "10 mx.example.com" {
		t.Fatalf("MX=%+v", answers[1])
	}
	if answers[2]["value"] != "helloabc" {
		t.Fatalf("TXT=%+v", answers[2])
	}
	if answers[3]["value"] != "1 2 443 srv.example.com" {
		t.Fatalf("SRV=%+v", answers[3])
	}
	if answers[4]["value"] != "2001:db8::1" {
		t.Fatalf("AAAA=%+v", answers[4])
	}
}

func TestParseMessageRejectsInvalid_STD_ING_01(t *testing.T) {
	if _, err := ParseMessage([]byte{1, 2, 3}, nil, time.Now()); err == nil {
		t.Fatal("short message must be rejected")
	}
	// 问题截断。
	query := dnsQueryMessage(1, 0, "example.com", 1)
	if _, err := ParseMessage(query[:len(query)-2], nil, time.Now()); err == nil {
		t.Fatal("truncated question must be rejected")
	}
	// 标签长度非法。
	badLabel := make([]byte, 12)
	binary.BigEndian.PutUint16(badLabel[4:6], 1)
	badLabel = append(badLabel, 0x40, 'a', 'b', 0, 0, 1, 0, 1)
	if _, err := ParseMessage(badLabel, nil, time.Now()); err == nil {
		t.Fatal("reserved label type must be rejected")
	}
	// 压缩指针循环。
	loop := make([]byte, 12)
	binary.BigEndian.PutUint16(loop[4:6], 1)
	loop = append(loop, 0xc0, 0x0c, 0, 1, 0, 1)
	if _, err := ParseMessage(loop, nil, time.Now()); err == nil {
		t.Fatal("compression loop must be rejected")
	}
	// 指针越界。
	outOfRange := make([]byte, 12)
	binary.BigEndian.PutUint16(outOfRange[4:6], 1)
	outOfRange = append(outOfRange, 0xc0, 0xff, 0, 1, 0, 1)
	if _, err := ParseMessage(outOfRange, nil, time.Now()); err == nil {
		t.Fatal("pointer out of range must be rejected")
	}
	// 答案截断。
	answer := dnsQueryMessage(2, 0x8180, "example.com", 1)
	binary.BigEndian.PutUint16(answer[6:8], 1)
	answer = append(answer, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 60, 0, 10, 1, 2)
	if _, err := ParseMessage(answer, nil, time.Now()); err == nil {
		t.Fatal("truncated answer rdata must be rejected")
	}
	// A 记录长度非法。
	badA := dnsQueryMessage(3, 0x8180, "example.com", 1)
	binary.BigEndian.PutUint16(badA[6:8], 1)
	badA = appendAnswer(badA, 1, 60, []byte{192, 0, 2})
	if _, err := ParseMessage(badA, nil, time.Now()); err == nil {
		t.Fatal("invalid A record length must be rejected")
	}
}
