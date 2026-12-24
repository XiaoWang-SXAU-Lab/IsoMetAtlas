#!/usr/bin/env python3
"""Build web/src/data/real.js from the real legacy IsoMetAtlas evidence export.

Every value emitted into real.js is read or computed from the real artefacts
under IsoMetAtlas_handoff_20261119_1852/05-IsoMetAtlas:

  * 04_Dashboard/data/sample-ingest/{summary,manifest,network,pairs,annotations,mirror}.json
  * 01_Demo/NEG/Result/Peak_table.csv
  * 01_Demo/NEG/{Blank/BK_05, QC/QC_01, Mock/soybean-C12-leaf-1, Label/soybean-C13-leaf-1}.mzML
  * 03_Analysis_Artifacts/runs/tuning-pilot-001/metrics.csv + tuning-pilot-001-review/{summary,comparison}.csv
  * 03_Analysis_Artifacts/libraries/MetMiner-KEGG-gmx-001/{kegg_gmx_clean_compounds,kegg_gmx_pathway_compound_map,kegg_gmx_pathway_qc}.tsv

Usage:  python3 web/src/data/build-real-data.py
The generated module is pure literal data: browser-safe ESM, no imports, no
runtime randomness. The builder is deterministic (stable orderings throughout).
"""
from __future__ import annotations

import csv
import json
import math
import os
import re
import statistics
import unicodedata
from collections import Counter, defaultdict

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, 'real.js')

HANDOFF = (
    '/Users/shawn/Library/CloudStorage/SynologyDrive-Mac-SKY/'
    'IsoMetAtlas_handoff_20261119_1852/05-IsoMetAtlas'
)
INGEST = os.path.join(HANDOFF, '04_Dashboard', 'data', 'sample-ingest')
DEMO_NEG = os.path.join(HANDOFF, '01_Demo', 'NEG')
PEAK_TABLE = os.path.join(DEMO_NEG, 'Result', 'Peak_table.csv')
TUNING = os.path.join(HANDOFF, '03_Analysis_Artifacts', 'runs', 'tuning-pilot-001')
TUNING_REVIEW = os.path.join(HANDOFF, '03_Analysis_Artifacts', 'runs', 'tuning-pilot-001-review')
KEGG = os.path.join(HANDOFF, '03_Analysis_Artifacts', 'libraries', 'MetMiner-KEGG-gmx-001')

# 29-run full-C18 negative-mode manifest (from docs/frontend-real-data-contract.md
# / full manifest); only the 4 runs present in this legacy export are evidence.
FULL_MANIFEST = {
    'polarity': 'negative',
    'samples': 29,
    'qc': 7,
    'blank': 3,
    'is': 1,
    'c12': 9,
    'c13': 9,
    'isSample': 'ISNEG',
}

SAMPLE_META = {
    'BK_05': {
        'group': 'Blank', 'role': 'blank', 'tissue': '—', 'replicate': None,
        'label': 'Blank', 'status': 'advisory',
        'note': 'Process blank: 3,699 of 34,551 features are detected here; blank-positive features are widespread and no carryover threshold was applied.',
    },
    'QC_01': {
        'group': 'QC', 'role': 'qc', 'tissue': 'pool', 'replicate': 1,
        'label': 'Pooled QC', 'status': 'advisory',
        'note': 'Only pooled QC injection in this 4-run legacy export; no replicate CV, drift or outlier statistics are possible.',
    },
    'soybean-C12-leaf-1': {
        'group': 'C12', 'role': 'mock', 'tissue': 'leaf', 'replicate': 1,
        'label': '¹²C leaf', 'status': 'valid', 'note': '',
    },
    'soybean-C13-leaf-1': {
        'group': 'C13', 'role': 'label', 'tissue': 'leaf', 'replicate': 1,
        'label': '¹³C leaf', 'status': 'valid', 'note': '',
    },
}


def read_json(path, key=None):
    with open(path, encoding='utf-8') as fh:
        value = json.load(fh)
    return value[key] if key else value


def read_tsv(path):
    with open(path, encoding='utf-8', newline='') as fh:
        return list(csv.DictReader(fh, delimiter='\t'))


def rnd(value, digits=2):
    if value is None:
        return None
    return round(float(value), digits)


# ===========================================================================
# Load real artefacts
# ===========================================================================
summary = read_json(os.path.join(INGEST, 'summary.json'))
manifest = read_json(os.path.join(INGEST, 'manifest.json'))
net = read_json(os.path.join(INGEST, 'network.json'))
nodes = net['nodes']
edges = net['edges']
clusters = net['clusters']
pairs = read_json(os.path.join(INGEST, 'pairs.json'), 'pairs')
annotations = read_json(os.path.join(INGEST, 'annotations.json'), 'annotations')
mirror = read_json(os.path.join(INGEST, 'mirror.json'), 'mirror')

with open(PEAK_TABLE, encoding='utf-8', newline='') as fh:
    peak_rows = list(csv.DictReader(fh))
with open(os.path.join(TUNING, 'metrics.csv'), encoding='utf-8', newline='') as fh:
    tuning_metrics = list(csv.DictReader(fh))
with open(os.path.join(TUNING_REVIEW, 'summary.csv'), encoding='utf-8', newline='') as fh:
    tuning_summary = list(csv.DictReader(fh))
clean_compounds = read_tsv(os.path.join(KEGG, 'kegg_gmx_clean_compounds.tsv'))
pathway_map_rows = read_tsv(os.path.join(KEGG, 'kegg_gmx_pathway_compound_map.tsv'))
pathway_qc = read_tsv(os.path.join(KEGG, 'kegg_gmx_pathway_qc.tsv'))

assert len(peak_rows) == 34551, len(peak_rows)
assert len(nodes) == 13903 and len(edges) == 4561 and len(pairs) == 7404
assert len(annotations) == 2561 and len(mirror) == 706
assert len(clean_compounds) == 1308

# ===========================================================================
# mzML metadata (scan counts, RT window, size) — from the four real mzML files
# ===========================================================================
LEVEL_RE = re.compile(rb'<cvParam[^>]*name="ms level" value="([12])"')
TIME_RE = re.compile(rb'name="scan start time" value="([0-9.eE+\-]+)"')
NEG_RE = re.compile(rb'<cvParam[^>]*name="negative scan"')
CENT_RE = re.compile(rb'<cvParam[^>]*name="centroid spectrum"')


def mzml_meta(path):
    with open(path, 'rb') as fh:
        raw = fh.read()
    levels = LEVEL_RE.findall(raw)
    times = [float(t) for t in TIME_RE.findall(raw)]
    size = os.path.getsize(path)
    return {
        'bytes': size,
        'sizeMB': round(size / (1024.0 * 1024.0), 2),
        'ms1Scans': levels.count(b'1'),
        'ms2Scans': levels.count(b'2'),
        'rtStartSec': round(min(times) * 60.0, 2),
        'rtEndSec': round(max(times) * 60.0, 2),
        'negativeScans': len(NEG_RE.findall(raw)),
        'centroidScans': len(CENT_RE.findall(raw)),
    }


# ===========================================================================
# project
# ===========================================================================
project = {
    'id': 'isometatlas-home-20261120',
    'name': 'Soybean ¹³C · real reference run',
    'code': 'IMT-REAL-NEG-04',
    'path': '/Users/shawn/Library/CloudStorage/SynologyDrive-Mac-SKY/IsoMetAtlas_handoff_20261119_1852/05-IsoMetAtlas/04_Dashboard',
    'species': 'Glycine max',
    'tissue': 'Leaf',
    'description': 'Real legacy IsoMetAtlas evidence export — 4-run negative-mode subset of the full-C18 ¹³C labeling experiment: BK_05, QC_01, soybean-C12-leaf-1 and soybean-C13-leaf-1.',
    'scopeNote': '4 of 29 negative-mode runs. The full C18 manifest includes ISNEG; this legacy evidence export does not.',
    'polarity': 'negative',
    'method': 'C18 · DDA · Orbitrap · xcms CentWave + legacy tidymass/MS2 evidence export',
    'operator': 'Legacy IsoMetAtlas dashboard',
    'createdAt': '2026-11-20',
    'lastRun': '2026-11-20T03:10:09+08:00',
    'dataMode': 'real',
    'evidenceSchema': 'isometatlas-dashboard-1',
    'sourceRuns': summary['source_runs'],
    'fullManifest': FULL_MANIFEST,
}

# ===========================================================================
# samples (4) + mzML scan counts
# ===========================================================================
summary_samples = {s['sample_id']: s for s in summary['samples']}
samples = []
mzml_by_sample = {}
for sid in ['BK_05', 'QC_01', 'soybean-C12-leaf-1', 'soybean-C13-leaf-1']:
    rec = summary_samples[sid]
    meta = SAMPLE_META[sid]
    rel_path = rec['path']                      # e.g. NEG/Blank/BK_05.mzML
    abs_path = os.path.join(HANDOFF, '01_Demo', rel_path)
    assert os.path.exists(abs_path), abs_path
    mm = mzml_meta(abs_path)
    mzml_by_sample[sid] = mm
    injection = int(rec['sample_key'].rsplit(':S', 1)[1])
    samples.append({
        'id': sid,
        'sampleKey': rec['sample_key'],
        'fileName': os.path.basename(rel_path),
        'path': rel_path,
        'group': meta['group'],
        'role': meta['role'],
        'tissue': meta['tissue'],
        'replicate': meta['replicate'],
        'polarity': 'negative',
        'injection': injection,
        'sizeMB': mm['sizeMB'],
        'ms1Scans': mm['ms1Scans'],
        'ms2Scans': mm['ms2Scans'],
        'rtStartSec': mm['rtStartSec'],
        'rtEndSec': mm['rtEndSec'],
        'label': meta['label'],
        'status': meta['status'],
        'note': meta['note'],
    })
samples.sort(key=lambda s: s['injection'])
sample_by_id = {s['id']: s for s in samples}

total_bytes = sum(m['bytes'] for m in mzml_by_sample.values())
total_mib = round(total_bytes / (1024.0 * 1024.0), 2)
ms1_min = min(m['ms1Scans'] for m in mzml_by_sample.values())
ms1_max = max(m['ms1Scans'] for m in mzml_by_sample.values())
ms2_min = min(m['ms2Scans'] for m in mzml_by_sample.values())
ms2_max = max(m['ms2Scans'] for m in mzml_by_sample.values())
total_ms1 = sum(m['ms1Scans'] for m in mzml_by_sample.values())
total_ms2 = sum(m['ms2Scans'] for m in mzml_by_sample.values())
total_spectra = total_ms1 + total_ms2
all_negative = all(m['negativeScans'] == m['ms1Scans'] + m['ms2Scans'] for m in mzml_by_sample.values())
all_centroid = all(m['centroidScans'] == m['ms1Scans'] + m['ms2Scans'] for m in mzml_by_sample.values())
assert all_negative and all_centroid

# ===========================================================================
# Peak_table.csv statistics
# ===========================================================================
SAMPLE_COLS = ['BK_05', 'soybean-C12-leaf-1', 'soybean-C13-leaf-1', 'QC_01']
INJECTION_ORDER = ['BK_05', 'QC_01', 'soybean-C12-leaf-1', 'soybean-C13-leaf-1']
PEAK_FEATURES = len(peak_rows)  # 34551
SUMMED_NPEAKS = sum(int(r['npeaks']) for r in peak_rows)  # 52041
LEGACY_SUMMARY_PEAKS = summary['peaks']  # 52124


def intensity(row, col):
    raw = row[col].strip()
    if raw == '' or raw.upper() == 'NA':
        return None
    value = float(raw)
    return value if value > 0 else None


