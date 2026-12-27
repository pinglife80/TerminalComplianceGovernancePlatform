package com.tcgp.controlplane.rule;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.tcgp.controlplane.bff.BffUpstreamException;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.TenantContext;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpStatus;
import tools.jackson.databind.JsonNode;

/**
 * G2-01 / FR-DET-01 / FR-POL-03：控制面生产名单目录从区域数据面真实名单存储读取元数据，
 * 精确名称匹配、状态与生效窗口判断、分页与依赖故障传播；不读取也不依赖 L3 明文条目。
 */
class DataPlaneRuleListCatalogTest {

    private static final TenantContext CONTEXT = RuleFixtures.context(RuleFixtures.TENANT_A);
    private static final String PAST = "2020-01-01T00:00:00Z";
    private static final String FUTURE = "2099-01-01T00:00:00Z";

    @Test
    void resolvesActiveListByNameFromRegionStoreWithoutEntries() {
        StubDataPlaneClient client = new StubDataPlaneClient(
                page(List.of(item("WL-SERVER", "ACTIVE", PAST, FUTURE, null)), 1));
        RuleListCatalog catalog = new DataPlaneRuleListCatalog(client);

        RuleList list = catalog.find(CONTEXT, "WL-SERVER").orElseThrow();

        assertThat(list.name()).isEqualTo("WL-SERVER");
        assertThat(list.enabled()).isTrue();
        assertThat(list.entries()).isEmpty();
        assertThat(list.entriesResolved()).isFalse();
        assertThat(client.calls).singleElement().satisfies(call -> {
            assertThat(call.context()).isSameAs(CONTEXT);
            assertThat(call.tenantId()).isEqualTo(RuleFixtures.TENANT_A);
            assertThat(call.regionId()).isEqualTo(RuleFixtures.REGION_A);
            assertThat(call.state()).isNull();
            assertThat(call.name()).isEqualTo("WL-SERVER");
        });
    }

    @Test
    void matchesExactNameAndIgnoresFuzzyResults() {
        RuleListCatalog catalog = new DataPlaneRuleListCatalog(new StubDataPlaneClient(
                page(List.of(
                        item("WL-SERVER-2", "ACTIVE", null, null, null),
                        item("WL-SERVER", "ACTIVE", null, null, null)), 2)));

        assertThat(catalog.find(CONTEXT, "WL-SERVER")).isPresent();
        assertThat(new DataPlaneRuleListCatalog(new StubDataPlaneClient(
                page(List.of(item("WL-SERVER-2", "ACTIVE", null, null, null)), 1)))
                .find(CONTEXT, "WL-SERVER")).isEmpty();
    }

    @Test
    void treatsDisabledExpiredOrOutOfWindowListsAsNotEnabled() {
        assertThat(enabledOf(item("WL", "DISABLED", PAST, FUTURE, null))).isFalse();
        assertThat(enabledOf(item("WL", "EXPIRED", PAST, FUTURE, null))).isFalse();
        assertThat(enabledOf(item("WL", "ACTIVE", FUTURE, null, null))).isFalse();
        assertThat(enabledOf(item("WL", "ACTIVE", null, PAST, null))).isFalse();
        assertThat(enabledOf(item("WL", "ACTIVE", PAST, null, PAST))).isFalse();
        assertThat(enabledOf(item("WL", "ACTIVE", PAST, FUTURE, FUTURE))).isTrue();
    }

    @Test
    void followsAdditionalPagesWhenExactNameIsNotOnFirstPage() {
        StubDataPlaneClient client = new StubDataPlaneClient();
        client.pages.put(1, page(List.of(item("WL-OTHER", "ACTIVE", null, null, null)), 201));
        client.pages.put(2, page(List.of(item("WL-SERVER", "ACTIVE", null, null, null)), 201));
        RuleListCatalog catalog = new DataPlaneRuleListCatalog(client);

        assertThat(catalog.find(CONTEXT, "WL-SERVER")).isPresent();
        assertThat(client.calls).hasSize(2);
        assertThat(client.calls.get(1).page()).isEqualTo(2);
    }

    @Test
    void returnsEmptyForMissingContextOrBlankName() {
        StubDataPlaneClient client = new StubDataPlaneClient(page(List.of(), 0));
        RuleListCatalog catalog = new DataPlaneRuleListCatalog(client);

        assertThat(catalog.find(null, "WL-SERVER")).isEmpty();
        assertThat(catalog.find(CONTEXT, " ")).isEmpty();
        assertThat(client.calls).isEmpty();
    }

