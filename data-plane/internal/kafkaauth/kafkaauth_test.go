package kafkaauth

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeTestCA(t *testing.T) (string, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "kafka-test-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	dir := t.TempDir()
	certFile := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(certFile, certPEM, 0o600); err != nil {
		t.Fatalf("write ca: %v", err)
	}
	return certFile, string(certPEM)
}

func TestBuildPlaintextDefault(t *testing.T) {
	security, err := Build(Settings{})
	if err != nil {
		t.Fatalf("Build plaintext: %v", err)
	}
	if security.Protocol != "PLAINTEXT" || security.TLS != nil || security.SASL != nil {
		t.Fatalf("unexpected plaintext security: %+v", security)
	}
	if security.Transport() != nil || security.Dialer() != nil {
		t.Fatal("plaintext should use default kafka-go transport/dialer")
	}
}

func TestBuildSASLSSLWithCAFileAndPasswordFile(t *testing.T) {
	caFile, _ := writeTestCA(t)
	dir := t.TempDir()
	passwordFile := filepath.Join(dir, "kafka_sasl_password")
	password := "s3cret-password-value"
	if err := os.WriteFile(passwordFile, []byte(password), 0o600); err != nil {
		t.Fatalf("write password: %v", err)
	}
	security, err := Build(Settings{
		SecurityProtocol: "SASL_SSL",
		SASLMechanism:    "SCRAM-SHA-256",
		SASLUsername:     "tcgp-data-plane",
		SASLPasswordFile: passwordFile,
		TLSCAFile:        caFile,
		TLSServerName:    "kafka.internal",
	})
	if err != nil {
		t.Fatalf("Build SASL_SSL: %v", err)
	}
	if security.Protocol != "SASL_SSL" || security.TLS == nil || security.SASL == nil {
		t.Fatalf("expected TLS+SASL, got %+v", security)
	}
	if security.TLS.MinVersion < 0x0303 || security.TLS.ServerName != "kafka.internal" || security.TLS.RootCAs == nil {
		t.Fatalf("unexpected TLS config: %+v", security.TLS)
	}
	if security.SASL.Name() != "SCRAM-SHA-256" {
		t.Fatalf("SASL mechanism = %q, want SCRAM-SHA-256", security.SASL.Name())
	}
	if security.Transport() == nil || security.Dialer() == nil {
		t.Fatal("SASL_SSL should build transport and dialer")
	}
	if security.String() != "SASL_SSL" {
		t.Fatalf("String() = %q", security.String())
	}
}

func TestBuildSASLSSLWithCAPEMAndScram512(t *testing.T) {
	_, caPEM := writeTestCA(t)
	security, err := Build(Settings{
		SecurityProtocol: "sasl_ssl",
		SASLMechanism:    "SCRAM-SHA-512",
		SASLUsername:     "tcgp-data-plane",
		SASLPassword:     "secret-password",
		TLSCAPEM:         caPEM,
	})
	if err != nil {
		t.Fatalf("Build with CA PEM: %v", err)
	}
	if security.SASL == nil || security.SASL.Name() != "SCRAM-SHA-512" {
		t.Fatalf("unexpected SASL: %+v", security.SASL)
	}
}

func TestBuildFailClosedOnMissingOrInvalidSecurityConfig(t *testing.T) {
	caFile, _ := writeTestCA(t)
	cases := []struct {
		name     string
		settings Settings
		needle   string
	}{
		{
			name:     "unsupported protocol",
			settings: Settings{SecurityProtocol: "GSSAPI"},
			needle:   "unsupported KAFKA_SECURITY_PROTOCOL",
		},
		{
			name:     "missing CA",
			settings: Settings{SecurityProtocol: "SASL_SSL", SASLUsername: "u", SASLPassword: "p"},
			needle:   "KAFKA_TLS_CA_FILE or KAFKA_TLS_CA_PEM",
		},
		{
			name:     "invalid CA",
			settings: Settings{SecurityProtocol: "SSL", TLSCAPEM: "not-a-pem"},
			needle:   "invalid",
		},
		{
			name:     "missing username",
			settings: Settings{SecurityProtocol: "SASL_SSL", TLSCAFile: caFile, SASLPassword: "p"},
			needle:   "KAFKA_SASL_USERNAME",
		},
		{
			name:     "missing password",
			settings: Settings{SecurityProtocol: "SASL_SSL", TLSCAFile: caFile, SASLUsername: "u"},
			needle:   "SASL password",
		},
		{
			name: "missing password file",
			settings: Settings{
				SecurityProtocol: "SASL_SSL", TLSCAFile: caFile, SASLUsername: "u",
				SASLPasswordFile: filepath.Join(t.TempDir(), "missing"),
			},
			needle: "read KAFKA_SASL_PASSWORD_FILE",
		},
		{
			name: "unsupported mechanism",
			settings: Settings{
				SecurityProtocol: "SASL_SSL", TLSCAFile: caFile, SASLUsername: "u", SASLPassword: "p",
				SASLMechanism: "PLAIN",
			},
			needle: "unsupported KAFKA_SASL_MECHANISM",
		},
		{
			name: "client cert without key",
			settings: Settings{
				SecurityProtocol: "SSL", TLSCAFile: caFile,
				TLSClientCertFile: filepath.Join(t.TempDir(), "client.crt"),
			},
			needle: "must be set together",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Build(tc.settings)
			if err == nil {
				t.Fatalf("expected error containing %q", tc.needle)
			}
			if !strings.Contains(err.Error(), tc.needle) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.needle)
			}
			for _, secret := range []string{"secret-password", "not-a-pem"} {
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("error leaked sensitive value %q: %v", secret, err)
				}
			}
		})
	}
}
