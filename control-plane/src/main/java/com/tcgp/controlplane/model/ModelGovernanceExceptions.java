package com.tcgp.controlplane.model;

import com.tcgp.controlplane.api.ApiError;
import com.tcgp.controlplane.rule.RuleValidationError;
import java.util.List;

/** 模型治理业务异常：映射为 404/409/422 标准错误。 */
public final class ModelGovernanceExceptions {

    private ModelGovernanceExceptions() {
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

        public Validation(String path, String code, String message) {
            this(List.of(new RuleValidationError(path, code, message)));
        }

        public Validation(List<RuleValidationError> errors) {
            super(errors.isEmpty() ? "模型治理校验失败" : errors.get(0).message());
            this.errors = List.copyOf(errors);
        }

        public List<RuleValidationError> errors() {
            return errors;
        }

        public List<ApiError.Detail> details() {
            return errors.stream().map(error -> new ApiError.Detail(error.path(), error.message())).toList();
        }
    }
}
