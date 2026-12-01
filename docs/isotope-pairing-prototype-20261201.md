# Isotope recognition and light/heavy pairing prototype

Date: 2026-12-01
Scope: MS1 isotope/pairing prototype plus MS2 mirror validation on the C18
consensus tables. Formula prediction is not included yet.

## Input and command

Inputs are the OpenMS `TextExporter` consensus tables:

```text
work/full-c18/consensus/consensus-neg-002/neg.tsv
work/full-c18/consensus/consensus-pos-001/pos.tsv
```

Each table has 26 samples: 9 C12, 9 C13, 7 QC and 1 internal standard; blanks are
excluded by the upstream consensus run.

```sh
engine/target/release/imat-engine isotope \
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

This is a generic MS1 ladder detector. It does not yet distinguish natural
isotopes from labeled envelopes; that distinction is made in pairing via C12/C13
group evidence and flags.

### Light/heavy candidate pairing

Only chain-start features with C12 signal are considered as light candidates.
For each light feature and each `n = 1..20`, the tool searches heavy candidates
at `m/z_light + n × 1.00335483507 / |z|` with compatible charge and RT tolerance.
It records:

- mass error and RT error;
- C12/C13 presence fractions;
- C12/C13 median intensities and enrichment;
- flags: `natural_isotope_like`, `incomplete_labeling`, `low_group_enrichment`;
- `evidence_class = clean` only when:
  - light is C12-enriched and heavy is C13-enriched;
  - both enrichments are >= 1.5;
  - opposite-group fractions are <= 0.5;
  - the pair is not a natural-isotope child relationship;
  - both group presence fractions are >= 0.5.

Candidates are ranked per light feature. A tie at the top score is marked
`ambiguous`; the rest are `candidate`.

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

The clean candidate table is checked against MS2 fragment spectra. Consensus
per-sample feature m/z/RT are matched to the Rust assignment tables, best-owner
scans are collected, and the local mzML is read for those MS2 spectra.

```sh
engine/target/release/imat-engine ms2-mirror \
  --pairs work/full-c18/isotope-pairing/neg-002/light-heavy-pairs-clean.csv \
  --consensus work/full-c18/consensus/consensus-neg-002/neg.tsv \
  --assignments-dir work/full-c18/engine-batch-native-full-001/assignments \
  --work-root work/full-c18 \
  --out-dir work/full-c18/ms2-mirror-neg
```

For each light/heavy spectrum pair, fragment peaks are compared after shifting
the heavy spectrum by `n × 1.00335483507 / z_fragment` for fragment charges 1–3.
The score is an intensity-weighted cosine on sqrt intensities; the unshifted
cosine is recorded as a control. A pair is `supported` only when the shifted
cosine and matched fraction pass the thresholds; a light feature with more than
one supported heavy candidate is marked `supported_ambiguous`.

| Mirror metric | neg | pos |
|---|---:|---:|
| Clean pairs checked | 5,114 | 5,173 |
| Pairs with MS2 spectra | 752 | 653 |
| `supported` | 33 | 26 |
| `supported_ambiguous` | 50 | 26 |
| `weak` | 167 | 117 |
| `rejected` | 502 | 484 |
| `no_ms2` | 4,362 | 4,520 |
| Unique supported light features | 33 | 26 |
| Lights with multiple supported heavies | 22 | 12 |
| Samples loaded | 18 | 18 |
| MS2 spectra loaded | 6,133 | 5,345 |

The high `no_ms2` count reflects limited MS2 ownership among these features,
not a failed file read (0 missing mzML files).

Examples:

```text
supported:
  light 2405 -> heavy 8151, n_13C = 14
  shifted cosine 0.709, unshifted cosine 0.0, matched fraction 0.276
  9/9 compared sample pairs supported

ambiguous:
  light 2405 -> heavy 8151 (n=14) and light 2405 -> heavy 6607 (n=15)
  both pass the mirror threshold, so the carbon number is not unique
```

The second example is important: MS2 mirroring can reject many false pairs, but
it does not by itself choose between two different label shifts for the same
light feature. That requires an isotope-envelope/carbon-number check.

## Outputs

```text
isotopes.csv                         all features with chain/parent annotations
monoisotopic-features.csv            chain-start features with per-sample intensities
monoisotopic-samples.csv             sample index / filename / group
light-heavy-pairs.csv                ranked candidate pairs with evidence/flags
light-heavy-pairs-clean.csv          only evidence_class=clean rows
isotope-summary.json                 counts and parameters

ms2-mirror/light-heavy-pairs-with-ms2.csv       all clean pairs with mirror results
ms2-mirror/light-heavy-pairs-ms2-supported.csv  unique supported pairs
ms2-mirror/light-heavy-pairs-ms2-ambiguous.csv  multiple supported heavies
ms2-mirror/ms2-mirror-summary.json              counts
```

Monoisotopic filter effect on 15 ppm / 3 s isotope-like pairs:

| Polarity | Before features | Before pairs | After features | After pairs |
|---|---:|---:|---:|---:|
| neg | 135,314 | 33,271 | 93,810 | 1,348 |
| pos | 150,458 | 33,466 | 107,123 | 1,650 |

Artifacts:

```text
work/full-c18/isotope-pairing/neg-002/
work/full-c18/isotope-pairing/pos-002/
work/full-c18/ms2-mirror-neg-004/
work/full-c18/ms2-mirror-pos-004/
```

## What this proves and what it does not

It proves that:

- the OpenMS consensus table can be parsed directly by the Rust engine;
- isotope-like ladders are detected and annotated without modifying source data;
- C12/C13 group presence and enrichment can generate a clean candidate subset;
- MS2 fragments can be matched after label-shift correction and natural-isotope
  pairs can be separated from shifted fragment patterns;
- the candidate and validation tables are auditable and reproducible.

It does not yet prove:

- that a clean or MS2-supported pair is the correct metabolite pair;
- that natural isotope peaks and true label peaks are fully separated;
- that the chosen `n_13C` is unique when multiple heavy candidates pass MS2;
- formula identity or library identity.

## Next steps

1. Add isotope-envelope/carbon-number consistency to resolve
   `supported_ambiguous` cases.
2. Compare supported/ambiguous pairs with stable-isotope carbon-number results
   from an independent tool.
3. Add a per-sample isotope audit (featureXML level) to separate natural
   isotopes from label envelopes before consensus.
4. Only after those checks, feed monoisotopic/envelope features to formula
   prediction and library search.
