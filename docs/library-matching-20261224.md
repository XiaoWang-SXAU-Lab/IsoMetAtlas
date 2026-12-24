# Rust library matching — MVP (2026-12-24)

Status: **library matching, curation/export, TDC q-value/RT-model annotation
and versioned multi-run releases implemented and tested (2026-12-24).**
Candidates are precursor + MS2 cosine evidence against canonical library
tables plus explicit calibration annotations; they are not identity
confirmation, not independently validated FDR, not retention-time prediction
and not library admission.

## CLI

```bash
imat-engine library-match \
  --consensus <run>/consensus/neg.tsv \
  --spectra libraries/mona-tidymass/library-spectra.tsv \
  --compounds libraries/kegg-gmx-ms1-tidymass/library-compounds.tsv \
  --assignments-dir <run>/associate/assignments \
  --work-root <project-data-dir> \
  --out-dir <run>/library/neg \
  --polarity neg \
  --precursor-tol-ppm 10 \
  --fragment-tol-ppm 20 \
  --min-cosine 0.5 \
  --min-matched-fraction 0.1 \
  --top-candidates 5 --top-compounds 3 \
  [--rt-model <release>/rt-model.tsv]
```

Defaults: polarity `neg`; tolerances 10 ppm precursor / 20 ppm fragment;
assignment match 10 ppm m/z + 5 s RT; up to 2 MS2 scans per feature; top 100
peaks per observed spectrum; predicted/in-silico spectra excluded; features
without observed MS2 excluded unless `--include-no-ms2`.

## Inputs

- `library-spectra.tsv`: canonical MS2 table (`docs/spectral-library-schema.md`);
  tab-delimited CSV parser (quoted fields supported). Required columns:
  spectrum id/source/compound, polarity, precursor or exact_mass+adduct, peaks.
- `library-compounds.tsv`: optional canonical MS1 table
  (`docs/compound-library-schema.md`). `average` masses skipped; non-monoisotopic
  masses are flagged.
- OpenMS `consensus.tsv`: feature m/z/RT/sample intensities (same parser as
  isotope pairing/network). Sample groups come from the MAP filenames
  (`c12` → light, `c13` → heavy, `qc`, `bk`/`blank`, `is`).
- `assignments/`: Rust associate-batch assignment CSVs used to map a feature to
  observed MS2 scan indices by m/z + RT geometry; `--work-root` resolves the
  sample mzML files for fragment peak extraction.

## Outputs (inside `out_dir`)

| File | Content |
|---|---|
| `library-candidates.csv` | top `--top-candidates` library spectra per query feature that has an observed MS2 scan (or all precursor-matched when `--include-no-ms2`) |
| `library-compounds-candidates.csv` | top `--top-compounds` MS1 compound-ion candidates per feature (exact neutral mass + recognized adduct, polarity-specific adduct list) |
| `library-fdr-calibration.csv` | feature-level target-decoy competition calibration table (`score_threshold, targets, decoys, total_features, estimated_fdr, qvalue_running_min`) |
| `library-match-summary.json` | schema 1.2: engine versions, input paths, options, counts/skips, `fdr` counts, `rt` counts and limit notes |

Candidate key columns: `feature_index`, `query_mz`, `query_rt_seconds`,
`query_sample`, `query_polarity`, `observed_scans`, `observed_peaks`,
`library_spectrum_id`, `library_source`, `library_compound_id`,
`compound_name`, `formula`, `inchikey`, `library_adduct`,
`library_precursor_mz`, `library_precursor_source`, `precursor_error_ppm`,
`library_spectrum_type`, `collision_energy`, `instrument`, `cosine`,
`matched_fraction`, `matched_peaks`, `decoy_cosine`, `score_margin`, `status`,
`flags`, `c12_intensity`, `c13_intensity`, `qc_intensity`, `max_intensity`,
`library_license`, `tdc_outcome`, `fdr_qvalue`, `rt_reference_seconds`,
`rt_error_seconds`, `rt_tolerance_seconds`, `rt_status`.

Compound rows additionally carry `rt_reference_seconds`, `rt_error_seconds`,
`rt_tolerance_seconds`, `rt_status`. `tdc_outcome` is `target`, `decoy` or
`no_ms2`; `fdr_qvalue` is set only for target winners. `rt_status` is
`rt_consistent`, `rt_outlier` or `no_rt_model`.

Status thresholds:
- `ms2_supported`: cosine ≥ `--min-cosine` and matched fraction ≥
  `--min-matched-fraction`;
