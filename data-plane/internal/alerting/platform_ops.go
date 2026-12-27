package alerting

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall"
	"time"
)

const (
	defaultDiskWarningRatio  = 0.80
	defaultDiskCriticalRatio = 0.90
	defaultErrorRate         = 0.02
	defaultErrorRateSamples  = 20
	defaultPlatformInterval  = 30 * time.Second
)

// PlatformOpsPolicy 是平台运维告警阈值（FR-ALT-04、系统设计 §5.8/§11.4）。
type PlatformOpsPolicy struct {
	DiskWarningRatio    float64
	DiskCriticalRatio   float64
	ErrorRateThreshold  float64
	ErrorRateMinSamples uint64
	Interval            time.Duration
}

// Normalize 填充默认值并保证严重阈值不低于告警阈值。
func (p PlatformOpsPolicy) Normalize() PlatformOpsPolicy {
	if p.DiskWarningRatio <= 0 || p.DiskWarningRatio >= 1 {
		p.DiskWarningRatio = defaultDiskWarningRatio
	}
	if p.DiskCriticalRatio <= 0 || p.DiskCriticalRatio >= 1 {
		p.DiskCriticalRatio = defaultDiskCriticalRatio
	}
	if p.DiskCriticalRatio < p.DiskWarningRatio {
		p.DiskCriticalRatio = p.DiskWarningRatio
	}
	if p.ErrorRateThreshold <= 0 || p.ErrorRateThreshold >= 1 {
		p.ErrorRateThreshold = defaultErrorRate
	}
	if p.ErrorRateMinSamples == 0 {
		p.ErrorRateMinSamples = defaultErrorRateSamples
	}
	if p.Interval <= 0 {
		p.Interval = defaultPlatformInterval
	}
	return p
}

// NodeHealth 是平台节点健康快照，不包含节点密钥或 L3 明细。
type NodeHealth struct {
	NodeID string `json:"nodeId"`
	Role   string `json:"role,omitempty"`
	Status string `json:"status,omitempty"`
	Health string `json:"health,omitempty"`
}

// DiskUsage 是磁盘使用率快照；UsageRatio 为 0 且 TotalBytes > 0 时按 UsedBytes/TotalBytes 计算。
type DiskUsage struct {
	Path       string  `json:"path"`
	UsedBytes  uint64  `json:"usedBytes"`
	TotalBytes uint64  `json:"totalBytes"`
	UsageRatio float64 `json:"usageRatio"`
}

// PlatformCounters 是接入/检测/处置累计计数快照，用于计算窗口错误率。
// 所有字段均为进程内单调累计计数，不包含设备或原始报文信息。
type PlatformCounters struct {
	IngestReceived     uint64
	IngestErrors       uint64
	DetectionEvaluated uint64
	DetectionErrors    uint64
	EnforcementTotal   uint64
	EnforcementFailed  uint64
}

// PlatformHealthSnapshot 是平台运维告警评估输入；各字段为空表示本周期无对应数据源。
type PlatformHealthSnapshot struct {
	Nodes    []NodeHealth
	Disks    []DiskUsage
	Counters PlatformCounters
	Backlog  *BacklogSnapshot
}

// CollectDiskUsage 采集指定路径所在文件系统的使用率；非法或不可访问路径跳过。
func CollectDiskUsage(paths []string) []DiskUsage {
	seen := map[string]bool{}
	usages := make([]DiskUsage, 0, len(paths))
	for _, raw := range paths {
		path := strings.TrimSpace(raw)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		var stat syscall.Statfs_t
		if err := syscall.Statfs(path, &stat); err != nil {
			continue
		}
		blockSize := uint64(stat.Bsize)
		total := stat.Blocks * blockSize
		if total == 0 {
			continue
		}
		used := (stat.Blocks - stat.Bfree) * blockSize
		usages = append(usages, DiskUsage{
			Path: path, UsedBytes: used, TotalBytes: total,
			UsageRatio: float64(used) / float64(total),
		})
	}
	return usages
}

