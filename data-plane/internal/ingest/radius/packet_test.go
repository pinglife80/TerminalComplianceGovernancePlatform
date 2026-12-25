package radius

import (
	"crypto/md5"
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func radiusAttr(code byte, value []byte) []byte {
	attribute := []byte{code, byte(len(value) + 2)}
	return append(attribute, value...)
}

func radiusUint32(value uint32) []byte {
	buffer := make([]byte, 4)
	binary.BigEndian.PutUint32(buffer, value)
	return buffer
}

func radiusPacket(code byte, id byte, secret string, attributes ...[]byte) []byte {
	packet := []byte{code, id, 0, 0}
	packet = append(packet, make([]byte, 16)...)
	for _, attribute := range attributes {
		packet = append(packet, attribute...)
	}
	binary.BigEndian.PutUint16(packet[2:4], uint16(len(packet)))
	if code == AccountingRequestCode && secret != "" {
		digest := md5.New()
		_, _ = digest.Write(packet)
		_, _ = digest.Write([]byte(secret))
		copy(packet[4:20], digest.Sum(nil)[:16])
	}
	return packet
}

func TestVerifyRequestAuthenticator_STD_ING_01(t *testing.T) {
	secret := "radius-demo-secret-0123456789"
	packet := radiusPacket(AccountingRequestCode, 7, secret,
		radiusAttr(1, []byte("alice")),
		radiusAttr(44, []byte("session-1")),
	)
	if !VerifyRequestAuthenticator(packet, secret) {
		t.Fatal("valid request authenticator must verify")
	}
	if VerifyRequestAuthenticator(packet, "wrong-secret-0123456789") {
		t.Fatal("wrong shared secret must not verify")
	}
	if VerifyRequestAuthenticator(packet, "") {
		t.Fatal("empty secret must not verify")
	}
	tampered := append([]byte(nil), packet...)
	tampered[len(tampered)-1] ^= 0x01
	if VerifyRequestAuthenticator(tampered, secret) {
		t.Fatal("tampered attributes must not verify")
	}
	if VerifyRequestAuthenticator(packet[:10], secret) {
		t.Fatal("short packet must not verify")
	}
}

func TestParsePacketAccountingRequest_STD_ING_01(t *testing.T) {
	secret := "radius-demo-secret-0123456789"
	packet := radiusPacket(AccountingRequestCode, 42, secret,
		radiusAttr(1, []byte("alice")),
		radiusAttr(4, []byte{192, 0, 2, 1}),
		radiusAttr(5, radiusUint32(7)),
		radiusAttr(6, radiusUint32(2)),
		radiusAttr(7, radiusUint32(1)),
		radiusAttr(8, []byte{192, 0, 2, 60}),
		radiusAttr(9, []byte{255, 255, 255, 0}),
		radiusAttr(18, []byte("goodbye")),
		radiusAttr(26, []byte{0, 0, 0, 9, 1, 2}),
		radiusAttr(26, []byte{0, 0, 0, 9, 3, 4}),
		radiusAttr(30, []byte("00-00-5E-00-53-FF")),
		radiusAttr(31, []byte("00-00-5E-00-53-01")),
		radiusAttr(32, []byte("NAS-SH-1")),
		radiusAttr(40, radiusUint32(2)),
		radiusAttr(41, radiusUint32(1)),
		radiusAttr(42, radiusUint32(1000)),
		radiusAttr(43, radiusUint32(2000)),
		radiusAttr(44, []byte("sess-1")),
		radiusAttr(45, radiusUint32(1)),
		radiusAttr(46, radiusUint32(300)),
		radiusAttr(47, radiusUint32(10)),
		radiusAttr(48, radiusUint32(20)),
		radiusAttr(49, radiusUint32(1)),
		radiusAttr(50, []byte("multi-1")),
		radiusAttr(51, radiusUint32(2)),
		radiusAttr(52, radiusUint32(1)),
		radiusAttr(53, radiusUint32(1)),
		radiusAttr(55, radiusUint32(1766656800)),
		radiusAttr(61, radiusUint32(15)),
		radiusAttr(87, []byte("Gi1/0/1")),
	)
	received := time.Date(2026, 12, 25, 10, 1, 0, 0, time.UTC)
	record, err := ParsePacket(packet, net.ParseIP("192.0.2.1"), received)
	if err != nil {
		t.Fatalf("parse RADIUS accounting request: %v", err)
	}
	if record["radius.code"] != "ACCOUNTING_REQUEST" || record["radius.id"] != 42 ||
		record["radius.length"] != len(packet) {
		t.Fatalf("unexpected RADIUS header: %+v", record)
	}
	if record["time"] != "2025-12-25T10:00:00Z" || record["radius.event_timestamp"] != "2025-12-25T10:00:00Z" {
		t.Fatalf("unexpected RADIUS time: %+v", record)
	}
	if record["account"] != "alice" || record["mac"] != "00:00:5e:00:53:01" ||
		record["ip"] != "192.0.2.60" || record["source"] != "NAS-SH-1" {
		t.Fatalf("unexpected RADIUS identity mapping: %+v", record)
	}
	if record["radius.acct_status_type"] != "STOP" || record["radius.acct_session_id"] != "sess-1" ||
		record["radius.acct_session_time"] != 300 || record["radius.acct_terminate_cause"] != 1 {
		t.Fatalf("unexpected accounting fields: %+v", record)
	}
	if record["radius.acct_input_octets"] != int64(1<<32+1000) ||
		record["radius.acct_output_octets"] != int64(1<<32+2000) {
		t.Fatalf("unexpected octet counters: in=%v out=%v",
			record["radius.acct_input_octets"], record["radius.acct_output_octets"])
	}
	if record["radius.acct_input_gigawords"] != 1 || record["radius.acct_output_gigawords"] != 1 ||
		record["radius.nas_ip_address"] != "192.0.2.1" || record["radius.framed_ip_netmask"] != "255.255.255.0" {
		t.Fatalf("unexpected RADIUS network fields: %+v", record)
	}
	vendor, ok := record["radius.vendor_specific"].([]string)
	if !ok || len(vendor) != 2 {
		t.Fatalf("vendor_specific=%T %+v", record["radius.vendor_specific"], record["radius.vendor_specific"])
	}
	if record["radius.called_station_id"] != "00-00-5E-00-53-FF" ||
		record["radius.nas_port"] != 7 || record["radius.service_type"] != 2 ||
		record["radius.framed_protocol"] != 1 || record["radius.reply_message"] != "goodbye" ||
		record["radius.nas_port_type"] != 15 || record["radius.nas_port_id"] != "Gi1/0/1" ||
		record["radius.acct_multi_session_id"] != "multi-1" || record["radius.acct_link_count"] != 2 {
		t.Fatalf("unexpected RADIUS attributes: %+v", record)
	}
}

func TestParsePacketFallbacksAndNonMAC_STD_ING_01(t *testing.T) {
	packet := radiusPacket(AccountingRequestCode, 8, "radius-demo-secret-0123456789",
		radiusAttr(31, []byte("port-1")),
		radiusAttr(4, []byte{192, 0, 2, 5}),
		radiusAttr(40, radiusUint32(3)),
	)
	received := time.Date(2026, 12, 25, 11, 0, 0, 0, time.UTC)
	record, err := ParsePacket(packet, net.ParseIP("192.0.2.99"), received)
	if err != nil {
		t.Fatalf("parse RADIUS request: %v", err)
	}
	if _, exists := record["mac"]; exists {
		t.Fatalf("non-MAC calling station must not emit mac: %+v", record)
	}
	if record["radius.calling_station_id"] != "port-1" {
		t.Fatalf("calling_station_id=%v", record["radius.calling_station_id"])
	}
	if record["source"] != "192.0.2.5" {
		t.Fatalf("NAS IP fallback source=%v", record["source"])
	}
	if record["time"] != "2026-12-25T11:00:00Z" {
		t.Fatalf("received time fallback=%v", record["time"])
	}
	if record["radius.acct_status_type"] != "INTERIM_UPDATE" {
		t.Fatalf("acct_status_type=%v", record["radius.acct_status_type"])
	}
}

func TestParsePacketRejectsInvalid_STD_ING_01(t *testing.T) {
	if _, err := ParsePacket([]byte{4, 1, 0, 20}, nil, time.Now()); err == nil {
		t.Fatal("short packet must be rejected")
	}
	shortLength := radiusPacket(AccountingRequestCode, 1, "radius-demo-secret-0123456789")
	binary.BigEndian.PutUint16(shortLength[2:4], 10)
	if _, err := ParsePacket(shortLength, nil, time.Now()); err == nil {
		t.Fatal("length < 20 must be rejected")
	}
	tooLong := radiusPacket(AccountingRequestCode, 1, "radius-demo-secret-0123456789")
	binary.BigEndian.PutUint16(tooLong[2:4], uint16(len(tooLong)+5))
	if _, err := ParsePacket(tooLong, nil, time.Now()); err == nil {
		t.Fatal("length beyond packet must be rejected")
	}
	truncatedHeader := radiusPacket(AccountingRequestCode, 1, "")
	binary.BigEndian.PutUint16(truncatedHeader[2:4], uint16(len(truncatedHeader)+1))
	truncatedHeader = append(truncatedHeader, 1)
	if _, err := ParsePacket(truncatedHeader, nil, time.Now()); err == nil {
		t.Fatal("truncated attribute header must be rejected")
	}
	badLength := append(radiusPacket(AccountingRequestCode, 1, ""), 1, 1)
	binary.BigEndian.PutUint16(badLength[2:4], uint16(len(badLength)))
	if _, err := ParsePacket(badLength, nil, time.Now()); err == nil {
		t.Fatal("attribute length < 2 must be rejected")
	}
	overflow := radiusPacket(AccountingRequestCode, 1, "")
	overflow = append(overflow, 1, 10, 'a')
	binary.BigEndian.PutUint16(overflow[2:4], uint16(len(overflow)))
	if _, err := ParsePacket(overflow, nil, time.Now()); err == nil {
		t.Fatal("attribute exceeding packet length must be rejected")
	}
	attributes := make([][]byte, 0, maxRadiusAttributes+1)
	for index := 0; index < maxRadiusAttributes+1; index++ {
		attributes = append(attributes, radiusAttr(5, radiusUint32(uint32(index))))
	}
	many := radiusPacket(AccountingRequestCode, 1, "", attributes...)
	if _, err := ParsePacket(many, nil, time.Now()); err == nil {
		t.Fatal("too many attributes must be rejected")
	}
}
