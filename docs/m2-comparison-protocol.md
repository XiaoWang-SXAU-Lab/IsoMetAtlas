# M2 comparison protocol — MS2-scan level

Date: 2026-12-01

## Why not compare "features with MS2"

A feature can own several MS2 scans along its elution profile, and one MS2 scan
can have several candidate features in a wide RT window. A count of "features
with at least one MS2" therefore hides:

- one-to-many sharing;
- scans with no feature (`no_feature`);
- MS2 scans with no usable precursor (`no_precursor`);
- differences in feature-table density rather than MS2 coverage.

The comparison unit is one **MS2 scan**, identified by
`<sample_id>|scan=<mzML spectrum index>`. This is independent of how either
tool names features.

## Comparison A — baseline vs tuned (implemented, runnable)

```bash
python -X utf8 scripts/compare_assignment_runs.py \
  --run-a work/full-c18/engine-batch-baseline-001 \
  --run-b work/full-c18/engine-batch-tuned-neg-001 \
  --label-a baseline --label-b tuned-neg \
  --out work/full-c18/compare-baseline-tuned-neg
```

Reports, per common sample and in aggregate:

- `both_assigned`, `a_only_assigned`, `b_only_assigned`, `neither_assigned`;
- `a_ambiguous`, `b_ambiguous`;
- assigned-rate and Jaccard at the scan level;
- `same_feature_geometry` when both runs assigned the scan: feature m/z within
  10 ppm and feature apex RT within 2 s (configurable). Feature IDs are not
  stable across OpenMS runs, so IDs are not compared.

## Comparison B — external CD / tidymass (harness implemented, data needed)

The external tool must export **one row per MS2-to-feature candidate**, not a
feature-level summary. Minimum columns:

| Column | Meaning |
|---|---|
| `sample_id` | sample name; add the polarity prefix with `--sample-prefix neg:` if absent |
| `ms2_id` | `<sample>|scan=<index>`, or a bare scan index with `--ref-scan-col` |
| `feature_id` | the external tool's feature/variable ID |

Optional columns:

| Column | Use |
|---|---|
| `feature_mz` | geometry agreement |
| `feature_rt_seconds` | geometry agreement |
| `assignment_quality` | quality transition audit |
| `is_best` | restrict to best candidates |

Reference assignment semantics:

- `assignment_quality = unique` or `shared_best_owner` marks an owner;
  `ambiguous`, `shared_non_owner`, `no_feature` and `no_precursor` do not.
- If quality metadata is absent, `is_best` marks the owner row. If neither is
  present, a scan with exactly one distinct `feature_id` is treated as an
  assigned candidate; multiple distinct candidates are
  `ref_unresolved_multi_candidate` and are **not** collapsed into an owner.
- `ref_multi_feature_ms2` counts distinct feature IDs, not duplicate rows.
- Reference keys are normalized to `<sample>|scan=<int>`: bare scan indices,
  `scan=N`, full keys and leading zeros all resolve to the same key. A full-key
  sample or scan that conflicts with the sample/scan columns or
  `--sample-prefix` is rejected instead of silently matched.
- Geometry agreement is only evaluated when both owner sides have finite m/z
  and RT; missing geometry is excluded from the denominator.

Run:

```bash
python -X utf8 scripts/compare_ms2_reference.py \
  --ours-run work/full-c18/engine-batch-baseline-001 \
  --reference path/to/cd-or-tidymass-export.csv \
  --out work/full-c18/cd-compare \
  --ref-sample-col "Sample Name" \
  --ref-ms2-col "MS2 Scan" \
  --ref-feature-col "Feature ID" \
  --sample-prefix neg:
```

Reports:

- `ours_assigned_rate`, `ref_assigned_rate`, `assigned_jaccard`;
- `ours_only` / `ref_only` scans;
- `ref_multi_feature_ms2`: how often the external tool emits multiple distinct
  features for one scan (the old tidymass 1-vs-many symptom);
- `same_feature_geometry_rate` when the reference supplies feature m/z and RT;
- per-sample CSV and optional per-scan details (`--details`).

## Interpretation rules

- A higher assigned rate is not automatically better: a too-permissive feature
  table can assign a precursor to a chemically implausible feature. Always
  inspect m/z/RT error distributions and blank/QC behavior.
- Feature IDs are tool-local. Never join OpenMS `feature_id` to a CD/tidymass
  feature ID without an explicit mapping.
- The external table usually contains only assigned scans. `neither` is computed
  over the union of both tables and is not a full no-feature audit unless both
  sides also export `no_feature` rows.
- `ambiguous` is not an assignment. Report it separately.
- This protocol compares MS1-MS2 association coverage, not compound identity,
  annotation accuracy or FDR.

## Current status

- Baseline vs tuned: complete; see `docs/m2-batch-20261201.md` (Jaccard 0.9969
  neg, 0.9948 pos; geometry agreement 99.71% / 99.49%).
- CD/tidymass: waiting for a per-scan reference export; no reference table was
  present in the old handoff directory, and the old RDS/RDA objects could not be
  read reliably on this machine.
- Harness self-test: a synthetic reference built from `neg:QC_01` gives
  Jaccard 1.0 and geometry agreement 1.0.