per_sample = {}
for sid in SAMPLE_COLS:
    detected = [intensity(r, sid) for r in peak_rows]
    detected = [v for v in detected if v is not None]
    per_sample[sid] = {
        'quantified': len(detected),
        'missingPct': round((PEAK_FEATURES - len(detected)) / PEAK_FEATURES * 100.0, 2),
        'totalIntensity': round(sum(detected), 2),
        'medianIntensity': round(statistics.median(detected), 2),
    }
assert per_sample['BK_05']['quantified'] == 3699
assert per_sample['soybean-C12-leaf-1']['quantified'] == 14418
assert per_sample['soybean-C13-leaf-1']['quantified'] == 15927
assert per_sample['QC_01']['quantified'] == 14269

completeness_counter = Counter(
    sum(1 for c in SAMPLE_COLS if intensity(r, c) is not None) for r in peak_rows
)
completeness = [
    {'detectedIn': k, 'count': int(completeness_counter.get(k, 0))} for k in (1, 2, 3, 4)
]
assert sum(c['count'] for c in completeness) == PEAK_FEATURES
assert completeness[3]['count'] == 473
assert [c['count'] for c in completeness] == [23664, 8485, 1929, 473]


def pearson(xs, ys):
    n = len(xs)
    mx = sum(xs) / n
    my = sum(ys) / n
    cov = sum((x - mx) * (y - my) for x, y in zip(xs, ys))
    sx = math.sqrt(sum((x - mx) ** 2 for x in xs))
    sy = math.sqrt(sum((y - my) ** 2 for y in ys))
    return cov / (sx * sy)


CORR_ORDER = ['soybean-C12-leaf-1', 'soybean-C13-leaf-1', 'QC_01', 'BK_05']
CORR_LABELS = ['¹²C leaf', '¹³C leaf', 'Pooled QC', 'Blank']
corr_values = [[1.0] * 4 for _ in range(4)]
raw_corr = [[1.0] * 4 for _ in range(4)]
corr_counts = [[0] * 4 for _ in range(4)]
for i, a in enumerate(CORR_ORDER):
    corr_counts[i][i] = per_sample[a]['quantified']
    for j in range(i + 1, 4):
        b = CORR_ORDER[j]
        xs, ys = [], []
        for r in peak_rows:
            va = intensity(r, a)
            vb = intensity(r, b)
            if va is not None and vb is not None:
                xs.append(math.log10(va))
                ys.append(math.log10(vb))
        r_value = pearson(xs, ys)
        raw_corr[i][j] = raw_corr[j][i] = r_value
        corr_values[i][j] = corr_values[j][i] = round(r_value, 4)
        corr_counts[i][j] = corr_counts[j][i] = len(xs)


def corr_between(a, b):
    return corr_values[CORR_ORDER.index(a)][CORR_ORDER.index(b)]


off_diagonal = [raw_corr[i][j] for i in range(4) for j in range(i + 1, 4)]
median_pairwise = round(statistics.median(off_diagonal), 4)
c12_qc = corr_between('soybean-C12-leaf-1', 'QC_01')
c13_qc = corr_between('soybean-C13-leaf-1', 'QC_01')
assert abs(corr_between('soybean-C12-leaf-1', 'QC_01') - 0.688) < 0.001
assert abs(corr_between('soybean-C13-leaf-1', 'QC_01') - 0.6339) < 0.001

# blank / QC intensity ratios across features detected in both
ratios = []
for r in peak_rows:
    b = intensity(r, 'BK_05')
    q = intensity(r, 'QC_01')
    if b is not None and q is not None:
        ratios.append(b / q)
ratios.sort()
blank_paired = len(ratios)
blank_median_ratio = round(statistics.median(ratios), 4)
blank_low_count = sum(1 for v in ratios if v < 0.05)
blank_low_pct = round(blank_low_count / blank_paired * 100.0, 1)
assert blank_paired == 1107 and blank_low_count == 165
BLANK_BIN_EDGES = [0.0, 0.05, 0.2, 0.5, 1.0, 2.0, 5.0, float('inf')]
BLANK_BIN_LABELS = ['<0.05', '0.05–0.2', '0.2–0.5', '0.5–1', '1–2', '2–5', '≥5']
blank_bin_counts = [0] * len(BLANK_BIN_LABELS)
for v in ratios:
    for i in range(len(BLANK_BIN_LABELS)):
        if BLANK_BIN_EDGES[i] <= v < BLANK_BIN_EDGES[i + 1]:
            blank_bin_counts[i] += 1
            break
assert sum(blank_bin_counts) == blank_paired
blank_bins = [
    {'bin': label, 'count': int(count)}
    for label, count in zip(BLANK_BIN_LABELS, blank_bin_counts)
]
blank_detected = per_sample['BK_05']['quantified']
blank_only = blank_detected - blank_paired

# ===========================================================================
# peak: tuning pilot, by-sample yield, density, top-20 table
# ===========================================================================
BASE_PARAMS = {
    'ppm': 15,
    'peakwidth': '5–30 s',
    'snthresh': 10,
    'noise': 500,
    'prefilter': '3 / 500',
    'integrate': 2,
    'mzdiff': 0.01,
}
TUNING_DEFS = [
    ('baseline', 'Baseline', 'Baseline — no change', {}),
    ('ppm8', 'ppm 8', 'ppm 15 → 8', {'ppm': 8}),
    ('width3_20', 'Width 3–20 s', 'peakwidth 5–30 s → 3–20 s', {'peakwidth': '3–20 s'}),
    ('sn5', 'S/N 5', 'snthresh 10 → 5', {'snthresh': 5}),
]
summary_by_profile = {r['profile']: r for r in tuning_summary}
seconds_by_profile = defaultdict(float)
for r in tuning_metrics:
    seconds_by_profile[r['profile']] += float(r['seconds'])
assert len(tuning_metrics) == 48

tuning = []
for profile_id, label, changed, overrides in TUNING_DEFS:
    srow = summary_by_profile[profile_id]
    params = dict(BASE_PARAMS)
    params.update(overrides)
    tuning.append({
        'id': profile_id,
        'label': label,
        'changed': changed,
        'retained': profile_id == 'baseline',
        'parameters': params,
        'biologicalPeaks': int(srow['biological_peaks']),
        'blankPeaks': int(srow['blank_peaks']),
        'edgeWarnings': int(srow['biological_edge_warnings']),
        'baselineUnmatched': int(srow['baseline_unmatched']),
        'totalSeconds': round(seconds_by_profile[profile_id], 3),
    })
assert [t['biologicalPeaks'] for t in tuning] == [22109, 21974, 19738, 26853]
assert [t['blankPeaks'] for t in tuning] == [2230, 2183, 2228, 2731]
assert [t['edgeWarnings'] for t in tuning] == [251, 251, 621, 402]
assert [t['baselineUnmatched'] for t in tuning] == [0, 608, 5201, 81]
assert [t['totalSeconds'] for t in tuning] == [47.552, 48.22, 41.151, 54.518]

peak_metrics = {
    'features': PEAK_FEATURES,
    'peaks': SUMMED_NPEAKS,
    'profiles': 4,
    'retainedProfile': 'baseline',
    'biologicalPeaks': 22109,
    'blankPeaks': 2230,
    'edgeWarnings': 251,
    'baselineUnmatched': 0,
    'completeAcrossAll': 473,
    'legacySummaryPeaks': LEGACY_SUMMARY_PEAKS,
    'legacySummaryDelta': LEGACY_SUMMARY_PEAKS - SUMMED_NPEAKS,
}

peak_by_sample = []
for sid in INJECTION_ORDER:
    meta = SAMPLE_META[sid]
    st = per_sample[sid]
    peak_by_sample.append({
        'sample': sid,
        'role': meta['role'],
        'group': meta['group'],
        'quantified': st['quantified'],
        'missingPct': st['missingPct'],
        'totalIntensity': st['totalIntensity'],
        'medianIntensity': st['medianIntensity'],
    })

# 2D feature-density histogram of real rtmed × mzmed: 44 RT bins (0–1100 s) ×
# 36 m/z bins (100–1100). Sparse cells only (count > 0), indices [rtIdx,mzIdx].
RT_BIN_COUNT = 44
MZ_BIN_COUNT = 36
RT_LO, RT_HI = 0.0, 1100.0
MZ_LO, MZ_HI = 100.0, 1100.0
rt_width = (RT_HI - RT_LO) / RT_BIN_COUNT
mz_width = (MZ_HI - MZ_LO) / MZ_BIN_COUNT
rt_bins = [round(RT_LO + (i + 0.5) * rt_width, 1) for i in range(RT_BIN_COUNT)]
mz_bins = [round(MZ_LO + (j + 0.5) * mz_width, 2) for j in range(MZ_BIN_COUNT)]
cell_counter = Counter()
for r in peak_rows:
    rt = float(r['rtmed'])
    mz = float(r['mzmed'])
    xi = min(RT_BIN_COUNT - 1, max(0, int((rt - RT_LO) / rt_width)))
    yj = min(MZ_BIN_COUNT - 1, max(0, int((mz - MZ_LO) / mz_width)))
    cell_counter[(xi, yj)] += 1
assert sum(cell_counter.values()) == PEAK_FEATURES
density_cells = [[i, j, cell_counter[(i, j)]] for (i, j) in sorted(cell_counter)]
density = {
    'rtBins': rt_bins,
    'mzBins': mz_bins,
    'cells': density_cells,
    'rtRange': [RT_LO, RT_HI],
    'mzRange': [MZ_LO, MZ_HI],
    'rtBinCount': RT_BIN_COUNT,
    'mzBinCount': MZ_BIN_COUNT,
    'rtBinWidthSec': round(rt_width, 2),
    'mzBinWidth': round(mz_width, 4),
    'populatedBins': len(density_cells),
    'totalFeatures': PEAK_FEATURES,
    'note': '2D histogram of real Peak_table rtmed × mzmed. rtBins/mzBins are bin centres; cells = [rtIdx, mzIdx, count] with count > 0 only. All 34,551 rows fall inside 0–1100 s × 100–1100 m/z.',
}

# Top 20 features by maximum per-run intensity (BK_05 / C12 / C13 / QC_01).
def max_intensity(row):
    vals = [intensity(row, c) for c in SAMPLE_COLS]
    vals = [v for v in vals if v is not None]
    return max(vals) if vals else -1.0


top_rows = sorted(peak_rows, key=lambda r: (-max_intensity(r), r['peak.name']))[:20]
peak_table = []
for rank, r in enumerate(top_rows, 1):
    b = intensity(r, 'BK_05')
    c12 = intensity(r, 'soybean-C12-leaf-1')
    c13 = intensity(r, 'soybean-C13-leaf-1')
    qc = intensity(r, 'QC_01')
    peak_table.append({
        'rank': rank,
        'peakId': r['peak.name'],
        'mz': round(float(r['mzmed']), 4),
        'rt': round(float(r['rtmed']), 2),
        'npeaks': int(r['npeaks']),
        'blank': None if b is None else int(round(b)),
        'c12': None if c12 is None else int(round(c12)),
        'c13': None if c13 is None else int(round(c13)),
        'qc': None if qc is None else int(round(qc)),
        'maxIntensity': int(round(max_intensity(r))),
    })

