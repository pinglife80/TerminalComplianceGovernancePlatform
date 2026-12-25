package com.tcgp.controlplane.policy;

import java.time.Instant;
import java.util.List;
import java.util.UUID;

/**
 * 策略定义（FR-POL-01/02、系统设计 §5.6）：按规则/风险匹配并覆盖动作与审批约束，
 * 通过区域/设备组绑定与生效窗口生效；优先级数值小者优先。
 */
public record Policy(
        UUID policyId,
        UUID tenantId,
        String name,
        String description,
        int priority,
        String actionType,
        String actionTarget,
        Boolean requireApproval,
        List<String> matchRuleIds,
        List<String> matchRiskLevels,
        String status,
        List<PolicyBinding> bindings,
        String createdBy,
        String updatedBy,
        Instant createdAt,
        Instant updatedAt,
        int version,
        String rolloutMode,
        Integer canaryPercent) {

    public Policy {
        matchRuleIds = matchRuleIds == null ? List.of() : List.copyOf(matchRuleIds);
        matchRiskLevels = matchRiskLevels == null ? List.of() : List.copyOf(matchRiskLevels);
        bindings = bindings == null ? List.of() : List.copyOf(bindings);
        rolloutMode = rolloutMode == null || rolloutMode.isBlank() ? "FULL" : rolloutMode;
    }

    public boolean boundToRegion(UUID regionId) {
        return bindings.stream().anyMatch(binding -> binding.regionId().equals(regionId));
    }
}
