package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.BffUpstreamException;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.TenantContextFilter;
import java.time.Instant;
import java.util.List;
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
class FederationControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final UUID OTHER_TENANT = UUID.fromString("44444444-4444-4444-8444-444444444444");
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
        when(dataPlaneClient.queryFederation(any(), any(), any(), any(), any(), any(), any(), any()))
                .thenReturn(aggregate());
    }

    @Test
    void successfulAggregateQueryReturnsOnlyMetricsAndWritesAudit() {
        Instant start = Instant.parse("2026-12-01T00:00:00Z");
        Instant end = Instant.parse("2026-12-21T00:00:00Z");
        HttpHeaders headers = headers("OPERATOR");
        headers.setContentType(MediaType.APPLICATION_JSON);
        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/regions/" + REGION_ID + "/query",
                HttpMethod.POST,
                new HttpEntity<>("""
                        {"verdict":"fail","riskLevel":"high","ruleId":" R-1 ",
                         "startTime":"2026-12-01T00:00:00Z","endTime":"2026-12-21T00:00:00Z"}
                        """, headers),
                String.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody())
                .contains("\"total\":5")
                .contains("\"pass\":2")
                .contains("\"fail\":2")
                .contains("\"unknown\":1")
                .contains("\"byRiskLevel\"")
                .contains("\"ruleId\":\"R-1\"")
                .doesNotContain("deviceId")
                .doesNotContain("deviceIdHash")
                .doesNotContain("hostname")
                .doesNotContain("ipMasked")
                .doesNotContain("mac");
        verify(dataPlaneClient).queryFederation(
                any(), eq(TENANT_ID), eq(REGION_ID), eq("FAIL"), eq("HIGH"), eq("R-1"), eq(start), eq(end));
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("federation.query");
            assertThat(event.resource()).isEqualTo("region:" + REGION_ID);
            assertThat(event.actor()).isEqualTo("test-operator");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.afterState()).contains("total=5");
            assertThat(event.reason()).contains("verdict=FAIL").contains("ruleId=R-1");
        });
    }

    @Test
    void deviceDrilldownReturnsMaskedFieldsAndWritesAudit_FR_GOV_07() {
        when(dataPlaneClient.queryFederationDevices(any(), any(), any(), any()))
                .thenReturn(new DataPlaneClient.FederationDevicePage(
                        List.of(java.util.Map.of(
                                "deviceIdHash", "a".repeat(64),
                                "hostnameMasked", "fi***01",
                                "ipMasked", "192.0.***.***",
                                "macMasked", "00:00:5e:**:**:**",
                                "status", "ACTIVE",
                                "riskLevel", "HIGH")),
                        1,
                        20,
                        1L,
                        "cursor-next"));
        HttpHeaders headers = headers("OPERATOR");
        headers.setContentType(MediaType.APPLICATION_JSON);
        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/regions/" + REGION_ID + "/devices",
                HttpMethod.POST,
                new HttpEntity<>("""
                        {"verdict":"fail","riskLevel":"high","ruleId":"R-1",
                         "deviceGroup":"office","pageSize":20,
                         "fields":["deviceIdHash","hostnameMasked","ipMasked","macMasked"]}
                        """, headers),
                String.class);

        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(response.getBody())
                .contains("\"hostnameMasked\":\"fi***01\"")
                .contains("\"ipMasked\":\"192.0.***.***\"")
                .contains("\"nextCursor\":\"cursor-next\"")
                .doesNotContain("\"ip\":")
                .doesNotContain("\"mac\":")
                .doesNotContain("\"hostname\":");
        verify(dataPlaneClient).queryFederationDevices(any(), eq(TENANT_ID), eq(REGION_ID), any());
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("federation.devices");
            assertThat(event.resource()).isEqualTo("region:" + REGION_ID);
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.afterState()).contains("total=1");
            assertThat(event.reason()).contains("deviceGroup=office").contains("verdict=FAIL");
        });
    }

    @Test
    void deviceDrilldownRejectsUnauthorizedFieldsAndCrossScope_FR_GOV_07() {
        HttpHeaders headers = headers("OPERATOR");
        headers.setContentType(MediaType.APPLICATION_JSON);

        ResponseEntity<ApiError> fieldDenied = restTemplate.exchange(
                "/api/v1/regions/" + REGION_ID + "/devices",
                HttpMethod.POST,
                new HttpEntity<>("{\"fields\":[\"ipMasked\",\"ip\"]}", headers),
                ApiError.class);
        assertThat(fieldDenied.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(fieldDenied.getBody()).isNotNull();
        assertThat(fieldDenied.getBody().code()).isEqualTo("AUTHZ_403");
        verify(dataPlaneClient, never()).queryFederationDevices(any(), any(), any(), any());
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("access");
            assertThat(event.decision()).isEqualTo("DENY");
            assertThat(event.reason()).isEqualTo("FIELD_DENIED");
        });

        auditSink.clear();
        ResponseEntity<ApiError> crossRegion = restTemplate.exchange(
                "/api/v1/regions/" + OTHER_REGION + "/devices",
                HttpMethod.POST,
                new HttpEntity<>("{}", headers),
                ApiError.class);
        assertThat(crossRegion.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(crossRegion.getBody()).isNotNull();
        assertThat(crossRegion.getBody().code()).isEqualTo("AUTHZ_403");
        verify(dataPlaneClient, never()).queryFederationDevices(any(), any(), any(), any());

        auditSink.clear();
        HttpHeaders restricted = headers("OPERATOR");
        restricted.setContentType(MediaType.APPLICATION_JSON);
        restricted.set(TenantContextFilter.HEADER_DEVICE_GROUPS, "office");
        ResponseEntity<ApiError> crossGroup = restTemplate.exchange(
                "/api/v1/regions/" + REGION_ID + "/devices",
                HttpMethod.POST,
                new HttpEntity<>("{\"deviceGroup\":\"finance\"}", restricted),
                ApiError.class);
        assertThat(crossGroup.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(crossGroup.getBody()).isNotNull();
        assertThat(crossGroup.getBody().code()).isEqualTo("AUTHZ_403");
        verify(dataPlaneClient, never()).queryFederationDevices(any(), any(), any(), any());
    }

    @Test
    void crossRegionAndCrossTenantQueriesAreForbiddenAndAudited() {
        HttpHeaders headers = headers("OPERATOR");
        headers.setContentType(MediaType.APPLICATION_JSON);

        ResponseEntity<ApiError> crossRegion = restTemplate.exchange(
                "/api/v1/regions/" + OTHER_REGION + "/query",
                HttpMethod.POST,
                new HttpEntity<>("{}", headers),
                ApiError.class);
        assertThat(crossRegion.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(crossRegion.getBody()).isNotNull();
        assertThat(crossRegion.getBody().code()).isEqualTo("AUTHZ_403");
        verify(dataPlaneClient, never()).queryFederation(any(), any(), any(), any(), any(), any(), any(), any());
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("access");
            assertThat(event.decision()).isEqualTo("DENY");
            assertThat(event.reason()).isEqualTo("DATA_SCOPE_MISMATCH");
        });

        auditSink.clear();
        ResponseEntity<ApiError> crossTenant = restTemplate.exchange(
                "/api/v1/regions/" + REGION_ID + "/query?tenantId=" + OTHER_TENANT,
                HttpMethod.POST,
                new HttpEntity<>("{}", headers),
                ApiError.class);
        assertThat(crossTenant.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(crossTenant.getBody()).isNotNull();
        assertThat(crossTenant.getBody().code()).isEqualTo("AUTHZ_403");
        verify(dataPlaneClient, never()).queryFederation(any(), any(), any(), any(), any(), any(), any(), any());
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("access");
            assertThat(event.decision()).isEqualTo("DENY");
        });
    }

    @Test
    void invalidFiltersAndRequestBodiesAreRejectedWith422() {
        List<String> invalidBodies = List.of(
                "{\"verdict\":\"MAYBE\"}",
                "{\"riskLevel\":\"SEVERE\"}",
                "{\"ruleId\":\"" + "a".repeat(129) + "\"}",
                "{\"startTime\":\"2026-12-21\"}",
                "{\"endTime\":\"not-a-time\"}",
                "{\"startTime\":\"2026-12-22T00:00:00Z\",\"endTime\":\"2026-12-21T00:00:00Z\"}");
        for (String body : invalidBodies) {
            HttpHeaders headers = headers("OPERATOR");
            headers.setContentType(MediaType.APPLICATION_JSON);
            ResponseEntity<ApiError> response = restTemplate.exchange(
                    "/api/v1/regions/" + REGION_ID + "/query",
                    HttpMethod.POST,
                    new HttpEntity<>(body, headers),
                    ApiError.class);
            assertThat(response.getStatusCode().value()).as("body=%s", body).isEqualTo(422);
            assertThat(response.getBody()).isNotNull();
            assertThat(response.getBody().code()).isEqualTo("VAL_422");
        }
        verify(dataPlaneClient, never()).queryFederation(any(), any(), any(), any(), any(), any(), any(), any());
    }

    @Test
    void upstreamTimeoutAndUnavailableAreMappedTo504And503() {
        doThrow(new BffUpstreamException(
                        HttpStatus.GATEWAY_TIMEOUT, "TIMEOUT_504", "区域联邦查询超时"))
                .when(dataPlaneClient)
                .queryFederation(any(), any(), any(), any(), any(), any(), any(), any());

        ResponseEntity<ApiError> timeout = postQuery("{}");
        assertThat(timeout.getStatusCode()).isEqualTo(HttpStatus.GATEWAY_TIMEOUT);
        assertThat(timeout.getBody()).isNotNull();
        assertThat(timeout.getBody().code()).isEqualTo("TIMEOUT_504");
        assertThat(timeout.getBody().retryable()).isTrue();

        doThrow(new BffUpstreamException(
                        HttpStatus.SERVICE_UNAVAILABLE, "DEP_503", "区域联邦查询失败"))
                .when(dataPlaneClient)
                .queryFederation(any(), any(), any(), any(), any(), any(), any(), any());

        ResponseEntity<ApiError> unavailable = postQuery("{}");
        assertThat(unavailable.getStatusCode()).isEqualTo(HttpStatus.SERVICE_UNAVAILABLE);
        assertThat(unavailable.getBody()).isNotNull();
        assertThat(unavailable.getBody().code()).isEqualTo("DEP_503");
        assertThat(unavailable.getBody().retryable()).isTrue();
    }

    private ResponseEntity<ApiError> postQuery(String body) {
        HttpHeaders headers = headers("OPERATOR");
        headers.setContentType(MediaType.APPLICATION_JSON);
        return restTemplate.exchange(
                "/api/v1/regions/" + REGION_ID + "/query",
                HttpMethod.POST,
                new HttpEntity<>(body, headers),
                ApiError.class);
    }

    private static DataPlaneClient.FederationAggregate aggregate() {
        return new DataPlaneClient.FederationAggregate(
                TENANT_ID.toString(),
                REGION_ID.toString(),
                5,
                2,
                2,
                1,
                List.of(
                        new DataPlaneClient.RiskLevelCount("LOW", 2),
                        new DataPlaneClient.RiskLevelCount("MEDIUM", 0),
                        new DataPlaneClient.RiskLevelCount("HIGH", 2),
                        new DataPlaneClient.RiskLevelCount("CRITICAL", 1)),
                List.of(
                        new DataPlaneClient.RuleAggregate("R-1", "v1", 3, 1),
                        new DataPlaneClient.RuleAggregate("R-2", "v2", 2, 1)));
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", REGION_ID.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("X-Request-Id", "req-federation");
        headers.set("Idempotency-Key", "federation-test-" + IDEMPOTENCY_SEQ.incrementAndGet());
        return headers;
    }
}
