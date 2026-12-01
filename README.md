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
- Rust isotope-chain recognition, C12/C13 light/heavy candidate pairing and MS2 mirror validation from OpenMS consensus tables (prototype).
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

```sh
cd engine
cargo test --locked
cargo build --release --locked
cd ../backend
go test ./...
go build -trimpath -o bin/isometatlas-api ./cmd/isometatlas-api
cd ../web
npm ci
npm run build
cd ..
backend/bin/isometatlas-api --addr 127.0.0.1:8080 --data-dir work/api --engine-bin engine/target/release/imat-engine --web-dir web/dist
```

Open `http://127.0.0.1:8080`. On Windows use the `.exe` filenames and follow [BUILDING.md](BUILDING.md) for the GNU linker and portable Go setup. Form paths and `configs/` dataset configurations must be adjusted to your own local inputs.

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

- [ ] Implement isotope-aware light/heavy feature pairing, starting with ¹²C/¹³C evidence and explicit tolerances.
- [ ] Link isotope evidence to scan-level MS1–MS2 records with inspectable ambiguity and provenance.
- [ ] Build library curation, evidence review and reproducible export workflows.
- [ ] Add feature tables, spectrum viewers and isotope-pair visualizations.
- [ ] Validate library construction against suitable standards and reference datasets.

See [data contracts](docs/data-contracts.md) and the [roadmap](docs/roadmap.md).

## Versioning / contribution

The repository uses SemVer, a `main` branch, versioned tags and [NEWS.md](NEWS.md). Version `0.1.0` is the initial source baseline. Development changes belong under `Unreleased` until a new release is tagged. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[Apache-2.0](LICENSE). OpenMS and other dependencies retain their own licenses; see [third-party notices](THIRD_PARTY_NOTICES.md).
