package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.BffUpstreamException;
import com.tcgp.controlplane.bff.DataPlaneClient;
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
import org.springframework.test.context.bean.override.mockito.MockitoSpyBean;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class AlertMaintenanceWindowControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final AtomicInteger SEQ = new AtomicInteger();

    @Autowired
    private TestRestTemplate restTemplate;

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    @MockitoSpyBean(name = "auditChainSink")
    private InMemoryAuditSink auditSink;

    @BeforeEach
    void setUp() {
        auditSink.clear();
    }

    @Test
    void listCreateDeleteRequirePermissionsValidateAndAudit() {
        Map<String, Object> window = new LinkedHashMap<>();
        window.put("windowId", "mw-0123456789abcdef");
        window.put("name", "CHG-2026-020 区域维护");
        window.put("startsAt", "2026-12-24T09:00:00Z");
        window.put("endsAt", "2026-12-24T11:00:00Z");
        window.put("sources", List.of("CAPACITY"));
        window.put("levels", List.of("HIGH"));
        window.put("kinds", List.of("INGEST_DEAD_LETTER"));
        window.put("note", "变更窗口");
        window.put("createdBy", "operator-1");
        when(dataPlaneClient.listAlertMaintenanceWindows(any(), eq(TENANT_ID), eq(REGION_ID)))
                .thenReturn(Map.of("items", List.of(window), "total", 1));

        ResponseEntity<String> listed = restTemplate.exchange(
                "/api/v1/alert-maintenance-windows",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(listed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(listed.getBody()).contains("mw-0123456789abcdef").contains("CHG-2026-020");
        verify(dataPlaneClient).listAlertMaintenanceWindows(any(), eq(TENANT_ID), eq(REGION_ID));

        Map<String, Object> body = new LinkedHashMap<>();
        body.put("name", "CHG-2026-020 区域维护");
        body.put("startsAt", "2026-12-24T09:00:00Z");
        body.put("endsAt", "2026-12-24T11:00:00Z");
        body.put("sources", List.of("CAPACITY"));
        body.put("levels", List.of("HIGH"));
        body.put("kinds", List.of("INGEST_DEAD_LETTER"));
        body.put("note", "变更窗口");
        @SuppressWarnings("unchecked")
        org.mockito.ArgumentCaptor<Map<String, Object>> bodyCaptor =
                org.mockito.ArgumentCaptor.forClass(Map.class);
        when(dataPlaneClient.createAlertMaintenanceWindow(
                        any(), eq(TENANT_ID), eq(REGION_ID), bodyCaptor.capture()))
                .thenReturn(window);
        ResponseEntity<String> created = restTemplate.exchange(
                "/api/v1/alert-maintenance-windows",
                HttpMethod.POST,
                new HttpEntity<>(body, jsonHeaders("OPERATOR")),
                String.class);
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        assertThat(created.getBody()).contains("mw-0123456789abcdef");
        assertThat(bodyCaptor.getValue())
                .containsEntry("name", "CHG-2026-020 区域维护")
                .containsEntry("startsAt", "2026-12-24T09:00:00Z")
                .containsEntry("endsAt", "2026-12-24T11:00:00Z")
                .containsEntry("note", "变更窗口");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("alert.maintenance_window.create");
            assertThat(event.resource()).isEqualTo("alert-maintenance-window:mw-0123456789abcdef");
            assertThat(event.afterState()).contains("name=CHG-2026-020 区域维护")
                    .contains("sources=1").contains("levels=1").contains("kinds=1");
        });

        ResponseEntity<String> viewerDenied = restTemplate.exchange(
                "/api/v1/alert-maintenance-windows",
                HttpMethod.POST,
                new HttpEntity<>(body, jsonHeaders("VIEWER")),
                String.class);
        assertThat(viewerDenied.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(viewerDenied.getBody()).contains("AUTHZ_403");

        ResponseEntity<String> missingEnd = restTemplate.exchange(
                "/api/v1/alert-maintenance-windows",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("name", "x", "startsAt", "2026-12-24T09:00:00Z"),
                        jsonHeaders("OPERATOR")),
                String.class);
        assertThat(missingEnd.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<String> badOrder = restTemplate.exchange(
                "/api/v1/alert-maintenance-windows",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("name", "x",
                        "startsAt", "2026-12-24T11:00:00Z",
                        "endsAt", "2026-12-24T09:00:00Z"), jsonHeaders("OPERATOR")),
                String.class);
        assertThat(badOrder.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<String> tooLong = restTemplate.exchange(
                "/api/v1/alert-maintenance-windows",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("name", "x",
                        "startsAt", "2026-12-24T09:00:00Z",
                        "endsAt", "2027-02-24T09:00:00Z"), jsonHeaders("OPERATOR")),
                String.class);
        assertThat(tooLong.getStatusCode().value()).isEqualTo(422);

        when(dataPlaneClient.deleteAlertMaintenanceWindow(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq("mw-0123456789abcdef")))
                .thenReturn(Map.of("deleted", true, "windowId", "mw-0123456789abcdef"));
        ResponseEntity<String> deleted = restTemplate.exchange(
                "/api/v1/alert-maintenance-windows/mw-0123456789abcdef",
                HttpMethod.DELETE,
                new HttpEntity<>(headers("ADMIN")),
                String.class);
        assertThat(deleted.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(deleted.getBody()).contains("\"deleted\":true");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("alert.maintenance_window.delete");
            assertThat(event.resource()).isEqualTo("alert-maintenance-window:mw-0123456789abcdef");
        });

        ResponseEntity<String> deleteForbidden = restTemplate.exchange(
                "/api/v1/alert-maintenance-windows/mw-0123456789abcdef",
                HttpMethod.DELETE,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(deleteForbidden.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        ResponseEntity<String> badId = restTemplate.exchange(
                "/api/v1/alert-maintenance-windows/bad%20id",
                HttpMethod.DELETE,
                new HttpEntity<>(headers("ADMIN")),
                String.class);
        assertThat(badId.getStatusCode().value()).isEqualTo(422);

        when(dataPlaneClient.deleteAlertMaintenanceWindow(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq("mw-missing")))
                .thenThrow(new BffUpstreamException(HttpStatus.NOT_FOUND, "RES_404", "请求的资源不存在"));
        ResponseEntity<String> missing = restTemplate.exchange(
                "/api/v1/alert-maintenance-windows/mw-missing",
                HttpMethod.DELETE,
                new HttpEntity<>(headers("ADMIN")),
                String.class);
        assertThat(missing.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        assertThat(missing.getBody()).contains("RES_404");
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", REGION_ID.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("Idempotency-Key", "mw-test-" + SEQ.incrementAndGet());
        return headers;
    }

    private static HttpHeaders jsonHeaders(String roles) {
        HttpHeaders headers = headers(roles);
        headers.setContentType(MediaType.APPLICATION_JSON);
        return headers;
    }
}
