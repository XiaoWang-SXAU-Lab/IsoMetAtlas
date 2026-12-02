# Claude fix report — second independent review (A–I)

Date: 2026-12-01
Scope: isotope recognition/pairing, MS2 mirror, report helper, related contracts.
Review source: `claude-fix-prompt-20261201-round2.md` and
`docs/codex-review-prompt-20261201-round2.md`.

No Docker, 59-sample dataset, MS-DIAL/MS-FINDER or large `work/` artifact was
read or executed. Tests use synthetic tables, temporary directories and mocks.
No Git commit or push was made.

## A. Zero-cosine comparisons were mislabeled as `no_ms2` — VERIFIED FIXED

Files: `engine/src/ms2_mirror.rs:814` (`compare_pair`), `:512`
(`classify_supported`), `:225` (`MirrorSummary` diagnostics).

- `compare_pair` now tracks whether a valid light/heavy scan pair was actually
  compared independently of the best score.
- The first comparison sets `best_cosine=Some(0.0)` even when every shifted
  cosine is zero; status becomes `rejected`, with light/heavy sample, scan and
  peak counts preserved.
- `no_ms2` now means no valid comparison (missing assignment, missing scan,
  missing/unreadable mzML).
- The best **passing** comparison (shifted cosine and matched fraction both
  pass) is tracked separately from the highest-cosine comparison. A high-cosine
  comparison that fails matched fraction cannot hide a lower-cosine passing
  comparison.
- `sample_pairs` counts sample pairs with at least one actual scan comparison;
  `support_sample_pairs` counts sample pairs with a passing comparison;
  `pairs_with_ms2` is derived from actual comparisons.
- Summary adds `samples_without_assignments`, `scans_requested`, `scans_found`,
  `ms2_files_missing`, `spectra_read_failures`.

Tests:

- `zero_shifted_cosine_is_rejected_not_no_ms2` (`:1043`)
- `missing_side_is_no_ms2`
- `passing_comparison_beats_higher_cosine_below_fraction` (`:1083`)

Before: all-zero spectra produced `no_ms2` and no best fields. After: `rejected`,
`ms2_best_cosine=0.0`, scans/sample/peak fields retained.

## B. Report positive control used negative spectra — VERIFIED FIXED (figures not regenerated)

File: `scripts/isotope_report_figures.py:82` (`spectrum`), `:287`
(`rejected_natural_pos`), `:54` (`MZML_ROOT`); `scripts/isotope_report_lib.py:16`
(`SPEC_POLARITY`).

- The rejected positive example now takes its polarity from the same `SPECS`
  configuration used for row selection, peak loading and title.
- The mzML root is separate from the mirror result root:
  `ISOMETATLAS_MZML_ROOT`, defaulting to `<mirror-root>/mzml`.
- A missing mzML path is reported with the actual path instead of being silently
  replaced by another tree.
- Test: `test_rejected_example_uses_positive_polarity` in
  `scripts/tests/test_isotope_report.py`.

Limitation: the old `rejected_natural_pos.png` was generated with the defect.
It remains historical and was **not** regenerated because this environment has
no matplotlib and the review does not authorize a new experimental figure run.
The report now marks its numbers/figures as historical/pending regeneration.

## C. Zero RT tolerance NaN — VERIFIED FIXED

Files: `engine/src/isotope.rs:234` (`rt_score`), `:1015`
(`validate_options`); `engine/src/main.rs` (`run_isotope`).

- RT score uses `0.0` when tolerance is exactly zero; the caller already rejects
  non-zero RT error in exact-match mode.
- Both isotope and pairing scores are finite for exact RT.
- `isotope::run` validates options at the module boundary (finite positive m/z
  tolerance, finite non-negative RT, positive shifts/candidate cap, fraction
  ranges, positive enrichment). CLI validation remains.
- Tests: `zero_rt_tolerance_keeps_scores_finite_and_exact`,
  `invalid_options_are_rejected_at_run_boundary`.

## D. Geometric isotope ladder was automatically treated as natural isotope — VERIFIED FIXED (semantics)

File: `engine/src/isotope.rs:373` (`cooccurrence_count`), `:401`
(`relationship_evidence`), `:906` (`write_monoisotopic`), pairing natural flag.

- Every child annotation now records `cooccurrence_samples` and
  `relationship_evidence`: `coobserved`, `cross_group_only`,
  `no_cooccurrence`, `no_signal`, or `chain_start`.
- `natural_isotope_like` requires `coobserved` evidence for a chain/parent
  relationship; a cross-group-only ladder is `relationship_unresolved` instead.
- `clean` requires no unresolved relationship.
- `monoisotopic-features.csv` now has `monoisotopic_status` and
  `relationship_evidence`; unresolved children are retained, and the summary
  reports `unresolved_children_retained`.
- Tests: `geometric_chain_is_not_automatically_natural_isotope`,
  `coobserved_child_is_natural_and_removed_from_monoisotopic`.

