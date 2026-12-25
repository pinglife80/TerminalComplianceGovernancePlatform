package snmp

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"net"
	"testing"
	"time"
)

type usmPacketOptions struct {
	flags              byte
	user               string
	authProtocol       string
	authPassphrase     string
	privProtocol       string
	privPassphrase     string
	engineID           []byte
	engineBoots        int64
	engineTime         int64
	salt               []byte
	authOverride       []byte
	privParamsOverride []byte
}

func usmTestHash(name string) func() hash.Hash {
	normalized, err := NormalizeAuthProtocol(name)
	if err != nil {
		panic(err)
	}
	switch normalized {
	case AuthProtocolMD5:
		return md5.New
	case AuthProtocolSHA:
		return sha1.New
	case AuthProtocolSHA256:
		return sha256.New
	default:
		return sha512.New
	}
}

func buildUSMPacket(t *testing.T, packetOptions usmPacketOptions) []byte {
	t.Helper()
	scoped := berSequence(
		berOctet("ctx-engine"), berOctet("ctx-name"),
		berTLV(pduTagTrapV2, joinBER(berInt(202), berInt(0), berInt(0), snmpTrapVarbinds())),
	)
	messageData := scoped
	salt := packetOptions.salt
	if len(salt) == 0 {
		salt = []byte{1, 2, 3, 4, 5, 6, 7, 8}
	}
	if packetOptions.flags&0x02 != 0 {
		key := localizedKey(usmTestHash(packetOptions.authProtocol), packetOptions.privPassphrase, packetOptions.engineID)
		block, err := aes.NewCipher(key[:aes.BlockSize])
		if err != nil {
			t.Fatalf("init AES for test packet: %v", err)
		}
		iv := make([]byte, aes.BlockSize)
		binary.BigEndian.PutUint32(iv[0:4], uint32(packetOptions.engineBoots))
		binary.BigEndian.PutUint32(iv[4:8], uint32(packetOptions.engineTime))
		copy(iv[8:16], salt)
		ciphertext := make([]byte, len(scoped))
		cipher.NewCFBEncrypter(block, iv).XORKeyStream(ciphertext, scoped)
		messageData = berTLV(berTagOctetString, ciphertext)
	}
	authParams := packetOptions.authOverride
	if authParams == nil {
		paramLength := 0
		if packetOptions.flags&0x01 != 0 {
			_, paramLength, _ = authAlgorithm(packetOptions.authProtocol)
		}
		authParams = make([]byte, paramLength)
	}
	privParams := packetOptions.privParamsOverride
	if privParams == nil && packetOptions.flags&0x02 != 0 {
		privParams = salt
	}
	usm := berSequence(
		berOctetBytes(packetOptions.engineID), berInt(packetOptions.engineBoots), berInt(packetOptions.engineTime),
		berOctet(packetOptions.user), berOctetBytes(authParams), berOctetBytes(privParams),
	)
	header := berSequence(
		berInt(1), berInt(65507), berTLV(berTagOctetString, []byte{packetOptions.flags}), berInt(usmSecurityModel),
	)
	packet := berSequence(berInt(3), header, berOctetBytes(usm), messageData)
	if packetOptions.flags&0x01 != 0 && packetOptions.authOverride == nil {
		root, next, err := parseBER(packet, 0, 0)
		if err != nil || next != len(packet) {
			t.Fatalf("parse built USM packet: next=%d err=%v", next, err)
		}
		securityParameters := root.children[2]
		usmParsed, _, err := parseBERAt(securityParameters.data, 0, 0, securityParameters.dataStart)
		if err != nil {
			t.Fatalf("parse built USM params: %v", err)
		}
		authField := usmParsed.children[4]
		newHash := usmTestHash(packetOptions.authProtocol)
		key := localizedKey(newHash, packetOptions.authPassphrase, packetOptions.engineID)
		zeroed := append([]byte(nil), packet...)
		for index := authField.dataStart; index < authField.dataStart+len(authField.data); index++ {
			zeroed[index] = 0
		}
		mac := hmac.New(newHash, key)
		_, _ = mac.Write(zeroed)
		sum := mac.Sum(nil)
		copy(packet[authField.dataStart:authField.dataStart+len(authField.data)], sum[:len(authField.data)])
	}
	return packet
}

