# realTraces build helpers

Owner: `trace-curator` (shared task-5). These helpers generate and verify
`web/src/data/realTraces.js` for the real-data v1 frontend from the real legacy
IsoMetAtlas 4-run negative-mode mzML subset. No synthetic values are used.

## Files

- `../realTraces.js` - generated browser-safe ESM module (`export const realTraces`,
  also default export). Do not edit by hand; re-run `extract_traces.py`.
- `extract_traces.py` - reads the 4 mzML files + legacy evidence JSON, emits
  `realTraces.js` and `extraction-summary.json`.
- `verify_traces.mjs` - dependency-free Node self-consistency checks (shape,
  counts, monotonic RT / m/z, apex recomputation, bounds, no non-finite numbers).
- `verify_against_mzml.py` - independently re-reads the 4 mzML files (via Node
  import to load the JS) and asserts every EIC point, MS1/MS2 peak, apex and
  scan index equals a fresh recomputation.
- `extraction-summary.json` - machine-readable summary of the committed build.

## Source artifacts

Root: `/Users/shawn/Library/CloudStorage/SynologyDrive-Mac-SKY/IsoMetAtlas_handoff_20261119_1852/05-IsoMetAtlas`

| role | sample | relative mzML path under `01_Demo/` | bytes | MS1 | MS2 |
|---|---|---|---|---|---:|---:|
| mock | soybean-C12-leaf-1 | `NEG/Mock/soybean-C12-leaf-1.mzML` | 63,922,903 | 1,307 | 7,761 |
| label | soybean-C13-leaf-1 | `NEG/Label/soybean-C13-leaf-1.mzML` | 63,861,598 | 1,307 | 7,763 |
| qc | QC_01 | `NEG/QC/QC_01.mzML` | 63,683,348 | 1,309 | 7,772 |
| blank | BK_05 | `NEG/Blank/BK_05.mzML` | 63,794,859 | 1,308 | 7,766 |

Evidence: `04_Dashboard/data/sample-ingest/{network,pairs,annotations,mirror}.json`.
SHA-256 of each mzML is embedded in `realTraces.meta.fileStats[role].sha256`.

## Method (exactly as in the contract, File 2)

- **RT unit:** mzML `scan start time` has `unitName="minute"` (UO:0000031), so
  native RT seconds = value x 60. Cross-checked against legacy `raw.rds`:
  mock scan_index 2618 -> raw_rt 310.6153 s (mzML 310.6153 s), 2632 -> 312.2736 s.
  No alignment, smoothing or interpolation.
- **EIC:** for every MS1 scan with |RT - target RT| <= 30 s, sum intensities of
  peaks with |peak_mz - target_mz| <= target_mz * 8e-6. Scans with no hit are
  kept as `[rt, 0]`. There are exactly **72** MS1 scans in the window in every run
  (MS1 spacing ~0.83 s), so every EIC has 72 points.
- **Network:** CL0007 (8 nodes), mock sample. `network.eic` has all 8 nodes
  (selected first, then degree desc / mock_area desc): M461T312_3_NEG (CP26086,
  selected), M462T312_NEG (CP26014), M415T312_NEG, M416T312_NEG (CP25311),
  M451T312_NEG (CP25610), M452T312_NEG (CP25444), M463T312_NEG, M464T312_NEG.
  The first six are the selected node + its 5 highest-degree partners.
  `network.ms1` has 9 spectra at the mock scan nearest the target RT
  (spectrumIndex 2631 / scanIndex 2632 / RT 312.274 s): selected, its 4 incident
  neighbors (CP26014, M415T312_NEG, CP25610, M503T312_NEG), then the remaining
  cluster nodes. Peaks within +/-300 m/z, top 500 by intensity, sorted by m/z.
- **Pairing:** P01092. `pairing.eic` has 6 traces, in order: `mock-light`,
  `label-heavy`, `qc-light`, `qc-heavy`, `blank-light`, `blank-heavy`.
  `pairing.ms1` is at the EIC apex RT: light in mock (RT 310.615 s), heavy in
  label (RT 311.045 s); peaks within +/-80 m/z, top 500 by intensity, sorted m/z.
- **Observed MS2 for CP26086:** MS2 scans with precursor within 10 ppm of
  461.110525979134 and RT within 15 s of 311.918792724609; samples tried in
  order mock, label, qc, blank; nearest RT wins; top 400 peaks by intensity then
  sorted by m/z. Qualifying counts: mock 3, label 0, qc 3, blank 0. Chosen:
  mock scanIndex 2628 (spectrumIndex 2627, `scan=2628`), RT 311.904 s, precursor
  461.11059574 (0.151 ppm), CE 40 (beam-type CID/HCD), 28 peaks in the whole
  spectrum -> all 28 kept. Matches legacy `raw.rds` scan_index 2628, raw_rt
  311.9039, points_count 28, collision_energy 40.
