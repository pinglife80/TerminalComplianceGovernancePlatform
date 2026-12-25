package com.tcgp.controlplane.report;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.catchThrowableOfType;

import com.sun.net.httpserver.HttpServer;
import com.tcgp.controlplane.bff.DataPlaneClient.ComplianceReport;
import com.tcgp.controlplane.bff.DataPlaneClient.ReportMetrics;
import com.tcgp.controlplane.bff.DataPlaneClient.RuleReport;
import java.io.BufferedReader;
import java.io.BufferedWriter;
import java.io.IOException;
import java.io.InputStreamReader;
import java.io.OutputStreamWriter;
import java.net.InetSocketAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Base64;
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
        AtomicReference<String> timestampHeader = new AtomicReference<>();
        AtomicReference<String> signatureHeader = new AtomicReference<>();
        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/hook", exchange -> {
            method.set(exchange.getRequestMethod());
            body.set(new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8));
            eventHeader.set(exchange.getRequestHeaders().getFirst("X-TCGP-Event"));
            idempotency.set(exchange.getRequestHeaders().getFirst("Idempotency-Key"));
            timestampHeader.set(exchange.getRequestHeaders().getFirst("X-TCGP-Timestamp"));
            signatureHeader.set(exchange.getRequestHeaders().getFirst("X-TCGP-Signature"));
            exchange.sendResponseHeaders(200, -1);
            exchange.close();
        });
        server.start();
        String target = "http://127.0.0.1:" + server.getAddress().getPort() + "/hook";

        ReportDeliveryService delivery = new ReportDeliveryService(1500, "webhook-test-secret");
        ReportSubscription subscription = subscription("WEBHOOK", target);
        ReportSubscriptionRun run = run();
        delivery.deliver(subscription, run, report());

        assertThat(method.get()).isEqualTo("POST");
        assertThat(eventHeader.get()).isEqualTo("report.subscription.delivered");
        assertThat(idempotency.get()).isEqualTo("run-1");
        assertThat(timestampHeader.get()).isNotBlank();
        assertThat(Math.abs(Long.parseLong(timestampHeader.get()) - Instant.now().getEpochSecond()))
                .isLessThanOrEqualTo(5);
        assertThat(signatureHeader.get())
                .isEqualTo(expectedSignature(timestampHeader.get(), body.get(), "webhook-test-secret"));
        assertThat(body.get())
                .contains("\"subscriptionId\":\"sub-1\"")
                .contains("\"complianceRate\":0.75")
                .contains("\"byRule\"")
                .doesNotContain("hostname")
                .doesNotContain("deviceIdHash")
                .doesNotContain("\"mac\"");
    }

    @Test
    void webhookFailsClosedWhenSigningSecretMissing() throws IOException {
        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/hook", exchange -> {
            exchange.sendResponseHeaders(200, -1);
            exchange.close();
        });
        server.start();
        String target = "http://127.0.0.1:" + server.getAddress().getPort() + "/hook";

        ReportDeliveryService delivery = new ReportDeliveryService(1500);
        ReportDeliveryService.ReportDeliveryException error = catchThrowableOfType(
                () -> delivery.deliver(subscription("WEBHOOK", target), run(), report()),
                ReportDeliveryService.ReportDeliveryException.class);

        assertThat(error).isNotNull();
        assertThat(error.getMessage()).isEqualTo("WEBHOOK 签名密钥未配置");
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

        ReportDeliveryService delivery = new ReportDeliveryService(1500, "webhook-test-secret");
        ReportDeliveryService.ReportDeliveryException error = catchThrowableOfType(
                () -> delivery.deliver(subscription("WEBHOOK", target), run(), report()),
                ReportDeliveryService.ReportDeliveryException.class);

        assertThat(error).isNotNull();
        assertThat(error.getMessage()).isEqualTo("webhook 返回 HTTP 500");
        assertThat(error.getMessage()).doesNotContain("super-secret-token");
    }

    private static String expectedSignature(String timestamp, String body, String secret) {
        try {
            javax.crypto.Mac mac = javax.crypto.Mac.getInstance("HmacSHA256");
            mac.init(new javax.crypto.spec.SecretKeySpec(
                    secret.getBytes(StandardCharsets.UTF_8), "HmacSHA256"));
            mac.update(timestamp.getBytes(StandardCharsets.UTF_8));
            mac.update((byte) '.');
            return "sha256=" + java.util.HexFormat.of().formatHex(
                    mac.doFinal(body.getBytes(StandardCharsets.UTF_8)));
        } catch (Exception ex) {
            throw new IllegalStateException(ex);
        }
    }

    @Test
    void imChannelDeliversSignedPayloadWithChannelTag() throws IOException {
        AtomicReference<String> body = new AtomicReference<>();
        AtomicReference<String> signature = new AtomicReference<>();
        AtomicReference<String> timestamp = new AtomicReference<>();
        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/im", exchange -> {
            body.set(new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8));
            signature.set(exchange.getRequestHeaders().getFirst("X-TCGP-Signature"));
            timestamp.set(exchange.getRequestHeaders().getFirst("X-TCGP-Timestamp"));
            exchange.sendResponseHeaders(200, -1);
            exchange.close();
        });
        server.start();
        String target = "http://127.0.0.1:" + server.getAddress().getPort() + "/im";

        ReportDeliveryService delivery = new ReportDeliveryService(1500, "webhook-test-secret");
        delivery.deliver(subscription("IM", target), run(), report());

        assertThat(body.get()).contains("\"channel\":\"IM\"").contains("\"byRule\"");
        assertThat(signature.get()).isEqualTo(
                expectedSignature(timestamp.get(), body.get(), "webhook-test-secret"));
    }

    @Test
    void emailChannelDeliversAggregateReportThroughSmtp() throws IOException, InterruptedException {
        try (ServerSocket smtp = new ServerSocket(0, 1, java.net.InetAddress.getByName("127.0.0.1"))) {
            smtp.setSoTimeout(5000);
            List<String> commands = new ArrayList<>();
            AtomicReference<String> data = new AtomicReference<>();
            String userB64 = Base64.getEncoder().encodeToString("smtp-user".getBytes(StandardCharsets.UTF_8));
            String passB64 = Base64.getEncoder().encodeToString("smtp-pass".getBytes(StandardCharsets.UTF_8));
            Thread handler = new Thread(() -> {
                try (Socket socket = smtp.accept();
                        BufferedReader reader = new BufferedReader(
                                new InputStreamReader(socket.getInputStream(), StandardCharsets.US_ASCII));
                        BufferedWriter writer = new BufferedWriter(
                                new OutputStreamWriter(socket.getOutputStream(), StandardCharsets.US_ASCII))) {
                    socket.setSoTimeout(3000);
                    writeSmtp(writer, "220 test ESMTP");
                    String line;
                    while ((line = reader.readLine()) != null) {
                        commands.add(line);
                        if (line.startsWith("EHLO")) {
                            writeSmtp(writer, "250-test");
                            writeSmtp(writer, "250 AUTH LOGIN");
                        } else if (line.startsWith("AUTH LOGIN")) {
                            writeSmtp(writer, "334 VXNlcm5hbWU6");
                        } else if (line.equals(userB64)) {
                            writeSmtp(writer, "334 UGFzc3dvcmQ6");
                        } else if (line.equals(passB64)) {
                            writeSmtp(writer, "235 2.7.0 Auth ok");
                        } else if (line.startsWith("MAIL FROM:")) {
                            writeSmtp(writer, "250 2.1.0 Ok");
                        } else if (line.startsWith("RCPT TO:")) {
                            writeSmtp(writer, "250 2.1.5 Ok");
                        } else if (line.equals("DATA")) {
                            writeSmtp(writer, "354 End data with <CR><LF>.<CR><LF>");
                            StringBuilder message = new StringBuilder();
                            String dataLine;
                            while ((dataLine = reader.readLine()) != null && !dataLine.equals(".")) {
                                message.append(dataLine).append("\r\n");
                            }
                            data.set(message.toString());
                            writeSmtp(writer, "250 2.0.0 Ok queued");
                        } else if (line.equals("QUIT")) {
                            writeSmtp(writer, "221 2.0.0 Bye");
                            break;
                        } else {
                            writeSmtp(writer, "500 5.5.1 Unrecognized");
                        }
                    }
                } catch (IOException ignored) {
                    // 测试连接关闭。
                }
            });
            handler.setDaemon(true);
            handler.start();
            SmtpSettings settings = new SmtpSettings(
                    "127.0.0.1", smtp.getLocalPort(), "smtp-user", "smtp-pass",
                    "tcgp@example.test", "NONE", 2000);
            ReportDeliveryService delivery =
                    new ReportDeliveryService(1500, "webhook-test-secret", settings);
            delivery.deliver(
                    subscription("EMAIL", "ops@example.test, audit@example.test"), run(), report());
            handler.join(3000);

            assertThat(commands).anyMatch(line -> line.equals("MAIL FROM:<tcgp@example.test>"));
            assertThat(commands).anyMatch(line -> line.equals("RCPT TO:<ops@example.test>"));
            assertThat(commands).anyMatch(line -> line.equals("RCPT TO:<audit@example.test>"));
            assertThat(commands).anyMatch(line -> line.startsWith("AUTH LOGIN"));
            String message = data.get();
            assertThat(message).isNotNull().contains("Subject: =?UTF-8?B?");
            int separator = message.indexOf("\r\n\r\n");
            String encodedBody = message.substring(separator + 4).replace("\r\n", "");
            String decoded = new String(Base64.getDecoder().decode(encodedBody), StandardCharsets.UTF_8);
            assertThat(decoded)
                    .contains("TCGP 合规运营报表订阅")
                    .contains("合规率: 0.7500")
                    .contains("R-1 v1")
                    .doesNotContain("hostname")
                    .doesNotContain("deviceIdHash")
                    .doesNotContain("\"mac\"");
            String encodedSubject = message.substring(
                    message.indexOf("Subject: =?UTF-8?B?") + "Subject: =?UTF-8?B?".length(),
                    message.indexOf("?=\r\n"));
            String subject = new String(Base64.getDecoder().decode(encodedSubject), StandardCharsets.UTF_8);
            assertThat(subject).contains("报表订阅").contains("日报");
            assertThat(message).doesNotContain("smtp-pass");
        }
    }

    @Test
    void emailFailsClosedWhenSmtpNotConfigured() {
        ReportDeliveryService delivery = new ReportDeliveryService(1500, "webhook-test-secret");
        ReportDeliveryService.ReportDeliveryException error = catchThrowableOfType(
                () -> delivery.deliver(
                        subscription("EMAIL", "ops@example.test"), run(), report()),
                ReportDeliveryService.ReportDeliveryException.class);
        assertThat(error).isNotNull();
        assertThat(error.getMessage()).isEqualTo("EMAIL SMTP 未配置");
    }

    private static void writeSmtp(BufferedWriter writer, String line) throws IOException {
        writer.write(line);
        writer.write("\r\n");
        writer.flush();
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
