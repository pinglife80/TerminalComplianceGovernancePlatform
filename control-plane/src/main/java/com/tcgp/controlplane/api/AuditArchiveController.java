package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditArchiveDeleteRequest;
import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditExportRequest;
import com.tcgp.controlplane.audit.AuditExportResult;
import com.tcgp.controlplane.audit.AuditExportService;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.audit.RegionAuditAnchorReport;
import com.tcgp.controlplane.audit.RegionAuditAnchorService;
import com.tcgp.controlplane.audit.RegionAuditAnchorStatus;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.Map;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RestController;

/**
 * M3-07 审计归档与防篡改接口：归档触发/列表/校验、每日根哈希锚点接收与状态、
 * 审计导出（带审批/用途/水印/签名并写入审计）。
 */
@RestController
@Validated
public class AuditArchiveController {

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;
    private final RegionAuditAnchorService anchorService;
    private final AuditExportService exportService;

    public AuditArchiveController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink,
            RegionAuditAnchorService anchorService,
            AuditExportService exportService) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
        this.anchorService = anchorService;
        this.exportService = exportService;
    }

    @GetMapping("/api/v1/audit:archives")
    public ResponseEntity<Map<String, Object>> listArchives(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.AUDIT_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(dataPlaneClient.listAuditArchives(
                context, context.tenantId(), context.regionId()));
    }

    @PostMapping("/api/v1/audit:archives:run")
    public ResponseEntity<Map<String, Object>> runArchive(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.AUDIT_ARCHIVE, context.tenantId(), context.regionId());
        Map<String, Object> result = dataPlaneClient.runAuditArchive(
                context, context.tenantId(), context.regionId());
        audit(context, "audit.archive.run", "audit:chain",
                "archived=" + sizeOf(result.get("archived"))
                        + ";anchor=" + (result.get("anchor") != null)
                        + ";pending=" + String.valueOf(result.get("pending")));
        return ResponseEntity.ok(result);
    }

    @GetMapping("/api/v1/audit:archives:verify")
    public ResponseEntity<Map<String, Object>> verifyArchives(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.AUDIT_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(dataPlaneClient.verifyAuditArchives(
                context, context.tenantId(), context.regionId()));
    }

    @PostMapping("/api/v1/audit:archives:delete")
    public ResponseEntity<Map<String, Object>> deleteExpiredArchives(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody AuditArchiveDeleteRequest request) {
        authorizationService.require(
                context, Permission.AUDIT_DELETE, context.tenantId(), context.regionId());
        String approvalId = request == null || request.approvalId() == null
                ? "" : request.approvalId().trim();
        String purpose = request == null || request.purpose() == null
                ? "" : request.purpose().trim();
        if (approvalId.isEmpty() || approvalId.length() > 128) {
            throw new IllegalArgumentException("approvalId 长度必须在 1 到 128 之间");
        }
        if (purpose.isEmpty() || purpose.length() > 240) {
            throw new IllegalArgumentException("purpose 长度必须在 1 到 240 之间");
        }
        Map<String, Object> result = dataPlaneClient.deleteExpiredAuditArchives(
                context,
                context.tenantId(),
                context.regionId(),
                Map.of("approvalId", approvalId, "purpose", purpose, "actor", context.userId()));
        audit(context, "audit.archive.delete", "audit:chain",
                "executed=" + result.get("executed")
                        + ";archives=" + sizeOf(result.get("deletedArchives"))
                        + ";proof=" + result.get("proofObjectKey")
                        + ";approvalId=" + approvalId
                        + ";purpose=" + purpose);
        return ResponseEntity.ok(result);
    }

    @GetMapping("/api/v1/audit:deletion-proofs")
    public ResponseEntity<Map<String, Object>> listDeletionProofs(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.AUDIT_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(dataPlaneClient.listAuditDeletionProofs(
                context, context.tenantId(), context.regionId()));
    }

    @PostMapping("/api/v1/audit:region-anchors")
    public ResponseEntity<RegionAuditAnchorReport> reportAnchor(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody RegionAuditAnchorReport report) {
        authorizationService.require(
                context, Permission.AUDIT_ARCHIVE, context.tenantId(), context.regionId());
        return ResponseEntity.ok(anchorService.record(context, report));
    }

    @GetMapping("/api/v1/audit:region-anchors")
    public ResponseEntity<RegionAuditAnchorStatus> regionAnchors(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.AUDIT_READ, context.tenantId(), context.regionId());
        return ResponseEntity.ok(anchorService.status(context));
    }

    @PostMapping("/api/v1/audit:export")
    public ResponseEntity<AuditExportResult> export(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody AuditExportRequest request) {
        authorizationService.require(
                context, Permission.AUDIT_EXPORT, context.tenantId(), context.regionId());
        return ResponseEntity.ok(exportService.export(context, request));
    }

    private void audit(TenantContext context, String action, String resource, String afterState) {
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                resource,
                null,
                afterState,
                "ALLOW",
                "",
                context.requestId(),
                context.userAgent(),
                Instant.now()));
    }

    private static int sizeOf(Object value) {
        if (value instanceof java.util.Collection<?> collection) {
            return collection.size();
        }
        return 0;
    }
}
