// Package config 读取数据面启动配置。M1 使用环境变量，后续接入配置中心。
package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Addr         string
	RegionID     string
	Version      string
	Ingest       Ingest
	Detection    Detection
	L3           L3
	Delivery     Delivery
	Enforcement  Enforcement
	Alerting     Alerting
	Demo         Demo
	Autonomy     Autonomy
	Lists        Lists
	AuditArchive AuditArchive
	Admission    Admission
}

// Admission 配置准入联动（802.1X/MAB/Portal、RADIUS CoA、DHCP 强制）；开发态使用协议替身模式。
// 共享密钥仅从环境变量或 Secret 文件读取，不写入代码或仓库。
type Admission struct {
	Enabled          bool
	Mode             string
	AuthorizedVLAN   string
	QuarantineVLAN   string
	NASID            string
	RadiusSecret     string
	RadiusSecretFile string
	Timeout          time.Duration
	Attempts         int
}

// AuditArchive 配置审计冷热分层归档、WORM 对象存储替身与每日根哈希锚定（M3-07）。
type AuditArchive struct {
	Enabled               bool
	WORMStoreDir          string
	StateDir              string
	HotRetentionDays      int
	ArchiveRetentionYears int
	ScheduleInterval      time.Duration
	MaxBatch              int
	MaxPending            int
	ControlPlaneURL       string
}

// Lists 配置名单高级能力内部端点；RegionKeyID 为默认区域 KEK（与 RegionKeyIDs 互斥），
// RegionKeyIDs 为 regionId=keyId;... 区域映射（优先于默认值），均为空时按 regionId 解析区域 KEK。
type Lists struct {
	Enabled      bool
	RegionKeyID  string
	RegionKeyIDs string
}

// Autonomy 配置区域自治对账：中心期望状态来源、本地快照缓存与实际生效快照路径。
type Autonomy struct {
	Enabled            bool
	ControlPlaneURL    string
	SnapshotDir        string
	ActualSnapshotPath string
	ReconcileInterval  time.Duration
}

// Delivery 配置检测结果的区域库与 Outbox 投递；DSN 为空时保留本地 NDJSON 模式。
type Delivery struct {
	PostgresDSN     string
	KafkaBrokers    string
	Topic           string
	Interval        time.Duration
	BatchSize       int
	PublishAttempts int
	StoreAttempts   int
	Backoff         time.Duration
}

// Enforcement 配置真实结果消费与 M1 模拟厂商适配器。
type Enforcement struct {
	Enabled                bool
	ConsumerGroup          string
	BlockTarget            string
	Adapter                string
	MaxAttempts            int
	Backoff                time.Duration
	CommandLease           time.Duration
	SimulatorFault         string
	SimulatorFaultTimes    int
	SimulatorFaultDevice   string
	SimulatorReadbackDrift bool
	ApprovalTTL            time.Duration
	EffectiveWindow        time.Duration
	RequiredApprovers      int
	SingleOperatorMode     bool
	WorkerInterval         time.Duration
}

// Alerting 配置告警生命周期、升级阈值、通知重试与监控阈值。
type Alerting struct {
	WorkerInterval                time.Duration
	EscalateHigh                  time.Duration
	EscalateCritical              time.Duration
	NotifyMaxAttempts             int
	NotifyBackoff                 time.Duration
	WebhookURL                    string
	WebhookTimeout                time.Duration
	WebhookSecret                 string
	WebhookSecretFile             string
	MaintenanceWindows            string
	MaintenanceWindowsFile        string
	CapacityBackpressureThreshold uint64
	CapacityDeadLetterThreshold   uint64
	CertWarning                   time.Duration
}

// Demo 是本地 E2E 演示配置，默认关闭，生产环境不得启用。
type Demo struct {
	Enabled         bool
	ControlPlaneURL string
}

// Detection 是检测评估配置；RulesPath 为空时关闭检测。
// IdentityPepper 只从独立环境变量读取，禁止写入日志或配置文件。
// HMACKey 仅作为本地/测试 fake KMS 的租户主密钥材料；生产 Vault 模式由 KMS 托管租户主密钥，
// 字段/审计 HMAC 盐按 KDF(租户主密钥, region_id) 派生且不落库。
type Detection struct {
	TenantID       string
	RulesPath      string
	IdentityPepper string
	HMACKey        string
	ResultPath     string
	EventPath      string
	Budget         time.Duration
	P95Budget      time.Duration
}

