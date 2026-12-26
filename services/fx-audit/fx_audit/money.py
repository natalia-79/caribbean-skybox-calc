"""Money rounding that matches the LandedTT browser engine.

The TypeScript engine rounds with Math.round((value + Number.EPSILON) * 100) / 100.
Half-up rounding on the decimal representation of the input keeps the audit
aligned with those quotes for ordinary currency amounts.
"""

from __future__ import annotations

from decimal import Decimal, ROUND_HALF_UP, InvalidOperation

TWOPLACES = Decimal("0.01")
FOURPLACES = Decimal("0.0001")


class MoneyError(ValueError):
    """Raised when a numeric field cannot be interpreted."""


def to_decimal(value: object, field: str) -> Decimal:
    if isinstance(value, bool) or value is None:
        raise MoneyError(f"{field} must be a number")
    if isinstance(value, Decimal):
        number = value
    elif isinstance(value, int):
        number = Decimal(value)
    elif isinstance(value, float):
        if value != value or value in (float("inf"), float("-inf")):
            raise MoneyError(f"{field} must be a finite number")
        number = Decimal(str(value))
    elif isinstance(value, str):
        text = value.strip()
        if text == "":
            raise MoneyError(f"{field} must be a number")
        try:
            number = Decimal(text)
        except InvalidOperation as exc:
            raise MoneyError(f"{field} must be a number") from exc
    else:
        raise MoneyError(f"{field} must be a number")
    if not number.is_finite():
        raise MoneyError(f"{field} must be a finite number")
    return number


def round2(value: object) -> Decimal:
    number = value if isinstance(value, Decimal) else to_decimal(value, "amount")
    return number.quantize(TWOPLACES, rounding=ROUND_HALF_UP)


def round4(value: object) -> Decimal:
    number = value if isinstance(value, Decimal) else to_decimal(value, "amount")
    return number.quantize(FOURPLACES, rounding=ROUND_HALF_UP)


def money_str(value: Decimal) -> str:
    return f"{round2(value):.2f}"


def rate_str(value: Decimal) -> str:
    return f"{round4(value):.4f}"
