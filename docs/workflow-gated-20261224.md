# Gated workflow backend (P0.1) — 2026-12-24

Status: **implemented and tested** (backend only). The new Live Workbench UI
(P0.2) that consumes these endpoints is not implemented yet; the existing
`#/backend` page and legacy demo remain unchanged.

## 1. Logical seven steps

Gated runs reuse the existing OpenMS/Rust job builders and immutable run
directories. The seven logical steps are:

| # | step_key | Title | Underlying work |
|---|---|---|---|
| 1 | `design` | Data Import & Experimental Design | design validation + deterministic `workflow/design-lock.json` snapshot; approval only |
| 2 | `features_consensus` | Feature Detection & Consensus | `openms_featurefinder` then `openms_consensus` (sequential within the step) |
| 3 | `qc_assessment` | QC & Feature Assessment | Go QC metrics from `consensus/<polarity>.tsv`; writes `qc/qc-summary.json`; no feature filtering |
| 4 | `ms2_association` | MS1–MS2 Evidence Association | `associate_batch` |
| 5 | `isotope_mirror` | Isotope Pairing & MS2 Mirror Validation | per active polarity: `isotope_pairing` then `ms2_mirror` |
| 6 | `feature_network` | Feature Network | per active polarity: `feature_network` |
| 7 | `annotation_release` | Annotation, Curation & Release | per selected active polarity: `library_match`; curation/export/release use existing endpoints |

Notes:

- Existing auto-run `POST /api/projects/{id}/runs` (no
  `execution_mode=gated`) is preserved unchanged for tests/advanced use.
  `RetryRun` rejects gated runs; gated retries use `/steps/{step}/retry`.
- Pathway interpretation is **not implemented** as a live step and is not
  claimed here.
- Multi-polarity steps expand to sequential child jobs under one logical
  step; child jobs keep `RunID`, logical `Step` and `Attempt` fields.
- Gated runs have empty legacy `Run.Steps`; their state lives in
  `workflow_steps`. Existing artifact/result/annotation/network/library
  endpoints still read the run's immutable RunDir.

## 2. State machine

Stored per-step state (`workflow_steps.state`):

`not_started`, `running`, `review_required`, `approved`,
`revision_required`, `failed`, `stale`.

Display-only `locked` is derived in `GET /api/runs/{id}/workflow` when the
previous step is not `approved`; `locked_reason` explains why. Backend
enforcement (not just UI):

- `run` allowed only when previous step is `approved` and current state is
  `not_started`, `failed` or `revision_required`;
- `approve` allowed only in `review_required` and only with a recorded
  `output_hash`;
- `request-revision` allowed only in `review_required`; requires a note;
- `revise` on steps 2–7 creates a child revision run; the old run's target and
  downstream steps become `stale` with a `stale_reason`; old upstream steps
  keep their approval/history;
- `retry` allowed only in `failed`;
- old/superseded runs reject new runs/revisions.

Run-level statuses added for gated runs:
`awaiting_review`, `ready`, `revision_required`, `stale`; completed workflows
use `succeeded`. On API restart, any step left `running` is marked `failed`
with `interrupted by API restart; retry this step` and a `step_failed` event.

### Parameter and artifact provenance

- Each step stores effective `params` JSON, `params_hash`, `input_hash`
  (combined prior approved step output hashes), `output_hash` (recursive
  SHA-256 of step artifacts), `job_ids`, `artifacts`, `attempt`, `revision`.
- Output hashing covers artifact directories/files (relative path, size,
  SHA-256; sorted).
- Approved upstream steps are never re-executed or overwritten in the same
  run. Re-running a failed/revision_required step first removes only that
  step's own output paths (safe containment under `RunDir`) and increments
  `attempt`.
- Step 7 re-run clears stored library reviews for the targeted polarities so
  old decisions cannot silently apply to new candidate identities.