peak = {
    'metrics': peak_metrics,
    'tuning': tuning,
    'decision': 'Baseline retained. The pilot did not establish a better global profile; no profile was applied automatically.',
    'bySample': peak_by_sample,
    'density': density,
    'table': peak_table,
    'limitations': [
        'Tuning metrics come from a one-factor, 4-profile × 4-sample × 3-RT-window pilot (48 CentWave tasks, review proxies — not validated error rates). The pilot did not establish a better global profile; the baseline was retained and no profile was applied automatically.',
        'Peak_table.csv is the legacy xcms CentWave feature table (34,551 feature rows; summed npeaks 52,041). summary.json reports 52,124 peaks; the Δ83 difference is left as reported — the export does not reconcile it.',
        'Peak areas are legacy xcms intensities; missing (NA) means the feature was not detected in that run and is not zero. Per-run totals/medians use detected rows only.',
        'The 44 × 36 density grid is a fixed visual summary (RT 0–1100 s, m/z 100–1100); it is a feature-row histogram, not a metabolite count.',
        'Group columns Blank/Label/Mock/QC in Peak_table.csv are detection flags; bySample uses the four per-run columns BK_05, QC_01, soybean-C12-leaf-1 and soybean-C13-leaf-1.',
        'This is a 4-run negative-mode reference subset only (BK_05, QC_01, soybean-C12-leaf-1, soybean-C13-leaf-1); the 29-run full-C18 manifest is not represented here.',
    ],
}

# ===========================================================================
# qc
# ===========================================================================
qc_metrics = {
    'features': PEAK_FEATURES,
    'samples': 4,
    'completeAll': 473,
    'medianPairwiseCorrelation': median_pairwise,
    'c12QcCorrelation': c12_qc,
    'c13QcCorrelation': c13_qc,
    'blankQcMedianRatio': blank_median_ratio,
    'blankQcLowPct': blank_low_pct,
    'pairedFeatureCount': blank_paired,
    'singleQc': True,
}
qc_table = []
for sid in INJECTION_ORDER:
    meta = SAMPLE_META[sid]
    st = per_sample[sid]
    qc_table.append({
        'sample': sid,
        'label': meta['label'],
        'role': meta['role'],
        'group': meta['group'],
        'features': st['quantified'],
        'missingPct': st['missingPct'],
        'totalIntensity': st['totalIntensity'],
        'medianIntensity': st['medianIntensity'],
    })

qc = {
    'metrics': qc_metrics,
    'correlation': {
        'samples': CORR_ORDER,
        'labels': CORR_LABELS,
        'values': corr_values,
        'pairCounts': corr_counts,
        'method': 'Pearson r on log10 intensity for features detected (>0) in both runs',
    },
    'completeness': completeness,
    'blankQc': {
        'pairedFeatureCount': blank_paired,
        'medianRatio': blank_median_ratio,
        'lowSharePct': blank_low_pct,
        'lowThreshold': 0.05,
        'bins': blank_bins,
        'blankDetected': blank_detected,
        'blankOnly': blank_only,
        'note': 'Blank/QC ratio = BK_05 intensity ÷ QC_01 intensity for features detected (>0) in both runs. 1,107 paired features; 3,699 features are detected in BK_05 in total.',
    },
    'table': qc_table,
    'limitations': [
        'Only one pooled QC injection (QC_01) is present; replicate CV, QC drift, outlier statistics and QC-based FDR cannot be computed from this legacy export.',
        'Only 4 runs / one sample per group: correlations use pairwise-complete features (>0 in both runs) and are not adjusted for batch or drift.',
        'Blank-positive features are widespread: 3,699 of 34,551 features are detected in BK_05; among the 1,107 detected in both blank and QC the median Blank/QC ratio is 0.81 and only 14.9% fall below 0.05. No blank-carryover threshold was applied to this legacy table.',
        'No ISNEG internal standard is present in this legacy evidence export; the full 29-run manifest includes ISNEG but it is outside this slice.',
        'Missing values are left-censored non-detections, not zeros; totals and correlations use detected features only.',
        'The full C18 manifest includes 29 negative-mode runs (7 QC, 3 blank, 1 IS, 9 C12, 9 C13); this export is a 4-run subset (BK_05, QC_01, soybean-C12-leaf-1, soybean-C13-leaf-1).',
    ],
}

# ===========================================================================
# pairing: 7,404 pair rows = 2,561 uniform candidates + 4,843 network hypotheses
# ===========================================================================
candidates = [p for p in pairs if p['source'] == 'uniform_candidate']
assert len(candidates) == 2561
ACCEPTED_PAIR_STATUS = {'ms2_hit', 'ms1_only_hit', 'ms2_carbon_conflict'}
accepted_candidates = [p for p in candidates if p['annotation_status'] in ACCEPTED_PAIR_STATUS]
assert len(accepted_candidates) == 522

pair_metrics = {
    'pairRows': len(pairs),
    'candidates': len(candidates),
    'networkHypotheses': sum(1 for p in pairs if p['source'] == 'network_hypothesis'),
    'withNetworkSupport': sum(1 for p in candidates if p.get('network_pair_id')),
    'annotated': 522,
    'ms2Hits': sum(1 for p in candidates if p['annotation_status'].startswith('ms2')),
    'ms1Only': sum(1 for p in candidates if p['annotation_status'] == 'ms1_only_hit'),
    'ms1CarbonConflicts': sum(1 for p in candidates if p['annotation_status'] == 'ms1_carbon_conflict'),
    'unannotated': sum(1 for p in candidates if p['annotation_status'] == 'none'),
    'ms2CarbonConflicts': sum(1 for p in candidates if p['annotation_status'] == 'ms2_carbon_conflict'),
    'networkPairHypotheses': sum(1 for p in pairs if p.get('network_pair_id')),
}
assert pair_metrics['networkHypotheses'] == 4843
assert pair_metrics['withNetworkSupport'] == 1046
assert pair_metrics['ms2Hits'] == 64 and pair_metrics['ms1Only'] == 458
assert pair_metrics['ms1CarbonConflicts'] == 538 and pair_metrics['unannotated'] == 1501
assert pair_metrics['networkPairHypotheses'] == 5889

pair_by_id = {p['pair_id']: p for p in pairs}
selected_pair = pair_by_id['P01092']
assert selected_pair['node_id'].endswith(':CP26086')
assert selected_pair['compound'] == 'daidzin'


def pair_public(row):
    return {
        'pairId': row['pair_id'],
        'nodeId': row['node_id'],
        'lightId': row['light_id'],
        'heavyId': row['heavy_id'],
        'compound': row['compound'],
        'library': row['library'],
        'annotationStatus': row['annotation_status'],
        'lightMz': row['light_mz'],
        'heavyMz': row['heavy_mz'],
        'modelModeMz': row['model_mode_mz'],
        'rt': row['rt'],
        'z': row['z'],
        'carbon': row['carbon'],
        'labelP': row['label_p'],
        'mockArea': row['mock_area'],
        'labelArea': row['label_area'],
        'qcArea': row['qc_area'],
        'blankArea': row['blank_area'],
        'evidenceLayer': row['evidence_layer'],
        'evidenceClass': row['evidence_class'],
        'networkPairId': row['network_pair_id'],
        'annotationCarbons': row['annotation_carbons'],
        'annotationCarbonStatus': row['annotation_carbon_status'],
    }


pairing_selected = pair_public(selected_pair)
pairing_selected.update({
    'selected': True,
    'alsoNetworkHypothesis': selected_pair['also_network_hypothesis'],
    'centroidStatus': selected_pair['centroid_status'],
    'lowerStatus': selected_pair['lower_status'],
    'modeGrid': selected_pair['mode_grid'],
    'shift': selected_pair['shift'],
    'source': selected_pair['source'],
    'protoLightMz': selected_pair['proto_light_mz'],
    'protoHeavyMz': selected_pair['proto_heavy_mz'],
})

# 2,561 uniform candidates; sorted by label_p descending (ties by pair_id).
scatter_sorted = sorted(candidates, key=lambda p: (-p['label_p'], p['pair_id']))
pairing_scatter = []
for p in scatter_sorted:
    pairing_scatter.append({
        'pairId': p['pair_id'],
        'carbon': p['carbon'],
        'labelP': p['label_p'],
        'annotationStatus': p['annotation_status'],
        'evidenceClass': p['evidence_class'],
        'rt': p['rt'],
        'selected': p['pair_id'] == 'P01092',
    })

layer_counter = Counter(p['evidence_layer'] for p in pairs)
LAYER_LABELS = {
    'paired_extracted_envelope': 'Paired extracted envelope',
    'raw_only_raw_window': 'Raw-only detection window',
    'network_pair_hypothesis': 'Network pair hypothesis',
}
LAYER_ORDER = ['paired_extracted_envelope', 'raw_only_raw_window', 'network_pair_hypothesis']
pairing_layers = [
    {'id': key, 'label': LAYER_LABELS[key], 'count': int(layer_counter[key])}
    for key in LAYER_ORDER
]
assert sum(l['count'] for l in pairing_layers) == 7404

cand_status_counter = Counter(p['annotation_status'] for p in candidates)
CAND_STATUS_DEFS = [
    ('ms2_hit', 'MS2-level'),
    ('ms2_carbon_conflict', 'MS2 C-conflict'),
    ('ms1_only_hit', 'MS1-only'),
    ('ms1_carbon_conflict', 'MS1 C-conflict'),
    ('none', 'Unannotated'),
]
pairing_candidate_status = [
    {'status': key, 'label': label, 'count': int(cand_status_counter.get(key, 0))}
    for key, label in CAND_STATUS_DEFS
]
assert sum(r['count'] for r in pairing_candidate_status) == 2561

# Table: rank 1 = focus P01092; rank 2 = P01093 (CL0007 M+1 member, unannotated)
# to show the isotope context; ranks 3–20 = highest label_p accepted-annotated
# candidates. The mix keeps real MS2-level and MS1-only evidence visible.
annotated_by_labelp = sorted(
    [p for p in candidates if p['annotation_status'] in ACCEPTED_PAIR_STATUS and p['pair_id'] != 'P01092'],
    key=lambda p: (-p['label_p'], p['pair_id']),
)
assert [p['pair_id'] for p in annotated_by_labelp[:18]][0] == 'P01575'
pair_rows_for_table = [selected_pair, pair_by_id['P01093']] + annotated_by_labelp[:18]
pairing_table = []
for rank, row in enumerate(pair_rows_for_table, 1):
    pairing_table.append({
        'rank': rank,
        'pairId': row['pair_id'],
        'compound': row['compound'],
        'library': row['library'],
        'annotationStatus': row['annotation_status'],
        'lightMz': row['light_mz'],
        'heavyMz': row['heavy_mz'],
        'rt': row['rt'],
        'carbon': row['carbon'],
        'labelP': row['label_p'],
        'mockArea': row['mock_area'],
        'labelArea': row['label_area'],
        'qcArea': row['qc_area'],
        'blankArea': row['blank_area'],
        'evidenceLayer': row['evidence_layer'],
        'evidenceClass': row['evidence_class'],
        'nodeId': row['node_id'],
        'selected': row['pair_id'] == 'P01092',
    })
assert len(pairing_table) == 20
assert pairing_table[1]['pairId'] == 'P01093'

