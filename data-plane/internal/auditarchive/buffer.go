package auditarchive

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// FailureBuffer 是持久化到本地文件的有界失败缓冲；达到上限时丢弃最旧任务并计数，
// 由服务层发出 AUDIT_ARCHIVE_BUFFER_FULL 告警。归档源数据仍在 audit_record 中，
// 缓冲仅承载失败任务的重试调度与审计证据，不保存 L3 明文。
type FailureBuffer struct {
	mu      sync.Mutex
	path    string
	max     int
	tasks   []PendingTask
	dropped int
}

// NewFailureBuffer 创建或加载有界失败缓冲；path 为空时为纯内存缓冲。
func NewFailureBuffer(max int, path string) (*FailureBuffer, error) {
	if max <= 0 {
		max = defaultMaxPending
	}
	buffer := &FailureBuffer{max: max, path: strings.TrimSpace(path)}
	if buffer.path != "" {
		data, err := os.ReadFile(buffer.path)
		if err == nil {
			var tasks []PendingTask
			if jsonErr := json.Unmarshal(data, &tasks); jsonErr != nil {
				return nil, fmt.Errorf("auditarchive: decode pending buffer: %w", jsonErr)
			}
			if len(tasks) > max {
				tasks = tasks[len(tasks)-max:]
			}
			buffer.tasks = tasks
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("auditarchive: read pending buffer: %w", err)
		}
	}
	return buffer, nil
}

// Add 将失败任务加入缓冲；同操作同锚点日期去重，缓冲满时丢弃最旧任务并返回 true。
func (b *FailureBuffer) Add(task PendingTask) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for index := range b.tasks {
		if b.tasks[index].Operation == task.Operation && b.tasks[index].AnchorDate == task.AnchorDate {
			task.RequestedAt = b.tasks[index].RequestedAt
			task.Attempts++
			b.tasks[index] = task
			return false, b.persistLocked()
		}
	}
	dropped := false
	if len(b.tasks) >= b.max {
		b.tasks = b.tasks[1:]
		b.dropped++
		dropped = true
	}
	b.tasks = append(b.tasks, task)
	return dropped, b.persistLocked()
}

// List 返回当前缓冲任务快照。
func (b *FailureBuffer) List() []PendingTask {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]PendingTask(nil), b.tasks...)
}

// Remove 移除已完成任务。
func (b *FailureBuffer) Remove(operation, anchorDate string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	kept := b.tasks[:0]
	for _, task := range b.tasks {
		if task.Operation == operation && task.AnchorDate == anchorDate {
			continue
		}
		kept = append(kept, task)
	}
	b.tasks = kept
	return b.persistLocked()
}

// Update 更新已存在任务的尝试次数与错误摘要，不改变排队顺序。
func (b *FailureBuffer) Update(task PendingTask) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for index := range b.tasks {
		if b.tasks[index].Operation == task.Operation && b.tasks[index].AnchorDate == task.AnchorDate {
			b.tasks[index] = task
			break
		}
	}
	return b.persistLocked()
}

// Dropped 返回累计丢弃任务数。
func (b *FailureBuffer) Dropped() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.dropped
}

// Len 返回当前缓冲任务数。
func (b *FailureBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.tasks)
}

func (b *FailureBuffer) persistLocked() error {
	if b.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(b.path), 0o750); err != nil {
		return fmt.Errorf("auditarchive: create buffer directory: %w", err)
	}
	data, err := json.MarshalIndent(b.tasks, "", "  ")
	if err != nil {
		return fmt.Errorf("auditarchive: encode pending buffer: %w", err)
	}
	temp, err := os.CreateTemp(filepath.Dir(b.path), ".pending-*")
	if err != nil {
		return fmt.Errorf("auditarchive: create temp buffer: %w", err)
	}
	tempName := temp.Name()
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		_ = os.Remove(tempName)
		return fmt.Errorf("auditarchive: write pending buffer: %w", err)
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempName)
		return fmt.Errorf("auditarchive: close pending buffer: %w", err)
	}
	if err := os.Rename(tempName, b.path); err != nil {
		_ = os.Remove(tempName)
		return fmt.Errorf("auditarchive: replace pending buffer: %w", err)
	}
	return nil
}
