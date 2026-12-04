# Fragment-specific ¹³C MS2 mirror search

Date: 2026-12-04

Status: **implemented, unit-tested and run on the full C18 negative/positive
clean-pair tables.** This is candidate evidence for review, not identity, FDR
or library validation.

## Why

The precursor-shift mirror applies `n_13c × 1.00335483507 / z_fragment` to
every fragment. A fragment that contains fewer labeled carbons shifts less, so
a true light/heavy pair can be missed when its fragments carry different label
counts. This mode lets every light fragment choose its own ¹³C count.

## Method

`imat-engine ms2-mirror --fragment-shifts` evaluates, for each charge
`z = 1..3`, every light fragment at targets

```text
target(k) = mz_light + k × 1.00335483507 / z,  k = 1..=n_13c
```

and matches the most intense unused heavy peak within `--peak-tol-ppm`. Strong
light fragments are matched first; a heavy peak can be used once. The cosine
is computed on square-root intensities over the same top-100 peaks as the
precursor mode. Unshifted fragments (`k = 0`) are not counted as labeling
evidence, so an identical unlabeled spectrum scores zero rather than becoming
weak/supported.

A fragment-shift comparison can support a pair only when all of the following
hold:

- shifted cosine ≥ `--min-cosine`;
- matched fraction ≥ `--min-matched-fraction`;
- at least `--min-labeled-fragments` matched fragments carry ≥ 1 label
  (default 3).

The precursor-shift comparison is still evaluated for every charge, and the
best passing comparison wins. The mode never silently replaces the default:
without `--fragment-shifts`, behavior and output are unchanged apart from the
new (empty) audit columns.

## Command

```sh
ENGINE="$HOME/Library/Caches/IsoMetAtlas-build/macos-arm64/bin/imat-engine"
"$ENGINE" ms2-mirror \
  --pairs work/full-c18/isotope-pairing/neg-002/light-heavy-pairs-clean.csv \
  --consensus work/full-c18/consensus/consensus-neg-002/neg.tsv \
  --assignments-dir work/full-c18/engine-batch-baseline-001/assignments \
  --work-root work/full-c18 \
  --out-dir work/full-c18/ms2-mirror/neg-002-fragment-001 \
  --mz-tol-ppm 10 --rt-tol-seconds 3 --peak-tol-ppm 20 \
  --min-cosine 0.5 --min-matched-fraction 0.1 \
  --fragment-shifts --min-labeled-fragments 3
```

For the positive mode, substitute the positive consensus, assignment set and
pair table; the mirror itself is polarity-agnostic.

## Audit columns

`light-heavy-pairs-with-ms2.csv` gains:

| Column | Meaning |
|---|---|
| `ms2_best_shift_mode` | `precursor` or `fragment` for the reported best comparison |
| `ms2_best_labeled_fragments` | matched fragments with ≥ 1 label; only in fragment mode |
| `ms2_best_label_shifts` | compact histogram of matched label counts, e.g. `3:2;7:1`; only in fragment mode |

`ms2-mirror-summary.json` gains `fragment_shift_mode`,
`min_labeled_fragments` and `fragment_shift_supported`.

## Verification

- `cargo test --locked`: **54 tests pass** (50 prior + 4 new).
- New tests cover: different label counts per fragment; no heavy-peak reuse;
  unlabeled spectra are not supported; the fragment mode supports a pair the
  precursor shift rejects; audit-string construction.
- Release build succeeds.
- Go tests (`go test ./...`), `go vet ./...` and
  `CGO_ENABLED=1 go test -race ./...` pass. The Go change in this session is an
  unrelated path-containment fix for symlinked run roots.

## Full-dataset comparison (2026-12-04)

The NAS-hosted mzML copies were unavailable, so the 59 RAW files were
reconverted on this Mac: ThermoRawFileParser 2.0 (.NET) under Colima/Rosetta,
4 workers, 58 converted + 1 existing, 0 failed. Outputs are under
`02_Demo_test/IsoMetAtlas-demo/` (Synology-synced).

Conversion fidelity was checked against the 6 original mzML files still cached
locally (`soybean-C12-leaf-1/-3`, `-stem-1/-3`, `soybean-C13-leaf-3`,
`-root-1`): spectrum count, index, id, MS level and peak count match exactly for
all six; only a handful of RT values differ in the last digits. The other 12
originals were cloud-only, so the cross-version check is limited to those six.

