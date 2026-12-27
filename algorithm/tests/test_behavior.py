"""行为基线特征、模型、注册表、训练与在线服务测试（FR-AI-01~04、STD-AI-001）。"""

from __future__ import annotations

import json
import random
import sys
from http.client import HTTPConnection
from http.server import ThreadingHTTPServer
from threading import Thread

import pytest

from tcgp_algorithm import drift, service, trainer
from tcgp_algorithm.behavior_model import (
    BehaviorBaselineModel,
    ModelArtifactError,
    checksum_of,
    sign_checksum,
    verify_signature,
)
from tcgp_algorithm.features import (
    FEATURE_NAMES,
    FEATURE_VERSION,
    FeatureExtractionError,
    extract_feature_vector,
    group_key,
    kl_divergence,
    parent_group_keys,
    psi,
)
from tcgp_algorithm.registry import ModelRegistry, RegistryError
from tcgp_algorithm.trainer import train_model

SIGNING_KEY = "local-behavior-signing-key-0123456789abcdef"


def _normal_events(index: int, rng: random.Random) -> list[dict]:
    base_time = 1_700_000_000 + index * 600
    dst_pool = ["h1", "h2", "h3"]
    events = []
    for offset in range(4):
        events.append(
            {
                "timestamp": base_time + offset,
                "bytes": 900 + rng.randint(0, 200),
                "dst_hash": rng.choice(dst_pool),
                "protocol": "tcp" if offset % 2 == 0 else "udp",
            }
        )
    return events


def _anomaly_events(index: int, rng: random.Random) -> list[dict]:
    base_time = 1_700_100_000 + index * 600
    events = []
    for offset in range(12):
        events.append(
            {
                "timestamp": base_time + offset,
                "bytes": 40000 + rng.randint(0, 10000),
                "dst_hash": f"dst-{offset}-{rng.randint(0, 1000)}",
                "protocol": "icmp" if offset % 3 == 0 else "other",
            }
        )
    return events


def _dataset(count: int = 32, anomalies: int = 6, seed: int = 7):
    rng = random.Random(seed)
    normal_rows = []
    normal_labels = []
    for index in range(count):
        extracted = extract_feature_vector(_normal_events(index, rng))
        normal_rows.append(extracted.vector)
        normal_labels.append(False)
    anomaly_rows = []
    anomaly_labels = []
    for index in range(anomalies):
        extracted = extract_feature_vector(_anomaly_events(index, rng))
        anomaly_rows.append(extracted.vector)
        anomaly_labels.append(True)
    return normal_rows, normal_labels, anomaly_rows, anomaly_labels


def _train_model(seed: int = 7, threshold_quantile: float = 0.95) -> BehaviorBaselineModel:
    normal_rows, normal_labels, anomaly_rows, anomaly_labels = _dataset()
    train_rows = normal_rows[:24]
    train_labels = normal_labels[:24]
    validation_rows = normal_rows[24:] + anomaly_rows
    validation_labels = normal_labels[24:] + anomaly_labels
    model = BehaviorBaselineModel("behavior-baseline", 1, "laptop|employee|cn-east")
    model.fit(
        train_rows,
        labels=train_labels,
        validation_rows=validation_rows,
        validation_labels=validation_labels,
        seed=seed,
        epochs=40,
        n_trees=12,
        threshold_quantile=threshold_quantile,
        training_range={"samples": len(train_rows) + len(validation_rows)},
        owner="ai-owner",
    )
    return model


def test_feature_extraction_is_deterministic_and_handles_missing_policy():
    events = [
        {"timestamp": 1_700_000_000, "bytes": 100, "dst_hash": "a", "protocol": "tcp"},
        {"timestamp": 1_700_000_010, "bytes": 300, "dst_hash": "b", "protocol": "udp"},
    ]
    first = extract_feature_vector(events)
    second = extract_feature_vector(events)
    assert first == second
    assert first.feature_version == FEATURE_VERSION
    assert len(first.vector) == len(FEATURE_NAMES)
    assert first.missing_ratio == 0.0
    assert first.as_dict()["slice_bytes_sum"] == 400.0
    assert first.as_dict()["connection_count"] == 2.0
    assert first.as_dict()["proto_tcp_ratio"] == 0.5

    missing = extract_feature_vector(
        [
            {"timestamp": 1_700_000_000},
            {"timestamp": "2023-11-14T22:13:30Z", "bytes": -1, "protocol": "sctp"},
        ]
    )
    assert missing.missing_ratio > 0.0
    assert missing.as_dict()["proto_other_ratio"] == 1.0

    with pytest.raises(FeatureExtractionError):
        extract_feature_vector([])
    with pytest.raises(FeatureExtractionError):
        extract_feature_vector([{"bytes": 1}])
    with pytest.raises(FeatureExtractionError):
        extract_feature_vector([{"timestamp": 1}], window_seconds=0)


