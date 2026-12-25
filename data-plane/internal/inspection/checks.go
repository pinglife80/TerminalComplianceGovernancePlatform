package inspection

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tcgp/data-plane/internal/alerting"
)

func parseCertTargets(spec string) []CertificateTarget {
	targets := make([]CertificateTarget, 0)
	seen := map[string]bool{}
	for _, item := range strings.FieldsFunc(spec, func(r rune) bool {
		return r == ';' || r == ',' || r == '\n'
	}) {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		label := "certificate"
		path := trimmed
		if index := strings.IndexAny(trimmed, "=:"); index > 0 {
			label = strings.TrimSpace(trimmed[:index])
			path = strings.TrimSpace(trimmed[index+1:])
		}
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		if label == "" {
			label = "certificate"
		}
		targets = append(targets, CertificateTarget{Label: label, CertFile: path})
	}
	return targets
}

// ParseCertTargets 解析 label=path;... 形式的巡检证书目标。
func ParseCertTargets(spec string) []CertificateTarget {
	return parseCertTargets(spec)
}

func (s *Service) checkCertificate(ctx context.Context, now time.Time) Check {
	check := Check{Name: CheckCertificate, CheckedAt: now}
	if len(s.certTargets) == 0 {
		check.Status = StatusSkipped
		check.Summary = "未配置证书巡检目标"
		return check
	}
	warning := s.certWarning
	if warning <= 0 {
		warning = 30 * 24 * time.Hour
	}
	worst := StatusPass
	items := make([]map[string]any, 0, len(s.certTargets))
	failures := 0
	warnings := 0
	for _, target := range s.certTargets {
		notAfter, err := certificateNotAfter(target.CertFile)
		if err != nil {
			worst = worseStatus(worst, StatusFail)
			failures++
			items = append(items, map[string]any{
				"label": normalizeLabel(target.Label), "status": string(StatusFail),
				"error": "证书读取或解析失败",
			})
			continue
		}
		remaining := notAfter.Sub(now)
		status := StatusPass
		if !notAfter.After(now) || remaining <= 7*24*time.Hour {
			status = StatusFail
			failures++
		} else if remaining <= warning {
			status = StatusWarn
			warnings++
		}
		worst = worseStatus(worst, status)
		items = append(items, map[string]any{
			"label":          normalizeLabel(target.Label),
			"status":         string(status),
			"notAfter":       notAfter.UTC().Format(time.RFC3339),
			"remainingHours": int(remaining / time.Hour),
		})
	}
	check.Status = worst
	check.Summary = fmt.Sprintf("证书巡检 %d 个：失败 %d、告警 %d", len(s.certTargets), failures, warnings)
	check.Details = map[string]any{"targets": items}
	return check
}

func certificateNotAfter(path string) (time.Time, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return time.Time{}, err
	}
	block, rest := pem.Decode(raw)
	if block == nil {
		return time.Time{}, errors.New("inspection: no PEM block in certificate")
	}
	if block.Type != "CERTIFICATE" {
		block, _ = pem.Decode(rest)
		if block == nil || block.Type != "CERTIFICATE" {
			return time.Time{}, errors.New("inspection: PEM block is not a certificate")
		}
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return time.Time{}, err
	}
	return cert.NotAfter.UTC(), nil
}