pairing = {
    'metrics': pair_metrics,
    'selected': pairing_selected,
    'scatter': pairing_scatter,
    'layers': pairing_layers,
    'candidateStatus': pairing_candidate_status,
    'table': pairing_table,
    'tableNote': 'Rank 1 = focus P01092 (daidzin, CP26086). Rank 2 = P01093 (CL0007 M+1 member M462T312_NEG, unannotated) for isotope context. Ranks 3–20 = highest label_p accepted-annotated candidates excluding P01092.',
    'limitations': [
        'Candidate evidence only — putative legacy annotations, no confirmed compound identity. Isomers and co-elution remain possible; no authentic standards, replicates, FDR or independent validation exist in this export.',
        '7404 pair rows = 2561 uniform candidate pairs + 4843 network pair hypotheses. Candidate metrics (annotated 522 / MS2-level 64 / MS1-only 458 / MS1 C-conflict 538 / unannotated 1501) describe the 2561 uniform candidates only; network-only hypotheses are a separate evidence stream and are not candidates.',
        'Only 4 runs with a single QC and no ISNEG are present; label_p is a legacy model probability, not a validated error rate.',
        'MS2-level (64) includes 1 ms2_carbon_conflict candidate; 538 candidates carry an MS1 carbon conflict and 1501 are unannotated. Annotation carbon consistency is only established for 521 of 522 accepted candidates.',
        'P01092 (daidzin, CP26086, CL0007) is the focus pair; it is a candidate, not a confirmed identity. Its heavy partner H01092 has no standalone node entry (node_id = light feature CP26086).',
        'The 4-run evidence slice is not the 29-run full-C18 manifest; ISNEG is absent.',
    ],
}

# ===========================================================================
# network: 13,903 nodes, 4,561 edges, 2,105 clusters; focus CL0007
# ===========================================================================
CLUSTER_FOCUS = 'CL0007'
SELECTED_NODE = 'D717536366902097f22bfad9d839defdf:CP26086'
CONTEXT_NODE_ID = 'M503T312_NEG'

ROLE_EN = {
    '天然同位素候选': 'Natural-isotope candidate',
    '单同位素候选': 'Monoisotopic candidate',
    '单同位素加合物候选': 'Monoisotopic adduct candidate',
    'candidate_not_in_network': 'Candidate not in network',
}


def node_public(n):
    nid = n['node_id']
    short_id = nid.split(':', 1)[1] if ':' in nid else nid
    return {
        'id': nid,
        'shortId': short_id,
        'label': n['label'],
        'mz': n['mz'],
        'rt': n['rt'],
        'cluster': n['cluster'],
        'clusterSize': n['cluster_size'],
        'annotationStatus': n['annotation_status'],
        'compound': n['compound'],
        'library': n['library'],
        'formula': n['formula'],
        'carbons': n['carbons'],
        'degree': n['degree'],
        'isfDegree': n['isf_degree'],
        'isCandidate': n['is_candidate'],
        'isAnnotated': n['is_annotated'],
        'isContext': n['cluster'] is None,
        'networkRole': ROLE_EN.get(n['network_role'], n['network_role']),
        'mockArea': n['mock_area'],
        'score': n['score'],
        'adduct': n['adduct'],
        'evidenceLayer': n['evidence_layer'],
        'evidenceClass': n['evidence_class'],
        'carbonStatus': n['carbon_status'],
        'networkRoleRaw': n['network_role'],
        'pairRt': n.get('pair_rt'),
        'featureId': n['feature_id'],
    }


def edge_public(e):
    return {
        'id': e['id'],
        'source': e['from_node'],
        'target': e['to_node'],
        'fromLabel': e['from_label'],
        'toLabel': e['to_label'],
        'type': e['type'],
        'annotation': e['annotation'],
        'neutralLoss': e['neutral_loss'],
        'charge': e['charge'],
        'deltaMz': e['delta_mz'],
        'deltaPpm': e['delta_ppm'],
        'rtDiff': e['rt_diff'],
        'massErrorDa': e['mass_error_da'],
        'mzErrorPpm': e['mz_error_ppm'],
        'areaRatio': e['area_ratio'],
        'shapeCor': e['shape_cor'],
        'coreEdge': e['core_edge'],
        'layer': e['source'],
    }


node_by_id = {n['node_id']: n for n in nodes}
cluster_nodes = [n for n in nodes if n['cluster'] == CLUSTER_FOCUS]
cluster_node_ids = {n['node_id'] for n in cluster_nodes}
assert len(cluster_nodes) == 8
assert {n['label'] for n in cluster_nodes} == {
    'M416T312_NEG', 'M452T312_NEG', 'M451T312_NEG', 'M462T312_NEG',
    'M461T312_3_NEG', 'M415T312_NEG', 'M463T312_NEG', 'M464T312_NEG',
}
intra_edges = [e for e in edges if e['from_node'] in cluster_node_ids and e['to_node'] in cluster_node_ids]
incident_edges = [e for e in edges if e['from_node'] == SELECTED_NODE or e['to_node'] == SELECTED_NODE]
assert len(intra_edges) == 11
assert len(incident_edges) == 4
assert sorted(e['id'] for e in incident_edges) == ['E00027', 'E02666', 'E02686', 'E03559']

context_ids = []
for e in incident_edges:
    for endpoint in (e['from_node'], e['to_node']):
        if endpoint not in cluster_node_ids and endpoint not in context_ids:
            context_ids.append(endpoint)
assert context_ids == ['M503T312_NEG'], context_ids

# cluster-level aggregates
by_id = node_by_id
cluster_node_map = defaultdict(list)
for n in nodes:
    if n['cluster']:
        cluster_node_map[n['cluster']].append(n)
cluster_edge_map = defaultdict(list)
for e in edges:
    a = by_id.get(e['from_node'])
    b = by_id.get(e['to_node'])
    if a and b and a['cluster'] and a['cluster'] == b['cluster']:
        cluster_edge_map[a['cluster']].append(e)

# rank clusters by size desc then cluster id
cluster_ranking = sorted(cluster_node_map, key=lambda cid: (-len(cluster_node_map[cid]), cid))
assert cluster_ranking.index('CL0007') == 6  # rank 7
assert cluster_ranking[0] == 'CL0001'

network_table = []
for rank, cid in enumerate(cluster_ranking[:14], 1):
    ns = cluster_node_map[cid]
    es = cluster_edge_map[cid]
    annotated_nodes = [n for n in ns if n['is_annotated']]
    top = max(annotated_nodes, key=lambda n: (n['score'] if n['score'] is not None else -1), default=None)
    mzs = [n['mz'] for n in ns]
    rts = [n['rt'] for n in ns]
    top_node = max(ns, key=lambda n: (n['mock_area'] if n['mock_area'] is not None else -1))
    rt_lo, rt_hi = min(rts), max(rts)
    rt_text = f'{rt_lo:.1f} s' if abs(rt_hi - rt_lo) < 0.05 else f'{rt_lo:.1f}–{rt_hi:.1f} s'
    network_table.append({
        'rank': rank,
        'cluster': cid,
        'nodes': len(ns),
        'edges': len(es),
        'coreEdges': sum(1 for e in es if e['core_edge']),
        'contextEdges': sum(1 for e in es if not e['core_edge']),
        'isotope': sum(1 for e in es if e['type'] == 'isotope'),
        'adduct': sum(1 for e in es if e['type'] == 'adduct'),
        'isf': sum(1 for e in es if e['type'] == 'isf'),
        'annotatedNodes': len(annotated_nodes),
        'ms2Nodes': sum(1 for n in ns if n['annotation_status'].startswith('ms2')),
        'topCompound': top['compound'] if top else None,
        'topCompoundScore': top['score'] if top else None,
        'topNode': top_node['label'],
        'mzRange': f'{min(mzs):.2f}–{max(mzs):.2f}',
        'rtRange': rt_text,
        'focus': cid == CLUSTER_FOCUS,
    })

network_selected = {
    'clusterId': CLUSTER_FOCUS,
    'selectedNodeId': SELECTED_NODE,
    'nodeCount': len(cluster_nodes),
    'nodes': [node_public(n) for n in cluster_nodes],
    'contextNodes': [node_public(by_id[cid]) for cid in context_ids],
    'edges': [edge_public(e) for e in intra_edges],
    'incidentEdges': [edge_public(e) for e in incident_edges],
    'clusterRank': cluster_ranking.index(CLUSTER_FOCUS) + 1,
    'focus': True,
    'selectedPairId': 'P01092',
    'topCompound': 'daidzin',
    'topScore': 0.768827755124457,
    'annotatedNodes': 2,
    'ms2Nodes': 2,
}
assert len(network_selected['nodes']) == 8
assert len(network_selected['contextNodes']) == 1
assert len(network_selected['edges']) == 11
assert len(network_selected['incidentEdges']) == 4

node_status_counter = Counter(n['annotation_status'] for n in nodes)
ms2_nodes = sum(1 for n in nodes if n['annotation_status'].startswith('ms2'))
ms1_nodes = sum(1 for n in nodes if n['annotation_status'] == 'ms1_only_hit')
annotated_nodes_count = sum(1 for n in nodes if n['is_annotated'])
assert annotated_nodes_count == 522 and ms2_nodes == 64 and ms1_nodes == 458

n_clustered = sum(1 for n in nodes if n['cluster'] is not None)
n_singletons = sum(1 for n in nodes if n['network_role'] is None)
n_candidate_only = sum(1 for n in nodes if n['network_role'] == 'candidate_not_in_network')
assert n_clustered == 5155 and n_singletons == 8636 and n_candidate_only == 112
assert n_clustered + n_singletons + n_candidate_only == len(nodes)

edge_type_counter = Counter(e['type'] for e in edges)
edge_core_counter = Counter(e['core_edge'] for e in edges)
assert edge_type_counter == {'isotope': 2997, 'adduct': 825, 'isf': 739}
assert edge_core_counter == {True: 3091, False: 1470}

evidence = []
for edge_type, label in [('isotope', 'Isotope'), ('adduct', 'Adduct'), ('isf', 'ISF')]:
    subset = [e for e in edges if e['type'] == edge_type]
    evidence.append({
        'type': label,
        'count': len(subset),
        'core': sum(1 for e in subset if e['core_edge']),
        'context': sum(1 for e in subset if not e['core_edge']),
    })
assert sum(e['count'] for e in evidence) == 4561
assert sum(e['core'] for e in evidence) == 3091 and sum(e['context'] for e in evidence) == 1470

size_counter = Counter(c['size'] for c in clusters)
network_size_dist = [
    {'size': str(size), 'count': int(size_counter.get(size, 0))}
    for size in range(2, 14)
]
assert sum(r['count'] for r in network_size_dist) == 2105
assert max(c['size'] for c in clusters) == 13
assert sum(1 for c in clusters if c['size'] == 2) == 1551

status_mix = [
    {'key': 'ms2', 'label': 'MS2-level', 'count': ms2_nodes, 'statuses': ['ms2_hit', 'ms2_carbon_conflict']},
    {'key': 'ms1', 'label': 'MS1-only', 'count': ms1_nodes, 'statuses': ['ms1_only_hit']},
    {'key': 'conflict', 'label': 'MS1 C-conflict', 'count': node_status_counter.get('ms1_carbon_conflict', 0), 'statuses': ['ms1_carbon_conflict']},
    {'key': 'none', 'label': 'Unannotated', 'count': node_status_counter.get('none', 0), 'statuses': ['none']},
]
assert sum(r['count'] for r in status_mix) == 13903

# Atlas: all 13,903 nodes (rt, mz rounded for compactness; status collapsed to
# the same 4 groups as statusMix; selected = the 8 CL0007 nodes).
ATLAS_STATUS = {
    'ms2_hit': 'ms2',
    'ms2_carbon_conflict': 'ms2',
    'ms1_only_hit': 'ms1',
    'ms1_carbon_conflict': 'conflict',
    'none': 'none',
}
atlas = [
    {
        'rt': round(n['rt'], 2),
        'mz': round(n['mz'], 4),
        'status': ATLAS_STATUS[n['annotation_status']],
        'cluster': n['cluster'],
        'selected': n['cluster'] == CLUSTER_FOCUS,
    }
    for n in nodes
]
assert len(atlas) == 13903 and sum(1 for a in atlas if a['selected']) == 8

