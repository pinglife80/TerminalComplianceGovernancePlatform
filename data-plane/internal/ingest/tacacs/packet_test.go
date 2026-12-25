package tacacs

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func tacacsUint32(value uint32) []byte {
	buffer := make([]byte, 4)
	binary.BigEndian.PutUint32(buffer, value)
	return buffer
}

func buildAccountingBody(flags byte, user, port, remoteAddress string, args ...string) []byte {
	body := []byte{
		flags, 1, 15, 1, 1,
		byte(len(user)), byte(len(port)), byte(len(remoteAddress)), byte(len(args)),
	}
	body = append(body, []byte(user)...)
	body = append(body, []byte(port)...)
	body = append(body, []byte(remoteAddress)...)
	for _, arg := range args {
		body = append(body, byte(len(arg)))
		body = append(body, []byte(arg)...)
	}
	return body
}

func buildAccountingPacket(secret string, sessionID []byte, seqNo byte, body []byte) []byte {
	header := []byte{0xC0, 3, seqNo, 0}
	header = append(header, sessionID...)
	header = append(header, tacacsUint32(uint32(len(body)))...)
	encrypted := cryptBody(body, sessionID, secret, header[0], seqNo)
	return append(header, encrypted...)
}

func TestCryptBodyRoundTripAndInitialPad_STD_ING_01(t *testing.T) {
	secret := "tacacs-demo-secret-0123456789"
	sessionID := []byte{0x11, 0x22, 0x33, 0x44}
	body := []byte("0123456789abcdef0123456789abcdef0123456789")
	encrypted := cryptBody(body, sessionID, secret, 0xC0, 1)
	decrypted := cryptBody(encrypted, sessionID, secret, 0xC0, 1)
	if !bytes.Equal(decrypted, body) {
		t.Fatalf("round trip mismatch: %q", decrypted)
	}
	base := append(append(append([]byte(nil), sessionID...), []byte(secret)...), 0xC0, 1)
	firstPad := md5.Sum(base)
	for index := 0; index < 16; index++ {
		if encrypted[index] != body[index]^firstPad[index] {
			t.Fatalf("initial pad mismatch at %d", index)
		}
	}
	secondPad := md5.Sum(append(append([]byte(nil), firstPad[:]...), base...))
	for index := 0; index < 16; index++ {
		if encrypted[16+index] != body[16+index]^secondPad[index] {
			t.Fatalf("chained pad mismatch at %d", index)
		}
	}
}

func TestParseAccountingRequest_STD_ING_01(t *testing.T) {
	secret := "tacacs-demo-secret-0123456789"
	body := buildAccountingBody(0x02, "admin", "tty0", "192.0.2.77",
		"service=shell", "cmd=show running-config", "task_id=123",
		"start_time=1766656800", "elapsed_time=0")
	packet := buildAccountingPacket(secret, []byte{0x11, 0x22, 0x33, 0x44}, 1, body)
	received := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	record, err := ParseAccountingRequest(packet, secret, net.ParseIP("192.0.2.88"), received)
	if err != nil {
		t.Fatalf("parse TACACS+ accounting request: %v", err)
	}
	if record["time"] != "2026-12-25T09:00:00Z" || record["tacacs.type"] != "ACCOUNTING" ||
		record["tacacs.seq_no"] != uint64(1) || record["tacacs.header_flags"] != uint64(0) ||
		record["tacacs.flags"] != uint64(2) {
		t.Fatalf("unexpected TACACS+ header fields: %+v", record)
	}
	if record["tacacs.authen_method"] != uint64(1) || record["tacacs.priv_lvl"] != uint64(15) ||
		record["tacacs.authen_type"] != uint64(1) || record["tacacs.authen_service"] != uint64(1) {
		t.Fatalf("unexpected TACACS+ authentication fields: %+v", record)
	}
	if record["account"] != "admin" || record["tacacs.user"] != "admin" ||
		record["tacacs.port"] != "tty0" || record["tacacs.rem_addr"] != "192.0.2.77" ||
		record["source"] != "192.0.2.88" || record["tacacs.peer_ip"] != "192.0.2.88" {
		t.Fatalf("unexpected TACACS+ identity fields: %+v", record)
	}
	args, ok := record["tacacs.args"].([]string)
	if !ok || len(args) != 5 {
		t.Fatalf("args=%T %+v", record["tacacs.args"], record["tacacs.args"])
	}
	arguments, ok := record["tacacs.arguments"].(map[string]string)
	if !ok || arguments["service"] != "shell" || arguments["cmd"] != "show running-config" ||
		arguments["task_id"] != "123" {
		t.Fatalf("arguments=%+v", record["tacacs.arguments"])
	}
	if record["tacacs.service"] != "shell" || record["tacacs.cmd"] != "show running-config" ||
		record["tacacs.task_id"] != "123" || record["tacacs.start_time"] != "1766656800" ||
		record["tacacs.elapsed_time"] != "0" || record["tacacs.accounting_start"] != true {
		t.Fatalf("unexpected TACACS+ derived fields: %+v", record)
	}
	if _, exists := record["tacacs.accounting_stop"]; exists {
		t.Fatalf("start flag must not set stop: %+v", record)
	}
}

