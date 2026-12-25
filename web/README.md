# IsoMetAtlas web — Live Workbench + legacy demo

Status: **front-end v1 with unified Live Workbench (P0.2)**. The primary live
UI is `#/workbench` (`web/src/workbench/LiveWorkbench.vue`), wired to the real Go
API: project creation, mzML upload/path registration, sample roles/reference,
gated seven-step analysis with human approvals, QC, evidence browsers,
annotation/curation and library releases. New gated analyses start empty and
only compute after design approval. See `docs/live-workbench-20261224.md`.

`#/step/:id` remains a **read-only precomputed legacy demo** built from a real
IsoMetAtlas evidence export and is labeled `Legacy demo · read only` in the UI.
It is intended for development/testing/demo only and **must not be included in
release editions**. The release edition uses a separate entry
(`src/main.release.js` → `src/release/ReleaseApp.vue`) that bundles only the
Live Workbench; `npm run build:release` rejects legacy modules in the bundle
and scans the dist for fixture markers. `#/backend`, `#/live`, `#/projects`
redirect to `#/workbench` (in the release edition every non-workbench hash
normalizes to `#/workbench`).

## Live Workbench routes

- `#/workbench` — unified live workbench (aliases redirect here).
- Sidebar: project selector/new project, gated run selector/new gated analysis,
  current step state, step params, run/retry/stop/revision, reviewer/actor.
- Main: 7-step navigator + step content; running steps show animated
  `WorkbenchProgress.vue` progress bar (stage label + per-sample/file counts,
  500 ms refresh) and charts are restored per step (`LiveFeatureOverview.vue`,
  QC correlation/completeness/blank charts, `LiveAssociationOverview.vue`,
  `LivePairingCharts.vue`, network edge status, pathway bubble/coverage).
  Typeface: Inter Variable + JetBrains Mono Variable.
  design (`WorkbenchDesignStep.vue` + `SampleInfoWizard.vue`: batch multi-file
  upload queue, CSV/TSV sample_info import, bulk/inline metadata editing,
  custom columns, injection order/batch; local-path register removed from UI),
  features (`LiveRunResults` + `FeatureExplorer`), QC (`WorkbenchQcStep.vue`
  with sidebar filter preset preview/apply), association (`LiveRunResults` +
  `LiveEvidenceBrowser`), isotope/mirror (`LiveRunResults` + `LivePairingView`
  pair & mirror table), network (`LiveNetworkView`), annotation/release
  (`LiveAnnotationView`, `LiveLibraryReview`, `LivePathwayPanel`,
  `LiveLibraryRelease`). Review bar approves/requests revision with required
  note; approved steps unlock the next.
- `#/` — homepage; primary CTAs open Live Workbench, legacy demo is secondary.

## Homepage legacy demo (`#/`)

`web/src/home/HomeView.vue` is the landing page built from the same legacy real
evidence:

- Asymmetric hero with an actual P01092 daidzin evidence object — real light /
  heavy m/z, real library score, label p, mirror match and an inline EIC
  sparkline drawn from `realTraces.pairing.eic` (no chart library needed, no
  decorative fake data).
- Real "run in numbers" ledger: 34,551 features · 2,561 candidates · 13,903
  network nodes · 522 accepted annotations · 132 mapped to KEGG-gmx.
- Seven workflow cards (state-aware: current step, loaded summaries, locked
  cards for new drafts) that open the corresponding workbench step.
- An annotation evidence pull-quote: 9 of 12 library peaks match at ±10 ppm —
  "support, not an identity confirmation" — plus real score / mass error / MS2
  peak facts.
- A "Reading boundaries" section (4 of 29 runs, single QC, putative
  annotations, ClassyFire not run) and a closing CTA.

Navigation: `/#/workbench` opens the live app; legacy deep links such as
`/#/step/network` open the read-only demo (banner shown). Live Workbench
remembers the selected project/run in `localStorage` and focuses the run's
current/review-required step on reload.

## What the app shows

The workflow is split into seven steps, each with a dark configuration sidebar
(**Data input** / **Parameters**) and a warm-paper result panel containing
charts, evidence cards and fixed-height tables.

1. **Project initialization** — real 4-run negative-mode subset (`BK_05`,
   `QC_01`, `soybean-C12-leaf-1`, `soybean-C13-leaf-1`), real mzML scan counts
   and a validation report. Scope is explicit: 4 of 29 negative-mode runs;
   `ISNEG` exists in the full manifest but not in this legacy export.
