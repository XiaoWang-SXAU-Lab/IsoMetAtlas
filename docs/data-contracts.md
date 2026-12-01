# Data contracts

## 0. Vendor RAW conversion (external, user-provided)

The product consumes **mzML**, not vendor RAW. Users convert with their own
licensed tools (ProteoWizard msconvert, ThermoRawFileParser, Waters Symphony /
Data Connect, Bruker tools, etc.). Conversion is **not packaged**.

Recommended conversion policy (advice only):

- DDA: centroid with `peakPicking vendor msLevel=1-` when available;
- Waters: vendor peak picking is often unavailable; CWT or vendor-processed
  data may be required;
- Bruker TDF is already centroided; `peakPicking vendor` is rejected;
- DIA: msconvert is a format converter, not a vendor-equivalent deconvolution
  engine. Waters MSE/HDMSE/SONAR require vendor processing or DIA-specific
  tools.

Each mzML input should record:

- vendor and acquisition mode (DDA/DIA);
- converter name/version and centroiding method;
- RT unit (seconds);
- whether vendor processing was applied;
- any conversion warnings or missing MS2 metadata.

The product should reject or flag ambiguous inputs rather than guess.

## 1. Input: mzML

Required per sample:

- centroided MS1 spectra (`centroid spectrum`);
- MS2 spectra with `precursor → selectedIon` m/z and, where available, charge;
- scan start time in seconds;
- polarity;
- stable file identity (path + SHA-256).

Not accepted for the runtime path:

- MGF as the MS2 source;
- vendor RAW (convert to mzML outside the product);
- group-level MS2 pooling across samples.

The demo files are Thermo Orbitrap, negative mode, centroided mzML with zlib
compression and 64-bit arrays.

## 2. Sample manifest

```json
{
  "id": "Mock",
  "role": "mock",
  "file": "Mock/soybean-C12-leaf-1.mzML",
  "path": "D:/.../Mock/soybean-C12-leaf-1.mzML",
  "bytes": 64000000,
  "sha256": "..."
}
```

Roles are descriptive labels, not truth: `blank`, `label`, `mock`, `qc`,
`standard`, `unknown`.

Role rules:

- `blank`: run feature detection, but exclude from RT alignment anchors and
  biological consensus; keep as a separate blank-filter layer.
- `qc`: preferred alignment reference.
- `label` / `mock` / `unknown`: biological samples; align to QC and link.
- If a non-reference alignment produces an implausible transformation (large
  slope/intercept with few anchors), flag it and fall back to identity rather
  than silently applying it.

Path safety:

- `polarity` and `normalized_id` are single path components: they must not
  contain `/`, `\`, `:`, NUL, `.` or `..`.
- `features_template` is relative to the features root and uses `/` separators;
  backslashes, absolute paths, drive-qualified paths, UNC paths and `..`
  components are rejected.
- The expanded feature path must resolve inside the features root (including
  through existing symlinks), and the final assignment/Parquet/summary paths
  must resolve inside the run output root.
- Two samples that map to the same output path (compared case-insensitively for
  Windows) are rejected before any output is written.

## 3. OpenMS outputs

| Artifact | Producer | Meaning |
|---|---|---|
| `features/<sample>.featureXML` | FeatureFinderMetabo | per-sample MS1 features |
| `aligned/<sample>.featureXML` | MapAlignerPoseClustering | RT-aligned features |
| `aligned/trafo/*.trafoXML` | MapAlignerPoseClustering | transformation audit |
| `consensus.consensusXML` | FeatureLinkerUnlabeledKD | cross-sample feature groups |
| `exports/consensus.tsv` | TextExporter | inspectable consensus table |
| `exports/consensus.parquet` | FileConverter (optional) | typed columnar export |

## 4. Feature table (logical schema)

| Column | Type | Notes |
|---|---|---|
| `feature_id` | string | stable within a run |
| `sample_id` | string | input sample |
| `mz` | float64 | feature m/z |
| `rt_seconds` | float64 | raw RT in seconds (not aligned) |
| `charge` | int | 0/unknown allowed |
| `intensity` | float64 | OpenMS intensity; define whether apex/area |
| `quality` | string | OpenMS/algorithm quality fields |
| `source_run` | string | run_id |
| `source_file` | string | mzML path/hash |

No column named `compound` or `identity`.

## 5. MS2 assignment table (M2)

One row per **MS2 scan** (or per MS2-feature candidate, with a unique row id):

| Column | Type | Notes |
|---|---|---|
| `ms2_id` | string | `<sample_id>|scan=<mzML scan index>` |
| `sample_id` | string | same run as the feature |
| `ms2_scan_index` | uint64 | 0-based mzML spectrum index |
| `ms2_rt_seconds` | float64 | scan RT |
| `precursor_mz` | float64 or null | `precursor.selectedIon`; isolation target is a flagged fallback |
| `precursor_charge` | int or null | unknown allowed |
| `precursor_source` | string | `selected_ion`, `isolation_target`, or `none` |
| `isolation_lower` / `isolation_upper` / `isolation_target` | float64 or null | audit only |
| `feature_id` | string or null | null = `no_feature` / `no_precursor` |
| `feature_mz` / `feature_rt_seconds` | float64 or null | candidate feature |
| `feature_intensity` / `feature_charge` | float64 / int or null | candidate feature |
| `mz_error_ppm` | float64 or null | absolute ppm; the candidate window is `mz_tol_ppm` |
| `rt_error_seconds` | float64 or null | absolute feature apex vs MS2 scan |
| `assignment_score` | float64 or null | `(mz_ppm/mz_tol)^2 + (rt_s/rt_tol)^2`; lower is better |
| `candidate_rank` | uint64 | 1 = best; rows with no candidate use 0 |
| `candidate_count` | uint64 | number of candidates before `--only-best` |
| `best_owner` | bool | true only for the single best candidate of a scan |
| `assignment_quality` | string | `unique`, `shared_best_owner`, `shared_non_owner`, `ambiguous`, `no_feature`, `no_precursor` |
| `charge_match` | bool or null | null when either charge is unknown |
| `mz_tol_ppm` / `rt_tol_seconds` | float64 | tolerances recorded on every row |
| `engine_version` | string | Rust engine version |

Batch runs add:

| Artifact | Content |
|---|---|
| `batch-summary.json` | run status, totals, breakdowns by polarity/role/group, per-sample result |
| `batch-summary-samples.csv` | one row per sample, including failures |
| `assignments/<polarity>/<sample>.assignments.csv` | inspectable table |
| `assignments/<polarity>/<sample>.assignments.parquet` | Arrow/Parquet typed table |
| `summaries/<polarity>/<sample>.summary.json` | per-sample counts and tolerances |

Feature IDs are not stable across feature tables or tools. Cross-run and
cross-tool comparison must use the MS2 scan key (`ms2_id`) and, for feature
identity, m/z/RT geometry, not `feature_id` equality.

Rules:

- association happens **per sample, before feature filtering/normalization**;
- one MS2 may have multiple candidate features, but only one `best_owner` per
  spectrum unless ties are explicitly marked ambiguous;
- `ms2_assigned` counts scans with exactly one `best_owner`
  (`unique + shared_best_owner`); `ambiguous` scans have no owner and are
  counted separately, never in `ms2_assigned`;
- `rt_tol_seconds = 0` means exact RT match; `mz_tol_ppm` must be finite and
  greater than 0, and `rt_tol_seconds` must be finite and >= 0;
- MS2-only spectra are retained, never silently dropped;
- the same MS2 must not be counted twice as independent evidence.

## 6. Run manifest

```json
{
  "project": "IsoMetAtlas",
  "run_id": "openms-demo-001",
  "status": "succeeded",
  "created_at": "...",
  "openms": {"image": "...", "image_id": "sha256:..."},
  "inputs": [{"id": "Mock", "path": "...", "bytes": 0, "sha256": "..."}],
  "code": [{"path": "scripts/openms_preprocess.py", "sha256": "..."}],
  "steps": [{"step": "featurefinder-Mock", "command": [], "exit_code": 0, "elapsed_seconds": 0}],
  "outputs": [{"path": "...", "bytes": 0, "sha256": "..."}],
  "notes": []
}
```

## 7. Immutability

- A completed run directory is never overwritten.
- Re-running with different parameters uses a new `run_id`.
- `work/` is gitignored; artifacts live on disk/object storage.
- Failed runs are kept with `STATUS=failed` and partial outputs.
