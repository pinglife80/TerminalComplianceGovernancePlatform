package com.tcgp.controlplane.policy;

import java.time.Instant;
import java.util.List;
import java.util.UUID;

/** 不可变策略版本快照（FR-GOV-05）；用于版本追溯、回滚与对账。 */
public record PolicyVersion(
        UUID policyId,
        UUID tenantId,
        int version,
        String name,
        String description,
        int priority,
        String actionType,
        String actionTarget,
        Boolean requireApproval,
        List<String> matchRuleIds,
        List<String> matchRiskLevels,
        String status,
        String rolloutMode,
        Integer canaryPercent,
        List<PolicyBinding> bindings,
        String createdBy,
        Instant createdAt) {

    public PolicyVersion {
        matchRuleIds = matchRuleIds == null ? List.of() : List.copyOf(matchRuleIds);
        matchRiskLevels = matchRiskLevels == null ? List.of() : List.copyOf(matchRiskLevels);
        bindings = bindings == null ? List.of() : List.copyOf(bindings);
        rolloutMode = rolloutMode == null || rolloutMode.isBlank() ? "FULL" : rolloutMode;
    }

    public Policy toPolicy() {
        return new Policy(
                policyId,
                tenantId,
                name,
                description,
                priority,
                actionType,
                actionTarget,
                requireApproval,
                matchRuleIds,
                matchRiskLevels,
                status,
                bindings,
                createdBy,
                createdBy,
                createdAt,
                createdAt,
                version,
                rolloutMode,
                canaryPercent);
    }
}
