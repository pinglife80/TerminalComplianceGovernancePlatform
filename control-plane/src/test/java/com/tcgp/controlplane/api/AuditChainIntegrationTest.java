package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.AuditChainVerifier.VerificationReport;
import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditHashChain;
import com.tcgp.controlplane.audit.AuditQueryResult;
import com.tcgp.controlplane.audit.AuditRecord;
import com.tcgp.controlplane.audit.InMemoryAuditAlertSink;
import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.rule.RuleRegressionService.ExpectedOutcome;
import com.tcgp.controlplane.rule.RuleRegressionService.RegressionSample;
import com.tcgp.controlplane.rule.RuleReleaseService.RuleRelease;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContextFilter;
import java.time.Instant;
import java.util.List;
import java.util.Set;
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
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ObjectNode;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class AuditChainIntegrationTest {

    private static final UUID TENANT_A = UUID.fromString("11111111-1111-1111-1111-111111111111");
    private static final UUID REGION_A = UUID.fromString("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa");
    private static final ObjectMapper MAPPER = new ObjectMapper();

    @Autowired
    private TestRestTemplate restTemplate;

    @Autowired
    private InMemoryAuditSink auditSink;

    @Autowired
    private InMemoryAuditAlertSink alertSink;

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    @BeforeEach
    void clear() {
        auditSink.clear();
        alertSink.clear();
        when(dataPlaneClient.listAuditRecords(
                        any(), any(), any(), anyInt(), anyInt(), any(), any(), any(), any(), any(), any(), any(), any(), any()))
                .thenReturn(new DataPlaneClient.DataPlanePage<>(List.of(), 1, 200, 0));
        when(dataPlaneClient.verifyAuditChain(any(), any(), any()))
                .thenReturn(new DataPlaneClient.RegionAuditChainVerification(
                        true, "region:" + REGION_A, 0, AuditHashChain.GENESIS_HASH, List.of()));
    }

    @Test
    void auditRecordContainsSnapshotsAndRequestMetadata() {
        publish("R-AUD-201", "审计规则一", "req-audit-1", "tcgb-agent/1.0");

        AuditRecord record = auditSink.records().stream()
                .filter(item -> "rule.release.publish".equals(item.action()))
                .findFirst()
                .orElseThrow();

        assertThat(record.tenantId()).isEqualTo(TENANT_A);
        assertThat(record.regionId()).isEqualTo(REGION_A);
        assertThat(record.chainScope()).isEqualTo("region:" + REGION_A);
        assertThat(record.seqNo()).isEqualTo(1);
        assertThat(record.actor()).isEqualTo("dev-user");
        assertThat(record.resource()).isEqualTo("rule:R-AUD-201");
        assertThat(record.beforeState()).isEqualTo("absent");
        assertThat(record.afterState()).contains("status=DISTRIBUTING");
        assertThat(record.decision()).isEqualTo("PUBLISH");
        assertThat(record.requestId()).isEqualTo("req-audit-1");
        assertThat(record.userAgent()).isEqualTo("tcgb-agent/1.0");
        assertThat(record.prevHash()).isEqualTo(AuditHashChain.GENESIS_HASH);
        assertThat(record.hash()).hasSize(64);
    }

    @Test
    void chainIsContinuousAndVerificationPasses() {
        publish("R-AUD-202", "审计规则二", "req-audit-2", "tcgb-agent/1.0");
        publish("R-AUD-203", "审计规则三", "req-audit-3", "tcgb-agent/1.0");

        List<AuditRecord> chain = auditSink.records(TENANT_A, REGION_A);
        assertThat(chain).hasSize(2);
        assertThat(chain.get(0).seqNo()).isEqualTo(1);
        assertThat(chain.get(0).prevHash()).isEqualTo(AuditHashChain.GENESIS_HASH);
        assertThat(chain.get(1).seqNo()).isEqualTo(2);
        assertThat(chain.get(1).prevHash()).isEqualTo(chain.get(0).hash());

        ResponseEntity<VerificationReport> response = restTemplate.exchange(
                "/api/v1/audit:verify",
                HttpMethod.GET,
                new HttpEntity<>(null, headers("VIEWER", "req-verify", "tcgb-agent/1.0")),
                VerificationReport.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().valid()).isTrue();
        assertThat(response.getBody().chains()).anySatisfy(status -> {
            assertThat(status.source()).isEqualTo("control-plane");
            assertThat(status.chainScope()).isEqualTo("region:" + REGION_A);
            assertThat(status.length()).isEqualTo(2);
            assertThat(status.rootHash()).isEqualTo(chain.get(1).hash());
        });
        assertThat(response.getBody().chains()).anySatisfy(status -> {
            assertThat(status.source()).isEqualTo("data-plane");
            assertThat(status.chainScope()).isEqualTo("region:" + REGION_A);
            assertThat(status.length()).isZero();
        });
        assertThat(alertSink.alerts()).isEmpty();
    }

    @Test
    void combinedFiltersNarrowResultsAndQueryIsAudited() {
        auditSink.record(event(
                "alice", "rule.release.publish", "rule:R-X", "first",
                Instant.parse("2026-01-01T01:00:00Z")));
        auditSink.record(event(
                "alice", "rule.release.ack", "rule:R-Y", "second",
                Instant.parse("2026-01-01T02:00:00Z")));
        auditSink.record(event(
                "bob", "rule.release.publish", "rule:R-X", "third",
                Instant.parse("2026-01-01T03:00:00Z")));

        String url = "/api/v1/audit?actor=alice&action=rule.release.publish"
                + "&resource=rule:R-X&from=2026-01-01T00:00:00Z&to=2026-01-01T04:00:00Z"
                + "&page=1&pageSize=20";
        ResponseEntity<AuditQueryResult> response = restTemplate.exchange(
                url,
                HttpMethod.GET,
                new HttpEntity<>(null, headers("VIEWER", "req-query", "query-agent")),
                AuditQueryResult.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().total()).isEqualTo(1);
        assertThat(response.getBody().records()).singleElement()
                .satisfies(record -> assertThat(record.reason()).isEqualTo("first"));

        assertThat(auditSink.records()).anySatisfy(record -> {
            assertThat(record.action()).isEqualTo("audit.query");
            assertThat(record.requestId()).isEqualTo("req-query");
            assertThat(record.userAgent()).isEqualTo("query-agent");
            assertThat(record.reason()).contains("actor=alice", "action=rule.release.publish");
        });
    }

    @Test
    void decisionAndKeywordFiltersCombineWithActorAndTime() {
        // FR-AUD-03：结果/决策过滤 + 模糊关键字 + 用户 + 时间组合查询。
        auditSink.record(event(
                "alice", "rule.release.publish", "rule:R-K1", "alpha match",
                Instant.parse("2026-01-02T01:00:00Z")));
        auditSink.record(event(
                "alice", "rule.release.publish", "rule:R-K2", "beta other",
                Instant.parse("2026-01-02T02:00:00Z")));
        auditSink.record(event(
                "bob", "rule.release.publish", "rule:R-K1", "alpha other",
                Instant.parse("2026-01-02T03:00:00Z")));
        auditSink.record(event(
                "alice", "rule.release.rollback", "rule:R-K1", "alpha old",
                Instant.parse("2026-01-01T01:00:00Z")));

        AuditQueryResult result = auditQuery(
                "/api/v1/audit?decision=SUCCESS&keyword=alpha&actor=alice&action=rule.release.publish"
                        + "&from=2026-01-02T00:00:00Z&to=2026-01-02T23:59:59Z");

        assertThat(result.total()).isEqualTo(1);
        assertThat(result.records()).singleElement()
                .satisfies(record -> assertThat(record.resource()).isEqualTo("rule:R-K1"));
        assertThat(auditSink.records()).anySatisfy(record -> {
            assertThat(record.action()).isEqualTo("audit.query");
            assertThat(record.reason()).contains("decision=SUCCESS", "keyword=present");
        });

        // 模糊关键字未命中时返回空集，且大小写不敏感匹配资源字段。
        AuditQueryResult keywordMiss = auditQuery(
                "/api/v1/audit?keyword=not-present-token&page=1&pageSize=20");
        assertThat(keywordMiss.total()).isZero();
        AuditQueryResult caseInsensitive = auditQuery(
                "/api/v1/audit?keyword=ALPHA&decision=success&page=1&pageSize=20");
        assertThat(caseInsensitive.total()).isEqualTo(3);
    }

    @Test
    void traceIdMatchesControlPlaneRequestIdAndCombinesWithDecision() {
        // FR-AUD-03 / G2-06：traceId 与控制面请求号统一映射，并参与组合过滤。
        publish("R-AUD-204", "审计规则四", "trace-audit-4", "tcgb-agent/1.0");

        AuditQueryResult result = auditQuery(
                "/api/v1/audit?traceId=trace-audit-4&decision=PUBLISH&action=rule.release.publish");

        assertThat(result.total()).isEqualTo(1);
        assertThat(result.records()).singleElement().satisfies(record -> {
            assertThat(record.requestId()).isEqualTo("trace-audit-4");
            assertThat(record.decision()).isEqualTo("PUBLISH");
        });
    }

    @Test
    void cursorPaginationIsStableReplayableAndAuditedWithoutChangingTheResultSet() {
        auditSink.record(event(
                "alice", "cursor.test", "rule:R-CURSOR", "first",
                Instant.parse("2026-01-01T01:00:00Z")));
        auditSink.record(event(
                "alice", "cursor.test", "rule:R-CURSOR", "second",
                Instant.parse("2026-01-01T02:00:00Z")));
        auditSink.record(event(
                "alice", "cursor.test", "rule:R-CURSOR", "third",
                Instant.parse("2026-01-01T03:00:00Z")));

        AuditQueryResult firstPage = auditQuery("/api/v1/audit?action=cursor.test&limit=1");
        assertThat(firstPage.records()).singleElement()
                .satisfies(record -> assertThat(record.reason()).isEqualTo("third"));
        assertThat(firstPage.nextCursor()).isNotBlank();
        assertThat(firstPage.limit()).isEqualTo(1);

        AuditQueryResult secondPage = auditQuery(
                "/api/v1/audit?action=cursor.test&limit=1&cursor=" + firstPage.nextCursor());
        assertThat(secondPage.records()).singleElement()
                .satisfies(record -> assertThat(record.reason()).isEqualTo("second"));
        assertThat(secondPage.nextCursor()).isNotBlank();

        AuditQueryResult replayedFirstPage = auditQuery("/api/v1/audit?action=cursor.test&limit=1");
        assertThat(replayedFirstPage.records())
                .extracting(AuditRecord::reason)
                .containsExactly("third");
        assertThat(replayedFirstPage.nextCursor()).isEqualTo(firstPage.nextCursor());
        assertThat(auditSink.records())
                .filteredOn(record -> record.action().equals("audit.query"))
                .hasSize(3);
    }

    @Test
    void maximumPageNumberReturnsAnEmptyPageInsteadOfOverflowing() {
        auditSink.record(event(
                "alice", "large.page", "rule:R-LARGE", "only",
                Instant.parse("2026-01-01T01:00:00Z")));

        AuditQueryResult result = auditQuery(
                "/api/v1/audit?action=large.page&page=2147483647&pageSize=200");

        assertThat(result.total()).isEqualTo(1);
        assertThat(result.page()).isEqualTo(Integer.MAX_VALUE);
        assertThat(result.pageSize()).isEqualTo(200);
        assertThat(result.records()).isEmpty();
        assertThat(result.nextCursor()).isNull();
    }

    @Test
    void invalidCursorReturnsTheStandardValidationErrorBody() {
        HttpHeaders requestHeaders = headers("VIEWER", "req-invalid-cursor", "query-agent");
        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/audit?cursor=not-a-valid-cursor&limit=1",
                HttpMethod.GET,
                new HttpEntity<>(null, requestHeaders),
                String.class);

        assertThat(response.getStatusCode().value()).isEqualTo(422);
        ObjectNode error = (ObjectNode) MAPPER.readTree(response.getBody());
        assertThat(error.size()).isEqualTo(5);
        assertThat(error.get("code").asString()).isEqualTo("VAL_422");
        assertThat(error.get("message").asString()).isNotBlank();
        assertThat(error.get("details").isArray()).isTrue();
        assertThat(error.get("traceId").asString()).isEqualTo("req-invalid-cursor");
        assertThat(error.get("retryable").asBoolean()).isFalse();
    }

    private AuditQueryResult auditQuery(String url) {
        ResponseEntity<AuditQueryResult> response = restTemplate.exchange(
                url,
                HttpMethod.GET,
                new HttpEntity<>(null, headers("VIEWER", "req-cursor-query", "query-agent")),
                AuditQueryResult.class);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).isNotNull();
        return response.getBody();
    }

    private void publish(String ruleId, String name, String requestId, String userAgent) {
        ObjectNode body = MAPPER.createObjectNode();
        body.set("rule", MAPPER.readTree(rule(ruleId, name)));
        body.set("samples", MAPPER.valueToTree(List.of(
                sample("命中", "{ \"device\": { \"type\": \"storage\" } }", "FAIL", "LOW", "ALLOW"),
                sample("不命中", "{ \"device\": { \"type\": \"printer\" } }", "PASS", "LOW", "NONE"),
                sample("边界", "{ \"device\": {} }", "UNKNOWN", "LOW", "NONE"))));
        ResponseEntity<RuleRelease> response = restTemplate.exchange(
                "/api/v1/rules:release",
                HttpMethod.POST,
                new HttpEntity<>(body, headers("ADMIN", requestId, userAgent)),
                RuleRelease.class);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
    }

    private static AuditEvent event(
            String actor, String action, String resource, String reason, Instant at) {
        return new AuditEvent(
                // 旧 13 参构造仍兼容，会话由请求审计上下文提供、变更字段由快照推导
                TENANT_A,
                REGION_A,
                actor,
                Set.of(Role.AUDITOR),
                action,
                resource,
                null,
                null,
                "SUCCESS",
                reason,
                "req-seed",
                "seed-agent",
                at);
    }

    private static RegressionSample sample(
            String name, String eventJson, String verdict, String risk, String action) {
        return new RegressionSample(
                name, MAPPER.readTree(eventJson), List.of(), new ExpectedOutcome(verdict, risk, action));
    }

    private static String rule(String id, String name) {
        return """
                {
                  "id": "%s",
                  "name": "%s",
                  "version": 1,
                  "dslVersion": 1,
                  "scope": { "tenant": "*", "region": "*", "deviceGroup": "office" },
                  "when": { "all": [
                    { "field": "device.type", "op": "eq", "value": "storage" }
                  ] },
                  "risk": "LOW",
                  "action": { "type": "ALLOW", "target": "device", "requireApproval": false },
                  "window": {
                    "cooldown": "10m",
                    "effective": { "from": "2026-01-01T00:00:00Z", "to": "2027-12-31T23:59:59Z" }
                  }
                }
                """.formatted(id, name);
    }

    private static HttpHeaders headers(String roles, String requestId, String userAgent) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set(TenantContextFilter.HEADER_TENANT, TENANT_A.toString());
        headers.set(TenantContextFilter.HEADER_REGION, REGION_A.toString());
        if (roles != null) {
            headers.set(TenantContextFilter.HEADER_ROLES, roles);
        }
        if (requestId != null) {
            headers.set(TenantContextFilter.HEADER_REQUEST_ID, requestId);
            headers.set("Idempotency-Key", requestId);
        }
        if (userAgent != null) {
            headers.set(HttpHeaders.USER_AGENT, userAgent);
        }
        return headers;
    }
}
