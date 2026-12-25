package com.tcgp.controlplane.compliance;

import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.AuditSink;
import com.tcgp.controlplane.compliance.ComplianceExceptions.Conflict;
import com.tcgp.controlplane.compliance.ComplianceExceptions.NotFound;
import com.tcgp.controlplane.compliance.ComplianceExceptions.Validation;
import com.tcgp.controlplane.compliance.ComplianceModels.Clause;
import com.tcgp.controlplane.compliance.ComplianceModels.RuleTemplate;
import com.tcgp.controlplane.compliance.ComplianceModels.Standard;
import com.tcgp.controlplane.compliance.ComplianceModels.StandardView;
import com.tcgp.controlplane.compliance.ComplianceModels.TemplateCreateRequest;
import com.tcgp.controlplane.compliance.ComplianceModels.TemplateDetail;
import com.tcgp.controlplane.rule.RuleDslValidator;
import com.tcgp.controlplane.rule.RuleValidationError;
import com.tcgp.controlplane.security.TenantContext;
import java.time.Clock;
import java.time.Instant;
import java.util.List;
import java.util.UUID;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

/**
 * 合规标准目录服务（FR-GOV-06、系统设计 §5.11）：
 * 标准/条款查询、条款到规则模板映射与不可变版本创建；模板规则 DSL 复用规则校验器校验。
 */
@Service
@Transactional(readOnly = true)
public class ComplianceCatalogService {

    private static final java.util.regex.Pattern TEMPLATE_KEY = java.util.regex.Pattern.compile("^[a-z][a-z0-9-]{1,63}$");

    private final ComplianceStore store;
    private final TemplateRenderer renderer;
    private final RuleDslValidator validator;
    private final AuditSink auditSink;
    private final ObjectMapper objectMapper;
    private final Clock clock;

    public ComplianceCatalogService(
            ComplianceStore store,
            TemplateRenderer renderer,
            RuleDslValidator validator,
            AuditSink auditSink,
            ObjectMapper objectMapper,
            Clock clock) {
        this.store = store;
        this.renderer = renderer;
        this.validator = validator;
        this.auditSink = auditSink;
        this.objectMapper = objectMapper;
        this.clock = clock;
    }

    public List<Standard> listStandards() {
        return store.listStandards();
    }

    public StandardView getStandard(String standardCode) {
        Standard standard = store.findStandard(standardCode)
                .orElseThrow(() -> new NotFound("合规标准不存在: " + standardCode));
        List<Clause> clauses = store.listClauses(standardCode);
        List<RuleTemplate> templates = store.listLatestTemplates(standardCode, null);
        return new StandardView(standard, clauses, templates);
    }

    public List<RuleTemplate> listTemplates(String standardCode, String clauseId) {
        if (StringUtils.hasText(standardCode) && store.findStandard(standardCode).isEmpty()) {
            throw new NotFound("合规标准不存在: " + standardCode);
        }
        return store.listLatestTemplates(
                StringUtils.hasText(standardCode) ? standardCode : null,
                StringUtils.hasText(clauseId) ? clauseId : null);
    }

    public TemplateDetail getTemplateDetail(String standardCode, String templateKey) {
        List<RuleTemplate> versions = store.listTemplateVersions(standardCode, templateKey);
        if (versions.isEmpty()) {
            throw new NotFound("合规模板不存在: " + standardCode + "/" + templateKey);
        }
        return new TemplateDetail(versions.get(versions.size() - 1), versions);
    }

