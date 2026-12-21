package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;

import com.sun.net.httpserver.HttpExchange;
import com.sun.net.httpserver.HttpServer;
import com.tcgp.controlplane.bff.DataPlaneClient;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.resttestclient.TestRestTemplate;
import org.springframework.boot.resttestclient.autoconfigure.AutoConfigureTestRestTemplate;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.http.HttpEntity;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class BffDataPlaneTimeoutIntegrationTest {

    private static final ExecutorService SERVER_EXECUTOR = Executors.newCachedThreadPool(runnable -> {
        Thread thread = new Thread(runnable, "test-data-plane");
        thread.setDaemon(true);
        return thread;
    });
    private static final HttpServer DATA_PLANE = startServer();
    private static final CountDownLatch HANGING_REQUEST_STARTED = new CountDownLatch(1);
    private static final CountDownLatch RELEASE_HANGING_REQUEST = new CountDownLatch(1);
    private static final CountDownLatch HANGING_HANDLER_EXITED = new CountDownLatch(1);

    @Autowired
    private TestRestTemplate restTemplate;

    @DynamicPropertySource
    static void dataPlaneProperties(DynamicPropertyRegistry registry) {
        registry.add("app.data-plane.url", () -> "http://127.0.0.1:" + DATA_PLANE.getAddress().getPort());
        registry.add("app.data-plane.connect-timeout-ms", () -> 250);
        registry.add("app.data-plane.read-timeout-ms", () -> 250);
    }

    @AfterAll
    static void stopServer() throws InterruptedException {
        RELEASE_HANGING_REQUEST.countDown();
        DATA_PLANE.stop(0);
        SERVER_EXECUTOR.shutdownNow();
        assertThat(SERVER_EXECUTOR.awaitTermination(5, TimeUnit.SECONDS)).isTrue();
    }

    @Test
    void hangingDataPlaneTimesOutWithinBudgetAndReleasesResources() throws InterruptedException {
        HttpHeaders headers = headers();
        long startedAt = System.nanoTime();
        ResponseEntity<ApiError> timeout;
        try {
            timeout = restTemplate.exchange(
                    "/api/v1/compliance-results?deviceIdHash=hang",
                    HttpMethod.GET,
                    new HttpEntity<>(headers),
                    ApiError.class);
        } finally {
            RELEASE_HANGING_REQUEST.countDown();
        }
        Duration elapsed = Duration.ofNanos(System.nanoTime() - startedAt);

        assertThat(HANGING_REQUEST_STARTED.await(1, TimeUnit.SECONDS)).isTrue();
        assertThat(HANGING_HANDLER_EXITED.await(2, TimeUnit.SECONDS)).isTrue();
        assertThat(elapsed).isLessThan(Duration.ofSeconds(2));
        assertThat(timeout.getStatusCode()).isEqualTo(HttpStatus.GATEWAY_TIMEOUT);
        assertThat(timeout.getBody()).isNotNull();
        assertThat(timeout.getBody().code()).isEqualTo("TIMEOUT_504");
        assertThat(timeout.getBody().message()).isNotBlank();
        assertThat(timeout.getBody().details()).isEmpty();
        assertThat(timeout.getBody().traceId()).isEqualTo("req-real-timeout");
        assertThat(timeout.getBody().retryable()).isTrue();

        ResponseEntity<String> healthy = restTemplate.exchange(
                "/api/v1/compliance-results?deviceIdHash=ready",
                HttpMethod.GET,
                new HttpEntity<>(headers),
                String.class);
        assertThat(healthy.getStatusCode()).isEqualTo(HttpStatus.OK);
        assertThat(healthy.getBody()).contains("\"resultId\":\"after-timeout\"");
    }

    private static HttpServer startServer() {
        try {
            HttpServer server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
            server.setExecutor(SERVER_EXECUTOR);
            server.createContext("/api/v1/compliance-results", BffDataPlaneTimeoutIntegrationTest::handle);
            server.start();
            return server;
        } catch (IOException error) {
            throw new ExceptionInInitializerError(error);
        }
    }

    private static void handle(HttpExchange exchange) throws IOException {
        String query = exchange.getRequestURI().getQuery();
        boolean hanging = query != null && query.contains("deviceIdHash=hang");
        try {
            if (hanging) {
                HANGING_REQUEST_STARTED.countDown();
                awaitRelease();
                return;
            }
            byte[] body = """
                    {"items":[{"resultId":"after-timeout","tenantId":"t","regionId":"r",
                    "deviceIdHash":"ready","verdict":"PASS","riskLevel":"LOW","ruleId":"R-1",
                    "ruleVersion":"v1","matchedEvidence":[],"evaluatedAt":"2026-12-21T00:00:00Z"}],
                    "page":1,"pageSize":20,"total":1}
                    """.getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json");
            exchange.sendResponseHeaders(200, body.length);
            exchange.getResponseBody().write(body);
        } finally {
            exchange.close();
            if (hanging) {
                HANGING_HANDLER_EXITED.countDown();
            }
        }
    }

    private static void awaitRelease() throws IOException {
        try {
            if (!RELEASE_HANGING_REQUEST.await(5, TimeUnit.SECONDS)) {
                throw new IOException("测试未能释放挂起请求");
            }
        } catch (InterruptedException error) {
            Thread.currentThread().interrupt();
            throw new IOException("挂起请求被中断", error);
        }
    }

    private static HttpHeaders headers() {
        HttpHeaders headers = new HttpHeaders();
        headers.set("X-Tenant-Id", "11111111-1111-4111-8111-111111111111");
        headers.set("X-Region-Id", "22222222-2222-4222-8222-222222222222");
        headers.set("X-Roles", "OPERATOR");
        headers.set("X-User-Id", "timeout-tester");
        headers.set("X-Request-Id", "req-real-timeout");
        return headers;
    }
}
