# Rust data engine

Status: **M2/M5 prototypes implemented** (single-sample and dataset-wide batch
association, CSV + Parquet; isotope pairing, MS2 mirror and co-elution feature
network).

## What it does

```text
mzML (MS2 scans + precursor.selectedIon)
  + OpenMS featureXML (per sample)
  → per-sample, scan-level MS1–MS2 association
  → assignments.csv / assignments.parquet + summary.json
  → batch-summary.json / batch-summary-samples.csv
```

The engine works per sample at scan level, from mzML precursor metadata and
OpenMS featureXML.

## Build

Builds go outside the Synology-synced checkout, into a platform-specific
`<build-root>/cargo-target`; the stable binary is copied to
`<build-root>/bin/imat-engine[.exe]`. Do not build into `engine/target/` when
the checkout is synced between Windows and macOS.

Windows: Rust needs MinGW `gcc` / `dlltool` / `as`; `build.ps1` discovers
WinLibs and sets `CARGO_TARGET_DIR`.

```powershell
winget install --id BrechtSanders.WinLibs.POSIX.UCRT --exact
cd engine
powershell -ExecutionPolicy Bypass -File .\build.ps1
```

macOS/Linux:

```bash
cd engine
./build.sh
```

Set `ISOMETATLAS_BUILD_ROOT` to override the default root. The default roots
are `%LOCALAPPDATA%\IsoMetAtlas-build\windows-<arch>`,
`~/Library/Caches/IsoMetAtlas-build/macos-<arch>`, and
`${XDG_CACHE_HOME:-$HOME/.cache}/IsoMetAtlas-build/linux-<arch>`. See
`BUILDING.md`.

## Run

```bash
imat-engine associate \
  --mzml work/full-c18/mzml/neg/QC_01.mzML \
  --features work/full-c18/baseline/baseline-both-002/neg/features/QC_01.featureXML \
  --out work/full-c18/engine-test/QC_01.assignments.csv \
  --sample-id neg:QC_01 \
  --mz-tol-ppm 10 \
  --rt-tol-seconds 30
```

Options:

- `--only-best`: emit only the best candidate per MS2 (plus `no_feature` /
  `no_precursor`);
- `--ignore-charge`: do not skip a candidate when both charges are known and
  differ;
- `--out x.json`: JSON rows instead of CSV;
- `--summary path`: summary JSON path (default `<out>.summary.json`).

### Batch mode

```bash
imat-engine associate-batch \
  --manifest work/full-c18/dataset-manifest.json \
  --features-root work/full-c18/baseline/baseline-both-002 \
  --out-dir work/full-c18/engine-batch-baseline-001 \
  --workers 8
```

For a single-polarity tuned feature root:

```bash
imat-engine associate-batch \
  --manifest work/full-c18/dataset-manifest.json \
  --features-root work/full-c18/baseline/baseline-neg-tuned-002 \
  --out-dir work/full-c18/engine-batch-tuned-neg-001 \
  --polarity neg --workers 8
```

Batch options:

- `--features-template`: default
  `{polarity}/features/{normalized_id}.featureXML`; placeholders
  `{polarity}`, `{normalized_id}`, `{sample_id}`, `{role}`, `{group}`;
- `--workers`: rayon worker pool; `0` = available CPUs, capped at 8;
- `--polarity`: `pos`, `neg`, or `both`;
- `--sample id1,id2`: restrict to specific `sample_id` or `normalized_id`;
- `--max-samples`: smoke tests;
- `--no-parquet`: CSV/JSON only.

A failed sample is recorded in `batch-summary.json` and does not stop the rest
of the batch. Output directories are never overwritten.

### Isotope recognition / light-heavy pairing

Input is an OpenMS `TextExporter` consensus TSV. The command annotates
isotope-like chains and proposes C12/C13 light/heavy candidates; it does not
modify the source table. A geometric M/M+1 chain is not automatically treated
as a natural-isotope relationship: each child records `relationship_evidence`
(`coobserved`, `cross_group_only`, `no_cooccurrence`, `no_signal`) and
`cooccurrence_samples`. Unresolved children remain in
`monoisotopic-features.csv` with `monoisotopic_status=unresolved_isotope_child`,
and they remain eligible as light candidates with
`light_relationship_unresolved` provenance; coobserved natural-isotope children
are still excluded.