network_metrics = {
    'nodes': len(nodes),
    'clusteredNodes': n_clustered,
    'singletons': n_singletons,
    'unclusteredCandidates': n_candidate_only,
    'unclusteredNodes': n_singletons + n_candidate_only,
    'clusters': len(clusters),
    'largestCluster': 13,
    'coreEdges': 3091,
    'contextEdges': 1470,
    'edges': len(edges),
    'isotopeEdges': edge_type_counter['isotope'],
    'adductEdges': edge_type_counter['adduct'],
    'isfEdges': edge_type_counter['isf'],
    'annotatedNodes': annotated_nodes_count,
    'ms2Nodes': ms2_nodes,
    'ms1Nodes': ms1_nodes,
    'reconciliation': 'nodes 13903 = clusteredNodes 5155 + singletons 8636 + unclusteredCandidates 112; unclusteredNodes 8748 = singletons 8636 + unclusteredCandidates 112. summary.json network_nodes 13791 = clusteredNodes + singletons only (omits the 112 candidate_not_in_network nodes).',
}

network = {
    'metrics': network_metrics,
    'selected': network_selected,
    'sizeDist': network_size_dist,
    'evidence': evidence,
    'statusMix': status_mix,
    'atlas': atlas,
    'atlasSampled': False,
    'atlasTotal': len(atlas),
    'table': network_table,
    'limitations': [
        'Legacy feature-network evidence export only: 13,903 nodes / 4,561 edges, of which 5,155 nodes form 2,105 clusters (size 2–13). 8,636 singleton network nodes and 112 candidate_not_in_network nodes are unclustered: 5,155 + 8,636 + 112 = 13,903. summary.json network_nodes = 13,791 counts clustered + singletons only and omits the 112 candidate-only nodes.',
        'The focused graph shows CL0007 (8 nodes, 11 intra-cluster edges: 8 core + 3 context) plus one ISF context node (M503T312_NEG) and edge E03559; the overview charts and table summarise all 2,105 clusters (13,903 nodes, 4,561 edges). CL0007 ranks 7th of 2,105 clusters by size.',
        'ISF context edges do not merge clusters: all 739 ISF edges are context-only; core edges = isotope (2,663) + adduct (428) = 3,091. The remaining 1,470 context edges are 334 isotope + 397 adduct + 739 ISF.',
        'Annotation per node is putative and present for only 522 nodes (64 MS2-level, 458 MS1-only); 538 nodes carry an MS1 carbon conflict and 12,843 are unannotated.',
        'Edges and clusters come from the 4-run legacy evidence slice (BK_05, QC_01, soybean-C12-leaf-1, soybean-C13-leaf-1), not the 29-run full-C18 manifest; ISNEG is absent.',
        'Atlas contains all 13,903 nodes rounded to 2 dp RT / 4 dp m/z; selected = the 8 CL0007 nodes. Component sizes are for selected core isotope/adduct edges only; ISF context edges do not merge clusters.',
    ],
}

# ===========================================================================
# annotation: 2,561 candidate annotations (522 accepted), focus daidzin CP26086
# ===========================================================================
accepted = [a for a in annotations if a['score'] is not None]
assert len(accepted) == 522
scores = [a['score'] for a in accepted]
median_score = round(statistics.median(scores), 4)  # 0.8438
assert median_score == 0.8438

lib_counter = {"ms2": Counter(), "ms1": Counter(), "total": Counter()}
for a in accepted:
    key = "ms2" if a['annotation_status'].startswith('ms2') else "ms1"
    lib_counter[key][a['library']] += 1
    lib_counter['total'][a['library']] += 1
LIB_ORDER = [lib for lib, _ in lib_counter['total'].most_common()]
annotation_sources = [
    {
        'source': lib,
        'ms2': int(lib_counter['ms2'].get(lib, 0)),
        'ms1Only': int(lib_counter['ms1'].get(lib, 0)),
        'total': int(lib_counter['total'].get(lib, 0)),
    }
    for lib in LIB_ORDER
]
assert [r['total'] for r in annotation_sources] == [154, 139, 99, 81, 49]
assert sum(r['ms2'] for r in annotation_sources) == 64
assert sum(r['ms1Only'] for r in annotation_sources) == 458
assert sum(r['total'] for r in annotation_sources) == 522

# selected annotation
ann_by_node = {a['node_id']: a for a in annotations}
ann_sel = ann_by_node[SELECTED_NODE]
assert ann_sel['pair_id'] == 'P01092' and ann_sel['compound'] == 'daidzin'
mirror_sel = [m for m in mirror if m['node_id'] == SELECTED_NODE]
assert len(mirror_sel) == 12
mirror_library = [
    {
        'mz': m['mz'],
        'intensity': m['intensity'],
        'libraryId': m['library_id'],
        'labId': m['lab_id'],
        'compound': m['compound'],
        'ce': m['ce'],
    }
    for m in mirror_sel
]

# Monoisotopic masses (IUPAC) for the selected formula + formate adduct.
MONO = {'C': 12.0, 'H': 1.00782503223, 'N': 14.00307400443, 'O': 15.99491461957,
        'P': 30.97376199842, 'S': 31.9720711744}
ELECTRON = 0.000548579909065
FORMATE = 12.0 + 1.00782503223 + 2 * 15.99491461957 + ELECTRON  # HCOO− = 44.998203


def formula_mass(formula):
    total = 0.0
    for element, count in re.findall(r'([A-Z][a-z]?)(\d*)', formula):
        total += MONO[element] * (int(count) if count else 1)
    return total


sel_formula_mass = formula_mass(ann_sel['formula'])
theoretical_mz = round(sel_formula_mass + FORMATE, 4)  # [M+FA−H]⁻ = M + HCOO−
assert theoretical_mz == 461.1089, theoretical_mz
recomputed_ppm = round((ann_sel['mz'] - (sel_formula_mass + FORMATE)) / (sel_formula_mass + FORMATE) * 1e6, 4)

annotation_selected = {
    'nodeId': ann_sel['node_id'],
    'pairId': ann_sel['pair_id'],
    'component': ann_sel['cluster'],
    'metabolite': ann_sel['compound'],
    'formula': ann_sel['formula'],
    'adduct': ann_sel['adduct'],
    'carbons': ann_sel['carbons'],
    'observedMz': ann_sel['mz'],
    'theoreticalMz': theoretical_mz,
    'mzError': ann_sel['mz_error'],
    'mzErrorRecomputed': recomputed_ppm,
    'mzErrorUnit': 'ppm',
    'rt': ann_sel['rt'],
    'score': ann_sel['score'],
    'source': ann_sel['library'],
    'libraryId': mirror_sel[0]['library_id'],
    'labId': mirror_sel[0]['lab_id'],
    'ce': mirror_sel[0]['ce'],
    'confidence': 'MS2-level',
    'annotationStatus': ann_sel['annotation_status'],
    'carbonStatus': ann_sel['carbon_status'],
    'modelCarbon': ann_sel['model_carbon'],
    'selectedCarbon': ann_sel['selected_carbon'],
    'inchikey': ann_sel['inchikey'],
    'keggId': ann_sel['kegg_id'],
    'hmdbId': ann_sel['hmdb_id'],
    'cas': ann_sel['cas'],
    'mirrorLibrary': mirror_library,
    'evidence': [
        {
            'label': 'Library match score',
            'value': '0.7688',
            'detail': 'PlantCyc-gma MS2 library candidate for daidzin (library_id plantcyc_gma_ms2 · lab_id CPD-3424 · CE MassBank__PR040203__Ramp_5-60_V). Legacy candidate score — putative, not a confirmed identity.',
            'status': 'pass',
        },
        {
            'label': 'MS2-level evidence',
            'value': '12 library peaks',
            'detail': 'annotation_status ms2_hit at level 2; the library mirror for CP26086 has 12 peaks. The observed MS2 trace is delivered separately in realTraces.annotation.observedMs2 — no cosine is computed here.',
            'status': 'pass',
        },
        {
            'label': 'Mass error & formula',
            'value': '3.45 ppm',
            'detail': 'Observed m/z 461.110526 vs theoretical 461.1089 for C21H20O9 as [M+FA−H]⁻; legacy mz_error = 3.454 ppm (recomputed 3.45 ppm from formula mass).',
            'status': 'pass',
        },
        {
            'label': 'Carbon & isotope consistency',
            'value': '21 = 21',
            'detail': 'MS2 top candidate carbon count 21 matches the isotope-pair model carbon count 21 (carbon_status = match); paired with P01092 (21 ¹³C, label_p 0.9647, RT 311.92 s; network pair NP05300).',
            'status': 'pass',
        },
    ],
    'alternatives': [],
    'level': ann_sel['level'],
    'ss': ann_sel['ss'],
    'formulaSource': ann_sel['formula_source'],
    'originalCompound': ann_sel['original_compound'],
    'originalCarbon': ann_sel['original_carbon'],
    'originalLibraryFamily': ann_sel['original_library_family'],
    'carbonNote': ann_sel['carbon_note'],
    'labelP': ann_sel['label_p'],
    'mirrorPeakCount': len(mirror_library),
}

# 2,561-point annotation scatter. All candidates are included; the 522 accepted
# annotations carry score / ppmError (legacy mz_error is in ppm — verified:
# CP26086 mz_error 3.454 ppm ≈ recomputed 3.45 ppm from the formula mass).
SCATTER_STATUS = {
    'ms2_hit': 'MS2-level',
    'ms2_carbon_conflict': 'MS2 C-conflict',
    'ms1_only_hit': 'MS1-only',
    'ms1_carbon_conflict': 'MS1 C-conflict',
    'none': 'Unannotated',
}
ann_scatter_sorted = sorted(
    annotations,
    key=lambda a: (a['score'] is None, -(a['score'] if a['score'] is not None else 0.0), a['pair_id']),
)
annotation_scatter = []
for a in ann_scatter_sorted:
    annotation_scatter.append({
        'name': a['compound'] if a['compound'] is not None else 'Unannotated',
        'ppmError': None if a['mz_error'] is None else round(a['mz_error'], 4),
        'score': None if a['score'] is None else round(a['score'], 4),
        'status': SCATTER_STATUS[a['annotation_status']],
        'source': a['library'],
        'selected': a['pair_id'] == 'P01092' and a['node_id'] == SELECTED_NODE,
        'pairId': a['pair_id'],
        'annotationStatus': a['annotation_status'],
    })
assert len(annotation_scatter) == 2561
assert sum(1 for p in annotation_scatter if p['selected']) == 1
assert sum(1 for p in annotation_scatter if p['score'] is not None) == 522
assert {p['status'] for p in annotation_scatter} == {
    'MS2-level', 'MS2 C-conflict', 'MS1-only', 'MS1 C-conflict', 'Unannotated',
}

# 22-row table: rank 1 = focus daidzin; ranks 2–12 = top 11 other MS2-level
# accepted candidates by score; ranks 13–22 = top 10 MS1-only by score.
ms2_ranked = sorted(
    [a for a in accepted if a['annotation_status'].startswith('ms2') and a['pair_id'] != 'P01092'],
    key=lambda a: (-a['score'], a['pair_id']),
)
ms1_ranked = sorted(
    [a for a in accepted if a['annotation_status'] == 'ms1_only_hit'],
    key=lambda a: (-a['score'], a['pair_id']),
)
assert ms2_ranked[0]['compound'] == 'genistein'
table_ann_pick = [ann_sel] + ms2_ranked[:11] + ms1_ranked[:10]
assert len(table_ann_pick) == 22
assert [a['compound'] for a in ms2_ranked[:11]] == [
    'genistein', 'Formononetin', 'Adipic acid', '4-HYDROXYBENZALDEHYDE', 'Formononetin',
    'CITRAMALATE', 'Maleic acid', '4-Vinylphenol', 'Methylsuccinic acid',
    '(9Z,12Z,15Z)-Octadecatrienoic acid', 'Threonic acid',
]

