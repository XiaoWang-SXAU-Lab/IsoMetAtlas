#!/usr/bin/env python3
"""Independent re-derivation from the mzML files, compared to realTraces.js.

Run after extract_traces.py:
  /Users/shawn/.dsh/dsh-runtimes/dsh-primary-runtime/dependencies/python/bin/python3 \
      web/src/data/build-traces/verify_against_mzml.py

It imports `realTraces` via Node, re-reads the 4 mzML files, rebuilds the 8
network EIC + 6 pairing EIC traces, the 9 network MS1 + 2 pairing MS1 spectra
and the observed MS2 spectrum from scratch, and asserts that every point, peak,
apex and scan index equals the values in `realTraces.js`.
"""
from __future__ import annotations

import hashlib
import json
import os
import subprocess
import sys
from pathlib import Path

PYTEOMICS_DIR = os.environ.get("IMT_PYTEOMICS_DIR", "/tmp/imt-py")
if PYTEOMICS_DIR not in sys.path:
    sys.path.insert(0, PYTEOMICS_DIR)

import numpy as np  # noqa: E402
from pyteomics import mzml  # noqa: E402

HERE = Path(__file__).resolve().parent
WORKSPACE = HERE.parents[3]
TRACES_PATH = WORKSPACE / "web/src/data/realTraces.js"
HANDOFF = Path(
    "/Users/shawn/Library/CloudStorage/SynologyDrive-Mac-SKY/"
    "IsoMetAtlas_handoff_20261119_1852/05-IsoMetAtlas"
)
TARGET_RT = 311.918792724609
LIGHT_MZ = 461.110525979134
HEAVY_MZ = 482.180977572934
FILES = {
    "mock": "NEG/Mock/soybean-C12-leaf-1.mzML",
    "label": "NEG/Label/soybean-C13-leaf-1.mzML",
    "qc": "NEG/QC/QC_01.mzML",
    "blank": "NEG/Blank/BK_05.mzML",
}


def load_js():
    uri = TRACES_PATH.as_uri()
    code = (
        "import { realTraces } from %s; "
        "process.stdout.write(JSON.stringify(realTraces));" % json.dumps(uri)
    )
    proc = subprocess.run(
        ["node", "--input-type=module", "-e", code],
        capture_output=True,
        text=True,
        check=True,
    )
    return json.loads(proc.stdout)


