"""Indicative C82 customs declaration summary for an audited shipment batch.

The summary groups audited lines by customs category and totals CIF, duty,
Online Purchase Tax and VAT in TTD. It is a review worksheet for skybox
shipments, not a lodged customs declaration.
"""

from __future__ import annotations

import csv
import io
from decimal import Decimal
from typing import Any

from .audit import audit_batch
from .fx import snapshot
from .money import money_str, round2

DISCLAIMER = (
    "Indicative C82 declaration summary for review. "
    "Customs and Excise assesses the final duty, Online Purchase Tax and VAT."
)


def declaration_summary(payload: object) -> dict[str, Any]:
    audit = audit_batch(payload)
    groups: dict[str, dict[str, Any]] = {}
    for line in audit["lines"]:
        group = groups.get(line["category"])
        if group is None:
            group = {
                "category": line["category"],
                "duty_pct": line["duty_pct"],
                "opt_pct": line["opt_pct"],
                "vat_pct": line["vat_pct"],
                "lines": 0,
                "quantity": 0,
                "cif_usd": Decimal("0"),
                "cif_ttd": Decimal("0"),
                "duty_ttd": Decimal("0"),
                "opt_ttd": Decimal("0"),
                "vat_ttd": Decimal("0"),
                "total_tax_ttd": Decimal("0"),
                "review_lines": 0,
            }
            groups[line["category"]] = group
        group["lines"] += 1
        group["quantity"] += int(line["quantity"])
        for key in ("cif_usd", "cif_ttd", "duty_ttd", "opt_ttd", "vat_ttd", "total_tax_ttd"):
            group[key] += Decimal(str(line[key]))
        if line["status"] == "review":
            group["review_lines"] += 1

    categories = []
    for name in sorted(groups):
        group = groups[name]
        categories.append({
            "category": group["category"],
            "duty_pct": group["duty_pct"],
            "opt_pct": group["opt_pct"],
            "vat_pct": group["vat_pct"],
            "lines": group["lines"],
            "quantity": group["quantity"],
            "cif_usd": float(round2(group["cif_usd"])),
            "cif_ttd": float(round2(group["cif_ttd"])),
            "duty_ttd": float(round2(group["duty_ttd"])),
            "opt_ttd": float(round2(group["opt_ttd"])),
            "vat_ttd": float(round2(group["vat_ttd"])),
            "total_tax_ttd": float(round2(group["total_tax_ttd"])),
            "review_lines": group["review_lines"],
        })

    fx = snapshot()
    return {
        "document": "C82",
        "title": "Indicative customs declaration summary",
        "batch_ref": audit["batch_ref"],
        "currency_of_assessment": "TTD",
        "assessment_fx_rate": audit["assessment_fx_rate"],
        "fx_snapshot": {
            "pair": fx["pair"],
            "rate_date": fx["rate_date"],
            "buying_rate": fx["buying_rate"],
            "selling_rate": fx["selling_rate"],
            "source": fx["source"],
        },
        "formula": audit["formula"],
        "categories": categories,
        "totals": {
            "lines": audit["summary"]["lines"],
            "quantity": audit["summary"]["quantity"],
            "review": audit["summary"]["review"],
            "cif_usd": audit["summary"]["cif_usd"],
            "cif_ttd": audit["summary"]["cif_ttd"],
            "duty_ttd": audit["summary"]["duty_ttd"],
            "opt_ttd": audit["summary"]["opt_ttd"],
            "vat_ttd": audit["summary"]["vat_ttd"],
            "total_tax_ttd": audit["summary"]["total_tax_ttd"],
        },
        "disclaimer": DISCLAIMER,
        "audit": audit,
    }


C82_CSV_COLUMNS = (
    "category",
    "duty_pct",
    "opt_pct",
    "vat_pct",
    "lines",
    "quantity",
    "cif_usd",
    "cif_ttd",
    "duty_ttd",
    "opt_ttd",
    "vat_ttd",
    "total_tax_ttd",
    "review_lines",
)


def declaration_to_csv(summary: dict[str, Any]) -> str:
    buf = io.StringIO()
    writer = csv.DictWriter(buf, fieldnames=C82_CSV_COLUMNS, lineterminator="\n")
    writer.writeheader()
    for row in summary["categories"]:
        writer.writerow({
            "category": row["category"],
            "duty_pct": row["duty_pct"],
            "opt_pct": row["opt_pct"],
            "vat_pct": row["vat_pct"],
            "lines": row["lines"],
            "quantity": row["quantity"],
            "cif_usd": money_str(Decimal(str(row["cif_usd"]))),
            "cif_ttd": money_str(Decimal(str(row["cif_ttd"]))),
            "duty_ttd": money_str(Decimal(str(row["duty_ttd"]))),
            "opt_ttd": money_str(Decimal(str(row["opt_ttd"]))),
            "vat_ttd": money_str(Decimal(str(row["vat_ttd"]))),
            "total_tax_ttd": money_str(Decimal(str(row["total_tax_ttd"]))),
            "review_lines": row["review_lines"],
        })
    totals = summary["totals"]
    writer.writerow({
        "category": "TOTAL",
        "duty_pct": "",
        "opt_pct": "",
        "vat_pct": "",
        "lines": totals["lines"],
        "quantity": totals["quantity"],
        "cif_usd": money_str(Decimal(str(totals["cif_usd"]))),
        "cif_ttd": money_str(Decimal(str(totals["cif_ttd"]))),
        "duty_ttd": money_str(Decimal(str(totals["duty_ttd"]))),
        "opt_ttd": money_str(Decimal(str(totals["opt_ttd"]))),
        "vat_ttd": money_str(Decimal(str(totals["vat_ttd"]))),
        "total_tax_ttd": money_str(Decimal(str(totals["total_tax_ttd"]))),
        "review_lines": totals["review"],
    })
    return buf.getvalue()
