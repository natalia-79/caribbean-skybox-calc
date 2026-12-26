"""HTTP API for FX snapshots, batch landed-cost audits and C82 summaries."""

from __future__ import annotations

import json
import os
import signal
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any
from urllib.parse import parse_qs, urlparse

from . import __version__
from .audit import AuditError, audit_batch, audit_csv, audit_to_csv, parse_csv
from .categories import category_payload
from .declaration import declaration_summary, declaration_to_csv
from .fx import describe_rate, snapshot
from .money import MoneyError

MAX_BODY = 1_048_576
STARTED = time.time()

_metrics_lock = threading.Lock()
_metrics = {
    "requests_total": 0,
    "errors_total": 0,
    "audits_total": 0,
    "declarations_total": 0,
}


def _inc(name: str, amount: int = 1) -> None:
    with _metrics_lock:
        _metrics[name] = _metrics.get(name, 0) + amount


def metrics_text() -> str:
    with _metrics_lock:
        values = dict(_metrics)
    lines = [
        "# HELP fx_audit_up Whether the FX audit service is running.",
        "# TYPE fx_audit_up gauge",
        "fx_audit_up 1",
        "# HELP fx_audit_requests_total HTTP requests handled.",
        "# TYPE fx_audit_requests_total counter",
        f"fx_audit_requests_total {values['requests_total']}",
        "# HELP fx_audit_errors_total HTTP requests that returned an error.",
        "# TYPE fx_audit_errors_total counter",
        f"fx_audit_errors_total {values['errors_total']}",
        "# HELP fx_audit_audits_total Batch audits completed.",
        "# TYPE fx_audit_audits_total counter",
        f"fx_audit_audits_total {values['audits_total']}",
        "# HELP fx_audit_declarations_total C82 declaration summaries completed.",
        "# TYPE fx_audit_declarations_total counter",
        f"fx_audit_declarations_total {values['declarations_total']}",
        "# HELP fx_audit_uptime_seconds Seconds since the process started.",
        "# TYPE fx_audit_uptime_seconds gauge",
        f"fx_audit_uptime_seconds {time.time() - STARTED:.3f}",
    ]
    return "\n".join(lines) + "\n"


def allowed_origins() -> list[str]:
    raw = os.environ.get("CORS_ALLOWED_ORIGINS", "*")
    return [part.strip() for part in raw.split(",") if part.strip()]