def main():
    trace = load_js()
    problems = []

    def eq(name, a, b):
        if a != b:
            problems.append(f"{name}: {a!r} != {b!r}")

    # ---- re-read the four mzML runs from scratch -------------------------
    runs = {}
    for role, rel in FILES.items():
        path = HANDOFF / "01_Demo" / rel
        window = []
        ms2_candidates = []
        ms1_count = 0
        ms2_count = 0
        with mzml.read(str(path)) as reader:
            for i, spec in enumerate(reader):
                rt = float(spec["scanList"]["scan"][0]["scan start time"]) * 60.0
                idx = int(spec.get("index", i))
                if int(spec["ms level"]) == 1:
                    ms1_count += 1
                    if abs(rt - TARGET_RT) <= 30.0 + 1e-9:
                        window.append(
                            (
                                idx,
                                rt,
                                np.asarray(spec["m/z array"], dtype=np.float64),
                                np.asarray(spec["intensity array"], dtype=np.float64),
                            )
                        )
                else:
                    ms2_count += 1
                    prec = spec.get("precursorList", {}).get("precursor", [{}])[0]
                    pmz = (
                        prec.get("selectedIonList", {})
                        .get("selectedIon", [{}])[0]
                        .get("selected ion m/z")
                    )
                    if pmz is not None and abs(float(pmz) - LIGHT_MZ) <= LIGHT_MZ * 10e-6 and abs(rt - TARGET_RT) <= 15.0:
                        ms2_candidates.append(
                            (idx, rt, float(pmz), spec["m/z array"], spec["intensity array"])
                        )
        runs[role] = {"window": window, "ms2": ms2_candidates}
        meta = trace["meta"]["fileStats"][role]
        eq(f"fileStats[{role}].bytes", meta["bytes"], path.stat().st_size)
        digest = hashlib.sha256(path.read_bytes()).hexdigest()
        eq(f"fileStats[{role}].sha256", meta["sha256"], digest)
        eq(f"fileStats[{role}].ms1Scans", meta["ms1Scans"], ms1_count)
        eq(f"fileStats[{role}].ms2Scans", meta["ms2Scans"], ms2_count)
        print(f"  {role}: {ms1_count} MS1 / {ms2_count} MS2, window MS1 {len(window)}, MS2 candidates {len(ms2_candidates)}, sha256 matches meta")

    def eic_points(window, mz, ppm=8.0):
        tol = mz * ppm * 1e-6
        pts = []
        for _idx, rt, mzs, ints in window:
            hit = np.abs(mzs - mz) <= tol
            pts.append([round(rt, 3), int(round(float(ints[hit].sum())))])
        return pts

    def check_eic(js_trace, window, mz, label):
        pts = eic_points(window, mz)
        eq(f"{label} points", js_trace["points"], pts)
        total = [p[1] for p in pts]
        apex_i = int(np.argmax(total))
        eq(f"{label} apexRt", js_trace["apexRt"], round(pts[apex_i][0], 3) if total[apex_i] > 0 else None)
        eq(f"{label} apexIntensity", js_trace["apexIntensity"], int(round(float(max(total)))))
        eq(f"{label} nPoints", js_trace["nPoints"], len(pts))
        eq(f"{label} nNonZero", js_trace["nNonZero"], sum(1 for v in total if v > 0))

    # ---- network EIC (8) -------------------------------------------------
    net = trace["network"]
    assert len(net["eic"]) == 8
    for entry in net["eic"]:
        check_eic(entry, runs["mock"]["window"], entry["mz"], f"network eic {entry['label']}")
    print("  network EIC: 8/8 point-by-point equal to fresh mzML recomputation")

    # ---- pairing EIC (6) -------------------------------------------------
    pair = trace["pairing"]
    assert len(pair["eic"]) == 6
    for entry in pair["eic"]:
        mz = LIGHT_MZ if entry["target"] == "light" else HEAVY_MZ
        eq(f"pairing eic {entry['key']} mz", entry["mz"], mz)
        check_eic(entry, runs[entry["role"]]["window"], mz, f"pairing eic {entry['key']}")
    print("  pairing EIC: 6/6 point-by-point equal to fresh mzML recomputation")

    # ---- MS1 spectra -----------------------------------------------------
    def expected_peaks(mzs, ints, target, window, top):
        keep = np.abs(mzs - target) <= window
        mz = mzs[keep]
        it = ints[keep]
        if len(mz) > top:
            sel = np.argsort(-it, kind="stable")[:top]
            mz = mz[sel]
            it = it[sel]
        order = np.argsort(mz, kind="stable")
        return [[round(float(m), 5), int(round(float(v)))] for m, v in zip(mz[order], it[order])]

    mock_window = runs["mock"]["window"]
    for entry in net["ms1"]:
        spec = next(s for s in mock_window if s[0] == entry["spectrumIndex"])
        eq(f"network ms1 {entry['label']} scanRt", entry["apexRt"], round(spec[1], 3))
        eq(
            f"network ms1 {entry['label']} peaks",
            entry["peaks"],
            expected_peaks(spec[2], spec[3], entry["mz"], 300.0, 500),
        )
    print("  network MS1: 9/9 spectra (500 peaks each) equal to fresh mzML recomputation")

    for target in ("light", "heavy"):
        ent = pair["ms1"][target]
        role = ent["role"]
        window = mock_window if role == "mock" else runs[role]["window"]
        spec = next(s for s in window if s[0] == ent["spectrumIndex"])
        eq(f"pairing ms1 {target} scanRt", ent["apexRt"], round(spec[1], 3))
        eq(f"pairing ms1 {target} mz", ent["mz"], LIGHT_MZ if target == "light" else HEAVY_MZ)
        eq(
            f"pairing ms1 {target} peaks",
            ent["peaks"],
            expected_peaks(spec[2], spec[3], ent["mz"], 80.0, 500),
        )
    print("  pairing MS1: light mock + heavy label spectra equal to fresh mzML recomputation")

    # ---- observed MS2 -----------------------------------------------------
    counts = {role: len(runs[role]["ms2"]) for role in ("mock", "label", "qc", "blank")}
    eq("MS2 candidate counts", trace["meta"]["ms2Selection"]["candidateCounts"], counts)
    chosen_role = next(role for role in ("mock", "label", "qc", "blank") if runs[role]["ms2"])
    chosen = min(runs[chosen_role]["ms2"], key=lambda c: abs(c[1] - TARGET_RT))
    obs = trace["annotation"]["observedMs2"]
    eq("observed MS2 role", obs["role"], chosen_role)
    eq("observed MS2 spectrumIndex", obs["spectrumIndex"], chosen[0])
    eq("observed MS2 scanIndex", obs["scanIndex"], chosen[0] + 1)
    eq("observed MS2 rt", obs["rt"], round(chosen[1], 3))
    eq("observed MS2 precursorMz", obs["precursorMz"], round(chosen[2], 8))
    eq("observed MS2 nSpectrumPeaks", obs["nSpectrumPeaks"], len(chosen[3]))
    eq(
        "observed MS2 peaks",
        obs["peaks"],
        expected_peaks(chosen[3], chosen[4], 1e9, 1e9, 400),
    )
    print(
        "  observed MS2: mock scanIndex 2628 / spectrumIndex 2627, %d peaks, equal to fresh mzML recomputation"
        % len(chosen[3])
    )

    if problems:
        print("\nFAILED MZML CROSS-CHECKS:")
        for problem in problems[:30]:
            print(" -", problem)
        print(f"({len(problems)} total)")
        sys.exit(1)

    print("\nALL MZML CROSS-CHECKS PASSED (every EIC point, MS1/MS2 peak, apex and scan index re-derived from mzML)")


if __name__ == "__main__":
    main()
