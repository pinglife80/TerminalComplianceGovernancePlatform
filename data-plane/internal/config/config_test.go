package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadKafkaSecurityConfig(t *testing.T) {
	t.Setenv("KAFKA_SECURITY_PROTOCOL", "SASL_SSL")
	t.Setenv("KAFKA_SASL_MECHANISM", "SCRAM-SHA-512")
	t.Setenv("KAFKA_SASL_USERNAME", "tcgp-data-plane")
	t.Setenv("KAFKA_SASL_PASSWORD_FILE", "/run/secrets/kafka_sasl_password")
	t.Setenv("KAFKA_TLS_CA_FILE", "/run/secrets/kafka_tls_ca")
	t.Setenv("KAFKA_TLS_CA_PEM", "")
	t.Setenv("KAFKA_TLS_SERVER_NAME", "kafka.internal")
	t.Setenv("KAFKA_TLS_CLIENT_CERT_FILE", "/run/secrets/kafka_client.crt")
	t.Setenv("KAFKA_TLS_CLIENT_KEY_FILE", "/run/secrets/kafka_client.key")
	cfg := Load()
	if cfg.Delivery.KafkaSecurityProtocol != "SASL_SSL" ||
		cfg.Delivery.KafkaSASLMechanism != "SCRAM-SHA-512" ||
		cfg.Delivery.KafkaSASLUsername != "tcgp-data-plane" ||
		cfg.Delivery.KafkaSASLPasswordFile != "/run/secrets/kafka_sasl_password" ||
		cfg.Delivery.KafkaTLSCAFile != "/run/secrets/kafka_tls_ca" ||
		cfg.Delivery.KafkaTLSServerName != "kafka.internal" ||
		cfg.Delivery.KafkaTLSClientCertFile != "/run/secrets/kafka_client.crt" ||
		cfg.Delivery.KafkaTLSClientKeyFile != "/run/secrets/kafka_client.key" {
		t.Fatalf("unexpected kafka security config: %+v", cfg.Delivery)
	}
	for _, key := range []string{
		"KAFKA_SECURITY_PROTOCOL", "KAFKA_SASL_MECHANISM", "KAFKA_SASL_USERNAME",
		"KAFKA_SASL_PASSWORD_FILE", "KAFKA_TLS_CA_FILE", "KAFKA_TLS_CA_PEM",
		"KAFKA_TLS_SERVER_NAME", "KAFKA_TLS_CLIENT_CERT_FILE", "KAFKA_TLS_CLIENT_KEY_FILE",
	} {
		t.Setenv(key, "")
	}
	defaults := Load()
	if defaults.Delivery.KafkaSecurityProtocol != "PLAINTEXT" ||
		defaults.Delivery.KafkaSASLMechanism != "SCRAM-SHA-256" ||
		defaults.Delivery.KafkaSASLUsername != "" {
		t.Fatalf("unexpected kafka security defaults: %+v", defaults.Delivery)
	}
}

func TestLoadL3VaultConfig(t *testing.T) {
	t.Setenv("L3_KMS_PROVIDER", "vault")
	t.Setenv("L3_KMS_KEY_ID", "region-local-l3")
	t.Setenv("L3_HMAC_TENANT_KEY_ID", "tenant-master-hmac")
	t.Setenv("L3_HMAC_PREVIOUS_TENANT_KEY_ID", "tenant-master-hmac-v1")
	t.Setenv("L3_HMAC_PREVIOUS_KEY_VERSION", "1")
	t.Setenv("L3_LEGACY_DECRYPTION_KEY", "legacy-secret")
	t.Setenv("L3_VAULT_ADDR", "https://vault.example.test:8200")
	t.Setenv("L3_VAULT_TOKEN", "vault-token")
	t.Setenv("L3_VAULT_TOKEN_FILE", "/run/secrets/vault_token")
	t.Setenv("L3_VAULT_NAMESPACE", "tenant-a")
	t.Setenv("L3_VAULT_TRANSIT_MOUNT", "transit-custom")
	t.Setenv("L3_VAULT_KEY_PREFIX", "tcgp-")
	t.Setenv("L3_VAULT_TLS_CA_FILE", "/run/secrets/vault-ca.pem")
	t.Setenv("L3_VAULT_CLIENT_CERT_FILE", "/run/secrets/vault-client.crt")
	t.Setenv("L3_VAULT_CLIENT_KEY_FILE", "/run/secrets/vault-client.key")
	t.Setenv("L3_VAULT_TIMEOUT", "8s")

	cfg := Load()
	if cfg.L3.Provider != "vault" || cfg.L3.KeyID != "region-local-l3" ||
		cfg.L3.HMACTenantKeyID != "tenant-master-hmac" ||
		cfg.L3.HMACPreviousTenantKeyID != "tenant-master-hmac-v1" ||
		cfg.L3.HMACPreviousKeyVersion != "1" ||
		cfg.L3.LegacyDecryptionKey != "legacy-secret" {
		t.Fatalf("unexpected L3 provider config: %+v", cfg.L3)
	}
	vault := cfg.L3.Vault
	if vault.Addr != "https://vault.example.test:8200" || vault.Token != "vault-token" ||
		vault.TokenFile != "/run/secrets/vault_token" || vault.Namespace != "tenant-a" ||
		vault.TransitMount != "transit-custom" || vault.KeyPrefix != "tcgp-" ||
		vault.CAFile != "/run/secrets/vault-ca.pem" ||
		vault.ClientCertFile != "/run/secrets/vault-client.crt" ||
		vault.ClientKeyFile != "/run/secrets/vault-client.key" ||
		vault.Timeout != 8*time.Second {
		t.Fatalf("unexpected Vault KMS config: %+v", vault)
	}
}

