package com.tcgp.controlplane.control;

/**
 * 急停开关请求（系统设计 §5.11/§6.2/§8.2）：按作用域启用或解除自动处置停止，
 * 需提供审批编号与第二复核人，且第二复核人不得与操作人相同。
 */
public record EmergencyStopRequest(
        String scope,
        String regionId,
        String deviceGroup,
        Boolean enabled,
        String reason,
        String approvalId,
        String secondApprover) {}
