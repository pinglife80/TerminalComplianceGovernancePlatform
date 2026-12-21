package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.concurrent.atomic.AtomicLong;
import org.springframework.stereotype.Service;
import tools.jackson.databind.JsonNode;

/**
 * 规则/策略发布与期望状态：不可变版本、期望状态版本号、区域上报与实际版本差异、
 * 回滚与最小审批桩。当前为单区域内存实现，接口语义与系统设计 §5.5、§5.6 对齐。
 */
@Service
public class RuleReleaseService {

    private static final Set<String> BLOCKING_ACTIONS =
            Set.of("BLOCK", "QUARANTINE", "PORT_ISOLATE", "VLAN_MOVE");

    private final RuleVersionStore versionStore;
    private final RuleCompiler compiler;
    private final AuditSink auditSink;

    private final Map<UUID, Map<String, CopyOnWriteArrayList<RuleRelease>>> releasesByTenant =
            new ConcurrentHashMap<>();
    private final Map<UUID, RuleRelease> releasesById = new ConcurrentHashMap<>();
    private final Map<String, RegionActualState> actualStates = new ConcurrentHashMap<>();
    private final Map<UUID, AtomicLong> desiredVersions = new ConcurrentHashMap<>();

    public RuleReleaseService(
            RuleVersionStore versionStore, RuleCompiler compiler, AuditSink auditSink) {
        this.versionStore = versionStore;
        this.compiler = compiler;
        this.auditSink = auditSink;
    }

    /**
     * 发布规则：生成不可变版本与单调递增的期望状态版本号。
     * 相同内容重复发布返回既有版本（幂等）；阻断类规则缺少审批时停在 VALIDATED，不进入期望状态。
     */
    public synchronized RuleRelease publish(TenantContext context, PublishRequest request) {
        JsonNode rule = request == null ? null : request.rule();
        if (rule == null || !rule.isObject()) {
            throw invalid("$.rule", "RULE_REQUIRED", "必须提供待发布的规则");
        }
        JsonNode idNode = rule.get("id");
        if (idNode == null || !idNode.isTextual() || idNode.asText().isBlank()) {
            throw invalid("$.rule.id", "RULE_ID_REQUIRED", "规则必须包含 id");
        }
        String ruleId = idNode.asText();
        String fingerprint = compiler.contentChecksum(rule);
        CopyOnWriteArrayList<RuleRelease> history = historyList(context.tenantId(), ruleId);

        RuleRelease latest = latest(history);
        if (latest != null && latest.contentFingerprint().equals(fingerprint)) {
            if (latest.status() == RuleReleaseStatus.VALIDATED && hasApproval(request)) {
                RuleRelease approved = update(latest, RuleReleaseStatus.DISTRIBUTING, context.userId());
                audit(context, "rule.release.approve", "rule:" + ruleId,
                        releaseState(latest), releaseState(approved), "APPROVE",
                        "releaseId=" + latest.releaseId() + ",approvalId=" + request.approvalId());
                return approved;
            }
            return latest;
        }

        RuleVersionStore.PublishedRule published = versionStore.publish(context, rule);
        CompiledRule compiled = compiler.compile(context.tenantId(), published.dsl());
        boolean requiresApproval = compiled.requireApproval()
                || BLOCKING_ACTIONS.contains(compiled.actionType());
        boolean approved = !requiresApproval || hasApproval(request);
        RuleReleaseStatus status =
                approved ? RuleReleaseStatus.DISTRIBUTING : RuleReleaseStatus.VALIDATED;
        long desiredVersion = nextDesiredVersion(context.tenantId());
        Instant now = Instant.now();
        RuleRelease release = new RuleRelease(
                UUID.randomUUID(),
                context.tenantId(),
                ruleId,
                published.version(),
                desiredVersion,
                published.checksum(),
                fingerprint,
                status,
                requiresApproval,
                approved ? context.userId() : null,
                now,
                now,
                published.dsl());
        history.add(release);
        releasesById.put(release.releaseId(), release);
        audit(context, "rule.release.publish", "rule:" + ruleId,
                latest == null ? "absent" : releaseState(latest),
                releaseState(release),
                approved ? "PUBLISH" : "PENDING_APPROVAL",
                "ruleVersion=" + published.version() + ",desiredVersion=" + desiredVersion
                        + ",requiresApproval=" + requiresApproval);
        return release;
    }