Schema/default change: monoisotopic row count and columns changed. Historical
93,810/107,123 counts and the 15 ppm/3 s neighbor table were **not** rerun and
are marked historical/pending in the report.

## E. Same heavy with multiple n/charge hypotheses counted as multiple heavies — VERIFIED FIXED

Files: `engine/src/ms2_mirror.rs:512` (`classify_supported`), `:200`
(`PairMirrorResult`/rows), `:100` (`PairInput::charge_used`).

- Ambiguity is grouped by distinct `heavy_feature_index`.
- One heavy with several supported n/charge hypotheses becomes
  `supported_hypothesis_ambiguous`, not `supported_ambiguous` and not multiple
  heavies.
- `pair_charge_used` is carried into the mirror CSV.
- Summary adds `supported_hypothesis_ambiguous`,
  `lights_with_multiple_heavy`, `lights_with_same_heavy_hypotheses`; the
  historical `lights_with_multiple_supported` now aliases multiple heavy.
- The pair candidate table keeps all `(heavy,n,charge)` hypotheses.
- Tests: `same_heavy_multiple_hypotheses_are_not_multiple_heavies`,
  `different_heavies_are_supported_ambiguous`,
  `same_heavy_keeps_multiple_n_charge_hypotheses`.

## F. Truncation could erase tie — VERIFIED FIXED

File: `engine/src/isotope.rs` candidate ranking in `pair_light_heavy`.

- Sorting uses score plus deterministic secondary keys
  (`heavy_feature_index`, `n_13c`, `charge_used`).
- Tie/ambiguity is computed on the complete candidate list before
  `max_candidates_per_light` truncation.
- A single emitted row still carries `status=ambiguous` when tied.
- Test: `truncation_does_not_change_tie_ambiguity` runs with cap 1 and 10 and
  asserts the same ambiguity.

## G. Signed charge / |z| contract — VERIFIED FIXED

File: `engine/src/isotope.rs:243` (`charge_magnitude`), `:252`
(`charge_candidates`), `:260` (`charge_compatible`).

- Known signed charges use their magnitude (`-1` and `+1` are compatible).
- Unknown charge `0` searches magnitudes 1–3.
- `i32::MIN` is treated as invalid rather than panicking; no candidates.
- Tests: `signed_charge_uses_magnitude`.

## H. Windows/Unix/relative path mapping — VERIFIED FIXED

File: `engine/src/ms2_mirror.rs:604` (`normalize_slashes`), `:608`
(`polarity_component`), `:626` (`assignment_path`), `:755` (`mzml_path`).

- Paths are normalized to `/` before component/stem/polarity logic; host Path
  no longer interprets the other platform's separators.
- Polarity is found as a `neg`/`pos` path component.
- `/work/...`, `work/...`, `mzml/...`, `neg/...` and host-native absolute
  paths are handled; `neg/...` also falls back to `<work-root>/mzml/neg/...`.
- Missing paths remain `None` and feed the summary diagnostics.
- Tests: `path_components_are_cross_platform`,
  `mzml_path_accepts_work_prefix_and_relative_forms` (includes a Windows
  absolute path on Windows).

Residual: Windows junction/trailing-dot/device-name semantics were not
exercised on a real external path; tests use repository-external temp files only.

## I. Report matching window differed from Rust — VERIFIED FIXED (tests only)

Files: `scripts/isotope_report_lib.py:24` (`match_peaks`);
`scripts/isotope_report_figures.py:24` imports the shared helper.

- Python tolerance now uses `(light_mz + shift) * ppm * 1e-6`, matching Rust
  `cosine`.
- One-to-one matching and highest-intensity selection remain aligned.
- Top-70 display vs top-100 scoring remains documented; display matched counts
  are not presented as scoring values.
- Tests: `test_shifted_tolerance_uses_target_mass` with the boundary
  light=100, shift=20, heavy=120.0022, 20 ppm; `test_matching_is_one_to_one`.

## Verification commands (Windows, external build root)

| cwd | command | exit | result |
|---|---|---|---:|
| `engine/` | `powershell -File ./build.ps1` | 0 | 43 Rust tests pass; release build |
| `backend/` | `go test ./...` | 0 | pass |
| `backend/` | `go vet ./...` | 0 | clean |
| `backend/` | `CGO_ENABLED=1 go test -race ./...` | 0 | pass |
| repo root | `python -m py_compile scripts/isotope_report_figures.py scripts/isotope_report_lib.py ...` | 0 | clean |
| repo root | `python -m unittest discover -s scripts/tests -p 'test_*.py'` | 0 | 23 tests pass |
| `web/` | `powershell -File ./build.ps1` | 0 | 3 gate tests + Vite build |

Not run / NOT VERIFIED:

- `cargo clippy --all-targets`: `cargo-clippy.exe` is not installed for the
  active GNU toolchain; no network install was attempted.
