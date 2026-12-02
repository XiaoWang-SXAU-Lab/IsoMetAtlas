# Claude fix report — independent review findings

Date: 2026-12-01
Scope: `engine/`, `backend/`, `web/`, `scripts/compare_*.py`, related docs.

Review source: the snapshot contains `docs/codex-review-prompt-20261201.md`,
`claude-fix-prompt-20261201.md`, `HANDOFF.md` and the review probes under
`review-probes/`. A separate standalone Codex review report file was not present
in this synced snapshot, so each finding below was re-verified against the code
and the probes before changing anything.

Overall: all 10 findings are **FIXED** in the working tree with local tests and
CLI-level reproductions. This is not a release PASS: Windows/GNU Rust, the
59-sample dataset and a real external reference comparison were not run here.
Docker, the native OpenMS mode (with Docker stopped) and the Vue production
build were verified on macOS after the environment setup.

The snapshot has no `.git` directory, so a `codex/` branch and a source diff
could not be produced; changes are working-tree only and nothing was committed.

## 1. Rust template/manifest path escape and output conflicts — FIXED

Files: `engine/src/batch.rs:300` (component validation), `:344` (relative
template validation), `:398` (`preflight_samples`), `:476` (tolerance check),
`:623` (`process_sample`).

- `polarity`/`normalized_id` must be single safe components; `sample_id`,
  `role` and `group` are validated after sanitization.
- `features_template` and the expanded path reject absolute, drive-qualified,
  UNC, backslash and `..` forms.
- `features_root` is canonicalized; each existing feature file is canonicalized
  and checked with `starts_with` before the parallel workers start, and checked
  again immediately before reading.
- Output roots are canonicalized; two samples mapping to the same
  `(polarity, normalized_id)` output are rejected case-insensitively, before
  any output is created.
- Tests: `rejects_unsafe_manifest_path_fields` (`:831`),
  `rejects_unsafe_templates_and_accepts_default` (`:860`),
  `preflight_rejects_duplicate_output_paths` (`:885`),
  `preflight_rejects_symlink_escape` (`:903`).
- CLI reproduction: a manifest with `normalized_id="../escape"` exits 1 with
  `normalized_id must be a single safe path component`; a template
  `../{normalized_id}.featureXML` exits 1 with `must not contain '..'`.

Residual: Windows junctions/UNC device paths and reserved names/trailing dots
were not exercised on Windows; separators, drives and UNC prefixes are rejected
lexically and symlinks are covered on Unix.

## 2. Go OpenMS final output path containment — FIXED

Files: `backend/internal/jobs/paths.go:14` (`validateRelComponent`), `:31`
(`cleanRelPath`), `:73` (`resolveWithin`); `backend/internal/jobs/openms.go:120`
(`output_rel`), `:141`/`:144` (manifest components), `:166`/`:170` (`mzml_rel`),
`:173`/`:174` (output path resolution), `:184` (duplicate output).

- Manifest `polarity`/`normalized_id` are single components.
- `output_rel` and `mzml_rel` are cleaned as slash paths; absolute, drive, UNC,
  `..`, `:` and NUL forms are rejected; `mzml_rel=".."` is now rejected.
- `work_root` is resolved with `EvalSymlinks`; each existing path component is
  checked and symlinks escaping the root are rejected.
- Final host output is checked against the resolved output root, and duplicate
  output mappings (case-insensitive) are rejected.
- Tests: `TestBuildFeatureFinderRejectsEscape` and
  `TestBuildFeatureFinderRejectsManifestFieldEscape`
  (`backend/internal/jobs/commands_test.go:98`), `paths_test.go`.
- `go test ./...`, `go vet ./...`, `go test -race ./...` exit 0.

Residual: Windows junction behavior was not run; the `mzml_rel` symlink check
is best-effort for paths that do not exist yet, but OpenMS input files should
exist. One Docker job and one native OpenMS job were executed end-to-end on
macOS.

## 3. Zero RT tolerance and non-finite values — FIXED

Files: `engine/src/associate.rs:12` (`validate_tolerances`), `:170` (RT term),
`:175`; `engine/src/main.rs:114`/`:166`; `engine/src/batch.rs:476`.

- `rt_tol_seconds == 0` is explicit exact-match semantics (the RT filter already
  rejects any non-zero error), and the RT score term is 0 instead of `0/0`.
