# Live Workbench UI (P0.2) — 2026-12-24

## Scope

Unified human-reviewed Live Workbench at `#/workbench` (aliases `#/backend`,
`#/live`, `#/projects` redirect to `#/workbench`). It is the primary live-data
UI; the old precomputed reference workspace (`#/step/:id`) is explicitly marked
`Legacy demo · read only` and is not linked as a primary action.

## Layout

- **Topbar**: brand/home, `Live · gated` badge, API health + refresh, Overview
  link (no legacy demo link; dev builds reach the demo from the homepage).
- **Sidebar**:
  - Project selector + inline new project form + **Delete project** (confirm;
    removes all project runs/samples/artifacts; immutable releases kept).
  - Analysis (gated run) selector + inline new gated analysis form (polarity,
    reference sample, workers, threads) + **Delete analysis** (confirm;
    disabled while running).
  - Current step status, run/revision/attempt, lock/stale reasons.
  - Step parameters for the focused step (features/consensus, association,
    isotope + mirror, network, annotation library/RT model/polarity).
  - Step controls: run / retry failed / run revised step, stop running step,
    apply parameters as a new revision.
  - Reviewer / actor name (persisted in localStorage; recorded in approvals,
    revisions and workflow events).
- **Main panel**:
  - Seven-step navigator with state dots and lock styling.
  - Step header with state pill, lock/error/stale reason, refresh.
  - Step content:
    1. `WorkbenchDesignStep.vue` — sample upload / path registration / delete /
       reference selection, project sample table, gated analysis list and design
       lock hash/artifact details.
    2. `LiveRunResults.vue` + `FeatureExplorer.vue` — featurefinder/consensus
       results and charts, plus the per-feature joined evidence explorer
       (`GET /api/runs/{id}/features` and `/features/{index}`):
       consensus + assignment MS2 + isotope/mirror + network + library
       annotation + curation, search/presets/sorts/pagination/detail).
    3. `WorkbenchQcStep.vue` — `GET /api/runs/{id}/qc` summary: feature/sample
       counts, per-sample detected/missingness/intensity table, detection bar
       chart, QC replicate status, blank signal metrics, explicit boundaries;
       plus QC filter preset preview/applied status (`GET
       /api/runs/{id}/qc/filter-preview`, `qc.filtered`): 4 cards, drop-by-rule
       chart, effective thresholds and filtered-consensus artifacts.
    4. `LiveRunResults.vue` + `LiveEvidenceBrowser.vue` — assignment quality
       filter, ambiguous/shared highlighting, CSV/Parquet assignment browser and
       Parquet browser.
    5. `LiveRunResults.vue` + `LivePairingView.vue` — isotope pairing and MS2
       mirror summaries/charts plus filtered/searchable/paginated pair & mirror
       evidence table (evidence class, pair status, mirror status, cosine,
       matched fraction, shift/sample/scan, flags).
    6. `LiveNetworkView.vue` — network cards, charts, component graph, node
       details and filtered/paged edge table.
    7. `LiveAnnotationView.vue` + `LiveLibraryReview.vue` +
       `LivePathwayPanel.vue` + `LiveLibraryRelease.vue` — library candidates,
       MS2 mirror evidence, curation, post-annotation pathway ORA (optional
       user-supplied map; see `docs/pathway-enrichment-20261225.md`) and
       release (published after `library_match` has run).
  - Human review bar: reviewer note + **Approve & continue** (or **Approve &
    finish analysis**) / **Request revision** (note required).
  - Step header actions: **Review pack** download link
    (`GET /api/runs/{id}/review-pack`, deterministic ZIP) next to **Refresh
    workflow**.
  - Approved summary, failure banner, stale/superseded banner, audit trace
    (`<details>`: hashes, job ids, artifacts, effective params).

## Data flow

- On load: API health → projects → selected project (localStorage) → samples,
  runs → selected gated run (localStorage or newest gated run). `selectRun`
  focuses `workflow.current_step` (or the first review-required / last step).
- Creating a gated analysis calls `POST /api/projects/{id}/runs` with
  `execution_mode:"gated"`, polarity, reference sample, workers, threads; no
  compute starts until Design is approved.
- Run action calls `POST /api/runs/{id}/steps/{step}/run` with step params and
  actor; the workbench polls `GET /api/runs/{id}/workflow` while any step is
  running, then refreshes run/jobs/results.
- Approve/revision/revise use the workflow endpoints from P0.1; approval
  advances focus to the next step, revision creates a child run and opens it.
- Existing live components are keyed by run/revision/attempt/state so they
  reload artifacts when a gated step finishes (gated run status stays
  `awaiting_review` until all approvals, unlike legacy auto runs).

## Backend additions/fixes during P0.2

- `GET /api/runs/{id}/qc`: reads `<runDir>/qc/qc-summary.json`; returns
  `available:false` with reason when not generated; 404 unknown run. Covered in
  `workflow_api_test.go`.
- Network relation configs (`configs/relations/*.csv`) no longer depend on API
  process cwd: `Config.ConfigsDir` via `--configs-dir` /
  `ISOMETATLAS_CONFIGS_DIR`; otherwise `discoverConfigsDir` searches cwd and
  executable parents for `configs/relations/adducts-negative.csv`. Used for
  both gated workflow and legacy auto-run network requests. Unit test
  `TestDiscoverConfigsDirSearchesParents`.
