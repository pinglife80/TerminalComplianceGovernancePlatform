package com.tcgp.controlplane.compliance;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.compliance.ComplianceModels.Clause;
import com.tcgp.controlplane.compliance.ComplianceModels.RuleTemplate;
import com.tcgp.controlplane.compliance.ComplianceModels.Standard;
import com.tcgp.controlplane.rule.RuleDslValidator;
import com.tcgp.controlplane.rule.RuleValidationError;
import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import java.util.stream.Collectors;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

/** G-10/FR-GOV-06：三标准条款库扩充、模板唯一性与默认参数渲染后规则 DSL 校验。 */
class ComplianceSeedTest {

    private static final ObjectMapper MAPPER = new ObjectMapper();

    @Test
    void standardCatalogCoversExpandedClausesAndTemplates() {
        List<Standard> standards = ComplianceSeed.standards();
        List<Clause> clauses = ComplianceSeed.clauses();
        List<RuleTemplate> templates = ComplianceSeed.templates();
        assertThat(standards).extracting(Standard::code)
                .containsExactly("DJBH-2.0", "CIS-V8", "ISO27001-2022");
        assertThat(clauses).hasSize(36);
        assertThat(templates).hasSize(36);
        for (String standardCode : List.of("DJBH-2.0", "CIS-V8", "ISO27001-2022")) {
            List<Clause> standardClauses = clauses.stream()
                    .filter(clause -> clause.standardCode().equals(standardCode))
                    .toList();
            List<RuleTemplate> standardTemplates = templates.stream()
                    .filter(template -> template.standardCode().equals(standardCode))
                    .toList();
            assertThat(standardClauses).hasSize(12);
            assertThat(standardTemplates).hasSize(12);
            Set<String> clauseIds = standardClauses.stream()
                    .map(Clause::clauseId)
                    .collect(Collectors.toSet());
            assertThat(clauseIds).hasSize(12);
            assertThat(standardTemplates).extracting(RuleTemplate::clauseId)
                    .allMatch(clauseIds::contains);
            assertThat(standardTemplates.stream()
                    .map(RuleTemplate::clauseId)
                    .collect(Collectors.toSet()))
                    .isEqualTo(clauseIds);
            assertThat(standardTemplates.stream()
                    .map(RuleTemplate::templateKey)
                    .collect(Collectors.toSet()))
                    .hasSize(12);
        }
        assertThat(templates).extracting(template -> template.ruleDsl().path("id").asText())
                .doesNotHaveDuplicates()
                .contains("R-CMP-001", "R-CMP-011", "R-CMP-027", "R-CMP-036");
        assertThat(clauses).extracting(Clause::clauseId)
                .contains("8.1.2.1", "8.1.4.8", "1.1", "12.4", "A.5.9", "A.8.20");
    }

    @Test
    void everySeedTemplateRendersWithDefaultsAndPassesRuleDslValidation() {
        RuleDslValidator validator = new RuleDslValidator((context, name) -> Optional.empty());
        TemplateRenderer renderer = new TemplateRenderer(MAPPER);
        UUID tenantId = UUID.fromString("11111111-1111-4111-8111-111111111111");
        TenantContext context = new TenantContext(
                tenantId,
                UUID.fromString("22222222-2222-4222-8222-222222222222"),
                "compliance-seed",
                Set.of(Role.ADMIN),
                "compliance-seed-test");
        for (RuleTemplate template : ComplianceSeed.templates()) {
            JsonNode rendered = renderer.render(template, Map.of());
            List<RuleValidationError> errors = validator.validate(context, rendered);
            assertThat(errors)
                    .as("模板 %s/%s 渲染后的规则 DSL 必须通过校验", template.standardCode(), template.templateKey())
                    .isEmpty();
            assertThat(rendered.path("id").asText()).isEqualTo(template.ruleDsl().path("id").asText());
            assertThat(rendered.path("risk").asText()).isEqualTo(template.riskLevel());
            assertThat(rendered.path("action").path("type").asText()).isEqualTo(template.actionType());
            assertThat(template.name().length()).isLessThanOrEqualTo(40);
        }
    }
}
