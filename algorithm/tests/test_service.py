import json
from http.client import HTTPConnection
from http.server import ThreadingHTTPServer
from threading import Thread

import pytest

from tcgp_algorithm import service


@pytest.fixture
def server_port():
    server = ThreadingHTTPServer(("127.0.0.1", 0), service._Handler)
    thread = Thread(target=server.serve_forever, name="algorithm-test-server")
    thread.start()
    try:
        yield server.server_port
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=2)
        assert not thread.is_alive()


def get(port, path):
    connection = HTTPConnection("127.0.0.1", port, timeout=2)
    try:
        connection.request("GET", path)
        response = connection.getresponse()
        return response.status, response.headers, response.read()
    finally:
        connection.close()


def test_health_endpoint_returns_json_and_response_headers(server_port):
    status, headers, body = get(server_port, "/api/v1/health")

    assert status == 200
    assert json.loads(body) == {"status": "UP", "service": "algorithm"}
    assert headers["Content-Type"] == "application/json"
    assert headers["Content-Length"] == str(len(body))


def test_unknown_path_returns_404(server_port):
    status, _, _ = get(server_port, "/api/v1/unknown")

    assert status == 404


def test_configure_from_env_loads_behavior_registry(tmp_path, monkeypatch):
    original = (
        service._Handler.registry,
        service._Handler.model_name,
        service._Handler.verify_key,
        service._Handler.timeout_ms,
    )
    monkeypatch.setenv("BEHAVIOR_REGISTRY_DIR", str(tmp_path / "registry"))
    monkeypatch.setenv("BEHAVIOR_MODEL_NAME", "behavior-baseline")
    monkeypatch.setenv("BEHAVIOR_SIGNING_KEY", "k" * 32)
    monkeypatch.setenv("BEHAVIOR_TIMEOUT_MS", "100")
    try:
        service.configure_from_env()
        assert service._Handler.registry is not None
        assert service._Handler.model_name == "behavior-baseline"
        assert service._Handler.verify_key == "k" * 32
        assert service._Handler.timeout_ms == 100.0
    finally:
        (
            service._Handler.registry,
            service._Handler.model_name,
            service._Handler.verify_key,
            service._Handler.timeout_ms,
        ) = original
        service._Handler._model_cache.clear()


@pytest.mark.parametrize(("port", "expected"), [(None, 8082), ("18082", 18082)])
def test_main_uses_port_environment(monkeypatch, port, expected):
    calls = []

    class FakeServer:
        def __init__(self, address, handler):
            calls.append((address, handler))

        def serve_forever(self):
            calls.append("serve_forever")

    if port is None:
        monkeypatch.delenv("PORT", raising=False)
    else:
        monkeypatch.setenv("PORT", port)
    monkeypatch.setattr(service, "ThreadingHTTPServer", FakeServer)

    service.main()

    assert calls == [(("0.0.0.0", expected), service._Handler), "serve_forever"]