func TestLoadL3Defaults(t *testing.T) {
	for _, key := range []string{
		"L3_KMS_PROVIDER", "L3_KMS_KEY_ID", "L3_HMAC_TENANT_KEY_ID",
		"L3_HMAC_PREVIOUS_TENANT_KEY_ID", "L3_HMAC_PREVIOUS_KEY_VERSION", "L3_LEGACY_DECRYPTION_KEY",
		"L3_VAULT_ADDR", "L3_VAULT_TOKEN", "L3_VAULT_TOKEN_FILE", "L3_VAULT_NAMESPACE",
		"L3_VAULT_TRANSIT_MOUNT", "L3_VAULT_KEY_PREFIX", "L3_VAULT_TLS_CA_FILE",
		"L3_VAULT_CLIENT_CERT_FILE", "L3_VAULT_CLIENT_KEY_FILE", "L3_VAULT_TIMEOUT",
		"L3_MASK_PLACEHOLDER", "L3_MASK_HOSTNAME_PREFIX", "L3_MASK_HOSTNAME_SUFFIX",
		"L3_MASK_IPV4_OCTETS", "L3_MASK_IPV6_SEGMENTS", "L3_MASK_MAC_OCTETS", "L3_MASK_ACCOUNT_CHARS",
	} {
		t.Setenv(key, "")
	}
	cfg := Load()
	if cfg.L3.Provider != "fake" || cfg.L3.HMACTenantKeyID != "tenant-hmac" ||
		cfg.L3.HMACPreviousTenantKeyID != "" || cfg.L3.HMACPreviousKeyVersion != "" ||
		cfg.L3.Vault.TransitMount != "transit" || cfg.L3.Vault.Timeout != 5*time.Second {
		t.Fatalf("unexpected L3 defaults: %+v", cfg.L3)
	}
	if cfg.L3.MaskPlaceholder != "***" || cfg.L3.MaskHostnamePrefix != 2 ||
		cfg.L3.MaskHostnameSuffix != 2 || cfg.L3.MaskIPv4Octets != 2 ||
		cfg.L3.MaskIPv6Segments != 1 || cfg.L3.MaskMacOctets != 3 || cfg.L3.MaskAccountChars != 1 {
		t.Fatalf("unexpected L3 mask defaults: %+v", cfg.L3)
	}
}

func TestLoadL3MaskPolicyConfig(t *testing.T) {
	t.Setenv("L3_MASK_PLACEHOLDER", "#")
	t.Setenv("L3_MASK_HOSTNAME_PREFIX", "0")
	t.Setenv("L3_MASK_HOSTNAME_SUFFIX", "1")
	t.Setenv("L3_MASK_IPV4_OCTETS", "1")
	t.Setenv("L3_MASK_IPV6_SEGMENTS", "0")
	t.Setenv("L3_MASK_MAC_OCTETS", "2")
	t.Setenv("L3_MASK_ACCOUNT_CHARS", "0")

	cfg := Load()
	if cfg.L3.MaskPlaceholder != "#" || cfg.L3.MaskHostnamePrefix != 0 ||
		cfg.L3.MaskHostnameSuffix != 1 || cfg.L3.MaskIPv4Octets != 1 ||
		cfg.L3.MaskIPv6Segments != 0 || cfg.L3.MaskMacOctets != 2 || cfg.L3.MaskAccountChars != 0 {
		t.Fatalf("unexpected L3 mask config: %+v", cfg.L3)
	}

	t.Setenv("L3_MASK_MAC_OCTETS", "not-a-number")
	if cfg := Load(); cfg.L3.MaskMacOctets != -1 {
		t.Fatalf("invalid mask env should fail closed, got %d", cfg.L3.MaskMacOctets)
	}
}

func TestLoadIngestTLSConfig(t *testing.T) {
	t.Setenv("INGEST_SYSLOG_TLS_ADDR", ":6514")
	t.Setenv("INGEST_SYSLOG_TLS_CERT_FILE", "/var/run/secrets/tcgp/syslog.crt")
	t.Setenv("INGEST_SYSLOG_TLS_KEY_FILE", "/var/run/secrets/tcgp/syslog.key")
	t.Setenv("INGEST_SYSLOG_TLS_CLIENT_CA_FILE", "/var/run/secrets/tcgp/clients-ca.pem")
	t.Setenv("INGEST_PULL_URL", "https://collector.example.test/records")
	t.Setenv("INGEST_PULL_CA_FILE", "/var/run/secrets/tcgp/pull-ca.pem")
	t.Setenv("INGEST_PULL_CLIENT_CERT_FILE", "/var/run/secrets/tcgp/pull-client.crt")
	t.Setenv("INGEST_PULL_CLIENT_KEY_FILE", "/var/run/secrets/tcgp/pull-client.key")
	t.Setenv("INGEST_PULL_REQUIRE_TLS", "true")
	t.Setenv("INGEST_HTTP_TIMEOUT", "5s")

	cfg := Load()
	if cfg.Ingest.SyslogTLSAddr != ":6514" ||
		cfg.Ingest.SyslogTLSCertFile != "/var/run/secrets/tcgp/syslog.crt" ||
		cfg.Ingest.SyslogTLSKeyFile != "/var/run/secrets/tcgp/syslog.key" ||
		cfg.Ingest.SyslogTLSClientCAFile != "/var/run/secrets/tcgp/clients-ca.pem" {
		t.Fatalf("unexpected syslog tls config: %+v", cfg.Ingest)
	}
	if cfg.Ingest.PullCAFile != "/var/run/secrets/tcgp/pull-ca.pem" ||
		cfg.Ingest.PullClientCertFile != "/var/run/secrets/tcgp/pull-client.crt" ||
		cfg.Ingest.PullClientKeyFile != "/var/run/secrets/tcgp/pull-client.key" ||
		!cfg.Ingest.PullRequireTLS || cfg.Ingest.HTTPTimeout != 5*time.Second {
		t.Fatalf("unexpected pull tls config: %+v", cfg.Ingest)
	}
}

func TestLoadIngestWebhookConfig(t *testing.T) {
	for _, key := range []string{
		"INGEST_WEBHOOK_ADDR", "INGEST_WEBHOOK_PATH", "INGEST_WEBHOOK_SOURCE_ID",
		"INGEST_WEBHOOK_TOKEN", "INGEST_WEBHOOK_MAX_BODY_BYTES",
	} {
		t.Setenv(key, "")
	}
	cfg := Load()
	if cfg.Ingest.WebhookAddr != "" || cfg.Ingest.WebhookPath != "/api/v1/ingest/webhook" ||
		cfg.Ingest.WebhookSourceID != "webhook-default" || cfg.Ingest.WebhookToken != "" ||
		cfg.Ingest.WebhookMaxBodyBytes != 1<<20 {
		t.Fatalf("unexpected webhook defaults: %+v", cfg.Ingest)
	}

	t.Setenv("INGEST_WEBHOOK_ADDR", ":18090")
	t.Setenv("INGEST_WEBHOOK_PATH", "/custom/webhook")
	t.Setenv("INGEST_WEBHOOK_SOURCE_ID", "webhook-custom")
	t.Setenv("INGEST_WEBHOOK_TOKEN", "webhook-secret-token")
	t.Setenv("INGEST_WEBHOOK_MAX_BODY_BYTES", "4096")
	cfg = Load()
	if cfg.Ingest.WebhookAddr != ":18090" || cfg.Ingest.WebhookPath != "/custom/webhook" ||
		cfg.Ingest.WebhookSourceID != "webhook-custom" ||
		cfg.Ingest.WebhookToken != "webhook-secret-token" ||
		cfg.Ingest.WebhookMaxBodyBytes != 4096 {
		t.Fatalf("unexpected webhook config: %+v", cfg.Ingest)
	}

	t.Setenv("INGEST_WEBHOOK_MAX_BODY_BYTES", "not-a-number")
	if cfg := Load(); cfg.Ingest.WebhookMaxBodyBytes != -1 {
		t.Fatalf("invalid webhook max body env should fail closed, got %d", cfg.Ingest.WebhookMaxBodyBytes)
	}
}

