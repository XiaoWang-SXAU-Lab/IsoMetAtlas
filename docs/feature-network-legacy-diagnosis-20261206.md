# Legacy feature-network diagnosis

Date: 2026-12-06

Status: diagnostic analysis. This explains why legacy Mock nodes/clusters do not
enter current components; it is not a recall, identity, FDR or library
validation result.

## Goal

The 2026-12-02/06 current network finds 277 components / 571 de-duplicated
features on the `labeled-no-blank` negative table, while the legacy
`feature-network-v2` prototype reports 2,105 clusters / 5,155 clustered nodes.
This document separates the causes:

1. legacy nodes/edges that never reach a comparable current feature;
2. nodes removed by the filter preset;
3. comparable relations that the current network rejects or downgrades;
4. comparable relations missed by geometry or by a core consistency rule.

## Inputs and method

| Input | Content |
|---|---|
| `feature-network-v2/network_nodes.csv` | 13,791 Mock nodes; 5,155 in 2,105 legacy clusters |
| `feature-network-v2/network_edges.csv` | 3,091 legacy core edges: 2,663 isotope + 428 adduct |
| current `neg-labeled-no-blank` | 29,436 features, 22,078 edges, 277 components, 571 dedup features |
| filter audit | `neg-diag` for all-feature coordinates; `neg-labeled-no-blank` for pass/fail |

The tool is `scripts/diagnose_legacy_feature_network.py`.

- Legacy nodes are matched to current consensus features at 5 ppm / 3 s,
  choosing the smallest RT difference among m/z candidates. Each matched legacy
  node maps to exactly one current feature (no many-to-one matches at this
  tolerance).
- A matched node is then classified as filtered out (which criterion), retained
  but in no component (which edge status exists), or in a component.
- A legacy edge is classified by its two matched endpoints: endpoint unmatched,
  endpoint filtered, current same-kind edge (`strong`/`candidate`/`unresolved`,
  core/non-core), only another kind, or no current edge.
- "No current edge" evidence (shared samples, correlation, co-occurrence,
  intensity ratio) is recomputed from the filtered consensus table using the
  same definitions as the network: shared positive samples, Pearson on
  `log1p(intensity)` over shared samples, shared/union co-occurrence, and median
  child/parent ratio.

A 10 ppm / 6 s matching sensitivity run is included. All counts below are at
5 ppm / 3 s unless stated.

## Headline

- **96.5% of legacy core edges cannot be compared at all**: 2,984 of 3,091 have
  at least one unmatched or filtered endpoint. Only 107 edges have both
  endpoints retained.
- Among those 107 comparable edges, 50 are current strong core edges, 27 are
  candidate, 2 are strong but non-core, and 28 have no current edge.
- **89 of 2,105 legacy clusters (4.2%) have any node in a current component.**
  Only 17 legacy clusters have all nodes retained; 5 of those contribute a node
  to a current component.
- Adduct relations survive much better than isotope relations: 48 strong-core
  adduct edges versus 2 strong-core isotope edges.
- A full threshold relaxation (RT 5 s, strong/min correlation 0.85/0.70) raises
  the current network to 473 components, still only 22.5% of the legacy 2,105.
  Threshold tuning alone cannot close the gap.

## Node-level results

| scope | nodes | matched | retained | in a current component |
|---|---:|---:|---:|---:|
| all legacy nodes | 13,791 | 7,680 (55.7%) | 3,045 (22.1%) | 200 (1.5%; 6.6% of retained) |
| legacy clustered nodes | 5,155 | 2,816 (54.6%) | 1,188 (23.0%) | 136 (2.6%; 11.4% of retained) |

Clustered-node classification:

| Class | Count |
|---|---:|
| unmatched consensus feature | 2,339 |
| filtered out: labeled-group fraction | 1,224 |
| filtered out: blank fraction | 356 |
| filtered out: labeled-group + blank | 48 |
| retained: ISF/recurrent edges only | 640 |
| retained: no network edges | 235 |
| retained: adduct candidate only | 151 |
| retained: isotope candidate only | 20 |
| retained: adduct strong but non-core | 4 |
| retained: isotope + adduct candidate | 2 |
| retained: in current component | 136 |

