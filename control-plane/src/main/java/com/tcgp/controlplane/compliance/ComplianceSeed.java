package com.tcgp.controlplane.compliance;

import com.tcgp.controlplane.compliance.ComplianceModels.Clause;
import com.tcgp.controlplane.compliance.ComplianceModels.RuleTemplate;
import com.tcgp.controlplane.compliance.ComplianceModels.Standard;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ObjectNode;

/**
 * 合规标准库内置目录种子（FR-GOV-06）：等保2.0、CIS Controls v8、ISO/IEC 27001:2022 终端安全
 * 相关条款到规则模板的映射（每个标准 12 条，共 36 条条款/36 个规则模板）。模板 ruleDsl 保留占位符，
 * 发布时由参数渲染并复用规则 DSL 校验与发布流程；覆盖范围与缺口清单见 runbook §4.56。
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
                        "等保三级终端相关条款（安全通信网络/安全区域边界/安全计算环境）到规则模板的映射与裁剪版本化，覆盖范围见 runbook §4.56，不替代正式等保测评",
                        SEEDED_AT),
                new Standard(
                        "CIS-V8",
                        "CIS Controls v8",
                        "8.0",
                        "Center for Internet Security",
                        "CIS Controls v8 终端相关保障措施（资产与软件清单、数据保护、安全配置、账号管理、漏洞管理、审计日志与网络端口控制）",
                        SEEDED_AT),
                new Standard(
                        "ISO27001-2022",
                        "ISO/IEC 27001:2022 Annex A",
                        "2022",
                        "ISO/IEC",
                        "信息安全管理体系 Annex A 组织与技术控制中终端相关控制项映射，覆盖范围见 runbook §4.56",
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
                clause("DJBH-2.0", "8.1.2.1", "网络架构", "安全通信网络",
                        "终端应受控接入授权网络，检测到非法外联或非授权网络接入时应识别与处置。", "三级", 5),
                clause("DJBH-2.0", "8.1.2.2", "通信传输", "安全通信网络",
                        "终端应通过加密通道传输数据，检测到大流量明文外发敏感数据的终端应被识别。", "三级", 6),
                clause("DJBH-2.0", "8.1.3.1", "边界防护", "安全区域边界",
                        "非授权终端或设备未经批准接入受控网络边界时应被阻断。", "三级", 7),
                clause("DJBH-2.0", "8.1.3.5", "安全审计", "安全区域边界",
                        "受控终端应持续上报审计日志，停止日志代理或绕过审计的行为应被识别。", "三级", 8),
                clause("DJBH-2.0", "8.1.3.6", "可信验证", "安全区域边界",
                        "不可信终端发起的边界认证请求应被拒绝并进入处置流程。", "三级", 9),
                clause("DJBH-2.0", "8.1.4.4", "入侵防范", "安全计算环境",
                        "终端不应开放高危服务端口，检测到高危端口连接尝试时应告警并隔离。", "三级", 10),
                clause("DJBH-2.0", "8.1.4.7", "数据完整性", "安全计算环境",
                        "敏感文件上传至非受信任目标且超过阈值时应被识别与阻断。", "三级", 11),
                clause("DJBH-2.0", "8.1.4.8", "数据保密性", "安全计算环境",
                        "终端发生数据外泄行为时应阻断并进入审批流程。", "三级", 12),
                clause("CIS-V8", "10.1", "Deploy and Maintain Anti-Malware Software",
                        "Malware Defenses",
                        "部署并维护终端防恶意软件，缺失防恶意软件或 EDR 的终端应被识别与隔离。", "IG2", 1),
                clause("CIS-V8", "2.5", "Allowlist Authorized Software",
                        "Inventory and Control of Software",
                        "仅允许已授权软件运行，未授权软件安装行为应被阻断。", "IG2", 2),
                clause("CIS-V8", "5.2", "Use Unique Passwords",
                        "Account Management",
                        "禁止默认或共享账号口令，检测到默认账号登录失败应限速防护。", "IG1", 3),
                clause("CIS-V8", "1.1", "Establish and Maintain Detailed Enterprise Asset Inventory",
                        "Inventory and Control of Enterprise Assets",
                        "未登记或未授权终端接入网络时应识别与隔离。", "IG2", 4),
                clause("CIS-V8", "2.1", "Establish and Maintain a Software Inventory",
                        "Inventory and Control of Software Assets",
                        "未纳入软件清单的软件安装行为应被阻断。", "IG2", 5),
                clause("CIS-V8", "3.3", "Configure Data Access Control Lists",
                        "Data Protection",
                        "敏感数据向非受信任目标外发超过阈值时应阻断。", "IG2", 6),
                clause("CIS-V8", "4.1", "Establish and Maintain a Secure Configuration Process",
                        "Secure Configuration",
                        "终端安全配置补丁级别应符合基线，存在过期补丁的终端应识别与隔离。", "IG2", 7),
                clause("CIS-V8", "4.8", "Uninstall or Disable Unnecessary Services",
                        "Secure Configuration",
                        "终端不应暴露高危或不必要服务端口，检测到相关连接应隔离处置。", "IG2", 8),
                clause("CIS-V8", "5.4", "Restrict Administrator Privileges to Dedicated Administrator Accounts",
                        "Account Management",
                        "特权账号登录失败或异常登录应及时限速与告警。", "IG1", 9),
                clause("CIS-V8", "7.6", "Automate Vulnerability Management Remediation",
                        "Continuous Vulnerability Management",
                        "终端漏洞补丁修复超期时应识别并进入处置。", "IG2", 10),
                clause("CIS-V8", "8.2", "Collect Audit Logs",
                        "Audit Log Management",
                        "终端审计日志代理被停止或绕过时应识别与隔离。", "IG2", 11),
                clause("CIS-V8", "12.4", "Deny Communication over Unauthorized Ports",
                        "Network Infrastructure Management",
                        "禁止终端通过未授权端口通信，检测到可疑端口通信应阻断。", "IG2", 12),
                clause("ISO27001-2022", "A.8.7", "Protection against malware",
                        "Technological controls",
                        "应实施恶意软件防范措施，及时识别缺失终端防护的终端。", "Annex A", 1),
                clause("ISO27001-2022", "A.8.9", "Configuration management",
                        "Technological controls",
                        "应建立并维护安全配置基线，终端补丁级别应满足基线要求。", "Annex A", 2),
                clause("ISO27001-2022", "A.8.15", "Logging",
                        "Technological controls",
                        "应保护日志采集链路，未受信任终端停止日志代理的行为应被识别。", "Annex A", 3),
                clause("ISO27001-2022", "A.5.9", "Inventory of information and other associated assets",
                        "Organizational controls",
                        "未登记或未授权资产接入网络时应识别与隔离。", "Annex A", 4),
                clause("ISO27001-2022", "A.5.15", "Access control",
                        "Organizational controls",
                        "对受控资源的访问应遵循访问控制策略，异常登录失败应限速。", "Annex A", 5),
                clause("ISO27001-2022", "A.8.1", "User endpoint devices",
                        "Technological controls",
                        "终端设备应处于受信状态，可信验证失败的终端应隔离。", "Annex A", 6),
                clause("ISO27001-2022", "A.8.2", "Privileged access rights",
                        "Technological controls",
                        "特权访问应受限制，特权账号登录失败应限速防护。", "Annex A", 7),
                clause("ISO27001-2022", "A.8.3", "Information access restriction",
                        "Technological controls",
                        "敏感信息向非受信任目标传输超过阈值时应阻断。", "Annex A", 8),
                clause("ISO27001-2022", "A.8.8", "Management of technical vulnerabilities",
                        "Technological controls",
                        "应及时修复技术漏洞，补丁级别低于基线的终端应隔离。", "Annex A", 9),
                clause("ISO27001-2022", "A.8.12", "Data leakage prevention",
                        "Technological controls",
                        "应防止数据泄露，检测到数据外泄行为应阻断。", "Annex A", 10),
                clause("ISO27001-2022", "A.8.16", "Monitoring activities",
                        "Technological controls",
                        "应对终端活动进行监控，监控代理异常停止应识别与隔离。", "Annex A", 11),
                clause("ISO27001-2022", "A.8.20", "Networks security",
                        "Technological controls",
                        "应保障网络安全，检测到终端非法外联应隔离处置。", "Annex A", 12));
    }

    public static List<RuleTemplate> templates() {
        List<RuleTemplate> templates = new ArrayList<>(List.of(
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
                        """)));
        templates.addAll(additionalTemplates());
        return List.copyOf(templates);
    }

    /** 扩充的等保2.0/CIS v8/ISO 27001:2022 终端控制条款模板（G-10/FR-GOV-06）。 */
    private static List<RuleTemplate> additionalTemplates() {
        return List.of(
                generatedTemplate("DJBH-2.0", "8.1.2.1", "djbh-unauthorized-egress", "R-CMP-011",
                        "等保终端非法外联",
                        "等保2.0 网络架构：终端非法外联时隔离并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "network.egress.unauthorized"},
                          {"field": "device.authorized", "op": "eq", "value": false}
                        ]}
                        """,
                        "HIGH", "QUARANTINE", true, "10m", null),
                generatedTemplate("DJBH-2.0", "8.1.2.2", "djbh-plaintext-transfer", "R-CMP-012",
                        "等保明文通道大流量外发",
                        "等保2.0 通信传输：非受信任终端明文通道大流量外发时阻断并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "data.transfer"},
                          {"field": "event.bytes", "op": "gt", "value": "${maxBytes}"},
                          {"field": "device.trusted", "op": "eq", "value": false}
                        ]}
                        """,
                        "HIGH", "BLOCK", true, "15m", "{\"maxBytes\": 10485760}"),
                generatedTemplate("DJBH-2.0", "8.1.3.1", "djbh-unauthorized-attach", "R-CMP-013",
                        "等保非授权终端接入网络",
                        "等保2.0 边界防护：非授权终端接入受控网络边界时阻断并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "network.attach"},
                          {"field": "device.authorized", "op": "eq", "value": false}
                        ]}
                        """,
                        "HIGH", "BLOCK", true, "10m", null),
                generatedTemplate("DJBH-2.0", "8.1.3.5", "djbh-audit-agent-stop", "R-CMP-014",
                        "等保终端审计代理异常停止",
                        "等保2.0 安全审计：未受信任终端停止日志代理时隔离并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "agent.stop"},
                          {"field": "device.trusted", "op": "eq", "value": false}
                        ]}
                        """,
                        "HIGH", "QUARANTINE", true, "10m", null),
                generatedTemplate("DJBH-2.0", "8.1.3.6", "djbh-attestation-failed", "R-CMP-015",
                        "等保终端可信验证失败",
                        "等保2.0 可信验证：可信验证失败的终端隔离并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "attest.failed"},
                          {"field": "device.trusted", "op": "eq", "value": false}
                        ]}
                        """,
                        "HIGH", "QUARANTINE", true, "5m", null),
                generatedTemplate("DJBH-2.0", "8.1.4.4", "djbh-high-risk-service-port", "R-CMP-016",
                        "等保终端高危端口暴露",
                        "等保2.0 入侵防范：终端访问高危服务端口时限速隔离并进入审批流程",
                        """
                        {"any": [
                          {"field": "event.dst_port", "op": "eq", "value": 21},
                          {"field": "event.dst_port", "op": "eq", "value": 23},
                          {"field": "event.dst_port", "op": "eq", "value": 445},
                          {"field": "event.dst_port", "op": "eq", "value": 3389}
                        ]}
                        """,
                        "MEDIUM", "PORT_ISOLATE", true, "15m", null),
                generatedTemplate("DJBH-2.0", "8.1.4.7", "djbh-sensitive-file-upload", "R-CMP-017",
                        "等保敏感文件异常上传",
                        "等保2.0 数据完整性：非受信任终端超阈值上传文件时阻断并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "file.upload"},
                          {"field": "device.trusted", "op": "eq", "value": false},
                          {"field": "event.bytes", "op": "gt", "value": "${maxBytes}"}
                        ]}
                        """,
                        "HIGH", "BLOCK", true, "10m", "{\"maxBytes\": 5242880}"),
                generatedTemplate("DJBH-2.0", "8.1.4.8", "djbh-data-exfiltration", "R-CMP-018",
                        "等保终端数据外泄行为",
                        "等保2.0 数据保密性：终端数据外泄行为阻断并进入审批流程",
                        """
                        {"field": "event.type", "op": "eq", "value": "data.exfil"}
                        """,
                        "HIGH", "BLOCK", true, "10m", null),
                generatedTemplate("CIS-V8", "1.1", "cis-unmanaged-device", "R-CMP-019",
                        "CIS 未授权终端接入网络",
                        "CIS Controls v8 1.1：未登记或未授权终端接入网络时隔离并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "network.attach"},
                          {"field": "device.authorized", "op": "eq", "value": false}
                        ]}
                        """,
                        "HIGH", "QUARANTINE", true, "10m", null),
                generatedTemplate("CIS-V8", "2.1", "cis-unmanaged-software", "R-CMP-020",
                        "CIS 未纳管软件安装",
                        "CIS Controls v8 2.1：未纳入软件清单的软件安装时阻断并进入审批流程",
                        """
                        {"field": "event.type", "op": "eq", "value": "software.unmanaged"}
                        """,
                        "HIGH", "BLOCK", true, "10m", null),
                generatedTemplate("CIS-V8", "3.3", "cis-data-access-exfil", "R-CMP-021",
                        "CIS 敏感数据未授权外发",
                        "CIS Controls v8 3.3：非受信任终端超阈值外发敏感数据时阻断并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "file.upload"},
                          {"field": "device.trusted", "op": "eq", "value": false},
                          {"field": "event.bytes", "op": "gt", "value": "${maxBytes}"}
                        ]}
                        """,
                        "HIGH", "BLOCK", true, "10m", "{\"maxBytes\": 5242880}"),
                generatedTemplate("CIS-V8", "4.1", "cis-config-patch-drift", "R-CMP-022",
                        "CIS 安全配置补丁偏离基线",
                        "CIS Controls v8 4.1：终端补丁级别低于安全基线模式时隔离并进入审批流程",
                        """
                        {"field": "security.patch_level", "op": "matches", "value": "${patchPattern}"}
                        """,
                        "MEDIUM", "QUARANTINE", true, "30m",
                        "{\"patchPattern\": \"^20(1[0-9]|2[0-4])\"}"),
                generatedTemplate("CIS-V8", "4.8", "cis-unnecessary-service", "R-CMP-023",
                        "CIS 高危不必要服务端口",
                        "CIS Controls v8 4.8：终端连接高危或不必要服务端口时隔离端口并进入审批流程",
                        """
                        {"any": [
                          {"field": "event.dst_port", "op": "eq", "value": 23},
                          {"field": "event.dst_port", "op": "eq", "value": 135},
                          {"field": "event.dst_port", "op": "eq", "value": 139},
                          {"field": "event.dst_port", "op": "eq", "value": 445}
                        ]}
                        """,
                        "MEDIUM", "PORT_ISOLATE", true, "15m", null),
                generatedTemplate("CIS-V8", "5.4", "cis-admin-account-failure", "R-CMP-024",
                        "CIS 特权账号登录异常",
                        "CIS Controls v8 5.4：特权账号登录失败时限速并进入审批流程",
                        """
                        {"all": [
                          {"field": "user.name", "op": "in", "value": ["root", "admin", "administrator"]},
                          {"field": "event.type", "op": "eq", "value": "login.failed"}
                        ]}
                        """,
                        "HIGH", "RATE_LIMIT", true, "5m", null),
                generatedTemplate("CIS-V8", "7.6", "cis-vulnerability-remediation", "R-CMP-025",
                        "CIS 终端漏洞修复超期",
                        "CIS Controls v8 7.6：检测到漏洞且补丁级别低于基线时隔离并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "vulnerability.detected"},
                          {"field": "security.patch_level", "op": "matches", "value": "${patchPattern}"}
                        ]}
                        """,
                        "MEDIUM", "QUARANTINE", true, "30m",
                        "{\"patchPattern\": \"^20(1[0-9]|2[0-4])\"}"),
                generatedTemplate("CIS-V8", "8.2", "cis-audit-log-collection", "R-CMP-026",
                        "CIS 终端审计日志收集中断",
                        "CIS Controls v8 8.2：未受信任终端停止日志代理时隔离并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "agent.stop"},
                          {"field": "device.trusted", "op": "eq", "value": false}
                        ]}
                        """,
                        "HIGH", "QUARANTINE", true, "10m", null),
                generatedTemplate("CIS-V8", "12.4", "cis-unauthorized-port", "R-CMP-027",
                        "CIS 未授权端口通信",
                        "CIS Controls v8 12.4：终端通过未授权端口通信时阻断并进入审批流程",
                        """
                        {"field": "event.dst_port", "op": "in", "value": [4444, 5555, 6667, 31337]}
                        """,
                        "HIGH", "BLOCK", true, "10m", null),
                generatedTemplate("ISO27001-2022", "A.5.9", "iso-unmanaged-asset", "R-CMP-028",
                        "ISO 未纳管终端接入网络",
                        "ISO 27001 A.5.9：未登记或未授权资产接入网络时隔离并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "network.attach"},
                          {"field": "device.authorized", "op": "eq", "value": false}
                        ]}
                        """,
                        "HIGH", "QUARANTINE", true, "10m", null),
                generatedTemplate("ISO27001-2022", "A.5.15", "iso-access-control-failure", "R-CMP-029",
                        "ISO 异常账号登录失败",
                        "ISO 27001 A.5.15：默认或特权账号登录失败时限速并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "login.failed"},
                          {"field": "user.name", "op": "in", "value": ["root", "admin", "administrator", "guest"]}
                        ]}
                        """,
                        "HIGH", "RATE_LIMIT", true, "5m", null),
                generatedTemplate("ISO27001-2022", "A.8.1", "iso-endpoint-attestation", "R-CMP-030",
                        "ISO 终端设备可信状态异常",
                        "ISO 27001 A.8.1：终端可信验证失败时隔离并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "attest.failed"},
                          {"field": "device.trusted", "op": "eq", "value": false}
                        ]}
                        """,
                        "HIGH", "QUARANTINE", true, "10m", null),
                generatedTemplate("ISO27001-2022", "A.8.2", "iso-privileged-access", "R-CMP-031",
                        "ISO 特权访问登录失败",
                        "ISO 27001 A.8.2：特权账号登录失败时限速并进入审批流程",
                        """
                        {"all": [
                          {"field": "user.name", "op": "in", "value": ["root", "admin"]},
                          {"field": "event.type", "op": "eq", "value": "login.failed"}
                        ]}
                        """,
                        "HIGH", "RATE_LIMIT", true, "5m", null),
                generatedTemplate("ISO27001-2022", "A.8.3", "iso-information-access", "R-CMP-032",
                        "ISO 敏感信息未授权传输",
                        "ISO 27001 A.8.3：非受信任终端超阈值传输敏感信息时阻断并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "file.upload"},
                          {"field": "device.trusted", "op": "eq", "value": false},
                          {"field": "event.bytes", "op": "gt", "value": "${maxBytes}"}
                        ]}
                        """,
                        "HIGH", "BLOCK", true, "10m", "{\"maxBytes\": 5242880}"),
                generatedTemplate("ISO27001-2022", "A.8.8", "iso-vulnerability-management", "R-CMP-033",
                        "ISO 终端漏洞补丁超期",
                        "ISO 27001 A.8.8：检测到漏洞且补丁级别低于基线时隔离并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "vulnerability.detected"},
                          {"field": "security.patch_level", "op": "matches", "value": "${patchPattern}"}
                        ]}
                        """,
                        "MEDIUM", "QUARANTINE", true, "30m",
                        "{\"patchPattern\": \"^20(1[0-9]|2[0-4])\"}"),
                generatedTemplate("ISO27001-2022", "A.8.12", "iso-data-leakage-prevention", "R-CMP-034",
                        "ISO 终端数据泄露行为",
                        "ISO 27001 A.8.12：检测到终端数据外泄行为时阻断并进入审批流程",
                        """
                        {"field": "event.type", "op": "eq", "value": "data.exfil"}
                        """,
                        "HIGH", "BLOCK", true, "10m", null),
                generatedTemplate("ISO27001-2022", "A.8.16", "iso-monitoring-agent", "R-CMP-035",
                        "ISO 终端监控代理异常停止",
                        "ISO 27001 A.8.16：未受信任终端停止监控代理时隔离并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "agent.stop"},
                          {"field": "device.trusted", "op": "eq", "value": false}
                        ]}
                        """,
                        "HIGH", "QUARANTINE", true, "10m", null),
                generatedTemplate("ISO27001-2022", "A.8.20", "iso-network-security-egress", "R-CMP-036",
                        "ISO 终端非法外联",
                        "ISO 27001 A.8.20：终端非法外联时隔离并进入审批流程",
                        """
                        {"all": [
                          {"field": "event.type", "op": "eq", "value": "network.egress.unauthorized"},
                          {"field": "device.authorized", "op": "eq", "value": false}
                        ]}
                        """,
                        "HIGH", "QUARANTINE", true, "10m", null));
    }

    private static RuleTemplate generatedTemplate(
            String standardCode,
            String clauseId,
            String templateKey,
            String ruleId,
            String name,
            String description,
            String whenJson,
            String risk,
            String actionType,
            boolean requireApproval,
            String cooldown,
            String extraParamsJson) {
        if (name.length() > 40) {
            throw new IllegalStateException("合规模板规则名称超过 40 字符: " + templateKey);
        }
        ObjectNode ruleDsl = MAPPER.createObjectNode();
        ruleDsl.put("id", ruleId);
        ruleDsl.put("name", name);
        ruleDsl.put("version", 1);
        ruleDsl.put("dslVersion", 1);
        ruleDsl.set("scope", MAPPER.readTree("{\"tenant\": \"*\", \"region\": \"*\"}"));
        ruleDsl.set("when", MAPPER.readTree(whenJson));
        ruleDsl.put("risk", "${risk}");
        ObjectNode action = ruleDsl.putObject("action");
        action.put("type", "${actionType}");
        action.put("target", "device");
        action.put("requireApproval", "${requireApproval}");
        ruleDsl.putObject("window").put("cooldown", "${cooldown}");
        ObjectNode defaultParams = MAPPER.createObjectNode();
        defaultParams.put("risk", risk);
        defaultParams.put("actionType", actionType);
        defaultParams.put("requireApproval", requireApproval);
        defaultParams.put("cooldown", cooldown);
        if (extraParamsJson != null) {
            defaultParams.setAll((ObjectNode) MAPPER.readTree(extraParamsJson));
        }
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
                risk,
                actionType,
                "system",
                SEEDED_AT);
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
