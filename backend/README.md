# Go API / job orchestrator

Status: **M3 orchestration implemented for local desktop deployments**
(SQLite store, project/sample registry, mzML upload/register, full-run
pipeline orchestration, OpenMS and Rust process runners, cancellation, logs,
artifacts, retries and restart recovery), plus PostgreSQL store option and
Rust spectral/compound library matching with curation and auditable library
export. Authentication remains a later server milestone.

The Go API invokes OpenMS and Rust as separate processes in isolated run
directories, records the command, log, exit code and artifacts, and serves the
built Vue application.

## Build

Go 1.24+ is required. `build.ps1`/`build.sh` put the API binary in the
platform build root, outside the Synology-synced checkout:

```powershell
# Windows; Go on PATH or under %LOCALAPPDATA%\Programs\go
cd backend
powershell -ExecutionPolicy Bypass -File .\build.ps1
```

```bash
# macOS/Linux
cd backend
./build.sh
```

The default roots are documented in `BUILDING.md`; set
`ISOMETATLAS_BUILD_ROOT` to override them consistently for engine, API and web.

## Run

When the build scripts and API use the same `ISOMETATLAS_BUILD_ROOT`, the API
finds `<build-root>/bin/imat-engine[.exe]` and `<build-root>/web-dist`
automatically:

```bash
# macOS/Linux
"$ISOMETATLAS_BUILD_ROOT/bin/isometatlas-api" --addr 127.0.0.1:8080 --data-dir work/api
```

```powershell
# Windows
& "$env:ISOMETATLAS_BUILD_ROOT\bin\isometatlas-api.exe" --addr 127.0.0.1:8080 --data-dir work/api
```

For a bundled native OpenMS environment, point `--openms-root` at the directory
that contains `bin/`, `lib/` and `share/OpenMS`:

```bash
"$ISOMETATLAS_BUILD_ROOT/bin/isometatlas-api" \
  --data-dir work/api \
  --openms-root /path/to/openms
```

Environment equivalents: `ISOMETATLAS_ADDR`, `ISOMETATLAS_DATA_DIR`,
`ISOMETATLAS_BUILD_ROOT`, `ISOMETATLAS_ENGINE_BIN`, `ISOMETATLAS_DOCKER_BIN`,
`ISOMETATLAS_OPENMS_ROOT`, `ISOMETATLAS_WEB_DIR`, `ISOMETATLAS_DATABASE_URL`,
`ISOMETATLAS_LIBRARY_DIR`. `--library-dir` / `ISOMETATLAS_LIBRARY_DIR` points to
a directory whose immediate subfolders contain canonical `library-spectra.tsv`
and/or `library-compounds.tsv` files; `GET /api/libraries` exposes the catalog
for the live projects UI and `POST /api/runs/{id}/library-match` accepts either
resolved paths or a catalog entry's `spectra_path`/`compounds_path`.

`--db-url` / `ISOMETATLAS_DATABASE_URL` selects PostgreSQL (server deployments);
when empty the API uses the local SQLite store at
`<data-dir>/isometatlas.db`. See `deploy/README.md` for the server image and
Docker Compose stack (PostgreSQL + Go API + Rust engine + built Vue UI).

## API

```text
GET    /api/health
GET    /api/jobs?project_id=...&run_id=...
POST   /api/jobs
GET    /api/jobs/{id}
GET    /api/jobs/{id}/log
POST   /api/jobs/{id}/cancel
POST   /api/jobs/{id}/retry
GET    /api/jobs/{id}/artifacts
GET    /api/jobs/{id}/tables
GET    /api/jobs/{id}/table?path=...&offset=...&limit=...&filter_col=...&filter_value=...

GET    /api/projects
POST   /api/projects
GET    /api/projects/{id}
PATCH  /api/projects/{id}                       name/description/reference_sample
GET    /api/projects/{id}/samples
POST   /api/projects/{id}/samples               register existing local mzML path
POST   /api/projects/{id}/samples/upload        multipart upload (file + metadata fields)
GET    /api/projects/{id}/samples/{sampleId}
DELETE /api/projects/{id}/samples/{sampleId}
GET    /api/projects/{id}/runs
POST   /api/projects/{id}/runs                  create and start a full-run pipeline
GET    /api/runs?project_id=...
GET    /api/runs/{id}
POST   /api/runs/{id}/cancel
POST   /api/runs/{id}/retry
GET    /api/runs/{id}/jobs
GET    /api/runs/{id}/results                   run summary artifacts for result browsers
POST   /api/runs/{id}/library-match              start a library_match job for a succeeded run
GET    /                                        built Vue app (SPA fallback)
```

