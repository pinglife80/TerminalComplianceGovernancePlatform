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

    @Override
    public synchronized Policy save(Policy policy) {
        policies.put(policy.policyId(), policy);
        return policy;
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
