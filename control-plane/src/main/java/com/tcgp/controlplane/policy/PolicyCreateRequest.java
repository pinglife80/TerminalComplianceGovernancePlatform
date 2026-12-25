package com.tcgp.controlplane.policy;

import java.util.List;

/** 创建策略请求；bindings 省略时默认绑定当前区域全部设备组。 */
public record PolicyCreateRequest(
        String name,
        String description,
        Integer priority,
        String actionType,
        String actionTarget,
        Boolean requireApproval,
        List<String> matchRuleIds,
        List<String> matchRiskLevels,
        String status,
        List<PolicyBindingRequest> bindings,
        String rolloutMode,
        Integer canaryPercent) {}
