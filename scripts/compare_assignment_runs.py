#!/usr/bin/env python3
"""Compare two IsoMetAtlas assignment runs at the MS2-scan level.

The comparison is keyed by ``ms2_id`` (``<sample_id>|scan=<index>``), not by
"number of features with MS2". A feature may own several MS2 scans; a scan has
at most one best-owner feature. This is the correct unit for comparing DDA
MS1-MS2 association coverage between OpenMS/Rust and another tool.

Two OpenMS feature tables (baseline vs tuned) do not share stable feature IDs,
so feature identity is compared by precursor/feature geometry when both runs
assigned the same scan: |delta m/z| <= --geometry-mz-ppm and
|delta RT| <= --geometry-rt-seconds.

Example:
  python -X utf8 scripts/compare_assignment_runs.py \
    --run-a work/full-c18/engine-batch-baseline-001 \
    --run-b work/full-c18/engine-batch-tuned-neg-001 \
    --label-a baseline --label-b tuned-neg \
    --out work/full-c18/compare-baseline-tuned-neg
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
    "no_feature": 3,
    "no_precursor": 4,
}


def load_run(run_dir: Path) -> tuple[dict[str, dict[str, Any]], dict[str, dict[str, Any]]]:
    """Return (ms2 records, sample metadata) keyed by ms2_id / sample_id."""
    records: dict[str, dict[str, Any]] = {}
    sample_meta: dict[str, dict[str, Any]] = {}

    summary_path = run_dir / "batch-summary.json"
    if summary_path.exists():
        summary = json.loads(summary_path.read_text(encoding="utf-8"))
        for s in summary.get("samples", []):
            sample_meta[s["sample_id"]] = s

    assignment_files = sorted(run_dir.glob("**/*.assignments.csv"))
    if not assignment_files:
        raise SystemExit(f"No *.assignments.csv found under {run_dir}")

    for path in assignment_files:
        with path.open("r", newline="", encoding="utf-8-sig") as fh:
            reader = csv.DictReader(fh)
            fields = list(reader.fieldnames or [])
            for required in ("ms2_id", "sample_id", "best_owner", "assignment_quality"):
                if required not in fields:
                    raise SystemExit(f"{path}: missing required column {required!r}")
            for row_number, row in enumerate(reader, start=2):
                raw_id = (row.get("ms2_id") or "").strip()
                if not raw_id:
                    raise SystemExit(f"{path}:{row_number}: empty ms2_id")
                if "|scan=" not in raw_id:
                    raise SystemExit(
                        f"{path}:{row_number}: ms2_id {raw_id!r} is not "
                        "<sample>|scan=<int>"
                    )
                key_sample, scan_text = raw_id.split("|scan=", 1)
                if not key_sample or not scan_text.strip().isdigit():
                    raise SystemExit(
                        f"{path}:{row_number}: invalid ms2_id {raw_id!r}"
                    )
                sample_id = (row.get("sample_id") or "").strip()
                if not sample_id:
                    raise SystemExit(f"{path}:{row_number}: empty sample_id")
                if sample_id != key_sample.strip():
                    raise SystemExit(
                        f"{path}:{row_number}: ms2_id sample {key_sample!r} "
                        f"does not match sample_id {sample_id!r}"
                    )
                # Normalize leading zeros so both runs use the same key.
                ms2_id = f"{sample_id}|scan={int(scan_text)}"
                quality = (row.get("assignment_quality") or "").strip()
                best_owner = (row.get("best_owner") or "").strip().lower() in {
                    "1",
                    "true",
                    "yes",
                    "y",
                }
                rank = QUALITY_ORDER.get(quality, 99)
                rec = records.get(ms2_id)
                if rec is None:
                    records[ms2_id] = {
                        "ms2_id": ms2_id,
                        "sample_id": sample_id,
                        "quality": quality,
                        "quality_rank": rank,
                        "assigned": best_owner,
                        "feature_id": (row.get("feature_id") or "").strip() or None,
                        "feature_mz": _float(row.get("feature_mz")),
                        "feature_rt_seconds": _float(row.get("feature_rt_seconds")),
                        "precursor_mz": _float(row.get("precursor_mz")),
                        "ms2_rt_seconds": _float(row.get("ms2_rt_seconds")),
                    }
                elif best_owner:
                    if rec["assigned"]:
                        raise SystemExit(
                            f"{path}:{row_number}: multiple best_owner rows for "
                            f"{ms2_id}"
                        )
                    rec.update(
                        {
                            "quality": quality,
                            "quality_rank": rank,
                            "assigned": True,
                            "feature_id": (row.get("feature_id") or "").strip() or None,
                            "feature_mz": _float(row.get("feature_mz")),
                            "feature_rt_seconds": _float(row.get("feature_rt_seconds")),
                        }
                    )
                elif not rec["assigned"] and rank < rec["quality_rank"]:
                    rec.update(
                        {
                            "quality": quality,
                            "quality_rank": rank,
                            "feature_id": (row.get("feature_id") or "").strip() or None,
                            "feature_mz": _float(row.get("feature_mz")),
                            "feature_rt_seconds": _float(row.get("feature_rt_seconds")),
                        }
                    )
    return records, sample_meta


def _float(value: str | None) -> float | None:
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


def geometry_match(a: dict[str, Any], b: dict[str, Any], mz_ppm: float, rt_seconds: float) -> bool | None:
    amz, bmz = a.get("feature_mz"), b.get("feature_mz")
    art, brt = a.get("feature_rt_seconds"), b.get("feature_rt_seconds")
    if amz is None or bmz is None or art is None or brt is None:
        return None
    if amz == 0.0:
        return None
    return abs(amz - bmz) * 1e6 / abs(amz) <= mz_ppm and abs(art - brt) <= rt_seconds


def rate(num: int, den: int) -> float:
    return round(num / den, 6) if den else 0.0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run-a", required=True, type=Path, help="Batch run directory A")
    parser.add_argument("--run-b", required=True, type=Path, help="Batch run directory B")
    parser.add_argument("--label-a", default="A")
    parser.add_argument("--label-b", default="B")
    parser.add_argument("--out", required=True, type=Path)
    parser.add_argument("--geometry-mz-ppm", type=float, default=10.0)
    parser.add_argument("--geometry-rt-seconds", type=float, default=2.0)
    parser.add_argument("--details", action="store_true", help="Write per-MS2 comparison rows")
    args = parser.parse_args()

    records_a, meta_a = load_run(args.run_a)
    records_b, meta_b = load_run(args.run_b)
    if not records_a or not records_b:
        raise SystemExit("One of the runs has no assignment records")

    samples_a = {r["sample_id"] for r in records_a.values() if r["sample_id"]}
    samples_b = {r["sample_id"] for r in records_b.values() if r["sample_id"]}
    common_samples = sorted(samples_a & samples_b)
    if not common_samples:
        raise SystemExit(
            "No common sample_id values between runs; compare runs over the same mzML files"
        )

    ids_a = {k for k, r in records_a.items() if r["sample_id"] in common_samples}
    ids_b = {k for k, r in records_b.items() if r["sample_id"] in common_samples}
    common_ids = ids_a & ids_b
    only_a = ids_a - ids_b
    only_b = ids_b - ids_a

    counts = Counter()
    quality_pairs: Counter[tuple[str, str]] = Counter()
    per_sample: dict[str, Counter[str]] = defaultdict(Counter)
    detail_rows: list[dict[str, Any]] = []

    for ms2_id in sorted(common_ids):
        a = records_a[ms2_id]
        b = records_b[ms2_id]
        sample_id = a["sample_id"]
        c = per_sample[sample_id]
        c["common_ms2"] += 1
        counts["common_ms2"] += 1

        if a["assigned"] and b["assigned"]:
            counts["both_assigned"] += 1
            c["both_assigned"] += 1
            geo = geometry_match(a, b, args.geometry_mz_ppm, args.geometry_rt_seconds)
            if geo is True:
                counts["same_feature_geometry"] += 1
                c["same_feature_geometry"] += 1
            elif geo is False:
                counts["different_feature_geometry"] += 1
                c["different_feature_geometry"] += 1
            else:
                counts["feature_geometry_unknown"] += 1
        elif a["assigned"]:
            counts["a_only_assigned"] += 1
            c["a_only_assigned"] += 1
        elif b["assigned"]:
            counts["b_only_assigned"] += 1
            c["b_only_assigned"] += 1
        else:
            counts["neither_assigned"] += 1
            c["neither_assigned"] += 1

        if a["quality"] == "ambiguous":
            counts["a_ambiguous"] += 1
            c["a_ambiguous"] += 1
        if b["quality"] == "ambiguous":
            counts["b_ambiguous"] += 1
            c["b_ambiguous"] += 1
        quality_pairs[(a["quality"], b["quality"])] += 1

        if args.details:
            detail_rows.append(
                {
                    "ms2_id": ms2_id,
                    "sample_id": sample_id,
                    f"quality_{args.label_a}": a["quality"],
                    f"quality_{args.label_b}": b["quality"],
                    f"feature_{args.label_a}": a["feature_id"] or "",
                    f"feature_{args.label_b}": b["feature_id"] or "",
                    f"feature_mz_{args.label_a}": a["feature_mz"] if a["feature_mz"] is not None else "",
                    f"feature_mz_{args.label_b}": b["feature_mz"] if b["feature_mz"] is not None else "",
                    "status": (
                        "both"
                        if a["assigned"] and b["assigned"]
                        else "a_only"
                        if a["assigned"]
                        else "b_only"
                        if b["assigned"]
                        else "neither"
                    ),
                }
            )

    counts["only_a_ms2"] = len(only_a)
    counts["only_b_ms2"] = len(only_b)
    counts["total_a_common_samples"] = len(ids_a)
    counts["total_b_common_samples"] = len(ids_b)
    counts["common_samples"] = len(common_samples)
    counts["a_assigned"] = counts["both_assigned"] + counts["a_only_assigned"]
    counts["b_assigned"] = counts["both_assigned"] + counts["b_only_assigned"]
    counts["union_assigned"] = (
        counts["both_assigned"] + counts["a_only_assigned"] + counts["b_only_assigned"]
    )
    counts["intersection_assigned"] = counts["both_assigned"]

    summary = {
        "run_a": str(args.run_a),
        "run_b": str(args.run_b),
        "label_a": args.label_a,
        "label_b": args.label_b,
        "common_sample_count": len(common_samples),
        "common_samples": common_samples,
        "denominator_common_ms2": counts["common_ms2"],
        "counts": dict(counts),
        "rates": {
            f"assigned_rate_{args.label_a}": rate(counts["a_assigned"], counts["common_ms2"]),
            f"assigned_rate_{args.label_b}": rate(counts["b_assigned"], counts["common_ms2"]),
            "assigned_jaccard": rate(
                counts["intersection_assigned"], counts["union_assigned"]
            ),
            "same_feature_geometry_rate": rate(
                counts["same_feature_geometry"],
                counts["same_feature_geometry"] + counts["different_feature_geometry"],
            ),
        },
        "quality_transitions": [
            {"from": a, "to": b, "count": n}
            for (a, b), n in sorted(quality_pairs.items(), key=lambda x: (-x[1], x[0]))
        ],
        "geometry_tolerance": {
            "mz_ppm": args.geometry_mz_ppm,
            "rt_seconds": args.geometry_rt_seconds,
        },
        "sample_metadata": {
            "a": {s: meta_a.get(s, {}) for s in common_samples},
            "b": {s: meta_b.get(s, {}) for s in common_samples},
        },
        "notes": [
            "Comparison unit is one MS2 scan, not one feature.",
            "Feature IDs are not stable across OpenMS feature tables; geometry is used instead.",
            "only_a_ms2/only_b_ms2 count scans present in one run's mzML-derived table but not the other.",
        ],
    }

    args.out.mkdir(parents=True, exist_ok=True)
    (args.out / "comparison-summary.json").write_text(
        json.dumps(summary, ensure_ascii=False, indent=2), encoding="utf-8"
    )

    by_sample_path = args.out / "comparison-by-sample.csv"
    with by_sample_path.open("w", newline="", encoding="utf-8-sig") as fh:
        fields = [
            "sample_id",
            "common_ms2",
            "both_assigned",
            "a_only_assigned",
            "b_only_assigned",
            "neither_assigned",
            "a_ambiguous",
            "b_ambiguous",
            "same_feature_geometry",
            "different_feature_geometry",
            f"assigned_rate_{args.label_a}",
            f"assigned_rate_{args.label_b}",
            "assigned_jaccard",
        ]
        writer = csv.DictWriter(fh, fieldnames=fields)
        writer.writeheader()
        for sample_id in common_samples:
            c = per_sample[sample_id]
            common = c["common_ms2"]
            a_assigned = c["both_assigned"] + c["a_only_assigned"]
            b_assigned = c["both_assigned"] + c["b_only_assigned"]
            union = c["both_assigned"] + c["a_only_assigned"] + c["b_only_assigned"]
            writer.writerow(
                {
                    "sample_id": sample_id,
                    "common_ms2": common,
                    "both_assigned": c["both_assigned"],
                    "a_only_assigned": c["a_only_assigned"],
                    "b_only_assigned": c["b_only_assigned"],
                    "neither_assigned": c["neither_assigned"],
                    "a_ambiguous": c["a_ambiguous"],
                    "b_ambiguous": c["b_ambiguous"],
                    "same_feature_geometry": c["same_feature_geometry"],
                    "different_feature_geometry": c["different_feature_geometry"],
                    f"assigned_rate_{args.label_a}": rate(a_assigned, common),
                    f"assigned_rate_{args.label_b}": rate(b_assigned, common),
                    "assigned_jaccard": rate(c["both_assigned"], union),
                }
            )

    if args.details:
        details_path = args.out / "comparison-ms2.csv"
        with details_path.open("w", newline="", encoding="utf-8-sig") as fh:
            writer = csv.DictWriter(fh, fieldnames=list(detail_rows[0].keys()) if detail_rows else ["ms2_id"])
            writer.writeheader()
            writer.writerows(detail_rows)

    print(json.dumps(summary["rates"], indent=2))
    print(f"Wrote {args.out / 'comparison-summary.json'}")
    print(f"Wrote {by_sample_path}")
    if args.details:
        print(f"Wrote {args.out / 'comparison-ms2.csv'}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
