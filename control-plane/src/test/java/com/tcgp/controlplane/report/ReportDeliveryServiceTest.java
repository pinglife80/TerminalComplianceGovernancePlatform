package com.tcgp.controlplane.report;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.catchThrowableOfType;

import com.sun.net.httpserver.HttpServer;
import com.tcgp.controlplane.bff.DataPlaneClient.ComplianceReport;
import com.tcgp.controlplane.bff.DataPlaneClient.ReportMetrics;
import com.tcgp.controlplane.bff.DataPlaneClient.RuleReport;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Test;

class ReportDeliveryServiceTest {

    private static final UUID TENANT = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION = UUID.fromString("22222222-2222-4222-8222-222222222222");

    private HttpServer server;

    @AfterEach
    void tearDown() {
        if (server != null) {
            server.stop(0);
        }
    }

    @Test
    void webhookDeliversAggregatePayloadWithoutDetails() throws IOException {
        AtomicReference<String> body = new AtomicReference<>();
        AtomicReference<String> method = new AtomicReference<>();
        AtomicReference<String> eventHeader = new AtomicReference<>();
        AtomicReference<String> idempotency = new AtomicReference<>();
        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/hook", exchange -> {
            method.set(exchange.getRequestMethod());
            body.set(new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8));
            eventHeader.set(exchange.getRequestHeaders().getFirst("X-TCGP-Event"));
            idempotency.set(exchange.getRequestHeaders().getFirst("Idempotency-Key"));
            exchange.sendResponseHeaders(200, -1);
            exchange.close();
        });
        server.start();
        String target = "http://127.0.0.1:" + server.getAddress().getPort() + "/hook";

        ReportDeliveryService delivery = new ReportDeliveryService(1500);
        ReportSubscription subscription = subscription("WEBHOOK", target);
        ReportSubscriptionRun run = run();
        delivery.deliver(subscription, run, report());

        assertThat(method.get()).isEqualTo("POST");
        assertThat(eventHeader.get()).isEqualTo("report.subscription.delivered");
        assertThat(idempotency.get()).isEqualTo("run-1");
        assertThat(body.get())
                .contains("\"subscriptionId\":\"sub-1\"")
                .contains("\"complianceRate\":0.75")
                .contains("\"byRule\"")
                .doesNotContain("hostname")
                .doesNotContain("deviceIdHash")
                .doesNotContain("\"mac\"");
    }

    @Test
    void webhookFailureMessageIsSanitizedWithoutTargetUrl() throws IOException {
        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/hook", exchange -> {
            exchange.sendResponseHeaders(500, -1);
            exchange.close();
        });
        server.start();
        String target = "http://127.0.0.1:" + server.getAddress().getPort()
                + "/hook?token=super-secret-token";

        ReportDeliveryService delivery = new ReportDeliveryService(1500);
        ReportDeliveryService.ReportDeliveryException error = catchThrowableOfType(
                () -> delivery.deliver(subscription("WEBHOOK", target), run(), report()),
                ReportDeliveryService.ReportDeliveryException.class);

        assertThat(error).isNotNull();
        assertThat(error.getMessage()).isEqualTo("webhook 返回 HTTP 500");
        assertThat(error.getMessage()).doesNotContain("super-secret-token");
    }

    @Test
    void logChannelDeliversWithoutCallingWebhook() throws IOException {
        AtomicInteger calls = new AtomicInteger();
        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/hook", exchange -> {
            calls.incrementAndGet();
            exchange.sendResponseHeaders(200, -1);
            exchange.close();
        });
        server.start();

        ReportDeliveryService delivery = new ReportDeliveryService(1500);
        delivery.deliver(subscription("LOG", null), run(), report());

        assertThat(calls.get()).isZero();
    }

    private static ReportSubscription subscription(String channel, String target) {
        Instant now = Instant.parse("2026-12-24T00:00:00Z");
        return new ReportSubscription(
                "sub-1", TENANT, REGION, "日报", "DAILY", "Asia/Shanghai", null,
                channel, target, true, "operator", "operator", now, now,
                now.plusSeconds(86400), null, null, 1);
    }

    private static ReportSubscriptionRun run() {
        Instant now = Instant.parse("2026-12-24T00:00:00Z");
        return new ReportSubscriptionRun(
                "run-1", "sub-1", TENANT, REGION, "MANUAL", "RUNNING", 1, 3,
                null, now.minusSeconds(86400), now, "Asia/Shanghai", now, null,
                null, null, "operator", now, now);
    }

    private static ComplianceReport report() {
        Instant now = Instant.parse("2026-12-24T00:00:00Z");
        ReportMetrics summary = new ReportMetrics(
                10, 8, 0.8, 20, 15, 4, 1, 0.75,
                5, 4, 1, 0, 0, 0.8, 0.2, 3, 1, 1, 1);
        return new ComplianceReport(
                TENANT.toString(),
                REGION.toString(),
                now.minusSeconds(86400),
                now,
                "2026-12-23 08:00:00 +08:00",
                "2026-12-24 08:00:00 +08:00",
                "Asia/Shanghai",
                now,
                Map.of("complianceRate", "PASS / 检测结果总数"),
                summary,
                List.of(new RuleReport("R-1", "v1", 20, 15, 4, 1, 0.75, 5, 4, 1, 0, 0.8, 0.2)));
    }
}