annotation_table = []
for rank, a in enumerate(table_ann_pick, 1):
    status = SCATTER_STATUS[a['annotation_status']]
    annotation_table.append({
        'rank': rank,
        'compound': a['compound'],
        'formula': a['formula'],
        'carbons': a['carbons'],
        'library': a['library'],
        'adduct': a['adduct'],
        'mz': round(a['mz'], 4),
        'rt': round(a['rt'], 2),
        'score': round(a['score'], 4),
        'mzError': round(a['mz_error'], 4),
        'status': status,
        'selected': rank == 1,
        'pairId': a['pair_id'],
        'nodeId': a['node_id'],
        'cluster': a['cluster'],
        'annotationStatus': a['annotation_status'],
    })
assert annotation_table[0]['compound'] == 'daidzin' and annotation_table[0]['selected'] is True
assert sum(1 for r in annotation_table if r['selected']) == 1
assert any(r['status'] == 'MS2-level' for r in annotation_table[1:])
assert any(r['status'] == 'MS1-only' for r in annotation_table)

annotation = {
    'metrics': {
        'candidates': 2561,
        'accepted': 522,
        'ms2Level': 64,
        'ms1Only': 458,
        'ms1CarbonConflicts': 538,
        'unannotated': 1501,
        'annotatedNodes': annotated_nodes_count,
        'medianScore': median_score,
        'libraries': 5,
        'mirrorSpectra': 64,
        'mirrorPeaks': 706,
        'ms2CarbonConflicts': 1,
        'carbonConsistent': 521,
    },
    'selected': annotation_selected,
    'scatter': annotation_scatter,
    'sources': annotation_sources,
    'table': annotation_table,
    'mzErrorUnit': 'ppm',
    'tableNote': 'Rank 1 = focus P01092 daidzin (MS2-level). Ranks 2–12 = highest-scoring other MS2-level accepted candidates; ranks 13–22 = highest-scoring MS1-only accepted candidates. Scores are legacy putative library candidate scores, not probabilities of identity.',
    'scatterNote': 'All 2,561 candidate annotation rows: 522 accepted (score & ppmError present), 538 MS1 C-conflict and 1,501 unannotated (score/ppmError null). ppmError = legacy mz_error in ppm; 4,843 network-only pair hypotheses have no annotation row and are not in this scatter.',
    'limitations': [
        'Putative legacy library annotations only: no authentic standards, no FDR control, no independent validation. MS2-level does not equal a confirmed identity; isomers and co-elution remain possible.',
        'ClassyFire / chemical taxonomy was not run in the legacy pipeline; the pathway view uses KEGG pathway functional categories only (not chemical classes).',
        'Legacy scores are candidate library scores; MS1-only scores reach 1.0 on mass/formula match alone and do not imply MS2 confirmation. The 522 accepted = 64 MS2-level (63 ms2_hit + 1 ms2_carbon_conflict) + 458 MS1-only; 538 candidates carry an MS1 carbon conflict and 1,501 are unannotated.',
        'Only 132 of 522 accepted annotations map to the 1,308-compound KEGG-gmx clean background via real kegg_id or exact name/synonym (85 unique KEGG compound IDs); pathway ORA uses that subset.',
        'Only 4 of 29 negative-mode runs and a single QC injection are present in this legacy evidence export; no ISNEG; statistics describe this slice only.',
        'Observed MS2 for CP26086 is extracted separately (realTraces.annotation.observedMs2); the 12 CP26086 rows in mirror.json are the library mirror only. No cosine/identity conclusion is drawn here.',
    ],
}

# ===========================================================================
# pathway: real KEGG-gmx over-representation analysis (derived, documented)
# ===========================================================================
# KEGG BRITE "KEGG pathway maps" functional categories (br08901) for the 106
# gmx pathways that carry at least one background compound in the real map.
CATEGORY_MAP_NUMBERS = {
    'Global and overview maps': [
        '01100', '01110', '01200', '01210', '01212', '01230', '01232', '01240', '01250', '01320',
    ],
    'Carbohydrate metabolism': [
        '00010', '00020', '00030', '00040', '00051', '00052', '00053', '00500', '00562', '00566',
        '00620', '00630', '00640', '00650', '00660',
    ],
    'Energy metabolism': ['00710', '00910', '00920'],
    'Lipid metabolism': [
        '00061', '00062', '00071', '00073', '00100', '00561', '00564', '00565', '00590', '00591',
        '00592', '00600', '01040',
    ],
    'Nucleotide metabolism': ['00230', '00240'],
    'Amino acid metabolism': [
        '00220', '00250', '00260', '00270', '00280', '00290', '00300', '00310', '00330', '00340',
        '00350', '00360', '00380', '00400',
    ],
    'Metabolism of other amino acids': [
        '00410', '00430', '00440', '00450', '00460', '00470', '00480',
    ],
    'Glycan biosynthesis and metabolism': [
        '00510', '00513', '00520', '00531', '00540', '00541', '00563', '00603', '00604',
    ],
    'Metabolism of cofactors and vitamins': [
        '00130', '00670', '00730', '00740', '00750', '00760', '00770', '00780', '00785', '00790',
        '00860',
    ],
    'Metabolism of terpenoids and polyketides': [
        '00900', '00902', '00904', '00905', '00906', '00908', '00909',
    ],
    'Biosynthesis of other secondary metabolites': [
        '00232', '00261', '00901', '00940', '00941', '00942', '00943', '00944', '00945', '00950',
        '00960', '00965', '00966', '00999',
    ],
    'Translation': ['00970'],
}
CATEGORY_OF_NUM = {}
for _cat, _nums in CATEGORY_MAP_NUMBERS.items():
    for _num in _nums:
        assert _num not in CATEGORY_OF_NUM, _num
        CATEGORY_OF_NUM[_num] = _cat

# Disambiguate the two identically-named KEGG glycosphingolipid maps with the
# full BRITE names (used only for displayName; `pathway` keeps the map name).
DISPLAY_NAME_OVERRIDES = {
    'gmx00603': 'Glycosphingolipid biosynthesis - globo and isoglobo series',
    'gmx00604': 'Glycosphingolipid biosynthesis - ganglio series',
}

clean_by_id = {r['compound_id']: r for r in clean_compounds}
path_comp = defaultdict(set)
path_name = {}
for r in pathway_map_rows:
    path_comp[r['pathway_id']].add(r['compound_id'])
    path_name[r['pathway_id']] = r['pathway_name']

qc_by_pathway = {r['pathway_id']: r for r in pathway_qc}
map_id_by = {pid: qc_by_pathway[pid]['map_id'] for pid in path_comp}
assert len(path_comp) == 106
assert set(map_id_by) <= set(qc_by_pathway)

# category per tested pathway (map number after "map")
cat_of_pathway = {}
for pid in path_comp:
    num = map_id_by[pid][3:]
    assert num in CATEGORY_OF_NUM, (pid, map_id_by[pid])
    cat_of_pathway[pid] = CATEGORY_OF_NUM[num]

# --- accepted annotation -> KEGG-gmx clean compound mapping -----------------
# Route 1: accepted annotation kegg_id that exists in the clean compound list.
# Route 2: exact (case-insensitive, whitespace-normalised) compound name or
# synonym in kegg_gmx_clean_compounds.tsv. Everything else is left unmapped.
def norm_name(value):
    return re.sub(r'\s+', ' ', unicodedata.normalize('NFKC', value or '').strip().casefold())


name_to_ids = defaultdict(set)
for r in clean_compounds:
    name_to_ids[norm_name(r['compound_name'])].add(r['compound_id'])
    for syn in r['synonyms'].split(' // '):
        if syn.strip():
            name_to_ids[norm_name(syn)].add(r['compound_id'])
assert set(name_to_ids) and len(clean_by_id) == 1308

mapped_rows = []
route_counter = Counter()
unmapped_rows = []
for a in accepted:
    cid = None
    route = None
    kid = (a.get('kegg_id') or '').strip()
    if kid and kid in clean_by_id:
        cid = kid
        route = 'kegg_id'
    if cid is None:
        hits = name_to_ids.get(norm_name(a.get('compound')), set())
        if len(hits) == 1:
            cid = next(iter(hits))
            route = 'compound_name'
    if cid is None:
        unmapped_rows.append(a)
    else:
        mapped_rows.append((a, cid, route))
        route_counter[route] += 1

mapped_ids = {cid for _, cid, _ in mapped_rows}
mapped_rows_n = len(mapped_rows)
assert mapped_rows_n == 132, mapped_rows_n
assert len(mapped_ids) == 85, len(mapped_ids)
assert route_counter == {'kegg_id': 128, 'compound_name': 4}, route_counter
assert mapped_ids <= set(clean_by_id)
# every mapped background compound appears in >=1 tested pathway
comp_in_paths = set()
for ids in path_comp.values():
    comp_in_paths |= ids
assert mapped_ids <= comp_in_paths

BACKGROUND = len(clean_by_id)  # 1308 compounds, all present in the map
N_MAPPED = len(mapped_ids)     # 85 unique KEGG ids
assert BACKGROUND == 1308 and N_MAPPED == 85


def log_comb(n, k):
    if k < 0 or k > n:
        return -1e300
    return math.lgamma(n + 1) - math.lgamma(k + 1) - math.lgamma(n - k + 1)


def hypergeom_sf(k, K, n, N):
    """P(X >= k) for X ~ Hypergeometric(N population, K successes, n draws)."""
    if k <= 0:
        return 1.0
    lo = max(0, n - (N - K))
    hi = min(n, K)
    if k > hi:
        return 0.0
    logs = [
        log_comb(K, i) + log_comb(N - K, n - i) - log_comb(N, n)
        for i in range(max(k, lo), hi + 1)
    ]
    peak = max(logs)
    return math.exp(peak) * sum(math.exp(v - peak) for v in logs)


# sanity: PMF over all i sums to 1
_check = sum(math.exp(log_comb(85, i) + log_comb(1308 - 85, 30 - i) - log_comb(1308, 30))
             for i in range(0, 31) if 30 - i <= 1308 - 85)
assert abs(_check - 1.0) < 1e-9, _check

enrichment_unsorted = []
for pid in path_comp:
    members = path_comp[pid] & mapped_ids
    hits = len(members)
    size = len(path_comp[pid])
    p_value = hypergeom_sf(hits, size, N_MAPPED, BACKGROUND)
    enrichment_unsorted.append({
        'id': pid,
        'mapId': map_id_by[pid],
        'pathway': path_name[pid],
        'displayName': DISPLAY_NAME_OVERRIDES.get(pid, path_name[pid]),
        'category': cat_of_pathway[pid],
        'hits': hits,
        'pathwaySize': size,
        'richFactor': round(hits / size, 4) if size else 0.0,
        'pValue': float(f'{p_value:.6g}'),
        'fdr': None,
        'significant': False,
        'metabolites': sorted(clean_by_id[cid]['compound_name'] for cid in members),
    })

# BH across all 106 tested pathways (sorted by raw p, then rich factor).
enrichment_sorted = sorted(
    enrichment_unsorted,
    key=lambda r: (r['pValue'], -r['richFactor'], r['mapId']),
)
m_tests = len(enrichment_sorted)
running = 1.0
for i in range(m_tests - 1, -1, -1):
    row = enrichment_sorted[i]
    raw = row['pValue'] * m_tests / (i + 1)
    running = min(running, raw)
    row['fdr'] = float(f'{min(1.0, running):.6g}')
for row in enrichment_sorted:
    row['significant'] = row['fdr'] < 0.05

