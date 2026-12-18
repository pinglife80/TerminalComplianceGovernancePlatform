package com.tcgp.controlplane.api;

import java.time.Instant;
import java.util.List;

/**
 * 统一错误结构，对应系统设计 §6.1：{code, message, details[], traceId, retryable}。
 */
public record ApiError(
        String code,
        String message,
        List<String> details,
        String traceId,
        boolean retryable,
        Instant timestamp) {

    public ApiError {
        details = details == null ? List.of() : List.copyOf(details);
    }
}
