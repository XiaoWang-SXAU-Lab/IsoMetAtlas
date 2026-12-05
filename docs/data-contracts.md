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

## 6. Isotope and MS2 mirror evidence (prototype)

`imat-engine isotope` reads an OpenMS `TextExporter` consensus TSV and writes:

| Artifact | Content |
|---|---|
| `isotopes.csv` | one row per consensus feature with `chain_id`, `chain_start_index`, `isotope_index`, `parent_index`, `shift_n`, `charge_used`, mass/RT errors, intensity ratio, score, `cooccurrence_samples` and `relationship_evidence` (`coobserved`, `cross_group_only`, `no_cooccurrence`, `no_signal`, or `chain_start`) |
| `light-heavy-pairs.csv` | C12/C13 candidates with `n_13c`, mass/RT errors, group fractions/medians/enrichment, rank, status, `evidence_class`, flags and light relationship provenance (`light_is_chain_start`, `light_relationship_evidence`, `light_cooccurrence_samples`) |
| `light-heavy-pairs-clean.csv` | the `evidence_class=clean` subset |
| `monoisotopic-features.csv` | chain-start features plus unresolved isotope children, with `monoisotopic_status`, `relationship_evidence`, chain length/child count, C12/C13 fractions and per-sample intensities |
| `monoisotopic-samples.csv` | sample index/filename/group mapping used by the monoisotopic table |
| `isotope-summary.json` | feature/chain/pair/monoisotopic counts, including `unresolved_light_candidates`, and the options used |

`imat-engine ms2-mirror` joins a pair table to `best_owner` rows in the
per-sample assignment tables and writes:

| Column | Meaning |
|---|---|
| `pair_evidence_class` / `pair_status` / `pair_flags` | copied from the isotope pair table |
| `pair_charge_used` | precursor charge hypothesis carried from the pair table |
| `light_is_chain_start` / `light_relationship_evidence` / `light_cooccurrence_samples` | unresolved-light provenance carried into mirror output |
| `ms2_status` | `supported`, `supported_ambiguous`, `supported_hypothesis_ambiguous`, `weak`, `rejected` or `no_ms2` |
| `ms2_best_shift_charge` | fragment charge used for the best shifted match |
| `ms2_best_cosine` / `ms2_best_unshifted_cosine` | cosine before/after applying the label shift |
| `ms2_best_matched_fraction` | matched light fragments divided by the smaller spectrum peak count |
| `ms2_best_delta` | shifted minus unshifted cosine |
| `ms2_support_sample_pairs` / `ms2_sample_pairs` | sample pairs passing support / compared |
| `ms2_light_sample` / `ms2_heavy_sample` | sample names for the best match |
| `ms2_light_scan` / `ms2_heavy_scan` | mzML scan indices for the best match |
| `ms2_light_peaks` / `ms2_heavy_peaks` | peaks retained per spectrum |

Mirror runs also write `light-heavy-pairs-ms2-supported.csv`,
`light-heavy-pairs-ms2-ambiguous.csv` and
`light-heavy-pairs-ms2-hypothesis-ambiguous.csv` for review workflows; these
are filtered views of the main table, not new evidence. `ms2-mirror-summary.json`
records `pairs_with_ms2`, `scans_requested`, `scans_found`,
`samples_without_assignments`, `ms2_files_missing` and
`spectra_read_failures`, so missing input is distinguishable from a completed
zero-cosine comparison.

Rules:

- `evidence_class=clean` is a conservative isotope-pair candidate class, not an
  identity;
- `ms2_status=supported` is orthogonal candidate evidence, not identity or FDR;
- a completed comparison with zero shifted cosine is `rejected`, not `no_ms2`;
  `no_ms2` means no valid light/heavy scan pair was available;
- `supported_ambiguous` means more than one distinct heavy feature for the same
  light feature passes the mirror thresholds; it must not be collapsed to one
  owner;
- `supported_hypothesis_ambiguous` means one heavy feature has multiple
  supported `n_13c`/charge hypotheses; it is unresolved, not a distinct heavy;
- `no_ms2` is an evidence gap, not a negative chemical result;
- output directories are new or empty; a rerun uses a new directory.