- `ms2_weak`: cosine ≥ 0.6 × `--min-cosine` but below full thresholds;
- `ms2_rejected`: below weak threshold;
- `no_ms2`: no observed MS2 scan assigned to the query feature (only emitted
  with `--include-no-ms2`).

`matched_fraction = matched_peaks / min(observed_peaks, library_peaks)`.
Cosine uses sqrt-intensity greedy one-to-one matching within the fragment ppm
tolerance. The decoy cosine is computed against the same spectrum's fragments
shifted by +2.501234 Da.

### TDC q-values and RT-model annotation (2026-12-24)

- **Target-decoy competition (TDC)**: for each feature with observed MS2
  scans, the best target cosine across all precursor-matched library spectra
  is compared with the best shifted-fragment decoy cosine across the same
  candidate set. A tie goes to decoy (conservative). Features where target
  wins are target features; otherwise decoy features. At each descending
  score threshold: `estimated_fdr = (decoys + 1) / max(targets, 1)` capped at 1.
  Target q-values are `min_{threshold <= score} FDR(threshold)` (suffix
  minimum). All thresholds are written to `library-fdr-calibration.csv`;
  summary reports target/decoy feature counts and q-value counts at ≤0.01,
  ≤0.05, ≤0.10, ≤0.20. Candidate rows retain their non-target rows with
  `tdc_outcome=decoy` and empty `fdr_qvalue`.
  **Boundary**: this is an empirical feature-level TDC estimate against
  deterministic shifted-fragment decoys; it is not an independently validated
  or proteomics-style calibrated FDR, and decoy exchangeability is assumed.
- **RT model**: `--rt-model <tsv>` reads
  `key_type, key, adduct, polarity, rt_model_seconds, rt_tolerance_seconds,
  rt_model_n, rt_model_mad_seconds`. Lookup for spectrum rows is by
  `library_spectrum_id` + adduct + polarity, falling back to `compound_id` +
  adduct + polarity; compound rows use `compound_id` + adduct + polarity.
  When matched: `rt_reference_seconds = rt_model_seconds`,
  `rt_error_seconds = query_rt_seconds - reference`, and status is
  `rt_consistent` when `|error| <= tolerance` else `rt_outlier`. Without a
  matching model entry status is `no_rt_model`; no penalty is invented and
  ranking remains cosine-driven. Summary records selected RT model, entry
  count and evaluated/consistent/outlier row counts.
  **Boundary**: RT annotation compares observed feature RT with a supplied
  model; it does not predict RT or calibrate LC drift by itself.

## Precursor handling (no guessing)

- If the spectrum has a finite positive `precursor_mz`, it is used with
  `library_precursor_source` = its `precursor_mz_type` (or `library` if empty).
- Else if `exact_mass` and a recognized `adduct` are present, the precursor is
  calculated (`calculated_from_adduct`) using common 1:1/2:1 adducts
  (`[M+H]+`, `[M+Na]+`, `[M+K]+`, `[M+NH4]+`, `[M-H]-`, `[M+FA-H]-`/`[M+HCOO]-`,
  `[M+Cl]-`, `[M+CH3COO]-`, `[M+Na-2H]-`, `[M+H2O-H]-`, `[M+2H]2+`, ...).
- Otherwise the spectrum is skipped and counted in
  `skipped_missing_precursor`; no adduct is invented.

Predicted/in-silico spectra are skipped unless `--include-predicted`; spectra
with <3 valid peaks are skipped; polarity mismatch is skipped unless
`--polarity both`.

## Go API / job

Standalone: `POST /api/jobs` with `kind:"library_match"` and the CLI paths
(`consensus`, `spectra`, optional `compounds`, `assignments_dir`, `work_root`,
`out_dir`, plus options). Run-scoped convenience endpoint:

```http
POST /api/runs/{id}/library-match
{
  "spectra": "/path/to/library-spectra.tsv",
  "compounds": "/path/to/library-compounds.tsv",
  "polarity": "neg",
  "top_candidates": 5,
  "top_compounds": 3
}
```

The run endpoint fills `consensus` = `<run>/consensus/<polarity>.tsv`,
`assignments_dir` = `<run>/associate/assignments`, `work_root` = project data
dir, and `out_dir` = `<run>/library/<polarity>`; it returns the created
`library_match` job (201). Candidate/summary files are then available through
the standard `/api/jobs/{id}/tables` + `/table` endpoints (CSV) and as job
artifacts.

## Real smoke (4-run native project)

Libraries exported from the legacy tidymass objects into the local cache (not
in the repository): `~/Library/Caches/IsoMetAtlas/libraries/mona-tidymass`
(5,000 MoNA spectra, 14 MB) and `kegg-gmx-ms1-tidymass` (1,308 compounds).

