package com.tcgp.controlplane.audit;

/**
 * 审计到期删除请求：权限点 audit:archive:delete，必须提供审批单号与用途；
 * 删除证明、审批与操作人写入审计链，生产环境删除真实对象须经审批流程。
 */
public record AuditArchiveDeleteRequest(String approvalId, String purpose) {}