// EvaluatePlatformHealth 将节点离线、磁盘使用率过高与接入/检测/处置错误率超阈值
// 纳入统一告警中心（FR-ALT-04、系统设计 §5.8/§11.4）。同维度使用稳定去重键，
// 持续异常在聚合窗口内累计 occurrences，不重复建单；首轮仅建立错误率计数基线。
func (s *Service) EvaluatePlatformHealth(
	ctx context.Context, scope Scope, snapshot PlatformHealthSnapshot,
) (int, error) {
	now := s.now().UTC()
	inputs := make([]AlertInput, 0, len(snapshot.Nodes)+len(snapshot.Disks)+3)
	recoveryKeys := make([]string, 0, len(snapshot.Nodes)+len(snapshot.Disks)+3)
	recoverySeen := map[string]bool{}
	addRecovery := func(dedupeKey string) {
		if dedupeKey == "" || recoverySeen[dedupeKey] {
			return
		}
		recoverySeen[dedupeKey] = true
		recoveryKeys = append(recoveryKeys, dedupeKey)
	}
	for _, node := range snapshot.Nodes {
		nodeID := strings.TrimSpace(node.NodeID)
		if nodeID == "" || len(nodeID) > 128 {
			continue
		}
		status := strings.ToUpper(strings.TrimSpace(node.Status))
		health := strings.ToUpper(strings.TrimSpace(node.Health))
		if status == "REVOKED" || health == "REVOKED" {
			continue
		}
		if health != "OFFLINE" {
			if health == "ONLINE" {
				addRecovery("platform:node-offline:" + nodeID)
			}
			continue
		}
		inputs = append(inputs, AlertInput{
			Source: SourcePlatform, Kind: "NODE_OFFLINE", Level: LevelCritical,
			Title: "节点离线", Message: fmt.Sprintf("node=%s role=%s status=%s health=OFFLINE",
				nodeID, strings.TrimSpace(node.Role), status),
			DedupKey: "platform:node-offline:" + nodeID, OccurredAt: now, Actor: "system",
		})
	}
	policy := s.platformOps
	for _, disk := range snapshot.Disks {
		path := strings.TrimSpace(disk.Path)
		if path == "" || len(path) > 512 {
			continue
		}
		ratio := disk.UsageRatio
		if ratio <= 0 && disk.TotalBytes > 0 {
			ratio = float64(disk.UsedBytes) / float64(disk.TotalBytes)
		}
		if ratio <= 0 || ratio > 1 {
			continue
		}
		level := Level("")
		if ratio >= policy.DiskCriticalRatio {
			level = LevelCritical
		} else if ratio >= policy.DiskWarningRatio {
			level = LevelHigh
		}
		if level == "" {
			if ratio < policy.DiskWarningRatio {
				addRecovery("platform:disk-usage:" + path)
			}
			continue
		}
		inputs = append(inputs, AlertInput{
			Source: SourcePlatform, Kind: "DISK_USAGE_HIGH", Level: level,
			Title: "节点磁盘使用率过高",
			Message: fmt.Sprintf("path=%s used=%d total=%d usage_ratio=%.4f",
				path, disk.UsedBytes, disk.TotalBytes, ratio),
			DedupKey: "platform:disk-usage:" + path, OccurredAt: now, Actor: "system",
		})
	}
	if snapshot.Backlog != nil {
		if snapshot.Backlog.ThresholdBreached(0) {
			level := LevelHigh
			total := snapshot.Backlog.OutboxPending + snapshot.Backlog.IngestDeadLetters +
				snapshot.Backlog.ActionDeadLetters + snapshot.Backlog.AlertNotificationsPending
			if total >= 2000 {
				level = LevelCritical
			}
			inputs = append(inputs, AlertInput{
				Source: SourceCapacity, Kind: "PLATFORM_BACKLOG", Level: level,
				Title: "平台队列积压超过阈值",
				Message: fmt.Sprintf("outbox=%d ingest_dlq=%d action_dlq=%d notifications=%d threshold=1000",
					snapshot.Backlog.OutboxPending, snapshot.Backlog.IngestDeadLetters,
					snapshot.Backlog.ActionDeadLetters, snapshot.Backlog.AlertNotificationsPending),
				DedupKey: "platform:backlog", OccurredAt: now, Actor: "system",
			})
		} else {
			addRecovery("platform:backlog")
		}
	}
	delta, hasBaseline := s.nextPlatformCounters(snapshot.Counters)
	if hasBaseline {
		ingestTotal := delta.IngestReceived
		if delta.IngestErrors > ingestTotal {
			ingestTotal = delta.IngestErrors
		}
		var recovered bool
		inputs, recovered = appendRateAlert(inputs, policy, now, "platform:ingest-error-rate",
			"INGEST_ERROR_RATE", "接入错误率超过阈值", ingestTotal, delta.IngestErrors)
		if recovered {
			addRecovery("platform:ingest-error-rate")
		}
		inputs, recovered = appendRateAlert(inputs, policy, now, "platform:detection-error-rate",
			"DETECTION_ERROR_RATE", "检测错误率超过阈值",
			delta.DetectionEvaluated, delta.DetectionErrors)
		if recovered {
			addRecovery("platform:detection-error-rate")
		}
		inputs, recovered = appendRateAlert(inputs, policy, now, "platform:enforcement-error-rate",
			"ENFORCEMENT_ERROR_RATE", "处置错误率超过阈值",
			delta.EnforcementTotal, delta.EnforcementFailed)
		if recovered {
			addRecovery("platform:enforcement-error-rate")
		}
	}
	createdCount := 0
	var failures []error
	for _, input := range inputs {
		_, _, created, err := s.recordAndAudit(ctx, scope, input)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if created {
			createdCount++
		}
	}
	if resolver, ok := s.store.(DedupeRecoveryStore); ok {
		for _, dedupeKey := range recoveryKeys {
			alert, event, resolved, err := resolver.ResolveActiveByDedupe(
				ctx, scope, dedupeKey, "system", "platform condition recovered", now)
			if err != nil {
				failures = append(failures, err)
				continue
			}
			if !resolved {
				continue
			}
			if err := s.auditEvent(ctx, scope, event, alert.AlertID, "system",
				"platform condition recovered", ""); err != nil {
				failures = append(failures, err)
			}
		}
	}
	return createdCount, errors.Join(failures...)
}

