package com.tcgp.controlplane.policy;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Component;

/** 策略内存仓储：仅用于本地 demo/测试；生产使用 {@link PostgresPolicyStore}。 */
@Component
@ConditionalOnProperty(name = "tcgp.policy.store", havingValue = "memory")
public class InMemoryPolicyStore implements PolicyStore {

    private final Map<UUID, Policy> policies = new LinkedHashMap<>();
    private final Map<String, PolicyVersion> versions = new LinkedHashMap<>();
    private final Map<String, PolicyRegionState> regionStates = new LinkedHashMap<>();

    @Override
    public synchronized Policy save(Policy policy) {
        policies.put(policy.policyId(), policy);
        versions.putIfAbsent(policy.tenantId() + "|" + policy.policyId() + "|" + policy.version(), toVersion(policy));
        return policy;
    }

    private static PolicyVersion toVersion(Policy policy) {
        return new PolicyVersion(
                policy.policyId(), policy.tenantId(), policy.version(), policy.name(),
                policy.description(), policy.priority(), policy.actionType(), policy.actionTarget(),
                policy.requireApproval(), policy.matchRuleIds(), policy.matchRiskLevels(),
                policy.status(), policy.rolloutMode(), policy.canaryPercent(), policy.bindings(),
                policy.updatedBy(), policy.updatedAt());
    }

    @Override
    public synchronized List<PolicyVersion> listVersions(UUID tenantId, UUID policyId) {
        return versions.values().stream()
                .filter(version -> version.tenantId().equals(tenantId) && version.policyId().equals(policyId))
                .sorted(Comparator.comparingInt(PolicyVersion::version).reversed())
                .toList();
    }

    @Override
    public synchronized PolicyVersion findVersion(UUID tenantId, UUID policyId, int version) {
        return versions.get(tenantId + "|" + policyId + "|" + version);
    }

    @Override
    public synchronized void saveRegionState(PolicyRegionState state) {
        regionStates.put(state.tenantId() + "|" + state.regionId() + "|" + state.policyId()
                + "|" + state.deviceGroup(), state);
    }

    @Override
    public synchronized List<PolicyRegionState> listRegionStates(UUID tenantId, UUID regionId) {
        return regionStates.values().stream()
                .filter(state -> state.tenantId().equals(tenantId) && state.regionId().equals(regionId))
                .toList();
    }

    @Override
    public synchronized Optional<PolicyRegionState> findRegionState(
            UUID tenantId, UUID regionId, UUID policyId, String deviceGroup) {
        return Optional.ofNullable(regionStates.get(
                tenantId + "|" + regionId + "|" + policyId + "|" + deviceGroup));
    }

    @Override
    public synchronized Optional<Policy> findById(UUID tenantId, UUID policyId) {
        Policy policy = policies.get(policyId);
        if (policy == null || !policy.tenantId().equals(tenantId)) {
            return Optional.empty();
        }
        return Optional.of(policy);
    }

    @Override
    public synchronized List<Policy> listByRegion(
            UUID tenantId, UUID regionId, String status, long offset, int limit) {
        List<Policy> filtered = new ArrayList<>();
        for (Policy policy : policies.values()) {
            if (!policy.tenantId().equals(tenantId) || !policy.boundToRegion(regionId)) {
                continue;
            }
            if (status != null && !status.equals(policy.status())) {
                continue;
            }
            filtered.add(policy);
        }
        filtered.sort(Comparator.comparingInt(Policy::priority)
                .thenComparing(Comparator.comparing(Policy::updatedAt).reversed())
                .thenComparing(policy -> policy.policyId().toString()));
        int from = (int) Math.min(offset, filtered.size());
        int to = (int) Math.min((long) from + limit, filtered.size());
        return List.copyOf(filtered.subList(from, to));
    }

    @Override
    public synchronized long countByRegion(UUID tenantId, UUID regionId, String status) {
        return policies.values().stream()
                .filter(policy -> policy.tenantId().equals(tenantId))
                .filter(policy -> policy.boundToRegion(regionId))
                .filter(policy -> status == null || status.equals(policy.status()))
                .count();
    }

    @Override
    public synchronized List<Policy> listActiveByRegion(UUID tenantId, UUID regionId) {
        return policies.values().stream()
                .filter(policy -> policy.tenantId().equals(tenantId))
                .filter(policy -> "ACTIVE".equals(policy.status()))
                .filter(policy -> policy.boundToRegion(regionId))
                .sorted(Comparator.comparingInt(Policy::priority)
                        .thenComparing(policy -> policy.policyId().toString()))
                .toList();
    }
}
