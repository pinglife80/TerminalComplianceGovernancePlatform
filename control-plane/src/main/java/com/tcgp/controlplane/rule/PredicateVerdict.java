package com.tcgp.controlplane.rule;

/**
 * 三值判定：缺失字段与无法比较一律为 UNKNOWN，未知结果不得直接触发阻断。
 */
public enum PredicateVerdict {
    MATCH,
    NO_MATCH,
    UNKNOWN
}
