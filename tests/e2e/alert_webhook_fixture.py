"""本地告警 Webhook 接收器：校验 HMAC 签名、记录请求并按告警类型注入失败。"""

from __future__ import annotations

import hashlib
import hmac
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import os
from pathlib import Path
import time

SECRET = os.environ.get("WEBHOOK_SECRET", "").encode("utf-8")
ARTIFACT_DIR = Path(os.environ.get("ARTIFACT_DIR", "/artifacts"))
ARTIFACT_DIR.mkdir(parents=True, exist_ok=True)
LOG_FILE = ARTIFACT_DIR / "webhook-requests.jsonl"


def verify_signature(timestamp: str, signature: str, body: bytes) -> bool:
    if not SECRET or not timestamp or not signature:
        return False
    try:
        if abs(time.time() - int(timestamp)) > 300:
            return False
    except ValueError:
        return False
    mac = hmac.new(SECRET, timestamp.encode("utf-8") + b"." + body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(signature, "sha256=" + mac)


class Handler(BaseHTTPRequestHandler):
    def log_message(self, format: str, *args: object) -> None:  # noqa: A002
        return

    def do_POST(self) -> None:  # noqa: N802
        length = int(self.headers.get("Content-Length", "0"))
        body = self.rfile.read(length)
        timestamp = self.headers.get("X-TCGP-Timestamp", "")
        signature = self.headers.get("X-TCGP-Signature", "")
        valid = verify_signature(timestamp, signature, body)
        try:
            payload = json.loads(body.decode("utf-8"))
        except Exception:
            payload = {"raw": body.decode("utf-8", "replace")}
        kind = str(payload.get("kind", ""))
        # 处置失败通知模拟外部通道持续失败（3 次重试后应降级到日志渠道并产生失败告警）。
        status = 500 if kind == "EXECUTION_FAILED" else 200
        if not valid:
            status = 401
        record = {
            "received_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
            "path": self.path,
            "idempotency_key": self.headers.get("Idempotency-Key", ""),
            "timestamp": timestamp,
            "signature": signature,
            "signature_valid": valid,
            "kind": kind,
            "alert_id": payload.get("alert_id"),
            "event_type": payload.get("event_type"),
            "response_status": status,
            "payload": payload,
        }
        with LOG_FILE.open("a", encoding="utf-8") as handle:
            handle.write(json.dumps(record, ensure_ascii=False) + "\n")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        response = b'{"status":"failed"}' if status == 500 else b'{"status":"ok"}'
        if status == 401:
            response = b'{"status":"invalid-signature"}'
        self.send_header("Content-Length", str(len(response)))
        self.end_headers()
        self.wfile.write(response)


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 9090), Handler).serve_forever()