Only 136 of the 1,188 retained clustered nodes enter a current component. 875
(73.7%) of retained clustered nodes have only context edges or no edges at all.

Filter reasons are dominated by labeled-group presence, not by blanks:

| Scope | labeled-group | blank | both |
|---|---:|---:|---:|
| all filtered nodes | 3,765 | 705 | 165 |
| filtered clustered nodes | 1,224 | 356 | 48 |

A legacy Mock feature can be absent from at least half of the nine C12 samples
in the current consensus even when it is strong in the legacy single injection;
that is the main filter loss. Blank removal is secondary.

## Edge-level results

| Type | Total | Endpoint unmatched | Endpoint filtered | No current edge | Current candidate | Current strong non-core | Current strong core |
|---|---:|---:|---:|---:|---:|---:|---:|
| Isotope | 2,663 | 2,093 (78.6%) | 548 (20.6%) | 16 (0.6%) | 4 (0.15%) | 0 | 2 (0.08%) |
| Adduct | 428 | 145 (33.9%) | 198 (46.3%) | 12 (2.8%) | 23 (5.4%) | 2 (0.5%) | 48 (11.2%) |
| All | 3,091 | 2,238 (72.4%) | 746 (24.1%) | 28 (0.9%) | 27 (0.9%) | 2 (0.06%) | 50 (1.6%) |

Isotope edges barely survive: only 6 of 2,663 have any current isotope edge.
Adduct edges survive better: 73 of 428 have a current adduct edge, and 48 are
strong core.

Filtered-edge endpoint reasons (union of both endpoints):

| Type | labeled-group | blank | both |
|---|---:|---:|---:|
| Isotope | 440 | 14 | 94 |
| Adduct | 105 | 77 | 16 |

For isotope edges, labeled-group presence is the dominant loss (534/548 =
97.4%). For adduct edges, blank and labeled-group losses are comparable.

### Comparable edges: 107

| Type | Strong core | Candidate | Strong non-core | No current edge |
|---|---:|---:|---:|---:|
| Isotope | 2 | 4 | 0 | 16 |
| Adduct | 48 | 23 | 2 | 12 |
| All | 50 | 27 | 2 | 28 |

Geometry of these 107 current endpoint pairs (against the expected isotope
shift or adduct offset):

- 100 are within 5 ppm and 3 s;
- 7 are outside: 5 adduct edges and 1 isotope edge have current RT difference
  >3 s, and 1 isotope edge has m/z error >5 ppm.
- Of the 7 outside, 3 would pass candidate evidence if RT tolerance were
  relaxed to 5 s:
  - `M668T497 -> M669T496` (isotope M+1 z=2): RT 3.76 s, correlation 0.818;
  - `M361T299 -> M397T298` ([M-H]- -> [M+Cl]-): RT 3.42 s, correlation 0.957;
  - `M427T331 -> M473T331` ([M-H]- -> [M+FA-H]-): RT 3.82 s, correlation 0.984.
  The other four still fail evidence: `M157T404` (corr 0.748), `M609T311`
  (corr 0.66), `M300T361` (corr 0.621), and `M999T619` (m/z error 8.8 ppm,
  corr 0.589).

### The 28 no-current-edge pairs

| Reason | Isotope | Adduct | All |
|---|---:|---:|---:|
| Geometry outside 5 ppm/3 s | 2 | 5 | 7 |
| Within geometry, shared <2 / no correlation | 2 | 0 | 2 |
| Within geometry, below candidate thresholds | 11 | 7 | 18 |
| Within geometry, isotope ratio guard | 1 | 0 | 1 |

"Below candidate thresholds" means the pair does not satisfy either
(correlation >= 0.75 with >= 3 shared samples) or (co-occurrence >= 0.75 with
correlation >= 0). Several are close to the 0.75 line (adduct 0.730/0.745;
isotope 0.705). Two pairs have high co-occurrence but negative correlation
(isotope -0.028 at co-occurrence 1.0; adduct -0.404 at 0.875); the
co-occurrence branch deliberately requires correlation >= 0.

