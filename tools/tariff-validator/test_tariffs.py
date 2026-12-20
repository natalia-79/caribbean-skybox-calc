"""Tests for the LandedTT tariff validator."""

from __future__ import annotations

import copy
import io
import json
import sys
import unittest
from contextlib import redirect_stdout
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import validate_tariffs as vt  # noqa: E402

DATASET_PATH = vt.DEFAULT_DATASET


def load() -> dict:
    return json.loads(DATASET_PATH.read_text(encoding="utf-8"))


def courier(data: dict, cid: str) -> dict:
    return next(c for c in data["couriers"] if c["id"] == cid)


class DatasetValidationTests(unittest.TestCase):
    def test_verified_dataset_has_no_errors(self) -> None:
        report = vt.validate_dataset(load())
        self.assertEqual(report.errors, [], [f.message for f in report.errors])
        self.assertEqual(report.couriers_checked, 13)

    def test_ezone_is_reported_as_unranked_warning(self) -> None:
        report = vt.validate_dataset(load())
        self.assertTrue(any(f.courier == "ezone" and f.level == "warning" for f in report.warnings))

    def test_missing_top_level_key_is_an_error(self) -> None:
        data = load()
        del data["fx_rate"]
        report = vt.validate_dataset(data)
        self.assertTrue(any("fx_rate" in f.message for f in report.errors))

    def test_duplicate_courier_id_is_an_error(self) -> None:
        data = load()
        data["couriers"].append(copy.deepcopy(data["couriers"][0]))
        report = vt.validate_dataset(data)
        self.assertTrue(any(f.message == "duplicate courier id" for f in report.errors))

    def test_negative_rate_is_an_error(self) -> None:
        data = load()
        courier(data, "swiftbox")["rate_structure"]["rate_usd_per_lb"] = -2.49
        report = vt.validate_dataset(data)
        self.assertTrue(any(f.courier == "swiftbox" and "positive" in f.message for f in report.errors))

    def test_unknown_rate_type_is_an_error(self) -> None:
        data = load()
        courier(data, "jetpak")["rate_structure"]["type"] = "mystery"
        report = vt.validate_dataset(data)
        self.assertTrue(any("unknown rate_structure.type" in f.message for f in report.errors))

    def test_decreasing_table_total_is_a_warning(self) -> None:
        data = load()
        courier(data, "web_source")["rate_structure"]["table_usd_total"]["5"] = 1.0
        report = vt.validate_dataset(data)
        self.assertTrue(any(f.courier == "web_source" and "decreases" in f.message for f in report.warnings))

    def test_published_example_mismatch_is_an_error(self) -> None:
        data = load()
        courier(data, "jetpak")["rate_structure"]["examples_usd"]["3lb"] = 99
        report = vt.validate_dataset(data)
        self.assertTrue(any(f.courier == "jetpak" and "published example" in f.message for f in report.errors))

    def test_invalid_category_rate_is_an_error(self) -> None:
        data = load()
        data["categories"][0]["duty_pct"] = 140
        report = vt.validate_dataset(data)
        self.assertTrue(any("duty_pct" in f.message for f in report.errors))

    def test_trinebox_ttd_minimum_is_accepted(self) -> None:
        report = vt.validate_dataset(load())
        self.assertFalse(any(f.courier == "trinebox" for f in report.errors))


