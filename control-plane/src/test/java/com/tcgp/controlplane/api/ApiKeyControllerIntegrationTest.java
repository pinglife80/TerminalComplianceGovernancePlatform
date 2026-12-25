package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.security.apikey.ApiKeyRecord;
import com.tcgp.controlplane.security.apikey.ApiKeyStore;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.time.Duration;
import java.time.Instant;
import java.util.HexFormat;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicInteger;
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
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.test.context.bean.override.mockito.MockitoSpyBean;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class ApiKeyControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final UUID OTHER_REGION_ID = UUID.fromString("33333333-3333-4333-8333-333333333333");
    private static final UUID OTHER_TENANT_ID = UUID.fromString("44444444-4444-4444-8444-444444444444");
    private static final ObjectMapper JSON = new ObjectMapper();
    private static final AtomicInteger SEQ = new AtomicInteger();

    @Autowired
    private TestRestTemplate restTemplate;

    @Autowired
    private ApiKeyStore apiKeyStore;

    @MockitoSpyBean(name = "auditChainSink")
    private InMemoryAuditSink auditSink;

    @BeforeEach
    void setUp() {
        auditSink.clear();
    }

    @Test
    void machineApiKeyLifecycleIsHashedScopedAndAudited() throws Exception {
        ResponseEntity<String> created = restTemplate.exchange(
                "/api/v1/auth/api-keys",
                HttpMethod.POST,
                new HttpEntity<>(
                        Map.of("name", "ci-runner", "roles", List.of("ADMIN")),
                        jsonHeaders("ADMIN", REGION_ID)),
                String.class);
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        assertThat(created.getHeaders().getCacheControl()).contains("no-store");
        assertThat(created.getBody()).doesNotContain("keyHash");
        JsonNode issued = JSON.readTree(created.getBody());
        String plaintext = issued.get("plaintextKey").asString();
        String apiKeyId = issued.get("apiKey").get("apiKeyId").asString();
        String prefix = issued.get("apiKey").get("keyPrefix").asString();
        assertThat(plaintext).startsWith("tcgp_ak_");
        assertThat(prefix).isEqualTo(plaintext.substring(0, prefix.length()));
        assertThat(issued.get("apiKey").get("status").asString()).isEqualTo("ACTIVE");
        assertThat(issued.get("apiKey").get("roles").toString()).contains("ADMIN");
        Instant expiresAt = Instant.parse(issued.get("apiKey").get("expiresAt").asString());
        assertThat(Duration.between(Instant.now(), expiresAt).toDays()).isBetween(179L, 180L);

        List<ApiKeyRecord> stored = apiKeyStore.list(TENANT_ID, REGION_ID);
        ApiKeyRecord record = stored.stream()
                .filter(item -> item.apiKeyId().toString().equals(apiKeyId))
                .findFirst()
                .orElseThrow();
        assertThat(record.keyHash()).isEqualTo(sha256Hex(plaintext));
        assertThat(record.keyHash()).doesNotContain(plaintext);
        assertThat(record.roles()).extracting(Enum::name).containsExactly("ADMIN");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("auth.api_key.create");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.afterState()).contains("prefix=" + prefix).doesNotContain(plaintext);
        });

        HttpHeaders keyHeaders = keyHeaders(plaintext);
        keyHeaders.set("X-Roles", "VIEWER");
        keyHeaders.set("X-User-Id", "forged-admin");
        keyHeaders.set("X-Region-Id", REGION_ID.toString());
        ResponseEntity<String> access = restTemplate.exchange(
                "/api/v1/auth/access", HttpMethod.GET, new HttpEntity<>(keyHeaders), String.class);
        assertThat(access.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode accessBody = JSON.readTree(access.getBody());
        assertThat(accessBody.get("userId").asString()).isEqualTo("apikey:" + apiKeyId);
        assertThat(accessBody.get("roles").toString()).contains("ADMIN");
        assertThat(accessBody.get("tenantId").asString()).isEqualTo(TENANT_ID.toString());
        assertThat(accessBody.get("regionId").asString()).isEqualTo(REGION_ID.toString());

        ResponseEntity<ApiError> wrongRegion = restTemplate.exchange(
                "/api/v1/auth/access",
                HttpMethod.GET,
                new HttpEntity<>(keyHeaders(plaintext, OTHER_REGION_ID)),
                ApiError.class);
        assertThat(wrongRegion.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(wrongRegion.getBody().code()).isEqualTo("AUTHZ_403");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("auth.context");
            assertThat(event.decision()).isEqualTo("DENY");
            assertThat(event.reason()).isEqualTo("api_key_region_not_allowed");
        });

        ResponseEntity<ApiError> wrongTenant = restTemplate.exchange(
                "/api/v1/auth/access",
                HttpMethod.GET,
                new HttpEntity<>(headersWithApiKey(plaintext, OTHER_TENANT_ID.toString(), null)),
                ApiError.class);
        assertThat(wrongTenant.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(wrongTenant.getBody().code()).isEqualTo("AUTHZ_403");

        ResponseEntity<String> listed = restTemplate.exchange(
                "/api/v1/auth/api-keys",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", REGION_ID)),
                String.class);
        assertThat(listed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(listed.getBody()).contains(apiKeyId).doesNotContain(plaintext).doesNotContain("keyHash");
        ResponseEntity<String> otherRegionListed = restTemplate.exchange(
                "/api/v1/auth/api-keys",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", OTHER_REGION_ID)),
                String.class);
        assertThat(otherRegionListed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(otherRegionListed.getBody()).doesNotContain(apiKeyId);

        ResponseEntity<String> rotated = restTemplate.exchange(
                "/api/v1/auth/api-keys/" + apiKeyId + ":rotate",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("reason", "quarterly-rotation"), jsonHeaders("ADMIN", REGION_ID)),
                String.class);
        assertThat(rotated.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode rotatedBody = JSON.readTree(rotated.getBody());
        String rotatedKey = rotatedBody.get("plaintextKey").asString();
        String rotatedId = rotatedBody.get("apiKey").get("apiKeyId").asString();
        assertThat(rotatedKey).isNotEqualTo(plaintext);
        assertThat(rotatedId).isNotEqualTo(apiKeyId);
        assertThat(rotatedBody.get("apiKey").get("rotatedFrom").asString()).isEqualTo(apiKeyId);
        assertThat(rotatedBody.get("apiKey").get("status").asString()).isEqualTo("ACTIVE");
        ResponseEntity<ApiError> oldKeyRejected = restTemplate.exchange(
                "/api/v1/auth/access",
                HttpMethod.GET,
                new HttpEntity<>(keyHeaders(plaintext)),
                ApiError.class);
        assertThat(oldKeyRejected.getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        assertThat(oldKeyRejected.getBody().code()).isEqualTo("AUTH_401");
        ResponseEntity<String> newKeyAccepted = restTemplate.exchange(
                "/api/v1/auth/access",
                HttpMethod.GET,
                new HttpEntity<>(keyHeaders(rotatedKey)),
                String.class);
        assertThat(newKeyAccepted.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("auth.api_key.rotate");
            assertThat(event.afterState()).contains("rotatedFrom=" + apiKeyId)
                    .doesNotContain(rotatedKey);
        });

        ResponseEntity<String> revoked = restTemplate.exchange(
                "/api/v1/auth/api-keys/" + rotatedId + ":revoke",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("reason", "decommission"), jsonHeaders("ADMIN", REGION_ID)),
                String.class);
        assertThat(revoked.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode revokedBody = JSON.readTree(revoked.getBody());
        assertThat(revokedBody.get("status").asString()).isEqualTo("REVOKED");
        assertThat(revokedBody.get("revokeReason").asString()).isEqualTo("decommission");
        ResponseEntity<ApiError> revokedKeyRejected = restTemplate.exchange(
                "/api/v1/auth/access",
                HttpMethod.GET,
                new HttpEntity<>(keyHeaders(rotatedKey)),
                ApiError.class);
        assertThat(revokedKeyRejected.getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        long revokeAudits = auditSink.events().stream()
                .filter(event -> "auth.api_key.revoke".equals(event.action()))
                .count();
        ResponseEntity<String> revokedAgain = restTemplate.exchange(
                "/api/v1/auth/api-keys/" + rotatedId + ":revoke",
                HttpMethod.POST,
                new HttpEntity<>(jsonHeaders("ADMIN", REGION_ID)),
                String.class);
        assertThat(revokedAgain.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(revokedAgain.getBody()).get("status").asString()).isEqualTo("REVOKED");
        assertThat(auditSink.events().stream()
                .filter(event -> "auth.api_key.revoke".equals(event.action()))
                .count()).isEqualTo(revokeAudits);

        ResponseEntity<ApiError> rotateRevoked = restTemplate.exchange(
                "/api/v1/auth/api-keys/" + rotatedId + ":rotate",
                HttpMethod.POST,
                new HttpEntity<>(jsonHeaders("ADMIN", REGION_ID)),
                ApiError.class);
        assertThat(rotateRevoked.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(rotateRevoked.getBody().code()).isEqualTo("CONFLICT_409");
    }

    @Test
    void operatorScopedKeyCannotUseAdminEndpoints() {
        ResponseEntity<String> created = restTemplate.exchange(
                "/api/v1/auth/api-keys",
                HttpMethod.POST,
                new HttpEntity<>(
                        Map.of("name", "ops-bot", "roles", List.of("OPERATOR")),
                        jsonHeaders("ADMIN", REGION_ID)),
                String.class);
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        JsonNode issued = JSON.readTree(created.getBody());
        String plaintext = issued.get("plaintextKey").asString();
        String apiKeyId = issued.get("apiKey").get("apiKeyId").asString();

        ResponseEntity<ApiError> list = restTemplate.exchange(
                "/api/v1/auth/api-keys",
                HttpMethod.GET,
                new HttpEntity<>(keyHeaders(plaintext)),
                ApiError.class);
        assertThat(list.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(list.getBody().code()).isEqualTo("AUTHZ_403");
        ResponseEntity<ApiError> access = restTemplate.exchange(
                "/api/v1/auth/access",
                HttpMethod.GET,
                new HttpEntity<>(keyHeaders(plaintext)),
                ApiError.class);
        assertThat(access.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(access.getBody().code()).isEqualTo("AUTHZ_403");

        UUID id = UUID.fromString(apiKeyId);
        ApiKeyRecord record = apiKeyStore.findById(TENANT_ID, REGION_ID, id).orElseThrow();
        assertThat(record.lastUsedAt()).isNotNull();
    }

    @Test
    void nonAdminAndInvalidRequestsAreRejected() {
        ResponseEntity<ApiError> nonAdminCreate = restTemplate.exchange(
                "/api/v1/auth/api-keys",
                HttpMethod.POST,
                new HttpEntity<>(
                        Map.of("name", "forbidden-key", "roles", List.of("VIEWER")),
                        jsonHeaders("OPERATOR", REGION_ID)),
                ApiError.class);
        assertThat(nonAdminCreate.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(nonAdminCreate.getBody().code()).isEqualTo("AUTHZ_403");
        ResponseEntity<ApiError> nonAdminList = restTemplate.exchange(
                "/api/v1/auth/api-keys",
                HttpMethod.GET,
                new HttpEntity<>(headers("AUDITOR", REGION_ID)),
                ApiError.class);
        assertThat(nonAdminList.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        for (Map<String, Object> invalid : List.of(
                body("", List.of("VIEWER")),
                body("bad\u0001name", List.of("VIEWER")),
                body("no-roles", List.of()),
                body("unknown-role", List.of("SUPERUSER")))) {
            ResponseEntity<ApiError> response = restTemplate.exchange(
                    "/api/v1/auth/api-keys",
                    HttpMethod.POST,
                    new HttpEntity<>(invalid, jsonHeaders("ADMIN", REGION_ID)),
                    ApiError.class);
            assertThat(response.getStatusCode().value()).as("invalid body %s", invalid).isEqualTo(422);
            assertThat(response.getBody().code()).isEqualTo("VAL_422");
        }

        ResponseEntity<ApiError> malformedId = restTemplate.exchange(
                "/api/v1/auth/api-keys/not-a-uuid:revoke",
                HttpMethod.POST,
                new HttpEntity<>(jsonHeaders("ADMIN", REGION_ID)),
                ApiError.class);
        assertThat(malformedId.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<ApiError> missing = restTemplate.exchange(
                "/api/v1/auth/api-keys/" + UUID.randomUUID() + ":revoke",
                HttpMethod.POST,
                new HttpEntity<>(jsonHeaders("ADMIN", REGION_ID)),
                ApiError.class);
        assertThat(missing.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        assertThat(missing.getBody().code()).isEqualTo("RES_404");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.decision()).isEqualTo("DENY");
            assertThat(event.action()).isEqualTo("access");
        });
    }

    private static Map<String, Object> body(String name, List<String> roles) {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("name", name);
        body.put("roles", roles);
        return body;
    }

    private static HttpHeaders headers(String roles, UUID regionId) {
        HttpHeaders headers = new HttpHeaders();
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", regionId.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("X-Request-Id", "req-apikey-" + SEQ.get());
        headers.set("Idempotency-Key", "apikey-test-" + SEQ.incrementAndGet());
        return headers;
    }

    private static HttpHeaders jsonHeaders(String roles, UUID regionId) {
        HttpHeaders headers = headers(roles, regionId);
        headers.setContentType(MediaType.APPLICATION_JSON);
        return headers;
    }

    private static HttpHeaders keyHeaders(String rawKey) {
        HttpHeaders headers = new HttpHeaders();
        headers.set("X-Api-Key", rawKey);
        headers.set("X-Request-Id", "req-apikey-" + SEQ.incrementAndGet());
        headers.set("Idempotency-Key", "apikey-key-" + SEQ.incrementAndGet());
        return headers;
    }

    private static HttpHeaders keyHeaders(String rawKey, UUID regionId) {
        HttpHeaders headers = keyHeaders(rawKey);
        headers.set("X-Region-Id", regionId.toString());
        return headers;
    }

    private static HttpHeaders headersWithApiKey(String rawKey, String tenantId, String regionId) {
        HttpHeaders headers = keyHeaders(rawKey);
        headers.set("X-Tenant-Id", tenantId);
        if (regionId != null) {
            headers.set("X-Region-Id", regionId);
        }
        return headers;
    }

    private static String sha256Hex(String value) throws Exception {
        MessageDigest digest = MessageDigest.getInstance("SHA-256");
        return HexFormat.of().formatHex(digest.digest(value.getBytes(StandardCharsets.UTF_8)));
    }
}