2. **Peak picking & parameter sensitivity** — real xcms CentWave tuning pilot
   (baseline / ppm8 / width3_20 / sn5), retained baseline, real RT × m/z feature
   landscape, per-sample quantification and top features.
3. **Data QC** — real sample correlation matrix, detection completeness,
   blank/QC ratio and sample summary. Single-QC and blank-positive limitations
   are shown, not hidden.
4. **Light–heavy peak matching** — 2,561 real uniform candidates + 4,843
   network-only hypotheses (kept separate); focused pair `P01092` (daidzin,
   C21) with EIC overlay, apex MS1 spectra, carbon × label-probability scatter
   and real candidate table.
5. **Feature network** — real 13,903-node / 2,105-cluster legacy network;
   focus cluster `CL0007` graph with clickable nodes/edges, a **mock EIC
   overlay** and an **A/B MS1 relation overlay**. The trace interaction follows
   the legacy `04_Dashboard` design (see below).
6. **Metabolite annotation** — real accepted annotations (522 of 2,561
   candidates; 64 MS2-level), daidzin `CP26086` observed MS2 vs 12-peak library
   mirror, library provenance, source mix and 22-row candidate table.
   Annotations remain **putative** (no standards / FDR / independent validation).
7. **Functional & pathway annotation** — a documented **derived** KEGG-gmx
   over-representation analysis from real accepted annotations and the legacy
   KEGG-gmx pathway catalogue, plus pathway functional categories. ClassyFire
   was not run in the legacy pipeline, so no chemical taxonomy is fabricated.

## Real data provenance

Source artifacts are outside the web package (and outside git). They are under
the legacy handoff folder `IsoMetAtlas_handoff_20261119_1852/05-IsoMetAtlas`:

- `04_Dashboard/data/sample-ingest/{summary,network,pairs,annotations,mirror}.json`
  and `raw.rds` — real legacy evidence export (schema `isometatlas-dashboard-1`,
  2026-11-20).
- `01_Demo/NEG/{Blank,QC,Mock,Label}/*.mzML` — four real negative-mode runs
  used for validation, EIC and MS1/MS2 extraction.
- `01_Demo/NEG/Result/Peak_table.csv` — real feature table (34,551 rows).
- `03_Analysis_Artifacts/runs/tuning-pilot-001{,-review}` — real CentWave
  one-factor sensitivity pilot.
- `03_Analysis_Artifacts/libraries/MetMiner-KEGG-gmx-001/` — legacy KEGG-gmx
  compound/pathway catalogue used for the derived ORA.

The full field contract and derivations are documented in
[`docs/frontend-real-data-contract.md`](../docs/frontend-real-data-contract.md).
Homepage and final 1440px evidence screenshots (home at 1440 / 1024 / 390,
feature-network focus + real EIC/MS1 traces, pairing EIC/MS1, annotation mirror,
expanded EIC) are in [`docs/frontend-v1/`](../docs/frontend-v1/). A two-slide
16:9 PPT (`IsoMetAtlas_two_slide_overview.pptx`, plus PDF) lives in the repo
root: slide 1 is the homepage screenshot; slide 2 is a five-panel a–e results
figure. Source, capture notes and rebuild script: `docs/frontend-v1/ppt/`.
The mzML traces are real native-RT extractions (`realTraces.js`), not simulated
chromatograms. The app does **not** recompute results in the browser: step
buttons replay the stored real evidence with progress feedback and are honest
about that boundary. `New project` / local uploads only organise local inputs;
all result panels remain the stored real reference evidence.

## Legacy trace reference

The feature-network EIC overlay and A/B MS1 overlay were adapted from the old
`04_Dashboard` evidence board:

- `web/src/components/NetworkTracePanel.vue` — EIC overlay of selected node +
  cluster members; incident relation A/B MS1 spectra with dashed m/z markers
  and an arrow labelled with the neutral loss/adduct.
- `web/src/components/TracePanel.vue` — multi-sample EIC and apex MS1 row design.

The new app keeps the interaction model but uses the current design tokens,
ChartCard fullscreen/zoom controls, real trace data and a focused-cluster
layout. The old dashboard remains unchanged.

## Develop

