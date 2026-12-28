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
    private final RestClient longDefaultClient;
    private final Map<String, RestClient> longRegionClients;

    public DataPlaneClient(String baseUrl) {
        this(baseUrl, "", 1_000, 3_000, 30_000);
    }

    @Autowired
    DataPlaneClient(
            @Value("${app.data-plane.url:http://localhost:8081}") String baseUrl,
            @Value("${app.data-plane.routes:}") String routes,
            @Value("${app.data-plane.connect-timeout-ms:1000}") int connectTimeoutMillis,
            @Value("${app.data-plane.read-timeout-ms:3000}") int readTimeoutMillis,
            @Value("${app.data-plane.long-read-timeout-ms:30000}") int longReadTimeoutMillis) {
        this(
                buildClient(baseUrl, connectTimeoutMillis, readTimeoutMillis),
                buildRegionClients(routes, connectTimeoutMillis, readTimeoutMillis),
                buildClient(baseUrl, connectTimeoutMillis, longReadTimeoutMillis),
                buildRegionClients(routes, connectTimeoutMillis, longReadTimeoutMillis));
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
        this(defaultClient, regionClients, defaultClient, regionClients);
    }

    DataPlaneClient(
            RestClient defaultClient,
            Map<String, RestClient> regionClients,
            RestClient longDefaultClient,
            Map<String, RestClient> longRegionClients) {
        this.defaultClient = defaultClient;
        this.regionClients = Map.copyOf(regionClients);
        this.longDefaultClient = longDefaultClient;
        this.longRegionClients = Map.copyOf(longRegionClients);
    }

    RestClient clientFor(UUID regionId) {
        if (regionId == null) {
            return defaultClient;
        }
        return regionClients.getOrDefault(regionId.toString(), defaultClient);
    }

    RestClient longClientFor(UUID regionId) {
        if (regionId == null) {
            return longDefaultClient;
        }
        return longRegionClients.getOrDefault(regionId.toString(), longDefaultClient);
    }

    public DataPlanePage<DeviceSummary> listDevices(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            int page,
            int pageSize,
            String status,
            String keyword) {
        return listDevices(context, tenantId, regionId, page, pageSize, status, keyword, null);
    }

    public DataPlanePage<DeviceSummary> listDevices(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            int page,
            int pageSize,
            String status,
            String keyword,
            String deviceGroup) {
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
                    queryParam(builder, "deviceGroup", deviceGroup);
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
        return listComplianceResults(
                context,
                tenantId,
                regionId,
                page,
                pageSize,
                verdict,
                riskLevel,
                deviceIdHash,
                ruleId,
                startTime,
                endTime,
                null);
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
            Instant endTime,
            String deviceGroup) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/compliance-results")
                            .queryParam("page", page)
                            .queryParam("pageSize", pageSize);
                    queryParam(builder, "verdict", verdict);
                    queryParam(builder, "riskLevel", riskLevel);
                    queryParam(builder, "deviceIdHash", deviceIdHash);
                    queryParam(builder, "ruleId", ruleId);
                    queryParam(builder, "deviceGroup", deviceGroup);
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

    /** 标记检测结果为独立误报（UC-05），由区域数据面完成复核记录、名单解封、样例与改进项。 */
    public Map<String, Object> markFalsePositive(
            TenantContext context, UUID tenantId, UUID regionId, Map<String, Object> body) {
        return execute(() -> clientFor(regionId).post()
                .uri("/api/v1/false-positives")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    /** 分页查询误报复核记录。 */
    public Map<String, Object> listFalsePositives(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            int page,
            int pageSize,
            String resultId,
            String ruleId,
            String category) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/false-positives")
                            .queryParam("page", normalizePage(page))
                            .queryParam("pageSize", normalizePageSize(pageSize));
                    queryParam(builder, "resultId", resultId);
                    queryParam(builder, "ruleId", ruleId);
                    queryParam(builder, "category", category);
                    return builder.build();
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    /** 分页查询规则样例库（误报复核反馈）。 */
    public Map<String, Object> listFalsePositiveSamples(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            int page,
            int pageSize,
            String ruleId,
            String resultId) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/false-positive-samples")
                            .queryParam("page", normalizePage(page))
                            .queryParam("pageSize", normalizePageSize(pageSize));
                    queryParam(builder, "ruleId", ruleId);
                    queryParam(builder, "resultId", resultId);
                    return builder.build();
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    /** 分页查询误报复核生成的改进项。 */
    public Map<String, Object> listImprovementItems(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            int page,
            int pageSize,
            String ruleId,
            String status) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/improvement-items")
                            .queryParam("page", normalizePage(page))
                            .queryParam("pageSize", normalizePageSize(pageSize));
                    queryParam(builder, "ruleId", ruleId);
                    queryParam(builder, "status", status);
                    return builder.build();
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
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

    /**
     * 区域联邦设备级脱敏下钻：查询下推到目标区域，仅返回脱敏字段，中心不落明细（FR-GOV-07）。
     */
    public FederationDevicePage queryFederationDevices(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            Map<String, Object> body) {
        Map<String, Object> payload = new LinkedHashMap<>(body);
        payload.put("tenantId", tenantId.toString());
        payload.put("regionId", regionId.toString());
        return execute(() -> clientFor(regionId).post()
                .uri("/api/v1/federation/devices")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(payload)
                .retrieve()
                .body(FederationDevicePage.class));
    }

    public Map<String, Object> listLists(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            int page,
            int pageSize,
            String state,
            String name) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/lists")
                            .queryParam("page", normalizePage(page))
                            .queryParam("pageSize", normalizePageSize(pageSize));
                    queryParam(builder, "state", state);
                    queryParam(builder, "name", name);
                    return builder.build();
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> getList(
            TenantContext context, UUID tenantId, UUID regionId, String listId) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> builder.path("/api/v1/lists/{listId}").build(listId))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> listListEntries(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String listId,
            int page,
            int pageSize,
            String state) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/lists/{listId}/entries")
                            .queryParam("page", normalizePage(page))
                            .queryParam("pageSize", normalizePageSize(pageSize));
                    queryParam(builder, "state", state);
                    return builder.build(listId);
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public String exportListEntries(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String listId,
            String state) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/lists/{listId}/export");
                    queryParam(builder, "state", state);
                    return builder.build(listId);
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .accept(MediaType.parseMediaType("text/csv"))
                .retrieve()
                .body(String.class));
    }

    public Map<String, Object> createList(
            TenantContext context, UUID tenantId, UUID regionId, Map<String, Object> body) {
        return postMap("/api/v1/lists", List.of(), context, tenantId, regionId, body);
    }

    public Map<String, Object> batchListEntries(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String listId,
            Map<String, Object> body) {
        return postMap(
                "/api/v1/lists/{listId}/entries:batch",
                List.of(listId),
                context,
                tenantId,
                regionId,
                body);
    }

    public Map<String, Object> importListEntries(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String listId,
            Map<String, Object> body) {
        return postMap(
                "/api/v1/lists/{listId}/entries:import",
                List.of(listId),
                context,
                tenantId,
                regionId,
                body);
    }

    public Map<String, Object> unblockListEntry(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String listId,
            Map<String, Object> body) {
        return postMap(
                "/api/v1/lists/{listId}/entries:unblock",
                List.of(listId),
                context,
                tenantId,
                regionId,
                body);
    }

    public Map<String, Object> revokeListEntries(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String listId,
            Map<String, Object> body) {
        return postMap(
                "/api/v1/lists/{listId}/entries:revoke",
                List.of(listId),
                context,
                tenantId,
                regionId,
                body);
    }

    public Map<String, Object> rotateListDek(
            TenantContext context, UUID tenantId, UUID regionId, String listId) {
        return postMap(
                "/api/v1/lists/{listId}/dek:rotate",
                List.of(listId),
                context,
                tenantId,
                regionId,
                null);
    }

    public Map<String, Object> reclaimLists(
            TenantContext context, UUID tenantId, UUID regionId) {
        return postMap("/api/v1/lists:reclaim", List.of(), context, tenantId, regionId, null);
    }

    public Map<String, Object> getAutonomyStatus(
            TenantContext context, UUID tenantId, UUID regionId) {
        return execute(() -> clientFor(regionId).get()
                .uri("/api/v1/autonomy/status")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> reconcileAutonomy(
            TenantContext context, UUID tenantId, UUID regionId) {
        return postMap("/api/v1/autonomy/reconcile", List.of(), context, tenantId, regionId, null);
    }

    public Map<String, Object> confirmAutonomyConflict(
            TenantContext context, UUID tenantId, UUID regionId, String ruleId) {
        return postMap(
                "/api/v1/autonomy/conflicts/{ruleId}:confirm",
                List.of(ruleId),
                context,
                tenantId,
                regionId,
                null);
    }

    public String exportAutonomyDiff(
            TenantContext context, UUID tenantId, UUID regionId) {
        return execute(() -> clientFor(regionId).get()
                .uri("/api/v1/autonomy/diff")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .accept(MediaType.parseMediaType("text/csv"))
                .retrieve()
                .body(String.class));
    }

    private Map<String, Object> postMap(
            String pathTemplate,
            List<String> pathVariables,
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            Map<String, Object> body) {
        return execute(() -> {
            RestClient.RequestBodySpec request = clientFor(regionId).post()
                    .uri(builder -> builder.path(pathTemplate).build(pathVariables.toArray()))
                    .headers(headers -> applyContext(headers, context, tenantId, regionId));
            if (body != null) {
                request = request.contentType(MediaType.APPLICATION_JSON).body(body);
            }
            return request.retrieve()
                    .body(new ParameterizedTypeReference<Map<String, Object>>() {});
        });
    }

    private Map<String, Object> patchMap(
            String pathTemplate,
            List<String> pathVariables,
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            Map<String, Object> body) {
        return execute(() -> {
            RestClient.RequestBodySpec request = clientFor(regionId).patch()
                    .uri(builder -> builder.path(pathTemplate).build(pathVariables.toArray()))
                    .headers(headers -> applyContext(headers, context, tenantId, regionId));
            if (body != null) {
                request = request.contentType(MediaType.APPLICATION_JSON).body(body);
            }
            return request.retrieve()
                    .body(new ParameterizedTypeReference<Map<String, Object>>() {});
        });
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
        return listActions(context, tenantId, regionId, page, pageSize, state, null);
    }

    public DataPlanePage<ActionItem> listActions(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            int page,
            int pageSize,
            String state,
            String deviceGroup) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/actions")
                            .queryParam("page", normalizePage(page))
                            .queryParam("pageSize", normalizePageSize(pageSize));
                    if (StringUtils.hasText(state)) {
                        builder.queryParam("state", state.trim());
                    }
                    queryParam(builder, "deviceGroup", deviceGroup);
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
        return listAlerts(context, tenantId, regionId, page, pageSize, state, level, source, null);
    }

    public DataPlanePage<AlertItem> listAlerts(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            int page,
            int pageSize,
            String state,
            String level,
            String source,
            String deviceGroup) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/alerts")
                            .queryParam("page", normalizePage(page))
                            .queryParam("pageSize", normalizePageSize(pageSize));
                    queryParam(builder, "state", state);
                    queryParam(builder, "level", level);
                    queryParam(builder, "source", source);
                    queryParam(builder, "deviceGroup", deviceGroup);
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

    public Map<String, Object> listAlertMaintenanceWindows(
            TenantContext context, UUID tenantId, UUID regionId) {
        return execute(() -> clientFor(regionId).get()
                .uri("/api/v1/alert-maintenance-windows")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> createAlertMaintenanceWindow(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            Map<String, Object> body) {
        return execute(() -> clientFor(regionId).post()
                .uri("/api/v1/alert-maintenance-windows")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> deleteAlertMaintenanceWindow(
            TenantContext context, UUID tenantId, UUID regionId, String windowId) {
        return execute(() -> clientFor(regionId).delete()
                .uri(builder -> builder
                        .path("/api/v1/alert-maintenance-windows/{windowId}")
                        .build(windowId))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> listAlertSuppressionRules(
            TenantContext context, UUID tenantId, UUID regionId) {
        return execute(() -> clientFor(regionId).get()
                .uri("/api/v1/alert-suppression-rules")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> createAlertSuppressionRule(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            Map<String, Object> body) {
        return execute(() -> clientFor(regionId).post()
                .uri("/api/v1/alert-suppression-rules")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> deleteAlertSuppressionRule(
            TenantContext context, UUID tenantId, UUID regionId, String suppressionId) {
        return execute(() -> clientFor(regionId).delete()
                .uri(builder -> builder
                        .path("/api/v1/alert-suppression-rules/{suppressionId}")
                        .build(suppressionId))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    /** 区域统一告警中心记录/恢复平台 SLO 告警（内部系统身份，固定 ADMIN 角色与审计主体）。 */
    public Map<String, Object> recordPlatformAlert(
            TenantContext context, UUID tenantId, UUID regionId, Map<String, Object> body) {
        String requestId = context.requestId() == null || context.requestId().isBlank()
                ? "slo-evaluator"
                : context.requestId();
        return execute(() -> clientFor(regionId).post()
                .uri("/api/v1/alerts:record")
                .headers(headers -> {
                    headers.set("X-Tenant-Id", tenantId.toString());
                    headers.set("X-Region-Id", regionId.toString());
                    headers.set("X-User-Id", "slo-evaluator");
                    headers.set("X-Request-Id", requestId);
                    headers.set("X-Roles", "ADMIN");
                })
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> listDatasources(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            int page,
            int pageSize,
            String protocol,
            String mode,
            Boolean enabled,
            String name) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/datasources")
                            .queryParam("page", normalizePage(page))
                            .queryParam("pageSize", normalizePageSize(pageSize));
                    queryParam(builder, "protocol", protocol);
                    queryParam(builder, "mode", mode);
                    queryParam(builder, "name", name);
                    if (enabled != null) {
                        builder.queryParam("enabled", enabled);
                    }
                    return builder.build();
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> createDatasource(
            TenantContext context, UUID tenantId, UUID regionId, Map<String, Object> body) {
        return postMap("/api/v1/datasources", List.of(), context, tenantId, regionId, body);
    }

    public Map<String, Object> getDatasource(
            TenantContext context, UUID tenantId, UUID regionId, String datasourceId) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> builder.path("/api/v1/datasources/{datasourceId}").build(datasourceId))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> updateDatasource(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String datasourceId,
            Map<String, Object> body) {
        return patchMap(
                "/api/v1/datasources/{datasourceId}",
                List.of(datasourceId),
                context,
                tenantId,
                regionId,
                body);
    }

    public Map<String, Object> testDatasource(
            TenantContext context, UUID tenantId, UUID regionId, String datasourceId) {
        return postMap(
                "/api/v1/datasources/{datasourceId}/test",
                List.of(datasourceId),
                context,
                tenantId,
                regionId,
                null);
    }

    public Map<String, Object> listDatasourceTasks(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String datasourceId,
            int page,
            int pageSize) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/datasources/{datasourceId}/tasks")
                            .queryParam("page", normalizePage(page))
                            .queryParam("pageSize", normalizePageSize(pageSize));
                    return builder.build(datasourceId);
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> createTask(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String datasourceId,
            Map<String, Object> body) {
        return postMap(
                "/api/v1/datasources/{datasourceId}/tasks",
                List.of(datasourceId),
                context,
                tenantId,
                regionId,
                body);
    }

    public Map<String, Object> getTask(
            TenantContext context, UUID tenantId, UUID regionId, String taskId) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> builder.path("/api/v1/tasks/{taskId}").build(taskId))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> updateTask(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String taskId,
            Map<String, Object> body) {
        return patchMap(
                "/api/v1/tasks/{taskId}", List.of(taskId), context, tenantId, regionId, body);
    }

    public Map<String, Object> runTask(
            TenantContext context, UUID tenantId, UUID regionId, String taskId) {
        return postMap(
                "/api/v1/tasks/{taskId}:run",
                List.of(taskId),
                context,
                tenantId,
                regionId,
                null);
    }

    public Map<String, Object> listTaskRuns(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String taskId,
            int page,
            int pageSize,
            String status) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/tasks/{taskId}/runs")
                            .queryParam("page", normalizePage(page))
                            .queryParam("pageSize", normalizePageSize(pageSize));
                    queryParam(builder, "status", status);
                    return builder.build(taskId);
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> retryTaskRun(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String taskId,
            String runId) {
        return postMap(
                "/api/v1/tasks/{taskId}/runs/{runId}:retry",
                List.of(taskId, runId),
                context,
                tenantId,
                regionId,
                null);
    }

    public Map<String, Object> listDeadLetters(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            int limit,
            int offset,
            String sourceId,
            String replayState) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/ingest/dead-letters")
                            .queryParam("limit", limit)
                            .queryParam("offset", offset);
                    queryParam(builder, "sourceId", sourceId);
                    queryParam(builder, "replayState", replayState);
                    return builder.build();
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> getDeadLetter(
            TenantContext context, UUID tenantId, UUID regionId, String eventId) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> builder
                        .path("/api/v1/ingest/dead-letters/{eventId}")
                        .build(eventId))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> replayDeadLetter(
            TenantContext context, UUID tenantId, UUID regionId, String eventId) {
        return postMap(
                "/api/v1/ingest/dead-letters/{eventId}:replay",
                List.of(eventId),
                context,
                tenantId,
                regionId,
                null);
    }

    public Map<String, Object> extractRuleSamples(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            Map<String, Object> body) {
        return execute(() -> clientFor(regionId).post()
                .uri("/api/v1/rule-samples:extract")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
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
            String decision,
            String keyword,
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
                    queryParam(builder, "decision", decision);
                    queryParam(builder, "keyword", keyword);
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
        return listAuditRecords(
                context,
                tenantId,
                regionId,
                page,
                pageSize,
                actor,
                action,
                resource,
                traceId,
                deviceIdHash,
                null,
                null,
                from,
                to);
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
     * 区域合规运营报表聚合（M3-08）：仅返回聚合指标与规则维度，不返回设备/IP/MAC/主机名等明细。
     */
    public ComplianceReport getComplianceReport(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            Instant from,
            Instant to,
            String timezone,
            String ruleId) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/reports/compliance");
                    if (from != null) {
                        builder.queryParam("from", from);
                    }
                    if (to != null) {
                        builder.queryParam("to", to);
                    }
                    queryParam(builder, "timezone", timezone);
                    queryParam(builder, "ruleId", ruleId);
                    return builder.build();
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(ComplianceReport.class));
    }

    public AdmissionStatus getAdmissionStatus(
            TenantContext context, UUID tenantId, UUID regionId) {
        return execute(() -> clientFor(regionId).get()
                .uri("/api/v1/admission/status")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(AdmissionStatus.class));
    }

    public AdmissionSessionView getAdmissionSession(
            TenantContext context, UUID tenantId, UUID regionId, String deviceIdHash) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> builder
                        .path("/api/v1/admission/sessions/{deviceIdHash}")
                        .build(deviceIdHash))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(AdmissionSessionView.class));
    }

    public AdmissionRestoreResult restoreAdmissionSession(
            TenantContext context, UUID tenantId, UUID regionId, String deviceIdHash) {
        return execute(() -> clientFor(regionId).post()
                .uri(builder -> builder
                        .path("/api/v1/admission/sessions/{deviceIdHash}/restore")
                        .build(deviceIdHash))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(AdmissionRestoreResult.class));
    }

    public AdmissionEventResult ingestAdmissionEvent(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            Map<String, Object> body) {
        return execute(() -> clientFor(regionId).post()
                .uri("/api/v1/admission/events")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(AdmissionEventResult.class));
    }

    public Map<String, Object> listAuditArchives(
            TenantContext context, UUID tenantId, UUID regionId) {
        return getMap("/api/v1/audit-archives", context, tenantId, regionId);
    }

    public Map<String, Object> runAuditArchive(
            TenantContext context, UUID tenantId, UUID regionId) {
        // 归档/锚定可能写入 WORM 并上报控制面，使用独立长超时客户端避免与内部调用形成等时超时竞态。
        return execute(() -> longClientFor(regionId).post()
                .uri("/api/v1/audit-archives:run")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> verifyAuditArchives(
            TenantContext context, UUID tenantId, UUID regionId) {
        return execute(() -> longClientFor(regionId).get()
                .uri("/api/v1/audit-archives:verify")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> deleteExpiredAuditArchives(
            TenantContext context, UUID tenantId, UUID regionId, Map<String, Object> body) {
        return execute(() -> longClientFor(regionId).post()
                .uri("/api/v1/audit-archives:delete")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    public Map<String, Object> listAuditDeletionProofs(
            TenantContext context, UUID tenantId, UUID regionId) {
        return execute(() -> longClientFor(regionId).get()
                .uri("/api/v1/audit-deletion-proofs")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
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

    /** 查询目标设备的 IP/MAC/主机名绑定历史（FR-IDN-04，仅返回 L3 掩码值）。 */
    public Map<String, Object> listDeviceIdentities(
            TenantContext context, UUID tenantId, UUID regionId, String deviceIdHash) {
        Map<String, Object> body = execute(() -> clientFor(regionId).get()
                .uri(builder -> builder
                        .path("/api/v1/devices/{deviceIdHash}/identities")
                        .build(deviceIdHash))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
        return body == null ? Map.of("items", List.of()) : body;
    }

    /** 查询目标设备的合并且拆分记录（FR-IDN-01）。 */
    public Map<String, Object> listDeviceMerges(
            TenantContext context, UUID tenantId, UUID regionId, String targetDeviceIdHash) {
        Map<String, Object> body = execute(() -> clientFor(regionId).get()
                .uri(builder -> builder
                        .path("/api/v1/devices/{deviceIdHash}/merges")
                        .build(targetDeviceIdHash))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
        return body == null ? Map.of("items", List.of()) : body;
    }

    /** 人工合并设备（路径为目标设备摘要，正文含来源设备摘要与原因）。 */
    public Map<String, Object> mergeDevice(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String targetDeviceIdHash,
            Map<String, Object> body) {
        return execute(() -> clientFor(regionId).post()
                .uri(builder -> builder
                        .path("/api/v1/devices/{deviceIdHash}/merge")
                        .build(targetDeviceIdHash))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    /** 拆分已合并设备（路径为目标设备摘要，正文含合并记录 ID 或来源设备摘要与原因）。 */
    public Map<String, Object> splitDevice(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String targetDeviceIdHash,
            Map<String, Object> body) {
        return execute(() -> clientFor(regionId).post()
                .uri(builder -> builder
                        .path("/api/v1/devices/{deviceIdHash}/split")
                        .build(targetDeviceIdHash))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    /** 设备配置快照列表（FR-ENF-07）。 */
    public Map<String, Object> listDeviceConfigSnapshots(
            TenantContext context, UUID tenantId, UUID regionId, String deviceIdHash) {
        Map<String, Object> body = execute(() -> clientFor(regionId).get()
                .uri(builder -> builder
                        .path("/api/v1/devices/{deviceIdHash}/config-snapshots")
                        .build(deviceIdHash))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
        return body == null ? Map.of("items", List.of()) : body;
    }

    /** 抓取设备当前配置快照（FR-ENF-07）。 */
    public Map<String, Object> createDeviceConfigSnapshot(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String deviceIdHash,
            Map<String, Object> body) {
        return execute(() -> clientFor(regionId).post()
                .uri(builder -> builder
                        .path("/api/v1/devices/{deviceIdHash}/config-snapshots")
                        .build(deviceIdHash))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    /** 比对设备配置快照与当前状态或另一快照（FR-ENF-07）。 */
    public Map<String, Object> diffDeviceConfigSnapshot(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String deviceIdHash,
            String snapshotId,
            String against) {
        return execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/devices/{deviceIdHash}/config-snapshots/{snapshotId}/diff")
                            .queryParam("against", StringUtils.hasText(against) ? against.trim() : "current");
                    return builder.build(deviceIdHash, snapshotId);
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    /** 一键恢复设备配置到指定快照（FR-ENF-07）。 */
    public Map<String, Object> restoreDeviceConfigSnapshot(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String deviceIdHash,
            String snapshotId,
            Map<String, Object> body) {
        return execute(() -> clientFor(regionId).post()
                .uri(builder -> builder
                        .path("/api/v1/devices/{deviceIdHash}/config-snapshots/{snapshotId}/restore")
                        .build(deviceIdHash, snapshotId))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    /** 指纹规则列表（FR-IDN-05）。 */
    public Map<String, Object> listFingerprints(
            TenantContext context, UUID tenantId, UUID regionId) {
        Map<String, Object> body = execute(() -> clientFor(regionId).get()
                .uri("/api/v1/fingerprints")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
        return body == null ? Map.of("items", List.of()) : body;
    }

    /** 新增或更新指纹规则（FR-IDN-05）。 */
    public Map<String, Object> upsertFingerprint(
            TenantContext context, UUID tenantId, UUID regionId, Map<String, Object> body) {
        return execute(() -> clientFor(regionId).post()
                .uri("/api/v1/fingerprints")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    /** 指纹库与复核准确率统计（FR-IDN-05）。 */
    public Map<String, Object> getFingerprintAccuracy(
            TenantContext context, UUID tenantId, UUID regionId) {
        return execute(() -> clientFor(regionId).get()
                .uri("/api/v1/fingerprints/accuracy")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    /** 指纹低置信度/误识别复核列表（FR-IDN-05）。 */
    public Map<String, Object> listFingerprintReviews(
            TenantContext context, UUID tenantId, UUID regionId, String status) {
        Map<String, Object> body = execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/fingerprint-reviews");
                    if (StringUtils.hasText(status)) {
                        builder.queryParam("status", status.trim());
                    }
                    return builder.build();
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
        return body == null ? Map.of("items", List.of()) : body;
    }

    /** 人工处理指纹复核记录（FR-IDN-05）。 */
    public Map<String, Object> resolveFingerprintReview(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String reviewId,
            Map<String, Object> body) {
        return execute(() -> clientFor(regionId).post()
                .uri(builder -> builder
                        .path("/api/v1/fingerprint-reviews/{reviewId}/resolve")
                        .build(reviewId))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    /** 跨设备身份冲突待确认队列（FR-IDN-02）。 */
    public Map<String, Object> listIdentityConflicts(
            TenantContext context, UUID tenantId, UUID regionId, String status) {
        Map<String, Object> body = execute(() -> clientFor(regionId).get()
                .uri(builder -> {
                    builder.path("/api/v1/identity-conflicts");
                    if (StringUtils.hasText(status)) {
                        builder.queryParam("status", status.trim());
                    }
                    return builder.build();
                })
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
        return body == null ? Map.of("items", List.of()) : body;
    }

    /** 人工确认或忽略身份冲突（FR-IDN-02）。 */
    public Map<String, Object> resolveIdentityConflict(
            TenantContext context,
            UUID tenantId,
            UUID regionId,
            String conflictId,
            Map<String, Object> body) {
        return execute(() -> clientFor(regionId).post()
                .uri(builder -> builder
                        .path("/api/v1/identity-conflicts/{conflictId}/resolve")
                        .build(conflictId))
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
    }

    /** 区域 IP 池列表与利用率（FR-IDN-04）。 */
    public Map<String, Object> listIPPools(
            TenantContext context, UUID tenantId, UUID regionId) {
        Map<String, Object> body = execute(() -> clientFor(regionId).get()
                .uri("/api/v1/ip-pools")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
        return body == null ? Map.of("items", List.of()) : body;
    }

    /** 创建区域 IP 池（FR-IDN-04）。 */
    public Map<String, Object> createIPPool(
            TenantContext context, UUID tenantId, UUID regionId, Map<String, Object> body) {
        return execute(() -> clientFor(regionId).post()
                .uri("/api/v1/ip-pools")
                .headers(headers -> applyContext(headers, context, tenantId, regionId))
                .contentType(MediaType.APPLICATION_JSON)
                .body(body)
                .retrieve()
                .body(new ParameterizedTypeReference<Map<String, Object>>() {}));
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
        String traceId = context.requestId() == null ? "" : context.requestId().trim();
        if (traceId.matches("[0-9a-f]{32}")) {
            headers.set("X-Trace-Id", traceId);
            headers.set("traceparent", "00-" + traceId + "-0000000000000001-01");
        }
        String roles = context.roles().stream()
                .map(Enum::name)
                .sorted()
                .collect(Collectors.joining(","));
        if (!roles.isEmpty()) {
            headers.set("X-Roles", roles);
        }
        var deviceGroups = context.restrictedDeviceGroups();
        if (!deviceGroups.isEmpty()) {
            headers.set(
                    "X-Device-Groups",
                    deviceGroups.stream().sorted().collect(Collectors.joining(",")));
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

    @JsonInclude(JsonInclude.Include.NON_NULL)
    public record DeviceSummary(
            String deviceIdHash,
            String hostnameMasked,
            String ipMasked,
            String status,
            String riskLevel,
            Instant lastSeenAt,
            String deviceType,
            String vendor,
            String model,
            String osType,
            String osVersion,
            List<Integer> openPorts,
            String deviceGroup) {

        public DeviceSummary(
                String deviceIdHash,
                String hostnameMasked,
                String ipMasked,
                String status,
                String riskLevel,
                Instant lastSeenAt,
                String deviceType,
                String vendor,
                String model,
                String osType,
                String osVersion,
                List<Integer> openPorts) {
            this(deviceIdHash, hostnameMasked, ipMasked, status, riskLevel, lastSeenAt,
                    deviceType, vendor, model, osType, osVersion, openPorts, null);
        }

        public DeviceSummary(
                String deviceIdHash,
                String hostnameMasked,
                String ipMasked,
                String status,
                String riskLevel,
                Instant lastSeenAt) {
            this(deviceIdHash, hostnameMasked, ipMasked, status, riskLevel, lastSeenAt,
                    null, null, null, null, null, null, null);
        }
    }

    @JsonInclude(JsonInclude.Include.NON_NULL)
    public record ComplianceResult(
            String resultId,
            String tenantId,
            String regionId,
            String deviceIdHash,
            String verdict,
            String riskLevel,
            Double riskScore,
            String ruleId,
            String ruleVersion,
            List<String> matchedEvidence,
            Instant evaluatedAt,
            Boolean falsePositive,
            Instant falsePositiveMarkedAt,
            String falsePositiveMarkedBy,
            String falsePositiveReason,
            String falsePositiveCategory,
            String falsePositiveReviewId,
            String deviceGroup) {

        public ComplianceResult(
                String resultId,
                String tenantId,
                String regionId,
                String deviceIdHash,
                String verdict,
                String riskLevel,
                Double riskScore,
                String ruleId,
                String ruleVersion,
                List<String> matchedEvidence,
                Instant evaluatedAt,
                Boolean falsePositive,
                Instant falsePositiveMarkedAt,
                String falsePositiveMarkedBy,
                String falsePositiveReason,
                String falsePositiveCategory,
                String falsePositiveReviewId) {
            this(resultId, tenantId, regionId, deviceIdHash, verdict, riskLevel, riskScore, ruleId,
                    ruleVersion, matchedEvidence, evaluatedAt, falsePositive, falsePositiveMarkedAt,
                    falsePositiveMarkedBy, falsePositiveReason, falsePositiveCategory,
                    falsePositiveReviewId, null);
        }

        public ComplianceResult(
                String resultId,
                String tenantId,
                String regionId,
                String deviceIdHash,
                String verdict,
                String riskLevel,
                String ruleId,
                String ruleVersion,
                List<String> matchedEvidence,
                Instant evaluatedAt) {
            this(resultId, tenantId, regionId, deviceIdHash, verdict, riskLevel, null, ruleId,
                    ruleVersion, matchedEvidence, evaluatedAt, Boolean.FALSE, null, null, null, null, null, null);
        }
    }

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
    public record FederationDevicePage(
            List<Map<String, Object>> items,
            Integer page,
            Integer pageSize,
            Long total,
            String nextCursor) {}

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
            List<AlertEventItem> events,
            String deviceGroup) {

        public AlertItem(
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
                List<AlertEventItem> events) {
            this(
                    alertId,
                    tenantId,
                    regionId,
                    source,
                    kind,
                    level,
                    state,
                    title,
                    message,
                    deviceIdHash,
                    ruleId,
                    commandId,
                    occurrences,
                    owner,
                    acknowledgedBy,
                    acknowledgedAt,
                    escalatedBy,
                    escalatedAt,
                    escalationCount,
                    resolvedBy,
                    resolvedAt,
                    closedBy,
                    closedAt,
                    firstSeenAt,
                    lastSeenAt,
                    createdAt,
                    updatedAt,
                    version,
                    events,
                    null);
        }
    }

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
            List<ActionApprovalEntry> approvals,
            String deviceGroup) {

        public ActionItem(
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
                List<ActionApprovalEntry> approvals) {
            this(
                    actionId,
                    tenantId,
                    regionId,
                    deviceIdHash,
                    actionType,
                    target,
                    state,
                    commandId,
                    ruleVersion,
                    rollbackState,
                    createdAt,
                    updatedAt,
                    requireApproval,
                    approvalState,
                    requiredApprovals,
                    approvalExpiresAt,
                    approvedBy,
                    approvedAt,
                    approvalNote,
                    effectiveFrom,
                    effectiveUntil,
                    approvals,
                    null);
        }
    }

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

    public record ReportMetrics(
            int totalDevices,
            int evaluatedDevices,
            double coverageRate,
            int complianceTotal,
            int pass,
            int fail,
            int unknown,
            double complianceRate,
            int actionTotal,
            int effective,
            int failed,
            int rolledBack,
            int otherActions,
            double enforcementRate,
            double falsePositiveRate,
            int alertTotal,
            int alertOpen,
            int alertResolved,
            int alertClosed) {}

    public record RuleReport(
            String ruleId,
            String ruleVersion,
            int total,
            int pass,
            int fail,
            int unknown,
            double complianceRate,
            int actionTotal,
            int effective,
            int failed,
            int rolledBack,
            double enforcementRate,
            double falsePositiveRate) {}

    public record ComplianceReport(
            String tenantId,
            String regionId,
            Instant from,
            Instant to,
            String fromLocal,
            String toLocal,
            String timezone,
            Instant generatedAt,
            Map<String, String> metricDefinitions,
            ReportMetrics summary,
            List<RuleReport> byRule) {}

    public record AdmissionDHCPLease(
            String state, boolean blocked, String address, Instant leaseUntil) {}

    public record AdmissionSessionView(
            String tenantId,
            String regionId,
            String deviceIdHash,
            String sessionId,
            String method,
            String nasId,
            String state,
            String vlan,
            AdmissionDHCPLease dhcpLease,
            boolean readbackVerified,
            Instant readbackAt,
            Instant updatedAt,
            int revision) {}

    public record AdmissionEventResult(
            boolean accepted,
            boolean replayed,
            String reason,
            AdmissionSessionView session,
            Instant occurredAt) {}

    public record AdmissionRestoreResult(
            boolean restored,
            boolean changed,
            String reason,
            AdmissionSessionView session,
            Instant at) {}

    public record AdmissionRadiusCoAStatus(
            long requests, long acks, long naks, long failures) {}

    public record AdmissionDHCPStatus(
            int leases, int blocked, long forceRenews, long naks) {}

    public record AdmissionStatus(
            boolean enabled,
            String mode,
            String tenantId,
            String regionId,
            String authorizedVlan,
            String quarantineVlan,
            int activeSessions,
            AdmissionRadiusCoAStatus radiusCoa,
            AdmissionDHCPStatus dhcp) {}
}
