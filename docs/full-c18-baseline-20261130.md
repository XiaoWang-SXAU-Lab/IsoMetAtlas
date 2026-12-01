# Full C18 baseline FeatureFinderMetabo — 2026-11-30

Run: `work/full-c18/baseline/baseline-both-002`

## Parameters

```json
{
  "noise_threshold_int": 500,
  "mass_error_ppm": 10,
  "chrom_fwhm": 5,
  "chrom_peak_snr": 3
}
```

OpenMS 3.6.0 container; 8 parallel files × 2 threads.

## Execution

```text
status: succeeded
samples: 59/59
failed: 0
elapsed: 101.4 s
```

## Feature counts

| polarity | n | mean | median | min | max |
|---|---:|---:|---:|---:|---:|
| neg | 29 | 24,449 | 26,053 | 8,857 | 30,420 |
| pos | 30 | 26,640 | 29,093 | 6,458 | 35,520 |

By role:

| polarity | role | n | mean | median | min | max |
|---|---|---|---:|---:|---:|---:|
| neg | blank | 3 | 11,444 | 10,963 | 10,674 | 12,694 |
| neg | internal_standard | 1 | 8,857 | 8,857 | 8,857 | 8,857 |
| neg | label (C13) | 9 | 28,544 | 28,990 | 26,071 | 30,420 |
| neg | mock (C12) | 9 | 25,044 | 24,964 | 23,631 | 26,627 |
| neg | qc | 7 | 26,222 | 26,053 | 25,936 | 27,331 |
| pos | blank | 4 | 9,101 | 8,574 | 6,458 | 12,798 |
| pos | internal_standard | 1 | 9,510 | 9,510 | 9,510 | 9,510 |
| pos | label (C13) | 9 | 33,169 | 33,160 | 30,148 | 35,520 |
| pos | mock (C12) | 9 | 28,997 | 29,053 | 27,386 | 30,835 |
| pos | qc | 7 | 27,685 | 28,180 | 25,340 | 29,511 |

## Interpretation

- All 59 files processed; no failures.
- Blanks have fewer features than biological/QC samples, as expected.
- Feature count alone is not quality; tuning must use QC reproducibility and
  blank specificity.
- This is a pilot baseline on one LC-MS dataset; parameter sensitivity is being
  measured in `tune-neg-001`.

Artifacts:

```text
work/full-c18/baseline/baseline-both-002/
  <pol>/features/<sample>.featureXML
  baseline-status.json
  baseline-feature-counts.csv
  baseline-feature-summary.csv
  baseline-report.md
  logs/
```

The failed `baseline-both-001` is retained as an audit record (missing output
directories); `002` is the corrected run.
