# IsoMetAtlas frontend — real-data contract (v1, 2026-12-18)

Purpose: replace the simulated 29-run demo fixtures with the **real legacy IsoMetAtlas evidence export** while keeping the step-by-step workbench UI. This is a front-end data contract; every number must come from the real artifacts or a clearly documented derivation. No synthetic values.

## Source artifacts (all are real)

- Legacy dashboard evidence export:
  `/Users/shawn/Library/CloudStorage/SynologyDrive-Mac-SKY/IsoMetAtlas_handoff_20261119_1852/05-IsoMetAtlas/04_Dashboard/data/sample-ingest/`
  `summary.json`, `network.json`, `pairs.json`, `annotations.json`, `mirror.json`, `raw.rds`, `manifest.json`.
- Real legacy feature table:
  `.../05-IsoMetAtlas/01_Demo/NEG/Result/Peak_table.csv` (34,551 feature rows × 4 sample intensities).
- Real mzML files (negative-mode subset):
  `.../05-IsoMetAtlas/01_Demo/NEG/Blank/BK_05.mzML`, `.../QC/QC_01.mzML`, `.../Mock/soybean-C12-leaf-1.mzML`, `.../Label/soybean-C13-leaf-1.mzML`.
- Real tuning-pilot artifacts:
  `.../03_Analysis_Artifacts/runs/tuning-pilot-001/metrics.csv` and
  `.../runs/tuning-pilot-001-review/{summary.csv,comparison.csv,REVIEW.txt}`.
- Real KEGG-gmx pathway mapping (old tidymass library):
  `.../03_Analysis_Artifacts/libraries/MetMiner-KEGG-gmx-001/`
  `kegg_gmx_clean_compounds.tsv`, `kegg_gmx_pathway_compound_map.tsv`, `kegg_gmx_pathway_qc.tsv`.
- Optional context: `.../05-IsoMetAtlas/02_IsoMetAtlas/docs/tuning-pilot.md`, `README.md` of the dashboard and
  `.../03_Analysis_Artifacts/context/` notes.

## Scope / honesty

- Real dataset = **4-run negative-mode reference subset** of full-C18: `BK_05`, `QC_01`, `soybean-C12-leaf-1`, `soybean-C13-leaf-1`. No `ISNEG` in this legacy export. State this explicitly wherever counts/scope are shown.
- Full-C18 manifest (29 negative-mode runs) does include `ISNEG` and more blanks/QC/biological runs; do not pretend they are part of this evidence slice.
- Annotation is putative (no standards, no FDR, no independent validation). Preserve that wording.
- ClassyFire was not run in the legacy pipeline. Do not fabricate chemical classes. Use KEGG pathway functional categories as the real functional grouping and label it as such.
- Real annotations come from legacy library scores, not the newer expected demo numbers. Do not copy any number from `web/src/data/demo.js`.

## Selected real entities (use exactly)

- Focus network cluster: `CL0007` (8 nodes: CP25311, CP25444, CP25610, CP26014, CP26086, M415T312_NEG, M463T312_NEG, M464T312_NEG).
- Focus node: `D717536366902097f22bfad9d839defdf:CP26086` (label `M461T312_3_NEG`, daidzin, ms2_hit, PlantCyc-gma).
- Focus pair: `P01092` (light 461.1105, heavy 482.1810, RT 311.92, 21 C, label_p 0.9647).
- Focus annotation / observed MS2: `CP26086` / `P01092`; library spectra are the 12 mirror rows for CP26086 in `mirror.json`.
- Focus legacy tuning baseline: `baseline` profile (retained; no profile automatically applied).
- Focus sample roles: `BK_05` = blank, `QC_01` = qc, `soybean-C12-leaf-1` = mock (¹²C), `soybean-C13-leaf-1` = label (¹³C).

## File 1 — `web/src/data/real.js`

ESM, browser-safe, deterministic, no imports except maybe a local helper. Export `realProject` and `realData` (`realData.project === realProject`). Keep file readable; generated numeric blocks may be long. Put provenance comments beside derived fields.

