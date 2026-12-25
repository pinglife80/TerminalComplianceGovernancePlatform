"""行为基线模型（FR-AI-01/02，STD-AI-001 §6–§8）。

纯 Python 实现自编码器 + 孤立森林：
- 自编码器学习正常行为特征重建误差；
- 孤立森林计算路径长度异常分；
- 综合评分 = 0.7 × 归一化重建误差 + 0.3 × 孤立森林异常分，阈值按训练集分位标定；
- 训练结果可序列化为不可变模型产物，带 SHA-256 校验和与 HMAC-SHA256 签名；
- 推理只读加载产物，不写业务库、不修改模型状态，输出可解释特征贡献。
"""

from __future__ import annotations

import hashlib
import hmac
import json
import math
import random
from collections.abc import Sequence
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from tcgp_algorithm.features import FEATURE_NAMES, FEATURE_VERSION

MODEL_TYPE = "autoencoder+isolation_forest"
DEFAULT_ACTION = "ALERT_ONLY"
_EULER_GAMMA = 0.5772156649015329


class ModelArtifactError(ValueError):
    """模型产物格式或签名非法。"""


@dataclass(frozen=True)
class ScoreResult:
    score: float
    threshold: float
    anomaly: bool
    reconstruction_error: float
    forest_score: float
    contributions: tuple[dict[str, float | str], ...]

    def as_dict(self) -> dict[str, Any]:
        return {
            "score": self.score,
            "threshold": self.threshold,
            "anomaly": self.anomaly,
            "reconstruction_error": self.reconstruction_error,
            "forest_score": self.forest_score,
            "contributions": list(self.contributions),
        }


def _canonical_json(payload: Any) -> str:
    return json.dumps(payload, sort_keys=True, separators=(",", ":"), ensure_ascii=True)


def checksum_of(payload: Any) -> str:
    return hashlib.sha256(_canonical_json(payload).encode("utf-8")).hexdigest()


def sign_checksum(checksum: str, signing_key: str) -> str:
    if not signing_key:
        raise ModelArtifactError("模型签名密钥不能为空")
    digest = hmac.new(signing_key.encode("utf-8"), checksum.encode("ascii"), hashlib.sha256).hexdigest()
    return f"hmac-sha256:{digest}"


def verify_signature(checksum: str, signature: str, signing_key: str) -> bool:
    if not signature or not signature.startswith("hmac-sha256:"):
        return False
    expected = sign_checksum(checksum, signing_key)
    return hmac.compare_digest(expected, signature)


def _quantile(values: Sequence[float], ratio: float) -> float:
    if not values:
        return 0.0
    ordered = sorted(values)
    if ratio <= 0:
        return ordered[0]
    if ratio >= 1:
        return ordered[-1]
    position = (len(ordered) - 1) * ratio
    lower = math.floor(position)
    upper = math.ceil(position)
    if lower == upper:
        return ordered[lower]
    weight = position - lower
    return ordered[lower] * (1 - weight) + ordered[upper] * weight


