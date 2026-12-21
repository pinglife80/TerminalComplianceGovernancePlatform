#!/usr/bin/env python3
import json
import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

RECORDS_PATH = Path(os.environ.get("RECORDS_PATH", "/artifacts/http-records.json"))


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/health":
            return self.respond(200, {"status": "UP"})
        if self.path != "/records":
            return self.respond(404, {"error": "not found"})
        try:
            records = json.loads(RECORDS_PATH.read_text(encoding="utf-8"))
        except (OSError, json.JSONDecodeError):
            return self.respond(503, {"error": "records unavailable"})
        return self.respond(200, {"records": records})

    def respond(self, status, body):
        payload = json.dumps(body, separators=(",", ":")).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def log_message(self, *_args):
        return


ThreadingHTTPServer(("0.0.0.0", 9000), Handler).serve_forever()
