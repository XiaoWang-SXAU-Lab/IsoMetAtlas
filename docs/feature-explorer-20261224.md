# Feature Explorer (P1 Feature Evidence) — 2026-12-24

## Scope

Per-feature evidence browser joining all six evidence layers of one run
polarity into one searchable table and a detail view:

- OpenMS consensus feature (m/z, RT, charge, intensity, per-sample values);
- per-sample MS1–MS2 assignment (`best_owner`) scans;
- isotope pairing (`light-heavy-pairs.csv`) and MS2 mirror evidence;
- feature-network node, component, recurrent-cluster and incident edges;
- latest succeeded `library_match` spectrum + compound candidates;
- curation reviews (`library_reviews`).

The explorer is read-only: it never filters/removes features, never changes
run artifacts and never turns candidate evidence into identity/FDR claims.

## API

### `GET /api/runs/{id}/features`

Returns `available:false` + `reason` if the consensus TSV does not exist yet
(404 for unknown run). Query parameters:

| Parameter | Meaning |
|---|---|
| `polarity` | `neg` or `pos`; defaults to the run config polarity |
| `q` | case-insensitive substring over feature index, m/z, RT, quality, compound/name/formula/InChIKey/adduct, library/compound IDs, component/recurrent IDs and pair partner indices |
| `preset` | `ms2`, `spectrum`, `compound`, `annotated`, `unannotated`, `pair`, `clean_pair`, `unpaired`, `mirror_supported`, `network_component`, `network_edge`, `curated`, `accepted`, `rejected` |
| `annotation` | `spectrum`, `compound`, `annotated`, `supported`, `weak`, `rejected`, `none` |
| `mirror` | `supported`, `supported_ambiguous`, `supported_hypothesis_ambiguous`, `weak`, `rejected`, `no_ms2` |
| `network` | `component`, `edge`, `none` |
| `review` | `reviewed`, `accepted`, `rejected`, `deferred`, `none` |
| `min_detected` | minimum number of samples with non-zero consensus intensity |
| `sort` | `index` (default), `mz`, `rt`, `intensity` (desc), `detected` (desc), `ms2` (desc), `annotation` (desc best cosine) |
| `offset`, `limit` | pagination; default 0 / 50, limit capped at 200 |

Invalid enum/sort values return 400. Response shape:

```json
{
  "run_id": "...", "polarity": "neg", "available": true,
  "summary": {
    "total_features": 62287, "with_ms2": 4319,
    "with_spectrum_candidates": 315, "with_compound_candidates": 6556,
    "with_pair": 18737, "clean_pair": 14748, "with_mirror_supported": 276,
    "with_network_edge": 46900, "in_component": 129,
    "with_curation": 0, "curated_accepted": 0
  },
  "artifacts": {
    "consensus": true, "assignment_files": 4, "assignment_rows_used": 10514,
    "isotope_pairs": 19239, "mirror_pairs": 19239,
    "network_nodes": 62287, "network_edges": 35130, "network": true,
    "library_spectrum_candidates": 833,
    "library_compound_candidates": 9718,
    "library_job_id": "job-...", "library": true
  },
  "warnings": ["..."],
  "filter": { "...": "effective filter/sort values" },
  "table": { "total": 0, "all_total": 62287, "offset": 0, "limit": 50, "sort": "index", "rows": [] }
}
```

Row summary fields include consensus geometry/intensity/detection, `pair_role`
(`none`/`light`/`heavy`/`both`), pair/clean-pair counts, best mirror status and
cosine, `ms2_scan_count`/`ms2_sample_count`/`library_observed_scans`, network
component/edge/core-edge counts and recurrent ID, best annotation status/cosine/
compound/TDC/q-value/RT status, compound candidate count and curation decision
counts.

### `GET /api/runs/{id}/features/{index}?polarity=`

Returns the full joined evidence for one consensus row index (404 unknown
feature; `available:false` when consensus is missing): consensus fields and
per-sample rows, isotope chain/monoisotopic record, pairs as light/heavy with
mirror fields, matched assignment scans, network node/component/incident edges
(capped at 50 edges with truncation flag), spectrum candidates (capped at 20),
compound candidates (capped at 20) and curation reviews. Empty candidate/scan/
review lists serialize as `[]`, not `null`.

## Join semantics and boundaries

- **Feature identity** is the 0-based `CONSENSUS` row index of
  `consensus/{polarity}.tsv`, the same index used by isotope, network and
  library artifacts. It is not a stable cross-run identifier.
- **Consensus samples** are mapped from `MAP` rows to manifest samples by m/zML
  file stem; roles/groups come from `dataset-manifest.json` (fallback
  `unknown`). `samples_detected` counts non-zero intensities.
- **Assignment evidence** reads `associate/assignments/{polarity}/*.assignments.csv`
  and keeps only `best_owner=true` rows. For each consensus sample with
  intensity > 0, the nearest assignment feature row within 10 ppm and 5 s of
  the consensus sample m/z/RT is selected and all of its scans are attached
  (deduplicated by sample + scan index). This is a geometry lookup over step 4
  outputs, not a new assignment; features within tolerance may share scans.
  The detail view states this explicitly.
