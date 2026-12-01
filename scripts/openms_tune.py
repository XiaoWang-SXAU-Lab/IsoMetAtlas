#!/usr/bin/env python3
"""Deterministic OpenMS FeatureFinderMetabo parameter tuning.

The LLM does not decide which parameters pass. This script computes:

- QC reproducibility (detection rate, complete-feature fraction, RT/m/z CV)
- blank specificity (blank match fraction, high-ratio fraction)
- coverage (median feature count)
- runtime

and ranks parameter sets with a configurable composite score.

Example:
  python -X utf8 scripts/openms_tune.py \
    --config configs/full-c18.json --run-id tune-neg-001 --trial-workers 2
"""

from __future__ import annotations

import argparse
import bisect
import csv
import json
import math
import statistics
import subprocess
import sys
import time
import xml.etree.ElementTree as ET
from concurrent.futures import ThreadPoolExecutor, as_completed
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

PROJECT_ROOT = Path(__file__).resolve().parents[1]

PARAM_PATHS = {
    "noise_threshold_int": "algorithm:common:noise_threshold_int",
    "chrom_fwhm": "algorithm:common:chrom_fwhm",
    "chrom_peak_snr": "algorithm:common:chrom_peak_snr",
    "mass_error_ppm": "algorithm:mtd:mass_error_ppm",
    "min_trace_length": "algorithm:common:min_trace_length",
    "min_sample_rate": "algorithm:common:min_sample_rate",
}

DEFAULT_GRID = {
    "noise_threshold_int": [500, 5000, 20000, 100000],
    "chrom_fwhm": [3.0, 5.0, 8.0, 12.0],
    "chrom_peak_snr": [3.0, 10.0, 50.0],
    "mass_error_ppm": [5.0, 10.0, 20.0],
}


def now_utc() -> str:
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def write_json(path: Path, data: Any) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_suffix(path.suffix + ".tmp")
    tmp.write_text(json.dumps(data, ensure_ascii=False, indent=2), encoding="utf-8")
    tmp.replace(path)


def parse_features(path: Path) -> list[dict[str, float]]:
    if not path.exists() or path.stat().st_size == 0:
        return []
    root = ET.parse(path).getroot()
    out: list[dict[str, float]] = []
    for ft in root.iter():
        if not ft.tag.endswith("feature"):
            continue
        pos: dict[str, str] = {}
        intensity = 0.0
        for child in ft:
            if child.tag.endswith("position") and child.get("dim") is not None:
                pos[child.get("dim")] = child.text or ""
            elif child.tag.endswith("intensity") and child.text:
                try:
                    intensity = float(child.text)
                except ValueError:
                    pass
        if pos.get("0") and pos.get("1"):
            out.append({"rt": float(pos["0"]), "mz": float(pos["1"]), "intensity": intensity})
    return out


def prepare_target(feats: list[dict[str, float]]) -> tuple[list[float], list[int]]:
    order = sorted(range(len(feats)), key=lambda i: feats[i]["mz"])
    return [feats[i]["mz"] for i in order], order


def match_one_fast(
    mz: float,
    rt: float,
    feats: list[dict[str, float]],
    sorted_mz: list[float],
    sorted_idx: list[int],
    mz_ppm: float,
    rt_sec: float,
) -> int | None:
    """Find the best m/z+RT match using a sorted m/z index.

    The previous implementation scanned every feature for every reference
    feature (O(n^2)); on 20k-30k features this stalled for tens of minutes.
    """
    tol = mz * mz_ppm * 1e-6
    lo = bisect.bisect_left(sorted_mz, mz - tol)
    hi = bisect.bisect_right(sorted_mz, mz + tol)
    best = None
    best_score = None
    for pos in range(lo, hi):
        i = sorted_idx[pos]
        f = feats[i]
        mz_err = abs(f["mz"] - mz) * 1e6 / mz
        rt_err = abs(f["rt"] - rt)
        if mz_err <= mz_ppm and rt_err <= rt_sec:
            score = (mz_err / mz_ppm) ** 2 + (rt_err / rt_sec) ** 2
            if best_score is None or score < best_score:
                best = i
                best_score = score
    return best


def cv(values: list[float]) -> float | None:
    if len(values) < 2:
        return None
    mean = statistics.fmean(values)
    if mean == 0:
        return None
    return statistics.pstdev(values) / mean


