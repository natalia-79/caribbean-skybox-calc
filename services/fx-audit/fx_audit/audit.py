"""Batch shipment landed-cost audit for T&T skybox packages.

Each line is valued on CIF (item cost + insurance + freight), converted to
TTD at the assessment exchange rate, then assessed with the customs formula:

    Duty = CIF_TTD x duty rate
    OPT  = CIF_TTD x OPT rate
    VAT  = (CIF_TTD + Duty + OPT) x VAT rate

Declared duty, OPT, VAT or total taxes supplied on the line are compared with
the recomputed amounts. A courier exchange rate supplied on the line is placed
in the Central Bank / commercial band and used to show the tax effect of that
rate versus the assessment rate.
"""

from __future__ import annotations

import csv
import io
import json
from decimal import Decimal
from typing import Any

from .categories import lookup_category
from .fx import ASSESSMENT_RATE, classify_rate, describe_rate
from .money import MoneyError, money_str, round2, round4, to_decimal

MAX_LINES = 500
DEFAULT_TOLERANCE_TTD = Decimal("0.05")
DIMENSIONAL_DIVISOR = Decimal("139")
DESTINATIONS = ("trinidad", "tobago")

CSV_FIELDS = (
    "shipment_ref",
    "description",
    "category",
    "quantity",
    "item_value_usd",
    "freight_usd",
    "insurance_usd",
    "weight_lb",
    "length_in",
    "width_in",
    "height_in",
    "destination",
    "fx_rate",
    "declared_duty_ttd",
    "declared_opt_ttd",
    "declared_vat_ttd",
    "declared_taxes_ttd",
)


class AuditError(ValueError):
    """Raised when a batch cannot be audited."""


def customs_taxes(
    cif_usd: Decimal,
    fx_rate: Decimal,
    duty_pct: Decimal,
    opt_pct: Decimal,
    vat_pct: Decimal,
) -> dict[str, Decimal]:
    cif_ttd = round2(cif_usd * fx_rate)
    duty_ttd = round2(cif_ttd * (duty_pct / Decimal(100)))
    opt_ttd = round2(cif_ttd * (opt_pct / Decimal(100)))
    vat_ttd = round2((cif_ttd + duty_ttd + opt_ttd) * (vat_pct / Decimal(100)))
    total_tax_ttd = round2(duty_ttd + opt_ttd + vat_ttd)
    return {
        "cif_usd": round2(cif_usd),
        "cif_ttd": cif_ttd,
        "duty_ttd": duty_ttd,
        "opt_ttd": opt_ttd,
        "vat_ttd": vat_ttd,
        "total_tax_ttd": total_tax_ttd,
    }


def _optional_decimal(
    raw: dict[str, Any],
    field: str,
    *,
    minimum: Decimal | None = Decimal("0"),
    exclusive_min: bool = False,
) -> Decimal | None:
    if field not in raw or raw[field] is None or raw[field] == "":
        return None
    value = to_decimal(raw[field], field)
    if minimum is not None:
        if exclusive_min and value <= minimum:
            raise AuditError(f"{field} must be greater than {minimum}")
        if not exclusive_min and value < minimum:
            raise AuditError(f"{field} must be at least {minimum}")
    return value


def _required_decimal(raw: dict[str, Any], field: str, *, minimum: Decimal = Decimal("0")) -> Decimal:
    if field not in raw or raw[field] is None or raw[field] == "":
        raise AuditError(f"{field} is required")
    value = to_decimal(raw[field], field)
    if value < minimum:
        raise AuditError(f"{field} must be at least {minimum}")
    return value


def _text(raw: dict[str, Any], field: str) -> str | None:
    if field not in raw or raw[field] is None:
        return None
    if not isinstance(raw[field], str):
        raise AuditError(f"{field} must be text")
    text = raw[field].strip()
    return text or None


