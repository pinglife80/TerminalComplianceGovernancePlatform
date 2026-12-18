"""合规风险评分。

规则引擎产出 verdict 与证据，本模块把结构化信号折算为 0-100 风险分与等级。
评分必须可解释、可复现：同一输入永远得到同一输出，不依赖模型权重。
"""

from __future__ import annotations

from dataclasses import dataclass

LEVELS = ("LOW", "MEDIUM", "HIGH", "CRITICAL")

_BASE_BY_VERDICT = {"PASS": 0.0, "UNKNOWN": 30.0, "FAIL": 60.0}


@dataclass(frozen=True)
class RiskScore:
    score: int
    level: str
    reasons: tuple[str, ...]


def _level(score: int) -> str:
    if score < 25:
        return "LOW"
    if score < 50:
        return "MEDIUM"
    if score < 75:
        return "HIGH"
    return "CRITICAL"


def score_compliance(
    verdict: str,
    *,
    severity: float = 0.0,
    confidence: float = 1.0,
    repeated_hits: int = 0,
) -> RiskScore:
    """计算风险分。

    Args:
        verdict: PASS / FAIL / UNKNOWN。
        severity: 规则自身严重度，0.0-1.0。
        confidence: 判定置信度，0.0-1.0。
        repeated_hits: 时间窗内重复命中次数，用于小幅加权（每次 2 分，上限 10 分）。
    """
    if verdict not in _BASE_BY_VERDICT:
        raise ValueError(f"unsupported verdict: {verdict}")
    if not 0.0 <= severity <= 1.0:
        raise ValueError("severity must be within [0, 1]")
    if not 0.0 <= confidence <= 1.0:
        raise ValueError("confidence must be within [0, 1]")
    if repeated_hits < 0:
        raise ValueError("repeated_hits must be >= 0")

    reasons: list[str] = [f"verdict={verdict}"]
    score = _BASE_BY_VERDICT[verdict]
    score += 30.0 * severity
    score *= confidence
    if repeated_hits:
        bonus = min(2.0 * repeated_hits, 10.0)
        score += bonus
        reasons.append(f"repeated_hits={repeated_hits}")
    if severity:
        reasons.append(f"severity={severity:.2f}")

    final = max(0, min(100, round(score)))
    return RiskScore(score=final, level=_level(final), reasons=tuple(reasons))
