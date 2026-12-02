<p align="center"><img src="assets/branding/isometatlas-icon.png" width="180" alt="IsoMetAtlas icon"></p>
<h1 align="center">IsoMetAtlas</h1>
<p align="center"><strong>Isotope labeling evidence for metabolite library construction</strong></p>
<p align="center">OpenMS · Rust · Go · Vue 3</p>
<p align="center">
<a href="https://github.com/XiaoWang-SXAU-Lab/IsoMetAtlas/actions/workflows/ci.yml"><img src="https://github.com/XiaoWang-SXAU-Lab/IsoMetAtlas/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
<a href="https://github.com/XiaoWang-SXAU-Lab/IsoMetAtlas/releases"><img src="https://img.shields.io/badge/version-0.1.0-orange" alt="Version 0.1.0"></a>
<a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="Apache-2.0"></a>
</p>
<p align="center">English · <a href="README.zh-CN.md">简体中文</a> · <a href="NEWS.md">News</a> · <a href="BUILDING.md">Build</a> · <a href="HANDOFF.md">Developer handoff</a></p>

## Overview

IsoMetAtlas supports **metabolite library construction using isotope labeling**, including light/heavy (for example, ¹²C/¹³C) evidence. It connects isotope-derived feature relationships with per-sample MS1–MS2 evidence and preserves the provenance needed to curate an inspectable metabolite library.

The current snapshot provides the LC-MS processing and association engine: OpenMS feature detection and alignment, Rust scan-level MS1–MS2 association, Go job orchestration and a Vue dashboard.

## Download / install

[v0.1.0](https://github.com/XiaoWang-SXAU-Lab/IsoMetAtlas/releases/tag/v0.1.0) is the initial source release. Build from source using [BUILDING.md](BUILDING.md).

## Implemented capabilities

- OpenMS preprocessing: per-sample feature detection, RT alignment and consensus exports.
- Rust scan-level MS1–MS2 association from mzML precursor metadata and OpenMS featureXML.
- Single-sample and manifest-based batch commands; candidate ranks, charge checks, ambiguity labels, CSV/Parquet and summaries.
- Go job API: OpenMS/Rust process orchestration, JSON job metadata, logs, artifacts and cancellation.
- Vue dashboard: create, monitor and cancel jobs; inspect logs and artifact paths.
- Rust isotope-chain recognition, C12/C13 light/heavy candidate pairing and MS2 mirror validation from OpenMS consensus/assignment tables (prototype).
- Rust co-elution feature network: isotope/adduct/ISF/recurrent-ion edges, all-pair-compatible adduct components and de-duplication groups (prototype).
- Python comparison tools for scan-level coverage and feature geometry; parameter presets and an internal MCP tuning helper.

Historical internal reports cover a 59-sample C18 experiment.

## Architecture

```text
User-converted centroided DDA mzML
        │
        ├── OpenMS → per-sample featureXML
        │                    │
        └────────────────────┤
                             ▼
                 Rust MS1–MS2 association
                             │
                 CSV / Parquet / summaries
                             │
                 Go job API ↔ Vue dashboard

Next: light/heavy isotope evidence → curated metabolite library
```

| Layer | Current implementation |
|---|---|
| Preprocessing | OpenMS, native bundle in packaged builds or a separate container in development |
| Association | Rust `imat-engine`, invoked as a separate CLI |
| Orchestration | Go HTTP API and JSON job store |
| Interface | Vue 3 + Vite job dashboard |
| Development tools | Python pilots, comparison scripts and MCP helper |

## Build / run

Requirements: Rust with edition-2024 support, Go 1.24+, Node.js 22+ with npm, and Python 3.11+ for scripts. OpenMS jobs run through Docker in development or a bundled native OpenMS environment in packaged builds; see [BUILDING.md](BUILDING.md).

Build outputs are kept outside the Synology-synced source tree in a
platform-specific build root. Use the component scripts; do not run `cargo`,
`go build`, `npm ci` or `npm run build` directly in the checkout when the
checkout is synced between Windows and macOS.

Linux/macOS:

```sh
if [[ "$(uname -s)" == "Darwin" ]]; then
  BUILD_ROOT="$HOME/Library/Caches/IsoMetAtlas-build/macos-arm64"
else
  BUILD_ROOT="${XDG_CACHE_HOME:-$HOME/.cache}/IsoMetAtlas-build/linux-amd64"
fi
export ISOMETATLAS_BUILD_ROOT="$BUILD_ROOT"
./engine/build.sh
./backend/build.sh
./web/build.sh
"$BUILD_ROOT/bin/isometatlas-api" --addr 127.0.0.1:8080 --data-dir work/api
```

Windows (PowerShell):

```powershell
$BuildRoot = Join-Path $env:LOCALAPPDATA "IsoMetAtlas-build\windows-amd64"
$env:ISOMETATLAS_BUILD_ROOT = $BuildRoot
.\engine\build.ps1
.\backend\build.ps1
.\web\build.ps1
& "$BuildRoot\bin\isometatlas-api.exe" --addr 127.0.0.1:8080 --data-dir work/api
```

The API defaults to the platform build root for the Rust engine and web
assets. See [BUILDING.md](BUILDING.md) for the build-root layout and the macOS
native OpenMS bundle. Form paths and `configs/` dataset configurations must be
adjusted to your own local inputs.

## Project structure

```text
engine/       Rust association and typed exports
backend/      Go API, job store and process runners
web/          Vue dashboard
scripts/      internal pilots and comparison tools
configs/      method presets and local experiment configurations
docs/         contracts, design decisions and historical reports
packaging/    macOS OpenMS bundle builder and signing notes
workers/      OpenMS worker notes
mcp/, skills/ internal parameter-tuning integration
assets/       project branding
NEWS.md       version history
HANDOFF.md    current state and next steps
```

`work/`, vendor readers, local tools, dependencies and binaries are excluded from Git.

## Roadmap

- [x] Prototype isotope-aware light/heavy feature pairing with explicit ¹²C/¹³C tolerances and evidence classes (curation still pending).
- [x] Prototype linking isotope pairs to scan-level MS1–MS2 mirror evidence with inspectable ambiguity and provenance.
- [x] Prototype co-elution feature network with isotope/adduct/ISF/recurrent-ion evidence and de-duplication groups (ISF and recurrent ions are not merged).
- [ ] Build library curation, evidence review and reproducible export workflows.
- [ ] Add feature tables, spectrum viewers and isotope-pair visualizations.
- [ ] Validate library construction against suitable standards and reference datasets.

See [data contracts](docs/data-contracts.md) and the [roadmap](docs/roadmap.md).

## Versioning / contribution

The repository uses SemVer, a `main` branch, versioned tags and [NEWS.md](NEWS.md). Version `0.1.0` is the initial source baseline. Development changes belong under `Unreleased` until a new release is tagged. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[Apache-2.0](LICENSE). OpenMS and other dependencies retain their own licenses; see [third-party notices](THIRD_PARTY_NOTICES.md).
