#!/usr/bin/env python3
"""IsoMetAtlas MCP server (local, stdio).

Exposes deterministic tooling for:
  - dataset inventory (vendor RAW / mzML)
  - LC/method → parameter preset recommendation
  - ProteoWizard conversion jobs
  - OpenMS FeatureFinderMetabo tuning jobs
  - status/recommendation retrieval

The LLM explains results; it does not decide pass/fail. Scores and
recommendations are produced by the Python tuning harness.

Run:
  python -X utf8 mcp/server.py
"""

from __future__ import annotations

import json
import subprocess
import sys
from datetime import datetime
from pathlib import Path
from typing import Any

from mcp.server.mcpserver import MCPServer

PROJECT_ROOT = Path(__file__).resolve().parents[1]
PYTHON = sys.executable
PRESETS_PATH = PROJECT_ROOT / "configs" / "method-presets.json"
CONVERSION_PRESETS_PATH = PROJECT_ROOT / "configs" / "conversion-presets.json"

mcp = MCPServer(
    name="IsoMetAtlas",
    version="0.1.0",
    instructions=(
        "IsoMetAtlas tools for LC-MS dataset inventory, vendor RAW conversion and "
        "deterministic OpenMS FeatureFinderMetabo parameter tuning. Use the tools; "
        "do not invent scores, FDR or compound identities."
    ),
)


def resolve(path: str | Path) -> Path:
    p = Path(path)
    if not p.is_absolute():
        p = PROJECT_ROOT / p
    return p.resolve()


def launch(args: list[str], log_path: Path) -> dict[str, Any]:
    log_path.parent.mkdir(parents=True, exist_ok=True)
    with log_path.open("w", encoding="utf-8") as log:
        proc = subprocess.Popen(
            [PYTHON, "-X", "utf8", *args],
            cwd=str(PROJECT_ROOT),
            stdout=log,
            stderr=subprocess.STDOUT,
            start_new_session=True,
        )
    return {
        "pid": proc.pid,
        "log": str(log_path),
        "started_at": datetime.now().isoformat(timespec="seconds"),
    }


def read_json(path: Path) -> Any:
    return json.loads(path.read_text(encoding="utf-8"))


@mcp.tool()
def inventory_dataset(raw_root: str, work_dir: str = "work/full-c18") -> dict[str, Any]:
    """Inventory a vendor RAW/mzML dataset and write dataset-manifest.json.

    Returns sample counts by polarity/role/group and the manifest path.
    """
    root = resolve(raw_root)
    out = resolve(work_dir)
    proc = subprocess.run(
        [PYTHON, "-X", "utf8", "scripts/dataset_inventory.py", "--raw-root", str(root), "--work-dir", str(out)],
        cwd=str(PROJECT_ROOT),
        capture_output=True,
        text=True,
        check=False,
    )
    if proc.returncode != 0:
        return {"status": "failed", "exit_code": proc.returncode, "stderr": proc.stderr[-3000:]}
    manifest = read_json(out / "dataset-manifest.json")
    return {
        "status": "succeeded",
        "manifest": str(out / "dataset-manifest.json"),
        "samples_csv": str(out / "dataset-samples.csv"),
        "summary": manifest["summary"],
    }


@mcp.tool()
def recommend_conversion(
    vendor: str,
    acquisition_mode: str = "DDA",
    file_type: str = "",
    ion_mobility: bool = False,
) -> dict[str, Any]:
    """Recommend external vendor RAW → mzML conversion settings.

    Conversion is user-provided and not packaged. This tool returns the
    vendor/mode-specific recommendation, a msconvert command template (when
    appropriate), and explicit warnings for modes such as Waters MSE/HDMSE/
    SONAR where msconvert is not a vendor-equivalent deconvolution tool.
    """
    presets = read_json(CONVERSION_PRESETS_PATH)
    v = vendor.strip().lower()
    key = next((k for k in presets if k != "notes" and (k in v or v in k)), "generic")
    mode = acquisition_mode.strip().lower().replace(" ", "")
    if mode in ("mse", "ms^e"):
        mode_key = "dia_mse"
    elif mode == "hdmse":
        mode_key = "dia_hdmse"
    elif mode == "sonar":
        mode_key = "dia_sonar"
    elif mode in ("dia", "swath", "aif", "diad", "diapasef"):
        mode_key = "dia"
    elif mode in ("hd-dda", "hddda", "hd_dda"):
        mode_key = "dda"
    else:
        mode_key = "dda"
    entry = presets[key]
    advice = entry.get(mode_key) or entry.get("dia") or entry.get("dda") or {}
    return {
        "vendor": key,
        "vendor_label": entry.get("label"),
        "acquisition_mode": acquisition_mode,
        "file_type": file_type,
        "ion_mobility": ion_mobility,
        "advice": advice,
        "all_notes": presets.get("notes", []),
        "product_rule": "The product consumes mzML; users convert with their own licensed tools. Do not bundle vendor DLLs.",
        "dia_gate": "DIA is a separate analysis branch. Do not apply DDA FeatureFinderMetabo tuning as if it were DIA.",
    }