- `mz_tol_ppm` must be finite and > 0; `rt_tol_seconds` must be finite and >= 0.
  Single-sample and batch entry points share the same validation.
- Tests: `zero_rt_tolerance_tie_is_finite_and_ambiguous` (`:427`),
  `zero_rt_tolerance_requires_exact_rt`, `invalid_tolerances_are_rejected`
  (`:483`), `only_best_does_not_change_scan_counts` (`:464`).
- Synthetic end-to-end run with two identical features, one MS2 scan and
  `--rt-tol-seconds 0`: exit 0; `ms2_assigned=0`, `ambiguous=1`, both rows
  `best_owner=false`, `assignment_score=0.0` (finite).
- CLI: `--rt-tol-seconds NaN` exits 1; `--mz-tol-ppm 0` exits 1.

Compatibility: `mz_tol_ppm=0` is now rejected by the single-sample CLI too
(batch already rejected it); it previously produced meaningless/NaN scores.

## 4. featureXML subordinate features — FIXED

File: `engine/src/features.rs:29` (`parse_featurexml`), `:37`/`:51`.

Only direct `<feature>` children of `<featureMap>/<featureList>` (or a bare
`<featureList>` root) are parsed. `subordinate` features are ignored.

- Test: `ignores_subordinate_features` (`:120`).
- Synthetic XML with parent + subordinate child produced `feature_count=2`
  (the two top-level features), not 3.

## 5. Reference harness assignment semantics — FIXED

File: `scripts/compare_ms2_reference.py:378` (`classify_ref`), `:657` (main
loop), `:282` (`load_ours`).

- `assignment_quality=unique|shared_best_owner` marks an owner;
  `ambiguous`, `shared_non_owner`, `no_feature`, `no_precursor` do not.
- Without quality metadata, `is_best` is used when present.
- With neither, one distinct `feature_id` is a candidate owner; multiple
  distinct features are `ref_unresolved_multi_candidate` and are not assigned
  (never collapsed arbitrarily).
- `ref_multi_feature_ms2` counts distinct feature IDs, not duplicate rows;
  duplicate candidate rows are reported separately.
- Empty feature values with an owner quality, unknown qualities, multiple owner
  features and conflicting best rows fail with a clear message.
- Tests: `scripts/tests/test_compare_reference.py` (19 tests), including
  `test_no_feature_is_not_assigned` (`:144`),
  `test_ambiguous_and_shared_non_owner_are_not_assigned`,
  `test_multiple_candidates_without_quality_are_unresolved` (`:211`),
  duplicate rows, `is_best`, missing geometry, only-`no_feature`, empty input,
  `--details` and explicit missing columns.
- Re-running the original `review-probes/` cases now gives `ref_assigned=0` for
  `no_feature.csv`, `ambiguous.csv` and `shared_non_owner.csv` (previously 1).

Semantic change: `ref_multi_feature_rate` now uses `ref_scans_present` as the
denominator (explicitly documented), and the harness adds
`ref_scans_present`/`ref_*` status counts, `ref_candidate_rows` and
`ref_duplicate_candidate_rows`.

## 6. Reference scan key normalization — FIXED

File: `scripts/compare_ms2_reference.py:143` (`normalize_key`), `:233`
(`resolve_columns`); `scripts/compare_assignment_runs.py:42`/`:67`.

- `--ref-scan-col scan` works when the table has only `sample_id` and `scan`
  (no `ms2_id`), as in the review reproduction.
- Bare indices, `scan=N`, full keys and leading zeros normalize to
  `<sample>|scan=<int>`.
- Full-key sample/scan values must agree with the sample/scan columns and
  `--sample-prefix`; conflicts abort with row context instead of silently
  matching. Empty keys are validated.
- `compare_assignment_runs.py` rejects empty `ms2_id` and mismatched
  sample/key rows, preventing different records from merging under `""`.
- Tests: `test_scan_column_works_without_ms2_id` (`:327`),
  `test_full_key_gets_sample_prefix`, `test_conflicting_sample_fails`,
  `test_conflicting_scan_fails`, `test_empty_ms2_id_is_rejected`.

## 7. Vue stale-response ordering — FIXED

Files: `web/src/refreshGate.js`; `web/src/App.vue:78` (`refresh`), `:127`
(`createJob`), `:151` (`selectJob`), `:158` (`cancelJob`), `:181`
(`onUnmounted`).

- A monotonic gate invalidates older refreshes; every commit checks both the
  request token and the captured job id.
