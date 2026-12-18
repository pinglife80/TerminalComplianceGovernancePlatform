import pytest

from tcgp_algorithm.scorer import score_compliance


def test_pass_low_risk():
    result = score_compliance("PASS")
    assert result.score == 0
    assert result.level == "LOW"


def test_fail_high_severity_is_critical():
    result = score_compliance("FAIL", severity=1.0, confidence=1.0)
    assert result.score == 90
    assert result.level == "CRITICAL"


def test_fail_mid_severity_is_high():
    result = score_compliance("FAIL", severity=0.3)
    assert result.score == 69
    assert result.level == "HIGH"


def test_unknown_default_is_medium():
    result = score_compliance("UNKNOWN")
    assert result.score == 30
    assert result.level == "MEDIUM"


def test_confidence_scales_score():
    result = score_compliance("FAIL", severity=1.0, confidence=0.5)
    assert result.score == 45
    assert result.level == "MEDIUM"


def test_repeated_hits_are_capped():
    result = score_compliance("PASS", repeated_hits=100)
    assert result.score == 10
    assert "repeated_hits=100" in result.reasons


def test_score_is_clamped_to_100():
    result = score_compliance("FAIL", severity=1.0, repeated_hits=100)
    assert result.score == 100
    assert result.level == "CRITICAL"


@pytest.mark.parametrize(
    ("kwargs", "message"),
    [
        ({"severity": 1.5}, "severity"),
        ({"confidence": -0.1}, "confidence"),
        ({"repeated_hits": -1}, "repeated_hits"),
    ],
)
def test_invalid_arguments_raise(kwargs, message):
    with pytest.raises(ValueError, match=message):
        score_compliance("FAIL", **kwargs)


def test_unknown_verdict_raises():
    with pytest.raises(ValueError, match="verdict"):
        score_compliance("MAYBE")
