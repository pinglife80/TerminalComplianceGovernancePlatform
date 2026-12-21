package enforcement_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/enforcement"
)

const (
	vrpTestDeviceHash = "device-hash"
	vrpTestInterface  = "GigabitEthernet0/0/1"
	vrpSystemView     = "Enter system view, return user view with Ctrl+Z.\n[DEMO]\n"
	vrpInterfaceView  = "[DEMO-GigabitEthernet0/0/1]\n"
	vrpUserView       = "<DEMO>\n"
)

func vrpReadCommand() string {
	return "display current-configuration interface " + vrpTestInterface
}

type fakeVRPTransport struct {
	mu        sync.Mutex
	responses map[string][]string
	errors    map[string]error
	commands  []string
	closed    bool
}

func newFakeVRPTransport() *fakeVRPTransport {
	return &fakeVRPTransport{
		responses: make(map[string][]string),
		errors:    make(map[string]error),
	}
}

func (f *fakeVRPTransport) queue(command string, outputs ...string) {
	f.responses[command] = append(f.responses[command], outputs...)
}

func (f *fakeVRPTransport) fail(command string, err error) {
	f.errors[command] = err
}

func (f *fakeVRPTransport) Run(ctx context.Context, command string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commands = append(f.commands, command)
	if err := f.errors[command]; err != nil {
		return "", err
	}
	outputs := f.responses[command]
	if len(outputs) == 0 {
		return "", nil
	}
	f.responses[command] = outputs[1:]
	return outputs[0], nil
}

func (f *fakeVRPTransport) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}

func (f *fakeVRPTransport) commandList() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.commands...)
}

type recordingVRPSink struct {
	mu     sync.Mutex
	events []enforcement.VRPAuditEvent
}

func (s *recordingVRPSink) Record(event enforcement.VRPAuditEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event)
}

func (s *recordingVRPSink) snapshot() []enforcement.VRPAuditEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]enforcement.VRPAuditEvent(nil), s.events...)
}

func newVRPTestAdapter(t *testing.T, fake *fakeVRPTransport, sink enforcement.VRPAuditSink) *enforcement.VRPAdapter {
	t.Helper()
	options := []enforcement.VRPOption{
		enforcement.WithVRPTransportFactory(func(enforcement.VRPConfig) (enforcement.VRPTransport, error) {
			return fake, nil
		}),
	}
	if sink != nil {
		options = append(options, enforcement.WithVRPAuditSink(sink))
	}
	adapter, err := enforcement.NewVRPAdapter(enforcement.VRPConfig{
		DeviceIDHash:       vrpTestDeviceHash,
		Address:            "127.0.0.1",
		Username:           "test-user",
		PrivateKeyPath:     "/tmp/test-key",
		HostKeyFingerprint: "SHA256:test",
		Interfaces:         []string{vrpTestInterface},
	}, options...)
	if err != nil {
		t.Fatalf("new adapter: %v", err)
	}
	return adapter
}

func vrpTestAction(kind enforcement.ActionType) enforcement.Action {
	return enforcement.NormalizeAction(enforcement.Action{
		TenantID:     "tenant",
		RegionID:     "region",
		DeviceIDHash: vrpTestDeviceHash,
		ActionType:   kind,
		Target:       vrpTestInterface,
		RuleVersion:  "rules-1",
	}, time.Unix(0, 0))
}

func queueVRPShutdown(t *testing.T, fake *fakeVRPTransport) {
	t.Helper()
	fake.queue(vrpReadCommand(), readVRPFixture(t, "interface-config-up.txt"))
	fake.queue("system-view", vrpSystemView)
	fake.queue("interface "+vrpTestInterface, vrpInterfaceView)
	fake.queue("shutdown", vrpInterfaceView)
	fake.queue("return", vrpUserView)
	fake.queue(vrpReadCommand(), readVRPFixture(t, "interface-config-shutdown.txt"))
}