- Job detail, log and artifacts all use the same captured id; switching jobs
  clears the previous detail immediately.
- A create response only steals the selection if the user has not selected
  another job meanwhile.
- Cancel captures the id the user is looking at; polling and manual refreshes
  cannot interleave stale state; unmount invalidates pending requests and
  clears the timer.
- Tests: `web/test/refresh-gate.test.mjs` (3 tests), including the controlled
  A/B out-of-order scenario.
- `npm test` exit 0 (3 pass).

Verified on macOS: after `npm ci`, `npm test` passes 3 tests and `npm run build`
exits 0 (Vite 6.4.6, 13 modules, `web/dist` generated). The previously synced
`node_modules` came from Windows and lacked the native Rollup package; `npm ci`
installed the macOS-native dependency set.

## 8. Rust `ms2_assigned` summary — FIXED

File: `engine/src/associate.rs:205`–`:221`.

`ms2_assigned` now increments only when `tie_count == 1`, i.e. exactly one
`best_owner`; `unique + shared_best_owner == ms2_assigned`, and ambiguous scans
are counted only in `ambiguous`. `only_best` does not change the scan-level
counts.

- Test: `summary_counts_partition_ms2_scans` (`:502`) asserts
  `ms2_count == assigned + ambiguous + no_feature + no_precursor` and
  `assigned == unique + shared_best_owner`.
- Synthetic ambiguous run: `ms2_assigned=0`, `ambiguous=1`.
- Docs updated: `docs/data-contracts.md`, `docs/m2-engine-20261201.md`,
  `docs/m2-batch-20261201.md`.

The historical 59-sample tables had `ambiguous=0`, so their
`ms2_assigned` numbers are logically unchanged; they were **not** rerun.

## 9. Empty assignment CSV schema — FIXED

File: `engine/src/export.rs:15` (`ASSIGNMENT_HEADERS`), `:53`
(`write_rows_csv`).

The header is written explicitly with `has_headers(false)`, so an empty table
still has the 26-column schema and a non-empty table has exactly one header.

- Tests: `empty_csv_has_header_and_reads_back` (`:274`),
  `nonempty_csv_has_one_header_and_reads_back`, `nullable_values_are_blank_in_csv`,
  `csv_and_parquet_schema_names_match` (`:327`), `parquet_roundtrip`.
- Synthetic run with an MS1-only mzML: exit 0, CSV has 1 line (the 26-column
  header), summary counts all zero.

## 10. Go job snapshot independence — FIXED

Files: `backend/internal/jobs/clone.go:8`/`:24`, `store.go:48`/`:59`/`:69`,
`manager.go:54`/`:75`/`:86`.

- Confirmed shared mutable state in the previous code: `Manager.Create` returned
  the same `*Job` used by the execution goroutine, and `Store.Get/List/Save`
  shallow-copied `Request`, `Command`, `Artifacts`, `Notes` and `ExitCode`.
- `cloneJob`/`cloneRequest` deep-copy JSON container types, string slices and
  the exit-code pointer. Store Save/Get/List and Manager Create/Get/List now use
  them; Create snapshots before starting the goroutine.
- Tests: `TestStoreReturnsIndependentSnapshots`
  (`backend/internal/jobs/store_test.go:32`),
  `TestManagerCreateCopiesRequestAndReturnsSnapshot`
  (`manager_test.go:10`).
- `go test -race ./...` exit 0. Note: an initial version cloned after `go
  m.execute(...)` and `-race` correctly flagged a read/write race; the final
  version snapshots before starting the goroutine. The HTTP handlers only read
  snapshots, so the previously proven defect was shared mutable data; a
  caller-triggered runtime race was possible but not observed through the
  current UI/API calls.

## Verification commands and results

