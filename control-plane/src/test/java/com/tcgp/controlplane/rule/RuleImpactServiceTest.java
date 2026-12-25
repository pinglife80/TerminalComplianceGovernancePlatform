package com.tcgp.controlplane.rule;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.rule.RuleImpactService.ImpactRequest;
import com.tcgp.controlplane.rule.RuleImpactService.ImpactSample;
import com.tcgp.controlplane.security.TenantContext;
import java.util.List;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.JsonNode;

class RuleImpactServiceTest {

    private RuleImpactService service;
    private TenantContext context;

    @BeforeEach
    void setUp() {
        InMemoryRuleListCatalog catalog = new InMemoryRuleListCatalog();
        RuleDslValidator validator = new RuleDslValidator(catalog);
        service = new RuleImpactService(validator, new RuleCompiler(RuleFixtures.MAPPER, catalog));
        context = RuleFixtures.context(RuleFixtures.TENANT_A);
    }

    @Test
    void impactEstimatesDistinctDevicesAndScalesByTotalDevices() {
        ImpactRequest request = new ImpactRequest(
                RuleFixtures.baseRule(),
                List.of(
                        sample("dev-1", """
                                { "device": { "type": "storage", "authorized": false }, "event": { "type": "usb.insert" } }
                                """),
                        sample("dev-1", """
                                { "device": { "type": "storage", "authorized": true }, "event": { "type": "usb.insert" } }
                                """),
                        sample("dev-2", """
                                { "device": { "type": "printer", "authorized": true }, "event": { "type": "usb.insert" } }
                                """),
                        sample("dev-3", """
                                { "device": { "type": "storage", "authorized": false }, "event": { "type": "usb.insert" } }
                                """)),
                300L);

        RuleImpactService.ImpactReport report = service.evaluate(context, request);

        assertThat(report.ruleId()).isEqualTo("R-USB-001");
        assertThat(report.ruleVersion()).isEqualTo(1);
        assertThat(report.engineVersion()).isEqualTo("1.0.0");
        assertThat(report.sampleSize()).isEqualTo(4);
        assertThat(report.sampledDevices()).isEqualTo(3);
        assertThat(report.matchedSamples()).isEqualTo(2);
        assertThat(report.matchedDevices()).isEqualTo(2);
        assertThat(report.hitRate()).isEqualTo(0.6667);
        assertThat(report.estimatedDeviceCount()).isEqualTo(200);
        assertThat(report.totalDevices()).isEqualTo(300);
        assertThat(report.evaluatedAt()).isNotNull();

        RuleImpactService.ImpactReport unscaled =
                service.evaluate(context, new ImpactRequest(
                        RuleFixtures.baseRule(), request.samples(), null));
        assertThat(unscaled.estimatedDeviceCount()).isEqualTo(2);
        assertThat(unscaled.totalDevices()).isNull();
    }

    @Test
    void impactReplaysHistoryForTimeWindow() {
        JsonNode rule = RuleFixtures.ruleWithCondition(
                "{ \"time_window\": { \"size\": \"1h\", \"agg\": \"count\" } }");
        JsonNode event = RuleFixtures.json("""
                { "device": { "id": "dev-1" }, "event": { "timestamp": "2026-06-01T10:00:00Z" } }
                """);
        ImpactRequest request = new ImpactRequest(
                rule,
                List.of(
                        new ImpactSample("dev-1", event, List.of(RuleFixtures.json("""
                                { "event": { "timestamp": "2026-06-01T09:30:00Z" } }
                                """))),
                        new ImpactSample("dev-2", event, List.of())),
                10L);

        RuleImpactService.ImpactReport report = service.evaluate(context, request);

        assertThat(report.matchedSamples()).isEqualTo(1);
        assertThat(report.matchedDevices()).isEqualTo(1);
        assertThat(report.estimatedDeviceCount()).isEqualTo(5);
    }

    @Test
    void impactValidatesRuleSamplesAndTotalDevices() {
        assertThatThrownBy(() -> service.evaluate(context,
                new ImpactRequest(RuleFixtures.baseRule(), List.of(), null)))
                .isInstanceOf(RuleValidationException.class)
                .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                        .anySatisfy(item -> assertThat(item.code()).isEqualTo("SAMPLES_REQUIRED")));

        assertThatThrownBy(() -> service.evaluate(context,
                new ImpactRequest(RuleFixtures.baseRule(),
                        List.of(new ImpactSample(" ", RuleFixtures.json(
                                "{ \"device\": { \"type\": \"storage\" } }"), null)),
                        null)))
                .isInstanceOf(RuleValidationException.class)
                .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                        .anySatisfy(item -> assertThat(item.code()).isEqualTo("DEVICE_ID_REQUIRED")));

        assertThatThrownBy(() -> service.evaluate(context,
                new ImpactRequest(RuleFixtures.baseRule(),
                        List.of(
                                sample("dev-1", "{ \"device\": { \"type\": \"storage\" } }"),
                                sample("dev-2", "{ \"device\": { \"type\": \"printer\" } }")),
                        1L)))
                .isInstanceOf(RuleValidationException.class)
                .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                        .anySatisfy(item -> assertThat(item.code()).isEqualTo("TOTAL_DEVICES_INVALID")));

        assertThatThrownBy(() -> service.evaluate(context,
                new ImpactRequest(RuleFixtures.ruleWithCondition("{ \"field\": \"device.unknown\" }"),
                        List.of(sample("dev-1", "{ \"device\": { \"type\": \"storage\" } }")), null)))
                .isInstanceOf(RuleValidationException.class);
    }

    private static ImpactSample sample(String deviceId, String eventJson) {
        return new ImpactSample(deviceId, RuleFixtures.json(eventJson), List.of());
    }
}
