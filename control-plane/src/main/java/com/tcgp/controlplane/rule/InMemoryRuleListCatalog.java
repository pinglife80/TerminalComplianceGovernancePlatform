package com.tcgp.controlplane.rule;

import java.util.Collection;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import org.springframework.stereotype.Component;

/**
 * 内存名单目录，供 M1 校验与回归使用；按租户隔离，跨租户查询返回空。
 */
@Component
public class InMemoryRuleListCatalog implements RuleListCatalog {

    private final Map<UUID, Map<String, RuleList>> lists = new ConcurrentHashMap<>();

    public void register(UUID tenantId, String name, boolean enabled, Collection<String> entries) {
        lists.computeIfAbsent(tenantId, key -> new ConcurrentHashMap<>())
                .put(name, new RuleList(name, enabled, entries == null ? null : new java.util.LinkedHashSet<>(entries)));
    }

    public void clear() {
        lists.clear();
    }

    @Override
    public Optional<RuleList> find(UUID tenantId, String name) {
        if (tenantId == null || name == null) {
            return Optional.empty();
        }
        return Optional.ofNullable(lists.getOrDefault(tenantId, Map.of()).get(name));
    }
}
