package com.tcgp.controlplane.rule;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.security.AccessDeniedException;
import com.tcgp.controlplane.security.TenantContext;
import java.util.List;
import java.util.Set;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.node.ObjectNode;

class RuleDslValidatorTest {

    private InMemoryRuleListCatalog catalog;
    private RuleDslValidator validator;
    private TenantContext context;

    @BeforeEach
    void setUp() {
        catalog = new InMemoryRuleListCatalog();
        validator = new RuleDslValidator(catalog);
        context = RuleFixtures.context(RuleFixtures.TENANT_A);
    }

    @Test
    void validRuleHasNoErrors() {
        assertThat(validator.validate(context, RuleFixtures.baseRule())).isEmpty();
    }

    @Test
    void schemaRejectsMissingRequiredFieldWithPath() {
        ObjectNode rule = (ObjectNode) RuleFixtures.baseRule();
        rule.remove("action");

        List<RuleValidationError> errors = validator.validate(context, rule);

        assertThat(errors).isNotEmpty();
        assertThat(errors.get(0).code()).isEqualTo("SCHEMA_REQUIRED");
        assertThat(errors.get(0).path()).isEqualTo("$.action");
    }

    @Test
    void schemaRejectsUnknownProperty() {
        ObjectNode rule = (ObjectNode) RuleFixtures.baseRule();
        rule.put("surprise", true);

        assertThat(validator.validate(context, rule))
                .singleElement()
                .satisfies(error -> {
                    assertThat(error.path()).isEqualTo("$.surprise");
                    assertThat(error.code()).isEqualTo("SCHEMA_ADDITIONALPROPERTIES");
                });
    }

    @Test
    void schemaRejectsEmptyConditionList() {
        JsonNode rule = RuleFixtures.ruleWithCondition("{ \"all\": [] }");

        assertThat(validator.validate(context, rule))
                .singleElement()
                .satisfies(error -> {
                    assertThat(error.path()).isEqualTo("$.when.all");
                    assertThat(error.code()).isEqualTo("SCHEMA_MINITEMS");
                });
    }

    @Test
    void schemaRejectsLongName() {
        ObjectNode rule = (ObjectNode) RuleFixtures.baseRule();
        rule.put("name", "超".repeat(41));

        assertThat(validator.validate(context, rule))
                .anySatisfy(error -> assertThat(error.path()).contains("name"));
    }

    @Test
    void schemaRejectsUnknownOperator() {
        JsonNode rule = RuleFixtures.ruleWithCondition(
                "{ \"field\": \"device.type\", \"op\": \"like\", \"value\": \"storage\" }");

        assertThat(validator.validate(context, rule))
                .singleElement()
                .satisfies(error -> {
                    assertThat(error.path()).isEqualTo("$.when.op");
                    assertThat(error.code()).isEqualTo("SCHEMA_ENUM");
                });
    }

    @Test
    void semanticRejectsUnknownField() {
        JsonNode rule = RuleFixtures.ruleWithCondition(
                "{ \"field\": \"device.unknown\", \"op\": \"eq\", \"value\": \"x\" }");

        assertThat(validator.validate(context, rule))
                .singleElement()
                .satisfies(error -> {
                    assertThat(error.path()).isEqualTo("$.when.field");
                    assertThat(error.code()).isEqualTo("UNKNOWN_FIELD");
                });
    }

    @Test
    void semanticRejectsTypeMismatch() {
        JsonNode rule = RuleFixtures.ruleWithCondition(
                "{ \"field\": \"device.authorized\", \"op\": \"eq\", \"value\": \"false\" }");

        assertThat(validator.validate(context, rule))
                .singleElement()
                .satisfies(error -> assertThat(error.code()).isEqualTo("TYPE_MISMATCH"));
    }

    @Test
    void semanticRejectsCidrOnNonIpField() {
        JsonNode rule = RuleFixtures.ruleWithCondition(
                "{ \"field\": \"device.type\", \"op\": \"cidr\", \"value\": \"192.0.2.0/24\" }");

        assertThat(validator.validate(context, rule))
                .singleElement()
                .satisfies(error -> assertThat(error.code()).isEqualTo("OPERATOR_NOT_APPLICABLE"));
    }

