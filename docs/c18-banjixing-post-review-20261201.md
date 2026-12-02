# C18 banjixing — post-review rerun and pre/post comparison

Date: 2026-12-01
Dataset: `C18-banjixing` (Thermo RAW, C18, positive and negative modes)
Raw data: `/Volumes/HubDisk/IsoMetAtlas-Demo/C18 banjixing`

## Dataset and provenance

- 59 RAW files: 29 negative, 30 positive; 8.25 GB total.
- The processed manifest is `work/full-c18/dataset-manifest.json`
  (`dataset_id = C18-banjixing`); its `raw_root` is the same dataset directory.
- `work/full-c18/conversion-status.json` records the mzML conversion from this
  raw set with ThermoRawFileParser 1.4.5: 58 converted, 1 reused an existing
  mzML (`neg:QC_01`), 0 failed.
- Existing mzML: `work/full-c18/mzml` (3.7 GB).
- Existing baseline featureXML: `work/full-c18/baseline/baseline-both-002`
  (2.5 GB, 59 files, no `<subordinate>` elements).

The raw→mzML conversion was not rerun for this review; the existing conversion
records and sample names match the provided raw directory. The OpenMS and Rust
stages were rerun from those mzML/featureXML inputs.

A fresh conversion on this Apple Silicon Mac was attempted with both Docker
converters used by the repository. Both failed under linux/amd64 emulation:

- ThermoRawFileParser 1.4.5: mono/log4net aborted;
- ProteoWizard/Wine: Wine/QEMU assertion (`anon_mmap_fixed`) and no mzML output.

The vendor RAW converters are Windows-oriented amd64 containers. For macOS the
practical path is to convert RAW on a Windows/Intel machine or with a native
converter, then process the resulting mzML with the native arm64 OpenMS bundle.

## Runs

### A. Post-review engine on the same baseline featureXML

This isolates the Rust association changes from the earlier OpenMS output:

```sh
"$ISOMETATLAS_BUILD_ROOT/bin/imat-engine" associate-batch \
  --manifest work/full-c18/dataset-manifest-mac.json \
  --features-root work/full-c18/baseline/baseline-both-002 \
  --out-dir work/full-c18/engine-batch-post-review-001 \
  --workers 8
```

The pre-review reference is the historical
`work/full-c18/engine-batch-baseline-001` run, produced before the review fixes.

### B. Full native pipeline

1. Native osx-arm64 OpenMS 3.6.0, Docker stopped, through the Go API:

```json
{
  "kind": "openms_featurefinder",
  "manifest": "work/full-c18/dataset-manifest-mac.json",
  "work_root": "work/full-c18",
  "output_rel": "api-native-full-001",
  "polarity": "both",
  "workers": 4,
  "threads": 2,
  "params": {
    "noise_threshold_int": 500,
    "mass_error_ppm": 10,
    "chrom_fwhm": 5,
    "chrom_peak_snr": 3
  }
}
```

Result: 59/59 samples succeeded, `"mode": "native"`, 71.3 s wall.
Output: `work/full-c18/api-native-full-001` (1.4 GB of featureXML).

2. Current Rust engine on the native featureXML:

```sh
"$ISOMETATLAS_BUILD_ROOT/bin/imat-engine" associate-batch \
  --manifest work/full-c18/dataset-manifest-mac.json \
  --features-root work/full-c18/api-native-full-001 \
  --out-dir work/full-c18/engine-batch-native-full-001 \
  --workers 8
```

Result: 7.3 s, 59/59 succeeded.

## Pre-review vs post-review on identical OpenMS features

| Metric | Pre-review | Post-review | Equal |
|---|---:|---:|---|
| Features | 1,508,236 | 1,508,236 | yes |
| MS2 scans | 462,940 | 462,940 | yes |
| `ms2_assigned` | 174,952 | 174,952 | yes |
| `unique` | 91,462 | 91,462 | yes |
| `shared_best_owner` | 83,490 | 83,490 | yes |
| `ambiguous` | 0 | 0 | yes |
| `no_feature` | 287,988 | 287,988 | yes |
| Assignment rate | 0.377915 | 0.377915 | yes |

