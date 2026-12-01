#!/usr/bin/env python3
"""Inventory a Thermo RAW dataset and write a sample manifest.

Example:
  python -X utf8 scripts/dataset_inventory.py \
    --raw-root "D:/BaiduNetdiskDownload/C18 banjixing" \
    --work-dir work/full-c18
"""

from __future__ import annotations

import argparse
import csv
import json
import re
from collections import Counter
from pathlib import Path
from typing import Any

PROJECT_ROOT = Path(__file__).resolve().parents[1]


def classify(stem: str, polarity: str) -> dict[str, Any]:
    s = stem.strip()
    low = s.lower()
    sample: dict[str, Any] = {
        "sample_id": f"{polarity}:{s}",
        "polarity": polarity,
        "raw_stem": s,
    }
    if low.startswith("qc"):
        digits = re.sub(r"\D", "", s)
        sample.update(role="qc", group="QC", replicate=int(digits) if digits else None)
    elif low.startswith("bk"):
        sample.update(role="blank", group="Blank", replicate=int(re.sub(r"\D", "", s) or 0))
    elif low.startswith("is"):
        sample.update(role="internal_standard", group="IS", replicate=None)
    elif low.startswith("soybean-c12-"):
        m = re.match(r"soybean-c12-(leaf|root|stem)-(\d+)$", low)
        sample.update(
            role="mock",
            group="C12",
            tissue=m.group(1) if m else None,
            replicate=int(m.group(2)) if m else None,
        )
    elif low.startswith("soybean-c13-"):
        m = re.match(r"soybean-c13-(leaf|root|stem)-(\d+)$", low)
        sample.update(
            role="label",
            group="C13",
            tissue=m.group(1) if m else None,
            replicate=int(m.group(2)) if m else None,
        )
    else:
        sample.update(role="unknown", group="unknown", replicate=None)
    sample["normalized_id"] = normalize_id(sample)
    sample["sample_id"] = f"{polarity}:{sample['normalized_id']}"
    return sample


def normalize_id(sample: dict[str, Any]) -> str:
    s = sample["raw_stem"]
    low = s.lower()
    if low.startswith("bk"):
        digits = re.sub(r"\D", "", s)
        return f"BK_{int(digits):02d}" if digits else "BK"
    if low.startswith("qc"):
        digits = re.sub(r"\D", "", s)
        return f"QC_{int(digits):02d}" if digits else "QC"
    if low.startswith("is"):
        return s.upper()
    return s


def main() -> int:
    parser = argparse.ArgumentParser(description="Inventory Thermo RAW dataset")
    parser.add_argument("--raw-root", required=True)
    parser.add_argument("--work-dir", default="work/full-c18")
    parser.add_argument("--dataset-id", default="")
    args = parser.parse_args()

    raw_root = Path(args.raw_root).resolve()
    work_dir = Path(args.work_dir)
    if not work_dir.is_absolute():
        work_dir = PROJECT_ROOT / work_dir
    work_dir.mkdir(parents=True, exist_ok=True)

    samples: list[dict[str, Any]] = []
    for pol in ("pos", "neg"):
        folder = raw_root / pol
        if not folder.exists():
            continue
        for raw in sorted(folder.glob("*.raw")):
            s = classify(raw.stem, pol)
            s["raw_path"] = str(raw)
            s["raw_rel"] = f"{pol}/{raw.name}"
            s["raw_bytes"] = raw.stat().st_size
            s["mzml_rel"] = f"mzml/{pol}/{s['normalized_id']}.mzML"
            s["mzml_path"] = str(work_dir / s["mzml_rel"])
            samples.append(s)

    # duplicate check within polarity
    seen = Counter((s["polarity"], s["normalized_id"]) for s in samples)
    dups = {k: v for k, v in seen.items() if v > 1}
    if dups:
        raise SystemExit(f"duplicate normalized IDs: {dups}")

    summary: dict[str, Any] = {
        "raw_files": len(samples),
        "raw_bytes": sum(s["raw_bytes"] for s in samples),
        "by_polarity": {},
        "by_role": {},
        "by_group": {},
    }
    for key in ("polarity", "role", "group"):
        c = Counter(s[key] for s in samples)
        summary[f"by_{key}"] = dict(sorted(c.items()))

    dataset = {
        "dataset_id": args.dataset_id or raw_root.name.replace(" ", "-"),
        "raw_root": str(raw_root),
        "work_dir": str(work_dir),
        "samples": samples,
        "summary": summary,
    }
    out_json = work_dir / "dataset-manifest.json"
    out_json.write_text(json.dumps(dataset, ensure_ascii=False, indent=2), encoding="utf-8")

    out_csv = work_dir / "dataset-samples.csv"
    with out_csv.open("w", newline="", encoding="utf-8-sig") as fh:
        writer = csv.writer(fh)
        writer.writerow(
            ["sample_id", "normalized_id", "polarity", "role", "group", "tissue", "replicate", "raw_rel", "raw_bytes", "mzml_rel"]
        )
        for s in samples:
            writer.writerow(
                [s["sample_id"], s["normalized_id"], s["polarity"], s["role"], s["group"], s.get("tissue"), s.get("replicate"), s["raw_rel"], s["raw_bytes"], s["mzml_rel"]]
            )

    print(json.dumps(summary, ensure_ascii=False, indent=2))
    print(f"Wrote {out_json}")
    print(f"Wrote {out_csv}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
