package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyMap;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.BffUpstreamException;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.bff.DataPlaneClient.AdmissionDHCPLease;
import com.tcgp.controlplane.bff.DataPlaneClient.AdmissionEventResult;
import com.tcgp.controlplane.bff.DataPlaneClient.AdmissionRestoreResult;
import com.tcgp.controlplane.bff.DataPlaneClient.AdmissionSessionView;
import com.tcgp.controlplane.bff.DataPlaneClient.AdmissionStatus;
import java.time.Instant;
import java.util.LinkedHashMap;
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

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class AdmissionControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final UUID OTHER_REGION_ID = UUID.fromString("33333333-3333-4333-8333-333333333333");
    private static final String DEVICE_HASH = "a".repeat(64);
    private static final Instant NOW = Instant.parse("2026-12-24T00:00:00Z");
    private static final AtomicInteger SEQ = new AtomicInteger();

    @Autowired
    private TestRestTemplate restTemplate;

    @Autowired
    private InMemoryAuditSink auditSink;

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    @BeforeEach
    void setUp() {
        auditSink.clear();
        AdmissionSessionView view = view("AUTHORIZED", "100", false);
        when(dataPlaneClient.getAdmissionStatus(any(), any(), any()))
                .thenReturn(new AdmissionStatus(
                        true, "simulator", TENANT_ID.toString(), REGION_ID.toString(),
                        "100", "999", 1,
                        new DataPlaneClient.AdmissionRadiusCoAStatus(2, 2, 0, 0),
                        new DataPlaneClient.AdmissionDHCPStatus(1, 0, 1, 0)));
        when(dataPlaneClient.getAdmissionSession(any(), any(), any(), any())).thenReturn(view);
        when(dataPlaneClient.ingestAdmissionEvent(any(), any(), any(), anyMap()))
                .thenReturn(new AdmissionEventResult(true, false, "", view, NOW));
        when(dataPlaneClient.restoreAdmissionSession(any(), any(), any(), any()))
                .thenReturn(new AdmissionRestoreResult(true, true, "", view, NOW));
    }

    @Test
    void statusAndSessionReadRequireReadPermissionAndAuditSessionView() {
        ResponseEntity<AdmissionStatus> status = restTemplate.exchange(
                "/api/v1/admission/status",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER", REGION_ID)),
                AdmissionStatus.class);
        assertThat(status.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(status.getBody()).isNotNull();
        assertThat(status.getBody().mode()).isEqualTo("simulator");
        assertThat(status.getBody().authorizedVlan()).isEqualTo("100");

        ResponseEntity<AdmissionSessionView> session = restTemplate.exchange(
                "/api/v1/admission/sessions/" + DEVICE_HASH,
                HttpMethod.GET,
                new HttpEntity<>(headers("AUDITOR", REGION_ID)),
                AdmissionSessionView.class);
        assertThat(session.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(session.getBody()).isNotNull();
        assertThat(session.getBody().state()).isEqualTo("AUTHORIZED");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("admission.session.view");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.afterState()).contains("state=AUTHORIZED").contains("vlan=100");
        });

        ResponseEntity<ApiError> invalidHash = restTemplate.exchange(
                "/api/v1/admission/sessions/not-a-hash",
                HttpMethod.GET,
                new HttpEntity<>(headers("AUDITOR", REGION_ID)),
                ApiError.class);
        assertThat(invalidHash.getStatusCode().value()).isEqualTo(422);
        assertThat(invalidHash.getBody()).isNotNull();
        assertThat(invalidHash.getBody().code()).isEqualTo("VAL_422");
    }

    @Test
    void eventIngestAndRestoreRequireExecutePermissionAndWriteAudit() {
        ResponseEntity<ApiError> forbidden = restTemplate.exchange(
                "/api/v1/admission/events",
                HttpMethod.POST,
                new HttpEntity<>(eventBody("evt-1", "DOT1X"), jsonHeaders("VIEWER", REGION_ID)),
                ApiError.class);
        assertThat(forbidden.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(forbidden.getBody()).isNotNull();
        assertThat(forbidden.getBody().code()).isEqualTo("AUTHZ_403");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("access");
            assertThat(event.decision()).isEqualTo("DENY");
        });
        auditSink.clear();

        ResponseEntity<AdmissionEventResult> ingested = restTemplate.exchange(
                "/api/v1/admission/events",
                HttpMethod.POST,
                new HttpEntity<>(eventBody("evt-2", "dot1x"), jsonHeaders("OPERATOR", REGION_ID)),
                AdmissionEventResult.class);
        assertThat(ingested.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(ingested.getBody()).isNotNull();
        assertThat(ingested.getBody().accepted()).isTrue();
        verify(dataPlaneClient).ingestAdmissionEvent(any(), eq(TENANT_ID), eq(REGION_ID), anyMap());
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("admission.event.ingest");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.afterState()).contains("eventId=evt-2").contains("method=DOT1X");
        });

        ResponseEntity<ApiError> invalidEvent = restTemplate.exchange(
                "/api/v1/admission/events",
                HttpMethod.POST,
                new HttpEntity<>(eventBody("evt-3", "LDAP"), jsonHeaders("OPERATOR", REGION_ID)),
                ApiError.class);
        assertThat(invalidEvent.getStatusCode().value()).isEqualTo(422);

        ResponseEntity<AdmissionRestoreResult> restored = restTemplate.exchange(
                "/api/v1/admission/sessions/" + DEVICE_HASH + ":restore",
                HttpMethod.POST,
                new HttpEntity<>(headers("OPERATOR", REGION_ID)),
                AdmissionRestoreResult.class);
        assertThat(restored.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(restored.getBody()).isNotNull();
        assertThat(restored.getBody().restored()).isTrue();
        verify(dataPlaneClient).restoreAdmissionSession(any(), eq(TENANT_ID), eq(REGION_ID), eq(DEVICE_HASH));
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("admission.session.restore");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.afterState()).contains("restored=true").contains("state=AUTHORIZED");
        });

        ResponseEntity<ApiError> auditorRestore = restTemplate.exchange(
                "/api/v1/admission/sessions/" + DEVICE_HASH + ":restore",
                HttpMethod.POST,
                new HttpEntity<>(headers("AUDITOR", REGION_ID)),
                ApiError.class);
        assertThat(auditorRestore.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
    }

    @Test
    void rejectedAdmissionEventIsAuditedAsDenyAndUpstreamScopeErrorsPropagate() {
        AdmissionSessionView rejected = view("REJECTED", "", true);
        when(dataPlaneClient.ingestAdmissionEvent(any(), any(), any(), anyMap()))
                .thenReturn(new AdmissionEventResult(false, false, "准入认证失败", rejected, NOW));
        ResponseEntity<AdmissionEventResult> response = restTemplate.exchange(
                "/api/v1/admission/events",
                HttpMethod.POST,
                new HttpEntity<>(eventBody("evt-4", "MAB"), jsonHeaders("OPERATOR", REGION_ID)),
                AdmissionEventResult.class);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().accepted()).isFalse();
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("admission.event.ingest");
            assertThat(event.decision()).isEqualTo("DENY");
            assertThat(event.reason()).contains("准入认证失败");
        });

        when(dataPlaneClient.getAdmissionSession(any(), eq(TENANT_ID), eq(OTHER_REGION_ID), any()))
                .thenThrow(new BffUpstreamException(
                        HttpStatus.FORBIDDEN, "AUTHZ_403", "下游拒绝访问"));
        ResponseEntity<ApiError> crossRegion = restTemplate.exchange(
                "/api/v1/admission/sessions/" + DEVICE_HASH,
                HttpMethod.GET,
                new HttpEntity<>(headers("ADMIN", OTHER_REGION_ID)),
                ApiError.class);
        assertThat(crossRegion.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(crossRegion.getBody()).isNotNull();
        assertThat(crossRegion.getBody().code()).isEqualTo("AUTHZ_403");
        verify(dataPlaneClient).getAdmissionSession(any(), eq(TENANT_ID), eq(OTHER_REGION_ID), eq(DEVICE_HASH));
    }

    private static AdmissionSessionView view(String state, String vlan, boolean blocked) {
        return new AdmissionSessionView(
                TENANT_ID.toString(),
                REGION_ID.toString(),
                DEVICE_HASH,
                "adm-session-1",
                "DOT1X",
                "nas-sim",
                state,
                vlan,
                new AdmissionDHCPLease(blocked ? "BLOCKED" : "NONE", blocked, "", null),
                true,
                NOW,
                NOW,
                1);
    }

    private static Map<String, Object> eventBody(String eventId, String method) {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("eventId", eventId);
        body.put("method", method);
        body.put("deviceIdHash", DEVICE_HASH);
        body.put("nasId", "nas-sim");
        return body;
    }

    private static HttpHeaders headers(String roles, UUID regionId) {
        HttpHeaders headers = new HttpHeaders();
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", regionId.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("X-Request-Id", "req-admission-" + SEQ.get());
        headers.set("Idempotency-Key", "admission-test-" + SEQ.incrementAndGet());
        return headers;
    }

    private static HttpHeaders jsonHeaders(String roles, UUID regionId) {
        HttpHeaders headers = headers(roles, regionId);
        headers.setContentType(MediaType.APPLICATION_JSON);
        return headers;
    }
}