    /**
     * 最小审批桩：将待审批的发布推进到可下发状态，重复审批幂等。
     */
    public synchronized RuleRelease approve(TenantContext context, ApproveRequest request) {
        if (request == null || request.releaseId() == null) {
            throw invalid("$.releaseId", "RELEASE_ID_REQUIRED", "必须提供 releaseId");
        }
        RuleRelease release = releasesById.get(request.releaseId());
        if (release == null || !release.tenantId().equals(context.tenantId())) {
            throw invalid("$.releaseId", "RELEASE_NOT_FOUND", "发布记录不存在");
        }
        if (release.status() != RuleReleaseStatus.VALIDATED) {
            return release;
        }
        RuleRelease approved =
                update(release, RuleReleaseStatus.DISTRIBUTING, context.userId());
        audit(context, "rule.release.approve", "rule:" + release.ruleId(),
                releaseState(release), releaseState(approved), "APPROVE",
                "releaseId=" + release.releaseId() + ",ruleVersion=" + release.ruleVersion());
        return approved;
    }

    /**
     * 区域上报实际生效版本。实际版本与期望一致时进入 ACTIVE；上报失败则标记 FAILED 供回滚。
     */
    public synchronized RuleRelease ack(TenantContext context, AckRequest request) {
        if (request == null || request.ruleId() == null || request.ruleId().isBlank()) {
            throw invalid("$.ruleId", "RULE_ID_REQUIRED", "必须提供 ruleId");
        }
        if (request.actualVersion() == null || request.actualVersion() < 0) {
            throw invalid("$.actualVersion", "ACTUAL_VERSION_REQUIRED", "必须提供非负的实际生效版本");
        }
        CopyOnWriteArrayList<RuleRelease> history = releasesByTenant
                .getOrDefault(context.tenantId(), Map.of())
                .get(request.ruleId());
        RuleRelease current = latest(history);
        if (current == null) {
            throw invalid("$.ruleId", "RELEASE_NOT_FOUND", "规则尚未发布");
        }

        actualStates.put(
                actualKey(context.tenantId(), context.regionId(), request.ruleId()),
                new RegionActualState(
                        context.tenantId(),
                        context.regionId(),
                        request.ruleId(),
                        request.actualVersion(),
                        request.desiredVersion(),
                        request.outcome(),
                        Instant.now()));

        if ("FAILED".equalsIgnoreCase(request.outcome())) {
            RuleRelease failed = isDesired(current.status())
                    ? update(current, RuleReleaseStatus.FAILED, current.approvedBy())
                    : current;
            audit(context, "rule.release.ack", "rule:" + request.ruleId(),
                    releaseState(current), releaseState(failed), "FAIL",
                    "ruleVersion=" + request.actualVersion() + ",desiredVersion=" + current.desiredVersion());
            return failed;
        }

        boolean desiredMatches = request.desiredVersion() == null
                || request.desiredVersion() == current.desiredVersion();
        if (desiredMatches
                && request.actualVersion() == current.ruleVersion()
                && isDesired(current.status())) {
            RuleRelease active = current.status() == RuleReleaseStatus.ACTIVE
                    ? current
                    : update(current, RuleReleaseStatus.ACTIVE, current.approvedBy());
            audit(context, "rule.release.ack", "rule:" + request.ruleId(),
                    releaseState(current), releaseState(active), "ACK",
                    "ruleVersion=" + request.actualVersion() + ",desiredVersion=" + current.desiredVersion());
            return active;
        }
        audit(context, "rule.release.ack", "rule:" + request.ruleId(),
                releaseState(current), releaseState(current), "OUT_OF_SYNC",
                "actualVersion=" + request.actualVersion() + ",desiredRuleVersion=" + current.ruleVersion());
        return current;
    }

