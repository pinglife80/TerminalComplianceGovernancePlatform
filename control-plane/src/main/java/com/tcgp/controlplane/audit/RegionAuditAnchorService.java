package com.tcgp.controlplane.audit;

import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.time.LocalDate;
import java.time.format.DateTimeParseException;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.UUID;
import java.util.regex.Pattern;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

/**
 * 控制面区域审计根哈希锚点接收、跨日连续性校验与状态查询（M3-07、系统设计 §8.6）。
 * 冲突时写入 DENY 审计、发出 CRITICAL 告警并拒绝接收，防止锚点回退或分叉。
 */
@Service
public class RegionAuditAnchorService {

    private static final Pattern HEX64 = Pattern.compile("^[0-9a-f]{64}$");
    private static final Pattern DATE = Pattern.compile("^\\d{4}-\\d{2}-\\d{2}$");
    private static final String ZERO_HASH = "0".repeat(64);

    private final RegionAuditAnchorStore store;
    private final AuditSink auditSink;
    private final AuditAlertSink alertSink;

    public RegionAuditAnchorService(
            RegionAuditAnchorStore store, AuditSink auditSink, AuditAlertSink alertSink) {
        this.store = store;
        this.auditSink = auditSink;
        this.alertSink = alertSink;
    }

    public RegionAuditAnchorReport record(
            TenantContext context, RegionAuditAnchorReport report) {
        RegionAuditAnchorReport normalized = validate(context, report);
        List<RegionAuditAnchorReport> existing =
                store.list(context.tenantId(), normalized.chainScope());
        RegionAuditAnchorReport sameDate = null;
        RegionAuditAnchorReport previous = null;
        for (RegionAuditAnchorReport anchor : existing) {
            if (anchor.anchorDate().equals(normalized.anchorDate())) {
                sameDate = anchor;
            }
            if (anchor.anchorDate().compareTo(normalized.anchorDate()) > 0) {
                reject(context, normalized, "锚点日期早于中心已接收最新锚点");
            }
            if (anchor.anchorDate().compareTo(normalized.anchorDate()) < 0
                    && (previous == null
                            || anchor.anchorDate().compareTo(previous.anchorDate()) > 0)) {
                previous = anchor;
            }
        }
        if (sameDate != null) {
            if (sameContent(sameDate, normalized)) {
                return sameDate;
            }
            if (normalized.chainLength() < sameDate.chainLength()) {
                reject(context, normalized, "同一日期锚点链长度回退");
            }
            if (normalized.chainLength() == sameDate.chainLength()) {
                reject(context, normalized, "同一日期同链长度的锚点根哈希不一致");
            }
        }
        if (previous != null) {
            if (normalized.chainLength() < previous.chainLength()) {
                reject(context, normalized, "锚点链长度小于前一锚点，疑似链回退");
            }
            if (normalized.chainLength() == previous.chainLength()
                    && !normalized.rootHash().equalsIgnoreCase(previous.rootHash())) {
                reject(context, normalized, "相同链长度的锚点根哈希与前序不一致");
            }
            if (StringUtils.hasText(normalized.previousAnchorDate())
                    && !normalized.previousAnchorDate().equals(previous.anchorDate())) {
                reject(context, normalized, "前序锚点日期与中心记录不连续");
            }
            if (StringUtils.hasText(normalized.previousRootHash())
                    && !normalized.previousRootHash().equalsIgnoreCase(previous.rootHash())) {
                reject(context, normalized, "前序锚点根哈希与中心记录不一致");
            }
        } else if (StringUtils.hasText(normalized.previousAnchorDate())
                || StringUtils.hasText(normalized.previousRootHash())) {
            reject(context, normalized, "中心缺失前序锚点，无法校验连续性");
        }
        store.save(normalized);
        audit(context, normalized, "ALLOW", "region-anchor validated");
        return normalized;
    }

    public RegionAuditAnchorStatus status(TenantContext context) {
        String chainScope = "region:" + context.regionId();
        List<RegionAuditAnchorReport> anchors = store.list(context.tenantId(), chainScope);
        List<String> problems = new ArrayList<>();
        for (int index = 0; index < anchors.size(); index++) {
            RegionAuditAnchorReport anchor = anchors.get(index);
            if (anchor.chainLength() == 0 && !ZERO_HASH.equals(anchor.rootHash())) {
                problems.add("空链锚点根哈希必须为全零: " + anchor.anchorDate());
            }
            if (index == 0) {
                continue;
            }
            RegionAuditAnchorReport previous = anchors.get(index - 1);
            if (anchor.anchorDate().compareTo(previous.anchorDate()) <= 0) {
                problems.add("锚点日期未单调递增: " + anchor.anchorDate());
            }
            if (anchor.chainLength() < previous.chainLength()) {
                problems.add("锚点链长度回退: " + anchor.anchorDate());
            }
            if (anchor.chainLength() == previous.chainLength()
                    && !anchor.rootHash().equalsIgnoreCase(previous.rootHash())) {
                problems.add("相同链长度锚点根哈希不一致: " + anchor.anchorDate());
            }
            if (StringUtils.hasText(anchor.previousAnchorDate())
                    && !anchor.previousAnchorDate().equals(previous.anchorDate())) {
                problems.add("前序锚点日期不连续: " + anchor.anchorDate());
            }
            if (StringUtils.hasText(anchor.previousRootHash())
                    && !anchor.previousRootHash().equalsIgnoreCase(previous.rootHash())) {
                problems.add("前序锚点根哈希不一致: " + anchor.anchorDate());
            }
        }
        RegionAuditAnchorReport latest = anchors.isEmpty() ? null : anchors.get(anchors.size() - 1);
        return new RegionAuditAnchorStatus(
                context.tenantId(),
                context.regionId(),
                chainScope,
                problems.isEmpty(),
                problems,
                latest == null ? null : latest.anchorDate(),
                latest == null ? null : latest.rootHash(),
                latest == null ? 0 : latest.chainLength(),
                anchors,
                Instant.now());
    }

