package com.tcgp.controlplane.security.breakglass;

import org.springframework.http.HttpStatus;

/** break-glass 管理或登录失败异常，不携带口令、校验器或会话凭证。 */
public class BreakGlassException extends RuntimeException {

    private final HttpStatus status;
    private final String code;
    private final String reason;
    private final String field;

    public BreakGlassException(HttpStatus status, String code, String message, String reason) {
        this(status, code, message, "request", reason);
    }

    public BreakGlassException(
            HttpStatus status, String code, String message, String field, String reason) {
        super(message);
        this.status = status;
        this.code = code;
        this.reason = reason;
        this.field = field;
    }

    public HttpStatus status() {
        return status;
    }

    public String code() {
        return code;
    }

    public String reason() {
        return reason;
    }

    public String field() {
        return field;
    }

    public static BreakGlassException disabled() {
        return new BreakGlassException(
                HttpStatus.SERVICE_UNAVAILABLE,
                "DEP_503",
                "break-glass 认证未启用",
                "break_glass_disabled");
    }

    public static BreakGlassException conflict(String reason) {
        return new BreakGlassException(
                HttpStatus.CONFLICT, "CONFLICT_409", "break-glass 激活状态冲突", reason);
    }

    public static BreakGlassException notFound() {
        return new BreakGlassException(
                HttpStatus.NOT_FOUND, "RES_404", "break-glass 激活不存在", "activation_not_found");
    }

    public static BreakGlassException unauthorized(String reason) {
        return new BreakGlassException(HttpStatus.UNAUTHORIZED, "AUTH_401", "break-glass 登录被拒绝", reason);
    }

    public static BreakGlassException forbidden(String reason) {
        return new BreakGlassException(
                HttpStatus.FORBIDDEN, "AUTHZ_403", "break-glass 操作被拒绝", "authorization", reason);
    }

    public static BreakGlassException invalid(String field, String reason) {
        return new BreakGlassException(
                HttpStatus.UNPROCESSABLE_ENTITY,
                "VAL_422",
                "请求参数或正文校验失败",
                field,
                reason);
    }
}