func TestLoadIngestPrometheusConfig(t *testing.T) {
	for _, key := range []string{
		"INGEST_PROMETHEUS_PULL_URL", "INGEST_PROMETHEUS_PULL_INTERVAL",
		"INGEST_PROMETHEUS_PULL_TIMEOUT", "INGEST_PROMETHEUS_PULL_SOURCE_ID",
		"INGEST_PROMETHEUS_WRITE_ADDR", "INGEST_PROMETHEUS_WRITE_PATH",
		"INGEST_PROMETHEUS_WRITE_TOKEN", "INGEST_PROMETHEUS_WRITE_MAX_BODY_BYTES",
		"INGEST_PROMETHEUS_WRITE_SOURCE_ID",
	} {
		t.Setenv(key, "")
	}
	cfg := Load()
	if cfg.Ingest.PrometheusPullURL != "" ||
		cfg.Ingest.PrometheusPullInterval != 30*time.Second ||
		cfg.Ingest.PrometheusPullTimeout != 10*time.Second ||
		cfg.Ingest.PrometheusPullSourceID != "prometheus-pull" ||
		cfg.Ingest.PrometheusWriteAddr != "" ||
		cfg.Ingest.PrometheusWritePath != "/api/v1/prometheus/write" ||
		cfg.Ingest.PrometheusWriteToken != "" ||
		cfg.Ingest.PrometheusWriteMaxBodyBytes != 4<<20 ||
		cfg.Ingest.PrometheusWriteSourceID != "prometheus-write" {
		t.Fatalf("unexpected prometheus defaults: %+v", cfg.Ingest)
	}

	t.Setenv("INGEST_PROMETHEUS_PULL_URL", "http://127.0.0.1:19090/metrics")
	t.Setenv("INGEST_PROMETHEUS_PULL_INTERVAL", "15s")
	t.Setenv("INGEST_PROMETHEUS_PULL_TIMEOUT", "5s")
	t.Setenv("INGEST_PROMETHEUS_PULL_SOURCE_ID", "prometheus-pull-custom")
	t.Setenv("INGEST_PROMETHEUS_WRITE_ADDR", ":19091")
	t.Setenv("INGEST_PROMETHEUS_WRITE_PATH", "/custom/prom/write")
	t.Setenv("INGEST_PROMETHEUS_WRITE_TOKEN", "prometheus-write-token-0123456789")
	t.Setenv("INGEST_PROMETHEUS_WRITE_MAX_BODY_BYTES", "8192")
	t.Setenv("INGEST_PROMETHEUS_WRITE_SOURCE_ID", "prometheus-write-custom")
	cfg = Load()
	if cfg.Ingest.PrometheusPullURL != "http://127.0.0.1:19090/metrics" ||
		cfg.Ingest.PrometheusPullInterval != 15*time.Second ||
		cfg.Ingest.PrometheusPullTimeout != 5*time.Second ||
		cfg.Ingest.PrometheusPullSourceID != "prometheus-pull-custom" ||
		cfg.Ingest.PrometheusWriteAddr != ":19091" ||
		cfg.Ingest.PrometheusWritePath != "/custom/prom/write" ||
		cfg.Ingest.PrometheusWriteToken != "prometheus-write-token-0123456789" ||
		cfg.Ingest.PrometheusWriteMaxBodyBytes != 8192 ||
		cfg.Ingest.PrometheusWriteSourceID != "prometheus-write-custom" {
		t.Fatalf("unexpected prometheus config: %+v", cfg.Ingest)
	}

	t.Setenv("INGEST_PROMETHEUS_WRITE_MAX_BODY_BYTES", "not-a-number")
	if cfg := Load(); cfg.Ingest.PrometheusWriteMaxBodyBytes != -1 {
		t.Fatalf("invalid prometheus max body env should fail closed, got %d",
			cfg.Ingest.PrometheusWriteMaxBodyBytes)
	}
}

func TestLoadIngestOTelConfig(t *testing.T) {
	for _, key := range []string{
		"INGEST_OTEL_ADDR", "INGEST_OTEL_TOKEN", "INGEST_OTEL_MAX_BODY_BYTES", "INGEST_OTEL_SOURCE_ID",
	} {
		t.Setenv(key, "")
	}
	cfg := Load()
	if cfg.Ingest.OTelAddr != "" || cfg.Ingest.OTelToken != "" ||
		cfg.Ingest.OTelMaxBodyBytes != 4<<20 || cfg.Ingest.OTelSourceID != "otel-http" {
		t.Fatalf("unexpected otel defaults: %+v", cfg.Ingest)
	}
	t.Setenv("INGEST_OTEL_ADDR", ":4318")
	t.Setenv("INGEST_OTEL_TOKEN", "otel-http-token-0123456789abcdef")
	t.Setenv("INGEST_OTEL_MAX_BODY_BYTES", "8192")
	t.Setenv("INGEST_OTEL_SOURCE_ID", "otel-compose")
	cfg = Load()
	if cfg.Ingest.OTelAddr != ":4318" ||
		cfg.Ingest.OTelToken != "otel-http-token-0123456789abcdef" ||
		cfg.Ingest.OTelMaxBodyBytes != 8192 || cfg.Ingest.OTelSourceID != "otel-compose" {
		t.Fatalf("unexpected otel config: %+v", cfg.Ingest)
	}
	t.Setenv("INGEST_OTEL_MAX_BODY_BYTES", "not-a-number")
	if cfg := Load(); cfg.Ingest.OTelMaxBodyBytes != -1 {
		t.Fatalf("invalid otel max body env should fail closed, got %d", cfg.Ingest.OTelMaxBodyBytes)
	}
}

