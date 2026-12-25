package lists

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 名单审计动作常量（STD-DATA-001 §9：名单变更必须审计）。
const (
	AuditListCreated      = "list.created"
	AuditListUpdated      = "list.updated"
	AuditListDisabled     = "list.disabled"
	AuditEntriesBatch     = "list.entries.batch"
	AuditEntriesAutoBlock = "list.entries.auto_block"
	AuditEntriesImported  = "list.entries.import"
	AuditEntriesExported  = "list.entries.export"
	AuditEntryRevoked     = "list.entry.unblock"
	AuditEntriesRevoked   = "list.entries.revoke"
	AuditExpiredReclaimed = "list.entries.reclaim"
	AuditDEKRotated       = "list.dek.rotate"
)

// AuditEvent 是名单变更审计记录；Detail 只允许记录计数、ID、状态等元数据，
// 禁止写入条目明文、密钥、DEK 或盐。
type AuditEvent struct {
	ID           string         `json:"id"`
	TenantID     string         `json:"tenantId"`
	RegionID     string         `json:"regionId"`
	ChainScope   string         `json:"chainScope"`
	Sequence     int64          `json:"sequence"`
	Actor        string         `json:"actor"`
	Action       string         `json:"action"`
	Resource     string         `json:"resource"`
	Result       string         `json:"result"`
	Reason       string         `json:"reason,omitempty"`
	Detail       map[string]any `json:"detail,omitempty"`
	OccurredAt   time.Time      `json:"occurredAt"`
	PreviousHash string         `json:"previousHash"`
	Hash         string         `json:"hash"`
}

// AuditVerification 是区域审计链校验结果。
type AuditVerification struct {
	Valid      bool     `json:"valid"`
	ChainScope string   `json:"chainScope"`
	Length     int64    `json:"length"`
	RootHash   string   `json:"rootHash"`
	Problems   []string `json:"problems"`
}

// AuditLogger 是名单审计写入与校验接口；生产可适配区域 audit_record 哈希链。
type AuditLogger interface {
	Append(ctx context.Context, event AuditEvent) (AuditEvent, error)
	List(ctx context.Context, scope Scope, resource string) ([]AuditEvent, error)
	Verify(ctx context.Context, scope Scope) (AuditVerification, error)
}

type memoryAuditChain struct {
	events   []AuditEvent
	lastHash string
	nextSeq  int64
}

// MemoryAuditLog 是并发安全的进程内哈希链审计日志，供单元测试与本地开发使用。
type MemoryAuditLog struct {
	mu     sync.RWMutex
	chains map[string]*memoryAuditChain
	now    func() time.Time
	idGen  func(prefix string) string
}

// NewMemoryAuditLog 创建内存审计日志；now/idGen 为空时使用系统时钟与随机 ID。
func NewMemoryAuditLog(now func() time.Time, idGen func(string) string) *MemoryAuditLog {
	if now == nil {
		now = time.Now
	}
	if idGen == nil {
		idGen = randomID
	}
	return &MemoryAuditLog{chains: make(map[string]*memoryAuditChain), now: now, idGen: idGen}
}

// Append 追加审计记录并维护 (tenant, region) 链式哈希。
func (l *MemoryAuditLog) Append(_ context.Context, event AuditEvent) (AuditEvent, error) {
	scope := Scope{TenantID: event.TenantID, RegionID: event.RegionID}
	if !scope.Valid() {
		return AuditEvent{}, fmt.Errorf("%w: 审计缺少租户或区域", ErrValidation)
	}
	if strings.TrimSpace(event.Action) == "" || strings.TrimSpace(event.Resource) == "" {
		return AuditEvent{}, fmt.Errorf("%w: 审计缺少 action 或 resource", ErrValidation)
	}
	if event.Result == "" {
		event.Result = "SUCCESS"
	}
	key := event.TenantID + "\x00" + event.RegionID
	l.mu.Lock()
	defer l.mu.Unlock()
	chain := l.chains[key]
	if chain == nil {
		chain = &memoryAuditChain{nextSeq: 1, lastHash: strings.Repeat("0", sha256.Size*2)}
		l.chains[key] = chain
	}
	if event.ChainScope == "" {
		event.ChainScope = "region:" + event.RegionID
	}
	if event.ID == "" {
		event.ID = l.idGen("aud")
	}
	if event.Detail != nil {
		detail := make(map[string]any, len(event.Detail))
		for key, value := range event.Detail {
			detail[key] = value
		}
		event.Detail = detail
	}
	if event.OccurredAt.IsZero() {
		event.OccurredAt = l.now().UTC()
	} else {
		event.OccurredAt = event.OccurredAt.UTC()
	}
	event.Sequence = chain.nextSeq
	event.PreviousHash = chain.lastHash
	hash, err := auditEventHash(event)
	if err != nil {
		return AuditEvent{}, err
	}
	event.Hash = hash
	chain.events = append(chain.events, event)
	chain.nextSeq++
	chain.lastHash = hash
	return event, nil
}