### Projects and samples

`POST /api/projects` takes `{"name": "...", "description": "..."}`.
`PATCH /api/projects/{id}` accepts any of `name`, `description` and
`reference_sample` (a non-blank sample ID or normalized_id in the project).

`POST /api/projects/{id}/samples` registers an existing local `.mzML` file:

```json
{
  "sample_id": "QC_01",
  "role": "qc",
  "polarity": "neg",
  "normalized_id": "QC_01",
  "group": "QC",
  "mzml_path": "/path/to/QC_01.mzML"
}
```

`POST /api/projects/{id}/samples/upload` accepts the same metadata as multipart
form fields plus a `file` part whose filename ends in `.mzML`. Fields may
appear before or after the file part; query parameters are accepted as
fallbacks. Both endpoints copy the input into the managed project directory
(`<data-dir>/projects/<project-id>/mzml/<polarity>/<normalized_id>.mzML`),
record size + SHA-256, and reject path escapes, duplicate sample IDs, duplicate
`(polarity, normalized_id)` pairs and blank reference samples. `role` is one of
`blank`, `qc`, `mock`, `label`, `standard`, `unknown`; default group is
`Blank/QC/Mock/Label/Standard/Unknown`. Max upload size defaults to 2 GiB
(`MaxUploadBytes` in `jobs.Config`).

### Full run pipeline

`POST /api/projects/{id}/runs` creates a run from the project samples and
immediately starts it. Configuration (all fields optional; per-step parameter
maps are forwarded to the corresponding job builders):

```json
{
  "polarity": "both",
  "reference_sample": "QC_01",
  "image": "quay.io/biocontainers/openms:3.6.0--hc52dbad_0",
  "workers": 4,
  "threads": 2,
  "feature_finder": {"noise_threshold_int": 500, "mass_error_ppm": 10, "chrom_fwhm": 5, "chrom_peak_snr": 3},
  "association": {"mz_tol_ppm": 10, "rt_tol_seconds": 30, "parquet": true},
  "isotope": {"min_enrichment": 1.5, "min_group_fraction": 0.2},
  "mirror": {"min_cosine": 0.5},
  "network": {"mz_tol_ppm": 5, "min_correlation": 0.75}
}
```

The run writes an immutable directory
`<data-dir>/projects/<project-id>/runs/<run-id>/` containing
`dataset-manifest.json`, `features/`, `consensus/`, `associate/`,
`isotope/<polarity>/`, `mirror/<polarity>/` and `network/<polarity>/`, and
executes these steps as linked child jobs (`run_id`, `step` and `project_id`
are recorded on each job):

1. `openms_featurefinder` — FeatureFinderMetabo on selected samples;
2. `openms_consensus` — FeatureLinkerUnlabeledKD + TextExporter per polarity
   (non-blank samples only; blanks remain available for blank filtering but are
   not consensus members);
3. `associate_batch` — Rust scan-level MS1–MS2 assignment;
4. `isotope_pairing`, `ms2_mirror`, `feature_network` per active polarity.

The run `steps` array records each child job ID, status and error. A run needs
at least two non-blank samples per active polarity. The chosen `reference_sample`
is recorded in the run config/manifest; like the validated
`scripts/openms_consensus.py` baseline, the current consensus path does not run
a separate RT alignment step (FeatureLinkerUnlabeledKD's internal transform is
used). `POST /api/runs/{id}/cancel` cancels the current step and marks remaining
steps cancelled/skipped; `POST /api/runs/{id}/retry` creates a new run ID with
the same config (fresh output directory); `POST /api/jobs/{id}/retry` retries a
failed/cancelled standalone job (child jobs are retried via their run).