def score_trial(
    features: dict[str, list[dict[str, float]]],
    samples: list[dict[str, Any]],
    params: dict[str, float],
    weights: dict[str, float],
    target_features: float,
    mz_ppm: float = 10.0,
    rt_sec: float = 30.0,
    blank_ratio_cutoff: float = 0.2,
) -> dict[str, Any]:
    meta = {s["sample_id"]: s for s in samples}
    ids = [s["sample_id"] for s in samples]
    qc_ids = [i for i in ids if meta[i]["role"] == "qc" and features.get(i)]
    blank_ids = [i for i in ids if meta[i]["role"] == "blank" and features.get(i)]
    all_counts = [len(features.get(i, [])) for i in ids]
    features_median = statistics.median(all_counts) if all_counts else 0

    qc_detection: list[float] = []
    qc_complete = 0.0
    qc_rt_cvs: list[float] = []
    qc_mz_cvs: list[float] = []
    ref: list[dict[str, float]] = []
    qc_prepared: dict[str, tuple[list[dict[str, float]], list[float], list[int]]] = {}
    if len(qc_ids) >= 2:
        ref = features[qc_ids[0]]
        for qid in qc_ids[1:]:
            sorted_mz, sorted_idx = prepare_target(features[qid])
            qc_prepared[qid] = (features[qid], sorted_mz, sorted_idx)
        match_matrix: list[list[int | None]] = []
        for qid in qc_ids[1:]:
            feats, sorted_mz, sorted_idx = qc_prepared[qid]
            matches = [match_one_fast(f["mz"], f["rt"], feats, sorted_mz, sorted_idx, mz_ppm, rt_sec) for f in ref]
            match_matrix.append(matches)
            qc_detection.append(sum(m is not None for m in matches) / max(1, len(ref)))
        if ref:
            counts = [1 + sum(1 for row in match_matrix if row[i] is not None) for i in range(len(ref))]
            qc_complete = sum(1 for c in counts if c == len(qc_ids)) / len(ref)
        for i, f in enumerate(ref):
            rts = [f["rt"]]
            mz_errs = [0.0]
            for qid, matches in zip(qc_ids[1:], match_matrix):
                j = matches[i]
                if j is not None:
                    rts.append(features[qid][j]["rt"])
                    mz_errs.append((features[qid][j]["mz"] - f["mz"]) * 1e6 / f["mz"])
            c = cv(rts)
            if c is not None:
                qc_rt_cvs.append(c)
            if len(mz_errs) >= 2:
                qc_mz_cvs.append(statistics.pstdev(mz_errs))
    elif len(qc_ids) == 1:
        qc_complete = 1.0
        qc_detection = [1.0]

    blank_ratios: list[float] = []
    blank_match = 0
    if blank_ids and ref:
        blank_prepared = {}
        for bid in blank_ids:
            sorted_mz, sorted_idx = prepare_target(features[bid])
            blank_prepared[bid] = (features[bid], sorted_mz, sorted_idx)
        qc_mean = {}
        for i, f in enumerate(ref):
            vals = [f["intensity"]]
            for qid in qc_ids[1:]:
                feats, sorted_mz, sorted_idx = qc_prepared[qid]
                j = match_one_fast(f["mz"], f["rt"], feats, sorted_mz, sorted_idx, mz_ppm, rt_sec)
                if j is not None:
                    vals.append(feats[j]["intensity"])
            qc_mean[i] = statistics.fmean(vals) if vals else 0.0
        for i, f in enumerate(ref):
            best_blank = 0.0
            for bid in blank_ids:
                feats, sorted_mz, sorted_idx = blank_prepared[bid]
                j = match_one_fast(f["mz"], f["rt"], feats, sorted_mz, sorted_idx, mz_ppm, rt_sec)
                if j is not None:
                    blank_match += 1
                    best_blank = max(best_blank, feats[j]["intensity"])
            denom = qc_mean.get(i, 0.0)
            blank_ratios.append(best_blank / denom if denom > 0 else (1.0 if best_blank > 0 else 0.0))
    blank_match_frac = blank_match / max(1, len(ref) * max(1, len(blank_ids))) if ref else 0.0
    blank_high_frac = sum(1 for r in blank_ratios if r > blank_ratio_cutoff) / len(blank_ratios) if blank_ratios else 0.0
    blank_median_ratio = statistics.median(blank_ratios) if blank_ratios else 0.0

    coverage_score = min(1.0, features_median / target_features) if target_features > 0 else 1.0
    score = (
        weights.get("qc_reproducibility", 0.4) * qc_complete
        + weights.get("blank_specificity", 0.3) * (1.0 - blank_high_frac)
        + weights.get("coverage", 0.2) * coverage_score
        + weights.get("runtime", 0.1) * 0.0  # filled after runtime is known
    )
    return {
        "features_median": features_median,
        "qc_detection_mean": statistics.fmean(qc_detection) if qc_detection else None,
        "qc_complete_frac": qc_complete,
        "qc_rt_cv_median": statistics.median(qc_rt_cvs) if qc_rt_cvs else None,
        "qc_mz_ppm_sd_median": statistics.median(qc_mz_cvs) if qc_mz_cvs else None,
        "blank_match_frac": blank_match_frac,
        "blank_high_frac": blank_high_frac,
        "blank_median_ratio": blank_median_ratio,
        "qc_count": len(qc_ids),
        "blank_count": len(blank_ids),
        "coverage_score": coverage_score,
        "_base_score": score,
    }


