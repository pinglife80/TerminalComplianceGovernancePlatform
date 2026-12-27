"""算法服务 HTTP 入口：风险/行为基线推理与漂移评估。

在线进程只做只读推理与漂移计算，不执行训练；模型从签名校验通过的行为基线注册表加载。
推理响应不包含 L3 明文，仅返回模型版本、分数、阈值与业务特征贡献；
模型异常默认动作固定为 ALERT_ONLY（FR-AI-04），不直接触发自动阻断。
"""

from __future__ import annotations

import json
import math
import os
import threading
import time
from datetime import UTC, datetime
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any, ClassVar

from tcgp_algorithm.behavior_model import DEFAULT_ACTION, BehaviorBaselineModel
from tcgp_algorithm.features import (
    FEATURE_VERSION,
    FeatureExtractionError,
    extract_feature_vector,
)
from tcgp_algorithm.registry import ModelRegistry, RegistryError

_MAX_BODY_BYTES = 4 * 1024 * 1024


def _now_iso() -> str:
    return datetime.now(UTC).replace(microsecond=0).isoformat().replace("+00:00", "Z")


class _Handler(BaseHTTPRequestHandler):
    # 由 main 或测试按需注入配置；默认无注册表时行为推理返回无基线而不伪造分数。
    registry: ModelRegistry | None = None
    model_name: str = "behavior-baseline"
    timeout_ms: float = 100.0
    verify_key: str = ""
    _model_cache: ClassVar[dict[str, BehaviorBaselineModel]] = {}
    _cache_lock = threading.Lock()

    def do_GET(self) -> None:
        if self.path != "/api/v1/health":
            self.send_error(404)
            return
        self._json(200, {"status": "UP", "service": "algorithm"})

    def do_POST(self) -> None:
        path = self.path.split("?", 1)[0]
        if path not in ("/api/v1/behavior/score", "/api/v1/behavior/drift"):
            self.send_error(404)
            return
        try:
            length = int(self.headers.get("Content-Length", "0"))
        except ValueError:
            length = -1
        if length < 0:
            self._json(422, {"code": "VAL_422", "message": "Content-Length 非法"})
            return
        if length > _MAX_BODY_BYTES:
            self._json(413, {"code": "VAL_413", "message": "请求正文超过上限"})
            return
        raw = self.rfile.read(length) if length else b""
        try:
            payload = json.loads(raw.decode("utf-8")) if raw else None
        except (UnicodeDecodeError, json.JSONDecodeError):
            self._json(422, {"code": "VAL_422", "message": "请求正文必须为 JSON 对象"})
            return
        if not isinstance(payload, dict):
            self._json(422, {"code": "VAL_422", "message": "请求正文必须为 JSON 对象"})
            return
        if path == "/api/v1/behavior/score":
            self._handle_score(payload)
        else:
            self._handle_drift(payload)

    def _handle_score(self, payload: dict[str, Any]) -> None:
        model_name = str(payload.get("modelName") or self.model_name).strip()
        device_group = payload.get("deviceGroup")
        if not isinstance(device_group, str) or not device_group.strip() or len(device_group) > 200:
            self._json(422, {"code": "VAL_422", "message": "deviceGroup 必填且不超过 200 字符"})
            return
        feature_version = str(payload.get("featureVersion") or FEATURE_VERSION)
        if feature_version != FEATURE_VERSION:
            self._json(422, {"code": "VAL_422", "message": "featureVersion 不受支持"})
            return
        events = payload.get("events")
        if not isinstance(events, list) or not events:
            self._json(422, {"code": "VAL_422", "message": "events 必须为非空数组"})
            return
        history = payload.get("history")
        if history is not None and not isinstance(history, list):
            self._json(422, {"code": "VAL_422", "message": "history 必须为数组"})
            return
        registry = self.registry
        if registry is None or not self.verify_key:
            self._json(
                200,
                {
                    "available": False,
                    "degraded": False,
                    "reason": "NO_BASELINE",
                    "modelName": model_name,
                    "deviceGroup": device_group,
                    "action": DEFAULT_ACTION,
                },
            )
            return
        try:
            version, resolved_group = registry.resolve_version_with_fallback(
                model_name, device_group
            )
            if version is None:
                self._json(
                    200,
                    {
                        "available": False,
                        "degraded": False,
                        "reason": "NO_BASELINE",
                        "modelName": model_name,
                        "deviceGroup": device_group,
                        "action": DEFAULT_ACTION,
                    },
                )
                return
            model = self._load_model(registry, model_name, version)
            feature_vector = extract_feature_vector(events, history)
        except (RegistryError, FeatureExtractionError) as exc:
            self._json(422, {"code": "VAL_422", "message": str(exc)})
            return
        started = time.perf_counter()
        try:
            result = model.score(feature_vector.vector)
        except (ValueError, RegistryError) as exc:
            self._json(422, {"code": "VAL_422", "message": str(exc)})
            return
        elapsed_ms = (time.perf_counter() - started) * 1000.0
        if self.timeout_ms > 0 and elapsed_ms > self.timeout_ms:
            self._json(
                200,
                {
                    "available": False,
                    "degraded": True,
                    "reason": "TIMEOUT",
                    "modelName": model_name,
                    "modelVersion": version,
                    "featureVersion": feature_vector.feature_version,
                    "elapsedMs": round(elapsed_ms, 3),
                    "action": DEFAULT_ACTION,
                },
            )
            return
        self._json(
            200,
            {
                "available": True,
                "degraded": False,
                "modelName": model_name,
                "modelVersion": version,
                **({"resolvedGroup": resolved_group} if resolved_group else {}),
                "featureVersion": feature_vector.feature_version,
                "score": result.score,
                "threshold": result.threshold,
                "anomaly": result.anomaly,
                "reconstructionError": result.reconstruction_error,
                "forestScore": result.forest_score,
                "contributions": list(result.contributions),
                "missingRatio": feature_vector.missing_ratio,
                "elapsedMs": round(elapsed_ms, 4),
                "action": DEFAULT_ACTION,
                "observedAt": _now_iso(),
            },
        )

    def _handle_drift(self, payload: dict[str, Any]) -> None:
        registry = self.registry
        if registry is None:
            self._json(503, {"code": "DEP_503", "message": "模型注册表未配置"})
            return
        model_name = str(payload.get("modelName") or self.model_name).strip()
        version = payload.get("version")
        if version is None:
            try:
                version = registry.routing_for(model_name).get("productionVersion")
            except RegistryError as exc:
                self._json(422, {"code": "VAL_422", "message": str(exc)})
                return
        if version is None:
            self._json(422, {"code": "VAL_422", "message": "缺少可评估的模型版本"})
            return
        try:
            version = int(version)
        except (TypeError, ValueError):
            self._json(422, {"code": "VAL_422", "message": "version 必须为整数"})
            return
        reference = payload.get("referenceVectors")
        current = payload.get("currentVectors")
        if not _valid_matrix(reference) or not _valid_matrix(current):
            self._json(422, {"code": "VAL_422", "message": "referenceVectors/currentVectors 必须为数值矩阵"})
            return
        try:
            threshold_psi = float(payload.get("thresholdPsi", 0.25))
            threshold_kl = float(payload.get("thresholdKl", 0.2))
        except (TypeError, ValueError):
            self._json(422, {"code": "VAL_422", "message": "漂移阈值必须为数值"})
            return
        if not (math.isfinite(threshold_psi) and math.isfinite(threshold_kl)) or threshold_psi < 0 or threshold_kl < 0:
            self._json(422, {"code": "VAL_422", "message": "漂移阈值非法"})
            return
        try:
            record = registry.compute_and_record_drift(
                model_name,
                version,
                reference,
                current,
                threshold_psi=threshold_psi,
                threshold_kl=threshold_kl,
                actor="algorithm-drift-monitor",
            )
        except (RegistryError, ValueError) as exc:
            self._json(422, {"code": "VAL_422", "message": str(exc)})
            return
        self._json(200, record)

    def _load_model(self, registry: ModelRegistry, model_name: str, version: int) -> BehaviorBaselineModel:
        metadata = registry.get_version(model_name, version)
        cache_key = f"{model_name}:{version}:{metadata['checksum']}"
        with _Handler._cache_lock:
            cached = _Handler._model_cache.get(cache_key)
            if cached is not None:
                return cached
        model = registry.load_model(model_name, version, signing_key=self.verify_key)
        with _Handler._cache_lock:
            _Handler._model_cache[cache_key] = model
        return model

    def _json(self, status: int, payload: Any) -> None:
        body = json.dumps(payload, ensure_ascii=False, sort_keys=True).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, format: str, *args: object) -> None:
        # 推理日志不记录请求正文或 L3 字段。
        return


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


def configure_from_env() -> None:
    registry_dir = os.environ.get("BEHAVIOR_REGISTRY_DIR", "").strip()
    _Handler.registry = ModelRegistry(registry_dir) if registry_dir else None
    _Handler.model_name = os.environ.get("BEHAVIOR_MODEL_NAME", "behavior-baseline").strip() or "behavior-baseline"
    _Handler.verify_key = os.environ.get("BEHAVIOR_SIGNING_KEY", "")
    try:
        _Handler.timeout_ms = float(os.environ.get("BEHAVIOR_TIMEOUT_MS", "100"))
    except ValueError:
        _Handler.timeout_ms = 100.0
    with _Handler._cache_lock:
        _Handler._model_cache.clear()


def main() -> None:
    port = int(os.environ.get("PORT", "8082"))
    configure_from_env()
    ThreadingHTTPServer(("0.0.0.0", port), _Handler).serve_forever()


if __name__ == "__main__":
    main()