def _quantity(raw: dict[str, Any]) -> int:
    if "quantity" not in raw or raw["quantity"] is None or raw["quantity"] == "":
        return 1
    value = to_decimal(raw["quantity"], "quantity")
    if value != value.to_integral_value() or value < 1:
        raise AuditError("quantity must be a whole number of at least 1")
    if value > 10000:
        raise AuditError("quantity must be at most 10000")
    return int(value)


def _weights(raw: dict[str, Any]) -> dict[str, Any]:
    actual = _optional_decimal(raw, "weight_lb", minimum=Decimal("0"), exclusive_min=True)
    dims = []
    for field in ("length_in", "width_in", "height_in"):
        dims.append(_optional_decimal(raw, field, minimum=Decimal("0"), exclusive_min=True))
    present = [d is not None for d in dims]
    if any(present) and not all(present):
        raise AuditError("length_in, width_in and height_in must be supplied together")
    volumetric = None
    if all(present):
        volumetric = round2((dims[0] * dims[1] * dims[2]) / DIMENSIONAL_DIVISOR)  # type: ignore[operator]
    chargeable = actual
    basis = "actual" if actual is not None else None
    if volumetric is not None and (actual is None or volumetric > actual):
        chargeable = volumetric
        basis = "volumetric"
    return {
        "actual_weight_lb": None if actual is None else float(actual),
        "volumetric_weight_lb": None if volumetric is None else float(volumetric),
        "chargeable_weight_lb": None if chargeable is None else float(chargeable),
        "weight_basis": basis,
        "volumetric_exceeds_actual": bool(
            volumetric is not None and actual is not None and volumetric > actual
        ),
    }


def _declared(raw: dict[str, Any]) -> dict[str, Decimal | None]:
    return {
        "declared_duty_ttd": _optional_decimal(raw, "declared_duty_ttd"),
        "declared_opt_ttd": _optional_decimal(raw, "declared_opt_ttd"),
        "declared_vat_ttd": _optional_decimal(raw, "declared_vat_ttd"),
        "declared_taxes_ttd": _optional_decimal(raw, "declared_taxes_ttd"),
    }