class Autoencoder:
    """单隐层 tanh 自编码器，全批量梯度下降，固定随机种子可复现。"""

    def __init__(self, input_dim: int, hidden_dim: int, seed: int = 42) -> None:
        if input_dim < 1:
            raise ValueError("input_dim 必须为正数")
        self.input_dim = input_dim
        self.hidden_dim = max(1, hidden_dim)
        rng = random.Random(seed)
        scale = math.sqrt(6.0 / (input_dim + self.hidden_dim))
        self.w1 = [
            [rng.uniform(-scale, scale) for _ in range(input_dim)]
            for _ in range(self.hidden_dim)
        ]
        self.b1 = [0.0] * self.hidden_dim
        scale_out = math.sqrt(6.0 / (self.hidden_dim + input_dim))
        self.w2 = [
            [rng.uniform(-scale_out, scale_out) for _ in range(self.hidden_dim)]
            for _ in range(input_dim)
        ]
        self.b2 = [0.0] * input_dim

    def _hidden(self, vector: Sequence[float]) -> list[float]:
        return [
            math.tanh(sum(self.w1[j][i] * vector[i] for i in range(self.input_dim)) + self.b1[j])
            for j in range(self.hidden_dim)
        ]

    def reconstruct(self, vector: Sequence[float]) -> list[float]:
        hidden = self._hidden(vector)
        return [
            sum(self.w2[k][j] * hidden[j] for j in range(self.hidden_dim)) + self.b2[k]
            for k in range(self.input_dim)
        ]

    def reconstruction_error(self, vector: Sequence[float]) -> float:
        reconstructed = self.reconstruct(vector)
        return sum((vector[i] - reconstructed[i]) ** 2 for i in range(self.input_dim)) / self.input_dim

    def fit(self, rows: Sequence[Sequence[float]], epochs: int = 60, learning_rate: float = 0.05) -> None:
        if not rows:
            raise ValueError("自编码器训练样本不能为空")
        count = len(rows)
        for _ in range(max(1, epochs)):
            grad_w1 = [[0.0] * self.input_dim for _ in range(self.hidden_dim)]
            grad_b1 = [0.0] * self.hidden_dim
            grad_w2 = [[0.0] * self.hidden_dim for _ in range(self.input_dim)]
            grad_b2 = [0.0] * self.input_dim
            for row in rows:
                if len(row) != self.input_dim:
                    raise ValueError("训练向量维度与模型不一致")
                hidden = self._hidden(row)
                reconstructed = [
                    sum(self.w2[k][j] * hidden[j] for j in range(self.hidden_dim)) + self.b2[k]
                    for k in range(self.input_dim)
                ]
                error = [reconstructed[k] - row[k] for k in range(self.input_dim)]
                for k in range(self.input_dim):
                    grad_b2[k] += error[k] * (2.0 / count)
                    for j in range(self.hidden_dim):
                        grad_w2[k][j] += error[k] * hidden[j] * (2.0 / count)
                hidden_delta = []
                for j in range(self.hidden_dim):
                    delta = 0.0
                    for k in range(self.input_dim):
                        delta += error[k] * (2.0 / count) * self.w2[k][j]
                    hidden_delta.append(delta * (1.0 - hidden[j] * hidden[j]))
                    grad_b1[j] += hidden_delta[j]
                for j in range(self.hidden_dim):
                    for i in range(self.input_dim):
                        grad_w1[j][i] += hidden_delta[j] * row[i]
            for j in range(self.hidden_dim):
                for i in range(self.input_dim):
                    self.w1[j][i] -= learning_rate * grad_w1[j][i]
                self.b1[j] -= learning_rate * grad_b1[j]
            for k in range(self.input_dim):
                for j in range(self.hidden_dim):
                    self.w2[k][j] -= learning_rate * grad_w2[k][j]
                self.b2[k] -= learning_rate * grad_b2[k]

    def to_dict(self) -> dict[str, Any]:
        return {
            "input_dim": self.input_dim,
            "hidden_dim": self.hidden_dim,
            "w1": self.w1,
            "b1": self.b1,
            "w2": self.w2,
            "b2": self.b2,
        }

    @classmethod
    def from_dict(cls, data: dict[str, Any]) -> Autoencoder:
        input_dim = int(data["input_dim"])
        hidden_dim = int(data["hidden_dim"])
        model = cls(input_dim, hidden_dim, seed=0)
        model.w1 = [[float(v) for v in row] for row in data["w1"]]
        model.b1 = [float(v) for v in data["b1"]]
        model.w2 = [[float(v) for v in row] for row in data["w2"]]
        model.b2 = [float(v) for v in data["b2"]]
        return model


