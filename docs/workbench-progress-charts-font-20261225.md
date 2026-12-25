# Typeface A, live progress bar and per-step chart expansion — 2026-12-25

## 1. Typeface decision: Option A applied

User selected **A — Inter + JetBrains Mono**. Changes:

- `web/package.json` / lock: replaced Fira dependencies with
  `@fontsource-variable/inter` `^5.3.2` and
  `@fontsource-variable/jetbrains-mono` `^5.3.1`.
- `web/src/main.js` + `main.release.js`: import the two variable font bundles;
  `web/src/styles/tokens.css`: `--font-sans: 'Inter Variable', 'Inter', ...`,
  `--font-mono: 'JetBrains Mono Variable', 'JetBrains Mono', ...`.
- ECharts theme + scoped chart font references switched to Inter / JetBrains
  Mono; design-system master updated.
- Preview page still available at `/font-preview.html` (build artifact; fonts
  copied to `web-dist/font-preview/fonts`, restored after builds).
- Browser QA computed `fontFamily` on headings/body = `"Inter Variable", ...`
  and numeric/table mono = `"JetBrains Mono Variable", ...`; 0 errors.

## 2. Live task progress bar

- Backend `progress.go` derives `WorkflowStepProgress` read-only from the
  running step's child jobs + on-disk outputs and adds it as
  `steps[].progress` in `GET /api/runs/{id}/workflow` while a step is running.
  Fields: `percent`, `indeterminate`, `stage`, `label`, `detail`,
  `completed_units`, `total_units`, `active_job_id/kind`, `elapsed_seconds`,
  `updated_at`.
- Per step logic:
  - `features_consensus`: FeatureFinder child progress = count of existing
    `features/<pol>/features/<normalized>.featureXML` over manifest samples
    for the run polarity (0–55%), detail `x / N samples finished ·
    running/next: ...`; then consensus child stage with TSV output count
    (56–92%); when all children done, finalizing 98%.
  - `ms2_association`: counts distinct assignment output files under
    `associate/assignments/**` over selected manifest samples.
  - `isotope_mirror`: expected 2 × active polarities children; current stage
    `isotope_pairing` / `ms2_mirror`, polarity from child `out_dir`, percent
    advances across completed children + running fraction.
  - `feature_network`, `annotation_release`: child job progress per
    polarity; `qc_assessment`: indeterminate stage (fast Go computation).
  - Avoids any change to immutable artifacts; percent clamped to 1–99 while
    running.
- Frontend `WorkbenchProgress.vue` shown above the step header whenever any
  step is running (even if the reviewer navigates elsewhere):
  - animated spinner + stage pill + label + percent/live elapsed timer
  - animated striped fill with smooth width transition; indeterminate sliding
    bar for non-measurable stages; accessible `role=status`, reduced-motion
    honored
  - detail line under the bar with current sample/assignment counts, active
    job kind and units.
  - `LiveWorkbench.vue` polls every 500 ms while a step is running (was 1 s).
- Tests: `progress_test.go` covers feature output counting, consensus stage,
  finalizing, association assignment files, isotope→mirror transition, QC
  indeterminate. Real browser QA captured progress snapshots (0/29 → 2/29 →
  3/29 samples finished with live percent rising 2% → 6% → 7%) and screenshot
  `qa-tools/shots-redesign/progress-features-1440.png`.

## 3. Per-step chart parity with the legacy workbench

Added chart-rich live views using real stored artifacts (no synthetic values):

| Step | Live charts after change |
|---|---|
| 1 Design | **NEW** `Sample design` (role × polarity stacked bars) + `Batch & injection sequence` (injection order/batch, falls back to sample file size by role) |
| 2 Features | Consensus-by-polarity bar + **NEW** RT × m/z feature landscape heatmap + **NEW** quantified features by sample + **NEW** feature detection completeness histogram (3 new; 4 total) + Feature Explorer |
| 3 QC | Detection by sample + **NEW** sample correlation matrix heatmap + **NEW** detection completeness + **NEW** blank/non-blank ratio histogram (3 new; 4 total); filter preview drop chart/applied chip kept |
| 4 Association | Consensus + assignment-outcome bars (shared results) + **NEW** stacked MS2 assignment outcomes by sample + **NEW** assignment rate by role (2 new; 4 total) + evidence browser |
| 5 Isotope/Mirror | Shared result charts (consensus, assignment, isotope pairing, mirror outcomes) + **NEW** pair evidence-class doughnut + **NEW** pair status distribution + **NEW** MS2 mirror outcome mix (3 new; 7 total) + pairing table |
| 6 Network | Edge kind + component edge types + **NEW** edge support status mix (strong/candidate/unresolved/recurrent) + selected component graph |
| 7 Annotation/Pathway | Annotation TDC curve + cosine histogram + top candidates + **NEW** pathway enrichment bubble (fold vs −log10 FDR, size = hits) + **NEW** foreground KEGG compound pathway coverage (3 pathway charts total after curation) |

Backend:
- `GET /api/runs/{id}/feature-overview?polarity=` (`feature_overview.go`):
  parses active consensus TSV, returns RT × m/z 24×18 heatmap grid/counts,
  per-sample detected features/median/summed intensity, detection
  completeness distribution and limitations.
- `qc_assessment.go`: QC summary gains `correlation_matrix` (all samples,
  log1p Pearson), `detection_completeness` and `blank_ratio_histogram`.
  `GetQCAssessment` read-time enriches older QC summaries lacking these fields
  via `qc_extra.go` without modifying immutable artifacts/hashes.
- Association/network/pairing charts reuse existing `/results`, `/network`,
  `/pairing` APIs; no new persistence.

Templates align with the legacy workbench's per-step chart themes; some
legacy-only fixture visuals remain unavailable for live runs (historical
tuning-profile pilot bars, stored mock EIC/A-B MS1 traces, label-probability
scatter, KEGG functional category/Sankey taxonomy, ClassyFire), since those
were precomputed fixture exports or require extra mapping data.

## Verification (2026-12-25)

- Go: `go test ./...` + `go vet ./...` pass (progress/QC/feature overview/API).
- Web: `bash web/build.sh` — **30 tests pass**; dev + release builds OK;
  release demo/legacy isolation scan OK.
- Real browser QA on a real gated run (native OpenMS 3.6.0, 29 samples in demo
  project):
  - Step 1 Design: 2 charts, no errors (after fixing `props.samples` access);
  - Step 2: 4 charts; progress captured live; Step 3: 4 charts; Step 4: 4
    charts; Step 5: 7 charts; Step 6: 4 charts incl. graph canvas; Step 7: 3
    annotation charts + after accepting 2 compounds by API 3 pathway charts
    (bubble/coverage) = 6 charts; all 0 console/page errors on desktop;
  - 390 px viewport `scrollWidth = clientWidth = 390`, charts render, 0 errors;
  - screenshots in `qa-tools/shots-redesign/{progress-features-1440,charts-features-1440,
    charts-qc-1440,charts-association-1440,charts-pairing-1440,charts-network-1440,
    charts-annotation-pathway-1440,charts-mobile-390,new-font-design-1440}.png`.
  - QA gated run and its temporary reviews deleted; pre-existing gated run
    `run-20261225-025952-fb7` and the 29-sample demo project were left intact.