func TestParseAccountingRequestFlagsAndFallback_STD_ING_01(t *testing.T) {
	secret := "tacacs-demo-secret-0123456789"
	body := buildAccountingBody(0x04|0x01, "ops", "vty1", "198.51.100.9", "service=ppp")
	packet := buildAccountingPacket(secret, []byte{1, 2, 3, 4}, 2, body)
	record, err := ParseAccountingRequest(packet, secret, nil, time.Now().UTC())
	if err != nil {
		t.Fatalf("parse TACACS+ stop request: %v", err)
	}
	if record["tacacs.accounting_stop"] != true || record["tacacs.accounting_more"] != true ||
		record["source"] != "198.51.100.9" {
		t.Fatalf("unexpected TACACS+ stop flags/source: %+v", record)
	}
}

func TestParseAccountingRequestRejectsInvalid_STD_ING_01(t *testing.T) {
	secret := "tacacs-demo-secret-0123456789"
	sessionID := []byte{0x11, 0x22, 0x33, 0x44}
	valid := buildAccountingPacket(secret, sessionID, 1, buildAccountingBody(0x02, "admin", "tty0", "192.0.2.77", "service=shell"))
	if _, err := ParseAccountingRequest(valid[:8], secret, nil, time.Now()); err == nil {
		t.Fatal("short packet must be rejected")
	}
	if _, err := ParseAccountingRequest(valid, "", nil, time.Now()); err == nil {
		t.Fatal("empty secret must be rejected")
	}
	wrongSecret := buildAccountingPacket("wrong-tacacs-secret-0123456789", sessionID, 1,
		buildAccountingBody(0x02, "admin", "tty0", "192.0.2.77", "service=shell"))
	if _, err := ParseAccountingRequest(wrongSecret, secret, nil, time.Now()); err == nil {
		t.Fatal("wrong shared secret must not decrypt valid body")
	}
	unencrypted := append([]byte(nil), valid...)
	unencrypted[3] = 0x01
	if _, err := ParseAccountingRequest(unencrypted, secret, nil, time.Now()); err == nil {
		t.Fatal("unencrypted packet must be rejected")
	}
	badType := append([]byte(nil), valid...)
	badType[1] = 1
	if _, err := ParseAccountingRequest(badType, secret, nil, time.Now()); err == nil {
		t.Fatal("non-accounting packet must be rejected")
	}
	badVersion := append([]byte(nil), valid...)
	badVersion[0] = 0xB0
	if _, err := ParseAccountingRequest(badVersion, secret, nil, time.Now()); err == nil {
		t.Fatal("unsupported major version must be rejected")
	}
	badLength := append([]byte(nil), valid...)
	binary.BigEndian.PutUint32(badLength[8:12], uint32(len(valid)))
	if _, err := ParseAccountingRequest(badLength, secret, nil, time.Now()); err == nil {
		t.Fatal("body length mismatch must be rejected")
	}
	shortBody := buildAccountingPacket(secret, sessionID, 1, []byte{0x02, 1, 15, 1, 1, 1, 1, 1})
	if _, err := ParseAccountingRequest(shortBody, secret, nil, time.Now()); err == nil {
		t.Fatal("body shorter than 9 bytes must be rejected")
	}
	truncatedFields := buildAccountingPacket(secret, sessionID, 1,
		[]byte{0x02, 1, 15, 1, 1, 10, 0, 0, 0, 'a'})
	if _, err := ParseAccountingRequest(truncatedFields, secret, nil, time.Now()); err == nil {
		t.Fatal("truncated user field must be rejected")
	}
	badArg := []byte{0x02, 1, 15, 1, 1, 1, 0, 0, 1, 'a', 5, 'x'}
	if _, err := ParseAccountingRequest(buildAccountingPacket(secret, sessionID, 1, badArg), secret, nil, time.Now()); err == nil {
		t.Fatal("truncated argument must be rejected")
	}
	trailing := append(buildAccountingBody(0x02, "a", "", "", "k=v"), 0xff)
	if _, err := ParseAccountingRequest(buildAccountingPacket(secret, sessionID, 1, trailing), secret, nil, time.Now()); err == nil {
		t.Fatal("trailing body bytes must be rejected")
	}
	tooManyArgs := []byte{0x02, 1, 15, 1, 1, 0, 0, 0, maxArguments + 1}
	if _, err := ParseAccountingRequest(buildAccountingPacket(secret, sessionID, 1, tooManyArgs), secret, nil, time.Now()); err == nil {
		t.Fatal("too many arguments must be rejected")
	}
}
