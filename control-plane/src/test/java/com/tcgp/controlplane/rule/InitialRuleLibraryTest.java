package com.tcgp.controlplane.rule;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.io.InputStream;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.core.io.ClassPathResource;
import tools.jackson.databind.JsonNode;

class InitialRuleLibraryTest {

    private static final List<String> RULES = List.of(
            "R-USB-001.json",
            "R-EDR-001.json",
            "R-PORT-001.json",
            "R-BRUTE-001.json",
            "R-PATCH-001.json",
            "R-TRUST-001.json");

    @Test
    void allInitialP0RulesAreValidAndCompilable() throws Exception {
        InMemoryRuleListCatalog catalog = new InMemoryRuleListCatalog();
        RuleDslValidator validator = new RuleDslValidator(catalog);
        RuleCompiler compiler = new RuleCompiler(RuleFixtures.MAPPER, catalog);
        TenantContext context = new TenantContext(
                UUID.fromString("00000000-0000-0000-0000-000000000001"),
                UUID.fromString("00000000-0000-0000-0000-000000000002"),
                "rule-library-test",
                Set.of(Role.ADMIN),
                "rule-library-test");
        for (String file : RULES) {
            JsonNode dsl;
            try (InputStream in = new ClassPathResource("rules/initial/" + file).getInputStream()) {
                dsl = RuleFixtures.MAPPER.readTree(in);
            }
            List<RuleValidationError> errors = validator.validate(context, dsl);
            assertThat(errors).as(file + " 校验失败").isEmpty();
            CompiledRule compiled = compiler.compile(context, dsl);
            assertThat(compiled.ruleId()).isNotBlank();
            assertThat(compiled.checksum()).hasSize(64);
        }
    }
}
