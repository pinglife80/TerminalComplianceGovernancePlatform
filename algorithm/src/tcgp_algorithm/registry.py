"""模型注册、按设备组灰度、回滚与漂移监控（FR-AI-02/03，STD-AI-001 §8–§11）。

开发态使用本地目录注册表持久化模型元数据与只读模型产物文件；
版本不可覆盖，发布时校验产物校验和与 HMAC 签名；中心/生产持久化由控制面模型治理接口承载。
本模块只保存模型元数据与脱敏指标，不保存训练明细与 L3 明文。
"""

from __future__ import annotations

import hashlib
import json
import math
from collections.abc import Sequence
from datetime import UTC, datetime
from pathlib import Path
from typing import Any

from tcgp_algorithm import features
from tcgp_algorithm.behavior_model import (
    BehaviorBaselineModel,
    ModelArtifactError,
    checksum_of,
    sign_checksum,
    verify_signature,
)

MODEL_STATUSES = ("CANDIDATE", "CANARY", "PRODUCTION", "RETIRED")
PUBLISH_MODES = ("CANARY", "PRODUCTION")
DEFAULT_PSI_THRESHOLD = 0.25
DEFAULT_KL_THRESHOLD = 0.2


class RegistryError(ValueError):
    """模型注册表操作非法。"""


def _now_iso() -> str:
    return datetime.now(UTC).replace(microsecond=0).isoformat().replace("+00:00", "Z")