def test_group_key_and_drift_statistics():
    assert group_key("Laptop PC", "Employee", "cn-east") == "laptop_pc|employee|cn-east"
    assert group_key(None, "", None) == "unknown|unknown|unknown"

    reference = [float(value) for value in range(100)]
    same = [float(value) for value in range(100)]
    shifted = [float(value + 500) for value in range(100)]
    assert psi(reference, same) == 0.0
    assert kl_divergence(reference, same) == 0.0
    assert psi(reference, shifted) > 0.25
    assert kl_divergence(reference, shifted) > 0.2
    with pytest.raises(ValueError):
        psi([], same)
    with pytest.raises(ValueError):
        psi(reference, same, bins=1)


def test_model_training_is_reproducible_and_detects_anomalies():
    first = _train_model(seed=7)
    second = _train_model(seed=7)
    assert first.checksum() == second.checksum()
    assert first.metrics["samples"] == 14
    assert first.metrics["recall"] >= 0.5
    assert first.metrics["false_positive_rate"] <= 0.25
    assert first.model_card["default_action"] == "ALERT_ONLY"
    assert first.model_card["feature_version"] == FEATURE_VERSION

    normal_row = _dataset()[0][0]
    anomaly_row = _dataset()[2][0]
    normal_result = first.score(normal_row)
    anomaly_result = first.score(anomaly_row)
    assert anomaly_result.score > normal_result.score
    assert anomaly_result.reconstruction_error >= 0.0
    assert 0.0 <= anomaly_result.forest_score <= 1.0
    assert len(anomaly_result.contributions) == 3
    assert "feature" in anomaly_result.contributions[0]
    assert anomaly_result.as_dict()["threshold"] == normal_result.threshold

    with pytest.raises(ValueError):
        first.score([0.0] * (len(FEATURE_NAMES) - 1))
    with pytest.raises(ValueError):
        BehaviorBaselineModel("empty", 1, "g").fit([[0.0] * len(FEATURE_NAMES)] * 3)
    with pytest.raises(ValueError):
        BehaviorBaselineModel("bad", 1, "g").fit(
            [[0.0] * len(FEATURE_NAMES)] * 14, labels=[False]
        )


def test_artifact_roundtrip_checksum_and_signature(tmp_path):
    model = _train_model(seed=11)
    artifact_path = tmp_path / "artifact.json"
    checksum, payload = model.save_artifact(artifact_path)
    assert checksum == checksum_of(payload)
    signature = sign_checksum(checksum, SIGNING_KEY)
    assert verify_signature(checksum, signature, SIGNING_KEY)
    assert not verify_signature(checksum, signature, "wrong-key")

    loaded = BehaviorBaselineModel.load_artifact(
        artifact_path,
        expected_checksum=checksum,
        expected_signature=signature,
        signing_key=SIGNING_KEY,
    )
    normal_row = _dataset()[0][0]
    assert loaded.score(normal_row).as_dict() == model.score(normal_row).as_dict()
    assert loaded.clone().checksum() == checksum

    tampered = json.loads(artifact_path.read_text(encoding="utf-8"))
    tampered["payload"]["threshold"] = 0.0
    artifact_path.write_text(json.dumps(tampered), encoding="utf-8")
    with pytest.raises(ModelArtifactError):
        BehaviorBaselineModel.load_artifact(artifact_path, expected_checksum=checksum)
    with pytest.raises(ModelArtifactError):
        BehaviorBaselineModel.load_artifact(tmp_path / "missing.json")