func TestLoadIngestInfluxConfig(t *testing.T) {
	for _, key := range []string{
		"INGEST_INFLUX_ADDR", "INGEST_INFLUX_PATH", "INGEST_INFLUX_TOKEN",
		"INGEST_INFLUX_MAX_BODY_BYTES", "INGEST_INFLUX_SOURCE_ID",
	} {
		t.Setenv(key, "")
	}
	cfg := Load()
	if cfg.Ingest.InfluxAddr != "" || cfg.Ingest.InfluxPath != "/api/v1/ingest/influx" ||
		cfg.Ingest.InfluxToken != "" || cfg.Ingest.InfluxMaxBodyBytes != 4<<20 ||
		cfg.Ingest.InfluxSourceID != "influx-write" {
		t.Fatalf("unexpected influx defaults: %+v", cfg.Ingest)
	}
	t.Setenv("INGEST_INFLUX_ADDR", ":19093")
	t.Setenv("INGEST_INFLUX_PATH", "/custom/influx")
	t.Setenv("INGEST_INFLUX_TOKEN", "influx-write-token-0123456789")
	t.Setenv("INGEST_INFLUX_MAX_BODY_BYTES", "8192")
	t.Setenv("INGEST_INFLUX_SOURCE_ID", "influx-compose")
	cfg = Load()
	if cfg.Ingest.InfluxAddr != ":19093" || cfg.Ingest.InfluxPath != "/custom/influx" ||
		cfg.Ingest.InfluxToken != "influx-write-token-0123456789" ||
		cfg.Ingest.InfluxMaxBodyBytes != 8192 || cfg.Ingest.InfluxSourceID != "influx-compose" {
		t.Fatalf("unexpected influx config: %+v", cfg.Ingest)
	}
	t.Setenv("INGEST_INFLUX_MAX_BODY_BYTES", "not-a-number")
	if cfg := Load(); cfg.Ingest.InfluxMaxBodyBytes != -1 {
		t.Fatalf("invalid influx max body env should fail closed, got %d", cfg.Ingest.InfluxMaxBodyBytes)
	}
}

func TestLoadIngestFluentConfig(t *testing.T) {
	for _, key := range []string{
		"INGEST_FLUENT_TCP_ADDR", "INGEST_FLUENT_MAX_FRAME_BYTES",
		"INGEST_FLUENT_READ_TIMEOUT", "INGEST_FLUENT_SOURCE_ID",
	} {
		t.Setenv(key, "")
	}
	cfg := Load()
	if cfg.Ingest.FluentTCPAddr != "" || cfg.Ingest.FluentMaxFrameBytes != 4<<20 ||
		cfg.Ingest.FluentReadTimeout != 60*time.Second || cfg.Ingest.FluentSourceID != "fluent-forward" {
		t.Fatalf("unexpected fluent defaults: %+v", cfg.Ingest)
	}
	t.Setenv("INGEST_FLUENT_TCP_ADDR", ":24224")
	t.Setenv("INGEST_FLUENT_MAX_FRAME_BYTES", "8192")
	t.Setenv("INGEST_FLUENT_READ_TIMEOUT", "15s")
	t.Setenv("INGEST_FLUENT_SOURCE_ID", "fluent-compose")
	cfg = Load()
	if cfg.Ingest.FluentTCPAddr != ":24224" || cfg.Ingest.FluentMaxFrameBytes != 8192 ||
		cfg.Ingest.FluentReadTimeout != 15*time.Second ||
		cfg.Ingest.FluentSourceID != "fluent-compose" {
		t.Fatalf("unexpected fluent config: %+v", cfg.Ingest)
	}
	t.Setenv("INGEST_FLUENT_MAX_FRAME_BYTES", "not-a-number")
	if cfg := Load(); cfg.Ingest.FluentMaxFrameBytes != -1 {
		t.Fatalf("invalid fluent max frame env should fail closed, got %d", cfg.Ingest.FluentMaxFrameBytes)
	}
	t.Setenv("INGEST_FLUENT_READ_TIMEOUT", "invalid")
	if cfg := Load(); cfg.Ingest.FluentReadTimeout != 60*time.Second {
		t.Fatalf("invalid fluent read timeout should fall back to default, got %s", cfg.Ingest.FluentReadTimeout)
	}
}

func TestLoadIngestBeatsConfig(t *testing.T) {
	for _, key := range []string{
		"INGEST_BEATS_TCP_ADDR", "INGEST_BEATS_MAX_FRAME_BYTES",
		"INGEST_BEATS_READ_TIMEOUT", "INGEST_BEATS_SOURCE_ID",
	} {
		t.Setenv(key, "")
	}
	cfg := Load()
	if cfg.Ingest.BeatsTCPAddr != "" || cfg.Ingest.BeatsMaxFrameBytes != 4<<20 ||
		cfg.Ingest.BeatsReadTimeout != 60*time.Second || cfg.Ingest.BeatsSourceID != "beats" {
		t.Fatalf("unexpected beats defaults: %+v", cfg.Ingest)
	}
	t.Setenv("INGEST_BEATS_TCP_ADDR", ":5044")
	t.Setenv("INGEST_BEATS_MAX_FRAME_BYTES", "8192")
	t.Setenv("INGEST_BEATS_READ_TIMEOUT", "15s")
	t.Setenv("INGEST_BEATS_SOURCE_ID", "beats-compose")
	cfg = Load()
	if cfg.Ingest.BeatsTCPAddr != ":5044" || cfg.Ingest.BeatsMaxFrameBytes != 8192 ||
		cfg.Ingest.BeatsReadTimeout != 15*time.Second || cfg.Ingest.BeatsSourceID != "beats-compose" {
		t.Fatalf("unexpected beats config: %+v", cfg.Ingest)
	}
	t.Setenv("INGEST_BEATS_MAX_FRAME_BYTES", "not-a-number")
	if cfg := Load(); cfg.Ingest.BeatsMaxFrameBytes != -1 {
		t.Fatalf("invalid beats max frame env should fail closed, got %d", cfg.Ingest.BeatsMaxFrameBytes)
	}
	t.Setenv("INGEST_BEATS_READ_TIMEOUT", "invalid")
	if cfg := Load(); cfg.Ingest.BeatsReadTimeout != 60*time.Second {
		t.Fatalf("invalid beats read timeout should fall back to default, got %s", cfg.Ingest.BeatsReadTimeout)
	}
}

