package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.audit.AuditEvent;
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
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.test.context.bean.override.mockito.MockitoSpyBean;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class AccessControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");

    @Autowired
    private TestRestTemplate restTemplate;

    @MockitoSpyBean(name = "auditChainSink")
    private InMemoryAuditSink auditSink;

    @BeforeEach
    void setUp() {
        auditSink.clear();
    }

    @Test
    void adminGetsScopedRoleMatrixAndIdpGroupMappingWithoutSecrets() {
        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/auth/access",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN")),
                String.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getHeaders().getCacheControl()).contains("no-store");
        assertThat(response.getBody())
                .contains("\"tenantId\":\"" + TENANT_ID + "\"")
                .contains("\"regionId\":\"" + REGION_ID + "\"")
                .contains("\"userId\":\"test-admin\"")
                .contains("\"roles\":[\"ADMIN\"]")
                .contains("\"access:read\"")
                .contains("\"managementMode\":\"IDP_GROUP_MAPPING\"")
                .contains("\"identitySource\":\"DEV_TRUSTED_HEADERS\"")
                .contains("\"role\":\"VIEWER\"")
                .contains("\"role\":\"OPERATOR\"")
                .contains("\"role\":\"AUDITOR\"")
                .contains("\"role\":\"ADMIN\"")
                .contains("\"group\":\"tcgp-security-admin\"")
                .contains("\"group\":\"tcgp-observer\"")
                .contains("\"mfaRequiredRoles\":[\"ADMIN\",\"AUDITOR\"]")
                .contains("不返回口令")
                .doesNotContain("clientSecret")
                .doesNotContain("client-secret");
        assertThat(auditSink.events()).isEmpty();
    }

    @Test
    void nonAdminIsForbiddenAndAudited() {
        ResponseEntity<ApiError> response = restTemplate.exchange(
                "/api/v1/auth/access",
                HttpMethod.GET,
                new HttpEntity<>(headers("OPERATOR")),
                ApiError.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("AUTHZ_403");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("access");
            assertThat(event.decision()).isEqualTo("DENY");
        });
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", REGION_ID.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("X-Request-Id", "req-access");
        return headers;
    }
}