class IsolationForest:
    """孤立森林：随机特征/分裂阈值构建树，按平均路径长度计算异常分。"""

    def __init__(self, n_trees: int = 16, sample_size: int = 64, seed: int = 42) -> None:
        self.n_trees = max(1, n_trees)
        self.sample_size = max(2, sample_size)
        self.seed = seed
        self.trees: list[dict[str, Any]] = []
        self.subsample_size = 2

    @staticmethod
    def _path_length(tree: dict[str, Any], vector: Sequence[float]) -> float:
        depth = 0
        node = tree
        while "feature" in node:
            feature = int(node["feature"])
            if vector[feature] < float(node["threshold"]):
                node = node["left"]
            else:
                node = node["right"]
            depth += 1
        return depth + IsolationForest._average_path_length(int(node.get("size", 1)))

    @staticmethod
    def _average_path_length(size: int) -> float:
        if size <= 1:
            return 0.0
        if size == 2:
            return 1.0
        return 2.0 * (math.log(size - 1) + _EULER_GAMMA) - 2.0 * (size - 1) / size

    def _build_tree(
        self,
        rows: Sequence[Sequence[float]],
        depth: int,
        limit: int,
        rng: random.Random,
    ) -> dict[str, Any]:
        if depth >= limit or len(rows) <= 1:
            return {"size": len(rows)}
        dim = len(rows[0])
        candidates = [index for index in range(dim) if max(r[index] for r in rows) > min(r[index] for r in rows)]
        if not candidates:
            return {"size": len(rows)}
        feature = rng.choice(candidates)
        low = min(row[feature] for row in rows)
        high = max(row[feature] for row in rows)
        threshold = rng.uniform(low, high)
        left = [row for row in rows if row[feature] < threshold]
        right = [row for row in rows if row[feature] >= threshold]
        if not left or not right:
            return {"size": len(rows)}
        return {
            "feature": feature,
            "threshold": threshold,
            "left": self._build_tree(left, depth + 1, limit, rng),
            "right": self._build_tree(right, depth + 1, limit, rng),
        }

    def fit(self, rows: Sequence[Sequence[float]]) -> None:
        if not rows:
            raise ValueError("孤立森林训练样本不能为空")
        rng = random.Random(self.seed)
        self.subsample_size = min(len(rows), self.sample_size)
        limit = max(1, math.ceil(math.log2(max(2, self.subsample_size))))
        self.trees = []
        for _ in range(self.n_trees):
            if len(rows) <= self.subsample_size:
                sample = list(rows)
            else:
                sample = rng.sample(list(rows), self.subsample_size)
            self.trees.append(self._build_tree(sample, 0, limit, rng))

    def anomaly_score(self, vector: Sequence[float]) -> float:
        if not self.trees:
            raise ValueError("孤立森林尚未训练")
        average = sum(self._path_length(tree, vector) for tree in self.trees) / len(self.trees)
        normalizer = self._average_path_length(self.subsample_size)
        if normalizer <= 0:
            return 0.5
        score = 2.0 ** (-average / normalizer)
        return max(0.0, min(1.0, score))

    def to_dict(self) -> dict[str, Any]:
        return {
            "n_trees": self.n_trees,
            "sample_size": self.sample_size,
            "seed": self.seed,
            "subsample_size": self.subsample_size,
            "trees": self.trees,
        }

    @classmethod
    def from_dict(cls, data: dict[str, Any]) -> IsolationForest:
        forest = cls(
            n_trees=int(data["n_trees"]),
            sample_size=int(data["sample_size"]),
            seed=int(data["seed"]),
        )
        forest.subsample_size = int(data["subsample_size"])
        forest.trees = list(data["trees"])
        return forest


def _auc(labels: Sequence[bool], scores: Sequence[float]) -> float:
    positives = [score for label, score in zip(labels, scores, strict=True) if label]
    negatives = [score for label, score in zip(labels, scores, strict=True) if not label]
    if not positives or not negatives:
        return 0.0
    wins = 0.0
    for positive in positives:
        for negative in negatives:
            if positive > negative:
                wins += 1.0
            elif positive == negative:
                wins += 0.5
    return round(wins / (len(positives) * len(negatives)), 6)


