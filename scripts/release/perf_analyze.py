#!/usr/bin/env python3
"""汇总真实主链 2,000 终端性能基线原始数据并校验 NFR 门槛。"""
import argparse
import csv
import json
import math
from collections import defaultdict
from pathlib import Path

DETECTION_P95_LIMIT_MS = 10_000.0
DETECTION_P99_LIMIT_MS = 30_000.0
ENFORCEMENT_P95_LIMIT_MS = 5_000.0
API_P95_LIMIT_MS = 300.0
SUCCESS_RATE_FLOOR = 0.99
ERROR_RATE_CEILING = 0.01


def percentile(values, p):
    if not values:
        return None
    ordered = sorted(values)
    rank = (len(ordered) - 1) * p
    low = math.floor(rank)
    high = math.ceil(rank)
    if low == high:
        return ordered[low]
    return ordered[low] + (ordered[high] - ordered[low]) * (rank - low)


def stats(values):
    values = [value for value in values if value is not None]
    if not values:
        return {"count": 0, "p50_ms": None, "p95_ms": None, "p99_ms": None, "mean_ms": None, "max_ms": None}
    return {
        "count": len(values),
        "p50_ms": round(percentile(values, 0.50), 3),
        "p95_ms": round(percentile(values, 0.95), 3),
        "p99_ms": round(percentile(values, 0.99), 3),
        "mean_ms": round(sum(values) / len(values), 3),
        "max_ms": round(max(values), 3),
    }


def float_or_none(value):
    if value is None or value == "":
        return None
    try:
        return float(value)
    except ValueError:
        return None