func (s *Service) checkDisk(ctx context.Context, now time.Time) Check {
	check := Check{Name: CheckDisk, CheckedAt: now}
	if len(s.diskPaths) == 0 {
		check.Status = StatusSkipped
		check.Summary = "未配置磁盘巡检路径"
		return check
	}
	collector := s.collectDisks
	if collector == nil {
		collector = func(paths []string) []DiskUsage {
			raw := alerting.CollectDiskUsage(paths)
			usages := make([]DiskUsage, 0, len(raw))
			for _, item := range raw {
				usages = append(usages, DiskUsage{
					Path: item.Path, UsedBytes: item.UsedBytes,
					TotalBytes: item.TotalBytes, UsageRatio: item.UsageRatio,
				})
			}
			return usages
		}
	}
	usages := collector(s.diskPaths)
	if len(usages) == 0 {
		check.Status = StatusFail
		check.Summary = "磁盘巡检路径均不可访问"
		return check
	}
	warning := s.diskWarningRatio
	if warning <= 0 {
		warning = 0.80
	}
	critical := s.diskCriticalRatio
	if critical <= 0 {
		critical = 0.90
	}
	worst := StatusPass
	items := make([]map[string]any, 0, len(usages))
	maxRatio := 0.0
	for _, usage := range usages {
		status := StatusPass
		if usage.UsageRatio >= critical {
			status = StatusFail
		} else if usage.UsageRatio >= warning {
			status = StatusWarn
		}
		worst = worseStatus(worst, status)
		if usage.UsageRatio > maxRatio {
			maxRatio = usage.UsageRatio
		}
		items = append(items, map[string]any{
			"path":       usage.Path,
			"status":     string(status),
			"usageRatio": round4(usage.UsageRatio),
			"usedBytes":  usage.UsedBytes,
			"totalBytes": usage.TotalBytes,
		})
	}
	check.Status = worst
	check.Summary = fmt.Sprintf("磁盘最高使用率 %.2f%%（阈值 %.0f%%/%.0f%%）",
		maxRatio*100, warning*100, critical*100)
	check.Details = map[string]any{"filesystems": items}
	return check
}

func (s *Service) checkBacklog(ctx context.Context, now time.Time) Check {
	check := Check{Name: CheckBacklog, CheckedAt: now}
	if s.backlogProvider == nil {
		check.Status = StatusSkipped
		check.Summary = "未配置积压检查数据源"
		return check
	}
	backlog, err := s.backlogProvider(ctx)
	if err != nil {
		check.Status = StatusFail
		check.Summary = "积压检查查询失败"
		check.Details = map[string]any{"error": sanitizeError(err)}
		return check
	}
	total := backlog.Total()
	warnThreshold := s.backlogWarnThreshold
	if warnThreshold < 0 {
		warnThreshold = 0
	}
	failThreshold := s.backlogFailThreshold
	if failThreshold <= 0 {
		failThreshold = 1000
	}
	if warnThreshold == 0 {
		warnThreshold = 100
	}
	status := StatusPass
	if total >= int64(failThreshold) {
		status = StatusFail
	} else if total >= int64(warnThreshold) {
		status = StatusWarn
	}
	check.Status = status
	check.Summary = fmt.Sprintf("待处理积压 %d（outbox=%d, ingest_dlq=%d, action_dlq=%d, notifications=%d）",
		total, backlog.OutboxPending, backlog.IngestDeadLetters,
		backlog.ActionDeadLetters, backlog.AlertNotificationsPending)
	check.Details = map[string]any{
		"total":                     total,
		"outboxPending":             backlog.OutboxPending,
		"ingestDeadLetters":         backlog.IngestDeadLetters,
		"actionDeadLetters":         backlog.ActionDeadLetters,
		"alertNotificationsPending": backlog.AlertNotificationsPending,
		"warnThreshold":             warnThreshold,
		"failThreshold":             failThreshold,
	}
	return check
}

