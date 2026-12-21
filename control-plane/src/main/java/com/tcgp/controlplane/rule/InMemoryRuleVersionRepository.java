package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.rule.RuleVersionStore.PublishedRule;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import org.springframework.context.annotation.Profile;
import org.springframework.stereotype.Repository;

@Repository
@Profile({"in-memory", "demo"})
public class InMemoryRuleVersionRepository implements RuleVersionRepository {

    private final Map<String, List<PublishedRule>> versions = new ConcurrentHashMap<>();

    @Override
    public void scope(UUID tenantId) {
        // 内存 profile 的所有键仍显式包含 tenantId。
    }

    @Override
    public void lockRule(UUID tenantId, String ruleId) {
        // JVM 内由 RuleVersionStore 串行化；共享存储实现使用数据库锁。
    }

    @Override
    public int latestVersion(UUID tenantId, String ruleId) {
        return history(tenantId, ruleId).stream()
                .mapToInt(PublishedRule::version)
                .max()
                .orElse(0);
    }

    @Override
    public synchronized void insert(
            UUID tenantId, PublishedRule rule, String createdBy, Instant createdAt) {
        versions.computeIfAbsent(key(tenantId, rule.ruleId()), ignored -> new ArrayList<>())
                .add(copy(rule));
    }

    @Override
    public List<PublishedRule> history(UUID tenantId, String ruleId) {
        return versions.getOrDefault(key(tenantId, ruleId), List.of()).stream()
                .sorted(Comparator.comparingInt(PublishedRule::version))
                .map(InMemoryRuleVersionRepository::copy)
                .toList();
    }

    @Override
    public Optional<PublishedRule> at(UUID tenantId, String ruleId, int version) {
        return history(tenantId, ruleId).stream().filter(rule -> rule.version() == version).findFirst();
    }

    @Override
    public Optional<PublishedRule> latest(UUID tenantId, String ruleId) {
        return history(tenantId, ruleId).stream()
                .max(Comparator.comparingInt(PublishedRule::version));
    }

    private static PublishedRule copy(PublishedRule rule) {
        return new PublishedRule(rule.ruleId(), rule.version(), rule.checksum(), rule.dsl().deepCopy());
    }

    private static String key(UUID tenantId, String ruleId) {
        return tenantId + "|" + ruleId;
    }
}
