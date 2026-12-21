package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.rule.RuleRegressionService.RegressionReport;
import com.tcgp.controlplane.rule.RuleRegressionService.RegressionRequest;
import com.tcgp.controlplane.rule.RuleRegressionService.RegressionSample;
import com.tcgp.controlplane.security.TenantContext;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.Duration;
import java.time.Instant;
import java.time.temporal.ChronoUnit;
import java.util.Comparator;
import java.util.HexFormat;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import java.util.function.Function;
import java.util.stream.Collectors;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

@Service
@Transactional(readOnly = true)
public class RuleReleaseService {

    private static final Set<String> BLOCKING_ACTIONS =
            Set.of("BLOCK", "QUARANTINE", "PORT_ISOLATE", "VLAN_MOVE");
    private static final Duration IDEMPOTENCY_RETENTION = Duration.ofHours(24);

    private final RuleVersionStore versionStore;
    private final RuleCompiler compiler;
    private final RuleRegressionService regressionService;
    private final AuditSink auditSink;
    private final RuleReleaseRepository repository;
    private final ObjectMapper objectMapper;

    public RuleReleaseService(
            RuleVersionStore versionStore,
            RuleCompiler compiler,
            RuleRegressionService regressionService,
            AuditSink auditSink,
            RuleReleaseRepository repository,
            ObjectMapper objectMapper) {
        this.versionStore = versionStore;
        this.compiler = compiler;
        this.regressionService = regressionService;
        this.auditSink = auditSink;
        this.repository = repository;
        this.objectMapper = objectMapper;
    }

