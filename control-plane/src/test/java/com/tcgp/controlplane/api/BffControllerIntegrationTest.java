package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.ArgumentMatchers.isNull;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.BffUpstreamException;
import com.tcgp.controlplane.bff.DataPlaneClient;
import java.time.Instant;
import java.util.List;
import java.util.UUID;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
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
import org.springframework.test.context.bean.override.mockito.MockitoSpyBean;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class BffControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final ObjectMapper MAPPER = new ObjectMapper();

    @Autowired
    private TestRestTemplate restTemplate;

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    @MockitoSpyBean(name = "auditChainSink")
    private InMemoryAuditSink auditSink;

    @BeforeEach
    void stubDataPlane() {
        auditSink.clear();
        when(dataPlaneClient.listComplianceResults(
                        any(), any(), any(), anyInt(), anyInt(), any(), any(), any(), any(), any(), any()))
                .thenReturn(new DataPlaneClient.DataPlanePage<>(
                        List.of(new DataPlaneClient.ComplianceResult(
                                "res-001",
                                TENANT_ID.toString(),
                                REGION_ID.toString(),
                                "abc123",
                                "FAIL",
                                "HIGH",
                                "R-DEMO-001",
                                "v1",
                                List.of("证据已脱敏"),
                                Instant.parse("2026-12-21T00:00:00Z"))),
                        1,
                        20,
                        24));
        when(dataPlaneClient.listActions(any(), any(), any(), anyInt(), anyInt(), any()))
                .thenReturn(new DataPlaneClient.DataPlanePage<>(
                        List.of(new DataPlaneClient.ActionItem(
                                "act-001",
                                TENANT_ID.toString(),
                                REGION_ID.toString(),
                                "abc123",
                                "QUARANTINE",
                                null,
                                "EFFECTIVE",
                                "cmd-001",
                                "v1",
                                null,
                                Instant.parse("2026-12-21T00:00:00Z"),
                                Instant.parse("2026-12-21T00:01:00Z"),
                                true,
                                "APPROVED",
                                2,
                                Instant.parse("2026-12-21T00:02:00Z"),
                                "operator-a,operator-b",
                                Instant.parse("2026-12-21T00:01:30Z"),
                                "试点审批通过",
                                Instant.parse("2026-12-21T00:01:30Z"),
                                Instant.parse("2026-12-22T00:01:30Z"),
                                List.of())),
                        1,
                        20,
                        1));
        when(dataPlaneClient.listAuditRecords(
                        any(), any(), any(), anyInt(), anyInt(), any(), any(), any(), any(), any(), any(), any(), any(), any()))
                .thenReturn(new DataPlaneClient.DataPlanePage<>(List.of(), 1, 200, 0));
        when(dataPlaneClient.verifyAuditChain(any(), any(), any()))
                .thenReturn(new DataPlaneClient.RegionAuditChainVerification(
                        true, "region:" + REGION_ID, 0, "0".repeat(64), List.of()));
    }

    @Test
    void auditQueryAggregatesRegionAuditAndForwardsTraceAndDeviceFilters() throws Exception {
        String deviceHash = "a".repeat(64);
        when(dataPlaneClient.listAuditRecords(
                        any(),
                        eq(TENANT_ID),
                        eq(REGION_ID),
                        eq(1),
                        eq(200),
                        isNull(),
                        eq("command.completed"),
                        eq("cmd-1"),
                        eq("trace-1"),
                        eq(deviceHash),
                        isNull(),
                        isNull(),
                        isNull(),
                        isNull()))
                .thenReturn(new DataPlaneClient.DataPlanePage<>(
                        List.of(new DataPlaneClient.RegionAuditRecord(
                                "894ec1f0-89fd-4aba-8377-b12b626b51ee",
                                TENANT_ID.toString(),
                                REGION_ID.toString(),
                                "region:" + REGION_ID,
                                1,
                                "result-consumer",
                                "command.completed",
                                "cmd-1",
                                MAPPER.readTree("{\"state\":\"PENDING\"}"),
                                MAPPER.readTree("{\"state\":\"SUCCEEDED\"}"),
                                "SUCCESS",
                                "trace-1",
                                "0".repeat(64),
                                "a".repeat(64),
                                Instant.parse("2026-12-21T01:00:00Z"))),
                        1,
                        200,
                        1));

        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/audit?resource=cmd-1&traceId=trace-1&deviceIdHash=" + deviceHash
                        + "&action=command.completed",
                HttpMethod.GET,
                new HttpEntity<>(headers("AUDITOR")),
                String.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody())
                .contains("\"total\":1")
                .contains("command.completed")
                .contains("cmd-1")
                .contains("traceId=trace-1")
                .contains("\"decision\":\"ALLOW\"");
        verify(dataPlaneClient).listAuditRecords(
                any(),
                eq(TENANT_ID),
                eq(REGION_ID),
                eq(1),
                eq(200),
                isNull(),
                eq("command.completed"),
                eq("cmd-1"),
                eq("trace-1"),
                eq(deviceHash),
                isNull(),
                isNull(),
                isNull(),
                isNull());
    }

    @Test
    void auditVerificationSeparatesControlPlaneAndRegionChains() {
        when(dataPlaneClient.verifyAuditChain(any(), eq(TENANT_ID), eq(REGION_ID)))
                .thenReturn(new DataPlaneClient.RegionAuditChainVerification(
                        true, "region:" + REGION_ID, 3, "b".repeat(64), List.of()));

        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/audit:verify",
                HttpMethod.GET,
                new HttpEntity<>(headers("AUDITOR")),
                String.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody())
                .contains("\"source\":\"control-plane\"")
                .contains("\"source\":\"data-plane\"")
                .contains("\"length\":3")
                .contains("\"valid\":true");
    }

    @Test
    void complianceResultsAreAggregatedFromDataPlane() {
        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/compliance-results",
                HttpMethod.GET,
                new HttpEntity<>(headers()),
                String.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody())
                .contains("\"total\":24")
                .contains("\"partial\":false")
                .contains("\"resultId\":\"res-001\"");
    }

    @Test
    void complianceResultFiltersAndDetailAreForwardedExactly() {
        Instant start = Instant.parse("2026-12-01T00:00:00Z");
        Instant end = Instant.parse("2026-12-21T00:00:00Z");
        ResponseEntity<String> filtered = restTemplate.exchange(
                "/api/v1/compliance-results?page=3&pageSize=50&verdict=FAIL&riskLevel=HIGH"
                        + "&deviceIdHash=abc123&ruleId=R-DEMO-001"
                        + "&startTime=2026-12-01T00:00:00Z&endTime=2026-12-21T00:00:00Z",
                HttpMethod.GET,
                new HttpEntity<>(headers()),
                String.class);

        assertThat(filtered.getStatusCode()).isEqualTo(HttpStatus.OK);
        verify(dataPlaneClient).listComplianceResults(
                any(),
                eq(TENANT_ID),
                eq(REGION_ID),
                eq(3),
                eq(50),
                eq("FAIL"),
                eq("HIGH"),
                eq("abc123"),
                eq("R-DEMO-001"),
                eq(start),
                eq(end));

        when(dataPlaneClient.getComplianceResult(any(), eq(TENANT_ID), eq(REGION_ID), eq("res-detail")))
                .thenReturn(new DataPlaneClient.ComplianceResult(
                        "res-detail",
                        TENANT_ID.toString(),
                        REGION_ID.toString(),
                        "abc123",
                        "FAIL",
                        "HIGH",
                        6.5,
                        "R-DEMO-001",
                        "v1",
                        List.of("证据已脱敏"),
                        end,
                        false,
                        null,
                        null,
                        null,
                        null,
                        null));

        ResponseEntity<String> detail = restTemplate.exchange(
                "/api/v1/compliance-results/res-detail",
                HttpMethod.GET,
                new HttpEntity<>(headers()),
                String.class);

        assertThat(detail.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(detail.getBody())
                .contains("\"resultId\":\"res-detail\"")
                .contains("\"riskScore\":6.5")
                .contains("\"matchedEvidence\":[\"证据已脱敏\"]");
    }

    @Test
    void blockedDeviceStatusAndMaximumPageSizeArePreserved() {
        when(dataPlaneClient.listDevices(any(), any(), any(), eq(1), eq(200), eq("BLOCKED"), any()))
                .thenReturn(new DataPlaneClient.DataPlanePage<>(
                        List.of(new DataPlaneClient.DeviceSummary(
                                "abc123", "host-***", "192.0.x.x", "BLOCKED", "HIGH", Instant.now())),
                        1,
                        200,
                        1));

        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/devices?page=1&pageSize=200&status=BLOCKED",
                HttpMethod.GET,
                new HttpEntity<>(headers()),
                String.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).contains("\"status\":\"BLOCKED\"").doesNotContain("UNKNOWN");
    }

    @Test
    void paginationBeyondLimitIsRejected() {
        HttpHeaders requestHeaders = headers();
        requestHeaders.set("X-Request-Id", "req-invalid-page-size");
        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/devices?pageSize=201",
                HttpMethod.GET,
                new HttpEntity<>(requestHeaders),
                String.class);

        assertThat(response.getStatusCode().value()).isEqualTo(422);
        JsonNode error = MAPPER.readTree(response.getBody());
        assertThat(error.size()).isEqualTo(5);
        assertThat(error.get("code").asString()).isEqualTo("VAL_422");
        assertThat(error.get("message").asString()).isNotBlank();
        assertThat(error.get("traceId").asString()).isEqualTo("req-invalid-page-size");
        assertThat(error.get("retryable").asBoolean()).isFalse();
        assertThat(error.get("details").isArray()).isTrue();
        assertThat(error.get("details")).singleElement().satisfies(detail -> {
            assertThat(detail.size()).isEqualTo(2);
            assertThat(detail.get("field").asString()).isNotBlank();
            assertThat(detail.get("reason").asString()).isNotBlank();
        });
    }

    @Test
    void actionsAreAggregatedFromDataPlane() {
        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/actions?state=EFFECTIVE",
                HttpMethod.GET,
                new HttpEntity<>(headers()),
                String.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody())
                .contains("\"actionId\":\"act-001\"")
                .contains("\"state\":\"EFFECTIVE\"");
    }

    @Test
    void upstreamFailureIsMappedToBadGateway() {
        when(dataPlaneClient.listActions(any(), any(), any(), anyInt(), anyInt(), any()))
                .thenThrow(new BffUpstreamException(
                        HttpStatus.SERVICE_UNAVAILABLE, "DEP_503", "区域数据面请求失败"));

        ResponseEntity<ApiError> response = restTemplate.exchange(
                "/api/v1/actions",
                HttpMethod.GET,
                new HttpEntity<>(headers()),
                ApiError.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.SERVICE_UNAVAILABLE);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("DEP_503");
        assertThat(response.getBody().retryable()).isTrue();
    }

    @Test
    void sensitiveRevealRequiresPermissionAndRecordsAudit() {
        when(dataPlaneClient.getDeviceSensitive(any(), any(), any(), eq("abc123"), eq("hostname")))
                .thenReturn(new DataPlaneClient.SensitiveValue("abc123", "hostname", "finance-ws-014-01"));

        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/devices/abc123/sensitive?field=hostname",
                HttpMethod.GET,
                new HttpEntity<>(headers("OPERATOR")),
                String.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody())
                .contains("\"value\":\"finance-ws-014-01\"")
                .contains("\"auditRecorded\":true");

        ResponseEntity<String> audit = restTemplate.exchange(
                "/api/v1/audit?action=device.sensitive.reveal",
                HttpMethod.GET,
                new HttpEntity<>(headers("AUDITOR")),
                String.class);
        assertThat(audit.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(audit.getBody())
                .contains("device.sensitive.reveal")
                .contains("device:abc123");
    }

    @Test
    void sensitiveRevealIsForbiddenWithoutPermission() {
        ResponseEntity<ApiError> response = restTemplate.exchange(
                "/api/v1/devices/abc123/sensitive?field=hostname",
                HttpMethod.GET,
                new HttpEntity<>(headers("AUDITOR")),
                ApiError.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        verify(dataPlaneClient, never()).getDeviceSensitive(any(), any(), any(), any(), any());
    }

    @Test
    void sensitiveRevealRejectsUnknownField() {
        ResponseEntity<ApiError> response = restTemplate.exchange(
                "/api/v1/devices/abc123/sensitive?field=ssn",
                HttpMethod.GET,
                new HttpEntity<>(headers("OPERATOR")),
                ApiError.class);

        assertThat(response.getStatusCode().value()).isEqualTo(422);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("VAL_422");
    }

    @Test
    void runtimeOverviewAggregatesControlAndDataPlane() {
        when(dataPlaneClient.getHealth(any(), any(), any())).thenReturn(java.util.Map.of("status", "UP"));
        when(dataPlaneClient.getIngestStats(any(), any(), any())).thenReturn(java.util.Map.of("ingested", 3));
        when(dataPlaneClient.getDetectionStats(any(), any(), any())).thenReturn(java.util.Map.of("evaluated", 2));
        when(dataPlaneClient.getEnforcementStats(any(), any(), any())).thenReturn(java.util.Map.of("effective", 1));
        when(dataPlaneClient.getMetrics(any(), any(), any())).thenReturn(java.util.Map.of("go_goroutines", 12));

        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/bff/runtime",
                HttpMethod.GET,
                new HttpEntity<>(headers("OPERATOR")),
                String.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody())
                .contains("\"dataPlaneReachable\":true")
                .contains("\"partial\":false")
                .contains("\"status\":\"UP\"");
    }

    @Test
    void runtimeOverviewMarksPartialWhenDataPlaneSectionFails() {
        when(dataPlaneClient.getHealth(any(), any(), any())).thenReturn(java.util.Map.of("status", "UP"));
        when(dataPlaneClient.getIngestStats(any(), any(), any())).thenReturn(java.util.Map.of("ingested", 3));
        when(dataPlaneClient.getDetectionStats(any(), any(), any()))
                .thenThrow(new BffUpstreamException(HttpStatus.GATEWAY_TIMEOUT, "TIMEOUT_504", "数据面超时"));
        when(dataPlaneClient.getEnforcementStats(any(), any(), any())).thenReturn(java.util.Map.of("effective", 1));
        when(dataPlaneClient.getMetrics(any(), any(), any())).thenReturn(java.util.Map.of("go_goroutines", 12));

        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/bff/runtime",
                HttpMethod.GET,
                new HttpEntity<>(headers("OPERATOR")),
                String.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody())
                .contains("\"partial\":true")
                .contains("error");
    }

    @Test
    void actionApprovalRequiresExecutePermissionValidatesAndWritesAudit() {
        String validUntil = Instant.now().plusSeconds(3600).toString();
        DataPlaneClient.ActionItem approved = new DataPlaneClient.ActionItem(
                "act-001", TENANT_ID.toString(), REGION_ID.toString(), "abc123",
                "BLOCK", "device", "APPROVED", "cmd-001", "1", null,
                Instant.parse("2026-12-21T00:00:00Z"), Instant.parse("2026-12-21T00:01:00Z"),
                true, "APPROVED", 1, Instant.parse("2026-12-22T00:02:00Z"),
                "operator-a", Instant.parse("2026-12-21T00:01:00Z"), "同意阻断",
                Instant.parse("2026-12-21T00:01:00Z"), Instant.parse("2026-12-21T01:01:00Z"),
                List.of(new DataPlaneClient.ActionApprovalEntry(
                        "operator-a", "APPROVED", "同意阻断", "CHG-1", true,
                        Instant.parse("2026-12-21T00:01:00Z"))));
        when(dataPlaneClient.approveAction(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq("act-001"), eq(true),
                        eq("同意阻断"), eq(validUntil), eq("CHG-1")))
                .thenReturn(approved);

        HttpHeaders operator = headers("OPERATOR");
        operator.set("X-User-Id", "operator-1");
        operator.set("Idempotency-Key", "approve-1");
        operator.setContentType(MediaType.APPLICATION_JSON);
        String body = "{\"approved\":true,\"note\":\"同意阻断\",\"changeTicket\":\"CHG-1\",\"validUntil\":\""
                + validUntil + "\"}";
        ResponseEntity<String> ok = restTemplate.exchange(
                "/api/v1/actions/act-001:approve",
                HttpMethod.POST,
                new HttpEntity<>(body, operator),
                String.class);

        assertThat(ok.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(ok.getBody())
                .contains("\"approvalState\":\"APPROVED\"")
                .contains("\"requiredApprovals\":1");
        verify(dataPlaneClient).approveAction(
                any(), eq(TENANT_ID), eq(REGION_ID), eq("act-001"), eq(true),
                eq("同意阻断"), eq(validUntil), eq("CHG-1"));
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("action.approve");
            assertThat(event.resource()).isEqualTo("action:act-001");
            assertThat(event.actor()).isEqualTo("operator-1");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.afterState()).contains("approvalState=APPROVED");
        });

        for (String role : List.of("VIEWER", "AUDITOR")) {
            HttpHeaders forbidden = headers(role);
            forbidden.set("Idempotency-Key", "approve-" + role);
            forbidden.setContentType(MediaType.APPLICATION_JSON);
            ResponseEntity<String> denied = restTemplate.exchange(
                    "/api/v1/actions/act-001:approve",
                    HttpMethod.POST,
                    new HttpEntity<>("{\"approved\":true,\"note\":\"同意阻断\"}", forbidden),
                    String.class);
            assertThat(denied.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
            assertThat(denied.getBody()).contains("AUTHZ_403");
        }

        HttpHeaders invalidHeaders = headers("OPERATOR");
        invalidHeaders.set("Idempotency-Key", "approve-invalid");
        invalidHeaders.setContentType(MediaType.APPLICATION_JSON);
        ResponseEntity<String> invalid = restTemplate.exchange(
                "/api/v1/actions/act-001:approve",
                HttpMethod.POST,
                new HttpEntity<>("{\"note\":\"缺少 approved\"}", invalidHeaders),
                String.class);
        assertThat(invalid.getStatusCode().value()).isEqualTo(422);
        assertThat(invalid.getBody()).contains("VAL_422");

        HttpHeaders conflictHeaders = headers("OPERATOR");
        conflictHeaders.set("Idempotency-Key", "approve-conflict");
        conflictHeaders.setContentType(MediaType.APPLICATION_JSON);
        when(dataPlaneClient.approveAction(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq("act-001"), eq(true),
                        eq("冲突"), isNull(), isNull()))
                .thenThrow(new BffUpstreamException(
                        HttpStatus.CONFLICT, "CONFLICT_409", "下游状态冲突"));
        ResponseEntity<String> conflict = restTemplate.exchange(
                "/api/v1/actions/act-001:approve",
                HttpMethod.POST,
                new HttpEntity<>("{\"approved\":true,\"note\":\"冲突\"}", conflictHeaders),
                String.class);
        assertThat(conflict.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(conflict.getBody()).contains("CONFLICT_409");
    }

    @Test
    void alertQueriesAndTransitionsRequirePermissionsValidateAndWriteAudit() {
        Instant createdAt = Instant.parse("2026-12-22T00:00:00Z");
        DataPlaneClient.AlertItem alert = new DataPlaneClient.AlertItem(
                "alt-001", TENANT_ID.toString(), REGION_ID.toString(), "ENFORCEMENT",
                "EXECUTION_FAILED", "HIGH", "ACKNOWLEDGED", "处置失败", "command failed",
                null, null, "cmd-001", 1, "operator-1", "operator-1",
                Instant.parse("2026-12-22T00:01:00Z"), null, null, 0,
                null, null, null, null, createdAt, createdAt, createdAt, createdAt, 2,
                List.of(new DataPlaneClient.AlertEventItem(
                        "evt-1", "ACKNOWLEDGED", "NEW", "ACKNOWLEDGED", "operator-1",
                        "确认处置", Instant.parse("2026-12-22T00:01:00Z"), null)));
        when(dataPlaneClient.listAlerts(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq(1), eq(20),
                        eq("NEW"), eq("HIGH"), eq("ENFORCEMENT")))
                .thenReturn(new DataPlaneClient.DataPlanePage<>(List.of(alert), 1, 20, 1));
        ResponseEntity<String> list = restTemplate.exchange(
                "/api/v1/alerts?state=NEW&level=HIGH&source=ENFORCEMENT",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(list.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(list.getBody()).contains("alt-001").contains("EXECUTION_FAILED");
        verify(dataPlaneClient).listAlerts(
                any(), eq(TENANT_ID), eq(REGION_ID), eq(1), eq(20),
                eq("NEW"), eq("HIGH"), eq("ENFORCEMENT"));

        ResponseEntity<String> invalidFilter = restTemplate.exchange(
                "/api/v1/alerts?state=BAD", HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")), String.class);
        assertThat(invalidFilter.getStatusCode().value()).isEqualTo(422);
        assertThat(invalidFilter.getBody()).contains("VAL_422");

        when(dataPlaneClient.getAlert(any(), eq(TENANT_ID), eq(REGION_ID), eq("alt-001")))
                .thenReturn(alert);
        ResponseEntity<String> detail = restTemplate.exchange(
                "/api/v1/alerts/alt-001", HttpMethod.GET,
                new HttpEntity<>(headers("AUDITOR")), String.class);
        assertThat(detail.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(detail.getBody()).contains("\"events\"").contains("evt-1");

        when(dataPlaneClient.transitionAlert(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq("alt-001"), eq("ack"), eq("确认处置")))
                .thenReturn(alert);
        HttpHeaders operator = headers("OPERATOR");
        operator.set("X-User-Id", "operator-1");
        operator.set("Idempotency-Key", "alert-ack-1");
        operator.setContentType(MediaType.APPLICATION_JSON);
        ResponseEntity<String> ack = restTemplate.exchange(
                "/api/v1/alerts/alt-001:ack", HttpMethod.POST,
                new HttpEntity<>("{\"note\":\"确认处置\"}", operator), String.class);
        assertThat(ack.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(ack.getBody()).contains("\"state\":\"ACKNOWLEDGED\"");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("alert.ack");
            assertThat(event.resource()).isEqualTo("alert:alt-001");
            assertThat(event.actor()).isEqualTo("operator-1");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.afterState()).contains("state=ACKNOWLEDGED");
        });

        for (String role : List.of("VIEWER", "AUDITOR")) {
            HttpHeaders forbidden = headers(role);
            forbidden.set("Idempotency-Key", "alert-forbidden-" + role);
            forbidden.setContentType(MediaType.APPLICATION_JSON);
            ResponseEntity<String> denied = restTemplate.exchange(
                    "/api/v1/alerts/alt-001:ack", HttpMethod.POST,
                    new HttpEntity<>("{\"note\":\"越权\"}", forbidden), String.class);
            assertThat(denied.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
            assertThat(denied.getBody()).contains("AUTHZ_403");
        }

        HttpHeaders blank = headers("OPERATOR");
        blank.set("Idempotency-Key", "alert-blank-note");
        blank.setContentType(MediaType.APPLICATION_JSON);
        ResponseEntity<String> invalidBody = restTemplate.exchange(
                "/api/v1/alerts/alt-001:ack", HttpMethod.POST,
                new HttpEntity<>("{\"note\":\"   \"}", blank), String.class);
        assertThat(invalidBody.getStatusCode().value()).isEqualTo(422);
        assertThat(invalidBody.getBody()).contains("VAL_422");

        HttpHeaders conflictHeaders = headers("OPERATOR");
        conflictHeaders.set("Idempotency-Key", "alert-conflict");
        conflictHeaders.setContentType(MediaType.APPLICATION_JSON);
        when(dataPlaneClient.transitionAlert(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq("alt-001"), eq("close"), eq("非法关闭")))
                .thenThrow(new BffUpstreamException(
                        HttpStatus.CONFLICT, "CONFLICT_409", "下游状态冲突"));
        ResponseEntity<String> conflict = restTemplate.exchange(
                "/api/v1/alerts/alt-001:close", HttpMethod.POST,
                new HttpEntity<>("{\"note\":\"非法关闭\"}", conflictHeaders), String.class);
        assertThat(conflict.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(conflict.getBody()).contains("CONFLICT_409");
    }

    private static HttpHeaders headers() {
        return headers("OPERATOR");
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", REGION_ID.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        return headers;
    }
}
