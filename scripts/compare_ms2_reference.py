#!/usr/bin/env python3
"""Compare an IsoMetAtlas batch run with an external CD/tidymass MS2 table.

The external table must be one row per MS2-to-feature candidate. This is a
coverage/ambiguity comparison at the MS2-scan level; it does not compare
compound identities and does not treat feature IDs as interchangeable.

Minimal reference columns (CSV/TSV):
  sample_id, ms2_id, feature_id

``ms2_id`` must use the IsoMetAtlas form ``<sample_id>|scan=<index>`` or be a
bare scan index with ``--ref-scan-col``. If the reference sample names lack the
polarity prefix used by IsoMetAtlas (``neg:``/``pos:``), pass
``--sample-prefix neg:`` (or pos:).

Optional columns improve the audit:
  feature_mz, feature_rt_seconds, assignment_quality, is_best

Assignment semantics:
  * ``assignment_quality`` (when present) is authoritative: ``unique`` and
    ``shared_best_owner`` are owners; ``ambiguous``, ``shared_non_owner``,
    ``no_feature`` and ``no_precursor`` are not.
  * Without quality metadata, ``is_best`` marks the owner row if supplied.
  * Without either, one distinct candidate feature is treated as the owner.
    Multiple distinct candidates are unresolved (not assigned) and counted as
    ``ref_unresolved_multi_candidate``; they are never collapsed into an owner.

Example:
  python -X utf8 scripts/compare_ms2_reference.py \
    --ours-run work/full-c18/engine-batch-baseline-001 \
    --reference work/full-c18/cd-export.csv \
    --out work/full-c18/cd-compare \
    --ref-sample-col "Sample Name" --ref-ms2-col "MS2 Scan" \
    --ref-feature-col "Feature ID" --sample-prefix neg:
"""

from __future__ import annotations

import argparse
import csv
import json
import math
import sys
from collections import Counter, defaultdict
from pathlib import Path
from typing import Any

QUALITY_ORDER = {
    "unique": 0,
    "shared_best_owner": 1,
    "ambiguous": 2,
    "shared_non_owner": 3,
    "no_feature": 4,
    "no_precursor": 5,
}
OWNER_QUALITIES = {"unique", "shared_best_owner"}
NON_OWNER_QUALITIES = {
    "ambiguous",
    "shared_non_owner",
    "no_feature",
    "no_precursor",
}

DETAIL_FIELDS = [
    "ms2_id",
    "sample_id",
    "ours_quality",
    "ours_feature_id",
    "ref_status",
    "ref_owner_feature_id",
    "ref_feature_ids",
    "ref_candidate_count",
    "ref_feature_count",
    "ref_duplicate_candidate_rows",
    "status",
    "same_feature_geometry",
]


def read_table(path: Path, delimiter: str | None) -> tuple[list[str], list[dict[str, str]]]:
    if delimiter is None:
        delimiter = "\t" if path.suffix.lower() in {".tsv", ".txt"} else ","
    with path.open("r", newline="", encoding="utf-8-sig") as fh:
        reader = csv.DictReader(fh, delimiter=delimiter)
        return list(reader.fieldnames or []), list(reader)


def _float(value: str | None) -> float | None:
    """Parse a finite float; blank, malformed, NaN and infinity become None."""
    if value is None:
        return None
    value = value.strip()
    if value == "":
        return None
    try:
        parsed = float(value)
    except ValueError:
        return None
    return parsed if math.isfinite(parsed) else None


def _bool(value: str | None) -> bool:
    return (value or "").strip().lower() in {"1", "true", "yes", "y"}


def normalize_sample(value: str, prefix: str) -> str:
    value = (value or "").strip()
    if not value:
        return ""
    if prefix and ":" not in value:
        return prefix + value
    return value


def parse_scan(value: str | None) -> int | None:
    """Normalize a non-negative integer scan index; reject signs/floats."""
    text = (value or "").strip()
    if not text or not text.isdigit():
        return None
    return int(text)


