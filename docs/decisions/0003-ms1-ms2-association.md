# ADR 0003 — Scan-level, per-sample MS1–MS2 association

- Status: accepted for M2
- Date: 2026-11-30

## Context

The tidymass path matched a group-level `variable_info` table to MGF precursor
m/z/RT with 15 ppm/30 s. It produced few matches and shared-spectrum
one-to-many assignments. Root causes include:

- MGF RT units not converted (`RTINMINUTES` treated as seconds);
- `PEPMASS` sometimes being a base peak/fragment/isolation center;
- group-level features vs per-sample MS2 scans;
- matching after missing-value/normalization filtering;
- many-to-many matching without one-to-one resolution.

CD associates MS2 to MS1 inside each raw file with vendor precursor metadata,
which is why its counts are not directly comparable.

## Decision

Implement MS1–MS2 association in Rust using mzML scan metadata:

1. read mzML with `mzdata`;
2. for each MS2 scan, extract:
   - `precursor.selectedIon.mz` and charge;
   - isolation window (audit only);
   - scan RT in seconds;
3. read OpenMS features for the same sample;
4. associate **per sample, before filtering/normalization**;
5. score candidates by m/z error, RT distance to apex, intensity, and
   charge/adduct/isotope consistency where available;
6. one-to-one assignment (greedy/Hungarian) or explicit ambiguity:
   - `unique`
   - `shared_best_owner`
   - `shared_non_owner`
   - `ambiguous`
   - `no_feature`
7. keep MS2-only spectra in a separate table;
8. export Parquet/JSON with all evidence columns.

No MGF in the runtime path.

## Why not OpenMS IDMapper alone

OpenMS `IDMapper` associates IDs/MS2 to features by RT/m/z, but its documented
behavior annotates an ID to **all overlapping features** when several overlap.
That preserves the same ambiguity. We can use IDMapper as a cross-check, but the
one-to-one/ambiguity logic lives in Rust where it can be tested and audited.

## Consequences

- extra work to parse featureXML and mzML precursors;
- need a per-sample feature table, not only a consensus table;
- MS2-only and ambiguous cases remain visible instead of being dropped;
- comparison with CD must be done at the MS2-scan level, not raw feature counts;
- ¹³C-specific pairing remains a separate downstream layer.
