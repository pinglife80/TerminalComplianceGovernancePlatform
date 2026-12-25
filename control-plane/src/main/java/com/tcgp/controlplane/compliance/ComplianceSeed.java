package com.tcgp.controlplane.compliance;

import com.tcgp.controlplane.compliance.ComplianceModels.Clause;
import com.tcgp.controlplane.compliance.ComplianceModels.RuleTemplate;
import com.tcgp.controlplane.compliance.ComplianceModels.Standard;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.List;
import java.util.UUID;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ObjectNode;

/**
 * 合规标准库内置目录种子（FR-GOV-06）：等保2.0、CIS Controls v8、ISO/IEC 27001:2022 代表性条款
 * 到规则模板的映射。模板 ruleDsl 保留占位符，发布时由参数渲染并复用规则 DSL 校验与发布流程。
 * 内容属于 L1 公开目录，不包含任何租户设备明细或 L3 敏感字段。
 */
public final class ComplianceSeed {

    private static final ObjectMapper MAPPER = new ObjectMapper();
    private static final Instant SEEDED_AT = Instant.parse("2026-01-01T00:00:00Z");

    private ComplianceSeed() {
    }

    public static List<Standard> standards() {
        return List.of(
                new Standard(
                        "DJBH-2.0",
                        "网络安全等级保护基本要求（等保2.0）",
                        "GB/T 22239-2019",
                        "全国信息安全标准化技术委员会",
                        "等保三级终端安全计算环境代表性控制项，仅作条款到规则模板映射与裁剪版本化，不替代正式等保测评",
                        SEEDED_AT),
                new Standard(
                        "CIS-V8",
                        "CIS Controls v8",
                        "8.0",
                        "Center for Internet Security",
                        "终端终端点安全代表性保障措施（恶意软件防范、授权软件白名单与账号口令控制）",
                        SEEDED_AT),
                new Standard(
                        "ISO27001-2022",
                        "ISO/IEC 27001:2022 Annex A",
                        "2022",
                        "ISO/IEC",
                        "信息安全管理体系 Annex A 终端相关控制项代表性映射",
                        SEEDED_AT));
    }

    public static List<Clause> clauses() {
        return List.of(
                clause("DJBH-2.0", "8.1.3.2", "恶意代码防范", "安全计算环境",
                        "终端应安装并及时更新防恶意软件，未安装或失效的终端应被识别与处置。", "三级", 1),
                clause("DJBH-2.0", "8.1.3.3", "访问控制", "安全计算环境",
                        "终端应限制未授权存储设备接入，阻断未经授权的数据外带路径。", "三级", 2),
                clause("DJBH-2.0", "8.1.3.4", "入侵防范", "安全计算环境",
                        "终端应及时安装安全补丁，安全基线补丁等级低于要求的终端应被识别。", "三级", 3),
                clause("DJBH-2.0", "8.1.4.2", "身份鉴别", "安全计算环境",
                        "终端应启用强身份鉴别，禁止使用出厂或弱口令账号反复尝试登录。", "三级", 4),
                clause("CIS-V8", "10.1", "Deploy and Maintain Anti-Malware Software",
                        "Malware Defenses",
                        "部署并维护终端防恶意软件，缺失防恶意软件或 EDR 的终端应被识别与隔离。", "IG2", 1),
                clause("CIS-V8", "2.5", "Allowlist Authorized Software",
                        "Inventory and Control of Software",
                        "仅允许已授权软件运行，未授权软件安装行为应被阻断。", "IG2", 2),
                clause("CIS-V8", "5.2", "Use Unique Passwords",
                        "Account Management",
                        "禁止默认或共享账号口令，检测到默认账号登录失败应限速防护。", "IG1", 3),
                clause("ISO27001-2022", "A.8.7", "Protection against malware",
                        "Technological controls",
                        "应实施恶意软件防范措施，及时识别缺失终端防护的终端。", "Annex A", 1),
                clause("ISO27001-2022", "A.8.9", "Configuration management",
                        "Technological controls",
                        "应建立并维护安全配置基线，终端补丁级别应满足基线要求。", "Annex A", 2),
                clause("ISO27001-2022", "A.8.15", "Logging",
                        "Technological controls",
                        "应保护日志采集链路，未受信任终端停止日志代理的行为应被识别。", "Annex A", 3));
    }

