package inspection

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	reportDateLayout = "2006-01-02"
	defaultInterval  = time.Hour
)

// Service 生成并持久化每日巡检报告，支持按日幂等执行与最新报告查询。
type Service struct {
	tenantID             string
	regionID             string
	reportDir            string
	certTargets          []CertificateTarget
	certWarning          time.Duration
	diskPaths            []string
	diskWarningRatio     float64
	diskCriticalRatio    float64
	collectDisks         func(paths []string) []DiskUsage
	backlogProvider      func(ctx context.Context) (Backlog, error)
	backlogWarnThreshold int
	backlogFailThreshold int
	reconcileProvider    func() (ReconcileSnapshot, bool)
	backupDir            string
	backupMaxAge         time.Duration
	audit                AuditSink
	now                  func() time.Time
	mu                   sync.Mutex
}

// NewService 校验配置并返回巡检服务。
func NewService(options Options) (*Service, error) {
	if strings.TrimSpace(options.TenantID) == "" || strings.TrimSpace(options.RegionID) == "" {
		return nil, errors.New("inspection: tenant and region are required")
	}
	if strings.TrimSpace(options.ReportDir) == "" {
		return nil, errors.New("inspection: report directory is required")
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	service := &Service{
		tenantID:             strings.TrimSpace(options.TenantID),
		regionID:             strings.TrimSpace(options.RegionID),
		reportDir:            strings.TrimSpace(options.ReportDir),
		certTargets:          append([]CertificateTarget(nil), options.CertTargets...),
		certWarning:          options.CertWarning,
		diskPaths:            append([]string(nil), options.DiskPaths...),
		diskWarningRatio:     options.DiskWarningRatio,
		diskCriticalRatio:    options.DiskCriticalRatio,
		collectDisks:         options.CollectDisks,
		backlogProvider:      options.BacklogProvider,
		backlogWarnThreshold: options.BacklogWarnThreshold,
		backlogFailThreshold: options.BacklogFailThreshold,
		reconcileProvider:    options.ReconcileProvider,
		backupDir:            strings.TrimSpace(options.BackupDir),
		backupMaxAge:         options.BackupMaxAge,
		audit:                options.Audit,
		now:                  now,
	}
	if service.certWarning <= 0 {
		service.certWarning = 30 * 24 * time.Hour
	}
	if service.diskWarningRatio <= 0 {
		service.diskWarningRatio = 0.80
	}
	if service.diskCriticalRatio <= 0 {
		service.diskCriticalRatio = 0.90
	}
	if service.backlogWarnThreshold <= 0 {
		service.backlogWarnThreshold = 100
	}
	if service.backlogFailThreshold <= 0 {
		service.backlogFailThreshold = 1000
	}
	if service.backupMaxAge <= 0 {
		service.backupMaxAge = 36 * time.Hour
	}
	return service, nil
}

// Generate 立即生成指定时间所在 UTC 日期的巡检报告，写入日期文件与 latest.json，并写区域审计。
func (s *Service) Generate(ctx context.Context, now time.Time) (Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.generateLocked(ctx, now.UTC())
}

func (s *Service) generateLocked(ctx context.Context, now time.Time) (Report, error) {
	if now.IsZero() {
		now = s.now().UTC()
	}
	checks := []Check{
		s.checkCertificate(ctx, now),
		s.checkDisk(ctx, now),
		s.checkBacklog(ctx, now),
		s.checkReconcile(ctx, now),
		s.checkBackup(ctx, now),
	}
	date := now.Format(reportDateLayout)
	report := Report{
		ReportID:    "inspection-" + s.regionID + "-" + date,
		TenantID:    s.tenantID,
		RegionID:    s.regionID,
		Date:        date,
		GeneratedAt: now,
		Overall:     overallStatus(checks),
		Checks:      checks,
	}
	encoded, err := marshalReport(report)
	if err != nil {
		return Report{}, fmt.Errorf("inspection: encode report: %w", err)
	}
	if s.audit != nil {
		if err := s.audit.Append(ctx, AuditEntry{
			TenantID: s.tenantID, RegionID: s.regionID, Actor: "inspection-worker",
			Action: "inspection.report.generated", Resource: "inspection:" + date,
			After: encoded, OccurredAt: now,
		}); err != nil {
			return Report{}, fmt.Errorf("inspection: audit report: %w", err)
		}
	}
	if err := os.MkdirAll(s.reportDir, 0o750); err != nil {
		return Report{}, fmt.Errorf("inspection: create report directory: %w", err)
	}
	if err := writeFileAtomic(s.reportPath(date), encoded); err != nil {
		return Report{}, err
	}
	if err := writeFileAtomic(filepath.Join(s.reportDir, "latest.json"), encoded); err != nil {
		return Report{}, err
	}
	return report, nil
}

// RunIfDue 在当天报告尚不存在时生成报告；已存在时返回已有报告且 generated=false（每日幂等）。
func (s *Service) RunIfDue(ctx context.Context, now time.Time) (Report, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	utc := now.UTC()
	if utc.IsZero() {
		utc = s.now().UTC()
	}
	date := utc.Format(reportDateLayout)
	if existing, err := s.loadPath(s.reportPath(date)); err == nil {
		return existing, false, nil
	}
	report, err := s.generateLocked(ctx, utc)
	if err != nil {
		return Report{}, false, err
	}
	return report, true, nil
}

// Run 周期检查并生成每日巡检报告，直到 ctx 结束。
func (s *Service) Run(ctx context.Context, interval time.Duration,
	onReport func(Report), onError func(error)) error {
	if interval <= 0 {
		interval = defaultInterval
	}
	runIfDue := func() {
		report, generated, err := s.RunIfDue(ctx, s.now().UTC())
		if err != nil {
			if ctx.Err() == nil && onError != nil {
				onError(err)
			}
			return
		}
		if generated && onReport != nil {
			onReport(report)
		}
	}
	runIfDue()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			runIfDue()
		}
	}
}

