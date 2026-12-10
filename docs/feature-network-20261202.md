# Feature network prototype — de-duplication evidence

Date: 2026-12-02

Status: implemented and run on the full C18 negative/positive consensus tables.
This is a candidate-evidence prototype, not an identity, FDR or library
validation result.

## Goal

Build an auditable co-elution graph from consensus features so that the same
chemical entity is not counted repeatedly through:

- natural isotopes (`M+1`, `M+2`, …);
- adducts with the same neutral mass;
- in-source fragments (ISF, neutral losses);
- recurrent ions (the same m/z at different RT).

The graph has two jobs:

1. produce high-confidence **components** for de-duplication;
2. keep weaker relationships visible as **context**, without silently treating
   connected components as molecules.

## Implementation

Command and dictionaries:

```bash
imat-engine feature-network \
  --consensus work/full-c18/consensus/consensus-neg-002/neg.tsv \
  --adducts configs/relations/adducts-negative.csv \
  --losses configs/relations/neutral-losses.csv \
  --out-dir work/full-c18/feature-network-neg-009 \
  --mz-tol-ppm 5 --rt-tol-seconds 3 \
  --min-shared-samples 3 \
  --min-correlation 0.75 --strong-correlation 0.90
```

For positive mode use `adducts-positive.csv`.

### Evidence

- m/z error is computed against the expected isotope/adduct/loss position;
- RT difference must be within `--rt-tol-seconds`;
- correlation is Pearson on `log1p(intensity)` across samples positive for both
  features;
- co-occurrence is `shared positive samples / union positive samples`;
- intensity ratio is the median child/parent ratio (C12 samples preferred for
  isotope edges);
- `strong` requires the minimum shared-sample count, correlation ≥
  `--strong-correlation`, and co-occurrence ≥ 0.5;
- `candidate` requires minimum correlation or co-occurrence ≥ 0.75.

### Relation rules

**Natural isotope.** Uses the isotope annotation from `engine/src/isotope.rs`.
Coobserved children need an intensity ratio in `[0.005, 0.8]`; this broad guard
rejects dense equal-intensity features that would otherwise form arbitrary
M+1 chains. Core selection allows one immediate child per parent and one parent
per child, and keeps charge consistent.

**Adduct.** For adducts `a`, `b`:

```text
neutral = mz_a × |z_a| - offset_a
target_b = (neutral + offset_b) / |z_b|
```

Only strong edges enter core selection. A candidate cluster is accepted only
if all members have distinct adduct roles, all-pair neutral masses agree within
the ppm/5 mDa guard, and the member RT span is within tolerance. This prevents
ordinary connected components from being reported as molecules. Features that
are natural-isotope children are not used as adduct endpoints.

**ISF.** The target is `parent_mz - loss_mass`, with the same charge family and
co-elution evidence. ISF edges are always `core_edge=false`: they are context
and never merge features. This follows the legacy design that an in-source
fragment is not proof of molecular identity.

**Recurrent ion.** Features are grouped by m/z within
`--recurrent-mz-tol-ppm`; a cluster is accepted only when at least one injection
contains both m/z values within tolerance at RTs separated by at least
`--recurrent-rt-gap-seconds`. Recurrent edges are audit links and never merge
into components.

### Components and de-duplication

`network-components.csv` is the de-duplication table:

- only strong isotope/adduct core edges define membership;
- representative preference is the isotope parent with the highest median
  intensity; adduct-only groups use the lowest-m/z member;
- `edge_types` records which relationship kinds occur inside the group;
- ISF and recurrent links may appear inside a group as context, but did not
  create the group.

`network-edges.csv` keeps `strong` edges that failed a core consistency rule
with `core_edge=false`. A consumer must not ignore that flag.

## Full C18 counts

Negative (`consensus-neg-002/neg.tsv`, 135,314 features):

