package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.List;
import org.springframework.context.annotation.Profile;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RestController;

/**
 * 仅演示环境启用的审计写入端点，供本地 E2E 旅程把处置结果写入控制面审计链。
 * 生产环境不加载该控制器；写入仍要求租户上下文与处置执行权限。
 */
@RestController
@Profile("demo")
public class DemoAuditController {

    private final AuthorizationService authorizationService;
    private final AuditSink auditSink;

    public DemoAuditController(AuthorizationService authorizationService, AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.auditSink = auditSink;
    }

    @PostMapping("/api/v1/demo/audit")
    public ResponseEntity<?> record(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody DemoAuditRequest request) {
        authorizationService.require(
                context, Permission.ENFORCEMENT_EXECUTE, context.tenantId(), context.regionId());
        if (request.action() == null || request.action().isBlank()) {
            return ResponseEntity.status(422)
                    .body(new ApiError(
                            "VAL_422",
                            "action 必填",
                            List.of(new ApiError.Detail("action", "不能为空")),
                            context.requestId(),
                            false));
        }
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                request.action(),
                request.resource(),
                request.beforeState(),
                request.afterState(),
                request.decision() == null ? "ALLOW" : request.decision(),
                request.reason(),
                context.requestId(),
                context.userAgent(),
                request.at() == null ? Instant.now() : request.at()));
        return ResponseEntity.accepted().body(new DemoAuditResponse(true));
    }

    public record DemoAuditRequest(
            String action,
            String resource,
            String beforeState,
            String afterState,
            String decision,
            String reason,
            Instant at) {
    }

    public record DemoAuditResponse(boolean recorded) {
    }
}
