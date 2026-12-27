#!/usr/bin/env python3
"""TCGP 单终端年化基础设施成本模型（M4-06、NFR-COST-01、系统设计 §10.1/§12.2）。

模型为开发态参数化核算工具：
- 资源清单按中心（共享）与区域（每区域）作用域归集，资源单价与负载参数可配置；
- 容量规划预留 20% 余量（reserveRatio），按租户、区域与环境分别分摊；
- 输出成本优化清单（含容量/可用性/安全影响与回滚约束）；
- 默认单价为开发态参考假设，不代表云厂商报价或目标环境真实成本（归 M6-08）。
"""

from __future__ import annotations

import argparse
import copy
import json
import math
import sys
from pathlib import Path
from typing import Any

DEFAULT_CONFIG = Path(__file__).with_name("cost-model.default.json")
ALLOWED_SCOPES = {"center", "region"}
ALLOWED_OPTIMIZATION_STATUS = {"candidate", "adopted", "prohibited"}
OPTIMIZATION_FIELDS = (
    "id",
    "title",
    "method",
    "capacityImpact",
    "availabilityImpact",
    "securityImpact",
    "rollbackConstraint",
    "status",
)
BOUNDARY = (
    "本模型为 M4 开发态成本核算与优化清单，默认资源规格取自系统设计 §10.1/§12.2，"
    "默认单价与负载参数为开发态参考假设，不构成云厂商报价或生产成本承诺；"
    "目标环境真实成本数据采集、单终端年化成本目标评审与采购决策归 M6-08。"
    "任何降本措施不得削弱跨可用区副本/主备、审计留存与 WORM、L3 脱敏、租户隔离与安全门禁。"
)


class CostModelError(ValueError):
    """成本模型配置或计算参数非法。"""


def load_config(path: str | Path = DEFAULT_CONFIG) -> dict[str, Any]:
    config_path = Path(path)
    try:
        raw = json.loads(config_path.read_text(encoding="utf-8"))
    except FileNotFoundError as exc:
        raise CostModelError(f"成本模型配置不存在：{config_path}") from exc
    except json.JSONDecodeError as exc:
        raise CostModelError(f"成本模型配置不是合法 JSON：{config_path}（{exc}）") from exc
    if not isinstance(raw, dict):
        raise CostModelError("成本模型配置顶层必须为 JSON 对象")
    return raw


def _require_mapping(value: Any, where: str) -> dict[str, Any]:
    if not isinstance(value, dict):
        raise CostModelError(f"{where} 必须为 JSON 对象")
    return value


def _require_list(value: Any, where: str) -> list[Any]:
    if not isinstance(value, list):
        raise CostModelError(f"{where} 必须为 JSON 数组")
    return value


def _require_string(value: Any, where: str) -> str:
    if not isinstance(value, str) or not value.strip():
        raise CostModelError(f"{where} 必须为非空字符串")
    return value.strip()


def _require_number(
    value: Any,
    where: str,
    *,
    minimum: float | None = None,
    exclusive_minimum: float | None = None,
) -> float:
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        raise CostModelError(f"{where} 必须为数字")
    number = float(value)
    if not math.isfinite(number):
        raise CostModelError(f"{where} 必须为有限数字")
    if minimum is not None and number < minimum:
        raise CostModelError(f"{where} 不得小于 {minimum}")
    if exclusive_minimum is not None and number <= exclusive_minimum:
        raise CostModelError(f"{where} 必须大于 {exclusive_minimum}")
    return number


def _require_int(value: Any, where: str, *, minimum: int = 1) -> int:
    if isinstance(value, bool) or not isinstance(value, int):
        raise CostModelError(f"{where} 必须为整数")
    if value < minimum:
        raise CostModelError(f"{where} 不得小于 {minimum}")
    return value


