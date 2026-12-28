package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.rule.RuleReleaseService.ApprovalRecord;
import com.tcgp.controlplane.rule.RuleReleaseService.RegionActualState;
import com.tcgp.controlplane.rule.RuleReleaseService.RuleRelease;
import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;

public interface RuleReleaseRepository {

    void scope(UUID tenantId, UUID regionId);

    void lockRule(UUID tenantId, UUID regionId, String ruleId);

    void lockIdempotency(UUID tenantId, UUID regionId, String operation, String key);

    Optional<RuleRelease> byId(UUID tenantId, UUID regionId, UUID releaseId);

    Optional<RuleRelease> latest(UUID tenantId, UUID regionId, String ruleId);

    Optional<RuleRelease> desired(UUID tenantId, UUID regionId, String ruleId);

    List<RuleRelease> history(UUID tenantId, UUID regionId, String ruleId);

    List<RuleRelease> desiredReleases(UUID tenantId, UUID regionId);

    List<RuleRelease> latestReleases(UUID tenantId, UUID regionId);

    void insert(RuleRelease release);

    void update(RuleRelease original, RuleRelease updated);

    void insertApproval(ApprovalRecord approval);

    List<ApprovalRecord> approvals(UUID tenantId, UUID regionId, UUID releaseId);

    long nextDesiredVersion(UUID tenantId, UUID regionId);

    void setDesired(RuleRelease release);

    void recordActual(RegionActualState actual);

    List<RegionActualState> actualStates(UUID tenantId, UUID regionId);

    Optional<IdempotencyRecord> idempotency(
            UUID tenantId, UUID regionId, String operation, String key);

    void saveIdempotency(
            UUID tenantId,
            UUID regionId,
            String operation,
            String key,
            String requestHash,
            String responseJson,
            Instant createdAt,
            Instant expiresAt);

    record IdempotencyRecord(String requestHash, String responseJson) {
    }
}
