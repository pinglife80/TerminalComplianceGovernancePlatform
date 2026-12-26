package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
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
import org.springframework.test.context.bean.override.mockito.MockitoSpyBean;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

/** M4-05 门户品牌/主题/文案配置 API 集成测试（FR-POR-02/03、NFR-I18N-01、STD-DATA-001）。 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class PortalControllerIntegrationTest {

    private static final ObjectMapper JSON = new ObjectMapper();

    @Autowired
    private TestRestTemplate restTemplate;

    @MockitoSpyBean(name = "auditChainSink")
    private InMemoryAuditSink auditSink;

    @BeforeEach
    void clearAudit() {
        auditSink.clear();
    }

    @Test
    void readsDefaultsUpdatesResetsAndAuditsWithTenantRegionIsolation() throws Exception {
        UUID tenantId = UUID.randomUUID();
        UUID regionId = UUID.randomUUID();

        ResponseEntity<String> defaults = exchange(
                HttpMethod.GET, "/api/v1/portal/config", null, "VIEWER", tenantId, regionId);
        assertThat(defaults.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode initial = JSON.readTree(defaults.getBody());
        assertThat(initial.get("tenantId").asString()).isEqualTo(tenantId.toString());
        assertThat(initial.get("regionId").asString()).isEqualTo(regionId.toString());
        assertThat(initial.get("brandName").asString()).isEqualTo("终端合规治理平台");
        assertThat(initial.get("logoText").asString()).isEqualTo("TCGP");
        assertThat(initial.get("themePrimaryColor").asString()).isEqualTo("#1f5eff");
        assertThat(initial.get("defaultLocale").asString()).isEqualTo("zh-CN");
        assertThat(initial.get("timezone").asString()).isEqualTo("Asia/Shanghai");
        assertThat(initial.get("version").asInt()).isZero();
        assertThat(initial.get("copy").isObject()).isTrue();

        Map<String, Object> update = updateBody();
        ResponseEntity<String> forbidden = exchange(
                HttpMethod.POST, "/api/v1/portal/config", update, "OPERATOR", tenantId, regionId);
        assertThat(forbidden.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(forbidden.getBody()).contains("AUTHZ_403");

        ResponseEntity<String> updated = exchange(
                HttpMethod.POST, "/api/v1/portal/config", update, "ADMIN", tenantId, regionId);
        assertThat(updated.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode body = JSON.readTree(updated.getBody());
        assertThat(body.get("brandName").asString()).isEqualTo("Acme 安全运营");
        assertThat(body.get("logoText").asString()).isEqualTo("ACME");
        assertThat(body.get("themePrimaryColor").asString()).isEqualTo("#0f766e");
        assertThat(body.get("themeHeaderBg").asString()).isEqualTo("#112233");
        assertThat(body.get("themeSiderBg").asString()).isEqualTo("#223344");
        assertThat(body.get("defaultLocale").asString()).isEqualTo("en-US");
        assertThat(body.get("timezone").asString()).isEqualTo("UTC");
        assertThat(body.get("version").asInt()).isEqualTo(1);
        assertThat(body.get("copy").get("zh-CN").get("app.title").asString())
                .isEqualTo("Acme 合规门户");
        assertThat(body.get("copy").get("en-US").get("login.title").asString())
                .isEqualTo("Acme Compliance Portal");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("portal.config.update");
            assertThat(event.resource()).isEqualTo("portal:" + regionId);
            assertThat(event.beforeState()).isEqualTo("absent");
            assertThat(event.afterState()).contains("brandName=Acme 安全运营")
                    .contains("defaultLocale=en-US")
                    .contains("timezone=UTC")
                    .contains("version=1");
            assertThat(event.reason()).isEqualTo("update");
        });

        ResponseEntity<String> reread = exchange(
                HttpMethod.GET, "/api/v1/portal/config", null, "AUDITOR", tenantId, regionId);
        assertThat(JSON.readTree(reread.getBody()).get("version").asInt()).isEqualTo(1);
        assertThat(JSON.readTree(reread.getBody()).get("brandName").asString())
                .isEqualTo("Acme 安全运营");

        ResponseEntity<String> reset = exchange(
                HttpMethod.POST, "/api/v1/portal/config:reset", null, "ADMIN", tenantId, regionId);
        assertThat(reset.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode resetBody = JSON.readTree(reset.getBody());
        assertThat(resetBody.get("brandName").asString()).isEqualTo("终端合规治理平台");
        assertThat(resetBody.get("version").asInt()).isEqualTo(2);
        assertThat(resetBody.get("copy").isEmpty()).isTrue();
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("portal.config.reset");
            assertThat(event.afterState()).contains("version=2");
        });

        // 其他租户/区域互不影响，保持默认配置。
        ResponseEntity<String> otherTenant = exchange(
                HttpMethod.GET,
                "/api/v1/portal/config",
                null,
                "VIEWER",
                UUID.randomUUID(),
                UUID.randomUUID());
        assertThat(JSON.readTree(otherTenant.getBody()).get("version").asInt()).isZero();
        assertThat(JSON.readTree(otherTenant.getBody()).get("brandName").asString())
                .isEqualTo("终端合规治理平台");
    }

    @Test
    void rejectsInvalidThemeLocaleTimezoneAndCopyPayloads() throws Exception {
        UUID tenantId = UUID.randomUUID();
        UUID regionId = UUID.randomUUID();

        assertUnprocessable(tenantId, regionId, bodyWith("themePrimaryColor", "red"));
        assertUnprocessable(tenantId, regionId, bodyWith("defaultLocale", "fr-FR"));
        assertUnprocessable(tenantId, regionId, bodyWith("timezone", "Mars/Olympus"));
        assertUnprocessable(tenantId, regionId, bodyWith("brandName", "<script>alert(1)</script>"));
        assertUnprocessable(
                tenantId,
                regionId,
                bodyWith("copy", Map.of("zh-CN", Map.of("unknown.key", "x"))));
        assertUnprocessable(
                tenantId,
                regionId,
                bodyWith("copy", Map.of("ja-JP", Map.of("app.title", "x"))));
        assertUnprocessable(
                tenantId,
                regionId,
                bodyWith("copy", Map.of("zh-CN", Map.of("app.title", "<b>x</b>"))));
        assertThat(auditSink.events()).noneMatch(event -> event.action().startsWith("portal.config."));
    }

    private void assertUnprocessable(UUID tenantId, UUID regionId, Map<String, Object> body)
            throws Exception {
        ResponseEntity<String> response = exchange(
                HttpMethod.POST, "/api/v1/portal/config", body, "ADMIN", tenantId, regionId);
        assertThat(response.getStatusCode().value()).isEqualTo(422);
        assertThat(JSON.readTree(response.getBody()).get("code").asString()).isEqualTo("VAL_422");
    }

    @Test
    void draftPreviewPublishRollbackNotificationTemplatesGlossaryAndIdempotency() throws Exception {
        UUID tenantId = UUID.randomUUID();
        UUID regionId = UUID.randomUUID();
        Map<String, Object> draftBody = updateBody();
        draftBody.put("notificationTemplates", Map.of(
                "alert.subject", "[告警] 终端合规事件",
                "digest.subject", "[日报] 终端合规摘要"));
        draftBody.put("glossary", Map.of(
                "region", "区域",
                "device", "终端"));

        // 预览：返回规范化候选与差异字段，不持久化、不写写审计。
        ResponseEntity<String> preview = exchange(
                HttpMethod.POST, "/api/v1/portal/config:preview", draftBody, "ADMIN", tenantId, regionId);
        assertThat(preview.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode previewBody = JSON.readTree(preview.getBody());
        assertThat(JSON.writeValueAsString(previewBody.get("changedFields")))
                .contains("brandName", "notificationTemplates", "glossary");
        assertThat(previewBody.get("config").get("notificationTemplates").get("alert.subject").asString())
                .isEqualTo("[告警] 终端合规事件");
        assertThat(JSON.readTree(exchange(
                HttpMethod.GET, "/api/v1/portal/config", null, "VIEWER", tenantId, regionId).getBody())
                .get("version").asInt()).isZero();

        // 保存草稿：生成 DRAFT v1，不影响当前生效配置；幂等键重放与同内容重复保存保持 v1。
        ResponseEntity<String> draft = exchange(
                HttpMethod.POST, "/api/v1/portal/config:draft", draftBody, "ADMIN", tenantId, regionId);
        assertThat(draft.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode draftJson = JSON.readTree(draft.getBody());
        assertThat(draftJson.get("version").asInt()).isEqualTo(1);
        assertThat(draftJson.get("status").asString()).isEqualTo("DRAFT");
        assertThat(draftJson.get("config").get("glossary").get("region").asString()).isEqualTo("区域");
        ResponseEntity<String> repeatedDraft = exchange(
                HttpMethod.POST, "/api/v1/portal/config:draft", draftBody, "ADMIN", tenantId, regionId);
        assertThat(JSON.readTree(repeatedDraft.getBody()).get("version").asInt()).isEqualTo(1);
        assertThat(JSON.readTree(exchange(
                HttpMethod.GET, "/api/v1/portal/config", null, "VIEWER", tenantId, regionId).getBody())
                .get("version").asInt()).isZero();

        // 同一幂等键重放由过滤器缓存首次响应。
        String fixedKey = "idem-portal-fixed-" + UUID.randomUUID();
        ResponseEntity<String> replayFirst = postWithKey(
                "/api/v1/portal/config:preview", draftBody, "ADMIN", tenantId, regionId, fixedKey);
        ResponseEntity<String> replaySecond = postWithKey(
                "/api/v1/portal/config:preview", draftBody, "ADMIN", tenantId, regionId, fixedKey);
        assertThat(replayFirst.getHeaders().getFirst("Idempotency-Replayed")).isNull();
        assertThat(replaySecond.getHeaders().getFirst("Idempotency-Replayed")).isEqualTo("true");

        // 发布草稿 v1 切换生效配置并写 publish 审计。
        ResponseEntity<String> published = exchange(
                HttpMethod.POST, "/api/v1/portal/config/versions/1:publish",
                null, "ADMIN", tenantId, regionId);
        assertThat(published.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode publishedJson = JSON.readTree(published.getBody());
        assertThat(publishedJson.get("version").asInt()).isEqualTo(1);
        assertThat(publishedJson.get("brandName").asString()).isEqualTo("Acme 安全运营");
        assertThat(publishedJson.get("notificationTemplates").get("digest.subject").asString())
                .isEqualTo("[日报] 终端合规摘要");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("portal.config.publish");
            assertThat(event.reason()).contains("publishVersion=1").contains("notificationTemplates");
        });

        // 保存并发布第二版后回滚到 v1：生成新版本 v3 并保留历史状态。
        Map<String, Object> secondDraft = updateBody();
        secondDraft.put("brandName", "Beta 安全运营");
        ResponseEntity<String> draft2 = exchange(
                HttpMethod.POST, "/api/v1/portal/config:draft", secondDraft, "ADMIN", tenantId, regionId);
        assertThat(JSON.readTree(draft2.getBody()).get("version").asInt()).isEqualTo(2);
        ResponseEntity<String> published2 = exchange(
                HttpMethod.POST, "/api/v1/portal/config/versions/2:publish",
                null, "ADMIN", tenantId, regionId);
        assertThat(JSON.readTree(published2.getBody()).get("version").asInt()).isEqualTo(2);

        Map<String, Object> rollback = new LinkedHashMap<>();
        rollback.put("targetVersion", 1);
        rollback.put("reason", "回归验证 v1 配置");
        ResponseEntity<String> rolledBack = exchange(
                HttpMethod.POST, "/api/v1/portal/config:rollback",
                rollback, "ADMIN", tenantId, regionId);
        assertThat(rolledBack.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode rollbackJson = JSON.readTree(rolledBack.getBody());
        assertThat(rollbackJson.get("version").asInt()).isEqualTo(3);
        assertThat(rollbackJson.get("brandName").asString()).isEqualTo("Acme 安全运营");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("portal.config.rollback");
            assertThat(event.reason()).contains("targetVersion=1").contains("回归验证 v1 配置");
        });

        ResponseEntity<String> versions = exchange(
                HttpMethod.GET, "/api/v1/portal/config/versions", null, "AUDITOR", tenantId, regionId);
        assertThat(versions.getStatusCode()).isEqualTo(HttpStatus.OK);
        JsonNode list = JSON.readTree(versions.getBody());
        assertThat(list.size()).isEqualTo(3);
        assertThat(list.get(0).get("version").asInt()).isEqualTo(3);
        assertThat(list.get(0).get("status").asString()).isEqualTo("PUBLISHED");
        assertThat(list.get(0).get("sourceVersion").asInt()).isEqualTo(1);
        assertThat(list.get(1).get("status").asString()).isEqualTo("SUPERSEDED");
        assertThat(list.get(2).get("status").asString()).isEqualTo("SUPERSEDED");

        ResponseEntity<String> draftDetail = exchange(
                HttpMethod.GET, "/api/v1/portal/config/versions/1", null, "VIEWER", tenantId, regionId);
        assertThat(draftDetail.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(JSON.readTree(draftDetail.getBody()).get("config").get("logoText").asString())
                .isEqualTo("ACME");

        // 通知模板/术语表非法键与值、无权限与非法回滚目标均被拒绝。
        Map<String, Object> badTemplate = updateBody();
        badTemplate.put("notificationTemplates", Map.of("unknown.template", "x"));
        assertUnprocessableForPath("/api/v1/portal/config:draft", tenantId, regionId, "ADMIN", badTemplate);
        Map<String, Object> badGlossary = updateBody();
        badGlossary.put("glossary", Map.of("unknown-term", "x"));
        assertUnprocessableForPath("/api/v1/portal/config:preview", tenantId, regionId, "ADMIN", badGlossary);
        Map<String, Object> badRollback = new LinkedHashMap<>();
        badRollback.put("targetVersion", 99);
        assertUnprocessableForPath("/api/v1/portal/config:rollback", tenantId, regionId, "ADMIN", badRollback);
        ResponseEntity<String> forbiddenDraft = exchange(
                HttpMethod.POST, "/api/v1/portal/config:draft", draftBody, "OPERATOR", tenantId, regionId);
        assertThat(forbiddenDraft.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
    }

    private void assertUnprocessableForPath(
            String path, UUID tenantId, UUID regionId, String role, Map<String, Object> body) throws Exception {
        ResponseEntity<String> response = exchange(HttpMethod.POST, path, body, role, tenantId, regionId);
        assertThat(response.getStatusCode().value()).isEqualTo(422);
        assertThat(JSON.readTree(response.getBody()).get("code").asString()).isEqualTo("VAL_422");
    }

    private ResponseEntity<String> postWithKey(
            String path,
            Object body,
            String role,
            UUID tenantId,
            UUID regionId,
            String idempotencyKey) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set("X-Tenant-Id", tenantId.toString());
        headers.set("X-Region-Id", regionId.toString());
        headers.set("X-Roles", role);
        headers.set("X-User-Id", role.toLowerCase() + "-portal-test");
        headers.set("X-Request-Id", "req-portal-" + UUID.randomUUID());
        headers.set("Idempotency-Key", idempotencyKey);
        return restTemplate.exchange(
                path, HttpMethod.POST, new HttpEntity<>(body, headers), String.class);
    }

    private static Map<String, Object> updateBody() {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("brandName", "Acme 安全运营");
        body.put("logoText", "ACME");
        body.put("themePrimaryColor", "#0F766E");
        body.put("themeHeaderBg", "#112233");
        body.put("themeSiderBg", "#223344");
        body.put("defaultLocale", "en-US");
        body.put("timezone", "UTC");
        body.put("copy", Map.of(
                "zh-CN", Map.of("app.title", "Acme 合规门户"),
                "en-US", Map.of("login.title", "Acme Compliance Portal")));
        return body;
    }

    private static Map<String, Object> bodyWith(String key, Object value) {
        Map<String, Object> body = updateBody();
        body.put(key, value);
        return body;
    }

    private ResponseEntity<String> exchange(
            HttpMethod method, String path, Object body, String role, UUID tenantId, UUID regionId) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set("X-Tenant-Id", tenantId.toString());
        headers.set("X-Region-Id", regionId.toString());
        headers.set("X-Roles", role);
        headers.set("X-User-Id", role.toLowerCase() + "-portal-test");
        headers.set("X-Request-Id", "req-portal-" + UUID.randomUUID());
        if (HttpMethod.POST.equals(method)) {
            headers.set("Idempotency-Key", "idem-portal-" + UUID.randomUUID());
        }
        return restTemplate.exchange(path, method, new HttpEntity<>(body, headers), String.class);
    }
}
