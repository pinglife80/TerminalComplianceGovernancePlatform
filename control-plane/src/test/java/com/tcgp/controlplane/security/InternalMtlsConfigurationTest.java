package com.tcgp.controlplane.security;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.nio.file.Files;
import java.nio.file.Path;
import org.apache.catalina.connector.Connector;
import org.apache.tomcat.util.net.SSLHostConfig;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

/** FR-GOV-03/NFR-SEC-01：控制面内部 mTLS 连接器启用时必须提供证书、私钥与客户端 CA。 */
class InternalMtlsConfigurationTest {

    private static final String TEST_CA_PEM = """
            -----BEGIN CERTIFICATE-----
            MIIDDzCCAfegAwIBAgIUbKOAqwuu87fNTCLUpY4qWYCsvWwwDQYJKoZIhvcNAQEL
            BQAwFzEVMBMGA1UEAwwMdGNncC10ZXN0LWNhMB4XDTI2MTIyOTAyMjIyMVoXDTM2
            MTIyNjAyMjIyMVowFzEVMBMGA1UEAwwMdGNncC10ZXN0LWNhMIIBIjANBgkqhkiG
            9w0BAQEFAAOCAQ8AMIIBCgKCAQEA50myXp/1DSU2kRchHTrkgt95jrb74D4DFmXQ
            fdz89NquM0z/83LQApOpSQKGpw+7xwfTIb3zYDUsBH/rULfFFF7f6lh4terVDmYU
            whaWRIFGHATzCnVpmp2jHUWCZS7IXdwT1/LVbqdhwRMRDznsub8m+8OXfrwPdCHv
            FMgE9czDUGjtL6DY8iFgn29BKrbEz8MGRdDsoQeoxhQa26kYfzunaeovBSOMCBPD
            vmRsR6Wewe++g3W1o85p7KCiQmPwh+ffFN9rEfJDSij71LebTOHfPaBE4v5fR9QX
            k8looq+qAxyiql4ySRvWgKri/BpayucjtSCqxS4BwG50M7NT3wIDAQABo1MwUTAd
            BgNVHQ4EFgQUtLSRfzXakcUuIA1Ug7r33fMO9rYwHwYDVR0jBBgwFoAUtLSRfzXa
            kcUuIA1Ug7r33fMO9rYwDwYDVR0TAQH/BAUwAwEB/zANBgkqhkiG9w0BAQsFAAOC
            AQEAMZixCMRY2XZzKhnVpXVDSCsl3b0xANJNPPExt6AbRNoPGY/a0QQp+S5AZWdJ
            c4ikzw1qNHsrDT4IOqMN+7klS9nSEYI+YBvIOFpPKPi5PwJI8Ly3t3vlGkAbLUde
            Mc9/MZvde9AHO2zM0B+jY9+Vd1rjZQrLUK/c6BbYXxRQ82bkn2m9j9DhE7Vx/7WN
            tNEvY8/MZjh4SBKiCNGPlJ0nvExhDQ1NQtTg7Rcx5xD7mA09/ec1U4Orx3sYwGPT
            gRjLO2Wr5kcyx1jyVpphbCVLX9ShykrXZ1DOX90BdioO6lVEqlJphqNxBvbG4Bt7
            cYmUyANOREINCTCBrx3G0w4FNQ==
            -----END CERTIFICATE-----
            """;

    @TempDir
    Path tempDir;

    @Test
    void buildsClientAuthRequiredConnectorWhenFilesPresent() throws Exception {
        Path cert = Files.writeString(tempDir.resolve("server.crt"), "cert");
        Path key = Files.writeString(tempDir.resolve("server.key"), "key");
        Path ca = Files.writeString(tempDir.resolve("ca.crt"), TEST_CA_PEM);

        Connector connector =
                InternalMtlsConfiguration.buildInternalMtlsConnector(8443, cert.toString(), key.toString(), ca.toString());

        assertThat(connector.getPort()).isEqualTo(8443);
        assertThat(connector.getScheme()).isEqualTo("https");
        assertThat(connector.getSecure()).isTrue();
        SSLHostConfig[] sslConfigs = connector.findSslHostConfigs();
        assertThat(sslConfigs).hasSize(1);
        SSLHostConfig ssl = sslConfigs[0];
        assertThat(ssl.getHostName()).isEqualTo("_default_");
        assertThat(ssl.getCertificateVerificationAsString()).isEqualTo("REQUIRED");
        assertThat(ssl.getProtocols()).containsExactlyInAnyOrder("TLSv1.3", "TLSv1.2");
        assertThat(ssl.getTruststore()).isNotNull();
        assertThat(ssl.getTruststore().size()).isEqualTo(1);
    }

    @Test
    void failsClosedWhenCertificateMaterialMissingOrInvalid() throws Exception {
        Path cert = Files.writeString(tempDir.resolve("server.crt"), "cert");
        Path key = Files.writeString(tempDir.resolve("server.key"), "key");

        assertThatThrownBy(() -> InternalMtlsConfiguration.buildInternalMtlsConnector(
                        8443, cert.toString(), key.toString(), " "))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("CA");
        assertThatThrownBy(() -> InternalMtlsConfiguration.buildInternalMtlsConnector(
                        8443, cert.toString(), tempDir.resolve("missing.key").toString(), cert.toString()))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("私钥");
        assertThatThrownBy(() -> InternalMtlsConfiguration.buildInternalMtlsConnector(
                        0, cert.toString(), key.toString(), cert.toString()))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("端口");
        assertThatThrownBy(() -> InternalMtlsConfiguration.buildInternalMtlsConnector(
                        8443, cert.toString(), key.toString(), cert.toString()))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("CA");
    }
}
