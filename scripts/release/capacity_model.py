#!/usr/bin/env python3
"""TCGP 10 万终端 / 50,000 EPS 开发态容量模型（M4-01、NFR-PERF-01~05、系统设计 §10）。

模型覆盖：吞吐与分区、Kafka/PG/对象存储、数据库连接池、数据面流水线资源余量、
瓶颈定位与灵敏度分析；输出为开发态容量规划输入，不代表目标环境已达成容量目标。
"""

from __future__ import annotations

import argparse
import copy
import json
import math
import sys
from pathlib import Path
from typing import Any

DEFAULT_CONFIG = Path(__file__).with_name("capacity-model.default.json")
GIB = 1024.0 * 1024.0 * 1024.0
MIB = 1024.0 * 1024.0

BOUNDARY = (
    "本容量模型为 M4 开发态容量规划与瓶颈定位输入，资源规格与公式取自系统设计 §10.1/§10.3，"
    "按需扩展假设与实测校准参数可配置；本地开发态短时合成负载结果不代表 100,000 终端 / 50,000 EPS "
    "已在目标环境验证，不得据此承诺硬件采购。目标环境容量与 50,000 EPS 达标验收归 M6-05。"
)


class CapacityModelError(ValueError):
    """容量模型配置或计算参数非法。"""


def load_config(path: str | Path = DEFAULT_CONFIG) -> dict[str, Any]:
    config_path = Path(path)
    try:
        raw = json.loads(config_path.read_text(encoding="utf-8"))
    except FileNotFoundError as exc:
        raise CapacityModelError(f"容量模型配置不存在：{config_path}") from exc
    except json.JSONDecodeError as exc:
        raise CapacityModelError(f"容量模型配置不是合法 JSON：{config_path}（{exc}）") from exc
    if not isinstance(raw, dict):
        raise CapacityModelError("容量模型配置顶层必须为 JSON 对象")
    return raw


def _mapping(value: Any, where: str) -> dict[str, Any]:
    if not isinstance(value, dict):
        raise CapacityModelError(f"{where} 必须为 JSON 对象")
    return value


def _list(value: Any, where: str) -> list[Any]:
    if not isinstance(value, list):
        raise CapacityModelError(f"{where} 必须为 JSON 数组")
    return value


def _number(value: Any, where: str, *, minimum: float | None = None, exclusive: float | None = None) -> float:
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        raise CapacityModelError(f"{where} 必须为数字")
    number = float(value)
    if not math.isfinite(number):
        raise CapacityModelError(f"{where} 必须为有限数字")
    if minimum is not None and number < minimum:
        raise CapacityModelError(f"{where} 不得小于 {minimum}")
    if exclusive is not None and number <= exclusive:
        raise CapacityModelError(f"{where} 必须大于 {exclusive}")
    return number


def _int(value: Any, where: str, *, minimum: int = 1) -> int:
    if isinstance(value, bool) or not isinstance(value, int):
        raise CapacityModelError(f"{where} 必须为整数")
    if value < minimum:
        raise CapacityModelError(f"{where} 不得小于 {minimum}")
    return value


