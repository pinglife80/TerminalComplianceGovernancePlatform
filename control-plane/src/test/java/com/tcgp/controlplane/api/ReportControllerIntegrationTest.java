package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.InMemoryAuditAlertSink;
import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.BffUpstreamException;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.bff.DataPlaneClient.ComplianceReport;
import com.tcgp.controlplane.bff.DataPlaneClient.ReportMetrics;
import com.tcgp.controlplane.bff.DataPlaneClient.RuleReport;
import com.tcgp.controlplane.report.RegionReportSnapshot;
import com.tcgp.controlplane.report.ReportSubscription;
import com.tcgp.controlplane.report.ReportSubscriptionRun;
import com.tcgp.controlplane.report.ReportSubscriptionService;
import com.tcgp.controlplane.report.ReportSubscriptionStore;
import java.time.Instant;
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
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class ReportControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final UUID OTHER_REGION_ID = UUID.fromString("33333333-3333-4333-8333-333333333333");
    private static final UUID OTHER_TENANT_ID = UUID.fromString("44444444-4444-4444-8444-444444444444");
    private static final UUID OTHER_TENANT_REGION_ID =
            UUID.fromString("55555555-5555-4555-8555-555555555555");
    private static final ObjectMapper JSON = new ObjectMapper();
    private static final AtomicInteger IDEMPOTENCY_SEQ = new AtomicInteger();

    @Autowired
    private TestRestTemplate restTemplate;

    @Autowired
    private InMemoryAuditSink auditSink;

    @Autowired
    private InMemoryAuditAlertSink alertSink;

    @Autowired
    private ReportSubscriptionStore store;

    @Autowired
    private ReportSubscriptionService subscriptionService;

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    @BeforeEach
    void setUp() {
        auditSink.clear();
        alertSink.clear();
        store.clear();
        when(dataPlaneClient.getComplianceReport(
                        any(), eq(TENANT_ID), eq(REGION_ID), any(), any(), any(), any()))
                .thenReturn(report(TENANT_ID, REGION_ID, "Asia/Shanghai"));
    }

    @Test
    void complianceReportPaginatesRulesAuditsAndCapturesAggregateSnapshot() {
        ResponseEntity<String> first = restTemplate.exchange(
                "/api/v1/reports/compliance?page=1&pageSize=2&timezone=Asia/Shanghai",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", REGION_ID)),
                String.class);
        assertThat(first.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode body = JSON.readTree(first.getBody());
        assertThat(body.get("timezone").asString()).isEqualTo("Asia/Shanghai");
        assertThat(body.get("fromLocal").asString()).contains("+08:00");
        assertThat(body.get("summary").get("totalDevices").asInt()).isEqualTo(10);
        assertThat(body.get("summary").get("coverageRate").asDouble()).isEqualTo(0.8);
        assertThat(body.get("summary").get("complianceRate").asDouble()).isEqualTo(0.75);
        assertThat(body.get("summary").get("enforcementRate").asDouble()).isEqualTo(0.8);
        assertThat(body.get("summary").get("falsePositiveRate").asDouble()).isEqualTo(0.2);
        assertThat(body.get("byRule").size()).isEqualTo(2);
        assertThat(body.get("total").asInt()).isEqualTo(3);
        assertThat(body.get("page").asInt()).isEqualTo(1);
        assertThat(body.get("pageSize").asInt()).isEqualTo(2);
        assertThat(first.getBody())
                .doesNotContain("hostname")
                .doesNotContain("\"ip\"")
                .doesNotContain("\"mac\"")
                .doesNotContain("deviceIdHash");
        RegionReportSnapshot snapshot = store.findSnapshot(TENANT_ID, REGION_ID).orElseThrow();
        assertThat(snapshot.summary().totalDevices()).isEqualTo(10);
        assertThat(snapshot.timezone()).isEqualTo("Asia/Shanghai");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("report.compliance.query");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.afterState()).contains("rules=3").contains("pageSize=2");
        });

        ResponseEntity<String> second = restTemplate.exchange(
                "/api/v1/reports/compliance?page=2&pageSize=2",
                HttpMethod.GET,
                new HttpEntity<>(headers("AUDITOR", REGION_ID)),
                String.class);
        assertThat(second.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(second.getBody()).get("byRule").size()).isEqualTo(1);

        ResponseEntity<ApiError> invalidTimezone = restTemplate.exchange(
                "/api/v1/reports/compliance?timezone=Not/AZone",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", REGION_ID)),
                ApiError.class);
        assertThat(invalidTimezone.getStatusCode().value()).isEqualTo(422);
        assertThat(invalidTimezone.getBody()).isNotNull();
        assertThat(invalidTimezone.getBody().code()).isEqualTo("VAL_422");

        ResponseEntity<ApiError> invalidPageSize = restTemplate.exchange(
                "/api/v1/reports/compliance?pageSize=201",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", REGION_ID)),
                ApiError.class);
        assertThat(invalidPageSize.getStatusCode().value()).isEqualTo(422);
    }

    @Test
    void dataPlaneScopeMismatchIsRejectedWithoutCapture() {
        when(dataPlaneClient.getComplianceReport(
                        any(), eq(TENANT_ID), eq(REGION_ID), any(), any(), any(), any()))
                .thenReturn(report(TENANT_ID, OTHER_REGION_ID, "Asia/Shanghai"));

        ResponseEntity<ApiError> response = restTemplate.exchange(
                "/api/v1/reports/compliance",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", REGION_ID)),
                ApiError.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.SERVICE_UNAVAILABLE);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("DEP_503");
        assertThat(store.findSnapshot(TENANT_ID, REGION_ID)).isEmpty();
    }

    @Test
    void regionComparisonScopesByTenantAndRoleWithoutDetails() {
        Instant now = Instant.parse("2026-12-24T00:00:00Z");
        store.saveSnapshot(snapshot(TENANT_ID, OTHER_REGION_ID, now));
        store.saveSnapshot(snapshot(OTHER_TENANT_ID, OTHER_TENANT_REGION_ID, now));

        ResponseEntity<String> viewer = restTemplate.exchange(
                "/api/v1/reports/regions",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", REGION_ID)),
                String.class);
        assertThat(viewer.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode viewerBody = JSON.readTree(viewer.getBody());
        assertThat(viewerBody.get("scope").asString()).isEqualTo("CURRENT_REGION");
        assertThat(viewerBody.get("regions").size()).isEqualTo(1);
        assertThat(viewerBody.get("regions").get(0).get("regionId").asString())
                .isEqualTo(REGION_ID.toString());
        assertThat(viewer.getBody()).doesNotContain(OTHER_REGION_ID.toString());

        ResponseEntity<String> admin = restTemplate.exchange(
                "/api/v1/reports/regions",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", REGION_ID)),
                String.class);
        assertThat(admin.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode adminBody = JSON.readTree(admin.getBody());
        assertThat(adminBody.get("scope").asString()).isEqualTo("TENANT");
        assertThat(adminBody.get("regions").size()).isEqualTo(2);
        assertThat(admin.getBody())
                .contains(OTHER_REGION_ID.toString())
                .doesNotContain(OTHER_TENANT_REGION_ID.toString())
                .doesNotContain("hostname")
                .doesNotContain("deviceIdHash");
        assertThat(auditSink.events()).anySatisfy(event ->
                assertThat(event.action()).isEqualTo("report.regions.view"));
    }

    @Test
    void exportRequiresPermissionApprovalAndReturnsSignedWatermark() {
        ResponseEntity<ApiError> forbidden = restTemplate.exchange(
                "/api/v1/reports/export",
                HttpMethod.POST,
                new HttpEntity<>(exportBody("CHG-1", "监管核查"), jsonHeaders("OPERATOR", REGION_ID)),
                ApiError.class);
        assertThat(forbidden.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(forbidden.getBody()).isNotNull();
        assertThat(forbidden.getBody().code()).isEqualTo("AUTHZ_403");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("access");
            assertThat(event.decision()).isEqualTo("DENY");
        });

        ResponseEntity<ApiError> invalid = restTemplate.exchange(
                "/api/v1/reports/export",
                HttpMethod.POST,
                new HttpEntity<>(exportBody("", "监管核查"), jsonHeaders("AUDITOR", REGION_ID)),
                ApiError.class);
        assertThat(invalid.getStatusCode().value()).isEqualTo(422);
        assertThat(invalid.getBody()).isNotNull();
        assertThat(invalid.getBody().code()).isEqualTo("VAL_422");

        ResponseEntity<String> exported = restTemplate.exchange(
                "/api/v1/reports/export",
                HttpMethod.POST,
                new HttpEntity<>(exportBody("CHG-2026-010", "监管核查导出"), jsonHeaders("AUDITOR", REGION_ID)),
                String.class);
        assertThat(exported.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode body = JSON.readTree(exported.getBody());
        assertThat(body.get("approvalId").asString()).isEqualTo("CHG-2026-010");
        assertThat(body.get("purpose").asString()).isEqualTo("监管核查导出");
        assertThat(body.get("watermark").asString()).contains("auditor").contains("监管核查导出");
        assertThat(body.get("signatureAlgorithm").asString()).isEqualTo("hmac-sha256");
        assertThat(body.get("signature").asString()).matches("^[0-9a-f]{64}$");
        assertThat(body.get("report").get("byRule").size()).isEqualTo(3);
        assertThat(exported.getBody()).doesNotContain("hostname").doesNotContain("deviceIdHash");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("report.export");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.afterState())
                    .contains("approvalId=CHG-2026-010")
                    .contains("监管核查导出");
        });
    }

    @Test
    void subscriptionLifecycleManualDeliveryRetryAndPermissions() {
        ResponseEntity<ApiError> forbidden = restTemplate.exchange(
                "/api/v1/reports/subscriptions",
                HttpMethod.POST,
                new HttpEntity<>(subscriptionBody("hourly-report", "HOURLY", "LOG", null),
                        jsonHeaders("VIEWER", REGION_ID)),
                ApiError.class);
        assertThat(forbidden.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("access");
            assertThat(event.decision()).isEqualTo("DENY");
        });
        auditSink.clear();

        ResponseEntity<String> created = restTemplate.exchange(
                "/api/v1/reports/subscriptions",
                HttpMethod.POST,
                new HttpEntity<>(
                        subscriptionBody("hourly-report", "HOURLY", "LOG", null),
                        jsonHeaders("OPERATOR", REGION_ID)),
                String.class);
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        JsonNode createdBody = JSON.readTree(created.getBody());
        String subscriptionId = createdBody.get("subscriptionId").asString();
        assertThat(createdBody.get("timezone").asString()).isEqualTo("Asia/Shanghai");
        assertThat(createdBody.get("enabled").asBoolean()).isTrue();
        assertThat(createdBody.get("nextRunAt").isNull()).isFalse();
        assertThat(createdBody.get("version").asInt()).isEqualTo(1);
        assertThat(auditSink.events()).anySatisfy(event ->
                assertThat(event.action()).isEqualTo("report.subscription.create"));

        ResponseEntity<String> listed = restTemplate.exchange(
                "/api/v1/reports/subscriptions?page=1&pageSize=20",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", REGION_ID)),
                String.class);
        assertThat(listed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(listed.getBody()).get("total").asInt()).isEqualTo(1);

        Map<String, Object> update = subscriptionBody("daily-report", "DAILY", "LOG", null);
        update.put("timezone", "UTC");
        update.put("enabled", false);
        ResponseEntity<String> updated = restTemplate.exchange(
                "/api/v1/reports/subscriptions/" + subscriptionId,
                HttpMethod.PUT,
                new HttpEntity<>(update, jsonHeaders("OPERATOR", REGION_ID)),
                String.class);
        assertThat(updated.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode updatedBody = JSON.readTree(updated.getBody());
        assertThat(updatedBody.get("name").asString()).isEqualTo("daily-report");
        assertThat(updatedBody.get("timezone").asString()).isEqualTo("UTC");
        assertThat(updatedBody.get("enabled").asBoolean()).isFalse();
        assertThat(updatedBody.get("nextRunAt").isNull()).isTrue();
        assertThat(updatedBody.get("version").asInt()).isEqualTo(2);
        assertThat(auditSink.events()).anySatisfy(event ->
                assertThat(event.action()).isEqualTo("report.subscription.update"));

        ResponseEntity<String> run = restTemplate.exchange(
                "/api/v1/reports/subscriptions/" + subscriptionId + ":run",
                HttpMethod.POST,
                new HttpEntity<>(headers("OPERATOR", REGION_ID)),
                String.class);
        assertThat(run.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode runBody = JSON.readTree(run.getBody());
        assertThat(runBody.get("status").asString()).isEqualTo("SUCCEEDED");
        assertThat(runBody.get("trigger").asString()).isEqualTo("MANUAL");
        assertThat(runBody.get("attempt").asInt()).isEqualTo(1);
        assertThat(runBody.get("summary").get("complianceRate").asDouble()).isEqualTo(0.75);
        assertThat(run.getBody()).doesNotContain("hostname").doesNotContain("deviceIdHash");
        assertThat(auditSink.events()).anySatisfy(event ->
                assertThat(event.action()).isEqualTo("report.subscription.delivered"));

        ResponseEntity<String> runs = restTemplate.exchange(
                "/api/v1/reports/subscriptions/" + subscriptionId + "/runs?page=1&pageSize=20",
                HttpMethod.GET,
                new HttpEntity<>(headers("AUDITOR", REGION_ID)),
                String.class);
        assertThat(runs.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(runs.getBody()).get("total").asInt()).isEqualTo(1);

        ResponseEntity<ApiError> crossRegion = restTemplate.exchange(
                "/api/v1/reports/subscriptions/" + subscriptionId + "/runs",
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", OTHER_REGION_ID)),
                ApiError.class);
        assertThat(crossRegion.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        assertThat(crossRegion.getBody()).isNotNull();
        assertThat(crossRegion.getBody().code()).isEqualTo("RES_404");

        ResponseEntity<ApiError> invalidSchedule = restTemplate.exchange(
                "/api/v1/reports/subscriptions",
                HttpMethod.POST,
                new HttpEntity<>(
                        subscriptionBody("bad-report", "MINUTELY", "LOG", null),
                        jsonHeaders("OPERATOR", REGION_ID)),
                ApiError.class);
        assertThat(invalidSchedule.getStatusCode().value()).isEqualTo(422);

        ResponseEntity<ApiError> missingWebhookTarget = restTemplate.exchange(
                "/api/v1/reports/subscriptions",
                HttpMethod.POST,
                new HttpEntity<>(
                        subscriptionBody("bad-webhook", "DAILY", "WEBHOOK", null),
                        jsonHeaders("OPERATOR", REGION_ID)),
                ApiError.class);
        assertThat(missingWebhookTarget.getStatusCode().value()).isEqualTo(422);

        ResponseEntity<ApiError> metadataTarget = restTemplate.exchange(
                "/api/v1/reports/subscriptions",
                HttpMethod.POST,
                new HttpEntity<>(
                        subscriptionBody("bad-target", "DAILY", "WEBHOOK",
                                "http://169.254.169.254/latest/meta-data"),
                        jsonHeaders("OPERATOR", REGION_ID)),
                ApiError.class);
        assertThat(metadataTarget.getStatusCode().value()).isEqualTo(422);

        ResponseEntity<ApiError> missingEmailTarget = restTemplate.exchange(
                "/api/v1/reports/subscriptions",
                HttpMethod.POST,
                new HttpEntity<>(
                        subscriptionBody("bad-email", "DAILY", "EMAIL", null),
                        jsonHeaders("OPERATOR", REGION_ID)),
                ApiError.class);
        assertThat(missingEmailTarget.getStatusCode().value()).isEqualTo(422);

        ResponseEntity<ApiError> invalidEmailTarget = restTemplate.exchange(
                "/api/v1/reports/subscriptions",
                HttpMethod.POST,
                new HttpEntity<>(
                        subscriptionBody("bad-email-2", "DAILY", "EMAIL", "not-an-email\r\nBcc:x@y.z"),
                        jsonHeaders("OPERATOR", REGION_ID)),
                ApiError.class);
        assertThat(invalidEmailTarget.getStatusCode().value()).isEqualTo(422);

        ResponseEntity<ApiError> metadataImTarget = restTemplate.exchange(
                "/api/v1/reports/subscriptions",
                HttpMethod.POST,
                new HttpEntity<>(
                        subscriptionBody("bad-im", "DAILY", "IM",
                                "http://169.254.169.254/latest/meta-data"),
                        jsonHeaders("OPERATOR", REGION_ID)),
                ApiError.class);
        assertThat(metadataImTarget.getStatusCode().value()).isEqualTo(422);

        ResponseEntity<String> emailSubscription = restTemplate.exchange(
                "/api/v1/reports/subscriptions",
                HttpMethod.POST,
                new HttpEntity<>(
                        subscriptionBody(
                                "email-report", "DAILY", "EMAIL", "ops@example.test, audit@example.test"),
                        jsonHeaders("OPERATOR", REGION_ID)),
                String.class);
        assertThat(emailSubscription.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        JsonNode emailBody = JSON.readTree(emailSubscription.getBody());
        assertThat(emailBody.get("channel").asString()).isEqualTo("EMAIL");
        assertThat(emailBody.get("target").asString())
                .isEqualTo("ops@example.test, audit@example.test");
    }

    @Test
    void failedManualRunSchedulesRetryAndWorkerRecovers() {
        Map<String, Object> retryBody = subscriptionBody("retry-report", "DAILY", "LOG", null);
        retryBody.put("enabled", false);
        ResponseEntity<String> created = restTemplate.exchange(
                "/api/v1/reports/subscriptions",
                HttpMethod.POST,
                new HttpEntity<>(retryBody, jsonHeaders("OPERATOR", REGION_ID)),
                String.class);
        String subscriptionId = JSON.readTree(created.getBody()).get("subscriptionId").asString();
        auditSink.clear();

        when(dataPlaneClient.getComplianceReport(
                        any(), eq(TENANT_ID), eq(REGION_ID), any(), any(), any(), any()))
                .thenThrow(new BffUpstreamException(
                        HttpStatus.SERVICE_UNAVAILABLE, "DEP_503", "区域数据面请求失败（HTTP 503）"));

        ResponseEntity<String> run = restTemplate.exchange(
                "/api/v1/reports/subscriptions/" + subscriptionId + ":run",
                HttpMethod.POST,
                new HttpEntity<>(headers("OPERATOR", REGION_ID)),
                String.class);
        assertThat(run.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode runBody = JSON.readTree(run.getBody());
        assertThat(runBody.get("status").asString()).isEqualTo("RETRYING");
        assertThat(runBody.get("attempt").asInt()).isEqualTo(1);
        assertThat(runBody.get("nextAttemptAt").isNull()).isFalse();
        assertThat(runBody.get("lastError").asString()).contains("区域数据面请求失败");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("report.subscription.delivery_failed");
            assertThat(event.decision()).isEqualTo("FAILURE");
        });

        Instant dueAt = Instant.parse(runBody.get("nextAttemptAt").asString()).plusSeconds(1);
        when(dataPlaneClient.getComplianceReport(
                        any(), eq(TENANT_ID), eq(REGION_ID), any(), any(), any(), any()))
                .thenReturn(report(TENANT_ID, REGION_ID, "Asia/Shanghai"));
        List<ReportSubscriptionRun> processed = subscriptionService.runDue(dueAt);
        assertThat(processed).singleElement().satisfies(retried -> {
            assertThat(retried.status()).isEqualTo("SUCCEEDED");
            assertThat(retried.attempt()).isEqualTo(2);
            assertThat(retried.summary()).isNotNull();
        });
        assertThat(auditSink.events()).anySatisfy(event ->
                assertThat(event.action()).isEqualTo("report.subscription.delivered"));
    }

    @Test
    void exhaustedRetriesRaiseAlertAndKeepAudit() {
        ReportSubscription subscription = subscriptionService.create(
                context("OPERATOR", REGION_ID),
                new com.tcgp.controlplane.report.ReportSubscriptionRequest(
                        "always-fail", "DAILY", "Asia/Shanghai", null, "LOG", null, false));
        when(dataPlaneClient.getComplianceReport(
                        any(), eq(TENANT_ID), eq(REGION_ID), any(), any(), any(), any()))
                .thenThrow(new BffUpstreamException(
                        HttpStatus.GATEWAY_TIMEOUT, "TIMEOUT_504", "区域数据面查询超时"));
        auditSink.clear();

        ReportSubscriptionRun first = subscriptionService.runNow(
                context("OPERATOR", REGION_ID), subscription.subscriptionId());
        assertThat(first.status()).isEqualTo("RETRYING");
        Instant secondDue = first.nextAttemptAt().plusSeconds(1);
        List<ReportSubscriptionRun> second = subscriptionService.runDue(secondDue);
        assertThat(second).singleElement().satisfies(run -> {
            assertThat(run.status()).isEqualTo("RETRYING");
            assertThat(run.attempt()).isEqualTo(2);
        });
        Instant thirdDue = second.get(0).nextAttemptAt().plusSeconds(1);
        List<ReportSubscriptionRun> third = subscriptionService.runDue(thirdDue);
        assertThat(third).singleElement().satisfies(run -> {
            assertThat(run.status()).isEqualTo("FAILED");
            assertThat(run.attempt()).isEqualTo(3);
            assertThat(run.nextAttemptAt()).isNull();
            assertThat(run.lastError()).contains("区域数据面查询超时");
        });
        assertThat(alertSink.alerts()).anySatisfy(alert -> {
            assertThat(alert.code()).isEqualTo("REPORT_SUBSCRIPTION_FAILED");
            assertThat(alert.severity()).isEqualTo("HIGH");
        });
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("report.subscription.failed");
            assertThat(event.decision()).isEqualTo("FAILURE");
        });
        assertThat(subscription.subscriptionId()).isNotBlank();
        verify(dataPlaneClient, org.mockito.Mockito.atLeast(3))
                .getComplianceReport(any(), eq(TENANT_ID), eq(REGION_ID), any(), any(), any(), any());
    }

    private static ComplianceReport report(UUID tenantId, UUID regionId, String timezone) {
        Instant from = Instant.parse("2026-12-23T00:00:00Z");
        Instant to = Instant.parse("2026-12-24T00:00:00Z");
        ReportMetrics summary = new ReportMetrics(
                10, 8, 0.8,
                20, 15, 4, 1, 0.75,
                5, 4, 1, 0, 0, 0.8, 0.2,
                3, 1, 1, 1);
        List<RuleReport> rules = List.of(
                new RuleReport("R-1", "v1", 8, 6, 2, 0, 0.75, 2, 2, 0, 0, 1, 0),
                new RuleReport("R-2", "v1", 7, 5, 2, 0, 0.7143, 2, 1, 1, 0, 0.5, 0),
                new RuleReport("R-3", "v1", 5, 4, 0, 1, 0.8, 1, 1, 0, 0, 1, 0));
        return new ComplianceReport(
                tenantId.toString(),
                regionId.toString(),
                from,
                to,
                "2026-12-23 08:00:00 +08:00",
                "2026-12-24 08:00:00 +08:00",
                timezone,
                Instant.parse("2026-12-24T00:00:00Z"),
                Map.of(
                        "complianceRate", "PASS / 检测结果总数",
                        "coverageRate", "有检测结果的设备数 / 设备总数",
                        "enforcementRate", "EFFECTIVE / 终态处置数",
                        "falsePositiveRate", "被独立标记为误报的 FAIL 结果数 / FAIL 结果总数"),
                summary,
                rules);
    }

    private static RegionReportSnapshot snapshot(UUID tenantId, UUID regionId, Instant now) {
        ReportMetrics summary = new ReportMetrics(
                4, 4, 1.0,
                8, 6, 2, 0, 0.75,
                2, 2, 0, 0, 0, 1.0, 0.0,
                0, 0, 0, 0);
        return new RegionReportSnapshot(
                tenantId, regionId, "Asia/Shanghai",
                now.minusSeconds(86400), now, now, now, summary);
    }

    private static Map<String, Object> subscriptionBody(
            String name, String schedule, String channel, String target) {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("name", name);
        body.put("schedule", schedule);
        body.put("channel", channel);
        if (target != null) {
            body.put("target", target);
        }
        return body;
    }

    private static Map<String, Object> exportBody(String approvalId, String purpose) {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("approvalId", approvalId);
        body.put("purpose", purpose);
        return body;
    }

    private static HttpHeaders headers(String roles, UUID regionId) {
        HttpHeaders headers = new HttpHeaders();
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", regionId.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("X-Request-Id", "req-report-" + IDEMPOTENCY_SEQ.get());
        headers.set("Idempotency-Key", "report-test-" + IDEMPOTENCY_SEQ.incrementAndGet());
        return headers;
    }

    private static HttpHeaders jsonHeaders(String roles, UUID regionId) {
        HttpHeaders headers = headers(roles, regionId);
        headers.setContentType(MediaType.APPLICATION_JSON);
        return headers;
    }

    private static com.tcgp.controlplane.security.TenantContext context(
            String roles, UUID regionId) {
        return new com.tcgp.controlplane.security.TenantContext(
                TENANT_ID,
                regionId,
                "test-" + roles.toLowerCase(),
                java.util.Set.of(com.tcgp.controlplane.security.Role.valueOf(roles)),
                "req-report-unit",
                "junit");
    }
}