// L3 配置区域 L3 信封加密的 KMS provider；支持 fake（仅本地/测试）与 vault（Vault Transit）。
// 生产必须显式选择 vault 并通过 Secret 注入短期令牌；缺失配置必须显式失败，禁止回落 fake KMS。
type L3 struct {
	Provider                string
	KeyID                   string
	HMACTenantKeyID         string
	HMACPreviousTenantKeyID string
	HMACPreviousKeyVersion  string
	FakeKMSKeyID            string
	FakeKMSKEK              string
	LegacyDecryptionKey     string
	Vault                   VaultKMS
}

// VaultKMS 是 Vault Transit KMS 适配器配置；非敏感项可放 ConfigMap，令牌仅由 Secret 注入。
type VaultKMS struct {
	Addr           string
	Token          string
	TokenFile      string
	Namespace      string
	TransitMount   string
	KeyPrefix      string
	CAFile         string
	ClientCertFile string
	ClientKeyFile  string
	Timeout        time.Duration
}

// Ingest 是采集接入配置；地址为空的数据源不启动。
type Ingest struct {
	SyslogUDPAddr         string
	SyslogTCPAddr         string
	SyslogTLSAddr         string
	SyslogTLSCertFile     string
	SyslogTLSKeyFile      string
	SyslogTLSClientCAFile string
	SyslogSourceID        string
	PullURL               string
	PullInterval          time.Duration
	PullSourceID          string
	HTTPTimeout           time.Duration
	PullCAFile            string
	PullClientCertFile    string
	PullClientKeyFile     string
	PullRequireTLS        bool
	RatePerSecond         float64
	Burst                 int
	MaxInFlight           int
	DeadLetterSize        int
	MaxSampleBytes        int
	OutputPath            string
}

