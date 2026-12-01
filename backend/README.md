# Go API / job orchestrator

Status: **M3 MVP implemented** (job API, file-backed store, OpenMS and Rust
process runners, cancellation, logs, artifacts).

The Go API invokes OpenMS and Rust as separate processes in isolated run
directories, records the command, log, exit code and artifacts, and serves the
built Vue application.

## Build

Go 1.24+ is required. On this workstation Go is installed portably at:

```text
C:\Users\siriu\AppData\Local\Programs\go\bin\go.exe
```

Add it to the session PATH (Git Bash):

```bash
export PATH="/c/Users/siriu/AppData/Local/Programs/go/bin:$PATH"
cd backend
go test ./...
go build -trimpath -o bin/isometatlas-api.exe ./cmd/isometatlas-api
```

## Run

From the project root:

```bash
backend/bin/isometatlas-api.exe \
  --addr 127.0.0.1:8080 \
  --data-dir work/api \
  --engine-bin engine/target/release/imat-engine.exe \
  --docker-bin docker \
  --web-dir web/dist
```

For a bundled native OpenMS environment, point `--openms-root` at the directory
that contains `bin/`, `lib/` and `share/OpenMS`:

```bash
backend/bin/isometatlas-api \
  --data-dir work/api \
  --engine-bin engine/target/release/imat-engine \
  --openms-root /path/to/openms \
  --web-dir web/dist
```

Environment equivalents: `ISOMETATLAS_ADDR`, `ISOMETATLAS_DATA_DIR`,
`ISOMETATLAS_ENGINE_BIN`, `ISOMETATLAS_DOCKER_BIN`, `ISOMETATLAS_OPENMS_ROOT`,
`ISOMETATLAS_WEB_DIR`.

## API

```text
GET  /api/health
GET  /api/jobs
POST /api/jobs
GET  /api/jobs/{id}
GET  /api/jobs/{id}/log
POST /api/jobs/{id}/cancel
GET  /api/jobs/{id}/artifacts
GET  /                     built Vue app (SPA fallback)
```

### Job: Rust association batch

```json
{
  "kind": "associate_batch",
  "manifest": "work/full-c18/dataset-manifest.json",
  "features_root": "work/full-c18/baseline/baseline-both-002",
  "out_dir": "work/full-c18/engine-batch-api-001",
  "polarity": "both",
  "workers": 8,
  "mz_tol_ppm": 10,
  "rt_tol_seconds": 30,
  "parquet": true
}
```

The output directory must be new or empty. The job records
`batch-summary.json`, `batch-summary-samples.csv`, `assignments/` and per-sample
summaries as artifacts.

### Job: OpenMS FeatureFinderMetabo

```json
{
  "kind": "openms_featurefinder",
  "manifest": "work/full-c18/dataset-manifest.json",
  "work_root": "work/full-c18",
  "output_rel": "baseline/api-run-001",
  "image": "quay.io/biocontainers/openms:3.6.0--hc52dbad_0",
  "polarity": "neg",
  "workers": 4,
  "threads": 2,
  "params": {
    "noise_threshold_int": 30000,
    "mass_error_ppm": 10,
    "chrom_fwhm": 5,
    "chrom_peak_snr": 3
  }
}
```

`work_root` is mounted at `/work` in Docker mode; `output_rel` is relative to
it and must stay inside it. Each sample writes
`<work_root>/<output_rel>/<polarity>/features/<normalized_id>.featureXML`.
A `job-summary.json` records per-sample exit codes and timings.

`image` is required in Docker mode. When the API runs with `--openms-root`,
OpenMS TOPP tools are executed directly from that native environment and
`image` is ignored. Native mode still uses `work_root` for input/output
containment and writes the same artifacts; the job summary records
`"mode": "native"`. See `packaging/macos/README.md` for the bundle layout and
signing steps.

## Storage

`--data-dir` currently contains:

```text
jobs.json               job metadata (atomic JSON rewrite)
jobs/<job-id>.log       command lines and stdout/stderr
```

The `Store` interface is deliberately small so a SQLite implementation can
replace the JSON file without changing the HTTP API. PostgreSQL is for server
deployments later.

## Cancellation

A running job receives a context cancellation. Rust engine processes are killed
directly. In native mode, OpenMS processes are killed through the same context.
In Docker mode, OpenMS containers are started with a deterministic `--name`; on
cancellation the API also runs `docker rm -f` for each container. A container
that has already exited is ignored.

## Scope

- `POST /api/jobs` validates paths and required parameters for local
  single-user deployments.
- Upload/registration, project/sample CRUD, SQLite/Postgres, retries and Parquet
  browsing are later milestones.
