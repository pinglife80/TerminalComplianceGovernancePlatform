package com.tcgp.controlplane.security;

import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.security.KeyStore;
import java.security.cert.Certificate;
import java.security.cert.CertificateFactory;
import java.util.Collection;
import org.apache.catalina.connector.Connector;
import org.apache.tomcat.util.net.SSLHostConfig;
import org.apache.tomcat.util.net.SSLHostConfigCertificate;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.tomcat.servlet.TomcatServletWebServerFactory;
import org.springframework.boot.web.server.WebServerFactoryCustomizer;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.util.StringUtils;

/**
 * 控制面内部服务 mTLS 连接器（FR-GOV-03、NFR-SEC-01、系统设计 §8.2/§8.3）。
 *
 * <p>在独立端口启用客户端证书校验，供数据面以 {@code X-Api-Key} + mTLS 调用内部接口；
 * 主端口 8080 继续服务门户/前端代理，不暴露到宿主机。启用时必须同时提供服务端证书/私钥与
 * 客户端 CA，缺失或不可读直接启动失败（fail-closed）。
 */
@Configuration
public class InternalMtlsConfiguration {

    private static final Logger LOGGER = LoggerFactory.getLogger(InternalMtlsConfiguration.class);

    @Bean
    WebServerFactoryCustomizer<TomcatServletWebServerFactory> internalMtlsConnectorCustomizer(
            @Value("${tcgp.security.internal-mtls.enabled:false}") boolean enabled,
            @Value("${tcgp.security.internal-mtls.port:8443}") int port,
            @Value("${tcgp.security.internal-mtls.cert-file:}") String certFile,
            @Value("${tcgp.security.internal-mtls.key-file:}") String keyFile,
            @Value("${tcgp.security.internal-mtls.ca-file:}") String caFile) {
        if (!enabled) {
            return factory -> {};
        }
        Connector connector = buildInternalMtlsConnector(port, certFile, keyFile, caFile);
        return factory -> {
            factory.addAdditionalConnectors(connector);
            LOGGER.info("internal mTLS connector enabled port={} clientAuth=need", port);
        };
    }

    static Connector buildInternalMtlsConnector(int port, String certFile, String keyFile, String caFile) {
        if (port <= 0 || port > 65535) {
            throw new IllegalStateException("内部 mTLS 端口非法: " + port);
        }
        String certificatePath = requireReadable(certFile, "内部 mTLS 服务端证书");
        String keyPath = requireReadable(keyFile, "内部 mTLS 服务端私钥");
        String caPath = requireReadable(caFile, "内部 mTLS 客户端 CA");

        Connector connector = new Connector("org.apache.coyote.http11.Http11NioProtocol");
        connector.setPort(port);
        connector.setScheme("https");
        connector.setSecure(true);
        connector.setURIEncoding(StandardCharsets.UTF_8.name());
        connector.setProperty("SSLEnabled", "true");

        SSLHostConfig sslHostConfig = new SSLHostConfig();
        sslHostConfig.setHostName("_default_");
        sslHostConfig.setProtocols("+TLSv1.3,+TLSv1.2");
        sslHostConfig.setCertificateVerification("REQUIRED");
        sslHostConfig.setTrustStore(loadTrustStore(caPath));

        SSLHostConfigCertificate certificate = new SSLHostConfigCertificate(
                sslHostConfig, SSLHostConfigCertificate.Type.UNDEFINED);
        certificate.setCertificateFile(certificatePath);
        certificate.setCertificateKeyFile(keyPath);
        sslHostConfig.addCertificate(certificate);
        connector.addSslHostConfig(sslHostConfig);
        return connector;
    }

    private static String requireReadable(String path, String label) {
        if (!StringUtils.hasText(path)) {
            throw new IllegalStateException("内部 mTLS 已启用但缺少" + label + "路径");
        }
        Path file = Path.of(path.trim());
        if (!Files.isRegularFile(file) || !Files.isReadable(file) || !isNonEmpty(file)) {
            throw new IllegalStateException("内部 mTLS " + label + "不可读或为空: " + file);
        }
        return file.toString();
    }

    /**
     * 将 PEM 客户端 CA 载入内存 TrustStore，供 Tomcat JSSE 校验客户端证书（系统设计 §8.3）。
     */
    private static KeyStore loadTrustStore(String caPath) {
        try (InputStream in = Files.newInputStream(Path.of(caPath))) {
            CertificateFactory factory = CertificateFactory.getInstance("X.509");
            Collection<? extends Certificate> certificates = factory.generateCertificates(in);
            if (certificates.isEmpty()) {
                throw new IllegalStateException("内部 mTLS 客户端 CA 不含有效证书: " + caPath);
            }
            KeyStore trustStore = KeyStore.getInstance("PKCS12");
            trustStore.load(null, null);
            int index = 0;
            for (Certificate certificate : certificates) {
                trustStore.setCertificateEntry("internal-ca-" + index++, certificate);
            }
            return trustStore;
        } catch (IllegalStateException ex) {
            throw ex;
        } catch (Exception ex) {
            throw new IllegalStateException("内部 mTLS 客户端 CA 解析失败: " + caPath, ex);
        }
    }

    private static boolean isNonEmpty(Path file) {
        try {
            return Files.size(file) > 0;
        } catch (Exception ex) {
            return false;
        }
    }
}
