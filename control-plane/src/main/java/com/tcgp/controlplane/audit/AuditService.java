package com.tcgp.controlplane.audit;

import com.tcgp.controlplane.audit.AuditChainVerifier.ChainStatus;
import com.tcgp.controlplane.audit.AuditChainVerifier.VerificationReport;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.UUID;
import org.springframework.stereotype.Service;

/**
 * 审计查询与链校验服务。查询行为本身也写入审计，满足“审计查询与导出需审计”的规范要求。
 */
@Service
public class AuditService {

    private final AuditQueryPort queryPort;
    private final AuditSink auditSink;
    private final AuditAlertSink alertSink;

    public AuditService(
            AuditQueryPort queryPort, AuditSink auditSink, AuditAlertSink alertSink) {
        this.queryPort = queryPort;
        this.auditSink = auditSink;
        this.alertSink = alertSink;
    }

    public AuditQueryResult query(TenantContext context, AuditQuery query) {
        AuditQuery scoped = new AuditQuery(
                context.tenantId(),
                context.regionId(),
                query.from(),
                query.to(),
                query.actor(),
                query.action(),
                query.resource(),
                query.page(),
                query.pageSize(),
                query.cursor(),
                query.limit());
        AuditQueryResult result = queryPort.query(scoped);
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                "audit.query",
                "audit",
                null,
                "matched=" + result.total(),
                "ALLOW",
                filterSummary(scoped),
                context.requestId(),
                context.userAgent(),
                Instant.now()));
        return result;
    }

    public VerificationReport verify(TenantContext context) {
        VerificationReport report = AuditChainVerifier.verify(
                queryPort.records(context.tenantId(), context.regionId()),
                queryPort.anchors(context.tenantId(), context.regionId()));
        raiseTamperAlerts(report, context.tenantId(), context.regionId());
        return report;
    }

    /**
     * 全量校验各租户链，供定时任务调用。
     */
    public VerificationReport verifyAll() {
        VerificationReport report = AuditChainVerifier.verify(queryPort.records(), queryPort.anchors());
        raiseTamperAlerts(report, null, null);
        return report;
    }

    private void raiseTamperAlerts(VerificationReport report, UUID tenantId, UUID regionId) {
        for (ChainStatus chain : report.chains()) {
            if (chain.valid()) {
                continue;
            }
            alertSink.raise(new AuditAlert(
                    "AUDIT_CHAIN_TAMPERED",
                    "CRITICAL",
                    chain.tenantId() == null ? tenantId : chain.tenantId(),
                    regionId,
                    chain.chainScope(),
                    "审计链校验失败: " + String.join("; ", chain.problems()),
                    Instant.now()));
        }
    }

    private static String filterSummary(AuditQuery query) {
        return "from=" + query.from()
                + ",to=" + query.to()
                + ",actor=" + query.actor()
                + ",action=" + query.action()
                + ",resource=" + query.resource()
                + ",page=" + query.page()
                + ",pageSize=" + query.pageSize()
                + ",cursor=" + (query.cursor() == null ? "" : "present")
                + ",limit=" + query.limit();
    }
}