class FreightBenchmarkTests(unittest.TestCase):
    def test_jetpak_published_examples(self) -> None:
        jetpak = courier(load(), "jetpak")
        for weight, expected in ((1, 5), (3, 12.9), (5, 21.5), (10, 37)):
            self.assertAlmostEqual(vt.freight_usd(jetpak, weight), expected, places=2)

    def test_half_pound_tables(self) -> None:
        data = load()
        self.assertAlmostEqual(vt.freight_usd(courier(data, "aeropost"), 0.5), 5.65, places=2)
        self.assertAlmostEqual(vt.freight_usd(courier(data, "web_source"), 0.4), 4.49, places=2)
        self.assertAlmostEqual(vt.freight_usd(courier(data, "csf"), 0.5), 4.68, places=2)

    def test_unranked_and_out_of_range(self) -> None:
        data = load()
        self.assertIsNone(vt.freight_usd(courier(data, "ezone"), 3))
        self.assertIsNone(vt.freight_usd(courier(data, "dexpress"), 120))
        self.assertIsNone(vt.freight_usd(courier(data, "trinebox"), 1))

    def test_benchmark_shape(self) -> None:
        result = vt.benchmark(load())
        self.assertEqual(len(result["rows"]), len(vt.BENCHMARK_WEIGHTS))
        self.assertNotIn("ezone", result["cheapest_count"])
        for row in result["rows"]:
            self.assertIn(row["cheapest"], result["cheapest_count"])
            self.assertGreaterEqual(row["spread_usd"], 0)
        self.assertEqual(sum(result["cheapest_count"].values()), len(vt.BENCHMARK_WEIGHTS))

    def test_benchmark_matches_browser_engine(self) -> None:
        """Cross-check Python freight against freight lines from the browser engine."""
        fixture = Path(__file__).resolve().parent / "testdata" / "freight_golden.json"
        data = load()
        rows = json.loads(fixture.read_text(encoding="utf-8"))
        self.assertGreater(len(rows), 1000)
        for row in rows:
            computed = vt.freight_usd(courier(data, row["courier"]), row["weight_lb"])
            self.assertIsNotNone(computed, f"{row['courier']} at {row['weight_lb']} lb")
            self.assertAlmostEqual(computed, row["freight_usd"], places=2, msg=f"{row['courier']} at {row['weight_lb']} lb")

class CommandLineTests(unittest.TestCase):
    def test_cli_ok(self) -> None:
        out = io.StringIO()
        with redirect_stdout(out):
            code = vt.main([str(DATASET_PATH)])
        self.assertEqual(code, 0)
        self.assertIn("OK:", out.getvalue())

    def test_cli_json_benchmark(self) -> None:
        out = io.StringIO()
        with redirect_stdout(out):
            code = vt.main([str(DATASET_PATH), "--json", "--benchmark"])
        payload = json.loads(out.getvalue())
        self.assertEqual(code, 0)
        self.assertTrue(payload["ok"])
        self.assertIn("benchmark", payload)

    def test_cli_strict_fails_on_warning(self) -> None:
        with redirect_stdout(io.StringIO()):
            self.assertEqual(vt.main([str(DATASET_PATH), "--strict"]), 1)

    def test_cli_missing_file(self) -> None:
        self.assertEqual(vt.main(["/nonexistent/schedule.json"]), 2)


if __name__ == "__main__":
    unittest.main()


class ExerciseCategoryTests(unittest.TestCase):
    def categories(self) -> dict:
        return {c["category"]: c for c in load()["categories"]}

    def test_exercise_and_fitness_equipment_uses_published_other_rate(self) -> None:
        category = self.categories()["Exercise & fitness equipment"]
        self.assertEqual((category["duty_pct"], category["opt_pct"], category["vat_pct"]), (20, 7, 12.5))
        self.assertIn("Treadmill", category["items"])

    def test_waived_exercise_equipment_is_fully_exempt(self) -> None:
        category = self.categories()["Exercise equipment (duty & tax waived)"]
        self.assertEqual((category["duty_pct"], category["opt_pct"], category["vat_pct"]), (0, 0, 0))
        self.assertIn("Dumb bells", category["items"])

    def test_sql_seed_matches_dataset_categories(self) -> None:
        seed = (DATASET_PATH.parents[2] / "db" / "seed.sql").read_text(encoding="utf-8")
        for name, category in self.categories().items():
            row = "('{0}', {1:g}, {2:g}, {3:g},".format(
                name.replace("'", "''"), category["duty_pct"], category["opt_pct"], category["vat_pct"]
            )
            self.assertIn(row, seed, name)

    def test_browser_public_and_go_datasets_are_identical(self) -> None:
        root = DATASET_PATH.parents[2]
        copies = [
            root / "public" / "tt-skybox-data.json",
            root / "services" / "rate-engine" / "internal" / "tariff" / "data" / "tt-skybox-data.json",
        ]
        for copy_path in copies:
            self.assertEqual(copy_path.read_bytes().strip(), DATASET_PATH.read_bytes().strip(), str(copy_path))
