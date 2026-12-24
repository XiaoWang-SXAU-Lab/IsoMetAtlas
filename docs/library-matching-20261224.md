# Rust library matching — MVP (2026-12-24)

Status: **candidate-evidence CLI and Go API job implemented and tested.**
This is precursor + MS2 cosine candidate scoring against canonical library
tables; it is not identity confirmation, not a calibrated FDR and not library
admission. No retention-time model, no standards, no manual curation UI yet.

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
  --top-candidates 5 --top-compounds 3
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
| `library-match-summary.json` | schema/engine versions, input paths, options, counts/skips, decoy/limit notes |

Candidate key columns: `feature_index`, `query_mz`, `query_rt_seconds`,
`query_sample`, `query_polarity`, `observed_scans`, `observed_peaks`,
`library_spectrum_id`, `library_source`, `library_compound_id`,
`compound_name`, `formula`, `inchikey`, `library_adduct`,
`library_precursor_mz`, `library_precursor_source`, `precursor_error_ppm`,
`library_spectrum_type`, `collision_energy`, `instrument`, `cosine`,
`matched_fraction`, `matched_peaks`, `decoy_cosine`, `score_margin`, `status`,
`flags`, `c12_intensity`, `c13_intensity`, `qc_intensity`, `max_intensity`,
`library_license`.

Status thresholds:
- `ms2_supported`: cosine ≥ `--min-cosine` and matched fraction ≥
  `--min-matched-fraction`;
- `ms2_weak`: cosine ≥ 0.6 × `--min-cosine` but below full thresholds;
- `ms2_rejected`: below weak threshold;
- `no_ms2`: no observed MS2 scan assigned to the query feature (only emitted
  with `--include-no-ms2`).

`matched_fraction = matched_peaks / min(observed_peaks, library_peaks)`.
Cosine uses sqrt-intensity greedy one-to-one matching within the fragment ppm
tolerance. The decoy cosine is a deterministic shifted-fragment control
(+2.501234 Da), **not** a calibrated target-decoy FDR estimate.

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
  score_margin, status, flags, theoretical_mz, mz_error_ppm, license`.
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
  persisted row; both exported to a 33-column TSV (2 rows, licence/provenance
  fields present) and downloaded; reload preserved decisions; 0 console/page
  errors; 390 px viewport `scrollWidth == 390`, table scrolled inside a
  250 px wrapper. QA decisions/export were cleaned from the demo database
  afterwards, leaving the run's candidates pending.

## Limits / next

- No calibrated FDR, no retention-time prediction, no spectral quality model;
  decoy is a deterministic control only.
- Compound candidates are MS1 exact-mass evidence only (`ms1_exact_mass`) and
  are never mixed into the MS2 cosine status column; manual acceptance is the
  reviewer's judgement, and exports preserve that provenance.
- Library files are preparation artifacts under local cache; provenance and
  licence strings travel with candidates but redistribution rights are not
  granted.
- Still open: larger accepted-library workflow features (bulk review,
  multi-run merging, versioned library release), calibrated FDR/RT models.
