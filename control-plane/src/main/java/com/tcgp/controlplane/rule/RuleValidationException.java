package com.tcgp.controlplane.rule;

import java.util.List;

/**
 * 规则未通过 Schema 或语义校验，携带字段级错误供接口返回 422。
 */
public class RuleValidationException extends RuntimeException {

    private final List<RuleValidationError> errors;

    public RuleValidationException(List<RuleValidationError> errors) {
        super("规则校验失败: " + errors.size() + " 项");
        this.errors = List.copyOf(errors);
    }

    public List<RuleValidationError> errors() {
        return errors;
    }
}
