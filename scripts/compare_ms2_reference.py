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
import sys
from collections import Counter, defaultdict
from pathlib import Path
from typing import Any


def read_table(path: Path, delimiter: str | None) -> list[dict[str, str]]:
    if delimiter is None:
        delimiter = "\t" if path.suffix.lower() in {".tsv", ".txt"} else ","
    with path.open("r", newline="", encoding="utf-8-sig") as fh:
        return list(csv.DictReader(fh, delimiter=delimiter))


def _float(value: str | None) -> float | None:
    if value is None or value == "":
        return None
    try:
        return float(value)
    except ValueError:
        return None


def normalize_sample(value: str, prefix: str) -> str:
    value = (value or "").strip()
    if prefix and ":" not in value:
        return prefix + value
    return value


def normalize_key(row: dict[str, str], args: argparse.Namespace) -> str | None:
    sample = normalize_sample(row.get(args.ref_sample_col, ""), args.sample_prefix)
    if not sample:
        return None
    if args.ref_ms2_col:
        raw = (row.get(args.ref_ms2_col) or "").strip()
        if not raw:
            return None
        if "|scan=" in raw:
            return raw
        if raw.isdigit() and args.ref_scan_col is None:
            return f"{sample}|scan={int(raw)}"
        if raw.startswith("scan=") and args.ref_scan_col is None:
            return f"{sample}|{raw}"
    if args.ref_scan_col:
        scan = (row.get(args.ref_scan_col) or "").strip()
        if scan.isdigit():
            return f"{sample}|scan={int(scan)}"
    return None


def load_ours(run_dir: Path) -> tuple[dict[str, dict[str, Any]], dict[str, dict[str, Any]]]:
    records: dict[str, dict[str, Any]] = {}
    sample_meta: dict[str, dict[str, Any]] = {}
    summary_path = run_dir / "batch-summary.json"
    if summary_path.exists():
        summary = json.loads(summary_path.read_text(encoding="utf-8"))
        for s in summary.get("samples", []):
            sample_meta[s["sample_id"]] = s
    for path in sorted(run_dir.glob("**/*.assignments.csv")):
        with path.open("r", newline="", encoding="utf-8-sig") as fh:
            for row in csv.DictReader(fh):
                best = (row.get("best_owner", "").lower() == "true")
                quality = row.get("assignment_quality", "")
                rec = records.get(row["ms2_id"])
                if rec is None:
                    records[row["ms2_id"]] = {
                        "sample_id": row.get("sample_id", ""),
                        "assigned": best,
                        "ambiguous": quality == "ambiguous",
                        "quality": quality,
                        "feature_id": row.get("feature_id"),
                        "feature_mz": _float(row.get("feature_mz")),
                        "feature_rt_seconds": _float(row.get("feature_rt_seconds")),
                    }
                elif best and not rec["assigned"]:
                    rec.update(
                        {
                            "assigned": True,
                            "quality": quality,
                            "feature_id": row.get("feature_id"),
                            "feature_mz": _float(row.get("feature_mz")),
                            "feature_rt_seconds": _float(row.get("feature_rt_seconds")),
                        }
                    )
    return records, sample_meta


