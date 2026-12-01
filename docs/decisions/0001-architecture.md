# ADR 0001 — Go + Vue + OpenMS + Rust, file boundaries

- Status: accepted
- Date: 2026-11-30

## Context

The legacy IsoMetAtlas work is an R/tidymass/xcms pipeline. It is slow to set
up, fragile on full mzML files (observed R segfaults), and its MGF-based
MS1–MS2 matching has unit/precursor-semantics problems. The application must
run on Windows desktops, Linux servers, and eventually be packaged for users.

The user has chosen:

- Go for the API/orchestration layer;
- Vue for the UI;
- OpenMS for LC-MS preprocessing;
- Rust for the downstream data engine.

## Decision

Use four processes with file/CLI boundaries:

1. **Go API** orchestrates jobs and serves the Vue app.
2. **OpenMS worker** (container or sidecar) performs feature detection,
   alignment and linking.
3. **Rust engine** performs scan-level MS1–MS2 association, cleaning, networks,
   database matching and scoring.
4. **Vue + ECharts** renders results from Go APIs.

No cgo/FFI between Go, Rust and OpenMS. Data moves as mzML, featureXML,
consensusXML, Parquet, CSV and JSON.

## Consequences

Positive:

- no R runtime or package compilation;
- OpenMS algorithms are mature and peer-reviewed;
- Rust is a good fit for tables, graphs, search and deterministic scoring;
- each component can be replaced independently;
- failures are isolated and observable.

Negative:

- three toolchains and three release artifacts;
- OpenMS sidecar is large (hundreds of MB);
- CLI process startup overhead for many small jobs;
- interface schemas must be versioned;
- OpenMS must be pinned and packaged per platform.

Mitigations:

- pin OpenMS image/version and record image ID;
- use Parquet/JSON contracts with explicit schemas;
- batch work inside a job rather than one process per operation;
- keep OpenMS as a sidecar, not a compile-time dependency.

## Alternatives considered

- **pyOpenMS/Python only**: fast to prototype, but adds a Python runtime and
  does not satisfy the user's Go/Rust architecture.
- **Pure Rust reimplementation of OpenMS**: legally possible (BSD-3), but
  enormous and scientifically risky; no public `rsOpenMS` exists.
- **Keep R/xcms**: rejected due to dependency size, speed and environment
  fragility.
- **OpenMS only**: cannot cover the custom ¹³C, network and annotation logic;
  Rust downstream is still needed.
