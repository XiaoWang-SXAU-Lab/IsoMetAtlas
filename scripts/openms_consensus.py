#!/usr/bin/env python3
"""Build a per-polarity consensus from a baseline FeatureFinderMetabo run.

Blank samples are excluded from the biological consensus. The consensus is a
descriptive full-data test, not a validated feature table.

Example:
  python -X utf8 scripts/openms_consensus.py \
    --baseline-run work/full-c18/baseline/baseline-both-001 \
    --polarity neg --threads 8
"""

from __future__ import annotations

import argparse
import collections
import csv
import json
import subprocess
import sys
import time
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

PROJECT_ROOT = Path(__file__).resolve().parents[1]


def now_utc() -> str:
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def write_json(path: Path, data: Any) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_suffix(path.suffix + ".tmp")
    tmp.write_text(json.dumps(data, ensure_ascii=False, indent=2), encoding="utf-8")
    tmp.replace(path)


def run_cmd(cmd: list[str], log: Path) -> dict[str, Any]:
    log.parent.mkdir(parents=True, exist_ok=True)
    started = time.time()
    with log.open("w", encoding="utf-8") as fh:
        fh.write(" ".join(cmd) + "\n\n")
        fh.flush()
        proc = subprocess.run(cmd, stdout=fh, stderr=subprocess.STDOUT, check=False)
    return {"command": cmd, "exit_code": proc.returncode, "elapsed_seconds": round(time.time() - started, 3), "log": str(log)}


def consensus_stats(tsv: Path) -> dict[str, Any]:
    lines = tsv.read_text(encoding="utf-8-sig").splitlines()
    header = None
    rows: list[list[str]] = []
    for line in lines:
        if line.startswith("#CONSENSUS\t"):
            header = line.lstrip("#").split("\t")
        elif line.startswith("CONSENSUS\t"):
            rows.append(line.split("\t"))
    if header is None:
        return {"rows": 0, "sizes": {}, "present": {}}
    idx = {name: i for i, name in enumerate(header)}
    intensity_cols = sorted(
        [(int(name.split("_")[1]), name) for name in header if name.startswith("intensity_") and name.split("_")[1].isdigit()],
        key=lambda x: x[0],
    )
    sizes: collections.Counter[int] = collections.Counter()
    present: collections.Counter[int] = collections.Counter()
    for row in rows:
        n = 0
        for sample_index, name in intensity_cols:
            i = idx[name]
            if i < len(row) and row[i].strip().lower() not in ("", "nan", "na"):
                n += 1
                present[sample_index] += 1
        sizes[n] += 1
    return {
        "rows": len(rows),
        "sizes": dict(sorted(sizes.items())),
        "present": dict(sorted(present.items())),
        "samples": [name for _, name in intensity_cols],
    }


