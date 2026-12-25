# Batch mzML upload + sample-information wizard — 2026-12-25

## UX changes (Live Workbench → Step 1 Design)

Replaced the single-file upload / register-local-path forms with a batch workflow:

1. **Multi-file upload**: choose or drag-and-drop many `.mzML` files at once.
   - Client-side validates extensions, de-duplicates by filename, skips samples
     whose sample ID already exists in the project, and uploads with two
     concurrent requests.
   - Per-file queue shows Queued / Uploading / Uploaded / Failed, errors,
     Retry failed, Dismiss and overall progress.
   - Preliminary sample IDs, roles and polarity are inferred from filenames:
     - role: `qc|pool` → qc; `blank|bk` → blank; `mock|c12|12c` → mock;
       `label|c13|13c|heavy` → label; `std|standard` → standard; else unknown.
     - polarity: `pos|positive|esi+` → pos; `neg|negative|esi-` → neg; default neg.
2. **Set sample information wizard** opens automatically after upload (or from
   **Edit sample information** for existing samples):
   - **Upload sample_info CSV/TSV** (`.csv/.tsv/.txt`): matched by
     `sample_id` / `sample` / `filename` (extension stripped). Aliases are
     recognized for role/type, polarity/mode, group, normalized_id,
     injection_order/order, batch, reference/is_reference. Extra columns are
     auto-added to the table as custom sample fields and stored per sample.
   - **Download template CSV** pre-filled with the current uploaded sample IDs
     and columns (including current custom columns).
   - **Manual / bulk editing**: select rows or Select all; bulk bar applies
     Role / Polarity / Group / Batch to selected rows; **Fill sequential order**
     assigns injection order 1..N; **+ Add column** adds arbitrary fields
     (e.g. `treated`, `operator`, `plate`) with inline per-row inputs.
   - Reference sample radio column (blank roles disabled), Normalized ID,
     Injection order, Batch all editable. Validation surfaces duplicate
     normalized IDs per polarity, invalid order, unknown roles, reference blank.
   - Save applies the whole table through one transactional batch API; notice +
     refreshed sample table on success.
3. **Sample table** now shows Role, Polarity, Group, **Batch**, **Injection
   order**, Normalized ID, all custom columns, file size, Reference and Delete.
4. **Register local mzML path removed from the UI**: its original purpose was
   server/CLI automation where mzML files already sit on the API machine
   (avoiding a browser upload); on a desktop/single-user workflow it was
   confusing and redundant because files are still copied into managed project
   storage. `POST /api/projects/{id}/samples` and the CLI/API remain available
   for server automation and existing tests, but the UI no longer offers it.

Scientific boundary unchanged: a gated analysis still snapshots samples into
its immutable design lock when created; role/polarity rules (at least two
non-blank samples per active polarity, blank excluded from consensus/reference)
still apply.

## Persistence / backend

- `Sample` adds `injection_order` (int, 0 = unset), `batch` (string ≤128) and
  `metadata` (custom `map[string]string`; keys ≤64, values ≤1000, ≤50 fields,
  reserved built-in names rejected, empty values not stored).
- SQLite/PostgreSQL migration adds `samples.injection_order`,
  `samples.batch`, `samples.metadata_json` (additive `ALTER TABLE`; duplicate
  column errors ignored for existing DBs).
- New APIs:
  - `PATCH /api/projects/{id}/samples` body
    `{updates:[{sample_id,role,polarity,normalized_id,group,injection_order,batch,metadata}]}`
    → validates every row first, rejects duplicate sample IDs/normalized IDs
    per polarity/reference-blank/invalid metadata, applies all rows in one DB
    transaction, returns `{samples, updated}`.
  - `PATCH /api/projects/{id}/samples/{sampleId}` updates one row.
- `pipelineManifestSample` and `designLockSample` carry `injection_order`,
  `batch`, `metadata` (omitempty) so they enter run manifests and design-lock
  hashes for every future gated analysis.
- Tests: `sample_info_test.go` (persistence, defaults, atomic rollback,
  duplicate normalized, reference blank, metadata validation, manifest + design
  lock snapshot); `TestBatchUpdateSamplesAPI` (batch/single endpoint, 400/409);
  `web/test/sample-info.test.mjs` (heuristics, CSV/TSV aliases, custom columns,
  unmatched rows, template).
- Verification: `go test ./...`, `go vet ./...` pass; `bash web/build.sh`
  passes all web tests + dev/release builds + release isolation scan.

## Real browser QA (2026-12-25, 1440×1000 and 390×844)

- Created temp project `Upload Wizard QA`, set 5 sample `.mzML` files at once in
  the multi-file input → pending box 5 files / 184 B → upload finished 5/5:
  `QC_01` qc/neg, `BK_01` blank/neg, `soybean-C12-leaf-1` mock/neg,
  `soybean-C13-leaf-1` label/neg, `sample_05_pos` unknown/pos; wizard opened
  automatically with 5 rows.
- Uploaded `sample_info.csv` with filename/role/polarity/group/normalized_id/
  injection_order/batch/reference/treated/plate + one extra row:
  matched 5/5, auto-added `treated`/`plate`, injection 1..5, Batch A/B,
  reference QC_01, extra row `EXTRA_09` reported ignored.
- Added custom column `operator`, set `shawn` on one row, bulk-applied group
  `QA POS` to selected row; saved → 5 rows persisted. Sample table showed
  Batch/Injection/Normalized/Plate/Treated/Operator and Reference; reopened
  Edit wizard retained columns/values.
- 0 console/page errors; 390 px wizard `docScrollWidth=clientWidth=390`,
  modal 362 px, table wrapper internal scroll (334/1223).
- QA project deleted afterwards; demo project/reviews unchanged; API left on
  latest binary. Screenshots/scripts: `qa-tools/shots-redesign/
  sample-wizard-{uploaded,imported}-1440.png`, `sample-wizard-mobile-390.png`,
  `design-upload-wizard-saved-1440.png`; `qa-tools/upload-wizard-ui.mjs`,
  `upload-wizard-ui.out`.

## Typeface previews (waiting for user decision)

Static preview page (not committed): `http://127.0.0.1:8080/font-preview.html`
(fonts copied to build root `web-dist/font-preview/fonts/`). Options:
- Current: Fira Sans + Fira Code (baseline)
- A: Inter + JetBrains Mono — clean modern dashboard
- B: Manrope + JetBrains Mono — geometric, friendlier headings
- C: IBM Plex Sans + IBM Plex Mono — lab instrument technical
- D: Newsreader headings + Inter UI + JetBrains Mono — editorial journal serif
Screenshot: `qa-tools/shots-redesign/font-preview-1440.png`. No app font has
been changed yet; await user's choice / mix.
