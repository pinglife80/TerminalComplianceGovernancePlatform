package com.tcgp.controlplane.api;

import com.tcgp.controlplane.rule.RuleDslValidator;
import com.tcgp.controlplane.rule.RuleImpactService;
import com.tcgp.controlplane.rule.RuleImpactService.ImpactReport;
import com.tcgp.controlplane.rule.RuleImpactService.ImpactRequest;
import com.tcgp.controlplane.rule.RuleRegressionService;
import com.tcgp.controlplane.rule.RuleRegressionService.RegressionReport;
import com.tcgp.controlplane.rule.RuleRegressionService.RegressionRequest;
import com.tcgp.controlplane.rule.RuleValidationError;
import com.tcgp.controlplane.rule.RuleValidationException;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.util.List;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RestController;
import tools.jackson.databind.JsonNode;

/**
 * 规则 DSL 校验与样例回归接口。发布流程留待 M1-11。
 */
@RestController
public class RuleController {

    private final AuthorizationService authorizationService;
    private final RuleDslValidator validator;
    private final RuleRegressionService regressionService;
    private final RuleImpactService impactService;

    public RuleController(
            AuthorizationService authorizationService,
            RuleDslValidator validator,
            RuleRegressionService regressionService,
            RuleImpactService impactService) {
        this.authorizationService = authorizationService;
        this.validator = validator;
        this.regressionService = regressionService;
        this.impactService = impactService;
    }

    @PostMapping("/api/v1/rules:validate")
    public ResponseEntity<RuleValidationResponse> validate(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody JsonNode dsl) {
        authorizationService.require(
                context, Permission.RULE_WRITE, context.tenantId(), context.regionId());
        List<RuleValidationError> errors = validator.validate(context, dsl);
        RuleValidationResponse body = new RuleValidationResponse(errors.isEmpty(), errors);
        return errors.isEmpty()
                ? ResponseEntity.ok(body)
                : ResponseEntity.status(422)
                        .body(RuleValidationResponse.invalid(errors, context.requestId()));
    }

    @PostMapping("/api/v1/rules:regression")
    public ResponseEntity<?> regression(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody RegressionRequest request) {
        authorizationService.require(
                context, Permission.RULE_WRITE, context.tenantId(), context.regionId());
        try {
            RegressionReport report = regressionService.run(context, request);
            return ResponseEntity.ok(report);
        } catch (RuleValidationException ex) {
            return ResponseEntity.status(422)
                    .body(RuleValidationResponse.invalid(ex.errors(), context.requestId()));
        }
    }

    @PostMapping("/api/v1/rules:impact")
    public ResponseEntity<?> impact(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody ImpactRequest request) {
        authorizationService.require(
                context, Permission.RULE_WRITE, context.tenantId(), context.regionId());
        try {
            ImpactReport report = impactService.evaluate(context, request);
            return ResponseEntity.ok(report);
        } catch (RuleValidationException ex) {
            return ResponseEntity.status(422)
                    .body(RuleValidationResponse.invalid(ex.errors(), context.requestId()));
        }
    }

    public record RuleValidationResponse(
            boolean valid,
            List<RuleValidationError> errors,
            String code,
            String message,
            List<ApiError.Detail> details,
            String traceId,
            boolean retryable) {

        public RuleValidationResponse(boolean valid, List<RuleValidationError> errors) {
            this(valid, errors, null, null, List.of(), null, false);
        }

        public static RuleValidationResponse invalid(
                List<RuleValidationError> errors, String traceId) {
            return new RuleValidationResponse(
                    false,
                    errors,
                    "VAL_422",
                    "规则校验失败",
                    errors.stream()
                            .map(error -> new ApiError.Detail(error.path(), error.message()))
                            .toList(),
                    traceId,
                    false);
        }
    }
}