The 2 strong non-core adduct edges are:

- `M397T298 -> M407T299` ([M+FA-H]- -> [M+Cl]-), correlation 0.924, shared 11,
  co-occurrence 0.733;
- `M489T272 -> M535T272` ([M+FA-H]- -> [M-H]-), correlation 0.964, shared 10,
  co-occurrence 0.769.

They pass the strong evidence test but fail a core consistency rule. The current
edge CSV records `core_edge=false` but not which rule failed; a reason code is
needed before interpreting these further.

## Cluster-level results

| Legacy clusters | Count |
|---|---:|
| total | 2,105 |
| with at least one retained node | 1,086 |
| with at least one node in a current component | 89 (4.2%) |
| with all nodes retained | 17 |
| all nodes retained and any in a current component | 5 |
| all nodes retained and none in a current component | 12 |

Examples:

| Legacy cluster | Legacy relation | Current result | Evidence |
|---|---|---|---|
| `256` | `M121T275_3 -> M122T275` isotope | both retained, no isotope edge | shared 1/26, correlation undefined, co-occurrence 0.042 |
| `860` | `M215T298 -> M216T304` isotope | both retained, no isotope edge | shared 11, correlation 0.205, co-occurrence 0.611 |
| `716` | `M239T229_1 -> M240T231` isotope | both retained, candidate only | shared 6, correlation 0.972, co-occurrence 0.261 |
| `2066` | `M300T361 -> M314T361_1` adduct | both retained, no adduct edge | shared 12, correlation 0.621, co-occurrence 0.522 |
| `1053` | 4-node isotope/adduct cluster | 2 adduct nodes in `C000078`; 2 isotope children unmatched | partial input coverage |
| `2103` | 2 adduct nodes | both in `C000260` | both endpoints retained |

Cluster 256 is the strongest example of a defensible rejection: the legacy M+1
pair has only one shared positive sample across 26. Treating that child as a
natural isotope of the parent would conflate a labeling-specific peak with a
natural isotope. Cluster 860 and the adduct cluster 2066 are the opposite case:
the pairs co-occur (11-12 shared samples) but cross-sample intensity
correlation is low, while the legacy peak-shape correlation was high. These are
plausible misses that need MS2 or peak-shape evidence before being called true
or false.

Where a legacy cluster does enter a current component, the connection is often
driven by adduct edges rather than the legacy isotope edges. Cluster 1053 is a
clear example: its two adduct nodes are in `C000078`, while its two isotope
children do not match the current consensus table.

## Threshold sensitivity

`labeled-no-blank`, negative mode, same filter input:

| Run | RT tolerance | strong / min correlation | Components | Dedup features |
|---|---:|---:|---:|---:|
| baseline | 3 s | 0.90 / 0.75 | 277 | 571 |
| RT relaxed | 5 s | 0.90 / 0.75 | 340 | 703 |
| correlation relaxed | 3 s | 0.85 / 0.70 | 375 | 771 |
| both relaxed | 5 s | 0.85 / 0.70 | 473 | 977 |
| legacy prototype | - | - | 2,105 | 5,155 |

The most relaxed run is still 22.5% of the legacy component count. This confirms
that threshold tuning is a secondary lever; input coverage and evidence type
dominate. The relaxed runs are sensitivity probes, not validated settings.

## Matching-tolerance sensitivity

At 10 ppm / 6 s instead of 5 ppm / 3 s:

| Metric | 5 ppm / 3 s | 10 ppm / 6 s |
|---|---:|---:|
| legacy nodes unmatched | 6,111 | 4,785 |
| legacy edges endpoint-unmatched | 2,238 | 1,854 |
| legacy edges endpoint-filtered | 746 | 1,064 |
| legacy clusters with any node in a current component | 89 | 90 |

