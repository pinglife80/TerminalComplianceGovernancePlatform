// Command dataplane 启动区域数据面的最小骨架：健康检查、采集接入与优雅退出。
// M1 起在此逐步接入采集、标准化与检测链路。
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/admission"
	"github.com/tcgp/data-plane/internal/alerting"
	"github.com/tcgp/data-plane/internal/auditarchive"
	"github.com/tcgp/data-plane/internal/autonomy"
	"github.com/tcgp/data-plane/internal/config"
	"github.com/tcgp/data-plane/internal/detection"
	"github.com/tcgp/data-plane/internal/enforcement"
	"github.com/tcgp/data-plane/internal/falsepositive"
	"github.com/tcgp/data-plane/internal/federation"
	"github.com/tcgp/data-plane/internal/health"
	"github.com/tcgp/data-plane/internal/hmacrebuild"
	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/httppull"
	"github.com/tcgp/data-plane/internal/ingest/syslog"
	"github.com/tcgp/data-plane/internal/journey"
	"github.com/tcgp/data-plane/internal/l3"
	"github.com/tcgp/data-plane/internal/lists"
	"github.com/tcgp/data-plane/internal/metrics"
	"github.com/tcgp/data-plane/internal/normalize"
	"github.com/tcgp/data-plane/internal/observability"
	"github.com/tcgp/data-plane/internal/pipeline"
	"github.com/tcgp/data-plane/internal/query"
	"github.com/tcgp/data-plane/internal/regionaudit"
	"github.com/tcgp/data-plane/internal/reporting"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "rebuild-hmac":
			if err := runHMACRebuild(os.Args[2:]); err != nil {
				log.Fatalf("rebuild-hmac: %v", err)
			}
			return
		default:
			log.Fatalf("unknown command %q", os.Args[1])
		}
	}
	cfg := config.Load()
	logger := observability.NewLogger(os.Stdout, "data-plane")
	enforcementStats := enforcement.NewStats()

	var pool *pgxpool.Pool
	if cfg.Delivery.PostgresDSN != "" {
		poolCtx, cancelPool := context.WithTimeout(context.Background(), 10*time.Second)
		var err error
		pool, err = pgxpool.New(poolCtx, cfg.Delivery.PostgresDSN)
		if err == nil {
			err = pool.Ping(poolCtx)
		}
		cancelPool()
		if err != nil {
			log.Fatalf("connect postgres: %v", err)
		}
		defer pool.Close()
	}

	var kms l3.KMS
	var l3Cipher *l3.EnvelopeService
	var deriver *identity.Deriver
	needDetection := cfg.Detection.RulesPath != "" || cfg.Demo.Enabled
	if pool != nil || needDetection {
		var err error
		if pool != nil {
			kms, l3Cipher, err = configureL3(cfg)
		} else {
			kms, _, err = buildL3KMS(cfg, false)
		}
		if err != nil {
			log.Fatalf("configure L3 envelope encryption: %v", err)
		}
		if needDetection {
			deriver, err = buildIdentityDeriver(cfg, kms)
			if err != nil {
				log.Fatalf("configure identity deriver: %v", err)
			}
		}
	}
	processor, detectionStats, detectionRuntime, outboxRelay, closeSink, err := buildProcessor(cfg, pool, l3Cipher, deriver)
	if err != nil {
		log.Fatalf("build ingest pipeline: %v", err)
	}
	if closeSink != nil {
		defer closeSink()
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runtimeErrors := make(chan error, 8)
	var wg sync.WaitGroup
	start := func(name string, run func(context.Context) error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := run(ctx); err != nil && ctx.Err() == nil {
				select {
				case runtimeErrors <- fmt.Errorf("%s: %w", name, err):
				default:
				}
			}
		}()
	}
	var enforcementStore *enforcement.PostgresCommandStore
	alertRuntime, err := buildAlerting(cfg, pool,
		func() *enforcement.PostgresCommandStore { return enforcementStore },
		processor.Stats().Snapshot)
	if err != nil {
		log.Fatalf("build alerting runtime: %v", err)
	}
	var admissionHandler http.Handler
	var admissionAdapter enforcement.Adapter
	if cfg.Admission.Enabled {
		if pool == nil {
			log.Fatal("admission linkage requires POSTGRES_DSN for region audit chain")
		}
		if !isUUID(cfg.Detection.TenantID) || !isUUID(cfg.RegionID) {
			log.Fatal("admission linkage requires UUID DETECTION_TENANT_ID and REGION_ID")
		}
		secret, err := readOptionalSecret(cfg.Admission.RadiusSecret, cfg.Admission.RadiusSecretFile, "ADMISSION_RADIUS_SECRET")
		if err != nil {
			log.Fatalf("configure admission radius secret: %v", err)
		}
		if len(secret) == 0 {
			log.Fatal("admission linkage requires ADMISSION_RADIUS_SECRET or ADMISSION_RADIUS_SECRET_FILE")
		}
		var admissionAlerts admission.AlertSink = &admissionAlertSink{
			tenantID: cfg.Detection.TenantID, regionID: cfg.RegionID,
		}
		if alertRuntime != nil {
			admissionAlerts = &admissionAlertSink{
				service:  alertRuntime.service,
				tenantID: cfg.Detection.TenantID, regionID: cfg.RegionID,
			}
		}
		admissionService, err := admission.NewService(admission.Options{
			Scope: admission.Scope{TenantID: cfg.Detection.TenantID, RegionID: cfg.RegionID},
			Mode:  cfg.Admission.Mode, AuthorizedVLAN: cfg.Admission.AuthorizedVLAN,
			QuarantineVLAN: cfg.Admission.QuarantineVLAN, NASID: cfg.Admission.NASID,
			RadiusSecret: secret, Timeout: cfg.Admission.Timeout, Attempts: cfg.Admission.Attempts,
			Audit: regionaudit.NewWriter(pool), Alerts: admissionAlerts,
			StateStore: admission.NewPostgresStateStore(pool),
		})
		if err != nil {
			log.Fatalf("configure admission linkage: %v", err)
		}
		admissionHandler = admission.NewHandler(admissionService)
		admissionAdapter = admission.NewAdapter(admissionService)
		defer func() {
			if err := admissionService.Close(); err != nil {
				log.Printf("close admission network: %v", err)
			}
		}()
		start("admission-network", admissionService.Run)
		log.Printf("admission linkage enabled mode=%s authorized_vlan=%s quarantine_vlan=%s",
			cfg.Admission.Mode, cfg.Admission.AuthorizedVLAN, cfg.Admission.QuarantineVLAN)
	}
	enforcementRuntime, err := buildEnforcement(cfg, pool, enforcementStats, admissionAdapter)
	if err != nil {
		log.Fatalf("build enforcement runtime: %v", err)
	}
	var approvalHandler http.Handler
	if enforcementRuntime != nil {
		approvalHandler = enforcementRuntime.approvalHandler
		enforcementStore = enforcementRuntime.commandStore
		defer func() {
			if err := enforcementRuntime.consumer.Close(); err != nil {
				log.Printf("close enforcement result consumer: %v", err)
			}
		}()
		start("enforcement-result-consumer", enforcementRuntime.consumer.Run)
		start("enforcement-worker", enforcementRuntime.worker)
		log.Printf("enforcement result consumer enabled topic=%s group=%s adapter=%s single_operator=%t",
			cfg.Delivery.Topic, cfg.Enforcement.ConsumerGroup, cfg.Enforcement.Adapter,
			cfg.Enforcement.SingleOperatorMode)
	}
	if alertRuntime != nil {
		start("alert-worker", alertRuntime.worker)
		log.Printf("alert lifecycle worker enabled interval=%s escalation_high=%s escalation_critical=%s",
			cfg.Alerting.WorkerInterval, cfg.Alerting.EscalateHigh, cfg.Alerting.EscalateCritical)
	}
	var auditArchiveHandler *auditarchive.Handler
	if cfg.AuditArchive.Enabled {
		if pool == nil {
			log.Fatal("audit archive requires POSTGRES_DSN for region audit chain")
		}
		wormStore, err := auditarchive.NewFileWORMStore(cfg.AuditArchive.WORMStoreDir)
		if err != nil {
			log.Fatalf("configure audit archive WORM store: %v", err)
		}
		buffer, err := auditarchive.NewFailureBuffer(
			cfg.AuditArchive.MaxPending, filepath.Join(cfg.AuditArchive.StateDir, "pending.json"))
		if err != nil {
			log.Fatalf("configure audit archive failure buffer: %v", err)
		}
		var archiveAlerts auditarchive.AlertSink = &auditArchiveAlertSink{}
		if alertRuntime != nil {
			archiveAlerts = &auditArchiveAlertSink{
				service:  alertRuntime.service,
				tenantID: cfg.Detection.TenantID,
				regionID: cfg.RegionID,
			}
		}
		var anchorReporter auditarchive.AnchorReporter
		if strings.TrimSpace(cfg.AuditArchive.ControlPlaneURL) != "" {
			anchorReporter = auditarchive.NewHTTPAnchorReporter(
				cfg.AuditArchive.ControlPlaneURL, cfg.Detection.TenantID, cfg.RegionID)
		}
		archiveService, err := auditarchive.NewService(auditarchive.Config{
			TenantID:              cfg.Detection.TenantID,
			RegionID:              cfg.RegionID,
			HotRetentionDays:      cfg.AuditArchive.HotRetentionDays,
			ArchiveRetentionYears: cfg.AuditArchive.ArchiveRetentionYears,
			MaxBatch:              cfg.AuditArchive.MaxBatch,
			MaxPending:            cfg.AuditArchive.MaxPending,
			WORMStore:             wormStore,
			Repository:            auditarchive.NewPostgresRepository(pool),
			Alerts:                archiveAlerts,
			Reporter:              anchorReporter,
			Buffer:                buffer,
		})
		if err != nil {
			log.Fatalf("configure audit archive service: %v", err)
		}
		auditArchiveHandler = auditarchive.NewHandler(archiveService)
		start("audit-archive", func(ctx context.Context) error {
			archiveService.Run(ctx, cfg.AuditArchive.ScheduleInterval,
				func(result auditarchive.RunResult) {
					anchored := false
					if result.Anchor != nil {
						anchored = true
					}
					log.Printf("audit archive run archived=%d anchored=%t pending=%d dropped=%d",
						len(result.Archived), anchored, result.Pending, result.Dropped)
				},
				func(err error) {
					log.Printf("audit archive error: %v", err)
				})
			return nil
		})
		log.Printf("audit archive enabled wormDir=%s stateDir=%s hotDays=%d retentionYears=%d interval=%s",
			cfg.AuditArchive.WORMStoreDir, cfg.AuditArchive.StateDir,
			cfg.AuditArchive.HotRetentionDays, cfg.AuditArchive.ArchiveRetentionYears,
			cfg.AuditArchive.ScheduleInterval)
	}
	if err := startSources(cfg, processor, processor.Stats(), start); err != nil {
		log.Fatalf("configure ingest sources: %v", err)
	}
	if outboxRelay != nil {
		start("detection-outbox-relay", outboxRelay.Run)
		log.Printf("detection outbox relay enabled topic=%s", cfg.Delivery.Topic)
	}

	mux := http.NewServeMux()
	mux.Handle("/api/v1/health", health.NewHandler(cfg.RegionID, cfg.Version))
	mux.Handle("/api/v1/ingest/stats", ingest.NewStatsHandler(processor.Stats(), processor.DeadLetters()))
	mux.Handle("/api/v1/enforcement/stats", enforcement.NewStatsHandler(enforcementStats))
	mux.Handle("/api/v1/metrics", metrics.NewHandler(processor.Stats(), detectionStats, enforcementStats))
	mux.Handle("/metrics", metrics.NewPrometheusHandler(processor.Stats(), detectionStats, enforcementStats))
	if detectionStats != nil {
		mux.Handle("/api/v1/detection/stats", detection.NewStatsHandler(detectionStats))
	}
	if pool != nil {
		store := query.NewPostgresStore(pool, l3Cipher)
		mux.Handle("GET /api/v1/devices", query.NewDevicesHandler(store))
		mux.Handle("GET /api/v1/devices/{deviceIdHash}/sensitive", query.NewDeviceSensitiveHandler(store))
		mux.Handle("GET /api/v1/compliance-results", query.NewComplianceResultsHandler(store))
		mux.Handle("GET /api/v1/compliance-results/{resultId}", query.NewComplianceResultHandler(store))
		mux.Handle("GET /api/v1/actions", query.NewActionsHandler(store))
		if approvalHandler != nil {
			mux.Handle("POST /api/v1/actions/", approvalHandler)
		}
		mux.Handle("GET /api/v1/events", query.NewEventsHandler(store))
		mux.Handle("GET /api/v1/audit-records", query.NewAuditRecordsHandler(store))
		mux.Handle("GET /api/v1/audit-records:verify", query.NewAuditVerifyHandler(store))
		mux.Handle("POST /api/v1/federation/query", federation.NewQueryHandler(federation.NewPostgresStore(pool)))
		mux.Handle("GET /api/v1/reports/compliance", reporting.NewHandler(reporting.NewPostgresStore(pool)))
		log.Print("read-only query endpoints enabled: devices, device-sensitive, events, compliance-results, actions, audit-records, audit-records:verify, federation, reports/compliance")
	}
	if alertRuntime != nil {
		mux.Handle("GET /api/v1/alerts", alerting.NewListHandler(alertRuntime.service))
		mux.Handle("GET /api/v1/alerts/{alertId}", alerting.NewDetailHandler(alertRuntime.service))
		mux.Handle("POST /api/v1/alerts/", alerting.NewTransitionHandler(alertRuntime.service))
	}
	if auditArchiveHandler != nil {
		mux.Handle("GET /api/v1/audit-archives", auditArchiveHandler)
		mux.Handle("POST /api/v1/audit-archives:run", auditArchiveHandler)
		mux.Handle("GET /api/v1/audit-archives:verify", auditArchiveHandler)
		mux.Handle("POST /api/v1/audit-archives:delete", auditArchiveHandler)
		mux.Handle("GET /api/v1/audit-deletion-proofs", auditArchiveHandler)
		mux.Handle("GET /api/v1/audit-anchors", auditArchiveHandler)
		log.Print("audit archive endpoints enabled: audit-archives, audit-archives:run, audit-archives:verify, audit-archives:delete, audit-deletion-proofs, audit-anchors")
	}
	if admissionHandler != nil {
		mux.Handle("/api/v1/admission/", admissionHandler)
		log.Print("admission linkage endpoints enabled: status, events, sessions, restore")
	}
	if cfg.Demo.Enabled {
		if cfg.Detection.RulesPath == "" || cfg.Detection.IdentityPepper == "" {
			log.Fatal("demo mode requires DETECTION_RULES_PATH and DETECTION_IDENTITY_PEPPER")
		}
		journeyOptions := journey.Options{
			TenantID:        cfg.Detection.TenantID,
			RegionID:        cfg.RegionID,
			RulesPath:       cfg.Detection.RulesPath,
			Deriver:         deriver,
			ControlPlaneURL: cfg.Demo.ControlPlaneURL,
			MaxAttempts:     3,
			BaseBackoff:     time.Millisecond,
			Stats:           enforcementStats,
			Runtime:         detectionRuntime,
		}
		if pool != nil {
			persister, err := journey.NewPostgresPersister(pool, deriver, l3Cipher)
			if err != nil {
				log.Fatalf("demo journey persister: %v", err)
			}
			journeyOptions.Persister = persister
		}
		mux.Handle("/api/v1/demo/journey", journey.NewHandler(journeyOptions))
		log.Printf("demo journey endpoint enabled, control-plane=%s", cfg.Demo.ControlPlaneURL)
	}
	if cfg.Autonomy.Enabled {
		if pool == nil {
			log.Fatal("autonomy requires POSTGRES_DSN for region audit chain")
		}
		actualPath := strings.TrimSpace(cfg.Autonomy.ActualSnapshotPath)
		if actualPath == "" {
			actualPath = filepath.Join(cfg.Autonomy.SnapshotDir, "actual.json")
		}
		reconciler, err := autonomy.NewReconciler(autonomy.Config{
			TenantID: cfg.Detection.TenantID,
			RegionID: cfg.RegionID,
			Desired:  autonomy.NewControlPlaneDesiredSource(cfg.Autonomy.ControlPlaneURL, cfg.Detection.TenantID, cfg.RegionID),
			Actual:   autonomy.NewFileActualSource(actualPath),
			Cache:    autonomy.FileSnapshotStore{Dir: cfg.Autonomy.SnapshotDir},
			State:    autonomy.FileStateStore{Dir: cfg.Autonomy.SnapshotDir},
			Alerts:   logAlertSink{},
		})
		if err != nil {
			log.Fatalf("configure autonomy reconciler: %v", err)
		}
		offlineBuffer, err := autonomy.NewFileOfflineBuffer(
			filepath.Join(cfg.Autonomy.SnapshotDir, "offline-buffer.json"))
		if err != nil {
			log.Fatalf("configure autonomy offline buffer: %v", err)
		}
		mux.Handle("/api/v1/autonomy/", autonomy.NewHandler(
			reconciler,
			offlineBuffer,
			&autonomyAuditSink{writer: regionaudit.NewWriter(pool)},
		))
		start("autonomy-reconcile", func(ctx context.Context) error {
			reconciler.Run(ctx, cfg.Autonomy.ReconcileInterval,
				func(report autonomy.Report) {
					log.Printf("autonomy reconcile state=%s tenant=%s region=%s desired=%d actual=%d diffs=%d failures=%d",
						report.State, report.TenantID, report.RegionID,
						report.DesiredVersion, report.ActualVersion, len(report.Diffs), report.ConsecutiveFailures)
				},
				func(err error) {
					log.Printf("autonomy reconcile error: %v", err)
				})
			return nil
		})
		log.Printf("autonomy reconciliation enabled interval=%s snapshotDir=%s",
			cfg.Autonomy.ReconcileInterval, cfg.Autonomy.SnapshotDir)
	}
	var listService *lists.Service
	if cfg.Lists.Enabled {
		if kms == nil {
			log.Fatal("lists requires KMS configuration")
		}
		regionKeyID := strings.TrimSpace(cfg.Lists.RegionKeyID)
		regionKeyIDs, err := lists.ParseRegionKeyIDs(cfg.Lists.RegionKeyIDs)
		if err != nil {
			log.Fatalf("configure lists region key mapping: %v", err)
		}
		if regionKeyID != "" && len(regionKeyIDs) > 0 {
			log.Fatal("LISTS_REGION_KEY_ID 与 LISTS_REGION_KEY_IDS 不能同时配置")
		}
		var listStore lists.Store = lists.NewMemoryStore()
		var listAudit lists.AuditLogger
		storeMode := "in-memory development store"
		if pool != nil {
			listStore = lists.NewPostgresStore(pool)
			listAudit = lists.NewPostgresAuditLog(pool)
			storeMode = "PostgreSQL store + region audit chain"
		}
		listService, err = lists.NewService(listStore, kms, lists.Options{
			RegionKeyID: lists.RegionKeyResolver(regionKeyID, regionKeyIDs),
			Audit:       listAudit,
		})
		if err != nil {
			log.Fatalf("configure lists service: %v", err)
		}
		listHandler := lists.NewHandler(listService)
		mux.Handle("/api/v1/lists", listHandler)
		mux.Handle("/api/v1/lists/", listHandler)
		log.Printf("lists endpoints enabled (%s; V12/V15 migrations)", storeMode)
	}
	if pool != nil {
		var fpUnblocker falsepositive.ListUnblocker
		if listService != nil {
			fpUnblocker = &listUnblockAdapter{service: listService}
		}
		fpService, err := falsepositive.NewService(falsepositive.NewPostgresStore(pool), falsepositive.Options{
			Audit:     falsepositive.NewPostgresAuditSink(pool),
			Unblocker: fpUnblocker,
		})
		if err != nil {
			log.Fatalf("configure false positive service: %v", err)
		}
		fpHandler := falsepositive.NewHandler(fpService)
		mux.Handle("/api/v1/false-positives", fpHandler)
		mux.Handle("/api/v1/false-positive-samples", fpHandler)
		mux.Handle("/api/v1/improvement-items", fpHandler)
		log.Print("false positive review endpoints enabled: false-positives, false-positive-samples, improvement-items (V17 migration)")
	}
	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           observability.Middleware(logger, mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		log.Printf("data-plane listening on %s region=%s", cfg.Addr, cfg.RegionID)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			select {
			case runtimeErrors <- fmt.Errorf("http server: %w", err):
			default:
			}
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	select {
	case sig := <-stop:
		log.Printf("received %s, shutting down", sig)
	case err := <-runtimeErrors:
		log.Printf("runtime error: %v", err)
	}

	cancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
	wg.Wait()
	log.Print("data-plane stopped")
}