### Job: Rust association batch

```json
{
  "kind": "associate_batch",
  "manifest": "work/full-c18/dataset-manifest.json",
  "features_root": "work/full-c18/baseline/baseline-both-002",
  "out_dir": "work/full-c18/engine-batch-api-001",
  "polarity": "both",
  "workers": 8,
  "mz_tol_ppm": 10,
  "rt_tol_seconds": 30,
  "parquet": true
}
```

The output directory must be new or empty. The job records
`batch-summary.json`, `batch-summary-samples.csv`, `assignments/` and per-sample
summaries as artifacts.

### Job: OpenMS FeatureFinderMetabo

```json
{
  "kind": "openms_featurefinder",
  "manifest": "work/full-c18/dataset-manifest.json",
  "work_root": "work/full-c18",
  "output_rel": "baseline/api-run-001",
  "image": "quay.io/biocontainers/openms:3.6.0--hc52dbad_0",
  "polarity": "neg",
  "workers": 4,
  "threads": 2,
  "params": {
    "noise_threshold_int": 30000,
    "mass_error_ppm": 10,
    "chrom_fwhm": 5,
    "chrom_peak_snr": 3
  }
}
```

`work_root` is mounted at `/work` in Docker mode; `output_rel` is relative to
it and must stay inside it. Each sample writes
`<work_root>/<output_rel>/<polarity>/features/<normalized_id>.featureXML`.
A `job-summary.json` records per-sample exit codes and timings.

`image` is required in Docker mode. When the API runs with `--openms-root`,
OpenMS TOPP tools are executed directly from that native environment and
`image` is ignored. Native mode still uses `work_root` for input/output
containment and writes the same artifacts; the job summary records
`"mode": "native"`. See `packaging/macos/README.md` for the bundle layout and
signing steps.

### Job: isotope pairing

```json
{
  "kind": "isotope_pairing",
  "consensus": "work/full-c18/consensus/consensus-neg-002/neg.tsv",
  "out_dir": "work/full-c18/isotope-pairing/api-neg-001",
  "min_enrichment": 1.5,
  "min_group_fraction": 0.2,
  "max_label_shift": 20
}
```

### Job: feature network

```json
{
  "kind": "feature_network",
  "consensus": "work/full-c18/consensus/consensus-neg-002/neg.tsv",
  "adducts": "configs/relations/adducts-negative.csv",
  "losses": "configs/relations/neutral-losses.csv",
  "out_dir": "work/full-c18/feature-network/api-neg-001",
  "mz_tol_ppm": 5,
  "rt_tol_seconds": 3,
  "isotope_max_shift": 3,
  "min_shared_samples": 3,
  "min_correlation": 0.75,
  "strong_correlation": 0.9,
  "recurrent_mz_tol_ppm": 5,
  "recurrent_rt_gap_seconds": 6
}
```

The output directory must be new or empty. Artifacts are `network-nodes.csv`,
`network-edges.csv`, `network-components.csv`, `recurrent-ion-clusters.csv`
and `network-summary.json`. Only strong, consistent isotope/adduct edges are
used for de-duplication; strong ISF edges and recurrent-ion clusters remain
context.

### Job: MS2 mirror validation

```json
{
  "kind": "ms2_mirror",
  "pairs": "work/full-c18/isotope-pairing/neg-002/light-heavy-pairs.csv",
  "consensus": "work/full-c18/consensus/consensus-neg-002/neg.tsv",
  "assignments_dir": "work/full-c18/engine-batch-baseline-001/assignments",
  "work_root": "work/full-c18",
  "out_dir": "work/full-c18/ms2-mirror/api-neg-001",
  "min_cosine": 0.5
}
```

Both jobs require a new or empty output directory. Their artifacts are the
CSV/JSON files listed in `engine/README.md`.

### Evidence tables (CSV / TSV / Parquet)

