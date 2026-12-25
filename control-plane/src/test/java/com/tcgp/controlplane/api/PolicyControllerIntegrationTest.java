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
class PolicyControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final UUID OTHER_REGION_ID = UUID.fromString("33333333-3333-4333-8333-333333333333");
    private static final UUID OTHER_TENANT_ID = UUID.fromString("44444444-4444-4444-8444-444444444444");
    private static final UUID GOV_TENANT_ID = UUID.fromString("55555555-5555-4555-8555-555555555555");
    private static final UUID GOV_REGION_ID = UUID.fromString("66666666-6666-4666-8666-666666666666");
    private static final UUID GOV_OTHER_REGION_ID = UUID.fromString("77777777-7777-4777-8777-777777777777");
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
    void policyLifecycleBindingsDesiredStateAndAudit() {
        Map<String, Object> create = new LinkedHashMap<>();
        create.put("name", "office-usb-policy");
        create.put("description", "办公区 USB 隔离策略");
        create.put("priority", 10);
        create.put("actionType", "QUARANTINE");
        create.put("actionTarget", "vlan-999");
        create.put("requireApproval", false);
        create.put("matchRuleIds", List.of("R-USB-001"));
        create.put("matchRiskLevels", List.of("high"));
        ResponseEntity<String> created = restTemplate.exchange(
                "/api/v1/policies",
                HttpMethod.POST,
                new HttpEntity<>(create, jsonHeaders("ADMIN", TENANT_ID, REGION_ID)),
                String.class);
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        JsonNode policy = JSON.readTree(created.getBody());
        String policyId = policy.get("policyId").asString();
        assertThat(policy.get("priority").asInt()).isEqualTo(10);
        assertThat(policy.get("actionType").asString()).isEqualTo("QUARANTINE");
        assertThat(policy.get("status").asString()).isEqualTo("ACTIVE");
        assertThat(policy.get("version").asInt()).isEqualTo(1);
        assertThat(policy.get("matchRiskLevels").toString()).contains("HIGH");
        assertThat(policy.get("bindings").toString()).contains(REGION_ID.toString()).contains("*");

        ResponseEntity<String> listed = restTemplate.exchange(
                "/api/v1/policies?status=ACTIVE&page=1&pageSize=20",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", TENANT_ID, REGION_ID)),
                String.class);
        assertThat(listed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(listed.getBody()).contains(policyId).doesNotContain("password");

        ResponseEntity<String> otherRegion = restTemplate.exchange(
                "/api/v1/policies",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", TENANT_ID, OTHER_REGION_ID)),
                String.class);
        assertThat(otherRegion.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(otherRegion.getBody()).doesNotContain(policyId);
        ResponseEntity<ApiError> otherRegionDetail = restTemplate.exchange(
                "/api/v1/policies/" + policyId,
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", TENANT_ID, OTHER_REGION_ID)),
                ApiError.class);
        assertThat(otherRegionDetail.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        ResponseEntity<ApiError> otherTenantDetail = restTemplate.exchange(
                "/api/v1/policies/" + policyId,
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", OTHER_TENANT_ID, REGION_ID)),
                ApiError.class);
        assertThat(otherTenantDetail.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);

        // 期望状态下发活跃策略（供数据面 rulesync 热替换）。
        ResponseEntity<String> desired = restTemplate.exchange(
                "/api/v1/rules:desired-state",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", TENANT_ID, REGION_ID)),
                String.class);
        assertThat(desired.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode desiredBody = JSON.readTree(desired.getBody());
        assertThat(desiredBody.get("policies").size()).isEqualTo(1);
        assertThat(desiredBody.get("policies").get(0).get("policyId").asString()).isEqualTo(policyId);
        assertThat(desiredBody.get("policies").get(0).get("deviceGroup").asString()).isEqualTo("*");

        Map<String, Object> binding = new LinkedHashMap<>();
        binding.put("regionId", REGION_ID.toString());
        binding.put("deviceGroup", "office");
        binding.put("effectiveFrom", "2026-12-24T00:00:00Z");
        binding.put("effectiveUntil", "2027-12-24T00:00:00Z");
        ResponseEntity<String> bound = restTemplate.exchange(
                "/api/v1/policies/" + policyId + "/bindings",
                HttpMethod.POST,
                new HttpEntity<>(binding, jsonHeaders("ADMIN", TENANT_ID, REGION_ID)),
                String.class);
        assertThat(bound.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode boundPolicy = JSON.readTree(bound.getBody());
        assertThat(boundPolicy.get("version").asInt()).isEqualTo(2);
        assertThat(boundPolicy.get("bindings").size()).isEqualTo(2);
        assertThat(boundPolicy.get("bindings").toString()).contains("office");

        ResponseEntity<String> desiredAfterBinding = restTemplate.exchange(
                "/api/v1/rules:desired-state",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", TENANT_ID, REGION_ID)),
                String.class);
        assertThat(JSON.readTree(desiredAfterBinding.getBody()).get("policies").size()).isEqualTo(2);

        Map<String, Object> update = new LinkedHashMap<>(create);
        update.put("status", "DISABLED");
        update.put("priority", 5);
        ResponseEntity<String> updated = restTemplate.exchange(
                "/api/v1/policies/" + policyId,
                HttpMethod.PUT,
                new HttpEntity<>(update, jsonHeaders("ADMIN", TENANT_ID, REGION_ID)),
                String.class);
        assertThat(updated.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode updatedPolicy = JSON.readTree(updated.getBody());
        assertThat(updatedPolicy.get("status").asString()).isEqualTo("DISABLED");
        assertThat(updatedPolicy.get("version").asInt()).isEqualTo(3);
        assertThat(updatedPolicy.get("bindings").size()).isEqualTo(2);

        ResponseEntity<String> desiredAfterDisable = restTemplate.exchange(
                "/api/v1/rules:desired-state",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", TENANT_ID, REGION_ID)),
                String.class);
        assertThat(JSON.readTree(desiredAfterDisable.getBody()).get("policies").size()).isZero();

        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("policy.create");
            assertThat(event.resource()).isEqualTo("policy:" + policyId);
            assertThat(event.afterState()).contains("priority=10").contains("bindings=1");
        });
        assertThat(auditSink.events()).anySatisfy(event ->
                assertThat(event.action()).isEqualTo("policy.binding.add"));
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("policy.update");
            assertThat(event.afterState()).contains("status=DISABLED").contains("version=3");
        });
    }

    @Test
    void policyVersionRollbackRolloutReconciliationFR_GOV_05() {
        Map<String, Object> create = new LinkedHashMap<>();
        create.put("name", "canary-policy");
        create.put("priority", 30);
        create.put("actionType", "QUARANTINE");
        create.put("actionTarget", "vlan-300");
        create.put("matchRuleIds", List.of("R-USB-001"));
        create.put("rolloutMode", "CANARY");
        create.put("canaryPercent", 30);
        ResponseEntity<String> created = restTemplate.exchange(
                "/api/v1/policies",
                HttpMethod.POST,
                new HttpEntity<>(create, jsonHeaders("ADMIN", GOV_TENANT_ID, GOV_REGION_ID)),
                String.class);
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        JsonNode first = JSON.readTree(created.getBody());
        String policyId = first.get("policyId").asString();
        assertThat(first.get("rolloutMode").asString()).isEqualTo("CANARY");
        assertThat(first.get("canaryPercent").asInt()).isEqualTo(30);

        ResponseEntity<String> desired = restTemplate.exchange(
                "/api/v1/rules:desired-state",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", GOV_TENANT_ID, GOV_REGION_ID)),
                String.class);
        JsonNode desiredPolicy = JSON.readTree(desired.getBody()).get("policies").get(0);
        assertThat(desiredPolicy.get("rolloutMode").asString()).isEqualTo("CANARY");
        assertThat(desiredPolicy.get("canaryPercent").asInt()).isEqualTo(30);

        // 更新时省略 rollout 字段保留原发布模式，版本递增并写入不可变快照。
        Map<String, Object> update = new LinkedHashMap<>(create);
        update.remove("rolloutMode");
        update.remove("canaryPercent");
        update.put("priority", 15);
        ResponseEntity<String> updated = restTemplate.exchange(
                "/api/v1/policies/" + policyId,
                HttpMethod.PUT,
                new HttpEntity<>(update, jsonHeaders("ADMIN", GOV_TENANT_ID, GOV_REGION_ID)),
                String.class);
        assertThat(updated.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode second = JSON.readTree(updated.getBody());
        assertThat(second.get("version").asInt()).isEqualTo(2);
        assertThat(second.get("priority").asInt()).isEqualTo(15);
        assertThat(second.get("rolloutMode").asString()).isEqualTo("CANARY");
        assertThat(second.get("canaryPercent").asInt()).isEqualTo(30);

        ResponseEntity<String> versions = restTemplate.exchange(
                "/api/v1/policies/" + policyId + "/versions",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", GOV_TENANT_ID, GOV_REGION_ID)),
                String.class);
        assertThat(versions.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode versionList = JSON.readTree(versions.getBody());
        assertThat(versionList.size()).isEqualTo(2);
        assertThat(versionList.get(0).get("version").asInt()).isEqualTo(2);
        assertThat(versionList.get(1).get("version").asInt()).isEqualTo(1);
        assertThat(versionList.get(1).get("priority").asInt()).isEqualTo(30);

        ResponseEntity<String> rolledBack = restTemplate.exchange(
                "/api/v1/policies/" + policyId + "/rollback",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("version", 1, "note", "restore-canary"), jsonHeaders("ADMIN", GOV_TENANT_ID, GOV_REGION_ID)),
                String.class);
        assertThat(rolledBack.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode third = JSON.readTree(rolledBack.getBody());
        assertThat(third.get("version").asInt()).isEqualTo(3);
        assertThat(third.get("priority").asInt()).isEqualTo(30);
        assertThat(third.get("rolloutMode").asString()).isEqualTo("CANARY");
        assertThat(third.get("canaryPercent").asInt()).isEqualTo(30);

        ResponseEntity<ApiError> rollbackDenied = restTemplate.exchange(
                "/api/v1/policies/" + policyId + "/rollback",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("version", 1), jsonHeaders("OPERATOR", GOV_TENANT_ID, GOV_REGION_ID)),
                ApiError.class);
        assertThat(rollbackDenied.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        // 对账：未上报前实际版本为空，数据面 ACK 后一致。
        ResponseEntity<String> diffBefore = restTemplate.exchange(
                "/api/v1/policies:diff",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", GOV_TENANT_ID, GOV_REGION_ID)),
                String.class);
        assertThat(diffBefore.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode before = JSON.readTree(diffBefore.getBody());
        assertThat(before.size()).isEqualTo(1);
        assertThat(before.get(0).get("desiredVersion").asInt()).isEqualTo(3);
        assertThat(before.get(0).get("actualVersion").isNull()).isTrue();
        assertThat(before.get(0).get("inSync").asBoolean()).isFalse();

        Map<String, Object> ackBody = Map.of("items", List.of(Map.of(
                "policyId", policyId, "deviceGroup", "*", "version", 3)));
        ResponseEntity<String> ack = restTemplate.exchange(
                "/api/v1/policies:ack",
                HttpMethod.POST,
                new HttpEntity<>(ackBody, jsonHeaders("ADMIN", GOV_TENANT_ID, GOV_REGION_ID)),
                String.class);
        assertThat(ack.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(ack.getBody()).get("accepted").asInt()).isEqualTo(1);

        ResponseEntity<String> diffAfter = restTemplate.exchange(
                "/api/v1/policies:diff",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", GOV_TENANT_ID, GOV_REGION_ID)),
                String.class);
        JsonNode after = JSON.readTree(diffAfter.getBody());
        assertThat(after.get(0).get("actualVersion").asInt()).isEqualTo(3);
        assertThat(after.get(0).get("inSync").asBoolean()).isTrue();

        ResponseEntity<ApiError> crossRegionAck = restTemplate.exchange(
                "/api/v1/policies:ack",
                HttpMethod.POST,
                new HttpEntity<>(ackBody, jsonHeaders("ADMIN", GOV_TENANT_ID, GOV_OTHER_REGION_ID)),
                ApiError.class);
        assertThat(crossRegionAck.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);

        // 发布模式校验：CANARY/INCREMENTAL 必须有比例；SCHEDULED 必须绑定生效起点。
        for (Map<String, Object> body : List.of(
                invalidRollout(create, "CANARY", null, null),
                invalidRollout(create, "FULL", 20, null),
                invalidRollout(create, "BOGUS", null, null),
                invalidRollout(create, "SCHEDULED", null, List.of(Map.of("deviceGroup", "*"))))) {
            ResponseEntity<ApiError> rejected = restTemplate.exchange(
                    "/api/v1/policies",
                    HttpMethod.POST,
                    new HttpEntity<>(body, jsonHeaders("ADMIN", GOV_TENANT_ID, GOV_REGION_ID)),
                    ApiError.class);
            assertThat(rejected.getStatusCode().value()).as("body=%s", body).isEqualTo(422);
            assertThat(rejected.getBody().code()).isEqualTo("VAL_422");
        }
        Map<String, Object> scheduled = invalidRollout(
                create, "SCHEDULED", null,
                List.of(Map.of("deviceGroup", "*", "effectiveFrom", "2026-12-24T00:00:00Z")));
        ResponseEntity<String> scheduledCreated = restTemplate.exchange(
                "/api/v1/policies",
                HttpMethod.POST,
                new HttpEntity<>(scheduled, jsonHeaders("ADMIN", GOV_TENANT_ID, GOV_REGION_ID)),
                String.class);
        assertThat(scheduledCreated.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        assertThat(JSON.readTree(scheduledCreated.getBody()).get("rolloutMode").asString())
                .isEqualTo("SCHEDULED");

        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("policy.rollback");
            assertThat(event.resource()).isEqualTo("policy:" + policyId);
            assertThat(event.reason()).contains("version=1");
            assertThat(event.sessionId()).startsWith("sess-policy-");
            assertThat(event.changedFields()).contains("priority", "version");
        });
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("policy.ack");
            assertThat(event.afterState()).isEqualTo("items=1");
            assertThat(event.changedFields()).containsExactly("items");
        });
    }

    private static Map<String, Object> invalidRollout(
            Map<String, Object> base,
            String rolloutMode,
            Integer canaryPercent,
            List<Map<String, Object>> bindings) {
        Map<String, Object> body = new LinkedHashMap<>(base);
        body.put("rolloutMode", rolloutMode);
        if (canaryPercent == null) {
            body.remove("canaryPercent");
        } else {
            body.put("canaryPercent", canaryPercent);
        }
        if (bindings == null) {
            body.remove("bindings");
        } else {
            body.put("bindings", bindings);
        }
        return body;
    }

    @Test
    void nonAdminInvalidAndCrossRegionRequestsAreRejected() {
        Map<String, Object> valid = new LinkedHashMap<>();
        valid.put("name", "viewer-denied");
        valid.put("priority", 10);
        valid.put("actionType", "INHERIT");
        ResponseEntity<ApiError> denied = restTemplate.exchange(
                "/api/v1/policies",
                HttpMethod.POST,
                new HttpEntity<>(valid, jsonHeaders("OPERATOR", TENANT_ID, REGION_ID)),
                ApiError.class);
        assertThat(denied.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(denied.getBody().code()).isEqualTo("AUTHZ_403");

        ResponseEntity<String> created = restTemplate.exchange(
                "/api/v1/policies",
                HttpMethod.POST,
                new HttpEntity<>(valid, jsonHeaders("ADMIN", TENANT_ID, REGION_ID)),
                String.class);
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        String policyId = JSON.readTree(created.getBody()).get("policyId").asString();

        Map<String, Object> crossRegionBinding = new LinkedHashMap<>();
        crossRegionBinding.put("regionId", OTHER_REGION_ID.toString());
        crossRegionBinding.put("deviceGroup", "office");
        ResponseEntity<ApiError> crossRegion = restTemplate.exchange(
                "/api/v1/policies/" + policyId + "/bindings",
                HttpMethod.POST,
                new HttpEntity<>(crossRegionBinding, jsonHeaders("ADMIN", TENANT_ID, REGION_ID)),
                ApiError.class);
        assertThat(crossRegion.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(crossRegion.getBody().code()).isEqualTo("AUTHZ_403");

        List<Map<String, Object>> invalidBodies = List.of(
                invalid("", 10, "INHERIT", "", null, null, null),
                invalid("bad-priority", 0, "INHERIT", "", null, null, null),
                invalid("bad-action", 10, "DROP", "", null, null, null),
                invalid("allow-target", 10, "ALLOW", "device", null, null, null),
                invalid("allow-approval", 10, "ALLOW", "", true, null, null),
                invalid("bad-rule", 10, "INHERIT", "", null, List.of("bad rule"), null),
                invalid("bad-risk", 10, "INHERIT", "", null, null, List.of("SEVERE")),
                invalid("bad-group", 10, "INHERIT", "", null, null, null,
                        List.of(Map.of("deviceGroup", "bad group"))));
        for (Map<String, Object> body : invalidBodies) {
            ResponseEntity<ApiError> invalid = restTemplate.exchange(
                    "/api/v1/policies",
                    HttpMethod.POST,
                    new HttpEntity<>(body, jsonHeaders("ADMIN", TENANT_ID, REGION_ID)),
                    ApiError.class);
            assertThat(invalid.getStatusCode().value()).as("body=%s", body).isEqualTo(422);
            assertThat(invalid.getBody().code()).isEqualTo("VAL_422");
        }

        ResponseEntity<ApiError> malformedId = restTemplate.exchange(
                "/api/v1/policies/not-a-uuid",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", TENANT_ID, REGION_ID)),
                ApiError.class);
        assertThat(malformedId.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<ApiError> missing = restTemplate.exchange(
                "/api/v1/policies/" + UUID.randomUUID(),
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", TENANT_ID, REGION_ID)),
                ApiError.class);
        assertThat(missing.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        ResponseEntity<ApiError> invalidStatus = restTemplate.exchange(
                "/api/v1/policies?status=UNKNOWN",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", TENANT_ID, REGION_ID)),
                ApiError.class);
        assertThat(invalidStatus.getStatusCode().value()).isEqualTo(422);
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.decision()).isEqualTo("DENY");
            assertThat(event.action()).isEqualTo("access");
        });
    }

    private static Map<String, Object> invalid(
            String name,
            int priority,
            String actionType,
            String actionTarget,
            Boolean requireApproval,
            List<String> ruleIds,
            List<String> riskLevels) {
        return invalid(name, priority, actionType, actionTarget, requireApproval, ruleIds, riskLevels, null);
    }

    private static Map<String, Object> invalid(
            String name,
            int priority,
            String actionType,
            String actionTarget,
            Boolean requireApproval,
            List<String> ruleIds,
            List<String> riskLevels,
            List<Map<String, Object>> bindings) {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("name", name);
        body.put("priority", priority);
        body.put("actionType", actionType);
        body.put("actionTarget", actionTarget);
        if (requireApproval != null) {
            body.put("requireApproval", requireApproval);
        }
        if (ruleIds != null) {
            body.put("matchRuleIds", ruleIds);
        }
        if (riskLevels != null) {
            body.put("matchRiskLevels", riskLevels);
        }
        if (bindings != null) {
            body.put("bindings", bindings);
        }
        return body;
    }

    private static HttpHeaders headers(String roles, UUID tenantId, UUID regionId) {
        HttpHeaders headers = new HttpHeaders();
        headers.set("X-Tenant-Id", tenantId.toString());
        headers.set("X-Region-Id", regionId.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        long sequence = SEQ.incrementAndGet();
        headers.set("X-Request-Id", "req-policy-" + sequence);
        headers.set("X-Session-Id", "sess-policy-" + sequence);
        headers.set("Idempotency-Key", "policy-test-" + sequence);
        return headers;
    }

    private static HttpHeaders jsonHeaders(String roles, UUID tenantId, UUID regionId) {
        HttpHeaders headers = headers(roles, tenantId, regionId);
        headers.setContentType(MediaType.APPLICATION_JSON);
        return headers;
    }
}
