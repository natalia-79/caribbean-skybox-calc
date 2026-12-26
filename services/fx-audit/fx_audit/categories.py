"""T&T customs categories used by the landed-cost audit.

Rates match tax_categories in db/seed.sql and the verified dataset
src/data/tt-skybox-data.json (verified 2026-12-19).
"""

from __future__ import annotations

from dataclasses import dataclass
from decimal import Decimal


@dataclass(frozen=True)
class Category:
    name: str
    duty_pct: Decimal
    opt_pct: Decimal
    vat_pct: Decimal
    note: str


def _d(value: str) -> Decimal:
    return Decimal(value)


CATEGORIES: tuple[Category, ...] = (
    Category("Laptops / computers", _d("0"), _d("0"), _d("0"), "Duty, OPT and VAT waived on the published government rate table."),
    Category("Phones / tablets", _d("0"), _d("0"), _d("0"), "Duty, OPT and VAT waived on the published government rate table."),
    Category("Clothing / apparel", _d("20"), _d("7"), _d("12.5"), "Standard clothing duty of 20%, plus 7% OPT and 12.5% VAT."),
    Category("Footwear / shoes", _d("20"), _d("7"), _d("12.5"), "Standard footwear duty of 20%. Sport footwear (cleats) is listed at 10% on some tables."),
    Category("Books", _d("0"), _d("7"), _d("12.5"), "Books are duty-free; OPT and VAT still apply."),
    Category("Cosmetics / skincare", _d("20"), _d("7"), _d("12.5"), "Standard 20% duty, plus 7% OPT and 12.5% VAT."),
    Category("Auto parts", _d("30"), _d("7"), _d("12.5"), "Auto parts are assessed at 30% duty, plus 7% OPT and 12.5% VAT."),
    Category("Home / kitchen goods", _d("20"), _d("7"), _d("12.5"), "Standard 20% duty, plus 7% OPT and 12.5% VAT."),
    Category("Supplements / vitamins", _d("20"), _d("7"), _d("12.5"), "Standard 20% duty, plus 7% OPT and 12.5% VAT."),
    Category("Electronics / accessories", _d("20"), _d("7"), _d("12.5"), "Standard 20% duty, plus 7% OPT and 12.5% VAT."),
    Category("Jewellery / watches", _d("30"), _d("7"), _d("12.5"), "Jewellery and watches are assessed at 30% duty, plus 7% OPT and 12.5% VAT."),
    Category("Toys", _d("20"), _d("7"), _d("12.5"), "Standard 20% duty, plus 7% OPT and 12.5% VAT."),
    Category("Exercise & fitness equipment", _d("20"), _d("7"), _d("12.5"), "Exercise equipment that is not on the sporting equipment waiver."),
    Category(
        "Exercise equipment (duty & tax waived)",
        _d("0"),
        _d("0"),
        _d("0"),
        "Listed on the 2025 sporting equipment waiver, so customs duty, OPT and VAT are waived.",
    ),
)

_BY_NAME = {c.name.casefold(): c for c in CATEGORIES}


def lookup_category(name: object) -> Category | None:
    if not isinstance(name, str):
        return None
    return _BY_NAME.get(name.strip().casefold())


def category_payload() -> list[dict[str, object]]:
    return [
        {
            "category": c.name,
            "duty_pct": float(c.duty_pct),
            "opt_pct": float(c.opt_pct),
            "vat_pct": float(c.vat_pct),
            "note": c.note,
        }
        for c in CATEGORIES
    ]
