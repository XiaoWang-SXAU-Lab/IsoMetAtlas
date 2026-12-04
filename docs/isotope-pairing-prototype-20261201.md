# Isotope recognition and light/heavy pairing prototype

Date: 2026-12-01
Scope: C18 consensus tables, MS1 isotope/pair prototype plus a first MS2 mirror
validation. Formula prediction and identity assignment are not included.

> **Historical numbers / round-2 semantics.** The counts below were generated
> before the second independent review fixes. The current engine adds
> `relationship_evidence`/co-occurrence, retains unresolved isotope children in
> the monoisotopic table, treats zero-cosine comparisons as `rejected` rather
> than `no_ms2`, and distinguishes same-heavy hypothesis ambiguity from
> multiple-heavy ambiguity. The historical tables and figures are retained for
> traceability but must not be presented as current validation; regenerate them
> with the current binary before citing new counts.

## Input and command

Inputs are the OpenMS `TextExporter` consensus tables:

```text
work/full-c18/consensus/consensus-neg-002/neg.tsv
work/full-c18/consensus/consensus-pos-001/pos.tsv
```

Each table has 26 samples: 9 C12, 9 C13, 7 QC and 1 internal standard; blanks are
excluded by the upstream consensus run.

```sh
ENGINE="${ISOMETATLAS_BUILD_ROOT:?set it as in BUILDING.md}/bin/imat-engine"
"$ENGINE" isotope \
  --consensus work/full-c18/consensus/consensus-neg-002/neg.tsv \
  --out-dir work/full-c18/isotope-pairing/neg-002 \
  --mz-tol-ppm 10 --rt-tol-seconds 3 \
  --max-isotope-shift 3 --max-label-shift 20 \
  --min-group-fraction 0.2 --min-enrichment 1.5 \
  --max-other-group-fraction 0.5 --max-candidates-per-light 10
```

The positive table is processed the same way.

## Method

### Isotope recognition

For every consensus feature, the tool searches lower-m/z features at:

```text
mass shift = n × 1.00335483507 / |z|, n = 1..3
```

with m/z tolerance, RT tolerance, and compatible charge. The best-scoring lower
feature becomes the parent; the higher feature is annotated as `isotope_of`
that parent. The lowest feature in a chain is the chain start. The output keeps
both chain starts and isotope children for audit.

This is a generic MS1 ladder detector. A geometric ladder is not automatically
a natural-isotope relationship: each child records `cooccurrence_samples` and
`relationship_evidence` (`coobserved`, `cross_group_only`, `no_cooccurrence`,
`no_signal`). Only a coobserved child is treated as natural-isotope-like in
pairing; cross-group-only or non-cooccurring children remain unresolved and are
retained in `monoisotopic-features.csv` with
`monoisotopic_status=unresolved_isotope_child`.

Charge is interpreted as signed charge but the isotope spacing uses `|z|`;
known `-1` and `+1` are compatible, while charge `0` searches magnitudes 1–3.

### Light/heavy candidate pairing

Light candidates are chain starts plus **unresolved** isotope children with C12
signal. Coobserved natural-isotope children are still excluded; an unresolved
child (for example a cross-group-only ladder) remains eligible, with
`light_relationship_unresolved` and its `light_relationship_evidence` /
`light_cooccurrence_samples` carried into the pair. It is never upgraded to
`clean` merely because a heavy candidate exists. The summary reports both
`light_candidates` and `unresolved_light_candidates`.

For each light feature and each `n = 1..20`, the tool searches heavy candidates
at `m/z_light + n × 1.00335483507 / |z|` with compatible charge and RT tolerance.
It records:

- mass error and RT error;
- C12/C13 presence fractions;
- C12/C13 median intensities and enrichment;
- flags: `natural_isotope_like`, `relationship_unresolved`,
  `light_relationship_unresolved`, `incomplete_labeling`,
  `low_group_enrichment`;
- `evidence_class = clean` only when:
  - light is C12-enriched and heavy is C13-enriched;
  - both enrichments are >= 1.5;
  - opposite-group fractions are <= 0.5;
  - the pair is not a coobserved natural-isotope child relationship and has no
    unresolved chain relationship;
  - both group presence fractions are >= 0.5.

