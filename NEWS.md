# News / Changelog

Notable changes are recorded here using a Keep a Changelog style and SemVer.

## [Unreleased]

### Added

- Native OpenMS execution mode (`--openms-root`) for packaged builds, plus a
  macOS osx-arm64 OpenMS bundle builder under `packaging/macos/`. Packaged apps
  run OpenMS directly and do not require Docker.
- `imat-engine isotope` prototype: isotope-chain recognition and C12/C13
  light/heavy candidate pairing from OpenMS consensus tables, with evidence
  classes and audit CSV/JSON outputs.
- `imat-engine ms2-mirror` validation: matches candidate pairs to MS2 scans and
  scores shifted fragment mirror agreement, with supported/ambiguous/weak/
  rejected/no-MS2 outputs.

### Fixed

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
