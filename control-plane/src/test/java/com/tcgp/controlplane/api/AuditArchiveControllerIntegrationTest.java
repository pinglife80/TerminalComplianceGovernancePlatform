package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.AuditExportResult;
import com.tcgp.controlplane.audit.AuditHashChain;
import com.tcgp.controlplane.audit.InMemoryAuditAlertSink;
import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.audit.RegionAuditAnchorStatus;
import com.tcgp.controlplane.audit.RegionAuditAnchorStore;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.bff.DataPlaneClient.DataPlanePage;
import com.tcgp.controlplane.bff.DataPlaneClient.RegionAuditChainVerification;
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

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class AuditArchiveControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final AtomicInteger IDEMPOTENCY_SEQ = new AtomicInteger();

    @Autowired
    private TestRestTemplate restTemplate;

    @Autowired
    private InMemoryAuditSink auditSink;

    @Autowired
    private InMemoryAuditAlertSink alertSink;

    @Autowired
    private RegionAuditAnchorStore anchorStore;

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    @BeforeEach
    void setUp() {
        auditSink.clear();
        alertSink.clear();
        anchorStore.clear();
        when(dataPlaneClient.runAuditArchive(any(), any(), any())).thenReturn(Map.of(
                "archived", List.of(Map.of("archiveId", "region:" + REGION_ID + "|1|2")),
                "anchor", Map.of("anchorDate", "2026-12-24", "chainLength", 2),
                "pending", 0,
                "dropped", 0,
                "executedAt", "2026-12-24T00:00:00Z"));
        when(dataPlaneClient.listAuditArchives(any(), any(), any()))
                .thenReturn(Map.of("items", List.of(Map.of("archiveId", "arc-1"))));
        when(dataPlaneClient.verifyAuditArchives(any(), any(), any())).thenReturn(Map.of(
                "valid", true,
                "chain", Map.of("valid", true, "length", 0, "rootHash", AuditHashChain.GENESIS_HASH, "problems", List.of()),
                "archives", List.of(),
                "anchors", List.of(),
                "problems", List.of(),
                "checkedAt", "2026-12-24T00:00:00Z"));
        when(dataPlaneClient.deleteExpiredAuditArchives(any(), any(), any(), any())).thenReturn(Map.of(
                "executed", true,
                "deletedArchives", List.of(Map.of("archiveId", "arc-1")),
                "hotPurge", Map.of("fromSeq", 1, "toSeq", 10, "deletedCount", 10, "checkpointSeq", 10),
                "proofObjectKey", "proofs/tenant/region/del-1.json",
                "proofChecksum", hash(10),
                "executedAt", "2026-12-24T00:00:00Z"));
        when(dataPlaneClient.listAuditDeletionProofs(any(), any(), any()))
                .thenReturn(Map.of("items", List.of(Map.of("proofId", "del-1"))));
        when(dataPlaneClient.listAuditRecords(
                        any(), any(), any(), anyInt(), anyInt(), any(), any(), any(), any(), any(), any(), any(), any(), any()))
                .thenReturn(new DataPlanePage<>(List.of(), 1, 200, 0));
        when(dataPlaneClient.verifyAuditChain(any(), any(), any()))
                .thenReturn(new RegionAuditChainVerification(
                        true, "region:" + REGION_ID, 1, AuditHashChain.GENESIS_HASH, List.of()));
    }

    @Test
    void archiveRunListAndVerifyRequireExpectedPermissionsAndAudit() {
        // AUDITOR 只有 audit:export 而无 audit:archive，执行归档被拒绝并写访问审计。
        ResponseEntity<ApiError> denied = restTemplate.exchange(
                "/api/v1/audit:archives:run",
                HttpMethod.POST,
                new HttpEntity<>(headers("AUDITOR")),
                ApiError.class);
        assertThat(denied.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(denied.getBody()).isNotNull();
        assertThat(denied.getBody().code()).isEqualTo("AUTHZ_403");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("access");
            assertThat(event.decision()).isEqualTo("DENY");
        });

        auditSink.clear();
        ResponseEntity<String> run = restTemplate.exchange(
                "/api/v1/audit:archives:run",
                HttpMethod.POST,
                new HttpEntity<>(headers("ADMIN")),
                String.class);
        assertThat(run.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(run.getBody()).contains("\"archived\"").contains("\"anchor\"");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("audit.archive.run");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.afterState()).contains("archived=1").contains("anchor=true");
        });

        ResponseEntity<String> list = restTemplate.exchange(
                "/api/v1/audit:archives",
                HttpMethod.GET,
                new HttpEntity<>(headers("OPERATOR")),
                String.class);
        assertThat(list.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(list.getBody()).contains("arc-1");

        ResponseEntity<String> verify = restTemplate.exchange(
                "/api/v1/audit:archives:verify",
                HttpMethod.GET,
                new HttpEntity<>(headers("AUDITOR")),
                String.class);
        assertThat(verify.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(verify.getBody()).contains("\"valid\":true");
    }

    @Test
    void expiredDeletionRequiresAdminApprovalAuditAndExposesProofs() {
        ResponseEntity<ApiError> denied = restTemplate.exchange(
                "/api/v1/audit:archives:delete",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("approvalId", "ap-1", "purpose", "到期清理"), jsonHeaders("OPERATOR")),
                ApiError.class);
        assertThat(denied.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(denied.getBody()).isNotNull();
        assertThat(denied.getBody().code()).isEqualTo("AUTHZ_403");

        ResponseEntity<String> invalid = restTemplate.exchange(
                "/api/v1/audit:archives:delete",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("approvalId", "", "purpose", "到期清理"), jsonHeaders("ADMIN")),
                String.class);
        assertThat(invalid.getStatusCode().value()).isEqualTo(422);

        auditSink.clear();
        ResponseEntity<String> deleted = restTemplate.exchange(
                "/api/v1/audit:archives:delete",
                HttpMethod.POST,
                new HttpEntity<>(Map.of("approvalId", "ap-2026-001", "purpose", "归档保留期到期清理"), jsonHeaders("ADMIN")),
                String.class);
        assertThat(deleted.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(deleted.getBody()).contains("\"executed\":true").contains("del-1");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("audit.archive.delete");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.afterState()).contains("approvalId=ap-2026-001").contains("archives=1");
        });

        ResponseEntity<String> proofs = restTemplate.exchange(
                "/api/v1/audit:deletion-proofs",
                HttpMethod.GET,
                new HttpEntity<>(headers("AUDITOR")),
                String.class);
        assertThat(proofs.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(proofs.getBody()).contains("del-1");
    }

    @Test
    void anchorReportValidatesContinuityAndRejectsRollback() {
        ResponseEntity<String> first = restTemplate.exchange(
                "/api/v1/audit:region-anchors",
                HttpMethod.POST,
                new HttpEntity<>(anchorBody("2026-12-24", 2, hash(2), null, null), headers("ADMIN")),
                String.class);
        assertThat(first.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(first.getBody()).contains(hash(2));

        ResponseEntity<RegionAuditAnchorStatus> status = restTemplate.exchange(
                "/api/v1/audit:region-anchors",
                HttpMethod.GET,
                new HttpEntity<>(headers("AUDITOR")),
                RegionAuditAnchorStatus.class);
        assertThat(status.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(status.getBody()).isNotNull();
        assertThat(status.getBody().valid()).isTrue();
        assertThat(status.getBody().latestAnchorDate()).isEqualTo("2026-12-24");
        assertThat(status.getBody().anchors()).hasSize(1);

        ResponseEntity<ApiError> rollback = restTemplate.exchange(
                "/api/v1/audit:region-anchors",
                HttpMethod.POST,
                new HttpEntity<>(anchorBody("2026-12-24", 1, hash(1), null, null), headers("ADMIN")),
                ApiError.class);
        assertThat(rollback.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(rollback.getBody()).isNotNull();
        assertThat(rollback.getBody().code()).isEqualTo("CONFLICT_409");
        assertThat(alertSink.alerts()).anySatisfy(alert -> {
            assertThat(alert.code()).isEqualTo("AUDIT_ANCHOR_CONFLICT");
            assertThat(alert.severity()).isEqualTo("CRITICAL");
        });
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("audit.anchor.report");
            assertThat(event.decision()).isEqualTo("DENY");
        });
    }

    @Test
    void auditExportRequiresExportPermissionApprovalAndReturnsSignedWatermark() {
        restTemplate.exchange(
                "/api/v1/audit:region-anchors",
                HttpMethod.POST,
                new HttpEntity<>(anchorBody("2026-12-24", 1, hash(1), null, null), headers("ADMIN")),
                String.class);

        ResponseEntity<ApiError> forbidden = restTemplate.exchange(
                "/api/v1/audit:export",
                HttpMethod.POST,
                new HttpEntity<>(exportBody("CHG-1", "监管核查"), jsonHeaders("VIEWER")),
                ApiError.class);
        assertThat(forbidden.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        ResponseEntity<ApiError> invalid = restTemplate.exchange(
                "/api/v1/audit:export",
                HttpMethod.POST,
                new HttpEntity<>(exportBody("", "监管核查"), jsonHeaders("AUDITOR")),
                ApiError.class);
        assertThat(invalid.getStatusCode().value()).isEqualTo(422);
        assertThat(invalid.getBody()).isNotNull();
        assertThat(invalid.getBody().code()).isEqualTo("VAL_422");

        ResponseEntity<AuditExportResult> exported = restTemplate.exchange(
                "/api/v1/audit:export",
                HttpMethod.POST,
                new HttpEntity<>(exportBody("CHG-2026-009", "监管核查导出"), jsonHeaders("AUDITOR")),
                AuditExportResult.class);
        assertThat(exported.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(exported.getBody()).isNotNull();
        AuditExportResult result = exported.getBody();
        assertThat(result.approvalId()).isEqualTo("CHG-2026-009");
        assertThat(result.purpose()).isEqualTo("监管核查导出");
        assertThat(result.watermark()).contains("auditor").contains("监管核查导出");
        assertThat(result.signature()).hasSize(64).matches("^[0-9a-f]{64}$");
        assertThat(result.records()).isNotEmpty();
        assertThat(result.records()).allSatisfy(record ->
                assertThat(record.watermark()).isEqualTo(result.watermark()));
        assertThat(result.chainRoots()).extracting(root -> root.source())
                .containsExactly("control-plane", "data-plane");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("audit.export");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.afterState()).contains("approvalId=CHG-2026-009").contains("监管核查导出");
        });
    }

    private static Map<String, Object> anchorBody(
            String date, long length, String root, String previousDate, String previousRoot) {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("tenantId", TENANT_ID.toString());
        body.put("regionId", REGION_ID.toString());
        body.put("chainScope", "region:" + REGION_ID);
        body.put("anchorDate", date);
        body.put("chainLength", length);
        body.put("rootHash", root);
        body.put("objectKey", "anchors/" + date + "/" + length + ".json");
        body.put("objectChecksum", hash(length + 50));
        if (previousDate != null) {
            body.put("previousAnchorDate", previousDate);
        }
        if (previousRoot != null) {
            body.put("previousRootHash", previousRoot);
        }
        body.put("anchoredAt", "2026-12-24T00:00:00Z");
        return body;
    }

    private static Map<String, Object> exportBody(String approvalId, String purpose) {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("approvalId", approvalId);
        body.put("purpose", purpose);
        return body;
    }

    private static String hash(long seed) {
        return String.format("%064x", seed);
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", REGION_ID.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("X-Request-Id", "req-audit-archive-" + IDEMPOTENCY_SEQ.get());
        headers.set("Idempotency-Key", "audit-archive-test-" + IDEMPOTENCY_SEQ.incrementAndGet());
        return headers;
    }

    private static HttpHeaders jsonHeaders(String roles) {
        HttpHeaders headers = headers(roles);
        headers.setContentType(MediaType.APPLICATION_JSON);
        return headers;
    }
}