func TestUSMLocalizedKeyVectors_STD_ING_01(t *testing.T) {
	engineID, _ := hex.DecodeString("000000000000000000000002")
	cases := map[string]struct {
		newHash  func() hash.Hash
		expected string
	}{
		"MD5": {md5.New, "526f5eed9fcce26f8964c2930787d82b"},
		"SHA": {sha1.New, "6695febc9288e36282235fc7151f128497b38f3f"},
	}
	for name, item := range cases {
		got := hex.EncodeToString(localizedKey(item.newHash, "maplesyrup", engineID))
		if got != item.expected {
			t.Fatalf("%s localized key=%s, want %s", name, got, item.expected)
		}
	}
}

func TestNormalizeUSMProtocols_STD_ING_01(t *testing.T) {
	authCases := map[string]string{
		"": AuthProtocolSHA, "sha": AuthProtocolSHA, "SHA1": AuthProtocolSHA, " md5 ": AuthProtocolMD5,
		"SHA-256": AuthProtocolSHA256, "sha512": AuthProtocolSHA512,
	}
	for input, expected := range authCases {
		got, err := NormalizeAuthProtocol(input)
		if err != nil || got != expected {
			t.Fatalf("NormalizeAuthProtocol(%q)=%q err=%v, want %q", input, got, err, expected)
		}
	}
	if _, err := NormalizeAuthProtocol("DES"); err == nil {
		t.Fatal("unsupported auth protocol must be rejected")
	}
	privCases := map[string]string{"": PrivProtocolAES, "aes": PrivProtocolAES, "AES128": PrivProtocolAES}
	for input, expected := range privCases {
		got, err := NormalizePrivProtocol(input)
		if err != nil || got != expected {
			t.Fatalf("NormalizePrivProtocol(%q)=%q err=%v, want %q", input, got, err, expected)
		}
	}
	if _, err := NormalizePrivProtocol("DES"); err == nil {
		t.Fatal("unsupported priv protocol must be rejected")
	}
}

func TestParseTrapSecuredV3AuthNoPriv_STD_ING_01(t *testing.T) {
	received := time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC)
	engineID := []byte("engine-1")
	for _, protocol := range []string{AuthProtocolMD5, AuthProtocolSHA, AuthProtocolSHA256, AuthProtocolSHA512} {
		packet := buildUSMPacket(t, usmPacketOptions{
			flags: 0x01, user: "trapuser", authProtocol: protocol, authPassphrase: "authpass123",
			engineID: engineID, engineBoots: 3, engineTime: 120,
		})
		security := Security{
			V3User: "trapuser", V3AuthProtocol: protocol, V3AuthPassphrase: "authpass123",
		}
		message, err := ParseTrapSecured(packet, net.ParseIP("192.0.2.60"), received, security)
		if err != nil {
			t.Fatalf("%s authNoPriv parse failed: %v", protocol, err)
		}
		if !message.Authenticated || message.Encrypted || message.Version != "v3" ||
			message.UserName != "trapuser" || message.EngineBoots != 3 || message.EngineTime != 120 ||
			string(message.EngineID) != "engine-1" {
			t.Fatalf("%s unexpected auth context: %+v", protocol, message)
		}
		if message.Record["snmp.sys_name"] != "Switch-1" || message.Record["snmp.version"] != "v3" ||
			message.Record["snmp.pdu_type"] != "TRAP_V2" {
			t.Fatalf("%s unexpected record: %+v", protocol, message.Record)
		}

		wrongPass := security
		wrongPass.V3AuthPassphrase = "wrongpass123"
		if _, err := ParseTrapSecured(packet, nil, received, wrongPass); err == nil {
			t.Fatalf("%s wrong passphrase must be rejected", protocol)
		}
		wrongUser := security
		wrongUser.V3User = "other-user"
		if _, err := ParseTrapSecured(packet, nil, received, wrongUser); err == nil {
			t.Fatalf("%s wrong user must be rejected", protocol)
		}
		missingAuth := Security{V3User: "trapuser"}
		if _, err := ParseTrapSecured(packet, nil, received, missingAuth); err == nil {
			t.Fatalf("%s auth packet without configured passphrase must be rejected", protocol)
		}
		tampered := append([]byte(nil), packet...)
		tampered[len(tampered)-1] ^= 0x01
		if _, err := ParseTrapSecured(tampered, nil, received, security); err == nil {
			t.Fatalf("%s tampered packet must fail authentication", protocol)
		}
		otherProtocol := AuthProtocolMD5
		if protocol == AuthProtocolMD5 {
			otherProtocol = AuthProtocolSHA
		}
		protocolMismatch := security
		protocolMismatch.V3AuthProtocol = otherProtocol
		if _, err := ParseTrapSecured(packet, nil, received, protocolMismatch); err == nil {
			t.Fatalf("%s protocol mismatch must be rejected", protocol)
		}
	}
}

