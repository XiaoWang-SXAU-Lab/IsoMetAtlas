# Full C18 dataset — conversion, baseline, tuning and consensus

Date: 2026-12-01
Status: neg and pos tuning complete; full consensus complete.

## 1. Dataset and conversion

Dataset: `D:/BaiduNetdiskDownload/C18 banjixing`

```text
pos: 30 RAW (7 QC, 4 blank, 1 IS, 9 C12, 9 C13)
neg: 29 RAW (7 QC, 3 blank, 1 IS, 9 C12, 9 C13)
total: 59 RAW, 8.25 GB
```

Acquisition: full-scan DDA.

Conversion (internal test only; product takes user-provided mzML):

- ThermoRawFileParser 1.4.5 BioContainer;
- 8 parallel workers;
- 59/59 mzML, 0 failures, wall 4 min 16 s, output 3.7 GB;
- mzML QC 59/59: centroid, MS2 selected-ion present, RT unit minute, DDA;
- MS1 1,305–1,377 and MS2 7,750–8,180 per file.

The product does **not** package vendor conversion. ADR 0006.

## 2. Baseline FeatureFinderMetabo

Run: `work/full-c18/baseline/baseline-both-002`

```text
noise_threshold_int = 500
mass_error_ppm = 10
chrom_fwhm = 5
chrom_peak_snr = 3
59/59 succeeded, 0 failed, elapsed 101.4 s
```

| polarity | n | mean features | median | min | max |
|---|---:|---:|---:|---:|---:|
| neg | 29 | 24,449 | 26,053 | 8,857 | 30,420 |
| pos | 30 | 26,640 | 29,093 | 6,458 | 35,520 |

Blanks are lower (neg median 10,963; pos 8,574), as expected. Feature count alone
is not quality.

## 3. Parameter tuning (neg)

Run: `work/full-c18/tuning/tune-neg-002`

Tuning samples: QC_01–03 + BK_05 + C12-leaf-1 + C13-leaf-1.
Validation: QC_04–07 (disjoint).

Two issues found and fixed during the first pass:

1. The Python matcher was O(n²) and stalled for tens of minutes on 20k–30k
   features. Replaced with a sorted m/z + bisect matcher; 30k×30k scoring now
   takes ~0.2 s.
2. The first grid's noise values (100–2000) were below this data's intensity
   floor; noise/SNR trials produced identical feature sets. A sensitivity test
   showed the meaningful noise range is 10k–100k.

### Candidates and held-out validation

| candidate | noise | fwhm | train QC complete | train blank high | train features | validation QC complete | validation detection | validation features |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| balanced | 30,000 | 5 | 0.754 | 0.078 | 14,213 | 0.731 | 0.829 | 14,012 |
| balanced-2 | 30,000 | 8 | 0.744 | 0.068 | 12,159 | 0.712 | 0.815 | 12,236 |
| balanced-3 | 30,000 | 12 | 0.725 | 0.061 | 11,150 | 0.677 | 0.801 | 11,339 |
| reproducibility-first | 100,000 | 5 | 0.821 | 0.073 | 5,049 | 0.797 | 0.872 | 5,099 |
| coverage-first | 10,000 | 5 | 0.663 | 0.146 | 25,285 | 0.616 | 0.755 | 24,475 |
| coverage-2 | 10,000 | 8 | 0.647 | 0.094 | 20,529 | 0.598 | 0.739 | 20,385 |

All candidates use `mass_error_ppm=10`, `chrom_peak_snr=3` unless noted.
Validation has no blanks, so blank metrics are not reported there.

### Recommendation

1. **Balanced (default)**
   ```text
   noise_threshold_int = 30000
   mass_error_ppm = 10
   chrom_fwhm = 5
   chrom_peak_snr = 3
   ```
   Train QC 0.754, blank high 0.078, 14,213 features;
   validation QC 0.731, detection 0.829, 14,012 features.

2. **Reproducibility-first**
   ```text
   noise_threshold_int = 100000
   mass_error_ppm = 10
   chrom_fwhm = 5
   chrom_peak_snr = 3
   ```
   Validation QC 0.797, detection 0.872, but only 5,099 features. Use when
   reproducibility matters more than coverage.

3. **Coverage-first**
   ```text
   noise_threshold_int = 10000
   mass_error_ppm = 10
   chrom_fwhm = 5
   chrom_peak_snr = 3
   ```
   Validation QC 0.616, detection 0.755, 24,475 features. More features, more
   blank signal and lower QC reproducibility.

