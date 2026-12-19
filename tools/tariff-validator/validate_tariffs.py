#!/usr/bin/env python3
"""LandedTT tariff validator and courier benchmark.

Validates courier rate schedules stored as JSON (the LandedTT dataset) or YAML,
flags pricing anomalies that usually indicate a data-entry or publication
problem, and produces courier freight benchmarks across sample weights.

Usage:
    python3 validate_tariffs.py [DATASET] [--benchmark] [--json] [--strict]

Exit status is 1 when validation errors are found (warnings alone exit 0
unless --strict is given).
"""

from __future__ import annotations

import argparse
import json
import math
import sys
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[2]
DEFAULT_DATASET = ROOT / "src" / "data" / "tt-skybox-data.json"

REQUIRED_TOP_LEVEL = ("couriers", "tax_rules", "categories", "fx_rate", "last_verified_date")
REQUIRED_COURIER_FIELDS = ("id", "official_name", "website_url", "rates_page_url", "currency", "rate_structure")
KNOWN_RATE_TYPES = {
    "per_lb_by_tier",
    "flat_per_lb",
    "total_price_table_then_per_lb",
    "total_price_table_then_additional_lb",
    "weight_range_table",
}
UNRANKED_COURIERS = {"ezone"}
BENCHMARK_WEIGHTS = (0.5, 1, 2, 3, 5, 8, 10, 15, 20, 25, 35, 50, 75)
MAX_REASONABLE_PER_LB_USD = 15.0
MAX_REASONABLE_TABLE_TOTAL_USD = 1500.0


@dataclass
class Finding:
    level: str  # "error" or "warning"
    courier: str
    message: str

    def as_dict(self) -> dict[str, str]:
        return {"level": self.level, "courier": self.courier, "message": self.message}


@dataclass
class Report:
    findings: list[Finding] = field(default_factory=list)
    couriers_checked: int = 0

    def error(self, courier: str, message: str) -> None:
        self.findings.append(Finding("error", courier, message))

    def warn(self, courier: str, message: str) -> None:
        self.findings.append(Finding("warning", courier, message))

    @property
    def errors(self) -> list[Finding]:
        return [f for f in self.findings if f.level == "error"]

    @property
    def warnings(self) -> list[Finding]:
        return [f for f in self.findings if f.level == "warning"]


def load_schedule(path: Path) -> dict[str, Any]:
    """Load a JSON or YAML rate schedule."""
    text = path.read_text(encoding="utf-8")
    if path.suffix.lower() in {".yaml", ".yml"}:
        try:
            import yaml  # type: ignore[import-untyped]
        except ImportError as exc:  # pragma: no cover - depends on environment
            raise RuntimeError("PyYAML is required to read YAML schedules: pip install pyyaml") from exc
        data = yaml.safe_load(text)
    else:
        data = json.loads(text)
    if not isinstance(data, dict):
        raise ValueError(f"{path}: top-level document must be a mapping")
    return data


def _is_number(value: Any) -> bool:
    return isinstance(value, (int, float)) and not isinstance(value, bool) and math.isfinite(value)


def _check_positive(report: Report, courier: str, label: str, value: Any, limit: float) -> None:
    if not _is_number(value):
        report.error(courier, f"{label} must be a number, got {value!r}")
    elif value <= 0:
        report.error(courier, f"{label} must be positive, got {value}")
    elif value > limit:
        report.warn(courier, f"{label} of {value} is unusually high (limit {limit})")


def _check_monotonic_table(report: Report, courier: str, table: dict[str, Any]) -> None:
    points: list[tuple[float, float]] = []
    for key, value in table.items():
        try:
            weight = float(key)
        except (TypeError, ValueError):
            report.error(courier, f"table key {key!r} is not a weight")
            continue
        if weight <= 0:
            report.error(courier, f"table weight {key!r} must be positive")
        _check_positive(report, courier, f"table total at {key} lb", value, MAX_REASONABLE_TABLE_TOTAL_USD)
        if _is_number(value):
            points.append((weight, float(value)))
    points.sort()
    for (w1, p1), (w2, p2) in zip(points, points[1:]):
        if p2 < p1:
            report.warn(courier, f"table total decreases from {p1} at {w1} lb to {p2} at {w2} lb")
        elif p2 > p1 * 2.5 and w2 <= w1 * 2:
            report.warn(courier, f"table total jumps from {p1} at {w1} lb to {p2} at {w2} lb")


