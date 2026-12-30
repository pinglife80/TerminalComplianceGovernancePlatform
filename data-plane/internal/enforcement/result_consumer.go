package enforcement

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/tcgp/data-plane/internal/detection"
	"github.com/tcgp/data-plane/internal/kafkaauth"
)

// ResultProcessor 将检测结果转换为唯一持久命令，并在终态写入审计。
// EmergencyStopGuard 判断当前设备/区域是否处于“停止自动处置”状态。
type EmergencyStopGuard interface {
	Stopped(deviceGroup string) bool
}

type ResultProcessor struct {
	orchestrator  *Orchestrator
	scope         CommandScope
	blockTarget   string
	audit         CommandAuditWriter
	approvalAudit ApprovalAuditWriter
	policy        ApprovalPolicy
	emergencyStop EmergencyStopGuard
	shadowMode    bool
}

type ResultProcessorOptions struct {
	BlockTarget   string
	Audit         CommandAuditWriter
	ApprovalAudit ApprovalAuditWriter
	Policy        ApprovalPolicy
	EmergencyStop EmergencyStopGuard
	// ShadowMode 只保留检测结果与审计，不生成/执行任何自动处置动作（附录 E 影子模式）。
	ShadowMode bool
}

func NewResultProcessor(orchestrator *Orchestrator, scope CommandScope, options ResultProcessorOptions) *ResultProcessor {
	if options.BlockTarget == "" {
		options.BlockTarget = "any"
	}
	if options.ApprovalAudit == nil {
		if audit, ok := options.Audit.(ApprovalAuditWriter); ok {
			options.ApprovalAudit = audit
		}
	}
	return &ResultProcessor{orchestrator: orchestrator, scope: scope,
		blockTarget: options.BlockTarget, audit: options.Audit,
		approvalAudit: options.ApprovalAudit, policy: options.Policy.Normalize(),
		emergencyStop: options.EmergencyStop, shadowMode: options.ShadowMode}
}

// Process 返回是否触发了处置。非 FAIL 结果只确认消费，不生成命令。
func (p *ResultProcessor) Process(ctx context.Context, event detection.CloudEvent) (Command, bool, error) {
	if p == nil || p.orchestrator == nil {
		return Command{}, false, errors.New("enforcement: result processor requires an orchestrator")
	}
	if event.SpecVersion != "1.0" || event.Type != detection.EventType || event.ID == "" {
		return Command{}, false, errors.New("enforcement: invalid compliance result CloudEvent")
	}
	data := event.Data
	if data.TenantID != p.scope.TenantID || data.RegionID != p.scope.RegionID {
		return Command{}, false, fmt.Errorf("%w: result tenant or region does not match consumer", ErrScopeRequired)
	}
	deviceHash, err := hex.DecodeString(data.DeviceIDHash)
	if err != nil || len(deviceHash) != 32 {
		return Command{}, false, errors.New("enforcement: result device_id_hash must be SHA-256 hex")
	}
	if data.Verdict != detection.VerdictFail {
		return Command{}, false, nil
	}
	if data.RuleVersion == "" {
		return Command{}, false, errors.New("enforcement: result rule_version is required")
	}
	if p.shadowMode {
		// 影子模式（附录 E）：仅判定与留存结果/审计，不生成自动处置动作。
		return Command{}, false, nil
	}
	if p.emergencyStop != nil && p.emergencyStop.Stopped(data.DeviceGroup) {
		// 急停开关（系统设计 §5.11/§11.4）：保留检测结果与审计，但停止自动处置动作生成。
		return Command{}, false, nil
	}
	actionType := ActionBlock
	if raw := strings.ToUpper(strings.TrimSpace(data.ActionType)); raw != "" {
		if raw == "ALLOW" {
			// 策略 ALLOW：保留合规结果与审计，但不生成/执行处置动作（FR-POL-01/02）。
			return Command{}, false, nil
		}
		candidate := ActionType(raw)
		if !candidate.Supported() {
			// 仅支持执行模型声明的设备动作（BLOCK/QUARANTINE/VLAN_MOVE/PORT_ISOLATE/RATE_LIMIT）。
			return Command{}, false, nil
		}
		actionType = candidate
	}
	target := strings.TrimSpace(data.ActionTarget)
	if target == "" {
		target = p.blockTarget
	}
	if data.CooldownMs > 0 && strings.TrimSpace(data.RuleID) != "" {
		evaluatedAt := data.EvaluatedAt
		if evaluatedAt.IsZero() {
			evaluatedAt = time.Now().UTC()
		}
		candidateCommandID := CommandID(data.DeviceIDHash, actionType, target, data.RuleVersion)
		from := evaluatedAt.Add(-time.Duration(data.CooldownMs) * time.Millisecond)
		conflict, err := p.orchestrator.HasRecentAction(
			ctx, p.scope, data.DeviceIDHash, strings.TrimSpace(data.RuleID),
			candidateCommandID, from, evaluatedAt)
		if err != nil {
			return Command{}, false, fmt.Errorf("enforcement: action cooldown check: %w", err)
		}
		if conflict {
			// 同一设备同一规则在 cooldown 内已产生动作：保留检测结果但不重复下发（STD-RULE 5）。
			return Command{}, false, nil
		}
	}
	now := time.Now().UTC()
	requiresApproval := p.requiresApproval(data, actionType)
	action := NormalizeAction(Action{
		TenantID: data.TenantID, RegionID: data.RegionID, DeviceIDHash: data.DeviceIDHash,
		DeviceIDHashPrevious: data.PreviousDeviceIDHash,
		ActionType:           actionType, Target: target, RuleVersion: data.RuleVersion,
		RuleID:      data.RuleID,
		DeviceGroup: data.DeviceGroup,
		RequestedAt: data.EvaluatedAt, TraceID: data.TraceID,
	}, now)
	command, err := p.orchestrator.SubmitApproval(
		action, ApprovalMetadata(requiresApproval, p.policy, now))
	if err != nil {
		return Command{}, true, fmt.Errorf("enforcement: submit result command: %w", err)
	}
	if command.Approval.State == ApprovalPending {
		if p.approvalAudit != nil {
			if err := p.approvalAudit.RecordApprovalRequest(ctx, command); err != nil {
				return command, true, err
			}
		}
		return command, true, nil
	}
	if command.Approval.State == ApprovalRejected || command.Approval.State == ApprovalExpired {
		return command, true, nil
	}
	if command.State.Terminal() {
		// 同一 command_id 已终态（例如突发复用既有终端）：跳过重复领取与回读，只保证终态审计幂等存在。
		if p.audit != nil {
			if err := p.audit.RecordCommand(ctx, command); err != nil {
				return command, true, err
			}
		}
		return command, true, nil
	}
	if command.Approval.State == ApprovalApproved && !command.Executable(now) {
		return command, true, nil
	}
	command, processErr := p.orchestrator.ProcessInScope(ctx, p.scope, action.CommandID)
	if errors.Is(processErr, ErrApprovalRequired) {
		return command, true, nil
	}
	if processErr != nil && !errors.Is(processErr, ErrCommandFailed) && !errors.Is(processErr, ErrCompensationFailed) {
		return command, true, processErr
	}
	if !command.State.Terminal() {
		return command, true, errors.New("enforcement: command processing ended without a terminal state")
	}
	if p.audit != nil {
		if err := p.audit.RecordCommand(ctx, command); err != nil {
			return command, true, err
		}
	}
	// 设备拒绝与补偿失败已是持久终态，提交 Kafka offset，避免反复执行同一命令。
	return command, true, nil
}

