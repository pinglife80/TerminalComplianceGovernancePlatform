package enforcement

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

const (
	DefaultCircuitFailureThreshold = 5
	DefaultCircuitOpenTimeout      = 30 * time.Second
)

// CircuitState 是设备维度熔断器状态（系统设计 §5.7、STD-ENF-001 §7）。
type CircuitState string

const (
	CircuitClosed   CircuitState = "CLOSED"
	CircuitOpen     CircuitState = "OPEN"
	CircuitHalfOpen CircuitState = "HALF_OPEN"
)

// ErrCircuitOpen 表示设备熔断器处于打开或半开探测占用状态，本次下发未调用设备。
var ErrCircuitOpen = errors.New("device: circuit open")

// CircuitOpenError 携带距离下一轮半开探测的剩余等待时间，支持 errors.Is(err, ErrCircuitOpen)。
type CircuitOpenError struct {
	RetryAfter time.Duration
}

func (e *CircuitOpenError) Error() string {
	if e == nil || e.RetryAfter <= 0 {
		return ErrCircuitOpen.Error()
	}
	return fmt.Sprintf("%s: retry after %s", ErrCircuitOpen, e.RetryAfter)
}

func (e *CircuitOpenError) Unwrap() error { return ErrCircuitOpen }

// CircuitStatus 是单设备熔断状态的只读快照。
type CircuitStatus struct {
	DeviceIDHash        string        `json:"device_id_hash"`
	State               CircuitState  `json:"state"`
	ConsecutiveFailures int           `json:"consecutive_failures"`
	OpenedAt            time.Time     `json:"opened_at,omitempty"`
	RetryAfter          time.Duration `json:"retry_after,omitempty"`
	ProbeInFlight       bool          `json:"probe_in_flight,omitempty"`
}

type CircuitBreakerOption func(*CircuitBreaker)

// WithCircuitFailureThreshold 设置触发熔断的连续失败次数，非正值保持默认 5。
func WithCircuitFailureThreshold(threshold int) CircuitBreakerOption {
	return func(b *CircuitBreaker) {
		if threshold > 0 {
			b.failureThreshold = threshold
		}
	}
}

// WithCircuitOpenTimeout 设置熔断打开持续时间，非正值保持默认 30 秒。
func WithCircuitOpenTimeout(timeout time.Duration) CircuitBreakerOption {
	return func(b *CircuitBreaker) {
		if timeout > 0 {
			b.openTimeout = timeout
		}
	}
}

// WithCircuitClock 注入时钟，便于确定性测试熔断、半开与恢复时间窗口。
func WithCircuitClock(now func() time.Time) CircuitBreakerOption {
	return func(b *CircuitBreaker) {
		if now != nil {
			b.now = now
		}
	}
}

// CircuitBreaker 按设备维度统计连续失败；连续达到阈值后熔断指定时长，
// 到期进入半开并只放行一次探测，探测成功关闭、失败立即重新打开。
type CircuitBreaker struct {
	mu               sync.Mutex
	failureThreshold int
	openTimeout      time.Duration
	now              func() time.Time
	devices          map[string]*deviceCircuit
}

type deviceCircuit struct {
	state         CircuitState
	failures      int
	openedAt      time.Time
	probeAt       time.Time
	probeInFlight bool
}

func NewCircuitBreaker(options ...CircuitBreakerOption) *CircuitBreaker {
	breaker := &CircuitBreaker{
		failureThreshold: DefaultCircuitFailureThreshold,
		openTimeout:      DefaultCircuitOpenTimeout,
		now:              time.Now,
		devices:          make(map[string]*deviceCircuit),
	}
	for _, option := range options {
		option(breaker)
	}
	return breaker
}

