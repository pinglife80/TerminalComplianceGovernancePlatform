package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.security.TenantContext;
import java.util.Collection;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import org.springframework.context.annotation.Profile;
import org.springframework.stereotype.Component;

/**
 * 内存名单目录，供测试与本地 demo 校验/回归使用；按租户隔离，跨租户查询返回空。
 * 生产 profile 由 {@link DataPlaneRuleListCatalog} 从区域真实名单存储读取。
 */
@Component
@Profile({"in-memory", "demo"})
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
    public Optional<RuleList> find(TenantContext context, String name) {
        if (context == null || context.tenantId() == null || name == null) {
            return Optional.empty();
        }
        return Optional.ofNullable(lists.getOrDefault(context.tenantId(), Map.of()).get(name));
    }
}