sig_count = sum(1 for r in enrichment_sorted if r['significant'])
assert sig_count == 1, sig_count
assert enrichment_sorted[0]['id'] == 'gmx00940'
assert enrichment_sorted[0]['pathway'] == 'Phenylpropanoid biosynthesis'
assert enrichment_sorted[1]['id'] == 'gmx00950'

# class counts: distinct mapped KEGG IDs appearing in >=1 pathway of the category
class_ids = defaultdict(set)
class_pathways = Counter()
for pid in path_comp:
    cat = cat_of_pathway[pid]
    class_pathways[cat] += 1
    class_ids[cat] |= (path_comp[pid] & mapped_ids)
pathway_classes = sorted(
    [
        {'name': name, 'count': len(class_ids[name]), 'pathways': int(class_pathways[name])}
        for name in class_ids
    ],
    key=lambda r: (-r['count'], r['name']),
)
assert sum(1 for _ in pathway_classes) == len(pathway_classes)
assert any(r['name'] == 'Biosynthesis of other secondary metabolites' for r in pathway_classes)

# Sankey: functional category -> top 8 pathways by FDR (value = mapped hits).
top8 = enrichment_sorted[:8]
sankey_categories = []
for row in top8:
    if row['category'] not in sankey_categories:
        sankey_categories.append(row['category'])
sankey_nodes = [
    {'name': name, 'kind': 'class'} for name in sankey_categories
] + [
    {'name': row['pathway'], 'kind': 'pathway', 'significant': row['significant'], 'mapId': row['mapId']}
    for row in top8
]
sankey_links = [
    {'source': row['category'], 'target': row['pathway'], 'value': row['hits']}
    for row in top8
]
assert len({n['name'] for n in sankey_nodes}) == len(sankey_nodes)
assert all(link['value'] > 0 for link in sankey_links)
assert sum(link['value'] for link in sankey_links) == sum(r['hits'] for r in top8)
assert len(top8) == 8 and sum(1 for r in top8 if r['significant']) == 1

pathway = {
    'metrics': {
        'annotatedMetabolites': 522,
        'mappedMetabolites': mapped_rows_n,
        'mappedKeggIds': N_MAPPED,
        'pathwaysTested': m_tests,
        'significantPathways': sig_count,
        'topPathway': enrichment_sorted[0]['pathway'],
        'categoryCount': len(pathway_classes),
        'backgroundSize': BACKGROUND,
        'pathwayCount': m_tests,
        'mappingCoveragePct': round(mapped_rows_n / 522 * 100.0, 1),
    },
    'backgroundSize': BACKGROUND,
    'pathwayCount': m_tests,
    'method': 'Derived KEGG-gmx over-representation analysis on the 522 accepted legacy annotations: mapped to the 1,308 KEGG-gmx clean compounds by real kegg_id (128 rows) or exact case-insensitive name/synonym (4 rows) → 132 rows / 85 unique KEGG IDs. Hypergeometric upper-tail test per pathway (background 1,308; pathwaySize = unique background compounds in the pathway); BH FDR across all 106 tested pathways. hits = mapped IDs present in the pathway.',
    'enrichment': enrichment_sorted,
    'classes': pathway_classes,
    'sankey': {
        'nodes': sankey_nodes,
        'links': sankey_links,
        'note': 'Functional category (KEGG pathway category) → top 8 pathways by FDR; link value = mapped hits. Only the top pathway (Phenylpropanoid biosynthesis) is significant at FDR < 0.05; the other 7 are the next-ranked pathways.',
        'pathwayCount': len(top8),
        'significantCount': sum(1 for r in top8 if r['significant']),
        'rankBasis': 'fdr',
    },
    'table': [dict(row) for row in enrichment_sorted[:14]],
    'classNote': 'ClassyFire was NOT run in the legacy pipeline. `classes` are KEGG pathway functional categories (KEGG BRITE hierarchy of the KEGG map IDs), not chemical taxonomy. Counts = distinct mapped KEGG-gmx compound IDs appearing in ≥1 pathway of that category; a compound can occur in more than one category, so counts may sum to more than mappedKeggIds (85).',
    'limitations': [
        'KEGG-gmx ORA is derived here, not part of the legacy dashboard export. Only 132 of 522 accepted annotations (25.3%) map to the 1,308-compound KEGG-gmx clean background via real kegg_id (128 rows) or exact case-insensitive name/synonym (4 rows) → 85 unique KEGG compound IDs; 390 accepted rows are unmapped and excluded.',
        'Background = all 1,308 KEGG-gmx clean compounds; all appear in ≥1 of the 106 pathway maps. 3 of the 109 QC pathways (gmx00601, gmx00514, gmx01310) have zero mapped background compounds and are not tested.',
        'Hypergeometric over-representation with BH FDR across all 106 tested pathways. With only 85 mapped unique compounds, statistical power is low: 1 pathway reaches FDR < 0.05 (Phenylpropanoid biosynthesis, FDR 0.0053); Isoquinoline alkaloid biosynthesis is next at FDR 0.0505 (not significant). Enrichment is exploratory and descriptive, not causal.',
        'ClassyFire was not run in the legacy pipeline. `classes` are KEGG pathway functional categories, not chemical taxonomy; class counts are distinct mapped KEGG IDs per category and may overlap (sum can exceed 85).',
        'Annotations are putative legacy library candidates — no authentic standards, no annotation-level FDR, no independent validation. Pathway membership is inherited from those putative annotations.',
        'Only 4 of 29 negative-mode runs are in this legacy export (no ISNEG, single QC): ORA reflects that 4-run evidence slice, not the full C18 study.',
        'Sankey shows the top 8 pathways by FDR (only 1 significant) because just one pathway passes FDR < 0.05; it is a ranked overview, not a claim that 8 pathways are significant.',
    ],
}

# ===========================================================================
# Emit browser-safe ESM (pure literals)
# ===========================================================================
HEADER = """// ===========================================================================
// IsoMetAtlas · REAL legacy evidence export — frontend data module (v1)
// ===========================================================================
// AUTO-GENERATED by web/src/data/build-real-data.py — do not edit by hand;
// re-run the builder (python3 web/src/data/build-real-data.py) to regenerate.
// Every number comes from the real legacy IsoMetAtlas evidence export
// (IsoMetAtlas_handoff_20261119_1852) unless a derivation is documented beside
// the field or in the section comments. No synthetic values.
//
// Real sources (read-only):
//   · 04_Dashboard/data/sample-ingest/{summary,manifest,network,pairs,annotations,mirror}.json
//   · 01_Demo/NEG/Result/Peak_table.csv (34,551 feature rows)
//   · 01_Demo/NEG/{Blank/BK_05, QC/QC_01, Mock/soybean-C12-leaf-1, Label/soybean-C13-leaf-1}.mzML
//   · 03_Analysis_Artifacts/runs/tuning-pilot-001/metrics.csv + tuning-pilot-001-review/{summary,comparison}.csv
//   · 03_Analysis_Artifacts/libraries/MetMiner-KEGG-gmx-001/kegg_gmx_{clean_compounds,pathway_compound_map,pathway_qc}.tsv
//
// SCOPE — honest limits, also exposed on the data objects:
//   · 4-run negative-mode reference subset of the full-C18 29-run study:
//     BK_05, QC_01, soybean-C12-leaf-1, soybean-C13-leaf-1. No ISNEG; single QC.
//   · Full-C18 manifest: 29 runs = 7 QC · 3 blank · 1 IS · 9 C12 · 9 C13.
//   · Annotations are putative legacy library candidates — no standards, no
//     FDR, no independent validation.
//   · ClassyFire was NOT run; pathway `classes` are KEGG functional categories.
//   · `network.metrics.singletons` (8,636) excludes 112 candidate_not_in_network
//     nodes; nodes 13,903 = 5,155 clustered + 8,636 singletons + 112 candidates.
//     summary.json network_nodes = 13,791 omits the 112 (see reconciliation).
//   · `annotation.scatter` includes all 2,561 candidates; 1,501 `Unannotated`
//     (+ 538 `MS1 C-conflict`) rows carry null score/ppmError.
//   · Derived here (not legacy): Peak_table stats, 44×36 density histogram,
//     correlation matrix, blank/QC ratios, KEGG-gmx ORA/enrichment/sankey.
//
// Browser-safe ESM: no imports, no Node APIs, no runtime randomness — pure
// literal data, deterministic. `realData.project === realProject`.
// ===========================================================================
"""


def pj(value, level=0):
    """Pretty JSON (valid JS literal) with indentation shifted to `level`."""
    text = json.dumps(value, ensure_ascii=False, indent=2)
    if level:
        text = text.replace('\n', '\n' + ' ' * level)
    return text


def obj(pairs_list, level=0):
    """Render an ordered JS object from (key, rendered_value) pairs."""
    inner = ' ' * (level + 2)
    out = '{\n'
    for key, rendered in pairs_list:
        out += f'{inner}{key}: {rendered},\n'
    out += ' ' * level + '}'
    return out


def compact_array(items, level=0):
    """One compact JSON literal per line inside an array."""
    inner = ' ' * (level + 2)
    body = ',\n'.join(inner + json.dumps(item, ensure_ascii=False, separators=(',', ':')) for item in items)
    return '[\n' + body + '\n' + ' ' * level + ']'


lines = [HEADER]

lines.append('export const realProject = ' + pj(project, 0) + '\n')

# samples
lines.append('// ---------------------------------------------------------------------------')
lines.append('// samples — 4 real mzML runs; scan counts and sizes parsed from the mzML files')
lines.append('// ---------------------------------------------------------------------------')
lines.append('const samples = ' + pj(samples, 0) + '\n')