func appendRateAlert(
	inputs []AlertInput, policy PlatformOpsPolicy, now time.Time,
	dedupeKey, kind, title string, total, failures uint64,
) ([]AlertInput, bool) {
	if total < policy.ErrorRateMinSamples {
		return inputs, false
	}
	rate := 0.0
	if total > 0 {
		rate = float64(failures) / float64(total)
	}
	if rate <= policy.ErrorRateThreshold {
		return inputs, true
	}
	level := LevelHigh
	if rate >= policy.ErrorRateThreshold*2 {
		level = LevelCritical
	}
	return append(inputs, AlertInput{
		Source: SourcePlatform, Kind: kind, Level: level, Title: title,
		Message: fmt.Sprintf("rate=%.4f window_failures=%d window_total=%d threshold=%.4f",
			rate, failures, total, policy.ErrorRateThreshold),
		DedupKey: dedupeKey, OccurredAt: now, Actor: "system",
	}), false
}

func (s *Service) nextPlatformCounters(current PlatformCounters) (PlatformCounters, bool) {
	s.platformMu.Lock()
	defer s.platformMu.Unlock()
	if !s.platformHasBaseline {
		s.platformBaseline = current
		s.platformHasBaseline = true
		return PlatformCounters{}, false
	}
	delta := PlatformCounters{
		IngestReceived:     counterDelta(current.IngestReceived, s.platformBaseline.IngestReceived),
		IngestErrors:       counterDelta(current.IngestErrors, s.platformBaseline.IngestErrors),
		DetectionEvaluated: counterDelta(current.DetectionEvaluated, s.platformBaseline.DetectionEvaluated),
		DetectionErrors:    counterDelta(current.DetectionErrors, s.platformBaseline.DetectionErrors),
		EnforcementTotal:   counterDelta(current.EnforcementTotal, s.platformBaseline.EnforcementTotal),
		EnforcementFailed:  counterDelta(current.EnforcementFailed, s.platformBaseline.EnforcementFailed),
	}
	s.platformBaseline = current
	return delta, true
}

func counterDelta(current, previous uint64) uint64 {
	if current < previous {
		return 0
	}
	return current - previous
}