`/tables` lists CSV, TSV and `.parquet` files under the job run directory.
`/table` reads one page (limit 1–1000, default 100) with optional exact-value
column filtering and returns `{columns, rows, total, offset, limit}`. CSV/TSV
is read with the standard library; Parquet is decoded with pure-Go
`parquet-go` (values are stringified, nulls become empty strings). Paths are
resolved inside the job run directory; absolute paths and `..`/symlink escapes
are rejected.

## Storage

`--data-dir` contains:

```text
isometatlas.db                    SQLite metadata (jobs, projects, samples, runs; WAL)
jobs/<job-id>.log                 command lines and stdout/stderr
projects/<project-id>/mzml/...    managed mzML copies (uploads and registrations)
projects/<project-id>/runs/...    immutable run directories and artifacts
tmp/                              transient upload files (removed after ingest)
```

The local desktop store is SQLite (`<data-dir>/isometatlas.db`) and replaces
the earlier `jobs.json` atomic rewrite. Setting `--db-url` /
`ISOMETATLAS_DATABASE_URL` switches the same schema and store methods to
PostgreSQL (`pgx` stdlib driver) for server deployments; placeholder rebinding
is handled inside the store. On API startup, any job or run left
`queued`/`running` by a crash or restart is marked failed with an
"interrupted by API restart" error, and both can be retried explicitly.

- Live step progress (2026-12-25): `GET /api/runs/{id}/workflow` steps include
  `progress` while running (artifact-derived counts/labels for FeatureFinder
  outputs, consensus TSVs, association files, child jobs); new
  `GET /api/runs/{id}/feature-overview?polarity=` returns consensus RT × m/z
  landscape, per-sample detection and completeness; QC summaries include
  correlation matrix/completeness/blank-ratio histogram (older summaries
  enriched at read time without modifying files).
- Batch sample information (2026-12-25): `samples` store adds
  `injection_order`, `batch` and `metadata_json` (custom fields). Update with
  `PATCH /api/projects/{id}/samples` (`{updates:[...]}` atomic validation +
  transaction) or `PATCH /api/projects/{id}/samples/{sampleId}`. Manifest and
  gated design lock include these fields. Register-local-path
  `POST /api/projects/{id}/samples` remains for server/CLI automation even
  though the Live Workbench UI uses batch upload + wizard.

## Gated workflow (P0.1 backend)

Gated runs execute the live analysis as seven human-approved steps and reuse
the existing job builders and immutable RunDir artifacts.

- Create: `POST /api/projects/{id}/runs` with `"execution_mode":"gated"` returns
  a `WorkflowView` (201) with `status:"awaiting_review"`, 7 steps and only the
  design step in `review_required`; no compute jobs start automatically.
  Auto-run requests without `execution_mode` are unchanged.
- Read: `GET /api/runs/{id}/workflow` returns run/revision metadata, steps with
  `locked`, `locked_reason`, `allowed_actions`, params/input/output hashes and
  artifacts; `GET /api/runs/{id}/audit` returns append-only workflow events.
- Actions (JSON bodies optional where noted):
  - `POST /api/runs/{id}/steps/{step}/run` (`{params?, actor?}`) → 202;
  - `POST /api/runs/{id}/steps/{step}/retry` (`{actor?}`) → 202 (failed only);
  - `POST /api/runs/{id}/steps/{step}/approve` (`{reviewer?, note?}`) → 200;
  - `POST /api/runs/{id}/steps/{step}/request-revision` (`{reviewer?, note}`
    note required) → 200;
  - `POST /api/runs/{id}/revise` (`{step_key, params?, reviewer?, note?}`) →
    201 child revision run; old downstream steps become `stale`.
- Steps: `design`, `features_consensus`, `qc_assessment`, `ms2_association`,
  `isotope_mirror`, `feature_network`, `annotation_release`. Backend enforces
  previous-step approval and allowed states; `annotation_release` requires
  `params.spectra` (optional `compounds`, `rt_model`, `polarity`, library
  options) and runs `library_match` per targeted active polarity.
