package dhcp

import (
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func testDHCPPacket(op byte, mac net.HardwareAddr, options []byte) []byte {
	packet := make([]byte, 240)
	packet[0] = op
	packet[1] = 1
	packet[2] = 6
	packet[3] = 0
	binary.BigEndian.PutUint32(packet[4:8], 0x11223344)
	copy(packet[28:34], mac)
	binary.BigEndian.PutUint32(packet[236:240], dhcpCookie)
	return append(packet, options...)
}

func appendDHCPOption(buf []byte, code byte, value []byte) []byte {
	buf = append(buf, code, byte(len(value)))
	return append(buf, value...)
}

func TestParsePacketDiscover_STD_ING_01(t *testing.T) {
	mac, _ := net.ParseMAC("00:00:5e:00:53:01")
	options := []byte{}
	options = appendDHCPOption(options, 53, []byte{1})
	options = appendDHCPOption(options, 12, []byte("PC-01"))
	options = appendDHCPOption(options, 55, []byte{1, 3, 6, 15, 119})
	options = appendDHCPOption(options, 60, []byte("MSFT 5.0"))
	options = appendDHCPOption(options, 61, []byte{1, 0, 0, 0x5e, 0, 0x53, 0x01})
	options = appendDHCPOption(options, 50, []byte{192, 0, 2, 50})
	options = append(options, 255)
	received := time.Date(2026, 12, 25, 1, 2, 3, 0, time.UTC)
	record, err := ParsePacket(testDHCPPacket(1, mac, options), net.ParseIP("192.0.2.1"), received)
	if err != nil {
		t.Fatalf("parse DHCP discover: %v", err)
	}
	if record["dhcp.op"] != "REQUEST" || record["dhcp.message_type"] != "DISCOVER" ||
		record["dhcp.xid"] != "0x11223344" || record["dhcp.htype"] != 1 {
		t.Fatalf("unexpected discover header: %+v", record)
	}
	if record["mac"] != "00:00:5e:00:53:01" || record["dhcp.chaddr"] != "00:00:5e:00:53:01" {
		t.Fatalf("unexpected DHCP mac mapping: %+v", record)
	}
	if record["hostname"] != "PC-01" {
		t.Fatalf("hostname option not mapped: %+v", record)
	}
	if record["dhcp.option55"] != "1,3,6,15,119" || record["dhcp.vendor_class"] != "MSFT 5.0" {
		t.Fatalf("unexpected DHCP options: %+v", record)
	}
	if record["dhcp.client_id"] != "0100005e005301" {
		t.Fatalf("client id=%v", record["dhcp.client_id"])
	}
	if record["dhcp.requested_ip"] != "192.0.2.50" {
		t.Fatalf("requested ip=%v", record["dhcp.requested_ip"])
	}
	if record["ip"] != "192.0.2.1" {
		t.Fatalf("remote address must be used when yiaddr/ciaddr absent, got %v", record["ip"])
	}
	if record["time"] != "2026-12-25T01:02:03Z" {
		t.Fatalf("unexpected time: %v", record["time"])
	}
	if _, exists := record["dhcp.yiaddr"]; exists {
		t.Fatalf("zero yiaddr must not be emitted: %+v", record)
	}
}

func TestParsePacketAckReply_STD_ING_01(t *testing.T) {
	mac, _ := net.ParseMAC("00:00:5e:00:53:02")
	options := []byte{}
	options = appendDHCPOption(options, 53, []byte{5})
	options = appendDHCPOption(options, 51, []byte{0, 0, 14, 16})
	options = appendDHCPOption(options, 54, []byte{192, 0, 2, 1})
	options = appendDHCPOption(options, 58, []byte{0, 0, 7, 8})
	options = appendDHCPOption(options, 59, []byte{0, 0, 12, 78})
	options = appendDHCPOption(options, 12, []byte("LAPTOP-01"))
	options = appendDHCPOption(options, 81, []byte{0x00, 0x00, 0x00, 'l', 'a', 'b', '.', 'e', 'x', 'a', 'm', 'p', 'l', 'e'})
	options = append(options, 255)
	packet := testDHCPPacket(2, mac, options)
	copy(packet[16:20], []byte{192, 0, 2, 60})
	copy(packet[24:28], []byte{10, 0, 0, 1})
	received := time.Date(2026, 12, 25, 2, 0, 0, 0, time.UTC)
	record, err := ParsePacket(packet, net.ParseIP("10.0.0.2"), received)
	if err != nil {
		t.Fatalf("parse DHCP ack: %v", err)
	}
	if record["dhcp.op"] != "REPLY" || record["dhcp.message_type"] != "ACK" {
		t.Fatalf("unexpected reply header: %+v", record)
	}
	if record["ip"] != "192.0.2.60" || record["dhcp.yiaddr"] != "192.0.2.60" {
		t.Fatalf("yiaddr must take precedence: %+v", record)
	}
	if record["dhcp.giaddr"] != "10.0.0.1" || record["dhcp.server_id"] != "192.0.2.1" {
		t.Fatalf("unexpected relay/server fields: %+v", record)
	}
	if record["dhcp.lease_time"] != 3600 || record["dhcp.renewal_time"] != 1800 ||
		record["dhcp.rebinding_time"] != 3150 {
		t.Fatalf("unexpected lease timers: %+v", record)
	}
	if record["hostname"] != "LAPTOP-01" || record["dhcp.fqdn"] != "lab.example" {
		t.Fatalf("unexpected host fields: %+v", record)
	}
}

func TestParsePacketHardwareAddressAndNoMessageType_STD_ING_01(t *testing.T) {
	packet := testDHCPPacket(1, []byte{1, 2, 3, 4, 5, 6}, []byte{255})
	packet[2] = 4
	record, err := ParsePacket(packet, nil, time.Now().UTC())
	if err != nil {
		t.Fatalf("parse short hardware address: %v", err)
	}
	if record["dhcp.haddr"] != "01020304" {
		t.Fatalf("haddr=%v", record["dhcp.haddr"])
	}
	if _, exists := record["mac"]; exists {
		t.Fatalf("non-ethernet hlen must not emit mac: %+v", record)
	}
	if record["dhcp.message_type_absent"] != true {
		t.Fatalf("missing message type should be flagged: %+v", record)
	}
}

func TestParsePacketRejectsInvalid_STD_ING_01(t *testing.T) {
	mac, _ := net.ParseMAC("00:00:5e:00:53:01")
	valid := testDHCPPacket(1, mac, []byte{255})
	if _, err := ParsePacket(valid[:100], net.IPv4zero, time.Now()); err == nil {
		t.Fatal("short packet must be rejected")
	}
	badCookie := append([]byte(nil), valid...)
	badCookie[239] ^= 0xff
	if _, err := ParsePacket(badCookie, net.IPv4zero, time.Now()); err == nil {
		t.Fatal("bad magic cookie must be rejected")
	}
	badHeader := append([]byte(nil), valid...)
	badHeader[2] = 0
	if _, err := ParsePacket(badHeader, net.IPv4zero, time.Now()); err == nil {
		t.Fatal("invalid hlen must be rejected")
	}
	badHops := append([]byte(nil), valid...)
	badHops[3] = maxDHCPHops + 1
	if _, err := ParsePacket(badHops, net.IPv4zero, time.Now()); err == nil {
		t.Fatal("invalid hops must be rejected")
	}
	for name, options := range map[string][]byte{
		"truncated length":     {53, 1},
		"truncated value":      {53, 2, 1},
		"bad message length":   {53, 2, 1, 2},
		"unknown message type": {53, 1, 99},
	} {
		if _, err := ParsePacket(testDHCPPacket(1, mac, options), net.IPv4zero, time.Now()); err == nil {
			t.Fatalf("option case %s must be rejected", name)
		}
	}
}
