"""模型漂移定时评估（G2-21 / FR-AI-03）。

离线 CronJob/调度器读取脱敏参考与当前特征向量，计算 PSI/KL 并写入注册表漂移审计记录；
越界时由注册表执行灰度/生产回滚，并返回 alertNeeded 供运维侧告警。
"""

from __future__ import annotations

import argparse
import json
import math
import os
from pathlib import Path
from typing import Any

from tcgp_algorithm.registry import (
    DEFAULT_KL_THRESHOLD,
    DEFAULT_PSI_THRESHOLD,
    ModelRegistry,
    RegistryError,
)


def _valid_matrix(value: Any) -> bool:
    if not isinstance(value, list) or not value:
        return False
    if not all(isinstance(row, list) and row for row in value):
        return False
    width = len(value[0])
    for row in value:
        if len(row) != width:
            return False
        for item in row:
            if isinstance(item, bool) or not isinstance(item, (int, float)) or not math.isfinite(item):
                return False
    return True


def evaluate_drift(
    config: dict[str, Any],
    *,
    registry_dir: str | Path,
    actor: str = "algorithm-drift-scheduler",
) -> dict[str, Any]:
    model_name = str(config.get("modelName") or "").strip()
    if not model_name:
        raise ValueError("modelName 不能为空")
    registry = ModelRegistry(registry_dir)
    version = config.get("version")
    if version is None:
        version = registry.routing_for(model_name).get("productionVersion")
    if version is None:
        raise RegistryError("缺少可评估的模型版本")
    try:
        version = int(version)
    except (TypeError, ValueError) as exc:
        raise ValueError("version 必须为整数") from exc
    reference = config.get("referenceVectors")
    current = config.get("currentVectors")
    if not _valid_matrix(reference) or not _valid_matrix(current):
        raise ValueError("referenceVectors/currentVectors 必须为数值矩阵")
    threshold_psi = float(config.get("thresholdPsi", DEFAULT_PSI_THRESHOLD))
    threshold_kl = float(config.get("thresholdKl", DEFAULT_KL_THRESHOLD))
    if not (math.isfinite(threshold_psi) and math.isfinite(threshold_kl)) or threshold_psi < 0 or threshold_kl < 0:
        raise ValueError("漂移阈值非法")
    return registry.compute_and_record_drift(
        model_name,
        version,
        reference,
        current,
        threshold_psi=threshold_psi,
        threshold_kl=threshold_kl,
        actor=str(config.get("actor") or actor),
    )


def main() -> None:
    parser = argparse.ArgumentParser(description="漂移评估定时任务（G2-21）")
    parser.add_argument("--input", required=True, help="漂移评估配置 JSON 文件路径")
    parser.add_argument(
        "--registry-dir",
        default=os.environ.get("BEHAVIOR_REGISTRY_DIR", ""),
        help="模型注册表目录（默认读取 BEHAVIOR_REGISTRY_DIR）",
    )
    args = parser.parse_args()
    if not args.registry_dir:
        raise SystemExit("缺少 --registry-dir 或 BEHAVIOR_REGISTRY_DIR")
    try:
        config = json.loads(Path(args.input).read_text(encoding="utf-8"))
        result = evaluate_drift(config, registry_dir=args.registry_dir)
    except (OSError, json.JSONDecodeError, ValueError, RegistryError) as exc:
        raise SystemExit(str(exc)) from exc
    print(json.dumps(result, ensure_ascii=False, sort_keys=True))


if __name__ == "__main__":
    main()
