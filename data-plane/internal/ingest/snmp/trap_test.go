package snmp

import (
	"net"
	"strings"
	"testing"
	"time"
)

func joinBER(parts ...[]byte) []byte {
	var result []byte
	for _, part := range parts {
		result = append(result, part...)
	}
	return result
}

func berTLV(tag byte, content []byte) []byte {
	if len(content) < 128 {
		return append([]byte{tag, byte(len(content))}, content...)
	}
	var length []byte
	remaining := len(content)
	for remaining > 0 {
		length = append([]byte{byte(remaining)}, length...)
		remaining >>= 8
	}
	result := []byte{tag, 0x80 | byte(len(length))}
	result = append(result, length...)
	return append(result, content...)
}

func berInt(value int64) []byte {
	if value == 0 {
		return berTLV(berTagInteger, []byte{0})
	}
	var buffer []byte
	unsigned := uint64(value)
	for unsigned > 0 {
		buffer = append([]byte{byte(unsigned)}, buffer...)
		unsigned >>= 8
	}
	if buffer[0]&0x80 != 0 {
		buffer = append([]byte{0}, buffer...)
	}
	return berTLV(berTagInteger, buffer)
}

func berUint(tag byte, value uint64) []byte {
	if value == 0 {
		return berTLV(tag, []byte{0})
	}
	var buffer []byte
	for value > 0 {
		buffer = append([]byte{byte(value)}, buffer...)
		value >>= 8
	}
	return berTLV(tag, buffer)
}

func berOID(dotted string) []byte {
	parts := strings.Split(dotted, ".")
	numbers := make([]uint64, 0, len(parts))
	for _, part := range parts {
		var value uint64
		for _, char := range part {
			value = value*10 + uint64(char-'0')
		}
		numbers = append(numbers, value)
	}
	combined := numbers[0]*40 + numbers[1]
	encoded := encodeBase128(combined)
	for _, number := range numbers[2:] {
		encoded = append(encoded, encodeBase128(number)...)
	}
	return berTLV(berTagOID, encoded)
}

func encodeBase128(value uint64) []byte {
	if value == 0 {
		return []byte{0}
	}
	var chunks []byte
	for value > 0 {
		chunks = append([]byte{byte(value & 0x7F)}, chunks...)
		value >>= 7
	}
	for index := 0; index < len(chunks)-1; index++ {
		chunks[index] |= 0x80
	}
	return chunks
}

func berOctet(text string) []byte {
	return berTLV(berTagOctetString, []byte(text))
}

func berOctetBytes(data []byte) []byte {
	return berTLV(berTagOctetString, data)
}

func berSequence(items ...[]byte) []byte {
	var content []byte
	for _, item := range items {
		content = append(content, item...)
	}
	return berTLV(berTagSequence, content)
}

func snmpVarbind(oid string, value []byte) []byte {
	return berSequence(berOID(oid), value)
}

func snmpTrapVarbinds() []byte {
	return berSequence(
		snmpVarbind(oidSysUpTime, berUint(berTagTimeTicks, 100)),
		snmpVarbind(oidSnmpTrapOID, berOID("1.3.6.1.4.1.9999.1.0")),
		snmpVarbind(oidSysName, berOctet("Switch-1")),
		snmpVarbind(oidSysDescr, berOctet("Linux switch 1.0")),
		snmpVarbind("1.3.6.1.2.1.2.2.1.4.1", berOctet("Gi0/1")),
	)
}

func snmpV2CMPacket(version int64, community string) []byte {
	pdu := berTLV(pduTagTrapV2, joinBER(berInt(101), berInt(0), berInt(0), snmpTrapVarbinds()))
	return berSequence(berInt(version), berOctet(community), pdu)
}

func snmpV3Message(flags byte, user string, encrypted bool) []byte {
	header := berSequence(berInt(1), berInt(65507), berTLV(berTagOctetString, []byte{flags}), berInt(usmSecurityModel))
	usm := berSequence(
		berOctet("engine-1"), berInt(1), berInt(2), berOctet(user),
		berTLV(berTagOctetString, nil), berTLV(berTagOctetString, nil),
	)
	scoped := berSequence(
		berOctet("ctx-engine"), berOctet("ctx-name"),
		berTLV(pduTagTrapV2, joinBER(berInt(202), berInt(0), berInt(0), snmpTrapVarbinds())),
	)
	messageData := scoped
	if encrypted {
		messageData = berTLV(berTagOctetString, []byte{1, 2, 3})
	}
	return berSequence(berInt(3), header, berOctetBytes(usm), messageData)
}

