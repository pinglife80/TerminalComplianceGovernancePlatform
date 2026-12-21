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
)

// ResultProcessor 将检测结果转换为唯一持久命令，并在终态写入审计。
type ResultProcessor struct {
	orchestrator *Orchestrator
	scope        CommandScope
	blockTarget  string
	audit        CommandAuditWriter
}

type ResultProcessorOptions struct {
	BlockTarget string
	Audit       CommandAuditWriter
}

func NewResultProcessor(orchestrator *Orchestrator, scope CommandScope, options ResultProcessorOptions) *ResultProcessor {
	if options.BlockTarget == "" {
		options.BlockTarget = "any"
	}
	return &ResultProcessor{orchestrator: orchestrator, scope: scope,
		blockTarget: options.BlockTarget, audit: options.Audit}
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
	action := NormalizeAction(Action{
		TenantID: data.TenantID, RegionID: data.RegionID, DeviceIDHash: data.DeviceIDHash,
		ActionType: ActionBlock, Target: p.blockTarget, RuleVersion: data.RuleVersion,
		RequestedAt: data.EvaluatedAt, TraceID: data.TraceID,
	}, time.Now())
	command, err := p.orchestrator.Submit(action)
	if err != nil {
		return Command{}, true, fmt.Errorf("enforcement: submit result command: %w", err)
	}
	command, processErr := p.orchestrator.ProcessInScope(ctx, p.scope, action.CommandID)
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

func (p *ResultProcessor) ProcessMessage(ctx context.Context, payload []byte) (Command, bool, error) {
	var event detection.CloudEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return Command{}, false, fmt.Errorf("enforcement: decode compliance result: %w", err)
	}
	return p.Process(ctx, event)
}

// KafkaResultConsumer 使用消费组提供至少一次结果消费，审计成功后才提交 offset。
type KafkaResultConsumer struct {
	reader    *kafka.Reader
	processor *ResultProcessor
	retryWait time.Duration
	logger    *log.Logger
}

func NewKafkaResultConsumer(brokers []string, topic, group string, processor *ResultProcessor) *KafkaResultConsumer {
	if group == "" {
		group = "data-plane-enforcement"
	}
	return &KafkaResultConsumer{
		reader: kafka.NewReader(kafka.ReaderConfig{
			Brokers: brokers, Topic: topic, GroupID: group,
			MinBytes: 1, MaxBytes: 10 << 20, CommitInterval: 0,
			StartOffset: kafka.FirstOffset,
		}),
		processor: processor, retryWait: time.Second, logger: log.Default(),
	}
}

func (c *KafkaResultConsumer) Run(ctx context.Context) error {
	if c == nil || c.reader == nil || c.processor == nil {
		return errors.New("enforcement: kafka result consumer is not initialized")
	}
	for ctx.Err() == nil {
		message, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			c.logRetry("fetch", "", err)
			if err := sleepWithContext(ctx, c.retryWait); err != nil {
				return nil
			}
			continue
		}
		for {
			_, _, err = c.processor.ProcessMessage(ctx, message.Value)
			if err == nil {
				break
			}
			if ctx.Err() != nil {
				return nil
			}
			c.logRetry("process", string(message.Key), err)
			if err := sleepWithContext(ctx, c.retryWait); err != nil {
				return nil
			}
		}
		for {
			if err = c.reader.CommitMessages(ctx, message); err == nil {
				break
			}
			if ctx.Err() != nil {
				return nil
			}
			c.logRetry("commit", string(message.Key), err)
			if err := sleepWithContext(ctx, c.retryWait); err != nil {
				return nil
			}
		}
	}
	return nil
}

func (c *KafkaResultConsumer) Close() error {
	if c == nil || c.reader == nil {
		return nil
	}
	return c.reader.Close()
}

func (c *KafkaResultConsumer) logRetry(operation, key string, err error) {
	if c.logger != nil {
		c.logger.Printf("enforcement result consumer %s failed key=%s error=%v",
			operation, strings.TrimSpace(key), err)
	}
}
