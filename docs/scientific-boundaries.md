# Scientific boundaries

This project is a **candidate evidence engine**, not a compound identification
or validated quantification platform.

## What the outputs mean

- OpenMS features are algorithmic candidates; their boundaries depend on
  parameters and preprocessing.
- MS1–MS2 assignments are evidence, not proof of structure. A shared spectrum
  is ambiguous even when one feature is the "best owner".
- Feature-network edges (isotope/adduct/ISF/RT/abundance) are hypotheses.
- Spectral/database matches are putative; no standard, replicate or calibrated
  FDR validation is implied.
- ¹³C light/heavy pairing is a separate custom evidence layer; OpenMS does not
  perform it.

## What the outputs do not mean

- "Unlabeled" is not a conclusion from a missing heavy signal.
- "No MS2" does not mean the compound has no MS2; it may be below the detection
  or feature-detection limit.
- "Unique" MS1–MS2 assignment is not an identity confirmation.
- A feature count difference from CD/tidymass/xcms is not by itself an error;
  the tools use different algorithms and counting semantics.

## Required provenance

Every result must be traceable to:

- input mzML path and SHA-256;
- OpenMS image/version;
- all parameters and command lines;
- software versions (Go/Rust/OpenMS);
- output SHA-256 and timings;
- whether the step was exploratory or production-frozen.

## ¹³C-specific cautions

- Soybean continuous ¹³C labeling creates complex isotopologue distributions;
  do not assume a single M+n envelope.
- Centroiding/feature detection may merge or split closely spaced isotopologues;
  inspect known controls.
- Light/heavy pairing tolerances are in ppm; any new preprocessing must be
  validated against known pairs/anchors, not assumed.

## Comparison policy

- Compare tools at the **MS2-scan level** (e.g., per MS2, nearest MS1 feature),
  not at "number of features with MS2".
- Report unique/shared/ambiguous/unassigned categories separately.
- Keep the legacy tidymass/xcms results as historical evidence, not ground truth.
- Do not promote exploratory thresholds to production without a fixed-input
  comparison and documented limits.