- Persistence: `workflow_runs`, `workflow_steps`, `workflow_events` (SQLite /
  PostgreSQL migrations), plus `Store.DeleteLibraryReviews` for annotation
  reruns. Step state values: `not_started`, `running`, `review_required`,
  `approved`, `revision_required`, `failed`, `stale`. API restart marks
  running steps failed with retry hint/event.
- QC (`qc_assessment`) computes real metrics from consensus TSV: per-sample
  detected/missingness/median intensity, QC replicate CV/correlation only
  when ≥2 QC samples exist (otherwise explicit `not_computable`), descriptive
  blank signal/ratio; writes `qc/qc-summary.json`. Optional
  `params.filter.preset` (11 presets matching `scripts/filter_consensus.py`,
  plus explicit threshold overrides) writes `qc/filtered/<pol>/filtered-consensus.tsv`,
  `filter-audit.csv`, `filter-summary.json`; the original consensus is kept,
  downstream isotope/mirror/network/library steps and Feature Explorer use the
  filtered consensus when present (`activeConsensusPath`), and QC artifacts
  include `qc/filtered` for hashing. `GET /api/runs/{id}/qc/filter-preview`
  previews counts without writing; `GET /api/runs/{id}/qc` returns applied
  `filtered` summaries.
- `GET /api/runs/{id}/pairing?polarity=&q=&evidence_class=&pair_status=&mirror_status=&offset=&limit=`
  serves pair + mirror evidence rows joined from `isotope` and `mirror`
  artifacts with counts, filters, search, supported-first sorting, pagination
  and mirror-unavailable warnings. UI: `LivePairingView.vue` in Step 5.
  Details: `docs/qc-filter-and-pairing-20261224.md`.
- `GET /api/runs/{id}/review-pack` returns a deterministic
  `application/zip` audit/review pack (`isometatlas-review-pack-<run_id>.zip`)
  with manifest/checksums, deterministic `summary.md`, run/project/workflow/
  jobs/results/QC/features/pairing/curation/releases. Fixed timestamps/order,
  no wall-clock field; repeated downloads byte-identical; gated and legacy
  runs supported. UI: **Review pack** link in the Live Workbench step header
  card. Details: `docs/review-pack-20261224.md`.
- `DELETE /api/runs/{id}` and `DELETE /api/projects/{id}`: remove managed
  run/project directories, job logs and persisted rows in a transaction.
  Active jobs/running steps return 409; paths outside `--data-dir` are
  refused; immutable library releases are kept and counted in
  `referencing_releases`. UI: sidebar **Delete analysis** / **Delete project**
  with confirm dialogs. Details: `docs/project-run-deletion-20261224.md`.
- Step output hashes recursively hash artifact files (path/size/SHA-256);
  input hash combines prior approved output hashes; revisions create a new
  run directory and rerun steps (design approval inherited only when the
  design lock bytes are identical).
- `GET /api/runs/{id}/qc` returns the stored `qc/qc-summary.json` for a run
  (`available:false` + reason if not generated; 404 unknown run).
- Network relation tables are resolved independently of cwd: `--configs-dir`
  / `ISOMETATLAS_CONFIGS_DIR` overrides; otherwise API searches cwd and the
  executable's parent directories for `configs/relations/adducts-negative.csv`.
  `deploy/Dockerfile` copies `configs/` to `/app/configs`.
- `/api/libraries` catalog entries include `spectra_count` and
  `compounds_count` data-row counts so clients can skip header-only spectra.
- `GET /api/runs/{id}/pathway?polarity=` computes post-annotation pathway ORA
  (hypergeometric upper-tail + BH FDR) over curated **accepted** candidates
  mapped to a user-supplied KEGG-gmx pathway TSV
  (`pathway_id,pathway_name,compound_id,compound_name`). Map path:
  `--pathway-map` / `ISOMETATLAS_PATHWAY_MAP`, or auto-discovered at
  `<library-dir>/pathways/kegg-gmx-pathway-compound-map.tsv` (map not
  bundled for licensing). Response includes foreground, enrichment, summary,
  map provenance and boundaries; no library job/map → 200 `available:false`.