def trial_params(baseline: dict[str, float], grid: dict[str, list[float]]) -> list[dict[str, float]]:
    sets: list[dict[str, float]] = [dict(baseline)]
    for key, values in grid.items():
        for value in values:
            p = dict(baseline)
            p[key] = value
            if p not in sets:
                sets.append(p)
    return sets


def param_args(params: dict[str, float]) -> list[str]:
    args: list[str] = []
    for key, value in params.items():
        path = PARAM_PATHS.get(key)
        if path is None:
            continue
        args += [f"-{path}", str(value)]
    return args


def run_one_featurefinder(
    image: str,
    work_root: Path,
    polarity: str,
    sample: dict[str, Any],
    out_rel: str,
    params: dict[str, float],
    threads: int,
    log_path: Path,
) -> dict[str, Any]:
    in_path = f"/work/{sample['mzml_rel']}"
    out_path = f"/work/{out_rel}"
    cmd = [
        "docker",
        "run",
        "--rm",
        "-v",
        f"{work_root.as_posix()}:/work",
        image,
        "FeatureFinderMetabo",
        "-in",
        in_path,
        "-out",
        out_path,
        "-threads",
        str(threads),
        *param_args(params),
    ]
    log_path.parent.mkdir(parents=True, exist_ok=True)
    started = time.time()
    with log_path.open("w", encoding="utf-8") as log:
        log.write(" ".join(cmd) + "\n\n")
        log.flush()
        proc = subprocess.run(cmd, stdout=log, stderr=subprocess.STDOUT, check=False)
    elapsed = round(time.time() - started, 3)
    return {"sample_id": sample["sample_id"], "exit_code": proc.returncode, "elapsed_seconds": elapsed, "log": str(log_path)}


def run_trial(
    trial_id: str,
    params: dict[str, float],
    samples: list[dict[str, Any]],
    image: str,
    work_root: Path,
    run_dir: Path,
    threads: int,
    resume: bool = False,
) -> dict[str, Any]:
    trial_dir = run_dir / "trials" / trial_id
    feats_dir = trial_dir / "features"
    logs_dir = trial_dir / "logs"
    feats_dir.mkdir(parents=True, exist_ok=True)
    logs_dir.mkdir(parents=True, exist_ok=True)
    started = time.time()
    features: dict[str, list[dict[str, float]]] = {}
    steps: list[dict[str, Any]] = []
    for sample in samples:
        out_rel = f"tuning/{run_dir.name}/trials/{trial_id}/features/{sample['normalized_id']}.featureXML"
        log_path = logs_dir / f"featurefinder-{sample['normalized_id']}.log"
        expected = work_root / out_rel
        if resume and expected.exists() and expected.stat().st_size > 0:
            features[sample["sample_id"]] = parse_features(expected)
            steps.append(
                {
                    "sample_id": sample["sample_id"],
                    "exit_code": 0,
                    "elapsed_seconds": 0.0,
                    "log": str(log_path),
                    "skipped": "existing_featureXML",
                }
            )
            continue
        step = run_one_featurefinder(image, work_root, sample["polarity"], sample, out_rel, params, threads, log_path)
        steps.append(step)
        features[sample["sample_id"]] = parse_features(work_root / out_rel) if step["exit_code"] == 0 else []
    runtime = round(time.time() - started, 3)
    return {
        "trial_id": trial_id,
        "params": params,
        "runtime_seconds": runtime,
        "steps": steps,
        "features": {k: len(v) for k, v in features.items()},
        "_features": features,
    }


def composite(scored: dict[str, Any], runtime: float, weights: dict[str, float], runtime_budget: float) -> float:
    runtime_score = 1.0 / (1.0 + runtime / max(1.0, runtime_budget))
    return (
        weights.get("qc_reproducibility", 0.4) * (scored.get("qc_complete_frac") or 0.0)
        + weights.get("blank_specificity", 0.3) * (1.0 - (scored.get("blank_high_frac") or 0.0))
        + weights.get("coverage", 0.2) * (scored.get("coverage_score") or 0.0)
        + weights.get("runtime", 0.1) * runtime_score
    )


