# Roadmap

## M0 — Skeleton and contracts (done)

- [x] New repository at `D:\SynologyDrive\SynologyDrive\09-IsoMetAtlas`
- [x] Apache-2.0 license
- [x] Architecture, data contracts, scientific boundaries and ADRs
- [x] OpenMS container worker definition and pilot configuration
- [ ] First OpenMS run on the four demo mzML files (M1)

## M1 — OpenMS preprocessing pilot

**Goal:** prove the OpenMS data contract and baseline parameters on the four
demo files (Blank / Label / Mock / QC, negative mode, Thermo Orbitrap,
centroided mzML).

Pipeline:

```text
FeatureFinderMetabo
  → MapAlignerPoseClustering (reference = QC)
  → FeatureLinkerUnlabeledKD
  → consensusXML
  → TSV/CSV (+ Parquet if supported)
```

Acceptance criteria:

- [x] all four mzML files processed without errors;
- [x] per-sample `featureXML`, aligned `featureXML`, transformation XML;
- [x] blank features retained for blank filtering, but blanks are not used as
      alignment anchors or biological-consensus members;
- [x] `consensus.consensusXML` + inspectable TSV/CSV/Parquet;
- [x] `manifest.json` with input hashes, image ID, parameters, commands,
      timings, exit codes, output hashes;
- [x] `STATUS` and per-step logs;
- [x] run directory is immutable (a new run uses a new `run_id`);
- [x] no R, tidymass, xcms or MGF in the runtime path;
- [x] feature counts and RT/m/z ranges compared descriptively with the legacy
      xcms/tidymass tables (not a parity target).

**Results:** `docs/m1-results-20261130.md`.

Key findings:

- Feature detection: Blank 12,694; Label 30,375; Mock 26,627; QC 26,130.
- Default `MapAlignerPoseClustering` parameters found zero pairs; the loosened
  pilot parameters produced plausible Label/Mock transformations but a
  suspicious Blank transformation.
- Pre-alignment vs linker-internal RT transformation changed the biological
  consensus by only 9 size-3 features; pre-alignment is optional on this data.
- OpenMS finds many more features/singletons than the legacy xcms table; this
  is expected and not a parity target.

Open questions to record, not hide:

- FeatureFinderMetabo parameter sensitivity (`noise_threshold_int`,
  `chrom_fwhm`, `chrom_peak_snr`) must be measured in a separate run.
- Some MS2 precursors may have no MS1 feature; that is an MS2-only/feature-gap
  question for M2, not an excuse to drop spectra.
- OpenMS feature boundaries are not ground truth; no identity or FDR claim.
- Whether to use pre-alignment at all should be decided per dataset with a
  fixed-input comparison, not by default.

## M1.5 — Full C18 dataset + external conversion (internal test)

Goal: run the full C18 dataset with user-provided/external mzML conversion.
Conversion is **not packaged**; the local converter is a development helper.

Dataset: `D:/BaiduNetdiskDownload/C18 banjixing`

```text
pos: 30 RAW  (7 QC, 4 blank, 1 IS, 9 C12, 9 C13)
neg: 29 RAW  (7 QC, 3 blank, 1 IS, 9 C12, 9 C13)
total: 59 RAW, 7.7 GB
```

Tasks:

- [x] inventory files and sample roles (`scripts/dataset_inventory.py`)
- [x] conversion advice presets (`configs/conversion-presets.json`, ADR 0006)
- [x] confirm full-scan DDA and choose the DDA branch
- [x] convert one QC RAW and inspect centroid/MS2/RT metadata
- [x] convert all 59 RAW to mzML (ThermoRawFileParser internal test; 0 failures)
- [x] verify all 59 mzML (centroid, MS2 selected ion, RT unit)
- [x] run FeatureFinderMetabo on all 59 files with the baseline preset
- [x] per-polarity consensus (blanks excluded)
- [x] record full-run timing, feature counts and failure handling

Acceptance:

- conversion manifest with image digest, centroid mode, hashes and logs;
- OpenMS consumes only mzML;
- no vendor DLLs in the application;
- full-run report and audit.

## M1.6 — Parameter tuning, presets and AI-copilot interface

Goal: let wet-lab users get a sensible parameter set without knowing OpenMS
parameter names.

Tasks:

- [x] acquisition-mode gate: ask DDA vs DIA before any tuning;
- [x] conversion advisor: vendor/mode-specific advice, Waters MSE/HDMSE/SONAR
      warnings, no packaged converter;
- [x] method-metadata wizard: instrument, column, flow, gradient, polarity,
      sample types, goals, budget (MCP `recommend_preset`);
- [x] preset mapping from LC/instrument conditions to parameter ranges;
- [x] deterministic tuning harness on QC + blank + representative biological
      samples (QC reproducibility, blank specificity, coverage, runtime);
- [x] held-out QC validation (neg + pos);
- [x] MCP server exposing inventory/preset/conversion/tuning/score tools;
- [x] project skill guiding the AI-copilot through the workflow;
- [x] readable tuning report with Pareto front and limitations
      (`docs/full-c18-final-report-20261201.md`).

Acceptance:

- the LLM never decides pass/fail; it explains deterministic scores;
- tuning and validation samples are disjoint;
- the recommended parameters are reproducible from a manifest;
- a wet-lab user only answers LC/instrument/goal questions.

## M2 — Rust MS1–MS2 association engine

**Goal:** replace the tidymass/MGF matching path with a scan-level, per-sample,
auditable Rust implementation.

Scope:

- `mzdata` reads mzML; extract MS1 centroids and MS2:
  `precursor.selectedIon.mz`, `charge`, `isolationWindow`, `scan RT`;
- ingest OpenMS `featureXML` (or CSV/Parquet export);
- associate MS2 to features **within one raw run, before filtering**;
- candidate scoring: m/z error, RT distance to feature apex, intensity,
  charge/adduct/isotope consistency;
- one-to-one assignment (greedy/Hungarian) or explicit ambiguity flags:
  `unique`, `shared_best_owner`, `shared_non_owner`, `ambiguous`, `no_feature`;
- keep MS2-only spectra in a separate table;
- output Parquet/JSON with all evidence columns;
- audit report: per-MS2 assignment counts, shared spectra, RT/m/z error
  distributions, comparison with a CD/tidymass reference at the MS2-scan level.

Acceptance criteria:

- [x] same data, per-sample counts reproducible (first check: QC_01);
- [x] every MS2 scan is either assigned or explicitly `no_feature`;
- [x] no silent one-to-many collapse (`unique` / `shared_best_owner` /
      `shared_non_owner` / `ambiguous`);
- [x] MS2-only spectra retained (`no_feature` rows);
- [x] CSV/JSON evidence output with engine version and tolerances;
- [x] Parquet output (Arrow/Parquet 60.2, Rust round-trip test);
- [x] batch mode across all samples and both polarities (59/59 succeeded);
- [x] baseline-vs-tuned comparison at the MS2-scan level
      (`docs/m2-batch-20261201.md`);
- [ ] cross-tool comparison at the MS2-scan level (CD / tidymass), not raw
      "features with MS2" counts; harness implemented in
      `scripts/compare_ms2_reference.py`, reference export pending —
      **optional validation, deferred 2026-12-24**: it is for descriptive
      validation against legacy tooling, not a product feature, and legacy
      counts are not a parity target; keep the harness for later review use;
- [x] run against tuned feature tables, not only baseline;
- [x] no MGF.

## M3 — Go API and job orchestration

- [x] job model: project → run → step → job status/command/log/artifact
      (2026-12-24: full-run pipeline creates linked child jobs per step);
- [x] invoke OpenMS container and Rust CLI with isolated run directories;
- [x] upload/register mzML, choose reference sample and parameters
      (2026-12-24: project/sample CRUD, multipart upload + path registration
      with managed copies/SHA-256, reference sample validation, pipeline config;
      2026-12-25: batch multi-file upload + sample-information wizard with
      CSV/TSV import, custom columns, injection order/batch metadata and
      design-lock snapshot; local-path register hidden from UI, API retained;
      `docs/batch-sample-upload-20261225.md`);
- [x] status, logs, cancellation, retries and restart recovery
      (2026-12-24: failed/cancelled job/run retry; interrupted jobs/runs marked
      failed with retry hint on API startup);
- [x] SQLite for desktop (2026-12-24);
- [x] PostgreSQL for server deployments (2026-12-24: `--db-url` /
      `ISOMETATLAS_DATABASE_URL`, pgx stdlib store; verified against a real
      PostgreSQL 16 container; server image/compose under `deploy/`);
- [x] static file serving for Vue;
- [x] SQLite job store, process runners, artifact index.