def validate_config(config: dict[str, Any]) -> dict[str, Any]:
    """校验配置结构、数值边界与分摊口径；返回校验后的引用（不修改原对象）。"""
    _require_mapping(config, "config")
    for key in (
        "version",
        "currency",
        "environment",
        "deployment",
        "workload",
        "unitPrices",
        "tenants",
        "components",
        "optimizations",
    ):
        if key not in config:
            raise CostModelError(f"配置缺少字段：{key}")

    _require_string(config["version"], "version")
    _require_string(config["currency"], "currency")
    selected_environment = _require_string(config["environment"], "environment")

    deployment = _require_mapping(config["deployment"], "deployment")
    _require_int(deployment.get("regions"), "deployment.regions")
    _require_int(deployment.get("terminalsPerRegion"), "deployment.terminalsPerRegion")
    reserve_ratio = _require_number(deployment.get("reserveRatio"), "deployment.reserveRatio", minimum=0.0)
    if reserve_ratio >= 1:
        raise CostModelError("deployment.reserveRatio 必须小于 1")
    scales = _require_mapping(deployment.get("environmentScales"), "deployment.environmentScales")
    if not scales:
        raise CostModelError("deployment.environmentScales 不能为空")
    for env_name, scale in scales.items():
        _require_string(env_name, "deployment.environmentScales 键")
        _require_number(scale, f"deployment.environmentScales.{env_name}", exclusive_minimum=0.0)
    if selected_environment not in scales:
        raise CostModelError(
            f"environment={selected_environment} 未在 deployment.environmentScales 中定义"
        )

    workload = _require_mapping(config["workload"], "workload")
    online_rate = _require_number(workload.get("onlineRate"), "workload.onlineRate", exclusive_minimum=0.0)
    if online_rate > 1:
        raise CostModelError("workload.onlineRate 必须在 (0, 1] 范围内")
    _require_number(
        workload.get("eventsPerDeviceHour"), "workload.eventsPerDeviceHour", exclusive_minimum=0.0
    )
    peak_multiplier = _require_number(
        workload.get("peakMultiplier"), "workload.peakMultiplier", minimum=1.0
    )
    if peak_multiplier < 1:
        raise CostModelError("workload.peakMultiplier 不得小于 1")
    _require_number(workload.get("eventSizeKb"), "workload.eventSizeKb", exclusive_minimum=0.0)
    compression_ratio = _require_number(
        workload.get("compressionRatio"), "workload.compressionRatio", minimum=1.0
    )
    if compression_ratio < 1:
        raise CostModelError("workload.compressionRatio 不得小于 1")
    _require_number(
        workload.get("objectRetentionDays"), "workload.objectRetentionDays", exclusive_minimum=0.0
    )

    prices = _require_mapping(config["unitPrices"], "unitPrices")
    for key in ("vcpuMonth", "memoryGiBMonth", "ssdGiBMonth", "objectStorageGiBMonth"):
        _require_number(prices.get(key), f"unitPrices.{key}", minimum=0.0)

    tenants = _require_list(config["tenants"], "tenants")
    if not tenants:
        raise CostModelError("tenants 不能为空")
    tenant_ids: set[str] = set()
    share_sum = 0.0
    for index, raw_tenant in enumerate(tenants):
        tenant = _require_mapping(raw_tenant, f"tenants[{index}]")
        tenant_id = _require_string(tenant.get("id"), f"tenants[{index}].id")
        _require_string(tenant.get("name"), f"tenants[{index}].name")
        if tenant_id in tenant_ids:
            raise CostModelError(f"tenants 存在重复 id：{tenant_id}")
        tenant_ids.add(tenant_id)
        share = _require_number(tenant.get("share"), f"tenants[{index}].share", exclusive_minimum=0.0)
        if share > 1:
            raise CostModelError(f"tenants[{index}].share 不得大于 1")
        share_sum += share
    if not math.isclose(share_sum, 1.0, rel_tol=0.0, abs_tol=1e-6):
        raise CostModelError(f"tenants 分摊比例合计必须为 1.0，当前为 {share_sum}")

    components = _require_list(config["components"], "components")
    if not components:
        raise CostModelError("components 不能为空")
    component_ids: set[str] = set()
    for index, raw_component in enumerate(components):
        where = f"components[{index}]"
        component = _require_mapping(raw_component, where)
        component_id = _require_string(component.get("id"), f"{where}.id")
        _require_string(component.get("name"), f"{where}.name")
        if component_id in component_ids:
            raise CostModelError(f"components 存在重复 id：{component_id}")
        component_ids.add(component_id)
        scope = _require_string(component.get("scope"), f"{where}.scope")
        if scope not in ALLOWED_SCOPES:
            raise CostModelError(f"{where}.scope 必须为 center 或 region")
        _require_int(component.get("replicas"), f"{where}.replicas")
        vcpu = _require_number(component.get("vcpu", 0), f"{where}.vcpu", minimum=0.0)
        memory = _require_number(component.get("memoryGiB", 0), f"{where}.memoryGiB", minimum=0.0)
        ssd = _require_number(component.get("ssdGiB", 0), f"{where}.ssdGiB", minimum=0.0)
        from_workload = component.get("objectStorageFromWorkload", False)
        if not isinstance(from_workload, bool):
            raise CostModelError(f"{where}.objectStorageFromWorkload 必须为布尔值")
        object_storage = _require_number(
            component.get("objectStorageGiB", 0), f"{where}.objectStorageGiB", minimum=0.0
        )
        if not from_workload and vcpu == 0 and memory == 0 and ssd == 0 and object_storage == 0:
            raise CostModelError(f"{where} 至少需要一项非零资源规格")

    optimizations = _require_list(config["optimizations"], "optimizations")
    if not optimizations:
        raise CostModelError("optimizations 不能为空")
    optimization_ids: set[str] = set()
    for index, raw_item in enumerate(optimizations):
        where = f"optimizations[{index}]"
        item = _require_mapping(raw_item, where)
        for field in OPTIMIZATION_FIELDS:
            _require_string(item.get(field), f"{where}.{field}")
        item_id = item["id"].strip()
        if item_id in optimization_ids:
            raise CostModelError(f"optimizations 存在重复 id：{item_id}")
        optimization_ids.add(item_id)
        if item["status"].strip() not in ALLOWED_OPTIMIZATION_STATUS:
            raise CostModelError(
                f"{where}.status 必须为 candidate、adopted 或 prohibited"
            )
    return config


