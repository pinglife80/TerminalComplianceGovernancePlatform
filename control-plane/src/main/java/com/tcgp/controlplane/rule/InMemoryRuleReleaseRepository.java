package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.rule.RuleReleaseService.ApprovalRecord;
import com.tcgp.controlplane.rule.RuleReleaseService.RegionActualState;
import com.tcgp.controlplane.rule.RuleReleaseService.RuleRelease;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicLong;
import org.springframework.context.annotation.Profile;
import org.springframework.stereotype.Repository;

@Repository
@Profile({"in-memory", "demo"})
public class InMemoryRuleReleaseRepository implements RuleReleaseRepository {

    private final Map<String, List<RuleRelease>> releases = new ConcurrentHashMap<>();
    private final Map<UUID, RuleRelease> releasesById = new ConcurrentHashMap<>();
    private final Map<String, MutableRegionState> regionStates = new ConcurrentHashMap<>();
    private final Map<String, AtomicLong> sequences = new ConcurrentHashMap<>();
    private final Map<String, StoredIdempotency> idempotencyRecords = new ConcurrentHashMap<>();
    private final Map<String, List<ApprovalRecord>> approvalRecords = new ConcurrentHashMap<>();

    @Override
    public void scope(UUID tenantId, UUID regionId) {
        // 所有内存键均显式包含租户和区域。
    }

    @Override
    public void lockRule(UUID tenantId, UUID regionId, String ruleId) {
        // 显式内存 profile 由服务内同步保证单实例写入。
    }

    @Override
    public void lockIdempotency(UUID tenantId, UUID regionId, String operation, String key) {
        // 共享存储实现通过数据库事务锁支持多实例。
    }

    @Override
    public Optional<RuleRelease> byId(UUID tenantId, UUID regionId, UUID releaseId) {
        return Optional.ofNullable(releasesById.get(releaseId))
                .filter(release -> release.tenantId().equals(tenantId) && release.regionId().equals(regionId))
                .map(InMemoryRuleReleaseRepository::copy);
    }

    @Override
    public Optional<RuleRelease> latest(UUID tenantId, UUID regionId, String ruleId) {
        return history(tenantId, regionId, ruleId).stream()
                .max(Comparator.comparingLong(RuleRelease::desiredVersion));
    }

    @Override
    public Optional<RuleRelease> desired(UUID tenantId, UUID regionId, String ruleId) {
        MutableRegionState state = regionStates.get(key(tenantId, regionId, ruleId));
        return state == null ? Optional.empty() : Optional.of(copy(state.desired));
    }

    @Override
    public List<RuleRelease> history(UUID tenantId, UUID regionId, String ruleId) {
        return releases.getOrDefault(key(tenantId, regionId, ruleId), List.of()).stream()
                .sorted(Comparator.comparingLong(RuleRelease::desiredVersion))
                .map(InMemoryRuleReleaseRepository::copy)
                .toList();
    }

    @Override
    public List<RuleRelease> desiredReleases(UUID tenantId, UUID regionId) {
        return regionStates.entrySet().stream()
                .filter(entry -> entry.getKey().startsWith(tenantId + "|" + regionId + "|"))
                .map(entry -> copy(entry.getValue().desired))
                .sorted(Comparator.comparing(RuleRelease::ruleId))
                .toList();
    }

    @Override
    public List<RuleRelease> latestReleases(UUID tenantId, UUID regionId) {
        Map<String, RuleRelease> latest = new LinkedHashMap<>();
        historyPrefix(tenantId, regionId).forEach(release -> latest.merge(
                release.ruleId(),
                release,
                (left, right) -> left.desiredVersion() >= right.desiredVersion() ? left : right));
        return latest.values().stream()
                .sorted(Comparator.comparing(RuleRelease::updatedAt).reversed())
                .map(InMemoryRuleReleaseRepository::copy)
                .toList();
    }

    @Override
    public synchronized void insert(RuleRelease release) {
        releases.computeIfAbsent(
                        key(release.tenantId(), release.regionId(), release.ruleId()),
                        ignored -> new ArrayList<>())
                .add(copy(release));
        releasesById.put(release.releaseId(), copy(release));
    }

    @Override
    public synchronized void update(RuleRelease original, RuleRelease updated) {
        String key = key(original.tenantId(), original.regionId(), original.ruleId());
        List<RuleRelease> history = releases.getOrDefault(key, List.of());
        for (int index = 0; index < history.size(); index++) {
            if (history.get(index).releaseId().equals(original.releaseId())) {
                history.set(index, copy(updated));
                break;
            }
        }
        releasesById.put(updated.releaseId(), copy(updated));
        MutableRegionState state = regionStates.get(key);
        if (state != null && state.desired.releaseId().equals(original.releaseId())) {
            state.desired = copy(updated);
        }
    }