func (s *Service) checkReconcile(ctx context.Context, now time.Time) Check {
	check := Check{Name: CheckReconcile, CheckedAt: now}
	if s.reconcileProvider == nil {
		check.Status = StatusSkipped
		check.Summary = "未启用区域自治对账"
		return check
	}
	snapshot, ok := s.reconcileProvider()
	if !ok || snapshot.ReconciledAt == nil || snapshot.ReconciledAt.IsZero() {
		check.Status = StatusWarn
		check.Summary = "尚未完成区域对账"
		return check
	}
	status := StatusPass
	switch {
	case strings.EqualFold(snapshot.State, "OFFLINE") || snapshot.ConsecutiveFailures >= 3:
		status = StatusFail
	case !snapshot.InSync || snapshot.Diffs > 0 || snapshot.ConsecutiveFailures > 0:
		status = StatusWarn
	}
	check.Status = status
	check.Summary = fmt.Sprintf("对账状态 %s，差异 %d，连续失败 %d",
		snapshot.State, snapshot.Diffs, snapshot.ConsecutiveFailures)
	check.Details = map[string]any{
		"state":               snapshot.State,
		"inSync":              snapshot.InSync,
		"diffs":               snapshot.Diffs,
		"consecutiveFailures": snapshot.ConsecutiveFailures,
		"reconciledAt":        snapshot.ReconciledAt.UTC().Format(time.RFC3339),
	}
	return check
}

func (s *Service) checkBackup(ctx context.Context, now time.Time) Check {
	check := Check{Name: CheckBackup, CheckedAt: now}
	dir := strings.TrimSpace(s.backupDir)
	if dir == "" {
		check.Status = StatusSkipped
		check.Summary = "未配置备份目录"
		return check
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		check.Status = StatusFail
		check.Summary = "备份目录不可访问"
		check.Details = map[string]any{"directory": filepath.Base(dir), "error": sanitizeError(err)}
		return check
	}
	var latest time.Time
	var latestName string
	for _, entry := range entries {
		if entry.Name() == "." || entry.Name() == ".." {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil || info.ModTime().IsZero() {
			continue
		}
		if info.ModTime().After(latest) {
			latest = info.ModTime().UTC()
			latestName = entry.Name()
		}
	}
	if latest.IsZero() {
		check.Status = StatusFail
		check.Summary = "未发现备份产物"
		return check
	}
	maxAge := s.backupMaxAge
	if maxAge <= 0 {
		maxAge = 36 * time.Hour
	}
	age := now.Sub(latest)
	status := StatusPass
	if age > maxAge {
		status = StatusFail
	}
	check.Status = status
	check.Summary = fmt.Sprintf("最近备份 %s（距今 %s，上限 %s）",
		latest.Format(time.RFC3339), age.Truncate(time.Second), maxAge)
	check.Details = map[string]any{
		"latestArtifact": latestName,
		"latestAt":       latest.Format(time.RFC3339),
		"ageSeconds":     int64(age / time.Second),
		"maxAgeSeconds":  int64(maxAge / time.Second),
	}
	return check
}

func worseStatus(current, candidate Status) Status {
	rank := func(status Status) int {
		switch status {
		case StatusFail:
			return 3
		case StatusWarn:
			return 2
		case StatusPass:
			return 1
		default:
			return 0
		}
	}
	if rank(candidate) > rank(current) {
		return candidate
	}
	return current
}

func overallStatus(checks []Check) Status {
	overall := StatusPass
	for _, check := range checks {
		if check.Status == StatusSkipped {
			continue
		}
		overall = worseStatus(overall, check.Status)
	}
	return overall
}

func normalizeLabel(label string) string {
	trimmed := strings.TrimSpace(label)
	if trimmed == "" {
		return "certificate"
	}
	if len(trimmed) > 64 {
		return trimmed[:64]
	}
	return trimmed
}

func sanitizeError(err error) string {
	if err == nil {
		return ""
	}
	message := err.Error()
	if pathErr, ok := err.(*os.PathError); ok {
		if errors.Is(pathErr.Err, os.ErrNotExist) {
			return "not found"
		}
		if errors.Is(pathErr.Err, os.ErrPermission) {
			return "permission denied"
		}
		return "io error"
	}
	if len(message) > 200 {
		message = message[:200]
	}
	return message
}

func marshalReport(report Report) ([]byte, error) {
	return json.MarshalIndent(report, "", "  ")
}

func round4(value float64) float64 {
	if value < 0 {
		return 0
	}
	return float64(int(value*10000+0.5)) / 10000
}
