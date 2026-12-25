package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyBoolean;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.when;

import com.networknt.schema.Schema;
import com.networknt.schema.SchemaRegistry;
import com.networknt.schema.SpecificationVersion;
import com.tcgp.controlplane.audit.AuditEvent;
import com.tcgp.controlplane.audit.InMemoryAuditSink;
import com.tcgp.controlplane.bff.DataPlaneClient;
import com.tcgp.controlplane.security.Role;
import java.io.IOException;
import java.io.InputStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Instant;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.stream.Stream;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.resttestclient.TestRestTemplate;
import org.springframework.boot.resttestclient.autoconfigure.AutoConfigureTestRestTemplate;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.context.ApplicationContext;
import org.springframework.core.MethodParameter;
import org.springframework.http.HttpEntity;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpMethod;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import org.springframework.test.context.bean.override.mockito.MockitoSpyBean;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMethod;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.ValueConstants;
import org.springframework.web.method.HandlerMethod;
import org.springframework.web.servlet.mvc.method.RequestMappingInfo;
import org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping;
import org.yaml.snakeyaml.Yaml;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ObjectNode;

/** 将真实 Spring 路由与 OpenAPI 对照，并校验实际 HTTP 响应而非仅检查 YAML 自洽。 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@AutoConfigureTestRestTemplate
class ControllerOpenApiContractTest {

    private static final UUID TENANT_ID = UUID.fromString("11111111-1111-4111-8111-111111111111");
    private static final UUID REGION_ID = UUID.fromString("22222222-2222-4222-8222-222222222222");
    private static final ObjectMapper JSON = new ObjectMapper();
    private static final Path OPENAPI_ROOT = locateOpenApiRoot();
    private static final Map<OperationKey, SpecDocument> OPERATION_SPECS = new HashMap<>();

    @Autowired
    private TestRestTemplate restTemplate;

    @Autowired
    private ApplicationContext applicationContext;

    @MockitoSpyBean(name = "auditChainSink")
    private InMemoryAuditSink auditSink;

    @MockitoBean
    private DataPlaneClient dataPlaneClient;

    @BeforeAll
    static void loadOpenApi() throws IOException {
        try (Stream<Path> files = Files.list(OPENAPI_ROOT)) {
            for (Path specPath : files.filter(file -> file.toString().endsWith(".yaml")).sorted().toList()) {
                SpecDocument document = loadDocument(specPath);
                Map<String, Object> paths = map(document.root().get("paths"));
                for (Map.Entry<String, Object> pathEntry : paths.entrySet()) {
                    Map<String, Object> pathItem = map(pathEntry.getValue());
                    for (String method : List.of("get", "post", "put", "patch", "delete")) {
                        if (pathItem.get(method) instanceof Map<?, ?>) {
                            OPERATION_SPECS.put(new OperationKey(method, pathEntry.getKey()), document);
                        }
                    }
                }
            }
        }
    }

    @BeforeEach
    void clearAudit() {
        auditSink.clear();
    }

    @Test
    void activeControllerRoutesParametersAndPaginationConstraintsMatchOpenApi() {
        RequestMappingHandlerMapping mappings = applicationContext.getBean(
                "requestMappingHandlerMapping", RequestMappingHandlerMapping.class);
        int checkedOperations = 0;

        for (Map.Entry<RequestMappingInfo, HandlerMethod> entry : mappings.getHandlerMethods().entrySet()) {
            HandlerMethod handler = entry.getValue();
            if (!handler.getBeanType().getPackageName().equals("com.tcgp.controlplane.api")) {
                continue;
            }
            RequestMappingInfo mapping = entry.getKey();
            Set<String> paths = mapping.getPathPatternsCondition() != null
                    ? mapping.getPathPatternsCondition().getPatternValues()
                    : mapping.getPatternsCondition().getPatterns();
            for (String path : paths) {
                for (RequestMethod method : mapping.getMethodsCondition().getMethods()) {
                    String httpMethod = method.name().toLowerCase();
                    OperationKey key = new OperationKey(httpMethod, path);
                    SpecDocument document = OPERATION_SPECS.get(key);
                    assertThat(document)
                            .as("controller 路由必须登记: %s %s", method, path)
                            .isNotNull();
                    if (document == null) {
                        continue;
                    }
                    Map<String, Object> operation = operation(document, path, httpMethod);
                    Map<String, Map<String, Object>> declared = declaredParameters(document, path, operation);
                    assertQueryAndPathParameters(handler, declared, method + " " + path);
                    checkedOperations++;
                }
            }
        }

        assertThat(checkedOperations).isGreaterThanOrEqualTo(20);
    }

    @Test
    void invalidTypeAndPaginationErrorsMatchTheOpenApiErrorSchema() {
        for (String query : List.of("pageSize=201", "page=not-a-number")) {
            HttpHeaders headers = headers("OPERATOR");
            headers.set("X-Request-Id", "req-contract-422");
            ResponseEntity<String> response = restTemplate.exchange(
                    "/api/v1/devices?" + query,
                    HttpMethod.GET,
                    new HttpEntity<>(headers),
                    String.class);

            assertThat(response.getStatusCode().value()).isEqualTo(422);
            assertThat(JSON.readTree(response.getBody()).get("code").asString()).isEqualTo("VAL_422");
            assertResponseSchema("devices.yaml", "/api/v1/devices", "get", "422", response);
        }
    }

    @Test
    void complianceResultListAndDetailMatchTheOpenApiSchemas() {
        DataPlaneClient.ComplianceResult result = complianceResult("res-contract");
        when(dataPlaneClient.listComplianceResults(
                        any(), any(), any(), anyInt(), anyInt(), any(), any(), any(), any(), any(), any()))
                .thenReturn(new DataPlaneClient.DataPlanePage<>(List.of(result), 1, 20, 1));
        when(dataPlaneClient.getComplianceResult(any(), any(), any(), any())).thenReturn(result);

        ResponseEntity<String> list = get("/api/v1/compliance-results", "OPERATOR");
        assertResponseSchema(
                "compliance-results.yaml", "/api/v1/compliance-results", "get", "200", list);

        ResponseEntity<String> detail = get("/api/v1/compliance-results/res-contract", "OPERATOR");
        assertResponseSchema(
                "compliance-results.yaml",
                "/api/v1/compliance-results/{resultId}",
                "get",
                "200",
                detail);
    }

    @Test
    void federationQueryAggregateMatchesTheOpenApiSchema() {
        when(dataPlaneClient.queryFederation(any(), any(), any(), any(), any(), any(), any(), any()))
                .thenReturn(new DataPlaneClient.FederationAggregate(
                        TENANT_ID.toString(),
                        REGION_ID.toString(),
                        3,
                        1,
                        2,
                        0,
                        List.of(
                                new DataPlaneClient.RiskLevelCount("LOW", 1),
                                new DataPlaneClient.RiskLevelCount("MEDIUM", 0),
                                new DataPlaneClient.RiskLevelCount("HIGH", 1),
                                new DataPlaneClient.RiskLevelCount("CRITICAL", 1)),
                        List.of(new DataPlaneClient.RuleAggregate("R-CONTRACT-001", "v1", 2, 1))));
        ObjectNode query = JSON.createObjectNode();
        query.put("verdict", "FAIL");
        query.put("riskLevel", "HIGH");

        ResponseEntity<String> response =
                post("/api/v1/regions/" + REGION_ID + "/query", query, "contract-federation-1");

        assertResponseSchema(
                "federation.yaml",
                "/api/v1/regions/{regionId}/query",
                "post",
                "200",
                response);
    }

    @Test
    void deviceAndActionPagesMatchTheOpenApiSchemas() {
        when(dataPlaneClient.listDevices(any(), any(), any(), anyInt(), anyInt(), any(), any()))
                .thenReturn(new DataPlaneClient.DataPlanePage<>(
                        List.of(new DataPlaneClient.DeviceSummary(
                                "abc123",
                                "host-***",
                                "192.0.x.x",
                                "BLOCKED",
                                "HIGH",
                                Instant.parse("2026-12-21T00:00:00Z"),
                                "WORKSTATION",
                                "Acme",
                                "Model-X",
                                "linux",
                                "6.1",
                                List.of(22, 443))),
                        1,
                        200,
                        1));
        ResponseEntity<String> devices = get("/api/v1/devices?pageSize=200&status=BLOCKED", "OPERATOR");
        assertResponseSchema("devices.yaml", "/api/v1/devices", "get", "200", devices);

        when(dataPlaneClient.listActions(any(), any(), any(), anyInt(), anyInt(), any()))
                .thenReturn(new DataPlaneClient.DataPlanePage<>(
                        List.of(new DataPlaneClient.ActionItem(
                                "act-contract",
                                TENANT_ID.toString(),
                                REGION_ID.toString(),
                                "abc123",
                                "VLAN_MOVE",
                                "vlan-20",
                                "EFFECTIVE",
                                "cmd-contract",
                                "v1",
                                null,
                                Instant.parse("2026-12-21T00:00:00Z"),
                                Instant.parse("2026-12-21T00:01:00Z"),
                                true,
                                "APPROVED",
                                2,
                                Instant.parse("2026-12-21T00:02:00Z"),
                                "operator-a,operator-b",
                                Instant.parse("2026-12-21T00:01:30Z"),
                                "契约审批通过",
                                Instant.parse("2026-12-21T00:01:30Z"),
                                Instant.parse("2026-12-22T00:01:30Z"),
                                List.of(
                                        new DataPlaneClient.ActionApprovalEntry(
                                                "operator-a",
                                                "APPROVED",
                                                "同意隔离",
                                                "CHG-CONTRACT-001",
                                                true,
                                                Instant.parse("2026-12-21T00:01:10Z")),
                                        new DataPlaneClient.ActionApprovalEntry(
                                                "operator-b",
                                                "APPROVED",
                                                "复核通过",
                                                "",
                                                false,
                                                Instant.parse("2026-12-21T00:01:30Z"))))),
                        1,
                        20,
                        1));
        ResponseEntity<String> actions = get("/api/v1/actions", "OPERATOR");
        assertResponseSchema("actions.yaml", "/api/v1/actions", "get", "200", actions);
    }

    @Test
    void actionApprovalResponseMatchesTheOpenApiSchema() {
        when(dataPlaneClient.approveAction(
                        any(), any(), any(), any(), anyBoolean(), any(), any(), any()))
                .thenReturn(new DataPlaneClient.ActionItem(
                        "act-contract",
                        TENANT_ID.toString(),
                        REGION_ID.toString(),
                        "abc123",
                        "BLOCK",
                        "device",
                        "APPROVED",
                        "cmd-contract",
                        "1",
                        null,
                        Instant.parse("2026-12-21T00:00:00Z"),
                        Instant.parse("2026-12-21T00:01:00Z"),
                        true,
                        "APPROVED",
                        2,
                        Instant.parse("2026-12-21T00:02:00Z"),
                        "operator-a,operator-b",
                        Instant.parse("2026-12-21T00:01:30Z"),
                        "契约审批通过",
                        Instant.parse("2026-12-21T00:01:30Z"),
                        Instant.parse("2026-12-22T00:01:30Z"),
                        List.of(
                                new DataPlaneClient.ActionApprovalEntry(
                                        "operator-a",
                                        "APPROVED",
                                        "同意阻断",
                                        "CHG-CONTRACT-001",
                                        true,
                                        Instant.parse("2026-12-21T00:01:10Z")),
                                new DataPlaneClient.ActionApprovalEntry(
                                        "operator-b",
                                        "APPROVED",
                                        "复核通过",
                                        "",
                                        false,
                                        Instant.parse("2026-12-21T00:01:30Z")))));
        ObjectNode approval = JSON.createObjectNode();
        approval.put("approved", true);
        approval.put("note", "契约审批通过");

        ResponseEntity<String> response =
                post("/api/v1/actions/act-contract:approve", approval, "contract-approve-1");

        assertThat(response.getStatusCode().value()).isEqualTo(200);
        assertResponseSchema(
                "actions.yaml",
                "/api/v1/actions/{actionId}:approve",
                "post",
                "200",
                response);
    }

    @Test
    void alertListDetailAndTransitionMatchTheOpenApiSchemas() {
        Instant createdAt = Instant.parse("2026-12-22T00:00:00Z");
        DataPlaneClient.AlertItem alert = new DataPlaneClient.AlertItem(
                "alt-contract", TENANT_ID.toString(), REGION_ID.toString(), "ENFORCEMENT",
                "EXECUTION_FAILED", "HIGH", "ACKNOWLEDGED", "处置失败", "command failed",
                null, null, "cmd-contract", 1, "operator-a", "operator-a",
                Instant.parse("2026-12-22T00:01:00Z"), null, null, 0,
                null, null, null, null, createdAt, createdAt, createdAt,
                Instant.parse("2026-12-22T00:01:00Z"), 2,
                List.of(new DataPlaneClient.AlertEventItem(
                        "evt-contract", "ACKNOWLEDGED", "NEW", "ACKNOWLEDGED",
                        "operator-a", "同意确认", Instant.parse("2026-12-22T00:01:00Z"), null)));
        when(dataPlaneClient.listAlerts(
                        any(), any(), any(), anyInt(), anyInt(), any(), any(), any()))
                .thenReturn(new DataPlaneClient.DataPlanePage<>(List.of(alert), 1, 20, 1));
        when(dataPlaneClient.getAlert(any(), any(), any(), any())).thenReturn(alert);
        when(dataPlaneClient.transitionAlert(
                        any(), any(), any(), any(), any(), any())).thenReturn(alert);

        ResponseEntity<String> list = get(
                "/api/v1/alerts?state=NEW&level=HIGH&source=ENFORCEMENT&page=1&pageSize=20",
                "OPERATOR");
        assertResponseSchema("alerts.yaml", "/api/v1/alerts", "get", "200", list);

        ResponseEntity<String> detail = get("/api/v1/alerts/alt-contract", "OPERATOR");
        assertResponseSchema("alerts.yaml", "/api/v1/alerts/{alertId}", "get", "200", detail);

        ObjectNode ack = JSON.createObjectNode();
        ack.put("note", "同意确认");
        ResponseEntity<String> transitioned = post(
                "/api/v1/alerts/alt-contract:ack", ack, "contract-alert-ack-1");
        assertThat(transitioned.getStatusCode().value()).isEqualTo(200);
        assertResponseSchema(
                "alerts.yaml", "/api/v1/alerts/{alertId}:ack", "post", "200", transitioned);
    }

    @Test
    void auditCursorPageMatchesTheOpenApiSchemaIncludingNullableNextCursor() {
        auditSink.record(new AuditEvent(
                TENANT_ID,
                REGION_ID,
                "auditor",
                Set.of(Role.AUDITOR),
                "contract.seed",
                "rule:R-CONTRACT",
                null,
                null,
                "SUCCESS",
                "schema-check",
                "req-seed",
                "contract-test",
                Instant.parse("2026-12-21T00:00:00Z")));

        ResponseEntity<String> response = get("/api/v1/audit?action=contract.seed&limit=1", "AUDITOR");

        assertResponseSchema("audit.yaml", "/api/v1/audit", "get", "200", response);
    }

    @Test
    void admissionStatusEventSessionAndRestoreMatchOpenApiSchemas() {
        Instant now = Instant.parse("2026-12-24T00:00:00Z");
        String device = "a".repeat(64);
        DataPlaneClient.AdmissionDHCPLease lease =
                new DataPlaneClient.AdmissionDHCPLease("NONE", false, "", null);
        DataPlaneClient.AdmissionSessionView view = new DataPlaneClient.AdmissionSessionView(
                TENANT_ID.toString(), REGION_ID.toString(), device, "adm-1", "DOT1X",
                "nas-sim", "AUTHORIZED", "100", lease, true, now, now, 1);
        when(dataPlaneClient.getAdmissionStatus(any(), any(), any()))
                .thenReturn(new DataPlaneClient.AdmissionStatus(
                        true, "simulator", TENANT_ID.toString(), REGION_ID.toString(),
                        "100", "999", 1,
                        new DataPlaneClient.AdmissionRadiusCoAStatus(2, 2, 0, 0),
                        new DataPlaneClient.AdmissionDHCPStatus(1, 0, 1, 0)));
        when(dataPlaneClient.ingestAdmissionEvent(any(), any(), any(), any()))
                .thenReturn(new DataPlaneClient.AdmissionEventResult(true, false, "", view, now));
        when(dataPlaneClient.getAdmissionSession(any(), any(), any(), any())).thenReturn(view);
        when(dataPlaneClient.restoreAdmissionSession(any(), any(), any(), any()))
                .thenReturn(new DataPlaneClient.AdmissionRestoreResult(true, true, "", view, now));

        ResponseEntity<String> status = get("/api/v1/admission/status", "OPERATOR");
        assertResponseSchema("admission.yaml", "/api/v1/admission/status", "get", "200", status);

        ObjectNode event = JSON.createObjectNode();
        event.put("eventId", "evt-contract-1");
        event.put("method", "MAB");
        event.put("deviceIdHash", device);
        event.put("nasId", "nas-sim");
        ResponseEntity<String> ingested = post("/api/v1/admission/events", event, "contract-admission-1");
        assertThat(ingested.getStatusCode().value()).isEqualTo(200);
        assertResponseSchema("admission.yaml", "/api/v1/admission/events", "post", "200", ingested);

        ResponseEntity<String> session = get("/api/v1/admission/sessions/" + device, "AUDITOR");
        assertResponseSchema(
                "admission.yaml", "/api/v1/admission/sessions/{deviceIdHash}", "get", "200", session);

        ResponseEntity<String> restored = post(
                "/api/v1/admission/sessions/" + device + ":restore",
                JSON.createObjectNode(),
                "contract-admission-2");
        assertThat(restored.getStatusCode().value()).isEqualTo(200);
        assertResponseSchema(
                "admission.yaml",
                "/api/v1/admission/sessions/{deviceIdHash}:restore",
                "post",
                "200",
                restored);
    }

    @Test
    void publishSamplesAckChecksumAndReleaseRegionMatchOpenApi() {
        ObjectNode publish = JSON.createObjectNode();
        publish.set("rule", JSON.readTree("""
                {
                  "id": "R-CONTRACT-001",
                  "name": "契约发布规则",
                  "version": 1,
                  "dslVersion": 1,
                  "scope": {"tenant": "*", "region": "*", "deviceGroup": "office"},
                  "when": {"all": [
                    {"field": "device.type", "op": "eq", "value": "storage"},
                    {"field": "device.authorized", "op": "eq", "value": false}
                  ]},
                  "risk": "LOW",
                  "action": {"type": "ALLOW", "target": "device", "requireApproval": false},
                  "window": {
                    "cooldown": "10m",
                    "effective": {"from": "2026-01-01T00:00:00Z", "to": "2027-12-31T23:59:59Z"}
                  }
                }
                """));
        publish.set("samples", JSON.readTree("""
                [
                  {
                    "name": "命中",
                    "event": {"device": {"type": "storage", "authorized": false}},
                    "history": [],
                    "expected": {"verdict": "FAIL", "risk": "LOW", "action": "ALLOW"}
                  },
                  {
                    "name": "不命中",
                    "event": {"device": {"type": "printer", "authorized": false}},
                    "history": [],
                    "expected": {"verdict": "PASS", "risk": "LOW", "action": "NONE"}
                  },
                  {
                    "name": "边界",
                    "event": {"device": {}},
                    "history": [],
                    "expected": {"verdict": "UNKNOWN", "risk": "LOW", "action": "NONE"}
                  }
                ]
                """));
        assertRequestSchemaAccepts("rules.yaml", "/api/v1/rules:release", "post", publish);
        ObjectNode withoutSamples = publish.deepCopy();
        withoutSamples.remove("samples");
        assertRequestSchemaAccepts("rules.yaml", "/api/v1/rules:release", "post", withoutSamples);

        ResponseEntity<String> release = post("/api/v1/rules:release", publish, "contract-release");
        assertResponseSchema("rules.yaml", "/api/v1/rules:release", "post", "200", release);
        JsonNode released = JSON.readTree(release.getBody());
        assertThat(released.get("regionId").asString()).isEqualTo(REGION_ID.toString());

        ObjectNode ack = JSON.createObjectNode();
        ack.put("ruleId", released.get("ruleId").asString());
        ack.put("desiredVersion", released.get("desiredVersion").asLong());
        ack.put("actualVersion", released.get("ruleVersion").asInt());
        ack.put("checksum", released.get("checksum").asString());
        assertRequestSchemaAccepts("rules.yaml", "/api/v1/rules:ack", "post", ack);

        ResponseEntity<String> acknowledged = post("/api/v1/rules:ack", ack, "contract-ack");
        assertResponseSchema("rules.yaml", "/api/v1/rules:ack", "post", "200", acknowledged);
        assertThat(JSON.readTree(acknowledged.getBody()).get("regionId").asString())
                .isEqualTo(REGION_ID.toString());
    }

    @Test
    void ruleImpactMatchesOpenApiSchema() {
        ObjectNode impact = JSON.createObjectNode();
        impact.set("rule", JSON.readTree("""
                {
                  "id": "R-IMPACT-001",
                  "name": "契约影响面规则",
                  "version": 1,
                  "dslVersion": 1,
                  "scope": {"tenant": "*", "region": "*"},
                  "when": {"all": [
                    {"field": "device.type", "op": "eq", "value": "storage"},
                    {"field": "device.authorized", "op": "eq", "value": false}
                  ]},
                  "risk": "HIGH",
                  "action": {"type": "BLOCK", "target": "device", "requireApproval": false},
                  "window": {
                    "cooldown": "10m",
                    "effective": {"from": "2026-01-01T00:00:00Z", "to": "2027-12-31T23:59:59Z"}
                  }
                }
                """));
        impact.set("samples", JSON.readTree("""
                [
                  {"deviceId": "sample-1", "event": {"device": {"type": "storage", "authorized": false}}},
                  {"deviceId": "sample-2", "event": {"device": {"type": "printer", "authorized": false}}}
                ]
                """));
        impact.put("totalDevices", 100);
        assertRequestSchemaAccepts("rules.yaml", "/api/v1/rules:impact", "post", impact);

        ResponseEntity<String> response = post("/api/v1/rules:impact", impact, "contract-impact");
        assertResponseSchema("rules.yaml", "/api/v1/rules:impact", "post", "200", response);
    }

    @Test
    void ackWithoutChecksumIsRejectedBySchemaAndRealRoute() {
        ObjectNode ack = JSON.createObjectNode();
        ack.put("ruleId", "R-CONTRACT-MISSING-CHECKSUM");
        ack.put("actualVersion", 1);
        assertRequestSchemaRejects("rules.yaml", "/api/v1/rules:ack", "post", ack);

        ResponseEntity<String> response = post("/api/v1/rules:ack", ack, "contract-missing-checksum");

        assertThat(response.getStatusCode().value()).isEqualTo(422);
        assertThat(response.getBody()).contains("ACK_CHECKSUM_REQUIRED");
        assertResponseSchema("rules.yaml", "/api/v1/rules:ack", "post", "422", response);
    }

    @Test
    void queuedSensitiveAuditMatchesSchemaWithoutClaimingPersistence() {
        when(dataPlaneClient.getDeviceSensitive(any(), any(), any(), any(), any()))
                .thenReturn(new DataPlaneClient.SensitiveValue("abc123", "hostname", "finance-ws-014-01"));
        doThrow(new IllegalStateException("contract audit unavailable"))
                .when(auditSink)
                .record(any(UUID.class), any(AuditEvent.class));

        ResponseEntity<String> response = get("/api/v1/devices/abc123/sensitive?field=hostname", "OPERATOR");

        assertResponseSchema(
                "devices.yaml", "/api/v1/devices/{deviceIdHash}/sensitive", "get", "200", response);
        ObjectNode body = (ObjectNode) JSON.readTree(response.getBody());
        assertThat(body.get("auditStatus").asString()).isEqualTo("QUEUED");
        assertThat(body.get("auditRecorded").asBoolean()).isFalse();

        body.put("auditStatus", "NOT_A_STATUS");
        assertThat(responseSchema(
                                "devices.yaml", "/api/v1/devices/{deviceIdHash}/sensitive", "get", "200")
                        .validate(body))
                .as("非法 auditStatus 必须被响应 Schema 拒绝")
                .isNotEmpty();
    }

    private static void assertQueryAndPathParameters(
            HandlerMethod handler, Map<String, Map<String, Object>> declared, String operation) {
        Map<String, MethodParameter> actualQuery = new LinkedHashMap<>();
        Map<String, MethodParameter> actualPath = new LinkedHashMap<>();
        for (MethodParameter parameter : handler.getMethodParameters()) {
            RequestParam requestParam = parameter.getParameterAnnotation(RequestParam.class);
            if (requestParam != null) {
                String name = requestParam.name().isEmpty() ? parameter.getParameterName() : requestParam.name();
                actualQuery.put(name, parameter);
            }
            PathVariable pathVariable = parameter.getParameterAnnotation(PathVariable.class);
            if (pathVariable != null) {
                String name = pathVariable.name().isEmpty() ? parameter.getParameterName() : pathVariable.name();
                actualPath.put(name, parameter);
            }
        }

        Map<String, Map<String, Object>> declaredQuery = parametersIn(declared, "query");
        Map<String, Map<String, Object>> declaredPath = parametersIn(declared, "path");
        assertThat(actualQuery.keySet()).as("%s 查询参数", operation).isEqualTo(declaredQuery.keySet());
        assertThat(actualPath.keySet()).as("%s 路径参数", operation).isEqualTo(declaredPath.keySet());

        for (Map.Entry<String, MethodParameter> entry : actualQuery.entrySet()) {
            String name = entry.getKey();
            MethodParameter parameter = entry.getValue();
            RequestParam annotation = parameter.getParameterAnnotation(RequestParam.class);
            Map<String, Object> schema = map(declaredQuery.get(name).get("schema"));
            if (!Set.of("tenantId", "regionId").contains(name)) {
                boolean actualRequired = annotation.required()
                        && ValueConstants.DEFAULT_NONE.equals(annotation.defaultValue());
                assertThat(actualRequired)
                        .as("%s 参数 %s 的 required", operation, name)
                        .isEqualTo(Boolean.TRUE.equals(declaredQuery.get(name).get("required")));
            }
            if (!ValueConstants.DEFAULT_NONE.equals(annotation.defaultValue())) {
                assertThat(annotation.defaultValue())
                        .as("%s 参数 %s 的默认值", operation, name)
                        .isEqualTo(String.valueOf(schema.get("default")));
            }
            if (schema.get("minimum") instanceof Number minimum) {
                jakarta.validation.constraints.Min constraint =
                        parameter.getParameterAnnotation(jakarta.validation.constraints.Min.class);
                assertThat(constraint).as("%s 参数 %s 缺少 @Min", operation, name).isNotNull();
                assertThat(constraint.value()).isEqualTo(minimum.longValue());
            }
            if (schema.get("maximum") instanceof Number maximum) {
                jakarta.validation.constraints.Max constraint =
                        parameter.getParameterAnnotation(jakarta.validation.constraints.Max.class);
                assertThat(constraint).as("%s 参数 %s 缺少 @Max", operation, name).isNotNull();
                assertThat(constraint.value()).isEqualTo(maximum.longValue());
            }
        }
    }

    private static Map<String, Map<String, Object>> declaredParameters(
            SpecDocument document, String path, Map<String, Object> operation) {
        Map<String, Map<String, Object>> parameters = new LinkedHashMap<>();
        Map<String, Object> pathItem = map(map(document.root().get("paths")).get(path));
        for (Map<String, Object> source : List.of(pathItem, operation)) {
            for (Object raw : list(source.get("parameters"))) {
                Map<String, Object> parameter = resolve(document, raw);
                parameters.put(parameter.get("in") + ":" + parameter.get("name"), parameter);
            }
        }
        return parameters;
    }

    private static Map<String, Map<String, Object>> parametersIn(
            Map<String, Map<String, Object>> parameters, String location) {
        Map<String, Map<String, Object>> selected = new LinkedHashMap<>();
        parameters.forEach((key, value) -> {
            if (key.startsWith(location + ":")) {
                selected.put(String.valueOf(value.get("name")), value);
            }
        });
        return selected;
    }

    private static void assertRequestSchemaAccepts(
            String specFile, String path, String method, Object requestBody) {
        JsonNode body = JSON.valueToTree(requestBody);
        assertThat(requestSchema(specFile, path, method).validate(body))
                .as("请求必须符合 %s %s %s 的请求 Schema", method, path, specFile)
                .isEmpty();
    }

    private static void assertRequestSchemaRejects(
            String specFile, String path, String method, Object requestBody) {
        JsonNode body = JSON.valueToTree(requestBody);
        assertThat(requestSchema(specFile, path, method).validate(body))
                .as("非法请求必须被 %s %s %s 的请求 Schema 拒绝", method, path, specFile)
                .isNotEmpty();
    }

    private static Schema requestSchema(String specFile, String path, String method) {
        SpecDocument document = operationDocument(specFile, path, method);
        Map<String, Object> operation = operation(document, path, method);
        Map<String, Object> requestBody = resolve(document, operation.get("requestBody"));
        return schema(document, requestBody);
    }

    private static void assertResponseSchema(
            String specFile,
            String path,
            String method,
            String status,
            ResponseEntity<String> response) {
        assertThat(response.getStatusCode().value()).isEqualTo(Integer.parseInt(status));
        assertThat(response.getBody()).isNotNull();
        JsonNode body = JSON.readTree(response.getBody());
        assertThat(responseSchema(specFile, path, method, status).validate(body))
                .as("实际响应必须符合 %s %s %s 的 %s Schema", method, path, specFile, status)
                .isEmpty();
    }

    private static Schema responseSchema(String specFile, String path, String method, String status) {
        SpecDocument document = operationDocument(specFile, path, method);
        Map<String, Object> operation = operation(document, path, method);
        Map<String, Object> responses = map(operation.get("responses"));
        assertThat(responses).containsKey(status);
        Map<String, Object> resolvedResponse = resolve(document, responses.get(status));
        return schema(document, resolvedResponse);
    }

    private static SpecDocument operationDocument(String specFile, String path, String method) {
        SpecDocument document = OPERATION_SPECS.get(new OperationKey(method, path));
        assertThat(document).isNotNull();
        assertThat(document.path().getFileName().toString()).isEqualTo(specFile);
        return document;
    }

    private static Schema schema(SpecDocument document, Map<String, Object> message) {
        Map<String, Object> content = map(message.get("content"));
        assertThat(content).containsKey("application/json");
        Map<String, Object> json = map(content.get("application/json"));
        assertThat(json).containsKey("schema");
        Map<String, Object> schemaNode = resolve(document, json.get("schema"));
        return SchemaRegistry.withDefaultDialect(SpecificationVersion.DRAFT_2020_12)
                .getSchema(JSON.valueToTree(schemaNode));
    }

    private static Map<String, Object> operation(
            SpecDocument document, String path, String method) {
        return map(map(map(document.root().get("paths")).get(path)).get(method));
    }

    private static Map<String, Object> resolve(SpecDocument document, Object node) {
        Object resolved = resolveNode(document, node);
        return map(resolved);
    }

    @SuppressWarnings("unchecked")
    private static Object resolveNode(SpecDocument document, Object node) {
        if (node instanceof List<?> list) {
            return list.stream().map(item -> resolveNode(document, item)).toList();
        }
        if (!(node instanceof Map<?, ?> raw)) {
            return node;
        }
        if (raw.get("$ref") instanceof String ref) {
            return resolveNode(document, dereference(document, ref));
        }
        Map<String, Object> result = new LinkedHashMap<>();
        raw.forEach((key, value) -> result.put(String.valueOf(key), resolveNode(document, value)));
        if (Boolean.TRUE.equals(result.remove("nullable")) && result.get("type") instanceof String type) {
            result.put("type", List.of(type, "null"));
        }
        return result;
    }

    private static Object dereference(SpecDocument document, String ref) {
        String pointer;
        SpecDocument targetDocument = document;
        if (ref.startsWith("#/")) {
            pointer = ref.substring(2);
        } else {
            int fragment = ref.indexOf("#/");
            if (fragment < 0) {
                throw new IllegalArgumentException("不支持的引用: " + ref);
            }
            Path path = document.path().getParent().resolve(ref.substring(0, fragment)).normalize();
            targetDocument = loadDocument(path);
            pointer = ref.substring(fragment + 2);
        }
        Object target = targetDocument.root();
        for (String part : pointer.split("/")) {
            target = map(target).get(part.replace("~1", "/").replace("~0", "~"));
        }
        if (targetDocument != document) {
            return resolveNode(targetDocument, target);
        }
        return target;
    }

    private static SpecDocument loadDocument(Path path) {
        try (InputStream input = Files.newInputStream(path)) {
            return new SpecDocument(path, new Yaml().load(input));
        } catch (IOException error) {
            throw new IllegalStateException("无法读取 OpenAPI: " + path, error);
        }
    }

    private static DataPlaneClient.ComplianceResult complianceResult(String resultId) {
        return new DataPlaneClient.ComplianceResult(
                resultId,
                TENANT_ID.toString(),
                REGION_ID.toString(),
                "abc123",
                "FAIL",
                "HIGH",
                "R-CONTRACT-001",
                "v1",
                List.of("证据已脱敏"),
                Instant.parse("2026-12-21T00:00:00Z"));
    }

    private ResponseEntity<String> get(String url, String roles) {
        return restTemplate.exchange(url, HttpMethod.GET, new HttpEntity<>(headers(roles)), String.class);
    }

    private ResponseEntity<String> post(String url, Object body, String idempotencyKey) {
        HttpHeaders headers = headers("ADMIN");
        headers.setContentType(MediaType.APPLICATION_JSON);
        headers.set("Idempotency-Key", idempotencyKey);
        return restTemplate.exchange(url, HttpMethod.POST, new HttpEntity<>(body, headers), String.class);
    }

    private static HttpHeaders headers(String roles) {
        HttpHeaders headers = new HttpHeaders();
        headers.set("X-Tenant-Id", TENANT_ID.toString());
        headers.set("X-Region-Id", REGION_ID.toString());
        headers.set("X-Roles", roles);
        headers.set("X-User-Id", "contract-tester");
        headers.set("X-Request-Id", "req-contract");
        return headers;
    }

    private static Path locateOpenApiRoot() {
        Path workingDirectory = Path.of("").toAbsolutePath();
        for (Path candidate : List.of(
                workingDirectory.resolve("contracts/openapi"),
                workingDirectory.resolve("../contracts/openapi").normalize())) {
            if (Files.isDirectory(candidate)) {
                return candidate;
            }
        }
        throw new IllegalStateException("找不到 contracts/openapi");
    }

    @SuppressWarnings("unchecked")
    private static Map<String, Object> map(Object value) {
        if (value instanceof Map<?, ?> map) {
            return (Map<String, Object>) map;
        }
        return Map.of();
    }

    private static List<Object> list(Object value) {
        return value instanceof List<?> list ? new ArrayList<>(list) : List.of();
    }

    private record OperationKey(String method, String path) {}

    private record SpecDocument(Path path, Map<String, Object> root) {}
}