def validate_courier(report: Report, courier: dict[str, Any]) -> None:
    cid = str(courier.get("id", "<missing id>"))
    for key in REQUIRED_COURIER_FIELDS:
        if key not in courier:
            report.error(cid, f"missing required field '{key}'")
    for url_key in ("website_url", "rates_page_url"):
        url = courier.get(url_key)
        if url is not None and not str(url).startswith("https://"):
            report.warn(cid, f"{url_key} is not an https URL: {url}")

    rs = courier.get("rate_structure")
    if not isinstance(rs, dict):
        report.error(cid, "rate_structure must be a mapping")
        return
    rate_type = rs.get("type")
    if rate_type not in KNOWN_RATE_TYPES:
        report.error(cid, f"unknown rate_structure.type {rate_type!r}")

    has_pricing = False
    if "tiers" in rs:
        tiers = rs["tiers"]
        if not isinstance(tiers, list) or not tiers:
            report.error(cid, "tiers must be a non-empty list")
        else:
            has_pricing = True
            previous: float | None = None
            for tier in tiers:
                rate = tier.get("rate_usd_per_lb", tier.get("rate_usd"))
                if rate is None and isinstance(tier.get("rate"), str) and tier["rate"].upper().startswith("TTD"):
                    # Some couriers publish their minimum charge in TTD, e.g. "TTD 30.00".
                    try:
                        ttd = float(tier["rate"].upper().replace("TTD", "").strip())
                    except ValueError:
                        report.error(cid, f"tier {tier.get('weight_lb')!r} TTD rate is not numeric: {tier['rate']!r}")
                        continue
                    _check_positive(report, cid, f"tier {tier.get('weight_lb')!r} TTD rate", ttd, MAX_REASONABLE_PER_LB_USD * 10)
                    continue
                _check_positive(report, cid, f"tier {tier.get('weight_lb')!r} rate", rate, MAX_REASONABLE_PER_LB_USD)
                if _is_number(rate):
                    if previous is not None and rate > previous:
                        report.warn(cid, f"tier rate increases with weight ({previous} -> {rate})")
                    previous = float(rate)
    if "rate_usd_per_lb" in rs:
        has_pricing = True
        _check_positive(report, cid, "rate_usd_per_lb", rs["rate_usd_per_lb"], MAX_REASONABLE_PER_LB_USD)
    for table_key in ("table_usd_total",):
        if table_key in rs:
            has_pricing = True
            if isinstance(rs[table_key], dict):
                _check_monotonic_table(report, cid, rs[table_key])
            else:
                report.error(cid, f"{table_key} must be a mapping of weight to total")
    if "table" in rs:
        has_pricing = True
        table = rs["table"]
        if isinstance(table, dict):
            _check_monotonic_table(report, cid, table)
        elif isinstance(table, list):
            previous_rate: float | None = None
            last_to: float | None = None
            for row in table:
                if not isinstance(row, dict) or not {"from_lb", "to_lb", "rate"} <= set(row):
                    report.error(cid, f"range table row {row!r} must have from_lb, to_lb and rate")
                    continue
                _check_positive(report, cid, f"range {row['from_lb']}-{row['to_lb']} rate", row["rate"], MAX_REASONABLE_TABLE_TOTAL_USD)
                if _is_number(row["from_lb"]) and last_to is not None and row["from_lb"] < last_to:
                    report.warn(cid, f"range starting at {row['from_lb']} lb overlaps the previous range")
                if isinstance(row["to_lb"], (int, float)):
                    last_to = float(row["to_lb"])
                if _is_number(row["rate"]):
                    previous_rate = float(row["rate"])
            del previous_rate
        else:
            report.error(cid, "table must be a mapping or a list of ranges")
    for key in ("per_lb_from_6lb", "each_additional_lb_usd", "over_35lb_usd_per_lb", "per_lb_11_to_50", "per_lb_51_plus", "per_lb_16_to_99"):
        if key in rs:
            has_pricing = True
            _check_positive(report, cid, key, rs[key], MAX_REASONABLE_PER_LB_USD)

    if not has_pricing and cid not in UNRANKED_COURIERS:
        report.error(cid, "no machine-readable pricing found in rate_structure")
    if cid in UNRANKED_COURIERS:
        report.warn(cid, "excluded from ranking: published rate unit is unconfirmed")

    examples = rs.get("examples_usd")
    if isinstance(examples, dict):
        for label, expected in examples.items():
            try:
                weight = float(str(label).lower().replace("lb", ""))
            except ValueError:
                continue
            actual = freight_usd(courier, weight)
            if actual is not None and _is_number(expected) and abs(actual - float(expected)) > 0.011:
                report.error(cid, f"published example {label} = {expected} but schedule computes {actual}")


