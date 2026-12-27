package com.tcgp.controlplane.rule;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.rule.RuleRegressionService.ExpectedOutcome;
import com.tcgp.controlplane.rule.RuleRegressionService.RegressionSample;
import com.tcgp.controlplane.rule.RuleReleaseService.PublishRequest;
import com.tcgp.controlplane.rule.RuleReleaseService.RuleRelease;
import com.tcgp.controlplane.security.TenantContext;
import java.util.List;
import java.util.Optional;
import java.util.Set;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.node.ObjectNode;

/**
 * G2-01 / FR-DET-01 / FR-POL-03：规则发布校验通过生产名单目录语义（仅区域名单元数据、
 * 不依赖控制面内存条目）解析 in_list 引用：启用名单可通过校验并发布，缺失/停用名单被拒绝。
 */
class RulePublishListValidationTest {

    private static final TenantContext CONTEXT = RuleFixtures.context(RuleFixtures.TENANT_A);

    @Test
    void publishesRuleReferencingActiveMetadataOnlyList() {
        RuleReleaseService service = service(metadataCatalog("WL-SERVER", true));
        RuleRelease release = service.publish(
                CONTEXT, new PublishRequest(inListRule("R-LIST-001"), null, samples()), null);

        assertThat(release.ruleId()).isEqualTo("R-LIST-001");
        assertThat(release.status()).isEqualTo(RuleReleaseStatus.DISTRIBUTING);
        assertThat(release.dsl().path("when").path("in_list").path("list").asText())
                .isEqualTo("WL-SERVER");
    }

    @Test
    void rejectsRuleReferencingMissingOrDisabledList() {
        JsonNode rule = inListRule("R-LIST-002");

        assertThatThrownBy(() -> service(metadataCatalog("WL-OTHER", true))
                        .publish(CONTEXT, new PublishRequest(rule, null, samples()), null))
                .isInstanceOf(RuleValidationException.class)
                .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                        .anyMatch(item -> item.code().equals("LIST_NOT_FOUND")));

        assertThatThrownBy(() -> service(metadataCatalog("WL-SERVER", false))
                        .publish(CONTEXT, new PublishRequest(rule, null, samples()), null))
                .isInstanceOf(RuleValidationException.class)
                .satisfies(error -> assertThat(((RuleValidationException) error).errors())
                        .anyMatch(item -> item.code().equals("LIST_DISABLED")));
    }

    private static RuleReleaseService service(RuleListCatalog catalog) {
        RuleDslValidator validator = new RuleDslValidator(catalog);
        RuleCompiler compiler = new RuleCompiler(RuleFixtures.MAPPER, catalog);
        RuleVersionStore versionStore = new RuleVersionStore(
                new InMemoryRuleVersionRepository(), validator, compiler, RuleFixtures.MAPPER);
        RuleRegressionService regressionService = new RuleRegressionService(validator, compiler);
        return new RuleReleaseService(
                versionStore,
                compiler,
                regressionService,
                new InMemoryAuditSink(),
                new InMemoryRuleReleaseRepository(),
                RuleFixtures.MAPPER);
    }

    private static RuleListCatalog metadataCatalog(String listName, boolean enabled) {
        return (context, name) -> listName.equals(name)
                ? Optional.of(new RuleList(name, enabled, Set.of(), false))
                : Optional.empty();
    }

    private static JsonNode inListRule(String ruleId) {
        ObjectNode rule = (ObjectNode) RuleFixtures.ruleWithCondition(
                "{ \"in_list\": { \"list\": \"WL-SERVER\", \"field\": \"device.ip\" } }");
        rule.put("id", ruleId);
        rule.put("name", "区域名单规则 " + ruleId);
        rule.put("risk", "LOW");
        ObjectNode action = (ObjectNode) rule.get("action");
        action.put("type", "ALLOW");
        action.put("requireApproval", false);
        return rule;
    }

    private static List<RegressionSample> samples() {
        JsonNode event = RuleFixtures.json("{ \"device\": { \"ip\": \"192.0.2.2\" } }");
        JsonNode empty = RuleFixtures.json("{ \"device\": {} }");
        JsonNode unrelated = RuleFixtures.json("{ \"event\": { \"type\": \"other\" } }");
        return List.of(
                sample("metadata-only", event, "UNKNOWN"),
                sample("missing-field", empty, "UNKNOWN"),
                sample("unrelated", unrelated, "UNKNOWN"));
    }

    private static RegressionSample sample(String name, JsonNode event, String verdict) {
        return new RegressionSample(
                name, event, List.of(), new ExpectedOutcome(verdict, "LOW", "NONE"));
    }
}