    public static List<RuleTemplate> templates() {
        return List.of(
                template("DJBH-2.0", "8.1.3.2", "djbh-malware-protection", "R-CMP-001",
                        "终端未安装防恶意软件",
                        "等保2.0 恶意代码防范：终端防病毒或 EDR 缺失时隔离并进入审批流程",
                        """
                        {
                          "id": "R-CMP-001",
                          "name": "终端未安装防恶意软件",
                          "version": 1,
                          "dslVersion": 1,
                          "scope": {"tenant": "*", "region": "*"},
                          "when": {
                            "any": [
                              {"field": "security.av_installed", "op": "eq", "value": false},
                              {"field": "security.edr_installed", "op": "eq", "value": false}
                            ]
                          },
                          "risk": "${risk}",
                          "action": {
                            "type": "${actionType}",
                            "target": "device",
                            "requireApproval": "${requireApproval}"
                          },
                          "window": {"cooldown": "${cooldown}"}
                        }
                        """,
                        """
                        {"risk": "HIGH", "actionType": "QUARANTINE", "requireApproval": true, "cooldown": "10m"}
                        """),
                template("DJBH-2.0", "8.1.3.3", "djbh-unauthorized-usb", "R-CMP-002",
                        "未授权 USB 存储设备接入",
                        "等保2.0 访问控制：未授权存储设备接入时阻断并进入审批流程",
                        """
                        {
                          "id": "R-CMP-002",
                          "name": "未授权 USB 存储设备接入",
                          "version": 1,
                          "dslVersion": 1,
                          "scope": {"tenant": "*", "region": "*"},
                          "when": {
                            "all": [
                              {"field": "device.type", "op": "eq", "value": "storage"},
                              {"field": "device.authorized", "op": "eq", "value": false},
                              {"field": "event.type", "op": "eq", "value": "usb.insert"}
                            ]
                          },
                          "risk": "${risk}",
                          "action": {
                            "type": "${actionType}",
                            "target": "device",
                            "requireApproval": "${requireApproval}"
                          },
                          "window": {"cooldown": "${cooldown}"}
                        }
                        """,
                        """
                        {"risk": "HIGH", "actionType": "BLOCK", "requireApproval": true, "cooldown": "10m"}
                        """),
                template("DJBH-2.0", "8.1.3.4", "djbh-patch-baseline", "R-CMP-003",
                        "终端补丁级别低于安全基线",
                        "等保2.0 入侵防范：补丁级别命中过期基线模式时隔离并进入审批流程",
                        """
                        {
                          "id": "R-CMP-003",
                          "name": "终端补丁级别低于安全基线",
                          "version": 1,
                          "dslVersion": 1,
                          "scope": {"tenant": "*", "region": "*"},
                          "when": {
                            "field": "security.patch_level",
                            "op": "matches",
                            "value": "${patchPattern}"
                          },
                          "risk": "${risk}",
                          "action": {
                            "type": "${actionType}",
                            "target": "device",
                            "requireApproval": "${requireApproval}"
                          },
                          "window": {"cooldown": "${cooldown}"}
                        }
                        """,
                        """
                        {"risk": "MEDIUM", "actionType": "QUARANTINE", "requireApproval": true,
                         "cooldown": "30m", "patchPattern": "^20(1[0-9]|2[0-4])"}
                        """),
                template("DJBH-2.0", "8.1.4.2", "djbh-weak-account-login", "R-CMP-004",
                        "默认或弱口令账号登录失败",
                        "等保2.0 身份鉴别：默认账号登录失败时限速并进入审批流程",
                        """
                        {
                          "id": "R-CMP-004",
                          "name": "默认或弱口令账号登录失败",
                          "version": 1,
                          "dslVersion": 1,
                          "scope": {"tenant": "*", "region": "*"},
                          "when": {
                            "all": [
                              {
                                "field": "user.name",
                                "op": "in",
                                "value": ["root", "admin", "administrator", "guest"]
                              },
                              {"field": "event.type", "op": "eq", "value": "login.failed"}
                            ]
                          },
                          "risk": "${risk}",
                          "action": {
                            "type": "${actionType}",
                            "target": "device",
                            "requireApproval": "${requireApproval}"
                          },
                          "window": {"cooldown": "${cooldown}"}
                        }
                        """,
                        """
                        {"risk": "HIGH", "actionType": "RATE_LIMIT", "requireApproval": true, "cooldown": "5m"}
                        """),
                template("CIS-V8", "10.1", "cis-malware-protection", "R-CMP-005",
                        "CIS 终端防恶意软件缺失",
                        "CIS Controls v8 10.1：终端防恶意软件缺失时隔离并进入审批流程",
                        """
                        {
                          "id": "R-CMP-005",
                          "name": "CIS 终端防恶意软件缺失",
                          "version": 1,
                          "dslVersion": 1,
                          "scope": {"tenant": "*", "region": "*"},
                          "when": {"field": "security.av_installed", "op": "eq", "value": false},
                          "risk": "${risk}",
                          "action": {
                            "type": "${actionType}",
                            "target": "device",
                            "requireApproval": "${requireApproval}"
                          },
                          "window": {"cooldown": "${cooldown}"}
                        }
                        """,
                        """
                        {"risk": "HIGH", "actionType": "QUARANTINE", "requireApproval": true, "cooldown": "15m"}
                        """),
                template("CIS-V8", "2.5", "cis-unauthorized-software", "R-CMP-006",
                        "CIS 未授权软件安装",
                        "CIS Controls v8 2.5：未授权软件安装时阻断并进入审批流程",
                        """
                        {
                          "id": "R-CMP-006",
                          "name": "CIS 未授权软件安装",
                          "version": 1,
                          "dslVersion": 1,
                          "scope": {"tenant": "*", "region": "*"},
                          "when": {
                            "all": [
                              {"field": "event.type", "op": "eq", "value": "software.install"},
                              {"field": "device.authorized", "op": "eq", "value": false}
                            ]
                          },
                          "risk": "${risk}",
                          "action": {
                            "type": "${actionType}",
                            "target": "device",
                            "requireApproval": "${requireApproval}"
                          },
                          "window": {"cooldown": "${cooldown}"}
                        }
                        """,
                        """
                        {"risk": "HIGH", "actionType": "BLOCK", "requireApproval": true, "cooldown": "10m"}
                        """),
                template("CIS-V8", "5.2", "cis-default-account-login", "R-CMP-007",
                        "CIS 默认账号登录失败",
                        "CIS Controls v8 5.2：默认账号登录失败时限速并进入审批流程",
                        """
                        {
                          "id": "R-CMP-007",
                          "name": "CIS 默认账号登录失败",
                          "version": 1,
                          "dslVersion": 1,
                          "scope": {"tenant": "*", "region": "*"},
                          "when": {
                            "all": [
                              {
                                "field": "user.name",
                                "op": "in",
                                "value": ["root", "admin", "administrator", "guest"]
                              },
                              {"field": "event.type", "op": "eq", "value": "login.failed"}
                            ]
                          },
                          "risk": "${risk}",
                          "action": {
                            "type": "${actionType}",
                            "target": "device",
                            "requireApproval": "${requireApproval}"
                          },
                          "window": {"cooldown": "${cooldown}"}
                        }
                        """,
                        """
                        {"risk": "HIGH", "actionType": "RATE_LIMIT", "requireApproval": true, "cooldown": "5m"}
                        """),
                template("ISO27001-2022", "A.8.7", "iso-malware-protection", "R-CMP-008",
                        "ISO 终端恶意软件防范缺失",
                        "ISO 27001 A.8.7：防恶意软件或 EDR 缺失时隔离并进入审批流程",
                        """
                        {
                          "id": "R-CMP-008",
                          "name": "ISO 终端恶意软件防范缺失",
                          "version": 1,
                          "dslVersion": 1,
                          "scope": {"tenant": "*", "region": "*"},
                          "when": {
                            "any": [
                              {"field": "security.av_installed", "op": "eq", "value": false},
                              {"field": "security.edr_installed", "op": "eq", "value": false}
                            ]
                          },
                          "risk": "${risk}",
                          "action": {
                            "type": "${actionType}",
                            "target": "device",
                            "requireApproval": "${requireApproval}"
                          },
                          "window": {"cooldown": "${cooldown}"}
                        }
                        """,
                        """
                        {"risk": "HIGH", "actionType": "QUARANTINE", "requireApproval": true, "cooldown": "10m"}
                        """),
                template("ISO27001-2022", "A.8.9", "iso-patch-baseline", "R-CMP-009",
                        "ISO 终端配置基线补丁过期",
                        "ISO 27001 A.8.9：补丁级别低于基线模式时隔离并进入审批流程",
                        """
                        {
                          "id": "R-CMP-009",
                          "name": "ISO 终端配置基线补丁过期",
                          "version": 1,
                          "dslVersion": 1,
                          "scope": {"tenant": "*", "region": "*"},
                          "when": {
                            "field": "security.patch_level",
                            "op": "matches",
                            "value": "${patchPattern}"
                          },
                          "risk": "${risk}",
                          "action": {
                            "type": "${actionType}",
                            "target": "device",
                            "requireApproval": "${requireApproval}"
                          },
                          "window": {"cooldown": "${cooldown}"}
                        }
                        """,
                        """
                        {"risk": "MEDIUM", "actionType": "QUARANTINE", "requireApproval": true,
                         "cooldown": "30m", "patchPattern": "^20(1[0-9]|2[0-4])"}
                        """),
                template("ISO27001-2022", "A.8.15", "iso-logging-agent-stop", "R-CMP-010",
                        "ISO 未受信任终端停止日志代理",
                        "ISO 27001 A.8.15：未受信任终端停止日志代理时隔离并进入审批流程",
                        """
                        {
                          "id": "R-CMP-010",
                          "name": "ISO 未受信任终端停止日志代理",
                          "version": 1,
                          "dslVersion": 1,
                          "scope": {"tenant": "*", "region": "*"},
                          "when": {
                            "all": [
                              {"field": "event.type", "op": "eq", "value": "agent.stop"},
                              {"field": "device.trusted", "op": "eq", "value": false}
                            ]
                          },
                          "risk": "${risk}",
                          "action": {
                            "type": "${actionType}",
                            "target": "device",
                            "requireApproval": "${requireApproval}"
                          },
                          "window": {"cooldown": "${cooldown}"}
                        }
                        """,
                        """
                        {"risk": "HIGH", "actionType": "QUARANTINE", "requireApproval": true, "cooldown": "10m"}
                        """));
    }

