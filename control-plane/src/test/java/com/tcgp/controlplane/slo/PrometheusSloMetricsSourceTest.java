package com.tcgp.controlplane.slo;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.sun.net.httpserver.HttpServer;
import com.tcgp.controlplane.slo.SloExceptions.SloMetricsUnavailableException;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.util.OptionalDouble;
import java.util.concurrent.atomic.AtomicReference;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.ObjectMapper;

/** Prometheus HTTP API 标量查询客户端测试（FR-OBS-02、STD-API-001）。 */
class PrometheusSloMetricsSourceTest {

    private HttpServer server;

    @AfterEach
    void stop() {
        if (server != null) {
            server.stop(0);
        }
    }

    @Test
    void queriesVectorValueAndTreatsEmptyOrNonFiniteAsNoData() throws IOException {
        AtomicReference<String> lastQuery = new AtomicReference<>();
        AtomicReference<String> responseBody = new AtomicReference<>(
                "{\"status\":\"success\",\"data\":{\"resultType\":\"vector\",\"result\":[{\"metric\":{},\"value\":[1735113600,\"0.987654\"]}]}}");
        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/query", exchange -> {
            lastQuery.set(exchange.getRequestURI().getRawQuery());
            byte[] body = responseBody.get().getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().add("Content-Type", "application/json");
            exchange.sendResponseHeaders(200, body.length);
            exchange.getResponseBody().write(body);
            exchange.close();
        });
        server.start();
        PrometheusSloMetricsSource source = new PrometheusSloMetricsSource(
                "http://127.0.0.1:" + server.getAddress().getPort() + "/", 1000, new ObjectMapper());

        OptionalDouble value = source.query("tcgp:slo_api_availability:ratio_30d");
        assertThat(value).hasValue(0.987654);
        assertThat(lastQuery.get()).contains("query=tcgp%3Aslo_api_availability%3Aratio_30d");

        responseBody.set("{\"status\":\"success\",\"data\":{\"resultType\":\"vector\",\"result\":[]}}");
        assertThat(source.query("tcgp:slo_missing:ratio_30d")).isEmpty();

        responseBody.set("{\"status\":\"success\",\"data\":{\"resultType\":\"vector\",\"result\":[{\"metric\":{},\"value\":[1,\"NaN\"]}]}}");
        assertThat(source.query("tcgp:slo_nan:ratio_30d")).isEmpty();
    }

    @Test
    void marksUnavailableWhenUrlMissingOrPrometheusFails() throws IOException {
        PrometheusSloMetricsSource disabled = new PrometheusSloMetricsSource(
                "", 1000, new ObjectMapper());
        assertThatThrownBy(() -> disabled.query("tcgp:slo_api_availability:ratio_30d"))
                .isInstanceOf(SloMetricsUnavailableException.class)
                .hasMessageContaining("SLO_PROMETHEUS_URL");

        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/query", exchange -> {
            exchange.sendResponseHeaders(500, -1);
            exchange.close();
        });
        server.start();
        PrometheusSloMetricsSource failing = new PrometheusSloMetricsSource(
                "http://127.0.0.1:" + server.getAddress().getPort(), 1000, new ObjectMapper());
        assertThatThrownBy(() -> failing.query("tcgp:slo_api_availability:ratio_30d"))
                .isInstanceOf(SloMetricsUnavailableException.class)
                .hasMessageContaining("500");
    }
}
