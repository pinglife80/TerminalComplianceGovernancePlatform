package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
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
class ConfigVersionControllerIntegrationTest {

    private static final ObjectMapper JSON = new ObjectMapper();
    private static final AtomicInteger SEQ = new AtomicInteger();

    @Autowired
    private TestRestTemplate restTemplate;

    @MockitoSpyBean(name = "auditChainSink")
    private InMemoryAuditSink auditSink;

    @BeforeEach
    void setUp() {
        auditSink.clear();
    }

    @Test
    void configVersionLifecycleValidationPublishAndDesiredState() throws Exception {
        UUID tenantId = UUID.randomUUID();
        UUID regionId = UUID.randomUUID();
        UUID otherRegionId = UUID.randomUUID();

        ResponseEntity<String> emptyList = restTemplate.exchange(
                "/api/v1/configs",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", tenantId, regionId)),
                String.class);
        assertThat(emptyList.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(emptyList.getBody()).get("total").asLong()).isZero();

        Map<String, Object> createBody = new LinkedHashMap<>();
        createBody.put("type", "ingestion");
        createBody.put("content", Map.of("batchSize", 100, "format", "json"));
        ResponseEntity<String> viewerCreate = restTemplate.exchange(
                "/api/v1/configs",
                HttpMethod.POST,
                new HttpEntity<>(createBody, headers("VIEWER", tenantId, regionId)),
                String.class);
        assertThat(viewerCreate.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(viewerCreate.getBody()).contains("AUTHZ_403");

        ResponseEntity<String> created = restTemplate.exchange(
                "/api/v1/configs",
                HttpMethod.POST,
                new HttpEntity<>(createBody, headers("ADMIN", tenantId, regionId)),
                String.class);
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        JsonNode v1 = JSON.readTree(created.getBody());
        String firstId = v1.get("configId").asString();
        assertThat(v1.get("type").asString()).isEqualTo("INGESTION");
        assertThat(v1.get("scope").asString()).isEqualTo("region:" + regionId);
        assertThat(v1.get("version").asInt()).isEqualTo(1);
        assertThat(v1.get("status").asString()).isEqualTo("DRAFT");
        assertThat(v1.get("rolloutMode").asString()).isEqualTo("FULL");
        assertThat(v1.get("canaryPercent").isNull()).isTrue();
        assertThat(v1.get("checksum").asString()).matches("^[0-9a-f]{64}$");
        assertThat(v1.get("contentRef").asString()).isEqualTo("config://" + firstId + "/v1");
        assertThat(v1.get("content").get("batchSize").asInt()).isEqualTo(100);
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("config.create");
            assertThat(event.resource()).isEqualTo("config:" + firstId);
            assertThat(event.afterState()).contains("type=INGESTION")
                    .contains("version=1")
                    .contains("status=DRAFT");
        });