func TestParseTrapSecuredV3AuthPriv_STD_ING_01(t *testing.T) {
	received := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	engineID := []byte("engine-priv-1")
	security := Security{
		V3User: "privuser", V3AuthProtocol: AuthProtocolSHA256, V3AuthPassphrase: "authpass123",
		V3PrivProtocol: PrivProtocolAES, V3PrivPassphrase: "privpass123",
	}
	packet := buildUSMPacket(t, usmPacketOptions{
		flags: 0x03, user: "privuser", authProtocol: AuthProtocolSHA256, authPassphrase: "authpass123",
		privProtocol: PrivProtocolAES, privPassphrase: "privpass123",
		engineID: engineID, engineBoots: 5, engineTime: 10,
	})
	message, err := ParseTrapSecured(packet, net.ParseIP("192.0.2.61"), received, security)
	if err != nil {
		t.Fatalf("parse authPriv: %v", err)
	}
	if !message.Authenticated || !message.Encrypted || message.Version != "v3" ||
		message.Record["snmp.sys_name"] != "Switch-1" || message.Record["snmp.context_name"] != "ctx-name" {
		t.Fatalf("unexpected authPriv message: %+v", message)
	}
	wrongPriv := security
	wrongPriv.V3PrivPassphrase = "wrongpriv123"
	if _, err := ParseTrapSecured(packet, nil, received, wrongPriv); err == nil {
		t.Fatal("wrong priv passphrase must be rejected")
	}
	missingPriv := security
	missingPriv.V3PrivPassphrase = ""
	missingPriv.V3PrivProtocol = ""
	if _, err := ParseTrapSecured(packet, nil, received, missingPriv); err == nil {
		t.Fatal("missing priv passphrase must be rejected")
	}
	authNoPriv := buildUSMPacket(t, usmPacketOptions{
		flags: 0x01, user: "privuser", authProtocol: AuthProtocolSHA256, authPassphrase: "authpass123",
		engineID: engineID, engineBoots: 5, engineTime: 10,
	})
	if _, err := ParseTrapSecured(authNoPriv, nil, received, security); err == nil {
		t.Fatal("authNoPriv packet must not downgrade when privacy configured")
	}
	authNoPrivSecurity := security
	authNoPrivSecurity.V3PrivPassphrase = ""
	authNoPrivSecurity.V3PrivProtocol = ""
	if _, err := ParseTrapSecured(authNoPriv, nil, received, authNoPrivSecurity); err != nil {
		t.Fatalf("authNoPriv with matching auth security must pass: %v", err)
	}
	privOnly := buildUSMPacket(t, usmPacketOptions{
		flags: 0x02, user: "privuser", authProtocol: AuthProtocolSHA256, authPassphrase: "authpass123",
		privProtocol: PrivProtocolAES, privPassphrase: "privpass123",
		engineID: engineID, engineBoots: 5, engineTime: 10,
	})
	if _, err := ParseTrapSecured(privOnly, nil, received, security); err == nil {
		t.Fatal("privacy without authentication must be rejected")
	}
	badSalt := buildUSMPacket(t, usmPacketOptions{
		flags: 0x03, user: "privuser", authProtocol: AuthProtocolSHA256, authPassphrase: "authpass123",
		privProtocol: PrivProtocolAES, privPassphrase: "privpass123",
		engineID: engineID, engineBoots: 5, engineTime: 10,
		privParamsOverride: []byte{1, 2, 3, 4},
		salt:               []byte{1, 2, 3, 4},
	})
	if _, err := ParseTrapSecured(badSalt, nil, received, security); err == nil {
		t.Fatal("invalid privacy parameter length must be rejected")
	}
	badAuthParams := buildUSMPacket(t, usmPacketOptions{
		flags: 0x01, user: "privuser", authProtocol: AuthProtocolSHA256, authPassphrase: "authpass123",
		engineID: engineID, engineBoots: 5, engineTime: 10,
		authOverride: []byte{1, 2, 3, 4, 5},
	})
	if _, err := ParseTrapSecured(badAuthParams, nil, received, authNoPrivSecurity); err == nil {
		t.Fatal("invalid auth parameter length must be rejected")
	}
}

