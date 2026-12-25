"""行为基线离线训练入口（FR-AI-02，STD-AI-001 §6/§7）。

训练与在线推理分离：本模块只负责读取训练样本、提取特征、训练模型并注册产物；
在线服务 ``service.py`` 只加载已签名模型做只读推理，不在在线进程内训练。
"""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
from typing import Any

from tcgp_algorithm.behavior_model import BehaviorBaselineModel
from tcgp_algorithm.features import (
    FEATURE_VERSION,
    FeatureExtractionError,
    extract_feature_vector,
    group_key,
)
from tcgp_algorithm.registry import ModelRegistry


def _extract_samples(samples: list[dict[str, Any]]) -> tuple[list[tuple[float, ...]], list[bool]]:
    rows: list[tuple[float, ...]] = []
    labels: list[bool] = []
    for sample in samples:
        if not isinstance(sample, dict):
            raise TypeError("训练样本必须为对象")
        events = sample.get("events")
        if not isinstance(events, list):
            raise TypeError("训练样本必须包含 events 数组")
        feature_vector = extract_feature_vector(events, sample.get("history"))
        rows.append(feature_vector.vector)
        labels.append(bool(sample.get("label", False)))
    return rows, labels


def train_model(
    config: dict[str, Any],
    *,
    registry_dir: str | Path,
    signing_key: str,
) -> dict[str, Any]:
    """按配置训练并注册行为基线模型，返回注册元数据。"""
    model_name = str(config.get("modelName") or "").strip()
    if not model_name:
        raise ValueError("modelName 不能为空")
    version = int(config.get("version") or 0)
    if version <= 0:
        raise ValueError("version 必须为正整数")
    samples = config.get("samples")
    if not isinstance(samples, list) or len(samples) < 8:
        raise ValueError("训练样本不足（至少 8 个窗口）")
    group = str(
        config.get("groupKey")
        or group_key(
            config.get("deviceType"), config.get("role"), config.get("region")
        )
    )
    if not group:
        raise ValueError("groupKey 不能为空")
    rows, labels = _extract_samples(samples)
    validation = config.get("validationSamples")
    if isinstance(validation, list) and validation:
        validation_rows, validation_labels = _extract_samples(validation)
    else:
        # 时间顺序切分：最后 20% 作为独立验证集，避免随机打乱造成泄漏。
        split = max(1, int(len(rows) * 0.8))
        if split >= len(rows):
            split = len(rows) - 1
        validation_rows = rows[split:]
        validation_labels = labels[split:]
        rows = rows[:split]
        labels = labels[:split]
    if len(validation_rows) == 0:
        raise ValueError("验证集不能为空")

    seed = int(config.get("seed", 42))
    model = BehaviorBaselineModel(
        model_name=model_name,
        model_version=version,
        group_key_value=group,
        feature_version=FEATURE_VERSION,
    )
    model.fit(
        rows,
        labels=labels,
        validation_rows=validation_rows,
        validation_labels=validation_labels,
        seed=seed,
        epochs=int(config.get("epochs", 60)),
        n_trees=int(config.get("trees", 16)),
        threshold_quantile=float(config.get("thresholdQuantile", 0.95)),
        training_range=dict(
            config.get("trainingRange")
            or {
                "samples": len(rows) + len(validation_rows),
                "trainingSamples": len(rows),
                "validationSamples": len(validation_rows),
                "featureVersion": FEATURE_VERSION,
            }
        ),
        owner=str(config.get("owner") or "system"),
        model_card=dict(config.get("modelCard") or {}),
    )
    registry = ModelRegistry(registry_dir)
    return registry.register(
        model,
        signing_key=signing_key,
        owner=str(config.get("owner") or None) if config.get("owner") else None,
        training_range=model.training_range,
        model_card=model.model_card,
    )


def main() -> None:
    parser = argparse.ArgumentParser(description="训练并注册行为基线模型（离线任务）")
    parser.add_argument("--input", required=True, help="训练配置 JSON 文件路径")
    parser.add_argument(
        "--registry-dir",
        default=os.environ.get("BEHAVIOR_REGISTRY_DIR", ""),
        help="模型注册表目录（默认读取 BEHAVIOR_REGISTRY_DIR）",
    )
    parser.add_argument(
        "--signing-key",
        default=os.environ.get("BEHAVIOR_SIGNING_KEY", ""),
        help="模型产物 HMAC 签名密钥（默认读取 BEHAVIOR_SIGNING_KEY）",
    )
    args = parser.parse_args()
    if not args.registry_dir:
        raise SystemExit("缺少 --registry-dir 或 BEHAVIOR_REGISTRY_DIR")
    if not args.signing_key:
        raise SystemExit("缺少 --signing-key 或 BEHAVIOR_SIGNING_KEY")
    try:
        config = json.loads(Path(args.input).read_text(encoding="utf-8"))
        metadata = train_model(
            config,
            registry_dir=args.registry_dir,
            signing_key=args.signing_key,
        )
    except (OSError, json.JSONDecodeError, FeatureExtractionError, ValueError) as exc:
        raise SystemExit(f"训练失败: {exc}") from exc
    print(
        json.dumps(
            {
                "name": metadata["name"],
                "version": metadata["version"],
                "checksum": metadata["checksum"],
                "signature": metadata["signature"],
                "status": metadata["status"],
                "metrics": metadata["metrics"],
            },
            ensure_ascii=False,
            sort_keys=True,
        )
    )


if __name__ == "__main__":
    main()