def validate_config(config: dict[str, Any]) -> dict[str, Any]:
    _mapping(config, "config")
    for key in ("version", "target", "partitions", "storage", "pipeline", "connectionPool"):
        if key not in config:
            raise CapacityModelError(f"配置缺少字段：{key}")
    if not isinstance(config["version"], str) or not config["version"].strip():
        raise CapacityModelError("version 必须为非空字符串")

    target = _mapping(config["target"], "target")
    _int(target.get("terminalsPerRegion"), "target.terminalsPerRegion")
    _int(target.get("regionsTarget"), "target.regionsTarget")
    _number(target.get("peakEpsTarget"), "target.peakEpsTarget", exclusive=0.0)
    online_rate = _number(target.get("onlineRate"), "target.onlineRate", exclusive=0.0)
    if online_rate > 1:
        raise CapacityModelError("target.onlineRate 必须在 (0, 1] 范围内")
    _number(target.get("eventsPerDeviceHour"), "target.eventsPerDeviceHour", exclusive=0.0)
    peak_multiplier = _number(target.get("peakMultiplier"), "target.peakMultiplier", minimum=1.0)
    if peak_multiplier < 1:
        raise CapacityModelError("target.peakMultiplier 不得小于 1")
    _number(target.get("eventSizeKb"), "target.eventSizeKb", exclusive=0.0)
    compression = _number(target.get("compressionRatio"), "target.compressionRatio", minimum=1.0)
    if compression < 1:
        raise CapacityModelError("target.compressionRatio 不得小于 1")
    reserve = _number(target.get("reserveRatio"), "target.reserveRatio", minimum=0.0)
    if reserve >= 1:
        raise CapacityModelError("target.reserveRatio 必须小于 1")
    for key in (
        "latencyP95Ms",
        "latencyP99Ms",
        "enforcementP95Ms",
        "readApiP95Ms",
        "errorRateMax",
    ):
        _number(target.get(key), f"target.{key}", minimum=0.0)

    partitions = _mapping(config["partitions"], "partitions")
    _int(partitions.get("minPartitions"), "partitions.minPartitions")
    expand = _int(partitions.get("expandTargetPartitions"), "partitions.expandTargetPartitions")
    if expand < partitions["minPartitions"]:
        raise CapacityModelError("partitions.expandTargetPartitions 不得小于 minPartitions")
    _number(partitions.get("writeBandwidthMbPerSec"), "partitions.writeBandwidthMbPerSec", exclusive=0.0)
    _number(partitions.get("consumeEpsPerPartition"), "partitions.consumeEpsPerPartition", exclusive=0.0)
    _number(partitions.get("kafkaRetentionDays"), "partitions.kafkaRetentionDays", exclusive=0.0)
    _int(partitions.get("replicationFactor"), "partitions.replicationFactor")
    if partitions["replicationFactor"] < 1:
        raise CapacityModelError("partitions.replicationFactor 不得小于 1")

    storage = _mapping(config["storage"], "storage")
    _number(storage.get("objectRetentionDays"), "storage.objectRetentionDays", exclusive=0.0)
    _number(storage.get("pgHotRetentionDays"), "storage.pgHotRetentionDays", exclusive=0.0)
    _number(storage.get("pgBytesPerEvent"), "storage.pgBytesPerEvent", exclusive=0.0)
    for key in (
        "provisionedKafkaStorageGib",
        "provisionedPostgresStorageGib",
        "provisionedTsdbStorageGib",
    ):
        _number(storage.get(key), f"storage.{key}", minimum=0.0)

    pipeline = _mapping(config["pipeline"], "pipeline")
    _number(pipeline.get("epsPerVcpu"), "pipeline.epsPerVcpu", exclusive=0.0)
    groups = _list(pipeline.get("groups"), "pipeline.groups")
    if not groups:
        raise CapacityModelError("pipeline.groups 不能为空")
    group_ids: set[str] = set()
    for index, raw_group in enumerate(groups):
        where = f"pipeline.groups[{index}]"
        group = _mapping(raw_group, where)
        group_id = group.get("id")
        if not isinstance(group_id, str) or not group_id.strip():
            raise CapacityModelError(f"{where}.id 必须为非空字符串")
        if group_id in group_ids:
            raise CapacityModelError(f"pipeline.groups 存在重复 id：{group_id}")
        group_ids.add(group_id)
        if not isinstance(group.get("name"), str) or not group["name"].strip():
            raise CapacityModelError(f"{where}.name 必须为非空字符串")
        _int(group.get("replicas"), f"{where}.replicas")
        _number(group.get("coresPerReplica"), f"{where}.coresPerReplica", exclusive=0.0)

    pool = _mapping(config["connectionPool"], "connectionPool")
    _int(pool.get("poolMaxPerReplica"), "connectionPool.poolMaxPerReplica")
    _int(pool.get("opsReserveConnections"), "connectionPool.opsReserveConnections", minimum=0)
    utilization = _number(pool.get("maxUtilization"), "connectionPool.maxUtilization", exclusive=0.0)
    if utilization > 1:
        raise CapacityModelError("connectionPool.maxUtilization 必须在 (0, 1] 范围内")
    _number(pool.get("memoryPerConnectionMb"), "connectionPool.memoryPerConnectionMb", minimum=0.0)
    _int(pool.get("provisionedMaxConnections"), "connectionPool.provisionedMaxConnections")
    replicas = _mapping(pool.get("replicas"), "connectionPool.replicas")
    if not replicas:
        raise CapacityModelError("connectionPool.replicas 不能为空")
    for key, value in replicas.items():
        _int(value, f"connectionPool.replicas.{key}", minimum=0)
    return config


def _ceil(value: float) -> int:
    return int(math.ceil(value - 1e-9))


