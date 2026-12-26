package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditChainVerifier.VerificationReport;
import com.tcgp.controlplane.audit.AuditQuery;
import com.tcgp.controlplane.audit.AuditQueryResult;
import com.tcgp.controlplane.audit.AuditService;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.Size;
import java.time.Instant;
import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 审计组合查询与链校验接口，对应系统设计 §5.9、§8.6。
 */
@RestController
@Validated
public class AuditController {

    private final AuthorizationService authorizationService;
    private final AuditService auditService;

    public AuditController(
            AuthorizationService authorizationService, AuditService auditService) {
        this.authorizationService = authorizationService;
        this.auditService = auditService;
    }

    @GetMapping("/api/v1/audit")
    public AuditQueryResult query(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(required = false)
                    @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME)
                    Instant from,
            @RequestParam(required = false)
                    @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME)
                    Instant to,
            @RequestParam(required = false) String actor,
            @RequestParam(required = false) String action,
            @RequestParam(required = false) String resource,
            @RequestParam(required = false) @Size(max = 64) String decision,
            @RequestParam(required = false) @Size(max = 128) String keyword,
            @RequestParam(required = false) @Size(max = 128) String traceId,
            @RequestParam(required = false) @Size(max = 128) String deviceIdHash,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) @Size(max = 512) String cursor,
            @RequestParam(required = false) @Min(1) @Max(200) Integer limit) {
        authorizationService.require(
                context, Permission.AUDIT_READ, context.tenantId(), context.regionId());
        return auditService.query(
                context,
                new AuditQuery(
                        context.tenantId(),
                        context.regionId(),
                        from,
                        to,
                        actor,
                        action,
                        resource,
                        decision,
                        keyword,
                        page,
                        pageSize,
                        cursor,
                        limit == null ? 0 : limit),
                traceId,
                deviceIdHash);
    }

    @GetMapping("/api/v1/audit:verify")
    public VerificationReport verify(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.AUDIT_READ, context.tenantId(), context.regionId());
        return auditService.verify(context);
    }
}
