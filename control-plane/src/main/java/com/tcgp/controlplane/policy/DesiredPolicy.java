package com.tcgp.controlplane.policy;

import java.time.Instant;
import java.util.List;
import java.util.UUID;

/** 下发给区域数据面的策略期望项（含绑定设备组、生效窗口与下发模式）。 */
public record DesiredPolicy(
        UUID policyId,
        String name,
        int priority,
        List<String> matchRuleIds,
        List<String> matchRiskLevels,
        String actionType,
        String actionTarget,
        Boolean requireApproval,
        String deviceGroup,
        Instant effectiveFrom,
        Instant effectiveUntil,
        int version,
        Instant updatedAt,
        String rolloutMode,
        Integer canaryPercent) {

    public DesiredPolicy {
        matchRuleIds = matchRuleIds == null ? List.of() : List.copyOf(matchRuleIds);
        matchRiskLevels = matchRiskLevels == null ? List.of() : List.copyOf(matchRiskLevels);
        rolloutMode = rolloutMode == null || rolloutMode.isBlank() ? "FULL" : rolloutMode;
    }
}
