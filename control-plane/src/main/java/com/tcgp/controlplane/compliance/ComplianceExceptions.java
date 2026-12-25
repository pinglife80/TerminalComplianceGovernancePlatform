package com.tcgp.controlplane.compliance;

import com.tcgp.controlplane.api.ApiError;
import com.tcgp.controlplane.rule.RuleValidationError;
import java.util.List;

/** 合规标准库业务异常：映射为 404/409/422 标准错误模型。 */
public final class ComplianceExceptions {

    private ComplianceExceptions() {
    }

    public static class NotFound extends RuntimeException {
        public NotFound(String message) {
            super(message);
        }
    }

    public static class Conflict extends RuntimeException {
        public Conflict(String message) {
            super(message);
        }
    }

    public static class Validation extends RuntimeException {

        private final List<RuleValidationError> errors;

        public Validation(List<RuleValidationError> errors) {
            super(errors.isEmpty() ? "合规标准库校验失败" : errors.get(0).message());
            this.errors = List.copyOf(errors);
        }

        public Validation(String path, String code, String message) {
            this(List.of(new RuleValidationError(path, code, message)));
        }

        public List<RuleValidationError> errors() {
            return errors;
        }

        public List<ApiError.Detail> details() {
            return errors.stream()
                    .map(error -> new ApiError.Detail(error.path(), error.message()))
                    .toList();
        }
    }
}