Synology Drive synchronises this checkout between machines, so do not install
`node_modules` inside the workspace and do not build there. Use the platform
build root:

```sh
export ISOMETATLAS_BUILD_ROOT="$HOME/Library/Caches/IsoMetAtlas-build/macos-arm64"
./web/build.sh
```

For iterative development, sync/copy `web/` into
`$ISOMETATLAS_BUILD_ROOT/web-src` (the build script does this), then:

```sh
cd "$ISOMETATLAS_BUILD_ROOT/web-src"
npm ci
npm run dev -- --host 127.0.0.1 --port 4173
```

The Vite dev server still proxies `/api` to `127.0.0.1:8080`, but the current
step workbench does not call the Go API; it reads the real fixture module
`web/src/data/real.js` plus real traces `web/src/data/realTraces.js`.

## Live projects (`#/backend`)

A separate **Projects & runs** view connects the app to the local Go API
(`backend/`, M3 orchestration). It is reachable from the homepage nav, the
workbench topbar and directly at `#/backend` (aliases `#/live`, `#/projects`).

- Project list + create (`GET/POST /api/projects`);
- selected project header with `reference_sample` select (non-blank);
- sample table with multipart mzML **upload** and local **path registration**
  (managed copies + SHA-256), delete sample;
- pipeline configuration form (polarity, workers/threads, FeatureFinder,
  association, isotope, mirror and network parameters) and **Start full run**;
- run history and selected-run panel with per-step status, child job links,
  cancel, retry-as-new-run, job log viewer and evidence-table/artifact lists
  (polled while queued/running);
- **live run results** (`LiveRunResults.vue`, reading
  `GET /api/runs/{id}/results`): six summary cards plus ECharts for consensus
  feature counts, MS2 assignment outcomes per sample, isotope chains/pairs,
  MS2 mirror statuses and feature-network edges by relation kind, with
  fullscreen/reset via `ChartCard` and missing-artifact warnings.
- **evidence browsers** (`LiveEvidenceBrowser.vue`): MS1–MS2 assignment table
  with `assignment_quality` filter, ambiguity/shared row highlighting, paging,
  and CSV/Parquet source selection; plus a generic Parquet artifact browser.
  Both use `/api/jobs/{id}/tables` and `/api/jobs/{id}/table` (backend now
  reads `.parquet` with parquet-go and lists it with CSV/TSV).
- **spectral library curation** (`LiveLibraryReview.vue`): start a library
  match from the backend library catalog (`GET /api/libraries`) or custom
  canonical paths, poll the `library_match` job (retry failed/cancelled jobs),
  then review `MS2 spectrum candidates` / `MS1 compound candidates` with
  status/decision filters, search, 50-row paging, accept/reject/defer buttons
  and reviewer notes (`GET /api/runs/{id}/library-candidates`,
  `PUT /api/runs/{id}/curation`). Spectrum rows display TDC `FDR q` + outcome
  tag and RT-model status; compound rows display RT-model status. Accepted
  entries export to an auditable TSV plus hash manifest and download link
  (`POST /api/runs/{id}/library-export`). The start form also lists releases
  with RT model rows and can pass the selected `rt_model_path`.
- **live annotation view** (`LiveAnnotationView.vue`): TDC calibration curve,
  candidate cosine histogram, top candidate bars, candidate table with
  status/decision filters/search/paging, and an evidence detail panel with
  library spectrum record, fresh TDC/RT/intensity fields and an MS2 mirror
  chart (observed vs library peaks + matched pairs) plus assigned scans.
- **live network view** (`LiveNetworkView.vue`): network summary cards, edge
  kind/component-type charts, component selector, interactive ECharts
  component graph (clickable nodes), component/node detail grids and a
  filtered/paginated edge table (kind/status) with core edges highlighted.
- **QC filter preset preview**: `GET /api/runs/{id}/qc/filter-preview?polarity=&preset=`
  shows per-polarity features-in/out, dropped-by-rule chart and intensity floor
  for the sidebar preset; changing the select on an approved QC step previews
  the hypothetical result without altering the applied filter.
- **pairing evidence view** (`LivePairingView.vue`, Step 5 below
  `LiveRunResults`): `GET /api/runs/{id}/pairing` joins isotope pairs with
  mirror rows; 4 count cards, search (250 ms debounce), evidence-class /
  pair-status / mirror-status filters, reset, 50-row pagination and a table
  with cosine/matched fraction/shift/sample-scan/flags. Supported mirror rows
  sort first; missing mirror artifacts show a warning instead of fake zeros.
