# QC filter presets + pairing evidence view (P1) — 2026-12-24

## Scope

Completes the remaining P1 items from the Live Workbench roadmap:

1. **Parameterized QC feature-filter presets** with preview, audit artifacts
   and opt-in application to downstream gated steps;
2. **Deeper QC step view** (preset preview counts/drop chart + applied-filter
   status) and **pairing/mirror evidence view** (`GET /api/runs/{id}/pairing`,
   `LivePairingView.vue`).

The original Step 2 consensus table is never modified or deleted. Filtering
writes a separate auditable filtered view; candidate evidence remains
candidate evidence (not identity/FDR validation).

## Consensus filter engine (`backend/internal/jobs/consensus_filter.go`)

Go port of `scripts/filter_consensus.py`:

- input: `consensus/<polarity>.tsv` (OpenMS TextExporter) + top-level features
  from blank-sample `featureXML` files (`features/<pol>/features/<id>.featureXML`);
- output (only when a non-`full` preset/threshold is effective):
  - `qc/filtered/<polarity>/filtered-consensus.tsv` — same comments, `#CONSENSUS`
    header and `MAP` lines, only passing `CONSENSUS` rows;
  - `qc/filtered/<polarity>/filter-audit.csv` — one row per valid input feature
    with `input_feature_index`, `output_feature_index`, fractions, median
    intensity, blank match metrics, per-rule pass flags and `passed`;
  - `qc/filtered/<polarity>/filter-summary.json` — preset, options, input/output
    SHA-256, sample group counts, blank files, quantile/floor, input/output
    counts and per-rule drop counts.
- malformed `CONSENSUS` rows are preserved in the filtered table and counted in
  `invalid_rows`;
- blank matching uses top-level `<feature>` children of `<featureList>` only
  (subordinate features ignored), m/z ppm + RT tolerance (default 10 ppm / 6 s)
  with ISO-8859-1 XML declarations supported;
- `labeled-qc-no-blank-int25` computes the q25 floor over features passing the
  non-intensity base rules (equivalent to the two-stage Python run);
- presets (same IDs/flags as `scripts/filter_consensus.py`): `full`, `labeled`,
  `labeled-no-blank`, `labeled-qc`, `labeled-qc-no-blank`, `labeled-qc-ratio`,
  `labeled-qc-no-blank-int25`, `bio-qc`, `bio-qc-no-blank`, `c12-no-blank`,
  `c12-qc-no-blank`. The two C12-only presets are legacy-comparison only and
  are labeled as such in the UI.

Step parameters: `qc_assessment` accepts
`{"filter": {"preset": "<id>", ...optional explicit threshold overrides}}`.
Numeric overrides mirror the Python flags: `min_qc_fraction`,
`min_c12_fraction`, `min_c13_fraction`, `min_labeled_group_fraction`,
`min_biological_fraction`, `min_bio_median_intensity`,
`min_bio_median_quantile`, `max_blank_fraction`, `max_blank_ratio`,
`blank_mz_tol_ppm`, `blank_rt_tol_seconds`. Unknown preset/out-of-range values
are rejected at validation (400) and before step execution. `full` (or empty
filter) is a no-op and writes no filtered artifacts.

Presets requiring blank filtering (`max_blank_fraction < 1` or
`max_blank_ratio` set) need at least one manifest blank sample with an
existing blank featureXML for that polarity; preview returns `available:false`
with a reason, and the step fails with a clear error if applied without one.

### Downstream integration

- `activeConsensusPath(run, polarity)` returns
  `qc/filtered/<pol>/filtered-consensus.tsv` when present, else the raw
  `consensus/<pol>.tsv`.
- Gated `isotope_mirror` (isotope + mirror), `feature_network` and
  `annotation_release` (library match) jobs receive the active consensus path.
  Assignment/FeatureFinder inputs are unchanged per-sample artifacts.
