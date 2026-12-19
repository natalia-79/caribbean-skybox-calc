#!/usr/bin/env python3
"""Validate the LandedTT courier and tax dataset.

This CLI checks schema shape, published-rate invariants, and official URL
fields. It never invents missing values: null stays null and is reported.
"""

from __future__ import annotations

import argparse
import json
import sys
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any
from urllib.parse import urlparse

ROOT = Path(__file__).resolve().parents[1]
DEFAULT_DATA_PATH = ROOT / "src" / "data" / "tt-skybox-data.json"

REQUIRED_TOP_LEVEL = (
    "dataset",
    "last_verified_date",
    "couriers",
    "tax_rules",
    "categories",
    "fx_rate",
    "sources",
    "disclaimer",
)
REQUIRED_COURIER_FIELDS = (
    "id",
    "official_name",
    "website_url",
    "rates_page_url",
    "signup_url",
    "prealert_url",
    "currency",
    "rate_structure",
    "extra_fees",
    "delivery",
    "transit_time",
    "notes",
    "sources",
    "date_verified",
)
REQUIRED_TAX_FIELDS = (
    "customs_value",
    "import_customs_duty",
    "online_purchase_tax",
    "vat",
    "worked_examples_official",
)
EXPECTED_COURIER_COUNT = 13
EXPECTED_CATEGORY_COUNT = 12
EXPECTED_VERIFIED_DATE = "2026-12-19"
EXPECTED_FX_SELLING_RATE = 6.7716
EZONE_ID = "ezone"


@dataclass
class Audit:
    errors: list[str] = field(default_factory=list)
    warnings: list[str] = field(default_factory=list)
    checks: list[str] = field(default_factory=list)
    null_fields: list[str] = field(default_factory=list)

    def error(self, message: str) -> None:
        self.errors.append(message)

    def warn(self, message: str) -> None:
        self.warnings.append(message)

    def ok(self, message: str) -> None:
        self.checks.append(message)


def is_https_url(value: Any) -> bool:
    if not isinstance(value, str) or not value.strip():
        return False
    parsed = urlparse(value)
    return parsed.scheme == "https" and bool(parsed.netloc)


def load_dataset(path: Path) -> dict[str, Any]:
    with path.open(encoding="utf-8") as handle:
        payload = json.load(handle)
    if not isinstance(payload, dict):
        raise ValueError("Dataset root must be a JSON object")
    return payload


def collect_nulls(prefix: str, value: Any, audit: Audit) -> None:
    if value is None:
        audit.null_fields.append(prefix)
        return
    if isinstance(value, dict):
        for key, child in value.items():
            collect_nulls(f"{prefix}.{key}", child, audit)
    elif isinstance(value, list):
        for index, child in enumerate(value):
            collect_nulls(f"{prefix}[{index}]", child, audit)


def validate_top_level(data: dict[str, Any], audit: Audit) -> None:
    for key in REQUIRED_TOP_LEVEL:
        if key not in data:
            audit.error(f"Missing top-level key: {key}")
    if data.get("last_verified_date") != EXPECTED_VERIFIED_DATE:
        audit.error(
            f"last_verified_date must be {EXPECTED_VERIFIED_DATE}, "
            f"got {data.get('last_verified_date')!r}"
        )
    else:
        audit.ok(f"Verification date is {EXPECTED_VERIFIED_DATE}")


def validate_fx(data: dict[str, Any], audit: Audit) -> None:
    fx = data.get("fx_rate")
    if not isinstance(fx, dict):
        audit.error("fx_rate must be an object")
        return
    if fx.get("usd_selling_rate") != EXPECTED_FX_SELLING_RATE:
        audit.error(
            f"Central Bank selling rate must be {EXPECTED_FX_SELLING_RATE}, "
            f"got {fx.get('usd_selling_rate')!r}"
        )
    else:
        audit.ok(f"Central Bank USD selling rate is {EXPECTED_FX_SELLING_RATE}")
    if not is_https_url(fx.get("source_url")):
        audit.error("fx_rate.source_url must be an https URL")