- **Rounding:** EIC RT 3 decimals (ms), EIC summed intensity nearest integer;
  MS1/MS2 peak m/z 5 decimals, intensity nearest integer. Target `mz`/`rt` fields
  keep the full evidence values.
- **scanIndex** is 1-based (legacy `raw.rds` scan_index; equals mzML id `scan=N`).
  **spectrumIndex** is the 0-based mzML `index` attribute (= scanIndex - 1).

## Verified numbers (committed build)

- `realTraces.js`: 196,732 bytes, 6,622 lines; `node --check` OK; Node import OK.
- `network.eic`: 8 traces x 72 points; `network.ms1`: 9 spectra x 500 peaks.
- `pairing.eic`: 6 traces x 72 points; `pairing.ms1`: light 236 peaks, heavy 214 peaks.
- `annotation.observedMs2`: 28 peaks.
- CP26086 mock EIC: apex RT **310.615 s** / **105,162,552** = 29.50x the
  positive-point median (3,564,868); 39/72 non-zero; sum 601,309,969. Target RT is
  311.919 s, so the apex is 1.30 s earlier; the scan nearest target RT (312.274 s)
  has 81,271,880. Neighbouring scan 311.461 s has 104,922,624.
- Network EIC apexes (mock): M461 310.615 s/105,162,552; M462 310.615 s/28,510,512;
  M415 310.615 s/2,473,490; M416 310.615 s/600,836; M451 311.461 s/4,736,296;
  M452 311.461 s/1,199,445; M463 310.615 s/5,595,514; M464 311.461 s/858,604.
- Pairing EIC apexes: mock-light 310.615 s/105,162,552; label-heavy
  311.045 s/31,249,670; qc-light 310.749 s/27,772,476; qc-heavy
  310.749 s/42,009,192; blank-light 311.475 s/76,507; blank-heavy all 72 points 0
  (apexRt null, apexIntensity 0).
- Network MS1 target peaks survive top-500 for all 9 spectra (`targetHits`).
- `node web/src/data/build-traces/verify_traces.mjs` -> ALL CHECKS PASSED.
- `verify_against_mzml.py` -> ALL MZML CROSS-CHECKS PASSED (8/8 + 6/6 EIC
  point-by-point, 9/9 network MS1, 2/2 pairing MS1, observed MS2, file hashes).

## Caveats / deviations to surface in the UI

1. **72 EIC points per trace**, not 100-400: all MS1 scans in +/-30 s are included
   and that is what the native sampling gives (~0.83 s spacing). Widening the
   window would violate the contract; no interpolation was added.
2. **Apex is 1.30 s before the target RT**: CP26086 mock apex 310.615 s vs target
   311.919 s. The chromatographic peak spans ~309.8-313.1 s (several similar
   scans); the target-nearest scan is 312.274 s. "Apex near 311.9 s" holds but is
   not exact.
3. **Label series are not identical RTs**: mock-light apex 310.615 s vs
   label-heavy apex 311.045 s (0.43 s apart); both are within the same EIC window
   and use each trace's own apex for the pairing MS1 spectra.
4. **blank-heavy is all zero** (real blank baseline); it is included so the
   matching control exists, with `apexRt: null`. blank-light only reaches 76,507.
5. **Observed MS2 has only 28 peaks** (all kept); there is no 400-peak spectrum to
   trim. Mock qualifies via 3 MS2 scans; the chosen one is 0.015 s from target RT.
6. Network MS1 is at the scan **nearest target RT** (312.274 s) as specified;
   pairing MS1 is at each EIC **apex RT** (310.615 / 311.045 s).
7. Legacy evidence table is the 4-run subset (4 of 29 negative-mode runs); no
   ISNEG. Annotations remain putative.

## Reproduce

```bash
cd /Users/shawn/Library/CloudStorage/SynologyDrive-Mac-SKY/09-IsoMetAtlas
PY=/Users/shawn/.dsh/dsh-runtimes/dsh-primary-runtime/dependencies/python/bin/python3

$PY web/src/data/build-traces/extract_traces.py
node --check web/src/data/realTraces.js
node web/src/data/build-traces/verify_traces.mjs
$PY web/src/data/build-traces/verify_against_mzml.py
```

`extract_traces.py` reads pyteomics from `/tmp/imt-py` (override with
`IMT_PYTEOMICS_DIR`). In this session pyteomics 5.0.2 was present but its PSI
parser dependency `psims` was missing; `psims` 1.4.0 + pure-python SQLAlchemy
2.1.10 were installed into `/tmp/imt-py` with pip. Compiled wheels (.so) from pip
failed macOS Team-ID signature validation under the bundled Python, so SQLAlchemy
was installed with `--no-binary sqlalchemy`; numpy/lxml come from the bundled
Python. This only affects re-running the helper script, not the committed JS.
