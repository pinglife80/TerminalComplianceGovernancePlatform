package detection

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/segmentio/kafka-go"
	"github.com/tcgp/data-plane/internal/kafkaauth"
	"github.com/tcgp/data-plane/internal/observability"
)

const (
	defaultOutboxTopic       = "detected.results"
	defaultOutboxInterval    = time.Second
	defaultOutboxBatchSize   = 100
	maxOutboxBatchSize       = 500
	defaultOutboxMaxAttempts = 3
	defaultOutboxBaseBackoff = 100 * time.Millisecond
	maxOutboxErrorRunes      = 500
)

// OutboxEvent 是待投递事件的最小表示，不包含租户明文业务数据。
type OutboxEvent struct {
	ID           string
	DeviceIDHash string
	Payload      json.RawMessage
	Headers      map[string]string
	Attempts     int
}

// EventProducer 由 Kafka 或测试替身实现同步投递。
type EventProducer interface {
	Publish(ctx context.Context, event OutboxEvent) error
}

// OutboxRelayOptions 配置单租户、单区域 relay 的轮询与重试行为。
type OutboxRelayOptions struct {
	Interval    time.Duration
	BatchSize   int
	MaxAttempts int
	BaseBackoff time.Duration
	Logger      *log.Logger
	Stats       *Stats
}

// PostgresOutboxRelay 从单租户、单区域 Outbox 读取并至少一次投递事件。
type PostgresOutboxRelay struct {
	pool        *pgxpool.Pool
	producer    EventProducer
	tenantID    string
	regionID    string
	interval    time.Duration
	batchSize   int
	maxAttempts int
	baseBackoff time.Duration
	logger      *log.Logger
	stats       *Stats
}

// NewPostgresOutboxRelay 创建 relay；MaxAttempts 是每轮对单条事件的调用上限。
func NewPostgresOutboxRelay(pool *pgxpool.Pool, producer EventProducer,
	tenantID, regionID string, options OutboxRelayOptions) *PostgresOutboxRelay {
	if options.Interval <= 0 {
		options.Interval = defaultOutboxInterval
	}
	if options.BatchSize <= 0 {
		options.BatchSize = defaultOutboxBatchSize
	}
	if options.BatchSize > maxOutboxBatchSize {
		options.BatchSize = maxOutboxBatchSize
	}
	if options.MaxAttempts <= 0 {
		options.MaxAttempts = defaultOutboxMaxAttempts
	}
	if options.BaseBackoff <= 0 {
		options.BaseBackoff = defaultOutboxBaseBackoff
	}
	if options.Logger == nil {
		options.Logger = log.Default()
	}
	return &PostgresOutboxRelay{
		pool:        pool,
		producer:    producer,
		tenantID:    tenantID,
		regionID:    regionID,
		interval:    options.Interval,
		batchSize:   options.BatchSize,
		maxAttempts: options.MaxAttempts,
		baseBackoff: options.BaseBackoff,
		logger:      options.Logger,
		stats:       options.Stats,
	}
}

// Run 立即处理一批，之后按间隔轮询；数据库和投递故障只记录日志，不终止进程。
func (r *PostgresOutboxRelay) Run(ctx context.Context) error {
	if r == nil || r.pool == nil {
		return errors.New("detection: outbox relay requires a pool")
	}
	if r.producer == nil {
		return errors.New("detection: outbox relay requires a producer")
	}
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
			if err := r.ProcessOnce(ctx); err != nil && ctx.Err() == nil {
				r.logFailure("poll", "", err)
			}
			timer.Reset(r.interval)
		}
	}
}

// ProcessOnce 处理一批事件；失败不阻断其他设备，同设备后续事件会由顺序检查跳过。
func (r *PostgresOutboxRelay) ProcessOnce(ctx context.Context) error {
	events, err := r.LoadPending(ctx)
	if err != nil {
		return err
	}
	for _, event := range events {
		if err := r.Publish(ctx, event); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			r.logFailure("publish", event.ID, err)
		}
	}
	return nil
}

