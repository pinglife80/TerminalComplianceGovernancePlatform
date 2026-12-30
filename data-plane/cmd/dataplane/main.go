// Command dataplane 启动区域数据面的最小骨架：健康检查、采集接入与优雅退出。
// M1 起在此逐步接入采集、标准化与检测链路。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/admission"
	"github.com/tcgp/data-plane/internal/alerting"
	"github.com/tcgp/data-plane/internal/auditarchive"
	"github.com/tcgp/data-plane/internal/autoblock"
	"github.com/tcgp/data-plane/internal/autonomy"
	"github.com/tcgp/data-plane/internal/behavior"
	"github.com/tcgp/data-plane/internal/config"
	"github.com/tcgp/data-plane/internal/controlplaneclient"
	"github.com/tcgp/data-plane/internal/datasource"
	"github.com/tcgp/data-plane/internal/detection"
	"github.com/tcgp/data-plane/internal/emergency"
	"github.com/tcgp/data-plane/internal/enforcement"
	"github.com/tcgp/data-plane/internal/falsepositive"
	"github.com/tcgp/data-plane/internal/federation"
	"github.com/tcgp/data-plane/internal/fingerprint"
	"github.com/tcgp/data-plane/internal/health"
	"github.com/tcgp/data-plane/internal/hmacrebuild"
	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/identityconflict"
	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/plugin"
	"github.com/tcgp/data-plane/internal/inspection"
	"github.com/tcgp/data-plane/internal/ippool"
	"github.com/tcgp/data-plane/internal/journey"
	"github.com/tcgp/data-plane/internal/kafkaauth"
	"github.com/tcgp/data-plane/internal/l3"
	"github.com/tcgp/data-plane/internal/lifecycle"
	"github.com/tcgp/data-plane/internal/lists"
	"github.com/tcgp/data-plane/internal/metrics"
	"github.com/tcgp/data-plane/internal/noderegistry"
	"github.com/tcgp/data-plane/internal/normalize"
	"github.com/tcgp/data-plane/internal/observability"
	"github.com/tcgp/data-plane/internal/pipeline"
	"github.com/tcgp/data-plane/internal/query"
	"github.com/tcgp/data-plane/internal/regionaudit"
	"github.com/tcgp/data-plane/internal/reporting"
	"github.com/tcgp/data-plane/internal/rulesync"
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
	controlPlaneAuth := controlplaneclient.Config{
		APIKey:         cfg.ControlPlane.APIKey,
		APIKeyFile:     cfg.ControlPlane.APIKeyFile,
		CAFile:         cfg.ControlPlane.CAFile,
		ClientCertFile: cfg.ControlPlane.ClientCertFile,
		ClientKeyFile:  cfg.ControlPlane.ClientKeyFile,
	}
	controlPlaneAPIKey, err := controlplaneclient.LoadAPIKey(controlPlaneAuth)
	if err != nil {
		log.Fatalf("configure control-plane api key: %v", err)
	}
	newControlPlaneHTTPClient := func(timeout time.Duration) *http.Client {
		client, clientErr := controlplaneclient.HTTPClient(controlPlaneAuth, timeout)
		if clientErr != nil {
			log.Fatalf("configure control-plane mTLS client: %v", clientErr)
		}
		return client
	}
	maskPolicy, err := buildMaskPolicy(cfg)
	if err != nil {
		log.Fatalf("configure L3 mask policy: %v", err)
	}
	log.Printf("l3 mask policy: %s", maskPolicy.Format())
	logger := observability.NewLogger(os.Stdout, "data-plane")
	enforcementStats := enforcement.NewStats()
	emergencyGuard := emergency.NewGuard(cfg.RegionID)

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
	var fingerprintService *fingerprint.Service
	var ipPoolHandler http.Handler
	var identityConflictHandler http.Handler
	if pool != nil {
		fingerprintService = fingerprint.NewService(
			fingerprint.NewPostgresStore(pool),
			fingerprint.NewPostgresAuditWriter(pool),
		)
		ipPoolService := ippool.NewService(
			ippool.NewPostgresStore(pool, l3Cipher),
			ippool.NewPostgresAuditWriter(pool),
		)
		ipPoolHandler = ippool.NewPoolsHandler(ipPoolService)
		identityConflictService := identityconflict.NewService(
			identityconflict.NewPostgresStore(pool, l3Cipher, identityconflict.WithMaskPolicy(maskPolicy)),
			identityconflict.NewPostgresAuditWriter(pool),
		)
		identityConflictHandler = identityconflict.NewConflictsHandler(identityConflictService)
	}
	normalizationRegistry := normalize.NewRegistry()
	errorPolicyCache := datasource.NewErrorPolicyCache()
	limitCache := datasource.NewLimitCache()
	ingestDedup, dedupErr := buildIngestDedup(cfg)
	if dedupErr != nil {
		log.Fatalf("configure ingest event dedup: %v", dedupErr)
	}
	var behaviorMonitor *behavior.Monitor
	var behaviorObserver pipeline.EventObserver
	var behaviorSink *behaviorAlertSink
	if strings.TrimSpace(cfg.Behavior.URL) != "" {
		behaviorMonitor = behavior.NewMonitor(behavior.Options{
			URL:           cfg.Behavior.URL,
			ModelName:     cfg.Behavior.ModelName,
			Timeout:       cfg.Behavior.Timeout,
			BatchSize:     cfg.Behavior.BatchSize,
			FlushInterval: cfg.Behavior.FlushInterval,
			MaxBuffered:   cfg.Behavior.MaxBuffered,
			Logger:        log.Default(),
			TenantID:      cfg.Detection.TenantID,
			RegionID:      cfg.RegionID,
		})
		behaviorObserver = behaviorMonitor
	}
	processor, detectionStats, detectionRuntime, detectionEngine, outboxRelay, closeSink, err := buildProcessor(cfg, pool, l3Cipher, deriver, fingerprintService, normalizationRegistry, errorPolicyCache, limitCache, ingestDedup, emergencyGuard.Shedding, behaviorObserver)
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
	if pool != nil && cfg.DeviceLifecycle.Enabled &&
		isUUID(cfg.Detection.TenantID) && isUUID(cfg.RegionID) {
		sweeper := lifecycle.NewSweeper(pool)
		lifecycleScope := lifecycle.Scope{TenantID: cfg.Detection.TenantID, RegionID: cfg.RegionID}
		interval := cfg.DeviceLifecycle.Interval
		if interval <= 0 {
			interval = time.Minute
		}
		start("device-lifecycle", func(runCtx context.Context) error {
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			sweep := func() {
				result, sweepErr := sweeper.Sweep(runCtx, lifecycleScope, time.Now().UTC())
				if sweepErr != nil {
					if runCtx.Err() == nil {
						log.Printf("device lifecycle sweep failed: %v", sweepErr)
					}
					return
				}
				if result.Transitioned > 0 {
					log.Printf("device lifecycle sweep transitioned=%d transitions=%v",
						result.Transitioned, result.Transitions)
				}
			}
			sweep()
			for {
				select {
				case <-runCtx.Done():
					return nil
				case <-ticker.C:
					sweep()
				}
			}
		})
		log.Printf("device lifecycle sweep enabled interval=%s", interval)
	}
	if pool != nil && isUUID(cfg.Detection.TenantID) && isUUID(cfg.RegionID) {
		policyStore := datasource.NewPostgresStore(pool)
		policyScope := datasource.Scope{TenantID: cfg.Detection.TenantID, RegionID: cfg.RegionID}
		refreshErrorPolicies := func(runCtx context.Context) {
			if err := errorPolicyCache.Refresh(runCtx, policyStore, policyScope); err != nil && runCtx.Err() == nil {
				log.Printf("ingest error policy refresh failed: %v", err)
			}
			if err := limitCache.Refresh(runCtx, policyStore, policyScope); err != nil && runCtx.Err() == nil {
				log.Printf("ingest datasource rate limit refresh failed: %v", err)
			}
		}
		refreshErrorPolicies(ctx)
		policyInterval := cfg.Ingest.ErrorPolicyRefreshInterval
		if policyInterval <= 0 {
			policyInterval = 30 * time.Second
		}
		start("ingest-error-policy-refresh", func(runCtx context.Context) error {
			ticker := time.NewTicker(policyInterval)
			defer ticker.Stop()
			for {
				select {
				case <-runCtx.Done():
					return nil
				case <-ticker.C:
					refreshErrorPolicies(runCtx)
				}
			}
		})
		log.Printf("ingest error policy refresh enabled interval=%s", policyInterval)
		log.Printf("ingest datasource rate limit refresh enabled interval=%s", policyInterval)
	}
	var enforcementStore *enforcement.PostgresCommandStore
	var autonomyReconciler *autonomy.Reconciler
	var nodeAgentMu sync.RWMutex
	var nodeAgent *noderegistry.Agent
	platformSnapshot := func(ctx context.Context) alerting.PlatformHealthSnapshot {
		snapshot := alerting.PlatformHealthSnapshot{
			Disks: alerting.CollectDiskUsage(parseDiskPaths(cfg.Alerting.DiskPaths)),
		}
		nodeAgentMu.RLock()
		agent := nodeAgent
		nodeAgentMu.RUnlock()
		if agent != nil {
			healths, err := agent.FetchNodeHealth(ctx)
			if err != nil {
				if ctx.Err() == nil {
					log.Printf("alert worker fetch node health failed: %v", err)
				}
			} else {
				for _, health := range healths {
					snapshot.Nodes = append(snapshot.Nodes, alerting.NodeHealth{
						NodeID: health.NodeID, Role: health.Role,
						Status: health.Status, Health: health.Health,
					})
				}
			}
		}
		ingestSnap := processor.Stats().Snapshot()
		snapshot.Counters.IngestReceived = ingestSnap.Received
		snapshot.Counters.IngestErrors = ingestSnap.DeadLettered + ingestSnap.SinkErrors
		if detectionStats != nil {
			detectionSnap := detectionStats.Snapshot()
			snapshot.Counters.DetectionEvaluated = detectionSnap.EventsEvaluated
			snapshot.Counters.DetectionErrors = detectionSnap.Errors
		}
		enforcementSnap := enforcementStats.Snapshot()
		snapshot.Counters.EnforcementTotal = enforcementSnap.Total
		snapshot.Counters.EnforcementFailed = enforcementSnap.Failed + enforcementSnap.RolledBack
		if pool != nil && isUUID(cfg.Detection.TenantID) && isUUID(cfg.RegionID) {
			backlogCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			backlog, backlogErr := alerting.LoadPostgresBacklog(backlogCtx, pool, cfg.Detection.TenantID, cfg.RegionID)
			cancel()
			if backlogErr != nil {
				if ctx.Err() == nil {
					log.Printf("alert worker load backlog failed: %v", backlogErr)
				}
			} else {
				snapshot.Backlog = &backlog
			}
		}
		return snapshot
	}
	alertRuntime, err := buildAlerting(cfg, pool,
		func() *enforcement.PostgresCommandStore { return enforcementStore },
		processor.Stats().Snapshot, platformSnapshot)
	if err != nil {
		log.Fatalf("build alerting runtime: %v", err)
	}
	if detectionRuntime != nil && pool != nil {
		var auditAlerts detection.DetectionAuditAlertSink = &detectionAuditAlertSink{
			tenantID: cfg.Detection.TenantID, regionID: cfg.RegionID,
		}
		if alertRuntime != nil {
			auditAlerts = &detectionAuditAlertSink{
				service:  alertRuntime.service,
				tenantID: cfg.Detection.TenantID,
				regionID: cfg.RegionID,
			}
		}
		detectionAuditor := detection.NewDetectionAuditor(pool, auditAlerts)
		defer detectionAuditor.Close()
		detectionRuntime.SetResultAuditor(detectionAuditor)
		log.Printf("detection audit chain writer enabled (FR-AUD-02)")
	}
	if behaviorMonitor != nil && alertRuntime != nil {
		behaviorSink = &behaviorAlertSink{
			service:  alertRuntime.service,
			tenantID: cfg.Detection.TenantID,
			regionID: cfg.RegionID,
		}
		behaviorMonitor.SetAlertSink(behaviorSink)
		start("behavior-monitor", behaviorMonitor.Run)
		log.Printf("behavior baseline monitor enabled url=%s model=%s timeout=%s batchSize=%d flushInterval=%s",
			cfg.Behavior.URL, cfg.Behavior.ModelName, cfg.Behavior.Timeout,
			cfg.Behavior.BatchSize, cfg.Behavior.FlushInterval)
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
		gatewaySecret, err := readOptionalSecret(
			cfg.Admission.GatewaySecret, cfg.Admission.GatewaySecretFile, "ADMISSION_GATEWAY_SECRET")
		if err != nil {
			log.Fatalf("configure admission gateway secret: %v", err)
		}
		nacToken, err := readOptionalSecret(
			cfg.Admission.NACToken, cfg.Admission.NACTokenFile, "ADMISSION_NAC_TOKEN")
		if err != nil {
			log.Fatalf("configure admission nac token: %v", err)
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
			RadiusSecret: secret, CoATarget: cfg.Admission.CoATarget,
			DHCPGatewayURL: cfg.Admission.DHCPGatewayURL, GatewaySecret: gatewaySecret,
			NACURL: cfg.Admission.NACURL, NACToken: string(nacToken),
			Timeout: cfg.Admission.Timeout, Attempts: cfg.Admission.Attempts,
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
	enforcementRuntime, err := buildEnforcement(cfg, pool, enforcementStats, admissionAdapter, emergencyGuard)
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
		var wormStore auditarchive.ObjectStore
		storeMode := strings.ToLower(strings.TrimSpace(cfg.AuditArchive.Store))
		switch storeMode {
		case "", "file":
			wormStore, err = auditarchive.NewFileWORMStore(cfg.AuditArchive.WORMStoreDir)
			if err != nil {
				log.Fatalf("configure audit archive file WORM store: %v", err)
			}
			storeMode = "file"
		case "s3":
			secret, err := readOptionalSecret(
				cfg.AuditArchive.S3SecretKey, cfg.AuditArchive.S3SecretKeyFile, "AUDIT_ARCHIVE_S3_SECRET_KEY")
			if err != nil {
				log.Fatalf("configure audit archive S3 secret: %v", err)
			}
			if len(secret) == 0 {
				log.Fatal("audit archive S3 store requires AUDIT_ARCHIVE_S3_SECRET_KEY or AUDIT_ARCHIVE_S3_SECRET_KEY_FILE")
			}
			sessionToken, err := readOptionalSecret(
				cfg.AuditArchive.S3SessionToken, cfg.AuditArchive.S3SessionTokenFile, "AUDIT_ARCHIVE_S3_SESSION_TOKEN")
			if err != nil {
				log.Fatalf("configure audit archive S3 session token: %v", err)
			}
			s3Store, err := auditarchive.NewS3WORMStore(auditarchive.S3Config{
				Endpoint:                  cfg.AuditArchive.S3Endpoint,
				Region:                    cfg.AuditArchive.S3Region,
				AccessKey:                 cfg.AuditArchive.S3AccessKey,
				SecretKey:                 string(secret),
				SessionToken:              string(sessionToken),
				RetentionYears:            cfg.AuditArchive.ArchiveRetentionYears,
				ObjectLockMode:            cfg.AuditArchive.S3ObjectLockMode,
				BypassGovernanceRetention: cfg.AuditArchive.S3BypassGovernance,
				HTTPClient:                &http.Client{Timeout: cfg.AuditArchive.S3Timeout},
				Clock:                     time.Now,
			})
			if err != nil {
				log.Fatalf("configure audit archive S3 WORM store: %v", err)
			}
			if cfg.AuditArchive.S3AutoCreateBuckets {
				for _, bucket := range []string{
					auditarchive.ArchiveBucket, auditarchive.AnchorBucket, auditarchive.DeletionProofBucket,
				} {
					ctx, cancel := context.WithTimeout(context.Background(), cfg.AuditArchive.S3Timeout)
					ensureErr := s3Store.EnsureBucket(ctx, bucket)
					cancel()
					if ensureErr != nil {
						log.Fatalf("ensure audit archive S3 bucket %s: %v", bucket, ensureErr)
					}
				}
			}
			wormStore = s3Store
		default:
			log.Fatalf("unsupported audit archive store %q (supported: file, s3)", cfg.AuditArchive.Store)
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
			reporter := auditarchive.NewHTTPAnchorReporter(
				cfg.AuditArchive.ControlPlaneURL, cfg.Detection.TenantID, cfg.RegionID)
			reporter.Client = newControlPlaneHTTPClient(3 * time.Second)
			reporter.APIKey = controlPlaneAPIKey
			anchorReporter = reporter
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
		log.Printf("audit archive enabled store=%s wormDir=%s stateDir=%s hotDays=%d retentionYears=%d interval=%s",
			storeMode, cfg.AuditArchive.WORMStoreDir, cfg.AuditArchive.StateDir,
			cfg.AuditArchive.HotRetentionDays, cfg.AuditArchive.ArchiveRetentionYears,
			cfg.AuditArchive.ScheduleInterval)
	}
	ingestPluginManager, err := plugin.NewManager(processor, plugin.Options{
		Logger: log.Default(), MaxRestarts: 3, RestartBackoff: time.Second,
	})
	if err != nil {
		log.Fatalf("configure ingest plugin manager: %v", err)
	}
	if err := plugin.RegisterBuiltins(
		ingestPluginManager, processor.Stats(), ingest.NewLogAlerter(log.Default()), log.Default()); err != nil {
		log.Fatalf("register builtin ingest plugins: %v", err)
	}
	if err := configureIngestPlugins(cfg, ingestPluginManager); err != nil {
		log.Fatalf("configure ingest sources: %v", err)
	}
	start("ingest-plugins", func(runCtx context.Context) error {
		return ingestPluginManager.Run(runCtx)
	})
	if outboxRelay != nil {
		start("detection-outbox-relay", outboxRelay.Run)
		log.Printf("detection outbox relay enabled topic=%s", cfg.Delivery.Topic)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /api/v1/control/emergency-stop/status", emergency.NewStatusHandler(emergencyGuard))
	if cfg.Node.Enabled {
		agent, nodeErr := noderegistry.NewAgent(noderegistry.Config{
			NodeID:                cfg.Node.NodeID,
			Name:                  cfg.Node.Name,
			Role:                  cfg.Node.Role,
			TenantID:              cfg.Detection.TenantID,
			RegionID:              cfg.RegionID,
			AgentVersion:          cfg.Version,
			ControlPlaneURL:       cfg.Node.ControlPlaneURL,
			RegistrationToken:     cfg.Node.RegistrationToken,
			RegistrationTokenFile: cfg.Node.RegistrationTokenFile,
			TokenPath:             cfg.Node.TokenPath,
			HeartbeatInterval:     cfg.Node.HeartbeatInterval,
			Capacity: map[string]any{
				"cpu_cores":  runtime.NumCPU(),
				"go_version": runtime.Version(),
				"service":    "data-plane",
			},
			OnChange: func(status noderegistry.Status) {
				log.Printf("node status changed nodeId=%s registered=%t status=%s health=%s version=%s targetVersion=%s",
					status.NodeID, status.Registered, status.Status, status.Health,
					status.AgentVersion, status.TargetVersion)
				if status.Status == noderegistry.StatusDraining {
					log.Printf("node drain requested nodeId=%s: stop accepting new work before shutdown", status.NodeID)
				}
				if status.Status == noderegistry.StatusUpgrading {
					log.Printf("node upgrade requested nodeId=%s targetVersion=%s", status.NodeID, status.TargetVersion)
				}
			},
		})
		if nodeErr != nil {
			log.Fatalf("configure node registry agent: %v", nodeErr)
		}
		nodeAgentMu.Lock()
		nodeAgent = agent
		nodeAgentMu.Unlock()
		start("node-registry", agent.Run)
		log.Printf("node registry enabled nodeId=%s role=%s controlPlane=%s heartbeatInterval=%s",
			cfg.Node.NodeID, cfg.Node.Role, cfg.Node.ControlPlaneURL, cfg.Node.HeartbeatInterval)
	}
	mux.Handle("GET /api/v1/node/status", noderegistry.NewStatusHandler(nodeAgent))
	if cfg.EmergencyStop.Enabled {
		stopSyncClient := emergency.NewHTTPClient(
			cfg.EmergencyStop.ControlPlaneURL, cfg.Detection.TenantID, cfg.RegionID, 3*time.Second)
		stopSyncClient.Client = newControlPlaneHTTPClient(3 * time.Second)
		stopSyncClient.APIKey = controlPlaneAPIKey
		stopSyncer, syncErr := emergency.NewSyncer(emergency.SyncOptions{
			Client:   stopSyncClient,
			Guard:    emergencyGuard,
			Interval: cfg.EmergencyStop.Interval,
			OnChange: func(status emergency.Status) {
				log.Printf("emergency stop changed stopped=%t global=%t region=%t deviceGroups=%v readOnly=%t shedding=%t",
					status.Stopped, status.Global, status.Region, status.DeviceGroups,
					status.ReadOnly, status.Shedding)
			},
			OnError: func(syncErr error) {
				log.Printf("emergency stop sync failed (keeping last known state): %v", syncErr)
			},
		})
		if syncErr != nil {
			log.Fatalf("configure emergency stop syncer: %v", syncErr)
		}
		start("emergency-stop-sync", stopSyncer.Run)
		log.Printf("emergency stop sync enabled interval=%s controlPlane=%s",
			cfg.EmergencyStop.Interval, cfg.EmergencyStop.ControlPlaneURL)
	}
	mux.Handle("/api/v1/health", health.NewHandler(cfg.RegionID, cfg.Version))
	mux.Handle("/api/v1/ingest/stats", ingest.NewStatsHandler(processor.Stats(), processor.DeadLetters()))
	if pool != nil {
		dlqStore := ingest.NewPostgresDeadLetterStore(pool, cfg.Ingest.MaxSampleBytes)
		replayer := ingest.NewDeadLetterReplayer(dlqStore, processor, 30*time.Second)
		var dlqAuditor func(context.Context, ingest.Scope, string, string, string, string, map[string]any) error
		if auditWriter := regionaudit.NewWriter(pool); auditWriter != nil {
			dlqAuditor = func(auditCtx context.Context, scope ingest.Scope, actor, action, result, resource string, detail map[string]any) error {
				after, err := json.Marshal(detail)
				if err != nil {
					return err
				}
				return auditWriter.Append(auditCtx, regionaudit.Entry{
					Scope:    regionaudit.Scope{TenantID: scope.TenantID, RegionID: scope.RegionID},
					Actor:    actor,
					Action:   action,
					Resource: resource,
					After:    after,
					Result:   result,
				})
			}
		}
		dlqHandler := ingest.NewDeadLetterHandler(dlqStore, replayer,
			cfg.Detection.TenantID, cfg.RegionID, dlqAuditor)
		mux.Handle("/api/v1/ingest/dead-letters", dlqHandler)
		mux.Handle("/api/v1/ingest/dead-letters/", dlqHandler)
		log.Print("ingest dead-letter endpoints enabled: dead-letters, dead-letters/{eventId}, dead-letters/{eventId}:replay (FR-NRM-04)")
	}
	pluginHandler := plugin.NewHandler(ingestPluginManager, cfg.Detection.TenantID, cfg.RegionID)
	mux.Handle("/api/v1/ingest/plugins", pluginHandler)
	mux.Handle("/api/v1/ingest/plugins/", pluginHandler)
	mux.Handle("/api/v1/enforcement/stats", enforcement.NewStatsHandler(enforcementStats))
	httpMetrics := metrics.NewHTTPMetrics()
	mux.Handle("/api/v1/metrics", metrics.NewHandler(processor.Stats(), detectionStats, enforcementStats))
	mux.Handle("/metrics", metrics.NewPrometheusHandler(processor.Stats(), detectionStats, enforcementStats, httpMetrics))
	if detectionStats != nil {
		mux.Handle("/api/v1/detection/stats", detection.NewStatsHandler(detectionStats))
	}
	if pool != nil {
		store := query.NewPostgresStore(pool, l3Cipher, query.WithMaskPolicy(maskPolicy))
		mux.Handle("GET /api/v1/devices", query.NewDevicesHandler(store))
		mux.Handle("GET /api/v1/devices/{deviceIdHash}/sensitive", query.NewDeviceSensitiveHandler(store))
		mux.Handle("POST /api/v1/devices/{deviceIdHash}/merge", query.NewDeviceMergeHandler(store))
		mux.Handle("POST /api/v1/devices/{deviceIdHash}/split", query.NewDeviceSplitHandler(store))
		mux.Handle("GET /api/v1/devices/{deviceIdHash}/merges", query.NewDeviceMergeHistoryHandler(store))
		mux.Handle("GET /api/v1/devices/{deviceIdHash}/identities", query.NewDeviceIdentityHistoryHandler(store))
		mux.Handle("GET /api/v1/compliance-results", query.NewComplianceResultsHandler(store))
		mux.Handle("GET /api/v1/compliance-results/{resultId}", query.NewComplianceResultHandler(store))
		mux.Handle("GET /api/v1/actions", query.NewActionsHandler(store))
		if approvalHandler != nil {
			mux.Handle("POST /api/v1/actions/", approvalHandler)
		}
		mux.Handle("GET /api/v1/events", query.NewEventsHandler(store))
		mux.Handle("POST /api/v1/rule-samples:extract", query.NewRuleSampleExtractHandler(
			store, sampleAuditSink{writer: regionaudit.NewWriter(pool)}))
		mux.Handle("GET /api/v1/audit-records", query.NewAuditRecordsHandler(store))
		mux.Handle("GET /api/v1/audit-records:verify", query.NewAuditVerifyHandler(store))
		federationStore := federation.NewPostgresStore(pool,
			federation.WithCipher(l3Cipher), federation.WithMaskPolicy(maskPolicy))
		mux.Handle("POST /api/v1/federation/query", federation.NewQueryHandler(federationStore))
		mux.Handle("POST /api/v1/federation/devices", federation.NewDevicesHandler(federationStore))
		mux.Handle("GET /api/v1/reports/compliance", reporting.NewHandler(reporting.NewPostgresStore(pool)))
		log.Print("read-only query endpoints enabled: devices, device-sensitive, device-merge/split/merges/identities, events, compliance-results, actions, audit-records, audit-records:verify, federation, reports/compliance")
	}
	if ipPoolHandler != nil {
		mux.Handle("/api/v1/ip-pools", ipPoolHandler)
		log.Print("ip pool endpoints enabled: ip-pools (FR-IDN-04)")
	}
	if identityConflictHandler != nil {
		mux.Handle("GET /api/v1/identity-conflicts", identityConflictHandler)
		mux.Handle("POST /api/v1/identity-conflicts/{conflictId}/resolve", identityConflictHandler)
		log.Print("identity conflict endpoints enabled: identity-conflicts, resolve (FR-IDN-02)")
	}
	if enforcementRuntime != nil && enforcementRuntime.snapshotService != nil {
		mux.Handle("POST /api/v1/devices/{deviceIdHash}/config-snapshots",
			enforcement.NewConfigSnapshotCreateHandler(enforcementRuntime.snapshotService))
		mux.Handle("GET /api/v1/devices/{deviceIdHash}/config-snapshots",
			enforcement.NewConfigSnapshotListHandler(enforcementRuntime.snapshotService))
		mux.Handle("GET /api/v1/devices/{deviceIdHash}/config-snapshots/{snapshotId}/diff",
			enforcement.NewConfigSnapshotDiffHandler(enforcementRuntime.snapshotService))
		mux.Handle("POST /api/v1/devices/{deviceIdHash}/config-snapshots/{snapshotId}/restore",
			enforcement.NewConfigSnapshotRestoreHandler(enforcementRuntime.snapshotService))
		log.Print("device config snapshot endpoints enabled: config-snapshots, diff, restore (FR-ENF-07)")
	}
	if fingerprintService != nil {
		mux.Handle("/api/v1/fingerprints", fingerprint.NewRulesHandler(fingerprintService))
		mux.Handle("/api/v1/fingerprints/accuracy", fingerprint.NewAccuracyHandler(fingerprintService))
		mux.Handle("/api/v1/fingerprint-reviews", fingerprint.NewReviewsHandler(fingerprintService))
		mux.Handle("POST /api/v1/fingerprint-reviews/{reviewId}/resolve",
			fingerprint.NewReviewResolveHandler(fingerprintService))
		log.Print("fingerprint library endpoints enabled: fingerprints, accuracy, reviews, reviews/resolve (FR-IDN-03/05)")
	}
	if alertRuntime != nil {
		mux.Handle("GET /api/v1/alerts", alerting.NewListHandler(alertRuntime.service))
		mux.Handle("GET /api/v1/alerts/{alertId}", alerting.NewDetailHandler(alertRuntime.service))
		mux.Handle("POST /api/v1/alerts:record", alerting.NewRecordHandler(alertRuntime.service))
		mux.Handle("POST /api/v1/alerts/", alerting.NewTransitionHandler(alertRuntime.service))
		mux.Handle("/api/v1/alert-maintenance-windows", alertRuntime.maintenanceHandler)
		mux.Handle("/api/v1/alert-maintenance-windows/", alertRuntime.maintenanceHandler)
		mux.Handle("/api/v1/alert-suppression-rules", alertRuntime.suppressionHandler)
		mux.Handle("/api/v1/alert-suppression-rules/", alertRuntime.suppressionHandler)
		log.Print("alert maintenance/suppression endpoints enabled: alert-maintenance-windows, alert-suppression-rules (V19/V36 migrations)")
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
		desiredSource := autonomy.NewControlPlaneDesiredSource(cfg.Autonomy.ControlPlaneURL, cfg.Detection.TenantID, cfg.RegionID)
		desiredSource.Client = newControlPlaneHTTPClient(3 * time.Second)
		desiredSource.APIKey = controlPlaneAPIKey
		reconciler, err := autonomy.NewReconciler(autonomy.Config{
			TenantID: cfg.Detection.TenantID,
			RegionID: cfg.RegionID,
			Desired:  desiredSource,
			Actual:   autonomy.NewFileActualSource(actualPath),
			Cache:    autonomy.FileSnapshotStore{Dir: cfg.Autonomy.SnapshotDir},
			State:    autonomy.FileStateStore{Dir: cfg.Autonomy.SnapshotDir},
			Alerts:   logAlertSink{},
		})
		if err != nil {
			log.Fatalf("configure autonomy reconciler: %v", err)
		}
		autonomyReconciler = reconciler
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
	if cfg.RulesSync.Enabled {
		if detectionEngine == nil {
			log.Fatal("rule sync requires DETECTION_RULES_PATH or demo detection enabled")
		}
		actualPath := strings.TrimSpace(cfg.RulesSync.ActualSnapshotPath)
		if actualPath == "" {
			actualPath = strings.TrimSpace(cfg.Autonomy.ActualSnapshotPath)
		}
		if actualPath == "" {
			actualPath = filepath.Join(cfg.Autonomy.SnapshotDir, "actual.json")
		}
		statePath := strings.TrimSpace(cfg.RulesSync.StatePath)
		if statePath == "" {
			statePath = filepath.Join(cfg.Autonomy.SnapshotDir, "rule-sync-state.json")
		}
		ruleSyncClient, err := rulesync.NewClient(
			cfg.RulesSync.ControlPlaneURL, cfg.Detection.TenantID, cfg.RegionID, 5*time.Second)
		if err != nil {
			log.Fatalf("configure rule sync client: %v", err)
		}
		ruleSyncClient.HTTP = newControlPlaneHTTPClient(5 * time.Second)
		ruleSyncClient.APIKey = controlPlaneAPIKey
		var ruleSyncAlerts rulesync.AlertSink
		if alertRuntime != nil {
			ruleSyncAlerts = &ruleSyncAlertSink{
				service:  alertRuntime.service,
				tenantID: cfg.Detection.TenantID, regionID: cfg.RegionID,
			}
		}
		ruleSyncWorker, err := rulesync.NewWorker(rulesync.Options{
			Client:             ruleSyncClient,
			Applier:            detectionEngine,
			BaseRules:          detectionEngine.Rules(),
			StatePath:          statePath,
			ActualSnapshotPath: actualPath,
			Alerts:             ruleSyncAlerts,
			Mappings:           normalizationRegistry,
		})
		if err != nil {
			log.Fatalf("configure rule sync worker: %v", err)
		}
		start("rule-sync", func(ctx context.Context) error {
			return ruleSyncWorker.Run(ctx, cfg.RulesSync.Interval)
		})
		log.Printf("rule sync enabled interval=%s controlPlane=%s actualSnapshot=%s",
			cfg.RulesSync.Interval, cfg.RulesSync.ControlPlaneURL, actualPath)
	}
	if cfg.Inspection.Enabled {
		inspectionDiskPaths := parseDiskPaths(cfg.Inspection.DiskPaths)
		if len(inspectionDiskPaths) == 0 {
			inspectionDiskPaths = parseDiskPaths(cfg.Alerting.DiskPaths)
		}
		inspectionCertTargets := make([]inspection.CertificateTarget, 0, 4)
		for _, target := range inspection.ParseCertTargets(cfg.Inspection.CertFiles) {
			inspectionCertTargets = append(inspectionCertTargets,
				inspection.CertificateTarget{Label: target.Label, CertFile: target.CertFile})
		}
		if cfg.Ingest.SyslogTLSCertFile != "" {
			inspectionCertTargets = append(inspectionCertTargets, inspection.CertificateTarget{
				Label: "syslog-tls", CertFile: cfg.Ingest.SyslogTLSCertFile,
			})
		}
		if cfg.Ingest.PullClientCertFile != "" {
			inspectionCertTargets = append(inspectionCertTargets, inspection.CertificateTarget{
				Label: "http-pull-client", CertFile: cfg.Ingest.PullClientCertFile,
			})
		}
		inspectionOptions := inspection.Options{
			TenantID: cfg.Detection.TenantID, RegionID: cfg.RegionID,
			ReportDir:   cfg.Inspection.ReportDir,
			CertTargets: inspectionCertTargets, CertWarning: cfg.Inspection.CertWarning,
			DiskPaths:            inspectionDiskPaths,
			DiskWarningRatio:     cfg.Inspection.DiskWarningRatio,
			DiskCriticalRatio:    cfg.Inspection.DiskCriticalRatio,
			BacklogWarnThreshold: cfg.Inspection.BacklogWarnThreshold,
			BacklogFailThreshold: cfg.Inspection.BacklogFailThreshold,
			BackupDir:            cfg.Inspection.BackupDir, BackupMaxAge: cfg.Inspection.BackupMaxAge,
			ReconcileProvider: func() (inspection.ReconcileSnapshot, bool) {
				if autonomyReconciler == nil {
					return inspection.ReconcileSnapshot{}, false
				}
				report := autonomyReconciler.LastReport()
				return inspection.ReconcileSnapshot{
					State: report.State, InSync: report.InSync, Diffs: len(report.Diffs),
					ConsecutiveFailures: report.ConsecutiveFailures, ReconciledAt: report.ReconciledAt,
				}, true
			},
		}
		if pool != nil && isUUID(cfg.Detection.TenantID) && isUUID(cfg.RegionID) {
			inspectionOptions.BacklogProvider = postgresBacklogProvider(
				pool, cfg.Detection.TenantID, cfg.RegionID)
			inspectionOptions.Audit = &inspectionAuditSink{writer: regionaudit.NewWriter(pool)}
		}
		inspectionService, err := inspection.NewService(inspectionOptions)
		if err != nil {
			log.Fatalf("configure daily inspection: %v", err)
		}
		inspectionHandler := inspection.NewHandler(inspectionService)
		mux.Handle("GET /api/v1/inspections/latest", inspectionHandler)
		mux.Handle("GET /api/v1/inspections/", inspectionHandler)
		mux.Handle("POST /api/v1/inspections:run", inspectionHandler)
		start("inspection-worker", func(ctx context.Context) error {
			return inspectionService.Run(ctx, cfg.Inspection.Interval,
				func(report inspection.Report) {
					log.Printf("inspection report generated id=%s date=%s overall=%s checks=%d",
						report.ReportID, report.Date, report.Overall, len(report.Checks))
				},
				func(err error) {
					log.Printf("inspection report failed: %v", err)
				})
		})
		log.Printf("daily inspection enabled interval=%s reportDir=%s",
			cfg.Inspection.Interval, cfg.Inspection.ReportDir)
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
		var listCacheSync *lists.RedisCacheSync
		if strings.TrimSpace(cfg.Lists.RedisAddr) != "" {
			redisPassword, err := readOptionalSecret(
				cfg.Lists.RedisPassword, cfg.Lists.RedisPasswordFile, "LISTS_REDIS_PASSWORD")
			if err != nil {
				log.Fatalf("configure lists redis password: %v", err)
			}
			listCacheSync, err = lists.NewRedisCacheSync(
				cfg.Lists.RedisAddr, string(redisPassword), cfg.Lists.RedisDB)
			if err != nil {
				log.Fatalf("configure lists redis cache sync: %v", err)
			}
		}
		listOptions := lists.Options{
			RegionKeyID: lists.RegionKeyResolver(regionKeyID, regionKeyIDs),
			Audit:       listAudit,
			CacheSize:   cfg.Lists.CacheSize,
		}
		if listCacheSync != nil {
			listOptions.CacheSync = listCacheSync
		}
		listService, err = lists.NewService(listStore, kms, listOptions)
		if err != nil {
			log.Fatalf("configure lists service: %v", err)
		}
		if listCacheSync != nil {
			cacheSync := listCacheSync
			serviceRef := listService
			start("lists-cache-redis", func(ctx context.Context) error {
				return cacheSync.Run(ctx, serviceRef.InvalidateCachedIndex)
			})
		}
		if isUUID(cfg.Detection.TenantID) && isUUID(cfg.RegionID) {
			reclaimScope := lists.Scope{TenantID: cfg.Detection.TenantID, RegionID: cfg.RegionID}
			serviceRef := listService
			start("lists-expiry-reclaim", func(runCtx context.Context) error {
				ticker := time.NewTicker(30 * time.Second)
				defer ticker.Stop()
				reclaim := func() {
					if _, err := serviceRef.ReclaimExpired(runCtx, reclaimScope, "system"); err != nil && runCtx.Err() == nil {
						log.Printf("lists expiry reclaim failed: %v", err)
					}
				}
				reclaim()
				for {
					select {
					case <-runCtx.Done():
						return nil
					case <-ticker.C:
						reclaim()
					}
				}
			})
		}
		if detectionEngine != nil && isUUID(cfg.Detection.TenantID) && isUUID(cfg.RegionID) {
			catalog := lists.NewDetectionCatalog(listService, lists.Scope{
				TenantID: cfg.Detection.TenantID, RegionID: cfg.RegionID,
			})
			if err := catalog.Refresh(ctx); err != nil {
				log.Printf("initial list detection catalog refresh failed: %v", err)
			}
			detectionEngine.SetListCatalog(catalog)
			start("lists-detection-catalog", func(runCtx context.Context) error {
				ticker := time.NewTicker(15 * time.Second)
				defer ticker.Stop()
				for {
					select {
					case <-runCtx.Done():
						return nil
					case <-ticker.C:
						if err := catalog.Refresh(runCtx); err != nil && runCtx.Err() == nil {
							log.Printf("list detection catalog refresh failed: %v", err)
						}
					}
				}
			})
		}
		listHandler := lists.NewHandler(listService)
		mux.Handle("/api/v1/lists", listHandler)
		mux.Handle("/api/v1/lists/", listHandler)
		log.Printf("lists endpoints enabled (%s; V12/V15 migrations; local LRU=%d redis=%t)",
			storeMode, cfg.Lists.CacheSize, listCacheSync != nil)
	}
	if cfg.AutoBlock.Enabled {
		if listService == nil {
			log.Fatal("auto-block requires LISTS_ENABLED=true")
		}
		autoBlockConfig, err := autoblock.ParseConfig(
			cfg.AutoBlock.ListID, cfg.AutoBlock.Field, cfg.AutoBlock.TTL,
			cfg.AutoBlock.Compliance, cfg.AutoBlock.ThreatRulePrefixes,
			cfg.AutoBlock.BehaviorAnomaly, cfg.AutoBlock.Enabled)
		if err != nil {
			log.Fatalf("configure auto-block: %v", err)
		}
		autoBlockService, err := autoblock.NewService(autoBlockConfig, listService,
			cfg.Detection.TenantID, cfg.RegionID, log.Default(), time.Now)
		if err != nil {
			log.Fatalf("configure auto-block service: %v", err)
		}
		if detectionRuntime != nil {
			detectionRuntime.SetResultObserver(autoBlockService)
		}
		if behaviorSink != nil {
			behaviorSink.SetAnomalyObserver(autoBlockService)
		}
		log.Printf("auto-block enabled list=%s field=%s ttl=%s compliance=%t threatRulePrefixes=%v behaviorAnomaly=%t",
			autoBlockConfig.ListID, autoBlockConfig.Field, autoBlockConfig.TTL,
			autoBlockConfig.Compliance, autoBlockConfig.ThreatRulePrefixes, autoBlockConfig.BehaviorAnomaly)
	}
	if cfg.Datasource.Enabled {
		var dsStore datasource.Store = datasource.NewMemoryStore()
		var dsAudit datasource.AuditAppender
		storeKind := "memory"
		if pool != nil {
			dsStore = datasource.NewPostgresStore(pool)
			dsAudit = regionaudit.NewWriter(pool)
			storeKind = "postgres"
		}
		dsService, err := datasource.NewService(dsStore, datasource.Options{
			Audit:       dsAudit,
			HTTPTimeout: cfg.Datasource.HTTPTimeout,
			Handler:     processor,
		})
		if err != nil {
			log.Fatalf("configure datasource service: %v", err)
		}
		dsHandler := datasource.NewHandler(dsService)
		mux.Handle("/api/v1/datasources", dsHandler)
		mux.Handle("/api/v1/datasources/", dsHandler)
		mux.Handle("/api/v1/tasks/", dsHandler)
		if isUUID(cfg.Detection.TenantID) && isUUID(cfg.RegionID) {
			dsScope := datasource.Scope{TenantID: cfg.Detection.TenantID, RegionID: cfg.RegionID}
			start("datasource-scheduler", func(ctx context.Context) error {
				return dsService.RunScheduler(ctx, dsScope, cfg.Datasource.SchedulerInterval)
			})
		}
		log.Printf("datasource endpoints enabled (%s; V20 migrations) scheduler_interval=%s http_timeout=%s",
			storeKind, cfg.Datasource.SchedulerInterval, cfg.Datasource.HTTPTimeout)
	}
	if pool != nil {
		var fpUnblocker falsepositive.ListUnblocker
		if listService != nil {
			fpUnblocker = &listUnblockAdapter{service: listService}
		}
		var fpAlertCloser falsepositive.AlertCloser
		if alertRuntime != nil {
			fpAlertCloser = &relatedAlertCloserAdapter{service: alertRuntime.service}
		}
		fpService, err := falsepositive.NewService(falsepositive.NewPostgresStore(pool), falsepositive.Options{
			Audit:       falsepositive.NewPostgresAuditSink(pool),
			Unblocker:   fpUnblocker,
			AlertCloser: fpAlertCloser,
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
		Handler:           observability.Middleware(logger, httpMetrics.Wrap(emergency.ReadOnlyMiddleware(mux, emergencyGuard))),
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

// buildMaskPolicy 校验并构造 FR-NRM-02 对外视图脱敏策略；非法配置 fail-closed。
func buildMaskPolicy(cfg config.Config) (l3.MaskPolicy, error) {
	placeholder := cfg.L3.MaskPlaceholder
	if placeholder == "" {
		placeholder = l3.DefaultMaskPolicy().Placeholder
	}
	return l3.ParseMaskPolicy(
		placeholder,
		cfg.L3.MaskHostnamePrefix, cfg.L3.MaskHostnameSuffix,
		cfg.L3.MaskIPv4Octets, cfg.L3.MaskIPv6Segments,
		cfg.L3.MaskMacOctets, cfg.L3.MaskAccountChars,
	)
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

func configureIngestPlugins(cfg config.Config, manager *plugin.Manager) error {
	syslogConfigured := cfg.Ingest.SyslogUDPAddr != "" || cfg.Ingest.SyslogTCPAddr != "" || cfg.Ingest.SyslogTLSAddr != ""
	syslogFiles := cfg.Ingest.SyslogTLSCertFile != "" || cfg.Ingest.SyslogTLSKeyFile != "" || cfg.Ingest.SyslogTLSClientCAFile != ""
	if !syslogConfigured && syslogFiles {
		return fmt.Errorf("INGEST_SYSLOG_TLS_ADDR is required when syslog TLS files are configured")
	}
	if syslogConfigured {
		if err := manager.Load("syslog", map[string]any{
			"udpAddr": cfg.Ingest.SyslogUDPAddr, "tcpAddr": cfg.Ingest.SyslogTCPAddr,
			"tlsAddr": cfg.Ingest.SyslogTLSAddr, "sourceId": cfg.Ingest.SyslogSourceID,
			"tlsCertFile": cfg.Ingest.SyslogTLSCertFile, "tlsKeyFile": cfg.Ingest.SyslogTLSKeyFile,
			"tlsClientCAFile": cfg.Ingest.SyslogTLSClientCAFile,
		}, true); err != nil {
			return err
		}
	}
	pullTLS := cfg.Ingest.PullCAFile != "" || cfg.Ingest.PullClientCertFile != "" || cfg.Ingest.PullClientKeyFile != ""
	if cfg.Ingest.PullURL == "" && pullTLS {
		return fmt.Errorf("INGEST_PULL_URL is required when pull TLS files are configured")
	}
	if cfg.Ingest.PullURL != "" {
		if err := manager.Load("http_pull", map[string]any{
			"id": cfg.Ingest.PullSourceID, "url": cfg.Ingest.PullURL,
			"interval": cfg.Ingest.PullInterval.String(), "timeout": cfg.Ingest.HTTPTimeout.String(),
			"requireTls": cfg.Ingest.PullRequireTLS, "caFile": cfg.Ingest.PullCAFile,
			"clientCertFile": cfg.Ingest.PullClientCertFile, "clientKeyFile": cfg.Ingest.PullClientKeyFile,
		}, true); err != nil {
			return err
		}
	}
	webhookConfigured := strings.TrimSpace(cfg.Ingest.WebhookAddr) != ""
	webhookTLS := cfg.Ingest.WebhookTLSCertFile != "" || cfg.Ingest.WebhookTLSKeyFile != "" || cfg.Ingest.WebhookTLSClientCA != ""
	if !webhookConfigured && webhookTLS {
		return fmt.Errorf("INGEST_WEBHOOK_ADDR is required when webhook TLS files are configured")
	}
	if webhookConfigured {
		if strings.TrimSpace(cfg.Ingest.WebhookToken) == "" {
			return fmt.Errorf("INGEST_WEBHOOK_TOKEN is required when INGEST_WEBHOOK_ADDR is configured")
		}
		if err := manager.Load("webhook", map[string]any{
			"addr": cfg.Ingest.WebhookAddr, "path": cfg.Ingest.WebhookPath,
			"sourceId": cfg.Ingest.WebhookSourceID, "sourceType": ingest.SourceTypeHTTPPush,
			"token": cfg.Ingest.WebhookToken, "maxBodyBytes": cfg.Ingest.WebhookMaxBodyBytes,
			"tlsCertFile": cfg.Ingest.WebhookTLSCertFile, "tlsKeyFile": cfg.Ingest.WebhookTLSKeyFile,
			"tlsClientCAFile": cfg.Ingest.WebhookTLSClientCA,
		}, true); err != nil {
			return err
		}
	}
	if err := loadProcessPlugins(cfg.Ingest.ProcessPluginsFile, manager); err != nil {
		return err
	}
	dhcpConfigured := strings.TrimSpace(cfg.Ingest.DHCPUDPAddr) != ""
	if dhcpConfigured {
		if err := manager.Load("dhcp", map[string]any{
			"udpAddr": cfg.Ingest.DHCPUDPAddr, "sourceId": cfg.Ingest.DHCPSourceID,
			"sourceType": ingest.SourceTypeDHCP,
		}, true); err != nil {
			return err
		}
	}
	dnsConfigured := strings.TrimSpace(cfg.Ingest.DNSUDPAddr) != "" || strings.TrimSpace(cfg.Ingest.DNSTCPAddr) != ""
	if dnsConfigured {
		if err := manager.Load("dns", map[string]any{
			"udpAddr": cfg.Ingest.DNSUDPAddr, "tcpAddr": cfg.Ingest.DNSTCPAddr,
			"sourceId": cfg.Ingest.DNSSourceID, "sourceType": ingest.SourceTypeDNS,
		}, true); err != nil {
			return err
		}
	}
	radiusConfigured := strings.TrimSpace(cfg.Ingest.RadiusUDPAddr) != ""
	if radiusConfigured {
		if strings.TrimSpace(cfg.Ingest.RadiusSecret) == "" {
			return fmt.Errorf("INGEST_RADIUS_SECRET is required when INGEST_RADIUS_UDP_ADDR is configured")
		}
		if err := manager.Load("radius", map[string]any{
			"udpAddr": cfg.Ingest.RadiusUDPAddr, "secret": cfg.Ingest.RadiusSecret,
			"sourceId": cfg.Ingest.RadiusSourceID, "sourceType": ingest.SourceTypeRADIUS,
		}, true); err != nil {
			return err
		}
	}
	snmpConfigured := strings.TrimSpace(cfg.Ingest.SNMPUDPAddr) != ""
	if snmpConfigured {
		if err := manager.Load("snmp", map[string]any{
			"udpAddr": cfg.Ingest.SNMPUDPAddr, "community": cfg.Ingest.SNMPCommunity,
			"v3User":           cfg.Ingest.SNMPV3User,
			"v3AuthProtocol":   cfg.Ingest.SNMPV3AuthProtocol,
			"v3AuthPassphrase": cfg.Ingest.SNMPV3AuthPassphrase,
			"v3PrivProtocol":   cfg.Ingest.SNMPV3PrivProtocol,
			"v3PrivPassphrase": cfg.Ingest.SNMPV3PrivPassphrase,
			"sourceId":         cfg.Ingest.SNMPSourceID,
			"sourceType":       ingest.SourceTypeSNMP,
		}, true); err != nil {
			return err
		}
	}
	flowConfigured := strings.TrimSpace(cfg.Ingest.FlowUDPAddr) != ""
	if flowConfigured {
		if err := manager.Load("flow", map[string]any{
			"udpAddr": cfg.Ingest.FlowUDPAddr, "sourceId": cfg.Ingest.FlowSourceID,
			"sourceType": ingest.SourceTypeFlow,
		}, true); err != nil {
			return err
		}
	}
	tacacsConfigured := strings.TrimSpace(cfg.Ingest.TacacsTCPAddr) != ""
	if tacacsConfigured {
		if strings.TrimSpace(cfg.Ingest.TacacsSecret) == "" {
			return fmt.Errorf("INGEST_TACACS_SECRET is required when INGEST_TACACS_TCP_ADDR is configured")
		}
		if err := manager.Load("tacacs", map[string]any{
			"tcpAddr": cfg.Ingest.TacacsTCPAddr, "secret": cfg.Ingest.TacacsSecret,
			"sourceId": cfg.Ingest.TacacsSourceID, "sourceType": ingest.SourceTypeTACACS,
		}, true); err != nil {
			return err
		}
	}
	promPullConfigured := strings.TrimSpace(cfg.Ingest.PrometheusPullURL) != ""
	if promPullConfigured {
		if err := manager.Load("prometheus_pull", map[string]any{
			"url": cfg.Ingest.PrometheusPullURL, "interval": cfg.Ingest.PrometheusPullInterval.String(),
			"timeout":    cfg.Ingest.PrometheusPullTimeout.String(),
			"sourceId":   cfg.Ingest.PrometheusPullSourceID,
			"sourceType": ingest.SourceTypePrometheus,
		}, true); err != nil {
			return err
		}
	}
	promWriteConfigured := strings.TrimSpace(cfg.Ingest.PrometheusWriteAddr) != ""
	promWriteTLS := cfg.Ingest.PrometheusWriteTLSCertFile != "" || cfg.Ingest.PrometheusWriteTLSKeyFile != "" ||
		cfg.Ingest.PrometheusWriteTLSClientCA != ""
	if !promWriteConfigured && promWriteTLS {
		return fmt.Errorf("INGEST_PROMETHEUS_WRITE_ADDR is required when prometheus write TLS files are configured")
	}
	if promWriteConfigured {
		if strings.TrimSpace(cfg.Ingest.PrometheusWriteToken) == "" {
			return fmt.Errorf("INGEST_PROMETHEUS_WRITE_TOKEN is required when INGEST_PROMETHEUS_WRITE_ADDR is configured")
		}
		if err := manager.Load("prometheus_write", map[string]any{
			"addr": cfg.Ingest.PrometheusWriteAddr, "path": cfg.Ingest.PrometheusWritePath,
			"token":           cfg.Ingest.PrometheusWriteToken,
			"maxBodyBytes":    cfg.Ingest.PrometheusWriteMaxBodyBytes,
			"sourceId":        cfg.Ingest.PrometheusWriteSourceID,
			"sourceType":      ingest.SourceTypePrometheus,
			"tlsCertFile":     cfg.Ingest.PrometheusWriteTLSCertFile,
			"tlsKeyFile":      cfg.Ingest.PrometheusWriteTLSKeyFile,
			"tlsClientCAFile": cfg.Ingest.PrometheusWriteTLSClientCA,
		}, true); err != nil {
			return err
		}
	}
	otelConfigured := strings.TrimSpace(cfg.Ingest.OTelAddr) != "" || strings.TrimSpace(cfg.Ingest.OTelGrpcAddr) != ""
	otelTLS := cfg.Ingest.OTelTLSCertFile != "" || cfg.Ingest.OTelTLSKeyFile != "" || cfg.Ingest.OTelTLSClientCA != ""
	if !otelConfigured && otelTLS {
		return fmt.Errorf("INGEST_OTEL_ADDR or INGEST_OTEL_GRPC_ADDR is required when otel TLS files are configured")
	}
	if otelConfigured {
		if strings.TrimSpace(cfg.Ingest.OTelToken) == "" {
			return fmt.Errorf("INGEST_OTEL_TOKEN is required when INGEST_OTEL_ADDR or INGEST_OTEL_GRPC_ADDR is configured")
		}
		if err := manager.Load("otel_http", map[string]any{
			"addr": cfg.Ingest.OTelAddr, "grpcAddr": cfg.Ingest.OTelGrpcAddr, "token": cfg.Ingest.OTelToken,
			"maxBodyBytes": cfg.Ingest.OTelMaxBodyBytes, "sourceId": cfg.Ingest.OTelSourceID,
			"sourceType":      ingest.SourceTypeOTel,
			"tlsCertFile":     cfg.Ingest.OTelTLSCertFile,
			"tlsKeyFile":      cfg.Ingest.OTelTLSKeyFile,
			"tlsClientCAFile": cfg.Ingest.OTelTLSClientCA,
		}, true); err != nil {
			return err
		}
	}
	influxConfigured := strings.TrimSpace(cfg.Ingest.InfluxAddr) != ""
	influxTLS := cfg.Ingest.InfluxTLSCertFile != "" || cfg.Ingest.InfluxTLSKeyFile != "" || cfg.Ingest.InfluxTLSClientCA != ""
	if !influxConfigured && influxTLS {
		return fmt.Errorf("INGEST_INFLUX_ADDR is required when influx TLS files are configured")
	}
	if influxConfigured {
		if strings.TrimSpace(cfg.Ingest.InfluxToken) == "" {
			return fmt.Errorf("INGEST_INFLUX_TOKEN is required when INGEST_INFLUX_ADDR is configured")
		}
		if err := manager.Load("influx_write", map[string]any{
			"addr": cfg.Ingest.InfluxAddr, "path": cfg.Ingest.InfluxPath,
			"token": cfg.Ingest.InfluxToken, "maxBodyBytes": cfg.Ingest.InfluxMaxBodyBytes,
			"sourceId": cfg.Ingest.InfluxSourceID, "sourceType": ingest.SourceTypeInflux,
			"tlsCertFile": cfg.Ingest.InfluxTLSCertFile, "tlsKeyFile": cfg.Ingest.InfluxTLSKeyFile,
			"tlsClientCAFile": cfg.Ingest.InfluxTLSClientCA,
		}, true); err != nil {
			return err
		}
	}
	fluentConfigured := strings.TrimSpace(cfg.Ingest.FluentTCPAddr) != ""
	fluentTLS := cfg.Ingest.FluentTLSCertFile != "" || cfg.Ingest.FluentTLSKeyFile != "" || cfg.Ingest.FluentTLSClientCA != ""
	if !fluentConfigured && fluentTLS {
		return fmt.Errorf("INGEST_FLUENT_TCP_ADDR is required when fluent TLS files are configured")
	}
	if fluentConfigured {
		if err := manager.Load("fluent_forward", map[string]any{
			"addr": cfg.Ingest.FluentTCPAddr, "sourceId": cfg.Ingest.FluentSourceID,
			"maxFrameBytes":   cfg.Ingest.FluentMaxFrameBytes,
			"readTimeout":     cfg.Ingest.FluentReadTimeout.String(),
			"sourceType":      ingest.SourceTypeFluent,
			"tlsCertFile":     cfg.Ingest.FluentTLSCertFile,
			"tlsKeyFile":      cfg.Ingest.FluentTLSKeyFile,
			"tlsClientCAFile": cfg.Ingest.FluentTLSClientCA,
		}, true); err != nil {
			return err
		}
	}
	beatsConfigured := strings.TrimSpace(cfg.Ingest.BeatsTCPAddr) != ""
	beatsTLS := cfg.Ingest.BeatsTLSCertFile != "" || cfg.Ingest.BeatsTLSKeyFile != "" || cfg.Ingest.BeatsTLSClientCA != ""
	if !beatsConfigured && beatsTLS {
		return fmt.Errorf("INGEST_BEATS_TCP_ADDR is required when beats TLS files are configured")
	}
	if beatsConfigured {
		beatsAckFlush := cfg.Ingest.BeatsAckFlush
		if beatsAckFlush <= 0 {
			beatsAckFlush = 100 * time.Millisecond
		}
		beatsMaxUnacked := cfg.Ingest.BeatsMaxUnacked
		if beatsMaxUnacked <= 0 {
			beatsMaxUnacked = 1024
		}
		if err := manager.Load("beats", map[string]any{
			"addr": cfg.Ingest.BeatsTCPAddr, "sourceId": cfg.Ingest.BeatsSourceID,
			"maxFrameBytes":    cfg.Ingest.BeatsMaxFrameBytes,
			"readTimeout":      cfg.Ingest.BeatsReadTimeout.String(),
			"ackFlushInterval": beatsAckFlush.String(),
			"maxUnackedFrames": beatsMaxUnacked,
			"sourceType":       ingest.SourceTypeBeats,
			"tlsCertFile":      cfg.Ingest.BeatsTLSCertFile,
			"tlsKeyFile":       cfg.Ingest.BeatsTLSKeyFile,
			"tlsClientCAFile":  cfg.Ingest.BeatsTLSClientCA,
		}, true); err != nil {
			return err
		}
	}
	if !syslogConfigured && cfg.Ingest.PullURL == "" && !webhookConfigured && !dhcpConfigured &&
		!dnsConfigured && !radiusConfigured && !snmpConfigured && !flowConfigured && !tacacsConfigured &&
		!promPullConfigured && !promWriteConfigured && !otelConfigured && !influxConfigured &&
		!fluentConfigured && !beatsConfigured && strings.TrimSpace(cfg.Ingest.ProcessPluginsFile) == "" {
		log.Print("no ingest source configured; only health and stats endpoints are active")
	}
	for _, info := range manager.List() {
		log.Printf("ingest plugin loaded name=%s status=%s", info.Name, info.Status)
	}
	return nil
}

type processPluginDefinition struct {
	Name    string         `json:"name"`
	Command string         `json:"command"`
	Args    []string       `json:"args,omitempty"`
	Enabled *bool          `json:"enabled,omitempty"`
	Config  map[string]any `json:"config,omitempty"`
}

func loadProcessPlugins(path string, manager *plugin.Manager) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read process plugin file: %w", err)
	}
	var definitions []processPluginDefinition
	if err := json.Unmarshal(raw, &definitions); err != nil {
		return fmt.Errorf("decode process plugin file: %w", err)
	}
	for _, def := range definitions {
		name := strings.TrimSpace(def.Name)
		command := strings.TrimSpace(def.Command)
		if name == "" || command == "" {
			return errors.New("process plugin definition requires name and command")
		}
		args := append([]string(nil), def.Args...)
		if err := manager.Register(name, func() plugin.Plugin {
			return plugin.NewProcessPlugin(command, args, log.Default())
		}); err != nil {
			return err
		}
		enabled := true
		if def.Enabled != nil {
			enabled = *def.Enabled
		}
		if err := manager.Load(name, def.Config, enabled); err != nil {
			return err
		}
	}
	return nil
}

type enforcementRuntime struct {
	consumer        *enforcement.KafkaResultConsumer
	commandStore    *enforcement.PostgresCommandStore
	snapshotService *enforcement.ConfigSnapshotService
	approvalHandler http.Handler
	worker          func(context.Context) error
}

func kafkaSecuritySettings(d config.Delivery) kafkaauth.Settings {
	return kafkaauth.Settings{
		SecurityProtocol:  d.KafkaSecurityProtocol,
		SASLMechanism:     d.KafkaSASLMechanism,
		SASLUsername:      d.KafkaSASLUsername,
		SASLPassword:      d.KafkaSASLPassword,
		SASLPasswordFile:  d.KafkaSASLPasswordFile,
		TLSCAFile:         d.KafkaTLSCAFile,
		TLSCAPEM:          d.KafkaTLSCAPEM,
		TLSClientCertFile: d.KafkaTLSClientCertFile,
		TLSClientKeyFile:  d.KafkaTLSClientKeyFile,
		TLSServerName:     d.KafkaTLSServerName,
	}
}

func buildEnforcement(cfg config.Config, pool *pgxpool.Pool, stats *enforcement.Stats, admissionAdapter enforcement.Adapter, emergencyStop enforcement.EmergencyStopGuard) (*enforcementRuntime, error) {
	if !cfg.Enforcement.Enabled || pool == nil || cfg.Delivery.KafkaBrokers == "" || cfg.Detection.RulesPath == "" {
		return nil, nil
	}
	kafkaSecurity, err := kafkaauth.Build(kafkaSecuritySettings(cfg.Delivery))
	if err != nil {
		return nil, fmt.Errorf("configure kafka security: %w", err)
	}
	if cfg.Enforcement.RequiredApprovers != 1 && cfg.Enforcement.RequiredApprovers != 2 {
		return nil, fmt.Errorf("ENFORCEMENT_APPROVAL_REQUIRED_APPROVERS must be 1 or 2, got %d", cfg.Enforcement.RequiredApprovers)
	}
	scope := enforcement.CommandScope{TenantID: cfg.Detection.TenantID, RegionID: cfg.RegionID}
	adapter, err := enforcement.DefaultAdapterRegistry().Build(cfg.Enforcement.Adapter, enforcement.AdapterDeps{
		SimulatorReadbackDrift: cfg.Enforcement.SimulatorReadbackDrift,
		SimulatorFault:         cfg.Enforcement.SimulatorFault,
		SimulatorFaultTimes:    cfg.Enforcement.SimulatorFaultTimes,
		SimulatorFaultDevice:   cfg.Enforcement.SimulatorFaultDevice,
		Admission:              admissionAdapter,
		VRPConfig:              enforcement.VRPConfigFromEnv(),
		VRPAudit:               enforcement.NewPostgresVRPAuditSink(pool, scope),
	})
	if err != nil {
		return nil, err
	}
	commandStore := enforcement.NewPostgresCommandStore(pool)
	auditWriter := enforcement.NewPostgresAuditWriter(pool)
	snapshotService := enforcement.NewConfigSnapshotService(
		adapter, enforcement.NewPostgresSnapshotStore(pool), auditWriter)
	orchestrator := enforcement.NewOrchestrator(adapter,
		enforcement.WithPersistentCommandStore(commandStore),
		enforcement.WithConfigSnapshotRecorder(snapshotService),
		enforcement.WithMaxAttempts(cfg.Enforcement.MaxAttempts),
		enforcement.WithBaseBackoff(cfg.Enforcement.Backoff),
		enforcement.WithCommandLease(cfg.Enforcement.CommandLease),
		enforcement.WithCircuitBreaker(enforcement.NewCircuitBreaker(
			enforcement.WithCircuitFailureThreshold(cfg.Enforcement.CircuitFailureThreshold),
			enforcement.WithCircuitOpenTimeout(cfg.Enforcement.CircuitOpenTimeout),
		)),
		enforcement.WithStats(stats))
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
	approvals := enforcement.NewApprovalService(commandStore, orchestrator, auditWriter, policy, nil)
	processor := enforcement.NewResultProcessor(orchestrator, scope, enforcement.ResultProcessorOptions{
		BlockTarget:   cfg.Enforcement.BlockTarget,
		Audit:         auditWriter,
		ApprovalAudit: auditWriter,
		Policy:        policy,
		EmergencyStop: emergencyStop,
		ShadowMode:    cfg.Detection.ShadowMode,
	})
	worker := func(ctx context.Context) error {
		interval := cfg.Enforcement.WorkerInterval
		if interval <= 0 {
			interval = 2 * time.Second
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		// 未审计终态核对需扫描全部终态动作并逐一查审计链，随动作总量增长开销线性上升；
		// 与 200ms 处置领取解耦为低频核对（首次启动立即执行），避免稳态下占用 Postgres CPU。
		const unauditedSweepInterval = 10 * time.Second
		var lastUnauditedSweep time.Time
		sweep := func() {
			processed, err := orchestrator.RecoverPendingInScope(ctx, scope)
			if err != nil && ctx.Err() == nil {
				log.Printf("enforcement worker recover pending failed: %v", err)
			}
			// 工作循环领取并执行到终态的命令立即写终态审计，避免依赖低频未审计核对产生审计滞后。
			for _, command := range processed {
				if !command.State.Terminal() {
					continue
				}
				if auditErr := auditWriter.RecordCommand(ctx, command); auditErr != nil && ctx.Err() == nil {
					log.Printf("enforcement worker audit terminal failed command=%s error=%v",
						command.Action.CommandID, auditErr)
				}
			}
			if _, err := approvals.Expire(ctx, scope); err != nil && ctx.Err() == nil {
				log.Printf("enforcement worker expire approvals failed: %v", err)
			}
			now := time.Now()
			if !lastUnauditedSweep.IsZero() && now.Sub(lastUnauditedSweep) < unauditedSweepInterval {
				return
			}
			lastUnauditedSweep = now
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
		consumer: enforcement.NewKafkaResultConsumerWithSecurity(strings.Split(cfg.Delivery.KafkaBrokers, ","),
			cfg.Delivery.Topic, cfg.Enforcement.ConsumerGroup, processor, kafkaSecurity),
		commandStore:    commandStore,
		snapshotService: snapshotService,
		approvalHandler: enforcement.NewActionApprovalHandler(approvals),
		worker:          worker,
	}, nil
}

type alertingRuntime struct {
	service            *alerting.Service
	maintenanceHandler http.Handler
	suppressionHandler http.Handler
	worker             func(context.Context) error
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
			DeviceIDHash: row.DeviceIDHash, RuleID: row.RuleID,
			ActionType: row.ActionType, Message: row.Message, At: row.At,
		})
	}
	return alerts, nil
}

func buildAlerting(
	cfg config.Config,
	pool *pgxpool.Pool,
	enforcementStore func() *enforcement.PostgresCommandStore,
	ingestSnapshot func() ingest.StatsSnapshot,
	platformSnapshot func(context.Context) alerting.PlatformHealthSnapshot,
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
	emailPassword, err := readOptionalSecret(
		cfg.Alerting.EmailPassword, cfg.Alerting.EmailPasswordFile, "ALERT_EMAIL_PASSWORD")
	if err != nil {
		return nil, err
	}
	smsSecret, err := readOptionalSecret(cfg.Alerting.SMSSecret, cfg.Alerting.SMSSecretFile, "ALERT_SMS_SECRET")
	if err != nil {
		return nil, err
	}
	imSecret, err := readOptionalSecret(cfg.Alerting.IMSecret, cfg.Alerting.IMSecretFile, "ALERT_IM_SECRET")
	if err != nil {
		return nil, err
	}
	templatesRaw := cfg.Alerting.NotifyTemplates
	if cfg.Alerting.NotifyTemplatesFile != "" {
		if strings.TrimSpace(templatesRaw) != "" {
			return nil, errors.New("alerting: ALERT_NOTIFY_TEMPLATES 与 ALERT_NOTIFY_TEMPLATES_FILE 不能同时设置")
		}
		raw, err := os.ReadFile(cfg.Alerting.NotifyTemplatesFile)
		if err != nil {
			return nil, fmt.Errorf("alerting: read notification templates file: %w", err)
		}
		templatesRaw = string(raw)
	}
	notificationTemplates, err := alerting.ParseNotificationTemplates(templatesRaw)
	if err != nil {
		return nil, err
	}
	logAdapter := alerting.NewLogAdapter(log.Default())
	logAdapter.Template = notificationTemplates.For("log")
	adapters := map[string]alerting.NotificationAdapter{"log": logAdapter}
	if strings.TrimSpace(cfg.Alerting.WebhookURL) != "" {
		webhook := alerting.NewWebhookAdapter(cfg.Alerting.WebhookURL, cfg.Alerting.WebhookTimeout)
		webhook.Secret = webhookSecret
		webhook.Template = notificationTemplates.For("webhook")
		adapters["webhook"] = webhook
	}
	if strings.TrimSpace(cfg.Alerting.EmailSMTPAddr) != "" {
		if strings.TrimSpace(cfg.Alerting.EmailFrom) == "" || strings.TrimSpace(cfg.Alerting.EmailTo) == "" {
			return nil, errors.New("alerting: ALERT_EMAIL_FROM 与 ALERT_EMAIL_TO 在配置 ALERT_EMAIL_SMTP_ADDR 时必填")
		}
		recipients := make([]string, 0, 4)
		for _, part := range strings.Split(cfg.Alerting.EmailTo, ",") {
			if address := strings.TrimSpace(part); address != "" {
				recipients = append(recipients, address)
			}
		}
		email := alerting.NewEmailAdapter(
			cfg.Alerting.EmailSMTPAddr, cfg.Alerting.EmailFrom, recipients,
			cfg.Alerting.EmailUsername, emailPassword, cfg.Alerting.EmailTimeout)
		email.Template = notificationTemplates.For("email")
		adapters["email"] = email
	}
	if strings.TrimSpace(cfg.Alerting.SMSURL) != "" {
		sms := alerting.NewChannelWebhookAdapter("sms", cfg.Alerting.SMSURL, cfg.Alerting.SMSTimeout)
		sms.Secret = smsSecret
		sms.Template = notificationTemplates.For("sms")
		adapters["sms"] = sms
	}
	if strings.TrimSpace(cfg.Alerting.IMURL) != "" {
		im := alerting.NewChannelWebhookAdapter("im", cfg.Alerting.IMURL, cfg.Alerting.IMTimeout)
		im.Secret = imSecret
		im.Template = notificationTemplates.For("im")
		adapters["im"] = im
	}
	order := parseNotifyChannels(cfg.Alerting.NotifyChannels)
	if len(order) == 0 {
		for _, name := range []string{"webhook", "email", "sms", "im"} {
			if _, ok := adapters[name]; ok {
				order = append(order, name)
			}
		}
		order = append(order, "log")
	} else {
		for _, name := range order {
			if _, ok := adapters[name]; !ok {
				return nil, fmt.Errorf("alerting: 通知渠道 %q 未配置", name)
			}
		}
		if !containsString(order, "log") {
			order = append(order, "log")
		}
	}
	selected := make([]alerting.NotificationAdapter, 0, len(order))
	for _, name := range order {
		selected = append(selected, adapters[name])
	}
	primary := alerting.NotificationAdapter(&alerting.ChainAdapter{Adapters: selected})
	fallback := alerting.NotificationAdapter(logAdapter)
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
	firstTargets, secondTargets, err := alerting.ParseEscalationTargets(cfg.Alerting.EscalationTargets)
	if err != nil {
		return nil, err
	}
	firstChannels, secondChannels, err := alerting.ParseEscalationChannels(cfg.Alerting.EscalationChannels)
	if err != nil {
		return nil, err
	}
	service := alerting.NewService(store, regionaudit.NewWriter(pool), alerting.ServiceOptions{
		EscalationPolicy: alerting.EscalationPolicy{
			Thresholds: map[alerting.Level]time.Duration{
				alerting.LevelCritical: cfg.Alerting.EscalateCritical,
				alerting.LevelHigh:     cfg.Alerting.EscalateHigh,
			},
			SecondThresholds: map[alerting.Level]time.Duration{
				alerting.LevelCritical: cfg.Alerting.EscalateCriticalSecond,
				alerting.LevelHigh:     cfg.Alerting.EscalateHighSecond,
			},
			Targets:        firstTargets,
			SecondTargets:  secondTargets,
			Channels:       firstChannels,
			SecondChannels: secondChannels,
		},
		NotificationPolicy: alerting.NotificationPolicy{
			MaxAttempts: cfg.Alerting.NotifyMaxAttempts,
			BaseBackoff: cfg.Alerting.NotifyBackoff,
		},
		CapacityPolicy: alerting.CapacityPolicy{
			BackpressureThreshold: cfg.Alerting.CapacityBackpressureThreshold,
			DeadLetterThreshold:   cfg.Alerting.CapacityDeadLetterThreshold,
		},
		PlatformOps: alerting.PlatformOpsPolicy{
			DiskWarningRatio:    cfg.Alerting.DiskWarningRatio,
			DiskCriticalRatio:   cfg.Alerting.DiskCriticalRatio,
			ErrorRateThreshold:  cfg.Alerting.ErrorRateThreshold,
			ErrorRateMinSamples: nonNegativeUint64(cfg.Alerting.ErrorRateMinSamples),
			Interval:            cfg.Alerting.PlatformOpsInterval,
		},
		MaintenanceWindows: maintenanceWindows,
		WindowStore:        store,
		SuppressionRules:   store,
		PrimaryAdapter:     primary, FallbackAdapter: fallback,
		WorkerID: cfg.RegionID + "-alert-worker",
	})
	maintenanceHandler := alerting.NewMaintenanceWindowHandler(
		alerting.NewMaintenanceWindowService(store, regionaudit.NewWriter(pool), time.Now))
	suppressionHandler := alerting.NewSuppressionRuleHandler(
		alerting.NewSuppressionRuleService(store, regionaudit.NewWriter(pool), time.Now))
	log.Printf("alert notification channels=%s", strings.Join(order, ","))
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
	for index, rawPath := range strings.Split(cfg.Alerting.CertFiles, ",") {
		path := strings.TrimSpace(rawPath)
		if path == "" {
			continue
		}
		targets = append(targets, alerting.CertificateTarget{
			Label: fmt.Sprintf("configured-%d", index+1), CertFile: path,
		})
	}
	scope := alerting.Scope{TenantID: cfg.Detection.TenantID, RegionID: cfg.RegionID}
	worker := func(ctx context.Context) error {
		interval := cfg.Alerting.WorkerInterval
		if interval <= 0 {
			interval = 2 * time.Second
		}
		platformOpsInterval := cfg.Alerting.PlatformOpsInterval
		if platformOpsInterval <= 0 {
			platformOpsInterval = 30 * time.Second
		}
		var lastPlatformEval time.Time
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
			if platformSnapshot != nil && (lastPlatformEval.IsZero() ||
				time.Since(lastPlatformEval) >= platformOpsInterval) {
				lastPlatformEval = time.Now()
				if _, err := service.EvaluatePlatformHealth(ctx, scope, platformSnapshot(ctx)); err != nil && ctx.Err() == nil {
					log.Printf("alert worker evaluate platform health failed: %v", err)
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
	return &alertingRuntime{
		service: service, maintenanceHandler: maintenanceHandler,
		suppressionHandler: suppressionHandler, worker: worker,
	}, nil
}

func parseDiskPaths(raw string) []string {
	seen := map[string]bool{}
	paths := make([]string, 0)
	for _, part := range strings.Split(raw, ",") {
		path := strings.TrimSpace(part)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		paths = append(paths, path)
	}
	return paths
}

func nonNegativeUint64(value int) uint64 {
	if value <= 0 {
		return 0
	}
	return uint64(value)
}

func parseNotifyChannels(raw string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, 4)
	for _, part := range strings.Split(raw, ",") {
		name := strings.ToLower(strings.TrimSpace(part))
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		result = append(result, name)
	}
	return result
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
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

func buildProcessor(cfg config.Config, pool *pgxpool.Pool, l3Cipher *l3.EnvelopeService, deriver *identity.Deriver, fingerprintService *fingerprint.Service, normalizationRegistry *normalize.Registry, errorPolicies ingest.ErrorPolicyResolver, limitResolver ingest.LimitResolver, dedup ingest.Deduplicator, shedding func() bool, observer pipeline.EventObserver) (*pipeline.Processor, *detection.Stats, *detection.Runtime, *detection.Engine, *detection.PostgresOutboxRelay, func() error, error) {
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
	fail := func(err error) (*pipeline.Processor, *detection.Stats, *detection.Runtime, *detection.Engine, *detection.PostgresOutboxRelay, func() error, error) {
		_ = closeAll()
		return nil, nil, nil, nil, nil, nil, err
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
	var detectionEngine *detection.Engine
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
			TenantID:    cfg.Detection.TenantID,
			RegionID:    cfg.RegionID,
			Rules:       rules,
			Deriver:     deriver,
			History:     detection.NewMemoryHistory(512),
			Budget:      cfg.Detection.Budget,
			RuleTimeout: cfg.Detection.RuleTimeout,
		})
		if err != nil {
			return fail(fmt.Errorf("build detection engine: %w", err))
		}
		detectionEngine = engine
		kafkaSecurity, kafkaErr := kafkaauth.Build(kafkaSecuritySettings(cfg.Delivery))
		if kafkaErr != nil {
			return fail(fmt.Errorf("configure kafka security: %w", kafkaErr))
		}

		detectionStats = detection.NewStats(cfg.Detection.P95Budget)
		var store detection.ResultStore = detection.NewMemoryStore(
			detection.WithRiskWindow(cfg.Detection.RiskWindow))
		var emitter detection.Emitter = detection.DiscardEmitter{}
		if cfg.Delivery.PostgresDSN != "" {
			if cfg.Delivery.KafkaBrokers == "" {
				return fail(errors.New("KAFKA_BROKERS is required with POSTGRES_DSN"))
			}
			if pool == nil {
				return fail(errors.New("postgres pool is required with POSTGRES_DSN"))
			}
			store = detection.NewRetryStore(detection.NewPostgresStore(pool,
				detection.WithRiskWindow(cfg.Detection.RiskWindow)),
				cfg.Delivery.StoreAttempts, cfg.Delivery.Backoff)
			producer := detection.NewKafkaProducerWithSecurity(strings.Split(cfg.Delivery.KafkaBrokers, ","), cfg.Delivery.Topic, kafkaSecurity)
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
				store = detection.NewWriterStore(file,
					detection.WithRiskWindow(cfg.Detection.RiskWindow))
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
			sinkOptions := make([]pipeline.PostgresSinkOption, 0, 1)
			if fingerprintService != nil {
				sinkOptions = append(sinkOptions, pipeline.WithFingerprintClassifier(fingerprintService))
			}
			persistentSink, err := pipeline.NewPostgresEventSink(pool, deriver, l3Cipher,
				cfg.Detection.TenantID, cfg.RegionID, sink, sinkOptions...)
			if err != nil {
				return fail(fmt.Errorf("build persistent event sink: %w", err))
			}
			sink = persistentSink
		}
	}

	var persistentDeadLetters ingest.PersistentDeadLetterQueue
	var deadLetterStore *ingest.PostgresDeadLetterStore
	if pool != nil {
		deadLetterStore = ingest.NewPostgresDeadLetterStore(pool, cfg.Ingest.MaxSampleBytes)
		persistentDeadLetters = deadLetterStore
	}
	normalizer := normalize.New()
	if normalizationRegistry != nil {
		normalizer.Mappings = normalizationRegistry
	}
	processor := pipeline.New(pipeline.Options{
		Normalizer:            normalizer,
		Sink:                  sink,
		DeadLetters:           deadLetters,
		PersistentDeadLetters: persistentDeadLetters,
		DeadLetterScope:       ingest.Scope{TenantID: cfg.Detection.TenantID, RegionID: cfg.RegionID},
		Stats:                 stats,
		Limits: ingest.NewLimiterRegistryWithResolver(ingest.Limit{
			RatePerSecond: cfg.Ingest.RatePerSecond,
			Burst:         cfg.Ingest.Burst,
			MaxInFlight:   cfg.Ingest.MaxInFlight,
		}, limitResolver, time.Now),
		Alerts:        ingest.NewLogAlerter(log.Default()),
		ErrorPolicies: errorPolicies,
		Dedup:         dedup,
		Shedding:      shedding,
		Observer:      observer,
	})
	return processor, detectionStats, detectionRuntime, detectionEngine, outboxRelay, closeAll, nil
}

type behaviorAnomalyObserver interface {
	ObserveAnomaly(ctx context.Context, alert behavior.AnomalyAlert) error
}

// behaviorAlertSink 将行为基线异常写入告警中心（FR-AI-04：默认仅告警与审计；
// 自动拉黑只在显式启用 AUTO_BLOCK_BEHAVIOR_ANOMALY 时由观察者执行）。
type behaviorAlertSink struct {
	service  *alerting.Service
	tenantID string
	regionID string

	mu      sync.RWMutex
	anomaly behaviorAnomalyObserver
}

func (s *behaviorAlertSink) SetAnomalyObserver(observer behaviorAnomalyObserver) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.anomaly = observer
	s.mu.Unlock()
}

func (s *behaviorAlertSink) RecordAlert(ctx context.Context, alert behavior.AnomalyAlert) error {
	if s == nil || s.service == nil {
		return nil
	}
	topFeature := ""
	if len(alert.Contributions) > 0 {
		topFeature = fmt.Sprintf(" top=%s:%.3f", alert.Contributions[0].Feature, alert.Contributions[0].Deviation)
	}
	message := fmt.Sprintf(
		"行为基线异常（仅告警，不自动阻断）model=%s@v%d score=%.3f threshold=%.3f group=%s%s",
		alert.ModelName, alert.ModelVersion, alert.Score, alert.Threshold, alert.DeviceGroup, topFeature)
	_, err := s.service.Record(ctx, alerting.Scope{TenantID: s.tenantID, RegionID: s.regionID}, alerting.AlertInput{
		Source:       alerting.SourcePlatform,
		Kind:         "BEHAVIOR_ANOMALY",
		Level:        alerting.LevelHigh,
		Title:        "行为基线异常（仅告警）",
		Message:      message,
		DeviceIDHash: alert.DeviceIDHash,
		RuleID:       "MODEL:" + alert.ModelName,
		DedupKey:     "behavior:" + alert.DeviceIDHash + ":" + alert.ModelName,
		SourceKey: fmt.Sprintf("behavior:%s:%s:%d",
			alert.DeviceIDHash, alert.ModelName, alert.ObservedAt.Unix()),
		OccurredAt: alert.ObservedAt,
		Actor:      "behavior-baseline",
		TraceID:    alert.TraceID,
	})
	if err != nil {
		return err
	}
	s.mu.RLock()
	observer := s.anomaly
	s.mu.RUnlock()
	if observer != nil {
		if observeErr := observer.ObserveAnomaly(ctx, alert); observeErr != nil {
			log.Printf("behavior auto-block observer failed: %v", observeErr)
		}
	}
	return nil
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

type relatedAlertCloserAdapter struct {
	service *alerting.Service
}

func (a *relatedAlertCloserAdapter) CloseRelatedByDeviceRule(
	ctx context.Context,
	tenantID, regionID, deviceIDHash, ruleID, actor, note string,
) (int, error) {
	return a.service.CloseRelatedByDeviceRule(ctx, alerting.Scope{
		TenantID: tenantID, RegionID: regionID,
	}, deviceIDHash, ruleID, actor, note)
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

type ruleSyncAlertSink struct {
	service  *alerting.Service
	tenantID string
	regionID string
}

type inspectionAuditSink struct {
	writer *regionaudit.Writer
}

func buildIngestDedup(cfg config.Config) (ingest.Deduplicator, error) {
	if cfg.Ingest.DedupTTL <= 0 {
		return nil, nil
	}
	memory := ingest.NewMemoryDedup(cfg.Ingest.DedupTTL, cfg.Ingest.DedupMaxEntries)
	addr := strings.TrimSpace(cfg.Ingest.DedupRedisAddr)
	if addr == "" {
		log.Printf("ingest event dedup enabled store=memory ttl=%s maxEntries=%d",
			cfg.Ingest.DedupTTL, cfg.Ingest.DedupMaxEntries)
		return memory, nil
	}
	password, err := readOptionalSecret(
		cfg.Ingest.DedupRedisPassword, cfg.Ingest.DedupRedisPasswordFile, "INGEST_DEDUP_REDIS_PASSWORD")
	if err != nil {
		return nil, err
	}
	prefix := "tcgp:ingest:dedup:" + cfg.Detection.TenantID + ":" + cfg.RegionID + ":"
	redisDedup, err := ingest.NewRedisDedup(
		addr, string(password), cfg.Ingest.DedupRedisDB, prefix, cfg.Ingest.DedupTTL)
	if err != nil {
		return nil, err
	}
	log.Printf("ingest event dedup enabled store=redis+memory addr=%s db=%d ttl=%s",
		addr, cfg.Ingest.DedupRedisDB, cfg.Ingest.DedupTTL)
	return ingest.NewFallbackDedup(redisDedup, memory), nil
}

func (s *inspectionAuditSink) Append(ctx context.Context, entry inspection.AuditEntry) error {
	return s.writer.Append(ctx, regionaudit.Entry{
		Scope:      regionaudit.Scope{TenantID: entry.TenantID, RegionID: entry.RegionID},
		Actor:      entry.Actor,
		Action:     entry.Action,
		Resource:   entry.Resource,
		After:      entry.After,
		Result:     "SUCCESS",
		OccurredAt: entry.OccurredAt,
	})
}

// postgresBacklogProvider 汇总区域待处理积压计数（outbox、接入/处置死信、待发告警通知），仅返回计数。
func postgresBacklogProvider(
	pool *pgxpool.Pool, tenantID, regionID string,
) func(context.Context) (inspection.Backlog, error) {
	return func(ctx context.Context) (inspection.Backlog, error) {
		tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
		if err != nil {
			return inspection.Backlog{}, fmt.Errorf("inspection: begin backlog query: %w", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
			set_config('tcgp.region_id', $2, true)`, tenantID, regionID); err != nil {
			return inspection.Backlog{}, fmt.Errorf("inspection: set backlog scope: %w", err)
		}
		var backlog inspection.Backlog
		queries := []struct {
			query  string
			target *int64
		}{
			{`SELECT count(*) FROM outbox
				WHERE tenant_id = $1 AND region_id = $2 AND published_at IS NULL`, &backlog.OutboxPending},
			{`SELECT count(*) FROM ingest_dead_letter
				WHERE tenant_id = $1 AND region_id = $2 AND replay_state IN ('PENDING', 'FAILED')`,
				&backlog.IngestDeadLetters},
			{`SELECT count(*) FROM action_dead_letter
				WHERE tenant_id = $1 AND region_id = $2`, &backlog.ActionDeadLetters},
			{`SELECT count(*) FROM alert_notification
				WHERE tenant_id = $1 AND region_id = $2 AND state = 'PENDING'`,
				&backlog.AlertNotificationsPending},
		}
		for _, item := range queries {
			if err := tx.QueryRow(ctx, item.query, tenantID, regionID).Scan(item.target); err != nil {
				return inspection.Backlog{}, fmt.Errorf("inspection: count backlog: %w", err)
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return inspection.Backlog{}, fmt.Errorf("inspection: commit backlog query: %w", err)
		}
		return backlog, nil
	}
}

// ReportSyncRejection 将规则/策略/配置期望项校验失败写入统一告警中心（系统设计 §5.4）。
func (s *ruleSyncAlertSink) ReportSyncRejection(ctx context.Context, rejection rulesync.Rejection) error {
	kind := strings.ToUpper(strings.TrimSpace(rejection.Kind))
	if kind == "" {
		kind = "RULE_SYNC_REJECTED"
	}
	kind = clipRunes(kind, 64)
	resource := strings.TrimSpace(rejection.ResourceID)
	if resource == "" {
		resource = "desired-state"
	}
	resource = clipRunes(resource, 128)
	reason := strings.TrimSpace(rejection.Reason)
	if reason == "" {
		reason = "sync validation failed"
	}
	level := alerting.LevelHigh
	title := "规则/策略同步校验失败"
	switch kind {
	case rulesync.RejectionKindRuleCompile:
		title = "规则编译失败，已保留上一版本"
	case rulesync.RejectionKindPolicySync:
		title = "策略同步校验失败，已保留上一生效策略"
	case rulesync.RejectionKindConfigSync:
		title = "配置同步校验失败，已保留上一生效版本"
	}
	if s == nil || s.service == nil {
		log.Printf("rule sync rejected kind=%s resource=%s version=%d reason=%s",
			kind, resource, rejection.Version, reason)
		return nil
	}
	occurredAt := rejection.At
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	_, err := s.service.Record(ctx, alerting.Scope{TenantID: s.tenantID, RegionID: s.regionID}, alerting.AlertInput{
		Source: alerting.SourcePlatform, Kind: kind, Level: level, Title: title,
		Message: clipRunes(fmt.Sprintf("resource=%s version=%d reason=%s",
			resource, rejection.Version, reason), 1000),
		DedupKey:   fmt.Sprintf("rulesync:%s:%s:%d", strings.ToLower(kind), resource, rejection.Version),
		OccurredAt: occurredAt, Actor: "rule-sync",
	})
	if err != nil {
		log.Printf("rule sync alert record failed: %v", err)
	}
	return err
}

func clipRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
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

type detectionAuditAlertSink struct {
	service  *alerting.Service
	tenantID string
	regionID string
}

func (s *detectionAuditAlertSink) RaiseAuditFailure(ctx context.Context, alert detection.DetectionAuditAlert) error {
	if s == nil || s.service == nil {
		log.Printf("detection audit alert code=%s severity=%s resource=%s message=%s",
			alert.Code, alert.Severity, alert.Resource, alert.Message)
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
	occurredAt := alert.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	_, err := s.service.Record(ctx, alerting.Scope{TenantID: tenantID, RegionID: regionID}, alerting.AlertInput{
		Source: alerting.SourceAudit, Kind: alert.Code, Level: alerting.LevelHigh,
		Title: "检测数据审计写入失败: " + alert.Code, Message: alert.Message,
		DedupKey:   alert.Code + ":" + tenantID + ":" + regionID + ":" + alert.Resource,
		OccurredAt: occurredAt, Actor: "detection-engine",
	})
	if err != nil {
		log.Printf("detection audit alert record failed: %v", err)
	}
	return err
}

type logAlertSink struct{}

func (logAlertSink) Escalate(_ context.Context, alert autonomy.EscalationAlert) error {
	log.Printf("autonomy escalation tenant=%s region=%s kind=%s attempts=%d message=%s",
		alert.TenantID, alert.RegionID, alert.Kind, alert.Attempts, alert.Message)
	return nil
}

type sampleAuditSink struct {
	writer *regionaudit.Writer
}

// RecordSampleExtraction 将规则样本抽取写入区域审计链（G2-11：不含 L3 明文）。
func (s sampleAuditSink) RecordSampleExtraction(
	ctx context.Context, scope query.Scope, actor, ruleID, verdict string, limit, returned int,
) error {
	if s.writer == nil {
		return fmt.Errorf("sample audit writer is not configured")
	}
	after, err := json.Marshal(map[string]any{
		"ruleId": ruleID, "verdict": verdict, "limit": limit, "returned": returned,
	})
	if err != nil {
		return err
	}
	return s.writer.Append(ctx, regionaudit.Entry{
		Scope:      regionaudit.Scope{TenantID: scope.TenantID, RegionID: scope.RegionID},
		Actor:      actor,
		Action:     "rule.sample.extract",
		Resource:   "rule:" + ruleID,
		After:      after,
		Result:     "SUCCESS",
		OccurredAt: time.Now().UTC(),
	})
}