func TestParseTrapSecuredV2CCommunity_STD_ING_01(t *testing.T) {
	received := time.Date(2026, 12, 25, 9, 30, 0, 0, time.UTC)
	packet := snmpV2CMPacket(1, "public")
	message, err := ParseTrapSecured(packet, nil, received, Security{Community: "public"})
	if err != nil || message.Record["snmp.sys_name"] != "Switch-1" {
		t.Fatalf("v2c community match failed: message=%+v err=%v", message, err)
	}
	if _, err := ParseTrapSecured(packet, nil, received, Security{Community: "private"}); err == nil {
		t.Fatal("v2c community mismatch must be rejected")
	}
	if _, err := ParseTrapSecured(packet, nil, received, Security{}); err == nil {
		t.Fatal("empty configured community must reject v2c")
	}
}

func TestUSMClockTimeliness_STD_ING_01(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	clock := NewUSMClock()
	engineID := []byte("engine-1")
	if err := clock.Check(nil, 1, 1, now); err == nil {
		t.Fatal("empty engine ID must be rejected")
	}
	if err := clock.Check(engineID, -1, 1, now); err == nil {
		t.Fatal("negative boots must be rejected")
	}
	if err := clock.Check(engineID, 1, 10, now); err != nil {
		t.Fatalf("first sight must be accepted: %v", err)
	}
	if err := clock.Check(engineID, 1, 100, now); err != nil {
		t.Fatalf("advancing engine time within window must be accepted: %v", err)
	}
	if err := clock.Check(engineID, 1, 300, now); err == nil {
		t.Fatal("engine time beyond window must be rejected")
	}
	if err := clock.Check(engineID, 1, 50, now); err != nil {
		t.Fatalf("small regression within window must be accepted: %v", err)
	}
	if err := clock.Check(engineID, 0, 50, now); err == nil {
		t.Fatal("boots regression must be rejected")
	}
	if err := clock.Check(engineID, 2, 1, now); err != nil {
		t.Fatalf("boots increment must be accepted: %v", err)
	}
	otherEngine := []byte("engine-2")
	if err := clock.Check(otherEngine, 1, 10, now); err != nil {
		t.Fatalf("independent engine must be accepted: %v", err)
	}
}