def compute_model(
    config: dict[str, Any],
    *,
    regions: int | None = None,
    terminals_per_region: int | None = None,
    reserve_ratio: float | None = None,
    environment: str | None = None,
) -> dict[str, Any]:
    """按配置计算成本、分摊与优化清单，不修改入参。"""
    validate_config(config)
    effective = copy.deepcopy(config)
    deployment = effective["deployment"]
    workload = effective["workload"]
    prices = effective["unitPrices"]

    selected_regions = (
        _require_int(regions, "regions") if regions is not None else int(deployment["regions"])
    )
    selected_terminals = (
        _require_int(terminals_per_region, "terminals_per_region")
        if terminals_per_region is not None
        else int(deployment["terminalsPerRegion"])
    )
    selected_reserve = (
        _require_number(reserve_ratio, "reserve_ratio", minimum=0.0)
        if reserve_ratio is not None
        else float(deployment["reserveRatio"])
    )
    if selected_reserve >= 1:
        raise CostModelError("reserve_ratio 必须小于 1")
    selected_environment = environment or str(effective["environment"])
    scales = deployment["environmentScales"]
    if selected_environment not in scales:
        raise CostModelError(
            f"environment={selected_environment} 未在 deployment.environmentScales 中定义"
        )

    online_rate = float(workload["onlineRate"])
    events_per_device_hour = float(workload["eventsPerDeviceHour"])
    peak_multiplier = float(workload["peakMultiplier"])
    event_size_kb = float(workload["eventSizeKb"])
    compression_ratio = float(workload["compressionRatio"])
    object_retention_days = float(workload["objectRetentionDays"])

    eps_avg = selected_terminals * online_rate * events_per_device_hour / 3600.0
    eps_peak = eps_avg * peak_multiplier
    daily_raw_gib = eps_avg * 86400.0 * event_size_kb / (1024.0 * 1024.0)
    daily_compressed_gib = daily_raw_gib / compression_ratio
    object_storage_gib_from_workload = daily_compressed_gib * object_retention_days

    vcpu_price = float(prices["vcpuMonth"])
    memory_price = float(prices["memoryGiBMonth"])
    ssd_price = float(prices["ssdGiBMonth"])
    object_price = float(prices["objectStorageGiBMonth"])

    component_results: list[dict[str, Any]] = []
    center_monthly = 0.0
    region_monthly_per_region = 0.0
    for component in effective["components"]:
        replicas = int(component["replicas"])
        vcpu = float(component.get("vcpu", 0))
        memory = float(component.get("memoryGiB", 0))
        ssd = float(component.get("ssdGiB", 0))
        from_workload = bool(component.get("objectStorageFromWorkload", False))
        object_storage = (
            object_storage_gib_from_workload
            if from_workload
            else float(component.get("objectStorageGiB", 0))
        )
        monthly = replicas * (
            vcpu * vcpu_price
            + memory * memory_price
            + ssd * ssd_price
            + object_storage * object_price
        )
        scope = component["scope"]
        monthly_total = monthly * (selected_regions if scope == "region" else 1)
        if scope == "center":
            center_monthly += monthly_total
        else:
            region_monthly_per_region += monthly
        component_results.append(
            {
                "id": component["id"],
                "name": component["name"],
                "scope": scope,
                "replicas": replicas,
                "vcpu": vcpu,
                "memoryGiB": memory,
                "ssdGiB": ssd,
                "objectStorageGiB": round(object_storage, 6),
                "objectStorageFromWorkload": from_workload,
                "monthlyPerScopeUnit": round(monthly, 6),
                "monthlyTotal": round(monthly_total, 6),
                "source": component.get("source", ""),
            }
        )

    region_monthly_total = region_monthly_per_region * selected_regions
    monthly_base = center_monthly + region_monthly_total
    annual_base = monthly_base * 12.0
    provisioned_monthly = monthly_base * (1.0 + selected_reserve)
    provisioned_annual = provisioned_monthly * 12.0
    total_terminals = selected_terminals * selected_regions
    per_terminal_annual = provisioned_annual / total_terminals
    per_region_annual = provisioned_annual / selected_regions

    region_allocations: list[dict[str, Any]] = []
    for index in range(1, selected_regions + 1):
        region_provisioned_monthly = (region_monthly_per_region + center_monthly / selected_regions) * (
            1.0 + selected_reserve
        )
        region_annual = region_provisioned_monthly * 12.0
        region_allocations.append(
            {
                "regionIndex": index,
                "annualProvisioned": round(region_annual, 6),
                "perTerminalAnnual": round(region_annual / selected_terminals, 6),
            }
        )

    tenant_allocations: list[dict[str, Any]] = []
    for tenant in effective["tenants"]:
        share = float(tenant["share"])
        allocated_annual = provisioned_annual * share
        approx_terminals = total_terminals * share
        tenant_allocations.append(
            {
                "tenantId": tenant["id"],
                "name": tenant["name"],
                "share": share,
                "approxTerminals": round(approx_terminals, 2),
                "annualProvisioned": round(allocated_annual, 6),
                "perTerminalAnnual": round(
                    allocated_annual / approx_terminals if approx_terminals else 0.0, 6
                ),
            }
        )

    environment_allocations: list[dict[str, Any]] = []
    for env_name, raw_scale in scales.items():
        scale = float(raw_scale)
        env_annual = provisioned_annual * scale
        environment_allocations.append(
            {
                "environment": env_name,
                "scale": scale,
                "selected": env_name == selected_environment,
                "annualProvisioned": round(env_annual, 6),
                "perTerminalAnnual": round(env_annual / total_terminals, 6),
            }
        )

    month_key = f"{selected_environment}:{selected_regions}regions:{total_terminals}terminals"
    return {
        "modelVersion": effective["version"],
        "currency": effective["currency"],
        "environment": selected_environment,
        "scopeKey": month_key,
        "regions": selected_regions,
        "terminalsPerRegion": selected_terminals,
        "terminalsTotal": total_terminals,
        "reserveRatio": selected_reserve,
        "unitPrices": {
            "vcpuMonth": vcpu_price,
            "memoryGiBMonth": memory_price,
            "ssdGiBMonth": ssd_price,
            "objectStorageGiBMonth": object_price,
        },
        "environmentScales": {str(k): float(v) for k, v in scales.items()},
        "workload": {
            "onlineRate": online_rate,
            "eventsPerDeviceHour": events_per_device_hour,
            "peakMultiplier": peak_multiplier,
            "eventSizeKb": event_size_kb,
            "compressionRatio": compression_ratio,
            "objectRetentionDays": object_retention_days,
            "epsAvg": round(eps_avg, 6),
            "epsPeak": round(eps_peak, 6),
            "dailyRawGibPerRegion": round(daily_raw_gib, 6),
            "dailyCompressedGibPerRegion": round(daily_compressed_gib, 6),
            "objectStorageGibPerRegion": round(object_storage_gib_from_workload, 6),
        },
        "components": component_results,
        "monthlyBase": round(monthly_base, 6),
        "monthlyByScope": {
            "center": round(center_monthly, 6),
            "region": round(region_monthly_total, 6),
            "regionPerRegion": round(region_monthly_per_region, 6),
        },
        "annualBase": round(annual_base, 6),
        "provisionedMonthly": round(provisioned_monthly, 6),
        "provisionedAnnual": round(provisioned_annual, 6),
        "perTerminalAnnual": round(per_terminal_annual, 6),
        "perRegionAnnual": round(per_region_annual, 6),
        "allocation": {
            "byRegion": region_allocations,
            "byTenant": tenant_allocations,
            "byEnvironment": environment_allocations,
        },
        "optimizations": [
            {
                "id": item["id"],
                "title": item["title"],
                "method": item["method"],
                "capacityImpact": item["capacityImpact"],
                "availabilityImpact": item["availabilityImpact"],
                "securityImpact": item["securityImpact"],
                "rollbackConstraint": item["rollbackConstraint"],
                "status": item["status"],
            }
            for item in effective["optimizations"]
        ],
        "boundary": BOUNDARY,
    }