def main() -> int:
    parser = argparse.ArgumentParser(description="Per-polarity OpenMS consensus from a baseline run")
    parser.add_argument("--baseline-run", required=True)
    parser.add_argument("--polarity", choices=["pos", "neg"], required=True)
    parser.add_argument("--threads", type=int, default=8)
    parser.add_argument("--run-id", default="")
    parser.add_argument("--image", default="quay.io/biocontainers/openms:3.6.0--hc52dbad_0")
    args = parser.parse_args()

    baseline_run = Path(args.baseline_run)
    if not baseline_run.is_absolute():
        baseline_run = PROJECT_ROOT / baseline_run
    status = json.loads((baseline_run / "baseline-status.json").read_text(encoding="utf-8"))
    config = json.loads((baseline_run / "config.used.json").read_text(encoding="utf-8"))
    work_root = Path(config["work_dir"])
    if not work_root.is_absolute():
        work_root = PROJECT_ROOT / work_root
    manifest = json.loads((work_root / "dataset-manifest.json").read_text(encoding="utf-8"))
    sample_meta = {s["sample_id"]: s for s in manifest["samples"]}

    # select non-blank samples with successful featureXML
    selected = []
    for r in status.get("results", []):
        if r.get("status") != "succeeded":
            continue
        meta = sample_meta.get(r["sample_id"])
        if meta is None or meta["polarity"] != args.polarity or meta["role"] == "blank":
            continue
        feature = baseline_run / args.polarity / "features" / f"{meta['normalized_id']}.featureXML"
        if feature.exists():
            selected.append((meta, feature))
    if len(selected) < 2:
        print(f"Not enough featureXML for {args.polarity}: {len(selected)}", file=sys.stderr)
        return 2

    run_id = args.run_id or f"consensus-{args.polarity}-{datetime.now().strftime('%Y%m%d-%H%M%S')}"
    run_dir = work_root / "consensus" / run_id
    if run_dir.exists() and any(run_dir.iterdir()):
        print(f"ERROR: consensus run exists: {run_dir}", file=sys.stderr)
        return 2
    run_dir.mkdir(parents=True, exist_ok=True)
    (run_dir / "STATUS").write_text("running\n", encoding="utf-8")

    inputs = [f"/work/{p.relative_to(work_root).as_posix()}" for _, p in selected]
    consensus_rel = f"consensus/{run_id}/{args.polarity}.consensusXML"
    tsv_rel = f"consensus/{run_id}/{args.polarity}.tsv"
    base = ["docker", "run", "--rm", "-v", f"{work_root.as_posix()}:/work", args.image]
    link_cmd = base + [
        "FeatureLinkerUnlabeledKD",
        "-in",
        *inputs,
        "-out",
        f"/work/{consensus_rel}",
        "-threads",
        str(args.threads),
    ]
    export_cmd = base + [
        "TextExporter",
        "-in",
        f"/work/{consensus_rel}",
        "-out",
        f"/work/{tsv_rel}",
    ]

    steps = []
    try:
        steps.append(run_cmd(link_cmd, run_dir / "logs" / "link.log"))
        if steps[-1]["exit_code"] != 0:
            raise RuntimeError(f"FeatureLinkerUnlabeledKD failed; see {steps[-1]['log']}")
        steps.append(run_cmd(export_cmd, run_dir / "logs" / "export.log"))
        if steps[-1]["exit_code"] != 0:
            raise RuntimeError(f"TextExporter failed; see {steps[-1]['log']}")
    except Exception as exc:  # noqa: BLE001
        write_json(run_dir / "consensus-status.json", {"status": "failed", "error": str(exc), "steps": steps})
        (run_dir / "STATUS").write_text("failed\n", encoding="utf-8")
        raise

    stats = consensus_stats(work_root / tsv_rel)
    summary = {
        "status": "succeeded",
        "run_id": run_id,
        "polarity": args.polarity,
        "inputs": [m["sample_id"] for m, _ in selected],
        "input_count": len(selected),
        "consensus_rows": stats["rows"],
        "sizes": stats["sizes"],
        "present": stats["present"],
        "steps": steps,
        "notes": [
            "Blanks excluded.",
            "Descriptive pilot consensus; not a validated feature table.",
            "No alignment step; FeatureLinkerUnlabeledKD internal RT transform is used.",
        ],
    }
    write_json(run_dir / "consensus-status.json", summary)
    write_json(run_dir / "consensus-summary.json", stats)
    with (run_dir / "consensus-sizes.csv").open("w", newline="", encoding="utf-8") as fh:
        writer = csv.writer(fh)
        writer.writerow(["present_in_n_samples", "features"])
        for k, v in sorted(stats["sizes"].items()):
            writer.writerow([k, v])
    (run_dir / "STATUS").write_text("succeeded\n", encoding="utf-8")
    print(json.dumps({k: summary[k] for k in ("status", "polarity", "input_count", "consensus_rows", "sizes")}, ensure_ascii=False, indent=2))
    print(f"Wrote {run_dir / 'consensus-status.json'}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