// Latest 返回最新巡检报告；尚无报告时返回 ErrReportNotFound。
func (s *Service) Latest() (Report, error) {
	if report, err := s.loadPath(filepath.Join(s.reportDir, "latest.json")); err == nil {
		return report, nil
	}
	entries, err := os.ReadDir(s.reportDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Report{}, ErrReportNotFound
		}
		return Report{}, fmt.Errorf("inspection: read report directory: %w", err)
	}
	var latestName string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, "inspection-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		if name > latestName {
			latestName = name
		}
	}
	if latestName == "" {
		return Report{}, ErrReportNotFound
	}
	return s.loadPath(filepath.Join(s.reportDir, latestName))
}

// LoadByDate 返回指定 UTC 日期（YYYY-MM-DD）的巡检报告。
func (s *Service) LoadByDate(date string) (Report, error) {
	if _, err := time.Parse(reportDateLayout, date); err != nil {
		return Report{}, fmt.Errorf("inspection: invalid report date")
	}
	return s.loadPath(s.reportPath(date))
}

func (s *Service) reportPath(date string) string {
	return filepath.Join(s.reportDir, "inspection-"+date+".json")
}

func (s *Service) loadPath(path string) (Report, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Report{}, ErrReportNotFound
		}
		return Report{}, fmt.Errorf("inspection: read report: %w", err)
	}
	var report Report
	if err := json.Unmarshal(raw, &report); err != nil {
		return Report{}, fmt.Errorf("inspection: decode report: %w", err)
	}
	return report, nil
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("inspection: create report directory: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".inspection-*")
	if err != nil {
		return fmt.Errorf("inspection: create temp report: %w", err)
	}
	name := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(name)
		}
	}()
	if err := temp.Chmod(0o640); err != nil {
		_ = temp.Close()
		return fmt.Errorf("inspection: chmod temp report: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return fmt.Errorf("inspection: write temp report: %w", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("inspection: sync temp report: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("inspection: close temp report: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("inspection: commit report: %w", err)
	}
	cleanup = false
	return nil
}
