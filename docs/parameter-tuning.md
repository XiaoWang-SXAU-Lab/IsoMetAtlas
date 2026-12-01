# Parameter tuning for wet-lab users

## Problem

OpenMS exposes dozens of parameters (`noise_threshold_int`, `chrom_fwhm`,
`mass_error_ppm`, `chrom_peak_snr`, …). Wet-lab users know the LC-MS method,
not these names. Showing raw parameters in the front-end shifts the burden to
the user and invites arbitrary choices.

## Acquisition-mode gate (first question)

Before tuning, determine **DDA vs DIA**:

- **DDA**: the FeatureFinderMetabo tuning workflow below applies.
- **DIA** (MSE/HDMSE/SONAR/SWATH/AIF/diaPASEF): separate branch. DIA needs
  vendor deconvolution and DIA-specific analysis (e.g. OpenSWATH/DIAMetAlyzer
  or an external DIA tool). Do not tune FeatureFinderMetabo as if it were DDA.

Vendor conversion is **user-provided and not packaged**. `recommend_conversion`
returns vendor/mode advice; Waters MSE/HDMSE/SONAR are explicitly flagged as
not solvable by msconvert alone.

## Approach

Two layers:

1. **A simple method wizard** in the front-end:
   - instrument/vendor;
   - column (C18/HILIC/other);
   - flow rate and gradient length;
   - polarity;
   - sample types and goal;
   - compute budget.

2. **A deterministic tuning harness**:
   - recommends a preset from the method metadata;
   - runs a small parameter search on a disjoint tuning subset;
   - scores QC reproducibility, blank specificity, coverage and runtime;
   - validates the top sets on held-out QC samples;
   - returns top 2–3 sets with trade-offs.

The LLM/AI-copilot explains the result and asks the user for goals; it does not
invent scores or decide pass/fail.

## Presets

`configs/method-presets.json` maps simple method descriptions to a baseline and
a parameter grid:

- Orbitrap / C18 / untargeted;
- Orbitrap / C18 semi-polar;
- QTOF / C18;
- Orbitrap / HILIC;
- timsTOF / C18;
- fallback C18.

A preset is a **starting point**, not a validated method. The tuning run is what
adapts it to the actual sample matrix.

## Tuning subset

Use disjoint samples:

```text
tuning:      QC_01–QC_03 + one blank + one C12 + one C13
validation:  QC_04–QC_07
```

Rules:

- never tune on the validation QC samples;
- use one blank per polarity; blanks are for specificity, not alignment anchors;
- keep C12/C13 biological samples in the tuning subset to avoid optimizing only
  for QC;
- record every sample ID, file hash and parameter set.

## Search strategy

Stage A — baseline preset.

Stage B — one-factor-at-a-time around the baseline:

```text
noise_threshold_int: 100, 500, 1000, 2000
chrom_fwhm:          3, 5, 8, 12 s
chrom_peak_snr:      3, 5, 10
mass_error_ppm:      5, 10, 20 (instrument-dependent)
```

Stage C — optional local refinement around the best 2–3 sets.

Stage D — validation on held-out QC.

The harness supports a trial budget and parallel trials. Long runs are executed
in the background with a status file.

## Metrics

| Metric | Definition | Direction |
|---|---|---|
| `qc_complete_frac` | fraction of features detected in every tuning QC | higher |
| `qc_detection_mean` | mean detection fraction across tuning QC | higher |
| `qc_rt_cv_median` | median RT CV across matched QC features | lower |
| `qc_mz_ppm_sd_median` | median m/z ppm SD across matched QC features | lower |
| `blank_high_frac` | fraction of QC features with blank/QC ratio > 0.2 | lower |
| `blank_median_ratio` | median blank/QC intensity ratio | lower |
| `features_median` | median feature count | report, not blindly maximize |
| `runtime_seconds` | trial runtime | lower |
| `validation.qc_complete_frac` | held-out QC reproducibility | higher |

Composite score (default weights):

```text
0.4 * qc_complete_frac
+ 0.3 * (1 - blank_high_frac)
+ 0.2 * min(1, features_median / target_features)
+ 0.1 * runtime_score
```

The weights are configurable. The report always shows the underlying metrics,
not only the composite.

## MCP and AI-copilot

MCP server: `mcp/server.py`.

Tools:

- `inventory_dataset`
- `recommend_preset`
- `start_conversion`
- `start_tuning`
- `get_status`
- `get_recommendation`
- `list_tuning_runs`

Skill: `skills/isometatlas-parameter-tuning/SKILL.md`.

The copilot should:

1. inspect the dataset and report roles/counts;
2. ask only the simple method questions;
3. recommend a preset in plain language;
4. convert one QC test file, then the full dataset;
5. start tuning on the disjoint subset;
6. poll status and explain metrics;
7. recommend 2–3 sets with validation results and limitations;
8. ask before the full run.

The copilot must not:

- invent scores/FDR/identity;
- tune on validation samples;
- hide conversion failures or CWT fallbacks;
- call a high feature count “better” without blank/QC evidence.

## Implementation

- `scripts/dataset_inventory.py` — inventory + sample roles.
- `scripts/convert_vendor_raw.py` — ProteoWizard msconvert conversion.
- `scripts/openms_tune.py` — deterministic OFAT tuning + held-out validation.
- `scripts/method_presets` via `configs/method-presets.json`.
- `mcp/server.py` — MCP tools.
- `skills/isometatlas-parameter-tuning/SKILL.md` — copilot workflow.

## Caveats

- Tuning is relative to this dataset and these samples; it is not FDR,
  identity or accuracy validation.
- QC reproducibility favors features present in QC; biological-only features
  may be penalized.
- Blank specificity depends on blank composition and injection order.
- Parameter sets should be re-validated when the LC method, column, instrument
  or sample matrix changes.