# validation
lines.append('// ---------------------------------------------------------------------------')
lines.append('// validation — computed from the 4 mzML files, Peak_table.csv and export counts')
lines.append('// ---------------------------------------------------------------------------')
lines.append('const validation = ' + pj(validation := {
    'status': 'passed',
    'score': 88,
    'scoreRule': '100 − 6 per warning, capped 0–100 (derived; 6 pass + 2 warn → 88)',
    'summary': {'passed': 6, 'warnings': 2, 'failed': 0},
    'checks': [
        {
            'id': 'mzml-inventory',
            'title': 'mzML inventory',
            'detail': f'All 4 mzML files recorded in summary.json exist at their recorded NEG/... paths under 01_Demo/: {total_bytes:,} bytes ({total_mib:.2f} MB) on disk.',
            'status': 'pass',
            'value': '4 / 4',
            'meta': f'{total_mib:.2f} MB on disk',
        },
        {
            'id': 'mzml-parse',
            'title': 'mzML readability & scan depth',
            'detail': f'All 4 files parsed as indexed mzML 1.1.2; every spectrum is negative-mode and centroided. MS1 scans {ms1_min:,}–{ms1_max:,} per run and MS2 scans {ms2_min:,}–{ms2_max:,} per run ({total_spectra:,} spectra total).',
            'status': 'pass',
            'value': '4 / 4',
            'meta': f'MS1 {ms1_min:,}–{ms1_max:,} · MS2 {ms2_min:,}–{ms2_max:,}',
        },
        {
            'id': 'role-mapping',
            'title': 'Sample role mapping',
            'detail': 'All 4 sample IDs and roles come from summary.json: BK_05 = blank, QC_01 = qc, soybean-C12-leaf-1 = mock (¹²C), soybean-C13-leaf-1 = label (¹³C). Injection order follows the legacy sample keys S1–S4.',
            'status': 'pass',
            'value': '4 / 4',
            'meta': 'S1 BK_05 · S2 QC_01 · S3 C12 · S4 C13',
        },
        {
            'id': 'full-manifest-scope',
            'title': 'Full-manifest scope',
            'detail': 'This legacy evidence export is a 4-run negative-mode subset of the 29-run full-C18 manifest: 1 of 7 QC, 1 of 3 blanks, 1 of 9 C12 and 1 of 9 C13 runs. ISNEG and the other 25 runs are absent from this export.',
            'status': 'warn',
            'value': '4 / 29',
            'meta': '25 runs absent · no ISNEG',
        },
        {
            'id': 'replication-coverage',
            'title': 'Replication & internal-standard coverage',
            'detail': 'QC_01 is the only pooled QC injection and ISNEG is absent; each biological group has n = 1. Replicate CV, QC drift, outlier tests and QC-based FDR cannot be computed from this legacy subset.',
            'status': 'warn',
            'value': '1 QC · 0 IS',
            'meta': 'No replicate CV / drift',
        },
        {
            'id': 'polarity-consistency',
            'title': 'Polarity consistency',
            'detail': f'All {total_spectra:,} spectra in the 4 mzML files are negative-mode and centroided (cvParam "negative scan" / "centroid spectrum" on every spectrum); all recorded paths are under NEG/.',
            'status': 'pass',
            'value': 'Negative · 4 / 4',
            'meta': '0 mixed-polarity files',
        },
        {
            'id': 'feature-table-integrity',
            'title': 'Feature table integrity',
            'detail': f'Peak_table.csv contains {PEAK_FEATURES:,} feature rows × 4 per-run intensity columns (BK_05, soybean-C12-leaf-1, soybean-C13-leaf-1, QC_01); summed npeaks = {SUMMED_NPEAKS:,} and {completeness[3]["count"]} features are detected in all four runs. summary.json reports peaks = {LEGACY_SUMMARY_PEAKS:,}; the Δ{LEGACY_SUMMARY_PEAKS - SUMMED_NPEAKS} difference is left as reported and not reconciled by the export.',
            'status': 'pass',
            'value': f'{PEAK_FEATURES:,} rows',
            'meta': f'{SUMMED_NPEAKS:,} summed npeaks · 473 complete',
        },
        {
            'id': 'evidence-export-integrity',
            'title': 'Evidence export integrity',
            'detail': f'manifest.json counts reconcile with the export arrays: {len(nodes):,} network nodes, {len(edges):,} edges, {len(pairs):,} pair rows, {len(annotations):,} annotations, {len(mirror):,} mirror peaks, {PEAK_FEATURES:,} features. summary.json network_nodes = 13,791 omits the 112 candidate_not_in_network nodes present in network.json (13,903 − 112).',
            'status': 'pass',
            'value': f'{len(nodes):,} nodes · {len(edges):,} edges',
            'meta': 'manifest counts reconcile',
        },
    ],
    'advisories': [
        {
            'title': '4-run subset of the 29-run full-C18 manifest',
            'detail': 'Only BK_05, QC_01, soybean-C12-leaf-1 and soybean-C13-leaf-1 are in this legacy evidence export. ISNEG, 6 other QC runs, 2 other blanks and the remaining biological runs are absent; all counts and statistics describe this 4-run slice only.',
            'sample': 'All runs',
            'level': 'info',
        },
        {
            'title': 'Single QC injection — no reproducibility statistics',
            'detail': 'QC_01 is the only pooled QC (n = 1) and ISNEG is absent. Replicate CV, QC drift, outlier tests and QC-based FDR are not computable from this export.',
            'sample': 'QC_01',
            'level': 'warn',
        },
        {
            'title': 'No ISNEG internal standard in this export',
            'detail': 'The full 29-run manifest includes ISNEG, but the legacy 4-run evidence export does not. Internal-standard normalisation / IS-based checks are therefore unavailable.',
            'sample': 'ISNEG',
            'level': 'info',
        },
        {
            'title': 'Blank-positive features are widespread',
            'detail': f'{blank_detected:,} of {PEAK_FEATURES:,} features are detected in BK_05. Among the {blank_paired:,} features detected in both blank and QC the median Blank/QC ratio is {blank_median_ratio:.2f}; only {blank_low_count} ({blank_low_pct:.1f}%) fall below 0.05. No blank-carryover threshold was applied to this legacy table.',
            'sample': 'BK_05',
            'level': 'warn',
        },
    ],
}, 0) + '\n')

# peak
peak_render = obj([
    ('metrics', pj(peak_metrics, 2)),
    ('tuning', pj(tuning, 2)),
    ('decision', json.dumps(peak['decision'], ensure_ascii=False)),
    ('bySample', pj(peak_by_sample, 2)),
    ('density', obj([
        ('rtBins', pj(rt_bins, 4)),
        ('mzBins', pj(mz_bins, 4)),
        ('cells', json.dumps(density_cells, ensure_ascii=False, separators=(',', ':'))),
        ('rtRange', pj(density['rtRange'], 4)),
        ('mzRange', pj(density['mzRange'], 4)),
        ('rtBinCount', '44'),
        ('mzBinCount', '36'),
        ('rtBinWidthSec', '25.0'),
        ('mzBinWidth', json.dumps(density['mzBinWidth'])),
        ('populatedBins', str(len(density_cells))),
        ('totalFeatures', str(PEAK_FEATURES)),
        ('note', json.dumps(density['note'], ensure_ascii=False)),
    ], 4)),
    ('table', pj(peak_table, 2)),
    ('limitations', pj(peak['limitations'], 2)),
], 0)
lines.append('// ---------------------------------------------------------------------------')
lines.append('// peak — real Peak_table.csv + real tuning-pilot metrics + 44×36 density grid')
lines.append('// ---------------------------------------------------------------------------')
lines.append('const peak = ' + peak_render + '\n')

# qc
qc_render = obj([
    ('metrics', pj(qc_metrics, 2)),
    ('correlation', pj(qc['correlation'], 2)),
    ('completeness', pj(completeness, 2)),
    ('blankQc', pj(qc['blankQc'], 2)),
    ('table', pj(qc_table, 2)),
    ('limitations', pj(qc['limitations'], 2)),
], 0)
lines.append('// ---------------------------------------------------------------------------')
lines.append('// qc — real 4-run correlation matrix, detection completeness, blank/QC ratio')
lines.append('// ---------------------------------------------------------------------------')
lines.append('const qc = ' + qc_render + '\n')

# pairing
pairing_render = obj([
    ('metrics', pj(pair_metrics, 2)),
    ('selected', pj(pairing_selected, 2)),
    ('scatter', compact_array(pairing_scatter, 2)),
    ('layers', pj(pairing_layers, 2)),
    ('candidateStatus', pj(pairing_candidate_status, 2)),
    ('table', pj(pairing_table, 2)),
    ('tableNote', json.dumps(pairing['tableNote'], ensure_ascii=False)),
    ('limitations', pj(pairing['limitations'], 2)),
], 0)
lines.append('// ---------------------------------------------------------------------------')
lines.append('// pairing — 7,404 real pair rows: 2,561 uniform candidates + 4,843 network hypotheses')
lines.append('// ---------------------------------------------------------------------------')
lines.append('const pairing = ' + pairing_render + '\n')

# network
network_render = obj([
    ('metrics', pj(network_metrics, 2)),
    ('selected', pj(network_selected, 2)),
    ('sizeDist', pj(network_size_dist, 2)),
    ('evidence', pj(evidence, 2)),
    ('statusMix', pj(status_mix, 2)),
    ('atlas', compact_array(atlas, 2)),
    ('atlasSampled', 'false'),
    ('atlasTotal', str(len(atlas))),
    ('table', pj(network_table, 2)),
    ('limitations', pj(network['limitations'], 2)),
], 0)
lines.append('// ---------------------------------------------------------------------------')
lines.append('// network — real 13,903-node / 4,561-edge export; focus CL0007 (8 nodes, 11 edges)')
lines.append('// ---------------------------------------------------------------------------')
lines.append('const network = ' + network_render + '\n')

# annotation
annotation_render = obj([
    ('metrics', pj(annotation['metrics'], 2)),
    ('selected', pj(annotation_selected, 2)),
    ('scatter', compact_array(annotation_scatter, 2)),
    ('sources', pj(annotation_sources, 2)),
    ('table', pj(annotation_table, 2)),
    ('mzErrorUnit', json.dumps('ppm')),
    ('tableNote', json.dumps(annotation['tableNote'], ensure_ascii=False)),
    ('scatterNote', json.dumps(annotation['scatterNote'], ensure_ascii=False)),
    ('limitations', pj(annotation['limitations'], 2)),
], 0)
lines.append('// ---------------------------------------------------------------------------')
lines.append('// annotation — real legacy candidate annotations; focus daidzin CP26086 / P01092')
lines.append('// ---------------------------------------------------------------------------')
lines.append('const annotation = ' + annotation_render + '\n')

# pathway
pathway_render = obj([
    ('metrics', pj(pathway['metrics'], 2)),
    ('backgroundSize', str(BACKGROUND)),
    ('pathwayCount', str(m_tests)),
    ('method', json.dumps(pathway['method'], ensure_ascii=False)),
    ('enrichment', pj(enrichment_sorted, 2)),
    ('classes', pj(pathway_classes, 2)),
    ('sankey', pj(pathway['sankey'], 2)),
    ('table', pj(pathway['table'], 2)),
    ('classNote', json.dumps(pathway['classNote'], ensure_ascii=False)),
    ('limitations', pj(pathway['limitations'], 2)),
], 0)
lines.append('// ---------------------------------------------------------------------------')
lines.append('// pathway — derived KEGG-gmx hypergeometric ORA + BH FDR (1,308-compound background)')
lines.append('// ---------------------------------------------------------------------------')
lines.append('const pathway = ' + pathway_render + '\n')

lines.append("""// ---------------------------------------------------------------------------
// Exports
// ---------------------------------------------------------------------------
export const realData = {
  project: realProject,
  samples,
  validation,
  peak,
  qc,
  pairing,
  network,
  annotation,
  pathway,
}
""")

with open(OUT, 'w', encoding='utf-8', newline='\n') as fh:
    fh.write('\n'.join(lines))

# ===========================================================================
# Builder self-report
# ===========================================================================
print('wrote', OUT)
print('  bytes:', os.path.getsize(OUT))
print('  samples:', [(s['id'], s['injection'], s['ms1Scans'], s['ms2Scans'], s['sizeMB']) for s in samples])
print('  validation:', validation['summary'], 'score', validation['score'])
print('  peak: features', PEAK_FEATURES, 'sum npeaks', SUMMED_NPEAKS, 'rows', len(peak_rows), 'cells', len(density_cells))
print('  qc: median pairwise', median_pairwise, 'C12-QC', c12_qc, 'C13-QC', c13_qc, 'blank/QC median', blank_median_ratio, 'paired', blank_paired)
print('  pairing: candidates', len(candidates), 'layers', [l['count'] for l in pairing_layers], 'status', [(r['status'], r['count']) for r in pairing_candidate_status])
print('  network: nodes', len(nodes), 'edges', len(edges), 'clusters', len(clusters), 'CL0007 nodes', len(cluster_nodes), 'intra', len(intra_edges), 'incident', len(incident_edges))
print('  annotation: accepted', len(accepted), 'sources', [(r['source'], r['total']) for r in annotation_sources], 'medianScore', median_score)
print('  pathway: tested', m_tests, 'sig', sig_count, 'mappedRows', mapped_rows_n, 'mappedIds', N_MAPPED, 'top', enrichment_sorted[0]['pathway'], enrichment_sorted[0]['fdr'])
print('  pathway classes:', [(c['name'], c['count']) for c in pathway_classes])
print('  sankey:', [(l['source'], '->', l['target'], l['value']) for l in sankey_links])
