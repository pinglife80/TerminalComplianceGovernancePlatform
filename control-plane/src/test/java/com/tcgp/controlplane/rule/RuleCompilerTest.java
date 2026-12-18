package com.tcgp.controlplane.rule;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.security.TenantContext;
import java.time.Duration;
import java.time.Instant;
import java.util.List;
import java.util.Set;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.node.ObjectNode;

class RuleCompilerTest {

    private InMemoryRuleListCatalog catalog;
    private RuleCompiler compiler;
    private TenantContext context;

    @BeforeEach
    void setUp() {
        catalog = new InMemoryRuleListCatalog();
        compiler = new RuleCompiler(RuleFixtures.MAPPER, catalog);
        context = RuleFixtures.context(RuleFixtures.TENANT_A);
    }

    @Test
    void compilesBuiltInSampleShape() {
        CompiledRule compiled = compile(RuleFixtures.baseRule());

        assertThat(compiled.ruleId()).isEqualTo("R-USB-001");
        assertThat(compiled.version()).isEqualTo(1);
        assertThat(compiled.risk()).isEqualTo("HIGH");
        assertThat(compiled.actionType()).isEqualTo("BLOCK");
        assertThat(compiled.actionTarget()).isEqualTo("device");
        assertThat(compiled.requireApproval()).isTrue();
        assertThat(compiled.cooldown()).isEqualTo(Duration.ofMinutes(10));
        assertThat(compiled.checksum()).hasSize(64);
        assertThat(compiled.effectiveAt(Instant.parse("2026-06-01T00:00:00Z"))).isTrue();
        assertThat(compiled.effectiveAt(Instant.parse("2028-01-01T00:00:00Z"))).isFalse();
    }

    @Test
    void checksumIgnoresPropertyOrder() {
        String reordered = """
                {
                  "window": { "cooldown": "10m", "effective": { "to": "2027-12-31T23:59:59Z", "from": "2026-01-01T00:00:00Z" } },
                  "action": { "requireApproval": true, "target": "device", "type": "BLOCK" },
                  "risk": "HIGH",
                  "when": { "all": [
                    { "field": "device.type", "op": "eq", "value": "storage" },
                    { "value": false, "op": "eq", "field": "device.authorized" },
                    { "field": "event.type", "op": "eq", "value": "usb.insert" }
                  ] },
                  "scope": { "deviceGroup": "office", "region": "*", "tenant": "*" },
                  "dslVersion": 1,
                  "version": 1,
                  "name": "未授权 USB 存储设备接入",
                  "id": "R-USB-001"
                }
                """;

        assertThat(compile(RuleFixtures.json(reordered)).checksum())
                .isEqualTo(compile(RuleFixtures.baseRule()).checksum());
    }