func TestLoadIngestDHCPConfig(t *testing.T) {
	t.Setenv("INGEST_DHCP_UDP_ADDR", "")
	t.Setenv("INGEST_DHCP_SOURCE_ID", "")
	cfg := Load()
	if cfg.Ingest.DHCPUDPAddr != "" || cfg.Ingest.DHCPSourceID != "dhcp-default" {
		t.Fatalf("unexpected dhcp defaults: %+v", cfg.Ingest)
	}
	t.Setenv("INGEST_DHCP_UDP_ADDR", ":6767")
	t.Setenv("INGEST_DHCP_SOURCE_ID", "dhcp-compose")
	cfg = Load()
	if cfg.Ingest.DHCPUDPAddr != ":6767" || cfg.Ingest.DHCPSourceID != "dhcp-compose" {
		t.Fatalf("unexpected dhcp config: %+v", cfg.Ingest)
	}
}

func TestLoadIngestDNSConfig(t *testing.T) {
	for _, key := range []string{"INGEST_DNS_UDP_ADDR", "INGEST_DNS_TCP_ADDR", "INGEST_DNS_SOURCE_ID"} {
		t.Setenv(key, "")
	}
	cfg := Load()
	if cfg.Ingest.DNSUDPAddr != "" || cfg.Ingest.DNSTCPAddr != "" || cfg.Ingest.DNSSourceID != "dns-default" {
		t.Fatalf("unexpected dns defaults: %+v", cfg.Ingest)
	}
	t.Setenv("INGEST_DNS_UDP_ADDR", ":5353")
	t.Setenv("INGEST_DNS_TCP_ADDR", ":5353")
	t.Setenv("INGEST_DNS_SOURCE_ID", "dns-compose")
	cfg = Load()
	if cfg.Ingest.DNSUDPAddr != ":5353" || cfg.Ingest.DNSTCPAddr != ":5353" ||
		cfg.Ingest.DNSSourceID != "dns-compose" {
		t.Fatalf("unexpected dns config: %+v", cfg.Ingest)
	}
}

func TestLoadIngestRadiusConfig(t *testing.T) {
	for _, key := range []string{"INGEST_RADIUS_UDP_ADDR", "INGEST_RADIUS_SECRET", "INGEST_RADIUS_SOURCE_ID"} {
		t.Setenv(key, "")
	}
	cfg := Load()
	if cfg.Ingest.RadiusUDPAddr != "" || cfg.Ingest.RadiusSecret != "" ||
		cfg.Ingest.RadiusSourceID != "radius-default" {
		t.Fatalf("unexpected radius defaults: %+v", cfg.Ingest)
	}
	t.Setenv("INGEST_RADIUS_UDP_ADDR", ":1813")
	t.Setenv("INGEST_RADIUS_SECRET", "radius-demo-secret-0123456789")
	t.Setenv("INGEST_RADIUS_SOURCE_ID", "radius-compose")
	cfg = Load()
	if cfg.Ingest.RadiusUDPAddr != ":1813" ||
		cfg.Ingest.RadiusSecret != "radius-demo-secret-0123456789" ||
		cfg.Ingest.RadiusSourceID != "radius-compose" {
		t.Fatalf("unexpected radius config: %+v", cfg.Ingest)
	}
}

func TestLoadIngestSNMPConfig(t *testing.T) {
	for _, key := range []string{
		"INGEST_SNMP_UDP_ADDR", "INGEST_SNMP_COMMUNITY", "INGEST_SNMP_V3_USER",
		"INGEST_SNMP_V3_AUTH_PROTOCOL", "INGEST_SNMP_V3_AUTH_PASS",
		"INGEST_SNMP_V3_PRIV_PROTOCOL", "INGEST_SNMP_V3_PRIV_PASS", "INGEST_SNMP_SOURCE_ID",
	} {
		t.Setenv(key, "")
	}
	cfg := Load()
	if cfg.Ingest.SNMPUDPAddr != "" || cfg.Ingest.SNMPCommunity != "" ||
		cfg.Ingest.SNMPV3User != "" || cfg.Ingest.SNMPV3AuthProtocol != "" ||
		cfg.Ingest.SNMPV3AuthPassphrase != "" || cfg.Ingest.SNMPV3PrivProtocol != "" ||
		cfg.Ingest.SNMPV3PrivPassphrase != "" || cfg.Ingest.SNMPSourceID != "snmp-default" {
		t.Fatalf("unexpected snmp defaults: %+v", cfg.Ingest)
	}
	t.Setenv("INGEST_SNMP_UDP_ADDR", ":1162")
	t.Setenv("INGEST_SNMP_COMMUNITY", "local-demo-snmp")
	t.Setenv("INGEST_SNMP_V3_USER", "trapuser")
	t.Setenv("INGEST_SNMP_V3_AUTH_PROTOCOL", "SHA256")
	t.Setenv("INGEST_SNMP_V3_AUTH_PASS", "snmp-auth-pass-0123456789")
	t.Setenv("INGEST_SNMP_V3_PRIV_PROTOCOL", "AES")
	t.Setenv("INGEST_SNMP_V3_PRIV_PASS", "snmp-priv-pass-0123456789")
	t.Setenv("INGEST_SNMP_SOURCE_ID", "snmp-compose")
	cfg = Load()
	if cfg.Ingest.SNMPUDPAddr != ":1162" || cfg.Ingest.SNMPCommunity != "local-demo-snmp" ||
		cfg.Ingest.SNMPV3User != "trapuser" ||
		cfg.Ingest.SNMPV3AuthProtocol != "SHA256" ||
		cfg.Ingest.SNMPV3AuthPassphrase != "snmp-auth-pass-0123456789" ||
		cfg.Ingest.SNMPV3PrivProtocol != "AES" ||
		cfg.Ingest.SNMPV3PrivPassphrase != "snmp-priv-pass-0123456789" ||
		cfg.Ingest.SNMPSourceID != "snmp-compose" {
		t.Fatalf("unexpected snmp config: %+v", cfg.Ingest)
	}
}

func TestLoadIngestFlowConfig(t *testing.T) {
	for _, key := range []string{"INGEST_FLOW_UDP_ADDR", "INGEST_FLOW_SOURCE_ID"} {
		t.Setenv(key, "")
	}
	cfg := Load()
	if cfg.Ingest.FlowUDPAddr != "" || cfg.Ingest.FlowSourceID != "flow-default" {
		t.Fatalf("unexpected flow defaults: %+v", cfg.Ingest)
	}
	t.Setenv("INGEST_FLOW_UDP_ADDR", ":2055")
	t.Setenv("INGEST_FLOW_SOURCE_ID", "flow-compose")
	cfg = Load()
	if cfg.Ingest.FlowUDPAddr != ":2055" || cfg.Ingest.FlowSourceID != "flow-compose" {
		t.Fatalf("unexpected flow config: %+v", cfg.Ingest)
	}
}

