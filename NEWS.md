# News / Changelog

Notable changes are recorded here using a Keep a Changelog style and SemVer.

## [Unreleased]

### Added

- **Typeface A (Inter + JetBrains Mono), live step progress, and chart-rich
  workbench views** (2026-12-25): replaced Fira fonts with Inter Variable +
  JetBrains Mono Variable; added `WorkflowStepProgress` (artifact-derived live
  percent/stage/labels for feature detection, consensus, association,
  isotope/mirror and other child jobs) with animated
  `WorkbenchProgress.vue` and 500 ms polling; expanded per-step charts:
  design (2), features overview landscape/coverage/completeness (3 new),
  QC correlation heatmap/completeness/blank-ratio histogram (3 new, plus
  read-time enrichment for older QC summaries), association outcomes/rate
  (2 new), pairing evidence/pair-status/mirror charts (3 new), network edge
  status chart, pathway enrichment bubble & coverage chart (2 new). Real QA on
  a 29-sample gated run captured live progress and verified all chart counts;
  Go tests/vet + 30 web tests + dev/release isolation scans pass.
  Details: `docs/workbench-progress-charts-font-20261225.md`.
- **Batch mzML upload + sample-information wizard** (2026-12-25): Design step
  multi-file picker/dropzone with 2-way concurrent upload queue, per-file
  status/retry/progress and filename-based preliminary roles/polarity; automatic
  post-upload `SampleInfoWizard` with CSV/TSV sample_info import (aliases,
  matched/unmatched feedback, auto-added custom columns), template download,
  inline/bulk editing (role, polarity, group, normalized ID, injection order,
  batch, reference) and arbitrary `+ Add column` custom fields; sample table
  shows batch/injection/custom columns; local-path registration removed from
  UI (API retained for server automation). Backend adds sample
  `injection_order`/`batch`/`metadata`, migration, transactional
  `PATCH /api/projects/{id}/samples` (+ single), manifest/design-lock snapshot,
  tests and real 1440/390 QA (`docs/batch-sample-upload-20261225.md`).
  Typeface option preview page is ready at `/font-preview.html`; app font
  change awaits user selection.
- **Live pathway over-representation panel (P3)** (2026-12-25):
  `GET /api/runs/{id}/pathway?polarity=` computes hypergeometric ORA with BH
  FDR over curated **accepted** candidates mapped through a user-supplied
  KEGG-gmx pathway map (`--pathway-map` / `ISOMETATLAS_PATHWAY_MAP`, or
  auto-discovered under `--library-dir/pathways/`), resolving spectrum
  candidates via library compound metadata and compound candidates via
  `kegg_id`; returns foreground KEGG IDs, all tested pathways, p-values/FDR,
  hit compounds, map provenance and explicit boundaries. New
  `LivePathwayPanel.vue` in Step 7 shows summary cards, top-pathway
  `-log10(FDR)` chart, foreground list and searchable/FDR-filterable paginated
  table; refreshes after single/bulk curation. Go unit/API tests + real
  1440/390 px browser QA (`docs/pathway-enrichment-20261225.md`). Pathway map
  is not bundled (KEGG licensing); deploy/desktop env pass-through added.
- **Optional API token authentication** (2026-12-25): `--api-token` /
  `ISOMETATLAS_API_TOKEN` enables auth on `/api/*` except `/api/health` and
  `/api/auth/*`: `Authorization: Bearer <token>` or HttpOnly
  `isometatlas_session` cookie (30-day in-memory session, `SameSite=Strict`,
  `HttpOnly`, `Secure` with TLS) created by `POST /api/auth/login`; logout
  deletes the session. `AuthGate.vue` wraps Live Workbench in dev + release
  builds with token gate/sign-out; CORS allows Authorization + credentials;
  deploy entrypoint/compose and macOS launcher pass the env through optionally.
  Verified by Go auth/CORS tests, web build, real browser 1440/390 QA, and a
  packaged `.app` token-env smoke (`docs/auth-token-20261225.md`). Single
  shared secret — not multi-tenancy.