    @Test
    void semanticRejectsInvalidCidr() {
        JsonNode rule = RuleFixtures.ruleWithCondition(
                "{ \"field\": \"device.ip\", \"op\": \"cidr\", \"value\": \"192.0.2.0/33\" }");

        assertThat(validator.validate(context, rule))
                .singleElement()
                .satisfies(error -> assertThat(error.code()).isEqualTo("INVALID_CIDR"));
    }

    @Test
    void semanticRejectsOverlongRegex() {
        JsonNode rule = RuleFixtures.ruleWithCondition(
                "{ \"field\": \"device.hostname\", \"op\": \"matches\", \"value\": \""
                        + "a".repeat(257) + "\" }");

        assertThat(validator.validate(context, rule))
                .singleElement()
                .satisfies(error -> assertThat(error.code()).isEqualTo("REGEX_TOO_LONG"));
    }

    @Test
    void semanticRejectsInvalidRegex() {
        JsonNode rule = RuleFixtures.ruleWithCondition(
                "{ \"field\": \"device.hostname\", \"op\": \"matches\", \"value\": \"(\" }");

        assertThat(validator.validate(context, rule))
                .singleElement()
                .satisfies(error -> assertThat(error.code()).isEqualTo("INVALID_REGEX"));
    }

    @Test
    void semanticRejectsTimeWindowOver24Hours() {
        JsonNode rule = RuleFixtures.ruleWithCondition(
                "{ \"time_window\": { \"size\": \"25h\", \"agg\": \"count\" } }");

        assertThat(validator.validate(context, rule))
                .singleElement()
                .satisfies(error -> assertThat(error.code()).isEqualTo("DURATION_TOO_LONG"));
    }

    @Test
    void semanticRejectsCooldownBelowOneMinute() {
        ObjectNode rule = (ObjectNode) RuleFixtures.baseRule();
        ((ObjectNode) rule.get("window")).put("cooldown", "30s");

        assertThat(validator.validate(context, rule))
                .singleElement()
                .satisfies(error -> {
                    assertThat(error.path()).isEqualTo("$.window.cooldown");
                    assertThat(error.code()).isEqualTo("DURATION_TOO_SHORT");
                });
    }

    @Test
    void semanticRejectsNestingDeeperThanFive() {
        JsonNode rule = RuleFixtures.ruleWithCondition("""
                { "all": [ { "all": [ { "all": [ { "all": [ { "all": [
                  { "all": [ { "field": "device.type", "op": "eq", "value": "storage" } ] }
                ] } ] } ] } ] } ] }
                """);

        assertThat(validator.validate(context, rule))
                .anySatisfy(error -> assertThat(error.code()).isEqualTo("NESTING_TOO_DEEP"));
    }

    @Test
    void semanticRejectsMissingList() {
        JsonNode rule = RuleFixtures.ruleWithCondition(
                "{ \"in_list\": { \"list\": \"WL-TRUSTED\", \"field\": \"device.ip\" } }");

        assertThat(validator.validate(context, rule))
                .singleElement()
                .satisfies(error -> {
                    assertThat(error.path()).isEqualTo("$.when.in_list.list");
                    assertThat(error.code()).isEqualTo("LIST_NOT_FOUND");
                });
    }

    @Test
    void semanticRejectsDisabledList() {
        catalog.register(RuleFixtures.TENANT_A, "WL-TRUSTED", false, Set.of("192.0.2.1"));
        JsonNode rule = RuleFixtures.ruleWithCondition(
                "{ \"in_list\": { \"list\": \"WL-TRUSTED\", \"field\": \"device.ip\" } }");

        assertThat(validator.validate(context, rule))
                .singleElement()
                .satisfies(error -> assertThat(error.code()).isEqualTo("LIST_DISABLED"));
    }

    @Test
    void crossTenantListIsTreatedAsMissing() {
        catalog.register(
                RuleFixtures.TENANT_B, "WL-TRUSTED", true, Set.of("192.0.2.1"));
        JsonNode rule = RuleFixtures.ruleWithCondition(
                "{ \"in_list\": { \"list\": \"WL-TRUSTED\", \"field\": \"device.ip\" } }");

        assertThat(validator.validate(context, rule))
                .singleElement()
                .satisfies(error -> assertThat(error.code()).isEqualTo("LIST_NOT_FOUND"));
    }

