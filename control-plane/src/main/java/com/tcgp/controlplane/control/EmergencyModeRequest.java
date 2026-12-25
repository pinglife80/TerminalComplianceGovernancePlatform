package com.tcgp.controlplane.control;

/** 只读模式/单区域摘流启停请求：高风险操作需审批编号与第二复核人。 */
public record EmergencyModeRequest(
        String scope,
        String regionId,
        Boolean enabled,
        String reason,
        String approvalId,
        String secondApprover) {}
