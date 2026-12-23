package com.tcgp.controlplane.rule;

/**
 * 规则下发模式，对应系统设计 §5.5 与 §5.11 配置版本的全量、增量、灰度、定时下发。
 * 未显式指定时保持历史兼容的 {@code FULL} 行为。
 */
public enum RolloutMode {
    FULL,
    INCREMENTAL,
    CANARY,
    SCHEDULED
}