    @Test
    void crossTenantScopeIsForbidden() {
        ObjectNode rule = (ObjectNode) RuleFixtures.baseRule();
        ((ObjectNode) rule.get("scope")).put("tenant", RuleFixtures.TENANT_B.toString());

        assertThatThrownBy(() -> validator.validate(context, rule))
                .isInstanceOf(AccessDeniedException.class)
                .satisfies(error -> assertThat(((AccessDeniedException) error).reason())
                        .isEqualTo(AccessDeniedException.DATA_SCOPE_MISMATCH));
    }

    @Test
    void crossRegionScopeIsForbidden() {
        ObjectNode rule = (ObjectNode) RuleFixtures.baseRule();
        ((ObjectNode) rule.get("scope")).put("region", RuleFixtures.REGION_B.toString());

        assertThatThrownBy(() -> validator.validate(context, rule))
                .isInstanceOf(AccessDeniedException.class)
                .satisfies(error -> assertThat(((AccessDeniedException) error).reason())
                        .isEqualTo(AccessDeniedException.DATA_SCOPE_MISMATCH));
    }

    @Test
    void explicitSameRegionScopeIsAllowed() {
        ObjectNode rule = (ObjectNode) RuleFixtures.baseRule();
        ((ObjectNode) rule.get("scope")).put("region", RuleFixtures.REGION_A.toString());

        assertThat(validator.validate(context, rule)).isEmpty();
    }

    @Test
    void acceptsFrDet03FunctionAliasesAndRelativeTimeExpressions() {
        for (String condition : List.of(
                "{ \"field\": \"device.ip\", \"op\": \"ip_in_range\", \"value\": \"10.0.0.0/8\" }",
                "{ \"field\": \"device.mac\", \"op\": \"mac_oui\", \"value\": \"00:00:5E\" }",
                "{ \"field\": \"event.timestamp\", \"op\": \"ge\", \"value\": { \"fn\": \"now\" } }",
                "{ \"field\": \"event.timestamp\", \"op\": \"ge\", \"value\": { \"fn\": \"today\", \"timezone\": \"Asia/Shanghai\" } }",
                "{ \"field\": \"event.timestamp\", \"op\": \"lt\", \"value\": { \"fn\": \"ago\", \"duration\": \"24h\" } }")) {
            assertThat(validator.validate(context, RuleFixtures.ruleWithCondition(condition))).isEmpty();
        }
    }

    @Test
    void rejectsInvalidFrDet03FunctionArguments() {
        List<String> conditions = List.of(
                "{ \"field\": \"device.type\", \"op\": \"ip_in_range\", \"value\": \"10.0.0.0/8\" }",
                "{ \"field\": \"device.ip\", \"op\": \"ip_in_range\", \"value\": \"not-cidr\" }",
                "{ \"field\": \"device.type\", \"op\": \"mac_oui\", \"value\": \"00:00:5e\" }",
                "{ \"field\": \"device.mac\", \"op\": \"mac_oui\", \"value\": \"zz:zz:zz\" }",
                "{ \"field\": \"event.timestamp\", \"op\": \"ge\", \"value\": { \"fn\": \"yesterday\" } }",
                "{ \"field\": \"event.timestamp\", \"op\": \"ge\", \"value\": { \"fn\": \"now\", \"timezone\": \"UTC\" } }",
                "{ \"field\": \"event.timestamp\", \"op\": \"ge\", \"value\": { \"fn\": \"today\", \"duration\": \"1h\" } }",
                "{ \"field\": \"event.timestamp\", \"op\": \"ge\", \"value\": { \"fn\": \"ago\" } }",
                "{ \"field\": \"event.timestamp\", \"op\": \"ge\", \"value\": { \"fn\": \"today\", \"timezone\": \"Mars/Olympus\" } }");
        for (String condition : conditions) {
            assertThat(validator.validate(context, RuleFixtures.ruleWithCondition(condition)))
                    .as(condition)
                    .isNotEmpty();
        }
    }

    @ParameterizedTest
    @ValueSource(strings = {"1m", "59s", "2h"})
    void cooldownBoundary(String cooldown) {
        ObjectNode rule = (ObjectNode) RuleFixtures.baseRule();
        ((ObjectNode) rule.get("window")).put("cooldown", cooldown);

        List<RuleValidationError> errors = validator.validate(context, rule);

        if ("59s".equals(cooldown)) {
            assertThat(errors).singleElement()
                    .satisfies(error -> assertThat(error.code()).isEqualTo("DURATION_TOO_SHORT"));
        } else {
            assertThat(errors).isEmpty();
        }
    }
}