    @Test
    void matchesUsbSampleAndBoundary() {
        CompiledRule compiled = compile(RuleFixtures.baseRule());

        PredicateVerdict matched = compiled.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("""
                        { "device": { "type": "storage", "authorized": false }, "event": { "type": "usb.insert" } }
                        """)));
        PredicateVerdict authorized = compiled.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("""
                        { "device": { "type": "storage", "authorized": true }, "event": { "type": "usb.insert" } }
                        """)));
        PredicateVerdict missing = compiled.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("""
                        { "device": { "type": "storage" }, "event": { "type": "usb.insert" } }
                        """)));

        assertThat(matched).isEqualTo(PredicateVerdict.MATCH);
        assertThat(authorized).isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(missing).isEqualTo(PredicateVerdict.UNKNOWN);
    }

    @Test
    void evaluatesInListAgainstTenantScopedSnapshot() {
        catalog.register(RuleFixtures.TENANT_A, "WL-TRUSTED", true, Set.of("10.0.0.1", "10.0.0.2"));
        CompiledRule compiled = compile(RuleFixtures.ruleWithCondition(
                "{ \"in_list\": { \"list\": \"WL-TRUSTED\", \"field\": \"device.ip\" } }"));

        assertThat(compiled.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("{ \"device\": { \"ip\": \"10.0.0.2\" } }"))))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(compiled.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("{ \"device\": { \"ip\": \"10.0.0.9\" } }"))))
                .isEqualTo(PredicateVerdict.NO_MATCH);
    }

    @Test
    void evaluatesCidrAndMacOui() {
        CompiledRule cidr = compile(RuleFixtures.ruleWithCondition(
                "{ \"field\": \"device.ip\", \"op\": \"cidr\", \"value\": \"10.0.0.0/8\" }"));
        CompiledRule oui = compile(RuleFixtures.ruleWithCondition(
                "{ \"field\": \"device.mac\", \"op\": \"matches\", \"value\": \"^AA:BB:CC:.*\" }"));

        assertThat(cidr.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("{ \"device\": { \"ip\": \"10.1.2.3\" } }"))))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(cidr.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("{ \"device\": { \"ip\": \"11.0.0.1\" } }"))))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(oui.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("{ \"device\": { \"mac\": \"AA:BB:CC:01:02:03\" } }"))))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(oui.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("{ \"device\": { \"mac\": \"DD:EE:FF:01:02:03\" } }"))))
                .isEqualTo(PredicateVerdict.NO_MATCH);
    }

    @Test
    void evaluatesTimeWindowOverHistory() {
        CompiledRule compiled = compile(RuleFixtures.ruleWithCondition(
                "{ \"time_window\": { \"size\": \"1h\", \"agg\": \"count\" } }"));
        JsonNode event = RuleFixtures.json(
                "{ \"event\": { \"timestamp\": \"2026-06-01T10:00:00Z\" } }");

        assertThat(compiled.predicate().evaluate(new RuleExecutionContext(event, List.of())))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(compiled.predicate().evaluate(new RuleExecutionContext(event, List.of(
                RuleFixtures.json("{ \"event\": { \"timestamp\": \"2026-06-01T09:30:00Z\" } }")))))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(compiled.predicate().evaluate(new RuleExecutionContext(event, List.of(
                RuleFixtures.json("{ \"event\": { \"timestamp\": \"2026-06-01T08:00:00Z\" } }")))))
                .isEqualTo(PredicateVerdict.NO_MATCH);
    }

    @Test
    void defaultApprovalFollowsRisk() {
        ObjectNode high = (ObjectNode) RuleFixtures.baseRule();
        ((ObjectNode) high.get("action")).remove("requireApproval");
        assertThat(compile(high).requireApproval()).isTrue();

        ObjectNode low = (ObjectNode) RuleFixtures.baseRule();
        low.put("risk", "LOW");
        ((ObjectNode) low.get("action")).remove("requireApproval");
        assertThat(compile(low).requireApproval()).isFalse();
    }

    @Test
    void publishCreatesImmutableNewVersions() {
        RuleVersionStore store = new RuleVersionStore(
                new RuleDslValidator(catalog), compiler, RuleFixtures.MAPPER);

        RuleVersionStore.PublishedRule first = store.publish(context, RuleFixtures.baseRule());
        RuleVersionStore.PublishedRule second = store.publish(context, RuleFixtures.baseRule());

        assertThat(first.version()).isEqualTo(1);
        assertThat(second.version()).isEqualTo(2);
        assertThat(store.history(RuleFixtures.TENANT_A, "R-USB-001")).hasSize(2);
        assertThat(store.history(RuleFixtures.TENANT_A, "R-USB-001").get(0).dsl().get("version").asInt())
                .isEqualTo(1);

        ((ObjectNode) second.dsl()).put("version", 99);
        assertThat(store.latest(RuleFixtures.TENANT_A, "R-USB-001").orElseThrow().version())
                .isEqualTo(2);
    }

    @Test
    void evaluatorIsolatesTimeout() {
        RuleSetEvaluator evaluator = new RuleSetEvaluator();
        CompiledRule slow = new CompiledRule(
                "R-SLOW-001", 1, "c1", "LOW", "ALLOW", null, false, Duration.ofMinutes(1),
                null, null, context1 -> {
                    try {
                        Thread.sleep(1000);
                    } catch (InterruptedException ex) {
                        Thread.currentThread().interrupt();
                    }
                    return PredicateVerdict.MATCH;
                });
        CompiledRule fast = compile(RuleFixtures.baseRule());

        List<RuleSetEvaluator.RuleEvaluation> results = evaluator.evaluate(
                List.of(slow, fast),
                RuleExecutionContext.of(RuleFixtures.json("""
                        { "device": { "type": "storage", "authorized": false }, "event": { "type": "usb.insert" } }
                        """)),
                Duration.ofMillis(100));

        assertThat(results).hasSize(2);
        assertThat(results.get(0).verdict()).isEqualTo(PredicateVerdict.UNKNOWN);
        assertThat(results.get(0).reason()).isEqualTo("RULE_TIMEOUT");
        assertThat(results.get(1).verdict()).isEqualTo(PredicateVerdict.MATCH);
    }

    @Test
    void compileRejectsListMissingFromCatalog() {
        assertThatThrownBy(() -> compile(RuleFixtures.ruleWithCondition(
                "{ \"in_list\": { \"list\": \"WL-TRUSTED\", \"field\": \"device.ip\" } }")))
                .isInstanceOf(IllegalStateException.class);
    }

    private CompiledRule compile(JsonNode rule) {
        return compiler.compile(context.tenantId(), rule);
    }
}