def test_registry_registration_immutability_canary_rollback_and_drift(tmp_path):
    registry = ModelRegistry(tmp_path / "registry")
    model = _train_model(seed=7)
    metadata = registry.register(model, signing_key=SIGNING_KEY, owner="ai-owner")
    assert metadata["status"] == "CANDIDATE"
    assert metadata["signature"].startswith("hmac-sha256:")
    assert registry.list_models()[0]["name"] == "behavior-baseline"
    assert registry.get_version("behavior-baseline", 1)["checksum"] == metadata["checksum"]
    assert registry.resolve_version("behavior-baseline", "laptop|employee|cn-east") is None
    with pytest.raises(RegistryError):
        registry.register(model, signing_key=SIGNING_KEY)
    with pytest.raises(RegistryError):
        registry.get_version("missing", 1)

    loaded = registry.load_model("behavior-baseline", 1, signing_key=SIGNING_KEY)
    assert loaded.score(_dataset()[0][0]).as_dict() == model.score(_dataset()[0][0]).as_dict()
    with pytest.raises(RegistryError):
        registry.load_model("behavior-baseline", 1, signing_key="wrong-key")

    second = BehaviorBaselineModel("behavior-baseline", 2, "laptop|employee|cn-east")
    normal_rows, normal_labels, anomaly_rows, anomaly_labels = _dataset(seed=13)
    second.fit(
        normal_rows[:24],
        labels=normal_labels[:24],
        validation_rows=normal_rows[24:] + anomaly_rows,
        validation_labels=normal_labels[24:] + anomaly_labels,
        seed=13,
        epochs=30,
        n_trees=8,
    )
    registry.register(second, signing_key=SIGNING_KEY)

    promoted = registry.publish("behavior-baseline", 1, mode="PRODUCTION", actor="admin-a")
    assert promoted["routing"]["productionVersion"] == 1
    assert promoted["version"]["status"] == "PRODUCTION"

    canary = registry.publish(
        "behavior-baseline",
        2,
        mode="CANARY",
        device_groups=["laptop|employee|cn-east"],
        actor="admin-a",
    )
    assert canary["routing"]["canaryVersion"] == 2
    assert registry.resolve_version("behavior-baseline", "laptop|employee|cn-east") == 2
    assert registry.resolve_version("behavior-baseline", "desktop|employee|cn-east") == 1
    assert registry.routing_for("behavior-baseline", "laptop|employee|cn-east")["version"] == 2
    with pytest.raises(RegistryError):
        registry.publish("behavior-baseline", 2, mode="CANARY", device_groups=[], canary_percent=150)
    with pytest.raises(RegistryError):
        registry.publish("behavior-baseline", 9, mode="PRODUCTION")
    with pytest.raises(RegistryError):
        registry.publish("behavior-baseline", 2, mode="INVALID")

    # 灰度漂移越界自动回滚灰度版本。
    canary_drift = registry.compute_and_record_drift(
        "behavior-baseline",
        2,
        [list(row) for row in normal_rows[:10]],
        [list(row) for row in anomaly_rows],
    )
    assert canary_drift["breached"] is True
    assert canary_drift["action"] == "ROLLBACK_CANARY"
    assert canary_drift["rolledBack"] is True
    assert canary_drift["activeVersion"] == 1
    assert registry.resolve_version("behavior-baseline", "laptop|employee|cn-east") == 1

    # 生产版本漂移越界自动回滚到上一稳定版本（TC-AI-01）。
    promoted2 = registry.publish("behavior-baseline", 2, mode="PRODUCTION", actor="admin-a")
    assert promoted2["routing"]["productionVersion"] == 2
    assert promoted2["routing"]["previousProductionVersion"] == 1
    production_drift = registry.record_drift(
        "behavior-baseline",
        2,
        psi_value=0.4,
        kl_value=0.3,
        actor="drift-monitor",
    )
    assert production_drift["action"] == "ROLLBACK_PRODUCTION"
    assert production_drift["rolledBack"] is True
    assert production_drift["activeVersion"] == 1
    assert registry.routing_for("behavior-baseline")["productionVersion"] == 1
    assert registry.get_version("behavior-baseline", 1)["status"] == "PRODUCTION"
    assert registry.list_drift("behavior-baseline")[-1]["action"] == "ROLLBACK_PRODUCTION"

    # 低于阈值不触发回滚；没有上一稳定版本时仅告警。
    no_drift = registry.record_drift("behavior-baseline", 1, psi_value=0.05, kl_value=0.01)
    assert no_drift["breached"] is False
    assert no_drift["action"] == "NONE"
    solo = BehaviorBaselineModel("solo-baseline", 1, "server|ops|cn-east")
    normal_rows_2, normal_labels_2, anomaly_rows_2, anomaly_labels_2 = _dataset(seed=17)
    solo.fit(
        normal_rows_2[:24],
        labels=normal_labels_2[:24],
        validation_rows=normal_rows_2[24:] + anomaly_rows_2,
        validation_labels=normal_labels_2[24:] + anomaly_labels_2,
        seed=17,
        epochs=20,
        n_trees=6,
    )
    registry.register(solo, signing_key=SIGNING_KEY)
    registry.publish("solo-baseline", 1, mode="PRODUCTION", actor="admin-a")
    explicit_alert = registry.record_drift("solo-baseline", 1, psi_value=0.9, kl_value=0.9)
    assert explicit_alert["action"] == "ALERT"
    assert explicit_alert["alertNeeded"] is True
    with pytest.raises(RegistryError):
        registry.record_drift("behavior-baseline", 1, psi_value=-1, kl_value=0.1)
    with pytest.raises(RegistryError):
        registry.record_drift("behavior-baseline", 1, psi_value=float("nan"), kl_value=0.1)

    explicit_rollback = registry.rollback("behavior-baseline", target_version=2, reason="人工回滚")
    assert explicit_rollback["routing"]["productionVersion"] == 2
    with pytest.raises(RegistryError):
        registry.rollback("behavior-baseline", target_version=2)
    with pytest.raises(RegistryError):
        registry.rollback("behavior-baseline", target_version=99)


