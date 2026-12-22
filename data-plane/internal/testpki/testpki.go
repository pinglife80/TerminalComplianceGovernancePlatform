// Package testpki 生成测试用 CA、服务端与客户端证书；仅供测试使用，不得用于生产。
package testpki

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

// Bundle 是写入临时目录的测试证书路径与解析结果。
type Bundle struct {
	CAFile         string
	ServerCertFile string
	ServerKeyFile  string
	ClientCertFile string
	ClientKeyFile  string
	CAPool         *x509.CertPool
	ServerCert     tls.Certificate
	ClientCert     tls.Certificate
}

// Generate 生成自签名测试 CA 及由其签发的服务端、客户端证书并写入 dir。
func Generate(dir string, hosts ...string) (Bundle, error) {
	if len(hosts) == 0 {
		hosts = []string{"127.0.0.1"}
	}
	now := time.Now()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return Bundle{}, err
	}
	caTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "tcgp-test-ca"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		return Bundle{}, err
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		return Bundle{}, err
	}
	pool := x509.NewCertPool()
	pool.AddCert(caCert)

	serverKey, serverDER, err := issue(caCert, caKey, 2, "tcgp-test-server", hosts, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, now)
	if err != nil {
		return Bundle{}, err
	}
	clientKey, clientDER, err := issue(caCert, caKey, 3, "tcgp-test-client", nil, []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, now)
	if err != nil {
		return Bundle{}, err
	}

	bundle := Bundle{
		CAFile:         filepath.Join(dir, "ca.pem"),
		ServerCertFile: filepath.Join(dir, "server.pem"),
		ServerKeyFile:  filepath.Join(dir, "server-key.pem"),
		ClientCertFile: filepath.Join(dir, "client.pem"),
		ClientKeyFile:  filepath.Join(dir, "client-key.pem"),
		CAPool:         pool,
	}
	if err := writeCert(bundle.CAFile, caDER); err != nil {
		return Bundle{}, err
	}
	if err := writePair(bundle.ServerCertFile, bundle.ServerKeyFile, serverDER, serverKey); err != nil {
		return Bundle{}, err
	}
	if err := writePair(bundle.ClientCertFile, bundle.ClientKeyFile, clientDER, clientKey); err != nil {
		return Bundle{}, err
	}
	bundle.ServerCert, err = tls.LoadX509KeyPair(bundle.ServerCertFile, bundle.ServerKeyFile)
	if err != nil {
		return Bundle{}, err
	}
	bundle.ClientCert, err = tls.LoadX509KeyPair(bundle.ClientCertFile, bundle.ClientKeyFile)
	if err != nil {
		return Bundle{}, err
	}
	return bundle, nil
}

func issue(
	caCert *x509.Certificate,
	caKey *ecdsa.PrivateKey,
	serial int64,
	commonName string,
	hosts []string,
	usage []x509.ExtKeyUsage,
	now time.Time,
) (*ecdsa.PrivateKey, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject:      pkix.Name{CommonName: commonName},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  usage,
	}
	for _, host := range hosts {
		if ip := net.ParseIP(host); ip != nil {
			template.IPAddresses = append(template.IPAddresses, ip)
		} else {
			template.DNSNames = append(template.DNSNames, host)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, caCert, &key.PublicKey, caKey)
	if err != nil {
		return nil, nil, err
	}
	return key, der, nil
}

func writeCert(path string, der []byte) error {
	return os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
}

func writePair(certPath, keyPath string, certDER []byte, key *ecdsa.PrivateKey) error {
	if err := writeCert(certPath, certDER); err != nil {
		return err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	return os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600)
}