// buildL3KMS 按 L3_KMS_PROVIDER 构造 KMS；生产只允许 vault，
// 任何配置缺失或 provider 不支持都必须 fail-closed，禁止静默回落到 fake KMS。
func buildL3KMS(cfg config.Config, requireEnvelope bool) (l3.KMS, string, error) {
	l3Config := cfg.L3
	provider := strings.ToLower(strings.TrimSpace(l3Config.Provider))
	if provider == "" {
		provider = "fake"
	}
	switch provider {
	case "fake":
		keyID := strings.TrimSpace(l3Config.KeyID)
		if keyID == "" {
			keyID = strings.TrimSpace(l3Config.FakeKMSKeyID)
		}
		keys := map[string][]byte{}
		if keyID != "" || l3Config.FakeKMSKEK != "" {
			if keyID == "" {
				return nil, "", errors.New("L3_FAKE_KMS_KEY_ID is required when L3_KMS_PROVIDER=fake")
			}
			keys[keyID] = []byte(l3Config.FakeKMSKEK)
		} else if requireEnvelope {
			return nil, "", errors.New("L3_FAKE_KMS_KEY_ID is required when L3_KMS_PROVIDER=fake")
		}
		tenantKeyID := strings.TrimSpace(l3Config.HMACTenantKeyID)
		if tenantKeyID == "" {
			tenantKeyID = "tenant-hmac"
		}
		hmacKeys := map[string][]byte{}
		if cfg.Detection.HMACKey != "" {
			hmacKeys[tenantKeyID] = []byte(cfg.Detection.HMACKey)
		} else if cfg.Detection.RulesPath != "" || cfg.Demo.Enabled {
			return nil, "", errors.New("DETECTION_HMAC_KEY is required as local fake tenant master key (local/test only)")
		}
		fake, err := l3.NewLocalFakeKMSWithHMACKeys(keys, hmacKeys)
		if err != nil {
			return nil, "", fmt.Errorf("configure local fake KMS (local/test only): %w", err)
		}
		return fake, keyID, nil
	case "vault":
		keyID := strings.TrimSpace(l3Config.KeyID)
		if keyID == "" {
			return nil, "", errors.New("L3_KMS_KEY_ID is required when L3_KMS_PROVIDER=vault")
		}
		vault, err := l3.NewVaultKMS(l3.VaultOptions{
			Addr:           l3Config.Vault.Addr,
			Token:          l3Config.Vault.Token,
			TokenFile:      l3Config.Vault.TokenFile,
			Namespace:      l3Config.Vault.Namespace,
			TransitMount:   l3Config.Vault.TransitMount,
			KeyPrefix:      l3Config.Vault.KeyPrefix,
			CAFile:         l3Config.Vault.CAFile,
			ClientCertFile: l3Config.Vault.ClientCertFile,
			ClientKeyFile:  l3Config.Vault.ClientKeyFile,
			Timeout:        l3Config.Vault.Timeout,
		})
		if err != nil {
			return nil, "", fmt.Errorf("configure Vault KMS: %w", err)
		}
		return vault, keyID, nil
	default:
		return nil, "", fmt.Errorf("unsupported L3_KMS_PROVIDER %q (supported: fake, vault)", l3Config.Provider)
	}
}

