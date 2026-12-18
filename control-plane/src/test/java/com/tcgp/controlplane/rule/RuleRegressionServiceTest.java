package com.tcgp.controlplane.rule;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.rule.RuleRegressionService.ExpectedOutcome;
import com.tcgp.controlplane.rule.RuleRegressionService.RegressionRequest;
import com.tcgp.controlplane.rule.RuleRegressionService.RegressionSample;
import com.tcgp.controlplane.security.TenantContext;
import java.util.List;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.JsonNode;

class RuleRegressionServiceTest {

    private InMemoryRuleListCatalog catalog;
    private RuleRegressionService service;
    private TenantContext context;

    @BeforeEach
    void setUp() {
        catalog = new InMemoryRuleListCatalog();
        RuleDslValidator validator = new RuleDslValidator(catalog);
        service = new RuleRegressionService(
                validator, new RuleCompiler(RuleFixtures.MAPPER, catalog));
        context = RuleFixtures.context(RuleFixtures.TENANT_A);
    }

    @Test
    void regressionPassesHitMissAndBoundarySamples() {
        RegressionRequest request = new RegressionRequest(
                RuleFixtures.baseRule(),
                List.of(
                        sample("命中", """
                                { "device": { "type": "storage", "authorized": false }, "event": { "type": "usb.insert" } }
                                """, "FAIL", "HIGH", "BLOCK"),
                        sample("不命中", """
                                { "device": { "type": "storage", "authorized": true }, "event": { "type": "usb.insert" } }
                                """, "PASS", "HIGH", "NONE"),
                        sample("边界-字段缺失", """
                                { "device": { "type": "storage" }, "event": { "type": "usb.insert" } }
                                """, "UNKNOWN", "HIGH", "NONE")));

        RuleRegressionService.RegressionReport report = service.run(context, request);

        assertThat(report.ruleId()).isEqualTo("R-USB-001");
        assertThat(report.ruleVersion()).isEqualTo(1);
        assertThat(report.engineVersion()).isEqualTo("1.0.0");
        assertThat(report.total()).isEqualTo(3);
        assertThat(report.passed()).isEqualTo(3);
        assertThat(report.failed()).isZero();
        assertThat(report.diffs()).isEmpty();
    }

    @Test
    void regressionReportsFieldLevelDifferences() {
        RegressionRequest request = new RegressionRequest(
                RuleFixtures.baseRule(),
                List.of(
                        sample("期望错误", """
                                { "device": { "type": "storage", "authorized": false }, "event": { "type": "usb.insert" } }
                                """, "PASS", "HIGH", "NONE"),
                        sample("不命中", """
                                { "device": { "type": "storage", "authorized": true }, "event": { "type": "usb.insert" } }
                                """, "PASS", "HIGH", "NONE"),
                        sample("边界-字段缺失", """
                                { "device": { "type": "storage" }, "event": { "type": "usb.insert" } }
                                """, "UNKNOWN", "HIGH", "NONE")));

        RuleRegressionService.RegressionReport report = service.run(context, request);

        assertThat(report.failed()).isEqualTo(1);
        assertThat(report.diffs()).extracting(RuleRegressionService.RegressionDiff::path)
                .containsExactlyInAnyOrder("verdict", "action");
        assertThat(report.diffs()).allSatisfy(diff -> assertThat(diff.sample()).isEqualTo("期望错误"));
    }

    @Test
    void regressionReplaysHistoryForTimeWindow() {
        JsonNode rule = RuleFixtures.ruleWithCondition(
                "{ \"time_window\": { \"size\": \"1h\", \"agg\": \"count\" } }");
        JsonNode event = RuleFixtures.json(
                "{ \"event\": { \"timestamp\": \"2026-06-01T10:00:00Z\" } }");
        RegressionRequest request = new RegressionRequest(
                rule,
                List.of(
                        new RegressionSample(
                                "窗口内有历史",
                                event,
                                List.of(RuleFixtures.json(
                                        "{ \"event\": { \"timestamp\": \"2026-06-01T09:30:00Z\" } }")),
                                new ExpectedOutcome("FAIL", "HIGH", "BLOCK")),
                        new RegressionSample(
                                "窗口内无历史", event, List.of(),
                                new ExpectedOutcome("PASS", "HIGH", "NONE")),
                        new RegressionSample(
                                "历史超出窗口",
                                event,
                                List.of(RuleFixtures.json(
                                        "{ \"event\": { \"timestamp\": \"2026-06-01T07:00:00Z\" } }")),
                                new ExpectedOutcome("PASS", "HIGH", "NONE"))));

        RuleRegressionService.RegressionReport report = service.run(context, request);

        assertThat(report.passed()).isEqualTo(3);
    }

    @Test
    void regressionRejectsInvalidRuleWithFieldErrors() {
        JsonNode rule = RuleFixtures.ruleWithCondition(
                "{ \"field\": \"device.unknown\", \"op\": \"eq\", \"value\": \"x\" }");

        assertThatThrownBy(() -> service.run(context, new RegressionRequest(rule, List.of())))
                .isInstanceOf(RuleValidationException.class)
                .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                        .anySatisfy(item -> assertThat(item.path()).isEqualTo("$.when.field")));
    }

    @Test
    void regressionRequiresThreeSamples() {
        RegressionRequest request = new RegressionRequest(
                RuleFixtures.baseRule(),
                List.of(sample("只有一组", """
                        { "device": { "type": "storage", "authorized": false }, "event": { "type": "usb.insert" } }
                        """, "FAIL", "HIGH", "BLOCK")));

        assertThatThrownBy(() -> service.run(context, request))
                .isInstanceOf(RuleValidationException.class)
                .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                        .singleElement()
                        .satisfies(item -> assertThat(item.code()).isEqualTo("SAMPLES_TOO_FEW")));
    }

    private static RegressionSample sample(
            String name, String eventJson, String verdict, String risk, String action) {
        return new RegressionSample(
                name,
                RuleFixtures.json(eventJson),
                List.of(),
                new ExpectedOutcome(verdict, risk, action));
    }
}
