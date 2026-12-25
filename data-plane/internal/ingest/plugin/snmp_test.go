package plugin

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func snmpTestTLV(tag byte, content []byte) []byte {
	if len(content) < 128 {
		return append([]byte{tag, byte(len(content))}, content...)
	}
	var length []byte
	for remaining := len(content); remaining > 0; remaining >>= 8 {
		length = append([]byte{byte(remaining)}, length...)
	}
	result := []byte{tag, 0x80 | byte(len(length))}
	result = append(result, length...)
	return append(result, content...)
}

func snmpTestInt(value int64) []byte {
	if value == 0 {
		return snmpTestTLV(0x02, []byte{0})
	}
	var buffer []byte
	for unsigned := uint64(value); unsigned > 0; unsigned >>= 8 {
		buffer = append([]byte{byte(unsigned)}, buffer...)
	}
	if buffer[0]&0x80 != 0 {
		buffer = append([]byte{0}, buffer...)
	}
	return snmpTestTLV(0x02, buffer)
}

func snmpTestUint(tag byte, value uint64) []byte {
	if value == 0 {
		return snmpTestTLV(tag, []byte{0})
	}
	var buffer []byte
	for ; value > 0; value >>= 8 {
		buffer = append([]byte{byte(value)}, buffer...)
	}
	return snmpTestTLV(tag, buffer)
}

func snmpTestOID(dotted string) []byte {
	parts := strings.Split(dotted, ".")
	numbers := make([]uint64, 0, len(parts))
	for _, part := range parts {
		var value uint64
		for _, char := range part {
			value = value*10 + uint64(char-'0')
		}
		numbers = append(numbers, value)
	}
	encode := func(value uint64) []byte {
		if value == 0 {
			return []byte{0}
		}
		var chunks []byte
		for ; value > 0; value >>= 7 {
			chunks = append([]byte{byte(value & 0x7f)}, chunks...)
		}
		for index := 0; index < len(chunks)-1; index++ {
			chunks[index] |= 0x80
		}
		return chunks
	}
	encoded := encode(numbers[0]*40 + numbers[1])
	for _, number := range numbers[2:] {
		encoded = append(encoded, encode(number)...)
	}
	return snmpTestTLV(0x06, encoded)
}

func snmpTestSeq(items ...[]byte) []byte {
	var content []byte
	for _, item := range items {
		content = append(content, item...)
	}
	return snmpTestTLV(0x30, content)
}

func snmpTestVarbind(oid string, value []byte) []byte {
	return snmpTestSeq(snmpTestOID(oid), value)
}

func snmpTestVarbinds() []byte {
	return snmpTestSeq(
		snmpTestVarbind("1.3.6.1.2.1.1.3.0", snmpTestUint(0x43, 100)),
		snmpTestVarbind("1.3.6.1.6.3.1.1.4.1.0", snmpTestOID("1.3.6.1.4.1.9999.1.0")),
		snmpTestVarbind("1.3.6.1.2.1.1.5.0", snmpTestTLV(0x04, []byte("Switch-1"))),
		snmpTestVarbind("1.3.6.1.2.1.1.1.0", snmpTestTLV(0x04, []byte("Linux switch"))),
	)
}

func snmpTestTrapPacket(community string) []byte {
	pdu := snmpTestTLV(0xA7, append(append(append(snmpTestInt(1), snmpTestInt(0)...), snmpTestInt(0)...), snmpTestVarbinds()...))
	return snmpTestSeq(snmpTestInt(1), snmpTestTLV(0x04, []byte(community)), pdu)
}