def _cell(value: Any) -> str:
    return str(value).replace("|", "\\|").replace("\n", " ")


def _money(value: float, currency: str) -> str:
    return f"{value:,.2f} {currency}"


def _document_metadata() -> list[str]:
    """STD-DOC-001 文档元数据与修订记录头部（生成文档同步维护）。"""
    return [
        "| 项 | 内容 |",
        "|---|---|",
        "| 文档编号 | TCGP-COST-001 |",
        "| 版本 | V1.0 |",
        "| 状态 | 已发布 |",
        "| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |",
        "| 归口人 | 开发者 |",
        "| 作者 | 开发者 |",
        "| 评审人 | 自审 + AI 复核（2026-12-26） |",
        "| 发布日期 | 2026-12-26 |",
        "| 关联文档 | docs/milestone-6-issues.md；docs/design/system-design.md |",
        "",
        "## 修订记录",
        "",
        "| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |",
        "|---|---|---|---|---|",
        "| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（生成模板同步，不改变成本参数与核算结果） | 开发者 | 文档治理 |",
        "",
    ]


def render_markdown(result: dict[str, Any]) -> str:
    """将计算结果渲染为可读的 Markdown 报告（用于 docs/cost-model.md 与评审材料）。"""
    currency = str(result["currency"])
    workload = result["workload"]
    prices = result["unitPrices"]
    lines: list[str] = []
    lines.append("# 单终端年化基础设施成本模型与优化清单（开发态）")
    lines.append("")
    lines.extend(_document_metadata())
    lines.append(
        "> 由 `python3 scripts/release/cost_model.py --format markdown` 生成；"
        "默认资源配置取自系统设计 §10.1/§12.2，单价与负载参数为开发态参考假设，"
        "目标环境真实成本核算与评审归 M6-08。"
    )
    lines.append("")
    lines.append("| 项 | 内容 |")
    lines.append("|---|---|")
    lines.append("| 模型版本 | " + _cell(result["modelVersion"]) + " |")
    lines.append("| 环境 | " + _cell(result["environment"]) + " |")
    lines.append("| 币种 | " + _cell(currency) + " |")
    lines.append("| 区域数 | " + str(result["regions"]) + " |")
    lines.append("| 单区域终端数 | " + str(result["terminalsPerRegion"]) + " |")
    lines.append("| 终端总数 | " + str(result["terminalsTotal"]) + " |")
    lines.append("| 容量预留余量 | " + f"{result['reserveRatio'] * 100:.1f}%" + " |")
    lines.append("| 范围键 | " + _cell(result["scopeKey"]) + " |")
    lines.append("")
    lines.append("## 1. 模型与分摊口径")
    lines.append("")
    lines.append("按系统设计 §10.1：")
    lines.append("")
    lines.append("```text")
    lines.append("EPS_avg   = N_device × R_online × E_hour ÷ 3600")
    lines.append("EPS_peak  = EPS_avg × K_peak")
    lines.append("日增原始量 = EPS_avg × 86400 × S_event")
    lines.append("日增压缩后 = 日增原始量 ÷ C_ratio")
    lines.append("对象存储  = 日增压缩后 × 对象保留天数")
    lines.append("月成本    = Σ(资源单价 × 规格 × 副本) + 对象存储费用")
    lines.append("年化成本  = 月成本 × 12 × (1 + 容量预留余量)")
    lines.append("单终端年化成本 = 年化成本 ÷ 终端总数")
    lines.append("```")
    lines.append("")
    lines.append("- 资源单价口径：`vcpuMonth` 为每 vCPU 每月、`memoryGiBMonth` 为每 GiB 内存每月、"
                 "`ssdGiBMonth` 为每 GiB SSD 每月、`objectStorageGiBMonth` 为每 GiB 对象存储每月。")
    lines.append("- 分摊口径：中心共享资源（`scope=center`）按区域数均摊；区域资源（`scope=region`）按区域直接归集；"
                 "租户按配置 `share` 分摊总年化成本；环境按 `environmentScales` 以生产清单为基线缩放归集；"
                 "所有分摊均含容量预留余量并汇总回总年化成本。")
    lines.append("")
    lines.append("## 2. 默认参数与工作负载核算")
    lines.append("")
    lines.append("| 参数 | 值 |")
    lines.append("|---|---|")
    lines.append(f"| 在线率 R_online | {workload['onlineRate']} |")
    lines.append(f"| 每终端每小时事件数 E_hour | {workload['eventsPerDeviceHour']:.0f} |")
    lines.append(f"| 峰值倍数 K_peak | {workload['peakMultiplier']} |")
    lines.append(f"| 单事件大小 S_event | {workload['eventSizeKb']} KB |")
    lines.append(f"| 压缩比 C_ratio | {workload['compressionRatio']} |")
    lines.append(f"| 对象存储保留天数 | {workload['objectRetentionDays']:.0f} 天 |")
    lines.append(f"| 平均吞吐 EPS_avg | {workload['epsAvg']:,.2f} EPS |")
    lines.append(f"| 峰值吞吐 EPS_peak | {workload['epsPeak']:,.2f} EPS |")
    lines.append(f"| 单区域日增原始量 | {workload['dailyRawGibPerRegion']:,.2f} GiB |")
    lines.append(f"| 单区域日增压缩后 | {workload['dailyCompressedGibPerRegion']:,.2f} GiB |")
    lines.append(f"| 单区域对象存储容量 | {workload['objectStorageGibPerRegion']:,.2f} GiB |")
    lines.append("")
    lines.append("| 资源单价 | 数值 |")
    lines.append("|---|---|")
    lines.append(f"| vCPU 月单价 | {prices['vcpuMonth']:,.2f} {currency} |")
    lines.append(f"| 内存 GiB 月单价 | {prices['memoryGiBMonth']:,.2f} {currency} |")
    lines.append(f"| SSD GiB 月单价 | {prices['ssdGiBMonth']:,.2f} {currency} |")
    lines.append(f"| 对象存储 GiB 月单价 | {prices['objectStorageGiBMonth']:,.4f} {currency} |")
    lines.append("")
    lines.append("## 3. 成本核算结果")
    lines.append("")
    lines.append("| 指标 | 值 |")
    lines.append("|---|---|")
    lines.append(f"| 月基础成本（未含预留） | {_money(result['monthlyBase'], currency)} |")
    lines.append(f"| 年基础成本（未含预留） | {_money(result['annualBase'], currency)} |")
    lines.append(f"| 月预留成本（含 {result['reserveRatio'] * 100:.1f}% 余量） | "
                 f"{_money(result['provisionedMonthly'], currency)} |")
    lines.append(f"| 年预留成本（含 {result['reserveRatio'] * 100:.1f}% 余量） | "
                 f"{_money(result['provisionedAnnual'], currency)} |")
    lines.append(f"| 单区域年化成本 | {_money(result['perRegionAnnual'], currency)} |")
    lines.append(f"| **单终端年化成本** | **{_money(result['perTerminalAnnual'], currency)}** |")
    lines.append("")
    lines.append("| 作用域 | 月基础成本 |")
    lines.append("|---|---|")
    lines.append(f"| 中心共享（一次） | {_money(result['monthlyByScope']['center'], currency)} |")
    lines.append(f"| 区域（每区域） | {_money(result['monthlyByScope']['regionPerRegion'], currency)} |")
    lines.append(f"| 区域合计（{result['regions']} 区域） | "
                 f"{_money(result['monthlyByScope']['region'], currency)} |")
    lines.append("")
    lines.append("### 3.1 组件明细")
    lines.append("")
    lines.append(
        "| 组件 | 作用域 | 副本 | vCPU | 内存 GiB | SSD GiB | 对象存储 GiB | 单作用域月成本 | 总月成本 | 规格来源 |"
    )
    lines.append("|---|---|---|---|---|---|---|---|---|---|")
    for component in result["components"]:
        lines.append(
            "| "
            + " | ".join(
                [
                    _cell(component["name"]),
                    _cell(component["scope"]),
                    str(component["replicas"]),
                    f"{component['vcpu']:g}",
                    f"{component['memoryGiB']:g}",
                    f"{component['ssdGiB']:g}",
                    f"{component['objectStorageGiB']:,.2f}",
                    _money(component["monthlyPerScopeUnit"], currency),
                    _money(component["monthlyTotal"], currency),
                    _cell(component["source"]),
                ]
            )
            + " |"
        )
    lines.append("")
    lines.append("## 4. 分摊结果")
    lines.append("")
    lines.append("### 4.1 按区域分摊")
    lines.append("")
    lines.append("| 区域序号 | 年化成本（含预留） | 单终端年化成本 |")
    lines.append("|---|---|---|")
    for region in result["allocation"]["byRegion"]:
        lines.append(
            f"| {region['regionIndex']} | {_money(region['annualProvisioned'], currency)} | "
            f"{_money(region['perTerminalAnnual'], currency)} |"
        )
    lines.append("")
    lines.append("### 4.2 按租户分摊")
    lines.append("")
    lines.append("| 租户 | 名称 | 分摊比例 | 折算终端数 | 年化成本（含预留） | 单终端年化成本 |")
    lines.append("|---|---|---|---|---|---|")
    for tenant in result["allocation"]["byTenant"]:
        lines.append(
            f"| {_cell(tenant['tenantId'])} | {_cell(tenant['name'])} | {tenant['share'] * 100:.2f}% | "
            f"{tenant['approxTerminals']:,.2f} | {_money(tenant['annualProvisioned'], currency)} | "
            f"{_money(tenant['perTerminalAnnual'], currency)} |"
        )
    lines.append("")
    lines.append("### 4.3 按环境归集")
    lines.append("")
    lines.append("| 环境 | 缩放系数 | 当前选中 | 年化成本（含预留） | 单终端年化成本 |")
    lines.append("|---|---|---|---|---|")
    for env in result["allocation"]["byEnvironment"]:
        lines.append(
            f"| {_cell(env['environment'])} | {env['scale']:.2f} | "
            f"{'是' if env['selected'] else '否'} | {_money(env['annualProvisioned'], currency)} | "
            f"{_money(env['perTerminalAnnual'], currency)} |"
        )
    lines.append("")
    lines.append("> 环境缩放说明：生产=1.0；预发沿用系统设计 §12.1“生产同构四分之一规模”=0.25；"
                 "开发/测试按单区域最小化部署参考假设=0.1。缩放仅用于成本归集，不代表已部署规模；"
                 "非生产环境仍不得降低审计、脱敏与租户隔离要求。")
    lines.append("")
    lines.append("## 5. 成本优化清单")
    lines.append("")
    lines.append("| 编号 | 优化项 | 状态 | 方式 | 容量影响 | 可用性影响 | 安全影响 | 回滚约束 |")
    lines.append("|---|---|---|---|---|---|---|---|")
    for item in result["optimizations"]:
        lines.append(
            "| "
            + " | ".join(
                [
                    _cell(item["id"]),
                    _cell(item["title"]),
                    _cell(item["status"]),
                    _cell(item["method"]),
                    _cell(item["capacityImpact"]),
                    _cell(item["availabilityImpact"]),
                    _cell(item["securityImpact"]),
                    _cell(item["rollbackConstraint"]),
                ]
            )
            + " |"
        )
    lines.append("")
    lines.append("## 6. 复现与验证")
    lines.append("")
    lines.append("```bash")
    lines.append("# 默认开发态核算（Markdown 报告）")
    lines.append("python3 scripts/release/cost_model.py --format markdown")
    lines.append("")
    lines.append("# 参数化示例：2 区域、每区域 50,000 终端、预留 15%、staging 环境")
    lines.append(
        "python3 scripts/release/cost_model.py --format json --regions 2 "
        "--terminals-per-region 50000 --reserve-ratio 0.15 --environment staging"
    )
    lines.append("")
    lines.append("# 校验与测试")
    lines.append("python3 -m unittest scripts/release/test_cost_model.py")
    lines.append("python3 scripts/check_docs.py")
    lines.append("make verify-strict")
    lines.append("```")
    lines.append("")
    lines.append("## 7. 边界与 M6-08 移交")
    lines.append("")
    lines.append(result["boundary"])
    lines.append("")
    lines.append(
        "M6-08 需以目标环境实际云/机房账单、压测结果与采购报价替换默认单价与规格，复核单终端年化成本目标；"
        "任何优化清单项在目标环境实施前需通过容量、可用性与安全复核并保留回滚方案。"
    )
    lines.append("")
    return "\n".join(lines)


