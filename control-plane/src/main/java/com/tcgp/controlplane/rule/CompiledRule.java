package com.tcgp.controlplane.rule;

import java.time.Duration;
import java.time.Instant;

/**
 * 规则编译产物：包含不可变版本信息、动作与可执行条件树。
 */
public record CompiledRule(
        String ruleId,
        int version,
        String checksum,
        String risk,
        String actionType,
        String actionTarget,
        boolean requireApproval,
        Duration cooldown,
        Instant effectiveFrom,
        Instant effectiveTo,
        RulePredicate predicate) {

    public boolean effectiveAt(Instant instant) {
        if (effectiveFrom != null && instant.isBefore(effectiveFrom)) {
            return false;
        }
        return effectiveTo == null || !instant.isAfter(effectiveTo);
    }
}