- **Bulk curation actions (P2)** (2026-12-24): new
  `POST /api/runs/{id}/curation/bulk` upserts up to 500 accept/reject/defer
  reviews for one polarity/type with shared note/reviewer in a single DB
  transaction; duplicate keys and invalid items rejected before any write.
  `LiveLibraryReview.vue` adds row/page checkboxes and a bulk bar
  (select page, accept/reject/defer selected with shared note, clear), updating
  rows/counts in place. Verified by Go/API tests and real gated UI QA at
  1440/390 px; docs `docs/bulk-review-20261224.md`.
- **macOS .app + DMG packaging (P2)** (2026-12-24): new
  `packaging/macos/build_app.sh` + `launcher.sh` stage `IsoMetAtlas.app` with
  Go API, Rust engine, release web bundle, native OpenMS 3.6.0, relation
  configs, licenses/notices and icon; ad-hoc codesign by default and DMG
  creation via `hdiutil`; launcher starts native API on `127.0.0.1:18765` with
  empty Application Support data dir/libraries, waits for health, opens the
  browser and stops the API on exit. Verified: app 327 MB + DMG 120 MB,
  `hdiutil verify` valid, headless launch health/root/projects [] and clean
  shutdown; Developer ID signing/notarization remains for public distribution.
  Details: `docs/desktop-packaging-20261224.md`.
- **PostgreSQL runtime QA (2026-12-24)**: latest API binary run against a real
  PostgreSQL 16 container (`docker.m.daocloud.io/library/postgres:16-alpine`)
  verified health, empty initial projects, project POST/GET/DELETE persisted
  through `psql`, and 9-table schema auto-migration. Full
  `deploy/docker-compose.yml` up/build remains NOT VERIFIED here: the local
  Docker CLI lacks the Compose plugin and Docker Hub base-image pulls timed out
  (`node:22-bookworm-slim` dial i/o timeout). Details:
  `docs/postgres-runtime-qa-20261224.md`.
- **Project and run deletion (P2)** (2026-12-24): new `DELETE /api/runs/{id}`
  and `DELETE /api/projects/{id}` remove managed run/project directories, job
  logs and persisted run/job/workflow/review/sample rows in a transaction;
  active jobs/steps block deletion with 409, paths outside `--data-dir` are
  refused, and immutable library releases are kept (response reports
  `referencing_releases`). Live Workbench sidebar adds **Delete analysis** and
  **Delete project** links with confirmation dialogs, selection fallback and
  notices. Verified by Go unit/API tests and real browser QA at 1440/390 px;
  docs `docs/project-run-deletion-20261224.md`.
- **Deterministic audit/review pack export (P2)** (2026-12-24): new
  `GET /api/runs/{id}/review-pack` returns a deterministic ZIP
  (`isometatlas-review-pack-<run_id>.zip`) containing README, manifest
  (schema/run identity/file SHA-256), `checksums.sha256`, deterministic
  `summary.md`, run/project metadata, gated workflow steps/approvals/events or
  legacy marker, sorted child jobs, results, QC/filter summaries, trimmed
  Feature Explorer and pairing summaries, curation reviews CSV/summary and
  releases referencing the run. Fixed zip timestamps/order/modes and no
  wall-clock field make repeated downloads byte-identical. Live Workbench step
  header card adds a **Review pack** download link. Verified by Go unit/API
  tests, real legacy/gated pack checksum validation and 1440/390 px browser
  download QA; docs `docs/review-pack-20261224.md`.
