// ===========================================================================
// IsoMetAtlas · v1 workbench demo fixtures
// ===========================================================================
// ILLUSTRATIVE / SYNTHETIC DATA — NOT A COMPUTED RESULT.
//
// This module is a deterministic, hand-curated demonstration bundle for the
// UI-first v1 workbench. Its shape is anchored to the real full-C18 negative
// mode soybean dataset (29 mzML: 3 Blank, 1 IS, 7 QC, 9 C12, 9 C13; ~31k
// consensus features), but every number below is a fixture chosen to make the
// workflow legible. Peak picking, QC, pairing, network, annotation and
// pathway values are NOT outputs of the IsoMetAtlas engine. Annotation and
// pathway assignments are entirely synthetic. Do not cite them as evidence.
//
// Constraints honoured here:
//   · browser-safe ESM — no imports, no Node APIs, no network, no runtime
//     randomness; every value is fixed at module load;
//   · deterministic — every "jitter" comes from a fixed-seed PRNG stream, so
//     the same values are produced on every import and in every browser;
//   · ready to consume — all arrays/objects are materialised, not generators.
//
// Contract notes (see team task task-1):
//   · validation has 9 checks = 7 pass + 2 warn, matching summary 7 / 2 / 0
//     (the 8 named checks plus "Acquisition window").
//   · qc.criteria has 6 entries: the 5 passing criteria plus the 1 warn for
//     the flagged outlier sample.
//   · peak.yieldByGroup[].samples is the sample COUNT; sampleIds is extra.
//   · network.graph is a 6-component, 48-node illustrative subnetwork; the
//     metric largestComponent (14) is the largest component overall and is
//     listed in network.table as C-002 (not drawn in the 6-component graph).
// ===========================================================================

/* ------------------------------------------------------------------------- */
/* Deterministic RNG + small numeric helpers                                  */
/* ------------------------------------------------------------------------- */

function hashString(text) {
  let hash = 2166136261
  for (let i = 0; i < text.length; i += 1) {
    hash ^= text.charCodeAt(i)
    hash = Math.imul(hash, 16777619)
  }
  return hash >>> 0
}