    @Transactional
    public synchronized RuleRelease publish(
            TenantContext context, PublishRequest request, String idempotencyKey) {
        JsonNode rule = request == null ? null : request.rule();
        if (rule == null || !rule.isObject()) {
            throw invalid("$.rule", "RULE_REQUIRED", "必须提供待发布的规则");
        }
        JsonNode idNode = rule.get("id");
        if (idNode == null || !idNode.isTextual() || idNode.asText().isBlank()) {
            throw invalid("$.rule.id", "RULE_ID_REQUIRED", "规则必须包含 id");
        }
        String ruleId = idNode.asText();
        String key = normalizeKey(idempotencyKey);
        repository.scope(context.tenantId(), context.regionId());
        RuleRelease replay = replay(context, "PUBLISH", key, request);
        if (replay != null) {
            return replay;
        }
        repository.lockRule(context.tenantId(), context.regionId(), ruleId);

        String fingerprint = compiler.contentChecksum(rule);
        RuleRelease latest = repository.latest(context.tenantId(), context.regionId(), ruleId).orElse(null);
        if (latest != null && latest.contentFingerprint().equals(fingerprint)) {
            RuleRelease result = latest;
            if (latest.status() == RuleReleaseStatus.VALIDATED && hasApproval(request)) {
                result = update(latest, RuleReleaseStatus.DISTRIBUTING, context.userId());
                repository.setDesired(result);
                audit(context, "rule.release.approve", "rule:" + ruleId,
                        releaseState(latest), releaseState(result), "APPROVE",
                        "releaseId=" + latest.releaseId() + ",approvalId=" + request.approvalId());
            }
            saveReplay(context, "PUBLISH", key, request, result);
            return result;
        }

        RegressionReport regression = regressionService.run(
                context, new RegressionRequest(rule, request.samples()));
        if (regression.failed() != 0) {
            throw invalid("$.samples", "REGRESSION_FAILED", "样例回归失败，禁止发布");
        }

        RuleVersionStore.PublishedRule published = versionStore.publish(context, rule);
        CompiledRule compiled = compiler.compile(context.tenantId(), published.dsl());
        boolean requiresApproval = compiled.requireApproval()
                || BLOCKING_ACTIONS.contains(compiled.actionType());
        boolean approved = !requiresApproval || hasApproval(request);
        RuleReleaseStatus status = approved ? RuleReleaseStatus.DISTRIBUTING : RuleReleaseStatus.VALIDATED;
        long desiredVersion = repository.nextDesiredVersion(context.tenantId(), context.regionId());
        Instant now = now();
        RuleRelease release = new RuleRelease(
                UUID.randomUUID(),
                context.tenantId(),
                context.regionId(),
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
        repository.insert(release);
        if (approved) {
            repository.setDesired(release);
        }
        audit(context, "rule.release.publish", "rule:" + ruleId,
                latest == null ? "absent" : releaseState(latest), releaseState(release),
                approved ? "PUBLISH" : "PENDING_APPROVAL",
                "ruleVersion=" + published.version() + ",desiredVersion=" + desiredVersion
                        + ",requiresApproval=" + requiresApproval
                        + ",regressionPassed=" + regression.passed());
        saveReplay(context, "PUBLISH", key, request, release);
        return release;
    }

    @Transactional
    public synchronized RuleRelease approve(
            TenantContext context, ApproveRequest request, String idempotencyKey) {
        if (request == null || request.releaseId() == null) {
            throw invalid("$.releaseId", "RELEASE_ID_REQUIRED", "必须提供 releaseId");
        }
        String key = normalizeKey(idempotencyKey);
        repository.scope(context.tenantId(), context.regionId());
        RuleRelease replay = replay(context, "APPROVE", key, request);
        if (replay != null) {
            return replay;
        }
        RuleRelease release = repository.byId(context.tenantId(), context.regionId(), request.releaseId())
                .orElseThrow(() -> invalid("$.releaseId", "RELEASE_NOT_FOUND", "发布记录不存在"));
        repository.lockRule(context.tenantId(), context.regionId(), release.ruleId());
        if (release.status() != RuleReleaseStatus.VALIDATED) {
            saveReplay(context, "APPROVE", key, request, release);
            return release;
        }
        RuleRelease approved = update(release, RuleReleaseStatus.DISTRIBUTING, context.userId());
        repository.setDesired(approved);
        audit(context, "rule.release.approve", "rule:" + release.ruleId(),
                releaseState(release), releaseState(approved), "APPROVE",
                "releaseId=" + release.releaseId() + ",ruleVersion=" + release.ruleVersion());
        saveReplay(context, "APPROVE", key, request, approved);
        return approved;
    }

    @Transactional
    public synchronized RuleRelease ack(TenantContext context, AckRequest request, String idempotencyKey) {
        if (request == null || request.ruleId() == null || request.ruleId().isBlank()) {
            throw invalid("$.ruleId", "RULE_ID_REQUIRED", "必须提供 ruleId");
        }
        if (request.actualVersion() == null || request.actualVersion() < 0) {
            throw invalid("$.actualVersion", "ACTUAL_VERSION_REQUIRED", "必须提供非负的实际生效版本");
        }
        if (request.checksum() == null || request.checksum().isBlank()) {
            throw invalid("$.checksum", "ACK_CHECKSUM_REQUIRED", "ACK 必须提供规则 checksum");
        }
        String key = normalizeKey(idempotencyKey);
        repository.scope(context.tenantId(), context.regionId());
        RuleRelease replay = replay(context, "ACK", key, request);
        if (replay != null) {
            return replay;
        }
        repository.lockRule(context.tenantId(), context.regionId(), request.ruleId());
        RuleRelease current = repository.desired(context.tenantId(), context.regionId(), request.ruleId())
                .orElseThrow(() -> invalid("$.ruleId", "RELEASE_NOT_FOUND", "规则尚未在当前区域发布"));

        boolean checksumMatches = current.checksum().equals(request.checksum());
        String outcome = checksumMatches ? request.outcome() : "CHECKSUM_MISMATCH";
        repository.recordActual(new RegionActualState(
                context.tenantId(),
                context.regionId(),
                request.ruleId(),
                request.actualVersion(),
                request.checksum(),
                request.desiredVersion(),
                outcome,
                now()));

        RuleRelease result;
        String decision;
        if (!checksumMatches) {
            result = deactivate(current);
            decision = "CHECKSUM_MISMATCH";
        } else if ("FAILED".equalsIgnoreCase(request.outcome())) {
            result = isDesired(current.status())
                    ? update(current, RuleReleaseStatus.FAILED, current.approvedBy())
                    : current;
            decision = "FAIL";
        } else {
            boolean desiredMatches = request.desiredVersion() == null
                    || request.desiredVersion() == current.desiredVersion();
            if (desiredMatches && request.actualVersion() == current.ruleVersion() && isDesired(current.status())) {
                result = current.status() == RuleReleaseStatus.ACTIVE
                        ? current
                        : update(current, RuleReleaseStatus.ACTIVE, current.approvedBy());
                decision = "ACK";
            } else {
                result = deactivate(current);
                decision = "OUT_OF_SYNC";
            }
        }
        audit(context, "rule.release.ack", "rule:" + request.ruleId(),
                releaseState(current), releaseState(result), decision,
                "ruleVersion=" + request.actualVersion() + ",desiredVersion=" + current.desiredVersion()
                        + ",checksumMatched=" + checksumMatches);
        saveReplay(context, "ACK", key, request, result);
        return result;
    }

    @Transactional
    public synchronized RuleRelease rollback(
            TenantContext context, RollbackRequest request, String idempotencyKey) {
        if (request == null || request.ruleId() == null || request.ruleId().isBlank()) {
            throw invalid("$.ruleId", "RULE_ID_REQUIRED", "必须提供 ruleId");
        }
        String key = normalizeKey(idempotencyKey);
        repository.scope(context.tenantId(), context.regionId());
        RuleRelease replay = replay(context, "ROLLBACK", key, request);
        if (replay != null) {
            return replay;
        }
        repository.lockRule(context.tenantId(), context.regionId(), request.ruleId());
        RuleRelease current = repository.desired(context.tenantId(), context.regionId(), request.ruleId())
                .orElseThrow(() -> invalid("$.ruleId", "RELEASE_NOT_FOUND", "规则尚未在当前区域发布，无法回滚"));

        List<RuleVersionStore.PublishedRule> versions = versionStore.history(context.tenantId(), request.ruleId());
        RuleVersionStore.PublishedRule target;
        if (request.targetVersion() != null) {
            int targetVersion = request.targetVersion();
            if (targetVersion >= current.ruleVersion()) {
                throw invalid("$.targetVersion", "TARGET_NOT_PREVIOUS", "回滚目标必须早于当前版本");
            }
            target = versions.stream()
                    .filter(item -> item.version() == targetVersion)
                    .findFirst()
                    .orElseThrow(() -> invalid("$.targetVersion", "TARGET_NOT_FOUND", "回滚目标版本不存在"));
        } else {
            target = versions.stream()
                    .filter(item -> item.version() < current.ruleVersion())
                    .max(Comparator.comparingInt(RuleVersionStore.PublishedRule::version))
                    .orElseThrow(() -> invalid("$.ruleId", "NO_ROLLBACK_TARGET", "不存在可回滚的上一版本"));
        }

        update(current, RuleReleaseStatus.ROLLED_BACK, current.approvedBy());
        long desiredVersion = repository.nextDesiredVersion(context.tenantId(), context.regionId());
        Instant now = now();
        RuleRelease release = new RuleRelease(
                UUID.randomUUID(),
                context.tenantId(),
                context.regionId(),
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
        repository.insert(release);
        repository.setDesired(release);
        audit(context, "rule.release.rollback", "rule:" + request.ruleId(),
                releaseState(current), releaseState(release), "ROLLBACK",
                "from=" + current.ruleVersion() + ",to=" + target.version()
                        + ",desiredVersion=" + desiredVersion);
        saveReplay(context, "ROLLBACK", key, request, release);
        return release;
    }

    public DesiredState desiredState(TenantContext context) {
        repository.scope(context.tenantId(), context.regionId());
        List<DesiredRelease> releases = repository.desiredReleases(context.tenantId(), context.regionId()).stream()
                .filter(release -> isDesired(release.status()))
                .map(release -> new DesiredRelease(
                        release.ruleId(),
                        release.ruleVersion(),
                        release.desiredVersion(),
                        release.checksum(),
                        release.status(),
                        release.dsl()))
                .toList();
        return new DesiredState(context.tenantId(), context.regionId(), releases);
    }

    public List<ReleaseDiff> diff(TenantContext context) {
        repository.scope(context.tenantId(), context.regionId());
        Map<String, RegionActualState> actualByRule = repository.actualStates(
                        context.tenantId(), context.regionId()).stream()
                .collect(Collectors.toMap(RegionActualState::ruleId, Function.identity()));
        return repository.desiredReleases(context.tenantId(), context.regionId()).stream()
                .filter(release -> isDesired(release.status()))
                .map(release -> {
                    RegionActualState actual = actualByRule.get(release.ruleId());
                    Integer actualVersion = actual == null ? null : actual.actualVersion();
                    boolean inSync = actualVersion != null
                            && actualVersion == release.ruleVersion()
                            && release.status() == RuleReleaseStatus.ACTIVE
                            && release.checksum().equals(actual.actualChecksum());
                    return new ReleaseDiff(
                            context.regionId(),
                            release.ruleId(),
                            release.desiredVersion(),
                            release.ruleVersion(),
                            actualVersion,
                            actual == null ? null : actual.desiredVersion(),
                            inSync,
                            release.status());
                })
                .sorted(Comparator.comparing(ReleaseDiff::ruleId))
                .toList();
    }

    public List<RuleRelease> latestReleases(TenantContext context) {
        repository.scope(context.tenantId(), context.regionId());
        return repository.latestReleases(context.tenantId(), context.regionId());
    }

    public List<RuleRelease> history(UUID tenantId, UUID regionId, String ruleId) {
        repository.scope(tenantId, regionId);
        return repository.history(tenantId, regionId, ruleId);
    }

    private RuleRelease update(RuleRelease original, RuleReleaseStatus status, String approvedBy) {
        RuleRelease updated = new RuleRelease(
                original.releaseId(),
                original.tenantId(),
                original.regionId(),
                original.ruleId(),
                original.ruleVersion(),
                original.desiredVersion(),
                original.checksum(),
                original.contentFingerprint(),
                status,
                original.requiresApproval(),
                approvedBy,
                original.createdAt(),
                now(),
                original.dsl());
        repository.update(original, updated);
        return updated;
    }

    private RuleRelease deactivate(RuleRelease current) {
        return current.status() == RuleReleaseStatus.ACTIVE
                ? update(current, RuleReleaseStatus.DISTRIBUTING, current.approvedBy())
                : current;
    }

    private RuleRelease replay(
            TenantContext context, String operation, String key, Object request) {
        if (key == null) {
            return null;
        }
        repository.lockIdempotency(context.tenantId(), context.regionId(), operation, key);
        Optional<RuleReleaseRepository.IdempotencyRecord> record = repository.idempotency(
                context.tenantId(), context.regionId(), operation, key);
        if (record.isEmpty()) {
            return null;
        }
        if (!record.get().requestHash().equals(requestHash(request))) {
            throw new RuleConflictException("Idempotency-Key 已用于不同请求");
        }
        return objectMapper.readValue(record.get().responseJson(), RuleRelease.class);
    }

    private void saveReplay(
            TenantContext context, String operation, String key, Object request, RuleRelease result) {
        if (key == null) {
            return;
        }
        Instant createdAt = now();
        repository.saveIdempotency(
                context.tenantId(),
                context.regionId(),
                operation,
                key,
                requestHash(request),
                objectMapper.writeValueAsString(result),
                createdAt,
                createdAt.plus(IDEMPOTENCY_RETENTION));
    }

    private String requestHash(Object request) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            byte[] canonical = objectMapper.writeValueAsString(request).getBytes(StandardCharsets.UTF_8);
            return HexFormat.of().formatHex(digest.digest(canonical));
        } catch (NoSuchAlgorithmException ex) {
            throw new IllegalStateException("JVM 不支持 SHA-256", ex);
        }
    }

    private static String normalizeKey(String key) {
        if (key == null || key.isBlank()) {
            return null;
        }
        String normalized = key.trim();
        if (normalized.length() > 200) {
            throw invalid("$.idempotencyKey", "IDEMPOTENCY_KEY_TOO_LONG", "Idempotency-Key 不得超过 200 字符");
        }
        return normalized;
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
                now()));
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

    private static Instant now() {
        return Instant.now().truncatedTo(ChronoUnit.MICROS);
    }

    private static RuleValidationException invalid(String path, String code, String message) {
        return new RuleValidationException(List.of(new RuleValidationError(path, code, message)));
    }

    public record PublishRequest(JsonNode rule, String approvalId, List<RegressionSample> samples) {
    }

    public record ApproveRequest(UUID releaseId) {
    }

    public record AckRequest(
            String ruleId, Long desiredVersion, Integer actualVersion, String outcome, String checksum) {
    }

    public record RollbackRequest(String ruleId, Integer targetVersion) {
    }

    public record RuleRelease(
            UUID releaseId,
            UUID tenantId,
            UUID regionId,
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
            String actualChecksum,
            Long desiredVersion,
            String outcome,
            Instant reportedAt) {
    }
}
