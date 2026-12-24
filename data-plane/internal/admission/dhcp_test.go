package admission

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestDHCPCodecRoundTrip(t *testing.T) {
	message := DHCPMessage{
		Op: dhcpOpRequest, HType: dhcpHTypeEther, XID: 0x12345678,
		Options: []DHCPOption{
			dhcpOption(dhcpOptionMessageType, []byte{dhcpMessageRequest}),
			dhcpOption(dhcpOptionClientID, []byte("device-hash")),
			dhcpOption(dhcpOptionRequestedIP, []byte{198, 51, 100, 10}),
		},
	}
	raw, err := EncodeDHCP(message)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	decoded, err := DecodeDHCP(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.XID != message.XID || decoded.Op != dhcpOpRequest {
		t.Fatalf("decoded header=%+v", decoded)
	}
	messageType, ok := decoded.messageType()
	if !ok || messageType != dhcpMessageRequest || decoded.clientID() != "device-hash" {
		t.Fatalf("decoded options type=%d ok=%v client=%q", messageType, ok, decoded.clientID())
	}
	if _, err := DecodeDHCP(raw[:100]); !errors.Is(err, ErrInvalid) {
		t.Fatalf("short packet error=%v want ErrInvalid", err)
	}
	broken := append([]byte(nil), raw...)
	broken[236] = 0
	if _, err := DecodeDHCP(broken); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad magic error=%v want ErrInvalid", err)
	}
}

func TestDHCPEnforcementForceRenewBlockAndRestoreOverUDP(t *testing.T) {
	scope := Scope{TenantID: "11111111-1111-4111-8111-111111111111", RegionID: "22222222-2222-4222-8222-222222222222"}
	now := func() time.Time { return time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC) }
	server, err := NewDHCPServer(scope, now)
	if err != nil {
		t.Fatalf("new dhcp server: %v", err)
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
	deviceHash := strings.Repeat("a", 64)
	client, err := NewDHCPClient(scope, deviceHash, server.Addr())
	if err != nil {
		t.Fatalf("new dhcp client: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	lease, err := client.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire lease: %v", err)
	}
	if !strings.HasPrefix(lease.Address, "198.51.100.") || lease.LeaseUntil.IsZero() {
		t.Fatalf("lease=%+v", lease)
	}
	view, err := server.Readback(scope, deviceHash)
	if err != nil || view.State != "ACTIVE" || view.Blocked || view.Address != lease.Address {
		t.Fatalf("initial readback=%+v err=%v", view, err)
	}

	// 阻断：策略置 BLOCKED 并发送 DHCPFORCERENEW；客户端重新 REQUEST 收到 NAK。
	if err := server.Enforce(ctx, scope, deviceHash, true); err != nil {
		t.Fatalf("block enforce: %v", err)
	}
	forced, err := client.WaitForForceRenew(ctx, 300*time.Millisecond)
	if err != nil || !forced {
		t.Fatalf("wait force renew(block)=%v err=%v", forced, err)
	}
	if _, err := client.Request(ctx); !errors.Is(err, ErrDHCPRejected) {
		t.Fatalf("request under block error=%v want ErrDHCPRejected", err)
	}
	view, err = server.Readback(scope, deviceHash)
	if err != nil || view.State != "BLOCKED" || !view.Blocked {
		t.Fatalf("blocked readback=%+v err=%v", view, err)
	}
	status := server.Status()
	if status.Blocked != 1 || status.ForceRenews != 1 || status.Naks < 1 {
		t.Fatalf("dhcp status=%+v", status)
	}

	// 恢复：解除阻断并再次 FORCERENEW；客户端重新 REQUEST 获得 ACK。
	if err := server.Enforce(ctx, scope, deviceHash, false); err != nil {
		t.Fatalf("restore enforce: %v", err)
	}
	forced, err = client.WaitForForceRenew(ctx, 300*time.Millisecond)
	if err != nil || !forced {
		t.Fatalf("wait force renew(restore)=%v err=%v", forced, err)
	}
	restored, err := client.Request(ctx)
	if err != nil {
		t.Fatalf("request after restore: %v", err)
	}
	if restored.Address != lease.Address {
		t.Fatalf("restored address=%s want=%s", restored.Address, lease.Address)
	}
	view, err = server.Readback(scope, deviceHash)
	if err != nil || view.State != "ACTIVE" || view.Blocked || view.Address != lease.Address {
		t.Fatalf("restored readback=%+v err=%v", view, err)
	}
}

func TestDHCPServerEnforceFaultsAreObservable(t *testing.T) {
	scope := Scope{TenantID: "11111111-1111-4111-8111-111111111111", RegionID: "22222222-2222-4222-8222-222222222222"}
	server, err := NewDHCPServer(scope, time.Now)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	t.Cleanup(func() { _ = server.Close() })
	deviceHash := strings.Repeat("b", 64)
	server.SetFaultPlan(DHCPFaultReject, DHCPFaultTimeout)
	if err := server.Enforce(context.Background(), scope, deviceHash, true); err == nil {
		t.Fatal("expected reject fault")
	}
	if err := server.Enforce(context.Background(), scope, deviceHash, true); err == nil {
		t.Fatal("expected timeout fault")
	}
	if err := server.Enforce(context.Background(), scope, deviceHash, false); err != nil {
		t.Fatalf("fault plan exhausted should succeed: %v", err)
	}
	if err := server.Enforce(context.Background(), Scope{TenantID: "other", RegionID: scope.RegionID}, deviceHash, true); !errors.Is(err, ErrForbidden) {
		t.Fatalf("scope mismatch error=%v want ErrForbidden", err)
	}
}