    @Test
    void propagatesUpstreamFailureInsteadOfReportingMissingList() {
        RuleListCatalog catalog = new DataPlaneRuleListCatalog(new StubDataPlaneClient(
                new BffUpstreamException(HttpStatus.SERVICE_UNAVAILABLE, "DEP_503", "区域数据面不可用")));

        assertThatThrownBy(() -> catalog.find(CONTEXT, "WL-SERVER"))
                .isInstanceOf(BffUpstreamException.class);
    }

    @Test
    void validationAndCompileUseRegionListMetadataWithoutPlaintextEntries() {
        JsonNode rule = RuleFixtures.ruleWithCondition(
                "{ \"in_list\": { \"list\": \"WL-SERVER\", \"field\": \"device.ip\" } }");

        RuleListCatalog active = new DataPlaneRuleListCatalog(new StubDataPlaneClient(
                page(List.of(item("WL-SERVER", "ACTIVE", PAST, FUTURE, null)), 1)));
        assertThat(new RuleDslValidator(active).validate(CONTEXT, rule)).isEmpty();
        CompiledRule compiled = new RuleCompiler(RuleFixtures.MAPPER, active).compile(CONTEXT, rule);
        assertThat(compiled.predicate().evaluate(RuleExecutionContext.of(
                RuleFixtures.json("{ \"device\": { \"ip\": \"192.0.2.2\" } }"))))
                .isEqualTo(PredicateVerdict.UNKNOWN);

        RuleListCatalog missing = new DataPlaneRuleListCatalog(
                new StubDataPlaneClient(page(List.of(), 0)));
        assertThat(new RuleDslValidator(missing).validate(CONTEXT, rule))
                .singleElement()
                .satisfies(error -> assertThat(error.code()).isEqualTo("LIST_NOT_FOUND"));

        RuleListCatalog disabled = new DataPlaneRuleListCatalog(new StubDataPlaneClient(
                page(List.of(item("WL-SERVER", "DISABLED", PAST, FUTURE, null)), 1)));
        assertThat(new RuleDslValidator(disabled).validate(CONTEXT, rule))
                .singleElement()
                .satisfies(error -> assertThat(error.code()).isEqualTo("LIST_DISABLED"));
    }

    private static boolean enabledOf(Map<String, Object> item) {
        RuleListCatalog catalog = new DataPlaneRuleListCatalog(
                new StubDataPlaneClient(page(List.of(item), 1)));
        return catalog.find(CONTEXT, "WL").orElseThrow().enabled();
    }

    private static Map<String, Object> page(List<Map<String, Object>> items, int total) {
        Map<String, Object> response = new LinkedHashMap<>();
        response.put("items", items);
        response.put("page", 1);
        response.put("pageSize", 200);
        response.put("total", total);
        return response;
    }

    private static Map<String, Object> item(
            String name, String state, String effectiveFrom, String effectiveUntil, String expireAt) {
        Map<String, Object> item = new LinkedHashMap<>();
        item.put("listId", "list-" + name);
        item.put("name", name);
        item.put("state", state);
        if (effectiveFrom != null) {
            item.put("effectiveFrom", effectiveFrom);
        }
        if (effectiveUntil != null) {
            item.put("effectiveUntil", effectiveUntil);
        }
        if (expireAt != null) {
            item.put("expireAt", expireAt);
        }
        return item;
    }

    private static final class StubDataPlaneClient extends DataPlaneClient {
        private final Map<Integer, Map<String, Object>> pages = new LinkedHashMap<>();
        private final RuntimeException failure;
        private final List<Call> calls = new ArrayList<>();

        StubDataPlaneClient() {
            this(Map.of(), null);
        }

        StubDataPlaneClient(Map<String, Object> response) {
            this(Map.of(1, response), null);
        }

        StubDataPlaneClient(RuntimeException failure) {
            this(Map.of(), failure);
        }

        private StubDataPlaneClient(
                Map<Integer, Map<String, Object>> pages, RuntimeException failure) {
            super("http://localhost:18081");
            this.pages.putAll(pages);
            this.failure = failure;
        }

        @Override
        public Map<String, Object> listLists(
                TenantContext context,
                UUID tenantId,
                UUID regionId,
                int page,
                int pageSize,
                String state,
                String name) {
            calls.add(new Call(context, tenantId, regionId, page, pageSize, state, name));
            if (failure != null) {
                throw failure;
            }
            return pages.getOrDefault(
                    page, Map.of("items", List.of(), "page", page, "pageSize", pageSize, "total", 0));
        }

        private record Call(
                TenantContext context,
                UUID tenantId,
                UUID regionId,
                int page,
                int pageSize,
                String state,
                String name) {
        }
    }
}