- **Parameterized QC filter presets + pairing evidence view (P1)** (2026-12-24):
  Go consensus filter engine matching `scripts/filter_consensus.py` (11
  presets: full/labeled/labeled-no-blank/labeled-qc/labeled-qc-no-blank/
  labeled-qc-ratio/labeled-qc-no-blank-int25/bio-qc/bio-qc-no-blank/
  c12-no-blank/c12-qc-no-blank, explicit threshold overrides, blank
  featureXML matching, audit CSV + filtered consensus + summary). QC step
  accepts `params.filter.preset`; non-full presets write
  `qc/filtered/<pol>/…` while keeping the original consensus intact and
  downstream isotope/mirror/network/library steps + Feature Explorer use the
  filtered view. New `GET /api/runs/{id}/qc/filter-preview` previews counts
  without writing; `GET /api/runs/{id}/qc` exposes applied `filtered`
  summaries. QC step UI gets an applied-filter chip, per-polarity preview
  cards, drop-by-rule bar chart and effective thresholds, with the preset
  selector in the Live Workbench sidebar. New `GET /api/runs/{id}/pairing`
  and `LivePairingView.vue` add a filtered/searchable/paginated pair & mirror
  table (counts, supported-first sorting, mirror availability warning) to the
  isotope/mirror step. Verified by Go/API tests, exact Python parity on
  62,287 features (labeled-no-blank 50,309; labeled-qc-no-blank 16,006;
  int25 12,004/q25 830,779.96), real gated filtered run (downstream jobs
  requested the filtered consensus; 17,548 pair rows), 1440/390 px browser QA
  and release-bundle smoke. Details: `docs/qc-filter-and-pairing-20261224.md`.
- **Feature Explorer (P1 feature evidence)** (2026-12-24): new
  `GET /api/runs/{id}/features` and `GET /api/runs/{id}/features/{index}`
  endpoints plus `FeatureExplorer.vue` in the Live Workbench features step.
  Joins per consensus feature: consensus m/z/RT/charge/intensity/per-sample
  values, per-sample best-owner assignment scans (geometry lookup within
  10 ppm / 5 s), isotope pairs + MS2 mirror rows, network node/component/
  incident edges, latest library spectrum + compound candidates and curation
  reviews. Search, 14 evidence presets, explicit annotation/mirror/network/
  review filters, min-detected, 7 sorts, 50-row pagination and a row detail
  panel. Missing later-step artifacts return empty evidence + explicit
  warnings; single-entry stamp cache invalidates on artifact changes. Verified
  by Go unit/API tests, 26 web tests, release-bundle smoke and real gated QA
  (62,287 features; 4,319 with MS2; 14,748 clean-pair features; 276
  mirror-supported; 46,900 with network edges; 0 desktop/mobile console errors;
  390 px table wrapper scrolls independently). Details:
  `docs/feature-explorer-20261224.md`.
- **Release edition isolation for demo/legacy content** (2026-12-24): the
  release bundle now uses its own entry (`src/main.release.js` →
  `src/release/ReleaseApp.vue`) that renders only the Live Workbench and
  normalizes every non-`#/workbench` hash (including `#/`, `#/step/*`,
  `#/backend`) back to `#/workbench`. `npm run build:release` (`vite build
  --mode release`) swaps the HTML entry, rejects any legacy/demo module in the
  bundle graph (`scripts/legacy-isolation.mjs`), and runs
  `scripts/verify-release-dist.mjs` to fail if fixture markers/source paths
  leak into dist. `web/build.sh` / `build.ps1` output the dev/demo bundle to
  `web-dist` and the release bundle to `web-release-dist`; `deploy/Dockerfile`
  builds the release edition; the API starts with an empty data dir with no
  demo seed. The Live Workbench topbar no longer links to the legacy demo
  (dev builds keep the homepage secondary link). Verified by 26 web tests,
  release bundle 1.36 MB JS / 0 fixture markers, fresh-API Playwright smoke
  on `/`, `#/step/network`, `#/backend`, `#/workbench`, 390 px (0 errors, no
  overflow), and dev-build regression smoke. Details:
  `docs/live-workbench-20261224.md`.
- **Unified Live Workbench UI (P0.2)** (2026-12-24): new `#/workbench` shell
  (`LiveWorkbench.vue`) with project/sample setup (`WorkbenchDesignStep.vue`),
  seven-step navigator, per-step parameter sidebar, gated run/retry/stop/
  revision controls, human review bar (approve/request revision with note),
  audit trace, and step views reusing `LiveRunResults`, `LiveEvidenceBrowser`,
  `LiveNetworkView`, `LiveAnnotationView`, `LiveLibraryReview`,
  `LiveLibraryRelease`, plus new `WorkbenchQcStep.vue` backed by
  `GET /api/runs/{id}/qc`. Legacy `#/step/:id` is marked
  `Legacy demo · read only`; `#/backend` aliases redirect to `#/workbench`.
  Backend fixes: absolute relation-config discovery (`--configs-dir` /
  `ISOMETATLAS_CONFIGS_DIR`, fixes network jobs under arbitrary API cwd),
  `deploy/Dockerfile` copies `configs/`, `/api/libraries` exposes
  `spectra_count`/`compounds_count`, `LiveEvidenceBrowser` refreshes inventory
  on gated job updates. Verified by full real 7-step UI QA (62,287 consensus
  features; 0 desktop/mobile console errors; 390 px no overflow); run cleaned.
  Details: `docs/live-workbench-20261224.md`.
