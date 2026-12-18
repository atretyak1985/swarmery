# Phase 6 — Document tab
Status: Pending
**Covers:** SC-7
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 2 · **Estimate:** S
**Verify:** normal
**Review:** off
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation over the existing doc

## In plain words

Зараз сам документ фази видно лише в редакторі, і по ньому важко орієнтуватися. Після цієї фази вкладка «Документ» покаже зміст зліва та відрендерений документ справа. Довгий промпт агента буде згорнутий, а порожній розділ підсумку роботи буде помітно, а не сховано. Кнопка «редагувати» відкриває той самий редактор, що й зараз.

## Goal

Rebuild `PhaseDocTab.tsx` per mockup artboard "Документ".

## Out of scope

- No change to `DocEditor` or how saving works.
- No API or Go change.

## Files to Create / Files to Modify

- Create `tools/swarmery/web/src/pages/plans/docOutline.ts` + `docOutline.test.ts` — `outline(md)` → `[{ heading, anchor, note }]` for `## ` headings; notes: criteria `done/total`, list item counts, `порожньо` for an empty `## Completion Report`.
- Modify `tools/swarmery/web/src/pages/plans/PhaseDocTab.tsx` + create `PhaseDocTab.test.tsx`.
- Modify `tools/swarmery/web/src/locales/{en,uk}/plans.po`.

## Implementation Details

Render with `<Markdown softWrap anchors>` (one body per tab, so `anchors` is safe). `## Copy-paste Agent Prompt` renders inside a `<details>` closed by default. An empty `## Completion Report` (only whitespace below the heading, anchored on `^## Completion Report$`) renders a dashed stub "Ще порожньо…". `## Acceptance Criteria` renders as a one-line button switching to the `criteria` tab. The header rows (`**Covers:**`, `**Depends on:**`, …) render as chips, not raw `**`.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>.
Read first: this plan's spec.md (SC-7), then pages/plans/{PhaseDocTab,DocEditor}.tsx and lib/markdown.tsx.
Tasks:
  1. Tests first, committed alone and failing: docOutline.test.ts (headings, notes, empty report anchored on ^## Completion Report$ — a prompt line containing "fill ## Completion Report" must not count), PhaseDocTab.test.tsx (prompt inside closed <details>, empty-report stub, edit button opens the editor).
  2. Implement.
Verify:
  cd tools/swarmery/web && npm test
  cd tools/swarmery/web && npm run build
  cd tools/swarmery/web && npm run i18n:check
  cd tools/swarmery/web && npx biome lint src
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new/changed test files and they fail (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Never tick [LAND] or [MANUAL]. When the last executable box is ticked, fill ## Completion Report: what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper, Decisions not in the doc (- <what> — <file>:<line>).
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 2.

## Acceptance Criteria

- [ ] First commit holds only test files, and `npm test -- src/pages/plans/docOutline.test.ts` fails on it
- [ ] `npm test -- src/pages/plans/docOutline.test.ts` passes, including a doc whose prompt contains the text `fill ## Completion Report` and whose real report is empty → note `порожньо`
- [ ] `npm test -- src/pages/plans/PhaseDocTab.test.tsx` passes: the prompt is inside `<details>` without `open`, the stub renders for an empty report, `редагувати` shows `DocEditor`
- [ ] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: `PhaseDocTab.tsx` only.
- Splitting on the first "## Completion Report" text instead of the heading line (a known past bug): pinned by the test above.

## Notes

Mockup: artboard "Документ".

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Completion Report