// LoadPending 在带 RLS 的只读事务中按创建顺序读取有界批次，不持久化租约。
func (r *PostgresOutboxRelay) LoadPending(ctx context.Context) ([]OutboxEvent, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("detection: outbox relay requires a pool")
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("detection: begin outbox read transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setRLSScope(ctx, tx, r.tenantID, r.regionID); err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, `
		SELECT id, payload, headers, attempts, payload #>> '{data,device_id_hash}'
		FROM outbox
		WHERE tenant_id = $1 AND region_id = $2 AND published_at IS NULL
		ORDER BY created_at, id
		LIMIT $3`, r.tenantID, r.regionID, r.batchSize)
	if err != nil {
		return nil, fmt.Errorf("detection: query pending outbox: %w", err)
	}
	defer rows.Close()

	events := make([]OutboxEvent, 0)
	for rows.Next() {
		var event OutboxEvent
		var payload, encodedHeaders []byte
		if err := rows.Scan(&event.ID, &payload, &encodedHeaders, &event.Attempts, &event.DeviceIDHash); err != nil {
			return nil, fmt.Errorf("detection: scan pending outbox: %w", err)
		}
		event.DeviceIDHash = strings.ToLower(event.DeviceIDHash)
		if !validOutboxDeviceIDHash(event.DeviceIDHash) {
			return nil, fmt.Errorf("detection: outbox event %s: %w", event.ID, ErrInvalidDeviceIDHash)
		}
		event.Payload = append(json.RawMessage(nil), payload...)
		event.Headers = make(map[string]string)
		if len(encodedHeaders) > 0 {
			if err := json.Unmarshal(encodedHeaders, &event.Headers); err != nil {
				return nil, fmt.Errorf("detection: decode outbox headers: %w", err)
			}
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("detection: read pending outbox: %w", err)
	}
	rows.Close()
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("detection: commit outbox read transaction: %w", err)
	}
	return events, nil
}

// Publish 在同设备会话锁内复核顺序并执行有界退避重试；成功后才标记发布时间。
// 会话锁由数据库连接持有，Kafka 调用期间不存在打开的数据库事务，进程崩溃会释放锁。
func (r *PostgresOutboxRelay) Publish(ctx context.Context, event OutboxEvent) error {
	if r == nil || r.pool == nil {
		return errors.New("detection: outbox relay requires a pool")
	}
	if r.producer == nil {
		return errors.New("detection: outbox relay requires a producer")
	}
	event.DeviceIDHash = strings.ToLower(event.DeviceIDHash)
	if !validOutboxDeviceIDHash(event.DeviceIDHash) {
		return ErrInvalidDeviceIDHash
	}
	lock, err := r.acquireDeviceLock(ctx, event.DeviceIDHash)
	if err != nil {
		return err
	}
	defer lock.release()

	earliest, err := r.isEarliestPending(ctx, lock.conn, event)
	if err != nil {
		return err
	}
	if !earliest {
		return nil
	}
	var lastErr error
	for attempt := 1; attempt <= r.maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := r.producer.Publish(ctx, event)
		if err == nil {
			if err := r.markPublished(ctx, lock.conn, event.ID); err != nil {
				if r.stats != nil {
					r.stats.MarkOutboxFailed()
				}
				return err
			}
			if r.stats != nil {
				r.stats.MarkOutboxPublished()
			}
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		lastErr = err
		if err := r.markFailed(ctx, lock.conn, event.ID, err); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			r.logFailure("record publish failure", event.ID, err)
		}
		if attempt < r.maxAttempts {
			if r.stats != nil {
				r.stats.MarkOutboxRetried()
			}
			delay := jitterBackoff(exponentialBackoff(r.baseBackoff, attempt))
			if err := sleepWithContext(ctx, delay); err != nil {
				return err
			}
		}
	}
	if r.stats != nil {
		r.stats.MarkOutboxFailed()
	}
	return fmt.Errorf("detection: publish outbox event after %d attempts: %w", r.maxAttempts, lastErr)
}

func validOutboxDeviceIDHash(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == sha256.Size
}

type outboxTransactionBeginner interface {
	BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error)
}

type deviceLock struct {
	conn *pgxpool.Conn
	key  int64
}

func (r *PostgresOutboxRelay) acquireDeviceLock(ctx context.Context, deviceIDHash string) (*deviceLock, error) {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("detection: acquire outbox device lock connection: %w", err)
	}
	digest := sha256.Sum256([]byte(r.tenantID + "\x00" + r.regionID + "\x00" + deviceIDHash))
	lock := &deviceLock{conn: conn, key: int64(binary.BigEndian.Uint64(digest[:8]))}
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", lock.key); err != nil {
		conn.Release()
		return nil, fmt.Errorf("detection: lock outbox device: %w", err)
	}
	return lock, nil
}

func (l *deviceLock) release() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := l.conn.Exec(ctx, "SELECT pg_advisory_unlock($1)", l.key); err != nil {
		_ = l.conn.Conn().Close(ctx)
	}
	l.conn.Release()
}

func (r *PostgresOutboxRelay) isEarliestPending(ctx context.Context, db outboxTransactionBeginner,
	event OutboxEvent) (bool, error) {
	tx, err := db.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return false, fmt.Errorf("detection: begin outbox ordering check: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setRLSScope(ctx, tx, r.tenantID, r.regionID); err != nil {
		return false, err
	}
	var earliestID string
	err = tx.QueryRow(ctx, `
		SELECT id::text
		FROM outbox
		WHERE tenant_id = $1 AND region_id = $2 AND published_at IS NULL
		  AND lower(payload #>> '{data,device_id_hash}') = $3
		ORDER BY created_at, id
		LIMIT 1`, r.tenantID, r.regionID, event.DeviceIDHash).Scan(&earliestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("detection: find earliest pending device event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("detection: commit outbox ordering check: %w", err)
	}
	return earliestID == event.ID, nil
}

func (r *PostgresOutboxRelay) markPublished(ctx context.Context, db outboxTransactionBeginner, eventID string) error {
	tx, err := db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("detection: begin publish confirmation: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setRLSScope(ctx, tx, r.tenantID, r.regionID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE outbox
		SET published_at = now(), attempts = attempts + 1, last_error = NULL
		WHERE id = $1 AND tenant_id = $2 AND region_id = $3 AND published_at IS NULL`,
		eventID, r.tenantID, r.regionID); err != nil {
		return fmt.Errorf("detection: confirm outbox publish: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("detection: commit publish confirmation: %w", err)
	}
	return nil
}

func (r *PostgresOutboxRelay) markFailed(ctx context.Context, db outboxTransactionBeginner,
	eventID string, publishErr error) error {
	tx, err := db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("detection: begin publish failure update: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setRLSScope(ctx, tx, r.tenantID, r.regionID); err != nil {
		return err
	}
	lastError := sanitizeOutboxError(publishErr)
	if _, err := tx.Exec(ctx, `
		UPDATE outbox
		SET attempts = attempts + 1, last_error = $4
		WHERE id = $1 AND tenant_id = $2 AND region_id = $3 AND published_at IS NULL`,
		eventID, r.tenantID, r.regionID, lastError); err != nil {
		return fmt.Errorf("detection: record outbox publish failure: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("detection: commit publish failure update: %w", err)
	}
	return nil
}

func (r *PostgresOutboxRelay) logFailure(operation, eventID string, err error) {
	if r.logger == nil || err == nil {
		return
	}
	if eventID == "" {
		r.logger.Printf("detection outbox %s failed: %s", operation, sanitizeOutboxError(err))
		return
	}
	r.logger.Printf("detection outbox %s failed: event_id=%s error=%s",
		operation, eventID, sanitizeOutboxError(err))
}

var (
	urlCredentialsPattern = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://)[^/@\s]+@`)
	credentialPattern     = regexp.MustCompile(`(?i)\b(password|passwd|pwd|token|secret|api[_-]?key|access[_-]?key|private[_-]?key|authorization)\b(\s*[=:]\s*)(?:bearer\s+)?[^\s,;]+`)
)

// sanitizeOutboxError 限制数据库字段长度，并清理常见凭证及终端标识。
func sanitizeOutboxError(err error) string {
	if err == nil {
		return ""
	}
	text := urlCredentialsPattern.ReplaceAllString(err.Error(), "$1[redacted]@")
	text = credentialPattern.ReplaceAllString(text, "$1$2[redacted]")
	text = observability.RedactText(text)
	if utf8.RuneCountInString(text) <= maxOutboxErrorRunes {
		return text
	}
	runes := []rune(text)
	return string(runes[:maxOutboxErrorRunes])
}

// KafkaProducer 将 Outbox 事件同步写入 Kafka，成功返回后才允许确认发布时间。
type KafkaProducer struct {
	writer *kafka.Writer
	topic  string
}

// NewKafkaProducer 创建生产者；空主题使用 detected.results。
// 默认使用 PLAINTEXT 以兼容本地/同机开发；生产跨节点须使用 NewKafkaProducerWithSecurity（SASL_SSL/TLS）。
func NewKafkaProducer(brokers []string, topic string) *KafkaProducer {
	return NewKafkaProducerWithSecurity(brokers, topic, kafkaauth.Security{})
}

// NewKafkaProducerWithSecurity 创建带 TLS/SASL 配置的生产者。
func NewKafkaProducerWithSecurity(brokers []string, topic string, security kafkaauth.Security) *KafkaProducer {
	if topic == "" {
		topic = defaultOutboxTopic
	}
	writer := &kafka.Writer{
		Addr:                   kafka.TCP(brokers...),
		Balancer:               &kafka.Hash{},
		RequiredAcks:           kafka.RequireAll,
		AllowAutoTopicCreation: true,
		// relay 逐条同步投递；默认 1s BatchTimeout 会把单条同步写拖到秒级，
		// 直接放大检测到处置的积压与延迟。用小批量等待换取可控吞吐。
		BatchTimeout: 5 * time.Millisecond,
	}
	// 仅安全配置非空时设置 Transport；避免把 typed-nil *kafka.Transport 存入接口导致 Writer 调用空指针。
	if transport := security.Transport(); transport != nil {
		writer.Transport = transport
	}
	return &KafkaProducer{writer: writer, topic: topic}
}

// Publish 使用稳定 device_id_hash 作为分区键，并仅透传受控的 trace_id 头部。
func (p *KafkaProducer) Publish(ctx context.Context, event OutboxEvent) error {
	if p == nil || p.writer == nil {
		return errors.New("detection: kafka producer is not initialized")
	}
	if !validOutboxDeviceIDHash(event.DeviceIDHash) {
		return ErrInvalidDeviceIDHash
	}
	return p.writer.WriteMessages(ctx, newKafkaMessage(p.topic, event))
}

func newKafkaMessage(topic string, event OutboxEvent) kafka.Message {
	message := kafka.Message{
		Topic:   topic,
		Key:     []byte(event.DeviceIDHash),
		Value:   append([]byte(nil), event.Payload...),
		Headers: make([]kafka.Header, 0, 1),
	}
	if traceID := event.Headers["trace_id"]; traceID != "" {
		message.Headers = append(message.Headers, kafka.Header{Key: "trace_id", Value: []byte(traceID)})
	}
	return message
}

// Close 释放 Kafka writer；调用方应在 relay 停止后执行。
func (p *KafkaProducer) Close() error {
	if p == nil || p.writer == nil {
		return nil
	}
	return p.writer.Close()
}