- **optional API token auth**: set `--api-token` / `ISOMETATLAS_API_TOKEN`
  to require auth on `/api/*` except `/api/health` and `/api/auth/*`.
  Requests authenticate with `Authorization: Bearer <token>` or the HttpOnly
  `isometatlas_session` cookie created by `POST /api/auth/login`; the UI token
  gate (`AuthGate.vue`) handles login/sign-out. Empty token keeps local/trusted
  behavior. Single shared secret, not multi-tenancy/TLS termination; see
  `docs/auth-token-20261225.md`.
- **bulk curation actions** (`LiveLibraryReview.vue`): row + page checkboxes
  and a bulk bar (select page, shared note, accept/reject/defer selected,
  clear) call `POST /api/runs/{id}/curation/bulk` and update row states/counts
  in place. Rows clear on page/filter/type changes.
- **delete controls**: sidebar **Delete analysis** (selected gated run;
  disabled while a step is running) and **Delete project** links require
  confirmation, call `DELETE /api/runs/{id}` / `DELETE /api/projects/{id}`,
  then reload selections and show notices; active jobs block deletion with an
  API error banner.
- **review pack export**: step header card **Review pack** link downloads
  `GET /api/runs/{id}/review-pack` (deterministic ZIP with manifest/checksums,
  summary.md, run/workflow/jobs/results/qc/features/pairing/curation/releases).
- **feature explorer** (`FeatureExplorer.vue`, Step 2 below
  `LiveRunResults`): `GET /api/runs/{id}/features` per-feature union of
  consensus, assignment MS2 scans, isotope/mirror pairs, network
  node/component/edges, library spectrum/compound candidates and curation;
  summary cards, search (250 ms debounce), 14 evidence presets, min-detected,
  7 sorts, 50-row pagination and a clickable detail panel with per-sample,
  pair, MS2, network, annotation and review tables. Missing later-step
  artifacts show warnings and empty evidence, never errors.
- **versioned library release** (`LiveLibraryRelease.vue`, page-wide section
  below projects/runs): source-run checklist with accepted counts, release
  name/version/created-by/min-RT-observations form, publish button, and
  published version cards with merge counts, source runs, SHA-256 snippets,
  entries/RT-model/manifest downloads and no-RT-model explanation. Uses
  `GET /api/library-releases/sources`, `POST /api/library-releases`,
  `GET /api/library-releases` and attachment endpoints.

In Vite dev/preview the `/api` proxy forwards to `127.0.0.1:8080` (configured in
`vite.config.js`). Start the API with `isometatlas-api --addr 127.0.0.1:8080`
(the same binary also serves the built web UI at `:8080` directly). When the
API is offline the page shows an explicit offline panel instead of fake data.
The stored real-evidence workbench (`#/` and `#/step/:id`) remains unchanged
and is still a read-only view of the legacy 4-run export. Live-run review now
covers results, assignment/Parquet evidence and library curation/export; full
live annotation/network step views remain a later M4 increment.

## Checks / build

```sh
cd "$ISOMETATLAS_BUILD_ROOT/web-src"
npm test            # data invariants, formatting helpers, legacy refresh-gate, release-isolation guard/scan tests
npm run build       # dev/demo production bundle (homepage + legacy demo fixture)
npm run build:release  # release bundle (Live Workbench only) + dist fixture scan
```

`./web/build.sh` copies the source to the platform build root, runs `npm ci`,
`npm test`, `npm run build` → `<build-root>/web-dist` (dev/demo), then
`npm run build:release` → `<build-root>/web-release-dist` (release, no legacy
homepage/steps/fixtures). The Go API can serve either directory; the Docker
server image uses the release build. In the release edition all routes
normalize to `#/workbench`, and the legacy demo/topbar link is absent.
The API defaults to an empty data directory (no demo/test runs are seeded).

## Interaction contract

- **Homepage:** sticky section nav (smooth scroll, respects reduced motion),
  real evidence hero, ledger, seven state-aware step cards, annotation quote,
  scope boundaries, closing CTA. Step cards are buttons; cards for locked steps
  are disabled on a new draft. `Open workbench` resumes the current step,
  `Explore the feature network` jumps to step 05 when it is unlocked. Browser
  back/forward works between `#/` and `#/step/:id`.
