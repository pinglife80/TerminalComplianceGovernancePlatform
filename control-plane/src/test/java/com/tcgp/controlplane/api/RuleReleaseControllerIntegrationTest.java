package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.rule.RuleRegressionService.ExpectedOutcome;
import com.tcgp.controlplane.rule.RuleRegressionService.RegressionSample;
import com.tcgp.controlplane.rule.RuleReleaseService;
import com.tcgp.controlplane.rule.RuleReleaseService.DesiredState;
import com.tcgp.controlplane.rule.RuleReleaseService.ReleaseDiff;
import com.tcgp.controlplane.rule.RuleReleaseService.RuleRelease;
import com.tcgp.controlplane.rule.RuleReleaseStatus;
import com.tcgp.controlplane.security.TenantContextFilter;
import java.util.Arrays;
import java.util.List;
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
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ObjectNode;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class RuleReleaseControllerIntegrationTest {

    private static final UUID TENANT_A = UUID.fromString("11111111-1111-1111-1111-111111111111");
    private static final UUID TENANT_B = UUID.fromString("22222222-2222-2222-2222-222222222222");
    private static final UUID REGION_A = UUID.fromString("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa");
    private static final ObjectMapper MAPPER = new ObjectMapper();

    @Autowired
    private TestRestTemplate restTemplate;

    @Autowired
    private InMemoryAuditSink auditSink;

    @Autowired
    private RuleReleaseService releaseService;

    @BeforeEach
    void clearAudit() {
        auditSink.clear();
    }

    @Test
    void publishCreatesImmutableVersionAndDesiredState() {
        RuleRelease release = publish(rule("R-REL-101", "BLOCK", "规则发布一", true), "AP-101", "ADMIN");

        assertThat(release.status()).isEqualTo(RuleReleaseStatus.DISTRIBUTING);
        assertThat(release.ruleVersion()).isEqualTo(1);
        assertThat(release.desiredVersion()).isPositive();
        assertThat(release.checksum()).isNotBlank();

        DesiredState state = desiredState("ADMIN");
        assertThat(state.releases())
                .anySatisfy(item -> {
                    assertThat(item.ruleId()).isEqualTo("R-REL-101");
                    assertThat(item.ruleVersion()).isEqualTo(1);
                    assertThat(item.desiredVersion()).isEqualTo(release.desiredVersion());
                });
    }

    @Test
    void repeatedPublishOfSameContentIsIdempotent() {
        RuleRelease first = publish(rule("R-REL-102", "BLOCK", "幂等发布", true), "AP-102", "ADMIN");
        RuleRelease second = publish(rule("R-REL-102", "BLOCK", "幂等发布", true), "AP-103", "ADMIN");

        assertThat(second.releaseId()).isEqualTo(first.releaseId());
        assertThat(second.ruleVersion()).isEqualTo(first.ruleVersion());
        assertThat(second.desiredVersion()).isEqualTo(first.desiredVersion());
        assertThat(releaseService.history(TENANT_A, REGION_A, "R-REL-102")).hasSize(1);
    }

    @Test
    void differentRequestsThenOriginalKeyReplaysFirstResponse() {
        String bodyA = publishBody(rule("R-IDM-201", "ALLOW", "幂等请求 A", false), null);
        String bodyB = publishBody(rule("R-IDM-202", "ALLOW", "幂等请求 B", false), null);
        HttpHeaders headersA = headers("ADMIN");
        headersA.set("Idempotency-Key", "release-idem-A");
        HttpHeaders headersB = headers("ADMIN");
        headersB.set("Idempotency-Key", "release-idem-B");

        ResponseEntity<String> first = restTemplate.exchange(
                "/api/v1/rules:release", HttpMethod.POST, new HttpEntity<>(bodyA, headersA), String.class);
        ResponseEntity<String> second = restTemplate.exchange(
                "/api/v1/rules:release", HttpMethod.POST, new HttpEntity<>(bodyB, headersB), String.class);
        ResponseEntity<String> replayed = restTemplate.exchange(
                "/api/v1/rules:release", HttpMethod.POST, new HttpEntity<>(bodyA, headersA), String.class);

        assertThat(first.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(second.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(replayed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(replayed.getBody()).isEqualTo(first.getBody());
        assertThat(replayed.getHeaders().getFirst("Idempotency-Replayed")).isEqualTo("true");
        assertThat(releaseService.history(TENANT_A, REGION_A, "R-IDM-201")).hasSize(1);
        assertThat(releaseService.history(TENANT_A, REGION_A, "R-IDM-202")).hasSize(1);
    }

    @Test
    void blockingRuleWithoutApprovalStaysValidatedAndIsNotDesired() {
        RuleRelease pending = publish(rule("R-REL-103", "BLOCK", "待审批规则", true), null, "ADMIN");

        assertThat(pending.status()).isEqualTo(RuleReleaseStatus.VALIDATED);
        assertThat(pending.requiresApproval()).isTrue();
        assertThat(pending.submittedBy()).isEqualTo("rule-publisher");
        assertThat(desiredState("ADMIN").releases())
                .noneMatch(item -> item.ruleId().equals("R-REL-103"));

        RuleRelease approved = approve(pending.releaseId());
        assertThat(approved.status()).isEqualTo(RuleReleaseStatus.DISTRIBUTING);
        assertThat(desiredState("ADMIN").releases())
                .anyMatch(item -> item.ruleId().equals("R-REL-103"));
        assertThat(auditSink.events())
                .anyMatch(event -> "rule.release.approve".equals(event.action())
                        && "APPROVE".equals(event.decision()));
    }

    @Test
    void selfApprovalOfPendingReleaseIsRejectedWithValidationError() {
        HttpHeaders publisherHeaders = headers("ADMIN", "self-publisher");
        ResponseEntity<RuleRelease> published = restTemplate.exchange(
                "/api/v1/rules:release",
                HttpMethod.POST,
                new HttpEntity<>(
                        publishBody(rule("R-REL-107", "BLOCK", "自审拒绝规则", true), null),
                        publisherHeaders),
                RuleRelease.class);
        assertThat(published.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(published.getBody()).isNotNull();
        assertThat(published.getBody().status()).isEqualTo(RuleReleaseStatus.VALIDATED);

        ObjectNode approve = MAPPER.createObjectNode();
        approve.put("releaseId", published.getBody().releaseId().toString());
        HttpHeaders sameUserHeaders = headers("ADMIN", "self-publisher");
        ResponseEntity<String> rejected = restTemplate.exchange(
                "/api/v1/rules:approve",
                HttpMethod.POST,
                new HttpEntity<>(approve, sameUserHeaders),
                String.class);
        assertThat(rejected.getStatusCode()).isEqualTo(HttpStatus.UNPROCESSABLE_CONTENT);
        assertThat(rejected.getBody()).contains("SELF_APPROVAL_FORBIDDEN");
        assertThat(releaseService.history(TENANT_A, REGION_A, "R-REL-107"))
                .singleElement()
                .satisfies(release -> assertThat(release.status()).isEqualTo(RuleReleaseStatus.VALIDATED));

        ResponseEntity<String> resubmit = restTemplate.exchange(
                "/api/v1/rules:release",
                HttpMethod.POST,
                new HttpEntity<>(
                        publishBody(rule("R-REL-107", "BLOCK", "自审拒绝规则", true), "AP-SELF"),
                        sameUserHeaders),
                String.class);
        assertThat(resubmit.getStatusCode()).isEqualTo(HttpStatus.UNPROCESSABLE_CONTENT);
        assertThat(resubmit.getBody()).contains("SELF_APPROVAL_FORBIDDEN");
    }

    @Test
    void approvalLedgerEndpointRecordsCommentAndIsolatesScope() {
        // Task 29 / Issue #387：GET approvals 返回独立审批记录，跨租户/区域隔离。
        RuleRelease pending = publish(rule("R-REL-109", "BLOCK", "审批记录规则", true), null, "ADMIN");
        assertThat(pending.status()).isEqualTo(RuleReleaseStatus.VALIDATED);
        assertThat(approvals(pending.releaseId(), headers("VIEWER"))).isEmpty();

        ObjectNode tooLong = MAPPER.createObjectNode();
        tooLong.put("releaseId", pending.releaseId().toString());
        tooLong.put("comment", "x".repeat(501));
        ResponseEntity<String> rejected = restTemplate.exchange(
                "/api/v1/rules:approve",
                HttpMethod.POST,
                new HttpEntity<>(tooLong, headers("ADMIN", "rule-approver")),
                String.class);
        assertThat(rejected.getStatusCode()).isEqualTo(HttpStatus.UNPROCESSABLE_CONTENT);
        assertThat(rejected.getBody()).contains("COMMENT_TOO_LONG");
        assertThat(approvals(pending.releaseId(), headers("VIEWER"))).isEmpty();

        RuleRelease approved = approve(pending.releaseId(), " 已复核影响面与回滚方案 ");
        assertThat(approved.status()).isEqualTo(RuleReleaseStatus.DISTRIBUTING);

        RuleReleaseService.ApprovalRecord[] records = approvals(pending.releaseId(), headers("VIEWER"));
        assertThat(records).singleElement().satisfies(record -> {
            assertThat(record.releaseId()).isEqualTo(pending.releaseId());
            assertThat(record.ruleId()).isEqualTo("R-REL-109");
            assertThat(record.tenantId()).isEqualTo(TENANT_A);
            assertThat(record.regionId()).isEqualTo(REGION_A);
            assertThat(record.decision()).isEqualTo("APPROVED");
            assertThat(record.approver()).isEqualTo("rule-approver");
            assertThat(record.approvalId()).isNull();
            assertThat(record.comment()).isEqualTo("已复核影响面与回滚方案");
            assertThat(record.decidedAt()).isNotNull();
        });

        HttpHeaders otherTenant = headers("VIEWER");
        otherTenant.set(TenantContextFilter.HEADER_TENANT, TENANT_B.toString());
        ResponseEntity<String> isolated = restTemplate.exchange(
                "/api/v1/rules:releases/" + pending.releaseId() + "/approvals",
                HttpMethod.GET,
                new HttpEntity<>(null, otherTenant),
                String.class);
        assertThat(isolated.getStatusCode()).isEqualTo(HttpStatus.UNPROCESSABLE_CONTENT);
        assertThat(isolated.getBody()).contains("RELEASE_NOT_FOUND");

        ResponseEntity<String> missing = restTemplate.exchange(
                "/api/v1/rules:releases/" + UUID.randomUUID() + "/approvals",
                HttpMethod.GET,
                new HttpEntity<>(null, headers("VIEWER")),
                String.class);
        assertThat(missing.getStatusCode()).isEqualTo(HttpStatus.UNPROCESSABLE_CONTENT);
        assertThat(missing.getBody()).contains("RELEASE_NOT_FOUND");
    }

    @Test
    void ackMarksActiveAndDiffReportsInSync() {
        RuleRelease release = publish(rule("R-REL-104", "ALLOW", "放行规则", false), null, "ADMIN");
        assertThat(release.status()).isEqualTo(RuleReleaseStatus.DISTRIBUTING);

        RuleRelease acked = ack("R-REL-104", release.desiredVersion(), release.ruleVersion());

        assertThat(acked.status()).isEqualTo(RuleReleaseStatus.ACTIVE);
        assertThat(diff("ADMIN"))
                .filteredOn(item -> item.ruleId().equals("R-REL-104"))
                .singleElement()
                .satisfies(item -> {
                    assertThat(item.actualVersion()).isEqualTo(1);
                    assertThat(item.inSync()).isTrue();
                });
    }

    @Test
    void staleActualVersionShowsOutOfSync() {
        RuleRelease release = publish(rule("R-REL-105", "ALLOW", "差异规则", false), null, "ADMIN");

        ack("R-REL-105", release.desiredVersion(), 0);

        assertThat(diff("ADMIN"))
                .filteredOn(item -> item.ruleId().equals("R-REL-105"))
                .singleElement()
                .satisfies(item -> {
                    assertThat(item.desiredRuleVersion()).isEqualTo(1);
                    assertThat(item.actualVersion()).isZero();
                    assertThat(item.inSync()).isFalse();
                });
    }

    @Test
    void metricsExposeReconciliationDiff() {
        publish(rule("R-MET-108", "ALLOW", "指标规则", false), null, "ADMIN");

        ResponseEntity<MetricsController.MetricsResponse> response = restTemplate.exchange(
                "/api/v1/metrics",
                HttpMethod.GET,
                new HttpEntity<>(null, headers("VIEWER")),
                MetricsController.MetricsResponse.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().tenantId()).isEqualTo(TENANT_A);
        assertThat(response.getBody().regionId()).isEqualTo(REGION_A);
        assertThat(response.getBody().rulesTotal()).isPositive();
        assertThat(response.getBody().reconciliationDiff()).isPositive();
    }

    @Test
    void rollbackRestoresPreviousVersionAndWritesAudit() {
        RuleRelease first = publish(rule("R-REL-106", "BLOCK", "回滚规则一", true), "AP-201", "ADMIN");
        RuleRelease second = publish(rule("R-REL-106", "BLOCK", "回滚规则二", true), "AP-202", "ADMIN");
        assertThat(second.ruleVersion()).isEqualTo(first.ruleVersion() + 1);

        RuleRelease failed = ack("R-REL-106", second.desiredVersion(), second.ruleVersion(), "FAILED");
        assertThat(failed.status()).isEqualTo(RuleReleaseStatus.FAILED);
        assertThat(diff("ADMIN"))
                .filteredOn(item -> item.ruleId().equals("R-REL-106"))
                .singleElement()
                .satisfies(item -> assertThat(item.status()).isEqualTo(RuleReleaseStatus.FAILED));

        ResponseEntity<RuleRelease> response = restTemplate.exchange(
                "/api/v1/rules:rollback",
                HttpMethod.POST,
                new HttpEntity<>(rollbackBody("R-REL-106"), headers("ADMIN")),
                RuleRelease.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        RuleRelease rolledBack = response.getBody();
        assertThat(rolledBack).isNotNull();
        assertThat(rolledBack.ruleVersion()).isEqualTo(first.ruleVersion());
        assertThat(rolledBack.status()).isEqualTo(RuleReleaseStatus.DISTRIBUTING);
        assertThat(rolledBack.desiredVersion()).isGreaterThan(second.desiredVersion());

        List<RuleRelease> history = releaseService.history(TENANT_A, REGION_A, "R-REL-106");
        assertThat(history).anySatisfy(item -> {
            assertThat(item.ruleVersion()).isEqualTo(second.ruleVersion());
            assertThat(item.status()).isEqualTo(RuleReleaseStatus.ROLLED_BACK);
        });
        assertThat(auditSink.events())
                .anyMatch(event -> "rule.release.rollback".equals(event.action())
                        && "ROLLBACK".equals(event.decision()));
    }

    @Test
    void disableRuleUnloadsDesiredAndKeepsAuditAndRollback() {
        // FR-DET-02：显式停用后期望状态保留 DISABLED 通知区域卸载，ACK 不重新激活并可回滚历史版本。
        RuleRelease first = publish(rule("R-DIS-901", "ALLOW", "停用规则一", false), null, "ADMIN");
        RuleRelease second = publish(rule("R-DIS-901", "ALLOW", "停用规则二", false), null, "ADMIN");
        RuleRelease active = ack("R-DIS-901", second.desiredVersion(), second.ruleVersion());
        assertThat(active.status()).isEqualTo(RuleReleaseStatus.ACTIVE);

        ResponseEntity<RuleRelease> response = restTemplate.exchange(
                "/api/v1/rules:disable",
                HttpMethod.POST,
                new HttpEntity<>(disableBody("R-DIS-901"), headers("ADMIN")),
                RuleRelease.class);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        RuleRelease disabled = response.getBody();
        assertThat(disabled).isNotNull();
        assertThat(disabled.status()).isEqualTo(RuleReleaseStatus.DISABLED);
        assertThat(auditSink.events())
                .anyMatch(event -> "rule.release.disable".equals(event.action())
                        && "DISABLE".equals(event.decision()));
        assertThat(desiredState("ADMIN").releases())
                .filteredOn(item -> item.ruleId().equals("R-DIS-901"))
                .singleElement()
                .satisfies(item -> assertThat(item.status()).isEqualTo(RuleReleaseStatus.DISABLED));

        // 重复停用幂等。
        ResponseEntity<RuleRelease> repeated = restTemplate.exchange(
                "/api/v1/rules:disable",
                HttpMethod.POST,
                new HttpEntity<>(disableBody("R-DIS-901"), headers("ADMIN")),
                RuleRelease.class);
        assertThat(repeated.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(repeated.getBody()).isNotNull();
        assertThat(repeated.getBody().status()).isEqualTo(RuleReleaseStatus.DISABLED);
        assertThat(repeated.getBody().desiredVersion()).isEqualTo(disabled.desiredVersion());

        // 区域卸载成功 ACK 不重新激活停用规则。
        RuleRelease afterAck = ack("R-DIS-901", disabled.desiredVersion(), 0, "DISABLED");
        assertThat(afterAck.status()).isEqualTo(RuleReleaseStatus.DISABLED);

        // 停用后仍可回滚到历史版本并重新进入期望状态。
        ResponseEntity<RuleRelease> rollback = restTemplate.exchange(
                "/api/v1/rules:rollback",
                HttpMethod.POST,
                new HttpEntity<>(rollbackBody("R-DIS-901"), headers("ADMIN")),
                RuleRelease.class);
        assertThat(rollback.getStatusCode()).isEqualTo(HttpStatus.OK);
        RuleRelease restored = rollback.getBody();
        assertThat(restored).isNotNull();
        assertThat(restored.status()).isEqualTo(RuleReleaseStatus.DISTRIBUTING);
        assertThat(restored.ruleVersion()).isEqualTo(first.ruleVersion());
        assertThat(restored.ruleVersion()).isLessThan(second.ruleVersion());
    }

    @Test
    void viewerCannotDisable() {
        publish(rule("R-DIS-902", "ALLOW", "停用越权规则", false), null, "ADMIN");
        ResponseEntity<ApiError> response = restTemplate.exchange(
                "/api/v1/rules:disable",
                HttpMethod.POST,
                new HttpEntity<>(disableBody("R-DIS-902"), headers("VIEWER")),
                ApiError.class);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
    }

    @Test
    void viewerCannotPublish() {
        ResponseEntity<ApiError> response = restTemplate.exchange(
                "/api/v1/rules:release",
                HttpMethod.POST,
                new HttpEntity<>(publishBody(rule("R-REL-107", "ALLOW", "越权规则", false), null),
                        headers("VIEWER")),
                ApiError.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("AUTHZ_403");
    }

    private ObjectNode disableBody(String ruleId) {
        ObjectNode body = MAPPER.createObjectNode();
        body.put("ruleId", ruleId);
        return body;
    }

    private RuleRelease publish(String ruleJson, String approvalId, String roles) {
        ResponseEntity<RuleRelease> response = restTemplate.exchange(
                "/api/v1/rules:release",
                HttpMethod.POST,
                new HttpEntity<>(publishBody(ruleJson, approvalId), headers(roles)),
                RuleRelease.class);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).isNotNull();
        return response.getBody();
    }

    private RuleRelease approve(UUID releaseId) {
        return approve(releaseId, null);
    }

    private RuleRelease approve(UUID releaseId, String comment) {
        ObjectNode body = MAPPER.createObjectNode();
        body.put("releaseId", releaseId.toString());
        if (comment != null) {
            body.put("comment", comment);
        }
        ResponseEntity<RuleRelease> response = restTemplate.exchange(
                "/api/v1/rules:approve",
                HttpMethod.POST,
                new HttpEntity<>(body, headers("ADMIN", "rule-approver")),
                RuleRelease.class);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).isNotNull();
        return response.getBody();
    }

    private RuleReleaseService.ApprovalRecord[] approvals(UUID releaseId, HttpHeaders headers) {
        ResponseEntity<RuleReleaseService.ApprovalRecord[]> response = restTemplate.exchange(
                "/api/v1/rules:releases/" + releaseId + "/approvals",
                HttpMethod.GET,
                new HttpEntity<>(null, headers),
                RuleReleaseService.ApprovalRecord[].class);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).isNotNull();
        return response.getBody();
    }

    private RuleRelease ack(String ruleId, long desiredVersion, int actualVersion) {
        return ack(ruleId, desiredVersion, actualVersion, null);
    }

    private RuleRelease ack(
            String ruleId, long desiredVersion, int actualVersion, String outcome) {
        ObjectNode body = MAPPER.createObjectNode();
        body.put("ruleId", ruleId);
        body.put("desiredVersion", desiredVersion);
        body.put("actualVersion", actualVersion);
        String checksum = releaseService.history(TENANT_A, REGION_A, ruleId).stream()
                .filter(release -> release.desiredVersion() == desiredVersion)
                .findFirst()
                .orElseThrow()
                .checksum();
        body.put("checksum", checksum);
        if (outcome != null) {
            body.put("outcome", outcome);
        }
        ResponseEntity<RuleRelease> response = restTemplate.exchange(
                "/api/v1/rules:ack",
                HttpMethod.POST,
                new HttpEntity<>(body, headers("ADMIN")),
                RuleRelease.class);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).isNotNull();
        return response.getBody();
    }

    private DesiredState desiredState(String roles) {
        ResponseEntity<DesiredState> response = restTemplate.exchange(
                "/api/v1/rules:desired-state",
                HttpMethod.GET,
                new HttpEntity<>(null, headers(roles)),
                DesiredState.class);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).isNotNull();
        return response.getBody();
    }

    private List<ReleaseDiff> diff(String roles) {
        ResponseEntity<ReleaseDiff[]> response = restTemplate.exchange(
                "/api/v1/rules:diff",
                HttpMethod.GET,
                new HttpEntity<>(null, headers(roles)),
                ReleaseDiff[].class);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).isNotNull();
        return Arrays.asList(response.getBody());
    }

    private static String publishBody(String ruleJson, String approvalId) {
        ObjectNode body = MAPPER.createObjectNode();
        var rule = MAPPER.readTree(ruleJson);
        body.set("rule", rule);
        body.set("samples", MAPPER.valueToTree(passingSamples(
                rule.get("risk").asText(), rule.get("action").get("type").asText())));
        if (approvalId != null) {
            body.put("approvalId", approvalId);
        }
        return MAPPER.writeValueAsString(body);
    }

    private static List<RegressionSample> passingSamples(String risk, String action) {
        return List.of(
                sample("命中", "{ \"device\": { \"type\": \"storage\", \"authorized\": false } }",
                        "FAIL", risk, action),
                sample("不命中", "{ \"device\": { \"type\": \"printer\", \"authorized\": false } }",
                        "PASS", risk, "NONE"),
                sample("边界", "{ \"device\": {} }", "UNKNOWN", risk, "NONE"));
    }

    private static RegressionSample sample(
            String name, String eventJson, String verdict, String risk, String action) {
        return new RegressionSample(
                name, MAPPER.readTree(eventJson), List.of(), new ExpectedOutcome(verdict, risk, action));
    }

    private static String rollbackBody(String ruleId) {
        ObjectNode body = MAPPER.createObjectNode();
        body.put("ruleId", ruleId);
        return MAPPER.writeValueAsString(body);
    }

    private static String rule(String id, String action, String name, boolean requireApproval) {
        String risk = "ALLOW".equals(action) ? "LOW" : "HIGH";
        return """
                {
                  "id": "%s",
                  "name": "%s",
                  "version": 1,
                  "dslVersion": 1,
                  "scope": { "tenant": "*", "region": "*", "deviceGroup": "office" },
                  "when": { "all": [
                    { "field": "device.type", "op": "eq", "value": "storage" },
                    { "field": "device.authorized", "op": "eq", "value": false }
                  ] },
                  "risk": "%s",
                  "action": { "type": "%s", "target": "device", "requireApproval": %s },
                  "window": {
                    "cooldown": "10m",
                    "effective": { "from": "2026-01-01T00:00:00Z", "to": "2027-12-31T23:59:59Z" }
                  }
                }
                """.formatted(id, name, risk, action, requireApproval);
    }

    private static HttpHeaders headers(String roles) {
        return headers(roles, "rule-publisher");
    }

    private static HttpHeaders headers(String roles, String userId) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set(TenantContextFilter.HEADER_TENANT, TENANT_A.toString());
        headers.set(TenantContextFilter.HEADER_REGION, REGION_A.toString());
        headers.set(TenantContextFilter.HEADER_USER, userId);
        headers.set("Idempotency-Key", UUID.randomUUID().toString());
        if (roles != null) {
            headers.set(TenantContextFilter.HEADER_ROLES, roles);
        }
        return headers;
    }
}
