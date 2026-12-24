# Deterministic audit/review pack (P2) — 2026-12-24

## Scope

Adds a downloadable, deterministic ZIP audit/review snapshot for a run:

- `GET /api/runs/{id}/review-pack` returns
  `application/zip` with
  `Content-Disposition: attachment; filename="isometatlas-review-pack-<run_id>.zip"`;
- Live Workbench step header card has a **Review pack** download link for the
  selected run (next to **Refresh workflow**).

The pack is built from persisted run artifacts and workflow state only. It
never calls a model, never invents narrative claims, and includes no wall-clock
generation timestamp, so repeated downloads of an unchanged run are
byte-identical.

## Pack contents (ZIP, 14 entries)

| File | Content |
|---|---|
| `README.txt` | File list, provenance, determinism and boundary notes |
| `manifest.json` | Schema `1.0`, run id/status/execution mode/project/polarity/created/finished timestamps, file sizes + SHA-256 for every content file and `checksums.sha256`, boundaries |
| `checksums.sha256` | `<sha256>  <relative-name>` for every content file (sorted) |
| `summary.md` | Deterministic human-readable summary: run metadata, gated workflow step/state/reviewer/hash table, per-polarity evidence counts, QC/filter status, curation counts, boundaries (no AI-generated text) |
| `run.json` | Persisted `Run` record + `Project` metadata |
| `workflow.json` | `{"execution_mode":"gated"\|"legacy","workflow":<WorkflowView or null>,"events":[...]}` |
| `jobs.json` | Child job records sorted by `created_at` then `id` (request, command, artifacts, exit code, status) |
| `results.json` | `RunResults` summary artifacts (featurefinder/consensus/associate/isotope/mirror/network) |
| `qc.json` | `GET /api/runs/{id}/qc` content (stored QC summary + applied `filtered` summaries or unavailable marker) |
| `features-summary.json` | Trimmed Feature Explorer summary/artifacts/warnings per polarity (no paged rows) |
| `pairing-summary.json` | Trimmed pairing counts/isotope+mirror summaries per polarity (no paged rows) |
| `curation-reviews.csv` | All persisted reviews for the run sorted by polarity/type/key/updated_at (13 columns incl. decision, reviewer, note) |
| `curation-summary.json` | Review totals by decision/type/polarity |
| `library-releases.json` | Releases referencing this run (sorted by created_at/id), or `[]` |

Curation review counts/decisions, workflow approvals and review notes, job
commands/exit statuses and content hashes are preserved for audit. Original
run artifacts stay the source of truth; `qc.json` and result summaries are
immutable stored snapshots copied into the pack.

## Determinism

- ZIP entry names sorted; fixed `Modified` timestamp `1980-01-01T00:00:00Z`,
  fixed mode `0644`, fixed entry order;
- no `generated_at`/current-time field anywhere in the pack;
- JSON encoding via `encoding/json` (sorted map keys, stable struct fields);
- jobs/reviews/releases explicitly sorted before serialization;
- Feature Explorer / pairing views trimmed to summary fields only (no paged
  rows or transient filter state);
- repeated `BuildReviewPack` calls and repeated HTTP downloads verified
  byte-identical in tests and on real data.

`checksums.sha256` covers every content file; `manifest.json` lists
`checksums.sha256` itself with its size/hash, so the manifest hashes the
checksum list while the checksum list hashes all content (manifest does not
need to hash itself).

## UI

`LiveWorkbench.vue` step header card actions now include:

```html
<a class="btn btn-soft" :href="api.reviewPackUrl(workflow.run_id)" download>
  Review pack
</a>
```

`api.reviewPackUrl(id)` returns `/api/runs/<id>/review-pack` (with API base).
It works from any step of a gated run and stays visible in the mobile layout
(actions wrap; 390 px no page overflow).

## Verification (2026-12-24)

- Go unit tests `backend/internal/jobs/review_pack_test.go`:
  - fixture run pack: required entries present, manifest schema/run identity,
    every manifest size+sha matches, every checksum line matches, fixed 1980
    zip timestamps, filename, summary/curation content, QC-unavailable marker,
    legacy workflow marker, later QC/filter artifacts reflected next call,
    unknown run error;
  - gated workflow fixture: gated execution marker, approval reviewer/note and
    events included, summary has revision/reviewer.
- Go API test `TestWorkflowGatedRunAPI`: `GET /review-pack` returns 200 with
  zip Content-Type + attachment filename, valid ZIP with manifest/summary/
  workflow entries, two requests byte-identical, unknown run 404.
- `go test ./...`, `go vet ./...` pass; `bash web/build.sh`: 26 web tests pass,
  dev + release build OK, release isolation scan OK; release bundle contains
  the Review pack link.
- Real legacy run `run-20261224-073708-e5e`: pack 12,759 bytes, 14 entries
  (legacy workflow marker; summary counts: 62,287 consensus features, 4,319
  with MS2, 18,737 pair features, 19,239 pair rows, 46,900 network-edge
  features), repeated curl SHA-256 identical
  (`0cfa4fde2b438b77ee3a6d2bca2e2fba95be51de9d50f793651953d31a895853`),
  manifest and checksums verified by independent Python script.
- Real gated QA run `run-20261224-153323-af2` (7 steps approved; cleaned after
  QA): Playwright clicked **Review pack** at 1440×1000 and 390×844, downloaded
  `isometatlas-review-pack-run-20261224-153323-af2.zip` (17,096 bytes, 14
  entries), workflow document contained all 7 approved steps + 22 events,
  manifest checksum verification passed, page hash stayed on `#/workbench`;
  0 console/page errors; mobile `scrollWidth === clientWidth === 390` with link
  visible. QA run/jobs/logs removed; existing legacy run preserved.
- QA artifacts in build root: `qa-tools/review-pack-ui.mjs`,
  `qa-tools/review-pack-ui.out`, `qa-tools/review-pack-ui.zip`,
  `qa-tools/shots-redesign/review-pack-{1440,mobile-390}.png`.

## Boundaries and next

- Pack is an audit snapshot of candidate evidence; not identity, calibrated
  FDR, or library-admission validation.
- `summary.md` is deterministic and template-based, not an LLM summary;
  an AI summary placeholder remains deferred until deterministic evidence and
  review policy for it are defined.
- Remaining P2: desktop installers using `web-release-dist`, PostgreSQL
  compose real build/up verification, auth/multi-tenancy, project/run delete
  UI, independently benchmarked FDR/RT models, bulk review UX.