def audit_line(raw: object, index: int, assessment_fx: Decimal, tolerance: Decimal) -> dict[str, Any]:
    if not isinstance(raw, dict):
        raise AuditError(f"line {index}: shipment must be an object")
    prefix = f"line {index}"
    try:
        ref = _text(raw, "shipment_ref")
        if not ref:
            raise AuditError("shipment_ref is required")
        if len(ref) > 80:
            raise AuditError("shipment_ref must be at most 80 characters")
        category_name = _text(raw, "category")
        if not category_name:
            raise AuditError("category is required")
        category = lookup_category(category_name)
        if category is None:
            raise AuditError(f"unknown category: {category_name}")
        description = _text(raw, "description")
        quantity = _quantity(raw)
        item_value = _required_decimal(raw, "item_value_usd")
        freight = _optional_decimal(raw, "freight_usd") or Decimal("0")
        insurance = _optional_decimal(raw, "insurance_usd") or Decimal("0")
        destination = (_text(raw, "destination") or "trinidad").casefold()
        if destination not in DESTINATIONS:
            raise AuditError("destination must be trinidad or tobago")
        courier_fx = _optional_decimal(raw, "fx_rate", minimum=Decimal("0"), exclusive_min=True)
        declared = _declared(raw)
        weights = _weights(raw)
    except (AuditError, MoneyError) as exc:
        message = str(exc)
        if message.startswith(prefix):
            raise AuditError(message) from exc
        raise AuditError(f"{prefix}: {message}") from exc

    cif_usd = item_value + freight + insurance
    assessed = customs_taxes(cif_usd, assessment_fx, category.duty_pct, category.opt_pct, category.vat_pct)

    findings: list[dict[str, str]] = []
    if "freight_usd" not in raw or raw.get("freight_usd") in (None, ""):
        findings.append({
            "code": "freight_missing",
            "severity": "review",
            "message": "Freight was not supplied, so CIF uses item value and insurance only.",
        })
    if weights["volumetric_exceeds_actual"]:
        findings.append({
            "code": "volumetric_exceeds_actual",
            "severity": "info",
            "message": (
                "Volumetric weight (L x W x H / 139) exceeds actual weight. "
                "Couriers that bill dimensional weight charge the higher figure."
            ),
        })
    if destination == "tobago":
        findings.append({
            "code": "tobago_local_fee_excluded",
            "severity": "info",
            "message": "Tobago local delivery fees are outside the customs assessment and are not included in these taxes.",
        })
    if category.duty_pct == 0 and category.opt_pct == 0 and category.vat_pct == 0:
        findings.append({
            "code": "taxes_waived",
            "severity": "info",
            "message": "This category is published with duty, OPT and VAT waived.",
        })

    courier_fx_info = None
    courier_taxes = None
    if courier_fx is not None:
        courier_fx_info = describe_rate(courier_fx)
        courier_taxes = customs_taxes(cif_usd, courier_fx, category.duty_pct, category.opt_pct, category.vat_pct)
        band = classify_rate(courier_fx)
        if band.review:
            findings.append({
                "code": "fx_" + band.name,
                "severity": "review",
                "message": (
                    "Courier exchange rate "
                    + str(courier_fx_info["fx_rate_text"])
                    + " is "
                    + band.label.lower()
                    + "."
                ),
            })
        tax_gap = round2(courier_taxes["total_tax_ttd"] - assessed["total_tax_ttd"])
        if abs(tax_gap) > tolerance:
            findings.append({
                "code": "fx_tax_difference",
                "severity": "review",
                "message": (
                    "Using the courier exchange rate changes total taxes by TT$"
                    + money_str(tax_gap)
                    + " compared with the assessment rate."
                ),
            })

    comparisons: list[dict[str, Any]] = []
    declared_pairs = (
        ("duty", "declared_duty_ttd", "duty_ttd"),
        ("opt", "declared_opt_ttd", "opt_ttd"),
        ("vat", "declared_vat_ttd", "vat_ttd"),
        ("total_taxes", "declared_taxes_ttd", "total_tax_ttd"),
    )
    mismatch = False
    for label, declared_key, computed_key in declared_pairs:
        declared_value = declared[declared_key]
        if declared_value is None:
            continue
        computed = assessed[computed_key]
        variance = round2(declared_value - computed)
        within = abs(variance) <= tolerance
        if not within:
            mismatch = True
        comparisons.append({
            "component": label,
            "declared_ttd": float(round2(declared_value)),
            "computed_ttd": float(computed),
            "variance_ttd": float(variance),
            "within_tolerance": within,
        })
    if mismatch:
        findings.append({
            "code": "declared_tax_mismatch",
            "severity": "review",
            "message": "Declared customs charges differ from the recomputed CIF assessment beyond the tolerance.",
        })

    status = "review" if any(f["severity"] == "review" for f in findings) else "ok"
    return {
        "line_no": index,
        "shipment_ref": ref,
        "description": description,
        "category": category.name,
        "quantity": quantity,
        "destination": destination,
        "item_value_usd": float(round2(item_value)),
        "freight_usd": float(round2(freight)),
        "insurance_usd": float(round2(insurance)),
        "assessment_fx_rate": float(assessment_fx),
        "duty_pct": float(category.duty_pct),
        "opt_pct": float(category.opt_pct),
        "vat_pct": float(category.vat_pct),
        "cif_usd": float(assessed["cif_usd"]),
        "cif_ttd": float(assessed["cif_ttd"]),
        "duty_ttd": float(assessed["duty_ttd"]),
        "opt_ttd": float(assessed["opt_ttd"]),
        "vat_ttd": float(assessed["vat_ttd"]),
        "total_tax_ttd": float(assessed["total_tax_ttd"]),
        "landed_ttd": float(round2(assessed["cif_ttd"] + assessed["total_tax_ttd"])),
        "weights": weights,
        "courier_fx": courier_fx_info,
        "courier_fx_taxes": None if courier_taxes is None else {
            "cif_ttd": float(courier_taxes["cif_ttd"]),
            "duty_ttd": float(courier_taxes["duty_ttd"]),
            "opt_ttd": float(courier_taxes["opt_ttd"]),
            "vat_ttd": float(courier_taxes["vat_ttd"]),
            "total_tax_ttd": float(courier_taxes["total_tax_ttd"]),
        },
        "declared_comparisons": comparisons,
        "findings": findings,
        "status": status,
    }