All 18 samples per polarity were used with the existing consensus/assignment
tables. `pairs_with_ms2`: **neg 784**, **pos 657** (of 5,114/5,173 clean pairs).

| Mode | supported | supported_ambiguous | hypothesis_ambiguous | supported variants | weak | rejected |
|---|---:|---:|---:|---:|---:|---:|
| neg precursor | 32 | 52 | 8 | 92 (11.7%) | 158 | 534 |
| neg fragment 0.50 | 222 | 340 | 82 | 644 (82.1%) | 54 | 86 |
| neg fragment 0.70 | 200 | 305 | 72 | 577 (73.6%) | 90 | 117 |
| neg fragment 0.80 | 175 | 238 | 49 | 462 (58.9%) | 188 | 134 |
| neg fragment 0.85 | 159 | 164 | 41 | 364 (46.4%) | 278 | 142 |
| pos precursor | 26 | 23 | 12 | 61 (9.3%) | 108 | 488 |
| pos fragment 0.50 | 241 | 318 | 65 | 624 (95.0%) | 22 | 11 |
| pos fragment 0.70 | 235 | 291 | 43 | 569 (86.6%) | 65 | 23 |
| pos fragment 0.80 | 239 | 171 | 23 | 433 (65.9%) | 193 | 31 |
| pos fragment 0.85 | 235 | 60 | 19 | 314 (47.8%) | 308 | 35 |

Precursor mode broadly reproduces the historical `neg-006`/`pos-006` runs
(neg 92 vs 88 supported variants; pos 61 vs 52 old-style supported variants);
the new conversion exposes 32/4 more pairs with MS2, which explains the small
shift.

Decoy control: every light feature was paired to a randomly chosen heavy
feature from another candidate row (seed `20261204`), then the mirror ran on all
18 samples. This is an unrelated-heavy null, not a same-m/z isomer null.

| Mode | neg decoy pairs with MS2 | neg supported variants | pos decoy pairs with MS2 | pos supported variants |
|---|---:|---:|---:|---:|
| precursor | 437 | 0 | 305 | 0 |
| fragment 0.50 | 437 | 7 (1.6%) | 305 | 36 (11.8%) |
| fragment 0.70 | 437 | 1 (0.23%) | 305 | 6 (2.0%) |
| fragment 0.80 | 437 | 0 | 305 | 1 (0.33%) |
| fragment 0.85 | 437 | 0 | 305 | 0 |

Fragment mode is much more permissive than precursor mode, especially in
positive mode at 0.50. **For review, start at `--min-cosine 0.85`**: it gives
zero decoy support in both polarities while retaining 46–48% of compared clean
pairs. 0.80 is acceptable for negative mode but has one positive decoy; 0.70
still has six positive decoys. Do not use 0.50 as a precision claim.

Caveats:

- The 5,114/5,173-pair inputs are already the MS1 `clean` subset; a high
  support rate reflects that enrichment and does not mean all pairs are true.
- The decoy heavy is unrelated, so its fragments differ for reasons beyond
  labeling; the same-m/z different-compound false-positive rate is still
  untested and is expected to be higher.
- The mzML conversion is new; fidelity was verified on 6/18 samples only.
- These are candidate-evidence counts, not identity, FDR or library validation.

## Limits

- The greedy per-fragment assignment is not a global optimum and may assign a
  strong light fragment to a noise peak when several heavy peaks are within
  tolerance.
- A fragment's chosen label count is not checked against its elemental
  composition; isotope peaks inside a dense heavy spectrum can satisfy a wrong
  `k`.
- Heavier labeling increases the number of hypotheses, so the `k` histogram
  and labeled-fragment count must be reviewed, not just the cosine.
- Light and heavy spectra come from different injections; DDA selection and
  matrix effects are uncontrolled.
- No identity, FDR, or library-admission claim.

## Next

1. Use `--min-cosine 0.85` for review; tune it and `--min-labeled-fragments`
   on a held-out subset before using the mode as a primary filter.
2. Inspect newly supported rows: label-shift histograms, unshifted cosine and
   delta. Reject support explained by an unshifted match or an implausible
   label pattern.
3. Build a same-m/z, different-RT decoy set to estimate the false-positive
   rate for isomers and co-eluting compounds; the current decoy is unrelated
   random mass and gives a lower bound on the false-positive rate.
4. Compare the new supported variants against MS-DIAL stable-isotope
   carbon-number results and a manual review set before library export.
