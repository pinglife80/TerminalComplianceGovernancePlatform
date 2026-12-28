package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.security.TenantContextFilter;
import java.util.ArrayList;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.resttestclient.TestRestTemplate;
import org.springframework.boot.resttestclient.autoconfigure.AutoConfigureTestRestTemplate;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.http.HttpEntity;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ArrayNode;
import tools.jackson.databind.node.ObjectNode;

/** 合规标准库端到端集成测试：目录/模板/裁剪/发布/审批/回滚/追溯、权限、租户区域隔离与审计。 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class ComplianceControllerIntegrationTest {

    private static final UUID TENANT_A = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_A = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final UUID TENANT_B = UUID.fromString("33333333-3333-4333-8333-333333333333");
    private static final UUID REGION_B = UUID.fromString("44444444-4444-4444-8444-444444444444");
    private static final ObjectMapper MAPPER = new ObjectMapper();

    @Autowired
    private TestRestTemplate restTemplate;

    @Autowired
    private InMemoryAuditSink auditSink;

    @BeforeEach
    void clearAudit() {
        auditSink.clear();
    }

    @Test
    void catalogExposesStandardsClausesAndTemplatesToReaders() {
        ResponseEntity<String> standards = exchange(
                HttpMethod.GET, "/api/v1/compliance/standards", null, "VIEWER", TENANT_A, REGION_A);
        assertThat(standards.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode list = read(standards);
        assertThat(list.size()).isEqualTo(3);
        assertThat(texts(list, "code"))
                .contains("DJBH-2.0", "CIS-V8", "ISO27001-2022");

        ResponseEntity<String> detail = exchange(
                HttpMethod.GET, "/api/v1/compliance/standards/DJBH-2.0", null, "AUDITOR", TENANT_A, REGION_A);
        assertThat(detail.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode standard = read(detail);
        assertThat(standard.path("standard").path("name").asText()).contains("等保");
        assertThat(standard.path("clauses").size()).isEqualTo(12);
        assertThat(texts(standard.path("templates"), "clauseId"))
                .contains("8.1.3.2", "8.1.3.3", "8.1.3.4", "8.1.4.2",
                        "8.1.2.1", "8.1.2.2", "8.1.4.4", "8.1.4.8");
        assertThat(texts(standard.path("templates"), "templateKey"))
                .contains("djbh-malware-protection", "djbh-unauthorized-usb",
                        "djbh-patch-baseline", "djbh-weak-account-login",
                        "djbh-unauthorized-egress", "djbh-data-exfiltration");
        assertThat(texts(standard.path("templates"), "riskLevel"))
                .allMatch(level -> List.of("LOW", "MEDIUM", "HIGH", "CRITICAL").contains(level));

        ResponseEntity<String> templates = exchange(
                HttpMethod.GET, "/api/v1/compliance/templates?standardCode=ISO27001-2022",
                null, "VIEWER", TENANT_A, REGION_A);
        assertThat(templates.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(read(templates).size()).isEqualTo(12);

        ResponseEntity<String> templateDetail = exchange(
                HttpMethod.GET, "/api/v1/compliance/templates/DJBH-2.0/djbh-malware-protection",
                null, "VIEWER", TENANT_A, REGION_A);
        assertThat(templateDetail.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode detailBody = read(templateDetail);
        assertThat(detailBody.path("latest").path("version").asInt()).isEqualTo(1);
        assertThat(detailBody.path("versions").size()).isEqualTo(1);
        assertThat(detailBody.path("latest").path("ruleDsl").path("id").asText()).isEqualTo("R-CMP-001");

        ResponseEntity<String> missing = exchange(
                HttpMethod.GET, "/api/v1/compliance/templates/DJBH-2.0/not-exists",
                null, "VIEWER", TENANT_A, REGION_A);
        assertThat(missing.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        assertThat(read(missing).path("code").asText()).isEqualTo("RES_404");
    }

    @Test
    void templateVersionsAreImmutableIdempotentAndValidatedByRuleDsl() {
        String suffix = UUID.randomUUID().toString().substring(0, 8);
        String templateKey = "extra-" + suffix;
        String ruleId = "R-CMP-901";
        ObjectNode request = templateRequest(templateKey, ruleId, "10m");

        ResponseEntity<String> forbidden = exchange(
                HttpMethod.POST, "/api/v1/compliance/templates", request, "OPERATOR", TENANT_A, REGION_A);
        assertThat(forbidden.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        ResponseEntity<String> first = exchange(
                HttpMethod.POST, "/api/v1/compliance/templates", request, "ADMIN", TENANT_A, REGION_A);
        assertThat(first.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        JsonNode created = read(first);
        assertThat(created.path("version").asInt()).isEqualTo(1);
        assertThat(created.path("clauseId").asText()).isEqualTo("8.1.3.2");
        assertThat(created.path("riskLevel").asText()).isEqualTo("HIGH");
        assertThat(created.path("actionType").asText()).isEqualTo("QUARANTINE");
        String templateId = created.path("id").asText();

        ResponseEntity<String> replay = exchange(
                HttpMethod.POST, "/api/v1/compliance/templates", request, "ADMIN", TENANT_A, REGION_A);
        assertThat(replay.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        assertThat(read(replay).path("id").asText()).isEqualTo(templateId);
        assertThat(read(replay).path("version").asInt()).isEqualTo(1);

        ObjectNode changed = templateRequest(templateKey, ruleId, "15m");
        ResponseEntity<String> second = exchange(
                HttpMethod.POST, "/api/v1/compliance/templates", changed, "ADMIN", TENANT_A, REGION_A);
        assertThat(second.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        assertThat(read(second).path("version").asInt()).isEqualTo(2);

        ResponseEntity<String> versions = exchange(
                HttpMethod.GET, "/api/v1/compliance/templates/DJBH-2.0/" + templateKey,
                null, "VIEWER", TENANT_A, REGION_A);
        assertThat(versions.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(read(versions).path("versions").size()).isEqualTo(2);
        assertThat(read(versions).path("latest").path("version").asInt()).isEqualTo(2);

        ObjectNode invalid = templateRequest("invalid-" + suffix, "R-CMP-902", "10m");
        ((ObjectNode) invalid.path("ruleDsl")).remove("action");
        ResponseEntity<String> invalidResponse = exchange(
                HttpMethod.POST, "/api/v1/compliance/templates", invalid, "ADMIN", TENANT_A, REGION_A);
        assertThat(invalidResponse.getStatusCode().value()).isEqualTo(422);
        assertThat(read(invalidResponse).path("code").asText()).isEqualTo("VAL_422");

        assertThat(auditSink.events())
                .anyMatch(event -> "compliance.template.create".equals(event.action())
                        && event.resource().contains(templateKey));
    }

    @Test
    void tailoringPublishApprovalRollbackTraceAndIsolation() {
        String profileName = "等保三级终端基线-" + UUID.randomUUID().toString().substring(0, 8);

        // 裁剪必须覆盖全部条款：缺少条款与排除无原因均拒绝。
        ObjectNode missing = profileCreateBody(profileName, basicItems(null, null, null).subList(0, 1));
        ResponseEntity<String> missingResponse = exchange(
                HttpMethod.POST, "/api/v1/compliance/profiles", missing, "ADMIN", TENANT_A, REGION_A);
        assertThat(missingResponse.getStatusCode().value()).isEqualTo(422);

        ObjectNode noReason = profileCreateBody(profileName, itemsWithExclusion("8.1.4.2", null, null));
        ResponseEntity<String> noReasonResponse = exchange(
                HttpMethod.POST, "/api/v1/compliance/profiles", noReason, "ADMIN", TENANT_A, REGION_A);
        assertThat(noReasonResponse.getStatusCode().value()).isEqualTo(422);

        // 创建 Profile v1（全部 4 条款启用）。
        ObjectNode create = profileCreateBody(profileName, basicItems(null, null, null));
        ResponseEntity<String> createdResponse = exchange(
                HttpMethod.POST, "/api/v1/compliance/profiles", create, "ADMIN", TENANT_A, REGION_A);
        assertThat(createdResponse.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        JsonNode created = read(createdResponse);
        String profileId = created.path("profileId").asText();
        assertThat(created.path("version").asInt()).isEqualTo(1);
        assertThat(created.path("status").asText()).isEqualTo("DRAFT");
        assertThat(created.path("tailoring").size()).isEqualTo(12);
        assertThat(created.path("renderedRules").size()).isZero();
        assertThat(texts(created.path("tailoring"), "templateVersion"))
                .containsOnly("1");

        ResponseEntity<String> duplicate = exchange(
                HttpMethod.POST, "/api/v1/compliance/profiles", create, "ADMIN", TENANT_A, REGION_A);
        assertThat(duplicate.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);

        // 首次发布：阻断/隔离动作需审批，Profile 进入 PENDING_APPROVAL。
        ResponseEntity<String> pending = exchange(
                HttpMethod.POST, "/api/v1/compliance/profiles/" + profileId + ":publish",
                Map.of(), "ADMIN", TENANT_A, REGION_A);
        assertThat(pending.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode pendingBody = read(pending);
        assertThat(pendingBody.path("status").asText()).isEqualTo("PENDING_APPROVAL");
        assertThat(pendingBody.path("renderedRules").size()).isEqualTo(12);
        assertThat(texts(pendingBody.path("renderedRules"), "releaseStatus"))
                .containsOnly("VALIDATED");
        assertThat(texts(pendingBody.path("renderedRules"), "ruleVersion"))
                .containsOnly("1");

        // 通过既有规则审批接口审批后，Profile 状态实时变为 PUBLISHED。
        for (JsonNode rule : pendingBody.path("renderedRules")) {
            ObjectNode approve = MAPPER.createObjectNode();
            approve.put("releaseId", rule.path("releaseId").asText());
            ResponseEntity<String> approved = exchangeAs(
                    HttpMethod.POST, "/api/v1/rules:approve", approve, "ADMIN", "compliance-approver", TENANT_A, REGION_A);
            assertThat(approved.getStatusCode()).isEqualTo(HttpStatus.OK);
        }
        ResponseEntity<String> published = exchange(
                HttpMethod.GET, "/api/v1/compliance/profiles/" + profileId,
                null, "VIEWER", TENANT_A, REGION_A);
        assertThat(published.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(read(published).path("status").asText()).isEqualTo("PUBLISHED");

        // 裁剪生成 v2：排除 8.1.4.2 并调整防恶意软件规则 cooldown。
        ObjectNode tailor = MAPPER.createObjectNode();
        tailor.set("items", MAPPER.valueToTree(
                itemsWithExclusion("8.1.4.2", "开发态裁剪：弱口令检测由主机 EDR 补齐", "20m")));
        ResponseEntity<String> tailored = exchange(
                HttpMethod.POST, "/api/v1/compliance/profiles/" + profileId + ":tailor",
                tailor, "ADMIN", TENANT_A, REGION_A);
        assertThat(tailored.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode tailoredBody = read(tailored);
        assertThat(tailoredBody.path("version").asInt()).isEqualTo(2);
        assertThat(tailoredBody.path("status").asText()).isEqualTo("DRAFT");

        ObjectNode publishV2 = MAPPER.createObjectNode();
        publishV2.put("approvalId", "AP-CMP-2026-01");
        publishV2.put("rolloutMode", "CANARY");
        publishV2.put("canaryPercent", 20);
        ResponseEntity<String> publishedV2 = exchange(
                HttpMethod.POST, "/api/v1/compliance/profiles/" + profileId + ":publish",
                publishV2, "ADMIN", TENANT_A, REGION_A);
        assertThat(publishedV2.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode v2 = read(publishedV2);
        assertThat(v2.path("version").asInt()).isEqualTo(2);
        assertThat(v2.path("status").asText()).isEqualTo("PUBLISHED");
        assertThat(v2.path("renderedRules").size()).isEqualTo(11);
        JsonNode malwareRule = findRule(v2.path("renderedRules"), "R-CMP-001");
        assertThat(malwareRule.path("ruleVersion").asInt()).isEqualTo(2);
        assertThat(malwareRule.path("releaseStatus").asText()).isEqualTo("DISTRIBUTING");
        assertThat(texts(v2.path("renderedRules"), "ruleId")).doesNotContain("R-CMP-004");

        // 追溯与覆盖边界：排除条款必须带原因并出现在 uncoveredClauses。
        ResponseEntity<String> trace = exchange(
                HttpMethod.GET, "/api/v1/compliance/profiles/" + profileId + ":trace?version=2",
                null, "AUDITOR", TENANT_A, REGION_A);
        assertThat(trace.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode traceBody = read(trace);
        assertThat(traceBody.path("coverage").path("totalClauses").asInt()).isEqualTo(12);
        assertThat(traceBody.path("coverage").path("includedClauses").asInt()).isEqualTo(11);
        assertThat(traceBody.path("coverage").path("excludedClauses").asInt()).isEqualTo(1);
        assertThat(traceBody.path("coverage").path("uncoveredClauses").get(0).asText())
                .isEqualTo("8.1.4.2");
        JsonNode excludedItem = findTraceItem(traceBody.path("items"), "8.1.4.2");
        assertThat(excludedItem.path("included").asBoolean()).isFalse();
        assertThat(excludedItem.path("exclusionReason").asText()).contains("EDR");
        assertThat(excludedItem.path("rule").isNull() || excludedItem.path("rule").isMissingNode())
                .isTrue();

        // 回滚到 v1：生成新版本 v3，R-CMP-001 回退到规则版本 1。
        ObjectNode rollback = MAPPER.createObjectNode();
        rollback.put("targetVersion", 1);
        rollback.put("reason", "验证回滚到原始等保基线");
        ResponseEntity<String> rolledBack = exchange(
                HttpMethod.POST, "/api/v1/compliance/profiles/" + profileId + ":rollback",
                rollback, "ADMIN", TENANT_A, REGION_A);
        assertThat(rolledBack.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode v3 = read(rolledBack);
        assertThat(v3.path("version").asInt()).isEqualTo(3);
        assertThat(v3.path("status").asText()).isEqualTo("PUBLISHED");
        assertThat(v3.path("renderedRules").size()).isEqualTo(12);
        assertThat(findRule(v3.path("renderedRules"), "R-CMP-001").path("ruleVersion").asInt())
                .isEqualTo(1);

        // 权限与租户/区域隔离。
        ResponseEntity<String> forbidden = exchange(
                HttpMethod.POST, "/api/v1/compliance/profiles/" + profileId + ":tailor",
                tailor, "OPERATOR", TENANT_A, REGION_A);
        assertThat(forbidden.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        ResponseEntity<String> otherTenant = exchange(
                HttpMethod.GET, "/api/v1/compliance/profiles/" + profileId,
                null, "ADMIN", TENANT_B, REGION_B);
        assertThat(otherTenant.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        ResponseEntity<String> otherList = exchange(
                HttpMethod.GET, "/api/v1/compliance/profiles",
                null, "ADMIN", TENANT_B, REGION_B);
        assertThat(otherList.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(read(otherList).path("total").asInt()).isZero();

        assertThat(auditSink.events())
                .anyMatch(event -> "compliance.profile.create".equals(event.action()))
                .anyMatch(event -> "compliance.profile.tailor".equals(event.action()))
                .anyMatch(event -> "compliance.profile.publish".equals(event.action()))
                .anyMatch(event -> "compliance.profile.rollback".equals(event.action())
                        && event.resource().contains(profileId));
    }

    private static ObjectNode templateRequest(String templateKey, String ruleId, String cooldown) {
        ObjectNode request = MAPPER.createObjectNode();
        request.put("standardCode", "DJBH-2.0");
        request.put("clauseId", "8.1.3.2");
        request.put("templateKey", templateKey);
        request.put("description", "M4-03 额外模板版本");
        ObjectNode ruleDsl = MAPPER.createObjectNode();
        ruleDsl.put("id", ruleId);
        ruleDsl.put("name", "合规额外防恶意软件规则");
        ruleDsl.put("version", 1);
        ruleDsl.put("dslVersion", 1);
        ObjectNode scope = ruleDsl.putObject("scope");
        scope.put("tenant", "*");
        scope.put("region", "*");
        ObjectNode when = ruleDsl.putObject("when");
        when.put("field", "security.av_installed");
        when.put("op", "eq");
        when.put("value", false);
        ruleDsl.put("risk", "HIGH");
        ObjectNode action = ruleDsl.putObject("action");
        action.put("type", "QUARANTINE");
        action.put("target", "device");
        action.put("requireApproval", true);
        ruleDsl.putObject("window").put("cooldown", "${cooldown}");
        request.set("ruleDsl", ruleDsl);
        ObjectNode schema = MAPPER.createObjectNode();
        schema.put("type", "object");
        schema.putObject("properties").putObject("cooldown").put("type", "string");
        request.set("parameterSchema", schema);
        ObjectNode defaults = MAPPER.createObjectNode();
        defaults.put("cooldown", cooldown);
        request.set("defaultParams", defaults);
        return request;
    }

    private static ObjectNode profileCreateBody(String name, List<ObjectNode> items) {
        ObjectNode body = MAPPER.createObjectNode();
        body.put("standardCode", "DJBH-2.0");
        body.put("name", name);
        body.put("description", "M4-03 集成测试 Profile");
        body.set("items", MAPPER.valueToTree(items));
        return body;
    }

    private static List<ObjectNode> basicItems(String excludeClause, String excludeReason, String cooldown) {
        Map<String, String> mapping = new LinkedHashMap<>();
        mapping.put("8.1.3.2", "djbh-malware-protection");
        mapping.put("8.1.3.3", "djbh-unauthorized-usb");
        mapping.put("8.1.3.4", "djbh-patch-baseline");
        mapping.put("8.1.4.2", "djbh-weak-account-login");
        mapping.put("8.1.2.1", "djbh-unauthorized-egress");
        mapping.put("8.1.2.2", "djbh-plaintext-transfer");
        mapping.put("8.1.3.1", "djbh-unauthorized-attach");
        mapping.put("8.1.3.5", "djbh-audit-agent-stop");
        mapping.put("8.1.3.6", "djbh-attestation-failed");
        mapping.put("8.1.4.4", "djbh-high-risk-service-port");
        mapping.put("8.1.4.7", "djbh-sensitive-file-upload");
        mapping.put("8.1.4.8", "djbh-data-exfiltration");
        List<ObjectNode> items = new java.util.ArrayList<>();
        mapping.forEach((clauseId, templateKey) -> {
            ObjectNode item = MAPPER.createObjectNode();
            item.put("clauseId", clauseId);
            if (clauseId.equals(excludeClause)) {
                item.put("included", false);
                if (excludeReason != null) {
                    item.put("reason", excludeReason);
                }
            } else {
                item.put("included", true);
                item.put("templateKey", templateKey);
                if (clauseId.equals("8.1.3.2") && cooldown != null) {
                    item.set("params", MAPPER.valueToTree(Map.of("cooldown", cooldown)));
                }
            }
            items.add(item);
        });
        return items;
    }

    private static List<ObjectNode> itemsWithExclusion(String clauseId, String reason, String cooldown) {
        return basicItems(clauseId, reason, cooldown);
    }

    private static List<String> texts(JsonNode array, String field) {
        List<String> values = new ArrayList<>();
        if (array != null) {
            for (JsonNode item : array) {
                values.add(item.path(field).asText());
            }
        }
        return values;
    }

    private static JsonNode read(ResponseEntity<String> response) {
        return MAPPER.readTree(response.getBody());
    }

    private static JsonNode findRule(JsonNode rules, String ruleId) {
        for (JsonNode rule : rules) {
            if (ruleId.equals(rule.path("ruleId").asText())) {
                return rule;
            }
        }
        throw new AssertionError("规则未找到: " + ruleId);
    }

    private static JsonNode findTraceItem(JsonNode items, String clauseId) {
        for (JsonNode item : items) {
            if (clauseId.equals(item.path("clauseId").asText())) {
                return item;
            }
        }
        throw new AssertionError("追溯条款未找到: " + clauseId);
    }

    private ResponseEntity<String> exchange(
            HttpMethod method,
            String path,
            Object body,
            String roles,
            UUID tenantId,
            UUID regionId) {
        return exchangeAs(method, path, body, roles, null, tenantId, regionId);
    }

    private ResponseEntity<String> exchangeAs(
            HttpMethod method,
            String path,
            Object body,
            String roles,
            String userId,
            UUID tenantId,
            UUID regionId) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set(TenantContextFilter.HEADER_TENANT, tenantId.toString());
        headers.set(TenantContextFilter.HEADER_REGION, regionId.toString());
        headers.set("Idempotency-Key", UUID.randomUUID().toString());
        if (userId != null) {
            headers.set(TenantContextFilter.HEADER_USER, userId);
        }
        if (roles != null) {
            headers.set(TenantContextFilter.HEADER_ROLES, roles);
        }
        String payload = body == null ? null : MAPPER.writeValueAsString(body);
        return restTemplate.exchange(path, method, new HttpEntity<>(payload, headers), String.class);
    }
}