func (p *ResultProcessor) requiresApproval(data detection.CloudEventData, actionType ActionType) bool {
	if data.RequireApproval {
		return true
	}
	if data.RiskLevel == detection.RiskHigh || data.RiskLevel == detection.RiskCritical {
		return true
	}
	switch actionType {
	case ActionBlock, ActionQuarantine, ActionVLANMove, ActionPortIsolate:
		return true
	default:
		return false
	}
}

func (p *ResultProcessor) ProcessMessage(ctx context.Context, payload []byte) (Command, bool, error) {
	var event detection.CloudEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return Command{}, false, fmt.Errorf("enforcement: decode compliance result: %w", err)
	}
	return p.Process(ctx, event)
}

type resultMessageSource interface {
	FetchMessage(context.Context) (kafka.Message, error)
	CommitMessages(context.Context, ...kafka.Message) error
}

type resultMessageProcessor interface {
	ProcessMessage(context.Context, []byte) (Command, bool, error)
}

// KafkaResultConsumer 使用消费组提供至少一次结果消费，审计成功后才提交 offset。
type KafkaResultConsumer struct {
	reader          *kafka.Reader
	processor       *ResultProcessor
	retryWait       time.Duration
	commitBatchSize int
	commitIdle      time.Duration
	logger          *log.Logger
}

func NewKafkaResultConsumer(brokers []string, topic, group string, processor *ResultProcessor) *KafkaResultConsumer {
	return NewKafkaResultConsumerWithSecurity(brokers, topic, group, processor, kafkaauth.Security{})
}

// NewKafkaResultConsumerWithSecurity 创建带 TLS/SASL 配置的消费组消费者。
func NewKafkaResultConsumerWithSecurity(
	brokers []string, topic, group string, processor *ResultProcessor, security kafkaauth.Security,
) *KafkaResultConsumer {
	if group == "" {
		group = "data-plane-enforcement"
	}
	config := kafka.ReaderConfig{
		Brokers: brokers, Topic: topic, GroupID: group,
		MinBytes: 1, MaxBytes: 10 << 20, CommitInterval: 0,
		StartOffset: kafka.FirstOffset,
	}
	if dialer := security.Dialer(); dialer != nil {
		config.Dialer = dialer
	}
	return &KafkaResultConsumer{
		reader:    kafka.NewReader(config),
		processor: processor, retryWait: time.Second,
		commitBatchSize: 100, commitIdle: 200 * time.Millisecond,
		logger: log.Default(),
	}
}

