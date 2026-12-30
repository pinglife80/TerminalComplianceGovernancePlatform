// Package config 读取数据面启动配置。M1 使用环境变量，后续接入配置中心。
package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Addr            string
	RegionID        string
	Version         string
	Ingest          Ingest
	Detection       Detection
	L3              L3
	Delivery        Delivery
	Enforcement     Enforcement
	Alerting        Alerting
	Demo            Demo
	Autonomy        Autonomy
	RulesSync       RulesSync
	EmergencyStop   EmergencyStop
	Node            Node
	Datasource      Datasource
	Lists           Lists
	AutoBlock       AutoBlock
	AuditArchive    AuditArchive
	Admission       Admission
	DeviceLifecycle DeviceLifecycle
	Inspection      Inspection
	Behavior        Behavior
	ControlPlane    ControlPlane
}

// ControlPlane 配置数据面访问控制面的机器身份（FR-GOV-03、NFR-SEC-01）：
// 生产 profile 关闭测试身份请求头时使用 X-Api-Key + mTLS 客户端证书。
type ControlPlane struct {
	APIKey         string
	APIKeyFile     string
	CAFile         string
	ClientCertFile string
	ClientKeyFile  string
}

// Behavior 配置行为基线脱敏监控（FR-AI-03/04）：URL 为空时关闭；异常默认只告警不阻断。
type Behavior struct {
	URL           string
	ModelName     string
	Timeout       time.Duration
	BatchSize     int
	FlushInterval time.Duration
	MaxBuffered   int
}

// Inspection 配置每日自动巡检报告（证书、磁盘、积压、对账、备份，系统设计 §11.4）。
type Inspection struct {
	Enabled              bool
	Interval             time.Duration
	ReportDir            string
	CertFiles            string
	CertWarning          time.Duration
	DiskPaths            string
	DiskWarningRatio     float64
	DiskCriticalRatio    float64
	BacklogWarnThreshold int
	BacklogFailThreshold int
	BackupDir            string
	BackupMaxAge         time.Duration
}

// DeviceLifecycle 配置终端在线状态机扫描（FR-IDN-04）：默认 5 分钟/24 小时/90 天阈值。
type DeviceLifecycle struct {
	Enabled  bool
	Interval time.Duration
}

// Admission 配置准入联动（802.1X/MAB/Portal、RADIUS CoA、DHCP 强制）；Mode 支持
// simulator（本地协议替身）与 live（外部 RADIUS CoA 目标 + 外部 DHCP 强制网关）。
// 共享密钥仅从环境变量或 Secret 文件读取，不写入代码或仓库。
type Admission struct {
	Enabled           bool
	Mode              string
	AuthorizedVLAN    string
	QuarantineVLAN    string
	NASID             string
	RadiusSecret      string
	RadiusSecretFile  string
	CoATarget         string
	DHCPGatewayURL    string
	GatewaySecret     string
	GatewaySecretFile string
	NACURL            string
	NACToken          string
	NACTokenFile      string
	Timeout           time.Duration
	Attempts          int
}

// AuditArchive 配置审计冷热分层归档、WORM 对象存储与每日根哈希锚定（M3-07）。
// Store 为 file（本地文件系统替身）或 s3（S3 兼容 Object Lock/WORM 桶）。
type AuditArchive struct {
	Enabled               bool
	Store                 string
	WORMStoreDir          string
	StateDir              string
	HotRetentionDays      int
	ArchiveRetentionYears int
	ScheduleInterval      time.Duration
	MaxBatch              int
	MaxPending            int
	ControlPlaneURL       string
	S3Endpoint            string
	S3Region              string
	S3AccessKey           string
	S3SecretKey           string
	S3SecretKeyFile       string
	S3SessionToken        string
	S3SessionTokenFile    string
	S3ObjectLockMode      string
	S3BypassGovernance    bool
	S3AutoCreateBuckets   bool
	S3Timeout             time.Duration
}

// Datasource 配置数据源与采集任务管理（FR-ING-04/06/07、系统设计 §5.1/§6.2）：
// SchedulerInterval 控制 Cron 到期任务扫描周期；HTTPTimeout 控制连通性测试与拉取执行超时。
type Datasource struct {
	Enabled           bool
	SchedulerInterval time.Duration
	HTTPTimeout       time.Duration
}

// Lists 配置名单高级能力内部端点；RegionKeyID 为默认区域 KEK（与 RegionKeyIDs 互斥），
// RegionKeyIDs 为 regionId=keyId;... 区域映射（优先于默认值），均为空时按 regionId 解析区域 KEK。
type Lists struct {
	Enabled           bool
	RegionKeyID       string
	RegionKeyIDs      string
	CacheSize         int
	RedisAddr         string
	RedisPassword     string
	RedisPasswordFile string
	RedisDB           int
}

// AutoBlock 配置自动拉黑链路（FR-POL-05）：合规失败与威胁检测规则触发名单自动写入；
// 行为异常自动拉黑默认关闭（FR-AI-04 默认仅告警，需显式策略开启）。
type AutoBlock struct {
	Enabled            bool
	ListID             string
	Field              string
	TTL                time.Duration
	Compliance         bool
	ThreatRulePrefixes string
	BehaviorAnomaly    bool
}

// Autonomy 配置区域自治对账：中心期望状态来源、本地快照缓存与实际生效快照路径。
type Autonomy struct {
	Enabled            bool
	ControlPlaneURL    string
	SnapshotDir        string
	ActualSnapshotPath string
	ReconcileInterval  time.Duration
}

// RulesSync 配置数据面规则下发执行链路（M3-03/M3-02）：
// 从中心拉取 desired-state、校验并热更新检测规则、上报 ACK 与回写实际生效快照。
type RulesSync struct {
	Enabled            bool
	ControlPlaneURL    string
	Interval           time.Duration
	StatePath          string
	ActualSnapshotPath string
}

// EmergencyStop 配置急停开关同步（系统设计 §5.11/§6.2）：周期拉取控制面全局/区域/设备组
// “停止自动处置”开关并在本地处置消费端生效；默认 2 秒周期以满足 10 秒内生效。
type EmergencyStop struct {
	Enabled         bool
	ControlPlaneURL string
	Interval        time.Duration
}