func TestParseTrapV2C_STD_ING_01(t *testing.T) {
	received := time.Date(2026, 12, 25, 5, 0, 0, 0, time.UTC)
	message, err := ParseTrap(snmpV2CMPacket(1, "public"), net.ParseIP("192.0.2.20"), received)
	if err != nil {
		t.Fatalf("parse v2c trap: %v", err)
	}
	if message.Version != "v2c" || message.Community != "public" {
		t.Fatalf("unexpected auth context: %+v", message)
	}
	record := message.Record
	if record["snmp.version"] != "v2c" || record["snmp.pdu_type"] != "TRAP_V2" ||
		record["snmp.request_id"] != int64(101) || record["snmp.sys_uptime"] != uint64(100) {
		t.Fatalf("unexpected trap header fields: %+v", record)
	}
	if record["snmp.trap_oid"] != "1.3.6.1.4.1.9999.1.0" ||
		record["snmp.sys_name"] != "Switch-1" || record["snmp.sys_descr"] != "Linux switch 1.0" {
		t.Fatalf("unexpected trap system fields: %+v", record)
	}
	if record["sysname"] != "Switch-1" || record["source"] != "Switch-1" ||
		record["snmp.peer_ip"] != "192.0.2.20" {
		t.Fatalf("unexpected trap identity fields: %+v", record)
	}
	varbinds, ok := record["snmp.varbinds"].(map[string]any)
	if !ok || len(varbinds) != 5 || varbinds["1.3.6.1.2.1.2.2.1.4.1"] != "Gi0/1" {
		t.Fatalf("unexpected varbinds: %T %+v", record["snmp.varbinds"], record["snmp.varbinds"])
	}
	if _, exists := record["snmp.community"]; exists {
		t.Fatalf("community must not be exposed in event fields: %+v", record)
	}
}

func TestParseTrapV1AndInform_STD_ING_01(t *testing.T) {
	received := time.Date(2026, 12, 25, 6, 0, 0, 0, time.UTC)
	pdu := berTLV(pduTagTrapV1, joinBER(
		berOID("1.3.6.1.4.1.9999"),
		berTLV(berTagIPAddress, []byte{192, 0, 2, 30}),
		berInt(2), berInt(7),
		berUint(berTagTimeTicks, 500),
		berSequence(snmpVarbind(oidSysName, berOctet("Legacy-1"))),
	))
	packet := berSequence(berInt(0), berOctet("public"), pdu)
	message, err := ParseTrap(packet, net.ParseIP("192.0.2.40"), received)
	if err != nil {
		t.Fatalf("parse v1 trap: %v", err)
	}
	record := message.Record
	if message.Version != "v1" || record["snmp.pdu_type"] != "TRAP_V1" ||
		record["snmp.trap_enterprise"] != "1.3.6.1.4.1.9999" ||
		record["snmp.generic_trap"] != int64(2) || record["snmp.specific_trap"] != int64(7) ||
		record["snmp.sys_uptime"] != uint64(500) || record["source"] != "Legacy-1" ||
		record["sysname"] != "Legacy-1" {
		t.Fatalf("unexpected v1 trap: %+v", record)
	}

	inform := berTLV(pduTagInformRequest, joinBER(berInt(303), berInt(0), berInt(0), snmpTrapVarbinds()))
	packet = berSequence(berInt(1), berOctet("public"), inform)
	message, err = ParseTrap(packet, nil, received)
	if err != nil {
		t.Fatalf("parse inform request: %v", err)
	}
	if message.Record["snmp.pdu_type"] != "INFORM_REQUEST" || message.Record["snmp.request_id"] != int64(303) {
		t.Fatalf("unexpected inform: %+v", message.Record)
	}
}