        Map<String, Object> v2Body = new LinkedHashMap<>();
        v2Body.put("type", "INGESTION");
        v2Body.put("content", Map.of("batchSize", 200, "format", "json"));
        v2Body.put("rolloutMode", "CANARY");
        v2Body.put("canaryPercent", 20);
        ResponseEntity<String> createdV2 = restTemplate.exchange(
                "/api/v1/configs",
                HttpMethod.POST,
                new HttpEntity<>(v2Body, headers("ADMIN", tenantId, regionId)),
                String.class);
        assertThat(createdV2.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        JsonNode v2 = JSON.readTree(createdV2.getBody());
        assertThat(v2.get("version").asInt()).isEqualTo(2);
        assertThat(v2.get("rolloutMode").asString()).isEqualTo("CANARY");
        assertThat(v2.get("canaryPercent").asInt()).isEqualTo(20);
        assertThat(v2.get("checksum").asString()).isNotEqualTo(v1.get("checksum").asString());

        Map<String, Object> scheduledBody = new LinkedHashMap<>();
        scheduledBody.put("type", "alerting");
        scheduledBody.put("scope", "device-group:office");
        scheduledBody.put("content", Map.of("channels", List.of("EMAIL", "IM")));
        scheduledBody.put("rolloutMode", "SCHEDULED");
        scheduledBody.put("effectiveFrom", "2026-12-25T00:00:00Z");
        scheduledBody.put("effectiveUntil", "2027-01-01T00:00:00Z");
        ResponseEntity<String> scheduled = restTemplate.exchange(
                "/api/v1/configs",
                HttpMethod.POST,
                new HttpEntity<>(scheduledBody, headers("ADMIN", tenantId, regionId)),
                String.class);
        assertThat(scheduled.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        JsonNode scheduledBodyNode = JSON.readTree(scheduled.getBody());
        assertThat(scheduledBodyNode.get("version").asInt()).isEqualTo(1);
        assertThat(scheduledBodyNode.get("rolloutMode").asString()).isEqualTo("SCHEDULED");

        assertUnprocessable(restTemplate, createBody, "type", "1BAD", tenantId, regionId);
        assertUnprocessableMap(restTemplate, Map.of("type", "INGESTION",
                "content", Map.of("a", 1), "rolloutMode", "UNKNOWN"), tenantId, regionId);
        assertUnprocessableMap(restTemplate, Map.of("type", "INGESTION",
                "content", Map.of("a", 1), "rolloutMode", "CANARY"), tenantId, regionId);
        assertUnprocessableMap(restTemplate, Map.of("type", "INGESTION",
                "content", Map.of("a", 1), "rolloutMode", "CANARY", "canaryPercent", 0),
                tenantId, regionId);
        assertUnprocessableMap(restTemplate, Map.of("type", "INGESTION",
                "content", Map.of("a", 1), "canaryPercent", 10), tenantId, regionId);
        assertUnprocessableMap(restTemplate, Map.of("type", "INGESTION",
                "content", Map.of("a", 1), "rolloutMode", "SCHEDULED"), tenantId, regionId);
        assertUnprocessableMap(restTemplate, Map.of("type", "INGESTION",
                "content", Map.of("a", 1), "rolloutMode", "SCHEDULED",
                "effectiveFrom", "2027-01-01T00:00:00Z",
                "effectiveUntil", "2026-12-01T00:00:00Z"), tenantId, regionId);
        assertUnprocessableMap(restTemplate, Map.of("type", "INGESTION",
                "content", List.of("not", "object")), tenantId, regionId);
        assertUnprocessableMap(restTemplate, Map.of("type", "INGESTION",
                "content", Map.of("nested", Map.of("dbPassword", "plain"))), tenantId, regionId);
        assertUnprocessableMap(restTemplate, Map.of("type", "INGESTION"), tenantId, regionId);

        ResponseEntity<String> filtered = restTemplate.exchange(
                "/api/v1/configs?type=ingestion&status=DRAFT&page=1&pageSize=1",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", tenantId, regionId)),
                String.class);
        assertThat(filtered.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode page = JSON.readTree(filtered.getBody());
        assertThat(page.get("total").asLong()).isEqualTo(2);
        assertThat(page.get("items").size()).isEqualTo(1);
        assertThat(page.get("items").get(0).get("version").asInt()).isEqualTo(2);

        ResponseEntity<String> viewerPublish = restTemplate.exchange(
                "/api/v1/configs/" + firstId + ":publish",
                HttpMethod.POST,
                new HttpEntity<>(headers("VIEWER", tenantId, regionId)),
                String.class);
        assertThat(viewerPublish.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        ResponseEntity<ApiError> otherRegionPublish = restTemplate.exchange(
                "/api/v1/configs/" + firstId + ":publish",
                HttpMethod.POST,
                new HttpEntity<>(headers("ADMIN", tenantId, otherRegionId)),
                ApiError.class);
        assertThat(otherRegionPublish.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        assertThat(otherRegionPublish.getBody().code()).isEqualTo("RES_404");

        ResponseEntity<String> published = restTemplate.exchange(
                "/api/v1/configs/" + firstId + ":publish",
                HttpMethod.POST,
                new HttpEntity<>(headers("ADMIN", tenantId, regionId)),
                String.class);
        assertThat(published.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode publishedBody = JSON.readTree(published.getBody());
        assertThat(publishedBody.get("status").asString()).isEqualTo("PUBLISHED");
        assertThat(publishedBody.get("publishedBy").asString()).isEqualTo("test-admin");
        assertThat(publishedBody.get("publishedAt").isNull()).isFalse();
        assertThat(publishedBody.get("version").asInt()).isEqualTo(1);
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("config.publish");
            assertThat(event.resource()).isEqualTo("config:" + firstId);
            assertThat(event.beforeState()).contains("status=DRAFT");
            assertThat(event.afterState()).contains("status=PUBLISHED")
                    .contains("version=1");
        });

        ResponseEntity<ApiError> republish = restTemplate.exchange(
                "/api/v1/configs/" + firstId + ":publish",
                HttpMethod.POST,
                new HttpEntity<>(headers("ADMIN", tenantId, regionId)),
                ApiError.class);
        assertThat(republish.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(republish.getBody().code()).isEqualTo("CONFLICT_409");

        ResponseEntity<ApiError> unknownPublish = restTemplate.exchange(
                "/api/v1/configs/" + UUID.randomUUID() + ":publish",
                HttpMethod.POST,
                new HttpEntity<>(headers("ADMIN", tenantId, regionId)),
                ApiError.class);
        assertThat(unknownPublish.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);

        ResponseEntity<String> desired = restTemplate.exchange(
                "/api/v1/rules:desired-state",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", tenantId, regionId)),
                String.class);
        assertThat(desired.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode desiredConfigs = JSON.readTree(desired.getBody()).get("configs");
        assertThat(desiredConfigs.isArray()).isTrue();
        assertThat(desiredConfigs.size()).isEqualTo(1);
        assertThat(desiredConfigs.get(0).get("type").asString()).isEqualTo("INGESTION");
        assertThat(desiredConfigs.get(0).get("version").asInt()).isEqualTo(1);
        assertThat(desiredConfigs.get(0).get("status").asString()).isEqualTo("PUBLISHED");

        String secondId = v2.get("configId").asString();
        ResponseEntity<String> publishV2 = restTemplate.exchange(
                "/api/v1/configs/" + secondId + ":publish",
                HttpMethod.POST,
                new HttpEntity<>(headers("ADMIN", tenantId, regionId)),
                String.class);
        assertThat(publishV2.getStatusCode()).isEqualTo(HttpStatus.OK);
        ResponseEntity<String> desiredAfter = restTemplate.exchange(
                "/api/v1/rules:desired-state",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", tenantId, regionId)),
                String.class);
        JsonNode desiredConfigsAfter = JSON.readTree(desiredAfter.getBody()).get("configs");
        assertThat(desiredConfigsAfter.size()).isEqualTo(1);
        assertThat(desiredConfigsAfter.get(0).get("version").asInt()).isEqualTo(2);

        ResponseEntity<String> viewerRollback = restTemplate.exchange(
                "/api/v1/configs/" + firstId + ":rollback",
                HttpMethod.POST,
                new HttpEntity<>(headers("VIEWER", tenantId, regionId)),
                String.class);
        assertThat(viewerRollback.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        ResponseEntity<ApiError> otherRegionRollback = restTemplate.exchange(
                "/api/v1/configs/" + firstId + ":rollback",
                HttpMethod.POST,
                new HttpEntity<>(headers("ADMIN", tenantId, otherRegionId)),
                ApiError.class);
        assertThat(otherRegionRollback.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        assertThat(otherRegionRollback.getBody().code()).isEqualTo("RES_404");

        ResponseEntity<String> rollbackV1 = restTemplate.exchange(
                "/api/v1/configs/" + firstId + ":rollback",
                HttpMethod.POST,
                new HttpEntity<>(headers("ADMIN", tenantId, regionId)),
                String.class);
        assertThat(rollbackV1.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode rolledBack = JSON.readTree(rollbackV1.getBody());
        String rollbackId = rolledBack.get("configId").asString();
        assertThat(rolledBack.get("version").asInt()).isEqualTo(3);
        assertThat(rolledBack.get("status").asString()).isEqualTo("PUBLISHED");
        assertThat(rolledBack.get("checksum").asString()).isEqualTo(v1.get("checksum").asString());
        assertThat(rolledBack.get("content").get("batchSize").asInt()).isEqualTo(100);
        assertThat(rolledBack.get("contentRef").asString()).isEqualTo("config://" + rollbackId + "/v3");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("config.rollback");
            assertThat(event.resource()).isEqualTo("config:" + rollbackId);
            assertThat(event.afterState()).contains("version=3")
                    .contains("rollbackOf=" + firstId + "/v1");
        });
        ResponseEntity<String> desiredAfterRollback = restTemplate.exchange(
                "/api/v1/rules:desired-state",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", tenantId, regionId)),
                String.class);
        JsonNode desiredConfigsAfterRollback =
                JSON.readTree(desiredAfterRollback.getBody()).get("configs");
        assertThat(desiredConfigsAfterRollback.size()).isEqualTo(1);
        assertThat(desiredConfigsAfterRollback.get(0).get("version").asInt()).isEqualTo(3);
        assertThat(desiredConfigsAfterRollback.get(0).get("checksum").asString())
                .isEqualTo(v1.get("checksum").asString());

        ResponseEntity<ApiError> sameContentRollback = restTemplate.exchange(
                "/api/v1/configs/" + firstId + ":rollback",
                HttpMethod.POST,
                new HttpEntity<>(headers("ADMIN", tenantId, regionId)),
                ApiError.class);
        assertThat(sameContentRollback.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(sameContentRollback.getBody().code()).isEqualTo("CONFLICT_409");

        ResponseEntity<String> rollbackV2 = restTemplate.exchange(
                "/api/v1/configs/" + secondId + ":rollback",
                HttpMethod.POST,
                new HttpEntity<>(headers("ADMIN", tenantId, regionId)),
                String.class);
        assertThat(rollbackV2.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode rolledBackV2 = JSON.readTree(rollbackV2.getBody());
        assertThat(rolledBackV2.get("version").asInt()).isEqualTo(4);
        assertThat(rolledBackV2.get("checksum").asString()).isEqualTo(v2.get("checksum").asString());
        assertThat(rolledBackV2.get("rolloutMode").asString()).isEqualTo("FULL");

        ResponseEntity<String> draftCreated = restTemplate.exchange(
                "/api/v1/configs",
                HttpMethod.POST,
                new HttpEntity<>(createBody, headers("ADMIN", tenantId, regionId)),
                String.class);
        assertThat(draftCreated.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        String draftId = JSON.readTree(draftCreated.getBody()).get("configId").asString();
        ResponseEntity<ApiError> draftRollback = restTemplate.exchange(
                "/api/v1/configs/" + draftId + ":rollback",
                HttpMethod.POST,
                new HttpEntity<>(headers("ADMIN", tenantId, regionId)),
                ApiError.class);
        assertThat(draftRollback.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(draftRollback.getBody().code()).isEqualTo("CONFLICT_409");

        ResponseEntity<String> badStatusFilter = restTemplate.exchange(
                "/api/v1/configs?status=UNKNOWN",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", tenantId, regionId)),
                String.class);
        assertThat(badStatusFilter.getStatusCode().value()).isEqualTo(422);
    }

    private static void assertUnprocessable(
            TestRestTemplate restTemplate,
            Map<String, Object> template,
            String field,
            Object value,
            UUID tenantId,
            UUID regionId) {
        Map<String, Object> body = new LinkedHashMap<>(template);
        body.put(field, value);
        assertUnprocessableMap(restTemplate, body, tenantId, regionId);
    }

    private static void assertUnprocessableMap(
            TestRestTemplate restTemplate, Map<String, Object> body, UUID tenantId, UUID regionId) {
        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/configs",
                HttpMethod.POST,
                new HttpEntity<>(body, headers("ADMIN", tenantId, regionId)),
                String.class);
        assertThat(response.getStatusCode().value()).isEqualTo(422);
    }

    private static HttpHeaders headers(String roles, UUID tenantId, UUID regionId) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set("X-Tenant-Id", tenantId.toString());
        headers.set("X-Region-Id", regionId.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("Idempotency-Key", "cfg-test-" + SEQ.incrementAndGet());
        return headers;
    }
}
