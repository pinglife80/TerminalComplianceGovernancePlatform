package com.tcgp.controlplane.api;

import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.springframework.context.annotation.Profile;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/**
 * 仅演示环境启用的门户演示旅程入口：转发到区域数据面，串起事件→检测→处置→回读→审计。
 */
@RestController
@Profile("demo")
public class DemoJourneyController {

    private static final Set<String> ALLOWED_FAILURES =
            Set.of("", "command_rejected", "readback_mismatch");

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;

    public DemoJourneyController(
            AuthorizationService authorizationService, DataPlaneClient dataPlaneClient) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
    }

    @PostMapping("/api/v1/demo/journey")
    public ResponseEntity<?> run(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestParam(name = "failure", required = false) String failure) {
        authorizationService.require(
                context, Permission.ENFORCEMENT_EXECUTE, context.tenantId(), context.regionId());
        String normalized = failure == null ? "" : failure.trim();
        if (!ALLOWED_FAILURES.contains(normalized)) {
            return ResponseEntity.status(HttpStatus.BAD_REQUEST)
                    .body(new ApiError(
                            "VAL_422",
                            "failure 仅支持 command_rejected 或 readback_mismatch",
                            List.of("failure=" + failure),
                            context.requestId(),
                            false,
                            Instant.now()));
        }
        Map<String, Object> report = dataPlaneClient.runDemoJourney(
                context, context.tenantId(), context.regionId(),
                normalized.isEmpty() ? null : normalized);
        return ResponseEntity.ok(report);
    }
}
