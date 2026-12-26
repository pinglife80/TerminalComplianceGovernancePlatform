package com.tcgp.controlplane.rule;

/**
 * 规则发布状态，对应系统设计 §5.5 下发状态机的可落地子集。
 * {@code VALIDATED} 表示待审批，不进入期望状态；审批通过后进入 {@code DISTRIBUTING}。
 * {@code PAUSED} 表示灰度或增量下发因区域 ACK 失败自动暂停，保留发布记录并允许回滚。
 * {@code DISABLED} 表示管理员显式停用当前生效规则（FR-DET-02）：期望状态通知区域卸载，
 * 不删除历史版本，仍可通过回滚或重新发布恢复。
 */
public enum RuleReleaseStatus {
    VALIDATED,
    DISTRIBUTING,
    ACKED,
    ACTIVE,
    PAUSED,
    FAILED,
    ROLLED_BACK,
    DISABLED
}