- Quarto render and report figure regeneration: Quarto and matplotlib are not
  installed in this environment; existing figures/numbers are historical.
- Full 59-sample rerun, Docker, native OpenMS bundle, and real external
  reference comparison were outside this review.

## Files changed

- `engine/src/isotope.rs`, `engine/src/ms2_mirror.rs`, `engine/src/main.rs`
- `backend/internal/jobs/rust_jobs.go`, `rust_jobs_test.go` (mirror artifacts)
- `scripts/isotope_report_figures.py`, new `scripts/isotope_report_lib.py`,
  `scripts/tests/test_isotope_report.py`
- `docs/data-contracts.md`, `docs/isotope-pairing-prototype-20261201.md`,
  `docs/isotope-ms2-mirror-report.qmd`, `engine/README.md`, `NEWS.md`,
  `HANDOFF.md`, this report.

## Residual risks / pending regeneration

- Historical isotope/mirror counts, monoisotopic row counts and figures are
  from the pre-fix implementation; they are marked historical and were not
  recomputed.
- MS2 mirror still applies the precursor `n_13c` to every fragment; partial
  labeling fragments can be missed.
- No identity, FDR, library admission or accuracy claim is made.

## Follow-up review: two regressions — VERIFIED FIXED

The follow-up review (`claude-fix-followup-20261201-round2.md`) found two
remaining defects. Both are fixed and covered by formal tests.

### A2. Charge selection could hide a passing charge hypothesis

File: `engine/src/ms2_mirror.rs:858` (`compare_pair`, charge loop).

Before: the loop selected the highest-cosine charge, then checked the two
thresholds only on that charge. With the review fixture, charge 1 had
`cosine=0.6649, fraction=0.09` and charge 2 had
`cosine=0.6181, fraction=0.10`; the default thresholds (`0.5`, `0.1`) should
accept charge 2, but the old code selected charge 1 and returned `weak`.

After: every charge is evaluated independently. `best_overall` keeps the
highest-cosine diagnostic comparison, while `best_passing` keeps the best
comparison that passes both thresholds; scan/sample/peak/charge fields are
taken from the same selected evidence. A scan pair is marked as supporting if
any charge passes. The existing cross-scan best-passing and zero-cosine-rejected
behavior is preserved.

Test: `ms2_mirror::tests::charge_passing_hypothesis_must_not_be_hidden`
(`engine/src/ms2_mirror.rs`). Fixture: 100 light peaks (10 intense) and 100
heavy peaks (9 at +Δ, 10 at +Δ/2, 81 background). Assertion: `supported`,
`best_shift_charge=2`, `best_cosine>=0.5`, `best_matched_fraction>=0.1`,
`support_sample_pairs=1`.

Schema/consumer impact: no new columns; selected fields now come from the
passing charge rather than the highest-cosine charge. Historical mirror counts
must be regenerated before citing.

### D2. Unresolved isotope child was retained but excluded from pairing

File: `engine/src/isotope.rs` (`is_supported_natural_child`,
`pair_light_heavy`), pair construction.

Before: pairing skipped every `!is_chain_start` feature, including a child with
`relationship_evidence=cross_group_only` and clear C12 signal. The review
fixture (X 300 C13-only, L 301.003 C12-only, H 307.023 C13-only) produced
`light_candidates=0` and no L–H candidate.

After:

- Coobserved natural-isotope children are still excluded.
- Unresolved children are eligible light candidates. Their provenance is
  carried as `light_is_chain_start`, `light_relationship_evidence`,
  `light_cooccurrence_samples` and the `light_relationship_unresolved` flag.
- Such pairs are never `clean`; the summary reports
  `unresolved_light_candidates` separately from `light_candidates`.
- Mirror input/output carries the same light provenance fields.

Test: `isotope::tests::unresolved_light_still_needs_candidate_pairing`.
Fixture above; assertions: `relationship_evidence=cross_group_only`,
`unresolved_light_candidates=1`, `light_candidates=1`, L–H pair exists, carries
`light_relationship_unresolved`, and is not `clean`.

Schema impact: `light-heavy-pairs.csv` adds light provenance columns;
`light-heavy-pairs-with-ms2.csv` copies them; `PairSummary` adds
`unresolved_light_candidates`. Data contracts and engine/prototype docs updated.
Historical candidate/pair counts are historical and were not recomputed.

### Follow-up verification

| cwd | command | exit | result |
|---|---|---|---:|
| `engine/` | `powershell -File ./build.ps1` | 0 | 45 Rust tests pass; release build |
| `backend/` | `go test ./...`, `go vet ./...`, `go test -race ./...` | 0 | pass |
| repo root | Python py_compile + unittest | 0 | 23 tests pass |
| `web/` | `powershell -File ./build.ps1` | 0 | 3 gate tests + Vite build |

`cargo clippy` remains NOT VERIFIED (component not installed). No experimental
data, figures, Docker or external reference were run; historical numbers remain
historical.