def split_full_key(value: str) -> tuple[str, str] | None:
    if "|scan=" not in value:
        return None
    sample, scan = value.split("|scan=", 1)
    if "|scan=" in scan:
        return None
    return sample.strip(), scan.strip()


def canonical_ms2_id(
    sample: str,
    scan: int,
    row_number: int,
    source: str,
) -> str:
    if not sample:
        raise SystemExit(f"{source} row {row_number}: empty sample_id")
    return f"{sample}|scan={scan}"


def normalize_key(
    row: dict[str, str],
    row_number: int,
    *,
    source: str,
    sample_col: str,
    ms2_col: str | None,
    scan_col: str | None,
    sample_prefix: str,
) -> str | None:
    """Return one canonical ``<sample>|scan=<int>`` key or None if the row has
    no key at all. Malformed or conflicting values fail loudly."""
    raw_sample = (row.get(sample_col) or "").strip()
    sample = normalize_sample(raw_sample, sample_prefix)
    if sample_prefix and sample and not sample.startswith(sample_prefix):
        raise SystemExit(
            f"{source} row {row_number}: sample {sample!r} conflicts with "
            f"--sample-prefix {sample_prefix!r}"
        )

    raw_ms2 = (row.get(ms2_col) or "").strip() if ms2_col else ""
    raw_scan = (row.get(scan_col) or "").strip() if scan_col else ""

    key_sample: str | None = None
    scan: int | None = None

    if raw_ms2:
        full = split_full_key(raw_ms2)
        if full is not None:
            key_sample_raw, scan_text = full
            key_sample = normalize_sample(key_sample_raw, sample_prefix)
            if not key_sample:
                raise SystemExit(
                    f"{source} row {row_number}: empty sample in ms2_id {raw_ms2!r}"
                )
            if sample_prefix and not key_sample.startswith(sample_prefix):
                raise SystemExit(
                    f"{source} row {row_number}: ms2_id sample {key_sample!r} "
                    f"conflicts with --sample-prefix {sample_prefix!r}"
                )
            scan = parse_scan(scan_text)
            if scan is None:
                raise SystemExit(
                    f"{source} row {row_number}: invalid scan in ms2_id {raw_ms2!r}"
                )
        elif parse_scan(raw_ms2) is not None:
            scan = parse_scan(raw_ms2)
        elif raw_ms2.startswith("scan="):
            scan = parse_scan(raw_ms2[len("scan=") :])
            if scan is None:
                raise SystemExit(
                    f"{source} row {row_number}: invalid ms2_id {raw_ms2!r}"
                )
        else:
            raise SystemExit(
                f"{source} row {row_number}: unrecognized ms2_id {raw_ms2!r}; "
                "expected <sample>|scan=<int>, scan=<int>, or an integer"
            )

    scan_from_col: int | None = None
    if raw_scan:
        scan_from_col = parse_scan(raw_scan)
        if scan_from_col is None:
            raise SystemExit(
                f"{source} row {row_number}: invalid scan value {raw_scan!r}"
            )
        if scan is not None and scan != scan_from_col:
            raise SystemExit(
                f"{source} row {row_number}: ms2_id scan {scan} conflicts with "
                f"scan column value {scan_from_col}"
            )
        if scan is None:
            scan = scan_from_col

    if scan is None:
        return None  # no key on this row

    if key_sample and sample and key_sample != sample:
        raise SystemExit(
            f"{source} row {row_number}: ms2_id sample {key_sample!r} conflicts "
            f"with sample column {sample!r}"
        )
    final_sample = key_sample or sample
    if not final_sample:
        return None
    if scan < 0:
        raise SystemExit(f"{source} row {row_number}: negative scan index {scan}")
    return canonical_ms2_id(final_sample, scan, row_number, source)


