package config

import (
	"testing"
	"time"
)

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
