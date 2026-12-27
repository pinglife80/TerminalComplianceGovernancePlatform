"""行为基线特征工程（FR-AI-01、STD-AI-001 §5）。

特征来自标准化事件字段的脱敏摘要（不包含 hostname/ip/mac 等 L3 明文），
同一输入与特征版本始终产生同一向量；缺失值按显式策略处理并计入 missing_ratio。
"""

from __future__ import annotations

import math
from collections.abc import Iterable, Sequence
from dataclasses import dataclass
from datetime import UTC, datetime
from typing import Any

FEATURE_VERSION = "behavior-v1"
MISSING_POLICY = "zero_fill_with_missing_ratio_feature"
WINDOW_SECONDS = 300
ROLLING_1H_SECONDS = 3600
ROLLING_24H_SECONDS = 86400

FEATURE_NAMES: tuple[str, ...] = (
    "slice_bytes_sum",
    "connection_count",
    "dst_entropy",
    "proto_tcp_ratio",
    "proto_udp_ratio",
    "proto_icmp_ratio",
    "proto_other_ratio",
    "packet_bytes_mean",
    "packet_bytes_std",
    "rolling_1h_mean",
    "rolling_1h_var",
    "rolling_24h_mean",
    "rolling_24h_var",
    "missing_ratio",
)


class FeatureExtractionError(ValueError):
    """输入不足以提取行为特征。"""


@dataclass(frozen=True)
class FeatureVector:
    feature_version: str
    vector: tuple[float, ...]
    missing_ratio: float
    sample_count: int
    window_seconds: int

    def as_dict(self) -> dict[str, float]:
        return {name: value for name, value in zip(FEATURE_NAMES, self.vector, strict=True)}


def normalize_group_part(value: str | None) -> str:
    text = (value or "").strip().lower()
    if not text:
        return "unknown"
    cleaned = "".join(ch if ch.isalnum() or ch in "._-" else "_" for ch in text)
    return cleaned[:64] or "unknown"


def group_key(device_type: str | None, role: str | None, region: str | None) -> str:
    """构造分组键：设备类型 × 角色 × 区域。"""
    return "|".join(
        (normalize_group_part(device_type), normalize_group_part(role), normalize_group_part(region))
    )


def parent_group_keys(group_key_value: str) -> tuple[str, ...]:
    """返回分组键的上级组链（G2-21）：逐级将最细粒度维度降为 unknown。

    例如 ``laptop|employee|cn-east`` 依次回退到
    ``laptop|employee|unknown``、``laptop|unknown|unknown``、``unknown|unknown|unknown``。
    """
    parts = [part.strip() or "unknown" for part in (group_key_value or "").split("|")]
    if len(parts) <= 1:
        return ()
    parents: list[str] = []
    candidate = list(parts)
    for index in range(len(parts) - 1, -1, -1):
        candidate[index] = "unknown"
        value = "|".join(candidate)
        if value != group_key_value and value not in parents:
            parents.append(value)
    return tuple(parents)


def _parse_timestamp(value: Any) -> float:
    if isinstance(value, bool):
        raise FeatureExtractionError("timestamp 非法")
    if isinstance(value, (int, float)):
        result = float(value)
        if not math.isfinite(result):
            raise FeatureExtractionError("timestamp 非法")
        return result
    if isinstance(value, str) and value.strip():
        text = value.strip().replace("Z", "+00:00")
        try:
            parsed = datetime.fromisoformat(text)
        except ValueError as exc:
            raise FeatureExtractionError(f"timestamp 无法解析: {value}") from exc
        if parsed.tzinfo is None:
            parsed = parsed.replace(tzinfo=UTC)
        return parsed.timestamp()
    raise FeatureExtractionError("事件缺少 timestamp")


def _event_bytes(event: dict[str, Any]) -> tuple[float, bool]:
    value = event.get("bytes")
    if value is None or isinstance(value, bool) or not isinstance(value, (int, float)):
        return 0.0, True
    numeric = float(value)
    if not math.isfinite(numeric) or numeric < 0:
        return 0.0, True
    return numeric, False


def _protocol(event: dict[str, Any]) -> tuple[str, bool]:
    raw = event.get("protocol")
    if not isinstance(raw, str) or not raw.strip():
        return "other", True
    normalized = raw.strip().lower()
    if normalized in ("tcp", "udp", "icmp"):
        return normalized, False
    if normalized in ("tcp6", "udp6"):
        return normalized[:3], False
    return "other", False


def _dst_token(event: dict[str, Any]) -> tuple[str, bool]:
    value = event.get("dst_hash")
    if not isinstance(value, str) or not value.strip():
        return "", True
    return value.strip().lower(), False


def _entropy(values: Sequence[str]) -> float:
    if not values:
        return 0.0
    counts: dict[str, int] = {}
    for value in values:
        counts[value] = counts.get(value, 0) + 1
    total = len(values)
    entropy = 0.0
    for count in counts.values():
        ratio = count / total
        entropy -= ratio * math.log2(ratio)
    return round(entropy, 6)


def _mean_variance(values: Sequence[float]) -> tuple[float, float]:
    if not values:
        return 0.0, 0.0
    mean = sum(values) / len(values)
    variance = sum((value - mean) ** 2 for value in values) / len(values)
    return round(mean, 6), round(variance, 6)