def validate_taxes(data: dict[str, Any], audit: Audit) -> None:
    tax = data.get("tax_rules")
    if not isinstance(tax, dict):
        audit.error("tax_rules must be an object")
        return
    for key in REQUIRED_TAX_FIELDS:
        if key not in tax:
            audit.error(f"tax_rules missing {key}")
    opt = tax.get("online_purchase_tax", {})
    vat = tax.get("vat", {})
    if opt.get("rate_pct") != 7:
        audit.error("Online Purchase Tax must remain 7%")
    if vat.get("rate_pct") != 12.5:
        audit.error("VAT must remain 12.5%")
    if tax.get("customs_value", {}).get("formula") != (
        "CIF = invoice cost + insurance (if paid) + freight (shipping cost)"
    ):
        audit.error("CIF formula does not match the verified customs text")
    examples = tax.get("worked_examples_official")
    if not isinstance(examples, list) or len(examples) < 2:
        audit.error("tax_rules.worked_examples_official must contain the official examples")
        return
    for example in examples:
        cif_usd = example.get("cif_usd")
        invoice = example.get("invoice_usd")
        insurance = example.get("insurance_usd")
        freight = example.get("freight_usd")
        if None in (cif_usd, invoice, insurance, freight):
            audit.error(f"Worked example {example.get('item')!r} is missing CIF inputs")
            continue
        if round(invoice + insurance + freight, 2) != cif_usd:
            audit.error(f"Worked example {example.get('item')!r} CIF does not equal invoice + insurance + freight")
        fx = example.get("fx")
        cif_ttd = example.get("cif_ttd")
        if fx and cif_ttd and round(cif_usd * fx, 2) != cif_ttd:
            audit.error(f"Worked example {example.get('item')!r} CIF TTD does not match CIF USD × FX")
        duty = example.get("duty_ttd")
        opt_ttd = example.get("opt_ttd")
        vat_ttd = example.get("vat_ttd")
        total = example.get("total_ttd")
        if None not in (duty, opt_ttd, vat_ttd, total) and round(duty + opt_ttd + vat_ttd, 2) != total:
            audit.error(f"Worked example {example.get('item')!r} tax total is inconsistent")
    audit.ok("Official customs examples are internally consistent")


def validate_categories(data: dict[str, Any], audit: Audit) -> None:
    categories = data.get("categories")
    if not isinstance(categories, list):
        audit.error("categories must be a list")
        return
    if len(categories) != EXPECTED_CATEGORY_COUNT:
        audit.error(f"Expected {EXPECTED_CATEGORY_COUNT} categories, found {len(categories)}")
    names: set[str] = set()
    for category in categories:
        name = category.get("category")
        if not name:
            audit.error("Category is missing a name")
            continue
        if name in names:
            audit.error(f"Duplicate category: {name}")
        names.add(name)
        for field_name in ("duty_pct", "opt_pct", "vat_pct"):
            value = category.get(field_name)
            if not isinstance(value, (int, float)):
                audit.error(f"{name} is missing numeric {field_name}")
        if not category.get("source"):
            audit.error(f"{name} is missing a source")
    audit.ok(f"{len(categories)} product categories validated")


def validate_rate_structure(courier: dict[str, Any], audit: Audit) -> None:
    courier_id = courier["id"]
    structure = courier.get("rate_structure")
    if not isinstance(structure, dict) or not structure.get("type"):
        audit.error(f"{courier_id} is missing rate_structure.type")
        return

    if courier_id == EZONE_ID:
        unit_note = str(structure.get("unit_note") or "")
        if "does not say whether Rate is per lb or a total" not in unit_note:
            audit.error("eZone must keep the published unit-unconfirmed note")
        table = structure.get("table")
        if not isinstance(table, list) or not table:
            audit.error("eZone must keep its published range table")
        return

    examples = structure.get("examples_usd")
    if courier_id == "jetpak" and isinstance(examples, dict):
        expected = {"1lb": 5, "3lb": 12.9, "5lb": 21.5, "10lb": 37}
        for key, amount in expected.items():
            if examples.get(key) != amount:
                audit.error(f"Jetpak example {key} must remain {amount}")

    table = structure.get("table_usd_total") or (
        structure.get("table") if isinstance(structure.get("table"), dict) else None
    )
    if isinstance(table, dict):
        previous_weight = None
        previous_total = None
        for raw_weight, total in sorted(table.items(), key=lambda item: float(item[0])):
            weight = float(raw_weight)
            if not isinstance(total, (int, float)) or total <= 0:
                audit.error(f"{courier_id} table total for {raw_weight} lb must be a positive number")
            if previous_weight is not None and weight <= previous_weight:
                audit.error(f"{courier_id} table weights must increase")
            if previous_total is not None and isinstance(total, (int, float)) and total < previous_total:
                audit.error(f"{courier_id} table total decreased from {previous_total} to {total}")
            previous_weight = weight
            previous_total = total if isinstance(total, (int, float)) else previous_total

    tiers = structure.get("tiers")
    if isinstance(tiers, list):
        for tier in tiers:
            if not tier.get("weight_lb"):
                audit.error(f"{courier_id} has a tier without weight_lb")
            rate_values = [tier.get("rate_usd_per_lb"), tier.get("rate_usd"), tier.get("rate")]
            if all(value is None for value in rate_values):
                audit.error(f"{courier_id} tier {tier.get('weight_lb')} has no published rate")