func TestLoadIngestTACACSConfig(t *testing.T) {
	for _, key := range []string{"INGEST_TACACS_TCP_ADDR", "INGEST_TACACS_SECRET", "INGEST_TACACS_SOURCE_ID"} {
		t.Setenv(key, "")
	}
	cfg := Load()
	if cfg.Ingest.TacacsTCPAddr != "" || cfg.Ingest.TacacsSecret != "" ||
		cfg.Ingest.TacacsSourceID != "tacacs-default" {
		t.Fatalf("unexpected tacacs defaults: %+v", cfg.Ingest)
	}
	t.Setenv("INGEST_TACACS_TCP_ADDR", ":1049")
	t.Setenv("INGEST_TACACS_SECRET", "tacacs-demo-secret-0123456789")
	t.Setenv("INGEST_TACACS_SOURCE_ID", "tacacs-compose")
	cfg = Load()
	if cfg.Ingest.TacacsTCPAddr != ":1049" ||
		cfg.Ingest.TacacsSecret != "tacacs-demo-secret-0123456789" ||
		cfg.Ingest.TacacsSourceID != "tacacs-compose" {
		t.Fatalf("unexpected tacacs config: %+v", cfg.Ingest)
	}
}

func TestLoadListsRegionKeyIDs(t *testing.T) {
	t.Setenv("LISTS_ENABLED", "true")
	t.Setenv("LISTS_REGION_KEY_ID", "")
	t.Setenv("LISTS_REGION_KEY_IDS", "22222222-2222-4222-8222-222222222222=kek-sh;33333333-3333-4333-8333-333333333333=kek-bj")

	cfg := Load()
	if !cfg.Lists.Enabled || cfg.Lists.RegionKeyID != "" ||
		!strings.Contains(cfg.Lists.RegionKeyIDs, "22222222-2222-4222-8222-222222222222=kek-sh") ||
		!strings.Contains(cfg.Lists.RegionKeyIDs, "33333333-3333-4333-8333-333333333333=kek-bj") {
		t.Fatalf("unexpected lists config: %+v", cfg.Lists)
	}
}

func TestLoadAlertingPlatformOpsConfig(t *testing.T) {
	for _, key := range []string{
		"ALERT_PLATFORM_OPS_INTERVAL", "ALERT_DISK_PATHS", "ALERT_DISK_WARNING_RATIO",
		"ALERT_DISK_CRITICAL_RATIO", "ALERT_ERROR_RATE_THRESHOLD", "ALERT_ERROR_RATE_MIN_SAMPLES",
	} {
		t.Setenv(key, "")
	}
	defaults := Load()
	if defaults.Alerting.PlatformOpsInterval != 30*time.Second ||
		defaults.Alerting.DiskPaths != "" ||
		defaults.Alerting.DiskWarningRatio != 0.80 ||
		defaults.Alerting.DiskCriticalRatio != 0.90 ||
		defaults.Alerting.ErrorRateThreshold != 0.02 ||
		defaults.Alerting.ErrorRateMinSamples != 20 {
		t.Fatalf("unexpected alerting platform ops defaults: %+v", defaults.Alerting)
	}
	t.Setenv("ALERT_PLATFORM_OPS_INTERVAL", "45s")
	t.Setenv("ALERT_DISK_PATHS", "/tmp,/var/lib/tcgp")
	t.Setenv("ALERT_DISK_WARNING_RATIO", "0.75")
	t.Setenv("ALERT_DISK_CRITICAL_RATIO", "0.88")
	t.Setenv("ALERT_ERROR_RATE_THRESHOLD", "0.05")
	t.Setenv("ALERT_ERROR_RATE_MIN_SAMPLES", "50")
	override := Load()
	if override.Alerting.PlatformOpsInterval != 45*time.Second ||
		override.Alerting.DiskPaths != "/tmp,/var/lib/tcgp" ||
		override.Alerting.DiskWarningRatio != 0.75 ||
		override.Alerting.DiskCriticalRatio != 0.88 ||
		override.Alerting.ErrorRateThreshold != 0.05 ||
		override.Alerting.ErrorRateMinSamples != 50 {
		t.Fatalf("unexpected alerting platform ops override: %+v", override.Alerting)
	}
}

func TestLoadAlertingNotificationTemplatesConfig(t *testing.T) {
	t.Setenv("ALERT_NOTIFY_TEMPLATES", "")
	t.Setenv("ALERT_NOTIFY_TEMPLATES_FILE", "")
	defaults := Load()
	if defaults.Alerting.NotifyTemplates != "" || defaults.Alerting.NotifyTemplatesFile != "" {
		t.Fatalf("unexpected notification template defaults: %+v", defaults.Alerting)
	}
	t.Setenv("ALERT_NOTIFY_TEMPLATES", `{"email":{"body":"{{.Title}}"}}`)
	t.Setenv("ALERT_NOTIFY_TEMPLATES_FILE", "/etc/tcgp/alert-templates.json")
	cfg := Load()
	if cfg.Alerting.NotifyTemplates != `{"email":{"body":"{{.Title}}"}}` ||
		cfg.Alerting.NotifyTemplatesFile != "/etc/tcgp/alert-templates.json" {
		t.Fatalf("unexpected notification template config: %+v", cfg.Alerting)
	}
}

func TestLoadRulesSyncConfig(t *testing.T) {
	t.Setenv("RULE_SYNC_ENABLED", "true")
	t.Setenv("RULE_SYNC_CONTROL_PLANE_URL", "http://control-plane:8080")
	t.Setenv("RULE_SYNC_INTERVAL", "5s")
	t.Setenv("RULE_SYNC_STATE_PATH", "/tmp/rule-sync-state.json")
	t.Setenv("RULE_SYNC_ACTUAL_SNAPSHOT_PATH", "/tmp/actual.json")

	cfg := Load()
	if !cfg.RulesSync.Enabled || cfg.RulesSync.ControlPlaneURL != "http://control-plane:8080" ||
		cfg.RulesSync.Interval != 5*time.Second ||
		cfg.RulesSync.StatePath != "/tmp/rule-sync-state.json" ||
		cfg.RulesSync.ActualSnapshotPath != "/tmp/actual.json" {
		t.Fatalf("unexpected rules sync config: %+v", cfg.RulesSync)
	}

	t.Setenv("RULE_SYNC_ENABLED", "")
	t.Setenv("RULE_SYNC_CONTROL_PLANE_URL", "")
	t.Setenv("RULE_SYNC_INTERVAL", "")
	t.Setenv("AUTONOMY_CONTROL_PLANE_URL", "http://autonomy-center:8080")
	defaults := Load()
	if defaults.RulesSync.Enabled || defaults.RulesSync.Interval != 30*time.Second ||
		defaults.RulesSync.ControlPlaneURL != "http://autonomy-center:8080" {
		t.Fatalf("unexpected rules sync defaults: %+v", defaults.RulesSync)
	}
}