// configureL3 构造 KMS 与区域信封加密服务；信封 key 与 HMAC 盐使用同一 KMS provider。
func configureL3(cfg config.Config) (l3.KMS, *l3.EnvelopeService, error) {
	kms, keyID, err := buildL3KMS(cfg, true)
	if err != nil {
		return nil, nil, err
	}
	service, err := l3.NewEnvelopeService(kms, keyID, []byte(cfg.L3.LegacyDecryptionKey))
	if err != nil {
		return nil, nil, err
	}
	return kms, service, nil
}

// buildIdentityDeriver 构造基于 KMS 派生 HMAC 盐的身份派生器，并在启动时预取盐做 fail-closed 校验。
func buildIdentityDeriver(cfg config.Config, kms l3.KMS) (*identity.Deriver, error) {
	if kms == nil {
		return nil, errors.New("KMS is required to derive HMAC salt")
	}
	tenantKeyID := strings.TrimSpace(cfg.L3.HMACTenantKeyID)
	if tenantKeyID == "" {
		tenantKeyID = "tenant-hmac"
	}
	saltSource, err := l3.NewRotatingKMSHMACSaltSource(kms, map[string]l3.TenantSaltConfig{
		cfg.Detection.TenantID: {
			ActiveKeyID:     tenantKeyID,
			PreviousKeyID:   cfg.L3.HMACPreviousTenantKeyID,
			PreviousVersion: cfg.L3.HMACPreviousKeyVersion,
		},
	})
	if err != nil {
		return nil, err
	}
	deriver, err := identity.NewDeriver([]byte(cfg.Detection.IdentityPepper), saltSource)
	if err != nil {
		return nil, fmt.Errorf("identity pepper: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := deriver.Prepare(ctx, cfg.Detection.TenantID, cfg.RegionID); err != nil {
		return nil, fmt.Errorf("prepare HMAC salt: %w", err)
	}
	return deriver, nil
}

// runHMACRebuild 在 HMAC 盐轮换双写窗口内重建区域索引；
// 复用数据面镜像与配置，独立于常驻服务进程运行。
func runHMACRebuild(args []string) error {
	flags := flag.NewFlagSet("rebuild-hmac", flag.ContinueOnError)
	batchSize := flags.Int("batch-size", 200, "每批扫描行数")
	pause := flags.Duration("pause", 0, "批间暂停（限流）")
	dryRun := flags.Bool("dry-run", false, "仅校验并统计，不写回数据库")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	cfg := config.Load()
	if strings.TrimSpace(cfg.Delivery.PostgresDSN) == "" {
		return errors.New("POSTGRES_DSN is required for rebuild-hmac")
	}
	if !isUUID(strings.TrimSpace(cfg.Detection.TenantID)) || !isUUID(strings.TrimSpace(cfg.RegionID)) {
		return errors.New("DETECTION_TENANT_ID and REGION_ID must be UUIDs for rebuild-hmac")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	poolCtx, cancelPool := context.WithTimeout(ctx, 10*time.Second)
	pool, err := pgxpool.New(poolCtx, cfg.Delivery.PostgresDSN)
	if err == nil {
		err = pool.Ping(poolCtx)
	}
	cancelPool()
	if err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}
	defer pool.Close()
	kms, l3Cipher, err := configureL3(cfg)
	if err != nil {
		return fmt.Errorf("configure L3 envelope encryption: %w", err)
	}
	deriver, err := buildIdentityDeriver(cfg, kms)
	if err != nil {
		return fmt.Errorf("configure identity deriver: %w", err)
	}
	if !deriver.RotationActive() {
		return errors.New("HMAC salt rotation window is not active: set L3_HMAC_PREVIOUS_TENANT_KEY_ID or L3_HMAC_PREVIOUS_KEY_VERSION")
	}
	summary, err := hmacrebuild.Run(ctx, pool, l3Cipher, deriver, cfg.Detection.TenantID, cfg.RegionID,
		hmacrebuild.Options{BatchSize: *batchSize, Pause: *pause, DryRun: *dryRun, Logger: log.Default()})
	if err != nil {
		return err
	}
	log.Printf("rebuild-hmac summary: mappings=%d unmapped=%d devices=%+v identity_history=%+v "+
		"event_record=%+v compliance_result=%+v action=%+v action_dead_letter=%+v action_alert=%+v alert=%+v",
		summary.Mappings, summary.Unmapped, summary.Device, summary.IdentityHistory,
		summary.EventRecord, summary.Compliance, summary.Action, summary.ActionDeadLetter,
		summary.ActionAlert, summary.Alert)
	if summary.Unmapped > 0 {
		return fmt.Errorf("%d row(s) could not map to active HMAC index; keep previous salt configured until resolved",
			summary.Unmapped)
	}
	return ctx.Err()
}

type starter func(name string, run func(context.Context) error)

func startSources(cfg config.Config, handler ingest.Handler, stats *ingest.Stats, start starter) error {
	var syslogTLSConfig *tls.Config
	if cfg.Ingest.SyslogTLSAddr == "" &&
		(cfg.Ingest.SyslogTLSCertFile != "" || cfg.Ingest.SyslogTLSKeyFile != "" || cfg.Ingest.SyslogTLSClientCAFile != "") {
		return fmt.Errorf("INGEST_SYSLOG_TLS_ADDR is required when syslog TLS files are configured")
	}
	if cfg.Ingest.SyslogTLSAddr != "" {
		tlsConfig, err := syslog.NewTLSConfig(
			cfg.Ingest.SyslogTLSCertFile,
			cfg.Ingest.SyslogTLSKeyFile,
			cfg.Ingest.SyslogTLSClientCAFile,
		)
		if err != nil {
			return err
		}
		syslogTLSConfig = tlsConfig
	}

	var pullSource *httppull.Source
	if cfg.Ingest.PullURL == "" &&
		(cfg.Ingest.PullCAFile != "" || cfg.Ingest.PullClientCertFile != "" || cfg.Ingest.PullClientKeyFile != "") {
		return fmt.Errorf("INGEST_PULL_URL is required when pull TLS files are configured")
	}
	if cfg.Ingest.PullURL != "" {
		client, err := httppull.NewClientWithTLS(cfg.Ingest.HTTPTimeout, httppull.TLSOptions{
			CAFile:         cfg.Ingest.PullCAFile,
			ClientCertFile: cfg.Ingest.PullClientCertFile,
			ClientKeyFile:  cfg.Ingest.PullClientKeyFile,
		})
		if err != nil {
			return err
		}
		if (cfg.Ingest.PullCAFile != "" || cfg.Ingest.PullClientCertFile != "" || cfg.Ingest.PullClientKeyFile != "") &&
			!strings.HasPrefix(strings.ToLower(cfg.Ingest.PullURL), "https://") {
			return fmt.Errorf("INGEST_PULL_URL must use https when pull TLS files are configured")
		}
		pullSource = &httppull.Source{
			ID:         cfg.Ingest.PullSourceID,
			URL:        cfg.Ingest.PullURL,
			Interval:   cfg.Ingest.PullInterval,
			Client:     client,
			RequireTLS: cfg.Ingest.PullRequireTLS,
			Handler:    handler,
			OnError:    func(err error) { log.Printf("http pull failed: %v", err) },
		}
		if err := pullSource.Validate(); err != nil {
			return err
		}
	}

	started := 0
	if cfg.Ingest.SyslogUDPAddr != "" {
		server := &syslog.UDPServer{
			Addr:     cfg.Ingest.SyslogUDPAddr,
			SourceID: cfg.Ingest.SyslogSourceID,
			Handler:  handler,
			Logger:   log.Default(),
			Stats:    stats,
			Alerts:   ingest.NewLogAlerter(log.Default()),
		}
		start("syslog-udp", server.ListenAndServe)
		log.Printf("syslog udp listener on %s", cfg.Ingest.SyslogUDPAddr)
		started++
	}
	if cfg.Ingest.SyslogTCPAddr != "" {
		server := &syslog.TCPServer{
			Addr:     cfg.Ingest.SyslogTCPAddr,
			SourceID: cfg.Ingest.SyslogSourceID,
			Handler:  handler,
			Logger:   log.Default(),
		}
		start("syslog-tcp", server.ListenAndServe)
		log.Printf("syslog tcp listener on %s", cfg.Ingest.SyslogTCPAddr)
		started++
	}
	if cfg.Ingest.SyslogTLSAddr != "" {
		server := &syslog.TLSServer{
			Addr:      cfg.Ingest.SyslogTLSAddr,
			SourceID:  cfg.Ingest.SyslogSourceID,
			Handler:   handler,
			TLSConfig: syslogTLSConfig,
			Logger:    log.Default(),
		}
		start("syslog-tls", server.ListenAndServe)
		log.Printf("syslog tls listener on %s", cfg.Ingest.SyslogTLSAddr)
		started++
	}
	if pullSource != nil {
		start("http-pull", pullSource.Run)
		log.Printf("http pull source %s -> %s", pullSource.ID, pullSource.URL)
		started++
	}
	if started == 0 {
		log.Print("no ingest source configured; only health and stats endpoints are active")
	}
	return nil
}

type enforcementRuntime struct {
	consumer        *enforcement.KafkaResultConsumer
	commandStore    *enforcement.PostgresCommandStore
	approvalHandler http.Handler
	worker          func(context.Context) error
}

func buildEnforcement(cfg config.Config, pool *pgxpool.Pool, stats *enforcement.Stats, admissionAdapter enforcement.Adapter) (*enforcementRuntime, error) {
	if !cfg.Enforcement.Enabled || pool == nil || cfg.Delivery.KafkaBrokers == "" || cfg.Detection.RulesPath == "" {
		return nil, nil
	}
	if cfg.Enforcement.RequiredApprovers != 1 && cfg.Enforcement.RequiredApprovers != 2 {
		return nil, fmt.Errorf("ENFORCEMENT_APPROVAL_REQUIRED_APPROVERS must be 1 or 2, got %d", cfg.Enforcement.RequiredApprovers)
	}
	var adapter enforcement.Adapter
	switch cfg.Enforcement.Adapter {
	case "simulator":
		simulator := enforcement.NewSimulator(
			enforcement.WithReadbackMismatch(cfg.Enforcement.SimulatorReadbackDrift))
		fault := enforcement.FaultKind(strings.ToUpper(cfg.Enforcement.SimulatorFault))
		switch fault {
		case enforcement.FaultNone, enforcement.FaultTimeout, enforcement.FaultAuthFailed, enforcement.FaultCommandRejected:
		default:
			return nil, fmt.Errorf("unsupported ENFORCEMENT_SIMULATOR_FAULT %q", cfg.Enforcement.SimulatorFault)
		}
		if fault != enforcement.FaultNone {
			simulator.InjectFault(cfg.Enforcement.SimulatorFaultDevice, fault, cfg.Enforcement.SimulatorFaultTimes)
		}
		adapter = simulator
	case "admission":
		if admissionAdapter == nil {
			return nil, errors.New("ENFORCEMENT_ADAPTER=admission requires ADMISSION_ENABLED=true")
		}
		adapter = admissionAdapter
	default:
		return nil, fmt.Errorf("unsupported ENFORCEMENT_ADAPTER %q (supported: simulator, admission)", cfg.Enforcement.Adapter)
	}
	commandStore := enforcement.NewPostgresCommandStore(pool)
	orchestrator := enforcement.NewOrchestrator(adapter,
		enforcement.WithPersistentCommandStore(commandStore),
		enforcement.WithMaxAttempts(cfg.Enforcement.MaxAttempts),
		enforcement.WithBaseBackoff(cfg.Enforcement.Backoff),
		enforcement.WithCommandLease(cfg.Enforcement.CommandLease),
		enforcement.WithStats(stats))
	scope := enforcement.CommandScope{TenantID: cfg.Detection.TenantID, RegionID: cfg.RegionID}
	recoveryCtx, cancelRecovery := context.WithTimeout(context.Background(), 30*time.Second)
	recovered, recoveryErr := orchestrator.RecoverPendingInScope(recoveryCtx, scope)
	cancelRecovery()
	if len(recovered) > 0 {
		log.Printf("recovered %d persistent enforcement commands", len(recovered))
	}
	if recoveryErr != nil {
		log.Printf("enforcement startup recovery completed with errors: %v", recoveryErr)
	}
	policy := enforcement.ApprovalPolicy{
		ApprovalTTL:        cfg.Enforcement.ApprovalTTL,
		EffectiveWindow:    cfg.Enforcement.EffectiveWindow,
		RequiredApprovers:  cfg.Enforcement.RequiredApprovers,
		SingleOperatorMode: cfg.Enforcement.SingleOperatorMode,
	}
	auditWriter := enforcement.NewPostgresAuditWriter(pool)
	approvals := enforcement.NewApprovalService(commandStore, orchestrator, auditWriter, policy, nil)
	processor := enforcement.NewResultProcessor(orchestrator, scope, enforcement.ResultProcessorOptions{
		BlockTarget:   cfg.Enforcement.BlockTarget,
		Audit:         auditWriter,
		ApprovalAudit: auditWriter,
		Policy:        policy,
	})
	worker := func(ctx context.Context) error {
		interval := cfg.Enforcement.WorkerInterval
		if interval <= 0 {
			interval = 2 * time.Second
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		sweep := func() {
			if _, err := orchestrator.RecoverPendingInScope(ctx, scope); err != nil && ctx.Err() == nil {
				log.Printf("enforcement worker recover pending failed: %v", err)
			}
			if _, err := approvals.Expire(ctx, scope); err != nil && ctx.Err() == nil {
				log.Printf("enforcement worker expire approvals failed: %v", err)
			}
			unaudited, err := commandStore.ListUnauditedTerminal(ctx, scope, 100)
			if err != nil && ctx.Err() == nil {
				log.Printf("enforcement worker list unaudited terminal failed: %v", err)
			}
			for _, command := range unaudited {
				if err := auditWriter.RecordCommand(ctx, command); err != nil && ctx.Err() == nil {
					log.Printf("enforcement worker audit terminal failed command=%s error=%v",
						command.Action.CommandID, err)
				}
			}
		}
		sweep()
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
				sweep()
			}
		}
	}
	return &enforcementRuntime{
		consumer: enforcement.NewKafkaResultConsumer(strings.Split(cfg.Delivery.KafkaBrokers, ","),
			cfg.Delivery.Topic, cfg.Enforcement.ConsumerGroup, processor),
		commandStore:    commandStore,
		approvalHandler: enforcement.NewActionApprovalHandler(approvals),
		worker:          worker,
	}, nil
}

