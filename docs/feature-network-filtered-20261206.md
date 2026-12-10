# Feature network on a blank/QC/intensity-filtered consensus table

Date: 2026-12-06

Status: implemented, unit-tested and run on the full C18 negative/positive
consensus tables. This is candidate-evidence analysis for review, not identity,
FDR or library validation.

## Why

The 2026-12-02 feature-network prototype ran on the unfiltered OpenMS consensus
tables (135,314 negative / 150,458 positive features). Those counts are
descriptive outputs of an unfiltered table, not a recall estimate. The next
planned step was to add a blank/QC/intensity filter layer and compare component
counts with the legacy 13,791-node Mock feature-network prototype.

This document covers:

1. the new `scripts/filter_consensus.py` filter/audit layer;
2. feature-network runs on several filter presets;
3. retention of the existing clean isotope pairs and MS2-supported pairs;
4. an exploratory overlap with the legacy Mock-node prototype.

## Filter layer

`scripts/filter_consensus.py` reads an OpenMS `TextExporter` consensus TSV and
writes:

| Artifact | Content |
|---|---|
| `filtered-consensus.tsv` | same comment/header/MAP lines; only passing `CONSENSUS` rows |
| `filter-audit.csv` | one row per valid input feature with every metric and pass/fail flag |
| `filter-summary.json` | options, sample counts, thresholds, drop counts and SHA-256 hashes |