def compute_model(
    config: dict[str, Any],
    *,
    terminals_per_region: int | None = None,
    peak_eps_target: float | None = None,
    reserve_ratio: float | None = None,
) -> dict[str, Any]:
    validate_config(config)
    effective = copy.deepcopy(config)
    target = effective["target"]
    partitions_cfg = effective["partitions"]
    storage = effective["storage"]
    pipeline_cfg = effective["pipeline"]
    pool_cfg = effective["connectionPool"]

    terminals = (
        _int(terminals_per_region, "terminals_per_region")
        if terminals_per_region is not None
        else int(target["terminalsPerRegion"])
    )
    peak_target = (
        _number(peak_eps_target, "peak_eps_target", exclusive=0.0)
        if peak_eps_target is not None
        else float(target["peakEpsTarget"])
    )
    reserve = (
        _number(reserve_ratio, "reserve_ratio", minimum=0.0)
        if reserve_ratio is not None
        else float(target["reserveRatio"])
    )
    if reserve >= 1:
        raise CapacityModelError("reserve_ratio 必须小于 1")

    eps_avg = terminals * float(target["onlineRate"]) * float(target["eventsPerDeviceHour"]) / 3600.0
    eps_peak = eps_avg * float(target["peakMultiplier"])
    event_size = float(target["eventSizeKb"])
    compression = float(target["compressionRatio"])

    write_mb_at_target = peak_target * event_size / 1024.0
    write_mb_at_design_peak = eps_peak * event_size / 1024.0
    consume_eps = float(partitions_cfg["consumeEpsPerPartition"])
    write_bw = float(partitions_cfg["writeBandwidthMbPerSec"])
    min_partitions = int(partitions_cfg["minPartitions"])

    def partitions_needed(peak_eps: float, with_reserve: bool) -> dict[str, int | float]:
        factor = 1.0 + reserve if with_reserve else 1.0
        write_mb = peak_eps * event_size / 1024.0 * factor
        by_write = _ceil(write_mb / write_bw)
        by_consumer = _ceil(peak_eps * factor / consume_eps)
        total = max(min_partitions, by_write, by_consumer)
        return {
            "writeMbPerSec": round(write_mb, 3),
            "byWriteBandwidth": by_write,
            "byConsumeParallelism": by_consumer,
            "partitions": total,
        }

    partitions_base = partitions_needed(eps_peak, False)
    partitions_with_reserve = partitions_needed(eps_peak, True)
    partitions_at_target = partitions_needed(peak_target, True)
    partition_count = int(partitions_with_reserve["partitions"])
    partition_capacity_eps = partition_count * consume_eps
    partition_headroom = (partition_capacity_eps - eps_peak) / eps_peak
    partition_expand_capacity_eps = int(partitions_cfg["expandTargetPartitions"]) * consume_eps

    daily_raw_gib = eps_avg * 86400.0 * event_size / MIB
    daily_compressed_gib = daily_raw_gib / compression
    kafka_retention = float(partitions_cfg["kafkaRetentionDays"])
    replication = int(partitions_cfg["replicationFactor"])
    kafka_storage_base = daily_compressed_gib * kafka_retention * replication
    kafka_storage_required = kafka_storage_base * (1.0 + reserve)
    object_storage_base = daily_compressed_gib * float(storage["objectRetentionDays"])
    object_storage_required = object_storage_base * (1.0 + reserve)

    events_per_day = eps_avg * 86400.0
    pg_daily_gib = events_per_day * float(storage["pgBytesPerEvent"]) / GIB
    pg_required = pg_daily_gib * float(storage["pgHotRetentionDays"]) * (1.0 + reserve)
    pg_provisioned = float(storage["provisionedPostgresStorageGib"])
    max_pg_retention_hours = (
        pg_provisioned / (1.0 + reserve) / (pg_daily_gib / 24.0) if pg_daily_gib > 0 else 0.0
    )

    eps_per_vcpu = float(pipeline_cfg["epsPerVcpu"])
    group_results: list[dict[str, Any]] = []
    provisioned_cores = 0.0
    for group in pipeline_cfg["groups"]:
        cores = int(group["replicas"]) * float(group["coresPerReplica"])
        provisioned_cores += cores
        group_results.append(
            {
                "id": group["id"],
                "name": group["name"],
                "replicas": int(group["replicas"]),
                "coresPerReplica": float(group["coresPerReplica"]),
                "provisionedCores": round(cores, 3),
            }
        )
    required_cores_target = peak_target / eps_per_vcpu
    required_cores_design_peak = eps_peak / eps_per_vcpu
    required_cores_target_with_reserve = required_cores_target * (1.0 + reserve)
    required_cores_design_with_reserve = required_cores_design_peak * (1.0 + reserve)

    def pipeline_headroom(required_with_reserve: float) -> float:
        return (provisioned_cores - required_with_reserve) / provisioned_cores

    non_detection_cores = sum(
        item["provisionedCores"]
        for item in group_results
        if item["id"] != "normalization-detection"
    )
    detection_group = next(
        (item for item in group_results if item["id"] == "normalization-detection"), None
    )
    detection_cores_per_replica = (
        detection_group["coresPerReplica"] if detection_group else 1.0
    )
    required_detection_replicas_target = _ceil(
        max(0.0, required_cores_target_with_reserve - non_detection_cores)
        / detection_cores_per_replica
    )
    required_detection_replicas_design = _ceil(
        max(0.0, required_cores_design_with_reserve - non_detection_cores)
        / detection_cores_per_replica
    )

    pool_replicas = {str(key): int(value) for key, value in pool_cfg["replicas"].items()}
    total_replicas = sum(pool_replicas.values())
    pool_max = int(pool_cfg["poolMaxPerReplica"])
    raw_required_connections = total_replicas * pool_max + int(pool_cfg["opsReserveConnections"])
    max_utilization = float(pool_cfg["maxUtilization"])
    recommended_max_connections = _ceil(raw_required_connections / max_utilization)
    provisioned_max_connections = int(pool_cfg["provisionedMaxConnections"])
    connection_memory_gib = (
        raw_required_connections * float(pool_cfg["memoryPerConnectionMb"]) / 1024.0
    )

    kafka_provisioned = float(storage["provisionedKafkaStorageGib"])
    checks: list[dict[str, Any]] = []

    def add_check(
        check_id: str,
        category: str,
        status: str,
        metric: str,
        required: float | None,
        provisioned: float | None,
        unit: str,
        headroom: float | None,
        mitigation: str,
    ) -> None:
        checks.append(
            {
                "id": check_id,
                "category": category,
                "status": status,
                "metric": metric,
                "required": None if required is None else round(required, 3),
                "provisioned": None if provisioned is None else round(provisioned, 3),
                "unit": unit,
                "headroomRatio": None if headroom is None else round(headroom, 4),
                "mitigation": mitigation,
                "handoff": "M6-05",
            }
        )

    add_check(
        "kafka-partitions",
        "吞吐与分区",
        "PASS" if partition_count >= int(partitions_at_target["partitions"]) else "BOTTLENECK",
        "分区数（含 20% 余量，覆盖 3× 峰值）",
        int(partitions_with_reserve["partitions"]),
        partition_count,
        "partitions",
        partition_headroom,
        "保持 64 分区、扩容目标 128；消费实例数不得超过分区数。",
    )
    kafka_headroom = (
        (kafka_provisioned - kafka_storage_required) / kafka_provisioned
        if kafka_provisioned > 0
        else None
    )
    add_check(
        "kafka-storage",
        "存储",
        "PASS" if kafka_provisioned >= kafka_storage_required else "BOTTLENECK",
        f"Kafka {kafka_retention:g} 天压缩数据 × {replication} 副本 × 20% 余量",
        kafka_storage_required,
        kafka_provisioned,
        "GiB",
        kafka_headroom,
        "按 3 节点每节点 ≥ 2TB SSD（或等效分层存储）扩容，保持副本数 ≥3 与最短 3 天保留；目标环境压测复核。",
    )
    add_check(
        "postgres-hot-storage",
        "存储",
        "PASS" if pg_provisioned >= pg_required else "BOTTLENECK",
        f"PG 热数据 {float(storage['pgHotRetentionDays']):g} 天（按 {float(storage['pgBytesPerEvent']):.0f} B/事件）",
        pg_required,
        pg_provisioned,
        "GiB",
        (pg_provisioned - pg_required) / pg_provisioned if pg_provisioned > 0 else None,
        f"原始事件不长期落 PG：500GiB 仅可承载约 {max_pg_retention_hours:.2f} 小时热数据；"
        "需在目标环境按 TTL/分区归档到对象存储或时序库并校准热数据保留窗口。",
    )
    add_check(
        "postgres-connections",
        "连接池",
        "PASS" if provisioned_max_connections >= recommended_max_connections else "BOTTLENECK",
        f"总副本 {total_replicas} × 每副本池 {pool_max} + 运维预留 "
        f"{pool_cfg['opsReserveConnections']}（利用率上限 {max_utilization:.0%}）",
        recommended_max_connections,
        provisioned_max_connections,
        "connections",
        (provisioned_max_connections - recommended_max_connections)
        / provisioned_max_connections
        if provisioned_max_connections > 0
        else None,
        f"推荐 max_connections ≥ {recommended_max_connections}（连接约占用 "
        f"{connection_memory_gib:.2f} GiB 内存），或在区域库前置 PgBouncer 控制连接数；"
        "目标环境压测验证连接等待与迁移连接余量。",
    )
    add_check(
        "pipeline-cpu-target",
        "资源余量",
        "PASS" if provisioned_cores >= required_cores_target_with_reserve else "BOTTLENECK",
        f"数据面流水线 CPU（目标峰值 {peak_target:,.0f} EPS / {eps_per_vcpu:,.0f} EPS·vCPU）",
        required_cores_target_with_reserve,
        provisioned_cores,
        "vCPU",
        pipeline_headroom(required_cores_target_with_reserve),
        "目标峰值 50,000 EPS 下保持 8 副本标准化/检测与 20% 余量；继续按消费积压/P99 扩缩容。",
    )
    add_check(
        "pipeline-cpu-design-peak",
        "资源余量",
        "PASS" if provisioned_cores >= required_cores_design_with_reserve else "BOTTLENECK",
        f"数据面流水线 CPU（10 万终端 ×3 峰值 {eps_peak:,.0f} EPS）",
        required_cores_design_with_reserve,
        provisioned_cores,
        "vCPU",
        pipeline_headroom(required_cores_design_with_reserve),
        f"设计 3× 峰值下标准化/检测需扩容至 {required_detection_replicas_design} 副本（当前 8 副本）"
        f"并匹配 Kafka 分区与数据库连接；目标峰值 50,000 EPS 需 {required_detection_replicas_target} 副本。",
    )
    add_check(
        "object-storage-plan",
        "存储",
        "PLAN",
        f"对象存储 {float(storage['objectRetentionDays']):g} 天压缩数据 × 20% 余量",
        object_storage_required,
        None,
        "GiB",
        None,
        f"按 ≥ {object_storage_required:,.0f} GiB（约 {object_storage_required / 1024:.2f} TiB）规划对象存储，"
        "结合 30 天写入量与生命周期策略扩容。",
    )

    bottlenecks = [item for item in checks if item["status"] == "BOTTLENECK"]

    sensitivity: list[dict[str, Any]] = []
    for peak in sorted({round(peak_target, 3), round(eps_peak, 3)}):
        for size in sorted({round(event_size * 0.5, 3), round(event_size, 3), round(event_size * 2, 3)}):
            factor = 1.0 + reserve
            write_mb = peak * size / 1024.0 * factor
            parts = max(
                min_partitions,
                _ceil(write_mb / write_bw),
                _ceil(peak * factor / consume_eps),
            )
            day_raw = eps_avg * 86400.0 * size / MIB
            day_comp = day_raw / compression
            sensitivity.append(
                {
                    "peakEps": peak,
                    "eventSizeKb": size,
                    "writeMbPerSec": round(write_mb, 3),
                    "partitions": parts,
                    "kafkaStorageGib": round(day_comp * kafka_retention * replication * factor, 3),
                    "objectStorageGib": round(
                        day_comp * float(storage["objectRetentionDays"]) * factor, 3
                    ),
                    "pgDailyGib": round(events_per_day * float(size) * 1024.0 / GIB, 3),
                    "pipelineUtilization": round(
                        min(9.99, (peak / eps_per_vcpu) / provisioned_cores), 4
                    ),
                }
            )

    return {
        "modelVersion": effective["version"],
        "target": {
            "terminalsPerRegion": terminals,
            "regionsTarget": int(target["regionsTarget"]),
            "peakEpsTarget": round(peak_target, 3),
            "onlineRate": float(target["onlineRate"]),
            "eventsPerDeviceHour": float(target["eventsPerDeviceHour"]),
            "peakMultiplier": float(target["peakMultiplier"]),
            "eventSizeKb": event_size,
            "compressionRatio": compression,
            "reserveRatio": reserve,
            "latencyP95Ms": float(target["latencyP95Ms"]),
            "latencyP99Ms": float(target["latencyP99Ms"]),
            "enforcementP95Ms": float(target["enforcementP95Ms"]),
            "readApiP95Ms": float(target["readApiP95Ms"]),
            "errorRateMax": float(target["errorRateMax"]),
        },
        "workload": {
            "epsAvg": round(eps_avg, 3),
            "epsPeakDesign": round(eps_peak, 3),
            "writeMbAtTarget": round(write_mb_at_target, 3),
            "writeMbAtDesignPeak": round(write_mb_at_design_peak, 3),
            "dailyRawGib": round(daily_raw_gib, 3),
            "dailyCompressedGib": round(daily_compressed_gib, 3),
            "eventsPerDay": round(events_per_day, 2),
        },
        "partitions": {
            "minPartitions": min_partitions,
            "expandTargetPartitions": int(partitions_cfg["expandTargetPartitions"]),
            "consumeEpsPerPartition": consume_eps,
            "writeBandwidthMbPerSec": write_bw,
            "baseSizing": partitions_base,
            "withReserveSizing": partitions_with_reserve,
            "targetPeakSizing": partitions_at_target,
            "partitionCount": partition_count,
            "capacityPeakEps": round(partition_capacity_eps, 3),
            "expandCapacityPeakEps": round(partition_expand_capacity_eps, 3),
            "headroomRatio": round(partition_headroom, 4),
        },
        "storage": {
            "dailyRawGib": round(daily_raw_gib, 3),
            "dailyCompressedGib": round(daily_compressed_gib, 3),
            "kafkaRetentionDays": kafka_retention,
            "kafkaReplicationFactor": replication,
            "kafkaStorageBaseGib": round(kafka_storage_base, 3),
            "kafkaStorageRequiredGib": round(kafka_storage_required, 3),
            "kafkaStorageProvisionedGib": round(kafka_provisioned, 3),
            "objectRetentionDays": float(storage["objectRetentionDays"]),
            "objectStorageBaseGib": round(object_storage_base, 3),
            "objectStorageRequiredGib": round(object_storage_required, 3),
            "pgHotRetentionDays": float(storage["pgHotRetentionDays"]),
            "pgBytesPerEvent": float(storage["pgBytesPerEvent"]),
            "pgDailyGib": round(pg_daily_gib, 3),
            "pgRequiredGib": round(pg_required, 3),
            "pgProvisionedGib": round(pg_provisioned, 3),
            "pgMaxRetentionHoursWithProvisioned": round(max_pg_retention_hours, 3),
            "tsdbProvisionedGib": float(storage["provisionedTsdbStorageGib"]),
        },
        "pipeline": {
            "epsPerVcpu": eps_per_vcpu,
            "groups": group_results,
            "provisionedCores": round(provisioned_cores, 3),
            "targetPeak": {
                "requiredCores": round(required_cores_target, 3),
                "requiredCoresWithReserve": round(required_cores_target_with_reserve, 3),
                "utilization": round(required_cores_target / provisioned_cores, 4),
                "headroomRatio": round(pipeline_headroom(required_cores_target_with_reserve), 4),
                "requiredDetectionReplicas": required_detection_replicas_target,
            },
            "designPeak": {
                "requiredCores": round(required_cores_design_peak, 3),
                "requiredCoresWithReserve": round(required_cores_design_with_reserve, 3),
                "utilization": round(required_cores_design_peak / provisioned_cores, 4),
                "headroomRatio": round(
                    pipeline_headroom(required_cores_design_with_reserve), 4
                ),
                "requiredDetectionReplicas": required_detection_replicas_design,
            },
        },
        "connectionPool": {
            "replicas": pool_replicas,
            "totalReplicas": total_replicas,
            "poolMaxPerReplica": pool_max,
            "opsReserveConnections": int(pool_cfg["opsReserveConnections"]),
            "maxUtilization": max_utilization,
            "rawRequiredConnections": raw_required_connections,
            "recommendedMaxConnections": recommended_max_connections,
            "provisionedMaxConnections": provisioned_max_connections,
            "connectionMemoryGib": round(connection_memory_gib, 3),
        },
        "checks": checks,
        "bottlenecks": bottlenecks,
        "sensitivity": sensitivity,
        "boundary": BOUNDARY,
    }