- **Gated workflow backend (P0.1)** (2026-12-24): new
  `workflow_runs/workflow_steps/workflow_events` persistence and
  `createGatedRun` via `POST /api/projects/{id}/runs` with
  `execution_mode:"gated"`; seven logical steps (`design`,
  `features_consensus`, `qc_assessment`, `ms2_association`,
  `isotope_mirror`, `feature_network`, `annotation_release`) with backend
  gating (`GET /api/runs/{id}/workflow`, `.../steps/{step}/run|retry|approve|
  request-revision`, `POST .../revise`, `GET .../audit`), design lock snapshot,
  params/input/output hashes, attempt tracking, child revisions with stale
  supersession, restart recovery, and a real Go QC assessment (`qc/qc-summary.json`;
  explicit `not_computable` for <2 QC). Legacy auto-run API/tests unchanged.
  Verified by manager/API/recovery/QC tests (incl. `-race`) and a real native
  seven-step smoke (11.8 s; 62,287 consensus features; library matcher 833/9,718
  candidates). Details: `docs/workflow-gated-20261224.md`.
- **Live annotation and network step views (M4)** (2026-12-24): backend
  `GET /api/runs/{id}/annotation`, `GET /api/runs/{id}/annotation/candidate`
  and `GET /api/runs/{id}/network`; new `LiveAnnotationView.vue` (summary
  cards, TDC calibration curve, cosine histogram, top candidate chart,
  filtered/paged candidate table and evidence detail with real mzML-extracted
  MS2 mirror + matched peak pairs) and `LiveNetworkView.vue` (network cards,
  relation-kind/component-type charts, component selector, clickable ECharts
  component graph, component/node details and filtered/paged edge table).
  Verified on the real native run: 833 spectrum candidates, CITRATE mirror
  cosine 0.7733 with 15 matched peaks and scan 3007, network 35,130 edges /
  63 components / filtered adduct+strong 149 edges, component graph and node
  click, 0 console/page errors, 390 px no page overflow. Tests: Go annotation
  helper tests + API integration assertions; docs `docs/live-step-views-20261224.md`.
- **TDC q-value calibration + RT-model annotation + versioned multi-run library
  releases** (2026-12-24): Rust `library-match` schema 1.2 adds feature-level
  target-decoy competition (`tdc_outcome`, `fdr_qvalue`, conservative decoy
  tie rule, `library-fdr-calibration.csv`, TDC counts in summary) and optional
  `--rt-model` annotation (`rt_reference_seconds`, `rt_error_seconds`,
  `rt_tolerance_seconds`, `rt_status` for spectrum and compound candidates).
  Go/API adds `rt_model` pass-through, `library_releases` store,
  `/api/library-releases/sources`, create/list/get and entries/RT-model/manifest
  downloads; releases merge accepted candidates across runs by library
  identity (33-column entries TSV with aggregate scores/provenance/notes,
  RT model rows only for entries with repeated independent-run RT and
  `max(30 s, 3×1.4826×MAD)` tolerance, SHA-256 manifest, auto `vN` or custom
  version). New `LiveLibraryRelease.vue` panel publishes and downloads
  immutable releases; `LiveLibraryReview.vue` shows FDR/RT columns and can
  select a release RT model when starting a match. Verified by 63 Rust tests,
  Go manager/API tests, real-run release/download browser QA at 1440 px/390 px
  (0 errors, no overflow) and real RT-model application (3 evaluated rows
  consistent). Details: `docs/library-matching-20261224.md`.
