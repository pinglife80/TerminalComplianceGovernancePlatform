package com.tcgp.controlplane.security;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.api.ApiError;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.resttestclient.TestRestTemplate;
import org.springframework.boot.resttestclient.autoconfigure.AutoConfigureTestRestTemplate;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.http.HttpEntity;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

/** 生产默认 mTLS 约束：未提供客户端证书时 X-Api-Key 认证 fail-closed。 */
@SpringBootTest(
        webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT,
        properties = "tcgp.auth.api-key.require-mtls=true")
@AutoConfigureTestRestTemplate
class ApiKeyMtlsIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final ObjectMapper JSON = new ObjectMapper();

    @Autowired
    private TestRestTemplate restTemplate;

    @Test
    void apiKeyWithoutClientCertificateIsRejectedWith401() {
        HttpHeaders adminHeaders = new HttpHeaders();
        adminHeaders.set("X-Tenant-Id", TENANT_ID.toString());
        adminHeaders.set("X-Region-Id", REGION_ID.toString());
        adminHeaders.set("X-Roles", "ADMIN");
        adminHeaders.set("X-User-Id", "test-admin");
        adminHeaders.set("Idempotency-Key", "apikey-mtls-create-1");
        adminHeaders.setContentType(MediaType.APPLICATION_JSON);
        ResponseEntity<String> created = restTemplate.exchange(
                "/api/v1/auth/api-keys",
                HttpMethod.POST,
                new HttpEntity<>(
                        Map.of("name", "mtls-bot", "roles", List.of("OPERATOR")), adminHeaders),
                String.class);
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        JsonNode issued = JSON.readTree(created.getBody());
        String plaintext = issued.get("plaintextKey").asString();

        HttpHeaders keyOnly = new HttpHeaders();
        keyOnly.set("X-Api-Key", plaintext);
        ResponseEntity<ApiError> rejected = restTemplate.exchange(
                "/api/v1/auth/access", HttpMethod.GET, new HttpEntity<>(keyOnly), ApiError.class);
        assertThat(rejected.getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        assertThat(rejected.getBody()).isNotNull();
        assertThat(rejected.getBody().code()).isEqualTo("AUTH_401");
        assertThat(rejected.getBody().message()).contains("mTLS");
    }
}