Run on the native 4-run project (`run-20261224-073708-e5e`):
- 62,287 consensus features; 2,958 with observed MS2; 1,987 usable negative
  MoNA spectra (3,924 compound ions from KEGG gmx with 3 negative adducts);
- 1,186 precursor-matched feature/spectrum pairs tested; 833 emitted candidate
  rows (454 `ms2_supported`, 127 `ms2_weak`, 252 `ms2_rejected`); 315 features
  with candidates;
- 9,718 compound-ion candidates across 6,556 features (top 3 per feature);
- runtime ~2 s; `library-match-summary.json` in `<run>/library/neg/`.

## Curation, review and auditable library export (2026-12-24)

Library match candidates can be reviewed per run and polarity, then exported
as a ¹³C library TSV with a hashed manifest.

### Backend

- `--library-dir` / `ISOMETATLAS_LIBRARY_DIR` scans immediate subfolders for
  canonical `library-spectra.tsv` / `library-compounds.tsv` files.
  `GET /api/libraries` returns the catalog (`id`, `name`, `spectra_path`,
  `compounds_path`, `has_spectra`, `has_compounds`).
- Reviews are persisted in the `library_reviews` table (SQLite/PostgreSQL
  upsert keyed by `run_id, polarity, candidate_key`):
  - spectrum candidate key: `spectrum:<feature_index>:<library_spectrum_id>`
  - compound candidate key: `compound:<feature_index>:<compound_id>:<adduct>`
  - decisions: `accepted`, `rejected`, `deferred`; free-text note (≤2000
    chars), reviewer label (default `local`) and `updated_at`.
- Endpoints:
  - `GET /api/runs/{id}/library-candidates?polarity=&type=spectrum|compound&status=&decision=&q=&offset=&limit=`
    reads the latest succeeded `library_match` job for the run/polarity, joins
    persisted decisions, supports exact status / decision filters and a
    case-insensitive substring query over compound name, library ids, sample
    and feature index; returns rows, total, decision/status counts and paging.
  - `GET /api/runs/{id}/curation?polarity=` lists reviews.
  - `PUT /api/runs/{id}/curation` upserts one review (`polarity`,
    `candidate_type`, `feature_index`, `library_spectrum_id` or
    `compound_id`+`adduct`, `compound_name`, `decision`, `note`, `reviewer`);
    invalid shapes return 400.
  - `POST /api/runs/{id}/library-export` with `{"polarity":"neg"}` exports all
    currently `accepted` reviews for the run/polarity to
    `<run>/exports/library-export-<export-id>/` (rejected/deferred are not
    included; 400 if no entries are accepted). Response includes `export_id`,
    paths, accepted/rows counts and `download_path`.
  - `GET /api/runs/{id}/library-export/{export_id}/download` downloads
    `library-entries.tsv` as an attachment.
- Export columns (tab-separated, header row):
  `run_id, project_id, polarity, export_id, exported_at, decision, reviewer,
  note, candidate_type, candidate_key, feature_index, query_mz,
  query_rt_seconds, query_sample, library_spectrum_id, library_source,
  compound_id, compound_name, formula, inchikey, adduct, library_precursor_mz,
  precursor_error_ppm, cosine, matched_fraction, matched_peaks, decoy_cosine,
  score_margin, status, flags, tdc_outcome, fdr_qvalue,
  rt_reference_seconds, rt_error_seconds, rt_tolerance_seconds, rt_status,
  theoretical_mz, mz_error_ppm, license` (39 columns).
  Missing candidate rows (e.g. a review saved against a non-existent
  candidate key) are still exported with `candidate_row_missing` appended to
  `flags` instead of silently dropped.
- `library-export.json` manifest: schema version, export/run/project ids,
  polarity, generated timestamp, source job id/out_dir, accepted/rejected/
  deferred/total review counts, rows written, `library-entries.tsv` bytes +
  SHA-256, column list and explicit limitations notes (curated evidence, not
  identity confirmation or calibrated FDR; library licence/redistribution
  fields travel with rows).

### Frontend (`web/src/backend/LiveLibraryReview.vue`)

Embedded below the live results and evidence browsers on the selected run:

- library match job card: polarity select, catalog/manual library-path start
  form when no job exists, progress polling, failed/cancelled status with
  retry (fresh output directory), succeeded job metadata;
- candidate review queue: `MS2 spectrum candidates` / `MS1 compound
  candidates` tabs, status + decision filters, substring search, pagination
  (50/page), decision counts, accept/reject/defer buttons with per-row note
  input and reviewer name, persisted through `PUT /curation`;
