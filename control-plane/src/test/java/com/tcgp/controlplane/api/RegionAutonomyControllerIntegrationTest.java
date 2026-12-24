package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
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
import org.springframework.http.ResponseEntity;
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import org.springframework.test.context.bean.override.mockito.MockitoSpyBean;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class RegionAutonomyControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final UUID OTHER_REGION = UUID.fromString("55555555-5555-4555-8555-555555555555");
    private static final AtomicInteger IDEMPOTENCY_SEQ = new AtomicInteger();

    @Autowired
    private TestRestTemplate restTemplate;

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    @MockitoSpyBean(name = "auditChainSink")
    private InMemoryAuditSink auditSink;

    @BeforeEach
    void setUp() {
        auditSink.clear();
        when(dataPlaneClient.getAutonomyStatus(any(), any(), any())).thenReturn(statusResponse());
        when(dataPlaneClient.reconcileAutonomy(any(), any(), any())).thenReturn(reportResponse());
        when(dataPlaneClient.confirmAutonomyConflict(any(), any(), any(), eq("R-1")))
                .thenReturn(Map.of(
                        "diff", Map.of(
                                "ruleId", "R-1",
                                "kind", "CONFLICT",
                                "desiredVersion", 1,
                                "actualVersion", 2,
                                "requiresManualConfirm", true),
                        "status", "CONFIRMED",
                        "confirmedBy", "test-admin",
                        "confirmedAt", "2026-12-24T00:00:00Z"));
    }

    @Test
    void diffCsvExportReturnsTextAndWritesAudit() {
        when(dataPlaneClient.exportAutonomyDiff(any(), eq(TENANT_ID), eq(REGION_ID)))
                .thenReturn("tenantId,regionId,state,desiredVersion,actualVersion\n"
                        + TENANT_ID + "," + REGION_ID + ",OUT_OF_SYNC,7,6\n");
        HttpHeaders viewerHeaders = headers("VIEWER");
        viewerHeaders.setAccept(List.of(org.springframework.http.MediaType.parseMediaType("text/csv")));
        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/regions/" + REGION_ID + "/autonomy/diff",
                HttpMethod.GET,
                new HttpEntity<>(viewerHeaders),
                String.class);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getHeaders().getContentType().toString()).contains("text/csv");
        assertThat(response.getHeaders().getFirst(HttpHeaders.CONTENT_DISPOSITION))
                .contains("attachment");
        assertThat(response.getBody()).contains("OUT_OF_SYNC,7,6");
        verify(dataPlaneClient).exportAutonomyDiff(any(), eq(TENANT_ID), eq(REGION_ID));
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("autonomy.diff.export");
            assertThat(event.resource()).isEqualTo("region:" + REGION_ID);
            assertThat(event.decision()).isEqualTo("ALLOW");
        });

        ResponseEntity<String> crossRegion = restTemplate.exchange(
                "/api/v1/regions/" + OTHER_REGION + "/autonomy/diff",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(crossRegion.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(crossRegion.getBody()).contains("AUTHZ_403");
        verify(dataPlaneClient, never()).exportAutonomyDiff(any(), any(), eq(OTHER_REGION));
    }

    @Test
    void statusReturnsAggregateReportAndCrossRegionIsForbiddenAndAudited() {
        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/regions/" + REGION_ID + "/autonomy/status",
                HttpMethod.GET,
                new HttpEntity<>(headers("OPERATOR")),
                String.class);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody())
                .contains("\"state\":\"ONLINE\"")
                .contains("\"cachedVersion\":7")
                .contains("\"pendingConflicts\"");

        ResponseEntity<ApiError> crossRegion = restTemplate.exchange(
                "/api/v1/regions/" + OTHER_REGION + "/autonomy/status",
                HttpMethod.GET,
                new HttpEntity<>(headers("OPERATOR")),
                ApiError.class);
        assertThat(crossRegion.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(crossRegion.getBody()).isNotNull();
        assertThat(crossRegion.getBody().code()).isEqualTo("AUTHZ_403");
        verify(dataPlaneClient, never()).getAutonomyStatus(any(), any(), eq(OTHER_REGION));
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("access");
            assertThat(event.decision()).isEqualTo("DENY");
        });
    }

    @Test
    void operatorCannotReconcileButAdminCanAndAuditIsWritten() {
        HttpHeaders operatorHeaders = headers("OPERATOR");
        ResponseEntity<ApiError> forbidden = restTemplate.exchange(
                "/api/v1/regions/" + REGION_ID + "/autonomy/reconcile",
                HttpMethod.POST,
                new HttpEntity<>(operatorHeaders),
                ApiError.class);
        assertThat(forbidden.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        verify(dataPlaneClient, never()).reconcileAutonomy(any(), any(), any());

        auditSink.clear();
        HttpHeaders adminHeaders = headers("ADMIN");
        ResponseEntity<String> ok = restTemplate.exchange(
                "/api/v1/regions/" + REGION_ID + "/autonomy/reconcile",
                HttpMethod.POST,
                new HttpEntity<>(adminHeaders),
                String.class);
        assertThat(ok.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(ok.getBody()).contains("\"state\":\"ONLINE\"").contains("\"inSync\":true");
        verify(dataPlaneClient).reconcileAutonomy(any(), eq(TENANT_ID), eq(REGION_ID));
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("autonomy.reconcile");
            assertThat(event.resource()).isEqualTo("region:" + REGION_ID);
            assertThat(event.actor()).isEqualTo("test-admin");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.afterState()).contains("state=ONLINE");
        });
    }

    @Test
    void adminCanConfirmConflictAndInvalidRuleIdIsRejected() {
        HttpHeaders headers = headers("ADMIN");
        ResponseEntity<String> confirmed = restTemplate.exchange(
                "/api/v1/regions/" + REGION_ID + "/autonomy/conflicts/R-1:confirm",
                HttpMethod.POST,
                new HttpEntity<>(headers),
                String.class);
        assertThat(confirmed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(confirmed.getBody()).contains("\"status\":\"CONFIRMED\"");
        verify(dataPlaneClient).confirmAutonomyConflict(any(), eq(TENANT_ID), eq(REGION_ID), eq("R-1"));
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("autonomy.conflict.confirm");
            assertThat(event.resource()).isEqualTo("rule:R-1");
            assertThat(event.afterState()).contains("status=CONFIRMED");
        });

        HttpHeaders invalidHeaders = headers("ADMIN");
        ResponseEntity<ApiError> invalid = restTemplate.exchange(
                "/api/v1/regions/" + REGION_ID + "/autonomy/conflicts/" + "a".repeat(129) + ":confirm",
                HttpMethod.POST,
                new HttpEntity<>(invalidHeaders),
                ApiError.class);
        assertThat(invalid.getStatusCode().value()).isEqualTo(422);
        assertThat(invalid.getBody()).isNotNull();
        assertThat(invalid.getBody().code()).isEqualTo("VAL_422");
    }

    private static Map<String, Object> statusResponse() {
        return Map.of(
                "tenantId", TENANT_ID.toString(),
                "regionId", REGION_ID.toString(),
                "state", "ONLINE",
                "report", reportResponse(),
                "cachedVersion", 7,
                "pendingConflicts", List.of(),
                "bufferedEvents", 0);
    }

    private static Map<String, Object> reportResponse() {
        return Map.ofEntries(
                Map.entry("tenantId", TENANT_ID.toString()),
                Map.entry("regionId", REGION_ID.toString()),
                Map.entry("state", "ONLINE"),
                Map.entry("desiredVersion", 7),
                Map.entry("actualVersion", 7),
                Map.entry("cachedVersion", 7),
                Map.entry("inSync", true),
                Map.entry("diffs", List.of()),
                Map.entry("consecutiveFailures", 0),
                Map.entry("offlineDuration", 0),
                Map.entry("alertRaised", false));
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", REGION_ID.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("X-Request-Id", "req-autonomy");
        headers.set("Idempotency-Key", "autonomy-test-" + IDEMPOTENCY_SEQ.incrementAndGet());
        return headers;
    }
}
