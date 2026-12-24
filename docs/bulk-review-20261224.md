# Bulk curation UX (P2) — 2026-12-24

## Scope

Bulk accept/reject/defer for library candidate curation rows on the current
page, with a shared note and reviewer, without changing the single-row review
flow or curation schema.

## Backend

`POST /api/runs/{id}/curation/bulk` (`Manager.BulkSaveLibraryReviews`):

```json
{
  "polarity": "neg",
  "candidate_type": "spectrum",
  "decision": "rejected",
  "note": "bulk UI QA rejection",
  "reviewer": "bulk-ui-qa",
  "items": [
    {"feature_index": 153, "library_spectrum_id": "tidymass:mona_ms2:negative:...", "compound_name": "CITRATE"},
    {"feature_index": 153, "library_spectrum_id": "tidymass:mona_ms2:negative:...", "compound_name": "CITRATE"}
  ]
}
```

- polarity defaults from the run config when omitted; candidate type defaults
  to `spectrum`; decision must be `accepted`/`rejected`/`deferred`;
- note ≤ 2000 chars; reviewer defaults to `local`;
- 1..500 items; each item validated (non-negative feature_index; spectrum
  needs `library_spectrum_id`; compound needs `compound_id` + `adduct`);
  duplicate candidate keys in one request are rejected (400);
- all validation happens before any write; `Store.SaveLibraryReviews` upserts
  the whole batch in one transaction (same `ON CONFLICT` semantics as
  single-row reviews, SQLite/PostgreSQL placeholder adaptation);
- response `{run_id, polarity, candidate_type, decision, updated, reviews}`;
- unknown run 404; invalid payload 400.

## UI (`LiveLibraryReview.vue`)

- Candidate table adds a checkbox column with a page header select-all
  checkbox; header checkbox state reflects the current page.
- Selection is cleared on page/type/polarity/status/decision/search changes
  and after a bulk action; stale keys not on the current page are ignored.
- Bulk bar above the table:
  - selected count (`N selected` / `Select page`);
  - shared bulk note input;
  - **Accept selected (N)**, **Reject selected (N)**, **Defer selected (N)**
    buttons (disabled until selection / while busy) and **Clear**;
  - uses the existing Reviewer field from the export panel.
- On success: selected row decisions/notes/reviewer/updated_at and decision
  summary counts update in-place, selection + bulk note clear, notice shows
  `${updated} candidate(s) marked ${decision} · note: ...`, reviews reload,
  export result invalidated; errors appear in the existing save error banner.
- Existing single-row buttons continue to work via shared row-update helper.
- 390 px layout: bulk bar wraps, note takes full row, buttons share row; no
  page horizontal overflow.

## Verification (2026-12-24)

- Go unit test `TestBulkSaveLibraryReviews` (`library_review_test.go`):
  bulk reject 2 spectrum rows, upsert same keys accepted, compound bulk
  deferred, counts in store, validation errors (empty items, invalid decision,
  duplicate key, missing spectrum id) persist nothing, unknown run error.
- API test (`projects_api_test.go`): bulk endpoint 200 with `updated: 2`,
  empty bulk request 400; subsequent existing single reviews/export assertions
  remain unchanged.
- `go test ./...`, `go vet ./...` pass; `bash web/build.sh`: 26 web tests pass,
  dev + release build + release isolation scan OK.
- Real gated QA run (`run-20261224-154750-cd2`, native OpenMS + MoNA/KEGG-gmx;
  deleted after QA):
  - 1440×1000 Annotation step: bulk bar visible with 3 disabled decision
    buttons; selected 2 spectrum rows (`2 selected`), reviewer `bulk-ui-qa`,
    note `bulk UI QA rejection`, Reject selected →
    `2 candidates marked rejected · note: ...`; both rows show rejected active
    state, unchecked, summary `0 accepted / 2 rejected / 0 deferred / 831
    pending`; API curation returned the 2 rejected reviews with note/reviewer;
  - select-all checked 50 rows (header checked, `Accept selected (50)`), Clear
    removed all checks (`Select page`); compound tab selected 1 row and bulk
    deferred → `1 candidate marked deferred · note: ...`, summary `0 accepted
    / 0 rejected / 1 deferred / 9717 pending`; API curation count 3 with
    expected keys/decisions/notes/reviewers;
  - 0 console/page errors;
  - 390×844: `scrollWidth === clientWidth === 390`, bulk bar width 306, 3
    bulk buttons and 50 row checkboxes visible, 0 errors.
  - QA run removed with `DELETE /api/runs/...`; only demo legacy run remains.
  - QA scripts/screenshots: `qa-tools/bulk-review-ui.mjs`,
    `bulk-review-ui.out`, `shots-redesign/bulk-review-{1440,mobile-390}.png`.

## Boundaries and next

- Bulk actions apply the same decision/note to all selected rows; reviewers
  should still inspect evidence rows (single-row notes/decisions remain
  available). No cross-page bulk selection is implemented.
- Remaining roadmap: desktop installer signing/notarization, PostgreSQL compose
  real build/up, auth/multi-tenancy, AI summary placeholder, independently
  benchmarked FDR/RT models, multi-project validation.
