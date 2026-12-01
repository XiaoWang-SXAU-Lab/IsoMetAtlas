#!/usr/bin/env python3
"""M1 OpenMS preprocessing pilot for IsoMetAtlas.

This is a deliberately small, dependency-free harness. It will later be
replaced by the Go job orchestrator, but it is enough to validate the OpenMS
data contract and parameters on the four demo mzML files.

Steps:
  1. FeatureFinderMetabo per sample          -> features/<sample>.featureXML
  2. MapAlignerPoseClustering against QC     -> aligned/<sample>.featureXML + trafo/
  3. FeatureLinkerUnlabeledKD                -> consensus.consensusXML
  4. TextExporter / FileConverter            -> exports/*.csv / *.parquet

The run directory is never overwritten.
"""

from __future__ import annotations

import argparse
import csv
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import time
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

PROJECT_ROOT = Path(__file__).resolve().parents[1]
DEFAULT_CONFIG = PROJECT_ROOT / "configs" / "demo.json"


def now_utc() -> str:
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def write_json(path: Path, data: Any) -> None:
    path.write_text(json.dumps(data, ensure_ascii=False, indent=2), encoding="utf-8")


def run_cmd(cmd: list[str], log_dir: Path, step: str) -> dict[str, Any]:
    log_dir.mkdir(parents=True, exist_ok=True)
    (log_dir / f"{step}.cmd.txt").write_text(" ".join(cmd) + "\n", encoding="utf-8")
    stdout_path = log_dir / f"{step}.stdout.log"
    stderr_path = log_dir / f"{step}.stderr.log"
    started = time.time()
    with stdout_path.open("w", encoding="utf-8") as out, stderr_path.open("w", encoding="utf-8") as err:
        proc = subprocess.run(cmd, stdout=out, stderr=err, check=False)
    elapsed = round(time.time() - started, 3)
    result = {
        "step": step,
        "command": cmd,
        "exit_code": proc.returncode,
        "elapsed_seconds": elapsed,
        "stdout_log": str(stdout_path),
        "stderr_log": str(stderr_path),
        "started_at": now_utc(),
    }
    if proc.returncode != 0:
        raise RuntimeError(f"{step} failed with exit code {proc.returncode}; see {stderr_path}")
    return result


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


def openms_version(image: str) -> str | None:
    proc = subprocess.run(
        ["docker", "run", "--rm", image, "FeatureFinderMetabo", "--help"],
        capture_output=True,
        text=True,
        check=False,
    )
    match = re.search(r"Version:\s*([^,\n]+)", (proc.stdout or "") + (proc.stderr or ""))
    return match.group(1).strip() if match else None


