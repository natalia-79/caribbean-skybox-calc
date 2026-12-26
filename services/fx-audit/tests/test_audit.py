"""Unit tests for FX bands, customs arithmetic and batch audits."""

from __future__ import annotations

import json
import unittest
from decimal import Decimal
from pathlib import Path

from fx_audit.audit import AuditError, audit_batch, audit_csv, audit_to_csv, customs_taxes, load_manifest
from fx_audit.categories import CATEGORIES, lookup_category
from fx_audit.declaration import declaration_summary, declaration_to_csv
from fx_audit.fx import BUYING_RATE, SELLING_RATE, classify_rate, snapshot
from fx_audit.money import round2

SAMPLE = Path(__file__).resolve().parent / "testdata" / "shipments.csv"


class MoneyTests(unittest.TestCase):
    def test_half_up(self):
        self.assertEqual(round2(Decimal("1.005")), Decimal("1.01"))
        self.assertEqual(round2(Decimal("2.675")), Decimal("2.68"))


class FxTests(unittest.TestCase):
    def test_snapshot_rates(self):
        snap = snapshot()
        self.assertEqual(snap["buying_rate"], 6.7359)
        self.assertEqual(snap["selling_rate"], 6.7716)
        self.assertEqual(snap["assessment_rate"], 6.7716)
        self.assertEqual(snap["rate_date"], "2026-12-18")
        couriers = {row["courier"]: row["rate"] for row in snap["courier_rates"]}
        self.assertEqual(couriers["Swiftbox"], 6.8)
        self.assertEqual(couriers["Trinebox"], 6.7999)

    def test_bands(self):
        self.assertEqual(classify_rate("6.70").name, "below_buying")
        self.assertEqual(classify_rate(BUYING_RATE).name, "cbtt_spread")
        self.assertEqual(classify_rate("6.7500").name, "cbtt_spread")
        self.assertEqual(classify_rate(SELLING_RATE).name, "cbtt_selling")
        self.assertEqual(classify_rate("6.7800").name, "between_selling_and_commercial")
        self.assertEqual(classify_rate("6.7999").name, "commercial")
        self.assertEqual(classify_rate("6.80").name, "commercial")
        self.assertEqual(classify_rate("6.85").name, "above_commercial")
        self.assertTrue(classify_rate("6.50").review)
        self.assertFalse(classify_rate("6.80").review)


class CustomsTests(unittest.TestCase):
    def test_clothing_formula(self):
        # CIF USD 100 at 6.7716 = 677.16 TTD
        # Duty 20% = 135.43, OPT 7% = 47.40, VAT 12.5% of 859.99 = 107.50
        result = customs_taxes(Decimal("100"), Decimal("6.7716"), Decimal("20"), Decimal("7"), Decimal("12.5"))
        self.assertEqual(result["cif_ttd"], Decimal("677.16"))
        self.assertEqual(result["duty_ttd"], Decimal("135.43"))
        self.assertEqual(result["opt_ttd"], Decimal("47.40"))
        self.assertEqual(result["vat_ttd"], Decimal("107.50"))
        self.assertEqual(result["total_tax_ttd"], Decimal("290.33"))

    def test_categories(self):
        self.assertEqual(len(CATEGORIES), 14)
        books = lookup_category("books")
        self.assertIsNotNone(books)
        self.assertEqual(books.duty_pct, Decimal("0"))
        self.assertEqual(books.opt_pct, Decimal("7"))
        waived = lookup_category("Exercise equipment (duty & tax waived)")
        self.assertEqual(waived.vat_pct, Decimal("0"))
        self.assertIsNone(lookup_category("unknown goods"))