class Handler(BaseHTTPRequestHandler):
    server_version = "LandedTT-FX-Audit/" + __version__
    protocol_version = "HTTP/1.1"

    def log_message(self, fmt: str, *args: Any) -> None:
        if os.environ.get("FX_AUDIT_ACCESS_LOG", "1") == "0":
            return
        super().log_message(fmt, *args)

    def _cors(self) -> None:
        origins = allowed_origins()
        origin = self.headers.get("Origin")
        if "*" in origins:
            self.send_header("Access-Control-Allow-Origin", "*")
        elif origin and origin in origins:
            self.send_header("Access-Control-Allow-Origin", origin)
            self.send_header("Vary", "Origin")
        self.send_header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
        self.send_header("Access-Control-Allow-Headers", "Content-Type")

    def _send(self, status: int, body: bytes, content_type: str) -> None:
        self.send_response(status)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        self._cors()
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(body)

    def _json(self, status: int, payload: object) -> None:
        if status >= 400:
            _inc("errors_total")
        body = json.dumps(payload, indent=2).encode("utf-8") + b"\n"
        self._send(status, body, "application/json; charset=utf-8")

    def _text(self, status: int, text: str, content_type: str) -> None:
        if status >= 400:
            _inc("errors_total")
        self._send(status, text.encode("utf-8"), content_type)

    def _read_body(self) -> bytes:
        length_header = self.headers.get("Content-Length")
        if length_header is None:
            raise AuditError("Content-Length is required")
        try:
            length = int(length_header)
        except ValueError as exc:
            raise AuditError("Content-Length must be an integer") from exc
        if length < 0:
            raise AuditError("Content-Length must be an integer")
        if length > MAX_BODY:
            raise AuditError("request body exceeds 1 MiB")
        return self.rfile.read(length)

    def do_OPTIONS(self) -> None:  # noqa: N802
        _inc("requests_total")
        self.send_response(204)
        self.send_header("Content-Length", "0")
        self._cors()
        self.end_headers()

    def do_HEAD(self) -> None:  # noqa: N802
        self.do_GET()

    def do_GET(self) -> None:  # noqa: N802
        _inc("requests_total")
        parsed = urlparse(self.path)
        path = parsed.path.rstrip("/") or "/"
        query = parse_qs(parsed.query)
        try:
            if path == "/healthz":
                self._json(200, {"status": "ok", "service": "fx-audit", "version": __version__})
                return
            if path == "/readyz":
                self._json(200, {"status": "ready", "service": "fx-audit", "categories": len(category_payload())})
                return
            if path == "/metrics":
                self._text(200, metrics_text(), "text/plain; version=0.0.4; charset=utf-8")
                return
            if path == "/api/v1/fx/snapshot":
                self._json(200, snapshot())
                return
            if path == "/api/v1/fx/bands":
                rate = query.get("fx_rate", query.get("rate", [None]))[0]
                if rate is None:
                    self._json(200, {"bands": snapshot()["bands"], "snapshot": snapshot()})
                    return
                self._json(200, describe_rate(rate))
                return
            if path == "/api/v1/categories":
                self._json(200, {"categories": category_payload()})
                return
            self._json(404, {"error": "not found"})
        except (AuditError, MoneyError) as exc:
            self._json(400, {"error": str(exc)})
        except Exception:
            self._json(500, {"error": "internal error"})

    def do_POST(self) -> None:  # noqa: N802
        _inc("requests_total")
        parsed = urlparse(self.path)
        path = parsed.path.rstrip("/") or "/"
        query = parse_qs(parsed.query)
        try:
            body = self._read_body()
            if path == "/api/v1/audit":
                result = audit_batch(self._json_payload(body))
                _inc("audits_total")
                if self._wants_csv(query):
                    self._text(200, audit_to_csv(result), "text/csv; charset=utf-8")
                else:
                    self._json(200, result)
                return
            if path == "/api/v1/audit/csv":
                options = self._query_options(query)
                result = audit_csv(body.decode("utf-8-sig"), options)
                _inc("audits_total")
                if self._wants_csv(query):
                    self._text(200, audit_to_csv(result), "text/csv; charset=utf-8")
                else:
                    self._json(200, result)
                return
            if path in ("/api/v1/declarations/c82", "/api/v1/declarations/c82/csv"):
                if path.endswith("/csv") or self._looks_like_csv(body):
                    payload = parse_csv(body.decode("utf-8-sig"))
                    payload.update(self._query_options(query))
                else:
                    payload = self._json_payload(body)
                summary = declaration_summary(payload)
                _inc("declarations_total")
                public = {k: v for k, v in summary.items() if k != "audit"}
                if self._wants_csv(query) or path.endswith("/csv"):
                    self._text(200, declaration_to_csv(summary), "text/csv; charset=utf-8")
                else:
                    self._json(200, public)
                return
            self._json(404, {"error": "not found"})
        except UnicodeDecodeError:
            self._json(400, {"error": "request body must be UTF-8"})
        except (AuditError, MoneyError) as exc:
            self._json(400, {"error": str(exc)})
        except Exception:
            self._json(500, {"error": "internal error"})

    def _json_payload(self, body: bytes) -> object:
        if not body.strip():
            raise AuditError("request body is required")
        try:
            return json.loads(body.decode("utf-8"))
        except UnicodeDecodeError as exc:
            raise AuditError("request body must be UTF-8") from exc
        except json.JSONDecodeError as exc:
            raise AuditError(f"invalid JSON: {exc.msg}") from exc

    def _looks_like_csv(self, body: bytes) -> bool:
        content_type = (self.headers.get("Content-Type") or "").split(";")[0].strip().lower()
        if content_type in ("text/csv", "application/csv"):
            return True
        stripped = body.lstrip()
        return bool(stripped) and stripped[:1] not in (b"{", b"[")

    def _wants_csv(self, query: dict[str, list[str]]) -> bool:
        fmt = (query.get("format", [""])[0] or "").lower()
        accept = (self.headers.get("Accept") or "").lower()
        return fmt == "csv" or accept.startswith("text/csv")

    def _query_options(self, query: dict[str, list[str]]) -> dict[str, Any]:
        options: dict[str, Any] = {}
        if "assessment_fx_rate" in query:
            options["assessment_fx_rate"] = query["assessment_fx_rate"][0]
        if "fx" in query and "assessment_fx_rate" not in options:
            options["assessment_fx_rate"] = query["fx"][0]
        if "tolerance_ttd" in query:
            options["tolerance_ttd"] = query["tolerance_ttd"][0]
        if "batch_ref" in query:
            options["batch_ref"] = query["batch_ref"][0]
        return options


def listen_address() -> tuple[str, int]:
    full = os.environ.get("FX_AUDIT_ADDR")
    if full:
        host, _, port_text = full.rpartition(":")
        if not port_text.isdigit():
            raise SystemExit("FX_AUDIT_ADDR must be host:port")
        return host or "0.0.0.0", int(port_text)
    port_text = os.environ.get("PORT", "8083")
    if not port_text.isdigit():
        raise SystemExit("PORT must be an integer")
    return "0.0.0.0", int(port_text)


def serve() -> None:
    host, port = listen_address()
    httpd = ThreadingHTTPServer((host, port), Handler)
    httpd.daemon_threads = True

    def stop(signum: int, frame: object) -> None:
        threading.Thread(target=httpd.shutdown, daemon=True).start()

    signal.signal(signal.SIGINT, stop)
    signal.signal(signal.SIGTERM, stop)
    print(json.dumps({"msg": "fx-audit listening", "addr": f"{host}:{port}", "version": __version__}), flush=True)
    try:
        httpd.serve_forever()
    finally:
        httpd.server_close()


def healthcheck(url: str | None = None) -> int:
    import urllib.request

    target = url or f"http://127.0.0.1:{listen_address()[1]}/healthz"
    try:
        with urllib.request.urlopen(target, timeout=2) as response:
            return 0 if response.status == 200 else 1
    except Exception:
        return 1
