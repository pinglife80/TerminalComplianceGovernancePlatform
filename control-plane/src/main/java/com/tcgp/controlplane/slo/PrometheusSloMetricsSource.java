package com.tcgp.controlplane.slo;

import com.tcgp.controlplane.slo.SloExceptions.SloMetricsUnavailableException;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.OptionalDouble;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;
import org.springframework.util.StringUtils;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

/** Prometheus HTTP API 标量查询源；未配置 SLO_PROMETHEUS_URL 时标记不可用。 */
@Component
public class PrometheusSloMetricsSource implements SloMetricsSource {

    private final String baseUrl;
    private final long timeoutMillis;
    private final ObjectMapper objectMapper;
    private final HttpClient httpClient;

    public PrometheusSloMetricsSource(
            @Value("${tcgp.slo.prometheus-url:}") String baseUrl,
            @Value("${tcgp.slo.query-timeout-ms:2000}") long timeoutMillis,
            ObjectMapper objectMapper) {
        this.baseUrl = trimTrailingSlash(baseUrl);
        this.timeoutMillis = timeoutMillis <= 0 ? 2000 : timeoutMillis;
        this.objectMapper = objectMapper;
        this.httpClient = HttpClient.newBuilder()
                .connectTimeout(Duration.ofMillis(this.timeoutMillis))
                .followRedirects(HttpClient.Redirect.NEVER)
                .build();
    }

    @Override
    public OptionalDouble query(String query) {
        if (!StringUtils.hasText(baseUrl)) {
            throw new SloMetricsUnavailableException("SLO_PROMETHEUS_URL 未配置");
        }
        URI uri;
        try {
            uri = URI.create(baseUrl + "/api/v1/query?query="
                    + URLEncoder.encode(query, StandardCharsets.UTF_8));
        } catch (IllegalArgumentException ex) {
            throw new SloMetricsUnavailableException("Prometheus 查询地址非法", ex);
        }
        HttpRequest request = HttpRequest.newBuilder(uri)
                .timeout(Duration.ofMillis(timeoutMillis))
                .header("Accept", "application/json")
                .GET()
                .build();
        HttpResponse<String> response;
        try {
            response = httpClient.send(request, HttpResponse.BodyHandlers.ofString());
        } catch (InterruptedException ex) {
            Thread.currentThread().interrupt();
            throw new SloMetricsUnavailableException("Prometheus 查询被中断", ex);
        } catch (Exception ex) {
            throw new SloMetricsUnavailableException("Prometheus 查询失败", ex);
        }
        if (response.statusCode() != 200) {
            throw new SloMetricsUnavailableException(
                    "Prometheus 返回状态码 " + response.statusCode());
        }
        try {
            JsonNode root = objectMapper.readTree(response.body());
            if (!"success".equals(root.path("status").asString(""))) {
                throw new SloMetricsUnavailableException("Prometheus 查询失败状态");
            }
            JsonNode result = root.path("data").path("result");
            if (!result.isArray() || result.isEmpty()) {
                return OptionalDouble.empty();
            }
            JsonNode value = result.get(0).path("value");
            if (!value.isArray() || value.size() < 2) {
                return OptionalDouble.empty();
            }
            double parsed = Double.parseDouble(value.get(1).asString());
            if (!Double.isFinite(parsed)) {
                return OptionalDouble.empty();
            }
            return OptionalDouble.of(parsed);
        } catch (SloMetricsUnavailableException ex) {
            throw ex;
        } catch (Exception ex) {
            throw new SloMetricsUnavailableException("Prometheus 响应解析失败", ex);
        }
    }

    private static String trimTrailingSlash(String raw) {
        String value = raw == null ? "" : raw.trim();
        while (value.endsWith("/")) {
            value = value.substring(0, value.length() - 1);
        }
        return value;
    }
}