class BehaviorBaselineModel:
    """行为基线模型：训练、推理、评估与产物签名。"""

    def __init__(
        self,
        model_name: str,
        model_version: int,
        group_key_value: str,
        feature_version: str = FEATURE_VERSION,
    ) -> None:
        self.model_name = model_name
        self.model_version = int(model_version)
        self.group_key = group_key_value
        self.feature_version = feature_version
        self.feature_names = FEATURE_NAMES
        self.input_dim = len(FEATURE_NAMES)
        self.seed = 42
        self.mean = [0.0] * self.input_dim
        self.std = [1.0] * self.input_dim
        self.autoencoder: Autoencoder | None = None
        self.forest: IsolationForest | None = None
        self.re_scale = 1.0
        self.threshold = 0.0
        self.weight_reconstruction = 0.7
        self.weight_forest = 0.3
        self.threshold_quantile = 0.95
        self.metrics: dict[str, Any] = {}
        self.training_range: dict[str, Any] = {}
        self.owner = "system"
        self.model_card: dict[str, Any] = {}
        self.known_limitations = ["开发态合成数据验证，误报目标与生产漂移验收归 M6"]

    def _normalize(self, vector: Sequence[float]) -> list[float]:
        if len(vector) != self.input_dim:
            raise ValueError(f"特征维度不匹配：期望 {self.input_dim}，实际 {len(vector)}")
        normalized = []
        for index, value in enumerate(vector):
            numeric = float(value)
            if not math.isfinite(numeric):
                raise ValueError("特征值必须为有限数值")
            normalized.append((numeric - self.mean[index]) / self.std[index])
        return normalized

    def fit(
        self,
        rows: Sequence[Sequence[float]],
        *,
        labels: Sequence[bool] | None = None,
        validation_rows: Sequence[Sequence[float]] | None = None,
        validation_labels: Sequence[bool] | None = None,
        seed: int = 42,
        epochs: int = 60,
        n_trees: int = 16,
        threshold_quantile: float = 0.95,
        training_range: dict[str, Any] | None = None,
        owner: str = "system",
        model_card: dict[str, Any] | None = None,
    ) -> BehaviorBaselineModel:
        if not rows:
            raise ValueError("训练样本不能为空")
        if len(rows) < max(8, self.input_dim):
            raise ValueError("训练样本量不足，需满足最小窗口数")
        if labels is not None and len(labels) != len(rows):
            raise ValueError("labels 长度必须与训练样本一致")
        if (
            validation_rows is not None
            and validation_labels is not None
            and len(validation_rows) != len(validation_labels)
        ):
            raise ValueError("验证集样本与标签长度不一致")
        self.seed = int(seed)
        self.threshold_quantile = float(threshold_quantile)
        self.owner = owner
        self.training_range = dict(training_range or {})
        self.model_card = dict(model_card or {})

        clean_rows = [tuple(float(value) for value in row) for row in rows]
        for row in clean_rows:
            if len(row) != self.input_dim:
                raise ValueError("训练向量维度与特征版本不一致")
            if any(not math.isfinite(value) for value in row):
                raise ValueError("训练向量包含非有限数值")
        count = len(clean_rows)
        for index in range(self.input_dim):
            values = [row[index] for row in clean_rows]
            mean = sum(values) / count
            variance = sum((value - mean) ** 2 for value in values) / count
            self.mean[index] = mean
            self.std[index] = math.sqrt(variance) if variance > 1e-12 else 1.0
        normalized_rows = [self._normalize(row) for row in clean_rows]

        hidden = max(2, min(8, self.input_dim // 2))
        self.autoencoder = Autoencoder(self.input_dim, hidden, seed=self.seed)
        self.autoencoder.fit(normalized_rows, epochs=epochs, learning_rate=0.05)
        errors = [self.autoencoder.reconstruction_error(row) for row in normalized_rows]
        self.re_scale = max(1e-6, _quantile(errors, 0.95))

        self.forest = IsolationForest(n_trees=n_trees, sample_size=min(64, count), seed=self.seed)
        self.forest.fit(normalized_rows)
        raw_scores = [self._combine(normalized_row, error) for normalized_row, error in zip(normalized_rows, errors, strict=True)]
        self.threshold = _quantile(raw_scores, self.threshold_quantile)

        evaluation_rows = validation_rows if validation_rows is not None else rows
        evaluation_labels = validation_labels if validation_labels is not None else labels
        self.metrics = self.evaluate(evaluation_rows, evaluation_labels)
        self.metrics["training_samples"] = count
        self.metrics["feature_version"] = self.feature_version
        self.metrics["model_type"] = MODEL_TYPE
        self.metrics["seed"] = self.seed
        self.model_card = {
            "purpose": "按设备类型/角色/区域识别偏离基线的终端行为，异常默认只告警",
            "scope": self.group_key,
            "group_key": self.group_key,
            "feature_version": self.feature_version,
            "training_range": self.training_range,
            "metrics": self.metrics,
            "default_action": DEFAULT_ACTION,
            "known_limitations": list(self.known_limitations),
            "rollback": "回滚到上一稳定模型版本，无需重新训练",
            "owner": self.owner,
            **self.model_card,
        }
        return self

    def _combine(self, normalized: Sequence[float], reconstruction_error: float) -> float:
        assert self.autoencoder is not None and self.forest is not None
        normalized_error = max(0.0, min(1.0, reconstruction_error / self.re_scale))
        forest_score = self.forest.anomaly_score(normalized)
        return round(self.weight_reconstruction * normalized_error + self.weight_forest * forest_score, 6)

    def score(self, vector: Sequence[float]) -> ScoreResult:
        if self.autoencoder is None or self.forest is None:
            raise ModelArtifactError("模型尚未训练")
        normalized = self._normalize(vector)
        reconstruction_error = self.autoencoder.reconstruction_error(normalized)
        forest_score = self.forest.anomaly_score(normalized)
        score = self._combine(normalized, reconstruction_error)
        deviations = []
        for index, value in enumerate(normalized):
            name = self.feature_names[index] if index < len(self.feature_names) else f"f{index}"
            deviations.append((abs(value), name, round(abs(value), 6)))
        deviations.sort(key=lambda item: (-item[0], item[1]))
        contributions = tuple(
            {"feature": name, "deviation": deviation} for _, name, deviation in deviations[:3]
        )
        return ScoreResult(
            score=score,
            threshold=round(self.threshold, 6),
            anomaly=score > self.threshold,
            reconstruction_error=round(reconstruction_error, 6),
            forest_score=round(forest_score, 6),
            contributions=contributions,
        )

    def evaluate(
        self,
        rows: Sequence[Sequence[float]],
        labels: Sequence[bool] | None = None,
    ) -> dict[str, Any]:
        if not rows:
            raise ValueError("评估样本不能为空")
        if labels is not None and len(labels) != len(rows):
            raise ValueError("labels 长度必须与评估样本一致")
        results = [self.score(row) for row in rows]
        scores = [result.score for result in results]
        anomalies = [result.anomaly for result in results]
        re_errors = [result.reconstruction_error for result in results]
        metrics: dict[str, Any] = {
            "samples": len(rows),
            "anomalies": sum(1 for flag in anomalies if flag),
            "threshold": round(self.threshold, 6),
            "threshold_quantile": self.threshold_quantile,
            "reconstruction_error_p50": round(_quantile(re_errors, 0.5), 6),
            "reconstruction_error_p95": round(_quantile(re_errors, 0.95), 6),
            "reconstruction_error_p99": round(_quantile(re_errors, 0.99), 6),
            "random_seed": self.seed,
            "weight_reconstruction": self.weight_reconstruction,
            "weight_forest": self.weight_forest,
        }
        if labels is not None:
            truth = [bool(label) for label in labels]
            true_positive = sum(1 for pred, label in zip(anomalies, truth, strict=True) if pred and label)
            false_positive = sum(1 for pred, label in zip(anomalies, truth, strict=True) if pred and not label)
            false_negative = sum(1 for pred, label in zip(anomalies, truth, strict=True) if not pred and label)
            true_negative = sum(1 for pred, label in zip(anomalies, truth, strict=True) if not pred and not label)
            precision = true_positive / (true_positive + false_positive) if (true_positive + false_positive) else 0.0
            recall = true_positive / (true_positive + false_negative) if (true_positive + false_negative) else 0.0
            false_positive_rate = (
                false_positive / (false_positive + true_negative) if (false_positive + true_negative) else 0.0
            )
            metrics.update(
                {
                    "precision": round(precision, 6),
                    "recall": round(recall, 6),
                    "false_positive_rate": round(false_positive_rate, 6),
                    "auc": _auc(truth, scores),
                    "confusion": {
                        "true_positive": true_positive,
                        "false_positive": false_positive,
                        "false_negative": false_negative,
                        "true_negative": true_negative,
                    },
                }
            )
        return metrics

    def artifact_payload(self) -> dict[str, Any]:
        if self.autoencoder is None or self.forest is None:
            raise ModelArtifactError("模型尚未训练")
        return {
            "model_type": MODEL_TYPE,
            "model_name": self.model_name,
            "model_version": self.model_version,
            "group_key": self.group_key,
            "feature_version": self.feature_version,
            "feature_names": list(self.feature_names),
            "mean": self.mean,
            "std": self.std,
            "autoencoder": self.autoencoder.to_dict(),
            "forest": self.forest.to_dict(),
            "re_scale": self.re_scale,
            "threshold": self.threshold,
            "threshold_quantile": self.threshold_quantile,
            "weight_reconstruction": self.weight_reconstruction,
            "weight_forest": self.weight_forest,
            "seed": self.seed,
            "metrics": self.metrics,
            "training_range": self.training_range,
            "owner": self.owner,
            "model_card": self.model_card,
        }

    def checksum(self) -> str:
        return checksum_of(self.artifact_payload())

    def save_artifact(self, path: Path) -> tuple[str, dict[str, Any]]:
        payload = self.artifact_payload()
        checksum = checksum_of(payload)
        envelope = {"checksum": checksum, "payload": payload}
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps(envelope, sort_keys=True, ensure_ascii=True), encoding="utf-8")
        return checksum, payload

    @classmethod
    def load_artifact(
        cls,
        path: Path,
        *,
        expected_checksum: str | None = None,
        expected_signature: str | None = None,
        signing_key: str | None = None,
    ) -> BehaviorBaselineModel:
        try:
            envelope = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, json.JSONDecodeError) as exc:
            raise ModelArtifactError(f"无法读取模型产物: {path}") from exc
        if not isinstance(envelope, dict) or "payload" not in envelope or "checksum" not in envelope:
            raise ModelArtifactError("模型产物缺少 payload/checksum")
        payload = envelope["payload"]
        actual_checksum = checksum_of(payload)
        if actual_checksum != envelope["checksum"]:
            raise ModelArtifactError("模型产物校验和不匹配")
        if expected_checksum is not None and actual_checksum != expected_checksum:
            raise ModelArtifactError("模型产物校验和与注册信息不一致")
        if expected_signature is not None and (
            signing_key is None or not verify_signature(actual_checksum, expected_signature, signing_key)
        ):
            raise ModelArtifactError("模型产物签名校验失败")
        if payload.get("feature_version") != FEATURE_VERSION:
            raise ModelArtifactError("模型产物特征版本不受支持")
        model = cls(
            model_name=str(payload["model_name"]),
            model_version=int(payload["model_version"]),
            group_key_value=str(payload["group_key"]),
            feature_version=str(payload["feature_version"]),
        )
        model.feature_names = tuple(payload.get("feature_names") or FEATURE_NAMES)
        model.mean = [float(value) for value in payload["mean"]]
        model.std = [float(value) for value in payload["std"]]
        model.autoencoder = Autoencoder.from_dict(payload["autoencoder"])
        model.forest = IsolationForest.from_dict(payload["forest"])
        model.re_scale = float(payload["re_scale"])
        model.threshold = float(payload["threshold"])
        model.threshold_quantile = float(payload.get("threshold_quantile", 0.95))
        model.weight_reconstruction = float(payload.get("weight_reconstruction", 0.7))
        model.weight_forest = float(payload.get("weight_forest", 0.3))
        model.seed = int(payload.get("seed", 42))
        model.metrics = dict(payload.get("metrics") or {})
        model.training_range = dict(payload.get("training_range") or {})
        model.owner = str(payload.get("owner", "system"))
        model.model_card = dict(payload.get("model_card") or {})
        return model

    def clone(self) -> BehaviorBaselineModel:
        return BehaviorBaselineModel.load_artifact_from_payload(self.artifact_payload())

    @classmethod
    def load_artifact_from_payload(cls, payload: dict[str, Any]) -> BehaviorBaselineModel:
        temp = cls(
            model_name=str(payload["model_name"]),
            model_version=int(payload["model_version"]),
            group_key_value=str(payload["group_key"]),
            feature_version=str(payload["feature_version"]),
        )
        temp.feature_names = tuple(payload.get("feature_names") or FEATURE_NAMES)
        temp.mean = [float(value) for value in payload["mean"]]
        temp.std = [float(value) for value in payload["std"]]
        temp.autoencoder = Autoencoder.from_dict(payload["autoencoder"])
        temp.forest = IsolationForest.from_dict(payload["forest"])
        temp.re_scale = float(payload["re_scale"])
        temp.threshold = float(payload["threshold"])
        temp.threshold_quantile = float(payload.get("threshold_quantile", 0.95))
        temp.weight_reconstruction = float(payload.get("weight_reconstruction", 0.7))
        temp.weight_forest = float(payload.get("weight_forest", 0.3))
        temp.seed = int(payload.get("seed", 42))
        temp.metrics = dict(payload.get("metrics") or {})
        temp.training_range = dict(payload.get("training_range") or {})
        temp.owner = str(payload.get("owner", "system"))
        temp.model_card = dict(payload.get("model_card") or {})
        return temp