    private static Clause clause(
            String standardCode,
            String clauseId,
            String title,
            String controlDomain,
            String requirement,
            String baselineLevel,
            int sortOrder) {
        return new Clause(
                standardCode,
                clauseId,
                title,
                controlDomain,
                requirement,
                baselineLevel,
                sortOrder,
                SEEDED_AT);
    }

    private static RuleTemplate template(
            String standardCode,
            String clauseId,
            String templateKey,
            String ruleId,
            String name,
            String description,
            String ruleDslJson,
            String defaultParamsJson) {
        JsonNode ruleDsl = MAPPER.readTree(ruleDslJson);
        JsonNode defaultParams = MAPPER.readTree(defaultParamsJson);
        if (!ruleId.equals(ruleDsl.path("id").asText()) || !name.equals(ruleDsl.path("name").asText())) {
            throw new IllegalStateException("合规模板种子与规则 DSL 的 id/name 不一致: " + templateKey);
        }
        String riskLevel = defaultParams.has("risk")
                ? defaultParams.get("risk").asText()
                : ruleDsl.path("risk").asText();
        String actionType = defaultParams.has("actionType")
                ? defaultParams.get("actionType").asText()
                : ruleDsl.path("action").path("type").asText();
        UUID id = UUID.nameUUIDFromBytes(
                ("compliance-template:" + standardCode + ":" + templateKey + ":v1")
                        .getBytes(StandardCharsets.UTF_8));
        return new RuleTemplate(
                id,
                standardCode,
                clauseId,
                templateKey,
                1,
                name,
                description,
                ruleDsl,
                schemaFor(defaultParams),
                defaultParams,
                riskLevel,
                actionType,
                "system",
                SEEDED_AT);
    }

    static JsonNode schemaFor(JsonNode defaultParams) {
        ObjectNode schema = MAPPER.createObjectNode();
        schema.put("type", "object");
        ObjectNode properties = schema.putObject("properties");
        defaultParams.properties().forEach(entry -> {
            ObjectNode property = properties.putObject(entry.getKey());
            JsonNode value = entry.getValue();
            if (value.isBoolean()) {
                property.put("type", "boolean");
            } else if (value.isIntegralNumber()) {
                property.put("type", "integer");
            } else if (value.isNumber()) {
                property.put("type", "number");
            } else {
                property.put("type", "string");
            }
            property.set("default", value.deepCopy());
        });
        return schema;
    }
}
