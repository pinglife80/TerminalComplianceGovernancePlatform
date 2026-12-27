package com.tcgp.controlplane.audit;

import com.tcgp.controlplane.audit.AuditChainVerifier.ChainStatus;
import com.tcgp.controlplane.audit.AuditChainVerifier.VerificationReport;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.bff.DataPlaneClient.DataPlanePage;
import com.tcgp.controlplane.bff.DataPlaneClient.RegionAuditChainVerification;
import com.tcgp.controlplane.bff.DataPlaneClient.RegionAuditRecord;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

/**
 * 审计查询与链校验服务。查询行为本身也写入审计，满足“审计查询与导出需审计”的规范要求。
 * 审计列表与链校验同时覆盖控制面链与区域数据面链，避免空控制面链冒充区域链通过。
 */
@Service
public class AuditService {

    private static final int REGION_PAGE_SIZE = 200;
    private static final int MAX_REGION_PAGES = 500;

    private final AuditQueryPort queryPort;
    private final AuditSink auditSink;
    private final AuditAlertSink alertSink;
    private final DataPlaneClient dataPlaneClient;

    public AuditService(
            AuditQueryPort queryPort,
            AuditSink auditSink,
            AuditAlertSink alertSink,
            DataPlaneClient dataPlaneClient) {
        this.queryPort = queryPort;
        this.auditSink = auditSink;
        this.alertSink = alertSink;
        this.dataPlaneClient = dataPlaneClient;
    }

    public AuditQueryResult query(TenantContext context, AuditQuery query) {
        return query(context, query, null, null);
    }