- Full details/verification: `docs/workflow-gated-20261224.md`,
  `docs/live-workbench-20261224.md`, `docs/pathway-enrichment-20261225.md`.

## Live annotation and network step views

- `GET /api/runs/{id}/annotation?polarity=` aggregates the latest succeeded
  `library_match` job into summary, TDC calibration rows, cosine histogram,
  top candidates and candidate totals; returns `available:false` if no job.
- `GET /api/runs/{id}/annotation/candidate` returns one candidate row +
  review; for spectrum candidates it reads the canonical library record/peaks,
  resolves the sample mzML via consensus MAP rows, selects best-owner
  assignment scans by geometry, extracts observed MS2 peaks through
  `imat-engine ms2-spectrum` and returns observed/library/matched mirror peaks
  with the same sqrt-intensity greedy cosine. Extraction issues are returned
  as `warnings`, never fabricated spectra.
- `GET /api/runs/{id}/network?polarity=&component_id=&edge_kind=&edge_status=&offset=&limit=`
  returns network summary, components, selected component nodes/directed
  edges, kind/status counts and a filtered/paginated edge table (core/strong
  first). Unknown component 404; missing artifacts `available:false`.
- `GET /api/runs/{id}/features?polarity=&q=&preset=&annotation=&mirror=&network=&review=&sort=&min_detected=&offset=&limit=`
  and `GET /api/runs/{id}/features/{index}?polarity=` serve the Feature
  Explorer join: consensus rows + per-sample values, best-owner assignment
  scans (10 ppm/5 s geometry lookup), isotope/mirror pairs, network
  nodes/components/edges, latest library spectrum/compound candidates and
  curation reviews. Search, evidence presets, explicit filters, sorting,
  pagination and bounded detail lists; missing later-step artifacts produce
  `available:false`/warnings rather than failures. Single-entry stamp cache.
- Tests: `internal/jobs/feature_explorer_test.go`,
  `internal/jobs/annotation_view_test.go`, and API pipeline assertions;
  browser QA in `docs/feature-explorer-20261224.md` and
  `docs/live-step-views-20261224.md`.

## Library matching, curation and export

- `POST /api/runs/{id}/library-match` creates a `library_match` job (Rust
  `imat-engine library-match`) using the run's consensus TSV, assignments and
  work root; optional `rt_model` passes `--rt-model <tsv>` (e.g. a release
  `rt-model.tsv`). Outputs `<run>/library/<polarity>/library-candidates.csv`,
  `library-compounds-candidates.csv`, `library-fdr-calibration.csv`,
  `library-match-summary.json` (schema 1.2 with TDC q-values and RT status).
- `GET /api/libraries` returns configured library folders from
  `--library-dir`.
- **optional auth**: `--api-token` / `ISOMETATLAS_API_TOKEN` enables bearer
  token or HttpOnly session-cookie auth on `/api/*` except `/api/health` and
  `/api/auth/{status,login,logout}`. Login creates an in-memory session
  (30-day TTL, `Secure` when TLS is detected); logout deletes it. Empty token
  disables auth. Not multi-tenancy; see `docs/auth-token-20261225.md`.
- **library curation**: `POST /api/runs/{id}/curation/bulk` upserts 1..500
  reviews for one polarity/candidate_type/decision with shared note/reviewer in
  one transaction; duplicate candidate keys and invalid items are rejected
  before any write (`docs/bulk-review-20261224.md`).
- `GET /api/runs/{id}/library-candidates` serves the latest succeeded library
  job's candidates with `polarity`, `type=spectrum|compound`, `status`,
  `decision`, `q`, `offset`, `limit` (max 200) filters plus decision/status
  counts. Persisted reviews are joined by `candidate_key`.
- `GET /api/runs/{id}/curation` lists stored reviews for a run/polarity.
- `PUT /api/runs/{id}/curation` upserts an `accepted` / `rejected` / `deferred`
  review (`candidate_type`, `feature_index`, candidate identifier, `note`,
  `reviewer`). Reviews are stored in `library_reviews` (SQLite and PostgreSQL).