```bash
imat-engine isotope \
  --consensus work/full-c18/consensus/consensus-neg-002/neg.tsv \
  --out-dir work/full-c18/isotope-pairing/neg-002 \
  --mz-tol-ppm 10 --rt-tol-seconds 3 \
  --max-isotope-shift 3 --max-label-shift 20 \
  --min-group-fraction 0.2 --min-enrichment 1.5
```

Outputs: `isotopes.csv`, `light-heavy-pairs.csv`,
`light-heavy-pairs-clean.csv`, `monoisotopic-features.csv`,
`monoisotopic-samples.csv`, `isotope-summary.json`. Pair rows carry mass/RT
errors, C12/C13 presence and enrichment, flags (`natural_isotope_like`,
`relationship_unresolved`, `light_relationship_unresolved`,
`incomplete_labeling`, `low_group_enrichment`) and `evidence_class=clean` for
the conservative subset. `monoisotopic-features.csv` keeps chain starts and
unresolved isotope children for downstream formula/library work. See
`docs/isotope-pairing-prototype-20261201.md`.

### Feature network (co-elution / de-duplication)

Input is the same OpenMS consensus TSV. The network emits isotope, adduct,
in-source-fragment (ISF) and recurrent-ion relationships. It is deliberately
split into **core relationships that can be merged** and **context edges that
must remain separate**:

- natural isotope: M+1..M+n within the m/z/RT tolerance;
- adduct: same neutral mass after applying the adduct offsets;
- ISF: intact-ion m/z minus a neutral loss;
- recurrent ion: same m/z at different RT in the same injection.

Only strong, consistent natural-isotope and all-pair-compatible adduct edges
are used for connected components. ISF edges are evidence context and are
never merged into a molecule component. Recurrent-ion clusters are linked for
audit but never merged. Candidate edges remain visible in the edge table.

```bash
imat-engine feature-network \
  --consensus work/full-c18/consensus/consensus-neg-002/neg.tsv \
  --adducts configs/relations/adducts-negative.csv \
  --losses configs/relations/neutral-losses.csv \
  --out-dir work/full-c18/feature-network/neg-001 \
  --mz-tol-ppm 5 --rt-tol-seconds 3 \
  --min-shared-samples 3 \
  --min-correlation 0.75 --strong-correlation 0.90
```

For positive-mode data use `configs/relations/adducts-positive.csv`. The
defaults are negative-mode adducts, so always pass the matching table
explicitly for positive mode.

Outputs:

| File | Content |
|---|---|
| `network-nodes.csv` | one row per consensus feature, with isotope role, component ID/size, representative flag and recurrent-cluster fields |
| `network-edges.csv` | one row per relationship hypothesis, with kind, annotation, m/z/RT error, correlation/co-occurrence, `status` (`strong`/`candidate`/`unresolved`/`recurrent`), `core_edge`, and component ID |
| `network-components.csv` | de-duplication groups; `member_indices`, representative feature/RT, RT/m/z span and `edge_types` |
| `recurrent-ion-clusters.csv` | recurrent m/z groups at different RT; **never** molecule components |
| `network-summary.json` | counts by edge kind/status, core/dedup counts and the exact options |

`core_edge=true` means the edge was used to construct a component. An edge with
`status=strong` but `core_edge=false` is still evidence but failed a consistency
rule (for example, conflicting adduct roles or an isotope-chain conflict), so
it was kept out of de-duplication. `intensity_ratio` for isotope edges is the
median child/parent ratio, preferring C12 samples when available; the ratio is
used only as a broad natural-isotope guard.

See `docs/feature-network-20261202.md` for the design, current full-C18 counts
and scientific limits.

### MS2 mirror validation

```bash
imat-engine ms2-mirror \
  --pairs work/full-c18/isotope-pairing/neg-002/light-heavy-pairs.csv \
  --consensus work/full-c18/consensus/consensus-neg-002/neg.tsv \
  --assignments-dir work/full-c18/engine-batch-baseline-001/assignments \
  --work-root work/full-c18 \
  --out-dir work/full-c18/ms2-mirror/neg-002 \
  --mz-tol-ppm 10 --rt-tol-seconds 3 --peak-tol-ppm 20 \
  --min-cosine 0.5 --min-matched-fraction 0.1
```

