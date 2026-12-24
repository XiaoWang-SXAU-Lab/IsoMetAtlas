#!/usr/bin/env python3
"""Extract real EIC / MS1 / MS2 traces for the IsoMetAtlas real-data v1 frontend.

Writes ONLY `web/src/data/realTraces.js` (plus nothing else). Source data:
  * legacy IsoMetAtlas evidence JSON: network.json, pairs.json, annotations.json
  * 4 real negative-mode mzML files (BK_05, QC_01, soybean-C12-leaf-1,
    soybean-C13-leaf-1) under 01_Demo/NEG/.

Important details (see docs/frontend-real-data-contract.md, "File 2"):
  * mzML `scan start time` in this dataset is in MINUTES (UO:0000031); it is
    multiplied by 60 to get native RT in seconds. No alignment / smoothing /
    interpolation is applied; x is the native scan time.
  * EIC: for each MS1 scan with |RT - target RT| <= 30 s, sum the intensities
    of all peaks within 8 ppm of the target m/z. Scans with no hit are kept
    as [rt, 0]. Every run gives 72 MS1 scans in the window.
  * MS1: network = scan nearest the target RT (mock sample); pairing = scan at
    the EIC apex RT of light (mock) / heavy (label). Peaks within +/-300 m/z
    (network) or +/-80 m/z (pairing) of the target m/z, top 500 by intensity,
    then sorted by m/z ascending.
  * MS2: MS2 scans whose precursor is within 10 ppm of the light m/z
    461.110525979134 and whose RT is within 15 s of 311.918792724609; samples
    tried in the order mock, label, qc, blank; the scan nearest the target RT
    wins; top 400 peaks by intensity then sorted by m/z.

Run with the bundled Python (pyteomics 5.0.2 + psims must be importable):
  /Users/shawn/.dsh/dsh-runtimes/dsh-primary-runtime/dependencies/python/bin/python3 \
      web/src/data/build-traces/extract_traces.py

The helper prints a verification summary and writes `web/src/data/realTraces.js`.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import sys
import time
from datetime import datetime
from pathlib import Path

# pyteomics + psims live outside the bundled site-packages; allow override.
PYTEOMICS_DIR = os.environ.get("IMT_PYTEOMICS_DIR", "/tmp/imt-py")
if PYTEOMICS_DIR not in sys.path:
    sys.path.insert(0, PYTEOMICS_DIR)

import numpy as np  # noqa: E402
from pyteomics import mzml  # noqa: E402

WORKSPACE = Path(__file__).resolve().parents[4]
DEFAULT_HANDOFF = Path(
    "/Users/shawn/Library/CloudStorage/SynologyDrive-Mac-SKY/"
    "IsoMetAtlas_handoff_20261119_1852/05-IsoMetAtlas"
)

CLUSTER_ID = "CL0007"
SELECTED_NODE_ID = "D717536366902097f22bfad9d839defdf:CP26086"
SELECTED_LABEL = "M461T312_3_NEG"
PAIR_ID = "P01092"
COMPOUND = "daidzin"
TARGET_RT = 311.918792724609
LIGHT_MZ = 461.110525979134
HEAVY_MZ = 482.180977572934

PPM = 8.0
RT_WINDOW_SEC = 30.0
MZ_WINDOW_NETWORK = 300.0
MZ_WINDOW_PAIRING = 80.0
MS2_PRECURSOR_PPM = 10.0
MS2_RT_WINDOW_SEC = 15.0
MS1_TOP_PEAKS = 500
MS2_TOP_PEAKS = 400

RT_DECIMALS = 3
MZ_DECIMALS = 5

# role -> (sample name, relative path under 01_Demo/, mzML file)
ROLE_FILES = {
    "mock": ("soybean-C12-leaf-1", "NEG/Mock/soybean-C12-leaf-1.mzML"),
    "label": ("soybean-C13-leaf-1", "NEG/Label/soybean-C13-leaf-1.mzML"),
    "qc": ("QC_01", "NEG/QC/QC_01.mzML"),
    "blank": ("BK_05", "NEG/Blank/BK_05.mzML"),
}
SAMPLE_ORDER = ["mock", "label", "qc", "blank"]

# Human labels for the six P01092 EIC traces, in contract order.
PAIRING_EIC_SPECS = [
    # key, role, target, human label
    ("mock-light", "mock", "light", "Mock light (12C)"),
    ("label-heavy", "label", "heavy", "Label heavy (13C)"),
    ("qc-light", "qc", "light", "QC light"),
    ("qc-heavy", "qc", "heavy", "QC heavy"),
    ("blank-light", "blank", "light", "Blank light"),
    ("blank-heavy", "blank", "heavy", "Blank heavy"),
]


# ---------------------------------------------------------------------------
# small helpers
# ---------------------------------------------------------------------------
def r3(value):
    return round(float(value), RT_DECIMALS)


def r5(value):
    return round(float(value), MZ_DECIMALS)


def rint(value):
    return int(round(float(value)))


def scan_number(spectrum_id):
    return int(str(spectrum_id).rsplit("scan=", 1)[1])


def sha256_file(path):
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for chunk in iter(lambda: handle.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def select_peaks(mz, intensity, target_mz, mz_window, top_n):
    """Peaks within target_mz +/- mz_window: top N by intensity, sorted by m/z.

    Returns (peaks, n_in_window, n_kept, target_hits) where peaks is a list of
    [mz, intensity] pairs (m/z rounded to 5 decimals, intensity to integer) and
    target_hits lists the kept peaks inside the EIC 8 ppm window of target_mz.
    """
    mz = np.asarray(mz, dtype=np.float64)
    intensity = np.asarray(intensity, dtype=np.float64)
    keep = np.abs(mz - target_mz) <= mz_window
    n_in_window = int(keep.sum())
    mzs = mz[keep]
    ints = intensity[keep]
    if len(mzs) > top_n:
        # argsort(-intensity) is deterministic for ties via stable sort.
        idx = np.argsort(-ints, kind="stable")[:top_n]
        mzs = mzs[idx]
        ints = ints[idx]
    order = np.argsort(mzs, kind="stable")
    mzs = mzs[order]
    ints = ints[order]
    peaks = [[r5(m), rint(v)] for m, v in zip(mzs, ints)]
    hit = np.abs(mzs - target_mz) <= target_mz * PPM * 1e-6
    target_hits = [[r5(m), rint(v)] for m, v in zip(mzs[hit], ints[hit])]
    return peaks, n_in_window, len(peaks), target_hits


# ---------------------------------------------------------------------------
# mzML reading (one pass per file)
# ---------------------------------------------------------------------------
def read_run(role, path, target_rt):
    """Read one mzML run once and keep only what the traces need.

    Returns a dict with run stats, every MS1 spectrum inside the +/-30 s EIC
    window, and every MS2 spectrum that passes the CP26086 precursor/RT test.
    """
    sample, rel_path = ROLE_FILES[role]
    stats = {
        "sample": sample,
        "role": role,
        "path": rel_path,
        "bytes": path.stat().st_size,
        "sha256": None,
        "ms1Scans": 0,
        "ms2Scans": 0,
        "totalSpectra": 0,
        "rtRangeSec": [None, None],
    }
    window_ms1 = []
    ms2_candidates = []
    # per-sample RT range over ALL spectra (MS1 + MS2), plus per-level ranges
    rt_min, rt_max = float("inf"), float("-inf")
    ms1_rt_min, ms1_rt_max = float("inf"), float("-inf")
    ms2_rt_min, ms2_rt_max = float("inf"), float("-inf")
    print(f"  reading {rel_path} ...", flush=True)
    started = time.time()
    with mzml.read(str(path)) as reader:
        for fallback_index, spectrum in enumerate(reader):
            ms_level = int(spectrum.get("ms level", 0))
            scan = spectrum["scanList"]["scan"][0]
            # Native mzML scan time is in minutes in this dataset -> seconds.
            rt_minutes = float(scan["scan start time"])
            rt = rt_minutes * 60.0
            rt_min = min(rt_min, rt)
            rt_max = max(rt_max, rt)
            spec_index = int(spectrum.get("index", fallback_index))
            spec_id = spectrum.get("id")
            scan_no = scan_number(spec_id)

            if ms_level == 1:
                stats["ms1Scans"] += 1
                ms1_rt_min = min(ms1_rt_min, rt)
                ms1_rt_max = max(ms1_rt_max, rt)
                if abs(rt - target_rt) <= RT_WINDOW_SEC + 1e-9:
                    window_ms1.append(
                        {
                            "spectrumIndex": spec_index,
                            "scanIndex": scan_no,
                            "rt": rt,
                            "mz": np.asarray(spectrum["m/z array"], dtype=np.float64),
                            "intensity": np.asarray(
                                spectrum["intensity array"], dtype=np.float64
                            ),
                        }
                    )
            elif ms_level == 2:
                stats["ms2Scans"] += 1
                ms2_rt_min = min(ms2_rt_min, rt)
                ms2_rt_max = max(ms2_rt_max, rt)
                precursor = spectrum.get("precursorList", {}).get("precursor", [{}])[0]
                selected_ion = (
                    precursor.get("selectedIonList", {})
                    .get("selectedIon", [{}])[0]
                )
                precursor_mz = selected_ion.get("selected ion m/z")
                if precursor_mz is not None:
                    precursor_mz = float(precursor_mz)
                    in_ppm = abs(precursor_mz - LIGHT_MZ) <= LIGHT_MZ * (
                        MS2_PRECURSOR_PPM * 1e-6
                    )
                    in_rt = abs(rt - target_rt) <= MS2_RT_WINDOW_SEC + 1e-9
                    if in_ppm and in_rt:
                        activation = precursor.get("activation", {}) or {}
                        collision_energy = activation.get("collision energy")
                        activation_name = next(
                            (
                                key
                                for key in activation
                                if key != "collision energy"
                            ),
                            None,
                        )
                        isolation = precursor.get("isolationWindow", {}) or {}
                        ms2_candidates.append(
                            {
                                "spectrumIndex": spec_index,
                                "scanIndex": scan_no,
                                "rt": rt,
                                "precursorMz": precursor_mz,
                                "precursorCharge": selected_ion.get("charge state"),
                                "collisionEnergy": (
                                    float(collision_energy)
                                    if collision_energy is not None
                                    else None
                                ),
                                "activation": activation_name,
                                "isolationWindow": {
                                    "targetMz": isolation.get("isolation window target m/z"),
                                    "lowerOffset": isolation.get("isolation window lower offset"),
                                    "upperOffset": isolation.get("isolation window upper offset"),
                                },
                                "mz": np.asarray(spectrum["m/z array"], dtype=np.float64),
                                "intensity": np.asarray(
                                    spectrum["intensity array"], dtype=np.float64
                                ),
                                "defaultArrayLength": int(
                                    spectrum.get("defaultArrayLength", 0)
                                ),
                            }
                        )
            stats["totalSpectra"] += 1
    stats["rtRangeSec"] = [round(rt_min, 3), round(rt_max, 3)]
    stats["ms1RtRangeSec"] = [round(ms1_rt_min, 3), round(ms1_rt_max, 3)]
    stats["ms2RtRangeSec"] = [round(ms2_rt_min, 3), round(ms2_rt_max, 3)]
    stats["sha256"] = sha256_file(path)
    stats["_elapsedSec"] = round(time.time() - started, 1)
    assert len(window_ms1) == 72, (role, len(window_ms1))
    return stats, window_ms1, ms2_candidates


# ---------------------------------------------------------------------------
# EIC + apex
# ---------------------------------------------------------------------------
def build_eic(window_ms1, mz, ppm=PPM):
    """Summed-intensity EIC over ALL MS1 scans in the window (zeros included)."""
    tol = mz * ppm * 1e-6
    points = []
    hit_counts = []
    for spec in window_ms1:
        mzs = spec["mz"]
        ints = spec["intensity"]
        hit = np.abs(mzs - mz) <= tol
        total = float(ints[hit].sum())
        points.append([r3(spec["rt"]), rint(total)])
        hit_counts.append(int(hit.sum()))
    total = np.array([p[1] for p in points], dtype=np.float64)
    apex_i = int(np.argmax(total))
    apex_intensity = float(total[apex_i])
    return {
        "points": points,
        "apexIndex": apex_i,
        "apexRt": r3(points[apex_i][0]) if apex_intensity > 0 else None,
        "apexIntensity": rint(apex_intensity),
        "nPoints": len(points),
        "nNonZero": int((total > 0).sum()),
        "maxPeaksPerScan": max(hit_counts) if hit_counts else 0,
    }


def nearest_scan(window_ms1, rt):
    """Index (into window_ms1) of the MS1 scan nearest `rt`."""
    return min(range(len(window_ms1)), key=lambda i: abs(window_ms1[i]["rt"] - rt))


def scan_peaks_obj(spec, target_mz, mz_window, top_n):
    peaks, n_in_window, n_kept, target_hits = select_peaks(
        spec["mz"], spec["intensity"], target_mz, mz_window, top_n
    )
    return {
        "spectrumIndex": spec["spectrumIndex"],
        "scanIndex": spec["scanIndex"],
        "scanRt": r3(spec["rt"]),
        "nPeaks": n_kept,
        "nPeaksInWindow": n_in_window,
        "nSpectrumPeaks": int(len(spec["mz"])),
        "targetHits": target_hits,
        "peaks": peaks,
    }


# ---------------------------------------------------------------------------
# main extraction
# ---------------------------------------------------------------------------
def extract(handoff: Path, out_path: Path):
    evidence_dir = handoff / "04_Dashboard/data/sample-ingest"
    with open(evidence_dir / "network.json", encoding="utf-8") as handle:
        network_json = json.load(handle)
    with open(evidence_dir / "pairs.json", encoding="utf-8") as handle:
        pairs_json = json.load(handle)
    with open(evidence_dir / "annotations.json", encoding="utf-8") as handle:
        annotations_json = json.load(handle)

    nodes = network_json["nodes"]
    edges = network_json["edges"]
    node_by_id = {n["node_id"]: n for n in nodes}
    cluster_nodes = [n for n in nodes if n.get("cluster") == CLUSTER_ID]
    assert len(cluster_nodes) == 8, len(cluster_nodes)
    selected = node_by_id[SELECTED_NODE_ID]
    assert selected["label"] == SELECTED_LABEL
    assert abs(selected["mz"] - LIGHT_MZ) < 1e-9
    assert abs(selected["rt"] - TARGET_RT) < 1e-9

    pair = next(p for p in pairs_json["pairs"] if p.get("pair_id") == PAIR_ID)
    assert abs(pair["light_mz"] - LIGHT_MZ) < 1e-9
    assert abs(pair["heavy_mz"] - HEAVY_MZ) < 1e-9
    assert abs(pair["rt"] - TARGET_RT) < 1e-9
    assert pair["node_id"] == SELECTED_NODE_ID

    annotation = next(
        a
        for a in annotations_json["annotations"]
        if a.get("node_id") == SELECTED_NODE_ID and a.get("pair_id") == PAIR_ID
    )
    assert annotation["compound"] == COMPOUND

    # ---- target sets -----------------------------------------------------
    incident_edges = [
        e
        for e in edges
        if e["from_node"] == SELECTED_NODE_ID or e["to_node"] == SELECTED_NODE_ID
    ]
    assert len(incident_edges) == 4, len(incident_edges)
    neighbor_ids = []
    for edge in incident_edges:
        other = (
            edge["to_node"]
            if edge["from_node"] == SELECTED_NODE_ID
            else edge["from_node"]
        )
        if other not in neighbor_ids:
            neighbor_ids.append(other)
    assert len(neighbor_ids) == 4, neighbor_ids
    assert set(neighbor_ids) == {
        "D717536366902097f22bfad9d839defdf:CP26014",
        "M415T312_NEG",
        "D717536366902097f22bfad9d839defdf:CP25610",
        "M503T312_NEG",
    }, neighbor_ids

    # Network EIC order: selected first, then remaining CL0007 members by
    # degree descending, mock_area descending, label ascending.  The first 6
    # entries are therefore the selected node + its 5 highest-degree partners.
    rest_nodes = sorted(
        (n for n in cluster_nodes if n["node_id"] != SELECTED_NODE_ID),
        key=lambda n: (
            -int(n.get("degree") or 0),
            -float(n.get("mock_area") or 0.0),
            n["label"],
        ),
    )
    eic_nodes = [selected] + rest_nodes

    # Network MS1 order: selected, 4 incident neighbors (edge order), then the
    # remaining cluster nodes (cluster JSON order).
    ms1_nodes = [selected]
    for node_id in neighbor_ids:
        ms1_nodes.append(node_by_id[node_id])
    for node in cluster_nodes:
        if node["node_id"] not in {n["node_id"] for n in ms1_nodes}:
            ms1_nodes.append(node)
    assert len(ms1_nodes) == 9, [n["label"] for n in ms1_nodes]
    assert len({n["node_id"] for n in ms1_nodes}) == 9

    # ---- read all 4 runs once -------------------------------------------
    print("Reading mzML runs (one pass each; only the trace-relevant spectra kept):")
    runs = {}
    for role in ["mock", "label", "qc", "blank"]:
        sample, rel_path = ROLE_FILES[role]
        stats, window_ms1, ms2_candidates = read_run(
            role, handoff / "01_Demo" / rel_path, TARGET_RT
        )
        runs[role] = {
            "stats": stats,
            "window_ms1": window_ms1,
            "ms2_candidates": ms2_candidates,
        }
        print(
            "    -> {role}: {ms1} MS1 / {ms2} MS2 scans, {total} spectra, RT {lo:.1f}-{hi:.1f} s, "
            "{win} MS1 in +/-30 s, {cand} MS2 precursor candidates".format(
                role=role,
                ms1=stats["ms1Scans"],
                ms2=stats["ms2Scans"],
                total=stats["totalSpectra"],
                lo=stats["rtRangeSec"][0],
                hi=stats["rtRangeSec"][1],
                win=len(window_ms1),
                cand=len(ms2_candidates),
            ),
            flush=True,
        )

    # ---- network EIC (mock, all 8 cluster nodes) -------------------------
    print("Building network EIC traces (mock, 8 CL0007 nodes, 8 ppm, 72 scans each)...")
    network_eic = []
    for node in eic_nodes:
        eic = build_eic(runs["mock"]["window_ms1"], node["mz"])
        network_eic.append(
            {
                "nodeId": node["node_id"],
                "label": node["label"],
                "mz": node["mz"],
                "rt": node["rt"],
                "selected": node["node_id"] == SELECTED_NODE_ID,
                "degree": node.get("degree"),
                "apexRt": eic["apexRt"],
                "apexIntensity": eic["apexIntensity"],
                "nPoints": eic["nPoints"],
                "nNonZero": eic["nNonZero"],
                "points": eic["points"],
            }
        )
        print(
            "    EIC {label:15s} apex {apexRt} s  apexInt {apexI:>11,d}  nz {nz:2d}/72  mz {mz:.6f}".format(
                label=node["label"],
                apexRt=eic["apexRt"],
                apexI=eic["apexIntensity"],
                nz=eic["nNonZero"],
                mz=node["mz"],
            )
        )

    # ---- network MS1 (mock; scan nearest target RT) ----------------------
    print("Building network MS1 spectra (mock, scan nearest target RT 311.919 s)...")
    mock_ms1 = runs["mock"]["window_ms1"]
    net_scan_i = nearest_scan(mock_ms1, TARGET_RT)
    net_spec = mock_ms1[net_scan_i]
    assert abs(net_spec["rt"] - TARGET_RT) < 1.0, net_spec["rt"]
    network_ms1 = []
    for node in ms1_nodes:
        if node["node_id"] == SELECTED_NODE_ID:
            relation = "selected"
        elif node["node_id"] in neighbor_ids:
            relation = "incident"
        else:
            relation = "cluster"
        peaks_obj = scan_peaks_obj(
            net_spec, node["mz"], MZ_WINDOW_NETWORK, MS1_TOP_PEAKS
        )
        network_ms1.append(
            {
                "nodeId": node["node_id"],
                "label": node["label"],
                "mz": node["mz"],
                "rt": node["rt"],
                "selected": node["node_id"] == SELECTED_NODE_ID,
                "relation": relation,
                "apexRt": peaks_obj["scanRt"],
                "scanIndex": peaks_obj["scanIndex"],
                "spectrumIndex": peaks_obj["spectrumIndex"],
                "nPeaks": peaks_obj["nPeaks"],
                "nPeaksInWindow": peaks_obj["nPeaksInWindow"],
                "nSpectrumPeaks": peaks_obj["nSpectrumPeaks"],
                "targetHits": peaks_obj["targetHits"],
                "peaks": peaks_obj["peaks"],
            }
        )
        print(
            "    MS1 {label:15s} ({rel:8s}) scan {scan:5d} rt {rt:.3f}  kept {kept}/{inwin} (spec {tot})  targetHits {hits}".format(
                label=node["label"],
                rel=relation,
                scan=peaks_obj["scanIndex"],
                rt=peaks_obj["scanRt"],
                kept=peaks_obj["nPeaks"],
                inwin=peaks_obj["nPeaksInWindow"],
                tot=peaks_obj["nSpectrumPeaks"],
                hits=peaks_obj["targetHits"],
            )
        )

    # ---- pairing EIC (6 traces) -----------------------------------------
    print("Building pairing EIC traces (P01092, 6 traces, 8 ppm)...")
    pairing_eic = []
    eic_cache = {}
    for key, role, target, label in PAIRING_EIC_SPECS:
        target_mz = LIGHT_MZ if target == "light" else HEAVY_MZ
        eic = build_eic(runs[role]["window_ms1"], target_mz)
        eic_cache[key] = eic
        pairing_eic.append(
            {
                "key": key,
                "label": label,
                "sample": ROLE_FILES[role][0],
                "role": role,
                "target": target,
                "mz": target_mz,
                "rt": TARGET_RT,
                "apexRt": eic["apexRt"],
                "apexIntensity": eic["apexIntensity"],
                "nPoints": eic["nPoints"],
                "nNonZero": eic["nNonZero"],
                "points": eic["points"],
            }
        )
        print(
            "    EIC {key:12s} apex {apexRt} s  apexInt {apexI:>11,d}  nz {nz:2d}/72".format(
                key=key,
                apexRt=eic["apexRt"],
                apexI=eic["apexIntensity"],
                nz=eic["nNonZero"],
            )
        )

    # ---- pairing MS1 at the EIC apex RT (light: mock; heavy: label) -----
    print("Building pairing MS1 spectra at the observed EIC apex RT...")
    pairing_ms1 = {}
    for target in ["light", "heavy"]:
        role = "mock" if target == "light" else "label"
        target_mz = LIGHT_MZ if target == "light" else HEAVY_MZ
        eic = eic_cache[role + "-" + target]
        assert eic["apexRt"] is not None, (target, role)
        apex_i = eic["apexIndex"]
        spec = runs[role]["window_ms1"][apex_i]
        assert r3(spec["rt"]) == eic["apexRt"], (spec["rt"], eic["apexRt"])
        peaks_obj = scan_peaks_obj(
            spec, target_mz, MZ_WINDOW_PAIRING, MS1_TOP_PEAKS
        )
        pairing_ms1[target] = {
            "sample": ROLE_FILES[role][0],
            "role": role,
            "target": target,
            "mz": target_mz,
            "rt": TARGET_RT,
            "apexRt": peaks_obj["scanRt"],
            "scanIndex": peaks_obj["scanIndex"],
            "spectrumIndex": peaks_obj["spectrumIndex"],
            "nPeaks": peaks_obj["nPeaks"],
            "nPeaksInWindow": peaks_obj["nPeaksInWindow"],
            "nSpectrumPeaks": peaks_obj["nSpectrumPeaks"],
            "targetHits": peaks_obj["targetHits"],
            "peaks": peaks_obj["peaks"],
        }
        print(
            "    MS1 {t:5s} ({role:5s}) apex scan {scan:5d} rt {rt:.3f}  kept {kept}/{inwin} (spec {tot})  targetHits {hits}".format(
                t=target,
                role=role,
                scan=peaks_obj["scanIndex"],
                rt=peaks_obj["scanRt"],
                kept=peaks_obj["nPeaks"],
                inwin=peaks_obj["nPeaksInWindow"],
                tot=peaks_obj["nSpectrumPeaks"],
                hits=peaks_obj["targetHits"],
            )
        )

    # ---- observed MS2 for CP26086 ---------------------------------------
    print("Searching observed MS2 for CP26086 (10 ppm precursor, +/-15 s), order mock,label,qc,blank...")
    ms2_counts = {role: len(runs[role]["ms2_candidates"]) for role in SAMPLE_ORDER}
    chosen_role = None
    chosen_cand = None
    for role in SAMPLE_ORDER:
        cands = runs[role]["ms2_candidates"]
        if not cands:
            continue
        chosen_role = role
        chosen_cand = min(cands, key=lambda c: abs(c["rt"] - TARGET_RT))
        break
    assert chosen_role is not None, "no qualifying MS2 scan in any run"

    # Re-select the candidate peak arrays from the kept candidate list.
    cand_mz = chosen_cand["mz"]
    cand_int = chosen_cand["intensity"]
    ms2_total_peaks = int(len(cand_mz))
    if ms2_total_peaks > MS2_TOP_PEAKS:
        idx = np.argsort(-cand_int, kind="stable")[:MS2_TOP_PEAKS]
        cand_mz_sel = cand_mz[idx]
        cand_int_sel = cand_int[idx]
    else:
        cand_mz_sel = cand_mz
        cand_int_sel = cand_int
    mz_order = np.argsort(cand_mz_sel, kind="stable")
    ms2_peaks = [
        [r5(m), rint(v)]
        for m, v in zip(cand_mz_sel[mz_order], cand_int_sel[mz_order])
    ]
    precursor_ppm = (chosen_cand["precursorMz"] - LIGHT_MZ) / LIGHT_MZ * 1e6
    ms2_candidates_meta = {}
    for role in SAMPLE_ORDER:
        ms2_candidates_meta[role] = [
            {
                "scanIndex": c["scanIndex"],
                "spectrumIndex": c["spectrumIndex"],
                "rt": r3(c["rt"]),
                "precursorMz": round(float(c["precursorMz"]), 8),
                "precursorPpmError": round(
                    (c["precursorMz"] - LIGHT_MZ) / LIGHT_MZ * 1e6, 3
                ),
                "nPeaks": int(len(c["mz"])),
            }
            for c in sorted(
                runs[role]["ms2_candidates"], key=lambda x: abs(x["rt"] - TARGET_RT)
            )
        ]

    observed_ms2 = {
        "sample": ROLE_FILES[chosen_role][0],
        "role": chosen_role,
        "scanIndex": chosen_cand["scanIndex"],
        "spectrumIndex": chosen_cand["spectrumIndex"],
        "scanNumber": chosen_cand["scanIndex"],
        "rt": r3(chosen_cand["rt"]),
        "precursorMz": round(float(chosen_cand["precursorMz"]), 8),
        "precursorTargetMz": LIGHT_MZ,
        "precursorPpmError": round(float(precursor_ppm), 3),
        "collisionEnergy": (
            int(chosen_cand["collisionEnergy"])
            if chosen_cand["collisionEnergy"] is not None
            and float(chosen_cand["collisionEnergy"]).is_integer()
            else chosen_cand["collisionEnergy"]
        ),
        "activation": chosen_cand["activation"],
        "isolationWindow": chosen_cand["isolationWindow"],
        "nPeaks": len(ms2_peaks),
        "nSpectrumPeaks": ms2_total_peaks,
        "candidatesConsidered": len(runs[chosen_role]["ms2_candidates"]),
        "nearestRtDeltaSec": round(abs(chosen_cand["rt"] - TARGET_RT), 3),
        "peaks": ms2_peaks,
    }
    print(
        "    observed MS2: sample {role} ({sample}), scanIndex {scan} (spectrumIndex {idx}, scan {num}), "
        "RT {rt} s, precursor {pmz} ({ppm:+.2f} ppm), CE {ce}, {np} peaks (of {tot} in spectrum)".format(
            role=chosen_role,
            sample=ROLE_FILES[chosen_role][0],
            scan=chosen_cand["scanIndex"],
            idx=chosen_cand["spectrumIndex"],
            num=chosen_cand["scanIndex"],
            rt=r3(chosen_cand["rt"]),
            pmz=round(float(chosen_cand["precursorMz"]), 6),
            ppm=precursor_ppm,
            ce=observed_ms2["collisionEnergy"],
            np=len(ms2_peaks),
            tot=ms2_total_peaks,
        )
    )

    # ---- provenance metadata --------------------------------------------
    extracted_at = datetime.now().astimezone().isoformat(timespec="seconds")
    stats_out = {}
    for role in SAMPLE_ORDER:
        s = dict(runs[role]["stats"])
        s.pop("_elapsedSec", None)
        s.pop("sample", None)
        s.pop("role", None)
        stats_out[role] = s

    meta = {
        "source": (
            "Native mzML retention time (scan start time, UO minute x 60 -> seconds); "
            "pyteomics extraction from the real 4-run negative-mode legacy mzML subset "
            "(mock soybean-C12-leaf-1, label soybean-C13-leaf-1, qc QC_01, blank BK_05); "
            "EIC ppm 8, rtWindow 30 s; network MS1 mzWindow 300, pairing MS1 mzWindow 80; "
            "MS2 precursor 10 ppm, rtWindow 15 s; top 500 MS1 peaks, top 400 MS2 peaks"
        ),
        "extractedAt": extracted_at,
        "generatedBy": "web/src/data/build-traces/extract_traces.py (pyteomics 5.0.2, bundled Python 3.12)",
        "rtUnit": "seconds",
        "rtSource": "mzML scan start time (unitName=minute) x 60; native RT, no alignment, smoothing or interpolation",
        "files": {role: ROLE_FILES[role][1] for role in SAMPLE_ORDER},
        "fileStats": stats_out,
        "evidence": {
            "network": "04_Dashboard/data/sample-ingest/network.json",
            "pairs": "04_Dashboard/data/sample-ingest/pairs.json",
            "annotations": "04_Dashboard/data/sample-ingest/annotations.json",
            "mirror": "04_Dashboard/data/sample-ingest/mirror.json",
        },
        "parameters": {
            "ppm": PPM,
            "rtWindowSec": RT_WINDOW_SEC,
            "ms1MzWindowNetwork": MZ_WINDOW_NETWORK,
            "ms1MzWindowPairing": MZ_WINDOW_PAIRING,
            "ms2PrecursorPpm": MS2_PRECURSOR_PPM,
            "ms2RtWindowSec": MS2_RT_WINDOW_SEC,
            "ms1TopPeaks": MS1_TOP_PEAKS,
            "ms2TopPeaks": MS2_TOP_PEAKS,
        },
        "eic": {
            "ms1ScansPerTrace": 72,
            "rtRangeSec": [
                r3(min(spec["rt"] for run in runs.values() for spec in run["window_ms1"])),
                r3(max(spec["rt"] for run in runs.values() for spec in run["window_ms1"])),
            ],
            "zeroFill": "MS1 scans without a peak within 8 ppm of the target m/z are kept with summed intensity 0.",
            "note": (
                "Every MS1 scan within +/-30 s of the target RT is included. The native MS1 "
                "sampling gives 72 scans per window (about 0.83 s spacing), so every EIC has "
                "72 points; this is fewer than the contract's ~100-400 guideline and widening "
                "the window would violate the +/-30 s definition."
            ),
        },
        "ms1Selection": {
            "network": "mock MS1 spectrum at the scan nearest the target RT (312.274 s); peaks within +/-300 m/z, top 500 by intensity, sorted by m/z",
            "pairing": "light: mock MS1 spectrum at the light EIC apex RT (310.615 s); heavy: label MS1 spectrum at the heavy EIC apex RT (311.045 s); peaks within +/-80 m/z, top 500 by intensity, sorted by m/z",
        },
        "ms2Selection": {
            "order": SAMPLE_ORDER,
            "rule": "MS2 scans with precursor within 10 ppm of 461.110525979134 and RT within 15 s of 311.918792724609; first sample in order with a candidate; nearest RT; top 400 peaks by intensity then sorted by m/z",
            "candidateCounts": ms2_counts,
        },
        "rounding": (
            "EIC RT rounded to 3 decimals (ms) and summed intensity to nearest integer; "
            "MS1/MS2 peak m/z rounded to 5 decimals and intensity to nearest integer."
        ),
        "note": (
            "Traces extracted from the real 4-run legacy negative-mode mzML subset. "
            "No simulated values: RT is native scan time and every intensity is a real MS1/MS2 peak sum. "
            "Scope is 4 of 29 negative-mode runs; annotations remain putative."
        ),
    }

    real_traces = {
        "meta": meta,
        "network": {
            "clusterId": CLUSTER_ID,
            "selectedNodeId": SELECTED_NODE_ID,
            "selectedLabel": SELECTED_LABEL,
            "sample": ROLE_FILES["mock"][0],
            "role": "mock",
            "eic": network_eic,
            "ms1": network_ms1,
        },
        "pairing": {
            "pairId": PAIR_ID,
            "nodeId": SELECTED_NODE_ID,
            "compound": COMPOUND,
            "lightMz": LIGHT_MZ,
            "heavyMz": HEAVY_MZ,
            "rt": TARGET_RT,
            "eic": pairing_eic,
            "ms1": pairing_ms1,
        },
        "annotation": {
            "nodeId": SELECTED_NODE_ID,
            "pairId": PAIR_ID,
            "compound": COMPOUND,
            "observedMs2": observed_ms2,
            "ms2Candidates": ms2_candidates_meta,
        },
    }

    write_js_module(real_traces, out_path)

    summary = {
        "out": str(out_path),
        "bytes": out_path.stat().st_size,
        "counts": {
            "networkEic": len(network_eic),
            "networkMs1": len(network_ms1),
            "pairingEic": len(pairing_eic),
            "pairingMs1": len(pairing_ms1),
            "ms2Peaks": len(ms2_peaks),
        },
        "networkEicApex": {
            e["label"]: {"apexRt": e["apexRt"], "apexIntensity": e["apexIntensity"], "nNonZero": e["nNonZero"]}
            for e in network_eic
        },
        "pairingApex": {
            e["key"]: {"apexRt": e["apexRt"], "apexIntensity": e["apexIntensity"], "nNonZero": e["nNonZero"]}
            for e in pairing_eic
        },
        "observedMs2": {
            "sample": observed_ms2["sample"],
            "role": observed_ms2["role"],
            "scanIndex": observed_ms2["scanIndex"],
            "spectrumIndex": observed_ms2["spectrumIndex"],
            "rt": observed_ms2["rt"],
            "precursorMz": observed_ms2["precursorMz"],
            "precursorPpmError": observed_ms2["precursorPpmError"],
            "nPeaks": observed_ms2["nPeaks"],
            "nSpectrumPeaks": observed_ms2["nSpectrumPeaks"],
            "collisionEnergy": observed_ms2["collisionEnergy"],
        },
        "ms2CandidateCounts": ms2_counts,
        "fileStats": stats_out,
    }
    summary_path = out_path.parent / "build-traces" / "extraction-summary.json"
    with open(summary_path, "w", encoding="utf-8") as handle:
        json.dump(summary, handle, indent=2)
        handle.write("\n")
    print(f"\nWrote {out_path} ({out_path.stat().st_size:,} bytes)")
    print(f"Wrote {summary_path}")
    return real_traces


# ---------------------------------------------------------------------------
# JS emission
# ---------------------------------------------------------------------------
def write_js_module(real_traces, out_path: Path):
    """Serialize to browser-safe ESM with compact one-line point/peak pairs."""
    import re

    text = json.dumps(real_traces, ensure_ascii=True, indent=2, allow_nan=False)
    # Collapse [number, number] pairs (EIC points, MS1/MS2 peaks, targetHits).
    pair_re = re.compile(
        r"\[\n\s+(-?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?),\n\s+"
        r"(-?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?)\n\s+\]"
    )
    text = pair_re.sub(lambda m: "[%s, %s]" % (m.group(1), m.group(2)), text)
    # Unquote identifier-safe object keys (JSON is valid JS; this is cosmetic).
    text = re.sub(r'^(\s*)"([A-Za-z_][A-Za-z0-9_]*)":', r"\1\2:", text, flags=re.M)
    header = "\n".join(
        [
            "// AUTO-GENERATED by web/src/data/build-traces/extract_traces.py - do not edit by hand.",
            "// Real IsoMetAtlas legacy 4-run negative-mode traces (native mzML RT in seconds;",
            "// no simulated alignment, smoothing or interpolation). Scope: BK_05, QC_01,",
            "// soybean-C12-leaf-1, soybean-C13-leaf-1 (4 of 29 negative-mode runs).",
            "//",
            "// Point shapes: EIC points = [rt_seconds, summed_intensity]; MS1/MS2 peaks =",
            "// [mz, intensity]. EIC intensity sums MS1 peaks within 8 ppm of the target m/z",
            "// over every MS1 scan in RT +/-30 s, with 0 for scans without a hit.",
            "// scanIndex is the 1-based scan number (legacy raw.rds scan_index, equals the",
            "// mzML id's scan=N); spectrumIndex is the 0-based mzML index attribute.",
            "// Source evidence: network.json / pairs.json / annotations.json; see meta for",
            "// file paths, parameters and verification details.",
            "",
        ]
    )
    footer = "\nexport default realTraces;\n"
    out_path.write_text(header + "export const realTraces = " + text + ";\n" + footer, encoding="utf-8")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--handoff", default=str(DEFAULT_HANDOFF), help="05-IsoMetAtlas directory")
    parser.add_argument(
        "--out",
        default=str(WORKSPACE / "web/src/data/realTraces.js"),
        help="output ESM path",
    )
    args = parser.parse_args()
    handoff = Path(args.handoff)
    out_path = Path(args.out)
    assert (handoff / "01_Demo/NEG/Mock/soybean-C12-leaf-1.mzML").exists(), handoff
    assert (handoff / "04_Dashboard/data/sample-ingest/network.json").exists(), handoff
    extract(handoff, out_path)


if __name__ == "__main__":
    main()
