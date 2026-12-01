#!/usr/bin/env python3
"""Convert vendor RAW files to centroided mzML with ProteoWizard msconvert.

The converter runs in the official ProteoWizard Docker image, so the same
pipeline can handle Thermo, Waters, Agilent, SCIEX, Shimadzu and Bruker data
(subject to the vendor libraries included in that image).

Example:
  python -X utf8 scripts/convert_vendor_raw.py \
    --manifest work/full-c18/dataset-manifest.json \
    --samples neg:QC_01 --workers 1

Full conversion:
  python -X utf8 scripts/convert_vendor_raw.py \
    --manifest work/full-c18/dataset-manifest.json --workers 4

Licensing: the image name includes "i-agree-to-the-vendor-licenses". Vendor
DLLs are subject to their own EULAs. This project uses the image as an external
conversion sidecar and does not redistribute vendor DLLs.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import subprocess
import sys
import threading
import time
from concurrent.futures import ThreadPoolExecutor, as_completed
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

PROJECT_ROOT = Path(__file__).resolve().parents[1]
DEFAULT_IMAGES = {
    "proteowizard": "proteowizard/pwiz-skyline-i-agree-to-the-vendor-licenses:latest",
    "thermorawfileparser": "quay.io/biocontainers/thermorawfileparser:1.4.5--h05cac1d_1",
}


def now_utc() -> str:
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(8 * 1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def write_json(path: Path, data: Any) -> None:
    tmp = path.with_suffix(path.suffix + ".tmp")
    tmp.write_text(json.dumps(data, ensure_ascii=False, indent=2), encoding="utf-8")
    tmp.replace(path)


def docker_ready() -> tuple[bool, str]:
    try:
        proc = subprocess.run(
            ["docker", "info", "--format", "{{.ServerVersion}}|{{.OSType}}"],
            capture_output=True,
            text=True,
            check=False,
        )
    except FileNotFoundError:
        return False, "docker executable not found"
    if proc.returncode != 0:
        return False, proc.stderr.strip() or "docker daemon is not available"
    return True, proc.stdout.strip()


def image_id(image: str) -> str | None:
    proc = subprocess.run(
        ["docker", "image", "inspect", "--format", "{{.Id}}", image],
        capture_output=True,
        text=True,
        check=False,
    )
    return proc.stdout.strip() if proc.returncode == 0 else None


def find_output(out_dir: Path, stem: str, started: float) -> Path | None:
    exact = out_dir / f"{stem}.mzML"
    if exact.exists() and exact.stat().st_size > 0:
        return exact
    candidates = [
        p for p in out_dir.glob("*.mzML") if p.stat().st_size > 0 and p.stat().st_mtime >= started - 5
    ]
    if not candidates:
        return None
    return max(candidates, key=lambda p: p.stat().st_mtime)


def convert_one(
    sample: dict[str, Any],
    raw_root: Path,
    work_dir: Path,
    image: str,
    centroid_mode: str,
    force: bool,
    log_dir: Path,
    backend: str,
) -> dict[str, Any]:
    out_dir = work_dir / "mzml" / sample["polarity"]
    out_dir.mkdir(parents=True, exist_ok=True)
    out_file = out_dir / f"{sample['normalized_id']}.mzML"
    raw_stem = Path(sample["raw_rel"]).stem
    log_path = log_dir / f"{sample['polarity']}__{sample['normalized_id']}.log"
    result: dict[str, Any] = {
        "sample_id": sample["sample_id"],
        "normalized_id": sample["normalized_id"],
        "polarity": sample["polarity"],
        "role": sample.get("role"),
        "group": sample.get("group"),
        "raw_rel": sample["raw_rel"],
        "mzml": str(out_file),
        "status": "pending",
        "centroid_mode_requested": centroid_mode,
        "started_at": now_utc(),
    }
    if out_file.exists() and out_file.stat().st_size > 0 and not force:
        result.update(status="skipped_existing", bytes=out_file.stat().st_size, sha256=sha256_file(out_file))
        return result

    container_raw = f"/raw/{sample['raw_rel']}"
    cmd = [
        "docker",
        "run",
        "--rm",
        "-v",
        f"{raw_root.as_posix()}:/raw:ro",
        "-v",
        f"{(work_dir / 'mzml').as_posix()}:/out",
        image,
    ]
    if backend == "proteowizard":
        filter_expr = f"peakPicking {centroid_mode} msLevel=1-"
        if centroid_mode == "cwt":
            filter_expr += " snr=0.1 peakSpace=0.1"
        cmd += [
            "wine",
            "msconvert",
            container_raw,
            "--mzML",
            "--zlib",
            "--64",
            "--outdir",
            f"/out/{sample['polarity']}",
            "--filter",
            filter_expr,
        ]
    elif backend == "thermorawfileparser":
        cmd += [
            "ThermoRawFileParser.sh",
            f"-i={container_raw}",
            f"-o=/out/{sample['polarity']}",
            "-f=2",
            "-m=0",
        ]
    else:
        raise ValueError(f"unknown backend: {backend}")
    started = time.time()
    with log_path.open("w", encoding="utf-8") as log:
        log.write(" ".join(cmd) + "\n\n")
        log.flush()
        proc = subprocess.run(cmd, stdout=log, stderr=subprocess.STDOUT, check=False)
    result["exit_code"] = proc.returncode
    result["elapsed_seconds"] = round(time.time() - started, 3)
    result["command"] = cmd
    result["log"] = str(log_path)

    produced = find_output(out_dir, raw_stem, started)
    if proc.returncode == 0 and produced is not None:
        if produced != out_file:
            if out_file.exists():
                out_file.unlink()
            produced.replace(out_file)
        result.update(
            status="succeeded",
            bytes=out_file.stat().st_size,
            sha256=sha256_file(out_file),
            centroid_mode_used=("thermo_native" if backend == "thermorawfileparser" else centroid_mode),
            backend=backend,
            finished_at=now_utc(),
        )
        return result

    result.update(status="failed", finished_at=now_utc(), stderr_tail=tail(log_path))
    return result


def tail(path: Path, lines: int = 20) -> str:
    try:
        content = path.read_text(encoding="utf-8", errors="replace").splitlines()
        return "\n".join(content[-lines:])
    except Exception:
        return ""


def main() -> int:
    parser = argparse.ArgumentParser(description="Convert vendor RAW to mzML with ProteoWizard msconvert")
    parser.add_argument("--manifest", required=True)
    parser.add_argument("--backend", choices=sorted(DEFAULT_IMAGES), default="proteowizard")
    parser.add_argument("--image", default="", help="override the container image")
    parser.add_argument("--centroid-mode", choices=["vendor", "cwt"], default="vendor")
    parser.add_argument("--workers", type=int, default=4, help="parallel converter containers; 0 = auto (CPU/2, max 8)")
    parser.add_argument("--samples", default="", help="comma-separated sample_ids, e.g. neg:QC_01,pos:QC_01")
    parser.add_argument("--limit", type=int, default=0)
    parser.add_argument("--force", action="store_true")
    parser.add_argument("--pull", action="store_true")
    args = parser.parse_args()

    image = args.image or DEFAULT_IMAGES[args.backend]
    manifest_path = Path(args.manifest)
    if not manifest_path.is_absolute():
        manifest_path = PROJECT_ROOT / manifest_path
    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    raw_root = Path(manifest["raw_root"])
    work_dir = Path(manifest["work_dir"])
    if not work_dir.is_absolute():
        work_dir = PROJECT_ROOT / work_dir
    log_dir = work_dir / "logs" / "convert"
    log_dir.mkdir(parents=True, exist_ok=True)

    if args.workers == 0:
        args.workers = max(2, min(8, (os.cpu_count() or 4) // 2))
    print(f"Converter backend: {args.backend}; image: {image}; workers: {args.workers}", flush=True)

    samples = manifest["samples"]
    if args.samples:
        wanted = {s.strip() for s in args.samples.split(",") if s.strip()}
        samples = [s for s in samples if s["sample_id"] in wanted]
    if args.limit:
        samples = samples[: args.limit]
    if not samples:
        print("No samples selected.", file=sys.stderr)
        return 2

    ready, info = docker_ready()
    if not ready:
        print(f"ERROR: Docker is not available: {info}", file=sys.stderr)
        return 2
    img = image_id(image)
    if img is None:
        if args.pull:
            print(f"Pulling {image} ...")
            subprocess.run(["docker", "pull", image], check=True)
            img = image_id(image)
        else:
            print(f"ERROR: image not present: {image}", file=sys.stderr)
            print(f"Run: docker pull {image}", file=sys.stderr)
            return 2

    status_path = work_dir / "conversion-status.json"
    results_path = work_dir / "conversion-manifest.json"
    status: dict[str, Any] = {
        "status": "running",
        "started_at": now_utc(),
        "backend": args.backend,
        "image": image,
        "image_id": img,
        "centroid_mode": args.centroid_mode,
        "workers": args.workers,
        "total": len(samples),
        "completed": 0,
        "succeeded": 0,
        "skipped_existing": 0,
        "failed": 0,
        "results": [],
    }
    write_json(status_path, status)
    lock = threading.Lock()

    def record(result: dict[str, Any]) -> None:
        with lock:
            status["results"].append(result)
            status["completed"] += 1
            if result["status"] == "succeeded":
                status["succeeded"] += 1
            elif result["status"] == "skipped_existing":
                status["skipped_existing"] += 1
            else:
                status["failed"] += 1
            write_json(status_path, status)
            print(
                f"[{status['completed']}/{status['total']}] {result['sample_id']}: "
                f"{result['status']} {result.get('elapsed_seconds', '')}",
                flush=True,
            )

    try:
        with ThreadPoolExecutor(max_workers=max(1, args.workers)) as pool:
            futures = {
                pool.submit(
                    convert_one,
                    s,
                    raw_root,
                    work_dir,
                    image,
                    args.centroid_mode,
                    args.force,
                    log_dir,
                    args.backend,
                ): s
                for s in samples
            }
            for fut in as_completed(futures):
                record(fut.result())
    except Exception as exc:  # noqa: BLE001
        status["status"] = "failed"
        status["error"] = str(exc)
        status["finished_at"] = now_utc()
        write_json(status_path, status)
        raise

    status["status"] = "succeeded_with_failures" if status["failed"] else "succeeded"
    status["finished_at"] = now_utc()
    write_json(status_path, status)
    write_json(results_path, {"backend": args.backend, "image": image, "image_id": img, "results": status["results"]})
    print(json.dumps({k: status[k] for k in ("status", "total", "succeeded", "skipped_existing", "failed")}, indent=2))
    print(f"Wrote {status_path}")
    print(f"Wrote {results_path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