def extract_feature_vector(
    events: Iterable[dict[str, Any]],
    history: Iterable[dict[str, Any]] | None = None,
    window_seconds: int = WINDOW_SECONDS,
) -> FeatureVector:
    """按窗口提取行为特征向量。

    缺失值策略：bytes 缺失按 0 填充、protocol 缺失归入 other、dst_hash 缺失不参与熵计算，
    并统一在 missing_ratio 特征中显式体现；无事件时抛出 FeatureExtractionError。
    """
    window_events = list(events)
    if not window_events:
        raise FeatureExtractionError("至少需要一条窗口内事件")
    if window_seconds <= 0:
        raise FeatureExtractionError("window_seconds 必须为正数")

    parsed: list[tuple[float, float, str, str]] = []
    missing_fields = 0
    for event in window_events:
        if not isinstance(event, dict):
            raise FeatureExtractionError("事件必须为对象")
        timestamp = _parse_timestamp(event.get("timestamp"))
        bytes_value, bytes_missing = _event_bytes(event)
        protocol, protocol_missing = _protocol(event)
        dst_token, dst_missing = _dst_token(event)
        missing_fields += int(bytes_missing) + int(protocol_missing) + int(dst_missing)
        parsed.append((timestamp, bytes_value, protocol, dst_token))

    window_end = max(item[0] for item in parsed)
    window_start = window_end - window_seconds
    recent = [item for item in parsed if item[0] >= window_start]
    if not recent:
        recent = parsed

    bytes_values = [item[1] for item in recent]
    slice_bytes_sum = round(sum(bytes_values), 6)
    connection_count = float(len(recent))
    dst_entropy = _entropy([item[3] for item in recent if item[3]])
    protocol_counts = {"tcp": 0, "udp": 0, "icmp": 0, "other": 0}
    for item in recent:
        protocol_counts[item[2]] += 1
    total = len(recent)
    protocol_ratios = [
        round(protocol_counts[key] / total, 6) for key in ("tcp", "udp", "icmp", "other")
    ]
    packet_mean, packet_var = _mean_variance(bytes_values)
    packet_std = round(math.sqrt(packet_var), 6)

    history_events = list(history or [])
    rolling_missing = 0
    rolling_values: list[tuple[str, float, float]] = []
    for item in history_events + window_events:
        if not isinstance(item, dict):
            raise FeatureExtractionError("历史事件必须为对象")
        timestamp = _parse_timestamp(item.get("timestamp"))
        value, missing = _event_bytes(item)
        if missing:
            rolling_missing += 1
            missing_fields += 1
        rolling_values.append(("rolling", timestamp, value))

    one_hour = [item[2] for item in rolling_values if window_end - ROLLING_1H_SECONDS <= item[1] <= window_end]
    one_day = [item[2] for item in rolling_values if window_end - ROLLING_24H_SECONDS <= item[1] <= window_end]
    if not one_hour:
        rolling_missing += 1
    if not one_day:
        rolling_missing += 1
    mean_1h, var_1h = _mean_variance(one_hour)
    mean_24h, var_24h = _mean_variance(one_day)

    expected_fields = len(window_events) * 3 + len(history_events) + 2
    missing_ratio = round(
        min(1.0, (missing_fields + rolling_missing) / max(1, expected_fields)), 6
    )

    vector = (
        slice_bytes_sum,
        connection_count,
        dst_entropy,
        *protocol_ratios,
        packet_mean,
        packet_std,
        mean_1h,
        var_1h,
        mean_24h,
        var_24h,
        missing_ratio,
    )
    return FeatureVector(
        feature_version=FEATURE_VERSION,
        vector=vector,
        missing_ratio=missing_ratio,
        sample_count=len(recent),
        window_seconds=window_seconds,
    )


def _histogram(reference: Sequence[float], current: Sequence[float], bins: int) -> tuple[list[float], list[float]]:
    if not reference or not current:
        raise ValueError("漂移计算需要非空 reference 与 current")
    if bins < 2:
        raise ValueError("bins 必须至少为 2")
    low = min(reference)
    high = max(reference)
    if low == high:
        low = low - 0.5
        high = high + 0.5
    width = (high - low) / bins

    def counts(values: Sequence[float]) -> list[float]:
        result = [0.0] * bins
        for value in values:
            index = int((value - low) / width)
            if index < 0:
                index = 0
            elif index >= bins:
                index = bins - 1
            result[index] += 1.0
        total = sum(result)
        return [count / total for count in result]

    return counts(reference), counts(current)


def psi(reference: Sequence[float], current: Sequence[float], bins: int = 10) -> float:
    """计算群体稳定性指数（PSI）。"""
    expected, actual = _histogram(reference, current, bins)
    epsilon = 1e-6
    return round(
        sum(
            (actual[i] - expected[i]) * math.log((actual[i] + epsilon) / (expected[i] + epsilon))
            for i in range(len(expected))
        ),
        6,
    )


def kl_divergence(reference: Sequence[float], current: Sequence[float], bins: int = 10) -> float:
    """计算参考分布到当前分布的 KL 散度（对称化前向值）。"""
    expected, actual = _histogram(reference, current, bins)
    epsilon = 1e-6
    return round(
        sum(
            expected[i] * math.log((expected[i] + epsilon) / (actual[i] + epsilon))
            for i in range(len(expected))
        ),
        6,
    )