def _options(payload: dict[str, Any]) -> tuple[Decimal, Decimal, str | None]:
    assessment = ASSESSMENT_RATE
    if payload.get("assessment_fx_rate") not in (None, ""):
        assessment = to_decimal(payload["assessment_fx_rate"], "assessment_fx_rate")
        if assessment <= 0:
            raise AuditError("assessment_fx_rate must be greater than 0")
        assessment = round4(assessment)
    tolerance = DEFAULT_TOLERANCE_TTD
    if payload.get("tolerance_ttd") not in (None, ""):
        tolerance = to_decimal(payload["tolerance_ttd"], "tolerance_ttd")
        if tolerance < 0:
            raise AuditError("tolerance_ttd must be at least 0")
    batch_ref = payload.get("batch_ref")
    if batch_ref is not None and not isinstance(batch_ref, str):
        raise AuditError("batch_ref must be text")
    if isinstance(batch_ref, str):
        batch_ref = batch_ref.strip() or None
        if batch_ref and len(batch_ref) > 80:
            raise AuditError("batch_ref must be at most 80 characters")
    return assessment, tolerance, batch_ref


def audit_batch(payload: object) -> dict[str, Any]:
    if isinstance(payload, list):
        payload = {"shipments": payload}
    if not isinstance(payload, dict):
        raise AuditError("request body must be a JSON object")
    shipments = payload.get("shipments")
    if not isinstance(shipments, list) or not shipments:
        raise AuditError("shipments must be a non-empty array")
    if len(shipments) > MAX_LINES:
        raise AuditError(f"shipments must contain at most {MAX_LINES} lines")
    try:
        assessment, tolerance, batch_ref = _options(payload)
    except MoneyError as exc:
        raise AuditError(str(exc)) from exc

    lines = [audit_line(item, i, assessment, tolerance) for i, item in enumerate(shipments, start=1)]
    refs = [line["shipment_ref"] for line in lines]
    duplicates = sorted({ref for ref in refs if refs.count(ref) > 1})

    def total(key: str) -> Decimal:
        return round2(sum((Decimal(str(line[key])) for line in lines), Decimal("0")))

    review_count = sum(1 for line in lines if line["status"] == "review")
    summary = {
        "lines": len(lines),
        "ok": len(lines) - review_count,
        "review": review_count,
        "quantity": sum(int(line["quantity"]) for line in lines),
        "cif_usd": float(total("cif_usd")),
        "cif_ttd": float(total("cif_ttd")),
        "duty_ttd": float(total("duty_ttd")),
        "opt_ttd": float(total("opt_ttd")),
        "vat_ttd": float(total("vat_ttd")),
        "total_tax_ttd": float(total("total_tax_ttd")),
        "landed_ttd": float(total("landed_ttd")),
        "duplicate_shipment_refs": duplicates,
    }
    return {
        "batch_ref": batch_ref,
        "assessment_fx_rate": float(assessment),
        "tolerance_ttd": float(round2(tolerance)),
        "currency_of_assessment": "TTD",
        "formula": {
            "cif": "CIF = item cost + insurance + freight",
            "duty": "Duty = CIF_TTD x duty rate",
            "opt": "OPT = CIF_TTD x OPT rate",
            "vat": "VAT = (CIF_TTD + Duty + OPT) x VAT rate",
        },
        "summary": summary,
        "lines": lines,
    }


