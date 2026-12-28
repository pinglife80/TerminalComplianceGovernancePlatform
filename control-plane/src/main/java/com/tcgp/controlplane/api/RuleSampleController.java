package com.tcgp.controlplane.api;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.AuthorizationService;
import com.tcgp.controlplane.security.Permission;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.Map;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestAttribute;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RestController;

/**
 * 规则影子/误报调优样本抽取 BFF（G2-11、附录 E）：
 * 代理区域数据面内部脱敏样本抽取端点；下游按 ADMIN/OPERATOR/AUDITOR 角色与条数上限校验，
 * 结果不含 L3 明文，抽取动作写控制面审计 rule.sample.extract。
 */
@RestController
public class RuleSampleController {

    private final AuthorizationService authorizationService;
    private final DataPlaneClient dataPlaneClient;
    private final AuditSink auditSink;

    public RuleSampleController(
            AuthorizationService authorizationService,
            DataPlaneClient dataPlaneClient,
            AuditSink auditSink) {
        this.authorizationService = authorizationService;
        this.dataPlaneClient = dataPlaneClient;
        this.auditSink = auditSink;
    }

    @PostMapping("/api/v1/rule-samples:extract")
    public ResponseEntity<Map<String, Object>> extractRuleSamples(
            @RequestAttribute(TenantContext.ATTRIBUTE) TenantContext context,
            @RequestBody(required = false) Map<String, Object> request) {
        authorizationService.require(
                context, Permission.RULE_READ, context.tenantId(), context.regionId());
        if (request == null || request.isEmpty()) {
            throw new IllegalArgumentException("请求正文不能为空");
        }
        String ruleId = text(request.get("ruleId")).trim();
        if (ruleId.isEmpty() || ruleId.length() > 128) {
            throw new IllegalArgumentException("ruleId 必填且不超过 128 字符");
        }
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("ruleId", ruleId);
        if (request.get("verdict") != null) {
            String verdict = text(request.get("verdict")).trim();
            if (!verdict.isEmpty()) {
                body.put("verdict", verdict);
            }
        }
        if (request.get("limit") != null) {
            Object rawLimit = request.get("limit");
            if (!(rawLimit instanceof Number number) || number.intValue() <= 0) {
                throw new IllegalArgumentException("limit 必须为正整数");
            }
            body.put("limit", number.intValue());
        }
        Map<String, Object> outcome = dataPlaneClient.extractRuleSamples(
                context, context.tenantId(), context.regionId(), body);
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                "rule.sample.extract",
                "rule:" + ruleId,
                null,
                "verdict=" + text(body.get("verdict"))
                        + ";limit=" + text(body.get("limit"))
                        + ";returned=" + text(outcome.get("returned")),
                "ALLOW",
                "",
                context.requestId(),
                context.userAgent(),
                Instant.now()));
        return ResponseEntity.ok(outcome);
    }

    private static String text(Object value) {
        return value == null ? "" : String.valueOf(value);
    }
}
