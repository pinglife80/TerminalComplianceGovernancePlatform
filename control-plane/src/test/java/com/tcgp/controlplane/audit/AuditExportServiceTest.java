package com.tcgp.controlplane.audit;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.AuditHashChain;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.bff.DataPlaneClient.DataPlanePage;
import com.tcgp.controlplane.bff.DataPlaneClient.RegionAuditChainVerification;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

class AuditExportServiceTest {

    private static final UUID TENANT = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final Instant AT = Instant.parse("2026-12-24T00:00:00Z");
    private static final String SIGNING_KEY = "test-audit-export-signing-key-0123456789";

    private InMemoryAuditSink auditSink;
    private AuditExportService exportService;
    private DataPlaneClient dataPlaneClient;

    @BeforeEach
    void setUp() {
        auditSink = new InMemoryAuditSink();
        dataPlaneClient = mock(DataPlaneClient.class);
        when(dataPlaneClient.listAuditRecords(
                        any(), any(), any(), anyInt(), anyInt(), any(), any(), any(), any(), any(), any(), any(), any(), any()))
                .thenReturn(new DataPlanePage<>(List.of(), 1, 200, 0));
        when(dataPlaneClient.verifyAuditChain(any(), eq(TENANT), eq(REGION)))
                .thenReturn(new RegionAuditChainVerification(
                        true,
                        "region:" + REGION,
                        2,
                        String.format("%064x", 2),
                        List.of()));
        AuditService auditService = new AuditService(
                auditSink, auditSink, new InMemoryAuditAlertSink(), dataPlaneClient);
        exportService = new AuditExportService(
                auditService, dataPlaneClient, auditSink, SIGNING_KEY, 100);
        auditSink.record(event("rule.release.publish", "rule:R-1", "req-1"));
        auditSink.record(event("alert.ack", "alert:A-1", "req-2"));
    }

    @Test
    void exportRequiresApprovalAndPurposeAndReturnsWatermarkedSignedRecords() {
        AuditExportResult result = exportService.export(context(), new AuditExportRequest(
                null, null, null, null, null, "CHG-2026-001", "监管核查导出"));

        assertThat(result.exportId()).isNotBlank();
        assertThat(result.approvalId()).isEqualTo("CHG-2026-001");
        assertThat(result.purpose()).isEqualTo("监管核查导出");
        assertThat(result.watermark())
                .contains(TENANT.toString())
                .contains(REGION.toString())
                .contains("auditor-1")
                .contains("监管核查导出");
        assertThat(result.signatureAlgorithm()).isEqualTo("hmac-sha256");
        assertThat(result.signature()).hasSize(64).matches("^[0-9a-f]{64}$");
        assertThat(result.records()).hasSize(2);
        assertThat(result.records()).allSatisfy(record ->
                assertThat(record.watermark()).isEqualTo(result.watermark()));
        assertThat(result.chainRoots()).hasSize(2);
        assertThat(result.chainRoots()).extracting(ExportChainRoot::source)
                .containsExactly("control-plane", "data-plane");
        assertThat(result.chainRoots()).filteredOn(root -> root.source().equals("control-plane"))
                .singleElement()
                .satisfies(root -> {
                    assertThat(root.length()).isEqualTo(2);
                    assertThat(root.rootHash()).hasSize(64);
                });
        assertThat(result.chainRoots()).filteredOn(root -> root.source().equals("data-plane"))
                .singleElement()
                .satisfies(root -> {
                    assertThat(root.length()).isEqualTo(2);
                    assertThat(root.rootHash()).isEqualTo(String.format("%064x", 2));
                });

        List<AuditEvent> events = auditSink.events();
        AuditEvent exportEvent = events.get(events.size() - 1);
        assertThat(exportEvent.action()).isEqualTo("audit.export");
        assertThat(exportEvent.decision()).isEqualTo("ALLOW");
        assertThat(exportEvent.afterState())
                .contains("approvalId=CHG-2026-001")
                .contains("purpose=监管核查导出")
                .contains("exportId=" + result.exportId());
        assertThat(exportEvent.reason()).contains("signature=" + result.signature());
    }

    @Test
    void exportRejectsMissingApprovalPurposeTooManyRecordsAndInvalidRange() {
        assertThatThrownBy(() -> exportService.export(context(), new AuditExportRequest(
                        null, null, null, null, null, " ", "用途")))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("approvalId");
        assertThatThrownBy(() -> exportService.export(context(), new AuditExportRequest(
                        null, null, null, null, null, "CHG-1", "")))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("purpose");
        assertThatThrownBy(() -> exportService.export(context(), new AuditExportRequest(
                        AT.plusSeconds(60), AT, null, null, null, "CHG-1", "用途")))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("from");

        AuditService auditService = new AuditService(
                auditSink, auditSink, new InMemoryAuditAlertSink(), dataPlaneClient);
        AuditExportService limited = new AuditExportService(
                auditService, dataPlaneClient, auditSink, SIGNING_KEY, 1);
        assertThatThrownBy(() -> limited.export(context(), new AuditExportRequest(
                        null, null, null, null, null, "CHG-1", "用途")))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("上限");
    }

    private static AuditEvent event(String action, String resource, String requestId) {
        return new AuditEvent(
                TENANT,
                REGION,
                "auditor-1",
                Set.of(Role.AUDITOR),
                action,
                resource,
                null,
                "ok",
                "ALLOW",
                "",
                requestId,
                "test-agent",
                AT);
    }

    private static TenantContext context() {
        return new TenantContext(
                TENANT, REGION, "auditor-1", Set.of(Role.AUDITOR), "req-export-test", "test-agent");
    }
}