def load_json(path: Path):
    if not path.is_file():
        return {}
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except json.JSONDecodeError:
        return {}


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--artifact-dir", required=True)
    parser.add_argument("--devices", type=int, required=True)
    parser.add_argument("--enforce", type=int, default=1)
    args = parser.parse_args()
    artifact = Path(args.artifact_dir)

    events_path = artifact / "perf-events.csv"
    rows = list(csv.DictReader(events_path.open(encoding="utf-8")))
    by_source = defaultdict(int)
    detection_e2e = []
    detection_pipeline = []
    enforcement = []
    outbox_publish = []
    enforcement_other = []
    state_counts = defaultdict(int)
    for row in rows:
        by_source[row.get("source_id", "")] += 1
        detection_e2e.append(float_or_none(row.get("detection_event_ms")))
        detection_pipeline.append(float_or_none(row.get("detection_pipeline_ms")))
        outbox_publish.append(float_or_none(row.get("outbox_publish_ms")))
        state = row.get("state", "")
        state_counts[state] += 1
        value = float_or_none(row.get("enforcement_ms"))
        if state == "EFFECTIVE":
            enforcement.append(value)
        else:
            enforcement_other.append(value)

    timeseries = []
    ts_path = artifact / "timeseries.csv"
    if ts_path.is_file():
        for row in csv.DictReader(ts_path.open(encoding="utf-8")):
            timeseries.append({key: float_or_none(value) if key != "timestamp_ms" else int(float(value or 0))
                               for key, value in row.items()})
    peak_pending = max((int(row.get("outbox_pending") or 0) for row in timeseries), default=0)
    peak_age = max((row.get("outbox_max_age_ms") or 0 for row in timeseries), default=0)
    started_at = timeseries[0]["timestamp_ms"] if timeseries else 0
    finished_at = timeseries[-1]["timestamp_ms"] if timeseries else 0
    last_pending_index = max((index for index, row in enumerate(timeseries) if (row.get("outbox_pending") or 0) > 0), default=-1)
    drain_ms = None
    if last_pending_index >= 0 and last_pending_index + 1 < len(timeseries):
        drain_ms = timeseries[last_pending_index + 1]["timestamp_ms"] - timeseries[last_pending_index]["timestamp_ms"]

    resource_peak = {}
    resources_path = artifact / "resources.csv"
    if resources_path.is_file():
        for row in csv.DictReader(resources_path.open(encoding="utf-8")):
            name = row.get("container", "")
            cpu = float_or_none(row.get("cpu_percent")) or 0.0
            mem = float_or_none(row.get("mem_percent")) or 0.0
            current = resource_peak.setdefault(name, {"max_cpu_percent": 0.0, "max_mem_percent": 0.0, "mem_usage": ""})
            current["max_cpu_percent"] = round(max(current["max_cpu_percent"], cpu), 2)
            current["max_mem_percent"] = round(max(current["max_mem_percent"], mem), 2)
            if mem >= current["max_mem_percent"]:
                current["mem_usage"] = row.get("mem_usage", "")

    api_latency = defaultdict(list)
    api_path = artifact / "api-latency.csv"
    if api_path.is_file():
        for row in csv.DictReader(api_path.open(encoding="utf-8")):
            value = float_or_none(row.get("elapsed_ms"))
            if value is not None:
                api_latency[row.get("endpoint", "")].append(value)

    db_summary = load_json(artifact / "db-summary.json")
    metrics = load_json(artifact / "data-plane-metrics.json")
    detection_metrics = load_json(artifact / "detection-stats.json").get("detection", {})
    ingest_metrics = load_json(artifact / "ingest-stats.json").get("ingest", {})
    enforcement_metrics = load_json(artifact / "enforcement-stats.json").get("enforcement", {})
    throughput = metrics.get("throughput", {})
    enforcement_count = enforcement_metrics.get("total", 0) or 0
    succeeded = enforcement_metrics.get("succeeded", 0) or 0
    success_rate = (succeeded / enforcement_count) if enforcement_count else 0.0

    event_count = int(db_summary.get("events", 0) or 0)
    result_count = int(db_summary.get("results", 0) or 0)
    action_count = int(db_summary.get("actions", 0) or 0)
    effective_count = int(db_summary.get("actions_effective", 0) or 0)
    audit_count = int(db_summary.get("audit_records", 0) or 0)
    terminal_audits = int(db_summary.get("terminal_audits", audit_count) or 0)
    approval_audits = int(db_summary.get("approval_audits", 0) or 0)
    action_approvals = int(db_summary.get("action_approvals", 0) or 0)
    outbox_total = int(db_summary.get("outbox_total", 0) or 0)
    outbox_published = int(db_summary.get("outbox_published", 0) or 0)
    outbox_unpublished = int(db_summary.get("outbox_unpublished", 0) or 0)
    dead_letters = int(db_summary.get("ingest_dead_letters", 0) or 0)
    action_alerts = int(db_summary.get("action_alerts", 0) or 0)
    error_rate = (args.devices - effective_count) / args.devices if args.devices else 1.0
    ingest_error_rate = (
        (throughput.get("dead_lettered", 0) + throughput.get("rate_limited", 0)
         + throughput.get("backpressured", 0) + throughput.get("sink_errors", 0))
        / max(1, throughput.get("received", 0) or 1)
    )
    detection_error_rate = (detection_metrics.get("errors", 0) or 0) / max(1, detection_metrics.get("events_evaluated", 0) or 1)
    enforcement_failure_rate = (
        (enforcement_metrics.get("failed", 0) + enforcement_metrics.get("rolled_back", 0))
        / max(1, enforcement_count)
    )

    detection_stats = stats(detection_e2e)
    detection_pipeline_stats = stats(detection_pipeline)
    enforcement_stats = stats(enforcement)
    outbox_stats = stats(outbox_publish)
    api_stats = {endpoint: stats(values) for endpoint, values in api_latency.items()}

    failures = []
    if event_count != args.devices:
        failures.append(f"事件数 {event_count} != {args.devices}")
    if result_count != args.devices:
        failures.append(f"检测结果数 {result_count} != {args.devices}")
    if action_count != args.devices or effective_count != args.devices:
        failures.append(f"处置命令数 {action_count}/有效 {effective_count} != {args.devices}")
    if outbox_published != args.devices or outbox_unpublished != 0 or outbox_total < args.devices:
        failures.append(f"Outbox 未全部发布: total={outbox_total} published={outbox_published} pending={outbox_unpublished}")
    if terminal_audits < args.devices:
        failures.append(f"终态命令审计数 {terminal_audits} < {args.devices}")
    if dead_letters != 0 or action_alerts != 0:
        failures.append(f"死信或告警非零: dead_letters={dead_letters} alerts={action_alerts}")
    if not by_source.get("syslog-e2e") or not by_source.get("http-pull-e2e"):
        failures.append(f"Syslog/HTTP Pull 双入口未同时覆盖: {dict(by_source)}")
    if success_rate < SUCCESS_RATE_FLOOR:
        failures.append(f"处置成功率 {success_rate:.4f} < {SUCCESS_RATE_FLOOR}")
    if error_rate > ERROR_RATE_CEILING:
        failures.append(f"端到端失败率 {error_rate:.4f} > {ERROR_RATE_CEILING}")
    if detection_stats["p95_ms"] is None or detection_stats["p95_ms"] > DETECTION_P95_LIMIT_MS:
        failures.append(f"检测 P95 {detection_stats['p95_ms']} > {DETECTION_P95_LIMIT_MS}ms")
    if detection_stats["p99_ms"] is None or detection_stats["p99_ms"] > DETECTION_P99_LIMIT_MS:
        failures.append(f"检测 P99 {detection_stats['p99_ms']} > {DETECTION_P99_LIMIT_MS}ms")
    if enforcement_stats["p95_ms"] is None or enforcement_stats["p95_ms"] > ENFORCEMENT_P95_LIMIT_MS:
        failures.append(f"处置 P95 {enforcement_stats['p95_ms']} > {ENFORCEMENT_P95_LIMIT_MS}ms")
    for endpoint, api in api_stats.items():
        if api["p95_ms"] is not None and api["p95_ms"] > API_P95_LIMIT_MS:
            failures.append(f"API {endpoint} P95 {api['p95_ms']} > {API_P95_LIMIT_MS}ms")

    summary = {
        "devices": args.devices,
        "events": event_count,
        "events_by_source": dict(by_source),
        "results": result_count,
        "results_by_verdict": db_summary.get("results_by_verdict", {}),
        "actions": action_count,
        "actions_by_state": db_summary.get("actions_by_state", {}),
        "audit_records": audit_count,
        "terminal_audits": terminal_audits,
        "approval_audits": approval_audits,
        "action_approvals": action_approvals,
        "outbox": {
            "total": outbox_total,
            "published": outbox_published,
            "unpublished": outbox_unpublished,
            "peak_pending": peak_pending,
            "peak_pending_age_ms": round(peak_age, 3),
            "drain_ms_after_last_pending": drain_ms,
        },
        "ingest": ingest_metrics,
        "detection": detection_metrics,
        "enforcement": enforcement_metrics,
        "latency": {
            "detection_event_to_result": detection_stats,
            "detection_pipeline": detection_pipeline_stats,
            "enforcement_decision_to_effective": enforcement_stats,
            "outbox_publish": outbox_stats,
            "api_read": api_stats,
        },
        "error_rates": {
            "end_to_end_failure_rate": round(error_rate, 6),
            "ingest_error_rate": round(ingest_error_rate, 6),
            "detection_error_rate": round(detection_error_rate, 6),
            "enforcement_failure_rate": round(enforcement_failure_rate, 6),
        },
        "success_rate": round(success_rate, 6),
        "dead_letters": dead_letters,
        "action_alerts": action_alerts,
        "timeseries": {
            "duration_ms": finished_at - started_at if timeseries else 0,
            "samples": len(timeseries),
            "peak_outbox_pending": peak_pending,
            "peak_outbox_age_ms": round(peak_age, 3),
        },
        "resources_peak": resource_peak,
        "thresholds": {
            "detection_p95_ms": DETECTION_P95_LIMIT_MS,
            "detection_p99_ms": DETECTION_P99_LIMIT_MS,
            "enforcement_p95_ms": ENFORCEMENT_P95_LIMIT_MS,
            "api_read_p95_ms": API_P95_LIMIT_MS,
            "success_rate_min": SUCCESS_RATE_FLOOR,
            "error_rate_max": ERROR_RATE_CEILING,
        },
        "failures": failures,
        "passed": not failures,
    }
    (artifact / "perf-summary.json").write_text(json.dumps(summary, ensure_ascii=False, indent=2), encoding="utf-8")
    report = [
        "# 真实主链性能基线摘要（2,000 终端口径）",
        "",
        f"- 设备数：{args.devices}；事件：{event_count}（{dict(by_source)}）；结果：{result_count}；处置命令：{action_count}（有效 {effective_count}，审批记录 {action_approvals}）；终态命令审计：{terminal_audits}（审计记录总数 {audit_count}，审批审计 {approval_audits}）",
        f"- 检测时延（事件时间→结果）：P50={detection_stats['p50_ms']}ms P95={detection_stats['p95_ms']}ms P99={detection_stats['p99_ms']}ms Max={detection_stats['max_ms']}ms",
        f"- 检测管道时延（入库→结果）：P50={detection_pipeline_stats['p50_ms']}ms P95={detection_pipeline_stats['p95_ms']}ms P99={detection_pipeline_stats['p99_ms']}ms",
        f"- 处置回读时延（决策→生效）：P50={enforcement_stats['p50_ms']}ms P95={enforcement_stats['p95_ms']}ms P99={enforcement_stats['p99_ms']}ms Max={enforcement_stats['max_ms']}ms",
        f"- Outbox 投递时延：P50={outbox_stats['p50_ms']}ms P95={outbox_stats['p95_ms']}ms P99={outbox_stats['p99_ms']}ms；峰值积压={peak_pending}，峰值积压年龄={round(peak_age, 3)}ms，最终未发布={outbox_unpublished}",
        f"- 处置成功率={success_rate:.4f}；端到端失败率={error_rate:.6f}；采集错误率={ingest_error_rate:.6f}；检测错误率={detection_error_rate:.6f}；处置失败/回滚率={enforcement_failure_rate:.6f}",
        f"- API 读接口时延：{json.dumps(api_stats, ensure_ascii=False)}",
        f"- 资源峰值：{json.dumps(resource_peak, ensure_ascii=False)}",
        f"- 结论：{'PASS' if not failures else 'FAIL'} {failures if failures else ''}",
    ]
    (artifact / "perf-report.md").write_text("\n".join(report) + "\n", encoding="utf-8")
    print("\n".join(report))
    if failures and args.enforce:
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
