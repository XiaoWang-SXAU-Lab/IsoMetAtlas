# Live annotation & network step views (M4, 2026-12-24)

Status: **implemented and browser-verified on the real native 4-run demo
(`run-20261224-073708-e5e`)**. These views sit inside the live run detail on
`#/backend`, below `LiveRunResults`, and read stored run artifacts only.

## Live annotation view (`LiveAnnotationView.vue`)

### Backend

- `GET /api/runs/{id}/annotation?polarity=neg`
  - uses the latest succeeded `library_match` job for the run/polarity;
  - reads `library-match-summary.json`, `library-candidates.csv`,
    `library-compounds-candidates.csv` and `library-fdr-calibration.csv`;
  - returns `available`, `job_id`, `out_dir`, `summary`, `calibration`
    (numeric threshold rows), `candidate_totals` (spectrum/compound),
    `score_histogram` (0.1 cosine bins), top 10 spectrum candidates by cosine
    and `warnings`;
  - if no succeeded library job exists returns 200 with `available:false` and
    an explicit reason (no fake values).
- `GET /api/runs/{id}/annotation/candidate?polarity=&type=spectrum|compound&feature_index=&library_spectrum_id=&compound_id=&adduct=`
  - locates the candidate row by deterministic `candidate_key` and joins the
    stored review (`library_reviews`);
  - spectrum detail: reads the canonical library spectrum record (fields +
    peak list) from the library TSV used by the job; resolves the candidate's
    sample mzML via the consensus MAP rows/work root; reads the sample's
    assignment CSV, selects up to `max_scans_per_feature` best-owner rows
    within assignment m/z/RT tolerances (same geometry as Rust matching), and
    extracts observed MS2 peaks through `imat-engine ms2-spectrum --top`; runs
    the same sqrt-intensity greedy cosine/matched-fraction algorithm and
    picks the best observed scan; returns `mirror` with observed peaks,
    library peaks, matched peak pairs (ppm), cosine/fraction/matched peaks and
    `observed_scans` metadata;
  - compound detail: returns the stored MS1 candidate row + review, with no
    fabricated MS2 mirror;
  - extraction/candidate-missing issues become `warnings` rather than
    fabricated spectra.
- Security/containment: assignment sample names are validated as plain
  filename stems; all paths come from stored job paths or resolved run files.

### Frontend

- polarity switch, refresh button and explicit unavailable/error states;
- 5 summary cards: MS2 supported/weak/rejected, library features/pairs
  tested, TDC target/decoy features and q≤0.01 count, compound candidates and
  RT-model evaluation state;
- 3 ECharts/ChartCard figures:
  1. **TDC calibration curve** (estimated FDR + running q-value vs cosine
     threshold; full-width);
  2. **Spectrum candidate cosine histogram** (10 bins);
  3. **Top spectrum candidates** horizontal bars colored by MS2 status;
- candidate table tabs `MS2 spectrum candidates` / `MS1 compound candidates`
  with status/decision filters, search, 50-row paging, FDR q + TDC tag, RT
  model pill and a `View` button;
- evidence detail panel: field grid for candidate/review/fresh TDC/RT/intensity
  fields, library spectrum record metadata, warnings, and for spectrum rows an
  **MS2 mirror chart** (observed sticks up, library spectrum sticks down,
  normalized to base peak; matched peaks aligned in buckets; subtitle carries
  cosine/matched counts) plus assigned-scan list (scan index, MS2 RT, cosine,
  matched peaks, best badge).

### Real data verified

- `run-20261224-073708-e5e` (latest library job `job-20261224-082700-197`):
  annotation summary available; 454 supported / 127 weak / 252 rejected;
  315 features with candidates, 1,186 tested pairs; TDC 292 target / 23 decoy
  features; 2,958 features with MS2; compound candidates 9,718 across 6,556
  features; 3 charts rendered.
- Real candidate `CITRATE` feature 842 (library spectrum
  `...EMBL-MCF_spec10681:35.0_eV`): candidate cosine 0.7733, matched fraction
  60%, 15 matched peaks; selected scan 3007 (MS2 RT 356.8 s) mirror rendered
  with 15 matched pairs and cosine 0.7733; another real candidate feature 2240
  gave cosine 0.9804829597 matching the Rust candidate score to floating
  precision with 16 matched pairs (scan 567);