- auditable export card: accepted/rejected/deferred totals, export button,
  resulting export id/counts, manifest path and TSV download link;
- responsive layout: page-level width stays within the viewport at 390 px;
  the wide candidate table scrolls inside its own wrapper.

### Verified

- Go tests: `TestLibraryCatalog`, `TestListLibraryCandidatesAndReviews`,
  `TestSaveLibraryReviewValidation`, `TestExportRunLibrary`; API pipeline
  test covers `/api/libraries`, candidate listing/filtering, accept/reject
  endpoints, export + attachment download; PostgreSQL store integration test
  covers `library_reviews` upsert/list when run with a database URL.
- Browser QA on the real native run with cached MoNA/KEGG-gmx libraries:
  833 spectrum candidates / 9,718 compound candidates loaded; accepted
  `2-DEOXY-D-GLUCOSE` (cosine 0.581, `ms2_supported`) and
  `5-Hydroxy-L-tryptophan` (`ms1_exact_mass`); accepted filter returned the
  persisted row; both exported to a TSV (2 rows, licence/provenance
  fields present) and downloaded; reload preserved decisions; 0 console/page
  errors; 390 px viewport `scrollWidth == 390`, table scrolled inside a
  250 px wrapper. QA decisions/export were cleaned from the demo database
  afterwards, leaving the run's candidates pending.
- Re-ran the real native library match with schema 1.2 (FDR/RT columns) on
  `run-20261224-073708-e5e`: 833 candidates / 9,718 compound candidates
  preserved; TDC calibration: 292 target features, 23 decoy features, 292
  target features at q ≤ 0.01/0.05/0.10/0.20, min q = 0.003425 (1/292),
  all-inclusive empirical FDR = 23 decoys → (23+1)/292 = 0.0822; 291
  calibration threshold rows (+ header); date: 2026-12-24.

## Multi-run merge and versioned library release (2026-12-24)

A release merges accepted candidates across selected succeeded runs into an
immutable version directory under `<data-dir>/library-releases/<release-id>/`:

```text
library-release-entries.tsv   merged entries (33 columns, tab-separated)
rt-model.tsv                  release RT model rows (header even if empty)
library-release.json          manifest: counts, source runs, merge policy,
                              file bytes + SHA-256, limitations
```

### API

- `GET /api/library-releases/sources` — succeeded runs with at least one
  accepted review (`run_id, project_id, project_name, accepted_reviews,
  rejected_reviews, deferred_reviews, accepted_by_polarity`).
- `POST /api/library-releases` — body
  `{run_ids?, name?, version?, created_by?, min_rt_model_observations?}`.
  `run_ids` omitted/empty selects all runs with accepted reviews; explicit
  `run_ids` require every listed run to have accepted candidates. Version is
  auto `vN` (first unused) when empty, or validated against
  `[A-Za-z0-9][A-Za-z0-9._-]{0,63}`; duplicate versions return 409. Name and
  creator default sensibly; `min_rt_model_observations` defaults 2 (1–100).
  Returns 201 with counts, paths, SHA-256 hashes and download paths.
- `GET /api/library-releases` — newest first list.
- `GET /api/library-releases/{id}` — one release record.
- `GET /api/library-releases/{id}/download` — merged entries TSV attachment.
- `GET /api/library-releases/{id}/rt-model` — RT model TSV attachment.
- `GET /api/library-releases/{id}/manifest` — manifest JSON attachment.

### Merge & RT model policy

- **Spectrum identity**: `polarity + library_spectrum_id`;
  **compound identity**: `polarity + compound_id + adduct`.
- Each merged entry aggregates:
  `n_runs` (distinct runs), `n_acceptances` (all accepted review instances,
  including multiple features in one run), `run_ids`, `statuses`,
  `tdc_outcomes`, `rt_statuses`, median query m/z and RT, RT MAD,
  precursor-error median, cosine median/max, matched-fraction median,
  minimum `fdr_qvalue`, per-entry RT model fields, unique reviewers, notes
  prefixed with `run_id/reviewer`, flags, and library provenance/licence.
- Rejected and deferred reviews never enter a release. If an accepted review
  has no candidate row in the latest succeeded library job (legacy or manual
  review), it is still included with `candidate_row_missing` and empty score
  columns.
- Release entry columns (33):
  `release_id, release_version, entry_type, entry_key, polarity, compound_id,
  compound_name, library_spectrum_id, adduct, formula, inchikey,
  library_source, license, n_runs, n_acceptances, run_ids, statuses,
  tdc_outcomes, rt_statuses, query_mz_median, query_rt_seconds_median,
  query_rt_seconds_mad, precursor_error_ppm_median, cosine_median, cosine_max,
  matched_fraction_median, fdr_qvalue_min, rt_model_seconds,
  rt_model_tolerance_seconds, rt_model_n, reviewers, notes, flags`.