def resolve_columns(
    args: argparse.Namespace,
    fieldnames: list[str],
) -> dict[str, str | None]:
    available = ", ".join(fieldnames) if fieldnames else "<no header>"

    def choose(explicit: str | None, conventional: str, label: str) -> str | None:
        if explicit is not None:
            if explicit not in fieldnames:
                raise SystemExit(
                    f"reference column {explicit!r} ({label}) not found; "
                    f"available columns: {available}"
                )
            return explicit
        return conventional if conventional in fieldnames else None

    if args.ref_sample_col not in fieldnames:
        raise SystemExit(
            f"reference sample column {args.ref_sample_col!r} not found; "
            f"available columns: {available}"
        )
    if args.ref_feature_col not in fieldnames:
        raise SystemExit(
            f"reference feature column {args.ref_feature_col!r} not found; "
            f"available columns: {available}"
        )

    ms2_col = choose(args.ref_ms2_col, "ms2_id", "ms2 id")
    scan_col = choose(args.ref_scan_col, "scan", "scan index")
    # "scan" is not auto-selected; only an explicit --ref-scan-col or ms2_id.
    if args.ref_scan_col is None:
        scan_col = None
    if ms2_col is None and scan_col is None:
        raise SystemExit(
            "reference table needs ms2_id or an explicit --ref-scan-col; "
            f"available columns: {available}"
        )
    return {
        "sample": args.ref_sample_col,
        "ms2": ms2_col,
        "scan": scan_col,
        "feature": args.ref_feature_col,
        "quality": choose(args.ref_quality_col, "assignment_quality", "quality"),
        "best": choose(args.ref_best_col, "is_best", "is_best"),
        "mz": choose(args.ref_feature_mz_col, "feature_mz", "feature m/z"),
        "rt": choose(args.ref_feature_rt_col, "feature_rt_seconds", "feature RT"),
    }


def load_ours(
    run_dir: Path,
) -> tuple[dict[str, dict[str, Any]], dict[str, dict[str, Any]]]:
    records: dict[str, dict[str, Any]] = {}
    sample_meta: dict[str, dict[str, Any]] = {}
    summary_path = run_dir / "batch-summary.json"
    if summary_path.exists():
        summary = json.loads(summary_path.read_text(encoding="utf-8"))
        for sample in summary.get("samples", []):
            sample_meta[sample["sample_id"]] = sample

    assignment_files = sorted(run_dir.glob("**/*.assignments.csv"))
    if not assignment_files:
        raise SystemExit(f"No *.assignments.csv found under {run_dir}")

    for path in assignment_files:
        with path.open("r", newline="", encoding="utf-8-sig") as fh:
            reader = csv.DictReader(fh)
            fields = list(reader.fieldnames or [])
            for required in ("ms2_id", "sample_id", "best_owner", "assignment_quality"):
                if required not in fields:
                    raise SystemExit(
                        f"{path}: missing required column {required!r}"
                    )
            for row_number, row in enumerate(reader, start=2):
                raw_key = (row.get("ms2_id") or "").strip()
                if not raw_key:
                    raise SystemExit(f"{path}:{row_number}: empty ms2_id")
                full = split_full_key(raw_key)
                if full is None:
                    raise SystemExit(
                        f"{path}:{row_number}: ms2_id {raw_key!r} is not "
                        "<sample>|scan=<int>"
                    )
                key_sample, scan_text = full
                scan = parse_scan(scan_text)
                if not key_sample or scan is None:
                    raise SystemExit(
                        f"{path}:{row_number}: invalid ms2_id {raw_key!r}"
                    )
                sample = (row.get("sample_id") or "").strip()
                if not sample:
                    raise SystemExit(f"{path}:{row_number}: empty sample_id")
                if sample != key_sample:
                    raise SystemExit(
                        f"{path}:{row_number}: ms2_id sample {key_sample!r} "
                        f"does not match sample_id {sample!r}"
                    )
                key = canonical_ms2_id(sample, scan, row_number, str(path))
                best = _bool(row.get("best_owner"))
                quality = (row.get("assignment_quality") or "").strip().lower()
                if quality and quality not in QUALITY_ORDER:
                    raise SystemExit(
                        f"{path}:{row_number}: unknown assignment_quality "
                        f"{quality!r}"
                    )
                rec = records.get(key)
                if rec is None:
                    records[key] = {
                        "sample_id": sample,
                        "assigned": best,
                        "ambiguous": quality == "ambiguous",
                        "quality": quality,
                        "quality_rank": QUALITY_ORDER.get(quality, 99),
                        "feature_id": (row.get("feature_id") or "").strip() or None,
                        "feature_mz": _float(row.get("feature_mz")),
                        "feature_rt_seconds": _float(row.get("feature_rt_seconds")),
                    }
                elif best:
                    if rec["assigned"]:
                        raise SystemExit(
                            f"{path}:{row_number}: multiple best_owner rows for {key}"
                        )
                    rec.update(
                        {
                            "assigned": True,
                            "quality": quality,
                            "quality_rank": QUALITY_ORDER.get(quality, 99),
                            "feature_id": (row.get("feature_id") or "").strip() or None,
                            "feature_mz": _float(row.get("feature_mz")),
                            "feature_rt_seconds": _float(row.get("feature_rt_seconds")),
                        }
                    )
                elif not rec["assigned"] and QUALITY_ORDER.get(quality, 99) < rec["quality_rank"]:
                    rec.update(
                        {
                            "quality": quality,
                            "quality_rank": QUALITY_ORDER.get(quality, 99),
                            "feature_id": (row.get("feature_id") or "").strip() or None,
                            "feature_mz": _float(row.get("feature_mz")),
                            "feature_rt_seconds": _float(row.get("feature_rt_seconds")),
                        }
                    )
    return records, sample_meta