- **Library candidate curation + auditable ¹³C library export** (backend + web):
  new `library_reviews` store table (SQLite/PostgreSQL upsert), review/candidate
  APIs (`GET /api/libraries`, `GET /api/runs/{id}/library-candidates`,
  `GET/PUT /api/runs/{id}/curation`), and synchronous export
  (`POST /api/runs/{id}/library-export`, attachment download) that writes
  `exports/library-export-<id>/library-entries.tsv` plus a SHA-256
  `library-export.json` manifest for accepted reviews only. The new
  `LiveLibraryReview.vue` panel lets a reviewer start/retry library matching
  (with `--library-dir` catalog or manual paths), filter/page spectrum and
  compound candidates, accept/reject/defer each row with notes and reviewer,
  and download the exported TSV. Real-run browser QA accepted two candidates
  (spectrum + compound), verified persistence/filtering/export download at
  1440 px and no overflow at 390 px; details in
  `docs/library-matching-20261224.md`.
- **Rust spectral/compound library matching MVP**: `imat-engine library-match`
  reads canonical `library-spectra.tsv` and optional `library-compounds.tsv`,
  resolves observed MS2 scans through Rust assignments and native mzML, scores
  precursor-matched candidates with sqrt-intensity fragment cosine + matched
  fraction, and emits auditable `library-candidates.csv`,
  `library-compounds-candidates.csv` and `library-match-summary.json` with
  status classes, provenance, explicit missing-precursor/predicted-spectrum
  skips and a deterministic shifted-decoy control (not calibrated FDR).
  Go job kind `library_match` and `POST /api/runs/{id}/library-match` fill run
  consensus/assignments/work-root automatically. Real smoke on the native
  4-run project against cached MoNA + KEGG-gmx libraries: 1,186 tested pairs →
  833 candidate rows (454 supported / 127 weak / 252 rejected), 315 features
  with candidates, 9,718 compound-ion candidates in ~2 s.
  Details: `docs/library-matching-20261224.md`.
- **Native OpenMS 3.6.0 bundle + verified native real-data run**: built an
  osx-arm64 runtime environment at `~/Library/Caches/IsoMetAtlas/openms-3.6.0`
  (FeatureFinderMetabo, FeatureLinkerUnlabeledKD, TextExporter and related
  tools) via `packaging/macos/build_openms_bundle.sh --trim-tools` and
  micromamba. The API can now run the full pipeline natively without Docker;
  a real 4-run negative-mode subset completed in ~15 s (4/4 feature detection,
  62,287 consensus features, 31,054 MS2 scans with 11,749 assigned, 19,239
  isotope pair candidates / 13,255 clean pairs, 1,106 mirror pairs, 35,130
  network edges) and produced real Rust assignment Parquet tables readable
  through the frontend Parquet browser.
- **Evidence browsers + Parquet support** (web/backend): `/api/jobs/{id}/tables`
  and `/api/jobs/{id}/table` now list and page `.parquet` files (pure-Go
  parquet-go reader) alongside CSV/TSV; `LiveEvidenceBrowser.vue` adds an
  MS1–MS2 assignment viewer with quality filters, ambiguity/shared-row
  highlighting, paging and CSV/Parquet source selection, plus a generic
  Parquet browser.
- **PostgreSQL store + server deployment**: `--db-url` /
  `ISOMETATLAS_DATABASE_URL` switches the Go store to PostgreSQL (pgx stdlib,
  automatic schema migration, placeholder rebinding); SQLite stays the default
  for desktop. Adds `deploy/Dockerfile` (Node + Rust + Go + Vue), entrypoint,
  `deploy/docker-compose.yml` (PostgreSQL 16 + API + data volume + native
  OpenMS mount) and `deploy/README.md`.
- **Live run results endpoint and charts**: `GET /api/runs/{id}/results`
  aggregates stored run summaries (FeatureFinder, consensus status + CONSENSUS
  TSV feature counts, association batch summary, isotope, MS2 mirror, feature
  network) with missing-artifact warnings. The live projects view renders six
  real summary cards and five ECharts (consensus counts, MS2 assignment
  outcomes, isotope chains/pairs, mirror statuses, network edges by kind) with
  ChartCard fullscreen/reset support.