Candidates are ranked per light feature. Ties are determined on the full
candidate set before the output cap, with deterministic secondary ordering; a
tie at the top score is marked `ambiguous` even when only one row is emitted.

## Results

| Metric | neg | pos |
|---|---:|---:|
| Consensus features | 135,314 | 150,458 |
| Isotope-chain features | 41,504 | 43,335 |
| Chain starts | 93,810 | 107,123 |
| Light candidates | 37,023 | 42,156 |
| Heavy candidates | 54,921 | 62,601 |
| Pair candidate rows | 38,195 | 44,890 |
| **Clean pair rows** | **5,114** | **5,173** |
| Unique lights with a clean pair | 2,516 | 2,618 |
| Clean `best` rows | 1,490 | 1,582 |
| Clean `ambiguous` lights | 434 | 481 |
| `natural_isotope_like` rows | 8,362 | 10,571 |
| `incomplete_labeling` rows | 8,766 | 12,297 |

Clean pair rows are dominated by larger label shifts (roughly n = 9–20 in this
run). Low-n pairs are often filtered by the natural-isotope or opposite-group
flags; MS2 mirror validation is needed to decide those cases.

Example clean pair (negative mode):

```text
light  feature 1904: m/z 253.181995, RT 691.17 s
heavy  feature 17830: m/z 267.229269, RT 690.57 s
n_13C = 14, charge = 1
mass error = 1.21 ppm, RT error = 0.61 s
light C12 fraction = 1.0, light C13 fraction = 0.44
heavy C12 fraction = 0.0, heavy C13 fraction = 1.0
```

## MS2 mirror validation

Command (same pattern for positive mode):

```sh
ENGINE="${ISOMETATLAS_BUILD_ROOT:?set it as in BUILDING.md}/bin/imat-engine"
"$ENGINE" ms2-mirror \
  --pairs work/full-c18/isotope-pairing/neg-002/light-heavy-pairs.csv \
  --consensus work/full-c18/consensus/consensus-neg-002/neg.tsv \
  --assignments-dir work/full-c18/engine-batch-baseline-001/assignments \
  --work-root work/full-c18 \
  --out-dir work/full-c18/ms2-mirror/neg-002 \
  --mz-tol-ppm 10 --rt-tol-seconds 3 --peak-tol-ppm 20 \
  --min-cosine 0.5 --min-matched-fraction 0.1
```

The mirror command resolves each light/heavy candidate to assigned MS2 scans in
C12/C13 samples, loads the fragment peaks from local mzML, and compares the
light spectrum with the heavy spectrum after shifting by
`n_13c × 1.00335483507 / z_fragment` for charge 1–3. `ms2_status` is
`supported`, `supported_ambiguous`, `supported_hypothesis_ambiguous`, `weak`,
`rejected` or `no_ms2`; the pair evidence class/status/flags and
`pair_charge_used` are carried into every output row. A scan pair that was
compared but has zero shifted cosine is `rejected`; `no_ms2` means no usable
scan pair was found. The summary reports assignment/mzML/read diagnostics and
uses distinct heavy features for `supported_ambiguous`; multiple supported
charge/label hypotheses for the same heavy are separately marked
`supported_hypothesis_ambiguous`.

All pair candidates (`ms2-mirror/neg-002`, `ms2-mirror/pos-002`):

| Metric | neg | pos |
|---|---:|---:|
| Pair candidate rows | 38,195 | 44,890 |
| Pairs with at least one compared MS2 pair | 1,896 | 1,611 |
| `supported` | 105 | 55 |
| `supported_ambiguous` | 265 | 98 |
| `weak` | 397 | 274 |
| `rejected` | 1,129 | 1,184 |
| `no_ms2` | 36,299 | 43,279 |
| C12/C13 samples loaded | 18 | 18 |
| MS2 spectra loaded | 16,433 | 14,730 |

Clean subset (`ms2-mirror-neg-006`, `ms2-mirror-pos-006`):