func assertVRPCommands(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("commands = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("command[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestVRPAdapterCapability(t *testing.T) {
	adapter := newVRPTestAdapter(t, newFakeVRPTransport(), nil)
	capability := adapter.Capability(vrpTestDeviceHash)
	if !capability.Readback {
		t.Fatal("readback capability is false")
	}
	if len(capability.ActionTypes) != 1 || capability.ActionTypes[0] != enforcement.ActionPortIsolate {
		t.Fatalf("action types = %v", capability.ActionTypes)
	}
}

func TestVRPAdapterApplyShutdown(t *testing.T) {
	fake := newFakeVRPTransport()
	fake.queue(vrpReadCommand(), readVRPFixture(t, "interface-config-up.txt"))
	fake.queue("system-view", vrpSystemView)
	fake.queue("interface "+vrpTestInterface, vrpInterfaceView)
	fake.queue("shutdown", vrpInterfaceView)
	fake.queue("return", vrpUserView)
	fake.queue(vrpReadCommand(), readVRPFixture(t, "interface-config-shutdown.txt"))
	adapter := newVRPTestAdapter(t, fake, nil)

	result, err := adapter.Apply(context.Background(), vrpTestAction(enforcement.ActionPortIsolate))
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if !result.OK() || !result.Changed {
		t.Fatalf("result = %+v", result)
	}
	if result.ErrorKind != enforcement.ErrorKindNone {
		t.Fatalf("error kind = %s", result.ErrorKind)
	}
	assertVRPCommands(t, fake.commandList(), []string{
		vrpReadCommand(),
		"system-view",
		"interface " + vrpTestInterface,
		"shutdown",
		"return",
		vrpReadCommand(),
	})
}

func TestVRPAdapterApplyAlreadyShutdown(t *testing.T) {
	fake := newFakeVRPTransport()
	fake.queue(vrpReadCommand(), readVRPFixture(t, "interface-config-shutdown.txt"))
	adapter := newVRPTestAdapter(t, fake, nil)

	result, err := adapter.Apply(context.Background(), vrpTestAction(enforcement.ActionPortIsolate))
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if !result.OK() || result.Changed {
		t.Fatalf("result = %+v", result)
	}
	assertVRPCommands(t, fake.commandList(), []string{vrpReadCommand()})
}

func TestVRPAdapterApplyUsesCommandCache(t *testing.T) {
	fake := newFakeVRPTransport()
	fake.queue(vrpReadCommand(), readVRPFixture(t, "interface-config-up.txt"))
	fake.queue("system-view", vrpSystemView)
	fake.queue("interface "+vrpTestInterface, vrpInterfaceView)
	fake.queue("shutdown", vrpInterfaceView)
	fake.queue("return", vrpUserView)
	fake.queue(vrpReadCommand(), readVRPFixture(t, "interface-config-shutdown.txt"))
	adapter := newVRPTestAdapter(t, fake, nil)
	action := vrpTestAction(enforcement.ActionPortIsolate)

	first, err := adapter.Apply(context.Background(), action)
	if err != nil {
		t.Fatalf("first apply: %v", err)
	}
	if !first.Changed {
		t.Fatalf("first apply changed = false")
	}
	commandsAfterFirst := len(fake.commandList())

	second, err := adapter.Apply(context.Background(), action)
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if second.Changed {
		t.Fatalf("cached apply changed = true")
	}
	if got := len(fake.commandList()); got != commandsAfterFirst {
		t.Fatalf("cached apply issued %d extra commands", got-commandsAfterFirst)
	}
}

func TestVRPAdapterApplyUnsupported(t *testing.T) {
	adapter := newVRPTestAdapter(t, newFakeVRPTransport(), nil)
	result, err := adapter.Apply(context.Background(), vrpTestAction(enforcement.ActionBlock))
	if !errors.Is(err, enforcement.ErrUnsupported) {
		t.Fatalf("err = %v, want ErrUnsupported", err)
	}
	if result.Status != enforcement.StatusUnsupported || result.ErrorKind != enforcement.ErrorKindUnsupported {
		t.Fatalf("result = %+v", result)
	}
}

func TestVRPAdapterApplyCommandRejected(t *testing.T) {
	fake := newFakeVRPTransport()
	fake.queue(vrpReadCommand(), readVRPFixture(t, "interface-config-up.txt"))
	fake.queue("system-view", vrpSystemView)
	fake.queue("interface "+vrpTestInterface, vrpInterfaceView)
	fake.queue("shutdown", "Error: Unrecognized command found at '^' position.\n"+vrpInterfaceView)
	adapter := newVRPTestAdapter(t, fake, nil)

	result, err := adapter.Apply(context.Background(), vrpTestAction(enforcement.ActionPortIsolate))
	if !errors.Is(err, enforcement.ErrCommandRejected) {
		t.Fatalf("err = %v, want ErrCommandRejected", err)
	}
	if result.Status != enforcement.StatusFailed || result.ErrorKind != enforcement.ErrorKindRejected {
		t.Fatalf("result = %+v", result)
	}
}

func TestVRPAdapterReadback(t *testing.T) {
	fake := newFakeVRPTransport()
	fake.queue(vrpReadCommand(), readVRPFixture(t, "interface-config-shutdown.txt"))
	adapter := newVRPTestAdapter(t, fake, nil)

	entries, err := adapter.Readback(context.Background(), vrpTestDeviceHash)
	if err != nil {
		t.Fatalf("readback: %v", err)
	}
	if len(entries) != 1 || entries[0].Action != "SHUTDOWN" || entries[0].Value != vrpTestInterface {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestVRPAdapterRollbackUndoShutdown(t *testing.T) {
	fake := newFakeVRPTransport()
	fake.queue(vrpReadCommand(), readVRPFixture(t, "interface-config-shutdown.txt"))
	fake.queue("system-view", vrpSystemView)
	fake.queue("interface "+vrpTestInterface, vrpInterfaceView)
	fake.queue("undo shutdown", vrpInterfaceView)
	fake.queue("return", vrpUserView)
	fake.queue(vrpReadCommand(), readVRPFixture(t, "interface-config-up.txt"))
	adapter := newVRPTestAdapter(t, fake, nil)

	if err := adapter.Rollback(context.Background(), vrpTestAction(enforcement.ActionPortIsolate), nil); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	assertVRPCommands(t, fake.commandList(), []string{
		vrpReadCommand(),
		"system-view",
		"interface " + vrpTestInterface,
		"undo shutdown",
		"return",
		vrpReadCommand(),
	})
}

func TestVRPAdapterRollbackKeepsSnapshotShutdown(t *testing.T) {
	fake := newFakeVRPTransport()
	fake.queue(vrpReadCommand(), readVRPFixture(t, "interface-config-shutdown.txt"))
	adapter := newVRPTestAdapter(t, fake, nil)

	snapshot := []enforcement.ACLEntry{{Action: "SHUTDOWN", Value: vrpTestInterface}}
	if err := adapter.Rollback(context.Background(), vrpTestAction(enforcement.ActionPortIsolate), snapshot); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	assertVRPCommands(t, fake.commandList(), []string{vrpReadCommand()})
}

func TestVRPAdapterRollbackFailureIsNotSwallowed(t *testing.T) {
	fake := newFakeVRPTransport()
	fake.queue(vrpReadCommand(), readVRPFixture(t, "interface-config-shutdown.txt"))
	fake.queue("system-view", vrpSystemView)
	fake.queue("interface "+vrpTestInterface, vrpInterfaceView)
	fake.queue("undo shutdown", vrpInterfaceView)
	fake.queue("return", vrpUserView)
	fake.queue(vrpReadCommand(), readVRPFixture(t, "interface-config-shutdown.txt"))
	adapter := newVRPTestAdapter(t, fake, nil)

	err := adapter.Rollback(context.Background(), vrpTestAction(enforcement.ActionPortIsolate), nil)
	if !errors.Is(err, enforcement.ErrCommandRejected) {
		t.Fatalf("err = %v, want ErrCommandRejected", err)
	}
}

func TestVRPAdapterAuditEvents(t *testing.T) {
	fake := newFakeVRPTransport()
	queueVRPShutdown(t, fake)
	sink := &recordingVRPSink{}
	adapter := newVRPTestAdapter(t, fake, sink)

	result, err := adapter.Apply(context.Background(), vrpTestAction(enforcement.ActionPortIsolate))
	if err != nil {
		t.Fatalf("apply: %v", err)
	}

	events := sink.snapshot()
	var applyEvent *enforcement.VRPAuditEvent
	for i := range events {
		if events[i].Operation == "APPLY" {
			applyEvent = &events[i]
		}
	}
	if applyEvent == nil {
		t.Fatal("no APPLY audit event")
	}
	if applyEvent.CommandID != result.CommandID {
		t.Fatalf("command id = %q", applyEvent.CommandID)
	}
	if applyEvent.Target != vrpTestInterface || !applyEvent.Changed {
		t.Fatalf("apply event = %+v", applyEvent)
	}
	if applyEvent.DeviceIDHash != vrpTestDeviceHash {
		t.Fatalf("device id hash = %q", applyEvent.DeviceIDHash)
	}
	if applyEvent.OccurredAt.IsZero() {
		t.Fatal("occurred_at is zero")
	}
}

func TestVRPAdapterTimeoutPropagates(t *testing.T) {
	fake := newFakeVRPTransport()
	fake.fail(vrpReadCommand(), fmt.Errorf("%w: simulated timeout", enforcement.ErrConnectTimeout))
	adapter := newVRPTestAdapter(t, fake, nil)

	_, err := adapter.Readback(context.Background(), vrpTestDeviceHash)
	if !errors.Is(err, enforcement.ErrConnectTimeout) {
		t.Fatalf("err = %v, want ErrConnectTimeout", err)
	}
}

func TestVRPAdapterProbe(t *testing.T) {
	fake := newFakeVRPTransport()
	fake.queue("display version", readVRPFixture(t, "version.txt"))
	fake.queue(vrpReadCommand(), readVRPFixture(t, "interface-config-up.txt"))
	fake.queue("display interface "+vrpTestInterface, readVRPFixture(t, "interface-status-down.txt"))
	adapter := newVRPTestAdapter(t, fake, nil)

	probe, err := adapter.Probe(context.Background())
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	if probe.Version.VRP != "5.170" || probe.Version.Model != "S5720S-28P-PWR-LI-AC" {
		t.Fatalf("version = %+v", probe.Version)
	}
	if len(probe.Interfaces) != 1 {
		t.Fatalf("interfaces = %+v", probe.Interfaces)
	}
	if !probe.Interfaces[0].AdminUp || probe.Interfaces[0].State != "DOWN" {
		t.Fatalf("interface = %+v", probe.Interfaces[0])
	}
}

func TestVRPConfigValidateRequiresHostKeyVerification(t *testing.T) {
	config := enforcement.VRPConfig{
		DeviceIDHash:   "device",
		Address:        "127.0.0.1",
		Username:       "test-user",
		PrivateKeyPath: "/tmp/key",
		Interfaces:     []string{vrpTestInterface},
	}
	if err := config.Validate(); err == nil {
		t.Fatal("expected validation error without host key verification")
	}
	config.HostKeyFingerprint = "SHA256:test"
	if err := config.Validate(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestVRPConfigFromEnv(t *testing.T) {
	t.Setenv("TCGP_VRP_DEVICE_ID_HASH", "device")
	t.Setenv("TCGP_VRP_ADDRESS", "192.0.2.1")
	t.Setenv("TCGP_VRP_PORT", "2222")
	t.Setenv("TCGP_VRP_USERNAME", "test-user")
	t.Setenv("TCGP_VRP_PRIVATE_KEY_PATH", "/tmp/key")
	t.Setenv("TCGP_VRP_HOST_KEY_FINGERPRINT", "SHA256:test")
	t.Setenv("TCGP_VRP_INTERFACES", "GigabitEthernet0/0/1, GigabitEthernet0/0/2")
	t.Setenv("TCGP_VRP_CONNECT_TIMEOUT", "5s")

	config := enforcement.VRPConfigFromEnv()
	if config.Address != "192.0.2.1" || config.Port != 2222 {
		t.Fatalf("config = %+v", config)
	}
	if len(config.Interfaces) != 2 || config.Interfaces[1] != "GigabitEthernet0/0/2" {
		t.Fatalf("interfaces = %v", config.Interfaces)
	}
	if config.ConnectTimeout != 5*time.Second {
		t.Fatalf("connect timeout = %s", config.ConnectTimeout)
	}
}
