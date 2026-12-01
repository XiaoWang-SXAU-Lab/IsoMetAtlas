#!/usr/bin/env python3
"""Run FeatureFinderMetabo on all converted mzML files with the baseline preset.

Internal full-data test helper. Outputs one featureXML per sample and a status
manifest. Does not overwrite an existing run directory.

Example:
  python -X utf8 scripts/openms_baseline.py \
    --config configs/full-c18.json --polarity neg --workers 4 --threads 4
"""

from __future__ import annotations

import argparse
import csv
import json
import sys
import threading
import time
from concurrent.futures import ThreadPoolExecutor, as_completed
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

PROJECT_ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(PROJECT_ROOT / "scripts"))
import openms_tune as tune  # noqa: E402


def now_utc() -> str:
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def write_json(path: Path, data: Any) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_suffix(path.suffix + ".tmp")
    tmp.write_text(json.dumps(data, ensure_ascii=False, indent=2), encoding="utf-8")
    tmp.replace(path)


def main() -> int:
    parser = argparse.ArgumentParser(description="Baseline FeatureFinderMetabo on all converted mzML")
    parser.add_argument("--config", default="configs/full-c18.json")
    parser.add_argument("--polarity", choices=["pos", "neg", "both"], default="both")
    parser.add_argument("--workers", type=int, default=4)
    parser.add_argument("--threads", type=int, default=4)
    parser.add_argument("--run-id", default="")
    args = parser.parse_args()

    config_path = Path(args.config)
    if not config_path.is_absolute():
        config_path = PROJECT_ROOT / config_path
    config = json.loads(config_path.read_text(encoding="utf-8"))
    work_root = Path(config["work_dir"])
    if not work_root.is_absolute():
        work_root = PROJECT_ROOT / work_root
    manifest = json.loads((work_root / "dataset-manifest.json").read_text(encoding="utf-8"))
    params = {k: float(v) for k, v in config["tuning"]["baseline"].items()}
    image = config["openms"]["image"]

    polarities = ["pos", "neg"] if args.polarity == "both" else [args.polarity]
    samples = [s for s in manifest["samples"] if s["polarity"] in polarities and Path(s["mzml_path"]).exists()]
    if not samples:
        print("No converted mzML samples selected.", file=sys.stderr)
        return 2

    run_id = args.run_id or f"baseline-{args.polarity}-{datetime.now().strftime('%Y%m%d-%H%M%S')}"
    run_dir = work_root / "baseline" / run_id
    if run_dir.exists() and any(run_dir.iterdir()):
        print(f"ERROR: baseline run exists: {run_dir}", file=sys.stderr)
        return 2
    run_dir.mkdir(parents=True, exist_ok=True)
    (run_dir / "STATUS").write_text("running\n", encoding="utf-8")
    write_json(run_dir / "config.used.json", config)

    status: dict[str, Any] = {
        "status": "running",
        "started_at": now_utc(),
        "run_id": run_id,
        "polarity": args.polarity,
        "image": image,
        "params": params,
        "workers": args.workers,
        "threads": args.threads,
        "total": len(samples),
        "completed": 0,
        "succeeded": 0,
        "failed": 0,
        "results": [],
    }
    status_path = run_dir / "baseline-status.json"
    write_json(status_path, status)
    lock = threading.Lock()

    def run_one(sample: dict[str, Any]) -> dict[str, Any]:
        (run_dir / sample["polarity"] / "features").mkdir(parents=True, exist_ok=True)
        out_rel = f"baseline/{run_id}/{sample['polarity']}/features/{sample['normalized_id']}.featureXML"
        log_path = run_dir / "logs" / f"featurefinder-{sample['polarity']}-{sample['normalized_id']}.log"
        res = tune.run_one_featurefinder(
            image,
            work_root,
            sample["polarity"],
            sample,
            out_rel,
            params,
            args.threads,
            log_path,
        )
        res["sample_id"] = sample["sample_id"]
        if res["exit_code"] == 0:
            feats = tune.parse_features(work_root / out_rel)
            res["feature_count"] = len(feats)
            res["status"] = "succeeded"
        else:
            res["status"] = "failed"
        return res

    started = time.time()
    try:
        with ThreadPoolExecutor(max_workers=max(1, args.workers)) as pool:
            futures = {pool.submit(run_one, s): s for s in samples}
            for fut in as_completed(futures):
                res = fut.result()
                with lock:
                    status["results"].append(res)
                    status["completed"] += 1
                    if res["status"] == "succeeded":
                        status["succeeded"] += 1
                    else:
                        status["failed"] += 1
                    write_json(status_path, status)
                    print(
                        f"[{status['completed']}/{status['total']}] {res['sample_id']}: "
                        f"{res['status']} features={res.get('feature_count')} {res.get('elapsed_seconds')}s",
                        flush=True,
                    )
    except Exception as exc:  # noqa: BLE001
        status["status"] = "failed"
        status["error"] = str(exc)
        status["finished_at"] = now_utc()
        write_json(status_path, status)
        raise

    status["status"] = "succeeded" if not status["failed"] else "succeeded_with_failures"
    status["finished_at"] = now_utc()
    status["elapsed_seconds"] = round(time.time() - started, 3)
    write_json(status_path, status)
    csv_path = run_dir / "baseline-feature-counts.csv"
    with csv_path.open("w", newline="", encoding="utf-8-sig") as fh:
        writer = csv.writer(fh)
        writer.writerow(["sample_id", "polarity", "role", "group", "status", "feature_count", "elapsed_seconds", "log"])
        for r in status["results"]:
            writer.writerow([r["sample_id"], r.get("polarity"), r.get("role"), r.get("group"), r["status"], r.get("feature_count"), r.get("elapsed_seconds"), r.get("log")])
    (run_dir / "STATUS").write_text(status["status"] + "\n", encoding="utf-8")
    print(json.dumps({k: status[k] for k in ("status", "total", "succeeded", "failed", "elapsed_seconds")}, indent=2))
    print(f"Wrote {status_path}")
    print(f"Wrote {csv_path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