type alertingRuntime struct {
	service *alerting.Service
	worker  func(context.Context) error
}

type actionAlertSource struct {
	store *enforcement.PostgresCommandStore
}

func (s actionAlertSource) ListActionAlerts(
	ctx context.Context, scope alerting.Scope, limit int,
) ([]alerting.ActionAlert, error) {
	if s.store == nil {
		return nil, nil
	}
	rows, err := s.store.ListAlerts(ctx, enforcement.CommandScope{
		TenantID: scope.TenantID, RegionID: scope.RegionID,
	}, limit)
	if err != nil {
		return nil, err
	}
	alerts := make([]alerting.ActionAlert, 0, len(rows))
	for _, row := range rows {
		alerts = append(alerts, alerting.ActionAlert{
			Kind: string(row.Kind), CommandID: row.CommandID,
			DeviceIDHash: row.DeviceIDHash, Message: row.Message, At: row.At,
		})
	}
	return alerts, nil
}

func buildAlerting(
	cfg config.Config,
	pool *pgxpool.Pool,
	enforcementStore func() *enforcement.PostgresCommandStore,
	ingestSnapshot func() ingest.StatsSnapshot,
) (*alertingRuntime, error) {
	if pool == nil || !isUUID(cfg.Detection.TenantID) || !isUUID(cfg.RegionID) {
		return nil, nil
	}
	store := alerting.NewPostgresStore(pool)
	store.SetNotificationMaxAttempts(cfg.Alerting.NotifyMaxAttempts)
	webhookSecret, err := readOptionalSecret(cfg.Alerting.WebhookSecret, cfg.Alerting.WebhookSecretFile, "ALERT_WEBHOOK_SECRET")
	if err != nil {
		return nil, err
	}
	var primary alerting.NotificationAdapter = alerting.NewLogAdapter(log.Default())
	if strings.TrimSpace(cfg.Alerting.WebhookURL) != "" {
		webhook := alerting.NewWebhookAdapter(cfg.Alerting.WebhookURL, cfg.Alerting.WebhookTimeout)
		webhook.Secret = webhookSecret
		primary = webhook
	}
	windowsRaw := cfg.Alerting.MaintenanceWindows
	if cfg.Alerting.MaintenanceWindowsFile != "" {
		if strings.TrimSpace(windowsRaw) != "" {
			return nil, errors.New("alerting: ALERT_MAINTENANCE_WINDOWS 与 ALERT_MAINTENANCE_WINDOWS_FILE 不能同时设置")
		}
		raw, err := os.ReadFile(cfg.Alerting.MaintenanceWindowsFile)
		if err != nil {
			return nil, fmt.Errorf("alerting: read maintenance windows file: %w", err)
		}
		windowsRaw = string(raw)
	}
	maintenanceWindows, err := alerting.ParseMaintenanceWindows(windowsRaw)
	if err != nil {
		return nil, err
	}
	fallback := alerting.NewLogAdapter(log.Default())
	service := alerting.NewService(store, regionaudit.NewWriter(pool), alerting.ServiceOptions{
		EscalationPolicy: alerting.EscalationPolicy{Thresholds: map[alerting.Level]time.Duration{
			alerting.LevelCritical: cfg.Alerting.EscalateCritical,
			alerting.LevelHigh:     cfg.Alerting.EscalateHigh,
		}},
		NotificationPolicy: alerting.NotificationPolicy{
			MaxAttempts: cfg.Alerting.NotifyMaxAttempts,
			BaseBackoff: cfg.Alerting.NotifyBackoff,
		},
		CapacityPolicy: alerting.CapacityPolicy{
			BackpressureThreshold: cfg.Alerting.CapacityBackpressureThreshold,
			DeadLetterThreshold:   cfg.Alerting.CapacityDeadLetterThreshold,
		},
		MaintenanceWindows: maintenanceWindows,
		PrimaryAdapter:     primary, FallbackAdapter: fallback,
		WorkerID: cfg.RegionID + "-alert-worker",
	})
	targets := make([]alerting.CertificateTarget, 0, 2)
	if cfg.Ingest.SyslogTLSCertFile != "" {
		targets = append(targets, alerting.CertificateTarget{
			Label: "syslog-tls", CertFile: cfg.Ingest.SyslogTLSCertFile,
		})
	}
	if cfg.Ingest.PullClientCertFile != "" {
		targets = append(targets, alerting.CertificateTarget{
			Label: "http-pull-client", CertFile: cfg.Ingest.PullClientCertFile,
		})
	}
	scope := alerting.Scope{TenantID: cfg.Detection.TenantID, RegionID: cfg.RegionID}
	worker := func(ctx context.Context) error {
		interval := cfg.Alerting.WorkerInterval
		if interval <= 0 {
			interval = 2 * time.Second
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		sweep := func() {
			var store *enforcement.PostgresCommandStore
			if enforcementStore != nil {
				store = enforcementStore()
			}
			if _, err := service.SyncActionAlerts(ctx, scope, actionAlertSource{store: store}); err != nil && ctx.Err() == nil {
				log.Printf("alert worker sync action alerts failed: %v", err)
			}
			if _, err := service.EvaluateDeliveryFailures(ctx, scope); err != nil && ctx.Err() == nil {
				log.Printf("alert worker evaluate delivery failures failed: %v", err)
			}
			if ingestSnapshot != nil {
				snap := ingestSnapshot()
				if _, err := service.EvaluateCapacity(ctx, scope, alerting.CapacitySnapshot{
					DeadLettered: snap.DeadLettered, RateLimited: snap.RateLimited,
					Backpressured: snap.Backpressured, SinkErrors: snap.SinkErrors,
				}); err != nil && ctx.Err() == nil {
					log.Printf("alert worker evaluate capacity failed: %v", err)
				}
			}
			if len(targets) > 0 {
				if _, err := service.EvaluateCertificates(ctx, scope, targets, cfg.Alerting.CertWarning); err != nil && ctx.Err() == nil {
					log.Printf("alert worker evaluate certificates failed: %v", err)
				}
			}
			if _, err := service.EscalateOverdue(ctx, scope); err != nil && ctx.Err() == nil {
				log.Printf("alert worker escalate overdue failed: %v", err)
			}
			if _, err := service.ProcessNotifications(ctx, scope); err != nil && ctx.Err() == nil {
				log.Printf("alert worker process notifications failed: %v", err)
			}
		}
		sweep()
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
				sweep()
			}
		}
	}
	return &alertingRuntime{service: service, worker: worker}, nil
}

