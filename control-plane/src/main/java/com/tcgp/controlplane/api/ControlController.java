package com.tcgp.controlplane.api;

import com.tcgp.controlplane.control.EmergencyMode;
import com.tcgp.controlplane.control.EmergencyModeRequest;
import com.tcgp.controlplane.control.EmergencyModeService;
import com.tcgp.controlplane.control.EmergencyModeStatus;
import com.tcgp.controlplane.control.EmergencyStopRequest;
import com.tcgp.controlplane.control.EmergencyStopService;
import com.tcgp.controlplane.control.EmergencyStopStatus;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RestController;

/**
 * 应急控制接口（系统设计 §5.11/§6.2/§8.2/§11.4）：急停开关状态查询与全局/区域/设备组启停。
 * 读与写需 {@code control:emergency_stop}；GLOBAL 仅 ADMIN，其他作用域为当前区域数据域。
 */
@RestController
@Validated
public class ControlController {

    private final AuthorizationService authorizationService;
    private final EmergencyStopService emergencyStopService;
    private final EmergencyModeService emergencyModeService;

    public ControlController(
            AuthorizationService authorizationService,
            EmergencyStopService emergencyStopService,
            EmergencyModeService emergencyModeService) {
        this.authorizationService = authorizationService;
        this.emergencyStopService = emergencyStopService;
        this.emergencyModeService = emergencyModeService;
    }

    @GetMapping("/api/v1/control/emergency-stop")
    public ResponseEntity<EmergencyStopStatus> status(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.CONTROL_EMERGENCY_STOP, context.tenantId(), context.regionId());
        return ResponseEntity.ok(emergencyStopService.status(context));
    }

    @PostMapping("/api/v1/control/emergency-stop")
    public ResponseEntity<EmergencyStopStatus> switchStop(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) EmergencyStopRequest request) {
        authorizationService.require(
                context, Permission.CONTROL_EMERGENCY_STOP, context.tenantId(), context.regionId());
        return ResponseEntity.ok(emergencyStopService.switchStop(context, request));
    }

    @GetMapping("/api/v1/control/read-only")
    public ResponseEntity<EmergencyModeStatus> readOnlyStatus(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.CONTROL_EMERGENCY_STOP, context.tenantId(), context.regionId());
        return ResponseEntity.ok(
                emergencyModeService.status(context, EmergencyMode.MODE_READ_ONLY));
    }

    @PostMapping("/api/v1/control/read-only")
    public ResponseEntity<EmergencyModeStatus> switchReadOnly(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) EmergencyModeRequest request) {
        authorizationService.require(
                context, Permission.CONTROL_EMERGENCY_STOP, context.tenantId(), context.regionId());
        return ResponseEntity.ok(
                emergencyModeService.switchMode(context, EmergencyMode.MODE_READ_ONLY, request));
    }

    @GetMapping("/api/v1/control/region-shed")
    public ResponseEntity<EmergencyModeStatus> regionShedStatus(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context) {
        authorizationService.require(
                context, Permission.CONTROL_EMERGENCY_STOP, context.tenantId(), context.regionId());
        return ResponseEntity.ok(
                emergencyModeService.status(context, EmergencyMode.MODE_REGION_SHED));
    }

    @PostMapping("/api/v1/control/region-shed")
    public ResponseEntity<EmergencyModeStatus> switchRegionShed(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) EmergencyModeRequest request) {
        authorizationService.require(
                context, Permission.CONTROL_EMERGENCY_STOP, context.tenantId(), context.regionId());
        return ResponseEntity.ok(
                emergencyModeService.switchMode(context, EmergencyMode.MODE_REGION_SHED, request));
    }
}
