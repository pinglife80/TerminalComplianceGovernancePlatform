package com.tcgp.controlplane.security.oidc;

/**
 * OIDC 协议与令牌校验异常，均不携带令牌原文或密钥。
 */
public final class OidcAuthExceptions {

    private OidcAuthExceptions() {
    }

    /** IdP 不可达、响应异常或 JWKS 无法拉取。 */
    public static class OidcUnavailableException extends RuntimeException {
        public OidcUnavailableException(String message) {
            super(message);
        }

        public OidcUnavailableException(String message, Throwable cause) {
            super(message, cause);
        }
    }

    /** 令牌端点返回 4xx（invalid_grant 等）或响应缺少必需字段。 */
    public static class OidcTokenExchangeException extends RuntimeException {
        private final String error;

        public OidcTokenExchangeException(String error, String message) {
            super(message);
            this.error = error == null || error.isBlank() ? "token_exchange_failed" : error;
        }

        public String error() {
            return error;
        }
    }

    /** ID Token 签名或声明校验失败。 */
    public static class InvalidIdTokenException extends RuntimeException {
        private final String reason;

        public InvalidIdTokenException(String reason, String message) {
            super(message);
            this.reason = reason;
        }

        public String reason() {
            return reason;
        }
    }
}