- **Sidebar:** workflow states, Data input and Parameters per step, primary
  continue/load CTA. Real inputs are mostly read-only; project init can still
  load the reference dataset, add local mzML files and map a sample sheet.
- **ECharts:** every Cartesian chart has both-axis zoom (`axisZoom`: inside +
  slider for x and y), drag-to-pan, wheel zoom, reset, replay and a top-right
  **expand** button. Expand opens a full-viewport interactive ECharts widget
  with its own reset, focus trap, Esc close and focus restoration.
- **Tables:** DataTable uses a fixed viewport height and wide min-width with a
  custom, always-visible horizontal + vertical scrollbar pair (drag the thumbs,
  click tracks, wheel vertically, Shift + wheel sideways, arrow keys on a
  focused scrollbar). Native overlay scrollbars are hidden because they are
  invisible on macOS until used.
- **Network traces:** click a focus-cluster node in the graph (or the node
  inspector) to redraw the real mock EIC overlay; select an incident relation
  to redraw the A/B MS1 overlay and inspect the relation's m/z delta and
  annotation. Fullscreen expansion works for both.
- **Export:** topbar `Export review` downloads a JSON review pack of real
  metrics, focused evidence and provenance; each DataTable can export CSV.
- **Responsive:** sidebar becomes a drawer under 1120px; chart grid stacks;
  390px has no horizontal overflow.

## Files

```text
src/App.vue                    hash routing: homepage ↔ real step shell + viewer + dialog
src/home/HomeView.vue          editorial homepage (hero, ledger, workflow, evidence, scope, CTA)
src/store/workspace.js         real read-only evidence state + new-project flow
src/data/real.js               generated real reference data (from legacy export)
src/data/realTraces.js         native mzML EIC / MS1 / MS2 traces (real)
src/data/steps.js              real workflow copy and summaries
src/steps/real/                Real*View.vue step result panels
src/components/sidebar/RealStepConfig.vue  real Data input / Parameters panes
src/components/charts/         EChart, ChartCard, FigureViewer
src/components/                shell: topbar, sidebar, header, empty/running, table
src/charts/                    palette, theme helpers, axis zoom, group colours
src/styles/ + src/styles.css   warm-paper + deep-ink design tokens
```

src/main.release.js            release entry (Live Workbench only)
src/release/ReleaseApp.vue     release router: normalizes any non-workbench hash to #/workbench
src/workbench/                 LiveWorkbench + WorkbenchDesignStep/SampleInfoWizard/sampleInfo.js + WorkbenchQcStep
scripts/legacy-isolation.mjs   shared forbidden legacy modules + fixture markers
scripts/verify-release-dist.mjs post-build dist scan (run by npm run build:release)
src/backend/BackendView.vue  live projects, upload/register, run config, run/step/job viewer
src/api.js                   typed-ish fetch wrapper for jobs/projects/samples/runs
src/backend/                 live backend views/components shared with the Live Workbench

The previous simulated 29-run demo views/data remain in the source tree for
reference (`src/steps/Step*View.vue`, `src/components/sidebar/*Config.vue`,
`src/data/demo.js`) but are **not imported by the current app** and are not in
the production bundle. They are kept only as an archive of the first design
iteration; the active application is the real-data view described above.

## Known limits / next steps

- No live processing: uploads do not trigger OpenMS/Rust/tidymass recomputation.
  Wire the step CTAs to backend jobs when the API contracts are ready.
- Real reference subset is 4 negative-mode runs; full 29-run manifest (with
  `ISNEG`) and positive-mode evidence are out of scope for this legacy export.
- One QC injection: reproducibility/drift not estimable. Blank-positive
  features are common in the legacy feature table; no synthetic gates substitute.
- Annotation is putative with no standards/FDR. ClassyFire chemical classes were
  not run; pathway categories are shown with the generated ORA.
- Derived KEGG-gmx ORA maps 132 of 522 accepted annotations (85 distinct KEGG
  IDs) into 106 tested pathways; only phenylpropanoid biosynthesis passes
  BH FDR < 0.05 (FDR 0.0053), so the real signal is modest and exploratory. The
  mapping/background choices are documented in the data module and contract.
