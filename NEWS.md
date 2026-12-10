# News / Changelog

Notable changes are recorded here using a Keep a Changelog style and SemVer.

## [Unreleased]

### Added

- Native OpenMS execution mode (`--openms-root`) for packaged builds, plus a
  macOS osx-arm64 OpenMS bundle builder under `packaging/macos/`. Packaged apps
  run OpenMS directly and do not require Docker.
- `imat-engine isotope` prototype: isotope-chain recognition and C12/C13
  light/heavy candidate pairing from OpenMS consensus tables, with evidence
  classes, monoisotopic chain-start tables and audit CSV/JSON outputs.
- `imat-engine ms2-mirror` prototype: joins pair candidates to scan-level MS2
  assignments, compares shifted light/heavy fragments and reports supported,
  ambiguous, weak, rejected and no-MS2 pairs; pair evidence class/status/flags
  are preserved, and supported/ambiguous subsets are written for review.
- `imat-engine ms2-spectrum`: print one MS2 scan as tab-separated m/z and
  intensity for report figures and manual inspection.
- `imat-engine ms2-mirror --fragment-shifts`: opt-in per-fragment ¹³C
  label-count search (1..=n_13c) instead of forcing the precursor shift on
  every fragment, with a `--min-labeled-fragments` gate. Output rows record
  `ms2_best_shift_mode`, `ms2_best_labeled_fragments` and
  `ms2_best_label_shifts`. The default remains the precursor-shift mirror.
- `imat-engine feature-network` prototype: natural-isotope, adduct,
  in-source-fragment and recurrent-ion relationships from OpenMS consensus
  tables, with all-pair-compatible adduct components, de-duplication groups and
  audit CSVs/JSON.
- Go API job kind `feature_network`; its CSV/JSON artifacts are available
  through the existing generic evidence-table endpoints.
- Go API/table endpoints and Vue evidence table browser for job CSV/TSV outputs,
  with paging and exact-value column filters.
- `scripts/filter_consensus.py`: opt-in blank/QC/intensity filter layer for
  OpenMS consensus tables with per-feature audit CSV and JSON provenance;
  includes C12/C13/labeled-group presence, blank fraction, blank ratio and
  dataset-relative intensity thresholds. First filter/network comparison in
  `docs/feature-network-filtered-20261206.md`.
- `scripts/diagnose_legacy_feature_network.py`: matches legacy Mock network
  nodes/edges to current consensus features and classifies where each relation
  stops (unmatched, filtered, no edge, candidate, strong non-core, in
  component). Diagnosis in `docs/feature-network-legacy-diagnosis-20261206.md`.

### Fixed

- MS2 mirror: a completed comparison with zero shifted cosine is now `rejected`,
  not `no_ms2`; summary separates missing assignment/mzML/read failures; the
  best passing comparison is not hidden by a higher-cosine comparison that
  fails the matched-fraction threshold.
- Isotope pairing: RT zero tolerance no longer produces NaN; geometric isotope
  chains are not automatically natural-isotope relationships; unresolved
  children remain in the monoisotopic table; ties are detected before output
  truncation; signed charge uses `|z|`.
- MS2 mirror ambiguity now distinguishes multiple heavy features from multiple
  charge/label hypotheses of one heavy; `pair_charge_used` is carried into rows.
- Report helper reads the correct polarity for the positive negative-control
  and uses the same shifted-peak tolerance as Rust.
- MS2 mirror evaluates each fragment charge independently, so a passing charge
  hypothesis is not hidden by a higher-cosine charge that fails matched
  fraction.
- Isotope pairing now treats unresolved geometrically chained children as light
  candidates with explicit provenance, while continuing to exclude coobserved
  natural-isotope children; unresolved relationships are never upgraded to
  `clean`.
- Rust batch rejects feature-template/path traversal, symlink escapes and
  duplicate output mappings; OpenMS job output paths get the same validation.
- Zero RT tolerance now means exact RT matching instead of producing NaN scores;
  invalid/non-finite tolerances are rejected consistently.
- featureXML parsing accepts only top-level features, not subordinate features.
- `ms2_assigned` now counts only scans with exactly one best owner; ambiguous
  ties are not included.
- Empty assignment CSVs always carry the full 26-column header.
- The reference comparison harness distinguishes assigned scans from
  ambiguous/shared-no-owner/no-feature rows and normalizes scan/sample keys.
- The Vue dashboard discards stale A responses after selecting B and keeps
  job details, logs and artifacts tied to the same selection.
- Go job store/manager return deep snapshots instead of sharing mutable
  request maps, slices and pointers.
- Native OpenMS lookup uses `FeatureFinderMetabo.exe` on Windows and no longer
  requires a Unix execute bit there.
- Component build scripts now place Cargo targets, Go binaries, web
  `node_modules` and built assets in an OS-specific build root outside the
  Synology-synced checkout; API defaults follow the same root. This prevents
  Windows and macOS build caches from overwriting each other.

### Planned

- Develop light/heavy isotope feature evidence, curation and export for isotope-labeling-assisted metabolite library construction.

## [0.1.0] - 2026-12-01

Initial source-only **development prerelease**, with unresolved review findings.

### Added

- OpenMS preprocessing pilots, method presets and historical C18 processing reports.
- Rust per-sample scan-level MS1–MS2 association, manifest batches and CSV/Parquet exports.
- Go job API, JSON metadata store, external process runners, logs, artifacts and cancellation.
- Vue job dashboard and scan-level Python comparison tools.
- Bilingual repository homepages, build instructions, developer handoff, version policy and source CI.
- IsoMetAtlas branding focused on isotope labeling evidence for metabolite library construction.

### Known issues

- Review findings cover path containment, zero-tolerance scores, featureXML hierarchy, ambiguous assignment totals, empty CSV schema, reference-table semantics/key normalization, dashboard request ordering and mutable job snapshots.
- Repairs are specified in `claude-fix-prompt-20261201.md`; no completed repair report is included in this baseline.
- Light/heavy isotope pairing and curated library export are not implemented.
- No packaged binaries, Docker verification, full-dataset rerun or real external reference comparison is included in this release.

[Unreleased]: https://github.com/XiaoWang-SXAU-Lab/IsoMetAtlas/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/XiaoWang-SXAU-Lab/IsoMetAtlas/releases/tag/v0.1.0