    /**
     * 回滚到上一不可变版本：原发布标记 ROLLED_BACK，期望状态版本号继续递增并写审计。
     */
    public synchronized RuleRelease rollback(TenantContext context, RollbackRequest request) {
        if (request == null || request.ruleId() == null || request.ruleId().isBlank()) {
            throw invalid("$.ruleId", "RULE_ID_REQUIRED", "必须提供 ruleId");
        }
        CopyOnWriteArrayList<RuleRelease> history = releasesByTenant
                .getOrDefault(context.tenantId(), Map.of())
                .get(request.ruleId());
        RuleRelease current = latest(history);
        if (current == null) {
            throw invalid("$.ruleId", "RELEASE_NOT_FOUND", "规则尚未发布，无法回滚");
        }

        List<RuleVersionStore.PublishedRule> versions =
                versionStore.history(context.tenantId(), request.ruleId());
        RuleVersionStore.PublishedRule target;
        if (request.targetVersion() != null) {
            int targetVersion = request.targetVersion();
            if (targetVersion >= current.ruleVersion()) {
                throw invalid("$.targetVersion", "TARGET_NOT_PREVIOUS", "回滚目标必须早于当前版本");
            }
            target = versions.stream()
                    .filter(item -> item.version() == targetVersion)
                    .findFirst()
                    .orElseThrow(() -> invalid(
                            "$.targetVersion", "TARGET_NOT_FOUND", "回滚目标版本不存在"));
        } else {
            target = versions.stream()
                    .filter(item -> item.version() < current.ruleVersion())
                    .max(Comparator.comparingInt(RuleVersionStore.PublishedRule::version))
                    .orElseThrow(() -> invalid(
                            "$.ruleId", "NO_ROLLBACK_TARGET", "不存在可回滚的上一版本"));
        }

        update(current, RuleReleaseStatus.ROLLED_BACK, current.approvedBy());
        long desiredVersion = nextDesiredVersion(context.tenantId());
        Instant now = Instant.now();
        RuleRelease release = new RuleRelease(
                UUID.randomUUID(),
                context.tenantId(),
                request.ruleId(),
                target.version(),
                desiredVersion,
                target.checksum(),
                compiler.contentChecksum(target.dsl()),
                RuleReleaseStatus.DISTRIBUTING,
                false,
                context.userId(),
                now,
                now,
                target.dsl());
        history.add(release);
        releasesById.put(release.releaseId(), release);
        audit(context, "rule.release.rollback", "rule:" + request.ruleId(),
                releaseState(current), releaseState(release), "ROLLBACK",
                "from=" + current.ruleVersion() + ",to=" + target.version()
                        + ",desiredVersion=" + desiredVersion);
        return release;
    }

    /**
     * 区域拉取期望状态：仅包含已审批、可下发的发布，待审批版本不下发。
     */
    public DesiredState desiredState(TenantContext context) {
        List<DesiredRelease> releases = new ArrayList<>();
        for (Map.Entry<String, CopyOnWriteArrayList<RuleRelease>> entry
                : releasesByTenant.getOrDefault(context.tenantId(), Map.of()).entrySet()) {
            RuleRelease release = latest(entry.getValue());
            if (release != null && isDesired(release.status())) {
                releases.add(new DesiredRelease(
                        release.ruleId(),
                        release.ruleVersion(),
                        release.desiredVersion(),
                        release.checksum(),
                        release.status(),
                        release.dsl()));
            }
        }
        releases.sort(Comparator.comparing(DesiredRelease::ruleId));
        return new DesiredState(context.tenantId(), context.regionId(), List.copyOf(releases));
    }

    /**
     * 当前区域的期望与实际版本差异，供对账与排障查询。
     */
    public List<ReleaseDiff> diff(TenantContext context) {
        List<ReleaseDiff> diffs = new ArrayList<>();
        for (Map.Entry<String, CopyOnWriteArrayList<RuleRelease>> entry
                : releasesByTenant.getOrDefault(context.tenantId(), Map.of()).entrySet()) {
            RuleRelease release = latest(entry.getValue());
            if (release == null || !isDesired(release.status())) {
                continue;
            }
            RegionActualState actual =
                    actualStates.get(actualKey(context.tenantId(), context.regionId(), release.ruleId()));
            Integer actualVersion = actual == null ? null : actual.actualVersion();
            boolean inSync = actualVersion != null
                    && actualVersion == release.ruleVersion()
                    && release.status() == RuleReleaseStatus.ACTIVE;
            diffs.add(new ReleaseDiff(
                    context.regionId(),
                    release.ruleId(),
                    release.desiredVersion(),
                    release.ruleVersion(),
                    actualVersion,
                    actual == null ? null : actual.desiredVersion(),
                    inSync,
                    release.status()));
        }
        diffs.sort(Comparator.comparing(ReleaseDiff::ruleId));
        return List.copyOf(diffs);
    }

    /**
     * 当前租户各规则的最新发布记录（含待审批 VALIDATED），供门户治理页面查看与审批。
     */
    public List<RuleRelease> latestReleases(TenantContext context) {
        List<RuleRelease> result = new ArrayList<>();
        for (CopyOnWriteArrayList<RuleRelease> history
                : releasesByTenant.getOrDefault(context.tenantId(), Map.of()).values()) {
            RuleRelease release = latest(history);
            if (release != null) {
                result.add(release);
            }
        }
        result.sort(Comparator.comparing(RuleRelease::updatedAt).reversed());
        return List.copyOf(result);
    }