// List 按资源返回链内审计事件；resource 为空时返回该区域全部事件。
func (l *MemoryAuditLog) List(_ context.Context, scope Scope, resource string) ([]AuditEvent, error) {
	key := scope.TenantID + "\x00" + scope.RegionID
	l.mu.RLock()
	defer l.mu.RUnlock()
	chain := l.chains[key]
	if chain == nil {
		return []AuditEvent{}, nil
	}
	events := make([]AuditEvent, 0, len(chain.events))
	for _, event := range chain.events {
		if resource != "" && event.Resource != resource {
			continue
		}
		events = append(events, cloneAuditEvent(event))
	}
	return events, nil
}

// Verify 重算链内哈希并检查序号、前序哈希与内容完整性。
func (l *MemoryAuditLog) Verify(_ context.Context, scope Scope) (AuditVerification, error) {
	key := scope.TenantID + "\x00" + scope.RegionID
	l.mu.RLock()
	chain := l.chains[key]
	var events []AuditEvent
	if chain != nil {
		events = make([]AuditEvent, len(chain.events))
		for i, event := range chain.events {
			events[i] = cloneAuditEvent(event)
		}
	}
	l.mu.RUnlock()

	verification := AuditVerification{
		Valid:      true,
		ChainScope: "region:" + scope.RegionID,
		Length:     int64(len(events)),
		RootHash:   strings.Repeat("0", sha256.Size*2),
		Problems:   []string{},
	}
	previousHash := strings.Repeat("0", sha256.Size*2)
	expectedSeq := int64(1)
	for _, event := range events {
		if event.ChainScope != verification.ChainScope {
			verification.Problems = append(verification.Problems,
				fmt.Sprintf("chain_scope 不一致: seq=%d scope=%s", event.Sequence, event.ChainScope))
		}
		if event.Sequence != expectedSeq {
			verification.Problems = append(verification.Problems,
				fmt.Sprintf("seq_no 不连续: 期望 %d, 实际 %d", expectedSeq, event.Sequence))
		}
		if event.PreviousHash != previousHash {
			verification.Problems = append(verification.Problems,
				fmt.Sprintf("prev_hash 断裂: seq=%d", event.Sequence))
		}
		computed, err := auditEventHash(event)
		if err != nil {
			verification.Problems = append(verification.Problems,
				fmt.Sprintf("detail JSON 非法: seq=%d", event.Sequence))
		} else if computed != event.Hash {
			verification.Problems = append(verification.Problems,
				fmt.Sprintf("hash 不匹配: seq=%d", event.Sequence))
		}
		previousHash = event.Hash
		verification.RootHash = event.Hash
		expectedSeq = event.Sequence + 1
	}
	verification.Valid = len(verification.Problems) == 0
	return verification, nil
}

func auditEventHash(event AuditEvent) (string, error) {
	detail := []byte(nil)
	if len(event.Detail) > 0 {
		encoded, err := json.Marshal(event.Detail)
		if err != nil {
			return "", fmt.Errorf("lists: encode audit detail: %w", err)
		}
		detail = encoded
	}
	digest := sha256.New()
	parts := [][]byte{
		[]byte(event.PreviousHash),
		[]byte(event.TenantID),
		[]byte(event.RegionID),
		[]byte(event.ChainScope),
		[]byte(strconv.FormatInt(event.Sequence, 10)),
		[]byte(event.Actor),
		[]byte(event.Action),
		[]byte(event.Resource),
		[]byte(event.Result),
		[]byte(event.Reason),
		detail,
		[]byte(event.OccurredAt.UTC().Format(time.RFC3339Nano)),
	}
	for _, part := range parts {
		var size [8]byte
		putUint64(size[:], uint64(len(part)))
		_, _ = digest.Write(size[:])
		_, _ = digest.Write(part)
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func putUint64(buf []byte, value uint64) {
	for i := 7; i >= 0; i-- {
		buf[i] = byte(value)
		value >>= 8
	}
}

func cloneAuditEvent(event AuditEvent) AuditEvent {
	cloned := event
	if event.Detail != nil {
		cloned.Detail = make(map[string]any, len(event.Detail))
		for key, value := range event.Detail {
			cloned.Detail[key] = value
		}
	}
	return cloned
}
