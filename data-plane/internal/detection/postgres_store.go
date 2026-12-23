package detection

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrInvalidDeviceIDHash 表示设备标识不是 32 字节摘要的十六进制编码。
var ErrInvalidDeviceIDHash = errors.New("detection: invalid device id hash")

// PostgresStore 将检测结果与对应的 Outbox 事件写入同一事务。
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore 创建区域 PostgreSQL 结果存储。
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

// Save 返回 false 表示结果已存在；只有首次插入才同时创建 Outbox 记录。
func (s *PostgresStore) Save(ctx context.Context, result Result) (bool, error) {
	if s == nil || s.pool == nil {
		return false, errors.New("detection: postgres store requires a pool")
	}
	artifacts, err := buildResultArtifacts(result)
	if err != nil {
		return false, err
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return false, fmt.Errorf("detection: begin result transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := setRLSScope(ctx, tx, result.TenantID, result.RegionID); err != nil {
		return false, err
	}
	command, err := tx.Exec(ctx, `
		INSERT INTO compliance_result (
			result_id, tenant_id, region_id, device_id, device_id_hash,
			event_id, rule_id, rule_version, verdict, risk_level,
			matched_evidence, evidence_schema_version, evaluated_at,
			device_id_hash_previous
		) VALUES (
			$1, $2, $3, NULL, $4,
			$5, $6, $7, $8, $9,
			$10, 1, $11,
			$12
		)
		ON CONFLICT (tenant_id, region_id, result_id) DO NOTHING`,
		result.ResultID, result.TenantID, result.RegionID, artifacts.deviceIDHash,
		result.EventID, result.RuleID, result.RuleVersion, result.Verdict, result.RiskLevel,
		artifacts.matchedEvidence, result.EvaluatedAt, nullableHash(artifacts.previousDeviceIDHash))
	if err != nil {
		return false, fmt.Errorf("detection: insert compliance result: %w", err)
	}
	if command.RowsAffected() == 0 {
		if err := tx.Commit(ctx); err != nil {
			return false, fmt.Errorf("detection: commit duplicate result: %w", err)
		}
		return false, nil
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO outbox (
			tenant_id, region_id, aggregate_type, aggregate_id, event_type,
			payload, headers, idempotency_key
		) VALUES ($1, $2, 'compliance_result', $3, $4, $5, $6, $3)`,
		result.TenantID, result.RegionID, result.ResultID, EventType,
		artifacts.payload, artifacts.headers); err != nil {
		return false, fmt.Errorf("detection: insert compliance result outbox: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("detection: commit compliance result: %w", err)
	}
	return true, nil
}

type resultArtifacts struct {
	deviceIDHash         []byte
	previousDeviceIDHash []byte
	matchedEvidence      []byte
	payload              []byte
	headers              []byte
}

func buildResultArtifacts(result Result) (resultArtifacts, error) {
	deviceIDHash, err := hex.DecodeString(result.DeviceIDHash)
	if err != nil || len(deviceIDHash) != sha256.Size {
		return resultArtifacts{}, ErrInvalidDeviceIDHash
	}
	var previousDeviceIDHash []byte
	if result.PreviousDeviceIDHash != "" {
		previousDeviceIDHash, err = hex.DecodeString(result.PreviousDeviceIDHash)
		if err != nil || len(previousDeviceIDHash) != sha256.Size {
			return resultArtifacts{}, ErrInvalidDeviceIDHash
		}
	}

	evidence := result.MatchedEvidence
	if evidence == nil {
		evidence = []string{}
	}
	matchedEvidence, err := json.Marshal(evidence)
	if err != nil {
		return resultArtifacts{}, fmt.Errorf("detection: encode matched evidence: %w", err)
	}
	eventResult := result
	eventResult.DeviceIDHash = hex.EncodeToString(deviceIDHash)
	eventResult.MatchedEvidence = evidence
	payload, err := json.Marshal(NewCloudEvent(eventResult))
	if err != nil {
		return resultArtifacts{}, fmt.Errorf("detection: encode cloud event: %w", err)
	}
	headers := make(map[string]string, 1)
	if result.TraceID != "" {
		headers["trace_id"] = result.TraceID
	}
	encodedHeaders, err := json.Marshal(headers)
	if err != nil {
		return resultArtifacts{}, fmt.Errorf("detection: encode event headers: %w", err)
	}
	return resultArtifacts{
		deviceIDHash:         deviceIDHash,
		previousDeviceIDHash: previousDeviceIDHash,
		matchedEvidence:      matchedEvidence,
		payload:              payload,
		headers:              encodedHeaders,
	}, nil
}

func nullableHash(value []byte) any {
	if len(value) == 0 {
		return nil
	}
	return value
}

// setRLSScope 使用事务本地设置，连接归还连接池后不会残留租户上下文。
func setRLSScope(ctx context.Context, tx pgx.Tx, tenantID, regionID string) error {
	if _, err := tx.Exec(ctx, `
		SELECT set_config('tcgp.tenant_id', $1, true),
		       set_config('tcgp.region_id', $2, true)`, tenantID, regionID); err != nil {
		return fmt.Errorf("detection: set tenant and region scope: %w", err)
	}
	return nil
}

// RetryStore 为结果存储增加有界指数退避；maxAttempts 包含首次调用。
type RetryStore struct {
	store       ResultStore
	maxAttempts int
	baseBackoff time.Duration
}

// NewRetryStore 包装结果存储；非正数重试上限表示只调用一次。
func NewRetryStore(store ResultStore, maxAttempts int, baseBackoff time.Duration) *RetryStore {
	if maxAttempts <= 0 {
		maxAttempts = 1
	}
	if baseBackoff < 0 {
		baseBackoff = 0
	}
	return &RetryStore{store: store, maxAttempts: maxAttempts, baseBackoff: baseBackoff}
}

// Save 在上下文取消或达到尝试上限时停止，已成功去重的结果不会重试。
func (s *RetryStore) Save(ctx context.Context, result Result) (bool, error) {
	if s == nil || s.store == nil {
		return false, errors.New("detection: retry store requires a delegate")
	}
	var lastErr error
	for attempt := 1; attempt <= s.maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		inserted, err := s.store.Save(ctx, result)
		if err == nil {
			return inserted, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if errors.Is(err, ErrInvalidDeviceIDHash) || attempt == s.maxAttempts {
			break
		}
		delay := jitterBackoff(exponentialBackoff(s.baseBackoff, attempt))
		if err := sleepWithContext(ctx, delay); err != nil {
			return false, err
		}
	}
	return false, fmt.Errorf("detection: save result after %d attempts: %w", s.maxAttempts, lastErr)
}

// exponentialBackoff 计算第 failedAttempt 次失败后的退避，并限制移位与溢出。
func exponentialBackoff(base time.Duration, failedAttempt int) time.Duration {
	if base <= 0 {
		return 0
	}
	shift := failedAttempt - 1
	if shift < 0 {
		shift = 0
	}
	if shift > 20 {
		shift = 20
	}
	const maxDuration = time.Duration(1<<63 - 1)
	if base > maxDuration>>uint(shift) {
		return maxDuration
	}
	return base << uint(shift)
}

func jitterBackoff(delay time.Duration) time.Duration {
	if delay <= 0 {
		return delay
	}
	const maxDuration = time.Duration(1<<63 - 1)
	factor := 0.8 + 0.4*rand.Float64()
	if float64(delay) > float64(maxDuration)/factor {
		return maxDuration
	}
	return time.Duration(float64(delay) * factor)
}

func sleepWithContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