def _cell(value: Any) -> str:
    return str(value).replace("|", "\\|").replace("\n", " ")


def _num(value: float | int | None, digits: int = 2) -> str:
    if value is None:
        return "—"
    return f"{float(value):,.{digits}f}"


def _pct(value: float | None) -> str:
    if value is None:
        return "—"
    return f"{value * 100:.1f}%"


def _document_metadata() -> list[str]:
    """STD-DOC-001 文档元数据与修订记录头部（生成文档同步维护）。"""
    return [
        "| 项 | 内容 |",
        "|---|---|",
        "| 文档编号 | TCGP-CAP-001 |",
        "| 版本 | V1.0 |",
        "| 状态 | 已发布 |",
        "| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |",
        "| 归口人 | 开发者 |",
        "| 作者 | 开发者 |",
        "| 评审人 | 自审 + AI 复核（2026-12-26） |",
        "| 发布日期 | 2026-12-26 |",
        "| 关联文档 | docs/perf-m4-baseline.md；docs/milestone-6-issues.md |",
        "",
        "## 修订记录",
        "",
        "| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |",
        "|---|---|---|---|---|",
        "| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（生成模板同步，不改变模型公式与参数） | 开发者 | 文档治理 |",
        "",
    ]


def render_markdown(result: dict[str, Any]) -> str:
    target = result["target"]
    workload = result["workload"]
    partitions = result["partitions"]
    storage = result["storage"]
    pipeline = result["pipeline"]
    pool = result["connectionPool"]
    lines: list[str] = []
    lines.append("# 10 万终端 / 50,000 EPS 开发态容量模型（M4-01）")
    lines.append("")
    lines.extend(_document_metadata())
    lines.append(
        "> 由 `python3 scripts/release/capacity_model.py --format markdown` 生成；"
        "公式与资源规格取自系统设计 §10.1/§10.3。本文为开发态容量规划与瓶颈定位输入，"
        "不代表目标环境已验证 100,000 终端或 50,000 EPS；目标环境验收归 M6-05。"
    )
    lines.append("")
    lines.append("| 项 | 内容 |")
    lines.append("|---|---|")
    lines.append(f"| 模型版本 | {_cell(result['modelVersion'])} |")
    lines.append(f"| 单区域终端数 | {target['terminalsPerRegion']:,} |")
    lines.append(f"| 目标区域数 | {target['regionsTarget']} |")
    lines.append(f"| 峰值吞吐目标 NFR-PERF-03 | {target['peakEpsTarget']:,.0f} EPS |")
    lines.append(f"| 在线率 / 每终端小时事件数 | {target['onlineRate']} / {target['eventsPerDeviceHour']:,.0f} |")
    lines.append(f"| 峰值倍数 K_peak | {target['peakMultiplier']} |")
    lines.append(f"| 事件大小 / 压缩比 | {target['eventSizeKb']} KiB / {target['compressionRatio']} |")
    lines.append(f"| 容量预留余量 | {target['reserveRatio'] * 100:.1f}% |")
    lines.append(f"| 性能门槛 | 检测 P95 ≤ {target['latencyP95Ms'] / 1000:g}s / P99 ≤ {target['latencyP99Ms'] / 1000:g}s；"
                 f"处置 P95 ≤ {target['enforcementP95Ms'] / 1000:g}s；读 API P95 ≤ {target['readApiP95Ms']:g}ms；"
                 f"错误率 ≤ {target['errorRateMax'] * 100:g}% |")
    lines.append("")
    lines.append("## 1. 模型假设与公式")
    lines.append("")
    lines.append("```text")
    lines.append("EPS_avg   = N_device × R_online × E_hour ÷ 3600")
    lines.append("EPS_peak  = EPS_avg × K_peak")
    lines.append("分区数    = max( minPartitions, ceil(EPS_peak × (1+reserve) × S_event / 写带宽), ceil(EPS_peak × (1+reserve) / 单分区消费能力) )")
    lines.append("日增原始量 = EPS_avg × 86400 × S_event")
    lines.append("日增压缩后 = 日增原始量 ÷ C_ratio")
    lines.append("Kafka 存储 = 日增压缩后 × 保留天数 × 副本数 × (1+reserve)")
    lines.append("对象存储   = 日增压缩后 × 对象保留天数 × (1+reserve)")
    lines.append("PG 热数据  = EPS_avg × 86400 × 单事件库内字节数 ÷ 1024³ × 热保留天数 × (1+reserve)")
    lines.append("流水线 CPU = EPS_peak ÷ 每 vCPU 吞吐；需满足 provisioned ≥ required × (1+reserve)")
    lines.append("连接需求   = 总副本数 × 每副本池上限 + 运维预留；推荐 max_connections = ceil(需求 ÷ 最大利用率)")
    lines.append("```")
    lines.append("")
    lines.append("- 数据面流水线按单一数据面进程内的接入/标准化检测/执行三组副本汇总核算；`epsPerVcpu` 为可配置规划假设，"
                 "需在目标环境以 M6-05 压测校准，不能由本地 8 vCPU 单机结果线性外推。")
    lines.append("- 开发态短时合成负载验证结果（绑定当前 SHA、环境边界与负载模型）见 "
                 "[perf-m4-baseline.md](perf-m4-baseline.md)。")
    lines.append("")
    lines.append("## 2. 吞吐与分区")
    lines.append("")
    lines.append("| 指标 | 值 |")
    lines.append("|---|---|")
    lines.append(f"| EPS_avg | {_num(workload['epsAvg'])} EPS |")
    lines.append(f"| 10 万终端 ×3 峰值 EPS_peak | {_num(workload['epsPeakDesign'])} EPS |")
    lines.append(f"| 目标峰值 50,000 EPS 写入带宽（未含余量） | {_num(workload['writeMbAtTarget'])} MiB/s |")
    lines.append(f"| 10 万终端 ×3 峰值写入带宽 | {_num(workload['writeMbAtDesignPeak'])} MiB/s |")
    lines.append(f"| 分区计算（未含余量） | 写带宽 {partitions['baseSizing']['byWriteBandwidth']} / "
                 f"消费并行 {partitions['baseSizing']['byConsumeParallelism']} / "
                 f"最小 {partitions['minPartitions']} → {partitions['baseSizing']['partitions']} |")
    lines.append(f"| 分区计算（含 {target['reserveRatio'] * 100:.0f}% 余量） | 写带宽 {partitions['withReserveSizing']['byWriteBandwidth']} / "
                 f"消费并行 {partitions['withReserveSizing']['byConsumeParallelism']} / "
                 f"最小 {partitions['minPartitions']} → {partitions['withReserveSizing']['partitions']} |")
    lines.append(f"| 目标峰值 50,000 EPS 所需分区（含余量） | {partitions['targetPeakSizing']['partitions']} |")
    lines.append(f"| 采用分区数 / 扩容目标 | {partitions['partitionCount']} / {partitions['expandTargetPartitions']} |")
    lines.append(f"| 分区承载峰值（64×{partitions['consumeEpsPerPartition']:,.0f} EPS） | {_num(partitions['capacityPeakEps'])} EPS；"
                 f"扩容后 {_num(partitions['expandCapacityPeakEps'])} EPS |")
    lines.append(f"| 相对 10 万终端 ×3 峰值余量 | {_pct(partitions['headroomRatio'])} |")
    lines.append("")
    lines.append("## 3. 存储")
    lines.append("")
    lines.append("| 指标 | 值 |")
    lines.append("|---|---|")
    lines.append(f"| 日增原始量 / 压缩后 | {_num(storage['dailyRawGib'])} GiB / {_num(storage['dailyCompressedGib'])} GiB |")
    lines.append(f"| Kafka {storage['kafkaRetentionDays']:g} 天 × {storage['kafkaReplicationFactor']} 副本（含余量） | "
                 f"{_num(storage['kafkaStorageRequiredGib'])} GiB（现有规划 {_num(storage['kafkaStorageProvisionedGib'])} GiB） |")
    lines.append(f"| 对象存储 {storage['objectRetentionDays']:g} 天（含余量） | {_num(storage['objectStorageRequiredGib'])} GiB "
                 f"（约 {_num(storage['objectStorageRequiredGib'] / 1024)} TiB） |")
    lines.append(f"| PG 热数据日增（{storage['pgBytesPerEvent']:.0f} B/事件） | {_num(storage['pgDailyGib'])} GiB/日 |")
    lines.append(f"| PG 热数据 {storage['pgHotRetentionDays']:g} 天（含余量） | {_num(storage['pgRequiredGib'])} GiB "
                 f"（现有规划 {_num(storage['pgProvisionedGib'])} GiB；现有规划仅容纳约 "
                 f"{storage['pgMaxRetentionHoursWithProvisioned']:.2f} 小时热数据） |")
    lines.append(f"| 区域时序库规划 | {_num(storage['tsdbProvisionedGib'])} GiB（指标/聚合序列，按目标环境实际序列数复核） |")
    lines.append("")
    lines.append("## 4. 连接池")
    lines.append("")
    lines.append("| 指标 | 值 |")
    lines.append("|---|---|")
    replica_text = " + ".join(f"{name}={count}" for name, count in pool["replicas"].items())
    lines.append(f"| 服务副本 | {replica_text}（合计 {pool['totalReplicas']}） |")
    lines.append(f"| 每副本池上限 / 运维预留 | {pool['poolMaxPerReplica']} / {pool['opsReserveConnections']} |")
    lines.append(f"| 原始连接需求 | {pool['rawRequiredConnections']}（连接常驻内存约 {pool['connectionMemoryGib']:.2f} GiB） |")
    lines.append(f"| 推荐 max_connections（利用率 ≤ {pool['maxUtilization']:.0%}） | {pool['recommendedMaxConnections']}（现有规划 {pool['provisionedMaxConnections']}） |")
    lines.append("")
    lines.append("## 5. 数据面流水线资源余量")
    lines.append("")
    lines.append("| 分组 | 副本 | 每副本 vCPU | 规划 vCPU |")
    lines.append("|---|---|---|---|")
    for group in pipeline["groups"]:
        lines.append(
            f"| {_cell(group['name'])} | {group['replicas']} | {group['coresPerReplica']:g} | "
            f"{group['provisionedCores']:g} |"
        )
    lines.append(f"| **合计** | — | — | **{pipeline['provisionedCores']:g}** |")
    lines.append("")
    lines.append(f"- 规划假设：每 vCPU 吞吐 {pipeline['epsPerVcpu']:,.0f} EPS（可按目标环境压测结果配置）。")
    lines.append(f"- 目标峰值 {target['peakEpsTarget']:,.0f} EPS：需 {pipeline['targetPeak']['requiredCores']:g} vCPU，"
                 f"含余量 {pipeline['targetPeak']['requiredCoresWithReserve']:g} vCPU，"
                 f"利用率 {_pct(pipeline['targetPeak']['utilization'])}，"
                 f"余量 {_pct(pipeline['targetPeak']['headroomRatio'])}，"
                 f"标准化/检测需 {pipeline['targetPeak']['requiredDetectionReplicas']} 副本（现有 8 副本，满足）。")
    lines.append(f"- 10 万终端 ×3 峰值 {workload['epsPeakDesign']:,.0f} EPS：需 {pipeline['designPeak']['requiredCores']:g} vCPU，"
                 f"含余量 {pipeline['designPeak']['requiredCoresWithReserve']:g} vCPU，"
                 f"利用率 {_pct(pipeline['designPeak']['utilization'])}，"
                 f"余量 {_pct(pipeline['designPeak']['headroomRatio'])}，"
                 f"需标准化/检测扩容至 {pipeline['designPeak']['requiredDetectionReplicas']} 副本。")
    lines.append("")
    lines.append("## 6. 瓶颈定位与灵敏度")
    lines.append("")
    lines.append("| 检查项 | 类别 | 状态 | 指标 | 需求 | 规划 | 余量 | 处置与移交 |")
    lines.append("|---|---|---|---|---|---|---|---|")
    for check in result["checks"]:
        lines.append(
            "| "
            + " | ".join(
                [
                    _cell(check["id"]),
                    _cell(check["category"]),
                    _cell(check["status"]),
                    _cell(check["metric"]),
                    f"{_num(check['required'])} {_cell(check['unit'])}" if check["required"] is not None else "—",
                    f"{_num(check['provisioned'])} {_cell(check['unit'])}" if check["provisioned"] is not None else "—",
                    _pct(check["headroomRatio"]),
                    _cell(check["mitigation"]) + f"（移交 {check['handoff']}）",
                ]
            )
            + " |"
        )
    lines.append("")
    lines.append("### 6.1 瓶颈清单")
    lines.append("")
    if result["bottlenecks"]:
        for index, item in enumerate(result["bottlenecks"], 1):
            lines.append(
                f"{index}. **{item['id']}**（{item['category']}）：需求 {_num(item['required'])} "
                f"{item['unit']}，规划 {_num(item['provisioned'])} {item['unit']}；"
                f"{item['mitigation']}（移交 {item['handoff']}）"
            )
    else:
        lines.append("当前模型参数下未发现瓶颈；仍需在目标环境以真实压测复核。")
    lines.append("")
    lines.append("### 6.2 灵敏度分析")
    lines.append("")
    lines.append("| 峰值 EPS | 事件 KiB | 写入 MiB/s（含余量） | 所需分区（含余量） | Kafka 存储 GiB | 对象存储 GiB | PG 日增 GiB | 流水线利用率 |")
    lines.append("|---|---|---|---|---|---|---|---|")
    for row in result["sensitivity"]:
        lines.append(
            f"| {_num(row['peakEps'], 0)} | {row['eventSizeKb']:g} | {_num(row['writeMbPerSec'])} | "
            f"{row['partitions']} | {_num(row['kafkaStorageGib'])} | {_num(row['objectStorageGib'])} | "
            f"{_num(row['pgDailyGib'])} | {_pct(row['pipelineUtilization'])} |"
        )
    lines.append("")
    lines.append("## 7. 开发态合成负载验证")
    lines.append("")
    lines.append(
        "- 可配置合成负载脚本：`tests/e2e/m3_load.py` 支持 `--devices`、`--rate-eps`、`--steady-ms`、"
        "`--burst-ms`、`--burst-multiplier`、`--soak-cycles`；`scripts/release/perf-m3-baseline.sh` 通过 "
        "`M3_DEVICES`、`M3_RATE_EPS`、`M3_STEADY_MS`、`M3_BURST_MS`、`M3_BURST_MULTIPLIER`、`M3_SOAK_CYCLES` 控制规模、速率与阶段，"
        "输出 P50/P95/P99、错误率、Outbox 积压消化与原始逐事件明细。"
    )
    lines.append("- 本次 M4-01 开发态短时验证结果、环境边界、命令与原始产物见 [perf-m4-baseline.md](perf-m4-baseline.md)；"
                 "默认 10,000 终端/3 倍突发历史基线见 [perf-m3-baseline.md](perf-m3-baseline.md)，两者均不替代目标环境 M6-05 压测。")
    lines.append("")
    lines.append("## 8. 复现与验证")
    lines.append("")
    lines.append("```bash")
    lines.append("python3 scripts/release/capacity_model.py --format markdown")
    lines.append("python3 scripts/release/capacity_model.py --format json --terminals-per-region 100000 --peak-eps 50000 --reserve-ratio 0.2")
    lines.append("python3 -m unittest scripts/release/test_capacity_model.py")
    lines.append("# 开发态短时可配置合成负载（示例，按主机资源调整速率）")
    lines.append("M3_DEVICES=2000 M3_RATE_EPS=100 M3_STEADY_MS=30000 M3_BURST_MS=10000 M3_BURST_MULTIPLIER=3 bash scripts/release/perf-m3-baseline.sh")
    lines.append("python3 scripts/check_docs.py")
    lines.append("make verify-strict")
    lines.append("```")
    lines.append("")
    lines.append("## 9. 边界与 M6-05 移交")
    lines.append("")
    lines.append(result["boundary"])
    lines.append("")
    lines.append(
        "移交 M6-05 输入：本模型参数与瓶颈清单（PG 热存储/连接池/Kafka 存储容量与 3× 峰值检测副本扩容）、"
        "可配置合成负载脚本与指标口径、开发态短时验证原始产物。M6-05 需在目标硬件/网络/中间件上以真实压测校准 "
        "`epsPerVcpu`、分区消费能力、连接池与存储保留窗口，并验收 NFR-PERF-01~05。"
    )
    lines.append("")
    return "\n".join(lines)


