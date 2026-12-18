package com.tcgp.controlplane.rule;

import java.util.Set;

/**
 * 已发布名单快照，规则编译时嵌入条目，避免评估阶段再次查询外部存储。
 */
public record RuleList(String name, boolean enabled, Set<String> entries) {

    public RuleList {
        entries = entries == null ? Set.of() : Set.copyOf(entries);
    }
}