@mcp.tool()
def recommend_preset(
    instrument: str,
    column: str = "c18",
    polarity: str = "both",
    gradient_seconds: float | None = None,
    flow_ml_min: float | None = None,
    goal: str = "balanced",
    acquisition_mode: str = "DDA",
) -> dict[str, Any]:
    """Map simple LC-MS method information to an OpenMS FeatureFinderMetabo preset.

    The wet-lab user should not need to know ppm/FWHM/threshold parameter names.
    Returns a baseline parameter set, a tuning grid, and the questions that
    remain for the user. DIA is flagged as a separate branch.
    """
    presets = read_json(PRESETS_PATH)
    inst = instrument.strip().lower().replace(" ", "")
    col = column.strip().lower()

    def score(key: str) -> tuple[int, int]:
        p = presets[key]
        s = 0
        if inst and (inst in p["instrument"] or p["instrument"] in inst):
            s += 2
        if col and (col in p["column"] or p["column"] in col):
            s += 1
        return s, 0

    ranked = sorted(presets, key=score, reverse=True)
    chosen_key = ranked[0]
    chosen = dict(presets[chosen_key])
    baseline = dict(chosen["baseline"])
    goal_low = goal.strip().lower()
    if goal_low in ("coverage", "最大覆盖", "max_coverage"):
        baseline["noise_threshold_int"] = min(baseline["noise_threshold_int"], 500)
        baseline["chrom_peak_snr"] = min(baseline["chrom_peak_snr"], 3)
    elif goal_low in ("specificity", "clean", "去空白", "blank"):
        baseline["noise_threshold_int"] = max(baseline["noise_threshold_int"], 1000)
        baseline["chrom_peak_snr"] = max(baseline["chrom_peak_snr"], 5)
    elif goal_low in ("reproducibility", "qc", "重现性"):
        pass
    return {
        "preset": chosen_key,
        "label": chosen["label"],
        "baseline": baseline,
        "grid": chosen["grid"],
        "notes": chosen["notes"],
        "acquisition_mode": acquisition_mode,
        "tuning_supported": acquisition_mode.strip().upper() != "DIA",
        "dia_warning": (
            None
            if acquisition_mode.strip().upper() != "DIA"
            else "DIA is a separate branch. Use a DIA-specific workflow (e.g. OpenSWATH/DIAMetAlyzer or an external DIA tool); FeatureFinderMetabo tuning assumes DDA."
        ),
        "user_inputs": {
            "instrument": instrument,
            "column": column,
            "polarity": polarity,
            "gradient_seconds": gradient_seconds,
            "flow_ml_min": flow_ml_min,
            "goal": goal,
        },
        "remaining_questions": [
            "QC/blank/sample roles and counts (use inventory_dataset)",
            "whether vendor RAW or already-centroided mzML",
            "QC replicates available for tuning and held-out validation",
            "compute budget (quick / standard / deep)",
        ],
        "guardrails": [
            "Do not tune on the held-out validation QC samples.",
            "Do not treat feature count alone as quality.",
            "No compound identity, calibrated FDR or accuracy claim.",
            "DIA is a separate analysis branch; FeatureFinderMetabo tuning assumes DDA.",
        ],
    }


