// Package plugin 实现接入协议处理器插件 SPI（FR-ING-02、系统设计 §5.1）：
// 插件通过 Initialize/Start/Stop/Status/UpdateConfig 生命周期注册、启停、状态查询与配置热更新；
// Manager 隔离插件失败（panic/异常退出）并按退避策略自动重启，支持内置插件与独立进程插件。
package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

// Status 是插件生命周期状态。
type Status string

const (
	StatusRegistered Status = "REGISTERED"
	StatusStarting   Status = "STARTING"
	StatusRunning    Status = "RUNNING"
	StatusStopped    Status = "STOPPED"
	StatusFailed     Status = "FAILED"
)

// Plugin 是协议处理器插件 SPI。Start 阻塞运行直至 ctx 取消或插件异常退出。
type Plugin interface {
	Initialize(cfg map[string]any) error
	Start(ctx context.Context, handler ingest.Handler) error
	Stop(ctx context.Context) error
	Status() Status
	UpdateConfig(cfg map[string]any) error
}

// Factory 创建插件实例。
type Factory func() Plugin

// Info 是插件状态查询视图（不包含配置值，仅包含配置键名，防止敏感配置泄漏）。
type Info struct {
	Name       string     `json:"name"`
	Status     Status     `json:"status"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	StoppedAt  *time.Time `json:"stoppedAt,omitempty"`
	UpdatedAt  time.Time  `json:"updatedAt"`
	LastError  string     `json:"lastError,omitempty"`
	Restarts   int        `json:"restarts"`
	ConfigKeys []string   `json:"configKeys"`
}

// Options 配置插件管理器。
type Options struct {
	Logger         *log.Logger
	MaxRestarts    int
	RestartBackoff time.Duration
	Now            func() time.Time
}

type entry struct {
	name      string
	plugin    Plugin
	config    map[string]any
	status    Status
	startedAt *time.Time
	stoppedAt *time.Time
	updatedAt time.Time
	lastError string
	restarts  int
	cancel    context.CancelFunc
	done      chan struct{}
	ready     chan struct{}
}

// Manager 管理插件注册表与生命周期。
type Manager struct {
	handler        ingest.Handler
	factories      map[string]Factory
	entries        map[string]*entry
	autoStart      []string
	logger         *log.Logger
	maxRestarts    int
	restartBackoff time.Duration
	now            func() time.Time

	mu      sync.RWMutex
	closing bool
	wg      sync.WaitGroup
}

var pluginNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

func NewManager(handler ingest.Handler, options Options) (*Manager, error) {
	if handler == nil {
		return nil, errors.New("plugin: handler is required")
	}
	logger := options.Logger
	if logger == nil {
		logger = log.Default()
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	maxRestarts := options.MaxRestarts
	if maxRestarts < 0 {
		maxRestarts = 0
	}
	backoff := options.RestartBackoff
	if backoff <= 0 {
		backoff = time.Second
	}
	return &Manager{
		handler: handler, factories: make(map[string]Factory), entries: make(map[string]*entry),
		logger: logger, maxRestarts: maxRestarts, restartBackoff: backoff, now: now,
	}, nil
}

// Register 注册插件工厂；同名插件拒绝重复注册。
func (m *Manager) Register(name string, factory Factory) error {
	name = strings.TrimSpace(name)
	if !pluginNamePattern.MatchString(name) {
		return errors.New("plugin: name must match [A-Za-z0-9_.-]{1,64}")
	}
	if factory == nil {
		return errors.New("plugin: factory is required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.factories[name]; exists {
		return fmt.Errorf("plugin: %s already registered", name)
	}
	m.factories[name] = factory
	return nil
}

// Load 实例化并初始化插件；autoStart 为 true 时由 Run 自动启动。
func (m *Manager) Load(name string, config map[string]any, autoStart bool) error {
	name = strings.TrimSpace(name)
	m.mu.RLock()
	factory, ok := m.factories[name]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("plugin: %s is not registered", name)
	}
	copied, err := cloneConfig(config)
	if err != nil {
		return err
	}
	instance := factory()
	if err := instance.Initialize(copied); err != nil {
		return fmt.Errorf("plugin: initialize %s: %w", name, err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closing {
		return errors.New("plugin: manager is closing")
	}
	if _, exists := m.entries[name]; exists {
		return fmt.Errorf("plugin: %s already loaded", name)
	}
	m.entries[name] = &entry{
		name: name, plugin: instance, config: copied, status: StatusRegistered,
		updatedAt: m.now().UTC(),
	}
	if autoStart {
		m.autoStart = append(m.autoStart, name)
	}
	return nil
}

// StartPlugin 启动指定插件（异步监督执行；已运行时幂等）。
func (m *Manager) StartPlugin(name string) error {
	name = strings.TrimSpace(name)
	m.mu.Lock()
	if m.closing {
		m.mu.Unlock()
		return errors.New("plugin: manager is closing")
	}
	item, ok := m.entries[name]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("plugin: %s not loaded", name)
	}
	if item.done != nil && (item.status == StatusRunning || item.status == StatusStarting) {
		m.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	item.cancel = cancel
	item.done = make(chan struct{})
	item.ready = make(chan struct{})
	item.status = StatusStarting
	item.updatedAt = m.now().UTC()
	done := item.done
	ready := item.ready
	m.wg.Add(1)
	m.mu.Unlock()
	go m.supervise(item, ctx, done)
	<-ready
	return nil
}

func (m *Manager) supervise(item *entry, ctx context.Context, done chan struct{}) {
	defer m.wg.Done()
	defer close(done)
	attempts := 0
	for {
		m.mu.Lock()
		if m.closing || ctx.Err() != nil {
			item.status = StatusStopped
			item.updatedAt = m.now().UTC()
			item.cancel = nil
			if item.ready != nil {
				close(item.ready)
				item.ready = nil
			}
			m.mu.Unlock()
			return
		}
		started := m.now().UTC()
		item.startedAt = &started
		item.status = StatusRunning
		item.lastError = ""
		item.updatedAt = started
		instance := item.plugin
		if item.ready != nil {
			close(item.ready)
			item.ready = nil
		}
		m.mu.Unlock()

		err := runPluginSafely(instance, ctx, m.handler)
		if ctx.Err() != nil {
			m.mu.Lock()
			stopped := m.now().UTC()
			item.status = StatusStopped
			item.stoppedAt = &stopped
			item.updatedAt = stopped
			item.cancel = nil
			m.mu.Unlock()
			return
		}
		if err == nil {
			err = errors.New("plugin exited unexpectedly")
		}
		m.logger.Printf("ingest plugin %s failed: %v", item.name, err)
		m.mu.Lock()
		item.status = StatusFailed
		item.lastError = err.Error()
		stopped := m.now().UTC()
		item.stoppedAt = &stopped
		item.updatedAt = stopped
		attempts++
		canRestart := attempts <= m.maxRestarts
		if canRestart {
			item.restarts++
		}
		backoff := m.restartBackoff * time.Duration(1<<minInt(attempts-1, 5))
		m.mu.Unlock()
		if !canRestart {
			return
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			m.mu.Lock()
			item.status = StatusStopped
			stoppedAt := m.now().UTC()
			item.stoppedAt = &stoppedAt
			item.updatedAt = stoppedAt
			item.cancel = nil
			m.mu.Unlock()
			return
		case <-timer.C:
		}
	}
}

func runPluginSafely(instance Plugin, ctx context.Context, handler ingest.Handler) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin panic: %v", recovered)
		}
	}()
	return instance.Start(ctx, handler)
}

// StopPlugin 停止指定插件并等待其退出。
func (m *Manager) StopPlugin(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	m.mu.Lock()
	item, ok := m.entries[name]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("plugin: %s not loaded", name)
	}
	cancel := item.cancel
	done := item.done
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	stopErr := item.plugin.Stop(ctx)
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	m.mu.Lock()
	item.cancel = nil
	item.done = nil
	if item.status != StatusFailed {
		item.status = StatusStopped
	}
	stopped := m.now().UTC()
	item.stoppedAt = &stopped
	item.updatedAt = stopped
	m.mu.Unlock()
	return stopErr
}

// UpdateConfig 调用插件热更新配置；失败时保留原配置与运行状态。
func (m *Manager) UpdateConfig(name string, config map[string]any) error {
	name = strings.TrimSpace(name)
	m.mu.RLock()
	item, ok := m.entries[name]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("plugin: %s not loaded", name)
	}
	copied, err := cloneConfig(config)
	if err != nil {
		return err
	}
	if err := item.plugin.UpdateConfig(copied); err != nil {
		return err
	}
	m.mu.Lock()
	item.config = copied
	item.updatedAt = m.now().UTC()
	m.mu.Unlock()
	return nil
}

// Status 返回指定插件状态。
func (m *Manager) Status(name string) (Info, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	item, ok := m.entries[strings.TrimSpace(name)]
	if !ok {
		return Info{}, false
	}
	return infoOf(item), true
}

// List 返回全部插件状态（按名称升序）。
func (m *Manager) List() []Info {
	m.mu.RLock()
	defer m.mu.RUnlock()
	names := make([]string, 0, len(m.entries))
	for name := range m.entries {
		names = append(names, name)
	}
	sort.Strings(names)
	items := make([]Info, 0, len(names))
	for _, name := range names {
		items = append(items, infoOf(m.entries[name]))
	}
	return items
}

func infoOf(item *entry) Info {
	keys := make([]string, 0, len(item.config))
	for key := range item.config {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	info := Info{
		Name: item.name, Status: item.status, UpdatedAt: item.updatedAt,
		LastError: item.lastError, Restarts: item.restarts, ConfigKeys: keys,
	}
	if item.startedAt != nil {
		started := *item.startedAt
		info.StartedAt = &started
	}
	if item.stoppedAt != nil {
		stopped := *item.stoppedAt
		info.StoppedAt = &stopped
	}
	return info
}

// Run 启动自动启动插件并阻塞直到 ctx 结束，随后停止全部插件。
func (m *Manager) Run(ctx context.Context) error {
	m.mu.RLock()
	autoStart := append([]string(nil), m.autoStart...)
	m.mu.RUnlock()
	for _, name := range autoStart {
		if err := m.StartPlugin(name); err != nil {
			m.logger.Printf("ingest plugin %s start failed: %v", name, err)
		}
	}
	<-ctx.Done()
	stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return m.Close(stopCtx)
}

// Close 停止全部插件并拒绝后续启动；用于优雅关闭或测试清理。
func (m *Manager) Close(ctx context.Context) error {
	m.mu.Lock()
	m.closing = true
	names := make([]string, 0, len(m.entries))
	for name := range m.entries {
		names = append(names, name)
	}
	m.mu.Unlock()
	sort.Strings(names)
	var errs []error
	for _, name := range names {
		if err := m.StopPlugin(ctx, name); err != nil && !strings.Contains(err.Error(), "not running") {
			errs = append(errs, err)
		}
	}
	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		errs = append(errs, ctx.Err())
	}
	return errors.Join(errs...)
}

func cloneConfig(config map[string]any) (map[string]any, error) {
	if config == nil {
		return map[string]any{}, nil
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		return nil, fmt.Errorf("plugin: encode config: %w", err)
	}
	var copied map[string]any
	decoder := json.NewDecoder(strings.NewReader(string(encoded)))
	decoder.UseNumber()
	if err := decoder.Decode(&copied); err != nil {
		return nil, fmt.Errorf("plugin: decode config: %w", err)
	}
	if copied == nil {
		copied = map[string]any{}
	}
	return copied, nil
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}