    public AuditQueryResult query(
            TenantContext context, AuditQuery query, String traceId, String deviceIdHash) {
        AuditQuery scoped = new AuditQuery(
                context.tenantId(),
                context.regionId(),
                query.from(),
                query.to(),
                query.actor(),
                query.action(),
                query.resource(),
                query.decision(),
                query.keyword(),
                query.page(),
                query.pageSize(),
                query.cursor(),
                query.limit());
        long offset = query.offset();
        int limit = query.effectiveLimit();
        List<AuditRecord> merged = new ArrayList<>(controlPlaneRecords(context, scoped, traceId, deviceIdHash));
        merged.addAll(regionRecords(context, scoped, traceId, deviceIdHash));
        merged.sort(Comparator.comparing(AuditRecord::at)
                .reversed()
                .thenComparing(Comparator.comparingLong(AuditRecord::seqNo).reversed())
                .thenComparing(record -> record.id().toString()));

        int fromIndex = (int) Math.min(offset, merged.size());
        int toIndex = (int) Math.min((long) fromIndex + limit, merged.size());
        String nextCursor = toIndex < merged.size() ? AuditQuery.encodeCursor(toIndex) : null;
        AuditQueryResult result = new AuditQueryResult(
                merged.subList(fromIndex, toIndex),
                merged.size(),
                query.resultPage(offset),
                limit,
                nextCursor,
                query.limit());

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
                filterSummary(scoped, traceId, deviceIdHash),
                context.requestId(),
                context.userAgent(),
                Instant.now()));
        return result;
    }

    public VerificationReport verify(TenantContext context) {
        VerificationReport controlReport = AuditChainVerifier.verify(
                queryPort.records(context.tenantId(), context.regionId()),
                queryPort.anchors(context.tenantId(), context.regionId()));
        raiseTamperAlerts(controlReport, context.tenantId(), context.regionId());
        String scope = "region:" + context.regionId();
        List<ChainStatus> chains = new ArrayList<>(controlReport.chains());
        if (chains.stream().noneMatch(chain -> chain.chainScope().equals(scope))) {
            chains.add(new ChainStatus(
                    context.tenantId(),
                    scope,
                    "control-plane",
                    0,
                    AuditHashChain.GENESIS_HASH,
                    true,
                    List.of()));
        }
        boolean regionValid = true;
        if (dataPlaneClient != null) {
            RegionAuditChainVerification region =
                    dataPlaneClient.verifyAuditChain(context, context.tenantId(), context.regionId());
            List<String> problems =
                    region == null || region.problems() == null ? List.of() : region.problems();
            boolean valid = region != null && region.valid() && problems.isEmpty();
            String regionScope = region == null || !StringUtils.hasText(region.chainScope())
                    ? scope
                    : region.chainScope();
            String rootHash = region == null || !StringUtils.hasText(region.rootHash())
                    ? AuditHashChain.GENESIS_HASH
                    : region.rootHash();
            long length = region == null ? 0 : region.length();
            ChainStatus status = new ChainStatus(
                    context.tenantId(), regionScope, "data-plane", length, rootHash, valid, problems);
            chains.add(status);
            regionValid = valid;
            if (!valid) {
                alertSink.raise(new AuditAlert(
                        "AUDIT_CHAIN_TAMPERED",
                        "CRITICAL",
                        context.tenantId(),
                        context.regionId(),
                        regionScope,
                        "区域审计链校验失败: " + String.join("; ", problems),
                        Instant.now()));
            }
        }
        return new VerificationReport(controlReport.valid() && regionValid, chains);
    }

    /**
     * 全量校验各租户链，供定时任务调用。
     */
    public VerificationReport verifyAll() {
        VerificationReport report = AuditChainVerifier.verify(queryPort.records(), queryPort.anchors());
        raiseTamperAlerts(report, null, null);
        return report;
    }

    /**
     * 审计导出用：合并控制面与区域数据面匹配记录，按时间倒序返回。查询与导出本身均需写审计。
     */
    public List<AuditRecord> collectExportRecords(
            TenantContext context,
            Instant from,
            Instant to,
            String actor,
            String action,
            String resource) {
        return collectExportRecords(context, from, to, actor, action, resource, null, null);
    }

    public List<AuditRecord> collectExportRecords(
            TenantContext context,
            Instant from,
            Instant to,
            String actor,
            String action,
            String resource,
            String decision,
            String keyword) {
        AuditQuery query = new AuditQuery(
                context.tenantId(),
                context.regionId(),
                from,
                to,
                actor,
                action,
                resource,
                decision,
                keyword,
                1,
                AuditQuery.MAX_PAGE_SIZE,
                null,
                0);
        List<AuditRecord> merged = new ArrayList<>(controlPlaneRecords(context, query, null, null));
        merged.addAll(regionRecords(context, query, null, null));
        merged.sort(Comparator.comparing(AuditRecord::at)
                .reversed()
                .thenComparing(Comparator.comparingLong(AuditRecord::seqNo).reversed())
                .thenComparing(record -> record.id().toString()));
        return merged;
    }

    /** 控制面链导出根：按当前区域链域返回控制面审计链全部记录（用于计算根哈希）。 */
    public List<AuditRecord> controlChainRecords(TenantContext context) {
        return queryPort.records(context.tenantId(), context.regionId());
    }

    private List<AuditRecord> controlPlaneRecords(
            TenantContext context, AuditQuery query, String traceId, String deviceIdHash) {
        String traceFilter = traceId == null ? "" : traceId.trim();
        String deviceFilter = deviceIdHash == null ? "" : deviceIdHash.trim().toLowerCase();
        return queryPort.records(context.tenantId(), context.regionId()).stream()
                .filter(record -> matches(record, query, traceFilter, deviceFilter))
                .toList();
    }

    private static boolean matches(
            AuditRecord record, AuditQuery query, String traceFilter, String deviceFilter) {
        // 控制面链仅持久化 requestId；traceId 查询与请求号关联，兼容控制面记录参与组合过滤。
        if (!traceFilter.isEmpty()
                && (record.requestId() == null || !record.requestId().equalsIgnoreCase(traceFilter))) {
            return false;
        }
        if (query.from() != null && record.at().isBefore(query.from())) {
            return false;
        }
        if (query.to() != null && record.at().isAfter(query.to())) {
            return false;
        }
        if (StringUtils.hasText(query.actor()) && !query.actor().equals(record.actor())) {
            return false;
        }
        if (StringUtils.hasText(query.action()) && !query.action().equals(record.action())) {
            return false;
        }
        if (StringUtils.hasText(query.resource()) && !query.resource().equals(record.resource())) {
            return false;
        }
        if (!deviceFilter.isEmpty()
                && (record.resource() == null
                        || !record.resource().toLowerCase().contains(deviceFilter))) {
            return false;
        }
        return matchesDecisionAndKeyword(record, query);
    }

    /** FR-AUD-03：决策/结果精确过滤（大小写不敏感）与跨字段模糊关键字过滤。 */
    private static boolean matchesDecisionAndKeyword(AuditRecord record, AuditQuery query) {
        if (StringUtils.hasText(query.decision())) {
            if (record.decision() == null || !query.decision().trim().equalsIgnoreCase(record.decision().trim())) {
                return false;
            }
        }
        if (StringUtils.hasText(query.keyword())) {
            String term = query.keyword().trim().toLowerCase();
            StringBuilder haystack = new StringBuilder();
            for (String part : new String[] {
                record.actor(),
                record.action(),
                record.resource(),
                record.decision(),
                record.reason(),
                record.beforeState(),
                record.afterState(),
                record.requestId()
            }) {
                if (part != null) {
                    haystack.append(part.toLowerCase()).append('\n');
                }
            }
            if (!haystack.toString().contains(term)) {
                return false;
            }
        }
        return true;
    }

    private List<AuditRecord> regionRecords(
            TenantContext context, AuditQuery query, String traceId, String deviceIdHash) {
        if (dataPlaneClient == null) {
            return List.of();
        }
        List<AuditRecord> records = new ArrayList<>();
        long fetched = 0;
        for (int page = 1; page <= MAX_REGION_PAGES; page++) {
            DataPlanePage<RegionAuditRecord> result = dataPlaneClient.listAuditRecords(
                    context,
                    context.tenantId(),
                    context.regionId(),
                    page,
                    REGION_PAGE_SIZE,
                    query.actor(),
                    query.action(),
                    query.resource(),
                    traceId,
                    deviceIdHash,
                    query.decision(),
                    query.keyword(),
                    query.from(),
                    query.to());
            if (result == null || result.items() == null || result.items().isEmpty()) {
                break;
            }
            for (RegionAuditRecord item : result.items()) {
                AuditRecord mapped = toAuditRecord(context, item);
                if (matchesDecisionAndKeyword(mapped, query)) {
                    records.add(mapped);
                }
            }
            fetched += result.items().size();
            if (result.total() > 0 && fetched >= result.total()) {
                break;
            }
            if (result.total() <= 0 && result.items().size() < REGION_PAGE_SIZE) {
                break;
            }
        }
        return records;
    }

    private static AuditRecord toAuditRecord(TenantContext context, RegionAuditRecord region) {
        String result = region.result() == null ? "" : region.result().trim().toUpperCase();
        String decision = switch (result) {
            case "SUCCESS" -> "ALLOW";
            case "FAILURE" -> "FAIL";
            case "DENIED" -> "DENY";
            default -> result.isEmpty() ? "UNKNOWN" : result;
        };
        String reason = StringUtils.hasText(region.traceId()) ? "traceId=" + region.traceId() : null;
        return new AuditRecord(
                parseUuid(region.id()),
                parseUuidOrDefault(region.tenantId(), context.tenantId()),
                parseUuidOrDefault(region.regionId(), context.regionId()),
                region.chainScope(),
                region.sequence(),
                region.actor(),
                Set.of(),
                region.action(),
                region.resource(),
                jsonText(region.beforeState()),
                jsonText(region.afterState()),
                decision,
                reason,
                null,
                null,
                region.occurredAt(),
                region.previousHash(),
                region.hash());
    }

    private static String jsonText(tools.jackson.databind.JsonNode node) {
        return node == null || node.isNull() ? null : node.toString();
    }

    private static UUID parseUuid(String value) {
        return parseUuidOrDefault(value, new UUID(0L, 0L));
    }

    private static UUID parseUuidOrDefault(String value, UUID fallback) {
        if (!StringUtils.hasText(value)) {
            return fallback;
        }
        try {
            return UUID.fromString(value);
        } catch (IllegalArgumentException ex) {
            return fallback;
        }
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

    private static String filterSummary(AuditQuery query, String traceId, String deviceIdHash) {
        return "from=" + query.from()
                + ",to=" + query.to()
                + ",actor=" + query.actor()
                + ",action=" + query.action()
                + ",resource=" + query.resource()
                + ",decision=" + query.decision()
                + ",keyword=" + (StringUtils.hasText(query.keyword()) ? "present" : "")
                + ",traceId=" + traceId
                + ",deviceIdHash=" + deviceIdHash
                + ",page=" + query.page()
                + ",pageSize=" + query.pageSize()
                + ",cursor=" + (query.cursor() == null ? "" : "present")
                + ",limit=" + query.limit();
    }
}
