# ADR 0002 — OpenMS preprocessing contract

- Status: accepted for M1 pilot
- Date: 2026-11-30

## Context

We need reproducible LC-MS feature detection, RT alignment and cross-sample
linking without R/xcms/tidymass. Inputs are centroided mzML from a Thermo
Orbitrap, negative mode. Vendor RAW is out of scope for the runtime product.

## Decision

Use the official BioContainers OpenMS image:

```text
quay.io/biocontainers/openms:3.6.0--hc52dbad_0
```

Pipeline:

```text
FeatureFinderMetabo
  → MapAlignerPoseClustering (reference = QC)
  → FeatureLinkerUnlabeledKD
  → consensus.consensusXML
  → TextExporter / optional consensusparquet
```

All parameters and command lines are recorded in `manifest.json`. The run
directory is immutable; a new run uses a new `run_id`.

## Why these tools

- `FeatureFinderMetabo` is OpenMS's untargeted metabolomics feature finder
  (mass traces → elution peaks → isotope/adduct-aware features).
- `MapAlignerPoseClustering` is a mature RT alignment tool with explicit
  transformation output.
- `FeatureLinkerUnlabeledKD` links features across runs with RT/m/z tolerances.
- `TextExporter` gives an inspectable table independent of OpenMS XML.

## Consequences

- Feature boundaries/counts will differ from xcms/tidymass; matching xcms is not
  a goal.
- Defaults must be tuned for this matrix; the first run is a sensitivity pilot,
  not a validated method.
- FeatureFinderMetabo is slower than centWave on small files in published
  benchmarks; the gain is architecture/reproducibility, not raw speed.
- `consensusparquet` support must be verified in the pinned image; TSV remains
  the stable export.
- OpenMS image/version must be pinned and its ID recorded.

## Validation

- process all four demo files;
- record feature counts, m/z/RT ranges and run times;
- compare descriptively with legacy xcms/tidymass tables;
- do not claim identity, FDR or quantitative accuracy.