## 7. Feature-network evidence (prototype)

`imat-engine feature-network` reads an OpenMS consensus TSV and relation
dictionaries. Adduct files use `annotation,mass_offset,charge`; neutral-loss
files use `annotation,mass`. The source dictionaries are
`configs/relations/adducts-negative.csv`, `adducts-positive.csv` and
`neutral-losses.csv`.

It writes:

| Artifact | Content |
|---|---|
| `network-nodes.csv` | one row per consensus feature: `feature_index`, `mz`, `rt_seconds`, `charge`, C12/C13 presence fractions, median intensity, isotope chain/parent fields, `component_id`, `component_size`, `representative`, `representative_reason`, recurrent-cluster fields |
| `network-edges.csv` | relationship hypotheses: `from`, `to`, `kind` (`isotope`/`adduct`/`isf`/`recurrent`), `annotation`, m/z/RT errors, `correlation`, `shared_samples`, `cooccurrence_fraction`, `intensity_ratio`, `status` (`strong`/`candidate`/`unresolved`/`recurrent`), `core_edge`, `component_id` |
| `network-components.csv` | de-duplication groups: `component_id`, `member_count`, `member_indices`, representative feature/mz/RT/reason, RT/m/z span, `edge_types` |
| `recurrent-ion-clusters.csv` | same-m/z/different-RT clusters; `feature_indices` is a semicolon list and **must not** be treated as a molecule group |
| `network-summary.json` | counts by kind/status, `core_edges`, `dedup_groups`, `dedup_features`, recurrent counts and exact options |

Rules:

- nodes are consensus features; `feature_index` is the consensus row index, not
  a stable cross-run identifier;
- `core_edge=true` means the edge was used for component construction;
- components use only strong, consistent natural-isotope edges and strong
  adduct edges satisfying all-pair neutral-mass compatibility, distinct adduct
  roles and the RT span limit;
- strong ISF edges are context only and never merge features;
- recurrent-ion edges/clusters are flagged for de-duplication review but never
  merged into a molecule component;
- `network-components.csv` is the de-duplication table: one representative and
  a member list per group;
- a `strong` edge with `core_edge=false` failed a core consistency rule and must
  remain context, not a molecule claim;
- `status=candidate`/`unresolved` are hypotheses; `isolation of candidates is
  not identity, FDR or library validation.

### 7.1 Filtered consensus view (2026-12-06)

`scripts/filter_consensus.py` reads an OpenMS `TextExporter` consensus TSV and
blank-sample featureXML files, and writes a filtered view plus audit evidence:

| Artifact | Content |
|---|---|
| `filtered-consensus.tsv` | same comment/`#CONSENSUS` header/`MAP` lines, with only passing `CONSENSUS` rows |
| `filter-audit.csv` | one row per valid input feature: input/output index, C12/C13/labeled-group/biological/QC fractions, median intensity, blank fraction/max/ratio, pass flags |
| `filter-summary.json` | exact options, sample counts, thresholds, drop counts, input/output SHA-256 |

Rules:

- the filter is opt-in; with no thresholds the table is unchanged, apart from
  the audit/metadata outputs;
- `input_feature_index` is the engine's consensus feature index;
  `output_feature_index` is the row index in the filtered TSV, not a stable
  cross-run identifier;
- blank matching compares `mz_cf`/`rt_cf` with top-level blank featureXML
  features within the selected ppm/RT tolerances and counts only intensity > 0;
  subordinate features are ignored;
- `labeled_group_fraction` is `max(C12 fraction, C13 fraction)`. Use it for
  light/heavy data; a C12-only filter removes genuine C13 partners;
- malformed consensus rows are preserved and counted in `invalid_rows`;
- the filter is candidate-evidence preprocessing, not identity, FDR or
  library-admission validation.

## 8. Run manifest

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

## 9. Immutability

- A completed run directory is never overwritten.
- Re-running with different parameters uses a new `run_id`.
- `work/` is gitignored; artifacts live on disk/object storage.
- Failed runs are kept with `STATUS=failed` and partial outputs.
