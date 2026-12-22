package com.tcgp.controlplane.security;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.api.ApiError;
import com.tcgp.controlplane.audit.InMemoryAuditSink;
import java.util.UUID;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.resttestclient.TestRestTemplate;
import org.springframework.boot.resttestclient.autoconfigure.AutoConfigureTestRestTemplate;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.http.HttpEntity;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpMethod;
import org.springframework.http.ResponseEntity;

@SpringBootTest(
        webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT,
        properties = "tcgp.security.trusted-headers-enabled=false")
@AutoConfigureTestRestTemplate
class TrustedHeadersDisabledIntegrationTest {

    private static final UUID TENANT = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION = UUID.fromString("22222222-2222-4222-8222-222222222222");

    @Autowired
    private TestRestTemplate restTemplate;

    @Autowired
    private InMemoryAuditSink auditSink;

    @BeforeEach
    void clearAudit() {
        auditSink.clear();
    }

    @Test
    void stubIdentityHeadersAreRejectedWithAuth401WhenDisabled() {
        HttpHeaders headers = new HttpHeaders();
        headers.set(TenantContextFilter.HEADER_TENANT, TENANT.toString());
        headers.set(TenantContextFilter.HEADER_REGION, REGION.toString());
        headers.set(TenantContextFilter.HEADER_ROLES, "ADMIN");
        headers.set(TenantContextFilter.HEADER_USER, "forged-admin");

        ResponseEntity<ApiError> response =
                restTemplate.exchange(
                        "/api/v1/devices",
                        HttpMethod.GET,
                        new HttpEntity<>(headers),
                        ApiError.class);

        assertThat(response.getStatusCode().value()).isEqualTo(401);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo(TenantContextFilter.CODE_AUTH_REQUIRED);
        assertThat(response.getBody().message()).contains("认证");
        assertThat(response.getBody().traceId()).isNotBlank();
        assertThat(auditSink.events()).isEmpty();
    }

    @Test
    void missingHeadersAlsoFailClosedWithAuth401WhenDisabled() {
        ResponseEntity<ApiError> response =
                restTemplate.exchange(
                        "/api/v1/devices",
                        HttpMethod.GET,
                        HttpEntity.EMPTY,
                        ApiError.class);

        assertThat(response.getStatusCode().value()).isEqualTo(401);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo(TenantContextFilter.CODE_AUTH_REQUIRED);
    }

    @Test
    void healthEndpointRemainsAvailableWhenTrustedHeadersAreDisabled() {
        ResponseEntity<String> response =
                restTemplate.exchange("/api/v1/health", HttpMethod.GET, HttpEntity.EMPTY, String.class);

        assertThat(response.getStatusCode().value()).isEqualTo(200);
        assertThat(response.getBody()).contains("UP");
    }
}