// mulberry32: tiny, fast, fully deterministic 32-bit PRNG.
function mulberry32(seed) {
  let state = seed >>> 0
  return function next() {
    state = (state + 0x6d2b79f5) >>> 0
    let t = state
    t = Math.imul(t ^ (t >>> 15), t | 1)
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61)
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

// One independent stream per section/sample so that editing one block never
// shifts the jitter somewhere else. Seeds derive from a fixed label string.
const rngFor = (label) => mulberry32(hashString(`isometatlas-demo-v1:${label}`))

const round = (value, digits = 2) => {
  const factor = 10 ** digits
  return Math.round(value * factor) / factor
}
const clamp = (value, min, max) => Math.min(max, Math.max(min, value))
const rfloat = (rng, min, max) => min + rng() * (max - min)
const rint = (rng, min, max) => Math.floor(min + rng() * (max - min + 1))
const pad = (value, width) => String(value).padStart(width, '0')
const sum = (values) => values.reduce((total, value) => total + value, 0)
const fmtInt = (value) => String(value).replace(/\B(?=(\d{3})+(?!\d))/g, ',')

// ¹³C − ¹²C mass difference used for every heavy partner in the fixtures.
const C13_SHIFT = 1.003355
const heavyMzFor = (lightMz, carbons) => round(lightMz + carbons * C13_SHIFT, 4)

/* ------------------------------------------------------------------------- */
/* Project                                                                    */
/* ------------------------------------------------------------------------- */

const project = {
  id: 'soybean-c13',
  name: 'Soybean ¹³C labeling',
  code: 'SOY-C13-072',
  path: '/Users/shawn/IsoMetAtlas/projects/soybean-c13-2026',
  species: 'Glycine max',
  tissue: 'Leaf · stem · root',
  description:
    'Paired ¹²C / ¹³C labeling study of soybean seedlings — C18 reversed-phase DDA, negative mode.',
  polarity: 'negative',
  method: 'C18 · DDA · Orbitrap',
  operator: 'Plant Metabolomics Lab',
  createdAt: '2026-12-16',
  lastRun: '2026-12-18T08:38:00+08:00',
  dataMode: 'demo',
}

/* ------------------------------------------------------------------------- */
/* Samples (29) — one row per mzML file, ordered by injection                 */
/* ------------------------------------------------------------------------- */

// [id, group, role, tissue, replicate, injection]
const SAMPLE_PLAN = [
  ['BK_01', 'Blank', 'blank', '—', null, 1],
  ['BK_02', 'Blank', 'blank', '—', null, 2],
  ['BK_03', 'Blank', 'blank', '—', null, 3],
  ['ISNEG', 'IS', 'internal_standard', '—', null, 4],
  ['QC_01', 'QC', 'qc', 'pool', null, 5],
  ['C12-leaf-1', 'C12', 'light', 'leaf', 1, 6],
  ['C13-leaf-1', 'C13', 'heavy', 'leaf', 1, 7],
  ['C12-leaf-2', 'C12', 'light', 'leaf', 2, 8],
  ['C13-leaf-2', 'C13', 'heavy', 'leaf', 2, 9],
  ['QC_02', 'QC', 'qc', 'pool', null, 10],
  ['C12-leaf-3', 'C12', 'light', 'leaf', 3, 11],
  ['C13-leaf-3', 'C13', 'heavy', 'leaf', 3, 12],
  ['C12-root-1', 'C12', 'light', 'root', 1, 13],
  ['C13-root-1', 'C13', 'heavy', 'root', 1, 14],
  ['QC_03', 'QC', 'qc', 'pool', null, 15],
  ['C12-root-2', 'C12', 'light', 'root', 2, 16],
  ['C13-root-2', 'C13', 'heavy', 'root', 2, 17],
  ['C12-root-3', 'C12', 'light', 'root', 3, 18],
  ['C13-root-3', 'C13', 'heavy', 'root', 3, 19],
  ['QC_04', 'QC', 'qc', 'pool', null, 20],
  ['C12-stem-1', 'C12', 'light', 'stem', 1, 21],
  ['C13-stem-1', 'C13', 'heavy', 'stem', 1, 22],
  ['C12-stem-2', 'C12', 'light', 'stem', 2, 23],
  ['C13-stem-2', 'C13', 'heavy', 'stem', 2, 24],
  ['QC_05', 'QC', 'qc', 'pool', null, 25],
  ['C12-stem-3', 'C12', 'light', 'stem', 3, 26],
  ['C13-stem-3', 'C13', 'heavy', 'stem', 3, 27],
  ['QC_06', 'QC', 'qc', 'pool', null, 28],
  ['QC_07', 'QC', 'qc', 'pool', null, 29],
]

const sampleRng = rngFor('samples-inventory')
const samples = SAMPLE_PLAN.map(([id, group, role, tissue, replicate, injection]) => {
  const advisory = id === 'ISNEG'
  return {
    id,
    fileName: `${id}.mzML`,
    path: `mzml/neg/${id}.mzML`,
    group,
    role,
    tissue,
    replicate,
    polarity: 'negative',
    injection,
    sizeMB: round(rfloat(sampleRng, 145, 166), 1),
    ms1Scans: rint(sampleRng, 7800, 9600),
    ms2Scans: rint(sampleRng, 3000, 4300),
    status: advisory ? 'advisory' : 'valid',
    note: advisory
      ? 'Two MS2 scans lack a precursor charge state; treated as z = 1 for isotope matching.'
      : '',
  }
})

const sampleById = Object.fromEntries(samples.map((sample) => [sample.id, sample]))

// Feature counts per sample feed BOTH peak.yieldByGroup and qc.table, so the
// two views always agree. Values are illustrative, not measured.
const SAMPLE_FEATURES = {
  BK_01: 1905,
  BK_02: 1760,
  BK_03: 1852,
  ISNEG: 24680,
  QC_01: 26120,
  'C12-leaf-1': 27140,
  'C13-leaf-1': 28240,
  'C12-leaf-2': 27480,
  'C13-leaf-2': 28680,
  'QC_02': 25840,
  'C12-leaf-3': 26960,
  'C13-leaf-3': 28060,
  'C12-root-1': 28320,
  'C13-root-1': 29420,
  'QC_03': 26490,
  'C12-root-2': 27960,
  'C13-root-2': 30180,
  'C12-root-3': 28140,
  'C13-root-3': 29740,
  'QC_04': 25960,
  'C12-stem-1': 28840,
  'C13-stem-1': 30380,
  'C12-stem-2': 29120,
  'C13-stem-2': 29960,
  'QC_05': 26280,
  'C12-stem-3': 28660,
  'C13-stem-3': 27840,
  'QC_06': 25720,
  'QC_07': 26310,
}

/* ------------------------------------------------------------------------- */
/* Validation — 9 checks: 7 pass + 2 warn → summary {passed:7,warnings:2}     */
/* ------------------------------------------------------------------------- */

const ms1Min = Math.min(...samples.map((sample) => sample.ms1Scans))
const ms1Max = Math.max(...samples.map((sample) => sample.ms1Scans))
const ms2Total = sum(samples.map((sample) => sample.ms2Scans))

const validation = {
  status: 'passed',
  score: 94,
  summary: { passed: 7, warnings: 2, failed: 0 },
  checks: [
    {
      id: 'file-inventory',
      title: 'File inventory',
      detail:
        '29 of 29 expected mzML files are present under mzml/neg/ with unique sample IDs; no missing or unexpected files.',
      status: 'pass',
      value: '29 / 29',
      meta: '3 Blank · 1 IS · 7 QC · 9 C12 · 9 C13',
    },
    {
      id: 'format-centroid',
      title: 'Format & centroiding',
      detail:
        'All 29 files parse as mzML 1.1.0 with centroided spectra and 32-bit float arrays; no profile-mode spectra detected.',
      status: 'pass',
      value: '29 / 29',
      meta: 'mzML 1.1.0 · centroid',
    },
    {
      id: 'spectrum-metadata',
      title: 'Spectrum metadata',
      detail:
        'MS1 scan counts, RT units and MS2 precursor m/z resolve for every run. Two MS2 scans in ISNEG carry no precursor charge and are treated as z = 1.',
      status: 'warn',
      value: `${fmtInt(ms2Total - 2)} / ${fmtInt(ms2Total)} MS2`,
      meta: '2 scans missing precursor charge',
    },
    {
      id: 'polarity-consistency',
      title: 'Polarity consistency',
      detail:
        'All 29 files are negative-mode acquisitions; the sample sheet declares polarity = negative for every row.',
      status: 'pass',
      value: 'Negative · 29 / 29',
      meta: '0 mixed-polarity files',
    },
    {
      id: 'sample-sheet-mapping',
      title: 'Sample sheet mapping',
      detail:
        'Every sample ID maps to exactly one mzML file and one group / role; no duplicate, orphan or missing rows.',
      status: 'pass',
      value: '29 / 29',
      meta: 'sample_info.csv · 0 unmatched',
    },
    {
      id: 'role-coverage',
      title: 'Role coverage',
      detail:
        'All five roles are present and balanced: 3 Blank, 1 IS, 7 QC, 9 C12 and 9 C13. Each tissue has three C12/C13 replicate pairs.',
      status: 'pass',
      value: '5 / 5 roles',
      meta: '3 · 1 · 7 · 9 · 9',
    },
    {
      id: 'injection-design',
      title: 'Injection design',
      detail:
        'Blanks lead the run (1–3); QC injections bracket each block at 5, 10, 15, 20, 25, 28 and 29; C12/C13 tissue pairs are adjacent.',
      status: 'pass',
      value: 'QC at 5, 10, 15, 20, 25, 28, 29',
      meta: 'Paired block design',
    },
    {
      id: 'file-naming-manifest',
      title: 'File naming & manifest',
      detail:
        'All 29 filenames follow {sampleId}.mzML and resolve under mzml/neg/. Content checksums are demo placeholders and were not verified.',
      status: 'warn',
      value: '29 / 29',
      meta: 'Demo · checksums not verified',
    },
    {
      id: 'acquisition-window',
      title: 'Acquisition window',
      detail:
        'All 29 runs contain a complete MS1 scan series over the C18 gradient; no truncated acquisitions or RT unit mismatches were found.',
      status: 'pass',
      value: '29 / 29',
      meta: `MS1 ${fmtInt(ms1Min)}–${fmtInt(ms1Max)} scans · complete`,
    },
  ],
  advisories: [
    {
      title: 'ISNEG: two MS2 scans lack precursor charge',
      detail:
        'Two MS2 spectra in ISNEG have no precursor charge state. They are carried as z = 1 for isotope matching and excluded from charge-sensitive scoring.',
      sample: 'ISNEG',
      level: 'warn',
    },
    {
      title: 'Demo manifest: checksums are placeholders',
      detail:
        'File hashes in this walkthrough are not real digests and were not verified. The manifest check covers naming, relative paths and completeness only.',
      sample: 'All samples',
      level: 'info',
    },
  ],
}

/* ------------------------------------------------------------------------- */
/* Peak picking — 24 tuning candidates + sensitivity sweep                    */
/* ------------------------------------------------------------------------- */

// The tuned winner cfg-017 and the default baseline cfg-011 anchor the
// aggregate metrics: features 31482, qcMedianCv 11.8, runtime 6.7 min;
// deltas vs baseline: 11.8 − 14.2 = −2.4 CV, 31482 − 30302 = +1180 features.
//
// [id, noise, ppm, fwhm, snr, runtimeMin, features, qcCv, blankRatio, score]
const LANDSCAPE_ROWS = [
  ['cfg-001', 150, 20, 5, 3.5, 9.1, 38120, 24.6, 0.214, 45.2],
  ['cfg-002', 150, 10, 5, 3.5, 9.4, 35120, 16.1, 0.142, 68.3],
  ['cfg-003', 200, 15, 8, 5, 7.6, 33840, 17.9, 0.102, 61.6],
  ['cfg-004', 250, 20, 3, 2.5, 10.3, 38410, 21.8, 0.193, 54.8],
  ['cfg-005', 300, 15, 5, 3.5, 8.2, 34020, 16.8, 0.108, 66.9],
  ['cfg-006', 300, 10, 8, 5, 7.3, 29120, 13.9, 0.074, 82.7],
  ['cfg-007', 300, 5, 3, 2.5, 9.6, 36740, 23.1, 0.171, 47.9],
  ['cfg-008', 350, 15, 10, 5, 6.5, 27440, 13.2, 0.061, 82.4],
  ['cfg-009', 400, 20, 5, 5, 7.7, 31240, 14.9, 0.078, 78.6],
  ['cfg-010', 400, 10, 3, 3.5, 8.9, 34280, 16.4, 0.094, 68.6],
  ['cfg-011', 450, 15, 8, 3.5, 7.1, 30302, 14.2, 0.070, 82.0],
  ['cfg-012', 450, 5, 5, 2.5, 8.7, 34960, 19.8, 0.149, 57.4],
  ['cfg-013', 500, 20, 8, 5, 6.9, 28760, 12.4, 0.062, 86.9],
  ['cfg-014', 500, 15, 5, 3.5, 7.4, 30980, 12.9, 0.054, 87.2],
  ['cfg-015', 500, 10, 10, 5, 6.3, 28640, 12.1, 0.049, 88.9],
  ['cfg-016', 500, 5, 5, 3.5, 7.9, 31040, 13.6, 0.073, 81.6],
  ['cfg-017', 500, 10, 5, 3.5, 6.7, 31482, 11.8, 0.052, 96.4],
  ['cfg-018', 600, 20, 3, 5, 8.3, 30940, 14.8, 0.064, 78.5],
  ['cfg-019', 700, 10, 8, 3.5, 6.4, 27480, 11.2, 0.043, 88.7],
  ['cfg-020', 800, 15, 5, 5, 6.8, 25960, 12.5, 0.041, 85.8],
  ['cfg-021', 900, 20, 3, 3.5, 8.5, 28640, 14.2, 0.052, 79.2],
  ['cfg-022', 1000, 10, 8, 5, 6.1, 24180, 12.7, 0.038, 84.4],
  ['cfg-023', 1100, 15, 10, 5, 5.7, 22340, 13.1, 0.034, 82.0],
  ['cfg-024', 1200, 20, 10, 10, 5.2, 18460, 14.0, 0.029, 74.3],
]

const landscapeLabel = (id, noise, ppm) => {
  if (id === 'cfg-017') return 'Tuned · N500 · 10 ppm'
  if (id === 'cfg-011') return 'Default · N450 · 15 ppm'
  return `N${noise} · ${ppm} ppm`
}

const landscapeBase = LANDSCAPE_ROWS.map(([id, noise, ppm, fwhm, snr, runtimeMin, features, qcCv, blankRatio, score]) => ({
  id,
  label: landscapeLabel(id, noise, ppm),
  noise,
  ppm,
  fwhm,
  snr,
  runtimeMin,
  score,
  features,
  qcCv,
  blankRatio,
}))

// Pareto frontier on the two objectives that drive the choice: yield
// (features, higher is better) and QC reproducibility (qcCv, lower is better).
const isDominated = (row, other) =>
  other.features >= row.features &&
  other.qcCv <= row.qcCv &&
  (other.features > row.features || other.qcCv < row.qcCv)

const peakLandscape = landscapeBase.map((row) => ({
  ...row,
  pareto: !landscapeBase.some((other) => other.id !== row.id && isDominated(row, other)),
  recommended: row.id === 'cfg-017',
}))

const SENSITIVITY_ROWS = [
  // [noise, score, features, qcCv, blankRatio] — noise swept 100 → 1200 at
  // ppm 10, FWHM 5, SNR 3.5; the noise 500 point is the cfg-017 winner.
  [100, 36.2, 44600, 27.8, 0.268],
  [200, 52.8, 41200, 23.4, 0.211],
  [300, 67.4, 37800, 19.1, 0.164],
  [400, 83.6, 34500, 15.2, 0.118],
  [500, 96.4, 31482, 11.8, 0.052],
  [600, 93.8, 28940, 10.9, 0.041],
  [700, 92.1, 26480, 10.6, 0.034],
  [800, 89.2, 24180, 10.8, 0.029],
  [900, 85.7, 22160, 11.2, 0.025],
  [1000, 80.3, 20180, 12.0, 0.022],
  [1100, 71.6, 18240, 13.4, 0.019],
  [1200, 62.9, 16520, 15.1, 0.016],
]

const peakSensitivity = SENSITIVITY_ROWS.map(([noise, score, features, qcCv, blankRatio]) => ({
  noise,
  score,
  features,
  qcCv,
  blankRatio,
}))

const YIELD_GROUPS = ['Blank', 'IS', 'QC', 'C12', 'C13']
const yieldByGroup = YIELD_GROUPS.map((group) => {
  const ids = samples.filter((sample) => sample.group === group).map((sample) => sample.id)
  const counts = ids.map((id) => SAMPLE_FEATURES[id])
  return {
    group,
    meanFeatures: round(sum(counts) / counts.length, 1),
    minFeatures: Math.min(...counts),
    maxFeatures: Math.max(...counts),
    samples: counts.length,
    sampleIds: ids,
  }
})

// [featureId, mz, rt, adduct, intensity, sampleCount, qcCv, snr, quality]
const PEAK_TABLE_ROWS = [
  ['F-10284', 341.1089, 214.62, '[M−H]⁻', 3860000, 27, 7.4, 186.4, 'High'],
  ['F-11477', 353.1492, 214.71, '[M−H]⁻', 2910000, 26, 8.1, 154.2, 'High'],
  ['F-08912', 503.1612, 148.31, '[M−H]⁻', 2100000, 26, 9.1, 132.6, 'High'],
  ['F-07451', 301.0354, 288.46, '[M−H]⁻', 1880000, 27, 8.3, 141.8, 'High'],
  ['F-10831', 179.0561, 214.42, '[M−H]⁻', 1740000, 27, 8.8, 112.7, 'High'],
  ['F-07936', 269.0455, 268.24, '[M−H]⁻', 1540000, 26, 9.0, 123.4, 'High'],
  ['F-06714', 279.2330, 388.62, '[M−H]⁻', 1280000, 28, 11.6, 72.9, 'High'],
  ['F-12031', 377.0856, 214.58, '[M+Cl]⁻', 1240000, 25, 9.6, 88.5, 'High'],
  ['F-12044', 387.1144, 214.74, '[M+FA−H]⁻', 986000, 24, 10.2, 71.8, 'High'],
  ['F-10832', 161.0455, 214.47, '[M−H]⁻', 982000, 26, 9.4, 79.4, 'High'],
  ['F-08325', 253.0506, 251.18, '[M−H]⁻', 962000, 25, 10.1, 84.7, 'High'],
  ['F-06087', 463.0882, 236.84, '[M−H]⁻', 721000, 23, 11.2, 62.5, 'High'],
  ['F-12819', 683.2251, 215.05, '[2M−H]⁻', 512000, 22, 12.4, 44.6, 'Medium'],
  ['F-12836', 363.0914, 214.41, '[M+Na−2H]⁻', 468000, 23, 11.8, 40.2, 'Medium'],
  ['F-13217', 227.0772, 213.92, '[M−H]⁻', 312000, 24, 13.2, 36.5, 'Medium'],
  ['F-13205', 195.0510, 216.84, '[M−H]⁻', 246000, 25, 14.6, 31.8, 'Medium'],
]

const peakTable = PEAK_TABLE_ROWS.map(
  ([featureId, mz, rt, adduct, intensity, sampleCount, qcCv, snr, quality]) => ({
    featureId,
    mz,
    rt,
    charge: -1,
    adduct,
    intensity,
    sampleCount,
    qcCv,
    snr,
    quality,
  }),
)

const peak = {
  metrics: {
    features: 31482,
    qcMedianCv: 11.8,
    configsTested: 24,
    runtimeMinutes: 6.7,
    bestConfig: 'cfg-017',
    bestLabel: 'Tuned · N500 · 10 ppm',
    deltaCv: -2.4,
    deltaFeatures: 1180,
    baselineConfig: 'cfg-011',
  },
  landscape: peakLandscape,
  sensitivity: peakSensitivity,
  yieldByGroup,
  table: peakTable,
}

/* ------------------------------------------------------------------------- */
/* Data QC — PCA, QC correlation, CV distribution, drift, per-sample table    */
/* ------------------------------------------------------------------------- */

const QC_IDS = ['QC_01', 'QC_02', 'QC_03', 'QC_04', 'QC_05', 'QC_06', 'QC_07']

// Normalised QC response per injection (drift plot). RSD across these seven
// values is ~1.3% — the "QC drift" criterion. All points sit inside the band.
// Slight upward drift (0.986 → 1.014 across the run); mean 1.000, RSD 1.27%
// → rounds to the 1.3% drift gate. Largest deviation from 1.0 is 1.4%.
const QC_DRIFT_VALUE = {
  QC_01: 0.986,
  QC_02: 0.987,
  QC_03: 0.986,
  QC_04: 1.0,
  QC_05: 1.014,
  QC_06: 1.014,
  QC_07: 1.013,
}
const driftMean = sum(Object.values(QC_DRIFT_VALUE)) / QC_IDS.length
const driftPctFor = (id) => round((QC_DRIFT_VALUE[id] / driftMean - 1) * 100, 1)
const qcDriftRsd = round(
  Math.sqrt(sum(QC_IDS.map((id) => (QC_DRIFT_VALUE[id] - driftMean) ** 2)) / QC_IDS.length) /
    driftMean *
    100,
  1,
)

// Per-sample QC table inputs. medianCv is the per-sample median CV of features;
// qcCorrelation is the correlation of the sample profile to the QC consensus.
// QC rows omit ticDrift — it is derived from QC_DRIFT_VALUE above.
const SAMPLE_QC_STATS = {
  BK_01: { medianCv: 16.4, qcCorrelation: 0.874, ticDrift: -1.2, missingPct: 4.9 },
  BK_02: { medianCv: 17.1, qcCorrelation: 0.862, ticDrift: -0.8, missingPct: 5.4 },
  BK_03: { medianCv: 15.8, qcCorrelation: 0.889, ticDrift: -1.6, missingPct: 4.6 },
  ISNEG: { medianCv: 9.8, qcCorrelation: 0.941, ticDrift: 0.4, missingPct: 1.4 },
  QC_01: { medianCv: 11.2, qcCorrelation: 0.985, missingPct: 1.2 },
  'C12-leaf-1': { medianCv: 11.4, qcCorrelation: 0.974, ticDrift: -0.8, missingPct: 1.7 },
  'C13-leaf-1': { medianCv: 11.2, qcCorrelation: 0.979, ticDrift: -0.3, missingPct: 1.3 },
  'C12-leaf-2': { medianCv: 12.2, qcCorrelation: 0.981, ticDrift: 0.6, missingPct: 2.0 },
  'C13-leaf-2': { medianCv: 11.8, qcCorrelation: 0.984, ticDrift: 0.7, missingPct: 1.6 },
  QC_02: { medianCv: 12.1, qcCorrelation: 0.980, missingPct: 0.9 },
  'C12-leaf-3': { medianCv: 11.7, qcCorrelation: 0.969, ticDrift: -0.4, missingPct: 1.4 },
  'C13-leaf-3': { medianCv: 12.0, qcCorrelation: 0.976, ticDrift: 1.1, missingPct: 1.2 },
  'C12-root-1': { medianCv: 12.8, qcCorrelation: 0.966, ticDrift: 0.9, missingPct: 2.3 },
  'C13-root-1': { medianCv: 12.1, qcCorrelation: 0.968, ticDrift: 0.4, missingPct: 1.9 },
  QC_03: { medianCv: 11.8, qcCorrelation: 0.989, missingPct: 1.4 },
  'C12-root-2': { medianCv: 11.9, qcCorrelation: 0.972, ticDrift: 1.3, missingPct: 1.8 },
  'C13-root-2': { medianCv: 11.4, qcCorrelation: 0.974, ticDrift: 1.6, missingPct: 1.5 },
  'C12-root-3': { medianCv: 12.4, qcCorrelation: 0.963, ticDrift: 0.5, missingPct: 2.1 },
  'C13-root-3': { medianCv: 11.9, qcCorrelation: 0.971, ticDrift: 0.9, missingPct: 1.7 },
  QC_04: { medianCv: 10.9, qcCorrelation: 0.982, missingPct: 1.1 },
  'C12-stem-1': { medianCv: 13.1, qcCorrelation: 0.958, ticDrift: -1.1, missingPct: 2.5 },
  'C13-stem-1': { medianCv: 12.7, qcCorrelation: 0.967, ticDrift: 1.2, missingPct: 1.8 },
  'C12-stem-2': { medianCv: 12.6, qcCorrelation: 0.965, ticDrift: 0.8, missingPct: 2.2 },
  'C13-stem-2': { medianCv: 12.2, qcCorrelation: 0.962, ticDrift: 0.3, missingPct: 1.4 },
  QC_05: { medianCv: 12.4, qcCorrelation: 0.977, missingPct: 1.6 },
  'C12-stem-3': { medianCv: 13.4, qcCorrelation: 0.961, ticDrift: 0.2, missingPct: 2.4 },
  'C13-stem-3': { medianCv: 16.8, qcCorrelation: 0.842, ticDrift: -4.9, missingPct: 6.0, status: 'warn' },
  QC_06: { medianCv: 11.6, qcCorrelation: 0.986, missingPct: 0.8 },
  QC_07: { medianCv: 12.0, qcCorrelation: 0.981, missingPct: 1.3 },
}

const qcTable = samples.map((sample) => {
  const stat = SAMPLE_QC_STATS[sample.id]
  return {
    sample: sample.id,
    group: sample.group,
    injection: sample.injection,
    features: SAMPLE_FEATURES[sample.id],
    medianCv: stat.medianCv,
    qcCorrelation: stat.qcCorrelation,
    ticDrift: sample.group === 'QC' ? driftPctFor(sample.id) : stat.ticDrift,
    missingPct: stat.missingPct,
    status: stat.status || 'pass',
  }
})

// Seven-QC pairwise correlation matrix. Symmetric, diagonal 1; off-diagonal
// values span 0.958–0.996 and average 0.982 (the headline qcCorrelation).
const QC_CORRELATION = [
  [1.000, 0.993, 0.988, 0.981, 0.990, 0.969, 0.986],
  [0.993, 1.000, 0.992, 0.987, 0.978, 0.974, 0.991],
  [0.988, 0.992, 1.000, 0.994, 0.983, 0.970, 0.989],
  [0.981, 0.987, 0.994, 1.000, 0.976, 0.996, 0.981],
  [0.990, 0.978, 0.983, 0.976, 1.000, 0.958, 0.984],
  [0.969, 0.974, 0.970, 0.996, 0.958, 1.000, 0.964],
  [0.986, 0.991, 0.989, 0.981, 0.984, 0.964, 1.000],
]

// PCA score plot: fixed group centres + deterministic jitter. The labelled
// (C13) clusters are offset slightly from their light (C12) counterparts, and
// exactly one sample is flagged: C13-stem-3 at (4.8, −3.7).
const PCA_CENTERS = {
  Blank: [-4.5, -2.6],
  IS: [3.6, 5.1],
  QC: [-0.3, -0.2],
  'C12-leaf': [-2.22, 1.9],
  'C12-root': [1.6, -1.8],
  'C12-stem': [0.9, 0.7],
  'C13-leaf': [-1.86, 2.14],
  'C13-root': [1.98, -1.56],
  'C13-stem': [1.2, 0.92],
}
const pcaKey = (sample) =>
  sample.group === 'C12' || sample.group === 'C13' ? `${sample.group}-${sample.tissue}` : sample.group

const pcaRng = rngFor('qc-pca')
const pcaPoints = samples.map((sample) => {
  const base = {
    sample: sample.id,
    group: sample.group,
    tissue: sample.tissue,
    replicate: sample.replicate,
  }
  if (sample.id === 'C13-stem-3') {
    return { ...base, x: 4.8, y: -3.7, outlier: true }
  }
  const [cx, cy] = PCA_CENTERS[pcaKey(sample)]
  // Average of two uniforms ≈ bell-shaped jitter, bounded to ±0.36 / ±0.29.
  const jx = ((pcaRng() + pcaRng()) / 2 - 0.5) * 0.72
  const jy = ((pcaRng() + pcaRng()) / 2 - 0.5) * 0.58
  return { ...base, x: round(cx + jx, 2), y: round(cy + jy, 2), outlier: false }
})

const qc = {
  metrics: {
    qcCorrelation: 0.982,
    featuresPassingPct: 88.6,
    medianCv: 11.8,
    outlierCount: 1,
    blankCarryoverPct: 4.2,
    missingPct: 2.1,
    qcDriftPct: qcDriftRsd,
  },
  pca: {
    pc1Variance: 31.8,
    pc2Variance: 17.4,
    points: pcaPoints,
  },
  correlation: {
    samples: QC_IDS,
    values: QC_CORRELATION,
  },
  cvBins: [
    { bin: '0–5', qc: 8.2, bio: 5.1 },
    { bin: '5–10', qc: 31.4, bio: 14.8 },
    { bin: '10–15', qc: 34.6, bio: 21.6 },
    { bin: '15–20', qc: 16.8, bio: 19.2 },
    { bin: '20–30', qc: 7.4, bio: 20.4 },
    { bin: '30–50', qc: 1.5, bio: 13.7 },
    { bin: '>50', qc: 0.1, bio: 5.2 },
  ],
  drift: QC_IDS.map((id) => ({
    sample: id,
    injection: sampleById[id].injection,
    value: QC_DRIFT_VALUE[id],
    lower: 0.9,
    upper: 1.1,
  })),
  criteria: [
    { label: 'QC correlation', value: '0.982', target: '≥ 0.90', status: 'pass' },
    { label: 'Median QC CV', value: '11.8%', target: '≤ 20%', status: 'pass' },
    { label: 'Blank carryover', value: '4.2%', target: '≤ 10%', status: 'pass' },
    { label: 'QC drift (RSD)', value: '1.3%', target: '≤ 15%', status: 'pass' },
    { label: 'Features passing', value: '88.6%', target: '≥ 85%', status: 'pass' },
    { label: 'Outlier samples', value: '1 flagged', target: '0', status: 'warn' },
  ],
  table: qcTable,
}

/* ------------------------------------------------------------------------- */
/* Light / heavy pairing — selected sucrose pair, scatter, incorporation      */
/* ------------------------------------------------------------------------- */

// Sucrose EIC (F-10284 light → F-11477 heavy). 85 points from 206.0 to 222.8 s;
// two near-co-eluting Gaussian-ish peaks (light slightly taller) on a noisy
// baseline. Raw intensity units.
const eicRng = rngFor('pairing-eic')
const EIC_POINT_COUNT = 85
// 0.2 s sampling from 206.0 to 222.8 s, except indices 43/44 are nudged to the
// exact apex samples 214.62 s (light) and 214.71 s (heavy). This keeps the EIC
// apex ΔRT equal to selected.rtDelta = 0.09 s when a view reads argmax points.
const eicRt = Array.from({ length: EIC_POINT_COUNT }, (_, i) => {
  if (i === 43) return 214.62
  if (i === 44) return 214.71
  if (i === EIC_POINT_COUNT - 1) return 223
  return round(206 + i * 0.2, 1)
})
const eicLight = eicRt.map((rt) =>
  Math.round(
    3600000 * Math.exp(-0.5 * ((rt - 214.62) / 0.52) ** 2) +
      150000 * Math.exp(-0.5 * ((rt - 215.35) / 1.1) ** 2) +
      18000 +
      eicRng() * 9000,
  ),
)
const eicHeavy = eicRt.map((rt) =>
  Math.round(
    2920000 * Math.exp(-0.5 * ((rt - 214.71) / 0.5) ** 2) +
      110000 * Math.exp(-0.5 * ((rt - 215.4) / 1.05) ** 2) +
      16000 +
      eicRng() * 8000,
  ),
)

// Nine curated sucrose fragment pairs. Both intensity series are descending;
// their cosine similarity is 0.9417 ≈ 0.94 (matching selected.cosine).
// [lightMz, carbons, lightInt, heavyInt]
const SUCROSE_FRAGMENT_ROWS = [
  [179.0561, 6, 100, 100],
  [161.0455, 6, 78, 92],
  [143.035, 6, 62, 48],
  [131.035, 5, 48, 18],
  [119.035, 4, 36, 9],
  [101.0244, 4, 26, 5],
  [89.0244, 3, 17, 2],
  [71.0139, 3, 10, 1],
  [59.0139, 2, 5, 0],
]

const sucroseFragments = SUCROSE_FRAGMENT_ROWS.map(([lightMz, carbons, lightInt, heavyInt]) => ({
  lightMz,
  heavyMz: heavyMzFor(lightMz, carbons),
  lightInt,
  heavyInt,
  carbons,
  matched: true,
}))

// Curated sucrose [M−H]⁻ mirror: precursor + 9 sucrose fragments (one of the
// nine, 131.0350, is below detection → 8 of 9 matched) + one small unmatched
// peak at 155.0708. 11 peaks total, both series non-negative.
const SUCROSE_MIRROR = [
  // [mz, observed, reference, matched]
  [59.0139, 13, 12, true],
  [71.0139, 21, 19, true],
  [89.0244, 30, 28, true],
  [101.0244, 36, 34, true],
  [119.035, 43, 41, true],
  [131.035, 0, 16, false],
  [143.035, 62, 60, true],
  [155.0708, 8, 0, false],
  [161.0455, 78, 75, true],
  [179.0561, 100, 100, true],
  [341.1089, 15, 13, true],
]

// 20 ranked pairing candidates. Heavy m/z is derived from light m/z and n13C
// with the 1.003355 shift (so heavyMz === lightMz + n13C × 1.003355, rounded
// to 4 decimals). Light feature IDs for Sucrose/Raffinose reuse the network
// nodes; other rows use reserved F-14xxx IDs so they never collide.
//
// [pairId, name, formula, lightFeature, heavyFeature, lightMz, n13C, rtLight,
//  rtDelta, ppm, cosine, evidence]
const PAIR_ROWS = [
  ['P-0142', 'Sucrose', 'C12H22O11', 'F-10284', 'F-11477', 341.1089, 12, 214.62, 0.09, 0.8, 0.94, 'High confidence'],
  ['P-0087', 'Raffinose', 'C18H32O16', 'F-08912', 'F-09543', 503.1612, 12, 148.31, 0.22, 1.1, 0.93, 'High confidence'],
  ['P-0112', 'Glucose', 'C6H12O6', 'F-14012', 'F-14088', 179.0561, 6, 132.48, 0.18, -0.6, 0.92, 'High confidence'],
  ['P-0063', 'Fructose', 'C6H12O6', 'F-14031', 'F-14097', 179.0561, 6, 138.72, 0.31, 0.9, 0.91, 'High confidence'],
  ['P-0031', 'Citric acid', 'C6H8O7', 'F-14104', 'F-14160', 191.0197, 6, 118.44, 0.27, -0.4, 0.9, 'High confidence'],
  ['P-0021', 'Malic acid', 'C4H6O5', 'F-14122', 'F-14175', 133.0143, 4, 96.28, 0.36, 1.4, 0.89, 'High confidence'],
  ['P-0041', 'GABA', 'C4H9NO2', 'F-14138', 'F-14191', 102.0555, 4, 84.56, 0.41, -1.2, 0.88, 'High confidence'],
  ['P-0048', 'L-Glutamine', 'C5H10N2O3', 'F-14151', 'F-14203', 145.0619, 5, 88.15, 0.52, 1.6, 0.87, 'High confidence'],
  ['P-0072', 'L-Tryptophan', 'C11H12N2O2', 'F-14166', 'F-14218', 203.0826, 11, 186.42, 0.44, 0.5, 0.89, 'High confidence'],
  ['P-0129', 'Sinapic acid', 'C11H12O5', 'F-14182', 'F-14234', 223.0612, 11, 196.75, 0.63, -1.8, 0.86, 'High confidence'],
  ['P-0083', 'Ferulic acid', 'C10H10O4', 'F-14197', 'F-14249', 193.0506, 10, 178.64, 0.58, 1.3, 0.88, 'High confidence'],
  ['P-0102', 'p-Coumaric acid', 'C9H8O3', 'F-14212', 'F-14264', 163.0401, 9, 158.92, 0.72, -0.9, 0.86, 'High confidence'],
  ['P-0132', 'Caffeic acid', 'C9H8O4', 'F-14227', 'F-14279', 179.035, 9, 154.37, 0.84, 2.1, 0.87, 'High confidence'],
  ['P-0017', 'Adenosine', 'C10H13N5O4', 'F-14243', 'F-14295', 266.0895, 10, 241.86, 1.08, -2.2, 0.84, 'Medium confidence'],
  ['P-0015', 'Genistein', 'C15H10O5', 'F-14258', 'F-14310', 269.0455, 12, 268.24, 1.32, 2.6, 0.82, 'Medium confidence'],
  ['P-0036', 'Daidzein', 'C15H10O4', 'F-14273', 'F-14325', 253.0506, 12, 251.18, 1.47, -1.7, 0.8, 'Medium confidence'],
  ['P-0056', 'Kaempferol', 'C15H10O6', 'F-14288', 'F-14340', 285.0405, 12, 302.64, 1.64, 2.4, 0.83, 'Medium confidence'],
  ['P-0039', 'Quercetin', 'C15H10O7', 'F-14303', 'F-14355', 301.0354, 12, 288.46, 2.4, -3.1, 0.71, 'Weak evidence'],
  ['P-0058', 'Apigenin', 'C15H10O5', 'F-14319', 'F-14371', 269.0455, 12, 318.86, 2.87, 3.8, 0.63, 'Weak evidence'],
  ['P-0079', 'Naringenin', 'C15H12O5', 'F-14334', 'F-14386', 271.0612, 12, 331.42, 3.42, -4.2, 0.52, 'Weak evidence'],
]

const pairRowsByPairId = Object.fromEntries(PAIR_ROWS.map((row) => [row[0], row]))

const pairingTable = PAIR_ROWS.map(
  ([pairId, name, formula, lightFeature, heavyFeature, lightMz, n13C, rtLight, rtDelta, ppm, cosine, evidence], index) => ({
    rank: index + 1,
    pairId,
    name,
    lightFeature,
    heavyFeature,
    formula,
    lightMz,
    heavyMz: heavyMzFor(lightMz, n13C),
    n13C,
    rtLight,
    rtDelta,
    ppm,
    cosine,
    evidence,
  }),
)

// 180-point candidate scatter. Evidence class is assigned by index bucket so
// the mix stays ~60% high / 25% medium / 15% weak (matching 1106 / 460 / 276).
// The 20 table pairs overwrite the point with the same P-xxxx id so every
// table row is also a real point in the scatter.
const PAIR_CLASSES = {
  high: { evidence: 'High confidence', delta: [0.05, 1.72], cosine: [0.86, 0.985], ppm: [-2.2, 2.4] },
  medium: { evidence: 'Medium confidence', delta: [0.8, 3.2], cosine: [0.7, 0.84], ppm: [-3.6, 3.6] },
  weak: { evidence: 'Weak evidence', delta: [1.6, 5.4], cosine: [0.27, 0.72], ppm: [-5.5, 5.5] },
}
const pairClassForIndex = (index) => {
  const bucket = index % 20
  if (bucket < 12) return 'high'
  if (bucket < 17) return 'medium'
  return 'weak'
}

const pairingRng = rngFor('pairing-scatter')
const pairingScatter = Array.from({ length: 180 }, (_, index) => {
  const cls = PAIR_CLASSES[pairClassForIndex(index)]
  return {
    pairId: `P-${pad(index + 1, 4)}`,
    rtDelta: round(rfloat(pairingRng, cls.delta[0], cls.delta[1]), 2),
    cosine: round(rfloat(pairingRng, cls.cosine[0], cls.cosine[1]), 2),
    evidence: cls.evidence,
    n13C: rint(pairingRng, 1, 12),
    ppm: round(rfloat(pairingRng, cls.ppm[0], cls.ppm[1]), 1),
    selected: false,
  }
})
for (let i = 0; i < pairingScatter.length; i += 1) {
  const row = pairRowsByPairId[`P-${pad(i + 1, 4)}`]
  if (!row) continue
  const [pairId, , , , , , n13C, , rtDelta, ppm, cosine, evidence] = row
  pairingScatter[i] = { pairId, rtDelta, cosine, evidence, n13C, ppm, selected: pairId === 'P-0142' }
}

// 12-row label incorporation profile. High sums to 1106, medium 460, weak
// 276 → 1842 candidate pairs. Peaks at n13C 12 (fully labelled sucrose) and 6.
const INCORPORATION_ROWS = [
  // [n13C, high, medium, weak]
  [1, 46, 26, 16],
  [2, 58, 34, 20],
  [3, 72, 40, 24],
  [4, 88, 46, 27],
  [5, 104, 48, 29],
  [6, 132, 56, 34],
  [7, 92, 42, 25],
  [8, 82, 36, 22],
  [9, 76, 32, 19],
  [10, 84, 34, 20],
  [11, 96, 34, 20],
  [12, 176, 32, 20],
]
const pairingIncorporation = INCORPORATION_ROWS.map(([n13C, high, medium, weak]) => ({
  n13C,
  high,
  medium,
  weak,
}))

const pairing = {
  metrics: {
    candidatePairs: 1842,
    highConfidence: 1106,
    ms2SupportedPct: 71.8,
    medianCosine: 0.91,
    medianRtDelta: 0.7,
    selectedPair: 'P-0142',
  },
  selected: {
    pairId: 'P-0142',
    name: 'Sucrose',
    formula: 'C12H22O11',
    lightFeature: 'F-10284',
    heavyFeature: 'F-11477',
    lightMz: 341.1089,
    heavyMz: 353.1492,
    n13C: 12,
    rtLight: 214.62,
    rtHeavy: 214.71,
    rtDelta: 0.09,
    massErrorPpm: 0.8,
    cosine: 0.94,
    enrichment: 8.6,
    evidence: 'High confidence',
    eic: { rt: eicRt, light: eicLight, heavy: eicHeavy },
    fragments: sucroseFragments,
  },
  scatter: pairingScatter,
  incorporation: pairingIncorporation,
  table: pairingTable,
}

/* ------------------------------------------------------------------------- */
/* Feature network — 6-component illustrative graph (48 nodes, 51 links)      */
/* ------------------------------------------------------------------------- */

// Node tuple: [featureId, mz, rt, role, score]; link tuple: [source, target,
// type, score]. Link types match the TARGET node's role (isotope / adduct /
// isf / recurrent). Every component is connected around its seed.
//
// C-019 is the sucrose component: seed F-10284, ¹³C12 isotope F-11477, four
// adducts, two in-source fragments and two recurrent ions. Note graph is an
// illustrative subnetwork of 6 components — not the whole 917-component graph.
const GRAPH_COMPONENT_SPECS = [
  {
    id: 'C-019',
    annotation: 'Sucrose',
    score: 0.96,
    nodes: [
      ['F-10284', 341.1089, 214.62, 'seed', 0.98],
      ['F-11477', 353.1492, 214.71, 'isotope', 0.95],
      ['F-12031', 377.0856, 214.58, 'adduct', 0.91],
      ['F-12044', 387.1144, 214.74, 'adduct', 0.89],
      ['F-12819', 683.2251, 215.05, 'adduct', 0.84],
      ['F-12836', 363.0914, 214.41, 'adduct', 0.82],
      ['F-10831', 179.0561, 214.42, 'isf', 0.93],
      ['F-10832', 161.0455, 214.47, 'isf', 0.9],
      ['F-13205', 195.051, 216.84, 'recurrent', 0.72],
      ['F-13217', 227.0772, 213.92, 'recurrent', 0.69],
    ],
    links: [
      ['F-10284', 'F-11477', 'isotope', 0.95],
      ['F-10284', 'F-12031', 'adduct', 0.91],
      ['F-10284', 'F-12044', 'adduct', 0.89],
      ['F-10284', 'F-12819', 'adduct', 0.84],
      ['F-10284', 'F-12836', 'adduct', 0.82],
      ['F-10284', 'F-10831', 'isf', 0.93],
      ['F-10284', 'F-10832', 'isf', 0.9],
      ['F-10284', 'F-13205', 'recurrent', 0.72],
      ['F-10284', 'F-13217', 'recurrent', 0.69],
      ['F-10831', 'F-10832', 'isf', 0.86],
    ],
  },
  {
    id: 'C-004',
    annotation: 'Raffinose',
    score: 0.94,
    nodes: [
      ['F-08912', 503.1612, 148.31, 'seed', 0.96],
      ['F-09543', 515.2015, 148.53, 'isotope', 0.93],
      ['F-09548', 509.1813, 148.37, 'isotope', 0.88],
      ['F-10132', 539.1379, 148.18, 'adduct', 0.87],
      ['F-10147', 549.1667, 148.55, 'adduct', 0.85],
      ['F-09328', 323.0984, 148.38, 'isf', 0.82],
      ['F-09347', 179.0561, 148.44, 'isf', 0.8],
      ['F-09762', 215.0322, 150.21, 'recurrent', 0.71],
      ['F-09771', 233.0427, 149.84, 'recurrent', 0.68],
    ],
    links: [
      ['F-08912', 'F-09543', 'isotope', 0.93],
      ['F-08912', 'F-09548', 'isotope', 0.88],
      ['F-08912', 'F-10132', 'adduct', 0.87],
      ['F-08912', 'F-10147', 'adduct', 0.85],
      ['F-08912', 'F-09328', 'isf', 0.82],
      ['F-08912', 'F-09347', 'isf', 0.8],
      ['F-08912', 'F-09762', 'recurrent', 0.71],
      ['F-08912', 'F-09771', 'recurrent', 0.68],
      ['F-09328', 'F-09347', 'isf', 0.63],
      ['F-09762', 'F-09771', 'recurrent', 0.61],
    ],
  },
  {
    id: 'C-011',
    annotation: 'Quercetin',
    score: 0.93,
    nodes: [
      ['F-07451', 301.0354, 288.46, 'seed', 0.95],
      ['F-08537', 313.0757, 288.52, 'isotope', 0.92],
      ['F-09014', 337.0121, 288.34, 'adduct', 0.88],
      ['F-09027', 347.0409, 288.61, 'adduct', 0.86],
      ['F-09093', 603.0781, 288.74, 'adduct', 0.81],
      ['F-07822', 151.0037, 288.38, 'isf', 0.89],
      ['F-07836', 121.0295, 288.41, 'isf', 0.84],
      ['F-08241', 211.0612, 290.31, 'recurrent', 0.7],
      ['F-08255', 225.0768, 287.92, 'recurrent', 0.67],
    ],
    links: [
      ['F-07451', 'F-08537', 'isotope', 0.92],
      ['F-07451', 'F-09014', 'adduct', 0.88],
      ['F-07451', 'F-09027', 'adduct', 0.86],
      ['F-07451', 'F-09093', 'adduct', 0.81],
      ['F-07451', 'F-07822', 'isf', 0.89],
      ['F-07451', 'F-07836', 'isf', 0.84],
      ['F-07451', 'F-08241', 'recurrent', 0.7],
      ['F-07451', 'F-08255', 'recurrent', 0.67],
      ['F-07822', 'F-07836', 'isf', 0.65],
      ['F-08241', 'F-08255', 'recurrent', 0.58],
    ],
  },
  {
    id: 'C-028',
    annotation: 'Kaempferol',
    score: 0.91,
    nodes: [
      ['F-07182', 285.0405, 302.64, 'seed', 0.93],
      ['F-08294', 297.0808, 302.71, 'isotope', 0.89],
      ['F-08816', 321.0172, 302.52, 'adduct', 0.86],
      ['F-08829', 331.046, 302.83, 'adduct', 0.84],
      ['F-07396', 151.0037, 302.58, 'isf', 0.81],
      ['F-07398', 117.0346, 302.61, 'isf', 0.77],
      ['F-07921', 199.0972, 304.81, 'recurrent', 0.69],
      ['F-07934', 241.1244, 301.92, 'recurrent', 0.66],
    ],
    links: [
      ['F-07182', 'F-08294', 'isotope', 0.89],
      ['F-07182', 'F-08816', 'adduct', 0.86],
      ['F-07182', 'F-08829', 'adduct', 0.84],
      ['F-07182', 'F-07396', 'isf', 0.81],
      ['F-07182', 'F-07398', 'isf', 0.77],
      ['F-07182', 'F-07921', 'recurrent', 0.69],
      ['F-07182', 'F-07934', 'recurrent', 0.66],
      ['F-07396', 'F-07398', 'isf', 0.62],
      ['F-08816', 'F-08829', 'adduct', 0.57],
    ],
  },
  {
    id: 'C-053',
    annotation: 'Genistein',
    score: 0.9,
    nodes: [
      ['F-07936', 269.0455, 268.24, 'seed', 0.92],
      ['F-08874', 281.0858, 268.31, 'isotope', 0.88],
      ['F-09318', 305.0222, 268.12, 'adduct', 0.85],
      ['F-09331', 315.051, 268.44, 'adduct', 0.83],
      ['F-08112', 133.0295, 268.34, 'isf', 0.79],
      ['F-08437', 187.0974, 270.62, 'recurrent', 0.68],
      ['F-08449', 241.1238, 267.41, 'recurrent', 0.65],
    ],
    links: [
      ['F-07936', 'F-08874', 'isotope', 0.88],
      ['F-07936', 'F-09318', 'adduct', 0.85],
      ['F-07936', 'F-09331', 'adduct', 0.83],
      ['F-07936', 'F-08112', 'isf', 0.79],
      ['F-07936', 'F-08437', 'recurrent', 0.68],
      ['F-07936', 'F-08449', 'recurrent', 0.65],
      ['F-08437', 'F-08449', 'recurrent', 0.56],
      ['F-09318', 'F-09331', 'adduct', 0.52],
    ],
  },
  {
    id: 'C-071',
    annotation: 'Daidzein',
    score: 0.88,
    nodes: [
      ['F-08325', 253.0506, 251.18, 'seed', 0.91],
      ['F-08961', 265.0909, 251.24, 'isotope', 0.86],
      ['F-09602', 289.0273, 251.07, 'adduct', 0.83],
      ['F-08041', 137.0244, 251.26, 'isf', 0.78],
      ['F-08614', 181.0508, 252.92, 'recurrent', 0.67],
    ],
    links: [
      ['F-08325', 'F-08961', 'isotope', 0.86],
      ['F-08325', 'F-09602', 'adduct', 0.83],
      ['F-08325', 'F-08041', 'isf', 0.78],
      ['F-08325', 'F-08614', 'recurrent', 0.67],
    ],
  },
]

const graphNodes = []
const graphLinks = []
for (const spec of GRAPH_COMPONENT_SPECS) {
  for (const [id, mz, rt, role, score] of spec.nodes) {
    graphNodes.push({ id, label: id, mz, rt, role, component: spec.id, score })
  }
  for (const [source, target, type, score] of spec.links) {
    graphLinks.push({ source, target, type, score })
  }
}

// Eight further high-scoring components used only in network.table (not drawn
// in the 6-component graph). C-002 is the largest component overall (14 nodes),
// matching metrics.largestComponent; its counts are kept consistent with the
// evidence string and the seed/annotation pair.
const NON_GRAPH_COMPONENTS = [
  { component: 'C-002', seed: 'F-06087', nodes: 14, edges: 17, evidence: '2 isotope · 4 adduct · 3 ISF · 4 recurrent', mzRange: '301.04–925.17', rtWindow: '232.1–241.6 s', score: 0.92, annotation: 'Quercetin-3-O-glucoside' },
  { component: 'C-006', seed: 'F-05622', nodes: 12, edges: 14, evidence: '2 isotope · 3 adduct · 2 ISF · 4 recurrent', mzRange: '615.39–977.48', rtWindow: '368.4–376.8 s', score: 0.86, annotation: 'Soyasaponin I' },
  { component: 'C-013', seed: 'F-07739', nodes: 9, edges: 10, evidence: '1 isotope · 2 adduct · 2 ISF · 3 recurrent', mzRange: '117.03–537.08', rtWindow: '315.1–322.4 s', score: 0.84, annotation: 'Apigenin' },
  { component: 'C-022', seed: 'F-08172', nodes: 8, edges: 8, evidence: '1 isotope · 2 adduct · 2 ISF · 2 recurrent', mzRange: '119.05–541.10', rtWindow: '327.8–335.2 s', score: 0.82, annotation: 'Naringenin' },
  { component: 'C-031', seed: 'F-09211', nodes: 7, edges: 7, evidence: '1 isotope · 2 adduct · 1 ISF · 2 recurrent', mzRange: '149.02–469.11', rtWindow: '194.1–199.6 s', score: 0.8, annotation: 'Sinapic acid' },
  { component: 'C-045', seed: 'F-08642', nodes: 6, edges: 6, evidence: '1 isotope · 1 adduct · 1 ISF · 2 recurrent', mzRange: '134.04–409.10', rtWindow: '176.2–181.0 s', score: 0.77, annotation: 'Ferulic acid' },
  { component: 'C-058', seed: 'F-07615', nodes: 6, edges: 5, evidence: '1 isotope · 1 adduct · 2 ISF · 1 recurrent', mzRange: '116.05–429.14', rtWindow: '184.0–188.9 s', score: 0.75, annotation: 'L-Tryptophan' },
  { component: 'C-064', seed: 'F-08907', nodes: 5, edges: 5, evidence: '1 isotope · 1 adduct · 1 ISF · 1 recurrent', mzRange: '150.04–577.16', rtWindow: '239.5–244.1 s', score: 0.72, annotation: 'Adenosine' },
]

const graphTableRows = GRAPH_COMPONENT_SPECS.map((spec) => {
  const seed = spec.nodes.find((node) => node[3] === 'seed')[0]
  const roleCount = (role) => spec.nodes.filter((node) => node[3] === role).length
  const mzs = spec.nodes.map((node) => node[1])
  const rts = spec.nodes.map((node) => node[2])
  return {
    component: spec.id,
    seed,
    nodes: spec.nodes.length,
    edges: spec.links.length,
    evidence: `${roleCount('isotope')} isotope · ${roleCount('adduct')} adduct · ${roleCount('isf')} ISF · ${roleCount('recurrent')} recurrent`,
    mzRange: `${Math.min(...mzs).toFixed(2)}–${Math.max(...mzs).toFixed(2)}`,
    rtWindow: `${Math.min(...rts).toFixed(1)}–${Math.max(...rts).toFixed(1)} s`,
    score: spec.score,
    annotation: spec.annotation,
  }
})

const networkTable = [...graphTableRows, ...NON_GRAPH_COMPONENTS]
  .sort((a, b) => b.score - a.score)
  .map((row, index) => ({ rank: index + 1, ...row }))

const networkEvidence = [
  { type: 'Isotope', count: 512, meanScore: 0.91 },
  { type: 'Adduct', count: 1212, meanScore: 0.86 },
  { type: 'ISF', count: 804, meanScore: 0.79 },
  { type: 'Recurrent ion', count: 884, meanScore: 0.74 },
]

const networkSizeDist = [
  { size: '2', count: 395 },
  { size: '3', count: 214 },
  { size: '4', count: 123 },
  { size: '5', count: 72 },
  { size: '6', count: 43 },
  { size: '7', count: 29 },
  { size: '8', count: 18 },
  { size: '9', count: 13 },
  { size: '10+', count: 10 },
]

// Feature atlas: all 48 graph nodes + 132 deterministic background points, so
// RT/mz clouds trace the same 14 components. `selected` is true only for the
// 10 nodes of the sucrose component C-019. Supplement points avoid C-019.
const ATLAS_SUPPLEMENT_COMPONENTS = [
  // [component, rtCentre, mzMin, mzMax]
  ['C-004', 148.31, 179.06, 549.17],
  ['C-011', 288.46, 121.03, 603.08],
  ['C-028', 302.64, 117.03, 331.05],
  ['C-053', 268.24, 133.03, 315.05],
  ['C-071', 251.18, 137.02, 289.03],
  ['C-002', 236.84, 301.04, 925.17],
  ['C-006', 372.6, 615.39, 950.0],
  ['C-013', 318.86, 117.03, 537.08],
  ['C-022', 331.42, 119.05, 541.1],
  ['C-031', 196.75, 149.02, 469.11],
  ['C-045', 178.64, 134.04, 409.1],
  ['C-058', 186.42, 116.05, 429.14],
  ['C-064', 241.86, 150.04, 577.16],
]

const atlasRng = rngFor('network-atlas')
const atlas = graphNodes.map((node) => ({
  id: node.id,
  label: node.label,
  rt: node.rt,
  mz: node.mz,
  role: node.role,
  component: node.component,
  selected: node.component === 'C-019',
}))

const ATLAS_SUPPLEMENT_COUNT = 132
const ATLAS_ROLES = ['isotope', 'adduct', 'isf', 'recurrent', 'adduct', 'isf', 'recurrent']
for (let i = 0; i < ATLAS_SUPPLEMENT_COUNT; i += 1) {
  const [component, rtCentre, mzMin, mzMax] = ATLAS_SUPPLEMENT_COMPONENTS[i % ATLAS_SUPPLEMENT_COMPONENTS.length]
  const id = `F-${pad(2000 + i * 17, 5)}`
  atlas.push({
    id,
    label: id,
    rt: round(clamp(rtCentre + (atlasRng() - 0.5) * 9, 10, 420), 1),
    mz: round(clamp(rfloat(atlasRng, mzMin, mzMax), 80, 950), 4),
    role: ATLAS_ROLES[i % ATLAS_ROLES.length],
    component,
    selected: false,
  })
}

const network = {
  metrics: {
    components: 917,
    features: 2096,
    coreEdges: 3412,
    largestComponent: 14,
    recurrentIonsSeparated: 61.8,
  },
  graph: { nodes: graphNodes, links: graphLinks },
  evidence: networkEvidence,
  sizeDist: networkSizeDist,
  atlas,
  table: networkTable,
}

/* ------------------------------------------------------------------------- */
/* Metabolite annotation — SYNTHETIC library hits (illustrative, not real)    */
/* ------------------------------------------------------------------------- */

// 22 ranked candidates, rank 1 = Sucrose (the C-019 / F-10284 story). All
// [M−H]⁻ m/z values follow the brief's reference rounding; ppm is synthetic.
const ANNOTATION_ROWS = [
  { metabolite: 'Sucrose', formula: 'C12H22O11', theoreticalMz: 341.1089, ppm: 0.6, rt: 214.62, score: 0.94, matched: '8 / 9', source: 'HMDB', confidence: 'High', metaboliteClass: 'Oligosaccharides' },
  { metabolite: 'Raffinose', formula: 'C18H32O16', theoreticalMz: 503.1612, ppm: 0.9, rt: 148.31, score: 0.92, matched: '7 / 9', source: 'HMDB', confidence: 'High', metaboliteClass: 'Oligosaccharides' },
  { metabolite: 'Quercetin', formula: 'C15H10O7', theoreticalMz: 301.0354, ppm: -0.8, rt: 288.46, score: 0.91, matched: '8 / 9', source: 'HMDB', confidence: 'High', metaboliteClass: 'Flavonoids' },
  { metabolite: 'Kaempferol', formula: 'C15H10O6', theoreticalMz: 285.0405, ppm: 1.2, rt: 302.64, score: 0.89, matched: '7 / 9', source: 'HMDB', confidence: 'High', metaboliteClass: 'Flavonoids' },
  { metabolite: 'Genistein', formula: 'C15H10O5', theoreticalMz: 269.0455, ppm: 0.4, rt: 268.24, score: 0.9, matched: '8 / 9', source: 'HMDB', confidence: 'High', metaboliteClass: 'Isoflavonoids' },
  { metabolite: 'Daidzein', formula: 'C15H10O4', theoreticalMz: 253.0506, ppm: -1.1, rt: 251.18, score: 0.88, matched: '7 / 8', source: 'HMDB', confidence: 'High', metaboliteClass: 'Isoflavonoids' },
  { metabolite: 'Glycitein', formula: 'C16H12O5', theoreticalMz: 283.0612, ppm: 1.5, rt: 262.34, score: 0.86, matched: '7 / 8', source: 'HMDB', confidence: 'High', metaboliteClass: 'Isoflavonoids' },
  { metabolite: 'Sinapic acid', formula: 'C11H12O5', theoreticalMz: 223.0612, ppm: -0.5, rt: 196.75, score: 0.87, matched: '6 / 8', source: 'MassBank', confidence: 'High', metaboliteClass: 'Phenolic acids' },
  { metabolite: 'Ferulic acid', formula: 'C10H10O4', theoreticalMz: 193.0506, ppm: 0.8, rt: 178.64, score: 0.86, matched: '6 / 7', source: 'MassBank', confidence: 'High', metaboliteClass: 'Phenolic acids' },
  { metabolite: 'p-Coumaric acid', formula: 'C9H8O3', theoreticalMz: 163.0401, ppm: -1.4, rt: 158.92, score: 0.86, matched: '6 / 7', source: 'MoNA', confidence: 'High', metaboliteClass: 'Phenolic acids' },
  { metabolite: 'Caffeic acid', formula: 'C9H8O4', theoreticalMz: 179.035, ppm: 1.0, rt: 154.37, score: 0.88, matched: '7 / 8', source: 'HMDB', confidence: 'High', metaboliteClass: 'Phenolic acids' },
  { metabolite: 'L-Tryptophan', formula: 'C11H12N2O2', theoreticalMz: 203.0826, ppm: -0.7, rt: 186.42, score: 0.9, matched: '8 / 9', source: 'HMDB', confidence: 'High', metaboliteClass: 'Amino acids' },
  { metabolite: 'L-Glutamine', formula: 'C5H10N2O3', theoreticalMz: 145.0619, ppm: 1.3, rt: 88.15, score: 0.87, matched: '6 / 8', source: 'HMDB', confidence: 'High', metaboliteClass: 'Amino acids' },
  { metabolite: 'GABA', formula: 'C4H9NO2', theoreticalMz: 102.0555, ppm: -0.2, rt: 84.56, score: 0.88, matched: '7 / 8', source: 'HMDB', confidence: 'High', metaboliteClass: 'Amino acids' },
  { metabolite: 'Malic acid', formula: 'C4H6O5', theoreticalMz: 133.0143, ppm: 0.5, rt: 96.28, score: 0.89, matched: '7 / 8', source: 'HMDB', confidence: 'High', metaboliteClass: 'Organic acids' },
  { metabolite: 'Citric acid', formula: 'C6H8O7', theoreticalMz: 191.0197, ppm: -1.8, rt: 118.44, score: 0.84, matched: '7 / 9', source: 'HMDB', confidence: 'Medium', metaboliteClass: 'Organic acids' },
  { metabolite: 'Linoleic acid', formula: 'C18H32O2', theoreticalMz: 279.233, ppm: 2.1, rt: 392.18, score: 0.81, matched: '6 / 7', source: 'MassBank', confidence: 'Medium', metaboliteClass: 'Lipids' },
  { metabolite: 'Soyasaponin I', formula: 'C48H78O18', theoreticalMz: 941.5115, ppm: -2.4, rt: 372.6, score: 0.78, matched: '6 / 9', source: 'HMDB', confidence: 'Medium', metaboliteClass: 'Terpenoids' },
  { metabolite: 'Apigenin', formula: 'C15H10O5', theoreticalMz: 269.0455, ppm: 2.6, rt: 318.86, score: 0.73, matched: '5 / 7', source: 'MoNA', confidence: 'Medium', metaboliteClass: 'Flavonoids' },
  { metabolite: 'Naringenin', formula: 'C15H12O5', theoreticalMz: 271.0612, ppm: -2.8, rt: 331.42, score: 0.71, matched: '5 / 7', source: 'MoNA', confidence: 'Medium', metaboliteClass: 'Flavonoids' },
  { metabolite: 'Quercetin-3-O-glucoside', formula: 'C21H20O12', theoreticalMz: 463.0882, ppm: 2.4, rt: 236.84, score: 0.68, matched: '5 / 8', source: 'MassBank', confidence: 'Low', metaboliteClass: 'Flavonoids' },
  { metabolite: 'Adenosine', formula: 'C10H13N5O4', theoreticalMz: 266.0895, ppm: -2.7, rt: 241.86, score: 0.64, matched: '4 / 7', source: 'KEGG MS1', confidence: 'Low', metaboliteClass: 'Nucleotides' },
]

const annotationTable = ANNOTATION_ROWS.map((row, index) => ({
  rank: index + 1,
  metabolite: row.metabolite,
  formula: row.formula,
  adduct: '[M−H]⁻',
  theoreticalMz: row.theoreticalMz,
  ppm: row.ppm,
  rt: row.rt,
  score: row.score,
  matched: row.matched,
  source: row.source,
  confidence: row.confidence,
  metaboliteClass: row.metaboliteClass,
  selected: index === 0,
}))

const annotationMirror = SUCROSE_MIRROR.map(([mz, observed, reference, matched]) => ({
  mz,
  observed,
  reference,
  matched,
}))

// 160-point candidate scatter. Class/source quotas are the same proportions as
// the 324-component source table (118 high / 142 medium / 64 low; 84 HMDB /
// 62 MassBank / 49 MoNA / 129 KEGG MS1). First point is the selected Sucrose.
// High: score 0.86–0.99 and |ppm| < 3; Medium: 0.64–0.85; Low: 0.35–0.62.
const ANNOTATION_QUOTAS = [
  ['HMDB', { High: 17, Medium: 19, Low: 6 }],
  ['MassBank', { High: 14, Medium: 12, Low: 5 }],
  ['MoNA', { High: 11, Medium: 9, Low: 4 }],
  ['KEGG MS1', { High: 17, Medium: 30, Low: 16 }],
]

const HIGH_CONFIDENCE_NAMES = [
  'Raffinose', 'Quercetin', 'Kaempferol', 'Genistein', 'Daidzein', 'Glycitein', 'Sinapic acid',
  'Ferulic acid', 'p-Coumaric acid', 'Caffeic acid', 'L-Tryptophan', 'L-Glutamine', 'GABA',
  'Malic acid', 'Citric acid', 'Linoleic acid', 'Soyasaponin I', 'Apigenin', 'Naringenin',
  'Quercetin-3-O-glucoside', 'Adenosine', 'Luteolin', 'Myricetin', 'Isorhamnetin', 'Daidzin',
  'Genistin', 'Glycitin', 'Chlorogenic acid', 'Rutin', 'Catechin', 'Epicatechin', 'Procyanidin B2',
  'Gallic acid', 'Vanillic acid', 'Syringic acid', 'Rosmarinic acid', 'Salicylic acid',
  'Glutathione', 'Ascorbic acid', 'Glucose', 'Fructose', 'Maltose', 'Trehalose', 'Stachyose',
  'Ribose', 'Pyruvate', 'Succinic acid', 'Shikimic acid', 'Phenylalanine', 'Tyrosine', 'Serine',
  'Alanine', 'Valine', 'Proline', 'Aspartic acid', 'Glutamic acid', 'Serotonin',
  'Indole-3-acetic acid', 'Kynurenine', 'Palmitic acid', 'Oleic acid', 'α-Linolenic acid',
  'Choline', 'Betaine', 'myo-Inositol',
]

const MEDIUM_CONFIDENCE_NAMES = [
  'Naringin', 'Hesperidin', 'Diosmin', 'Rhoifolin', 'Vitexin', 'Isovitexin', 'Orientin',
  'Swertisin', 'Prunetin', 'Biochanin A', 'Formononetin', 'Ononin', 'Sissotrin', 'Trifoliumin',
  'Cyanidin', 'Delphinidin', 'Epigallocatechin', 'Gallocatechin', 'Neochlorogenic acid',
  'Cryptochlorogenic acid', 'Protocatechuic acid', 'Ellagic acid', 'Urolithin A', 'Resveratrol',
  'Piceid', 'Scopoletin', 'Coumarin', 'Esculetin', 'Umbelliferone', 'Psoralen', 'Bergapten',
  'Adenine', 'Guanosine', 'Inosine', 'Xanthine', 'Uridine', 'Cytidine', 'AMP', 'GMP',
  'Pantothenic acid', 'Riboflavin', 'Nicotinic acid', 'Thiamine', 'Pyridoxine', 'Folic acid',
  'Biotin', 'Galactose', 'Mannose', 'Arabinose', 'Cellobiose', 'Gentiobiose', 'Verbascose',
  'Glucose-6-phosphate', 'Fructose-6-phosphate', 'Sucrose-6-phosphate', 'Maltotriose',
  'Arachidic acid', 'Behenic acid', 'Phosphatidylcholine', 'Phosphatidylethanolamine',
  'Phosphatidylinositol', 'Lysophosphatidylcholine', 'Diacylglycerol', 'Triacylglycerol',
  'Phytosphingosine', 'Oxidized glutathione', 'γ-Glutamylcysteine', 'Methionine', 'Threonine',
  'Lysine', 'Arginine', 'Histidine', 'Tryptamine', 'Indole-3-butyric acid', 'Lactate',
  'α-Ketoglutaric acid', 'Oxaloacetic acid', 'Isocitric acid', 'Aconitic acid', 'Glyceric acid',
  'Glyoxylic acid', 'Formic acid', 'Acetic acid', 'Gluconic acid', 'Spermidine', 'Spermine',
  'Putrescine', 'Tyramine', 'Trigonelline', 'Stachydrine', 'Caffeine', 'Theobromine',
  'Soyasaponin II', 'Soyasaponin III', 'Luteolin-7-O-glucoside', 'Apigetrin',
  'Isorhamnetin-3-O-glucoside', 'Kaempferol-3-O-rutinoside', 'Quercetin-3-O-rutinoside',
  'Quercetin-3-O-galactoside', 'Quercetin-3-O-arabinoside',
]

const LOW_CONFIDENCE_NAMES = [
  'Putative flavonoid glycoside', 'Unassigned flavonoid', 'Putative flavone', 'Unassigned isoflavone',
  'Putative hydroxycinnamate', 'Unassigned phenolic acid', 'Putative coumarin',
  'Unassigned oligosaccharide', 'Putative disaccharide', 'Unassigned sugar alcohol',
  'Putative amino acid derivative', 'Unassigned dipeptide', 'Putative organic acid',
  'Unassigned dicarboxylic acid', 'Putative oxylipin', 'Unassigned fatty acid',
  'Putative glycerolipid', 'Unassigned glycerophospholipid', 'Putative sphingolipid',
  'Unassigned terpenoid', 'Putative triterpenoid saponin', 'Unassigned sterol',
  'Putative purine nucleoside', 'Unassigned pyrimidine', 'Putative indole alkaloid',
  'Unassigned alkaloid', 'Putative lignan', 'Unassigned neolignan', 'Putative benzoate',
  'Unassigned phenylpropanoid', 'Putative hydroxybenzoic acid', 'Unassigned quinone',
  'Putative hydroxycinnamoylquinic acid', 'Unassigned flavonolignan',
]

const annotationScatterRng = rngFor('annotation-scatter')
const annotationScatter = []
let highNameCursor = 0
let mediumNameCursor = 0
let lowNameCursor = 0

for (const [source, quota] of ANNOTATION_QUOTAS) {
  for (const confidence of ['High', 'Medium', 'Low']) {
    for (let k = 0; k < quota[confidence]; k += 1) {
      if (annotationScatter.length === 0) {
        // The selected sucrose candidate is the first HMDB / High point.
        annotationScatter.push({ name: 'Sucrose', ppm: 0.6, score: 0.94, confidence: 'High', source: 'HMDB' })
        continue
      }
      const high = confidence === 'High'
      const medium = confidence === 'Medium'
      const score = high
        ? round(0.86 + annotationScatterRng() * 0.13, 2)
        : medium
          ? round(0.64 + annotationScatterRng() * 0.21, 2)
          : round(0.35 + annotationScatterRng() * 0.27, 2)
      const spread = high ? 2.7 : medium ? 5.0 : 6.0
      const ppm = round((annotationScatterRng() * 2 - 1) * spread, 1)
      const name = high
        ? HIGH_CONFIDENCE_NAMES[highNameCursor++ % HIGH_CONFIDENCE_NAMES.length]
        : medium
          ? MEDIUM_CONFIDENCE_NAMES[mediumNameCursor++ % MEDIUM_CONFIDENCE_NAMES.length]
          : LOW_CONFIDENCE_NAMES[lowNameCursor++ % LOW_CONFIDENCE_NAMES.length]
      annotationScatter.push({ name, ppm, score, confidence, source })
    }
  }
}

// Library provenance over the full 324 annotated components (not just the
// 160-point scatter): high 118, medium 142, low 64; totals 324.
const annotationSources = [
  { source: 'HMDB', high: 34, medium: 38, low: 12 },
  { source: 'MassBank', high: 28, medium: 25, low: 9 },
  { source: 'MoNA', high: 22, medium: 19, low: 8 },
  { source: 'KEGG MS1', high: 34, medium: 60, low: 35 },
]

const annotation = {
  metrics: {
    annotatedComponents: 324,
    highConfidence: 118,
    featureCoveragePct: 62.3,
    medianScore: 0.84,
  },
  selected: {
    component: 'C-019',
    metabolite: 'Sucrose',
    formula: 'C12H22O11',
    adduct: '[M−H]⁻',
    theoreticalMz: 341.1089,
    observedMz: 341.1091,
    ppm: 0.6,
    rt: 214.6,
    score: 0.94,
    matchedFragments: 8,
    totalFragments: 9,
    source: 'HMDB',
    confidence: 'High',
    inchikey: 'CZMRCDWAGMRECN-UGDNZRGBSA-N',
    metaboliteClass: 'Oligosaccharides',
    pathway: 'Starch and sucrose metabolism',
    evidence: [
      {
        label: 'MS2 mirror score',
        value: '0.94',
        detail:
          '8 of 9 curated sucrose fragments matched within 10 ppm (179.0561, 161.0455, 143.0350, 119.0350, 101.0244, 89.0244, 71.0139, 59.0139).',
        status: 'pass',
      },
      {
        label: 'Precursor mass error',
        value: '0.6 ppm',
        detail: 'Observed 341.1091 vs theoretical 341.1089 for [M−H]⁻ (C12H22O11).',
        status: 'pass',
      },
      {
        label: 'Retention time plausibility',
        value: '214.6 s',
        detail: 'Elutes in the expected oligosaccharide window (205–225 s) for this C18 gradient.',
        status: 'pass',
      },
      {
        label: 'Isotope pattern support',
        value: '12 × ¹³C',
        detail: 'Heavy partner F-11477 at 353.1492 co-elutes at 214.71 s (ΔRT 0.09 s, cosine 0.94).',
        status: 'pass',
      },
    ],
    alternatives: [
      { name: 'Trehalose', formula: 'C12H22O11', score: 0.88, ppm: -0.9 },
      { name: 'Raffinose', formula: 'C18H32O16', score: 0.61, ppm: 1.8 },
    ],
    mirror: annotationMirror,
  },
  scatter: annotationScatter,
  sources: annotationSources,
  table: annotationTable,
}

/* ------------------------------------------------------------------------- */
/* Functional / pathway annotation — SYNTHETIC over-representation results    */
/* ------------------------------------------------------------------------- */

// 14 KEGG pathways; first 12 have FDR < 0.05, last 2 do not. Hits, sizes,
// rich factors, p-values and FDRs are illustrative. metaboliteClass is the
// dominant chemical class used for the Sankey flow.
const pathwayEnrichment = [
  {
    id: 'map00941', pathway: 'Flavonoid biosynthesis', category: 'Secondary metabolism', metaboliteClass: 'Flavonoids',
    hits: 24, pathwaySize: 71, richFactor: 0.338, pValue: 2.8e-11, fdr: 1.2e-9,
    metabolites: ['Quercetin', 'Kaempferol', 'Apigenin', 'Naringenin', 'Quercetin-3-O-glucoside', 'Luteolin'],
  },
  {
    id: 'map00940', pathway: 'Phenylpropanoid biosynthesis', category: 'Secondary metabolism', metaboliteClass: 'Phenolic acids',
    hits: 18, pathwaySize: 46, richFactor: 0.391, pValue: 2.1e-9, fdr: 6.4e-8,
    metabolites: ['Sinapic acid', 'Ferulic acid', 'p-Coumaric acid', 'Caffeic acid', 'Phenylalanine'],
  },
  {
    id: 'map00943', pathway: 'Isoflavonoid biosynthesis', category: 'Secondary metabolism', metaboliteClass: 'Flavonoids',
    hits: 12, pathwaySize: 34, richFactor: 0.353, pValue: 4.2e-8, fdr: 1.1e-6,
    metabolites: ['Genistein', 'Daidzein', 'Glycitein', 'Genistin', 'Daidzin'],
  },
  {
    id: 'map01110', pathway: 'Biosynthesis of secondary metabolites', category: 'Global and overview maps', metaboliteClass: 'Mixed',
    hits: 82, pathwaySize: 1122, richFactor: 0.073, pValue: 8.6e-7, fdr: 5.9e-6,
    metabolites: ['Sucrose', 'Raffinose', 'Quercetin', 'Kaempferol', 'Genistein', 'Daidzein', 'Sinapic acid'],
  },
  {
    id: 'map00944', pathway: 'Flavone and flavonol biosynthesis', category: 'Secondary metabolism', metaboliteClass: 'Flavonoids',
    hits: 8, pathwaySize: 19, richFactor: 0.421, pValue: 8.4e-6, fdr: 2.1e-5,
    metabolites: ['Quercetin', 'Kaempferol', 'Apigenin', 'Quercetin-3-O-glucoside', 'Luteolin'],
  },
  {
    id: 'map00500', pathway: 'Starch and sucrose metabolism', category: 'Carbohydrate metabolism', metaboliteClass: 'Carbohydrates',
    hits: 10, pathwaySize: 104, richFactor: 0.096, pValue: 1.2e-4, fdr: 6.1e-4,
    metabolites: ['Sucrose', 'Raffinose', 'Glucose', 'Fructose', 'Maltose', 'Trehalose'],
  },
  {
    id: 'map00360', pathway: 'Phenylalanine metabolism', category: 'Amino acid metabolism', metaboliteClass: 'Amino acids',
    hits: 9, pathwaySize: 74, richFactor: 0.122, pValue: 4.6e-4, fdr: 2.2e-3,
    metabolites: ['Phenylalanine', 'p-Coumaric acid', 'Caffeic acid', 'Ferulic acid', 'Sinapic acid'],
  },
  {
    id: 'map00010', pathway: 'Glycolysis / Gluconeogenesis', category: 'Carbohydrate metabolism', metaboliteClass: 'Carbohydrates',
    hits: 9, pathwaySize: 97, richFactor: 0.093, pValue: 7.8e-4, fdr: 3.1e-3,
    metabolites: ['Glucose', 'Fructose', 'Pyruvate', 'Succinic acid', 'Malic acid', 'Citric acid'],
  },
  {
    id: 'map00480', pathway: 'Glutathione metabolism', category: 'Amino acid metabolism', metaboliteClass: 'Amino acids',
    hits: 8, pathwaySize: 63, richFactor: 0.127, pValue: 1.4e-3, fdr: 4.9e-3,
    metabolites: ['Glutathione', 'L-Glutamine', 'GABA', 'Glycine', 'Cysteine'],
  },
  {
    id: 'map00380', pathway: 'Tryptophan metabolism', category: 'Amino acid metabolism', metaboliteClass: 'Amino acids',
    hits: 6, pathwaySize: 62, richFactor: 0.097, pValue: 3.4e-3, fdr: 1.1e-2,
    metabolites: ['L-Tryptophan', 'Serotonin', 'Kynurenine', 'Indole-3-acetic acid', 'L-Glutamine'],
  },
  {
    id: 'map00061', pathway: 'Fatty acid biosynthesis', category: 'Lipid metabolism', metaboliteClass: 'Lipids',
    hits: 6, pathwaySize: 55, richFactor: 0.109, pValue: 7.6e-3, fdr: 2.2e-2,
    metabolites: ['Linoleic acid', 'Palmitic acid', 'Oleic acid', 'α-Linolenic acid', 'Malonyl-CoA', 'Acetyl-CoA'],
  },
  {
    id: 'map00561', pathway: 'Glycerolipid metabolism', category: 'Lipid metabolism', metaboliteClass: 'Lipids',
    hits: 6, pathwaySize: 66, richFactor: 0.091, pValue: 1.1e-2, fdr: 3.2e-2,
    metabolites: ['Linoleic acid', 'Oleic acid', 'Palmitic acid', 'Diacylglycerol', 'Triacylglycerol', 'Glycerol-3-phosphate'],
  },
  {
    id: 'map00460', pathway: 'Cyanoamino acid metabolism', category: 'Amino acid metabolism', metaboliteClass: 'Amino acids',
    hits: 4, pathwaySize: 36, richFactor: 0.111, pValue: 2.4e-2, fdr: 6.1e-2,
    metabolites: ['GABA', 'Glycine', 'L-Glutamine', 'L-Tryptophan', 'Serine'],
  },
  {
    id: 'map00230', pathway: 'Purine metabolism', category: 'Nucleotide metabolism', metaboliteClass: 'Nucleotides',
    hits: 6, pathwaySize: 105, richFactor: 0.057, pValue: 3.9e-2, fdr: 8.7e-2,
    metabolites: ['Adenosine', 'Adenine', 'Guanosine', 'Inosine', 'AMP', 'Xanthine'],
  },
]

// 11 chemical classes over the 324 annotated components — sums to 324.
const pathwayClasses = [
  { name: 'Flavonoids', count: 68 },
  { name: 'Phenolic acids', count: 46 },
  { name: 'Amino acids', count: 39 },
  { name: 'Lipids', count: 34 },
  { name: 'Organic acids', count: 28 },
  { name: 'Carbohydrates', count: 27 },
  { name: 'Alkaloids', count: 18 },
  { name: 'Lignans', count: 13 },
  { name: 'Nucleotides', count: 12 },
  { name: 'Terpenoids', count: 9 },
  { name: 'Others', count: 30 },
]

// Sankey: top 5 chemical classes → the top 8 enriched pathways. Values roughly
// track the enrichment hit counts (e.g. Flavonoid biosynthesis = 18 + 4 = 22
// vs 24 hits; Starch and sucrose metabolism = 10 vs 10; Phenylalanine = 7 + 2
// = 9 vs 9; Glycolysis = 2 + 1 + 5 = 8 vs 9). Node names are unique.
const SANKEY_PATHWAYS = [
  'Flavonoid biosynthesis',
  'Phenylpropanoid biosynthesis',
  'Isoflavonoid biosynthesis',
  'Biosynthesis of secondary metabolites',
  'Flavone and flavonol biosynthesis',
  'Starch and sucrose metabolism',
  'Phenylalanine metabolism',
  'Glycolysis / Gluconeogenesis',
]
const SANKEY_CLASSES = ['Flavonoids', 'Phenolic acids', 'Amino acids', 'Lipids', 'Carbohydrates']
const SANKEY_FLOWS = [
  // [class, pathway, value]
  ['Flavonoids', 'Flavonoid biosynthesis', 18],
  ['Flavonoids', 'Isoflavonoid biosynthesis', 8],
  ['Flavonoids', 'Biosynthesis of secondary metabolites', 22],
  ['Flavonoids', 'Flavone and flavonol biosynthesis', 7],
  ['Phenolic acids', 'Flavonoid biosynthesis', 4],
  ['Phenolic acids', 'Phenylpropanoid biosynthesis', 14],
  ['Phenolic acids', 'Isoflavonoid biosynthesis', 1],
  ['Phenolic acids', 'Biosynthesis of secondary metabolites', 14],
  ['Phenolic acids', 'Phenylalanine metabolism', 2],
  ['Amino acids', 'Biosynthesis of secondary metabolites', 16],
  ['Amino acids', 'Phenylalanine metabolism', 7],
  ['Amino acids', 'Glycolysis / Gluconeogenesis', 2],
  ['Lipids', 'Biosynthesis of secondary metabolites', 7],
  ['Lipids', 'Glycolysis / Gluconeogenesis', 1],
  ['Carbohydrates', 'Biosynthesis of secondary metabolites', 8],
  ['Carbohydrates', 'Starch and sucrose metabolism', 10],
  ['Carbohydrates', 'Glycolysis / Gluconeogenesis', 5],
]

const pathway = {
  metrics: {
    annotatedMetabolites: 324,
    pathwayMapped: 218,
    significantPathways: 12,
    topPathway: 'Flavonoid biosynthesis',
    classCount: 11,
  },
  enrichment: pathwayEnrichment,
  classes: pathwayClasses,
  sankey: {
    nodes: [
      ...SANKEY_CLASSES.map((name) => ({ name, kind: 'class' })),
      ...SANKEY_PATHWAYS.map((name) => ({ name, kind: 'pathway' })),
    ],
    links: SANKEY_FLOWS.map(([source, target, value]) => ({ source, target, value })),
  },
}

/* ------------------------------------------------------------------------- */
/* Exports                                                                    */
/* ------------------------------------------------------------------------- */

export const demoProject = project

export const demoData = {
  project,
  samples,
  validation,
  peak,
  qc,
  pairing,
  network,
  annotation,
  pathway,
}
