package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.argThat;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.BffUpstreamException;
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
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import org.springframework.test.context.bean.override.mockito.MockitoSpyBean;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class IdentityConflictControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final String CONFLICT_ID = "77777777-7777-4777-8777-777777777777";
    private static final String DEVICE_HASH = "a".repeat(64);
    private static final String OTHER_HASH = "b".repeat(64);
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
    void identityConflictListResolvePermissionsValidationAndAudit() {
        Map<String, Object> conflict = Map.ofEntries(
                Map.entry("conflictId", CONFLICT_ID),
                Map.entry("tenantId", TENANT_ID.toString()),
                Map.entry("regionId", REGION_ID.toString()),
                Map.entry("deviceIdHash", DEVICE_HASH),
                Map.entry("conflictingDeviceIdHash", OTHER_HASH),
                Map.entry("field", "hostname"),
                Map.entry("valueMasked", "sha***ost"),
                Map.entry("source", "controller-1"),
                Map.entry("weight", 1.0),
                Map.entry("observedAt", "2026-12-24T12:00:00Z"),
                Map.entry("status", "OPEN"),
                Map.entry("note", ""),
                Map.entry("createdAt", "2026-12-24T12:00:00Z"));
        when(dataPlaneClient.listIdentityConflicts(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq("OPEN")))
                .thenReturn(Map.of("items", List.of(conflict)));

        ResponseEntity<String> listed = restTemplate.exchange(
                "/api/v1/identity-conflicts?status=open",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(listed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(listed.getBody()).contains(CONFLICT_ID).contains("sha***ost")
                .doesNotContain("shared-host");

        ResponseEntity<String> badStatus = restTemplate.exchange(
                "/api/v1/identity-conflicts?status=BAD",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(badStatus.getStatusCode().value()).isEqualTo(422);

        Map<String, Object> resolveBody = Map.of("decision", "confirmed", "note", "确认归属新设备");
        ResponseEntity<String> viewerResolve = restTemplate.exchange(
                "/api/v1/identity-conflicts/" + CONFLICT_ID + "/resolve",
                HttpMethod.POST,
                new HttpEntity<>(resolveBody, headers("VIEWER")),
                String.class);
        assertThat(viewerResolve.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(viewerResolve.getBody()).contains("AUTHZ_403");

        ResponseEntity<String> badId = restTemplate.exchange(
                "/api/v1/identity-conflicts/not-a-uuid/resolve",
                HttpMethod.POST,
                new HttpEntity<>(resolveBody, headers("OPERATOR")),
                String.class);
        assertThat(badId.getStatusCode().value()).isEqualTo(422);

        Map<String, Object> resolvedConflict = Map.ofEntries(
                Map.entry("conflictId", CONFLICT_ID),
                Map.entry("tenantId", TENANT_ID.toString()),
                Map.entry("regionId", REGION_ID.toString()),
                Map.entry("deviceIdHash", DEVICE_HASH),
                Map.entry("conflictingDeviceIdHash", OTHER_HASH),
                Map.entry("field", "hostname"),
                Map.entry("valueMasked", "sha***ost"),
                Map.entry("source", "controller-1"),
                Map.entry("weight", 1.0),
                Map.entry("observedAt", "2026-12-24T12:00:00Z"),
                Map.entry("status", "CONFIRMED"),
                Map.entry("note", "确认归属新设备"),
                Map.entry("resolvedBy", "test-operator"),
                Map.entry("resolvedAt", "2026-12-24T12:05:00Z"),
                Map.entry("createdAt", "2026-12-24T12:00:00Z"));
        when(dataPlaneClient.resolveIdentityConflict(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq(CONFLICT_ID),
                        argThat(body -> "CONFIRMED".equals(body.get("decision"))
                                && "确认归属新设备".equals(body.get("note")))))
                .thenReturn(resolvedConflict);
        ResponseEntity<String> resolved = restTemplate.exchange(
                "/api/v1/identity-conflicts/" + CONFLICT_ID + "/resolve",
                HttpMethod.POST,
                new HttpEntity<>(resolveBody, headers("OPERATOR")),
                String.class);
        assertThat(resolved.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(resolved.getBody()).contains("\"status\":\"CONFIRMED\"")
                .contains("确认归属新设备");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("identity.conflict.resolve");
            assertThat(event.resource()).isEqualTo("identity-conflict:" + CONFLICT_ID);
            assertThat(event.afterState()).contains("decision=CONFIRMED")
                    .contains("status=CONFIRMED")
                    .contains("field=hostname")
                    .contains("deviceIdHash=" + DEVICE_HASH)
                    .contains("conflictingDeviceIdHash=" + OTHER_HASH)
                    .contains("note=确认归属新设备");
        });

        for (Map<String, Object> invalid : List.of(
                Map.<String, Object>of("decision", "MAYBE"),
                Map.<String, Object>of("decision", ""),
                Map.<String, Object>of(),
                Map.<String, Object>of("decision", "CONFIRMED", "note", "n".repeat(513)))) {
            ResponseEntity<String> rejected = restTemplate.exchange(
                    "/api/v1/identity-conflicts/" + CONFLICT_ID + "/resolve",
                    HttpMethod.POST,
                    new HttpEntity<>(invalid, headers("OPERATOR")),
                    String.class);
            assertThat(rejected.getStatusCode().value()).isEqualTo(422);
        }

        when(dataPlaneClient.resolveIdentityConflict(any(), eq(TENANT_ID), eq(REGION_ID), eq(CONFLICT_ID), any()))
                .thenThrow(new BffUpstreamException(HttpStatus.CONFLICT, "CONFLICT_409", "冲突已处理"));
        ResponseEntity<String> conflictAgain = restTemplate.exchange(
                "/api/v1/identity-conflicts/" + CONFLICT_ID + "/resolve",
                HttpMethod.POST,
                new HttpEntity<>(resolveBody, headers("OPERATOR")),
                String.class);
        assertThat(conflictAgain.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(conflictAgain.getBody()).contains("CONFLICT_409");

        when(dataPlaneClient.resolveIdentityConflict(any(), eq(TENANT_ID), eq(REGION_ID), eq(CONFLICT_ID), any()))
                .thenThrow(new BffUpstreamException(HttpStatus.NOT_FOUND, "RES_404", "冲突不存在"));
        ResponseEntity<String> missing = restTemplate.exchange(
                "/api/v1/identity-conflicts/" + CONFLICT_ID + "/resolve",
                HttpMethod.POST,
                new HttpEntity<>(resolveBody, headers("OPERATOR")),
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
        headers.set("Idempotency-Key", "identity-conflict-" + SEQ.incrementAndGet());
        return headers;
    }
}
