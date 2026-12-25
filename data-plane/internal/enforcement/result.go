package enforcement

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

// ResultStatus 是适配器输出的标准化执行结果。
type ResultStatus string

const (
	StatusSuccess     ResultStatus = "SUCCESS"
	StatusFailed      ResultStatus = "FAILED"
	StatusUnsupported ResultStatus = "UNSUPPORTED"
)

// ErrorKind 区分可运维的失败类别；成功时为 NONE。
type ErrorKind string

const (
	ErrorKindNone        ErrorKind = "NONE"
	ErrorKindTimeout     ErrorKind = "TIMEOUT"
	ErrorKindAuth        ErrorKind = "AUTH_FAILED"
	ErrorKindRejected    ErrorKind = "COMMAND_REJECTED"
	ErrorKindUnsupported ErrorKind = "UNSUPPORTED"
	ErrorKindInvalid     ErrorKind = "INVALID"
	ErrorKindCircuitOpen ErrorKind = "CIRCUIT_OPEN"
)

var (
	// ErrConnectTimeout 表示连接或响应超时。
	ErrConnectTimeout = errors.New("device: connection timeout")
	// ErrAuthFailed 表示认证失败。
	ErrAuthFailed = errors.New("device: authentication failed")
	// ErrCommandRejected 表示设备拒绝执行命令。
	ErrCommandRejected = errors.New("device: command rejected")
	// ErrUnsupported 表示设备不支持该动作。
	ErrUnsupported = errors.New("device: action unsupported")
)

// ExecutionResult 是单次下发的标准化结果，供执行编排层落库与生成 action.result。
type ExecutionResult struct {
	CommandID    string       `json:"command_id"`
	DeviceIDHash string       `json:"device_id_hash"`
	ActionType   ActionType   `json:"action_type"`
	Status       ResultStatus `json:"status"`
	ErrorKind    ErrorKind    `json:"error_kind"`
	Message      string       `json:"message,omitempty"`
	Changed      bool         `json:"changed"`
	AppliedAt    time.Time    `json:"applied_at"`
}

// OK 表示下发成功。
func (r ExecutionResult) OK() bool {
	return r.Status == StatusSuccess
}

// KindOf 将执行错误映射为 ErrorKind，无法识别时返回 INVALID。
func KindOf(err error) ErrorKind {
	switch {
	case err == nil:
		return ErrorKindNone
	case errors.Is(err, ErrConnectTimeout):
		return ErrorKindTimeout
	case errors.Is(err, ErrAuthFailed):
		return ErrorKindAuth
	case errors.Is(err, ErrCommandRejected):
		return ErrorKindRejected
	case errors.Is(err, ErrUnsupported):
		return ErrorKindUnsupported
	case errors.Is(err, ErrCircuitOpen):
		return ErrorKindCircuitOpen
	default:
		return ErrorKindInvalid
	}
}

// ACLEntry 是模拟设备上的标准化配置项。
// Action 取值 DENY / VLAN / SHUTDOWN / RATE_LIMIT，Value 为拒绝目标、VLAN ID、端口或限速值。
type ACLEntry struct {
	Action string `json:"action"`
	Value  string `json:"value"`
}

// DifferenceType 区分期望缺失与回读多余。
type DifferenceType string

const (
	DifferenceMissing    DifferenceType = "MISSING"
	DifferenceUnexpected DifferenceType = "UNEXPECTED"
)

// Difference 是一条期望与实际状态的差异。
type Difference struct {
	Type  DifferenceType `json:"type"`
	Entry ACLEntry       `json:"entry"`
}

// VerifyResult 是回读内容与期望状态的比对结果。
type VerifyResult struct {
	CommandID    string       `json:"command_id"`
	DeviceIDHash string       `json:"device_id_hash"`
	Matched      bool         `json:"matched"`
	Expected     []ACLEntry   `json:"expected"`
	Actual       []ACLEntry   `json:"actual"`
	Differences  []Difference `json:"differences"`
}

// Compare 对期望与实际状态做集合比对，输出确定性的差异列表。
func Compare(commandID, deviceIDHash string, expected, actual []ACLEntry) VerifyResult {
	expectedCopy := sortedEntries(expected)
	actualCopy := sortedEntries(actual)

	remainingActual := make(map[ACLEntry]int, len(actualCopy))
	for _, entry := range actualCopy {
		remainingActual[entry]++
	}
	differences := make([]Difference, 0)
	for _, entry := range expectedCopy {
		if remainingActual[entry] > 0 {
			remainingActual[entry]--
			continue
		}
		differences = append(differences, Difference{Type: DifferenceMissing, Entry: entry})
	}

	remainingExpected := make(map[ACLEntry]int, len(expectedCopy))
	for _, entry := range expectedCopy {
		remainingExpected[entry]++
	}
	for _, entry := range actualCopy {
		if remainingExpected[entry] > 0 {
			remainingExpected[entry]--
			continue
		}
		differences = append(differences, Difference{Type: DifferenceUnexpected, Entry: entry})
	}

	return VerifyResult{
		CommandID:    commandID,
		DeviceIDHash: deviceIDHash,
		Matched:      len(differences) == 0,
		Expected:     expectedCopy,
		Actual:       actualCopy,
		Differences:  differences,
	}
}

func sortedEntries(entries []ACLEntry) []ACLEntry {
	copied := append([]ACLEntry(nil), entries...)
	sort.Slice(copied, func(i, j int) bool {
		if copied[i].Action != copied[j].Action {
			return copied[i].Action < copied[j].Action
		}
		return copied[i].Value < copied[j].Value
	})
	return copied
}

func faultError(kind FaultKind) error {
	switch kind {
	case FaultTimeout:
		return fmt.Errorf("%w: simulated timeout", ErrConnectTimeout)
	case FaultAuthFailed:
		return fmt.Errorf("%w: simulated auth failure", ErrAuthFailed)
	case FaultCommandRejected:
		return fmt.Errorf("%w: simulated command rejection", ErrCommandRejected)
	default:
		return nil
	}
}