def main() -> int:
    parser = argparse.ArgumentParser(description="Deterministic OpenMS FeatureFinderMetabo parameter tuning")
    parser.add_argument("--config", default=str(PROJECT_ROOT / "configs" / "full-c18.json"))
    parser.add_argument("--run-id", default="")
    parser.add_argument("--trial-workers", type=int, default=2)
    parser.add_argument("--validate-top", type=int, default=3)
    parser.add_argument("--budget", type=int, default=0, help="max number of parameter sets (0 = all OFAT sets)")
    parser.add_argument("--resume", action="store_true", help="reuse an existing run dir and skip existing featureXML files")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args()

    config_path = Path(args.config)
    if not config_path.is_absolute():
        config_path = PROJECT_ROOT / config_path
    config = json.loads(config_path.read_text(encoding="utf-8"))
    work_root = Path(config["work_dir"])
    if not work_root.is_absolute():
        work_root = PROJECT_ROOT / work_root
    manifest = json.loads((work_root / "dataset-manifest.json").read_text(encoding="utf-8"))
    by_id = {s["sample_id"]: s for s in manifest["samples"]}
    tuning_cfg = config["tuning"]
    tuning_polarity = tuning_cfg.get("polarity")
    tune_ids = [i for i in tuning_cfg["tune_samples"] if not tuning_polarity or i.startswith(tuning_polarity + ":")]
    val_ids = [i for i in tuning_cfg.get("validation_samples", []) if not tuning_polarity or i.startswith(tuning_polarity + ":")]
    missing = [i for i in tune_ids + val_ids if i not in by_id]
    if missing:
        print(f"ERROR: samples not in manifest: {missing}", file=sys.stderr)
        return 2
    tune_samples = [by_id[i] for i in tune_ids]
    val_samples = [by_id[i] for i in val_ids]
    baseline = {k: float(v) for k, v in tuning_cfg["baseline"].items()}
    grid = {k: [float(x) for x in v] for k, v in (tuning_cfg.get("grid") or DEFAULT_GRID).items()}
    weights = tuning_cfg.get("goals", {})
    target_features = float(tuning_cfg.get("target_features", 10000))
    runtime_budget = float(tuning_cfg.get("runtime_budget_seconds", 120))
    image = config["openms"]["image"]
    threads = int(config["openms"].get("threads", 4))

    run_id = args.run_id or f"tune-{tuning_polarity or 'all'}-{datetime.now().strftime('%Y%m%d-%H%M%S')}"
    run_dir = work_root / "tuning" / run_id
    if run_dir.exists() and any(run_dir.iterdir()):
        if not args.resume:
            print(f"ERROR: tuning run exists: {run_dir}", file=sys.stderr)
            print("Use --resume to reuse existing featureXML files and re-score.", file=sys.stderr)
            return 2
    run_dir.mkdir(parents=True, exist_ok=True)
    (run_dir / "STATUS").write_text("running\n", encoding="utf-8")
    write_json(run_dir / "config.used.json", config)

    if tuning_cfg.get("parameter_sets"):
        sets = []
        for item in tuning_cfg["parameter_sets"]:
            p = {**baseline, **{k: float(v) for k, v in item.items()}}
            if p not in sets:
                sets.append(p)
        if baseline not in sets:
            sets.insert(0, baseline)
    else:
        sets = trial_params(baseline, grid)
    if args.budget:
        sets = sets[: args.budget]
    if args.dry_run:
        for p in sets:
            print(p)
        return 0

    results: list[dict[str, Any]] = []
    started = time.time()
    with ThreadPoolExecutor(max_workers=max(1, args.trial_workers)) as pool:
        futures = {}
        for i, params in enumerate(sets, 1):
            trial_id = f"trial-{i:03d}"
            fut = pool.submit(run_trial, trial_id, params, tune_samples, image, work_root, run_dir, threads, args.resume)
            futures[fut] = (trial_id, params)
        for fut in as_completed(futures):
            trial_id, params = futures[fut]
            res = fut.result()
            features = res.pop("_features")
            scored = score_trial(features, tune_samples, params, weights, target_features)
            score = composite(scored, res["runtime_seconds"], weights, runtime_budget)
            row = {
                "trial_id": trial_id,
                "params": params,
                "runtime_seconds": res["runtime_seconds"],
                "score": score,
                **{k: v for k, v in scored.items() if not k.startswith("_")},
                "features": res["features"],
                "steps": res["steps"],
            }
            write_json(run_dir / "trials" / trial_id / "trial.json", row)
            results.append(row)
            write_json(run_dir / "trials.json", sorted(results, key=lambda r: r["trial_id"]))
            print(f"{trial_id} score={score:.4f} qc={row.get('qc_complete_frac'):.3f} blank_high={row.get('blank_high_frac'):.3f} features={row.get('features_median')}", flush=True)

    results.sort(key=lambda r: r["score"], reverse=True)
    top = results[: max(1, args.validate_top)]
    # validation: QC reproducibility on held-out QC samples
    for row in top:
        params = row["params"]
        trial_id = row["trial_id"] + "-validation"
        res = run_trial(trial_id, params, val_samples, image, work_root, run_dir, threads, args.resume)
        validation_features = res.pop("_features")
        scored = score_trial(validation_features, val_samples, params, weights, target_features)
        row["validation"] = {k: v for k, v in scored.items() if not k.startswith("_")}
        row["validation"]["runtime_seconds"] = res["runtime_seconds"]
        write_json(run_dir / "trials" / row["trial_id"] / "validation.json", row["validation"])

    # Pareto front: maximize qc_complete_frac, minimize blank_high_frac, maximize features_median
    def dominated(a: dict[str, Any], b: dict[str, Any]) -> bool:
        def vals(r: dict[str, Any]) -> tuple[float, float, float]:
            return (r.get("qc_complete_frac") or 0.0, -(r.get("blank_high_frac") or 0.0), r.get("features_median") or 0.0)
        av, bv = vals(a), vals(b)
        return all(x <= y for x, y in zip(av, bv)) and any(x < y for x, y in zip(av, bv))

    pareto = [r for r in results if not any(dominated(r, o) for o in results if o is not r)]
    recommendation = {
        "run_id": run_id,
        "polarity": tuning_polarity,
        "created_at": now_utc(),
        "elapsed_seconds": round(time.time() - started, 3),
        "weights": weights,
        "target_features": target_features,
        "top": top,
        "pareto": pareto,
        "all_trials": results,
        "caveats": [
            "Tuning and validation QC samples are disjoint; do not tune on validation samples.",
            "Scores are relative to this dataset and these parameters; they are not FDR, identity or accuracy.",
            "A high feature count is not automatically better; inspect blank specificity and QC reproducibility.",
            "Parameter sets are pilot recommendations; validate on held-out samples before production.",
        ],
    }
    write_json(run_dir / "recommendation.json", recommendation)
    with (run_dir / "trials.csv").open("w", newline="", encoding="utf-8") as fh:
        writer = csv.writer(fh)
        writer.writerow(["trial_id", "score", "features_median", "qc_complete_frac", "qc_detection_mean", "qc_rt_cv_median", "qc_mz_ppm_sd_median", "blank_high_frac", "blank_median_ratio", "runtime_seconds", "params"])
        for r in results:
            writer.writerow([r["trial_id"], r["score"], r.get("features_median"), r.get("qc_complete_frac"), r.get("qc_detection_mean"), r.get("qc_rt_cv_median"), r.get("qc_mz_ppm_sd_median"), r.get("blank_high_frac"), r.get("blank_median_ratio"), r["runtime_seconds"], json.dumps(r["params"], sort_keys=True)])
    lines = [f"# Tuning report: {run_id}", "", f"Polarity: {tuning_polarity}", f"Elapsed: {recommendation['elapsed_seconds']} s", "", "## Top parameter sets", "", "| trial | score | QC complete | blank high | features | params |", "|---|---:|---:|---:|---:|---|"]
    for r in top:
        lines.append(f"| {r['trial_id']} | {r['score']:.4f} | {r.get('qc_complete_frac') or 0:.3f} | {r.get('blank_high_frac') or 0:.3f} | {r.get('features_median')} | `{json.dumps(r['params'], sort_keys=True)}` |")
    lines += ["", "## Validation", "", "| trial | validation QC complete | validation features |", "|---|---:|---:|"]
    for r in top:
        v = r.get("validation", {})
        lines.append(f"| {r['trial_id']} | {v.get('qc_complete_frac') or 0:.3f} | {v.get('features_median')} |")
    lines += ["", "## Caveats", ""] + [f"- {c}" for c in recommendation["caveats"]]
    (run_dir / "report.md").write_text("\n".join(lines) + "\n", encoding="utf-8")
    (run_dir / "STATUS").write_text("succeeded\n", encoding="utf-8")
    print(f"OK: {run_dir}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
