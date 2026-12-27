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
        catalog.register(RuleFixtures.TENANT_A, "WL-TRUSTED", true, Set.of("192.0.2.1", "192.0.2.2"));
        CompiledRule compiled = compile(RuleFixtures.ruleWithCondition(
                "{ \"in_list\": { \"list\": \"WL-TRUSTED\", \"field\": \"device.ip\" } }"));

        assertThat(compiled.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("{ \"device\": { \"ip\": \"192.0.2.2\" } }"))))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(compiled.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("{ \"device\": { \"ip\": \"192.0.2.9\" } }"))))
                .isEqualTo(PredicateVerdict.NO_MATCH);
    }

    @Test
    void evaluatesCidrAndMacOui() {
        CompiledRule cidr = compile(RuleFixtures.ruleWithCondition(
                "{ \"field\": \"device.ip\", \"op\": \"cidr\", \"value\": \"192.0.2.0/25\" }"));
        CompiledRule oui = compile(RuleFixtures.ruleWithCondition(
                "{ \"field\": \"device.mac\", \"op\": \"matches\", \"value\": \"^00:00:5E:00:53:0.*\" }"));

        assertThat(cidr.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("{ \"device\": { \"ip\": \"192.0.2.3\" } }"))))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(cidr.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("{ \"device\": { \"ip\": \"192.0.2.129\" } }"))))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(oui.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("{ \"device\": { \"mac\": \"00:00:5E:00:53:01\" } }"))))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(oui.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("{ \"device\": { \"mac\": \"00:00:5E:00:53:10\" } }"))))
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
                new InMemoryRuleVersionRepository(), new RuleDslValidator(catalog), compiler, RuleFixtures.MAPPER);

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

    @Test
    void evaluatesMetadataOnlyRegionListAsUnknownWithoutPlaintextEntries() {
        RuleListCatalog metadataOnly = (ctx, name) -> "WL-SERVER".equals(name)
                ? java.util.Optional.of(new RuleList(name, true, Set.of(), false))
                : java.util.Optional.empty();
        RuleCompiler regionCompiler = new RuleCompiler(RuleFixtures.MAPPER, metadataOnly);

        CompiledRule compiled = regionCompiler.compile(context, RuleFixtures.ruleWithCondition(
                "{ \"in_list\": { \"list\": \"WL-SERVER\", \"field\": \"device.ip\" } }"));

        assertThat(compiled.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("{ \"device\": { \"ip\": \"192.0.2.2\" } }"))))
                .isEqualTo(PredicateVerdict.UNKNOWN);
    }

    @Test
    void evaluatesAnyWithMatchNoMatchAndUnknownOperands() {
        String condition = """
                { "any": [
                  { "field": "device.type", "op": "eq", "value": "storage" },
                  { "field": "event.type", "op": "eq", "value": "usb.insert" }
                ] }
                """;

        assertThat(evaluate(condition,
                "{ \"device\": { \"type\": \"storage\" }, \"event\": { \"type\": \"other\" } }"))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluate(condition,
                "{ \"device\": { \"type\": \"printer\" }, \"event\": { \"type\": \"usb.insert\" } }"))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluate(condition,
                "{ \"device\": {}, \"event\": { \"type\": \"usb.insert\" } }"))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluate(condition,
                "{ \"device\": {}, \"event\": { \"type\": \"other\" } }"))
                .isEqualTo(PredicateVerdict.UNKNOWN);
        assertThat(evaluate(condition,
                "{ \"device\": { \"type\": \"printer\" }, \"event\": { \"type\": \"other\" } }"))
                .isEqualTo(PredicateVerdict.NO_MATCH);
    }

    @Test
    void negationPreservesUnknownAndAllRejectsAfterUnknownOperand() {
        String negated = """
                { "not": { "field": "device.type", "op": "eq", "value": "storage" } }
                """;

        assertThat(evaluate(negated, "{ \"device\": { \"type\": \"storage\" } }"))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluate(negated, "{ \"device\": { \"type\": \"printer\" } }"))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluate(negated, "{ \"device\": {} }"))
                .isEqualTo(PredicateVerdict.UNKNOWN);
        assertThat(compile(RuleFixtures.baseRule()).predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("{ \"device\": { \"type\": \"storage\" }, \"event\": { \"type\": \"other\" } }"))))
                .isEqualTo(PredicateVerdict.NO_MATCH);
    }

    @Test
    void evaluatesMembershipAndMissingValuesWithoutCoercingThem() {
        String in = """
                { "field": "device.type", "op": "in", "value": ["storage", "peripheral"] }
                """;

        assertThat(evaluate(in, "{ \"device\": { \"type\": \"storage\" } }"))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluate(in, "{ \"device\": { \"type\": \"printer\" } }"))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluate(in, "{ \"device\": {} }"))
                .isEqualTo(PredicateVerdict.UNKNOWN);

        catalog.register(RuleFixtures.TENANT_A, "WL-TRUSTED", true, Set.of("192.0.2.1"));
        assertThat(evaluate(
                "{ \"in_list\": { \"list\": \"WL-TRUSTED\", \"field\": \"device.ip\" } }",
                "{ \"device\": {} }"))
                .isEqualTo(PredicateVerdict.UNKNOWN);
    }

    @Test
    void existsChecksPresenceRatherThanContainerOrTextEmptiness() {
        String exists = "{ \"field\": \"device.hostname\", \"op\": \"exists\", \"value\": true }";

        assertThat(evaluate(exists, "{ \"device\": { \"hostname\": \"host-01\" } }"))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluate(exists, "{ \"device\": { \"hostname\": \"\" } }"))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluate(exists, "{ \"device\": { \"hostname\": [] } }"))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluate(exists, "{ \"device\": { \"hostname\": [\"host-01\"] } }"))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluate(exists, "{ \"device\": { \"hostname\": {} } }"))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluate(exists, "{ \"device\": { \"hostname\": { \"name\": \"host-01\" } } }"))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluate(exists, "{ \"device\": { \"hostname\": null } }"))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluate(exists, "{ \"device\": \"not-an-object\" }"))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(compile(RuleFixtures.ruleWithCondition(exists)).predicate()
                .evaluate(RuleExecutionContext.of(null)))
                .isEqualTo(PredicateVerdict.NO_MATCH);
    }

    @Test
    void comparesNumericValuesAcrossInclusiveAndExclusiveBoundaries() {
        assertThat(evaluateNumeric("gt", "11", "10")).isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateNumeric("gt", "10", "10")).isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluateNumeric("ge", "10", "10")).isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateNumeric("ge", "9", "10")).isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluateNumeric("lt", "9", "10")).isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateNumeric("lt", "10", "10")).isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluateNumeric("le", "10", "10")).isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateNumeric("le", "11", "10")).isEqualTo(PredicateVerdict.NO_MATCH);
    }

    @Test
    void scalarEqualityUsesFieldTypesAndReturnsUnknownForInvalidOrderingInput() {
        assertThat(evaluateNumeric("eq", "10.0", "10")).isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateNumeric("ne", "10.0", "10")).isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluateNumeric("ne", "11", "10")).isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateNumeric("eq", "10", "11")).isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluateNumeric("gt", "\"11\"", "10")).isEqualTo(PredicateVerdict.UNKNOWN);
        assertThat(evaluateNumeric("gt", "11", "\"10\"")).isEqualTo(PredicateVerdict.UNKNOWN);
        assertThat(evaluate(
                "{ \"field\": \"event.bytes\", \"op\": \"gt\" }",
                "{ \"event\": { \"bytes\": 11 } }"))
                .isEqualTo(PredicateVerdict.UNKNOWN);
        assertThat(evaluate(
                "{ \"field\": \"device.type\", \"op\": \"gt\", \"value\": \"storage\" }",
                "{ \"device\": { \"type\": \"storage\" } }"))
                .isEqualTo(PredicateVerdict.UNKNOWN);
        assertThat(evaluate(
                "{ \"field\": \"device.type\", \"op\": \"unsupported\", \"value\": \"storage\" }",
                "{ \"device\": { \"type\": \"storage\" } }"))
                .isEqualTo(PredicateVerdict.UNKNOWN);
        assertThat(evaluate(
                "{ \"field\": \"device.authorized\", \"op\": \"eq\", \"value\": true }",
                "{ \"device\": { \"authorized\": \"true\" } }"))
                .isEqualTo(PredicateVerdict.NO_MATCH);
    }

    @Test
    void comparesInstantsAndRejectsMalformedRuntimeValues() {
        String earlier = "\"2026-06-01T09:00:00Z\"";
        String reference = "\"2026-06-01T10:00:00Z\"";

        assertThat(evaluateTimestamp("gt", reference, earlier)).isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateTimestamp("le", earlier, reference)).isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateTimestamp("eq", reference, reference)).isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateTimestamp("eq", reference, earlier)).isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluateTimestamp("gt", "\"not-a-time\"", earlier))
                .isEqualTo(PredicateVerdict.UNKNOWN);
        assertThat(evaluateTimestamp("gt", reference, "\"not-a-time\""))
                .isEqualTo(PredicateVerdict.UNKNOWN);
        assertThat(evaluateTimestamp("gt", "123", earlier)).isEqualTo(PredicateVerdict.UNKNOWN);
        assertThat(evaluateTimestamp("gt", reference, "123")).isEqualTo(PredicateVerdict.UNKNOWN);
        assertThat(evaluateTimestamp("eq", "\"not-a-time\"", reference))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluateTimestamp("eq", "123", reference)).isEqualTo(PredicateVerdict.NO_MATCH);
    }

    @Test
    void timeWindowAggregatesOnlyEligibleHistoryEntries() {
        JsonNode event = RuleFixtures.json(
                "{ \"event\": { \"timestamp\": \"2026-06-01T10:00:00Z\" } }");
        List<JsonNode> mixedHistory = List.of(
                RuleFixtures.json("{ \"event\": { \"timestamp\": \"2026-06-01T09:30:00Z\", \"bytes\": 2 } }"),
                RuleFixtures.json("{ \"event\": { \"timestamp\": \"2026-06-01T09:30:00Z\", \"bytes\": \"100\" } }"),
                RuleFixtures.json("{ \"event\": {} }"));

        assertThat(evaluateWindow("sum", event, mixedHistory)).isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateWindow("sum", event, List.of(
                RuleFixtures.json("{ \"event\": { \"timestamp\": \"2026-06-01T09:30:00Z\", \"bytes\": 0 } }"),
                RuleFixtures.json("{ \"event\": { \"timestamp\": \"2026-06-01T09:30:00Z\", \"bytes\": \"100\" } }"))))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluateWindow("sum", event, List.of(
                RuleFixtures.json("{ \"event\": { \"timestamp\": \"invalid\", \"bytes\": 100 } }"))))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluateWindow("sum", event, List.of(
                RuleFixtures.json("{ \"event\": { \"bytes\": 3 } }"))))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateWindow("sum", event, List.of(
                RuleFixtures.json("{ \"event\": { \"timestamp\": 123, \"bytes\": 3 } }"))))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateWindow("sum", event, List.of(
                RuleFixtures.json("{ \"event\": { \"timestamp\": \"2026-06-01T10:00:01Z\", \"bytes\": 100 } }"))))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluateWindow("sum", event, List.of(
                RuleFixtures.json("{ \"event\": { \"timestamp\": \"2026-06-01T09:00:00Z\", \"bytes\": 1 } }"))))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateWindow("rate", event, mixedHistory)).isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateWindow("avg", event, mixedHistory)).isEqualTo(PredicateVerdict.UNKNOWN);
    }

    @Test
    void timeWindowDistinctAndMissingReferenceUseDeterministicFallbacks() {
        JsonNode event = RuleFixtures.json(
                "{ \"event\": { \"timestamp\": \"2026-06-01T10:00:00Z\" } }");

        assertThat(evaluateWindow("distinct", event, List.of(
                RuleFixtures.json("{ \"event\": { \"dst_ip\": \"192.0.2.1\" } }"))))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateWindow("distinct", event, List.of(
                RuleFixtures.json("{ \"event\": { \"dst_ip\": 123 } }"),
                RuleFixtures.json("{ \"event\": {} }"))))
                .isEqualTo(PredicateVerdict.NO_MATCH);

        JsonNode invalidReference = RuleFixtures.json("{ \"event\": { \"timestamp\": \"invalid\" } }");
        assertThat(evaluateWindow("sum", invalidReference, List.of(
                RuleFixtures.json("{ \"event\": { \"timestamp\": \"2020-01-01T00:00:00Z\", \"bytes\": 4 } }"))))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateWindow("count", invalidReference, List.of())).isEqualTo(PredicateVerdict.NO_MATCH);
    }

    @Test
    void compilesAbsentOptionalFieldsAndRiskApprovalFallback() {
        ObjectNode critical = (ObjectNode) RuleFixtures.baseRule();
        ((ObjectNode) critical.get("window")).remove("effective");
        ((ObjectNode) critical.get("action")).remove("target");
        ((ObjectNode) critical.get("action")).put("requireApproval", "yes");
        critical.put("risk", "CRITICAL");

        CompiledRule criticalRule = compile(critical);

        assertThat(criticalRule.actionTarget()).isNull();
        assertThat(criticalRule.effectiveFrom()).isNull();
        assertThat(criticalRule.effectiveTo()).isNull();
        assertThat(criticalRule.requireApproval()).isTrue();
        assertThat(criticalRule.effectiveAt(Instant.parse("2030-01-01T00:00:00Z"))).isTrue();

        ObjectNode low = (ObjectNode) RuleFixtures.baseRule();
        ((ObjectNode) low.get("window")).putNull("effective");
        ((ObjectNode) low.get("action")).putNull("target");
        ((ObjectNode) low.get("action")).put("requireApproval", false);
        low.put("risk", "LOW");
        CompiledRule lowRule = compile(low);
        assertThat(lowRule.actionTarget()).isNull();
        assertThat(lowRule.requireApproval()).isFalse();
    }

    @Test
    void contentChecksumIgnoresVersionWithoutMutatingSourceRule() {
        JsonNode original = RuleFixtures.baseRule();
        ObjectNode changedVersion = (ObjectNode) RuleFixtures.baseRule();
        changedVersion.put("version", 99);

        assertThat(compiler.contentChecksum(original)).isEqualTo(compiler.contentChecksum(changedVersion));
        assertThat(original.get("version").asInt()).isEqualTo(1);
    }

    @Test
    void compileRejectsInvalidDurationsFieldsAndDisabledLists() {
        ObjectNode invalidCooldown = (ObjectNode) RuleFixtures.baseRule();
        ((ObjectNode) invalidCooldown.get("window")).put("cooldown", "invalid");
        assertThatThrownBy(() -> compile(invalidCooldown))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("cooldown");

        assertThatThrownBy(() -> compile(RuleFixtures.ruleWithCondition(
                "{ \"time_window\": { \"size\": \"invalid\", \"agg\": \"count\" } }")))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("time_window.size");
        assertThatThrownBy(() -> compile(RuleFixtures.ruleWithCondition(
                "{ \"field\": \"device.unknown\", \"op\": \"eq\", \"value\": \"x\" }")))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("字段未注册");

        catalog.register(RuleFixtures.TENANT_A, "WL-DISABLED", false, Set.of("192.0.2.1"));
        assertThatThrownBy(() -> compile(RuleFixtures.ruleWithCondition(
                "{ \"in_list\": { \"list\": \"WL-DISABLED\", \"field\": \"device.ip\" } }")))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("未启用");
    }

    @Test
    void durationParserAcceptsOnlyPositiveBoundedLongAmountsAndKnownUnits() {
        assertThat(RuleDurations.parse(null)).isEmpty();
        assertThat(RuleDurations.parse("1")).isEmpty();
        assertThat(RuleDurations.parse("0m")).isEmpty();
        assertThat(RuleDurations.parse("01m")).isEmpty();
        assertThat(RuleDurations.parse("999999999999999999999s")).isEmpty();
        assertThat(RuleDurations.parse("1w")).isEmpty();
        assertThat(RuleDurations.parse("1s")).contains(Duration.ofSeconds(1));
        assertThat(RuleDurations.parse("2m")).contains(Duration.ofMinutes(2));
        assertThat(RuleDurations.parse("3h")).contains(Duration.ofHours(3));
        assertThat(RuleDurations.parse("4d")).contains(Duration.ofDays(4));
    }

    @Test
    void cidrParserRejectsHostnamesMalformedPrefixesAndAddressFamilyMismatch() {
        assertThat(RuleCidr.isLiteral(null)).isFalse();
        assertThat(RuleCidr.isLiteral("localhost")).isFalse();
        assertThat(RuleCidr.isLiteral("192.0.2.256")).isFalse();
        assertThat(RuleCidr.isLiteral("192.0.2")).isFalse();
        assertThat(RuleCidr.isLiteral("192.0.2.1")).isTrue();
        assertThat(RuleCidr.isLiteral("2001:db8::1")).isTrue();
        assertThat(RuleCidr.isLiteral("2001:db8::gg")).isFalse();

        assertThat(RuleCidr.isValid(null)).isFalse();
        assertThat(RuleCidr.isValid("192.0.2.0")).isFalse();
        assertThat(RuleCidr.isValid("/24")).isFalse();
        assertThat(RuleCidr.isValid("192.0.2.0/")).isFalse();
        assertThat(RuleCidr.isValid("192.0.2.0/24/1")).isFalse();
        assertThat(RuleCidr.isValid("localhost/24")).isFalse();
        assertThat(RuleCidr.isValid("192.0.2.0/abc")).isFalse();
        assertThat(RuleCidr.isValid("192.0.2.0/-1")).isFalse();
        assertThat(RuleCidr.isValid("192.0.2.0/33")).isFalse();
        assertThat(RuleCidr.isValid("2001:db8::/129")).isFalse();
        assertThat(RuleCidr.isValid("192.0.2.0/24")).isTrue();
        assertThat(RuleCidr.isValid("2001:db8::/32")).isTrue();

        assertThat(RuleCidr.contains(null, "192.0.2.0/24")).isFalse();
        assertThat(RuleCidr.contains("192.0.2.1", null)).isFalse();
        assertThat(RuleCidr.contains("2001:db8::1", "192.0.2.0/24")).isFalse();
        assertThat(RuleCidr.contains("192.0.3.1", "192.0.2.0/24")).isFalse();
        assertThat(RuleCidr.contains("203.0.113.9", "0.0.0.0/0")).isTrue();
        assertThat(RuleCidr.contains("192.0.2.129", "192.0.2.128/25")).isTrue();
        assertThat(RuleCidr.contains("192.0.2.127", "192.0.2.128/25")).isFalse();
        assertThat(RuleCidr.contains("2001:db8:1::1", "2001:db8::/32")).isTrue();
    }

    @Test
    void evaluatesFrDet03FunctionAliasesAndRelativeTime() {
        String event = "{ \"device\": { \"ip\": \"10.20.30.40\", \"mac\": \"00:00:5E:00:53:01\" },"
                + " \"event\": { \"timestamp\": \"2026-06-01T10:00:00Z\" } }";

        assertThat(evaluate(
                        "{ \"field\": \"device.ip\", \"op\": \"ip_in_range\", \"value\": \"10.20.30.0/24\" }",
                        event))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluate(
                        "{ \"field\": \"device.ip\", \"op\": \"ip_in_range\", \"value\": \"198.51.100.0/24\" }",
                        event))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluate(
                        "{ \"field\": \"device.mac\", \"op\": \"mac_oui\", \"value\": \"00:00:5E\" }",
                        event))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluate(
                        "{ \"field\": \"device.mac\", \"op\": \"mac_oui\", \"value\": \"00:1a:2b\" }",
                        event))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluateTimestamp("eq", "\"2026-06-01T10:00:00Z\"", "{ \"fn\": \"now\" }"))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateTimestamp("ge", "\"2026-06-01T10:00:00Z\"", "{ \"fn\": \"ago\", \"duration\": \"1h\" }"))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateTimestamp("lt", "\"2026-06-01T10:00:00Z\"", "{ \"fn\": \"ago\", \"duration\": \"1h\" }"))
                .isEqualTo(PredicateVerdict.NO_MATCH);
        assertThat(evaluateTimestamp("ge", "\"2026-06-01T10:00:00Z\"", "{ \"fn\": \"today\" }"))
                .isEqualTo(PredicateVerdict.MATCH);
        assertThat(evaluateTimestamp(
                        "ge", "\"2026-06-01T10:00:00Z\"", "{ \"fn\": \"today\", \"timezone\": \"Asia/Shanghai\" }"))
                .isEqualTo(PredicateVerdict.MATCH);
    }

    @Test
    void rejectsInvalidFrDet03ExpressionsAtCompileTime() {
        for (String condition : List.of(
                "{ \"field\": \"event.timestamp\", \"op\": \"ge\", \"value\": { \"fn\": \"yesterday\" } }",
                "{ \"field\": \"event.timestamp\", \"op\": \"ge\", \"value\": { \"fn\": \"now\", \"timezone\": \"UTC\" } }",
                "{ \"field\": \"event.timestamp\", \"op\": \"ge\", \"value\": { \"fn\": \"today\", \"duration\": \"1h\" } }",
                "{ \"field\": \"event.timestamp\", \"op\": \"ge\", \"value\": { \"fn\": \"ago\" } }",
                "{ \"field\": \"event.timestamp\", \"op\": \"ge\", \"value\": { \"fn\": \"today\", \"timezone\": \"Mars/Olympus\" } }",
                "{ \"field\": \"device.mac\", \"op\": \"mac_oui\", \"value\": \"zz:zz:zz\" }")) {
            assertThatThrownBy(() -> compile(RuleFixtures.ruleWithCondition(condition)))
                    .isInstanceOfAny(IllegalStateException.class, IllegalArgumentException.class);
        }
    }

    private PredicateVerdict evaluate(String condition, String event) {
        return compile(RuleFixtures.ruleWithCondition(condition)).predicate()
                .evaluate(RuleExecutionContext.of(RuleFixtures.json(event)));
    }

    private PredicateVerdict evaluateNumeric(String operator, String actual, String expected) {
        return evaluate(
                "{ \"field\": \"event.bytes\", \"op\": \"" + operator + "\", \"value\": " + expected + " }",
                "{ \"event\": { \"bytes\": " + actual + " } }");
    }

    private PredicateVerdict evaluateTimestamp(String operator, String actual, String expected) {
        return evaluate(
                "{ \"field\": \"event.timestamp\", \"op\": \"" + operator + "\", \"value\": " + expected + " }",
                "{ \"event\": { \"timestamp\": " + actual + " } }");
    }

    private PredicateVerdict evaluateWindow(String aggregation, JsonNode event, List<JsonNode> history) {
        return compile(RuleFixtures.ruleWithCondition(
                        "{ \"time_window\": { \"size\": \"1h\", \"agg\": \"" + aggregation + "\" } }"))
                .predicate().evaluate(new RuleExecutionContext(event, history));
    }

    private CompiledRule compile(JsonNode rule) {
        return compiler.compile(context, rule);
    }
}
