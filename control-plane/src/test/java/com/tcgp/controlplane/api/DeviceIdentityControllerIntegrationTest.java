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
class DeviceIdentityControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final String TARGET_HASH = "a".repeat(64);
    private static final String SOURCE_HASH = "b".repeat(64);
    private static final String MERGE_ID = "33333333-3333-4333-8333-333333333333";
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
    void deviceIdentityHistoryReturnsMaskedBindingsAndValidatesHash() {
        when(dataPlaneClient.listDeviceIdentities(any(), eq(TENANT_ID), eq(REGION_ID), eq(TARGET_HASH)))
                .thenReturn(Map.of("items", List.of(Map.of(
                        "field", "ip", "valueMasked", "192.0.2.***",
                        "source", "syslog-e2e", "weight", 0.9,
                        "observedAt", "2026-12-24T12:00:00Z"))));

        ResponseEntity<String> identities = restTemplate.exchange(
                "/api/v1/devices/" + TARGET_HASH + "/identities",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(identities.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(identities.getBody()).contains("192.0.2.***").contains("syslog-e2e")
                .doesNotContain("192.0.2.10");

        ResponseEntity<String> badHash = restTemplate.exchange(
                "/api/v1/devices/not-a-hash/identities",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(badHash.getStatusCode().value()).isEqualTo(422);
    }

    @Test
    void deviceMergeSplitPermissionsValidationAndAudit() {
        when(dataPlaneClient.listDeviceMerges(any(), eq(TENANT_ID), eq(REGION_ID), eq(TARGET_HASH)))
                .thenReturn(Map.of("items", List.of(Map.of(
                        "mergeId", MERGE_ID, "sourceDeviceIdHash", SOURCE_HASH,
                        "targetDeviceIdHash", TARGET_HASH, "status", "MERGED",
                        "movedHistoryCount", 1, "movedResultCount", 2))));

        ResponseEntity<String> history = restTemplate.exchange(
                "/api/v1/devices/" + TARGET_HASH + "/merges",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(history.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(history.getBody()).contains(MERGE_ID).contains(SOURCE_HASH);

        ResponseEntity<String> badHash = restTemplate.exchange(
                "/api/v1/devices/not-a-hash/merges",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(badHash.getStatusCode().value()).isEqualTo(422);

        Map<String, Object> mergeBody = Map.of(
                "sourceDeviceIdHash", SOURCE_HASH, "reason", "重复资产合并");
        ResponseEntity<String> viewerMerge = restTemplate.exchange(
                "/api/v1/devices/" + TARGET_HASH + "/merge",
                HttpMethod.POST,
                new HttpEntity<>(mergeBody, headers("VIEWER")),
                String.class);
        assertThat(viewerMerge.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(viewerMerge.getBody()).contains("AUTHZ_403");

        when(dataPlaneClient.mergeDevice(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq(TARGET_HASH),
                        argThat(body -> SOURCE_HASH.equals(body.get("sourceDeviceIdHash"))
                                && "重复资产合并".equals(body.get("reason")))))
                .thenReturn(Map.of(
                        "mergeId", MERGE_ID,
                        "targetDeviceIdHash", TARGET_HASH,
                        "sourceDeviceIdHash", SOURCE_HASH,
                        "status", "MERGED",
                        "movedHistoryCount", 1,
                        "movedResultCount", 2));
        ResponseEntity<String> merged = restTemplate.exchange(
                "/api/v1/devices/" + TARGET_HASH + "/merge",
                HttpMethod.POST,
                new HttpEntity<>(mergeBody, headers("OPERATOR")),
                String.class);
        assertThat(merged.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(merged.getBody()).contains(MERGE_ID).contains("\"status\":\"MERGED\"");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("device.merge");
            assertThat(event.resource()).isEqualTo("device:" + TARGET_HASH);
            assertThat(event.afterState()).contains("source=" + SOURCE_HASH)
                    .contains("mergeId=" + MERGE_ID)
                    .contains("movedResults=2")
                    .contains("reason=重复资产合并");
        });

        for (Map<String, Object> invalid : List.of(
                Map.<String, Object>of("sourceDeviceIdHash", TARGET_HASH),
                Map.<String, Object>of("sourceDeviceIdHash", "short"),
                Map.<String, Object>of("sourceDeviceIdHash", SOURCE_HASH, "reason", "x".repeat(513)))) {
            ResponseEntity<String> rejected = restTemplate.exchange(
                    "/api/v1/devices/" + TARGET_HASH + "/merge",
                    HttpMethod.POST,
                    new HttpEntity<>(invalid, headers("OPERATOR")),
                    String.class);
            assertThat(rejected.getStatusCode().value()).isEqualTo(422);
        }

        when(dataPlaneClient.splitDevice(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq(TARGET_HASH),
                        argThat(body -> MERGE_ID.equals(body.get("mergeId"))
                                && "误合并恢复".equals(body.get("reason")))))
                .thenReturn(Map.of(
                        "mergeId", MERGE_ID,
                        "targetDeviceIdHash", TARGET_HASH,
                        "sourceDeviceIdHash", SOURCE_HASH,
                        "status", "SPLIT",
                        "movedHistoryCount", 1,
                        "movedResultCount", 2));
        ResponseEntity<String> split = restTemplate.exchange(
                "/api/v1/devices/" + TARGET_HASH + "/split",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("mergeId", MERGE_ID, "reason", "误合并恢复"), headers("OPERATOR")),
                String.class);
        assertThat(split.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(split.getBody()).contains("\"status\":\"SPLIT\"");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("device.split");
            assertThat(event.resource()).isEqualTo("device:" + TARGET_HASH);
            assertThat(event.afterState()).contains("mergeId=" + MERGE_ID)
                    .contains("reason=误合并恢复");
        });

        ResponseEntity<String> missingIdentity = restTemplate.exchange(
                "/api/v1/devices/" + TARGET_HASH + "/split",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("reason", "无标识"), headers("OPERATOR")),
                String.class);
        assertThat(missingIdentity.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<String> badMergeId = restTemplate.exchange(
                "/api/v1/devices/" + TARGET_HASH + "/split",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("mergeId", "not-uuid"), headers("OPERATOR")),
                String.class);
        assertThat(badMergeId.getStatusCode().value()).isEqualTo(422);

        when(dataPlaneClient.mergeDevice(any(), eq(TENANT_ID), eq(REGION_ID), eq(TARGET_HASH), any()))
                .thenThrow(new BffUpstreamException(HttpStatus.CONFLICT, "CONFLICT_409", "下游状态冲突"));
        ResponseEntity<String> upstreamConflict = restTemplate.exchange(
                "/api/v1/devices/" + TARGET_HASH + "/merge",
                HttpMethod.POST,
                new HttpEntity<>(mergeBody, headers("OPERATOR")),
                String.class);
        assertThat(upstreamConflict.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(upstreamConflict.getBody()).contains("CONFLICT_409");
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", REGION_ID.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("Idempotency-Key", "device-identity-" + SEQ.incrementAndGet());
        return headers;
    }
}
