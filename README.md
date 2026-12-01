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

IsoMetAtlas is being developed to support **metabolite library construction using isotope labeling**, including light/heavy (for example, ¹²C/¹³C) evidence. Its goal is to connect isotope-derived feature relationships with per-sample MS1–MS2 evidence and preserve the provenance needed to curate an inspectable metabolite library.

The current development snapshot provides the underlying LC-MS processing and association engine. **Light/heavy pairing, isotope-aware library curation, and library export are roadmap work**, not completed features. Candidate associations are not confirmed compound identities.

## Download / install

[v0.1.0](https://github.com/XiaoWang-SXAU-Lab/IsoMetAtlas/releases/tag/v0.1.0) is a **source-only development prerelease**. There is no packaged desktop installer. Build from source using [BUILDING.md](BUILDING.md).

The independent M2/M3/M4 review identified unresolved correctness issues. Start with [HANDOFF.md](HANDOFF.md) and the [repair task](claude-fix-prompt-20261201.md) before using this snapshot to produce a library. This release does not claim scientific validation.

## Implemented capabilities

- OpenMS preprocessing pilots: per-sample feature detection, RT alignment experiments and consensus exports.
- Rust scan-level MS1–MS2 association from mzML precursor metadata and OpenMS featureXML, without an MGF conversion step.
- Single-sample and manifest-based batch commands; candidate ranks, charge checks, ambiguity labels, CSV/Parquet and summaries.
- Go job API: OpenMS/Rust process orchestration, JSON job metadata, logs, artifacts and cancellation.
- Vue dashboard: create, monitor and cancel jobs; inspect logs and artifact paths.
- Python comparison tools for scan-level coverage and feature geometry; parameter presets and an internal MCP tuning helper.

Historical internal processing reports cover a 59-sample C18 experiment. Those reports are retained as development evidence; data and generated artifacts are not distributed, and the experiment was not rerun for this release.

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
| Preprocessing | OpenMS, invoked as a separate process/container |
| Association | Rust `imat-engine`, invoked as a separate CLI |
| Orchestration | Go HTTP API and JSON job store |
| Interface | Vue 3 + Vite job dashboard |
| Development tools | Python pilots, comparison scripts and MCP helper |

Vendor RAW conversion is external and subject to the user's converter licenses. No R/tidymass runtime is required. DIA processing, database-backed storage and feature/spectrum browsers are not implemented.

## Build / run

Requirements: Rust with edition-2024 support, Go 1.24+, Node.js 22+ with npm, and Python 3.11+ for scripts. OpenMS jobs additionally require the documented OpenMS environment; building and unit testing do not require Docker.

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
workers/      OpenMS worker notes
mcp/, skills/ internal parameter-tuning integration
assets/       project branding
NEWS.md       version history
HANDOFF.md    current state, review issues and next steps
```

`work/`, vendor readers, local tools, dependencies, binaries and review probes are excluded from Git.

## Roadmap

- [ ] Resolve independent-review findings and add focused regression coverage.
- [ ] Implement isotope-aware light/heavy feature pairing, starting with ¹²C/¹³C evidence and explicit tolerances.
- [ ] Link isotope evidence to scan-level MS1–MS2 records with inspectable ambiguity and provenance.
- [ ] Build library curation, evidence review and reproducible export workflows.
- [ ] Add feature tables, spectrum viewers and isotope-pair visualizations.
- [ ] Validate library construction against suitable standards and reference datasets.

See [data contracts](docs/data-contracts.md), [scientific boundaries](docs/scientific-boundaries.md) and the [roadmap](docs/roadmap.md). No compound-identity, annotation-accuracy or calibrated-FDR claim is made.

## Versioning / contribution

The repository uses SemVer, a `main` branch, versioned tags and [NEWS.md](NEWS.md). Version `0.1.0` records this initial development baseline; known issues remain open. Development changes belong under `Unreleased` until a new release is tagged. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[Apache-2.0](LICENSE). OpenMS and other dependencies retain their own licenses; see [third-party notices](THIRD_PARTY_NOTICES.md). Vendor binaries and conversion images are not bundled.