| Metric | neg | pos |
|---|---:|---:|
| Clean pair rows | 5,114 | 5,173 |
| Pairs with MS2 compared | 752 | 653 |
| `supported` | 33 | 26 |
| `supported_ambiguous` | 50 | 26 |
| `weak` | 167 | 117 |
| `rejected` | 502 | 484 |
| `no_ms2` | 4,362 | 4,520 |
| MS2 spectra loaded | 6,133 | 5,345 |

The clean-subset run is the report's primary comparison: `light-heavy-pairs-clean.csv`
is used as the pair input, so a clean light with multiple clean heavy candidates
can become `supported_ambiguous` without candidate-only rows affecting the
count. The limiting factor is MS2 availability: most clean pairs never have an
assigned MS2 scan in both a C12 and a C13 sample. Only 33 (neg) and 26 (pos)
clean pairs pass the mirror thresholds; 50/26 more are ambiguous because more
than one heavy candidate for the same light feature passes. These are candidate
relationships for review, not a validated library.

Caveats:

- The mirror uses the full precursor `n_13c` for every fragment. A fragment that
  contains fewer labeled carbons will shift less; the current search can miss
  such true pairs. An opt-in fragment-specific mode now exists; see
  [ms2-fragment-shifts-20261204.md](ms2-fragment-shifts-20261204.md). The
  numbers in this document were produced with precursor shifts only.
- Light and heavy spectra come from different injections; matrix effects and
  DDA selection differences are not controlled.
- Cosine is computed on square-root intensities over the top 100 peaks with
  20 ppm matching; no FDR or identity claim.
- `supported_ambiguous` is deliberately separate from `supported`; a light
  feature with several supported heavy neighbors must be reviewed.

## Outputs

```text
isotopes.csv                  all consensus features with chain/parent annotations
light-heavy-pairs.csv         ranked candidate pairs with evidence and flags
light-heavy-pairs-clean.csv   only evidence_class=clean rows
monoisotopic-features.csv     chain starts + unresolved isotope children
monoisotopic-samples.csv      sample index/filename/group mapping
isotope-summary.json          counts and parameters
light-heavy-pairs-with-ms2.csv  pair rows plus MS2 mirror status/evidence
light-heavy-pairs-ms2-supported.csv  supported rows only
light-heavy-pairs-ms2-ambiguous.csv  supported_ambiguous rows only
light-heavy-pairs-ms2-hypothesis-ambiguous.csv  same-heavy n/charge ambiguity
ms2-mirror-summary.json       mirror counts and scan-loading statistics
```

Artifacts:

```text
work/full-c18/isotope-pairing/neg-002/
work/full-c18/isotope-pairing/pos-002/
work/full-c18/ms2-mirror-neg-006/
work/full-c18/ms2-mirror-pos-006/
```

## What this proves and what it does not

It proves that:

- the OpenMS consensus table can be parsed directly by the Rust engine;
- isotope-like ladders are detected and annotated without modifying source data;
- C12/C13 group presence and enrichment can generate a clean candidate subset;
- MS2 scans can be joined back to consensus features through the scan-level
  assignment tables and compared as shifted fragment spectra;
- the candidate/evidence tables are auditable and reproducible.

It does not yet prove:

- that a clean pair is the correct metabolite pair;
- that natural isotope peaks and true label peaks are fully separated;
- that the chosen `n_13C` is correct among multiple candidates;
- that a supported mirror pair is a library-confirmed compound;
- formula identity or library identity.

The MS2 mirror is useful orthogonal evidence, but only 33 (neg) and 26 (pos)
clean candidates pass it; this is not enough to treat the current clean subset
as a finished library.

## Next steps

1. Add fragment-specific label-count search (partial `13C` shifts), instead of
   applying the precursor `n_13c` to every fragment.
2. Compare clean/supported pairs with MS-DIAL stable-isotope carbon-number
   results.
3. Add a per-sample isotope audit (featureXML level) to separate natural
   isotopes from label envelopes before consensus.
4. Only after those checks, feed monoisotopic/envelope features to formula
   prediction and library search.
