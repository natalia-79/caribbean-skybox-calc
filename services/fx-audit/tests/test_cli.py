"""CLI tests for fx-audit."""

from __future__ import annotations

import io
import json
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path

from fx_audit.cli import main

SAMPLE = Path(__file__).resolve().parent / "testdata" / "shipments.csv"


def run(argv):
    out = io.StringIO()
    err = io.StringIO()
    with redirect_stdout(out), redirect_stderr(err):
        code = main(argv)
    return code, out.getvalue(), err.getvalue()


class CliTests(unittest.TestCase):
    def test_snapshot(self):
        code, out, _ = run(["snapshot"])
        self.assertEqual(code, 0)
        self.assertEqual(json.loads(out)["selling_rate"], 6.7716)

    def test_band(self):
        code, out, _ = run(["band", "6.70"])
        self.assertEqual(code, 0)
        self.assertEqual(json.loads(out)["band"], "below_buying")

    def test_categories(self):
        code, out, _ = run(["categories"])
        self.assertEqual(code, 0)
        self.assertEqual(len(json.loads(out)["categories"]), 14)

    def test_audit_csv_and_review_exit(self):
        code, out, _ = run(["audit", str(SAMPLE), "--batch-ref", "CLI-1"])
        self.assertEqual(code, 1)
        result = json.loads(out)
        self.assertEqual(result["batch_ref"], "CLI-1")
        self.assertGreaterEqual(result["summary"]["review"], 1)

        code, out, _ = run(["audit", str(SAMPLE), "--format", "csv"])
        self.assertEqual(code, 1)
        self.assertIn("shipment_ref", out.splitlines()[0])

    def test_c82(self):
        code, out, _ = run(["c82", str(SAMPLE), "--format", "csv"])
        self.assertEqual(code, 1)
        self.assertIn("TOTAL", out)

    def test_missing_file(self):
        code, _, err = run(["audit", "/no/such/manifest.csv"])
        self.assertEqual(code, 2)
        self.assertIn("error:", err)


if __name__ == "__main__":
    unittest.main()
