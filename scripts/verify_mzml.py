#!/usr/bin/env python3
"""Verify converted mzML files: centroid, MS levels, MS2 precursor metadata,
RT units and software identity.

Usage:
  python -X utf8 scripts/verify_mzml.py \
    --manifest work/full-c18/dataset-manifest.json
"""

from __future__ import annotations

import argparse
import csv
import json
import re
from pathlib import Path
from typing import Any

PROJECT_ROOT = Path(__file__).resolve().parents[1]


def parse_mzml(path: Path) -> dict[str, Any]:
    text = path.read_text(encoding="utf-8", errors="ignore")
    software = re.search(r'<software id="([^"]+)"\s+version="([^"]+)"', text)
    rt_units = sorted(set(re.findall(r'name="scan start time"[^>]*unitName="([^"]+)"', text)))
    if not rt_units:
        rt_units = sorted(set(re.findall(r'unitName="([^"]+)"[^>]*name="scan start time"', text)))
    ms1 = ms2 = 0
    for tag in re.findall(r"<cvParam[^>]*>", text):
        if 'name="ms level"' not in tag:
            continue
        m = re.search(r'value="(\d+)"', tag)
        if not m:
            continue
        level = m.group(1)
        if level == "1":
            ms1 += 1
        elif level == "2":
            ms2 += 1
    selected = re.findall(r'name="selected ion m/z"[^>]*value="([0-9.eE+-]+)"', text)
    if not selected:
        selected = re.findall(r'value="([0-9.eE+-]+)"[^>]*name="selected ion m/z"', text)
    precursor_unique = len(set(round(float(x), 4) for x in selected))
    centroid = 'name="centroid spectrum"' in text
    profile = 'name="profile spectrum"' in text
    return {
        "bytes": path.stat().st_size,
        "software": software.group(1) if software else None,
        "software_version": software.group(2) if software else None,
        "centroid": centroid,
        "profile": profile,
        "ms1": ms1,
        "ms2": ms2,
        "selected_ion_count": len(selected),
        "precursor_unique": precursor_unique,
        "rt_units": ";".join(rt_units),
    }


def main() -> int:
    parser = argparse.ArgumentParser(description="Verify converted mzML files")
    parser.add_argument("--manifest", default="work/full-c18/dataset-manifest.json")
    parser.add_argument("--out-dir", default="")
    args = parser.parse_args()

    manifest_path = Path(args.manifest)
    if not manifest_path.is_absolute():
        manifest_path = PROJECT_ROOT / manifest_path
    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    work_dir = Path(manifest["work_dir"])
    if not work_dir.is_absolute():
        work_dir = PROJECT_ROOT / work_dir
    out_dir = Path(args.out_dir) if args.out_dir else work_dir
    if not out_dir.is_absolute():
        out_dir = PROJECT_ROOT / out_dir
    out_dir.mkdir(parents=True, exist_ok=True)

    rows: list[dict[str, Any]] = []
    for sample in manifest["samples"]:
        path = Path(sample["mzml_path"])
        if not path.is_absolute():
            path = PROJECT_ROOT / path
        row: dict[str, Any] = {
            "sample_id": sample["sample_id"],
            "polarity": sample["polarity"],
            "role": sample["role"],
            "group": sample["group"],
            "path": str(path),
            "exists": path.exists(),
        }
        if path.exists():
            try:
                row.update(parse_mzml(path))
            except Exception as exc:  # noqa: BLE001
                row["error"] = str(exc)
        else:
            row["error"] = "missing"
        if row.get("exists") and row.get("ms2", 0) > 0:
            row["status"] = "ok"
        elif row.get("exists"):
            row["status"] = "warn_no_ms2"
        else:
            row["status"] = "missing"
        if row.get("profile"):
            row["status"] = "warn_profile"
        rows.append(row)

    csv_path = out_dir / "mzml-qc.csv"
    with csv_path.open("w", newline="", encoding="utf-8-sig") as fh:
        fields = [
            "sample_id", "polarity", "role", "group", "status", "bytes", "software", "software_version",
            "centroid", "profile", "ms1", "ms2", "selected_ion_count", "precursor_unique", "rt_units", "path", "error",
        ]
        writer = csv.DictWriter(fh, fieldnames=fields, extrasaction="ignore")
        writer.writeheader()
        writer.writerows(rows)

    summary = {
        "total": len(rows),
        "ok": sum(1 for r in rows if r.get("status") == "ok"),
        "warn_no_ms2": sum(1 for r in rows if r.get("status") == "warn_no_ms2"),
        "warn_profile": sum(1 for r in rows if r.get("status") == "warn_profile"),
        "missing": sum(1 for r in rows if r.get("status") == "missing"),
        "by_polarity": {},
        "by_role": {},
    }
    for key in ("polarity", "role"):
        counts: dict[str, int] = {}
        for r in rows:
            counts[str(r.get(key))] = counts.get(str(r.get(key)), 0) + 1
        summary[f"by_{key}"] = counts
    (out_dir / "mzml-qc-summary.json").write_text(json.dumps(summary, ensure_ascii=False, indent=2), encoding="utf-8")
    print(json.dumps(summary, ensure_ascii=False, indent=2))
    print(f"Wrote {csv_path}")
    print(f"Wrote {out_dir / 'mzml-qc-summary.json'}")
    return 0 if summary["ok"] > 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