The audit maps `input_feature_index` (the engine's consensus feature index) to
`output_feature_index` in the filtered table. Malformed `CONSENSUS` rows are
preserved and counted in `invalid_rows`, not silently deleted.

### Sample groups and metrics

Sample groups mirror `engine/src/isotope.rs` (`SampleGroup::from_filename`):
C12, C13, QC, IS, blank and other. For each feature:

- `c12_fraction`, `c13_fraction`: fraction of C12/C13 samples with intensity > 0;
- `labeled_group_fraction`: `max(c12_fraction, c13_fraction)`;
- `biological_fraction`: positive fraction across C12+C13;
- `qc_fraction`: positive fraction across QC;
- `biological_median_intensity`: median of positive C12/C13 intensities;
- `blank_fraction` and `blank_max_intensity`: from matching blank featureXML;
- `blank_ratio`: `blank_max_intensity / biological_median_intensity`.

### Blank matching

Blank files are separate featureXML inputs. The tool compares the consensus
`mz_cf`/`rt_cf` with each top-level blank feature within
`--blank-mz-tol-ppm` (default 10) and `--blank-rt-tol-seconds` (default 6).
A match counts only when the blank feature intensity is > 0. Subordinate
features are ignored, matching the engine's featureXML parser. Blanks were not
used as alignment anchors, so this is an approximate m/z/RT screen, not a
sample-matched peak-shape test.

### Opt-in filters

All thresholds default to no-op:

| Flag | Meaning |
|---|---|
| `--min-qc-fraction` | minimum positive fraction across QC samples |
| `--min-c12-fraction` / `--min-c13-fraction` | group-specific presence |
| `--min-labeled-group-fraction` | `max(C12, C13)` presence; appropriate for light/heavy data |
| `--min-biological-fraction` | union C12+C13 presence |
| `--min-bio-median-intensity` | absolute intensity floor |
| `--min-bio-median-quantile` | dataset-relative intensity floor (q-quantile of the per-feature medians) |
| `--max-blank-fraction` | maximum fraction of blank files with a hit |
| `--max-blank-ratio` | maximum blank max intensity / biological median |

`--min-labeled-group-fraction` exists because a heavy feature is expected to be
absent from C12; a union or C12-only fraction would remove genuine C13 partners.
The C12-only presets below are kept only for the legacy Mock comparison and are
**not suitable as isotope-network input**.

### Presets used here

| Preset | Filter flags | neg features | pos features |
|---|---|---:|---:|
| `full` | none | 135,314 | 150,458 |
| `labeled` | labeled-group ≥ 0.5 | 32,910 | 37,273 |
| `labeled-no-blank` | labeled-group ≥ 0.5; blank fraction = 0 | 29,436 | 32,955 |
| `labeled-qc` | labeled-group ≥ 0.5; QC ≥ 0.5 | 17,303 | 18,686 |
| `labeled-qc-no-blank` | labeled-group ≥ 0.5; QC ≥ 0.5; blank fraction = 0 | 14,721 | 15,628 |
| `labeled-qc-ratio` | labeled-group ≥ 0.5; QC ≥ 0.5; blank ratio ≤ 0.1 | 15,216 | 16,009 |
| `labeled-qc-no-blank-int25` | `labeled-qc-no-blank`, then bio-median q25 | 11,041 | 11,721 |
| `bio-qc` | biological fraction ≥ 0.5; QC ≥ 0.5 | 11,595 | 13,708 |
| `bio-qc-no-blank` | biological fraction ≥ 0.5; QC ≥ 0.5; blank fraction = 0 | 9,426 | 10,994 |
| `c12-no-blank` | C12 ≥ 0.5; blank fraction = 0 | 15,309 | 17,495 |
| `c12-qc-no-blank` | C12 ≥ 0.5; QC ≥ 0.5; blank fraction = 0 | 8,009 | 8,961 |

`labeled-qc-no-blank-int25` is a two-stage run: the second call reads
`labeled-qc-no-blank/filtered-consensus.tsv`, so its intensity quantile is
relative to that filtered table, not the full consensus table.

## Commands

Example for the recommended `labeled-no-blank` preset (negative mode):

```sh
python -X utf8 scripts/filter_consensus.py \
  --consensus work/full-c18/consensus/consensus-neg-002/neg.tsv \
  --out-dir work/full-c18/filtered/neg-labeled-no-blank \
  --blank-featurexml \
    work/full-c18/baseline/baseline-both-002/neg/features/BK_05.featureXML \
    work/full-c18/baseline/baseline-both-002/neg/features/BK_06.featureXML \
    work/full-c18/baseline/baseline-both-002/neg/features/BK_07.featureXML \
  --blank-mz-tol-ppm 10 --blank-rt-tol-seconds 6 \
  --min-labeled-group-fraction 0.5 --max-blank-fraction 0.0

"$ENGINE" feature-network \
  --consensus work/full-c18/filtered/neg-labeled-no-blank/filtered-consensus.tsv \
  --adducts configs/relations/adducts-negative.csv \
  --losses configs/relations/neutral-losses.csv \
  --out-dir work/full-c18/feature-network-filtered/neg-labeled-no-blank \
  --mz-tol-ppm 5 --rt-tol-seconds 3 \
  --min-shared-samples 3 --min-correlation 0.75 --strong-correlation 0.90
```

Positive mode uses `pos.tsv`, `BK_01..BK_04.featureXML` and
`adducts-positive.csv`. All presets use the same network tolerances.

## Network counts

Negative mode:

| preset | features | edges | strong | core | components | dedup features | clustered % | recurrent clusters |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| full | 135,314 | 86,905 | 3,177 | 1,169 | 657 | 1,352 | 1.0% | 26,583 |
| labeled | 32,910 | 26,330 | 1,681 | 748 | 373 | 778 | 2.4% | 6,239 |
| labeled-no-blank | 29,436 | 22,078 | 1,281 | 525 | 277 | 571 | 1.9% | 5,732 |
| labeled-qc | 17,303 | 13,340 | 1,303 | 602 | 292 | 611 | 3.5% | 3,395 |
| labeled-qc-no-blank | 14,721 | 10,353 | 943 | 398 | 205 | 423 | 2.9% | 2,968 |
| labeled-qc-ratio | 15,216 | 11,199 | 1,152 | 513 | 249 | 521 | 3.4% | 3,051 |
| labeled-qc-no-blank-int25 | 11,041 | 7,239 | 804 | 352 | 181 | 374 | 3.4% | 2,223 |
| bio-qc | 11,595 | 8,205 | 683 | 380 | 179 | 374 | 3.2% | 2,302 |
| bio-qc-no-blank | 9,426 | 5,917 | 427 | 224 | 112 | 231 | 2.5% | 1,920 |
| c12-no-blank | 15,309 | 12,434 | 697 | 410 | 189 | 394 | 2.6% | 2,947 |
| c12-qc-no-blank | 8,009 | 6,092 | 519 | 318 | 143 | 299 | 3.7% | 1,602 |

Positive mode:

| preset | features | edges | strong | core | components | dedup features | clustered % | recurrent clusters |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| full | 150,458 | 118,295 | 7,740 | 2,636 | 1,259 | 2,621 | 1.7% | 27,892 |
| labeled | 37,273 | 40,906 | 4,700 | 1,909 | 848 | 1,789 | 4.8% | 6,349 |
| labeled-no-blank | 32,955 | 33,665 | 3,694 | 1,381 | 640 | 1,334 | 4.0% | 5,806 |
| labeled-qc | 18,686 | 21,293 | 3,641 | 1,587 | 698 | 1,469 | 7.9% | 3,335 |
| labeled-qc-no-blank | 15,628 | 16,227 | 2,734 | 1,108 | 510 | 1,059 | 6.8% | 2,881 |
| labeled-qc-ratio | 16,009 | 17,463 | 3,177 | 1,322 | 577 | 1,219 | 7.6% | 2,942 |
| labeled-qc-no-blank-int25 | 11,721 | 11,954 | 2,416 | 1,006 | 466 | 965 | 8.2% | 2,206 |
| bio-qc | 13,708 | 14,682 | 2,404 | 1,080 | 480 | 1,004 | 7.3% | 2,547 |
| bio-qc-no-blank | 10,994 | 10,447 | 1,634 | 666 | 317 | 649 | 5.9% | 2,101 |
| c12-no-blank | 17,495 | 17,314 | 1,702 | 1,039 | 446 | 941 | 5.4% | 3,190 |
| c12-qc-no-blank | 8,961 | 8,671 | 1,300 | 787 | 338 | 709 | 7.9% | 1,713 |

The `full` runs reproduce the 2026-12-02 counts exactly (`neg-009` and
`pos-007`), so the comparison is against the same network implementation.

Component sizes remain small: negative `labeled-no-blank` has 260 size-2,
17 size-3 and no size-4+ components; positive `labeled-no-blank` has 590
size-2, 46 size-3 and 4 size-4+ components. The full tables are dominated by
size-2 components as well (620/657 negative; 1,167/1,259 positive).

## Retention of isotope-pair evidence

The filter must not remove the light/heavy evidence it is meant to support.
Two reference sets are used:

- `light-heavy-pairs-clean.csv` (5,114 neg / 5,173 pos clean pair rows);
- the 2026-12-04 fragment-shift mirror at `--min-cosine 0.85`
  (`real-neg-frag-c85` / `real-pos-frag-c85`: 323 neg / 295 pos
  supported + supported_ambiguous rows).

| polarity | preset | clean pairs both kept | % | c85 supported both kept | % |
|---|---|---:|---:|---:|---:|
| neg | full | 5,114/5,114 | 100.0% | 323/323 | 100.0% |
| neg | labeled | 5,114/5,114 | 100.0% | 323/323 | 100.0% |
| neg | labeled-no-blank | 4,373/5,114 | 85.5% | 246/323 | 76.2% |
| neg | labeled-qc | 2,127/5,114 | 41.6% | 293/323 | 90.7% |
| neg | labeled-qc-no-blank | 1,714/5,114 | 33.5% | 220/323 | 68.1% |
| neg | labeled-qc-ratio | 1,962/5,114 | 38.4% | 274/323 | 84.8% |
| neg | labeled-qc-no-blank-int25 | 1,405/5,114 | 27.5% | 207/323 | 64.1% |
| neg | bio-qc | 1,102/5,114 | 21.5% | 168/323 | 52.0% |
| neg | bio-qc-no-blank | 839/5,114 | 16.4% | 119/323 | 36.8% |
| neg | c12-no-blank | 0/5,114 | 0.0% | 0/323 | 0.0% |
| neg | c12-qc-no-blank | 0/5,114 | 0.0% | 0/323 | 0.0% |
| pos | full | 5,173/5,173 | 100.0% | 295/295 | 100.0% |
| pos | labeled | 5,173/5,173 | 100.0% | 295/295 | 100.0% |
| pos | labeled-no-blank | 4,462/5,173 | 86.3% | 232/295 | 78.6% |
| pos | labeled-qc | 1,876/5,173 | 36.3% | 272/295 | 92.2% |
| pos | labeled-qc-no-blank | 1,521/5,173 | 29.4% | 214/295 | 72.5% |
| pos | labeled-qc-ratio | 1,696/5,173 | 32.8% | 257/295 | 87.1% |
| pos | labeled-qc-no-blank-int25 | 1,254/5,173 | 24.2% | 195/295 | 66.1% |
| pos | bio-qc | 1,081/5,173 | 20.9% | 174/295 | 59.0% |
| pos | bio-qc-no-blank | 859/5,173 | 16.6% | 132/295 | 44.7% |
| pos | c12-no-blank | 0/5,173 | 0.0% | 0/295 | 0.0% |
| pos | c12-qc-no-blank | 0/5,173 | 0.0% | 0/295 | 0.0% |

Interpretation:

- `labeled` keeps 100% of the clean pairs by construction: the clean-pair rule
  already requires each side to be present in at least half of its own labeling
  group, which is exactly the labeled-group filter.
- `labeled-no-blank` removes blank hits and still keeps 85–86% of clean pairs
  and 76–79% of MS2-supported pairs.
- QC-based presets keep a smaller share of clean pairs but a larger share of
  MS2-supported pairs (for example `labeled-qc`: 36–42% of clean pairs vs
  91–92% of supported pairs). QC presence is therefore not a random filter; it
  agrees more with MS2 evidence than with the broader clean set. This is
  consistency, not proof that the remaining pairs are correct.
- C12-only presets keep zero light/heavy pairs because the clean-pair heavy
  partners are C13-enriched and do not meet the C12-presence threshold. They
  are reported only for the legacy Mock-node comparison.

## Blank-tolerance sensitivity

`labeled-no-blank` with three blank-matching tolerances (negative / positive):

| blank m/z ppm | blank RT s | neg features | neg clean pairs | neg c85 supported | pos features | pos clean pairs | pos c85 supported |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 5 | 3 | 30,583 | 4,558 (89.1%) | 257 (79.6%) | 34,456 | 4,734 (91.5%) | 248 (84.1%) |
| 10 | 6 | 29,436 | 4,373 (85.5%) | 246 (76.2%) | 32,955 | 4,462 (86.3%) | 232 (78.6%) |
| 20 | 12 | 27,748 | 4,006 (78.3%) | 231 (71.5%) | 30,376 | 3,955 (76.5%) | 207 (70.2%) |

The default 10 ppm/6 s is a middle setting. The 20 ppm/12 s run removes more
features and more pairs; blank samples were not aligned, so wider RT matching
also has a higher chance of matching a different peak.

## Legacy Mock-node overlap

The legacy prototype (`feature-network-v2/network_nodes.csv`) contains 13,791
negative-mode Mock nodes, of which 5,155 are in a legacy cluster. The legacy
pipeline used xcms/Mock single-injection features and peak-shape correlation,
not this OpenMS consensus/cross-sample pipeline. Nodes were matched to current
consensus features at 5 ppm and 3 s (the network's own tolerances), choosing the
smallest RT difference among m/z candidates.

| preset | matched legacy nodes | % of 13,791 | retained | % of matched | in a current component | legacy-clustered in current component |
|---|---:|---:|---:|---:|---:|---:|
| full | 7,680 | 55.7% | 7,680 | 100.0% | 371 (4.8%) | 260/2,816 |
| labeled | 7,680 | 55.7% | 3,750 | 48.8% | 306 (8.2%) | 225/2,816 |
| labeled-no-blank | 7,680 | 55.7% | 3,045 | 39.6% | 200 (6.6%) | 136/2,816 |
| labeled-qc | 7,680 | 55.7% | 2,769 | 36.1% | 264 (9.5%) | 197/2,816 |
| labeled-qc-no-blank | 7,680 | 55.7% | 2,165 | 28.2% | 164 (7.6%) | 111/2,816 |
| labeled-qc-ratio | 7,680 | 55.7% | 2,448 | 31.9% | 231 (9.4%) | 174/2,816 |
| labeled-qc-no-blank-int25 | 7,680 | 55.7% | 1,920 | 25.0% | 62 (3.2%) | 30/2,816 |
| bio-qc | 7,680 | 55.7% | 2,057 | 26.8% | 189 (9.2%) | 144/2,816 |
| bio-qc-no-blank | 7,680 | 55.7% | 1,516 | 19.7% | 112 (7.4%) | 76/2,816 |
| c12-no-blank | 7,680 | 55.7% | 2,989 | 38.9% | 193 (6.5%) | 129/2,816 |
| c12-qc-no-blank | 7,680 | 55.7% | 2,143 | 27.9% | 159 (7.4%) | 106/2,816 |

The `in a current component` values are counts of retained matched nodes; the
percentage is relative to retained nodes. The last column counts matched nodes
that were in a legacy cluster **and** also fall in a current component; it is
not a retention count.

Matching tolerance sensitivity for the legacy nodes:

| m/z ppm | RT s | matched | % of 13,791 |
|---:|---:|---:|---:|
| 5 | 3 | 7,680 | 55.7% |
| 5 | 6 | 8,637 | 62.6% |
| 10 | 6 | 9,006 | 65.3% |
| 10 | 10 | 9,794 | 71.0% |
| 10 | 20 | 10,711 | 77.7% |
| 20 | 30 | 11,594 | 84.1% |

The primary 5 ppm/3 s match covers 55.7% of legacy nodes. A 10 ppm/6 s match
(9,006 nodes) gives the same conclusion: `labeled-no-blank` retains 3,597
(39.9%) of the matched nodes and 215 (6.0%) fall in a current component, versus
3,045 (39.6%) and 200 (6.6%) at 5 ppm/3 s.

## Interpretation

- Filtering increases the fraction of features that participate in a component:
  from 1.0% / 1.7% (full) to 1.9% / 4.0% (`labeled-no-blank`) and 2.9% / 6.8%
  (`labeled-qc-no-blank`). Blank removal usually reduces the absolute component
  count while retaining the same order of clustered fraction.
- The current network remains much more conservative than the legacy prototype:
  on tables of roughly comparable size (`labeled-qc-no-blank`, 14.7k/15.6k
  features), it finds 205/510 components versus the legacy 2,105 clusters. Only
  30–260 of the 2,816 matched legacy-clustered nodes fall into a current
  component. This is a difference in evidence standard and input, not a recall
  estimate for either pipeline.
- The likely drivers are the evidence type (legacy peak-shape correlation on
  Mock EICs vs cross-sample log-intensity correlation here), the all-pair
  adduct compatibility rules, and the continuous-labeling sample layout. These
  have not been isolated yet.
- **Recommended review input:** `labeled-no-blank`. It keeps both C12 and C13
  features, removes blank hits and retains 85–86% of clean pairs and 76–79% of
  MS2-supported pairs. `labeled-qc` and `labeled-qc-ratio` are stricter
  alternatives for review; `labeled-qc-no-blank-int25` is a stress-test subset,
  not a default.
- C12-only presets are useful only for comparing against the legacy Mock-node
  table. They must not be used as the input to isotope pairing or the
  light/heavy network.

## Limits

- Blank matching is approximate. Blank samples were excluded from RT alignment;
  the 10 ppm/6 s screen can miss shifted blank peaks or match a different peak.
  The sensitivity table spans 5/3 to 20/12.
- Feature detection may split or merge the same compound differently in blank
  and biological samples; matching a consensus feature to a blank feature is
  not a peak-shape or sample-matched comparison.
- QC/blank/intensity thresholds are exploratory. They were chosen after looking
  at this dataset and have not been calibrated on held-out data.
- The legacy overlap covers only the 55.7% of legacy nodes that match at
  5 ppm/3 s; unmatched legacy nodes may be pipeline differences or genuine
  missing detections.
- The network correlation is Pearson on `log1p(intensity)` across samples, not
  a peak-shape correlation. Components are de-duplication candidates, not
  molecules. ISF and recurrent-ion links are never merged.
- No identity, FDR, accuracy or library-admission claim is made.

## Artifacts

Not committed (under `work/`, which is not distributed):

```text
work/full-c18/filtered/<polarity>-<preset>/
  filtered-consensus.tsv
  filter-audit.csv
  filter-summary.json
work/full-c18/feature-network-filtered/<polarity>-<preset>/
  network-nodes.csv
  network-edges.csv
  network-components.csv
  recurrent-ion-clusters.csv
  network-summary.json
work/full-c18/feature-network-filtered/analysis/
  network-counts.csv
  pair-survival.csv
  legacy-overlap.csv
  analysis-summary.md
```

## Next

1. Use `labeled-no-blank` as the default review input. The first
   legacy-component diagnosis is complete and reported in
   [feature-network-legacy-diagnosis-20261206.md](feature-network-legacy-diagnosis-20261206.md).
2. Add a `core_reject_reason` column to `network-edges.csv` so strong
   non-core edges can be explained without engine-internal debugging.
3. Tune the network correlation, `--min-shared-samples` and RT tolerance on a
   held-out MS2-supported subset; do not tune to reproduce legacy counts.
4. Carry MS2 mirror status into the component/representative table before any
   curation or library export.
5. Add an explicit backend/API job option for the filter layer so the Vue
   evidence browser can submit and display filtered runs.
6. Revisit blank matching with blank-specific RT alignment or peak shapes
   before promoting any blank-ratio threshold to production.
