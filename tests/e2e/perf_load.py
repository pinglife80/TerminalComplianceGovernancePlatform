#!/usr/bin/env python3
"""2,000 终端真实主链性能基线负载生成器（Syslog UDP + HTTP Pull）。

与 mainline-journey.sh 使用相同的身份派生算法与合成 MAC/文档保留 IP，
输出仅包含合成设备标识与计划时间，不写入任何真实终端信息。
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


def derive_kdf(tenant: str, region: str) -> bytes:
    return hmac.new(
        HMAC_KEY, b"tcgp/identity/kdf/v1\0" + tenant.encode() + b"\0" + region.encode(), hashlib.sha256
    ).digest()


def device_hash(kdf: bytes, region: str, mac: str) -> str:
    message = b"tcgp/identity/index/v1\0" + region.encode() + b"\0mac\0" + mac.encode()
    return hmac.new(kdf, message, hashlib.sha256).hexdigest()


def synthetic_mac(index: int) -> str:
    raw = bytes([0x02]) + index.to_bytes(5, "big")
    return ":".join(f"{byte:02x}" for byte in raw)


def reserved_ip(index: int) -> str:
    return f"192.0.2.{(index % 250) + 1}"


def write_http_records(args) -> None:
    kdf = derive_kdf(args.tenant, args.region)
    records = []
    for index in range(args.devices):
        event_id = f"perf-h-{args.run_id}-{index}"
        mac = synthetic_mac(args.syslog_devices + index)
        release_at = args.start_ms + (index * args.window_ms) // max(args.devices, 1)
        records.append(
            {
                "event_id": event_id,
                "time": iso_utc(release_at),
                "source": "http-pull-e2e",
                "mac": mac,
                "ip": reserved_ip(args.syslog_devices + index),
                "hostname": f"perf-h-{index:04d}",
                "fields": {
                    "device.type": "storage",
                    "device.authorized": False,
                    "event.type": "usb.insert",
                },
                "_release_at_ms": release_at,
            }
        )
    output = Path(args.output)
    output.parent.mkdir(parents=True, exist_ok=True)
    temp = output.with_suffix(".tmp")
    temp.write_text(json.dumps(records, separators=(",", ":")), encoding="utf-8")
    temp.replace(output)
    with (Path(args.artifact_dir) / "http-inventory.csv").open("w", encoding="utf-8", newline="") as handle:
        writer = csv.writer(handle)
        writer.writerow(["event_id", "device_id_hash", "release_at_ms"])
        for index, record in enumerate(records):
            writer.writerow(
                [
                    record["event_id"],
                    device_hash(kdf, args.region, record["mac"]),
                    args.start_ms + (index * args.window_ms) // max(args.devices, 1),
                ]
            )
    print(f"PASS 生成 HTTP Pull 负载 {len(records)} 条，窗口 {args.window_ms} ms，输出 {output}")


def send_syslog(args) -> None:
    kdf = derive_kdf(args.tenant, args.region)
    interval = args.window_ms / max(args.devices, 1)
    send_log = Path(args.artifact_dir) / "syslog-send-times.csv"
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock, send_log.open(
        "w", encoding="utf-8", newline=""
    ) as handle:
        writer = csv.writer(handle)
        writer.writerow(["event_id", "device_id_hash", "scheduled_ms", "sent_ms"])
        for index in range(args.devices):
            scheduled = args.start_ms + int(index * interval)
            wait = (scheduled - time.time() * 1000) / 1000
            if wait > 0:
                time.sleep(wait)
            event_id = f"perf-s-{args.run_id}-{index}"
            mac = synthetic_mac(index)
            timestamp = datetime.now(tz=timezone.utc).isoformat().replace("+00:00", "Z")
            payload = (
                f'<134>1 {timestamp} perf-sys-{index:04d} usb 1 EV{index:04d} '
                f'[tcgp@32473 event_id="{event_id}" mac="{mac}" ip="{reserved_ip(index)}" '
                f'hostname="perf-s-{index:04d}" device.type="storage" '
                f'device.authorized="false" event.type="usb.insert"] unauthorized USB insert'
            ).encode("utf-8")
            sock.sendto(payload, ("127.0.0.1", args.port))
            writer.writerow([event_id, device_hash(kdf, args.region, mac), scheduled, int(time.time() * 1000)])
    print(f"PASS 发送 Syslog 负载 {args.devices} 条，窗口 {args.window_ms} ms，端口 {args.port}")


def main() -> int:
    parser = argparse.ArgumentParser()
    subparsers = parser.add_subparsers(dest="command", required=True)

    common = argparse.ArgumentParser(add_help=False)
    common.add_argument("--run-id", required=True)
    common.add_argument("--tenant", required=True)
    common.add_argument("--region", required=True)
    common.add_argument("--devices", type=int, required=True)
    common.add_argument("--syslog-devices", type=int, required=True)
    common.add_argument("--window-ms", type=int, required=True)
    common.add_argument("--start-ms", type=int, required=True)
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