func readOptionalSecret(inline, file, name string) ([]byte, error) {
	if inline != "" && file != "" {
		return nil, fmt.Errorf("%s 与对应 _FILE 不能同时设置", name)
	}
	if file != "" {
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("read %s file: %w", name, err)
		}
		trimmed := strings.TrimSpace(string(raw))
		if trimmed == "" {
			return nil, fmt.Errorf("%s file is empty", name)
		}
		return []byte(trimmed), nil
	}
	if inline != "" {
		return []byte(inline), nil
	}
	return nil, nil
}

func isUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for index, ch := range value {
		if index == 8 || index == 13 || index == 18 || index == 23 {
			if ch != '-' {
				return false
			}
			continue
		}
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return false
		}
	}
	return true
}

func buildProcessor(cfg config.Config, pool *pgxpool.Pool, l3Cipher *l3.EnvelopeService, deriver *identity.Deriver) (*pipeline.Processor, *detection.Stats, *detection.Runtime, *detection.PostgresOutboxRelay, func() error, error) {
	stats := ingest.NewStats()
	deadLetters := ingest.NewMemoryDeadLetterQueue(cfg.Ingest.DeadLetterSize, cfg.Ingest.MaxSampleBytes)

	closers := make([]func() error, 0, 4)
	closeAll := func() error {
		var errs []error
		for index := len(closers) - 1; index >= 0; index-- {
			if err := closers[index](); err != nil {
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	}
	fail := func(err error) (*pipeline.Processor, *detection.Stats, *detection.Runtime, *detection.PostgresOutboxRelay, func() error, error) {
		_ = closeAll()
		return nil, nil, nil, nil, nil, err
	}
	openOutput := func(path string) (*os.File, error) {
		return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	}

	var sink ingest.Sink = ingest.DiscardSink{}
	if cfg.Ingest.OutputPath != "" {
		file, err := openOutput(cfg.Ingest.OutputPath)
		if err != nil {
			return fail(fmt.Errorf("open ingest output: %w", err))
		}
		closers = append(closers, file.Close)
		sink = ingest.NewWriterSink(file)
	}

	var detectionStats *detection.Stats
	var detectionRuntime *detection.Runtime
	var outboxRelay *detection.PostgresOutboxRelay
	if cfg.Detection.RulesPath != "" {
		if deriver == nil {
			return fail(errors.New("detection identity deriver is required"))
		}
		rules, err := detection.LoadAndCompile(cfg.Detection.RulesPath)
		if err != nil {
			return fail(fmt.Errorf("load detection rules: %w", err))
		}
		engine, err := detection.NewEngine(detection.EngineOptions{
			TenantID: cfg.Detection.TenantID,
			RegionID: cfg.RegionID,
			Rules:    rules,
			Deriver:  deriver,
			Budget:   cfg.Detection.Budget,
		})
		if err != nil {
			return fail(fmt.Errorf("build detection engine: %w", err))
		}

		detectionStats = detection.NewStats(cfg.Detection.P95Budget)
		var store detection.ResultStore = detection.NewMemoryStore()
		var emitter detection.Emitter = detection.DiscardEmitter{}
		if cfg.Delivery.PostgresDSN != "" {
			if cfg.Delivery.KafkaBrokers == "" {
				return fail(errors.New("KAFKA_BROKERS is required with POSTGRES_DSN"))
			}
			if pool == nil {
				return fail(errors.New("postgres pool is required with POSTGRES_DSN"))
			}
			store = detection.NewRetryStore(detection.NewPostgresStore(pool),
				cfg.Delivery.StoreAttempts, cfg.Delivery.Backoff)
			producer := detection.NewKafkaProducer(strings.Split(cfg.Delivery.KafkaBrokers, ","), cfg.Delivery.Topic)
			closers = append(closers, producer.Close)
			outboxRelay = detection.NewPostgresOutboxRelay(pool, producer,
				cfg.Detection.TenantID, cfg.RegionID, detection.OutboxRelayOptions{
					Interval:    cfg.Delivery.Interval,
					BatchSize:   cfg.Delivery.BatchSize,
					MaxAttempts: cfg.Delivery.PublishAttempts,
					BaseBackoff: cfg.Delivery.Backoff,
					Logger:      log.Default(),
					Stats:       detectionStats,
				})
		} else {
			if cfg.Delivery.KafkaBrokers != "" {
				return fail(errors.New("POSTGRES_DSN is required with KAFKA_BROKERS"))
			}
			if cfg.Detection.ResultPath != "" {
				file, err := openOutput(cfg.Detection.ResultPath)
				if err != nil {
					return fail(fmt.Errorf("open detection results: %w", err))
				}
				closers = append(closers, file.Close)
				store = detection.NewWriterStore(file)
			}
			if cfg.Detection.EventPath != "" {
				file, err := openOutput(cfg.Detection.EventPath)
				if err != nil {
					return fail(fmt.Errorf("open detection events: %w", err))
				}
				closers = append(closers, file.Close)
				emitter = detection.NewWriterEmitter(file)
			}
		}

		runtime := detection.NewRuntime(engine, store, emitter, detectionStats)
		detectionRuntime = runtime
		sink = detection.NewSink(sink, runtime)
		if pool != nil {
			persistentSink, err := pipeline.NewPostgresEventSink(pool, deriver, l3Cipher,
				cfg.Detection.TenantID, cfg.RegionID, sink)
			if err != nil {
				return fail(fmt.Errorf("build persistent event sink: %w", err))
			}
			sink = persistentSink
		}
	}

	var persistentDeadLetters ingest.PersistentDeadLetterQueue
	if pool != nil {
		persistentDeadLetters = ingest.NewPostgresDeadLetterStore(pool, cfg.Ingest.MaxSampleBytes)
	}
	processor := pipeline.New(pipeline.Options{
		Normalizer:            normalize.New(),
		Sink:                  sink,
		DeadLetters:           deadLetters,
		PersistentDeadLetters: persistentDeadLetters,
		DeadLetterScope:       ingest.Scope{TenantID: cfg.Detection.TenantID, RegionID: cfg.RegionID},
		Stats:                 stats,
		Limits: ingest.NewLimiterRegistry(ingest.Limit{
			RatePerSecond: cfg.Ingest.RatePerSecond,
			Burst:         cfg.Ingest.Burst,
			MaxInFlight:   cfg.Ingest.MaxInFlight,
		}, time.Now),
		Alerts: ingest.NewLogAlerter(log.Default()),
	})
	return processor, detectionStats, detectionRuntime, outboxRelay, closeAll, nil
}

type autonomyAuditSink struct {
	writer *regionaudit.Writer
}

func (s *autonomyAuditSink) Append(ctx context.Context, entry autonomy.AuditEntry) error {
	after, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	return s.writer.Append(ctx, regionaudit.Entry{
		Scope:      regionaudit.Scope{TenantID: entry.TenantID, RegionID: entry.RegionID},
		Actor:      entry.Actor,
		Action:     entry.Action,
		Resource:   entry.Resource,
		After:      after,
		Result:     autonomyAuditResult(entry.Result),
		TraceID:    entry.TraceID,
		OccurredAt: entry.OccurredAt,
	})
}

// autonomyAuditResult 将自治操作结果映射到区域审计表 ck_audit_record_result 约束允许的枚举；
// 原始状态保留在 after_state JSON 的 result 字段中。
func autonomyAuditResult(result string) string {
	normalized := strings.ToUpper(strings.TrimSpace(result))
	switch normalized {
	case "DENY", "DENIED":
		return "DENIED"
	case "ERROR", "FAILURE", "FAILED", "NOT_FOUND":
		return "FAILURE"
	default:
		return "SUCCESS"
	}
}

type auditArchiveAlertSink struct {
	service  *alerting.Service
	tenantID string
	regionID string
}

type listUnblockAdapter struct {
	service *lists.Service
}

func (a *listUnblockAdapter) UnblockEntry(
	ctx context.Context, scope falsepositive.Scope, actor, listID, entryID, reason string) (int, error) {
	result, err := a.service.UnblockEntry(
		ctx,
		lists.Scope{TenantID: scope.TenantID, RegionID: scope.RegionID},
		actor,
		lists.UnblockRequest{ListID: listID, EntryID: entryID, Reason: reason})
	if err != nil {
		return 0, err
	}
	return result.Updated, nil
}

func (s *auditArchiveAlertSink) Raise(ctx context.Context, alert auditarchive.Alert) error {
	if s == nil || s.service == nil {
		log.Printf("audit archive alert code=%s severity=%s message=%s",
			alert.Code, alert.Severity, alert.Message)
		return nil
	}
	tenantID := alert.TenantID
	if tenantID == "" {
		tenantID = s.tenantID
	}
	regionID := alert.RegionID
	if regionID == "" {
		regionID = s.regionID
	}
	_, err := s.service.Record(ctx, alerting.Scope{TenantID: tenantID, RegionID: regionID}, alerting.AlertInput{
		Source:     alerting.SourceAudit,
		Kind:       alert.Code,
		Level:      alerting.LevelCritical,
		Title:      "审计归档告警: " + alert.Code,
		Message:    alert.Message,
		DedupKey:   alert.Code + ":" + tenantID + ":" + regionID,
		OccurredAt: alert.At,
		Actor:      "audit-archive",
	})
	if err != nil {
		log.Printf("audit archive alert record failed: %v", err)
	}
	return err
}

type admissionAlertSink struct {
	service  *alerting.Service
	tenantID string
	regionID string
}

func (s *admissionAlertSink) Raise(ctx context.Context, alert admission.Alert) error {
	if s == nil || s.service == nil {
		log.Printf("admission alert code=%s severity=%s device=%s message=%s",
			alert.Code, alert.Severity, alert.DeviceIDHash, alert.Message)
		return nil
	}
	tenantID := alert.TenantID
	if tenantID == "" {
		tenantID = s.tenantID
	}
	regionID := alert.RegionID
	if regionID == "" {
		regionID = s.regionID
	}
	level := alerting.LevelHigh
	if strings.EqualFold(alert.Severity, "CRITICAL") {
		level = alerting.LevelCritical
	}
	occurredAt := alert.At
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	_, err := s.service.Record(ctx, alerting.Scope{TenantID: tenantID, RegionID: regionID}, alerting.AlertInput{
		Source: alerting.SourceEnforcement, Kind: alert.Code, Level: level,
		Title: "准入联动告警: " + alert.Code, Message: alert.Message,
		DeviceIDHash: alert.DeviceIDHash,
		DedupKey:     alert.Code + ":" + tenantID + ":" + regionID + ":" + alert.DeviceIDHash,
		OccurredAt:   occurredAt, Actor: "admission",
	})
	if err != nil {
		log.Printf("admission alert record failed: %v", err)
	}
	return err
}

type logAlertSink struct{}

func (logAlertSink) Escalate(_ context.Context, alert autonomy.EscalationAlert) error {
	log.Printf("autonomy escalation tenant=%s region=%s kind=%s attempts=%d message=%s",
		alert.TenantID, alert.RegionID, alert.Kind, alert.Attempts, alert.Message)
	return nil
}