The command joins each isotope-pair candidate to `best_owner` MS2 scans from
the per-sample assignment tables, opens the local mzML spectra, and compares
light versus heavy fragments after the expected `n_13c` mass shift. It writes
`light-heavy-pairs-with-ms2.csv`,
`light-heavy-pairs-ms2-supported.csv`,
`light-heavy-pairs-ms2-ambiguous.csv`,
`light-heavy-pairs-ms2-hypothesis-ambiguous.csv` and
`ms2-mirror-summary.json`. Each row keeps the pair evidence class/status/flags
and `pair_charge_used`, and reports `ms2_status`:

- `supported`: shifted cosine and matched fraction pass the thresholds;
- `supported_ambiguous`: more than one distinct heavy feature for the same
  light feature passes MS2 support;
- `supported_hypothesis_ambiguous`: one heavy feature has multiple supported
  `n_13c`/charge hypotheses; it is unresolved, not a distinct heavy;
- `weak`: partial cosine support;
- `rejected`: MS2 was compared but did not pass;
- `no_ms2`: no usable assigned MS2 pair was available. A completed comparison
  with zero cosine is `rejected`, not `no_ms2`.

The summary separately reports assignment/mzML/read diagnostics (`scans_requested`,
`scans_found`, `samples_without_assignments`, `ms2_files_missing`,
`spectra_read_failures`).

MS2 mirror support is candidate evidence, not identity. The prototype compares
fragments across different C12/C13 samples and uses the full precursor label
count for every fragment; fragments containing fewer labeled carbons can shift
less and be missed. See the limitations in the isotope-pairing report.

For report figures, one scan can be printed as tab-separated `m/z\tintensity`
lines:

```bash
imat-engine ms2-spectrum \
  --mzml work/full-c18/mzml/pos/soybean-C13-leaf-3.mzML \
  --scan 5805 --top 120
```

## Output

One row per MS2 × candidate feature, plus one row for each MS2 with no
candidate. Key columns:

```text
sample_id, ms2_id, ms2_scan_index, ms2_rt_seconds,
precursor_mz, precursor_charge, precursor_source,
isolation_lower, isolation_upper, isolation_target,
feature_id, feature_mz, feature_rt_seconds, feature_intensity, feature_charge,
mz_error_ppm, rt_error_seconds, assignment_score,
candidate_rank, candidate_count, best_owner, assignment_quality,
charge_match, mz_tol_ppm, rt_tol_seconds, engine_version
```

`assignment_quality`:

- `unique`: one candidate;
- `shared_best_owner`: multiple candidates, this is the best one;
- `shared_non_owner`: multiple candidates, not the best;
- `ambiguous`: multiple candidates tied for best, no automatic owner;
- `no_feature`: precursor found but no feature within tolerances;
- `no_precursor`: MS2 has no selected ion or isolation target.

A feature may own multiple MS2 scans from its elution profile. An MS2 scan has
at most one best-owner feature. This is the intended DDA semantics.

## Real-sample check

`neg:QC_01` (26,130 features, 7,772 MS2 scans):

```text
runtime: 0.5 s
ms1_count: 1,309
ms2_count: 7,772
ms2_with_selected_ion: 7,772
ms2_assigned: 3,097
unique: 1,516
shared_best_owner: 1,581
ambiguous: 0
no_feature: 4,675
no_precursor: 0
```

The 4,675 `no_feature` scans are recorded explicitly as feature-gap and
parameter evidence.

## Next steps

- Filtered feature-table input for the feature network (blank/QC/intensity)
  and comparison with the legacy prototype.
- Adduct- and ISF-specific MS2 evidence; the current ISF edges are MS1 context
  only.
- Fragment-specific ¹³C mirror checks; the current mirror uses precursor
  `n_13c` for all fragments.
- Presentation requirements and viewer work are deferred until specified.

## Build notes

- Active toolchain: `stable-x86_64-pc-windows-gnu`;
- `mzdata 0.69` with `mzml` + `zlib-rs`;
- `roxmltree` for featureXML;
- `rayon` for batch parallelism;
- `arrow`/`parquet 60.2` for typed assignment tables;
- `clap`, `serde`, `csv`, `chrono`.
