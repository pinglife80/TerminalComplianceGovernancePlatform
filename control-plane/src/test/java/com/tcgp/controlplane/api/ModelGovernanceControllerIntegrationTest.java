package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.security.TenantContextFilter;
import java.util.List;
import java.util.Map;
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
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ObjectNode;

/** 行为基线与模型治理端到端集成测试（FR-AI-02/03/04）。 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class ModelGovernanceControllerIntegrationTest {

    private static final UUID TENANT_A = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_A = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final UUID TENANT_B = UUID.fromString("55555555-5555-4555-8555-555555555555");
    private static final UUID REGION_B = UUID.fromString("66666666-6666-4666-8666-666666666666");
    private static final ObjectMapper MAPPER = new ObjectMapper();

    @Autowired
    private TestRestTemplate restTemplate;

    @Autowired
    private InMemoryAuditSink auditSink;

    @BeforeEach
    void clearAudit() {
        auditSink.clear();
    }

    @Test
    void registerPublishCanaryRollbackDriftAndIsolation() {
        String name = "behavior-baseline-" + UUID.randomUUID().toString().substring(0, 8);

        ObjectNode registerV1 = registerBody(name, 1, "a".repeat(64));
        ResponseEntity<String> forbidden = exchange(
                HttpMethod.POST, "/api/v1/models", registerV1, "OPERATOR", TENANT_A, REGION_A);
        assertThat(forbidden.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        ResponseEntity<String> created = exchange(
                HttpMethod.POST, "/api/v1/models", registerV1, "ADMIN", TENANT_A, REGION_A);
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        JsonNode createdBody = read(created);
        assertThat(createdBody.path("name").asText()).isEqualTo(name);
        assertThat(createdBody.path("versions").size()).isEqualTo(1);
        assertThat(createdBody.path("versions").get(0).path("status").asText()).isEqualTo("CANDIDATE");
        assertThat(createdBody.path("versions").get(0).path("checksum").asText()).hasSize(64);

        ResponseEntity<String> duplicate = exchange(
                HttpMethod.POST, "/api/v1/models", registerV1, "ADMIN", TENANT_A, REGION_A);
        assertThat(duplicate.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);

        ObjectNode badChecksum = registerBody(name, 2, "xyz");
        ResponseEntity<String> bad = exchange(
                HttpMethod.POST, "/api/v1/models", badChecksum, "ADMIN", TENANT_A, REGION_A);
        assertThat(bad.getStatusCode().value()).isEqualTo(422);

        ResponseEntity<String> reader = exchange(
                HttpMethod.GET, "/api/v1/models/" + name, null, "VIEWER", TENANT_A, REGION_A);
        assertThat(reader.getStatusCode()).isEqualTo(HttpStatus.OK);

        // v1 晋升生产。
        ResponseEntity<String> promotedV1 = exchange(
                HttpMethod.POST, "/api/v1/models/" + name + ":publish",
                Map.of("version", 1, "mode", "PRODUCTION"), "ADMIN", TENANT_A, REGION_A);
        assertThat(promotedV1.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode v1Detail = read(promotedV1);
        assertThat(v1Detail.path("routing").path("productionVersion").asInt()).isEqualTo(1);
        assertThat(v1Detail.path("versions").get(0).path("status").asText()).isEqualTo("PRODUCTION");

        // 注册 v2 并按设备组灰度。
        ObjectNode registerV2 = registerBody(name, 2, "b".repeat(64));
        assertThat(exchange(HttpMethod.POST, "/api/v1/models", registerV2, "ADMIN", TENANT_A, REGION_A)
                .getStatusCode()).isEqualTo(HttpStatus.CREATED);
        ObjectNode canary = MAPPER.createObjectNode();
        canary.put("version", 2);
        canary.put("mode", "CANARY");
        canary.putArray("deviceGroups").add("group-a");
        ResponseEntity<String> canaryResponse = exchange(
                HttpMethod.POST, "/api/v1/models/" + name + ":publish",
                canary, "ADMIN", TENANT_A, REGION_A);
        assertThat(canaryResponse.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode canaryDetail = read(canaryResponse);
        assertThat(canaryDetail.path("routing").path("canaryVersion").asInt()).isEqualTo(2);
        assertThat(canaryDetail.path("routing").path("productionVersion").asInt()).isEqualTo(1);

        ResponseEntity<String> canaryRoute = exchange(
                HttpMethod.GET,
                "/api/v1/models/" + name + ":routing?deviceGroup=group-a",
                null, "VIEWER", TENANT_A, REGION_A);
        assertThat(canaryRoute.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(read(canaryRoute).path("version").asInt()).isEqualTo(2);
        assertThat(read(canaryRoute).path("status").asText()).isEqualTo("CANARY");
        ResponseEntity<String> prodRoute = exchange(
                HttpMethod.GET,
                "/api/v1/models/" + name + ":routing?deviceGroup=other-group",
                null, "VIEWER", TENANT_A, REGION_A);
        assertThat(read(prodRoute).path("version").asInt()).isEqualTo(1);
        assertThat(read(prodRoute).path("status").asText()).isEqualTo("PRODUCTION");

        // 灰度版本漂移越界自动回滚灰度（TC-AI-01 灰度分支），保留生产版本。
        ObjectNode canaryDrift = MAPPER.createObjectNode();
        canaryDrift.put("version", 2);
        canaryDrift.put("psi", 0.4);
        canaryDrift.put("kl", 0.1);
        ResponseEntity<String> canaryDriftResponse = exchange(
                HttpMethod.POST, "/api/v1/models/" + name + ":drift",
                canaryDrift, "ADMIN", TENANT_A, REGION_A);
        assertThat(canaryDriftResponse.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode canaryDriftBody = read(canaryDriftResponse);
        assertThat(canaryDriftBody.path("record").path("action").asText()).isEqualTo("ROLLBACK_CANARY");
        assertThat(canaryDriftBody.path("rolledBack").asBoolean()).isTrue();
        assertThat(canaryDriftBody.path("activeVersion").asInt()).isEqualTo(1);
        ResponseEntity<String> afterCanaryRollback = exchange(
                HttpMethod.GET,
                "/api/v1/models/" + name + ":routing?deviceGroup=group-a",
                null, "VIEWER", TENANT_A, REGION_A);
        assertThat(read(afterCanaryRollback).path("version").asInt()).isEqualTo(1);

        // 将 v2 晋升生产，previousProductionVersion 记录 v1。
        ObjectNode promoteV2 = MAPPER.createObjectNode();
        promoteV2.put("version", 2);
        promoteV2.put("mode", "PRODUCTION");
        ResponseEntity<String> promotedV2 = exchange(
                HttpMethod.POST, "/api/v1/models/" + name + ":publish",
                promoteV2, "ADMIN", TENANT_A, REGION_A);
        assertThat(promotedV2.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode v2Detail = read(promotedV2);
        assertThat(v2Detail.path("routing").path("productionVersion").asInt()).isEqualTo(2);
        assertThat(v2Detail.path("routing").path("previousProductionVersion").asInt()).isEqualTo(1);
        assertThat(v2Detail.path("versions").get(0).path("status").asText()).isEqualTo("RETIRED");

        // 生产版本漂移越界自动回滚到上一稳定版本。
        ObjectNode prodDrift = MAPPER.createObjectNode();
        prodDrift.put("version", 2);
        prodDrift.put("psi", 0.1);
        prodDrift.put("kl", 0.5);
        ResponseEntity<String> prodDriftResponse = exchange(
                HttpMethod.POST, "/api/v1/models/" + name + ":drift",
                prodDrift, "ADMIN", TENANT_A, REGION_A);
        assertThat(prodDriftResponse.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode prodDriftBody = read(prodDriftResponse);
        assertThat(prodDriftBody.path("record").path("action").asText()).isEqualTo("ROLLBACK");
        assertThat(prodDriftBody.path("rolledBack").asBoolean()).isTrue();
        assertThat(prodDriftBody.path("activeVersion").asInt()).isEqualTo(1);
        JsonNode afterProdDrift = read(exchange(
                HttpMethod.GET, "/api/v1/models/" + name,
                null, "VIEWER", TENANT_A, REGION_A));
        assertThat(afterProdDrift.path("routing").path("productionVersion").asInt()).isEqualTo(1);
        assertThat(afterProdDrift.path("driftRecords").size()).isEqualTo(2);

        // 手动回滚到 v2，再验证默认回滚与非法目标。
        ObjectNode manualRollback = MAPPER.createObjectNode();
        manualRollback.put("targetVersion", 2);
        manualRollback.put("reason", "人工回滚验证");
        ResponseEntity<String> rolledBack = exchange(
                HttpMethod.POST, "/api/v1/models/" + name + ":rollback",
                manualRollback, "ADMIN", TENANT_A, REGION_A);
        assertThat(rolledBack.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(read(rolledBack).path("routing").path("productionVersion").asInt()).isEqualTo(2);
        ObjectNode badTarget = MAPPER.createObjectNode();
        badTarget.put("targetVersion", 2);
        ResponseEntity<String> badRollback = exchange(
                HttpMethod.POST, "/api/v1/models/" + name + ":rollback",
                badTarget, "ADMIN", TENANT_A, REGION_A);
        assertThat(badRollback.getStatusCode().value()).isEqualTo(422);

        // 权限、租户隔离与审计。
        ResponseEntity<String> restoreForbidden = exchange(
                HttpMethod.POST, "/api/v1/models/" + name + ":rollback",
                Map.of(), "OPERATOR", TENANT_A, REGION_A);
        assertThat(restoreForbidden.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        ResponseEntity<String> otherTenant = exchange(
                HttpMethod.GET, "/api/v1/models/" + name,
                null, "ADMIN", TENANT_B, REGION_B);
        assertThat(otherTenant.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        ResponseEntity<String> otherList = exchange(
                HttpMethod.GET, "/api/v1/models", null, "ADMIN", TENANT_B, REGION_B);
        assertThat(otherList.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(read(otherList).path("total").asInt()).isZero();

        assertThat(auditSink.events())
                .anyMatch(event -> "model.register".equals(event.action()))
                .anyMatch(event -> "model.publish".equals(event.action()))
                .anyMatch(event -> "model.rollback".equals(event.action()))
                .anyMatch(event -> "model.drift.record".equals(event.action())
                        && "ROLLBACK_CANARY".equals(event.decision()));
    }

    @Test
    void percentageCanaryRoutesDeterministicallyAndRejectsInvalidRequests() {
        String name = "behavior-pct-" + UUID.randomUUID().toString().substring(0, 8);
        assertThat(exchange(HttpMethod.POST, "/api/v1/models",
                registerBody(name, 1, "c".repeat(64)), "ADMIN", TENANT_A, REGION_A)
                .getStatusCode()).isEqualTo(HttpStatus.CREATED);
        assertThat(exchange(HttpMethod.POST, "/api/v1/models",
                registerBody(name, 2, "d".repeat(64)), "ADMIN", TENANT_A, REGION_A)
                .getStatusCode()).isEqualTo(HttpStatus.CREATED);
        assertThat(exchange(HttpMethod.POST, "/api/v1/models/" + name + ":publish",
                Map.of("version", 1, "mode", "PRODUCTION"), "ADMIN", TENANT_A, REGION_A)
                .getStatusCode()).isEqualTo(HttpStatus.OK);
        ObjectNode canary = MAPPER.createObjectNode();
        canary.put("version", 2);
        canary.put("mode", "CANARY");
        canary.put("canaryPercent", 100);
        ResponseEntity<String> response = exchange(
                HttpMethod.POST, "/api/v1/models/" + name + ":publish",
                canary, "ADMIN", TENANT_A, REGION_A);
        assertThat(response.getStatusCode()).as(response.getBody()).isEqualTo(HttpStatus.OK);
        assertThat(read(response).path("routing").path("canaryPercent").asInt()).isEqualTo(100);
        ResponseEntity<String> routing = exchange(
                HttpMethod.GET, "/api/v1/models/" + name + ":routing?deviceGroup=any-group",
                null, "VIEWER", TENANT_A, REGION_A);
        assertThat(routing.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(read(routing).path("version").asInt()).isEqualTo(2);

        ObjectNode invalidPercent = MAPPER.createObjectNode();
        invalidPercent.put("version", 2);
        invalidPercent.put("mode", "CANARY");
        invalidPercent.put("canaryPercent", 150);
        assertThat(exchange(
                HttpMethod.POST, "/api/v1/models/" + name + ":publish",
                invalidPercent, "ADMIN", TENANT_A, REGION_A)
                .getStatusCode().value()).isEqualTo(422);
        assertThat(exchange(
                HttpMethod.POST, "/api/v1/models/" + name + ":publish",
                Map.of("version", 2, "mode", "UNKNOWN"), "ADMIN", TENANT_A, REGION_A)
                .getStatusCode().value()).isEqualTo(422);
        assertThat(exchange(
                HttpMethod.GET, "/api/v1/models/not-exists-model",
                null, "VIEWER", TENANT_A, REGION_A)
                .getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
    }

    private static ObjectNode registerBody(String name, int version, String checksum) {
        ObjectNode body = MAPPER.createObjectNode();
        body.put("name", name);
        body.put("version", version);
        body.put("groupKey", "laptop|employee|cn-east");
        body.put("featureVersion", "behavior-v1");
        body.set("trainingRange", MAPPER.valueToTree(Map.of("samples", 120)));
        body.set("metrics", MAPPER.valueToTree(Map.of("recall", 0.86, "false_positive_rate", 0.03)));
        body.put("checksum", checksum);
        body.put("signature", "hmac-sha256:" + "e".repeat(64));
        body.put("owner", "ai-owner");
        body.set("modelCard", MAPPER.valueToTree(Map.of("defaultAction", "ALERT_ONLY")));
        return body;
    }

    private static JsonNode read(ResponseEntity<String> response) {
        return MAPPER.readTree(response.getBody());
    }

    private ResponseEntity<String> exchange(
            HttpMethod method,
            String path,
            Object body,
            String roles,
            UUID tenantId,
            UUID regionId) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set(TenantContextFilter.HEADER_TENANT, tenantId.toString());
        headers.set(TenantContextFilter.HEADER_REGION, regionId.toString());
        headers.set("Idempotency-Key", UUID.randomUUID().toString());
        if (roles != null) {
            headers.set(TenantContextFilter.HEADER_ROLES, roles);
        }
        String payload = body == null ? null : MAPPER.writeValueAsString(body);
        return restTemplate.exchange(path, method, new HttpEntity<>(payload, headers), String.class);
    }
}
