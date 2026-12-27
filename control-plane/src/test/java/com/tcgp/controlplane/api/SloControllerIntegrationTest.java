package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.atLeastOnce;
import static org.mockito.Mockito.doReturn;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.slo.SloAlertPublisher;
import com.tcgp.controlplane.slo.SloCatalog;
import com.tcgp.controlplane.slo.SloExceptions.SloMetricsUnavailableException;
import com.tcgp.controlplane.slo.SloMetricsSource;
import com.tcgp.controlplane.slo.SloModels.SloAlert;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.OptionalDouble;
import java.util.UUID;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.resttestclient.TestRestTemplate;
import org.springframework.boot.resttestclient.autoconfigure.AutoConfigureTestRestTemplate;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.http.HttpEntity;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import org.springframework.test.context.bean.override.mockito.MockitoSpyBean;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

/** M4-04 SLO 看板、错误预算自动冻结与紧急发布放行集成测试（FR-OBS-02、NFR-AVL-01、系统设计 §11.3/§12.4）。 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class SloControllerIntegrationTest {

    private static final ObjectMapper JSON = new ObjectMapper();

    @Autowired
    private TestRestTemplate restTemplate;

    @MockitoSpyBean(name = "auditChainSink")
    private InMemoryAuditSink auditSink;

    @MockitoBean
    private SloMetricsSource metricsSource;

    @MockitoBean
    private SloAlertPublisher alertPublisher;

    @BeforeEach
    void setUp() {
        auditSink.clear();
        when(metricsSource.query(anyString())).thenReturn(OptionalDouble.empty());
        when(alertPublisher.publish(any(), any())).thenReturn(true);
        when(alertPublisher.resolve(any(), anyString(), anyString())).thenReturn(true);
    }

    @Test
    void dashboardReturnsErrorBudgetAndMultiWindowBurnRates() throws Exception {
        UUID tenantId = UUID.randomUUID();
        UUID regionId = UUID.randomUUID();
        stubHealthyAll();
        // 检测时延 30d 达标 98%，错误预算剩余 (0.98-0.95)/(1-0.95)=0.6。
        stubSlo("detection_latency", "30d", 0.98);
        ResponseEntity<String> response = exchange(
                HttpMethod.GET, "/api/v1/slos", null, "VIEWER", tenantId, regionId);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode body = JSON.readTree(response.getBody());
        assertThat(body.get("tenantId").asString()).isEqualTo(tenantId.toString());
        assertThat(body.get("regionId").asString()).isEqualTo(regionId.toString());
        assertThat(body.get("prometheusAvailable").asBoolean()).isTrue();
        assertThat(body.get("overallStatus").asString()).isEqualTo("HEALTHY");
        assertThat(body.get("freeze").get("frozen").asBoolean()).isFalse();
        assertThat(body.get("slos").size()).isEqualTo(SloCatalog.DEFINITIONS.size());

        JsonNode detection = findSlo(body, "detection_latency");
        assertThat(detection.get("available").asBoolean()).isTrue();
        assertThat(detection.get("target").asDouble()).isEqualTo(0.95);
        assertThat(detection.get("sli").asDouble()).isEqualTo(0.98);
        assertThat(detection.get("errorBudgetRemaining").asDouble()).isEqualTo(0.6);
        // 1h 达标 99%，燃烧率 (1-0.99)/(1-0.95)=0.2。
        assertThat(detection.get("burnRates").get("1h").asDouble()).isEqualTo(0.2);
        assertThat(detection.get("burnRates").get("6h").asDouble()).isEqualTo(0.2);
        assertThat(detection.get("status").asString()).isEqualTo("HEALTHY");
        assertThat(detection.get("alerting").asBoolean()).isFalse();

        JsonNode api = findSlo(body, "api_availability");
        assertThat(api.get("target").asDouble()).isEqualTo(0.9995);
        assertThat(api.get("status").asString()).isEqualTo("HEALTHY");

        // 写操作需 ADMIN，OPERATOR/VIEWER 被拒绝并审计。
        ResponseEntity<String> operatorEvaluate = exchange(
                HttpMethod.POST, "/api/v1/slos:evaluate", null, "OPERATOR", tenantId, regionId);
        assertThat(operatorEvaluate.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(operatorEvaluate.getBody()).contains("AUTHZ_403");
    }

    @Test
    void errorBudgetExhaustionFreezesNonEmergencyReleasesWithEmergencyOverrideAndRecovery() throws Exception {
        UUID tenantId = UUID.randomUUID();
        UUID regionId = UUID.randomUUID();
        UUID otherTenant = UUID.randomUUID();
        UUID otherRegion = UUID.randomUUID();
        // 接口可用性 30d 低于 99.95%，错误预算耗尽；其余 SLO 健康。
        stubHealthyAll();
        stubSlo("api_availability", "30d", 0.99);
        ResponseEntity<String> evaluated = exchange(
                HttpMethod.POST, "/api/v1/slos:evaluate", null, "ADMIN", tenantId, regionId);
        assertThat(evaluated.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode result = JSON.readTree(evaluated.getBody());
        assertThat(result.get("prometheusAvailable").asBoolean()).isTrue();
        assertThat(result.get("overallStatus").asString()).isEqualTo("FROZEN");
        assertThat(result.get("freeze").get("frozen").asBoolean()).isTrue();
        assertThat(result.get("freeze").get("source").asString()).isEqualTo("SLO_ERROR_BUDGET");
        assertThat(result.get("freeze").get("triggerSlo").asString()).isEqualTo("api_availability");
        assertThat(result.get("alertsPublished").asInt()).isGreaterThanOrEqualTo(1);
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("slo.freeze.activate");
            assertThat(event.afterState()).contains("frozen=true").contains("source=SLO_ERROR_BUDGET");
            assertThat(event.reason()).contains("triggerSlo=api_availability");
        });
        ArgumentCaptor<SloAlert> captor = ArgumentCaptor.forClass(SloAlert.class);
        verify(alertPublisher, atLeastOnce()).publish(any(), captor.capture());
        assertThat(captor.getAllValues()).anySatisfy(alert -> {
            assertThat(alert.kind()).isEqualTo("SLO_BUDGET_EXHAUSTED");
            assertThat(alert.level()).isEqualTo("CRITICAL");
            assertThat(alert.ruleId()).isEqualTo("SLO:api_availability");
            assertThat(alert.dedupeKey()).isEqualTo("slo:api_availability:budget");
            assertThat(alert.message()).contains("action=ALERT_ONLY");
        });

        // 冻结期间配置发布被 409 RELEASE_FROZEN 拦截并写拒绝审计。
        String configId = createConfig(tenantId, regionId);
        ResponseEntity<String> blockedPublish = exchange(
                HttpMethod.POST, "/api/v1/configs/" + configId + ":publish", null,
                "ADMIN", tenantId, regionId);
        assertThat(blockedPublish.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(blockedPublish.getBody()).contains("RELEASE_FROZEN");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("release.freeze.blocked");
            assertThat(event.decision()).isEqualTo("DENY");
            assertThat(event.resource()).isEqualTo("release:config.publish");
        });

        // 规则发布在冻结期间同样被拦截（闸门早于规则参数校验）。
        ResponseEntity<String> blockedRule = exchange(
                HttpMethod.POST, "/api/v1/rules:release", Map.of(), "ADMIN", tenantId, regionId);
        assertThat(blockedRule.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(blockedRule.getBody()).contains("RELEASE_FROZEN");

        // G2-26：策略创建/更新/绑定/回滚同样受发布冻结闸门约束。
        ResponseEntity<String> blockedPolicy = exchange(
                HttpMethod.POST, "/api/v1/policies",
                Map.of("name", "frozen-policy", "actionType", "BLOCK"),
                "ADMIN", tenantId, regionId);
        assertThat(blockedPolicy.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(blockedPolicy.getBody()).contains("RELEASE_FROZEN");

        // 模型发布同样被拦截。
        String modelName = "slo-freeze-model-" + UUID.randomUUID().toString().substring(0, 6);
        Map<String, Object> modelRegister = new LinkedHashMap<>();
        modelRegister.put("name", modelName);
        modelRegister.put("version", 1);
        modelRegister.put("groupKey", "camera|iot|region-a");
        modelRegister.put("featureVersion", "behavior-v1");
        modelRegister.put("checksum", "a".repeat(64));
        modelRegister.put("signature", "hmac-sha256:" + "b".repeat(64));
        modelRegister.put("owner", "slo-test");
        ResponseEntity<String> registered = exchange(
                HttpMethod.POST, "/api/v1/models", modelRegister, "ADMIN", tenantId, regionId);
        assertThat(registered.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        ResponseEntity<String> blockedModel = exchange(
                HttpMethod.POST, "/api/v1/models/" + modelName + ":publish",
                Map.of("version", 1, "mode", "PRODUCTION"), "ADMIN", tenantId, regionId);
        assertThat(blockedModel.getStatusCode()).isEqualTo(HttpStatus.CONFLICT);
        assertThat(blockedModel.getBody()).contains("RELEASE_FROZEN");

        // 紧急发布：ADMIN + X-Emergency-Release + X-Change-Ticket 放行并写 override 审计。
        ResponseEntity<String> emergencyPublish = exchangeWithHeaders(
                HttpMethod.POST, "/api/v1/configs/" + configId + ":publish", null,
                "ADMIN", tenantId, regionId,
                Map.of("X-Emergency-Release", "true", "X-Change-Ticket", "CHG-SLO-EMERGENCY-1"));
        assertThat(emergencyPublish.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(emergencyPublish.getBody()).get("status").asString()).isEqualTo("PUBLISHED");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("release.freeze.override");
            assertThat(event.decision()).isEqualTo("ALLOW");
            assertThat(event.reason()).contains("changeTicket=CHG-SLO-EMERGENCY-1");
        });

        // 非 ADMIN 即使携带紧急头也不能放行。
        String config2 = createConfig(tenantId, regionId);
        ResponseEntity<String> viewerEmergency = exchangeWithHeaders(
                HttpMethod.POST, "/api/v1/configs/" + config2 + ":publish", null,
                "VIEWER", tenantId, regionId,
                Map.of("X-Emergency-Release", "true", "X-Change-Ticket", "CHG-SLO-EMERGENCY-2"));
        assertThat(viewerEmergency.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        // 手动解除冻结后恢复正常发布；租户 B 不受租户 A 冻结影响。
        ResponseEntity<String> unfreeze = exchange(
                HttpMethod.POST, "/api/v1/release-freeze",
                Map.of("frozen", false, "reason", "确认修复完成", "changeTicket", "CHG-SLO-UNFREEZE-1"),
                "ADMIN", tenantId, regionId);
        assertThat(unfreeze.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(unfreeze.getBody()).get("frozen").asBoolean()).isFalse();
        assertThat(JSON.readTree(unfreeze.getBody()).get("source").asString()).isEqualTo("MANUAL");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("slo.freeze.manual_release");
            assertThat(event.reason()).contains("changeTicket=CHG-SLO-UNFREEZE-1");
        });
        ResponseEntity<String> publishedAfterRelease = exchange(
                HttpMethod.POST, "/api/v1/configs/" + config2 + ":publish", null,
                "ADMIN", tenantId, regionId);
        assertThat(publishedAfterRelease.getStatusCode()).isEqualTo(HttpStatus.OK);

        ResponseEntity<String> otherTenantStatus = exchange(
                HttpMethod.GET, "/api/v1/release-freeze", null, "VIEWER", otherTenant, otherRegion);
        assertThat(otherTenantStatus.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(otherTenantStatus.getBody()).get("frozen").asBoolean()).isFalse();
    }

    @Test
    void autoRecoveryRequiresBudgetHysteresisAndUnavailableMetricsDoNotChangeFreeze() throws Exception {
        UUID tenantId = UUID.randomUUID();
        UUID regionId = UUID.randomUUID();
        stubHealthyAll();
        stubSlo("enforcement_success", "30d", 0.985);
        ResponseEntity<String> exhausted = exchange(
                HttpMethod.POST, "/api/v1/slos:evaluate", null, "ADMIN", tenantId, regionId);
        assertThat(exhausted.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(exhausted.getBody()).get("freeze").get("frozen").asBoolean()).isTrue();
        assertThat(JSON.readTree(exhausted.getBody()).get("freeze").get("triggerSlo").asString())
                .isEqualTo("enforcement_success");

        // 剩余额度恢复到 5%（低于 10% 滞回阈值），保持冻结。
        stubSlo("enforcement_success", "30d", 0.9895);
        ResponseEntity<String> stillFrozen = exchange(
                HttpMethod.POST, "/api/v1/slos:evaluate", null, "ADMIN", tenantId, regionId);
        assertThat(JSON.readTree(stillFrozen.getBody()).get("freeze").get("frozen").asBoolean()).isTrue();

        // Prometheus 不可用时不解除、不新增告警。
        when(metricsSource.query(anyString())).thenThrow(new SloMetricsUnavailableException("down"));
        ResponseEntity<String> unavailable = exchange(
                HttpMethod.POST, "/api/v1/slos:evaluate", null, "ADMIN", tenantId, regionId);
        JsonNode unavailableBody = JSON.readTree(unavailable.getBody());
        assertThat(unavailableBody.get("prometheusAvailable").asBoolean()).isFalse();
        assertThat(unavailableBody.get("overallStatus").asString()).isEqualTo("FROZEN");
        assertThat(unavailableBody.get("freeze").get("frozen").asBoolean()).isTrue();
        assertThat(unavailableBody.get("alertsPublished").asInt()).isZero();

        // 剩余额度恢复到 30%（≥10%），自动解除冻结并审计。
        stubHealthyAll();
        stubSlo("enforcement_success", "30d", 0.993);
        ResponseEntity<String> recovered = exchange(
                HttpMethod.POST, "/api/v1/slos:evaluate", null, "ADMIN", tenantId, regionId);
        JsonNode recoveredBody = JSON.readTree(recovered.getBody());
        assertThat(recoveredBody.get("freeze").get("frozen").asBoolean()).isFalse();
        assertThat(recoveredBody.get("overallStatus").asString()).isEqualTo("HEALTHY");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("slo.freeze.release");
            assertThat(event.reason()).contains("recovered=true");
        });
    }

    @Test
    void manualFreezeValidationPermissionsAndIdempotency() throws Exception {
        UUID tenantId = UUID.randomUUID();
        UUID regionId = UUID.randomUUID();
        ResponseEntity<String> operatorFreeze = exchange(
                HttpMethod.POST, "/api/v1/release-freeze",
                Map.of("frozen", true, "reason", "manual", "changeTicket", "CHG-1"),
                "OPERATOR", tenantId, regionId);
        assertThat(operatorFreeze.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        ResponseEntity<String> missingTicket = exchange(
                HttpMethod.POST, "/api/v1/release-freeze",
                Map.of("frozen", true, "reason", "manual"), "ADMIN", tenantId, regionId);
        assertThat(missingTicket.getStatusCode().value()).isEqualTo(422);
        assertThat(missingTicket.getBody()).contains("VAL_422");

        Map<String, Object> request = Map.of(
                "frozen", true, "reason", "季度结账冻结窗口", "changeTicket", "CHG-FREEZE-001");
        ResponseEntity<String> frozen = exchange(
                HttpMethod.POST, "/api/v1/release-freeze", request, "ADMIN", tenantId, regionId);
        assertThat(frozen.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode body = JSON.readTree(frozen.getBody());
        assertThat(body.get("frozen").asBoolean()).isTrue();
        assertThat(body.get("source").asString()).isEqualTo("MANUAL");
        assertThat(body.get("version").asInt()).isEqualTo(1);
        assertThat(body.get("changeTicket").asString()).isEqualTo("CHG-FREEZE-001");

        ResponseEntity<String> repeat = exchange(
                HttpMethod.POST, "/api/v1/release-freeze", request, "ADMIN", tenantId, regionId);
        assertThat(JSON.readTree(repeat.getBody()).get("version").asInt()).isEqualTo(1);

        ResponseEntity<String> read = exchange(
                HttpMethod.GET, "/api/v1/release-freeze", null, "VIEWER", tenantId, regionId);
        assertThat(read.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(read.getBody()).get("frozen").asBoolean()).isTrue();

        // 未配置 Prometheus 时 SLO 看板返回 NO_DATA 且保留手动冻结。
        ResponseEntity<String> dashboard = exchange(
                HttpMethod.GET, "/api/v1/slos", null, "VIEWER", tenantId, regionId);
        assertThat(dashboard.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode dashboardBody = JSON.readTree(dashboard.getBody());
        assertThat(dashboardBody.get("overallStatus").asString()).isEqualTo("FROZEN");
        assertThat(dashboardBody.get("slos").get(0).get("status").asString()).isEqualTo("NO_DATA");
        assertThat(dashboardBody.get("freeze").get("source").asString()).isEqualTo("MANUAL");
    }

    private void stubHealthyAll() {
        for (var definition : SloCatalog.DEFINITIONS) {
            double healthy = Math.min(1.0, definition.target() + (1.0 - definition.target()) * 0.8);
            for (String window : SloCatalog.WINDOWS) {
                stubSlo(definition.id(), window, healthy);
            }
        }
    }

    private void stubSlo(String sloId, String window, double value) {
        doReturn(OptionalDouble.of(value))
                .when(metricsSource)
                .query(SloCatalog.ratioRule(sloId, window));
    }

    private static JsonNode findSlo(JsonNode dashboard, String id) {
        for (JsonNode slo : dashboard.get("slos")) {
            if (id.equals(slo.get("id").asString())) {
                return slo;
            }
        }
        throw new AssertionError("缺少 SLO: " + id);
    }

    private String createConfig(UUID tenantId, UUID regionId) throws Exception {
        Map<String, Object> createBody = new LinkedHashMap<>();
        createBody.put("type", "INGESTION");
        createBody.put("content", Map.of("batchSize", 100, "format", "json"));
        ResponseEntity<String> created = exchange(
                HttpMethod.POST, "/api/v1/configs", createBody, "ADMIN", tenantId, regionId);
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        return JSON.readTree(created.getBody()).get("configId").asString();
    }

    private ResponseEntity<String> exchange(
            HttpMethod method, String path, Object body, String role, UUID tenantId, UUID regionId) {
        return exchangeWithHeaders(method, path, body, role, tenantId, regionId, Map.of());
    }

    private ResponseEntity<String> exchangeWithHeaders(
            HttpMethod method,
            String path,
            Object body,
            String role,
            UUID tenantId,
            UUID regionId,
            Map<String, String> extraHeaders) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set("X-Tenant-Id", tenantId.toString());
        headers.set("X-Region-Id", regionId.toString());
        headers.set("X-Roles", role);
        headers.set("X-User-Id", role.toLowerCase() + "-slo-test");
        headers.set("X-Request-Id", "req-slo-" + UUID.randomUUID());
        headers.set("Idempotency-Key", "idem-slo-" + UUID.randomUUID());
        extraHeaders.forEach(headers::set);
        return restTemplate.exchange(path, method, new HttpEntity<>(body, headers), String.class);
    }
}