- `POST /api/runs/{id}/library-export` writes accepted reviews for the run and
  polarity into `<run>/exports/library-export-<id>/library-entries.tsv` plus
  `library-export.json` (counts, columns, SHA-256, explicit limitations), and
  returns paths/counts plus `download_path`.
- `GET /api/runs/{id}/library-export/{export_id}/download` returns the TSV as
  an attachment. Export ids are validated to `[A-Za-z0-9_-]+`.
- Versioned releases:
  - `GET /api/library-releases/sources` lists succeeded runs with accepted
    candidates and counts by polarity;
  - `POST /api/library-releases` merges accepted candidates across `run_ids`
    (empty = all eligible runs) into an immutable directory
    `<data-dir>/library-releases/<release-id>/` with
    `library-release-entries.tsv` (33 columns),
    `rt-model.tsv` (median/MAD model over repeated runs per entry) and
    `library-release.json` (counts, merge policy, file SHA-256, limitations).
    Version optional (auto `vN`), validated `[A-Za-z0-9][A-Za-z0-9._-]{0,63}`,
    unique (409 on duplicate). `min_rt_model_observations` defaults to 2.
  - `GET /api/library-releases`, `GET /api/library-releases/{id}`, and
    attachment downloads `/download` (entries TSV), `/rt-model` (TSV),
    `/manifest` (JSON). Release records live in `library_releases`
    (SQLite/PostgreSQL); files stay under the local data directory.
  - Merged entries aggregate n_runs/n_acceptances, scores, min TDC q-value,
    RT median/MAD, reviewers, run-prefixed notes, flags and licence fields;
    rejected/deferred reviews are excluded; missing candidate rows are kept
    with `candidate_row_missing`.
  - An RT model row is emitted only when an entry has at least
    `min_rt_model_observations` distinct accepted runs; tolerance is
    `max(30 s, 3 * 1.4826 * MAD)`. Passing a release's `rt_model_path` as
    `rt_model` annotates future library matches; RT model is not RT
    prediction and is scoped to the observed LC method/polarity.
- Curation is local single-reviewer state; exports preserve per-row reviewer,
  notes, evidence scores, status, flags and library provenance/licence text.
  Exporting an empty accepted set returns 400. See
  `docs/library-matching-20261224.md` for full details and QA evidence.

## Cancellation

A running job receives a context cancellation. Rust engine processes are killed
directly. In native mode, OpenMS processes are killed through the same context.
In Docker mode, OpenMS containers are started with a deterministic `--name`; on
cancellation the API also runs `docker rm -f` for each container. A container
that has already exited is ignored.

## Scope

- The API is a local single-user service; `POST /api/jobs` validates paths and
  required parameters, and projects/samples/runs are validated before any
  output is written.
- Implemented in M3: project/sample CRUD, mzML upload/register with SHA-256,
  reference sample selection, full-run pipeline orchestration, per-step child
  jobs/logs/artifacts/tables, cancellation, retries and restart recovery, SQLite
  persistence, PostgreSQL store option and server Docker/Compose deployment
  (`deploy/`).
- Implemented in M4 so far: live projects view, live run result summaries and
  charts, MS1–MS2 assignment browser with ambiguity-quality filters, Parquet
  table browser via the table API, spectral/compound library matching, a
  curation review queue with auditable TSV library export, TDC q-value
  calibration, RT-model annotation, versioned multi-run library releases,
  and live annotation/network step views (MS2 mirrors + component graph),
  plus the P0.1 gated workflow backend, P0.2 unified Live Workbench UI
  (`#/workbench`), release-edition demo isolation (`web-release-dist`),
  P1 Feature Explorer (`GET /api/runs/{id}/features[/{index}]`), P1
  parameterized QC filter presets + pairing evidence view
  (`docs/qc-filter-and-pairing-20261224.md`), deterministic review pack
  (`docs/review-pack-20261224.md`) and project/run deletion
  (`docs/project-run-deletion-20261224.md`).
- Still later (P2): authentication/multi-tenancy, AI summary placeholder,
  independently benchmarked FDR/RT models, bulk review UX, desktop installers
  and PostgreSQL compose build/up verification.
