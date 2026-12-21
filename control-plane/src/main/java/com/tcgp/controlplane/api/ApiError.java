package com.tcgp.controlplane.api;

import java.util.List;

/**
 * 统一错误结构，对应系统设计 §6.1：{code, message, details[], traceId, retryable}。
 */
public record ApiError(
        String code,
        String message,
        List<Detail> details,
        String traceId,
        boolean retryable) {

    public ApiError {
        details = details == null ? List.of() : List.copyOf(details);
    }

    public record Detail(String field, String reason) {
    }

    public static ApiError of(String code, String message, String traceId, boolean retryable) {
        return new ApiError(code, message, List.of(), traceId, retryable);
    }
}
