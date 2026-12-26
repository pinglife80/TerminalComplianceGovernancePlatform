package enforcement

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// AdapterDeps 是构建设备执行适配器所需的运行态依赖。
// 新增厂商适配器通过实现 Adapter 并在注册表登记工厂接入，无需改动编排核心。
type AdapterDeps struct {
	SimulatorReadbackDrift bool
	SimulatorFault         string
	SimulatorFaultTimes    int
	SimulatorFaultDevice   string

	Admission Adapter
	VRPConfig VRPConfig
	VRPAudit  VRPAuditSink
	// VRPTransportFactory 仅用于测试注入 fake 传输。
	VRPTransportFactory VRPTransportFactory
}

// AdapterFactory 按依赖构建指定名称的设备适配器；配置缺失或能力不满足时必须返回错误（fail-closed）。
type AdapterFactory func(AdapterDeps) (Adapter, error)

// AdapterRegistry 是按名称装配设备执行适配器的注册表（FR-ENF-02 / NFR-EXT-01）。
type AdapterRegistry struct {
	mu        sync.RWMutex
	factories map[string]AdapterFactory
}

// NewAdapterRegistry 创建并注册内置适配器（simulator、admission、vrp）。
func NewAdapterRegistry() *AdapterRegistry {
	registry := &AdapterRegistry{factories: make(map[string]AdapterFactory)}
	registry.mustRegister("simulator", buildSimulatorAdapter)
	registry.mustRegister("admission", buildAdmissionAdapter)
	registry.mustRegister("vrp", buildVRPAdapter)
	return registry
}

var defaultAdapterRegistry = NewAdapterRegistry()

// DefaultAdapterRegistry 返回进程级注册表，供外部插件包/厂商适配器在 init 中登记。
func DefaultAdapterRegistry() *AdapterRegistry {
	return defaultAdapterRegistry
}

// RegisterAdapter 将适配器工厂注册到进程级注册表，新增厂商无需修改 buildEnforcement 核心编排。
func RegisterAdapter(name string, factory AdapterFactory) error {
	return defaultAdapterRegistry.Register(name, factory)
}

func (r *AdapterRegistry) mustRegister(name string, factory AdapterFactory) {
	if err := r.Register(name, factory); err != nil {
		panic(err)
	}
}

// Register 注册适配器工厂；名称为空或重复注册返回错误，避免静默覆盖内置适配器。
func (r *AdapterRegistry) Register(name string, factory AdapterFactory) error {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if normalized == "" {
		return errors.New("enforcement: adapter name is required")
	}
	if factory == nil {
		return fmt.Errorf("enforcement: adapter factory for %q is required", normalized)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.factories[normalized]; exists {
		return fmt.Errorf("enforcement: adapter %q already registered", normalized)
	}
	r.factories[normalized] = factory
	return nil
}

// Names 返回按字典序排序的已注册适配器名称。
func (r *AdapterRegistry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.factories))
	for name := range r.factories {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Build 按配置名称构建适配器；未知或空名称 fail-closed 返回明确错误。
func (r *AdapterRegistry) Build(name string, deps AdapterDeps) (Adapter, error) {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if normalized == "" {
		return nil, fmt.Errorf("unsupported ENFORCEMENT_ADAPTER %q (supported: %s)",
			name, strings.Join(r.Names(), ", "))
	}
	r.mu.RLock()
	factory, ok := r.factories[normalized]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("unsupported ENFORCEMENT_ADAPTER %q (supported: %s)",
			name, strings.Join(r.Names(), ", "))
	}
	adapter, err := factory(deps)
	if err != nil {
		return nil, err
	}
	if adapter == nil {
		return nil, fmt.Errorf("enforcement: adapter %q factory returned nil", normalized)
	}
	return adapter, nil
}

func buildSimulatorAdapter(deps AdapterDeps) (Adapter, error) {
	simulator := NewSimulator(WithReadbackMismatch(deps.SimulatorReadbackDrift))
	fault := FaultKind(strings.ToUpper(strings.TrimSpace(deps.SimulatorFault)))
	switch fault {
	case FaultNone, FaultTimeout, FaultAuthFailed, FaultCommandRejected:
	default:
		return nil, fmt.Errorf("unsupported ENFORCEMENT_SIMULATOR_FAULT %q", deps.SimulatorFault)
	}
	if fault != FaultNone {
		simulator.InjectFault(deps.SimulatorFaultDevice, fault, deps.SimulatorFaultTimes)
	}
	return simulator, nil
}

func buildAdmissionAdapter(deps AdapterDeps) (Adapter, error) {
	if deps.Admission == nil {
		return nil, errors.New("ENFORCEMENT_ADAPTER=admission requires ADMISSION_ENABLED=true")
	}
	return deps.Admission, nil
}

func buildVRPAdapter(deps AdapterDeps) (Adapter, error) {
	options := make([]VRPOption, 0, 3)
	if deps.VRPAudit != nil {
		options = append(options, WithVRPAuditSink(deps.VRPAudit))
	}
	if deps.VRPTransportFactory != nil {
		options = append(options, WithVRPTransportFactory(deps.VRPTransportFactory))
	}
	adapter, err := NewVRPAdapter(deps.VRPConfig, options...)
	if err != nil {
		return nil, fmt.Errorf("configure ENFORCEMENT_ADAPTER=vrp: %w", err)
	}
	return adapter, nil
}