func TestLoadAuditArchiveS3Config(t *testing.T) {
	t.Setenv("AUDIT_ARCHIVE_ENABLED", "true")
	t.Setenv("AUDIT_ARCHIVE_STORE", "s3")
	t.Setenv("AUDIT_ARCHIVE_S3_ENDPOINT", "https://minio.internal:9000")
	t.Setenv("AUDIT_ARCHIVE_S3_REGION", "cn-north-1")
	t.Setenv("AUDIT_ARCHIVE_S3_ACCESS_KEY", "access")
	t.Setenv("AUDIT_ARCHIVE_S3_SECRET_KEY", "")
	t.Setenv("AUDIT_ARCHIVE_S3_SECRET_KEY_FILE", "/run/secrets/s3_secret")
	t.Setenv("AUDIT_ARCHIVE_S3_SESSION_TOKEN", "token")
	t.Setenv("AUDIT_ARCHIVE_S3_SESSION_TOKEN_FILE", "/run/secrets/s3_token")
	t.Setenv("AUDIT_ARCHIVE_S3_OBJECT_LOCK_MODE", "COMPLIANCE")
	t.Setenv("AUDIT_ARCHIVE_S3_BYPASS_GOVERNANCE", "false")
	t.Setenv("AUDIT_ARCHIVE_S3_AUTO_CREATE_BUCKETS", "true")
	t.Setenv("AUDIT_ARCHIVE_S3_TIMEOUT", "8s")
	t.Setenv("AUDIT_ARCHIVE_RETENTION_YEARS", "1")

	cfg := Load()
	archive := cfg.AuditArchive
	if archive.Store != "s3" || archive.S3Endpoint != "https://minio.internal:9000" ||
		archive.S3Region != "cn-north-1" || archive.S3AccessKey != "access" ||
		archive.S3SecretKeyFile != "/run/secrets/s3_secret" ||
		archive.S3SessionToken != "token" ||
		archive.S3SessionTokenFile != "/run/secrets/s3_token" ||
		archive.S3ObjectLockMode != "COMPLIANCE" || archive.S3BypassGovernance ||
		!archive.S3AutoCreateBuckets || archive.S3Timeout != 8*time.Second ||
		archive.ArchiveRetentionYears != 1 {
		t.Fatalf("unexpected audit archive S3 config: %+v", archive)
	}
}

func TestLoadAuditArchiveS3SecureDefaults(t *testing.T) {
	for _, key := range []string{
		"AUDIT_ARCHIVE_S3_OBJECT_LOCK_MODE",
		"AUDIT_ARCHIVE_S3_BYPASS_GOVERNANCE",
	} {
		t.Setenv(key, "")
	}
	archive := Load().AuditArchive
	// NFR-SEC-03 / G-17：默认不得降级为可绕过的 GOVERNANCE 锁定。
	if archive.S3ObjectLockMode != "COMPLIANCE" || archive.S3BypassGovernance {
		t.Fatalf("unexpected insecure WORM defaults: mode=%q bypass=%v",
			archive.S3ObjectLockMode, archive.S3BypassGovernance)
	}
}

func TestLoadListsCacheConfig(t *testing.T) {
	t.Setenv("LISTS_CACHE_SIZE", "32")
	t.Setenv("LISTS_REDIS_ADDR", "redis:6379")
	t.Setenv("LISTS_REDIS_PASSWORD", "")
	t.Setenv("LISTS_REDIS_PASSWORD_FILE", "/run/secrets/redis_password")
	t.Setenv("LISTS_REDIS_DB", "2")

	cfg := Load()
	listsConfig := cfg.Lists
	if listsConfig.CacheSize != 32 || listsConfig.RedisAddr != "redis:6379" ||
		listsConfig.RedisPasswordFile != "/run/secrets/redis_password" ||
		listsConfig.RedisDB != 2 {
		t.Fatalf("unexpected lists cache config: %+v", listsConfig)
	}
}

func TestLoadAlertingChannelsConfig(t *testing.T) {
	t.Setenv("ALERT_NOTIFY_CHANNELS", "email,webhook,sms,im,log")
	t.Setenv("ALERT_EMAIL_SMTP_ADDR", "smtp.internal:587")
	t.Setenv("ALERT_EMAIL_FROM", "tcgp@example.test")
	t.Setenv("ALERT_EMAIL_TO", "ops@example.test,audit@example.test")
	t.Setenv("ALERT_EMAIL_USERNAME", "tcgp-mailer")
	t.Setenv("ALERT_EMAIL_PASSWORD", "")
	t.Setenv("ALERT_EMAIL_PASSWORD_FILE", "/run/secrets/alert_email_password")
	t.Setenv("ALERT_EMAIL_TIMEOUT", "4s")
	t.Setenv("ALERT_SMS_URL", "https://sms-gateway.internal/notify")
	t.Setenv("ALERT_SMS_SECRET_FILE", "/run/secrets/alert_sms_secret")
	t.Setenv("ALERT_SMS_TIMEOUT", "2s")
	t.Setenv("ALERT_IM_URL", "https://im-gateway.internal/notify")
	t.Setenv("ALERT_IM_SECRET", "im-secret")
	t.Setenv("ALERT_IM_TIMEOUT", "2s")

	cfg := Load()
	alerting := cfg.Alerting
	if alerting.NotifyChannels != "email,webhook,sms,im,log" ||
		alerting.EmailSMTPAddr != "smtp.internal:587" ||
		alerting.EmailFrom != "tcgp@example.test" ||
		alerting.EmailTo != "ops@example.test,audit@example.test" ||
		alerting.EmailUsername != "tcgp-mailer" ||
		alerting.EmailPasswordFile != "/run/secrets/alert_email_password" ||
		alerting.EmailTimeout != 4*time.Second ||
		alerting.SMSURL != "https://sms-gateway.internal/notify" ||
		alerting.SMSSecretFile != "/run/secrets/alert_sms_secret" ||
		alerting.SMSTimeout != 2*time.Second ||
		alerting.IMURL != "https://im-gateway.internal/notify" ||
		alerting.IMSecret != "im-secret" || alerting.IMTimeout != 2*time.Second {
		t.Fatalf("unexpected alerting channels config: %+v", alerting)
	}
}