- Revisions create a **new run/RunDir** (new run id, fresh manifest snapshot)
  and rerun steps from scratch in the child; no artifact copying/reuse yet.
  Design approval is inherited only when project/sample design lock content
  is byte-identical and the old design was approved; otherwise the child
  design step returns to `review_required`.
- Append-only `workflow_events` records `run_created`, `step_review_required`,
  `step_started`, `step_succeeded`, `step_failed`, `step_approved`,
  `revision_requested`, `step_stale`, `revision_created`, `design_inherited`,
  `workflow_completed` with actor/note/payload (hashes, attempts, job ids).

## 3. Storage

Added to `Store.migrate()` (SQLite and PostgreSQL compatible, SQLite `?`
placeholders rebound for pgx):

- `workflow_runs`: run_id PK, execution_mode, revision, parent_run_id,
  superseded_by, changed_step, created_at, updated_at.
- `workflow_steps`: run_id + step_key PK, position, title, state, attempt,
  revision, params_json, params_hash, input_hash, output_hash, job_ids_json,
  artifacts_json, reviewer, review_note, reviewed_at, stale_reason, error,
  updated_at.
- `workflow_events`: id PK, run_id, step_key, event, actor, note,
  payload_json, created_at (sortable UTC nanosecond id/timestamp order).
- `Store.DeleteLibraryReviews(run_id, polarity)` helper for Step 7 reruns.

## 4. API

All endpoints are under `/api/runs/{id}`. Bodies are optional JSON objects
where noted; `params` maps use `json.Number` safely through existing job
builders.

### Create gated run

```http
POST /api/projects/{project_id}/runs
Content-Type: application/json

{
  "execution_mode": "gated",
  "polarity": "neg",
  "reference_sample": "QC_02",
  "workers": 4,
  "threads": 2
}
```

Returns 201 with `WorkflowView` (7 steps, `status:"awaiting_review"`,
`current_step:"design"`, design step `review_required` with design lock
artifact/hash). No compute jobs start until approval. The response shape is a
WorkflowView, not legacy `Run`, so existing auto-run clients do not change.

### Read

```http
GET /api/runs/{id}/workflow
GET /api/runs/{id}/audit
```

- `/workflow` returns run status, execution mode, revision/parent/changed_step,
  `current_step`, and `steps[]` with all stored fields plus `locked`,
  `locked_reason`, `allowed_actions`:
  - design review_required: `approve`, `request_revision`
  - compute review_required: `approve`, `request_revision`, `revise`
  - approved compute step: `revise`
  - not_started: `run`
  - failed: `retry`, `revise`
  - revision_required: `run`, `revise`
  - running: `cancel` (via `POST /api/runs/{id}/cancel`)
- `/audit` returns `{run_id, events:[...]}`.

### Actions

```http
POST /api/runs/{id}/steps/{step}/run
  {"params": {...}, "actor": "researcher"}

POST /api/runs/{id}/steps/{step}/retry
  {"actor": "researcher"}

POST /api/runs/{id}/steps/{step}/approve
  {"reviewer": "researcher", "note": "..."}

POST /api/runs/{id}/steps/{step}/request-revision
  {"reviewer": "researcher", "note": "..."}   // note required

POST /api/runs/{id}/revise
  {"step_key": "features_consensus", "params": {...}, "reviewer": "researcher", "note": "..."}
```

Responses: `run`/`retry` 202 with running `WorkflowView`; `approve`/
`request-revision` 200 updated view; `revise` 201 child view. Validation/gate
errors map to 400/404/409 via existing `writeMappedError`. Compute steps run
asynchronously; poll `GET /workflow` until `review_required`/`failed` (SSE is
not implemented).

### Step parameter shapes

- `features_consensus`: default `{workers, threads, image, feature_finder}`
  from run config; `feature_finder` map is passed to FeatureFinderMetabo via
  request `params`; `params` merges recursively.