- **Live projects view wired to the Go API** (web, `#/backend`): a new
  `BackendView.vue` route lists/creates projects, uploads or registers mzML
  samples, selects the reference sample, edits pipeline parameters, starts
  full runs, polls step/job progress, cancels/retries runs, and inspects job
  logs, artifacts and evidence-table lists. Vite dev/preview proxy `/api` to
  `127.0.0.1:8080`; homepage and workbench topbar link to it. The stored
  real-evidence workbench stays read-only and unchanged.
- **M3 Go API orchestration completed** (backend): pure-Go SQLite metadata store
  (`isometatlas.db`) for jobs/projects/samples/runs; project/sample CRUD with
  multipart mzML upload and path registration (managed copies, SHA-256,
  duplicate/path/symlink checks); full-run pipeline endpoint orchestrating
  `openms_featurefinder → openms_consensus → associate_batch → isotope_pairing
  → ms2_mirror → feature_network` as linked child jobs per polarity; standalone
  `openms_consensus` job kind; job/run retry endpoints and restart recovery for
  interrupted jobs/runs. PostgreSQL, auth and Vue upload screens remain later
  milestones.
- **UI redesign via ui-ux-pro-max skill** (web): installed upstream
  `nextlevelbuilder/ui-ux-pro-max-skill` into OpenCode and applied its persisted
  Data-Dense Dashboard design system (`design-system/isometatlas/MASTER.md`):
  cool slate canvas, deep navy shell, blue primary + amber accent (blue = 12C
  light, amber = 13C heavy), Fira Sans + Fira Code, crisp 1px borders and
  8–12px radii. Rewrote the homepage CSS as a dark-hero data workbench landing
  and migrated tokens, ECharts theme and all hardcoded warm-palette colours
  across components and the 7 real-evidence steps.
- **Real-data IsoMetAtlas front-end v1** (web): the legacy job dashboard is
  replaced by a 7-step evidence workbench backed by the real legacy 4-run
  negative-mode C18 export (`isometatlas-home-20261120`): real mzML scan
  metadata, 34,551-row feature table, real CentWave tuning pilot, sample
  diagnostics, 2,561 uniform light/heavy candidates, 13,903-node / 2,105-cluster
  legacy network, 522 accepted (putative) annotations and a derived KEGG-gmx
  over-representation analysis. Adds ECharts axis-zoom charts, a fullscreen
  live-ECharts viewer, always-visible custom table scrollbars, real EIC/MS1/MS2
  traces extracted from the four legacy mzML runs, and a feature-network trace
  inspector adapted from the old `04_Dashboard` (mock EIC overlay + A/B MS1
  relation overlay with m/z markers and adduct/neutral-loss annotation).
  Single-QC, 4-of-29-run, no-ISNEG-in-export, ClassyFire-not-run and
  putative-annotation boundaries are stated in the UI. Contract and provenance:
  `docs/frontend-real-data-contract.md`; UI notes: `web/README.md`.
- **IsoMetAtlas homepage** (`web/src/home/HomeView.vue`, route `#/`): an
  editorial entry page built from the same real evidence — real P01092 daidzin
  hero with an EIC sparkline from `realTraces`, five-number run ledger, seven
  state-aware workflow cards, annotation evidence pull-quote (9/12 library
  peaks at ±10 ppm — support, not identity), scope boundaries and closing CTA.
  `App.vue` now routes `/` to the homepage and keeps `#/step/:id` deep links;
  the workbench topbar/mobile brand return home; “Open workbench” resumes the
  current step. Locked cards for new drafts; reduced-motion and 390–1440
  responsive behaviour covered by browser QA.
- **Two-slide 16:9 overview deck** (`IsoMetAtlas_two_slide_overview.pptx` + PDF):
  slide 1 is a full-bleed 1600×900 homepage screenshot; slide 2 is a paper-style
  five-panel figure (a–e) of the real evidence chain — peak picking → light–heavy
  pairing → feature network (CL0007 graph + real A/B MS1 E02666) → MS2 annotation
  mirror → KEGG-gmx functional annotation. Captions/footer carry the 4-run,
  single-QC, putative-annotation and ClassyFire boundaries. Figure source,
  capture notes and rebuild script live in `docs/frontend-v1/ppt/`.