```text
edges:                86,905
strong:                3,177
candidate:            12,537
unresolved:            6,148
recurrent edges:      65,043
core edges:            1,169
components:              657
  size 2:                620
  size 3:                 36
  size 4:                  1
dedup features:        1,352
component edge types:  adduct 349; isotope 253; adduct+isf 50;
                       adduct+isotope 4; adduct+isf+isotope 1
recurrent clusters:   26,583
recurrent features:   91,626
```

Positive (`consensus-pos-001/pos.tsv`, 150,458 features):

```text
edges:               118,295
strong:                7,740
candidate:            27,088
unresolved:            7,155
recurrent edges:      76,312
core edges:            2,636
components:            1,259
  size 2:              1,167
  size 3:                 81
  size 4:                 11
dedup features:        2,621
component edge types:  adduct 896; isotope 200; adduct+isf 155;
                       adduct+isotope 8
recurrent clusters:   27,892
recurrent features:  104,204
```

These counts are descriptive outputs of this prototype. They are not a recall
or precision estimate. The recurrent-feature count is especially sensitive to
the dense, unfiltered consensus table and to the chosen ppm/RT gap.

## Why the counts are not ground truth

- The consensus table has no chromatographic peak-shape arrays. Cross-sample
  intensity correlation is a proxy for co-elution, not an extracted peak-shape
  overlap.
- OpenMS consensus features include many low-intensity/noise features; the
  counts reflect that input, not a cleaned biological feature table.
- Natural isotope annotations can be ambiguous in dense data; the ratio guard
  and one-child rule reduce, but do not eliminate, false chains.
- Adduct grouping is neutral-mass and co-elution evidence, not adduct-specific
  MS2 or standards validation.
- ISF edges are deliberately excluded from merging; no fragment-specific ¹³C
  or MS2 ISF check is included yet.
- Recurrent ions are a review flag. Two features at the same m/z and different
  RT can be isomers, contaminants, or the same ion redetected; the output does
  not decide which.
- No identity, FDR, accuracy or library-admission claim is made.

## Verification

- `cargo test --manifest-path engine/Cargo.toml`: 49 tests pass.
- Synthetic tests cover isotope/adduct/ISF/recurrent edge construction,
  representative selection, ISF non-merging, recurrent non-merging, same-sample
  recurrent-m/z gating, all-zero inputs and conflicting adduct-role rejection.
- Both full consensus tables run in a few seconds on the Windows development
  machine; outputs are under `work/` and are not committed.

## 2026-12-06 update: filtered input

A blank/QC/intensity filter layer now exists in `scripts/filter_consensus.py`.
It writes a filtered consensus TSV plus a per-feature audit CSV and a JSON
summary. Runs on eleven presets are reported in
[feature-network-filtered-20261206.md](feature-network-filtered-20261206.md).

Key points:

- the full-table counts above reproduce exactly on 2026-12-06;
- filtering raises the clustered fraction from 1.0%/1.7% (full) to
  1.9%/4.0% (`labeled-no-blank`) and 2.9%/6.8% (`labeled-qc-no-blank`);
- `labeled-no-blank` is the recommended review input: it keeps both C12 and C13
  features, removes blank hits and retains 85–86% of clean pairs and 76–79% of
  MS2-supported pairs;
- C12-only presets retain zero light/heavy pairs and are only for the legacy
  Mock-node comparison;
- the current network still finds far fewer components than the legacy
  prototype at a comparable feature count; this is a difference in evidence
  standard and input, not a recall estimate.

## Next

- The first legacy-component diagnosis is in
  [feature-network-legacy-diagnosis-20261206.md](feature-network-legacy-diagnosis-20261206.md):
  96.5% of legacy core edges are not comparable because an endpoint is
  unmatched or filtered, and threshold tuning alone cannot close the gap.
- Next: add a `core_reject_reason` to network edges and validate the remaining
  candidate/no-edge pairs against MS2 evidence before changing thresholds.
- Add adduct-specific MS2 checks and ISF-directed MS2 evidence before promoting
  any ISF relationship.
- Add fragment-specific ¹³C mirror checks (already listed for the isotope
  mirror).
- Add a curation/export step that consumes `network-components.csv` with
  explicit `core_edge` and representative provenance.
