#!/usr/bin/env python3
"""M3-09 合成负载生成器：10,000 终端稳态 + 3 倍突发 + 可选长稳周期。

与 M1/M2 性能基线使用同一身份派生与 Syslog/HTTP Pull 入口格式，仅生成
合成设备标识与 RFC 2544 基准测试保留 IPv4 段（198.18.0.0/15），每终端唯一地址，不包含真实终端信息。
"""
import argparse
import csv
import hashlib
import hmac
import json
import socket
import time
from datetime import datetime, timezone
from pathlib import Path

IDENTITY_PEPPER = b"local-demo-pepper-0123456789abcdef"
HMAC_KEY = b"local-demo-hmac-key-0123456789abcdef"


def iso_utc(epoch_ms: int) -> str:
    return datetime.fromtimestamp(epoch_ms / 1000, tz=timezone.utc).isoformat().replace("+00:00", "Z")


def derive_kdf(_tenant: str, region: str) -> bytes:
    return hmac.new(HMAC_KEY, b"tcgp/hmac-salt/v1\0" + region.encode(), hashlib.sha256).digest()


def device_hash(kdf: bytes, region: str, mac: str) -> str:
    message = b"tcgp/identity/index/v1\0" + region.encode() + b"\0mac\0" + mac.encode()
    return hmac.new(kdf, message, hashlib.sha256).hexdigest()


def synthetic_mac(index: int) -> str:
    raw = bytes([0x02]) + index.to_bytes(5, "big")
    return ":".join(f"{byte:02x}" for byte in raw)


def reserved_ip(index: int) -> str:
    # 使用 RFC 2544 基准测试保留段（198.18.0.0/15），保证 10,000 个合成终端 IP 唯一，避免共享 IP 触发身份冲突风暴与身份漂移污染性能基线。
    value = index + 1
    return f"198.18.{(value >> 8) & 0xff}.{value & 0xff}"


