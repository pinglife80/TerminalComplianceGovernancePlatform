package admission

import (
	"context"
	"strings"
	"testing"
)

func TestAdmissionStatePersistsAcrossRestart(t *testing.T) {
	store := NewMemoryStateStore()
	service1, _, _ := newTestService(t, func(options *Options) {
		options.StateStore = store
	})
	ctx := context.Background()
	acceptedDevice := deviceHash("a")
	if result, err := service1.IngestEvent(ctx, testScope,
		admissionEvent("evt-persist-ok", MethodMAB, acceptedDevice)); err != nil || !result.Accepted {
		t.Fatalf("ingest accepted=%+v err=%v", result, err)
	}
	client, err := NewDHCPClient(testScope, acceptedDevice, service1.dhcp.Addr())
	if err != nil {
		t.Fatalf("dhcp client: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	lease, err := client.Acquire(ctx)
	if err != nil {
		t.Fatalf("dhcp acquire: %v", err)
	}

	rejectedDevice := deviceHash("b")
	service1.nac.(*NACSimulator).InjectFault(rejectedDevice, simFaultAuthFailed, 1)
	if result, err := service1.IngestEvent(ctx, testScope,
		admissionEvent("evt-persist-reject", MethodDot1X, rejectedDevice)); err != nil || result.Accepted {
		t.Fatalf("ingest rejected=%+v err=%v", result, err)
	}

	// 模拟数据面重启：新服务从同一持久化存储加载状态。
	service2, _, _ := newTestService(t, func(options *Options) {
		options.StateStore = store
	})
	view, err := service2.GetSession(ctx, testScope, acceptedDevice)
	if err != nil || view.State != StateAuthorized || view.VLAN != "100" ||
		view.DHCPLease.State != "ACTIVE" || view.DHCPLease.Address != lease.Address {
		t.Fatalf("restored accepted view=%+v err=%v lease=%s", view, err, lease.Address)
	}
	replay, err := service2.IngestEvent(ctx, testScope,
		admissionEvent("evt-persist-ok", MethodMAB, acceptedDevice))
	if err != nil || !replay.Replayed || !replay.Accepted || replay.Session.VLAN != "100" {
		t.Fatalf("replayed event=%+v err=%v", replay, err)
	}
	rejectedView, err := service2.GetSession(ctx, testScope, rejectedDevice)
	if err != nil || rejectedView.State != StateRejected || !rejectedView.DHCPLease.Blocked {
		t.Fatalf("restored rejected view=%+v err=%v", rejectedView, err)
	}

	// 重启后恢复路径仍可把被阻断会话恢复为授权并解除 DHCP 阻断。
	restored, err := service2.Restore(ctx, testScope, rejectedDevice)
	if err != nil || !restored.Restored || restored.Session.State != StateAuthorized ||
		restored.Session.VLAN != "100" || restored.Session.DHCPLease.Blocked {
		t.Fatalf("restore after restart=%+v err=%v", restored, err)
	}
}

func TestRestoreStateRejectsInvalidPayload(t *testing.T) {
	service, _, _ := newTestService(t)
	if err := service.restoreState([]byte("{bad")); err == nil {
		t.Fatalf("invalid json must fail")
	}
	raw, err := service.exportState()
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if !strings.Contains(string(raw), `"version":1`) {
		t.Fatalf("state missing version: %s", raw)
	}
	if strings.Contains(string(raw), "radius") || strings.Contains(string(raw), "secret") {
		t.Fatalf("state must not contain secret material: %s", raw)
	}
}
