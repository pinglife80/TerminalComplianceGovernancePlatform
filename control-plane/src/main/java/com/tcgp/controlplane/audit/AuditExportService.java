package com.tcgp.controlplane.audit;

import com.tcgp.controlplane.bff.BffUpstreamException;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.bff.DataPlaneClient.RegionAuditChainVerification;
import com.tcgp.controlplane.security.TenantContext;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.time.Instant;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.List;
import java.util.UUID;
import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

/**
 * 审计导出服务：权限 audit:export，要求审批编号与用途，返回签名与水印导出内容，
 * 导出行为本身写入审计链（M3-07、系统设计 §8.6）。
 */
@Service
public class AuditExportService {

    private final AuditService auditService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;
    private final String signingKey;
    private final int maxRecords;

    public AuditExportService(
            AuditService auditService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink,
            @Value("${tcgp.audit.export-signing-key:}") String signingKey,
            @Value("${tcgp.audit.export-max-records:5000}") int maxRecords) {
        this.auditService = auditService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
        this.signingKey = signingKey;
        this.maxRecords = maxRecords <= 0 ? 5000 : maxRecords;
    }

    public AuditExportResult export(TenantContext context, AuditExportRequest request) {
        if (request == null) {
            throw new IllegalArgumentException("导出请求体不能为空");
        }
        String approvalId = trim(request.approvalId());
        if (approvalId.isEmpty() || approvalId.length() > 128) {
            throw new IllegalArgumentException("approvalId 长度必须在 1 到 128 之间");
        }
        String purpose = trim(request.purpose());
        if (purpose.isEmpty() || purpose.length() > 200) {
            throw new IllegalArgumentException("purpose 长度必须在 1 到 200 之间");
        }
        if (request.from() != null && request.to() != null && request.from().isAfter(request.to())) {
            throw new IllegalArgumentException("from 必须早于或等于 to");
        }
        if (!StringUtils.hasText(signingKey)) {
            throw new BffUpstreamException(
                    HttpStatus.SERVICE_UNAVAILABLE, "DEP_503", "审计导出签名密钥未配置");
        }
        List<AuditRecord> records = auditService.collectExportRecords(
                context,
                request.from(),
                request.to(),
                request.actor(),
                request.action(),
                request.resource(),
                request.decision(),
                request.keyword());
        if (records.size() > maxRecords) {
            throw new IllegalArgumentException("导出记录数超过上限 " + maxRecords + "，请缩小范围");
        }
        Instant exportedAt = Instant.now();
        String exportId = UUID.randomUUID().toString();
        String watermark = "TCGP-EXPORT|"
                + context.tenantId()
                + "|"
                + context.regionId()
                + "|"
                + context.userId()
                + "|"
                + purpose
                + "|"
                + exportedAt;
        List<ExportChainRoot> chainRoots = chainRoots(context);
        List<ExportAuditRecord> exported = new ArrayList<>(records.size());
        for (AuditRecord record : records) {
            exported.add(new ExportAuditRecord(
                    record.id() == null ? null : record.id().toString(),
                    record.chainScope(),
                    record.seqNo(),
                    record.actor(),
                    record.action(),
                    record.resource(),
                    record.beforeState(),
                    record.afterState(),
                    record.decision(),
                    record.reason(),
                    record.requestId(),
                    record.userAgent(),
                    record.sessionId(),
                    record.changedFields(),
                    record.at(),
                    record.prevHash(),
                    record.hash(),
                    watermark));
        }
        String signature = sign(signingKey, canonical(
                exportId,
                context,
                approvalId,
                purpose,
                watermark,
                exportedAt,
                chainRoots,
                exported));
        AuditExportResult result = new AuditExportResult(
                exportId,
                context.tenantId(),
                context.regionId(),
                chainRoots,
                watermark,
                "hmac-sha256",
                signature,
                approvalId,
                purpose,
                context.userId(),
                exportedAt,
                exported);
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                "audit.export",
                "audit:chain",
                null,
                "exportId=" + exportId
                        + ";recordCount=" + exported.size()
                        + ";approvalId=" + approvalId
                        + ";purpose=" + purpose
                        + ";watermark=" + watermark,
                "ALLOW",
                "signature=" + signature,
                context.requestId(),
                context.userAgent(),
                exportedAt));
        return result;
    }

    private List<ExportChainRoot> chainRoots(TenantContext context) {
        List<ExportChainRoot> roots = new ArrayList<>();
        List<AuditRecord> control = auditService.controlChainRecords(context);
        AuditRecord controlTail = control.stream().max((left, right) -> Long.compare(left.seqNo(), right.seqNo())).orElse(null);
        roots.add(new ExportChainRoot(
                "control-plane",
                "region:" + context.regionId(),
                control.size(),
                controlTail == null ? AuditHashChain.GENESIS_HASH : controlTail.hash()));
        if (dataPlaneClient != null) {
            RegionAuditChainVerification region;
            try {
                region = dataPlaneClient.verifyAuditChain(
                        context, context.tenantId(), context.regionId());
            } catch (RuntimeException ex) {
                throw new BffUpstreamException(
                        HttpStatus.SERVICE_UNAVAILABLE, "DEP_503", "区域审计链状态不可用，拒绝导出");
            }
            if (region != null) {
                roots.add(new ExportChainRoot(
                        "data-plane",
                        StringUtils.hasText(region.chainScope())
                                ? region.chainScope()
                                : "region:" + context.regionId(),
                        region.length(),
                        StringUtils.hasText(region.rootHash())
                                ? region.rootHash()
                                : AuditHashChain.GENESIS_HASH));
            }
        }
        return roots;
    }

    private static String canonical(
            String exportId,
            TenantContext context,
            String approvalId,
            String purpose,
            String watermark,
            Instant exportedAt,
            List<ExportChainRoot> chainRoots,
            List<ExportAuditRecord> records) {
        StringBuilder builder = new StringBuilder();
        builder.append("exportId=").append(exportId)
                .append("|tenant=").append(context.tenantId())
                .append("|region=").append(context.regionId())
                .append("|approvalId=").append(approvalId)
                .append("|purpose=").append(purpose)
                .append("|watermark=").append(watermark)
                .append("|exportedAt=").append(exportedAt)
                .append("|chains=");
        for (ExportChainRoot root : chainRoots) {
            builder.append(root.source()).append(':')
                    .append(root.chainScope()).append(':')
                    .append(root.length()).append(':')
                    .append(root.rootHash()).append(';');
        }
        builder.append("|records=");
        for (ExportAuditRecord record : records) {
            builder.append(record.id()).append(':')
                    .append(record.seqNo()).append(':')
                    .append(record.hash()).append(';');
        }
        return builder.toString();
    }

    private static String sign(String key, String payload) {
        try {
            Mac mac = Mac.getInstance("HmacSHA256");
            mac.init(new SecretKeySpec(key.getBytes(StandardCharsets.UTF_8), "HmacSHA256"));
            return HexFormat.of().formatHex(mac.doFinal(payload.getBytes(StandardCharsets.UTF_8)));
        } catch (GeneralSecurityException ex) {
            throw new IllegalStateException("审计导出签名失败", ex);
        }
    }

    private static String trim(String value) {
        return value == null ? "" : value.trim();
    }
}