@mcp.tool()
def start_conversion(
    manifest: str = "work/full-c18/dataset-manifest.json",
    workers: int = 4,
    centroid_mode: str = "vendor",
) -> dict[str, Any]:
    """Developer/internal helper: start ProteoWizard conversion in the background.

    The shipped product expects user-provided mzML; use recommend_conversion for
    user-facing advice. This tool exists for our own dataset testing.
    """
    manifest_path = resolve(manifest)
    log = resolve("work/full-c18/logs/mcp-conversion.log")
    info = launch(
        [
            "scripts/convert_vendor_raw.py",
            "--manifest",
            str(manifest_path),
            "--workers",
            str(workers),
            "--centroid-mode",
            centroid_mode,
        ],
        log,
    )
    info.update(
        {
            "status": "running",
            "status_file": str(manifest_path.parent / "conversion-status.json"),
            "centroid_mode": centroid_mode,
        }
    )
    return info


@mcp.tool()
def start_tuning(
    config: str = "configs/full-c18.json",
    run_id: str = "",
    trial_workers: int = 2,
) -> dict[str, Any]:
    """Start a deterministic OpenMS FeatureFinderMetabo tuning run in the background."""
    config_path = resolve(config)
    run_id = run_id or f"mcp-tune-{datetime.now().strftime('%Y%m%d-%H%M%S')}"
    work_dir = resolve(read_json(config_path)["work_dir"])
    run_dir = work_dir / "tuning" / run_id
    log = run_dir / "mcp-launch.log"
    info = launch(
        [
            "scripts/openms_tune.py",
            "--config",
            str(config_path),
            "--run-id",
            run_id,
            "--trial-workers",
            str(trial_workers),
        ],
        log,
    )
    info.update(
        {
            "status": "running",
            "run_id": run_id,
            "run_dir": str(run_dir),
            "status_file": str(run_dir / "STATUS"),
            "recommendation": str(run_dir / "recommendation.json"),
            "report": str(run_dir / "report.md"),
        }
    )
    return info


@mcp.tool()
def get_status(path: str) -> dict[str, Any]:
    """Read a conversion or tuning status file."""
    p = resolve(path)
    if p.is_dir():
        for candidate in ("STATUS", "conversion-status.json", "manifest.json"):
            if (p / candidate).exists():
                p = p / candidate
                break
    if not p.exists():
        return {"status": "not_found", "path": str(p)}
    text = p.read_text(encoding="utf-8", errors="replace")
    if p.suffix == ".json":
        try:
            data = json.loads(text)
            return {"status": data.get("status", "unknown"), "path": str(p), "data": data}
        except json.JSONDecodeError:
            pass
    return {"status": text.strip().splitlines()[0] if text.strip() else "empty", "path": str(p), "text": text[-3000:]}


@mcp.tool()
def get_recommendation(run_dir: str) -> dict[str, Any]:
    """Read the deterministic tuning recommendation and human report."""
    d = resolve(run_dir)
    rec_path = d / "recommendation.json"
    report_path = d / "report.md"
    if not rec_path.exists():
        return {"status": "not_found", "path": str(rec_path)}
    rec = read_json(rec_path)
    top = []
    for row in rec.get("top", [])[:5]:
        top.append(
            {
                "trial_id": row.get("trial_id"),
                "params": row.get("params"),
                "score": row.get("score"),
                "qc_complete_frac": row.get("qc_complete_frac"),
                "blank_high_frac": row.get("blank_high_frac"),
                "features_median": row.get("features_median"),
                "validation": row.get("validation"),
            }
        )
    return {
        "status": "succeeded",
        "run_id": rec.get("run_id"),
        "polarity": rec.get("polarity"),
        "top": top,
        "pareto_count": len(rec.get("pareto", [])),
        "caveats": rec.get("caveats", []),
        "report": str(report_path) if report_path.exists() else None,
        "recommendation_json": str(rec_path),
    }


@mcp.tool()
def list_tuning_runs(work_dir: str = "work/full-c18") -> list[dict[str, Any]]:
    """List tuning runs and their status."""
    root = resolve(work_dir) / "tuning"
    if not root.exists():
        return []
    out = []
    for d in sorted([p for p in root.iterdir() if p.is_dir()]):
        status = (d / "STATUS").read_text(encoding="utf-8").strip() if (d / "STATUS").exists() else "unknown"
        out.append({"run_id": d.name, "status": status, "report": str(d / "report.md"), "recommendation": str(d / "recommendation.json")})
    return out


if __name__ == "__main__":
    mcp.run()