- `qc_assessment` step artifacts include `qc/qc-summary.json` and, when
  present, the `qc/filtered` directory, so output/input hashes cover the filter
  artifacts for revisions and downstream stale checks.
- Re-running QC cleans `qc/` (including `qc/filtered`) first; revisions create
  a new child run.
- Feature Explorer and annotation candidate fallback read the active consensus
  path and include it in the stamp cache, so feature indices match downstream
  isotope/network/library artifacts after filtering.
- `GET /api/runs/{id}/qc` adds `filtered` (`polarity -> filter-summary.json`)
  when applied filter artifacts exist; `qc-summary.json` still describes the
  unfiltered consensus and notes that filtering is a separate optional view.

### Preview endpoint

`GET /api/runs/{id}/qc/filter-preview?polarity=&preset=`

Returns `available:false` + `reason` when consensus is missing, the preset
needs blanks that the project does not have, or preset is invalid (400/404 for
bad preset/run). Otherwise returns `summary` identical in shape to
`filter-summary.json` without writing anything. `full` uses a fast
line-counting path; blank-based previews parse the blank featureXML files
(~0.35 s on the 62,287-feature QA run).

## Pairing evidence endpoint

`GET /api/runs/{id}/pairing?polarity=&q=&evidence_class=&pair_status=&mirror_status=&offset=&limit=`

- reads `isotope/<pol>/light-heavy-pairs.csv` and joins
  `mirror/<pol>/light-heavy-pairs-with-ms2.csv` on
  `light_feature_index|heavy_feature_index`;
- returns `available:false` + reason if the pair table is missing; stale
  missing mirror table returns `available:true`, `mirror_available:false` and
  a warning;
- counts `pairs_total`, `evidence_class`, `pair_status`, `mirror_status`;
- filters by case-insensitive exact `evidence_class` / `pair_status` /
  `mirror_status` and substring `q` over indices, m/z, RT, flags, mirror
  strings, sample names and scan indices;
- sorts supported mirror rows first (`mirrorStatusOrder`), then clean
  evidence-class rows, then `light_feature_index`/`heavy_feature_index`;
- paginated rows (default 50, max 200) include geometry, evidence class/status,
  flags, mirror status/cosine/unshifted cosine/matched fraction/shift charge+
  mode/labeled fragments/sample pairs and best sample/scan pair;
- includes stored `isotope-summary.json` / `ms2-mirror-summary.json` when
  available.

## UI

- `web/src/workbench/qcFilterPresets.js`: shared preset labels/descriptions
  (11 presets, C12-only marked legacy).
- `LiveWorkbench.vue`: QC sidebar `Feature filter preset` select persisted in
  step params (`{filter:{preset}}`); step run passes it to the QC step;
  approved-state hint still requires **Apply params as new revision** to change
  an applied filter.
- `WorkbenchQcStep.vue`:
  - filter preview panel visible even before QC has been generated;
  - applied-filter chips read `qc.filtered` (e.g. `neg · labeled-no-blank ·
    62,287 → 50,309 features`);
  - per-polarity 4-card preview (preset/polarity, features after filter +
    dropped %, intensity floor, blank filter), drop-by-rule horizontal bar
    chart (non-zero rules), "Preview only" note, effective thresholds/details;
  - preview updates when the sidebar preset changes; 390 px collapses grids
    and stacks cards; 0 errors/no page overflow.
- `LivePairingView.vue` added below `LiveRunResults` in Step 5
  (`isotope_mirror`): 4 summary cards (pair candidates, pair status, mirror
  supported incl. ambiguous counts, weak/rejected), warnings, search (250 ms
  debounce), evidence-class/pair-status/mirror-status selects, reset, 50-row
  paginated 14-column table (supported-first, then clean) and responsive
  horizontal table wrapper.
- `api.js`: `getQcFilterPreview`, `getRunPairing`.

## Verification (2026-12-24)