def build_schedule(args) -> list[dict]:
    if args.devices < 1 or args.syslog_devices < 0 or args.syslog_devices > args.devices:
        raise SystemExit("FAIL devices/syslog_devices 参数非法")
    if args.steady_ms < 1 or args.burst_ms < 0 or args.burst_multiplier < 1 or args.soak_cycles < 1:
        raise SystemExit("FAIL steady_ms/burst_ms/burst_multiplier/soak_cycles 参数非法")
    events: list[dict] = []
    seq = 0
    rate_override = float(getattr(args, "rate_eps", 0.0) or 0.0)
    if rate_override < 0:
        raise SystemExit("FAIL rate_eps 不得为负数")
    if rate_override > 0:
        steady_count = int(round(rate_override * args.steady_ms / 1000.0))
        if steady_count < args.devices:
            raise SystemExit(
                f"FAIL rate_eps 过低：稳态事件数 {steady_count} 少于终端数 {args.devices}，"
                "无法覆盖全部终端；请增大 steady_ms、提高 rate_eps 或降低 devices"
            )
        steady_count = max(1, steady_count)
        steady_rate = steady_count / (args.steady_ms / 1000.0)
    else:
        steady_count = args.devices
        steady_rate = args.devices / (args.steady_ms / 1000.0)

    def add(device_index: int, release_ms: int, phase: str):
        nonlocal seq
        syslog = device_index < args.syslog_devices
        prefix = "m3-s" if syslog else "m3-h"
        events.append(
            {
                "event_id": f"{prefix}-{args.run_id}-{seq}",
                "device_index": device_index + args.device_offset,
                "release_ms": int(release_ms),
                "phase": phase,
                "transport": "syslog" if syslog else "http",
            }
        )
        seq += 1

    # 第 1 个稳态周期：默认每终端 1 条事件；指定 rate_eps 时按总速率均匀铺满全部终端。
    for index in range(steady_count):
        device_index = index * args.devices // steady_count
        release_ms = args.start_ms + int(index * args.steady_ms / steady_count)
        add(device_index, release_ms, "steady")

    burst_start = args.start_ms + args.steady_ms
    burst_end = burst_start + args.burst_ms
    if args.burst_ms > 0:
        burst_rate = steady_rate * args.burst_multiplier
        burst_count = max(1, int(round(burst_rate * args.burst_ms / 1000.0)))
        for index in range(burst_count):
            release_ms = burst_start + int(index * args.burst_ms / burst_count)
            # 突发事件均匀铺满全部终端（避免 burst_count < devices 时只覆盖前半部分/单一入口）。
            add(index * args.devices // burst_count, release_ms, "burst")

    # 长稳周期（默认 1 表示仅基础稳态；M3-10 24h 窗口可配置更多周期）。
    cycle_start = burst_end
    for cycle in range(1, args.soak_cycles):
        for index in range(steady_count):
            device_index = index * args.devices // steady_count
            release_ms = cycle_start + int(index * args.steady_ms / steady_count)
            add(device_index, release_ms, f"soak-{cycle}")
        cycle_start += args.steady_ms

    events.sort(key=lambda item: (item["release_ms"], item["event_id"]))
    return events


def phase_metadata(args, events: list[dict]) -> dict:
    rate_override = float(getattr(args, "rate_eps", 0.0) or 0.0)
    if rate_override > 0:
        steady_count = int(round(rate_override * args.steady_ms / 1000.0))
        steady_rate = steady_count / (args.steady_ms / 1000.0)
    else:
        steady_rate = args.devices / (args.steady_ms / 1000.0)
    burst_start = args.start_ms + args.steady_ms
    burst_end = burst_start + args.burst_ms
    return {
        "runId": args.run_id,
        "devices": args.devices,
        "deviceOffset": args.device_offset,
        "syslogDevices": args.syslog_devices,
        "httpPullDevices": args.devices - args.syslog_devices,
        "steadyMs": args.steady_ms,
        "burstMs": args.burst_ms,
        "burstMultiplier": args.burst_multiplier,
        "soakCycles": args.soak_cycles,
        "rateEpsOverride": rate_override if rate_override > 0 else None,
        "steadyRatePerSec": round(steady_rate, 3),
        "burstRatePerSec": round(steady_rate * args.burst_multiplier, 3),
        "totalEvents": len(events),
        "syslogEvents": sum(1 for item in events if item["transport"] == "syslog"),
        "httpEvents": sum(1 for item in events if item["transport"] == "http"),
        "expectedEvents": len(events),
        "burstStartMs": burst_start,
        "burstEndMs": burst_end,
        "timelineEndMs": max((item["release_ms"] for item in events), default=args.start_ms),
        "loadModel": "all M3 devices emit 1 steady event evenly across steadyMs unless rateEps override; burst emits burstMultiplier x steady rate for burstMs; optional soak cycles repeat steady",
    }


def write_schedule_csv(args, events: list[dict]) -> None:
    kdf = derive_kdf(args.tenant, args.region)
    path = Path(args.artifact_dir) / "m3-schedule.csv"
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("w", encoding="utf-8", newline="") as handle:
        writer = csv.writer(handle)
        writer.writerow(["event_id", "device_id_hash", "release_ms", "phase", "transport"])
        for item in events:
            mac = synthetic_mac(item["device_index"])
            writer.writerow(
                [
                    item["event_id"],
                    device_hash(kdf, args.region, mac),
                    item["release_ms"],
                    item["phase"],
                    item["transport"],
                ]
            )


def write_http_records(args) -> None:
    events = build_schedule(args)
    kdf = derive_kdf(args.tenant, args.region)
    records = []
    for item in events:
        if item["transport"] != "http":
            continue
        index = item["device_index"]
        mac = synthetic_mac(index)
        records.append(
            {
                "event_id": item["event_id"],
                "time": iso_utc(item["release_ms"]),
                "source": "http-pull-e2e",
                "mac": mac,
                "ip": reserved_ip(index),
                "hostname": f"m3-h-{index:05d}",
                "fields": {
                    "device.type": "storage",
                    "device.authorized": False,
                    "event.type": "usb.insert",
                },
                "_release_at_ms": item["release_ms"],
            }
        )
    output = Path(args.output)
    output.parent.mkdir(parents=True, exist_ok=True)
    temp = output.with_suffix(".tmp")
    temp.write_text(json.dumps(records, separators=(",", ":")), encoding="utf-8")
    temp.replace(output)
    write_schedule_csv(args, events)
    metadata = phase_metadata(args, events)
    (Path(args.artifact_dir) / "m3-phases.json").write_text(
        json.dumps(metadata, ensure_ascii=False, indent=2), encoding="utf-8"
    )
    print(
        f"PASS 生成 M3 HTTP Pull 负载 {len(records)} 条，总计划 {metadata['totalEvents']} 条，"
        f"稳态 {metadata['steadyRatePerSec']} EPS，突发 {metadata['burstRatePerSec']} EPS，输出 {output}"
    )


def send_syslog(args) -> None:
    events = [item for item in build_schedule(args) if item["transport"] == "syslog"]
    kdf = derive_kdf(args.tenant, args.region)
    send_log = Path(args.artifact_dir) / "syslog-send-times.csv"
    send_log.parent.mkdir(parents=True, exist_ok=True)
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock, send_log.open(
        "w", encoding="utf-8", newline=""
    ) as handle:
        writer = csv.writer(handle)
        writer.writerow(["event_id", "device_id_hash", "scheduled_ms", "sent_ms", "phase"])
        for item in events:
            wait = (item["release_ms"] - time.time() * 1000) / 1000
            if wait > 0:
                time.sleep(wait)
            index = item["device_index"]
            mac = synthetic_mac(index)
            timestamp = datetime.now(tz=timezone.utc).isoformat().replace("+00:00", "Z")
            payload = (
                f'<134>1 {timestamp} m3-sys-{index:05d} usb 1 EV{index:05d} '
                f'[tcgp@32473 event_id="{item["event_id"]}" mac="{mac}" ip="{reserved_ip(index)}" '
                f'hostname="m3-s-{index:05d}" device.type="storage" '
                f'device.authorized="false" event.type="usb.insert"] unauthorized USB insert'
            ).encode("utf-8")
            sock.sendto(payload, ("127.0.0.1", args.port))
            writer.writerow(
                [
                    item["event_id"],
                    device_hash(kdf, args.region, mac),
                    item["release_ms"],
                    int(time.time() * 1000),
                    item["phase"],
                ]
            )
    print(f"PASS 发送 M3 Syslog 负载 {len(events)} 条，端口 {args.port}")


def main() -> int:
    parser = argparse.ArgumentParser()
    subparsers = parser.add_subparsers(dest="command", required=True)

    common = argparse.ArgumentParser(add_help=False)
    common.add_argument("--run-id", required=True)
    common.add_argument("--tenant", required=True)
    common.add_argument("--region", required=True)
    common.add_argument("--devices", type=int, required=True)
    common.add_argument("--syslog-devices", type=int, required=True)
    common.add_argument("--steady-ms", type=int, required=True)
    common.add_argument(
        "--rate-eps",
        type=float,
        default=0.0,
        help="可选：稳态总事件速率（EPS）；默认每终端 1 条事件均匀分布，指定时须覆盖全部终端",
    )
    common.add_argument("--burst-ms", type=int, default=0)
    common.add_argument("--burst-multiplier", type=int, default=3)
    common.add_argument("--soak-cycles", type=int, default=1)
    common.add_argument("--start-ms", type=int, required=True)
    common.add_argument("--device-offset", type=int, default=0)
    common.add_argument("--artifact-dir", required=True)

    http_parser = subparsers.add_parser("write-http", parents=[common])
    http_parser.add_argument("--output", required=True)
    http_parser.set_defaults(func=write_http_records)

    syslog_parser = subparsers.add_parser("send-syslog", parents=[common])
    syslog_parser.add_argument("--port", type=int, required=True)
    syslog_parser.set_defaults(func=send_syslog)

    args = parser.parse_args()
    args.func(args)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
