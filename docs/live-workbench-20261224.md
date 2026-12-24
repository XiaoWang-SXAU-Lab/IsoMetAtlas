# Live Workbench UI (P0.2) — 2026-12-24

## Scope

Unified human-reviewed Live Workbench at `#/workbench` (aliases `#/backend`,
`#/live`, `#/projects` redirect to `#/workbench`). It is the primary live-data
UI; the old precomputed reference workspace (`#/step/:id`) is explicitly marked
`Legacy demo · read only` and is not linked as a primary action.

## Layout

- **Topbar**: brand/home, `Live · gated` badge, API health + refresh, Overview
  link, small `Legacy demo` link.
- **Sidebar**:
  - Project selector + inline new project form.
  - Analysis (gated run) selector + inline new gated analysis form (polarity,
    reference sample, workers, threads).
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
    2. `LiveRunResults.vue` — featurefinder/consensus results and charts.
    3. `WorkbenchQcStep.vue` — `GET /api/runs/{id}/qc` summary: feature/sample
       counts, per-sample detected/missingness/intensity table, detection bar
       chart, QC replicate status, blank signal metrics, explicit boundaries.
    4. `LiveRunResults.vue` + `LiveEvidenceBrowser.vue` — assignment quality
       filter, ambiguous/shared highlighting, CSV/Parquet assignment browser and
       Parquet browser.
    5. `LiveRunResults.vue` — isotope pairing and MS2 mirror summaries/charts.
    6. `LiveNetworkView.vue` — network cards, charts, component graph, node
       details and filtered/paged edge table.
    7. `LiveAnnotationView.vue` + `LiveLibraryReview.vue` +
       `LiveLibraryRelease.vue` — library candidates, MS2 mirror evidence,
       curation/release (published after `library_match` has run).
  - Human review bar: reviewer note + **Approve & continue** (or **Approve &
    finish analysis**) / **Request revision** (note required).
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
  Current source keeps the fixture for dev; release build exclusion is not yet
  enforced at bundler level (next packaging task).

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