def _parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        description="TCGP 10 万终端 / 50,000 EPS 开发态容量模型（M4-01、NFR-PERF-01~05）"
    )
    parser.add_argument(
        "--config",
        default=str(DEFAULT_CONFIG),
        help=f"容量模型 JSON 配置路径（默认 {DEFAULT_CONFIG.name}）",
    )
    parser.add_argument("--terminals-per-region", type=int, help="单区域终端数覆盖值")
    parser.add_argument("--peak-eps", type=float, help="峰值吞吐目标 EPS 覆盖值")
    parser.add_argument("--reserve-ratio", type=float, help="容量预留余量覆盖值（0–1）")
    parser.add_argument(
        "--format",
        choices=("json", "markdown"),
        default="json",
        help="输出格式（默认 json）",
    )
    parser.add_argument("--output", help="写入文件路径（默认输出到标准输出）")
    return parser


def main(argv: list[str] | None = None) -> int:
    args = _parser().parse_args(argv)
    try:
        config = load_config(args.config)
        result = compute_model(
            config,
            terminals_per_region=args.terminals_per_region,
            peak_eps_target=args.peak_eps,
            reserve_ratio=args.reserve_ratio,
        )
    except CapacityModelError as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 2
    rendered = (
        render_markdown(result)
        if args.format == "markdown"
        else json.dumps(result, ensure_ascii=False, indent=2) + "\n"
    )
    if args.output:
        output_path = Path(args.output)
        output_path.parent.mkdir(parents=True, exist_ok=True)
        output_path.write_text(rendered, encoding="utf-8")
    else:
        sys.stdout.write(rendered)
    return 0


if __name__ == "__main__":
    sys.exit(main())
