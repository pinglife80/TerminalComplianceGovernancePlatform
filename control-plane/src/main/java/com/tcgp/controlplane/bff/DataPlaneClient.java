package com.tcgp.controlplane.bff;

import com.fasterxml.jackson.annotation.JsonInclude;
import com.tcgp.controlplane.security.TenantContext;
import java.net.URI;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.function.Supplier;
import java.util.stream.Collectors;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.core.ParameterizedTypeReference;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.client.SimpleClientHttpRequestFactory;
import org.springframework.stereotype.Component;
import org.springframework.util.StringUtils;
import org.springframework.web.client.ResourceAccessException;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestClientResponseException;
import tools.jackson.databind.ObjectMapper;

/**
 * 区域数据面只读查询客户端，扮演门户 BFF 的聚合下游。
 *
 * <p>设计依据：系统设计 §5.12。控制面只聚合区域数据面的脱敏结果，
 * 不直连区域数据库；租户、区域与角色上下文通过请求头透传，由数据面 RLS 再次校验。
 */
@Component
public class DataPlaneClient {

    private static final int MAX_PAGE_SIZE = 200;
    private static final ObjectMapper JSON = new ObjectMapper();

    private final RestClient defaultClient;
    private final Map<String, RestClient> regionClients;

    public DataPlaneClient(String baseUrl) {
        this(baseUrl, "", 1_000, 3_000);
    }

    @Autowired
    DataPlaneClient(
            @Value("${app.data-plane.url:http://localhost:8081}") String baseUrl,
            @Value("${app.data-plane.routes:}") String routes,
            @Value("${app.data-plane.connect-timeout-ms:1000}") int connectTimeoutMillis,
            @Value("${app.data-plane.read-timeout-ms:3000}") int readTimeoutMillis) {
        this(
                buildClient(baseUrl, connectTimeoutMillis, readTimeoutMillis),
                buildRegionClients(routes, connectTimeoutMillis, readTimeoutMillis));
    }

    private static RestClient buildClient(
            String baseUrl, int connectTimeoutMillis, int readTimeoutMillis) {
        return RestClient.builder()
                .baseUrl(baseUrl)
                .requestFactory(requestFactory(connectTimeoutMillis, readTimeoutMillis))
                .build();
    }

    /**
     * 解析中心到区域数据面的路由表，格式为 {@code regionId=http://...;regionId=http://...}。
     * 未匹配区域回退默认 {@code DATA_PLANE_URL}；配置格式非法时启动失败。
     */
    private static Map<String, RestClient> buildRegionClients(
            String routes, int connectTimeoutMillis, int readTimeoutMillis) {
        Map<String, RestClient> clients = new LinkedHashMap<>();
        for (Map.Entry<String, String> entry : parseRegionRoutes(routes).entrySet()) {
            clients.put(
                    entry.getKey(),
                    buildClient(entry.getValue(), connectTimeoutMillis, readTimeoutMillis));
        }
        return clients;
    }

    static Map<String, String> parseRegionRoutes(String routes) {
        Map<String, String> parsed = new LinkedHashMap<>();
        if (!StringUtils.hasText(routes)) {
            return parsed;
        }
        for (String entry : routes.split(";")) {
            String trimmed = entry.trim();
            if (trimmed.isEmpty()) {
                continue;
            }
            int separator = trimmed.indexOf('=');
            if (separator <= 0 || separator == trimmed.length() - 1) {
                throw new IllegalStateException(
                        "REGION_DATA_PLANE_ROUTES 条目格式应为 regionId=http://host，实际为非法条目");
            }
            String regionKey = trimmed.substring(0, separator).trim();
            String url = trimmed.substring(separator + 1).trim();
            UUID regionId;
            try {
                regionId = UUID.fromString(regionKey);
            } catch (IllegalArgumentException ex) {
                throw new IllegalStateException(
                        "REGION_DATA_PLANE_ROUTES 区域 ID 必须为 UUID: " + regionKey, ex);
            }
            String scheme;
            try {
                scheme = URI.create(url).getScheme();
            } catch (IllegalArgumentException ex) {
                throw new IllegalStateException(
                        "REGION_DATA_PLANE_ROUTES 地址非法: " + regionKey, ex);
            }
            if (!"http".equalsIgnoreCase(scheme) && !"https".equalsIgnoreCase(scheme)) {
                throw new IllegalStateException(
                        "REGION_DATA_PLANE_ROUTES 必须为 http/https 地址: " + regionKey);
            }
            parsed.put(regionId.toString(), url);
        }
        return parsed;
    }