### `project`
```js
{
  id: 'isometatlas-home-20261120',
  name: 'Soybean ¹³C · real reference run',
  code: 'IMT-REAL-NEG-04',
  path: '/Users/shawn/Library/CloudStorage/SynologyDrive-Mac-SKY/IsoMetAtlas_handoff_20261119_1852/05-IsoMetAtlas/04_Dashboard',
  species: 'Glycine max',
  tissue: 'Leaf',
  description: 'Real legacy IsoMetAtlas evidence export — 4-run negative-mode subset of the full-C18 ¹³C labeling experiment: BK_05, QC_01, soybean-C12-leaf-1 and soybean-C13-leaf-1.',
  scopeNote: '4 of 29 negative-mode runs. The full C18 manifest includes ISNEG; this legacy evidence export does not.',
  polarity: 'negative',
  method: 'C18 · DDA · Orbitrap · xcms CentWave + legacy tidymass/MS2 evidence export',
  operator: 'Legacy IsoMetAtlas dashboard',
  createdAt: '2026-11-20',
  lastRun: '2026-11-20T03:10:09+08:00',
  dataMode: 'real',
  evidenceSchema: 'isometatlas-dashboard-1',
  sourceRuns: [...as in summary.source_runs...],
  fullManifest: { polarity: 'negative', samples: 29, qc: 7, blank: 3, is: 1, c12: 9, c13: 9, isSample: 'ISNEG' }
}
```

### `samples` (4; fields must match current store/init usage)
`{ id, fileName, path, group: 'Blank'|'QC'|'C12'|'C13', role: 'blank'|'qc'|'mock'|'label', tissue, replicate, polarity: 'negative', injection, sizeMB, ms1Scans, ms2Scans, status: 'valid'|'advisory', note }`
- `id`: `BK_05`, `QC_01`, `soybean-C12-leaf-1`, `soybean-C13-leaf-1`.
- `fileName`: actual mzML names above. `path`: `NEG/Blank/BK_05.mzML` etc.
- injection order from legacy sample keys: S1 BK_05 → 1, S2 QC_01 → 2, S3 soybean-C12-leaf-1 → 3, S4 soybean-C13-leaf-1 → 4.
- tissue: blank `—`, QC `pool`, light/heavy `leaf`; replicate: blank null, others 1.
- sizeMB / ms1Scans / ms2Scans: compute from the real mzML (pyteomics/runtime) or metadata; report actual MS1/MS2 scan counts and actual file size in MB. `status: 'advisory'` only if there is a real advisory; otherwise valid. Can set note for blank/QC e.g. ''.

### `validation`
Actually computed from files/meta, not invented:
```js
{
  status: 'passed', // with advisories
  score: <derived, e.g. 100 - 6*warnings, capped>,
  summary: { passed, warnings, failed: 0 }, // must match checks
  checks: [
    { id, title, detail, status: 'pass'|'warn', value, meta }
  ], // 6–8 real checks
  advisories: [
    { title, detail, sample, level: 'warn'|'info' }
  ] // at least: 4-run subset (info), single QC (warn)
}
```
Suggested real checks: mzML inventory 4/4; readable/parsed 4/4 (MS1 & MS2 counts); role mapping 4/4; full-manifest scope 4/29 (warn); replicate/IS coverage (warn); polarity consistency 4/4; scan/RT window sanity. Every detail must be true to these files.

