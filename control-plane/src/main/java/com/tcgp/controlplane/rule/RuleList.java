package com.tcgp.controlplane.rule;

import java.util.Set;

/**
 * 名单引用视图。内存目录提供已解析条目快照；生产目录从区域数据面名单元数据构造，
 * 不携带 L3 明文条目（{@code entriesResolved=false}），运行时成员匹配由区域数据面检测目录完成。
 */
public record RuleList(String name, boolean enabled, Set<String> entries, boolean entriesResolved) {

    public RuleList {
        entries = entries == null ? Set.of() : Set.copyOf(entries);
    }

    /** 兼容测试与内存目录：提供完整条目快照。 */
    public RuleList(String name, boolean enabled, Set<String> entries) {
        this(name, enabled, entries, true);
    }
}