def rate(num: int, den: int) -> float:
    return round(num / den, 6) if den else 0.0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--ours-run", required=True, type=Path)
    parser.add_argument("--reference", required=True, type=Path)
    parser.add_argument("--out", required=True, type=Path)
    parser.add_argument("--delimiter", default=None)
    parser.add_argument("--ref-sample-col", default="sample_id")
    parser.add_argument("--ref-ms2-col", default="ms2_id")
    parser.add_argument("--ref-scan-col", default=None)
    parser.add_argument("--ref-feature-col", default="feature_id")
    parser.add_argument("--ref-feature-mz-col", default="feature_mz")
    parser.add_argument("--ref-feature-rt-col", default="feature_rt_seconds")
    parser.add_argument("--ref-quality-col", default="assignment_quality")
    parser.add_argument("--ref-best-col", default=None)
    parser.add_argument("--sample-prefix", default="")
    parser.add_argument("--geometry-mz-ppm", type=float, default=10.0)
    parser.add_argument("--geometry-rt-seconds", type=float, default=2.0)
    parser.add_argument("--details", action="store_true")
    args = parser.parse_args()

    ours, meta = load_ours(args.ours_run)
    if not ours:
        raise SystemExit(f"No assignment records under {args.ours_run}")

    ref_rows = read_table(args.reference, args.delimiter)
    ref: dict[str, list[dict[str, Any]]] = defaultdict(list)
    skipped = Counter()
    for row in ref_rows:
        key = normalize_key(row, args)
        if key is None:
            skipped["missing_key"] += 1
            continue
        is_best = True
        if args.ref_best_col and args.ref_best_col in row:
            is_best = (row[args.ref_best_col] or "").strip().lower() in {"1", "true", "yes", "y"}
        if not is_best:
            skipped["not_best"] += 1
            continue
        ref[key].append(
            {
                "feature_id": row.get(args.ref_feature_col) or None,
                "feature_mz": _float(row.get(args.ref_feature_mz_col)),
                "feature_rt_seconds": _float(row.get(args.ref_feature_rt_col)),
                "quality": row.get(args.ref_quality_col) or None,
            }
        )

    if not ref:
        raise SystemExit("No reference rows produced a usable ms2_id")

    ours_samples = {r["sample_id"] for r in ours.values()}
    ref_samples = {k.split("|scan=", 1)[0] for k in ref}
    common_samples = sorted(ours_samples & ref_samples)
    if not common_samples:
        raise SystemExit(
            "No common samples; check --sample-prefix and the reference sample column"
        )

    ours_keys = {k for k, r in ours.items() if r["sample_id"] in common_samples}
    ref_keys = {k for k in ref if k.split("|scan=", 1)[0] in common_samples}

    counts = Counter()
    per_sample: dict[str, Counter[str]] = defaultdict(Counter)
    details: list[dict[str, Any]] = []

    for key in sorted(ours_keys | ref_keys):
        sample = key.split("|scan=", 1)[0]
        ours_rec = ours.get(key)
        ref_recs = ref.get(key, [])
        c = per_sample[sample]
        counts["union_ms2"] += 1
        c["union_ms2"] += 1

        ours_assigned = bool(ours_rec and ours_rec["assigned"])
        ours_ambiguous = bool(ours_rec and ours_rec["ambiguous"])
        ref_assigned = bool(ref_recs)
        if ours_assigned:
            counts["ours_assigned"] += 1
            c["ours_assigned"] += 1
        if ours_ambiguous:
            counts["ours_ambiguous"] += 1
            c["ours_ambiguous"] += 1
        if ref_assigned:
            counts["ref_assigned"] += 1
            c["ref_assigned"] += 1
        ref_feature_ids = {r["feature_id"] for r in ref_recs if r["feature_id"]}
        if len(ref_feature_ids) > 1:
            counts["ref_multi_feature_ms2"] += 1
            c["ref_multi_feature_ms2"] += 1
            counts["ref_extra_feature_rows"] += len(ref_feature_ids) - 1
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
            for rr in ref_recs:
                amz, bmz = ours_rec.get("feature_mz"), rr.get("feature_mz")
                art, brt = ours_rec.get("feature_rt_seconds"), rr.get("feature_rt_seconds")
                if amz is None or bmz is None or art is None or brt is None or amz == 0:
                    continue
                if (
                    abs(amz - bmz) * 1e6 / abs(amz) <= args.geometry_mz_ppm
                    and abs(art - brt) <= args.geometry_rt_seconds
                ):
                    same_geometry = True
                    break
                same_geometry = False
            if same_geometry is True:
                counts["same_feature_geometry"] += 1
                c["same_feature_geometry"] += 1
            elif same_geometry is False:
                counts["different_feature_geometry"] += 1
                c["different_feature_geometry"] += 1

        if args.details:
            details.append(
                {
                    "ms2_id": key,
                    "sample_id": sample,
                    "ours_quality": ours_rec["quality"] if ours_rec else "",
                    "ours_feature_id": ours_rec["feature_id"] if ours_rec and ours_rec["feature_id"] else "",
                    "ref_feature_ids": ";".join(r["feature_id"] or "" for r in ref_recs),
                    "ref_candidate_count": len(ref_recs),
                    "status": (
                        "both"
                        if ours_assigned and ref_assigned
                        else "ours_only"
                        if ours_assigned
                        else "ref_only"
                        if ref_assigned
                        else "neither"
                    ),
                    "same_feature_geometry": "" if same_geometry is None else str(same_geometry).lower(),
                }
            )

    counts["common_samples"] = len(common_samples)
    summary = {
        "ours_run": str(args.ours_run),
        "reference": str(args.reference),
        "common_sample_count": len(common_samples),
        "common_samples": common_samples,
        "counts": dict(counts),
        "rates": {
            "ours_assigned_rate": rate(counts["ours_assigned"], counts["union_ms2"]),
            "ref_assigned_rate": rate(counts["ref_assigned"], counts["union_ms2"]),
            "assigned_jaccard": rate(
                counts["both_assigned"],
                counts["both_assigned"] + counts["ours_only"] + counts["ref_only"],
            ),
            "ref_multi_feature_rate": rate(
                counts["ref_multi_feature_ms2"], counts["ref_assigned"]
            ),
            "same_feature_geometry_rate": rate(
                counts["same_feature_geometry"],
                counts["same_feature_geometry"] + counts["different_feature_geometry"],
            ),
        },
        "skipped_reference_rows": dict(skipped),
        "sample_metadata": {s: meta.get(s, {}) for s in common_samples},
        "notes": [
            "Coverage is compared per MS2 scan, not per feature with MS2.",
            "Feature IDs from different tools are not compared directly; geometry is used when both sides provide feature m/z and RT.",
            "CD/tidymass may emit multiple candidate features for one MS2; ref_multi_feature_ms2 counts that explicitly.",
            "The reference table usually contains only assigned scans; 'neither' therefore reflects the union of both tables, not a full no-feature audit.",
        ],
    }

    args.out.mkdir(parents=True, exist_ok=True)
    (args.out / "reference-comparison-summary.json").write_text(
        json.dumps(summary, ensure_ascii=False, indent=2), encoding="utf-8"
    )

    with (args.out / "reference-comparison-by-sample.csv").open(
        "w", newline="", encoding="utf-8-sig"
    ) as fh:
        fields = [
            "sample_id",
            "union_ms2",
            "ours_assigned",
            "ref_assigned",
            "both_assigned",
            "ours_only",
            "ref_only",
            "ours_ambiguous",
            "ref_multi_feature_ms2",
            "same_feature_geometry",
            "different_feature_geometry",
            "ours_assigned_rate",
            "ref_assigned_rate",
            "assigned_jaccard",
        ]
        writer = csv.DictWriter(fh, fieldnames=fields)
        writer.writeheader()
        for sample in common_samples:
            c = per_sample[sample]
            union = c["union_ms2"]
            writer.writerow(
                {
                    "sample_id": sample,
                    "union_ms2": union,
                    "ours_assigned": c["ours_assigned"],
                    "ref_assigned": c["ref_assigned"],
                    "both_assigned": c["both_assigned"],
                    "ours_only": c["ours_only"],
                    "ref_only": c["ref_only"],
                    "ours_ambiguous": c["ours_ambiguous"],
                    "ref_multi_feature_ms2": c["ref_multi_feature_ms2"],
                    "same_feature_geometry": c["same_feature_geometry"],
                    "different_feature_geometry": c["different_feature_geometry"],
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
            writer = csv.DictWriter(fh, fieldnames=list(details[0].keys()) if details else ["ms2_id"])
            writer.writeheader()
            writer.writerows(details)

    print(json.dumps(summary["rates"], indent=2))
    print(f"Wrote {args.out / 'reference-comparison-summary.json'}")
    print(f"Wrote {args.out / 'reference-comparison-by-sample.csv'}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
