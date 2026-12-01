# Rust data engine

Status: **M2 implemented** (single-sample and dataset-wide batch association,
CSV + Parquet).

## What it does

```text
mzML (MS2 scans + precursor.selectedIon)
  + OpenMS featureXML (per sample)
  → per-sample, scan-level MS1–MS2 association
  → assignments.csv / assignments.parquet + summary.json
  → batch-summary.json / batch-summary-samples.csv
```

The engine works per sample at scan level, from mzML precursor metadata and
OpenMS featureXML.

## Build (Windows)

Rust 1.99 is installed, but the active GNU toolchain needs MinGW `gcc` /
`dlltool` / `as`. This machine uses WinLibs:

```powershell
winget install --id BrechtSanders.WinLibs.POSIX.UCRT --exact
```

Then build with `build.ps1` (it prepends the WinLibs `mingw64/bin` directory):

```powershell
cd engine
powershell -ExecutionPolicy Bypass -File .\build.ps1
```

Or manually:

```bash
export PATH="$(cygpath -u "$LOCALAPPDATA/Microsoft/WinGet/Packages/BrechtSanders.WinLibs.POSIX.UCRT_*/mingw64/bin"):$PATH"
cargo test
cargo build --release
```

The release binary is `engine/target/release/imat-engine.exe`.

## Run

```bash
imat-engine associate \
  --mzml work/full-c18/mzml/neg/QC_01.mzML \
  --features work/full-c18/baseline/baseline-both-002/neg/features/QC_01.featureXML \
  --out work/full-c18/engine-test/QC_01.assignments.csv \
  --sample-id neg:QC_01 \
  --mz-tol-ppm 10 \
  --rt-tol-seconds 30
```

Options:

- `--only-best`: emit only the best candidate per MS2 (plus `no_feature` /
  `no_precursor`);
- `--ignore-charge`: do not skip a candidate when both charges are known and
  differ;
- `--out x.json`: JSON rows instead of CSV;
- `--summary path`: summary JSON path (default `<out>.summary.json`).

### Batch mode

```bash
imat-engine associate-batch \
  --manifest work/full-c18/dataset-manifest.json \
  --features-root work/full-c18/baseline/baseline-both-002 \
  --out-dir work/full-c18/engine-batch-baseline-001 \
  --workers 8
```

For a single-polarity tuned feature root:

```bash
imat-engine associate-batch \
  --manifest work/full-c18/dataset-manifest.json \
  --features-root work/full-c18/baseline/baseline-neg-tuned-002 \
  --out-dir work/full-c18/engine-batch-tuned-neg-001 \
  --polarity neg --workers 8
```

Batch options:

- `--features-template`: default
  `{polarity}/features/{normalized_id}.featureXML`; placeholders
  `{polarity}`, `{normalized_id}`, `{sample_id}`, `{role}`, `{group}`;
- `--workers`: rayon worker pool; `0` = available CPUs, capped at 8;
- `--polarity`: `pos`, `neg`, or `both`;
- `--sample id1,id2`: restrict to specific `sample_id` or `normalized_id`;
- `--max-samples`: smoke tests;
- `--no-parquet`: CSV/JSON only.

A failed sample is recorded in `batch-summary.json` and does not stop the rest
of the batch. Output directories are never overwritten.

### Isotope recognition / light-heavy pairing

Input is an OpenMS `TextExporter` consensus TSV. The command annotates
isotope-like chains and proposes C12/C13 light/heavy candidates; it does not
modify the source table.

```bash
imat-engine isotope \
  --consensus work/full-c18/consensus/consensus-neg-002/neg.tsv \
  --out-dir work/full-c18/isotope-pairing/neg-002 \
  --mz-tol-ppm 10 --rt-tol-seconds 3 \
  --max-isotope-shift 3 --max-label-shift 20 \
  --min-group-fraction 0.2 --min-enrichment 1.5
```

Outputs: `isotopes.csv`, `light-heavy-pairs.csv`,
`light-heavy-pairs-clean.csv`, `isotope-summary.json`. Pair rows carry mass/RT
errors, C12/C13 presence and enrichment, flags (`natural_isotope_like`,
`incomplete_labeling`, `low_group_enrichment`) and `evidence_class=clean` for
the conservative subset. See `docs/isotope-pairing-prototype-20261201.md`.

### MS2 mirror validation

The pair table can be checked against fragment spectra from the Rust assignment
tables and mzML:

```bash
imat-engine ms2-mirror \
  --pairs work/full-c18/isotope-pairing/neg-002/light-heavy-pairs-clean.csv \
  --consensus work/full-c18/consensus/consensus-neg-002/neg.tsv \
  --assignments-dir work/full-c18/engine-batch-native-full-001/assignments \
  --work-root work/full-c18 \
  --out-dir work/full-c18/ms2-mirror-neg
```

It maps consensus per-sample features to best-owner MS2 scans, compares
fragment peaks after `n × 1.003355 / z_fragment` shifts (charges 1–3), and
reports `supported`, `supported_ambiguous`, `weak`, `rejected` and `no_ms2`.
Outputs include `light-heavy-pairs-with-ms2.csv`, separate supported/ambiguous
tables and `ms2-mirror-summary.json`.

## Output

One row per MS2 × candidate feature, plus one row for each MS2 with no
candidate. Key columns:

```text
sample_id, ms2_id, ms2_scan_index, ms2_rt_seconds,
precursor_mz, precursor_charge, precursor_source,
isolation_lower, isolation_upper, isolation_target,
feature_id, feature_mz, feature_rt_seconds, feature_intensity, feature_charge,
mz_error_ppm, rt_error_seconds, assignment_score,
candidate_rank, candidate_count, best_owner, assignment_quality,
charge_match, mz_tol_ppm, rt_tol_seconds, engine_version
```

`assignment_quality`:

- `unique`: one candidate;
- `shared_best_owner`: multiple candidates, this is the best one;
- `shared_non_owner`: multiple candidates, not the best;
- `ambiguous`: multiple candidates tied for best, no automatic owner;
- `no_feature`: precursor found but no feature within tolerances;
- `no_precursor`: MS2 has no selected ion or isolation target.

A feature may own multiple MS2 scans from its elution profile. An MS2 scan has
at most one best-owner feature. This is the intended DDA semantics.

## Real-sample check

`neg:QC_01` (26,130 features, 7,772 MS2 scans):

```text
runtime: 0.5 s
ms1_count: 1,309
ms2_count: 7,772
ms2_with_selected_ion: 7,772
ms2_assigned: 3,097
unique: 1,516
shared_best_owner: 1,581
ambiguous: 0
no_feature: 4,675
no_precursor: 0
```

The 4,675 `no_feature` scans are recorded explicitly as feature-gap and
parameter evidence.

## Next steps

- Isotope/adduct/charge-adduct scoring beyond the simple charge check.
- Cross-sample feature linking through OpenMS consensus.
- Go/dashboard integration.

## Build notes

- Active toolchain: `stable-x86_64-pc-windows-gnu`;
- `mzdata 0.69` with `mzml` + `zlib-rs`;
- `roxmltree` for featureXML;
- `rayon` for batch parallelism;
- `arrow`/`parquet 60.2` for typed assignment tables;
- `clap`, `serde`, `csv`, `chrono`.
