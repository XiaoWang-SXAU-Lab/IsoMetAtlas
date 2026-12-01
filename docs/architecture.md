# Architecture

## Goal

Build a cross-platform LC-MS untargeted metabolomics data engine that can run on a
workstation or a Linux server, without R, tidymass, xcms, or MGF-based MS1–MS2
matching at runtime.

The first production-quality slice is the **data engine**:

1. read centroided mzML per sample;
2. detect features with OpenMS;
3. align retention time and link features across samples;
4. associate MS2 scans to MS1 features at the scan level;
5. produce auditable Parquet/CSV tables for downstream networks and annotation.

## Components

### Go API / orchestrator

Responsibilities:

- file upload / registration and sample manifests;
- job creation, queueing, retries and cancellation;
- invoking OpenMS and the Rust engine as separate processes;
- storing run metadata, parameters, status and output indexes;
- serving the Vue application and JSON APIs.

Go never links OpenMS or Rust. It executes pinned commands in isolated run
directories and records stdout/stderr, exit codes, timings and hashes.

### External conversion (user-provided)

The product consumes **mzML**, not vendor RAW. Users convert RAW with their own
licensed tools (ProteoWizard msconvert, ThermoRawFileParser, Waters Symphony /
Data Connect, Bruker tools, etc.).

We provide:

- vendor/mode-specific conversion advice and copy-paste commands;
- a centroid/MS2/RT checklist;
- explicit warnings for DIA modes that msconvert cannot faithfully process
  (notably Waters MSE/HDMSE/SONAR);
- an internal development helper (`scripts/convert_vendor_raw.py`) that is
  **not** a shipped component.

Vendor DLLs are never bundled into the application or the Go/Rust binaries.

### OpenMS worker

Responsibilities:

- validate/read mzML;
- `FeatureFinderMetabo` per sample;
- optional `MapAlignerPoseClustering` against a reference sample (QC), used
  only when a fixed-input comparison shows it improves the consensus;
- `FeatureLinkerUnlabeledKD` across biological samples (Blank excluded);
- export `featureXML`, `consensusXML`, CSV/TSV and Parquet.

Blank samples are detected but are not alignment anchors and are not biological
consensus members; they remain a separate blank-filter layer.

OpenMS is a **sidecar**:

- server: official BioContainers image;
- desktop: per-platform OpenMS build shipped next to the application;
- never embedded in the Go or Rust binaries; never required to compile the app.

No vendor RAW, no ProteoWizard vendor DLLs, no Thermo RawFileReader are required
for the mzML-only path. mzXML, if needed, is converted to mzML first.

### Rust data engine

Responsibilities (M2+):

- read mzML scans with `mzdata`:
  - MS1 centroids;
  - MS2 `precursor → selectedIon` m/z and charge;
  - scan RT in seconds;
  - isolation window;
- ingest OpenMS `featureXML` / CSV / Parquet;
- per-sample MS1–MS2 association **before** filtering and normalization;
- one-to-one assignment with explicit ambiguity flags;
- feature-table cleaning, normalization, feature networks, spectral/database
  matching and scoring;
- write Parquet/JSON with provenance and audit columns.

Rust is a **separate CLI/binary** in M2. It can later be exposed as an HTTP or
gRPC service, but the data contract remains files/Parquet/JSON.

### Vue application

Responsibilities:

- upload/register mzML files and choose a reference sample;
- edit run parameters (OpenMS tolerances, association tolerances);
- start jobs and show progress/logs;
- browse feature tables, MS1/MS2 links, networks and annotations;
- render ECharts views from Parquet/JSON exported by Go.

### Storage

- SQLite for single-user desktop and small deployments;
- PostgreSQL for server deployments;
- Parquet/CSV/XML artifacts on disk or object storage;
- immutable run directories: a completed run is never overwritten.

## Data flow