def main() -> int:
    parser = argparse.ArgumentParser(description="IsoMetAtlas M1 OpenMS preprocessing pilot")
    parser.add_argument("--config", default=str(DEFAULT_CONFIG), help="run configuration JSON")
    parser.add_argument("--dry-run", action="store_true", help="print commands without running them")
    parser.add_argument(
        "--steps",
        default="features,align,link,export",
        help="comma-separated subset: features,align,link,export",
    )
    parser.add_argument("--pull", action="store_true", help="docker pull the configured image first")
    args = parser.parse_args()

    config_path = Path(args.config).resolve()
    config = json.loads(config_path.read_text(encoding="utf-8"))
    steps = {s.strip() for s in args.steps.split(",") if s.strip()}

    input_root = Path(config["input_root"]).resolve()
    output_dir = Path(config["output_dir"])
    if not output_dir.is_absolute():
        output_dir = PROJECT_ROOT / output_dir
    run_dir = output_dir.resolve()
    if run_dir.exists() and any(run_dir.iterdir()):
        print(f"ERROR: run directory already exists and is not empty: {run_dir}", file=sys.stderr)
        print("Change run_id/output_dir instead of overwriting a completed run.", file=sys.stderr)
        return 2

    samples = config["samples"]
    reference_id = config.get("reference_sample", "QC")
    sample_by_id = {s["id"]: s for s in samples}
    if reference_id not in sample_by_id:
        print(f"ERROR: reference_sample {reference_id!r} is not in samples", file=sys.stderr)
        return 2

    for s in samples:
        p = input_root / s["file"]
        if not p.exists():
            print(f"ERROR: input not found: {p}", file=sys.stderr)
            return 2

    image = config["openms"]["image"]
    ready, info = docker_ready()
    if not ready:
        print(f"ERROR: Docker is not available: {info}", file=sys.stderr)
        print("Start Docker Desktop (Linux containers) and retry.", file=sys.stderr)
        return 2
    img_id = image_id(image)
    if img_id is None:
        if args.pull:
            print(f"Pulling {image} ...")
            subprocess.run(["docker", "pull", image], check=True)
            img_id = image_id(image)
        else:
            print(f"ERROR: image not present locally: {image}", file=sys.stderr)
            print(f"Run: docker pull {image}", file=sys.stderr)
            return 2

    run_dir.mkdir(parents=True, exist_ok=True)
    for sub in ("logs", "features", "aligned", "aligned/trafo", "exports"):
        (run_dir / sub).mkdir(parents=True, exist_ok=True)

    warnings: list[str] = []
    manifest: dict[str, Any] = {
        "project": config.get("project", "IsoMetAtlas"),
        "run_id": config.get("run_id", run_dir.name),
        "status": "running",
        "created_at": now_utc(),
        "config": str(config_path),
        "input_root": str(input_root),
        "run_dir": str(run_dir),
        "openms": {"image": image, "image_id": img_id, "version": openms_version(image)},
        "docker": info,
        "inputs": [],
        "code": [],
        "steps": [],
        "outputs": [],
        "notes": config.get("notes", []),
    }

    for s in samples:
        p = input_root / s["file"]
        manifest["inputs"].append(
            {
                "id": s["id"],
                "role": s.get("role"),
                "path": str(p),
                "bytes": p.stat().st_size,
                "sha256": sha256_file(p),
            }
        )
    for p in (config_path, Path(__file__).resolve()):
        manifest["code"].append({"path": str(p), "sha256": sha256_file(p)})

    write_json(run_dir / "manifest.json", manifest)
    write_json(run_dir / "config.used.json", config)
    (run_dir / "STATUS").write_text("running\n", encoding="utf-8")

    mount_input = f"{input_root.as_posix()}:/data:ro"
    mount_work = f"{run_dir.as_posix()}:/work"
    base = ["docker", "run", "--rm", "-v", mount_input, "-v", mount_work, image]
    threads = config["openms"].get("threads")
    threads_args = ["-threads", str(threads)] if threads else []

    def container_path(sample: dict[str, Any]) -> str:
        return "/data/" + str(sample["file"]).replace("\\", "/").lstrip("/")

    def manifest_step(step: dict[str, Any]) -> None:
        manifest["steps"].append(step)
        write_json(run_dir / "manifest.json", manifest)

    try:
        # 1. Feature detection per sample
        if "features" in steps:
            for s in samples:
                out = f"/work/features/{s['id']}.featureXML"
                cmd = base + [
                    "FeatureFinderMetabo",
                    "-in",
                    container_path(s),
                    "-out",
                    out,
                    *threads_args,
                    *config["openms"]["feature_finder"].get("extra_args", []),
                ]
                if args.dry_run:
                    print(" ".join(cmd))
                else:
                    manifest_step(run_cmd(cmd, run_dir / "logs", f"featurefinder-{s['id']}"))

        # 2. RT alignment against the reference sample (pairwise, explicit outputs)
        if "align" in steps:
            ref_feature = run_dir / "features" / f"{reference_id}.featureXML"
            if not ref_feature.exists():
                raise RuntimeError(f"reference featureXML missing: {ref_feature}")
            shutil.copyfile(ref_feature, run_dir / "aligned" / f"{reference_id}.featureXML")
            ref_container = f"/work/features/{reference_id}.featureXML"
            for s in samples:
                if s["id"] == reference_id:
                    continue
                in_sample = f"/work/features/{s['id']}.featureXML"
                out_sample = f"/work/aligned/{s['id']}.featureXML"
                out_ref = f"/work/aligned/{s['id']}__ref_{reference_id}.featureXML"
                trafo_sample = f"/work/aligned/trafo/{s['id']}.trafoXML"
                trafo_ref = f"/work/aligned/trafo/{s['id']}__ref_{reference_id}.trafoXML"
                cmd = base + [
                    "MapAlignerPoseClustering",
                    "-in",
                    in_sample,
                    ref_container,
                    "-reference:file",
                    ref_container,
                    "-out",
                    out_sample,
                    out_ref,
                    "-trafo_out",
                    trafo_sample,
                    trafo_ref,
                    *threads_args,
                    *config["openms"]["aligner"].get("extra_args", []),
                ]
                if args.dry_run:
                    print(" ".join(cmd))
                else:
                    result = run_cmd(cmd, run_dir / "logs", f"align-{s['id']}")
                    manifest_step(result)
                    stderr_text = Path(result["stderr_log"]).read_text(encoding="utf-8", errors="replace")
                    if "Alignment failed" in stderr_text:
                        warnings.append(f"align-{s['id']}: MapAlignerPoseClustering reported failure; see {result['stderr_log']}")
                        manifest["warnings"] = warnings
                        write_json(run_dir / "manifest.json", manifest)

        # 3. Cross-sample feature linking
        if "link" in steps:
            aligned = [f"/work/aligned/{s['id']}.featureXML" for s in samples]
            cmd = base + [
                "FeatureLinkerUnlabeledKD",
                "-in",
                *aligned,
                "-out",
                "/work/consensus.consensusXML",
                *threads_args,
                *config["openms"]["linker"].get("extra_args", []),
            ]
            if args.dry_run:
                print(" ".join(cmd))
            else:
                manifest_step(run_cmd(cmd, run_dir / "logs", "link"))

        # 4. Export
        if "export" in steps:
            consensus = run_dir / "consensus.consensusXML"
            if not consensus.exists():
                raise RuntimeError(f"consensusXML missing: {consensus}")
            cmd = base + [
                "TextExporter",
                "-in",
                "/work/consensus.consensusXML",
                "-out",
                "/work/exports/consensus.tsv",
            ]
            if args.dry_run:
                print(" ".join(cmd))
            else:
                manifest_step(run_cmd(cmd, run_dir / "logs", "export-text"))

            for s in samples:
                cmd = base + [
                    "TextExporter",
                    "-in",
                    f"/work/features/{s['id']}.featureXML",
                    "-out",
                    f"/work/exports/{s['id']}.tsv",
                    "-feature:add_metavalues",
                    "1",
                ]
                if args.dry_run:
                    print(" ".join(cmd))
                else:
                    manifest_step(run_cmd(cmd, run_dir / "logs", f"export-features-{s['id']}"))

            # OpenMS 3.6 supports consensus parquet; keep a CSV/TSV export as the
            # stable, inspectable contract and add parquet when the tool accepts it.
            cmd = base + [
                "FileConverter",
                "-in",
                "/work/consensus.consensusXML",
                "-out",
                "/work/exports/consensus.consensusparquet",
                "-out_type",
                "consensusparquet",
            ]
            if args.dry_run:
                print(" ".join(cmd))
            else:
                try:
                    manifest_step(run_cmd(cmd, run_dir / "logs", "export-parquet"))
                except RuntimeError as exc:
                    manifest["notes"].append(f"parquet export failed (non-fatal): {exc}")

        if not args.dry_run:
            for p in sorted(run_dir.rglob("*")):
                if p.is_file() and p.name not in {"manifest.json", "STATUS"} and "logs" not in p.parts:
                    manifest["outputs"].append(
                        {"path": str(p), "bytes": p.stat().st_size, "sha256": sha256_file(p)}
                    )
            manifest["status"] = "succeeded_with_warnings" if warnings else "succeeded"
            manifest["warnings"] = warnings
            manifest["finished_at"] = now_utc()
            write_json(run_dir / "manifest.json", manifest)
            (run_dir / "STATUS").write_text(manifest["status"] + "\n", encoding="utf-8")
            with (run_dir / "audit-sha256.csv").open("w", newline="", encoding="utf-8") as fh:
                writer = csv.writer(fh)
                writer.writerow(["kind", "id_or_path", "bytes", "sha256"])
                for item in manifest["inputs"]:
                    writer.writerow(["input", item["path"], item["bytes"], item["sha256"]])
                for item in manifest["code"]:
                    writer.writerow(["code", item["path"], "", item["sha256"]])
                for item in manifest["outputs"]:
                    writer.writerow(["output", item["path"], item["bytes"], item["sha256"]])
            print(f"OK: {run_dir}")
            print(f"Features: {run_dir / 'features'}")
            print(f"Consensus: {run_dir / 'consensus.consensusXML'}")
            print(f"Exports: {run_dir / 'exports'}")
            print(f"Manifest: {run_dir / 'manifest.json'}")
        else:
            print("Dry run only; no files were produced.")
        return 0
    except Exception as exc:  # noqa: BLE001 - keep partial outputs and record the failure
        manifest["status"] = "failed"
        manifest["error"] = str(exc)
        manifest["finished_at"] = now_utc()
        write_json(run_dir / "manifest.json", manifest)
        (run_dir / "STATUS").write_text("failed\n", encoding="utf-8")
        print(f"FAILED: {exc}", file=sys.stderr)
        print(f"Partial run kept at: {run_dir}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