| cwd | command | exit | summary |
|---|---|---:|---|
| `engine/` | `cargo test --locked` (with rustup PATH; dead git proxy unset) | 0 | 23 tests pass |
| `engine/` | `cargo build --locked` | 0 | CLI binary built |
| `engine/` | `cargo clippy --locked --all-targets` | 0 | no warnings |
| `backend/` | `go test ./...` | 0 | api + jobs pass |
| `backend/` | `go vet ./...` | 0 | clean |
| `backend/` | `go test -race ./...` | 0 | api + jobs pass |
| repository root | `python3 -m py_compile scripts/compare_assignment_runs.py scripts/compare_ms2_reference.py scripts/tests/test_compare_reference.py` | 0 | clean |
| repository root | `python3 -m unittest discover -s scripts/tests -p 'test_*.py'` | 0 | 19 tests pass |
| `web/` | `npm ci` | 0 | macOS-native dependencies installed |
| `web/` | `npm test` | 0 | 3 tests pass |
| `web/` | `npm run build` | 0 | Vite 6.4.6 production bundle, 13 modules |
| repository root | `node` + `@vue/compiler-sfc` compile of `App.vue` | 0 | `SFC_OK` |
| `engine/` + repository root | CLI path/tolerance reproductions and synthetic mzML runs | 0/1 as expected | see items 1, 3, 4, 8, 9 |
| `engine/` | `cargo build --release --locked` | 0 | release CLI built |
| host | `docker pull --platform linux/amd64 quay.io/biocontainers/openms:3.6.0--hc52dbad_0` | 0 | OpenMS image pulled |
| host | `docker run --rm --platform linux/amd64 ... FeatureFinderMetabo --help` | 0 | amd64 container runs |
| API | one-sample `associate_batch` job | 0 | 26,130 features / 3,097 assigned / 4,675 `no_feature` |
| API + Docker | one-sample `openms_featurefinder` job (`neg:QC_01`) | 0 | FeatureFinderMetabo succeeded in 11.1 s |
| API (Docker stopped) | one-sample native `openms_featurefinder` job (`neg:QC_01`) | 0 | native bundle succeeded in 3.0 s, `"mode": "native"` |
| API | associate job on the native featureXML | 0 | 26,130 features / 3,097 assigned / 4,675 `no_feature` |
| `engine/` | associate on the Mac-generated featureXML | 0 | identical counts to the baseline |

Environment note: Rust 1.99.1 is provided by Homebrew `rustup`; its keg-only
`bin` directory is added to `PATH` through `~/.zshenv`. Go 1.26.2, Python 3.14.4,
Node 25.9.0 and Docker Desktop 4.40 (server 28.0.4) were used. The git global
config points at a dead `127.0.0.1:7897` proxy; cargo fetch worked with proxy
variables unset.

## Not run / residual risks

- No 59-sample rerun, no real external reference comparison, no full OpenMS
  preprocessing. Docker was exercised for one sample under amd64 emulation, not
  at scale.
- Rust was tested on macOS aarch64, not on Windows GNU; Windows junctions,
  device names and trailing-space/dot filename normalization are not fully
  exercised.
- Go path/symlink tests ran on macOS; Windows junction semantics were not
  exercised. The `docker` command was exercised through the OpenMS job.
- Apple Silicon runs the amd64 OpenMS image through emulation, so its runtime is
  not a native performance measurement.
- The reference harness semantics were validated with synthetic CSVs, not a
  real external tool export.
- Historical scientific numbers were not regenerated. The `ms2_assigned`
  semantics change is documented; with `ambiguous=0` in the stored runs the
  numbers are expected to be unchanged, but this was not rerun.
- No `.git` means no branch, no commit and no automated source diff.

## Changed files

- Rust: `engine/src/associate.rs`, `batch.rs`, `export.rs`, `features.rs`,
  `main.rs`; `mzml.rs` only received `cargo fmt` formatting.
- Go: `backend/internal/jobs/openms.go`, new `paths.go` and `clone.go`,
  `manager.go`, `store.go`, `runner.go`, `backend/cmd/isometatlas-api/main.go`;
  tests `commands_test.go`, `store_test.go`, new `paths_test.go`,
  `manager_test.go` and `runner_test.go`.
- Packaging: new `packaging/macos/build_openms_bundle.sh`,
  `packaging/macos/README.md`, `.gitignore`.
- Vue: `web/src/App.vue`, new `web/src/refreshGate.js`, new
  `web/test/refresh-gate.test.mjs`, `web/package.json`.
- Python: `scripts/compare_ms2_reference.py`, `compare_assignment_runs.py`,
  `scripts/README.md`, new `scripts/tests/test_compare_reference.py`.
- Docs: `docs/data-contracts.md`, `docs/m2-engine-20261201.md`,
  `docs/m2-batch-20261201.md`, `docs/m2-comparison-protocol.md`,
  `docs/m3-api-20261201.md`, `BUILDING.md`, `README.md`, `README.zh-CN.md`,
  component READMEs, `NEWS.md`, this report.