// Allow 判断当前是否允许向设备下发。打开期间返回 *CircuitOpenError；
// 打开超时后进入半开状态，仅放行一个探测请求，其余并发请求继续被拒绝。
func (b *CircuitBreaker) Allow(deviceIDHash string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	entry, ok := b.devices[deviceIDHash]
	if !ok {
		return nil
	}
	now := b.now()
	switch entry.state {
	case CircuitOpen:
		elapsed := now.Sub(entry.openedAt)
		if elapsed < 0 {
			elapsed = 0
		}
		if elapsed < b.openTimeout {
			return &CircuitOpenError{RetryAfter: b.openTimeout - elapsed}
		}
		entry.state = CircuitHalfOpen
		entry.probeInFlight = true
		entry.probeAt = now
		return nil
	case CircuitHalfOpen:
		if entry.probeInFlight {
			elapsed := now.Sub(entry.probeAt)
			if elapsed < 0 {
				elapsed = 0
			}
			if elapsed < b.openTimeout {
				return &CircuitOpenError{RetryAfter: b.openTimeout - elapsed}
			}
		}
		entry.probeInFlight = true
		entry.probeAt = now
		return nil
	default:
		return nil
	}
}

// RecordSuccess 记录一次成功的设备执行，复位连续失败计数并关闭熔断。
func (b *CircuitBreaker) RecordSuccess(deviceIDHash string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	entry, ok := b.devices[deviceIDHash]
	if !ok {
		return
	}
	entry.state = CircuitClosed
	entry.failures = 0
	entry.openedAt = time.Time{}
	entry.probeAt = time.Time{}
	entry.probeInFlight = false
}

// RecordFailure 记录一次设备执行失败；连续失败达到阈值时打开熔断，
// 半开探测失败时立即重新打开。
func (b *CircuitBreaker) RecordFailure(deviceIDHash string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	entry, ok := b.devices[deviceIDHash]
	if !ok {
		entry = &deviceCircuit{state: CircuitClosed}
		b.devices[deviceIDHash] = entry
	}
	now := b.now()
	if entry.state == CircuitHalfOpen {
		entry.state = CircuitOpen
		entry.failures = b.failureThreshold
		entry.openedAt = now
		entry.probeAt = time.Time{}
		entry.probeInFlight = false
		return
	}
	entry.failures++
	if entry.state == CircuitClosed && entry.failures >= b.failureThreshold {
		entry.state = CircuitOpen
		entry.openedAt = now
		entry.probeAt = time.Time{}
		entry.probeInFlight = false
	}
}

// ReleaseProbe 在探测请求未得到结论即中断时释放半开探测名额，避免设备长期停留半开。
func (b *CircuitBreaker) ReleaseProbe(deviceIDHash string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	entry, ok := b.devices[deviceIDHash]
	if ok && entry.state == CircuitHalfOpen {
		entry.probeInFlight = false
		entry.probeAt = time.Time{}
	}
}

// Status 返回指定设备的当前熔断状态。
func (b *CircuitBreaker) Status(deviceIDHash string) CircuitStatus {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.statusLocked(deviceIDHash)
}

// Snapshot 返回按设备摘要排序的全部熔断状态，供观测与测试使用。
func (b *CircuitBreaker) Snapshot() []CircuitStatus {
	b.mu.Lock()
	defer b.mu.Unlock()
	devices := make([]string, 0, len(b.devices))
	for device := range b.devices {
		devices = append(devices, device)
	}
	sort.Strings(devices)
	statuses := make([]CircuitStatus, 0, len(devices))
	for _, device := range devices {
		statuses = append(statuses, b.statusLocked(device))
	}
	return statuses
}

func (b *CircuitBreaker) statusLocked(deviceIDHash string) CircuitStatus {
	entry, ok := b.devices[deviceIDHash]
	if !ok {
		return CircuitStatus{DeviceIDHash: deviceIDHash, State: CircuitClosed}
	}
	status := CircuitStatus{
		DeviceIDHash:        deviceIDHash,
		State:               entry.state,
		ConsecutiveFailures: entry.failures,
		OpenedAt:            entry.openedAt,
		ProbeInFlight:       entry.probeInFlight,
	}
	if entry.state == CircuitOpen {
		elapsed := b.now().Sub(entry.openedAt)
		if elapsed < 0 {
			elapsed = 0
		}
		if elapsed < b.openTimeout {
			status.RetryAfter = b.openTimeout - elapsed
		}
	}
	return status
}
