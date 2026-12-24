# Project and run deletion (P2) — 2026-12-24

## Scope

Adds safe deletion of one analysis run or a whole project, including managed
artifacts, with UI controls in the Live Workbench sidebar.

- `DELETE /api/runs/{id}`
- `DELETE /api/projects/{id}`
- Live Workbench sidebar: **Delete analysis** (under the gated analysis
  selector when a run is selected) and **Delete project** (under the project
  selector).

Library releases are immutable snapshots: deletion never edits or removes
`library_releases`; the API returns `referencing_releases` so callers know how
many releases reference the deleted run(s).

## Safety rules

- **Active work blocks deletion**: returns `409` if the run status is
  `queued`/`running`, any job for the run is `queued`/`running`, any workflow
  step is `running`, or the manager still tracks the run in `cancels`.
- **Managed data directory only**: run/project/log paths must resolve inside
  the configured `--data-dir`. Symlinks are resolved; a path equal to the data
  root or outside it is refused with `409` and nothing is deleted (DB rows and
  files stay intact).
- **Files then rows**: run directories (and job logs on success) are removed
  before the database transaction. A filesystem error aborts without touching
  DB rows. DB deletes run in a single transaction (`BEGIN`/`COMMIT`, SQLite
  and PostgreSQL placeholder rebinding supported).
- Unknown run/project returns `404`.
- Project deletion validates every run's blockers and paths before deleting
  anything (all-or-nothing preflight).

## What gets deleted

### Run (`DeleteRun`)

- run directory (`RunDir`, recursively);
- job log files for the run (managed paths only);
- rows: `workflow_events`, `workflow_steps`, `workflow_runs`,
  `library_reviews` for the run, `jobs` where `run_id = ?`, `runs` where
  `id = ?`.
- Response: `{deleted, run_id, run_dir_removed, jobs_deleted,
  referencing_releases}`.

### Project (`DeleteProject`)

- all runs of the project (legacy and gated), their directories, job logs and
  the same per-run rows;
- remaining rows: `runs`/`jobs`/`samples` for `project_id`, `projects` row;
- managed project directory `projects/<projectID>/` (including copied
  `mzml/` files and leftover empty run folders);
- Response: `{deleted, project_id, project_name, runs_deleted, jobs_deleted,
  referencing_releases}`.

## Store methods

`backend/internal/jobs/store_delete.go`:

- `DeleteRunRecords(runID)` and `DeleteProjectRecords(projectID, runIDs)` use
  one `sql.Tx` with `s.q(...)` placeholder adaptation for SQLite/PostgreSQL.

## UI (`LiveWorkbench.vue`)

- Project block: `New project` + red `Delete project` link when a project is
  selected.
- Analysis block: `New gated analysis` + red `Delete analysis` link when a
  gated run is selected; disabled while a step is running or while a delete
  request is in flight (title: "Cancel the running step before deleting").
- Both actions require a `window.confirm` dialog explaining that samples,
  runs, jobs, workflow state and artifacts will be deleted and that immutable
  library releases are kept.
- After run deletion: clears workflow selection/storage, reloads project data,
  selects the next gated run if any, shows `Deleted analysis ... (N jobs, M
  referencing releases kept)`.
- After project deletion: clears project/run storage and workflow state,
  reloads projects, selects the first remaining project when any, shows
  `Deleted project "<name>" (N runs, M jobs)`; API errors (e.g. active job)
  appear in the existing error banner.
- API client: `api.deleteRun(id)`, `api.deleteProject(id)`.

## Verification (2026-12-24)

- Go unit tests `backend/internal/jobs/deletion_test.go`:
  - `TestDeleteRunRemovesOwnedArtifactsAndKeepsReleases`: run dir, log, workflow
    rows/events, reviews, job rows removed; project and immutable release kept;
  - blocked by running job and by running workflow step (`ErrConflict`, files
    and rows preserved);
  - unmanaged/outside run directory refused and outside files preserved;
  - `TestDeleteProjectRemovesRunsSamplesAndDirectory`: two runs, sample, job
    rows, project dir removed in one operation; release kept; unknown IDs
    return `ErrNotFound`.
- API test `TestWorkflowGatedRunAPI`: `DELETE` old run + child run, verify 404
  afterwards, unknown run 404; `DELETE` project returns deleted/runs_deleted
  and subsequent GET/DELETE return 404.
- `go test ./...`, `go vet ./...` pass; `bash web/build.sh` 26 web tests pass,
  dev + release builds and release isolation scan OK.
- Real browser QA (temp project `Delete QA project` with 2 samples + gated run
  created via API; deleted through Playwright UI at 1440×1000):
  - both delete links visible; confirm dialogs captured with exact messages;
  - `Delete analysis`: notice `Deleted analysis ... (0 jobs, 0 referencing
    releases kept)`, run API 404, run directory removed, run selector empty,
    Delete analysis link hidden;
  - `Delete project`: notice `Deleted project ... (0 runs, 0 jobs)`, project
    API 404, project directory removed, UI falls back to the existing demo
    project;
  - 0 console/page errors; mobile 390×844: `scrollWidth === clientWidth ===
    390`, Delete project visible, 0 errors;
  - after QA API state is the original demo project + legacy run only.
  - QA scripts/screenshots in build root: `qa-tools/delete-ui-*.mjs`,
    `qa-tools/delete-ui.out`,
    `shots-redesign/delete-{buttons-1440,after-1440,mobile-390}.png`.

## Boundaries and next

- Deletion is permanent (no trash/undo); library releases referencing deleted
  runs stay immutable and self-contained.
- Remaining P2: desktop installers using `web-release-dist`, PostgreSQL compose
  real build/up verification, auth/multi-tenancy, AI summary placeholder after
  deterministic policy, independently benchmarked FDR/RT models, bulk review
  UX.