## M4 — Vue application

- [x] job dashboard: create Rust/OpenMS jobs, poll status, view logs/artifacts;
- [x] CSV/TSV evidence table browser with paging and exact-value filters;
- [x] upload/register files and configure a full run (2026-12-24: `#/backend`
      live projects view wired to the Go API — project/sample upload + path
      register, reference sample, run parameters, start/poll/cancel/retry runs,
      step jobs, logs, artifact/table lists);
- [x] live-run result browser for run summaries and core evidence charts
      (2026-12-24: `GET /api/runs/{id}/results` + `LiveRunResults.vue`; shows
      consensus, MS2 assignment, isotope, mirror and network summaries);
- [x] live-run detail browsers: MS1/MS2 assignment viewer with ambiguity
      flags/quality filter and Parquet browser (2026-12-24:
      `LiveEvidenceBrowser.vue`; backend `/table` reads `.parquet` with
      parquet-go; CSV assignment rows filter on `assignment_quality`);
- [x] Parquet/feature-table browser (2026-12-24: `.parquet` listed and paged
      through `/api/jobs/{id}/tables` + `/table`);
- [x] MS1/MS2 assignment viewer with ambiguity flags (2026-12-24: quality
      filter + ambiguity/shared row highlighting; preserves no_feature /
      no_precursor rows);
- [x] gated workflow backend (P0.1, 2026-12-24: `workflow_runs/steps/events`
      store, design lock snapshot, 7 logical steps, per-step run/retry/
      approve/request-revision/revise, hashes, stale supersession, QC
      assessment, real native smoke + restart recovery; `docs/workflow-gated-20261224.md`);
      keep legacy auto-run API unchanged;
- [x] Live Workbench UI (P0.2, 2026-12-24): unified `#/workbench` shell
      (Sidebar/Main/7-step navigator), project/sample design step with upload/
      register/reference, gated run/retry/stop/revision controls, human review
      bar, per-step parameter forms, audit trace, QC step view, reuse of live
      results/evidence/network/annotation/review/release components; legacy
      `#/step/:id` marked demo/read-only, `#/backend` aliases redirect;
      `docs/live-workbench-20261224.md`. **Release isolation (2026-12-24):**
      separate `main.release.js`/`ReleaseApp.vue` entry, Vite release-mode
      module guard + dist fixture scan, `web-release-dist` build output,
      Dockerfile release build, empty default API data dir;
- [x] Feature Explorer (P1, 2026-12-24): `GET /api/runs/{id}/features` +
      `/features/{index}` per-feature union of consensus, assignment/MS2,
      isotope/mirror, network, library annotation and curation with search,
      presets/filters, sorts, pagination and detail panel
      (`docs/feature-explorer-20261224.md`);
- [x] QC filter presets + deeper QC/pairing views (P1, 2026-12-24):
      `qc_assessment` optional `params.filter.preset` (11 presets + explicit
      thresholds) writes `qc/filtered/<pol>/{filtered-consensus.tsv,
      filter-audit.csv,filter-summary.json}` while keeping the original
      consensus; downstream isotope/mirror/network/library + Feature Explorer
      use the active filtered view; `GET /api/runs/{id}/qc/filter-preview` and
      applied `filtered` summaries; `WorkbenchQcStep.vue` preview cards/drop
      chart/applied chip/sidebar preset selector; `GET /api/runs/{id}/pairing`
      + `LivePairingView.vue` filtered/paginated pair+mirror table with counts;
      exact Python parity on 62,287 features; real gated filtered run + browser
      QA (`docs/qc-filter-and-pairing-20261224.md`);
- [x] deterministic audit/review pack (P2, 2026-12-24):
      `GET /api/runs/{id}/review-pack` deterministic ZIP (manifest + checksums
      + README + deterministic `summary.md` + run/project/workflow/jobs/
      results/QC/features/pairing/curation/releases), fixed timestamps/order,
      byte-identical repeat downloads; Live Workbench header **Review pack**
      download link; Go unit/API tests, real legacy + gated QA checksum/browser
      verification (`docs/review-pack-20261224.md`);
