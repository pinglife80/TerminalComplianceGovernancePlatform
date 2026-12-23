package com.tcgp.controlplane.bff;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.catchThrowableOfType;
import static org.hamcrest.Matchers.containsString;
import static org.springframework.test.web.client.match.MockRestRequestMatchers.content;
import static org.springframework.test.web.client.match.MockRestRequestMatchers.header;
import static org.springframework.test.web.client.match.MockRestRequestMatchers.headerDoesNotExist;
import static org.springframework.test.web.client.match.MockRestRequestMatchers.method;
import static org.springframework.test.web.client.match.MockRestRequestMatchers.requestTo;
import static org.springframework.test.web.client.response.MockRestResponseCreators.withException;
import static org.springframework.test.web.client.response.MockRestResponseCreators.withStatus;
import static org.springframework.test.web.client.response.MockRestResponseCreators.withSuccess;

import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.net.SocketTimeoutException;
import java.time.Instant;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.test.web.client.MockRestServiceServer;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestTemplate;

class DataPlaneClientTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");

    private MockRestServiceServer server;
    private DataPlaneClient client;

    @BeforeEach
    void setUp() {
        RestTemplate restTemplate = new RestTemplate();
        server = MockRestServiceServer.bindTo(restTemplate).build();
        client = new DataPlaneClient(
                RestClient.builder(restTemplate).baseUrl("http://data-plane").build());
    }

    @Test
    void forwardsTenantRegionRoleHeadersAndQueryParameters() {
        server.expect(requestTo(
                        "http://data-plane/api/v1/compliance-results"
                                + "?page=2&pageSize=10&verdict=FAIL&riskLevel=HIGH"))
                .andExpect(method(HttpMethod.GET))
                .andExpect(header("X-Tenant-Id", TENANT_ID.toString()))
                .andExpect(header("X-Region-Id", REGION_ID.toString()))
                .andExpect(header("X-Roles", "AUDITOR,VIEWER"))
                .andExpect(header("X-User-Id", "alice"))
                .andRespond(withSuccess(
                        """
                        {"items":[{"resultId":"r1","tenantId":"t","regionId":"r",
                        "deviceIdHash":"abc","verdict":"FAIL","riskLevel":"HIGH",
                        "ruleId":"R-1","ruleVersion":"v1","matchedEvidence":[],
                        "evaluatedAt":"2026-12-21T00:00:00Z"}],
                        "page":2,"pageSize":10,"total":24}
                        """,
                        MediaType.APPLICATION_JSON));

        DataPlaneClient.DataPlanePage<DataPlaneClient.ComplianceResult> page =
                client.listComplianceResults(
                        context(), TENANT_ID, REGION_ID, 2, 10, "FAIL", "HIGH");

        server.verify();
        assertThat(page.total()).isEqualTo(24);
        assertThat(page.items()).singleElement()
                .extracting(DataPlaneClient.ComplianceResult::resultId)
                .isEqualTo("r1");
    }

    @Test
    void mapsUpstreamFailureToBadGateway() {
        server.expect(requestTo(
                        "http://data-plane/api/v1/actions?page=1&pageSize=20"))
                .andRespond(withStatus(HttpStatus.INTERNAL_SERVER_ERROR));

        BffUpstreamException error = catchThrowableOfType(
                () -> client.listActions(context(), TENANT_ID, REGION_ID, 1, 20, null),
                BffUpstreamException.class);

        assertThat(error).isNotNull();
        assertThat(error.status()).isEqualTo(HttpStatus.SERVICE_UNAVAILABLE);
        assertThat(error.code()).isEqualTo("DEP_503");
    }

    @Test
    void normalizesDevicePagingAndTrimsOptionalFilters() {
        server.expect(requestTo(
                        "http://data-plane/api/v1/devices"
                                + "?page=1&pageSize=200&status=ONLINE&keyword=laptop"))
                .andExpect(method(HttpMethod.GET))
                .andRespond(withSuccess(
                        """
                        {"items":[{"deviceIdHash":"device-hash","hostnameMasked":"host-*",
                        "ipMasked":"192.0.2.*","status":"ONLINE","riskLevel":"LOW",
                        "lastSeenAt":"2026-12-21T01:02:03Z"}],
                        "page":1,"pageSize":200,"total":1}
                        """,
                        MediaType.APPLICATION_JSON));

        DataPlaneClient.DataPlanePage<DataPlaneClient.DeviceSummary> page = client.listDevices(
                contextWithoutRoles(), TENANT_ID, REGION_ID, 0, 500, " ONLINE ", " laptop ");

        server.verify();
        assertThat(page.items()).singleElement().satisfies(device -> {
            assertThat(device.deviceIdHash()).isEqualTo("device-hash");
            assertThat(device.hostnameMasked()).isEqualTo("host-*");
            assertThat(device.lastSeenAt()).isEqualTo(Instant.parse("2026-12-21T01:02:03Z"));
        });
    }

    @Test
    void omitsBlankDeviceFiltersAndRestoresDefaultPageSize() {
        server.expect(requestTo("http://data-plane/api/v1/devices?page=2&pageSize=20"))
                .andExpect(headerDoesNotExist("X-Roles"))
                .andRespond(withSuccess(
                        "{\"items\":[],\"page\":2,\"pageSize\":20,\"total\":0}",
                        MediaType.APPLICATION_JSON));

        DataPlaneClient.DataPlanePage<DataPlaneClient.DeviceSummary> page = client.listDevices(
                contextWithoutRoles(), TENANT_ID, REGION_ID, 2, 0, " ", null);

        server.verify();
        assertThat(page.items()).isEmpty();
        assertThat(page.pageSize()).isEqualTo(20);
    }

    @Test
    void forwardsAllComplianceFiltersAndDeserializesResultDetail() {
        server.expect(requestTo(
                        "http://data-plane/api/v1/compliance-results"
                                + "?page=3&pageSize=25&verdict=FAIL&riskLevel=HIGH"
                                + "&deviceIdHash=device-hash&ruleId=R-USB-001"
                                + "&startTime=2026-12-20T00:00:00Z&endTime=2026-12-21T00:00:00Z"))
                .andRespond(withSuccess(
                        "{\"items\":[],\"page\":3,\"pageSize\":25,\"total\":0}",
                        MediaType.APPLICATION_JSON));
        server.expect(requestTo("http://data-plane/api/v1/compliance-results/result-1"))
                .andExpect(header("X-Request-Id", "req-1"))
                .andRespond(withSuccess(
                        "{\"resultId\":\"result-1\",\"verdict\":\"PASS\",\"matchedEvidence\":[]}",
                        MediaType.APPLICATION_JSON));

        DataPlaneClient.DataPlanePage<DataPlaneClient.ComplianceResult> page =
                client.listComplianceResults(
                        context(),
                        TENANT_ID,
                        REGION_ID,
                        3,
                        25,
                        " FAIL ",
                        " HIGH ",
                        " device-hash ",
                        " R-USB-001 ",
                        Instant.parse("2026-12-20T00:00:00Z"),
                        Instant.parse("2026-12-21T00:00:00Z"));
        DataPlaneClient.ComplianceResult detail =
                client.getComplianceResult(context(), TENANT_ID, REGION_ID, "result-1");

        server.verify();
        assertThat(page.page()).isEqualTo(3);
        assertThat(detail.resultId()).isEqualTo("result-1");
        assertThat(detail.verdict()).isEqualTo("PASS");
    }

    @Test
    void listsActionsWithNormalizedPagingAndTrimmedState() {
        server.expect(requestTo("http://data-plane/api/v1/actions?page=1&pageSize=20&state=RUNNING"))
                .andRespond(withSuccess(
                        """
                        {"items":[{"actionId":"action-1","tenantId":"tenant-1","regionId":"region-1",
                        "deviceIdHash":"device-hash","actionType":"BLOCK","target":"device",
                        "state":"RUNNING","commandId":"command-1","ruleVersion":"v1",
                        "rollbackState":"NOT_REQUIRED","createdAt":"2026-12-21T00:00:00Z",
                        "updatedAt":"2026-12-21T00:00:01Z"}],
                        "page":1,"pageSize":20,"total":1}
                        """,
                        MediaType.APPLICATION_JSON));

        DataPlaneClient.DataPlanePage<DataPlaneClient.ActionItem> page =
                client.listActions(context(), TENANT_ID, REGION_ID, -1, -1, " RUNNING ");

        server.verify();
        assertThat(page.items()).singleElement().satisfies(action -> {
            assertThat(action.actionId()).isEqualTo("action-1");
            assertThat(action.commandId()).isEqualTo("command-1");
            assertThat(action.updatedAt()).isEqualTo(Instant.parse("2026-12-21T00:00:01Z"));
        });
    }

    @Test
    void approvesActionWithBodyAndDeserializesApprovalMetadata() {
        server.expect(requestTo("http://data-plane/api/v1/actions/act-001:approve"))
                .andExpect(method(HttpMethod.POST))
                .andExpect(header("X-Tenant-Id", TENANT_ID.toString()))
                .andExpect(header("X-Region-Id", REGION_ID.toString()))
                .andExpect(header("X-Roles", "AUDITOR,VIEWER"))
                .andExpect(header("X-User-Id", "alice"))
                .andExpect(content().string(containsString("\"approved\":true")))
                .andExpect(content().string(containsString("\"changeTicket\":\"CHG-1\"")))
                .andExpect(content().string(containsString("\"validUntil\":\"2026-12-22T01:10:00Z\"")))
                .andRespond(withSuccess(
                        """
                        {"actionId":"act-001","tenantId":"tenant-1","regionId":"region-1",
                        "deviceIdHash":"device-hash","actionType":"BLOCK","target":"device",
                        "state":"APPROVED","commandId":"cmd-001","ruleVersion":"1",
                        "rollbackState":null,"requireApproval":true,"approvalState":"APPROVED",
                        "requiredApprovals":2,"approvalExpiresAt":"2026-12-22T01:00:00Z",
                        "approvedBy":"operator-a,operator-b","approvedAt":"2026-12-22T00:10:00Z",
                        "approvalNote":"同意阻断","effectiveFrom":"2026-12-22T00:10:00Z",
                        "effectiveUntil":"2026-12-22T01:10:00Z",
                        "approvals":[{"approver":"operator-a","decision":"APPROVED",
                        "note":"同意阻断","changeTicket":"CHG-1","singleOperator":false,
                        "decidedAt":"2026-12-22T00:10:00Z"}],
                        "createdAt":"2026-12-22T00:00:00Z","updatedAt":"2026-12-22T00:10:00Z"}
                        """,
                        MediaType.APPLICATION_JSON));

        DataPlaneClient.ActionItem action = client.approveAction(
                context(), TENANT_ID, REGION_ID, "act-001", true, "同意阻断",
                "2026-12-22T01:10:00Z", "CHG-1");

        server.verify();
        assertThat(action.approvalState()).isEqualTo("APPROVED");
        assertThat(action.requireApproval()).isTrue();
        assertThat(action.requiredApprovals()).isEqualTo(2);
        assertThat(action.approvals()).singleElement().satisfies(approval -> {
            assertThat(approval.approver()).isEqualTo("operator-a");
            assertThat(approval.changeTicket()).isEqualTo("CHG-1");
            assertThat(approval.decidedAt()).isEqualTo(Instant.parse("2026-12-22T00:10:00Z"));
        });
    }

    @Test
    void mapsApprovalConflictToConflictError() {
        server.expect(requestTo("http://data-plane/api/v1/actions/act-001:approve"))
                .andRespond(withStatus(HttpStatus.CONFLICT));

        BffUpstreamException error = catchThrowableOfType(
                () -> client.approveAction(
                        context(), TENANT_ID, REGION_ID, "act-001", true, "同意阻断", null, null),
                BffUpstreamException.class);

        server.verify();
        assertThat(error.status()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(error.code()).isEqualTo("CONFLICT_409");
    }

    @Test
    void listsGetsAndTransitionsAlerts() {
        server.expect(requestTo(
                        "http://data-plane/api/v1/alerts?page=2&pageSize=10&state=NEW&level=HIGH&source=ENFORCEMENT"))
                .andExpect(method(HttpMethod.GET))
                .andExpect(header("X-Tenant-Id", TENANT_ID.toString()))
                .andExpect(header("X-Region-Id", REGION_ID.toString()))
                .andRespond(withSuccess(
                        """
                        {"items":[{"alertId":"alt-1","tenantId":"tenant-1","regionId":"region-1",
                        "source":"ENFORCEMENT","kind":"EXECUTION_FAILED","level":"HIGH","state":"NEW",
                        "title":"处置失败","message":"command failed","occurrences":1,
                        "escalationCount":0,"firstSeenAt":"2026-12-22T00:00:00Z",
                        "lastSeenAt":"2026-12-22T00:00:00Z","createdAt":"2026-12-22T00:00:00Z",
                        "updatedAt":"2026-12-22T00:00:00Z","version":1}],
                        "page":2,"pageSize":10,"total":1}
                        """,
                        MediaType.APPLICATION_JSON));
        server.expect(requestTo("http://data-plane/api/v1/alerts/alt-1"))
                .andRespond(withSuccess(
                        """
                        {"alertId":"alt-1","tenantId":"tenant-1","regionId":"region-1",
                        "source":"ENFORCEMENT","kind":"EXECUTION_FAILED","level":"HIGH","state":"NEW",
                        "title":"处置失败","message":"command failed","occurrences":1,
                        "escalationCount":0,"firstSeenAt":"2026-12-22T00:00:00Z",
                        "lastSeenAt":"2026-12-22T00:00:00Z","createdAt":"2026-12-22T00:00:00Z",
                        "updatedAt":"2026-12-22T00:00:00Z","version":1,
                        "events":[{"eventId":"evt-1","type":"CREATED","toState":"NEW","actor":"system",
                        "note":"处置失败","occurredAt":"2026-12-22T00:00:00Z"}]}
                        """,
                        MediaType.APPLICATION_JSON));
        server.expect(requestTo("http://data-plane/api/v1/alerts/alt-1:escalate"))
                .andExpect(method(HttpMethod.POST))
                .andExpect(content().string(containsString("\"note\":\"升级值班主管\"")))
                .andRespond(withSuccess(
                        """
                        {"alertId":"alt-1","tenantId":"tenant-1","regionId":"region-1",
                        "source":"ENFORCEMENT","kind":"EXECUTION_FAILED","level":"HIGH","state":"ESCALATED",
                        "title":"处置失败","message":"command failed","occurrences":1,
                        "escalatedBy":"operator-a","escalatedAt":"2026-12-22T00:05:00Z",
                        "escalationCount":1,"firstSeenAt":"2026-12-22T00:00:00Z",
                        "lastSeenAt":"2026-12-22T00:00:00Z","createdAt":"2026-12-22T00:00:00Z",
                        "updatedAt":"2026-12-22T00:05:00Z","version":3}
                        """,
                        MediaType.APPLICATION_JSON));

        DataPlaneClient.DataPlanePage<DataPlaneClient.AlertItem> page = client.listAlerts(
                context(), TENANT_ID, REGION_ID, 2, 10, " NEW ", " HIGH ", " ENFORCEMENT ");
        DataPlaneClient.AlertItem detail = client.getAlert(context(), TENANT_ID, REGION_ID, "alt-1");
        DataPlaneClient.AlertItem escalated = client.transitionAlert(
                context(), TENANT_ID, REGION_ID, "alt-1", "escalate", "升级值班主管");

        server.verify();
        assertThat(page.total()).isEqualTo(1);
        assertThat(page.items()).singleElement().satisfies(alert -> {
            assertThat(alert.alertId()).isEqualTo("alt-1");
            assertThat(alert.level()).isEqualTo("HIGH");
            assertThat(alert.state()).isEqualTo("NEW");
        });
        assertThat(detail.events()).singleElement()
                .extracting(DataPlaneClient.AlertEventItem::eventId).isEqualTo("evt-1");
        assertThat(escalated.state()).isEqualTo("ESCALATED");
        assertThat(escalated.escalationCount()).isEqualTo(1);
    }

    @Test
    void mapsAlertTransitionConflictToConflictError() {
        server.expect(requestTo("http://data-plane/api/v1/alerts/alt-1:close"))
                .andRespond(withStatus(HttpStatus.CONFLICT));

        BffUpstreamException error = catchThrowableOfType(
                () -> client.transitionAlert(
                        context(), TENANT_ID, REGION_ID, "alt-1", "close", "非法关闭"),
                BffUpstreamException.class);

        server.verify();
        assertThat(error.status()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(error.code()).isEqualTo("CONFLICT_409");
    }

    @Test
    void readsSensitiveFieldUsingNormalizedName() {
        server.expect(requestTo(
                        "http://data-plane/api/v1/devices/device-hash/sensitive?field=hostname"))
                .andRespond(withSuccess(
                        "{\"deviceIdHash\":\"device-hash\",\"field\":\"hostname\",\"value\":\"host-01\"}",
                        MediaType.APPLICATION_JSON));

        DataPlaneClient.SensitiveValue sensitive =
                client.getDeviceSensitive(context(), TENANT_ID, REGION_ID, "device-hash", " HostName ");

        server.verify();
        assertThat(sensitive.field()).isEqualTo("hostname");
        assertThat(sensitive.value()).isEqualTo("host-01");
    }

    @ParameterizedTest
    @CsvSource({
        "404, NOT_FOUND, RES_404",
        "400, UNPROCESSABLE_CONTENT, VAL_422",
        "422, UNPROCESSABLE_CONTENT, VAL_422",
        "408, GATEWAY_TIMEOUT, TIMEOUT_504",
        "504, GATEWAY_TIMEOUT, TIMEOUT_504"
    })
    void mapsReadFailuresToStableApiErrors(int upstreamStatus, HttpStatus status, String code) {
        server.expect(requestTo("http://data-plane/api/v1/actions?page=1&pageSize=20"))
                .andRespond(withStatus(HttpStatus.valueOf(upstreamStatus)));

        BffUpstreamException error = catchThrowableOfType(
                () -> client.listActions(context(), TENANT_ID, REGION_ID, 1, 20, null),
                BffUpstreamException.class);

        server.verify();
        assertThat(error.status()).isEqualTo(status);
        assertThat(error.code()).isEqualTo(code);
    }

    @Test
    void rejectsEmptyReadResponseInsteadOfReturningNull() {
        server.expect(requestTo("http://data-plane/api/v1/actions?page=1&pageSize=20"))
                .andRespond(withSuccess());

        BffUpstreamException error = catchThrowableOfType(
                () -> client.listActions(context(), TENANT_ID, REGION_ID, 1, 20, null),
                BffUpstreamException.class);

        server.verify();
        assertThat(error.status()).isEqualTo(HttpStatus.SERVICE_UNAVAILABLE);
        assertThat(error.code()).isEqualTo("DEP_503");
    }

    @Test
    void mapsNetworkFailureToGatewayTimeout() {
        server.expect(requestTo("http://data-plane/api/v1/actions?page=1&pageSize=20"))
                .andRespond(withException(new SocketTimeoutException("read timed out")));

        BffUpstreamException error = catchThrowableOfType(
                () -> client.listActions(context(), TENANT_ID, REGION_ID, 1, 20, null),
                BffUpstreamException.class);

        server.verify();
        assertThat(error.status()).isEqualTo(HttpStatus.GATEWAY_TIMEOUT);
        assertThat(error.code()).isEqualTo("TIMEOUT_504");
    }

    @Test
    void delegatesEveryRuntimeOverviewQueryToItsDedicatedEndpoint() {
        String[] paths = {"health", "ingest/stats", "detection/stats", "enforcement/stats", "metrics"};
        for (String path : paths) {
            server.expect(requestTo("http://data-plane/api/v1/" + path))
                    .andRespond(withSuccess("{\"source\":\"" + path + "\"}", MediaType.APPLICATION_JSON));
        }

        Map<String, Object> health = client.getHealth(context(), TENANT_ID, REGION_ID);
        Map<String, Object> ingest = client.getIngestStats(context(), TENANT_ID, REGION_ID);
        Map<String, Object> detection = client.getDetectionStats(context(), TENANT_ID, REGION_ID);
        Map<String, Object> enforcement = client.getEnforcementStats(context(), TENANT_ID, REGION_ID);
        Map<String, Object> metrics = client.getMetrics(context(), TENANT_ID, REGION_ID);

        server.verify();
        assertThat(health).containsEntry("source", "health");
        assertThat(ingest).containsEntry("source", "ingest/stats");
        assertThat(detection).containsEntry("source", "detection/stats");
        assertThat(enforcement).containsEntry("source", "enforcement/stats");
        assertThat(metrics).containsEntry("source", "metrics");
    }

    @Test
    void runsDemoJourneyWithTrimmedFailureSelection() {
        server.expect(requestTo("http://data-plane/api/v1/demo/journey?failure=ingest"))
                .andExpect(method(HttpMethod.POST))
                .andRespond(withSuccess("{\"status\":\"PASSED\"}", MediaType.APPLICATION_JSON));

        Map<String, Object> result = client.runDemoJourney(context(), TENANT_ID, REGION_ID, " ingest ");

        server.verify();
        assertThat(result).containsEntry("status", "PASSED");
    }

    @Test
    void returnsUnprocessableDemoReportForExpectedJourneyFailure() {
        server.expect(requestTo("http://data-plane/api/v1/demo/journey"))
                .andRespond(withStatus(HttpStatus.UNPROCESSABLE_ENTITY)
                        .body("{\"status\":\"FAILED\",\"failedStep\":\"ingest\"}")
                        .contentType(MediaType.APPLICATION_JSON));

        Map<String, Object> result = client.runDemoJourney(context(), TENANT_ID, REGION_ID, null);

        server.verify();
        assertThat(result)
                .containsEntry("status", "FAILED")
                .containsEntry("failedStep", "ingest");
    }

    @Test
    void rejectsMalformedUnprocessableDemoReport() {
        server.expect(requestTo("http://data-plane/api/v1/demo/journey"))
                .andRespond(withStatus(HttpStatus.UNPROCESSABLE_ENTITY)
                        .body("not-json")
                        .contentType(MediaType.TEXT_PLAIN));

        BffUpstreamException error = catchThrowableOfType(
                () -> client.runDemoJourney(context(), TENANT_ID, REGION_ID, null),
                BffUpstreamException.class);

        server.verify();
        assertThat(error.status()).isEqualTo(HttpStatus.SERVICE_UNAVAILABLE);
        assertThat(error.code()).isEqualTo("DEP_503");
    }

    @Test
    void rejectsEmptySuccessfulDemoResponse() {
        server.expect(requestTo("http://data-plane/api/v1/demo/journey"))
                .andRespond(withSuccess());

        BffUpstreamException error = catchThrowableOfType(
                () -> client.runDemoJourney(context(), TENANT_ID, REGION_ID, null),
                BffUpstreamException.class);

        server.verify();
        assertThat(error.status()).isEqualTo(HttpStatus.SERVICE_UNAVAILABLE);
        assertThat(error.code()).isEqualTo("DEP_503");
    }

    @ParameterizedTest
    @CsvSource({"500, SERVICE_UNAVAILABLE, DEP_503", "504, GATEWAY_TIMEOUT, TIMEOUT_504"})
    void mapsDemoJourneyFailuresToStableApiErrors(int upstreamStatus, HttpStatus status, String code) {
        server.expect(requestTo("http://data-plane/api/v1/demo/journey"))
                .andRespond(withStatus(HttpStatus.valueOf(upstreamStatus)));

        BffUpstreamException error = catchThrowableOfType(
                () -> client.runDemoJourney(context(), TENANT_ID, REGION_ID, null),
                BffUpstreamException.class);

        server.verify();
        assertThat(error.status()).isEqualTo(status);
        assertThat(error.code()).isEqualTo(code);
    }

    @Test
    void mapsDemoNetworkFailureToGatewayTimeout() {
        server.expect(requestTo("http://data-plane/api/v1/demo/journey"))
                .andRespond(withException(new SocketTimeoutException("connect timed out")));

        BffUpstreamException error = catchThrowableOfType(
                () -> client.runDemoJourney(context(), TENANT_ID, REGION_ID, null),
                BffUpstreamException.class);

        server.verify();
        assertThat(error.status()).isEqualTo(HttpStatus.GATEWAY_TIMEOUT);
        assertThat(error.code()).isEqualTo("TIMEOUT_504");
    }

    @Test
    void forwardsAuditFiltersAndDeserializesRegionAuditRecords() {
        server.expect(requestTo(
                        "http://data-plane/api/v1/audit-records"
                                + "?page=1&pageSize=200&actor=result-consumer&action=command.completed"
                                + "&resource=cmd-1&traceId=trace-1&deviceIdHash=" + "a".repeat(64)
                                + "&from=2026-12-20T00:00:00Z&to=2026-12-21T00:00:00Z"))
                .andExpect(method(HttpMethod.GET))
                .andExpect(header("X-Tenant-Id", TENANT_ID.toString()))
                .andExpect(header("X-Region-Id", REGION_ID.toString()))
                .andRespond(withSuccess(
                        """
                        {"items":[{"id":"894ec1f0-89fd-4aba-8377-b12b626b51ee",
                        "tenantId":"11111111-1111-4111-8111-111111111111",
                        "regionId":"22222222-2222-4222-8222-222222222222",
                        "chainScope":"region:22222222-2222-4222-8222-222222222222",
                        "sequence":1,"actor":"result-consumer","action":"command.completed",
                        "resource":"cmd-1","beforeState":{"state":"PENDING"},
                        "afterState":{"state":"SUCCEEDED"},"result":"SUCCESS","traceId":"trace-1",
                        "previousHash":"0000000000000000000000000000000000000000000000000000000000000000",
                        "hash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
                        "occurredAt":"2026-12-21T01:00:00Z"}],
                        "page":1,"pageSize":200,"total":1}
                        """,
                        MediaType.APPLICATION_JSON));

        DataPlaneClient.DataPlanePage<DataPlaneClient.RegionAuditRecord> page =
                client.listAuditRecords(
                        context(),
                        TENANT_ID,
                        REGION_ID,
                        1,
                        200,
                        " result-consumer ",
                        " command.completed ",
                        " cmd-1 ",
                        " trace-1 ",
                        "a".repeat(64),
                        Instant.parse("2026-12-20T00:00:00Z"),
                        Instant.parse("2026-12-21T00:00:00Z"));

        server.verify();
        assertThat(page.total()).isEqualTo(1);
        assertThat(page.items()).singleElement().satisfies(record -> {
            assertThat(record.id()).isEqualTo("894ec1f0-89fd-4aba-8377-b12b626b51ee");
            assertThat(record.action()).isEqualTo("command.completed");
            assertThat(record.afterState().toString()).contains("\"state\":\"SUCCEEDED\"");
            assertThat(record.occurredAt()).isEqualTo(Instant.parse("2026-12-21T01:00:00Z"));
        });
    }

    @Test
    void verifiesRegionAuditChainWithTenantAndRegionHeaders() {
        server.expect(requestTo("http://data-plane/api/v1/audit-records:verify"))
                .andExpect(method(HttpMethod.GET))
                .andExpect(header("X-Tenant-Id", TENANT_ID.toString()))
                .andExpect(header("X-Region-Id", REGION_ID.toString()))
                .andRespond(withSuccess(
                        """
                        {"valid":true,"chainScope":"region:22222222-2222-4222-8222-222222222222",
                        "length":3,"rootHash":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
                        "problems":[]}
                        """,
                        MediaType.APPLICATION_JSON));

        DataPlaneClient.RegionAuditChainVerification verification =
                client.verifyAuditChain(context(), TENANT_ID, REGION_ID);

        server.verify();
        assertThat(verification.valid()).isTrue();
        assertThat(verification.length()).isEqualTo(3);
        assertThat(verification.chainScope())
                .isEqualTo("region:" + REGION_ID);
    }

    @Test
    void queriesFederationAggregateWithScopeHeadersAndFilters() {
        server.expect(requestTo("http://data-plane/api/v1/federation/query"))
                .andExpect(method(HttpMethod.POST))
                .andExpect(header("X-Tenant-Id", TENANT_ID.toString()))
                .andExpect(header("X-Region-Id", REGION_ID.toString()))
                .andExpect(header("X-User-Id", "alice"))
                .andExpect(content().string(containsString("\"tenantId\":\"" + TENANT_ID + "\"")))
                .andExpect(content().string(containsString("\"regionId\":\"" + REGION_ID + "\"")))
                .andExpect(content().string(containsString("\"verdict\":\"FAIL\"")))
                .andExpect(content().string(containsString("\"riskLevel\":\"HIGH\"")))
                .andExpect(content().string(containsString("\"ruleId\":\"R-USB-001\"")))
                .andExpect(content().string(containsString("\"startTime\":\"2026-12-20T00:00:00Z\"")))
                .andExpect(content().string(containsString("\"endTime\":\"2026-12-21T00:00:00Z\"")))
                .andRespond(withSuccess(
                        """
                        {"tenantId":"11111111-1111-4111-8111-111111111111",
                        "regionId":"22222222-2222-4222-8222-222222222222",
                        "total":3,"pass":1,"fail":2,"unknown":0,
                        "byRiskLevel":[{"riskLevel":"LOW","count":1},{"riskLevel":"MEDIUM","count":0},
                        {"riskLevel":"HIGH","count":1},{"riskLevel":"CRITICAL","count":1}],
                        "byRule":[{"ruleId":"R-USB-001","ruleVersion":"v1","count":2,"failCount":1}]}
                        """,
                        MediaType.APPLICATION_JSON));

        DataPlaneClient.FederationAggregate aggregate = client.queryFederation(
                context(),
                TENANT_ID,
                REGION_ID,
                " FAIL ",
                " HIGH ",
                " R-USB-001 ",
                Instant.parse("2026-12-20T00:00:00Z"),
                Instant.parse("2026-12-21T00:00:00Z"));

        server.verify();
        assertThat(aggregate.total()).isEqualTo(3);
        assertThat(aggregate.fail()).isEqualTo(2);
        assertThat(aggregate.byRiskLevel()).hasSize(4);
        assertThat(aggregate.byRule()).singleElement().satisfies(rule -> {
            assertThat(rule.ruleId()).isEqualTo("R-USB-001");
            assertThat(rule.count()).isEqualTo(2);
            assertThat(rule.failCount()).isEqualTo(1);
        });
    }

    @Test
    void mapsFederationTimeoutAndUnavailableErrors() {
        server.expect(requestTo("http://data-plane/api/v1/federation/query"))
                .andRespond(withStatus(HttpStatus.GATEWAY_TIMEOUT));
        server.expect(requestTo("http://data-plane/api/v1/federation/query"))
                .andRespond(withStatus(HttpStatus.SERVICE_UNAVAILABLE));

        BffUpstreamException timeout = catchThrowableOfType(
                () -> client.queryFederation(
                        context(), TENANT_ID, REGION_ID, null, null, null, null, null),
                BffUpstreamException.class);
        BffUpstreamException unavailable = catchThrowableOfType(
                () -> client.queryFederation(
                        context(), TENANT_ID, REGION_ID, null, null, null, null, null),
                BffUpstreamException.class);

        server.verify();
        assertThat(timeout.status()).isEqualTo(HttpStatus.GATEWAY_TIMEOUT);
        assertThat(timeout.code()).isEqualTo("TIMEOUT_504");
        assertThat(unavailable.status()).isEqualTo(HttpStatus.SERVICE_UNAVAILABLE);
        assertThat(unavailable.code()).isEqualTo("DEP_503");
    }

    // M3-01/系统设计 §11、§14.1：中心按 REGION_DATA_PLANE_ROUTES 将查询路由到对应区域数据面，未配置回退默认地址。
    @Test
    void routesQueriesToRegionSpecificDataPlaneAndFallsBackToDefault() {
        RestTemplate defaultTemplate = new RestTemplate();
        MockRestServiceServer defaultServer = MockRestServiceServer.bindTo(defaultTemplate).build();
        RestTemplate regionTemplate = new RestTemplate();
        MockRestServiceServer regionServer = MockRestServiceServer.bindTo(regionTemplate).build();
        UUID otherRegionId = UUID.fromString("33333333-3333-4333-8333-333333333333");

        DataPlaneClient routed = new DataPlaneClient(
                RestClient.builder(defaultTemplate).baseUrl("http://default-data-plane").build(),
                java.util.Map.of(
                        REGION_ID.toString(),
                        RestClient.builder(regionTemplate).baseUrl("http://region-east").build()));

        regionServer.expect(requestTo("http://region-east/api/v1/health"))
                .andExpect(method(HttpMethod.GET))
                .andExpect(header("X-Region-Id", REGION_ID.toString()))
                .andRespond(withSuccess("{\"status\":\"UP\"}", MediaType.APPLICATION_JSON));
        defaultServer.expect(requestTo(
                        "http://default-data-plane/api/v1/devices?page=1&pageSize=20"))
                .andRespond(withSuccess(
                        "{\"items\":[],\"page\":1,\"pageSize\":20,\"total\":0}",
                        MediaType.APPLICATION_JSON));

        assertThat(routed.getHealth(context(), TENANT_ID, REGION_ID))
                .containsEntry("status", "UP");
        assertThat(routed.listDevices(context(), TENANT_ID, otherRegionId, 1, 20, null, null).items())
                .isEmpty();

        regionServer.verify();
        defaultServer.verify();
    }

    // M3-01：路由配置合法解析并拒绝非法条目，避免多区域地址错配到错误区域。
    @Test
    void parsesRegionRoutesAndRejectsMalformedEntries() {
        UUID north = UUID.fromString("33333333-3333-4333-8333-333333333333");
        java.util.Map<String, String> routes = DataPlaneClient.parseRegionRoutes(
                " " + REGION_ID + "=http://region-east:8081; " + north + " = https://region-north:8443 ; ");
        assertThat(routes)
                .containsEntry(REGION_ID.toString(), "http://region-east:8081")
                .containsEntry(north.toString(), "https://region-north:8443");

        assertThat(DataPlaneClient.parseRegionRoutes(null)).isEmpty();
        assertThat(DataPlaneClient.parseRegionRoutes(" ; ")).isEmpty();
        assertThat(catchThrowableOfType(
                        () -> DataPlaneClient.parseRegionRoutes("region-east=http://region-east:8081"),
                        IllegalStateException.class))
                .isNotNull();
        assertThat(catchThrowableOfType(
                        () -> DataPlaneClient.parseRegionRoutes(REGION_ID + "=ftp://region-east:8081"),
                        IllegalStateException.class))
                .isNotNull();
        assertThat(catchThrowableOfType(
                        () -> DataPlaneClient.parseRegionRoutes(REGION_ID + "=region-east:8081"),
                        IllegalStateException.class))
                .isNotNull();
    }

    private static TenantContext contextWithoutRoles() {
        return new TenantContext(
                TENANT_ID, REGION_ID, "bob", Set.of(), "req-2", "JUnit");
    }

    private static TenantContext context() {
        return new TenantContext(
                TENANT_ID,
                REGION_ID,
                "alice",
                Set.of(Role.VIEWER, Role.AUDITOR),
                "req-1",
                "JUnit");
    }
}