- **Clean 3:2 figure images for self-assembled slides** (`figures/`): homepage
  with a blank top title band (3600×2400), a clean a–e results figure with a
  blank top title band (2508×1672; c = CL0007 graph + real mock EIC + A/B MS1,
  a/b/d/e with stat strips), plus the raw 16:9 homepage screenshot. Build
  helper: `docs/frontend-v1/ppt/build_clean_figure.py`; no slide title, page
  number or deck chrome baked into the two title-space images.
- DSH UI/UX design-intelligence plugin installed from
  `github.com/ChenYiming-aaa/dsh-ui-ux-pro-max` (v1.5.1) into the Desktop
  profile; design_recommend / design_search / design_review tools + skill now
  available. Profile-level change; not part of the repo runtime.
- Native OpenMS execution mode (`--openms-root`) for packaged builds, plus a
  macOS osx-arm64 OpenMS bundle builder under `packaging/macos/`. Packaged apps
  run OpenMS directly and do not require Docker.
- `imat-engine isotope` prototype: isotope-chain recognition and C12/C13
  light/heavy candidate pairing from OpenMS consensus tables, with evidence
  classes, monoisotopic chain-start tables and audit CSV/JSON outputs.
- `imat-engine ms2-mirror` prototype: joins pair candidates to scan-level MS2
  assignments, compares shifted light/heavy fragments and reports supported,
  ambiguous, weak, rejected and no-MS2 pairs; pair evidence class/status/flags
  are preserved, and supported/ambiguous subsets are written for review.
- `imat-engine ms2-spectrum`: print one MS2 scan as tab-separated m/z and
  intensity for report figures and manual inspection.
- `imat-engine ms2-mirror --fragment-shifts`: opt-in per-fragment ¹³C
  label-count search (1..=n_13c) instead of forcing the precursor shift on
  every fragment, with a `--min-labeled-fragments` gate. Output rows record
  `ms2_best_shift_mode`, `ms2_best_labeled_fragments` and
  `ms2_best_label_shifts`. The default remains the precursor-shift mirror.
- `imat-engine feature-network` prototype: natural-isotope, adduct,
  in-source-fragment and recurrent-ion relationships from OpenMS consensus
  tables, with all-pair-compatible adduct components, de-duplication groups and
  audit CSVs/JSON.
- Go API job kind `feature_network`; its CSV/JSON artifacts are available
  through the existing generic evidence-table endpoints.
- Go API/table endpoints and Vue evidence table browser for job CSV/TSV outputs,
  with paging and exact-value column filters.
- `scripts/filter_consensus.py`: opt-in blank/QC/intensity filter layer for
  OpenMS consensus tables with per-feature audit CSV and JSON provenance;
  includes C12/C13/labeled-group presence, blank fraction, blank ratio and
  dataset-relative intensity thresholds. First filter/network comparison in
  `docs/feature-network-filtered-20261206.md`.
- MS1 compound metadata schema and converters (`scripts/compound_library.py`)
  for KNApSAcK CSV/TSV, KEGG COMPOUND flat files and PlantCyc/PATHWAY Tools
  `compounds.dat`; separate `library-compounds.tsv` with formula, exact mass,
  mass type, cross-references, pathways, taxonomy and manifest coverage.
  RIKEN ReSpect/PMM are handled as MS2 MassBank/MSP inputs with `--source riken`.
- Canonical spectral-library schema and converters for HMDB XML, GNPS MGF,
  MassBank text records and MoNA JSON/MSP (`scripts/spectral_library.py`), with
  a versioned TSV/manifest, source/licence hashes, predicted/in-silico flags
  and validation. This is library preparation, not annotation search.
- tidymass/metid `databaseClass` adapter
  (`scripts/export_tidymass_library.R`, `scripts/tidymass_adapter.py`): reuses
  existing HMDB/MassBank/MoNA/KEGG tidymass objects without re-downloading.
  The R exporter reads S4 slots as attributes and does not load the metid
  namespace; the Python side writes the canonical spectra/compound tables and
  preserves the `mz` neutral-mass contract and missing-precursor flags.
  See `docs/tidymass-library-adapter.md`.