- [x] project/run deletion UI + API (P2, 2026-12-24):
      `DELETE /api/runs/{id}` / `DELETE /api/projects/{id}` with active
      job/step 409 guards, managed-data-dir path safety, transactional row
      deletion, run/project directory + log cleanup, immutable releases kept;
      Live Workbench **Delete analysis** / **Delete project** links with
      confirm dialogs and selection fallback; Go unit/API tests + 1440/390 px
      browser QA (`docs/project-run-deletion-20261224.md`);
- [x] optional API token authentication (2026-12-25): `--api-token` /
      `ISOMETATLAS_API_TOKEN` optional shared-secret gate for `/api/*` (except
      health/auth), Bearer header or HttpOnly SameSite=Strict 30-day in-memory
      session cookie via `/api/auth/login`, status/logout endpoints, CORS
      credentials/Authorization, `AuthGate.vue` token gate + Sign out wrapping
      Live Workbench in dev and release builds, deploy/desktop env pass-through;
      Go/CORS tests + 1440/390 browser QA (`docs/auth-token-20261225.md`). Single
      shared secret only; multi-tenancy/RBAC/OIDC remain deferred;
- [x] bulk curation UX (P2, 2026-12-24): `POST /api/runs/{id}/curation/bulk`
      (1..500 items, one polarity/type/decision/note/reviewer, validation,
      transactional batch upsert) + `LiveLibraryReview.vue` row/page checkboxes
      and bulk accept/reject/defer bar; Go/API tests + real 1440/390 px UI QA
      (`docs/bulk-review-20261224.md`);
- [x] macOS .app + DMG packaging script (P2, 2026-12-24):
      `packaging/macos/build_app.sh` + `launcher.sh` (app with API/engine/
      release web/native OpenMS/configs/licenses/icon, ad-hoc codesign, DMG,
      native launcher with empty default data dir/libraries); verified app
      327 MB, DMG 120 MB, `hdiutil verify`, headless launch/health/clean stop
      (`docs/desktop-packaging-20261224.md`); Developer ID signing/notarization
      still required for public distribution;
- [x] live feature-network and annotation step views with ECharts
      (2026-12-24: `GET /api/runs/{id}/annotation`,
      `GET /api/runs/{id}/annotation/candidate` with real mzML MS2 mirror
      extraction and library spectrum peaks, `GET /api/runs/{id}/network` with
      component graph + filtered/paginated edge table; `LiveAnnotationView.vue`
      and `LiveNetworkView.vue`; real-run browser QA; `docs/live-step-views-20261224.md`).

- [x] live step progress + per-step chart-depth parity (2026-12-25): read-only
      `WorkflowStepProgress` derived from child jobs/artifacts with 500 ms
      polling + animated `WorkbenchProgress.vue`; chart expansion across
      Design (2), Features (landscape/quantified/completeness), QC (correlation
      heatmap/completeness/blank histogram + legacy QC read-time enrichment),
      Association (outcomes/rate), Pairing (evidence/status/mirror charts),
      Network edge status, Pathway bubble/coverage; Inter + JetBrains Mono
      typeface applied; `docs/workbench-progress-charts-font-20261225.md`.

## P3 — Functional context & performance

- [x] live pathway over-representation panel (2026-12-25:
      `GET /api/runs/{id}/pathway?polarity=` over curated accepted annotations
      with user-supplied KEGG-gmx pathway map, hypergeometric upper-tail + BH
      FDR, foreground/enrichment/top_pathway/boundaries; `LivePathwayPanel.vue`
      integrated in Workbench Step 7 with top-pathway chart, foreground list,
      search/FDR filter and pagination; map auto-discovery/`--pathway-map`
      env passthrough to deploy/desktop; Go unit/API tests + 1440/390 px real
      QA; `docs/pathway-enrichment-20261225.md`); pathway map not bundled
      (KEGG licensing);
- [ ] optional performance profiling / further cross-run pathway views.

## M5 — Networks and annotation

- [x] isotope-chain recognition, C12/C13 candidate pairing and MS2 mirror
      validation prototype (`docs/isotope-pairing-prototype-20261201.md`);
- [x] feature-network prototype: natural isotope, adduct, ISF, recurrent
      ion, all-pair-compatible adduct components and de-duplication groups
      (`docs/feature-network-20261202.md`); ISF and recurrent ions are not
      merged into molecule components;
- [x] blank/QC/intensity filter layer for consensus tables and first
      feature-network comparison on filtered inputs
      (`docs/feature-network-filtered-20261206.md`, 2026-12-06); the
      recommended `labeled-no-blank` preset keeps both labeling groups and
      retains most clean/MS2-supported pairs;