def _build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        description="TCGP 单终端年化基础设施成本模型（M4-06、NFR-COST-01）"
    )
    parser.add_argument(
        "--config",
        default=str(DEFAULT_CONFIG),
        help=f"成本模型 JSON 配置路径（默认 {DEFAULT_CONFIG.name}）",
    )
    parser.add_argument("--regions", type=int, help="区域数覆盖值")
    parser.add_argument(
        "--terminals-per-region",
        type=int,
        help="单区域终端数覆盖值",
    )
    parser.add_argument(
        "--reserve-ratio",
        type=float,
        help="容量预留余量覆盖值（0–1，例如 0.2 表示预留 20%%）",
    )
    parser.add_argument("--environment", help="归集环境（需在 environmentScales 中定义）")
    parser.add_argument(
        "--format",
        choices=("json", "markdown"),
        default="json",
        help="输出格式（默认 json）",
    )
    parser.add_argument("--output", help="写入文件路径（默认输出到标准输出）")
    return parser


def main(argv: list[str] | None = None) -> int:
    args = _build_parser().parse_args(argv)
    try:
        config = load_config(args.config)
        result = compute_model(
            config,
            regions=args.regions,
            terminals_per_region=args.terminals_per_region,
            reserve_ratio=args.reserve_ratio,
            environment=args.environment,
        )
    except CostModelError as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 2
    if args.format == "markdown":
        rendered = render_markdown(result)
    else:
        rendered = json.dumps(result, ensure_ascii=False, indent=2) + "\n"
    if args.output:
        output_path = Path(args.output)
        output_path.parent.mkdir(parents=True, exist_ok=True)
        output_path.write_text(rendered, encoding="utf-8")
    else:
        sys.stdout.write(rendered)
    return 0


if __name__ == "__main__":
    sys.exit(main())