    private RegionAuditAnchorReport validate(
            TenantContext context, RegionAuditAnchorReport report) {
        if (context == null) {
            throw new IllegalArgumentException("缺少租户或区域上下文");
        }
        if (report == null) {
            throw new IllegalArgumentException("锚点请求体不能为空");
        }
        UUID tenantId = report.tenantId() == null ? context.tenantId() : report.tenantId();
        UUID regionId = report.regionId() == null ? context.regionId() : report.regionId();
        if (!tenantId.equals(context.tenantId()) || !regionId.equals(context.regionId())) {
            throw new IllegalArgumentException("锚点租户或区域与请求上下文不一致");
        }
        String expectedScope = "region:" + context.regionId();
        String chainScope = trim(report.chainScope());
        if (!expectedScope.equals(chainScope)) {
            throw new IllegalArgumentException("chainScope 必须为 " + expectedScope);
        }
        String anchorDate = validateDate(report.anchorDate(), "anchorDate");
        if (report.chainLength() < 0) {
            throw new IllegalArgumentException("chainLength 不能为负数");
        }
        String rootHash = validateHash(report.rootHash(), "rootHash");
        if (report.chainLength() == 0 && !ZERO_HASH.equals(rootHash)) {
            throw new IllegalArgumentException("空链锚点 rootHash 必须为全零");
        }
        String objectKey = trim(report.objectKey());
        if (!StringUtils.hasText(objectKey) || objectKey.length() > 512) {
            throw new IllegalArgumentException("objectKey 长度必须在 1 到 512 之间");
        }
        String objectChecksum = validateHash(report.objectChecksum(), "objectChecksum");
        String previousAnchorDate = null;
        if (StringUtils.hasText(report.previousAnchorDate())) {
            previousAnchorDate = validateDate(report.previousAnchorDate(), "previousAnchorDate");
        }
        String previousRootHash = null;
        if (StringUtils.hasText(report.previousRootHash())) {
            previousRootHash = validateHash(report.previousRootHash(), "previousRootHash");
        }
        if (report.anchoredAt() == null) {
            throw new IllegalArgumentException("anchoredAt 不能为空");
        }
        return new RegionAuditAnchorReport(
                tenantId,
                regionId,
                chainScope,
                anchorDate,
                report.chainLength(),
                rootHash,
                objectKey,
                objectChecksum,
                previousAnchorDate,
                previousRootHash,
                report.anchoredAt());
    }

    private static String validateDate(String raw, String field) {
        String value = trim(raw);
        if (!DATE.matcher(value).matches()) {
            throw new IllegalArgumentException(field + " 必须为 YYYY-MM-DD");
        }
        try {
            LocalDate.parse(value);
        } catch (DateTimeParseException ex) {
            throw new IllegalArgumentException(field + " 日期非法", ex);
        }
        return value;
    }

    private static String validateHash(String raw, String field) {
        String value = trim(raw).toLowerCase(Locale.ROOT);
        if (!HEX64.matcher(value).matches()) {
            throw new IllegalArgumentException(field + " 必须为 64 位十六进制");
        }
        return value;
    }

    private void reject(
            TenantContext context, RegionAuditAnchorReport report, String reason) {
        audit(context, report, "DENY", reason);
        alertSink.raise(new AuditAlert(
                "AUDIT_ANCHOR_CONFLICT",
                "CRITICAL",
                context.tenantId(),
                context.regionId(),
                report.chainScope(),
                "区域审计锚点连续性校验失败: " + reason,
                Instant.now()));
        throw new AuditAnchorConflictException(reason);
    }

    private void audit(
            TenantContext context,
            RegionAuditAnchorReport report,
            String decision,
            String reason) {
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                "audit.anchor.report",
                "audit:chain",
                null,
                "chainScope=" + report.chainScope()
                        + ";anchorDate=" + report.anchorDate()
                        + ";chainLength=" + report.chainLength()
                        + ";rootHash=" + report.rootHash(),
                decision,
                reason,
                context.requestId(),
                context.userAgent(),
                Instant.now()));
    }

    private static boolean sameContent(
            RegionAuditAnchorReport left, RegionAuditAnchorReport right) {
        return left.chainLength() == right.chainLength()
                && left.rootHash().equalsIgnoreCase(right.rootHash())
                && left.objectKey().equals(right.objectKey())
                && left.objectChecksum().equalsIgnoreCase(right.objectChecksum());
    }

    private static String trim(String value) {
        return value == null ? "" : value.trim();
    }
}