SNR 50 and ppm 5 changed little; noise and fwhm are the effective levers on
this dataset.

### Pos tuning

Run: `work/full-c18/tuning/tune-pos-001`

Tuning QC_01–03 + BK_01 + C12/C13; validation QC_04–07.

| candidate | noise | fwhm | train QC complete | train blank high | train features | validation QC complete | validation detection | validation features |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| default / reproducibility | 100,000 | 5 | 0.787 | 0.092 | 8,450 | 0.736 | 0.828 | 8,727 |
| reproducibility-2 | 100,000 | 8 | 0.773 | 0.084 | 7,583 | 0.709 | 0.813 | 7,775 |
| coverage | 30,000 | 5 | 0.658 | 0.099 | 22,652 | 0.596 | 0.738 | 23,856 |
| coverage-2 | 30,000 | 8 | 0.655 | 0.074 | 18,042 | 0.594 | 0.731 | 18,990 |
| coverage-3 | 10,000 | 5 | 0.619 | 0.100 | 26,459 | 0.550 | 0.708 | 28,884 |

Pos is noisier / has fewer reproducible features than neg. The default pos
choice is noise 100k / FWHM 5; use 30k / FWHM 5 only if coverage is more
important than QC reproducibility.

### Per-polarity recommendation

| polarity | purpose | noise | ppm | fwhm | snr | validation QC complete | validation detection | validation features |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| neg | balanced (default) | 30,000 | 10 | 5 | 3 | 0.731 | 0.829 | 14,012 |
| neg | reproducibility-first | 100,000 | 10 | 5 | 3 | 0.797 | 0.872 | 5,099 |
| neg | coverage-first | 10,000 | 10 | 5 | 3 | 0.616 | 0.755 | 24,475 |
| pos | balanced (default) | 100,000 | 10 | 5 | 3 | 0.736 | 0.828 | 8,727 |
| pos | coverage-first | 30,000 | 10 | 5 | 3 | 0.596 | 0.738 | 23,856 |

The two polarities do not share the same optimum; record the polarity with the
parameter set and do not apply one silently to the other.

## 4. Full per-polarity consensus

Baseline features; blanks excluded; `FeatureLinkerUnlabeledKD`; 26 inputs per
polarity (QC + C12 + C13 + IS).

| polarity | inputs | consensus rows | size 1 | size 2 | size 3 | size 4 | size 26 |
|---|---:|---:|---:|---:|---:|---:|---:|
| neg | 26 | 135,314 | 39,975 | 20,001 | 20,920 | 8,388 | 352 |
| pos | 26 | 150,458 | 45,368 | 21,784 | 22,065 | 9,350 | 509 |

High singleton counts are expected with 26 diverse samples; this is a
descriptive full-data test, not a validated feature table.

## 5. Runtime

```text
conversion           ~256 s
baseline             101.4 s
tuning neg           ~432 s + validation
tuning pos           ~483 s + validation
consensus neg        43.6 s (link 32.9 + export 10.6)
consensus pos        51.3 s (link 40.2 + export 11.1)
```

The earlier tuning delay was the O(n²) scoring bug, not OpenMS or conversion.

## 6. Artifacts

```text
work/full-c18/
  dataset-manifest.json
  mzml-qc.csv / mzml-qc-summary.json
  baseline/baseline-both-002/
  tuning/tune-neg-001/          # first grid; kept as audit
  tuning/tune-neg-002/          # refined grid + validation
  tuning/tune-pos-001/          # refined grid + validation
  consensus/consensus-neg-002/
  consensus/consensus-pos-001/
```

Product boundaries:

- conversion is external/user-provided (ADR 0006);
- OpenMS is mzML-only;
- DIA is a separate branch;
- no vendor DLLs in the application;
- no identity/FDR/accuracy claim.

## 7. Next

- [x] finish pos tuning (`tune-pos-001`);
- [x] per-polarity parameter recommendations (above);
- [x] frozen full-data FeatureFinderMetabo pass with the chosen per-polarity
      sets (`baseline-neg-tuned-002`, `baseline-pos-tuned-001`);
- [x] M2 Rust MS1–MS2 association using mzML precursor metadata and the OpenMS
      feature tables, with one-to-one/ambiguity handling
      (`docs/m2-batch-20261201.md`);
- [ ] frozen tuned per-polarity consensus (feature pass is done; consensus is
      still the baseline consensus).