    @Override
    public void insertApproval(ApprovalRecord approval) {
        approvalRecords
                .computeIfAbsent(
                        approvalKey(
                                approval.tenantId(), approval.regionId(), approval.releaseId()),
                        ignored -> new ArrayList<>())
                .add(approval);
    }

    @Override
    public List<ApprovalRecord> approvals(UUID tenantId, UUID regionId, UUID releaseId) {
        List<ApprovalRecord> records =
                approvalRecords.getOrDefault(approvalKey(tenantId, regionId, releaseId), List.of());
        return records.stream()
                .sorted(Comparator.comparing(ApprovalRecord::decidedAt).reversed())
                .toList();
    }

    private static String approvalKey(UUID tenantId, UUID regionId, UUID releaseId) {
        return tenantId + "|" + regionId + "|" + releaseId;
    }

    @Override
    public long nextDesiredVersion(UUID tenantId, UUID regionId) {
        return sequences.computeIfAbsent(tenantId + "|" + regionId, ignored -> new AtomicLong())
                .incrementAndGet();
    }

    @Override
    public synchronized void setDesired(RuleRelease release) {
        MutableRegionState state = regionStates.computeIfAbsent(
                key(release.tenantId(), release.regionId(), release.ruleId()),
                ignored -> new MutableRegionState());
        state.desired = copy(release);
    }

    @Override
    public synchronized void recordActual(RegionActualState actual) {
        MutableRegionState state = regionStates.get(key(actual.tenantId(), actual.regionId(), actual.ruleId()));
        if (state == null) {
            throw new RuleConflictException("区域期望状态不存在");
        }
        state.actual = actual;
    }

    @Override
    public List<RegionActualState> actualStates(UUID tenantId, UUID regionId) {
        return regionStates.entrySet().stream()
                .filter(entry -> entry.getKey().startsWith(tenantId + "|" + regionId + "|"))
                .map(entry -> entry.getValue().actual)
                .filter(java.util.Objects::nonNull)
                .toList();
    }

    @Override
    public Optional<IdempotencyRecord> idempotency(
            UUID tenantId, UUID regionId, String operation, String key) {
        StoredIdempotency stored = idempotencyRecords.get(idemKey(tenantId, regionId, operation, key));
        if (stored == null || stored.expiresAt.isBefore(Instant.now())) {
            return Optional.empty();
        }
        return Optional.of(new IdempotencyRecord(stored.requestHash, stored.responseJson));
    }

    @Override
    public synchronized void saveIdempotency(
            UUID tenantId,
            UUID regionId,
            String operation,
            String key,
            String requestHash,
            String responseJson,
            Instant createdAt,
            Instant expiresAt) {
        idempotencyRecords.put(
                idemKey(tenantId, regionId, operation, key),
                new StoredIdempotency(requestHash, responseJson, expiresAt));
    }

    private List<RuleRelease> historyPrefix(UUID tenantId, UUID regionId) {
        return releases.entrySet().stream()
                .filter(entry -> entry.getKey().startsWith(tenantId + "|" + regionId + "|"))
                .flatMap(entry -> entry.getValue().stream())
                .map(InMemoryRuleReleaseRepository::copy)
                .toList();
    }

    private static RuleRelease copy(RuleRelease release) {
        return new RuleRelease(
                release.releaseId(),
                release.tenantId(),
                release.regionId(),
                release.ruleId(),
                release.ruleVersion(),
                release.desiredVersion(),
                release.checksum(),
                release.contentFingerprint(),
                release.status(),
                release.requiresApproval(),
                release.approvedBy(),
                release.submittedBy(),
                release.createdAt(),
                release.updatedAt(),
                release.dsl().deepCopy(),
                release.rolloutMode(),
                release.canaryPercent(),
                release.effectiveFrom(),
                release.effectiveUntil());
    }

    private static String key(UUID tenantId, UUID regionId, String ruleId) {
        return tenantId + "|" + regionId + "|" + ruleId;
    }

    private static String idemKey(UUID tenantId, UUID regionId, String operation, String key) {
        return tenantId + "|" + regionId + "|" + operation + "|" + key;
    }

    private static final class MutableRegionState {
        private RuleRelease desired;
        private RegionActualState actual;
    }

    private record StoredIdempotency(String requestHash, String responseJson, Instant expiresAt) {
    }
}
