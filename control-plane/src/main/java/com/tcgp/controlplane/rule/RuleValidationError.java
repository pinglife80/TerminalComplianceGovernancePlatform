package com.tcgp.controlplane.rule;

/**
 * 规则校验失败项，路径使用 JSON Path（如 {@code $.when.all[0].op}），便于编辑器定位。
 */
public record RuleValidationError(String path, String code, String message) {
}
