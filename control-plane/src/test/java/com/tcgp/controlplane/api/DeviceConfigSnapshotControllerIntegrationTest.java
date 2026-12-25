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
class DeviceConfigSnapshotControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final String DEVICE_HASH = "a".repeat(64);
    private static final String SNAPSHOT_ID = "snap-0123456789abcdef";
    private static final String PRE_RESTORE_ID = "snap-fedcba9876543210";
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
    void deviceConfigSnapshotCaptureDiffRestorePermissionsAndAudit() {
        Map<String, Object> snapshot = Map.of(
                "snapshotId", SNAPSHOT_ID,
                "deviceIdHash", DEVICE_HASH,
                "source", "MANUAL",
                "checksum", "b".repeat(64),
                "entryCount", 1,
                "label", "基线",
                "reason", "人工基线",
                "capturedBy", "test-operator",
                "capturedAt", "2026-12-24T12:00:00Z",
                "entries", List.of(Map.of("action", "DENY", "value", "192.0.2.0/24")));
        when(dataPlaneClient.listDeviceConfigSnapshots(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq(DEVICE_HASH)))
                .thenReturn(Map.of("items", List.of(snapshot)));

        ResponseEntity<String> listed = restTemplate.exchange(
                "/api/v1/devices/" + DEVICE_HASH + "/config-snapshots",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(listed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(listed.getBody()).contains(SNAPSHOT_ID).contains("MANUAL");

        ResponseEntity<String> badHash = restTemplate.exchange(
                "/api/v1/devices/not-a-hash/config-snapshots",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(badHash.getStatusCode().value()).isEqualTo(422);

        ResponseEntity<String> viewerCapture = restTemplate.exchange(
                "/api/v1/devices/" + DEVICE_HASH + "/config-snapshots",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("label", "基线"), headers("VIEWER")),
                String.class);
        assertThat(viewerCapture.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(viewerCapture.getBody()).contains("AUTHZ_403");

        when(dataPlaneClient.createDeviceConfigSnapshot(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq(DEVICE_HASH),
                        argThat(body -> "基线".equals(body.get("label"))
                                && "人工基线".equals(body.get("reason")))))
                .thenReturn(snapshot);
        ResponseEntity<String> captured = restTemplate.exchange(
                "/api/v1/devices/" + DEVICE_HASH + "/config-snapshots",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("label", "基线", "reason", "人工基线"), headers("OPERATOR")),
                String.class);
        assertThat(captured.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        assertThat(captured.getBody()).contains(SNAPSHOT_ID).contains("\"source\":\"MANUAL\"");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("device.config_snapshot.create");
            assertThat(event.resource()).isEqualTo("device:" + DEVICE_HASH);
            assertThat(event.afterState()).contains("snapshotId=" + SNAPSHOT_ID)
                    .contains("source=MANUAL")
                    .contains("entryCount=1")
                    .contains("reason=人工基线");
        });

        for (Map<String, Object> invalid : List.of(
                Map.<String, Object>of("label", "x".repeat(129)),
                Map.<String, Object>of("reason", "y".repeat(513)))) {
            ResponseEntity<String> rejected = restTemplate.exchange(
                    "/api/v1/devices/" + DEVICE_HASH + "/config-snapshots",
                    HttpMethod.POST,
                    new HttpEntity<>(invalid, headers("OPERATOR")),
                    String.class);
            assertThat(rejected.getStatusCode().value()).isEqualTo(422);
        }

        Map<String, Object> diff = Map.of(
                "snapshotId", SNAPSHOT_ID,
                "deviceIdHash", DEVICE_HASH,
                "against", "current",
                "baseChecksum", "b".repeat(64),
                "targetChecksum", "c".repeat(64),
                "identical", false,
                "added", List.of(Map.of("action", "VLAN", "value", "999")),
                "removed", List.of());
        when(dataPlaneClient.diffDeviceConfigSnapshot(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq(DEVICE_HASH), eq(SNAPSHOT_ID), eq("current")))
                .thenReturn(diff);
        ResponseEntity<String> diffResponse = restTemplate.exchange(
                "/api/v1/devices/" + DEVICE_HASH + "/config-snapshots/" + SNAPSHOT_ID + "/diff",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(diffResponse.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(diffResponse.getBody()).contains("\"identical\":false").contains("VLAN");

        ResponseEntity<String> badSnapshotId = restTemplate.exchange(
                "/api/v1/devices/" + DEVICE_HASH + "/config-snapshots/not-a-snapshot/diff",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(badSnapshotId.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<String> badAgainst = restTemplate.exchange(
                "/api/v1/devices/" + DEVICE_HASH + "/config-snapshots/" + SNAPSHOT_ID
                        + "/diff?against=bad",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(badAgainst.getStatusCode().value()).isEqualTo(422);

        Map<String, Object> restoreResult = Map.of(
                "snapshotId", SNAPSHOT_ID,
                "deviceIdHash", DEVICE_HASH,
                "preRestoreSnapshotId", PRE_RESTORE_ID,
                "checksum", "b".repeat(64),
                "entryCount", 1,
                "verified", true,
                "reason", "恢复到基线",
                "restoredBy", "test-operator",
                "restoredAt", "2026-12-24T12:05:00Z");
        when(dataPlaneClient.restoreDeviceConfigSnapshot(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq(DEVICE_HASH), eq(SNAPSHOT_ID),
                        argThat(body -> "恢复到基线".equals(body.get("reason")))))
                .thenReturn(restoreResult);

        ResponseEntity<String> viewerRestore = restTemplate.exchange(
                "/api/v1/devices/" + DEVICE_HASH + "/config-snapshots/" + SNAPSHOT_ID + "/restore",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("reason", "恢复到基线"), headers("VIEWER")),
                String.class);
        assertThat(viewerRestore.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        ResponseEntity<String> restored = restTemplate.exchange(
                "/api/v1/devices/" + DEVICE_HASH + "/config-snapshots/" + SNAPSHOT_ID + "/restore",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("reason", "恢复到基线"), headers("OPERATOR")),
                String.class);
        assertThat(restored.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(restored.getBody()).contains("\"verified\":true").contains(PRE_RESTORE_ID);
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("device.config_snapshot.restore");
            assertThat(event.resource()).isEqualTo("device:" + DEVICE_HASH);
            assertThat(event.afterState()).contains("snapshotId=" + SNAPSHOT_ID)
                    .contains("preRestoreSnapshotId=" + PRE_RESTORE_ID)
                    .contains("verified=true")
                    .contains("reason=恢复到基线");
        });

        ResponseEntity<String> longReason = restTemplate.exchange(
                "/api/v1/devices/" + DEVICE_HASH + "/config-snapshots/" + SNAPSHOT_ID + "/restore",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("reason", "z".repeat(513)), headers("OPERATOR")),
                String.class);
        assertThat(longReason.getStatusCode().value()).isEqualTo(422);

        when(dataPlaneClient.restoreDeviceConfigSnapshot(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq(DEVICE_HASH), eq(SNAPSHOT_ID), any()))
                .thenThrow(new BffUpstreamException(HttpStatus.CONFLICT, "CONFLICT_409", "恢复校验未通过"));
        ResponseEntity<String> conflict = restTemplate.exchange(
                "/api/v1/devices/" + DEVICE_HASH + "/config-snapshots/" + SNAPSHOT_ID + "/restore",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("reason", "再次恢复"), headers("OPERATOR")),
                String.class);
        assertThat(conflict.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(conflict.getBody()).contains("CONFLICT_409");
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", REGION_ID.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("Idempotency-Key", "device-snapshot-" + SEQ.incrementAndGet());
        return headers;
    }
}
