# ADR 0004 — OpenMS baseline parameters for the first pilot

- Status: accepted for M1 only
- Date: 2026-11-30

## Context

The legacy xcms/tidymass work used centWave-like settings:

- noise = 500 (absolute intensity)
- ppm = 15 (tuning baseline; later profiles used 8/15)
- peakwidth = 5–30 s

OpenMS `FeatureFinderMetabo` defaults are different:

- `noise_threshold_int = 10`
- `mass_error_ppm = 20`
- `chrom_fwhm = 5 s`
- `chrom_peak_snr = 3`
- `isotope_filtering_model = metabolites (5% RMS)`
- `min_trace_length = 5 s`
- `quant_method = area`

Using the OpenMS defaults unchanged would produce a much noisier feature set and
make the first pilot slower and harder to compare with the legacy work.

## Decision

For the first pilot only, override two parameters:

```text
-algorithm:common:noise_threshold_int 500
-algorithm:mtd:mass_error_ppm 10
```

Everything else starts from OpenMS defaults and is recorded in the run manifest.

## Consequences

- The pilot is a **baseline**, not a validated parameter set.
- Feature counts will still differ from xcms because the algorithms differ.
- Parameter sensitivity must be measured in separate runs; do not promote these
  values to production without a fixed-input comparison.
- `mz_scoring_13C` remains `false`; ¹³C-specific behavior must be validated on
  labeled/Mock controls before changing it.