- All 59 per-sample count rows are identical.
- `by_polarity`, `by_role` and `by_group` breakdowns are identical.
- All 59 assignment CSV files are byte-identical.
- All 59 assignment Parquet files are byte-identical.
- `scripts/compare_assignment_runs.py` between the two runs:
  - common MS2 scans: 462,940;
  - both assigned: 174,952;
  - `assigned_jaccard = 1.0`;
  - `same_feature_geometry_rate = 1.0`;
  - quality transitions only `no_feature → no_feature`, `unique → unique`,
    `shared_best_owner → shared_best_owner`.

Interpretation: for this dataset, the review fixes are numerically
behavior-preserving. The fixes that could change results are inactive here:
no ambiguous ties, no subordinate featureXML elements, no empty assignment
tables, and the default tolerances are 10 ppm / 30 s.

## Pre-review vs full native pipeline

| Metric | Pre-review | Native OpenMS + current Rust | Equal |
|---|---:|---:|---|
| Features | 1,508,236 | 1,508,236 | yes |
| MS2 scans | 462,940 | 462,940 | yes |
| `ms2_assigned` | 174,952 | 174,952 | yes |
| `ambiguous` | 0 | 0 | yes |
| `no_feature` | 287,988 | 287,988 | yes |
| Assigned Jaccard | — | 1.0 | — |
| Same feature geometry | — | 1.0 (174,952 scans) | — |

`scripts/compare_assignment_runs.py` between
`engine-batch-baseline-001` and `engine-batch-native-full-001`:
`common_ms2 = 462,940`, `both_assigned = 174,952`,
`neither_assigned = 287,988`, `assigned_jaccard = 1.0`,
`same_feature_geometry_rate = 1.0`.

Feature-level reproducibility (QC_01, native vs baseline featureXML):

- both files contain 26,130 top-level features;
- sorted by (m/z, RT, charge), all feature positions and charges match exactly;
- 49 of 26,130 intensity values differ between the two OpenMS builds/platforms.

The native and baseline assignment CSVs differ byte-for-byte only in
`feature_id` (OpenMS feature IDs are not stable across rebuilds) and a small
number of `feature_intensity` values. Scan-level assignment quality, m/z, RT and
geometry are identical.

## Review findings vs this dataset

| Review item | Active here? | Observed effect |
|---|---|---|
| Rust template/manifest path escape | No unsafe manifest fields | None |
| Go OpenMS output path containment | Normal manifest paths | None |
| Zero RT tolerance / non-finite values | Defaults 10 ppm, 30 s | None |
| featureXML subordinate features | 0 of 59 baseline files contain `<subordinate>` | None |
| Reference assignment semantics | No external reference table; pre/post comparison uses the fixed harness | Jaccard 1.0 |
| Reference scan-key normalization | No external reference table | Comparison still Jaccard 1.0 |
| Vue stale responses | UI only | No effect on results |
| Rust `ms2_assigned` | `ambiguous = 0` in all 59 samples | Counts unchanged |
| Empty assignment CSV schema | All 59 assignment tables are non-empty | None |
| Go job snapshots | Orchestration only | No effect on results |

The only review change that touches the comparison result is the fixed
comparison harness itself; the underlying assignment tables are unchanged.

## Artifacts

```text
work/full-c18/engine-batch-baseline-001/          pre-review run
work/full-c18/engine-batch-post-review-001/       post-review run, same features
work/full-c18/engine-batch-native-full-001/       full native pipeline output
work/full-c18/api-native-full-001/                native OpenMS featureXML
work/full-c18/compare-pre-post-review/            pre/post comparison summary
work/full-c18/compare-pre-native-full/            pre/native comparison summary
work/full-c18/post-review-sample-qc01/            single-sample byte-identical check
```

## Scope and limitations

- The raw→mzML conversion was not rerun successfully on this Mac: the existing
  mzML came from the same raw directory and was checked against the conversion
  records. Both Docker vendor converters crashed under amd64 emulation on this
  Apple Silicon machine.
- Vendor RAW conversion remains an external step; the native OpenMS bundle
  consumes mzML.
- The pre/post Rust comparison reuses the same baseline featureXML, which
  isolates engine changes from OpenMS output differences.
- The full native run validates the packaged OpenMS path end-to-end; it does not
  include an external reference table or compound identity/FDR analysis.
- The dataset has no ambiguous ties; the `ms2_assigned` semantics fix therefore
  has no numerical effect here. Synthetic tests cover the ambiguous case.