- **Isotope/mirror**: pairs are joined from `isotope/{polarity}/light-heavy-pairs.csv`
  and `mirror/{polarity}/light-heavy-pairs-with-ms2.csv` on
  `light_feature_index|heavy_feature_index`; a pair appears on both light and
  heavy feature views. `clean_pair` means any incident pair with
  `evidence_class=clean`; `mirror_supported` means any incident pair whose
  mirror status starts with `supported`.
- **Network**: nodes map by `feature_index`; edges count both `from` and `to`
  incidences and core edges separately; detail edges include the other feature
  index; components are looked up by `component_id`.
- **Annotation**: the latest succeeded `library_match` job (same selection as
  `GET /api/runs/{id}/annotation`) supplies `library-candidates.csv` and
  `library-compounds-candidates.csv`. Spectrum candidates sort by status
  (`ms2_supported` > `ms2_weak` > `ms2_rejected` > `no_ms2`) then cosine desc;
  compound candidates sort by |m/z error| asc. Best annotation fields come from
  those sorted rows. `has_ms2` uses assignment scans, with library
  `observed_scans` as fallback when assignment files are absent.
- **Missing later-step artifacts** do not fail the endpoint: consensus alone is
  enough to show features; missing pairing/mirror/network/library inputs yield
  empty evidence plus explicit `warnings` and `available:false` artifacts flags.
- **Caching**: a single-entry stamp cache in the manager caches the built index
  per run/polarity; the stamp includes size+mtime of consensus/pair/mirror/
  network/library files, assignment file stats and library job ID, so step
  reruns/revisions invalidate it automatically.
- **Boundaries**: no feature filtering/removal, no identity/FDR admission,
  no replacement for the full MS2 mirror/candidate detail views, and no claim
  that geometry-matched scans are uniquely owned by a consensus feature.

## UI (`web/src/backend/FeatureExplorer.vue`)

Added to the Live Workbench Step 2 (`features_consensus`) below
`LiveRunResults`:

- summary cards (consensus features, MS2 evidence, isotope pairs, mirror
  supported, network evidence, library annotation) + collapsible evidence
  notes when later-step artifacts are missing;
- search input (250 ms debounce), evidence preset select, sort select,
  minimum-detected-samples input, reset, refresh and polarity selector;
- 50-row table with columns Feature / m/z / RT / Intensity / Detected /
  Isotope pair / MS2+mirror / Network / Annotation / Review and pagination;
- clickable rows open the joined detail panel (auto-scrolls into view):
  consensus per-sample table, isotope/mirror pair table, MS2 assignment table,
  network node/edges, library spectrum + compound candidate tables and curation
  reviews; partner feature links load that feature's detail;
- responsive: summary cards and detail grids collapse at 1280/900/620 px;
  tables scroll inside their own wrappers and never cause page overflow.

## Verification (2026-12-24)

- Go unit tests `backend/internal/jobs/feature_explorer_test.go` (fixture with
  4 consensus features): parsing/joins, search by compound and partner index,
  all presets, explicit filters, min-detected, sorting, pagination, detail
  sections, missing-consensus unavailable path and caching.
- Go API assertions in `backend/internal/api/workflow_api_test.go`: list/detail,
  preset filter, unknown feature 404, invalid preset 400, unknown run 404.
- `go test ./...`, `go vet ./...` pass; `bash web/build.sh`: 26 tests pass,
  dev + release builds OK and release isolation scan OK.
- Real gated run on native OpenMS 3.6.0 + cached MoNA/KEGG-gmx libraries (4 real
  negative samples; QA run cleaned afterwards):
  - 62,287 consensus features; 4 assignment files / 10,514 scan links;
    4,319 features with MS2 evidence; 315 library spectrum-candidate features
    (833 rows); 6,556 compound-candidate features (9,718 rows); 18,737 pair
    features (14,748 clean); 276 mirror-supported features; 46,900 features
    with network edges (35,130 edges), 129 in components; 0 curated.
  - First list call ~0.52 s (builds index), cached filter call ~0.01 s,
    detail call ~0.01 s.
  - Playwright at 1440×1000: summary cards, 50 rows, pagination `51–100 of 276`,
    preset `mirror_supported` + sort `annotation` → 276 rows, first feature
    1411 (CITRATE, cosine 0.980, 14 scans, 6 pairs, 4 edges/2 core), detail
    tables populated, search `CITRATE` → 17 rows, `ms2` preset → 4,319 rows,
    0 console/page errors, no demo link.
  - Mobile 390×844: `scrollWidth === clientWidth === 390` before and after
    opening detail (inner table wrapper scrolls independently), 0 errors.
  - Release bundle smoke (`web-release-dist`): Feature Explorer renders without
    legacy/demo content, 6 cards / 50 rows / detail tables, 0 errors.
  - QA scripts/screenshots in build root: `qa-tools/feature-explorer-*.mjs`,
    `qa-tools/shots-redesign/feature-explorer-{1440,detail-1440,mobile-390}.png`.

## Next

Remaining P1 items: deeper QC/pairing step views and parameterized filter
presets (currently QC only assesses and does not drop features).
