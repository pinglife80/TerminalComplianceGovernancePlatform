package l3

import "testing"

const testPepper = "local-demo-pepper-0123456789abcdef"

func TestEncryptDecryptRoundTrip(t *testing.T) {
	ciphertext, err := Encrypt([]byte(testPepper), "finance-ws-014-01")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if string(ciphertext) == "finance-ws-014-01" {
		t.Fatal("ciphertext must not contain plaintext")
	}
	plaintext, err := Decrypt([]byte(testPepper), ciphertext)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if plaintext != "finance-ws-014-01" {
		t.Fatalf("plaintext = %q", plaintext)
	}
}

func TestEncryptRequiresStrongPepper(t *testing.T) {
	if _, err := Encrypt([]byte("short"), "value"); err == nil {
		t.Fatal("expected weak key error")
	}
}

func TestDecryptRejectsTamperedCiphertext(t *testing.T) {
	ciphertext, err := Encrypt([]byte(testPepper), "10.20.31.23")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	ciphertext[len(ciphertext)-1] ^= 0xff
	if _, err := Decrypt([]byte(testPepper), ciphertext); err == nil {
		t.Fatal("expected tampered ciphertext to fail")
	}
}

func TestMasks(t *testing.T) {
	if got := MaskHostname("finance-ws-014-01"); got != "fi***01" {
		t.Fatalf("MaskHostname = %q", got)
	}
	if got := MaskHostname(""); got != "***" {
		t.Fatalf("MaskHostname(empty) = %q", got)
	}
	if got := MaskIP("10.20.31.23"); got != "10.20.***.***" {
		t.Fatalf("MaskIP = %q", got)
	}
	if got := MaskMAC("00:11:22:33:44:55"); got != "00:11:22:**:**:**" {
		t.Fatalf("MaskMAC = %q", got)
	}
}