def validate_couriers(data: dict[str, Any], audit: Audit) -> None:
    couriers = data.get("couriers")
    if not isinstance(couriers, list):
        audit.error("couriers must be a list")
        return
    if len(couriers) != EXPECTED_COURIER_COUNT:
        audit.error(f"Expected {EXPECTED_COURIER_COUNT} couriers, found {len(couriers)}")

    ids: set[str] = set()
    for courier in couriers:
        if not isinstance(courier, dict):
            audit.error("Each courier must be an object")
            continue
        courier_id = courier.get("id", "<missing-id>")
        for field_name in REQUIRED_COURIER_FIELDS:
            if field_name not in courier:
                audit.error(f"{courier_id} missing field {field_name}")
        if courier_id in ids:
            audit.error(f"Duplicate courier id: {courier_id}")
        ids.add(str(courier_id))

        for url_field in ("website_url", "rates_page_url", "signup_url"):
            if not is_https_url(courier.get(url_field)):
                audit.error(f"{courier_id}.{url_field} must be an https URL")
        prealert = courier.get("prealert_url")
        if prealert is not None and not is_https_url(prealert):
            audit.error(f"{courier_id}.prealert_url must be null or an https URL")
        if courier.get("date_verified") != EXPECTED_VERIFIED_DATE:
            audit.error(f"{courier_id} date_verified must be {EXPECTED_VERIFIED_DATE}")
        sources = courier.get("sources")
        if not isinstance(sources, list) or not sources:
            audit.error(f"{courier_id} must list at least one source URL")
        else:
            for source in sources:
                if not is_https_url(source):
                    audit.error(f"{courier_id} source is not an https URL: {source}")
        if not isinstance(courier.get("extra_fees"), dict):
            audit.error(f"{courier_id}.extra_fees must be an object")
        validate_rate_structure(courier, audit)
        collect_nulls(str(courier_id), courier, audit)

    if EZONE_ID not in ids:
        audit.error("eZone must remain in the dataset and stay flagged as unit-unconfirmed")
    audit.ok(f"{len(couriers)} couriers validated")


def validate_sources(data: dict[str, Any], audit: Audit) -> None:
    sources = data.get("sources")
    if not isinstance(sources, list) or not sources:
        audit.error("Top-level sources must be a non-empty list")
        return
    for source in sources:
        if not is_https_url(source):
            audit.error(f"Top-level source is not an https URL: {source}")
    audit.ok(f"{len(sources)} source URLs validated")


def print_summary(path: Path, audit: Audit, as_json: bool) -> None:
    payload = {
        "dataset": str(path),
        "status": "fail" if audit.errors else "pass",
        "checks": audit.checks,
        "warnings": audit.warnings,
        "errors": audit.errors,
        "null_field_count": len(audit.null_fields),
        "null_fields": audit.null_fields,
    }
    if as_json:
        json.dump(payload, sys.stdout, indent=2)
        sys.stdout.write("\n")
        return

    print("LandedTT dataset audit")
    print(f"File: {path}")
    print(f"Status: {payload['status'].upper()}")
    print()
    print("Checks")
    for check in audit.checks:
        print(f"  [ok] {check}")
    print()
    print(f"Unpublished null fields: {len(audit.null_fields)}")
    for item in audit.null_fields[:12]:
        print(f"  [null] {item}")
    if len(audit.null_fields) > 12:
        print(f"  ... {len(audit.null_fields) - 12} more")
    if audit.warnings:
        print()
        print("Warnings")
        for warning in audit.warnings:
            print(f"  [warn] {warning}")
    if audit.errors:
        print()
        print("Errors")
        for error in audit.errors:
            print(f"  [error] {error}")


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description="Validate the LandedTT courier and tax dataset")
    parser.add_argument(
        "--data",
        type=Path,
        default=DEFAULT_DATA_PATH,
        help="Path to tt-skybox-data.json",
    )
    parser.add_argument("--json", action="store_true", help="Print the audit summary as JSON")
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    audit = Audit()
    try:
        data = load_dataset(args.data)
    except (OSError, ValueError, json.JSONDecodeError) as exc:
        print(f"Unable to read dataset: {exc}", file=sys.stderr)
        return 2

    validate_top_level(data, audit)
    validate_fx(data, audit)
    validate_taxes(data, audit)
    validate_categories(data, audit)
    validate_couriers(data, audit)
    validate_sources(data, audit)
    print_summary(args.data, audit, args.json)
    return 1 if audit.errors else 0


if __name__ == "__main__":
    sys.exit(main())
