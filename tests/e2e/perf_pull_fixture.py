#!/usr/bin/env python3
"""性能基线 HTTP Pull fixture：按 _release_at_ms 到期释放记录，每条仅交付一次。"""
import json
import os
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

RECORDS_PATH = Path(os.environ.get("RECORDS_PATH", "/artifacts/http-records.json"))
SERVED = set()
LOCK = threading.Lock()


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/health":
            return self.respond(200, {"status": "UP"})
        if self.path != "/records":
            return self.respond(404, {"error": "not found"})
        try:
            raw = json.loads(RECORDS_PATH.read_text(encoding="utf-8"))
        except (OSError, json.JSONDecodeError):
            return self.respond(503, {"error": "records unavailable"})
        now_ms = int(time.time() * 1000)
        due = []
        with LOCK:
            for record in raw:
                event_id = record.get("event_id")
                release_at = int(record.get("_release_at_ms", 0) or 0)
                if not event_id or event_id in SERVED or release_at > now_ms:
                    continue
                SERVED.add(event_id)
                due.append({key: value for key, value in record.items() if key != "_release_at_ms"})
        return self.respond(200, {"records": due})

    def respond(self, status, body):
        payload = json.dumps(body, separators=(",", ":")).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def log_message(self, *_args):
        return


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 9000), Handler).serve_forever()