func snmpTestV3Packet(user string) []byte {
	header := snmpTestSeq(snmpTestInt(1), snmpTestInt(65507), snmpTestTLV(0x04, []byte{0}), snmpTestInt(3))
	usm := snmpTestSeq(
		snmpTestTLV(0x04, []byte("engine")), snmpTestInt(1), snmpTestInt(2),
		snmpTestTLV(0x04, []byte(user)), snmpTestTLV(0x04, nil), snmpTestTLV(0x04, nil),
	)
	scoped := snmpTestSeq(
		snmpTestTLV(0x04, []byte("ctx-engine")), snmpTestTLV(0x04, []byte("ctx-name")),
		snmpTestTLV(0xA7, append(append(append(snmpTestInt(2), snmpTestInt(0)...), snmpTestInt(0)...), snmpTestVarbinds()...)),
	)
	return snmpTestSeq(snmpTestInt(3), header, snmpTestTLV(0x04, usm), scoped)
}

func TestSNMPTrapPluginReceiveAuthHotUpdateAndValidation_STD_ING_01(t *testing.T) {
	addr := freeUDPAddr(t)
	handler := &capturePluginHandler{}
	instance := NewSNMPTrapPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"udpAddr": addr, "community": "public", "v3User": "trapuser", "sourceId": "snmp-plugin-v1",
	}); err != nil {
		t.Fatalf("initialize snmp plugin: %v", err)
	}
	if err := instance.Initialize(map[string]any{"community": "public"}); err == nil {
		t.Fatal("missing udpAddr must fail initialization")
	}
	if err := instance.Initialize(map[string]any{"udpAddr": addr}); err == nil {
		t.Fatal("missing community/v3User must fail initialization")
	}
	if err := instance.Initialize(map[string]any{"udpAddr": addr, "sourceId": ""}); err == nil {
		t.Fatal("empty sourceId must fail initialization")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()

	deadline := time.Now().Add(2 * time.Second)
	for handler.count() == 0 && time.Now().Before(deadline) {
		conn, err := net.Dial("udp", addr)
		if err == nil {
			_, _ = conn.Write(snmpTestTrapPacket("public"))
			_ = conn.Close()
		}
		time.Sleep(20 * time.Millisecond)
	}
	if handler.count() == 0 {
		t.Fatalf("snmp plugin did not deliver event, startErr=%v", startErr)
	}
	handler.mu.Lock()
	event := handler.events[0]
	handler.mu.Unlock()
	if event.SourceID != "snmp-plugin-v1" || event.SourceType != ingest.SourceTypeSNMP ||
		event.Protocol != "snmp-udp" || event.Metadata["format"] != "snmp_trap" || event.EventID == "" {
		t.Fatalf("unexpected SNMP raw event: %+v", event)
	}
	var payload map[string]any
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		t.Fatalf("decode SNMP payload: %v", err)
	}
	if payload["snmp.version"] != "v2c" || payload["snmp.trap_oid"] != "1.3.6.1.4.1.9999.1.0" ||
		payload["sysname"] != "Switch-1" || payload["source"] != "Switch-1" {
		t.Fatalf("unexpected SNMP payload: %+v", payload)
	}
	if strings.Contains(string(event.Payload), "public") {
		t.Fatalf("community must not leak in payload: %s", event.Payload)
	}

	// 团体字错误与 v3 用户名不匹配的报文被丢弃。
	before := handler.count()
	badConn, err := net.Dial("udp", addr)
	if err != nil {
		t.Fatalf("dial udp for bad snmp packet: %v", err)
	}
	_, _ = badConn.Write(snmpTestTrapPacket("wrong-community"))
	_, _ = badConn.Write(snmpTestV3Packet("other-user"))
	_ = badConn.Close()
	time.Sleep(150 * time.Millisecond)
	if handler.count() != before {
		t.Fatalf("unauthorized SNMP packets must be dropped, before=%d after=%d", before, handler.count())
	}

	// v3 noAuthNoPriv 用户名匹配时可接收。
	deadline = time.Now().Add(2 * time.Second)
	v3Received := false
	for time.Now().Before(deadline) && !v3Received {
		conn, err := net.Dial("udp", addr)
		if err == nil {
			_, _ = conn.Write(snmpTestV3Packet("trapuser"))
			_ = conn.Close()
		}
		time.Sleep(20 * time.Millisecond)
		handler.mu.Lock()
		for _, item := range handler.events {
			if strings.Contains(string(item.Payload), `"snmp.version":"v3"`) {
				v3Received = true
			}
		}
		handler.mu.Unlock()
	}
	if !v3Received {
		t.Fatal("snmp plugin did not accept matching v3 noAuthNoPriv user")
	}

	// 热更新 sourceId 重启监听。
	if err := instance.UpdateConfig(map[string]any{
		"udpAddr": addr, "community": "public", "v3User": "trapuser", "sourceId": "snmp-plugin-v2",
	}); err != nil {
		t.Fatalf("update snmp config: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	updated := false
	for time.Now().Before(deadline) && !updated {
		conn, err := net.Dial("udp", addr)
		if err == nil {
			_, _ = conn.Write(snmpTestTrapPacket("public"))
			_ = conn.Close()
		}
		time.Sleep(20 * time.Millisecond)
		handler.mu.Lock()
		for _, item := range handler.events {
			if item.SourceID == "snmp-plugin-v2" {
				updated = true
			}
		}
		handler.mu.Unlock()
	}
	if !updated {
		t.Fatal("snmp plugin hot update did not switch sourceId")
	}
	if err := instance.UpdateConfig(map[string]any{"udpAddr": addr}); err == nil {
		t.Fatal("missing community/v3User must be rejected on hot update")
	}
	cancel()
	select {
	case err := <-startErr:
		if err != nil {
			t.Fatalf("snmp plugin start returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("snmp plugin did not stop")
	}
}

func snmpTestTLVHeader(data []byte, offset int) (byte, int, int) {
	tag := data[offset]
	lengthByte := int(data[offset+1])
	headerLength := 2
	length := lengthByte
	if lengthByte&0x80 != 0 {
		count := lengthByte & 0x7f
		length = 0
		for index := 0; index < count; index++ {
			length = (length << 8) | int(data[offset+2+index])
		}
		headerLength = 2 + count
	}
	return tag, offset + headerLength, offset + headerLength + length
}

func snmpTestLocalizedKey(passphrase string, engineID []byte) []byte {
	digest := sha256.New()
	remaining := 1048576
	for remaining > 0 {
		chunk := passphrase
		if len(chunk) > remaining {
			chunk = chunk[:remaining]
		}
		_, _ = digest.Write([]byte(chunk))
		remaining -= len(chunk)
	}
	ku := digest.Sum(nil)
	digest = sha256.New()
	_, _ = digest.Write(ku)
	_, _ = digest.Write(engineID)
	_, _ = digest.Write(ku)
	return digest.Sum(nil)
}

func snmpTestAuthPrivPacket(
	user string, engineID []byte, boots, engineTime int64, authPass, privPass string,
) []byte {
	const authParamLength = 24
	salt := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	scoped := snmpTestSeq(
		snmpTestTLV(0x04, []byte("ctx-engine")), snmpTestTLV(0x04, []byte("ctx-name")),
		snmpTestTLV(0xA7, append(append(append(
			snmpTestInt(2), snmpTestInt(0)...), snmpTestInt(0)...), snmpTestVarbinds()...)),
	)
	block, err := aes.NewCipher(snmpTestLocalizedKey(privPass, engineID)[:aes.BlockSize])
	if err != nil {
		panic(err)
	}
	iv := make([]byte, aes.BlockSize)
	binary.BigEndian.PutUint32(iv[0:4], uint32(boots))
	binary.BigEndian.PutUint32(iv[4:8], uint32(engineTime))
	copy(iv[8:16], salt)
	encrypted := make([]byte, len(scoped))
	cipher.NewCFBEncrypter(block, iv).XORKeyStream(encrypted, scoped)
	header := snmpTestSeq(
		snmpTestInt(1), snmpTestInt(65507), snmpTestTLV(0x04, []byte{0x03}), snmpTestInt(3),
	)
	usm := snmpTestSeq(
		snmpTestTLV(0x04, engineID), snmpTestInt(boots), snmpTestInt(engineTime),
		snmpTestTLV(0x04, []byte(user)), snmpTestTLV(0x04, make([]byte, authParamLength)),
		snmpTestTLV(0x04, salt),
	)
	packet := snmpTestSeq(snmpTestInt(3), header, snmpTestTLV(0x04, usm), snmpTestTLV(0x04, encrypted))
	_, rootStart, _ := snmpTestTLVHeader(packet, 0)
	_, _, versionEnd := snmpTestTLVHeader(packet, rootStart)
	_, _, headerEnd := snmpTestTLVHeader(packet, versionEnd)
	_, securityStart, _ := snmpTestTLVHeader(packet, headerEnd)
	_, usmStart, _ := snmpTestTLVHeader(packet, securityStart)
	offset := usmStart
	for index := 0; index < 4; index++ {
		_, _, offset = snmpTestTLVHeader(packet, offset)
	}
	_, authStart, authEnd := snmpTestTLVHeader(packet, offset)
	mac := hmac.New(sha256.New, snmpTestLocalizedKey(authPass, engineID))
	_, _ = mac.Write(packet)
	copy(packet[authStart:authEnd], mac.Sum(nil)[:authParamLength])
	return packet
}

func TestSNMPTrapPluginAuthPriv_USM_STD_ING_01(t *testing.T) {
	addr := freeUDPAddr(t)
	for name, invalid := range map[string]map[string]any{
		"auth protocol without pass": {
			"udpAddr": addr, "v3User": "privuser", "v3AuthProtocol": "SHA256",
		},
		"short auth passphrase": {
			"udpAddr": addr, "v3User": "privuser", "v3AuthPassphrase": "short",
		},
		"auth passphrase without user": {
			"udpAddr": addr, "v3AuthPassphrase": "authpass123",
		},
		"priv protocol without pass": {
			"udpAddr": addr, "v3User": "privuser", "v3AuthPassphrase": "authpass123",
			"v3PrivProtocol": "AES",
		},
		"priv passphrase without auth": {
			"udpAddr": addr, "v3User": "privuser", "v3PrivPassphrase": "privpass123",
		},
		"short priv passphrase": {
			"udpAddr": addr, "v3User": "privuser", "v3AuthPassphrase": "authpass123",
			"v3PrivPassphrase": "short",
		},
		"unsupported auth protocol": {
			"udpAddr": addr, "v3User": "privuser", "v3AuthPassphrase": "authpass123",
			"v3AuthProtocol": "DES",
		},
		"unsupported priv protocol": {
			"udpAddr": addr, "v3User": "privuser", "v3AuthPassphrase": "authpass123",
			"v3PrivPassphrase": "privpass123", "v3PrivProtocol": "AES256",
		},
	} {
		instance := NewSNMPTrapPlugin(nil)
		if err := instance.Initialize(invalid); err == nil {
			t.Fatalf("%s: invalid SNMP v3 config must fail initialization", name)
		}
	}

	for name, valid := range map[string]map[string]any{
		"SHA224-DES": {
			"udpAddr": addr, "v3User": "privuser", "v3AuthProtocol": "SHA-224",
			"v3AuthPassphrase": "authpass123", "v3PrivProtocol": "DES", "v3PrivPassphrase": "privpass123",
		},
		"SHA384-3DES": {
			"udpAddr": addr, "v3User": "privuser", "v3AuthProtocol": "SHA384",
			"v3AuthPassphrase": "authpass123", "v3PrivProtocol": "3DES", "v3PrivPassphrase": "privpass123",
		},
	} {
		if err := NewSNMPTrapPlugin(nil).Initialize(valid); err != nil {
			t.Fatalf("%s: valid SNMP v3 config must initialize: %v", name, err)
		}
	}

	handler := &capturePluginHandler{}
	instance := NewSNMPTrapPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"udpAddr": addr, "v3User": "privuser", "v3AuthProtocol": "SHA256",
		"v3AuthPassphrase": "authpass123", "v3PrivProtocol": "AES", "v3PrivPassphrase": "privpass123",
		"sourceId": "snmp-authpriv",
	}); err != nil {
		t.Fatalf("initialize SNMP authPriv plugin: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()
	engineID := []byte("engine-authpriv-1")
	send := func(packet []byte) {
		conn, err := net.Dial("udp", addr)
		if err == nil {
			_, _ = conn.Write(packet)
			_ = conn.Close()
		}
	}
	waitForCondition(t, 3*time.Second, func() bool {
		send(snmpTestAuthPrivPacket("privuser", engineID, 4, 20, "authpass123", "privpass123"))
		return handler.count() >= 1
	}, "SNMP v3 authPriv trap was not delivered")
	handler.mu.Lock()
	first := handler.events[0]
	handler.mu.Unlock()
	if first.SourceID != "snmp-authpriv" || first.Protocol != "snmp-udp" {
		t.Fatalf("unexpected authPriv raw event: %+v", first)
	}
	var payload map[string]any
	if err := json.Unmarshal(first.Payload, &payload); err != nil {
		t.Fatalf("decode authPriv payload: %v", err)
	}
	if payload["snmp.version"] != "v3" || payload["snmp.user_name"] != "privuser" ||
		payload["sysname"] != "Switch-1" || payload["snmp.trap_oid"] != "1.3.6.1.4.1.9999.1.0" {
		t.Fatalf("unexpected authPriv payload: %+v", payload)
	}
	if strings.Contains(string(first.Payload), "authpass123") ||
		strings.Contains(string(first.Payload), "privpass123") {
		t.Fatalf("USM passphrases must not leak in payload: %s", first.Payload)
	}

	// 等待可能重复发送的合法报文全部处理完毕，再统计非法报文应被丢弃。
	time.Sleep(150 * time.Millisecond)
	before := handler.count()
	send(snmpTestAuthPrivPacket("privuser", engineID, 4, 20, "authpass123", "wrongpriv123"))
	send(snmpTestAuthPrivPacket("privuser", engineID, 4, 20, "wrongauth1234", "privpass123"))
	send(snmpTestAuthPrivPacket("privuser", engineID, 3, 20, "authpass123", "privpass123"))
	time.Sleep(150 * time.Millisecond)
	if handler.count() != before {
		t.Fatalf("invalid authPriv packets must be dropped: before=%d after=%d", before, handler.count())
	}

	waitForCondition(t, 3*time.Second, func() bool {
		send(snmpTestAuthPrivPacket("privuser", engineID, 4, 25, "authpass123", "privpass123"))
		return handler.count() > before
	}, "authPriv packet with advancing engine time was not delivered")

	if err := instance.UpdateConfig(map[string]any{
		"udpAddr": addr, "v3User": "privuser", "v3AuthProtocol": "SHA256",
		"v3AuthPassphrase": "aaaaaaaaaaaa", "v3PrivProtocol": "AES", "v3PrivPassphrase": "bbbbbbbbbbbb",
		"sourceId": "snmp-authpriv-v2",
	}); err != nil {
		t.Fatalf("hot update SNMP authPriv config: %v", err)
	}
	waitForCondition(t, 3*time.Second, func() bool {
		send(snmpTestAuthPrivPacket("privuser", engineID, 4, 30, "aaaaaaaaaaaa", "bbbbbbbbbbbb"))
		handler.mu.Lock()
		defer handler.mu.Unlock()
		for _, event := range handler.events {
			if event.SourceID == "snmp-authpriv-v2" {
				return true
			}
		}
		return false
	}, "hot updated SNMP authPriv credentials were not applied")
	cancel()
	select {
	case err := <-startErr:
		if err != nil {
			t.Fatalf("snmp plugin start returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("snmp plugin did not stop")
	}
}
