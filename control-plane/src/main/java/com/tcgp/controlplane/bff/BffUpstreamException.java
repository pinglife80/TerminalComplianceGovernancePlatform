package com.tcgp.controlplane.bff;

import org.springframework.http.HttpStatus;

/**
 * BFF 聚合下游失败，统一映射为标准依赖/超时错误，避免暴露区域内部错误码。
 */
public class BffUpstreamException extends RuntimeException {

    private final HttpStatus status;
    private final String code;

    public BffUpstreamException(HttpStatus status, String code, String message) {
        super(message);
        this.status = status;
        this.code = code;
    }

    public HttpStatus status() {
        return status;
    }

    public String code() {
        return code;
    }
}