def validate_dataset(data: dict[str, Any]) -> Report:
    report = Report()
    for key in REQUIRED_TOP_LEVEL:
        if key not in data:
            report.error("<dataset>", f"missing top-level key '{key}'")
    couriers = data.get("couriers", [])
    if not isinstance(couriers, list) or not couriers:
        report.error("<dataset>", "couriers must be a non-empty list")
        couriers = []
    seen: set[str] = set()
    for courier in couriers:
        if not isinstance(courier, dict):
            report.error("<dataset>", f"courier entry {courier!r} must be a mapping")
            continue
        cid = str(courier.get("id"))
        if cid in seen:
            report.error(cid, "duplicate courier id")
        seen.add(cid)
        validate_courier(report, courier)
        report.couriers_checked += 1

    taxes = data.get("tax_rules", {})
    vat = taxes.get("vat", {}).get("rate_pct") if isinstance(taxes, dict) else None
    opt = taxes.get("online_purchase_tax", {}).get("rate_pct") if isinstance(taxes, dict) else None
    if vat != 12.5:
        report.warn("<dataset>", f"VAT rate is {vat}, expected the published 12.5%")
    if opt != 7:
        report.warn("<dataset>", f"Online Purchase Tax rate is {opt}, expected the published 7%")

    for category in data.get("categories", []) or []:
        for key in ("duty_pct", "opt_pct", "vat_pct"):
            value = category.get(key)
            if not _is_number(value) or not 0 <= value <= 100:
                report.error("<dataset>", f"category {category.get('category')!r} has invalid {key}: {value!r}")

    fx = data.get("fx_rate", {})
    if isinstance(fx, dict):
        selling = fx.get("usd_selling_rate")
        buying = fx.get("usd_buying_rate")
        if not _is_number(selling) or selling <= 0:
            report.error("<dataset>", f"invalid USD selling rate {selling!r}")
        elif not 5 <= selling <= 9:
            report.warn("<dataset>", f"USD selling rate {selling} is outside the expected 5-9 TTD band")
        if _is_number(buying) and _is_number(selling) and buying > selling:
            report.warn("<dataset>", "USD buying rate exceeds selling rate")
    return report


# --- Freight benchmark -------------------------------------------------------

def _ceil_whole(weight: float) -> float:
    return float(math.ceil(weight - 1e-9))


def _ceil_half(weight: float) -> float:
    return math.ceil(weight * 2 - 1e-9) / 2


def _round2(value: float) -> float:
    return math.floor((value + 2.220446049250313e-16) * 100 + 0.5) / 100


def _table(courier: dict[str, Any]) -> dict[str, float]:
    rs = courier["rate_structure"]
    table = rs.get("table_usd_total")
    if table is None and isinstance(rs.get("table"), dict):
        table = rs["table"]
    return {str(k): float(v) for k, v in (table or {}).items()}


def freight_usd(courier: dict[str, Any], weight: float) -> float | None:
    """Base air freight in USD for a courier, mirroring the LandedTT engines."""
    cid = courier["id"]
    rs = courier["rate_structure"]
    table = _table(courier)
    if cid == "jetpak":
        billed = max(1.0, _ceil_whole(weight))
        tiers = rs.get("tiers", [])
        rates = [t.get("rate_usd_per_lb", 0) for t in tiers] + [0, 0, 0]
        rate = rates[0] if billed == 1 else rates[1] if billed <= 5 else rates[2]
        return _round2(billed * rate)
    if cid == "csf":
        if weight <= 5:
            return table.get(f"{max(0.5, _ceil_half(weight)):.1f}")
        return _round2(weight * float(rs.get("per_lb_from_6lb", 0)))
    if cid == "swiftbox":
        return _round2(max(1.0, _ceil_whole(weight)) * float(rs.get("rate_usd_per_lb", 0)))
    if cid == "aeropost":
        if weight <= 0.5:
            return table.get("0.5")
        billed = max(1.0, _ceil_whole(weight))
        if billed <= 3:
            return table.get(f"{billed:g}")
        three = table.get("3", 0)
        if billed <= 35:
            return _round2(three + (billed - 3) * float(rs.get("each_additional_lb_usd", 0)))
        return _round2(three + 32 * float(rs.get("each_additional_lb_usd", 0)) + (billed - 35) * float(rs.get("over_35lb_usd_per_lb", 0)))
    if cid == "web_source":
        if weight <= 0.5:
            return table.get("0.5")
        billed = max(1.0, _ceil_whole(weight))
        if billed <= 15:
            return table.get(f"{billed:g}")
        fifteen = table.get("15", 0)
        if billed <= 99:
            return _round2(fifteen + (billed - 15) * 3.12)
        return _round2(fifteen + (99 - 15) * 3.12 + (billed - 99) * 3)
    if cid == "tropical_express":
        rate = 3.25 if weight <= 5 else 2.95 if weight <= 25 else 2.7
        return _round2(weight * rate)
    if cid == "ship_blue_sky":
        rate = 3 if weight <= 1 else 2.5 if weight <= 5 else 2.2 if weight <= 25 else 2.1
        return _round2(weight * rate)
    if cid == "islanders":
        billed = max(1.0, _ceil_whole(weight))
        if billed <= 10:
            return table.get(f"{billed:g}")
        rate = rs.get("per_lb_11_to_50", 0) if billed <= 50 else rs.get("per_lb_51_plus", 0)
        return _round2(billed * float(rate))
    if cid == "trinebox":
        if weight <= 1:
            return None  # published in TTD
        rate = 3.38 if weight <= 25 else 2.95 if weight <= 50 else 2.8
        return _round2(weight * rate)
    if cid == "dexpress":
        billed = max(1.0, _ceil_whole(weight))
        if billed > 99:
            return None
        if billed <= 15:
            return table.get(f"{billed:g}")
        return _round2(billed * float(rs.get("per_lb_16_to_99", 0)))
    if cid == "first_class":
        billed = max(1.0, _ceil_whole(weight))
        if billed <= 16:
            return table.get(f"{billed:g}")
        return _round2(table.get("16", 0) + (billed - 16) * float(rs.get("each_additional_lb_usd", 0)))
    if cid == "jet_box":
        return _round2(weight * (2.6 if weight <= 50 else 2.4))
    return None