def test_trainer_cli_function_and_no_training_contamination(tmp_path):
    rng = random.Random(3)
    samples = []
    for index in range(26):
        samples.append(
            {
                "events": _normal_events(index, rng),
                "label": False,
            }
        )
    for index in range(4):
        samples.append({"events": _anomaly_events(index, rng), "label": True})
    config = {
        "modelName": "behavior-baseline",
        "version": 1,
        "groupKey": "laptop|employee|cn-east",
        "owner": "ai-owner",
        "samples": samples,
        "seed": 5,
        "epochs": 30,
        "trees": 8,
    }
    metadata = train_model(config, registry_dir=tmp_path / "trained", signing_key=SIGNING_KEY)
    assert metadata["version"] == 1
    assert metadata["status"] == "CANDIDATE"
    assert metadata["metrics"]["samples"] >= 1
    assert metadata["modelCard"]["default_action"] == "ALERT_ONLY"
    assert metadata["trainingRange"]["featureVersion"] == FEATURE_VERSION
    with pytest.raises(ValueError):
        train_model({**config, "samples": samples[:2]}, registry_dir=tmp_path, signing_key=SIGNING_KEY)
    with pytest.raises(ValueError):
        train_model({**config, "modelName": ""}, registry_dir=tmp_path, signing_key=SIGNING_KEY)


@pytest.fixture
def behavior_server(tmp_path):
    registry = ModelRegistry(tmp_path / "service-registry")
    model = _train_model(seed=7)
    registry.register(model, signing_key=SIGNING_KEY)
    registry.publish("behavior-baseline", 1, mode="PRODUCTION", actor="admin")
    original = (
        service._Handler.registry,
        service._Handler.model_name,
        service._Handler.verify_key,
        service._Handler.timeout_ms,
    )
    service._Handler.registry = registry
    service._Handler.model_name = "behavior-baseline"
    service._Handler.verify_key = SIGNING_KEY
    service._Handler.timeout_ms = 100.0
    server = ThreadingHTTPServer(("127.0.0.1", 0), service._Handler)
    thread = Thread(target=server.serve_forever, name="behavior-test-server")
    thread.start()
    try:
        yield server.server_port, model
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=2)
        (
            service._Handler.registry,
            service._Handler.model_name,
            service._Handler.verify_key,
            service._Handler.timeout_ms,
        ) = original
        service._Handler._model_cache.clear()


def _request(port: int, method: str, path: str, payload: object | None = None):
    connection = HTTPConnection("127.0.0.1", port, timeout=3)
    try:
        body = json.dumps(payload).encode("utf-8") if payload is not None else None
        headers = {"Content-Type": "application/json"} if body is not None else {}
        connection.request(method, path, body=body, headers=headers)
        response = connection.getresponse()
        return response.status, json.loads(response.read())
    finally:
        connection.close()