func (c *KafkaResultConsumer) Run(ctx context.Context) error {
	if c == nil || c.reader == nil || c.processor == nil {
		return errors.New("enforcement: kafka result consumer is not initialized")
	}
	batchSize := c.commitBatchSize
	if batchSize <= 0 {
		batchSize = 100
	}
	idle := c.commitIdle
	if idle <= 0 {
		idle = 200 * time.Millisecond
	}
	return runResultConsumer(ctx, c.reader, c.processor, c.retryWait, batchSize, idle, c.logger)
}

func (c *KafkaResultConsumer) Close() error {
	if c == nil || c.reader == nil {
		return nil
	}
	return c.reader.Close()
}

func (c *KafkaResultConsumer) logRetry(operation, key string, err error) {
	logRetry(c.logger, operation, key, err)
}

func logRetry(logger *log.Logger, operation, key string, err error) {
	if logger != nil {
		logger.Printf("enforcement result consumer %s failed key=%s error=%v",
			operation, strings.TrimSpace(key), err)
	}
}

type fetchedResult struct {
	message kafka.Message
	err     error
}

// runResultConsumer 将 Kafka 拉取与命令处理解耦，并按批量/空闲窗口提交 offset：
// 每条命令处理成功后仍等待可配置窗口再合并提交，既保持至少一次语义，也避免
// 逐条同步提交 offset 把吞吐限制在每秒数十条、放大 2,000 终端场景的处置时延。
func runResultConsumer(
	ctx context.Context,
	source resultMessageSource,
	processor resultMessageProcessor,
	retryWait time.Duration,
	batchSize int,
	commitIdle time.Duration,
	logger *log.Logger,
) error {
	if source == nil || processor == nil {
		return errors.New("enforcement: kafka result consumer is not initialized")
	}
	if retryWait <= 0 {
		retryWait = time.Second
	}
	if batchSize <= 0 {
		batchSize = 100
	}
	if commitIdle <= 0 {
		commitIdle = 200 * time.Millisecond
	}

	fetchCtx, cancelFetch := context.WithCancel(ctx)
	defer cancelFetch()
	stream := make(chan fetchedResult, batchSize*2)
	go func() {
		defer close(stream)
		for {
			message, err := source.FetchMessage(fetchCtx)
			if err != nil {
				if fetchCtx.Err() != nil {
					return
				}
				select {
				case stream <- fetchedResult{err: err}:
				case <-fetchCtx.Done():
					return
				}
				if sleepWithContext(fetchCtx, retryWait) != nil {
					return
				}
				continue
			}
			select {
			case stream <- fetchedResult{message: message}:
			case <-fetchCtx.Done():
				return
			}
		}
	}()

	pending := make([]kafka.Message, 0, batchSize)
	var idleTimer *time.Timer
	var idleC <-chan time.Time
	stopIdle := func() {
		if idleTimer != nil {
			idleTimer.Stop()
			idleTimer = nil
			idleC = nil
		}
	}
	startIdle := func() {
		if idleTimer == nil {
			idleTimer = time.NewTimer(commitIdle)
			idleC = idleTimer.C
		}
	}
	commitPending := func(commitCtx context.Context) bool {
		if len(pending) == 0 {
			return true
		}
		for {
			err := source.CommitMessages(commitCtx, pending...)
			if err == nil {
				pending = pending[:0]
				stopIdle()
				return true
			}
			if commitCtx.Err() != nil {
				return false
			}
			logRetry(logger, "commit", "", err)
			if sleepWithContext(commitCtx, retryWait) != nil {
				return false
			}
		}
	}
	processMessage := func(message kafka.Message) bool {
		for {
			if _, _, err := processor.ProcessMessage(ctx, message.Value); err == nil {
				return true
			} else if ctx.Err() != nil {
				return false
			} else {
				logRetry(logger, "process", string(message.Key), err)
			}
			if sleepWithContext(ctx, retryWait) != nil {
				return false
			}
		}
	}

	for {
		select {
		case <-ctx.Done():
			// 进程正常退出时尽力提交已处理消息；失败时由至少一次语义幂等重放。
			if len(pending) > 0 {
				flushCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				_ = source.CommitMessages(flushCtx, pending...)
				cancel()
			}
			stopIdle()
			return nil
		case item, ok := <-stream:
			if !ok {
				if !commitPending(ctx) {
					stopIdle()
					return nil
				}
				stopIdle()
				return nil
			}
			if item.err != nil {
				logRetry(logger, "fetch", "", item.err)
				continue
			}
			if !processMessage(item.message) {
				if len(pending) > 0 {
					flushCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
					_ = source.CommitMessages(flushCtx, pending...)
					cancel()
				}
				stopIdle()
				return nil
			}
			pending = append(pending, item.message)
			startIdle()
			if len(pending) >= batchSize {
				if !commitPending(ctx) {
					stopIdle()
					return nil
				}
			}
		case <-idleC:
			if !commitPending(ctx) {
				stopIdle()
				return nil
			}
		}
	}
}