### `peak`
```js
{
  metrics: { features: 34551, peaks: 52041, profiles: 4, retainedProfile: 'baseline', biologicalPeaks: 22109, blankPeaks: 2230, edgeWarnings: 251, baselineUnmatched: 0, completeAcrossAll: 473 },
  tuning: [
    { id:'baseline', label:'Baseline', parameters:{ ppm:15, peakwidth:'5–30 s', snthresh:10, noise:500, prefilter:'3 / 500', integrate:2, mzdiff:0.01 }, biologicalPeaks, blankPeaks, edgeWarnings, baselineUnmatched, totalSeconds },
    { id:'ppm8', ... }, { id:'width3_20', ... }, { id:'sn5', ... }
  ],
  decision: 'Baseline retained. The pilot did not establish a better global profile; no profile was applied automatically.',
  bySample: [ { sample:'BK_05', role:'blank', group:'Blank', quantified, missingPct, totalIntensity, medianIntensity } ...4 ],
  density: { rtBins:[numbers...], mzBins:[numbers...], cells:[[rtIdx,mzIdx,count], ...] }, // real 2D histogram of Peak_table mzmed/rtmed; include bin centers and counts; e.g. 44×36 bins
  table: [ { rank, peakId, mz, rt, npeaks, blank, c12, c13, qc } ] // top 20 by max intensity; numeric or null; actual peak.name/mzmed/rtmed
}
```
`tuning` numbers from `review/summary.csv`; `parameters` are the real CentWave profile definitions from `docs/tuning-pilot.md`/config; `totalSeconds` = sum of `seconds` from `metrics.csv` for that profile (document it). `features`/`peaks` from real `Peak_table.csv` (features = row count; peaks = sum npeaks; document that legacy summary's peaks may differ slightly). `bySample` from Peak_table: quantified = non-NA count, missingPct, totalIntensity (sum detected intensities), medianIntensity. Density bins should use real feature values. No `landscape`/`sensitivity` keys needed if not truthful; new view will consume this shape.

### `qc`
```js
{
  metrics: { features: 34551, samples: 4, completeAll: 473, medianPairwiseCorrelation, c12QcCorrelation, c13QcCorrelation, blankQcMedianRatio, blankQcLowPct, pairedFeatureCount: 1107, singleQc: true },
  correlation: { samples:['soybean-C12-leaf-1','soybean-C13-leaf-1','QC_01','BK_05'], labels:['¹²C leaf','¹³C leaf','Pooled QC','Blank'], values:[[4×4]], method:'Pearson r on log10 intensity for features detected (>0) in both runs' },
  completeness: [ { detectedIn:1, count:23664 }, {2:8485}, {3:1929}, {4:473} ],
  blankQc: { pairedFeatureCount:1107, medianRatio, lowSharePct, bins:[{ bin:'<0.05', count }, ...] } // ratios Blank/QC across features with both >0; bins per your choice summing to pairedFeatureCount
  table: [ { sample, label, role, group, features, missingPct, totalIntensity, medianIntensity } ...4 ],
  limitations: [ 'Only one QC injection is present ...', 'Blank-positive features are widespread ...' ]
}
```
Use real computed values from Peak_table (our quick check: complete all 473; correlations .688/.634 etc; blank/QC median 0.81; paired 1107). Keep whatever exact numbers your script finds. `medianPairwiseCorrelation` over all 6 off-diagonal pairs.

### `pairing`
```js
{
  metrics: { pairRows: 7404, candidates: 2561, networkHypotheses: 4843, withNetworkSupport: 1046, annotated: 522, ms2Hits: 64, ms1Only: 458, ms1CarbonConflicts: 538, unannotated: 1501 },
  selected: { pairId:'P01092', nodeId, lightId, heavyId, compound:'daidzin', library:'PlantCyc-gma', annotationStatus:'ms2_hit', lightMz, heavyMz, modelModeMz, rt, z:1, carbon:21, labelP, mockArea, labelArea, qcArea, blankArea, evidenceLayer, evidenceClass, networkPairId:'NP05300', annotationCarbons:21, annotationCarbonStatus:'match' },
  scatter: [ { pairId, carbon, labelP, annotationStatus, evidenceClass, rt } ... ] // the 2,561 uniform candidates
  layers: [ { id, label, count } ... ] // evidence_layer counts over all 7,404 pair rows
  candidateStatus: [ { status, label, count } ... ] // counts among candidates (MS2-level/MS1-only/MS1 C-conflict/unannotated...)
  table: [ { rank, pairId, compound, library, annotationStatus, lightMz, heavyMz, rt, carbon, labelP, mockArea, labelArea, qcArea, blankArea, evidenceLayer, evidenceClass } ... ] // 20 real candidates (prefer annotated + high label_p; include P01092 and P01093 etc)
  limitations: [...]
}
```
Counts must match `pairs.json`; `annotated`/`ms2Hits` etc = accepted candidates (annotation_status in ms2_hit, ms1_only_hit, ms2_carbon_conflict) = 522; MS2-level should include the one ms2 carbon conflict but label accordingly. Verify numbers against summary.json and actual data.

### `network`
```js
{
  metrics: { nodes:13903, clusteredNodes:5155, singletons:8636, clusters:2105, largestCluster:13, coreEdges:3091, contextEdges:1470, edges:4561, isotopeEdges, adductEdges, isfEdges, annotatedNodes, ms2Nodes, ms1Nodes },
  selected: {
    clusterId:'CL0007',
    selectedNodeId:'D717536366902097f22bfad9d839defdf:CP26086',
    nodeCount: 8,
    nodes: [ { id, shortId, label, mz, rt, cluster, clusterSize, annotationStatus, compound, library, formula, carbons, degree, isfDegree, isCandidate, isAnnotated, networkRole, mockArea } ...8 ],
    edges: [ { id, source, target, fromLabel, toLabel, type:'isotope'|'adduct'|'isf', annotation, neutralLoss, deltaMz, deltaPpm, rtDiff, coreEdge } ... all 11 intra-cluster edges ],
    incidentEdges: [ ... the 4 edges touching selectedNodeId ... ]
  },
  sizeDist: [ { size:'2', count:... }, ... up to '13' ], // real component-size distribution (2105 clusters, sizes 2..13, no singletons)
  evidence: [ { type:'Isotope', count:2997, core:?, context:? }, ...3 ], // count all edges by type, split core/context using core_edge
  statusMix: [ { key:'ms2', label:'MS2-level', count:... }, ... ] // node annotation_status groups; sum 13903
  atlas: [ { rt, mz, status:'ms2'|'ms1'|'conflict'|'none', cluster, selected: boolean } ... all 13,903 nodes or a deterministic representative sample; if sampled state `atlasSampled:true` and keep selected cluster always. Prefer all nodes if file size allows. ],
  table: [ { rank, cluster, nodes, edges, coreEdges, contextEdges, isotope, adduct, isf, annotatedNodes, ms2Nodes, topCompound, mzRange, rtRange, focus } ... top 14 clusters by size ],
  limitations: [...]
}
```
`selected.edges` = edges both endpoints in CL0007 (count 11). `incidentEdges` = all edges touching CP26086 (4, incl E03559 ISF outside cluster). Evidence counts must sum to 4561; core+context = 3091/1470. `statusMix` from nodes. `table` top 14 cluster rows; `focus:true` for CL0007 even if not top 14 (it is size 8, likely in top 14? check). Include annotations that are real; `topCompound` from node with best annotation or biggest molecule; real.

### `annotation`
```js
{
  metrics: { candidates:2561, accepted:522, ms2Level:64, ms1Only:458, ms1CarbonConflicts:538, unannotated:1501, annotatedNodes:<count of nodes is_annotated>, medianScore, libraries:5, mirrorSpectra:64 },
  selected: {
    nodeId:'D717536366902097f22bfad9d839defdf:CP26086', pairId:'P01092', component:'CL0007',
    metabolite:'daidzin', formula:'C21H20O9', adduct:'(M+FA-H)-', carbons:21, observedMz:461.110525979134, theoreticalMz: <computed from formula+adduct if reliable, else null>, mzError: <source value if real>, rt:311.918792724609, score:0.768827755124457, source:'PlantCyc-gma', libraryId:'plantcyc_gma_ms2', labId:'CPD-3424', ce:'MassBank__PR040203__Ramp_5-60_V', confidence:'MS2-level', annotationStatus:'ms2_hit', carbonStatus:'match', modelCarbon:21, selectedCarbon:21, inchikey: <if available from another real annotation for daidzin; else null>, keggId:null, hmdbId:null, cas:null,
    mirrorLibrary: [ { mz, intensity, libraryId, compound, ce } ...12 rows from mirror.json for CP26086 ],
    evidence: [ { label, value, detail, status:'pass' } ... 3–4 real evidence observations ],
    alternatives: [] // optional; only real alternatives from candidate-annotation runs if readily available, else []
  },
  scatter: [ { name, ppmError, score, status:'MS2-level'|'MS1-only'|'MS2 C-conflict'|'MS1 C-conflict', source, selected } ... ],
    // include all 2,561 candidate annotations with score/mz_error where real; derive ppmError only if source `mz_error` supports it and document unit. `status` mapping from annotation_status.
  sources: [ { source:'PlantCyc-gma', ms2, ms1Only, total } ...5 ], // accepted annotations by library; sums 522
  table: [ { rank, compound, formula, carbons, library, adduct, mz, rt, score, mzError, status, selected } ...22 ], // top 22 real accepted annotations; rank1 = selected daidzin; include MS2-level and MS1-only mix
  limitations: ['Putative library annotations; no standards/FDR...', 'ClassyFire / chemical taxonomy was not run...', ...]
}
```
`observedMz`, `theoreticalMz`, `mzError` should be consistent if possible; if exact ppm cannot be derived, set `mzError` from real annotation field and label in UI accordingly. Do not fabricate. `evidence` uses only real facts: mirror score? We don't know cosine; library score .7688; carbon match; MS2-level; precursor/mz error if real; isotope/co-elution evidence from pair fields; compound provenance. Avoid claiming "matched fragments" until observed MS2 is compared; trace agent handles observed; we can have view compute matched count after extracting. Could include `mirrorLibrary` count 12. Evidence e.g. "Library score 0.7688 · PlantCyc-gma", "MS2-level hit · library spectrum has 12 peaks", "Carbon consistency · 21 = model C21", "Pair co-elution · RT 311.92 s, label_p 0.965". Real.

### `pathway`
Derived real ORA, documented. Use accepted annotations (522) → KEGG-gmx mapping via kegg_id or compound name→`kegg_gmx_clean_compounds.tsv`; background = 1,308 compounds in KEGG gmx pathway map; pathways = `kegg_gmx_pathway_compound_map.tsv` (unique compound membership). Hypergeometric ORA, BH across tested pathways. Exclude nothing unless documented; you may exclude trivial global pathways? Prefer keep real but view can filter; include `significant` flag. Define:
```js
{
  metrics: { annotatedMetabolites:522, mappedMetabolites: <accepted with ≥1 pathway>, mappedKeggIds:<unique ids mapped>, pathwaysTested, significantPathways, topPathway, categoryCount },
  method: 'Real legacy accepted annotations mapped to KEGG-gmx pathway compound map; hypergeometric over-representation, BH FDR; background = 1,308 pathway-mapped KEGG-gmx compounds.',
  enrichment: [ { id:'gmx00943', mapId:'map00943', pathway, category, hits, pathwaySize, richFactor, pValue, fdr, significant, metabolites:[names] } ... top 16 or all tested pathways sorted by fdr then richFactor ],
  classes: [ { name:'Secondary metabolite biosynthesis', count:... } ... ], // KEGG pathway functional categories; define categoryCount; count = mapped accepted metabolites in that category (document assignment rule; compound can count in one category via primary pathway or unique? use one category per compound or distinct compounds per category; sum can exceed mapped if overlapping — state in comments; prefer unique compound count per category with documented assignment)
  sankey: { nodes:[{name,kind:'class'|'pathway'}], links:[{source,target,value}] }, // functional category → top significant pathways; value = hits; sums consistent
  table: [ same rows as enrichment top 14 ],
  classNote: 'ClassyFire was not run in the legacy pipeline; classes shown here are KEGG pathway functional groups.',
  limitations: [...]
}
```
If ORA yields very few significant pathways, set `significantPathways` to actual and UI must handle. Include at least top 14 rows if available. Top pathway should be actual most significant (could be "Biosynthesis of secondary metabolites"/"Metabolic pathways"). 

## File 2 — `web/src/data/realTraces.js` (owned by trace-curator, not data-curator)

```js
export const realTraces = {
  meta: { source:'Native mzML RT; pyteomics extraction; ppm 8; rtWindow 30; mzWindow ...', extractedAt, files: {...}, note:'Traces extracted from the real 4-run legacy mzML subset.' },
  network: {
    clusterId:'CL0007', selectedNodeId:'D717...:CP26086', sample:'soybean-C12-leaf-1',
    eic: [ { nodeId, label, mz, rt, points:[[rt, intensity], ...] } ... for selected + 5 cluster members ],
    ms1: [ { nodeId, label, mz, rt, peaks:[[mz,intensity], ...] } ... for selected node + its incident neighbors + cluster members, mock sample, mz_window 300 ],
  },
  pairing: {
    pairId:'P01092', lightMz, heavyMz, rt,
    eic: [ 
      { key:'mock-light', sample:'soybean-C12-leaf-1', role:'mock', target:'light', mz:lightMz, points:[[rt,int],...] },
      { key:'label-heavy', ... }, { key:'qc-light', ... }, { key:'qc-heavy', ... }, { key:'blank-light', ... } maybe blank heavy too
    ],
    ms1: { light: { sample:'soybean-C12-leaf-1', mz:lightMz, rt, apexRt, peaks:[[mz,int],...] }, heavy: { sample:'soybean-C13-leaf-1', mz:heavyMz, rt, apexRt, peaks:[[mz,int],...] } },
  },
  annotation: {
    nodeId:'D717...CP26086', pairId:'P01092', compound:'daidzin',
    observedMs2: { sample:'<chosen sample, likely mock/label/qc>', scanIndex, rt, precursorMz, collisionEnergy?, peaks:[[mz,intensity],...] }
  }
}
```
Keep points manageable (EIC ~100–400 scans; MS1 ≤500 peaks; MS2 ≤400 peaks). Extraction details:
- EIC: MS1 scans within ±30 s of target RT; sum intensities of peaks within 8 ppm of target m/z; x native RT (seconds); include zeros for scans with no hit.
- MS1: scan nearest target RT; keep peaks within ±300 m/z window (network) or ±80 (pairing) of target m/z; top 500 by intensity then sort by m/z.
- Network EIC: selected + 5 cluster members (selected first, then members sorted by degree maybe) from `soybean-C12-leaf-1`; include at least those 6. MS1: selected + its 4 incident neighbors + remaining cluster nodes; all in mock.
- Pairing EIC: for selected pair P01092, extract light target in mock/qc/blank and heavy target in label/qc/blank (6 traces); ms1 for light in mock and heavy in label at their real apex RT.
- Annotation observed MS2: find MS2 scan whose precursor is within 10 ppm of 461.1105 and RT within 15 s of 311.92, choose nearest RT (try mock, label, qc, blank order); top 400 peaks by intensity then sort m/z. Include scan index/rt. If no scan qualifies, record `null` and report.
- Verify extracted EIC apex for CP26086 mock is near RT 311.9 and has substantial intensity; include summary in completion message.


---

## Delivery notes (2026-12-18, actual implementation)

### What was delivered

- `web/src/data/real.js` — pure-literal browser-safe ESM, **2,221,958 bytes**, 9 top-level sections
  (`project`, `samples`, `validation`, `peak`, `qc`, `pairing`, `network`, `annotation`, `pathway`);
  `realProject === realData.project`. Deterministic builder: `web/src/data/build-real-data.py`.
  Independent data verification: **223/223 checks pass**, no NaN/Infinity.
- `web/src/data/realTraces.js` — **196,732 bytes**, real native-RT traces (EIC/MS1/MS2) extracted by
  pyteomics from the four real mzML runs; helpers and cross-checks in `web/src/data/build-traces/`.
- Seven real step views under `web/src/steps/real/`, real sidebar config
  `web/src/components/sidebar/RealStepConfig.vue`, real copy in `web/src/data/steps.js`, and a
  read-only real evidence store in `web/src/store/workspace.js`. The earlier simulated demo files are
  archived and no longer imported by the app.
- Real-data tests: `web/test/real-data.test.mjs` (9 tests); existing tests retained. `npm test` 22/22.

### Reconciliation decisions / deviations from the first draft above

- **Validation:** 8 real checks → 6 pass + 2 warn (full-manifest scope 4/29; replication 1 QC · 0 IS);
  score 88; 4 advisories. The 2 failing checks are scope limitations, not data errors.
- **Network node counts:** 13,903 nodes = 5,155 clustered + 8,636 singletons + **112
  `candidate_not_in_network`** nodes (unclusteredNodes 8,748). `summary.json` reports 13,791 because
  it omits those 112; both values and a `reconciliation` string are carried in the real data module.
  Never show 13,791 as the node total without that note.
- **Network focus:** `CL0007` = 8 nodes, 11 intra-cluster edges (8 core + 3 context; 5 isotope + 6
  adduct), 4 incident edges touching `CP26086`, including `E03559` (ISF, `M503T312_NEG` is a context
  node outside the cluster). The graph shows 9 nodes (cluster + 1 context node).
- **Annotation:** 522 accepted = 64 MS2-level (63 `ms2_hit` + 1 `ms2_carbon_conflict`) + 458
  MS1-only; 538 MS1 carbon conflicts; 1,501 unannotated. `annotation.scatter` contains all 2,561
  candidates with a fifth status `Unannotated` (2,039 rows have null score; only 522 are scored).
  `mirrorLibrary` for CP26086 has 12 peaks; observed MS2 has 28 peaks (all present), **9/12 library
  peaks match at ±10 ppm** (no cosine claimed). `sources` = MassBank 154, PlantCyc-gma 139,
  KEGG-gmx 99, HMDB 81, MoNA 49 (sums 522; MS2 64 / MS1-only 458).
- **Pairing:** table rank 1 = P01092 daidzin, rank 2 = P01093 (unannotated, kept for contrast), then
  18 top annotated candidates; `candidateStatus` keeps 5 raw statuses (MS2-level is 63 hit + 1 carbon
  conflict = 64) and the view merges them for display. Layer counts are 2,346 paired envelope + 215
  raw-only + 4,843 network hypothesis = 7,404.
- **Pathway (derived):** 522 accepted → **132 mapped rows / 85 unique KEGG IDs** (128 via `kegg_id`,
  4 via exact name) → **106 tested pathways** (3 QC-only pathways with 0 background compounds are
  excluded) over a **background of 1,308**; hypergeometric + BH → **1 significant**,
  `gmx00940 Phenylpropanoid biosynthesis` (10/36 hits, RF 0.278, FDR 0.00529); next is
  `gmx00950 Isoquinoline alkaloid biosynthesis` (FDR 0.0505, not significant). 12 KEGG BRITE
  functional categories (overlapping compound counts, sum 183 ≠ 85). The Sankey shows the top 8
  pathways **by FDR**, not only the single significant pathway, and says so. ClassyFire not run.
- **Traces:** mzML `scan start time` uses `unitName="minute"` → native RT seconds = minutes × 60
  (cross-checked against legacy `raw.rds`). Every EIC has **72 points** (all MS1 scans in ±30 s;
  ~0.83 s spacing; zeros kept, no interpolation or widening). CP26086 mock EIC apex is **310.615 s /
  105,162,552** (1.30 s before the 311.919 s feature RT; target-nearest scan 312.274 s = 81.27M).
  Pairing light/heavy EICs peak at 310.615 s / 311.045 s; blank-heavy is 72 real zeros. Observed
  MS2: mock, scan 2628, RT 311.904 s, precursor 461.1106 (+0.151 ppm), CE 40, 28 peaks. Network
  EIC includes all 8 CL0007 nodes; network MS1 includes 9 spectra (selected + 4 incident neighbors
  incl. M503T312_NEG + remaining cluster nodes), all at mock scan 2632 / RT 312.274 s, top 500 peaks
  within ±300 m/z. Pairing MS1: light mock apex scan 2618 (236 peaks), heavy label apex scan 2625
  (214 peaks), ±80 m/z.
- **Size units:** `samples[].sizeMB` uses MiB (60.84/60.73/60.96/60.90), totaling 0.24 GB at 1024.
- **Peak table:** summed `npeaks` = 52,041, while legacy `summary.json` reports 52,124 (Δ83) — both
  are reported in the data module and UI footnote, not silently reconciled.
- **Legacy `S_*`/dashboard IDs:** not used for new content. All displayed values come from the real
  4-run legacy export or explicitly documented derivations (correlation, density, ORA, source sums).

### UI boundary

The front-end is a **read-only evidence viewer**: step buttons replay the stored real evidence with
progress feedback; uploaded files only affect the project input inventory and never trigger
recomputation. This is stated in the topbar/footer, step empty states and `web/README.md`. No live
backend exists yet for the real v1 workbench.