- `deploy/Dockerfile` copies `configs/` to `/app/configs` so the image finds
  relation tables.
- `/api/libraries` catalog entries now include `spectra_count` and
  `compounds_count`; Workbench library options exclude header-only spectra
  files (e.g. the KEGG-gmx ms1 export) and default to MoNA spectra.
- `LiveEvidenceBrowser.vue` reloads table inventory whenever its jobs list
  changes (needed because gated runs stay `awaiting_review` while individual
  steps complete).

## Routing/demo changes

- `#/workbench` primary; `#/backend`, `#/live`, `#/projects` canonicalize to
  `#/workbench`.
- Legacy `#/step/:id` stays functional as a read-only precomputed fixture but
  shows a clear banner: **Legacy precomputed demo — read only**, links to
  Live Workbench; topbar chip says `Legacy demo · read only`.
- Homepage primary CTAs/links point to `#/workbench`; secondary legacy demo link
  remains for review.
- **Release constraint (user decision)**: demo data / legacy workbench / QA
  runs are for dev, tests and demos only and must not ship in release editions.

### Release isolation (implemented 2026-12-24)

- Separate release entry `src/main.release.js` → `src/release/ReleaseApp.vue`
  renders only `LiveWorkbench.vue`; every non-`#/workbench` hash (including
  `#/`, `#/step/*`, `#/backend`) normalizes to `#/workbench`, so the
  homepage/legacy views/store/fixtures are never imported or routed.
- `vite build --mode release` (`npm run build:release`) swaps the HTML entry,
  verifies the Rollup module graph contains no legacy/demo modules
  (`scripts/legacy-isolation.mjs`), then `scripts/verify-release-dist.mjs`
  scans the built dist for legacy fixture markers/source paths and fails on
  any match.
- `web/build.sh` / `web/build.ps1` still build the dev/demo bundle to
  `<build-root>/web-dist` and additionally the release bundle to
  `<build-root>/web-release-dist`; `deploy/Dockerfile` uses
  `npm run build:release`. The API starts with an empty data dir (no demo
  seed), verified on a fresh instance with `GET /api/projects` → `[]`.
- LiveWorkbench no longer shows a `Legacy demo` topbar link; in dev builds the
  read-only legacy demo remains reachable from the homepage secondary link and
  direct `#/step/:id`.
- Verification (2026-12-24): 26 web tests pass; release bundle is 1.36 MB JS
  (vs 3.75 MB dev) with zero demo markers; Playwright on the release dist via
  a fresh API (`:8081`) passed for `/`, `#/step/network`, `#/backend`,
  `#/workbench`, brand click, and 390 px (hash → `#/workbench`, no legacy
  banner/demo link, 0 console/page errors, no overflow); dev bundle smoke on
  `:8080` kept homepage + `#/step/network` + `#/workbench` working.

## Browser QA (2026-12-24, real API + native OpenMS + cached MoNA)

Full real gated flow on demo project `proj-20261224-073707-fc1` with the four
real negative samples (`QC_02`, `C12_03`, `C13_02`, `BK_05`), QA run
`run-20261224-095607-597` (created, completed then cleaned from store/files):

- Design: sample table (4 rows), upload form, create gated analysis → design
  review required → approved.
- Features/consensus: 4/4 samples succeeded, 62,287 consensus features; real
  results cards/chart.
- QC: 62,287 features; QC replicates explicit `not computable` (<2 QC);
  blank signal 0.0%, 1 blank / 3 non-blank; 4 sample rows; 1 chart; limits shown.
- Association: results charts; assignment table (100 rows/page) and Parquet
  browser (50 rows/page), quality filter available.
- Isotope/mirror: 13,255 clean isotope pairs of 19,239 candidates; MS2 mirror
  46 supported / 136 ambiguous; 5 result cards / 4 charts.
- Network: 35,130 edges, 63 components, 12,341 recurrent clusters, 46,416
  features in recurrent clusters; 5 cards, 2 charts, graph canvas, edge table
  rows loaded.
- Annotation: default MoNA library preselected; 454 supported / 127 weak / 252
  rejected MS2 candidates; 315 features with observed MS2; 1,186 pairs tested;
  TDC 292 target / 23 decoy winners; 15,884 compound candidates over 10,015
  features; annotation candidate table (50 rows/page); library review and
  release sections render.
- Approve all 7 steps → workflow succeeded, all steps approved, review bar gone,
  notice `All seven steps approved — analysis completed.`
- Desktop 1440×1000: 0 console/page errors. Mobile 390×844:
  `document.documentElement.scrollWidth === 390`, single-column layout, 0
  console/page errors. Alias `#/backend` → `#/workbench`; legacy banner shown.
- Screenshots in build root `qa-tools/shots-redesign/workbench-*.png`; QA scripts
  `qa-tools/workbench-flow.mjs` and `qa-tools/workbench-finish.mjs`.
- After QA the gated run, job logs, workflow rows and run directory were
  removed; demo project remains with 0 workflow runs, 0 reviews, 0 releases.

## Verification

- `go test ./...`, `go vet ./...` pass (includes new QC endpoint + configs-dir
  test).
- `bash web/build.sh`: `22` tests pass + Vite build OK.
- Real browser QA above.
- Rust unchanged in P0.2 (63 tests from P0 preceding work).
