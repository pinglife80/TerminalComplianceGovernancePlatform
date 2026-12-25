package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.BffUpstreamException;
import com.tcgp.controlplane.bff.DataPlaneClient;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicInteger;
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
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import org.springframework.test.context.bean.override.mockito.MockitoSpyBean;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class IngestControllerIntegrationTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final AtomicInteger SEQ = new AtomicInteger();

    @Autowired
    private TestRestTemplate restTemplate;

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    @MockitoSpyBean(name = "auditChainSink")
    private InMemoryAuditSink auditSink;

    @BeforeEach
    void setUp() {
        auditSink.clear();
    }

    @Test
    void datasourceTaskLifecyclePermissionsValidationAndAudit() {
        Map<String, Object> datasource = new LinkedHashMap<>();
        datasource.put("datasourceId", "ds-0123456789abcdef");
        datasource.put("tenantId", TENANT_ID.toString());
        datasource.put("regionId", REGION_ID.toString());
        datasource.put("name", "边界 HTTP 拉取");
        datasource.put("protocol", "HTTP_PULL");
        datasource.put("mode", "PULL");
        datasource.put("endpoint", "https://ingest.example.test/events");
        datasource.put("sourceId", "src-http-1");
        datasource.put("ratePerSecond", 100);
        datasource.put("burst", 200);
        datasource.put("maxInFlight", 16);
        datasource.put("config", Map.of("format", "json"));
        datasource.put("enabled", true);
        datasource.put("createdBy", "operator-1");
        datasource.put("updatedBy", "operator-1");
        datasource.put("createdAt", "2026-12-24T10:00:00Z");
        datasource.put("updatedAt", "2026-12-24T10:00:00Z");
        datasource.put("version", 1);

        when(dataPlaneClient.listDatasources(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq(1), eq(20),
                        eq("HTTP_PULL"), eq("PULL"), eq(true), eq("HTTP")))
                .thenReturn(Map.of("items", List.of(datasource), "page", 1, "pageSize", 20, "total", 1));

        ResponseEntity<String> listed = restTemplate.exchange(
                "/api/v1/datasources?protocol=HTTP_PULL&mode=PULL&enabled=true&name=HTTP",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(listed.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(listed.getBody()).contains("ds-0123456789abcdef").contains("边界 HTTP 拉取");

        Map<String, Object> createBody = new LinkedHashMap<>();
        createBody.put("name", "边界 HTTP 拉取");
        createBody.put("protocol", "HTTP_PULL");
        createBody.put("mode", "PULL");
        createBody.put("endpoint", "https://ingest.example.test/events");
        createBody.put("sourceId", "src-http-1");
        createBody.put("config", Map.of("format", "json"));
        when(dataPlaneClient.createDatasource(any(), eq(TENANT_ID), eq(REGION_ID), any()))
                .thenReturn(datasource);

        ResponseEntity<String> created = restTemplate.exchange(
                "/api/v1/datasources",
                HttpMethod.POST,
                new HttpEntity<>(createBody, headers("OPERATOR")),
                String.class);
        assertThat(created.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        assertThat(created.getBody()).contains("ds-0123456789abcdef");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("datasource.create");
            assertThat(event.resource()).isEqualTo("datasource:ds-0123456789abcdef");
            assertThat(event.afterState()).contains("protocol=HTTP_PULL")
                    .contains("sourceId=src-http-1")
                    .contains("version=1");
        });

        ResponseEntity<String> viewerCreate = restTemplate.exchange(
                "/api/v1/datasources",
                HttpMethod.POST,
                new HttpEntity<>(createBody, headers("VIEWER")),
                String.class);
        assertThat(viewerCreate.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        assertThat(viewerCreate.getBody()).contains("AUTHZ_403");

        ResponseEntity<String> getOne = restTemplate.exchange(
                "/api/v1/datasources/ds-0123456789abcdef",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(getOne.getStatusCode()).isEqualTo(HttpStatus.OK);

        Map<String, Object> patchBody = Map.of("ratePerSecond", 50, "enabled", false);
        Map<String, Object> updatedDatasource = new LinkedHashMap<>(datasource);
        updatedDatasource.put("ratePerSecond", 50);
        updatedDatasource.put("enabled", false);
        updatedDatasource.put("version", 2);
        when(dataPlaneClient.updateDatasource(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq("ds-0123456789abcdef"), any()))
                .thenReturn(updatedDatasource);
        ResponseEntity<String> patched = restTemplate.exchange(
                "/api/v1/datasources/ds-0123456789abcdef",
                HttpMethod.PATCH,
                new HttpEntity<>(patchBody, headers("OPERATOR")),
                String.class);
        assertThat(patched.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(patched.getBody()).contains("\"version\":2");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("datasource.update");
            assertThat(event.afterState()).contains("fields=enabled,ratePerSecond")
                    .contains("version=2");
        });

        when(dataPlaneClient.testDatasource(any(), eq(TENANT_ID), eq(REGION_ID), eq("ds-0123456789abcdef")))
                .thenReturn(Map.of(
                        "datasourceId", "ds-0123456789abcdef",
                        "protocol", "HTTP_PULL",
                        "mode", "PULL",
                        "reachable", true,
                        "statusCode", 200,
                        "latencyMs", 12,
                        "message", "连通性测试通过",
                        "testedAt", "2026-12-24T10:00:00Z"));
        ResponseEntity<String> tested = restTemplate.exchange(
                "/api/v1/datasources/ds-0123456789abcdef/test",
                HttpMethod.POST,
                new HttpEntity<>(headers("OPERATOR")),
                String.class);
        assertThat(tested.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(tested.getBody()).contains("\"reachable\":true");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("datasource.test");
            assertThat(event.afterState()).contains("reachable=true").contains("statusCode=200");
        });

        Map<String, Object> task = new LinkedHashMap<>();
        task.put("taskId", "task-0123456789abcdef");
        task.put("datasourceId", "ds-0123456789abcdef");
        task.put("tenantId", TENANT_ID.toString());
        task.put("regionId", REGION_ID.toString());
        task.put("name", "每五分钟拉取");
        task.put("enabled", true);
        task.put("cron", "*/5 * * * *");
        task.put("timezone", "Asia/Shanghai");
        task.put("batchParams", Map.of("limit", "100"));
        task.put("nextRunAt", "2026-12-24T10:05:00Z");
        task.put("lastStatus", "");
        task.put("createdBy", "operator-1");
        task.put("updatedBy", "operator-1");
        task.put("createdAt", "2026-12-24T10:00:00Z");
        task.put("updatedAt", "2026-12-24T10:00:00Z");
        task.put("version", 1);

        when(dataPlaneClient.listDatasourceTasks(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq("ds-0123456789abcdef"), eq(1), eq(20)))
                .thenReturn(Map.of("items", List.of(task), "page", 1, "pageSize", 20, "total", 1));
        ResponseEntity<String> tasks = restTemplate.exchange(
                "/api/v1/datasources/ds-0123456789abcdef/tasks",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(tasks.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(tasks.getBody()).contains("task-0123456789abcdef");

        Map<String, Object> taskCreateBody = new LinkedHashMap<>();
        taskCreateBody.put("name", "每五分钟拉取");
        taskCreateBody.put("cron", "*/5 * * * *");
        taskCreateBody.put("timezone", "Asia/Shanghai");
        taskCreateBody.put("batchParams", Map.of("limit", "100"));
        when(dataPlaneClient.createTask(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq("ds-0123456789abcdef"), any()))
                .thenReturn(task);
        ResponseEntity<String> taskCreated = restTemplate.exchange(
                "/api/v1/datasources/ds-0123456789abcdef/tasks",
                HttpMethod.POST,
                new HttpEntity<>(taskCreateBody, headers("OPERATOR")),
                String.class);
        assertThat(taskCreated.getStatusCode()).isEqualTo(HttpStatus.CREATED);
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("task.create");
            assertThat(event.resource()).isEqualTo("task:task-0123456789abcdef");
            assertThat(event.afterState()).contains("cron=*/5 * * * *")
                    .contains("timezone=Asia/Shanghai");
        });

        Map<String, Object> updatedTask = new LinkedHashMap<>(task);
        updatedTask.put("enabled", false);
        updatedTask.put("version", 2);
        when(dataPlaneClient.updateTask(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq("task-0123456789abcdef"), any()))
                .thenReturn(updatedTask);
        ResponseEntity<String> taskPatched = restTemplate.exchange(
                "/api/v1/tasks/task-0123456789abcdef",
                HttpMethod.PATCH,
                new HttpEntity<>(Map.of("enabled", false), headers("OPERATOR")),
                String.class);
        assertThat(taskPatched.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("task.update");
            assertThat(event.afterState()).contains("fields=enabled").contains("enabled=false");
        });

        Map<String, Object> run = new LinkedHashMap<>();
        run.put("runId", "run-0123456789abcdef");
        run.put("taskId", "task-0123456789abcdef");
        run.put("datasourceId", "ds-0123456789abcdef");
        run.put("tenantId", TENANT_ID.toString());
        run.put("regionId", REGION_ID.toString());
        run.put("trigger", "MANUAL");
        run.put("status", "SUCCEEDED");
        run.put("attempt", 1);
        run.put("startedAt", "2026-12-24T10:01:00Z");
        run.put("finishedAt", "2026-12-24T10:01:00Z");
        run.put("durationMs", 12);
        run.put("eventsIngested", 5);
        run.put("summary", "解析 5 条记录");
        run.put("actor", "operator-1");
        when(dataPlaneClient.runTask(any(), eq(TENANT_ID), eq(REGION_ID), eq("task-0123456789abcdef")))
                .thenReturn(run);
        ResponseEntity<String> ran = restTemplate.exchange(
                "/api/v1/tasks/task-0123456789abcdef:run",
                HttpMethod.POST,
                new HttpEntity<>(headers("OPERATOR")),
                String.class);
        assertThat(ran.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(ran.getBody()).contains("run-0123456789abcdef").contains("SUCCEEDED");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("task.run");
            assertThat(event.resource()).isEqualTo("task:task-0123456789abcdef/run:run-0123456789abcdef");
            assertThat(event.afterState()).contains("eventsIngested=5");
        });

        when(dataPlaneClient.listTaskRuns(
                        any(), eq(TENANT_ID), eq(REGION_ID), eq("task-0123456789abcdef"), eq(1), eq(20),
                        eq("SUCCEEDED")))
                .thenReturn(Map.of("items", List.of(run), "page", 1, "pageSize", 20, "total", 1));
        ResponseEntity<String> runs = restTemplate.exchange(
                "/api/v1/tasks/task-0123456789abcdef/runs?status=SUCCEEDED",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(runs.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(runs.getBody()).contains("run-0123456789abcdef");

        Map<String, Object> retried = new LinkedHashMap<>(run);
        retried.put("runId", "run-fedcba9876543210");
        retried.put("trigger", "RETRY");
        retried.put("attempt", 2);
        retried.put("retryOf", "run-0123456789abcdef");
        when(dataPlaneClient.retryTaskRun(
                        any(), eq(TENANT_ID), eq(REGION_ID),
                        eq("task-0123456789abcdef"), eq("run-0123456789abcdef")))
                .thenReturn(retried);
        ResponseEntity<String> retryResult = restTemplate.exchange(
                "/api/v1/tasks/task-0123456789abcdef/runs/run-0123456789abcdef:retry",
                HttpMethod.POST,
                new HttpEntity<>(headers("OPERATOR")),
                String.class);
        assertThat(retryResult.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(retryResult.getBody()).contains("run-fedcba9876543210");
        assertThat(auditSink.events()).anySatisfy(event -> {
            assertThat(event.action()).isEqualTo("task.run.retry");
            assertThat(event.afterState()).contains("retryOf=run-0123456789abcdef")
                    .contains("attempt=2");
        });

        ResponseEntity<String> badId = restTemplate.exchange(
                "/api/v1/datasources/" + "a".repeat(129),
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(badId.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<String> emptyBody = restTemplate.exchange(
                "/api/v1/datasources",
                HttpMethod.POST,
                new HttpEntity<>(Map.of(), headers("OPERATOR")),
                String.class);
        assertThat(emptyBody.getStatusCode().value()).isEqualTo(422);
        ResponseEntity<String> viewerRetry = restTemplate.exchange(
                "/api/v1/tasks/task-0123456789abcdef/runs/run-0123456789abcdef:retry",
                HttpMethod.POST,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(viewerRetry.getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);

        when(dataPlaneClient.getTask(any(), eq(TENANT_ID), eq(REGION_ID), eq("task-missing")))
                .thenThrow(new BffUpstreamException(HttpStatus.NOT_FOUND, "RES_404", "请求的资源不存在"));
        ResponseEntity<String> missing = restTemplate.exchange(
                "/api/v1/tasks/task-missing",
                HttpMethod.GET,
                new HttpEntity<>(headers("VIEWER")),
                String.class);
        assertThat(missing.getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        assertThat(missing.getBody()).contains("RES_404");

        verify(dataPlaneClient).runTask(any(), eq(TENANT_ID), eq(REGION_ID), eq("task-0123456789abcdef"));
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", REGION_ID.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "test-" + roles.toLowerCase());
        headers.set("Idempotency-Key", "ingest-test-" + SEQ.incrementAndGet());
        return headers;
    }
}