- `scripts/diagnose_legacy_feature_network.py`: matches legacy Mock network
  nodes/edges to current consensus features and classifies where each relation
  stops (unmatched, filtered, no edge, candidate, strong non-core, in
  component). Diagnosis in `docs/feature-network-legacy-diagnosis-20261206.md`.

### Fixed

- MS2 mirror: a completed comparison with zero shifted cosine is now `rejected`,
  not `no_ms2`; summary separates missing assignment/mzML/read failures; the
  best passing comparison is not hidden by a higher-cosine comparison that
  fails the matched-fraction threshold.
- Isotope pairing: RT zero tolerance no longer produces NaN; geometric isotope
  chains are not automatically natural-isotope relationships; unresolved
  children remain in the monoisotopic table; ties are detected before output
  truncation; signed charge uses `|z|`.
- MS2 mirror ambiguity now distinguishes multiple heavy features from multiple
  charge/label hypotheses of one heavy; `pair_charge_used` is carried into rows.
- Report helper reads the correct polarity for the positive negative-control
  and uses the same shifted-peak tolerance as Rust.
- MS2 mirror evaluates each fragment charge independently, so a passing charge
  hypothesis is not hidden by a higher-cosine charge that fails matched
  fraction.
- Isotope pairing now treats unresolved geometrically chained children as light
  candidates with explicit provenance, while continuing to exclude coobserved
  natural-isotope children; unresolved relationships are never upgraded to
  `clean`.
- Rust batch rejects feature-template/path traversal, symlink escapes and
  duplicate output mappings; OpenMS job output paths get the same validation.
- Zero RT tolerance now means exact RT matching instead of producing NaN scores;
  invalid/non-finite tolerances are rejected consistently.
- featureXML parsing accepts only top-level features, not subordinate features.
- `ms2_assigned` now counts only scans with exactly one best owner; ambiguous
  ties are not included.
- Empty assignment CSVs always carry the full 26-column header.
- The reference comparison harness distinguishes assigned scans from
  ambiguous/shared-no-owner/no-feature rows and normalizes scan/sample keys.
- The Vue dashboard discards stale A responses after selecting B and keeps
  job details, logs and artifacts tied to the same selection.
- Go job store/manager return deep snapshots instead of sharing mutable
  request maps, slices and pointers.
- Native OpenMS lookup uses `FeatureFinderMetabo.exe` on Windows and no longer
  requires a Unix execute bit there.
- Component build scripts now place Cargo targets, Go binaries, web
  `node_modules` and built assets in an OS-specific build root outside the
  Synology-synced checkout; API defaults follow the same root. This prevents
  Windows and macOS build caches from overwriting each other.

### Planned

- Develop light/heavy isotope feature evidence, curation and export for isotope-labeling-assisted metabolite library construction.

## [0.1.0] - 2026-12-01

Initial source-only **development prerelease**, with unresolved review findings.

### Added

- OpenMS preprocessing pilots, method presets and historical C18 processing reports.
- Rust per-sample scan-level MS1–MS2 association, manifest batches and CSV/Parquet exports.
- Go job API, JSON metadata store, external process runners, logs, artifacts and cancellation.
- Vue job dashboard and scan-level Python comparison tools.
- Bilingual repository homepages, build instructions, developer handoff, version policy and source CI.
- IsoMetAtlas branding focused on isotope labeling evidence for metabolite library construction.

### Known issues

- Review findings cover path containment, zero-tolerance scores, featureXML hierarchy, ambiguous assignment totals, empty CSV schema, reference-table semantics/key normalization, dashboard request ordering and mutable job snapshots.
- Repairs are specified in `claude-fix-prompt-20261201.md`; no completed repair report is included in this baseline.
- Light/heavy isotope pairing and curated library export are not implemented.
- No packaged binaries, Docker verification, full-dataset rerun or real external reference comparison is included in this release.

[Unreleased]: https://github.com/XiaoWang-SXAU-Lab/IsoMetAtlas/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/XiaoWang-SXAU-Lab/IsoMetAtlas/releases/tag/v0.1.0
