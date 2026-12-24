package config

import (
	"strings"
	"testing"
	"time"
)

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
	} {
		t.Setenv(key, "")
	}
	cfg := Load()
	if cfg.L3.Provider != "fake" || cfg.L3.HMACTenantKeyID != "tenant-hmac" ||
		cfg.L3.HMACPreviousTenantKeyID != "" || cfg.L3.HMACPreviousKeyVersion != "" ||
		cfg.L3.Vault.TransitMount != "transit" || cfg.L3.Vault.Timeout != 5*time.Second {
		t.Fatalf("unexpected L3 defaults: %+v", cfg.L3)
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
