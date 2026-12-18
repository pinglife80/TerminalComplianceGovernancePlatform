package com.tcgp.controlplane.rule;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.rule.RuleRegressionService.ExpectedOutcome;
import com.tcgp.controlplane.rule.RuleRegressionService.RegressionRequest;
import com.tcgp.controlplane.rule.RuleRegressionService.RegressionSample;
import com.tcgp.controlplane.security.TenantContext;
import java.util.List;
import org.junit.jupiter.api.Test;

class BuiltInRuleSampleTest {

    @Test
    void builtInSampleCompilesAndPassesRegression() {
        InMemoryRuleListCatalog catalog = new InMemoryRuleListCatalog();
        RuleDslValidator validator = new RuleDslValidator(catalog);
        RuleCompiler compiler = new RuleCompiler(RuleFixtures.MAPPER, catalog);
        BuiltInRuleSample sample = new BuiltInRuleSample(validator, compiler, RuleFixtures.MAPPER);
        sample.load();

        assertThat(sample.compiled().ruleId()).isEqualTo("R-USB-001");
        assertThat(sample.compiled().risk()).isEqualTo("HIGH");
        assertThat(sample.compiled().requireApproval()).isTrue();

        TenantContext context = RuleFixtures.context(RuleFixtures.TENANT_A);
        RegressionRequest request = new RegressionRequest(
                sample.dsl(),
                List.of(
                        new RegressionSample("命中", RuleFixtures.json("""
                                { "device": { "type": "storage", "authorized": false }, "event": { "type": "usb.insert" } }
                                """), List.of(), new ExpectedOutcome("FAIL", "HIGH", "BLOCK")),
                        new RegressionSample("不命中", RuleFixtures.json("""
                                { "device": { "type": "storage", "authorized": true }, "event": { "type": "usb.insert" } }
                                """), List.of(), new ExpectedOutcome("PASS", "HIGH", "NONE")),
                        new RegressionSample("边界-字段缺失", RuleFixtures.json("""
                                { "device": { "type": "storage" }, "event": { "type": "usb.insert" } }
                                """), List.of(), new ExpectedOutcome("UNKNOWN", "HIGH", "NONE"))));

        RuleRegressionService.RegressionReport report =
                new RuleRegressionService(validator, compiler).run(context, request);

        assertThat(report.passed()).isEqualTo(3);
        assertThat(report.diffs()).isEmpty();
    }
}
