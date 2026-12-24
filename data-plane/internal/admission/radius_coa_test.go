package admission

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestRadiusCoAPacketAuthenticatorsAndBadSecret(t *testing.T) {
	secret := []byte("unit-test-radius-secret-0123456789")
	request, err := EncodeRequest(CodeCoARequest, 7, []CoAAttribute{
		{Type: attrUserName, Value: []byte("tcgp-admission")},
		{Type: attrAcctSessionID, Value: []byte("adm-session-1")},
		{Type: attrTunnelPrivateGroupID, Value: []byte("999")},
	}, secret)
	if err != nil {
		t.Fatalf("encode request: %v", err)
	}
	packet, err := VerifyRequest(request, secret)
	if err != nil {
		t.Fatalf("verify request: %v", err)
	}
	parsed := parseCoARequest(packet)
	if parsed.Code != CodeCoARequest || parsed.SessionID != "adm-session-1" || parsed.VLAN != "999" {
		t.Fatalf("parsed request=%+v", parsed)
	}
	if _, err := VerifyRequest(request, []byte("wrong-secret-0123456789")); !errors.Is(err, ErrCoAProtocol) {
		t.Fatalf("wrong secret error=%v want ErrCoAProtocol", err)
	}
	tampered := append([]byte(nil), request...)
	tampered[len(tampered)-1] ^= 0xff
	if _, err := VerifyRequest(tampered, secret); !errors.Is(err, ErrCoAProtocol) {
		t.Fatalf("tampered request error=%v want ErrCoAProtocol", err)
	}
	response, err := EncodeResponse(CodeCoAACK, packet.Identifier, packet.Authenticator, nil, secret)
	if err != nil {
		t.Fatalf("encode response: %v", err)
	}
	verified, err := VerifyResponse(response, packet.Authenticator[:], secret)
	if err != nil || verified.Code != CodeCoAACK {
		t.Fatalf("verify response code=%d err=%v", verified.Code, err)
	}
	badResponse := append([]byte(nil), response...)
	badResponse[0] = CodeCoANAK
	if _, err := VerifyResponse(badResponse, packet.Authenticator[:], secret); !errors.Is(err, ErrCoAProtocol) {
		t.Fatalf("tampered response error=%v want ErrCoAProtocol", err)
	}
	if _, err := DecodePacket([]byte{1, 2, 3}); !errors.Is(err, ErrCoAProtocol) {
		t.Fatalf("short packet error=%v want ErrCoAProtocol", err)
	}
}

func TestRadiusCoAClientServerOverUDP(t *testing.T) {
	secret := []byte("unit-test-radius-secret-0123456789")
	var mu sync.Mutex
	received := []CoARequest{}
	server, err := NewCoAServer("", secret, func(_ context.Context, request CoARequest) error {
		mu.Lock()
		received = append(received, request)
		mu.Unlock()
		if request.SessionID == "deny-session" {
			return errors.New("nas rejected session")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- server.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		_ = server.Close()
		select {
		case <-done:
		case <-time.After(time.Second):
		}
	})

	client, err := NewCoAClient(server.Addr(), secret, 120*time.Millisecond, 1)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	if err := client.Send(ctx, CoARequest{
		Code: CodeCoARequest, SessionID: "adm-ok", NASID: "nas-sim", VLAN: "999",
	}); err != nil {
		t.Fatalf("send coa: %v", err)
	}
	if err := client.Send(ctx, CoARequest{
		Code: CodeDisconnectRequest, SessionID: "adm-ok", NASID: "nas-sim",
	}); err != nil {
		t.Fatalf("send disconnect: %v", err)
	}
	stats := client.Snapshot()
	if stats.Requests != 2 || stats.Acks != 2 {
		t.Fatalf("client stats=%+v", stats)
	}
	mu.Lock()
	if len(received) != 2 || received[0].VLAN != "999" || received[1].Code != CodeDisconnectRequest {
		t.Fatalf("received=%+v", received)
	}
	mu.Unlock()

	// NAS 拒绝返回 NAK，客户端映射为 ErrCoANAK。
	if err := client.Send(ctx, CoARequest{
		Code: CodeCoARequest, SessionID: "deny-session", VLAN: "999",
	}); !errors.Is(err, ErrCoANAK) {
		t.Fatalf("nak error=%v want ErrCoANAK", err)
	}
	server.SetFault(CoAFaultNAK)
	if err := client.Send(ctx, CoARequest{
		Code: CodeCoARequest, SessionID: "adm-ok", VLAN: "999",
	}); !errors.Is(err, ErrCoANAK) {
		t.Fatalf("forced nak error=%v want ErrCoANAK", err)
	}
	server.ClearFaults()
	server.SetFault(CoAFaultDrop)
	if err := client.Send(ctx, CoARequest{
		Code: CodeCoARequest, SessionID: "adm-ok", VLAN: "999",
	}); !errors.Is(err, ErrCoATimeout) {
		t.Fatalf("drop error=%v want ErrCoATimeout", err)
	}
	server.ClearFaults()

	// 错误共享密钥无法通过认证，客户端超时。
	wrongClient, err := NewCoAClient(server.Addr(), []byte("wrong-secret-0123456789"), 80*time.Millisecond, 1)
	if err != nil {
		t.Fatalf("new wrong client: %v", err)
	}
	if err := wrongClient.Send(ctx, CoARequest{
		Code: CodeCoARequest, SessionID: "adm-ok", VLAN: "999",
	}); !errors.Is(err, ErrCoATimeout) {
		t.Fatalf("wrong secret error=%v want timeout", err)
	}
}

func TestRadiusCoAPacketRoundTripLengths(t *testing.T) {
	secret := []byte("unit-test-radius-secret-0123456789")
	raw, err := EncodeRequest(CodeDisconnectRequest, 1, []CoAAttribute{
		{Type: attrAcctSessionID, Value: []byte("adm-0123456789")},
	}, secret)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	expectedLength := 20 + 2 + len("adm-0123456789")
	if len(raw) != expectedLength {
		t.Fatalf("length=%d want=%d", len(raw), expectedLength)
	}
	if !bytes.Equal(raw[2:4], []byte{byte(expectedLength >> 8), byte(expectedLength)}) {
		t.Fatalf("length field=%v", raw[2:4])
	}
}