- `qc_assessment`: `{}` (no tunable params).
- `ms2_association`: `{workers, association}`.
- `isotope_mirror`: `{isotope, mirror}`.
- `feature_network`: `{network}`.
- `annotation_release`: requires `spectra`; optional `compounds`, `rt_model`,
  `polarity` (`neg`/`pos`/empty or `both` = all active polarities), plus any
  existing library-match options (`top_candidates`, `min_cosine`, etc.).
- `design`: no `run`; approve/request-revision only. Design changes require a
  new gated run.

## 5. QC assessment semantics

`computeQCAssessment` reads the manifest and each polarity's consensus TSV
(`#CONSENSUS` header + `MAP` rows + `CONSENSUS` rows):

- per sample: detected feature count (>0 intensity), missing fraction, median
  nonzero intensity, role/group;
- QC replicates: requires ≥2 QC samples mapped via MAP filenames; computes
  raw-intensity CV over features nonzero in ≥2 QC samples (median CV, fraction
  ≤30%), and pairwise Pearson correlation on `log1p` intensities (median over
  QC pairs). With <2 QC or no evaluable feature: `status:"not_computable"` with
  explicit reason — no fabricated numbers;
- blank: descriptive `blank_signal_fraction` (features detected in non-blank
  with blank mean >0) and median blank/non-blank mean ratio; not computable
  without blank or non-blank.
- Explicit note: **no feature filtering or modification** is performed by Step
  3; it is an assessment gate. Output `qc/qc-summary.json`; step output hash
  covers that file.

Real demo project has one QC sample per polarity, so real QC correctly
reported `not_computable` for CV/correlation while blank metrics computed.

## 6. Tests and real smoke

Automated (Go):
- `TestWorkflowHappyPathAndGates`: design gate, full 7-step path with fake
  OpenMS/engine, no auto-start, approve/run/lock checks, hashes/jobs/artifacts,
  audit events, auto run rejected by workflow endpoint.
- `TestWorkflowRevisionRequestFailureRetryAndStale`: request revision blocks
  next step, rerun attempt 2 with updated params, runtime failure/retry,
  revise approved upstream → child revision v2 with inherited design, old
  downstream stale, old run rejects runs/revisions.
- `TestWorkflowRecoveryMarksRunningStepFailed`: restart recovery marks running
  step failed with event.
- `TestQCComputationMetrics`: real consensus fixture verifies sample
  detection/missingness, QC CV/correlation (computable), blank metrics.
- `TestWorkflowGatedRunAPI` (API): HTTP create gated run, design gate 409,
  approve, run/request-revision/rerun, sequential approvals through Step 7,
  audit, revise child/stale old, legacy retry 409, 404 unknown workflow.
- `go test ./...`, `go vet ./...`, `go test -race ./internal/jobs ./internal/api`
  pass.

Real native smoke (existing demo project `proj-20261224-073707-fc1` with
readable native mzML files, real OpenMS 3.6.0 + Rust + cached MoNA/KEGG-gmx):
- created gated run `run-20261224-092539-560`; design approved; every
  subsequent step run and approved in order.
- timings: features_consensus ~8.1 s, QC ~0.5 s, association ~0.5 s,
  isotope_mirror ~1.0 s, network ~0.5 s, annotation ~1.0 s (total ~11.8 s).
- outputs: 62,287 consensus features; QC wrote real sample detection/missing
  metrics and blank metrics (QC replicate metrics not_computable with 1 QC);
  isotope/mirror/network summaries present; library match produced 833
  spectrum candidates / 9,718 compound candidates; annotation and network
  view endpoints read the gated run RunDir correctly; final run status
  `succeeded`; 22 audit events.
- The smoke run and its jobs/logs/workflow rows were removed afterwards to
  keep the demo project clean.

## 7. Next (P0.2, not started)

- Live Workbench UI shell (`#/workbench`): Sidebar + Main Panel + Step
  Navigator consuming `/workflow` and action endpoints, reusing existing live
  result/annotation/network/library components; request-revision/approve/retry
  controls; legacy `#/` explicitly marked read-only demo; Feature Evidence
  Explorer in P1.