func TestLoadAdmissionLiveConfig(t *testing.T) {
	t.Setenv("ADMISSION_ENABLED", "true")
	t.Setenv("ADMISSION_MODE", "live")
	t.Setenv("ADMISSION_COA_TARGET", "nas.internal:3799")
	t.Setenv("ADMISSION_DHCP_GATEWAY_URL", "https://dhcp-gw.internal")
	t.Setenv("ADMISSION_GATEWAY_SECRET", "")
	t.Setenv("ADMISSION_GATEWAY_SECRET_FILE", "/run/secrets/admission_gateway")
	t.Setenv("ADMISSION_NAC_URL", "https://nac.internal")
	t.Setenv("ADMISSION_NAC_TOKEN", "")
	t.Setenv("ADMISSION_NAC_TOKEN_FILE", "/run/secrets/admission_nac_token")
	t.Setenv("ADMISSION_RADIUS_SECRET", "radius-secret")
	t.Setenv("ADMISSION_TIMEOUT", "3s")
	t.Setenv("ADMISSION_ATTEMPTS", "5")

	cfg := Load()
	admission := cfg.Admission
	if !admission.Enabled || admission.Mode != "live" ||
		admission.CoATarget != "nas.internal:3799" ||
		admission.DHCPGatewayURL != "https://dhcp-gw.internal" ||
		admission.GatewaySecretFile != "/run/secrets/admission_gateway" ||
		admission.NACURL != "https://nac.internal" ||
		admission.NACTokenFile != "/run/secrets/admission_nac_token" ||
		admission.RadiusSecret != "radius-secret" ||
		admission.Timeout != 3*time.Second || admission.Attempts != 5 {
		t.Fatalf("unexpected admission live config: %+v", admission)
	}
}

func TestLoadDetectionRiskWindowConfig(t *testing.T) {
	t.Setenv("DETECTION_RISK_WINDOW", "")
	if cfg := Load(); cfg.Detection.RiskWindow != 5*time.Minute {
		t.Fatalf("default risk window = %s, want 5m", cfg.Detection.RiskWindow)
	}
	t.Setenv("DETECTION_RISK_WINDOW", "15m")
	if cfg := Load(); cfg.Detection.RiskWindow != 15*time.Minute {
		t.Fatalf("configured risk window = %s, want 15m", cfg.Detection.RiskWindow)
	}
}

func TestLoadEnforcementCircuitConfig(t *testing.T) {
	t.Setenv("ENFORCEMENT_CIRCUIT_FAILURE_THRESHOLD", "")
	t.Setenv("ENFORCEMENT_CIRCUIT_OPEN_TIMEOUT", "")
	defaults := Load()
	if defaults.Enforcement.CircuitFailureThreshold != 5 ||
		defaults.Enforcement.CircuitOpenTimeout != 30*time.Second {
		t.Fatalf("unexpected enforcement circuit defaults: %+v", defaults.Enforcement)
	}

	t.Setenv("ENFORCEMENT_CIRCUIT_FAILURE_THRESHOLD", "3")
	t.Setenv("ENFORCEMENT_CIRCUIT_OPEN_TIMEOUT", "45s")
	cfg := Load()
	if cfg.Enforcement.CircuitFailureThreshold != 3 ||
		cfg.Enforcement.CircuitOpenTimeout != 45*time.Second {
		t.Fatalf("unexpected enforcement circuit config: %+v", cfg.Enforcement)
	}
}

func TestLoadBehaviorBaselineDefaultsAndTimeoutFR_AI_03(t *testing.T) {
	for _, key := range []string{
		"BEHAVIOR_BASELINE_URL", "BEHAVIOR_MODEL_NAME", "BEHAVIOR_TIMEOUT",
		"BEHAVIOR_BATCH_SIZE", "BEHAVIOR_FLUSH_INTERVAL", "BEHAVIOR_MAX_BUFFERED_EVENTS",
		"AUTO_BLOCK_BEHAVIOR_ANOMALY",
	} {
		t.Setenv(key, "")
	}
	defaults := Load()
	if defaults.Behavior.URL != "" || defaults.Behavior.ModelName != "behavior-baseline" ||
		defaults.Behavior.Timeout != 100*time.Millisecond {
		t.Fatalf("unexpected behavior defaults: %+v", defaults.Behavior)
	}
	if defaults.AutoBlock.BehaviorAnomaly {
		t.Fatalf("行为异常自动拉黑必须默认关闭（FR-AI-04）")
	}

	// G-09/FR-AI-03：部署清单启用行为模型后仍须保持 100ms 超时与默认仅告警。
	t.Setenv("BEHAVIOR_BASELINE_URL", "http://tcgp-algorithm:8082")
	t.Setenv("BEHAVIOR_TIMEOUT", "100ms")
	configured := Load()
	if configured.Behavior.URL != "http://tcgp-algorithm:8082" ||
		configured.Behavior.Timeout != 100*time.Millisecond ||
		configured.AutoBlock.BehaviorAnomaly {
		t.Fatalf("unexpected configured behavior: %+v autoBlock=%v", configured.Behavior, configured.AutoBlock.BehaviorAnomaly)
	}
}

func TestLoadAlertingMaintenanceAndWebhookConfig(t *testing.T) {
	t.Setenv("ALERT_WEBHOOK_URL", "http://alert-webhook:9090/notify")
	t.Setenv("ALERT_WEBHOOK_SECRET", "local-test-secret")
	t.Setenv("ALERT_WEBHOOK_SECRET_FILE", "/run/secrets/webhook_secret")
	t.Setenv("ALERT_MAINTENANCE_WINDOWS", `[{"name":"window","startsAt":"2026-12-23T00:00:00Z","endsAt":"2026-12-23T01:00:00Z"}]`)
	t.Setenv("ALERT_MAINTENANCE_WINDOWS_FILE", "/run/config/maintenance.json")

	cfg := Load()
	if cfg.Alerting.WebhookURL != "http://alert-webhook:9090/notify" ||
		cfg.Alerting.WebhookSecret != "local-test-secret" ||
		cfg.Alerting.WebhookSecretFile != "/run/secrets/webhook_secret" ||
		cfg.Alerting.MaintenanceWindowsFile != "/run/config/maintenance.json" ||
		!strings.Contains(cfg.Alerting.MaintenanceWindows, `"name":"window"`) {
		t.Fatalf("unexpected alerting config: %+v", cfg.Alerting)
	}
}