class AuditTests(unittest.TestCase):
    def test_sample_csv(self):
        result = audit_csv(SAMPLE.read_text(encoding="utf-8"), {"batch_ref": "BATCH-DEC26"})
        self.assertEqual(result["batch_ref"], "BATCH-DEC26")
        self.assertEqual(result["summary"]["lines"], 4)
        self.assertEqual(result["assessment_fx_rate"], 6.7716)
        clothing = result["lines"][0]
        self.assertEqual(clothing["shipment_ref"], "SBX-1001")
        self.assertEqual(clothing["cif_usd"], 100.0)
        self.assertEqual(clothing["cif_ttd"], 677.16)
        self.assertEqual(clothing["total_tax_ttd"], 290.33)
        self.assertEqual(clothing["status"], "ok")

        laptop = result["lines"][1]
        self.assertEqual(laptop["total_tax_ttd"], 0.0)
        self.assertIn("taxes_waived", [f["code"] for f in laptop["findings"]])

        shoes = result["lines"][2]
        self.assertTrue(shoes["weights"]["volumetric_exceeds_actual"])
        self.assertEqual(shoes["weights"]["weight_basis"], "volumetric")
        self.assertEqual(shoes["destination"], "tobago")

        mismatch = result["lines"][3]
        self.assertEqual(mismatch["status"], "review")
        codes = [f["code"] for f in mismatch["findings"]]
        self.assertIn("declared_tax_mismatch", codes)

    def test_declared_match_within_tolerance(self):
        result = audit_batch({
            "shipments": [{
                "shipment_ref": "SBX-1",
                "category": "Clothing / apparel",
                "item_value_usd": 80,
                "freight_usd": 20,
                "declared_taxes_ttd": 290.33,
            }]
        })
        self.assertEqual(result["lines"][0]["status"], "ok")
        self.assertTrue(result["lines"][0]["declared_comparisons"][0]["within_tolerance"])

    def test_courier_fx_above_commercial_is_review(self):
        result = audit_batch({
            "shipments": [{
                "shipment_ref": "SBX-2",
                "category": "Clothing / apparel",
                "item_value_usd": 80,
                "freight_usd": 20,
                "fx_rate": 7.10,
            }]
        })
        codes = [f["code"] for f in result["lines"][0]["findings"]]
        self.assertIn("fx_above_commercial", codes)
        self.assertEqual(result["lines"][0]["status"], "review")

    def test_commercial_rate_reports_band(self):
        result = audit_batch({
            "shipments": [{
                "shipment_ref": "SBX-3",
                "category": "Books",
                "item_value_usd": 40,
                "freight_usd": 10,
                "fx_rate": 6.80,
            }]
        })
        self.assertEqual(result["lines"][0]["courier_fx"]["band"], "commercial")

    def test_validation_errors(self):
        with self.assertRaises(AuditError):
            audit_batch({"shipments": []})
        with self.assertRaises(AuditError) as ctx:
            audit_batch({"shipments": [{"shipment_ref": "A", "category": "Nope", "item_value_usd": 1, "freight_usd": 1}]})
        self.assertIn("unknown category", str(ctx.exception))
        with self.assertRaises(AuditError):
            audit_batch({"shipments": [{
                "shipment_ref": "A",
                "category": "Toys",
                "item_value_usd": 1,
                "freight_usd": 1,
                "length_in": 10,
            }]})
        with self.assertRaises(AuditError):
            audit_batch({"shipments": [{
                "shipment_ref": "A",
                "category": "Toys",
                "item_value_usd": -1,
                "freight_usd": 1,
            }]})

    def test_csv_output_and_json_manifest(self):
        payload = load_manifest(json.dumps({
            "batch_ref": "J1",
            "shipments": [{
                "shipment_ref": "SBX-9",
                "category": "Toys",
                "item_value_usd": "25",
                "freight_usd": "5",
            }],
        }), "batch.json")
        result = audit_batch(payload)
        csv_text = audit_to_csv(result)
        self.assertIn("shipment_ref", csv_text.splitlines()[0])
        self.assertIn("SBX-9", csv_text)

    def test_duplicate_refs(self):
        result = audit_batch({"shipments": [
            {"shipment_ref": "DUP", "category": "Toys", "item_value_usd": 10, "freight_usd": 2},
            {"shipment_ref": "DUP", "category": "Toys", "item_value_usd": 11, "freight_usd": 2},
        ]})
        self.assertEqual(result["summary"]["duplicate_shipment_refs"], ["DUP"])


class DeclarationTests(unittest.TestCase):
    def test_groups_by_category(self):
        summary = declaration_summary(audit_csv_payload())
        self.assertEqual(summary["document"], "C82")
        names = [row["category"] for row in summary["categories"]]
        self.assertEqual(names, sorted(names))
        self.assertEqual(summary["totals"]["lines"], 4)
        csv_text = declaration_to_csv(summary)
        self.assertTrue(csv_text.splitlines()[-1].startswith("TOTAL"))
        self.assertIn("Indicative", summary["disclaimer"])


def audit_csv_payload():
    from fx_audit.audit import parse_csv
    return parse_csv(SAMPLE.read_text(encoding="utf-8"))


if __name__ == "__main__":
    unittest.main()
