package com.tcgp.controlplane.rule;

/**
 * 规则发布状态，对应系统设计 §5.5 下发状态机的可落地子集。
 * {@code VALIDATED} 表示待审批，不进入期望状态；审批通过后进入 {@code DISTRIBUTING}。
 */
public enum RuleReleaseStatus {
    VALIDATED,
    DISTRIBUTING,
    ACKED,
    ACTIVE,
    FAILED,
    ROLLED_BACK
}
