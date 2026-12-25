package inspection

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	cryptorand "crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type memoryAudit struct {
	entries []AuditEntry
	err     error
}

func (m *memoryAudit) Append(_ context.Context, entry AuditEntry) error {
	if m.err != nil {
		return m.err
	}
	m.entries = append(m.entries, entry)
	return nil
}

func writeTestCertificate(t *testing.T, dir, name string, notAfter time.Time) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), cryptorand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "inspection-test"},
		NotBefore:             notAfter.Add(-48 * time.Hour),
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	encoded, err := x509.CreateCertificate(cryptorand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	path := filepath.Join(dir, name)
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create cert file: %v", err)
	}
	if err := pem.Encode(file, &pem.Block{Type: "CERTIFICATE", Bytes: encoded}); err != nil {
		t.Fatalf("encode cert: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close cert file: %v", err)
	}
	return path
}

func fixedNow() time.Time {
	return time.Date(2026, 12, 24, 1, 0, 0, 0, time.UTC)
}

func TestServiceGenerateDailyReportAndIdempotentRun(t *testing.T) {
	dir := t.TempDir()
	certDir := t.TempDir()
	certFile := writeTestCertificate(t, certDir, "server.pem", fixedNow().Add(10*24*time.Hour))
	backupDir := t.TempDir()
	backupFile := filepath.Join(backupDir, "tcgp-backup-20261224.tar")
	if err := os.WriteFile(backupFile, []byte("backup-placeholder"), 0o600); err != nil {
		t.Fatalf("write backup marker: %v", err)
	}
	if err := os.Chtimes(backupFile, fixedNow().Add(-2*time.Hour), fixedNow().Add(-2*time.Hour)); err != nil {
		t.Fatalf("set backup mtime: %v", err)
	}
	audit := &memoryAudit{}
	reconciledAt := fixedNow().Add(-time.Minute)
	service, err := NewService(Options{
		TenantID: "tenant-1", RegionID: "region-1", ReportDir: dir,
		CertTargets: []CertificateTarget{{Label: "server", CertFile: certFile}},
		CertWarning: 30 * 24 * time.Hour,
		DiskPaths:   []string{"/"},
		CollectDisks: func(paths []string) []DiskUsage {
			return []DiskUsage{{Path: "/", UsedBytes: 50, TotalBytes: 100, UsageRatio: 0.5}}
		},
		BacklogProvider: func(context.Context) (Backlog, error) {
			return Backlog{OutboxPending: 2, IngestDeadLetters: 1}, nil
		},
		BacklogWarnThreshold: 100, BacklogFailThreshold: 1000,
		ReconcileProvider: func() (ReconcileSnapshot, bool) {
			return ReconcileSnapshot{State: "ONLINE", InSync: true, ReconciledAt: &reconciledAt}, true
		},
		BackupDir: backupDir, BackupMaxAge: 36 * time.Hour,
		Audit: audit, Now: fixedNow,
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	report, err := service.Generate(context.Background(), fixedNow())
	if err != nil {
		t.Fatalf("generate report: %v", err)
	}
	if report.Date != "2026-12-24" || report.Overall != StatusWarn || len(report.Checks) != 5 {
		t.Fatalf("report=%+v", report)
	}
	statusByName := map[string]Status{}
	for _, check := range report.Checks {
		statusByName[check.Name] = check.Status
	}
	if statusByName[CheckCertificate] != StatusWarn || statusByName[CheckDisk] != StatusPass ||
		statusByName[CheckBacklog] != StatusPass || statusByName[CheckReconcile] != StatusPass ||
		statusByName[CheckBackup] != StatusPass {
		t.Fatalf("check statuses=%v", statusByName)
	}
	if _, err := os.Stat(filepath.Join(dir, "inspection-2026-12-24.json")); err != nil {
		t.Fatalf("dated report missing: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "latest.json"))
	if err != nil {
		t.Fatalf("latest report missing: %v", err)
	}
	var latest Report
	if err := json.Unmarshal(raw, &latest); err != nil || latest.ReportID != report.ReportID {
		t.Fatalf("latest report=%+v err=%v", latest, err)
	}
	if len(audit.entries) != 1 || audit.entries[0].Action != "inspection.report.generated" ||
		audit.entries[0].Resource != "inspection:2026-12-24" {
		t.Fatalf("audit entries=%+v", audit.entries)
	}

	// 同日再次调度幂等：不重复生成/审计。
	existing, generated, err := service.RunIfDue(context.Background(), fixedNow().Add(2*time.Hour))
	if err != nil || generated || existing.ReportID != report.ReportID || len(audit.entries) != 1 {
		t.Fatalf("same-day run generated=%t report=%s audit=%d err=%v",
			generated, existing.ReportID, len(audit.entries), err)
	}
	nextDay, generated, err := service.RunIfDue(context.Background(), fixedNow().Add(24*time.Hour))
	if err != nil || !generated || nextDay.Date != "2026-12-25" || len(audit.entries) != 2 {
		t.Fatalf("next-day run generated=%t date=%s audit=%d err=%v",
			generated, nextDay.Date, len(audit.entries), err)
	}
	loaded, err := service.LoadByDate("2026-12-24")
	if err != nil || loaded.ReportID != report.ReportID {
		t.Fatalf("load by date=%+v err=%v", loaded, err)
	}
}

func TestServiceFailsOnCriticalChecksAndHandlesAuditFailure(t *testing.T) {
	dir := t.TempDir()
	certFile := writeTestCertificate(t, t.TempDir(), "expired.pem", fixedNow().Add(-time.Hour))
	service, err := NewService(Options{
		TenantID: "tenant-1", RegionID: "region-1", ReportDir: dir,
		CertTargets: []CertificateTarget{{Label: "expired", CertFile: certFile}},
		DiskPaths:   []string{"/"},
		CollectDisks: func(paths []string) []DiskUsage {
			return []DiskUsage{{Path: "/", UsedBytes: 95, TotalBytes: 100, UsageRatio: 0.95}}
		},
		BacklogProvider: func(context.Context) (Backlog, error) {
			return Backlog{OutboxPending: 1200}, nil
		},
		ReconcileProvider: func() (ReconcileSnapshot, bool) {
			reconciled := fixedNow().Add(-time.Minute)
			return ReconcileSnapshot{State: "OFFLINE", ConsecutiveFailures: 3, ReconciledAt: &reconciled}, true
		},
		BackupDir: filepath.Join(t.TempDir(), "missing-backup-dir"),
		Now:       fixedNow,
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	report, err := service.Generate(context.Background(), fixedNow())
	if err != nil {
		t.Fatalf("generate report: %v", err)
	}
	if report.Overall != StatusFail {
		t.Fatalf("overall=%s, want FAIL", report.Overall)
	}
	for _, check := range report.Checks {
		if check.Status != StatusFail {
			t.Fatalf("check %s status=%s, want FAIL", check.Name, check.Status)
		}
	}
}

func TestServiceMarksUnconfiguredChecksSkipped(t *testing.T) {
	service, err := NewService(Options{
		TenantID: "tenant-1", RegionID: "region-1", ReportDir: t.TempDir(), Now: fixedNow,
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	report, err := service.Generate(context.Background(), fixedNow())
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if report.Overall != StatusPass {
		t.Fatalf("overall=%s, want PASS when all checks skipped", report.Overall)
	}
	for _, check := range report.Checks {
		if check.Status != StatusSkipped {
			t.Fatalf("check %s status=%s, want SKIPPED", check.Name, check.Status)
		}
	}
	auditErr := &memoryAudit{err: errors.New("audit unavailable")}
	failing, err := NewService(Options{
		TenantID: "tenant-1", RegionID: "region-1", ReportDir: t.TempDir(),
		Audit: auditErr, Now: fixedNow,
	})
	if err != nil {
		t.Fatalf("new failing service: %v", err)
	}
	if _, err := failing.Generate(context.Background(), fixedNow()); err == nil {
		t.Fatal("audit failure must abort report generation")
	}
	if _, err := failing.Latest(); !errors.Is(err, ErrReportNotFound) {
		t.Fatalf("report must not be persisted when audit fails: %v", err)
	}
}

func TestHandlerEndpointsAndAuthorization(t *testing.T) {
	service, err := NewService(Options{
		TenantID: "tenant-1", RegionID: "region-1", ReportDir: t.TempDir(), Now: fixedNow,
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	handler := NewHandler(service)

	do := func(method, path, tenant, region, roles string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, nil)
		if tenant != "" {
			request.Header.Set(headerTenant, tenant)
		}
		if region != "" {
			request.Header.Set(headerRegion, region)
		}
		if roles != "" {
			request.Header.Set(headerRoles, roles)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}

	if recorder := do(http.MethodGet, "/api/v1/inspections/latest", "", "", "VIEWER"); recorder.Code != http.StatusForbidden {
		t.Fatalf("missing scope status=%d", recorder.Code)
	}
	if recorder := do(http.MethodGet, "/api/v1/inspections/latest", "tenant-1", "region-1", "VIEWER"); recorder.Code != http.StatusNotFound {
		t.Fatalf("missing report status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := do(http.MethodPost, "/api/v1/inspections:run", "tenant-1", "region-1", "VIEWER"); recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer run status=%d", recorder.Code)
	}
	run := do(http.MethodPost, "/api/v1/inspections:run", "tenant-1", "region-1", "OPERATOR")
	if run.Code != http.StatusOK || run.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("run status=%d headers=%v body=%s", run.Code, run.Header(), run.Body.String())
	}
	var report Report
	if err := json.Unmarshal(run.Body.Bytes(), &report); err != nil || report.Date != "2026-12-24" {
		t.Fatalf("run report=%+v err=%v", report, err)
	}
	if recorder := do(http.MethodGet, "/api/v1/inspections/latest", "tenant-1", "region-1", "VIEWER"); recorder.Code != http.StatusOK {
		t.Fatalf("latest status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := do(http.MethodGet, "/api/v1/inspections/2026-12-24", "tenant-1", "region-1", "VIEWER"); recorder.Code != http.StatusOK {
		t.Fatalf("by-date status=%d", recorder.Code)
	}
	if recorder := do(http.MethodGet, "/api/v1/inspections/bad-date", "tenant-1", "region-1", "VIEWER"); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad date status=%d", recorder.Code)
	}
}