- Go tests: `consensus_filter_test.go` (preset parsing/validation, QC-fraction
  filter, blank-ratio/subordinate ignore + ISO-8859-1 XML, preview/apply,
  active consensus, downstream request consensus paths, Feature Explorer
  filtered count, full no-op) and `pairing_view_test.go` (counts, sorting,
  filters, search, pagination, missing mirror/pairs); API assertions for
  filter-preview and pairing endpoints.
- `go test ./...`, `go vet ./...` pass; `web/build.sh` 26 tests pass, dev +
  release build OK, release isolation scan OK.
- Python parity on the existing real 62,287-feature run:
  - Go `labeled-no-blank` 62,287 → 50,309 (dropped 11,978) == Python 50,309
    (labeled 9,858 + blank 2,820);
  - Go `labeled-qc-no-blank` 16,006 == Python 16,006;
  - Go `labeled-qc-no-blank-int25` 12,004, q25 830,779.96 == Python two-stage
    16,006 → 12,004, quantile 830,779.96.
- Real gated QA run `run-20261224-152327-13d` (4 real negative samples, native
  OpenMS 3.6.0 + MoNA/KEGG-gmx libraries; cleaned after QA):
  - QC `labeled-no-blank`: 62,287 → 50,309, dropped 11,978; QC step artifacts
    list contains `qc/qc-summary.json` and `qc/filtered`;
  - all downstream jobs (`isotope_pairing`, `ms2_mirror`, `feature_network`,
    `library_match`) request
    `.../qc/filtered/neg/filtered-consensus.tsv`;
  - Feature Explorer `consensus_filtered:true`, total 50,309 features;
    17,548 isotope pair rows, 28,325 network edges over 50,309 nodes, 629
    spectrum candidates, 7,462 compound candidates;
  - QC UI (1440×1000): applied chip `62,287 → 50,309`, 4 preview cards, drop
    chart canvas; changing sidebar preset to `labeled-qc-no-blank` previews
    `16,006 of 62,287 · dropped 46,281 (74.3%)` while applied chip stays
    `labeled-no-blank`; "Apply params as new revision" button shown;
  - Features tab reflects filtered consensus 50,309; Pairing UI shows 17,548
    rows, 12,638 clean / 4,910 candidate, pair status 4,602 best / 10,818
    candidate / 2,128 ambiguous, mirror 36 supported / 62 ambiguous-heavy /
    14 hypothesis-ambiguous / 182 weak / 524 rejected / 16,730 no_ms2; filter
    `supported` → 36 rows, `clean` → 12,638, search `2447` → 63 rows (first
    pair 2447→14211, cosine 0.735), page 2 `51–100 of 17,548`;
  - 390×844: QC filter panel and pairing page both `scrollWidth ===
    clientWidth === 390` (pair table wrapper scrolls internally), 0
    console/page errors;
  - release bundle smoke: QC filter applied chip + chart and pairing cards/
    rows render with no legacy content and 0 errors.
  - QA scripts/screenshots in build root: `qa-tools/qc-filter-*.mjs`,
    `qa-tools/pairing-ui.mjs`,
    `qa-tools/shots-redesign/qc-filter-*.png`, `pairing-*.png`.
- QA gated run and its jobs/workflow/logs removed; existing legacy run
  `run-20261224-073708-e5e` preserved; API on `:8080` runs latest binary with
  dev `web-dist`.

## Boundaries and next

- Filtering is candidate-evidence preprocessing, not identity/FDR/library
  admission; thresholds remain exploratory until validated on held-out data.
- Filtered feature indices are output indices of the filtered consensus view;
  the audit maps original `input_feature_index` → `output_feature_index`.
- Pairing view is descriptive candidate evidence; supported mirror rows are not
  identities and no feature removal occurs from pairing.
- Remaining roadmap work is P2: deterministic audit/review pack export, AI
  summary placeholder only after deterministic evidence, desktop installers
  (using `web-release-dist`), PostgreSQL deployment compose real build/up,
  auth/multi-tenancy, project/run delete UI, and independently benchmarked
  FDR/RT models.