```text
vendor RAW (per sample)  [user converts externally]
  │
  └─ user's converter ──────────────────────► centroided mzML
  │
  ├─ OpenMS FeatureFinderMetabo (DDA) ──────► features/<sample>.featureXML
  │
  ├─ OpenMS MapAlignerPoseClustering ────────► aligned/<sample>.featureXML
  │                                              + trafo/*.trafoXML
  │
  ├─ OpenMS FeatureLinkerUnlabeledKD ────────► consensus.consensusXML
  │
  └─ Rust engine (M2)
        mzML scans + featureXML
        → per-sample MS2 ↔ feature assignment
        → cleaned feature table / network / annotation
        → Parquet/JSON
  │
  ▼
Go API (jobs, metadata, indexes)
  │
  ▼
Vue + ECharts
```

## Key decisions

1. **No MGF at runtime.** MS2 precursor m/z, charge and RT come from the mzML
   scan metadata. This avoids `RTINMINUTES`-as-seconds bugs and `PEPMASS`
   base-peak/fragment ambiguity.
2. **Per-sample, scan-level association.** Do not match a group-level feature
   table against a pooled MS2 file. Associate MS2 to features inside each raw
   run, before feature filtering.
3. **One-to-one assignment with ambiguity flags.** The same MS2 may be a
   candidate for multiple co-eluting/isobaric features. Record
   `unique / shared_best_owner / shared_non_owner / ambiguous`; never silently
   collapse.
4. **Vendor conversion is external and advised, not packaged.** Users convert
   RAW to mzML with their own licensed tools; the product gives vendor/mode
   guidance and rejects ambiguous inputs. Vendor DLLs are never bundled.
5. **OpenMS is a sidecar/container.** BSD-3-Clause, no R, no copyleft on the
   application. The CLI/file interface keeps versions and failures isolated.
6. **Rust owns downstream logic.** Table operations, graph construction,
   spectral cosine, database lookup and scoring are deterministic and auditable.
7. **Go owns orchestration and API.** No cgo, no embedding; job isolation,
   retries and provenance are easier to reason about.
8. **File contracts over shared memory.** mzML, featureXML, consensusXML,
   Parquet and JSON are the boundaries. Each can be inspected, versioned and
   replayed.
9. **DDA and DIA are separate branches.** FeatureFinderMetabo tuning assumes
   DDA. DIA (MSE/HDMSE/SONAR/SWATH/AIF/diaPASEF) needs vendor deconvolution and
   DIA-specific analysis (e.g. OpenSWATH/DIAMetAlyzer); do not promise the same
   feature workflow.
10. **Blank samples are not alignment anchors.** Feature detection runs on
   blanks so they can be used for blank filtering, but RT alignment and the
   biological consensus operate on biological samples + QC. A blank's
   transformation is not trusted as biological evidence.

## Deployment

### Server

```text
docker compose:
  api (Go)
  engine (Rust)
  openms (official image)
  db (Postgres)
```

### Desktop

```text
IsoMetAtlas.exe        Go + embedded Vue assets
engine/                Rust binary for the platform
openms/                OpenMS sidecar for the platform
data/                  user projects and run outputs
```

OpenMS and Rust are native sidecars, similar to shipping `ffmpeg`; this is a
deliberate trade-off for avoiding R and keeping algorithms reproducible.

## Observability and audit

Every run records:

- input file paths, sizes and SHA-256;
- OpenMS image ID/version and tool parameters;
- exact command lines;
- stdout/stderr and per-step timings;
- output file sizes and SHA-256;
- final `STATUS` (`running/succeeded/failed`);
- software versions of Go, Rust and OpenMS.

Manifest schema: `docs/data-contracts.md`.

## Non-goals (for now)

- compound identity confirmation;
- calibrated FDR/accuracy claims;
- vendor RAW support in the product (mzML/mzXML only);
- a web-scale multi-tenant service;
- replacing OpenMS feature detection with a Rust reimplementation.
