package com.tcgp.controlplane.rule;

import com.tcgp.controlplane.security.Role;
import com.tcgp.controlplane.security.TenantContext;
import java.util.Set;
import java.util.UUID;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

final class RuleFixtures {

    static final UUID TENANT_A = UUID.fromString("11111111-1111-1111-1111-111111111111");
    static final UUID TENANT_B = UUID.fromString("22222222-2222-2222-2222-222222222222");
    static final UUID REGION_A = UUID.fromString("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa");
    static final UUID REGION_B = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");
    static final ObjectMapper MAPPER = new ObjectMapper();

    private RuleFixtures() {
    }

    static JsonNode json(String value) {
        return MAPPER.readTree(value);
    }

    static JsonNode baseRule() {
        return json("""
                {
                  "id": "R-USB-001",
                  "name": "未授权 USB 存储设备接入",
                  "version": 1,
                  "dslVersion": 1,
                  "scope": { "tenant": "*", "region": "*", "deviceGroup": "office" },
                  "when": { "all": [
                    { "field": "device.type", "op": "eq", "value": "storage" },
                    { "field": "device.authorized", "op": "eq", "value": false },
                    { "field": "event.type", "op": "eq", "value": "usb.insert" }
                  ] },
                  "risk": "HIGH",
                  "action": { "type": "BLOCK", "target": "device", "requireApproval": true },
                  "window": {
                    "cooldown": "10m",
                    "effective": { "from": "2026-01-01T00:00:00Z", "to": "2027-12-31T23:59:59Z" }
                  }
                }
                """);
    }

    static JsonNode ruleWithCondition(String conditionJson) {
        JsonNode rule = baseRule();
        ((tools.jackson.databind.node.ObjectNode) rule).set("when", json(conditionJson));
        return rule;
    }

    static TenantContext context(UUID tenantId) {
        return new TenantContext(
                tenantId, REGION_A, "tester", Set.of(Role.ADMIN), "test-request");
    }
}