def classify_ref(
    key: str,
    rows: list[dict[str, str]],
    columns: dict[str, str | None],
) -> tuple[str, str | None, dict[str, str] | None]:
    """Return (status, owner_feature_id, owner_row).

    status is one of assigned, ambiguous, shared_non_owner, no_feature,
    no_precursor, not_best, unresolved_multi_candidate.
    """
    feature_col = columns["feature"]
    quality_col = columns["quality"]
    best_col = columns["best"]
    assert feature_col is not None

    def feature_id(row: dict[str, str]) -> str:
        return (row.get(feature_col) or "").strip()

    feature_ids = {fid for fid in (feature_id(row) for row in rows) if fid}
    qualities = [
        (row, (row.get(quality_col) or "").strip().lower())
        for row in rows
        if quality_col and (row.get(quality_col) or "").strip()
    ]

    if qualities:
        for row, quality in qualities:
            if quality not in OWNER_QUALITIES | NON_OWNER_QUALITIES:
                raise SystemExit(
                    f"reference {key}: unknown assignment_quality {quality!r}; "
                    f"expected one of {sorted(OWNER_QUALITIES | NON_OWNER_QUALITIES)}"
                )
            if quality in OWNER_QUALITIES and not feature_id(row):
                raise SystemExit(
                    f"reference {key}: assignment_quality {quality!r} has an "
                    "empty feature_id"
                )
        owner_ids = {
            feature_id(row)
            for row, quality in qualities
            if quality in OWNER_QUALITIES and feature_id(row)
        }
        if len(owner_ids) > 1:
            raise SystemExit(
                f"reference {key}: multiple owner features {sorted(owner_ids)}"
            )
        if len(owner_ids) == 1:
            owner_id = next(iter(owner_ids))
            owner_row = next(
                row
                for row, quality in qualities
                if quality in OWNER_QUALITIES and feature_id(row) == owner_id
            )
            return "assigned", owner_id, owner_row
        quality_set = {quality for _, quality in qualities}
        for status in (
            "ambiguous",
            "shared_non_owner",
            "no_feature",
            "no_precursor",
        ):
            if status in quality_set:
                return status, None, None

    if best_col and any((row.get(best_col) or "").strip() for row in rows):
        best_rows = [row for row in rows if _bool(row.get(best_col))]
        if not best_rows:
            return "not_best", None, None
        best_ids = {fid for fid in (feature_id(row) for row in best_rows) if fid}
        if len(best_ids) > 1:
            raise SystemExit(
                f"reference {key}: multiple is_best features {sorted(best_ids)}"
            )
        if len(best_ids) == 1:
            owner_id = next(iter(best_ids))
            owner_row = next(
                row for row in best_rows if feature_id(row) == owner_id
            )
            return "assigned", owner_id, owner_row
        return "no_feature", None, None

    if len(feature_ids) == 1:
        owner_id = next(iter(feature_ids))
        owner_row = next(row for row in rows if feature_id(row) == owner_id)
        return "assigned", owner_id, owner_row
    if not feature_ids:
        return "no_feature", None, None
    return "unresolved_multi_candidate", None, None