// Node 配置节点代理（FR-GOV-04、系统设计 §5.11/§6.2）：使用一次性注册令牌注册并持久化节点密钥，
// 周期上报心跳/版本/容量；TokenPath 以 0600 权限原子写，重启后复用节点密钥。
type Node struct {
	Enabled               bool
	NodeID                string
	Name                  string
	Role                  string
	ControlPlaneURL       string
	RegistrationToken     string
	RegistrationTokenFile string
	TokenPath             string
	HeartbeatInterval     time.Duration
}

// Delivery 配置检测结果的区域库与 Outbox 投递；DSN 为空时保留本地 NDJSON 模式。
// Kafka TLS/SASL 凭据仅经 Secret 环境变量/文件注入；生产跨节点/跨域必须 SASL_SSL。
type Delivery struct {
	PostgresDSN            string
	KafkaBrokers           string
	Topic                  string
	Interval               time.Duration
	BatchSize              int
	PublishAttempts        int
	StoreAttempts          int
	Backoff                time.Duration
	KafkaSecurityProtocol  string
	KafkaSASLMechanism     string
	KafkaSASLUsername      string
	KafkaSASLPassword      string
	KafkaSASLPasswordFile  string
	KafkaTLSCAFile         string
	KafkaTLSCAPEM          string
	KafkaTLSClientCertFile string
	KafkaTLSClientKeyFile  string
	KafkaTLSServerName     string
}

// Enforcement 配置真实结果消费与 M1 模拟厂商适配器。
type Enforcement struct {
	Enabled                 bool
	ConsumerGroup           string
	BlockTarget             string
	Adapter                 string
	MaxAttempts             int
	Backoff                 time.Duration
	CommandLease            time.Duration
	CircuitFailureThreshold int
	CircuitOpenTimeout      time.Duration
	SimulatorFault          string
	SimulatorFaultTimes     int
	SimulatorFaultDevice    string
	SimulatorReadbackDrift  bool
	ApprovalTTL             time.Duration
	EffectiveWindow         time.Duration
	RequiredApprovers       int
	SingleOperatorMode      bool
	WorkerInterval          time.Duration
}

