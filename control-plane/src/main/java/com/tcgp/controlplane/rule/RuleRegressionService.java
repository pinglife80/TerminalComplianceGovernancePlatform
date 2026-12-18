package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.security.TenantContext;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Set;
import org.springframework.stereotype.Service;
import tools.jackson.databind.JsonNode;

/**
 * 样例回归：回放命中、不命中与边界样例，输出 verdict/risk/action 差异。
 */
@Service
public class RuleRegressionService {

    private static final String ENGINE_VERSION = "1.0.0";
    private static final Set<String> VERDICTS = Set.of("PASS", "FAIL", "UNKNOWN");
    private static final Set<String> RISKS = Set.of("LOW", "MEDIUM", "HIGH", "CRITICAL");
    private static final Set<String> ACTIONS = Set.of(
            "NONE", "BLOCK", "ALLOW", "QUARANTINE", "RATE_LIMIT", "PORT_ISOLATE", "VLAN_MOVE");

    private final RuleDslValidator validator;
    private final RuleCompiler compiler;

    public RuleRegressionService(RuleDslValidator validator, RuleCompiler compiler) {
        this.validator = validator;
        this.compiler = compiler;
    }

    public RegressionReport run(TenantContext context, RegressionRequest request) {
        List<RuleValidationError> errors = new ArrayList<>();
        if (request == null || request.rule() == null || !request.rule().isObject()) {
            throw new RuleValidationException(List.of(new RuleValidationError(
                    "$.rule", "RULE_REQUIRED", "必须提供待回归的规则")));
        }
        errors.addAll(validator.validate(context, request.rule()));

        List<RegressionSample> samples = request.samples() == null ? List.of() : request.samples();
        if (samples.size() < 3) {
            errors.add(new RuleValidationError(
                    "$.samples", "SAMPLES_TOO_FEW", "每条规则至少提供命中、不命中、边界 3 组样例"));
        }
        for (int i = 0; i < samples.size(); i++) {
            validateSample(samples.get(i), i, errors);
        }
        if (!errors.isEmpty()) {
            throw new RuleValidationException(errors);
        }

        CompiledRule compiled = compiler.compile(context.tenantId(), request.rule());
        int passed = 0;
        List<RegressionDiff> diffs = new ArrayList<>();
        for (int i = 0; i < samples.size(); i++) {
            RegressionSample sample = samples.get(i);
            String name = sample.name() == null || sample.name().isBlank()
                    ? "sample-" + (i + 1)
                    : sample.name();
            PredicateVerdict verdict = compiled.predicate().evaluate(
                    new RuleExecutionContext(sample.event(), sample.history()));
            String actualVerdict = switch (verdict) {
                case MATCH -> "FAIL";
                case NO_MATCH -> "PASS";
                case UNKNOWN -> "UNKNOWN";
            };
            String actualRisk = compiled.risk();
            String actualAction = "FAIL".equals(actualVerdict) ? compiled.actionType() : "NONE";

            int before = diffs.size();
            addDiff(diffs, name, "verdict", sample.expected().verdict(), actualVerdict);
            addDiff(diffs, name, "risk", sample.expected().risk(), actualRisk);
            addDiff(diffs, name, "action", sample.expected().action(), actualAction);
            if (diffs.size() == before) {
                passed++;
            }
        }

        return new RegressionReport(
                compiled.ruleId(),
                compiled.version(),
                ENGINE_VERSION,
                samples.size(),
                passed,
                samples.size() - passed,
                List.copyOf(diffs));
    }

    private static void validateSample(
            RegressionSample sample, int index, List<RuleValidationError> errors) {
        String base = "$.samples[" + index + "]";
        if (sample == null) {
            errors.add(new RuleValidationError(base, "SAMPLE_INVALID", "样例不能为空"));
            return;
        }
        if (sample.event() == null || !sample.event().isObject()) {
            errors.add(new RuleValidationError(base + ".event", "EVENT_REQUIRED", "样例必须提供事件对象"));
        }
        ExpectedOutcome expected = sample.expected();
        if (expected == null) {
            errors.add(new RuleValidationError(
                    base + ".expected", "EXPECTED_REQUIRED", "样例必须声明期望 verdict/risk/action"));
            return;
        }
        requireEnum(expected.verdict(), VERDICTS, base + ".expected.verdict", errors);
        requireEnum(expected.risk(), RISKS, base + ".expected.risk", errors);
        requireEnum(expected.action(), ACTIONS, base + ".expected.action", errors);
    }

    private static void requireEnum(
            String value, Set<String> allowed, String path, List<RuleValidationError> errors) {
        if (value == null || value.isBlank()) {
            errors.add(new RuleValidationError(path, "EXPECTED_REQUIRED", "期望值不能为空"));
            return;
        }
        if (!allowed.contains(value.trim().toUpperCase(Locale.ROOT))) {
            errors.add(new RuleValidationError(
                    path, "EXPECTED_INVALID", "期望值不在允许范围: " + value));
        }
    }

    private static void addDiff(
            List<RegressionDiff> diffs, String sample, String path, String expected, String actual) {
        String normalized = expected == null ? "" : expected.trim().toUpperCase(Locale.ROOT);
        if (!normalized.equals(actual)) {
            diffs.add(new RegressionDiff(sample, path, normalized, actual));
        }
    }

    public record RegressionRequest(JsonNode rule, List<RegressionSample> samples) {
    }

    public record RegressionSample(
            String name, JsonNode event, List<JsonNode> history, ExpectedOutcome expected) {
    }

    public record ExpectedOutcome(String verdict, String risk, String action) {
    }

    public record RegressionDiff(String sample, String path, String expected, String actual) {
    }

    public record RegressionReport(
            String ruleId,
            int ruleVersion,
            String engineVersion,
            int total,
            int passed,
            int failed,
            List<RegressionDiff> diffs) {
    }
}
