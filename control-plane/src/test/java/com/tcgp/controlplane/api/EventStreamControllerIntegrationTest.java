package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.bff.DataPlaneClient.ActionItem;
import com.tcgp.controlplane.bff.DataPlaneClient.AlertItem;
import com.tcgp.controlplane.bff.DataPlaneClient.DataPlanePage;
import com.tcgp.controlplane.node.NodePage;
import com.tcgp.controlplane.node.NodeService;
import com.tcgp.controlplane.node.NodeView;
import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.TimeUnit;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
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

/**
 * M4-05 门户实时事件流集成测试（FR-POR-03、系统设计 §5.12）：
 * 校验 SSE 仅推送当前租户/区域摘要事件、不泄露 L3 明细，且未授权角色被拒绝。
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class EventStreamControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");

    @Autowired
    private TestRestTemplate restTemplate;

    @Value("${local.server.port}")
    private int port;

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    @MockitoBean
    private NodeService nodeService;

    @BeforeEach
    void setUp() {
        when(dataPlaneClient.listAlerts(any(), any(), any(), eq(1), eq(50), any(), any(), any()))
                .thenReturn(new DataPlanePage<>(List.of(alert()), 1, 50, 1));
        when(dataPlaneClient.listActions(any(), any(), any(), eq(1), eq(50), any()))
                .thenReturn(new DataPlanePage<>(List.of(action()), 1, 50, 1));
        when(nodeService.list(any(), eq(1), eq(50), any()))
                .thenReturn(new NodePage(List.of(node()), 1, 50, 1));
    }

    @Test
    void streamsScopedSummaryEventsWithoutL3Details() throws Exception {
        HttpClient client = HttpClient.newBuilder()
                .connectTimeout(Duration.ofSeconds(5))
                .build();
        HttpRequest request = HttpRequest.newBuilder(
                        URI.create("http://localhost:" + port + "/api/v1/bff/events"))
                .timeout(Duration.ofSeconds(5))
                .header("Accept", "text/event-stream")
                .header("X-Tenant-Id", TENANT_ID.toString())
                .header("X-Region-Id", REGION_ID.toString())
                .header("X-Roles", "VIEWER")
                .header("X-User-Id", "event-stream-test")
                .GET()
                .build();

        HttpResponse<InputStream> response = client.send(request, HttpResponse.BodyHandlers.ofInputStream());
        assertThat(response.statusCode()).isEqualTo(200);
        assertThat(response.headers().firstValue("Content-Type").orElse(""))
                .startsWith("text/event-stream");

        StringBuilder collected = new StringBuilder();
        try (InputStream body = response.body()) {
            CompletableFuture<Void> reader = CompletableFuture.runAsync(() -> {
                try (BufferedReader lines = new BufferedReader(
                        new InputStreamReader(body, StandardCharsets.UTF_8))) {
                    String line;
                    while ((line = lines.readLine()) != null) {
                        synchronized (collected) {
                            collected.append(line).append('\n');
                            String snapshot = collected.toString();
                            if (snapshot.contains("event:ready")
                                    && snapshot.contains("event:alert")
                                    && snapshot.contains("event:action")
                                    && snapshot.contains("\"nodeId\":\"node-1\"")) {
                                break;
                            }
                        }
                    }
                } catch (IOException ignored) {
                    // 读取超时或连接关闭由外层超时断言处理
                }
            });
            reader.get(8, TimeUnit.SECONDS);
        }

        String payload = collected.toString();
        assertThat(payload)
                .contains("event:ready")
                .contains("event:alert")
                .contains("event:action")
                .contains("event:node")
                .contains("\"tenantId\":\"" + TENANT_ID + "\"")
                .contains("\"regionId\":\"" + REGION_ID + "\"")
                .contains("\"eventId\":\"alert:alert-1:3\"")
                .contains("\"alertId\":\"alert-1\"")
                .contains("\"level\":\"HIGH\"")
                .contains("\"eventId\":\"action:action-1:EFFECTIVE:")
                .contains("\"actionId\":\"action-1\"")
                .contains("\"nodeId\":\"node-1\"")
                .doesNotContain("FIN-WS-014-01")
                .doesNotContain("L3 明文消息")
                .doesNotContain("deviceIdHash")
                .doesNotContain("a".repeat(64))
                .doesNotContain("cmd-1");

        verify(dataPlaneClient).listAlerts(
                any(),
                eq(TENANT_ID),
                eq(REGION_ID),
                eq(1),
                eq(50),
                any(),
                any(),
                any());
        verify(dataPlaneClient).listActions(any(), eq(TENANT_ID), eq(REGION_ID), eq(1), eq(50), any());
    }

    @Test
    void rejectsStreamWithoutAlertReadPermission() {
        HttpHeaders headers = new HttpHeaders();
        headers.setAccept(List.of(MediaType.TEXT_EVENT_STREAM));
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", REGION_ID.toString());
        ResponseEntity<String> response = restTemplate.exchange(
                "/api/v1/bff/events",
                HttpMethod.GET,
                new HttpEntity<>(headers),
                String.class);
        assertThat(response.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(response.getBody()).contains("AUTHZ_403");
    }

    private static AlertItem alert() {
        Instant now = Instant.parse("2026-12-25T00:00:00Z");
        return new AlertItem(
                "alert-1",
                TENANT_ID.toString(),
                REGION_ID.toString(),
                "ENFORCEMENT",
                "EXECUTION_FAILED",
                "HIGH",
                "NEW",
                "处置执行失败",
                "L3 明文消息 FIN-WS-014-01 不应进入实时事件流",
                "a".repeat(64),
                "R-DEMO-001",
                "cmd-1",
                2,
                null,
                null,
                null,
                null,
                null,
                0,
                null,
                null,
                null,
                null,
                now,
                now,
                now,
                now,
                3,
                List.of(),
                null);
    }

    private static ActionItem action() {
        Instant now = Instant.parse("2026-12-25T00:00:00Z");
        return new ActionItem(
                "action-1",
                TENANT_ID.toString(),
                REGION_ID.toString(),
                "b".repeat(64),
                "BLOCK",
                "device",
                "EFFECTIVE",
                "cmd-1",
                "1",
                null,
                now,
                now,
                true,
                "APPROVED",
                2,
                null,
                "reviewer",
                null,
                null,
                null,
                null,
                List.of(),
                null);
    }

    private static NodeView node() {
        Instant now = Instant.parse("2026-12-25T00:00:00Z");
        return new NodeView(
                TENANT_ID,
                "node-1",
                "Shanghai Edge Node",
                "REGION",
                REGION_ID,
                "1.0.0",
                "ONLINE",
                "UP",
                "1.0.0",
                Map.of("cpu", 8),
                null,
                null,
                null,
                null,
                null,
                now,
                now,
                now,
                7);
    }
}