// Alerting 配置告警生命周期、升级阈值、通知重试与监控阈值。
type Alerting struct {
	WorkerInterval                time.Duration
	EscalateHigh                  time.Duration
	EscalateCritical              time.Duration
	EscalateHighSecond            time.Duration
	EscalateCriticalSecond        time.Duration
	EscalationTargets             string
	EscalationChannels            string
	NotifyMaxAttempts             int
	NotifyBackoff                 time.Duration
	NotifyChannels                string
	NotifyTemplates               string
	NotifyTemplatesFile           string
	WebhookURL                    string
	WebhookTimeout                time.Duration
	WebhookSecret                 string
	WebhookSecretFile             string
	EmailSMTPAddr                 string
	EmailFrom                     string
	EmailTo                       string
	EmailUsername                 string
	EmailPassword                 string
	EmailPasswordFile             string
	EmailTimeout                  time.Duration
	SMSURL                        string
	SMSSecret                     string
	SMSSecretFile                 string
	SMSTimeout                    time.Duration
	IMURL                         string
	IMSecret                      string
	IMSecretFile                  string
	IMTimeout                     time.Duration
	MaintenanceWindows            string
	MaintenanceWindowsFile        string
	CapacityBackpressureThreshold uint64
	CapacityDeadLetterThreshold   uint64
	CertWarning                   time.Duration
	CertFiles                     string
	PlatformOpsInterval           time.Duration
	DiskPaths                     string
	DiskWarningRatio              float64
	DiskCriticalRatio             float64
	ErrorRateThreshold            float64
	ErrorRateMinSamples           int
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
	RuleTimeout    time.Duration
	RiskWindow     time.Duration
	// ShadowMode 为 true 时仅评估与落结果/审计，不生成任何自动处置动作（附录 E 影子模式）。
	ShadowMode bool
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
	// MaskPlaceholder 等字段配置对外视图脱敏策略（FR-NRM-02、系统设计 §5.2）；
	// 默认沿用设计约定，保留位数只能更严格（上限为设计默认值）。
	MaskPlaceholder    string
	MaskHostnamePrefix int
	MaskHostnameSuffix int
	MaskIPv4Octets     int
	MaskIPv6Segments   int
	MaskMacOctets      int
	MaskAccountChars   int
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
	// ErrorPolicyRefreshInterval 控制从数据源表刷新错误策略（SKIP/DEGRADE/BLOCK）的周期。
	ErrorPolicyRefreshInterval time.Duration
	// DedupTTL/DedupMaxEntries/DedupRedis* 控制事件 ID 去重 TTL（默认 24 小时）与可选 Redis 存储。
	DedupTTL               time.Duration
	DedupMaxEntries        int
	DedupRedisAddr         string
	DedupRedisPassword     string
	DedupRedisPasswordFile string
	DedupRedisDB           int
	// ProcessPluginsFile 为可选独立进程协议插件 JSON 定义文件（FR-ING-02）。
	ProcessPluginsFile string
	// WebhookAddr/Path/SourceID/Token 配置内置 HTTP Push/Webhook 接入插件（FR-ING-03）；
	// Token 仅由环境变量或 Secret 注入，配置监听地址时必须提供。
	WebhookAddr         string
	WebhookPath         string
	WebhookSourceID     string
	WebhookToken        string
	WebhookMaxBodyBytes int
	WebhookTLSCertFile  string
	WebhookTLSKeyFile   string
	WebhookTLSClientCA  string
	// DHCPUDPAddr/DHCPSourceID 配置内置 DHCPv4 UDP 原生接入插件（FR-ING-01）。
	DHCPUDPAddr  string
	DHCPSourceID string
	// DNSUDPAddr/DNSTCPAddr/DNSSourceID 配置内置 DNS 原生接入插件（FR-ING-01）。
	DNSUDPAddr  string
	DNSTCPAddr  string
	DNSSourceID string
	// RadiusUDPAddr/RadiusSecret/RadiusSourceID 配置内置 RADIUS 计费原生接入插件（FR-ING-01）；
	// Secret 仅由环境变量或 Secret 注入，配置监听地址时必须提供。
	RadiusUDPAddr  string
	RadiusSecret   string
	RadiusSourceID string
	// SNMPUDPAddr/SNMPCommunity/SNMPV3User/SNMPSourceID 配置内置 SNMP Trap 原生接入插件（FR-ING-01）；
	// Community/V3User 与 v3 USM authNoPriv/authPriv 口令仅由环境变量或 Secret 注入，配置监听地址时至少提供其一。
	SNMPUDPAddr          string
	SNMPCommunity        string
	SNMPV3User           string
	SNMPV3AuthProtocol   string
	SNMPV3AuthPassphrase string
	SNMPV3PrivProtocol   string
	SNMPV3PrivPassphrase string
	SNMPSourceID         string
	// FlowUDPAddr/FlowSourceID 配置内置 NetFlow v5/v9 与 IPFIX 原生 UDP 接入插件（FR-ING-01）。
	FlowUDPAddr  string
	FlowSourceID string
	// TacacsTCPAddr/TacacsSecret/TacacsSourceID 配置内置 TACACS+ 计费请求原生 TCP 接入插件（FR-ING-01）；
	// Secret 仅由环境变量或 Secret 注入，配置监听地址时必须提供。
	TacacsTCPAddr  string
	TacacsSecret   string
	TacacsSourceID string
	// PrometheusPull* 配置 Prometheus 文本抓取兼容适配器（FR-ING-03）。
	PrometheusPullURL      string
	PrometheusPullInterval time.Duration
	PrometheusPullTimeout  time.Duration
	PrometheusPullSourceID string
	// Beats* 配置 Beats/Lumberjack v2 协议 TCP 接入适配器（FR-ING-05/03，兼容 Filebeat/Logstash）。
	BeatsTCPAddr       string
	BeatsMaxFrameBytes int
	BeatsReadTimeout   time.Duration
	BeatsAckFlush      time.Duration
	BeatsMaxUnacked    int
	BeatsSourceID      string
	BeatsTLSCertFile   string
	BeatsTLSKeyFile    string
	BeatsTLSClientCA   string
	// Fluent* 配置 Fluentd Forward v1 协议 TCP 接入适配器（FR-ING-03，兼容 Fluentd/Vector/Logstash）。
	FluentTCPAddr       string
	FluentMaxFrameBytes int
	FluentReadTimeout   time.Duration
	FluentSourceID      string
	FluentTLSCertFile   string
	FluentTLSKeyFile    string
	FluentTLSClientCA   string
	// Influx* 配置 InfluxDB 行协议 HTTP 接收适配器（FR-ING-03，兼容 Telegraf/Vector/自定义 SDK）；
	// Token 仅由环境变量或 Secret 注入，配置监听地址时必须提供。
	InfluxAddr         string
	InfluxPath         string
	InfluxToken        string
	InfluxMaxBodyBytes int
	InfluxSourceID     string
	InfluxTLSCertFile  string
	InfluxTLSKeyFile   string
	InfluxTLSClientCA  string
	// OTel* 配置 OpenTelemetry OTLP/HTTP JSON、Protobuf 与 gRPC 接收适配器（FR-ING-03）；
	// Token 仅由环境变量或 Secret 注入，配置监听地址时必须提供。
	OTelAddr         string
	OTelGrpcAddr     string
	OTelToken        string
	OTelMaxBodyBytes int
	OTelSourceID     string
	OTelTLSCertFile  string
	OTelTLSKeyFile   string
	OTelTLSClientCA  string
	// PrometheusWrite* 配置 Prometheus Remote Write v1/v2 接收适配器（FR-ING-03）；
	// Token 仅由环境变量或 Secret 注入，配置监听地址时必须提供。
	PrometheusWriteAddr         string
	PrometheusWritePath         string
	PrometheusWriteToken        string
	PrometheusWriteMaxBodyBytes int
	PrometheusWriteSourceID     string
	PrometheusWriteTLSCertFile  string
	PrometheusWriteTLSKeyFile   string
	PrometheusWriteTLSClientCA  string
}

