# ADR 0005 — Alignment overrides for dense metabolomics features

- Status: accepted for M1 pilot
- Date: 2026-11-30

## Context

`MapAlignerPoseClustering` with OpenMS defaults on the four demo feature maps
produced identity transformations for every sample:

```text
Alignment failed (IllegalArgument): no data points for 'linear' model.
Using identity transformation for this file.
```

The defaults were:

- `algorithm:pairfinder:second_nearest_gap = 2.0`
- `algorithm:max_num_peaks_considered = 1000`
- `algorithm:superimposer:num_used_points = 2000`
- `algorithm:pairfinder:distance_MZ:max_difference = 0.3 Da`
- `algorithm:pairfinder:distance_RT:max_difference = 100 s`
- `algorithm:pairfinder:ignore_charge = false`

With 12k–30k features per sample, the default pairing constraints were too
strict and yielded zero usable pairs.

## Decision

Use these overrides for the pilot:

```text
-algorithm:pairfinder:second_nearest_gap 1.0
-algorithm:pairfinder:ignore_charge true
-algorithm:max_num_peaks_considered -1
-algorithm:superimposer:num_used_points -1
-algorithm:pairfinder:distance_MZ:unit ppm
-algorithm:pairfinder:distance_MZ:max_difference 20
-algorithm:pairfinder:distance_RT:max_difference 60
```

Evidence on Mock vs QC:

```text
pairs = 9,869
slope = 1.007611857122698
intercept = -1.580389342582123 s
```

The RT shifts are small (seconds), consistent with four injections of the same
method. The transformation is recorded as trafoXML.

## Follow-up: pre-alignment vs linker-internal RT transformation

A biological-only run (`openms-demo-bio-001`, Label/Mock/QC) was compared with
an identity baseline (`FeatureLinkerUnlabeledKD` on the unaligned featureXMLs):

| Run | size 3 | size 2 | size 1 | total |
|---|---:|---:|---:|---:|
| bio-001, pre-aligned | 2,867 | 15,124 | 44,283 | 62,274 |
| bio-identity, no pre-alignment | 2,876 | 15,161 | 44,182 | 62,219 |

The difference is negligible (9 size-3 features). `FeatureLinkerUnlabeledKD`
already performs its own RT transformation, and on this dataset the explicit
`MapAlignerPoseClustering` pre-alignment does not materially change the
biological consensus.

The 4-sample aligned run also showed that the Blank transformation (slope
1.0983, intercept −217 s, 2,597 pairs) reduced size-4 consensus features from
1,143 (identity first run) to 476. Blank is therefore excluded from alignment
anchors and biological consensus.

## Consequences

- These are pilot parameters, not validated alignment settings.
- The transformation must be inspected (slope/intercept/pair count), not just
  accepted because the tool exited 0.
- `ignore_charge=true` relaxes a chemically meaningful constraint; record it.
- If future data have larger RT shifts or sparser features, re-tune and compare
  against a QC anchor.
- **Pre-alignment is optional.** Use `MapAlignerPoseClustering` only when it
  demonstrably improves a fixed-input consensus; otherwise rely on the linker's
  internal RT transformation or identity.
- **Blank samples are not alignment anchors.** Detect their features for blank
  filtering, but keep them out of the biological alignment/consensus.
- The Rust downstream must use **raw RT per sample** for MS1–MS2 association;
  alignment is for cross-sample grouping, not for MS2 matching.