def benchmark(data: dict[str, Any], weights: tuple[float, ...] = BENCHMARK_WEIGHTS) -> dict[str, Any]:
    couriers = [c for c in data.get("couriers", []) if c.get("id") not in UNRANKED_COURIERS]
    rows = []
    wins: dict[str, int] = {c["id"]: 0 for c in couriers}
    for weight in weights:
        prices = {c["id"]: freight_usd(c, float(weight)) for c in couriers}
        priced = {k: v for k, v in prices.items() if v is not None}
        cheapest = min(priced, key=lambda k: (priced[k], k)) if priced else None
        if cheapest:
            wins[cheapest] += 1
        spread = round(max(priced.values()) - min(priced.values()), 2) if priced else None
        rows.append({"weight_lb": weight, "freight_usd": prices, "cheapest": cheapest, "spread_usd": spread})
    averages = {}
    for c in couriers:
        per_lb = [freight_usd(c, float(w)) / w for w in weights if freight_usd(c, float(w)) is not None]
        averages[c["id"]] = round(sum(per_lb) / len(per_lb), 2) if per_lb else None
    return {"weights_lb": list(weights), "rows": rows, "cheapest_count": wins, "average_usd_per_lb": averages}


def format_benchmark(result: dict[str, Any]) -> str:
    ids = list(result["cheapest_count"].keys())
    lines = ["weight | " + " | ".join(f"{i:>10}" for i in ids) + " | cheapest"]
    lines.append("-" * len(lines[0]))
    for row in result["rows"]:
        cells = []
        for i in ids:
            v = row["freight_usd"].get(i)
            cells.append(f"{v:>10.2f}" if v is not None else f"{'-':>10}")
        lines.append(f"{row['weight_lb']:>6} | " + " | ".join(cells) + f" | {row['cheapest']}")
    lines.append("")
    lines.append("cheapest count: " + ", ".join(f"{k}={v}" for k, v in result["cheapest_count"].items()))
    lines.append("average USD/lb: " + ", ".join(f"{k}={v}" for k, v in result["average_usd_per_lb"].items()))
    return "\n".join(lines)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("dataset", nargs="?", type=Path, default=DEFAULT_DATASET, help="JSON or YAML rate schedule")
    parser.add_argument("--benchmark", action="store_true", help="print courier freight benchmarks")
    parser.add_argument("--json", action="store_true", help="emit machine-readable JSON")
    parser.add_argument("--strict", action="store_true", help="treat warnings as failures")
    args = parser.parse_args(argv)

    try:
        data = load_schedule(args.dataset)
    except (OSError, ValueError, RuntimeError, json.JSONDecodeError) as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 2

    report = validate_dataset(data)
    bench = benchmark(data) if args.benchmark else None
    failed = bool(report.errors) or (args.strict and bool(report.warnings))

    if args.json:
        payload: dict[str, Any] = {
            "dataset": str(args.dataset),
            "couriers_checked": report.couriers_checked,
            "errors": [f.as_dict() for f in report.errors],
            "warnings": [f.as_dict() for f in report.warnings],
            "ok": not failed,
        }
        if bench is not None:
            payload["benchmark"] = bench
        print(json.dumps(payload, indent=2))
    else:
        for f in report.findings:
            print(f"[{f.level}] {f.courier}: {f.message}")
        status = "FAILED" if failed else "OK"
        print(f"{status}: checked {report.couriers_checked} couriers, {len(report.errors)} error(s), {len(report.warnings)} warning(s)")
        if bench is not None:
            print()
            print(format_benchmark(bench))
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