Wider matching recovers more endpoints but moves more of them into the filtered
class and does not materially change cluster representation. The 5 ppm / 3 s
match is therefore a reasonable primary comparison; it is not the explanation
for the component gap.

## Interpretation

1. **Input coverage dominates.** The legacy table is a single-injection xcms Mock
   prototype with 13,791 nodes after blank filtering. The current table is an
   OpenMS consensus of 18 biological samples. Matching at 5 ppm / 3 s captures
   55.7% of legacy nodes; because an edge needs both endpoints, only 3.5% of
   legacy core edges are comparable. Component-count parity is not a meaningful
   target.
2. **The filter preset removes another 31.6% of clustered nodes.** Labeled-group
   presence (not blank) is the main reason. A Mock feature detected once can be
   absent from at least half of the nine C12 consensus samples. This is a
   property of the filter, not a network bug.
3. **Adduct relations transfer; isotope relations mostly do not.** 48 strong-core
   adduct edges transfer, versus 2 isotope edges. The current natural-isotope
   rules are conservative by design, and cross-sample evidence rejects many
   legacy M+1 pairs. Cluster 256 shows a case where rejection is scientifically
   desirable (1 shared sample out of 26).
4. **Some plausible pairs are missed by geometry just outside 3 s.** Three
   retained pairs would pass candidate evidence if RT tolerance were 5 s. This
   is the most actionable tuning lever, but it affects a handful of edges in the
   comparable subset.
5. **Some plausible pairs are missed by correlation.** Clusters 860 and 2066 have
   shared samples but low cross-sample correlation, despite high legacy
   peak-shape correlation. These need independent evidence (MS2 mirror or
   peak-shape arrays) before being classified as misses.
6. **Core consistency is a separate binding rule.** Two strong adduct edges are
   non-core; the engine does not record why. Add a reason code before drawing
   conclusions from `core_edge=false`.

## Limits

- Only the legacy negative-mode prototype is available; there is no legacy
  positive-mode table.
- Node matching is approximate and chooses the smallest RT difference among m/z
  candidates. It is 1:1 at 5 ppm / 3 s, but a different compound can share the
  same m/z/RT.
- The diagnosis recomputes pair evidence from the filtered consensus table; the
  engine uses the same definitions but internal details (for example C12-only
  ratio selection) can differ slightly.
- "No current edge" is not "false relation". It means the current network did
  not emit an edge under its evidence and geometry rules.
- No MS2, identity, FDR or library-admission evidence is used in this
  diagnosis.

## Recommendations

1. Add a `core_reject_reason` column to `network-edges.csv` for
   `status=strong, core_edge=false` (adduct role conflict, neutral-mass
   mismatch, RT span, isotope charge/chain conflict). This is required to
   explain the 2 strong non-core adduct edges and any future ones.
2. Evaluate RT 4-5 s and correlation 0.85/0.70 on a held-out MS2-supported
   subset. Do not tune to reproduce the legacy 2,105 clusters.
3. Join MS2 mirror status onto the 28 no-edge pairs and the 27 candidate edges
   before changing thresholds; this separates defensible rejections from
   genuine misses.
4. Report legacy comparisons separately for adduct and isotope. The isotope
   comparison is dominated by non-comparable endpoints; the adduct comparison
   is the meaningful one.
5. Use the 136 retained clustered nodes in current components and the 89 legacy
   clusters with a current-component member as manual-review anchors.

## Artifacts

```text
scripts/diagnose_legacy_feature_network.py
scripts/tests/test_diagnose_legacy_feature_network.py
work/full-c18/feature-network-filtered/analysis/
  legacy-node-diagnosis.csv
  legacy-edge-diagnosis.csv
  legacy-diagnosis-summary.json
  legacy-diagnosis-10ppm6s/   # matching-tolerance sensitivity
work/full-c18/feature-network-filtered/neg-labeled-no-blank-rt5/
work/full-c18/feature-network-filtered/neg-labeled-no-blank-corr085/
work/full-c18/feature-network-filtered/neg-labeled-no-blank-rt5corr085/
```

All `work/` outputs are reproducible from the script and are not committed.
