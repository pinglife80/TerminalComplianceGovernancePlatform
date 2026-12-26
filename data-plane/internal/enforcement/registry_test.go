package enforcement

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type registryCustomAdapter struct{ Simulator *Simulator }

func (a *registryCustomAdapter) Capability(string) DeviceCapability {
	return a.Simulator.Capability("")
}
func (a *registryCustomAdapter) Apply(ctx context.Context, action Action) (ExecutionResult, error) {
	return a.Simulator.Apply(ctx, action)
}
func (a *registryCustomAdapter) Readback(ctx context.Context, device string) ([]ACLEntry, error) {
	return a.Simulator.Readback(ctx, device)
}
func (a *registryCustomAdapter) Rollback(ctx context.Context, action Action, snapshot []ACLEntry) error {
	return a.Simulator.Rollback(ctx, action, snapshot)
}

// FR-ENF-02 / NFR-EXT-01：设备执行适配器通过注册表按配置装配，未知或缺失配置 fail-closed。
func TestAdapterRegistryBuildsBuiltInsAndRejectsUnsupported(t *testing.T) {
	registry := NewAdapterRegistry()
	for _, name := range []string{"admission", "simulator", "vrp"} {
		if !containsString(registry.Names(), name) {
			t.Fatalf("built-in adapter %s missing from %v", name, registry.Names())
		}
	}
	adapter, err := registry.Build("simulator", AdapterDeps{})
	if err != nil || adapter == nil {
		t.Fatalf("build simulator: %v", err)
	}
	if _, err := registry.Build("", AdapterDeps{}); err == nil || !strings.Contains(err.Error(), "unsupported ENFORCEMENT_ADAPTER") {
		t.Fatalf("empty adapter must fail closed, got %v", err)
	}
	if _, err := registry.Build("cisco-ios", AdapterDeps{}); err == nil || !strings.Contains(err.Error(), "supported:") {
		t.Fatalf("unknown adapter must fail closed with supported list, got %v", err)
	}
	if _, err := registry.Build("simulator", AdapterDeps{SimulatorFault: "bogus"}); err == nil {
		t.Fatal("unsupported simulator fault must fail")
	}
	if _, err := registry.Build("admission", AdapterDeps{}); err == nil {
		t.Fatal("admission adapter without ADMISSION_ENABLED must fail")
	}
}

// G-07：ENFORCEMENT_ADAPTER=vrp 必须可通过配置文件/凭证/审计正确装配，缺失配置 fail-closed。
func TestAdapterRegistryBuildsVRPWithValidatedConfig(t *testing.T) {
	registry := NewAdapterRegistry()
	if _, err := registry.Build("vrp", AdapterDeps{}); err == nil {
		t.Fatal("vrp without config must fail closed")
	}
	config := VRPConfig{
		DeviceIDHash:       "hash-1",
		Address:            "192.0.2.10",
		Username:           "audit",
		PrivateKeyPath:     "/run/secrets/vrp_id_ed25519",
		HostKeyFingerprint: "SHA256:example",
		Interfaces:         []string{"GigabitEthernet0/0/1"},
	}
	adapter, err := registry.Build("vrp", AdapterDeps{
		VRPConfig: config,
		VRPAudit:  VRPAuditSinkFunc(func(VRPAuditEvent) {}),
		VRPTransportFactory: func(VRPConfig) (VRPTransport, error) {
			return nil, errors.New("fake transport unreachable")
		},
	})
	if err != nil {
		t.Fatalf("build vrp: %v", err)
	}
	vrp, ok := adapter.(*VRPAdapter)
	if !ok {
		t.Fatalf("expected *VRPAdapter, got %T", adapter)
	}
	capability := vrp.Capability("hash-1")
	if !capability.Readback || len(capability.ActionTypes) != 1 || capability.ActionTypes[0] != ActionPortIsolate {
		t.Fatalf("unexpected vrp capability: %+v", capability)
	}
	result, err := vrp.Apply(context.Background(), Action{
		TenantID: "tenant", RegionID: "region", DeviceIDHash: "hash-1",
		ActionType: ActionPortIsolate, Target: "GigabitEthernet0/0/1", RuleVersion: "v1",
	})
	if err == nil || result.Status == StatusSuccess {
		t.Fatalf("unreachable transport must fail, result=%+v err=%v", result, err)
	}
}

// G-12：新增厂商适配器可注册接入而无需修改编排核心。
func TestAdapterRegistryCustomVendorExtensionPoint(t *testing.T) {
	registry := NewAdapterRegistry()
	err := registry.Register("acme-switch", func(deps AdapterDeps) (Adapter, error) {
		return &registryCustomAdapter{Simulator: NewSimulator()}, nil
	})
	if err != nil {
		t.Fatalf("register custom adapter: %v", err)
	}
	if err := registry.Register("acme-switch", func(AdapterDeps) (Adapter, error) {
		return NewSimulator(), nil
	}); err == nil {
		t.Fatal("duplicate registration must fail")
	}
	adapter, err := registry.Build("ACME-SWITCH", AdapterDeps{})
	if err != nil || adapter == nil {
		t.Fatalf("build custom adapter: %v", err)
	}
	action := NormalizeAction(Action{
		TenantID: "tenant", RegionID: "region", DeviceIDHash: "device-hash",
		ActionType: ActionBlock, Target: "device", RuleVersion: "v1",
	}, time.Unix(0, 0).UTC())
	result, err := adapter.Apply(context.Background(), action)
	if err != nil || result.Status != StatusSuccess {
		t.Fatalf("custom adapter apply failed: result=%+v err=%v", result, err)
	}
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}