class ModelRegistry:
    """文件持久化的行为基线模型注册表。"""

    def __init__(self, directory: str | Path) -> None:
        self.directory = Path(directory)
        self.directory.mkdir(parents=True, exist_ok=True)
        self.index_path = self.directory / "registry.json"
        self._data = self._load()

    def _load(self) -> dict[str, Any]:
        if not self.index_path.is_file():
            return {"models": {}, "drift": []}
        try:
            loaded = json.loads(self.index_path.read_text(encoding="utf-8"))
        except (OSError, json.JSONDecodeError) as exc:
            raise RegistryError(f"读取模型注册表失败: {self.index_path}") from exc
        if not isinstance(loaded, dict):
            raise RegistryError("模型注册表格式非法")
        loaded.setdefault("models", {})
        loaded.setdefault("drift", [])
        return loaded

    def _save(self) -> None:
        temporary = self.index_path.with_suffix(".json.tmp")
        temporary.write_text(
            json.dumps(self._data, sort_keys=True, ensure_ascii=True, indent=2),
            encoding="utf-8",
        )
        temporary.replace(self.index_path)

    def _model_entry(self, name: str, create: bool = False) -> dict[str, Any]:
        models = self._data["models"]
        if name not in models:
            if not create:
                raise RegistryError(f"模型不存在: {name}")
            models[name] = {
                "versions": {},
                "routing": {
                    "productionVersion": None,
                    "previousProductionVersion": None,
                    "canaryVersion": None,
                    "canaryDeviceGroups": [],
                    "canaryPercent": None,
                    "updatedBy": None,
                    "updatedAt": None,
                },
            }
        return models[name]

    def register(
        self,
        model: BehaviorBaselineModel,
        *,
        signing_key: str,
        owner: str | None = None,
        training_range: dict[str, Any] | None = None,
        model_card: dict[str, Any] | None = None,
    ) -> dict[str, Any]:
        name = model.model_name.strip()
        if not name:
            raise RegistryError("模型名称不能为空")
        if model.model_version <= 0:
            raise RegistryError("模型版本必须为正整数")
        if not signing_key:
            raise RegistryError("模型签名密钥不能为空")
        entry = self._model_entry(name, create=True)
        version_key = str(model.model_version)
        if version_key in entry["versions"]:
            raise RegistryError(f"模型版本已存在且不可覆盖: {name}@{model.model_version}")
        if owner:
            model.owner = owner
        if training_range is not None:
            model.training_range = dict(training_range)
        if model_card is not None:
            model.model_card = {**model.model_card, **model_card}
        artifact_file = Path("models") / name / f"v{model.model_version}.json"
        checksum, payload = model.save_artifact(self.directory / artifact_file)
        signature = sign_checksum(checksum, signing_key)
        now = _now_iso()
        metadata = {
            "name": name,
            "version": model.model_version,
            "groupKey": model.group_key,
            "featureVersion": model.feature_version,
            "trainingRange": dict(model.training_range),
            "metrics": dict(payload["metrics"]),
            "checksum": checksum,
            "signature": signature,
            "owner": model.owner,
            "status": "CANDIDATE",
            "modelCard": dict(model.model_card),
            "artifactFile": artifact_file.as_posix(),
            "createdAt": now,
            "updatedAt": now,
        }
        entry["versions"][version_key] = metadata
        self._save()
        return dict(metadata)

    def list_models(self) -> list[dict[str, Any]]:
        result = []
        for name in sorted(self._data["models"]):
            entry = self._data["models"][name]
            routing = entry["routing"]
            result.append(
                {
                    "name": name,
                    "productionVersion": routing.get("productionVersion"),
                    "previousProductionVersion": routing.get("previousProductionVersion"),
                    "canaryVersion": routing.get("canaryVersion"),
                    "canaryDeviceGroups": list(routing.get("canaryDeviceGroups") or []),
                    "canaryPercent": routing.get("canaryPercent"),
                    "versions": sorted(int(version) for version in entry["versions"]),
                }
            )
        return result

    def next_version(self, name: str) -> int:
        """返回下一个可注册版本号（版本不可覆盖，离线训练按序递增）。"""
        entry = self._data["models"].get(name)
        if entry is None or not entry["versions"]:
            return 1
        return max(int(version) for version in entry["versions"]) + 1

    def get_model(self, name: str) -> dict[str, Any]:
        entry = self._model_entry(name)
        versions = sorted(
            (dict(value) for value in entry["versions"].values()),
            key=lambda item: int(item["version"]),
        )
        return {
            "name": name,
            "routing": {key: value for key, value in entry["routing"].items()},
            "versions": versions,
        }

    def get_version(self, name: str, version: int) -> dict[str, Any]:
        entry = self._model_entry(name)
        metadata = entry["versions"].get(str(version))
        if metadata is None:
            raise RegistryError(f"模型版本不存在: {name}@{version}")
        return dict(metadata)

    def load_model(
        self,
        name: str,
        version: int,
        *,
        signing_key: str,
    ) -> BehaviorBaselineModel:
        metadata = self.get_version(name, version)
        artifact_path = self.directory / metadata["artifactFile"]
        if not verify_signature(metadata["checksum"], metadata["signature"], signing_key):
            raise RegistryError(f"模型签名校验失败: {name}@{version}")
        try:
            return BehaviorBaselineModel.load_artifact(
                artifact_path,
                expected_checksum=metadata["checksum"],
                expected_signature=metadata["signature"],
                signing_key=signing_key,
            )
        except ModelArtifactError as exc:
            raise RegistryError(str(exc)) from exc

    def resolve_version_with_fallback(self, name: str, device_group: str) -> tuple[int | None, str | None]:
        """解析设备组对应模型版本，优先精确组，其次上级组基线，最后回退全局生产版本（G2-21）。"""
        resolved = self.resolve_version(name, device_group)
        if resolved is None:
            return None, None
        entry = self._model_entry(name)
        metadata = entry["versions"].get(str(resolved), {})
        if metadata.get("groupKey") == device_group:
            return resolved, device_group
        versions = sorted(
            (dict(value) for value in entry["versions"].values()),
            key=lambda item: int(item["version"]),
            reverse=True,
        )
        targets = [device_group, *features.parent_group_keys(device_group)]
        for target in targets:
            for candidate in versions:
                if (
                    candidate.get("groupKey") == target
                    and candidate.get("status") in ("PRODUCTION", "CANARY")
                ):
                    return int(candidate["version"]), target
        return resolved, metadata.get("groupKey")

    def resolve_version(self, name: str, device_group: str) -> int | None:
        entry = self._model_entry(name)
        routing = entry["routing"]
        production = routing.get("productionVersion")
        canary = routing.get("canaryVersion")
        if canary is not None:
            groups = list(routing.get("canaryDeviceGroups") or [])
            if groups:
                if device_group in groups:
                    return int(canary)
            elif routing.get("canaryPercent"):
                bucket = int(
                    hashlib.sha256(f"{name}:{device_group}".encode()).hexdigest()[:8], 16
                ) % 100
                if bucket < int(routing["canaryPercent"]):
                    return int(canary)
        return int(production) if production is not None else None

    def routing_for(self, name: str, device_group: str | None = None) -> dict[str, Any]:
        entry = self._model_entry(name)
        routing = entry["routing"]
        resolved = (
            self.resolve_version(name, device_group)
            if device_group is not None
            else routing.get("productionVersion")
        )
        return {
            "name": name,
            "deviceGroup": device_group,
            "version": resolved,
            "productionVersion": routing.get("productionVersion"),
            "canaryVersion": routing.get("canaryVersion"),
            "previousProductionVersion": routing.get("previousProductionVersion"),
            "canaryDeviceGroups": list(routing.get("canaryDeviceGroups") or []),
            "canaryPercent": routing.get("canaryPercent"),
        }

    def publish(
        self,
        name: str,
        version: int,
        *,
        mode: str,
        device_groups: Sequence[str] | None = None,
        canary_percent: int | None = None,
        actor: str = "admin",
    ) -> dict[str, Any]:
        if mode not in PUBLISH_MODES:
            raise RegistryError("发布模式必须为 CANARY 或 PRODUCTION")
        entry = self._model_entry(name)
        metadata = self.get_version(name, version)
        routing = entry["routing"]
        now = _now_iso()
        if mode == "CANARY":
            groups = [str(group).strip() for group in (device_groups or []) if str(group).strip()]
            if not groups and canary_percent is None:
                raise RegistryError("灰度发布必须提供设备组列表或 canaryPercent")
            if canary_percent is not None and not 1 <= int(canary_percent) <= 100:
                raise RegistryError("canaryPercent 必须在 1-100 之间")
            if len(groups) > 100:
                raise RegistryError("灰度设备组最多 100 个")
            if routing.get("productionVersion") == version:
                raise RegistryError("当前生产版本无需重复灰度")
            metadata["status"] = "CANARY"
            metadata["updatedAt"] = now
            entry["versions"][str(version)] = metadata
            routing["canaryVersion"] = version
            routing["canaryDeviceGroups"] = groups
            routing["canaryPercent"] = int(canary_percent) if canary_percent is not None else None
            routing["updatedBy"] = actor
            routing["updatedAt"] = now
            self._save()
            return {"routing": self.routing_for(name), "version": dict(metadata)}
        previous = routing.get("productionVersion")
        if previous is not None and int(previous) != version:
            previous_metadata = entry["versions"].get(str(previous))
            if previous_metadata is not None:
                previous_metadata["status"] = "RETIRED"
                previous_metadata["updatedAt"] = now
        canary_version = routing.get("canaryVersion")
        if canary_version is not None and int(canary_version) != version:
            canary_metadata = entry["versions"].get(str(canary_version))
            if canary_metadata is not None:
                canary_metadata["status"] = "CANDIDATE"
                canary_metadata["updatedAt"] = now
        metadata["status"] = "PRODUCTION"
        metadata["updatedAt"] = now
        entry["versions"][str(version)] = metadata
        routing["productionVersion"] = version
        routing["previousProductionVersion"] = previous if previous != version else routing.get("previousProductionVersion")
        routing["canaryVersion"] = None
        routing["canaryDeviceGroups"] = []
        routing["canaryPercent"] = None
        routing["updatedBy"] = actor
        routing["updatedAt"] = now
        self._save()
        return {"routing": self.routing_for(name), "version": dict(metadata)}

    def rollback(
        self,
        name: str,
        *,
        target_version: int | None = None,
        reason: str = "",
        actor: str = "system",
    ) -> dict[str, Any]:
        entry = self._model_entry(name)
        routing = entry["routing"]
        now = _now_iso()
        canary_version = routing.get("canaryVersion")
        if target_version is None and canary_version is not None:
            canary_metadata = entry["versions"].get(str(canary_version))
            if canary_metadata is not None:
                canary_metadata["status"] = "CANDIDATE"
                canary_metadata["updatedAt"] = now
            routing["canaryVersion"] = None
            routing["canaryDeviceGroups"] = []
            routing["canaryPercent"] = None
            routing["updatedBy"] = actor
            routing["updatedAt"] = now
            self._save()
            return {
                "routing": self.routing_for(name),
                "action": "ROLLBACK_CANARY",
                "reason": reason,
            }
        current = routing.get("productionVersion")
        target = target_version if target_version is not None else routing.get("previousProductionVersion")
        if target is None:
            raise RegistryError("不存在可回滚的模型版本")
        if current is not None and int(target) == int(current):
            raise RegistryError("回滚目标不能是当前生产版本")
        metadata = self.get_version(name, int(target))
        if current is not None:
            current_metadata = entry["versions"].get(str(current))
            if current_metadata is not None:
                current_metadata["status"] = "RETIRED"
                current_metadata["updatedAt"] = now
        metadata["status"] = "PRODUCTION"
        metadata["updatedAt"] = now
        entry["versions"][str(target)] = metadata
        routing["productionVersion"] = int(target)
        routing["previousProductionVersion"] = current
        canary = routing.get("canaryVersion")
        if canary is not None and int(canary) != int(target):
            canary_metadata = entry["versions"].get(str(canary))
            if canary_metadata is not None:
                canary_metadata["status"] = "CANDIDATE"
                canary_metadata["updatedAt"] = now
            routing["canaryVersion"] = None
            routing["canaryDeviceGroups"] = []
            routing["canaryPercent"] = None
        routing["updatedBy"] = actor
        routing["updatedAt"] = now
        self._save()
        return {"routing": self.routing_for(name), "action": "ROLLBACK", "reason": reason}

    def record_drift(
        self,
        name: str,
        version: int,
        *,
        psi_value: float,
        kl_value: float,
        threshold_psi: float = DEFAULT_PSI_THRESHOLD,
        threshold_kl: float = DEFAULT_KL_THRESHOLD,
        feature_version: str = features.FEATURE_VERSION,
        actor: str = "system",
    ) -> dict[str, Any]:
        if not math.isfinite(psi_value) or not math.isfinite(kl_value):
            raise RegistryError("漂移指标必须为有限数值")
        if psi_value < 0 or kl_value < 0:
            raise RegistryError("漂移指标不能为负数")
        entry = self._model_entry(name)
        self.get_version(name, version)
        routing = entry["routing"]
        breached = psi_value > threshold_psi or kl_value > threshold_kl
        action = "NONE"
        rolled_back = False
        alert_needed = breached
        if breached:
            if routing.get("canaryVersion") == version:
                canary_metadata = entry["versions"].get(str(version))
                if canary_metadata is not None:
                    canary_metadata["status"] = "CANDIDATE"
                    canary_metadata["updatedAt"] = _now_iso()
                routing["canaryVersion"] = None
                routing["canaryDeviceGroups"] = []
                routing["canaryPercent"] = None
                routing["updatedBy"] = actor
                routing["updatedAt"] = _now_iso()
                self._save()
                action = "ROLLBACK_CANARY"
                rolled_back = True
            elif routing.get("productionVersion") == version and routing.get("previousProductionVersion") is not None:
                self.rollback(
                    name,
                    target_version=int(routing["previousProductionVersion"]),
                    reason=f"drift psi={psi_value}, kl={kl_value}",
                    actor=actor,
                )
                action = "ROLLBACK_PRODUCTION"
                rolled_back = True
            else:
                action = "ALERT"
        record = {
            "name": name,
            "version": version,
            "psi": round(float(psi_value), 6),
            "kl": round(float(kl_value), 6),
            "thresholdPsi": threshold_psi,
            "thresholdKl": threshold_kl,
            "featureVersion": feature_version,
            "breached": breached,
            "action": action,
            "rolledBack": rolled_back,
            "alertNeeded": alert_needed,
            "activeVersion": self._model_entry(name)["routing"].get("productionVersion"),
            "actor": actor,
            "recordedAt": _now_iso(),
        }
        self._data["drift"].append(record)
        self._save()
        return dict(record)

    def compute_and_record_drift(
        self,
        name: str,
        version: int,
        reference_vectors: Sequence[Sequence[float]],
        current_vectors: Sequence[Sequence[float]],
        *,
        threshold_psi: float = DEFAULT_PSI_THRESHOLD,
        threshold_kl: float = DEFAULT_KL_THRESHOLD,
        actor: str = "system",
    ) -> dict[str, Any]:
        if not reference_vectors or not current_vectors:
            raise RegistryError("漂移计算需要参考与当前特征向量")
        dim = len(reference_vectors[0])
        if dim == 0 or any(len(row) != dim for row in reference_vectors):
            raise RegistryError("参考特征向量维度不一致")
        if any(len(row) != dim for row in current_vectors):
            raise RegistryError("当前特征向量维度不一致")
        max_psi = 0.0
        max_kl = 0.0
        for index in range(dim):
            reference_column = [float(row[index]) for row in reference_vectors]
            current_column = [float(row[index]) for row in current_vectors]
            max_psi = max(max_psi, features.psi(reference_column, current_column))
            max_kl = max(max_kl, features.kl_divergence(reference_column, current_column))
        return self.record_drift(
            name,
            version,
            psi_value=max_psi,
            kl_value=max_kl,
            threshold_psi=threshold_psi,
            threshold_kl=threshold_kl,
            actor=actor,
        )

    def list_drift(self, name: str | None = None) -> list[dict[str, Any]]:
        records = list(self._data.get("drift", []))
        if name is not None:
            records = [record for record in records if record.get("name") == name]
        return [dict(record) for record in records]


def stable_checksum(payload: Any) -> str:
    """供外部测试或脚本复用的规范化校验和计算。"""
    return checksum_of(payload)
