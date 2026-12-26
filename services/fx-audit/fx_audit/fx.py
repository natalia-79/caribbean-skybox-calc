"""USD/TTD reference snapshot and rate-band classification.

The snapshot is the Central Bank of Trinidad and Tobago daily rate published
for 2026-12-18, the same reference stored in db/seed.sql and used as the
LandedTT default assessment rate (selling rate 6.7716). Courier commercial
rates recorded at verification are Swiftbox 6.80, Jet Box 6.80 and
Trinebox 6.7999.
"""

from __future__ import annotations

from dataclasses import dataclass
from decimal import Decimal

from .money import MoneyError, rate_str, round4, to_decimal

PAIR = "USD/TTD"
SNAPSHOT_DATE = "2026-12-18"
SOURCE = "Central Bank of Trinidad and Tobago - Exchange Rates (Daily)"
SOURCE_URL = "https://www.central-bank.org.tt/exchange-rates-daily/"

BUYING_RATE = Decimal("6.7359")
SELLING_RATE = Decimal("6.7716")

COURIER_RATES: tuple[tuple[str, Decimal], ...] = (
    ("Swiftbox", Decimal("6.80")),
    ("Jet Box", Decimal("6.80")),
    ("Trinebox", Decimal("6.7999")),
)

COMMERCIAL_LOW = min(rate for _, rate in COURIER_RATES)
COMMERCIAL_HIGH = max(rate for _, rate in COURIER_RATES)

# Customs Act, Chap. 78:01, section 23(3): the rate of exchange is that
# notified to the Comptroller by the Central Bank. LandedTT assesses with the
# Central Bank selling rate unless the caller supplies another rate.
ASSESSMENT_RATE = SELLING_RATE

BANDS = (
    "below_buying",
    "cbtt_spread",
    "cbtt_selling",
    "between_selling_and_commercial",
    "commercial",
    "above_commercial",
)


@dataclass(frozen=True)
class Band:
    name: str
    label: str
    review: bool


_BAND_META = {
    "below_buying": Band("below_buying", "Below the Central Bank buying rate", True),
    "cbtt_spread": Band("cbtt_spread", "Inside the Central Bank buying-to-selling spread", False),
    "cbtt_selling": Band("cbtt_selling", "Central Bank selling rate", False),
    "between_selling_and_commercial": Band(
        "between_selling_and_commercial",
        "Above the Central Bank selling rate and below recorded courier rates",
        False,
    ),
    "commercial": Band("commercial", "Within the courier commercial rate band", False),
    "above_commercial": Band("above_commercial", "Above the recorded courier commercial rates", True),
}


def classify_rate(rate: object) -> Band:
    value = round4(to_decimal(rate, "fx_rate"))
    if value <= 0:
        raise MoneyError("fx_rate must be greater than 0")
    if value < BUYING_RATE:
        name = "below_buying"
    elif value < SELLING_RATE:
        name = "cbtt_spread"
    elif value == SELLING_RATE:
        name = "cbtt_selling"
    elif value < COMMERCIAL_LOW:
        name = "between_selling_and_commercial"
    elif value <= COMMERCIAL_HIGH:
        name = "commercial"
    else:
        name = "above_commercial"
    return _BAND_META[name]


def snapshot() -> dict[str, object]:
    spread = SELLING_RATE - BUYING_RATE
    return {
        "pair": PAIR,
        "rate_date": SNAPSHOT_DATE,
        "source": SOURCE,
        "source_url": SOURCE_URL,
        "buying_rate": float(BUYING_RATE),
        "selling_rate": float(SELLING_RATE),
        "spread": float(round4(spread)),
        "assessment_rate": float(ASSESSMENT_RATE),
        "assessment_basis": "Central Bank selling rate, the LandedTT default and the rate notified for customs conversion",
        "courier_rates": [
            {"courier": name, "rate": float(rate), "band": classify_rate(rate).name}
            for name, rate in COURIER_RATES
        ],
        "bands": [
            {
                "band": key,
                "label": _BAND_META[key].label,
                "review": _BAND_META[key].review,
            }
            for key in BANDS
        ],
        "commercial_band": {
            "low": float(COMMERCIAL_LOW),
            "high": float(COMMERCIAL_HIGH),
        },
    }


def describe_rate(rate: object) -> dict[str, object]:
    value = round4(to_decimal(rate, "fx_rate"))
    band = classify_rate(value)
    return {
        "fx_rate": float(value),
        "fx_rate_text": rate_str(value),
        "band": band.name,
        "label": band.label,
        "review": band.review,
        "difference_from_selling": float(round4(value - SELLING_RATE)),
        "difference_from_buying": float(round4(value - BUYING_RATE)),
    }
