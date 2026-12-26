"""HTTP integration tests for the FX audit API."""

from __future__ import annotations

import json
import threading
import unittest
import urllib.error
import urllib.request
from http.server import ThreadingHTTPServer
from pathlib import Path

from fx_audit.http_api import Handler

SAMPLE = Path(__file__).resolve().parent / "testdata" / "shipments.csv"


class HttpTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.httpd = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        cls.thread = threading.Thread(target=cls.httpd.serve_forever, daemon=True)
        cls.thread.start()
        cls.base = f"http://127.0.0.1:{cls.httpd.server_address[1]}"

    @classmethod
    def tearDownClass(cls):
        cls.httpd.shutdown()
        cls.httpd.server_close()
        cls.thread.join(timeout=5)

    def request(self, method, path, body=None, headers=None):
        data = None if body is None else (body if isinstance(body, bytes) else body.encode("utf-8"))
        req = urllib.request.Request(self.base + path, data=data, method=method, headers=headers or {})
        try:
            with urllib.request.urlopen(req, timeout=5) as response:
                return response.status, response.headers.get("Content-Type", ""), response.read().decode("utf-8")
        except urllib.error.HTTPError as exc:
            return exc.code, exc.headers.get("Content-Type", ""), exc.read().decode("utf-8")

    def test_health_ready_metrics(self):
        status, _, body = self.request("GET", "/healthz")
        self.assertEqual(status, 200)
        self.assertEqual(json.loads(body)["status"], "ok")
        status, _, body = self.request("GET", "/readyz")
        self.assertEqual(status, 200)
        self.assertEqual(json.loads(body)["categories"], 14)
        status, ctype, body = self.request("GET", "/metrics")
        self.assertEqual(status, 200)
        self.assertIn("fx_audit_up 1", body)
        self.assertIn("text/plain", ctype)

    def test_snapshot_and_band(self):
        status, _, body = self.request("GET", "/api/v1/fx/snapshot")
        self.assertEqual(status, 200)
        snap = json.loads(body)
        self.assertEqual(snap["selling_rate"], 6.7716)
        status, _, body = self.request("GET", "/api/v1/fx/bands?fx_rate=6.80")
        self.assertEqual(status, 200)
        self.assertEqual(json.loads(body)["band"], "commercial")
        status, _, body = self.request("GET", "/api/v1/fx/bands?fx_rate=nope")
        self.assertEqual(status, 400)

    def test_categories(self):
        status, _, body = self.request("GET", "/api/v1/categories")
        self.assertEqual(status, 200)
        self.assertEqual(len(json.loads(body)["categories"]), 14)

    def test_audit_json_and_csv(self):
        payload = json.dumps({
            "batch_ref": "HTTP-1",
            "shipments": [{
                "shipment_ref": "SBX-1001",
                "category": "Clothing / apparel",
                "item_value_usd": 80,
                "freight_usd": 20,
            }],
        })
        status, _, body = self.request("POST", "/api/v1/audit", payload, {"Content-Type": "application/json"})
        self.assertEqual(status, 200)
        result = json.loads(body)
        self.assertEqual(result["lines"][0]["total_tax_ttd"], 290.33)

        csv_body = SAMPLE.read_text(encoding="utf-8")
        status, _, body = self.request("POST", "/api/v1/audit/csv", csv_body, {"Content-Type": "text/csv"})
        self.assertEqual(status, 200)
        self.assertEqual(json.loads(body)["summary"]["lines"], 4)

        status, ctype, body = self.request("POST", "/api/v1/audit/csv?format=csv", csv_body, {"Content-Type": "text/csv"})
        self.assertEqual(status, 200)
        self.assertIn("text/csv", ctype)
        self.assertIn("SBX-1001", body)

    def test_c82(self):
        csv_body = SAMPLE.read_text(encoding="utf-8")
        status, _, body = self.request("POST", "/api/v1/declarations/c82", csv_body, {"Content-Type": "text/csv"})
        self.assertEqual(status, 200)
        summary = json.loads(body)
        self.assertEqual(summary["document"], "C82")
        self.assertNotIn("audit", summary)
        status, ctype, body = self.request(
            "POST", "/api/v1/declarations/c82/csv?format=csv", csv_body, {"Content-Type": "text/csv"}
        )
        self.assertEqual(status, 200)
        self.assertIn("TOTAL", body)

    def test_errors(self):
        status, _, body = self.request("POST", "/api/v1/audit", "{", {"Content-Type": "application/json"})
        self.assertEqual(status, 400)
        self.assertIn("error", json.loads(body))
        status, _, body = self.request("GET", "/missing")
        self.assertEqual(status, 404)
        status, _, _ = self.request("OPTIONS", "/api/v1/audit")
        self.assertEqual(status, 204)


if __name__ == "__main__":
    unittest.main()