- **RT model rows** are emitted only when an entry has at least
  `min_rt_model_observations` distinct accepted runs with observed RT. For each
  run, the median observed RT is taken; across runs the model center is the
  median and MAD is the median absolute deviation. Tolerance is
  `max(30 s, 3 * 1.4826 * MAD)`. Model file columns:
  `key_type, key, adduct, polarity, rt_model_seconds, rt_tolerance_seconds,
  rt_model_n, rt_model_mad_seconds`; spectrum rows use key type
  `library_spectrum_id`, compound rows use `compound_id`.
  **Boundary**: the model is only as transferable as the LC method/polarity
  represented by the observed runs; a single-run model (explicit min=1) is
  in-sample consistency, not cross-run prediction.
- Releases are immutable: creating later versions never changes old
  directories, files, hashes or stored manifests. Source store tables:
  `library_releases` (SQLite/PostgreSQL); files stay in the local data
  directory. A failed save cleans up the new directory.
- **Connecting the model to matching**: pass a release's `rt_model_path` as
  `rt_model` to `POST /api/runs/{id}/library-match` or as `--rt-model` to the
  CLI. The live library review start form lists releases with RT model rows
  and passes the selected path.

### Frontend (`LiveLibraryRelease.vue`)

Rendered as a page-wide section on `#/backend` below the project/run layout:

- source-run checklist showing project, run id and accepted counts by
  polarity (default selects all available); name/version/created-by/min RT
  observations fields; Publish release button;
- published version cards with version badge, name, run list, counts
  (entries, MS2/compound, runs, accepted, RT model rows), SHA-256 snippets,
  Entries/RT-model/Manifest download links, and an explicit note when no RT
  model rows were emitted;
- refresh button reloads sources and release list.

### Verified

- Go: `TestLibraryReleaseSourcesAndMergedExport` covers multi-run merge (same
  spectrum accepted in 2 runs, 3 acceptances, duplicate notes), compound
  retention, median/MAD RT model tolerance, manifest SHA-256/counts,
  immutable old version, version auto/custom/duplicate/invalid validation,
  empty/failed runs and download metadata.
  `TestLibraryReleaseVersioningAndValidation` covers release listing and
  lookup; API test covers sources, create release, entries/RT-model/manifest
  downloads, list/get and duplicate/invalid/missing error codes.
- Rust: 63 tests including TDC suffix-minimum q-values, conservative tie
  policy, RT model reader/validation and tolerance evaluation.
- Real API release QA on the demo run: accepted 2 candidates, published v1
  (auto) and `qa-v2`; 2 entries, 33 columns; RT model with `min_rt_model_observations=1` produced 2
  rows (spectrum 52.81 s, compound 103.59 s, tolerance 30 s); downloaded
  entries/RT-model/manifest; entries immutable across subsequent release;
  reload persisted both cards; 0 console/page errors; 390 px page
  `scrollWidth == 390`, release grid single column.
- Real RT-model application: ran `imat-engine library-match --rt-model
  <release rt-model.tsv>` on the real native run; summary reported 2 model
  entries and 3 evaluated rows (1 spectrum feature 82 / 2 compound candidates),
  all `rt_consistent` with error 0 s; remaining rows `no_rt_model`.
  QA reviews/releases were removed from the demo database and data-dir after
  verification; calibrated candidate files (`library/neg` schema 1.2) remain
  on the demo run, with prior output preserved in `library/neg-v1-evidence/`.

## Limits / next

- TDC q-values are an empirical target-decoy estimate against
  shifted-fragment decoys (decoy wins ties), not independently validated FDR
  or identity confirmation; no spectral quality model yet.
- RT model is an empirical observed-RT consistency check scoped to the LC
  method/polarity of the runs that produced it; it is not RT prediction and
  does not correct LC drift unless repeated-run observations support it.
- Compound candidates are MS1 exact-mass evidence only (`ms1_exact_mass`) and
  are never mixed into the MS2 cosine status column; manual acceptance is the
  reviewer's judgement, and exports/releases preserve that provenance.
- Library files are preparation artifacts under local cache; provenance and
  licence strings travel with candidates/releases but redistribution rights
  are not granted.
- Still open: broader multi-run / multi-project validation, bulk review UX,
  external RT prediction / drift calibration, authentication/multi-tenancy.
