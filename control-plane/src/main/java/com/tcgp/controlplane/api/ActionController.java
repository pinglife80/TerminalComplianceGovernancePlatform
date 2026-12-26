package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import java.time.Instant;
import java.time.format.DateTimeParseException;
import java.util.List;
import java.util.UUID;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 门户处置指令 BFF 接口，聚合区域数据面的处置状态并代理高风险动作审批。
 */
@RestController
@RequestMapping("/api/v1/actions")
@Validated
public class ActionController {

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public ActionController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
    }

    @GetMapping
    public PageResponse<DataPlaneClient.ActionItem> list(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(required = false) UUID tenantId,
            @RequestParam(required = false) UUID regionId,
            @RequestParam(defaultValue = "1") @Min(1) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(200) int pageSize,
            @RequestParam(required = false) String state,
            @RequestParam(required = false) String deviceGroup) {
        UUID targetTenantId = tenantId != null ? tenantId : context.tenantId();
        UUID targetRegionId = regionId != null ? regionId : context.regionId();
        String normalizedGroup = authorizationService.normalizeDeviceGroupFilter(deviceGroup);
        authorizationService.require(
                context,
                Permission.ENFORCEMENT_READ,
                targetTenantId,
                targetRegionId,
                normalizedGroup);
        return PageResponse.from(normalizedGroup == null
                ? dataPlaneClient.listActions(
                        context, targetTenantId, targetRegionId, page, pageSize, state)
                : dataPlaneClient.listActions(
                        context,
                        targetTenantId,
                        targetRegionId,
                        page,
                        pageSize,
                        state,
                        normalizedGroup));
    }

    @PostMapping("/{actionId}:approve")
    public ResponseEntity<?> approve(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @PathVariable String actionId,
            @RequestBody(required = false) ActionApprovalRequest request) {
        authorizationService.require(
                context, Permission.ENFORCEMENT_EXECUTE, context.tenantId(), context.regionId());
        String normalizedActionId = actionId == null ? "" : actionId.trim();
        if (normalizedActionId.isEmpty() || normalizedActionId.length() > 128) {
            return invalid(context, "actionId", "actionId 长度必须在 1 到 128 之间");
        }
        if (request == null || request.approved() == null) {
            return invalid(context, "approved", "approved 为必填布尔值");
        }
        String note = request.note() == null ? "" : request.note().trim();
        if (note.isEmpty() || note.length() > 500) {
            return invalid(context, "note", "note 不能为空且不超过 500 字符");
        }
        String changeTicket =
                request.changeTicket() == null ? null : request.changeTicket().trim();
        if (changeTicket != null && changeTicket.length() > 128) {
            return invalid(context, "changeTicket", "changeTicket 不能超过 128 字符");
        }
        String validUntil = request.validUntil() == null ? null : request.validUntil().trim();
        if (validUntil != null && !validUntil.isEmpty()) {
            try {
                if (!Instant.parse(validUntil).isAfter(Instant.now())) {
                    return invalid(context, "validUntil", "validUntil 必须晚于当前时间");
                }
            } catch (DateTimeParseException ex) {
                return invalid(context, "validUntil", "validUntil 必须为 RFC3339 时间");
            }
        } else {
            validUntil = null;
        }

        DataPlaneClient.ActionItem action = dataPlaneClient.approveAction(
                context,
                context.tenantId(),
                context.regionId(),
                normalizedActionId,
                request.approved(),
                note,
                validUntil,
                changeTicket);
        authorizationService.requireDeviceGroupAccess(
                context,
                Permission.ENFORCEMENT_EXECUTE,
                context.tenantId(),
                context.regionId(),
                action.deviceGroup());
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                "action.approve",
                "action:" + normalizedActionId,
                null,
                "approvalState=" + action.approvalState(),
                "ALLOW",
                "approved=" + request.approved() + ";note=" + note
                        + (changeTicket == null || changeTicket.isEmpty()
                                ? ""
                                : ";changeTicket=" + changeTicket),
                context.requestId(),
                context.userAgent(),
                Instant.now()));
        return ResponseEntity.ok(action);
    }

    private static ResponseEntity<ApiError> invalid(
            TenantContext context, String field, String reason) {
        return ResponseEntity.status(422)
                .body(new ApiError(
                        "VAL_422",
                        "请求参数或正文校验失败",
                        List.of(new ApiError.Detail(field, reason)),
                        context.requestId(),
                        false));
    }

    public record ActionApprovalRequest(
            Boolean approved, String note, String validUntil, String changeTicket) {}
}