func Load() Config {
	return Config{
		Addr:     env("DATA_PLANE_ADDR", ":8081"),
		RegionID: env("REGION_ID", "region-local"),
		Version:  env("SERVICE_VERSION", "0.1.0"),
		Ingest: Ingest{
			SyslogUDPAddr:         env("INGEST_SYSLOG_UDP_ADDR", ""),
			SyslogTCPAddr:         env("INGEST_SYSLOG_TCP_ADDR", ""),
			SyslogTLSAddr:         env("INGEST_SYSLOG_TLS_ADDR", ""),
			SyslogTLSCertFile:     env("INGEST_SYSLOG_TLS_CERT_FILE", ""),
			SyslogTLSKeyFile:      env("INGEST_SYSLOG_TLS_KEY_FILE", ""),
			SyslogTLSClientCAFile: env("INGEST_SYSLOG_TLS_CLIENT_CA_FILE", ""),
			SyslogSourceID:        env("INGEST_SYSLOG_SOURCE_ID", "syslog-default"),
			PullURL:               env("INGEST_PULL_URL", ""),
			PullInterval:          durationEnv("INGEST_PULL_INTERVAL", 30*time.Second),
			PullSourceID:          env("INGEST_PULL_SOURCE_ID", "http-pull-default"),
			HTTPTimeout:           durationEnv("INGEST_HTTP_TIMEOUT", 10*time.Second),
			PullCAFile:            env("INGEST_PULL_CA_FILE", ""),
			PullClientCertFile:    env("INGEST_PULL_CLIENT_CERT_FILE", ""),
			PullClientKeyFile:     env("INGEST_PULL_CLIENT_KEY_FILE", ""),
			PullRequireTLS:        envBool("INGEST_PULL_REQUIRE_TLS", false),
			RatePerSecond:         floatEnv("INGEST_RATE_PER_SEC", 1000),
			Burst:                 intEnv("INGEST_BURST", 1000),
			MaxInFlight:           intEnv("INGEST_MAX_IN_FLIGHT", 256),
			DeadLetterSize:        intEnv("INGEST_DLQ_SIZE", 1000),
			MaxSampleBytes:        intEnv("INGEST_DLQ_MAX_SAMPLE_BYTES", 4096),
			OutputPath:            env("INGEST_OUTPUT_PATH", ""),
		},
		Detection: Detection{
			TenantID:       env("DETECTION_TENANT_ID", "tenant-local"),
			RulesPath:      env("DETECTION_RULES_PATH", ""),
			IdentityPepper: env("DETECTION_IDENTITY_PEPPER", ""),
			HMACKey:        env("DETECTION_HMAC_KEY", ""),
			ResultPath:     env("DETECTION_RESULT_PATH", ""),
			EventPath:      env("DETECTION_EVENT_PATH", ""),
			Budget:         durationEnv("DETECTION_BUDGET", 2*time.Second),
			P95Budget:      durationEnv("DETECTION_P95_BUDGET", 100*time.Millisecond),
		},
		L3: L3{
			Provider:                env("L3_KMS_PROVIDER", "fake"),
			KeyID:                   env("L3_KMS_KEY_ID", ""),
			HMACTenantKeyID:         env("L3_HMAC_TENANT_KEY_ID", "tenant-hmac"),
			HMACPreviousTenantKeyID: env("L3_HMAC_PREVIOUS_TENANT_KEY_ID", ""),
			HMACPreviousKeyVersion:  env("L3_HMAC_PREVIOUS_KEY_VERSION", ""),
			FakeKMSKeyID:            env("L3_FAKE_KMS_KEY_ID", ""),
			FakeKMSKEK:              env("L3_FAKE_KMS_KEK", ""),
			LegacyDecryptionKey:     env("L3_LEGACY_DECRYPTION_KEY", ""),
			Vault: VaultKMS{
				Addr:           env("L3_VAULT_ADDR", ""),
				Token:          env("L3_VAULT_TOKEN", ""),
				TokenFile:      env("L3_VAULT_TOKEN_FILE", ""),
				Namespace:      env("L3_VAULT_NAMESPACE", ""),
				TransitMount:   env("L3_VAULT_TRANSIT_MOUNT", "transit"),
				KeyPrefix:      env("L3_VAULT_KEY_PREFIX", ""),
				CAFile:         env("L3_VAULT_TLS_CA_FILE", ""),
				ClientCertFile: env("L3_VAULT_CLIENT_CERT_FILE", ""),
				ClientKeyFile:  env("L3_VAULT_CLIENT_KEY_FILE", ""),
				Timeout:        durationEnv("L3_VAULT_TIMEOUT", 5*time.Second),
			},
		},
		Delivery: Delivery{
			PostgresDSN:     os.Getenv("POSTGRES_DSN"),
			KafkaBrokers:    os.Getenv("KAFKA_BROKERS"),
			Topic:           env("DETECTION_OUTBOX_TOPIC", "detected.results"),
			Interval:        durationEnv("DETECTION_OUTBOX_INTERVAL", time.Second),
			BatchSize:       intEnv("DETECTION_OUTBOX_BATCH_SIZE", 100),
			PublishAttempts: intEnv("DETECTION_OUTBOX_PUBLISH_ATTEMPTS", 3),
			StoreAttempts:   intEnv("DETECTION_STORE_ATTEMPTS", 3),
			Backoff:         durationEnv("DETECTION_OUTBOX_BACKOFF", 100*time.Millisecond),
		},
		Enforcement: Enforcement{
			Enabled:                envBool("ENFORCEMENT_ENABLED", true),
			ConsumerGroup:          env("ENFORCEMENT_CONSUMER_GROUP", "data-plane-enforcement"),
			BlockTarget:            env("ENFORCEMENT_BLOCK_TARGET", "any"),
			Adapter:                env("ENFORCEMENT_ADAPTER", "simulator"),
			MaxAttempts:            intEnv("ENFORCEMENT_MAX_ATTEMPTS", 6),
			Backoff:                durationEnv("ENFORCEMENT_BACKOFF", time.Second),
			CommandLease:           durationEnv("ENFORCEMENT_COMMAND_LEASE", 30*time.Second),
			SimulatorFault:         env("ENFORCEMENT_SIMULATOR_FAULT", ""),
			SimulatorFaultTimes:    intEnv("ENFORCEMENT_SIMULATOR_FAULT_TIMES", 0),
			SimulatorFaultDevice:   env("ENFORCEMENT_SIMULATOR_FAULT_DEVICE_ID_HASH", ""),
			SimulatorReadbackDrift: envBool("ENFORCEMENT_SIMULATOR_READBACK_MISMATCH", false),
			ApprovalTTL:            durationEnv("ENFORCEMENT_APPROVAL_TTL", 24*time.Hour),
			EffectiveWindow:        durationEnv("ENFORCEMENT_EFFECTIVE_WINDOW", 24*time.Hour),
			RequiredApprovers:      intEnv("ENFORCEMENT_APPROVAL_REQUIRED_APPROVERS", 2),
			SingleOperatorMode:     envBool("ENFORCEMENT_SINGLE_OPERATOR_MODE", false),
			WorkerInterval:         durationEnv("ENFORCEMENT_WORKER_INTERVAL", 2*time.Second),
		},
		Alerting: Alerting{
			WorkerInterval:                durationEnv("ALERT_WORKER_INTERVAL", 2*time.Second),
			EscalateHigh:                  durationEnv("ALERT_ESCALATE_HIGH", 15*time.Minute),
			EscalateCritical:              durationEnv("ALERT_ESCALATE_CRITICAL", 5*time.Minute),
			NotifyMaxAttempts:             intEnv("ALERT_NOTIFY_MAX_ATTEMPTS", 3),
			NotifyBackoff:                 durationEnv("ALERT_NOTIFY_BACKOFF", time.Second),
			WebhookURL:                    env("ALERT_WEBHOOK_URL", ""),
			WebhookTimeout:                durationEnv("ALERT_WEBHOOK_TIMEOUT", 3*time.Second),
			WebhookSecret:                 env("ALERT_WEBHOOK_SECRET", ""),
			WebhookSecretFile:             env("ALERT_WEBHOOK_SECRET_FILE", ""),
			MaintenanceWindows:            env("ALERT_MAINTENANCE_WINDOWS", ""),
			MaintenanceWindowsFile:        env("ALERT_MAINTENANCE_WINDOWS_FILE", ""),
			CapacityBackpressureThreshold: uint64(intEnv("ALERT_CAPACITY_BACKPRESSURE_THRESHOLD", 1000)),
			CapacityDeadLetterThreshold:   uint64(intEnv("ALERT_CAPACITY_DLQ_THRESHOLD", 100)),
			CertWarning:                   durationEnv("ALERT_CERT_WARNING", 720*time.Hour),
		},
		Demo: Demo{
			Enabled:         envBool("DEMO_MODE", false),
			ControlPlaneURL: env("DEMO_CONTROL_PLANE_URL", "http://127.0.0.1:8080"),
		},
		Autonomy: Autonomy{
			Enabled:            envBool("AUTONOMY_ENABLED", false),
			ControlPlaneURL:    env("AUTONOMY_CONTROL_PLANE_URL", env("DEMO_CONTROL_PLANE_URL", "http://127.0.0.1:8080")),
			SnapshotDir:        env("AUTONOMY_SNAPSHOT_DIR", ".artifacts/autonomy"),
			ActualSnapshotPath: env("AUTONOMY_ACTUAL_SNAPSHOT_PATH", ""),
			ReconcileInterval:  durationEnv("AUTONOMY_RECONCILE_INTERVAL", 5*time.Minute),
		},
		Lists: Lists{
			Enabled:      envBool("LISTS_ENABLED", false),
			RegionKeyID:  env("LISTS_REGION_KEY_ID", ""),
			RegionKeyIDs: env("LISTS_REGION_KEY_IDS", ""),
		},
		AuditArchive: AuditArchive{
			Enabled:               envBool("AUDIT_ARCHIVE_ENABLED", false),
			WORMStoreDir:          env("AUDIT_ARCHIVE_WORM_DIR", ".artifacts/audit-worm"),
			StateDir:              env("AUDIT_ARCHIVE_STATE_DIR", ".artifacts/audit-archive"),
			HotRetentionDays:      intEnv("AUDIT_HOT_RETENTION_DAYS", 180),
			ArchiveRetentionYears: intEnv("AUDIT_ARCHIVE_RETENTION_YEARS", 3),
			ScheduleInterval:      durationEnv("AUDIT_ARCHIVE_INTERVAL", 24*time.Hour),
			MaxBatch:              intEnv("AUDIT_ARCHIVE_MAX_BATCH", 5000),
			MaxPending:            intEnv("AUDIT_ARCHIVE_MAX_PENDING", 100),
			ControlPlaneURL:       env("AUDIT_ARCHIVE_CONTROL_PLANE_URL", env("DEMO_CONTROL_PLANE_URL", "http://127.0.0.1:8080")),
		},
		Admission: Admission{
			Enabled:          envBool("ADMISSION_ENABLED", false),
			Mode:             env("ADMISSION_MODE", "simulator"),
			AuthorizedVLAN:   env("ADMISSION_AUTHORIZED_VLAN", "100"),
			QuarantineVLAN:   env("ADMISSION_QUARANTINE_VLAN", "999"),
			NASID:            env("ADMISSION_NAS_ID", "nas-sim"),
			RadiusSecret:     os.Getenv("ADMISSION_RADIUS_SECRET"),
			RadiusSecretFile: os.Getenv("ADMISSION_RADIUS_SECRET_FILE"),
			Timeout:          durationEnv("ADMISSION_TIMEOUT", 2*time.Second),
			Attempts:         intEnv("ADMISSION_ATTEMPTS", 3),
		},
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func intEnv(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func floatEnv(key string, fallback float64) float64 {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