    public List<RuleRelease> history(UUID tenantId, String ruleId) {
        return List.copyOf(releasesByTenant
                .getOrDefault(tenantId, Map.of())
                .getOrDefault(ruleId, new CopyOnWriteArrayList<>()));
    }

    private CopyOnWriteArrayList<RuleRelease> historyList(UUID tenantId, String ruleId) {
        return releasesByTenant
                .computeIfAbsent(tenantId, ignored -> new ConcurrentHashMap<>())
                .computeIfAbsent(ruleId, ignored -> new CopyOnWriteArrayList<>());
    }

    private RuleRelease update(RuleRelease original, RuleReleaseStatus status, String approvedBy) {
        RuleRelease updated = new RuleRelease(
                original.releaseId(),
                original.tenantId(),
                original.ruleId(),
                original.ruleVersion(),
                original.desiredVersion(),
                original.checksum(),
                original.contentFingerprint(),
                status,
                original.requiresApproval(),
                approvedBy,
                original.createdAt(),
                Instant.now(),
                original.dsl());
        CopyOnWriteArrayList<RuleRelease> history =
                releasesByTenant.getOrDefault(original.tenantId(), Map.of()).get(original.ruleId());
        if (history != null) {
            for (int i = 0; i < history.size(); i++) {
                if (history.get(i).releaseId().equals(original.releaseId())) {
                    history.set(i, updated);
                    break;
                }
            }
        }
        releasesById.put(updated.releaseId(), updated);
        return updated;
    }

    private long nextDesiredVersion(UUID tenantId) {
        return desiredVersions
                .computeIfAbsent(tenantId, ignored -> new AtomicLong())
                .incrementAndGet();
    }

    private void audit(
            TenantContext context,
            String action,
            String resource,
            String beforeState,
            String afterState,
            String decision,
            String reason) {
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                resource,
                beforeState,
                afterState,
                decision,
                reason,
                context.requestId(),
                context.userAgent(),
                Instant.now()));
    }

    private static String releaseState(RuleRelease release) {
        return "ruleVersion=" + release.ruleVersion()
                + ",desiredVersion=" + release.desiredVersion()
                + ",status=" + release.status();
    }

    private static boolean hasApproval(PublishRequest request) {
        return request != null && request.approvalId() != null && !request.approvalId().isBlank();
    }

    private static boolean isDesired(RuleReleaseStatus status) {
        return status == RuleReleaseStatus.DISTRIBUTING
                || status == RuleReleaseStatus.ACKED
                || status == RuleReleaseStatus.ACTIVE
                || status == RuleReleaseStatus.FAILED;
    }

    private static RuleRelease latest(CopyOnWriteArrayList<RuleRelease> history) {
        return history == null || history.isEmpty() ? null : history.get(history.size() - 1);
    }

    private static String actualKey(UUID tenantId, UUID regionId, String ruleId) {
        return tenantId + "|" + regionId + "|" + ruleId;
    }

    private static RuleValidationException invalid(String path, String code, String message) {
        return new RuleValidationException(List.of(new RuleValidationError(path, code, message)));
    }

    public record PublishRequest(JsonNode rule, String approvalId) {
    }

    public record ApproveRequest(UUID releaseId) {
    }

    public record AckRequest(
            String ruleId, Long desiredVersion, Integer actualVersion, String outcome) {
    }

    public record RollbackRequest(String ruleId, Integer targetVersion) {
    }

    public record RuleRelease(
            UUID releaseId,
            UUID tenantId,
            String ruleId,
            int ruleVersion,
            long desiredVersion,
            String checksum,
            String contentFingerprint,
            RuleReleaseStatus status,
            boolean requiresApproval,
            String approvedBy,
            Instant createdAt,
            Instant updatedAt,
            JsonNode dsl) {
    }

    public record DesiredState(UUID tenantId, UUID regionId, List<DesiredRelease> releases) {
    }

    public record DesiredRelease(
            String ruleId,
            int ruleVersion,
            long desiredVersion,
            String checksum,
            RuleReleaseStatus status,
            JsonNode rule) {
    }

    public record ReleaseDiff(
            UUID regionId,
            String ruleId,
            long desiredVersion,
            int desiredRuleVersion,
            Integer actualVersion,
            Long actualDesiredVersion,
            boolean inSync,
            RuleReleaseStatus status) {
    }

    public record RegionActualState(
            UUID tenantId,
            UUID regionId,
            String ruleId,
            int actualVersion,
            Long desiredVersion,
            String outcome,
            Instant reportedAt) {
    }
}