- [x] legacy feature-network diagnosis
      (`docs/feature-network-legacy-diagnosis-20261206.md`, 2026-12-06):
      96.5% of legacy core edges are not comparable because an endpoint is
      unmatched or filtered; adduct relations transfer better than isotope,
      and threshold tuning alone cannot reproduce legacy counts;
- [x] canonical spectral-library schema and source converters for HMDB,
      GNPS, MassBank and MoNA (`docs/spectral-library-schema.md`, 2026-12-10);
- [x] MS1-level compound metadata schema and converters for KNApSAcK,
      KEGG COMPOUND and PlantCyc; RIKEN ReSpect/PMM via MassBank/MSP
      (`docs/compound-library-schema.md`, 2026-12-10);
- [x] tidymass/metid `databaseClass` adapter for reusing existing
      HMDB/MassBank/MoNA/KEGG library objects
      (`docs/tidymass-library-adapter.md`, 2026-12-10);
- [x] spectral library matching MVP in Rust (2026-12-24: `imat-engine
      library-match` / `library_match` job / `POST /api/runs/{id}/library-match`;
      canonical spectra + compounds tables, precursor ppm + MS2 cosine +
      compound-ion exact mass candidates, shifted-decoy control; explicitly
      not calibrated FDR/identity): `docs/library-matching-20261224.md`;
- [x] fragment-specific ¹³C consistency checks as an opt-in
      `--fragment-shifts` mirror mode (full-dataset comparison still pending;
      see `docs/ms2-fragment-shifts-20261204.md`);
- [x] candidate evidence tables (2026-12-24: `library-candidates.csv` +
      `library-compounds-candidates.csv` + summary; real MoNA/KEGG-gmx smoke);
- [x] manual curation/acceptance workflow and auditable library export
      (2026-12-24: `library_reviews` store, `/api/runs/{id}/curation`,
      `/api/runs/{id}/library-candidates`, `/api/libraries`, library export
      TSV + hashed manifest/download; `LiveLibraryReview.vue`; real-run
      browser QA; `docs/library-matching-20261224.md`);
- [x] TDC q-value calibration, release RT model annotation, multi-run merge
      and versioned immutable library releases (2026-12-24: schema 1.2 FDR/RT
      columns + `library-fdr-calibration.csv`, `--rt-model`, `library_releases`
      store, `/api/library-releases` source/create/list/get/download endpoints,
      merged 33-column release entries + RT model TSV + SHA-256 manifest,
      `LiveLibraryRelease.vue`; real-run QA and real RT-model application;
      `docs/library-matching-20261224.md`);
- [x] bulk review UX (2026-12-24: bulk curation endpoint + checkbox/select-page
      UI; `docs/bulk-review-20261224.md`);
- [ ] calibrated FDR / RT models against an independent benchmark and
      multi-project validation.

## M6 — Validation and packaging

- compare Rust association with CD and legacy tidymass/xcms at the MS2-scan
  level;
- parameter sensitivity and reproducibility runs;
- package OpenMS sidecar per platform; Rust and Go binaries;
- license/third-party notices;
- [x] server Docker Compose basics (`deploy/Dockerfile`, `deploy/docker-compose.yml`
      for PostgreSQL + API + Rust engine + built Vue; native OpenMS root
      mounted at `/opt/openms`);
- [x] PostgreSQL 16 runtime store verified with local API binary against a real
      container (project CRUD + 9-table auto-migration;
      `docs/postgres-runtime-qa-20261224.md`); full `docker compose up --build`
      still NOT VERIFIED here (no Compose plugin; Docker Hub base-image pulls
      timed out) — [ ] verify compose stack on a host with Compose plugin +
      registry access;
- [x] macOS .app + DMG packaging script (`packaging/macos/build_app.sh`,
      `launcher.sh`; copies native OpenMS, release web bundle, binaries,
      configs, licenses; ad-hoc signed; headless launch verified 2026-12-24:
      `docs/desktop-packaging-20261224.md`);
- [ ] Developer ID signed/notarized public desktop installer (and Windows
      packaging).

## Explicitly deferred

- vendor RAW readers (Thermo/Waters/Agilent/Sciex/Shimadzu) in the product;
- full OpenMS reimplementation in Rust;
- compound identity or library admission;
- calibrated FDR/accuracy claims.