    @Transactional
    public synchronized RuleTemplate createTemplate(
            TenantContext context, TemplateCreateRequest request, String idempotencyKey) {
        if (request == null) {
            throw new Validation("$", "REQUEST_REQUIRED", "请求正文不能为空");
        }
        String standardCode = requireText(request.standardCode(), "$.standardCode", "标准编码");
        String clauseId = requireText(request.clauseId(), "$.clauseId", "条款编号");
        String templateKey = requireText(request.templateKey(), "$.templateKey", "模板 key");
        if (!TEMPLATE_KEY.matcher(templateKey).matches()) {
            throw new Validation(
                    "$.templateKey", "TEMPLATE_KEY_INVALID", "模板 key 必须匹配 ^[a-z][a-z0-9-]{1,63}$");
        }
        String description = request.description() == null ? "" : request.description().trim();
        if (description.length() > 1000) {
            throw new Validation("$.description", "DESCRIPTION_TOO_LONG", "模板描述不得超过 1000 字符");
        }
        if (store.findStandard(standardCode).isEmpty()) {
            throw new NotFound("合规标准不存在: " + standardCode);
        }
        if (!store.listClauses(standardCode).stream().anyMatch(item -> item.clauseId().equals(clauseId))) {
            throw new Validation("$.clauseId", "CLAUSE_NOT_FOUND", "条款不存在或不属于该标准: " + clauseId);
        }
        JsonNode ruleDsl = request.ruleDsl();
        if (ruleDsl == null || !ruleDsl.isObject()) {
            throw new Validation("$.ruleDsl", "RULE_DSL_REQUIRED", "必须提供 JSON 对象的规则 DSL 模板");
        }
        JsonNode defaultParams = request.defaultParams() == null
                ? objectMapper.createObjectNode()
                : request.defaultParams();
        if (!defaultParams.isObject()) {
            throw new Validation("$.defaultParams", "DEFAULT_PARAMS_INVALID", "默认参数必须为 JSON 对象");
        }
        JsonNode parameterSchema = request.parameterSchema() == null
                ? objectMapper.createObjectNode()
                : request.parameterSchema();
        if (!parameterSchema.isObject()) {
            throw new Validation("$.parameterSchema", "PARAMETER_SCHEMA_INVALID", "参数 schema 必须为 JSON 对象");
        }
        RuleTemplate candidate = new RuleTemplate(
                UUID.randomUUID(),
                standardCode,
                clauseId,
                templateKey,
                1,
                "",
                description,
                ruleDsl,
                parameterSchema,
                defaultParams,
                "MEDIUM",
                "ALLOW",
                context.userId(),
                clock.instant());
        JsonNode rendered = renderer.render(candidate, null);
        List<RuleValidationError> errors = validator.validate(context, rendered);
        if (!errors.isEmpty()) {
            throw new Validation(errors);
        }
        String name = rendered.path("name").asText();
        String riskLevel = rendered.path("risk").asText();
        String actionType = rendered.path("action").path("type").asText();

        store.lockTemplate(standardCode, templateKey);
        RuleTemplate latest = store.findLatestTemplate(standardCode, templateKey).orElse(null);
        if (latest != null) {
            if (!latest.clauseId().equals(clauseId)) {
                throw new Conflict("模板 key 已映射到其他条款，请使用新的 templateKey: " + templateKey);
            }
            if (latest.ruleDsl().equals(ruleDsl)
                    && latest.parameterSchema().equals(parameterSchema)
                    && latest.defaultParams().equals(defaultParams)
                    && latest.description().equals(description)
                    && latest.name().equals(name)
                    && latest.riskLevel().equals(riskLevel)
                    && latest.actionType().equals(actionType)) {
                return latest;
            }
        }
        int nextVersion = latest == null ? 1 : latest.version() + 1;
        Instant now = clock.instant();
        RuleTemplate saved = store.insertTemplate(new RuleTemplate(
                UUID.randomUUID(),
                standardCode,
                clauseId,
                templateKey,
                nextVersion,
                name,
                description,
                ruleDsl,
                parameterSchema,
                defaultParams,
                riskLevel,
                actionType,
                context.userId(),
                now));
        audit(context, "compliance.template.create", "compliance-template:" + standardCode + "/" + templateKey,
                latest == null ? "absent" : "version=" + latest.version(),
                "version=" + saved.version() + ",clauseId=" + clauseId
                        + ",risk=" + riskLevel + ",actionType=" + actionType,
                "CREATE_TEMPLATE",
                "templateKey=" + templateKey + ",standardCode=" + standardCode
                        + ",idempotencyKey=" + safeKey(idempotencyKey));
        return saved;
    }

    private static String requireText(String value, String path, String label) {
        if (!StringUtils.hasText(value)) {
            throw new Validation(path, "FIELD_REQUIRED", label + "不能为空");
        }
        return value.trim();
    }

    private static String safeKey(String key) {
        return key == null || key.isBlank() ? "" : key.trim();
    }

    private void audit(
            TenantContext context,
            String action,
            String resource,
            String beforeState,
            String afterState,
            String decision,
            String reason) {
        auditSink.record(new AuditEvent(
                context.tenantId(),
                context.regionId(),
                context.userId(),
                context.roles(),
                action,
                resource,
                beforeState,
                afterState,
                decision,
                reason,
                context.requestId(),
                context.userAgent(),
                clock.instant()));
    }
}
