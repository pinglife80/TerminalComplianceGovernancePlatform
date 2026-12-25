package com.tcgp.controlplane.policy;

import java.util.List;

/** 更新策略核心字段请求；绑定通过 POST /api/v1/policies/{policyId}/bindings 管理。 */
public record PolicyUpdateRequest(
        String name,
        String description,
        Integer priority,
        String actionType,
        String actionTarget,
        Boolean requireApproval,
        List<String> matchRuleIds,
        List<String> matchRiskLevels,
        String status,
        String rolloutMode,
        Integer canaryPercent) {}
