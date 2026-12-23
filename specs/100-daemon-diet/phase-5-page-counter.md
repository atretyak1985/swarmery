# Phase 5 — Count which pages are opened
Status: Not started
**Covers:** SC-7
**Repo:** `swarmery` · **Depends on:** —
**Verify:** normal
**Review:** off
**TDD:** on
**Effort:** medium

## In plain words

Зараз невідомо, які сторінки панелі відкривають, тому про рідкі сторінки не можна вирішити чесно. Фаза додає локальний лічильник: сторінка, день, кількість. Жодних адрес із параметрами, назв проєктів чи вмісту.

## Goal

The local database holds openings per page pattern and day, and one read route returns them.

## Out of scope

- Nothing leaves the machine.
- No page for the numbers: the route is enough for the review in a month.

## Files

- Create the next migration in `tools/swarmery/internal/store/migrations/`: `page_views(page, day, count)`.
- Create `tools/swarmery/internal/api/page_views.go` with its test; modify `routes.go`.
- Modify the router of `tools/swarmery/web/src/` to report the route pattern once per navigation.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in. Merge origin/main first (never rebase).
Read: CLAUDE.md, specs/100-daemon-diet/README.md, spec.md, research.md and this doc.
Do the Files section. Follow every compile error and every failing web test to its reader; remove the reader when it served only the removed function, and keep its other behaviour otherwise.
Verify from tools/swarmery: go vet ./... && go test ./... ; then in web/: npm run build && npm test.
From the repository root: bash scripts/docgen/apply-counts.sh (commit what it changes) and bash scripts/scan-flavor.sh.
Then tick the criteria below and fill the last section of this doc.
```

## Acceptance Criteria

- [ ] A page pattern outside the known list is refused, so nothing free-form is stored.
- [ ] Two openings of a page on one day give one row with count 2.
- [ ] A failed report never shows in the interface.

## Completion Report