def parse_csv(text: str) -> dict[str, Any]:
    if text.startswith("\ufeff"):
        text = text.lstrip("\ufeff")
    reader = csv.DictReader(io.StringIO(text))
    if reader.fieldnames is None:
        raise AuditError("CSV must include a header row")
    headers = [h.strip() for h in reader.fieldnames if h is not None]
    if "shipment_ref" not in headers or "category" not in headers or "item_value_usd" not in headers:
        raise AuditError("CSV header must include shipment_ref, category and item_value_usd")
    unknown = [h for h in headers if h and h not in CSV_FIELDS]
    if unknown:
        raise AuditError("unknown CSV columns: " + ", ".join(unknown))
    shipments = []
    for row in reader:
        cleaned = {}
        empty = True
        for key, value in row.items():
            if key is None:
                continue
            key = key.strip()
            if isinstance(value, str):
                value = value.strip()
            if value not in (None, ""):
                empty = False
            cleaned[key] = value
        if empty:
            continue
        shipments.append(cleaned)
    if not shipments:
        raise AuditError("CSV contains no shipment rows")
    return {"shipments": shipments}


def audit_csv(text: str, options: dict[str, Any] | None = None) -> dict[str, Any]:
    payload = parse_csv(text)
    if options:
        payload.update({k: v for k, v in options.items() if v is not None})
    return audit_batch(payload)


AUDIT_CSV_COLUMNS = (
    "line_no",
    "shipment_ref",
    "category",
    "quantity",
    "destination",
    "cif_usd",
    "assessment_fx_rate",
    "cif_ttd",
    "duty_ttd",
    "opt_ttd",
    "vat_ttd",
    "total_tax_ttd",
    "landed_ttd",
    "chargeable_weight_lb",
    "weight_basis",
    "status",
    "findings",
)


def audit_to_csv(result: dict[str, Any]) -> str:
    buf = io.StringIO()
    writer = csv.DictWriter(buf, fieldnames=AUDIT_CSV_COLUMNS, lineterminator="\n")
    writer.writeheader()
    for line in result["lines"]:
        weights = line["weights"]
        writer.writerow({
            "line_no": line["line_no"],
            "shipment_ref": line["shipment_ref"],
            "category": line["category"],
            "quantity": line["quantity"],
            "destination": line["destination"],
            "cif_usd": money_str(Decimal(str(line["cif_usd"]))),
            "assessment_fx_rate": f"{Decimal(str(line['assessment_fx_rate'])):.4f}",
            "cif_ttd": money_str(Decimal(str(line["cif_ttd"]))),
            "duty_ttd": money_str(Decimal(str(line["duty_ttd"]))),
            "opt_ttd": money_str(Decimal(str(line["opt_ttd"]))),
            "vat_ttd": money_str(Decimal(str(line["vat_ttd"]))),
            "total_tax_ttd": money_str(Decimal(str(line["total_tax_ttd"]))),
            "landed_ttd": money_str(Decimal(str(line["landed_ttd"]))),
            "chargeable_weight_lb": "" if weights["chargeable_weight_lb"] is None else weights["chargeable_weight_lb"],
            "weight_basis": weights["weight_basis"] or "",
            "status": line["status"],
            "findings": "; ".join(f["code"] for f in line["findings"]),
        })
    return buf.getvalue()


def load_manifest(text: str, filename: str = "") -> dict[str, Any]:
    stripped = text.lstrip("\ufeff").lstrip()
    if filename.lower().endswith(".csv") or (stripped and stripped[0] not in "{["):
        return parse_csv(text)
    try:
        data = json.loads(text)
    except json.JSONDecodeError as exc:
        raise AuditError(f"invalid JSON: {exc.msg}") from exc
    if isinstance(data, list):
        return {"shipments": data}
    if isinstance(data, dict):
        return data
    raise AuditError("manifest must be a JSON object or array")