def test_behavior_score_endpoint_returns_explainable_alert_only_result(behavior_server):
    port, _ = behavior_server
    rng = random.Random(9)
    status, body = _request(
        port,
        "POST",
        "/api/v1/behavior/score",
        {
            "deviceGroup": "laptop|employee|cn-east",
            "deviceIdHash": "a" * 64,
            "events": _normal_events(1, rng),
        },
    )
    assert status == 200
    assert body["available"] is True
    assert body["degraded"] is False
    assert body["modelName"] == "behavior-baseline"
    assert body["modelVersion"] == 1
    assert body["featureVersion"] == FEATURE_VERSION
    assert body["action"] == "ALERT_ONLY"
    assert 0.0 <= body["score"] <= 1.0
    assert len(body["contributions"]) == 3
    assert "events" not in body

    status, anomaly = _request(
        port,
        "POST",
        "/api/v1/behavior/score",
        {"deviceGroup": "laptop|employee|cn-east", "events": _anomaly_events(1, rng)},
    )
    assert status == 200
    assert anomaly["anomaly"] is True
    assert anomaly["action"] == "ALERT_ONLY"

    status, baseline_missing = _request(
        port,
        "POST",
        "/api/v1/behavior/score",
        {"deviceGroup": "unknown-group", "events": _normal_events(1, rng)},
    )
    assert status == 200
    assert baseline_missing["available"] is True

    status, invalid = _request(
        port, "POST", "/api/v1/behavior/score", {"deviceGroup": "", "events": []}
    )
    assert status == 422
    assert invalid["code"] == "VAL_422"

    service._Handler.timeout_ms = 1e-9
    status, degraded = _request(
        port,
        "POST",
        "/api/v1/behavior/score",
        {"deviceGroup": "laptop|employee|cn-east", "events": _normal_events(1, rng)},
    )
    assert status == 200
    assert degraded["available"] is False
    assert degraded["degraded"] is True
    assert degraded["reason"] == "TIMEOUT"
    assert degraded["action"] == "ALERT_ONLY"
    service._Handler.timeout_ms = 100.0


def test_drift_endpoint_and_registry_failures(behavior_server):
    port, _ = behavior_server
    normal_rows, _, anomaly_rows, _ = _dataset()
    status, record = _request(
        port,
        "POST",
        "/api/v1/behavior/drift",
        {
            "modelName": "behavior-baseline",
            "version": 1,
            "referenceVectors": [list(row) for row in normal_rows[:12]],
            "currentVectors": [list(row) for row in anomaly_rows],
        },
    )
    assert status == 200
    assert record["breached"] is True
    assert record["alertNeeded"] is True

    status, _invalid = _request(
        port,
        "POST",
        "/api/v1/behavior/drift",
        {"referenceVectors": [[1.0]], "currentVectors": [["bad"]]},
    )
    assert status == 422

    service._Handler.registry = None
    status, unavailable = _request(
        port, "POST", "/api/v1/behavior/score", {"deviceGroup": "g", "events": [{"timestamp": 1}]}
    )
    assert status == 200
    assert unavailable["available"] is False
    assert unavailable["reason"] == "NO_BASELINE"
    status, drift_unavailable = _request(
        port, "POST", "/api/v1/behavior/drift", {"referenceVectors": [[1.0]], "currentVectors": [[1.0]]}
    )
    assert status == 503
    assert drift_unavailable["code"] == "DEP_503"


def _small_trainer_config(version: int | None = None) -> dict:
    rng = random.Random(5)
    samples = [
        {"events": _normal_events(index, rng), "label": False} for index in range(20)
    ]
    samples.extend(
        {"events": _anomaly_events(index, rng), "label": True} for index in range(4)
    )
    config: dict = {
        "modelName": "behavior-baseline",
        "groupKey": "laptop|employee|cn-east",
        "owner": "ai-owner",
        "samples": samples,
        "seed": 5,
        "epochs": 30,
        "trees": 8,
    }
    if version is not None:
        config["version"] = version
    return config


