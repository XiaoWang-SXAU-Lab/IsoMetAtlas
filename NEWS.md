# News / Changelog

Notable changes are recorded here using a Keep a Changelog style and SemVer.

## [Unreleased]

### Planned

- Resolve the independent M2/M3/M4 review findings with regression coverage.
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
- No packaged binaries, Docker verification, full-dataset rerun or real CD/tidymass comparison is included in this release.

[Unreleased]: https://github.com/XiaoWang-SXAU-Lab/IsoMetAtlas/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/XiaoWang-SXAU-Lab/IsoMetAtlas/releases/tag/v0.1.0
