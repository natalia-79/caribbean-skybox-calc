"""Command-line interface for the FX snapshot and landed-cost audit."""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

from .audit import AuditError, audit_batch, audit_to_csv, load_manifest
from .categories import category_payload
from .declaration import declaration_summary, declaration_to_csv
from .fx import describe_rate, snapshot
from .http_api import healthcheck, serve
from .money import MoneyError


def _read(path: str) -> tuple[str, str]:
    if path == "-":
        return sys.stdin.read(), ""
    file_path = Path(path)
    try:
        return file_path.read_text(encoding="utf-8-sig"), file_path.name
    except OSError as exc:
        raise AuditError(f"cannot read {path}: {exc.strerror}") from exc


def _apply_options(payload: dict, args: argparse.Namespace) -> dict:
    if getattr(args, "fx", None) is not None:
        payload["assessment_fx_rate"] = args.fx
    if getattr(args, "tolerance", None) is not None:
        payload["tolerance_ttd"] = args.tolerance
    if getattr(args, "batch_ref", None):
        payload["batch_ref"] = args.batch_ref
    return payload


def _dump(payload: object) -> None:
    json.dump(payload, sys.stdout, indent=2)
    sys.stdout.write("\n")


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="fx-audit",
        description="FX rate snapshot, batch shipment landed-cost audit and C82 declaration summary.",
    )
    sub = parser.add_subparsers(dest="command")

    sub.add_parser("serve", help="start the HTTP API (default port 8083)")
    sub.add_parser("snapshot", help="print the USD/TTD reference snapshot")
    sub.add_parser("categories", help="list customs categories and rates")

    band = sub.add_parser("band", help="classify a USD/TTD rate into a reference band")
    band.add_argument("rate")

    audit = sub.add_parser("audit", help="audit a JSON or CSV shipment manifest")
    audit.add_argument("manifest", help="path to a JSON or CSV manifest, or - for stdin")
    audit.add_argument("--format", choices=("json", "csv"), default="json")
    audit.add_argument("--fx", help="assessment USD/TTD rate (default 6.7716)")
    audit.add_argument("--tolerance", help="allowed declared-tax variance in TTD (default 0.05)")
    audit.add_argument("--batch-ref", dest="batch_ref")

    c82 = sub.add_parser("c82", help="build an indicative C82 declaration summary")
    c82.add_argument("manifest", help="path to a JSON or CSV manifest, or - for stdin")
    c82.add_argument("--format", choices=("json", "csv"), default="json")
    c82.add_argument("--fx", help="assessment USD/TTD rate (default 6.7716)")
    c82.add_argument("--tolerance", help="allowed declared-tax variance in TTD (default 0.05)")
    c82.add_argument("--batch-ref", dest="batch_ref")

    parser.add_argument("--healthcheck", action="store_true", help=argparse.SUPPRESS)
    return parser


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    if args.healthcheck:
        return healthcheck()
    command = args.command or "serve"
    try:
        if command == "serve":
            serve()
            return 0
        if command == "snapshot":
            _dump(snapshot())
            return 0
        if command == "categories":
            _dump({"categories": category_payload()})
            return 0
        if command == "band":
            _dump(describe_rate(args.rate))
            return 0
        if command in ("audit", "c82"):
            text, filename = _read(args.manifest)
            payload = _apply_options(load_manifest(text, filename), args)
            if command == "audit":
                result = audit_batch(payload)
                if args.format == "csv":
                    sys.stdout.write(audit_to_csv(result))
                else:
                    _dump(result)
                return 1 if result["summary"]["review"] else 0
            summary = declaration_summary(payload)
            if args.format == "csv":
                sys.stdout.write(declaration_to_csv(summary))
            else:
                public = {k: v for k, v in summary.items() if k != "audit"}
                _dump(public)
            return 1 if summary["totals"]["review"] else 0
        parser.error(f"unknown command {command}")
        return 2
    except (AuditError, MoneyError) as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 2