    private static SimpleClientHttpRequestFactory requestFactory(
            int connectTimeoutMillis, int readTimeoutMillis) {
        SimpleClientHttpRequestFactory factory = new SimpleClientHttpRequestFactory();
        factory.setConnectTimeout(connectTimeoutMillis);
        factory.setReadTimeout(readTimeoutMillis);
        return factory;
    }

    DataPlaneClient(RestClient client) {
        this(client, Map.of());
    }

    DataPlaneClient(RestClient defaultClient, Map<String, RestClient> regionClients) {
        this.defaultClient = defaultClient;
        this.regionClients = Map.copyOf(regionClients);
    }

    RestClient clientFor(UUID regionId) {
        if (regionId == null) {
            return defaultClient;
        }
        return regionClients.getOrDefault(regionId.toString(), defaultClient);
    }

    public DataPlanePage<DeviceSummary> listDevices(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            int page,
            int pageSize,
            String status,
            String keyword) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/devices")
                            .queryParam("page", normalizePage(page))
                            .queryParam("pageSize", normalizePageSize(pageSize));
                    if (StringUtils.hasText(status)) {
                        builder.queryParam("status", status.trim());
                    }
                    if (StringUtils.hasText(keyword)) {
                        builder.queryParam("keyword", keyword.trim());
                    }
                    return builder.build();
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<DataPlanePage<DeviceSummary>>() {}));
    }

    public DataPlanePage<ComplianceResult> listComplianceResults(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            int page,
            int pageSize,
            String verdict,
            String riskLevel) {
        return listComplianceResults(
                context, tenantId, regionId, page, pageSize, verdict, riskLevel, null, null, null, null);
    }

    public DataPlanePage<ComplianceResult> listComplianceResults(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            int page,
            int pageSize,
            String verdict,
            String riskLevel,
            String deviceIdHash,
            String ruleId,
            Instant startTime,
            Instant endTime) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/compliance-results")
                            .queryParam("page", page)
                            .queryParam("pageSize", pageSize);
                    queryParam(builder, "verdict", verdict);
                    queryParam(builder, "riskLevel", riskLevel);
                    queryParam(builder, "deviceIdHash", deviceIdHash);
                    queryParam(builder, "ruleId", ruleId);
                    if (startTime != null) {
                        builder.queryParam("startTime", startTime);
                    }
                    if (endTime != null) {
                        builder.queryParam("endTime", endTime);
                    }
                    return builder.build();
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<DataPlanePage<ComplianceResult>>() {}));
    }

    public ComplianceResult getComplianceResult(
            TenantContext context, UUID tenantId, UUID regionId, String resultId) {
        return execute(() -> clientFor(regionId).get()
                .uri("/api/v1/compliance-results/{resultId}", resultId)
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(ComplianceResult.class));
    }

    /**
     * 区域联邦聚合查询：只传聚合过滤条件，仅接收聚合结果，明细不出域（FR-GOV-07）。
     */
    public FederationAggregate queryFederation(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String verdict,
            String riskLevel,
            String ruleId,
            Instant startTime,
            Instant endTime) {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("tenantId", tenantId.toString());
        body.put("regionId", regionId.toString());
        if (StringUtils.hasText(verdict)) {
            body.put("verdict", verdict.trim());
        }
        if (StringUtils.hasText(riskLevel)) {
            body.put("riskLevel", riskLevel.trim());
        }
        if (StringUtils.hasText(ruleId)) {
            body.put("ruleId", ruleId.trim());
        }
        if (startTime != null) {
            body.put("startTime", startTime.toString());
        }
        if (endTime != null) {
            body.put("endTime", endTime.toString());
        }
        return execute(() -> clientFor(regionId).post()
                .uri("/api/v1/federation/query")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(FederationAggregate.class));
    }

    private static void queryParam(
            org.springframework.web.util.UriBuilder builder, String name, String value) {
        if (StringUtils.hasText(value)) {
            builder.queryParam(name, value.trim());
        }
    }

    public DataPlanePage<ActionItem> listActions(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            int page,
            int pageSize,
            String state) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/actions")
                            .queryParam("page", normalizePage(page))
                            .queryParam("pageSize", normalizePageSize(pageSize));
                    if (StringUtils.hasText(state)) {
                        builder.queryParam("state", state.trim());
                    }
                    return builder.build();
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<DataPlanePage<ActionItem>>() {}));
    }

    public ActionItem approveAction(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String actionId,
            boolean approved,
            String note,
            String validUntil,
            String changeTicket) {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("approved", approved);
        body.put("note", note);
        if (StringUtils.hasText(validUntil)) {
            body.put("validUntil", validUntil.trim());
        }
        if (StringUtils.hasText(changeTicket)) {
            body.put("changeTicket", changeTicket.trim());
        }
        return execute(() -> clientFor(regionId).post()
                .uri(builder -> builder
                        .path("/api/v1/actions/{actionId}:approve")
                        .build(actionId))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(ActionItem.class));
    }

    public DataPlanePage<AlertItem> listAlerts(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            int page,
            int pageSize,
            String state,
            String level,
            String source) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/alerts")
                            .queryParam("page", normalizePage(page))
                            .queryParam("pageSize", normalizePageSize(pageSize));
                    queryParam(builder, "state", state);
                    queryParam(builder, "level", level);
                    queryParam(builder, "source", source);
                    return builder.build();
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<DataPlanePage<AlertItem>>() {}));
    }

    public AlertItem getAlert(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String alertId) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> builder.path("/api/v1/alerts/{alertId}").build(alertId))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(AlertItem.class));
    }

    public AlertItem transitionAlert(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String alertId,
            String action,
            String note) {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("note", note);
        return execute(() -> clientFor(regionId).post()
                .uri(builder -> builder
                        .path("/api/v1/alerts/{alertId}:" + action)
                        .build(alertId))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(AlertItem.class));
    }

    public DataPlanePage<RegionAuditRecord> listAuditRecords(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            int page,
            int pageSize,
            String actor,
            String action,
            String resource,
            String traceId,
            String deviceIdHash,
            Instant from,
            Instant to) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/audit-records")
                            .queryParam("page", normalizePage(page))
                            .queryParam("pageSize", normalizePageSize(pageSize));
                    queryParam(builder, "actor", actor);
                    queryParam(builder, "action", action);
                    queryParam(builder, "resource", resource);
                    queryParam(builder, "traceId", traceId);
                    queryParam(builder, "deviceIdHash", deviceIdHash);
                    if (from != null) {
                        builder.queryParam("from", from);
                    }
                    if (to != null) {
                        builder.queryParam("to", to);
                    }
                    return builder.build();
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<DataPlanePage<RegionAuditRecord>>() {}));
    }

    public RegionAuditChainVerification verifyAuditChain(
            TenantContext context, UUID tenantId, UUID regionId) {
        return execute(() -> clientFor(regionId).get()
                .uri("/api/v1/audit-records:verify")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(RegionAuditChainVerification.class));
    }

    /**
     * 读取单个 L3 明文字段。调用方必须先完成 device:sensitive:read 授权并写入审计。
     */
    public SensitiveValue getDeviceSensitive(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String deviceIdHash,
            String field) {
        String normalizedField = field == null ? "" : field.trim().toLowerCase();
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> builder
                        .path("/api/v1/devices/{deviceIdHash}/sensitive")
                        .queryParam("field", normalizedField)
                        .build(deviceIdHash))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(SensitiveValue.class));
    }

    public Map<String, Object> getHealth(TenantContext context, UUID tenantId, UUID regionId) {
        return getMap("/api/v1/health", context, tenantId, regionId);
    }

    public Map<String, Object> getIngestStats(TenantContext context, UUID tenantId, UUID regionId) {
        return getMap("/api/v1/ingest/stats", context, tenantId, regionId);
    }

    public Map<String, Object> getDetectionStats(
            TenantContext context, UUID tenantId, UUID regionId) {
        return getMap("/api/v1/detection/stats", context, tenantId, regionId);
    }

    public Map<String, Object> getEnforcementStats(
            TenantContext context, UUID tenantId, UUID regionId) {
        return getMap("/api/v1/enforcement/stats", context, tenantId, regionId);
    }

    public Map<String, Object> getMetrics(TenantContext context, UUID tenantId, UUID regionId) {
        return getMap("/api/v1/metrics", context, tenantId, regionId);
    }

    private Map<String, Object> getMap(String path, TenantContext context, UUID tenantId, UUID regionId) {
        return execute(() -> clientFor(regionId).get()
                .uri(path)
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    /**
     * 触发数据面演示旅程。422 仍返回报告正文，供门户展示预期失败详情。
     */
    public Map<String, Object> runDemoJourney(
            TenantContext context, UUID tenantId, UUID regionId, String failure) {
        try {
            Map<String, Object> body = clientFor(regionId).post()
                    .uri(builder -> {
                        builder.path("/api/v1/demo/journey");
                        if (StringUtils.hasText(failure)) {
                            builder.queryParam("failure", failure.trim());
                        }
                        return builder.build();
                    })
                    .headers(headers -> applyContext(headers, context, tenantId, regionId))
                    .retrieve()
                    .body(new ParameterizedTypeReference<Map<String, Object>>() {});
            if (body == null) {
                throw new BffUpstreamException(
                        HttpStatus.SERVICE_UNAVAILABLE, "DEP_503", "区域数据面返回空响应");
            }
            return body;
        } catch (RestClientResponseException ex) {
            if (ex.getStatusCode().value() == 422) {
                try {
                    @SuppressWarnings("unchecked")
                    Map<String, Object> parsed =
                            JSON.readValue(ex.getResponseBodyAsString(), Map.class);
                    return parsed;
                } catch (Exception parseError) {
                    throw new BffUpstreamException(
                            HttpStatus.SERVICE_UNAVAILABLE, "DEP_503", "区域数据面返回无法解析");
                }
            }
            if (ex.getStatusCode().value() == 408 || ex.getStatusCode().value() == 504) {
                throw new BffUpstreamException(
                        HttpStatus.GATEWAY_TIMEOUT, "TIMEOUT_504", "区域数据面查询超时");
            }
            throw new BffUpstreamException(
                    HttpStatus.SERVICE_UNAVAILABLE,
                    "DEP_503",
                    "区域数据面请求失败（HTTP " + ex.getStatusCode().value() + "）");
        } catch (ResourceAccessException ex) {
            throw new BffUpstreamException(
                    HttpStatus.GATEWAY_TIMEOUT, "TIMEOUT_504", "区域数据面不可达或超时");
        }
    }

    private static void applyContext(
            HttpHeaders headers, TenantContext context, UUID tenantId, UUID regionId) {
        headers.set("X-Tenant-Id", tenantId.toString());
        headers.set("X-Region-Id", regionId.toString());
        headers.set("X-User-Id", context.userId());
        headers.set("X-Request-Id", context.requestId());
        String roles = context.roles().stream()
                .map(Enum::name)
                .sorted()
                .collect(Collectors.joining(","));
        if (!roles.isEmpty()) {
            headers.set("X-Roles", roles);
        }
    }

    private static <T> T execute(Supplier<T> call) {
        try {
            T body = call.get();
            if (body == null) {
                throw new BffUpstreamException(
                        HttpStatus.SERVICE_UNAVAILABLE, "DEP_503", "区域数据面返回空响应");
            }
            return body;
        } catch (RestClientResponseException ex) {
            int status = ex.getStatusCode().value();
            if (status == 404) {
                throw new BffUpstreamException(HttpStatus.NOT_FOUND, "RES_404", "请求的资源不存在");
            }
            if (status == 403) {
                throw new BffUpstreamException(HttpStatus.FORBIDDEN, "AUTHZ_403", "下游拒绝访问");
            }
            if (status == 409) {
                throw new BffUpstreamException(HttpStatus.CONFLICT, "CONFLICT_409", "下游状态冲突");
            }
            if (status == 400 || status == 422) {
                throw new BffUpstreamException(
                        HttpStatus.valueOf(422), "VAL_422", "下游请求参数校验失败");
            }
            if (status == 408 || status == 504) {
                throw new BffUpstreamException(
                        HttpStatus.GATEWAY_TIMEOUT, "TIMEOUT_504", "区域数据面查询超时");
            }
            throw new BffUpstreamException(
                    HttpStatus.SERVICE_UNAVAILABLE, "DEP_503", "区域数据面请求失败（HTTP " + status + "）");
        } catch (ResourceAccessException ex) {
            throw new BffUpstreamException(
                    HttpStatus.GATEWAY_TIMEOUT, "TIMEOUT_504", "区域数据面不可达或超时");
        }
    }

    private static int normalizePage(int page) {
        return Math.max(page, 1);
    }

    private static int normalizePageSize(int pageSize) {
        if (pageSize < 1) {
            return 20;
        }
        return Math.min(pageSize, MAX_PAGE_SIZE);
    }

    /** 数据面统一分页响应。 */
    public record DataPlanePage<T>(List<T> items, int page, int pageSize, long total) {}

    public record DeviceSummary(
            String deviceIdHash,
            String hostnameMasked,
            String ipMasked,
            String status,
            String riskLevel,
            Instant lastSeenAt) {}

    public record ComplianceResult(
            String resultId,
            String tenantId,
            String regionId,
            String deviceIdHash,
            String verdict,
            String riskLevel,
            String ruleId,
            String ruleVersion,
            List<String> matchedEvidence,
            Instant evaluatedAt) {}

    public record SensitiveValue(String deviceIdHash, String field, String value) {}

    public record RiskLevelCount(String riskLevel, long count) {}

    public record RuleAggregate(String ruleId, String ruleVersion, long count, long failCount) {}

    public record FederationAggregate(
            String tenantId,
            String regionId,
            long total,
            long pass,
            long fail,
            long unknown,
            List<RiskLevelCount> byRiskLevel,
            List<RuleAggregate> byRule) {}

    @JsonInclude(JsonInclude.Include.NON_NULL)
    public record AlertItem(
            String alertId,
            String tenantId,
            String regionId,
            String source,
            String kind,
            String level,
            String state,
            String title,
            String message,
            String deviceIdHash,
            String ruleId,
            String commandId,
            int occurrences,
            String owner,
            String acknowledgedBy,
            Instant acknowledgedAt,
            String escalatedBy,
            Instant escalatedAt,
            int escalationCount,
            String resolvedBy,
            Instant resolvedAt,
            String closedBy,
            Instant closedAt,
            Instant firstSeenAt,
            Instant lastSeenAt,
            Instant createdAt,
            Instant updatedAt,
            int version,
            List<AlertEventItem> events) {}

    @JsonInclude(JsonInclude.Include.NON_NULL)
    public record AlertEventItem(
            String eventId,
            String type,
            String fromState,
            String toState,
            String actor,
            String note,
            Instant occurredAt,
            String traceId) {}

    @JsonInclude(JsonInclude.Include.NON_NULL)
    public record ActionItem(
            String actionId,
            String tenantId,
            String regionId,
            String deviceIdHash,
            String actionType,
            String target,
            String state,
            String commandId,
            String ruleVersion,
            String rollbackState,
            Instant createdAt,
            Instant updatedAt,
            Boolean requireApproval,
            String approvalState,
            Integer requiredApprovals,
            Instant approvalExpiresAt,
            String approvedBy,
            Instant approvedAt,
            String approvalNote,
            Instant effectiveFrom,
            Instant effectiveUntil,
            List<ActionApprovalEntry> approvals) {}

    @JsonInclude(JsonInclude.Include.NON_NULL)
    public record ActionApprovalEntry(
            String approver,
            String decision,
            String note,
            String changeTicket,
            boolean singleOperator,
            Instant decidedAt) {}

    public record RegionAuditRecord(
            String id,
            String tenantId,
            String regionId,
            String chainScope,
            long sequence,
            String actor,
            String action,
            String resource,
            tools.jackson.databind.JsonNode beforeState,
            tools.jackson.databind.JsonNode afterState,
            String result,
            String traceId,
            String previousHash,
            String hash,
            Instant occurredAt) {}

    public record RegionAuditChainVerification(
            boolean valid,
            String chainScope,
            long length,
            String rootHash,
            List<String> problems) {}
}