def geometry_match(
    ours: dict[str, Any],
    owner_row: dict[str, str] | None,
    columns: dict[str, str | None],
    mz_ppm: float,
    rt_seconds: float,
) -> bool | None:
    """Compare finite feature geometry; None means unavailable (not a mismatch)."""
    if owner_row is None or columns["mz"] is None or columns["rt"] is None:
        return None
    amz = ours.get("feature_mz")
    bmz = _float(owner_row.get(columns["mz"]))
    art = ours.get("feature_rt_seconds")
    brt = _float(owner_row.get(columns["rt"]))
    if amz is None or bmz is None or art is None or brt is None or amz == 0:
        return None
    return abs(amz - bmz) * 1e6 / abs(amz) <= mz_ppm and abs(art - brt) <= rt_seconds


def rate(num: int, den: int) -> float:
    return round(num / den, 6) if den else 0.0


def dedupe_feature_rows(rows: list[dict[str, str]], feature_col: str) -> int:
    """Count rows that repeat a non-empty feature_id within one MS2."""
    seen: set[str] = set()
    duplicates = 0
    for row in rows:
        fid = (row.get(feature_col) or "").strip()
        if not fid:
            continue
        if fid in seen:
            duplicates += 1
        else:
            seen.add(fid)
    return duplicates


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--ours-run", required=True, type=Path)
    parser.add_argument("--reference", required=True, type=Path)
    parser.add_argument("--out", required=True, type=Path)
    parser.add_argument("--delimiter", default=None)
    parser.add_argument("--ref-sample-col", default="sample_id")
    parser.add_argument(
        "--ref-ms2-col",
        default=None,
        help="ms2 id column (default: auto-detect ms2_id)",
    )
    parser.add_argument(
        "--ref-scan-col",
        default=None,
        help="bare scan-index column; use when the table has no ms2_id",
    )
    parser.add_argument("--ref-feature-col", default="feature_id")
    parser.add_argument(
        "--ref-feature-mz-col",
        default=None,
        help="feature m/z column (default: auto-detect feature_mz)",
    )
    parser.add_argument(
        "--ref-feature-rt-col",
        default=None,
        help="feature RT column (default: auto-detect feature_rt_seconds)",
    )
    parser.add_argument(
        "--ref-quality-col",
        default=None,
        help="assignment quality column (default: auto-detect assignment_quality)",
    )
    parser.add_argument(
        "--ref-best-col",
        default=None,
        help="optional is_best column (default: auto-detect is_best)",
    )
    parser.add_argument("--sample-prefix", default="")
    parser.add_argument("--geometry-mz-ppm", type=float, default=10.0)
    parser.add_argument("--geometry-rt-seconds", type=float, default=2.0)
    parser.add_argument("--details", action="store_true")
    args = parser.parse_args()

    ours, meta = load_ours(args.ours_run)
    fieldnames, ref_rows = read_table(args.reference, args.delimiter)
    columns = resolve_columns(args, fieldnames)
    sample_col = columns["sample"]
    assert sample_col is not None

    ref: dict[str, list[dict[str, str]]] = defaultdict(list)
    skipped = Counter()
    for row_number, row in enumerate(ref_rows, start=2):
        key = normalize_key(
            row,
            row_number,
            source=str(args.reference),
            sample_col=sample_col,
            ms2_col=columns["ms2"],
            scan_col=columns["scan"],
            sample_prefix=args.sample_prefix,
        )
        if key is None:
            skipped["missing_key"] += 1
            continue
        ref[key].append(row)

    if not ref:
        raise SystemExit("No reference rows produced a usable ms2_id")

    ours_samples = {record["sample_id"] for record in ours.values()}
    ref_samples = {key.split("|scan=", 1)[0] for key in ref}
    common_samples = sorted(ours_samples & ref_samples)
    if not common_samples:
        raise SystemExit(
            "No common samples; check --sample-prefix and the reference sample "
            f"column. ours={sorted(ours_samples)!r} ref={sorted(ref_samples)!r}"
        )

    ours_keys = {
        key for key, record in ours.items() if record["sample_id"] in common_samples
    }
    ref_keys = {
        key for key in ref if key.split("|scan=", 1)[0] in common_samples
    }

    counts = Counter()
    per_sample: dict[str, Counter[str]] = defaultdict(Counter)
    details: list[dict[str, Any]] = []

    # Columns declared in the by-sample CSV; initialize so zero values appear.
    sample_fields = [
        "union_ms2",
        "ours_assigned",
        "ours_ambiguous",
        "ref_scans_present",
        "ref_assigned",
        "ref_ambiguous",
        "ref_shared_non_owner",
        "ref_no_feature",
        "ref_no_precursor",
        "ref_unresolved_multi_candidate",
        "ref_not_best",
        "both_assigned",
        "ours_only",
        "ref_only",
        "neither",
        "ref_multi_feature_ms2",
        "same_feature_geometry",
        "different_feature_geometry",
        "feature_geometry_unknown",
    ]

    for key in sorted(ours_keys | ref_keys):
        sample = key.split("|scan=", 1)[0]
        ours_rec = ours.get(key)
        ref_group = ref.get(key, [])
        c = per_sample[sample]
        counts["union_ms2"] += 1
        c["union_ms2"] += 1

        ours_assigned = bool(ours_rec and ours_rec["assigned"])
        ours_ambiguous = bool(ours_rec and ours_rec["ambiguous"])
        if ours_assigned:
            counts["ours_assigned"] += 1
            c["ours_assigned"] += 1
        if ours_ambiguous:
            counts["ours_ambiguous"] += 1
            c["ours_ambiguous"] += 1

        ref_status = ""
        owner_feature = None
        owner_row = None
        ref_feature_ids: set[str] = set()
        ref_duplicate_rows = 0
        if ref_group:
            counts["ref_scans_present"] += 1
            c["ref_scans_present"] += 1
            ref_status, owner_feature, owner_row = classify_ref(key, ref_group, columns)
            ref_feature_ids = {
                (row.get(columns["feature"]) or "").strip()
                for row in ref_group
                if (row.get(columns["feature"]) or "").strip()
            }
            ref_duplicate_rows = dedupe_feature_rows(ref_group, columns["feature"])
            counts["ref_candidate_rows"] += len(ref_group)
            counts["ref_duplicate_candidate_rows"] += ref_duplicate_rows
            if ref_status != "assigned":
                counts[f"ref_{ref_status}"] += 1
                c[f"ref_{ref_status}"] += 1

        ref_assigned = ref_status == "assigned"
        if ref_assigned:
            counts["ref_assigned"] += 1
            c["ref_assigned"] += 1
        if len(ref_feature_ids) > 1:
            counts["ref_multi_feature_ms2"] += 1
            c["ref_multi_feature_ms2"] += 1
            counts["ref_extra_feature_ids"] += len(ref_feature_ids) - 1

        if ours_assigned and ref_assigned:
            counts["both_assigned"] += 1
            c["both_assigned"] += 1
        elif ours_assigned:
            counts["ours_only"] += 1
            c["ours_only"] += 1
        elif ref_assigned:
            counts["ref_only"] += 1
            c["ref_only"] += 1
        else:
            counts["neither"] += 1
            c["neither"] += 1

        same_geometry: bool | None = None
        if ours_assigned and ref_assigned and ours_rec is not None:
            same_geometry = geometry_match(
                ours_rec,
                owner_row,
                columns,
                args.geometry_mz_ppm,
                args.geometry_rt_seconds,
            )
            if same_geometry is True:
                counts["same_feature_geometry"] += 1
                c["same_feature_geometry"] += 1
            elif same_geometry is False:
                counts["different_feature_geometry"] += 1
                c["different_feature_geometry"] += 1
            else:
                counts["feature_geometry_unknown"] += 1
                c["feature_geometry_unknown"] += 1

        if args.details:
            details.append(
                {
                    "ms2_id": key,
                    "sample_id": sample,
                    "ours_quality": ours_rec["quality"] if ours_rec else "",
                    "ours_feature_id": (
                        ours_rec["feature_id"] if ours_rec and ours_rec["feature_id"] else ""
                    ),
                    "ref_status": ref_status,
                    "ref_owner_feature_id": owner_feature or "",
                    "ref_feature_ids": ";".join(sorted(ref_feature_ids)),
                    "ref_candidate_count": len(ref_group),
                    "ref_feature_count": len(ref_feature_ids),
                    "ref_duplicate_candidate_rows": ref_duplicate_rows,
                    "status": (
                        "both"
                        if ours_assigned and ref_assigned
                        else "ours_only"
                        if ours_assigned
                        else "ref_only"
                        if ref_assigned
                        else "neither"
                    ),
                    "same_feature_geometry": (
                        "" if same_geometry is None else str(same_geometry).lower()
                    ),
                }
            )

    for field in sample_fields:
        counts.setdefault(field, 0)
    counts["common_samples"] = len(common_samples)

    summary = {
        "ours_run": str(args.ours_run),
        "reference": str(args.reference),
        "common_sample_count": len(common_samples),
        "common_samples": common_samples,
        "reference_columns": columns,
        "counts": dict(counts),
        "rates": {
            "ours_assigned_rate": rate(counts["ours_assigned"], counts["union_ms2"]),
            "ref_assigned_rate": rate(counts["ref_assigned"], counts["union_ms2"]),
            "assigned_jaccard": rate(
                counts["both_assigned"],
                counts["both_assigned"] + counts["ours_only"] + counts["ref_only"],
            ),
            "ref_unresolved_rate": rate(
                counts["ref_unresolved_multi_candidate"], counts["ref_scans_present"]
            ),
            "ref_multi_feature_rate": rate(
                counts["ref_multi_feature_ms2"], counts["ref_scans_present"]
            ),
            "same_feature_geometry_rate": rate(
                counts["same_feature_geometry"],
                counts["same_feature_geometry"]
                + counts["different_feature_geometry"],
            ),
        },
        "skipped_reference_rows": dict(skipped),
        "sample_metadata": {s: meta.get(s, {}) for s in common_samples},
        "notes": [
            "Coverage is compared per MS2 scan, not per feature with MS2.",
            "ref_assigned counts only scans with an explicit owner: quality "
            "unique/shared_best_owner, one is_best feature, or a single distinct "
            "candidate when no quality/best metadata is available.",
            "ambiguous, shared_non_owner, no_feature and no_precursor reference "
            "rows are not assigned. Multiple candidates without quality/best "
            "metadata are unresolved and also not assigned.",
            "ref_multi_feature_ms2 counts distinct feature IDs per scan, not "
            "duplicate candidate rows.",
            "Feature IDs from different tools are not compared directly; geometry "
            "is used only when both owner sides provide finite m/z and RT. "
            "Missing geometry is excluded from the agreement denominator.",
            "The reference table usually contains only assigned scans; 'neither' "
            "reflects the union of both tables, not a full no-feature audit.",
        ],
    }

    args.out.mkdir(parents=True, exist_ok=True)
    (args.out / "reference-comparison-summary.json").write_text(
        json.dumps(summary, ensure_ascii=False, indent=2), encoding="utf-8"
    )

    by_sample_fields = [
        "sample_id",
        "union_ms2",
        "ours_assigned",
        "ours_ambiguous",
        "ref_scans_present",
        "ref_assigned",
        "ref_ambiguous",
        "ref_shared_non_owner",
        "ref_no_feature",
        "ref_no_precursor",
        "ref_unresolved_multi_candidate",
        "ref_not_best",
        "both_assigned",
        "ours_only",
        "ref_only",
        "neither",
        "ref_multi_feature_ms2",
        "same_feature_geometry",
        "different_feature_geometry",
        "feature_geometry_unknown",
        "ours_assigned_rate",
        "ref_assigned_rate",
        "assigned_jaccard",
    ]
    with (args.out / "reference-comparison-by-sample.csv").open(
        "w", newline="", encoding="utf-8-sig"
    ) as fh:
        writer = csv.DictWriter(fh, fieldnames=by_sample_fields)
        writer.writeheader()
        for sample in common_samples:
            c = per_sample[sample]
            union = c["union_ms2"]
            writer.writerow(
                {
                    "sample_id": sample,
                    "union_ms2": union,
                    "ours_assigned": c["ours_assigned"],
                    "ours_ambiguous": c["ours_ambiguous"],
                    "ref_scans_present": c["ref_scans_present"],
                    "ref_assigned": c["ref_assigned"],
                    "ref_ambiguous": c["ref_ambiguous"],
                    "ref_shared_non_owner": c["ref_shared_non_owner"],
                    "ref_no_feature": c["ref_no_feature"],
                    "ref_no_precursor": c["ref_no_precursor"],
                    "ref_unresolved_multi_candidate": c[
                        "ref_unresolved_multi_candidate"
                    ],
                    "ref_not_best": c["ref_not_best"],
                    "both_assigned": c["both_assigned"],
                    "ours_only": c["ours_only"],
                    "ref_only": c["ref_only"],
                    "neither": c["neither"],
                    "ref_multi_feature_ms2": c["ref_multi_feature_ms2"],
                    "same_feature_geometry": c["same_feature_geometry"],
                    "different_feature_geometry": c["different_feature_geometry"],
                    "feature_geometry_unknown": c["feature_geometry_unknown"],
                    "ours_assigned_rate": rate(c["ours_assigned"], union),
                    "ref_assigned_rate": rate(c["ref_assigned"], union),
                    "assigned_jaccard": rate(
                        c["both_assigned"],
                        c["both_assigned"] + c["ours_only"] + c["ref_only"],
                    ),
                }
            )

    if args.details:
        with (args.out / "reference-comparison-ms2.csv").open(
            "w", newline="", encoding="utf-8-sig"
        ) as fh:
            writer = csv.DictWriter(fh, fieldnames=DETAIL_FIELDS)
            writer.writeheader()
            writer.writerows(details)

    print(json.dumps(summary["rates"], indent=2))
    print(f"Wrote {args.out / 'reference-comparison-summary.json'}")
    print(f"Wrote {args.out / 'reference-comparison-by-sample.csv'}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
