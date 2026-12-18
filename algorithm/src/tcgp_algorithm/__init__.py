"""终端合规治理平台算法服务。"""

from tcgp_algorithm.scorer import LEVELS, RiskScore, score_compliance

__all__ = ["LEVELS", "RiskScore", "score_compliance"]