def test_trainer_auto_version_skip_existing_publish_and_cli(
    tmp_path, monkeypatch, capsys
):
    """G-09/FR-AI-02：离线训练支持自动递增版本、幂等重跑、显式发布与签名 fail-closed。"""
    config = _small_trainer_config()
    registry_dir = tmp_path / "registry"
    first = trainer.train_model(config, registry_dir=registry_dir, signing_key=SIGNING_KEY)
    assert first["version"] == 1
    assert first["status"] == "CANDIDATE"
    second = trainer.train_model(config, registry_dir=registry_dir, signing_key=SIGNING_KEY)
    assert second["version"] == 2
    skipped = trainer.train_model(
        {**config, "version": 1},
        registry_dir=registry_dir,
        signing_key=SIGNING_KEY,
        skip_existing=True,
    )
    assert skipped["version"] == 1
    assert skipped["skipped"] is True
    with pytest.raises(RegistryError):
        trainer.train_model(
            {**config, "version": 1},
            registry_dir=registry_dir,
            signing_key="wrong-key",
            skip_existing=True,
        )
    with pytest.raises(ValueError):
        trainer.train_model(
            {**config, "version": -1},
            registry_dir=registry_dir,
            signing_key=SIGNING_KEY,
        )

    input_file = tmp_path / "training.json"
    input_file.write_text(json.dumps({**config, "version": 3}), encoding="utf-8")
    monkeypatch.setattr(
        sys,
        "argv",
        [
            "trainer",
            "--input",
            str(input_file),
            "--registry-dir",
            str(registry_dir),
            "--signing-key",
            SIGNING_KEY,
            "--publish",
        ],
    )
    trainer.main()
    payload = json.loads(capsys.readouterr().out)
    assert payload["version"] == 3
    assert payload["published"] is True
    assert payload["routing"]["productionVersion"] == 3
    assert payload["metrics"]["samples"] >= 1
    loaded = ModelRegistry(registry_dir).load_model(
        "behavior-baseline", 3, signing_key=SIGNING_KEY
    )
    assert loaded.model_version == 3


def test_parent_group_fallback_training_and_resolution_G2_21(tmp_path):
    """G2-21：上级组链、样本不足回退上级组样本训练、组解析与漂移定时评估。"""
    assert parent_group_keys("laptop|employee|cn-east") == (
        "laptop|employee|unknown",
        "laptop|unknown|unknown",
        "unknown|unknown|unknown",
    )
    config = _small_trainer_config(1)
    fallback_config = {
        **config,
        "samples": config["samples"][:2],
        "fallbackSamples": config["samples"],
        "fallbackGroupKey": "laptop|employee|unknown",
    }
    registry_dir = tmp_path / "fallback-registry"
    metadata = train_model(fallback_config, registry_dir=registry_dir, signing_key=SIGNING_KEY)
    assert metadata["modelCard"]["fallbackFromGroup"] == "laptop|employee|unknown"
    assert metadata["trainingRange"]["ownSamples"] == 2
    assert metadata["trainingRange"]["fallbackFromGroup"] == "laptop|employee|unknown"

    # 精确组不存在时，按上级组链解析到父组基线模型。
    registry = ModelRegistry(registry_dir)
    registry.publish("behavior-baseline", 1, mode="PRODUCTION", actor="admin")
    version, resolved_group = registry.resolve_version_with_fallback(
        "behavior-baseline", "laptop|employee|cn-south"
    )
    assert version == 1
    assert resolved_group == "laptop|employee|unknown"

    # 漂移定时评估：平稳向量不越界，显著漂移触发告警/回滚标记并存审计记录。
    stable = drift.evaluate_drift(
        {
            "modelName": "behavior-baseline",
            "version": 1,
            "referenceVectors": [[0.0] * 14, [0.1] * 14],
            "currentVectors": [[0.0] * 14, [0.1] * 14],
        },
        registry_dir=registry_dir,
    )
    assert stable["breached"] is False
    breached = drift.evaluate_drift(
        {
            "modelName": "behavior-baseline",
            "version": 1,
            "referenceVectors": [[0.0] * 14],
            "currentVectors": [[10.0] * 14],
        },
        registry_dir=registry_dir,
    )
    assert breached["breached"] is True
    assert breached["alertNeeded"] is True
    assert len(ModelRegistry(registry_dir).list_drift("behavior-baseline")) == 2


def test_behavior_score_fails_closed_on_signature_mismatch(behavior_server):
    """G-09/FR-AI-02：算法服务验签失败必须 fail-closed 返回 422，不返回伪造分数。"""
    port, _ = behavior_server
    original_key = service._Handler.verify_key
    service._Handler.verify_key = "wrong-key"
    service._Handler._model_cache.clear()
    try:
        rng = random.Random(9)
        status, body = _request(
            port,
            "POST",
            "/api/v1/behavior/score",
            {
                "deviceGroup": "laptop|employee|cn-east",
                "deviceIdHash": "b" * 64,
                "events": _normal_events(1, rng),
            },
        )
    finally:
        service._Handler.verify_key = original_key
        service._Handler._model_cache.clear()
    assert status == 422
    assert body["code"] == "VAL_422"
    assert "score" not in body
    assert "anomaly" not in body