func Load() Config {
	return Config{
		Addr:     env("DATA_PLANE_ADDR", ":8081"),
		RegionID: env("REGION_ID", "region-local"),
		Version:  env("SERVICE_VERSION", "0.1.0"),
		Ingest: Ingest{
			SyslogUDPAddr:               env("INGEST_SYSLOG_UDP_ADDR", ""),
			SyslogTCPAddr:               env("INGEST_SYSLOG_TCP_ADDR", ""),
			SyslogTLSAddr:               env("INGEST_SYSLOG_TLS_ADDR", ""),
			SyslogTLSCertFile:           env("INGEST_SYSLOG_TLS_CERT_FILE", ""),
			SyslogTLSKeyFile:            env("INGEST_SYSLOG_TLS_KEY_FILE", ""),
			SyslogTLSClientCAFile:       env("INGEST_SYSLOG_TLS_CLIENT_CA_FILE", ""),
			SyslogSourceID:              env("INGEST_SYSLOG_SOURCE_ID", "syslog-default"),
			PullURL:                     env("INGEST_PULL_URL", ""),
			PullInterval:                durationEnv("INGEST_PULL_INTERVAL", 30*time.Second),
			PullSourceID:                env("INGEST_PULL_SOURCE_ID", "http-pull-default"),
			HTTPTimeout:                 durationEnv("INGEST_HTTP_TIMEOUT", 10*time.Second),
			PullCAFile:                  env("INGEST_PULL_CA_FILE", ""),
			PullClientCertFile:          env("INGEST_PULL_CLIENT_CERT_FILE", ""),
			PullClientKeyFile:           env("INGEST_PULL_CLIENT_KEY_FILE", ""),
			PullRequireTLS:              envBool("INGEST_PULL_REQUIRE_TLS", false),
			RatePerSecond:               floatEnv("INGEST_RATE_PER_SEC", 1000),
			Burst:                       intEnv("INGEST_BURST", 1000),
			MaxInFlight:                 intEnv("INGEST_MAX_IN_FLIGHT", 256),
			DeadLetterSize:              intEnv("INGEST_DLQ_SIZE", 1000),
			ErrorPolicyRefreshInterval:  durationEnv("INGEST_ERROR_POLICY_REFRESH_INTERVAL", 30*time.Second),
			MaxSampleBytes:              intEnv("INGEST_DLQ_MAX_SAMPLE_BYTES", 4096),
			OutputPath:                  env("INGEST_OUTPUT_PATH", ""),
			DedupTTL:                    durationEnv("INGEST_DEDUP_TTL", 24*time.Hour),
			DedupMaxEntries:             intEnv("INGEST_DEDUP_MAX_ENTRIES", 100000),
			DedupRedisAddr:              env("INGEST_DEDUP_REDIS_ADDR", ""),
			DedupRedisPassword:          os.Getenv("INGEST_DEDUP_REDIS_PASSWORD"),
			DedupRedisPasswordFile:      os.Getenv("INGEST_DEDUP_REDIS_PASSWORD_FILE"),
			DedupRedisDB:                intEnv("INGEST_DEDUP_REDIS_DB", 0),
			ProcessPluginsFile:          env("INGEST_PROCESS_PLUGINS_FILE", ""),
			WebhookAddr:                 os.Getenv("INGEST_WEBHOOK_ADDR"),
			WebhookPath:                 env("INGEST_WEBHOOK_PATH", "/api/v1/ingest/webhook"),
			WebhookSourceID:             env("INGEST_WEBHOOK_SOURCE_ID", "webhook-default"),
			WebhookToken:                os.Getenv("INGEST_WEBHOOK_TOKEN"),
			WebhookMaxBodyBytes:         intEnvExact("INGEST_WEBHOOK_MAX_BODY_BYTES", 1<<20),
			WebhookTLSCertFile:          env("INGEST_WEBHOOK_TLS_CERT_FILE", ""),
			WebhookTLSKeyFile:           env("INGEST_WEBHOOK_TLS_KEY_FILE", ""),
			WebhookTLSClientCA:          env("INGEST_WEBHOOK_TLS_CLIENT_CA_FILE", ""),
			DHCPUDPAddr:                 os.Getenv("INGEST_DHCP_UDP_ADDR"),
			DHCPSourceID:                env("INGEST_DHCP_SOURCE_ID", "dhcp-default"),
			DNSUDPAddr:                  os.Getenv("INGEST_DNS_UDP_ADDR"),
			DNSTCPAddr:                  os.Getenv("INGEST_DNS_TCP_ADDR"),
			DNSSourceID:                 env("INGEST_DNS_SOURCE_ID", "dns-default"),
			RadiusUDPAddr:               os.Getenv("INGEST_RADIUS_UDP_ADDR"),
			RadiusSecret:                os.Getenv("INGEST_RADIUS_SECRET"),
			RadiusSourceID:              env("INGEST_RADIUS_SOURCE_ID", "radius-default"),
			SNMPUDPAddr:                 os.Getenv("INGEST_SNMP_UDP_ADDR"),
			SNMPCommunity:               os.Getenv("INGEST_SNMP_COMMUNITY"),
			SNMPV3User:                  os.Getenv("INGEST_SNMP_V3_USER"),
			SNMPV3AuthProtocol:          os.Getenv("INGEST_SNMP_V3_AUTH_PROTOCOL"),
			SNMPV3AuthPassphrase:        os.Getenv("INGEST_SNMP_V3_AUTH_PASS"),
			SNMPV3PrivProtocol:          os.Getenv("INGEST_SNMP_V3_PRIV_PROTOCOL"),
			SNMPV3PrivPassphrase:        os.Getenv("INGEST_SNMP_V3_PRIV_PASS"),
			SNMPSourceID:                env("INGEST_SNMP_SOURCE_ID", "snmp-default"),
			FlowUDPAddr:                 os.Getenv("INGEST_FLOW_UDP_ADDR"),
			FlowSourceID:                env("INGEST_FLOW_SOURCE_ID", "flow-default"),
			TacacsTCPAddr:               os.Getenv("INGEST_TACACS_TCP_ADDR"),
			TacacsSecret:                os.Getenv("INGEST_TACACS_SECRET"),
			TacacsSourceID:              env("INGEST_TACACS_SOURCE_ID", "tacacs-default"),
			PrometheusPullURL:           os.Getenv("INGEST_PROMETHEUS_PULL_URL"),
			PrometheusPullInterval:      durationEnv("INGEST_PROMETHEUS_PULL_INTERVAL", 30*time.Second),
			PrometheusPullTimeout:       durationEnv("INGEST_PROMETHEUS_PULL_TIMEOUT", 10*time.Second),
			PrometheusPullSourceID:      env("INGEST_PROMETHEUS_PULL_SOURCE_ID", "prometheus-pull"),
			PrometheusWriteAddr:         os.Getenv("INGEST_PROMETHEUS_WRITE_ADDR"),
			PrometheusWritePath:         env("INGEST_PROMETHEUS_WRITE_PATH", "/api/v1/prometheus/write"),
			PrometheusWriteToken:        os.Getenv("INGEST_PROMETHEUS_WRITE_TOKEN"),
			PrometheusWriteMaxBodyBytes: intEnvExact("INGEST_PROMETHEUS_WRITE_MAX_BODY_BYTES", 4<<20),
			PrometheusWriteSourceID:     env("INGEST_PROMETHEUS_WRITE_SOURCE_ID", "prometheus-write"),
			PrometheusWriteTLSCertFile:  env("INGEST_PROMETHEUS_WRITE_TLS_CERT_FILE", ""),
			PrometheusWriteTLSKeyFile:   env("INGEST_PROMETHEUS_WRITE_TLS_KEY_FILE", ""),
			PrometheusWriteTLSClientCA:  env("INGEST_PROMETHEUS_WRITE_TLS_CLIENT_CA_FILE", ""),
			OTelAddr:                    os.Getenv("INGEST_OTEL_ADDR"),
			OTelGrpcAddr:                os.Getenv("INGEST_OTEL_GRPC_ADDR"),
			OTelToken:                   os.Getenv("INGEST_OTEL_TOKEN"),
			OTelMaxBodyBytes:            intEnvExact("INGEST_OTEL_MAX_BODY_BYTES", 4<<20),
			OTelSourceID:                env("INGEST_OTEL_SOURCE_ID", "otel-http"),
			OTelTLSCertFile:             env("INGEST_OTEL_TLS_CERT_FILE", ""),
			OTelTLSKeyFile:              env("INGEST_OTEL_TLS_KEY_FILE", ""),
			OTelTLSClientCA:             env("INGEST_OTEL_TLS_CLIENT_CA_FILE", ""),
			InfluxAddr:                  os.Getenv("INGEST_INFLUX_ADDR"),
			InfluxPath:                  env("INGEST_INFLUX_PATH", "/api/v1/ingest/influx"),
			InfluxToken:                 os.Getenv("INGEST_INFLUX_TOKEN"),
			InfluxMaxBodyBytes:          intEnvExact("INGEST_INFLUX_MAX_BODY_BYTES", 4<<20),
			InfluxSourceID:              env("INGEST_INFLUX_SOURCE_ID", "influx-write"),
			InfluxTLSCertFile:           env("INGEST_INFLUX_TLS_CERT_FILE", ""),
			InfluxTLSKeyFile:            env("INGEST_INFLUX_TLS_KEY_FILE", ""),
			InfluxTLSClientCA:           env("INGEST_INFLUX_TLS_CLIENT_CA_FILE", ""),
			FluentTCPAddr:               os.Getenv("INGEST_FLUENT_TCP_ADDR"),
			FluentMaxFrameBytes:         intEnvExact("INGEST_FLUENT_MAX_FRAME_BYTES", 4<<20),
			FluentReadTimeout:           durationEnv("INGEST_FLUENT_READ_TIMEOUT", 60*time.Second),
			FluentSourceID:              env("INGEST_FLUENT_SOURCE_ID", "fluent-forward"),
			FluentTLSCertFile:           env("INGEST_FLUENT_TLS_CERT_FILE", ""),
			FluentTLSKeyFile:            env("INGEST_FLUENT_TLS_KEY_FILE", ""),
			FluentTLSClientCA:           env("INGEST_FLUENT_TLS_CLIENT_CA_FILE", ""),
			BeatsTCPAddr:                os.Getenv("INGEST_BEATS_TCP_ADDR"),
			BeatsMaxFrameBytes:          intEnvExact("INGEST_BEATS_MAX_FRAME_BYTES", 4<<20),
			BeatsReadTimeout:            durationEnv("INGEST_BEATS_READ_TIMEOUT", 60*time.Second),
			BeatsAckFlush:               durationEnv("INGEST_BEATS_ACK_FLUSH_INTERVAL", 100*time.Millisecond),
			BeatsMaxUnacked:             intEnv("INGEST_BEATS_MAX_UNACKED_FRAMES", 1024),
			BeatsSourceID:               env("INGEST_BEATS_SOURCE_ID", "beats"),
			BeatsTLSCertFile:            env("INGEST_BEATS_TLS_CERT_FILE", ""),
			BeatsTLSKeyFile:             env("INGEST_BEATS_TLS_KEY_FILE", ""),
			BeatsTLSClientCA:            env("INGEST_BEATS_TLS_CLIENT_CA_FILE", ""),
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
			RuleTimeout:    durationEnv("DETECTION_RULE_TIMEOUT", 200*time.Millisecond),
			RiskWindow:     durationEnv("DETECTION_RISK_WINDOW", 5*time.Minute),
			ShadowMode:     envBool("DETECTION_SHADOW_MODE", false),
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
			MaskPlaceholder:         env("L3_MASK_PLACEHOLDER", "***"),
			MaskHostnamePrefix:      intEnvExact("L3_MASK_HOSTNAME_PREFIX", 2),
			MaskHostnameSuffix:      intEnvExact("L3_MASK_HOSTNAME_SUFFIX", 2),
			MaskIPv4Octets:          intEnvExact("L3_MASK_IPV4_OCTETS", 2),
			MaskIPv6Segments:        intEnvExact("L3_MASK_IPV6_SEGMENTS", 1),
			MaskMacOctets:           intEnvExact("L3_MASK_MAC_OCTETS", 3),
			MaskAccountChars:        intEnvExact("L3_MASK_ACCOUNT_CHARS", 1),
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
			PostgresDSN:            os.Getenv("POSTGRES_DSN"),
			KafkaBrokers:           os.Getenv("KAFKA_BROKERS"),
			Topic:                  env("DETECTION_OUTBOX_TOPIC", "detected.results"),
			Interval:               durationEnv("DETECTION_OUTBOX_INTERVAL", time.Second),
			BatchSize:              intEnv("DETECTION_OUTBOX_BATCH_SIZE", 100),
			PublishAttempts:        intEnv("DETECTION_OUTBOX_PUBLISH_ATTEMPTS", 3),
			StoreAttempts:          intEnv("DETECTION_STORE_ATTEMPTS", 3),
			Backoff:                durationEnv("DETECTION_OUTBOX_BACKOFF", 100*time.Millisecond),
			KafkaSecurityProtocol:  env("KAFKA_SECURITY_PROTOCOL", "PLAINTEXT"),
			KafkaSASLMechanism:     env("KAFKA_SASL_MECHANISM", "SCRAM-SHA-256"),
			KafkaSASLUsername:      env("KAFKA_SASL_USERNAME", ""),
			KafkaSASLPassword:      os.Getenv("KAFKA_SASL_PASSWORD"),
			KafkaSASLPasswordFile:  env("KAFKA_SASL_PASSWORD_FILE", ""),
			KafkaTLSCAFile:         env("KAFKA_TLS_CA_FILE", ""),
			KafkaTLSCAPEM:          os.Getenv("KAFKA_TLS_CA_PEM"),
			KafkaTLSClientCertFile: env("KAFKA_TLS_CLIENT_CERT_FILE", ""),
			KafkaTLSClientKeyFile:  env("KAFKA_TLS_CLIENT_KEY_FILE", ""),
			KafkaTLSServerName:     env("KAFKA_TLS_SERVER_NAME", ""),
		},
		Enforcement: Enforcement{
			Enabled:                 envBool("ENFORCEMENT_ENABLED", true),
			ConsumerGroup:           env("ENFORCEMENT_CONSUMER_GROUP", "data-plane-enforcement"),
			BlockTarget:             env("ENFORCEMENT_BLOCK_TARGET", "any"),
			Adapter:                 env("ENFORCEMENT_ADAPTER", "simulator"),
			MaxAttempts:             intEnv("ENFORCEMENT_MAX_ATTEMPTS", 6),
			Backoff:                 durationEnv("ENFORCEMENT_BACKOFF", time.Second),
			CommandLease:            durationEnv("ENFORCEMENT_COMMAND_LEASE", 30*time.Second),
			CircuitFailureThreshold: intEnv("ENFORCEMENT_CIRCUIT_FAILURE_THRESHOLD", 5),
			CircuitOpenTimeout:      durationEnv("ENFORCEMENT_CIRCUIT_OPEN_TIMEOUT", 30*time.Second),
			SimulatorFault:          env("ENFORCEMENT_SIMULATOR_FAULT", ""),
			SimulatorFaultTimes:     intEnv("ENFORCEMENT_SIMULATOR_FAULT_TIMES", 0),
			SimulatorFaultDevice:    env("ENFORCEMENT_SIMULATOR_FAULT_DEVICE_ID_HASH", ""),
			SimulatorReadbackDrift:  envBool("ENFORCEMENT_SIMULATOR_READBACK_MISMATCH", false),
			ApprovalTTL:             durationEnv("ENFORCEMENT_APPROVAL_TTL", 24*time.Hour),
			EffectiveWindow:         durationEnv("ENFORCEMENT_EFFECTIVE_WINDOW", 24*time.Hour),
			RequiredApprovers:       intEnv("ENFORCEMENT_APPROVAL_REQUIRED_APPROVERS", 2),
			SingleOperatorMode:      envBool("ENFORCEMENT_SINGLE_OPERATOR_MODE", false),
			WorkerInterval:          durationEnv("ENFORCEMENT_WORKER_INTERVAL", 2*time.Second),
		},
		Alerting: Alerting{
			WorkerInterval:                durationEnv("ALERT_WORKER_INTERVAL", 2*time.Second),
			EscalateHigh:                  durationEnv("ALERT_ESCALATE_HIGH", 15*time.Minute),
			EscalateCritical:              durationEnv("ALERT_ESCALATE_CRITICAL", 5*time.Minute),
			EscalateHighSecond:            durationEnv("ALERT_ESCALATE_HIGH_SECOND", 30*time.Minute),
			EscalateCriticalSecond:        durationEnv("ALERT_ESCALATE_CRITICAL_SECOND", 15*time.Minute),
			EscalationTargets:             env("ALERT_ESCALATION_TARGETS", ""),
			EscalationChannels:            env("ALERT_ESCALATION_CHANNELS", ""),
			NotifyMaxAttempts:             intEnv("ALERT_NOTIFY_MAX_ATTEMPTS", 3),
			NotifyBackoff:                 durationEnv("ALERT_NOTIFY_BACKOFF", time.Second),
			NotifyChannels:                env("ALERT_NOTIFY_CHANNELS", ""),
			NotifyTemplates:               env("ALERT_NOTIFY_TEMPLATES", ""),
			NotifyTemplatesFile:           env("ALERT_NOTIFY_TEMPLATES_FILE", ""),
			WebhookURL:                    env("ALERT_WEBHOOK_URL", ""),
			WebhookTimeout:                durationEnv("ALERT_WEBHOOK_TIMEOUT", 3*time.Second),
			WebhookSecret:                 env("ALERT_WEBHOOK_SECRET", ""),
			WebhookSecretFile:             env("ALERT_WEBHOOK_SECRET_FILE", ""),
			EmailSMTPAddr:                 env("ALERT_EMAIL_SMTP_ADDR", ""),
			EmailFrom:                     env("ALERT_EMAIL_FROM", ""),
			EmailTo:                       env("ALERT_EMAIL_TO", ""),
			EmailUsername:                 env("ALERT_EMAIL_USERNAME", ""),
			EmailPassword:                 env("ALERT_EMAIL_PASSWORD", ""),
			EmailPasswordFile:             env("ALERT_EMAIL_PASSWORD_FILE", ""),
			EmailTimeout:                  durationEnv("ALERT_EMAIL_TIMEOUT", 5*time.Second),
			SMSURL:                        env("ALERT_SMS_URL", ""),
			SMSSecret:                     env("ALERT_SMS_SECRET", ""),
			SMSSecretFile:                 env("ALERT_SMS_SECRET_FILE", ""),
			SMSTimeout:                    durationEnv("ALERT_SMS_TIMEOUT", 3*time.Second),
			IMURL:                         env("ALERT_IM_URL", ""),
			IMSecret:                      env("ALERT_IM_SECRET", ""),
			IMSecretFile:                  env("ALERT_IM_SECRET_FILE", ""),
			IMTimeout:                     durationEnv("ALERT_IM_TIMEOUT", 3*time.Second),
			MaintenanceWindows:            env("ALERT_MAINTENANCE_WINDOWS", ""),
			MaintenanceWindowsFile:        env("ALERT_MAINTENANCE_WINDOWS_FILE", ""),
			CapacityBackpressureThreshold: uint64(intEnv("ALERT_CAPACITY_BACKPRESSURE_THRESHOLD", 1000)),
			CapacityDeadLetterThreshold:   uint64(intEnv("ALERT_CAPACITY_DLQ_THRESHOLD", 100)),
			CertWarning:                   durationEnv("ALERT_CERT_WARNING", 720*time.Hour),
			CertFiles:                     env("ALERT_CERT_FILES", ""),
			PlatformOpsInterval:           durationEnv("ALERT_PLATFORM_OPS_INTERVAL", 30*time.Second),
			DiskPaths:                     env("ALERT_DISK_PATHS", ""),
			DiskWarningRatio:              floatEnv("ALERT_DISK_WARNING_RATIO", 0.80),
			DiskCriticalRatio:             floatEnv("ALERT_DISK_CRITICAL_RATIO", 0.90),
			ErrorRateThreshold:            floatEnv("ALERT_ERROR_RATE_THRESHOLD", 0.02),
			ErrorRateMinSamples:           intEnv("ALERT_ERROR_RATE_MIN_SAMPLES", 20),
		},
		Demo: Demo{
			Enabled:         envBool("DEMO_MODE", false),
			ControlPlaneURL: env("DEMO_CONTROL_PLANE_URL", "http://127.0.0.1:8080"),
		},
		DeviceLifecycle: DeviceLifecycle{
			Enabled:  envBool("DEVICE_LIFECYCLE_ENABLED", true),
			Interval: durationEnv("DEVICE_LIFECYCLE_INTERVAL", time.Minute),
		},
		Inspection: Inspection{
			Enabled:              envBool("INSPECTION_ENABLED", false),
			Interval:             durationEnv("INSPECTION_INTERVAL", time.Hour),
			ReportDir:            env("INSPECTION_REPORT_DIR", ".artifacts/inspection"),
			CertFiles:            env("INSPECTION_CERT_FILES", ""),
			CertWarning:          durationEnv("INSPECTION_CERT_WARNING", 720*time.Hour),
			DiskPaths:            env("INSPECTION_DISK_PATHS", ""),
			DiskWarningRatio:     floatEnv("INSPECTION_DISK_WARNING_RATIO", 0.80),
			DiskCriticalRatio:    floatEnv("INSPECTION_DISK_CRITICAL_RATIO", 0.90),
			BacklogWarnThreshold: intEnv("INSPECTION_BACKLOG_WARN", 100),
			BacklogFailThreshold: intEnv("INSPECTION_BACKLOG_FAIL", 1000),
			BackupDir:            env("INSPECTION_BACKUP_DIR", ""),
			BackupMaxAge:         durationEnv("INSPECTION_BACKUP_MAX_AGE", 36*time.Hour),
		},
		Autonomy: Autonomy{
			Enabled:            envBool("AUTONOMY_ENABLED", false),
			ControlPlaneURL:    env("AUTONOMY_CONTROL_PLANE_URL", env("DEMO_CONTROL_PLANE_URL", "http://127.0.0.1:8080")),
			SnapshotDir:        env("AUTONOMY_SNAPSHOT_DIR", ".artifacts/autonomy"),
			ActualSnapshotPath: env("AUTONOMY_ACTUAL_SNAPSHOT_PATH", ""),
			ReconcileInterval:  durationEnv("AUTONOMY_RECONCILE_INTERVAL", 5*time.Minute),
		},
		RulesSync: RulesSync{
			Enabled: envBool("RULE_SYNC_ENABLED", false),
			ControlPlaneURL: env(
				"RULE_SYNC_CONTROL_PLANE_URL",
				env("AUTONOMY_CONTROL_PLANE_URL", env("DEMO_CONTROL_PLANE_URL", "http://127.0.0.1:8080")),
			),
			Interval:           durationEnv("RULE_SYNC_INTERVAL", 30*time.Second),
			StatePath:          env("RULE_SYNC_STATE_PATH", ""),
			ActualSnapshotPath: env("RULE_SYNC_ACTUAL_SNAPSHOT_PATH", ""),
		},
		EmergencyStop: EmergencyStop{
			Enabled: envBool("EMERGENCY_STOP_SYNC_ENABLED", false),
			ControlPlaneURL: env(
				"EMERGENCY_STOP_CONTROL_PLANE_URL",
				env("RULE_SYNC_CONTROL_PLANE_URL", env("AUTONOMY_CONTROL_PLANE_URL",
					env("DEMO_CONTROL_PLANE_URL", "http://127.0.0.1:8080"))),
			),
			Interval: durationEnv("EMERGENCY_STOP_SYNC_INTERVAL", 2*time.Second),
		},
		Node: Node{
			Enabled: envBool("NODE_REGISTRY_ENABLED", false),
			NodeID:  env("NODE_ID", "data-plane-"+env("REGION_ID", "region-local")),
			Name:    env("NODE_NAME", "data-plane"),
			Role:    env("NODE_ROLE", "DATA_PLANE"),
			ControlPlaneURL: env(
				"NODE_REGISTRY_CONTROL_PLANE_URL",
				env("RULE_SYNC_CONTROL_PLANE_URL", env("AUTONOMY_CONTROL_PLANE_URL",
					env("DEMO_CONTROL_PLANE_URL", "http://127.0.0.1:8080"))),
			),
			RegistrationToken:     os.Getenv("NODE_REGISTRATION_TOKEN"),
			RegistrationTokenFile: os.Getenv("NODE_REGISTRATION_TOKEN_FILE"),
			TokenPath:             env("NODE_TOKEN_PATH", ".artifacts/node/node-token"),
			HeartbeatInterval:     durationEnv("NODE_HEARTBEAT_INTERVAL", 30*time.Second),
		},
		Datasource: Datasource{
			Enabled:           envBool("DATASOURCE_ENABLED", false),
			SchedulerInterval: durationEnv("DATASOURCE_SCHEDULER_INTERVAL", 30*time.Second),
			HTTPTimeout:       durationEnv("DATASOURCE_HTTP_TIMEOUT", 10*time.Second),
		},
		Lists: Lists{
			Enabled:           envBool("LISTS_ENABLED", false),
			RegionKeyID:       env("LISTS_REGION_KEY_ID", ""),
			RegionKeyIDs:      env("LISTS_REGION_KEY_IDS", ""),
			CacheSize:         intEnv("LISTS_CACHE_SIZE", 128),
			RedisAddr:         env("LISTS_REDIS_ADDR", ""),
			RedisPassword:     os.Getenv("LISTS_REDIS_PASSWORD"),
			RedisPasswordFile: os.Getenv("LISTS_REDIS_PASSWORD_FILE"),
			RedisDB:           intEnv("LISTS_REDIS_DB", 0),
		},
		AutoBlock: AutoBlock{
			Enabled:            envBool("AUTO_BLOCK_ENABLED", false),
			ListID:             env("AUTO_BLOCK_LIST_ID", ""),
			Field:              env("AUTO_BLOCK_FIELD", "ip"),
			TTL:                durationEnv("AUTO_BLOCK_TTL", 24*time.Hour),
			Compliance:         envBool("AUTO_BLOCK_COMPLIANCE", true),
			ThreatRulePrefixes: env("AUTO_BLOCK_THREAT_RULES", ""),
			BehaviorAnomaly:    envBool("AUTO_BLOCK_BEHAVIOR_ANOMALY", false),
		},
		AuditArchive: AuditArchive{
			Enabled:               envBool("AUDIT_ARCHIVE_ENABLED", false),
			Store:                 env("AUDIT_ARCHIVE_STORE", "file"),
			WORMStoreDir:          env("AUDIT_ARCHIVE_WORM_DIR", ".artifacts/audit-worm"),
			StateDir:              env("AUDIT_ARCHIVE_STATE_DIR", ".artifacts/audit-archive"),
			HotRetentionDays:      intEnv("AUDIT_HOT_RETENTION_DAYS", 180),
			ArchiveRetentionYears: intEnv("AUDIT_ARCHIVE_RETENTION_YEARS", 3),
			ScheduleInterval:      durationEnv("AUDIT_ARCHIVE_INTERVAL", 24*time.Hour),
			MaxBatch:              intEnv("AUDIT_ARCHIVE_MAX_BATCH", 5000),
			MaxPending:            intEnv("AUDIT_ARCHIVE_MAX_PENDING", 100),
			ControlPlaneURL:       env("AUDIT_ARCHIVE_CONTROL_PLANE_URL", env("DEMO_CONTROL_PLANE_URL", "http://127.0.0.1:8080")),
			S3Endpoint:            env("AUDIT_ARCHIVE_S3_ENDPOINT", ""),
			S3Region:              env("AUDIT_ARCHIVE_S3_REGION", "us-east-1"),
			S3AccessKey:           env("AUDIT_ARCHIVE_S3_ACCESS_KEY", ""),
			S3SecretKey:           env("AUDIT_ARCHIVE_S3_SECRET_KEY", ""),
			S3SecretKeyFile:       env("AUDIT_ARCHIVE_S3_SECRET_KEY_FILE", ""),
			S3SessionToken:        env("AUDIT_ARCHIVE_S3_SESSION_TOKEN", ""),
			S3SessionTokenFile:    env("AUDIT_ARCHIVE_S3_SESSION_TOKEN_FILE", ""),
			// 默认使用 COMPLIANCE 且禁止绕过锁定；仅本地验证可显式覆盖为 GOVERNANCE。
			S3ObjectLockMode:    env("AUDIT_ARCHIVE_S3_OBJECT_LOCK_MODE", "COMPLIANCE"),
			S3BypassGovernance:  envBool("AUDIT_ARCHIVE_S3_BYPASS_GOVERNANCE", false),
			S3AutoCreateBuckets: envBool("AUDIT_ARCHIVE_S3_AUTO_CREATE_BUCKETS", false),
			S3Timeout:           durationEnv("AUDIT_ARCHIVE_S3_TIMEOUT", 10*time.Second),
		},
		Admission: Admission{
			Enabled:           envBool("ADMISSION_ENABLED", false),
			Mode:              env("ADMISSION_MODE", "simulator"),
			AuthorizedVLAN:    env("ADMISSION_AUTHORIZED_VLAN", "100"),
			QuarantineVLAN:    env("ADMISSION_QUARANTINE_VLAN", "999"),
			NASID:             env("ADMISSION_NAS_ID", "nas-sim"),
			RadiusSecret:      os.Getenv("ADMISSION_RADIUS_SECRET"),
			RadiusSecretFile:  os.Getenv("ADMISSION_RADIUS_SECRET_FILE"),
			CoATarget:         env("ADMISSION_COA_TARGET", ""),
			DHCPGatewayURL:    env("ADMISSION_DHCP_GATEWAY_URL", ""),
			GatewaySecret:     os.Getenv("ADMISSION_GATEWAY_SECRET"),
			GatewaySecretFile: os.Getenv("ADMISSION_GATEWAY_SECRET_FILE"),
			NACURL:            env("ADMISSION_NAC_URL", ""),
			NACToken:          os.Getenv("ADMISSION_NAC_TOKEN"),
			NACTokenFile:      os.Getenv("ADMISSION_NAC_TOKEN_FILE"),
			Timeout:           durationEnv("ADMISSION_TIMEOUT", 2*time.Second),
			Attempts:          intEnv("ADMISSION_ATTEMPTS", 3),
		},
		Behavior: Behavior{
			URL:           env("BEHAVIOR_BASELINE_URL", ""),
			ModelName:     env("BEHAVIOR_MODEL_NAME", "behavior-baseline"),
			Timeout:       durationEnv("BEHAVIOR_TIMEOUT", 100*time.Millisecond),
			BatchSize:     intEnv("BEHAVIOR_BATCH_SIZE", 20),
			FlushInterval: durationEnv("BEHAVIOR_FLUSH_INTERVAL", 30*time.Second),
			MaxBuffered:   intEnv("BEHAVIOR_MAX_BUFFERED_EVENTS", 500),
		},
		ControlPlane: ControlPlane{
			APIKey:         os.Getenv("CONTROL_PLANE_API_KEY"),
			APIKeyFile:     env("CONTROL_PLANE_API_KEY_FILE", ""),
			CAFile:         env("CONTROL_PLANE_TLS_CA_FILE", ""),
			ClientCertFile: env("CONTROL_PLANE_TLS_CLIENT_CERT_FILE", ""),
			ClientKeyFile:  env("CONTROL_PLANE_TLS_CLIENT_KEY_FILE", ""),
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

// intEnvExact 解析允许 0 的整数配置；非法值返回 -1 交由启动校验 fail-closed。
func intEnvExact(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return -1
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