func TestParseTrapV3NoAuthNoPrivAndRejectsAuthPriv_STD_ING_01(t *testing.T) {
	received := time.Date(2026, 12, 25, 7, 0, 0, 0, time.UTC)
	message, err := ParseTrap(snmpV3Message(0, "trapuser", false), net.ParseIP("192.0.2.50"), received)
	if err != nil {
		t.Fatalf("parse v3 noAuthNoPriv trap: %v", err)
	}
	record := message.Record
	if message.Version != "v3" || message.UserName != "trapuser" || message.Community != "" {
		t.Fatalf("unexpected v3 context: %+v", message)
	}
	if record["snmp.version"] != "v3" || record["snmp.user_name"] != "trapuser" ||
		record["snmp.context_name"] != "ctx-name" || record["snmp.pdu_type"] != "TRAP_V2" ||
		record["snmp.trap_oid"] != "1.3.6.1.4.1.9999.1.0" || record["source"] != "Switch-1" {
		t.Fatalf("unexpected v3 trap: %+v", record)
	}
	for name, packet := range map[string][]byte{
		"auth flag":      snmpV3Message(0x01, "trapuser", false),
		"priv flag":      snmpV3Message(0x02, "trapuser", false),
		"encrypted data": snmpV3Message(0, "trapuser", true),
	} {
		if _, err := ParseTrap(packet, nil, received); err == nil {
			t.Fatalf("v3 case %s must be rejected", name)
		}
	}
}

func TestParseTrapRejectsInvalidBER_STD_ING_01(t *testing.T) {
	valid := snmpV2CMPacket(1, "public")
	if _, err := ParseTrap(append(append([]byte(nil), valid...), 0), nil, time.Now()); err == nil {
		t.Fatal("trailing bytes must be rejected")
	}
	if _, err := ParseTrap([]byte{0x30, 0x80, 0x00, 0x00}, nil, time.Now()); err == nil {
		t.Fatal("indefinite BER length must be rejected")
	}
	if _, err := ParseTrap([]byte{0x30, 0x05, 0x02, 0x01, 0x00}, nil, time.Now()); err == nil {
		t.Fatal("truncated BER value must be rejected")
	}
	if _, err := ParseTrap(berSequence(berInt(1), berOctet("public"), berTLV(0xA0, nil)), nil, time.Now()); err == nil {
		t.Fatal("unsupported PDU type must be rejected")
	}
	if _, err := ParseTrap(berSequence(berInt(2), berOctet("public"), berTLV(pduTagTrapV2, nil)), nil, time.Now()); err == nil {
		t.Fatal("unsupported SNMP version must be rejected")
	}
	badVarbind := berSequence(
		berInt(1), berOctet("public"),
		berTLV(pduTagTrapV2, joinBER(
			berInt(1), berInt(0), berInt(0),
			berSequence(berSequence(berOID(oidSysName))),
		)),
	)
	if _, err := ParseTrap(badVarbind, nil, time.Now()); err == nil {
		t.Fatal("malformed varbind must be rejected")
	}
	deep := berTLV(berTagSequence, nil)
	for index := 0; index < berMaxDepth+2; index++ {
		deep = berSequence(deep)
	}
	if _, err := ParseTrap(deep, nil, time.Now()); err == nil {
		t.Fatal("excessive BER nesting must be rejected")
	}
}

func TestParseBEROIDMultiByteFirstSubID_STD_ING_01(t *testing.T) {
	encoded := encodeBase128(2*40 + 999)
	encoded = append(encoded, encodeBase128(3)...)
	value := berValue{tag: berTagOID, data: encoded}
	oid, err := parseBEROID(value)
	if err != nil {
		t.Fatalf("parse multi-byte OID: %v", err)
	}
	if oid != "2.999.3" {
		t.Fatalf("oid=%q, want 2.999.3", oid)
	}
	if _, err := parseBEROID(berValue{tag: berTagOID, data: []byte{0x81}}); err == nil {
		t.Fatal("incomplete base128 OID must be rejected")
	}
	if number, err := parseBERInteger(berValue{tag: berTagInteger, data: []byte{0xff}}); err != nil || number != -1 {
		t.Fatalf("negative integer=%d err=%v", number, err)
	}
	if _, err := decodeBERValue(berValue{tag: berTagIPAddress, data: []byte{1, 2, 3}}); err == nil {
		t.Fatal("invalid IpAddress length must be rejected")
	}
}
