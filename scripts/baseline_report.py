#!/usr/bin/env python3
"""Summarize a baseline FeatureFinderMetabo run by polarity/role/group."""

from __future__ import annotations

import argparse
import csv
import json
import statistics
from collections import defaultdict
from pathlib import Path
from typing import Any

PROJECT_ROOT = Path(__file__).resolve().parents[1]


def main() -> int:
    parser = argparse.ArgumentParser(description="Summarize baseline FeatureFinderMetabo feature counts")
    parser.add_argument("--baseline-run", required=True)
    args = parser.parse_args()

    run_dir = Path(args.baseline_run)
    if not run_dir.is_absolute():
        run_dir = PROJECT_ROOT / run_dir
    status = json.loads((run_dir / "baseline-status.json").read_text(encoding="utf-8"))
    config = json.loads((run_dir / "config.used.json").read_text(encoding="utf-8"))
    work_root = Path(config["work_dir"])
    if not work_root.is_absolute():
        work_root = PROJECT_ROOT / work_root
    manifest = json.loads((work_root / "dataset-manifest.json").read_text(encoding="utf-8"))
    meta = {s["sample_id"]: s for s in manifest["samples"]}

    rows: list[dict[str, Any]] = []
    for r in status.get("results", []):
        m = meta.get(r["sample_id"], {})
        rows.append(
            {
                "sample_id": r["sample_id"],
                "polarity": m.get("polarity", r.get("polarity")),
                "role": m.get("role", r.get("role")),
                "group": m.get("group", r.get("group")),
                "tissue": m.get("tissue"),
                "replicate": m.get("replicate"),
                "status": r.get("status"),
                "feature_count": r.get("feature_count"),
                "elapsed_seconds": r.get("elapsed_seconds"),
            }
        )

    def summarize(key_fields: list[str]) -> list[dict[str, Any]]:
        buckets: dict[tuple, list[int]] = defaultdict(list)
        for r in rows:
            if r.get("status") == "succeeded" and r.get("feature_count") is not None:
                buckets[tuple(r.get(k) for k in key_fields)].append(int(r["feature_count"]))
        out = []
        for key, vals in sorted(buckets.items(), key=lambda kv: tuple(str(x) for x in kv[0])):
            out.append(
                {
                    **dict(zip(key_fields, key)),
                    "n": len(vals),
                    "mean": round(statistics.fmean(vals), 1),
                    "median": statistics.median(vals),
                    "min": min(vals),
                    "max": max(vals),
                }
            )
        return out

    by_polarity = summarize(["polarity"])
    by_role = summarize(["polarity", "role"])
    by_group = summarize(["polarity", "group"])

    with (run_dir / "baseline-feature-summary.csv").open("w", newline="", encoding="utf-8-sig") as fh:
        writer = csv.DictWriter(fh, fieldnames=["polarity", "role", "group", "n", "mean", "median", "min", "max"])
        writer.writeheader()
        for r in by_role:
            writer.writerow({"polarity": r["polarity"], "role": r["role"], "group": "", "n": r["n"], "mean": r["mean"], "median": r["median"], "min": r["min"], "max": r["max"]})
        for r in by_group:
            writer.writerow({"polarity": r["polarity"], "role": "", "group": r["group"], "n": r["n"], "mean": r["mean"], "median": r["median"], "min": r["min"], "max": r["max"]})

    md = [
        f"# Baseline FeatureFinderMetabo report: {run_dir.name}",
        "",
        f"- Status: **{status.get('status')}**",
        f"- Samples: {status.get('total')} succeeded {status.get('succeeded')} failed {status.get('failed')}",
        f"- Elapsed: {status.get('elapsed_seconds')} s",
        f"- Params: `{json.dumps(status.get('params'), sort_keys=True)}`",
        "",
        "## By polarity",
        "",
        "| polarity | n | mean | median | min | max |",
        "|---|---:|---:|---:|---:|---:|",
    ]
    for r in by_polarity:
        md.append(f"| {r['polarity']} | {r['n']} | {r['mean']} | {r['median']} | {r['min']} | {r['max']} |")
    md += ["", "## By role", "", "| polarity | role | n | mean | median | min | max |", "|---|---|---:|---:|---:|---:|---:|"]
    for r in by_role:
        md.append(f"| {r['polarity']} | {r['role']} | {r['n']} | {r['mean']} | {r['median']} | {r['min']} | {r['max']} |")
    md += ["", "Feature counts are not an accuracy measure; use QC reproducibility and blank specificity before coverage.", ""]
    (run_dir / "baseline-report.md").write_text("\n".join(md), encoding="utf-8")
    print(json.dumps({"status": status.get("status"), "by_polarity": by_polarity, "by_role": by_role}, ensure_ascii=False, indent=2))
    print(f"Wrote {run_dir / 'baseline-report.md'}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
