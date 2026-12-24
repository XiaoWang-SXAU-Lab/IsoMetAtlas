# Live pathway over-representation (P3) — 2026-12-25

## Scope

Adds a post-annotation, read-only **pathway over-representation (ORA)** panel to
the Live Workbench Step 7 (Annotation, Curation & Release), completing the
"to pathway" part of the original product narrative on live data. It does not
change the seven gated workflow steps or their approvals.

Scientific boundary: this is a **descriptive, curation-dependent derivation**
from manually accepted candidate annotations, not pathway activity, flux,
direction, causality or identity validation.

## Backend (`backend/internal/jobs/pathway.go`)

- `GET /api/runs/{id}/pathway?polarity=`:
  - unknown run → 404; invalid polarity / missing polarity on a both-polarity
    run → 400 (same resolution as other run views);
  - no succeeded `library_match` job or no pathway map → 200
    `available:false` + `reason`;
  - map schema: TSV with `pathway_id`, `pathway_name`, `compound_id`,
    `compound_name` (extra columns ignored; duplicate membership rows
    deduplicated).
- Foreground: only `library_reviews.decision = accepted` entries from the
  latest succeeded library match (pending/rejected/deferred excluded).
  - compound candidates: `kegg_id` from `library-compounds-candidates.csv`
    (fallback library metadata by `compound_id`);
  - spectrum candidates: `library_compound_id` resolved through
    `library-compounds.tsv` next to the spectra path from the job request
    (KEGG ID fallback), plus any candidate `kegg_id` column if present;
  - KEGG compound IDs normalized (`C\d{5}`), deduplicated to unique
    foreground IDs; accepted entries absent from the map or lacking a KEGG ID
    are counted as unmapped with an aggregate warning.
- Statistics:
  - background N = all unique compounds in the supplied pathway map;
  - per pathway: K = pathway size, n = unique foreground IDs, k = hits;
  - hypergeometric upper-tail `P(X >= k)` with log-gamma log-combinations and
    log-sum-exp stabilization;
  - Benjamini-Hochberg FDR over all tested pathways; sorted by p-value, hits
    desc, pathway id; significant = FDR < 0.05;
  - expected = n*K/N, fold = k/expected.
- Response fields: schema_version, run_id, polarity, available,
  map {path,pathway_count,compound_count}, source {accepted/mapped/unmapped
  entries, unique_kegg_ids, accepted_spectrum/compound, source_job_id,
  library_metadata}, summary, foreground [{kegg_id,compound_name,
  compound_names,accepted_entries,pathway_count,pathways}], enrichment
  [{pathway_id,pathway_name,pathway_size,hits,expected,fold_enrichment,
  p_value,fdr,hit_kegg_ids,hit_compounds}], top_pathway?, warnings,
  boundaries, message?.
- Map discovery: `--pathway-map` / `ISOMETATLAS_PATHWAY_MAP`; otherwise
  Manager probes `--library-dir/pathways/kegg-gmx-pathway-compound-map.tsv`,
  `--library-dir/kegg-gmx-pathway-compound-map.tsv`,
  `--library-dir/pathway-map.tsv`. The KEGG-gmx pathway map is **not bundled**
  (KEGG academic/non-commercial licensing; users supply their own TSV).
  Local/cache QA map: `~/Library/Caches/IsoMetAtlas/libraries/pathways/
  kegg-gmx-pathway-compound-map.tsv` (106 pathways, 1,308 compounds), copied
  from the legacy MetMiner-KEGG-gmx-ms1-001 export.
- Deploy/desktop: `deploy/entrypoint.sh`, `packaging/macos/launcher.sh` and
  `deploy/docker-compose.yml` pass `ISOMETATLAS_PATHWAY_MAP` through when set.

## Frontend (`web/src/workbench/LivePathwayPanel.vue`)

- Embedded in Step 7 after Library Review and before Library Release.
- Cards: accepted curated entries/mapped, unique KEGG IDs, background
  compounds/pathways catalog, significant FDR < 0.05 / pathways tested.
- Top pathways horizontal bar chart `-log10(FDR)` (top 10 with ≥1 hit; orange
  for significant); ECharts via shared ChartCard/theme.
- Foreground compound list; searchable/FDR-filterable enrichment table with
  pagination 20/page; hit compounds; boundaries/map provenance in `<details>`.
- Refreshes when run/revision changes, on Library Review `updated` events
  (single and bulk curation now emit), and via explicit refresh; polarity
  selector for both-polarity runs.
- Empty/unavailable states explain missing library job or pathway map; mobile
  layout single column, table scrolls in its own wrapper.

## Tests & real QA

- Go unit tests (`pathway_test.go`): hypergeometric reference values,
  BH q-values, accepted spectrum metadata mapping + compound mapping, unmapped
  handling, foreground/enrichment ordering, unavailable states; API 404 test.
- `go test ./...`, `go vet ./...`: pass.
- `bash web/build.sh`: 26 web tests pass; dev/release build + release fixture
  scan OK.
- Real legacy run `run-20261224-073708-e5e`: accepted 8 compounds from the
  diterpenoid pathway set → 8 unique KEGG IDs, 106 pathways tested, 1
  significant (Diterpenoid biosynthesis FDR 5.36e-12, p 5.06e-14). Reviews
  cleaned afterwards.
- Real gated QA run (`run-20261224-162003-82d`, native OpenMS 3.6.0, 62,287
  consensus features, annotations via MoNA): accepted 2 shared KEGG IDs
  (C00026/C00042) via bulk endpoint → 2 unique IDs, 106 tested, 12 significant;
  top Citrate cycle (TCA cycle) p 1.79e-4 / FDR 7.69e-3.
  Playwright 1440×1000: panel cards, 20 table rows/page, chart canvas, 2
  foreground rows, search `gmx00904` → 1 row (Diterpenoid biosynthesis),
  FDR-only → 12 rows, refresh restored 20 rows; 0 console/page errors.
  390×844: `scrollWidth=clientWidth=390`, panel width 362, table wrapper
  scrolls internally (308/760), chart canvas present, 0 errors.
  Screenshots: `qa-tools/shots-redesign/pathway-panel-1440.png`,
  `pathway-panel-mobile-390.png`, `pathway-workbench-1440.png`; script/output
  `qa-tools/pathway-ui.mjs` / `pathway-ui.out`.
  QA gated run deleted via API and legacy QA reviews removed from store;
  demo project back to 0 reviews, 0 gated runs, 0 releases.

## Limits / next

- Requires a user-supplied pathway map; the app does not download KEGG data.
- ORA depends entirely on curation choices and the map background; it is not
  enrichment of all detected features and not pathway activity inference.
- Legacy functional categories / ClassyFire taxonomy are not part of this
  live panel; optional future work: per-pathway compound detail links,
  cross-run/polarity comparison, and multi-project validation.
