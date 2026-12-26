package com.tcgp.controlplane.security;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.api.ApiError;
import com.tcgp.controlplane.api.DeviceController.DeviceListResponse;
import com.tcgp.controlplane.api.HealthResponse;
import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import java.time.Instant;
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
import org.springframework.http.ResponseEntity;
import org.springframework.test.context.bean.override.mockito.MockitoBean;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class TenantIsolationIntegrationTest {

    private static final UUID TENANT_A = UUID.fromString("11111111-1111-1111-1111-111111111111");
    private static final UUID TENANT_B = UUID.fromString("22222222-2222-2222-2222-222222222222");
    private static final UUID REGION_A = UUID.fromString("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa");
    private static final UUID REGION_B = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");

    @Autowired
    private TestRestTemplate restTemplate;

    @Autowired
    private InMemoryAuditSink auditSink;

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    @BeforeEach
    void clearAudit() {
        auditSink.clear();
        when(dataPlaneClient.listDevices(any(), any(), any(), anyInt(), anyInt(), any(), any()))
                .thenReturn(new DataPlaneClient.DataPlanePage<>(List.of(), 1, 20, 0));
    }

    @Test
    void missingTenantContextIsRejectedWithBadRequest() {
        ResponseEntity<ApiError> response =
                restTemplate.exchange(
                        "/api/v1/devices",
                        HttpMethod.GET,
                        new HttpEntity<>(headers(null, REGION_A.toString(), "ADMIN")),
                        ApiError.class);

        assertThat(response.getStatusCode().value()).isEqualTo(422);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("TENANT_CONTEXT_REQUIRED");
    }

    @Test
    void missingRegionContextIsRejectedWithBadRequest() {
        ResponseEntity<ApiError> response =
                restTemplate.exchange(
                        "/api/v1/devices",
                        HttpMethod.GET,
                        new HttpEntity<>(headers(TENANT_A.toString(), null, "ADMIN")),
                        ApiError.class);

        assertThat(response.getStatusCode().value()).isEqualTo(422);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("TENANT_CONTEXT_REQUIRED");
    }

    @Test
    void malformedTenantContextIsRejectedWithBadRequest() {
        ResponseEntity<ApiError> response =
                restTemplate.exchange(
                        "/api/v1/devices",
                        HttpMethod.GET,
                        new HttpEntity<>(headers("not-a-uuid", REGION_A.toString(), "ADMIN")),
                        ApiError.class);

        assertThat(response.getStatusCode().value()).isEqualTo(422);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("TENANT_CONTEXT_INVALID");
    }

    @Test
    void adminCanListDevicesWithinOwnScope() {
        ResponseEntity<DeviceListResponse> response =
                restTemplate.exchange(
                        "/api/v1/devices",
                        HttpMethod.GET,
                        new HttpEntity<>(headers(TENANT_A.toString(), REGION_A.toString(), "ADMIN")),
                        DeviceListResponse.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().tenantId()).isEqualTo(TENANT_A);
        assertThat(response.getBody().regionId()).isEqualTo(REGION_A);
        assertThat(response.getBody().items()).isEmpty();        assertThat(auditSink.events()).isEmpty();
    }

    @Test
    void viewerCanReadDevices() {
        ResponseEntity<DeviceListResponse> response =
                restTemplate.exchange(
                        "/api/v1/devices",
                        HttpMethod.GET,
                        new HttpEntity<>(headers(TENANT_A.toString(), REGION_A.toString(), "VIEWER")),
                        DeviceListResponse.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
    }

    @Test
    void requestWithoutRolesIsForbidden() {
        ResponseEntity<ApiError> response =
                restTemplate.exchange(
                        "/api/v1/devices",
                        HttpMethod.GET,
                        new HttpEntity<>(headers(TENANT_A.toString(), REGION_A.toString(), null)),
                        ApiError.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("AUTHZ_403");
        assertThat(auditSink.events()).singleElement()
                .extracting(AuditEvent::reason)
                .isEqualTo(AccessDeniedException.PERMISSION_DENIED);
    }

    @Test
    void sameTenantCrossRegionIsForbiddenAndAudited() {
        ResponseEntity<ApiError> response =
                restTemplate.exchange(
                        "/api/v1/devices?regionId=" + REGION_B,
                        HttpMethod.GET,
                        new HttpEntity<>(headers(TENANT_A.toString(), REGION_A.toString(), "VIEWER")),
                        ApiError.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("AUTHZ_403");

        assertThat(auditSink.events()).singleElement().satisfies(event -> {
            assertThat(event.tenantId()).isEqualTo(TENANT_A);
            assertThat(event.regionId()).isEqualTo(REGION_A);
            assertThat(event.resource()).isEqualTo("device:read");
            assertThat(event.decision()).isEqualTo("DENY");
            assertThat(event.reason()).isEqualTo(AccessDeniedException.DATA_SCOPE_MISMATCH);
        });
    }

    @Test
    void crossTenantAccessIsForbiddenAndAudited() {
        ResponseEntity<ApiError> response =
                restTemplate.exchange(
                        "/api/v1/devices?tenantId=" + TENANT_B,
                        HttpMethod.GET,
                        new HttpEntity<>(headers(TENANT_A.toString(), REGION_A.toString(), "ADMIN")),
                        ApiError.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("AUTHZ_403");

        assertThat(auditSink.events()).singleElement().satisfies(event -> {
            assertThat(event.tenantId()).isEqualTo(TENANT_A);
            assertThat(event.reason()).isEqualTo(AccessDeniedException.DATA_SCOPE_MISMATCH);
            assertThat(event.actor()).isEqualTo("dev-user");
        });
    }

    @Test
    void traceParentIsPropagatedToResponseAndAudit() {
        String traceId = "4bf92f3577b34da6a3ce929d0e0e4736";
        HttpHeaders headers = headers(TENANT_A.toString(), REGION_A.toString(), "VIEWER");
        headers.set(TenantContextFilter.HEADER_TRACE_PARENT,
                "00-" + traceId + "-00f067aa0ba902b7-01");
        headers.set(TenantContextFilter.HEADER_REQUEST_ID, "legacy-request-id");

        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/devices?tenantId=" + TENANT_B,
                HttpMethod.GET,
                new HttpEntity<>(headers),
                String.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(response.getHeaders().getFirst(TenantContextFilter.HEADER_TRACE_ID))
                .isEqualTo(traceId);
        assertThat(auditSink.events()).singleElement()
                .extracting(AuditEvent::requestId)
                .isEqualTo(traceId);
    }

    @Test
    void xTraceIdIsUsedWhenTraceParentIsAbsent() {
        String traceId = "5bf92f3577b34da6a3ce929d0e0e4737";
        HttpHeaders headers = headers(TENANT_A.toString(), REGION_A.toString(), "VIEWER");
        headers.set(TenantContextFilter.HEADER_TRACE_ID, traceId);

        ResponseEntity<DeviceListResponse> response = restTemplate.exchange(
                "/api/v1/devices",
                HttpMethod.GET,
                new HttpEntity<>(headers),
                DeviceListResponse.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getHeaders().getFirst(TenantContextFilter.HEADER_TRACE_ID))
                .isEqualTo(traceId);
    }

    @Test
    void invalidTraceIdFallsBackToRequestId() {
        HttpHeaders headers = headers(TENANT_A.toString(), REGION_A.toString(), "VIEWER");
        headers.set(TenantContextFilter.HEADER_TRACE_PARENT, "not-a-traceparent");
        headers.set(TenantContextFilter.HEADER_TRACE_ID, "invalid");
        headers.set(TenantContextFilter.HEADER_REQUEST_ID, "fallback-request");

        ResponseEntity<DeviceListResponse> response = restTemplate.exchange(
                "/api/v1/devices",
                HttpMethod.GET,
                new HttpEntity<>(headers),
                DeviceListResponse.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getHeaders().getFirst(TenantContextFilter.HEADER_TRACE_ID))
                .isEqualTo("fallback-request");
    }

    @Test
    void crossDeviceGroupListIsForbiddenAndAudited_FR_GOV_01() {
        HttpHeaders headers = headers(TENANT_A.toString(), REGION_A.toString(), "VIEWER");
        headers.set(TenantContextFilter.HEADER_DEVICE_GROUPS, "office");

        ResponseEntity<ApiError> response = restTemplate.exchange(
                "/api/v1/devices?deviceGroup=finance",
                HttpMethod.GET,
                new HttpEntity<>(headers),
                ApiError.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("AUTHZ_403");
        assertThat(auditSink.events()).singleElement().satisfies(event -> {
            assertThat(event.resource()).isEqualTo("device:read");
            assertThat(event.decision()).isEqualTo("DENY");
            assertThat(event.reason()).isEqualTo(AccessDeniedException.DEVICE_GROUP_DENIED);
        });
    }

    @Test
    void allowedDeviceGroupFilterIsForwardedToDataPlane_FR_GOV_01() {
        HttpHeaders headers = headers(TENANT_A.toString(), REGION_A.toString(), "VIEWER");
        headers.set(TenantContextFilter.HEADER_DEVICE_GROUPS, "office,lab");
        when(dataPlaneClient.listDevices(
                        any(), any(), any(), anyInt(), anyInt(), any(), any(), eq("office")))
                .thenReturn(new DataPlaneClient.DataPlanePage<>(List.of(), 1, 20, 0));

        ResponseEntity<DeviceListResponse> response = restTemplate.exchange(
                "/api/v1/devices?deviceGroup=office",
                HttpMethod.GET,
                new HttpEntity<>(headers),
                DeviceListResponse.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        verify(dataPlaneClient).listDevices(
                any(), any(), any(), anyInt(), anyInt(), any(), any(), eq("office"));
    }

    @Test
    void restrictedSubjectWithoutExplicitGroupKeepsCompatibleListing_FR_GOV_01() {
        HttpHeaders headers = headers(TENANT_A.toString(), REGION_A.toString(), "VIEWER");
        headers.set(TenantContextFilter.HEADER_DEVICE_GROUPS, "office");

        ResponseEntity<DeviceListResponse> response = restTemplate.exchange(
                "/api/v1/devices",
                HttpMethod.GET,
                new HttpEntity<>(headers),
                DeviceListResponse.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(auditSink.events()).isEmpty();
    }

    @Test
    void malformedDeviceGroupsHeaderIsRejected_FR_GOV_01() {
        HttpHeaders headers = headers(TENANT_A.toString(), REGION_A.toString(), "VIEWER");
        headers.set(TenantContextFilter.HEADER_DEVICE_GROUPS, "bad group");

        ResponseEntity<ApiError> response = restTemplate.exchange(
                "/api/v1/devices",
                HttpMethod.GET,
                new HttpEntity<>(headers),
                ApiError.class);

        assertThat(response.getStatusCode().value()).isEqualTo(422);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("TENANT_CONTEXT_INVALID");
    }

    @Test
    void crossDeviceGroupDetailIsForbiddenAndAudited_FR_GOV_01() {
        when(dataPlaneClient.getComplianceResult(any(), any(), any(), eq("r1")))
                .thenReturn(new DataPlaneClient.ComplianceResult(
                        "r1",
                        TENANT_A.toString(),
                        REGION_A.toString(),
                        "a".repeat(64),
                        "FAIL",
                        "HIGH",
                        0.9,
                        "R-1",
                        "v1",
                        List.of(),
                        Instant.parse("2026-12-21T00:00:00Z"),
                        false,
                        null,
                        null,
                        null,
                        null,
                        null,
                        "finance"));
        HttpHeaders headers = headers(TENANT_A.toString(), REGION_A.toString(), "VIEWER");
        headers.set(TenantContextFilter.HEADER_DEVICE_GROUPS, "office");

        ResponseEntity<ApiError> response = restTemplate.exchange(
                "/api/v1/compliance-results/r1",
                HttpMethod.GET,
                new HttpEntity<>(headers),
                ApiError.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().code()).isEqualTo("AUTHZ_403");
        assertThat(auditSink.events()).singleElement().satisfies(event -> {
            assertThat(event.decision()).isEqualTo("DENY");
            assertThat(event.reason()).isEqualTo(AccessDeniedException.DEVICE_GROUP_DENIED);
        });
    }

    @Test
    void healthEndpointWorksWithoutTenantContext() {
        ResponseEntity<HealthResponse> response =
                restTemplate.getForEntity("/api/v1/health", HealthResponse.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).isNotNull();
        assertThat(response.getBody().status()).isEqualTo("UP");
    }

    @Test
    void actuatorHealthWorksWithoutTenantContextAndHidesDetails() {
        ResponseEntity<String> response = restTemplate.getForEntity("/actuator/health", String.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody()).contains("\"status\":\"UP\"");
        assertThat(response.getBody()).doesNotContain("components", "details");
    }

    @Test
    void sensitiveActuatorEndpointsAreNotExposed() {
        ResponseEntity<String> env = restTemplate.getForEntity("/actuator/env", String.class);
        ResponseEntity<String> beans = restTemplate.getForEntity("/actuator/beans", String.class);
        ResponseEntity<String> configprops =
                restTemplate.getForEntity("/actuator/configprops", String.class);

        assertThat(env.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        assertThat(beans.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        assertThat(configprops.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
    }

    private static HttpHeaders headers(String tenantId, String regionId, String roles) {
        HttpHeaders headers = new HttpHeaders();
        if (tenantId != null) {
            headers.set(TenantContextFilter.HEADER_TENANT, tenantId);
        }
        if (regionId != null) {
            headers.set(TenantContextFilter.HEADER_REGION, regionId);
        }
        if (roles != null) {
            headers.set(TenantContextFilter.HEADER_ROLES, roles);
        }
        return headers;
    }
}