- compound tab detail for `5-Hydroxy-L-tryptophan` showed MS1 fields and no
  mirror section (as intended).

## Live network view (`LiveNetworkView.vue`)

### Backend

- `GET /api/runs/{id}/network?polarity=neg&component_id=&edge_kind=&edge_status=&offset=&limit=`
  - reads `network/neg/network-summary.json`, `network-components.csv`,
    `network-nodes.csv`, `network-edges.csv`;
  - returns summary, components sorted by member count, selected component
    (requested or largest), its node rows and directed edges, edge kind/status
    counts (from stored CSV rows) and a filtered/paginated edge table;
  - edge filters: exact relation kind (`adduct`, `isf`, `isotope`, `recurrent`)
    and status (`strong`, `candidate`, `unresolved`, `recurrent`); rows are
    sorted core edges first, then strong → candidate → unresolved → recurrent;
    columns: `from, to, kind, annotation, status, core_edge, component_id,
    charge, mz_error_ppm, rt_diff_seconds, correlation, shared_samples,
    cooccurrence_fraction, intensity_ratio, mass_error_da`;
  - missing network summary returns 200 with `available:false`; unknown
    component returns 404; invalid offset/limit returns 400.

### Frontend

- polarity switch/refresh and unavailable state;
- 5 summary cards (features/recurrent features, edges + core/strong/candidate,
  components/multi-feature/dedup groups, recurrent clusters/edges, selected
  component size/type);
- 2 ECharts bar charts: edge relations by kind (with compact axis labels) and
  component counts by edge type;
- selected-component explorer: component selector (all 63 stored components),
  ECharts circular graph (roam; representative node highlighted amber; node
  click selects detail; undirected deduped edges colored by relation kind with
  merged annotation in tooltip), component fields (member count, edge types,
  representative m/z/RT/reason, RT/m/z ranges), clickable node table and node
  detail grid (fractions, median intensity, isotope chain, recurrent cluster,
  representative, etc.);
- edge table with kind/status filters, 50-row paging, core row highlight and
  horizontal scrolling inside its wrapper;
- responsive single-column layout at narrow widths; page-level width remains
  `docScrollWidth == 390` at a 390 px viewport.

### Real data verified

- `run-20261224-073708-e5e` network summary: 62,287 features, 35,130 edges
  (130 core, 199 strong, 170 candidate), 63 components, 12,341 recurrent
  clusters; edge kind counts adduct 268, isf 88, isotope 699, recurrent 34,075;
  status counts strong 199, candidate 170, unresolved 686, recurrent 34,075.
- Default selected component `C000006` (3 features, 6 directed edges, adduct
  type) rendered graph + fields + 3 node rows; clicking node table row changed
  node detail; component switch to `C000011` updated fields/nodes/graph;
  filters `kind=adduct`, `status=strong` yielded 149 matching edges (50 rows,
  page 1) and paging showed `51–100 of 149`; all 63 components listed.

## Tests / QA

- Go: `annotation_view_test.go` covers greedy sqrt cosine/matched fractions,
  library spectrum parsing, peak parsing and m/zML path resolution; API
  pipeline test covers annotation summary/candidate detail (+404/400) and
  network view (+filters/400/404).
- Browser QA (`qa-tools/live-step-views.mjs`) on 1440×1000 and 390×844:
  annotation summary cards/charts/table, CITRATE mirror detail, compound
  detail, network stats/charts/graph/node click/edge filters/paging/component
  switch, 0 console/page errors; mobile annotation/network section widths
  308 px inside 390 px viewport, document scrollWidth 390, wide tables scroll
  inside wrappers (e.g. network edge table 250 px wrapper / 1,407 px content).
- Existing `web` tests (22) and production build pass; Go tests/vet pass.

## Boundaries

- Annotation views are evidence browsers: TDC q-values remain empirical
  target-decoy estimates, RT status reflects only a supplied release RT model,
  and MS2 mirrors are extracted/scored against the selected canonical
  spectrum; they do not prove compound identity.
- Network edges are MS1 relationship hypotheses (isotope/adduct/ISF/recurrent)
  from stored OpenMS consensus intensities; recurrent ions are flagged, never
  merged, and the graph shows stored components only.
- Batch review/curation remains in `LiveLibraryReview`; these views do not
  mutate reviews or artifacts.
